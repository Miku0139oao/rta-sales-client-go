package nativeui

import (
	"cmp"
	"fmt"
	"maps"
	"math"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/Miku0139oao/rta-sales-client-go/desktop"
	"github.com/Miku0139oao/rta-sales-client-go/internal/analysiscore"
)

// Store segmentation constants matching desktop/frontend/src/lib/storeSegment.ts.
var (
	touristStoreCodes = []string{"NT", "BB", "SL"}
	localStoreOrder   = []string{"WC", "TA", "HK", "SO", "LY", "TX", "ML", "MN", "AC", "SH", "ZY", "TP"}

	touristCodeSet = map[string]bool{"NT": true, "BB": true, "SL": true}
	knownCodeSet   = func() map[string]bool {
		m := make(map[string]bool, len(touristStoreCodes)+len(localStoreOrder))
		for _, c := range touristStoreCodes {
			m[c] = true
		}
		for _, c := range localStoreOrder {
			m[c] = true
		}
		return m
	}()
	localRank = func() map[string]int {
		m := make(map[string]int, len(localStoreOrder))
		for i, c := range localStoreOrder {
			m[c] = i
		}
		return m
	}()
	touristRank = func() map[string]int {
		m := make(map[string]int, len(touristStoreCodes))
		for i, c := range touristStoreCodes {
			m[c] = i
		}
		return m
	}()

	parenCodeRe     = regexp.MustCompile(`\(([A-Z]{2})\)`)
	nonAlnumSplitRe = regexp.MustCompile(`[^A-Z0-9]+`)
	twoLetterRe     = regexp.MustCompile(`^[A-Z]{2}$`)
	giftCatRe       = regexp.MustCompile(`(?:^|[\s_-])(?:FREE[\s_-]*)?GIFT(?:[\s_-]|$)`)
	cashCouponRe    = regexp.MustCompile(`現金(?:優惠)?券`)
	stampItemRe     = regexp.MustCompile(`印花`)
)

const (
	weeklyRowStore        = "store"
	weeklyRowLocalTotal   = "localTotal"
	weeklyRowTouristTotal = "touristTotal"
	weeklyRowAllTotal     = "allTotal"
)

type weeklySegmentRow struct {
	Kind    string // store, localTotal, touristTotal, allTotal
	Segment string // local, tourist
	Label   string
	Sub     string
	Values  analysiscore.SalesAnalysisWeekStore
}

func storeShortCode(businessID, label string) string {
	text := strings.ToUpper(businessID + " " + label)
	if m := parenCodeRe.FindStringSubmatch(text); len(m) == 2 && knownCodeSet[m[1]] {
		return m[1]
	}
	for _, tok := range nonAlnumSplitRe.Split(text, -1) {
		if knownCodeSet[tok] {
			return tok
		}
	}
	id := strings.ToUpper(strings.TrimSpace(businessID))
	if twoLetterRe.MatchString(id) {
		return id
	}
	return ""
}

func storeSegment(businessID, label string) string {
	if touristCodeSet[storeShortCode(businessID, label)] {
		return "tourist"
	}
	return "local"
}

func compareStoresBySegment(aID, aLabel, bID, bLabel string) int {
	aSeg := storeSegment(aID, aLabel)
	bSeg := storeSegment(bID, bLabel)
	if aSeg != bSeg {
		if aSeg == "local" {
			return -1
		}
		return 1
	}
	rankMap := localRank
	if aSeg == "tourist" {
		rankMap = touristRank
	}
	aCode := storeShortCode(aID, aLabel)
	bCode := storeShortCode(bID, bLabel)
	aR, okA := rankMap[aCode]
	if !okA {
		aR = 100
	}
	bR, okB := rankMap[bCode]
	if !okB {
		bR = 100
	}
	if aR != bR {
		return aR - bR
	}
	if aID != bID {
		return strings.Compare(aID, bID)
	}
	return strings.Compare(aLabel, bLabel)
}

