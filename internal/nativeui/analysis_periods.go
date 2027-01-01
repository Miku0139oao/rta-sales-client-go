package nativeui

import (
	"errors"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/Miku0139oao/rta-sales-client-go/desktop"
	"github.com/Miku0139oao/rta-sales-client-go/internal/analysiscore"
)

const (
	analysisModeMonth = 0
	analysisModeRange = 1
	analysisModeWeek  = 2

	defaultRankingLimit = 24
	minRankingLimit     = 5
	maxRankingLimit     = 100

	retailYearDays = 52 * 7 // 364 days: preserves weekday alignment across leap years
)

var (
	rankingLimitChoices = []int{16, 24, 32}
	isoMonthPattern     = regexp.MustCompile(`^\d{4}-(0[1-9]|1[0-2])$`)
	isoDatePattern      = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
)

func normalizeRankingLimit(limit int) int {
	if limit <= 0 {
		return defaultRankingLimit
	}
	if limit < minRankingLimit {
		return minRankingLimit
	}
	if limit > maxRankingLimit {
		return maxRankingLimit
	}
	return limit
}

func isPresetRankingLimit(limit int) bool {
	for _, choice := range rankingLimitChoices {
		if limit == choice {
			return true
		}
	}
	return false
}

// isAnalysisExpiredError checks whether an error indicates the backend no longer
// holds the sales analysis operation in memory.
func isAnalysisExpiredError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, desktop.ErrSalesAnalysisExpired) {
		return true
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "sales analysis result is no longer available") ||
		strings.Contains(msg, "analysis_expired")
}

func parseISODateUTC(value string) (time.Time, bool) {
	value = strings.TrimSpace(value)
	if !isoDatePattern.MatchString(value) {
		return time.Time{}, false
	}
	t, err := time.Parse("2006-01-02", value)
	if err != nil || t.Format("2006-01-02") != value {
		return time.Time{}, false
	}
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC), true
}

func validateMonth(month string) bool {
	return isoMonthPattern.MatchString(strings.TrimSpace(month))
}

func validateDateRange(from, to string) (valid bool, errKey string) {
	f, okF := parseISODateUTC(from)
	t, okT := parseISODateUTC(to)
	if !okF || !okT {
		return false, "invalid"
	}
	if t.Before(f) {
		return false, "inverted"
	}
	return true, ""
}

func endOfMonthUTC(year int, month time.Month) time.Time {
	return time.Date(year, month+1, 0, 0, 0, 0, 0, time.UTC)
}

func monthToDayEndUTC(year int, month time.Month, cutoffDay int) time.Time {
	last := endOfMonthUTC(year, month)
	if cutoffDay <= 0 || cutoffDay >= last.Day() {
		return last
	}
	return time.Date(year, month, cutoffDay, 0, 0, 0, 0, time.UTC)
}

// shiftYearDate shifts an ISO date by deltaYears with leap-year clamping (e.g. Feb 29 -> Feb 28).
func shiftYearDate(iso string, deltaYears int) string {
	t, ok := parseISODateUTC(iso)
	if !ok {
		return iso
	}
	targetYear := t.Year() + deltaYears
	last := endOfMonthUTC(targetYear, t.Month()).Day()
	day := t.Day()
	if day > last {
		day = last
	}
	return time.Date(targetYear, t.Month(), day, 0, 0, 0, 0, time.UTC).Format("2006-01-02")
}

// deriveRangeFromMonth computes the default from/to range when switching out of month mode.
func deriveRangeFromMonth(month string, now time.Time) (from, to string, ok bool) {
	month = strings.TrimSpace(month)
	if !validateMonth(month) {
		return "", "", false
	}
	parts := strings.Split(month, "-")
	y, _ := strconv.Atoi(parts[0])
	mInt, _ := strconv.Atoi(parts[1])
	m := time.Month(mInt)
	from = fmt.Sprintf("%04d-%02d-01", y, mInt)
	if y == now.Year() && m == now.Month() {
		to = time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC).Format("2006-01-02")
	} else {
		to = endOfMonthUTC(y, m).Format("2006-01-02")
	}
	return from, to, true
}

// AlignedComparisonPeriods matches desktop/frontend/src/lib/periodAlignment.ts.
type AlignedComparisonPeriods struct {
	Current     [2]string
	Previous    [2]string
	Previous2   [2]string
	YearAgo     [2]string
	YearAgoNext [2]string
}

