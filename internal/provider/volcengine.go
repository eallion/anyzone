package provider

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	volcengineEndpoint  = "https://open.volcengineapi.com"
	volcengineHost      = "open.volcengineapi.com"
	volcengineVersion   = "2018-08-01"
	volcengineService   = "dns"
	volcengineDefRegion = "cn-beijing"
)

type VolcengineProvider struct {
	client    *http.Client
	accessKey string
	secretKey string
	region    string
	accountID string
}

func NewVolcengineProvider(client *http.Client, accessKey, secretKey, region, accountID string) *VolcengineProvider {
	region = strings.TrimSpace(region)
	if region == "" {
		region = volcengineDefRegion
	}
	return &VolcengineProvider{client: client, accessKey: accessKey, secretKey: secretKey, region: region, accountID: accountID}
}

func volcHMACSHA256(key []byte, data string) []byte {
	h := hmac.New(sha256.New, key)
	_, _ = h.Write([]byte(data))
	return h.Sum(nil)
}

func volcSHA256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func (p *VolcengineProvider) doAction(ctx context.Context, action string, payload any) (json.RawMessage, error) {
	bodyBytes := []byte("{}")
	if payload != nil {
		var err error
		bodyBytes, err = json.Marshal(payload)
		if err != nil {
			return nil, err
		}
	}

	query := url.Values{}
	query.Set("Action", action)
	query.Set("Version", volcengineVersion)
	rawQuery := query.Encode()
	bodyHash := volcSHA256Hex(bodyBytes)
	now := time.Now().UTC()
	xDate := now.Format("20060102T150405Z")
	dateOnly := now.Format("20060102")

	// 与火山引擎 OpenAPI 签名规范保持字段顺序一致。
	canonicalHeaders := "content-type:application/json; charset=utf-8\n" +
		"host:" + volcengineHost + "\n" +
		"x-content-sha256:" + bodyHash + "\n" +
		"x-date:" + xDate + "\n"
	signedHeaders := "content-type;host;x-content-sha256;x-date"
	canonicalRequest := "POST\n/\n" + rawQuery + "\n" + canonicalHeaders + "\n" + signedHeaders + "\n" + bodyHash
	scope := dateOnly + "/" + p.region + "/" + volcengineService + "/request"
	stringToSign := "HMAC-SHA256\n" + xDate + "\n" + scope + "\n" + volcSHA256Hex([]byte(canonicalRequest))

	kDate := volcHMACSHA256([]byte(p.secretKey), dateOnly)
	kRegion := volcHMACSHA256(kDate, p.region)
	kService := volcHMACSHA256(kRegion, volcengineService)
	kSigning := volcHMACSHA256(kService, "request")
	signature := hex.EncodeToString(volcHMACSHA256(kSigning, stringToSign))
	auth := fmt.Sprintf("HMAC-SHA256 Credential=%s/%s, SignedHeaders=%s, Signature=%s", p.accessKey, scope, signedHeaders, signature)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, volcengineEndpoint+"/?"+rawQuery, bytes.NewReader(bodyBytes))
	if err != nil {
		return nil, err
	}
	req.Host = volcengineHost
	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("X-Date", xDate)
	req.Header.Set("X-Content-Sha256", bodyHash)
	req.Header.Set("Authorization", auth)

	resp, err := p.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	respData, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	var envelope struct {
		ResponseMetadata struct {
			Error *struct {
				CodeN   int    `json:"CodeN"`
				Code    string `json:"Code"`
				Message string `json:"Message"`
			} `json:"Error"`
		} `json:"ResponseMetadata"`
		Result json.RawMessage `json:"Result"`
	}
	_ = json.Unmarshal(respData, &envelope)
	if envelope.ResponseMetadata.Error != nil && envelope.ResponseMetadata.Error.Code != "" {
		return nil, fmt.Errorf("火山引擎 DNS 错误 [%s]: %s", envelope.ResponseMetadata.Error.Code, envelope.ResponseMetadata.Error.Message)
	}
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("火山引擎 DNS 错误 [%d]: %s", resp.StatusCode, string(respData))
	}
	if len(envelope.Result) == 0 {
		return json.RawMessage("{}"), nil
	}
	return envelope.Result, nil
}

