package pdfreport

import (
	"bytes"
	"compress/zlib"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/Miku0139oao/rta-sales-client-go/internal/analysiscore"
)

func sampleReportResult() *analysiscore.SalesAnalysisResult {
	tx := 1250.0
	txPrev := 1180.0
	txYoY := 1100.0
	trend := 1418000.0
	trendPrev := 1280000.0
	trendYoY := 1195000.0
	return &analysiscore.SalesAnalysisResult{
		OperationID:      "op-pdf-test",
		From:             "2026-08-01",
		To:               "2026-08-31",
		Complete:         true,
		SelectedStores:   3,
		SuccessfulStores: 3,
		Totals: analysiscore.SalesAnalysisTotals{
			SaleQuantity:        13000,
			SaleAmount:          1450000,
			ReturnQuantity:      520,
			ReturnAmount:        32000,
			NetQuantity:         12480,
			NetSalesAmount:      1418000,
			TransactionCount:    &tx,
			TrendNetSalesAmount: &trend,
		},
		Stores: []analysiscore.SalesAnalysisStoreSummary{
			{BusinessID: "107", Label: "灣仔 (WC)", Totals: analysiscore.SalesAnalysisTotals{NetSalesAmount: 620000, NetQuantity: 5400, TransactionCount: &tx, TrendNetSalesAmount: &trend}},
			{BusinessID: "108", Label: "荃灣 (TA)", Totals: analysiscore.SalesAnalysisTotals{NetSalesAmount: 480000, NetQuantity: 4200, TransactionCount: &txPrev, TrendNetSalesAmount: &trendPrev}},
			{BusinessID: "201", Label: "尖沙咀 (NT)", Totals: analysiscore.SalesAnalysisTotals{NetSalesAmount: 318000, NetQuantity: 2880, TransactionCount: &txYoY, TrendNetSalesAmount: &trendYoY}},
		},
		Periods: []analysiscore.SalesAnalysisPeriodResult{
			{
				Key: "current", Label: "本期", From: "2026-08-01", To: "2026-08-31", Complete: true,
				Totals: analysiscore.SalesAnalysisTotals{NetSalesAmount: 1418000, NetQuantity: 12480, TransactionCount: &tx, TrendNetSalesAmount: &trend},
				Stores: []analysiscore.SalesAnalysisStoreSummary{
					{BusinessID: "107", Label: "灣仔 (WC)", Totals: analysiscore.SalesAnalysisTotals{NetSalesAmount: 620000, NetQuantity: 5400, TransactionCount: &tx, TrendNetSalesAmount: &trend}},
					{BusinessID: "108", Label: "荃灣 (TA)", Totals: analysiscore.SalesAnalysisTotals{NetSalesAmount: 480000, NetQuantity: 4200, TransactionCount: &txPrev, TrendNetSalesAmount: &trendPrev}},
					{BusinessID: "201", Label: "尖沙咀 (NT)", Totals: analysiscore.SalesAnalysisTotals{NetSalesAmount: 318000, NetQuantity: 2880, TransactionCount: &txYoY, TrendNetSalesAmount: &trendYoY}},
				},
			},
			{
				Key: "previous", Label: "上期", From: "2026-07-01", To: "2026-07-31", Complete: true,
				Totals: analysiscore.SalesAnalysisTotals{NetSalesAmount: 1280000, NetQuantity: 11200, TransactionCount: &txPrev, TrendNetSalesAmount: &trendPrev},
				Stores: []analysiscore.SalesAnalysisStoreSummary{
					{BusinessID: "107", Label: "灣仔 (WC)", Totals: analysiscore.SalesAnalysisTotals{NetSalesAmount: 550000, NetQuantity: 4800}},
					{BusinessID: "108", Label: "荃灣 (TA)", Totals: analysiscore.SalesAnalysisTotals{NetSalesAmount: 430000, NetQuantity: 3800}},
					{BusinessID: "201", Label: "尖沙咀 (NT)", Totals: analysiscore.SalesAnalysisTotals{NetSalesAmount: 300000, NetQuantity: 2600}},
				},
			},
			{
				Key: "previous2", Label: "前期", From: "2026-06-01", To: "2026-06-30", Complete: true,
				Totals: analysiscore.SalesAnalysisTotals{NetSalesAmount: 1210000, NetQuantity: 10500},
			},
			{
				Key: "yearAgo", Label: "去年同期", From: "2025-08-01", To: "2025-08-31", Complete: true,
				Totals: analysiscore.SalesAnalysisTotals{NetSalesAmount: 1195000, NetQuantity: 10200, TransactionCount: &txYoY, TrendNetSalesAmount: &trendYoY},
			},
			{
				Key: "yearAgoNext", Label: "去年下月", From: "2025-09-01", To: "2025-09-30", Complete: true,
				Totals: analysiscore.SalesAnalysisTotals{NetSalesAmount: 1320000, NetQuantity: 11000},
			},
		},
		Weeks: []analysiscore.SalesAnalysisWeek{
			{
				From: "2026-08-10", To: "2026-08-16",
				Stores: []analysiscore.SalesAnalysisWeekStore{
					{BusinessID: "107", Label: "灣仔 (WC)", SalesTW: 180000, SalesLW: 160000, WeekdaySalesTW: 110000, WeekdaySalesLW: 100000, WeekendSalesTW: 70000, WeekendSalesLW: 60000, CustomersTW: 400, CustomersLW: 380},
					{BusinessID: "201", Label: "尖沙咀 (NT)", SalesTW: 120000, SalesLW: 115000, WeekdaySalesTW: 70000, WeekdaySalesLW: 68000, WeekendSalesTW: 50000, WeekendSalesLW: 47000, CustomersTW: 260, CustomersLW: 250},
				},
			},
		},
	}
}

