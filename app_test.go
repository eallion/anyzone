package main

import (
	"encoding/json"
	"path/filepath"
	"testing"
	"time"

	"anyzone/internal/core/config"
	"anyzone/internal/core/security"
	"anyzone/internal/core/store"
)

func newTestApp(t *testing.T) (*App, string) {
	t.Helper()
	configPath := filepath.Join(t.TempDir(), "anyzone.json")
	s, err := store.NewStoreAt(configPath)
	if err != nil {
		t.Fatalf("NewStoreAt failed: %v", err)
	}
	return &App{
		store: s,
		sec:   security.NewSecurityManager(),
	}, configPath
}

func TestChangePinReEncryptsAccountCredentials(t *testing.T) {
	app, configPath := newTestApp(t)

	if err := app.SetupPin("1234"); err != nil {
		t.Fatalf("SetupPin failed: %v", err)
	}

	credsJSON := `{"api_token":"cf-secret-token-123"}`
	acc, err := app.AddAccount("TestCF", config.ProviderCloudflare, credsJSON, "")
	if err != nil {
		t.Fatalf("AddAccount failed: %v", err)
	}

	// 修改为新的 6 位 PIN
	if err := app.ChangePin("1234", "654321"); err != nil {
		t.Fatalf("ChangePin failed: %v", err)
	}

	// 模拟重新启动应用：从磁盘重新加载 store 并用新 PIN 解锁
	reloadedStore, err := store.NewStoreAt(configPath)
	if err != nil {
		t.Fatalf("reload store failed: %v", err)
	}
	reloadedApp := &App{
		store: reloadedStore,
		sec:   security.NewSecurityManager(),
	}

	if err := reloadedApp.VerifyPin("1234"); err == nil {
		t.Fatalf("expected old PIN to fail after ChangePin")
	}
	if err := reloadedApp.VerifyPin("654321"); err != nil {
		t.Fatalf("VerifyPin with new PIN failed: %v", err)
	}

	detail, err := reloadedApp.GetAccountDetail(acc.ID)
	if err != nil {
		t.Fatalf("GetAccountDetail after ChangePin failed: %v", err)
	}

	creds, ok := detail["credentials"].(config.Credentials)
	if !ok {
		t.Fatalf("unexpected credentials type: %T", detail["credentials"])
	}
	if creds.ApiToken != "cf-secret-token-123" {
		t.Fatalf("expected ApiToken %q, got %q", "cf-secret-token-123", creds.ApiToken)
	}
	if got := reloadedApp.GetSettings().PinLength; got != 6 {
		t.Fatalf("expected PinLength 6, got %d", got)
	}
}

func TestChangePinWrongOldPinPreservesExistingData(t *testing.T) {
	app, _ := newTestApp(t)

	if err := app.SetupPin("1234"); err != nil {
		t.Fatalf("SetupPin failed: %v", err)
	}

	credsJSON := `{"api_token":"preserved-token"}`
	acc, err := app.AddAccount("TestCF", config.ProviderCloudflare, credsJSON, "")
	if err != nil {
		t.Fatalf("AddAccount failed: %v", err)
	}

	if err := app.ChangePin("9999", "5678"); err == nil {
		t.Fatalf("expected ChangePin with wrong old PIN to fail")
	}

	// 锁定并确认原 PIN 仍可解锁并读取账号凭据
	app.Lock()
	if err := app.VerifyPin("1234"); err != nil {
		t.Fatalf("VerifyPin with original PIN failed after rejected ChangePin: %v", err)
	}
	detail, err := app.GetAccountDetail(acc.ID)
	if err != nil {
		t.Fatalf("GetAccountDetail failed: %v", err)
	}
	creds := detail["credentials"].(config.Credentials)
	if creds.ApiToken != "preserved-token" {
		t.Fatalf("expected ApiToken %q, got %q", "preserved-token", creds.ApiToken)
	}
}

