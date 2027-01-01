package nativeui

import (
	"context"
	"errors"
	"regexp"
	"strings"
)

var (
	urlRedactRe    = regexp.MustCompile(`https?://[^\s<>"']+`)
	secretRedactRe = regexp.MustCompile(`(?i)(password|cookie|authorization|token|verifyCode|account)(["']?\s*[:=]\s*["']?)[^"'\s&;,}]+`)
)

// redactSensitiveDetails strips URL credentials/queries/fragments and masks
// known authentication field values before showing technical details in UI.
func redactSensitiveDetails(value string) string {
	redacted := urlRedactRe.ReplaceAllStringFunc(value, func(raw string) string {
		// Keep scheme and host only; strip userinfo, query, and fragment.
		if idx := strings.IndexAny(raw, "?#"); idx >= 0 {
			raw = raw[:idx]
		}
		if schemeIdx := strings.Index(raw, "://"); schemeIdx >= 0 {
			rest := raw[schemeIdx+3:]
			if atIdx := strings.Index(rest, "@"); atIdx >= 0 {
				if slashIdx := strings.Index(rest, "/"); slashIdx < 0 || atIdx < slashIdx {
					rest = rest[atIdx+1:]
				}
			}
			return raw[:schemeIdx+3] + rest
		}
		return "[URL]"
	})
	return secretRedactRe.ReplaceAllString(redacted, "${1}${2}[redacted]")
}

// isCancelledError reports whether err represents a user-initiated cancellation.
func isCancelledError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, context.Canceled) {
		return true
	}
	return classifyBackendErrorCode(err.Error()) == "cancelled"
}

