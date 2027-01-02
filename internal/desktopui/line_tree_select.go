package desktopui

import (
	"fmt"
	"strings"

	"anyzone/internal/provider"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type lineNode struct {
	ID       string
	Key      string
	Name     string
	FullName string
	Children []*lineNode
}

func normalizeLineTree(nodes []provider.LineInfo) []*lineNode {
	out := make([]*lineNode, 0, len(nodes))
	for idx, raw := range nodes {
		name := raw.Name
		if name == "" {
			name = raw.FullName
		}
		if name == "" {
			name = raw.ID
		}
		key := raw.Key
		if key == "" {
			key = raw.ID
		}
		if key == "" {
			key = fmt.Sprintf("%s#%d", name, idx)
		}
		full := raw.FullName
		if full == "" {
			full = name
		}
		out = append(out, &lineNode{
			ID:       raw.ID,
			Key:      key,
			Name:     name,
			FullName: full,
			Children: normalizeLineTree(raw.Children),
		})
	}
	return out
}

func findLinePath(nodes []*lineNode, id string) []*lineNode {
	if id == "" {
		return nil
	}
	for _, node := range nodes {
		if node.ID != "" && node.ID == id {
			return []*lineNode{node}
		}
		if len(node.Children) > 0 {
			if path := findLinePath(node.Children, id); len(path) > 0 {
				return append([]*lineNode{node}, path...)
			}
		}
	}
	return nil
}

func findLine(nodes []*lineNode, id string) *lineNode {
	path := findLinePath(nodes, id)
	if len(path) == 0 {
		return nil
	}
	return path[len(path)-1]
}

func linePathLabel(path []*lineNode) string {
	parts := make([]string, 0, len(path))
	for _, node := range path {
		if node.Name != "" {
			parts = append(parts, node.Name)
		}
	}
	return strings.Join(parts, " / ")
}

func filterLineTree(nodes []*lineNode, query string) []*lineNode {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return nodes
	}
	out := make([]*lineNode, 0, len(nodes))
	for _, node := range nodes {
		selfMatch := false
		for _, v := range []string{node.Name, node.FullName, node.ID, node.Key} {
			if v != "" && strings.Contains(strings.ToLower(v), q) {
				selfMatch = true
				break
			}
		}
		if selfMatch {
			out = append(out, node)
			continue
		}
		children := filterLineTree(node.Children, query)
		if len(children) > 0 {
			clone := *node
			clone.Children = children
			out = append(out, &clone)
		}
	}
	return out
}

func firstLineID(nodes []*lineNode) string {
	for _, node := range nodes {
		if node.ID != "" {
			lower := strings.ToLower(node.Name + " " + node.ID)
			if strings.Contains(lower, "默认") || strings.Contains(lower, "default") {
				return node.ID
			}
		}
	}
	var walk func([]*lineNode) string
	walk = func(list []*lineNode) string {
		for _, node := range list {
			if node.ID != "" {
				return node.ID
			}
			if id := walk(node.Children); id != "" {
				return id
			}
		}
		return ""
	}
	return walk(nodes)
}

func collectExpandableKeys(nodes []*lineNode, out map[string]bool) {
	for _, node := range nodes {
		if len(node.Children) > 0 {
			out[node.Key] = true
			collectExpandableKeys(node.Children, out)
		}
	}
}

func lineMatches(record provider.Record, selectedID string, lines []provider.LineInfo) bool {
	if selectedID == "" {
		return true
	}
	if record.Line == selectedID {
		return true
	}
	tree := normalizeLineTree(lines)
	node := findLine(tree, selectedID)
	if node == nil {
		return false
	}
	wanted := map[string]bool{}
	var collect func(n *lineNode)
	collect = func(n *lineNode) {
		for _, v := range []string{n.ID, n.Key, n.Name, n.FullName} {
			if v != "" {
				wanted[v] = true
			}
		}
		for _, child := range n.Children {
			collect(child)
		}
	}
	collect(node)
	for _, name := range []string{record.LineName, record.Line} {
		if name != "" && wanted[name] {
			return true
		}
	}
	return false
}

func lineTreeSelect(lines []provider.LineInfo, value *ui.Signal[string], emptyLabel string, width s.Length) {
	lineTreeSelectWith(lines, value, emptyLabel, width, "选择解析线路", "请选择线路")
}

