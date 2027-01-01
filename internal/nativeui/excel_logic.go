package nativeui

import (
	"strings"
	"time"

	"github.com/Miku0139oao/rta-sales-client-go/desktop"
)

var (
	nowLocalTime = time.Now

	excelStages = []string{"scan", "login", "stores", "query", "preview"}

	permissionIssueCodes = map[string]bool{
		"no_authorized_store_match": true,
		"store_not_authorized":      true,
	}
)

// excelPreviewCounts summarizes preview counts matching Wails normalizeAnalysis.
type excelPreviewCounts struct {
	Total             int
	Change            int
	Unchanged         int
	IssueOnly         int
	Failed            int
	IssueTotal        int
	Retryable         int
	AggregateProblems int
	ChangedCells      int
	Complete          bool
	CanApply          bool
}

func localDateKey(now time.Time) string {
	return now.Format("2006-01-02")
}

// defaultWorkbookEndDate matches Wails excelWorkflow.ts:
// if minimum is non-empty and minimum <= today < maximum, default to today; otherwise maximum.
func defaultWorkbookEndDate(minimum, maximum, today string) string {
	minimum = strings.TrimSpace(minimum)
	maximum = strings.TrimSpace(maximum)
	today = strings.TrimSpace(today)
	if minimum != "" && minimum <= today && today < maximum {
		return today
	}
	return maximum
}

// initialPreviewFilter matches Wails excelWorkflow.ts:
// 3 (issues) if issue+failed > 0, else 1 (change) if change > 0, else 0 (all).
func initialPreviewFilter(result *desktop.AnalysisResult) int {
	if result == nil {
		return 0
	}
	c := computeExcelCounts(result)
	if c.IssueTotal > 0 {
		return 3
	}
	if c.Change > 0 {
		return 1
	}
	return 0
}

// splitSavedPath splits a saved workbook path into fileName and folder, matching Wails.
func splitSavedPath(path string) (fileName, folder string) {
	trimmed := strings.TrimSpace(path)
	if trimmed == "" {
		return "", ""
	}
	sep := max(strings.LastIndex(trimmed, "\\"), strings.LastIndex(trimmed, "/"))
	if sep < 0 {
		return trimmed, ""
	}
	fileName = trimmed[sep+1:]
	folder = trimmed[:sep]
	if fileName == "" {
		return trimmed, ""
	}
	return fileName, folder
}

func isXlsxPath(path string) bool {
	return strings.HasSuffix(strings.ToLower(strings.TrimSpace(path)), ".xlsx")
}

func normalizeComparablePath(path string) string {
	return strings.ToLower(strings.ReplaceAll(strings.TrimSpace(path), "/", "\\"))
}

func isValidYYYYMMDD(s string) bool {
	s = strings.TrimSpace(s)
	if len(s) != 10 {
		return false
	}
	_, err := time.Parse("2006-01-02", s)
	return err == nil
}

// isExcelDateRangeInvalid returns true when both dates are present and invalid
// (malformed YYYY-MM-DD or from > to).
func isExcelDateRangeInvalid(from, to string) bool {
	from = strings.TrimSpace(from)
	to = strings.TrimSpace(to)
	if from == "" && to == "" {
		return false
	}
	if from != "" && !isValidYYYYMMDD(from) {
		return true
	}
	if to != "" && !isValidYYYYMMDD(to) {
		return true
	}
	if from != "" && to != "" && from > to {
		return true
	}
	return false
}

// isExcelDateOutOfBounds reports whether either date lies outside [dateMin, dateMax]
// when bounds are non-empty and both values are valid YYYY-MM-DD.
func isExcelDateOutOfBounds(from, to, dateMin, dateMax string) bool {
	from = strings.TrimSpace(from)
	to = strings.TrimSpace(to)
	dateMin = strings.TrimSpace(dateMin)
	dateMax = strings.TrimSpace(dateMax)
	if dateMin == "" || dateMax == "" {
		return false
	}
	if isValidYYYYMMDD(from) && (from < dateMin || from > dateMax) {
		return true
	}
	if isValidYYYYMMDD(to) && (to < dateMin || to > dateMax) {
		return true
	}
	return false
}

