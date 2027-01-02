package analysiscore

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	rtasales "github.com/Miku0139oao/rta-sales-client-go/rtasales"
	"io"
	"math"
	"reflect"
	"sort"
	"strconv"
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

// MarshalJSON writes the compact wire form in one pass. The previous version
// allocated a closure slice and a json.RawMessage per row and then marshalled
// every row twice, which roughly doubled the peak memory while saving a report.
func (p SalesAnalysisPackedItems) MarshalJSON() ([]byte, error) {
	return p.AppendJSON(make([]byte, 0, 64+len(p.Dict)*24+len(p.Rows)*96))
}

// AppendJSON appends the compact wire form to out.
func (p SalesAnalysisPackedItems) AppendJSON(out []byte) ([]byte, error) {
	var err error
	out, err = appendPackedItemsPrefix(out, p)
	if err != nil {
		return nil, err
	}
	for index, row := range p.Rows {
		if index > 0 {
			out = append(out, ',')
		}
		out, err = appendPackedRowJSON(out, row)
		if err != nil {
			return nil, err
		}
	}
	return append(out, `]}`...), nil
}

// WriteJSON streams the compact wire form to w in small chunks so saving a
// multi-period report never holds the entire JSON document in memory.
func (p SalesAnalysisPackedItems) WriteJSON(w io.Writer) error {
	buffered := bufio.NewWriterSize(w, 64<<10)
	out := make([]byte, 0, 64<<10)
	var err error
	out, err = appendPackedItemsPrefix(out, p)
	if err != nil {
		return err
	}
	for index, row := range p.Rows {
		if index > 0 {
			out = append(out, ',')
		}
		out, err = appendPackedRowJSON(out, row)
		if err != nil {
			return err
		}
		if len(out) >= 32<<10 {
			if _, err := buffered.Write(out); err != nil {
				return err
			}
			out = out[:0]
		}
	}
	out = append(out, `]}`...)
	if _, err := buffered.Write(out); err != nil {
		return err
	}
	return buffered.Flush()
}

func appendPackedItemsPrefix(out []byte, p SalesAnalysisPackedItems) ([]byte, error) {
	out = append(out, `{"k":`...)
	key, err := json.Marshal(p.PeriodKey)
	if err != nil {
		return nil, err
	}
	out = append(out, key...)
	out = append(out, `,"d":[`...)
	for index, value := range p.Dict {
		if index > 0 {
			out = append(out, ',')
		}
		encoded, err := json.Marshal(value)
		if err != nil {
			return nil, err
		}
		out = append(out, encoded...)
	}
	return append(out, `],"r":[`...), nil
}

