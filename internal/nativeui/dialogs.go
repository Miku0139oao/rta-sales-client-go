package nativeui

import (
	"github.com/egoist/mygo/ui"
)

// dialogHeader is the title row every large dialog shares: what it is, one
// line on what it is for, optional actions, and a close button in the corner.
func (s *State) dialogHeader(c *ui.Context, p *palette, title, subtitle string, busy bool, open *bool, actions func()) {
	ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Start).Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
			ui.Text(c, title).FontSize(18).Bold().TextColor(p.ink).SingleLine().Role(ui.RoleHeading)
			if subtitle != "" {
				ui.Text(c, subtitle).FontSize(13).TextColor(p.muted)
			}
		})
		if actions != nil {
			actions()
		}
		if iconActionButton(c.Key("dialog-close"), p, s.tr("關閉", "Close"), iconX, busy).Clicked() {
			*open = false
		}
	})
}

// productLink is a product name that opens its details: accent ink with a
// trailing chevron, underlined while the pointer is on it.
func productLink(c *ui.Context, p *palette, name string) ui.Element {
	btn := ui.ButtonBase(c).Label(name).FillWidth().Height(28).Gap(4).Justify(ui.Start).AlignItems(ui.Center)
	hover := progress(btn, "hover", btn.Hovered(), fadeMotion)
	btn.Children(func() {
		text := ui.Text(c, name).FontSize(13).FontWeight(500).TextColor(p.accentInk).SingleLine().Shrink(1).MinWidth(0)
		if btn.Hovered() {
			text.Underline().UnderlineOffset(2)
		}
		ui.Icon(c, iconChevronRight).Size(13, 13).TextColor(p.accentInk.Alpha(0.45 + 0.55*hover)).Shrink(0)
	})
	return btn
}

// checkRow is a check box whose whole row can be clicked.
func checkRow(c *ui.Context, p *palette, checked *bool, title, trailing string, disabled bool) ui.Element {
	row := ui.CheckboxBase(c, checked).Label(title).Disabled(disabled).
		FillWidth().Height(38).PaddingX(10).Gap(10).Radius(8).AlignItems(ui.Center)
	hover := progress(row, "hover", row.Hovered() && !disabled, fadeMotion)
	on := progress(row, "on", *checked, fadeMotion)
	ink, box := p.ink, p.accentFill
	if disabled {
		ink, box = p.muted, p.muted
	}
	row.Background(p.hover.Alpha(hover)).Children(func() {
		ui.Box(c).Size(18, 18).Radius(5).Shrink(0).Center().
			Background(p.fieldBackground().Mix(box, on)).
			Border(1.5, p.axis.Mix(box, on)).Children(func() {
			ui.Icon(c, iconCheck).Size(12, 12).TextColor(p.onAccent.Alpha(on))
		})
		ui.Text(c, title).FontSize(14).TextColor(ink).Grow(1).MinWidth(0).SingleLine()
		if trailing != "" {
			ui.Text(c, trailing).FontSize(13).TextColor(p.muted).NoWrap().FontFeatures("tnum")
		}
	})
	return row
}

// moreButton is the round "⋯" button that holds the less common actions.
func moreButton(c *ui.Context, p *palette, label string, disabled bool, build func(m *ui.Menu)) {
	btn := iconActionButton(c, p, label, iconMore, disabled)
	attachMenu(p, btn, build)
}