func sampleMemo(count int) *analysiscore.SalesAnalysisReportMemo {
	items := make([]analysiscore.SalesAnalysisRankedItem, count)
	for i := range count {
		items[i] = analysiscore.SalesAnalysisRankedItem{
			ID:       fmt.Sprintf("%07d", 1000001+i),
			Code:     fmt.Sprintf("%07d", 1000001+i),
			Name:     fmt.Sprintf("維他命C精華液 第%d款 Vitamin C", i+1),
			Brand:    "RTA Health",
			Amount:   float64((count - i) * 12500),
			Quantity: float64((count - i) * 42),
		}
	}
	groups := make([]analysiscore.SalesAnalysisCategoryGroup, 0, 7)
	for g := range 7 {
		groups = append(groups, analysiscore.SalesAnalysisCategoryGroup{
			ID:       fmt.Sprintf("A0%d", g+1),
			Code:     fmt.Sprintf("A0%d", g+1),
			Name:     fmt.Sprintf("保健分類%d", g+1),
			Amount:   float64((7 - g) * 90000),
			Quantity: float64((7 - g) * 400),
			Items:    items,
		})
	}
	curT := analysiscore.SalesAnalysisTotals{NetSalesAmount: 1418000, NetQuantity: 12480}
	prevT := analysiscore.SalesAnalysisTotals{NetSalesAmount: 1280000, NetQuantity: 11200}
	yoyT := analysiscore.SalesAnalysisTotals{NetSalesAmount: 1195000, NetQuantity: 10200}
	ynT := analysiscore.SalesAnalysisTotals{NetSalesAmount: 1320000, NetQuantity: 11000}
	return &analysiscore.SalesAnalysisReportMemo{
		Periods: []analysiscore.SalesAnalysisPeriodMemo{
			{Key: "current", Totals: &curT, TopAmount: items, TopQuantity: items, AmountGroups: groups, QuantityGroups: groups},
			{Key: "previous", Totals: &prevT, QuantityGroups: groups},
			{Key: "previous2", Totals: &prevT, QuantityGroups: groups},
			{Key: "yearAgo", Totals: &yoyT, AmountGroups: groups},
			{
				Key: "yearAgoNext", Totals: &ynT, AmountGroups: groups,
				FocusGroups: []analysiscore.SalesAnalysisFocusGroup{
					{
						ID: "health", Prefix: "A01",
						Sales:    []analysiscore.SalesAnalysisFocusProduct{{ID: "1000001", Code: "1000001", Name: "魚油軟膠囊", Amount: 85000, Quantity: 300}},
						Quantity: []analysiscore.SalesAnalysisFocusProduct{{ID: "1000002", Code: "1000002", Name: "益生菌粉", Amount: 42000, Quantity: 520}},
					},
					{ID: "skin", Prefix: "A02", Sales: []analysiscore.SalesAnalysisFocusProduct{{ID: "2000001", Code: "2000001", Name: "保濕面膜", Amount: 61000, Quantity: 480}}},
				},
			},
		},
	}
}

func inflateStreamAfter(t *testing.T, pdf []byte, objHeader string) []byte {
	t.Helper()
	idx := bytes.Index(pdf, []byte(objHeader))
	if idx < 0 {
		t.Fatalf("missing object %q", objHeader)
	}
	sub := pdf[idx:]
	start := bytes.Index(sub, []byte("stream\n"))
	end := bytes.Index(sub, []byte("\nendstream"))
	if start < 0 || end < 0 || end <= start+7 {
		t.Fatalf("invalid stream bounds for %q", objHeader)
	}
	zr, err := zlib.NewReader(bytes.NewReader(sub[start+7 : end]))
	if err != nil {
		t.Fatalf("zlib reader for %q: %v", objHeader, err)
	}
	defer zr.Close()
	data, err := io.ReadAll(zr)
	if err != nil {
		t.Fatalf("inflate %q: %v", objHeader, err)
	}
	return data
}

