package nativeui

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/Miku0139oao/rta-sales-client-go/internal/analysiscore"
)

const (
	contributionPreviewLimit = 5
	moneyEps                 = 0.005
	// Absolute HKD tolerance when reconciling dimension totals to shared filtered totals.
	moneyReconcileTolerance = 0.005
)

// insightReason matches desktop/frontend/src/lib/salesInsights.ts InsightReason.
type insightReason string

const (
	reasonReady           insightReason = "ready"
	reasonCurrentMissing  insightReason = "currentMissing"
	reasonCurrentPartial  insightReason = "currentPartial"
	reasonPreviousMissing insightReason = "previousMissing"
	reasonPreviousPartial insightReason = "previousPartial"
	reasonStoresDiffer    insightReason = "storesDiffer"
	reasonInvalidData     insightReason = "invalidData"
)

type contributionGroup struct {
	Key           string
	Code          string
	Label         string
	Current       float64
	Previous      float64
	Delta         float64
	PreviousLabel string
	Renamed       bool
}

type contributionRemainder struct {
	Count    int
	Current  float64
	Previous float64
	Delta    float64
}

type contributionRename struct {
	Key          string
	Code         string
	PreviousName string
	CurrentName  string
}

type contributionDimensionView struct {
	Dimension     string // "store" | "category"
	Groups        []contributionGroup
	Gains         []contributionGroup
	Losses        []contributionGroup
	Remainder     *contributionRemainder
	TotalCurrent  float64
	TotalPrevious float64
	TotalDelta    float64
	CategoryLevel string
	Transfers     []contributionRename
}

type salesContributions struct {
	Ready    bool
	Reason   insightReason
	Store    *contributionDimensionView
	Category *contributionDimensionView
}

type salesInsightsReport struct {
	Entries       []salesInsight
	Reason        insightReason
	Current       *analysiscore.SalesAnalysisPeriodResult
	Previous      *analysiscore.SalesAnalysisPeriodResult
	Contributions salesContributions
}

func isFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func allFinite(vals ...float64) bool {
	for _, v := range vals {
		if !isFinite(v) {
			return false
		}
	}
	return true
}

func amountsAgree(left, right float64) bool {
	return isFinite(left) && isFinite(right) && math.Abs(left-right) <= moneyReconcileTolerance
}

func periodStoreIDSet(p *analysiscore.SalesAnalysisPeriodResult) map[string]bool {
	ids := make(map[string]bool)
	if p == nil {
		return ids
	}
	for _, st := range p.Stores {
		ids[st.BusinessID] = true
	}
	return ids
}

func periodNeedsHydration(p *analysiscore.SalesAnalysisPeriodResult, items []analysiscore.SalesAnalysisItem, loaded bool) bool {
	if p == nil {
		return true
	}
	if loaded {
		return false
	}
	if len(items) > 0 {
		return false
	}
	if p.ItemCount == 0 && p.Complete {
		return false
	}
	return true
}

func periodCoverageReady(p *analysiscore.SalesAnalysisPeriodResult, items []analysiscore.SalesAnalysisItem) bool {
	if p == nil {
		return false
	}
	ids := periodStoreIDSet(p)
	if !p.Complete || len(p.Issues) > 0 || len(ids) == 0 || len(ids) != p.SuccessfulStores {
		return false
	}
	for _, it := range items {
		if !ids[it.StoreID] {
			return false
		}
	}
	return true
}

func category1Identity(it analysiscore.SalesAnalysisItem) (key, code, name string) {
	code = strings.TrimSpace(it.Category1Code)
	name = strings.TrimSpace(it.Category1)
	if code != "" {
		if name == "" {
			name = code
		}
		return "code:" + code, code, name
	}
	if name != "" {
		return "name:" + name, "", name
	}
	return "uncategorized", "", ""
}

type contribAccum struct {
	key, code     string
	currentLabel  string
	previousLabel string
	current       float64
	previous      float64
}

