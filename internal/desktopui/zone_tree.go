package desktopui

import (
	"fmt"
	"sort"
	"strings"

	"anyzone/internal/core/config"
	"anyzone/internal/core/dnsutil"
	"anyzone/internal/provider"
)

type ZoneRow struct {
	Key              string
	Zone             provider.Zone
	AccountID        string
	AccountName      string
	Status           string
	RawStatus        string
	DetectedProvider string
	Info             dnsutil.NSCheckResult
	HasInfo          bool
	AccessType       string
	Meta             provider.ProviderMeta
	HasMeta          bool
}

type ZoneGroup struct {
	Account config.Account
	Rows    []ZoneRow
}

type ZoneTree struct {
	Rows   []ZoneRow
	ByKey  map[string]ZoneRow
	Groups []ZoneGroup
}

func zoneKey(z provider.Zone) string {
	return fmt.Sprintf("%s:%s", z.AccountID, z.Name)
}

func zoneKeyFor(accountID, name string) string {
	return fmt.Sprintf("%s:%s", accountID, name)
}

func metaMap(metas []provider.ProviderMeta) map[string]provider.ProviderMeta {
	out := make(map[string]provider.ProviderMeta, len(metas))
	for _, m := range metas {
		out[m.Key] = m
	}
	return out
}

// buildZoneRows 按厂商 API 返回的原始结果构建账号-域名行，不做跨厂商去重。
func buildZoneRows(accounts []config.Account, zones []provider.Zone, nsCache map[string]dnsutil.NSCheckResult, metaByKey map[string]provider.ProviderMeta) []ZoneRow {
	accountSet := make(map[string]bool, len(accounts))
	for _, acc := range accounts {
		accountSet[acc.ID] = true
	}
	rows := make([]ZoneRow, 0, len(zones))
	for _, z := range zones {
		name := strings.TrimSpace(z.Name)
		if name == "" || !accountSet[z.AccountID] {
			continue
		}
		z.Name = name
		key := zoneKey(z)
		info, hasInfo := nsCache[key]
		rawStatus := "pending"
		if hasInfo && info.Status != "" {
			rawStatus = info.Status
		}
		meta, hasMeta := metaByKey[z.Provider]
		accessType := strings.ToUpper(strings.TrimSpace(z.AccessType))
		cnameCapable := accessType == "CNAME" || (hasMeta && meta.SupportsCNAME)
		status := rawStatus
		if rawStatus == "mismatched" && cnameCapable {
			status = "matched"
		}
		detected := ""
		if hasInfo {
			detected = info.DetectedProvider
		}
		rows = append(rows, ZoneRow{
			Key:              key,
			Zone:             z,
			AccountID:        z.AccountID,
			AccountName:      z.AccountName,
			Status:           status,
			RawStatus:        rawStatus,
			DetectedProvider: detected,
			Info:             info,
			HasInfo:          hasInfo,
			AccessType:       accessType,
			Meta:             meta,
			HasMeta:          hasMeta,
		})
	}
	return rows
}

func buildZoneTree(accounts []config.Account, zones []provider.Zone, nsCache map[string]dnsutil.NSCheckResult, metaByKey map[string]provider.ProviderMeta) ZoneTree {
	rows := buildZoneRows(accounts, zones, nsCache, metaByKey)
	byAccount := make(map[string][]ZoneRow, len(accounts))
	byKey := make(map[string]ZoneRow, len(rows))
	for _, row := range rows {
		byAccount[row.AccountID] = append(byAccount[row.AccountID], row)
		byKey[row.Key] = row
	}
	groups := make([]ZoneGroup, 0, len(accounts))
	for _, acc := range accounts {
		groups = append(groups, ZoneGroup{Account: acc, Rows: byAccount[acc.ID]})
	}
	return ZoneTree{Rows: rows, ByKey: byKey, Groups: groups}
}

type zoneCounts struct {
	All      int
	Active   int
	Mismatch int
	Hidden   int
}

func countZones(tree ZoneTree) zoneCounts {
	var counts zoneCounts
	for _, row := range tree.Rows {
		if row.Zone.IsHidden {
			counts.Hidden++
			continue
		}
		counts.All++
		if row.Status == "mismatched" {
			counts.Mismatch++
		} else {
			counts.Active++
		}
	}
	return counts
}

func zoneVisible(row ZoneRow, filter string) bool {
	hidden := row.Zone.IsHidden
	switch filter {
	case "hidden":
		return hidden
	case "mismatch":
		return !hidden && row.Status == "mismatched"
	case "active":
		return !hidden && row.Status != "mismatched"
	default:
		return !hidden
	}
}

