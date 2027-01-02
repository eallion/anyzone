package desktopui

import (
	"errors"
	"fmt"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func loadAlphaRecords(t *testing.T, model *Model, tt *ui.Tester) {
	t.Helper()
	alpha := zoneByID(t, model, "zone-alpha")
	model.SwitchZone(zoneKey(alpha))
	waitFor(t, tt, func() bool {
		return model.selectedZoneKey.Peek() == zoneKey(alpha) && len(model.rows.Peek()) == 5000 && !model.recordsLoading.Peek()
	})
}

func TestRecordFilterAndSelection(t *testing.T) {
	_, model, _ := testAppWithFixture(t)
	tt := ui.NewTester(model.View, 1200, 800)
	defer tt.Close()
	unlockFixtureModel(t, model, tt)
	loadAlphaRecords(t, model, tt)

	// 120ms 搜索防抖
	model.SetRecordQuery("host1")
	tt.Frame()
	if model.debouncedQuery.Peek() != "" {
		t.Fatalf("debounce applied too early: %q", model.debouncedQuery.Peek())
	}
	tt.Advance(80 * time.Millisecond)
	if model.debouncedQuery.Peek() != "" {
		t.Fatalf("debounce applied before 120ms: %q", model.debouncedQuery.Peek())
	}
	tt.Advance(80 * time.Millisecond)
	if model.debouncedQuery.Peek() != "host1" {
		t.Fatalf("debounce not applied after 120ms: %q", model.debouncedQuery.Peek())
	}
	if got := len(model.filteredRowsPeek()); got != 1360 {
		t.Fatalf("query host1 rows = %d, want 1360", got)
	}

	// 关键字 + 类型 + 线路联合过滤
	model.SetRecordQuery("")
	tt.Advance(50 * time.Millisecond)
	model.SetTypeFilter("AAAA")
	model.SetLineFilter("telecom")
	model.SetRecordQuery("host1")
	tt.Frame()
	tt.Advance(150 * time.Millisecond)
	if got := len(model.filteredRowsPeek()); got != 173 {
		t.Fatalf("joint filter rows = %d, want 173", got)
	}

	// 全选当前筛选结果只选择筛选后的记录
	model.SelectAllFiltered(true)
	if model.selectedKeys.Len() != 173 {
		t.Fatalf("selected keys = %d, want 173", model.selectedKeys.Len())
	}
	for _, row := range model.selectedRecordsPeek() {
		if row.Type != "AAAA" || row.Line != "telecom" {
			t.Fatalf("selected record outside filter: %+v", row)
		}
	}
	// 取消全部筛选后，已选集合保持既有选择，不自动选中其他记录
	model.SetRecordQuery("")
	model.SetTypeFilter("")
	model.SetLineFilter("")
	tt.Frame()
	tt.Advance(50 * time.Millisecond)
	if model.selectedKeys.Len() != 173 {
		t.Fatalf("selection changed after clearing filters: %d", model.selectedKeys.Len())
	}
	// 全选所有 5000 条后切换域名应清空选择
	model.SelectAllFiltered(true)
	if model.selectedKeys.Len() != 5000 {
		t.Fatalf("select all unfiltered = %d, want 5000", model.selectedKeys.Len())
	}
	beta := zoneByID(t, model, "zone-beta")
	model.SwitchZone(zoneKey(beta))
	waitFor(t, tt, func() bool {
		return model.selectedZoneKey.Peek() == zoneKey(beta) && len(model.rows.Peek()) == 2 && !model.recordsLoading.Peek()
	})
	if model.selectedKeys.Len() != 0 {
		t.Fatalf("selection not cleared on zone switch: %d", model.selectedKeys.Len())
	}
	if model.recordQuery.Peek() != "" || model.debouncedQuery.Peek() != "" || model.typeFilter.Peek() != "" || model.lineFilter.Peek() != "" {
		t.Fatalf("filters not cleared on zone switch")
	}
}

func TestTableRowClickDoesNotReplaceMultiSelection(t *testing.T) {
	_, model, _ := testAppWithFixture(t)
	tt := ui.NewTester(model.View, 1200, 800)
	defer tt.Close()
	unlockFixtureModel(t, model, tt)
	loadAlphaRecords(t, model, tt)

	rows := model.filteredRowsPeek()
	if len(rows) < 6 {
		t.Fatalf("fixture rows = %d, want at least 6", len(rows))
	}
	selectedRows := rows[:5]
	for _, row := range selectedRows {
		label := fmt.Sprintf("选择 %s %s 记录", row.Record.Name, row.Record.Type)
		if err := tt.Click(label); err != nil {
			t.Fatalf("click checkbox %q: %v", label, err)
		}
	}
	tt.Frame()
	if model.selectedKeys.Len() != 5 {
		t.Fatalf("selected after checkbox clicks = %d, want 5", model.selectedKeys.Len())
	}

	target := rows[5]
	if model.selectedKeys.PeekHas(target.SelectKey) {
		t.Fatalf("target row %q already selected before row click", target.Record.Name)
	}
	if err := tt.Click(target.Record.Name); err != nil {
		t.Fatalf("click row text %q: %v", target.Record.Name, err)
	}
	tt.Frame()
	if model.selectedKeys.Len() != 5 {
		t.Fatalf("row click replaced selection: selected=%d, want 5", model.selectedKeys.Len())
	}
	if model.selectedKeys.PeekHas(target.SelectKey) {
		t.Fatalf("row click selected target row %q", target.Record.Name)
	}
	for _, row := range selectedRows {
		if !model.selectedKeys.PeekHas(row.SelectKey) {
			t.Fatalf("checkbox selection lost for row %q", row.Record.Name)
		}
	}
}

func TestCopyValueCopiesFullUntruncatedValue(t *testing.T) {
	val := `v=spf1 include:_spf.really-long-synthetic-domain.alpha.test ip4:203.0.113.0/24 ip6:2001:db8::/32 ~all`
	tt := ui.NewTester(func() {
		ui.Column().Style(colGap8, s.Width(260)).Children(func() {
			CopyValue(val)
		})
	}, 320, 120)
	defer tt.Close()
	if _, ok := tt.Find(val); !ok {
		t.Fatalf("full value text not present for tooltip/accessibility")
	}
	if err := tt.Click("复制"); err != nil {
		t.Fatalf("click copy: %v", err)
	}
	tt.Frame()
	if got := tt.Clipboard(); got != val {
		t.Fatalf("clipboard = %q, want full %q", got, val)
	}
	if !tt.HasText("已复制") {
		t.Fatalf("copy feedback missing: %v", tt.Texts())
	}
	tt.Advance(2100 * time.Millisecond)
	if !tt.HasText("复制") {
		t.Fatalf("copy button did not reset: %v", tt.Texts())
	}
	tt.FailClipboard(errors.New("clipboard denied"))
	if err := tt.Click("复制"); err != nil {
		t.Fatalf("click copy again: %v", err)
	}
	tt.Frame()
	if !tt.HasText("复制失败") {
		t.Fatalf("clipboard failure toast missing: %v", tt.Texts())
	}
}

func TestTableUsesVirtualizedRowsAndBoundedWork(t *testing.T) {
	_, model, _ := testAppWithFixture(t)
	tt := ui.NewTester(model.View, 1200, 800)
	defer tt.Close()
	unlockFixtureModel(t, model, tt)

	beforeLoad := tt.Stats()
	loadAlphaRecords(t, model, tt)
	tt.Advance(time.Second)
	afterLoad := tt.Stats()
	if made := afterLoad.Made - beforeLoad.Made; made > 2500 {
		t.Fatalf("initial 5000-row table made %d nodes, virtualization missing", made)
	}
	if !tt.HasText("备注") {
		t.Fatalf("comment column should show at 1200 width: %v", tt.Texts())
	}

	// 搜索：只在过滤结果落地时更新可见行
	beforeSearch := tt.Stats()
	model.SetRecordQuery("host12")
	tt.Frame()
	tt.Advance(160 * time.Millisecond)
	afterSearch := tt.Stats()
	if model.debouncedQuery.Peek() != "host12" || len(model.filteredRowsPeek()) != 136 {
		t.Fatalf("search did not apply: q=%q rows=%d", model.debouncedQuery.Peek(), len(model.filteredRowsPeek()))
	}
	madeDelta := afterSearch.Made - beforeSearch.Made
	shapedDelta := afterSearch.Shaped - beforeSearch.Shaped
	framesDelta := afterSearch.Frames - beforeSearch.Frames
	t.Logf("search deltas (Task 7 budget Made<=500 Shaped<=500 Frames<=3; Task 5 plan Made<=50 Shaped<=100 not met): made=%d shaped=%d frames=%d", madeDelta, shapedDelta, framesDelta)
	if madeDelta > 500 {
		t.Fatalf("search remade too many nodes: %d", madeDelta)
	}
	if framesDelta > 3 {
		t.Fatalf("search took too many frames: %d", framesDelta)
	}
	if shapedDelta > 500 {
		t.Fatalf("search shaped too much text: %d", shapedDelta)
	}

	// 窄窗口隐藏备注列，宽窗口恢复
	tt.Resize(960, 640)
	tt.Frame()
	if tt.HasText("备注") {
		t.Fatalf("comment column should hide below 760px content width")
	}
	rect, ok := tt.Find("解析记录列表")
	if !ok {
		t.Fatal("records table not found after resize")
	}
	if rect.X+rect.W > 960.5 || rect.X < 272 {
		t.Fatalf("table exceeds main content area at 960x640: %+v", rect)
	}
	tt.Resize(1200, 800)
	tt.Frame()
	if !tt.HasText("备注") {
		t.Fatalf("comment column did not restore at 1200 width")
	}
}