func sumWeekStores(stores []analysiscore.SalesAnalysisWeekStore) analysiscore.SalesAnalysisWeekStore {
	var total analysiscore.SalesAnalysisWeekStore
	for _, st := range stores {
		total.SalesTW += st.SalesTW
		total.SalesLW += st.SalesLW
		total.CustomersTW += st.CustomersTW
		total.CustomersLW += st.CustomersLW
		total.WeekdaySalesTW += st.WeekdaySalesTW
		total.WeekdaySalesLW += st.WeekdaySalesLW
		total.WeekendSalesTW += st.WeekendSalesTW
		total.WeekendSalesLW += st.WeekendSalesLW
		total.WeekdayCustomersTW += st.WeekdayCustomersTW
		total.WeekdayCustomersLW += st.WeekdayCustomersLW
		total.WeekendCustomersTW += st.WeekendCustomersTW
		total.WeekendCustomersLW += st.WeekendCustomersLW
	}
	return total
}

func buildWeeklySegmentRows(stores []analysiscore.SalesAnalysisWeekStore, localTotalLabel, touristTotalLabel, allTotalLabel string) []weeklySegmentRow {
	if len(stores) == 0 {
		return nil
	}
	if len(stores) == 1 {
		st := stores[0]
		lbl := st.BusinessID
		if lbl == "" {
			lbl = st.Label
		}
		return []weeklySegmentRow{{
			Kind:    weeklyRowStore,
			Segment: storeSegment(st.BusinessID, st.Label),
			Label:   lbl,
			Sub:     st.Label,
			Values:  st,
		}}
	}
	var local, tourist []analysiscore.SalesAnalysisWeekStore
	for _, st := range stores {
		if storeSegment(st.BusinessID, st.Label) == "tourist" {
			tourist = append(tourist, st)
		} else {
			local = append(local, st)
		}
	}
	sort.SliceStable(local, func(i, j int) bool {
		return compareStoresBySegment(local[i].BusinessID, local[i].Label, local[j].BusinessID, local[j].Label) < 0
	})
	sort.SliceStable(tourist, func(i, j int) bool {
		return compareStoresBySegment(tourist[i].BusinessID, tourist[i].Label, tourist[j].BusinessID, tourist[j].Label) < 0
	})
	rows := make([]weeklySegmentRow, 0, len(stores)+3)
	for _, st := range local {
		lbl := st.BusinessID
		if lbl == "" {
			lbl = st.Label
		}
		rows = append(rows, weeklySegmentRow{Kind: weeklyRowStore, Segment: "local", Label: lbl, Sub: st.Label, Values: st})
	}
	if len(local) > 0 && (len(tourist) > 0 || len(local) > 1) {
		rows = append(rows, weeklySegmentRow{Kind: weeklyRowLocalTotal, Segment: "local", Label: localTotalLabel, Values: sumWeekStores(local)})
	}
	for _, st := range tourist {
		lbl := st.BusinessID
		if lbl == "" {
			lbl = st.Label
		}
		rows = append(rows, weeklySegmentRow{Kind: weeklyRowStore, Segment: "tourist", Label: lbl, Sub: st.Label, Values: st})
	}
	if len(tourist) > 0 && (len(local) > 0 || len(tourist) > 1) {
		rows = append(rows, weeklySegmentRow{Kind: weeklyRowTouristTotal, Segment: "tourist", Label: touristTotalLabel, Values: sumWeekStores(tourist)})
	}
	if len(local) > 0 && len(tourist) > 0 {
		rows = append(rows, weeklySegmentRow{Kind: weeklyRowAllTotal, Label: allTotalLabel, Values: sumWeekStores(stores)})
	}
	return rows
}

// eligibleAnalysisProfiles filters profiles to only enabled ones with credentials (matching Wails).
func eligibleAnalysisProfiles(profiles []desktop.Profile) []desktop.Profile {
	out := make([]desktop.Profile, 0, len(profiles))
	for _, prof := range profiles {
		if prof.Enabled && prof.HasCredentials {
			out = append(out, prof)
		}
	}
	return out
}

func itemCatCodeName(it analysiscore.SalesAnalysisItem, level int) (code, name string) {
	switch level {
	case 0:
		return strings.TrimSpace(it.Category1Code), strings.TrimSpace(it.Category1)
	case 1:
		return strings.TrimSpace(it.Category2Code), strings.TrimSpace(it.Category2)
	case 2:
		return strings.TrimSpace(it.Category3Code), strings.TrimSpace(it.Category3)
	case 3:
		return strings.TrimSpace(it.Category4Code), strings.TrimSpace(it.Category4)
	case 4:
		return strings.TrimSpace(it.Category5Code), strings.TrimSpace(it.Category5)
	default:
		return strings.TrimSpace(it.Category2Code), strings.TrimSpace(it.Category2)
	}
}

