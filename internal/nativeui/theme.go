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
	cardInner, panelInset, overlay, segment             ui.Color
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
	overlay:     ui.Hex("#FFFFFF"),
	segment:     ui.Hex("#FFFFFF"),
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

// darkPalette raises surfaces by lightness, since shadows barely show on dark:
// rail < page < card < inner panel < overlay. Fields are recessed below the
// surface they sit on. TestPaletteContrast holds the text pairs to WCAG AA.
var darkPalette = palette{
	dark:        true,
	railTop:     ui.Hex("#101418"),
	railBottom:  ui.Hex("#101418"),
	pageTop:     ui.Hex("#14181D"),
	pageBottom:  ui.Hex("#14181D"),
	bar:         ui.Hex("#14181D"),
	card:        ui.Hex("#1D2329"),
	overlay:     ui.Hex("#232A32"),
	line:        ui.Hex("#38434F"),
	subtleLine:  ui.Hex("#2D363F"),
	activeLine:  ui.Hex("#3C9A8F"),
	grid:        ui.Hex("#2D363F"),
	axis:        ui.Hex("#6B7988"),
	field:       ui.Hex("#171C21"),
	fieldLine:   ui.Hex("#4B5865"),
	head:        ui.Hex("#2A323B"),
	codeBg:      ui.Hex("#171C21"),
	primaryWash: ui.Hex("#1C3B3A"),
	cardInner:   ui.Hex("#262D35"),
	panelInset:  ui.Hex("#2A323B"),
	segment:     ui.Hex("#3A4652"),
	ink:         ui.Hex("#E9EDF1"),
	body:        ui.Hex("#C5CED7"),
	muted:       ui.Hex("#9FABB7"),
	accent:      ui.Hex("#5CCBBC"),
	accentFill:  ui.Hex("#137A71"), // >= 5:1 under white text
	accentHover: ui.Hex("#178A80"),
	accentInk:   ui.Hex("#7ADBCD"),
	brandStart:  ui.Hex("#1AAA9B"),
	brandEnd:    ui.Hex("#137A71"),
	onAccent:    ui.Hex("#FFFFFF"),
	navActive:   ui.Hex("#1B403D"),
	hover:       ui.Hex("#303A44"),
	pressed:     ui.Hex("#3A4652"),
	avatar:      ui.Hex("#1D4A46"),
	toggle:      ui.Hex("#3A4652"),
	knob:        ui.Hex("#C5CED7"),
	shadow:      ui.RGBA(0, 0, 0, 0.30),
	tipShadow:   ui.RGBA(0, 0, 0, 0.45),
	areaStrong:  ui.Hex("#5CCBBC").Alpha(0.22),
	areaFaint:   ui.Hex("#5CCBBC").Alpha(0.02),
	good:        tone{ui.Hex("#1B3A2B"), ui.Hex("#85DDA9"), ui.Hex("#4BC384")},
	info:        tone{ui.Hex("#1F3549"), ui.Hex("#B4D3F1"), ui.Hex("#6AA5E0")},
	warn:        tone{ui.Hex("#3D3318"), ui.Hex("#F0CF85"), ui.Hex("#DDAE4B")},
	bad:         tone{ui.Hex("#452629"), ui.Hex("#F7AFA8"), ui.Hex("#E9766E")},
	slices: [5]ui.Color{
		ui.Hex("#5CCBBC"),
		ui.Hex("#45A99D"),
		ui.Hex("#378C82"),
		ui.Hex("#6A93C4"),
		ui.Hex("#748494"),
	},
}

func (p *palette) channels() []*ui.Color {
	return []*ui.Color{
		&p.railTop, &p.railBottom, &p.pageTop, &p.pageBottom, &p.bar, &p.card,
		&p.line, &p.subtleLine, &p.activeLine, &p.grid, &p.axis,
		&p.field, &p.fieldLine, &p.head, &p.codeBg, &p.primaryWash,
		&p.cardInner, &p.panelInset, &p.overlay, &p.segment,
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
	t.Background = p.overlay // dialogs and popovers; the root paints its own page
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

// fieldBackground matches ui.Select and ui.TextInput, which paint Theme.Surface.
func (p *palette) fieldBackground() ui.Color {
	return p.card
}