func statusScore(status string) int {
	switch status {
	case "matched":
		return 0
	case "mismatched":
		return 2
	default:
		return 1
	}
}

func compareZoneName(a, b string) int {
	al, bl := strings.ToLower(a), strings.ToLower(b)
	if al < bl {
		return -1
	}
	if al > bl {
		return 1
	}
	if a < b {
		return -1
	}
	if a > b {
		return 1
	}
	return 0
}

func sortZoneRows(rows []ZoneRow, zoneSort string) []ZoneRow {
	out := append([]ZoneRow(nil), rows...)
	switch zoneSort {
	case "name-desc":
		sort.SliceStable(out, func(i, j int) bool { return compareZoneName(out[i].Zone.Name, out[j].Zone.Name) > 0 })
	case "status":
		sort.SliceStable(out, func(i, j int) bool {
			si, sj := statusScore(out[i].Status), statusScore(out[j].Status)
			if si != sj {
				return si < sj
			}
			return compareZoneName(out[i].Zone.Name, out[j].Zone.Name) < 0
		})
	case "provider":
		sort.SliceStable(out, func(i, j int) bool {
			pi := out[i].Zone.Provider + out[i].Zone.AccountName
			pj := out[j].Zone.Provider + out[j].Zone.AccountName
			if pi != pj {
				return pi < pj
			}
			return compareZoneName(out[i].Zone.Name, out[j].Zone.Name) < 0
		})
	case "name-asc":
		sort.SliceStable(out, func(i, j int) bool { return compareZoneName(out[i].Zone.Name, out[j].Zone.Name) < 0 })
	}
	return out
}

func filterZoneRows(rows []ZoneRow, filter, zoneSort string) []ZoneRow {
	out := make([]ZoneRow, 0, len(rows))
	for _, row := range rows {
		if zoneVisible(row, filter) {
			out = append(out, row)
		}
	}
	return sortZoneRows(out, zoneSort)
}

func zoneStatusBadge(zone provider.Zone) (string, string, bool) {
	raw := strings.ToLower(strings.TrimSpace(zone.Status))
	switch raw {
	case "", "active", "enable", "enabled":
		return "", "", false
	case "disabled", "disable", "paused", "pause", "offline", "inactive", "moved", "deleted":
		return "已停用", "warning", true
	case "pending", "initializing", "process":
		return "待生效", "secondary", true
	case "locked", "lock":
		return "已锁定", "secondary", true
	case "spam":
		return "已封禁", "error", true
	case "expired", "expire":
		return "已过期", "warning", true
	}
	return "", "", false
}

func providerDisplayName(providerKey string, metaByKey map[string]provider.ProviderMeta) string {
	if m, ok := metaByKey[providerKey]; ok && m.Name != "" {
		return m.Name
	}
	labels := map[string]string{
		"cloudflare":      "Cloudflare",
		"aliyun":          "阿里云 DNS",
		"aliyun_esa":      "阿里云 ESA",
		"volcengine":      "火山引擎 DNS",
		"baota":           "宝塔 DNS",
		"tencent_cloud":   "腾讯云 DNS",
		"tencent_edgeone": "腾讯云 EdgeOne",
		"dnspod":          "DNSPod",
		"huawei":          "华为云 DNS",
		"porkbun":         "Porkbun",
		"hetzner":         "Hetzner DNS",
		"digitalocean":    "DigitalOcean",
		"godaddy":         "GoDaddy",
		"vultr":           "Vultr",
		"bunny":           "Bunny DNS",
		"desec":           "deSEC",
		"powerdns":        "PowerDNS",
	}
	if label, ok := labels[providerKey]; ok {
		return label
	}
	return providerKey
}

func nsFallbackLabel(actualNS []string) string {
	if len(actualNS) == 0 {
		return ""
	}
	first := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(actualNS[0])), ".")
	if first == "" {
		return ""
	}
	parts := strings.Split(first, ".")
	if len(parts) >= 2 {
		return strings.Join(parts[len(parts)-2:], ".")
	}
	return parts[0]
}

type zoneBadge struct {
	Label   string
	Variant string
	Tooltip string
	Hint    string
	IsCNAME bool
	IsNS    bool
}

