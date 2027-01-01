package nativeui

import (
	"fmt"
	"math"

	"github.com/Miku0139oao/rta-sales-client-go/internal/analysiscore"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/chart"
)

const (
	tipPadding  float32 = 10
	tipFontSize float32 = 12.5
	tipHeight   float32 = 28
	tipGap      float32 = 8
)

// pickPoint wraps chart.Select and clears selection when keyboard focus leaves.
func pickPoint(c *ui.Context, area ui.Element, xs []float32, describe func(int) string) int {
	selected := ui.Local(area, "selected", func() int { return -1 })
	chart.Select(c, area, selected, xs, describe)
	if !area.Hovered() && !area.Focused() {
		*selected = -1
	}
	return *selected
}

// chartTip renders an instant, measured, bounds-clamped floating tooltip
// with IgnoreInput(true) so it never steals hover from the chart beneath it.
func chartTip(c *ui.Context, p *palette, bounds ui.Rect, x, y float32, text string) {
	if bounds.W <= 0 || bounds.H <= 0 {
		return
	}
	textWidth, _ := c.MeasureText(0, ui.Span{Text: text, Size: tipFontSize})
	reach := (tipPadding + textWidth/2) / bounds.W
	if reach > 0.5 {
		reach = 0.5
	}
	ceiling := 1 - (tipHeight+tipGap)/bounds.H
	if ceiling < 0 {
		ceiling = 0
	}
	chart.Anchor(c.Key("tip"), min(max(x, reach), 1-reach), min(max(y, 0.08), ceiling), ui.Center, ui.End, func() {
		ui.Row(c).
			Height(tipHeight).
			PaddingX(tipPadding).
			Margin(0, 0, tipGap, 0).
			Radius(6).
			Background(p.ink).
			Shadow(0, 2, 10, 0, p.tipShadow).
			Role(ui.RoleTooltip).
			ClipY().
			Transition(tipFit).
			Children(func() {
				ui.Text(c, text).FontSize(tipFontSize).FontWeight(500).TextColor(p.pageTop).NoWrap().FontFeatures("tnum").ContentTransition(tipDigits)
			})
	}).IgnoreInput(true).Transition(markMotion)
}

// periodBarChart renders an interactive tonal bar chart for sales period comparison.
func periodBarChart(c *ui.Context, p *palette, label string, labels []string, values []float64, formatTip func(i int) string) {
	n := len(values)
	if n == 0 {
		return
	}
	lo, hi := chart.Extent(values...)
	if lo > 0 {
		lo = 0
	}
	if hi <= lo {
		hi = lo + 100
	}
	// Add gentle headroom above the tallest bar so value labels never clip.
	y := chart.NewLinear(lo, hi*1.12).Nice(4)
	ticks := y.Ticks(4)
	var padInner, padOuter float32 = 0.28, 0.16
	if n <= 4 {
		padInner, padOuter = 0.42, 0.26
	}
	x := chart.NewBand(labels...).Padding(padInner, padOuter)

	centers := make([]float32, n)
	for i := range n {
		centers[i] = x.Band(i).Mid()
	}

	axisLabel := func(side chart.Side, tick chart.Tick) {
		txt := tick.Label
		if side == chart.Left {
			txt = formatCompactMoney(tick.Value)
		}
		ui.Text(c, txt).FontSize(12.5).TextColor(p.muted).NoWrap().FontFeatures("tnum")
	}

	chart.Plot(c, chart.Axes{Left: ticks, Bottom: x.Ticks(), Label: axisLabel}, func(area ui.Element) {
		area.Label(label).Radius(8)
		selected := pickPoint(c, area, centers, formatTip)
		dim := progress(area, "dim", selected >= 0, fadeMotion)

		area.Draw(func(pt *ui.Painter, r ui.Rect) {
			for _, tick := range ticks {
				lineColor := p.grid
				if math.Abs(tick.Value) < 1e-6 {
					lineColor = p.axis
				}
				yy := chart.Y(r, tick.At)
				pt.Line(r.X, yy, r.X+r.W, yy, 1, lineColor)
			}
			// Draw subtle vertical highlight behind the hovered band.
			if selected >= 0 && selected < n {
				sp := x.Band(selected)
				bx := r.X + sp.Lo*r.W
				bw := (sp.Hi - sp.Lo) * r.W
				pad := min(float32(10), bw*0.2)
				pt.Fill(ui.Rect{X: bx - pad, Y: r.Y, W: bw + pad*2, H: r.H}, p.hover.Alpha(0.75*dim), 8)
			}
		})

		for i, v := range values {
			sp := x.Band(i)
			yspan := y.Span(0, v)
			lit := progress(area, fmt.Sprintf("bar-%d", i), i == selected, fadeMotion)
			baseColor := p.slices[i%len(p.slices)]
			if v < 0 {
				baseColor = p.bad.dot
			} else if i == 0 {
				baseColor = p.accent
			}
			barColor := baseColor.Mix(p.card, 0.55*(dim-lit))
			if i == selected && v >= 0 {
				barColor = p.accent
			}
			radius := float32(8)
			bar := chart.Rect(c.Key(fmt.Sprintf("bar-%d", i)), sp, yspan).
				Radius(radius, radius, 2, 2).
				Background(barColor)
			_ = bar

			// Subtle crisp value label above each bar when there are <= 8 periods.
			if n <= 8 && v != 0 {
				topY := yspan.Hi
				if v < 0 {
					topY = yspan.Lo
				}
				valColor := p.body.Mix(p.ink, lit)
				if selected >= 0 && selected != i {
					valColor = p.muted.Alpha(0.75)
				}
				chart.Anchor(c.Key(fmt.Sprintf("val-%d", i)), centers[i], min(max(topY, 0.04), 0.96), ui.Center, ui.End, func() {
					ui.Text(c, formatCompactMoney(v)).
						FontSize(12.5).
						FontWeight(600).
						TextColor(valColor).
						Margin(0, 0, 5, 0).
						NoWrap().
						FontFeatures("tnum")
				}).IgnoreInput(true)
			}
		}

		if selected >= 0 && selected < n {
			topY := y.At(max(0, values[selected]))
			chartTip(c, p, area.Bounds(), centers[selected], topY, formatTip(selected))
		}
	}).Height(220).GapX(12).GapY(8)
}