func (a *contribAccum) add(isCurrent bool, amt float64, label string) bool {
	if isCurrent {
		a.current += amt
		if label != "" {
			a.currentLabel = label
		}
	} else {
		a.previous += amt
		if label != "" {
			a.previousLabel = label
		}
	}
	return isFinite(a.current) && isFinite(a.previous)
}

func (a *contribAccum) toGroup() contributionGroup {
	renamed := a.currentLabel != "" && a.previousLabel != "" && a.currentLabel != a.previousLabel
	lbl := a.currentLabel
	if lbl == "" {
		lbl = a.previousLabel
	}
	if lbl == "" {
		lbl = a.code
	}
	prevLbl := ""
	if renamed {
		prevLbl = a.previousLabel
	}
	return contributionGroup{
		Key:           a.key,
		Code:          a.code,
		Label:         lbl,
		Current:       a.current,
		Previous:      a.previous,
		Delta:         a.current - a.previous,
		PreviousLabel: prevLbl,
		Renamed:       renamed,
	}
}

func buildContributionPreview(groups []contributionGroup, dimension, categoryLevel string, transfers []contributionRename) *contributionDimensionView {
	ranked := func(dir float64) []contributionGroup {
		var list []contributionGroup
		for _, g := range groups {
			if (dir > 0 && g.Delta > moneyEps) || (dir < 0 && g.Delta < -moneyEps) {
				list = append(list, g)
			}
		}
		sort.SliceStable(list, func(i, j int) bool {
			diff := dir * (list[j].Delta - list[i].Delta)
			if diff != 0 {
				return diff < 0
			}
			return list[i].Key < list[j].Key
		})
		if len(list) > contributionPreviewLimit {
			list = list[:contributionPreviewLimit]
		}
		return list
	}
	gains := ranked(1)
	losses := ranked(-1)
	shown := make(map[string]bool, len(gains)+len(losses))
	for _, g := range gains {
		shown[g.Key] = true
	}
	for _, g := range losses {
		shown[g.Key] = true
	}
	var rem *contributionRemainder
	var omittedCount int
	var remCur, remPrev, remDelta float64
	for _, g := range groups {
		if !shown[g.Key] {
			omittedCount++
			remCur += g.Current
			remPrev += g.Previous
			remDelta += g.Delta
		}
	}
	if omittedCount > 0 {
		rem = &contributionRemainder{
			Count:    omittedCount,
			Current:  remCur,
			Previous: remPrev,
			Delta:    remDelta,
		}
	}
	var totalCur, totalPrev float64
	for _, g := range groups {
		totalCur += g.Current
		totalPrev += g.Previous
	}
	return &contributionDimensionView{
		Dimension:     dimension,
		Groups:        groups,
		Gains:         gains,
		Losses:        losses,
		Remainder:     rem,
		TotalCurrent:  totalCur,
		TotalPrevious: totalPrev,
		TotalDelta:    totalCur - totalPrev,
		CategoryLevel: categoryLevel,
		Transfers:     transfers,
	}
}

func aggregateContributionStores(
	curPeriod, prevPeriod *analysiscore.SalesAnalysisPeriodResult,
	curItems, prevItems []analysiscore.SalesAnalysisItem,
	include func(analysiscore.SalesAnalysisItem) bool,
) *contributionDimensionView {
	rows := make(map[string]*contribAccum)
	remember := func(p *analysiscore.SalesAnalysisPeriodResult, isCurrent bool) {
		for _, st := range p.Stores {
			key := st.BusinessID
			acc := rows[key]
			if acc == nil {
				acc = &contribAccum{key: key, code: key}
				rows[key] = acc
			}
			if st.Label != "" {
				if isCurrent {
					acc.currentLabel = st.Label
				} else {
					acc.previousLabel = st.Label
				}
			}
		}
	}
	remember(curPeriod, true)
	remember(prevPeriod, false)
	consume := func(items []analysiscore.SalesAnalysisItem, isCurrent bool) bool {
		for _, it := range items {
			if !include(it) {
				continue
			}
			if !isFinite(it.NetSalesAmount) {
				return false
			}
			key := it.StoreID
			acc := rows[key]
			if acc == nil {
				acc = &contribAccum{key: key, code: key}
				rows[key] = acc
			}
			if !acc.add(isCurrent, it.NetSalesAmount, it.StoreLabel) {
				return false
			}
		}
		return true
	}
	if !consume(curItems, true) || !consume(prevItems, false) {
		return nil
	}
	groups := make([]contributionGroup, 0, len(rows))
	for _, acc := range rows {
		groups = append(groups, acc.toGroup())
	}
	sort.SliceStable(groups, func(i, j int) bool {
		if groups[i].Delta != groups[j].Delta {
			return groups[i].Delta > groups[j].Delta
		}
		return groups[i].Key < groups[j].Key
	})
	return buildContributionPreview(groups, "store", "", nil)
}

