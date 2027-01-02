package desktopui

import (
	"testing"

	"anyzone/internal/provider"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestLineTreeSelectSearchAndKeyboard(t *testing.T) {
	lines := loadJSONFixture[[]provider.LineInfo](t, "lines-aliyun-782.json")
	value := ui.NewSignal("")
	tt := ui.NewTester(func() {
		ui.Column().Style(colGap8, s.Width(320), s.Padding(12)).Children(func() {
			lineTreeSelectWith(lines, value, "全部线路", 184, "按解析线路筛选", "筛选线路")
			ui.Text(func() string { return "当前线路:" + value.Get() }).Label("当前线路显示")
		})
	}, 420, 420)
	defer tt.Close()
	tt.Frame()

	beforeOpen := tt.Stats()
	if err := tt.Click("按解析线路筛选"); err != nil {
		t.Fatalf("open line tree: %v", err)
	}
	tt.Frame()
	if !tt.Focused("搜索线路") {
		t.Fatalf("search input not focused after open")
	}
	tt.Type("City 24")
	tt.Frame()
	if !tt.HasText("Group 0") || !tt.HasText("Region 0 City 24") {
		t.Fatalf("search result missing ancestor or leaf: %v", tt.Texts())
	}
	if made := tt.Stats().Made - beforeOpen.Made; made > 391 {
		t.Fatalf("line tree made %d nodes for 782-node fixture, not virtualized", made)
	}
	// 点击叶子更新线路并关闭弹层，焦点回到触发器
	if err := tt.Click("Region 0 City 24"); err != nil {
		t.Fatalf("click line leaf: %v", err)
	}
	tt.Frame()
	if value.Peek() != "line-0-24" {
		t.Fatalf("selected line = %q, want line-0-24", value.Peek())
	}
	if !tt.Focused("按解析线路筛选") {
		t.Fatalf("focus did not return to trigger after choosing line")
	}

	// 空选项选择全部线路
	if err := tt.Click("按解析线路筛选"); err != nil {
		t.Fatalf("open line tree again: %v", err)
	}
	tt.Frame()
	if err := tt.Click("全部线路"); err != nil {
		t.Fatalf("click empty option: %v", err)
	}
	tt.Frame()
	if value.Peek() != "" {
		t.Fatalf("empty option did not clear line: %q", value.Peek())
	}

	// Escape 关闭弹层并归还焦点
	if err := tt.Click("按解析线路筛选"); err != nil {
		t.Fatalf("open line tree for escape: %v", err)
	}
	tt.Frame()
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if tt.Focused("搜索线路") {
		t.Fatal("Escape did not close line tree popover")
	}
	if !tt.Focused("按解析线路筛选") {
		t.Fatalf("Escape did not return focus to trigger")
	}

	// 键盘 Enter 选中搜索首项
	if err := tt.Click("按解析线路筛选"); err != nil {
		t.Fatalf("open line tree for keyboard: %v", err)
	}
	tt.Frame()
	tt.Type("Region 1 City 3")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if value.Peek() != "line-1-3" {
		t.Fatalf("keyboard selection = %q, want line-1-3", value.Peek())
	}
}

func TestLineTreeSelectKeepUnchangedEmptyOption(t *testing.T) {
	lines := loadJSONFixture[[]provider.LineInfo](t, "lines-aliyun-782.json")
	value := ui.NewSignal("line-0-0")
	tt := ui.NewTester(func() {
		ui.Column().Style(s.Width(320), s.Padding(12)).Children(func() {
			lineTreeSelectWith(lines, value, "保持不变", s.Fill, "解析线路", "保持不变")
		})
	}, 420, 300)
	defer tt.Close()
	tt.Frame()
	if err := tt.Click("解析线路"); err != nil {
		t.Fatalf("open keep-unchanged tree: %v", err)
	}
	tt.Frame()
	if err := tt.Click("保持不变"); err != nil {
		t.Fatalf("click keep-unchanged option: %v", err)
	}
	tt.Frame()
	if value.Peek() != "" {
		t.Fatalf("keep-unchanged option should set empty value, got %q", value.Peek())
	}
}
