package nativeui

import (
	"compress/gzip"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Miku0139oao/rta-sales-client-go/desktop"
	"github.com/Miku0139oao/rta-sales-client-go/internal/analysiscore"
	"github.com/Miku0139oao/rta-sales-client-go/internal/reportexport"
)

type lazyTestReportDocument struct {
	Version   int                                         `json:"version"`
	SavedAt   time.Time                                   `json:"savedAt"`
	ProfileID string                                      `json:"profileId,omitempty"`
	Result    desktop.SalesAnalysisResult                 `json:"result"`
	Packed    map[string]desktop.SalesAnalysisPackedItems `json:"packed"`
}

func lazyTestPeriod(key, label string, base float64) analysiscore.SalesAnalysisPeriodResult {
	stores := []analysiscore.SalesAnalysisStoreSummary{{BusinessID: "107", Label: "Wan Chai"}, {BusinessID: "108", Label: "Tsim Sha Tsui"}}
	items := []analysiscore.SalesAnalysisItem{
		{StoreID: "107", StoreLabel: "Wan Chai", ArticleCode: "A1", ArticleName: "Alpha", Category1: "飲品", Category1Code: "L1A", Category2: "茶", Category2Code: "L2A", Category3: "綠茶", Category3Code: "L3A", NetQuantity: 2, NetSalesAmount: base + 10, SaleAmount: base + 10, SaleQuantity: 2},
		{StoreID: "108", StoreLabel: "Tsim Sha Tsui", ArticleCode: "B2", ArticleName: "Beta", Category1: "零食", Category1Code: "L1B", Category2: "糖", Category2Code: "L2B", Category3: "軟糖", Category3Code: "L3B", NetQuantity: 3, NetSalesAmount: base + 20, SaleAmount: base + 20, SaleQuantity: 3},
		{StoreID: "107", StoreLabel: "Wan Chai", ArticleCode: "A1", ArticleName: "Alpha", Category1: "飲品", Category1Code: "L1A", Category2: "茶", Category2Code: "L2A", Category3: "綠茶", Category3Code: "L3A", NetQuantity: 1, NetSalesAmount: base + 5, SaleAmount: base + 5, SaleQuantity: 1},
	}
	return analysiscore.SalesAnalysisPeriodResult{
		Key: key, Label: label, From: "2026-08-01", To: "2026-08-31", Complete: true,
		SuccessfulStores: len(stores), Stores: stores, ItemCount: len(items), Items: items,
		Totals: analysiscore.SalesAnalysisTotals{
			NetSalesAmount: 3*base + 35, SaleAmount: 3*base + 35,
			NetQuantity: 6, SaleQuantity: 6,
		},
	}
}

