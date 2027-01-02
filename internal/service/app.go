package service

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"anyzone/internal/core/config"
	"anyzone/internal/core/dnsutil"
	"anyzone/internal/core/security"
	"anyzone/internal/core/store"
	"anyzone/internal/provider"
)

// ZoneCheckReq 域名 NS 批量检测请求项
type ZoneCheckReq struct {
	AccountID string `json:"account_id,omitempty"`
	Domain    string `json:"domain"`
	Provider  string `json:"provider"`
}

// ProviderFactoryFunc 构造厂商适配器；测试可注入带延迟或隔离网络的实现。
type ProviderFactoryFunc func(account config.Account, creds config.Credentials, settings config.Settings) (provider.DNSProvider, error)

type App struct {
	Store      *store.Store
	Sec        *security.SecurityManager
	Mu         sync.RWMutex
	SessionKey []byte
	LastActive time.Time

	createProvider ProviderFactoryFunc
	nsCheck        func(context.Context, string, string) dnsutil.NSCheckResult
}

// NewAppWithStore 使用已有 Store 构造服务层，供桌面原生 UI、Web 服务与测试共用。
func NewAppWithStore(st *store.Store) *App {
	return &App{
		Store:          st,
		Sec:            security.NewSecurityManager(),
		createProvider: provider.CreateProvider,
	}
}

// SetProviderFactory 注入自定义厂商适配器工厂。
func (a *App) SetProviderFactory(fn ProviderFactoryFunc) {
	a.Mu.Lock()
	defer a.Mu.Unlock()
	a.createProvider = fn
}

// HasProviderFactory 报告构造时是否已初始化厂商适配器工厂。
func (a *App) HasProviderFactory() bool {
	a.Mu.RLock()
	defer a.Mu.RUnlock()
	return a.createProvider != nil
}

// SetNSCheckFunc 注入自定义权威 NS 检测函数，供测试隔离真实 DNS 查询。
func (a *App) SetNSCheckFunc(fn func(context.Context, string, string) dnsutil.NSCheckResult) {
	a.Mu.Lock()
	defer a.Mu.Unlock()
	a.nsCheck = fn
}

func (a *App) checkDomainNS(ctx context.Context, domain, expectedProvider string) dnsutil.NSCheckResult {
	a.Mu.RLock()
	fn := a.nsCheck
	a.Mu.RUnlock()
	if fn != nil {
		return fn(ctx, domain, expectedProvider)
	}
	return dnsutil.CheckDomainNS(ctx, domain, expectedProvider)
}

func (a *App) newProvider(account config.Account, creds config.Credentials, settings config.Settings) (provider.DNSProvider, error) {
	a.Mu.RLock()
	fn := a.createProvider
	a.Mu.RUnlock()
	if fn == nil {
		fn = provider.CreateProvider
	}
	return fn(account, creds, settings)
}

func (a *App) touchActivity() {
	minutes := a.Store.GetSettings().AutoLockMinutes
	a.Mu.Lock()
	defer a.Mu.Unlock()
	if len(a.SessionKey) == 0 {
		return
	}
	if minutes > 0 && !a.LastActive.IsZero() && time.Since(a.LastActive) > time.Duration(minutes)*time.Minute {
		for i := range a.SessionKey {
			a.SessionKey[i] = 0
		}
		a.SessionKey = nil
		a.LastActive = time.Time{}
		return
	}
	a.LastActive = time.Now()
}

// IsUnlocked 检查当前是否已解锁
func (a *App) IsUnlocked() bool {
	a.Mu.RLock()
	defer a.Mu.RUnlock()
	return len(a.SessionKey) > 0
}

// Lock 锁定应用，清空内存密钥
func (a *App) Lock() {
	a.Mu.Lock()
	defer a.Mu.Unlock()
	for i := range a.SessionKey {
		a.SessionKey[i] = 0
	}
	a.SessionKey = nil
	a.LastActive = time.Time{}
}

// IsPinConfigured 检查是否已经设置过 PIN
func (a *App) IsPinConfigured() bool {
	return a.Store.GetSettings().IsPinConfigured
}

// SetupPin 初次设置 PIN 码
func (a *App) SetupPin(pin string) error {
	if len(pin) < 4 {
		return errors.New("PIN 码长度至少为 4 位")
	}

	settings := a.Store.GetSettings()
	if settings.IsPinConfigured {
		return errors.New("PIN 码已配置，如需修改请使用修改 PIN 功能")
	}

	salt, err := security.GenerateSalt()
	if err != nil {
		return err
	}

	key := security.DeriveKey(pin, salt)
	verifier, err := security.GenerateVerifier(key)
	if err != nil {
		return err
	}

	settings.IsPinConfigured = true
	settings.PinLength = len(pin)
	settings.PinSalt = base64.StdEncoding.EncodeToString(salt)
	settings.PinVerifier = verifier

	if err := a.Store.SaveSettings(settings); err != nil {
		return err
	}

	a.Mu.Lock()
	a.SessionKey = key
	a.LastActive = time.Now()
	a.Mu.Unlock()

	return nil
}