func (p *VolcengineProvider) TestConnection(ctx context.Context) error {
	_, err := p.doAction(ctx, "ListZones", map[string]any{"PageNumber": 1, "PageSize": 1})
	return err
}

func (p *VolcengineProvider) ListZones(ctx context.Context) ([]Zone, error) {
	zones := make([]Zone, 0)
	for page := 1; page <= 200; page++ {
		raw, err := p.doAction(ctx, "ListZones", map[string]any{"PageNumber": page, "PageSize": 100})
		if err != nil {
			return nil, err
		}
		var parsed struct {
			Total int32 `json:"Total"`
			Zones []struct {
				ZID      int64  `json:"ZID"`
				ZoneName string `json:"ZoneName"`
			} `json:"Zones"`
		}
		if err := json.Unmarshal(raw, &parsed); err != nil {
			return nil, fmt.Errorf("解析火山引擎域名列表失败: %w", err)
		}
		for _, z := range parsed.Zones {
			zones = append(zones, Zone{
				ID:         strconv.FormatInt(z.ZID, 10),
				Name:       z.ZoneName,
				Status:     "active",
				Provider:   "volcengine",
				AccountID:  p.accountID,
				AccessType: "NS",
			})
		}
		if len(parsed.Zones) == 0 || len(parsed.Zones) < 100 || int32(len(zones)) >= parsed.Total {
			break
		}
	}
	return zones, nil
}

type volcRecordItem struct {
	RecordID string `json:"RecordID"`
	Host     string `json:"Host"`
	Type     string `json:"Type"`
	Value    string `json:"Value"`
	TTL      int32  `json:"TTL"`
	Line     string `json:"Line"`
	Remark   string `json:"Remark"`
	Enable   *bool  `json:"Enable"`
}

func (p *VolcengineProvider) ListRecords(ctx context.Context, zoneID string, zoneName string) ([]Record, error) {
	zid, err := strconv.ParseInt(zoneID, 10, 64)
	if err != nil {
		return nil, fmt.Errorf("火山引擎域名 ID 无效: %s", zoneID)
	}
	records := make([]Record, 0)
	for page := 1; page <= 500; page++ {
		raw, err := p.doAction(ctx, "ListRecords", map[string]any{"ZID": zid, "PageNumber": page, "PageSize": 100})
		if err != nil {
			return nil, err
		}
		var parsed struct {
			TotalCount int32            `json:"TotalCount"`
			Records    []volcRecordItem `json:"Records"`
		}
		if err := json.Unmarshal(raw, &parsed); err != nil {
			return nil, fmt.Errorf("解析火山引擎解析记录失败: %w", err)
		}
		for _, r := range parsed.Records {
			typ := strings.ToUpper(strings.TrimSpace(r.Type))
			priority, content := splitPriorityContent(typ, r.Value)
			records = append(records, Record{
				ID:       r.RecordID,
				ZoneID:   zoneID,
				ZoneName: zoneName,
				Type:     typ,
				Name:     r.Host,
				Content:  content,
				TTL:      int(r.TTL),
				Priority: priority,
				Comment:  r.Remark,
				Line:     r.Line,
				LineName: r.Line,
			})
		}
		if len(parsed.Records) == 0 || len(parsed.Records) < 100 || int32(len(records)) >= parsed.TotalCount {
			break
		}
	}
	return records, nil
}

