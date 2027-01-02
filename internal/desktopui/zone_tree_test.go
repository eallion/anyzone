package desktopui

import (
	"strings"
	"testing"

	"anyzone/internal/core/config"
	"anyzone/internal/core/dnsutil"
	"anyzone/internal/provider"
)

func TestZoneStatusUsesAccessMode(t *testing.T) {
	metas := metaMap(provider.GetProviderMetas())
	accounts := []config.Account{
		{ID: "acc-cf", Name: "CF", Provider: "cloudflare"},
		{ID: "acc-eo", Name: "EO", Provider: "tencent_edgeone"},
		{ID: "acc-dp", Name: "DP", Provider: "dnspod"},
	}
	zones := []provider.Zone{
		{ID: "z1", Name: "same.test", Provider: "cloudflare", AccountID: "acc-cf", Status: "active"},
		{ID: "z2", Name: "same.test", Provider: "tencent_edgeone", AccountID: "acc-eo", Status: "active"},
		{ID: "z3", Name: "dp.test", Provider: "dnspod", AccountID: "acc-dp", Status: "active"},
	}
	ns := map[string]dnsutil.NSCheckResult{
		zoneKeyFor("acc-cf", "same.test"): {Domain: "same.test", ActualNS: []string{"ns1.cloudflare.com"}, Status: "matched", IsMatched: true, DetectedProvider: "cloudflare"},
		zoneKeyFor("acc-eo", "same.test"): {Domain: "same.test", ActualNS: []string{"ns1.cloudflare.com"}, Status: "mismatched", DetectedProvider: "cloudflare"},
		zoneKeyFor("acc-dp", "dp.test"):   {Domain: "dp.test", ActualNS: []string{"ns1.dnspod.net"}, Status: "mismatched", DetectedProvider: "dnspod"},
	}
	rows := buildZoneRows(accounts, zones, ns, metas)
	byAccount := map[string]ZoneRow{}
	for _, row := range rows {
		byAccount[row.AccountID] = row
	}
	cfBadges := effectiveZoneBadges(byAccount["acc-cf"], metas)
	if len(cfBadges) == 0 || cfBadges[len(cfBadges)-1].Label != "正常" {
		t.Fatalf("cloudflare badge should be normal: %+v", cfBadges)
	}
	eoBadges := effectiveZoneBadges(byAccount["acc-eo"], metas)
	foundNormal := false
	for _, b := range eoBadges {
		if b.Label == "未生效" {
			t.Fatalf("edgeone CNAME-capable zone must not report mismatched: %+v", eoBadges)
		}
		if b.Label == "正常" {
			foundNormal = true
		}
	}
	if !foundNormal {
		t.Fatalf("edgeone badge should be normal: %+v", eoBadges)
	}
	dpBadges := effectiveZoneBadges(byAccount["acc-dp"], metas)
	foundMismatch := false
	for _, b := range dpBadges {
		if strings.HasPrefix(b.Label, "未生效") && b.Variant == "warning" && b.Hint != "" {
			foundMismatch = true
		}
	}
	if !foundMismatch {
		t.Fatalf("pure NS mismatch should show 未生效: %+v", dpBadges)
	}

	// access_type=CNAME 即使缺少元数据也不误报
	row := ZoneRow{
		Key: "x:y", Zone: provider.Zone{Name: "cname.test", Provider: "unknown", AccessType: "CNAME"},
		Status: "matched", RawStatus: "mismatched", AccessType: "CNAME", HasInfo: true,
		Info: dnsutil.NSCheckResult{Status: "mismatched", ActualNS: []string{"ns1.other.example"}},
	}
	cnameBadges := effectiveZoneBadges(row, metas)
	if len(cnameBadges) < 2 || cnameBadges[0].Label != "CNAME" || cnameBadges[1].Label != "正常" {
		t.Fatalf("access_type=CNAME should show CNAME + 正常: %+v", cnameBadges)
	}

	// query_failed 单独显示检测失败
	failed := ZoneRow{
		Key: "a:b", Zone: provider.Zone{Name: "fail.test", Provider: "cloudflare"},
		Status: "query_failed", RawStatus: "query_failed", HasInfo: true,
		Info: dnsutil.NSCheckResult{Status: "query_failed", ErrorMessage: "timeout"},
	}
	failedBadges := effectiveZoneBadges(failed, metas)
	foundFailed := false
	for _, b := range failedBadges {
		if b.Label == "检测失败" && b.Variant == "error" && b.Tooltip == "timeout" {
			foundFailed = true
		}
	}
	if !foundFailed {
		t.Fatalf("query_failed should show 检测失败: %+v", failedBadges)
	}

	// 停用/暂停/待生效状态徽章
	cases := []struct {
		status  string
		label   string
		variant string
	}{
		{"paused", "已停用", "warning"},
		{"disabled", "已停用", "warning"},
		{"pending", "待生效", "secondary"},
		{"locked", "已锁定", "secondary"},
		{"spam", "已封禁", "error"},
	}
	for _, tc := range cases {
		row := ZoneRow{
			Key: "a:b", Zone: provider.Zone{Name: "x.test", Provider: "cloudflare", Status: tc.status},
			Status: "matched", RawStatus: "matched", HasInfo: true,
			Info: dnsutil.NSCheckResult{Status: "matched"},
		}
		badges := effectiveZoneBadges(row, metas)
		found := false
		for _, b := range badges {
			if b.Label == tc.label && b.Variant == tc.variant {
				found = true
			}
		}
		if !found {
			t.Fatalf("status %s: expected badge %s/%s, got %+v", tc.status, tc.label, tc.variant, badges)
		}
	}
}

func TestZoneSortStable(t *testing.T) {
	rows := []ZoneRow{
		{Key: "1", Zone: provider.Zone{Name: "b.test"}, Status: "mismatched"},
		{Key: "2", Zone: provider.Zone{Name: "c.test"}, Status: "matched"},
		{Key: "3", Zone: provider.Zone{Name: "a.test"}, Status: "matched"},
		{Key: "4", Zone: provider.Zone{Name: "d.test"}, Status: "pending"},
		{Key: "5", Zone: provider.Zone{Name: "a.test"}, Status: "mismatched"},
	}
	sorted := sortZoneRows(rows, "status")
	want := []string{"3", "2", "4", "5", "1"}
	for i, key := range want {
		if sorted[i].Key != key {
			t.Fatalf("status sort mismatch at %d: got %v", i, []string{sorted[0].Key, sorted[1].Key, sorted[2].Key, sorted[3].Key, sorted[4].Key})
		}
	}
}
