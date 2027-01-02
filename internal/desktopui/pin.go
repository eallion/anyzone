package desktopui

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// SetupPin 首次设置 PIN 并进入主界面。
func (m *Model) SetupPin(pin string) error {
	m.touch()
	pin = strings.TrimSpace(pin)
	if err := m.app.SetupPin(pin); err != nil {
		return err
	}
	m.pinConfigured.Set(true)
	return m.enterApp()
}

// Unlock 校验 PIN 并进入主界面。
func (m *Model) Unlock(pin string) error {
	m.touch()
	pin = strings.TrimSpace(pin)
	if err := m.app.VerifyPin(pin); err != nil {
		return err
	}
	m.pinConfigured.Set(true)
	return m.enterApp()
}

func (m *Model) pinScreen(setup bool) {
	pin := ui.NewSignal("")
	errMsg := ui.NewSignal("")
	busy := ui.NewSignal(false)

	submit := func() {
		value := strings.TrimSpace(pin.Peek())
		if len(value) < 4 {
			errMsg.Set("PIN 码长度至少为 4 位")
			return
		}
		if busy.Peek() {
			return
		}
		errMsg.Set("")
		busy.Set(true)
		var err error
		if setup {
			err = m.SetupPin(value)
		} else {
			err = m.Unlock(value)
		}
		busy.Set(false)
		if err != nil {
			errMsg.Set(err.Error())
			pin.Set("")
		}
	}

	title := "安全验证"
	desc := "请输入安全 PIN 码解锁应用。"
	if setup {
		title = "初始化安全 PIN 码"
		desc = "首次使用请设置 4~16 位安全 PIN 码，用于加密保存本地账号凭据。"
	}

	ui.Column().Style(pinScreenStyle).Children(func() {
		ui.Column().Style(pinCardStyle).Children(func() {
			ui.Row().Style(rowGap8).Children(func() {
				appIconElement(30)
				ui.Text("AnyZone").Style(s.Of(s.FontSize(16), s.FontWeight(s.Bold), s.TextColor(s.Palette.Text)))
			})
			ui.Text(title).Style(s.Of(s.FontSize(20), s.FontWeight(s.Bold), s.TextColor(s.Palette.Text)))
			ui.Text(desc).Style(smallText)
			ui.TextInput(pin).
				Password(true).
				Keyboard(ui.KeyboardNumber).
				InputMethod(false).
				MaxLength(16).
				Placeholder("输入 PIN 码").
				OnSubmit(submit).
				Label("安全 PIN 码").
				AutoFocus().
				Style(inputStyle)
			ui.Text(func() string { return errMsg.Get() }).
				Style(s.Of(s.FontSize(13), s.TextColor(s.Palette.Danger), s.MinHeight(20)))
			ui.PrimaryButton(func() string {
				if busy.Get() {
					if setup {
						return "初始化中..."
					}
					return "解锁中..."
				}
				if setup {
					return "确认并初始化"
				}
				return "解锁"
			}).Disabled(busy).OnClick(submit).Style(s.Width(s.Fill))
			if !setup {
				ui.Row().Style(s.Of(s.Justify(s.Center), s.Width(s.Fill))).Children(func() {
					ui.Button("忘记 PIN 码？重置应用").OnClick(func() {
						m.Confirm(
							"重置应用",
							"PIN 码采用本地加密，无法找回。重置将清空本地全部账号与凭据，且无法恢复。确定继续吗？",
							"重置",
							"destructive",
							func() { _ = m.ResetApp() },
						)
					})
				})
			}
		})
	})
}
