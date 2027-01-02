package nativeui

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Miku0139oao/rta-sales-client-go/desktop"
	"github.com/Miku0139oao/rta-sales-client-go/internal/analysiscore"
	"github.com/egoist/mygo/ui"
)

func TestBuildPeriodRequestsMonthRangeAndWeek(t *testing.T) {
	// 1. Month mode: completed month (no partial cutoff)
	nowAfter := time.Date(2026, 9, 5, 12, 0, 0, 0, time.UTC)
	periods, ok := buildPeriodRequests(analysisModeMonth, "2026-08", "", "", "en", nowAfter)
	if !ok || len(periods) != 5 {
		t.Fatalf("expected 5 month periods, got ok=%v len=%d", ok, len(periods))
	}
	if periods[0].From != "2026-08-01" || periods[0].To != "2026-08-31" || periods[0].Label != "Current" {
		t.Fatalf("unexpected current period: %+v", periods[0])
	}
	if periods[1].From != "2026-07-01" || periods[1].To != "2026-07-31" || periods[1].Label != "Previous" {
		t.Fatalf("unexpected previous period: %+v", periods[1])
	}
	if periods[2].From != "2026-06-01" || periods[2].To != "2026-06-30" {
		t.Fatalf("unexpected previous2 period: %+v", periods[2])
	}
	if periods[3].From != "2025-08-01" || periods[3].To != "2025-08-31" || periods[3].Label != "Year ago" {
		t.Fatalf("unexpected yearAgo period: %+v", periods[3])
	}
	if periods[4].From != "2025-09-01" || periods[4].To != "2025-09-30" || periods[4].IncludeTrend {
		t.Fatalf("unexpected yearAgoNext period: %+v", periods[4])
	}

	// 2. Month mode: current in-progress month aligns previous periods to today cutoff
	nowMid := time.Date(2026, 3, 15, 9, 0, 0, 0, time.UTC)
	curPeriods, ok := buildPeriodRequests(analysisModeMonth, "2026-03", "", "", "zh-TW", nowMid)
	if !ok || len(curPeriods) != 5 {
		t.Fatalf("expected 5 aligned periods, got ok=%v", ok)
	}
	if curPeriods[0].To != "2026-03-15" || curPeriods[0].Label != "本期" {
		t.Fatalf("unexpected aligned current: %+v", curPeriods[0])
	}
	if curPeriods[1].To != "2026-02-15" {
		t.Fatalf("unexpected aligned previous: %+v", curPeriods[1])
	}
	if curPeriods[2].To != "2026-01-15" {
		t.Fatalf("unexpected aligned previous2: %+v", curPeriods[2])
	}

	// 3. Leap year clamping: 2024-02-29 -> 2023-02-28
	if got := shiftYearDate("2024-02-29", -1); got != "2023-02-28" {
		t.Fatalf("shiftYearDate leap clamp = %q, want 2023-02-28", got)
	}

	// 4. Range mode: 5-day span
	rPeriods, ok := buildPeriodRequests(analysisModeRange, "", "2026-08-10", "2026-08-14", "en", nowAfter)
	if !ok || len(rPeriods) != 5 {
		t.Fatalf("expected 5 range periods, got ok=%v", ok)
	}
	if rPeriods[1].From != "2026-08-05" || rPeriods[1].To != "2026-08-09" {
		t.Fatalf("unexpected range previous: %+v", rPeriods[1])
	}
	if rPeriods[2].From != "2026-07-31" || rPeriods[2].To != "2026-08-04" {
		t.Fatalf("unexpected range previous2: %+v", rPeriods[2])
	}

	// 5. Week-aligned compare mode (3-day range => stride 7 days; yearAgo = 364 days earlier)
	wPeriods, ok := buildPeriodRequests(analysisModeWeek, "", "2026-08-10", "2026-08-12", "en", nowAfter)
	if !ok || len(wPeriods) != 5 {
		t.Fatalf("expected 5 week-aligned periods, got ok=%v", ok)
	}
	if wPeriods[1].From != "2026-08-03" || wPeriods[1].To != "2026-08-05" {
		t.Fatalf("unexpected week-aligned previous: %+v", wPeriods[1])
	}
	if wPeriods[2].From != "2026-07-27" || wPeriods[2].To != "2026-07-29" {
		t.Fatalf("unexpected week-aligned previous2: %+v", wPeriods[2])
	}
	if wPeriods[3].From != "2025-08-11" || wPeriods[3].To != "2025-08-13" {
		t.Fatalf("unexpected 52-week yearAgo: %+v", wPeriods[3])
	}

	// Verify hasWeekAlignedComparison detects it
	var pRes []analysiscore.SalesAnalysisPeriodResult
	for _, p := range wPeriods {
		pRes = append(pRes, analysiscore.SalesAnalysisPeriodResult{Key: p.Key, From: p.From, To: p.To})
	}
	if !hasWeekAlignedComparison(pRes) {
		t.Fatalf("expected hasWeekAlignedComparison=true for aligned periods")
	}

	// 6. Inverted range rejected
	if _, ok := buildPeriodRequests(analysisModeRange, "", "2026-08-20", "2026-08-10", "en", nowAfter); ok {
		t.Fatalf("expected inverted range to fail")
	}
	if valid, reason := validateDateRange("2026-08-20", "2026-08-10"); valid || reason != "inverted" {
		t.Fatalf("validateDateRange inverted got valid=%v reason=%q", valid, reason)
	}
	if from, to, ok := deriveRangeFromMonth("2026-03", nowMid); !ok || from != "2026-03-01" || to != "2026-03-15" {
		t.Fatalf("deriveRangeFromMonth current month = %s..%s (%v)", from, to, ok)
	}
}