func TestSetupPinRejectsOverwriteWhenAlreadyConfigured(t *testing.T) {
	app, _ := newTestApp(t)

	if err := app.SetupPin("1234"); err != nil {
		t.Fatalf("SetupPin failed: %v", err)
	}
	if err := app.SetupPin("5678"); err == nil {
		t.Fatalf("expected SetupPin to fail when PIN is already configured")
	}
}

func TestListAllZonesReturnsNonNilSliceAndErrorOnAllDecryptionFailure(t *testing.T) {
	app, _ := newTestApp(t)

	if err := app.SetupPin("1234"); err != nil {
		t.Fatalf("SetupPin failed: %v", err)
	}

	// 注入一个密文损坏的账号，模拟全部账号解密失败的场景
	corrupted := config.Account{
		ID:                   "acc_corrupted",
		Name:                 "BrokenAccount",
		Provider:             config.ProviderCloudflare,
		EncryptedCredentials: "not-valid-cipher",
	}
	if err := app.store.AddAccount(corrupted); err != nil {
		t.Fatalf("AddAccount failed: %v", err)
	}

	zones, err := app.ListAllZones()
	if err == nil {
		t.Fatalf("expected ListAllZones to return error when all accounts fail decryption")
	}
	if zones == nil {
		t.Fatalf("expected ListAllZones to return non-nil slice, got nil")
	}
	raw, marshalErr := json.Marshal(zones)
	if marshalErr != nil {
		t.Fatalf("json.Marshal(zones) failed: %v", marshalErr)
	}
	if string(raw) != "[]" {
		t.Fatalf("expected JSON [], got %s", string(raw))
	}
}

func TestSaveSettingsAllowsZeroPageSizeAndPreservesHiddenZones(t *testing.T) {
	app, _ := newTestApp(t)
	if err := app.SetupPin("1234"); err != nil {
		t.Fatal(err)
	}
	if err := app.ToggleHideZone("acc_1", "example.com", true); err != nil {
		t.Fatal(err)
	}
	s := app.GetSettings()
	s.ZonePageSize = 0
	s.Theme = config.ThemeLight
	s.HiddenZones = nil // 模拟前端保存设置时未携带隐藏列表
	if err := app.SaveSettings(s); err != nil {
		t.Fatal(err)
	}
	got := app.GetSettings()
	if got.ZonePageSize != 0 {
		t.Fatalf("expected ZonePageSize 0, got %d", got.ZonePageSize)
	}
	if len(got.HiddenZones) != 1 || got.HiddenZones[0] != "acc_1:example.com" {
		t.Fatalf("hidden zones were overwritten: %#v", got.HiddenZones)
	}
}

func TestAutoLockExpiresSession(t *testing.T) {
	app, _ := newTestApp(t)
	if err := app.SetupPin("1234"); err != nil {
		t.Fatal(err)
	}
	app.mu.Lock()
	app.lastActive = time.Now().Add(-20 * time.Minute)
	app.mu.Unlock()
	if _, err := app.ListAccounts(); err == nil {
		t.Fatal("expected expired session to be rejected")
	}
}

func TestCredentialHintMasksIdentifier(t *testing.T) {
	cases := []struct {
		provider string
		creds    config.Credentials
		want     string
	}{
		{config.ProviderVolcengine, config.Credentials{AccessKeyId: "AKLTabcdefgh1234567890"}, "AKLT...7890"},
		{config.ProviderBaota, config.Credentials{AccountID: "acct_abcdefgh12345678", AccessKeyId: "ak_12345678"}, "acct...5678"},
		{config.ProviderCloudflare, config.Credentials{ApiToken: "cf-token-1234567890"}, "cf-t...7890"},
	}
	for _, tc := range cases {
		if got := credentialHint(tc.provider, tc.creds); got != tc.want {
			t.Fatalf("credentialHint(%s) = %q, want %q", tc.provider, got, tc.want)
		}
	}
}
