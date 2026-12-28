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
	"strconv"
	"strings"
	"time"
)

const baotaEndpoint = "https://dmp.bt.cn"

type BaotaProvider struct {
	client    *http.Client
	accountID string
	accessKey string
	secretKey string
	account   string
}

func NewBaotaProvider(client *http.Client, accountID, accessKey, secretKey, localAccountID string) *BaotaProvider {
	return &BaotaProvider{client: client, accountID: accountID, accessKey: accessKey, secretKey: secretKey, account: localAccountID}
}

func (p *BaotaProvider) doRequest(ctx context.Context, path string, payload any) (json.RawMessage, error) {
	bodyBytes, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	timestamp := strconv.FormatInt(time.Now().Unix(), 10)
	signing := p.accountID + "\n" + timestamp + "\nPOST\n" + path + "\n" + string(bodyBytes)
	mac := hmac.New(sha256.New, []byte(p.secretKey))
	_, _ = mac.Write([]byte(signing))
	signature := hex.EncodeToString(mac.Sum(nil))

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, baotaEndpoint+path, bytes.NewReader(bodyBytes))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Account-ID", p.accountID)
	req.Header.Set("X-Access-Key", p.accessKey)
	req.Header.Set("X-Timestamp", timestamp)
	req.Header.Set("X-Signature", signature)

	resp, err := p.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	var envelope struct {
		Code   int             `json:"code"`
		Status bool            `json:"status"`
		Msg    string          `json:"msg"`
		Data   json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil {
		if resp.StatusCode >= 400 {
			return nil, fmt.Errorf("宝塔 DNS 错误 [%d]: %s", resp.StatusCode, string(raw))
		}
		return nil, fmt.Errorf("解析宝塔 DNS 响应失败: %w", err)
	}
	if !envelope.Status || envelope.Code != 0 {
		msg := envelope.Msg
		if msg == "" {
			msg = string(raw)
		}
		return nil, fmt.Errorf("宝塔 DNS 错误 [%d]: %s", envelope.Code, msg)
	}
	if len(envelope.Data) == 0 {
		return json.RawMessage("{}"), nil
	}
	return envelope.Data, nil
}

func (p *BaotaProvider) TestConnection(ctx context.Context) error {
	_, err := p.doRequest(ctx, "/api/v1/dns/manage/list_domains", map[string]any{"p": 1, "rows": 1})
	return err
}

func baotaZoneID(localID, domainType int) string {
	return fmt.Sprintf("%d:%d", localID, domainType)
}

func parseBaotaZoneID(zoneID string) (int, int, error) {
	parts := strings.SplitN(strings.TrimSpace(zoneID), ":", 2)
	if len(parts) != 2 {
		return 0, 0, fmt.Errorf("宝塔 DNS 域名 ID 无效: %s", zoneID)
	}
	localID, err := strconv.Atoi(parts[0])
	if err != nil {
		return 0, 0, fmt.Errorf("宝塔 DNS 域名 ID 无效: %s", zoneID)
	}
	domainType, err := strconv.Atoi(parts[1])
	if err != nil {
		return 0, 0, fmt.Errorf("宝塔 DNS 域名类型无效: %s", zoneID)
	}
	return localID, domainType, nil
}

func (p *BaotaProvider) ListZones(ctx context.Context) ([]Zone, error) {
	zones := make([]Zone, 0)
	for page := 1; page <= 200; page++ {
		raw, err := p.doRequest(ctx, "/api/v1/dns/manage/list_domains", map[string]any{"p": page, "rows": 100})
		if err != nil {
			return nil, err
		}
		var parsed struct {
			Total int `json:"total"`
			Data  []struct {
				LocalID    int    `json:"local_id"`
				DomainType int    `json:"domain_type"`
				FullDomain string `json:"full_domain"`
				NSStatus   int    `json:"ns_status"`
			} `json:"data"`
		}
		if err := json.Unmarshal(raw, &parsed); err != nil {
			return nil, fmt.Errorf("解析宝塔 DNS 域名列表失败: %w", err)
		}
		for _, d := range parsed.Data {
			zones = append(zones, Zone{
				ID:         baotaZoneID(d.LocalID, d.DomainType),
				Name:       d.FullDomain,
				Status:     "active",
				Provider:   "baota",
				AccountID:  p.account,
				AccessType: "NS",
			})
		}
		if len(parsed.Data) == 0 || len(parsed.Data) < 100 || len(zones) >= parsed.Total {
			break
		}
	}
	return zones, nil
}