func formatCategoryLabel(code, name, uncategorized string) string {
	if code != "" && name != "" && name != code {
		return code + "  " + name
	}
	if name != "" {
		return name
	}
	if code != "" {
		return code
	}
	return uncategorized
}

func itemMatchesSearch(it analysiscore.SalesAnalysisItem, searchTerm string) bool {
	term := strings.ToLower(strings.TrimSpace(searchTerm))
	if term == "" {
		return true
	}
	fields := []string{
		it.StoreID, it.StoreLabel,
		it.ArticleCode, it.ArticleName, it.BrandName,
		it.Category1, it.Category1Code,
		it.Category2, it.Category2Code,
		it.Category3, it.Category3Code,
		it.Category4, it.Category4Code,
		it.Category5, it.Category5Code,
	}
	for _, f := range fields {
		if f != "" && strings.Contains(strings.ToLower(f), term) {
			return true
		}
	}
	return false
}

func isGiftCategoryFields(it analysiscore.SalesAnalysisItem) bool {
	fields := []string{
		it.Category1, it.Category2, it.Category3, it.Category4, it.Category5,
		it.Category1Code, it.Category2Code, it.Category3Code, it.Category4Code, it.Category5Code,
	}
	for _, f := range fields {
		t := strings.TrimSpace(f)
		if t == "" {
			continue
		}
		if giftCatRe.MatchString(strings.ToUpper(t)) || strings.Contains(t, "贈品") {
			return true
		}
	}
	return false
}

func isStampItem(it analysiscore.SalesAnalysisItem) bool {
	text := it.ArticleName + " " + it.ArticleCode + " " + it.BrandName
	if stampItemRe.MatchString(text) {
		return true
	}
	for _, c := range []string{it.Category1, it.Category2, it.Category3, it.Category4, it.Category5} {
		if stampItemRe.MatchString(c) {
			return true
		}
	}
	return false
}

// zeroGiftAmount is the most a gift may have sold for and still count as free.
const zeroGiftAmount = 0.01

// itemFilterSpec encodes the global analysis screen filters.
type itemFilterSpec struct {
	Search           string
	GroupCodes       map[string]struct{} // nil when no promoter group is active
	GroupSignature   string              // identifies GroupCodes
	Facets           [5]map[string]bool
	ExcludeZeroGifts bool
	ExcludeStamps    bool
	Uncategorized    string
}

func (f itemFilterSpec) hasProductScope() bool {
	if f.GroupCodes != nil || strings.TrimSpace(f.Search) != "" {
		return true
	}
	for i := range 5 {
		if len(f.Facets[i]) > 0 {
			return true
		}
	}
	return false
}

// scoped reports whether the filter leaves any rows out.
func (f itemFilterSpec) scoped() bool {
	return f.hasProductScope() || f.ExcludeZeroGifts || f.ExcludeStamps
}

func (f itemFilterSpec) facetsMap() map[string][]string {
	var out map[string][]string
	for i := range 5 {
		if len(f.Facets[i]) == 0 {
			continue
		}
		if out == nil {
			out = make(map[string][]string)
		}
		vals := make([]string, 0, len(f.Facets[i]))
		for v := range f.Facets[i] {
			vals = append(vals, v)
		}
		sort.Strings(vals)
		out[fmt.Sprintf("category%d", i+1)] = vals
	}
	return out
}

func itemMatchesFilter(it analysiscore.SalesAnalysisItem, f itemFilterSpec) bool {
	if f.GroupCodes != nil {
		if _, ok := f.GroupCodes[strings.TrimSpace(it.ArticleCode)]; !ok {
			return false
		}
	}
	if f.ExcludeStamps && isStampItem(it) {
		return false
	}
	if f.ExcludeZeroGifts && math.Abs(it.NetSalesAmount) <= zeroGiftAmount && isGiftCategoryFields(it) {
		text := it.ArticleName + " " + it.ArticleCode + " " + it.BrandName
		if !cashCouponRe.MatchString(text) {
			return false
		}
	}
	uncat := f.Uncategorized
	if uncat == "" {
		uncat = "未分類"
	}
	for lvl := range 5 {
		sel := f.Facets[lvl]
		if len(sel) == 0 {
			continue
		}
		code, name := itemCatCodeName(it, lvl)
		lbl := formatCategoryLabel(code, name, uncat)
		fallback := name
		if fallback == "" {
			fallback = uncat
		}
		if !sel[lbl] && !sel[fallback] && (code == "" || !sel[code]) {
			return false
		}
	}
	if !itemMatchesSearch(it, f.Search) {
		return false
	}
	return true
}

