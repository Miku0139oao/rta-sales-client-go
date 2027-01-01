package nativeui

import (
	"fmt"
	"math"

	"github.com/egoist/mygo/ui"
)

// tone groups background, foreground text, and dot colors for semantic status pills.
type tone struct {
	background, ink, dot ui.Color
}

// palette holds every semantic color token for the native desktop UI,
// faithfully mirroring the original Wails Material 3 teal light-first palette
// and its matching dark theme.
type palette struct {
	dark                                                bool
	railTop, railBottom, pageTop, pageBottom, bar, card ui.Color
	line, subtleLine, activeLine, grid, axis            ui.Color
	field, fieldLine, head, codeBg, primaryWash         ui.Color
	cardInner, panelInset                               ui.Color
	ink, body, muted                                    ui.Color
	accent, accentFill, accentHover, accentInk          ui.Color
	brandStart, brandEnd                                ui.Color
	onAccent, navActive, hover, pressed                 ui.Color
	avatar, toggle, knob                                ui.Color
	shadow, tipShadow                                   ui.Color
	areaStrong, areaFaint                               ui.Color
	good, info, warn, bad                               tone
	slices                                              [5]ui.Color
}

// lightPalette mirrors desktop/frontend/src/app.css :root tokens.
var lightPalette = palette{
	dark:        false,
	railTop:     ui.Hex("#F5F7F9"),
	railBottom:  ui.Hex("#F1F4F7"),
	pageTop:     ui.Hex("#F8FAFB"),
	pageBottom:  ui.Hex("#F2F5F8"),
	bar:         ui.Hex("#FFFFFF"),
	card:        ui.Hex("#FFFFFF"),
	line:        ui.Hex("#D2D9E2"),
	subtleLine:  ui.Hex("#E3E8EE"),
	activeLine:  ui.Hex("#67C2B6"),
	grid:        ui.Hex("#E0E5EB"),
	axis:        ui.Hex("#B8C2CE"),
	field:       ui.Hex("#F2F4F7"),
	fieldLine:   ui.Hex("#C7D0DA"),
	head:        ui.Hex("#F1F4F7"),
	codeBg:      ui.Hex("#ECF0F4"),
	primaryWash: ui.Hex("#E5F4F1"),
	cardInner:   ui.Hex("#F7F9FB"),
	panelInset:  ui.Hex("#EEF2F5"),
	ink:         ui.Hex("#151E28"),
	body:        ui.Hex("#394452"),
	muted:       ui.Hex("#556374"),
	accent:      ui.Hex("#0F766E"),
	accentFill:  ui.Hex("#0F766E"),
	accentHover: ui.Hex("#0B5E58"),
	accentInk:   ui.Hex("#0A4C47"),
	brandStart:  ui.Hex("#159589"),
	brandEnd:    ui.Hex("#0F6B64"),
	onAccent:    ui.Hex("#FFFFFF"),
	navActive:   ui.Hex("#E0F1EE"),
	hover:       ui.Hex("#ECEFF3"),
	pressed:     ui.Hex("#E0E5EC"),
	avatar:      ui.Hex("#D6F2ED"),
	toggle:      ui.Hex("#DCE2E8"),
	knob:        ui.Hex("#FFFFFF"),
	shadow:      ui.RGBA(15, 23, 42, 0.055),
	tipShadow:   ui.RGBA(15, 23, 42, 0.16),
	areaStrong:  ui.Hex("#0F766E").Alpha(0.18),
	areaFaint:   ui.Hex("#0F766E").Alpha(0.02),
	good:        tone{ui.Hex("#DCFCE7"), ui.Hex("#126B42"), ui.Hex("#16794A")},
	info:        tone{ui.Hex("#E6F0FB"), ui.Hex("#244E78"), ui.Hex("#3B6EA8")},
	warn:        tone{ui.Hex("#FFF4CC"), ui.Hex("#7A5200"), ui.Hex("#B47B00")},
	bad:         tone{ui.Hex("#FFDAD6"), ui.Hex("#93000A"), ui.Hex("#BA1A1A")},
	slices: [5]ui.Color{
		ui.Hex("#0F766E"),
		ui.Hex("#1D9A8E"),
		ui.Hex("#5AB8AE"),
		ui.Hex("#97D3CC"),
		ui.Hex("#CBD5E1"),
	},
}

