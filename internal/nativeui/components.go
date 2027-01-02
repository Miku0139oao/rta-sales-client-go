package nativeui

import (
	"fmt"

	"github.com/egoist/mygo/ui"
)

// surfaceCard renders a clean, flat desktop panel with a subtle 1 DIP border.
func surfaceCard(c *ui.Context, p *palette) ui.Element {
	return ui.Column(c).
		Radius(10).
		Background(p.card).
		Border(1, p.subtleLine)
}

func cardHeader(c *ui.Context, p *palette, title, subtitle string, right func()) {
	ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
			ui.Text(c, title).FontSize(15).Bold().TextColor(p.ink).SingleLine().Role(ui.RoleHeading)
			if subtitle != "" {
				ui.Text(c, subtitle).FontSize(12.5).TextColor(p.muted).SingleLine()
			}
		})
		if right != nil {
			right()
		}
	})
}

// sectionHeader renders a calm, text-led section heading with optional right status/action.
func sectionHeader(c *ui.Context, p *palette, title, subtitle string, right func()) {
	ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
			ui.Text(c, title).FontSize(15).Bold().TextColor(p.ink).Role(ui.RoleHeading)
			if subtitle != "" {
				ui.Text(c, subtitle).FontSize(12.5).TextColor(p.muted)
			}
		})
		if right != nil {
			right()
		}
	})
}

// brandLogo renders the compact teal rounded-square mark with 3 rising bars.
func brandLogo(c *ui.Context, p *palette) {
	ui.Box(c).
		Size(28, 28).
		Radius(7).
		Background(p.accentFill).
		Shrink(0).
		Draw(func(pt *ui.Painter, r ui.Rect) {
			s := r.W / 24.0
			pt.Fill(ui.Rect{X: r.X + 4.4*s, Y: r.Y + 13.4*s, W: 3.8 * s, H: 6.2 * s}, p.onAccent, 1.2*s)
			pt.Fill(ui.Rect{X: r.X + 10.1*s, Y: r.Y + 9.6*s, W: 3.8 * s, H: 10.0 * s}, p.onAccent, 1.2*s)
			pt.Fill(ui.Rect{X: r.X + 15.8*s, Y: r.Y + 5.6*s, W: 3.8 * s, H: 14.0 * s}, p.onAccent, 1.2*s)
		})
}

func statusPill(c *ui.Context, colors tone, label string) ui.Element {
	return ui.Row(c).
		Height(22).
		Padding(0, 9, 0, 7).
		Gap(5).
		Radius(11).
		AlignItems(ui.Center).
		Shrink(0).
		Background(colors.background).
		Children(func() {
			ui.Box(c).Size(6, 6).Radius(3).Background(colors.dot).Shrink(0)
			ui.Text(c, label).FontSize(12.5).FontWeight(600).TextColor(colors.ink).NoWrap()
		})
}

func inlineStatusDot(c *ui.Context, dotColor, inkColor ui.Color, label string) {
	ui.Row(c).Gap(6).AlignItems(ui.Center).Shrink(0).Children(func() {
		ui.Box(c).Size(6.5, 6.5).Radius(3.25).Background(dotColor).Shrink(0)
		ui.Text(c, label).FontSize(12.5).FontWeight(500).TextColor(inkColor).NoWrap()
	})
}

func countPill(c *ui.Context, p *palette, text string, active bool) {
	bg := p.panelInset
	ink := p.muted
	if active {
		bg = p.navActive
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
			ui.Text(c, text).FontSize(12.5).FontWeight(600).TextColor(ink).NoWrap().FontFeatures("tnum")
		})
}