// facetOptions returns the sorted category labels for level (0..4) among the
// rows that pass every active filter except that level's own.
func (r *periodRows) facetOptions(f itemFilterSpec, level int) []string {
	uncat := f.Uncategorized
	if uncat == "" {
		uncat = "未分類"
	}
	other := f
	other.Facets[level] = nil
	seen := make(map[string]bool)
	if r != nil {
		for i, sum := range r.sums(other).product {
			if sum.hit {
				code, name := itemCatCodeName(r.products[i].item, level)
				seen[formatCategoryLabel(code, name, uncat)] = true
			}
		}
	}
	// Ensure currently selected values remain visible so users can uncheck them.
	for v := range f.Facets[level] {
		seen[v] = true
	}
	return slices.Sorted(maps.Keys(seen))
}

type filteredTotals struct {
	SaleQuantity     float64
	SaleAmount       float64
	ReturnQuantity   float64
	ReturnAmount     float64
	NetQuantity      float64
	NetSalesAmount   float64
	SKUCount         int
	TransactionCount *float64
	TrendNetSales    *float64
}

func (s *rowSums) topRanked(metric string, limit int) []analysiscore.SalesAnalysisRankedItem {
	out := make([]analysiscore.SalesAnalysisRankedItem, 0, len(s.rows.groups))
	for i, sum := range s.byGroup() {
		if sum.hit {
			g := s.rows.groups[i]
			out = append(out, analysiscore.SalesAnalysisRankedItem{
				ID: g.id, Code: g.code, Name: g.name, Brand: g.brand, Amount: sum.net, Quantity: sum.netQty,
			})
		}
	}
	slices.SortFunc(out, func(a, b analysiscore.SalesAnalysisRankedItem) int {
		order := cmp.Compare(b.Amount, a.Amount)
		if metric == "quantity" {
			order = cmp.Compare(b.Quantity, a.Quantity)
		}
		return cmp.Or(order, cmp.Compare(a.ID, b.ID))
	})
	if limit > 0 && len(out) > limit {
		// Let go of the products below the limit.
		out = slices.Clone(out[:limit])
	}
	return out
}

type categoryCompRow struct {
	ID        string
	Code      string
	Name      string
	Current   float64
	Previous  float64
	Previous2 float64
	YearAgo   float64
	HasCur    bool
	HasPrev   bool
	HasPrev2  bool
	HasYoY    bool
	QtyCur    float64
}

// sums returns the filtered sums of a period, nil when it is not loaded.
func buildCategoryComparison(sums func(key string) *rowSums, level int, uncat string) []categoryCompRow {
	if uncat == "" {
		uncat = "未分類"
	}
	rowsMap := make(map[string]*categoryCompRow)
	ensure := func(code, name string) *categoryCompRow {
		id := code
		if id == "" {
			id = name
		}
		if id == "" {
			id = uncat
		}
		r := rowsMap[id]
		if r == nil {
			disp := name
			if disp == "" {
				disp = code
			}
			if disp == "" {
				disp = uncat
			}
			r = &categoryCompRow{ID: id, Code: code, Name: disp}
			rowsMap[id] = r
		}
		if r.Name == uncat && name != "" {
			r.Name = name
		}
		return r
	}
	apply := func(key string, set func(r *categoryCompRow, amt, qty float64)) {
		period := sums(key)
		if period == nil {
			return
		}
		for i := range period.product {
			if sum := &period.product[i]; sum.hit {
				set(ensure(itemCatCodeName(period.rows.products[i].item, level)), sum.net, sum.netQty)
			}
		}
	}
	apply("current", func(r *categoryCompRow, amt, qty float64) { r.Current += amt; r.QtyCur += qty; r.HasCur = true })
	apply("previous", func(r *categoryCompRow, amt, _ float64) { r.Previous += amt; r.HasPrev = true })
	apply("previous2", func(r *categoryCompRow, amt, _ float64) { r.Previous2 += amt; r.HasPrev2 = true })
	apply("yearAgo", func(r *categoryCompRow, amt, _ float64) { r.YearAgo += amt; r.HasYoY = true })
	apply("lastYear", func(r *categoryCompRow, amt, _ float64) { r.YearAgo += amt; r.HasYoY = true })

	out := make([]categoryCompRow, 0, len(rowsMap))
	for _, r := range rowsMap {
		out = append(out, *r)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Current != out[j].Current {
			return out[i].Current > out[j].Current
		}
		return out[i].Name < out[j].Name
	})
	return out
}

