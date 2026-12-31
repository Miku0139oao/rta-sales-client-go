package nativeui

import (
	"fmt"

	"github.com/egoist/mygo/ui"
)

// surfaceCard renders a calm elevated surface card with radius 16, subtle 1 DIP border,
// and soft elevation shadow matching the MyGo design system.
func surfaceCard(c *ui.Context, p *palette) ui.Element {
	return ui.Column(c).
		Radius(16).
		Background(p.card).
		Border(1, p.line).
		Shadow(0, 1, 3, 0, p.shadow)
}

func cardHeader(c *ui.Context, p *palette, title, subtitle string, right func()) {
	ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
			ui.Text(c, title).FontSize(17).Bold().TextColor(p.ink).SingleLine().Role(ui.RoleHeading)
			if subtitle != "" {
				ui.Text(c, subtitle).FontSize(12.5).TextColor(p.muted).SingleLine()
			}
		})
		if right != nil {
			right()
		}
	})
}

func brandLogo(c *ui.Context, p *palette) {
	ui.Box(c).Size(30, 30).Center().Shrink(0).Children(func() {
		ui.Box(c).Size(22, 22).Radius(6.5).Background(p.accentFill).Rotate(45).Center().Children(func() {
			ui.Box(c).Size(10, 10).Radius(2.5).Background(p.onAccent)
		})
	})
}

func statusPill(c *ui.Context, colors tone, label string) ui.Element {
	return ui.Row(c).
		Height(24).
		Padding(0, 10, 0, 8).
		Gap(6).
		Radius(12).
		AlignItems(ui.Center).
		Shrink(0).
		Background(colors.background).
		Children(func() {
			ui.Box(c).Size(7, 7).Radius(3.5).Background(colors.dot).Shrink(0)
			ui.Text(c, label).FontSize(12.5).FontWeight(600).TextColor(colors.ink).NoWrap()
		})
}

func countPill(c *ui.Context, p *palette, text string, active bool) {
	bg := p.field
	ink := p.muted
	if active {
		bg = p.accent.Alpha(0.14)
		ink = p.accentInk
	}
	ui.Row(c).
		Height(20).
		MinWidth(22).
		PaddingX(7).
		Radius(10).
		Center().
		Shrink(0).
		Background(bg).
		Children(func() {
			ui.Text(c, text).FontSize(12.5).FontWeight(600).TextColor(ink).NoWrap()
		})
}

func deltaPill(c *ui.Context, p *palette, text string, colors tone, icon *ui.SVG) {
	pill := ui.Row(c).
		Height(24).
		Padding(0, 9, 0, 7).
		Gap(4).
		Radius(12).
		AlignItems(ui.Center).
		Shrink(0).
		ClipY().
		Background(colors.background)
	pill.Children(func() {
		if icon != nil {
			ui.Icon(c, icon).Size(13, 13).TextColor(colors.ink)
		}
		ui.Text(c, text).FontSize(12.5).FontWeight(600).TextColor(colors.ink).NoWrap().ContentTransition(tipDigits)
	})
}

func kpiMetricCard(c *ui.Context, p *palette, icon *ui.SVG, label, value, sub, badgeText string, badgeTone tone, badgeIcon *ui.SVG) ui.Element {
	return surfaceCard(c, p).
		Grow(1).
		Basis(0).
		MinWidth(205).
		MinHeight(124).
		Padding(18, 20, 18, 20).
		Justify(ui.SpaceBetween).
		Gap(8).
		Children(func() {
			ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
				if icon != nil {
					ui.Icon(c, icon).Size(17, 17).TextColor(p.muted).Shrink(0)
				}
				ui.Text(c, label).FontSize(13.5).FontWeight(500).TextColor(p.body).SingleLine().Grow(1).MinWidth(0)
				if badgeText != "" {
					deltaPill(c, p, badgeText, badgeTone, badgeIcon)
				}
			})
			ui.Box(c).ClipY().Children(func() {
				ui.Text(c, value).FontSize(28).Bold().TextColor(p.ink).NoWrap().ContentTransition(rollDigits)
			})
			if sub != "" {
				ui.Text(c, sub).FontSize(12.5).TextColor(p.muted).SingleLine().MinWidth(0)
			}
		})
}