// VerifyPin 使用 PIN 码解锁
func (a *App) VerifyPin(pin string) error {
	settings := a.Store.GetSettings()
	if !settings.IsPinConfigured {
		return security.ErrPINNotConfigured
	}

	salt, err := base64.StdEncoding.DecodeString(settings.PinSalt)
	if err != nil {
		return errors.New("解析安全凭证失败")
	}

	key, err := a.Sec.VerifyPIN(pin, salt, settings.PinVerifier)
	if err != nil {
		return err
	}

	a.Mu.Lock()
	a.SessionKey = key
	a.LastActive = time.Now()
	a.Mu.Unlock()

	return nil
}

// ChangePin 修改 PIN 码，同时使用新密钥重新加密所有已保存的账号凭据
func (a *App) ChangePin(oldPin, newPin string) error {
	if len(newPin) < 4 {
		return errors.New("新 PIN 码长度至少为 4 位")
	}

	settings := a.Store.GetSettings()
	if !settings.IsPinConfigured {
		return security.ErrPINNotConfigured
	}

	oldSalt, err := base64.StdEncoding.DecodeString(settings.PinSalt)
	if err != nil {
		return errors.New("解析安全凭证失败")
	}

	oldKey, err := a.Sec.VerifyPIN(oldPin, oldSalt, settings.PinVerifier)
	if err != nil {
		return fmt.Errorf("原 %w", err)
	}

	newSalt, err := security.GenerateSalt()
	if err != nil {
		return err
	}

	newKey := security.DeriveKey(newPin, newSalt)
	newVerifier, err := security.GenerateVerifier(newKey)
	if err != nil {
		return err
	}

	accounts := a.Store.ListAccounts()
	reEncryptedAccounts := make([]config.Account, len(accounts))
	for i, acc := range accounts {
		reEncryptedAccounts[i] = acc
		if acc.EncryptedCredentials == "" {
			continue
		}
		plain, err := security.Decrypt(oldKey, acc.EncryptedCredentials)
		if err != nil {
			return fmt.Errorf("重加密账号 %q 凭据失败: %w", acc.Name, err)
		}
		encrypted, err := security.Encrypt(newKey, plain)
		if err != nil {
			return fmt.Errorf("重加密账号 %q 凭据失败: %w", acc.Name, err)
		}
		reEncryptedAccounts[i].EncryptedCredentials = encrypted
	}

	settings.IsPinConfigured = true
	settings.PinLength = len(newPin)
	settings.PinSalt = base64.StdEncoding.EncodeToString(newSalt)
	settings.PinVerifier = newVerifier

	if err := a.Store.SaveAll(settings, reEncryptedAccounts); err != nil {
		return err
	}

	a.Mu.Lock()
	a.SessionKey = newKey
	a.LastActive = time.Now()
	a.Mu.Unlock()

	return nil
}

func (a *App) checkUnlockedKey() ([]byte, error) {
	minutes := a.Store.GetSettings().AutoLockMinutes
	a.Mu.Lock()
	defer a.Mu.Unlock()
	if len(a.SessionKey) == 0 {
		return nil, errors.New("软件已锁定，请先输入 PIN 码解锁")
	}
	if minutes > 0 && !a.LastActive.IsZero() && time.Since(a.LastActive) > time.Duration(minutes)*time.Minute {
		for i := range a.SessionKey {
			a.SessionKey[i] = 0
		}
		a.SessionKey = nil
		a.LastActive = time.Time{}
		return nil, errors.New("长时间无操作，软件已自动锁定，请重新输入 PIN 码解锁")
	}
	a.LastActive = time.Now()
	return a.SessionKey, nil
}

// GetSettings 读取配置
func (a *App) GetSettings() config.Settings {
	s := a.Store.GetSettings()
	s.PinSalt = ""     // 脱敏
	s.PinVerifier = "" // 脱敏
	return s
}

