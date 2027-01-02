package desktopui

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"anyzone/internal/core/config"
	"anyzone/internal/core/dnsutil"
	"anyzone/internal/provider"
	"anyzone/internal/service"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

const (
	PhaseLoading = "loading"
	PhaseSetup   = "setup"
	PhaseUnlock  = "unlock"
	PhaseApp     = "app"
	PhaseError   = "error"
)

type recordRow struct {
	SelectKey string
	Record    provider.Record
}

func recordKey(r provider.Record) string {
	if strings.TrimSpace(r.ID) != "" {
		return r.ID
	}
	return fmt.Sprintf("%s:%s:%s", r.Type, r.Name, r.Content)
}

func settingsEqual(a, b config.Settings) bool {
	return a.IsPinConfigured == b.IsPinConfigured &&
		a.PinLength == b.PinLength &&
		a.PinSalt == b.PinSalt &&
		a.PinVerifier == b.PinVerifier &&
		a.AutoLockMinutes == b.AutoLockMinutes &&
		a.ProxyEnabled == b.ProxyEnabled &&
		a.ProxyURL == b.ProxyURL &&
		a.ProxyRouting == b.ProxyRouting &&
		a.Theme == b.Theme &&
		a.AggregateAllDefault == b.AggregateAllDefault &&
		a.ZonePageSize == b.ZonePageSize &&
		slices.Equal(a.HiddenZones, b.HiddenZones)
}

func metaEqual(a, b provider.ProviderMeta) bool {
	return a.Key == b.Key && a.Name == b.Name && a.Short == b.Short && a.Group == b.Group &&
		a.CredKind == b.CredKind && a.SupportsLines == b.SupportsLines &&
		a.SupportsProxied == b.SupportsProxied && a.SupportsComments == b.SupportsComments &&
		a.SupportsNS == b.SupportsNS && a.SupportsCNAME == b.SupportsCNAME &&
		a.NeedsRegion == b.NeedsRegion && a.AKLabel == b.AKLabel && a.SKLabel == b.SKLabel &&
		a.Help == b.Help && slices.Equal(a.RecordTypes, b.RecordTypes)
}

func metasEqual(a, b []provider.ProviderMeta) bool {
	return slices.EqualFunc(a, b, metaEqual)
}

func zoneEqual(a, b provider.Zone) bool {
	return a.ID == b.ID && a.Name == b.Name && a.Status == b.Status && a.Provider == b.Provider &&
		a.AccountID == b.AccountID && a.AccountName == b.AccountName &&
		slices.Equal(a.ActualNS, b.ActualNS) && a.NSStatus == b.NSStatus &&
		a.DetectedProvider == b.DetectedProvider && a.IsHidden == b.IsHidden && a.AccessType == b.AccessType
}

func zonesEqual(a, b []provider.Zone) bool {
	return slices.EqualFunc(a, b, zoneEqual)
}

func recordEqual(a, b provider.Record) bool {
	proxiedEqual := a.Proxied == nil && b.Proxied == nil
	if a.Proxied != nil && b.Proxied != nil {
		proxiedEqual = *a.Proxied == *b.Proxied
	}
	return a.ID == b.ID && a.ZoneID == b.ZoneID && a.ZoneName == b.ZoneName &&
		a.Type == b.Type && a.Name == b.Name && a.Content == b.Content && a.TTL == b.TTL &&
		a.Priority == b.Priority && proxiedEqual && a.Comment == b.Comment &&
		a.Line == b.Line && a.LineName == b.LineName
}

func recordsEqual(a, b []provider.Record) bool {
	return slices.EqualFunc(a, b, recordEqual)
}

func linesEqual(a, b []provider.LineInfo) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].ID != b[i].ID || a[i].Key != b[i].Key || a[i].Name != b[i].Name || a[i].FullName != b[i].FullName {
			return false
		}
		if !linesEqual(a[i].Children, b[i].Children) {
			return false
		}
	}
	return true
}

