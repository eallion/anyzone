package provider

import (
	"context"
	"crypto/hmac"
	"crypto/sha1"
	"encoding/base64"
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
	aliyunEndpoint           = "https://alidns.aliyuncs.com"
	aliyunESADefaultEndpoint = "https://esa.cn-hangzhou.aliyuncs.com"
)

type AliyunProvider struct {
	client          *http.Client
	accessKeyId     string
	accessKeySecret string
	accountID       string
	providerType    string // "aliyun" 或 "aliyun_esa"
	region          string
}

func NewAliyunProvider(client *http.Client, ak, sk, accountID string, providerType string) *AliyunProvider {
	if providerType == "" {
		providerType = "aliyun"
	}
	return &AliyunProvider{
		client:          client,
		accessKeyId:     ak,
		accessKeySecret: sk,
		accountID:       accountID,
		providerType:    providerType,
	}
}

func (p *AliyunProvider) SetRegion(region string) {
	p.region = strings.TrimSpace(region)
}

func (p *AliyunProvider) getESAEndpoint() string {
	if p.region != "" {
		return fmt.Sprintf("https://esa.%s.aliyuncs.com", p.region)
	}
	return aliyunESADefaultEndpoint
}

func specialUrlEncode(s string) string {
	res := url.QueryEscape(s)
	res = strings.ReplaceAll(res, "+", "%20")
	res = strings.ReplaceAll(res, "*", "%2A")
	res = strings.ReplaceAll(res, "%7E", "~")
	return res
}

