package nativeui

import (
	"context"
	"errors"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Miku0139oao/rta-sales-client-go/desktop"
	"github.com/Miku0139oao/rta-sales-client-go/internal/analysiscore"
	"github.com/egoist/mygo/ui"
)

func makeCompletePeriod(key, from, to string, storeIDs []string, itemCount int) analysiscore.SalesAnalysisPeriodResult {
	stores := make([]analysiscore.SalesAnalysisStoreSummary, 0, len(storeIDs))
	for _, id := range storeIDs {
		stores = append(stores, analysiscore.SalesAnalysisStoreSummary{BusinessID: id, Label: "Store " + id})
	}
	return analysiscore.SalesAnalysisPeriodResult{
		Key:              key,
		Label:            key,
		From:             from,
		To:               to,
		Complete:         true,
		SuccessfulStores: len(storeIDs),
		Stores:           stores,
		ItemCount:        itemCount,
	}
}

func TestSalesContributionsReconciliationAndRenames(t *testing.T) {
	storeIDs := []string{"S1", "S2", "S3", "S4", "S5", "S6", "S7"}
	curP := makeCompletePeriod("current", "2026-08-01", "2026-08-31", storeIDs, 7)
	prevP := makeCompletePeriod("previous", "2026-07-01", "2026-07-31", storeIDs, 7)

	curItems := []analysiscore.SalesAnalysisItem{
		{StoreID: "S1", StoreLabel: "One", Category1Code: "C1", Category1: "Health Care", ArticleCode: "A1", ArticleName: "P1", NetSalesAmount: 200},
		{StoreID: "S2", StoreLabel: "Two", Category1Code: "C1", Category1: "Health Care", ArticleCode: "A2", ArticleName: "P2", NetSalesAmount: 180},
		{StoreID: "S3", StoreLabel: "Three", Category1Code: "C2", Category1: "Skin", ArticleCode: "A3", ArticleName: "P3", NetSalesAmount: 160},
		{StoreID: "S4", StoreLabel: "Four", Category1Code: "C3", Category1: "Hair", ArticleCode: "A4", ArticleName: "P4", NetSalesAmount: 140},
		{StoreID: "S5", StoreLabel: "Five", Category1Code: "C4", Category1: "Body", ArticleCode: "A5", ArticleName: "P5", NetSalesAmount: 120},
		{StoreID: "S6", StoreLabel: "Six", Category1Code: "C5", Category1: "Oral", ArticleCode: "A6", ArticleName: "P6", NetSalesAmount: 110},
		{StoreID: "S7", StoreLabel: "Seven", Category1Code: "C6", Category1: "Home", ArticleCode: "A7", ArticleName: "P7", NetSalesAmount: 50},
	}
	prevItems := []analysiscore.SalesAnalysisItem{
		{StoreID: "S1", StoreLabel: "One", Category1Code: "C1", Category1: "Health", ArticleCode: "A1", ArticleName: "P1", NetSalesAmount: 100},
		{StoreID: "S2", StoreLabel: "Two", Category1Code: "C1", Category1: "Health", ArticleCode: "A2", ArticleName: "P2", NetSalesAmount: 100},
		{StoreID: "S3", StoreLabel: "Three", Category1Code: "C2", Category1: "Skin", ArticleCode: "A3", ArticleName: "P3", NetSalesAmount: 100},
		{StoreID: "S4", StoreLabel: "Four", Category1Code: "C3", Category1: "Hair", ArticleCode: "A4", ArticleName: "P4", NetSalesAmount: 100},
		{StoreID: "S5", StoreLabel: "Five", Category1Code: "C4", Category1: "Body", ArticleCode: "A5", ArticleName: "P5", NetSalesAmount: 100},
		{StoreID: "S6", StoreLabel: "Six", Category1Code: "C5", Category1: "Oral", ArticleCode: "A6", ArticleName: "P6", NetSalesAmount: 100},
		{StoreID: "S7", StoreLabel: "Seven", Category1Code: "C6", Category1: "Home", ArticleCode: "A7", ArticleName: "P7", NetSalesAmount: 100},
	}

	rep := buildSalesInsightsReport(&curP, &prevP, sumItems(curItems), sumItems(prevItems))
	if rep.Reason != reasonReady || !rep.Contributions.Ready {
		t.Fatalf("expected ready contributions, got reason=%s ready=%v", rep.Reason, rep.Contributions.Ready)
	}
	sc := rep.Contributions.Store
	cc := rep.Contributions.Category
	if sc == nil || cc == nil {
		t.Fatalf("expected both store and category views")
	}
	if !amountsAgree(sc.TotalDelta, 260) || !amountsAgree(cc.TotalDelta, 260) {
		t.Fatalf("expected total delta 260, got store=%v cat=%v", sc.TotalDelta, cc.TotalDelta)
	}
	// 6 gains, 1 loss -> top 5 gains + 1 loss shown, 1 remainder gain
	if len(sc.Gains) != 5 || len(sc.Losses) != 1 || sc.Remainder == nil || sc.Remainder.Count != 1 {
		t.Fatalf("unexpected store preview: gains=%d losses=%d rem=%+v", len(sc.Gains), len(sc.Losses), sc.Remainder)
	}
	// Rename detected for C1: "Health" -> "Health Care"
	if len(cc.Transfers) != 1 || cc.Transfers[0].Code != "C1" || cc.Transfers[0].PreviousName != "Health" || cc.Transfers[0].CurrentName != "Health Care" {
		t.Fatalf("unexpected category transfers: %+v", cc.Transfers)
	}
	tables := salesContributionTables(rep.Contributions, "zh-TW")
	if len(tables) != 2 || len(tables[0].Rows) != 8 {
		t.Fatalf("expected 2 contribution tables with total row, got %d / %d", len(tables), len(tables[0].Rows))
	}
}

