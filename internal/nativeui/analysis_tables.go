package nativeui

import (
	"errors"
	"fmt"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/Miku0139oao/rta-sales-client-go/internal/analysiscore"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

const (
	colFmtText    = "text"
	colFmtNumber  = "number"
	colFmtMoney   = "money"
	colFmtPercent = "percent"
	colFmtShare   = "share"

	maxAnalysisTableCells = 500000
)

var (
	errTableLimit       = errors.New("table_limit")
	formulaLeadRe       = regexp.MustCompile(`^\s*[=+@-]`)
	leadingZeroDigitsRe = regexp.MustCompile(`^0\d+$`)
	longDigitsRe        = regexp.MustCompile(`^\d{16,}$`)
)

type analysisTableCol struct {
	ID     string
	Label  string
	Format string
}

type analysisTableRow struct {
	Cells       []any // string | float64 | nil
	ExportCells []any // optional override for TSV/Excel (e.g. category shares)
	Fixed       bool
	Group       string
}

type analysisTable struct {
	ID            string
	Name          string
	Columns       []analysisTableCol
	ExportColumns []analysisTableCol // optional override for TSV/Excel
	Rows          []analysisTableRow
}

func (t analysisTable) exportCols() []analysisTableCol {
	if len(t.ExportColumns) > 0 {
		return t.ExportColumns
	}
	return t.Columns
}

func (r analysisTableRow) exportVals() []any {
	if len(r.ExportCells) > 0 {
		return r.ExportCells
	}
	return r.Cells
}

// normalizeSearchText folds ASCII fullwidth characters and lowercases for search parity with NFKC.
func normalizeSearchText(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		switch {
		case r == '\u3000':
			b.WriteByte(' ')
		case r >= '\uFF01' && r <= '\uFF5E':
			b.WriteRune(r - 0xFEE0)
		default:
			b.WriteRune(r)
		}
	}
	return strings.ToLower(b.String())
}

// safeTSVCell matches safeTSV in desktop/frontend/src/lib/analysisTable.ts.
func safeTSVCell(v any) string {
	switch val := v.(type) {
	case nil:
		return ""
	case float64:
		if !isFinite(val) {
			return ""
		}
		return strconv.FormatFloat(val, 'f', -1, 64)
	case int:
		return strconv.Itoa(val)
	case string:
		var b strings.Builder
		b.Grow(len(val))
		for _, r := range val {
			if r == '\t' || r == '\r' || r == '\n' || (r >= 0 && r < 0x20) {
				b.WriteByte(' ')
			} else {
				b.WriteRune(r)
			}
		}
		clean := b.String()
		if formulaLeadRe.MatchString(clean) || leadingZeroDigitsRe.MatchString(clean) || longDigitsRe.MatchString(clean) {
			return "'" + clean
		}
		return clean
	default:
		return fmt.Sprint(val)
	}
}

// formatTSVNumber matches analysisTableTSV percentage formatting in analysisTable.ts.
func formatTSVCell(v any, format string) string {
	if (format == colFmtPercent || format == colFmtShare) && v != nil {
		if f, ok := v.(float64); ok && isFinite(f) {
			scaled := math.Round(f*100*10000) / 10000
			return strconv.FormatFloat(scaled, 'f', -1, 64) + "%"
		}
	}
	return safeTSVCell(v)
}

func analysisTableTSV(t analysisTable) string {
	cols := t.exportCols()
	lines := make([]string, 0, len(t.Rows)+1)
	header := make([]string, len(cols))
	for i, c := range cols {
		header[i] = safeTSVCell(c.Label)
	}
	lines = append(lines, strings.Join(header, "\t"))
	for _, r := range t.Rows {
		vals := r.exportVals()
		cells := make([]string, len(cols))
		for i := range cols {
			var v any
			if i < len(vals) {
				v = vals[i]
			}
			cells[i] = formatTSVCell(v, cols[i].Format)
		}
		lines = append(lines, strings.Join(cells, "\t"))
	}
	return strings.Join(lines, "\r\n")
}