func aggregateContributionCategories(
	curItems, prevItems []analysiscore.SalesAnalysisItem,
	include func(analysiscore.SalesAnalysisItem) bool,
) *contributionDimensionView {
	rows := make(map[string]*contribAccum)
	consume := func(items []analysiscore.SalesAnalysisItem, isCurrent bool) bool {
		for _, it := range items {
			if !include(it) {
				continue
			}
			if !isFinite(it.NetSalesAmount) {
				return false
			}
			key, code, name := category1Identity(it)
			acc := rows[key]
			if acc == nil {
				acc = &contribAccum{key: key, code: code}
				rows[key] = acc
			}
			if !acc.add(isCurrent, it.NetSalesAmount, name) {
				return false
			}
		}
		return true
	}
	if !consume(curItems, true) || !consume(prevItems, false) {
		return nil
	}
	groups := make([]contributionGroup, 0, len(rows))
	for _, acc := range rows {
		groups = append(groups, acc.toGroup())
	}
	sort.SliceStable(groups, func(i, j int) bool {
		if groups[i].Delta != groups[j].Delta {
			return groups[i].Delta > groups[j].Delta
		}
		return groups[i].Key < groups[j].Key
	})
	var transfers []contributionRename
	for _, g := range groups {
		if g.Renamed && g.PreviousLabel != "" {
			transfers = append(transfers, contributionRename{
				Key:          g.Key,
				Code:         g.Code,
				PreviousName: g.PreviousLabel,
				CurrentName:  g.Label,
			})
		}
	}
	return buildContributionPreview(groups, "category", "category1", transfers)
}

func filteredSharedTotals(
	curItems, prevItems []analysiscore.SalesAnalysisItem,
	include func(analysiscore.SalesAnalysisItem) bool,
) (curTotal, prevTotal, delta float64, ok bool) {
	sumSide := func(items []analysiscore.SalesAnalysisItem) (float64, bool) {
		var tot float64
		for _, it := range items {
			if !include(it) {
				continue
			}
			if !isFinite(it.NetSalesAmount) {
				return 0, false
			}
			tot += it.NetSalesAmount
			if !isFinite(tot) {
				return 0, false
			}
		}
		return tot, true
	}
	c, okC := sumSide(curItems)
	p, okP := sumSide(prevItems)
	if !okC || !okP {
		return 0, 0, 0, false
	}
	d := c - p
	if !allFinite(c, p, d) {
		return 0, 0, 0, false
	}
	return c, p, d, true
}

