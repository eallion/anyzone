package desktopui

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (m *Model) confirmDialogView(st *confirmState, panel ui.Element) {
	panel.Label(st.Title).Style(dialogPanelStyle, s.Width(460), s.Gap(14))
	ui.Text(st.Title).Style(dialogTitleStyle)
	ui.Text(st.Message).Style(s.Of(s.FontSize(13), s.TextColor(s.Palette.TextMuted), s.LineHeight(1.6)))
	ui.Row().Style(dialogActions).Children(func() {
		cancel := actionButton("取消").OnClick(func() { m.confirmState.Set(nil) })
		ok := actionButton(st.OKLabel).OnClick(func() {
			m.confirmState.Set(nil)
			if st.OnConfirm != nil {
				st.OnConfirm()
			}
		})
		if st.Variant == "destructive" {
			ok.Style(s.Of(
				s.Background(s.Palette.Danger), s.TextColor(s.Palette.AccentText),
				s.BorderColor(s.Palette.Danger),
				s.Hover(s.Opacity(0.9)),
			))
			cancel.Focus()
		} else {
			ok.Style(s.Of(
				s.Background(s.Palette.Accent), s.TextColor(s.Palette.AccentText),
				s.BorderColor(s.Palette.Accent),
				s.Hover(s.Background(s.Palette.AccentHover)),
			))
			ok.Focus()
		}
	})
}