func noticeBannerTone(c *ui.Context, p *palette, colors tone, icon *ui.SVG, text string) {
	ui.Row(c).
		FillWidth().
		Padding(10, 14, 10, 12).
		Gap(10).
		Radius(10).
		AlignItems(ui.Center).
		Background(colors.background).
		Border(1, colors.dot.Alpha(0.22)).
		Children(func() {
			if icon != nil {
				ui.Icon(c, icon).Size(16, 16).TextColor(colors.ink).Shrink(0)
			}
			ui.Text(c, text).FontSize(13.5).TextColor(colors.ink).Grow(1).MinWidth(0)
		})
}

func emptyState(c *ui.Context, p *palette, icon *ui.SVG, title, subtitle string) {
	surfaceCard(c, p).
		FillWidth().
		Padding(44, 24, 44, 24).
		Center().
		Gap(10).
		Children(func() {
			if icon != nil {
				ui.Box(c).Size(46, 46).Radius(23).Background(p.field).Center().Margin(0, 0, 4, 0).Children(func() {
					ui.Icon(c, icon).Size(22, 22).TextColor(p.muted)
				})
			}
			ui.Text(c, title).FontSize(16.5).Bold().TextColor(p.ink)
			if subtitle != "" {
				ui.Text(c, subtitle).FontSize(13.5).TextColor(p.muted).TextAlign(ui.Center)
			}
		})
}

func primaryButton(c *ui.Context, p *palette, label string, icon *ui.SVG, disabled bool) ui.Element {
	btn := pressable(ui.ButtonBase(c), 0.96).
		Label(label).
		Disabled(disabled).
		Height(36).
		PaddingX(16).
		Gap(7).
		Radius(8).
		Center().
		Shrink(0)
	hover := progress(btn, "hover", btn.Hovered() && !disabled, fadeMotion)
	bg := p.accentFill.Mix(p.accentHover, hover)
	if disabled {
		bg = p.field
	}
	fg := p.onAccent
	if disabled {
		fg = p.muted
	}
	btn.Background(bg).Children(func() {
		if icon != nil {
			ui.Icon(c, icon).Size(15, 15).TextColor(fg)
		}
		ui.Text(c, label).FontSize(13.5).FontWeight(600).TextColor(fg).NoWrap()
	})
	return btn
}

func softButton(c *ui.Context, p *palette, label string, icon *ui.SVG, disabled bool) ui.Element {
	btn := pressable(ui.ButtonBase(c), 0.96).
		Label(label).
		Disabled(disabled).
		Height(34).
		PaddingX(12).
		Gap(6).
		Radius(8).
		Center().
		Shrink(0)
	hover := progress(btn, "hover", btn.Hovered() && !disabled, fadeMotion)
	bg := p.card.Mix(p.hover, hover)
	line := p.fieldLine.Mix(p.axis, hover)
	fg := p.body.Mix(p.ink, hover)
	if disabled {
		bg = p.field
		line = p.line
		fg = p.muted
	}
	btn.Background(bg).Border(1, line).Children(func() {
		if icon != nil {
			ui.Icon(c, icon).Size(14, 14).TextColor(fg)
		}
		ui.Text(c, label).FontSize(13.5).FontWeight(500).TextColor(fg).NoWrap()
	})
	return btn
}

func ghostButton(c *ui.Context, p *palette, label string, icon *ui.SVG, disabled bool) ui.Element {
	btn := pressable(ui.ButtonBase(c), 0.96).
		Label(label).
		Disabled(disabled).
		Height(32).
		PaddingX(10).
		Gap(6).
		Radius(8).
		Center().
		Shrink(0)
	hover := progress(btn, "hover", btn.Hovered() && !disabled, fadeMotion)
	fg := p.body.Mix(p.ink, hover)
	if disabled {
		fg = p.muted
	}
	btn.Background(p.hover.Alpha(hover)).Children(func() {
		if icon != nil {
			ui.Icon(c, icon).Size(14, 14).TextColor(fg)
		}
		ui.Text(c, label).FontSize(13.5).FontWeight(500).TextColor(fg).NoWrap()
	})
	return btn
}

