package pdfreport

import (
	"fmt"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/Miku0139oao/rta-sales-client-go/internal/analysiscore"
)

const (
	// AllStoresReportID selects the combined multi-store report.
	AllStoresReportID = "__all__"

	contentX            = 10.0
	contentY            = 30.0
	contentWidth        = 277.0
	contentHeight       = 166.0
	cardGap             = 4.0
	cardsPerPageDefault = 6
	weeklyRowHeight     = 7.2
	groupSummaryPerPage = 16

	defaultRankingLimit = 16
	minRankingLimit     = 5
	maxRankingLimit     = 100
)

var (
	colorInk      = rgb{24, 39, 58}
	colorTeal     = rgb{41, 111, 117}
	colorTealSoft = rgb{229, 242, 241}
	colorSlate    = rgb{92, 108, 125}
	colorLine     = rgb{216, 224, 232}
	colorSurface  = rgb{247, 249, 251}
	colorWhite    = rgb{255, 255, 255}
	colorPositive = rgb{33, 128, 91}
	colorNegative = rgb{190, 64, 62}
	colorWarnBG   = rgb{255, 243, 224}

	touristCodeSet  = map[string]bool{"NT": true, "BB": true, "SL": true}
	localStoreOrder = []string{"WC", "TA", "HK", "SO", "LY", "TX", "ML", "MN", "AC", "SH", "ZY", "TP"}
	touristOrder    = []string{"NT", "BB", "SL"}
	parenCodeRe     = regexp.MustCompile(`\(([A-Z]{2})\)`)
	nonAlnumSplitRe = regexp.MustCompile(`[^A-Z0-9]+`)
	twoLetterRe     = regexp.MustCompile(`^[A-Z]{2}$`)
	unsafeFileRe    = regexp.MustCompile(`[^\p{L}\p{N}_-]+`)
)

// GroupScope identifies a promoter group when generating a per-group detail PDF.
type GroupScope struct {
	GroupID   string
	GroupName string
	ItemCodes []string
}

// GroupChapter carries one promoter group's memo for the group summary section.
type GroupChapter struct {
	Scope GroupScope
	Memo  *analysiscore.SalesAnalysisReportMemo
}

// ReportInput carries everything needed to render one sales analysis PDF.
type ReportInput struct {
	Result        *analysiscore.SalesAnalysisResult
	StoreID       string // AllStoresReportID or a store BusinessID
	StoreLabel    string
	CategoryLevel string
	Locale        string // "zh-TW" or "en"
	RankingLimit  int
	BaseMemo      *analysiscore.SalesAnalysisReportMemo
	ExtraChapters []GroupChapter
	Scope         *GroupScope
	FilterNote    string // optional short coverage note
}

type labels struct {
	title               string
	summary             string
	netSales            string
	netQuantity         string
	transactions        string
	basket              string
	comparison          string
	metric              string
	current             string
	previous            string
	yearAgo             string
	vsPrevious          string
	vsYearAgo           string
	focusTitle          string
	focusHealth         string
	focusSkin           string
	focusPC             string
	focusSales          string
	focusQuantity       string
	categoryPerformance string
	category            string
	topSales            string
	topQuantity         string
	salesRanking        string
	quantityRanking     string
	product             string
	amount              string
	quantity            string
	uncategorized       string
	allStores           string
	localTotal          string
	touristTotal        string
	storeComparison     string
	store               string
	groupSummary        string
	group               string
	weeklyTitle         string
	week                string
	period              string
	thisWeek            string
	lastWeek            string
	variance            string
	variancePercent     string
	weekday             string
	weekend             string
	customers           string
	partial             string
}

type footerChapter struct {
	start int
	end   int
	label string
}

type storePeriodView struct {
	key            string
	label          string
	from           string
	to             string
	totals         analysiscore.SalesAnalysisTotals
	topAmount      []analysiscore.SalesAnalysisRankedItem
	topQuantity    []analysiscore.SalesAnalysisRankedItem
	amountGroups   []analysiscore.SalesAnalysisCategoryGroup
	quantityGroups []analysiscore.SalesAnalysisCategoryGroup
	focusGroups    []analysiscore.SalesAnalysisFocusGroup
	focusCatalog   bool
}

type cardSlot struct {
	x, y, width, height float64
}

type categoryCardChunk struct {
	group      analysiscore.SalesAnalysisCategoryGroup
	rankOffset int
}

// NormalizeRankingLimit clamps rankingLimit to [5, 100], defaulting to 16.
func NormalizeRankingLimit(limit int) int {
	if limit <= 0 {
		return defaultRankingLimit
	}
	if limit < minRankingLimit {
		return minRankingLimit
	}
	if limit > maxRankingLimit {
		return maxRankingLimit
	}
	return limit
}

// IsAllStoresReport reports whether storeID targets the combined multi-store report.
func IsAllStoresReport(storeID string) bool {
	return storeID == "" || storeID == AllStoresReportID
}

// Filename matches salesAnalysisPDFFilename in desktop/frontend/src/lib/sales-report-pdf.ts.
func Filename(storeID, from, to, groupName string) string {
	safeStore := "all"
	if !IsAllStoresReport(storeID) {
		safeStore = strings.Trim(unsafeFileRe.ReplaceAllString(strings.TrimSpace(storeID), "-"), "-")
		if safeStore == "" {
			safeStore = "store"
		}
	}
	safeGroup := strings.Trim(unsafeFileRe.ReplaceAllString(strings.TrimSpace(groupName), "-"), "-")
	start := strings.ReplaceAll(strings.TrimSpace(from), "-", "")
	if start == "" {
		start = "report"
	}
	end := strings.ReplaceAll(strings.TrimSpace(to), "-", "")
	period := start
	if end != "" && end != start {
		period = start + "-" + end
	}
	if safeGroup != "" {
		return fmt.Sprintf("RTA-Sales-%s-%s-%s.pdf", safeStore, safeGroup, period)
	}
	return fmt.Sprintf("RTA-Sales-%s-%s.pdf", safeStore, period)
}

// IsPartial reports whether the analysis result is incomplete or has issues.
func IsPartial(res *analysiscore.SalesAnalysisResult) bool {
	if res == nil {
		return true
	}
	if !res.Complete || res.Pending || len(res.Issues) > 0 {
		return true
	}
	for _, p := range res.Periods {
		if !p.Complete || len(p.Issues) > 0 {
			return true
		}
	}
	return false
}

// CategoryRankingCardsPerPage returns 6 for limit <= 16, else 3 (matching Wails).
func CategoryRankingCardsPerPage(rankingLimit int) int {
	if NormalizeRankingLimit(rankingLimit) <= 16 {
		return cardsPerPageDefault
	}
	return 3
}

// RankingPanelCapacity computes rows per overall ranking panel (matching Wails).
func RankingPanelCapacity(height float64, rankingLimit int) int {
	compact := NormalizeRankingLimit(rankingLimit) > 16
	headerYOffset := 19.0
	firstOffset := 8.0
	row := 8.55
	bottomPad := 3.0
	if compact {
		firstOffset = 6.0
		row = 5.35
		bottomPad = 3.5
	}
	return max(1, int(math.Floor((height-headerYOffset-firstOffset-bottomPad)/row))+1)
}

// CategoryCardRowMetrics matches categoryCardRowMetrics in sales-report-pdf.ts.
func CategoryCardRowMetrics(height float64) (row, nameSize, numberSize float64, limit int) {
	compact := height < 100
	row = 4.35
	nameSize = 6.4
	numberSize = 6.2
	if compact {
		row = 3.72
		nameSize = 5.7
		numberSize = 5.6
	}
	limit = max(0, int(math.Floor(1+(height-23.45)/row)))
	return row, nameSize, numberSize, limit
}

// CategoryRankingCardRowLimit computes rows per category card based on 6-up vs 3-up height.
func CategoryRankingCardRowLimit(rankingLimit int) int {
	cards := CategoryRankingCardsPerPage(rankingLimit)
	slots := categoryRankingCardSlots(cards)
	slotH := contentHeight
	if len(slots) > 0 {
		slotH = slots[0].height
	}
	_, _, _, limit := CategoryCardRowMetrics(slotH)
	return limit
}