func dimensionReconciles(view *contributionDimensionView, sharedCur, sharedPrev, sharedDelta float64) bool {
	if view == nil || !allFinite(view.TotalCurrent, view.TotalPrevious, view.TotalDelta) {
		return false
	}
	var sumCur, sumPrev, sumDelta, previewDelta float64
	for _, g := range view.Groups {
		if !allFinite(g.Current, g.Previous, g.Delta) {
			return false
		}
		sumCur += g.Current
		sumPrev += g.Previous
		sumDelta += g.Delta
	}
	for _, g := range view.Gains {
		previewDelta += g.Delta
	}
	for _, g := range view.Losses {
		previewDelta += g.Delta
	}
	if view.Remainder != nil {
		r := view.Remainder
		if !allFinite(float64(r.Count), r.Current, r.Previous, r.Delta) {
			return false
		}
		if !amountsAgree(r.Delta, r.Current-r.Previous) {
			return false
		}
		previewDelta += r.Delta
	}
	if !allFinite(sumCur, sumPrev, sumDelta, previewDelta) {
		return false
	}
	return amountsAgree(view.TotalCurrent, sharedCur) &&
		amountsAgree(view.TotalPrevious, sharedPrev) &&
		amountsAgree(view.TotalDelta, sharedDelta) &&
		amountsAgree(sumCur, sharedCur) &&
		amountsAgree(sumPrev, sharedPrev) &&
		amountsAgree(sumDelta, sharedDelta) &&
		amountsAgree(view.TotalDelta, view.TotalCurrent-view.TotalPrevious) &&
		amountsAgree(sumDelta, view.TotalDelta) &&
		amountsAgree(previewDelta, sharedDelta) &&
		amountsAgree(previewDelta, view.TotalDelta)
}

// buildSalesContributions ports desktop/frontend/src/lib/salesContributions.ts.
func buildSalesContributions(
	curPeriod, prevPeriod *analysiscore.SalesAnalysisPeriodResult,
	curItems, prevItems []analysiscore.SalesAnalysisItem,
	include func(analysiscore.SalesAnalysisItem) bool,
	reason insightReason,
) salesContributions {
	if include == nil {
		include = func(analysiscore.SalesAnalysisItem) bool { return true }
	}
	if reason != reasonReady {
		return salesContributions{Ready: false, Reason: reason}
	}
	if curPeriod == nil || prevPeriod == nil {
		return salesContributions{Ready: false, Reason: reasonInvalidData}
	}
	sharedCur, sharedPrev, sharedDelta, ok := filteredSharedTotals(curItems, prevItems, include)
	if !ok {
		return salesContributions{Ready: false, Reason: reasonInvalidData}
	}
	store := aggregateContributionStores(curPeriod, prevPeriod, curItems, prevItems, include)
	category := aggregateContributionCategories(curItems, prevItems, include)
	if store == nil || category == nil {
		return salesContributions{Ready: false, Reason: reasonInvalidData}
	}
	if !dimensionReconciles(store, sharedCur, sharedPrev, sharedDelta) ||
		!dimensionReconciles(category, sharedCur, sharedPrev, sharedDelta) {
		return salesContributions{Ready: false, Reason: reasonInvalidData}
	}
	if !amountsAgree(store.TotalCurrent, category.TotalCurrent) ||
		!amountsAgree(store.TotalPrevious, category.TotalPrevious) ||
		!amountsAgree(store.TotalDelta, category.TotalDelta) ||
		!amountsAgree(store.TotalDelta, sharedDelta) {
		return salesContributions{Ready: false, Reason: reasonInvalidData}
	}
	return salesContributions{
		Ready:    true,
		Reason:   reasonReady,
		Store:    store,
		Category: category,
	}
}

