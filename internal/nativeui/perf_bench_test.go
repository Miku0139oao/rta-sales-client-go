package nativeui

import (
	"fmt"
	"runtime"
	"testing"
	"time"

	"github.com/Miku0139oao/rta-sales-client-go/desktop"
	"github.com/Miku0139oao/rta-sales-client-go/internal/analysiscore"
	"github.com/egoist/mygo/ui"
)

// benchPeriod is a chain-sized period: every store sells every product once.
func benchPeriod(key string, stores, products int, scale float64) analysiscore.SalesAnalysisPeriodResult {
	period := analysiscore.SalesAnalysisPeriodResult{Key: key, Label: key, From: "2026-08-01", To: "2026-08-31", Complete: true, SuccessfulStores: stores}
	tx := 1000.0
	for i := range stores {
		id := fmt.Sprint(100 + i)
		period.Stores = append(period.Stores, analysiscore.SalesAnalysisStoreSummary{BusinessID: id, Label: id + " - 門店", Totals: analysiscore.SalesAnalysisTotals{NetSalesAmount: float64(i+1) * 1000 * scale, TransactionCount: &tx}})
	}
	rows := make([]analysiscore.SalesAnalysisItem, 0, stores*products)
	for p := range products {
		code, name := fmt.Sprint(100000+p), fmt.Sprintf("商品 %d Shampoo", p)
		c1, c2, c3 := p%9, p%70, p%400
		for i := range stores {
			qty := float64((p*7+i*13)%23 + 1)
			amount := qty * (9.5 + float64(p%50)) * scale
			rows = append(rows, analysiscore.SalesAnalysisItem{
				StoreID: period.Stores[i].BusinessID, StoreLabel: period.Stores[i].Label, ArticleCode: code, ArticleName: name,
				Category1: fmt.Sprintf("部門%d", c1), Category1Code: fmt.Sprintf("A%d", c1),
				Category2: fmt.Sprintf("大類%d", c2), Category2Code: fmt.Sprintf("B%d", c2),
				Category3: fmt.Sprintf("中類%d", c3), Category3Code: fmt.Sprintf("C%d", c3),
				SaleQuantity: qty, SaleAmount: amount, NetQuantity: qty, NetSalesAmount: amount, TransactionCount: qty,
			})
			period.Totals.NetSalesAmount += amount
			period.Totals.SaleAmount += amount
			period.Totals.NetQuantity += qty
		}
	}
	period.Items, period.ItemCount = rows, len(rows)
	return period
}

func benchState(tb testing.TB) *State {
	tb.Helper()
	app, err := desktop.NewHeadlessApp(desktop.HeadlessOptions{Root: tb.TempDir(), RuntimeLabel: "bench"})
	if err != nil {
		tb.Fatal(err)
	}
	st := New(app, Options{SystemDarkFn: func() bool { return false }})
	st.settings.Locale, st.activePage, st.profilesLoading = "zh-TW", pageAnalysis, false
	st.analysisPeriodItems = map[string]*periodRows{}
	st.latestArticleNames = map[string]string{}
	res := &desktop.SalesAnalysisResult{From: "2026-08-01", To: "2026-08-31", Complete: true, SelectedStores: 50, SuccessfulStores: 50}
	for i, key := range []string{"current", "previous", "yearAgo"} {
		// 50 stores x 3,000 products = 150,000 rows per period.
		p := benchPeriod(key, 50, 3000, 1-float64(i)*0.1)
		st.analysisPeriodItems[key] = packItems(p.Items)
		p.Items = nil
		res.Periods = append(res.Periods, p)
	}
	res.Stores, res.Totals = res.Periods[0].Stores, res.Periods[0].Totals
	st.analysisResult = res
	st.rememberRowNames(st.analysisPeriodItems["current"])
	for g := range 30 {
		group := desktop.ManCodeGroup{ID: fmt.Sprint("g", g), Name: fmt.Sprintf("群組 %d", g)}
		for i := range 1000 {
			group.Codes = append(group.Codes, fmt.Sprint(100000+(g*97+i)%3000))
		}
		st.manGroups = append(st.manGroups, group)
	}
	return st
}

