package desktopui

import (
	"fmt"
	"sort"
	"strings"

	"anyzone/internal/core/config"
	"anyzone/internal/provider"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func sortAccounts(accounts []config.Account, accountSort string, metaByKey map[string]provider.ProviderMeta) []config.Account {
	out := append([]config.Account(nil), accounts...)
	switch accountSort {
	case "name-asc":
		sort.SliceStable(out, func(i, j int) bool { return compareZoneName(out[i].Name, out[j].Name) < 0 })
	case "name-desc":
		sort.SliceStable(out, func(i, j int) bool { return compareZoneName(out[i].Name, out[j].Name) > 0 })
	case "provider":
		sort.SliceStable(out, func(i, j int) bool {
			pi := providerDisplayName(out[i].Provider, metaByKey)
			pj := providerDisplayName(out[j].Provider, metaByKey)
			if pi != pj {
				return compareZoneName(pi, pj) < 0
			}
			return compareZoneName(out[i].Name, out[j].Name) < 0
		})
	}
	return out
}

func accountNameCounts(accounts []config.Account) map[string]int {
	counts := make(map[string]int, len(accounts))
	for _, acc := range accounts {
		counts[acc.Provider+"|"+acc.Name]++
	}
	return counts
}

func accountSubtitle(acc config.Account, metaByKey map[string]provider.ProviderMeta, duplicate bool) string {
	parts := []string{providerDisplayName(acc.Provider, metaByKey)}
	if acc.CredentialHint != "" {
		parts = append(parts, acc.CredentialHint)
	} else if duplicate {
		id := acc.ID
		if len(id) > 6 {
			id = id[len(id)-6:]
		}
		if id != "" {
			parts = append(parts, "#"+id)
		}
	}
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p != "" {
			out = append(out, p)
		}
	}
	return strings.Join(out, " · ")
}

func accountSortLabel(sortKey string) string {
	switch sortKey {
	case "name-asc":
		return "A-Z"
	case "name-desc":
		return "Z-A"
	case "provider":
		return "厂商"
	default:
		return "默认"
	}
}

func zoneSortLabel(sortKey string) string {
	switch sortKey {
	case "name-desc":
		return "Z-A"
	case "status":
		return "状态"
	case "provider":
		return "厂商"
	case "default":
		return "默认"
	default:
		return "A-Z"
	}
}

func nextAccountSort(current string) string {
	modes := []string{"default", "name-asc", "name-desc", "provider"}
	for i, mode := range modes {
		if mode == current {
			return modes[(i+1)%len(modes)]
		}
	}
	return modes[1]
}

func nextZoneSort(current string) string {
	modes := []string{"name-asc", "name-desc", "status", "provider", "default"}
	for i, mode := range modes {
		if mode == current {
			return modes[(i+1)%len(modes)]
		}
	}
	return modes[1]
}

func (m *Model) zoneTreePeek() ZoneTree {
	return buildZoneTree(m.accounts.Peek(), m.zones.Peek(), m.nsCache.Peek(), metaMap(m.metas.Peek()))
}

func (m *Model) filteredGroupsPeek() []ZoneGroup {
	return filterZoneGroups(m.zoneTreePeek(), m.zoneFilter.Peek(), m.zoneSort.Peek())
}

func (m *Model) clearZoneSelection() {
	m.selectedZoneKey.Set("")
	m.recordsReq.Add(1)
	m.records.Set(nil)
	m.rows.Set(nil)
	m.lines.Set(nil)
	m.selectedKeys.Clear()
	m.recordsError.Set("")
	m.recordsLoading.Set(false)
}

// SelectAccount 选择账号，展开其域名并自动选中第一条可见域名。
func (m *Model) SelectAccount(id string) {
	m.touch()
	if id == "" {
		m.allMode.Set(true)
		m.selectedAccountID.Set("")
		return
	}
	m.allMode.Set(false)
	m.selectedAccountID.Set(id)
	m.expandedAccountID.Set(id)
	rows := groupRows(m.filteredGroupsPeek(), id)
	if len(rows) == 0 {
		m.clearZoneSelection()
		return
	}
	m.SwitchZone(rows[0].Key)
}

// ToggleAccount 切换账号展开状态，不改变当前选中域名。
func (m *Model) ToggleAccount(id string) {
	m.touch()
	if m.expandedAccountID.Peek() == id {
		m.expandedAccountID.Set("")
		return
	}
	m.expandedAccountID.Set(id)
}

