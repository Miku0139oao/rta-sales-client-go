package desktop

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"runtime/debug"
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

// GetSalesAnalysisArticleNames returns code→name pairs for every article in the
// last analysis by scanning packed rows without unpacking full item records.
// The native UI uses it to label promoter-group codes while hydrating only the
// periods the visible view needs.
func (a *App) GetSalesAnalysisArticleNames(request OperationRequest) (map[string]string, error) {
	releaseAdmission, admissionErr := a.admitWork()
	if admissionErr != nil {
		return nil, admissionErr
	}
	defer releaseAdmission()
	operationID := strings.TrimSpace(request.OperationID)
	a.salesResultMu.Lock()
	defer a.salesResultMu.Unlock()
	if a.salesResult == nil || (operationID != "" && a.salesResult.OperationID != operationID) {
		return nil, ErrSalesAnalysisExpired
	}
	names := make(map[string]string)
	for _, period := range a.salesResult.Periods {
		packed, ok := a.salesPacked[period.Key]
		if !ok {
			continue
		}
		for _, row := range packed.Rows {
			code := strings.TrimSpace(packedString(packed.Dict, row.Ac))
			name := strings.TrimSpace(packedString(packed.Dict, row.An))
			if code != "" && name != "" {
				names[code] = name
			}
		}
	}
	return names, nil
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
	// Retry inputs belong to one operation; a new result makes the old raw
	// outcomes unreachable, so release them instead of waiting for the next run.
	if a.salesRetry != nil && a.salesRetry.id != slim.OperationID {
		a.salesRetry = nil
	}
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
	// Raw retry outcomes are the largest retained copy; never keep them past
	// the report they could retry.
	if a.salesRetry != nil && (operationID == "" || a.salesRetry.id == operationID) {
		a.salesRetry = nil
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
	analysiscore.Enrich(result, packed)
}

func attachPeriodSummary(period *SalesAnalysisPeriodResult, packed SalesAnalysisPackedItems) {
	analysiscore.AttachPeriodSummary(period, packed)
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
