package nativeui

import (
	"cmp"
	"math"
	"slices"
	"strings"

	"github.com/Miku0139oao/rta-sales-client-go/internal/analysiscore"
	"github.com/egoist/mygo/ui"
)

// periodRows holds one period's item rows. A period has up to ~200k rows but
// only a few thousand products, so the text lives once per product and a row
// keeps two indexes and its numbers. Filters run per product, not per row.
type periodRows struct {
	products []rowProduct
	stores   []rowStore
	groups   []rowGroup
	rows     []salesRow
}

type rowProduct struct {
	item  analysiscore.SalesAnalysisItem // product fields only
	group int32                          // index in groups, or -1 without code and name
}

type rowStore struct {
	id, label string
	used      bool // has at least one row
}

// rowGroup is everything sold under one item code; products under the same code
// can differ in category or brand.
type rowGroup struct{ id, code, name, brand string }

type salesRow struct {
	product, store                          int32
	transactions, saleQty, sale             float64
	returnQty, returnTransactions, returned float64
	netQty, net                             float64
}

// unpackPeriodRows decodes every packed row of a period.
func unpackPeriodRows(packed analysiscore.SalesAnalysisPackedItems, stores []analysiscore.SalesAnalysisStoreSummary) *periodRows {
	text := func(index int) string {
		if index <= 0 || index >= len(packed.Dict) {
			return ""
		}
		return packed.Dict[index]
	}
	out := &periodRows{rows: make([]salesRow, len(packed.Rows)), stores: make([]rowStore, len(stores)+1)}
	for i, st := range stores {
		out.stores[i] = rowStore{id: st.BusinessID, label: st.Label}
	}
	// The last store is the blank one, for rows that name none.
	products := make(map[[13]int32]int32)
	groups := make(map[string]int32)
	for i := range packed.Rows {
		row := &packed.Rows[i]
		key := [13]int32{
			int32(row.Ac), int32(row.An), int32(row.Br),
			int32(row.C1), int32(row.K1), int32(row.C2), int32(row.K2), int32(row.C3), int32(row.K3),
			int32(row.C4), int32(row.K4), int32(row.C5), int32(row.K5),
		}
		product, ok := products[key]
		if !ok {
			product = out.addProduct(analysiscore.SalesAnalysisItem{
				ArticleCode: text(row.Ac), ArticleName: text(row.An), BrandName: text(row.Br),
				Category1: text(row.C1), Category1Code: text(row.K1),
				Category2: text(row.C2), Category2Code: text(row.K2),
				Category3: text(row.C3), Category3Code: text(row.K3),
				Category4: text(row.C4), Category4Code: text(row.K4),
				Category5: text(row.C5), Category5Code: text(row.K5),
			}, groups)
			products[key] = product
		}
		store := len(stores)
		if row.S >= 0 && row.S < len(stores) {
			store = row.S
		}
		out.stores[store].used = true
		out.rows[i] = salesRow{
			product: product, store: int32(store),
			transactions: row.T, saleQty: row.Sq, sale: row.Sa,
			returnQty: row.Rq, returnTransactions: row.Rt, returned: row.Ra,
			netQty: row.Nq, net: row.Ns,
		}
	}
	return out
}

// addProduct appends a product; groups maps item codes to r.groups.
func (r *periodRows) addProduct(item analysiscore.SalesAnalysisItem, groups map[string]int32) int32 {
	code, name := strings.TrimSpace(item.ArticleCode), strings.TrimSpace(item.ArticleName)
	group := int32(-1)
	if code != "" || name != "" {
		key := "c" + code
		if code == "" {
			key = "n" + name
		}
		var ok bool
		if group, ok = groups[key]; !ok {
			group = int32(len(r.groups))
			groups[key] = group
			r.groups = append(r.groups, rowGroup{id: key[1:], code: code})
		}
		g := &r.groups[group]
		g.name = cmp.Or(g.name, name)
		g.brand = cmp.Or(g.brand, strings.TrimSpace(item.BrandName))
	}
	r.products = append(r.products, rowProduct{item: item, group: group})
	return int32(len(r.products) - 1)
}

