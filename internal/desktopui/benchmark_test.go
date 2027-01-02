package desktopui

import (
	"encoding/json"
	"fmt"
	"runtime"
	"sort"
	"testing"
	"time"

	"anyzone/internal/core/config"
	"anyzone/internal/provider"

	"github.com/egoist/mygo/ui"
)

func benchmarkModel(b *testing.B) (*Model, *fixtureProvider) {
	b.Helper()
	fp := newFixtureProvider(b)
	configPath := b.TempDir() + "/anyzone.json"
	app, err := newBenchmarkApp(configPath, fp)
	if err != nil {
		b.Fatalf("newBenchmarkApp: %v", err)
	}
	if err := app.SetupPin("1234"); err != nil {
		b.Fatalf("SetupPin: %v", err)
	}
	seedBenchmarkAccounts(b, app, fp)
	model := NewModel(app)
	model.LoadInitial()
	if err := model.Unlock("1234"); err != nil {
		b.Fatalf("Unlock: %v", err)
	}
	return model, fp
}

func withFixedGOMAXPROCS(b *testing.B) {
	prev := runtime.GOMAXPROCS(1)
	b.Cleanup(func() { runtime.GOMAXPROCS(prev) })
}

func BenchmarkDomainSwitch(b *testing.B) {
	withFixedGOMAXPROCS(b)
	model, _ := benchmarkModel(b)
	alpha := zoneByIDBench(b, model, "zone-alpha")
	beta := zoneByIDBench(b, model, "zone-beta")
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if i%2 == 0 {
			model.SwitchZone(zoneKey(alpha))
		} else {
			model.SwitchZone(zoneKey(beta))
		}
		if len(model.rows.Peek()) == 0 {
			b.Fatal("rows empty after zone switch")
		}
	}
}

func BenchmarkFilterRecords5000(b *testing.B) {
	withFixedGOMAXPROCS(b)
	model, _ := benchmarkModel(b)
	alpha := zoneByIDBench(b, model, "zone-alpha")
	model.SwitchZone(zoneKey(alpha))
	if len(model.rows.Peek()) != 5000 {
		b.Fatalf("rows = %d", len(model.rows.Peek()))
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		model.SetRecordQuery("host12")
		rows := model.filteredRowsPeek()
		if len(rows) != 136 {
			b.Fatalf("filtered rows = %d", len(rows))
		}
		model.SetRecordQuery("")
	}
}

func BenchmarkLineTreeSearch(b *testing.B) {
	withFixedGOMAXPROCS(b)
	lines := loadJSONFixture[[]provider.LineInfo](b, "lines-aliyun-782.json")
	tree := normalizeLineTree(lines)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		filtered := filterLineTree(tree, "City 24")
		if len(filtered) != 30 {
			b.Fatalf("filtered groups = %d", len(filtered))
		}
	}
}

func BenchmarkBatchRecords(b *testing.B) {
	withFixedGOMAXPROCS(b)
	model, fp := benchmarkModel(b)
	alpha := zoneByIDBench(b, model, "zone-alpha")
	model.SwitchZone(zoneKey(alpha))
	recs := model.rows.Peek()[:5]
	updates := make([]provider.Record, 0, len(recs))
	for _, row := range recs {
		updates = append(updates, row.Record)
	}
	updates[0].TTL = 300
	updates[1].Comment = "bench"
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		fp.mu.Lock()
		fp.updated = nil
		fp.mu.Unlock()
		errs, err := model.app.BatchUpdateRecords(alpha.AccountID, alpha.ID, alpha.Name, updates)
		if err != nil {
			b.Fatalf("BatchUpdateRecords: %v", err)
		}
		for _, msg := range errs {
			if msg != "" {
				b.Fatalf("batch update error: %s", msg)
			}
		}
	}
}

func TestIdleWindowAndFocusBudget(t *testing.T) {
	_, model, _ := testAppWithFixture(t)
	tt := ui.NewTester(model.View, 1200, 800)
	defer tt.Close()
	unlockFixtureModel(t, model, tt)
	loadAlphaRecords(t, model, tt)
	tt.Advance(time.Second)
	if tt.Animating() {
		t.Fatal("idle window still animating")
	}
	if tt.FrameRequested() {
		t.Fatal("idle window keeps requesting frames")
	}
	before := tt.Stats()
	tt.Key(ui.Cmd, ui.KeyF)
	after := tt.Stats()
	if after.Made != before.Made {
		t.Fatalf("Ctrl+F remade %d nodes", after.Made-before.Made)
	}
	if !tt.Focused("搜索解析记录") {
		t.Fatal("Ctrl+F did not focus search")
	}
}