func deltaPill(c *ui.Context, p *palette, text string, colors tone, icon *ui.SVG) {
	pill := ui.Row(c).
		Height(22).
		Padding(0, 8, 0, 6).
		Gap(4).
		Radius(11).
		AlignItems(ui.Center).
		Shrink(0).
		ClipY().
		Background(colors.background)
	pill.Children(func() {
		if icon != nil {
			ui.Icon(c, icon).Size(12, 12).TextColor(colors.ink)
		}
		ui.Text(c, text).FontSize(12.5).FontWeight(600).TextColor(colors.ink).NoWrap().FontFeatures("tnum").ContentTransition(tipDigits)
	})
}

// kpiMetricCard renders a calm Wails KPI tile with clean inline delta text (no noisy pill box).
func kpiMetricCard(c *ui.Context, p *palette, icon *ui.SVG, label, value, sub, badgeText string, badgeTone tone, badgeIcon *ui.SVG) ui.Element {
	return kpiCard(c, p, false, icon, label, value, sub, badgeText, badgeTone, badgeIcon)
}

// kpiPrimaryMetricCard renders the signature Wails primary KPI tile with subtle teal wash.
func kpiPrimaryMetricCard(c *ui.Context, p *palette, icon *ui.SVG, label, value, sub, badgeText string, badgeTone tone, badgeIcon *ui.SVG) ui.Element {
	return kpiCard(c, p, true, icon, label, value, sub, badgeText, badgeTone, badgeIcon)
}

// kpiCard renders a calm, flat KPI tile with crisp typography and subtle inline delta text.
func kpiCard(c *ui.Context, p *palette, primary bool, icon *ui.SVG, label, value, sub, badgeText string, badgeTone tone, badgeIcon *ui.SVG) ui.Element {
	winW, _ := c.Size()
	padX := float32(16)
	if winW < 1180 {
		padX = 13
	}
	card := ui.Column(c).
		Grow(1).
		Basis(0).
		MinWidth(164).
		MinHeight(98).
		Padding(12, padX, 11, padX).
		Radius(10).
		Justify(ui.SpaceBetween).
		Gap(4).
		Background(p.card)
	if primary {
		wash := p.primaryWash.Alpha(0.32)
		if p.dark {
			wash = p.primaryWash.Alpha(0.42)
		}
		card.Background(p.card.Mix(wash, 1)).Border(1, p.activeLine.Alpha(0.55))
	} else {
		card.Border(1, p.subtleLine)
	}
	return card.Children(func() {
		ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
			lblColor := p.muted
			if primary {
				lblColor = p.accentInk.Mix(p.body, 0.25)
			}
			ui.Text(c, label).FontSize(12.5).FontWeight(500).TextColor(lblColor).SingleLine().Grow(1).MinWidth(0)
		})
		ui.Box(c).ClipY().Children(func() {
			valSize := float32(23)
			if primary {
				valSize = 25
			}
			ui.Text(c, value).FontSize(valSize).Bold().TextColor(p.ink).NoWrap().FontFeatures("tnum").ContentTransition(rollDigits)
		})
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			if badgeText != "" {
				ui.Row(c).
					Gap(3).
					AlignItems(ui.Center).
					Shrink(0).
					Children(func() {
						if badgeIcon != nil {
							ui.Icon(c, badgeIcon).Size(12, 12).TextColor(badgeTone.ink).Shrink(0)
						}
						ui.Text(c, badgeText).FontSize(12.5).FontWeight(600).TextColor(badgeTone.ink).NoWrap().FontFeatures("tnum")
					})
			}
			if sub != "" {
				ui.Text(c, sub).FontSize(12.5).TextColor(p.muted).SingleLine().Grow(1).MinWidth(0).FontFeatures("tnum")
			}
		})
	})
}

// formatHKDMoney renders HK$ with sign placed cleanly before the currency symbol (-HK$88,269.68).
func formatHKDMoney(v float64, signed bool) string {
	if v < 0 {
		return "-HK$" + formatMoney(-v)
	}
	if signed && v > 0 {
		return "+HK$" + formatMoney(v)
	}
	return "HK$" + formatMoney(v)
}

