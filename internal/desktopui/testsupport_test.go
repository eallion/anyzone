package desktopui

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"testing"
	"time"

	"anyzone/internal/core/config"
	"anyzone/internal/core/dnsutil"
	"anyzone/internal/core/store"
	"anyzone/internal/provider"
	"anyzone/internal/service"
)

// fixtureProvider 是供桌面 UI 测试使用的内存 DNSProvider 实现。
type fixtureProvider struct {
	zones   []provider.Zone
	records map[string][]provider.Record
	lines   map[string][]provider.LineInfo
	delays  map[string]time.Duration

	mu      sync.Mutex
	created []provider.Record
	updated []provider.Record
	deleted []string
	testErr error
}

func (f *fixtureProvider) wait(ctx context.Context, key string) error {
	if f.delays == nil {
		return nil
	}
	d := f.delays[key]
	if d <= 0 {
		return nil
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func copyRecord(r provider.Record) provider.Record {
	out := r
	if r.Proxied != nil {
		v := *r.Proxied
		out.Proxied = &v
	}
	return out
}

func copyRecords(in []provider.Record) []provider.Record {
	out := make([]provider.Record, len(in))
	for i, r := range in {
		out[i] = copyRecord(r)
	}
	return out
}

func copyZones(in []provider.Zone) []provider.Zone {
	out := make([]provider.Zone, len(in))
	for i, z := range in {
		out[i] = z
		out[i].ActualNS = append([]string(nil), z.ActualNS...)
	}
	return out
}

func copyLines(in []provider.LineInfo) []provider.LineInfo {
	out := make([]provider.LineInfo, len(in))
	for i, l := range in {
		out[i] = l
		out[i].Children = copyLines(l.Children)
	}
	return out
}

func (f *fixtureProvider) TestConnection(ctx context.Context) error {
	if err := f.wait(ctx, "test"); err != nil {
		return err
	}
	return f.testErr
}

func (f *fixtureProvider) ListZones(ctx context.Context) ([]provider.Zone, error) {
	if err := f.wait(ctx, "zones"); err != nil {
		return nil, err
	}
	return copyZones(f.zones), nil
}

func (f *fixtureProvider) ListRecords(ctx context.Context, zoneID string, zoneName string) ([]provider.Record, error) {
	if err := f.wait(ctx, "records:"+zoneID); err != nil {
		return nil, err
	}
	if err := f.wait(ctx, "records:"+zoneName); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	recs := f.records[zoneID]
	if recs == nil {
		recs = f.records[zoneName]
	}
	return copyRecords(recs), nil
}

func (f *fixtureProvider) GetSupportLines(ctx context.Context, zoneID string, zoneName string) ([]provider.LineInfo, error) {
	if err := f.wait(ctx, "lines:"+zoneID); err != nil {
		return nil, err
	}
	if err := f.wait(ctx, "lines:"+zoneName); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	lines := f.lines[zoneID]
	if lines == nil {
		lines = f.lines[zoneName]
	}
	return copyLines(lines), nil
}

func (f *fixtureProvider) createdRecords() []provider.Record {
	f.mu.Lock()
	defer f.mu.Unlock()
	return copyRecords(f.created)
}

func (f *fixtureProvider) updatedRecords() []provider.Record {
	f.mu.Lock()
	defer f.mu.Unlock()
	return copyRecords(f.updated)
}

func (f *fixtureProvider) deletedIDs() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.deleted...)
}

func (f *fixtureProvider) recordsFor(zoneID string) []provider.Record {
	f.mu.Lock()
	defer f.mu.Unlock()
	return copyRecords(f.records[zoneID])
}

func (f *fixtureProvider) CreateRecord(ctx context.Context, zoneID string, zoneName string, r provider.Record) (*provider.Record, error) {
	if err := f.wait(ctx, "create:"+zoneID); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	rec := copyRecord(r)
	if rec.ID == "" {
		rec.ID = "created-" + rec.Type + "-" + rec.Name
	}
	rec.ZoneID = zoneID
	rec.ZoneName = zoneName
	f.created = append(f.created, copyRecord(rec))
	key := zoneID
	f.records[key] = append(copyRecords(f.records[key]), copyRecord(rec))
	return &rec, nil
}

func (f *fixtureProvider) UpdateRecord(ctx context.Context, zoneID string, zoneName string, r provider.Record) (*provider.Record, error) {
	if err := f.wait(ctx, "update:"+zoneID); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.updated = append(f.updated, copyRecord(r))
	recs := f.records[zoneID]
	for i := range recs {
		if recs[i].ID == r.ID {
			recs[i] = copyRecord(r)
		}
	}
	f.records[zoneID] = recs
	out := copyRecord(r)
	return &out, nil
}

func (f *fixtureProvider) DeleteRecord(ctx context.Context, zoneID string, zoneName string, recordID string) error {
	if err := f.wait(ctx, "delete:"+zoneID); err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.deleted = append(f.deleted, recordID)
	recs := f.records[zoneID]
	out := recs[:0]
	for _, r := range recs {
		if r.ID != recordID {
			out = append(out, r)
		}
	}
	f.records[zoneID] = out
	return nil
}

func loadJSONFixture[T any](t testing.TB, name string) T {
	t.Helper()
	var out T
	raw, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatalf("read fixture %s: %v", name, err)
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("parse fixture %s: %v", name, err)
	}
	return out
}