// classifyBackendErrorCode maps Go backend error strings to Wails-compatible
// localized error codes.
func classifyBackendErrorCode(message string) string {
	text := strings.ToLower(strings.TrimSpace(message))
	if text == "" {
		return "generic"
	}
	switch {
	case strings.Contains(text, "context canceled") || strings.Contains(text, "context cancelled") ||
		strings.Contains(text, "analysis cancelled") || strings.Contains(text, "analysis canceled") ||
		strings.Contains(text, "operation cancelled") || strings.Contains(text, "operation canceled") ||
		text == "cancelled" || text == "canceled":
		return "cancelled"
	case strings.Contains(text, "authentication failed") || strings.Contains(text, "invalid credentials"):
		return "rta_auth"
	case strings.Contains(text, "http 429") || strings.Contains(text, "too many requests"):
		return "rta_rate_limit"
	case strings.Contains(text, "already running") || strings.Contains(text, "operation is running") ||
		strings.Contains(text, "cannot be changed while an account or workbook operation is running"):
		return "operation_busy"
	case strings.Contains(text, "rta returned http") || strings.Contains(text, "rta request failed") ||
		strings.Contains(text, "invalid rta response"):
		return "rta_upstream"
	case strings.Contains(text, "outputpath must differ") || strings.Contains(text, "in-place overwrite is disabled"):
		return "output_same_as_input"
	case strings.Contains(text, "must be an .xlsx") || strings.Contains(text, "must use the .xlsx"):
		return "xlsx_only"
	case strings.Contains(text, "inspect input workbook") || strings.Contains(text, "resolve input workbook") ||
		strings.Contains(text, "regular file") || strings.Contains(text, "inputpath is required") ||
		strings.Contains(text, "invalid workbook"):
		return "invalid_workbook"
	case strings.Contains(text, "profile does not exist") || strings.Contains(text, "invalid profile identifier"):
		return "profile_not_found"
	case strings.Contains(text, "credentials are required") || strings.Contains(text, "account and password are required"):
		return "credentials_required"
	case strings.Contains(text, "displayname is required"):
		return "display_name_invalid"
	case strings.Contains(text, "profileids"):
		return "reorder_invalid"
	case strings.Contains(text, "at least one enabled profile is required"):
		return "no_enabled_profile"
	case strings.Contains(text, "plan is incomplete"):
		return "plan_incomplete"
	case strings.Contains(text, "aggregate problems"):
		return "aggregate_problems"
	case strings.Contains(text, "unresolved problems"):
		return "unresolved_problems"
	case strings.Contains(text, "no failed work to retry"):
		return "no_retryable"
	case strings.Contains(text, "operation was already applied"):
		return "already_applied"
	case strings.Contains(text, "from must use yyyy-mm-dd") || strings.Contains(text, "to must use yyyy-mm-dd") ||
		strings.Contains(text, "to must not precede from") || strings.Contains(text, "from is required"):
		return "date_range_invalid"
	case strings.Contains(text, "mappingpath must be"):
		return "mapping_invalid"
	case strings.Contains(text, "operation does not exist") || strings.Contains(text, "operation is not running"):
		return "operation_missing"
	case strings.Contains(text, "open saved workbook") || strings.Contains(text, "reveal saved workbook") ||
		strings.Contains(text, "open saved folder"):
		return "open_failed"
	case strings.Contains(text, "local data is being cleared") || strings.Contains(text, "local_data_clearing"):
		return "local_data_clearing"
	case strings.Contains(text, "update is in progress") || strings.Contains(text, "update reserved") ||
		strings.Contains(text, "update/shutdown is reserved"):
		return "update_reserved"
	case strings.Contains(text, "analysis is required") || strings.Contains(text, "analysis_required") ||
		strings.Contains(text, "complete an analysis first") || strings.Contains(text, "no analysis result"):
		return "analysis_required"
	case strings.Contains(text, "sales analysis result is no longer available"):
		return "analysis_expired"
	case strings.Contains(text, "pdf_font") || strings.Contains(text, "load pdf font") || strings.Contains(text, "embedded font"):
		return "pdf_font"
	case strings.Contains(text, "pdf_write") || strings.Contains(text, "write pdf"):
		return "pdf_write"
	case strings.Contains(text, "pdf_no_stores") || strings.Contains(text, "no store is available for pdf") || strings.Contains(text, "no successful stores available to export"):
		return "pdf_no_stores"
	case strings.Contains(text, "pdf_loading") || strings.Contains(text, "product rows are still loading"):
		return "pdf_loading"
	case strings.Contains(text, "pdf_failed") || strings.Contains(text, "build pdf") || strings.Contains(text, "render pdf"):
		return "pdf_failed"
	case strings.Contains(text, "export_write") || strings.Contains(text, "write report bundle") ||
		strings.Contains(text, "write sales analysis") || strings.Contains(text, "export sales analysis"):
		return "export_write"
	case strings.Contains(text, "group name is required"):
		return "itemcode_name_required"
	case strings.Contains(text, "group name already exists"):
		return "itemcode_name_taken"
	case strings.Contains(text, "mancode group does not exist"):
		return "itemcode_not_found"
	case strings.Contains(text, "unsupported mancode catalog version"):
		return "mancode_catalog_version"
	case strings.Contains(text, "duplicate group name") || strings.Contains(text, "duplicate identifier"):
		return "mancode_catalog_duplicate"
	case strings.Contains(text, "mancode catalog") || strings.Contains(text, "exceeds 1 mib") ||
		strings.Contains(text, "must use the .json extension"):
		return "mancode_catalog_invalid"
	case strings.Contains(text, "portable updates are available only"):
		return "update_unsupported"
	case strings.Contains(text, "update operation already running"):
		return "update_busy"
	case strings.Contains(text, "update candidate is no longer valid"):
		return "update_candidate_invalid"
	case strings.Contains(text, "explicit update confirmation is required"):
		return "update_confirm_required"
	case strings.Contains(text, "shutdown already committed"):
		return "update_committed"
	case strings.Contains(text, "public url"):
		return "mcp_public_url_invalid"
	case strings.Contains(text, "address already in use") || strings.Contains(text, "only one usage of each socket address"):
		return "port_in_use"
	case strings.Contains(text, "table_limit") || strings.Contains(text, "exceeds cell limit"):
		return "table_limit"
	case strings.Contains(text, "permission denied") || strings.Contains(text, "access is denied"):
		return "permission_denied"
	default:
		return "backend_error"
	}
}