func dangerButton(c *ui.Context, p *palette, label string, icon *ui.SVG, disabled bool) ui.Element {
	btn := pressable(ui.ButtonBase(c), 0.96).
		Label(label).
		Disabled(disabled).
		Height(34).
		PaddingX(12).
		Gap(6).
		Radius(8).
		Center().
		Shrink(0)
	hover := progress(btn, "hover", btn.Hovered() && !disabled, fadeMotion)
	bg := p.card.Mix(p.bad.background, hover)
	line := p.fieldLine.Mix(p.bad.dot.Alpha(0.45), hover)
	fg := p.bad.ink
	if disabled {
		bg = p.field
		line = p.line
		fg = p.muted
	}
	btn.Background(bg).Border(1, line).Children(func() {
		if icon != nil {
			ui.Icon(c, icon).Size(14, 14).TextColor(fg)
		}
		ui.Text(c, label).FontSize(13.5).FontWeight(500).TextColor(fg).NoWrap()
	})
	return btn
}

func iconActionButton(c *ui.Context, p *palette, label string, icon *ui.SVG, disabled bool) ui.Element {
	btn := pressable(ui.ButtonBase(c), 0.90).
		Label(label).
		Tooltip(label).
		Disabled(disabled).
		Size(32, 32).
		Radius(8).
		Center().
		Shrink(0)
	hover := progress(btn, "hover", btn.Hovered() && !disabled, fadeMotion)
	bg := p.card.Mix(p.hover, hover)
	line := p.fieldLine.Mix(p.axis, hover)
	fg := p.body.Mix(p.ink, hover)
	if disabled {
		bg = p.field
		line = p.line
		fg = p.muted.Alpha(0.6)
	}
	btn.Background(bg).Border(1, line).Children(func() {
		ui.Icon(c, icon).Size(15, 15).TextColor(fg)
	})
	return btn
}

// segmentedControl renders a sliding-pill segmented picker backed by ui.SegmentedBase.
// Returns true if the selected index changed this frame.
func segmentedControl(c *ui.Context, p *palette, key, label string, selected *int, names []string, segWidth float32) bool {
	if len(names) == 0 {
		return false
	}
	before := *selected
	picker := ui.SegmentedBase(c.Key(key), selected, len(names))
	pillX := picker.Track.AnimateTo("pill", float32(*selected)*segWidth, pillMotion)
	picker.Track.
		Label(label).
		Height(32).
		Radius(8).
		Background(p.field).
		Border(1, p.line).
		Shrink(0).
		Draw(func(pt *ui.Painter, r ui.Rect) {
			pt.Fill(ui.Rect{X: r.X + 2 + pillX, Y: r.Y + 2, W: segWidth - 4, H: 28}, p.accentFill, 6)
		}).
		Children(func() {
			for i, name := range names {
				seg := pressable(picker.Segment(i), 0.95).
					Label(name).
					Size(segWidth, 30).
					Radius(6).
					Center()
				chosen := i == *selected
				hover := progress(seg, "hover", seg.Hovered() && !chosen, fadeMotion)
				seg.Background(p.hover.Alpha(hover))
				offset := pillX - float32(i)*segWidth
				covered := max(0, 1-max(offset, -offset)/segWidth)
				seg.Children(func() {
					ui.Text(c, name).
						FontSize(13).
						FontWeight(labelWeight(chosen)).
						TextColor(p.body.Mix(p.onAccent, covered)).
						NoWrap()
				})
			}
		})
	return *selected != before
}