func nsResultEqual(a, b dnsutil.NSCheckResult) bool {
	return a.AccountID == b.AccountID && a.ExpectedProvider == b.ExpectedProvider &&
		a.Domain == b.Domain && slices.Equal(a.ActualNS, b.ActualNS) &&
		a.IsMatched == b.IsMatched && a.DetectedProvider == b.DetectedProvider &&
		a.Status == b.Status && a.ErrorMessage == b.ErrorMessage
}

func nsCacheEqual(a, b map[string]dnsutil.NSCheckResult) bool {
	if len(a) != len(b) {
		return false
	}
	for k, va := range a {
		vb, ok := b[k]
		if !ok || !nsResultEqual(va, vb) {
			return false
		}
	}
	return true
}

func accountsEqual(a, b []config.Account) bool {
	return slices.Equal(a, b)
}

func rowSliceEqual(a, b []*recordRow) bool {
	return slices.Equal(a, b)
}

func ptrEqual[T comparable](a, b *T) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

type accountDialogState struct {
	AccountID string
}

type recordDialogState struct {
	RecordID string
}

type confirmState struct {
	Title     string
	Message   string
	OKLabel   string
	Variant   string
	OnConfirm func()
}

type Model struct {
	app    *service.App
	ctx    *ui.Context
	window *mygo.Window

	phase         *ui.Signal[string]
	fatal         *ui.Signal[string]
	pinConfigured *ui.Signal[bool]
	version       *ui.Signal[string]
	settings      *ui.Signal[config.Settings]
	metas         *ui.Signal[[]provider.ProviderMeta]
	themeSetting  *ui.Signal[string]

	accounts          *ui.Signal[[]config.Account]
	allMode           *ui.Signal[bool]
	selectedAccountID *ui.Signal[string]
	expandedAccountID *ui.Signal[string]
	accountSort       *ui.Signal[string]
	zones             *ui.Signal[[]provider.Zone]
	selectedZoneKey   *ui.Signal[string]
	zoneFilter        *ui.Signal[string]
	zoneSort          *ui.Signal[string]
	loadingZones      *ui.Signal[bool]
	zonesError        *ui.Signal[string]
	nsCache           *ui.Signal[map[string]dnsutil.NSCheckResult]
	nsRunning         *ui.Signal[bool]
	showMore          *ui.Set[string]

	records        *ui.Signal[[]provider.Record]
	rows           *ui.Signal[[]*recordRow]
	lines          *ui.Signal[[]provider.LineInfo]
	recordsLoading *ui.Signal[bool]
	recordsError   *ui.Signal[string]
	recordsTick    *ui.Signal[int]
	recordQuery    *ui.Signal[string]
	debouncedQuery *ui.Signal[string]
	typeFilter     *ui.Signal[string]
	lineFilter     *ui.Signal[string]
	selectedKeys   *ui.Set[string]

	testingAccounts  *ui.Set[string]
	deletingAccounts *ui.Set[string]

	accountDialog *ui.Signal[*accountDialogState]
	recordDialog  *ui.Signal[*recordDialogState]
	batchEditOpen *ui.Signal[bool]
	migrateOpen   *ui.Signal[bool]
	settingsOpen  *ui.Signal[bool]
	confirmState  *ui.Signal[*confirmState]

	queryTimer    func()
	searchInput   ui.Element
	zonesReq      atomic.Uint64
	recordsReq    atomic.Uint64
	nsReq         atomic.Uint64
	initialOnce   sync.Once
	autoLockOnce  bool
	lastActivity  atomic.Int64
	lastZoneForNS atomic.Uint64
}

