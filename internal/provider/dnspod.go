package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

const dnspodEndpoint = "https://dnsapi.cn"

type DNSPodProvider struct {
	client        *http.Client
	loginToken    string // 格式: "ID,Token"
	accountID     string
	enableEdgeOne bool
}

func NewDNSPodProvider(client *http.Client, tokenID, token, accountID string, enableEdgeOne bool) *DNSPodProvider {
	return &DNSPodProvider{
		client:        client,
		loginToken:    fmt.Sprintf("%s,%s", tokenID, token),
		accountID:     accountID,
		enableEdgeOne: enableEdgeOne,
	}
}

type dpStatusResp struct {
	Status struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"status"`
}

func (p *DNSPodProvider) doRequest(ctx context.Context, action string, extra url.Values) ([]byte, error) {
	form := url.Values{}
	form.Set("login_token", p.loginToken)
	form.Set("format", "json")
	for k, vs := range extra {
		for _, v := range vs {
			form.Add(k, v)
		}
	}

	reqURL := fmt.Sprintf("%s/%s", dnspodEndpoint, action)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, reqURL, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}

	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("User-Agent", "AnyZone/1.0.0 (admin@anyzone.local)")

	resp, err := p.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	bodyStr := strings.TrimSpace(string(body))
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("DNSPod HTTP 状态错误 [%d]: %s", resp.StatusCode, bodyStr)
	}
	if strings.HasPrefix(bodyStr, "<") {
		return nil, fmt.Errorf("DNSPod 接口返回非 JSON 响应 (可能是 Token 错误或接口拦截): %s", bodyStr)
	}

	var statusCheck dpStatusResp
	if err := json.Unmarshal(body, &statusCheck); err == nil {
		if statusCheck.Status.Code != "1" && statusCheck.Status.Code != "" {
			return nil, fmt.Errorf("DNSPod 错误 [%s]: %s", statusCheck.Status.Code, statusCheck.Status.Message)
		}
	}

	return body, nil
}

func (p *DNSPodProvider) TestConnection(ctx context.Context) error {
	_, err := p.doRequest(ctx, "User.Detail", nil)
	return err
}

type dpDomainListResp struct {
	Domains []struct {
		ID     any    `json:"id"`
		Name   string `json:"name"`
		Status string `json:"status"`
	} `json:"domains"`
}

func (p *DNSPodProvider) ListZones(ctx context.Context) ([]Zone, error) {
	zones := make([]Zone, 0)
	seen := make(map[string]bool)
	for _, groupType := range []string{"", "pause"} {
		form := url.Values{}
		if groupType != "" {
			form.Set("type", groupType)
		}
		body, err := p.doRequest(ctx, "Domain.List", form)
		if err != nil {
			if groupType == "pause" {
				break
			}
			return nil, err
		}

		var parsed dpDomainListResp
		if err := json.Unmarshal(body, &parsed); err != nil {
			if groupType == "pause" {
				break
			}
			return nil, err
		}

		for _, d := range parsed.Domains {
			id := anyIDString(d.ID)
			if seen[id] {
				continue
			}
			seen[id] = true
			status := strings.ToLower(strings.TrimSpace(d.Status))
			if status == "" || status == "enable" {
				status = "active"
			}
			zones = append(zones, Zone{
				ID:        id,
				Name:      d.Name,
				Status:    status,
				Provider:  "dnspod",
				AccountID: p.accountID,
			})
		}
	}
	return zones, nil
}

type dpRecordListResp struct {
	Records []struct {
		ID         string `json:"id"`
		Name       string `json:"name"`
		Type       string `json:"type"`
		Value      string `json:"value"`
		TTL        any    `json:"ttl"`
		MX         any    `json:"mx"`
		Remark     string `json:"remark"`
		Line       string `json:"line"`
		RecordLine string `json:"record_line"`
	} `json:"records"`
}

type dpLineCategoryItem struct {
	LineName string               `json:"line_name"`
	LineID   string               `json:"line_id"`
	Useful   bool                 `json:"useful"`
	SubGroup []dpLineCategoryItem `json:"subgroup"`
}

func convertDNSPodLineCategory(items []dpLineCategoryItem, parentID string) []LineInfo {
	out := make([]LineInfo, 0, len(items))
	for _, it := range items {
		lineID := strings.TrimSpace(it.LineID)
		name := strings.TrimSpace(it.LineName)
		if parentID != "" && lineID == parentID {
			out = append(out, convertDNSPodLineCategory(it.SubGroup, lineID)...)
			continue
		}
		children := convertDNSPodLineCategory(it.SubGroup, lineID)
		if !it.Useful && len(children) == 0 {
			continue
		}
		if name == "" && lineID == "" && len(children) == 0 {
			continue
		}
		if name == "" {
			name = lineID
		}
		if lineID == "" && len(children) == 0 {
			continue
		}
		node := LineInfo{
			ID:       name,
			Key:      lineID,
			Name:     name,
			FullName: name,
		}
		if lineID == "" && len(children) > 0 {
			// 无 line_id 的父项为分组标题（如“自定义线路”），不可直接选择。
			node.ID = ""
		}
		if len(children) > 0 {
			node.Children = children
		}
		out = append(out, node)
	}
	return out
}

// GetSupportLines 获取指定域名在当前套餐权限下支持的全部解析线路列表
func (p *DNSPodProvider) GetSupportLines(ctx context.Context, zoneID string, zoneName string) ([]LineInfo, error) {
	form := url.Values{}
	form.Set("domain_id", zoneID)

	body, err := p.doRequest(ctx, "Record.Line.Category", form)
	if err == nil {
		var resp struct {
			Data []dpLineCategoryItem `json:"data"`
		}
		if jsonErr := json.Unmarshal(body, &resp); jsonErr == nil {
			tree := convertDNSPodLineCategory(resp.Data, "")
			if len(tree) > 0 {
				return tree, nil
			}
		}
	}

	// 回退：旧接口平铺线路列表
	body, err = p.doRequest(ctx, "Record.Line", form)
	if err != nil {
		return nil, err
	}

	var resp struct {
		Lines []string `json:"lines"`
	}
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, err
	}
	lines := make([]LineInfo, 0, len(resp.Lines))
	for _, l := range resp.Lines {
		lines = append(lines, LineInfo{ID: l, Key: l, Name: l, FullName: l})
	}
	return lines, nil
}

func (p *DNSPodProvider) ListRecords(ctx context.Context, zoneID string, zoneName string) ([]Record, error) {
	form := url.Values{}
	form.Set("domain_id", zoneID)
	form.Set("length", "3000")

	body, err := p.doRequest(ctx, "Record.List", form)
	if err != nil {
		return nil, err
	}

	var parsed dpRecordListResp
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, err
	}

	records := make([]Record, len(parsed.Records))
	for i, r := range parsed.Records {
		ttlInt, _ := strconv.Atoi(fmt.Sprintf("%v", r.TTL))
		mxInt, _ := strconv.Atoi(fmt.Sprintf("%v", r.MX))

		line := r.Line
		if line == "" {
			line = r.RecordLine
		}
		if line == "" {
			line = "默认"
		}

		records[i] = Record{
			ID:       r.ID,
			ZoneID:   zoneID,
			ZoneName: zoneName,
			Type:     r.Type,
			Name:     r.Name,
			Content:  r.Value,
			TTL:      ttlInt,
			Priority: mxInt,
			Comment:  r.Remark,
			Line:     line,
			LineName: line,
		}
	}
	return records, nil
}

func (p *DNSPodProvider) CreateRecord(ctx context.Context, zoneID string, zoneName string, r Record) (*Record, error) {
	line := r.Line
	if line == "" {
		line = "默认"
	}

	form := url.Values{}
	form.Set("domain_id", zoneID)
	form.Set("sub_domain", r.Name)
	form.Set("record_type", r.Type)
	form.Set("record_line", line)
	form.Set("value", r.Content)
	if r.TTL > 0 {
		form.Set("ttl", strconv.Itoa(r.TTL))
	}
	if r.Priority > 0 {
		form.Set("mx", strconv.Itoa(r.Priority))
	}

	body, err := p.doRequest(ctx, "Record.Create", form)
	if err != nil {
		return nil, err
	}

	var resp struct {
		Record struct {
			ID any `json:"id"`
		} `json:"record"`
	}
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, err
	}

	r.ID = anyIDString(resp.Record.ID)
	r.ZoneID = zoneID
	r.ZoneName = zoneName
	r.Line = line
	r.LineName = line
	return &r, nil
}

func (p *DNSPodProvider) UpdateRecord(ctx context.Context, zoneID string, zoneName string, r Record) (*Record, error) {
	line := r.Line
	if line == "" {
		line = "默认"
	}

	form := url.Values{}
	form.Set("domain_id", zoneID)
	form.Set("record_id", r.ID)
	form.Set("sub_domain", r.Name)
	form.Set("record_type", r.Type)
	form.Set("record_line", line)
	form.Set("value", r.Content)
	if r.TTL > 0 {
		form.Set("ttl", strconv.Itoa(r.TTL))
	}
	if r.Priority > 0 {
		form.Set("mx", strconv.Itoa(r.Priority))
	}

	_, err := p.doRequest(ctx, "Record.Modify", form)
	if err != nil {
		return nil, err
	}

	r.Line = line
	r.LineName = line
	return &r, nil
}

func (p *DNSPodProvider) DeleteRecord(ctx context.Context, zoneID string, zoneName string, recordID string) error {
	form := url.Values{}
	form.Set("domain_id", zoneID)
	form.Set("record_id", recordID)

	_, err := p.doRequest(ctx, "Record.Remove", form)
	return err
}