// underlineTabs renders clean horizontal tabs with a smooth sliding accent underline.
func underlineTabs(c *ui.Context, p *palette, key, label string, selected *int, names []string) bool {
	if len(names) == 0 {
		return false
	}
	before := *selected
	tabs := ui.TabsBase(c.Key(key), selected, len(names))
	const tabW float32 = 96
	const tabH float32 = 38
	barX := tabs.List.AnimateTo("underline", float32(*selected)*tabW, pillMotion)
	tabs.List.
		Label(label).
		FillWidth().
		Height(tabH).
		BorderWidth(0, 0, 1, 0).
		BorderColor(p.line).
		Draw(func(pt *ui.Painter, r ui.Rect) {
			pt.Fill(ui.Rect{X: r.X + barX + 12, Y: r.Y + r.H - 2.5, W: tabW - 24, H: 2.5}, p.accent, 1.25)
		}).
		Children(func() {
			for i, name := range names {
				tab := pressable(tabs.Tab(i), 0.97).
					Label(name).
					Size(tabW, tabH-1).
					Radius(8).
					Center()
				chosen := i == *selected
				hover := progress(tab, "hover", tab.Hovered() && !chosen, fadeMotion)
				lit := progress(tab, "selected", chosen, fadeMotion)
				tab.Background(p.hover.Alpha(hover * 0.7)).Children(func() {
					ui.Text(c, name).
						FontSize(13.5).
						FontWeight(labelWeight(chosen)).
						TextColor(p.muted.Mix(p.accentInk, lit)).
						NoWrap()
				})
			}
		})
	return *selected != before
}

// themeSwitch renders the 58x30 pill switch with animated sliding knob and sun/moon icon.
func themeSwitch(c *ui.Context, p *palette, on *bool, label string, changed func()) ui.Element {
	toggle := ui.SwitchBase(c, on).Label(label).Tooltip(label).Size(58, 30).Radius(15).OnChange(changed).Shrink(0)
	icon := iconSun
	if *on {
		icon = iconMoon
	}
	side := progress(toggle, "knob", *on, pillMotion)
	width := 26 + 4*progress(toggle, "hold", toggle.Pressed(), pressMotion)
	track := p.toggle.Mix(p.accent, 0.16*progress(toggle, "hover", toggle.Hovered(), fadeMotion))
	return toggle.Background(track).Children(func() {
		ui.Box(c).
			Absolute().
			Top(2).
			Left(2+side*(54-width)).
			Size(width, 26).
			Radius(13).
			Background(p.knob).
			Shadow(0, 1, 3, 0, p.shadow).
			Center().
			Children(func() {
				ui.Icon(c, icon).Size(15, 15).TextColor(p.ink).ContentTransition(ui.ContentTransition{})
			})
	})
}

// searchBox renders a polished search input with animated clear button (>= 28x28 hit area).
func searchBox(c *ui.Context, p *palette, key string, query *string, placeholder string, width float32) (ui.Element, bool) {
	var input ui.Element
	changed := false
	field := ui.Row(c.Key(key)).
		Height(36).
		Padding(0, 6, 0, 12).
		Gap(8).
		Radius(10).
		Background(p.field).
		AlignItems(ui.Center).
		Cursor(ui.CursorText)
	if width > 0 {
		field.Width(width)
	}
	field.Children(func() {
		ui.Icon(c, iconSearch).Size(15, 15).TextColor(p.muted).Shrink(0)
		input = ui.TextInputBase(c, query).
			Label(placeholder).
			Placeholder(placeholder).
			FontSize(13.5).
			TextColor(p.ink).
			Grow(1).
			MinWidth(60)
		if input.Changed() {
			changed = true
		}
		if *query != "" {
			clear := pressable(ui.ButtonBase(c.Key(key+"-clr")), 0.86).
				Label("Clear search").
				Size(28, 28).
				Center().
				KeepFocus().
				Cursor(ui.CursorDefault).
				Transition(popMotion)
			hov := progress(clear, "hover", clear.Hovered(), fadeMotion)
			clear.Children(func() {
				ui.Box(c).Size(20, 20).Radius(10).Background(p.muted.Alpha(0.45 + 0.3*hov)).Draw(func(pt *ui.Painter, r ui.Rect) {
					k := r.W * 0.30
					var x ui.Path
					x.MoveTo(r.X+k, r.Y+k).LineTo(r.X+r.W-k, r.Y+r.H-k).
						MoveTo(r.X+r.W-k, r.Y+k).LineTo(r.X+k, r.Y+r.H-k)
					pt.StrokePath(&x, 1.5, p.pageTop)
				})
			})
			if clear.Clicked() || input.Shortcut(0, ui.KeyEscape) {
				*query = ""
				changed = true
				input.Focus()
			}
		}
	})
	line := p.fieldLine.Mix(p.axis, progress(field, "hover", field.Hovered(), fadeMotion))
	field.Border(1, line.Mix(p.accent, progress(field, "focus", input.Focused(), fadeMotion)))
	if field.Clicked() {
		input.Focus()
	}
	return field, changed
}