// ToggleAccountArrow 仅切换账号展开状态，用于折叠箭头。
func (m *Model) ToggleAccountArrow(id string) {
	m.ToggleAccount(id)
}

// SetAccountSort 设置账号排序方式。
func (m *Model) SetAccountSort(v string) {
	m.touch()
	switch v {
	case "default", "name-asc", "name-desc", "provider":
		m.accountSort.Set(v)
	}
}

// CycleAccountSort 按现有顺序循环切换账号排序方式。
func (m *Model) CycleAccountSort() {
	m.SetAccountSort(nextAccountSort(m.accountSort.Peek()))
}

// SetZoneFilter 设置域名筛选 Tab；若当前选中域名不再可见则清空选择。
func (m *Model) SetZoneFilter(v string) {
	m.touch()
	switch v {
	case "all", "active", "mismatch", "hidden":
	default:
		v = "all"
	}
	m.zoneFilter.Set(v)
	if key := m.selectedZoneKey.Peek(); key != "" {
		tree := m.zoneTreePeek()
		row, ok := tree.ByKey[key]
		if !ok || !zoneVisible(row, v) {
			m.clearZoneSelection()
		}
	}
}

// SetZoneSort 设置域名排序方式。
func (m *Model) SetZoneSort(v string) {
	m.touch()
	switch v {
	case "name-asc", "name-desc", "status", "provider", "default":
		m.zoneSort.Set(v)
	}
}

// CycleZoneSort 按现有顺序循环切换域名排序方式。
func (m *Model) CycleZoneSort() {
	m.SetZoneSort(nextZoneSort(m.zoneSort.Peek()))
}

// RefreshAccount 切换到指定账号并重新拉取域名列表。
func (m *Model) RefreshAccount(acc config.Account) {
	m.touch()
	m.allMode.Set(false)
	m.selectedAccountID.Set(acc.ID)
	m.expandedAccountID.Set(acc.ID)
	m.loadZones()
}

// TestAccount 测试指定账号凭据连通性并提示结果。
func (m *Model) TestAccount(acc config.Account) {
	m.touch()
	if m.testingAccounts.PeekHas(acc.ID) {
		return
	}
	m.testingAccounts.Add(acc.ID)
	m.notify("正在测试账号 “"+acc.Name+"” ...", "info", "")
	finish := func(err error) {
		m.testingAccounts.Delete(acc.ID)
		if err != nil {
			m.notify("测试失败", "error", err.Error())
			return
		}
		m.notify("账号 “"+acc.Name+"” 连通性测试通过", "success", "")
	}
	if m.ctx == nil {
		finish(m.app.TestAccountByID(acc.ID))
		return
	}
	ctx := m.ctx
	go func() {
		err := m.app.TestAccountByID(acc.ID)
		ctx.Post(func() { finish(err) })
	}()
}

// DeleteAccount 弹出确认对话框并删除账号。
func (m *Model) DeleteAccount(acc config.Account) {
	m.Confirm(
		"删除账号",
		fmt.Sprintf("确定要移除账号 “%s” 吗？此操作不会影响云端数据。", acc.Name),
		"删除",
		"destructive",
		func() {
			if m.deletingAccounts.PeekHas(acc.ID) {
				return
			}
			m.deletingAccounts.Add(acc.ID)
			finish := func(err error) {
				m.deletingAccounts.Delete(acc.ID)
				if err != nil {
					m.notify("移除失败", "error", err.Error())
					return
				}
				m.notify("账号已移除", "success", "")
				if err := m.reloadAccounts(); err != nil {
					m.notify("刷新账号列表失败", "error", err.Error())
				}
			}
			if m.ctx == nil {
				finish(m.app.DeleteAccount(acc.ID))
				return
			}
			ctx := m.ctx
			go func() {
				err := m.app.DeleteAccount(acc.ID)
				ctx.Post(func() { finish(err) })
			}()
		},
	)
}

func sidebarWidthFor(windowWidth float32) float32 {
	if windowWidth <= 1000 {
		return 272
	}
	return 304
}

func (m *Model) sidebarWidthPeek() float32 {
	if m.ctx == nil {
		return 304
	}
	return sidebarWidthFor(m.ctx.Size().Peek().Width)
}

