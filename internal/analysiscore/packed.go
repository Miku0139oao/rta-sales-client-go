package analysiscore

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	rtasales "github.com/Miku0139oao/rta-sales-client-go/rtasales"
	"math"
	"sort"
	"strings"
)

type packedPeriodBuilder struct {
	dict       *packedStringDict
	storeIndex map[string]int
	rows       []SalesAnalysisPackedRow
}

type packedStringDict struct {
	list []string
	idx  map[string]int
}

func (p SalesAnalysisPackedItems) MarshalJSON() ([]byte, error) {
	type wire struct {
		K string            `json:"k"`
		D []string          `json:"d"`
		R []json.RawMessage `json:"r"`
	}
	out := wire{K: p.PeriodKey, D: p.Dict, R: make([]json.RawMessage, 0, len(p.Rows))}
	if out.D == nil {
		out.D = []string{}
	}
	for _, row := range p.Rows {
		raw, err := json.Marshal(compactPackedRow(row))
		if err != nil {
			return nil, err
		}
		out.R = append(out.R, raw)
	}
	return json.Marshal(out)
}

func (p *SalesAnalysisPackedItems) UnmarshalJSON(data []byte) error {
	var compact struct {
		K         string            `json:"k"`
		D         []string          `json:"d"`
		R         []json.RawMessage `json:"r"`
		PeriodKey string            `json:"periodKey"`
		Dict      []string          `json:"dict"`
		Rows      []json.RawMessage `json:"rows"`
	}
	if err := json.Unmarshal(data, &compact); err != nil {
		return err
	}
	p.PeriodKey = firstNonEmpty(compact.K, compact.PeriodKey)
	p.Dict = compact.D
	if len(p.Dict) == 0 {
		p.Dict = compact.Dict
	}
	rawRows := compact.R
	if len(rawRows) == 0 {
		rawRows = compact.Rows
	}
	p.Rows = make([]SalesAnalysisPackedRow, 0, len(rawRows))
	for _, raw := range rawRows {
		row, err := unmarshalPackedRow(raw)
		if err != nil {
			return err
		}
		p.Rows = append(p.Rows, row)
	}
	return nil
}

func compactPackedRow(row SalesAnalysisPackedRow) []float64 {
	values := []float64{
		float64(row.S), float64(row.Ac), float64(row.An), float64(row.Br),
		float64(row.C1), float64(row.K1), float64(row.C2), float64(row.K2),
		float64(row.C3), float64(row.K3), float64(row.C4), float64(row.K4),
		float64(row.C5), float64(row.K5),
		row.T, row.Sq, row.Sa, row.Rq, row.Rt, row.Ra, row.Nq, row.Ns,
	}
	end := len(values)
	for end > 3 && values[end-1] == 0 {
		end--
	}
	return values[:end]
}

func unmarshalPackedRow(raw json.RawMessage) (SalesAnalysisPackedRow, error) {
	trim := bytes.TrimSpace(raw)
	if len(trim) > 0 && trim[0] == '[' {
		var values []float64
		if err := json.Unmarshal(trim, &values); err != nil {
			return SalesAnalysisPackedRow{}, err
		}
		at := func(i int) float64 {
			if i >= 0 && i < len(values) {
				return values[i]
			}
			return 0
		}
		return SalesAnalysisPackedRow{
			S: int(at(0)), Ac: int(at(1)), An: int(at(2)), Br: int(at(3)),
			C1: int(at(4)), K1: int(at(5)), C2: int(at(6)), K2: int(at(7)),
			C3: int(at(8)), K3: int(at(9)), C4: int(at(10)), K4: int(at(11)),
			C5: int(at(12)), K5: int(at(13)),
			T: at(14), Sq: at(15), Sa: at(16), Rq: at(17), Rt: at(18), Ra: at(19), Nq: at(20), Ns: at(21),
		}, nil
	}
	var row SalesAnalysisPackedRow
	if err := json.Unmarshal(trim, &row); err != nil {
		return SalesAnalysisPackedRow{}, err
	}
	return row, nil
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}

func newPackedPeriodBuilder() *packedPeriodBuilder {
	return &packedPeriodBuilder{dict: newPackedStringDict(), storeIndex: make(map[string]int)}
}

