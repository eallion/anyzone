package store

import (
	"encoding/json"
	"path/filepath"
	"testing"

	"anyzone/internal/core/config"
)

func TestExportImportStoreDataRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "anyzone.json")
	s, err := NewStoreAt(path)
	if err != nil {
		t.Fatal(err)
	}
	settings := s.GetSettings()
	settings.ZonePageSize = 10
	settings.Theme = config.ThemeDark
	settings.HiddenZones = []string{"acc_1:example.com"}
	acc := config.Account{ID: "acc_1", Name: "CF", Provider: config.ProviderCloudflare, EncryptedCredentials: "encrypted"}
	if err := s.SaveAll(settings, []config.Account{acc}); err != nil {
		t.Fatal(err)
	}
	raw, err := s.ExportJSON()
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := ParseStoreData(raw)
	if err != nil {
		t.Fatal(err)
	}
	if parsed.Settings.ZonePageSize != 10 || parsed.Settings.Theme != config.ThemeDark {
		t.Fatalf("unexpected settings: %+v", parsed.Settings)
	}
	if len(parsed.Accounts) != 1 || parsed.Accounts[0].EncryptedCredentials != "encrypted" {
		t.Fatalf("unexpected accounts: %+v", parsed.Accounts)
	}

	otherPath := filepath.Join(t.TempDir(), "other.json")
	other, err := NewStoreAt(otherPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := other.ReplaceData(parsed); err != nil {
		t.Fatal(err)
	}
	got := other.GetSettings()
	if got.ZonePageSize != 10 || len(got.HiddenZones) != 1 {
		t.Fatalf("replace failed: %+v", got)
	}
	reloaded, err := NewStoreAt(otherPath)
	if err != nil {
		t.Fatal(err)
	}
	if reloaded.GetSettings().Theme != config.ThemeDark || len(reloaded.ListAccounts()) != 1 {
		t.Fatalf("reload after replace failed: %+v", reloaded.GetSettings())
	}
}

func TestParseStoreDataRejectsInvalidJSON(t *testing.T) {
	if _, err := ParseStoreData([]byte("not-json")); err == nil {
		t.Fatal("expected error for invalid JSON")
	}
}

func TestDefaultZonePageSizeIsTen(t *testing.T) {
	if got := config.DefaultSettings().ZonePageSize; got != 10 {
		t.Fatalf("expected default ZonePageSize 10, got %d", got)
	}
	raw, _ := json.Marshal(config.DefaultSettings())
	if len(raw) == 0 {
		t.Fatal("marshal failed")
	}
}