func noticeBannerTone(c *ui.Context, p *palette, colors tone, icon *ui.SVG, text string) {
	ui.Row(c).
		FillWidth().
		Padding(9, 14, 9, 12).
		Gap(10).
		Radius(10).
		AlignItems(ui.Center).
		Background(colors.background).
		Border(1, colors.dot.Alpha(0.24)).
		Children(func() {
			if icon != nil {
				ui.Icon(c, icon).Size(15, 15).TextColor(colors.ink).Shrink(0)
			}
			ui.Text(c, text).FontSize(13).TextColor(colors.ink).Grow(1).MinWidth(0)
		})
}

func guardedModal(c *ui.Context, open *bool, busy bool, fn func()) ui.Element {
	m := ui.Modal(c, open, fn)
	if busy && (m.Dismissed() || !*open) {
		*open = true
	}
	return m
}

func (s *State) errorNoticeWithDetails(c *ui.Context, p *palette, key, message string) {
	summary, details := splitErrorDisplay(message)
	if summary == "" {
		return
	}
	ui.Column(c.Key(key)).
		FillWidth().
		Padding(10, 14, 10, 12).
		Gap(6).
		Radius(10).
		Background(p.bad.background).
		Border(1, p.bad.dot.Alpha(0.28)).
		Children(func() {
			ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, iconAlert).Size(15, 15).TextColor(p.bad.ink).Shrink(0)
				ui.Text(c, summary).FontSize(13).TextColor(p.bad.ink).Grow(1).MinWidth(0)
				if details != "" {
					if s.errDetailExpanded == nil {
						s.errDetailExpanded = make(map[string]bool)
					}
					expanded := s.errDetailExpanded[key]
					lbl := s.tr("技術詳細", "Technical details")
					if expanded {
						lbl = s.tr("隱藏詳細", "Hide details")
					}
					if ghostButton(c.Key(key+"-toggle"), p, lbl, nil, false).Height(26).PaddingX(8).Clicked() {
						s.errDetailExpanded[key] = !expanded
					}
				}
			})
			if details != "" && s.errDetailExpanded[key] {
				ui.Box(c).FillWidth().Padding(8, 10, 8, 10).Radius(8).Background(p.card.Alpha(0.75)).Border(1, p.subtleLine).Children(func() {
					ui.Text(c, redactSensitiveDetails(details)).FontSize(12.5).TextColor(p.body)
				})
			}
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
				ui.Icon(c, icon).Size(28, 28).TextColor(p.muted.Alpha(0.75)).Margin(0, 0, 2, 0)
			}
			ui.Text(c, title).FontSize(15.5).Bold().TextColor(p.ink)
			if subtitle != "" {
				ui.Text(c, subtitle).FontSize(13).TextColor(p.muted).TextAlign(ui.Center)
			}
		})
}

// primaryButton renders a Wails Material 3 filled pill button.
func primaryButton(c *ui.Context, p *palette, label string, icon *ui.SVG, disabled bool) ui.Element {
	btn := pressable(ui.ButtonBase(c), 0.96).
		Label(label).
		Disabled(disabled).
		Height(36).
		PaddingX(16).
		Gap(6).
		Radius(18).
		Center().
		Shrink(0)
	hover := progress(btn, "hover", btn.Hovered() && !disabled, fadeMotion)
	bg := p.accentFill.Mix(p.accentHover, hover)
	line := ui.Transparent
	fg := p.onAccent
	if disabled {
		bg = p.panelInset
		line = p.line.Alpha(0.8)
		fg = p.muted
	}
	btn.Background(bg).Border(1, line).Children(func() {
		if icon != nil {
			ui.Icon(c, icon).Size(15, 15).TextColor(fg)
		}
		ui.Text(c, label).FontSize(14).FontWeight(600).TextColor(fg).NoWrap()
	})
	return btn
}