func effectiveZoneBadges(row ZoneRow, metaByKey map[string]provider.ProviderMeta) []zoneBadge {
	meta := row.Meta
	access := row.AccessType
	supportsCNAME := meta.SupportsCNAME
	supportsNS := meta.SupportsNS
	effective := row.Status
	actualNS := ""
	if len(row.Info.ActualNS) > 2 {
		actualNS = strings.Join(row.Info.ActualNS[:2], ", ")
	} else if len(row.Info.ActualNS) > 0 {
		actualNS = strings.Join(row.Info.ActualNS, ", ")
	}
	nsTip := ""
	if actualNS != "" {
		nsTip = "实际权威 NS: " + actualNS
	}
	statusLabel, statusVariant, hasStatus := zoneStatusBadge(row.Zone)
	cnameAccess := access == "CNAME" || (supportsCNAME && !supportsNS)
	if cnameAccess {
		out := []zoneBadge{{Label: "CNAME", Variant: "secondary", Tooltip: nsTip, IsCNAME: true}}
		if hasStatus {
			out = append(out, zoneBadge{Label: statusLabel, Variant: statusVariant})
		} else {
			out = append(out, zoneBadge{Label: "正常", Variant: "success"})
		}
		return out
	}
	var out []zoneBadge
	if supportsCNAME && supportsNS {
		out = append(out, zoneBadge{Label: "NS", Variant: "secondary", Tooltip: nsTip, IsNS: true})
	}
	if hasStatus {
		out = append(out, zoneBadge{Label: statusLabel, Variant: statusVariant})
	}
	if !row.HasInfo || effective == "pending" {
		out = append(out, zoneBadge{Label: "检测中", Variant: "secondary"})
		return out
	}
	switch effective {
	case "matched":
		if !hasStatus {
			out = append(out, zoneBadge{Label: "正常", Variant: "success"})
		}
	case "mismatched":
		target := ""
		if row.DetectedProvider != "" && row.DetectedProvider != "other" {
			target = providerDisplayName(row.DetectedProvider, metaByKey)
		} else {
			target = nsFallbackLabel(row.Info.ActualNS)
		}
		label := "未生效"
		if target != "" {
			label += " (" + target + ")"
		}
		expected := providerDisplayName(row.Zone.Provider, metaByKey)
		if expected == "" {
			expected = row.Zone.Provider
		}
		out = append(out, zoneBadge{
			Label:   label,
			Variant: "warning",
			Tooltip: "实际权威 NS: " + nonEmpty(actualNS, "-"),
			Hint:    "请将 NS 修改为" + expected + "的 DNS 服务器",
		})
	case "query_failed":
		out = append(out, zoneBadge{Label: "检测失败", Variant: "error", Tooltip: row.Info.ErrorMessage})
	default:
		out = append(out, zoneBadge{Label: "未知", Variant: "secondary"})
	}
	return out
}

func nonEmpty(s, fallback string) string {
	if s == "" {
		return fallback
	}
	return s
}

func rowsEqual(a, b []ZoneRow) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].Key != b[i].Key || a[i].Status != b[i].Status || a[i].RawStatus != b[i].RawStatus ||
			a[i].DetectedProvider != b[i].DetectedProvider || a[i].HasInfo != b[i].HasInfo ||
			!zoneEqual(a[i].Zone, b[i].Zone) || a[i].AccountName != b[i].AccountName {
			return false
		}
	}
	return true
}

func groupsEqual(a, b []ZoneGroup) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].Account.ID != b[i].Account.ID || !rowsEqual(a[i].Rows, b[i].Rows) {
			return false
		}
	}
	return true
}

func filterZoneGroups(tree ZoneTree, filter, zoneSort string) []ZoneGroup {
	out := make([]ZoneGroup, 0, len(tree.Groups))
	for _, group := range tree.Groups {
		rows := make([]ZoneRow, 0, len(group.Rows))
		for _, row := range group.Rows {
			if zoneVisible(row, filter) {
				rows = append(rows, row)
			}
		}
		out = append(out, ZoneGroup{Account: group.Account, Rows: sortZoneRows(rows, zoneSort)})
	}
	return out
}

func groupRows(groups []ZoneGroup, accountID string) []ZoneRow {
	for _, group := range groups {
		if group.Account.ID == accountID {
			return group.Rows
		}
	}
	return nil
}

func emptyZonesLabel(filter string) string {
	switch filter {
	case "hidden":
		return "暂无已隐藏域名"
	case "mismatch":
		return "暂无未生效域名"
	case "active":
		return "暂无正常生效域名"
	default:
		return "暂无域名"
	}
}