// BuildPDF renders a complete landscape A4 PDF matching Wails sales-report-pdf.ts.
func BuildPDF(in ReportInput) ([]byte, error) {
	if in.Result == nil {
		return nil, fmt.Errorf("pdfreport: analysis result is required")
	}
	limit := NormalizeRankingLimit(in.RankingLimit)
	lbl := reportLabels(in.Locale, limit)
	combined := IsAllStoresReport(in.StoreID)
	stores := listSuccessfulStores(in.Result)
	headerID := in.StoreID
	if combined {
		headerID = "ALL"
	}
	baseLabel := strings.TrimSpace(in.StoreLabel)
	if combined {
		baseLabel = fmt.Sprintf("%s (%d)", lbl.allStores, len(stores))
	} else if baseLabel == "" {
		for _, st := range stores {
			if st.BusinessID == in.StoreID && strings.TrimSpace(st.Label) != "" {
				baseLabel = strings.TrimSpace(st.Label)
				break
			}
		}
		if baseLabel == "" {
			baseLabel = in.StoreID
		}
	}

	periods := buildStorePeriods(in.Result, in.StoreID, in.BaseMemo, in.CategoryLevel, limit, in.Scope)
	current := findPeriod(periods, "current")
	if current == nil && len(periods) > 0 {
		current = &periods[0]
	}
	if current == nil {
		return nil, fmt.Errorf("pdfreport: selected store has no current sales period")
	}

	doc, err := newPDFDoc(pageWidth, pageHeight)
	if err != nil {
		return nil, err
	}

	title := fmt.Sprintf("RTA Sales Analysis - %s", headerID)
	if in.Scope != nil && strings.TrimSpace(in.Scope.GroupName) != "" {
		title += " - " + in.Scope.GroupName
	}
	subject := fmt.Sprintf("%s - %s", current.from, current.to)
	if in.Scope != nil && strings.TrimSpace(in.Scope.GroupName) != "" {
		subject += " · " + in.Scope.GroupName
	} else if len(in.ExtraChapters) > 0 {
		var names []string
		for _, ch := range in.ExtraChapters {
			if n := strings.TrimSpace(ch.Scope.GroupName); n != "" {
				names = append(names, n)
			}
		}
		if len(names) > 0 {
			subject += " · " + strings.Join(names, " · ")
		}
	}
	doc.setProperties(docInfo{
		title:   title,
		subject: subject,
		author:  "RTA 銷售分析",
		creator: "RTA 銷售分析",
	})

	partial := IsPartial(in.Result)
	storeLabel := baseLabel
	pageTitle := func(t string) string { return t }
	chapterLabel := ""
	if in.Scope != nil && strings.TrimSpace(in.Scope.GroupName) != "" {
		storeLabel = baseLabel + " · " + in.Scope.GroupName
		chapterLabel = in.Scope.GroupName
		pageTitle = func(t string) string { return t + " · " + in.Scope.GroupName }
	}

	var footers []footerChapter
	startPage := doc.pageCount()

	// 1. Summary page
	drawSummaryPage(doc, periods, *current, headerID, storeLabel, lbl, pageTitle(lbl.summary), partial, in.FilterNote)

	// 2. Weekly comparison pages (omitted for scoped promoter-group detail PDFs)
	if in.Scope == nil {
		weeks := weeksForReport(in.Result.Weeks, in.StoreID, combined)
		if len(weeks) > 0 {
			doc.addPage()
			drawWeeklyPages(doc, weeks, *current, headerID, storeLabel, lbl, in.Locale)
		}
	}

	// 3. Store comparison page (combined multi-store only)
	if in.Scope == nil && combined && len(stores) > 1 {
		doc.addPage()
		drawStoreComparisonPage(doc, in.Result, stores, headerID, storeLabel, lbl)
	}

	// 4. Overall top sales / top quantity rankings
	doc.addPage()
	drawOverallRankingsPage(doc, *current, headerID, storeLabel, lbl, limit, pageTitle(lbl.topSales+" / "+lbl.topQuantity))

	// 5. Watch next (focus groups) page
	if yn := findPeriod(periods, "yearAgoNext"); yn != nil && (in.Scope == nil || periodHasFocusRows(*yn)) {
		doc.addPage()
		drawFocusPage(doc, *yn, headerID, storeLabel, lbl, pageTitle(lbl.focusTitle))
	}

	// 6. Category amount ranking pages: current, yearAgo, yearAgoNext
	for _, key := range []string{"current", "yearAgo", "yearAgoNext"} {
		per := findPeriod(periods, key)
		if per == nil {
			continue
		}
		if in.Scope == nil || len(per.amountGroups) > 0 {
			doc.addPage()
			drawCategoryRankingPage(doc, *per, headerID, storeLabel, true, lbl, limit, pageTitle)
		}
	}

	// 7. Category quantity ranking pages: current, previous, previous2
	for _, key := range []string{"current", "previous", "previous2"} {
		per := findPeriod(periods, key)
		if per == nil {
			continue
		}
		if in.Scope == nil || len(per.quantityGroups) > 0 {
			doc.addPage()
			drawCategoryRankingPage(doc, *per, headerID, storeLabel, false, lbl, limit, pageTitle)
		}
	}

	footers = append(footers, footerChapter{start: startPage, end: doc.pageCount(), label: chapterLabel})

	// 8. Promoter group summary pages (when base report includes extraChapters)
	if in.Scope == nil && len(in.ExtraChapters) > 0 {
		appendGroupSummaryPages(doc, in, headerID, baseLabel, *current, lbl, &footers)
	}

	// 9. Footers across every page
	partialNote := ""
	if partial {
		partialNote = lbl.partial
	}
	addFooters(doc, headerID, footers, partialNote)

	return doc.build()
}

func buildStorePeriods(
	res *analysiscore.SalesAnalysisResult,
	storeID string,
	memo *analysiscore.SalesAnalysisReportMemo,
	categoryLevel string,
	limit int,
	scope *GroupScope,
) []storePeriodView {
	rawPeriods := res.Periods
	if len(rawPeriods) == 0 {
		rawPeriods = []analysiscore.SalesAnalysisPeriodResult{{
			Key:              "current",
			Label:            "Current",
			From:             res.From,
			To:               res.To,
			Complete:         res.Complete,
			SuccessfulStores: res.SuccessfulStores,
			Totals:           res.Totals,
			Stores:           res.Stores,
			TopAmount:        nil,
			TopQuantity:      nil,
		}}
	}
	memoByKey := make(map[string]analysiscore.SalesAnalysisPeriodMemo)
	if memo != nil {
		for _, m := range memo.Periods {
			memoByKey[m.Key] = m
		}
	}
	combined := IsAllStoresReport(storeID)
	out := make([]storePeriodView, 0, len(rawPeriods))
	for _, p := range rawPeriods {
		view := storePeriodView{
			key:    p.Key,
			label:  p.Label,
			from:   p.From,
			to:     p.To,
			totals: p.Totals,
		}
		if !combined {
			foundStore := false
			for _, st := range p.Stores {
				if st.BusinessID == storeID {
					view.totals = st.Totals
					foundStore = true
					break
				}
			}
			if _, hasMemo := memoByKey[p.Key]; !foundStore && !hasMemo && p.Key != "current" {
				continue
			}
		}
		if pm, ok := memoByKey[p.Key]; ok {
			if pm.Totals != nil {
				view.totals = *pm.Totals
			}
			if len(pm.TopAmount) > limit {
				view.topAmount = pm.TopAmount[:limit]
			} else {
				view.topAmount = pm.TopAmount
			}
			if len(pm.TopQuantity) > limit {
				view.topQuantity = pm.TopQuantity[:limit]
			} else {
				view.topQuantity = pm.TopQuantity
			}
			view.amountGroups = limitCategoryGroups(pm.AmountGroups, limit)
			view.quantityGroups = limitCategoryGroups(pm.QuantityGroups, limit)
			view.focusGroups = pm.FocusGroups
			view.focusCatalog = pm.FocusCatalog
		} else if scope == nil {
			if len(p.TopAmount) > limit {
				view.topAmount = p.TopAmount[:limit]
			} else {
				view.topAmount = p.TopAmount
			}
			if len(p.TopQuantity) > limit {
				view.topQuantity = p.TopQuantity[:limit]
			} else {
				view.topQuantity = p.TopQuantity
			}
			if categoryLevel != "" && p.CategoryGroups != nil {
				view.amountGroups = limitCategoryGroups(p.CategoryGroups[categoryLevel], limit)
			}
		}
		out = append(out, view)
	}
	return out
}

func limitCategoryGroups(groups []analysiscore.SalesAnalysisCategoryGroup, limit int) []analysiscore.SalesAnalysisCategoryGroup {
	if len(groups) == 0 {
		return nil
	}
	out := make([]analysiscore.SalesAnalysisCategoryGroup, 0, len(groups))
	for _, g := range groups {
		cp := g
		if len(cp.Items) > limit {
			cp.Items = cp.Items[:limit]
		}
		out = append(out, cp)
	}
	return out
}

func findPeriod(periods []storePeriodView, key string) *storePeriodView {
	for i := range periods {
		if periods[i].key == key {
			return &periods[i]
		}
		if key == "yearAgo" && periods[i].key == "lastYear" {
			return &periods[i]
		}
		if key == "yearAgoNext" && periods[i].key == "lastYearNext" {
			return &periods[i]
		}
	}
	return nil
}

func listSuccessfulStores(res *analysiscore.SalesAnalysisResult) []analysiscore.SalesAnalysisStoreSummary {
	periods := res.Periods
	var cur *analysiscore.SalesAnalysisPeriodResult
	for i := range periods {
		if periods[i].Key == "current" {
			cur = &periods[i]
			break
		}
	}
	if cur == nil && len(periods) > 0 {
		cur = &periods[0]
	}
	src := res.Stores
	if cur != nil && len(cur.Stores) > 0 {
		src = cur.Stores
	}
	seen := make(map[string]string, len(src))
	for _, st := range src {
		id := strings.TrimSpace(st.BusinessID)
		if id != "" {
			seen[id] = strings.TrimSpace(st.Label)
		}
	}
	out := make([]analysiscore.SalesAnalysisStoreSummary, 0, len(seen))
	for id, label := range seen {
		out = append(out, analysiscore.SalesAnalysisStoreSummary{BusinessID: id, Label: label})
	}
	sort.Slice(out, func(i, j int) bool {
		return compareNumericStrings(out[i].BusinessID, out[j].BusinessID) < 0
	})
	return out
}