func buildWorkbookSnapshotFromTables(tables []analysisTable, contextLines []string, filename string) (analysiscore.AnalysisWorkbookRequest, error) {
	if len(tables) == 0 {
		return analysiscore.AnalysisWorkbookRequest{}, errTableLimit
	}
	totalCells := 0
	sheets := make([]analysiscore.AnalysisTableSheet, 0, len(tables))
	for _, tbl := range tables {
		cols := tbl.exportCols()
		totalCells += len(tbl.Rows) * len(cols)
		if totalCells > maxAnalysisTableCells {
			return analysiscore.AnalysisWorkbookRequest{}, errTableLimit
		}
		sheetCols := make([]analysiscore.AnalysisTableColumn, len(cols))
		for i, c := range cols {
			sheetCols[i] = analysiscore.AnalysisTableColumn{Label: c.Label, Format: c.Format}
		}
		rows := make([][]any, len(tbl.Rows))
		for i, r := range tbl.Rows {
			vals := r.exportVals()
			row := make([]any, len(cols))
			for j := range cols {
				if j < len(vals) {
					switch x := vals[j].(type) {
					case nil, string, float64:
						row[j] = x
					case int:
						row[j] = float64(x)
					default:
						row[j] = fmt.Sprint(x)
					}
				}
			}
			rows[i] = row
		}
		sheets = append(sheets, analysiscore.AnalysisTableSheet{
			Name:    tbl.Name,
			Columns: sheetCols,
			Rows:    rows,
		})
	}
	ctx := append([]string(nil), contextLines...)
	return analysiscore.AnalysisWorkbookRequest{
		Filename: filename,
		Context:  ctx,
		Sheets:   sheets,
	}, nil
}

// sortWeeklySegmentRows sorts store rows ONLY within their own segment (local vs tourist)
// and keeps fixed subtotal rows at the end of each segment, matching sortAnalysisTable().
func sortWeeklySegmentRows(rows []weeklySegmentRow, sortOrder ui.SortOrder) []weeklySegmentRow {
	if sortOrder.Column == "" || len(rows) <= 1 {
		return rows
	}
	compare := func(a, b weeklySegmentRow) bool {
		less := false
		switch sortOrder.Column {
		case "store":
			less = strings.ToLower(a.Label) < strings.ToLower(b.Label)
		case "tw":
			less = a.Values.SalesTW < b.Values.SalesTW
		case "lw":
			less = a.Values.SalesLW < b.Values.SalesLW
		case "var":
			less = (a.Values.SalesTW - a.Values.SalesLW) < (b.Values.SalesTW - b.Values.SalesLW)
		case "varPct":
			ra, okA := relativeChange(a.Values.SalesTW, a.Values.SalesLW)
			rb, okB := relativeChange(b.Values.SalesTW, b.Values.SalesLW)
			if !okA || !okB {
				if okA == okB {
					return a.Label < b.Label
				}
				return okA
			}
			less = ra < rb
		case "wkday":
			ra, okA := relativeChange(a.Values.WeekdaySalesTW, a.Values.WeekdaySalesLW)
			rb, okB := relativeChange(b.Values.WeekdaySalesTW, b.Values.WeekdaySalesLW)
			if !okA || !okB {
				if okA == okB {
					return a.Label < b.Label
				}
				return okA
			}
			less = ra < rb
		case "wkend":
			ra, okA := relativeChange(a.Values.WeekendSalesTW, a.Values.WeekendSalesLW)
			rb, okB := relativeChange(b.Values.WeekendSalesTW, b.Values.WeekendSalesLW)
			if !okA || !okB {
				if okA == okB {
					return a.Label < b.Label
				}
				return okA
			}
			less = ra < rb
		case "cust":
			ra, okA := relativeChange(a.Values.CustomersTW, a.Values.CustomersLW)
			rb, okB := relativeChange(b.Values.CustomersTW, b.Values.CustomersLW)
			if !okA || !okB {
				if okA == okB {
					return a.Label < b.Label
				}
				return okA
			}
			less = ra < rb
		default:
			return false
		}
		if sortOrder.Descending {
			return !less
		}
		return less
	}

	out := make([]weeklySegmentRow, 0, len(rows))
	var segment []weeklySegmentRow
	flush := func() {
		if len(segment) == 0 {
			return
		}
		sort.SliceStable(segment, func(i, j int) bool {
			return compare(segment[i], segment[j])
		})
		out = append(out, segment...)
		segment = nil
	}
	for _, r := range rows {
		if r.Kind != weeklyRowStore || (len(segment) > 0 && r.Segment != segment[0].Segment) {
			flush()
		}
		if r.Kind != weeklyRowStore {
			out = append(out, r)
		} else {
			segment = append(segment, r)
		}
	}
	flush()
	return out
}

func filterStoreComparisonRows(rows []storeCompRow, query string) []storeCompRow {
	term := normalizeSearchText(query)
	if term == "" {
		return rows
	}
	out := make([]storeCompRow, 0, len(rows))
	for _, r := range rows {
		if strings.Contains(normalizeSearchText(r.BusinessID+" "+r.Label), term) {
			out = append(out, r)
		}
	}
	return out
}