// softButton renders a Wails outlined pill button.
func softButton(c *ui.Context, p *palette, label string, icon *ui.SVG, disabled bool) ui.Element {
	btn := pressable(ui.ButtonBase(c), 0.96).
		Label(label).
		Disabled(disabled).
		Height(34).
		PaddingX(13).
		Gap(6).
		Radius(17).
		Center().
		Shrink(0)
	hover := progress(btn, "hover", btn.Hovered() && !disabled, fadeMotion)
	baseBg := p.card
	if p.dark {
		baseBg = p.panelInset
	}
	bg := baseBg.Mix(p.hover, hover)
	line := p.fieldLine.Mix(p.axis, hover)
	fg := p.body.Mix(p.ink, hover)
	if disabled {
		bg = p.panelInset
		line = p.subtleLine
		fg = p.muted.Alpha(0.88)
	}
	btn.Background(bg).Border(1, line).Children(func() {
		if icon != nil {
			ui.Icon(c, icon).Size(14, 14).TextColor(fg)
		}
		ui.Text(c, label).FontSize(13).FontWeight(500).TextColor(fg).NoWrap()
	})
	return btn
}

// ghostButton renders a borderless Wails text button.
func ghostButton(c *ui.Context, p *palette, label string, icon *ui.SVG, disabled bool) ui.Element {
	btn := pressable(ui.ButtonBase(c), 0.96).
		Label(label).
		Disabled(disabled).
		Height(32).
		PaddingX(10).
		Gap(5).
		Radius(16).
		Center().
		Shrink(0)
	hover := progress(btn, "hover", btn.Hovered() && !disabled, fadeMotion)
	fg := p.body.Mix(p.accentInk, hover)
	if disabled {
		fg = p.muted.Alpha(0.82)
	}
	btn.Background(p.hover.Alpha(hover)).Children(func() {
		if icon != nil {
			ui.Icon(c, icon).Size(14, 14).TextColor(fg)
		}
		ui.Text(c, label).FontSize(13).FontWeight(500).TextColor(fg).NoWrap()
	})
	return btn
}

func dangerButton(c *ui.Context, p *palette, label string, icon *ui.SVG, disabled bool) ui.Element {
	btn := pressable(ui.ButtonBase(c), 0.96).
		Label(label).
		Disabled(disabled).
		Height(34).
		PaddingX(13).
		Gap(6).
		Radius(17).
		Center().
		Shrink(0)
	hover := progress(btn, "hover", btn.Hovered() && !disabled, fadeMotion)
	baseBg := p.card
	if p.dark {
		baseBg = p.panelInset
	}
	bg := baseBg.Mix(p.bad.background, hover)
	line := p.bad.dot.Alpha(0.38).Mix(p.bad.dot.Alpha(0.65), hover)
	fg := p.bad.ink
	if disabled {
		bg = p.panelInset
		line = p.subtleLine
		fg = p.muted.Alpha(0.88)
	}
	btn.Background(bg).Border(1, line).Children(func() {
		if icon != nil {
			ui.Icon(c, icon).Size(14, 14).TextColor(fg)
		}
		ui.Text(c, label).FontSize(13).FontWeight(500).TextColor(fg).NoWrap()
	})
	return btn
}

// choiceChip renders a unified tonal selector pill used for ranking counts,
// period pickers, and compact option switches across the app.
func choiceChip(c *ui.Context, p *palette, label string, active, disabled bool) ui.Element {
	btn := pressable(ui.ButtonBase(c), 0.96).
		Label(label).
		Disabled(disabled).
		Height(28).
		PaddingX(10).
		Radius(8).
		Center().
		Shrink(0)
	hover := progress(btn, "hover", btn.Hovered() && !disabled && !active, fadeMotion)
	bg := p.panelInset.Mix(p.hover, hover)
	line := p.subtleLine.Mix(p.fieldLine, hover)
	fg := p.body.Mix(p.ink, hover)
	fw := 500
	if active {
		bg = p.navActive
		line = p.activeLine.Alpha(0.6)
		fg = p.accentInk
		fw = 600
	}
	if disabled {
		bg = p.panelInset
		line = p.subtleLine
		fg = p.muted.Alpha(0.82)
	}
	btn.Background(bg).Border(1, line).Children(func() {
		ui.Text(c, label).FontSize(12.5).FontWeight(fw).TextColor(fg).NoWrap().FontFeatures("tnum")
	})
	return btn
}

