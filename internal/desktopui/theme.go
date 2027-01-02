package desktopui

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func lightTheme() *ui.Theme {
	t := *ui.LightTheme()
	t.Background = s.Hex("#f7f8fa")
	t.Surface = s.Hex("#ffffff")
	t.SurfaceHover = s.Hex("#f1f5f9")
	t.SurfacePressed = s.Hex("#e2e8f0")
	t.Border = s.Hex("#e2e8f0")
	t.Text = s.Hex("#0f172a")
	t.TextMuted = s.Hex("#64748b")
	t.Accent = s.Hex("#2563eb")
	t.AccentHover = s.Hex("#1d4ed8")
	t.AccentPressed = s.Hex("#1e40af")
	t.AccentText = s.Hex("#ffffff")
	t.Danger = s.Hex("#dc2626")
	t.Warning = s.Hex("#d97706")
	t.Success = s.Hex("#16a34a")
	t.Selection = s.Hex("#dbeafe")
	t.Focus = s.Hex("#2563eb")
	t.Scrollbar = s.Hex("#cbd5e1")
	t.BorderStrong = s.Hex("#94a3b8")
	t.Inverse = s.Hex("#0f172a")
	t.InverseText = s.Hex("#f8fafc")
	t.Radius = 6
	t.FontSize = 14
	t.Spacing = 4
	return &t
}

func darkTheme() *ui.Theme {
	t := *ui.DarkTheme()
	t.Background = s.Hex("#0f172a")
	t.Surface = s.Hex("#131c31")
	t.SurfaceHover = s.Hex("#1e293b")
	t.SurfacePressed = s.Hex("#334155")
	t.Border = s.Hex("#263449")
	t.Text = s.Hex("#f1f5f9")
	t.TextMuted = s.Hex("#94a3b8")
	t.Accent = s.Hex("#3b82f6")
	t.AccentHover = s.Hex("#60a5fa")
	t.AccentPressed = s.Hex("#2563eb")
	t.AccentText = s.Hex("#ffffff")
	t.Danger = s.Hex("#f87171")
	t.Warning = s.Hex("#fbbf24")
	t.Success = s.Hex("#4ade80")
	t.Selection = s.Hex("#1e3a8a")
	t.Focus = s.Hex("#60a5fa")
	t.Scrollbar = s.Hex("#334155")
	t.BorderStrong = s.Hex("#475569")
	t.Inverse = s.Hex("#f1f5f9")
	t.InverseText = s.Hex("#0f172a")
	t.Radius = 6
	t.FontSize = 14
	t.Spacing = 4
	return &t
}

