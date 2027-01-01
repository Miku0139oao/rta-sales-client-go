package nativeui

import (
	"context"
	"errors"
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

func newTestState(t *testing.T) *State {
	t.Helper()
	app, err := desktop.NewHeadlessApp(desktop.HeadlessOptions{
		Root:         t.TempDir(),
		RuntimeLabel: "test-excel-accounts",
	})
	if err != nil {
		t.Fatalf("NewHeadlessApp: %v", err)
	}
	desktop.Start(app, context.Background())
	t.Cleanup(func() { desktop.Stop(app) })
	return New(app, Options{SystemDarkFn: func() bool { return false }})
}

func TestErrorsI18nAndRedaction(t *testing.T) {
	if !isCancelledError(context.Canceled) {
		t.Fatal("expected context.Canceled to be cancelled")
	}
	if !isCancelledError(errors.New("Analysis cancelled")) {
		t.Fatal("expected Analysis cancelled to be cancelled")
	}
	if isCancelledError(errors.New("authentication failed")) {
		t.Fatal("did not expect auth error to be cancelled")
	}

	raw := `request failed for https://user:pass@rta.example.com/api?token=abc#frag password="secret" account=alice`
	redacted := redactSensitiveDetails(raw)
	if strings.Contains(redacted, "secret") || strings.Contains(redacted, "token=abc") || strings.Contains(redacted, "user:pass") || strings.Contains(redacted, "alice") {
		t.Fatalf("redaction leaked sensitive details: %q", redacted)
	}

	zhAuth := formatBackendError("zh-TW", errors.New("authentication failed"))
	if strings.Contains(strings.ToLower(zhAuth), "authentication failed") || !strings.Contains(zhAuth, "登入失敗") {
		t.Fatalf("expected localized zh-TW auth error without raw English, got %q", zhAuth)
	}
	enSame := formatBackendError("en", errors.New("outputPath must differ from inputPath; in-place overwrite is disabled"))
	if !strings.Contains(strings.ToLower(enSame), "cannot be the source file") {
		t.Fatalf("unexpected en output_same_as_input error: %q", enSame)
	}
}

func TestExcelWorkflowHelpers(t *testing.T) {
	// defaultWorkbookEndDate
	if got := defaultWorkbookEndDate("2026-08-01", "2026-08-31", "2026-08-14"); got != "2026-08-14" {
		t.Fatalf("expected today inside range, got %q", got)
	}
	if got := defaultWorkbookEndDate("2026-08-01", "2026-08-10", "2026-08-14"); got != "2026-08-10" {
		t.Fatalf("expected maximum when today > max, got %q", got)
	}
	if got := defaultWorkbookEndDate("2026-08-20", "2026-08-31", "2026-08-14"); got != "2026-08-31" {
		t.Fatalf("expected maximum when today < min, got %q", got)
	}

	// splitSavedPath
	name, dir := splitSavedPath(`C:\Users\Demo\RTA_filled.xlsx`)
	if name != "RTA_filled.xlsx" || dir != `C:\Users\Demo` {
		t.Fatalf("splitSavedPath windows got name=%q dir=%q", name, dir)
	}
	name, dir = splitSavedPath("/tmp/out/book.xlsx")
	if name != "book.xlsx" || dir != "/tmp/out" {
		t.Fatalf("splitSavedPath posix got name=%q dir=%q", name, dir)
	}
	name, dir = splitSavedPath("book.xlsx")
	if name != "book.xlsx" || dir != "" {
		t.Fatalf("splitSavedPath bare got name=%q dir=%q", name, dir)
	}

	// path & date validation
	if !isXlsxPath("  Report.XLSX ") || isXlsxPath("Report.csv") {
		t.Fatal("unexpected isXlsxPath result")
	}
	if normalizeComparablePath(`C:/Data/Book.XLSX`) != normalizeComparablePath(`c:\data\book.xlsx`) {
		t.Fatal("expected normalized paths to match")
	}
	if !isExcelDateRangeInvalid("2026-08-15", "2026-08-10") || !isExcelDateRangeInvalid("bad-date", "2026-08-10") {
		t.Fatal("expected invalid date ranges to be rejected")
	}
	if isExcelDateRangeInvalid("2026-08-01", "2026-08-10") {
		t.Fatal("expected valid range to pass")
	}
	if !isExcelDateOutOfBounds("2026-07-31", "2026-08-05", "2026-08-01", "2026-08-31") {
		t.Fatal("expected out-of-bounds date to be detected")
	}

	// initialPreviewFilter
	if got := initialPreviewFilter(&desktop.AnalysisResult{IssueCount: 1, ChangeCount: 2}); got != 3 {
		t.Fatalf("expected filter 3 for issues, got %d", got)
	}
	if got := initialPreviewFilter(&desktop.AnalysisResult{FailedCount: 1, ChangeCount: 2}); got != 3 {
		t.Fatalf("expected filter 3 for failed, got %d", got)
	}
	if got := initialPreviewFilter(&desktop.AnalysisResult{ChangeCount: 2}); got != 1 {
		t.Fatalf("expected filter 1 for changes, got %d", got)
	}
	if got := initialPreviewFilter(&desktop.AnalysisResult{UnchangedCount: 3}); got != 0 {
		t.Fatalf("expected filter 0 for unchanged only, got %d", got)
	}

	// excelCanAnalyze
	scan := &desktop.WorkbookScan{SheetName: "Sheet1", DateMin: "2026-08-01", DateMax: "2026-08-10", AvailableProfiles: 1}
	if !excelCanAnalyze(scan, "Sheet1", "2026-08-01", "2026-08-10", false, false) {
		t.Fatal("expected excelCanAnalyze=true")
	}
	if excelCanAnalyze(scan, "Sheet1", "2026-08-10", "2026-08-01", false, false) {
		t.Fatal("expected invalid range to block analyze")
	}
	zeroAccScan := *scan
	zeroAccScan.AvailableProfiles = 0
	if excelCanAnalyze(&zeroAccScan, "Sheet1", "2026-08-01", "2026-08-10", false, false) {
		t.Fatal("expected zero accounts to block analyze")
	}

	// excelSaveGate safety checks
	if ok, blk, _ := excelSaveGate(&desktop.AnalysisResult{Complete: false, ChangedCellCount: 2}, false, false, false); ok || blk != "incompleteBlock" {
		t.Fatalf("expected incompleteBlock, got ok=%v blk=%q", ok, blk)
	}
	if ok, blk, n := excelSaveGate(&desktop.AnalysisResult{Complete: true, ChangedCellCount: 2, AggregateProblemCount: 3}, false, true, true); ok || blk != "aggregateBlock" || n != 3 {
		t.Fatalf("expected aggregateBlock(3), got ok=%v blk=%q n=%d", ok, blk, n)
	}
	if ok, blk, _ := excelSaveGate(&desktop.AnalysisResult{Complete: true, ChangedCellCount: 0}, false, false, false); ok || blk != "noChanges" {
		t.Fatalf("expected noChanges, got ok=%v blk=%q", ok, blk)
	}
	issueRes := &desktop.AnalysisResult{Complete: true, ChangedCellCount: 4, IssueCount: 1, ProblemCount: 1, CanApply: false}
	if ok, blk, n := excelSaveGate(issueRes, false, false, false); ok || blk != "issueBlock" || n != 1 {
		t.Fatalf("expected issueBlock(1), got ok=%v blk=%q n=%d", ok, blk, n)
	}
	if ok, blk, _ := excelSaveGate(issueRes, false, true, false); ok || blk != "issueBlock" {
		t.Fatalf("expected allowPartial without keepIssueOriginal to stay blocked, got ok=%v blk=%q", ok, blk)
	}
	if ok, blk, _ := excelSaveGate(issueRes, false, true, true); !ok || blk != "" {
		t.Fatalf("expected partial+keepIssueOriginal to allow save, got ok=%v blk=%q", ok, blk)
	}

	// status & issue localization
	if got := excelStatusLabel("zh-TW", "issue", "store_not_authorized"); got != "權限問題" {
		t.Fatalf("expected permission label, got %q", got)
	}
	if got := excelStatusLabel("en", "issue", "no_authorized_store_match"); got != "Permission issue" {
		t.Fatalf("expected English permission label, got %q", got)
	}
	if got := excelIssueLabel("zh-TW", "unknown_code_xyz"); !strings.Contains(got, "需要處理") {
		t.Fatalf("expected generic zh-TW issue fallback, got %q", got)
	}
}

func TestExcelDropAndProgressRouting(t *testing.T) {
	st := newTestState(t)

	// Drop ignored when not on Excel page.
	st.activePage = pageAnalysis
	st.HandleDroppedFiles([]string{`C:\Temp\sample.xlsx`})
	if st.excelPath != "" {
		t.Fatalf("expected drop ignored outside Excel page, got %q", st.excelPath)
	}

	// Non-xlsx drop on Excel page shows localized error and does not wipe existing path.
	st.activePage = pageExcel
	st.excelPath = `C:\Temp\keep.xlsx`
	st.HandleDroppedFiles([]string{`C:\Temp\bad.csv`})
	if st.excelPath != `C:\Temp\keep.xlsx` || !strings.Contains(st.excelErr, ".xlsx") {
		t.Fatalf("expected non-xlsx drop error preserving path, got path=%q err=%q", st.excelPath, st.excelErr)
	}

	// Drop ignored while busy.
	st.excelAnalyzing = true
	st.HandleDroppedFiles([]string{`C:\Temp\other.xlsx`})
	if st.excelPath != `C:\Temp\keep.xlsx` {
		t.Fatalf("expected drop ignored while busy, got %q", st.excelPath)
	}
	st.excelAnalyzing = false

	// Event routing separates account test, excel, and analysis by opID.
	st.accountTestingID = "p1"
	st.accountTestOpID = ""
	st.routeProgressEvent(analysiscore.ProgressEvent{OperationID: "op-test-1", Stage: "login", Current: 0, Total: 1})
	if st.accountTestOpID != "op-test-1" {
		t.Fatalf("expected account test opID captured, got %q", st.accountTestOpID)
	}
	st.accountTestingID = ""
	st.accountTestOpID = ""

	st.excelAnalyzing = true
	st.excelOpID = ""
	st.analysisBusy = true
	st.analysisOpID = "op-sales-99"
	st.routeProgressEvent(analysiscore.ProgressEvent{OperationID: "op-sales-99", Stage: "query", Current: 1, Total: 5})
	if st.excelOpID != "" {
		t.Fatalf("excel must not steal sales analysis opID, got %q", st.excelOpID)
	}
	st.routeProgressEvent(analysiscore.ProgressEvent{OperationID: "op-excel-42", Stage: "query", Current: 2, Total: 4, StoreID: "107", Date: "2026-08-01", Profile: "Main", Status: "success"})
	if st.excelOpID != "op-excel-42" || st.excelProgressEv == nil || st.excelProgressEv.StoreID != "107" {
		t.Fatalf("expected excel progress captured, got op=%q ev=%+v", st.excelOpID, st.excelProgressEv)
	}

	// editExcelSelection clears analysis & resets partial options without clearing workbook.
	st.excelAnalyzing = false
	st.excelResult = &desktop.AnalysisResult{OperationID: "op-excel-42"}
	st.excelAllowPartial = true
	st.excelKeepIssueOriginal = true
	st.excelFilter = 3
	st.editExcelSelection()
	if st.excelResult != nil || st.excelAllowPartial || st.excelKeepIssueOriginal || st.excelFilter != 0 || st.excelPath != `C:\Temp\keep.xlsx` {
		t.Fatalf("unexpected state after editExcelSelection")
	}

	// startAnotherExcel resets entire workflow.
	st.startAnotherExcel()
	if st.excelPath != "" || st.excelScan != nil || st.excelOpID != "" {
		t.Fatalf("expected full reset after startAnotherExcel")
	}
}

func TestAccountsValidationAndState(t *testing.T) {
	// New profile requires displayName, account, password.
	errs := validateAccountForm("zh-TW", nil, "  ", "", "")
	if !errs.HasAny() || errs.DisplayName == "" || errs.Account == "" || errs.Password == "" {
		t.Fatalf("expected all fields required for new profile, got %+v", errs)
	}

	// >80 runes display name rejected.
	longName := strings.Repeat("帳", 81)
	if errs := validateAccountForm("en", nil, longName, "u", "p"); errs.DisplayName == "" {
		t.Fatal("expected display name > 80 runes to fail")
	}

	// Editing with stored credentials allows blank account/password.
	withCreds := &desktop.Profile{ID: "p1", DisplayName: "Main", HasCredentials: true, Enabled: true}
	if errs := validateAccountForm("en", withCreds, "Main", "", ""); errs.HasAny() {
		t.Fatalf("expected blank credentials valid when editing profile with stored creds, got %+v", errs)
	}
	if accountActivationLocked(withCreds, "", "") {
		t.Fatal("expected activation unlocked when editing existing creds with no changes")
	}
	if !accountActivationLocked(withCreds, "newuser", "") {
		t.Fatal("expected activation locked when changing account text")
	}
	if !accountActivationLocked(nil, "", "") {
		t.Fatal("expected activation locked for new profile")
	}

	// Editing without stored credentials requires both if either touched.
	noCreds := &desktop.Profile{ID: "p2", DisplayName: "Backup", HasCredentials: false, Enabled: false}
	if errs := validateAccountForm("en", noCreds, "Backup", "user", ""); errs.Password == "" {
		t.Fatal("expected password required when editing no-cred profile with account entered")
	}

	// Sorting and normalization.
	sorted := sortProfilesByPriority([]desktop.Profile{
		{ID: "b", Priority: 5},
		{ID: "a", Priority: 1},
	})
	if sorted[0].ID != "a" || sorted[1].ID != "b" {
		t.Fatalf("unexpected sort order: %+v", sorted)
	}
	norm := normalizeProfilePriorities(sorted)
	if norm[0].Priority != 0 || norm[1].Priority != 1 {
		t.Fatalf("unexpected normalized priorities: %+v", norm)
	}

	// Test button labels & enable toggle guard.
	if got := profileTestButtonLabel("en", desktop.Profile{Enabled: false}, false); got != "Test and enable" {
		t.Fatalf("expected Test and enable, got %q", got)
	}
	if got := profileTestButtonLabel("en", desktop.Profile{Enabled: true}, false); got != "Test" {
		t.Fatalf("expected Test, got %q", got)
	}
	if got := profileTestButtonLabel("zh-TW", desktop.Profile{Enabled: true}, true); got != "測試中…" {
		t.Fatalf("expected Testing label, got %q", got)
	}
	if canToggleProfileEnabled(desktop.Profile{HasCredentials: false, Enabled: false}, false) {
		t.Fatal("expected switch disabled when no credentials and not enabled")
	}
	if !canToggleProfileEnabled(desktop.Profile{HasCredentials: false, Enabled: true}, false) {
		t.Fatal("expected switch allowed to disable even without credentials")
	}

	// Modal defaults & sensitive field clearing.
	st := newTestState(t)
	st.openAccountModal(nil)
	if st.accountEnabled {
		t.Fatal("expected new account modal to default enabled=false")
	}
	st.accountLogin = "secret-user"
	st.accountPassword = "secret-password"
	st.saveAccount()
	if !st.accountModalOpen || !st.accountFormErrs.HasAny() {
		t.Fatal("expected invalid saveAccount to keep modal open with inline errors")
	}
	st.closeAccountModal()
	if st.accountModalOpen || st.accountLogin != "" || st.accountPassword != "" {
		t.Fatal("expected closeAccountModal to clear sensitive fields")
	}

	// Optimistic toggle rolls back when backend fails.
	st.profiles = []desktop.Profile{{ID: "missing-id", DisplayName: "Ghost", Enabled: false, HasCredentials: true}}
	st.setProfileEnabled("missing-id", true)
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		st.headlessMu.Lock()
		pending := st.accountEnablePendingID
		st.headlessMu.Unlock()
		if pending == "" {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	st.headlessMu.Lock()
	enabledAfter := st.profiles[0].Enabled
	errAfter := st.accountsErr
	st.headlessMu.Unlock()
	if enabledAfter {
		t.Fatal("expected optimistic enable to roll back on backend error")
	}
	if errAfter == "" {
		t.Fatal("expected localized error after failed enable")
	}
}

func TestExcelAndAccountsRenderAndSnapshots(t *testing.T) {
	st := newTestState(t)
	snapDir := os.Getenv("RTA_UI_SNAP_DIR")
	saveSnap := func(tt *ui.Tester, name string) {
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

	tt := ui.NewTester(st.View, 1360, 860)

	// Excel Step 1 (with scan summary, zero accounts warning)
	st.activePage = pageExcel
	st.excelPath = `C:\Users\Demo\Documents\RTA-sales-2026-08.xlsx`
	st.excelSheet = "8月銷售"
	st.excelFrom = "2026-08-01"
	st.excelTo = "2026-08-14"
	st.excelRestored = true
	st.excelScan = &desktop.WorkbookScan{
		InputPath: st.excelPath,
		FileName:  "RTA-sales-2026-08.xlsx",
		SheetName: "8月銷售",
		Sheets: []desktop.SheetSummary{
			{Name: "8月銷售", DateMin: "2026-08-01", DateMax: "2026-08-14", Rows: 384},
			{Name: "彙總", Rows: 14},
		},
		DateMin:           "2026-08-01",
		DateMax:           "2026-08-14",
		Dates:             []string{"2026-08-01", "2026-08-02", "2026-08-03", "2026-08-14"},
		RowCount:          384,
		StoreCount:        27,
		JobCount:          108,
		AvailableProfiles: 0,
	}
	tt.Frame()
	tt.Advance(time.Second)
	saveSnap(tt, "excel_step1_zero_accounts")

	// Excel Progress (query stage with latest job card)
	st.excelAnalyzing = true
	st.excelOpID = "op-prog"
	st.excelProgress = 0.62
	st.excelProgressEv = &analysiscore.ProgressEvent{
		OperationID: "op-prog",
		Stage:       "query",
		Current:     67,
		Total:       108,
		StoreID:     "107",
		Date:        "2026-08-12",
		Profile:     "主要帳號",
		Attempt:     2,
		Status:      "success",
	}
	tt.Frame()
	tt.Advance(time.Second)
	saveSnap(tt, "excel_progress_query")

	// Excel Step 2 (preview with overlap, issue/failed/permission rows, locked overwrite)
	st.excelAnalyzing = false
	st.excelOverwrite = true
	st.excelResult = &desktop.AnalysisResult{
		OperationID:      "op-prog",
		Complete:         true,
		ChangedCellCount: 4,
		ProblemCount:     2,
		OverlapCount:     2,
		TotalCount:       4,
		ChangeCount:      1,
		UnchangedCount:   1,
		IssueCount:       1,
		FailedCount:      1,
		RetryableCount:   1,
		CanApply:         false,
		Preview: []desktop.PreviewRow{
			{ID: "1", Date: "2026-08-12", Row: 18, StoreLabel: "北區門市 01", ProfileLabel: "主要帳號", CurrentL: "", ProposedL: "128", CurrentAB: "", ProposedAB: "3,840", Status: "change"},
			{ID: "2", Date: "2026-08-12", Row: 19, StoreLabel: "北區門市 02", ProfileLabel: "主要帳號", CurrentL: "96", ProposedL: "96", CurrentAB: "2,910", ProposedAB: "2,910", Status: "unchanged"},
			{ID: "3", Date: "2026-08-13", Row: 21, StoreLabel: "待確認門市", ProfileLabel: "—", Status: "issue", Message: "store_not_authorized"},
			{ID: "4", Date: "2026-08-14", Row: 22, StoreLabel: "南區門市 01", ProfileLabel: "備援帳號", CurrentL: "110", ProposedL: "—", CurrentAB: "3,300", ProposedAB: "—", Status: "failed", Message: "query_failed"},
		},
	}
	st.excelFilter = initialPreviewFilter(st.excelResult)
	tt.Frame()
	tt.Advance(time.Second)
	saveSnap(tt, "excel_step2_preview")

	// Excel Step 3 (success card)
	st.excelApplyResult = &desktop.ApplyResult{
		OutputPath:   `C:\Users\Demo\Documents\RTA-sales-2026-08-filled.xlsx`,
		ChangedCells: 4,
		SkippedRows:  2,
	}
	tt.Frame()
	tt.Advance(time.Second)
	saveSnap(tt, "excel_step3_success")

	// Accounts page (enabled/success, disabled/missing creds, testing state)
	st.activePage = pageAccounts
	st.profiles = []desktop.Profile{
		{ID: "p1", DisplayName: "主要帳號", Enabled: true, Priority: 0, HasCredentials: true},
		{ID: "p2", DisplayName: "備援帳號", Enabled: false, Priority: 1, HasCredentials: true},
		{ID: "p3", DisplayName: "待設定帳號", Enabled: false, Priority: 2, HasCredentials: false},
	}
	st.accountTestResults["p1"] = profileTestState{Status: "success", StoreCount: 16}
	st.accountTestResults["p2"] = profileTestState{Status: "failed", Message: "RTA 登入失敗，請檢查帳號與密碼並重新測試登入。"}
	tt.Frame()
	tt.Advance(time.Second)
	saveSnap(tt, "accounts_list")

	// Accounts edit modal with inline errors
	st.openAccountModal(nil)
	st.accountFormErrs = validateAccountForm("zh-TW", nil, "", "", "")
	tt.Frame()
	tt.Advance(time.Second)
	saveSnap(tt, "accounts_modal_validation")
}
