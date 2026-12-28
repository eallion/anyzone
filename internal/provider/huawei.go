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
	"strings"
	"time"
)

const hwDefaultRegion = "cn-south-1"

type HuaweiProvider struct {
	client    *http.Client
	accessKey string
	secretKey string
	region    string
	accountID string
}

func NewHuaweiProvider(client *http.Client, accessKey, secretKey, region, accountID string) *HuaweiProvider {
	region = strings.TrimSpace(region)
	if region == "" {
		region = hwDefaultRegion
	}
	return &HuaweiProvider{
		client:    client,
		accessKey: accessKey,
		secretKey: secretKey,
		region:    region,
		accountID: accountID,
	}
}

func huaweiEscape(s string) string {
	const hexChars = "0123456789ABCDEF"
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if ('A' <= c && c <= 'Z') || ('a' <= c && c <= 'z') || ('0' <= c && c <= '9') || c == '_' || c == '-' || c == '~' || c == '.' {
			b.WriteByte(c)
		} else {
			b.WriteByte('%')
			b.WriteByte(hexChars[c>>4])
			b.WriteByte(hexChars[c&15])
		}
	}
	return b.String()
}

func huaweiCanonicalURI(u *url.URL) string {
	parts := strings.Split(u.Path, "/")
	for i := range parts {
		parts[i] = huaweiEscape(parts[i])
	}
	uri := strings.Join(parts, "/")
	if uri == "" || !strings.HasSuffix(uri, "/") {
		uri += "/"
	}
	return uri
}

func huaweiCanonicalQuery(u *url.URL) string {
	query := u.Query()
	keys := make([]string, 0, len(query))
	for k := range query {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0)
	for _, key := range keys {
		values := query[key]
		sort.Strings(values)
		for _, v := range values {
			parts = append(parts, huaweiEscape(key)+"="+huaweiEscape(v))
		}
	}
	return strings.Join(parts, "&")
}

func signHuaweiRequest(req *http.Request, body []byte, accessKey, secretKey string, t time.Time) {
	date := t.UTC().Format("20060102T150405Z")
	req.Header.Set("X-Sdk-Date", date)

	bodySum := sha256.Sum256(body)
	bodyHash := hex.EncodeToString(bodySum[:])
	canonicalHeaders := "x-sdk-date:" + date + "\n"
	canonicalRequest := fmt.Sprintf("%s\n%s\n%s\n%s\n%s\n%s",
		req.Method,
		huaweiCanonicalURI(req.URL),
		huaweiCanonicalQuery(req.URL),
		canonicalHeaders,
		"x-sdk-date",
		bodyHash,
	)
	canonicalSum := sha256.Sum256([]byte(canonicalRequest))
	stringToSign := fmt.Sprintf("SDK-HMAC-SHA256\n%s\n%s", date, hex.EncodeToString(canonicalSum[:]))
	mac := hmac.New(sha256.New, []byte(secretKey))
	_, _ = mac.Write([]byte(stringToSign))
	signature := hex.EncodeToString(mac.Sum(nil))
	req.Header.Set("Authorization", fmt.Sprintf("SDK-HMAC-SHA256 Access=%s, SignedHeaders=x-sdk-date, Signature=%s", accessKey, signature))
}

func (p *HuaweiProvider) endpoint() string {
	return fmt.Sprintf("https://dns.%s.myhuaweicloud.com/v2", p.region)
}

func (p *HuaweiProvider) doRequest(ctx context.Context, method, path string, body any) ([]byte, error) {
	bodyBytes := []byte{}
	if body != nil {
		var err error
		bodyBytes, err = json.Marshal(body)
		if err != nil {
			return nil, err
		}
	}
	req, err := http.NewRequestWithContext(ctx, method, p.endpoint()+path, bytes.NewReader(bodyBytes))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	signHuaweiRequest(req, bodyBytes, p.accessKey, p.secretKey, time.Now())

	resp, err := p.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	respData, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("华为云 DNS 错误 [%d]: %s", resp.StatusCode, string(respData))
	}
	return respData, nil
}

func (p *HuaweiProvider) TestConnection(ctx context.Context) error {
	_, err := p.doRequest(ctx, http.MethodGet, "/zones?limit=1", nil)
	return err
}

type hwZoneResp struct {
	Zones []struct {
		ID     string `json:"id"`
		Name   string `json:"name"`
		Status string `json:"status"`
	} `json:"zones"`
}