func stepLabel(c *ui.Context, p *palette, step int, title, subtitle string) {
	ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
		ui.Box(c).Size(26, 26).Radius(13).Background(p.navActive).Center().Shrink(0).Children(func() {
			ui.Text(c, fmt.Sprint(step)).FontSize(12.5).Bold().TextColor(p.accentInk)
		})
		ui.Column(c).Grow(1).MinWidth(0).Gap(1).Children(func() {
			ui.Text(c, title).FontSize(15).Bold().TextColor(p.ink).SingleLine()
			if subtitle != "" {
				ui.Text(c, subtitle).FontSize(12.5).TextColor(p.muted).SingleLine()
			}
		})
	})
}

func methodBadge(c *ui.Context, p *palette, method string) {
	colors := p.info
	switch method {
	case "POST":
		colors = p.good
	case "DELETE":
		colors = p.bad
	}
	ui.Row(c).Width(62).Height(22).Radius(6).Center().Shrink(0).Background(colors.background).Children(func() {
		ui.Text(c, method).FontSize(12.5).FontWeight(600).TextColor(colors.ink).NoWrap()
	})
}

func codeStrip(c *ui.Context, p *palette, text string) {
	ui.Row(c).
		FillWidth().
		Padding(9, 12, 9, 12).
		Radius(8).
		Background(p.codeBg).
		Border(1, p.line).
		Children(func() {
			ui.Text(c, text).FontSize(12.5).FontWeight(500).TextColor(p.body).SingleLine()
		})
}

func inlineShareBar(c *ui.Context, p *palette, ratio float64, label string) {
	if ratio < 0 {
		ratio = 0
	}
	if ratio > 1 {
		ratio = 1
	}
	ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Box(c).Grow(1).MinWidth(40).Height(6).Radius(3).Background(p.field).Draw(func(pt *ui.Painter, r ui.Rect) {
			if ratio > 0 {
				w := max(float32(4), r.W*float32(ratio))
				pt.Fill(ui.Rect{X: r.X, Y: r.Y, W: w, H: r.H}, p.accent, 3)
			}
		})
		ui.Text(c, label).FontSize(12.5).FontWeight(500).TextColor(p.body).Width(46).TextAlign(ui.End).NoWrap()
	})
}

func formRow(c *ui.Context, p *palette, label string, labelWidth float32, field func()) {
	ui.Row(c).FillWidth().Gap(14).AlignItems(ui.Center).Children(func() {
		ui.Text(c, label).FontSize(13.5).FontWeight(500).TextColor(p.body).Width(labelWidth).Shrink(0)
		ui.Row(c).Grow(1).MinWidth(0).Gap(10).AlignItems(ui.Center).Children(field)
	})
}

func groupListItem(c *ui.Context, p *palette, key, name string, count int, selected bool) ui.Element {
	btn := pressable(ui.ButtonBase(c.Key(key)), 0.98).
		Label(fmt.Sprintf("%s (%d)", name, count)).
		FillWidth().
		Height(40).
		PaddingX(12).
		Gap(8).
		Radius(10).
		Justify(ui.SpaceBetween).
		AlignItems(ui.Center)
	hover := progress(btn, "hover", btn.Hovered() && !selected, fadeMotion)
	lit := progress(btn, "selected", selected, fadeMotion)
	bg := p.hover.Alpha(hover).Mix(p.navActive, lit)
	ink := p.body.Mix(p.accentInk, lit)
	btn.Background(bg).Children(func() {
		ui.Text(c, name).FontSize(13.5).FontWeight(labelWeight(selected)).TextColor(ink).SingleLine().Grow(1).MinWidth(0)
		countPill(c, p, fmt.Sprint(count), selected)
	})
	return btn
}