func TestStoreSegmentationAndWeeklyRows(t *testing.T) {
	stores := []analysiscore.SalesAnalysisWeekStore{
		{BusinessID: "NT", Label: "NT Tourist", SalesTW: 200, SalesLW: 100},
		{BusinessID: "TA", Label: "TA Local", SalesTW: 150, SalesLW: 150},
		{BusinessID: "BB", Label: "BB Tourist", SalesTW: 300, SalesLW: 200},
		{BusinessID: "WC", Label: "WC Local", SalesTW: 100, SalesLW: 80},
	}
	rows := buildWeeklySegmentRows(stores, "Local Sub", "Tourist Sub", "All Total")
	if len(rows) != 7 {
		t.Fatalf("expected 7 rows (2 local + sub + 2 tourist + sub + total), got %d", len(rows))
	}
	wantOrder := []string{"WC", "TA", "Local Sub", "NT", "BB", "Tourist Sub", "All Total"}
	for i, want := range wantOrder {
		if rows[i].Label != want {
			t.Fatalf("row[%d] = %q, want %q", i, rows[i].Label, want)
		}
	}
	if rows[2].Values.SalesTW != 250 || rows[5].Values.SalesTW != 500 || rows[6].Values.SalesTW != 750 {
		t.Fatalf("unexpected subtotals: local=%v tourist=%v all=%v", rows[2].Values.SalesTW, rows[5].Values.SalesTW, rows[6].Values.SalesTW)
	}
}

