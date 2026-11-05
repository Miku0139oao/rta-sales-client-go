package analysiscore

import (
	"fmt"
	"github.com/Miku0139oao/rta-sales-client-go/xlsxfill"
	"strconv"
	"strings"
	"time"
)

func WorkbookPreview(plan xlsxfill.Plan, planID string) AnalysisResult {
	result := AnalysisResult{
		OperationID: planID, PlanID: planID, Complete: plan.Complete,
		ProblemCount: ProblemCount(plan.Report), ChangedCellCount: plan.Report.StagedCells,
	}
	pending := plan.Report.UniqueQueries - plan.Report.CompletedJobs
	if pending < 0 {
		pending = 0
	}
	result.RetryableCount = plan.Report.FailedJobs + pending
	result.Preview = make([]PreviewRow, 0, len(plan.Rows))
	for _, row := range plan.Rows {
		// Ordinary unauthorized/skipped rows are informational in the core
		// report, not problems, so they must not appear as blocking UI issues.
		if row.Status == xlsxfill.RowStatusSkipped {
			continue
		}
		status := desktopRowStatus(row)
		currentL := formatCellNumber(row.Current.DailySales)
		if currentL == "" && row.Current.DailySalesFormula != "" {
			currentL = displayFormula(row.Current.DailySalesFormula)
		}
		currentAB := formatCellNumber(row.Current.TransactionCount)
		if currentAB == "" && row.Current.TransactionCountFormula != "" {
			currentAB = displayFormula(row.Current.TransactionCountFormula)
		}
		preview := PreviewRow{
			ID: fmt.Sprintf("%s:%d", row.Date, row.Row), Date: row.Date, Row: row.Row,
			WorkbookStoreID: row.WorkbookStoreID, StoreLabel: row.WorkbookStoreID,
			ProfileDisplayName: row.Profile, ProfileLabel: row.Profile,
			CurrentL: currentL, CurrentAB: currentAB,
			ProposedL: formatNumber(row.Proposed.DailySales), ProposedAB: formatNumber(row.Proposed.TransactionCount),
			Status: status, IssueCodes: append([]string(nil), row.Issues...),
		}
		if len(preview.IssueCodes) > 0 {
			preview.Message = preview.IssueCodes[0]
		}
		result.Preview = append(result.Preview, preview)
	}
	representedProblems := 0
	for _, row := range result.Preview {
		if row.Status == "issue" || row.Status == "failed" {
			representedProblems++
		}
	}
	result.AggregateProblemCount = result.ProblemCount - representedProblems
	if result.AggregateProblemCount < 0 {
		result.AggregateProblemCount = 0
	}
	result.Rows = result.Preview
	result.TotalCount = len(result.Preview)
	for _, row := range result.Preview {
		switch row.Status {
		case "change":
			result.ChangeCount++
		case "unchanged":
			result.UnchangedCount++
		case "issue":
			result.IssueCount++
		case "failed":
			result.FailedCount++
		}
		for _, code := range row.IssueCodes {
			result.Issues = append(result.Issues, AnalysisIssue{Row: row.Row, Message: code, Retryable: row.Status == "failed"})
			if code == "overlap_detected" {
				result.OverlapCount++
			}
		}
	}
	if result.OverlapCount > 0 {
		result.OverlapWarning = "overlap_detected"
	}
	result.CanApply = plan.Complete
	return result
}

func desktopRowStatus(row xlsxfill.RowPlan) string {
	switch row.Status {
	case xlsxfill.RowStatusReady:
		return "change"
	case xlsxfill.RowStatusUnchanged:
		return "unchanged"
	case xlsxfill.RowStatusPending:
		return "failed"
	case xlsxfill.RowStatusIssue:
		for _, issue := range row.Issues {
			if issue == "upstream_error" || issue == "query_failed" {
				return "failed"
			}
		}
		return "issue"
	default:
		return "issue"
	}
}

func formatNumber(value *float64) string {
	if value == nil {
		return ""
	}
	formatted := strconv.FormatFloat(*value, 'f', 2, 64)
	return strings.TrimRight(strings.TrimRight(formatted, "0"), ".")
}

func formatCellNumber(value string) string {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return ""
	}
	number, err := strconv.ParseFloat(trimmed, 64)
	if err != nil {
		return value
	}
	return formatNumber(&number)
}

func displayFormula(formula string) string {
	if strings.HasPrefix(formula, "=") {
		return formula
	}
	return "=" + formula
}

// ProblemCount returns the number of worksheet rows the report could not fill,
// counting issues without row detail once each. Shared by desktop and browser
// so both report the same skipped-row total.
func ProblemCount(report xlsxfill.Report) int {
	rows := make(map[int]struct{})
	withoutRows := 0
	for _, issue := range report.Issues {
		if len(issue.Rows) == 0 {
			withoutRows++
			continue
		}
		for _, row := range issue.Rows {
			rows[row] = struct{}{}
		}
	}
	return len(rows) + withoutRows
}

func inclusiveDateStrings(minimum, maximum string) []string {
	if strings.TrimSpace(minimum) == "" || strings.TrimSpace(maximum) == "" {
		return []string{}
	}
	from, err := time.Parse("2006-01-02", minimum)
	if err != nil {
		return []string{}
	}
	to, err := time.Parse("2006-01-02", maximum)
	if err != nil || to.Before(from) {
		return []string{}
	}
	result := make([]string, 0, int(to.Sub(from)/(24*time.Hour))+1)
	for date := from; !date.After(to); date = date.AddDate(0, 0, 1) {
		result = append(result, date.Format("2006-01-02"))
	}
	return result
}

func InclusiveDates(from, to string) []string { return inclusiveDateStrings(from, to) }