var benchTabs = []string{"overview", "stores", "categories", "focus", "products"}

func openBenchTab(st *State, id string) bool {
	for i, tab := range st.activeAnalysisTabs() {
		if tab.id == id {
			st.analysisTab = i
			return true
		}
	}
	return false
}

// BenchmarkFrame is a repaint with nothing changed: what hover, scrolling and
// every animation frame pay.
func BenchmarkFrame(b *testing.B) {
	st := benchState(b)
	run := func(name string, setup func()) {
		b.Run(name, func(b *testing.B) {
			setup()
			tt := ui.NewTester(st.View, 1280, 820)
			tt.Frame()
			tt.Advance(time.Second)
			b.ReportAllocs()
			for b.Loop() {
				tt.Frame()
			}
		})
	}
	for _, id := range benchTabs {
		run(id, func() {
			if !openBenchTab(st, id) {
				b.Fatalf("no tab %s", id)
			}
		})
	}
	run("products-in-group", func() { st.analysisGroupID = "g1" })
	st.analysisGroupID = ""
	run("product-dialog", func() { st.openProductDetails("100001", "商品 1") })
	st.productDetailOpen = false
	run("itemcodes", func() { st.activePage = pageItemCodes; st.manSelectedID = "g1" })
	run("itemcodes-search", func() { st.manSearch = "商品 29" })
}

// BenchmarkChange is the first frame after something changed the numbers.
func BenchmarkChange(b *testing.B) {
	st := benchState(b)
	for _, id := range benchTabs {
		b.Run(id, func(b *testing.B) {
			openBenchTab(st, id)
			tt := ui.NewTester(st.View, 1280, 820)
			tt.Frame()
			b.ReportAllocs()
			for b.Loop() {
				st.analysisItemsEpoch++
				tt.Frame()
			}
		})
	}
	b.Run("filtered-overview", func(b *testing.B) {
		openBenchTab(st, "overview")
		st.analysisGlobalSearchApplied = "shampoo 1"
		tt := ui.NewTester(st.View, 1280, 820)
		b.ReportAllocs()
		for b.Loop() {
			st.analysisItemsEpoch++
			tt.Frame()
		}
		st.analysisGlobalSearchApplied = ""
	})
}

// BenchmarkProductPage is the products tab: turning a page, and a new order.
func BenchmarkProductPage(b *testing.B) {
	st := benchState(b)
	rows := st.analysisPeriodItems["current"]
	b.Run("page", func(b *testing.B) {
		for b.Loop() {
			st.productRowOrder("current", rows)
		}
	})
	b.Run("sort", func(b *testing.B) {
		for b.Loop() {
			st.analysisItemSortSt = ui.SortOrder{Column: "name", Descending: !st.analysisItemSortSt.Descending}
			st.productRowOrder("current", rows)
		}
	})
}

// BenchmarkUnpackPeriod loads one period's rows for the screen.
func BenchmarkUnpackPeriod(b *testing.B) {
	p := benchPeriod("current", 50, 3000, 1)
	packed := analysiscore.PackPeriod(p)
	b.ReportAllocs()
	for b.Loop() {
		unpackPeriodRows(packed, p.Stores)
	}
}

// A loaded period must stay well under what full records took (304 bytes a row).
func TestRowMemory(t *testing.T) {
	p := benchPeriod("current", 50, 600, 1)
	packed := analysiscore.PackPeriod(p)
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	rows := unpackPeriodRows(packed, p.Stores)
	runtime.GC()
	runtime.ReadMemStats(&after)
	if perRow := float64(after.HeapAlloc-before.HeapAlloc) / float64(len(rows.rows)); perRow > 110 {
		t.Errorf("%.0f bytes per row, want at most 110", perRow)
	}
	runtime.KeepAlive(rows)
	runtime.KeepAlive(packed)
	runtime.KeepAlive(p)
}
