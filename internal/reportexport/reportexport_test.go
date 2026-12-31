package reportexport

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/Miku0139oao/rta-sales-client-go/internal/analysiscore"
)

func TestBuildMonthComparisonPeriodsAlignedAndCompleted(t *testing.T) {
	// Mid-month (in progress): first four periods align to day 16, lastYearNext stays full month.
	now := time.Date(2026, time.August, 16, 10, 0, 0, 0, time.Local)
	periods := BuildMonthComparisonPeriods(2026, time.August, now)
	if len(periods) != 5 {
		t.Fatalf("expected 5 periods, got %d", len(periods))
	}
	want := [][2]string{
		{"2026-08-01", "2026-08-16"},
		{"2026-07-01", "2026-07-16"},
		{"2026-06-01", "2026-06-16"},
		{"2025-08-01", "2025-08-16"},
		{"2025-09-01", "2025-09-30"},
	}
	for i, p := range periods {
		if p.From != want[i][0] || p.To != want[i][1] {
			t.Errorf("period[%d] (%s): got %s~%s, want %s~%s", i, p.Key, p.From, p.To, want[i][0], want[i][1])
		}
	}

	// Past month: full months.
	past := BuildMonthComparisonPeriods(2026, time.May, now)
	if past[0].To != "2026-05-31" || past[1].To != "2026-04-30" {
		t.Errorf("expected full months for past comparison, got %s, %s", past[0].To, past[1].To)
	}
}

func TestBriefingsAndWorkbookExport(t *testing.T) {
	tx := 120.0
	res := &analysiscore.SalesAnalysisResult{
		OperationID:      "op-1",
		From:             "2026-08-01",
		To:               "2026-08-16",
		Complete:         true,
		SelectedStores:   2,
		SuccessfulStores: 2,
		Totals: analysiscore.SalesAnalysisTotals{
			SaleAmount:       10500,
			ReturnAmount:     500,
			NetSalesAmount:   10000,
			NetQuantity:      250,
			TransactionCount: &tx,
		},
		Stores: []analysiscore.SalesAnalysisStoreSummary{
			{BusinessID: "S01", Label: "台北店", Totals: analysiscore.SalesAnalysisTotals{NetSalesAmount: 6000, SaleAmount: 6200, ReturnAmount: 200, NetQuantity: 150}},
			{BusinessID: "S02", Label: "台中店", Totals: analysiscore.SalesAnalysisTotals{NetSalesAmount: 4000, SaleAmount: 4300, ReturnAmount: 300, NetQuantity: 100}},
		},
		Periods: []analysiscore.SalesAnalysisPeriodResult{
			{Key: "current", Label: "本期", From: "2026-08-01", To: "2026-08-16", SuccessfulStores: 2, Totals: analysiscore.SalesAnalysisTotals{NetSalesAmount: 10000}},
		},
	}
	memo := &analysiscore.SalesAnalysisReportMemo{
		Periods: []analysiscore.SalesAnalysisPeriodMemo{
			{
				Key: "current",
				AmountGroups: []analysiscore.SalesAnalysisCategoryGroup{
					{Code: "C1", Name: "飲料", Amount: 7000, Quantity: 180},
					{Code: "C2", Name: "零食", Amount: 3000, Quantity: 70},
				},
				TopAmount: []analysiscore.SalesAnalysisRankedItem{
					{Code: "A001", Name: "紅茶", Brand: "RTA", Amount: 4000, Quantity: 100},
				},
			},
		},
	}

	md := BuildMarkdownBriefing(res, BriefingOptions{Memo: memo})
	for _, want := range []string{"# RTA 銷售分析摘要", "10000.00", "台北店", "飲料", "70.0%", "紅茶"} {
		if !strings.Contains(md, want) {
			t.Errorf("markdown missing %q:\n%s", want, md)
		}
	}

	rawJSON, err := BuildJSONBriefing(res, BriefingOptions{Memo: memo})
	if err != nil {
		t.Fatalf("BuildJSONBriefing: %v", err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(rawJSON, &decoded); err != nil {
		t.Fatalf("unmarshal json briefing: %v", err)
	}

	wbReq := BuildAnalysisWorkbookRequest("report.xlsx", res, memo)
	bytes, err := analysiscore.BuildWorkbook(wbReq)
	if err != nil {
		t.Fatalf("analysiscore.BuildWorkbook: %v", err)
	}
	if len(bytes) < 500 || string(bytes[:2]) != "PK" {
		t.Fatalf("expected valid xlsx zip payload, got %d bytes", len(bytes))
	}
}

func TestUnpackAndFilterItems(t *testing.T) {
	stores := []analysiscore.SalesAnalysisStoreSummary{
		{BusinessID: "S01", Label: "台北店"},
		{BusinessID: "S02", Label: "高雄店"},
	}
	packed := analysiscore.SalesAnalysisPackedItems{
		PeriodKey: "current",
		Dict:      []string{"", "A001", "綠茶", "BrandX", "飲料", "A002", "免費贈品", "A003", "印花貼紙"},
		Rows: []analysiscore.SalesAnalysisPackedRow{
			{S: 0, Ac: 1, An: 2, Br: 3, C1: 4, Nq: 10, Ns: 500},
			{S: 1, Ac: 5, An: 6, Br: 3, C1: 4, Nq: 5, Ns: 0},
			{S: 0, Ac: 7, An: 8, Br: 3, C1: 4, Nq: 2, Ns: 20},
		},
	}

	page := UnpackAndFilterItems(packed, stores, ItemFilter{
		ExcludeZeroGifts: true,
		ExcludeStamps:    true,
		SortBy:           "amount",
		Descending:       true,
	})
	if page.Total != 1 || page.Items[0].ArticleCode != "A001" || page.Items[0].StoreLabel != "台北店" {
		t.Fatalf("unexpected filtered page: %+v", page)
	}

	searchPage := UnpackAndFilterItems(packed, stores, ItemFilter{Search: "高雄"})
	if searchPage.Total != 1 || searchPage.Items[0].ArticleCode != "A002" {
		t.Fatalf("unexpected search page: %+v", searchPage)
	}
}