// alignRangeComparisonPeriods builds weekday-aligned whole-week comparison windows
// matching alignRangeComparisonPeriods in periodAlignment.ts.
func alignRangeComparisonPeriods(from, to string) (AlignedComparisonPeriods, bool) {
	f, okF := parseISODateUTC(from)
	t, okT := parseISODateUTC(to)
	if !okF || !okT || t.Before(f) {
		return AlignedComparisonPeriods{}, false
	}
	inclusiveDays := int(t.Sub(f).Hours()/24) + 1
	stride := ((inclusiveDays + 6) / 7) * 7

	prevFrom := f.AddDate(0, 0, -stride).Format("2006-01-02")
	prevTo := t.AddDate(0, 0, -stride).Format("2006-01-02")
	prev2From := f.AddDate(0, 0, -2*stride).Format("2006-01-02")
	prev2To := t.AddDate(0, 0, -2*stride).Format("2006-01-02")
	yearAgoFrom := f.AddDate(0, 0, -retailYearDays).Format("2006-01-02")
	yearAgoTo := t.AddDate(0, 0, -retailYearDays).Format("2006-01-02")

	// yearAgoNext retains the next-month baseline from 11 months before current `from`.
	nextMonthStart := time.Date(f.Year(), f.Month()-11, 1, 0, 0, 0, 0, time.UTC)
	nextMonthEnd := endOfMonthUTC(nextMonthStart.Year(), nextMonthStart.Month())

	return AlignedComparisonPeriods{
		Current:     [2]string{f.Format("2006-01-02"), t.Format("2006-01-02")},
		Previous:    [2]string{prevFrom, prevTo},
		Previous2:   [2]string{prev2From, prev2To},
		YearAgo:     [2]string{yearAgoFrom, yearAgoTo},
		YearAgoNext: [2]string{nextMonthStart.Format("2006-01-02"), nextMonthEnd.Format("2006-01-02")},
	}, true
}

func periodLabel(key, locale string) string {
	en := locale == "en"
	switch key {
	case "current":
		if en {
			return "Current"
		}
		return "本期"
	case "previous":
		if en {
			return "Previous"
		}
		return "上期"
	case "previous2":
		if en {
			return "Two periods ago"
		}
		return "前期"
	case "yearAgo", "lastYear":
		if en {
			return "Year ago"
		}
		return "去年同期"
	case "yearAgoNext", "lastYearNext":
		if en {
			return "Next month last year"
		}
		return "去年下月"
	default:
		return key
	}
}

