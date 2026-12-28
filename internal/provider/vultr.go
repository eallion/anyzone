package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

const vultrEndpoint = "https://api.vultr.com/v2"

type VultrProvider struct {
	client    *http.Client
	apiToken  string
	accountID string
}

func NewVultrProvider(client *http.Client, token, accountID string) *VultrProvider {
	return &VultrProvider{client: client, apiToken: token, accountID: accountID}
}

func (p *VultrProvider) doRequest(ctx context.Context, method, path string, body any) ([]byte, error) {
	var bodyReader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		bodyReader = bytes.NewReader(data)
	}
	reqURL := vultrEndpoint + path
	if strings.HasPrefix(path, "http://") || strings.HasPrefix(path, "https://") {
		reqURL = path
	}
	req, err := http.NewRequestWithContext(ctx, method, reqURL, bodyReader)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+p.apiToken)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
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
		return nil, fmt.Errorf("Vultr 错误 [%d]: %s", resp.StatusCode, string(data))
	}
	return data, nil
}

func vultrNextPath(next string) string {
	next = strings.TrimSpace(next)
	if next == "" {
		return ""
	}
	u, err := url.Parse(next)
	if err != nil {
		return ""
	}
	path := strings.TrimPrefix(u.Path, "/v2")
	if u.RawQuery != "" {
		path += "?" + u.RawQuery
	}
	return path
}

func (p *VultrProvider) TestConnection(ctx context.Context) error {
	_, err := p.doRequest(ctx, http.MethodGet, "/domains?per_page=1", nil)
	return err
}

func (p *VultrProvider) ListZones(ctx context.Context) ([]Zone, error) {
	zones := make([]Zone, 0)
	path := "/domains?per_page=100"
	for path != "" {
		body, err := p.doRequest(ctx, http.MethodGet, path, nil)
		if err != nil {
			return nil, err
		}
		var parsed struct {
			Domains []struct {
				Domain string `json:"domain"`
			} `json:"domains"`
			Meta struct {
				Links struct {
					Next string `json:"next"`
				} `json:"links"`
			} `json:"meta"`
		}
		if err := json.Unmarshal(body, &parsed); err != nil {
			return nil, fmt.Errorf("解析 Vultr 域名列表失败: %w", err)
		}
		for _, d := range parsed.Domains {
			zones = append(zones, Zone{
				ID:         d.Domain,
				Name:       d.Domain,
				Status:     "active",
				Provider:   "vultr",
				AccountID:  p.accountID,
				AccessType: "NS",
			})
		}
		path = vultrNextPath(parsed.Meta.Links.Next)
	}
	return zones, nil
}

func normalizeVultrRecordName(name, zoneName string) string {
	n := strings.ToLower(strings.TrimSpace(name))
	n = strings.TrimSuffix(n, ".")
	z := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(zoneName), "."))
	if n == "" || n == "@" || n == z {
		return "@"
	}
	if z != "" && strings.HasSuffix(n, "."+z) {
		return strings.TrimSuffix(n, "."+z)
	}
	return n
}

func vultrAPIName(name string) string {
	name = strings.TrimSpace(name)
	if name == "@" {
		return ""
	}
	return name
}

func (p *VultrProvider) ListRecords(ctx context.Context, zoneID string, zoneName string) ([]Record, error) {
	records := make([]Record, 0)
	path := fmt.Sprintf("/domains/%s/records?per_page=100", url.PathEscape(zoneName))
	for path != "" {
		body, err := p.doRequest(ctx, http.MethodGet, path, nil)
		if err != nil {
			return nil, err
		}
		var parsed struct {
			Records []struct {
				ID       string `json:"id"`
				Type     string `json:"type"`
				Name     string `json:"name"`
				Data     string `json:"data"`
				Priority int    `json:"priority"`
				TTL      int    `json:"ttl"`
			} `json:"records"`
			Meta struct {
				Links struct {
					Next string `json:"next"`
				} `json:"links"`
			} `json:"meta"`
		}
		if err := json.Unmarshal(body, &parsed); err != nil {
			return nil, fmt.Errorf("解析 Vultr 解析记录失败: %w", err)
		}
		for _, r := range parsed.Records {
			records = append(records, Record{
				ID:       r.ID,
				ZoneID:   zoneName,
				ZoneName: zoneName,
				Type:     strings.ToUpper(strings.TrimSpace(r.Type)),
				Name:     normalizeVultrRecordName(r.Name, zoneName),
				Content:  r.Data,
				TTL:      r.TTL,
				Priority: r.Priority,
			})
		}
		path = vultrNextPath(parsed.Meta.Links.Next)
	}
	return records, nil
}

func (p *VultrProvider) GetSupportLines(ctx context.Context, zoneID string, zoneName string) ([]LineInfo, error) {
	return nil, nil
}

func (p *VultrProvider) CreateRecord(ctx context.Context, zoneID string, zoneName string, r Record) (*Record, error) {
	typ := strings.ToUpper(strings.TrimSpace(r.Type))
	payload := map[string]any{
		"name": vultrAPIName(r.Name),
		"type": typ,
		"data": r.Content,
	}
	if r.TTL > 0 {
		payload["ttl"] = r.TTL
	}
	if r.Priority > 0 {
		payload["priority"] = r.Priority
	}
	body, err := p.doRequest(ctx, http.MethodPost, fmt.Sprintf("/domains/%s/records", url.PathEscape(zoneName)), payload)
	if err != nil {
		return nil, err
	}
	var resp struct {
		Record struct {
			ID string `json:"id"`
		} `json:"record"`
	}
	_ = json.Unmarshal(body, &resp)
	r.ID = resp.Record.ID
	r.ZoneID = zoneName
	r.ZoneName = zoneName
	r.Type = typ
	return &r, nil
}

func (p *VultrProvider) UpdateRecord(ctx context.Context, zoneID string, zoneName string, r Record) (*Record, error) {
	typ := strings.ToUpper(strings.TrimSpace(r.Type))
	payload := map[string]any{
		"name": vultrAPIName(r.Name),
		"data": r.Content,
		"ttl":  r.TTL,
	}
	if r.Priority > 0 {
		payload["priority"] = r.Priority
	} else if typ == "MX" || typ == "SRV" {
		payload["priority"] = 0
	}
	if _, err := p.doRequest(ctx, http.MethodPatch, fmt.Sprintf("/domains/%s/records/%s", url.PathEscape(zoneName), url.PathEscape(r.ID)), payload); err != nil {
		return nil, err
	}
	r.ZoneID = zoneName
	r.ZoneName = zoneName
	r.Type = typ
	return &r, nil
}

func (p *VultrProvider) DeleteRecord(ctx context.Context, zoneID string, zoneName string, recordID string) error {
	_, err := p.doRequest(ctx, http.MethodDelete, fmt.Sprintf("/domains/%s/records/%s", url.PathEscape(zoneName), url.PathEscape(recordID)), nil)
	return err
}
