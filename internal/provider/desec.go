package provider

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

const desecEndpoint = "https://desec.io/api/v1"

var errDesecNotFound = errors.New("deSEC 资源不存在")

type DESECProvider struct {
	client    *http.Client
	apiToken  string
	accountID string
}

func NewDESECProvider(client *http.Client, token, accountID string) *DESECProvider {
	return &DESECProvider{client: client, apiToken: token, accountID: accountID}
}

func (p *DESECProvider) doRequest(ctx context.Context, method, pathOrURL string, body any) ([]byte, http.Header, error) {
	var bodyReader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return nil, nil, err
		}
		bodyReader = bytes.NewReader(data)
	}
	reqURL := pathOrURL
	if !strings.HasPrefix(reqURL, "http://") && !strings.HasPrefix(reqURL, "https://") {
		reqURL = desecEndpoint + pathOrURL
	}
	req, err := http.NewRequestWithContext(ctx, method, reqURL, bodyReader)
	if err != nil {
		return nil, nil, err
	}
	req.Header.Set("Authorization", "Token "+p.apiToken)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/json")
	resp, err := p.client.Do(req)
	if err != nil {
		return nil, nil, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, resp.Header, err
	}
	if resp.StatusCode == http.StatusNotFound {
		return nil, resp.Header, errDesecNotFound
	}
	if resp.StatusCode >= 400 {
		return nil, resp.Header, fmt.Errorf("deSEC 错误 [%d]: %s", resp.StatusCode, string(data))
	}
	return data, resp.Header, nil
}

func desecNextLink(header http.Header) string {
	for _, value := range header.Values("Link") {
		for _, part := range strings.Split(value, ",") {
			part = strings.TrimSpace(part)
			if !strings.Contains(part, `rel="next"`) {
				continue
			}
			start := strings.Index(part, "<")
			end := strings.Index(part, ">")
			if start >= 0 && end > start {
				return part[start+1 : end]
			}
		}
	}
	return ""
}

func (p *DESECProvider) TestConnection(ctx context.Context) error {
	_, _, err := p.doRequest(ctx, http.MethodGet, "/domains/", nil)
	return err
}

func (p *DESECProvider) ListZones(ctx context.Context) ([]Zone, error) {
	zones := make([]Zone, 0)
	next := "/domains/"
	for next != "" {
		body, header, err := p.doRequest(ctx, http.MethodGet, next, nil)
		if err != nil {
			return nil, err
		}
		var parsed []struct {
			Name string `json:"name"`
		}
		if err := json.Unmarshal(body, &parsed); err != nil {
			return nil, fmt.Errorf("解析 deSEC 域名列表失败: %w", err)
		}
		for _, d := range parsed {
			zones = append(zones, Zone{
				ID:         d.Name,
				Name:       d.Name,
				Status:     "active",
				Provider:   "desec",
				AccountID:  p.accountID,
				AccessType: "NS",
			})
		}
		next = desecNextLink(header)
	}
	return zones, nil
}

type desecRRset struct {
	Subname string   `json:"subname"`
	Type    string   `json:"type"`
	TTL     int      `json:"ttl"`
	Records []string `json:"records"`
}

func desecAPISubname(subname string) string {
	if strings.TrimSpace(subname) == "" {
		return "@"
	}
	return subname
}

func desecRRsetPath(zoneName, subname, typ string) string {
	return fmt.Sprintf("/domains/%s/rrsets/%s/%s/", url.PathEscape(zoneName), url.PathEscape(desecAPISubname(subname)), url.PathEscape(strings.ToUpper(typ)))
}

func desecParseValue(typ, value string) (int, string) {
	typ = strings.ToUpper(typ)
	if typ == "TXT" {
		if unquoted, err := strconv.Unquote(value); err == nil {
			return 0, unquoted
		}
		return 0, value
	}
	priority, rest := splitPriorityContent(typ, value)
	if typ == "CNAME" || typ == "NS" {
		return priority, strings.TrimSuffix(rest, ".")
	}
	if typ == "MX" || typ == "SRV" {
		fields := strings.Fields(rest)
		if len(fields) > 0 {
			fields[len(fields)-1] = strings.TrimSuffix(fields[len(fields)-1], ".")
			rest = strings.Join(fields, " ")
		}
	}
	return priority, rest
}

