package analysiscore

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/Miku0139oao/rta-sales-client-go/rtasales"
)

// SimulatedStoreMarker separates a simulated store's business ID from the
// authorized store it queries. The native desktop app already stores its
// simulation in this form, so both runtimes must agree on the encoding.
const SimulatedStoreMarker = "~sim"

// MaximumSimulatedStores caps the local load-test expansion.
const MaximumSimulatedStores = 32

// StoreClient is the transport a period query needs: store discovery plus one
// Article/Trend query. Desktop and browser apps both satisfy it.
type StoreClient interface {
	Stores(context.Context) ([]rtasales.Store, error)
	Sales(context.Context, rtasales.SalesQuery) (*rtasales.SalesResult, error)
}

// SimulatingClient exposes extra store identities for local multi-store tests.
// Each clone queries RTA with the authorized store ID, so request volume still
// matches a real account; N clones mean N times the real traffic on one
// request mutex.
type SimulatingClient struct {
	Inner StoreClient
	Count int
}

// MaybeSimulate wraps a client when the requested store count is above zero.
func MaybeSimulate(client StoreClient, count int) StoreClient {
	count = NormalizeSimulateStoreCount(count)
	if client == nil || count == 0 {
		return client
	}
	return &SimulatingClient{Inner: client, Count: count}
}

// NormalizeSimulateStoreCount clamps the requested count to the supported range.
func NormalizeSimulateStoreCount(value int) int {
	if value <= 0 {
		return 0
	}
	if value > MaximumSimulatedStores {
		return MaximumSimulatedStores
	}
	return value
}

// ExpandSimulatedStores repeats the authorized stores with distinct identities.
func ExpandSimulatedStores(stores []rtasales.Store, count int) []rtasales.Store {
	count = NormalizeSimulateStoreCount(count)
	if count == 0 || len(stores) == 0 || len(stores) >= count {
		return stores
	}
	expanded := make([]rtasales.Store, 0, count)
	expanded = append(expanded, stores...)
	for index := len(stores); index < count; index++ {
		source := stores[index%len(stores)]
		serial := index - len(stores) + 2
		expanded = append(expanded, rtasales.Store{
			BusinessID: fmt.Sprintf("%s%s%02d", source.BusinessID, SimulatedStoreMarker, serial),
			Label:      fmt.Sprintf("%s · 模擬 %02d", strings.TrimSpace(source.Label), serial),
		})
	}
	return expanded
}

// ResolveSimulatedStore splits a simulated ID into its source store and scale.
func ResolveSimulatedStore(businessID string) (sourceID string, scale float64, simulated bool) {
	businessID = strings.TrimSpace(businessID)
	marker := strings.LastIndex(businessID, SimulatedStoreMarker)
	if marker <= 0 {
		return businessID, 1, false
	}
	serial, err := strconv.Atoi(businessID[marker+len(SimulatedStoreMarker):])
	if err != nil || serial < 2 || serial > MaximumSimulatedStores {
		return businessID, 1, false
	}
	return businessID[:marker], SimulatedStoreScale(serial), true
}

// SimulatedStoreScale is the sales multiplier for one simulated store serial.
func SimulatedStoreScale(serial int) float64 {
	return 0.55 + float64(serial-1)*0.05
}

func (c *SimulatingClient) Stores(ctx context.Context) ([]rtasales.Store, error) {
	stores, err := c.Inner.Stores(ctx)
	if err != nil {
		return nil, err
	}
	return ExpandSimulatedStores(stores, c.Count), nil
}

func (c *SimulatingClient) Sales(ctx context.Context, query rtasales.SalesQuery) (*rtasales.SalesResult, error) {
	sourceID, scale, simulated := ResolveSimulatedStore(query.BusinessStoreID)
	query.BusinessStoreID = sourceID
	result, err := c.Inner.Sales(ctx, query)
	if err != nil || !simulated {
		return result, err
	}
	clone := cloneSalesResult(result)
	scaleSalesResult(clone, scale)
	return clone, nil
}

func cloneSalesResult(source *rtasales.SalesResult) *rtasales.SalesResult {
	if source == nil {
		return nil
	}
	clone := *source
	if source.TrendGrossSaleAmount != nil {
		value := *source.TrendGrossSaleAmount
		clone.TrendGrossSaleAmount = &value
	}
	if source.TotalTransactionCount != nil {
		value := *source.TotalTransactionCount
		clone.TotalTransactionCount = &value
	}
	if source.Items != nil {
		clone.Items = append([]rtasales.SaleItem(nil), source.Items...)
	}
	if source.Categories != nil {
		clone.Categories = make([]rtasales.CategoryAggregate, len(source.Categories))
		copy(clone.Categories, source.Categories)
		for index := range clone.Categories {
			if clone.Categories[index].Items != nil {
				clone.Categories[index].Items = append([]rtasales.SaleItem(nil), clone.Categories[index].Items...)
			}
		}
	}
	if source.ItemCodes != nil {
		clone.ItemCodes = append([]string(nil), source.ItemCodes...)
	}
	if source.TrendDays != nil {
		clone.TrendDays = append([]rtasales.TrendDay(nil), source.TrendDays...)
	}
	return &clone
}

func scaleSalesResult(result *rtasales.SalesResult, scale float64) {
	if result == nil || scale == 1 {
		return
	}
	result.TotalAmount *= scale
	result.GrossQuantity *= scale
	if result.TrendGrossSaleAmount != nil {
		*result.TrendGrossSaleAmount *= scale
	}
	if result.TotalTransactionCount != nil {
		*result.TotalTransactionCount *= scale
	}
	for index := range result.TrendDays {
		result.TrendDays[index].GrossSaleAmount *= scale
		result.TrendDays[index].TransactionCount *= scale
	}
	for index := range result.Items {
		scaleSaleItem(&result.Items[index], scale)
	}
	for index := range result.Categories {
		result.Categories[index].TotalAmount *= scale
		result.Categories[index].GrossQuantity *= scale
		for itemIndex := range result.Categories[index].Items {
			scaleSaleItem(&result.Categories[index].Items[itemIndex], scale)
		}
	}
}

func scaleSaleItem(item *rtasales.SaleItem, scale float64) {
	item.TPTransactionCount *= scale
	item.TPSaleQuantity *= scale
	item.TPSaleAmount *= scale
	item.TPReturnTransactionCount *= scale
	item.TPReturnSaleQuantity *= scale
	item.TPReturnSaleAmount *= scale
	item.TPGrossSaleQuantity *= scale
	item.TPGrossSaleAmount *= scale
	if item.TPTransactionCountAgg != nil {
		value := *item.TPTransactionCountAgg * scale
		item.TPTransactionCountAgg = &value
	}
	if item.TPReturnTransactionCountAgg != nil {
		value := *item.TPReturnTransactionCountAgg * scale
		item.TPReturnTransactionCountAgg = &value
	}
}