func NewModel(app *service.App) *Model {
	m := &Model{
		app:               app,
		phase:             ui.NewSignal(PhaseLoading),
		fatal:             ui.NewSignal(""),
		pinConfigured:     ui.NewSignal(false),
		version:           ui.NewSignal(""),
		settings:          ui.NewSignalFunc(config.DefaultSettings(), settingsEqual),
		metas:             ui.NewSignalFunc(provider.GetProviderMetas(), metasEqual),
		themeSetting:      ui.NewSignal(config.ThemeAuto),
		accounts:          ui.NewSignalFunc([]config.Account(nil), accountsEqual),
		allMode:           ui.NewSignal(true),
		selectedAccountID: ui.NewSignal(""),
		expandedAccountID: ui.NewSignal(""),
		accountSort:       ui.NewSignal("default"),
		zones:             ui.NewSignalFunc([]provider.Zone(nil), zonesEqual),
		selectedZoneKey:   ui.NewSignal(""),
		zoneFilter:        ui.NewSignal("all"),
		zoneSort:          ui.NewSignal("name-asc"),
		loadingZones:      ui.NewSignal(false),
		zonesError:        ui.NewSignal(""),
		nsCache:           ui.NewSignalFunc(map[string]dnsutil.NSCheckResult{}, nsCacheEqual),
		nsRunning:         ui.NewSignal(false),
		showMore:          ui.NewSet[string](),
		records:           ui.NewSignalFunc([]provider.Record(nil), recordsEqual),
		rows:              ui.NewSignalFunc([]*recordRow(nil), rowSliceEqual),
		lines:             ui.NewSignalFunc([]provider.LineInfo(nil), linesEqual),
		recordsLoading:    ui.NewSignal(false),
		recordsError:      ui.NewSignal(""),
		recordsTick:       ui.NewSignal(0),
		recordQuery:       ui.NewSignal(""),
		debouncedQuery:    ui.NewSignal(""),
		typeFilter:        ui.NewSignal(""),
		lineFilter:        ui.NewSignal(""),
		selectedKeys:      ui.NewSet[string](),
		testingAccounts:   ui.NewSet[string](),
		deletingAccounts:  ui.NewSet[string](),
		accountDialog:     ui.NewSignal[*accountDialogState](nil),
		recordDialog:      ui.NewSignal[*recordDialogState](nil),
		batchEditOpen:     ui.NewSignal(false),
		migrateOpen:       ui.NewSignal(false),
		settingsOpen:      ui.NewSignal(false),
		confirmState:      ui.NewSignal[*confirmState](nil),
	}
	return m
}

func (m *Model) SetWindow(win *mygo.Window) {
	m.window = win
}

func (m *Model) App() *service.App {
	return m.app
}

func (m *Model) now() time.Time {
	if m.ctx != nil {
		return m.ctx.Now()
	}
	return time.Now()
}

func (m *Model) touch() {
	m.lastActivity.Store(m.now().UnixNano())
}

func (m *Model) notify(title, kind, desc string) {
	if m.ctx == nil {
		return
	}
	timeout := 4 * time.Second
	if kind == "error" {
		timeout = 8 * time.Second
	}
	m.ctx.AddToast(ui.Toast{Title: title, Description: desc, Type: kind, Timeout: timeout})
}

func (m *Model) applyContextTheme(theme string) {
	switch theme {
	case config.ThemeLight, config.ThemeDark, config.ThemeAuto:
	default:
		theme = config.ThemeAuto
	}
	if m.ctx == nil {
		return
	}
	switch theme {
	case config.ThemeLight:
		m.ctx.SetTheme(lightTheme())
	case config.ThemeDark:
		m.ctx.SetTheme(darkTheme())
	default:
		m.ctx.SetThemes(lightTheme(), darkTheme())
	}
}

func (m *Model) applyTheme(theme string) {
	switch theme {
	case config.ThemeLight, config.ThemeDark, config.ThemeAuto:
	default:
		theme = config.ThemeAuto
	}
	m.themeSetting.Set(theme)
	m.applyContextTheme(theme)
}

// ApplyTheme 应用 auto/light/dark 主题；auto 跟随系统明暗变化。
func (m *Model) ApplyTheme(theme string) {
	m.applyTheme(theme)
}

func (m *Model) metaByKeyPeek() map[string]provider.ProviderMeta {
	return metaMap(m.metas.Peek())
}

