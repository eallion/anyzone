package desktopui

import (
	"fmt"
	"sort"
	"strings"

	"anyzone/internal/provider"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var recordTypeOrder = []string{"A", "AAAA", "CNAME", "TXT", "MX", "NS", "SRV", "CAA", "HTTPS", "SVCB", "ALIAS", "PTR", "TLSA", "SSHFP", "SPF", "LOC", "NAPTR", "DS"}

const (
	recordTypeColumnWidth = 80
	recordRowHeight       = 44
)

func typeVariant(typ string) string {
	switch strings.ToUpper(typ) {
	case "A", "AAAA":
		return "info"
	case "CNAME":
		return "success"
	case "MX", "TXT":
		return "warning"
	default:
		return "secondary"
	}
}

func recordTypeOptions(records []provider.Record, meta *provider.ProviderMeta) []string {
	seen := map[string]bool{}
	for _, r := range records {
		t := strings.ToUpper(strings.TrimSpace(r.Type))
		if t != "" {
			seen[t] = true
		}
	}
	if meta != nil {
		for _, t := range meta.RecordTypes {
			t = strings.ToUpper(strings.TrimSpace(t))
			if t != "" {
				seen[t] = true
			}
		}
	}
	out := make([]string, 0, len(seen)+1)
	out = append(out, "")
	rest := make([]string, 0, len(seen))
	for t := range seen {
		rest = append(rest, t)
	}
	rank := func(t string) int {
		for i, v := range recordTypeOrder {
			if v == t {
				return i
			}
		}
		return 999
	}
	sort.SliceStable(rest, func(i, j int) bool {
		ri, rj := rank(rest[i]), rank(rest[j])
		if ri != rj {
			return ri < rj
		}
		return rest[i] < rest[j]
	})
	return append(out, rest...)
}

func (m *Model) migrationTargetsPeek() []provider.Zone {
	zone := m.selectedZonePeek()
	if zone == nil {
		return nil
	}
	name := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(zone.Name), "."))
	metaByKey := m.metaByKeyPeek()
	out := make([]provider.Zone, 0)
	for _, z := range m.zones.Peek() {
		if z.AccountID == zone.AccountID {
			continue
		}
		if strings.ToLower(strings.TrimSuffix(strings.TrimSpace(z.Name), ".")) != name {
			continue
		}
		out = append(out, z)
	}
	sort.SliceStable(out, func(i, j int) bool {
		pi := providerDisplayName(out[i].Provider, metaByKey)
		pj := providerDisplayName(out[j].Provider, metaByKey)
		if pi != pj {
			return compareZoneName(pi, pj) < 0
		}
		return compareZoneName(out[i].AccountName, out[j].AccountName) < 0
	})
	return out
}

func (m *Model) selectedMetaPeek() (provider.ProviderMeta, bool) {
	zone := m.selectedZonePeek()
	if zone == nil {
		return provider.ProviderMeta{}, false
	}
	return m.metaForPeek(zone.Provider)
}

func (m *Model) deleteRecord(r provider.Record) {
	zone := m.selectedZonePeek()
	if zone == nil {
		return
	}
	m.Confirm(
		"删除解析记录",
		fmt.Sprintf("确定要删除记录 “%s → %s” 吗？", r.Name, r.Content),
		"删除",
		"destructive",
		func() {
			finish := func(err error) {
				if err != nil {
					m.notify("删除失败", "error", err.Error())
					return
				}
				m.notify("解析记录已删除", "success", "")
				m.RefreshRecords()
			}
			if m.ctx == nil {
				finish(m.app.DeleteRecord(zone.AccountID, zone.ID, zone.Name, r.ID))
				return
			}
			ctx := m.ctx
			go func() {
				err := m.app.DeleteRecord(zone.AccountID, zone.ID, zone.Name, r.ID)
				ctx.Post(func() { finish(err) })
			}()
		},
	)
}

func (m *Model) confirmBatchDelete() {
	zone := m.selectedZonePeek()
	recs := m.selectedRecordsPeek()
	if zone == nil || len(recs) == 0 {
		return
	}
	m.Confirm(
		"批量删除解析记录",
		fmt.Sprintf("确定要删除已选择的 %d 条解析记录吗？此操作不可撤销。", len(recs)),
		"批量删除",
		"destructive",
		func() { m.batchDelete(nil) },
	)
}

type recordsLayoutKey struct {
	Bucket      int
	ShowComment bool
	Lines       bool
}

func (m *Model) recordsContentWidth() float32 {
	if m.ctx == nil {
		return 852
	}
	w := m.ctx.Size().Get().Width - m.sidebarWidth() - 44
	if w < 320 {
		w = 320
	}
	return w
}