// buildSalesInsightsReport ports buildSalesInsights from salesInsights.ts including
// exact coverage/store-set/finite validation and reconciled contributions.
func buildSalesInsightsReport(
	curPeriod, prevPeriod *analysiscore.SalesAnalysisPeriodResult,
	curItems []analysiscore.SalesAnalysisItem, curLoaded bool,
	prevItems []analysiscore.SalesAnalysisItem, prevLoaded bool,
	include func(analysiscore.SalesAnalysisItem) bool,
) salesInsightsReport {
	if include == nil {
		include = func(analysiscore.SalesAnalysisItem) bool { return true }
	}
	out := salesInsightsReport{
		Reason:   reasonReady,
		Current:  curPeriod,
		Previous: prevPeriod,
	}
	finish := func(r salesInsightsReport) salesInsightsReport {
		r.Contributions = buildSalesContributions(r.Current, r.Previous, curItems, prevItems, include, r.Reason)
		return r
	}
	if periodNeedsHydration(curPeriod, curItems, curLoaded) {
		out.Reason = reasonCurrentMissing
		return finish(out)
	}
	if !periodCoverageReady(curPeriod, curItems) {
		out.Reason = reasonCurrentPartial
		return finish(out)
	}

	type agg struct {
		code, name    string
		amt, qty, ret float64
	}
	aggregate := func(items []analysiscore.SalesAnalysisItem) (map[string]*agg, bool) {
		m := make(map[string]*agg)
		for _, it := range items {
			if !include(it) {
				continue
			}
			if !allFinite(it.NetSalesAmount, it.NetQuantity, it.ReturnAmount) {
				return nil, false
			}
			code := strings.TrimSpace(it.ArticleCode)
			if code == "" {
				continue
			}
			a := m[code]
			if a == nil {
				nm := it.ArticleName
				if nm == "" {
					nm = code
				}
				a = &agg{code: code, name: nm}
				m[code] = a
			}
			a.amt += it.NetSalesAmount
			a.qty += it.NetQuantity
			a.ret += it.ReturnAmount
			if !allFinite(a.amt, a.qty, a.ret) {
				return nil, false
			}
		}
		return m, true
	}

	nowMap, ok := aggregate(curItems)
	if !ok {
		out.Reason = reasonInvalidData
		return finish(out)
	}

	var beforeMap map[string]*agg
	if periodNeedsHydration(prevPeriod, prevItems, prevLoaded) {
		out.Reason = reasonPreviousMissing
	} else if !periodCoverageReady(prevPeriod, prevItems) {
		out.Reason = reasonPreviousPartial
	} else {
		a := periodStoreIDSet(curPeriod)
		b := periodStoreIDSet(prevPeriod)
		differ := len(a) != len(b)
		if !differ {
			for id := range a {
				if !b[id] {
					differ = true
					break
				}
			}
		}
		if differ {
			out.Reason = reasonStoresDiffer
		} else {
			beforeMap, ok = aggregate(prevItems)
			if !ok {
				out.Reason = reasonInvalidData
			}
		}
	}

	codes := make(map[string]struct{}, len(nowMap)+len(beforeMap))
	for c := range nowMap {
		codes[c] = struct{}{}
	}
	for c := range beforeMap {
		codes[c] = struct{}{}
	}
	var decline, growth, returns, leader *salesInsight
	for c := range codes {
		a := nowMap[c]
		b := beforeMap[c]
		var curAmt, curQty, curRet float64
		name := c
		if a != nil {
			curAmt, curQty, curRet = a.amt, a.qty, math.Abs(a.ret)
			name = a.name
		} else if b != nil {
			name = b.name
		}
		hasPrev := beforeMap != nil
		var prevAmt, diff, pct float64
		hasPct := false
		if hasPrev {
			if b != nil {
				prevAmt = b.amt
			}
			diff = curAmt - prevAmt
			if !isFinite(diff) {
				out.Entries = nil
				out.Reason = reasonInvalidData
				return finish(out)
			}
			if b != nil && b.amt != 0 {
				rate := diff / math.Abs(b.amt)
				if !isFinite(rate) {
					out.Entries = nil
					out.Reason = reasonInvalidData
					return finish(out)
				}
				pct = rate
				hasPct = true
			}
		}
		v := salesInsight{
			Kind:       "leader",
			Code:       c,
			Name:       name,
			Current:    curAmt,
			HasPrev:    hasPrev,
			Previous:   prevAmt,
			Difference: diff,
			HasPct:     hasPct,
			Percent:    pct,
			Quantity:   curQty,
			Refunds:    curRet,
		}
		if hasPrev && diff < -moneyEps && (decline == nil || diff < decline.Difference || (diff == decline.Difference && c < decline.Code)) {
			cp := v
			cp.Kind = "decline"
			decline = &cp
		}
		if hasPrev && diff > moneyEps && (growth == nil || diff > growth.Difference || (diff == growth.Difference && c < growth.Code)) {
			cp := v
			cp.Kind = "growth"
			growth = &cp
		}
		if curRet > 0 && (returns == nil || curRet > returns.Refunds || (curRet == returns.Refunds && c < returns.Code)) {
			cp := v
			cp.Kind = "returns"
			returns = &cp
		}
		if curAmt > 0 && (leader == nil || curAmt > leader.Current || (curAmt == leader.Current && c < leader.Code)) {
			cp := v
			leader = &cp
		}
	}
	if decline != nil {
		out.Entries = append(out.Entries, *decline)
	}
	if growth != nil {
		out.Entries = append(out.Entries, *growth)
	}
	if returns != nil {
		out.Entries = append(out.Entries, *returns)
	}
	if len(out.Entries) < 3 && leader != nil {
		dup := false
		for _, e := range out.Entries {
			if e.Code == leader.Code {
				dup = true
				break
			}
		}
		if !dup {
			out.Entries = append(out.Entries, *leader)
		}
	}
	return finish(out)
}