type storeCompRow struct {
	BusinessID string
	Label      string
	CurrentNet float64
	HasCurrent bool
	PrevNet    float64
	HasPrev    bool
	YearAgoNet float64
	HasYearAgo bool
	SaleAmount float64
	ReturnAmt  float64
	NetQty     float64
	TxCount    *float64
	Basket     *float64
}

func storeRowsHaveTransactions(rows []storeCompRow) bool {
	for i := range rows {
		if rows[i].TxCount != nil {
			return true
		}
	}
	return false
}

func buildStoreComparisonRows(
	res *desktop.SalesAnalysisResult,
	sums func(key string) *rowSums,
	f itemFilterSpec,
) []storeCompRow {
	if res == nil {
		return nil
	}
	scoped := f.scoped()
	index := make(map[string]*storeCompRow)
	ensure := func(id, label string) *storeCompRow {
		r := index[id]
		if r == nil {
			r = &storeCompRow{BusinessID: id, Label: label}
			index[id] = r
		}
		if r.Label == "" && label != "" {
			r.Label = label
		}
		return r
	}
	// Seed known stores from current period / top-level stores.
	for _, st := range res.Stores {
		r := ensure(st.BusinessID, st.Label)
		r.TxCount = st.Totals.TransactionCount
		if st.Totals.TransactionCount != nil && *st.Totals.TransactionCount > 0 && st.Totals.TrendNetSalesAmount != nil {
			b := *st.Totals.TrendNetSalesAmount / *st.Totals.TransactionCount
			r.Basket = &b
		} else if st.Totals.TransactionCount != nil && *st.Totals.TransactionCount > 0 {
			b := st.Totals.NetSalesAmount / *st.Totals.TransactionCount
			r.Basket = &b
		}
	}

	if scoped {
		applyItems := func(key string, fn func(r *storeCompRow, sum *rowSum)) {
			period := sums(key)
			if period == nil {
				return
			}
			for i := range period.store {
				if sum := &period.store[i]; sum.hit {
					fn(ensure(period.rows.stores[i].id, period.rows.stores[i].label), sum)
				}
			}
		}
		applyItems("current", func(r *storeCompRow, sum *rowSum) {
			r.CurrentNet += sum.net
			r.SaleAmount += sum.sale
			r.ReturnAmt += sum.returned
			r.NetQty += sum.netQty
			r.HasCurrent = true
		})
		applyItems("previous", func(r *storeCompRow, sum *rowSum) {
			r.PrevNet += sum.net
			r.HasPrev = true
		})
		applyItems("yearAgo", func(r *storeCompRow, sum *rowSum) {
			r.YearAgoNet += sum.net
			r.HasYearAgo = true
		})
		applyItems("lastYear", func(r *storeCompRow, sum *rowSum) {
			r.YearAgoNet += sum.net
			r.HasYearAgo = true
		})
	} else {
		for _, p := range res.Periods {
			for _, st := range p.Stores {
				r := ensure(st.BusinessID, st.Label)
				switch p.Key {
				case "current":
					r.CurrentNet = st.Totals.NetSalesAmount
					r.SaleAmount = st.Totals.SaleAmount
					r.ReturnAmt = st.Totals.ReturnAmount
					r.NetQty = st.Totals.NetQuantity
					r.HasCurrent = true
					r.TxCount = st.Totals.TransactionCount
					if st.Totals.TransactionCount != nil && *st.Totals.TransactionCount > 0 && st.Totals.TrendNetSalesAmount != nil {
						b := *st.Totals.TrendNetSalesAmount / *st.Totals.TransactionCount
						r.Basket = &b
					} else if st.Totals.TransactionCount != nil && *st.Totals.TransactionCount > 0 {
						b := st.Totals.NetSalesAmount / *st.Totals.TransactionCount
						r.Basket = &b
					}
				case "previous":
					r.PrevNet = st.Totals.NetSalesAmount
					r.HasPrev = true
				case "yearAgo", "lastYear":
					r.YearAgoNet = st.Totals.NetSalesAmount
					r.HasYearAgo = true
				}
			}
		}
		// Fallback if result.Periods lacked current store summaries.
		for _, st := range res.Stores {
			r := ensure(st.BusinessID, st.Label)
			if !r.HasCurrent {
				r.CurrentNet = st.Totals.NetSalesAmount
				r.SaleAmount = st.Totals.SaleAmount
				r.ReturnAmt = st.Totals.ReturnAmount
				r.NetQty = st.Totals.NetQuantity
				r.HasCurrent = true
			}
		}
	}

	// The service counts transactions for the whole selection, never per store:
	// with one store selected, that count is the store's own.
	if res.SelectedStores == 1 && len(index) == 1 {
		totals := res.Totals
		for _, p := range res.Periods {
			if p.Key == "current" {
				totals = p.Totals
			}
		}
		for _, r := range index {
			if r.TxCount == nil && totals.TransactionCount != nil {
				r.TxCount = totals.TransactionCount
				if *totals.TransactionCount > 0 {
					net := totals.NetSalesAmount
					if totals.TrendNetSalesAmount != nil {
						net = *totals.TrendNetSalesAmount
					}
					r.Basket = floatPtr(net / *totals.TransactionCount)
				}
			}
		}
	}

	out := make([]storeCompRow, 0, len(index))
	for _, r := range index {
		out = append(out, *r)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].CurrentNet != out[j].CurrentNet {
			return out[i].CurrentNet > out[j].CurrentNet
		}
		return out[i].BusinessID < out[j].BusinessID
	})
	return out
}

