package desktopui

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"anyzone/internal/core/config"
	"anyzone/internal/core/dnsutil"
	"anyzone/internal/provider"

	"github.com/egoist/mygo/ui"
)

func TestSidebarAccountIdentityAndAccordion(t *testing.T) {
	_, model, fp := testAppWithFixture(t)
	tt := ui.NewTester(model.View, 1200, 800)
	defer tt.Close()
	unlockFixtureModel(t, model, tt)

	if !tt.HasText("阿里云 DNS · ak-t...3456") {
		t.Fatalf("account credential hint subtitle missing: %v", tt.Texts())
	}
	if err := tt.Click("Aliyun Test"); err != nil {
		t.Fatalf("click aliyun account: %v", err)
	}
	accounts := model.accounts.Peek()
	var aliyun, cf config.Account
	for _, acc := range accounts {
		switch acc.Provider {
		case config.ProviderAliyun:
			aliyun = acc
		case config.ProviderCloudflare:
			cf = acc
		}
	}
	waitFor(t, tt, func() bool {
		return model.expandedAccountID.Peek() == aliyun.ID && model.selectedZoneKey.Peek() == zoneKeyFor(aliyun.ID, "alpha.test")
	})
	if err := tt.Click("Cloudflare Test"); err != nil {
		t.Fatalf("click cf account: %v", err)
	}
	waitFor(t, tt, func() bool {
		return model.expandedAccountID.Peek() == cf.ID && model.selectedZoneKey.Peek() == zoneKeyFor(cf.ID, "beta.test")
	})
	if model.expandedAccountID.Peek() == aliyun.ID {
		t.Fatal("accordion should keep only one account expanded")
	}
	// 点击已展开账号收起，不改变当前选中域名
	betaKey := model.selectedZoneKey.Peek()
	if err := tt.Click("Cloudflare Test"); err != nil {
		t.Fatalf("click cf account collapse: %v", err)
	}
	waitFor(t, tt, func() bool { return model.expandedAccountID.Peek() == "" })
	if model.selectedZoneKey.Peek() != betaKey {
		t.Fatalf("collapsing account changed selected zone: %q -> %q", betaKey, model.selectedZoneKey.Peek())
	}

	// 空账号清空选中域名
	empty, err := model.app.AddAccount("Empty Account", config.ProviderPorkbun, `{"api_key":"pk-test","secret_api_key":"sk-test"}`, "")
	if err != nil {
		t.Fatalf("AddAccount empty failed: %v", err)
	}
	if err := model.reloadAccounts(); err != nil {
		t.Fatalf("reloadAccounts failed: %v", err)
	}
	waitFor(t, tt, func() bool {
		return len(model.accounts.Peek()) == 5 && !model.loadingZones.Peek() && !model.nsRunning.Peek()
	})
	if err := tt.Click("Empty Account"); err != nil {
		t.Fatalf("click empty account: %v", err)
	}
	waitFor(t, tt, func() bool {
		return model.expandedAccountID.Peek() == empty.ID && model.selectedZoneKey.Peek() == ""
	})
	if len(model.records.Peek()) != 0 || len(model.rows.Peek()) != 0 {
		t.Fatal("empty account should clear selected records")
	}

	// 同厂商同名无 hint 时使用短账号 ID
	acc := config.Account{ID: "acc_1234567890abcdef", Name: "Same", Provider: config.ProviderCloudflare}
	meta := metaMap(model.metas.Peek())
	if got := accountSubtitle(acc, meta, true); got != "Cloudflare · #abcdef" {
		t.Fatalf("duplicate subtitle = %q", got)
	}
	if got := accountSubtitle(acc, meta, false); got != "Cloudflare" {
		t.Fatalf("unique subtitle = %q", got)
	}
	acc.CredentialHint = "cf-...7890"
	if got := accountSubtitle(acc, meta, true); got != "Cloudflare · cf-...7890" {
		t.Fatalf("hint subtitle = %q", got)
	}
	_ = fp
}