// darkPalette mirrors desktop/frontend/src/app.css :root[data-theme="dark"] tokens.
var darkPalette = palette{
	dark:        true,
	railTop:     ui.Hex("#0B0E12"),
	railBottom:  ui.Hex("#0A0D11"),
	pageTop:     ui.Hex("#10141A"),
	pageBottom:  ui.Hex("#0C0F14"),
	bar:         ui.Hex("#12161C"),
	card:        ui.Hex("#161B22"),
	line:        ui.Hex("#2C3542"),
	subtleLine:  ui.Hex("#212832"),
	activeLine:  ui.Hex("#2E9086"),
	grid:        ui.Hex("#232B36"),
	axis:        ui.Hex("#495668"),
	field:       ui.Hex("#11151B"),
	fieldLine:   ui.Hex("#384352"),
	head:        ui.Hex("#1E242E"),
	codeBg:      ui.Hex("#10141A"),
	primaryWash: ui.Hex("#133332"),
	cardInner:   ui.Hex("#1C222B"),
	panelInset:  ui.Hex("#10141A"),
	ink:         ui.Hex("#F5F7FA"),
	body:        ui.Hex("#CDD6E1"),
	muted:       ui.Hex("#9AA6B5"),
	accent:      ui.Hex("#66DAC9"),
	accentFill:  ui.Hex("#0F766E"), // >= 5.4:1 contrast under white text
	accentHover: ui.Hex("#148E84"),
	accentInk:   ui.Hex("#78E0D1"),
	brandStart:  ui.Hex("#1AAA9B"),
	brandEnd:    ui.Hex("#0F766E"),
	onAccent:    ui.Hex("#FFFFFF"),
	navActive:   ui.Hex("#143533"),
	hover:       ui.Hex("#212833"),
	pressed:     ui.Hex("#293240"),
	avatar:      ui.Hex("#124844"),
	toggle:      ui.Hex("#242D39"),
	knob:        ui.Hex("#5B6B7F"),
	shadow:      ui.RGBA(0, 0, 0, 0.34),
	tipShadow:   ui.RGBA(0, 0, 0, 0.50),
	areaStrong:  ui.Hex("#66DAC9").Alpha(0.24),
	areaFaint:   ui.Hex("#66DAC9").Alpha(0.03),
	good:        tone{ui.Hex("#123526"), ui.Hex("#88EEB4"), ui.Hex("#3FCF82")},
	info:        tone{ui.Hex("#162E48"), ui.Hex("#B8D9FA"), ui.Hex("#5C9CE0")},
	warn:        tone{ui.Hex("#3B2E0E"), ui.Hex("#FFDF91"), ui.Hex("#E7B444")},
	bad:         tone{ui.Hex("#3E191C"), ui.Hex("#FFB3AA"), ui.Hex("#F26F66")},
	slices: [5]ui.Color{
		ui.Hex("#66DAC9"),
		ui.Hex("#38A598"),
		ui.Hex("#277871"),
		ui.Hex("#3B6EA8"),
		ui.Hex("#4B596B"),
	},
}

func (p *palette) channels() []*ui.Color {
	return []*ui.Color{
		&p.railTop, &p.railBottom, &p.pageTop, &p.pageBottom, &p.bar, &p.card,
		&p.line, &p.subtleLine, &p.activeLine, &p.grid, &p.axis,
		&p.field, &p.fieldLine, &p.head, &p.codeBg, &p.primaryWash,
		&p.cardInner, &p.panelInset,
		&p.ink, &p.body, &p.muted,
		&p.accent, &p.accentFill, &p.accentHover, &p.accentInk,
		&p.brandStart, &p.brandEnd,
		&p.onAccent, &p.navActive, &p.hover, &p.pressed,
		&p.avatar, &p.toggle, &p.knob,
		&p.shadow, &p.tipShadow,
		&p.areaStrong, &p.areaFaint,
		&p.good.background, &p.good.ink, &p.good.dot,
		&p.info.background, &p.info.ink, &p.info.dot,
		&p.warn.background, &p.warn.ink, &p.warn.dot,
		&p.bad.background, &p.bad.ink, &p.bad.dot,
		&p.slices[0], &p.slices[1], &p.slices[2], &p.slices[3], &p.slices[4],
	}
}

