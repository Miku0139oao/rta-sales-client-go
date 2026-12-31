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

// palette holds every semantic color token for the native desktop UI.
// Light and dark palettes are tuned independently per role rather than inverted.
type palette struct {
	dark                                                bool
	railTop, railBottom, pageTop, pageBottom, bar, card ui.Color
	line, grid, axis, field, fieldLine, head, codeBg    ui.Color
	ink, body, muted                                    ui.Color
	accent, accentFill, accentHover, accentInk          ui.Color
	onAccent, navActive, hover, pressed                 ui.Color
	avatar, toggle, knob                                ui.Color
	shadow, tipShadow                                   ui.Color
	areaStrong, areaFaint                               ui.Color
	good, info, warn, bad                               tone
	slices                                              [5]ui.Color
}

var lightPalette = palette{
	dark:        false,
	railTop:     ui.Hex("#FBFBFE"),
	railBottom:  ui.Hex("#F7F9FE"),
	pageTop:     ui.Hex("#F6F7FC"),
	pageBottom:  ui.Hex("#EEF1F8"),
	bar:         ui.Hex("#F7F8FD"),
	card:        ui.Hex("#FEFEFF"),
	line:        ui.Hex("#E6E9F0"),
	grid:        ui.Hex("#E7E9F0"),
	axis:        ui.Hex("#BCC5D5"),
	field:       ui.Hex("#F4F5FA"),
	fieldLine:   ui.Hex("#DCE1EB"),
	head:        ui.Hex("#F2F4FA"),
	codeBg:      ui.Hex("#F1F3F9"),
	ink:         ui.Hex("#0B1220"),
	body:        ui.Hex("#434A62"),
	muted:       ui.Hex("#545B75"),
	accent:      ui.Hex("#0A5FFE"),
	accentFill:  ui.Hex("#0A5FFE"),
	accentHover: ui.Hex("#0952DF"),
	accentInk:   ui.Hex("#0A52EE"),
	onAccent:    ui.Hex("#FFFFFF"),
	navActive:   ui.Hex("#E3EBFC"),
	hover:       ui.Hex("#EEF1F9"),
	pressed:     ui.Hex("#E1E6F3"),
	avatar:      ui.Hex("#DAE6FE"),
	toggle:      ui.Hex("#DAE2F5"),
	knob:        ui.Hex("#FFFFFF"),
	shadow:      ui.RGBA(15, 23, 42, 0.05),
	tipShadow:   ui.RGBA(15, 23, 42, 0.18),
	areaStrong:  ui.Hex("#0A5FFE").Alpha(0.20),
	areaFaint:   ui.Hex("#0A5FFE").Alpha(0.03),
	good:        tone{ui.Hex("#D9F5DB"), ui.Hex("#146C1E"), ui.Hex("#0E7A12")},
	info:        tone{ui.Hex("#DBEAFE"), ui.Hex("#12308F"), ui.Hex("#0A5FFE")},
	warn:        tone{ui.Hex("#FEF3C7"), ui.Hex("#8A4B08"), ui.Hex("#D97706")},
	bad:         tone{ui.Hex("#FEE5E5"), ui.Hex("#A31818"), ui.Hex("#E5191D")},
	slices: [5]ui.Color{
		ui.Hex("#0A5FFE"),
		ui.Hex("#4B8BFE"),
		ui.Hex("#7FAEFE"),
		ui.Hex("#B8D3FE"),
		ui.Hex("#DFE4EE"),
	},
}

var darkPalette = palette{
	dark:        true,
	railTop:     ui.Hex("#0F1524"),
	railBottom:  ui.Hex("#0F1524"),
	pageTop:     ui.Hex("#0B0F1A"),
	pageBottom:  ui.Hex("#0B0F1A"),
	bar:         ui.Hex("#0F1524"),
	card:        ui.Hex("#141B2C"),
	line:        ui.Hex("#232C40"),
	grid:        ui.Hex("#232C40"),
	axis:        ui.Hex("#3B465E"),
	field:       ui.Hex("#182034"),
	fieldLine:   ui.Hex("#2A3450"),
	head:        ui.Hex("#1A2236"),
	codeBg:      ui.Hex("#101726"),
	ink:         ui.Hex("#F3F6FC"),
	body:        ui.Hex("#C4CCDD"),
	muted:       ui.Hex("#8E98AE"),
	accent:      ui.Hex("#3D7BFF"),
	accentFill:  ui.Hex("#2F6BF2"), // >= 4.66:1 contrast under white text
	accentHover: ui.Hex("#3B76F6"),
	accentInk:   ui.Hex("#7CAEFF"),
	onAccent:    ui.Hex("#FFFFFF"),
	navActive:   ui.Hex("#1B2B4D"),
	hover:       ui.Hex("#18213A"),
	pressed:     ui.Hex("#1F2B48"),
	avatar:      ui.Hex("#1F3566"),
	toggle:      ui.Hex("#232D45"),
	knob:        ui.Hex("#394968"),
	shadow:      ui.RGBA(0, 0, 0, 0.25),
	tipShadow:   ui.RGBA(0, 0, 0, 0.42),
	areaStrong:  ui.Hex("#3D7BFF").Alpha(0.28),
	areaFaint:   ui.Hex("#3D7BFF").Alpha(0.03),
	good:        tone{ui.Hex("#12331F"), ui.Hex("#7CE2A0"), ui.Hex("#45C46B")},
	info:        tone{ui.Hex("#15294F"), ui.Hex("#9CC2FF"), ui.Hex("#3D7BFF")},
	warn:        tone{ui.Hex("#3A280E"), ui.Hex("#FCD34D"), ui.Hex("#F59E0B")},
	bad:         tone{ui.Hex("#3A1618"), ui.Hex("#F7A9A9"), ui.Hex("#F0545A")},
	slices: [5]ui.Color{
		ui.Hex("#3D7BFF"),
		ui.Hex("#6BA5FA"),
		ui.Hex("#355C9C"),
		ui.Hex("#2A426E"),
		ui.Hex("#3A4254"),
	},
}

func (p *palette) channels() []*ui.Color {
	return []*ui.Color{
		&p.railTop, &p.railBottom, &p.pageTop, &p.pageBottom, &p.bar, &p.card,
		&p.line, &p.grid, &p.axis, &p.field, &p.fieldLine, &p.head, &p.codeBg,
		&p.ink, &p.body, &p.muted,
		&p.accent, &p.accentFill, &p.accentHover, &p.accentInk,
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
	t.Background = p.pageTop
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
	t.Selection = p.accent.Alpha(0.22)
	t.Focus = p.accent
	t.FocusRingWidth = 2
	t.FocusRingOffset = 1
	t.Inverse = p.ink
	t.InverseText = p.pageTop
	t.Radius = 8
	t.Spacing = 4
	t.FontSize = 14
	if dark {
		t.Scrollbar = ui.RGBA(255, 255, 255, 0.24)
		t.Selection = p.accent.Alpha(0.35)
	} else {
		t.Scrollbar = ui.RGBA(15, 23, 42, 0.22)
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