func (m *Model) sidebarWidth() float32 {
	if m.ctx == nil {
		return 304
	}
	return sidebarWidthFor(m.ctx.Size().Get().Width)
}

func (m *Model) sidebar() {
	width := m.sidebarWidthPeek()
	metaMemo := ui.NewMemoFunc(func() map[string]provider.ProviderMeta {
		return metaMap(m.metas.Get())
	}, nil)
	treeMemo := ui.NewMemoFunc(func() ZoneTree {
		return buildZoneTree(m.accounts.Get(), m.zones.Get(), m.nsCache.Get(), metaMemo.Get())
	}, nil)
	groupsMemo := ui.NewMemoFunc(func() []ZoneGroup {
		return filterZoneGroups(treeMemo.Get(), m.zoneFilter.Get(), m.zoneSort.Get())
	}, groupsEqual)
	sortedMemo := ui.NewMemoFunc(func() []config.Account {
		return sortAccounts(m.accounts.Get(), m.accountSort.Get(), metaMemo.Get())
	}, accountsEqual)
	countsMemo := ui.NewMemoFunc(func() zoneCounts {
		return countZones(treeMemo.Get())
	}, func(a, b zoneCounts) bool { return a == b })
	dupMemo := ui.NewMemoFunc(func() map[string]int {
		return accountNameCounts(m.accounts.Get())
	}, nil)

	ui.Column().Style(sidebarStyle, s.Width(width)).Children(func() {
		ui.Row().Style(sidebarHeadStyle).Children(func() {
			ui.Text("云厂商账号").Style(sideTitleStyle)
			ui.Row().Style(rowGap4).Children(func() {
				ui.ButtonBase().
					Label("切换账号排序").
					Tooltip(func() string { return "切换账号排序，当前 " + accountSortLabel(m.accountSort.Get()) }).
					Style(iconButtonStyle).
					OnClick(m.CycleAccountSort).
					Children(func() { iconElement("sort", svgSort, 15) })
				ui.ButtonBase().
					Label("切换域名排序").
					Tooltip(func() string { return "切换域名排序，当前 " + zoneSortLabel(m.zoneSort.Get()) }).
					Style(iconButtonStyle).
					OnClick(m.CycleZoneSort).
					Children(func() { iconElement("sort", svgSort, 15) })
				ui.ButtonBase().
					Label("重新检测全部域名权威 NS").
					Tooltip("重新检测全部域名权威 NS").
					Style(iconButtonStyle).
					Disabled(m.nsRunning).
					OnClick(m.CheckNS).
					Children(func() { iconElement("broadcast", svgBroadcast, 15) })
				ui.ButtonBase().
					Label("刷新域名列表").
					Tooltip("刷新域名列表").
					Style(iconButtonStyle).
					Disabled(m.loadingZones).
					OnClick(m.RefreshZones).
					Children(func() { iconElement("refresh", svgRefresh, 15) })
				ui.ButtonBase().
					Label("新增账号").
					Tooltip("新增账号").
					Style(s.Of(iconButtonStyle, s.Width(s.Auto), s.Padding(0, 8), s.Gap(4))).
					OnClick(func() { m.OpenAccountDialog("") }).
					Children(func() {
						iconElement("plus", svgPlus, 14)
						ui.Text("新增").Style(s.FontSize(12), s.NoWrap(true))
					})
			})
		})

		ui.Row().Style(tabBarStyle).Children(func() {
			m.sidebarTab("全部", "all", func() int { return countsMemo.Get().All })
			m.sidebarTab("正常", "active", func() int { return countsMemo.Get().Active })
			m.sidebarTab("未生效", "mismatch", func() int { return countsMemo.Get().Mismatch })
			m.sidebarTab("已隐藏", "hidden", func() int { return countsMemo.Get().Hidden })
		})

		ui.ScrollView().Style(sidebarScrollStyle).Children(func() {
			ui.Show(func() bool { return m.zonesError.Get() != "" }, func() {
				ui.Text(func() string { return m.zonesError.Get() }).Style(errorBannerStyle)
			})

			ui.Show(func() bool { return len(m.accounts.Get()) == 0 }, func() {
				ui.Column().Style(emptyStateStyle, s.Height(s.Auto), s.Padding(20)).Children(func() {
					ui.Text("暂无账号").Style(strongText)
					ui.Text("点击上方“新增”添加云厂商账号").Style(mutedText)
					primaryButton("新增账号").OnClick(func() { m.OpenAccountDialog("") })
				})
			}, func() {
				ui.Show(func() bool { return m.loadingZones.Get() && len(groupsMemo.Get()) == 0 }, func() {
					ui.Row().Style(rowGap6, s.Padding(12)).Children(func() {
						ui.Text("正在同步域名列表...").Style(smallText)
					})
				})
				ui.For(sortedMemo, func(acc config.Account) string { return acc.ID }, func(acc config.Account) {
					m.sidebarAccount(acc, groupsMemo, metaMemo, dupMemo)
				})
			})
		})
	})

}