func excelPreviewRows(res *desktop.AnalysisResult) []desktop.PreviewRow {
	if res == nil {
		return nil
	}
	if len(res.Preview) > 0 {
		return res.Preview
	}
	return res.Rows
}

func computeExcelCounts(res *desktop.AnalysisResult) excelPreviewCounts {
	if res == nil {
		return excelPreviewCounts{}
	}
	rows := excelPreviewRows(res)
	c := excelPreviewCounts{
		Total:        res.TotalCount,
		Change:       res.ChangeCount,
		Unchanged:    res.UnchangedCount,
		IssueOnly:    res.IssueCount,
		Failed:       res.FailedCount,
		Retryable:    res.RetryableCount,
		ChangedCells: res.ChangedCellCount,
		Complete:     res.Complete,
		CanApply:     res.CanApply,
	}
	// Match Wails fallback when counts are omitted on synthetic results.
	if c.Total == 0 && len(rows) > 0 {
		c.Total = len(rows)
	}
	if c.Change == 0 && c.Unchanged == 0 && c.IssueOnly == 0 && c.Failed == 0 && len(rows) > 0 {
		for _, r := range rows {
			switch strings.ToLower(r.Status) {
			case "change":
				c.Change++
			case "unchanged":
				c.Unchanged++
			case "failed":
				c.Failed++
			default:
				c.IssueOnly++
			}
		}
	}
	c.IssueTotal = c.IssueOnly + c.Failed
	if c.Retryable == 0 && len(res.Issues) > 0 {
		for _, issue := range res.Issues {
			if issue.Retryable {
				c.Retryable++
			}
		}
	}
	if res.AggregateProblemCount > 0 {
		c.AggregateProblems = res.AggregateProblemCount
	} else if res.ProblemCount > c.IssueTotal {
		c.AggregateProblems = res.ProblemCount - c.IssueTotal
	}
	return c
}

func excelCanAnalyze(scan *desktop.WorkbookScan, sheet, from, to string, busy, hasAnalysis bool) bool {
	if scan == nil || busy || hasAnalysis {
		return false
	}
	if strings.TrimSpace(sheet) == "" {
		return false
	}
	from = strings.TrimSpace(from)
	to = strings.TrimSpace(to)
	if from == "" || to == "" || isExcelDateRangeInvalid(from, to) {
		return false
	}
	return scan.AvailableProfiles > 0 || scan.Accounts > 0
}

func excelPartialToggleAllowed(res *desktop.AnalysisResult, busy bool) bool {
	if res == nil || busy {
		return false
	}
	c := computeExcelCounts(res)
	return c.Complete && c.ChangedCells > 0 && c.AggregateProblems == 0
}

// excelSaveGate evaluates Wails canSave safety rules and returns the blocker code if blocked.
func excelSaveGate(res *desktop.AnalysisResult, busy, allowPartial, keepIssueOriginal bool) (canSave bool, blocker string, count int) {
	if res == nil {
		return false, "", 0
	}
	c := computeExcelCounts(res)
	hasWritableChanges := c.ChangedCells > 0
	partialOverrideAllowed := c.Complete && hasWritableChanges && c.AggregateProblems == 0 &&
		c.IssueTotal > 0 && allowPartial && keepIssueOriginal

	if !c.Complete {
		return false, "incompleteBlock", 0
	}
	if c.AggregateProblems > 0 {
		return false, "aggregateBlock", c.AggregateProblems
	}
	if !hasWritableChanges {
		return false, "noChanges", 0
	}
	if c.IssueTotal > 0 && !partialOverrideAllowed {
		return false, "issueBlock", c.IssueTotal
	}
	if busy {
		return false, "", 0
	}
	if !(c.CanApply || partialOverrideAllowed) {
		return false, "issueBlock", c.IssueTotal
	}
	return true, "", 0
}

