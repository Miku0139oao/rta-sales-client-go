package analysiscore_test

import (
	"bytes"
	"encoding/json"
	"math"
	"reflect"
	"strings"
	"testing"
	"time"

	core "github.com/Miku0139oao/rta-sales-client-go/internal/analysiscore"
	"github.com/Miku0139oao/rta-sales-client-go/rtasales"
	"github.com/xuri/excelize/v2"
)

func testDate(text string) time.Time {
	value, err := time.ParseInLocation("2006-01-02", text, time.Local)
	if err != nil {
		panic(err)
	}
	return value
}

func article(code string, amount float64) rtasales.SaleItem {
	return rtasales.SaleItem{
		Matnr: code, ArticleName: "商品 " + code, BrandName: "品牌",
		PurchaseCategory1Name: "Health", PurchaseCategory1Code: "H",
		PurchaseCategory2Name: "Vitamins", PurchaseCategory2Code: "V",
		TPTransactionCount: 2, TPSaleQuantity: 3, TPSaleAmount: amount + 10,
		TPReturnTransactionCount: 1, TPReturnSaleQuantity: 1, TPReturnSaleAmount: 10,
		TPGrossSaleQuantity: 2, TPGrossSaleAmount: amount,
	}
}

func TestBuildPeriodDiscardsFailedStoreRowsBeforePackingNextStore(t *testing.T) {
	bad := article("invalid", math.NaN())
	period, packed := core.BuildPeriod(core.Period{Key: "current", From: testDate("2026-08-03"), To: testDate("2026-08-04")},
		[]rtasales.Store{{BusinessID: "A", Label: "First"}, {BusinessID: "B", Label: "Second"}},
		[]core.Outcome{
			{Result: &rtasales.SalesResult{Items: []rtasales.SaleItem{article("valid-before-error", 100), bad}}},
			{Result: &rtasales.SalesResult{Items: []rtasales.SaleItem{article("valid-B", 40)}}},
		})
	if period.Complete || period.SuccessfulStores != 1 || len(period.Issues) != 1 || period.Issues[0].StoreID != "A" {
		t.Fatalf("invalid store should be an issue: %+v", period)
	}
	if period.ItemCount != 1 || period.Totals.NetSalesAmount != 40 || len(packed.Rows) != 1 {
		t.Fatalf("failed store leaked staged rows: count=%d amount=%v packed=%+v", period.ItemCount, period.Totals.NetSalesAmount, packed)
	}
	items := core.UnpackItems(packed, period.Stores)
	if len(items) != 1 || items[0].StoreID != "B" || items[0].ArticleCode != "valid-B" || packed.Rows[0].S != 0 {
		t.Fatalf("failed store shifted subsequent store identities: %+v rows=%+v", items, packed.Rows)
	}
}

func TestPackedWireRoundTripAndStoreFilterPreserveSourceFields(t *testing.T) {
	stores := []rtasales.Store{{BusinessID: "A", Label: "First"}, {BusinessID: "B", Label: "Second"}}
	period, packed := core.BuildPeriod(core.Period{Key: "current", From: testDate("2026-08-03"), To: testDate("2026-08-04")}, stores,
		[]core.Outcome{
			{Result: &rtasales.SalesResult{Items: []rtasales.SaleItem{article("a", 100)}}},
			{Result: &rtasales.SalesResult{Items: []rtasales.SaleItem{article("b", 40)}}},
		})
	wire, err := json.Marshal(packed)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(wire, []byte(`"k":"current"`)) || !bytes.Contains(wire, []byte(`"r":[[`)) {
		t.Fatalf("compact frontend wire format changed: %s", wire)
	}
	var decoded core.SalesAnalysisPackedItems
	if err := json.Unmarshal(wire, &decoded); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(core.UnpackItems(packed, period.Stores), core.UnpackItems(decoded, period.Stores)) {
		t.Fatal("compact wire lost source fields")
	}
	filtered := core.FilterItems(decoded, period.Stores, "B")
	items := core.UnpackItems(filtered, []core.SalesAnalysisStoreSummary{period.Stores[1]})
	if len(items) != 1 || items[0].StoreID != "B" || items[0].Category2Code != "V" ||
		items[0].ArticleCode != "b" || items[0].NetSalesAmount != 40 || items[0].ReturnAmount != 10 {
		t.Fatalf("filtered detail changed labels or values: %+v", items)
	}
	if missing := core.FilterItems(decoded, period.Stores, "not-selected"); len(missing.Rows) != 0 {
		t.Fatal("unknown store filter exposed rows")
	}
}

