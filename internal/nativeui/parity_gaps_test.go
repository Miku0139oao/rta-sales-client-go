package nativeui

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Miku0139oao/rta-sales-client-go/desktop"
	"github.com/Miku0139oao/rta-sales-client-go/internal/analysiscore"
	"github.com/egoist/mygo/ui"
)

func newParityTestState(t *testing.T) *State {
	t.Helper()
	ctx := context.Background()
	app, err := desktop.NewHeadlessApp(desktop.HeadlessOptions{
		Root:         t.TempDir(),
		RuntimeLabel: "test-parity-gaps",
	})
	if err != nil {
		t.Fatalf("NewHeadlessApp: %v", err)
	}
	desktop.Start(app, ctx)
	t.Cleanup(func() { desktop.Stop(app) })
	st := New(app, Options{SystemDarkFn: func() bool { return false }})
	st.profiles = []desktop.Profile{{ID: "p1", DisplayName: "Main", Enabled: true, HasCredentials: true}}
	st.analysisProfileID = "p1"
	st.analysisSelected = map[string]bool{"107": true}
	st.analysisStores = []desktop.SalesAnalysisStore{{BusinessID: "107", Label: "Wan Chai"}}
	st.analysisResult = &desktop.SalesAnalysisResult{
		OperationID:      "op-test",
		From:             "2026-08-01",
		To:               "2026-08-31",
		Complete:         true,
		SelectedStores:   1,
		SuccessfulStores: 1,
		QueryDurationMS:  2400,
		Stores:           []analysiscore.SalesAnalysisStoreSummary{{BusinessID: "107", Label: "Wan Chai"}},
		Periods: []analysiscore.SalesAnalysisPeriodResult{
			{Key: "current", Label: "Current", From: "2026-08-01", To: "2026-08-31", Complete: true, ItemCount: 1,
				Stores: []analysiscore.SalesAnalysisStoreSummary{{BusinessID: "107", Label: "Wan Chai"}}},
			{Key: "previous", Label: "Previous", From: "2026-07-01", To: "2026-07-31", Complete: true, ItemCount: 1,
				Stores: []analysiscore.SalesAnalysisStoreSummary{{BusinessID: "107", Label: "Wan Chai"}}},
		},
	}
	return st
}