// SaveSettings 更新配置（隐藏域名仅通过 ToggleHideZone / RestoreAllHiddenZones 修改，避免被设置保存覆盖）
func (a *App) SaveSettings(newSettings config.Settings) error {
	if _, err := a.checkUnlockedKey(); err != nil {
		return err
	}
	oldSettings := a.Store.GetSettings()
	if newSettings.AutoLockMinutes < 0 {
		return errors.New("自动锁定时间不能为负数")
	}
	if newSettings.ZonePageSize < 0 {
		return errors.New("分页数量不能为负数")
	}
	switch newSettings.Theme {
	case config.ThemeAuto, config.ThemeLight, config.ThemeDark:
		oldSettings.Theme = newSettings.Theme
	}
	switch newSettings.ProxyRouting {
	case config.ProxyRoutingSmart, config.ProxyRoutingAll:
		oldSettings.ProxyRouting = newSettings.ProxyRouting
	}
	oldSettings.AutoLockMinutes = newSettings.AutoLockMinutes
	oldSettings.ProxyEnabled = newSettings.ProxyEnabled
	oldSettings.ProxyURL = newSettings.ProxyURL
	oldSettings.AggregateAllDefault = newSettings.AggregateAllDefault
	oldSettings.ZonePageSize = newSettings.ZonePageSize
	return a.Store.SaveSettings(oldSettings)
}

// RestoreAllHiddenZones 恢复全部手动隐藏的域名
func (a *App) RestoreAllHiddenZones() error {
	if _, err := a.checkUnlockedKey(); err != nil {
		return err
	}
	settings := a.Store.GetSettings()
	settings.HiddenZones = []string{}
	return a.Store.SaveSettings(settings)
}

func maskCredentialValue(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	r := []rune(value)
	if len(r) <= 4 {
		return "****"
	}
	if len(r) <= 8 {
		return string(r[:2]) + "..." + string(r[len(r)-2:])
	}
	return string(r[:4]) + "..." + string(r[len(r)-4:])
}

func CredentialHint(providerKey string, creds config.Credentials) string {
	candidates := []string{}
	if providerKey == config.ProviderBaota {
		candidates = append(candidates, creds.AccountID)
	}
	candidates = append(candidates, creds.AccessKeyId, creds.TokenId, creds.ApiKey, creds.ApiToken)
	if providerKey == config.ProviderDNSPod {
		candidates = append(candidates, creds.TokenId, creds.AccessKeyId)
	}
	for _, c := range candidates {
		if masked := maskCredentialValue(c); masked != "" {
			return masked
		}
	}
	return ""
}

// ListAccounts 获取已保存的账号列表（密文不向前端透出明文凭据）
func (a *App) ListAccounts() ([]config.Account, error) {
	key, err := a.checkUnlockedKey()
	if err != nil {
		return nil, err
	}
	a.touchActivity()

	accounts := a.Store.ListAccounts()
	for i := range accounts {
		if accounts[i].EncryptedCredentials != "" {
			if plain, decErr := security.Decrypt(key, accounts[i].EncryptedCredentials); decErr == nil {
				var creds config.Credentials
				if json.Unmarshal(plain, &creds) == nil {
					accounts[i].CredentialHint = CredentialHint(accounts[i].Provider, creds)
				}
			}
		}
		accounts[i].EncryptedCredentials = "" // 脱敏
	}
	return accounts, nil
}

// AddAccount 添加新厂商账号
func (a *App) AddAccount(name, providerType, credsJSON, customProxy string) (*config.Account, error) {
	key, err := a.checkUnlockedKey()
	if err != nil {
		return nil, err
	}
	a.touchActivity()

	if v, ok := provider.GetProviderMeta(providerType); !ok || v.Key == "" {
		return nil, errors.New("暂不支持该 DNS 厂商")
	}
	if name == "" {
		return nil, errors.New("账号名称不能为空")
	}
	var creds config.Credentials
	if err := json.Unmarshal([]byte(credsJSON), &creds); err != nil {
		return nil, fmt.Errorf("凭据参数格式错误: %w", err)
	}
	encrypted, err := security.Encrypt(key, []byte(credsJSON))
	if err != nil {
		return nil, fmt.Errorf("凭据加密失败: %w", err)
	}

	idBytes := make([]byte, 8)
	if _, err := rand.Read(idBytes); err != nil {
		return nil, err
	}
	acc := config.Account{
		ID:                   "acc_" + hex.EncodeToString(idBytes),
		Name:                 name,
		Provider:             providerType,
		EncryptedCredentials: encrypted,
		CustomProxy:          customProxy,
		CreatedAt:            time.Now(),
	}

	if err := a.Store.AddAccount(acc); err != nil {
		return nil, err
	}

	acc.EncryptedCredentials = ""
	return &acc, nil
}

// DeleteAccount 删除账号
func (a *App) DeleteAccount(id string) error {
	if _, err := a.checkUnlockedKey(); err != nil {
		return err
	}
	a.touchActivity()
	return a.Store.DeleteAccount(id)
}