func TestSalesContributionsSuppressionReasons(t *testing.T) {
	curP := makeCompletePeriod("current", "2026-08-01", "2026-08-31", []string{"S1"}, 1)
	prevP := makeCompletePeriod("previous", "2026-07-01", "2026-07-31", []string{"S1"}, 1)
	item := []analysiscore.SalesAnalysisItem{{StoreID: "S1", ArticleCode: "A1", NetSalesAmount: 10}}

	// currentMissing
	if r := buildSalesInsightsReport(&curP, &prevP, nil, sumItems(item)); r.Reason != reasonCurrentMissing || r.Contributions.Ready {
		t.Fatalf("expected currentMissing, got %s", r.Reason)
	}
	// currentPartial
	partialCur := curP
	partialCur.Complete = false
	if r := buildSalesInsightsReport(&partialCur, &prevP, sumItems(item), sumItems(item)); r.Reason != reasonCurrentPartial || r.Contributions.Ready {
		t.Fatalf("expected currentPartial, got %s", r.Reason)
	}
	// previousMissing
	if r := buildSalesInsightsReport(&curP, &prevP, sumItems(item), nil); r.Reason != reasonPreviousMissing || r.Contributions.Ready {
		t.Fatalf("expected previousMissing, got %s", r.Reason)
	}
	// previousPartial
	partialPrev := prevP
	partialPrev.Issues = []analysiscore.SalesAnalysisIssue{{StoreID: "S1", Message: "err"}}
	if r := buildSalesInsightsReport(&curP, &partialPrev, sumItems(item), sumItems(item)); r.Reason != reasonPreviousPartial || r.Contributions.Ready {
		t.Fatalf("expected previousPartial, got %s", r.Reason)
	}
	// storesDiffer
	diffPrev := makeCompletePeriod("previous", "2026-07-01", "2026-07-31", []string{"S2"}, 1)
	if r := buildSalesInsightsReport(&curP, &diffPrev, sumItems(item), sumItems([]analysiscore.SalesAnalysisItem{{StoreID: "S2", ArticleCode: "A1", NetSalesAmount: 10}})); r.Reason != reasonStoresDiffer || r.Contributions.Ready {
		t.Fatalf("expected storesDiffer, got %s", r.Reason)
	}
	// invalidData (NaN)
	nanItems := []analysiscore.SalesAnalysisItem{{StoreID: "S1", ArticleCode: "A1", NetSalesAmount: math.NaN()}}
	if r := buildSalesInsightsReport(&curP, &prevP, sumItems(nanItems), sumItems(item)); r.Reason != reasonInvalidData || r.Contributions.Ready {
		t.Fatalf("expected invalidData, got %s", r.Reason)
	}
}