func TestParseEmbeddedNotoSansTC(t *testing.T) {
	f, err := loadDefaultFont()
	if err != nil {
		t.Fatalf("loadDefaultFont: %v", err)
	}
	if f.unitsPerEm == 0 || f.numGlyphs < 1000 {
		t.Fatalf("unexpected font metrics: upm=%d glyphs=%d", f.unitsPerEm, f.numGlyphs)
	}
	for _, r := range []rune{'A', '0', '$', '香', '港', '銷', '售', '額', '…', '—'} {
		if gid := f.glyphID(r); gid == 0 {
			t.Fatalf("expected non-zero glyph ID for %q (U+%04X)", r, r)
		}
	}
	if w := f.textWidthMM("HK$1,234.56", 10); w <= 0 {
		t.Fatalf("expected positive width, got %v", w)
	}
	if cjkW := f.textWidthMM("銷售摘要", 10); cjkW <= f.textWidthMM("銷", 10) {
		t.Fatalf("expected CJK string width > single glyph width")
	}
}

func TestBuildPDFStructureToUnicodeAndDeterminism(t *testing.T) {
	res := sampleReportResult()
	memo := sampleMemo(20)
	groupMemo := sampleMemo(6)
	in := ReportInput{
		Result:        res,
		StoreID:       AllStoresReportID,
		CategoryLevel: "category2",
		Locale:        "zh-TW",
		RankingLimit:  20,
		BaseMemo:      memo,
		ExtraChapters: []GroupChapter{
			{Scope: GroupScope{GroupID: "g1", GroupName: "主力推廣群組", ItemCodes: []string{"1000001"}}, Memo: groupMemo},
		},
	}

	pdfA, err := BuildPDF(in)
	if err != nil {
		t.Fatalf("BuildPDF zh-TW: %v", err)
	}
	pdfB, err := BuildPDF(in)
	if err != nil {
		t.Fatalf("BuildPDF second run: %v", err)
	}
	if !bytes.Equal(pdfA, pdfB) {
		t.Fatalf("PDF output is not deterministic")
	}
	if !bytes.HasPrefix(pdfA, []byte("%PDF-1.7\n")) {
		t.Fatalf("missing PDF 1.7 header")
	}
	if !bytes.HasSuffix(pdfA, []byte("%%EOF\n")) {
		t.Fatalf("missing %%EOF trailer")
	}

	// Verify required PDF font dictionaries.
	for _, token := range []string{"/Subtype /Type0", "/Subtype /CIDFontType2", "/Encoding /Identity-H", "/CIDToGIDMap /Identity", "/FontFile2 6 0 R", "/ToUnicode 7 0 R", "/Filter /FlateDecode"} {
		if !bytes.Contains(pdfA, []byte(token)) {
			t.Fatalf("PDF missing %q", token)
		}
	}

	// Verify xref byte offsets actually point to matching "N 0 obj".
	xrefIdx := bytes.LastIndex(pdfA, []byte("\nxref\n"))
	if xrefIdx < 0 {
		t.Fatalf("missing xref table")
	}
	lines := strings.Split(string(pdfA[xrefIdx+1:]), "\n")
	if len(lines) < 4 {
		t.Fatalf("truncated xref table")
	}
	parts := strings.Fields(lines[1])
	objCount, _ := strconv.Atoi(parts[1])
	if objCount < 10 {
		t.Fatalf("unexpected xref object count: %d", objCount)
	}
	for i := 1; i < objCount; i++ {
		entry := lines[2+i]
		offStr := strings.Fields(entry)[0]
		off, err := strconv.Atoi(offStr)
		if err != nil || off <= 0 || off >= len(pdfA) {
			t.Fatalf("bad xref offset for obj %d: %q", i, entry)
		}
		wantPrefix := fmt.Sprintf("%d 0 obj\n", i)
		if !bytes.HasPrefix(pdfA[off:], []byte(wantPrefix)) {
			t.Fatalf("xref offset %d for obj %d points to %q, want %q", off, i, string(pdfA[off:min(off+16, len(pdfA))]), wantPrefix)
		}
	}

	// Verify ToUnicode CMap decompresses cleanly and maps key CJK/Latin runes.
	cmap := string(inflateStreamAfter(t, pdfA, "7 0 obj\n"))
	if !strings.Contains(cmap, "begincmap") || !strings.Contains(cmap, "endcmap") {
		t.Fatalf("invalid ToUnicode CMap")
	}
	f, _ := loadDefaultFont()
	for _, r := range []rune{'銷', '售', '摘', '要', 'H', 'K', '$', '1'} {
		gid := f.glyphID(r)
		want := fmt.Sprintf("<%04X> <%04X>", gid, uint16(r))
		if !strings.Contains(cmap, want) {
			t.Fatalf("ToUnicode CMap missing mapping %s for rune %q", want, r)
		}
	}

	// Verify page count > 1 (summary + weekly + store comparison + rankings + focus + category + group summary).
	pagesIdx := bytes.Index(pdfA, []byte("\n2 0 obj\n"))
	pagesObj := string(pdfA[pagesIdx+1 : pagesIdx+400])
	if !strings.Contains(pagesObj, "/Count ") {
		t.Fatalf("missing /Count in Pages object: %s", pagesObj)
	}
	countStr := strings.Split(strings.Split(pagesObj, "/Count ")[1], " ")[0]
	pageCount, _ := strconv.Atoi(strings.TrimSpace(countStr))
	if pageCount < 10 {
		t.Fatalf("expected >= 10 pages for full multi-period report, got %d", pageCount)
	}

	// Verify page 1 content stream inflates and contains text operators.
	p1 := string(inflateStreamAfter(t, pdfA, "\n10 0 obj\n"))
	if !strings.Contains(p1, "BT /F1 ") || !strings.Contains(p1, " Tj ET") {
		t.Fatalf("page 1 missing text operators")
	}

	// Optional sample dump for manual inspection.
	if outDir := os.Getenv("RTA_SAMPLE_PDF_DIR"); outDir != "" {
		if err := os.MkdirAll(outDir, 0o755); err == nil {
			_ = os.WriteFile(filepath.Join(outDir, Filename(AllStoresReportID, res.From, res.To, "")), pdfA, 0o600)
		}
	}
}

