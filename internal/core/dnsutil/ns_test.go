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

func TestDetectProvider(t *testing.T) {
	cases := []struct {
		ns   []string
		want string
	}{
		{[]string{"ns1.cloudflare.com", "ns2.cloudflare.com"}, "cloudflare"},
		{[]string{"male1-1.ialicdn.com", "female1-1.ialicdn.com"}, "aliyun_esa"},
		{[]string{"ns1.alidns.com", "ns2.alidns.com"}, "aliyun"},
		{[]string{"ns1.teodns.com", "ns2.teodns.com"}, "tencent_edgeone"},
		{[]string{"ns1.qeodns.com", "ns2.qeodns.com"}, "tencent_edgeone"},
		{[]string{"ns1.volces.com", "ns2.volces.com"}, "volcengine"},
		{[]string{"ns1.vultr.com", "ns2.vultr.com"}, "vultr"},
		{[]string{"ns1.bunny.net", "ns2.bunny.net"}, "bunny"},
		{[]string{"ns1.desec.io", "ns2.desec.org"}, "desec"},
		{[]string{"ns1.edgeone.ai", "ns2.edgeone.ai"}, "tencent_edgeone"},
		{[]string{"ns1.baotadns.com", "ns2.baotadns.com"}, "baota"},
		{[]string{"ns1.51dns.com", "ns2.51dns.com"}, "baota"},
		{[]string{"ns1.dnspod.net", "ns2.dnspod.net"}, "dnspod"},
		{[]string{"ns1.example.net"}, "other"},
	}
	for _, tc := range cases {
		if got := detectProvider(tc.ns); got != tc.want {
			t.Fatalf("detectProvider(%v) = %q, want %q", tc.ns, got, tc.want)
		}
	}
}
