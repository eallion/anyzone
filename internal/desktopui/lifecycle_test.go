package desktopui

import (
	"strings"
	"testing"
	"time"

	"anyzone/internal/core/config"

	"github.com/egoist/mygo/ui"
)

func TestPINAndAutoLockLifecycle(t *testing.T) {
	fp := newFixtureProvider(t)
	app, _ := newFixtureService(t, fp)
	model := NewModel(app)
	tt := ui.NewTester(model.View, 1200, 800)
	defer tt.Close()

	waitFor(t, tt, func() bool { return model.phase.Peek() == PhaseSetup })
	if !tt.HasText("初始化安全 PIN 码") {
		t.Fatalf("setup screen not shown: %v", tt.Texts())
	}
	if err := tt.Click("安全 PIN 码"); err != nil {
		t.Fatalf("focus pin input: %v", err)
	}
	tt.Type("1234")
	if err := tt.Click("确认并初始化"); err != nil {
		t.Fatalf("click setup: %v", err)
	}
	waitFor(t, tt, func() bool {
		return model.phase.Peek() == PhaseApp && !model.loadingZones.Peek() && !model.nsRunning.Peek()
	})
	accounts := seedTestAccounts(t, app)
	byProvider := map[string]config.Account{}
	for _, acc := range accounts {
		byProvider[acc.Provider] = acc
	}
	for i := range fp.zones {
		if acc, ok := byProvider[fp.zones[i].Provider]; ok {
			fp.zones[i].AccountID = acc.ID
			fp.zones[i].AccountName = acc.Name
		}
	}
	if err := model.reloadAccounts(); err != nil {
		t.Fatalf("reloadAccounts failed: %v", err)
	}
	waitFor(t, tt, func() bool {
		return len(model.zones.Peek()) == 4 && !model.loadingZones.Peek() && !model.nsRunning.Peek()
	})

	// Ctrl+F 聚焦搜索框
	alpha := zoneByID(t, model, "zone-alpha")
	model.SwitchZone(zoneKey(alpha))
	waitFor(t, tt, func() bool { return len(model.rows.Peek()) == 5000 && !model.recordsLoading.Peek() })
	tt.Key(ui.Cmd, ui.KeyF)
	if !tt.Focused("搜索解析记录") {
		t.Fatalf("Ctrl+F did not focus search input, texts=%v", tt.Texts())
	}

	// 错误 PIN 提示
	tt.Key(ui.Cmd, ui.KeyL)
	waitFor(t, tt, func() bool { return model.phase.Peek() == PhaseUnlock && tt.HasText("安全验证") })
	if err := tt.Click("安全 PIN 码"); err != nil {
		t.Fatalf("focus unlock pin: %v", err)
	}
	tt.Type("0000")
	if err := tt.Click("解锁"); err != nil {
		t.Fatalf("click unlock: %v", err)
	}
	waitFor(t, tt, func() bool { return tt.HasText("PIN 码错误") })
	if !tt.HasText("PIN 码错误") {
		t.Fatalf("wrong pin error missing: %v", tt.Texts())
	}

	// 正确 PIN 解锁
	if err := tt.Click("安全 PIN 码"); err != nil {
		t.Fatalf("focus unlock pin: %v", err)
	}
	tt.Type("1234")
	if err := tt.Click("解锁"); err != nil {
		t.Fatalf("click unlock: %v", err)
	}
	waitFor(t, tt, func() bool {
		return model.phase.Peek() == PhaseApp && !model.loadingZones.Peek() && !model.nsRunning.Peek()
	})

	// 修改 PIN 后旧 PIN 失败、新 PIN 成功
	if err := model.ChangePIN("1234", "5678"); err != nil {
		t.Fatalf("ChangePIN failed: %v", err)
	}
	model.Lock()
	waitFor(t, tt, func() bool { return model.phase.Peek() == PhaseUnlock && tt.HasText("安全验证") })
	tt.Frame()
	tt.Frame()
	if _, ok := tt.Find("安全 PIN 码"); !ok {
		t.Fatalf("pin input not found after lock, texts=%v", tt.Texts())
	}
	if err := tt.Click("安全 PIN 码"); err != nil {
		t.Fatalf("focus unlock pin: %v", err)
	}
	tt.Type("1234")
	if err := tt.Click("解锁"); err != nil {
		t.Fatalf("click unlock: %v", err)
	}
	waitFor(t, tt, func() bool { return tt.HasText("PIN 码错误") })
	if err := tt.Click("安全 PIN 码"); err != nil {
		t.Fatalf("focus unlock pin: %v", err)
	}
	tt.Type("5678")
	if err := tt.Click("解锁"); err != nil {
		t.Fatalf("click unlock: %v", err)
	}
	waitFor(t, tt, func() bool {
		return model.phase.Peek() == PhaseApp && !model.loadingZones.Peek() && !model.nsRunning.Peek()
	})

	// 自动锁定：虚拟时钟推进超过阈值
	alpha = zoneByID(t, model, "zone-alpha")
	model.SwitchZone(zoneKey(alpha))
	waitFor(t, tt, func() bool { return len(model.rows.Peek()) == 5000 && !model.recordsLoading.Peek() })
	model.ToggleRecordSelect(model.rows.Peek()[0].SelectKey, true)
	model.OpenSettings()
	tt.Frame()
	st := app.GetSettings()
	st.AutoLockMinutes = 15
	if err := model.ApplySettings(st); err != nil {
		t.Fatalf("ApplySettings failed: %v", err)
	}
	tt.Frame()
	tt.Advance(16 * time.Minute)
	waitFor(t, tt, func() bool { return model.phase.Peek() == PhaseUnlock && tt.HasText("安全验证") })
	if app.IsUnlocked() {
		t.Fatal("backend session should be locked after auto-lock")
	}
	if len(model.accounts.Peek()) != 0 || len(model.zones.Peek()) != 0 || len(model.records.Peek()) != 0 || len(model.nsCache.Peek()) != 0 {
		t.Fatalf("sensitive state not cleared after auto-lock")
	}
	if model.selectedZoneKey.Peek() != "" || model.recordQuery.Peek() != "" || model.selectedKeys.Len() != 0 {
		t.Fatalf("selection/search state not cleared after auto-lock")
	}
	if model.settingsOpen.Peek() || model.accountDialog.Peek() != nil || model.recordDialog.Peek() != nil {
		t.Fatalf("dialogs not cleared after auto-lock")
	}
	for _, text := range tt.Texts() {
		if strings.Contains(text, "ak-test") || strings.Contains(text, "sk-test") || strings.Contains(text, "5678") {
			t.Fatalf("sensitive text leaked after lock: %q", text)
		}
	}

	// 忘记 PIN 重置需要确认
	if err := tt.Click("忘记 PIN 码？重置应用"); err != nil {
		t.Fatalf("click forgot pin: %v", err)
	}
	tt.Frame()
	if !tt.HasText("重置应用") || !tt.HasText("取消") {
		t.Fatalf("reset confirmation not shown: %v", tt.Texts())
	}
	if err := tt.Click("取消"); err != nil {
		t.Fatalf("cancel reset: %v", err)
	}
	tt.Frame()
	if model.phase.Peek() != PhaseUnlock || !app.IsPinConfigured() {
		t.Fatal("cancel reset must keep PIN and unlock screen")
	}
	if err := tt.Click("忘记 PIN 码？重置应用"); err != nil {
		t.Fatalf("click forgot pin again: %v", err)
	}
	tt.Frame()
	if err := tt.Click("重置"); err != nil {
		t.Fatalf("confirm reset: %v", err)
	}
	waitFor(t, tt, func() bool { return model.phase.Peek() == PhaseSetup })
	if app.IsPinConfigured() {
		t.Fatal("reset should clear PIN configuration")
	}
	if len(app.GetSettings().HiddenZones) != 0 {
		t.Fatal("reset should clear settings")
	}
}
