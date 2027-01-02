package desktopui

import (
	"sort"
	"strconv"
	"strings"

	"anyzone/internal/provider"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// OpenRecordDialog 打开新增（recordID 为空）或编辑解析记录对话框。
func (m *Model) OpenRecordDialog(recordID string) {
	m.touch()
	m.recordDialog.Set(&recordDialogState{RecordID: recordID})
}

func recordDialogTypeOptions(meta provider.ProviderMeta, hasMeta bool, records []provider.Record, editingType string) []string {
	seen := map[string]bool{}
	if hasMeta {
		for _, t := range meta.RecordTypes {
			if v := strings.ToUpper(strings.TrimSpace(t)); v != "" {
				seen[v] = true
			}
		}
	}
	for _, r := range records {
		if v := strings.ToUpper(strings.TrimSpace(r.Type)); v != "" {
			seen[v] = true
		}
	}
	if v := strings.ToUpper(strings.TrimSpace(editingType)); v != "" {
		seen[v] = true
	}
	out := make([]string, 0, len(seen))
	for t := range seen {
		out = append(out, t)
	}
	rank := func(t string) int {
		for i, v := range recordTypeOrder {
			if v == t {
				return i
			}
		}
		return 999
	}
	sort.SliceStable(out, func(i, j int) bool {
		ri, rj := rank(out[i]), rank(out[j])
		if ri != rj {
			return ri < rj
		}
		return out[i] < out[j]
	})
	return out
}

func augmentLineTreeForRecord(lines []provider.LineInfo, editing bool, rec provider.Record) []provider.LineInfo {
	if !editing {
		return lines
	}
	selected := rec.Line
	if selected == "" {
		selected = rec.LineName
	}
	if selected == "" {
		return lines
	}
	tree := normalizeLineTree(lines)
	if findLine(tree, selected) != nil {
		return lines
	}
	name := rec.LineName
	if name == "" {
		name = selected
	}
	return append(append([]provider.LineInfo(nil), lines...), provider.LineInfo{ID: selected, Key: selected, Name: name, FullName: name})
}

func (m *Model) recordDialogView(st *recordDialogState, panel ui.Element) {
	zone := m.selectedZonePeek()
	if zone == nil {
		panel.Label("解析记录").Style(dialogPanelStyle)
		ui.Text("请先选择域名").Style(bodyText)
		ui.Row().Style(dialogActions).Children(func() {
			actionButton("关闭").OnClick(func() { m.recordDialog.Set(nil) })
		})
		return
	}
	meta, hasMeta := m.metaForPeek(zone.Provider)
	editing := false
	var rec provider.Record
	if st.RecordID != "" {
		if r, ok := m.recordByKeyPeek(st.RecordID); ok {
			rec = r
			editing = true
		}
	}
	lines := augmentLineTreeForRecord(m.lines.Peek(), editing, rec)
	typeOptions := recordDialogTypeOptions(meta, hasMeta, m.records.Peek(), rec.Type)

	initType := "A"
	if editing {
		initType = strings.ToUpper(rec.Type)
	} else if hasMeta {
		foundA := false
		for _, t := range meta.RecordTypes {
			if strings.EqualFold(t, "A") {
				foundA = true
				break
			}
		}
		if !foundA && len(typeOptions) > 0 {
			initType = typeOptions[0]
		}
	}
	if initType == "" && len(typeOptions) > 0 {
		initType = typeOptions[0]
	}
	initName := ""
	initContent := ""
	initTTL := "600"
	initPriority := "10"
	initComment := ""
	initLine := ""
	initProxied := false
	if editing {
		initName = rec.Name
		initContent = rec.Content
		if rec.TTL > 0 {
			initTTL = strconv.Itoa(rec.TTL)
		}
		initPriority = strconv.Itoa(rec.Priority)
		initComment = rec.Comment
		initLine = rec.Line
		if initLine == "" {
			initLine = rec.LineName
		}
		if rec.Proxied != nil {
			initProxied = *rec.Proxied
		}
	} else {
		initLine = firstLineID(normalizeLineTree(lines))
	}

	typeSig := ui.NewSignal(initType)
	nameSig := ui.NewSignal(initName)
	contentSig := ui.NewSignal(initContent)
	ttlSig := ui.NewSignal(initTTL)
	prioritySig := ui.NewSignal(initPriority)
	commentSig := ui.NewSignal(initComment)
	lineSig := ui.NewSignal(initLine)
	proxiedSig := ui.NewSignal(initProxied)
	errMsg := ui.NewSignal("")
	saving := ui.NewSignal(false)

	showPriority := func() bool {
		t := strings.ToUpper(typeSig.Get())
		return t == "MX" || t == "SRV"
	}
	showProxied := func() bool {
		if !hasMeta || !meta.SupportsProxied {
			return false
		}
		t := strings.ToUpper(typeSig.Get())
		return t == "A" || t == "AAAA" || t == "CNAME"
	}
	showLine := hasMeta && meta.SupportsLines && len(lines) > 0

	runSave := func() {
		if saving.Peek() {
			return
		}
		name := strings.TrimSpace(nameSig.Peek())
		content := strings.TrimSpace(contentSig.Peek())
		if name == "" || content == "" {
			errMsg.Set("主机记录和记录值不能为空")
			return
		}
		ttl, err := strconv.Atoi(strings.TrimSpace(ttlSig.Peek()))
		if err != nil || ttl < 1 {
			errMsg.Set("TTL 必须为大于 0 的整数")
			return
		}
		priority := 0
		if showPriority() {
			priority, err = strconv.Atoi(strings.TrimSpace(prioritySig.Peek()))
			if err != nil || priority < 0 || priority > 65535 {
				errMsg.Set("优先级必须为 0~65535 的整数")
				return
			}
		}
		payload := provider.Record{
			Type:     strings.ToUpper(typeSig.Peek()),
			Name:     name,
			Content:  content,
			TTL:      ttl,
			Priority: priority,
			Comment:  strings.TrimSpace(commentSig.Peek()),
		}
		if editing {
			payload.ID = rec.ID
		}
		if showLine {
			payload.Line = lineSig.Peek()
			if node := findLine(normalizeLineTree(lines), payload.Line); node != nil {
				payload.LineName = node.Name
			}
		}
		if showProxied() {
			v := proxiedSig.Peek()
			payload.Proxied = &v
		}
		errMsg.Set("")
		saving.Set(true)
		finish := func(err error) {
			saving.Set(false)
			if err != nil {
				errMsg.Set(err.Error())
				return
			}
			if editing {
				m.notify("记录修改成功", "success", "")
			} else {
				m.notify("记录新增成功", "success", "")
			}
			m.recordDialog.Set(nil)
			m.RefreshRecords()
		}
		if m.ctx == nil {
			if editing {
				_, err = m.app.UpdateRecord(zone.AccountID, zone.ID, zone.Name, payload)
			} else {
				_, err = m.app.CreateRecord(zone.AccountID, zone.ID, zone.Name, payload)
			}
			finish(err)
			return
		}
		ctx := m.ctx
		go func() {
			var opErr error
			if editing {
				_, opErr = m.app.UpdateRecord(zone.AccountID, zone.ID, zone.Name, payload)
			} else {
				_, opErr = m.app.CreateRecord(zone.AccountID, zone.ID, zone.Name, payload)
			}
			ctx.Post(func() { finish(opErr) })
		}()
	}

	title := "新增解析记录"
	if editing {
		title = "编辑解析记录"
	}
	desc := "域名：" + zone.Name
	if hasMeta && meta.Name != "" {
		desc += " · " + meta.Name
	}
	panel.Label(title).Style(dialogPanelStyle, s.Width(560), s.Gap(12))
	ui.Text(title).Style(dialogTitleStyle)
	ui.Text(desc).Style(smallText)
	ui.Show(func() bool { return errMsg.Get() != "" }, func() {
		ui.Column().Style(errorBannerStyle).Children(func() {
			ui.Text("无法保存记录").Style(s.FontWeight(s.Semibold))
			ui.Text(func() string { return errMsg.Get() })
		})
	})
	ui.ScrollView().Style(s.Width(s.Fill), s.MaxHeight(430), s.MinHeight(0)).Children(func() {
		ui.Column().Style(colGap12, s.Width(s.Fill)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Gap(12), s.Align(s.Start)).Children(func() {
				ui.Column().Style(s.Width(150), s.NoShrink(true)).Children(func() {
					ui.Field("记录类型", func() {
						actionSelect(typeSig, typeOptions, func(v string) string { return v }).Label("记录类型").Style(s.Width(s.Fill))
					})
				})
				ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
					ui.Field("主机记录", func() {
						ui.TextInput(nameSig).Placeholder("@ 或 www").Label("主机记录").AutoFocus().Style(inputStyle)
					})
				})
			})
			ui.Field("记录值", func() {
				ui.TextInput(contentSig).Placeholder("例如 1.2.3.4 或 target.example.com").Label("记录值").Style(inputStyle)
			})
			if showLine {
				ui.Field("解析线路", func() {
					lineTreeSelectWith(lines, lineSig, "", s.Fill, "解析线路", "搜索或选择线路")
				})
			}
			ui.Row().Style(s.Width(s.Fill), s.Gap(12), s.Align(s.Start)).Children(func() {
				ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
					ui.Field("TTL（秒，1 表示自动）", func() {
						ui.TextInput(ttlSig).Placeholder("600").Label("TTL（秒，1 表示自动）").Style(inputStyle)
					})
				})
				ui.Show(showPriority, func() {
					ui.Column().Style(s.Width(130), s.NoShrink(true)).Children(func() {
						ui.Field("优先级", func() {
							ui.TextInput(prioritySig).Placeholder("10").Label("优先级").Style(inputStyle)
						})
					})
				})
			})
			ui.Show(showProxied, func() {
				actionCheckbox(proxiedSig, "开启 Cloudflare 代理加速（CDN Proxy）")
			})
			ui.Field("备注说明", func() {
				ui.TextInput(commentSig).Placeholder("可选").Label("备注说明").Style(inputStyle)
			})
		})
	})
	ui.Row().Style(dialogActions).Children(func() {
		actionButton("取消").Disabled(saving).OnClick(func() {
			if !saving.Peek() {
				m.recordDialog.Set(nil)
			}
		})
		saveLabel := "保存记录"
		if editing {
			saveLabel = "保存修改"
		}
		primaryButton(saveLabel).Disabled(saving).OnClick(runSave)
	})
}