// filterAnalysisTableRows matches filterAnalysisTable in desktop/frontend/src/lib/tableView.ts.
func filterAnalysisTableRows(tbl analysisTable, query string) analysisTable {
	term := normalizeSearchText(query)
	if term == "" {
		return tbl
	}
	out := make([]analysisTableRow, 0, len(tbl.Rows))
	for _, r := range tbl.Rows {
		if r.Fixed {
			continue
		}
		matched := false
		for _, cell := range r.Cells {
			if cell == nil {
				continue
			}
			var s string
			switch v := cell.(type) {
			case string:
				s = v
			case float64:
				s = strconv.FormatFloat(v, 'f', -1, 64)
			default:
				s = fmt.Sprint(v)
			}
			if strings.Contains(normalizeSearchText(s), term) {
				matched = true
				break
			}
		}
		if matched {
			out = append(out, r)
		}
	}
	cp := tbl
	cp.Rows = out
	return cp
}

func (s *State) tableSearchQuery(tableID string) string {
	if s.analysisTableSearch == nil {
		return ""
	}
	return s.analysisTableSearch[tableID]
}

func (s *State) setTableSearchQuery(tableID, query string) {
	if s.analysisTableSearch == nil {
		s.analysisTableSearch = make(map[string]string)
	}
	if strings.TrimSpace(query) == "" {
		delete(s.analysisTableSearch, tableID)
	} else {
		s.analysisTableSearch[tableID] = query
	}
}

func (s *State) clearAllTableSearches() {
	s.analysisItemSearch = ""
	s.analysisWeekSearch = ""
	s.analysisStoreSearchTab = ""
	s.analysisTableSearch = make(map[string]string)
}

func (s *State) currentDataContext(viewID string) []string {
	if s.analysisResult == nil {
		return nil
	}
	res := s.analysisResult
	acc := s.currentAccountDisplayName()
	ctx := []string{
		fmt.Sprintf("%s · %s — %s (%d %s)", acc, res.From, res.To, res.SelectedStores, s.tr("間門店", "stores")),
		"HKD",
	}
	for _, p := range res.Periods {
		line := fmt.Sprintf("%s: %s — %s", periodDisplayLabel(p, s.settings.Locale), p.From, p.To)
		if !p.Complete {
			line += s.tr("（部分資料）", " (partial)")
		}
		ctx = append(ctx, line)
	}
	f := s.currentFilterSpec()
	for lvl := range 5 {
		if len(f.Facets[lvl]) == 0 {
			continue
		}
		vals := make([]string, 0, len(f.Facets[lvl]))
		for v := range f.Facets[lvl] {
			vals = append(vals, v)
		}
		sort.Strings(vals)
		ctx = append(ctx, fmt.Sprintf("L%d: %s", lvl+1, strings.Join(vals, ", ")))
	}
	if q := strings.TrimSpace(f.Search); q != "" {
		ctx = append(ctx, fmt.Sprintf("%s: %s", s.tr("搜尋", "Search"), q))
	}
	if gn := s.currentGroupDisplayName(); gn != "" {
		ctx = append(ctx, fmt.Sprintf("%s: %s", s.tr("推廣群組", "Promoter group"), gn))
	}
	if !res.Complete || res.Pending || s.hasHydrationFailures() {
		ctx = append(ctx, s.tr("部分資料", "Partial data"))
	}
	if viewID == tabOverview {
		rep := s.currentInsightsReport()
		ctx = append(ctx,
			s.tr("成長與下滑以完整、相同門店範圍的期間總額差排序；未按期間天數調整，也不推測成因。",
				"Growth and decline rank total net sales differences across complete, identical store sets without day-count adjustment or causal claims."),
			s.tr("重點依目前畫面篩選計算；點商品可追查該編碼在報表內的完整門店與期間資料，詳情不套用分類篩選。",
				"Insights follow the current screen filter; click a product to inspect its full store and period details without category filters."),
		)
		if rep.Reason != reasonReady {
			if reason := insightReasonMessage(rep.Reason, s.settings.Locale); reason != "" {
				ctx = append(ctx, reason)
			}
		}
	}
	if viewID == tabWeekly && s.analysisWeekIdx >= 0 && s.analysisWeekIdx < len(res.Weeks) {
		w := res.Weeks[s.analysisWeekIdx]
		ctx = append(ctx, fmt.Sprintf("%s: %s — %s", s.tr("週比較", "Weekly"), w.From, w.To))
		ctx = append(ctx, s.tr("每週表格為全店數據，不套用商品篩選", "Weekly table uses whole-store totals without product filters"))
	}
	if viewID == tabCategories {
		salesLbl := periodLabel(s.analysisCatSalesPeriod, s.settings.Locale)
		if p := s.periodByKey(s.analysisCatSalesPeriod); p != nil {
			salesLbl = periodDisplayLabel(*p, s.settings.Locale)
		}
		qtyLbl := periodLabel(s.analysisCatQtyPeriod, s.settings.Locale)
		if p := s.periodByKey(s.analysisCatQtyPeriod); p != nil {
			qtyLbl = periodDisplayLabel(*p, s.settings.Locale)
		}
		ctx = append(ctx,
			fmt.Sprintf("%s: %s", s.tr("類別銷售排行", "Category sales ranking"), salesLbl),
			fmt.Sprintf("%s: %s", s.tr("類別數量排行", "Category quantity ranking"), qtyLbl),
		)
	}
	return ctx
}

