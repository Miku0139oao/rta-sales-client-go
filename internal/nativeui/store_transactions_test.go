package nativeui

import (
	"testing"

	"github.com/Miku0139oao/rta-sales-client-go/desktop"
)

// The service reports transactions for the whole selection only.
func TestStoreComparisonTransactions(t *testing.T) {
	store := func(id string, net float64) desktop.SalesAnalysisStoreSummary {
		return desktop.SalesAnalysisStoreSummary{BusinessID: id, Label: id, Totals: desktop.SalesAnalysisTotals{NetSalesAmount: net}}
	}
	result := func(stores ...desktop.SalesAnalysisStoreSummary) *desktop.SalesAnalysisResult {
		totals := desktop.SalesAnalysisTotals{NetSalesAmount: 990, TrendNetSalesAmount: floatPtr(1000), TransactionCount: floatPtr(10)}
		return &desktop.SalesAnalysisResult{
			SelectedStores: len(stores), Stores: stores,
			Periods: []desktop.SalesAnalysisPeriodResult{{Key: "current", Totals: totals, Stores: stores}},
		}
	}

	one := buildStoreComparisonRows(result(store("107", 990)), nil, itemFilterSpec{})
	if len(one) != 1 || one[0].TxCount == nil || *one[0].TxCount != 10 || one[0].Basket == nil || *one[0].Basket != 100 {
		t.Fatalf("one store = %+v, want 10 transactions of 100 on average", one)
	}
	if !storeRowsHaveTransactions(one) {
		t.Error("transaction columns are hidden for one store")
	}

	two := buildStoreComparisonRows(result(store("107", 490), store("108", 500)), nil, itemFilterSpec{})
	if len(two) != 2 || storeRowsHaveTransactions(two) {
		t.Errorf("two stores = %+v, want no per-store transactions", two)
	}
}
