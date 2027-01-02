package nativeui

import (
	"archive/zip"
	"bytes"
	"context"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Miku0139oao/rta-sales-client-go/desktop"
	"github.com/Miku0139oao/rta-sales-client-go/internal/analysiscore"
	"github.com/egoist/mygo/ui"
)

func TestPresetWorkflowRecipeAndZIPBundle(t *testing.T) {
	dir := t.TempDir()
	wf := ReportWorkflow{PDF: true, Excel: true, AI: true, PerStore: true}
	list, saved, err := putPreset(nil, AnalysisPreset{
		Name:       "Monthly Pack",
		ProfileID:  "p1",
		PeriodMode: analysisModeMonth,
		MonthMode:  "previous",
		Month:      "2026-08",
		StoreIDs:   []string{"107", "108"},
		Workflow:   &wf,
	})
	if err != nil {
		t.Fatalf("putPreset: %v", err)
	}
	if err := savePresets(dir, list); err != nil {
		t.Fatalf("savePresets: %v", err)
	}
	loaded, err := loadPresets(dir)
	if err != nil || len(loaded) != 1 {
		t.Fatalf("loadPresets: %v (len=%d)", err, len(loaded))
	}
	gotWF := loaded[0].effectiveWorkflow()
	if gotWF != wf {
		t.Fatalf("workflow mismatch: got %+v want %+v", gotWF, wf)
	}
	if !strings.Contains(gotWF.summaryLabel("zh-TW"), "PDF Excel AI") {
		t.Fatalf("unexpected zh summary: %q", gotWF.summaryLabel("zh-TW"))
	}
	if !strings.Contains(gotWF.summaryLabel("en"), "per-store") {
		t.Fatalf("unexpected en summary: %q", gotWF.summaryLabel("en"))
	}
	// Reject empty workflow recipe (no PDF, Excel, or AI selected).
	empty := ReportWorkflow{}
	if _, _, err := putPreset(list, AnalysisPreset{
		Name: "Empty", ProfileID: "p1", Month: "2026-08", StoreIDs: []string{"107"}, Workflow: &empty,
	}); err == nil {
		t.Fatalf("expected error for empty workflow recipe")
	}

	// Build and validate ZIP bundle.
	bundleBytes, err := buildReportBundleZIP([]reportBundleEntry{
		{Name: "RTA-2026-08-01-2026-08-31.xlsx", Data: []byte("xlsx-bytes")},
		{Name: "RTA-Sales-all-20260801-20260831.pdf", Data: []byte("%PDF-1.7\nhello")},
		{Name: "rta-sales-all-stores-2026-08-01-2026-08-31-ai.md", Data: []byte("# briefing")},
	})
	if err != nil {
		t.Fatalf("buildReportBundleZIP: %v", err)
	}
	zr, err := zip.NewReader(bytes.NewReader(bundleBytes), int64(len(bundleBytes)))
	if err != nil || len(zr.File) != 3 {
		t.Fatalf("invalid zip bundle: %v (files=%d)", err, len(zr.File))
	}
	// Reject traversal & duplicate filenames.
	if _, err := buildReportBundleZIP([]reportBundleEntry{{Name: "../evil.pdf", Data: []byte("x")}}); err == nil {
		t.Fatalf("expected error for traversal filename")
	}
	if _, err := buildReportBundleZIP([]reportBundleEntry{{Name: "a.pdf", Data: []byte("x")}, {Name: "a.pdf", Data: []byte("y")}}); err == nil {
		t.Fatalf("expected error for duplicate filename")
	}
	_ = saved
}