func desecFormatValue(typ string, priority int, content string) string {
	typ = strings.ToUpper(typ)
	content = strings.TrimSpace(content)
	switch typ {
	case "TXT":
		if len(content) >= 2 && strings.HasPrefix(content, `"`) && strings.HasSuffix(content, `"`) {
			return content
		}
		return strconv.Quote(content)
	case "CNAME", "NS", "PTR":
		if content != "" && !strings.HasSuffix(content, ".") {
			return content + "."
		}
		return content
	case "MX", "SRV":
		fields := strings.Fields(content)
		if priority > 0 && !(len(fields) > 0 && fields[0] == strconv.Itoa(priority)) {
			content = fmt.Sprintf("%d %s", priority, content)
			fields = strings.Fields(content)
		} else if len(fields) > 0 {
			if first, err := strconv.Atoi(fields[0]); err == nil && first >= 0 && len(fields) >= 2 {
				priority = first
			}
		}
		if len(fields) > 0 {
			last := fields[len(fields)-1]
			if !strings.HasSuffix(last, ".") {
				fields[len(fields)-1] = last + "."
				content = strings.Join(fields, " ")
			}
		}
		return content
	default:
		return content
	}
}

func (p *DESECProvider) getRRset(ctx context.Context, zoneName, subname, typ string) (*desecRRset, bool, error) {
	body, _, err := p.doRequest(ctx, http.MethodGet, desecRRsetPath(zoneName, subname, typ), nil)
	if errors.Is(err, errDesecNotFound) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	var rrset desecRRset
	if err := json.Unmarshal(body, &rrset); err != nil {
		return nil, false, err
	}
	return &rrset, true, nil
}

func (p *DESECProvider) upsertRRset(ctx context.Context, zoneName, subname, typ string, ttl int, records []string) error {
	if ttl <= 0 {
		ttl = 3600
	}
	typ = strings.ToUpper(typ)
	_, exists, err := p.getRRset(ctx, zoneName, subname, typ)
	if err != nil {
		return err
	}
	if exists {
		payload := map[string]any{"subname": subname, "type": typ, "ttl": ttl, "records": records}
		_, _, err = p.doRequest(ctx, http.MethodPut, desecRRsetPath(zoneName, subname, typ), payload)
		return err
	}
	payload := map[string]any{"subname": subname, "type": typ, "ttl": ttl, "records": records}
	_, _, err = p.doRequest(ctx, http.MethodPost, fmt.Sprintf("/domains/%s/rrsets/", url.PathEscape(zoneName)), payload)
	return err
}

func (p *DESECProvider) deleteRRset(ctx context.Context, zoneName, subname, typ string) error {
	_, _, err := p.doRequest(ctx, http.MethodDelete, desecRRsetPath(zoneName, subname, typ), nil)
	if errors.Is(err, errDesecNotFound) {
		return nil
	}
	return err
}

type desecRecordID struct {
	Subname string `json:"s"`
	Type    string `json:"t"`
	Value   string `json:"v"`
}

func encodeDESECRecordID(subname, typ, rawValue string) string {
	data, _ := json.Marshal(desecRecordID{Subname: subname, Type: strings.ToUpper(typ), Value: rawValue})
	return base64.RawURLEncoding.EncodeToString(data)
}

func decodeDESECRecordID(id string) (desecRecordID, error) {
	var out desecRecordID
	data, err := base64.RawURLEncoding.DecodeString(id)
	if err != nil {
		return out, fmt.Errorf("deSEC 记录 ID 无效")
	}
	if err := json.Unmarshal(data, &out); err != nil {
		return out, fmt.Errorf("deSEC 记录 ID 无效")
	}
	if strings.TrimSpace(out.Type) == "" {
		return out, fmt.Errorf("deSEC 记录 ID 无效")
	}
	return out, nil
}

func (p *DESECProvider) ListRecords(ctx context.Context, zoneID string, zoneName string) ([]Record, error) {
	records := make([]Record, 0)
	next := fmt.Sprintf("/domains/%s/rrsets/", url.PathEscape(zoneName))
	for next != "" {
		body, header, err := p.doRequest(ctx, http.MethodGet, next, nil)
		if err != nil {
			return nil, err
		}
		var rrsets []desecRRset
		if err := json.Unmarshal(body, &rrsets); err != nil {
			return nil, fmt.Errorf("解析 deSEC 解析记录失败: %w", err)
		}
		for _, rrset := range rrsets {
			typ := strings.ToUpper(strings.TrimSpace(rrset.Type))
			name := strings.TrimSpace(rrset.Subname)
			if name == "" {
				name = "@"
			}
			for _, rawValue := range rrset.Records {
				priority, content := desecParseValue(typ, rawValue)
				records = append(records, Record{
					ID:       encodeDESECRecordID(rrset.Subname, typ, rawValue),
					ZoneID:   zoneName,
					ZoneName: zoneName,
					Type:     typ,
					Name:     name,
					Content:  content,
					TTL:      rrset.TTL,
					Priority: priority,
				})
			}
		}
		next = desecNextLink(header)
	}
	return records, nil
}

func (p *DESECProvider) GetSupportLines(ctx context.Context, zoneID string, zoneName string) ([]LineInfo, error) {
	return nil, nil
}