func fadedPalette(darkness float32) *palette {
	switch {
	case darkness <= 0:
		return &lightPalette
	case darkness >= 1:
		return &darkPalette
	}
	faded := lightPalette
	faded.dark = darkness >= 0.5
	from, to := faded.channels(), darkPalette.channels()
	for i, ch := range from {
		*ch = ch.Mix(*to[i], darkness)
	}
	return &faded
}

func (p *palette) theme(dark bool) *ui.Theme {
	t := *ui.LightTheme()
	if dark {
		t = *ui.DarkTheme()
	}
	t.Dark = dark
	t.Background = p.pageBottom
	t.Surface = p.card
	t.SurfaceHover = p.hover
	t.SurfacePressed = p.pressed
	t.Border = p.line
	t.Text = p.ink
	t.TextMuted = p.muted
	t.Accent = p.accentFill
	t.AccentHover = p.accentHover
	t.AccentPressed = p.accentHover
	t.AccentText = p.onAccent
	t.InactiveAccent = p.accentFill
	t.Success = p.good.dot
	t.Warning = p.warn.dot
	t.Danger = p.bad.dot
	t.Selection = p.accent.Alpha(0.18)
	t.Focus = p.accent
	t.FocusRingWidth = 2
	t.FocusRingOffset = 1
	t.Inverse = p.ink
	t.InverseText = p.pageTop
	t.Radius = 10
	t.Spacing = 4
	t.FontSize = 13.5
	if dark {
		t.Scrollbar = ui.RGBA(255, 255, 255, 0.22)
		t.Selection = p.accent.Alpha(0.28)
	} else {
		t.Scrollbar = ui.RGBA(15, 23, 42, 0.20)
	}
	return &t
}

var restThemes = [2]*ui.Theme{
	lightPalette.theme(false),
	darkPalette.theme(true),
}

func themeColors(t *ui.Theme) []*ui.Color {
	return []*ui.Color{
		&t.Background, &t.Surface, &t.SurfaceHover, &t.SurfacePressed,
		&t.Border, &t.Text, &t.TextMuted,
		&t.Accent, &t.AccentHover, &t.AccentPressed, &t.AccentText, &t.InactiveAccent,
		&t.Danger, &t.Warning, &t.Success,
		&t.Selection, &t.Focus, &t.Inverse, &t.InverseText, &t.Scrollbar,
		&t.ScrollbarStyle.Track, &t.ScrollbarStyle.Thumb, &t.ScrollbarStyle.Hover, &t.ScrollbarStyle.Active,
	}
}

func fadedTheme(darkness float32) *ui.Theme {
	switch {
	case darkness <= 0:
		return restThemes[0]
	case darkness >= 1:
		return restThemes[1]
	}
	faded := *restThemes[0]
	faded.Dark = darkness >= 0.5
	from, to := themeColors(&faded), themeColors(restThemes[1])
	for i, ch := range from {
		*ch = ch.Mix(*to[i], darkness)
	}
	return &faded
}

func resolveDark(pref string, systemDark bool) bool {
	switch pref {
	case "light":
		return false
	case "dark":
		return true
	default:
		return systemDark
	}
}

// formatCompactMoney formats numeric values cleanly for chart axes and bar tops.
func formatCompactMoney(v float64) string {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return "-"
	}
	abs := math.Abs(v)
	sign := ""
	if v < 0 {
		sign = "-"
	}
	switch {
	case abs >= 1_000_000:
		val := abs / 1_000_000
		if val >= 10 {
			return fmt.Sprintf("%s%.0fM", sign, val)
		}
		return fmt.Sprintf("%s%.1fM", sign, val)
	case abs >= 1_000:
		val := abs / 1_000
		if val >= 100 || math.Abs(val-math.Round(val)) < 0.05 {
			return fmt.Sprintf("%s%.0fK", sign, val)
		}
		return fmt.Sprintf("%s%.1fK", sign, val)
	default:
		return fmt.Sprintf("%s%.0f", sign, abs)
	}
}
