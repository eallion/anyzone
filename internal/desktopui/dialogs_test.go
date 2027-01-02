package desktopui

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"anyzone/internal/core/config"
	"anyzone/internal/provider"

	"github.com/egoist/mygo/ui"
)

func chooseSelect(t *testing.T, tt *ui.Tester, label, option string) {
	t.Helper()
	if err := tt.Click(label); err != nil {
		t.Fatalf("focus select %q: %v", label, err)
	}
	tt.Frame()
	tt.Key(0, ui.KeySpace)
	tt.Frame()
	if err := tt.Click(option); err != nil {
		t.Fatalf("choose option %q in %q: %v", option, label, err)
	}
	tt.Frame()
}

func chooseSelectEnd(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	if err := tt.Click(label); err != nil {
		t.Fatalf("focus select %q: %v", label, err)
	}
	tt.Frame()
	tt.Key(0, ui.KeySpace)
	tt.Frame()
	tt.Key(0, ui.KeyEnd)
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
}

func fillInput(t *testing.T, tt *ui.Tester, label, text string) {
	t.Helper()
	if err := tt.Click(label); err != nil {
		t.Fatalf("focus input %q: %v", label, err)
	}
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type(text)
	tt.Frame()
}

func openAddAccount(t *testing.T, model *Model, tt *ui.Tester) {
	t.Helper()
	if err := tt.Click("新增账号"); err != nil {
		t.Fatalf("open add account: %v", err)
	}
	tt.Frame()
	if model.accountDialog.Peek() == nil {
		t.Fatal("account dialog did not open")
	}
}