func perfSummary(samples []float64) map[string]float64 {
	sorted := append([]float64(nil), samples...)
	sort.Float64s(sorted)
	pct := func(p float64) float64 {
		if len(sorted) == 0 {
			return 0
		}
		idx := (float64(len(sorted) - 1)) * p
		lo := int(idx)
		hi := lo
		if float64(lo) != idx {
			hi = lo + 1
		}
		if hi >= len(sorted) {
			return sorted[lo]
		}
		return sorted[lo] + (sorted[hi]-sorted[lo])*(idx-float64(lo))
	}
	sum := 0.0
	for _, v := range samples {
		sum += v
	}
	return map[string]float64{
		"count": float64(len(samples)),
		"mean":  sum / float64(len(samples)),
		"p50":   pct(0.5),
		"p95":   pct(0.95),
		"min":   sorted[0],
		"max":   sorted[len(sorted)-1],
	}
}

func TestPerfInteractionMeasure(t *testing.T) {
	_, model, _ := testAppWithFixture(t)
	tt := ui.NewTester(model.View, 1200, 800)
	defer tt.Close()
	unlockFixtureModel(t, model, tt)

	var aliyun, cf config.Account
	for _, acc := range model.accounts.Peek() {
		switch acc.Provider {
		case config.ProviderAliyun:
			aliyun = acc
		case config.ProviderCloudflare:
			cf = acc
		}
	}
	// warm-up
	if err := tt.Click("Aliyun Test"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, tt, func() bool {
		return model.selectedZoneKey.Peek() == zoneKeyFor(aliyun.ID, "alpha.test") && len(model.rows.Peek()) == 5000 && !model.recordsLoading.Peek()
	})
	tt.Frame()

	var switches []float64
	for i := 0; i < 10; i++ {
		target := "Cloudflare Test"
		wantZone := zoneKeyFor(cf.ID, "beta.test")
		wantRows := 2
		if i%2 == 1 {
			target = "Aliyun Test"
			wantZone = zoneKeyFor(aliyun.ID, "alpha.test")
			wantRows = 5000
		}
		start := time.Now()
		if err := tt.Click(target); err != nil {
			t.Fatalf("click %s: %v", target, err)
		}
		waitFor(t, tt, func() bool {
			return model.selectedZoneKey.Peek() == wantZone && len(model.rows.Peek()) == wantRows && !model.recordsLoading.Peek()
		})
		tt.Frame()
		tt.Frame()
		switches = append(switches, float64(time.Since(start).Microseconds())/1000)
	}

	// Ensure alpha loaded for search.
	if model.selectedZoneKey.Peek() != zoneKeyFor(aliyun.ID, "alpha.test") {
		if err := tt.Click("Aliyun Test"); err != nil {
			t.Fatal(err)
		}
		waitFor(t, tt, func() bool {
			return model.selectedZoneKey.Peek() == zoneKeyFor(aliyun.ID, "alpha.test") && len(model.rows.Peek()) == 5000 && !model.recordsLoading.Peek()
		})
	}
	tt.Frame()
	var searches []float64
	for i := 0; i < 8; i++ {
		model.SetRecordQuery("")
		tt.Frame()
		tt.Advance(time.Millisecond)
		tt.Frame()
		if len(model.filteredRowsPeek()) != 5000 {
			t.Fatalf("clear failed: %d", len(model.filteredRowsPeek()))
		}
		start := time.Now()
		model.SetRecordQuery("host12")
		time.Sleep(120 * time.Millisecond)
		tt.Advance(120 * time.Millisecond)
		tt.Frame()
		tt.Frame()
		if len(model.filteredRowsPeek()) != 136 {
			t.Fatalf("search rows=%d", len(model.filteredRowsPeek()))
		}
		searches = append(searches, float64(time.Since(start).Microseconds())/1000)
	}
	model.SetRecordQuery("")
	tt.Advance(time.Millisecond)
	tt.Frame()

	// Line tree open + search within actual records panel.
	var lineOpenSearch []float64
	for i := 0; i < 5; i++ {
		start := time.Now()
		if err := tt.Click("按解析线路筛选"); err != nil {
			t.Fatalf("open line tree: %v", err)
		}
		tt.Frame()
		if !tt.Focused("搜索线路") {
			t.Fatal("line search not focused")
		}
		tt.Type("City 24")
		tt.Frame()
		if !tt.HasText("Region 0 City 24") {
			t.Fatal("line search result missing")
		}
		lineOpenSearch = append(lineOpenSearch, float64(time.Since(start).Microseconds())/1000)
		tt.Key(0, ui.KeyEscape)
		tt.Frame()
	}
	out := map[string]any{
		"domainSwitchMs":          perfSummary(switches),
		"searchFilterMs":          perfSummary(searches),
		"lineTreeOpenAndSearchMs": perfSummary(lineOpenSearch),
		"raw": map[string]any{
			"domainSwitch": switches,
			"searchFilter": searches,
			"lineTree":     lineOpenSearch,
		},
	}
	raw, _ := json.Marshal(out)
	fmt.Printf("PERF_INTERACTION_JSON=%s\n", raw)
}