func compareNumericStrings(a, b string) int {
	na, errA := strconv.Atoi(a)
	nb, errB := strconv.Atoi(b)
	if errA == nil && errB == nil && na != nb {
		if na < nb {
			return -1
		}
		return 1
	}
	return strings.Compare(a, b)
}

func periodHasFocusRows(p storePeriodView) bool {
	for _, g := range p.focusGroups {
		if len(g.Sales) > 0 || len(g.Quantity) > 0 {
			return true
		}
	}
	return false
}

// ---------------- Drawing sections ----------------

func drawSummaryPage(
	doc *pdfDoc,
	periods []storePeriodView,
	current storePeriodView,
	storeID, storeLabel string,
	lbl labels,
	title string,
	partial bool,
	filterNote string,
) {
	drawPageHeader(doc, title, current.from+" - "+current.to, storeID, storeLabel)
	if partial {
		drawPartialNotice(doc, lbl.partial)
	} else if strings.TrimSpace(filterNote) != "" {
		drawInfoStrip(doc, filterNote)
	}
	previous := findPeriod(periods, "previous")
	yearAgo := findPeriod(periods, "yearAgo")
	var yoyTot *analysiscore.SalesAnalysisTotals
	if yearAgo != nil {
		yoyTot = &yearAgo.totals
	}
	type metricCard struct {
		label string
		value string
		delta *float64
	}
	cards := []metricCard{
		{lbl.netSales, formatMoney(current.totals.NetSalesAmount), optDelta(current.totals.NetSalesAmount, optNetSales(yoyTot))},
		{lbl.netQuantity, formatQuantity(current.totals.NetQuantity), optDelta(current.totals.NetQuantity, optNetQty(yoyTot))},
		{lbl.transactions, optionalQuantity(current.totals.TransactionCount), optPtrDelta(current.totals.TransactionCount, optTx(yoyTot))},
		{lbl.basket, basketValue(current.totals), optPtrDelta(basketNumber(&current.totals), basketNumber(yoyTot))},
	}
	cardWidth := (277.0 - 4.0*3) / 4.0
	for i, m := range cards {
		drawMetricCard(doc, 10+float64(i)*(cardWidth+4), 31, cardWidth, 24, m.label, m.value, m.delta, lbl.yearAgo)
	}
	drawComparisonPanel(doc, 10, 59, 277, 48, current, previous, yearAgo, lbl)
	drawCategoryPerformancePanel(doc, 10, 111, 277, 86, current, previous, yearAgo, lbl)
}

func drawWeeklyPages(doc *pdfDoc, weeks []analysiscore.SalesAnalysisWeek, current storePeriodView, storeID, storeLabel string, lbl labels, locale string) {
	span := current.from + " - " + current.to
	if len(weeks) > 0 {
		span = weeks[0].From + " - " + weeks[len(weeks)-1].To
	}
	drawPageHeader(doc, lbl.weeklyTitle, span, storeID, storeLabel)
	singleStore := true
	for _, w := range weeks {
		if len(w.Stores) > 1 {
			singleStore = false
			break
		}
	}
	if singleStore {
		drawWeeklyPeriodTable(doc, weeks, lbl, locale)
		return
	}
	y := contentY
	for _, w := range weeks {
		rows := weeklyStoreRows(w, lbl)
		h := 12 + 8 + float64(len(rows))*weeklyRowHeight + 6
		if y+h > contentY+contentHeight && y > contentY {
			doc.addPage()
			drawPageHeader(doc, lbl.weeklyTitle, span, storeID, storeLabel)
			y = contentY
		}
		y = drawWeeklyStoreBlock(doc, w, rows, y, h, lbl)
	}
}

func drawWeeklyPeriodTable(doc *pdfDoc, weeks []analysiscore.SalesAnalysisWeek, lbl labels, locale string) {
	columns := []float64{28, 44, 34, 34, 32, 26, 26, 26, contentWidth - 8 - 250}
	innerX := contentX + 4
	innerWidth := contentWidth - 8
	headerY := contentY + 10
	cardH := math.Min(contentHeight, 16+float64(len(weeks))*weeklyRowHeight+8)
	drawCard(doc, contentX, contentY, contentWidth, cardH)
	drawTableHeader(doc, innerX, headerY, columns, []string{
		lbl.week, lbl.period, lbl.thisWeek, lbl.lastWeek, lbl.variance, lbl.variancePercent,
		lbl.weekday, lbl.weekend, lbl.customers,
	})
	for i, w := range weeks {
		vals := w.Totals
		if len(w.Stores) > 0 {
			vals = w.Stores[0]
		}
		wkLbl := fmt.Sprintf("第%d週", i+1)
		if locale == "en" {
			wkLbl = fmt.Sprintf("Week %d", i+1)
		}
		drawWeeklyMetricRow(doc, innerX, headerY+8+float64(i)*weeklyRowHeight, innerWidth, columns,
			wkLbl, w.From+" - "+w.To, vals, false, i, 2)
	}
}

type weekRowItem struct {
	label    string
	values   analysiscore.SalesAnalysisWeekStore
	emphasis bool
}

func storeShortCode(id, label string) string {
	text := strings.ToUpper(id + " " + label)
	if m := parenCodeRe.FindStringSubmatch(text); len(m) == 2 {
		if touristCodeSet[m[1]] || containsStr(localStoreOrder, m[1]) {
			return m[1]
		}
	}
	for _, tok := range nonAlnumSplitRe.Split(text, -1) {
		if touristCodeSet[tok] || containsStr(localStoreOrder, tok) {
			return tok
		}
	}
	up := strings.ToUpper(strings.TrimSpace(id))
	if twoLetterRe.MatchString(up) {
		return up
	}
	return ""
}

func containsStr(list []string, target string) bool {
	for _, s := range list {
		if s == target {
			return true
		}
	}
	return false
}

func indexOfStr(list []string, target string) int {
	for i, s := range list {
		if s == target {
			return i
		}
	}
	return 100
}

func sumWeekStores(stores []analysiscore.SalesAnalysisWeekStore) analysiscore.SalesAnalysisWeekStore {
	var t analysiscore.SalesAnalysisWeekStore
	for _, st := range stores {
		t.SalesTW += st.SalesTW
		t.SalesLW += st.SalesLW
		t.CustomersTW += st.CustomersTW
		t.CustomersLW += st.CustomersLW
		t.WeekdaySalesTW += st.WeekdaySalesTW
		t.WeekdaySalesLW += st.WeekdaySalesLW
		t.WeekendSalesTW += st.WeekendSalesTW
		t.WeekendSalesLW += st.WeekendSalesLW
	}
	return t
}

func weeklyStoreRows(w analysiscore.SalesAnalysisWeek, lbl labels) []weekRowItem {
	var local, tourist []analysiscore.SalesAnalysisWeekStore
	for _, st := range w.Stores {
		code := storeShortCode(st.BusinessID, st.Label)
		if touristCodeSet[code] {
			tourist = append(tourist, st)
		} else {
			local = append(local, st)
		}
	}
	sortGroup := func(list []analysiscore.SalesAnalysisWeekStore, order []string) {
		sort.SliceStable(list, func(i, j int) bool {
			ai := indexOfStr(order, storeShortCode(list[i].BusinessID, list[i].Label))
			aj := indexOfStr(order, storeShortCode(list[j].BusinessID, list[j].Label))
			if ai != aj {
				return ai < aj
			}
			return compareNumericStrings(list[i].BusinessID, list[j].BusinessID) < 0
		})
	}
	sortGroup(local, localStoreOrder)
	sortGroup(tourist, touristOrder)

	storeText := func(st analysiscore.SalesAnalysisWeekStore) string {
		if st.Label != "" && st.BusinessID != "" && st.Label != st.BusinessID {
			return st.BusinessID + "  " + st.Label
		}
		if st.BusinessID != "" {
			return st.BusinessID
		}
		return st.Label
	}
	out := make([]weekRowItem, 0, len(w.Stores)+3)
	for _, st := range local {
		out = append(out, weekRowItem{label: storeText(st), values: st})
	}
	if len(local) > 0 && (len(tourist) > 0 || len(local) > 1) {
		out = append(out, weekRowItem{label: lbl.localTotal, values: sumWeekStores(local), emphasis: true})
	}
	for _, st := range tourist {
		out = append(out, weekRowItem{label: storeText(st), values: st})
	}
	if len(tourist) > 0 && (len(local) > 0 || len(tourist) > 1) {
		out = append(out, weekRowItem{label: lbl.touristTotal, values: sumWeekStores(tourist), emphasis: true})
	}
	if len(local) > 0 && len(tourist) > 0 {
		out = append(out, weekRowItem{label: lbl.allStores, values: sumWeekStores(w.Stores), emphasis: true})
	}
	return out
}