func (p *VolcengineProvider) GetSupportLines(ctx context.Context, zoneID string, zoneName string) ([]LineInfo, error) {
	zid, err := strconv.ParseInt(zoneID, 10, 64)
	if err != nil {
		return nil, nil
	}
	type volcLine struct {
		ID          string `json:"ID"`
		Value       string `json:"Value"`
		Name        string `json:"Name"`
		PartName    string `json:"PartName"`
		FatherValue string `json:"FatherValue"`
	}
	all := make([]volcLine, 0)
	for page := 1; page <= 50; page++ {
		raw, err := p.doAction(ctx, "ListLines", map[string]any{"ZID": zid, "PageNumber": page, "PageSize": 100})
		if err != nil {
			return nil, err
		}
		var parsed struct {
			TotalCount int32      `json:"TotalCount"`
			Lines      []volcLine `json:"Lines"`
		}
		if err := json.Unmarshal(raw, &parsed); err != nil {
			return nil, err
		}
		all = append(all, parsed.Lines...)
		if len(parsed.Lines) == 0 || len(parsed.Lines) < 100 || len(all) >= int(parsed.TotalCount) {
			break
		}
	}
	children := map[string][]volcLine{}
	values := map[string]bool{}
	for _, line := range all {
		val := strings.TrimSpace(line.Value)
		if val == "" {
			val = strings.TrimSpace(line.ID)
		}
		line.Value = val
		values[val] = true
	}
	for _, line := range all {
		parent := strings.TrimSpace(line.FatherValue)
		if parent == "" || !values[parent] || parent == line.Value {
			children[""] = append(children[""], line)
		} else {
			children[parent] = append(children[parent], line)
		}
	}
	var build func(parent string, depth int) []LineInfo
	build = func(parent string, depth int) []LineInfo {
		if depth > 8 {
			return nil
		}
		list := children[parent]
		if len(list) == 0 {
			return nil
		}
		sort.SliceStable(list, func(i, j int) bool { return list[i].Value < list[j].Value })
		out := make([]LineInfo, 0, len(list))
		for _, line := range list {
			id := strings.TrimSpace(line.Value)
			if id == "" {
				id = strings.TrimSpace(line.ID)
			}
			name := strings.TrimSpace(line.Name)
			if name == "" {
				name = strings.TrimSpace(line.PartName)
			}
			if name == "" {
				name = id
			}
			full := strings.TrimSpace(line.PartName)
			if full == "" {
				full = name
			}
			out = append(out, LineInfo{
				ID:       id,
				Key:      strings.TrimSpace(line.ID),
				Name:     name,
				FullName: full,
				Children: build(line.Value, depth+1),
			})
		}
		return out
	}
	return build("", 0), nil
}

func (p *VolcengineProvider) CreateRecord(ctx context.Context, zoneID string, zoneName string, r Record) (*Record, error) {
	zid, err := strconv.ParseInt(zoneID, 10, 64)
	if err != nil {
		return nil, fmt.Errorf("火山引擎域名 ID 无效: %s", zoneID)
	}
	typ := strings.ToUpper(strings.TrimSpace(r.Type))
	payload := map[string]any{
		"ZID":   zid,
		"Host":  r.Name,
		"Type":  typ,
		"Value": joinPriorityContent(typ, r.Priority, r.Content),
	}
	if r.TTL > 0 {
		payload["TTL"] = r.TTL
	}
	if r.Line != "" {
		payload["Line"] = r.Line
	}
	if r.Comment != "" {
		payload["Remark"] = r.Comment
	}
	raw, err := p.doAction(ctx, "CreateRecord", payload)
	if err != nil {
		return nil, err
	}
	var out struct {
		RecordID string `json:"RecordID"`
	}
	_ = json.Unmarshal(raw, &out)
	r.ID = out.RecordID
	r.ZoneID = zoneID
	r.ZoneName = zoneName
	r.Type = typ
	return &r, nil
}

func (p *VolcengineProvider) UpdateRecord(ctx context.Context, zoneID string, zoneName string, r Record) (*Record, error) {
	typ := strings.ToUpper(strings.TrimSpace(r.Type))
	line := strings.TrimSpace(r.Line)
	if line == "" {
		if recs, err := p.ListRecords(ctx, zoneID, zoneName); err == nil {
			for _, rec := range recs {
				if rec.ID == r.ID {
					line = rec.Line
					break
				}
			}
		}
	}
	if line == "" {
		line = "default"
	}
	payload := map[string]any{
		"RecordID": r.ID,
		"Host":     r.Name,
		"Line":     line,
		"Type":     typ,
		"Value":    joinPriorityContent(typ, r.Priority, r.Content),
		"Remark":   r.Comment,
	}
	if r.TTL > 0 {
		payload["TTL"] = r.TTL
	}
	if _, err := p.doAction(ctx, "UpdateRecord", payload); err != nil {
		return nil, err
	}
	r.ZoneID = zoneID
	r.ZoneName = zoneName
	r.Type = typ
	r.Line = line
	return &r, nil
}

func (p *VolcengineProvider) DeleteRecord(ctx context.Context, zoneID string, zoneName string, recordID string) error {
	_, err := p.doAction(ctx, "DeleteRecord", map[string]any{"RecordID": recordID})
	return err
}