// weeklyCompareChart renders a paired bar chart comparing This Week vs Last Week net sales.
func weeklyCompareChart(c *ui.Context, p *palette, label, twLabel, lwLabel string, weeks []analysiscore.SalesAnalysisWeek) {
	n := len(weeks)
	if n == 0 {
		return
	}
	labels := make([]string, n)
	vals := make([]float64, 0, n*2)
	for i, w := range weeks {
		short := w.From
		if len(short) >= 10 {
			short = short[5:] // MM-DD
		}
		labels[i] = short
		vals = append(vals, w.Totals.SalesTW, w.Totals.SalesLW)
	}
	_, hi := chart.Extent(vals...)
	if hi <= 0 {
		hi = 100
	}
	y := chart.NewLinear(0, hi*1.12).Nice(4)
	ticks := y.Ticks(4)
	x := chart.NewBand(labels...).Padding(0.24, 0.14)

	centers := make([]float32, n)
	for i := range n {
		centers[i] = x.Band(i).Mid()
	}

	describe := func(i int) string {
		w := weeks[i]
		return fmt.Sprintf("%s · %s %s / %s %s (%s)",
			labels[i], twLabel, formatCompactMoney(w.Totals.SalesTW),
			lwLabel, formatCompactMoney(w.Totals.SalesLW),
			formatPct(w.Totals.SalesTW, w.Totals.SalesLW),
		)
	}

	axisLabel := func(side chart.Side, tick chart.Tick) {
		txt := tick.Label
		if side == chart.Left {
			txt = formatCompactMoney(tick.Value)
		}
		ui.Text(c, txt).FontSize(12.5).TextColor(p.muted).NoWrap().FontFeatures("tnum")
	}

	ui.Column(c).FillWidth().Gap(12).Children(func() {
		ui.Row(c).Gap(16).AlignItems(ui.Center).Children(func() {
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Box(c).Size(10, 10).Radius(3).Background(p.accent)
				ui.Text(c, twLabel).FontSize(12.5).FontWeight(500).TextColor(p.body)
			})
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Box(c).Size(10, 10).Radius(3).Background(p.slices[2])
				ui.Text(c, lwLabel).FontSize(12.5).FontWeight(500).TextColor(p.body)
			})
		})

		chart.Plot(c, chart.Axes{Left: ticks, Bottom: x.Ticks(), Label: axisLabel}, func(area ui.Element) {
			area.Label(label).Radius(8)
			selected := pickPoint(c, area, centers, describe)
			dim := progress(area, "dim", selected >= 0, fadeMotion)

			area.Draw(func(pt *ui.Painter, r ui.Rect) {
				for _, tick := range ticks {
					lineColor := p.grid
					if math.Abs(tick.Value) < 1e-6 {
						lineColor = p.axis
					}
					yy := chart.Y(r, tick.At)
					pt.Line(r.X, yy, r.X+r.W, yy, 1, lineColor)
				}
			})

			for i, w := range weeks {
				sp := x.Band(i)
				mid := sp.Mid()
				gap := (sp.Hi - sp.Lo) * 0.06
				lit := progress(area, fmt.Sprintf("wk-%d", i), i == selected, fadeMotion)
				twColor := p.accent.Mix(p.card, 0.55*(dim-lit))
				lwColor := p.slices[2].Mix(p.card, 0.55*(dim-lit))

				chart.Rect(c.Key(fmt.Sprintf("tw-%d", i)), chart.Span{Lo: sp.Lo, Hi: mid - gap/2}, y.Span(0, w.Totals.SalesTW)).
					Radius(5, 5, 1, 1).Background(twColor)
				chart.Rect(c.Key(fmt.Sprintf("lw-%d", i)), chart.Span{Lo: mid + gap/2, Hi: sp.Hi}, y.Span(0, w.Totals.SalesLW)).
					Radius(5, 5, 1, 1).Background(lwColor)
			}

			if selected >= 0 && selected < n {
				peak := max(weeks[selected].Totals.SalesTW, weeks[selected].Totals.SalesLW)
				chartTip(c, p, area.Bounds(), centers[selected], y.At(peak), describe(selected))
			}
		}).Height(210).GapX(12).GapY(8)
	})
}