func drawWeeklyStoreBlock(doc *pdfDoc, w analysiscore.SalesAnalysisWeek, rows []weekRowItem, y, height float64, lbl labels) float64 {
	innerX := contentX + 4
	innerWidth := contentWidth - 8
	columns := []float64{52, 32, 32, 30, 26, 26, 26, innerWidth - 224}
	drawCard(doc, contentX, y, contentWidth, height)
	setText(doc, colorInk, 8)
	doc.text(w.From+" - "+w.To, innerX, y+8, alignLeft)
	headerY := y + 14
	drawTableHeader(doc, innerX, headerY, columns, []string{
		lbl.store, lbl.thisWeek, lbl.lastWeek, lbl.variance, lbl.variancePercent,
		lbl.weekday, lbl.weekend, lbl.customers,
	})
	for i, row := range rows {
		label := row.label
		if label == "" {
			label = lbl.allStores
		}
		drawWeeklyMetricRow(doc, innerX, headerY+8+float64(i)*weeklyRowHeight, innerWidth, columns,
			label, "", row.values, row.emphasis, i, 1)
	}
	return y + height + 4
}

func drawWeeklyMetricRow(
	doc *pdfDoc,
	x, rowY, innerWidth float64,
	columns []float64,
	label, detail string,
	vals analysiscore.SalesAnalysisWeekStore,
	emphasis bool,
	index, valueStart int,
) {
	if emphasis || index%2 == 0 {
		if emphasis {
			doc.setFillColor(colorTealSoft)
		} else {
			doc.setFillColor(colorSurface)
		}
		doc.roundedRect(x, rowY-4.2, innerWidth, weeklyRowHeight-0.6, 1.2, 1.2, "F")
	}
	setText(doc, colorInk, 7.2)
	doc.text(doc.fitText(label, columns[0]-3), x+2, rowY, alignLeft)
	if detail != "" && valueStart > 1 {
		setText(doc, colorSlate, 6.4)
		doc.text(doc.fitText(detail, columns[1]-3), x+columns[0]+2, rowY, alignLeft)
	}
	salesChange := calcDelta(vals.SalesTW, vals.SalesLW)
	cells := []styledCell{
		{formatMoney(vals.SalesTW), colorInk},
		{formatMoney(vals.SalesLW), colorSlate},
		{formatMoney(vals.SalesTW - vals.SalesLW), changeColor(salesChange)},
		percentCell(salesChange),
		percentCell(calcDelta(vals.WeekdaySalesTW, vals.WeekdaySalesLW)),
		percentCell(calcDelta(vals.WeekendSalesTW, vals.WeekendSalesLW)),
		percentCell(calcDelta(vals.CustomersTW, vals.CustomersLW)),
	}
	cellX := x
	for i := range valueStart {
		cellX += columns[i]
	}
	for i, cell := range cells {
		colW := columns[valueStart+i]
		setText(doc, cell.color, 6.8)
		doc.text(cell.text, cellX+colW-2, rowY, alignRight)
		cellX += colW
	}
}

func drawStoreComparisonPage(
	doc *pdfDoc,
	res *analysiscore.SalesAnalysisResult,
	stores []analysiscore.SalesAnalysisStoreSummary,
	storeID, storeLabel string,
	lbl labels,
) {
	findRawPeriod := func(key string) *analysiscore.SalesAnalysisPeriodResult {
		for i := range res.Periods {
			if res.Periods[i].Key == key {
				return &res.Periods[i]
			}
			if key == "yearAgo" && res.Periods[i].Key == "lastYear" {
				return &res.Periods[i]
			}
		}
		return nil
	}
	current := findRawPeriod("current")
	if current == nil && len(res.Periods) > 0 {
		current = &res.Periods[0]
	}
	if current == nil {
		return
	}
	drawPageHeader(doc, lbl.storeComparison, current.From+" - "+current.To, storeID, storeLabel)
	previous := findRawPeriod("previous")
	yearAgo := findRawPeriod("yearAgo")

	lookupTotals := func(p *analysiscore.SalesAnalysisPeriodResult, bizID string) *analysiscore.SalesAnalysisTotals {
		if p == nil {
			return nil
		}
		for i := range p.Stores {
			if p.Stores[i].BusinessID == bizID {
				return &p.Stores[i].Totals
			}
		}
		return nil
	}
	type storeRow struct {
		id, label string
		cur, prev *float64
		yoy       *float64
		tx        *float64
		basket    *float64
	}
	rows := make([]storeRow, 0, len(stores))
	for _, st := range stores {
		ct := lookupTotals(current, st.BusinessID)
		pt := lookupTotals(previous, st.BusinessID)
		yt := lookupTotals(yearAgo, st.BusinessID)
		r := storeRow{id: st.BusinessID, label: st.Label}
		if ct != nil {
			v := ct.NetSalesAmount
			r.cur = &v
			r.tx = ct.TransactionCount
			r.basket = basketNumber(ct)
		}
		if pt != nil {
			v := pt.NetSalesAmount
			r.prev = &v
		}
		if yt != nil {
			v := yt.NetSalesAmount
			r.yoy = &v
		}
		rows = append(rows, r)
	}
	sort.Slice(rows, func(i, j int) bool {
		vi, vj := 0.0, 0.0
		if rows[i].cur != nil {
			vi = *rows[i].cur
		}
		if rows[j].cur != nil {
			vj = *rows[j].cur
		}
		if vi != vj {
			return vi > vj
		}
		return compareNumericStrings(rows[i].id, rows[j].id) < 0
	})

	innerX := contentX + 4
	tableY := contentY + 18
	innerWidth := contentWidth - 8
	columns := []float64{70, 32, 32, 32, 26, 30, 26, innerWidth - 248}
	rowsPerPage := max(1, int(math.Floor((contentHeight-28)/5.8)))

	for offset := 0; offset < len(rows); offset += rowsPerPage {
		if offset > 0 {
			doc.addPage()
			drawPageHeader(doc, lbl.storeComparison, current.From+" - "+current.To, storeID, storeLabel)
		}
		chunk := rows[offset:min(offset+rowsPerPage, len(rows))]
		drawCard(doc, contentX, contentY, contentWidth, contentHeight)
		drawPanelTitle(doc, contentX, contentY, contentWidth, lbl.storeComparison)
		drawTableHeader(doc, innerX, tableY, columns, []string{
			lbl.store, lbl.current, lbl.previous, lbl.yearAgo,
			lbl.vsPrevious, lbl.vsYearAgo, lbl.transactions, lbl.basket,
		})
		rowH := math.Min(7.2, math.Max(5.4, (contentHeight-28)/math.Max(float64(len(chunk)), 1)))
		for i, r := range chunk {
			rowY := tableY + 8.4 + float64(i)*rowH
			if rowY > contentY+contentHeight-6 {
				break
			}
			if i%2 == 0 {
				doc.setFillColor(colorSurface)
				doc.roundedRect(innerX, rowY-4.2, innerWidth, rowH-0.6, 1.2, 1.2, "F")
			}
			name := r.id
			if r.label != "" && r.label != r.id {
				name = r.id + "  " + r.label
			}
			setText(doc, colorInk, 6.6)
			doc.text(doc.fitText(name, columns[0]-3), innerX+2, rowY, alignLeft)
			vals := []styledCell{
				{optMoney(r.cur), colorInk},
				{optMoney(r.prev), colorSlate},
				{optMoney(r.yoy), colorSlate},
				percentCell(optPtrDelta(r.cur, r.prev)),
				percentCell(optPtrDelta(r.cur, r.yoy)),
				{optionalQuantity(r.tx), colorSlate},
				{optMoney(r.basket), colorSlate},
			}
			cellX := innerX + columns[0]
			for j, v := range vals {
				setText(doc, v.color, 6.4)
				doc.text(v.text, cellX+columns[j+1]-2, rowY, alignRight)
				cellX += columns[j+1]
			}
		}
	}
}

func drawOverallRankingsPage(doc *pdfDoc, current storePeriodView, storeID, storeLabel string, lbl labels, rankingLimit int, title string) {
	limit := NormalizeRankingLimit(rankingLimit)
	compact := limit > 16
	sales := current.topAmount
	if len(sales) > limit {
		sales = sales[:limit]
	}
	qty := current.topQuantity
	if len(qty) > limit {
		qty = qty[:limit]
	}
	capRows := RankingPanelCapacity(159, limit)
	maxLen := max(len(sales), len(qty), 1)
	pages := max(1, (maxLen+capRows-1)/capRows)
	for p := range pages {
		if p > 0 {
			doc.addPage()
		}
		drawPageHeader(doc, title, current.from+" - "+current.to, storeID, storeLabel)
		from := p * capRows
		toS := min(from+capRows, len(sales))
		toQ := min(from+capRows, len(qty))
		var sliceS, sliceQ []analysiscore.SalesAnalysisRankedItem
		if from < toS {
			sliceS = sales[from:toS]
		}
		if from < toQ {
			sliceQ = qty[from:toQ]
		}
		drawRankingPanel(doc, 10, 31, 136.5, 159, lbl.topSales, sliceS, true, lbl, compact, from)
		drawRankingPanel(doc, 150.5, 31, 136.5, 159, lbl.topQuantity, sliceQ, false, lbl, compact, from)
	}
}