func (m *Model) metaForPeek(providerKey string) (provider.ProviderMeta, bool) {
	for _, meta := range m.metas.Peek() {
		if meta.Key == providerKey {
			return meta, true
		}
	}
	return provider.ProviderMeta{}, false
}

// LoadInitial 读取设置、厂商元数据与 PIN 状态，进入初始化或解锁页。
func (m *Model) LoadInitial() {
	m.initialOnce.Do(func() {
		if m.ctx == nil {
			m.applyInitial(m.app.GetSettings(), m.app.GetProviderMetas(), m.app.IsPinConfigured(), m.app.GetAppVersion())
			return
		}
		ctx := m.ctx
		go func() {
			st := m.app.GetSettings()
			metas := m.app.GetProviderMetas()
			configured := m.app.IsPinConfigured()
			ver := m.app.GetAppVersion()
			ctx.Post(func() {
				m.applyInitial(st, metas, configured, ver)
			})
		}()
	})
}

func (m *Model) applyInitial(st config.Settings, metas []provider.ProviderMeta, configured bool, ver string) {
	m.settings.Set(st)
	m.metas.Set(metas)
	m.version.Set(ver)
	m.pinConfigured.Set(configured)
	m.applyTheme(st.Theme)
	if configured {
		m.phase.Set(PhaseUnlock)
	} else {
		m.phase.Set(PhaseSetup)
	}
	if m.ctx != nil {
		m.app.MarkUIReady()
	}
}

func (m *Model) enterApp() error {
	st := m.app.GetSettings()
	accs, err := m.app.ListAccounts()
	if err != nil {
		m.fatal.Set(err.Error())
		m.phase.Set(PhaseError)
		return err
	}
	m.settings.Set(st)
	m.accounts.Set(accs)
	m.applyTheme(st.Theme)
	m.allMode.Set(true)
	m.selectedAccountID.Set("")
	m.expandedAccountID.Set("")
	m.selectedZoneKey.Set("")
	m.zoneFilter.Set("all")
	m.recordQuery.Set("")
	m.debouncedQuery.Set("")
	m.typeFilter.Set("")
	m.lineFilter.Set("")
	m.selectedKeys.Clear()
	m.nsCache.Set(map[string]dnsutil.NSCheckResult{})
	m.showMore.Clear()
	m.zonesError.Set("")
	m.recordsError.Set("")
	m.touch()
	if len(accs) == 0 {
		m.zones.Set(nil)
		m.records.Set(nil)
		m.rows.Set(nil)
		m.lines.Set(nil)
		m.phase.Set(PhaseApp)
		m.startAutoLockTimer()
		return nil
	}
	if st.AggregateAllDefault {
		m.allMode.Set(true)
		m.selectedAccountID.Set("")
	} else {
		m.allMode.Set(false)
		m.selectedAccountID.Set(accs[0].ID)
		m.expandedAccountID.Set(accs[0].ID)
	}
	m.phase.Set(PhaseApp)
	m.startAutoLockTimer()
	m.loadZones()
	return nil
}

func (m *Model) selectedZonePeek() *provider.Zone {
	key := m.selectedZoneKey.Peek()
	if key == "" {
		return nil
	}
	for _, z := range m.zones.Peek() {
		if zoneKey(z) == key {
			zz := z
			return &zz
		}
	}
	return nil
}

func (m *Model) selectedZone() *provider.Zone {
	key := m.selectedZoneKey.Get()
	if key == "" {
		return nil
	}
	for _, z := range m.zones.Get() {
		if zoneKey(z) == key {
			zz := z
			return &zz
		}
	}
	return nil
}

func (m *Model) loadZones() {
	req := m.zonesReq.Add(1)
	m.loadingZones.Set(true)
	m.zonesError.Set("")
	if m.ctx == nil {
		zs, err := m.app.ListAllZones()
		m.finishZones(req, zs, err)
		return
	}
	ctx := m.ctx
	go func() {
		zs, err := m.app.ListAllZones()
		ctx.Post(func() {
			m.finishZones(req, zs, err)
		})
	}()
}