func localizedErrorByCode(locale, code string) (string, bool) {
	en := locale == "en"
	pick := func(zh, eng string) string {
		if en {
			return eng
		}
		return zh
	}
	switch code {
	case "cancelled":
		return pick("操作已取消。", "Operation was cancelled."), true
	case "rta_auth":
		return pick("RTA 登入失敗，請檢查帳號與密碼並重新測試登入。", "RTA login failed. Check your credentials and test the account again."), true
	case "rta_rate_limit":
		return pick("RTA 請求過於頻繁，請稍後重試或降低查詢並行數。", "RTA is limiting requests. Retry later or reduce query concurrency."), true
	case "rta_upstream":
		return pick("RTA 服務回應異常，請稍後再試。", "RTA returned an unexpected response. Please retry later."), true
	case "operation_busy":
		return pick("已有工作正在執行，請等待完成或先取消該工作。", "A task is already running. Wait for it to finish or cancel it first."), true
	case "output_same_as_input":
		return pick("輸出檔案不能與來源檔案相同。", "The output file cannot be the source file."), true
	case "xlsx_only":
		return pick("僅支援 .xlsx 活頁簿。", "Only .xlsx workbooks are supported."), true
	case "invalid_workbook":
		return pick("這個活頁簿無法讀取，請確認檔案格式與內容。", "This workbook could not be read. Check its format and contents."), true
	case "profile_not_found":
		return pick("找不到指定的帳號設定檔。", "The requested account profile was not found."), true
	case "credentials_required":
		return pick("請輸入帳號與密碼。", "Enter an account and password."), true
	case "display_name_invalid":
		return pick("顯示名稱為必填，且不可超過 80 個字元。", "Display name is required and must not exceed 80 characters."), true
	case "reorder_invalid":
		return pick("帳號順序更新失敗，請重新整理後再試。", "Could not reorder accounts. Refresh the list and try again."), true
	case "no_enabled_profile":
		return pick("沒有可用帳號。請先新增或啟用帳號設定檔。", "No accounts are available. Add or enable an account profile first."), true
	case "plan_incomplete":
		return pick("分析仍有未完成的工作。請先重試可重試項目，完成後才能另存。", "The analysis still has incomplete work. Retry available items before saving."), true
	case "aggregate_problems":
		return pick("分析回報阻擋問題，必須先處理才能另存。", "The analysis reported blocking problems that must be resolved before saving."), true
	case "unresolved_problems":
		return pick("還有未解決的問題；可略過問題列後繼續，或先重試。", "Unresolved issues remain. Skip issue rows or retry first."), true
	case "no_retryable":
		return pick("目前沒有可重試的失敗項目。", "There are no failed items to retry."), true
	case "already_applied":
		return pick("這份分析結果已經寫入過活頁簿，請重新分析或修改範圍。", "This analysis result was already applied. Reanalyze or edit the range."), true
	case "date_range_invalid":
		return pick("日期格式或範圍不正確（需為 YYYY-MM-DD，且開始日期不能晚於結束日期）。", "Invalid date format or range (use YYYY-MM-DD, start date must not exceed end date)."), true
	case "mapping_invalid":
		return pick("對照檔案必須是 .json 或 .csv。", "The mapping file must be a .json or .csv file."), true
	case "operation_missing":
		return pick("工作已結束或不存在，無法執行此操作。", "The operation is no longer running or does not exist."), true
	case "open_failed":
		return pick("無法開啟檔案或資料夾，請確認檔案仍存在。", "Could not open the file or folder. Verify that it still exists."), true
	case "local_data_clearing":
		return pick("正在清除本機資料，請稍候再試。", "Local data is being cleared. Please wait and try again."), true
	case "update_reserved":
		return pick("正在進行版本更新，請稍後再試。", "An update is in progress. Please try again shortly."), true
	case "analysis_required":
		return pick("請先完成分析。", "Complete an analysis first."), true
	case "analysis_expired":
		return pick("這份報表的線上明細已失效，請重新查詢。", "The online details for this report are no longer available. Please run the query again."), true
	case "pdf_failed":
		return pick("無法產生 PDF 報告，請再試一次。", "The PDF report could not be created. Please try again."), true
	case "pdf_font":
		return pick("無法載入 PDF 字型，請重新啟動應用程式後再試。", "The PDF font could not be loaded. Restart the app and try again."), true
	case "pdf_write":
		return pick("無法儲存 PDF 檔案，請確認資料夾權限後再試。", "The PDF file could not be saved. Check the folder permissions and try again."), true
	case "export_write":
		return pick("無法儲存匯出檔案，請確認資料夾權限後再試。", "The export file could not be saved. Check the folder permissions and try again."), true
	case "pdf_no_stores":
		return pick("沒有可匯出的門店資料。", "No store is available for PDF export."), true
	case "pdf_loading":
		return pick("商品明細還在載入，請稍後再匯出。", "Product rows are still loading. Try exporting again in a moment."), true
	case "itemcode_name_required":
		return pick("此欄位為必填。", "This field is required."), true
	case "itemcode_name_taken":
		return pick("組別名稱已存在。", "A group with this name already exists."), true
	case "itemcode_not_found":
		return pick("找不到指定的商品代碼組別。", "The item code group was not found."), true
	case "mancode_catalog_invalid":
		return pick("商品代碼目錄格式不正確，現有資料未變更。", "This item code catalog is not valid. The current catalog was not changed."), true
	case "mancode_catalog_duplicate":
		return pick("目錄含有重複的組別名稱或識別碼，現有資料未變更。", "The catalog contains a duplicate group name or identifier. The current catalog was not changed."), true
	case "mancode_catalog_version":
		return pick("不支援此商品代碼目錄版本，現有資料未變更。", "This item code catalog version is not supported. The current catalog was not changed."), true
	case "update_unsupported":
		return pick("僅 Windows 原生程式支援自動更新。", "Portable updates are available only in the Windows native app."), true
	case "update_busy":
		return pick("更新作業進行中，請稍候。", "An update operation is already running."), true
	case "update_candidate_invalid":
		return pick("更新候選已失效，請重新檢查更新。", "The update candidate is no longer valid. Check for updates again."), true
	case "update_confirm_required":
		return pick("必須明確確認更新後才能安裝。", "Explicit update confirmation is required."), true
	case "update_committed":
		return pick("已確認關閉並開始更新，無法再取消。", "Shutdown already committed; cancellation is no longer safe."), true
	case "mcp_public_url_invalid":
		return pick("對外 URL 格式不正確，請輸入有效的 http:// 或 https:// 網址。", "Public URL must be a valid http:// or https:// URL."), true
	case "port_in_use":
		return pick("指定的連接埠已被其他程式佔用，請更換連接埠。", "The specified port is already in use. Choose another port."), true
	case "table_limit":
		return pick("資料超過 50 萬個儲存格，請先縮小篩選範圍。", "Table exceeds 500,000 cells. Narrow your filters first."), true
	case "permission_denied":
		return pick("存取被拒，請確認檔案或資料夾權限後再試。", "Permission denied. Check file or folder permissions and try again."), true
	case "backend_error":
		return pick("無法完成操作，請稍後再試。", "Could not complete the action. Please try again."), false
	default:
		return pick("發生未預期的錯誤，請再試一次。", "An unexpected error occurred. Please try again."), false
	}
}