func drawRankingPanel(
	doc *pdfDoc,
	x, y, width, height float64,
	title string,
	items []analysiscore.SalesAnalysisRankedItem,
	byAmount bool,
	lbl labels,
	compact bool,
	rankOffset int,
) {
	drawCard(doc, x, y, width, height)
	drawPanelTitle(doc, x, y, width, title)
	innerX := x + 4
	headerY := y + 19
	columns := []float64{8, width - 79, 34, 29}
	firstOffset := 8.0
	rowH := 8.55
	barH := 7.7
	barOff := 4.7
	if compact {
		firstOffset = 6.0
		rowH = 5.35
		barH = 4.8
		barOff = 3.2
	}
	drawTableHeader(doc, innerX, headerY, columns, []string{"#", lbl.product, lbl.amount, lbl.quantity})
	for i, it := range items {
		rowY := headerY + firstOffset + float64(i)*rowH
		if i%2 == 0 {
			doc.setFillColor(colorSurface)
			doc.roundedRect(innerX, rowY-barOff, width-8, barH, 1.2, 1.2, "F")
		}
		rank := rankOffset + i
		rankColor := colorSlate
		if rank < 3 {
			rankColor = colorTeal
		}
		rankSize := 7.0
		nameSize := 6.8
		valSize := 6.8
		if compact {
			rankSize = 6.2
			nameSize = 6.2
			valSize = 6.2
		}
		setText(doc, rankColor, rankSize)
		doc.text(strconv.Itoa(rank+1), innerX+2, rowY, alignLeft)
		name := strings.TrimSpace(it.Name)
		if name == "" {
			name = strings.TrimSpace(it.Code)
		}
		setText(doc, colorInk, nameSize)
		nameY := rowY - 1.1
		if compact {
			nameY = rowY
		}
		doc.text(doc.fitText(name, columns[1]-3), innerX+columns[0]+1, nameY, alignLeft)
		if !compact {
			setText(doc, colorSlate, 5.3)
			var metaParts []string
			if it.Code != "" {
				metaParts = append(metaParts, it.Code)
			}
			if it.Brand != "" {
				metaParts = append(metaParts, it.Brand)
			}
			if len(metaParts) > 0 {
				doc.text(doc.fitText(strings.Join(metaParts, " / "), columns[1]-3), innerX+columns[0]+1, rowY+2.3, alignLeft)
			}
		}
		amountX := innerX + columns[0] + columns[1] + columns[2] - 2
		qtyX := innerX + columns[0] + columns[1] + columns[2] + columns[3] - 2
		valY := rowY + 0.7
		if compact {
			valY = rowY
		}
		amtClr, qtyClr := colorSlate, colorInk
		if byAmount {
			amtClr, qtyClr = colorInk, colorSlate
		}
		setText(doc, amtClr, valSize)
		doc.text(compactMoney(it.Amount), amountX, valY, alignRight)
		setText(doc, qtyClr, valSize)
		doc.text(formatQuantity(it.Quantity), qtyX, valY, alignRight)
	}
}

func drawFocusPage(doc *pdfDoc, yearAgoNext storePeriodView, storeID, storeLabel string, lbl labels, title string) {
	drawPageHeader(doc, title, yearAgoNext.from+" - "+yearAgoNext.to, storeID, storeLabel)
	groups := yearAgoNext.focusGroups
	if len(groups) == 0 {
		return
	}
	titles := map[string]string{
		"health": lbl.focusHealth,
		"skin":   lbl.focusSkin,
		"pc":     lbl.focusPC,
	}
	cardW := (277.0 - 4.0*2) / 3.0
	for start := 0; start < len(groups); start += 3 {
		if start > 0 {
			doc.addPage()
			drawPageHeader(doc, title, yearAgoNext.from+" - "+yearAgoNext.to, storeID, storeLabel)
		}
		slice := groups[start:min(start+3, len(groups))]
		for i, g := range slice {
			gTitle := strings.TrimSpace(g.Name)
			if gTitle == "" {
				gTitle = titles[g.ID]
			}
			if gTitle == "" {
				gTitle = g.ID
			}
			drawFocusGroupCard(doc, 10+float64(i)*(cardW+4), 30, cardW, 160, gTitle, g, lbl)
		}
	}
}

func drawFocusGroupCard(doc *pdfDoc, x, y, width, height float64, title string, g analysiscore.SalesAnalysisFocusGroup, lbl labels) {
	drawCard(doc, x, y, width, height)
	doc.setFillColor(colorTealSoft)
	doc.roundedRect(x, y, width, 11, 2, 2, "F")
	setText(doc, colorInk, 8)
	doc.text(doc.fitText(title, width-8), x+4, y+7.2, alignLeft)
	drawFocusList(doc, x+3, y+16, width-6, lbl.focusSales, g.Sales, true, lbl)
	drawFocusList(doc, x+3, y+88, width-6, lbl.focusQuantity, g.Quantity, false, lbl)
}

func drawFocusList(doc *pdfDoc, x, y, width float64, title string, items []analysiscore.SalesAnalysisFocusProduct, byAmount bool, lbl labels) {
	setText(doc, colorTeal, 6.4)
	doc.text(title, x, y, alignLeft)
	headerY := y + 5
	columns := []float64{6, width - 40, 18, 16}
	totalW := width
	setText(doc, colorSlate, 5.2)
	doc.text("#", x+1, headerY, alignLeft)
	doc.text(lbl.product, x+columns[0]+1, headerY, alignLeft)
	pHdr, sHdr := lbl.quantity, lbl.amount
	if byAmount {
		pHdr, sHdr = lbl.amount, lbl.quantity
	}
	doc.text(pHdr, x+columns[0]+columns[1]+columns[2]-1, headerY, alignRight)
	doc.text(sHdr, x+totalW-1, headerY, alignRight)
	doc.setDrawColor(colorLine)
	doc.setLineWidth(0.25)
	doc.line(x, headerY+1.4, x+width, headerY+1.4)

	rows := items
	if len(rows) > 8 {
		rows = rows[:8]
	}
	if len(rows) == 0 {
		setText(doc, colorSlate, 6)
		doc.text("-", x+width/2, headerY+16, alignCenter)
		return
	}
	for i, it := range rows {
		rowY := headerY + 6 + float64(i)*6.6
		if i%2 == 0 {
			doc.setFillColor(colorSurface)
			doc.rect(x, rowY-3.6, width, 6.2, "F")
		}
		rc := colorSlate
		if i < 3 {
			rc = colorTeal
		}
		setText(doc, rc, 5.6)
		doc.text(strconv.Itoa(i+1), x+1, rowY, alignLeft)
		name := strings.TrimSpace(it.Name)
		if name == "" {
			name = strings.TrimSpace(it.Code)
		}
		setText(doc, colorInk, 5.8)
		doc.text(doc.fitText(name, columns[1]-2), x+columns[0]+1, rowY, alignLeft)
		prim := formatQuantity(it.Quantity)
		sec := compactMoney(it.Amount)
		if byAmount {
			prim = compactMoney(it.Amount)
			sec = formatQuantity(it.Quantity)
		}
		setText(doc, colorInk, 5.6)
		doc.text(prim, x+columns[0]+columns[1]+columns[2]-1, rowY, alignRight)
		setText(doc, colorSlate, 5.3)
		doc.text(sec, x+totalW-1, rowY, alignRight)
	}
}

func drawCategoryRankingPage(
	doc *pdfDoc,
	period storePeriodView,
	storeID, storeLabel string,
	byAmount bool,
	lbl labels,
	rankingLimit int,
	titleFor func(string) string,
) {
	metricLbl := lbl.quantityRanking
	groups := period.quantityGroups
	if byAmount {
		metricLbl = lbl.salesRanking
		groups = period.amountGroups
	}
	title := titleFor(period.label + " - " + metricLbl)
	if len(groups) == 0 {
		drawPageHeader(doc, title, period.from+" - "+period.to, storeID, storeLabel)
		return
	}
	limit := NormalizeRankingLimit(rankingLimit)
	cardsPerPage := CategoryRankingCardsPerPage(limit)
	rowLimit := max(1, CategoryRankingCardRowLimit(limit))
	chunks := expandCategoryCards(groups, limit, rowLimit)
	var total float64
	for _, g := range groups {
		if byAmount {
			total += g.Amount
		} else {
			total += g.Quantity
		}
	}
	for off := 0; off < len(chunks); off += cardsPerPage {
		if off > 0 {
			doc.addPage()
		}
		drawPageHeader(doc, title, period.from+" - "+period.to, storeID, storeLabel)
		pageChunks := chunks[off:min(off+cardsPerPage, len(chunks))]
		slots := categoryRankingCardSlots(len(pageChunks))
		for i, ch := range pageChunks {
			slot := slots[i]
			val := ch.group.Quantity
			if byAmount {
				val = ch.group.Amount
			}
			var share *float64
			if total != 0 && isFinite(val) && isFinite(total) {
				s := val / total
				share = &s
			}
			drawCategoryCard(doc, slot.x, slot.y, slot.width, slot.height, ch.group, byAmount, lbl, ch.rankOffset, share)
		}
	}
}

