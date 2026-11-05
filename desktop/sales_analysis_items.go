package desktop

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"runtime/debug"
	"sort"
	"strings"
	"time"

	"github.com/Miku0139oao/rta-sales-client-go/internal/analysiscore"
)

// Compact wire form for GetSalesAnalysisItems. Object rows repeat 19 JSON keys
// per article; one store already exceeds 700KiB. Arrays keep the same numbers.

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

// ErrSalesAnalysisExpired identifies missing report data for actionable recovery.
var ErrSalesAnalysisExpired = errors.New("sales analysis result is no longer available")

// GetSalesAnalysisItems returns one period's article rows from the last
// analysis kept in this process. RunSalesAnalysis omits those rows so the
// Wails/WebView2 bridge does not marshal a multi-store dump in one call.
func (a *App) GetSalesAnalysisItems(request SalesAnalysisItemsRequest) (SalesAnalysisPackedItems, error) {
	releaseAdmission, admissionErr := a.admitWork()
	if admissionErr != nil {
		return SalesAnalysisPackedItems{}, admissionErr
	}
	defer releaseAdmission()
	operationID := strings.TrimSpace(request.OperationID)
	periodKey := strings.TrimSpace(request.PeriodKey)
	if operationID == "" || periodKey == "" {
		return SalesAnalysisPackedItems{}, errors.New("operationId and periodKey are required")
	}
	a.salesResultMu.Lock()
	defer a.salesResultMu.Unlock()
	if a.salesResult == nil || a.salesResult.OperationID != operationID {
		return SalesAnalysisPackedItems{}, ErrSalesAnalysisExpired
	}
	packed, ok := a.salesPacked[periodKey]
	if !ok {
		return SalesAnalysisPackedItems{}, fmt.Errorf("period %q was not found", periodKey)
	}
	storeID := strings.TrimSpace(request.StoreID)
	if storeID == "" {
		return packed, nil
	}
	return filterPackedItemsByStore(packed, periodStores(a.salesResult, periodKey), storeID), nil
}

// GetSalesAnalysisReportGlyphs returns the unique characters needed to subset
// the report font without sending article rows to the webview.
func (a *App) GetSalesAnalysisReportGlyphs(request OperationRequest) (string, error) {
	releaseAdmission, admissionErr := a.admitWork()
	if admissionErr != nil {
		return "", admissionErr
	}
	defer releaseAdmission()
	operationID := strings.TrimSpace(request.OperationID)
	catalog := a.listedManCodeGroups()
	a.salesResultMu.Lock()
	defer a.salesResultMu.Unlock()
	if a.salesResult == nil || (operationID != "" && a.salesResult.OperationID != operationID) {
		return "", ErrSalesAnalysisExpired
	}
	seen := make(map[rune]struct{}, 512)
	add := func(value string) {
		for _, character := range value {
			if character != 0 {
				seen[character] = struct{}{}
			}
		}
	}
	add(a.salesResult.From)
	add(a.salesResult.To)
	for _, store := range a.salesResult.Stores {
		add(store.BusinessID)
		add(store.Label)
	}
	for _, period := range a.salesResult.Periods {
		add(period.Key)
		add(period.Label)
		add(period.From)
		add(period.To)
		for _, store := range period.Stores {
			add(store.BusinessID)
			add(store.Label)
		}
	}
	for _, week := range a.salesResult.Weeks {
		add(week.From)
		add(week.To)
		for _, store := range week.Stores {
			add(store.BusinessID)
			add(store.Label)
		}
	}
	for _, packed := range a.salesPacked {
		for _, value := range packed.Dict {
			add(value)
		}
	}
	for _, group := range catalog {
		add(group.Name)
	}
	var builder strings.Builder
	builder.Grow(len(seen))
	for character := range seen {
		builder.WriteRune(character)
	}
	return builder.String(), nil
}

func (a *App) rememberSalesAnalysis(result SalesAnalysisResult, packed map[string]SalesAnalysisPackedItems) SalesAnalysisResult {
	return a.rememberSalesAnalysisFor("", result, packed)
}

func (a *App) rememberSalesAnalysisFor(profileID string, result SalesAnalysisResult, packed map[string]SalesAnalysisPackedItems) SalesAnalysisResult {
	if packed == nil {
		packed = make(map[string]SalesAnalysisPackedItems, len(result.Periods))
		for _, period := range result.Periods {
			packed[period.Key] = packSalesAnalysisItems(period)
		}
	}
	enrichPeriodSummaries(&result, packed)
	slim := slimSalesAnalysis(result)
	a.salesResultMu.Lock()
	a.salesResult = &slim
	a.salesPacked = packed
	a.salesProfileID = strings.TrimSpace(profileID)
	a.salesSavedAt = time.Now()
	a.salesResultMu.Unlock()
	a.persistSalesReport()
	go debug.FreeOSMemory()
	return slim
}

// ClearSalesAnalysis drops the last analysis cache after the user leaves the
// result screen. Packed rows stay available until this is called so PDF export
// can still reload every period.
func (a *App) ClearSalesAnalysis(request OperationRequest) error {
	releaseAdmission, admissionErr := a.admitWork()
	if admissionErr != nil {
		return admissionErr
	}
	defer releaseAdmission()
	operationID := strings.TrimSpace(request.OperationID)
	_ = a.CancelSalesAnalysis(OperationRequest{OperationID: operationID})
	a.salesResultMu.Lock()
	cleared := false
	if a.salesResult != nil && (operationID == "" || a.salesResult.OperationID == operationID) {
		a.salesResult = nil
		a.salesPacked = nil
		a.salesProfileID = ""
		a.salesSavedAt = time.Time{}
		cleared = true
	}
	var committed <-chan error
	if (cleared || operationID == "") && a.reportCache != nil {
		committed = a.reportCache.enqueueClearSalesReport()
	}
	a.salesResultMu.Unlock()
	if committed != nil {
		if err := <-committed; err != nil {
			return err
		}
	}
	go debug.FreeOSMemory()
	return nil
}

func slimSalesAnalysis(full SalesAnalysisResult) SalesAnalysisResult {
	// Delegate so desktop and browser can never drift on the slim wire shape.
	return analysiscore.Slim(full)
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
	return analysiscore.FilterItems(packed, stores, storeID)
}
func packSalesAnalysisItems(period SalesAnalysisPeriodResult) SalesAnalysisPackedItems {
	return analysiscore.PackPeriod(period)
}
func unpackSalesAnalysisItems(batch SalesAnalysisPackedItems, stores []SalesAnalysisStoreSummary) []SalesAnalysisItem {
	return analysiscore.UnpackItems(batch, stores)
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

type packedStringDict struct {
	list []string
	idx  map[string]int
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