func appendPackedRowJSON(out []byte, row SalesAnalysisPackedRow) ([]byte, error) {
	values := [22]float64{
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
	out = append(out, '[')
	for index := 0; index < end; index++ {
		if index > 0 {
			out = append(out, ',')
		}
		value := values[index]
		if index < 14 {
			out = strconv.AppendInt(out, int64(value), 10)
			continue
		}
		if math.IsNaN(value) || math.IsInf(value, 0) {
			return nil, &json.UnsupportedValueError{Value: reflect.ValueOf(value), Str: strconv.FormatFloat(value, 'g', -1, 64)}
		}
		out = appendJSONFloat(out, value)
	}
	return append(out, ']'), nil
}

func appendJSONFloat(out []byte, value float64) []byte {
	abs := math.Abs(value)
	format := byte('f')
	if abs != 0 && (abs < 1e-6 || abs >= 1e21) {
		format = 'e'
	}
	out = strconv.AppendFloat(out, value, format, -1, 64)
	if format == 'e' {
		if n := len(out); n >= 4 && out[n-4] == 'e' && out[n-3] == '-' && out[n-2] == '0' {
			out[n-2] = out[n-1]
			out = out[:n-1]
		}
	}
	return out
}

func (p *SalesAnalysisPackedItems) UnmarshalJSON(data []byte) error {
	var compact struct {
		K         string     `json:"k"`
		D         []string   `json:"d"`
		R         packedRows `json:"r"`
		PeriodKey string     `json:"periodKey"`
		Dict      []string   `json:"dict"`
		Rows      packedRows `json:"rows"`
	}
	if err := json.Unmarshal(data, &compact); err != nil {
		return err
	}
	p.PeriodKey = firstNonEmpty(compact.K, compact.PeriodKey)
	p.Dict = compact.D
	if len(p.Dict) == 0 {
		p.Dict = compact.Dict
	}
	p.Rows = compact.R
	if len(p.Rows) == 0 {
		p.Rows = compact.Rows
	}
	if p.Rows == nil {
		p.Rows = []SalesAnalysisPackedRow{}
	}
	return nil
}

// packedRows decodes the rows of a saved report. They are plain arrays of
// numbers, which encoding/json would take one allocation and one pass each for.
type packedRows []SalesAnalysisPackedRow

func (r *packedRows) UnmarshalJSON(data []byte) error {
	if rows, ok := scanPackedRows(data); ok {
		*r = rows
		return nil
	}
	// Older reports saved rows as objects.
	var raw []json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	rows := make([]SalesAnalysisPackedRow, 0, len(raw))
	for _, value := range raw {
		row, err := unmarshalPackedRow(value)
		if err != nil {
			return err
		}
		rows = append(rows, row)
	}
	*r = rows
	return nil
}

// scanPackedRows reads [[1,2.5],[3]] and reports false for anything else. data
// is a JSON value encoding/json has already checked.
func scanPackedRows(data []byte) ([]SalesAnalysisPackedRow, bool) {
	data = bytes.TrimSpace(data)
	if len(data) < 2 || data[0] != '[' {
		return nil, false
	}
	rows := make([]SalesAnalysisPackedRow, 0, bytes.Count(data, []byte{'['})-1)
	data = data[1:]
	for {
		data = bytes.TrimLeft(data, " \t\r\n,")
		if len(data) == 1 && data[0] == ']' {
			return rows, true
		}
		if len(data) == 0 || data[0] != '[' {
			return nil, false
		}
		end := bytes.IndexByte(data, ']')
		if end < 0 {
			return nil, false
		}
		var values [22]float64
		rest, count := data[1:end], 0
		for len(rest) > 0 {
			var token []byte
			if comma := bytes.IndexByte(rest, ','); comma >= 0 {
				token, rest = rest[:comma], rest[comma+1:]
			} else {
				token, rest = rest, nil
			}
			value, ok := parsePackedNumber(bytes.TrimSpace(token))
			if !ok {
				return nil, false
			}
			if count < len(values) {
				values[count] = value
			}
			count++
		}
		rows = append(rows, packedRowFromValues(&values))
		data = data[end+1:]
	}
}

func parsePackedNumber(token []byte) (float64, bool) {
	if len(token) > 0 && len(token) <= 15 {
		whole := 0
		for _, c := range token {
			if c < '0' || c > '9' {
				whole = -1
				break
			}
			whole = whole*10 + int(c-'0')
		}
		if whole >= 0 {
			return float64(whole), true
		}
	}
	value, err := strconv.ParseFloat(string(token), 64)
	return value, err == nil
}

func packedRowFromValues(v *[22]float64) SalesAnalysisPackedRow {
	return SalesAnalysisPackedRow{
		S: int(v[0]), Ac: int(v[1]), An: int(v[2]), Br: int(v[3]),
		C1: int(v[4]), K1: int(v[5]), C2: int(v[6]), K2: int(v[7]),
		C3: int(v[8]), K3: int(v[9]), C4: int(v[10]), K4: int(v[11]),
		C5: int(v[12]), K5: int(v[13]),
		T: v[14], Sq: v[15], Sa: v[16], Rq: v[17], Rt: v[18], Ra: v[19], Nq: v[20], Ns: v[21],
	}
}

func unmarshalPackedRow(raw json.RawMessage) (SalesAnalysisPackedRow, error) {
	trim := bytes.TrimSpace(raw)
	if len(trim) > 0 && trim[0] == '[' {
		var values []float64
		if err := json.Unmarshal(trim, &values); err != nil {
			return SalesAnalysisPackedRow{}, err
		}
		var all [22]float64
		copy(all[:], values)
		return packedRowFromValues(&all), nil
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

var summaryCategoryLevels = []struct {
	key  string
	name func(SalesAnalysisPackedRow) int
	code func(SalesAnalysisPackedRow) int
}{
	{"category1", func(row SalesAnalysisPackedRow) int { return row.C1 }, func(row SalesAnalysisPackedRow) int { return row.K1 }},
	{"category2", func(row SalesAnalysisPackedRow) int { return row.C2 }, func(row SalesAnalysisPackedRow) int { return row.K2 }},
	{"category3", func(row SalesAnalysisPackedRow) int { return row.C3 }, func(row SalesAnalysisPackedRow) int { return row.K3 }},
	{"category4", func(row SalesAnalysisPackedRow) int { return row.C4 }, func(row SalesAnalysisPackedRow) int { return row.K4 }},
	{"category5", func(row SalesAnalysisPackedRow) int { return row.C5 }, func(row SalesAnalysisPackedRow) int { return row.K5 }},
}

// attachPeriodSummary derives the per-period summaries directly from packed
// rows. Unpacking every row into SalesAnalysisItem first costs ~300 B and
// several allocations per article, which for a full multi-period report is a
// large transient spike right after the query finishes.
func attachPeriodSummary(period *SalesAnalysisPeriodResult, packed SalesAnalysisPackedItems) {
	if period.ItemCount == 0 {
		period.ItemCount = len(packed.Rows)
	}
	dict := packed.Dict
	trimmed := make([]string, len(dict))
	for index, value := range dict {
		trimmed[index] = strings.TrimSpace(value)
	}
	byID := make(map[string]*SalesAnalysisRankedItem, 256)
	grouped := make([]map[string]*SalesAnalysisCategoryGroup, len(summaryCategoryLevels))
	facets := make([]map[string]struct{}, len(summaryCategoryLevels))
	for index := range summaryCategoryLevels {
		grouped[index] = make(map[string]*SalesAnalysisCategoryGroup)
		facets[index] = make(map[string]struct{})
	}
	for _, row := range packed.Rows {
		name := packedString(dict, row.An)
		visible := true
		if stampItemPattern.MatchString(name) {
			visible = false
		} else if math.Abs(row.Ns) <= reportNominalAmount &&
			giftCategoryPattern.MatchString(packedString(dict, row.C2)+" "+packedString(dict, row.C3)) &&
			!cashCouponPattern.MatchString(name) {
			visible = false
		}
		for index, level := range summaryCategoryLevels {
			code := packedString(trimmed, level.code(row))
			labelName := packedString(trimmed, level.name(row))
			facets[index][summaryCategoryLabel(code, labelName)] = struct{}{}
			if !visible {
				continue
			}
			groupName := labelName
			if groupName == "" {
				groupName = "未分類"
			}
			id := code
			if id == "" {
				id = groupName
			}
			current := grouped[index][id]
			if current == nil {
				current = &SalesAnalysisCategoryGroup{ID: id, Code: code, Name: groupName}
				grouped[index][id] = current
			}
			current.Amount += row.Ns
			current.Quantity += row.Nq
		}
		if !visible {
			continue
		}
		code := packedString(trimmed, row.Ac)
		trimmedName := packedString(trimmed, row.An)
		id := code
		if id == "" {
			id = trimmedName
		}
		if id == "" {
			continue
		}
		current := byID[id]
		if current == nil {
			current = &SalesAnalysisRankedItem{
				ID: id, Code: code, Name: trimmedName,
				Brand: packedString(dict, row.Br), Category2Code: packedString(dict, row.K2),
				Category3Code: packedString(dict, row.K3), Category4Code: packedString(dict, row.K4),
			}
			byID[id] = current
		}
		current.Amount += row.Ns
		current.Quantity += row.Nq
	}
	ranked := make([]SalesAnalysisRankedItem, 0, len(byID))
	for _, item := range byID {
		ranked = append(ranked, *item)
	}
	period.TopAmount = topRankedSummary(ranked, true)
	period.TopQuantity = topRankedSummary(ranked, false)
	period.FacetOptions = make(map[string][]string, len(summaryCategoryLevels))
	period.CategoryGroups = make(map[string][]SalesAnalysisCategoryGroup, len(summaryCategoryLevels))
	for index, level := range summaryCategoryLevels {
		labels := make([]string, 0, len(facets[index]))
		for label := range facets[index] {
			labels = append(labels, label)
		}
		sort.Strings(labels)
		period.FacetOptions[level.key] = labels
		groups := make([]SalesAnalysisCategoryGroup, 0, len(grouped[index]))
		for _, group := range grouped[index] {
			groups = append(groups, *group)
		}
		sort.Slice(groups, func(left, right int) bool {
			return rankedGreater(groups[left].Amount, groups[right].Amount, groups[left].ID, groups[right].ID)
		})
		period.CategoryGroups[level.key] = groups
	}
}

func topRankedSummary(items []SalesAnalysisRankedItem, byAmount bool) []SalesAnalysisRankedItem {
	ranked := make([]SalesAnalysisRankedItem, len(items))
	copy(ranked, items)
	sort.Slice(ranked, func(i, j int) bool {
		if byAmount {
			return rankedGreater(ranked[i].Amount, ranked[j].Amount, ranked[i].ID, ranked[j].ID)
		}
		return rankedGreater(ranked[i].Quantity, ranked[j].Quantity, ranked[i].ID, ranked[j].ID)
	})
	if len(ranked) > reportTopProducts {
		ranked = ranked[:reportTopProducts]
	}
	return ranked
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