// buildPeriodRequests reproduces AnalysisPage.svelte buildPeriodRequests() exactly
// for all 3 modes: month (0), range (1), and weekday-aligned week compare (2).
func buildPeriodRequests(mode int, month, from, to, locale string, now time.Time) ([]analysiscore.SalesAnalysisPeriodRequest, bool) {
	makeReq := func(key, pFrom, pTo string, includeTrend bool) analysiscore.SalesAnalysisPeriodRequest {
		return analysiscore.SalesAnalysisPeriodRequest{
			Key:          key,
			Label:        periodLabel(key, locale),
			From:         pFrom,
			To:           pTo,
			IncludeTrend: includeTrend,
		}
	}

	if mode == analysisModeMonth {
		month = strings.TrimSpace(month)
		if !validateMonth(month) {
			return nil, false
		}
		parts := strings.Split(month, "-")
		y, _ := strconv.Atoi(parts[0])
		mInt, _ := strconv.Atoi(parts[1])
		m := time.Month(mInt)
		first := time.Date(y, m, 1, 0, 0, 0, 0, time.UTC)

		currentMonthSelected := (y == now.Year() && m == now.Month())
		var currentTo time.Time
		if currentMonthSelected {
			currentTo = time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
		} else {
			currentTo = endOfMonthUTC(y, m)
		}
		cutoffDay := currentTo.Day()

		prev := first.AddDate(0, -1, 0)
		prev2 := first.AddDate(0, -2, 0)
		yearAgoNext := first.AddDate(0, -11, 0)

		currentFromStr := first.Format("2006-01-02")
		currentToStr := currentTo.Format("2006-01-02")
		prevEnd := endOfMonthUTC(prev.Year(), prev.Month())
		prev2End := endOfMonthUTC(prev2.Year(), prev2.Month())
		if currentMonthSelected {
			prevEnd = monthToDayEndUTC(prev.Year(), prev.Month(), cutoffDay)
			prev2End = monthToDayEndUTC(prev2.Year(), prev2.Month(), cutoffDay)
		}
		return []analysiscore.SalesAnalysisPeriodRequest{
			makeReq("current", currentFromStr, currentToStr, true),
			makeReq("previous", prev.Format("2006-01-02"), prevEnd.Format("2006-01-02"), true),
			makeReq("previous2", prev2.Format("2006-01-02"), prev2End.Format("2006-01-02"), true),
			makeReq("yearAgo", shiftYearDate(currentFromStr, -1), shiftYearDate(currentToStr, -1), true),
			makeReq("yearAgoNext", yearAgoNext.Format("2006-01-02"), endOfMonthUTC(yearAgoNext.Year(), yearAgoNext.Month()).Format("2006-01-02"), false),
		}, true
	}

	// Range and week-compare modes both require valid from <= to.
	f, okF := parseISODateUTC(from)
	t, okT := parseISODateUTC(to)
	if !okF || !okT || t.Before(f) {
		return nil, false
	}

	if mode == analysisModeWeek {
		aligned, ok := alignRangeComparisonPeriods(f.Format("2006-01-02"), t.Format("2006-01-02"))
		if !ok {
			return nil, false
		}
		return []analysiscore.SalesAnalysisPeriodRequest{
			makeReq("current", aligned.Current[0], aligned.Current[1], true),
			makeReq("previous", aligned.Previous[0], aligned.Previous[1], true),
			makeReq("previous2", aligned.Previous2[0], aligned.Previous2[1], true),
			makeReq("yearAgo", aligned.YearAgo[0], aligned.YearAgo[1], true),
			makeReq("yearAgoNext", aligned.YearAgoNext[0], aligned.YearAgoNext[1], false),
		}, true
	}

	// Standard range mode: consecutive equal-span previous/previous2 + calendar shiftYear + yearAgoNext.
	days := int(t.Sub(f).Hours()/24) + 1
	prevTo := f.AddDate(0, 0, -1)
	prevFrom := prevTo.AddDate(0, 0, -(days - 1))
	prev2To := prevFrom.AddDate(0, 0, -1)
	prev2From := prev2To.AddDate(0, 0, -(days - 1))
	yearAgoNext := time.Date(f.Year(), f.Month()-11, 1, 0, 0, 0, 0, time.UTC)

	fromStr := f.Format("2006-01-02")
	toStr := t.Format("2006-01-02")
	return []analysiscore.SalesAnalysisPeriodRequest{
		makeReq("current", fromStr, toStr, true),
		makeReq("previous", prevFrom.Format("2006-01-02"), prevTo.Format("2006-01-02"), true),
		makeReq("previous2", prev2From.Format("2006-01-02"), prev2To.Format("2006-01-02"), true),
		makeReq("yearAgo", shiftYearDate(fromStr, -1), shiftYearDate(toStr, -1), true),
		makeReq("yearAgoNext", yearAgoNext.Format("2006-01-02"), endOfMonthUTC(yearAgoNext.Year(), yearAgoNext.Month()).Format("2006-01-02"), false),
	}, true
}

// hasWeekAlignedComparison detects whether a restored result used weekday-aligned comparison windows.
func hasWeekAlignedComparison(periods []analysiscore.SalesAnalysisPeriodResult) bool {
	var cur, prev, prev2, yoy *analysiscore.SalesAnalysisPeriodResult
	for i := range periods {
		switch periods[i].Key {
		case "current":
			cur = &periods[i]
		case "previous":
			prev = &periods[i]
		case "previous2":
			prev2 = &periods[i]
		case "yearAgo", "lastYear":
			yoy = &periods[i]
		}
	}
	if cur == nil || prev == nil || prev2 == nil || yoy == nil {
		return false
	}
	aligned, ok := alignRangeComparisonPeriods(cur.From, cur.To)
	if !ok {
		return false
	}
	return prev.From == aligned.Previous[0] && prev.To == aligned.Previous[1] &&
		prev2.From == aligned.Previous2[0] && prev2.To == aligned.Previous2[1] &&
		yoy.From == aligned.YearAgo[0] && yoy.To == aligned.YearAgo[1]
}

// periodDisplayLabel returns a localized label for a period result when possible.
func periodDisplayLabel(p analysiscore.SalesAnalysisPeriodResult, locale string) string {
	switch p.Key {
	case "current", "previous", "previous2", "yearAgo", "lastYear", "yearAgoNext", "lastYearNext":
		return periodLabel(p.Key, locale)
	default:
		if strings.TrimSpace(p.Label) != "" {
			return p.Label
		}
		return p.Key
	}
}

// relativeChange returns (cur-base)/|base| as a ratio (not percentage), or ok=false when undefined.
func relativeChange(cur, base float64) (float64, bool) {
	if base == 0 || math.IsNaN(cur) || math.IsNaN(base) || math.IsInf(cur, 0) || math.IsInf(base, 0) {
		return 0, false
	}
	return (cur - base) / math.Abs(base), true
}

func formatDeltaRatio(ratio float64, ok bool) string {
	if !ok || math.IsNaN(ratio) || math.IsInf(ratio, 0) {
		return "-"
	}
	return fmt.Sprintf("%+.1f%%", ratio*100)
}