// 语义色（亮暗成对），避免在绑定里手工拼接颜色。
var (
	badgeInfoBg            = s.LightDark(s.Hex("#dbeafe"), s.Hex("#1e3a8a"))
	badgeInfoFg            = s.LightDark(s.Hex("#1d4ed8"), s.Hex("#bfdbfe"))
	badgeSuccessBg         = s.LightDark(s.Hex("#dcfce7"), s.Hex("#14532d"))
	badgeSuccessFg         = s.LightDark(s.Hex("#15803d"), s.Hex("#86efac"))
	badgeWarningBg         = s.LightDark(s.Hex("#fef3c7"), s.Hex("#78350f"))
	badgeWarningFg         = s.LightDark(s.Hex("#b45309"), s.Hex("#fde68a"))
	badgeErrorBg           = s.LightDark(s.Hex("#fee2e2"), s.Hex("#7f1d1d"))
	badgeErrorFg           = s.LightDark(s.Hex("#b91c1c"), s.Hex("#fecaca"))
	badgeNeutralBg         = s.LightDark(s.Hex("#f1f5f9"), s.Hex("#1e293b"))
	badgeNeutralFg         = s.LightDark(s.Hex("#475569"), s.Hex("#cbd5e1"))
	selectedRowBg          = s.LightDark(s.Hex("#eff6ff"), s.Hex("#172554"))
	selectedBorder         = s.LightDark(s.Hex("#2563eb"), s.Hex("#60a5fa"))
	panelShadow            = s.BoxShadow{Y: 8, Blur: 28, Color: s.RGBA(15, 23, 42, 0.18)}
	toastShadow            = s.BoxShadow{Y: 4, Blur: 18, Color: s.RGBA(15, 23, 42, 0.16)}
	mutedText              = s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
	smallText              = s.Of(s.FontSize(13), s.TextColor(s.Palette.TextMuted))
	bodyText               = s.Of(s.FontSize(14), s.TextColor(s.Palette.Text))
	strongText             = s.Of(s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(s.Palette.Text))
	monoText               = s.Of(s.FontSize(13), s.TextColor(s.Palette.Text))
	pageStyle              = s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Palette.Background), s.TextColor(s.Palette.Text), s.FontSize(14))
	rowGap8                = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8))
	rowGap6                = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6))
	rowGap4                = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4))
	colGap8                = s.Of(s.Direction(s.Vertical), s.Gap(8))
	colGap12               = s.Of(s.Direction(s.Vertical), s.Gap(12))
	colGap16               = s.Of(s.Direction(s.Vertical), s.Gap(16))
	fillStyle              = s.Of(s.Width(s.Fill), s.Height(s.Fill))
	fillWidth              = s.Of(s.Width(s.Fill), s.MinWidth(0))
	interactiveCursorStyle = s.Of(
		s.Cursor(s.CursorPointer),
		s.Disabled(s.Cursor(s.CursorNotAllowed)),
	)
	selectTriggerStyle = s.Of(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(6),
		s.Padding(6, 14), s.Radius(6), s.MinWidth(140), s.NoShrink(true),
		s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
		s.Pressed(s.Background(s.Palette.SurfacePressed)),
		s.FocusVisible(s.BorderWidth(2), s.BorderColor(s.Palette.Focus)),
	)
	selectPanelStyle = s.Of(
		s.Direction(s.Vertical), s.Padding(4), s.Radius(8),
		s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
		s.Shadow(s.BoxShadow{Y: 6, Blur: 20, Color: s.RGBA(0, 0, 0, 0.16)}),
		s.Cursor(s.CursorPointer),
	)
	selectOptionStyle = s.Of(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8),
		s.Padding(4, 8), s.MinHeight(24), s.Radius(5),
		s.Cursor(s.CursorPointer),
		s.Focused(s.Background(s.Palette.MenuHighlight), s.TextColor(s.Palette.MenuHighlightText)),
	)
	iconButtonStyle = s.Of(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Center),
		s.Width(28), s.Height(28), s.Radius(6), s.Cursor(s.CursorPointer),
		s.Background(s.Transparent), s.TextColor(s.Palette.TextMuted),
		s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)),
		s.Disabled(s.Opacity(0.45), s.Cursor(s.CursorNotAllowed)),
		s.FocusVisible(s.BorderWidth(2), s.BorderColor(s.Palette.Focus)),
	)
	topBarStyle = s.Of(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween),
		s.Width(s.Fill), s.Height(56), s.PaddingX(18), s.Gap(16),
		s.Background(s.Palette.Surface), s.BorderWidth(0, 0, 1, 0), s.BorderColor(s.Palette.Border),
		s.NoShrink(true),
	)
	sidebarStyle = s.Of(
		s.Direction(s.Vertical), s.Height(s.Fill), s.MinWidth(0),
		s.Background(s.Palette.Surface), s.BorderWidth(0, 1, 0, 0), s.BorderColor(s.Palette.Border),
		s.NoShrink(true),
	)
	sidebarHeadStyle = s.Of(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween),
		s.Width(s.Fill), s.Padding(14, 12, 10, 12), s.Gap(6), s.MinWidth(0), s.NoShrink(true),
	)
	sidebarScrollStyle = s.Of(
		s.Direction(s.Vertical), s.Width(s.Fill), s.Grow(1), s.MinHeight(0),
		s.Padding(6, 8, 16, 8), s.Gap(4),
	)
	accountRowStyle = s.Of(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6),
		s.Width(s.Fill), s.Padding(8, 8, 8, 6), s.Radius(8), s.MinWidth(0),
		s.Cursor(s.CursorPointer), s.Background(s.Transparent),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
		s.FocusVisible(s.BorderWidth(2), s.BorderColor(s.Palette.Focus)),
	)
	accountActiveStyle = s.Of(s.Background(s.Palette.Selection))
	zoneRowStyle       = s.Of(
		s.Direction(s.Vertical), s.Width(s.Fill), s.Padding(8, 10), s.Gap(4), s.Radius(8),
		s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(s.Palette.Background),
		s.Cursor(s.CursorPointer), s.MinWidth(0),
		s.Hover(s.Background(s.Palette.SurfaceHover), s.BorderColor(s.Palette.BorderStrong)),
		s.FocusVisible(s.BorderWidth(2), s.BorderColor(s.Palette.Focus)),
	)
	zoneActiveStyle = s.Of(s.Background(selectedRowBg), s.BorderColor(selectedBorder))
	zoneMoreStyle   = s.Of(
		s.Width(s.Fill), s.Padding(6, 8), s.Radius(6), s.Cursor(s.CursorPointer),
		s.TextColor(s.Palette.Accent), s.FontSize(12), s.Align(s.Center),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
	)
	mainStyle = s.Of(
		s.Direction(s.Vertical), s.Grow(1), s.MinWidth(0), s.MinHeight(0), s.Height(s.Fill),
		s.Background(s.Palette.Background),
	)
	zoneHeaderStyle = s.Of(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween),
		s.Width(s.Fill), s.Padding(18, 22, 10, 22), s.Gap(12), s.NoShrink(true), s.MinWidth(0),
	)
	zoneTitleStyle = s.Of(s.FontSize(20), s.FontWeight(s.Bold), s.TextColor(s.Palette.Text), s.SingleLine(true), s.MinWidth(0))
	toolbarStyle   = s.Of(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Width(s.Fill),
		s.Padding(8, 22, 8, 22), s.Gap(8), s.NoShrink(true), s.MinWidth(0),
	)
	batchBarStyle = s.Of(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Width(s.Fill),
		s.Padding(6, 22, 8, 22), s.Gap(8), s.NoShrink(true), s.MinWidth(0),
	)
	tableWrapStyle = s.Of(
		s.Direction(s.Vertical), s.Grow(1), s.MinWidth(0), s.MinHeight(0),
		s.Padding(0, 22, 16, 22),
	)
	emptyStateStyle = s.Of(
		s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center),
		s.Gap(8), s.Padding(24),
	)
	fieldLabelStyle  = s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.FontWeight(s.Medium))
	inputStyle       = s.Of(s.Width(s.Fill), s.MinWidth(0))
	dialogPanelStyle = s.Of(
		s.Width(640), s.MaxWidth(s.Percent(94)), s.MaxHeight(s.Percent(90)),
		s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
		s.Radius(12), s.Padding(20), s.Gap(14), s.Shadow(panelShadow), s.MinWidth(0),
	)
	dialogTitleStyle = s.Of(s.FontSize(17), s.FontWeight(s.Bold), s.TextColor(s.Palette.Text))
	dialogBodyStyle  = s.Of(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.MinWidth(0))
	dialogActions    = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.End), s.Gap(8), s.NoShrink(true))
	errorBannerStyle = s.Of(
		s.Width(s.Fill), s.Padding(8, 10), s.Radius(6), s.Background(badgeErrorBg),
		s.TextColor(badgeErrorFg), s.FontSize(13), s.BorderWidth(1), s.BorderColor(s.Palette.Danger),
	)
	infoBannerStyle = s.Of(
		s.Width(s.Fill), s.Padding(8, 10), s.Radius(6), s.Background(badgeInfoBg),
		s.TextColor(badgeInfoFg), s.FontSize(13), s.BorderWidth(1), s.BorderColor(s.Palette.Accent),
	)
	settingsSectionStyle = s.Of(
		s.Width(s.Fill), s.Padding(14), s.Gap(10), s.Radius(8),
		s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(s.Palette.Background),
	)
	subCardStyle = s.Of(
		s.Width(s.Fill), s.Padding(12), s.Gap(8), s.Radius(6),
		s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(s.Palette.Surface),
	)
	toastCardStyle = s.Of(
		s.Width(340), s.MaxWidth(s.Percent(92)), s.Padding(12), s.Gap(6), s.Radius(10),
		s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
		s.Shadow(toastShadow), s.Cursor(s.CursorPointer),
	)
	checkboxBoxStyle = s.Of(
		s.Width(16), s.Height(16), s.Radius(4), s.Align(s.Center), s.Justify(s.Center),
		s.BorderWidth(1), s.BorderColor(s.Palette.BorderStrong), s.Background(s.Palette.Surface),
		s.Cursor(s.CursorPointer), s.NoShrink(true),
		s.FocusVisible(s.BorderWidth(2), s.BorderColor(s.Palette.Focus)),
		s.Disabled(s.Opacity(0.45), s.Cursor(s.CursorNotAllowed)),
	)
	checkboxCheckedStyle = s.Of(
		s.Background(s.Palette.Accent), s.BorderColor(s.Palette.Accent), s.TextColor(s.Palette.AccentText),
	)
)