func TestBuildPDFEnglishPerStoreGroupScopeAndPartial(t *testing.T) {
	res := sampleReportResult()
	res.Complete = false
	res.Issues = []analysiscore.SalesAnalysisIssue{{PeriodKey: "current", StoreID: "108", Message: "timeout"}}
	memo := sampleMemo(10)

	enPDF, err := BuildPDF(ReportInput{
		Result:        res,
		StoreID:       "107",
		CategoryLevel: "category2",
		Locale:        "en",
		RankingLimit:  16,
		BaseMemo:      memo,
		Scope:         &GroupScope{GroupID: "g1", GroupName: "Hero SKUs", ItemCodes: []string{"1000001"}},
	})
	if err != nil {
		t.Fatalf("BuildPDF en scoped: %v", err)
	}
	if !bytes.HasPrefix(enPDF, []byte("%PDF-1.7\n")) || !bytes.HasSuffix(enPDF, []byte("%%EOF\n")) {
		t.Fatalf("invalid scoped en PDF envelope")
	}
	// Verify ToUnicode contains English "Sales summary" / partial text characters.
	cmap := string(inflateStreamAfter(t, enPDF, "7 0 obj\n"))
	f, _ := loadDefaultFont()
	for _, r := range []rune{'S', 'a', 'l', 'e', 's', 'P', 'g', 'H', 'o'} {
		want := fmt.Sprintf("<%04X> <%04X>", f.glyphID(r), uint16(r))
		if !strings.Contains(cmap, want) {
			t.Fatalf("missing en rune mapping %s (%q)", want, r)
		}
	}
}

func TestLayoutHelpersAndFilename(t *testing.T) {
	if got := Filename(AllStoresReportID, "2026-08-01", "2026-08-31", ""); got != "RTA-Sales-all-20260801-20260831.pdf" {
		t.Fatalf("combined filename = %q", got)
	}
	if got := Filename("107", "2026-08-01", "2026-08-01", "保健群組"); got != "RTA-Sales-107-保健群組-20260801.pdf" {
		t.Fatalf("scoped filename = %q", got)
	}
	if got := CategoryRankingCardsPerPage(16); got != 6 {
		t.Fatalf("cards per page (16) = %d, want 6", got)
	}
	if got := CategoryRankingCardsPerPage(24); got != 3 {
		t.Fatalf("cards per page (24) = %d, want 3", got)
	}
	if r6, r3 := CategoryRankingCardRowLimit(16), CategoryRankingCardRowLimit(24); r6 >= r3 {
		t.Fatalf("expected 6-up row limit (%d) < 3-up row limit (%d)", r6, r3)
	}
	doc, err := newPDFDoc(pageWidth, pageHeight)
	if err != nil {
		t.Fatal(err)
	}
	doc.setFontSize(8)
	wrapped := doc.wrapText("維他命C精華液 超長中文與英文混合商品名稱 Vitamin C Brightening Serum 100ml", 35)
	if len(wrapped) < 2 {
		t.Fatalf("expected wrapped lines >= 2, got %v", wrapped)
	}
	fitted := doc.fitText("這是一段非常非常長需要被截斷的文字", 15)
	if !strings.HasSuffix(fitted, "…") {
		t.Fatalf("expected ellipsis truncation, got %q", fitted)
	}
}