func (m *Model) sidebarTab(label, value string, count func() int) {
	active := func() bool { return m.zoneFilter.Get() == value }
	ui.ButtonBase().
		Label(label).
		Style(tabButtonStyle, s.When(active, tabActiveStyle)).
		OnClick(func() { m.SetZoneFilter(value) }).
		Children(func() {
			ui.Text(label).Style(s.NoWrap(true))
			ui.Text(func() string { return fmt.Sprintf("%d", count()) }).Style(s.FontSize(11), s.Opacity(0.8))
		})
}

func (m *Model) sidebarAccount(acc config.Account, groupsMemo *ui.Memo[[]ZoneGroup], metaMemo *ui.Memo[map[string]provider.ProviderMeta], dupMemo *ui.Memo[map[string]int]) {
	open := func() bool { return m.expandedAccountID.Get() == acc.ID }
	active := func() bool { return !m.allMode.Get() && m.selectedAccountID.Get() == acc.ID }
	rowsFor := func() []ZoneRow { return groupRows(groupsMemo.Get(), acc.ID) }
	metaByKey := metaMemo.Peek()
	dup := dupMemo.Peek()[acc.Provider+"|"+acc.Name] > 1
	subtitle := accountSubtitle(acc, metaByKey, dup)

	menu := func(menu *ui.Menu) {
		menu.ItemStyle(interactiveCursorStyle)
		menu.Item("修改账号与配置").OnClick(func() { m.OpenAccountDialog(acc.ID) })
		menu.Item("刷新此账号域名").OnClick(func() { m.RefreshAccount(acc) })
		menu.Item("测试凭据连通性").Disabled(m.testingAccounts.PeekHas(acc.ID)).OnClick(func() { m.TestAccount(acc) })
		menu.Separator()
		menu.Item("移除此账号").Danger().Disabled(m.deletingAccounts.PeekHas(acc.ID)).OnClick(func() { m.DeleteAccount(acc) })
	}

	row := ui.Row().Style(accountRowStyle, s.When(active, accountActiveStyle)).ContextMenu(menu)
	row.Children(func() {
		ui.ButtonBase().
			Label(func() string {
				if open() {
					return "收起 " + acc.Name + " 的域名"
				}
				return "展开 " + acc.Name + " 的域名"
			}).
			Tooltip(func() string {
				if open() {
					return "收起域名"
				}
				return "展开域名"
			}).
			Style(accountArrowStyle).
			OnClick(func() { m.ToggleAccountArrow(acc.ID) }).
			Children(func() {
				ui.Show(open, func() {
					iconElement("chevron-down", svgChevronDown, 13)
				}, func() {
					iconElement("chevron-right", svgChevronRight, 13)
				})
			})

		ui.ButtonBase().
			Label(acc.Name).
			Style(accountMainStyle).
			OnClick(func() {
				if open() {
					m.ToggleAccount(acc.ID)
					return
				}
				m.SelectAccount(acc.ID)
			}).
			Children(func() {
				providerLogoElement(acc.Provider, 20)
				ui.Column().Style(accountTextBox).Children(func() {
					ui.Text(acc.Name).Style(accountNameStyle).Tooltip(acc.Name)
					ui.Text(subtitle).Style(accountSubStyle).Tooltip(subtitle)
				})
				ui.Text(func() string { return fmt.Sprintf("%d", len(rowsFor())) }).Style(accountCountStyle)
			})

		more := ui.ButtonBase().
			Label("更多操作 " + acc.Name).
			Tooltip("更多操作").
			Style(iconButtonStyle).
			Children(func() { iconElement("more", svgMore, 15) })
		more.PopoverMenuButton(menu, ui.PopoverMenuButtonOptions{Placement: ui.Placement{Align: s.End}, Item: interactiveCursorStyle})
	})

	ui.Show(open, func() {
		rowsMemo := ui.NewMemoFunc(func() []ZoneRow {
			return groupRows(groupsMemo.Get(), acc.ID)
		}, rowsEqual)
		limit := func() int {
			n := m.settings.Get().ZonePageSize
			if n <= 0 {
				return 0
			}
			return n
		}
		visibleMemo := ui.NewMemoFunc(func() []ZoneRow {
			rows := rowsMemo.Get()
			l := limit()
			if l <= 0 || m.showMore.Has(acc.ID) || len(rows) <= l {
				return rows
			}
			return rows[:l]
		}, rowsEqual)

		ui.Column().Style(zoneChildrenStyle).Children(func() {
			ui.Show(func() bool { return len(rowsMemo.Get()) == 0 }, func() {
				ui.Text(func() string { return emptyZonesLabel(m.zoneFilter.Get()) }).Style(zoneEmptyStyle)
			})
			ui.For(visibleMemo, func(row ZoneRow) string { return row.Key }, func(row ZoneRow) {
				m.sidebarZone(row, metaByKey)
			})
			ui.Show(func() bool {
				l := limit()
				if l <= 0 || m.showMore.Has(acc.ID) {
					return false
				}
				return len(rowsMemo.Get()) > l
			}, func() {
				actionButton(func() string {
					shown := len(visibleMemo.Get())
					total := len(rowsMemo.Get())
					if shown > total {
						shown = total
					}
					return fmt.Sprintf("加载更多 (%d / %d)", shown, total)
				}).
					Style(zoneMoreStyle).
					OnClick(func() { m.showMore.Add(acc.ID) })
			})
		})
	})

}