func expandCategoryCards(groups []analysiscore.SalesAnalysisCategoryGroup, limit, rowsPerCard int) []categoryCardChunk {
	var out []categoryCardChunk
	for _, g := range groups {
		items := g.Items
		if len(items) > limit {
			items = items[:limit]
		}
		if len(items) == 0 {
			continue
		}
		for off := 0; off < len(items); off += rowsPerCard {
			cp := g
			cp.Items = items[off:min(off+rowsPerCard, len(items))]
			out = append(out, categoryCardChunk{group: cp, rankOffset: off})
		}
	}
	return out
}

func categoryRankingCardSlots(count int) []cardSlot {
	if count <= 0 {
		return nil
	}
	x, y, w, h := contentX, contentY, contentWidth, contentHeight
	if count <= 3 {
		cw := (w - cardGap*float64(count-1)) / float64(count)
		slots := make([]cardSlot, count)
		for i := range count {
			slots[i] = cardSlot{x + float64(i)*(cw+cardGap), y, cw, h}
		}
		return slots
	}
	if count == 4 {
		cw := (w - cardGap) / 2
		ch := (h - cardGap) / 2
		return []cardSlot{
			{x, y, cw, ch},
			{x + cw + cardGap, y, cw, ch},
			{x, y + ch + cardGap, cw, ch},
			{x + cw + cardGap, y + ch + cardGap, cw, ch},
		}
	}
	firstRow := 3
	secondRow := count - firstRow
	topW := (w - cardGap*2) / 3
	ch := (h - cardGap) / 2
	slots := make([]cardSlot, 0, count)
	for i := range firstRow {
		slots = append(slots, cardSlot{x + float64(i)*(topW+cardGap), y, topW, ch})
	}
	botW := (w - cardGap*float64(secondRow-1)) / float64(secondRow)
	for i := range secondRow {
		slots = append(slots, cardSlot{x + float64(i)*(botW+cardGap), y + ch + cardGap, botW, ch})
	}
	return slots
}

func drawCategoryCard(
	doc *pdfDoc,
	x, y, width, height float64,
	g analysiscore.SalesAnalysisCategoryGroup,
	byAmount bool,
	lbl labels,
	rankOffset int,
	share *float64,
) {
	drawCard(doc, x, y, width, height)
	doc.setFillColor(colorTealSoft)
	doc.roundedRect(x, y, width, 11, 2, 2, "F")
	setText(doc, colorInk, 7.7)
	doc.text(doc.fitText(categoryLabel(g), width-48), x+3, y+7.1, alignLeft)
	setText(doc, colorTeal, 6.6)
	metricTxt := formatQuantity(g.Quantity)
	if byAmount {
		metricTxt = compactMoney(g.Amount)
	}
	right := metricTxt
	if share != nil {
		right = fmt.Sprintf("%s  %.1f%%", metricTxt, *share*100)
	}
	doc.text(doc.fitText(right, 44), x+width-3, y+7.1, alignRight)

	rowH, nameSize, numSize, rowLimit := CategoryCardRowMetrics(height)
	innerX := x + 2.5
	columns := []float64{6, width - 50, 23, 16}
	headerY := y + 15
	setText(doc, colorSlate, 5.3)
	doc.text("#", innerX+1, headerY, alignLeft)
	doc.text(lbl.product, innerX+columns[0]+1, headerY, alignLeft)
	pHdr, sHdr := lbl.quantity, lbl.amount
	if byAmount {
		pHdr, sHdr = lbl.amount, lbl.quantity
	}
	doc.text(pHdr, innerX+columns[0]+columns[1]+columns[2]-1, headerY, alignRight)
	doc.text(sHdr, innerX+columns[0]+columns[1]+columns[2]+columns[3]-1, headerY, alignRight)
	doc.setDrawColor(colorLine)
	doc.setLineWidth(0.25)
	doc.line(innerX, headerY+1.6, x+width-2.5, headerY+1.6)

	bottom := y + height - 2.2
	items := g.Items
	if len(items) > rowLimit {
		items = items[:rowLimit]
	}
	for i, it := range items {
		rowY := headerY + 5.2 + float64(i)*rowH
		if rowY > bottom {
			break
		}
		if i%2 == 0 {
			doc.setFillColor(colorSurface)
			doc.rect(innerX, rowY-2.5, width-5, rowH-0.17, "F")
		}
		rank := rankOffset + i
		rc := colorSlate
		if rank < 3 {
			rc = colorTeal
		}
		setText(doc, rc, 5.5)
		doc.text(strconv.Itoa(rank+1), innerX+1, rowY, alignLeft)
		name := strings.TrimSpace(it.Name)
		if name == "" {
			name = strings.TrimSpace(it.Code)
		}
		setText(doc, colorInk, nameSize)
		doc.text(doc.fitText(name, columns[1]-2), innerX+columns[0]+1, rowY, alignLeft)
		prim := formatQuantity(it.Quantity)
		sec := compactMoney(it.Amount)
		if byAmount {
			prim = compactMoney(it.Amount)
			sec = formatQuantity(it.Quantity)
		}
		setText(doc, colorInk, numSize)
		doc.text(prim, innerX+columns[0]+columns[1]+columns[2]-1, rowY, alignRight)
		setText(doc, colorSlate, 5.3)
		doc.text(sec, innerX+columns[0]+columns[1]+columns[2]+columns[3]-1, rowY, alignRight)
	}
}

func appendGroupSummaryPages(
	doc *pdfDoc,
	in ReportInput,
	storeID, storeLabel string,
	current storePeriodView,
	lbl labels,
	footers *[]footerChapter,
) {
	type groupRow struct {
		name           string
		cur, prev, yoy *float64
	}
	rows := make([]groupRow, 0, len(in.ExtraChapters))
	findMemoTotals := func(m *analysiscore.SalesAnalysisReportMemo, key string) *float64 {
		if m == nil {
			return nil
		}
		for _, p := range m.Periods {
			if (p.Key == key || (key == "yearAgo" && p.Key == "lastYear")) && p.Totals != nil {
				v := p.Totals.NetSalesAmount
				return &v
			}
		}
		return nil
	}
	for _, ch := range in.ExtraChapters {
		rows = append(rows, groupRow{
			name: ch.Scope.GroupName,
			cur:  findMemoTotals(ch.Memo, "current"),
			prev: findMemoTotals(ch.Memo, "previous"),
			yoy:  findMemoTotals(ch.Memo, "yearAgo"),
		})
	}
	if len(rows) == 0 {
		return
	}
	doc.addPage()
	start := doc.pageCount()
	span := current.from + " - " + current.to
	for off := 0; off < len(rows); off += groupSummaryPerPage {
		if off > 0 {
			doc.addPage()
		}
		chunk := rows[off:min(off+groupSummaryPerPage, len(rows))]
		drawPageHeader(doc, lbl.groupSummary, span, storeID, storeLabel)
		drawCard(doc, contentX, contentY, contentWidth, contentHeight)
		drawPanelTitle(doc, contentX, contentY, contentWidth, lbl.groupSummary)
		innerX := contentX + 4
		tableY := contentY + 18
		innerWidth := contentWidth - 8
		columns := []float64{92, 38, 38, 32, 38, innerWidth - 238}
		drawTableHeader(doc, innerX, tableY, columns, []string{
			lbl.group, lbl.current, lbl.previous, lbl.vsPrevious, lbl.yearAgo, lbl.vsYearAgo,
		})
		for i, r := range chunk {
			rowY := tableY + 9.4 + float64(i)*8.6
			if i%2 == 0 {
				doc.setFillColor(colorSurface)
				doc.roundedRect(innerX, rowY-5, innerWidth, 8, 1.2, 1.2, "F")
			}
			setText(doc, colorInk, 7.6)
			doc.text(doc.fitText(r.name, columns[0]-4), innerX+2, rowY, alignLeft)
			vals := []styledCell{
				{optMoney(r.cur), colorInk},
				{optMoney(r.prev), colorSlate},
				percentCell(optPtrDelta(r.cur, r.prev)),
				{optMoney(r.yoy), colorSlate},
				percentCell(optPtrDelta(r.cur, r.yoy)),
			}
			cellX := innerX + columns[0]
			for j, v := range vals {
				setText(doc, v.color, 7.1)
				doc.text(v.text, cellX+columns[j+1]-2, rowY, alignRight)
				cellX += columns[j+1]
			}
		}
	}
	*footers = append(*footers, footerChapter{start: start, end: doc.pageCount(), label: lbl.groupSummary})
}