type perfRow struct {
	Label    string
	Current  *float64
	Previous *float64
	YearAgo  *float64
	IsMoney  bool
}

func floatPtr(v float64) *float64 { return &v }

func buildPerformanceRows(
	cur, prev, yoy *filteredTotals,
	grossLbl, returnsLbl, netLbl, qtyLbl, txLbl, basketLbl string,
) []perfRow {
	pick := func(t *filteredTotals, fn func(*filteredTotals) *float64) *float64 {
		if t == nil {
			return nil
		}
		return fn(t)
	}
	basket := func(t *filteredTotals) *float64 {
		if t == nil || t.TransactionCount == nil || *t.TransactionCount <= 0 {
			return nil
		}
		if t.TrendNetSales != nil {
			return floatPtr(*t.TrendNetSales / *t.TransactionCount)
		}
		return floatPtr(t.NetSalesAmount / *t.TransactionCount)
	}
	return []perfRow{
		{Label: grossLbl, Current: pick(cur, func(t *filteredTotals) *float64 { return floatPtr(t.SaleAmount) }), Previous: pick(prev, func(t *filteredTotals) *float64 { return floatPtr(t.SaleAmount) }), YearAgo: pick(yoy, func(t *filteredTotals) *float64 { return floatPtr(t.SaleAmount) }), IsMoney: true},
		{Label: returnsLbl, Current: pick(cur, func(t *filteredTotals) *float64 { return floatPtr(t.ReturnAmount) }), Previous: pick(prev, func(t *filteredTotals) *float64 { return floatPtr(t.ReturnAmount) }), YearAgo: pick(yoy, func(t *filteredTotals) *float64 { return floatPtr(t.ReturnAmount) }), IsMoney: true},
		{Label: netLbl, Current: pick(cur, func(t *filteredTotals) *float64 { return floatPtr(t.NetSalesAmount) }), Previous: pick(prev, func(t *filteredTotals) *float64 { return floatPtr(t.NetSalesAmount) }), YearAgo: pick(yoy, func(t *filteredTotals) *float64 { return floatPtr(t.NetSalesAmount) }), IsMoney: true},
		{Label: qtyLbl, Current: pick(cur, func(t *filteredTotals) *float64 { return floatPtr(t.NetQuantity) }), Previous: pick(prev, func(t *filteredTotals) *float64 { return floatPtr(t.NetQuantity) }), YearAgo: pick(yoy, func(t *filteredTotals) *float64 { return floatPtr(t.NetQuantity) }), IsMoney: false},
		{Label: txLbl, Current: pick(cur, func(t *filteredTotals) *float64 { return t.TransactionCount }), Previous: pick(prev, func(t *filteredTotals) *float64 { return t.TransactionCount }), YearAgo: pick(yoy, func(t *filteredTotals) *float64 { return t.TransactionCount }), IsMoney: false},
		{Label: basketLbl, Current: basket(cur), Previous: basket(prev), YearAgo: basket(yoy), IsMoney: true},
	}
}