func recordTableColumns(contentWidth float32, supportsLines, showComment bool) []ui.TableColumn {
	width := int(contentWidth)
	fixed := 40 + recordTypeColumnWidth + 58 + 72 + 88
	if supportsLines {
		fixed += 84
	}
	if showComment {
		fixed += 104
	}
	nameW := int(float64(width) * 0.14)
	if nameW < 110 {
		nameW = 110
	}
	contentW := width - fixed - nameW
	if contentW < 120 {
		contentW = 120
	}
	cols := []ui.TableColumn{
		{Title: "", Width: float32(40), Fixed: true},
		{Title: "类型", Width: recordTypeColumnWidth},
		{Title: "主机记录", Width: float32(nameW), MinWidth: 90},
		{Title: "记录值", Width: float32(contentW), MinWidth: 100},
	}
	if supportsLines {
		cols = append(cols, ui.TableColumn{Title: "线路", Width: 84})
	}
	cols = append(cols,
		ui.TableColumn{Title: "TTL", Width: 58},
		ui.TableColumn{Title: "代理", Width: 72},
	)
	if showComment {
		cols = append(cols, ui.TableColumn{Title: "备注", Width: 104})
	}
	cols = append(cols, ui.TableColumn{Title: "操作", Width: 88})
	return cols
}