func (m *Model) sidebarZone(row ZoneRow, metaByKey map[string]provider.ProviderMeta) {
	z := row.Zone
	hidden := z.IsHidden
	active := func() bool { return m.selectedZoneKey.Get() == row.Key }
	menu := func(menu *ui.Menu) {
		menu.ItemStyle(interactiveCursorStyle)
		if hidden {
			menu.Item("恢复显示").OnClick(func() { m.ToggleHideZone(z, false) })
		} else {
			menu.Item("隐藏此域名").OnClick(func() { m.ToggleHideZone(z, true) })
		}
		menu.Separator()
		menu.Item("刷新域名列表").OnClick(func() { m.RefreshZones() })
	}

	zone := ui.Column().
		Label(z.Name).
		Role(ui.RoleButton).
		Focusable().
		Style(zoneRowStyle, s.When(active, zoneActiveStyle)).
		OnClick(func() { m.SwitchZone(row.Key) }).
		OnKey(func(ev ui.KeyEvent) bool {
			if ev.Key == ui.KeyEnter || ev.Key == ui.KeySpace {
				m.SwitchZone(row.Key)
				return true
			}
			return false
		}).
		ContextMenu(menu)
	zone.Children(func() {
		ui.Row().Style(fillWidth, s.Gap(4), s.Align(s.Center)).Children(func() {
			ui.Text(z.Name).Style(zoneNameStyle).Tooltip(z.Name)
			ui.ButtonBase().
				Label(func() string {
					if hidden {
						return "恢复显示 " + z.Name
					}
					return "隐藏 " + z.Name
				}).
				Tooltip(func() string {
					if hidden {
						return "恢复显示"
					}
					return "隐藏此域名"
				}).
				Style(iconButtonStyle, s.Opacity(0.7), s.Hover(s.Opacity(1))).
				OnClick(func() { m.ToggleHideZone(z, !hidden) }).
				Children(func() {
					if hidden {
						iconElement("eye", svgEye, 14)
					} else {
						iconElement("eye-off", svgEyeOff, 14)
					}
				})
		})
		ui.Row().Style(zoneBadgeRowStyle).Children(func() {
			for _, badge := range effectiveZoneBadges(row, metaByKey) {
				if badge.Hint != "" {
					ui.Column().Style(s.Gap(2)).Children(func() {
						el := Badge(badge.Label, badge.Variant)
						if badge.Tooltip != "" {
							el.Tooltip(badge.Tooltip)
						}
						ui.Text(badge.Hint).Style(zoneHintStyle).Tooltip(badge.Tooltip)
					})
				} else {
					el := Badge(badge.Label, badge.Variant)
					if badge.Tooltip != "" {
						el.Tooltip(badge.Tooltip)
					}
				}
			}
		})
	})
}
