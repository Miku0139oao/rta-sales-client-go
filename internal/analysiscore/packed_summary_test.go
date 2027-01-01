package analysiscore

import (
	"encoding/json"
	"fmt"
	"math"
	"math/rand"
	"reflect"
	"sort"
	"strings"
	"testing"
)

// referenceAttachPeriodSummary is the previous unpack-based implementation,
// kept here to prove the packed-row fast path produces identical summaries.
func referenceAttachPeriodSummary(period *SalesAnalysisPeriodResult, packed SalesAnalysisPackedItems) {
	items := unpackSalesAnalysisItems(packed, period.Stores)
	if period.ItemCount == 0 {
		period.ItemCount = len(items)
	}
	visible := make([]SalesAnalysisItem, 0, len(items))
	for _, item := range items {
		name := item.ArticleName
		if stampItemPattern.MatchString(name) {
			continue
		}
		if math.Abs(item.NetSalesAmount) <= reportNominalAmount && giftCategoryPattern.MatchString(item.Category2+" "+item.Category3) && !cashCouponPattern.MatchString(name) {
			continue
		}
		visible = append(visible, item)
	}
	period.TopAmount = referenceRankSummary(visible, true, reportTopProducts)
	period.TopQuantity = referenceRankSummary(visible, false, reportTopProducts)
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
	period.FacetOptions = make(map[string][]string, len(levels))
	period.CategoryGroups = make(map[string][]SalesAnalysisCategoryGroup, len(levels))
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
		period.FacetOptions[level.key] = labels

		grouped := map[string]*SalesAnalysisCategoryGroup{}
		for _, item := range visible {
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
		period.CategoryGroups[level.key] = groups
	}
}