func TestAlignedWeeklyComparisonAggregatesOnlyQueriedDaysAcrossStores(t *testing.T) {
	current := core.Period{Key: "current", From: testDate("2026-08-01"), To: testDate("2026-08-03"), IncludeTrend: true}
	previous := core.Period{Key: "previous", From: testDate("2026-07-25"), To: testDate("2026-07-27"), IncludeTrend: true}
	currentTrend := core.MergeTrends([]*rtasales.SalesResult{
		{TrendDays: []rtasales.TrendDay{{Date: "2026-07-27", GrossSaleAmount: 999}, {Date: "2026-08-01", GrossSaleAmount: 80}, {Date: "2026-08-02", GrossSaleAmount: 70}, {Date: "2026-08-03", GrossSaleAmount: 30}}},
		{TrendDays: []rtasales.TrendDay{{Date: "2026-08-01", GrossSaleAmount: 20}, {Date: "2026-08-03", GrossSaleAmount: 10}}},
	})
	previousTrend := core.MergeTrends([]*rtasales.SalesResult{
		{TrendDays: []rtasales.TrendDay{{Date: "2026-07-24", GrossSaleAmount: 999}, {Date: "2026-07-25", GrossSaleAmount: 40}, {Date: "2026-07-26", GrossSaleAmount: 20}, {Date: "2026-07-27", GrossSaleAmount: 10}}},
		{TrendDays: []rtasales.TrendDay{{Date: "2026-07-25", GrossSaleAmount: 5}, {Date: "2026-07-27", GrossSaleAmount: 5}}},
	})
	weeks := core.BuildWeeks([]core.Period{previous, current}, [][]core.Outcome{
		{{}, {}, {Result: previousTrend}}, {{}, {}, {Result: currentTrend}},
	}, 1, 2)
	if len(weeks) != 2 || weeks[0].From != "2026-08-01" || weeks[0].To != "2026-08-02" || weeks[1].From != "2026-08-03" {
		t.Fatalf("weekly ranges escaped the requested window: %+v", weeks)
	}
	if weeks[0].Totals.SalesTW != 170 || weeks[0].Totals.SalesLW != 65 ||
		weeks[0].Totals.WeekdaySalesTW != 0 || weeks[1].Totals.SalesTW != 40 || weeks[1].Totals.SalesLW != 15 {
		t.Fatalf("weekly aggregation included lookback days or lost store sums: %+v", weeks)
	}
}

func TestWorkbookExportStoresFormulaShapedNamesAsText(t *testing.T) {
	formulaName := `=HYPERLINK("https://example.invalid","商品")`
	data, err := core.BuildWorkbook(core.AnalysisWorkbookRequest{
		Filename: "report.xlsx", Context: []string{"範圍：選取門店"},
		Sheets: []core.AnalysisTableSheet{{Name: "分類/報表", Columns: []core.AnalysisTableColumn{{Label: "商品", Format: "text"}, {Label: "佔比", Format: "share"}}, Rows: [][]any{{formulaName, float64(0.125)}}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	book, err := excelize.OpenReader(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = book.Close() }()
	sheets := book.GetSheetList()
	if len(sheets) != 2 || !strings.HasPrefix(sheets[1], "01_") || strings.Contains(sheets[1], "/") {
		t.Fatalf("unexpected exported sheets: %v", sheets)
	}
	if formula, err := book.GetCellFormula(sheets[1], "A2"); err != nil || formula != "" {
		t.Fatalf("product name became an executable formula: %q %v", formula, err)
	}
	if value, err := book.GetCellValue(sheets[1], "A2"); err != nil || value != formulaName {
		t.Fatalf("product text changed: %q %v", value, err)
	}
	if value, err := book.GetCellValue(sheets[1], "B2", excelize.Options{RawCellValue: true}); err != nil || value != "0.125" {
		t.Fatalf("share value was not preserved as numeric data: %q %v", value, err)
	}
}