func drawComparisonPanel(
	doc *pdfDoc,
	x, y, width, height float64,
	current storePeriodView,
	previous, yearAgo *storePeriodView,
	lbl labels,
) {
	drawCard(doc, x, y, width, height)
	drawPanelTitle(doc, x, y, width, lbl.comparison)
	innerX := x + 4
	tableY := y + 18
	innerWidth := width - 8
	columns := []float64{40, 48, 46, 46, 42, innerWidth - 222}
	drawTableHeader(doc, innerX, tableY, columns, []string{
		lbl.metric, lbl.current, lbl.previous, lbl.yearAgo, lbl.vsPrevious, lbl.vsYearAgo,
	})
	var prevTot, yoyTot *analysiscore.SalesAnalysisTotals
	if previous != nil {
		prevTot = &previous.totals
	}
	if yearAgo != nil {
		yoyTot = &yearAgo.totals
	}
	type compRow struct {
		label         string
		cur, prev, yr *float64
		format        func(float64) string
	}
	curS := current.totals.NetSalesAmount
	curQ := current.totals.NetQuantity
	rows := []compRow{
		{lbl.netSales, &curS, optNetSales(prevTot), optNetSales(yoyTot), formatMoney},
		{lbl.netQuantity, &curQ, optNetQty(prevTot), optNetQty(yoyTot), formatQuantity},
		{lbl.transactions, current.totals.TransactionCount, optTx(prevTot), optTx(yoyTot), formatQuantity},
		{lbl.basket, basketNumber(&current.totals), basketNumber(prevTot), basketNumber(yoyTot), formatMoney},
	}
	for i, r := range rows {
		rowY := tableY + 8.2 + float64(i)*6.6
		if i%2 == 0 {
			doc.setFillColor(colorSurface)
			doc.roundedRect(innerX, rowY-4.2, innerWidth, 6.2, 1.2, 1.2, "F")
		}
		cellX := innerX
		setText(doc, colorInk, 7.4)
		doc.text(doc.fitText(r.label, columns[0]-3), cellX+2, rowY, alignLeft)
		cellX += columns[0]
		vals := []*float64{r.cur, r.prev, r.yr}
		for j, v := range vals {
			clr := colorSlate
			if j == 0 {
				clr = colorInk
			}
			setText(doc, clr, 7.2)
			txt := "-"
			if v != nil {
				txt = r.format(*v)
			}
			doc.text(txt, cellX+columns[j+1]-2, rowY, alignRight)
			cellX += columns[j+1]
		}
		for j, d := range []*float64{optPtrDelta(r.cur, r.prev), optPtrDelta(r.cur, r.yr)} {
			cell := percentCell(d)
			setText(doc, cell.color, 7.2)
			doc.text(cell.text, cellX+columns[4+j]-2, rowY, alignRight)
			cellX += columns[4+j]
		}
	}
}

func drawCategoryPerformancePanel(
	doc *pdfDoc,
	x, y, width, height float64,
	current storePeriodView,
	previous, yearAgo *storePeriodView,
	lbl labels,
) {
	drawCard(doc, x, y, width, height)
	drawPanelTitle(doc, x, y, width, lbl.categoryPerformance)
	allCur := current.amountGroups
	if len(allCur) == 0 {
		return
	}
	curTop := allCur
	if len(curTop) > 6 {
		curTop = curTop[:6]
	}
	var prevGroups, yoyGroups []analysiscore.SalesAnalysisCategoryGroup
	if previous != nil {
		prevGroups = previous.amountGroups
	}
	if yearAgo != nil {
		yoyGroups = yearAgo.amountGroups
	}
	prevMap := make(map[string]float64, len(prevGroups))
	for _, g := range prevGroups {
		prevMap[g.ID] = g.Amount
	}
	yoyMap := make(map[string]float64, len(yoyGroups))
	for _, g := range yoyGroups {
		yoyMap[g.ID] = g.Amount
	}
	curTot := sumCategoryAmounts(allCur)
	prevTot := sumCategoryAmounts(prevGroups)
	yoyTot := sumCategoryAmounts(yoyGroups)

	innerX := x + 4
	tableY := y + 18
	innerWidth := width - 8
	columns := []float64{88, 42, 42, 32, 42, innerWidth - 246}
	drawTableHeader(doc, innerX, tableY, columns, []string{
		lbl.category, lbl.current, lbl.previous, lbl.vsPrevious, lbl.yearAgo, lbl.vsYearAgo,
	})
	for i, g := range curTop {
		rowY := tableY + 10 + float64(i)*10.6
		if i%2 == 0 {
			doc.setFillColor(colorSurface)
			doc.roundedRect(innerX, rowY-5.2, innerWidth, 10, 1.2, 1.2, "F")
		}
		setText(doc, colorInk, 7.4)
		doc.text(doc.fitText(categoryLabel(g), columns[0]-4), innerX+2, rowY, alignLeft)

		var prevAmt, yoyAmt *float64
		if v, ok := prevMap[g.ID]; ok {
			vv := v
			prevAmt = &vv
		}
		if v, ok := yoyMap[g.ID]; ok {
			vv := v
			yoyAmt = &vv
		}
		curAmt := g.Amount
		cellX := innerX + columns[0]

		// Current
		setText(doc, colorInk, 7.1)
		doc.text(formatMoney(curAmt), cellX+columns[1]-2, rowY, alignRight)
		setText(doc, colorSlate, 5.8)
		doc.text(shareText(&curAmt, curTot), cellX+columns[1]-2, rowY+3.6, alignRight)
		cellX += columns[1]

		// Previous
		setText(doc, colorSlate, 7.1)
		doc.text(optMoney(prevAmt), cellX+columns[2]-2, rowY, alignRight)
		setText(doc, colorSlate, 5.8)
		doc.text(shareText(prevAmt, prevTot), cellX+columns[2]-2, rowY+3.6, alignRight)
		cellX += columns[2]

		// vs Previous
		vp := percentCell(optPtrDelta(&curAmt, prevAmt))
		setText(doc, vp.color, 7.1)
		doc.text(vp.text, cellX+columns[3]-2, rowY, alignRight)
		cellX += columns[3]

		// Year ago
		setText(doc, colorSlate, 7.1)
		doc.text(optMoney(yoyAmt), cellX+columns[4]-2, rowY, alignRight)
		setText(doc, colorSlate, 5.8)
		doc.text(shareText(yoyAmt, yoyTot), cellX+columns[4]-2, rowY+3.6, alignRight)
		cellX += columns[4]

		// vs Year ago
		vy := percentCell(optPtrDelta(&curAmt, yoyAmt))
		setText(doc, vy.color, 7.1)
		doc.text(vy.text, cellX+columns[5]-2, rowY, alignRight)
	}
}

func drawPageHeader(doc *pdfDoc, title, period, storeID, storeLabel string) {
	doc.setFillColor(colorSurface)
	doc.rect(0, 0, pageWidth, 24, "F")
	doc.setFillColor(colorTeal)
	doc.rect(0, 0, 4, 24, "F")
	setText(doc, colorTeal, 6.5)
	doc.text("RTA SALES", 10, 8, alignLeft)
	setText(doc, colorInk, 15)
	doc.text(doc.fitText(title, 165), 10, 18, alignLeft)
	setText(doc, colorInk, 9)
	doc.text(doc.fitText(storeLabel, 78), 287, 10, alignRight)
	setText(doc, colorSlate, 7)
	doc.text(storeID+"  |  "+period, 287, 18, alignRight)
}

func drawMetricCard(doc *pdfDoc, x, y, width, height float64, label, value string, change *float64, compLabel string) {
	drawCard(doc, x, y, width, height)
	doc.setFillColor(colorTeal)
	doc.roundedRect(x, y, width, 2.1, 1.5, 1.5, "F")
	setText(doc, colorSlate, 7.2)
	doc.text(label, x+4, y+8, alignLeft)
	setText(doc, colorInk, 14)
	doc.text(doc.fitText(value, width-8), x+4, y+18, alignLeft)
	if change != nil {
		clr := colorPositive
		if *change < 0 {
			clr = colorNegative
		}
		setText(doc, clr, 6.4)
		doc.text(compLabel+" "+formatPercent(*change), x+width-4, y+8, alignRight)
	}
}

func drawPanelTitle(doc *pdfDoc, x, y, width float64, title string) {
	setText(doc, colorInk, 9.5)
	doc.text(doc.fitText(title, width-10), x+4, y+10, alignLeft)
	doc.setFillColor(colorTeal)
	doc.roundedRect(x+4, y+13.5, 19, 1.5, 0.75, 0.75, "F")
}

func drawTableHeader(doc *pdfDoc, x, y float64, columns []float64, headers []string) {
	setText(doc, colorSlate, 6)
	curX := x
	var sum float64
	for i, h := range headers {
		if i == 0 {
			doc.text(h, curX+2, y, alignLeft)
		} else {
			doc.text(h, curX+columns[i]-2, y, alignRight)
		}
		curX += columns[i]
		sum += columns[i]
	}
	doc.setDrawColor(colorLine)
	doc.setLineWidth(0.25)
	doc.line(x, y+2.2, x+sum, y+2.2)
}

func drawCard(doc *pdfDoc, x, y, width, height float64) {
	doc.setFillColor(colorWhite)
	doc.setDrawColor(colorLine)
	doc.setLineWidth(0.25)
	doc.roundedRect(x, y, width, height, 2.2, 2.2, "FD")
}

func drawPartialNotice(doc *pdfDoc, message string) {
	doc.setFillColor(colorWarnBG)
	doc.rect(0, 24, pageWidth, 5.2, "F")
	setText(doc, colorNegative, 6.3)
	doc.text(doc.fitText(message, contentWidth), contentX, 27.7, alignLeft)
}

func drawInfoStrip(doc *pdfDoc, message string) {
	doc.setFillColor(colorTealSoft)
	doc.rect(0, 24, pageWidth, 5.2, "F")
	setText(doc, colorTeal, 6.2)
	doc.text(doc.fitText(message, contentWidth), contentX, 27.7, alignLeft)
}