func newFixtureProvider(t testing.TB) *fixtureProvider {
	t.Helper()
	zones := loadJSONFixture[[]provider.Zone](t, "zones.json")
	records := loadJSONFixture[[]provider.Record](t, "records-5000.json")
	lines := loadJSONFixture[[]provider.LineInfo](t, "lines-aliyun-782.json")
	fp := &fixtureProvider{
		zones: zones,
		records: map[string][]provider.Record{
			"zone-alpha": records,
			"zone-beta": {
				{ID: "beta-1", ZoneID: "zone-beta", ZoneName: "beta.test", Type: "A", Name: "@", Content: "198.51.100.10", TTL: 1},
				{ID: "beta-2", ZoneID: "zone-beta", ZoneName: "beta.test", Type: "CNAME", Name: "www", Content: "alpha.test", TTL: 600},
			},
			"zone-gamma": {
				{ID: "gamma-1", ZoneID: "zone-gamma", ZoneName: "gamma.test", Type: "TXT", Name: "@", Content: "v=spf1 -all", TTL: 600},
			},
			"zone-delta": {
				{ID: "delta-1", ZoneID: "zone-delta", ZoneName: "delta.test", Type: "A", Name: "@", Content: "192.0.2.55", TTL: 600},
			},
		},
		lines:  map[string][]provider.LineInfo{"zone-alpha": lines},
		delays: map[string]time.Duration{},
	}
	return fp
}

type scopedFixtureProvider struct {
	*fixtureProvider
	accountID string
}

func (s *scopedFixtureProvider) ListZones(ctx context.Context) ([]provider.Zone, error) {
	zones, err := s.fixtureProvider.ListZones(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]provider.Zone, 0, len(zones))
	for _, z := range zones {
		if z.AccountID == s.accountID {
			out = append(out, z)
		}
	}
	return out, nil
}

func newFixtureService(t *testing.T, fp *fixtureProvider) (*service.App, *store.Store) {
	t.Helper()
	configPath := filepath.Join(t.TempDir(), "anyzone.json")
	st, err := store.NewStoreAt(configPath)
	if err != nil {
		t.Fatalf("store.NewStoreAt failed: %v", err)
	}
	app := service.NewAppWithStore(st)
	app.SetProviderFactory(func(account config.Account, creds config.Credentials, settings config.Settings) (provider.DNSProvider, error) {
		return &scopedFixtureProvider{fixtureProvider: fp, accountID: account.ID}, nil
	})
	app.SetNSCheckFunc(func(ctx context.Context, domain, expectedProvider string) dnsutil.NSCheckResult {
		return dnsutil.NSCheckResult{
			Domain:           domain,
			ExpectedProvider: expectedProvider,
			ActualNS:         []string{"ns1." + expectedProvider + ".example"},
			IsMatched:        true,
			DetectedProvider: expectedProvider,
			Status:           "matched",
		}
	})
	return app, st
}

func seedTestAccounts(t *testing.T, app *service.App) []config.Account {
	t.Helper()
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
	out := make([]config.Account, 0, len(specs))
	for _, spec := range specs {
		acc, err := app.AddAccount(spec.name, spec.provider, spec.creds, "")
		if err != nil {
			t.Fatalf("AddAccount(%s) failed: %v", spec.name, err)
		}
		out = append(out, *acc)
	}
	return out
}

// testAppWithFixture 创建已设置 PIN 并预置四个测试账号的服务与模型。
func testAppWithFixture(t *testing.T) (*service.App, *Model, *fixtureProvider) {
	t.Helper()
	fp := newFixtureProvider(t)
	app, _ := newFixtureService(t, fp)
	if err := app.SetupPin("1234"); err != nil {
		t.Fatalf("SetupPin failed: %v", err)
	}
	accounts := seedTestAccounts(t, app)
	byProvider := make(map[string]config.Account, len(accounts))
	for _, acc := range accounts {
		byProvider[acc.Provider] = acc
	}
	for i := range fp.zones {
		if acc, ok := byProvider[fp.zones[i].Provider]; ok {
			fp.zones[i].AccountID = acc.ID
			fp.zones[i].AccountName = acc.Name
		}
	}
	return app, NewModel(app), fp
}

func waitFor(t *testing.T, tt interface {
	Frame()
}, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for {
		if cond() {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("condition not met before timeout")
		}
		runtime.Gosched()
		tt.Frame()
		time.Sleep(time.Millisecond)
	}
}

func waitForCondition(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("condition not met before timeout")
		}
		runtime.Gosched()
		time.Sleep(time.Millisecond)
	}
}

func TestFixtureProviderHonorsContext(t *testing.T) {
	fp := newFixtureProvider(t)
	fp.delays["records:zone-alpha"] = 5 * time.Second

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := fp.ListRecords(ctx, "zone-alpha", "alpha.test"); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}

	fp.delays["records:zone-beta"] = 10 * time.Millisecond
	recs, err := fp.ListRecords(context.Background(), "zone-beta", "beta.test")
	if err != nil {
		t.Fatalf("ListRecords with delay failed: %v", err)
	}
	if len(recs) != 2 || recs[0].Content != "198.51.100.10" {
		t.Fatalf("unexpected delayed records: %#v", recs)
	}
	recs[0].Content = "mutated"
	again, err := fp.ListRecords(context.Background(), "zone-beta", "beta.test")
	if err != nil {
		t.Fatalf("ListRecords second call failed: %v", err)
	}
	if again[0].Content == "mutated" {
		t.Fatal("ListRecords must return a copy of fixture records")
	}

	zones, err := fp.ListZones(context.Background())
	if err != nil || len(zones) == 0 {
		t.Fatalf("ListZones failed: %v %#v", err, zones)
	}
	zones[0].Name = "mutated.test"
	zonesAgain, _ := fp.ListZones(context.Background())
	if zonesAgain[0].Name == "mutated.test" {
		t.Fatal("ListZones must return a copy of fixture zones")
	}
}