func (p *HuaweiProvider) ListZones(ctx context.Context) ([]Zone, error) {
	zones := make([]Zone, 0)
	for offset := 0; offset < 100000; offset += 100 {
		body, err := p.doRequest(ctx, http.MethodGet, fmt.Sprintf("/zones?limit=100&offset=%d", offset), nil)
		if err != nil {
			return nil, err
		}
		var parsed hwZoneResp
		if err := json.Unmarshal(body, &parsed); err != nil {
			return nil, err
		}
		for _, z := range parsed.Zones {
			zones = append(zones, Zone{ID: z.ID, Name: strings.TrimSuffix(z.Name, "."), Status: z.Status, Provider: "huawei", AccountID: p.accountID})
		}
		if len(parsed.Zones) < 100 {
			break
		}
	}
	return zones, nil
}

// GetSupportLines 华为云支持的线路列表
func (p *HuaweiProvider) GetSupportLines(ctx context.Context, zoneID string, zoneName string) ([]LineInfo, error) {
	return []LineInfo{
		{ID: "DEFAULT_LINE", Name: "默认线路"},
	}, nil
}

type hwRecordResp struct {
	Recordsets []struct {
		ID          string   `json:"id"`
		Name        string   `json:"name"`
		Type        string   `json:"type"`
		TTL         int      `json:"ttl"`
		Records     []string `json:"records"`
		Description string   `json:"description"`
	} `json:"recordsets"`
}

func (p *HuaweiProvider) ListRecords(ctx context.Context, zoneID string, zoneName string) ([]Record, error) {
	records := make([]Record, 0)
	for offset := 0; offset < 100000; offset += 300 {
		body, err := p.doRequest(ctx, http.MethodGet, fmt.Sprintf("/zones/%s/recordsets?limit=300&offset=%d", zoneID, offset), nil)
		if err != nil {
			return nil, err
		}
		var parsed hwRecordResp
		if err := json.Unmarshal(body, &parsed); err != nil {
			return nil, err
		}
		for _, rs := range parsed.Recordsets {
			cleanName := strings.TrimSuffix(rs.Name, ".")
			displayName := cleanName
			if displayName == zoneName {
				displayName = "@"
			} else if strings.HasSuffix(displayName, "."+zoneName) {
				displayName = strings.TrimSuffix(displayName, "."+zoneName)
			}
			records = append(records, Record{
				ID: rs.ID, ZoneID: zoneID, ZoneName: zoneName, Type: rs.Type,
				Name: displayName, Content: strings.Join(rs.Records, ", "), TTL: rs.TTL, Comment: rs.Description,
			})
		}
		if len(parsed.Recordsets) < 300 {
			break
		}
	}
	return records, nil
}

func (p *HuaweiProvider) CreateRecord(ctx context.Context, zoneID string, zoneName string, r Record) (*Record, error) {
	fullRecordName := r.Name
	if fullRecordName == "@" {
		fullRecordName = zoneName + "."
	} else if !strings.HasSuffix(fullRecordName, ".") {
		fullRecordName = fmt.Sprintf("%s.%s.", r.Name, zoneName)
	}

	payload := map[string]any{
		"name":        fullRecordName,
		"type":        r.Type,
		"ttl":         r.TTL,
		"records":     []string{r.Content},
		"description": r.Comment,
	}

	body, err := p.doRequest(ctx, http.MethodPost, fmt.Sprintf("/zones/%s/recordsets", zoneID), payload)
	if err != nil {
		return nil, err
	}

	var resp struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, err
	}

	r.ID = resp.ID
	r.ZoneID = zoneID
	r.ZoneName = zoneName
	return &r, nil
}

func (p *HuaweiProvider) UpdateRecord(ctx context.Context, zoneID string, zoneName string, r Record) (*Record, error) {
	payload := map[string]any{
		"records":     []string{r.Content},
		"ttl":         r.TTL,
		"description": r.Comment,
	}

	_, err := p.doRequest(ctx, http.MethodPut, fmt.Sprintf("/zones/%s/recordsets/%s", zoneID, r.ID), payload)
	if err != nil {
		return nil, err
	}

	return &r, nil
}

func (p *HuaweiProvider) DeleteRecord(ctx context.Context, zoneID string, zoneName string, recordID string) error {
	_, err := p.doRequest(ctx, http.MethodDelete, fmt.Sprintf("/zones/%s/recordsets/%s", zoneID, recordID), nil)
	return err
}