func TestHistoryScopeSignatureAndComparison(t *testing.T) {
	var f1, f2 itemFilterSpec
	f1.Search = "　ＡＢＣ  "
	f1.Facets[0] = map[string]bool{"B": true, "A": true}
	f2.Search = "abc"
	f2.Facets[0] = map[string]bool{"A": true, "B": true}

	s1 := buildHistoryScopeSignature("p1", []string{"S2", "S1"}, f1)
	s2 := buildHistoryScopeSignature("p1", []string{"S1", "S2"}, f2)
	if s1 != s2 {
		t.Fatalf("expected identical canonical scope signatures:\n%s\nvs\n%s", s1, s2)
	}

	a := desktop.HistoryReport{
		Complete: true,
		Scope:    s1,
		Totals:   analysiscore.SalesAnalysisTotals{NetSalesAmount: 1500},
		Stores: []analysiscore.SalesAnalysisStoreSummary{
			{BusinessID: "S1", Label: "Store 1", Totals: analysiscore.SalesAnalysisTotals{NetSalesAmount: 900}},
			{BusinessID: "S2", Label: "Store 2", Totals: analysiscore.SalesAnalysisTotals{NetSalesAmount: 600}},
		},
	}
	b := desktop.HistoryReport{
		Complete: true,
		Scope:    s2,
		Totals:   analysiscore.SalesAnalysisTotals{NetSalesAmount: 1000},
		Stores: []analysiscore.SalesAnalysisStoreSummary{
			{BusinessID: "S1", Label: "Store 1", Totals: analysiscore.SalesAnalysisTotals{NetSalesAmount: 500}},
			{BusinessID: "S2", Label: "Store 2", Totals: analysiscore.SalesAnalysisTotals{NetSalesAmount: 500}},
		},
	}
	cmp := compareHistoryReports(a, b)
	if !cmp.Comparable || !amountsAgree(cmp.Difference, 500) || !cmp.HasPercent || !amountsAgree(cmp.Percent, 0.5) {
		t.Fatalf("unexpected history comparison: %+v", cmp)
	}

	// Zero baseline -> no percent
	bZero := b
	bZero.Totals.NetSalesAmount = 0
	cmpZ := compareHistoryReports(a, bZero)
	if !cmpZ.Comparable || cmpZ.HasPercent {
		t.Fatalf("expected zero baseline comparable without percent: %+v", cmpZ)
	}

	// Different scope -> incomparable
	bDiff := b
	bDiff.Scope = "different"
	if compareHistoryReports(a, bDiff).Comparable {
		t.Fatalf("expected different scopes to be incomparable")
	}

	// Sort per-store diff descending
	rows := buildHistoryStoreCompRows(a, b, ui.SortOrder{Column: "diff", Descending: true})
	if len(rows) != 2 || rows[0].BusinessID != "S1" || !amountsAgree(rows[0].Diff, 400) {
		t.Fatalf("unexpected sorted history store rows: %+v", rows)
	}
}

