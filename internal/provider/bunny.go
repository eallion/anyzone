package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
)

const bunnyEndpoint = "https://api.bunny.net/dnszone"

var bunnyTypeToName = map[int]string{
	0: "A", 1: "AAAA", 2: "CNAME", 3: "TXT", 4: "MX", 5: "Redirect",
	6: "Flatten", 7: "PullZone", 8: "SRV", 9: "CAA", 10: "PTR",
	11: "Script", 12: "NS", 13: "SVCB", 14: "HTTPS",
}

var bunnyNameToType = func() map[string]int {
	out := make(map[string]int, len(bunnyTypeToName))
	for k, v := range bunnyTypeToName {
		out[strings.ToUpper(v)] = k
	}
	return out
}()

type BunnyProvider struct {
	client    *http.Client
	apiKey    string
	accountID string
}

func NewBunnyProvider(client *http.Client, apiKey, accountID string) *BunnyProvider {
	return &BunnyProvider{client: client, apiKey: apiKey, accountID: accountID}
}

func (p *BunnyProvider) doRequest(ctx context.Context, method, path string, body any) ([]byte, error) {
	var bodyReader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		bodyReader = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, bunnyEndpoint+path, bodyReader)
	if err != nil {
		return nil, err
	}
	req.Header.Set("AccessKey", p.apiKey)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/json")
	resp, err := p.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("Bunny DNS 错误 [%d]: %s", resp.StatusCode, string(data))
	}
	return data, nil
}

func (p *BunnyProvider) TestConnection(ctx context.Context) error {
	_, err := p.doRequest(ctx, http.MethodGet, "?page=1&perPage=1", nil)
	return err
}

func (p *BunnyProvider) ListZones(ctx context.Context) ([]Zone, error) {
	zones := make([]Zone, 0)
	for page := 1; page <= 200; page++ {
		body, err := p.doRequest(ctx, http.MethodGet, fmt.Sprintf("?page=%d&perPage=100", page), nil)
		if err != nil {
			return nil, err
		}
		var parsed struct {
			Items []struct {
				ID     int    `json:"Id"`
				Domain string `json:"Domain"`
			} `json:"Items"`
			HasMoreItems bool `json:"HasMoreItems"`
		}
		if err := json.Unmarshal(body, &parsed); err != nil {
			return nil, fmt.Errorf("解析 Bunny DNS 域名列表失败: %w", err)
		}
		for _, z := range parsed.Items {
			zones = append(zones, Zone{
				ID:         strconv.Itoa(z.ID),
				Name:       z.Domain,
				Status:     "active",
				Provider:   "bunny",
				AccountID:  p.accountID,
				AccessType: "NS",
			})
		}
		if len(parsed.Items) == 0 || !parsed.HasMoreItems {
			break
		}
	}
	return zones, nil
}

type bunnyRecord struct {
	ID       int    `json:"Id,omitempty"`
	Type     int    `json:"Type"`
	TTL      int    `json:"Ttl"`
	Value    string `json:"Value"`
	Name     string `json:"Name"`
	Weight   int    `json:"Weight,omitempty"`
	Priority int    `json:"Priority,omitempty"`
	Flags    int    `json:"Flags,omitempty"`
	Tag      string `json:"Tag,omitempty"`
	Port     int    `json:"Port,omitempty"`
}

func bunnyRecordToRecord(r bunnyRecord, zoneID, zoneName string) Record {
	typ := bunnyTypeToName[r.Type]
	if typ == "" {
		typ = "UNKNOWN"
	}
	name := r.Name
	if strings.TrimSpace(name) == "" || name == "@" {
		name = "@"
	}
	content := r.Value
	priority := 0
	switch typ {
	case "MX":
		priority = r.Priority
	case "SRV":
		priority = r.Priority
		content = fmt.Sprintf("%d %d %s", r.Weight, r.Port, r.Value)
	case "CAA":
		content = fmt.Sprintf("%d %s %s", r.Flags, r.Tag, r.Value)
	}
	return Record{
		ID:       strconv.Itoa(r.ID),
		ZoneID:   zoneID,
		ZoneName: zoneName,
		Type:     typ,
		Name:     name,
		Content:  content,
		TTL:      r.TTL,
		Priority: priority,
	}
}

