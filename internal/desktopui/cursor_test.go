package desktopui

import (
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestInteractiveControlCursors(t *testing.T) {
	enabled := ui.NewSignal(false)
	choice := ui.NewSignal("a")
	tt := ui.NewTester(func() {
		ui.Column().Style(colGap8, s.Padding(12)).Children(func() {
			actionButton("普通按钮").OnClick(func() {})
			actionButton("禁用按钮").Disabled(true).OnClick(func() {})
			primaryButton("主要按钮").OnClick(func() {})
			actionSelect(choice, []string{"a", "b"}, func(v string) string { return v }).Label("选择项")
			actionSwitch(enabled, "开关")
			actionCheckbox(enabled, "复选框")
			ui.Radio(choice, "a", "单选").Style(interactiveCursorStyle)
		})
	}, 360, 360)
	defer tt.Close()

	for _, label := range []string{"普通按钮", "主要按钮", "选择项", "开关", "复选框", "单选"} {
		if err := tt.Hover(label); err != nil {
			t.Fatalf("hover %q: %v", label, err)
		}
		if got := tt.Cursor(); got != s.CursorPointer {
			t.Fatalf("cursor over %q = %v, want pointer", label, got)
		}
	}
	if err := tt.Hover("禁用按钮"); err != nil {
		t.Fatalf("hover disabled button: %v", err)
	}
	if got := tt.Cursor(); got != s.CursorNotAllowed {
		t.Fatalf("cursor over disabled button = %v, want not-allowed", got)
	}
}

func TestRecordTableSpacingAndInteractiveCursors(t *testing.T) {
	cols := recordTableColumns(852, true, true)
	if len(cols) < 2 || cols[1].Width < 80 {
		t.Fatalf("record type column width = %v, want at least 80", cols[1].Width)
	}

	_, model, _ := testAppWithFixture(t)
	tt := ui.NewTester(model.View, 1200, 800)
	defer tt.Close()
	unlockFixtureModel(t, model, tt)
	loadAlphaRecords(t, model, tt)

	first, ok := tt.Find("host1")
	if !ok {
		t.Fatal("first record row not found")
	}
	second, ok := tt.Find("host2")
	if !ok {
		t.Fatal("second record row not found")
	}
	if dy := second.Y - first.Y; dy < 40 {
		t.Fatalf("record row spacing = %.1f, want at least 40", dy)
	}

	for _, label := range []string{"刷新", "全选当前筛选结果", "选择 @ A 记录"} {
		if err := tt.Hover(label); err != nil {
			t.Fatalf("hover %q: %v", label, err)
		}
		if got := tt.Cursor(); got != s.CursorPointer {
			t.Fatalf("cursor over %q = %v, want pointer", label, got)
		}
	}
	if err := tt.Hover("批量修改"); err != nil {
		t.Fatalf("hover disabled batch edit: %v", err)
	}
	if got := tt.Cursor(); got != s.CursorNotAllowed {
		t.Fatalf("cursor over disabled batch edit = %v, want not-allowed", got)
	}
}

func TestSelectAndMenuOptionCursors(t *testing.T) {
	choice := ui.NewSignal("a")
	tt := ui.NewTester(func() {
		ui.Column().Style(colGap8, s.Padding(12)).Children(func() {
			actionSelect(choice, []string{"a", "b"}, func(v string) string { return v }).Label("选择项")
		})
	}, 360, 240)
	defer tt.Close()
	if err := tt.Click("选择项"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Hover("b"); err != nil {
		t.Fatalf("hover select option: %v", err)
	}
	if got := tt.Cursor(); got != s.CursorPointer {
		t.Fatalf("cursor over select option = %v, want pointer", got)
	}

	_, model, _ := testAppWithFixture(t)
	tt2 := ui.NewTester(model.View, 1200, 800)
	defer tt2.Close()
	unlockFixtureModel(t, model, tt2)
	if err := tt2.Click("更多操作 Aliyun Test"); err != nil {
		t.Fatalf("open account menu: %v", err)
	}
	tt2.Frame()
	if err := tt2.Hover("修改账号与配置"); err != nil {
		t.Fatalf("hover menu item: %v", err)
	}
	if got := tt2.Cursor(); got != s.CursorPointer {
		t.Fatalf("cursor over menu item = %v, want pointer", got)
	}
}
