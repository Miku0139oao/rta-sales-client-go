package analysiscore

import (
	"encoding/json"
	"math"
	"math/rand/v2"
	"reflect"
	"strings"
	"testing"
)

// The memo judges each product once. It must still count exactly the rows the
// row-by-row rule accepts.
func TestPeriodMemoMatchesRowRule(t *testing.T) {
	rng := rand.New(rand.NewPCG(3, 4))
	pick := func(values ...string) string { return values[rng.IntN(len(values))] }
	stores := []SalesAnalysisStoreSummary{{BusinessID: "S1", Label: "中環"}, {BusinessID: "S2", Label: "Hair 店"}}
	period := SalesAnalysisPeriodResult{Key: "current", Stores: stores}
	for range 2000 {
		it := SalesAnalysisItem{
			StoreID: pick("S1", "S2"), ArticleCode: pick("A1", "A2", "A3", "", "B7", "B8"),
			ArticleName: pick("洗頭水", "Shampoo hair", "現金券", "印花", ""), BrandName: pick("", "Ahc"),
			Category1: pick("FREE GIFT", "個護"), Category2: pick("頭髮", "", "贈品"), Category2Code: pick("K", "", "L"),
			NetQuantity: float64(rng.IntN(9)),
		}
		if rng.IntN(3) > 0 {
			it.NetSalesAmount = float64(rng.IntN(4000)-400) / 4
		}
		period.Items = append(period.Items, it)
	}
	packed := PackPeriod(period)
	dropped := 0
	for i := range 64 {
		filter := reportMemoFilter{excludeZeroGifts: i&1 != 0, excludeStamps: i&2 != 0, mode: "blacklist", uncategorized: "未分類"}
		storeID := ""
		if i&4 != 0 {
			filter.search = "HAIR"
		}
		if i&8 != 0 {
			filter.facets = map[string][]string{"category2": {"K  頭髮", "未分類"}}
		}
		if i&16 != 0 {
			filter.categories = []string{"K"}
			if i&1 != 0 {
				filter.mode = "whitelist"
			}
		}
		if i&32 != 0 {
			filter.itemCodes = map[string]struct{}{"A1": {}, "B7": {}}
			storeID = "S2"
		}
		var want SalesAnalysisTotals
		products, categories := map[string]float64{}, map[string]float64{}
		for _, row := range packed.Rows {
			if storeID != "" && stores[row.S].BusinessID != storeID || !includePackedReportRow(packed.Dict, row, stores, filter, "category2") {
				dropped++
				continue
			}
			want.NetSalesAmount += row.Ns
			want.NetQuantity += row.Nq
			id := packedString(packed.Dict, row.Ac)
			if id == "" {
				id = packedString(packed.Dict, row.An)
			}
			if id == "" {
				continue
			}
			products[id] += row.Ns
			code, name := packedCategory(packed.Dict, row, "category2")
			if code == "" {
				code = name
			}
			if code != "" {
				categories[code] += row.Ns
			}
		}
		got := buildPeriodMemo(packed, stores, storeID, filter, "category2")
		if got.totals.NetSalesAmount != want.NetSalesAmount || got.totals.NetQuantity != want.NetQuantity {
			t.Fatalf("filter %06b: totals %+v, want %+v", i, got.totals, want)
		}
		gotProducts, gotCategories := map[string]float64{}, map[string]float64{}
		for id, product := range got.products {
			gotProducts[id] = product.Amount
		}
		for id, category := range got.categories {
			gotCategories[id] = category.amount
			sum := 0.0
			for _, ranked := range category.products {
				sum += ranked.Amount
			}
			if sum != category.amount {
				t.Fatalf("filter %06b: products of %s add up to %v, not %v", i, id, sum, category.amount)
			}
		}
		if !reflect.DeepEqual(gotProducts, products) || !reflect.DeepEqual(gotCategories, categories) {
			t.Fatalf("filter %06b: products or categories differ", i)
		}
	}
	if dropped == 0 {
		t.Fatal("the filters never dropped a row")
	}
}

func TestPackedRowsDecodeLikeJSON(t *testing.T) {
	want := SalesAnalysisPackedItems{PeriodKey: "current", Dict: []string{"", "a,]["}}
	rng := rand.New(rand.NewPCG(5, 6))
	for i := range 500 {
		want.Rows = append(want.Rows, SalesAnalysisPackedRow{
			S: i % 9, Ac: rng.IntN(1e6), An: i, K5: i % 3, T: float64(i % 2),
			Sa: -rng.Float64() * 1e9, Ra: rng.Float64() * 1e-9, Nq: -float64(i), Ns: math.Round(rng.Float64()*1e6) / 100,
		})
	}
	want.Rows = append(want.Rows, SalesAnalysisPackedRow{Sa: 1e300, Ns: math.MaxFloat64})
	raw, err := json.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	var got SalesAnalysisPackedItems
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatal("rows changed on the way through JSON")
	}
	if _, ok := scanPackedRows([]byte(strings.SplitN(string(raw), `"r":`, 2)[1][:1] + "]")); !ok {
		t.Fatal("the quick path refused an empty list")
	}

	for _, rows := range []string{`[ [1, 2 ,3] , [4] ]`, `[]`, `null`, `[[1,null,3]]`, `[{"s":1,"ac":2},[3]]`, `[[]]`} {
		var quick packedRows
		if err := json.Unmarshal([]byte(rows), &quick); err != nil {
			t.Fatalf("%s: %v", rows, err)
		}
		var raw []json.RawMessage
		_ = json.Unmarshal([]byte(rows), &raw)
		if len(quick) != len(raw) {
			t.Fatalf("%s: %d rows, want %d", rows, len(quick), len(raw))
		}
		for i := range raw {
			if row, err := unmarshalPackedRow(raw[i]); err != nil || row != quick[i] {
				t.Fatalf("%s row %d: %+v, want %+v (%v)", rows, i, quick[i], row, err)
			}
		}
	}
	var bad packedRows
	if json.Unmarshal([]byte(`[["x"]]`), &bad) == nil {
		t.Fatal("text was accepted as a number")
	}
}
