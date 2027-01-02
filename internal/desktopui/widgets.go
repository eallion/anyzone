package desktopui

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func badgeColors(variant string) (bg, fg s.Color) {
	switch variant {
	case "info":
		return badgeInfoBg, badgeInfoFg
	case "success":
		return badgeSuccessBg, badgeSuccessFg
	case "warning":
		return badgeWarningBg, badgeWarningFg
	case "error", "danger", "destructive":
		return badgeErrorBg, badgeErrorFg
	default:
		return badgeNeutralBg, badgeNeutralFg
	}
}

func badgeStyle(variant string) s.Attr {
	bg, fg := badgeColors(variant)
	return s.Of(
		s.Background(bg), s.TextColor(fg),
		s.Padding(2, 7), s.Radius(999), s.FontSize(11), s.FontWeight(s.Medium),
		s.NoWrap(true), s.LineHeight(1.4),
	)
}

// Badge 显示紧凑的状态标签。
func Badge(text, variant string) ui.Element {
	return ui.Badge(text).Style(badgeStyle(variant))
}

func actionButton[V ui.StringValue](label V) ui.Element {
	return ui.Button(label).Style(interactiveCursorStyle)
}

func primaryButton[V ui.StringValue](label V) ui.Element {
	return ui.PrimaryButton(label).Style(interactiveCursorStyle)
}

func listReader[T any, V ui.ListValue[T]](v V) func() []T {
	switch x := any(v).(type) {
	case []T:
		return func() []T { return x }
	case func() []T:
		return x
	case *ui.Signal[[]T]:
		return x.Get
	case *ui.Memo[[]T]:
		return x.Get
	}
	return func() []T { return nil }
}

func actionSelect[V ui.ListValue[string]](selected *ui.Signal[string], options V, name func(string) string) ui.Element {
	read := listReader[string](options)
	label := func(v string) string {
		if name != nil {
			return name(v)
		}
		return v
	}
	sel := ui.SelectBase(selected)
	trigger := sel.Trigger.Style(selectTriggerStyle, interactiveCursorStyle)
	trigger.Children(func() {
		ui.Text(func() string { return label(selected.Get()) }).
			Style(s.SingleLine(true), s.Grow(1), s.MinWidth(0), s.TextAlign(s.Start))
		iconElement("chevron-down", svgChevronDown, 13)
	})
	sel.Popup(func(panel ui.Element) {
		panel.Style(selectPanelStyle)
		for _, option := range read() {
			value := option
			item := sel.Item(value)
			item.Label(func() string { return label(value) }).Style(selectOptionStyle).Children(func() {
				ui.Text(func() string {
					if selected.Get() == value {
						return "✓"
					}
					return ""
				}).Style(s.Width(12), s.NoShrink(true))
				ui.Text(func() string { return label(value) })
			})
		}
	})
	return trigger
}

func actionSwitch(on *ui.Signal[bool], label string) ui.Element {
	return ui.Switch(on, label).Style(interactiveCursorStyle)
}

func actionCheckbox(checked *ui.Signal[bool], label string) ui.Element {
	return ui.Checkbox(checked, label).Style(interactiveCursorStyle)
}

// CopyValue 显示可截断的值并提供复制完整内容的按钮与反馈。
func CopyValue(value string) {
	copied := ui.NewSignal(false)
	c := ui.Current()
	label := func() string {
		if copied.Get() {
			return "已复制"
		}
		return "复制"
	}
	ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(4), s.Align(s.Center)).Children(func() {
		ui.Text(value).
			Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.FontSize(13), s.Font("monospace"), s.TextColor(s.Palette.Text)).
			Tooltip(value)
		ui.ButtonBase().
			Label(label).
			Tooltip(func() string {
				if copied.Get() {
					return "已复制"
				}
				return "复制完整值"
			}).
			Style(iconButtonStyle, s.Width(24), s.Height(24)).
			OnClick(func() {
				if c == nil {
					return
				}
				c.WriteClipboardThen(value, func(err error) {
					if err != nil {
						c.AddToast(ui.Toast{Title: "复制失败", Description: err.Error(), Type: "error", Timeout: 5 * time.Second})
						return
					}
					copied.Set(true)
					c.AddToast(ui.Toast{Title: "已复制记录值", Type: "success", Timeout: 2 * time.Second})
					c.After(2*time.Second, func() { copied.Set(false) })
				})
			}).
			Children(func() {
				ui.Show(copied, func() {
					iconElement("check", svgCheck, 13)
				}, func() {
					iconElement("copy", svgCopy, 13)
				})
			})
	})
}

