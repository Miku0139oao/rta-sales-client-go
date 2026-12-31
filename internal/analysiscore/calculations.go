package analysiscore

import (
	"errors"
	"fmt"
	rtasales "github.com/Miku0139oao/rta-sales-client-go/rtasales"
	"math"
	"strings"
	"time"
)

type analysisStoreRoute struct{ store rtasales.Store }
type selectedStore struct{ route analysisStoreRoute }
type storeOutcome struct {
	result *rtasales.SalesResult
	err    error
}
type normalizedSalesAnalysisPeriod struct {
	key, label   string
	from, to     time.Time
	includeTrend bool
}

func assembleSalesAnalysisArticles(
	operationID string,
	selected []selectedStore,
	periods []normalizedSalesAnalysisPeriod,
	outcomes [][]storeOutcome,
) (SalesAnalysisResult, map[string]SalesAnalysisPackedItems) {
	analysis := SalesAnalysisResult{
		OperationID:    operationID,
		SelectedStores: len(selected),
		Periods:        make([]SalesAnalysisPeriodResult, 0, len(periods)),
		Issues:         make([]SalesAnalysisIssue, 0),
	}
	packed := make(map[string]SalesAnalysisPackedItems, len(periods))
	for periodIndex, period := range periods {
		periodResult, periodPacked := assembleArticlePeriod(period, selected, outcomes[periodIndex])
		packed[period.key] = periodPacked
		analysis.Issues = append(analysis.Issues, periodResult.Issues...)
		analysis.Periods = append(analysis.Periods, periodResult)
	}
	if len(analysis.Periods) > 0 {
		primary := analysis.Periods[0]
		analysis.From = primary.From
		analysis.To = primary.To
		analysis.SuccessfulStores = primary.SuccessfulStores
		analysis.Totals = primary.Totals
		analysis.Stores = primary.Stores
	}
	return analysis, packed
}

func assembleArticlePeriod(
	period normalizedSalesAnalysisPeriod,
	selected []selectedStore,
	outcomes []storeOutcome,
) (SalesAnalysisPeriodResult, SalesAnalysisPackedItems) {
	periodResult := SalesAnalysisPeriodResult{
		Key: period.key, Label: period.label,
		From: period.from.Format("2006-01-02"), To: period.to.Format("2006-01-02"),
		Stores: make([]SalesAnalysisStoreSummary, 0, len(selected)),
		Issues: make([]SalesAnalysisIssue, 0),
	}
	builder := newPackedPeriodBuilder()
	articleCount := min(len(outcomes), len(selected))
	for storeIndex := 0; storeIndex < articleCount; storeIndex++ {
		store := selected[storeIndex].route.store
		outcome := outcomes[storeIndex]
		if outcome.err != nil {
			periodResult.Issues = append(periodResult.Issues, SalesAnalysisIssue{
				PeriodKey: period.key, StoreID: store.BusinessID, StoreLabel: store.Label, Message: outcome.err.Error(),
			})
			continue
		}
		totals, added, conversionErr := builder.appendStore(store, articleOnlyResult(outcome.result))
		if conversionErr != nil {
			periodResult.Issues = append(periodResult.Issues, SalesAnalysisIssue{
				PeriodKey: period.key, StoreID: store.BusinessID, StoreLabel: store.Label, Message: conversionErr.Error(),
			})
			continue
		}
		periodResult.SuccessfulStores++
		periodResult.ItemCount += added
		periodResult.Stores = append(periodResult.Stores, SalesAnalysisStoreSummary{
			BusinessID: store.BusinessID, Label: store.Label, Totals: totals,
		})
		addSalesAnalysisTotals(&periodResult.Totals, totals)
	}
	if trend, ok := periodTrendOutcome(outcomes, len(selected)); ok {
		applyAllStoresTrend(&periodResult, trend)
	}
	periodResult.Complete = len(periodResult.Issues) == 0
	packed := builder.finish(period.key)
	attachPeriodSummary(&periodResult, packed)
	return periodResult, packed
}

func periodTrendOutcome(outcomes []storeOutcome, storeCount int) (storeOutcome, bool) {
	if len(outcomes) > storeCount {
		return outcomes[storeCount], true
	}
	return storeOutcome{}, false
}