func TestStagedPresetAndDirtyQueryRestore(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	app, err := desktop.NewHeadlessApp(desktop.HeadlessOptions{Root: dir, RuntimeLabel: "test-stage"})
	if err != nil {
		t.Fatal(err)
	}
	desktop.Start(app, ctx)
	defer desktop.Stop(app)

	st := New(app, Options{SystemDarkFn: func() bool { return false }})
	st.profiles = []desktop.Profile{{ID: "p1", DisplayName: "Main", Enabled: true, HasCredentials: true}}
	st.analysisProfileID = "p1"
	st.analysisMode = analysisModeMonth
	st.analysisMonth = "2026-08"
	st.analysisSelected = map[string]bool{"107": true}
	st.analysisStores = []desktop.SalesAnalysisStore{
		{BusinessID: "107", Label: "Wan Chai"},
		{BusinessID: "108", Label: "Tsuen Wan"},
	}
	st.analysisResult = &desktop.SalesAnalysisResult{From: "2026-08-01", To: "2026-08-31", Complete: true}
	d := st.captureQueryDraft()
	st.appliedQuery = &d

	if st.isQueryDirty() {
		t.Fatalf("expected clean query initially")
	}
	st.analysisMonth = "2026-07"
	if !st.isQueryDirty() {
		t.Fatalf("expected dirty query after month edit")
	}
	st.restoreQuery()
	if st.analysisMonth != "2026-08" || st.isQueryDirty() {
		t.Fatalf("restoreQuery failed: month=%q dirty=%v", st.analysisMonth, st.isQueryDirty())
	}

	// Stage preset and discard.
	st.stagePreset(AnalysisPreset{
		ID: "pr1", Name: "July Preset", ProfileID: "p1", PeriodMode: analysisModeMonth,
		MonthMode: "fixed", Month: "2026-07", StoreIDs: []string{"108"},
	})
	if st.stagedPreset == nil || !st.isQueryDirty() {
		t.Fatalf("expected staged preset to mark query dirty")
	}
	st.restoreQuery()
	if st.stagedPreset != nil || st.analysisMonth != "2026-08" || !st.analysisSelected["107"] {
		t.Fatalf("restoreQuery did not revert staged preset")
	}
}

func TestColumnVisibilityPersistenceAndTSVExport(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	app, err := desktop.NewHeadlessApp(desktop.HeadlessOptions{Root: dir, RuntimeLabel: "test-cols"})
	if err != nil {
		t.Fatal(err)
	}
	desktop.Start(app, ctx)
	defer desktop.Stop(app)

	st := New(app, Options{SystemDarkFn: func() bool { return false }})
	_, specs := st.tableSpecsForID("stores")
	// Default: all visible.
	vis := st.tableVisibleSet("stores", specs)
	if len(vis) != len(specs) {
		t.Fatalf("expected all %d columns visible, got %d", len(specs), len(vis))
	}
	// Hide "prev" and "yoy".
	st.toggleTableColumn("stores", specs, "prev")
	st.toggleTableColumn("stores", specs, "yoy")
	// Verify persisted to native-ui-settings.json.
	reloaded := loadSettings(dir)
	rVis := resolveVisibleColumnIDs(reloaded.TableColumns, "stores", []string{"id", "name", "cur", "prev", "yoy", "vsPrev", "vsYoY", "tx", "basket"})
	if rVis["prev"] || rVis["yoy"] || !rVis["id"] || !rVis["cur"] {
		t.Fatalf("unexpected persisted column set: %+v", rVis)
	}

	// Verify TSV export respects visible columns.
	tbl := analysisTable{
		ID:   "stores",
		Name: "Stores",
		Columns: []analysisTableCol{
			{ID: "id", Label: "ID", Format: colFmtText},
			{ID: "name", Label: "Name", Format: colFmtText},
			{ID: "cur", Label: "Cur", Format: colFmtMoney},
			{ID: "prev", Label: "Prev", Format: colFmtMoney},
			{ID: "yoy", Label: "YoY", Format: colFmtMoney},
		},
		Rows: []analysisTableRow{{Cells: []any{"107", "Wan Chai", 100.0, 90.0, 80.0}}},
	}
	filtered := filterAnalysisTableVisible(tbl, reloaded.TableColumns)
	tsv := analysisTableTSV(filtered)
	if strings.Contains(tsv, "Prev") || strings.Contains(tsv, "YoY") {
		t.Fatalf("expected hidden columns omitted from TSV, got %q", tsv)
	}
	if !strings.Contains(tsv, "ID\tName\tCur") {
		t.Fatalf("expected visible columns in TSV header, got %q", tsv)
	}

	// Cannot hide the last remaining column.
	for _, sp := range specs {
		if sp.ID != "id" && st.tableVisibleSet("stores", specs)[sp.ID] {
			st.toggleTableColumn("stores", specs, sp.ID)
		}
	}
	st.toggleTableColumn("stores", specs, "id")
	if v := st.tableVisibleSet("stores", specs); len(v) != 1 || !v["id"] {
		t.Fatalf("expected last column 'id' to stay visible, got %+v", v)
	}
}

