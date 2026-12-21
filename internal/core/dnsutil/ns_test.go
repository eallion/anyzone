package dnsutil

import "testing"

func TestNSMatchesBoundary(t *testing.T) {
	if !nsMatches("ns1.cloudflare.com", "cloudflare.com") {
		t.Fatal("expected subdomain match")
	}
	if nsMatches("evilcloudflare.com", "cloudflare.com") {
		t.Fatal("substring without label boundary must not match")
	}
	if !nsMatches("cloudflare.com", "cloudflare.com") {
		t.Fatal("expected exact match")
	}
}

func TestProviderNSSuffixOrderStable(t *testing.T) {
	seen := map[string]bool{}
	for _, item := range providerNSSuffixes {
		if seen[item.Provider] {
			t.Fatalf("duplicate provider %s", item.Provider)
		}
		seen[item.Provider] = true
	}
}