func applyAllStoresTrend(period *SalesAnalysisPeriodResult, outcome storeOutcome) {
	if outcome.err != nil {
		period.Issues = append(period.Issues, SalesAnalysisIssue{
			PeriodKey: period.Key, StoreID: "", StoreLabel: "全部", Message: outcome.err.Error(),
		})
		return
	}
	if outcome.result == nil {
		return
	}
	period.Totals.TrendNetSalesAmount = outcome.result.TrendGrossSaleAmount
	period.Totals.TransactionCount = outcome.result.TotalTransactionCount
}

func articleOnlyResult(result *rtasales.SalesResult) *rtasales.SalesResult {
	if result == nil {
		return nil
	}
	clone := *result
	clone.TrendGrossSaleAmount = nil
	clone.TotalTransactionCount = nil
	clone.TrendDays = nil
	return &clone
}

func normalizeSalesAnalysisPeriods(request SalesAnalysisRequest) ([]normalizedSalesAnalysisPeriod, error) {
	if len(request.Periods) == 0 {
		from, to, err := parseRequiredRange(strings.TrimSpace(request.From), strings.TrimSpace(request.To))
		if err != nil {
			return nil, err
		}
		return []normalizedSalesAnalysisPeriod{{key: "current", label: "current", from: from, to: to}}, nil
	}
	if len(request.Periods) > 6 {
		return nil, errors.New("sales analysis supports at most 6 periods")
	}
	seen := make(map[string]struct{}, len(request.Periods))
	periods := make([]normalizedSalesAnalysisPeriod, 0, len(request.Periods))
	for index, source := range request.Periods {
		key := strings.TrimSpace(source.Key)
		if key == "" || len(key) > 40 {
			return nil, fmt.Errorf("period %d has an invalid key", index+1)
		}
		if _, exists := seen[key]; exists {
			return nil, fmt.Errorf("period key %q is duplicated", key)
		}
		seen[key] = struct{}{}
		label := strings.TrimSpace(source.Label)
		if label == "" {
			label = key
		}
		if len(label) > 80 {
			return nil, fmt.Errorf("period %q label is too long", key)
		}
		from, to, err := parseRequiredRange(strings.TrimSpace(source.From), strings.TrimSpace(source.To))
		if err != nil {
			return nil, fmt.Errorf("period %q: %w", key, err)
		}
		periods = append(periods, normalizedSalesAnalysisPeriod{
			key: key, label: label, from: from, to: to, includeTrend: source.IncludeTrend,
		})
	}
	return periods, nil
}

func finalizeSalesAnalysisTrendTotals(totals *SalesAnalysisTotals, stores []SalesAnalysisStoreSummary) {
	if len(stores) == 0 {
		totals.TrendNetSalesAmount = nil
		totals.TransactionCount = nil
		return
	}
	transactionTotal := 0.0
	trendNetSalesTotal := 0.0
	transactionsComplete := true
	trendNetSalesComplete := true
	for _, store := range stores {
		if store.Totals.TrendNetSalesAmount == nil {
			trendNetSalesComplete = false
		} else {
			trendNetSalesTotal += *store.Totals.TrendNetSalesAmount
		}
		if store.Totals.TransactionCount == nil {
			transactionsComplete = false
		} else {
			transactionTotal += *store.Totals.TransactionCount
		}
	}
	if trendNetSalesComplete {
		totals.TrendNetSalesAmount = &trendNetSalesTotal
	} else {
		totals.TrendNetSalesAmount = nil
	}
	if transactionsComplete {
		totals.TransactionCount = &transactionTotal
	} else {
		totals.TransactionCount = nil
	}
}

