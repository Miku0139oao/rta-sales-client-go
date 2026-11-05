package analysiscore

import (
	"errors"
	"strings"
)

func BuildMemo(result SalesAnalysisResult, packedReports map[string]SalesAnalysisPackedItems, request SalesAnalysisReportMemoRequest, catalog []ManCodeGroup) (SalesAnalysisReportMemo, error) {
	level := strings.TrimSpace(request.CategoryLevel)
	if level == "" {
		level = "category2"
	}
	filter := reportMemoFilter{
		excludeZeroGifts: request.ExcludeZeroGifts,
		excludeStamps:    request.ExcludeStamps,
		mode:             strings.TrimSpace(request.Mode),
		categories:       request.Categories,
		facets:           request.Facets,
		search:           strings.TrimSpace(request.Search),
		uncategorized:    strings.TrimSpace(request.Uncategorized),
	}
	focusCatalog := catalog
	groupID := strings.TrimSpace(request.GroupID)
	if groupID != "" {
		filter.itemCodes = make(map[string]struct{})
		found := false
		for _, group := range catalog {
			if strings.TrimSpace(group.ID) != groupID {
				continue
			}
			found = true
			focusCatalog = []ManCodeGroup{group}
			for _, code := range group.Codes {
				code = strings.TrimSpace(code)
				if code != "" {
					filter.itemCodes[code] = struct{}{}
				}
			}
			break
		}
		if !found {
			return SalesAnalysisReportMemo{}, errors.New("mancode group does not exist")
		}
	}
	if filter.mode == "" {
		filter.mode = "blacklist"
	}
	storeID := strings.TrimSpace(request.StoreID)
	periods := make([]SalesAnalysisPeriodMemo, 0, len((&result).Periods))
	built := make(map[string]periodMemoBuilder, len((&result).Periods))
	for _, period := range (&result).Periods {
		packed, ok := packedReports[period.Key]
		if !ok {
			continue
		}
		builder := buildPeriodMemo(packed, periodStores((&result), period.Key), storeID, filter, level)
		built[period.Key] = builder
		memo := builder.finish(period.Key, request.Uncategorized)
		totals := builder.totals
		if !reportMemoHasItemScope(filter) {
			if store := periodStoreTotals(period, storeID); store != nil {
				totals.TransactionCount = store.TransactionCount
				totals.TrendNetSalesAmount = store.TrendNetSalesAmount
			} else {
				totals.TransactionCount = period.Totals.TransactionCount
				totals.TrendNetSalesAmount = period.Totals.TrendNetSalesAmount
			}
		}
		memo.Totals = &totals
		periods = append(periods, memo)
	}
	if next, ok := built["yearAgoNext"]; ok {
		for index, period := range periods {
			if period.Key != "yearAgoNext" {
				continue
			}
			periods[index].FocusGroups = focusGroupsFromBuilders(next, built["current"], focusCatalog)
			periods[index].FocusCatalog = catalogFocusActive(focusCatalog)
		}
	}
	return SalesAnalysisReportMemo{Periods: periods}, nil
}