// GetAccountDetail 获取指定账号的解密详细配置供修改与回显
func (a *App) GetAccountDetail(accountID string) (map[string]interface{}, error) {
	key, err := a.checkUnlockedKey()
	if err != nil {
		return nil, err
	}
	a.touchActivity()

	accounts := a.Store.ListAccounts()
	var target *config.Account
	for _, acc := range accounts {
		if acc.ID == accountID {
			target = &acc
			break
		}
	}
	if target == nil {
		return nil, errors.New("账号不存在")
	}

	credsData, err := security.Decrypt(key, target.EncryptedCredentials)
	if err != nil {
		return nil, fmt.Errorf("凭据解密失败: %w", err)
	}

	var creds config.Credentials
	if err := json.Unmarshal(credsData, &creds); err != nil {
		return nil, fmt.Errorf("解析解密凭据失败: %w", err)
	}

	return map[string]interface{}{
		"id":           target.ID,
		"name":         target.Name,
		"provider":     target.Provider,
		"credentials":  creds,
		"custom_proxy": target.CustomProxy,
	}, nil
}

// UpdateAccount 修改现有云厂商账号配置
func (a *App) UpdateAccount(id, name, providerType, credsJSON, customProxy string) error {
	key, err := a.checkUnlockedKey()
	if err != nil {
		return err
	}
	a.touchActivity()

	accounts := a.Store.ListAccounts()
	var target *config.Account
	for _, acc := range accounts {
		if acc.ID == id {
			target = &acc
			break
		}
	}
	if target == nil {
		return errors.New("账号不存在")
	}

	encrypted, err := security.Encrypt(key, []byte(credsJSON))
	if err != nil {
		return fmt.Errorf("凭据加密失败: %w", err)
	}

	updated := *target
	updated.Name = name
	updated.Provider = providerType
	updated.EncryptedCredentials = encrypted
	updated.CustomProxy = customProxy

	return a.Store.UpdateAccount(updated)
}

// TestAccountConnection 测试尚未保存的凭据可用性
func (a *App) TestAccountConnection(providerType, credsJSON string) error {
	if _, err := a.checkUnlockedKey(); err != nil {
		return err
	}

	var creds config.Credentials
	if err := json.Unmarshal([]byte(credsJSON), &creds); err != nil {
		return fmt.Errorf("解析凭据参数格式失败: %w", err)
	}

	acc := config.Account{
		Provider: providerType,
	}

	settings := a.Store.GetSettings()
	p, err := a.newProvider(acc, creds, settings)
	if err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()

	return p.TestConnection(ctx)
}

func (a *App) getProviderForAccount(accountID string) (provider.DNSProvider, error) {
	key, err := a.checkUnlockedKey()
	if err != nil {
		return nil, err
	}

	accounts := a.Store.ListAccounts()
	var target *config.Account
	for _, acc := range accounts {
		if acc.ID == accountID {
			target = &acc
			break
		}
	}
	if target == nil {
		return nil, errors.New("账号不存在")
	}

	credsData, err := security.Decrypt(key, target.EncryptedCredentials)
	if err != nil {
		return nil, fmt.Errorf("凭据解密失败: %w", err)
	}

	var creds config.Credentials
	if err := json.Unmarshal(credsData, &creds); err != nil {
		return nil, fmt.Errorf("解析解密凭据失败: %w", err)
	}

	settings := a.Store.GetSettings()
	return a.newProvider(*target, creds, settings)
}

func isZoneHidden(accountID, zoneName string, hiddenList []string) bool {
	targetKey := fmt.Sprintf("%s:%s", accountID, zoneName)
	for _, h := range hiddenList {
		// 必须严格匹配具体账号ID与域名，避免跨厂商误伤
		if h == targetKey {
			return true
		}
	}
	return false
}