func TestFiltersAggregatesInsightsAndProductDetails(t *testing.T) {
	cur := []analysiscore.SalesAnalysisItem{
		{StoreID: "S1", StoreLabel: "One", ArticleCode: "A1", ArticleName: "Vitamin C", BrandName: "HealthCo", Category1: "Health", Category1Code: "C1", NetSalesAmount: 300, NetQuantity: 3, SaleAmount: 320, ReturnAmount: 20},
		{StoreID: "S2", StoreLabel: "Two", ArticleCode: "A1", ArticleName: "Vitamin C", BrandName: "HealthCo", Category1: "Health", Category1Code: "C1", NetSalesAmount: 200, NetQuantity: 2, SaleAmount: 200},
		{StoreID: "S1", StoreLabel: "One", ArticleCode: "G0", ArticleName: "Free Gift", Category1: "FREE GIFT", NetSalesAmount: 0, NetQuantity: 5},
		{StoreID: "S1", StoreLabel: "One", ArticleCode: "ST1", ArticleName: "活動印花", Category1: "Other", NetSalesAmount: 10, NetQuantity: 1},
	}
	prev := []analysiscore.SalesAnalysisItem{
		{StoreID: "S1", StoreLabel: "One", ArticleCode: "A1", ArticleName: "Vitamin C", Category1: "Health", NetSalesAmount: 250, NetQuantity: 2},
	}

	f := itemFilterSpec{
		Search:           "vitamin",
		ExcludeZeroGifts: true,
		ExcludeStamps:    true,
		Uncategorized:    "Uncategorized",
	}
	rows := packItems(cur)
	if got := rows.order(f, "", "", ui.SortOrder{}); len(got) != 2 {
		t.Fatalf("expected 2 filtered items, got %d", len(got))
	}
	tot := rows.sums(f).totals()
	if tot.NetSalesAmount != 500 || tot.NetQuantity != 5 || tot.SKUCount != 1 {
		t.Fatalf("unexpected totals: %+v", tot)
	}

	// Zero gift & stamp exclusion without search
	fExcl := itemFilterSpec{ExcludeZeroGifts: true, ExcludeStamps: true}
	if n := len(rows.order(fExcl, "", "", ui.SortOrder{})); n != 2 {
		t.Fatalf("expected excludes to leave 2 items, got %d", n)
	}

	// Product details
	periods := []analysiscore.SalesAnalysisPeriodResult{
		{Key: "current", Label: "Current", From: "2026-08-01", To: "2026-08-31", Complete: true, ItemCount: len(cur), Stores: []analysiscore.SalesAnalysisStoreSummary{{BusinessID: "S1", Label: "One"}, {BusinessID: "S2", Label: "Two"}}},
		{Key: "previous", Label: "Previous", From: "2026-07-01", To: "2026-07-31", Complete: true, ItemCount: len(prev), Stores: []analysiscore.SalesAnalysisStoreSummary{{BusinessID: "S1", Label: "One"}, {BusinessID: "S2", Label: "Two"}}},
	}
	periods[0].SuccessfulStores, periods[1].SuccessfulStores = 2, 2
	ins := buildSalesInsightsReport(&periods[0], &periods[1], rows.sums(fExcl), packItems(prev).sums(fExcl)).Entries
	if len(ins) == 0 || ins[0].Kind != "growth" || ins[0].Code != "A1" {
		t.Fatalf("unexpected insights: %+v", ins)
	}
	pd := buildProductDetailData("A1", "", periods, packPeriods(map[string][]analysiscore.SalesAnalysisItem{"current": cur, "previous": prev}), "current", "en")
	if pd.CurrentAmount == nil || *pd.CurrentAmount != 500 {
		t.Fatalf("expected product detail current amount 500, got %+v", pd.CurrentAmount)
	}
	if pd.VsPrevious == nil || *pd.VsPrevious != 1.0 {
		t.Fatalf("expected +100%% vs previous, got %+v", pd.VsPrevious)
	}
	if pd.StoresWithSales == nil || *pd.StoresWithSales != 2 || pd.StoresTotal != 2 {
		t.Fatalf("expected 2/2 stores with sales, got %v/%d", pd.StoresWithSales, pd.StoresTotal)
	}
}

