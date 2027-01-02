package desktopui

import (
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// OpenSettings 打开系统设置对话框。
func (m *Model) OpenSettings() {
	m.touch()
	m.settingsOpen.Set(true)
}

func settingsSection(title string, fn func()) {
	ui.Column().Role(ui.RoleGroup).Label(title).Style(settingsSectionStyle).Children(func() {
		ui.Text(title).Style(s.Of(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(s.Palette.Text)))
		fn()
	})
}

func themeLabel(v string) string {
	switch v {
	case "light":
		return "浅色模式"
	case "dark":
		return "暗黑模式"
	default:
		return "跟随系统"
	}
}

func autoLockLabel(v string) string {
	switch v {
	case "0":
		return "从不自动锁定"
	case "5":
		return "5 分钟"
	case "15":
		return "15 分钟"
	case "30":
		return "30 分钟"
	case "60":
		return "1 小时"
	default:
		return v + " 分钟"
	}
}

func pageSizeLabel(v string) string {
	if v == "0" {
		return "全部显示"
	}
	return v + " 个"
}

func proxyRoutingLabel(v string) string {
	if v == "all" {
		return "全局代理"
	}
	return "智能分流（国内直连）"
}

func (m *Model) settingsDialogView(panel ui.Element) {
	cur := m.settings.Peek()
	themeInit := cur.Theme
	if themeInit == "" {
		themeInit = "auto"
	}
	proxyRoutingInit := cur.ProxyRouting
	if proxyRoutingInit == "" {
		proxyRoutingInit = "smart"
	}
	theme := ui.NewSignal(themeInit)
	autoLock := ui.NewSignal(strconv.Itoa(cur.AutoLockMinutes))
	pageSize := ui.NewSignal(strconv.Itoa(cur.ZonePageSize))
	aggregate := ui.NewSignal(cur.AggregateAllDefault)
	proxyEnabled := ui.NewSignal(cur.ProxyEnabled)
	proxyURL := ui.NewSignal(cur.ProxyURL)
	proxyRouting := ui.NewSignal(proxyRoutingInit)
	saving := ui.NewSignal(false)
	restoring := ui.NewSignal(false)
	configBusy := ui.NewSignal("")
	errMsg := ui.NewSignal("")
	showPin := ui.NewSignal(false)
	oldPin := ui.NewSignal("")
	newPin := ui.NewSignal("")
	pinBusy := ui.NewSignal(false)
	pinError := ui.NewSignal("")

	runSave := func() {
		if saving.Peek() {
			return
		}
		errMsg.Set("")
		page, _ := strconv.Atoi(strings.TrimSpace(pageSize.Peek()))
		auto, _ := strconv.Atoi(strings.TrimSpace(autoLock.Peek()))
		if page < 0 {
			page = 0
		}
		if auto < 0 {
			auto = 0
		}
		updated := cur
		updated.Theme = theme.Peek()
		updated.ZonePageSize = page
		updated.AutoLockMinutes = auto
		updated.AggregateAllDefault = aggregate.Peek()
		updated.ProxyEnabled = proxyEnabled.Peek()
		updated.ProxyURL = strings.TrimSpace(proxyURL.Peek())
		updated.ProxyRouting = proxyRouting.Peek()
		saving.Set(true)
		err := m.ApplySettings(updated)
		saving.Set(false)
		if err != nil {
			errMsg.Set(err.Error())
			return
		}
		m.settingsOpen.Set(false)
	}

	runChangePin := func() {
		if pinBusy.Peek() {
			return
		}
		pinError.Set("")
		oldVal := strings.TrimSpace(oldPin.Peek())
		newVal := strings.TrimSpace(newPin.Peek())
		if oldVal == "" || newVal == "" {
			pinError.Set("原 PIN 码和新 PIN 码均不能为空")
			return
		}
		pinBusy.Set(true)
		err := m.ChangePIN(oldVal, newVal)
		pinBusy.Set(false)
		if err != nil {
			pinError.Set(err.Error())
			return
		}
		oldPin.Set("")
		newPin.Set("")
		showPin.Set(false)
	}

	runRestore := func() {
		if restoring.Peek() {
			return
		}
		m.Confirm("恢复隐藏域名", "确定要恢复所有已手动隐藏的域名吗？", "恢复", "primary", func() {
			restoring.Set(true)
			m.RestoreAllHiddenZones()
			restoring.Set(false)
		})
	}

	runExport := func() {
		if configBusy.Peek() != "" {
			return
		}
		configBusy.Set("export")
		m.startExportConfig(func(err error) {
			configBusy.Set("")
		})
	}

	runImportClick := func() {
		if configBusy.Peek() != "" {
			return
		}
		m.Confirm(
			"导入配置",
			"导入将替换当前全部设置、账号与加密凭据，并在完成后锁定应用，需要使用导入配置对应的 PIN 解锁。确定继续吗？",
			"选择文件并导入",
			"primary",
			func() {
				configBusy.Set("import")
				m.startImportConfig(func(err error) {
					configBusy.Set("")
				})
			},
		)
	}

	panel.Label("系统设置").Style(dialogPanelStyle, s.Width(620), s.Gap(12))
	ui.Text("系统设置").Style(dialogTitleStyle)
	ui.Text("配置界面外观、域名展示、网络代理与安全锁定策略。").Style(smallText)
	ui.Show(func() bool { return errMsg.Get() != "" }, func() {
		ui.Column().Style(errorBannerStyle).Children(func() {
			ui.Text("设置保存失败").Style(s.FontWeight(s.Semibold))
			ui.Text(func() string { return errMsg.Get() })
		})
	})

	ui.ScrollView().Style(s.Width(s.Fill), s.MaxHeight(520), s.MinHeight(0)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(14)).Children(func() {
			settingsSection("外观", func() {
				ui.Field("界面主题", func() {
					actionSelect(theme, []string{"auto", "dark", "light"}, themeLabel).Label("界面主题").Style(s.Width(s.Fill))
				})
			})

			settingsSection("安全与锁定", func() {
				ui.Field("闲置自动锁定", func() {
					actionSelect(autoLock, []string{"0", "5", "15", "30", "60"}, autoLockLabel).Label("闲置自动锁定").Style(s.Width(s.Fill))
				})
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8)).Children(func() {
					ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
						ui.Text("安全 PIN 码").Style(strongText)
						ui.Text("修改后使用新密钥重新加密全部账号凭据").Style(mutedText)
					})
					actionButton(func() string {
						if showPin.Get() {
							return "取消"
						}
						return "修改 PIN"
					}).OnClick(func() {
						showPin.Set(!showPin.Peek())
						pinError.Set("")
					})
				})
				ui.Show(showPin, func() {
					ui.Column().Style(subCardStyle).Children(func() {
						ui.Show(func() bool { return pinError.Get() != "" }, func() {
							ui.Text(func() string { return pinError.Get() }).Style(s.FontSize(12), s.TextColor(s.Palette.Danger))
						})
						ui.Field("原 PIN 码", func() {
							ui.TextInput(oldPin).Password(true).Keyboard(ui.KeyboardNumber).InputMethod(false).MaxLength(16).Label("原 PIN 码").Style(inputStyle)
						})
						ui.Field("新 PIN 码（4~16 位）", func() {
							ui.TextInput(newPin).Password(true).Keyboard(ui.KeyboardNumber).InputMethod(false).MaxLength(16).Label("新 PIN 码（4~16 位）").Style(inputStyle)
						})
						ui.Row().Style(dialogActions).Children(func() {
							actionButton("取消修改").Disabled(pinBusy).OnClick(func() {
								if pinBusy.Peek() {
									return
								}
								showPin.Set(false)
								oldPin.Set("")
								newPin.Set("")
								pinError.Set("")
							})
							primaryButton("确认修改").Disabled(pinBusy).OnClick(runChangePin)
						})
					})
				})
			})

			settingsSection("域名展示", func() {
				ui.Field("域名列表每页数量", func() {
					actionSelect(pageSize, []string{"0", "10", "20", "50", "100", "200"}, pageSizeLabel).Label("域名列表每页数量").Style(s.Width(s.Fill))
				})
				actionSwitch(aggregate, "启动时默认聚合所有云厂商")
				ui.Row().Style(s.Width(s.Fill)).Children(func() {
					actionButton("恢复全部已隐藏域名").Disabled(restoring).OnClick(runRestore)
				})
			})

			settingsSection("配置备份", func() {
				ui.Text("导出设置与账号加密凭据；导入后需用对应 PIN 解锁").Style(mutedText)
				ui.Row().Style(rowGap8).Children(func() {
					actionButton("导出配置").Disabled(func() bool { return configBusy.Get() != "" }).OnClick(runExport)
					actionButton("导入配置").Disabled(func() bool { return configBusy.Get() != "" }).OnClick(runImportClick)
				})
			})

			settingsSection("网络代理", func() {
				actionSwitch(proxyEnabled, "启用 API 代理加速")
				ui.Field("代理地址", func() {
					ui.TextInput(proxyURL).Placeholder("socks5://127.0.0.1:7890 或 http://127.0.0.1:7890").Label("代理地址").Style(inputStyle)
				})
				ui.Field("代理路由", func() {
					actionSelect(proxyRouting, []string{"smart", "all"}, proxyRoutingLabel).Label("代理路由").Style(s.Width(s.Fill))
				})
			})
		})
	})

	ui.Row().Style(dialogActions).Children(func() {
		actionButton("取消").Disabled(saving).OnClick(func() {
			if !saving.Peek() {
				m.settingsOpen.Set(false)
			}
		})
		primaryButton("保存设置").Disabled(saving).OnClick(runSave)
	})
}