func (s *State) buildViewTables(viewID string) []analysisTable {
	if s.analysisResult == nil {
		return nil
	}
	en := s.settings.Locale == "en"
	pick := func(zh, eng string) string {
		if en {
			return eng
		}
		return zh
	}
	optFloat := func(v *float64) any {
		if v == nil || !isFinite(*v) {
			return nil
		}
		return *v
	}
	optRatio := func(a, b float64, ok bool) any {
		if !ok {
			return nil
		}
		r, rOK := relativeChange(a, b)
		if !rOK {
			return nil
		}
		return r
	}
	rankCols := []analysisTableCol{
		{ID: "rank", Label: pick("名次", "Rank"), Format: colFmtNumber},
		{ID: "code", Label: pick("商品編碼", "Article code"), Format: colFmtText},
		{ID: "name", Label: pick("商品名稱", "Article"), Format: colFmtText},
		{ID: "amount", Label: pick("淨銷售額", "Net sales"), Format: colFmtMoney},
		{ID: "qty", Label: pick("淨數量", "Net qty"), Format: colFmtNumber},
	}
	makeRankRows := func(items []analysiscore.SalesAnalysisRankedItem) []analysisTableRow {
		rows := make([]analysisTableRow, 0, len(items))
		for i, it := range items {
			rows = append(rows, analysisTableRow{Cells: []any{float64(i + 1), it.Code, it.Name, it.Amount, it.Quantity}})
		}
		return rows
	}

	switch viewID {
	case tabOverview:
		curT := s.computePeriodTotals("current")
		prevT := s.computePeriodTotals("previous")
		yoyT := s.computePeriodTotals("yearAgo")
		perf := buildPerformanceRows(curT, prevT, yoyT,
			pick("銷售總額", "Gross sales"), pick("退貨金額", "Returns"),
			pick("淨銷售額", "Net sales"), pick("淨數量", "Net qty"),
			pick("交易筆數", "Transactions"), pick("客單價", "Basket"),
		)
		perfRows := make([]analysisTableRow, 0, len(perf))
		for _, r := range perf {
			var vsPrev, vsYoY any
			if r.Current != nil && r.Previous != nil {
				vsPrev = optRatio(*r.Current, *r.Previous, true)
			}
			if r.Current != nil && r.YearAgo != nil {
				vsYoY = optRatio(*r.Current, *r.YearAgo, true)
			}
			perfRows = append(perfRows, analysisTableRow{
				Cells: []any{r.Label, optFloat(r.Current), optFloat(r.Previous), optFloat(r.YearAgo), vsPrev, vsYoY},
			})
		}
		limit := normalizeRankingLimit(s.settings.RankingLimit)
		topS := s.topRankedForCurrent("amount", limit)
		topQ := s.topRankedForCurrent("quantity", limit)
		tables := []analysisTable{
			{
				ID:   "performance",
				Name: pick("期間績效對照表", "Performance summary"),
				Columns: []analysisTableCol{
					{ID: "metric", Label: pick("指標", "Metric"), Format: colFmtText},
					{ID: "cur", Label: pick("本期", "Current"), Format: colFmtMoney},
					{ID: "prev", Label: pick("上期", "Previous"), Format: colFmtMoney},
					{ID: "yoy", Label: pick("去年同期", "Year ago"), Format: colFmtMoney},
					{ID: "vsPrev", Label: pick("較上期", "vs Prev"), Format: colFmtPercent},
					{ID: "vsYoY", Label: pick("較去年", "vs YoY"), Format: colFmtPercent},
				},
				Rows: perfRows,
			},
			{ID: "top-sales", Name: fmt.Sprintf("%s (%d)", pick("熱銷商品（金額）", "Top sales"), len(topS)), Columns: rankCols, Rows: makeRankRows(topS)},
			{ID: "top-quantity", Name: fmt.Sprintf("%s (%d)", pick("熱銷商品（數量）", "Top quantity"), len(topQ)), Columns: rankCols, Rows: makeRankRows(topQ)},
		}
		rep := s.currentInsightsReport()
		tables = append(tables, salesInsightSheets(rep, s.settings.Locale)...)
		return tables

	case tabStores:
		rows := s.sortedFilteredStoreRows()
		tRows := make([]analysisTableRow, 0, len(rows))
		for _, r := range rows {
			var prev, yoy, vsPrev, vsYoY any
			if r.HasPrev {
				prev = r.PrevNet
				vsPrev = optRatio(r.CurrentNet, r.PrevNet, true)
			}
			if r.HasYearAgo {
				yoy = r.YearAgoNet
				vsYoY = optRatio(r.CurrentNet, r.YearAgoNet, true)
			}
			tRows = append(tRows, analysisTableRow{
				Cells: []any{r.BusinessID, r.Label, r.CurrentNet, prev, yoy, vsPrev, vsYoY, optFloat(r.TxCount), optFloat(r.Basket)},
			})
		}
		return []analysisTable{{
			ID:   "stores",
			Name: pick("門店銷售比較", "Store comparison"),
			Columns: []analysisTableCol{
				{ID: "id", Label: pick("門店代碼", "Store ID"), Format: colFmtText},
				{ID: "name", Label: pick("門店名稱", "Store name"), Format: colFmtText},
				{ID: "cur", Label: pick("本期", "Current"), Format: colFmtMoney},
				{ID: "prev", Label: pick("上期", "Previous"), Format: colFmtMoney},
				{ID: "yoy", Label: pick("去年同期", "Year ago"), Format: colFmtMoney},
				{ID: "vsPrev", Label: pick("較上期", "vs Prev"), Format: colFmtPercent},
				{ID: "vsYoY", Label: pick("較去年", "vs YoY"), Format: colFmtPercent},
				{ID: "tx", Label: pick("交易數", "Transactions"), Format: colFmtNumber},
				{ID: "basket", Label: pick("客單價", "Basket"), Format: colFmtMoney},
			},
			Rows: tRows,
		}}

	case tabCategories:
		comp := s.categoryComparisonRows(s.analysisCatLevel)
		var totCur, totPrev, totPrev2, totYoY float64
		for _, r := range comp {
			totCur += r.Current
			totPrev += r.Previous
			totPrev2 += r.Previous2
			totYoY += r.YearAgo
		}
		shareOf := func(v, tot float64, present bool) any {
			if !present || tot == 0 || !isFinite(v) || !isFinite(tot) {
				return nil
			}
			return v / tot
		}
		catRows := make([]analysisTableRow, 0, len(comp))
		for _, r := range comp {
			var prev, prev2, yoy, vsPrev, vsYoY any
			if r.HasPrev {
				prev = r.Previous
				vsPrev = optRatio(r.Current, r.Previous, true)
			}
			if r.HasPrev2 {
				prev2 = r.Previous2
			}
			if r.HasYoY {
				yoy = r.YearAgo
				vsYoY = optRatio(r.Current, r.YearAgo, true)
			}
			catRows = append(catRows, analysisTableRow{
				Cells: []any{r.Name, r.Current, prev, prev2, yoy, vsPrev, vsYoY},
				ExportCells: []any{
					r.Name,
					r.Current, shareOf(r.Current, totCur, r.HasCur),
					prev, shareOf(r.Previous, totPrev, r.HasPrev),
					prev2, shareOf(r.Previous2, totPrev2, r.HasPrev2),
					yoy, shareOf(r.YearAgo, totYoY, r.HasYoY),
					vsPrev, vsYoY,
				},
			})
		}
		groupRankRows := func(periodKey string, byAmount bool) []analysisTableRow {
			m := s.periodMemoByKey(periodKey)
			if m == nil {
				return nil
			}
			groups := m.AmountGroups
			if !byAmount {
				groups = m.QuantityGroups
			}
			var out []analysisTableRow
			for _, g := range groups {
				for idx, it := range g.Items {
					out = append(out, analysisTableRow{Cells: []any{g.Name, float64(idx + 1), it.Code, it.Name, it.Amount, it.Quantity}})
				}
			}
			return out
		}
		groupCols := append([]analysisTableCol{{ID: "cat", Label: pick("類別", "Category"), Format: colFmtText}}, rankCols...)
		return []analysisTable{
			{
				ID:   "categories",
				Name: pick("類別期間比較", "Category comparison"),
				Columns: []analysisTableCol{
					{ID: "cat", Label: pick("類別", "Category"), Format: colFmtText},
					{ID: "cur", Label: pick("本期", "Current"), Format: colFmtMoney},
					{ID: "prev", Label: pick("上期", "Previous"), Format: colFmtMoney},
					{ID: "prev2", Label: pick("前期", "Previous 2"), Format: colFmtMoney},
					{ID: "yoy", Label: pick("去年同期", "Year ago"), Format: colFmtMoney},
					{ID: "vsPrev", Label: pick("較上期", "vs Prev"), Format: colFmtPercent},
					{ID: "vsYoY", Label: pick("較去年", "vs YoY"), Format: colFmtPercent},
				},
				ExportColumns: []analysisTableCol{
					{ID: "cat", Label: pick("類別", "Category"), Format: colFmtText},
					{ID: "cur", Label: pick("本期", "Current"), Format: colFmtMoney},
					{ID: "curShare", Label: pick("本期佔比", "Current share"), Format: colFmtShare},
					{ID: "prev", Label: pick("上期", "Previous"), Format: colFmtMoney},
					{ID: "prevShare", Label: pick("上期佔比", "Previous share"), Format: colFmtShare},
					{ID: "prev2", Label: pick("前期", "Previous 2"), Format: colFmtMoney},
					{ID: "prev2Share", Label: pick("前期佔比", "Previous 2 share"), Format: colFmtShare},
					{ID: "yoy", Label: pick("去年同期", "Year ago"), Format: colFmtMoney},
					{ID: "yoyShare", Label: pick("去年佔比", "Year ago share"), Format: colFmtShare},
					{ID: "vsPrev", Label: pick("較上期", "vs Prev"), Format: colFmtPercent},
					{ID: "vsYoY", Label: pick("較去年", "vs YoY"), Format: colFmtPercent},
				},
				Rows: catRows,
			},
			{ID: "category-sales", Name: pick("類別銷售排行", "Category sales ranking"), Columns: groupCols, Rows: groupRankRows(s.analysisCatSalesPeriod, true)},
			{ID: "category-quantity", Name: pick("類別數量排行", "Category quantity ranking"), Columns: groupCols, Rows: groupRankRows(s.analysisCatQtyPeriod, false)},
		}

	case tabFocus:
		var focusGroups []analysiscore.SalesAnalysisFocusGroup
		if m := s.periodMemoByKey("yearAgoNext"); m != nil && len(m.FocusGroups) > 0 {
			focusGroups = m.FocusGroups
		} else if m := s.periodMemoByKey("current"); m != nil && len(m.FocusGroups) > 0 {
			focusGroups = m.FocusGroups
		}
		if len(focusGroups) == 0 {
			return nil
		}
		focusCols := append(append([]analysisTableCol{{ID: "group", Label: pick("推廣群組", "Promoter group"), Format: colFmtText}}, rankCols...),
			analysisTableCol{ID: "curAmt", Label: pick("本期金額", "Current amt"), Format: colFmtMoney},
			analysisTableCol{ID: "curQty", Label: pick("本期數量", "Current qty"), Format: colFmtNumber},
		)
		buildFocus := func(id, name string, sales bool) analysisTable {
			var rows []analysisTableRow
			for _, g := range focusGroups {
				gl := g.Name
				if gl == "" {
					gl = g.ID
				}
				items := g.Sales
				if !sales {
					items = g.Quantity
				}
				for idx, it := range items {
					rows = append(rows, analysisTableRow{Cells: []any{gl, float64(idx + 1), it.Code, it.Name, it.Amount, it.Quantity, it.CurrentAmount, it.CurrentQuantity}})
				}
			}
			return analysisTable{ID: id, Name: name, Columns: focusCols, Rows: rows}
		}
		return []analysisTable{
			buildFocus("focus-sales", pick("重點商品（金額）", "Focus sales"), true),
			buildFocus("focus-quantity", pick("重點商品（數量）", "Focus quantity"), false),
		}

	case tabProducts:
		items := s.allFilteredSortedProductRows()
		pRows := make([]analysisTableRow, 0, len(items))
		uncat := pick("未分類", "Uncategorized")
		for _, it := range items {
			cat := it.Category4
			if cat == "" {
				cat = it.Category5
			}
			if cat == "" {
				cat = uncat
			}
			pRows = append(pRows, analysisTableRow{
				Cells: []any{it.StoreID, cat, it.ArticleCode, it.ArticleName, it.TransactionCount, it.SaleAmount, it.ReturnAmount, it.NetQuantity, it.NetSalesAmount},
			})
		}
		return []analysisTable{{
			ID:   "products",
			Name: pick("商品明細", "Products"),
			Columns: []analysisTableCol{
				{ID: "store", Label: pick("門店", "Store"), Format: colFmtText},
				{ID: "cat", Label: pick("分類", "Category"), Format: colFmtText},
				{ID: "code", Label: pick("貨號", "Code"), Format: colFmtText},
				{ID: "name", Label: pick("商品名稱", "Article"), Format: colFmtText},
				{ID: "tx", Label: pick("交易數", "Transactions"), Format: colFmtNumber},
				{ID: "gross", Label: pick("銷售額", "Gross sales"), Format: colFmtMoney},
				{ID: "ret", Label: pick("退貨", "Returns"), Format: colFmtMoney},
				{ID: "qty", Label: pick("淨數量", "Net qty"), Format: colFmtNumber},
				{ID: "amount", Label: pick("淨銷售額", "Net sales"), Format: colFmtMoney},
			},
			Rows: pRows,
		}}

	case tabWeekly:
		if len(s.analysisResult.Weeks) == 0 {
			return nil
		}
		idx := s.analysisWeekIdx
		if idx < 0 || idx >= len(s.analysisResult.Weeks) {
			idx = 0
		}
		w := s.analysisResult.Weeks[idx]
		rows := s.filteredSortedWeeklyRows(w)
		weekAligned := hasWeekAlignedComparison(s.analysisResult.Periods)
		twLbl := pick("本週", "This week")
		lwLbl := pick("上週", "Last week")
		if weekAligned {
			twLbl = pick("本期", "Current")
			lwLbl = pick("上期", "Previous")
		}
		tRows := make([]analysisTableRow, 0, len(rows))
		for _, r := range rows {
			v := r.Values
			tRows = append(tRows, analysisTableRow{
				Fixed: r.Kind != weeklyRowStore,
				Group: r.Segment,
				Cells: []any{r.Label, v.SalesTW, v.SalesLW, v.SalesTW - v.SalesLW, optRatio(v.SalesTW, v.SalesLW, true), optRatio(v.WeekdaySalesTW, v.WeekdaySalesLW, true), optRatio(v.WeekendSalesTW, v.WeekendSalesLW, true), optRatio(v.CustomersTW, v.CustomersLW, true)},
			})
		}
		return []analysisTable{{
			ID:   "weekly",
			Name: pick("門店週表現明細", "Weekly store breakdown"),
			Columns: []analysisTableCol{
				{ID: "store", Label: pick("門店", "Store"), Format: colFmtText},
				{ID: "tw", Label: twLbl, Format: colFmtMoney},
				{ID: "lw", Label: lwLbl, Format: colFmtMoney},
				{ID: "var", Label: pick("差異", "Variance"), Format: colFmtMoney},
				{ID: "varPct", Label: pick("差異 %", "Variance %"), Format: colFmtPercent},
				{ID: "wkday", Label: pick("平日 %", "Weekday %"), Format: colFmtPercent},
				{ID: "wkend", Label: pick("假日 %", "Weekend %"), Format: colFmtPercent},
				{ID: "cust", Label: pick("客數 %", "Customers %"), Format: colFmtPercent},
			},
			Rows: tRows,
		}}
	}
	return nil
}