func TestDynamicCredentialForms(t *testing.T) {
	app, model, _ := testAppWithFixture(t)
	tt := ui.NewTester(model.View, 1200, 800)
	defer tt.Close()
	unlockFixtureModel(t, model, tt)

	type credCase struct {
		provider   string
		providerUI string
		fields     []string
		fill       func()
		check      func(creds config.Credentials)
	}
	cases := []credCase{
		{
			provider: config.ProviderCloudflare, providerUI: "Cloudflare",
			fields: []string{"API Token / Personal Access Token"},
			fill: func() {
				fillInput(t, tt, "API Token / Personal Access Token", "cf-secret-123456")
			},
			check: func(creds config.Credentials) {
				if creds.ApiToken != "cf-secret-123456" {
					t.Fatalf("cloudflare token = %q", creds.ApiToken)
				}
			},
		},
		{
			provider: config.ProviderHuawei, providerUI: "华为云 DNS",
			fields: []string{"Access Key ID", "Secret Access Key", "服务地域 Region（可选）"},
			fill: func() {
				fillInput(t, tt, "Access Key ID", "hw-ak-123456")
				fillInput(t, tt, "Secret Access Key", "hw-sk-123456")
				fillInput(t, tt, "服务地域 Region（可选）", "cn-south-1")
			},
			check: func(creds config.Credentials) {
				if creds.AccessKeyId != "hw-ak-123456" || creds.AccessKeySecret != "hw-sk-123456" || creds.Region != "cn-south-1" {
					t.Fatalf("huawei creds = %+v", creds)
				}
			},
		},
		{
			provider: config.ProviderDNSPod, providerUI: "DNSPod",
			fields: []string{"DNSPod Token ID", "DNSPod Token 密钥"},
			fill: func() {
				fillInput(t, tt, "DNSPod Token ID", "dp-id-123456")
				fillInput(t, tt, "DNSPod Token 密钥", "dp-token-123456")
			},
			check: func(creds config.Credentials) {
				if creds.TokenId != "dp-id-123456" || creds.Token != "dp-token-123456" {
					t.Fatalf("dnspod creds = %+v", creds)
				}
			},
		},
		{
			provider: config.ProviderPorkbun, providerUI: "Porkbun",
			fields: []string{"Porkbun API Key", "Porkbun Secret API Key"},
			fill: func() {
				fillInput(t, tt, "Porkbun API Key", "pk1_123456")
				fillInput(t, tt, "Porkbun Secret API Key", "sk1_123456")
			},
			check: func(creds config.Credentials) {
				if creds.ApiKey != "pk1_123456" || creds.SecretApiKey != "sk1_123456" {
					t.Fatalf("porkbun creds = %+v", creds)
				}
			},
		},
		{
			provider: config.ProviderBaota, providerUI: "宝塔 DNS",
			fields: []string{"Account ID", "Access Key", "Secret Key"},
			fill: func() {
				fillInput(t, tt, "Account ID", "acct_123456")
				fillInput(t, tt, "Access Key", "bt-ak-123456")
				fillInput(t, tt, "Secret Key", "bt-sk-123456")
			},
			check: func(creds config.Credentials) {
				if creds.AccountID != "acct_123456" || creds.AccessKeyId != "bt-ak-123456" || creds.AccessKeySecret != "bt-sk-123456" {
					t.Fatalf("baota creds = %+v", creds)
				}
			},
		},
		{
			provider: config.ProviderPowerDNS, providerUI: "PowerDNS",
			fields: []string{"服务器 API 地址", "X-API-Key"},
			fill: func() {
				fillInput(t, tt, "服务器 API 地址", "http://192.168.1.10:8081")
				fillInput(t, tt, "X-API-Key", "pdns-key-123456")
			},
			check: func(creds config.Credentials) {
				if creds.ServerUrl != "http://192.168.1.10:8081" || creds.ApiToken != "pdns-key-123456" {
					t.Fatalf("powerdns creds = %+v", creds)
				}
			},
		},
	}

	initialCount := len(model.accounts.Peek())
	for i, tc := range cases {
		openAddAccount(t, model, tt)
		if tc.provider == config.ProviderPowerDNS {
			chooseSelectEnd(t, tt, "DNS 云平台")
		} else if tc.provider != config.ProviderCloudflare {
			chooseSelect(t, tt, "DNS 云平台", tc.providerUI)
		}
		for _, field := range tc.fields {
			if _, ok := tt.Find(field); !ok {
				t.Fatalf("provider %s missing field %q: %v", tc.provider, field, tt.Texts())
			}
		}
		name := fmt.Sprintf("Account %d", i)
		fillInput(t, tt, "账号备注名称", name)
		tc.fill()
		if err := tt.Click("保存账号"); err != nil {
			t.Fatalf("save account %s: %v", tc.provider, err)
		}
		waitFor(t, tt, func() bool {
			return model.accountDialog.Peek() == nil && len(model.accounts.Peek()) == initialCount+i+1
		})
		accs := model.accounts.Peek()
		acc := accs[len(accs)-1]
		if acc.Provider != tc.provider {
			t.Fatalf("saved provider = %s, want %s", acc.Provider, tc.provider)
		}
		detail, err := app.GetAccountDetail(acc.ID)
		if err != nil {
			t.Fatalf("GetAccountDetail: %v", err)
		}
		creds, ok := detail["credentials"].(config.Credentials)
		if !ok {
			raw, _ := json.Marshal(detail["credentials"])
			_ = json.Unmarshal(raw, &creds)
		}
		tc.check(creds)
	}

	// DNSPod 切换认证方式为腾讯云 API 密钥
	openAddAccount(t, model, tt)
	chooseSelect(t, tt, "DNS 云平台", "DNSPod")
	if err := tt.Click("腾讯云 API 密钥"); err != nil {
		t.Fatalf("switch dnspod auth mode: %v", err)
	}
	tt.Frame()
	if _, ok := tt.Find("SecretId"); !ok {
		t.Fatalf("dnspod secret mode missing SecretId: %v", tt.Texts())
	}
	if _, ok := tt.Find("SecretKey"); !ok {
		t.Fatal("dnspod secret mode missing SecretKey")
	}
	// 敏感字段默认遮蔽，切换显示后可见
	fillInput(t, tt, "SecretId", "AKIDsecret123")
	fillInput(t, tt, "SecretKey", "SKsecret456")
	if tt.HasText("AKIDsecret123") {
		t.Fatal("sensitive input should be masked by default")
	}
	if err := tt.Click("显示SecretId"); err != nil {
		t.Fatalf("toggle secret visibility: %v", err)
	}
	tt.Frame()
	if !tt.HasText("AKIDsecret123") {
		t.Fatalf("secret not visible after toggle: %v", tt.Texts())
	}
	if err := tt.Click("取消"); err != nil {
		t.Fatalf("cancel account dialog: %v", err)
	}
	tt.Frame()

	// 编辑回显：名称与凭据加载
	var cf config.Account
	for _, acc := range model.accounts.Peek() {
		if acc.Provider == config.ProviderCloudflare {
			cf = acc
			break
		}
	}
	for _, acc := range model.accounts.Peek() {
		if acc.Name == "Account 0" {
			cf = acc
		}
	}
	model.OpenAccountDialog(cf.ID)
	tt.Frame()
	if !tt.HasText("修改账号配置 - " + cf.Name) {
		t.Fatalf("edit dialog title missing: %v", tt.Texts())
	}
	if err := tt.Click("显示API Token / Personal Access Token"); err != nil {
		t.Fatalf("show echoed token: %v", err)
	}
	tt.Frame()
	if !tt.HasText("cf-secret-123456") {
		t.Fatalf("edit echo missing credentials: %v", tt.Texts())
	}
	fillInput(t, tt, "账号备注名称", "Renamed Cloudflare")
	if err := tt.Click("保存修改"); err != nil {
		t.Fatalf("save edit: %v", err)
	}
	waitFor(t, tt, func() bool { return model.accountDialog.Peek() == nil })
	found := false
	for _, acc := range model.accounts.Peek() {
		if acc.ID == cf.ID && acc.Name == "Renamed Cloudflare" {
			found = true
		}
	}
	if !found {
		t.Fatal("account edit not reflected in account list")
	}
	_ = strings.TrimSpace
	if u := tt.Untracked(); len(u) > 0 {
		t.Fatalf("account dialog untracked reads: %v", u)
	}
	if w := tt.OwnedWrites(); len(w) > 0 {
		t.Fatalf("account dialog owned writes: %v", w)
	}
}