func (m *Model) recordsPanel() {
	ui.Watch(m.recordQuery.Get, func(v, _ string) {
		m.touch()
		m.scheduleDebouncedQuery(v)
	})

	metaMemo := ui.NewMemoFunc(func() map[string]provider.ProviderMeta {
		return metaMap(m.metas.Get())
	}, nil)
	selectedZoneMemo := ui.NewMemoFunc(func() *provider.Zone {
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
	}, func(a, b *provider.Zone) bool {
		if a == nil || b == nil {
			return a == b
		}
		return zoneEqual(*a, *b)
	})

	selectedMeta := func() (provider.ProviderMeta, bool) {
		z := selectedZoneMemo.Get()
		if z == nil {
			return provider.ProviderMeta{}, false
		}
		meta, ok := metaMemo.Get()[z.Provider]
		return meta, ok
	}

	filteredMemo := ui.NewMemoFunc(func() []*recordRow {
		rows := m.rows.Get()
		q := strings.ToLower(strings.TrimSpace(m.debouncedQuery.Get()))
		tf := strings.ToUpper(m.typeFilter.Get())
		lf := m.lineFilter.Get()
		lines := m.lines.Get()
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
	}, rowSliceEqual)

	allFilteredMemo := ui.NewMemoFunc(func() bool {
		rows := filteredMemo.Get()
		if len(rows) == 0 {
			return false
		}
		for _, row := range rows {
			if !m.selectedKeys.PeekHas(row.SelectKey) {
				return false
			}
		}
		return true
	}, nil)
	someFilteredMemo := ui.NewMemoFunc(func() bool {
		if allFilteredMemo.Get() {
			return false
		}
		for _, row := range filteredMemo.Get() {
			if m.selectedKeys.PeekHas(row.SelectKey) {
				return true
			}
		}
		return false
	}, nil)
	selectedCountMemo := ui.NewMemo(func() int { return m.selectedKeys.Len() })

	typeOptionsMemo := ui.NewMemoFunc(func() []string {
		meta, _ := selectedMeta()
		return recordTypeOptions(m.records.Get(), &meta)
	}, nil)

	typeSel := ui.NewSignal(m.typeFilter.Peek())
	ui.Watch(m.typeFilter.Get, func(v, _ string) {
		if typeSel.Peek() != v {
			typeSel.Set(v)
		}
	})
	ui.Watch(typeSel.Get, func(v, _ string) {
		m.SetTypeFilter(v)
	})

	ui.Column().Style(mainStyle).Children(func() {
		// 头部
		ui.Row().Style(zoneHeaderStyle).Children(func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(4)).Children(func() {
				ui.Text(func() string {
					if z := selectedZoneMemo.Get(); z != nil {
						return z.Name
					}
					return "未选择域名"
				}).Style(zoneTitleStyle)
				ui.Show(func() bool { return selectedZoneMemo.Get() != nil }, func() {
					ui.Row().Style(rowGap8, s.MinWidth(0), s.Wrap(true)).Children(func() {
						ui.Row().Style(badgeStyle("secondary"), rowGap4).Children(func() {
							ui.DynamicOnFunc(func() string {
								if z := selectedZoneMemo.Get(); z != nil {
									return z.Provider
								}
								return ""
							}, func(providerKey string) {
								providerLogoElement(providerKey, 14)
							}, func(a, b string) bool { return a == b })
							ui.Text(func() string {
								z := selectedZoneMemo.Get()
								if z == nil {
									return ""
								}
								return providerDisplayName(z.Provider, metaMemo.Get())
							}).Style(s.FontSize(11), s.TextColor(s.Palette.Text))
						})
						ui.Show(func() bool {
							return m.allMode.Get() && selectedZoneMemo.Get() != nil && selectedZoneMemo.Get().AccountName != ""
						}, func() {
							ui.Text(func() string {
								if z := selectedZoneMemo.Get(); z != nil {
									return z.AccountName
								}
								return ""
							}).Style(smallText)
						})
						ui.Text(func() string {
							total := len(m.records.Get())
							shown := len(filteredMemo.Get())
							if total == shown {
								return fmt.Sprintf("%d 条记录", total)
							}
							return fmt.Sprintf("%d / %d 条记录", shown, total)
						}).Style(smallText)
					})
				})
			})
			ui.Row().Style(rowGap6, s.NoShrink(true)).Children(func() {
				migrateDisabled := ui.NewMemoFunc(func() bool {
					if selectedZoneMemo.Get() == nil {
						return true
					}
					name := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(selectedZoneMemo.Get().Name), "."))
					for _, z := range m.zones.Get() {
						if z.AccountID != selectedZoneMemo.Get().AccountID && strings.ToLower(strings.TrimSuffix(strings.TrimSpace(z.Name), ".")) == name {
							return false
						}
					}
					return true
				}, nil)
				migrateBtn := actionButton("迁移").Disabled(migrateDisabled).OnClick(func() { m.OpenMigration() })
				migrateBtn.Tooltip(func() string {
					if migrateDisabled.Get() {
						return "当前没有同域名的其他厂商域名，请先在目标厂商添加域名"
					}
					return "迁移解析记录"
				})
				actionButton("刷新").Disabled(func() bool { return selectedZoneMemo.Get() == nil }).OnClick(m.RefreshRecords)
				primaryButton("新增记录").Disabled(func() bool { return selectedZoneMemo.Get() == nil }).OnClick(func() { m.OpenRecordDialog("") })
			})
		})

		// 工具栏
		ui.Row().Style(toolbarStyle).Children(func() {
			ui.TextInput(m.recordQuery).
				Placeholder("搜索主机记录、记录值、备注...").
				Label("搜索解析记录").
				Ref(&m.searchInput).
				Style(s.Grow(1), s.MinWidth(0), s.Height(34))
			actionSelect(typeSel, typeOptionsMemo, func(v string) string {
				if v == "" {
					return "全部类型"
				}
				return v
			}).Label("按解析类型筛选").Style(s.Width(136), s.NoShrink(true))
			ui.Show(func() bool {
				meta, ok := selectedMeta()
				return ok && meta.SupportsLines && len(m.lines.Get()) > 0
			}, func() {
				ui.DynamicOnFunc(func() []provider.LineInfo { return m.lines.Get() }, func(lines []provider.LineInfo) {
					lineTreeSelectWith(lines, m.lineFilter, "全部线路", 184, "按解析线路筛选", "筛选线路")
				}, linesEqual)
			})
		})

		// 批量操作栏
		ui.Row().Style(batchBarStyle).Children(func() {
			selectAllCheckbox(
				func() bool { return allFilteredMemo.Get() },
				func() bool { return someFilteredMemo.Get() },
				func() bool {
					return selectedZoneMemo.Get() == nil || len(filteredMemo.Get()) == 0
				},
				"全选当前筛选结果",
				func(checked bool) { m.SelectAllFiltered(checked) },
			)
			ui.Text(func() string {
				n := selectedCountMemo.Get()
				if n > 0 {
					return fmt.Sprintf("已选 %d 条", n)
				}
				return fmt.Sprintf("全选当前筛选结果（%d 条）", len(filteredMemo.Get()))
			}).Style(smallText)
			ui.Spacer()
			actionButton("批量修改").
				Disabled(func() bool { return selectedCountMemo.Get() == 0 }).
				OnClick(func() { m.OpenBatchEdit() })
			actionButton("批量删除").
				Disabled(func() bool { return selectedCountMemo.Get() == 0 }).
				OnClick(m.confirmBatchDelete)
		})

		// 内容区
		ui.Show(func() bool { return selectedZoneMemo.Get() == nil }, func() {
			ui.Column().Style(emptyStateStyle).Children(func() {
				ui.Text("未选择域名").Style(strongText)
				ui.Text("展开左侧云厂商账号并选择域名查看解析记录").Style(mutedText)
			})
		})
		ui.Show(func() bool { return selectedZoneMemo.Get() != nil }, func() {
			ui.Show(func() bool { return m.recordsLoading.Get() }, func() {
				ui.Column().Style(emptyStateStyle).Children(func() {
					ui.Text("正在加载解析记录...").Style(smallText)
				})
			})
			ui.Show(func() bool { return !m.recordsLoading.Get() && m.recordsError.Get() != "" }, func() {
				ui.Column().Style(emptyStateStyle).Children(func() {
					ui.Text(func() string { return "加载失败：" + m.recordsError.Get() }).Style(s.TextColor(s.Palette.Danger), s.FontSize(13))
					actionButton("重试").OnClick(m.RefreshRecords)
				})
			})
			ui.Show(func() bool {
				return !m.recordsLoading.Get() && m.recordsError.Get() == "" && len(filteredMemo.Get()) == 0
			}, func() {
				ui.Column().Style(emptyStateStyle).Children(func() {
					ui.Text(func() string {
						if len(m.records.Get()) > 0 {
							return "没有符合筛选条件的解析记录"
						}
						return "暂无解析记录"
					}).Style(strongText)
					ui.Text(func() string {
						if len(m.records.Get()) > 0 {
							return "请调整搜索关键字、解析类型或线路"
						}
						return "点击右上角“新增记录”创建第一条解析"
					}).Style(mutedText)
				})
			})
			ui.Column().Style(tableWrapStyle).Hidden(func() bool {
				return m.recordsLoading.Get() || m.recordsError.Get() != "" || len(filteredMemo.Get()) == 0
			}).Children(func() {
				ui.DynamicOnFunc(func() recordsLayoutKey {
					contentWidth := m.recordsContentWidth()
					meta, _ := selectedMeta()
					showComment := contentWidth >= 760
					bucket := int(contentWidth) / 40 * 40
					return recordsLayoutKey{Bucket: bucket, ShowComment: showComment, Lines: meta.SupportsLines}
				}, func(key recordsLayoutKey) {
					supportsLines := key.Lines
					showComment := key.ShowComment
					cols := recordTableColumns(float32(key.Bucket), supportsLines, showComment)
					ui.Table(filteredMemo, func(row *recordRow) string { return row.SelectKey }, cols, func(row *recordRow, col int) {
						m.recordCell(row, col, supportsLines, showComment)
					}).
						RowHeight(recordRowHeight).
						RowLabel(func(row *recordRow) string { return row.Record.Name + " " + row.Record.Type }).
						Label("解析记录列表").
						VirtualColumns().
						Style(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0))
				}, func(a, b recordsLayoutKey) bool { return a == b })
			})
		})
	})
}