func TestPresetsCRUDPinAndResolve(t *testing.T) {
	var list []AnalysisPreset
	var err error
	for _, name := range []string{"P1", "P2", "P3", "P4"} {
		list, _, err = putPreset(list, AnalysisPreset{
			Name: name, ProfileID: "prof", PeriodMode: analysisModeMonth, MonthMode: "previous", Month: "2026-01", StoreIDs: []string{"S1"},
		})
		if err != nil {
			t.Fatalf("putPreset %s: %v", name, err)
		}
	}
	if _, _, err := putPreset(list, AnalysisPreset{Name: "p1", ProfileID: "prof", StoreIDs: []string{"S1"}}); err == nil {
		t.Fatalf("expected duplicate name error")
	}
	// Pin up to 3
	for i := range 3 {
		list, err = togglePresetPin(list, list[i].ID)
		if err != nil {
			t.Fatalf("pin %d: %v", i, err)
		}
	}
	if _, err := togglePresetPin(list, list[3].ID); err == nil {
		t.Fatalf("expected pin limit error for 4th pin")
	}
	// Resolve relative month
	jan := time.Date(2026, 1, 10, 0, 0, 0, 0, time.Local)
	if got := resolvePresetMonth(list[0], jan); got != "2025-12" {
		t.Fatalf("resolvePresetMonth previous from Jan 2026 = %q, want 2025-12", got)
	}
	// Delete
	list = deletePresetByID(list, list[0].ID)
	if len(list) != 3 {
		t.Fatalf("expected 3 presets after delete, got %d", len(list))
	}
}

func TestOnBackendEventCapturesOpIDAndHandlesPending(t *testing.T) {
	ctx := context.Background()
	app, err := desktop.NewHeadlessApp(desktop.HeadlessOptions{Root: t.TempDir(), RuntimeLabel: "test-ev"})
	if err != nil {
		t.Fatalf("NewHeadlessApp: %v", err)
	}
	desktop.Start(app, ctx)
	defer desktop.Stop(app)

	st := New(app, Options{SystemDarkFn: func() bool { return false }})
	st.analysisBusy = true
	st.OnBackendEvent("rta:progress", analysiscore.ProgressEvent{
		OperationID: "op-abc",
		Current:     2,
		Total:       4,
		Message:     "Store S01",
	})
	if st.analysisOpID != "op-abc" {
		t.Fatalf("expected opID op-abc captured from rta:progress, got %q", st.analysisOpID)
	}
	if st.analysisProgress != 0.5 {
		t.Fatalf("expected progress 0.5, got %v", st.analysisProgress)
	}

	st.OnBackendEvent("rta:sales-analysis-progress", analysiscore.SalesAnalysisProgress{
		OperationID: "op-abc",
		Current:     3,
		Total:       4,
		PeriodLabel: "Previous",
		StoreLabel:  "Central",
	})
	if st.analysisProgress != 0.75 {
		t.Fatalf("expected progress 0.75, got %v", st.analysisProgress)
	}

	st.analysisResult = &desktop.SalesAnalysisResult{OperationID: "op-abc", Pending: true}
	st.OnBackendEvent("rta:sales-analysis-update", analysiscore.SalesAnalysisResult{
		OperationID: "op-abc",
		Pending:     false,
		Complete:    true,
	})
	if st.analysisBusy || st.analysisResult.Pending {
		t.Fatalf("expected busy=false and pending=false after complete update")
	}

	if !isAnalysisExpiredError(desktop.ErrSalesAnalysisExpired) {
		t.Fatalf("expected ErrSalesAnalysisExpired to be detected")
	}
	if !isAnalysisExpiredError(errors.New("sales analysis result is no longer available")) {
		t.Fatalf("expected expired message to be detected")
	}
	eligible := eligibleAnalysisProfiles([]desktop.Profile{
		{ID: "1", Enabled: true, HasCredentials: true},
		{ID: "2", Enabled: true, HasCredentials: false},
		{ID: "3", Enabled: false, HasCredentials: true},
	})
	if len(eligible) != 1 || eligible[0].ID != "1" {
		t.Fatalf("unexpected eligible profiles: %+v", eligible)
	}
}