var (
	pinScreenStyle = s.Of(
		s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center),
		s.Background(s.Palette.Background), s.Padding(24),
	)
	pinCardStyle = s.Of(
		s.Width(380), s.MaxWidth(s.Percent(94)), s.Padding(26), s.Gap(12),
		s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
		s.Radius(12), s.Shadow(panelShadow),
	)
)

var (
	lineTreeTriggerStyle = s.Of(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6),
		s.Height(34), s.PaddingX(10), s.Radius(6), s.MinWidth(0),
		s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(s.Palette.Surface),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(s.Palette.SurfaceHover), s.BorderColor(s.Palette.BorderStrong)),
		s.FocusVisible(s.BorderWidth(2), s.BorderColor(s.Palette.Focus)),
		s.Disabled(s.Opacity(0.5), s.Cursor(s.CursorNotAllowed)),
	)
	lineTreeOptionStyle = s.Of(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6),
		s.Width(s.Fill), s.Padding(6, 8), s.Radius(6), s.MinWidth(0),
		s.Cursor(s.CursorPointer), s.Background(s.Transparent),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
		s.FocusVisible(s.BorderWidth(2), s.BorderColor(s.Palette.Focus)),
	)
	lineTreeOptionSelected = s.Of(s.Background(s.Palette.Selection), s.TextColor(s.Palette.Accent))
)