func referenceRankSummary(items []SalesAnalysisItem, byAmount bool, limit int) []SalesAnalysisRankedItem {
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

func TestAttachPeriodSummaryMatchesUnpackedReference(t *testing.T) {
	random := rand.New(rand.NewSource(42))
	stores := []SalesAnalysisStoreSummary{{BusinessID: "S1", Label: "Store 1"}, {BusinessID: "S2", Label: "Store 2"}}
	names := []string{"Apple Juice", "印花換購袋", "FREE GIFT 杯", "GIFT 貼紙", "現金優惠券", "  White Space Item  ", "未命名商品", ""}
	categories := []string{"", "飲品", " 零食 ", "GIFT", "贈品 禮物", "印花"}
	codes := []string{"", "A1", "A2", " B3 ", "C-4"}
	for round := 0; round < 5; round++ {
		period := SalesAnalysisPeriodResult{Key: fmt.Sprintf("p%d", round), Stores: stores}
		items := make([]SalesAnalysisItem, 0, 700)
		for i := 0; i < 700; i++ {
			name := names[random.Intn(len(names))]
			if random.Intn(3) == 0 {
				name = fmt.Sprintf("Item %d", random.Intn(260))
			}
			code := codes[random.Intn(len(codes))]
			if random.Intn(2) == 0 {
				code = fmt.Sprintf("SKU-%03d", random.Intn(280))
			}
			amount := float64(random.Intn(200)) - 30
			if random.Intn(5) == 0 {
				amount = 0.01
			}
			item := SalesAnalysisItem{
				ArticleCode: code, ArticleName: name,
				BrandName: []string{"", "BrandX", " BrandY "}[random.Intn(3)],
				Category1: categories[random.Intn(len(categories))], Category1Code: codes[random.Intn(len(codes))],
				Category2: categories[random.Intn(len(categories))], Category2Code: codes[random.Intn(len(codes))],
				Category3: categories[random.Intn(len(categories))], Category3Code: codes[random.Intn(len(codes))],
				Category4: categories[random.Intn(len(categories))], Category4Code: codes[random.Intn(len(codes))],
				Category5: categories[random.Intn(len(categories))], Category5Code: codes[random.Intn(len(codes))],
				NetSalesAmount: amount, NetQuantity: float64(random.Intn(9) - 2),
			}
			items = append(items, item)
		}
		packed := packSalesAnalysisItems(SalesAnalysisPeriodResult{Key: period.Key, Stores: stores, Items: items})

		want := period
		referenceAttachPeriodSummary(&want, packed)
		got := period
		attachPeriodSummary(&got, packed)
		if !reflect.DeepEqual(got, want) {
			for index := range got.FacetOptions {
				if !reflect.DeepEqual(got.FacetOptions[index], want.FacetOptions[index]) {
					t.Fatalf("round %d facet %s mismatch:\n got %v\nwant %v", round, index, got.FacetOptions[index], want.FacetOptions[index])
				}
			}
			for index := range got.CategoryGroups {
				if !reflect.DeepEqual(got.CategoryGroups[index], want.CategoryGroups[index]) {
					t.Fatalf("round %d category %s mismatch:\n got %v\nwant %v", round, index, got.CategoryGroups[index], want.CategoryGroups[index])
				}
			}
			t.Fatalf("round %d summary mismatch: topAmount=%v/%v topQuantity=%v/%v itemCount=%d/%d",
				round, len(got.TopAmount), len(want.TopAmount), len(got.TopQuantity), len(want.TopQuantity), got.ItemCount, want.ItemCount)
		}
	}
}

func TestPackedItemsMarshalJSONMatchesReference(t *testing.T) {
	compact := func(row SalesAnalysisPackedRow) []float64 {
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
	packed := SalesAnalysisPackedItems{
		PeriodKey: "current",
		Dict:      []string{"", "A1", "商品 <&> \"quoted\"", "line\nbreak", "tab\there"},
		Rows: []SalesAnalysisPackedRow{
			{S: 0, Ac: 1, An: 2},
			{S: 0, Ac: 1, An: 3, Br: 4, C1: 5, K1: 1, T: 12, Sq: 3.5, Sa: 1234.5678, Ns: -0.0000001},
			{S: 1, Ac: 1, An: 2, Ns: 1e21, Nq: 1e-6, Ra: -0, Rt: 0.1 + 0.2},
			{S: 0, Ac: 0, An: 0, T: 0, Ns: 100},
		},
	}
	got, err := json.Marshal(packed)
	if err != nil {
		t.Fatalf("marshal packed: %v", err)
	}
	type wire struct {
		K string            `json:"k"`
		D []string          `json:"d"`
		R []json.RawMessage `json:"r"`
	}
	ref := wire{K: packed.PeriodKey, D: packed.Dict}
	for _, row := range packed.Rows {
		raw, err := json.Marshal(compact(row))
		if err != nil {
			t.Fatalf("marshal reference row: %v", err)
		}
		ref.R = append(ref.R, raw)
	}
	want, err := json.Marshal(ref)
	if err != nil {
		t.Fatalf("marshal reference: %v", err)
	}
	var gotValue, wantValue any
	if err := json.Unmarshal(got, &gotValue); err != nil {
		t.Fatalf("decode fast output: %v\n%s", err, got)
	}
	if err := json.Unmarshal(want, &wantValue); err != nil {
		t.Fatalf("decode reference: %v", err)
	}
	if !reflect.DeepEqual(gotValue, wantValue) {
		t.Fatalf("wire mismatch:\n got %s\nwant %s", got, want)
	}
	var decoded SalesAnalysisPackedItems
	if err := json.Unmarshal(got, &decoded); err != nil {
		t.Fatalf("roundtrip decode: %v", err)
	}
	if !reflect.DeepEqual(decoded.PeriodKey, packed.PeriodKey) || !reflect.DeepEqual(decoded.Dict, packed.Dict) || !reflect.DeepEqual(decoded.Rows, packed.Rows) {
		t.Fatalf("roundtrip mismatch:\n got %+v\nwant %+v", decoded, packed)
	}
	empty, err := json.Marshal(SalesAnalysisPackedItems{})
	if err != nil || string(empty) != `{"k":"","d":[],"r":[]}` {
		t.Fatalf("empty packed = %q, %v", empty, err)
	}
}

func TestPackedItemsWriteJSONMatchesMarshalJSON(t *testing.T) {
	rows := make([]SalesAnalysisPackedRow, 0, 600)
	for index := 0; index < 600; index++ {
		rows = append(rows, SalesAnalysisPackedRow{
			S: index % 4, Ac: index % 17, An: index % 23, Br: index % 5,
			T: float64(index), Sq: float64(index) * 1.5, Ns: float64(index) * 12.25,
		})
	}
	packed := SalesAnalysisPackedItems{PeriodKey: "current", Dict: []string{"", "A", "B", "C"}, Rows: rows}
	want, err := packed.MarshalJSON()
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var buffer strings.Builder
	if err := packed.WriteJSON(&buffer); err != nil {
		t.Fatalf("write: %v", err)
	}
	if buffer.String() != string(want) {
		t.Fatalf("WriteJSON output differs from MarshalJSON (%d vs %d bytes)", buffer.Len(), len(want))
	}
}