func (p *DESECProvider) CreateRecord(ctx context.Context, zoneID string, zoneName string, r Record) (*Record, error) {
	typ := strings.ToUpper(strings.TrimSpace(r.Type))
	subname := strings.TrimSpace(r.Name)
	if subname == "@" {
		subname = ""
	}
	rawValue := desecFormatValue(typ, r.Priority, r.Content)
	existing, exists, err := p.getRRset(ctx, zoneName, subname, typ)
	if err != nil {
		return nil, err
	}
	records := []string{}
	ttl := r.TTL
	if exists {
		records = append(records, existing.Records...)
		if ttl <= 0 {
			ttl = existing.TTL
		}
	}
	found := false
	for _, v := range records {
		if v == rawValue {
			found = true
			break
		}
	}
	if !found {
		records = append(records, rawValue)
	}
	if err := p.upsertRRset(ctx, zoneName, subname, typ, ttl, records); err != nil {
		return nil, err
	}
	r.ID = encodeDESECRecordID(subname, typ, rawValue)
	r.ZoneID = zoneName
	r.ZoneName = zoneName
	r.Type = typ
	return &r, nil
}

func (p *DESECProvider) UpdateRecord(ctx context.Context, zoneID string, zoneName string, r Record) (*Record, error) {
	oldID, err := decodeDESECRecordID(r.ID)
	if err != nil {
		return nil, err
	}
	newSubname := strings.TrimSpace(r.Name)
	if newSubname == "@" {
		newSubname = ""
	}
	newType := strings.ToUpper(strings.TrimSpace(r.Type))
	newRawValue := desecFormatValue(newType, r.Priority, r.Content)

	if oldID.Subname == newSubname && strings.ToUpper(oldID.Type) == newType {
		existing, exists, err := p.getRRset(ctx, zoneName, newSubname, newType)
		if err != nil {
			return nil, err
		}
		records := []string{}
		ttl := r.TTL
		if exists {
			records = append(records, existing.Records...)
			if ttl <= 0 {
				ttl = existing.TTL
			}
		}
		replaced := false
		for i, v := range records {
			if v == oldID.Value {
				records[i] = newRawValue
				replaced = true
				break
			}
		}
		if !replaced {
			records = append(records, newRawValue)
		}
		if err := p.upsertRRset(ctx, zoneName, newSubname, newType, ttl, records); err != nil {
			return nil, err
		}
	} else {
		oldRRset, oldExists, err := p.getRRset(ctx, zoneName, oldID.Subname, oldID.Type)
		if err != nil {
			return nil, err
		}
		if oldExists {
			remaining := make([]string, 0, len(oldRRset.Records))
			for _, v := range oldRRset.Records {
				if v != oldID.Value {
					remaining = append(remaining, v)
				}
			}
			if len(remaining) == 0 {
				if err := p.deleteRRset(ctx, zoneName, oldID.Subname, oldID.Type); err != nil {
					return nil, err
				}
			} else if err := p.upsertRRset(ctx, zoneName, oldID.Subname, oldID.Type, oldRRset.TTL, remaining); err != nil {
				return nil, err
			}
		}
		newRRset, newExists, err := p.getRRset(ctx, zoneName, newSubname, newType)
		if err != nil {
			return nil, err
		}
		records := []string{}
		ttl := r.TTL
		if newExists {
			records = append(records, newRRset.Records...)
			if ttl <= 0 {
				ttl = newRRset.TTL
			}
		}
		found := false
		for _, v := range records {
			if v == newRawValue {
				found = true
				break
			}
		}
		if !found {
			records = append(records, newRawValue)
		}
		if err := p.upsertRRset(ctx, zoneName, newSubname, newType, ttl, records); err != nil {
			return nil, err
		}
	}

	r.ID = encodeDESECRecordID(newSubname, newType, newRawValue)
	r.ZoneID = zoneName
	r.ZoneName = zoneName
	r.Type = newType
	return &r, nil
}

func (p *DESECProvider) DeleteRecord(ctx context.Context, zoneID string, zoneName string, recordID string) error {
	rid, err := decodeDESECRecordID(recordID)
	if err != nil {
		return err
	}
	rrset, exists, err := p.getRRset(ctx, zoneName, rid.Subname, rid.Type)
	if err != nil {
		return err
	}
	if !exists {
		return nil
	}
	remaining := make([]string, 0, len(rrset.Records))
	for _, v := range rrset.Records {
		if v != rid.Value {
			remaining = append(remaining, v)
		}
	}
	if len(remaining) == 0 {
		return p.deleteRRset(ctx, zoneName, rid.Subname, rid.Type)
	}
	return p.upsertRRset(ctx, zoneName, rid.Subname, rid.Type, rrset.TTL, remaining)
}
