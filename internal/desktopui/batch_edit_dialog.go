package desktopui

import (
	"strconv"
	"strings"

	"anyzone/internal/provider"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func cloneRecord(r provider.Record) provider.Record {
	out := r
	if r.Proxied != nil {
		v := *r.Proxied
		out.Proxied = &v
	}
	return out
}

// OpenBatchEdit 打开批量修改对话框。
func (m *Model) OpenBatchEdit() {
	m.touch()
	m.batchEditOpen.Set(true)
}

func proxiedLabel(v string) string {
	switch v {
	case "true":
		return "开启代理"
	case "false":
		return "关闭代理"
	default:
		return "保持不变"
	}
}

func (m *Model) batchEditDialogView(panel ui.Element) {
	zone := m.selectedZonePeek()
	if zone == nil {
		panel.Label("批量修改解析记录").Style(dialogPanelStyle)
		ui.Text("请先选择域名").Style(bodyText)
		ui.Row().Style(dialogActions).Children(func() {
			actionButton("取消").OnClick(func() { m.batchEditOpen.Set(false) })
		})
		return
	}
	meta, hasMeta := m.metaForPeek(zone.Provider)
	lines := m.lines.Peek()
	records := m.selectedRecordsPeek()
	supportsLines := hasMeta && meta.SupportsLines && len(lines) > 0
	supportsProxied := hasMeta && meta.SupportsProxied

	content := ui.NewSignal("")
	ttl := ui.NewSignal("")
	priority := ui.NewSignal("")
	comment := ui.NewSignal("")
	line := ui.NewSignal("")
	proxied := ui.NewSignal("keep")
	errMsg := ui.NewSignal("")
	saving := ui.NewSignal(false)

	runSubmit := func() {
		if saving.Peek() || len(records) == 0 {
			return
		}
		contentVal := strings.TrimSpace(content.Peek())
		commentVal := strings.TrimSpace(comment.Peek())
		ttlRaw := strings.TrimSpace(ttl.Peek())
		priorityRaw := strings.TrimSpace(priority.Peek())
		lineVal := ""
		if supportsLines {
			lineVal = line.Peek()
		}
		proxiedVal := "keep"
		if supportsProxied {
			proxiedVal = proxied.Peek()
		}
		ttlVal := 0
		hasTTL := false
		if ttlRaw != "" {
			n, err := strconv.Atoi(ttlRaw)
			if err != nil || n < 1 {
				errMsg.Set("TTL 必须为大于 0 的整数")
				return
			}
			ttlVal = n
			hasTTL = true
		}
		priorityVal := 0
		hasPriority := false
		if priorityRaw != "" {
			n, err := strconv.Atoi(priorityRaw)
			if err != nil || n < 0 || n > 65535 {
				errMsg.Set("优先级必须为 0~65535 的整数")
				return
			}
			priorityVal = n
			hasPriority = true
		}
		hasChange := contentVal != "" || hasTTL || hasPriority || commentVal != "" || lineVal != "" || (supportsProxied && proxiedVal != "keep")
		if !hasChange {
			errMsg.Set("至少填写一个需要修改的字段")
			return
		}
		lineLabel := lineVal
		if lineVal != "" {
			if node := findLine(normalizeLineTree(lines), lineVal); node != nil {
				lineLabel = node.FullName
				if lineLabel == "" {
					lineLabel = node.Name
				}
			}
		}
		updates := make([]provider.Record, 0, len(records))
		for _, rec := range records {
			next := cloneRecord(rec)
			if contentVal != "" {
				next.Content = contentVal
			}
			if hasTTL {
				next.TTL = ttlVal
			}
			if commentVal != "" {
				next.Comment = commentVal
			}
			typ := strings.ToUpper(rec.Type)
			if hasPriority && (typ == "MX" || typ == "SRV") {
				next.Priority = priorityVal
			}
			if lineVal != "" {
				next.Line = lineVal
				next.LineName = lineLabel
			}
			if supportsProxied && proxiedVal != "keep" && (typ == "A" || typ == "AAAA" || typ == "CNAME") {
				v := proxiedVal == "true"
				next.Proxied = &v
			}
			updates = append(updates, next)
		}
		errMsg.Set("")
		saving.Set(true)
		m.batchUpdate(updates, func(ok bool) {
			saving.Set(false)
			if ok {
				m.batchEditOpen.Set(false)
			}
		})
	}

	desc := "域名：" + zone.Name
	if hasMeta && meta.Name != "" {
		desc += " · " + meta.Name
	}
	panel.Label("批量修改解析记录").Style(dialogPanelStyle, s.Width(560), s.Gap(12))
	ui.Text("批量修改解析记录").Style(dialogTitleStyle)
	ui.Text(desc).Style(smallText)
	ui.Text("已选择当前筛选结果中的 " + strconv.Itoa(len(records)) + " 条记录；留空的字段保持不变。代理状态与优先级仅作用于适用记录类型。").Style(smallText)
	ui.Show(func() bool { return errMsg.Get() != "" }, func() {
		ui.Column().Style(errorBannerStyle).Children(func() {
			ui.Text("无法批量修改").Style(s.FontWeight(s.Semibold))
			ui.Text(func() string { return errMsg.Get() })
		})
	})
	ui.ScrollView().Style(s.Width(s.Fill), s.MaxHeight(400), s.MinHeight(0)).Children(func() {
		ui.Column().Style(colGap12, s.Width(s.Fill)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Gap(12), s.Align(s.Start)).Children(func() {
				ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
					ui.Field("记录值", func() {
						ui.TextInput(content).Placeholder("留空保持不变").Label("记录值").Style(inputStyle)
					})
				})
				ui.Column().Style(s.Width(180), s.NoShrink(true)).Children(func() {
					ui.Field("TTL（秒，1 表示自动）", func() {
						ui.TextInput(ttl).Placeholder("留空保持不变").Label("TTL（秒，1 表示自动）").Style(inputStyle)
					})
				})
			})
			ui.Row().Style(s.Width(s.Fill), s.Gap(12), s.Align(s.Start)).Children(func() {
				ui.Column().Style(s.Width(180), s.NoShrink(true)).Children(func() {
					ui.Field("优先级（MX / SRV）", func() {
						ui.TextInput(priority).Placeholder("留空保持不变").Label("优先级（MX / SRV）").Style(inputStyle)
					})
				})
				ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
					ui.Field("备注说明", func() {
						ui.TextInput(comment).Placeholder("留空保持不变").Label("备注说明").Style(inputStyle)
					})
				})
			})
			if supportsLines || supportsProxied {
				ui.Row().Style(s.Width(s.Fill), s.Gap(12), s.Align(s.Start)).Children(func() {
					if supportsLines {
						ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
							ui.Field("解析线路", func() {
								lineTreeSelectWith(lines, line, "保持不变", s.Fill, "解析线路", "保持不变")
							})
						})
					}
					if supportsProxied {
						ui.Column().Style(s.Width(180), s.NoShrink(true)).Children(func() {
							ui.Field("代理状态", func() {
								actionSelect(proxied, []string{"keep", "true", "false"}, proxiedLabel).Label("代理状态").Style(s.Width(s.Fill))
							})
						})
					}
				})
			}
		})
	})
	ui.Row().Style(dialogActions).Children(func() {
		actionButton("取消").Disabled(saving).OnClick(func() {
			if !saving.Peek() {
				m.batchEditOpen.Set(false)
			}
		})
		primaryButton("批量修改").Disabled(func() bool { return saving.Get() || len(records) == 0 }).OnClick(runSubmit)
	})
}