func TestTableTSVSafetyAndLimits(t *testing.T) {
	tbl := analysisTable{
		ID:   "test",
		Name: "Test",
		Columns: []analysisTableCol{
			{ID: "name", Label: "Name", Format: colFmtText},
			{ID: "code", Label: "Code", Format: colFmtText},
			{ID: "card", Label: "Long", Format: colFmtText},
			{ID: "pct", Label: "Pct", Format: colFmtPercent},
		},
		Rows: []analysisTableRow{
			{Cells: []any{"=SUM(A1:A2)", "00123", "1234567890123456", 0.12345}},
		},
	}
	tsv := analysisTableTSV(tbl)
	wantLine := "'=SUM(A1:A2)\t'00123\t'1234567890123456\t12.345%"
	if !strings.Contains(tsv, wantLine) {
		t.Fatalf("TSV missing expected escaped line:\ngot:\n%s\nwant line:\n%s", tsv, wantLine)
	}

	// Empty table list -> table_limit
	if _, err := buildWorkbookSnapshotFromTables(nil, nil, "x.xlsx"); !errors.Is(err, errTableLimit) {
		t.Fatalf("expected errTableLimit for empty tables, got %v", err)
	}

	// >500,000 cells -> table_limit
	bigRows := make([]analysisTableRow, 125001)
	bigTbl := analysisTable{ID: "big", Name: "Big", Columns: tbl.Columns, Rows: bigRows}
	if _, err := buildWorkbookSnapshotFromTables([]analysisTable{bigTbl}, nil, "big.xlsx"); !errors.Is(err, errTableLimit) {
		t.Fatalf("expected errTableLimit for >500k cells, got %v", err)
	}
	msg := formatBackendError("zh-TW", errTableLimit)
	if !strings.Contains(msg, "50 萬") {
		t.Fatalf("expected localized table_limit message, got %q", msg)
	}
}

func TestWeeklySegmentSortPreservesGroupsAndSubtotals(t *testing.T) {
	stores := []analysiscore.SalesAnalysisWeekStore{
		{BusinessID: "WC", Label: "Wan Chai (WC)", SalesTW: 100, SalesLW: 90},
		{BusinessID: "TA", Label: "Tai Koo (TA)", SalesTW: 300, SalesLW: 200},
		{BusinessID: "NT", Label: "NT Tourist (NT)", SalesTW: 250, SalesLW: 200},
		{BusinessID: "BB", Label: "BB Tourist (BB)", SalesTW: 400, SalesLW: 350},
	}
	rows := buildWeeklySegmentRows(stores, "Local Sub", "Tourist Sub", "All Total")
	sorted := sortWeeklySegmentRows(rows, ui.SortOrder{Column: "tw", Descending: true})
	wantOrder := []string{"TA", "WC", "Local Sub", "BB", "NT", "Tourist Sub", "All Total"}
	if len(sorted) != len(wantOrder) {
		t.Fatalf("expected %d rows, got %d", len(wantOrder), len(sorted))
	}
	for i, want := range wantOrder {
		if sorted[i].Label != want {
			t.Fatalf("row %d: got %q, want %q", i, sorted[i].Label, want)
		}
	}
}

func TestExportTargetAndFileCounts(t *testing.T) {
	// Single store ignores includeCombined
	if got := computeExportTargetCount(1, true, 0); got != 1 {
		t.Fatalf("single store target count = %d, want 1", got)
	}
	// Multi store: combined + 2 selected stores = 3
	if got := computeExportTargetCount(4, true, 2); got != 3 {
		t.Fatalf("multi store target count = %d, want 3", got)
	}
	// 3 targets, 2 groups, AI+JSON enabled, summary only -> 3*2 = 6
	if got := computeExportFileCount(3, 2, true, true, false, false, false); got != 6 {
		t.Fatalf("summary file count = %d, want 6", got)
	}
	// 3 targets, 2 groups, AI+Excel enabled, groupDetail -> (3 + 6) * 2 = 18
	if got := computeExportFileCount(3, 2, true, false, true, false, true); got != 18 {
		t.Fatalf("detail file count = %d, want 18", got)
	}
	// No output formats -> 0
	if got := computeExportFileCount(3, 2, false, false, false, false, true); got != 0 {
		t.Fatalf("no format file count = %d, want 0", got)
	}
}