// SensitiveField 渲染带显示/隐藏切换的敏感文本字段。
func SensitiveField(label string, secret *ui.Signal[string]) {
	visible := ui.NewSignal(false)
	toggleLabel := func() string {
		if visible.Get() {
			return "隐藏" + label
		}
		return "显示" + label
	}
	ui.Field(label, func() {
		ui.Row().Style(fillWidth, s.Gap(6), s.Align(s.Center)).Children(func() {
			ui.TextInput(secret).
				Password(func() bool { return !visible.Get() }).
				InputMethod(false).
				Placeholder("请输入"+label).
				Label(label).
				Style(s.Grow(1), s.MinWidth(0))
			ui.ButtonBase().
				Label(toggleLabel).
				Tooltip(toggleLabel).
				Style(iconButtonStyle, s.Width(34), s.Height(34)).
				OnClick(func() { visible.Set(!visible.Peek()) }).
				Children(func() {
					ui.Show(visible, func() {
						iconElement("eye-off", svgEyeOff, 15)
					}, func() {
						iconElement("eye", svgEye, 15)
					})
				})
		})
	})
}

// tableCheckbox 渲染可访问的表格行复选框，直接绑定选中集合中的单个 key。
func tableCheckbox(selected *ui.Set[string], key, label string) ui.Element {
	toggle := func() { selected.Toggle(key) }
	checked := func() bool { return selected.Has(key) }
	return ui.Box().
		Role(ui.RoleCheckBox).
		Label(label).
		Checked(checked).
		AccessMixed(func() bool { return false }).
		Focusable().
		Style(
			checkboxBoxStyle,
			s.When(checked, checkboxCheckedStyle),
		).
		OnClick(toggle).
		OnKey(func(ev ui.KeyEvent) bool {
			if ev.Key == ui.KeyEnter || ev.Key == ui.KeySpace {
				toggle()
				return true
			}
			return false
		}).
		Children(func() {
			ui.Show(checked, func() {
				iconElement("check", svgCheck, 12)
			})
		})
}

// selectAllCheckbox 渲染带半选状态的全选复选框。
func selectAllCheckbox(all, some func() bool, disabled func() bool, label string, onToggle func(bool)) ui.Element {
	return ui.Box().
		Role(ui.RoleCheckBox).
		Label(label).
		Checked(all).
		AccessMixed(some).
		Focusable().
		Disabled(disabled).
		Style(
			checkboxBoxStyle,
			s.When(all, checkboxCheckedStyle),
			s.When(some, s.Background(s.Palette.Accent), s.BorderColor(s.Palette.Accent), s.TextColor(s.Palette.AccentText)),
			s.When(disabled, s.Opacity(0.45), s.Cursor(s.CursorNotAllowed)),
		).
		OnClick(func() {
			if disabled() {
				return
			}
			onToggle(!all())
		}).
		OnKey(func(ev ui.KeyEvent) bool {
			if disabled() {
				return false
			}
			if ev.Key == ui.KeyEnter || ev.Key == ui.KeySpace {
				onToggle(!all())
				return true
			}
			return false
		}).
		Children(func() {
			ui.Show(all, func() {
				iconElement("check", svgCheck, 12)
			}, func() {
				ui.Show(some, func() {
					ui.Box().Style(s.Width(8), s.Height(2), s.Radius(1), s.Background(s.Palette.AccentText))
				})
			})
		})
}
