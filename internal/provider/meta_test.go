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
		if !m.SupportsNS && !m.SupportsCNAME {
			t.Fatalf("provider %s must declare at least one zone access mode", m.Key)
		}
		if seen[m.Key] {
			t.Fatalf("duplicate meta key %s", m.Key)
		}
		seen[m.Key] = true
	}
}

func TestHybridProviderAccessCapabilities(t *testing.T) {
	for _, key := range []string{"aliyun_esa", "tencent_edgeone"} {
		m, ok := GetProviderMeta(key)
		if !ok {
			t.Fatalf("missing meta %s", key)
		}
		if !m.SupportsNS || !m.SupportsCNAME {
			t.Fatalf("provider %s must support both NS and CNAME access: %+v", key, m)
		}
	}
}

func TestFactoryRejectsRemovedProviders(t *testing.T) {
	for _, key := range []string{config.ProviderAWSRoute53, config.ProviderVultr, config.ProviderBIND9, "unknown"} {
		if _, err := CreateProviderWithClient(config.Account{Provider: key}, config.Credentials{}, nil); err == nil {
			t.Fatalf("expected unsupported provider error for %s", key)
		}
	}
}