func TestRecordAndBatchDialogs(t *testing.T) {
	app, model, fp := testAppWithFixture(t)
	tt := ui.NewTester(model.View, 1200, 800)
	defer tt.Close()
	unlockFixtureModel(t, model, tt)
	loadAlphaRecords(t, model, tt)

	// 新增记录
	if err := tt.Click("新增记录"); err != nil {
		t.Fatalf("open add record: %v", err)
	}
	tt.Frame()
	if model.recordDialog.Peek() == nil {
		t.Fatal("record dialog did not open")
	}
	if _, ok := tt.Find("解析线路"); !ok {
		t.Fatalf("aliyun record dialog should show line field: %v", tt.Texts())
	}
	if _, ok := tt.Find("开启 Cloudflare 代理加速（CDN Proxy）"); ok {
		t.Fatal("aliyun record dialog must not show proxied checkbox")
	}
	fillInput(t, tt, "主机记录", "newhost")
	fillInput(t, tt, "记录值", "198.51.100.77")
	fillInput(t, tt, "备注说明", "created by test")
	// MX 才显示优先级
	chooseSelect(t, tt, "记录类型", "MX")
	if _, ok := tt.Find("优先级"); !ok {
		t.Fatalf("MX record should show priority field: %v", tt.Texts())
	}
	chooseSelect(t, tt, "记录类型", "A")
	if _, ok := tt.Find("优先级"); ok {
		t.Fatal("A record should hide priority field")
	}
	if err := tt.Click("保存记录"); err != nil {
		t.Fatalf("save record: %v", err)
	}
	waitFor(t, tt, func() bool {
		return model.recordDialog.Peek() == nil && !model.recordsLoading.Peek() && len(model.records.Peek()) == 5001
	})
	created := fp.createdRecords()
	if len(created) != 1 || created[0].Name != "newhost" || created[0].Content != "198.51.100.77" || created[0].Comment != "created by test" {
		t.Fatalf("created record mismatch: %+v", created)
	}

	// 编辑记录
	var target provider.Record
	for _, r := range model.records.Peek() {
		if r.ID == "rec-00002" {
			target = r
		}
	}
	model.OpenRecordDialog(target.ID)
	tt.Frame()
	if !tt.HasText("编辑解析记录") {
		t.Fatalf("edit record dialog not shown: %v", tt.Texts())
	}
	fillInput(t, tt, "记录值", "2001:db8::2edited")
	if err := tt.Click("保存修改"); err != nil {
		t.Fatalf("save edit record: %v", err)
	}
	waitFor(t, tt, func() bool { return model.recordDialog.Peek() == nil && !model.recordsLoading.Peek() })
	updated := fp.updatedRecords()
	if len(updated) == 0 || updated[len(updated)-1].ID != target.ID || !strings.Contains(updated[len(updated)-1].Content, "edited") {
		t.Fatalf("updated record mismatch: %+v", updated)
	}

	// 删除记录
	if err := tt.Click("删除 host1"); err != nil {
		t.Fatalf("click delete record: %v", err)
	}
	tt.Frame()
	if !tt.HasText("删除解析记录") {
		t.Fatalf("delete confirm missing: %v", tt.Texts())
	}
	if err := tt.Click("删除"); err != nil {
		t.Fatalf("confirm delete record: %v", err)
	}
	waitFor(t, tt, func() bool { return len(fp.deletedIDs()) == 1 && !model.recordsLoading.Peek() })
	deleted := fp.deletedIDs()
	if deleted[0] != "rec-00002" {
		t.Fatalf("deleted id = %q", deleted[0])
	}

	// 批量修改：留空保持不变，优先级仅作用于 MX/SRV
	var recA, recMX provider.Record
	for _, r := range model.records.Peek() {
		if recA.ID == "" && r.Type == "A" && r.Name != "@" {
			recA = r
		}
		if recMX.ID == "" && r.Type == "MX" {
			recMX = r
		}
	}
	model.ToggleRecordSelect(recordKey(recA), true)
	model.ToggleRecordSelect(recordKey(recMX), true)
	tt.Frame()
	if err := tt.Click("批量修改"); err != nil {
		t.Fatalf("open batch edit: %v", err)
	}
	tt.Frame()
	if !model.batchEditOpen.Peek() {
		t.Fatal("batch edit dialog did not open")
	}
	fillInput(t, tt, "TTL（秒，1 表示自动）", "300")
	fillInput(t, tt, "优先级（MX / SRV）", "20")
	fillInput(t, tt, "备注说明", "batch note")
	if err := tt.Click("批量修改"); err != nil {
		t.Fatalf("submit batch edit: %v", err)
	}
	waitFor(t, tt, func() bool { return !model.batchEditOpen.Peek() && !model.recordsLoading.Peek() })
	updated = fp.updatedRecords()
	var updatedA, updatedMX *provider.Record
	for i := range updated {
		if updated[i].ID == recA.ID {
			updatedA = &updated[i]
		}
		if updated[i].ID == recMX.ID {
			updatedMX = &updated[i]
		}
	}
	if updatedA == nil || updatedMX == nil {
		t.Fatalf("batch updates missing: %+v", updated)
	}
	if updatedA.Content != recA.Content || updatedA.TTL != 300 || updatedA.Comment != "batch note" || updatedA.Priority != recA.Priority {
		t.Fatalf("A batch update mismatch: %+v", *updatedA)
	}
	if updatedMX.Content != recMX.Content || updatedMX.TTL != 300 || updatedMX.Comment != "batch note" || updatedMX.Priority != 20 {
		t.Fatalf("MX batch update mismatch: %+v", *updatedMX)
	}

	// Cloudflare 批量代理仅作用于 A/AAAA/CNAME
	beta := zoneByID(t, model, "zone-beta")
	model.SwitchZone(zoneKey(beta))
	waitFor(t, tt, func() bool {
		return model.selectedZoneKey.Peek() == zoneKey(beta) && len(model.rows.Peek()) == 2 && !model.recordsLoading.Peek()
	})
	model.SelectAllFiltered(true)
	tt.Frame()
	if err := tt.Click("批量修改"); err != nil {
		t.Fatalf("open cf batch edit: %v", err)
	}
	tt.Frame()
	chooseSelect(t, tt, "代理状态", "开启代理")
	if err := tt.Click("批量修改"); err != nil {
		t.Fatalf("submit cf batch edit: %v", err)
	}
	waitFor(t, tt, func() bool { return !model.batchEditOpen.Peek() && !model.recordsLoading.Peek() })
	proxiedCount := 0
	updated = fp.updatedRecords()
	for _, r := range updated {
		if (r.ID == "beta-1" || r.ID == "beta-2") && r.Proxied != nil && *r.Proxied {
			proxiedCount++
		}
	}
	if proxiedCount != 2 {
		t.Fatalf("cf batch proxied count = %d, updated=%+v", proxiedCount, updated)
	}
	_ = app
	if u := tt.Untracked(); len(u) > 0 {
		t.Fatalf("record dialogs untracked reads: %v", u)
	}
	if w := tt.OwnedWrites(); len(w) > 0 {
		t.Fatalf("record dialogs owned writes: %v", w)
	}
}