func insightReasonMessage(reason insightReason, locale string) string {
	en := locale == "en"
	pick := func(zh, eng string) string {
		if en {
			return eng
		}
		return zh
	}
	switch reason {
	case reasonCurrentMissing:
		return pick("本期明細尚未齊全，暫不產生分析重點。", "Current-period item details are still loading, so insights are paused.")
	case reasonCurrentPartial:
		return pick("本期資料未完整，暫不做排名或跨期結論。", "Current-period coverage is incomplete, so rankings and comparisons are paused.")
	case reasonPreviousMissing:
		return pick("上期明細尚未齊全，目前只列本期重點。", "Previous-period item details are unavailable, so only current-period highlights are shown.")
	case reasonPreviousPartial:
		return pick("上期資料未完整，暫不判定成長或下滑。", "Previous-period coverage is incomplete, so growth and decline comparisons are paused.")
	case reasonStoresDiffer:
		return pick("兩期門店範圍不同，暫不做跨期比較。", "Store coverage differs between periods, so cross-period comparisons are paused.")
	case reasonInvalidData:
		return pick("部分數值不可用，暫不產生相關比較。", "Some figures are unusable, so comparisons are paused.")
	default:
		return ""
	}
}

func contributionGroupLabel(g contributionGroup, uncategorized string) string {
	name := g.Label
	if name == "" {
		name = uncategorized
	}
	if g.Code != "" {
		return fmt.Sprintf("%s (%s)", name, g.Code)
	}
	return name
}

func contributionTransferNote(prevName, curName, locale string) string {
	if locale == "en" {
		return fmt.Sprintf("Previous: %s; Current: %s", prevName, curName)
	}
	return fmt.Sprintf("上期名稱：%s；本期名稱：%s", prevName, curName)
}