// item returns row i as a full record.
func (r *periodRows) item(i int32) analysiscore.SalesAnalysisItem {
	row := &r.rows[i]
	out := r.products[row.product].item
	out.StoreID, out.StoreLabel = r.stores[row.store].id, r.stores[row.store].label
	out.TransactionCount, out.SaleQuantity, out.SaleAmount = row.transactions, row.saleQty, row.sale
	out.ReturnQuantity, out.ReturnTransactionCount, out.ReturnAmount = row.returnQty, row.returnTransactions, row.returned
	out.NetQuantity, out.NetSalesAmount = row.netQty, row.net
	return out
}

// rowFilter is an itemFilterSpec worked out for the products and stores of one
// period. It keeps exactly the rows itemMatchesFilter accepts.
type rowFilter struct {
	all      bool
	product  []bool // passes group, stamps and categories
	zeroGift []bool // dropped when the row sold for nothing
	searchP  []bool // the product matches the search; nil without one
	searchS  []bool // the store matches the search
}

func (r *periodRows) filter(f itemFilterSpec) *rowFilter {
	if !f.scoped() {
		return &rowFilter{all: true}
	}
	search := f.Search
	f.Search = ""
	out := &rowFilter{product: make([]bool, len(r.products)), zeroGift: make([]bool, len(r.products))}
	plain, gifts := f, itemFilterSpec{ExcludeZeroGifts: f.ExcludeZeroGifts}
	plain.ExcludeZeroGifts = false
	for i := range r.products {
		item := r.products[i].item
		out.product[i] = itemMatchesFilter(item, plain)
		out.zeroGift[i] = !itemMatchesFilter(item, gifts) // its amount is zero here
	}
	if strings.TrimSpace(search) != "" {
		out.searchP, out.searchS = r.search(search)
	}
	return out
}

func (r *periodRows) search(term string) (products, stores []bool) {
	products, stores = make([]bool, len(r.products)), make([]bool, len(r.stores))
	for i := range r.products {
		products[i] = itemMatchesSearch(r.products[i].item, term)
	}
	for i, st := range r.stores {
		stores[i] = itemMatchesSearch(analysiscore.SalesAnalysisItem{StoreID: st.id, StoreLabel: st.label}, term)
	}
	return products, stores
}

func (f *rowFilter) keeps(row *salesRow) bool {
	if f.all {
		return true
	}
	return f.product[row.product] &&
		!(f.zeroGift[row.product] && math.Abs(row.net) <= zeroGiftAmount) &&
		(f.searchP == nil || f.searchP[row.product] || f.searchS[row.store])
}

type rowSum struct {
	hit                 bool
	saleQty, sale       float64
	returnQty, returned float64
	netQty, net         float64
}

func (a *rowSum) add(saleQty, sale, returnQty, returned, netQty, net float64) {
	a.hit = true
	a.saleQty += saleQty
	a.sale += sale
	a.returnQty += returnQty
	a.returned += returned
	a.netQty += netQty
	a.net += net
}

func (a *rowSum) merge(b *rowSum) {
	a.add(b.saleQty, b.sale, b.returnQty, b.returned, b.netQty, b.net)
}

// A sum is finite only when everything added to it was.
func (a *rowSum) finite() bool { return allFinite(a.net, a.netQty, a.returned) }

// rowSums is what every chart and table reads: one pass over the kept rows.
type rowSums struct {
	rows    *periodRows
	total   rowSum
	product []rowSum
	store   []rowSum
}

func (r *periodRows) sums(f itemFilterSpec) *rowSums {
	out := &rowSums{rows: r, product: make([]rowSum, len(r.products)), store: make([]rowSum, len(r.stores))}
	filter := r.filter(f)
	for i := range r.rows {
		row := &r.rows[i]
		if !filter.keeps(row) {
			continue
		}
		out.product[row.product].add(row.saleQty, row.sale, row.returnQty, row.returned, row.netQty, row.net)
		out.store[row.store].add(row.saleQty, row.sale, row.returnQty, row.returned, row.netQty, row.net)
	}
	for i := range out.product {
		if out.product[i].hit {
			out.total.merge(&out.product[i])
		}
	}
	return out
}

// byGroup folds the products into item codes, indexed like rows.groups.
func (s *rowSums) byGroup() []rowSum {
	out := make([]rowSum, len(s.rows.groups))
	for i := range s.product {
		if group := s.rows.products[i].group; group >= 0 && s.product[i].hit {
			out[group].merge(&s.product[i])
		}
	}
	return out
}