// removableChip renders an active filter chip with a crisp SVG close icon.
func removableChip(c *ui.Context, p *palette, label string, disabled bool) ui.Element {
	btn := pressable(ui.ButtonBase(c), 0.96).
		Label(label).
		Disabled(disabled).
		Height(28).
		Padding(0, 8, 0, 10).
		Gap(5).
		Radius(8).
		Center().
		Shrink(0)
	hover := progress(btn, "hover", btn.Hovered() && !disabled, fadeMotion)
	bg := p.navActive.Mix(p.hover, hover*0.35)
	line := p.activeLine.Alpha(0.55).Mix(p.activeLine, hover*0.4)
	fg := p.accentInk
	btn.Background(bg).Border(1, line).Children(func() {
		ui.Text(c, label).FontSize(12.5).FontWeight(500).TextColor(fg).NoWrap()
		ui.Icon(c, iconX).Size(12, 12).TextColor(fg.Alpha(0.8)).Shrink(0)
	})
	return btn
}

func iconActionButton(c *ui.Context, p *palette, label string, icon *ui.SVG, disabled bool) ui.Element {
	btn := pressable(ui.ButtonBase(c), 0.90).
		Label(label).
		Tooltip(label).
		Disabled(disabled).
		Size(32, 32).
		Radius(16).
		Center().
		Shrink(0)
	hover := progress(btn, "hover", btn.Hovered() && !disabled, fadeMotion)
	fg := p.body.Mix(p.ink, hover)
	if disabled {
		fg = p.muted.Alpha(0.75)
	}
	btn.Background(p.hover.Alpha(hover)).Children(func() {
		ui.Icon(c, icon).Size(15, 15).TextColor(fg)
	})
	return btn
}

// segmentedControl renders a calm Wails-style segmented picker with an elevated tonal pill.
func segmentedControl(c *ui.Context, p *palette, key, label string, selected *int, names []string, segWidth float32) bool {
	if len(names) == 0 {
		return false
	}
	before := *selected
	picker := ui.SegmentedBase(c.Key(key), selected, len(names))
	pillX := picker.Track.AnimateTo("pill", float32(*selected)*segWidth, pillMotion)
	pillBg := p.segment
	trackBg := p.panelInset
	if p.dark {
		trackBg = p.field
	}
	pillLine := p.line.Alpha(0.85)
	picker.Track.
		Label(label).
		Width(float32(len(names))*segWidth).
		Height(36).
		Radius(10).
		Background(trackBg).
		Border(1, p.fieldLine.Alpha(0.7)).
		Shrink(0).
		Draw(func(pt *ui.Painter, r ui.Rect) {
			pillRect := ui.Rect{X: r.X + 3 + pillX, Y: r.Y + 3, W: segWidth - 6, H: r.H - 6}
			pt.Fill(pillRect, pillBg, 7)
			pt.Stroke(pillRect, pillLine, 7, 1)
		}).
		Children(func() {
			for i, name := range names {
				seg := pressable(picker.Segment(i), 0.96).
					Label(name).
					Size(segWidth, 34).
					Radius(8).
					Center().
					FocusRing(false)
				chosen := i == *selected
				hover := progress(seg, "hover", seg.Hovered() && !chosen, fadeMotion)
				seg.Background(p.hover.Alpha(hover * 0.6))
				offset := pillX - float32(i)*segWidth
				covered := max(0, 1-max(offset, -offset)/segWidth)
				seg.Draw(func(pt *ui.Painter, r ui.Rect) {
					if seg.FocusVisible() {
						pt.Stroke(ui.Rect{X: r.X + 1.5, Y: r.Y + 1.5, W: r.W - 3, H: r.H - 3}, p.accent.Alpha(0.5), 6, 1.5)
					}
				})
				seg.Children(func() {
					ui.Text(c, name).
						FontSize(12.5).
						FontWeight(labelWeight(chosen)).
						TextColor(p.muted.Mix(p.accentInk, covered)).
						NoWrap()
				})
			}
		})
	return *selected != before
}

