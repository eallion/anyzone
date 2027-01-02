package desktopui

import (
	"time"

	"anyzone/internal/core/config"
	"anyzone/internal/core/dnsutil"
	"anyzone/internal/provider"
)

// ApplySettings 保存设置并立即应用主题、分页与代理配置。
func (m *Model) ApplySettings(newSettings config.Settings) error {
	m.touch()
	if err := m.app.SaveSettings(newSettings); err != nil {
		m.notify("保存设置失败", "error", err.Error())
		return err
	}
	saved := m.app.GetSettings()
	m.settings.Set(saved)
	m.applyTheme(saved.Theme)
	m.notify("系统设置已保存", "success", "")
	return nil
}

// ChangePIN 修改安全 PIN 并使用新密钥重新加密账号凭据。
func (m *Model) ChangePIN(oldPin, newPin string) error {
	m.touch()
	if err := m.app.ChangePin(oldPin, newPin); err != nil {
		m.notify("修改失败", "error", err.Error())
		return err
	}
	m.notify("安全 PIN 码修改成功", "success", "")
	return nil
}

// Lock 立即锁定应用并清空前端敏感状态。
func (m *Model) Lock() {
	m.lock(false)
}

func (m *Model) lock(silent bool) {
	m.app.Lock()
	m.zonesReq.Add(1)
	m.recordsReq.Add(1)
	m.nsReq.Add(1)
	if m.queryTimer != nil {
		m.queryTimer()
		m.queryTimer = nil
	}
	m.accounts.Set(nil)
	m.allMode.Set(true)
	m.selectedAccountID.Set("")
	m.expandedAccountID.Set("")
	m.zones.Set(nil)
	m.selectedZoneKey.Set("")
	m.zoneFilter.Set("all")
	m.nsCache.Set(map[string]dnsutil.NSCheckResult{})
	m.showMore.Clear()
	m.records.Set(nil)
	m.rows.Set(nil)
	m.lines.Set(nil)
	m.selectedKeys.Clear()
	m.recordQuery.Set("")
	m.debouncedQuery.Set("")
	m.typeFilter.Set("")
	m.lineFilter.Set("")
	m.zonesError.Set("")
	m.recordsError.Set("")
	m.loadingZones.Set(false)
	m.recordsLoading.Set(false)
	m.nsRunning.Set(false)
	m.accountDialog.Set(nil)
	m.recordDialog.Set(nil)
	m.batchEditOpen.Set(false)
	m.migrateOpen.Set(false)
	m.settingsOpen.Set(false)
	m.confirmState.Set(nil)
	m.autoLockOnce = false
	m.phase.Set(PhaseUnlock)
	if !silent {
		m.notify("已锁定", "info", "")
	}
}

// ResetApp 确认后清空全部本地数据与 PIN，进入初始化 PIN 页面。
func (m *Model) ResetApp() error {
	m.touch()
	if err := m.app.ResetApp(); err != nil {
		m.notify("重置失败", "error", err.Error())
		return err
	}
	m.zonesReq.Add(1)
	m.recordsReq.Add(1)
	m.nsReq.Add(1)
	if m.queryTimer != nil {
		m.queryTimer()
		m.queryTimer = nil
	}
	st := m.app.GetSettings()
	m.settings.Set(st)
	m.pinConfigured.Set(false)
	m.accounts.Set(nil)
	m.allMode.Set(true)
	m.selectedAccountID.Set("")
	m.expandedAccountID.Set("")
	m.zones.Set(nil)
	m.selectedZoneKey.Set("")
	m.nsCache.Set(map[string]dnsutil.NSCheckResult{})
	m.records.Set(nil)
	m.rows.Set(nil)
	m.lines.Set(nil)
	m.selectedKeys.Clear()
	m.recordQuery.Set("")
	m.debouncedQuery.Set("")
	m.typeFilter.Set("")
	m.lineFilter.Set("")
	m.zonesError.Set("")
	m.recordsError.Set("")
	m.accountDialog.Set(nil)
	m.recordDialog.Set(nil)
	m.batchEditOpen.Set(false)
	m.migrateOpen.Set(false)
	m.settingsOpen.Set(false)
	m.confirmState.Set(nil)
	m.applyTheme(st.Theme)
	m.phase.Set(PhaseSetup)
	m.notify("应用已重置，请设置新的 PIN 码", "success", "")
	return nil
}

func (m *Model) startAutoLockTimer() {
	if m.ctx == nil || m.autoLockOnce {
		return
	}
	m.autoLockOnce = true
	ctx := m.ctx
	var tick func()
	tick = func() {
		ctx.After(5*time.Second, func() {
			if m.phase.Peek() != PhaseApp || !m.app.IsUnlocked() {
				return
			}
			minutes := m.settings.Peek().AutoLockMinutes
			if minutes > 0 {
				last := time.Unix(0, m.lastActivity.Load())
				if ctx.Now().Sub(last) > time.Duration(minutes)*time.Minute {
					m.lock(true)
					m.notify("由于长时间无操作，应用已自动锁定", "info", "")
					return
				}
			}
			tick()
		})
	}
	tick()
}

// ToggleHideZone 隐藏或恢复指定账号下的域名。
func (m *Model) ToggleHideZone(z provider.Zone, hidden bool) {
	m.touch()
	if err := m.app.ToggleHideZone(z.AccountID, z.Name, hidden); err != nil {
		m.notify("操作失败", "error", err.Error())
		return
	}
	zs := append([]provider.Zone(nil), m.zones.Peek()...)
	for i := range zs {
		if zs[i].ID == z.ID && zs[i].AccountID == z.AccountID {
			zs[i].IsHidden = hidden
		}
	}
	m.zones.Set(zs)
	if hidden && m.zoneFilter.Peek() != "hidden" && m.selectedZoneKey.Peek() == zoneKey(z) {
		m.selectedZoneKey.Set("")
		m.recordsReq.Add(1)
		m.records.Set(nil)
		m.rows.Set(nil)
			m.lines.Set(nil)
		m.selectedKeys.Clear()
	}
	if hidden {
		m.notify("已隐藏域名 "+z.Name, "info", "")
	} else {
		m.notify("已恢复显示域名 "+z.Name, "info", "")
	}
}

// RestoreAllHiddenZones 恢复全部手动隐藏的域名。
func (m *Model) RestoreAllHiddenZones() {
	m.touch()
	if err := m.app.RestoreAllHiddenZones(); err != nil {
		m.notify("恢复失败", "error", err.Error())
		return
	}
	st := m.app.GetSettings()
	m.settings.Set(st)
	zs := append([]provider.Zone(nil), m.zones.Peek()...)
	for i := range zs {
		zs[i].IsHidden = false
	}
	m.zones.Set(zs)
	m.notify("已恢复全部隐藏域名", "success", "")
}

// Confirm 打开应用内确认对话框。
func (m *Model) Confirm(title, message, okLabel, variant string, onConfirm func()) {
	m.confirmState.Set(&confirmState{
		Title:     title,
		Message:   message,
		OKLabel:   okLabel,
		Variant:   variant,
		OnConfirm: onConfirm,
	})
}

// ToggleTheme 在浅色与暗色主题之间切换并保存设置。
func (m *Model) ToggleTheme() {
	st := m.settings.Peek()
	target := config.ThemeDark
	currentDark := st.Theme == config.ThemeDark
	if st.Theme == config.ThemeAuto && m.ctx != nil {
		currentDark = m.ctx.Theme().Dark
	}
	if currentDark {
		target = config.ThemeLight
	}
	st.Theme = target
	_ = m.ApplySettings(st)
}