// appendStore converts one store's result into packed rows and totals.
//
// Conversion is all-or-nothing: every item is validated before the builder is
// touched, so a rejected store never leaves staged rows or a reserved store
// index behind. The store index is only recorded once the store succeeds,
// otherwise a later store would be numbered past a store missing from
// period.Stores and its items would be attributed to the wrong business.
func (b *packedPeriodBuilder) appendStore(store rtasales.Store, result *rtasales.SalesResult) (SalesAnalysisTotals, int, error) {
	if result == nil {
		return SalesAnalysisTotals{}, 0, errors.New("RTA returned no sales result")
	}
	staged := make([]stagedStoreRow, 0, len(result.Items))
	totals := SalesAnalysisTotals{}
	for _, source := range result.Items {
		saleQuantity := countValue(source.TPSaleQuantity)
		returnQuantity := countValue(source.TPReturnSaleQuantity)
		netQuantity := countValue(source.TPGrossSaleQuantity)
		transactionCount := countValue(source.TPTransactionCount)
		returnTransactions := countValue(source.TPReturnTransactionCount)
		if !finite(transactionCount) || !finite(saleQuantity) || !finite(source.TPSaleAmount) ||
			!finite(returnTransactions) || !finite(returnQuantity) || !finite(source.TPReturnSaleAmount) ||
			!finite(netQuantity) || !finite(source.TPGrossSaleAmount) {
			return SalesAnalysisTotals{}, 0, fmt.Errorf("article %q contains a non-finite sales value", source.Matnr)
		}
		staged = append(staged, stagedStoreRow{
			source: source,
			row: SalesAnalysisPackedRow{
				T: transactionCount, Sq: saleQuantity, Sa: source.TPSaleAmount,
				Rq: returnQuantity, Rt: returnTransactions, Ra: source.TPReturnSaleAmount,
				Nq: netQuantity, Ns: source.TPGrossSaleAmount,
			},
		})
		totals.SaleQuantity += saleQuantity
		totals.SaleAmount += source.TPSaleAmount
		totals.ReturnQuantity += returnQuantity
		totals.ReturnAmount += source.TPReturnSaleAmount
		totals.NetQuantity += netQuantity
		totals.NetSalesAmount += source.TPGrossSaleAmount
	}
	if result.TotalTransactionCount != nil {
		if !finite(*result.TotalTransactionCount) {
			return SalesAnalysisTotals{}, 0, errors.New("RTA returned a non-finite transaction count")
		}
		transactionCount := countValue(*result.TotalTransactionCount)
		totals.TransactionCount = &transactionCount
	}
	if result.TrendGrossSaleAmount != nil {
		if !finite(*result.TrendGrossSaleAmount) {
			return SalesAnalysisTotals{}, 0, errors.New("RTA returned a non-finite Trend View net sales amount")
		}
		trendNetSalesAmount := *result.TrendGrossSaleAmount
		totals.TrendNetSalesAmount = &trendNetSalesAmount
	}
	index, ok := b.storeIndex[store.BusinessID]
	if !ok {
		index = len(b.storeIndex)
		b.storeIndex[store.BusinessID] = index
	}
	for _, stagedRow := range staged {
		source := stagedRow.source
		row := stagedRow.row
		row.S = index
		row.Ac = b.dict.add(source.Matnr)
		row.An = b.dict.add(source.ArticleName)
		row.Br = b.dict.add(source.BrandName)
		row.C1 = b.dict.add(source.PurchaseCategory1Name)
		row.K1 = b.dict.add(source.PurchaseCategory1Code)
		row.C2 = b.dict.add(source.PurchaseCategory2Name)
		row.K2 = b.dict.add(source.PurchaseCategory2Code)
		row.C3 = b.dict.add(source.PurchaseCategory3Name)
		row.K3 = b.dict.add(source.PurchaseCategory3Code)
		row.C4 = b.dict.add(source.PurchaseCategory4Name)
		row.K4 = b.dict.add(source.PurchaseCategory4Code)
		row.C5 = b.dict.add(source.PurchaseCategory5Name)
		row.K5 = b.dict.add(source.PurchaseCategory5Code)
		b.rows = append(b.rows, row)
	}
	return totals, len(staged), nil
}

type stagedStoreRow struct {
	source rtasales.SaleItem
	row    SalesAnalysisPackedRow
}

func (b *packedPeriodBuilder) finish(periodKey string) SalesAnalysisPackedItems {
	packed := SalesAnalysisPackedItems{PeriodKey: periodKey, Dict: b.dict.list, Rows: b.rows}
	if b.dict != nil {
		b.dict.idx = nil
	}
	b.storeIndex = nil
	b.rows = nil
	return packed
}