// underlineTabs renders calm horizontal tabs with a sliding teal underline indicator.
func underlineTabs(c *ui.Context, p *palette, key, label string, selected *int, names []string) bool {
	return underlineTabsWidth(c, p, key, label, selected, names, 88)
}

func underlineTabsWidth(c *ui.Context, p *palette, key, label string, selected *int, names []string, tabW float32) bool {
	if len(names) == 0 {
		return false
	}
	before := *selected
	tabs := ui.TabsBase(c.Key(key), selected, len(names))
	const tabH float32 = 38
	barX := tabs.List.AnimateTo("underline", float32(*selected)*tabW, pillMotion)
	tabs.List.
		Label(label).
		FillWidth().
		Height(tabH).
		BorderWidth(0, 0, 1, 0).
		BorderColor(p.subtleLine).
		Draw(func(pt *ui.Painter, r ui.Rect) {
			pt.Fill(ui.Rect{X: r.X + barX + 10, Y: r.Y + r.H - 2, W: tabW - 20, H: 2}, p.accent, 1)
		}).
		Children(func() {
			for i, name := range names {
				tab := pressable(tabs.Tab(i), 0.97).
					Label(name).
					Size(tabW, tabH-1).
					Radius(6).
					Center().
					FocusRing(false)
				chosen := i == *selected
				hover := progress(tab, "hover", tab.Hovered() && !chosen, fadeMotion)
				lit := progress(tab, "selected", chosen, fadeMotion)
				tab.Draw(func(pt *ui.Painter, r ui.Rect) {
					if tab.FocusVisible() {
						pt.Stroke(ui.Rect{X: r.X + 1.5, Y: r.Y + 1.5, W: r.W - 3, H: r.H - 3}, p.accent.Alpha(0.5), 5, 1.5)
					}
				})
				tab.Background(p.hover.Alpha(hover * 0.55)).Children(func() {
					ui.Text(c, name).
						FontSize(14).
						FontWeight(labelWeight(chosen)).
						TextColor(p.muted.Mix(p.accentInk, lit)).
						NoWrap()
				})
			}
		})
	return *selected != before
}