// Product details calculation matching desktop/frontend/src/lib/productDetails.ts.
type productDetailPeriodRow struct {
	Key        string
	Label      string
	From       string
	To         string
	HasData    bool
	Amount     float64
	Quantity   float64
	Gross      float64
	Returns    float64
	VsPrevious *float64
	Status     string
}

type productDetailStoreRow struct {
	StoreID    string
	StoreLabel string
	HasData    bool
	Amount     float64
	Quantity   float64
	Gross      float64
	Returns    float64
	Status     string
}

type productDetailData struct {
	Code            string
	Name            string
	Brand           string
	CurrentAmount   *float64
	CurrentQty      *float64
	VsPrevious      *float64
	CurrentLabel    string
	CurrentFrom     string
	CurrentTo       string
	CurrentStatus   string
	StoresWithSales *int
	StoresTotal     int
	PeriodRows      []productDetailPeriodRow
	StoreRows       []productDetailStoreRow
	Loading         bool
}

func buildProductDetailData(
	code, fallbackName string,
	periods []analysiscore.SalesAnalysisPeriodResult,
	periodItems map[string]*periodRows,
	selectedKey, locale string,
) productDetailData {
	target := strings.TrimSpace(code)
	out := productDetailData{Code: target, Name: fallbackName}

	loadingText := "載入中"
	completeText := "完整"
	partialText := "部分"
	noSalesText := "無銷售"
	unknownText := "未確認"
	if locale == "en" {
		loadingText = "Loading"
		completeText = "Complete"
		partialText = "Partial"
		noSalesText = "No sales"
		unknownText = "Unknown"
	}

	type storeSum struct{ amt, qty, gross, ret float64 }
	type bundle struct {
		period      analysiscore.SalesAnalysisPeriodResult
		missing     bool
		byStore     map[string]storeSum
		knownStores map[string]bool
		hasRows     bool
		totals      storeSum
	}

	storeLabels := make(map[string]string)
	bundles := make([]bundle, 0, len(periods))
	for _, p := range periods {
		rows := periodItems[p.Key]
		missing := rows == nil
		if missing && p.ItemCount == 0 && p.Complete {
			missing = false
		}
		known := make(map[string]bool, len(p.Stores))
		for _, st := range p.Stores {
			known[st.BusinessID] = true
			storeLabels[st.BusinessID] = st.Label
		}
		for _, iss := range p.Issues {
			if iss.StoreID != "" {
				delete(known, iss.StoreID)
				if _, exists := storeLabels[iss.StoreID]; !exists {
					if iss.StoreLabel != "" {
						storeLabels[iss.StoreID] = iss.StoreLabel
					} else {
						storeLabels[iss.StoreID] = iss.StoreID
					}
				}
			}
		}
		byStore := make(map[string]storeSum)
		var tot storeSum
		hasRows := false
		if rows != nil {
			for _, st := range rows.stores {
				if st.used && st.id != "" {
					known[st.id] = true
					if _, exists := storeLabels[st.id]; !exists {
						storeLabels[st.id] = st.label
					}
				}
			}
			group := slices.IndexFunc(rows.groups, func(g rowGroup) bool { return g.code == target })
			if target != "" && group >= 0 {
				hasRows = true
				out.Name = cmp.Or(out.Name, rows.groups[group].name)
				out.Brand = cmp.Or(out.Brand, rows.groups[group].brand)
				for i := range rows.rows {
					row := &rows.rows[i]
					if rows.products[row.product].group != int32(group) {
						continue
					}
					id := rows.stores[row.store].id
					s := byStore[id]
					s.amt += row.net
					s.qty += row.netQty
					s.gross += row.sale
					s.ret += row.returned
					byStore[id] = s
					tot.amt += row.net
					tot.qty += row.netQty
					tot.gross += row.sale
					tot.ret += row.returned
				}
			}
		}
		for _, iss := range p.Issues {
			delete(known, iss.StoreID)
		}
		bundles = append(bundles, bundle{
			period: p, missing: missing, byStore: byStore,
			knownStores: known, hasRows: hasRows, totals: tot,
		})
	}

	var curB, prevB, selB *bundle
	for i := range bundles {
		b := &bundles[i]
		if b.period.Key == "current" {
			curB = b
		}
		if b.period.Key == "previous" {
			prevB = b
		}
		if b.period.Key == selectedKey {
			selB = b
		}
	}
	if curB == nil && len(bundles) > 0 {
		curB = &bundles[0]
	}
	if selB == nil && len(bundles) > 0 {
		selB = &bundles[0]
	}

	for _, b := range bundles {
		status := completeText
		if b.missing {
			status = loadingText
		} else if !b.period.Complete {
			status = partialText
		}
		hasData := !b.missing && (b.period.Complete || b.hasRows)
		var vsPrev *float64
		if b.period.Key == "current" && b.period.Complete && prevB != nil && prevB.period.Complete && !b.missing && !prevB.missing {
			if r, ok := relativeChange(b.totals.amt, prevB.totals.amt); ok {
				vsPrev = &r
			}
		}
		out.PeriodRows = append(out.PeriodRows, productDetailPeriodRow{
			Key:        b.period.Key,
			Label:      periodDisplayLabel(b.period, locale),
			From:       b.period.From,
			To:         b.period.To,
			HasData:    hasData,
			Amount:     b.totals.amt,
			Quantity:   b.totals.qty,
			Gross:      b.totals.gross,
			Returns:    b.totals.ret,
			VsPrevious: vsPrev,
			Status:     status,
		})
	}

	if curB != nil {
		out.CurrentLabel = periodDisplayLabel(curB.period, locale)
		out.CurrentFrom = curB.period.From
		out.CurrentTo = curB.period.To
		if curB.missing {
			out.CurrentStatus = loadingText
			out.Loading = true
		} else if curB.period.Complete {
			out.CurrentStatus = completeText
		} else {
			out.CurrentStatus = partialText
		}
		if !curB.missing && (curB.period.Complete || curB.hasRows) {
			out.CurrentAmount = floatPtr(curB.totals.amt)
			out.CurrentQty = floatPtr(curB.totals.qty)
		}
		if curB.period.Key == "current" && curB.period.Complete && prevB != nil && prevB.period.Complete && !curB.missing && !prevB.missing {
			if r, ok := relativeChange(curB.totals.amt, prevB.totals.amt); ok {
				out.VsPrevious = &r
			}
		}
	} else {
		out.CurrentStatus = unknownText
	}

	ids := make([]string, 0, len(storeLabels))
	for id := range storeLabels {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	out.StoresTotal = len(ids)

	withSales := 0
	allKnown := selB != nil && selB.period.Complete && !selB.missing && len(ids) > 0
	for _, id := range ids {
		lbl := storeLabels[id]
		known := selB != nil && !selB.missing && selB.knownStores[id]
		if !known {
			allKnown = false
			out.StoreRows = append(out.StoreRows, productDetailStoreRow{
				StoreID: id, StoreLabel: lbl, HasData: false, Status: unknownText,
			})
			continue
		}
		sum, hasProd := selB.byStore[id]
		status := noSalesText
		if hasProd {
			status = completeText
			if sum.amt != 0 || sum.qty != 0 {
				withSales++
			}
		}
		out.StoreRows = append(out.StoreRows, productDetailStoreRow{
			StoreID: id, StoreLabel: lbl, HasData: true,
			Amount: sum.amt, Quantity: sum.qty, Gross: sum.gross, Returns: sum.ret, Status: status,
		})
	}
	if allKnown {
		out.StoresWithSales = &withSales
	}
	if selB != nil && selB.missing {
		out.Loading = true
	}
	return out
}

// Sales insights matching desktop/frontend/src/lib/salesInsights.ts.
type salesInsight struct {
	Kind       string // decline, growth, returns, leader
	Code       string
	Name       string
	Current    float64
	HasPrev    bool
	Previous   float64
	Difference float64
	HasPct     bool
	Percent    float64
	Quantity   float64
	Refunds    float64
}

func formatSavedTime(rfc3339, locale string) string {
	rfc3339 = strings.TrimSpace(rfc3339)
	if rfc3339 == "" {
		return ""
	}
	t, err := time.Parse(time.RFC3339, rfc3339)
	if err != nil {
		return rfc3339
	}
	lt := t.Local()
	if locale == "en" {
		return lt.Format("2006-01-02 15:04")
	}
	return lt.Format("2006/01/02 15:04")
}

func sortDirectionString(desc bool) string {
	if desc {
		return "desc"
	}
	return "asc"
}