func (s *State) copyTableTSV(tbl analysisTable) {
	tbl = filterAnalysisTableVisible(tbl, s.settings.TableColumns)
	if len(tbl.Rows) == 0 || s.tableActionBusy || s.exportBusy {
		return
	}
	s.tableActionNotice = ""
	s.tableActionErr = ""
	if _, err := buildWorkbookSnapshotFromTables([]analysisTable{tbl}, nil, "copy.xlsx"); err != nil {
		s.tableActionErr = formatBackendError(s.settings.Locale, err)
		return
	}
	text := analysisTableTSV(tbl)
	writeFn := s.clipboardWriteFn
	if writeFn == nil {
		writeFn = func(v string) error {
			mygo.Clipboard.WriteText(v)
			return nil
		}
	}
	if err := writeFn(text); err != nil {
		s.manualCopyText = text
		s.manualCopyOpen = true
		return
	}
	s.tableActionNotice = fmt.Sprintf(s.tr("已複製 %d 筆資料，可貼入 Excel。", "Copied %d rows for pasting into Excel."), len(tbl.Rows))
	s.toast(s.tr("已複製表格", "Table copied"))
}

func (s *State) exportViewTablesExcel(viewID string, tables []analysisTable, overrideContext ...[]string) {
	filtered := make([]analysisTable, len(tables))
	for i, tbl := range tables {
		if q := s.tableSearchQuery(tbl.ID); q != "" {
			tbl = filterAnalysisTableRows(tbl, q)
		}
		filtered[i] = filterAnalysisTableVisible(tbl, s.settings.TableColumns)
	}
	tables = filtered
	hasRows := false
	for _, t := range tables {
		if len(t.Rows) > 0 {
			hasRows = true
			break
		}
	}
	if !hasRows || s.tableActionBusy || s.exportBusy || s.analysisResult == nil {
		return
	}
	s.tableActionNotice = ""
	s.tableActionErr = ""
	filename := fmt.Sprintf("rta-analysis-%s-%s-%s.xlsx", viewID, s.analysisResult.From, s.analysisResult.To)
	if strings.HasPrefix(viewID, "product-") {
		filename = fmt.Sprintf("RTA-%s.xlsx", viewID)
	}
	ctxLines := s.currentDataContext(viewID)
	if len(overrideContext) > 0 && len(overrideContext[0]) > 0 {
		ctxLines = overrideContext[0]
	}
	wbReq, err := buildWorkbookSnapshotFromTables(tables, ctxLines, filename)
	if err != nil {
		s.tableActionErr = formatBackendError(s.settings.Locale, err)
		return
	}
	leaseID, leaseErr := s.acquireExportLease()
	if leaseErr != nil {
		s.tableActionErr = formatBackendError(s.settings.Locale, leaseErr)
		return
	}
	s.tableActionBusy = true
	s.runAsync(func() {
		defer func() {
			s.releaseExportLease(leaseID)
			s.update(func() { s.tableActionBusy = false })
		}()
		dir, err := s.chooseExportDirectory(s.tr("選擇匯出資料夾", "Choose export folder"))
		if err != nil || dir == "" {
			return
		}
		saved, err := s.app.WriteSalesAnalysisWorkbookToPath(dir, wbReq)
		s.update(func() {
			if err != nil {
				s.tableActionErr = formatBackendError(s.settings.Locale, err)
				return
			}
			s.lastExportDir = dir
			s.tableActionNotice = s.tr("已匯出：", "Exported: ") + saved
			s.toast(s.tr("Excel 匯出完成", "Excel exported"))
		})
	})
}