func slimSalesAnalysis(full SalesAnalysisResult) SalesAnalysisResult {
	slim := full
	slim.Items = nil
	if len(full.Periods) == 0 {
		return slim
	}
	slim.Periods = make([]SalesAnalysisPeriodResult, len(full.Periods))
	for index, period := range full.Periods {
		if period.ItemCount == 0 {
			period.ItemCount = len(period.Items)
		}
		period.Items = nil
		slim.Periods[index] = period
	}
	return slim
}

func periodStores(result *SalesAnalysisResult, periodKey string) []SalesAnalysisStoreSummary {
	if result == nil {
		return nil
	}
	for _, period := range result.Periods {
		if period.Key == periodKey && len(period.Stores) > 0 {
			return period.Stores
		}
	}
	return result.Stores
}

func filterPackedItemsByStore(packed SalesAnalysisPackedItems, stores []SalesAnalysisStoreSummary, storeID string) SalesAnalysisPackedItems {
	index := -1
	for storeIndex, store := range stores {
		if store.BusinessID == storeID {
			index = storeIndex
			break
		}
	}
	if index < 0 {
		return SalesAnalysisPackedItems{PeriodKey: packed.PeriodKey, Dict: []string{""}}
	}
	remapAt := map[int]int{0: 0}
	dict := []string{""}
	remap := func(old int) int {
		if old <= 0 || old >= len(packed.Dict) {
			return 0
		}
		if next, ok := remapAt[old]; ok {
			return next
		}
		next := len(dict)
		dict = append(dict, packed.Dict[old])
		remapAt[old] = next
		return next
	}
	rows := make([]SalesAnalysisPackedRow, 0)
	for _, row := range packed.Rows {
		if row.S != index {
			continue
		}
		row.S = 0
		row.Ac = remap(row.Ac)
		row.An = remap(row.An)
		row.Br = remap(row.Br)
		row.C1 = remap(row.C1)
		row.K1 = remap(row.K1)
		row.C2 = remap(row.C2)
		row.K2 = remap(row.K2)
		row.C3 = remap(row.C3)
		row.K3 = remap(row.K3)
		row.C4 = remap(row.C4)
		row.K4 = remap(row.K4)
		row.C5 = remap(row.C5)
		row.K5 = remap(row.K5)
		rows = append(rows, row)
	}
	return SalesAnalysisPackedItems{PeriodKey: packed.PeriodKey, Dict: dict, Rows: rows}
}

func packSalesAnalysisItems(period SalesAnalysisPeriodResult) SalesAnalysisPackedItems {
	dict := newPackedStringDict()
	storeIndex := make(map[string]int, len(period.Stores))
	for index, store := range period.Stores {
		storeIndex[store.BusinessID] = index
	}
	rows := make([]SalesAnalysisPackedRow, 0, len(period.Items))
	for _, item := range period.Items {
		index, ok := storeIndex[item.StoreID]
		if !ok {
			index = len(storeIndex)
			storeIndex[item.StoreID] = index
		}
		rows = append(rows, SalesAnalysisPackedRow{
			S: index, Ac: dict.add(item.ArticleCode), An: dict.add(item.ArticleName), Br: dict.add(item.BrandName),
			C1: dict.add(item.Category1), K1: dict.add(item.Category1Code),
			C2: dict.add(item.Category2), K2: dict.add(item.Category2Code),
			C3: dict.add(item.Category3), K3: dict.add(item.Category3Code),
			C4: dict.add(item.Category4), K4: dict.add(item.Category4Code),
			C5: dict.add(item.Category5), K5: dict.add(item.Category5Code),
			T: item.TransactionCount, Sq: item.SaleQuantity, Sa: item.SaleAmount,
			Rq: item.ReturnQuantity, Rt: item.ReturnTransactionCount, Ra: item.ReturnAmount,
			Nq: item.NetQuantity, Ns: item.NetSalesAmount,
		})
	}
	return SalesAnalysisPackedItems{PeriodKey: period.Key, Dict: dict.list, Rows: rows}
}