func (p *BaotaProvider) ListRecords(ctx context.Context, zoneID string, zoneName string) ([]Record, error) {
	localID, domainType, err := parseBaotaZoneID(zoneID)
	if err != nil {
		return nil, err
	}
	records := make([]Record, 0)
	for page := 1; page <= 500; page++ {
		raw, err := p.doRequest(ctx, "/api/v1/dns/record/list", map[string]any{
			"domain_id":   localID,
			"domain_type": domainType,
			"p":           page,
		})
		if err != nil {
			return nil, err
		}
		var parsed struct {
			Count int `json:"count"`
			Data  []struct {
				RecordID int    `json:"record_id"`
				Record   string `json:"record"`
				Type     string `json:"type"`
				Value    string `json:"value"`
				TTL      int    `json:"TTL"`
				MX       int    `json:"MX"`
				Remark   string `json:"remark"`
			} `json:"data"`
		}
		if err := json.Unmarshal(raw, &parsed); err != nil {
			return nil, fmt.Errorf("解析宝塔 DNS 解析记录失败: %w", err)
		}
		for _, r := range parsed.Data {
			records = append(records, Record{
				ID:       strconv.Itoa(r.RecordID),
				ZoneID:   zoneID,
				ZoneName: zoneName,
				Type:     strings.ToUpper(strings.TrimSpace(r.Type)),
				Name:     r.Record,
				Content:  r.Value,
				TTL:      r.TTL,
				Priority: r.MX,
				Comment:  r.Remark,
			})
		}
		if len(parsed.Data) == 0 || len(records) >= parsed.Count {
			break
		}
	}
	return records, nil
}

func (p *BaotaProvider) GetSupportLines(ctx context.Context, zoneID string, zoneName string) ([]LineInfo, error) {
	return nil, nil
}

func (p *BaotaProvider) CreateRecord(ctx context.Context, zoneID string, zoneName string, r Record) (*Record, error) {
	localID, domainType, err := parseBaotaZoneID(zoneID)
	if err != nil {
		return nil, err
	}
	typ := strings.ToUpper(strings.TrimSpace(r.Type))
	payload := map[string]any{
		"domain_id":   localID,
		"domain_type": domainType,
		"record":      r.Name,
		"type":        typ,
		"value":       r.Content,
		"ttl":         r.TTL,
	}
	if r.Comment != "" {
		payload["remark"] = r.Comment
	}
	if r.Priority > 0 && (typ == "MX" || typ == "SRV") {
		payload["mx"] = r.Priority
	}
	if _, err := p.doRequest(ctx, "/api/v1/dns/record/create", payload); err != nil {
		return nil, err
	}
	r.ZoneID = zoneID
	r.ZoneName = zoneName
	r.Type = typ
	return &r, nil
}

func (p *BaotaProvider) UpdateRecord(ctx context.Context, zoneID string, zoneName string, r Record) (*Record, error) {
	localID, domainType, err := parseBaotaZoneID(zoneID)
	if err != nil {
		return nil, err
	}
	recordID, err := strconv.Atoi(strings.TrimSpace(r.ID))
	if err != nil {
		return nil, fmt.Errorf("宝塔 DNS 记录 ID 无效: %s", r.ID)
	}
	typ := strings.ToUpper(strings.TrimSpace(r.Type))
	payload := map[string]any{
		"record_id":   recordID,
		"domain_type": domainType,
		"domain_id":   localID,
		"record":      r.Name,
		"value":       r.Content,
		"type":        typ,
		"ttl":         r.TTL,
		"remark":      r.Comment,
	}
	if r.Priority > 0 && (typ == "MX" || typ == "SRV") {
		payload["mx"] = r.Priority
	}
	if _, err := p.doRequest(ctx, "/api/v1/dns/record/update", payload); err != nil {
		return nil, err
	}
	r.ZoneID = zoneID
	r.ZoneName = zoneName
	r.Type = typ
	return &r, nil
}

func (p *BaotaProvider) DeleteRecord(ctx context.Context, zoneID string, zoneName string, recordID string) error {
	localID, domainType, err := parseBaotaZoneID(zoneID)
	if err != nil {
		return err
	}
	rid, err := strconv.Atoi(strings.TrimSpace(recordID))
	if err != nil {
		return fmt.Errorf("宝塔 DNS 记录 ID 无效: %s", recordID)
	}
	_, err = p.doRequest(ctx, "/api/v1/dns/record/delete", map[string]any{
		"record_id":   rid,
		"domain_type": domainType,
		"domain_id":   localID,
	})
	return err
}
