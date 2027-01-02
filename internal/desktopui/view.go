package desktopui

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (m *Model) toastViewport() {
	ui.ToastViewportBase(func(v ui.Element) {
		v.Style(
			s.Position(s.Absolute), s.Top(12), s.Right(12),
			s.Gap(8), s.Align(s.End), s.Width(340), s.MaxWidth(s.Percent(92)),
		)
	}, func(t ui.ToastParts) {
		border := s.Palette.Border
		switch t.Type {
		case "error":
			border = s.Palette.Danger
		case "success":
			border = s.Palette.Success
		case "info":
			border = s.Palette.Accent
		}
		t.Root.
			Style(toastCardStyle, s.BorderColor(border), s.BorderWidth(1)).
			OnHover(func(in bool) {
				if in {
					t.Dismiss()
				}
			})
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Start), s.Gap(8)).Children(func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(3)).Children(func() {
				ui.Text(t.Title).Style(strongText)
				if t.Description != "" {
					ui.Text(t.Description).Style(s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted)))
				}
			})
			closeBtn := t.CloseButton().Label("关闭通知")
			closeBtn.Style(iconButtonStyle, s.Width(24), s.Height(24)).Children(func() {
				ui.Text("×").Style(s.FontSize(16), s.LineHeight(1))
			})
		})
		if t.Action != "" {
			btn := t.ActionButton()
			btn.Style(s.Padding(4, 10), s.Radius(6), s.Background(s.Palette.Accent), s.TextColor(s.Palette.AccentText), s.Cursor(s.CursorPointer))
			btn.Children(func() { ui.Text(t.Action).Style(s.FontSize(12)) })
		}
	})
}

func (m *Model) topBar() {
	ui.Row().Style(topBarStyle).Children(func() {
		ui.Row().Style(rowGap8, s.MinWidth(0)).Children(func() {
			appIconElement(28)
			ui.Text("AnyZone").Style(s.Of(s.FontSize(15), s.FontWeight(s.Bold), s.TextColor(s.Palette.Text)))
			ui.ButtonBase().
				Label("访问 GitHub 仓库").
				Tooltip("访问 GitHub 仓库").
				Style(s.Of(
					s.Padding(2, 6), s.Radius(4), s.Background(s.Transparent), s.Cursor(s.CursorPointer),
					s.FontSize(12), s.TextColor(s.Palette.TextMuted),
					s.Hover(s.TextColor(s.Palette.Accent), s.Background(s.Palette.SurfaceHover)),
					s.FocusVisible(s.BorderWidth(2), s.BorderColor(s.Palette.Focus)),
				)).
				OnClick(func() {
					if m.ctx != nil {
						m.ctx.OpenURL("https://github.com/eallion/anyzone")
					}
				}).
				Children(func() {
					ui.Text(func() string {
						v := m.version.Get()
						if v == "" {
							return "v..."
						}
						if v[0] == 'v' {
							return v
						}
						return "v" + v
					})
				})
		})
		ui.Row().Style(rowGap8).Children(func() {
			proxyChip := ui.ButtonBase().
				Label("网络代理设置").
				Tooltip("网络代理设置").
				Style(s.Of(
					s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6),
					s.Padding(4, 10), s.Radius(999), s.Cursor(s.CursorPointer),
					s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(s.Palette.Background),
					s.FontSize(12), s.TextColor(s.Palette.TextMuted),
					s.Hover(s.Background(s.Palette.SurfaceHover)),
					s.FocusVisible(s.BorderWidth(2), s.BorderColor(s.Palette.Focus)),
				)).
				OnClick(func() { m.OpenSettings() })
			proxyChip.Children(func() {
				ui.Box().Style(
					s.Width(7), s.Height(7), s.Radius(999),
					s.Dynamic(func() s.Attr {
						if m.settings.Get().ProxyEnabled && m.settings.Get().ProxyURL != "" {
							return s.Background(s.Palette.Success)
						}
						return s.Background(s.Palette.TextMuted)
					}),
				)
				ui.Text(func() string {
					st := m.settings.Get()
					if st.ProxyEnabled && st.ProxyURL != "" {
						if st.ProxyRouting == "all" {
							return "代理中 (全局)"
						}
						return "代理中 (智能)"
					}
					return "直连模式"
				})
			})
			actionButton("主题").
				Tooltip(func() string { return "切换主题，当前 " + m.themeSetting.Get() }).
				OnClick(m.ToggleTheme)
			actionButton("设置").Tooltip("系统设置").OnClick(m.OpenSettings)
			actionButton("锁定").Tooltip("立即锁定 (Ctrl+L)").OnClick(m.Lock)
		})
	})
}

// View 构建原生桌面主视图；MyGo 视图只运行一次，动态部分均通过绑定更新。
func (m *Model) View() {
	m.ctx = ui.Current()
	m.applyContextTheme(m.app.GetSettings().Theme)
	m.LoadInitial()

	m.toastViewport()

	ui.Column().Style(pageStyle).Children(func() {
		ui.Show(func() bool { return m.phase.Get() == PhaseLoading }, func() {
			ui.Column().Style(pinScreenStyle).Children(func() {
				ui.Row().Style(rowGap8).Children(func() {
					appIconElement(28)
					ui.Text("正在初始化 AnyZone...").Style(bodyText)
				})
			})
		})

		ui.Show(func() bool { return m.phase.Get() == PhaseError }, func() {
			ui.Column().Style(pinScreenStyle).Children(func() {
				ui.Column().Style(pinCardStyle).Children(func() {
					ui.Text("应用初始化失败").Style(s.Of(s.FontSize(18), s.FontWeight(s.Bold), s.TextColor(s.Palette.Danger)))
					ui.Text(func() string { return m.fatal.Get() }).Style(bodyText)
				})
			})
		})

		ui.Show(func() bool { return m.phase.Get() == PhaseSetup }, func() {
			m.pinScreen(true)
		})
		ui.Show(func() bool { return m.phase.Get() == PhaseUnlock }, func() {
			m.pinScreen(false)
		})

		ui.Show(func() bool { return m.phase.Get() == PhaseApp }, func() {
			m.startAutoLockTimer()
			ui.Shortcut(ui.Cmd, ui.KeyL, func() { m.Lock() })
			ui.Shortcut(ui.Cmd, ui.KeyF, func() { m.searchInput.Focus() })
			ui.Column().Style(fillStyle).Children(func() {
				m.topBar()
				ui.Row().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Align(s.Stretch)).Children(func() {
					ui.DynamicOnFunc(func() float32 {
						return sidebarWidthFor(m.ctx.Size().Get().Width)
					}, func(float32) {
						m.sidebar()
					}, func(a, b float32) bool { return a == b })
					m.recordsPanel()
				})
			})
		})

		ui.DialogFor(m.accountDialog, func(st *accountDialogState, panel ui.Element) {
			m.accountDialogView(st, panel)
		})
		ui.DialogFor(m.recordDialog, func(st *recordDialogState, panel ui.Element) {
			m.recordDialogView(st, panel)
		})
		ui.Dialog(m.batchEditOpen, func(panel ui.Element) {
			m.batchEditDialogView(panel)
		})
		ui.Dialog(m.migrateOpen, func(panel ui.Element) {
			m.migrateDialogView(panel)
		})
		ui.Dialog(m.settingsOpen, func(panel ui.Element) {
			m.settingsDialogView(panel)
		})
		ui.DialogFor(m.confirmState, func(st *confirmState, panel ui.Element) {
			m.confirmDialogView(st, panel)
		})
	})
}