// ListZones 获取指定账号下的全部域名
func (a *App) ListZones(accountID string) ([]provider.Zone, error) {
	a.touchActivity()
	p, err := a.getProviderForAccount(accountID)
	if err != nil {
		return nil, err
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	zones, err := p.ListZones(ctx)
	if err != nil {
		return nil, err
	}
	if zones == nil {
		zones = make([]provider.Zone, 0)
	}

	settings := a.Store.GetSettings()
	var accName string
	var accProvider string
	for _, acc := range a.Store.ListAccounts() {
		if acc.ID == accountID {
			accName = acc.Name
			accProvider = acc.Provider
			break
		}
	}

	for i := range zones {
		zones[i].AccountID = accountID
		zones[i].AccountName = accName
		if zones[i].Provider == "" {
			zones[i].Provider = accProvider
		}
		zones[i].IsHidden = isZoneHidden(accountID, zones[i].Name, settings.HiddenZones)
	}

	return zones, nil
}

// ListAllZones 全选模式：聚合拉取所有云厂商账号下的域名
func (a *App) ListAllZones() ([]provider.Zone, error) {
	if _, err := a.checkUnlockedKey(); err != nil {
		return nil, err
	}
	a.touchActivity()

	accounts := a.Store.ListAccounts()
	if len(accounts) == 0 {
		return []provider.Zone{}, nil
	}

	settings := a.Store.GetSettings()
	allZones := make([]provider.Zone, 0)
	var errs []error
	var mu sync.Mutex
	var wg sync.WaitGroup

	// 并发拉取各个账号域名，上限控制在 5 个并发拉取任务
	sem := make(chan struct{}, 5)

	for _, acc := range accounts {
		wg.Add(1)
		go func(targetAcc config.Account) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			p, err := a.getProviderForAccount(targetAcc.ID)
			if err != nil {
				mu.Lock()
				errs = append(errs, fmt.Errorf("[%s] %w", targetAcc.Name, err))
				mu.Unlock()
				return
			}

			ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
			defer cancel()

			zones, err := p.ListZones(ctx)
			if err != nil {
				mu.Lock()
				errs = append(errs, fmt.Errorf("[%s] %w", targetAcc.Name, err))
				mu.Unlock()
				return
			}

			for i := range zones {
				zones[i].AccountID = targetAcc.ID
				zones[i].AccountName = targetAcc.Name
				if zones[i].Provider == "" {
					zones[i].Provider = targetAcc.Provider
				}
				zones[i].IsHidden = isZoneHidden(targetAcc.ID, zones[i].Name, settings.HiddenZones)
			}

			mu.Lock()
			allZones = append(allZones, zones...)
			mu.Unlock()
		}(acc)
	}

	wg.Wait()
	// 若全部账号均拉取失败且未得到任何域名，则将首个错误透传给前端提示，避免误判为空列表
	if len(allZones) == 0 && len(errs) == len(accounts) {
		return allZones, errs[0]
	}
	// 返回完整拉取的各账号全部域名，不再截断，由前端在侧边栏做丝滑高效的分页渲染
	return allZones, nil
}

// CheckZoneNS 检测单一域名的权威 NS 及厂商匹配
func (a *App) CheckZoneNS(domain string, expectedProvider string) dnsutil.NSCheckResult {
	a.touchActivity()
	return a.checkDomainNS(context.Background(), domain, expectedProvider)
}

// CheckZonesNSBatch 并发批量检测多个域名的权威 NS 归属
func (a *App) CheckZonesNSBatch(items []ZoneCheckReq) []dnsutil.NSCheckResult {
	a.touchActivity()
	results := make([]dnsutil.NSCheckResult, len(items))
	if len(items) == 0 {
		return results
	}

	var wg sync.WaitGroup
	// 限制并发 worker 数量为 8
	sem := make(chan struct{}, 8)

	for i, req := range items {
		wg.Add(1)
		go func(idx int, r ZoneCheckReq) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			res := a.checkDomainNS(ctx, r.Domain, r.Provider)
			res.AccountID = r.AccountID
			results[idx] = res
		}(i, req)
	}

	wg.Wait()
	return results
}

// ToggleHideZone 切换指定域名的隐藏状态（严格以账号 ID 隔离）
func (a *App) ToggleHideZone(accountID, zoneName string, hide bool) error {
	if _, err := a.checkUnlockedKey(); err != nil {
		return err
	}
	a.touchActivity()

	settings := a.Store.GetSettings()
	targetKey := fmt.Sprintf("%s:%s", accountID, zoneName)

	var updated []string
	for _, h := range settings.HiddenZones {
		// 严格过滤匹配当前账号的 key，并在解除隐藏时清理可能残留的旧版未带前缀记录
		if h != targetKey && (hide || h != zoneName) {
			updated = append(updated, h)
		}
	}

	if hide {
		updated = append(updated, targetKey)
	}

	settings.HiddenZones = updated
	return a.Store.SaveSettings(settings)
}