func excelWorkflowStep(hasAnalysis, hasApplyResult, analyzing, retrying, saving bool) int {
	if hasApplyResult || saving {
		return 3
	}
	if analyzing || retrying || hasAnalysis {
		return 2
	}
	return 1
}

func excelStageIndex(stage string) int {
	stage = strings.ToLower(strings.TrimSpace(stage))
	for i, s := range excelStages {
		if s == stage {
			return i
		}
	}
	return -1
}

func excelStageLabel(locale, stage string) string {
	en := locale == "en"
	pick := func(zh, eng string) string {
		if en {
			return eng
		}
		return zh
	}
	switch strings.ToLower(strings.TrimSpace(stage)) {
	case "scan":
		return pick("掃描活頁簿", "Scan workbook")
	case "login":
		return pick("登入帳號", "Sign in to accounts")
	case "stores":
		return pick("解析門市", "Resolve stores")
	case "query":
		return pick("查詢資料", "Query data")
	case "preview":
		return pick("建立預覽", "Build preview")
	default:
		return stage
	}
}

func excelStatusLabel(locale, status, message string) string {
	en := locale == "en"
	pick := func(zh, eng string) string {
		if en {
			return eng
		}
		return zh
	}
	if message != "" && permissionIssueCodes[strings.TrimSpace(message)] {
		return pick("權限問題", "Permission issue")
	}
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "change":
		return pick("將變更", "Will change")
	case "unchanged":
		return pick("不變", "Unchanged")
	case "failed":
		return pick("查詢失敗（可重試）", "Query failed (retry available)")
	case "issue":
		return pick("問題", "Issue")
	default:
		return pick("問題", "Issue")
	}
}

func excelIssueLabel(locale, message string) string {
	code := strings.TrimSpace(message)
	if code == "" {
		return ""
	}
	en := locale == "en"
	pick := func(zh, eng string) string {
		if en {
			return eng
		}
		return zh
	}
	switch code {
	case "store_not_mapped", "missing_mapping":
		return pick("找不到這列的門市對照。", "No store mapping was found for this row.")
	case "no_authorized_store_match":
		return pick("沒有帳號具備這些門市的權限。", "No account has permission for these stores.")
	case "store_not_authorized":
		return pick("此帳號沒有這間門市的權限。", "This account is not authorized for the store.")
	case "authentication_failed":
		return pick("帳號驗證失敗，請到帳號頁重新測試。", "Authentication failed. Test the account again.")
	case "captcha_failed":
		return pick("驗證碼辨識失敗，請稍後重試。", "Captcha verification failed. Try again later.")
	case "upstream_error":
		return pick("RTA 服務暫時無法回應，請稍後重試。", "RTA is temporarily unavailable. Please try again later.")
	case "query_failed":
		return pick("資料查詢失敗，請稍後重試。", "The data query failed. Please try again later.")
	case "no_data":
		return pick("RTA 在這個日期沒有可用資料。", "RTA has no data for this date.")
	case "invalid_sales_total":
		return pick("RTA 回傳的銷售金額格式不正確。", "RTA returned an invalid sales amount.")
	case "transaction_total_unavailable":
		return pick("RTA 沒有提供交易筆數。", "RTA did not return a transaction count.")
	case "invalid_transaction_total":
		return pick("RTA 回傳的交易筆數格式不正確。", "RTA returned an invalid transaction count.")
	case "invalid_date":
		return pick("這列的日期格式不正確。", "This row has an invalid date.")
	case "target_contains_formula":
		return pick("目標儲存格含公式，為避免覆蓋而略過。", "The target contains a formula and was left unchanged.")
	case "existing_value_differs":
		return pick("現有值與 RTA 不同；如要取代，請重新分析並開啟覆寫。", "The workbook differs from RTA. Reanalyze with overwrite enabled to replace it.")
	case "overlap_detected":
		return pick("日期範圍內有既存資料。", "The date range contains existing data.")
	default:
		return pick("此列需要處理，請檢查來源資料或稍後重試。", "This row needs attention. Check the source data or try again later.")
	}
}