// viewTablesFor returns the export/copy tables for a view, including the
// per-table search filter, memoized until report/filter/sort/search state moves.
func (s *State) viewTablesFor(viewID string) []analysisTable {
	return derivedValue(s, "view-tables:"+viewID, func() []analysisTable {
		tables := s.buildViewTables(viewID)
		for i := range tables {
			if q := s.tableSearchQuery(tables[i].ID); q != "" {
				tables[i] = filterAnalysisTableRows(tables[i], q)
			}
		}
		return tables
	})
}

func (s *State) renderDataActionsBar(c *ui.Context, p *palette, viewID string, disabled bool) {
	tables := s.viewTablesFor(viewID)
	if len(tables) == 0 {
		return
	}
	if s.tableActionView != viewID {
		s.tableActionView = viewID
		s.tableActionNotice = ""
		s.tableActionErr = ""
		s.tableActionPickID = tables[0].ID
	}
	selIdx := 0
	selLabels := make([]string, len(tables))
	for i, t := range tables {
		selLabels[i] = t.Name
		if t.ID == s.tableActionPickID {
			selIdx = i
		}
	}
	selLabel := selLabels[selIdx]
	selectedTable := tables[selIdx]
	anyRows := false
	for _, t := range tables {
		if len(t.Rows) > 0 {
			anyRows = true
			break
		}
	}
	busy := s.tableActionBusy || s.exportBusy || disabled || !s.activeViewItemsReady()

	ui.Column(c).FillWidth().Gap(6).Children(func() {
		ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Wrap().Children(func() {
			ui.Text(c, s.tr("依目前篩選與排序，包含所有分頁", "Current filters and sort, all pages")).
				FontSize(11.5).TextColor(p.muted)
			ui.Spacer(c)
			if len(tables) > 1 {
				if ui.Select(c.Key("tbl-act-pick-"+viewID), &selLabel, selLabels).Width(180).Height(30).Disabled(busy).Changed() {
					for i, lbl := range selLabels {
						if lbl == selLabel {
							s.tableActionPickID = tables[i].ID
							selectedTable = tables[i]
							break
						}
					}
				}
			}
			if softButton(c.Key("tbl-copy-"+viewID), p, s.tr("複製表格", "Copy TSV"), iconFileText, busy || len(selectedTable.Rows) == 0).Height(30).PaddingX(10).Clicked() {
				s.copyTableTSV(selectedTable)
			}
			excelLbl := s.tr("匯出此頁 Excel", "Export Excel")
			if s.tableActionBusy {
				excelLbl = s.tr("匯出中…", "Exporting…")
			}
			if softButton(c.Key("tbl-xlsx-"+viewID), p, excelLbl, iconExcel, busy || !anyRows).Height(30).PaddingX(10).Clicked() {
				s.exportViewTablesExcel(viewID, tables)
			}
		})
		if s.tableActionNotice != "" {
			noticeBannerTone(c, p, p.good, iconCheck, s.tableActionNotice)
		}
		if s.tableActionErr != "" {
			noticeBannerTone(c, p, p.bad, iconAlert, s.tableActionErr)
		}
	})
}

func (s *State) renderManualCopyModal(c *ui.Context, p *palette) {
	if !s.manualCopyOpen {
		return
	}
	guardedModal(c, &s.manualCopyOpen, false, func() {
		ui.Column(c).Width(700).Gap(12).Padding(6).Children(func() {
			cardHeader(c, p,
				s.tr("手動複製表格", "Manual copy"),
				s.tr("系統未允許直接寫入剪貼簿，請全選並按 Ctrl+C／⌘C 複製以下內容。",
					"Direct clipboard access was unavailable. Select all and press Ctrl+C / ⌘C to copy."),
				nil,
			)
			val := s.manualCopyText
			ui.TextArea(c.Key("manual-copy-area"), &val).ReadOnly(true).FillWidth().Height(280)
			ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
				ui.Spacer(c)
				if primaryButton(c, p, s.tr("關閉", "Close"), nil, false).Clicked() {
					s.manualCopyOpen = false
				}
			})
		})
	})
}