func (m *Model) finishZones(req uint64, zs []provider.Zone, err error) {
	if req != m.zonesReq.Load() {
		return
	}
	if err != nil {
		m.zones.Set(nil)
		m.zonesError.Set(err.Error())
		m.loadingZones.Set(false)
		m.notify("获取域名列表失败", "error", err.Error())
		return
	}
	if zs == nil {
		zs = []provider.Zone{}
	}
	m.zones.Set(zs)
	m.loadingZones.Set(false)
	if key := m.selectedZoneKey.Peek(); key != "" {
		found := false
		for _, z := range zs {
			if zoneKey(z) == key {
				found = true
				break
			}
		}
		if !found {
			m.selectedZoneKey.Set("")
			m.recordsReq.Add(1)
			m.records.Set(nil)
			m.rows.Set(nil)
			m.lines.Set(nil)
			m.selectedKeys.Clear()
		}
	}
	m.triggerBatchNSCheck(zs, req, false, nil)
}

// RefreshZones 重新拉取所有账号的域名列表。
func (m *Model) RefreshZones() {
	m.touch()
	m.loadZones()
}

func (m *Model) reloadAccounts() error {
	accs, err := m.app.ListAccounts()
	if err != nil {
		return err
	}
	m.accounts.Set(accs)
	if len(accs) == 0 {
		m.allMode.Set(true)
		m.selectedAccountID.Set("")
		m.expandedAccountID.Set("")
		m.selectedZoneKey.Set("")
		m.zones.Set(nil)
		m.records.Set(nil)
		m.rows.Set(nil)
		m.lines.Set(nil)
		m.selectedKeys.Clear()
		m.loadingZones.Set(false)
		m.zonesError.Set("")
		return nil
	}
	sel := m.selectedAccountID.Peek()
	if !m.allMode.Peek() && (sel == "" || !accountExists(accs, sel)) {
		m.allMode.Set(false)
		m.selectedAccountID.Set(accs[0].ID)
		m.expandedAccountID.Set(accs[0].ID)
	}
	m.loadZones()
	return nil
}

func accountExists(accounts []config.Account, id string) bool {
	for _, acc := range accounts {
		if acc.ID == id {
			return true
		}
	}
	return false
}

func (m *Model) triggerBatchNSCheck(zoneList []provider.Zone, reqID uint64, force bool, done func()) {
	cache := m.nsCache.Peek()
	items := make([]service.ZoneCheckReq, 0, len(zoneList))
	seen := make(map[string]bool, len(zoneList))
	for _, z := range zoneList {
		k := zoneKey(z)
		if seen[k] || (!force && cache[k].Status != "") {
			continue
		}
		seen[k] = true
		items = append(items, service.ZoneCheckReq{AccountID: z.AccountID, Domain: z.Name, Provider: z.Provider})
	}
	if len(items) == 0 {
		if done != nil {
			done()
		}
		return
	}
	nsReq := m.nsReq.Add(1)
	m.nsRunning.Set(true)
	if m.ctx == nil {
		results := m.app.CheckZonesNSBatch(items)
		m.finishNS(reqID, nsReq, results)
		if done != nil {
			done()
		}
		return
	}
	ctx := m.ctx
	go func() {
		results := m.app.CheckZonesNSBatch(items)
		ctx.Post(func() {
			m.finishNS(reqID, nsReq, results)
			if done != nil && nsReq == m.nsReq.Load() && reqID == m.zonesReq.Load() {
				done()
			}
		})
	}()
}

func (m *Model) finishNS(reqID, nsReq uint64, results []dnsutil.NSCheckResult) {
	if nsReq != m.nsReq.Load() {
		return
	}
	if reqID != m.zonesReq.Load() {
		m.nsRunning.Set(false)
		return
	}
	next := make(map[string]dnsutil.NSCheckResult, len(m.nsCache.Peek())+len(results))
	for k, v := range m.nsCache.Peek() {
		next[k] = v
	}
	for _, res := range results {
		if res.Domain == "" {
			continue
		}
		key := zoneKeyFor(res.AccountID, res.Domain)
		next[key] = res
	}
	m.nsCache.Set(next)
	m.nsRunning.Set(false)
}