func TestParityUISnapshots(t *testing.T) {
	ctx := context.Background()
	app, err := desktop.NewHeadlessApp(desktop.HeadlessOptions{
		Root:         t.TempDir(),
		RuntimeLabel: "test-parity-snaps",
	})
	if err != nil {
		t.Fatalf("NewHeadlessApp: %v", err)
	}
	desktop.Start(app, ctx)
	defer desktop.Stop(app)

	st := New(app, Options{SystemDarkFn: func() bool { return false }})
	tx := 20.0
	st.profiles = []desktop.Profile{{ID: "p1", DisplayName: "主力帳號", Enabled: true, HasCredentials: true}}
	st.analysisProfileID = "p1"
	st.manGroups = []desktop.ManCodeGroup{{ID: "g1", Name: "重點推廣", Codes: []string{"A1", "A2"}}}
	st.analysisResult = &desktop.SalesAnalysisResult{
		OperationID:      "op-snap",
		From:             "2026-08-01",
		To:               "2026-08-31",
		Complete:         true,
		SelectedStores:   2,
		SuccessfulStores: 2,
		Totals:           analysiscore.SalesAnalysisTotals{NetSalesAmount: 1500, SaleAmount: 1600, ReturnAmount: 100, NetQuantity: 30, TransactionCount: &tx},
		Stores: []analysiscore.SalesAnalysisStoreSummary{
			{BusinessID: "WC", Label: "Wan Chai (WC)", Totals: analysiscore.SalesAnalysisTotals{NetSalesAmount: 900, TransactionCount: &tx}},
			{BusinessID: "NT", Label: "Tourist (NT)", Totals: analysiscore.SalesAnalysisTotals{NetSalesAmount: 600, TransactionCount: &tx}},
		},
		Periods: []analysiscore.SalesAnalysisPeriodResult{
			{
				Key: "current", Label: "本期", From: "2026-08-01", To: "2026-08-31",
				Complete: true, SuccessfulStores: 2, ItemCount: 2,
				Totals: analysiscore.SalesAnalysisTotals{NetSalesAmount: 1500, SaleAmount: 1600, ReturnAmount: 100, NetQuantity: 30, TransactionCount: &tx},
				Stores: []analysiscore.SalesAnalysisStoreSummary{
					{BusinessID: "WC", Label: "Wan Chai (WC)", Totals: analysiscore.SalesAnalysisTotals{NetSalesAmount: 900}},
					{BusinessID: "NT", Label: "Tourist (NT)", Totals: analysiscore.SalesAnalysisTotals{NetSalesAmount: 600}},
				},
			},
			{
				Key: "previous", Label: "上期", From: "2026-07-01", To: "2026-07-31",
				Complete: true, SuccessfulStores: 2, ItemCount: 2,
				Totals: analysiscore.SalesAnalysisTotals{NetSalesAmount: 1200, SaleAmount: 1250, ReturnAmount: 50, NetQuantity: 25, TransactionCount: &tx},
				Stores: []analysiscore.SalesAnalysisStoreSummary{
					{BusinessID: "WC", Label: "Wan Chai (WC)", Totals: analysiscore.SalesAnalysisTotals{NetSalesAmount: 700}},
					{BusinessID: "NT", Label: "Tourist (NT)", Totals: analysiscore.SalesAnalysisTotals{NetSalesAmount: 500}},
				},
			},
		},
		Weeks: []analysiscore.SalesAnalysisWeek{
			{
				From: "2026-08-24", To: "2026-08-30",
				Totals: analysiscore.SalesAnalysisWeekStore{SalesTW: 500, SalesLW: 420},
				Stores: []analysiscore.SalesAnalysisWeekStore{
					{BusinessID: "WC", Label: "Wan Chai (WC)", SalesTW: 300, SalesLW: 240, WeekdaySalesTW: 180, WeekdaySalesLW: 150, WeekendSalesTW: 120, WeekendSalesLW: 90, CustomersTW: 40, CustomersLW: 35},
					{BusinessID: "NT", Label: "Tourist (NT)", SalesTW: 200, SalesLW: 180, WeekdaySalesTW: 110, WeekdaySalesLW: 100, WeekendSalesTW: 90, WeekendSalesLW: 80, CustomersTW: 30, CustomersLW: 28},
				},
			},
		},
	}
	st.analysisPeriodItems = packPeriods(map[string][]analysiscore.SalesAnalysisItem{
		"current": {
			{StoreID: "WC", StoreLabel: "Wan Chai (WC)", Category1Code: "C1", Category1: "Health Care", ArticleCode: "A1", ArticleName: "Vitamin C", NetSalesAmount: 900, SaleAmount: 950, ReturnAmount: 50, NetQuantity: 18},
			{StoreID: "NT", StoreLabel: "Tourist (NT)", Category1Code: "C2", Category1: "Skincare", ArticleCode: "A2", ArticleName: "Hydra Serum", NetSalesAmount: 600, SaleAmount: 650, ReturnAmount: 50, NetQuantity: 12},
		},
		"previous": {
			{StoreID: "WC", StoreLabel: "Wan Chai (WC)", Category1Code: "C1", Category1: "Health", ArticleCode: "A1", ArticleName: "Vitamin C", NetSalesAmount: 700, SaleAmount: 720, ReturnAmount: 20, NetQuantity: 15},
			{StoreID: "NT", StoreLabel: "Tourist (NT)", Category1Code: "C2", Category1: "Skincare", ArticleCode: "A2", ArticleName: "Hydra Serum", NetSalesAmount: 500, SaleAmount: 530, ReturnAmount: 30, NetQuantity: 10},
		},
	})
	st.analysisInsightsBasis = true
	scope := buildHistoryScopeSignature("p1", []string{"WC", "NT"}, st.currentFilterSpec())
	st.analysisHistory = []desktop.HistoryReport{
		{
			Version: 1, ID: "11111111-1111-4111-8111-111111111111",
			SavedAt: "2026-07-31T18:00:00Z", Name: "主力帳號 2026-07-01 — 2026-07-31",
			From: "2026-07-01", To: "2026-07-31", Scope: scope, ScopeLabel: "主力帳號 · 2 間門店",
			Complete: true,
			Totals:   analysiscore.SalesAnalysisTotals{NetSalesAmount: 1200},
			Stores: []analysiscore.SalesAnalysisStoreSummary{
				{BusinessID: "WC", Label: "Wan Chai (WC)", Totals: analysiscore.SalesAnalysisTotals{NetSalesAmount: 700}},
				{BusinessID: "NT", Label: "Tourist (NT)", Totals: analysiscore.SalesAnalysisTotals{NetSalesAmount: 500}},
			},
		},
	}

	tt := ui.NewTester(st.View, 1400, 900)
	tt.Advance(time.Second)

	snapDir := os.Getenv("RTA_UI_SNAP_DIR")
	saveSnap := func(name string) {
		if snapDir == "" {
			return
		}
		if err := os.MkdirAll(snapDir, 0o755); err != nil {
			t.Fatalf("mkdir snap dir: %v", err)
		}
		f, err := os.Create(filepath.Join(snapDir, name+".png"))
		if err != nil {
			t.Fatalf("create snap: %v", err)
		}
		defer f.Close()
		if err := png.Encode(f, tt.Image()); err != nil {
			t.Fatalf("encode snap: %v", err)
		}
	}

	saveSnap("parity_01_overview_contributions")

	// Open history dialog
	st.openHistoryDialog()
	tt.Frame()
	tt.Advance(time.Second)
	saveSnap("parity_02_history_dialog")
	st.historyModalOpen = false

	// Open export options dialog
	st.openExportOptionsDialog()
	tt.Frame()
	tt.Advance(time.Second)
	saveSnap("parity_03_export_dialog")
	st.exportModalOpen = false

	// Trigger manual copy fallback modal
	st.clipboardWriteFn = func(string) error { return errors.New("blocked") }
	tables := st.buildViewTables(tabStores)
	if len(tables) == 0 {
		t.Fatalf("expected stores table")
	}
	st.copyTableTSV(tables[0])
	if !st.manualCopyOpen || !strings.Contains(st.manualCopyText, "Wan Chai (WC)") {
		t.Fatalf("expected manual copy modal with TSV content")
	}
	tt.Frame()
	tt.Advance(time.Second)
	saveSnap("parity_04_manual_copy_modal")
	st.manualCopyOpen = false

	// Weekly tab with search/sort
	st.analysisTab = 5
	tt.Frame()
	tt.Advance(time.Second)
	saveSnap("parity_05_weekly_sortable")
}
