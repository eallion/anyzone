package desktopui

import (
	"fmt"
	"strings"

	"anyzone/internal/provider"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// OpenMigration 打开解析记录迁移对话框。
func (m *Model) OpenMigration() {
	m.touch()
	m.migrateOpen.Set(true)
}

func migrationTargetKey(z provider.Zone) string {
	return z.AccountID + "::" + z.ID + "::" + z.Name
}

func migrationTargetLabel(z provider.Zone, metaByKey map[string]provider.ProviderMeta) string {
	prov := providerDisplayName(z.Provider, metaByKey)
	account := z.AccountName
	if account == "" {
		account = z.AccountID
	}
	return prov + " · " + account + " · " + z.Name
}

func migrationTargetByKey(targets []provider.Zone, key string) *provider.Zone {
	for i := range targets {
		if migrationTargetKey(targets[i]) == key {
			zz := targets[i]
			return &zz
		}
	}
	return nil
}

func migrationSourceID(r provider.Record) string {
	if r.ID != "" {
		return r.ID
	}
	return recordKey(r)
}

type migrationRow struct {
	Key  string
	Item provider.MigrationItem
}

type migrationResultRow struct {
	Key  string
	Item provider.MigrationItemResult
}

func migrationActionInfo(action string) (string, string) {
	switch action {
	case "create":
		return "可迁移", "success"
	case "duplicate":
		return "已存在，跳过", "secondary"
	case "skip":
		return "跳过", "secondary"
	case "conflict":
		return "冲突", "warning"
	case "unsupported":
		return "不支持", "error"
	case "created":
		return "已创建", "success"
	case "failed":
		return "失败", "error"
	default:
		if action == "" {
			return "未知", "secondary"
		}
		return action, "secondary"
	}
}

func (m *Model) migrateDialogView(panel ui.Element) {
	zone := m.selectedZonePeek()
	if zone == nil {
		panel.Label("迁移解析记录").Style(dialogPanelStyle)
		ui.Text("请先选择域名").Style(bodyText)
		ui.Row().Style(dialogActions).Children(func() {
			ui.Button("取消").OnClick(func() { m.migrateOpen.Set(false) })
		})
		return
	}
	metaByKey := metaMap(m.metas.Peek())
	targets := m.migrationTargetsPeek()
	targetKeys := make([]string, 0, len(targets))
	for _, t := range targets {
		targetKeys = append(targetKeys, migrationTargetKey(t))
	}
	defaultTarget := ""
	if len(targetKeys) > 0 {
		defaultTarget = targetKeys[0]
	}
	initialIDs := map[string]bool{}
	for _, rec := range m.selectedRecordsPeek() {
		if rec.ID != "" {
			initialIDs[rec.ID] = true
		}
	}
	hasPreset := len(initialIDs) > 0

	targetKey := ui.NewSignal(defaultTarget)
	strategy := ui.NewSignal("append")
	plan := ui.NewSignal[*provider.MigrationPlan](nil)
	loading := ui.NewSignal(false)
	executing := ui.NewSignal(false)
	errMsg := ui.NewSignal("")
	result := ui.NewSignal[*provider.MigrationResult](nil)
	selectedIDs := ui.NewSet[string]()
	previewGen := 0

	runPreview := func() {
		previewGen++
		mine := previewGen
		target := migrationTargetByKey(targets, targetKey.Peek())
		if target == nil {
			plan.Set(nil)
			loading.Set(false)
			return
		}
		loading.Set(true)
		errMsg.Set("")
		plan.Set(nil)
		result.Set(nil)
		selectedIDs.Clear()
		req := provider.MigrationRequest{
			SourceAccountID:  zone.AccountID,
			SourceZoneID:     zone.ID,
			SourceZoneName:   zone.Name,
			TargetAccountID:  target.AccountID,
			TargetZoneID:     target.ID,
			TargetZoneName:   target.Name,
			ConflictStrategy: strategy.Peek(),
		}
		finish := func(p provider.MigrationPlan, err error) {
			if mine != previewGen {
				return
			}
			loading.Set(false)
			if err != nil {
				errMsg.Set(err.Error())
				return
			}
			plan.Set(&p)
			selectedIDs.Clear()
			for _, item := range p.Items {
				if !item.CanMigrate {
					continue
				}
				id := migrationSourceID(item.SourceRecord)
				if id == "" {
					continue
				}
				if !hasPreset || initialIDs[id] {
					selectedIDs.Add(id)
				}
			}
		}
		if m.ctx == nil {
			p, err := m.app.PreviewRecordMigration(req)
			finish(p, err)
			return
		}
		ctx := m.ctx
		go func() {
			p, err := m.app.PreviewRecordMigration(req)
			ctx.Post(func() { finish(p, err) })
		}()
	}

	ui.WatchFunc(func() string {
		return targetKey.Get() + "|" + strategy.Get()
	}, func(_, _ string) {
		runPreview()
	}, func(a, b string) bool { return a == b })

	planRows := ui.NewMemoFunc(func() []migrationRow {
		p := plan.Get()
		if p == nil {
			return nil
		}
		out := make([]migrationRow, 0, len(p.Items))
		for i, item := range p.Items {
			id := migrationSourceID(item.SourceRecord)
			if id == "" {
				id = fmt.Sprintf("item-%d", i)
			}
			out = append(out, migrationRow{Key: id, Item: item})
		}
		return out
	}, nil)
	creatableRows := ui.NewMemoFunc(func() []migrationRow {
		rows := planRows.Get()
		out := make([]migrationRow, 0, len(rows))
		for _, row := range rows {
			if row.Item.CanMigrate {
				out = append(out, row)
			}
		}
		return out
	}, nil)
	allSelected := ui.NewMemoFunc(func() bool {
		rows := creatableRows.Get()
		if len(rows) == 0 {
			return false
		}
		for _, row := range rows {
			if !selectedIDs.PeekHas(row.Key) {
				return false
			}
		}
		return true
	}, nil)
	someSelected := ui.NewMemoFunc(func() bool {
		if allSelected.Get() {
			return false
		}
		for _, row := range creatableRows.Get() {
			if selectedIDs.PeekHas(row.Key) {
				return true
			}
		}
		return false
	}, nil)
	selectedCount := ui.NewMemo(func() int { return selectedIDs.Len() })

	resultRows := ui.NewMemoFunc(func() []migrationResultRow {
		res := result.Get()
		if res == nil {
			return nil
		}
		out := make([]migrationResultRow, 0, len(res.Items))
		for i, item := range res.Items {
			id := item.SourceRecordID
			if id == "" {
				id = fmt.Sprintf("result-%d", i)
			}
			out = append(out, migrationResultRow{Key: id, Item: item})
		}
		return out
	}, nil)

	runExecute := func() {
		if executing.Peek() {
			return
		}
		target := migrationTargetByKey(targets, targetKey.Peek())
		if target == nil {
			return
		}
		ids := selectedIDs.PeekKeys()
		if len(ids) == 0 {
			errMsg.Set("请至少选择一条可迁移记录")
			return
		}
		executing.Set(true)
		errMsg.Set("")
		req := provider.MigrationRequest{
			SourceAccountID:  zone.AccountID,
			SourceZoneID:     zone.ID,
			SourceZoneName:   zone.Name,
			TargetAccountID:  target.AccountID,
			TargetZoneID:     target.ID,
			TargetZoneName:   target.Name,
			SelectedIDs:      ids,
			ConflictStrategy: strategy.Peek(),
		}
		finish := func(res provider.MigrationResult, err error) {
			executing.Set(false)
			if err != nil {
				errMsg.Set(err.Error())
				m.notify("迁移解析记录失败", "error", err.Error())
				return
			}
			result.Set(&res)
			if res.Failed == 0 {
				m.notify(fmt.Sprintf("已迁移 %d 条解析记录", res.Created), "success", "")
			} else {
				m.notify(fmt.Sprintf("已迁移 %d 条，%d 条失败", res.Created, res.Failed), "error", "")
			}
		}
		if m.ctx == nil {
			res, err := m.app.ExecuteRecordMigration(req)
			finish(res, err)
			return
		}
		ctx := m.ctx
		go func() {
			res, err := m.app.ExecuteRecordMigration(req)
			ctx.Post(func() { finish(res, err) })
		}()
	}

	desc := "源：" + providerDisplayName(zone.Provider, metaByKey) + " · " + nonEmpty(zone.AccountName, zone.AccountID) + " · " + zone.Name
	panel.Label("迁移解析记录").Style(dialogPanelStyle, s.Width(760), s.Gap(12))
	ui.Text("迁移解析记录").Style(dialogTitleStyle)
	ui.Text(desc).Style(smallText)
	ui.Text("只把选中的解析记录复制到目标域名，不修改 NS，也不删除源记录。请先在域名注册商面板完成 NS 切换。").Style(smallText)
	ui.Show(func() bool { return errMsg.Get() != "" }, func() {
		ui.Column().Style(errorBannerStyle).Children(func() {
			ui.Text("无法迁移解析记录").Style(s.FontWeight(s.Semibold))
			ui.Text(func() string { return errMsg.Get() })
		})
	})

	if len(targets) == 0 {
		ui.Column().Style(infoBannerStyle).Children(func() {
			ui.Text("没有可用的目标域名").Style(s.FontWeight(s.Semibold))
			ui.Text("请先在目标厂商添加同一域名，并在账号中刷新域名列表后再试。")
		})
	} else {
		ui.Row().Style(s.Width(s.Fill), s.Gap(12), s.Align(s.Start)).Children(func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
				ui.Field("目标厂商与域名", func() {
					ui.SelectNamed(targetKey, targetKeys, func(k string) string {
						if t := migrationTargetByKey(targets, k); t != nil {
							return migrationTargetLabel(*t, metaByKey)
						}
						return k
					}).Label("目标厂商与域名").Disabled(func() bool { return loading.Get() || executing.Get() }).Style(s.Width(s.Fill))
				})
			})
			ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
				ui.Field("目标已有同名同类型记录时", func() {
					ui.SelectNamed(strategy, []string{"append", "skip_existing"}, func(v string) string {
						if v == "skip_existing" {
							return "跳过目标已有同名同类型记录"
						}
						return "追加同主机记录（推荐）"
					}).Label("目标已有同名同类型记录时").Disabled(func() bool { return loading.Get() || executing.Get() }).Style(s.Width(s.Fill))
				})
			})
		})
		ui.Show(func() bool {
			t := migrationTargetByKey(targets, targetKey.Get())
			return t != nil && strings.EqualFold(t.AccessType, "CNAME")
		}, func() {
			ui.Text("目标域名为 CNAME 接入，权威 NS 在其他厂商；迁移只写入该平台记录，不会修改 NS。").Style(smallText)
		})
		ui.Show(func() bool { return loading.Get() && result.Get() == nil }, func() {
			ui.Text("正在生成迁移预览...").Style(smallText)
		})

		// 预览列表
		ui.Show(func() bool { return plan.Get() != nil && result.Get() == nil }, func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
				ui.Row().Style(rowGap8).Children(func() {
					selectAllCheckbox(
						func() bool { return allSelected.Get() },
						func() bool { return someSelected.Get() },
						func() bool { return len(creatableRows.Get()) == 0 || executing.Get() },
						"全选可迁移记录",
						func(checked bool) {
							selectedIDs.Clear()
							if checked {
								for _, row := range creatableRows.Peek() {
									selectedIDs.Add(row.Key)
								}
							}
						},
					)
					ui.Text(func() string {
						p := plan.Get()
						total := 0
						if p != nil {
							total = p.Summary.Total
							if total == 0 {
								total = len(p.Items)
							}
						}
						return fmt.Sprintf("已选 %d / 可迁移 %d 条（共 %d 条）", selectedCount.Get(), len(creatableRows.Get()), total)
					}).Style(smallText)
				})
				planCols := []ui.TableColumn{
					{Title: "", Width: 36, Fixed: true},
					{Title: "类型", Width: 64},
					{Title: "主机记录", Width: 130},
					{Title: "记录值", Width: 250},
					{Title: "状态与说明", Width: 230},
				}
				ui.Table(planRows, func(row migrationRow) string { return row.Key }, planCols, func(row migrationRow, col int) {
					rec := row.Item.SourceRecord
					switch col {
					case 0:
						if row.Item.CanMigrate {
							tableCheckbox(selectedIDs, row.Key, fmt.Sprintf("选择 %s %s 记录", rec.Name, rec.Type))
						} else {
							ui.Box().Style(s.Width(16), s.Height(16))
						}
					case 1:
						Badge(strings.ToUpper(rec.Type), "secondary")
					case 2:
						name := rec.Name
						if name == "" {
							name = "@"
						}
						ui.Text(name).Style(monoText, s.SingleLine(true), s.MinWidth(0)).Tooltip(name)
					case 3:
						ui.Text(rec.Content).Style(monoText, s.SingleLine(true), s.MinWidth(0)).Tooltip(rec.Content)
					case 4:
						label, variant := migrationActionInfo(row.Item.Action)
						ui.Row().Style(rowGap6, s.MinWidth(0)).Children(func() {
							Badge(label, variant)
							if row.Item.Reason != "" {
								ui.Text(row.Item.Reason).Style(mutedText, s.SingleLine(true), s.MinWidth(0)).Tooltip(row.Item.Reason)
							}
						})
					}
				}).RowHeight(32).Label("迁移预览列表").Style(s.Width(s.Fill), s.Height(250), s.MinHeight(0))
			})
		})

		// 迁移结果
		ui.Show(func() bool { return result.Get() != nil }, func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
				ui.Dynamic(func() {
					res := result.Get()
					if res == nil {
						return
					}
					ui.Row().Style(rowGap8).Children(func() {
						Badge(fmt.Sprintf("已创建 %d", res.Created), "success")
						Badge(fmt.Sprintf("跳过 %d", res.Skipped), "secondary")
						if res.Failed > 0 {
							Badge(fmt.Sprintf("失败 %d", res.Failed), "error")
						}
					})
				})
				resultCols := []ui.TableColumn{
					{Title: "类型", Width: 64},
					{Title: "主机记录", Width: 130},
					{Title: "记录值", Width: 250},
					{Title: "迁移结果", Width: 270},
				}
				ui.Table(resultRows, func(row migrationResultRow) string { return row.Key }, resultCols, func(row migrationResultRow, col int) {
					item := row.Item
					switch col {
					case 0:
						Badge(strings.ToUpper(item.Type), "secondary")
					case 1:
						name := item.Name
						if name == "" {
							name = "@"
						}
						ui.Text(name).Style(monoText, s.SingleLine(true), s.MinWidth(0)).Tooltip(name)
					case 2:
						ui.Text(item.Content).Style(monoText, s.SingleLine(true), s.MinWidth(0)).Tooltip(item.Content)
					case 3:
						label, variant := migrationActionInfo(item.Action)
						ui.Row().Style(rowGap6, s.MinWidth(0)).Children(func() {
							Badge(label, variant)
							if item.Message != "" {
								ui.Text(item.Message).Style(mutedText, s.SingleLine(true), s.MinWidth(0)).Tooltip(item.Message)
							}
						})
					}
				}).RowHeight(32).Label("迁移结果列表").Style(s.Width(s.Fill), s.Height(230), s.MinHeight(0))
			})
		})
	}

	ui.Row().Style(dialogActions).Children(func() {
		ui.Show(func() bool { return result.Get() == nil }, func() {
			ui.Button("取消").Disabled(func() bool { return loading.Get() || executing.Get() }).OnClick(func() {
				if !loading.Peek() && !executing.Peek() {
					m.migrateOpen.Set(false)
				}
			})
			ui.PrimaryButton("开始迁移").Disabled(func() bool {
				target := migrationTargetByKey(targets, targetKey.Get())
				return target == nil || loading.Get() || executing.Get() || plan.Get() == nil || selectedCount.Get() == 0
			}).OnClick(runExecute)
		}, func() {
			ui.PrimaryButton("完成").OnClick(func() { m.migrateOpen.Set(false) })
		})
	})
}