// CheckNS 强制重新检测全部域名的权威 NS。
func (m *Model) CheckNS() {
	m.touch()
	zs := m.zones.Peek()
	if len(zs) == 0 {
		m.notify("暂无可检测的域名", "info", "")
		return
	}
	m.triggerBatchNSCheck(zs, m.zonesReq.Load(), true, func() {
		m.notify("权威 NS 检测完成", "success", "")
	})
}

func (m *Model) syncRows(recs []provider.Record) {
	rows := make([]*recordRow, len(recs))
	for i, r := range recs {
		rows[i] = &recordRow{SelectKey: recordKey(r), Record: r}
	}
	m.rows.Set(rows)
}

func (m *Model) loadRecordsForZone(zone provider.Zone) {
	req := m.recordsReq.Add(1)
	m.recordsLoading.Set(true)
	m.recordsError.Set("")
	if m.ctx == nil {
		recs, err := m.app.ListRecords(zone.AccountID, zone.ID, zone.Name)
		lns, _ := m.app.GetZoneLines(zone.AccountID, zone.ID, zone.Name)
		m.finishRecords(req, recs, lns, err)
		return
	}
	ctx := m.ctx
	go func() {
		var (
			recs []provider.Record
			lns  []provider.LineInfo
			err  error
			wg   sync.WaitGroup
		)
		wg.Add(2)
		go func() {
			defer wg.Done()
			recs, err = m.app.ListRecords(zone.AccountID, zone.ID, zone.Name)
		}()
		go func() {
			defer wg.Done()
			lns, _ = m.app.GetZoneLines(zone.AccountID, zone.ID, zone.Name)
		}()
		wg.Wait()
		ctx.Post(func() {
			m.finishRecords(req, recs, lns, err)
		})
	}()
}

func (m *Model) finishRecords(req uint64, recs []provider.Record, lns []provider.LineInfo, err error) {
	if req != m.recordsReq.Load() {
		return
	}
	m.recordsLoading.Set(false)
	if err != nil {
		m.records.Set(nil)
		m.rows.Set(nil)
		m.lines.Set(nil)
		m.recordsError.Set(err.Error())
		m.notify("获取解析记录失败", "error", err.Error())
		return
	}
	if recs == nil {
		recs = []provider.Record{}
	}
	if lns == nil {
		lns = []provider.LineInfo{}
	}
	m.recordsError.Set("")
	m.records.Set(recs)
	m.syncRows(recs)
	m.lines.Set(lns)
	m.typeFilter.Set("")
	m.lineFilter.Set("")
	m.selectedKeys.Clear()
	m.app.PerfMark("records_loaded")
}

// SwitchZone 选择域名并加载其解析记录与线路；过期响应按请求序号丢弃。
func (m *Model) SwitchZone(key string) {
	m.touch()
	m.selectedZoneKey.Set(key)
	if m.ctx != nil {
		m.app.PerfMark("domain_click")
	}
	if m.queryTimer != nil {
		m.queryTimer()
		m.queryTimer = nil
	}
	m.recordQuery.Set("")
	m.debouncedQuery.Set("")
	m.typeFilter.Set("")
	m.lineFilter.Set("")
	m.selectedKeys.Clear()
	if key == "" {
		m.recordsReq.Add(1)
		m.records.Set(nil)
		m.rows.Set(nil)
		m.lines.Set(nil)
		m.recordsError.Set("")
		m.recordsLoading.Set(false)
		return
	}
	zone := m.selectedZonePeek()
	if zone == nil {
		m.recordsReq.Add(1)
		m.records.Set(nil)
		m.rows.Set(nil)
		m.lines.Set(nil)
		m.recordsError.Set("")
		m.recordsLoading.Set(false)
		return
	}
	m.allMode.Set(false)
	m.selectedAccountID.Set(zone.AccountID)
	m.loadRecordsForZone(*zone)
}

