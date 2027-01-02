package desktopui

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"anyzone/internal/core/config"
	"anyzone/internal/core/store"
	"anyzone/internal/service"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func TestConfigIONativeCancelAndRoundTrip(t *testing.T) {
	app, model, _ := testAppWithFixture(t)
	tt := ui.NewTester(model.View, 1200, 800)
	defer tt.Close()
	unlockFixtureModel(t, model, tt)

	origSave, origOpen := configSaveDialog, configOpenDialog
	defer func() {
		configSaveDialog = origSave
		configOpenDialog = origOpen
	}()

	// 取消保存/打开对话框均 no-op
	configSaveDialog = func(parent *mygo.Window, defaultPath string) (string, error) { return "", nil }
	configOpenDialog = func(parent *mygo.Window) (string, error) { return "", nil }
	if err := model.ExportConfig(); err != nil {
		t.Fatalf("cancel export returned error: %v", err)
	}
	if err := model.ImportConfig(); err != nil {
		t.Fatalf("cancel import returned error: %v", err)
	}
	if model.phase.Peek() != PhaseApp || !app.IsUnlocked() {
		t.Fatal("cancelled config IO must not change state")
	}

	// 导出权限 0600
	dir := t.TempDir()
	exportPath := filepath.Join(dir, "backup.json")
	configSaveDialog = func(parent *mygo.Window, defaultPath string) (string, error) { return exportPath, nil }
	if err := model.ExportConfig(); err != nil {
		t.Fatalf("export failed: %v", err)
	}
	info, err := os.Stat(exportPath)
	if err != nil {
		t.Fatalf("export file missing: %v", err)
	}
	if info.Mode().Perm() != 0600 {
		t.Fatalf("export file mode = %o, want 600", info.Mode().Perm())
	}
	raw, err := os.ReadFile(exportPath)
	if err != nil {
		t.Fatalf("read export: %v", err)
	}
	data, err := store.ParseStoreData(raw)
	if err != nil {
		t.Fatalf("exported JSON invalid: %v", err)
	}
	if len(data.Accounts) != 4 || !data.Settings.IsPinConfigured {
		t.Fatalf("exported data mismatch: accounts=%d pin=%v", len(data.Accounts), data.Settings.IsPinConfigured)
	}

	openWithBytes := func(content []byte) {
		p := filepath.Join(dir, "import.json")
		if err := os.WriteFile(p, content, 0600); err != nil {
			t.Fatalf("write import file: %v", err)
		}
		configOpenDialog = func(parent *mygo.Window) (string, error) { return p, nil }
	}
	assertRejected := func(name string, content []byte) {
		t.Helper()
		openWithBytes(content)
		if err := model.ImportConfig(); err == nil {
			t.Fatalf("%s: import should fail", name)
		}
		tt.Frame()
		if model.phase.Peek() != PhaseApp || !app.IsUnlocked() {
			t.Fatalf("%s: failed import must keep current config and session", name)
		}
		if got := len(model.accounts.Peek()); got != 4 {
			t.Fatalf("%s: accounts changed to %d", name, got)
		}
	}

	// 重复 ID
	dup := data
	dup.Accounts = append(append([]config.Account(nil), data.Accounts...), data.Accounts[0])
	dupRaw, _ := json.Marshal(dup)
	assertRejected("duplicate id", dupRaw)

	// 未知厂商
	unknown := data
	unknown.Accounts = append([]config.Account(nil), data.Accounts...)
	unknown.Accounts[0].Provider = "unknown_provider"
	unknownRaw, _ := json.Marshal(unknown)
	assertRejected("unknown provider", unknownRaw)

	// 超过 5 MiB
	tooBig := make([]byte, 5<<20+1)
	for i := range tooBig {
		tooBig[i] = ' '
	}
	assertRejected("too large", tooBig)

	// 导入旧 Wails 导出的同格式配置（另一 PIN 与凭据）
	legacyStore, err := store.NewStoreAt(filepath.Join(dir, "legacy.json"))
	if err != nil {
		t.Fatalf("legacy store: %v", err)
	}
	legacyApp := service.NewAppWithStore(legacyStore)
	if err := legacyApp.SetupPin("9999"); err != nil {
		t.Fatalf("legacy SetupPin: %v", err)
	}
	if _, err := legacyApp.AddAccount("Legacy Account", config.ProviderCloudflare, `{"api_token":"legacy-token-123456"}`, ""); err != nil {
		t.Fatalf("legacy AddAccount: %v", err)
	}
	legacyRaw, err := legacyApp.ExportConfigJSON()
	if err != nil {
		t.Fatalf("legacy export: %v", err)
	}
	openWithBytes(legacyRaw)
	if err := model.ImportConfig(); err != nil {
		t.Fatalf("legacy import failed: %v", err)
	}
	tt.Frame()
	if app.IsUnlocked() {
		t.Fatal("import must lock the session")
	}
	if model.phase.Peek() != PhaseUnlock || !model.pinConfigured.Peek() {
		t.Fatalf("import should go to unlock screen: phase=%q configured=%v", model.phase.Peek(), model.pinConfigured.Peek())
	}
	if err := model.Unlock("1234"); err == nil {
		t.Fatal("old PIN must fail after importing config with another PIN")
	}
	if err := model.Unlock("9999"); err != nil {
		t.Fatalf("imported PIN unlock failed: %v", err)
	}
	waitFor(t, tt, func() bool {
		return model.phase.Peek() == PhaseApp && !model.loadingZones.Peek() && !model.nsRunning.Peek()
	})
	accounts := model.accounts.Peek()
	if len(accounts) != 1 || accounts[0].Name != "Legacy Account" || accounts[0].CredentialHint == "" {
		t.Fatalf("legacy accounts not readable after import: %+v", accounts)
	}
	detail, err := app.GetAccountDetail(accounts[0].ID)
	if err != nil {
		t.Fatalf("GetAccountDetail after import: %v", err)
	}
	creds, ok := detail["credentials"].(config.Credentials)
	if !ok {
		raw, _ := json.Marshal(detail["credentials"])
		_ = json.Unmarshal(raw, &creds)
	}
	if creds.ApiToken != "legacy-token-123456" {
		t.Fatalf("imported credentials mismatch: %+v", creds)
	}
}