func TestSettingsAndMigrationDialogs(t *testing.T) {
	app, model, fp := testAppWithFixture(t)
	// 为 beta.test 增加一个同域名的阿里云目标账号域名
	accounts, err := app.ListAccounts()
	if err != nil {
		t.Fatalf("ListAccounts failed: %v", err)
	}
	var aliyun config.Account
	for _, acc := range accounts {
		if acc.Provider == config.ProviderAliyun {
			aliyun = acc
		}
	}
	fp.zones = append(fp.zones, provider.Zone{
		ID: "zone-beta-target", Name: "beta.test", Status: "active",
		Provider: config.ProviderAliyun, AccountID: aliyun.ID, AccountName: aliyun.Name,
	})
	fp.records["zone-beta"] = []provider.Record{
		{ID: "src-a-root", ZoneID: "zone-beta", ZoneName: "beta.test", Type: "A", Name: "@", Content: "198.51.100.10", TTL: 600},
		{ID: "src-cname", ZoneID: "zone-beta", ZoneName: "beta.test", Type: "CNAME", Name: "www", Content: "alpha.test", TTL: 600},
		{ID: "src-txt", ZoneID: "zone-beta", ZoneName: "beta.test", Type: "TXT", Name: "@", Content: "v=spf1 -all", TTL: 600},
		{ID: "src-api", ZoneID: "zone-beta", ZoneName: "beta.test", Type: "A", Name: "api", Content: "198.51.100.20", TTL: 600},
	}
	fp.records["zone-beta-target"] = []provider.Record{
		{ID: "target-existing", ZoneID: "zone-beta-target", ZoneName: "beta.test", Type: "A", Name: "@", Content: "198.51.100.99", TTL: 600},
	}

	tt := ui.NewTester(model.View, 1200, 800)
	defer tt.Close()
	unlockFixtureModel(t, model, tt)

	// 设置对话框：单列分组，保存后主题/分页/代理生效
	if err := tt.Click("设置"); err != nil {
		t.Fatalf("open settings: %v", err)
	}
	tt.Frame()
	for _, section := range []string{"外观", "安全与锁定", "域名展示", "配置备份", "网络代理"} {
		if !tt.HasText(section) {
			t.Fatalf("settings section %q missing: %v", section, tt.Texts())
		}
	}
	chooseSelect(t, tt, "界面主题", "暗黑模式")
	chooseSelect(t, tt, "域名列表每页数量", "20 个")
	tt.Scroll(ui.Point{X: 600, Y: 420}, 0, 600)
	tt.Frame()
	if err := tt.Click("启用 API 代理加速"); err != nil {
		t.Fatalf("toggle proxy: %v", err)
	}
	fillInput(t, tt, "代理地址", "http://127.0.0.1:7890")
	chooseSelect(t, tt, "代理路由", "全局代理")
	if err := tt.Click("保存设置"); err != nil {
		t.Fatalf("save settings: %v", err)
	}
	waitFor(t, tt, func() bool { return !model.settingsOpen.Peek() })
	saved := app.GetSettings()
	if saved.Theme != config.ThemeDark || saved.ZonePageSize != 20 || !saved.ProxyEnabled || saved.ProxyURL != "http://127.0.0.1:7890" || saved.ProxyRouting != "all" {
		t.Fatalf("saved settings mismatch: %+v", saved)
	}
	if model.themeSetting.Peek() != config.ThemeDark {
		t.Fatalf("theme not applied: %q", model.themeSetting.Peek())
	}

	// 迁移：只列同域名目标，预览、勾选/全选、两种冲突策略、逐条结果
	beta := zoneByID(t, model, "zone-beta")
	model.SwitchZone(zoneKey(beta))
	waitFor(t, tt, func() bool {
		return model.selectedZoneKey.Peek() == zoneKey(beta) && len(model.rows.Peek()) == 4 && !model.recordsLoading.Peek()
	})
	// 预选一条记录，验证 initialRecordIDs 预置选择
	var cnameRec provider.Record
	for _, r := range model.records.Peek() {
		if r.ID == "src-cname" {
			cnameRec = r
		}
	}
	model.ToggleRecordSelect(recordKey(cnameRec), true)
	tt.Frame()
	if err := tt.Click("迁移"); err != nil {
		t.Fatalf("open migration: %v", err)
	}
	tt.Frame()
	waitFor(t, tt, func() bool {
		return model.migrateOpen.Peek() && !strings.Contains(strings.Join(tt.Texts(), " "), "正在生成迁移预览")
	})
	if !tt.HasText("已选 1 / 可迁移 4 条（共 4 条）") {
		t.Fatalf("preset migration selection wrong: %v", tt.Texts())
	}
	// 全选可迁移记录
	if err := tt.Click("全选可迁移记录"); err != nil {
		t.Fatalf("select all migration rows: %v", err)
	}
	tt.Frame()
	if !tt.HasText("已选 4 / 可迁移 4 条（共 4 条）") {
		t.Fatalf("migration select all failed: %v", tt.Texts())
	}
	// 切换冲突策略，重新预览后仅预选 src-cname，再次全选
	chooseSelect(t, tt, "目标已有同名同类型记录时", "跳过目标已有同名同类型记录")
	waitFor(t, tt, func() bool {
		return strings.Contains(strings.Join(tt.Texts(), " "), "已选 1 / 可迁移 3 条（共 4 条）")
	})
	if !tt.HasText("跳过") {
		t.Fatalf("skip_existing preview should show skipped row: %v", tt.Texts())
	}
	if err := tt.Click("全选可迁移记录"); err != nil {
		t.Fatalf("select all after strategy change: %v", err)
	}
	tt.Frame()
	if !tt.HasText("已选 3 / 可迁移 3 条（共 4 条）") {
		t.Fatalf("migration select all after strategy change failed: %v", tt.Texts())
	}
	if err := tt.Click("开始迁移"); err != nil {
		t.Fatalf("execute migration: %v", err)
	}
	waitFor(t, tt, func() bool {
		return strings.Contains(strings.Join(tt.Texts(), " "), "已创建 3")
	})
	if !tt.HasText("已创建 3") {
		t.Fatalf("migration result missing: %v", tt.Texts())
	}
	// 只写入目标记录，源记录不删除、NS 不修改
	targetRecs := fp.recordsFor("zone-beta-target")
	if len(targetRecs) != 4 {
		t.Fatalf("target records = %d, want 4: %+v", len(targetRecs), targetRecs)
	}
	if sourceRecs := fp.recordsFor("zone-beta"); len(sourceRecs) != 4 {
		t.Fatalf("source records changed: %d", len(sourceRecs))
	}
	if deleted := fp.deletedIDs(); len(deleted) != 0 {
		t.Fatalf("migration must not delete source records: %v", deleted)
	}
	createdNames := map[string]bool{}
	for _, r := range targetRecs {
		createdNames[r.Type+":"+r.Name] = true
	}
	for _, want := range []string{"CNAME:www", "TXT:@", "A:api"} {
		if !createdNames[want] {
			t.Fatalf("target missing migrated record %s: %+v", want, targetRecs)
		}
	}
	if err := tt.Click("完成"); err != nil {
		t.Fatalf("close migration result: %v", err)
	}
	waitFor(t, tt, func() bool { return !model.migrateOpen.Peek() })
	_ = time.Second
	if u := tt.Untracked(); len(u) > 0 {
		t.Fatalf("settings/migration untracked reads: %v", u)
	}
	if w := tt.OwnedWrites(); len(w) > 0 {
		t.Fatalf("settings/migration owned writes: %v", w)
	}
}