func writeLazyTestReportCache(t *testing.T, root string) {
	t.Helper()
	periods := []analysiscore.SalesAnalysisPeriodResult{
		lazyTestPeriod("current", "Current", 100),
		lazyTestPeriod("previous", "Previous", 80),
		lazyTestPeriod("yearAgo", "Year ago", 50),
	}
	document := lazyTestReportDocument{
		Version:   1,
		SavedAt:   time.Now(),
		ProfileID: "p1",
		Packed:    make(map[string]desktop.SalesAnalysisPackedItems, len(periods)),
	}
	document.Result = desktop.SalesAnalysisResult{
		OperationID: "op-lazy", From: "2026-08-01", To: "2026-08-31", Complete: true,
		SelectedStores: 2, SuccessfulStores: 2, Stores: periods[0].Stores,
	}
	for _, period := range periods {
		document.Packed[period.Key] = analysiscore.PackPeriod(period)
		period.Items = nil
		document.Result.Periods = append(document.Result.Periods, period)
	}
	analysiscore.Enrich(&document.Result, document.Packed)
	raw, err := json.Marshal(document)
	if err != nil {
		t.Fatalf("marshal report cache: %v", err)
	}
	file, err := os.Create(filepath.Join(root, "sales-report.json.gz"))
	if err != nil {
		t.Fatalf("create report cache: %v", err)
	}
	writer := gzip.NewWriter(file)
	if _, err := writer.Write(raw); err != nil {
		t.Fatalf("write report cache: %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("close gzip: %v", err)
	}
	if err := file.Close(); err != nil {
		t.Fatalf("close report cache: %v", err)
	}
}

func waitState(t *testing.T, st *State, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		var ok bool
		st.update(func() { ok = cond() })
		if ok {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestLazyHydrationLoadsOnlyActiveViewPeriods(t *testing.T) {
	app, err := desktop.NewHeadlessApp(desktop.HeadlessOptions{Root: t.TempDir(), RuntimeLabel: "test-lazy-hydration"})
	if err != nil {
		t.Fatalf("NewHeadlessApp: %v", err)
	}
	desktop.Start(app, context.Background())
	t.Cleanup(func() { desktop.Stop(app) })
	writeLazyTestReportCache(t, desktop.DataRoot(app))
	snapshot, err := app.LoadSalesAnalysisSnapshot()
	if err != nil || snapshot.Result == nil || snapshot.Result.OperationID != "op-lazy" {
		t.Fatalf("snapshot = %+v, err = %v", snapshot.Result, err)
	}

	st := New(app, Options{SystemDarkFn: func() bool { return false }})
	st.update(func() {
		st.analysisResult = snapshot.Result
		st.analysisOpID = snapshot.Result.OperationID
		st.analysisTab = 0
		st.onAnalysisDataReady()
	})
	waitState(t, st, "overview hydration", func() bool {
		return !st.analysisItemsLoading && len(st.analysisPeriodItems) == 2
	})
	st.update(func() {
		if _, ok := st.analysisPeriodItems["current"]; !ok {
			t.Fatalf("current period was not hydrated")
		}
		if _, ok := st.analysisPeriodItems["previous"]; !ok {
			t.Fatalf("previous period was not hydrated")
		}
		if _, ok := st.analysisPeriodItems["yearAgo"]; ok {
			t.Fatalf("overview must not hydrate yearAgo rows")
		}
	})
	waitState(t, st, "article names from all periods", func() bool {
		return st.latestArticleNames["A1"] == "Alpha" && st.latestArticleNames["B2"] == "Beta"
	})
	var totalsSum float64
	st.update(func() {
		totals := st.computePeriodTotals("current")
		if totals == nil {
			t.Fatalf("expected current totals")
		}
		totalsSum = totals.NetSalesAmount
	})
	if totalsSum != 335 {
		t.Fatalf("current net sales = %v, want 335", totalsSum)
	}

	// Categories also needs yearAgo rows (previous2 is absent from this report).
	st.update(func() {
		st.analysisTab = 2
		st.ensureActiveViewHydrated()
	})
	waitState(t, st, "categories hydration", func() bool {
		return !st.analysisItemsLoading && len(st.analysisPeriodItems) == 3
	})
	st.update(func() {
		if _, ok := st.analysisPeriodItems["yearAgo"]; !ok {
			t.Fatalf("categories tab should hydrate yearAgo rows")
		}
		rows := st.categoryComparisonRows(0)
		if len(rows) != 2 {
			t.Fatalf("category rows = %d, want 2", len(rows))
		}
	})

	// Returning to the overview releases the rows only categories needed.
	st.update(func() {
		st.analysisTab = 0
		st.ensureActiveViewHydrated()
		if _, ok := st.analysisPeriodItems["yearAgo"]; ok {
			t.Fatalf("overview should prune yearAgo rows after leaving categories")
		}
		if len(st.analysisPeriodItems) != 2 {
			t.Fatalf("overview hydrated periods = %d, want 2", len(st.analysisPeriodItems))
		}
	})

	// A failed period that the active view no longer needs is forgotten when
	// the view changes, so it cannot keep blocking exports.
	st.update(func() {
		st.analysisHydrationFailures["yearAgo"] = "boom"
		st.syncHydrationErrSummary()
		st.analysisTab = 2
		st.ensureActiveViewHydrated()
		st.analysisTab = 0
		st.ensureActiveViewHydrated()
		if _, failed := st.analysisHydrationFailures["yearAgo"]; failed {
			t.Fatalf("pruning categories should drop its yearAgo failure on overview")
		}
		if st.hasHydrationFailures() || st.analysisItemsErr != "" {
			t.Fatalf("stale failure state remained after pruning: %q", st.analysisItemsErr)
		}
	})

	// A period switch on the products tab never keeps the previous period's
	// page rows visible while the new period is missing.
	st.update(func() {
		st.analysisTab = 4
		st.analysisItemPeriod = "yearAgo"
		st.analysisItemResult = reportexport.UnpackedItemPage{Total: 99, Limit: 50, Items: st.analysisPeriodItems["current"]}
		st.analysisHydrationFailures["yearAgo"] = "boom"
		st.syncHydrationErrSummary()
		st.refreshItemsPage()
		if st.analysisItemResult.Total != 0 || len(st.analysisItemResult.Items) != 0 {
			t.Fatalf("stale product page rows survived period switch: total=%d", st.analysisItemResult.Total)
		}
		delete(st.analysisHydrationFailures, "yearAgo")
		st.syncHydrationErrSummary()
		st.analysisTab = 0
		st.analysisItemPeriod = "current"
	})

	// Scoped filters need every period on the overview.
	st.update(func() {
		st.analysisExclGifts = true
		st.ensureActiveViewHydrated()
	})
	waitState(t, st, "scoped overview hydration", func() bool {
		return !st.analysisItemsLoading && len(st.analysisPeriodItems) == 3
	})
	st.update(func() {
		st.analysisExclGifts = false
		st.ensureActiveViewHydrated()
		if len(st.analysisPeriodItems) != 2 {
			t.Fatalf("clearing filters should prune back to 2 periods, got %d", len(st.analysisPeriodItems))
		}
	})

	// The products tab hydrates the selected item period on demand.
	st.update(func() {
		st.analysisTab = 4
		st.analysisItemPeriod = "yearAgo"
		st.ensureActiveViewHydrated()
		st.refreshItemsPage()
	})
	waitState(t, st, "products yearAgo hydration", func() bool {
		_, hydrated := st.analysisPeriodItems["yearAgo"]
		return !st.analysisItemsLoading && hydrated && st.analysisItemResult.Total == 3
	})
}

func TestDerivedAnalysisCacheInvalidatesOnStateChanges(t *testing.T) {
	st := newTestState(t)
	stores := []analysiscore.SalesAnalysisStoreSummary{{BusinessID: "107", Label: "Wan Chai"}}
	current := lazyTestPeriod("current", "Current", 100)
	previous := lazyTestPeriod("previous", "Previous", 80)
	yearAgo := lazyTestPeriod("yearAgo", "Year ago", 50)
	current.Stores, previous.Stores, yearAgo.Stores = stores, stores, stores
	periods := []analysiscore.SalesAnalysisPeriodResult{current, previous, yearAgo}
	for index := range periods {
		periods[index].Items = nil
	}
	st.analysisResult = &desktop.SalesAnalysisResult{
		OperationID: "op-cache", From: "2026-08-01", To: "2026-08-31", Complete: true,
		SelectedStores: 1, SuccessfulStores: 1, Stores: stores, Periods: periods,
	}
	st.analysisOpID = "op-cache"
	st.analysisPeriodItemsOp = "op-cache"
	st.analysisPeriodItems = map[string][]analysiscore.SalesAnalysisItem{
		"current":  current.Items,
		"previous": previous.Items,
		"yearAgo":  yearAgo.Items,
	}
	st.analysisItemsEpoch++

	firstTotals := st.computePeriodTotals("current")
	secondTotals := st.computePeriodTotals("current")
	if firstTotals != secondTotals {
		t.Fatalf("expected cached period totals pointer to be reused")
	}
	if firstTotals.NetSalesAmount != 335 {
		t.Fatalf("current net sales = %v, want 335", firstTotals.NetSalesAmount)
	}
	firstTop := st.topRankedForCurrent("amount", 5)
	secondTop := st.topRankedForCurrent("amount", 5)
	if len(firstTop) == 0 || &firstTop[0] != &secondTop[0] {
		t.Fatalf("expected cached top ranking slice to be reused")
	}
	firstTables := st.viewTablesFor(tabOverview)
	secondTables := st.viewTablesFor(tabOverview)
	if len(firstTables) == 0 || len(secondTables) != len(firstTables) || &firstTables[0] != &secondTables[0] {
		t.Fatalf("expected cached view tables to be reused")
	}

	// A filter change invalidates the cache.
	st.analysisGlobalSearchApplied = "Beta"
	filtered := st.computePeriodTotals("current")
	if filtered == firstTotals {
		t.Fatalf("expected filter change to invalidate cached totals")
	}
	if filtered.NetSalesAmount != 120 {
		t.Fatalf("filtered net sales = %v, want 120", filtered.NetSalesAmount)
	}

	// Hydrated row changes bump the epoch and must invalidate too.
	st.analysisGlobalSearchApplied = ""
	st.analysisExclGifts = true
	beforeEpoch := st.computePeriodTotals("current")
	if beforeEpoch.NetSalesAmount != 335 {
		t.Fatalf("scoped totals = %v, want 335", beforeEpoch.NetSalesAmount)
	}
	st.analysisPeriodItems["current"] = append([]analysiscore.SalesAnalysisItem(nil), st.analysisPeriodItems["current"]...)
	st.analysisPeriodItems["current"][0].NetSalesAmount = 1000
	st.analysisItemsEpoch++
	afterEpoch := st.computePeriodTotals("current")
	if afterEpoch == beforeEpoch || afterEpoch.NetSalesAmount != 1225 {
		t.Fatalf("epoch bump did not refresh totals: %v", afterEpoch.NetSalesAmount)
	}

	// Changing ranking limit invalidates the overview view tables.
	beforeLimit := st.viewTablesFor(tabOverview)
	st.settings.RankingLimit = 5
	afterLimit := st.viewTablesFor(tabOverview)
	if len(beforeLimit) == 0 || len(afterLimit) == 0 || &beforeLimit[0] == &afterLimit[0] {
		t.Fatalf("expected ranking limit change to invalidate view tables")
	}
	// A cached view table search re-filters without losing the cached base.
	st.analysisTableSearch["top-sales"] = "Alpha"
	searched := st.viewTablesFor(tabOverview)
	foundSearch := false
	for _, table := range searched {
		if table.ID == "top-sales" {
			foundSearch = true
			if len(table.Rows) != 1 {
				t.Fatalf("searched top-sales rows = %d, want 1", len(table.Rows))
			}
		}
	}
	if !foundSearch {
		t.Fatalf("expected top-sales table in view tables")
	}
}

func newLazyReportState(t *testing.T) (*State, *desktop.SalesAnalysisResult) {
	t.Helper()
	app, err := desktop.NewHeadlessApp(desktop.HeadlessOptions{Root: t.TempDir(), RuntimeLabel: "test-lazy-report"})
	if err != nil {
		t.Fatalf("NewHeadlessApp: %v", err)
	}
	desktop.Start(app, context.Background())
	t.Cleanup(func() { desktop.Stop(app) })
	writeLazyTestReportCache(t, desktop.DataRoot(app))
	snapshot, err := app.LoadSalesAnalysisSnapshot()
	if err != nil || snapshot.Result == nil {
		t.Fatalf("snapshot = %+v, err = %v", snapshot.Result, err)
	}
	return New(app, Options{SystemDarkFn: func() bool { return false }}), snapshot.Result
}

func TestExpiredReportKeepsRowsAcrossNavigation(t *testing.T) {
	for _, expired := range []bool{true, false} {
		st, result := newLazyReportState(t)
		st.update(func() {
			st.activePage = pageAnalysis
			st.analysisResult = result
			st.analysisOpID = result.OperationID
			st.onAnalysisDataReady()
		})
		waitState(t, st, "hydration", func() bool { return len(st.analysisPeriodItems) == 2 })
		st.update(func() {
			st.analysisExpired = expired
			st.navigateTo(pageSettings)
			want := 0
			if expired {
				want = 2
			}
			if got := len(st.analysisPeriodItems); got != want {
				t.Errorf("expired=%t: %d periods kept off-screen, want %d", expired, got, want)
			}
		})
	}
}

func TestIncompleteWorkflowResultLoadsItsRowsAndMemo(t *testing.T) {
	st, result := newLazyReportState(t)
	stale := &desktop.SalesAnalysisReportMemo{}
	st.update(func() {
		// State left behind by a previous, expired report.
		st.analysisExpired = true
		st.analysisMemo = stale
		st.analysisPeriodItemsOp = "op-previous"
		st.analysisPeriodItems = map[string][]analysiscore.SalesAnalysisItem{"current": {{ArticleCode: "OLD"}}}
		st.adoptIncompleteWorkflowResult(result)
		if st.analysisMemo == stale {
			t.Error("previous report's memo is still shown")
		}
	})
	waitState(t, st, "rows and memo of the new report", func() bool {
		return !st.analysisItemsLoading && len(st.analysisPeriodItems) == 2 && st.analysisMemo != nil && st.activeViewItemsReady()
	})
}
