package reportexport

import (
	"sort"
	"strings"

	"github.com/Miku0139oao/rta-sales-client-go/internal/analysiscore"
)

// ItemFilter filters and sorts unpacked sales analysis items.
type ItemFilter struct {
	Search           string
	Category1        string
	Category2        string
	StoreID          string
	ExcludeZeroGifts bool
	ExcludeStamps    bool
	SortBy           string // "amount" (default), "qty", "code", "name"
	Descending       bool
	Offset           int
	Limit            int
}

// UnpackedItemPage contains a paginated slice of filtered sales items.
type UnpackedItemPage struct {
	Total  int                              `json:"total"`
	Offset int                              `json:"offset"`
	Limit  int                              `json:"limit"`
	Items  []analysiscore.SalesAnalysisItem `json:"items"`
}

// UnpackAndFilterItems decodes packed rows against stores and applies filtering,
// sorting, and pagination.
func UnpackAndFilterItems(
	packed analysiscore.SalesAnalysisPackedItems,
	stores []analysiscore.SalesAnalysisStoreSummary,
	filter ItemFilter,
) UnpackedItemPage {
	dictAt := func(idx int) string {
		if idx <= 0 || idx >= len(packed.Dict) {
			return ""
		}
		return packed.Dict[idx]
	}
	search := strings.ToLower(strings.TrimSpace(filter.Search))
	cat1 := strings.TrimSpace(filter.Category1)
	cat2 := strings.TrimSpace(filter.Category2)
	storeFilter := strings.TrimSpace(filter.StoreID)

	items := make([]analysiscore.SalesAnalysisItem, 0, len(packed.Rows))
	for _, row := range packed.Rows {
		storeID := ""
		storeLabel := ""
		if row.S >= 0 && row.S < len(stores) {
			storeID = stores[row.S].BusinessID
			storeLabel = stores[row.S].Label
		}
		if storeFilter != "" && storeID != storeFilter {
			continue
		}
		code := dictAt(row.Ac)
		name := dictAt(row.An)
		brand := dictAt(row.Br)
		c1 := dictAt(row.C1)
		c2 := dictAt(row.C2)
		if filter.ExcludeZeroGifts && row.Ns == 0 && (strings.Contains(name, "贈品") || strings.Contains(name, "禮品")) {
			continue
		}
		if filter.ExcludeStamps && (strings.Contains(name, "印花") || strings.Contains(name, "集點")) {
			continue
		}
		if cat1 != "" && c1 != cat1 {
			continue
		}
		if cat2 != "" && c2 != cat2 {
			continue
		}
		if search != "" {
			if !strings.Contains(strings.ToLower(code), search) &&
				!strings.Contains(strings.ToLower(name), search) &&
				!strings.Contains(strings.ToLower(brand), search) &&
				!strings.Contains(strings.ToLower(c1), search) &&
				!strings.Contains(strings.ToLower(c2), search) &&
				!strings.Contains(strings.ToLower(storeLabel), search) {
				continue
			}
		}
		items = append(items, analysiscore.SalesAnalysisItem{
			StoreID:                storeID,
			StoreLabel:             storeLabel,
			Category1:              c1,
			Category1Code:          dictAt(row.K1),
			Category2:              c2,
			Category2Code:          dictAt(row.K2),
			Category3:              dictAt(row.C3),
			Category3Code:          dictAt(row.K3),
			Category4:              dictAt(row.C4),
			Category4Code:          dictAt(row.K4),
			Category5:              dictAt(row.C5),
			Category5Code:          dictAt(row.K5),
			ArticleCode:            code,
			ArticleName:            name,
			BrandName:              brand,
			TransactionCount:       row.T,
			SaleQuantity:           row.Sq,
			SaleAmount:             row.Sa,
			ReturnQuantity:         row.Rq,
			ReturnTransactionCount: row.Rt,
			ReturnAmount:           row.Ra,
			NetQuantity:            row.Nq,
			NetSalesAmount:         row.Ns,
		})
	}

	sortBy := strings.ToLower(strings.TrimSpace(filter.SortBy))
	desc := filter.Descending
	switch sortBy {
	case "qty", "quantity":
		sort.SliceStable(items, func(i, j int) bool {
			if desc {
				return items[i].NetQuantity > items[j].NetQuantity
			}
			return items[i].NetQuantity < items[j].NetQuantity
		})
	case "code":
		sort.SliceStable(items, func(i, j int) bool {
			if desc {
				return items[i].ArticleCode > items[j].ArticleCode
			}
			return items[i].ArticleCode < items[j].ArticleCode
		})
	case "name":
		sort.SliceStable(items, func(i, j int) bool {
			if desc {
				return items[i].ArticleName > items[j].ArticleName
			}
			return items[i].ArticleName < items[j].ArticleName
		})
	default:
		sort.SliceStable(items, func(i, j int) bool {
			if desc {
				return items[i].NetSalesAmount > items[j].NetSalesAmount
			}
			return items[i].NetSalesAmount < items[j].NetSalesAmount
		})
	}

	total := len(items)
	offset := filter.Offset
	if offset < 0 {
		offset = 0
	}
	if offset > total {
		offset = total
	}
	limit := filter.Limit
	if limit <= 0 {
		limit = 50
	}
	if limit > 500 {
		limit = 500
	}
	end := offset + limit
	if end > total {
		end = total
	}
	return UnpackedItemPage{
		Total:  total,
		Offset: offset,
		Limit:  limit,
		Items:  items[offset:end],
	}
}