func (m *Model) recordCell(row *recordRow, col int, supportsLines, showComment bool) {
	r := row.Record
	idx := col
	if idx == 0 {
		tableCheckbox(m.selectedKeys, row.SelectKey, fmt.Sprintf("选择 %s %s 记录", r.Name, r.Type))
		return
	}
	idx--
	switch idx {
	case 0:
		Badge(strings.ToUpper(r.Type), typeVariant(r.Type))
	case 1:
		ui.Text(r.Name).Style(monoText, s.SingleLine(true), s.MinWidth(0)).Tooltip(r.Name)
	case 2:
		CopyValue(r.Content)
	default:
		idx -= 3
		if supportsLines {
			if idx == 0 {
				lineName := r.LineName
				if lineName == "" {
					lineName = r.Line
				}
				if lineName == "" {
					lineName = "-"
				}
				ui.Text(lineName).Style(smallText, s.SingleLine(true), s.MinWidth(0)).Tooltip(lineName)
				return
			}
			idx--
		}
		switch idx {
		case 0:
			ttl := fmt.Sprintf("%ds", r.TTL)
			if r.TTL == 1 {
				ttl = "自动"
			}
			ui.Text(ttl).Style(monoText, s.NoWrap(true))
		case 1:
			if r.Proxied == nil {
				ui.Text("-").Style(smallText)
			} else if *r.Proxied {
				Badge("已开启", "warning")
			} else {
				ui.Text("仅 DNS").Style(smallText)
			}
		case 2:
			if showComment {
				comment := r.Comment
				if comment == "" {
					comment = "-"
				}
				ui.Text(comment).Style(smallText, s.SingleLine(true), s.MinWidth(0)).Tooltip(comment)
				return
			}
			m.recordActions(r)
		case 3:
			m.recordActions(r)
		}
	}
}

func (m *Model) recordActions(r provider.Record) {
	ui.Row().Style(rowGap4).Children(func() {
		ui.ButtonBase().
			Label("编辑 " + r.Name).
			Tooltip("编辑").
			Style(iconButtonStyle).
			OnClick(func() { m.OpenRecordDialog(r.ID) }).
			Children(func() { iconElement("edit", svgEdit, 14) })
		ui.ButtonBase().
			Label("删除 "+r.Name).
			Tooltip("删除").
			Style(iconButtonStyle, s.Hover(s.Background(badgeErrorBg), s.TextColor(s.Palette.Danger))).
			OnClick(func() { m.deleteRecord(r) }).
			Children(func() { iconElement("trash", svgTrash, 14) })
	})
}
