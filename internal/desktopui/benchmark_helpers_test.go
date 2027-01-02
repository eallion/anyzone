package desktopui

import (
	"context"
	"testing"

	"anyzone/internal/core/config"
	"anyzone/internal/core/dnsutil"
	"anyzone/internal/core/store"
	"anyzone/internal/provider"
	"anyzone/internal/service"
)

func newBenchmarkApp(configPath string, fp *fixtureProvider) (*service.App, error) {
	st, err := store.NewStoreAt(configPath)
	if err != nil {
		return nil, err
	}
	app := service.NewAppWithStore(st)
	app.SetProviderFactory(func(account config.Account, creds config.Credentials, settings config.Settings) (provider.DNSProvider, error) {
		return &scopedFixtureProvider{fixtureProvider: fp, accountID: account.ID}, nil
	})
	app.SetNSCheckFunc(func(ctx context.Context, domain, expectedProvider string) dnsutil.NSCheckResult {
		return dnsutil.NSCheckResult{
			Domain: domain, ExpectedProvider: expectedProvider,
			ActualNS:  []string{"ns1." + expectedProvider + ".example"},
			IsMatched: true, DetectedProvider: expectedProvider, Status: "matched",
		}
	})
	return app, nil
}

func seedBenchmarkAccounts(tb testing.TB, app *service.App, fp *fixtureProvider) {
	tb.Helper()
	specs := []struct {
		name     string
		provider string
		creds    string
	}{
		{"Aliyun Test", config.ProviderAliyun, `{"access_key_id":"ak-test-123456","access_key_secret":"sk-test-123456"}`},
		{"Cloudflare Test", config.ProviderCloudflare, `{"api_token":"cf-token-123456"}`},
		{"EdgeOne Test", config.ProviderTencentEdgeOne, `{"access_key_id":"eo-id-123456","access_key_secret":"eo-secret-123456"}`},
		{"DNSPod Test", config.ProviderDNSPod, `{"token_id":"dp-id-123456","token":"dp-token-123456"}`},
	}
	byProvider := map[string]config.Account{}
	for _, spec := range specs {
		acc, err := app.AddAccount(spec.name, spec.provider, spec.creds, "")
		if err != nil {
			tb.Fatalf("AddAccount(%s): %v", spec.name, err)
		}
		byProvider[spec.provider] = *acc
	}
	for i := range fp.zones {
		if acc, ok := byProvider[fp.zones[i].Provider]; ok {
			fp.zones[i].AccountID = acc.ID
			fp.zones[i].AccountName = acc.Name
		}
	}
}

func zoneByIDBench(b *testing.B, model *Model, id string) provider.Zone {
	b.Helper()
	for _, z := range model.zones.Peek() {
		if z.ID == id {
			return z
		}
	}
	b.Fatalf("zone %s not found", id)
	return provider.Zone{}
}