// formatBackendErrorWithDetails returns a localized summary and redacted technical
// details (for expandable ErrorText-style disclosure in UI, never leaking credentials).
func formatBackendErrorWithDetails(locale string, err error) (summary, details string) {
	if err == nil {
		return "", ""
	}
	raw := strings.TrimSpace(err.Error())
	code := classifyBackendErrorCode(raw)
	summary, known := localizedErrorByCode(locale, code)
	safe := strings.TrimSpace(redactSensitiveDetails(raw))
	if safe == "" {
		return summary, ""
	}
	if known && code == "cancelled" {
		return summary, ""
	}
	if !known {
		return summary, safe
	}
	return summary, safe
}

// formatBackendError maps a Go backend error into a localized user-facing string,
// redacting sensitive details. Known errors omit raw English Go messages in zh-TW.
func formatBackendError(locale string, err error) string {
	if err == nil {
		return ""
	}
	raw := strings.TrimSpace(err.Error())
	code := classifyBackendErrorCode(raw)
	summary, known := localizedErrorByCode(locale, code)
	if known {
		return summary
	}
	safe := strings.TrimSpace(redactSensitiveDetails(raw))
	if safe == "" || locale != "en" {
		return summary
	}
	return summary + " (" + safe + ")"
}

// splitErrorDisplay separates an error string into summary and optional details,
// matching Wails ErrorText.svelte (split on first newline).
func splitErrorDisplay(msg string) (summary, details string) {
	msg = strings.TrimSpace(msg)
	if msg == "" {
		return "", ""
	}
	if idx := strings.IndexByte(msg, '\n'); idx >= 0 {
		return strings.TrimSpace(msg[:idx]), strings.TrimSpace(msg[idx+1:])
	}
	return msg, ""
}

// formatBackendErrorMultiline returns summary + "\n" + redacted details when
// unknown or technical context is helpful in expandable UI (ErrorText parity).
func formatBackendErrorMultiline(locale string, err error) string {
	if err == nil {
		return ""
	}
	sum, det := formatBackendErrorWithDetails(locale, err)
	if det == "" || det == sum {
		return sum
	}
	return sum + "\n" + det
}