var (
	sideTitleStyle = s.Of(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(s.Palette.Text))
	tabBarStyle    = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Width(s.Fill), s.Padding(0, 10, 6, 10), s.Gap(2), s.NoShrink(true))
	tabButtonStyle = s.Of(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4),
		s.Padding(5, 8), s.Radius(6), s.Cursor(s.CursorPointer),
		s.Background(s.Transparent), s.TextColor(s.Palette.TextMuted), s.FontSize(12),
		s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)),
		s.FocusVisible(s.BorderWidth(2), s.BorderColor(s.Palette.Focus)),
	)
	tabActiveStyle   = s.Of(s.Background(s.Palette.Selection), s.TextColor(s.Palette.Accent), s.FontWeight(s.Semibold))
	accountMainStyle = s.Of(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8),
		s.Grow(1), s.MinWidth(0), s.Padding(2, 2), s.Background(s.Transparent),
		s.Cursor(s.CursorPointer), s.TextColor(s.Palette.Text),
		s.FocusVisible(s.BorderWidth(2), s.BorderColor(s.Palette.Focus)),
	)
	accountNameStyle  = s.Of(s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(s.Palette.Text), s.SingleLine(true), s.MinWidth(0))
	accountSubStyle   = s.Of(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.MinWidth(0))
	accountCountStyle = s.Of(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
	accountTextBox    = s.Of(s.Direction(s.Vertical), s.Grow(1), s.MinWidth(0), s.Gap(1))
	zoneNameStyle     = s.Of(s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(s.Palette.Text), s.Grow(1), s.MinWidth(0), s.SingleLine(true))
	zoneBadgeRowStyle = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4), s.Wrap(true))
	zoneHintStyle     = s.Of(s.FontSize(11), s.TextColor(s.Palette.Warning), s.MaxLines(2))
	accountArrowStyle = s.Of(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Center),
		s.Width(22), s.Height(24), s.Radius(4), s.Cursor(s.CursorPointer),
		s.Background(s.Transparent), s.TextColor(s.Palette.TextMuted), s.NoShrink(true),
		s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)),
		s.FocusVisible(s.BorderWidth(2), s.BorderColor(s.Palette.Focus)),
	)
	zoneChildrenStyle = s.Of(s.Direction(s.Vertical), s.Width(s.Fill), s.Gap(4), s.Padding(2, 0, 6, 26))
	zoneEmptyStyle    = s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.Padding(8, 10))
)