// searchBox renders a crisp Wails-style search input on the card surface with teal focus ring.
func searchBox(c *ui.Context, p *palette, key string, query *string, placeholder string, width float32) (ui.Element, bool) {
	var input ui.Element
	changed := false
	fieldBg := p.fieldBackground()
	field := ui.Row(c.Key(key)).
		Height(36).
		Padding(0, 6, 0, 12).
		Gap(7).
		Radius(10).
		Background(fieldBg).
		AlignItems(ui.Center).
		Cursor(ui.CursorText)
	if width > 0 {
		field.Width(width)
	}
	field.Children(func() {
		ui.Icon(c, iconSearch).Size(14.5, 14.5).TextColor(p.muted).Shrink(0)
		input = ui.TextInputBase(c, query).
			Label(placeholder).
			Placeholder(placeholder).
			FontSize(13).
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
				ui.Box(c).Size(18, 18).Radius(9).Background(p.muted.Alpha(0.45 + 0.3*hov)).Draw(func(pt *ui.Painter, r ui.Rect) {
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
		ui.Box(c).Size(24, 24).Radius(12).Background(p.avatar).Center().Shrink(0).Children(func() {
			ui.Text(c, fmt.Sprint(step)).FontSize(12.5).Bold().TextColor(p.accentInk)
		})
		ui.Column(c).Grow(1).MinWidth(0).Gap(1).Children(func() {
			ui.Text(c, title).FontSize(14.5).Bold().TextColor(p.ink).SingleLine()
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
	ui.Row(c).Width(58).Height(22).Radius(6).Center().Shrink(0).Background(colors.background).Children(func() {
		ui.Text(c, method).FontSize(12.5).FontWeight(600).TextColor(colors.ink).NoWrap()
	})
}

func codeStrip(c *ui.Context, p *palette, text string) {
	ui.Row(c).
		FillWidth().
		Padding(9, 12, 9, 12).
		Radius(8).
		Background(p.codeBg).
		Border(1, p.subtleLine).
		Children(func() {
			ui.Text(c, text).FontSize(12.5).FontWeight(500).TextColor(p.ink.Mix(p.body, 0.35)).LineHeight(1.35).SingleLine()
		})
}

func inlineShareBar(c *ui.Context, p *palette, ratio float64, label string) {
	if ratio < 0 {
		ratio = 0
	}
	if ratio > 1 {
		ratio = 1
	}
	trackBg := p.panelInset
	if p.dark {
		trackBg = p.head
	}
	ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Box(c).Grow(1).MinWidth(40).Height(6).Radius(3).Background(trackBg).Draw(func(pt *ui.Painter, r ui.Rect) {
			if ratio > 0 {
				w := max(float32(4), r.W*float32(ratio))
				pt.Fill(ui.Rect{X: r.X, Y: r.Y, W: w, H: r.H}, p.accent, 3)
			}
		})
		ui.Text(c, label).FontSize(12.5).FontWeight(500).TextColor(p.body).Width(44).TextAlign(ui.End).NoWrap().FontFeatures("tnum")
	})
}

func formRow(c *ui.Context, p *palette, label string, labelWidth float32, field func()) {
	ui.Row(c).FillWidth().Gap(14).AlignItems(ui.Center).Children(func() {
		ui.Text(c, label).FontSize(13).FontWeight(500).TextColor(p.body).Width(labelWidth).Shrink(0)
		ui.Row(c).Grow(1).MinWidth(0).Gap(10).AlignItems(ui.Center).Children(field)
	})
}

func groupListItem(c *ui.Context, p *palette, key, name string, count int, selected bool) ui.Element {
	btn := pressable(ui.ButtonBase(c.Key(key)), 0.98).
		Label(fmt.Sprintf("%s (%d)", name, count)).
		FillWidth().
		Height(38).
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
		ui.Text(c, name).FontSize(13).FontWeight(labelWeight(selected)).TextColor(ink).SingleLine().Grow(1).MinWidth(0)
		countPill(c, p, fmt.Sprint(count), selected)
	})
	return btn
}

// fieldButton looks like an input field and opens a picker.
func fieldButton(c *ui.Context, p *palette, label string, icon, trailing *ui.SVG, disabled bool) ui.Element {
	btn := ui.ButtonBase(c).
		Label(label).
		Disabled(disabled).
		Height(40).
		Padding(0, 12, 0, 12).
		Gap(8).
		Radius(10).
		Justify(ui.Start).
		AlignItems(ui.Center).
		Shrink(0)
	hover := progress(btn, "hover", btn.Hovered() && !disabled, fadeMotion)
	bg := p.fieldBackground()
	ink := p.ink
	if disabled {
		ink = p.muted
	}
	btn.Background(bg).Border(1, p.fieldLine.Mix(p.axis, hover)).Children(func() {
		if icon != nil {
			ui.Icon(c, icon).Size(16, 16).TextColor(p.muted).Shrink(0)
		}
		ui.Text(c, label).FontSize(14).TextColor(ink).Grow(1).MinWidth(0).SingleLine().TextAlign(ui.Start)
		if trailing != nil {
			ui.Icon(c, trailing).Size(15, 15).TextColor(p.muted).Shrink(0)
		}
	})
	return btn
}