func (p *AliyunProvider) sign(params map[string]string) string {
	keys := make([]string, 0, len(params))
	for k := range params {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	var canonicalizedQuery strings.Builder
	for i, k := range keys {
		if i > 0 {
			canonicalizedQuery.WriteString("&")
		}
		canonicalizedQuery.WriteString(specialUrlEncode(k))
		canonicalizedQuery.WriteString("=")
		canonicalizedQuery.WriteString(specialUrlEncode(params[k]))
	}

	stringToSign := "GET&%2F&" + specialUrlEncode(canonicalizedQuery.String())
	mac := hmac.New(sha1.New, []byte(p.accessKeySecret+"&"))
	mac.Write([]byte(stringToSign))
	return base64.StdEncoding.EncodeToString(mac.Sum(nil))
}

func (p *AliyunProvider) doRequest(ctx context.Context, action string, extraParams map[string]string) ([]byte, error) {
	params := map[string]string{
		"Format":           "JSON",
		"Version":          "2015-01-09",
		"AccessKeyId":      p.accessKeyId,
		"SignatureMethod":  "HMAC-SHA1",
		"Timestamp":        time.Now().UTC().Format("2006-01-02T15:04:05Z"),
		"SignatureVersion": "1.0",
		"SignatureNonce":   strconv.FormatInt(time.Now().UnixNano(), 10),
		"Action":           action,
	}

	for k, v := range extraParams {
		params[k] = v
	}

	params["Signature"] = p.sign(params)

	uv := url.Values{}
	for k, v := range params {
		uv.Set(k, v)
	}

	reqURL := fmt.Sprintf("%s/?%s", aliyunEndpoint, uv.Encode())
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, reqURL, nil)
	if err != nil {
		return nil, err
	}

	resp, err := p.client.Do(req)
	if err != nil {
		if urlErr, ok := err.(*url.Error); ok {
			return nil, fmt.Errorf("阿里云网络请求失败: %v", urlErr.Err)
		}
		return nil, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	var errResp struct {
		Code      string `json:"Code"`
		Message   string `json:"Message"`
		RequestId string `json:"RequestId"`
	}
	if err := json.Unmarshal(body, &errResp); err == nil && errResp.Code != "" {
		return nil, fmt.Errorf("阿里云 API 错误 [%s]: %s", errResp.Code, errResp.Message)
	}

	return body, nil
}

func (p *AliyunProvider) doESARequest(ctx context.Context, action string, extraParams map[string]string) ([]byte, error) {
	params := map[string]string{
		"Format":           "JSON",
		"Version":          "2024-09-10",
		"AccessKeyId":      p.accessKeyId,
		"SignatureMethod":  "HMAC-SHA1",
		"Timestamp":        time.Now().UTC().Format("2006-01-02T15:04:05Z"),
		"SignatureVersion": "1.0",
		"SignatureNonce":   strconv.FormatInt(time.Now().UnixNano(), 10),
		"Action":           action,
	}

	for k, v := range extraParams {
		params[k] = v
	}

	params["Signature"] = p.sign(params)

	uv := url.Values{}
	for k, v := range params {
		uv.Set(k, v)
	}

	endpoint := p.getESAEndpoint()
	reqURL := fmt.Sprintf("%s/?%s", endpoint, uv.Encode())
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, reqURL, nil)
	if err != nil {
		return nil, err
	}

	resp, err := p.client.Do(req)
	if err != nil {
		if urlErr, ok := err.(*url.Error); ok {
			return nil, fmt.Errorf("阿里云 ESA 网络请求失败: %v", urlErr.Err)
		}
		return nil, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	var errResp struct {
		Code      string `json:"Code"`
		Message   string `json:"Message"`
		RequestId string `json:"RequestId"`
	}
	if err := json.Unmarshal(body, &errResp); err == nil && errResp.Code != "" {
		return nil, fmt.Errorf("阿里云 ESA API 错误 [%s]: %s", errResp.Code, errResp.Message)
	}

	return body, nil
}

func (p *AliyunProvider) TestConnection(ctx context.Context) error {
	if p.providerType == "aliyun_esa" {
		_, esaErr := p.doESARequest(ctx, "ListSites", map[string]string{"PageSize": "1"})
		return esaErr
	}
	_, err := p.doRequest(ctx, "DescribeDomains", map[string]string{"PageSize": "1"})
	return err
}

type aliyunDomainListResp struct {
	Domains struct {
		Domain []struct {
			DomainId   string `json:"DomainId"`
			DomainName string `json:"DomainName"`
		} `json:"Domain"`
	} `json:"Domains"`
}

func (p *AliyunProvider) ListZones(ctx context.Context) ([]Zone, error) {
	zones := make([]Zone, 0)

	if p.providerType == "aliyun_esa" {
		for page := 1; page <= 100; page++ {
			rawESA, errESA := p.doESARequest(ctx, "ListSites", map[string]string{
				"PageSize":   "50",
				"PageNumber": strconv.Itoa(page),
			})
			if errESA != nil {
				return nil, errESA
			}
			var parsedESA struct {
				Sites []struct {
					SiteId         int64  `json:"SiteId"`
					SiteName       string `json:"SiteName"`
					Status         string `json:"Status"`
					AccessType     string `json:"AccessType"`
					NameServerList string `json:"NameServerList"`
				} `json:"Sites"`
			}
			if jsonErr := json.Unmarshal(rawESA, &parsedESA); jsonErr != nil {
				return nil, fmt.Errorf("解析 ESA 站点列表失败: %w", jsonErr)
			}
			for _, site := range parsedESA.Sites {
				accessType := strings.ToUpper(strings.TrimSpace(site.AccessType))
				if accessType == "" {
					accessType = "NS"
				}
				var nsList []string
				if site.NameServerList != "" {
					for _, n := range strings.Split(site.NameServerList, ",") {
						if trimmed := strings.TrimSpace(n); trimmed != "" {
							nsList = append(nsList, trimmed)
						}
					}
				}
				nsStatus := ""
				if accessType == "CNAME" || strings.ToLower(site.Status) == "active" {
					nsStatus = "matched"
				}
				zones = append(zones, Zone{
					ID: fmt.Sprintf("esa:%d", site.SiteId), Name: site.SiteName, Status: site.Status,
					Provider: "aliyun_esa", AccountID: p.accountID, AccessType: accessType,
					ActualNS: nsList, NSStatus: nsStatus, DetectedProvider: "aliyun_esa",
				})
			}
			if len(parsedESA.Sites) < 50 {
				break
			}
		}
		return zones, nil
	}

	for page := 1; page <= 200; page++ {
		raw, err := p.doRequest(ctx, "DescribeDomains", map[string]string{
			"PageSize":   "50",
			"PageNumber": strconv.Itoa(page),
		})
		if err != nil {
			return nil, err
		}
		var parsed aliyunDomainListResp
		if jsonErr := json.Unmarshal(raw, &parsed); jsonErr != nil {
			return nil, fmt.Errorf("解析云解析 DNS 列表失败: %w", jsonErr)
		}
		for _, d := range parsed.Domains.Domain {
			zones = append(zones, Zone{
				ID: d.DomainName, Name: d.DomainName, Status: "ENABLE",
				Provider: "aliyun", AccountID: p.accountID, AccessType: "NS",
			})
		}
		if len(parsed.Domains.Domain) < 50 {
			break
		}
	}
	return zones, nil
}

func aliyunLineNameFromCode(code string) string {
	if name := mapAliyunLineName(code); name != "" {
		return name
	}
	return code
}

func mapAliyunLineName(code string) string {
	switch strings.ToLower(code) {
	case "default":
		return "默认"
	case "telecom":
		return "中国电信"
	case "unicom":
		return "中国联通"
	case "mobile":
		return "中国移动"
	case "oversea":
		return "境外"
	case "edu":
		return "中国教育网"
	case "drpeng":
		return "鹏博士"
	case "btvn":
		return "广电网"
	default:
		return code
	}
}

type aliyunRecordListResp struct {
	DomainRecords struct {
		Record []struct {
			RecordId        string `json:"RecordId"`
			RR              string `json:"RR"`
			Type            string `json:"Type"`
			Value           string `json:"Value"`
			TTL             int    `json:"TTL"`
			Priority        int    `json:"Priority"`
			Remark          string `json:"Remark"`
			Line            string `json:"Line"`
			LineDisplayName string `json:"LineDisplayName"`
		} `json:"Record"`
	} `json:"DomainRecords"`
}

// GetSupportLines 获取指定域名在当前套餐权限下支持的全部解析线路列表
func (p *AliyunProvider) GetSupportLines(ctx context.Context, zoneID string, zoneName string) ([]LineInfo, error) {
	if p.providerType == "aliyun_esa" || strings.HasPrefix(zoneID, "esa:") {
		return nil, nil
	}

	raw, err := p.doRequest(ctx, "DescribeSupportLines", map[string]string{
		"DomainName": zoneName,
	})
	if err != nil {
		return nil, err
	}

	type rawLine struct {
		LineCode          string `json:"LineCode"`
		LineName          string `json:"LineName"`
		LineDisplayName   string `json:"LineDisplayName"`
		FatherCode        string `json:"FatherCode"`
		DisplayFatherCode string `json:"DisplayFatherCode"`
	}
	var resp struct {
		RecordLines struct {
			RecordLine []rawLine `json:"RecordLine"`
		} `json:"RecordLines"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, err
	}

	items := resp.RecordLines.RecordLine
	if len(items) == 0 {
		return []LineInfo{}, nil
	}
	codes := make(map[string]bool, len(items))
	for _, l := range items {
		if c := strings.TrimSpace(l.LineCode); c != "" {
			codes[c] = true
		}
	}
	parentByIndex := make([]string, len(items))
	childrenByParent := make(map[string][]int)
	for i, l := range items {
		parent := strings.TrimSpace(l.FatherCode)
		if parent == "" || !codes[parent] || parent == strings.TrimSpace(l.LineCode) {
			parent = ""
		}
		parentByIndex[i] = parent
		childrenByParent[parent] = append(childrenByParent[parent], i)
	}

	var build func(parent string, depth int) []LineInfo
	build = func(parent string, depth int) []LineInfo {
		idxList := childrenByParent[parent]
		out := make([]LineInfo, 0, len(idxList))
		for _, i := range idxList {
			l := items[i]
			code := strings.TrimSpace(l.LineCode)
			name := strings.TrimSpace(l.LineName)
			full := strings.TrimSpace(l.LineDisplayName)
			if full == "" {
				full = name
			}
			if name == "" {
				name = full
			}
			if name == "" {
				name = code
			}
			if full == "" {
				full = name
			}
			node := LineInfo{
				ID:       code,
				Key:      code,
				Name:     name,
				FullName: full,
			}
			if depth < 12 {
				node.Children = build(code, depth+1)
				if len(node.Children) == 0 {
					node.Children = nil
				}
			}
			out = append(out, node)
		}
		return out
	}
	return build("", 0), nil
}

func (p *AliyunProvider) ListRecords(ctx context.Context, zoneID string, zoneName string) ([]Record, error) {
	records := make([]Record, 0)

	if strings.HasPrefix(zoneID, "esa:") {
		siteID := strings.TrimPrefix(zoneID, "esa:")
		for page := 1; page <= 200; page++ {
			raw, err := p.doESARequest(ctx, "ListRecords", map[string]string{
				"SiteId":     siteID,
				"PageSize":   "100",
				"PageNumber": strconv.Itoa(page),
			})
			if err != nil {
				return nil, err
			}
			var esaResp struct {
				Records []struct {
					RecordId int64 `json:"RecordId"`
					Data     struct {
						Name  string `json:"RecordName"`
						Type  string `json:"RecordType"`
						Value string `json:"Value"`
						Ttl   int    `json:"Ttl"`
					} `json:"Data"`
					RecordName string `json:"RecordName"`
					RecordType string `json:"RecordType"`
					Value      string `json:"RecordValue"`
					Ttl        int    `json:"Ttl"`
					Comment    string `json:"Comment"`
				} `json:"Records"`
			}
			if err := json.Unmarshal(raw, &esaResp); err != nil {
				return nil, err
			}
			for _, r := range esaResp.Records {
				rName, rType, rVal, rTtl := r.RecordName, r.RecordType, r.Value, r.Ttl
				if rName == "" {
					rName = r.Data.Name
				}
				if rType == "" {
					rType = r.Data.Type
				}
				if rVal == "" {
					rVal = r.Data.Value
				}
				if rTtl == 0 {
					rTtl = r.Data.Ttl
				}
				records = append(records, Record{
					ID: strconv.FormatInt(r.RecordId, 10), ZoneID: zoneID, ZoneName: zoneName,
					Type: rType, Name: rName, Content: rVal, TTL: rTtl, Comment: r.Comment,
				})
			}
			if len(esaResp.Records) < 100 {
				break
			}
		}
		return records, nil
	}

	for page := 1; page <= 200; page++ {
		raw, err := p.doRequest(ctx, "DescribeDomainRecords", map[string]string{
			"DomainName": zoneName,
			"PageSize":   "100",
			"PageNumber": strconv.Itoa(page),
		})
		if err != nil {
			return nil, err
		}
		var parsed aliyunRecordListResp
		if err := json.Unmarshal(raw, &parsed); err != nil {
			return nil, err
		}
		list := parsed.DomainRecords.Record
		for _, r := range list {
			lineCode := r.Line
			if lineCode == "" {
				lineCode = "default"
			}
			lineName := r.LineDisplayName
			if lineName == "" {
				lineName = aliyunLineNameFromCode(lineCode)
			}
			records = append(records, Record{
				ID: r.RecordId, ZoneID: zoneName, ZoneName: zoneName, Type: r.Type,
				Name: r.RR, Content: r.Value, TTL: r.TTL, Priority: r.Priority,
				Comment: r.Remark, Line: lineCode, LineName: lineName,
			})
		}
		if len(list) < 100 {
			break
		}
	}
	return records, nil
}

func (p *AliyunProvider) CreateRecord(ctx context.Context, zoneID string, zoneName string, r Record) (*Record, error) {
	if strings.HasPrefix(zoneID, "esa:") {
		siteID := strings.TrimPrefix(zoneID, "esa:")
		params := map[string]string{
			"SiteId":      siteID,
			"RecordName":  r.Name,
			"RecordType":  r.Type,
			"RecordValue": r.Content,
			"Ttl":         strconv.Itoa(r.TTL),
		}
		if r.Comment != "" {
			params["Comment"] = r.Comment
		}
		raw, err := p.doESARequest(ctx, "CreateRecord", params)
		if err != nil {
			return nil, err
		}

		var resp struct {
			RecordId int64 `json:"RecordId"`
		}
		_ = json.Unmarshal(raw, &resp)
		return &Record{
			ID:       strconv.FormatInt(resp.RecordId, 10),
			ZoneID:   zoneID,
			ZoneName: zoneName,
			Type:     r.Type,
			Name:     r.Name,
			Content:  r.Content,
			TTL:      r.TTL,
			Comment:  r.Comment,
		}, nil
	}

	line := r.Line
	if line == "" {
		line = "default"
	}

	params := map[string]string{
		"DomainName": zoneName,
		"RR":         r.Name,
		"Type":       r.Type,
		"Value":      r.Content,
		"TTL":        strconv.Itoa(r.TTL),
		"Line":       line,
	}
	if r.Priority > 0 {
		params["Priority"] = strconv.Itoa(r.Priority)
	}
	if r.Comment != "" {
		params["Remark"] = r.Comment
	}

	raw, err := p.doRequest(ctx, "AddDomainRecord", params)
	if err != nil {
		return nil, err
	}

	var resp struct {
		RecordId string `json:"RecordId"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, err
	}

	return &Record{
		ID:       resp.RecordId,
		ZoneID:   zoneName,
		ZoneName: zoneName,
		Type:     r.Type,
		Name:     r.Name,
		Content:  r.Content,
		TTL:      r.TTL,
		Priority: r.Priority,
		Comment:  r.Comment,
		Line:     line,
		LineName: aliyunLineNameFromCode(line),
	}, nil
}

func (p *AliyunProvider) UpdateRecord(ctx context.Context, zoneID string, zoneName string, r Record) (*Record, error) {
	if strings.HasPrefix(zoneID, "esa:") {
		params := map[string]string{
			"RecordId":    r.ID,
			"RecordName":  r.Name,
			"RecordType":  r.Type,
			"RecordValue": r.Content,
			"Ttl":         strconv.Itoa(r.TTL),
		}
		if r.Comment != "" {
			params["Comment"] = r.Comment
		}
		_, err := p.doESARequest(ctx, "UpdateRecord", params)
		if err != nil {
			return nil, err
		}
		return &r, nil
	}

	line := r.Line
	if line == "" {
		line = "default"
	}

	params := map[string]string{
		"RecordId": r.ID,
		"RR":       r.Name,
		"Type":     r.Type,
		"Value":    r.Content,
		"TTL":      strconv.Itoa(r.TTL),
		"Line":     line,
	}
	if r.Priority > 0 {
		params["Priority"] = strconv.Itoa(r.Priority)
	}
	if r.Comment != "" {
		params["Remark"] = r.Comment
	}

	_, err := p.doRequest(ctx, "UpdateDomainRecord", params)
	if err != nil {
		return nil, err
	}

	if r.LineName == "" {
		r.LineName = aliyunLineNameFromCode(line)
	}
	return &r, nil
}

func (p *AliyunProvider) DeleteRecord(ctx context.Context, zoneID string, zoneName string, recordID string) error {
	if strings.HasPrefix(zoneID, "esa:") {
		_, err := p.doESARequest(ctx, "DeleteRecord", map[string]string{
			"RecordId": recordID,
		})
		return err
	}

	_, err := p.doRequest(ctx, "DeleteDomainRecord", map[string]string{
		"RecordId": recordID,
	})
	return err
}