func unpackSalesAnalysisItems(batch SalesAnalysisPackedItems, stores []SalesAnalysisStoreSummary) []SalesAnalysisItem {
	items := make([]SalesAnalysisItem, 0, len(batch.Rows))
	for _, row := range batch.Rows {
		storeID, storeLabel := "", ""
		if row.S >= 0 && row.S < len(stores) {
			storeID = stores[row.S].BusinessID
			storeLabel = stores[row.S].Label
		}
		items = append(items, SalesAnalysisItem{
			StoreID: storeID, StoreLabel: storeLabel,
			ArticleCode: packedString(batch.Dict, row.Ac), ArticleName: packedString(batch.Dict, row.An), BrandName: packedString(batch.Dict, row.Br),
			Category1: packedString(batch.Dict, row.C1), Category1Code: packedString(batch.Dict, row.K1),
			Category2: packedString(batch.Dict, row.C2), Category2Code: packedString(batch.Dict, row.K2),
			Category3: packedString(batch.Dict, row.C3), Category3Code: packedString(batch.Dict, row.K3),
			Category4: packedString(batch.Dict, row.C4), Category4Code: packedString(batch.Dict, row.K4),
			Category5: packedString(batch.Dict, row.C5), Category5Code: packedString(batch.Dict, row.K5),
			TransactionCount: row.T, SaleQuantity: row.Sq, SaleAmount: row.Sa,
			ReturnQuantity: row.Rq, ReturnTransactionCount: row.Rt, ReturnAmount: row.Ra,
			NetQuantity: row.Nq, NetSalesAmount: row.Ns,
		})
	}
	return items
}

func enrichPeriodSummaries(result *SalesAnalysisResult, packed map[string]SalesAnalysisPackedItems) {
	if result == nil {
		return
	}
	for index := range result.Periods {
		period := &result.Periods[index]
		if len(period.TopAmount) > 0 || len(period.FacetOptions) > 0 {
			continue
		}
		batch, ok := packed[period.Key]
		if !ok {
			if len(period.Items) > 0 {
				attachPeriodSummary(period, packSalesAnalysisItems(*period))
			}
			continue
		}
		attachPeriodSummary(period, batch)
	}
}

func attachPeriodSummary(period *SalesAnalysisPeriodResult, packed SalesAnalysisPackedItems) {
	items := unpackSalesAnalysisItems(packed, period.Stores)
	if period.ItemCount == 0 {
		period.ItemCount = len(items)
	}
	visible := make([]SalesAnalysisItem, 0, len(items))
	for _, item := range items {
		if includeSummaryItem(item) {
			visible = append(visible, item)
		}
	}
	period.TopAmount = rankSummaryItems(visible, true, reportTopProducts)
	period.TopQuantity = rankSummaryItems(visible, false, reportTopProducts)
	period.FacetOptions = facetOptionsFromItems(items)
	period.CategoryGroups = categoryGroupsFromItems(visible)
}

func includeSummaryItem(item SalesAnalysisItem) bool {
	name := item.ArticleName
	if stampItemPattern.MatchString(name) {
		return false
	}
	if math.Abs(item.NetSalesAmount) <= reportNominalAmount && giftCategoryPattern.MatchString(item.Category2+" "+item.Category3) && !cashCouponPattern.MatchString(name) {
		return false
	}
	return true
}

func rankSummaryItems(items []SalesAnalysisItem, byAmount bool, limit int) []SalesAnalysisRankedItem {
	byID := make(map[string]*SalesAnalysisRankedItem, len(items))
	for _, item := range items {
		id := strings.TrimSpace(item.ArticleCode)
		if id == "" {
			id = strings.TrimSpace(item.ArticleName)
		}
		if id == "" {
			continue
		}
		current := byID[id]
		if current == nil {
			current = &SalesAnalysisRankedItem{
				ID: id, Code: strings.TrimSpace(item.ArticleCode), Name: strings.TrimSpace(item.ArticleName),
				Brand: item.BrandName, Category2Code: item.Category2Code, Category3Code: item.Category3Code, Category4Code: item.Category4Code,
			}
			byID[id] = current
		}
		current.Amount += item.NetSalesAmount
		current.Quantity += item.NetQuantity
	}
	ranked := make([]SalesAnalysisRankedItem, 0, len(byID))
	for _, item := range byID {
		ranked = append(ranked, *item)
	}
	sort.Slice(ranked, func(i, j int) bool {
		if byAmount {
			return rankedGreater(ranked[i].Amount, ranked[j].Amount, ranked[i].ID, ranked[j].ID)
		}
		return rankedGreater(ranked[i].Quantity, ranked[j].Quantity, ranked[i].ID, ranked[j].ID)
	})
	if len(ranked) > limit {
		ranked = ranked[:limit]
	}
	return ranked
}