func (p *BunnyProvider) ListRecords(ctx context.Context, zoneID string, zoneName string) ([]Record, error) {
	body, err := p.doRequest(ctx, http.MethodGet, "/"+zoneID, nil)
	if err != nil {
		return nil, err
	}
	var parsed struct {
		Records []bunnyRecord `json:"Records"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, fmt.Errorf("解析 Bunny DNS 解析记录失败: %w", err)
	}
	records := make([]Record, 0, len(parsed.Records))
	for _, r := range parsed.Records {
		records = append(records, bunnyRecordToRecord(r, zoneID, zoneName))
	}
	return records, nil
}

func (p *BunnyProvider) GetSupportLines(ctx context.Context, zoneID string, zoneName string) ([]LineInfo, error) {
	return nil, nil
}

func bunnyPayloadFromRecord(r Record) (map[string]any, error) {
	typ := strings.ToUpper(strings.TrimSpace(r.Type))
	typeID, ok := bunnyNameToType[typ]
	if !ok {
		return nil, fmt.Errorf("Bunny DNS 不支持 %s 记录类型", typ)
	}
	name := strings.TrimSpace(r.Name)
	if name == "@" {
		name = ""
	}
	ttl := r.TTL
	if ttl <= 0 {
		ttl = 600
	}
	rec := bunnyRecord{Type: typeID, Name: name, TTL: ttl, Value: strings.TrimSpace(r.Content)}
	switch typ {
	case "MX":
		rec.Priority = r.Priority
	case "CAA":
		fields := strings.Fields(r.Content)
		if len(fields) >= 3 {
			rec.Flags, _ = strconv.Atoi(fields[0])
			rec.Tag = fields[1]
			rec.Value = strings.Join(fields[2:], " ")
		}
	case "SRV":
		fields := strings.Fields(r.Content)
		rec.Priority = r.Priority
		if len(fields) >= 3 {
			rec.Weight, _ = strconv.Atoi(fields[0])
			rec.Port, _ = strconv.Atoi(fields[1])
			rec.Value = strings.Join(fields[2:], " ")
		}
	case "HTTPS", "SVCB":
		fields := strings.SplitN(r.Content, " ", 2)
		if len(fields) == 2 {
			rec.Priority, _ = strconv.Atoi(fields[0])
			rec.Value = fields[1]
		}
	}
	// Bunny 的 records 接口需要 Id 字段在部分操作中，创建/更新时使用 0。
	payload := map[string]any{
		"Type":  rec.Type,
		"Name":  rec.Name,
		"Value": rec.Value,
		"Ttl":   rec.TTL,
	}
	if rec.Priority != 0 {
		payload["Priority"] = rec.Priority
	}
	if rec.Weight != 0 {
		payload["Weight"] = rec.Weight
	}
	if rec.Port != 0 {
		payload["Port"] = rec.Port
	}
	if rec.Flags != 0 {
		payload["Flags"] = rec.Flags
	}
	if rec.Tag != "" {
		payload["Tag"] = rec.Tag
	}
	return payload, nil
}

func (p *BunnyProvider) CreateRecord(ctx context.Context, zoneID string, zoneName string, r Record) (*Record, error) {
	payload, err := bunnyPayloadFromRecord(r)
	if err != nil {
		return nil, err
	}
	body, err := p.doRequest(ctx, http.MethodPut, "/"+zoneID+"/records", payload)
	if err != nil {
		return nil, err
	}
	var created bunnyRecord
	if err := json.Unmarshal(body, &created); err == nil && created.ID != 0 {
		r.ID = strconv.Itoa(created.ID)
	}
	r.ZoneID = zoneID
	r.ZoneName = zoneName
	r.Type = strings.ToUpper(strings.TrimSpace(r.Type))
	return &r, nil
}

func (p *BunnyProvider) UpdateRecord(ctx context.Context, zoneID string, zoneName string, r Record) (*Record, error) {
	payload, err := bunnyPayloadFromRecord(r)
	if err != nil {
		return nil, err
	}
	if _, err := p.doRequest(ctx, http.MethodPost, "/"+zoneID+"/records/"+r.ID, payload); err != nil {
		return nil, err
	}
	r.ZoneID = zoneID
	r.ZoneName = zoneName
	r.Type = strings.ToUpper(strings.TrimSpace(r.Type))
	return &r, nil
}

func (p *BunnyProvider) DeleteRecord(ctx context.Context, zoneID string, zoneName string, recordID string) error {
	_, err := p.doRequest(ctx, http.MethodDelete, "/"+zoneID+"/records/"+recordID, nil)
	return err
}