// RefreshRecords 重新加载当前选中域名的解析记录。
func (m *Model) RefreshRecords() {
	m.touch()
	zone := m.selectedZonePeek()
	if zone == nil {
		return
	}
	m.recordsTick.Update(func(v int) int { return v + 1 })
	m.loadRecordsForZone(*zone)
}

func (m *Model) filteredRowsPeek() []*recordRow {
	rows := m.rows.Peek()
	q := strings.ToLower(strings.TrimSpace(m.debouncedQuery.Peek()))
	tf := m.typeFilter.Peek()
	lf := m.lineFilter.Peek()
	lines := m.lines.Peek()
	out := make([]*recordRow, 0, len(rows))
	for _, row := range rows {
		r := row.Record
		if tf != "" && strings.ToUpper(r.Type) != tf {
			continue
		}
		if !lineMatches(r, lf, lines) {
			continue
		}
		if q != "" && !recordMatchesQuery(r, q) {
			continue
		}
		out = append(out, row)
	}
	return out
}

func recordMatchesQuery(r provider.Record, q string) bool {
	fields := []string{r.Name, r.Content, r.Type, r.Line, r.LineName, r.Comment}
	for _, v := range fields {
		if v != "" && strings.Contains(strings.ToLower(v), q) {
			return true
		}
	}
	return false
}

func (m *Model) selectedRecordsPeek() []provider.Record {
	var out []provider.Record
	for _, row := range m.rows.Peek() {
		if m.selectedKeys.PeekHas(row.SelectKey) {
			out = append(out, row.Record)
		}
	}
	return out
}

func (m *Model) selectedRecordKeysPeek() []string {
	var out []string
	for _, row := range m.rows.Peek() {
		if m.selectedKeys.PeekHas(row.SelectKey) {
			out = append(out, row.SelectKey)
		}
	}
	return out
}

func (m *Model) recordByKeyPeek(key string) (provider.Record, bool) {
	for _, row := range m.rows.Peek() {
		if row.SelectKey == key {
			return row.Record, true
		}
	}
	return provider.Record{}, false
}

// SetRecordQuery 设置搜索关键字；非空输入由视图 Watch 走 120ms 防抖。
func (m *Model) SetRecordQuery(v string) {
	m.touch()
	m.recordQuery.Set(v)
	if m.ctx == nil {
		if m.debouncedQuery.Peek() != v {
			m.debouncedQuery.Set(v)
			m.app.PerfMark("filter_change")
		}
	}
}

func (m *Model) scheduleDebouncedQuery(v string) {
	if m.queryTimer != nil {
		m.queryTimer()
		m.queryTimer = nil
	}
	if v == "" {
		if m.debouncedQuery.Peek() != "" {
			m.debouncedQuery.Set("")
			m.app.PerfMark("filter_change")
		}
		return
	}
	if m.ctx == nil {
		if m.debouncedQuery.Peek() != v {
			m.debouncedQuery.Set(v)
			m.app.PerfMark("filter_change")
		}
		return
	}
	m.queryTimer = m.ctx.After(120*time.Millisecond, func() {
		m.queryTimer = nil
		if m.debouncedQuery.Peek() != v {
			m.debouncedQuery.Set(v)
			m.app.PerfMark("filter_change")
		}
	})
}

// SetTypeFilter 设置解析类型筛选；空字符串表示全部类型。
func (m *Model) SetTypeFilter(v string) {
	m.touch()
	v = strings.TrimSpace(v)
	if v == "__all__" {
		v = ""
	}
	v = strings.ToUpper(v)
	if m.typeFilter.Peek() != v {
		m.typeFilter.Set(v)
		m.app.PerfMark("filter_change")
	}
}

// SetLineFilter 设置解析线路筛选；空字符串表示全部线路。
func (m *Model) SetLineFilter(v string) {
	m.touch()
	if m.lineFilter.Peek() != v {
		m.lineFilter.Set(v)
		m.app.PerfMark("filter_change")
	}
}

