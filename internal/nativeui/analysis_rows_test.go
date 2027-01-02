package nativeui

import (
	"cmp"
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/Miku0139oao/rta-sales-client-go/internal/analysiscore"
	"github.com/egoist/mygo/ui"
)

// packItems stores full records the way a loaded period does.
func packItems(items []analysiscore.SalesAnalysisItem) *periodRows {
	var stores []analysiscore.SalesAnalysisStoreSummary
	for _, it := range items {
		st := analysiscore.SalesAnalysisStoreSummary{BusinessID: it.StoreID, Label: it.StoreLabel}
		if !slices.Contains(stores, st) {
			stores = append(stores, st)
		}
	}
	return unpackPeriodRows(analysiscore.PackPeriod(analysiscore.SalesAnalysisPeriodResult{Key: "x", Stores: stores, Items: items}), stores)
}

func packPeriods(periods map[string][]analysiscore.SalesAnalysisItem) map[string]*periodRows {
	out := make(map[string]*periodRows, len(periods))
	for key, items := range periods {
		out[key] = packItems(items)
	}
	return out
}

func sumItems(items []analysiscore.SalesAnalysisItem) *rowSums {
	return packItems(items).sums(itemFilterSpec{})
}

// The shared per-product filter must keep exactly the rows the item-by-item
// rules keep, for every mix of filters.
func TestPeriodRowsMatchItemRules(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 2))
	pick := func(values ...string) string { return values[rng.IntN(len(values))] }
	var items []analysiscore.SalesAnalysisItem
	for i := range 3000 {
		code := pick("A1", "A2", "A3", " A3 ", "", fmt.Sprint(rng.IntN(60)))
		amount := pick("0", "x")
		it := analysiscore.SalesAnalysisItem{
			StoreID: pick("S1", "S2", "S3"), ArticleCode: code,
			ArticleName: pick("洗頭水", "Shampoo", "現金券", "印花", ""), BrandName: pick("", "Ahc", "印花牌"),
			Category1: pick("個護", "FREE GIFT", "贈品", ""), Category1Code: pick("A", ""),
			Category2: pick("Hair", "頭髮"), Category3: pick("", "印花"),
			NetQuantity: float64(i % 7), SaleQuantity: float64(i % 9), TransactionCount: float64(i % 5),
		}
		it.StoreLabel = it.StoreID + " 店 hair"
		if it.StoreID != "S2" {
			it.StoreLabel = it.StoreID + " 店"
		}
		if amount != "0" {
			it.NetSalesAmount = float64(rng.IntN(4000)-500) / 4
			it.SaleAmount, it.ReturnAmount = it.NetSalesAmount+2, 2
		}
		items = append(items, it)
	}
	rows := packItems(items)
	if len(rows.rows) != len(items) || len(rows.products) >= len(items) {
		t.Fatalf("%d rows, %d products for %d items", len(rows.rows), len(rows.products), len(items))
	}
	for i, it := range items {
		if got := rows.item(int32(i)); got != it {
			t.Fatalf("row %d = %+v, want %+v", i, got, it)
		}
	}

	dropped := 0
	for i := range 64 {
		f := itemFilterSpec{ExcludeZeroGifts: i&1 != 0, ExcludeStamps: i&2 != 0, Uncategorized: "未分類"}
		if i&4 != 0 {
			f.GroupCodes = map[string]struct{}{"A1": {}, "A3": {}, "7": {}}
		}
		if i&8 != 0 {
			f.Search = " HAIR"
		}
		if i&16 != 0 {
			f.Facets[0] = map[string]bool{"未分類": true, "A  個護": true}
		}
		if i&32 != 0 {
			f.Facets[1] = map[string]bool{"Hair": true}
		}
		var want []int32
		var total rowSum
		codes := map[string]bool{}
		byCode := map[string]float64{}
		for n, it := range items {
			if !itemMatchesFilter(it, f) {
				continue
			}
			want = append(want, int32(n))
			total.add(it.SaleQuantity, it.SaleAmount, it.ReturnQuantity, it.ReturnAmount, it.NetQuantity, it.NetSalesAmount)
			if code := strings.TrimSpace(it.ArticleCode); code != "" {
				codes[code] = true
				byCode[code] += it.NetSalesAmount
			}
		}
		dropped += len(items) - len(want)
		got := rows.order(f, "", "", ui.SortOrder{})
		slices.Sort(got)
		if !slices.Equal(got, want) {
			t.Fatalf("filter %06b keeps %d rows, want %d", i, len(got), len(want))
		}
		sums := rows.sums(f)
		totals := sums.totals()
		if totals.NetSalesAmount != total.net || totals.SaleAmount != total.sale || totals.NetQuantity != total.netQty ||
			totals.ReturnAmount != total.returned || totals.SKUCount != len(codes) {
			t.Fatalf("filter %06b: totals %+v, want %+v and %d products", i, totals, total, len(codes))
		}
		for _, ranked := range sums.topRanked("amount", 0) {
			if ranked.Code != "" && ranked.Amount != byCode[ranked.Code] {
				t.Fatalf("filter %06b: %s sold %v, want %v", i, ranked.Code, ranked.Amount, byCode[ranked.Code])
			}
		}
	}
	if dropped == 0 {
		t.Fatal("the filters never dropped a row")
	}

	for column, value := range map[string]func(a, b analysiscore.SalesAnalysisItem) int{
		"name": func(a, b analysiscore.SalesAnalysisItem) int { return cmp.Compare(a.ArticleName, b.ArticleName) },
		"ret":  func(a, b analysiscore.SalesAnalysisItem) int { return cmp.Compare(a.ReturnAmount, b.ReturnAmount) },
	} {
		for _, descending := range []bool{false, true} {
			order := rows.order(itemFilterSpec{}, "S1", "", ui.SortOrder{Column: column, Descending: descending})
			for i := 1; i < len(order); i++ {
				a, b := rows.item(order[i-1]), rows.item(order[i])
				c := value(a, b)
				if descending {
					c = -c
				}
				if c > 0 || b.StoreID != "S1" {
					t.Fatalf("%s descending=%t is out of order at %d", column, descending, i)
				}
			}
		}
	}

	items[5].NetSalesAmount = math.NaN()
	if packItems(items).sums(itemFilterSpec{}).total.finite() {
		t.Fatal("an invalid amount went unnoticed")
	}
}