// categoryDonutChart renders an interactive donut breakdown for the top 4 categories + Others.
func categoryDonutChart(c *ui.Context, p *palette, label, centerCaption, othersLabel string, groups []analysiscore.SalesAnalysisCategoryGroup, total float64) {
	if len(groups) == 0 || total <= 0 {
		return
	}
	const (
		donutRadius float32 = 84
		donutHole   float32 = 50
		donutGrowth float32 = 5
		donutSink   float32 = 3
		donutFade   float32 = 0.78
	)

	type sliceItem struct {
		name  string
		amt   float64
		share float64
	}
	items := make([]sliceItem, 0, 5)
	var topSum float64
	for i, g := range groups {
		if g.Amount <= 0 {
			continue
		}
		if len(items) < 4 || (len(groups) == 5 && i == 4) {
			items = append(items, sliceItem{name: g.Name, amt: g.Amount, share: g.Amount / total * 100})
			topSum += g.Amount
		}
	}
	if rem := total - topSum; rem > 0.01 {
		items = append(items, sliceItem{name: othersLabel, amt: rem, share: rem / total * 100})
	}
	if len(items) == 0 {
		return
	}

	sliceColor := func(i int) ui.Color { return p.slices[i%len(p.slices)] }
	shares := make([]float64, len(items))
	for i, it := range items {
		shares[i] = it.share
	}

	ui.Column(c).FillWidth().Gap(18).AlignItems(ui.Center).Children(func() {
		ring := ui.Box(c).Size(2*donutRadius, 2*donutRadius).Shrink(0).Center().Label(label)
		shown := make([]float64, len(shares))
		for i, sh := range shares {
			shown[i] = float64(ring.AnimateTo(fmt.Sprintf("sh-%d", i), float32(sh), pillMotion))
		}
		slices := chart.Pie(shown, 0.025)
		active := -1
		if x, y, over := ring.PointerPosition(); over && ring.Hovered() {
			if i, ok := chart.SliceAt(slices, x-donutRadius, y-donutRadius, donutHole, donutRadius+donutGrowth); ok {
				active = i
			}
		}

		lit := make([]float32, len(slices))
		var dim float32
		// Build legend rows before finalizing active/lit/dim so both ring and legend react together.
		legend := ui.Column(c).FillWidth().Gap(6)
		rows := make([]ui.Element, len(items))
		legend.Children(func() {
			for i, it := range items {
				rows[i] = ui.Row(c.Key(fmt.Sprintf("leg-%d", i))).
					FillWidth().Height(28).PaddingX(8).Gap(10).Radius(8).
					AlignItems(ui.Center).Focusable().Label(it.name)
				if rows[i].Hovered() || rows[i].FocusVisible() {
					active = i
				}
			}
		})
		dim = progress(ring, "dim", active >= 0, fadeMotion)
		for i, it := range items {
			lit[i] = progress(ring, fmt.Sprintf("lit-%d", i), i == active, fadeMotion)
			rows[i].Background(p.hover.Alpha(lit[i])).Children(func() {
				ui.Box(c).Size(10, 10).Radius(5).Shrink(0).Background(sliceColor(i).Mix(p.card, donutFade*(dim-lit[i])))
				ui.Text(c, it.name).FontSize(13).TextColor(p.ink.Mix(p.muted, 0.5*(dim-lit[i]))).Grow(1).MinWidth(0).SingleLine()
				ui.Text(c, fmt.Sprintf("%.1f%%", it.share)).FontSize(13).FontWeight(600).TextColor(p.body.Mix(p.ink, lit[i])).NoWrap().FontFeatures("tnum")
			})
		}

		ring.Draw(func(pt *ui.Painter, r ui.Rect) {
			cx, cy := r.X+r.W/2, r.Y+r.H/2
			for i, part := range slices {
				pt.FillPath(
					chart.Sector(cx, cy, donutHole-donutSink*lit[i], donutRadius+donutGrowth*lit[i], part),
					sliceColor(i).Mix(p.card, donutFade*(dim-lit[i])),
				)
			}
		}).Children(func() {
			ui.Box(c).ClipY().Children(func() {
				ui.Text(c, formatCompactMoney(total)).FontSize(20).Bold().TextColor(p.ink).FontFeatures("tnum").ContentTransition(rollDigits)
			})
			ui.Text(c, centerCaption).FontSize(12.5).TextColor(p.muted).Margin(2, 0, 0, 0)
			if active >= 0 && active < len(items) {
				x, y := chart.Polar(0.5, 0.5, 0.42, slices[active].Mid())
				it := items[active]
				chartTip(c, p, ui.Rect{W: 2 * donutRadius, H: 2 * donutRadius}, x, 1-y,
					fmt.Sprintf("%s: %s (%.1f%%)", it.name, formatMoney(it.amt), it.share))
			}
		})
	})
}
