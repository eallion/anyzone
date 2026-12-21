package provider

import (
	"testing"

	"anyzone/internal/core/config"
)

func TestProviderMetasUniqueAndComplete(t *testing.T) {
	seen := map[string]bool{}
	for _, m := range GetProviderMetas() {
		if m.Key == "" || m.Name == "" || m.Short == "" || m.CredKind == "" || len(m.RecordTypes) == 0 {
			t.Fatalf("incomplete meta: %+v", m)
		}
		if seen[m.Key] {
			t.Fatalf("duplicate meta key %s", m.Key)
		}
		seen[m.Key] = true
	}
}

func TestFactoryRejectsRemovedProviders(t *testing.T) {
	for _, key := range []string{config.ProviderAWSRoute53, config.ProviderVultr, config.ProviderBIND9, "unknown"} {
		if _, err := CreateProviderWithClient(config.Account{Provider: key}, config.Credentials{}, nil); err == nil {
			t.Fatalf("expected unsupported provider error for %s", key)
		}
	}
}