func TestZoneCountsAndPagination(t *testing.T) {
	_, model, fp := testAppWithFixture(t)
	accounts, err := model.app.ListAccounts()
	if err != nil {
		t.Fatalf("ListAccounts failed: %v", err)
	}
	var aliyun config.Account
	for _, acc := range accounts {
		if acc.Provider == config.ProviderAliyun {
			aliyun = acc
		}
	}
	for i := 1; i <= 25; i++ {
		fp.zones = append(fp.zones, provider.Zone{
			ID:          fmt.Sprintf("zone-extra-%02d", i),
			Name:        fmt.Sprintf("extra-%02d.test", i),
			Status:      "active",
			Provider:    config.ProviderAliyun,
			AccountID:   aliyun.ID,
			AccountName: aliyun.Name,
		})
	}
	tt := ui.NewTester(model.View, 1200, 800)
	defer tt.Close()
	unlockFixtureModel(t, model, tt)
	model.RefreshZones()
	waitFor(t, tt, func() bool {
		return len(model.zones.Peek()) == 29 && !model.loadingZones.Peek() && !model.nsRunning.Peek()
	})

	var hiddenZone provider.Zone
	for _, z := range model.zones.Peek() {
		if z.Name == "extra-25.test" {
			hiddenZone = z
		}
	}
	model.ToggleHideZone(hiddenZone, true)
	tt.Frame()

	tree := model.zoneTreePeek()
	counts := countZones(tree)
	if counts.All != 28 || counts.Active != 28 || counts.Hidden != 1 || counts.Mismatch != 0 {
		t.Fatalf("unexpected counts: %+v", counts)
	}
	model.SetZoneFilter("mismatch")
	tt.Frame()
	if got := countZones(model.zoneTreePeek()); got != counts {
		t.Fatalf("tab counts must use full tree, got %+v", got)
	}
	for _, group := range model.filteredGroupsPeek() {
		if len(group.Rows) != 0 {
			t.Fatalf("mismatch filter should hide normal zones: %+v", group.Rows)
		}
	}
	model.SetZoneFilter("hidden")
	tt.Frame()
	hiddenRows := 0
	for _, group := range model.filteredGroupsPeek() {
		hiddenRows += len(group.Rows)
	}
	if hiddenRows != 1 {
		t.Fatalf("hidden filter rows = %d, want 1", hiddenRows)
	}
	model.SetZoneFilter("all")
	tt.Frame()

	if err := tt.Click("Aliyun Test"); err != nil {
		t.Fatalf("click aliyun: %v", err)
	}
	waitFor(t, tt, func() bool {
		return model.expandedAccountID.Peek() == aliyun.ID && model.selectedZoneKey.Peek() != ""
	})
	tt.Frame()
	if !tt.HasText("加载更多 (10 / 25)") {
		t.Fatalf("expected pagination button, texts=%v", tt.Texts())
	}
	tt.Scroll(ui.Point{X: 140, Y: 480}, 0, 600)
	tt.Frame()
	if err := tt.Click("加载更多 (10 / 25)"); err != nil {
		t.Fatalf("click load more: %v", err)
	}
	tt.Frame()
	if tt.HasText("加载更多") {
		t.Fatalf("load more should disappear after loading all rows")
	}
	// 每页 10 条：可见域名最多 10 个
	model.SetZoneFilter("active")
	tt.Frame()
	_ = time.Second
}

func TestSidebarWidthBreakpointMatchesWeb(t *testing.T) {
	if got := sidebarWidthFor(960); got != 272 {
		t.Fatalf("sidebar width at 960 = %v, want 272", got)
	}
	if got := sidebarWidthFor(1000); got != 272 {
		t.Fatalf("sidebar width at 1000 = %v, want 272", got)
	}
	if got := sidebarWidthFor(1001); got != 304 {
		t.Fatalf("sidebar width at 1001 = %v, want 304", got)
	}
}

func TestNSButtonRecoversWhenForcedCheckIsInvalidatedByRefresh(t *testing.T) {
	app, model, _ := testAppWithFixture(t)
	tt := ui.NewTester(model.View, 1200, 800)
	defer tt.Close()
	unlockFixtureModel(t, model, tt)

	started := make(chan struct{}, 1)
	release := make(chan struct{})
	var mu sync.Mutex
	calls := 0
	app.SetNSCheckFunc(func(ctx context.Context, domain, expectedProvider string) dnsutil.NSCheckResult {
		mu.Lock()
		calls++
		mu.Unlock()
		select {
		case started <- struct{}{}:
		default:
		}
		select {
		case <-release:
		case <-ctx.Done():
		}
		return dnsutil.NSCheckResult{
			Domain:           domain,
			ExpectedProvider: expectedProvider,
			ActualNS:         []string{"ns1." + expectedProvider + ".example"},
			IsMatched:        true,
			DetectedProvider: expectedProvider,
			Status:           "matched",
		}
	})

	if err := tt.Click("重新检测全部域名权威 NS"); err != nil {
		t.Fatalf("click NS check: %v", err)
	}
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("forced NS check did not start")
	}
	tt.Frame()
	if !model.nsRunning.Peek() {
		t.Fatal("nsRunning should be true while forced check runs")
	}
	if info, ok := tt.AccessByRole(ui.RoleButton, "重新检测全部域名权威 NS"); !ok || !info.Disabled {
		t.Fatalf("NS button should be disabled while check runs: ok=%v info=%+v", ok, info)
	}

	// 强制检测进行中刷新域名列表：缓存齐全，新刷新不会启动新批次。
	if err := tt.Click("刷新域名列表"); err != nil {
		t.Fatalf("click refresh zones: %v", err)
	}
	waitFor(t, tt, func() bool {
		return !model.loadingZones.Peek() && len(model.zones.Peek()) == 4
	})
	close(release)
	waitFor(t, tt, func() bool { return !model.nsRunning.Peek() })
	tt.Frame()
	info, ok := tt.AccessByRole(ui.RoleButton, "重新检测全部域名权威 NS")
	if !ok || info.Disabled {
		t.Fatalf("NS button stayed disabled after stale forced check: ok=%v info=%+v", ok, info)
	}

	// 按钮恢复后可再次触发检测。
	mu.Lock()
	before := calls
	mu.Unlock()
	if err := tt.Click("重新检测全部域名权威 NS"); err != nil {
		t.Fatalf("click NS check after recovery: %v", err)
	}
	waitFor(t, tt, func() bool {
		mu.Lock()
		defer mu.Unlock()
		return calls > before && !model.nsRunning.Peek()
	})
}