func facetOptionsFromItems(items []SalesAnalysisItem) map[string][]string {
	levels := []struct {
		key    string
		codeOf func(SalesAnalysisItem) string
		nameOf func(SalesAnalysisItem) string
	}{
		{"category1", func(item SalesAnalysisItem) string { return item.Category1Code }, func(item SalesAnalysisItem) string { return item.Category1 }},
		{"category2", func(item SalesAnalysisItem) string { return item.Category2Code }, func(item SalesAnalysisItem) string { return item.Category2 }},
		{"category3", func(item SalesAnalysisItem) string { return item.Category3Code }, func(item SalesAnalysisItem) string { return item.Category3 }},
		{"category4", func(item SalesAnalysisItem) string { return item.Category4Code }, func(item SalesAnalysisItem) string { return item.Category4 }},
		{"category5", func(item SalesAnalysisItem) string { return item.Category5Code }, func(item SalesAnalysisItem) string { return item.Category5 }},
	}
	out := make(map[string][]string, len(levels))
	for _, level := range levels {
		seen := map[string]struct{}{}
		labels := make([]string, 0)
		for _, item := range items {
			label := summaryCategoryLabel(level.codeOf(item), level.nameOf(item))
			if _, ok := seen[label]; ok {
				continue
			}
			seen[label] = struct{}{}
			labels = append(labels, label)
		}
		sort.Strings(labels)
		out[level.key] = labels
	}
	return out
}

func categoryGroupsFromItems(items []SalesAnalysisItem) map[string][]SalesAnalysisCategoryGroup {
	levels := []struct {
		key    string
		codeOf func(SalesAnalysisItem) string
		nameOf func(SalesAnalysisItem) string
	}{
		{"category1", func(item SalesAnalysisItem) string { return item.Category1Code }, func(item SalesAnalysisItem) string { return item.Category1 }},
		{"category2", func(item SalesAnalysisItem) string { return item.Category2Code }, func(item SalesAnalysisItem) string { return item.Category2 }},
		{"category3", func(item SalesAnalysisItem) string { return item.Category3Code }, func(item SalesAnalysisItem) string { return item.Category3 }},
		{"category4", func(item SalesAnalysisItem) string { return item.Category4Code }, func(item SalesAnalysisItem) string { return item.Category4 }},
		{"category5", func(item SalesAnalysisItem) string { return item.Category5Code }, func(item SalesAnalysisItem) string { return item.Category5 }},
	}
	out := make(map[string][]SalesAnalysisCategoryGroup, len(levels))
	for _, level := range levels {
		grouped := map[string]*SalesAnalysisCategoryGroup{}
		for _, item := range items {
			code := strings.TrimSpace(level.codeOf(item))
			name := strings.TrimSpace(level.nameOf(item))
			if name == "" {
				name = "未分類"
			}
			id := code
			if id == "" {
				id = name
			}
			current := grouped[id]
			if current == nil {
				current = &SalesAnalysisCategoryGroup{ID: id, Code: code, Name: name}
				grouped[id] = current
			}
			current.Amount += item.NetSalesAmount
			current.Quantity += item.NetQuantity
		}
		groups := make([]SalesAnalysisCategoryGroup, 0, len(grouped))
		for _, group := range grouped {
			groups = append(groups, *group)
		}
		sort.Slice(groups, func(i, j int) bool {
			return rankedGreater(groups[i].Amount, groups[j].Amount, groups[i].ID, groups[j].ID)
		})
		out[level.key] = groups
	}
	return out
}

func summaryCategoryLabel(code, name string) string {
	code = strings.TrimSpace(code)
	name = strings.TrimSpace(name)
	if code != "" && name != "" && name != code {
		return code + "  " + name
	}
	if name != "" {
		return name
	}
	if code != "" {
		return code
	}
	return "未分類"
}

func newPackedStringDict() *packedStringDict {
	return &packedStringDict{list: []string{""}, idx: map[string]int{"": 0}}
}

func (d *packedStringDict) add(value string) int {
	if value == "" {
		return 0
	}
	if index, ok := d.idx[value]; ok {
		return index
	}
	index := len(d.list)
	d.list = append(d.list, value)
	d.idx[value] = index
	return index
}

func packedString(dict []string, index int) string {
	if index <= 0 || index >= len(dict) {
		return ""
	}
	return dict[index]
}