func addFooters(doc *pdfDoc, storeID string, chapters []footerChapter, partial string) {
	pages := doc.pageCount()
	for page := 1; page <= pages; page++ {
		doc.setPage(page)
		suffix := ""
		for _, ch := range chapters {
			if page >= ch.start && page <= ch.end && ch.label != "" {
				suffix = "  |  " + ch.label
				break
			}
		}
		note := ""
		if partial != "" {
			note = "  |  " + partial
		}
		doc.setDrawColor(colorLine)
		doc.setLineWidth(0.25)
		doc.line(10, 199.5, 287, 199.5)
		setText(doc, colorSlate, 6)
		doc.text(doc.fitText("RTA Sales Analysis  |  "+storeID+suffix+note, 220), 10, 204, alignLeft)
		doc.text(fmt.Sprintf("Page %d / %d", page, pages), 287, 204, alignRight)
	}
}

func setText(doc *pdfDoc, color rgb, sizePt float64) {
	doc.setTextColor(color)
	doc.setFontSize(sizePt)
}

// ---------------- Formatting & labels ----------------

type styledCell struct {
	text  string
	color rgb
}

func reportLabels(locale string, rankingLimit int) labels {
	limit := NormalizeRankingLimit(rankingLimit)
	if locale == "en" {
		return labels{
			title: "Store sales analysis", summary: "Sales summary",
			netSales: "Net sales", netQuantity: "Net quantity", transactions: "Transactions", basket: "Average basket",
			comparison: "Performance comparison", metric: "Metric", current: "Current", previous: "Previous", yearAgo: "Year ago",
			vsPrevious: "vs previous", vsYearAgo: "vs year ago",
			focusTitle: "Watch next", focusHealth: "Health", focusSkin: "Skin", focusPC: "Personal care",
			focusSales: "Top 10 by sales", focusQuantity: "Top 10 by quantity",
			categoryPerformance: "Category performance", category: "Category",
			topSales: fmt.Sprintf("Top %d by sales", limit), topQuantity: fmt.Sprintf("Top %d by quantity", limit),
			salesRanking: "Category sales ranking", quantityRanking: "Category quantity ranking",
			product: "Product", amount: "Sales", quantity: "Qty", uncategorized: "Uncategorized",
			allStores: "All stores", localTotal: "Local total", touristTotal: "Tourist total",
			storeComparison: "Store comparison", store: "Store",
			groupSummary: "Group summary", group: "Group",
			weeklyTitle: "Weekly sales change", week: "Week", period: "Period",
			thisWeek: "This week", lastWeek: "Last week", variance: "Var", variancePercent: "Var %",
			weekday: "Weekday", weekend: "Weekend", customers: "Txns",
			partial: "Some data is incomplete; missing values are not zero sales",
		}
	}
	return labels{
		title: "門店銷售分析", summary: "銷售摘要",
		netSales: "淨銷售額", netQuantity: "淨銷售數量", transactions: "交易次數", basket: "客單價",
		comparison: "銷售表現", metric: "指標", current: "本期", previous: "上期", yearAgo: "去年同期",
		vsPrevious: "較上期", vsYearAgo: "較去年同期",
		focusTitle: "接下來關注", focusHealth: "保健", focusSkin: "護膚", focusPC: "個護",
		focusSales: "銷售額 Top 10", focusQuantity: "銷量 Top 10",
		categoryPerformance: "分類表現", category: "分類",
		topSales: fmt.Sprintf("銷售額 Top %d", limit), topQuantity: fmt.Sprintf("銷量 Top %d", limit),
		salesRanking: "分類商品銷售排行", quantityRanking: "分類商品銷量排行",
		product: "商品", amount: "銷售額", quantity: "銷量", uncategorized: "未分類",
		allStores: "全部門店", localTotal: "本地合計", touristTotal: "旅客合計",
		storeComparison: "門店比較", store: "門店",
		groupSummary: "群組總結", group: "群組",
		weeklyTitle: "每週銷售變化", week: "週次", period: "分析期間",
		thisWeek: "本週", lastWeek: "上週", variance: "差異", variancePercent: "差異 %",
		weekday: "平日", weekend: "週末", customers: "交易",
		partial: "部分資料尚未完成，缺值不代表零銷售",
	}
}

func weeksForReport(weeks []analysiscore.SalesAnalysisWeek, storeID string, combined bool) []analysiscore.SalesAnalysisWeek {
	if combined {
		return weeks
	}
	var out []analysiscore.SalesAnalysisWeek
	for _, w := range weeks {
		for _, st := range w.Stores {
			if st.BusinessID == storeID {
				cp := w
				cp.Stores = []analysiscore.SalesAnalysisWeekStore{st}
				cp.Totals = st
				out = append(out, cp)
				break
			}
		}
	}
	return out
}

func categoryLabel(g analysiscore.SalesAnalysisCategoryGroup) string {
	code := strings.TrimSpace(g.Code)
	name := strings.TrimSpace(g.Name)
	if code == "" {
		return name
	}
	if name == "" {
		return code
	}
	return code + "  " + name
}

func sumCategoryAmounts(groups []analysiscore.SalesAnalysisCategoryGroup) float64 {
	var total float64
	for _, g := range groups {
		total += g.Amount
	}
	return total
}

func shareText(v *float64, total float64) string {
	if v == nil || total == 0 || !isFinite(*v) || !isFinite(total) {
		return "-"
	}
	return fmt.Sprintf("%.1f%%", (*v/total)*100)
}

func percentCell(d *float64) styledCell {
	if d == nil {
		return styledCell{"-", colorSlate}
	}
	clr := colorPositive
	if *d < 0 {
		clr = colorNegative
	}
	return styledCell{formatPercent(*d), clr}
}

func changeColor(d *float64) rgb {
	if d == nil || *d == 0 {
		return colorSlate
	}
	if *d > 0 {
		return colorPositive
	}
	return colorNegative
}

func calcDelta(cur, base float64) *float64 {
	if base == 0 || !isFinite(cur) || !isFinite(base) {
		return nil
	}
	v := (cur - base) / math.Abs(base)
	return &v
}

func optDelta(cur float64, base *float64) *float64 {
	if base == nil {
		return nil
	}
	return calcDelta(cur, *base)
}

func optPtrDelta(cur, base *float64) *float64 {
	if cur == nil || base == nil {
		return nil
	}
	return calcDelta(*cur, *base)
}

func optNetSales(t *analysiscore.SalesAnalysisTotals) *float64 {
	if t == nil {
		return nil
	}
	v := t.NetSalesAmount
	return &v
}

func optNetQty(t *analysiscore.SalesAnalysisTotals) *float64 {
	if t == nil {
		return nil
	}
	v := t.NetQuantity
	return &v
}

func optTx(t *analysiscore.SalesAnalysisTotals) *float64 {
	if t == nil {
		return nil
	}
	return t.TransactionCount
}

func basketNumber(t *analysiscore.SalesAnalysisTotals) *float64 {
	if t == nil || t.TransactionCount == nil || *t.TransactionCount == 0 || t.TrendNetSalesAmount == nil {
		return nil
	}
	v := *t.TrendNetSalesAmount / *t.TransactionCount
	return &v
}

func basketValue(t analysiscore.SalesAnalysisTotals) string {
	v := basketNumber(&t)
	if v == nil {
		return "-"
	}
	return formatMoney(*v)
}

func optMoney(v *float64) string {
	if v == nil {
		return "-"
	}
	return formatMoney(*v)
}

func formatMoney(v float64) string {
	return "HK$" + formatFixed(v, 2)
}

func compactMoney(v float64) string {
	abs := math.Abs(v)
	if abs >= 1_000_000 {
		return fmt.Sprintf("HK$%.2fM", v/1_000_000)
	}
	if abs >= 100_000 {
		return fmt.Sprintf("HK$%.0fK", v/1_000)
	}
	if abs >= 1_000 {
		return "HK$" + formatFixed(v, 0)
	}
	return "HK$" + formatFixed(v, 2)
}

func formatQuantity(v float64) string {
	return formatFixed(math.Round(v), 0)
}

func optionalQuantity(v *float64) string {
	if v == nil {
		return "-"
	}
	return formatQuantity(*v)
}

func formatPercent(v float64) string {
	if v >= 0 {
		return fmt.Sprintf("+%.1f%%", v*100)
	}
	return fmt.Sprintf("%.1f%%", v*100)
}

func formatFixed(v float64, digits int) string {
	if !isFinite(v) {
		return "-"
	}
	neg := v < 0
	if neg {
		v = -v
	}
	s := strconv.FormatFloat(v, 'f', digits, 64)
	intPart, fracPart, hasFrac := strings.Cut(s, ".")
	var b strings.Builder
	if neg {
		b.WriteByte('-')
	}
	rem := len(intPart) % 3
	if rem > 0 {
		b.WriteString(intPart[:rem])
		if len(intPart) > rem {
			b.WriteByte(',')
		}
	}
	for i := rem; i < len(intPart); i += 3 {
		b.WriteString(intPart[i : i+3])
		if i+3 < len(intPart) {
			b.WriteByte(',')
		}
	}
	if hasFrac && digits > 0 {
		b.WriteByte('.')
		b.WriteString(fracPart)
	}
	return b.String()
}

func isFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}