func TestNSSlowResultCannotOverwriteNewSelection(t *testing.T) {
	app, model, _ := testAppWithFixture(t)
	var mu sync.Mutex
	calls := map[string]int{}
	totalCalls := 0
	app.SetNSCheckFunc(func(ctx context.Context, domain, expectedProvider string) dnsutil.NSCheckResult {
		mu.Lock()
		calls[domain]++
		n := calls[domain]
		totalCalls++
		mu.Unlock()
		status := "matched"
		ns := []string{"ns1." + expectedProvider + ".example"}
		if domain == "alpha.test" && n == 1 {
			select {
			case <-ctx.Done():
			case <-time.After(150 * time.Millisecond):
			}
			status = "mismatched"
			ns = []string{"ns1.dnspod.net"}
		}
		return dnsutil.NSCheckResult{
			Domain: domain, ExpectedProvider: expectedProvider, ActualNS: ns,
			IsMatched: status == "matched", DetectedProvider: expectedProvider, Status: status,
		}
	})
	tt := ui.NewTester(model.View, 1200, 800)
	defer tt.Close()
	waitFor(t, tt, func() bool { return model.phase.Peek() == PhaseUnlock })
	if err := model.Unlock("1234"); err != nil {
		t.Fatalf("Unlock failed: %v", err)
	}
	waitFor(t, tt, func() bool {
		return model.phase.Peek() == PhaseApp && len(model.zones.Peek()) == 4 && !model.loadingZones.Peek()
	})
	alphaKey := ""
	for _, acc := range model.accounts.Peek() {
		if acc.Provider == config.ProviderAliyun {
			alphaKey = zoneKeyFor(acc.ID, "alpha.test")
		}
	}
	// 初次 NS 批次中 alpha 很慢，此时刷新触发新批次并丢弃旧响应
	model.RefreshZones()
	waitFor(t, tt, func() bool {
		return !model.loadingZones.Peek() && len(model.zones.Peek()) == 4
	})
	var cf config.Account
	for _, acc := range model.accounts.Peek() {
		if acc.Provider == config.ProviderCloudflare {
			cf = acc
		}
	}
	if err := tt.Click("Cloudflare Test"); err != nil {
		t.Fatalf("click cf: %v", err)
	}
	waitFor(t, tt, func() bool {
		return model.selectedZoneKey.Peek() == zoneKeyFor(cf.ID, "beta.test")
	})
	waitFor(t, tt, func() bool {
		res, ok := model.nsCache.Peek()[alphaKey]
		return ok && res.Status == "matched" && !model.nsRunning.Peek()
	})
	time.Sleep(200 * time.Millisecond)
	for i := 0; i < 5; i++ {
		tt.Frame()
	}
	if res := model.nsCache.Peek()[alphaKey]; res.Status != "matched" {
		t.Fatalf("stale NS result overwrote cache: %+v", res)
	}
	if model.selectedZoneKey.Peek() != zoneKeyFor(cf.ID, "beta.test") {
		t.Fatalf("stale NS result changed selection: %q", model.selectedZoneKey.Peek())
	}

	// 已缓存条目在非强制刷新时不重复查询
	mu.Lock()
	before := totalCalls
	mu.Unlock()
	model.RefreshZones()
	waitFor(t, tt, func() bool {
		return !model.loadingZones.Peek() && !model.nsRunning.Peek()
	})
	time.Sleep(30 * time.Millisecond)
	mu.Lock()
	after := totalCalls
	mu.Unlock()
	if after != before {
		t.Fatalf("cached NS entries were queried again: %d -> %d", before, after)
	}
	// 手动强制检测会重新查询
	model.CheckNS()
	waitFor(t, tt, func() bool {
		mu.Lock()
		defer mu.Unlock()
		return totalCalls == after+4 && !model.nsRunning.Peek()
	})
}