func (s *rowSums) totals() filteredTotals {
	out := filteredTotals{
		SaleQuantity: s.total.saleQty, SaleAmount: s.total.sale,
		ReturnQuantity: s.total.returnQty, ReturnAmount: s.total.returned,
		NetQuantity: s.total.netQty, NetSalesAmount: s.total.net,
	}
	for i, sum := range s.byGroup() {
		if sum.hit && s.rows.groups[i].code != "" {
			out.SKUCount++
		}
	}
	return out
}

// periodSums returns the filtered sums of a period, or nil when its rows are
// not loaded.
func (s *State) periodSums(key string) *rowSums {
	rows := s.analysisPeriodItems[key]
	if rows == nil {
		return nil
	}
	return rowsValue(s, "sums:"+key, func() *rowSums { return rows.sums(s.currentFilterSpec()) })
}

type productOrder struct {
	key  string
	rows []int32
}

// productRowOrder lists the rows of the products tab, filtered and sorted.
// Paging reads from it without sorting again.
func (s *State) productRowOrder(periodKey string, rows *periodRows) []int32 {
	search := normalizeSearchText(s.analysisItemSearch)
	store := strings.TrimSpace(s.analysisItemStore)
	slot := rowsValue(s, "product-order", func() *productOrder { return &productOrder{} })
	key := strings.Join([]string{periodKey, store, search, sortOrderSignature(s.analysisItemSortSt.Column, s.analysisItemSortSt.Descending)}, "\x00")
	if slot.key != key {
		slot.key, slot.rows = key, rows.order(s.currentFilterSpec(), store, search, s.analysisItemSortSt)
	}
	return slot.rows
}

func (r *periodRows) order(f itemFilterSpec, storeID, search string, sortBy ui.SortOrder) []int32 {
	filter := r.filter(f)
	var searchP, searchS []bool
	if search != "" {
		searchP, searchS = r.search(search)
	}
	out := make([]int32, 0, len(r.rows))
	for i := range r.rows {
		row := &r.rows[i]
		if filter.keeps(row) && (storeID == "" || r.stores[row.store].id == storeID) &&
			(searchP == nil || searchP[row.product] || searchS[row.store]) {
			out = append(out, int32(i))
		}
	}

	column, descending := sortBy.Column, sortBy.Descending
	if column == "" {
		column, descending = "amount", true
	}
	// Text columns sort by the rank of the product or store, so every
	// comparison is between numbers.
	rank := func(n int, text func(i int) string) []float64 {
		order := make([]int, n)
		for i := range order {
			order[i] = i
		}
		slices.SortStableFunc(order, func(a, b int) int { return cmp.Compare(text(a), text(b)) })
		ranks := make([]float64, n)
		for i, index := range order {
			if i > 0 && text(index) == text(order[i-1]) {
				ranks[index] = ranks[order[i-1]]
			} else {
				ranks[index] = float64(i)
			}
		}
		return ranks
	}
	var value func(row *salesRow) float64
	switch column {
	case "store":
		ranks := rank(len(r.stores), func(i int) string { return r.stores[i].id })
		value = func(row *salesRow) float64 { return ranks[row.store] }
	case "code":
		ranks := rank(len(r.products), func(i int) string { return r.products[i].item.ArticleCode })
		value = func(row *salesRow) float64 { return ranks[row.product] }
	case "name":
		ranks := rank(len(r.products), func(i int) string { return r.products[i].item.ArticleName })
		value = func(row *salesRow) float64 { return ranks[row.product] }
	case "tx":
		value = func(row *salesRow) float64 { return row.transactions }
	case "gross":
		value = func(row *salesRow) float64 { return row.sale }
	case "ret":
		value = func(row *salesRow) float64 { return row.returned }
	case "qty":
		value = func(row *salesRow) float64 { return row.netQty }
	default:
		value = func(row *salesRow) float64 { return row.net }
	}
	type keyed struct {
		value float64
		row   int32
	}
	sorted := make([]keyed, len(out))
	for i, row := range out {
		sorted[i] = keyed{value(&r.rows[row]), row}
	}
	slices.SortFunc(sorted, func(a, b keyed) int {
		order := cmp.Compare(a.value, b.value)
		if descending {
			order = -order
		}
		return cmp.Or(order, cmp.Compare(a.row, b.row))
	})
	for i := range sorted {
		out[i] = sorted[i].row
	}
	return out
}