// ListRecords 获取指定域名的全部解析记录
func (a *App) ListRecords(accountID, zoneID, zoneName string) ([]provider.Record, error) {
	a.touchActivity()
	p, err := a.getProviderForAccount(accountID)
	if err != nil {
		return nil, err
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	return p.ListRecords(ctx, zoneID, zoneName)
}

// CreateRecord 新增一条解析记录
func (a *App) CreateRecord(accountID, zoneID, zoneName string, r provider.Record) (*provider.Record, error) {
	a.touchActivity()
	p, err := a.getProviderForAccount(accountID)
	if err != nil {
		return nil, err
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	return p.CreateRecord(ctx, zoneID, zoneName, r)
}

// UpdateRecord 修改一条解析记录
func (a *App) UpdateRecord(accountID, zoneID, zoneName string, r provider.Record) (*provider.Record, error) {
	a.touchActivity()
	p, err := a.getProviderForAccount(accountID)
	if err != nil {
		return nil, err
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	return p.UpdateRecord(ctx, zoneID, zoneName, r)
}

// BatchUpdateRecords 批量修改解析记录，返回与入参顺序一致的单条错误信息（空字符串表示成功）。
func (a *App) BatchUpdateRecords(accountID, zoneID, zoneName string, records []provider.Record) ([]string, error) {
	if _, err := a.checkUnlockedKey(); err != nil {
		return nil, err
	}
	a.touchActivity()
	p, err := a.getProviderForAccount(accountID)
	if err != nil {
		return nil, err
	}
	errs := make([]string, len(records))
	if len(records) == 0 {
		return errs, nil
	}
	sem := make(chan struct{}, 5)
	var wg sync.WaitGroup
	for i, rec := range records {
		wg.Add(1)
		go func(idx int, r provider.Record) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			if _, updateErr := p.UpdateRecord(ctx, zoneID, zoneName, r); updateErr != nil {
				errs[idx] = updateErr.Error()
			}
		}(i, rec)
	}
	wg.Wait()
	return errs, nil
}

// BatchDeleteRecords 批量删除解析记录，返回与入参顺序一致的单条错误信息（空字符串表示成功）。
func (a *App) BatchDeleteRecords(accountID, zoneID, zoneName string, recordIDs []string) ([]string, error) {
	if _, err := a.checkUnlockedKey(); err != nil {
		return nil, err
	}
	a.touchActivity()
	p, err := a.getProviderForAccount(accountID)
	if err != nil {
		return nil, err
	}
	errs := make([]string, len(recordIDs))
	if len(recordIDs) == 0 {
		return errs, nil
	}
	sem := make(chan struct{}, 5)
	var wg sync.WaitGroup
	for i, id := range recordIDs {
		wg.Add(1)
		go func(idx int, recordID string) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			if delErr := p.DeleteRecord(ctx, zoneID, zoneName, recordID); delErr != nil {
				errs[idx] = delErr.Error()
			}
		}(i, id)
	}
	wg.Wait()
	return errs, nil
}

func findAccountByID(accounts []config.Account, id string) (config.Account, bool) {
	for _, acc := range accounts {
		if acc.ID == id {
			return acc, true
		}
	}
	return config.Account{}, false
}

func normalizeZoneNameForMigration(name string) string {
	return strings.ToLower(strings.TrimSuffix(strings.TrimSpace(name), "."))
}

func (a *App) buildMigrationPlan(req provider.MigrationRequest) (provider.MigrationPlan, provider.DNSProvider, error) {
	if strings.TrimSpace(req.SourceAccountID) == "" || strings.TrimSpace(req.SourceZoneName) == "" ||
		strings.TrimSpace(req.TargetAccountID) == "" || strings.TrimSpace(req.TargetZoneName) == "" {
		return provider.MigrationPlan{}, nil, errors.New("源域名和目标域名信息不完整")
	}
	if normalizeZoneNameForMigration(req.SourceZoneName) != normalizeZoneNameForMigration(req.TargetZoneName) {
		return provider.MigrationPlan{}, nil, errors.New("仅支持同一域名之间迁移解析记录")
	}
	if req.SourceAccountID == req.TargetAccountID && req.SourceZoneID == req.TargetZoneID {
		return provider.MigrationPlan{}, nil, errors.New("源域名和目标域名不能相同")
	}

	accounts := a.Store.ListAccounts()
	sourceAcc, ok := findAccountByID(accounts, req.SourceAccountID)
	if !ok {
		return provider.MigrationPlan{}, nil, errors.New("源账号不存在")
	}
	targetAcc, ok := findAccountByID(accounts, req.TargetAccountID)
	if !ok {
		return provider.MigrationPlan{}, nil, errors.New("目标账号不存在")
	}
	targetMeta, ok := provider.GetProviderMeta(targetAcc.Provider)
	if !ok {
		return provider.MigrationPlan{}, nil, fmt.Errorf("暂不支持目标厂商: %s", targetAcc.Provider)
	}
	if _, ok := provider.GetProviderMeta(sourceAcc.Provider); !ok {
		return provider.MigrationPlan{}, nil, fmt.Errorf("暂不支持源厂商: %s", sourceAcc.Provider)
	}

	sourceProvider, err := a.getProviderForAccount(req.SourceAccountID)
	if err != nil {
		return provider.MigrationPlan{}, nil, err
	}
	targetProvider, err := a.getProviderForAccount(req.TargetAccountID)
	if err != nil {
		return provider.MigrationPlan{}, nil, err
	}

	sourceCtx, cancelSource := context.WithTimeout(context.Background(), 20*time.Second)
	sourceRecords, err := sourceProvider.ListRecords(sourceCtx, req.SourceZoneID, req.SourceZoneName)
	cancelSource()
	if err != nil {
		return provider.MigrationPlan{}, nil, fmt.Errorf("读取源域名解析记录失败: %w", err)
	}
	targetCtx, cancelTarget := context.WithTimeout(context.Background(), 20*time.Second)
	targetRecords, err := targetProvider.ListRecords(targetCtx, req.TargetZoneID, req.TargetZoneName)
	cancelTarget()
	if err != nil {
		return provider.MigrationPlan{}, nil, fmt.Errorf("读取目标域名解析记录失败: %w", err)
	}

	var targetLines []provider.LineInfo
	if targetMeta.SupportsLines {
		linesCtx, cancelLines := context.WithTimeout(context.Background(), 15*time.Second)
		targetLines, err = targetProvider.GetSupportLines(linesCtx, req.TargetZoneID, req.TargetZoneName)
		cancelLines()
		if err != nil {
			return provider.MigrationPlan{}, nil, fmt.Errorf("获取目标域名解析线路失败: %w", err)
		}
	}

	plan := provider.BuildMigrationPlan(
		targetMeta,
		sourceRecords,
		targetRecords,
		targetLines,
		req.SourceZoneName,
		req.SelectedIDs,
		req.ConflictStrategy,
	)
	return plan, targetProvider, nil
}

// PreviewRecordMigration 生成迁移预览，只读取源与目标记录，不执行任何写入。
func (a *App) PreviewRecordMigration(req provider.MigrationRequest) (provider.MigrationPlan, error) {
	if _, err := a.checkUnlockedKey(); err != nil {
		return provider.MigrationPlan{}, err
	}
	a.touchActivity()
	plan, _, err := a.buildMigrationPlan(req)
	return plan, err
}

// ExecuteRecordMigration 将选中的源解析记录复制到目标域名，不删除源记录，也不修改 NS。
func (a *App) ExecuteRecordMigration(req provider.MigrationRequest) (provider.MigrationResult, error) {
	if _, err := a.checkUnlockedKey(); err != nil {
		return provider.MigrationResult{}, err
	}
	a.touchActivity()
	if len(req.SelectedIDs) == 0 {
		return provider.MigrationResult{}, errors.New("请选择要迁移的解析记录")
	}

	plan, targetProvider, err := a.buildMigrationPlan(req)
	if err != nil {
		return provider.MigrationResult{}, err
	}
	if len(plan.Items) == 0 {
		return provider.MigrationResult{}, errors.New("未找到所选的源解析记录，请刷新后重试")
	}

	results := make([]provider.MigrationItemResult, len(plan.Items))
	sem := make(chan struct{}, 5)
	var wg sync.WaitGroup

	for i, item := range plan.Items {
		if item.Action != provider.MigrationActionCreate {
			success := item.Action == provider.MigrationActionDuplicate || item.Action == provider.MigrationActionSkip
			results[i] = provider.MigrationItemResult{
				SourceRecordID: item.SourceRecord.ID,
				Type:           item.SourceRecord.Type,
				Name:           item.SourceRecord.Name,
				Content:        item.SourceRecord.Content,
				Action:         item.Action,
				Success:        success,
				Message:        item.Reason,
			}
			continue
		}
		wg.Add(1)
		go func(idx int, it provider.MigrationItem) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			rec := *it.TargetRecord
			rec.ID = ""
			rec.ZoneID = ""
			rec.ZoneName = ""
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			created, createErr := targetProvider.CreateRecord(ctx, req.TargetZoneID, req.TargetZoneName, rec)
			res := provider.MigrationItemResult{
				SourceRecordID: it.SourceRecord.ID,
				Type:           it.SourceRecord.Type,
				Name:           it.SourceRecord.Name,
				Content:        it.SourceRecord.Content,
			}
			if createErr != nil {
				res.Action = "failed"
				res.Success = false
				res.Message = createErr.Error()
			} else {
				res.Action = "created"
				res.Success = true
				if created != nil {
					res.CreatedID = created.ID
				}
			}
			results[idx] = res
		}(i, item)
	}
	wg.Wait()

	result := provider.MigrationResult{Items: results}
	for _, item := range results {
		switch {
		case item.Action == "created" && item.Success:
			result.Created++
		case item.Success:
			result.Skipped++
		default:
			result.Failed++
		}
	}
	return result, nil
}