func salesContributionTables(data salesContributions, locale string) []analysisTable {
	if !data.Ready || data.Store == nil || data.Category == nil {
		return nil
	}
	en := locale == "en"
	pick := func(zh, eng string) string {
		if en {
			return eng
		}
		return zh
	}
	uncat := pick("未分類", "Uncategorized")
	totalLbl := pick("篩選後總差額", "Filtered overall change")

	build := func(id, name string, view *contributionDimensionView, isCat bool) analysisTable {
		var cols []analysisTableCol
		if isCat {
			cols = []analysisTableCol{
				{ID: "contributions.categoryCode", Label: pick("分類代碼", "Category code"), Format: colFmtText},
				{ID: "contributions.categoryName", Label: pick("分類名稱", "Category name"), Format: colFmtText},
				{ID: "analysis.currentPeriod", Label: pick("本期", "Current"), Format: colFmtMoney},
				{ID: "analysis.previousPeriod", Label: pick("上期", "Previous"), Format: colFmtMoney},
				{ID: "contributions.delta", Label: pick("差額", "Change"), Format: colFmtMoney},
				{ID: "contributions.transfer", Label: pick("名稱變更", "Name change"), Format: colFmtText},
			}
		} else {
			cols = []analysisTableCol{
				{ID: "contributions.storeId", Label: pick("門店編號", "Store ID"), Format: colFmtText},
				{ID: "contributions.storeName", Label: pick("門店", "Store"), Format: colFmtText},
				{ID: "analysis.currentPeriod", Label: pick("本期", "Current"), Format: colFmtMoney},
				{ID: "analysis.previousPeriod", Label: pick("上期", "Previous"), Format: colFmtMoney},
				{ID: "contributions.delta", Label: pick("差額", "Change"), Format: colFmtMoney},
			}
		}
		rows := make([]analysisTableRow, 0, len(view.Groups)+1)
		for _, g := range view.Groups {
			lbl := g.Label
			if lbl == "" {
				lbl = uncat
			}
			if isCat {
				note := ""
				if g.Renamed && g.PreviousLabel != "" {
					note = contributionTransferNote(g.PreviousLabel, g.Label, locale)
				}
				rows = append(rows, analysisTableRow{
					Cells: []any{g.Code, lbl, g.Current, g.Previous, g.Delta, note},
				})
			} else {
				rows = append(rows, analysisTableRow{
					Cells: []any{g.Code, lbl, g.Current, g.Previous, g.Delta},
				})
			}
		}
		if isCat {
			rows = append(rows, analysisTableRow{
				Fixed: true,
				Cells: []any{totalLbl, "", view.TotalCurrent, view.TotalPrevious, view.TotalDelta, ""},
			})
		} else {
			rows = append(rows, analysisTableRow{
				Fixed: true,
				Cells: []any{totalLbl, "", view.TotalCurrent, view.TotalPrevious, view.TotalDelta},
			})
		}
		return analysisTable{ID: id, Name: name, Columns: cols, Rows: rows}
	}

	return []analysisTable{
		build("contrib-stores", pick("門店貢獻", "Store contribution"), data.Store, false),
		build("contrib-categories", pick("分類貢獻", "Category contribution"), data.Category, true),
	}
}

func salesInsightSheets(data salesInsightsReport, locale string) []analysisTable {
	en := locale == "en"
	pick := func(zh, eng string) string {
		if en {
			return eng
		}
		return zh
	}
	kindName := func(kind string) string {
		switch kind {
		case "decline":
			return pick("淨銷售下滑最多", "Largest net decline")
		case "growth":
			return pick("淨銷售成長最多", "Largest net growth")
		case "returns":
			return pick("退款金額最高", "Highest refunds")
		default:
			return pick("本期主要營收商品", "Leading revenue product")
		}
	}
	var sheets []analysisTable
	if len(data.Entries) > 0 {
		rows := make([]analysisTableRow, 0, len(data.Entries))
		for _, e := range data.Entries {
			var prev, diff, pct any
			if e.HasPrev {
				prev = e.Previous
				diff = e.Difference
			}
			if e.HasPct {
				pct = e.Percent
			}
			rows = append(rows, analysisTableRow{
				Cells: []any{kindName(e.Kind), e.Code, e.Name, e.Current, prev, diff, pct, e.Refunds, e.Quantity},
			})
		}
		sheets = append(sheets, analysisTable{
			ID:   "insights",
			Name: pick("分析重點", "Key insights"),
			Columns: []analysisTableCol{
				{ID: "insights.type", Label: pick("重點類型", "Type"), Format: colFmtText},
				{ID: "data.code", Label: pick("商品編碼", "Article code"), Format: colFmtText},
				{ID: "analysis.article", Label: pick("商品名稱", "Article"), Format: colFmtText},
				{ID: "analysis.currentPeriod", Label: pick("本期", "Current"), Format: colFmtMoney},
				{ID: "analysis.previousPeriod", Label: pick("上期", "Previous"), Format: colFmtMoney},
				{ID: "analysis.variance", Label: pick("差異", "Variance"), Format: colFmtMoney},
				{ID: "analysis.vsPrevious", Label: pick("較上期", "vs Previous"), Format: colFmtPercent},
				{ID: "analysis.returns", Label: pick("退貨額", "Returns"), Format: colFmtMoney},
				{ID: "analysis.netQuantity", Label: pick("淨數量", "Net qty"), Format: colFmtNumber},
			},
			Rows: rows,
		})
	}
	sheets = append(sheets, salesContributionTables(data.Contributions, locale)...)
	return sheets
}