func lineTreeSelectWith(lines []provider.LineInfo, value *ui.Signal[string], emptyLabel string, width s.Length, ariaLabel, placeholder string) {
	open := ui.NewSignal(false)
	tree := normalizeLineTree(lines)

	selectedLabel := func() string {
		v := value.Get()
		if v == "" {
			if emptyLabel != "" {
				return emptyLabel
			}
			return placeholder
		}
		if path := findLinePath(tree, v); len(path) > 0 {
			return linePathLabel(path)
		}
		return v
	}

	var trigger ui.Element
	trigger = ui.ButtonBase().
		Label(ariaLabel).
		Style(lineTreeTriggerStyle, s.Width(width)).
		OnClick(func() {
			open.Set(!open.Peek())
		}).
		Children(func() {
			ui.Text(selectedLabel).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.TextAlign(s.Start), s.FontSize(13))
			iconElement("chevron-down", svgChevronDown, 14)
		})

	ui.Popover(trigger, open, func(panel ui.Element) {
		panel.Style(s.Width(320), s.MaxWidth(s.Percent(92)), s.Padding(10), s.Gap(8), s.Radius(10),
			s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Shadow(panelShadow))
		query := ui.NewSignal("")
		initialExpanded := map[string]bool{}
		if path := findLinePath(tree, value.Peek()); len(path) > 1 {
			for _, n := range path[:len(path)-1] {
				initialExpanded[n.Key] = true
			}
		}
		initialKeys := make([]string, 0, len(initialExpanded))
		for k := range initialExpanded {
			initialKeys = append(initialKeys, k)
		}
		expanded := ui.NewSet(initialKeys...)
		filtered := ui.NewMemoFunc(func() []*lineNode {
			return filterLineTree(tree, query.Get())
		}, func(a, b []*lineNode) bool {
			if len(a) != len(b) {
				return false
			}
			for i := range a {
				if a[i] != b[i] {
					return false
				}
			}
			return true
		})

		choose := func(id string) {
			value.Set(id)
			open.Set(false)
			ui.Flush()
			trigger.Focus()
		}

		ui.Watch(query.Get, func(q, _ string) {
			if strings.TrimSpace(q) != "" {
				keys := map[string]bool{}
				collectExpandableKeys(filtered.Peek(), keys)
				list := make([]string, 0, len(keys))
				for k := range keys {
					list = append(list, k)
				}
				expanded.Replace(list...)
			} else {
				list := make([]string, 0, len(initialExpanded))
				for k := range initialExpanded {
					list = append(list, k)
				}
				expanded.Replace(list...)
			}
		})

		ui.TextInput(query).
			Placeholder("搜索线路...").
			OnSubmit(func() {
				nodes := filtered.Peek()
				var firstLeaf, firstAny *lineNode
				var walk func([]*lineNode)
				walk = func(list []*lineNode) {
					for _, n := range list {
						if firstLeaf != nil {
							return
						}
						if n.ID != "" {
							if firstAny == nil {
								firstAny = n
							}
							if len(n.Children) == 0 {
								firstLeaf = n
								return
							}
						}
						walk(n.Children)
					}
				}
				walk(nodes)
				if firstLeaf != nil {
					choose(firstLeaf.ID)
				} else if firstAny != nil {
					choose(firstAny.ID)
				}
			}).
			Label("搜索线路").
			AutoFocus().
			Style(s.Width(s.Fill), s.MinWidth(0))

		if emptyLabel != "" {
			ui.Show(func() bool { return strings.TrimSpace(query.Get()) == "" }, func() {
				ui.ButtonBase().
					Label(emptyLabel).
					Style(lineTreeOptionStyle, s.When(func() bool { return value.Get() == "" }, lineTreeOptionSelected)).
					OnClick(func() { choose("") }).
					Children(func() {
						ui.Text(emptyLabel).Style(s.Grow(1), s.SingleLine(true))
						ui.Show(func() bool { return value.Get() == "" }, func() {
							iconElement("check", svgCheck, 13)
						})
					})
			})
		}

		ui.Tree(filtered,
			func(n *lineNode) string { return n.Key },
			func(n *lineNode) []*lineNode { return n.Children },
			func(n *lineNode, r ui.TreeRow) {
				r.Element().Style(s.Cursor(s.CursorPointer)).OnClick(func() {
					if n.ID != "" {
						choose(n.ID)
					} else if r.HasChildren() {
						r.Toggle()
					}
				})
				ui.Row().Style(
					lineTreeOptionStyle,
					s.When(func() bool { return n.ID != "" && value.Get() == n.ID }, lineTreeOptionSelected),
				).Children(func() {
					ui.Text(n.Name).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true)).Tooltip(nonEmpty(n.FullName, n.Name))
					if n.ID != "" {
						ui.Show(func() bool { return value.Get() == n.ID }, func() {
							iconElement("check", svgCheck, 13)
						})
					}
				})
			},
		).
			Expanded(expanded).
			RowHeight(30).
			Overscan(4).
			Label("解析线路").
			RowLabel(func(n *lineNode) string { return n.Name }).
			Style(s.Width(s.Fill), s.Height(280), s.MinHeight(0))
	}, ui.Placement{Side: ui.SideBottom, Align: s.Start, Offset: 6})
}