func TestExportLeaseAndGuards(t *testing.T) {
	st := newParityTestState(t)

	var mu sync.Mutex
	var began, ended []string
	var beginErr error
	st.beginLeaseFn = func() (string, error) {
		mu.Lock()
		defer mu.Unlock()
		if beginErr != nil {
			return "", beginErr
		}
		id := fmt.Sprintf("lease-%d", len(began)+1)
		began = append(began, id)
		return id, nil
	}
	st.endLeaseFn = func(id string) error {
		mu.Lock()
		defer mu.Unlock()
		ended = append(ended, id)
		return nil
	}
	st.chooseDirFn = func(string) (string, error) { return "", nil } // cancel folder picker

	// 1. otherPagesBusy includes exportBusy and activeExportLeases.
	if st.otherPagesBusy() {
		t.Fatalf("expected not busy initially")
	}
	lease, err := st.acquireExportLease()
	if err != nil || lease == "" {
		t.Fatalf("acquireExportLease: %v (%q)", err, lease)
	}
	if !st.otherPagesBusy() || !st.exportInProgress() {
		t.Fatalf("expected busy while export lease is held")
	}
	// Clear data guard rejects when export lease is held.
	st.clearAllLocalData()
	if !strings.Contains(st.settingsClearErr, "匯出") {
		t.Fatalf("expected clearAllLocalData guard error, got %q", st.settingsClearErr)
	}
	st.releaseExportLease(lease)
	if st.otherPagesBusy() {
		t.Fatalf("expected not busy after lease release")
	}

	// 2. When update is reserved, export lease fails and blocks export.
	beginErr = errors.New("update/shutdown is reserved")
	st.analysisErr = ""
	st.exportQuickPDF(false, true, true, 24)
	if !strings.Contains(st.analysisErr, "更新") {
		t.Fatalf("expected localized update_reserved error, got %q", st.analysisErr)
	}
	if st.exportBusy {
		t.Fatalf("exportBusy must stay false when lease acquisition fails")
	}

	// 3. When lease succeeds and folder picker is cancelled, lease is released.
	beginErr = nil
	st.analysisErr = ""
	st.exportQuickPDF(false, true, true, 24)
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		mu.Lock()
		done := len(ended) == 2
		mu.Unlock()
		st.headlessMu.Lock()
		busy := st.exportBusy
		st.headlessMu.Unlock()
		if done && !busy {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	mu.Lock()
	if len(began) != 2 || len(ended) != 2 {
		mu.Unlock()
		t.Fatalf("expected 2 began/ended leases, got began=%v ended=%v", began, ended)
	}
	mu.Unlock()
	if st.activeExportLeaseCount() != 0 {
		t.Fatalf("expected 0 active leases, got %d", st.activeExportLeaseCount())
	}

	// 4. update_unsupported error is tolerated as a no-op lease for non-update builds.
	beginErr = errors.New("portable updates are available only in the Windows native app")
	id, err := st.acquireExportLease()
	if err != nil || id != "" {
		t.Fatalf("expected unsupported lease to no-op, got id=%q err=%v", id, err)
	}
}

func TestHydrationFailureBlocksExportsAndRetryTargetsFailed(t *testing.T) {
	st := newParityTestState(t)
	st.analysisHydrationFailures["previous"] = "timeout"
	st.syncHydrationErrSummary()

	if !st.hasHydrationFailures() {
		t.Fatalf("expected hydration failures")
	}
	if !strings.Contains(st.analysisItemsErr, "1") {
		t.Fatalf("expected summary count 1, got %q", st.analysisItemsErr)
	}

	// Quick exports must block instead of silently using stale/partial memo data.
	st.analysisErr = ""
	st.exportQuickPDF(false, true, true, 24)
	if !strings.Contains(st.analysisErr, "重試") {
		t.Fatalf("expected hydration failure block on exportQuickPDF, got %q", st.analysisErr)
	}
	st.analysisErr = ""
	st.exportSalesText("md", false, true, true, 24)
	if !strings.Contains(st.analysisErr, "重試") {
		t.Fatalf("expected hydration failure block on exportSalesText, got %q", st.analysisErr)
	}
	st.analysisErr = ""
	st.exportSalesExcel(false, true, true, 24)
	if !strings.Contains(st.analysisErr, "重試") {
		t.Fatalf("expected hydration failure block on exportSalesExcel, got %q", st.analysisErr)
	}

	// Verify ProductDetailsDialog renders failure banner and retry button.
	st.productDetailCode = "SKU1"
	st.productDetailName = "Item 1"
	st.productDetailPeriod = "current"
	st.productDetailOpen = true
	tt := ui.NewTester(st.View, 1400, 880)
	tt.Frame()
	if _, ok := tt.Find("重試失敗明細"); !ok {
		t.Fatalf("expected retry failed details button in ProductDetailsDialog")
	}
	if _, ok := tt.Find("• 上期 · timeout"); !ok {
		t.Fatalf("expected failure detail message in ProductDetailsDialog")
	}

	// Export loading also blocks exports.
	st.analysisHydrationFailures = make(map[string]string)
	st.analysisItemsLoading = true
	st.analysisErr = ""
	st.exportQuickPDF(false, true, true, 24)
	if !strings.Contains(st.analysisErr, "載入") {
		t.Fatalf("expected pdf_loading block, got %q", st.analysisErr)
	}
}

func TestPresetNormalizationValidationAndStaging(t *testing.T) {
	dir := t.TempDir()
	// Malformed JSON returns errPresetInvalid.
	if err := os.WriteFile(filepath.Join(dir, presetsFileName), []byte("{bad json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := loadPresets(dir); !errors.Is(err, errPresetInvalid) {
		t.Fatalf("expected errPresetInvalid for malformed JSON, got %v", err)
	}

	base := AnalysisPreset{
		ID: "p-1", Name: "ＡＢＣ", ProfileID: "prof-1", PeriodMode: analysisModeMonth,
		MonthMode: "fixed", Month: "2026-08", From: "2026-08-01", To: "2026-08-31",
		StoreIDs: []string{"107", " 107 ", "108"},
	}
	norm, err := normalizePresetDraft(base)
	if err != nil {
		t.Fatalf("normalizePresetDraft: %v", err)
	}
	if len(norm.StoreIDs) != 2 {
		t.Fatalf("expected deduplicated storeIDs, got %v", norm.StoreIDs)
	}
	// NFKC duplicate detection.
	list := []AnalysisPreset{norm}
	if _, _, err := putPreset(list, AnalysisPreset{
		Name: "abc", ProfileID: "prof-1", PeriodMode: analysisModeMonth,
		MonthMode: "fixed", Month: "2026-08", StoreIDs: []string{"107"},
	}); !errors.Is(err, errPresetDuplicate) {
		t.Fatalf("expected NFKC duplicate error, got %v", err)
	}
	// Invalid date / inverted range / relative monthMode on range.
	badRange := base
	badRange.PeriodMode = analysisModeRange
	badRange.From = "2026-08-31"
	badRange.To = "2026-08-01"
	if _, err := normalizePresetDraft(badRange); !errors.Is(err, errPresetInvalid) {
		t.Fatalf("expected error for inverted range, got %v", err)
	}
	badRange.From = "2026-08-01"
	badRange.To = "2026-08-31"
	badRange.MonthMode = "previous"
	if _, err := normalizePresetDraft(badRange); !errors.Is(err, errPresetInvalid) {
		t.Fatalf("expected error for relative monthMode on range, got %v", err)
	}
	// 20-preset limit & 3-pin limit.
	many := make([]AnalysisPreset, 0, 20)
	for i := range 20 {
		many = append(many, AnalysisPreset{
			ID: fmt.Sprintf("id-%d", i), Name: fmt.Sprintf("P%d", i),
			ProfileID: "prof-1", PeriodMode: analysisModeMonth, MonthMode: "fixed",
			Month: "2026-08", From: "2026-08-01", To: "2026-08-31",
			StoreIDs: []string{"107"}, Pinned: i < 3,
		})
	}
	if _, _, err := putPreset(many, AnalysisPreset{
		Name: "Extra", ProfileID: "prof-1", PeriodMode: analysisModeMonth,
		MonthMode: "fixed", Month: "2026-08", StoreIDs: []string{"107"},
	}); !errors.Is(err, errPresetLimit) {
		t.Fatalf("expected errPresetLimit, got %v", err)
	}
	if _, err := togglePresetPin(many, "id-3"); !errors.Is(err, errPresetPinLimit) {
		t.Fatalf("expected errPresetPinLimit, got %v", err)
	}
	// Localized preset errors.
	if !strings.Contains(formatPresetError("zh-TW", errPresetLimit), "20 組") {
		t.Fatalf("unexpected zh limit error: %q", formatPresetError("zh-TW", errPresetLimit))
	}
	if !strings.Contains(formatPresetError("en", errPresetPinLimit), "up to 3") {
		t.Fatalf("unexpected en pin error: %q", formatPresetError("en", errPresetPinLimit))
	}

	// Staging validation & skipped stores warning.
	st := newParityTestState(t)
	st.manGroups = []desktop.ManCodeGroup{{ID: "g1", Name: "Core", Codes: []string{"A1"}}}
	if msg := st.validatePresetStage(AnalysisPreset{ProfileID: "missing"}); !strings.Contains(msg, "帳號") {
		t.Fatalf("expected missing account error, got %q", msg)
	}
	if msg := st.validatePresetStage(AnalysisPreset{ProfileID: "p1", GroupID: "missing"}); !strings.Contains(msg, "群組") {
		t.Fatalf("expected missing group error, got %q", msg)
	}
	errMsg := st.applyStagedPresetWithStores(AnalysisPreset{
		ID: "pr1", Name: "Mixed", ProfileID: "p1", PeriodMode: analysisModeMonth,
		MonthMode: "fixed", Month: "2026-07", StoreIDs: []string{"107", "999"},
		Search: "vitamin",
	}, []desktop.SalesAnalysisStore{{BusinessID: "107", Label: "Wan Chai"}})
	if errMsg != "" {
		t.Fatalf("unexpected staging error: %q", errMsg)
	}
	if !strings.Contains(st.presetWarning, "999") {
		t.Fatalf("expected skipped store warning for 999, got %q", st.presetWarning)
	}
	if st.analysisGlobalSearchApplied != "" {
		t.Fatalf("expected filters deferred until run, got %q", st.analysisGlobalSearchApplied)
	}
}

func TestPerTableSearchContextSummaryAndErrorDetails(t *testing.T) {
	st := newParityTestState(t)
	st.settings.Locale = "en"
	st.analysisCatSalesPeriod = "yearAgo"
	st.analysisCatQtyPeriod = "previous"
	st.analysisResult.Complete = false

	// 1. filterAnalysisTableRows folds NFKC & excludes fixed rows.
	tbl := analysisTable{
		ID: "categories",
		Rows: []analysisTableRow{
			{Cells: []any{"Skincare", 100.0}},
			{Cells: []any{"Total", 100.0}, Fixed: true},
		},
	}
	filtered := filterAnalysisTableRows(tbl, "ｓｋｉｎ")
	if len(filtered.Rows) != 1 || filtered.Rows[0].Cells[0] != "Skincare" {
		t.Fatalf("expected only Skincare row after NFKC search, got %+v", filtered.Rows)
	}

	// 2. clearAllTableSearches clears all per-table queries.
	st.analysisItemSearch = "a"
	st.analysisWeekSearch = "b"
	st.analysisStoreSearchTab = "c"
	st.setTableSearchQuery("categories", "d")
	st.clearAllTableSearches()
	if st.analysisItemSearch != "" || st.analysisWeekSearch != "" || st.analysisStoreSearchTab != "" || st.tableSearchQuery("categories") != "" {
		t.Fatalf("clearAllTableSearches did not clear all search fields")
	}

	// 3. currentDataContext includes partial marker, insights method, and category ranking period labels.
	ovCtx := strings.Join(st.currentDataContext(tabOverview), "\n")
	if !strings.Contains(ovCtx, "Partial data") || !strings.Contains(ovCtx, "day-count adjustment") {
		t.Fatalf("unexpected overview data context: %q", ovCtx)
	}
	catCtx := strings.Join(st.currentDataContext(tabCategories), "\n")
	if !strings.Contains(catCtx, "Category sales ranking") || !strings.Contains(catCtx, "Category quantity ranking") {
		t.Fatalf("unexpected categories data context: %q", catCtx)
	}

	// 4. Error codes and credential redaction for ErrorText details.
	cases := map[string]string{
		"analysis_required":   "Complete an analysis first.",
		"export_write":        "export file could not be saved",
		"pdf_font":            "PDF font",
		"pdf_write":           "PDF file could not be saved",
		"pdf_no_stores":       "No store is available for PDF",
		"pdf_loading":         "still loading",
		"local_data_clearing": "being cleared",
	}
	for code, want := range cases {
		got := formatBackendError("en", errors.New(code))
		if !strings.Contains(got, want) {
			t.Fatalf("error code %q: got %q, want substring %q", code, got, want)
		}
	}
	sum, det := splitErrorDisplay(formatBackendErrorMultiline("zh-TW", errors.New("pdf_failed password=secret")))
	if sum == "" || !strings.Contains(det, "[redacted]") || strings.Contains(det, "secret") {
		t.Fatalf("unexpected multiline error split/redact: sum=%q det=%q", sum, det)
	}

	// 5. Report summary bar & restored notice render and dismiss cleanly.
	restoredAt := time.Now().Format(time.RFC3339)
	st.analysisRestoredAt = restoredAt
	st.analysisSummaryOpen = true
	tt := ui.NewTester(st.View, 1400, 880)
	tt.Frame()
	if _, ok := tt.Find("Query time: 2.4s"); !ok {
		t.Fatalf("expected query duration 'Query time: 2.4s' in summary details")
	}
	wantRestored := fmt.Sprintf("Restored saved report from %s.", formatSavedTime(restoredAt, "en"))
	if _, ok := tt.Find(wantRestored); !ok {
		t.Fatalf("expected restored notice banner %q", wantRestored)
	}

	// 6. Export modal stays open when Escape/dismissed while exportBusy is true.
	st.exportModalOpen = true
	st.exportBusy = true
	tt.Frame()
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if !st.exportModalOpen {
		t.Fatalf("expected export modal to stay open while exportBusy")
	}
}