// ToggleRecordSelect 设置单条记录选中状态。
func (m *Model) ToggleRecordSelect(key string, selected bool) {
	m.touch()
	m.selectedKeys.Set(key, selected)
}

// SelectAllFiltered 全选或取消全选当前筛选结果。
func (m *Model) SelectAllFiltered(selected bool) {
	m.touch()
	for _, row := range m.filteredRowsPeek() {
		m.selectedKeys.Set(row.SelectKey, selected)
	}
}

func (m *Model) batchUpdate(updates []provider.Record, done func(ok bool)) {
	zone := m.selectedZonePeek()
	if zone == nil || len(updates) == 0 {
		if done != nil {
			done(false)
		}
		return
	}
	m.touch()
	finish := func(errs []string, err error) {
		if err != nil {
			m.notify("批量修改失败", "error", err.Error())
			if done != nil {
				done(false)
			}
			return
		}
		failed := 0
		firstErr := ""
		for _, msg := range errs {
			if msg != "" {
				failed++
				if firstErr == "" {
					firstErr = msg
				}
			}
		}
		if failed == 0 {
			m.notify(fmt.Sprintf("已修改 %d 条解析记录", len(updates)), "success", "")
		} else {
			m.notify(fmt.Sprintf("已修改 %d 条，%d 条失败", len(updates)-failed, failed), "error", firstErr)
		}
		m.selectedKeys.Clear()
		m.RefreshRecords()
		if done != nil {
			done(failed == 0)
		}
	}
	if m.ctx == nil {
		errs, err := m.app.BatchUpdateRecords(zone.AccountID, zone.ID, zone.Name, updates)
		finish(errs, err)
		return
	}
	ctx := m.ctx
	go func() {
		errs, err := m.app.BatchUpdateRecords(zone.AccountID, zone.ID, zone.Name, updates)
		ctx.Post(func() { finish(errs, err) })
	}()
}

// BatchEdit 批量修改当前选中的解析记录。
func (m *Model) BatchEdit(updates ...provider.Record) {
	m.batchUpdate(updates, nil)
}

func (m *Model) batchDelete(done func(ok bool)) {
	zone := m.selectedZonePeek()
	recs := m.selectedRecordsPeek()
	if zone == nil || len(recs) == 0 {
		if done != nil {
			done(false)
		}
		return
	}
	ids := make([]string, 0, len(recs))
	for _, r := range recs {
		if r.ID != "" {
			ids = append(ids, r.ID)
		}
	}
	if len(ids) == 0 {
		if done != nil {
			done(false)
		}
		return
	}
	m.touch()
	finish := func(errs []string, err error) {
		if err != nil {
			m.notify("批量删除失败", "error", err.Error())
			if done != nil {
				done(false)
			}
			return
		}
		failed := 0
		firstErr := ""
		for _, msg := range errs {
			if msg != "" {
				failed++
				if firstErr == "" {
					firstErr = msg
				}
			}
		}
		if failed == 0 {
			m.notify(fmt.Sprintf("已删除 %d 条解析记录", len(ids)), "success", "")
		} else {
			m.notify(fmt.Sprintf("已删除 %d 条，%d 条失败", len(ids)-failed, failed), "error", firstErr)
		}
		m.selectedKeys.Clear()
		m.RefreshRecords()
		if done != nil {
			done(failed == 0)
		}
	}
	if m.ctx == nil {
		errs, err := m.app.BatchDeleteRecords(zone.AccountID, zone.ID, zone.Name, ids)
		finish(errs, err)
		return
	}
	ctx := m.ctx
	go func() {
		errs, err := m.app.BatchDeleteRecords(zone.AccountID, zone.ID, zone.Name, ids)
		ctx.Post(func() { finish(errs, err) })
	}()
}

// BatchDelete 批量删除当前选中的解析记录。
func (m *Model) BatchDelete() {
	m.batchDelete(nil)
}

func (m *Model) dispatch(fn func()) {
	if m.ctx != nil {
		m.ctx.Post(fn)
		return
	}
	fn()
}

var errNoSelection = errors.New("未选择域名")