// DeleteRecord 删除一条解析记录
func (a *App) DeleteRecord(accountID, zoneID, zoneName, recordID string) error {
	a.touchActivity()
	p, err := a.getProviderForAccount(accountID)
	if err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	return p.DeleteRecord(ctx, zoneID, zoneName, recordID)
}

// ResetApp 清除所有本地数据与 PIN 码设置，将软件恢复到初次使用状态
func (a *App) ResetApp() error {
	a.Mu.Lock()
	a.SessionKey = nil
	a.LastActive = time.Time{}
	a.Mu.Unlock()

	return a.Store.Reset()
}

const MaxConfigImportBytes = 5 << 20

// exportConfigJSON 导出完整配置（加密凭据与设置），不涉及任何界面或文件对话框。
func (a *App) ExportConfigJSON() ([]byte, error) {
	if _, err := a.checkUnlockedKey(); err != nil {
		return nil, err
	}
	raw, err := a.Store.ExportJSON()
	if err != nil {
		return nil, fmt.Errorf("生成配置导出内容失败: %w", err)
	}
	return raw, nil
}

// importConfigJSON 校验并导入完整配置；成功后锁定会话，需使用导入配置的 PIN 解锁。
func (a *App) ImportConfigJSON(raw []byte) error {
	if _, err := a.checkUnlockedKey(); err != nil {
		return err
	}
	if len(raw) > MaxConfigImportBytes {
		return fmt.Errorf("配置文件过大，最大允许 %d MiB", MaxConfigImportBytes>>20)
	}
	data, err := store.ParseStoreData(raw)
	if err != nil {
		return err
	}
	if data.Settings.AutoLockMinutes < 0 || data.Settings.ZonePageSize < 0 {
		return errors.New("配置文件中的设置数值无效")
	}
	if data.Settings.IsPinConfigured && (data.Settings.PinSalt == "" || data.Settings.PinVerifier == "") {
		return errors.New("配置文件中的 PIN 安全信息不完整")
	}
	seen := make(map[string]bool, len(data.Accounts))
	for _, acc := range data.Accounts {
		if strings.TrimSpace(acc.ID) == "" || strings.TrimSpace(acc.Name) == "" || strings.TrimSpace(acc.Provider) == "" {
			return errors.New("配置文件中的账号信息不完整")
		}
		if seen[acc.ID] {
			return fmt.Errorf("配置文件中的账号 ID 重复: %s", acc.ID)
		}
		seen[acc.ID] = true
		if _, ok := provider.GetProviderMeta(acc.Provider); !ok {
			return fmt.Errorf("配置文件包含不受支持的厂商: %s", acc.Provider)
		}
		if strings.TrimSpace(acc.EncryptedCredentials) == "" {
			return fmt.Errorf("账号 %q 缺少加密凭据", acc.Name)
		}
	}
	if err := a.Store.ReplaceData(data); err != nil {
		return fmt.Errorf("保存导入配置失败: %w", err)
	}
	a.Lock()
	return nil
}

