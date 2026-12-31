package reportexport

import (
	"fmt"
	"time"

	"github.com/Miku0139oao/rta-sales-client-go/internal/analysiscore"
)

// BuildMonthComparisonPeriods builds the standard 5-period comparison for a
// YYYY-MM month: current, previous, two periods ago, same month last year, and
// following month last year. If month is still in progress relative to now, the
// first four periods align to now.Day().
func BuildMonthComparisonPeriods(year int, month time.Month, now time.Time) []analysiscore.SalesAnalysisPeriodRequest {
	first := time.Date(year, month, 1, 0, 0, 0, 0, time.Local)
	endOfMonth := func(y int, m time.Month) time.Time {
		return time.Date(y, m+1, 0, 0, 0, 0, 0, time.Local)
	}
	alignedEnd := func(t time.Time, maxDay int) time.Time {
		last := endOfMonth(t.Year(), t.Month())
		if maxDay <= 0 || maxDay >= last.Day() {
			return last
		}
		return time.Date(t.Year(), t.Month(), maxDay, 0, 0, 0, 0, time.Local)
	}
	maxDay := 0
	if now.Year() == year && now.Month() == month {
		if now.Day() < endOfMonth(year, month).Day() {
			maxDay = now.Day()
		}
	}

	prev := first.AddDate(0, -1, 0)
	prev2 := first.AddDate(0, -2, 0)
	lastYear := first.AddDate(-1, 0, 0)
	lastYearNext := first.AddDate(-1, 1, 0)

	makePeriod := func(key, label string, start time.Time, align bool, trend bool) analysiscore.SalesAnalysisPeriodRequest {
		end := endOfMonth(start.Year(), start.Month())
		if align {
			end = alignedEnd(start, maxDay)
		}
		return analysiscore.SalesAnalysisPeriodRequest{
			Key:          key,
			Label:        label,
			From:         start.Format("2006-01-02"),
			To:           end.Format("2006-01-02"),
			IncludeTrend: trend,
		}
	}

	return []analysiscore.SalesAnalysisPeriodRequest{
		makePeriod("current", fmt.Sprintf("%04d-%02d 本期", first.Year(), first.Month()), first, true, true),
		makePeriod("previous", fmt.Sprintf("%04d-%02d 上期", prev.Year(), prev.Month()), prev, true, false),
		makePeriod("previous2", fmt.Sprintf("%04d-%02d 前兩期", prev2.Year(), prev2.Month()), prev2, true, false),
		makePeriod("lastYear", fmt.Sprintf("%04d-%02d 去年同期", lastYear.Year(), lastYear.Month()), lastYear, true, false),
		makePeriod("lastYearNext", fmt.Sprintf("%04d-%02d 去年次月", lastYearNext.Year(), lastYearNext.Month()), lastYearNext, false, false),
	}
}