func TestSnapshotsExportColumnPickerAndPresetWorkflow(t *testing.T) {
	ctx := context.Background()
	app, err := desktop.NewHeadlessApp(desktop.HeadlessOptions{Root: t.TempDir(), RuntimeLabel: "test-snaps"})
	if err != nil {
		t.Fatal(err)
	}
	desktop.Start(app, ctx)
	defer desktop.Stop(app)

	st := New(app, Options{SystemDarkFn: func() bool { return false }})
	tx := 42.0
	st.profiles = []desktop.Profile{{ID: "p1", DisplayName: "北區主帳號", Enabled: true, HasCredentials: true}}
	st.analysisProfileID = "p1"
	st.analysisSelected = map[string]bool{"107": true, "108": true}
	st.analysisStores = []desktop.SalesAnalysisStore{
		{BusinessID: "107", Label: "灣仔店"},
		{BusinessID: "108", Label: "荃灣店"},
	}
	st.manGroups = []desktop.ManCodeGroup{{ID: "g1", Name: "主力商品", Codes: []string{"1000001"}}}
	st.analysisResult = &desktop.SalesAnalysisResult{
		OperationID: "op-1", From: "2026-08-01", To: "2026-08-31", Complete: true, SelectedStores: 2, SuccessfulStores: 2,
		Totals: analysiscore.SalesAnalysisTotals{NetSalesAmount: 1000000, NetQuantity: 8500, TransactionCount: &tx},
		Stores: []analysiscore.SalesAnalysisStoreSummary{
			{BusinessID: "107", Label: "灣仔店", Totals: analysiscore.SalesAnalysisTotals{NetSalesAmount: 600000}},
			{BusinessID: "108", Label: "荃灣店", Totals: analysiscore.SalesAnalysisTotals{NetSalesAmount: 400000}},
		},
		Periods: []analysiscore.SalesAnalysisPeriodResult{
			{Key: "current", Label: "本期", From: "2026-08-01", To: "2026-08-31", Complete: true, Totals: analysiscore.SalesAnalysisTotals{NetSalesAmount: 1000000}},
		},
	}
	d := st.captureQueryDraft()
	st.appliedQuery = &d
	wf := ReportWorkflow{PDF: true, Excel: true, AI: true, PerStore: true}
	st.analysisPresets = []AnalysisPreset{
		{ID: "pr1", Name: "月報全套", Pinned: true, ProfileID: "p1", PeriodMode: analysisModeMonth, MonthMode: "previous", Month: "2026-08", StoreIDs: []string{"107", "108"}, Workflow: &wf},
	}

	tt := ui.NewTester(st.View, 1400, 880)
	snapDir := os.Getenv("RTA_UI_SNAP_DIR")
	saveSnap := func(name string) {
		if snapDir == "" {
			return
		}
		_ = os.MkdirAll(snapDir, 0o755)
		f, err := os.Create(filepath.Join(snapDir, name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, tt.Image()); err != nil {
			t.Fatal(err)
		}
	}

	// 1. Export options modal with PDF enabled.
	st.openExportOptionsDialog()
	if !st.exportPDFEnabled {
		t.Fatalf("expected exportPDFEnabled=true by default")
	}
	tt.Frame()
	tt.Advance(time.Second)
	if _, found := tt.Find("PDF 報表 (.pdf)"); !found {
		t.Fatalf("expected enabled PDF checkbox in export modal")
	}
	if _, oldFound := tt.Find("PDF 報表（純 Go 未支援）"); oldFound {
		t.Fatalf("old disabled PDF checkbox should be removed")
	}
	saveSnap("11_export_modal_pdf")
	st.exportModalOpen = false

	// 2. Column picker modal.
	st.analysisTab = 1 // Stores tab
	st.columnPickerTable = "stores"
	tt.Frame()
	tt.Advance(time.Second)
	saveSnap("12_column_picker")
	st.columnPickerTable = ""

	// 3. Preset editor modal with workflow recipe + Run ZIP button.
	st.presetsModalOpen = true
	tt.Frame()
	tt.Advance(time.Second)
	if _, found := tt.Find("匯出檔案"); !found {
		t.Fatalf("expected Export files button in presets modal")
	}
	saveSnap("13_presets_workflow")
	st.presetsModalOpen = false

	// 4. Staged preset / dirty query banner.
	st.stagePreset(st.analysisPresets[0])
	st.analysisTab = 0
	tt.Frame()
	tt.Advance(time.Second)
	if _, found := tt.Find("還原查詢"); !found {
		t.Fatalf("expected Restore query button in staged preset notice")
	}
	saveSnap("14_staged_preset_notice")
}
