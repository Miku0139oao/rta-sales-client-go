package analysiscore

import (
	"errors"
	"time"

	rtasales "github.com/Miku0139oao/rta-sales-client-go/rtasales"
)

// Period and Outcome are the platform-independent inputs to report assembly.
// Authentication, disk storage and browser messages belong to the adapters.
type Period struct {
	Key, Label   string
	From, To     time.Time
	IncludeTrend bool
}
type Outcome struct {
	Result *rtasales.SalesResult
	Err    error
}

func parseRequiredRange(fromText, toText string) (time.Time, time.Time, error) {
	from, err := time.ParseInLocation("2006-01-02", fromText, time.Local)
	if err != nil {
		return time.Time{}, time.Time{}, errors.New("from must use YYYY-MM-DD")
	}
	to, err := time.ParseInLocation("2006-01-02", toText, time.Local)
	if err != nil {
		return time.Time{}, time.Time{}, errors.New("to must use YYYY-MM-DD")
	}
	if to.Before(from) {
		return time.Time{}, time.Time{}, errors.New("to must not precede from")
	}
	return from, to, nil
}
func NormalizePeriods(request SalesAnalysisRequest) ([]Period, error) {
	periods, err := normalizeSalesAnalysisPeriods(request)
	if err != nil {
		return nil, err
	}
	out := make([]Period, len(periods))
	for i, p := range periods {
		out[i] = Period{p.key, p.label, p.from, p.to, p.includeTrend}
	}
	return out, nil
}
func privatePeriod(p Period) normalizedSalesAnalysisPeriod {
	return normalizedSalesAnalysisPeriod{p.Key, p.Label, p.From, p.To, p.IncludeTrend}
}
func privateOutcomes(values []Outcome) []storeOutcome {
	out := make([]storeOutcome, len(values))
	for i, v := range values {
		out[i] = storeOutcome{v.Result, v.Err}
	}
	return out
}
func BuildPeriod(period Period, stores []rtasales.Store, values []Outcome) (SalesAnalysisPeriodResult, SalesAnalysisPackedItems) {
	selected := make([]selectedStore, len(stores))
	for i, s := range stores {
		selected[i].route.store = s
	}
	return assembleArticlePeriod(privatePeriod(period), selected, privateOutcomes(values))
}
func BuildWeeks(periods []Period, values [][]Outcome, primary, storeCount int) []SalesAnalysisWeek {
	ps := make([]normalizedSalesAnalysisPeriod, len(periods))
	for i, p := range periods {
		ps[i] = privatePeriod(p)
	}
	os := make([][]storeOutcome, len(values))
	for i, v := range values {
		os[i] = privateOutcomes(v)
	}
	return foldSalesAnalysisWeeksForPeriods(ps, os, primary, storeCount)
}
func ConvertRows(store rtasales.Store, result *rtasales.SalesResult) ([]SalesAnalysisItem, SalesAnalysisTotals, error) {
	return salesAnalysisRows(store, result)
}
func MergeTrends(results []*rtasales.SalesResult) *rtasales.SalesResult {
	return mergeSelectedTrendResults(results)
}
func PackPeriod(period SalesAnalysisPeriodResult) SalesAnalysisPackedItems {
	return packSalesAnalysisItems(period)
}
func UnpackItems(batch SalesAnalysisPackedItems, stores []SalesAnalysisStoreSummary) []SalesAnalysisItem {
	return unpackSalesAnalysisItems(batch, stores)
}
func FilterItems(batch SalesAnalysisPackedItems, stores []SalesAnalysisStoreSummary, storeID string) SalesAnalysisPackedItems {
	return filterPackedItemsByStore(batch, stores, storeID)
}
func Enrich(result *SalesAnalysisResult, packed map[string]SalesAnalysisPackedItems) {
	enrichPeriodSummaries(result, packed)
}
func AttachPeriodSummary(period *SalesAnalysisPeriodResult, packed SalesAnalysisPackedItems) {
	attachPeriodSummary(period, packed)
}
func Slim(result SalesAnalysisResult) SalesAnalysisResult { return slimSalesAnalysis(result) }
func BuildWorkbook(request AnalysisWorkbookRequest) ([]byte, error) {
	return buildAnalysisWorkbook(request)
}