// GetZoneLines 获取指定域名在对应云厂商套餐下所支持的全部解析线路列表
func (a *App) GetZoneLines(accountID, zoneID, zoneName string) ([]provider.LineInfo, error) {
	a.touchActivity()
	p, err := a.getProviderForAccount(accountID)
	if err != nil {
		return nil, err
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	return p.GetSupportLines(ctx, zoneID, zoneName)
}

// GetProviderMetas 返回受支持厂商的元数据（能力与支持记录类型）
func (a *App) GetProviderMetas() []provider.ProviderMeta {
	return provider.GetProviderMetas()
}

// TestAccountByID 在后端直接测试已保存账号的连通性，避免明文凭据往返前端
func (a *App) TestAccountByID(accountID string) error {
	a.touchActivity()
	p, err := a.getProviderForAccount(accountID)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	return p.TestConnection(ctx)
}

// AppVersion 是 service 层默认版本号，main 包启动时可通过 SetVersion 同步 ldflags 注入值。
var AppVersion = "3.0.0"

// SetVersion 同步编译期注入的版本号。
func SetVersion(v string) {
	if v != "" {
		AppVersion = v
	}
}

// GetAppVersion 返回当前运行的应用编译版本号
func (a *App) GetAppVersion() string {
	return AppVersion
}