func salesAnalysisRows(store rtasales.Store, result *rtasales.SalesResult) ([]SalesAnalysisItem, SalesAnalysisTotals, error) {
	if result == nil {
		return nil, SalesAnalysisTotals{}, errors.New("RTA returned no sales result")
	}
	items := make([]SalesAnalysisItem, 0, len(result.Items))
	totals := SalesAnalysisTotals{}
	for _, source := range result.Items {
		item := SalesAnalysisItem{
			StoreID: store.BusinessID, StoreLabel: store.Label,
			Category1: source.PurchaseCategory1Name, Category1Code: source.PurchaseCategory1Code,
			Category2: source.PurchaseCategory2Name, Category2Code: source.PurchaseCategory2Code,
			Category3: source.PurchaseCategory3Name, Category3Code: source.PurchaseCategory3Code,
			Category4: source.PurchaseCategory4Name, Category4Code: source.PurchaseCategory4Code,
			Category5: source.PurchaseCategory5Name, Category5Code: source.PurchaseCategory5Code,
			ArticleCode: source.Matnr, ArticleName: source.ArticleName, BrandName: source.BrandName,
			TransactionCount:       countValue(source.TPTransactionCount),
			SaleQuantity:           countValue(source.TPSaleQuantity),
			SaleAmount:             source.TPSaleAmount,
			ReturnTransactionCount: countValue(source.TPReturnTransactionCount),
			ReturnQuantity:         countValue(source.TPReturnSaleQuantity),
			ReturnAmount:           source.TPReturnSaleAmount,
			NetQuantity:            countValue(source.TPGrossSaleQuantity),
			NetSalesAmount:         source.TPGrossSaleAmount,
		}
		if !finiteSalesAnalysisItem(item) {
			return nil, SalesAnalysisTotals{}, fmt.Errorf("article %q contains a non-finite sales value", source.Matnr)
		}
		items = append(items, item)
		totals.SaleQuantity += item.SaleQuantity
		totals.SaleAmount += item.SaleAmount
		totals.ReturnQuantity += item.ReturnQuantity
		totals.ReturnAmount += item.ReturnAmount
		totals.NetQuantity += item.NetQuantity
		totals.NetSalesAmount += item.NetSalesAmount
	}
	if result.TotalTransactionCount != nil {
		if !finite(*result.TotalTransactionCount) {
			return nil, SalesAnalysisTotals{}, errors.New("RTA returned a non-finite transaction count")
		}
		transactionCount := countValue(*result.TotalTransactionCount)
		totals.TransactionCount = &transactionCount
	}
	if result.TrendGrossSaleAmount != nil {
		if !finite(*result.TrendGrossSaleAmount) {
			return nil, SalesAnalysisTotals{}, errors.New("RTA returned a non-finite Trend View net sales amount")
		}
		trendNetSalesAmount := *result.TrendGrossSaleAmount
		totals.TrendNetSalesAmount = &trendNetSalesAmount
	}
	return items, totals, nil
}

func countValue(value float64) float64 {
	return math.Round(value)
}

func addSalesAnalysisTotals(destination *SalesAnalysisTotals, source SalesAnalysisTotals) {
	destination.SaleQuantity += source.SaleQuantity
	destination.SaleAmount += source.SaleAmount
	destination.ReturnQuantity += source.ReturnQuantity
	destination.ReturnAmount += source.ReturnAmount
	destination.NetQuantity += source.NetQuantity
	destination.NetSalesAmount += source.NetSalesAmount
}

func finiteSalesAnalysisItem(item SalesAnalysisItem) bool {
	return finite(item.TransactionCount) && finite(item.SaleQuantity) && finite(item.SaleAmount) &&
		finite(item.ReturnTransactionCount) && finite(item.ReturnQuantity) && finite(item.ReturnAmount) &&
		finite(item.NetQuantity) && finite(item.NetSalesAmount)
}

func finite(value float64) bool {
	return !math.IsNaN(value) && !math.IsInf(value, 0)
}

func mergeSelectedTrendResults(results []*rtasales.SalesResult) *rtasales.SalesResult {
	merged := &rtasales.SalesResult{Store: rtasales.Store{Label: "全部"}}
	if len(results) == 0 {
		return merged
	}
	var sales, tickets float64
	hasSales, hasTickets := false, false
	for _, result := range results {
		if result == nil {
			continue
		}
		if result.TrendGrossSaleAmount != nil {
			sales += *result.TrendGrossSaleAmount
			hasSales = true
		}
		if result.TotalTransactionCount != nil {
			tickets += *result.TotalTransactionCount
			hasTickets = true
		}
		merged.TrendDays = append(merged.TrendDays, result.TrendDays...)
	}
	if hasSales {
		merged.TrendGrossSaleAmount = &sales
	}
	if hasTickets {
		merged.TotalTransactionCount = &tickets
	}
	return merged
}
