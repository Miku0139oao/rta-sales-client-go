package nativeui

import (
	"context"
	"fmt"
	"image/png"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/Miku0139oao/rta-sales-client-go/desktop"
	"github.com/Miku0139oao/rta-sales-client-go/internal/analysiscore"
	"github.com/Miku0139oao/rta-sales-client-go/internal/mcpserver"
	"github.com/Miku0139oao/rta-sales-client-go/internal/mcptunnel"
	"github.com/egoist/mygo/ui"
)

func smallTargets(tt *ui.Tester, least float32, labels ...string) []string {
	var small []string
	for _, label := range labels {
		r, ok := tt.Find(label)
		if !ok || r.W < least || r.H < least {
			small = append(small, fmt.Sprintf("%s %.1fx%.1f", label, r.W, r.H))
		}
	}
	return small
}

func TestPaletteAndThemeFadeCoverEveryColor(t *testing.T) {
	// Count ui.Color fields inside palette (including tone structs and [5]ui.Color slices).
	colorType := reflect.TypeFor[ui.Color]()
	var countColors func(reflect.Type) int
	countColors = func(rt reflect.Type) int {
		switch rt.Kind() {
		case reflect.Struct:
			if rt == colorType {
				return 1
			}
			n := 0
			for i := range rt.NumField() {
				n += countColors(rt.Field(i).Type)
			}
			return n
		case reflect.Array:
			return rt.Len() * countColors(rt.Elem())
		default:
			return 0
		}
	}
	wantPalette := countColors(reflect.TypeFor[palette]())
	if got := len(lightPalette.channels()); got != wantPalette {
		t.Fatalf("palette has %d color fields, channels() covers %d", wantPalette, got)
	}
	if fadedPalette(0) != &lightPalette || fadedPalette(1) != &darkPalette {
		t.Fatalf("fadedPalette endpoints must return exact palette pointers")
	}
	if fadedTheme(0) != restThemes[0] || fadedTheme(1) != restThemes[1] {
		t.Fatalf("fadedTheme endpoints must return exact theme pointers")
	}
	wantTheme := countColors(reflect.TypeFor[ui.Theme]())
	if got := len(themeColors(restThemes[0])); got != wantTheme {
		t.Fatalf("ui.Theme has %d color fields, themeColors() covers %d", wantTheme, got)
	}
}

func TestTargetsMeetMinimumHitSizeAndThemeSettles(t *testing.T) {
	ctx := context.Background()
	app, err := desktop.NewHeadlessApp(desktop.HeadlessOptions{
		Root:         t.TempDir(),
		RuntimeLabel: "test-targets",
	})
	if err != nil {
		t.Fatalf("NewHeadlessApp: %v", err)
	}
	desktop.Start(app, ctx)
	defer desktop.Stop(app)

	mcpSrv, err := mcpserver.New(app)
	if err != nil {
		t.Fatalf("mcpserver.New: %v", err)
	}

	st := New(app, Options{
		SystemDarkFn: func() bool { return false },
		MCPServer:    mcpSrv,
	})
	tx := 42.0
	st.analysisResult = &desktop.SalesAnalysisResult{
		OperationID:      "op-test",
		From:             "2026-08-01",
		To:               "2026-08-16",
		Complete:         true,
		SelectedStores:   3,
		SuccessfulStores: 3,
		Totals: analysiscore.SalesAnalysisTotals{
			SaleAmount:       1450000,
			ReturnAmount:     32000,
			NetSalesAmount:   1418000,
			NetQuantity:      12480,
			TransactionCount: &tx,
		},
		Stores: []analysiscore.SalesAnalysisStoreSummary{
			{BusinessID: "S01", Label: "台北信義店", Totals: analysiscore.SalesAnalysisTotals{NetSalesAmount: 620000, SaleAmount: 635000, ReturnAmount: 15000, NetQuantity: 5400, TransactionCount: &tx}},
			{BusinessID: "S02", Label: "台北中山店", Totals: analysiscore.SalesAnalysisTotals{NetSalesAmount: 480000, SaleAmount: 490000, ReturnAmount: 10000, NetQuantity: 4200, TransactionCount: &tx}},
			{BusinessID: "S03", Label: "新北板橋店", Totals: analysiscore.SalesAnalysisTotals{NetSalesAmount: 318000, SaleAmount: 325000, ReturnAmount: 7000, NetQuantity: 2880, TransactionCount: &tx}},
		},
		Periods: []analysiscore.SalesAnalysisPeriodResult{
			{Key: "current", Label: "本期", From: "2026-08-01", To: "2026-08-16", Totals: analysiscore.SalesAnalysisTotals{NetSalesAmount: 1418000}},
			{Key: "previous", Label: "上期", From: "2026-07-01", To: "2026-07-16", Totals: analysiscore.SalesAnalysisTotals{NetSalesAmount: 1280000}},
			{Key: "yoy", Label: "去年同期", From: "2025-08-01", To: "2025-08-16", Totals: analysiscore.SalesAnalysisTotals{NetSalesAmount: 1195000}},
		},
		Weeks: []analysiscore.SalesAnalysisWeek{
			{From: "2026-07-27", To: "2026-08-02", Totals: analysiscore.SalesAnalysisWeekStore{SalesTW: 420000, SalesLW: 380000, WeekdaySalesTW: 260000, WeekendSalesTW: 160000, CustomersTW: 1200, CustomersLW: 1100}},
			{From: "2026-08-03", To: "2026-08-09", Totals: analysiscore.SalesAnalysisWeekStore{SalesTW: 485000, SalesLW: 420000, WeekdaySalesTW: 295000, WeekendSalesTW: 190000, CustomersTW: 1380, CustomersLW: 1200}},
			{From: "2026-08-10", To: "2026-08-16", Totals: analysiscore.SalesAnalysisWeekStore{SalesTW: 513000, SalesLW: 485000, WeekdaySalesTW: 310000, WeekendSalesTW: 203000, CustomersTW: 1460, CustomersLW: 1380}},
		},
	}
	st.analysisMemo = &desktop.SalesAnalysisReportMemo{
		Periods: []analysiscore.SalesAnalysisPeriodMemo{
			{
				TopAmount: []analysiscore.SalesAnalysisRankedItem{
					{Code: "A1001", Name: "經典極簡托特包", Brand: "RTA Basic", Amount: 185000, Quantity: 245},
					{Code: "A1024", Name: "輕量防潑水後背包", Brand: "RTA Urban", Amount: 142000, Quantity: 168},
					{Code: "B2010", Name: "純棉圓領短袖上衣", Brand: "RTA Studio", Amount: 98500, Quantity: 640},
				},
				AmountGroups: []analysiscore.SalesAnalysisCategoryGroup{
					{Code: "01", Name: "包袋配件", Amount: 580000, Quantity: 1250},
					{Code: "02", Name: "男女服飾", Amount: 460000, Quantity: 3820},
					{Code: "03", Name: "鞋履", Amount: 240000, Quantity: 620},
					{Code: "04", Name: "居家生活", Amount: 138000, Quantity: 980},
				},
			},
		},
	}
	st.profiles = []desktop.Profile{
		{ID: "p1", DisplayName: "北區主帳號", Enabled: true, HasCredentials: true},
		{ID: "p2", DisplayName: "中南區備援", Enabled: false, HasCredentials: false},
	}
	st.manGroups = []desktop.ManCodeGroup{
		{ID: "g1", Name: "主力商品", Codes: []string{"A1001", "A1024", "B2010"}},
		{ID: "g2", Name: "季節限定", Codes: []string{"S9001", "S9002"}},
	}
	st.selectManGroup(st.manGroups[0])

	if snapDir := os.Getenv("RTA_UI_SNAP_DIR"); snapDir != "" {
		// Seed complete current/previous/yearAgo periods + hydrated items so visual
		// snapshots exercise KPI delta pills and the three Key Insight cards.
		prevTx := 46.0
		st.analysisResult.Periods = []analysiscore.SalesAnalysisPeriodResult{
			{Key: "current", Label: "本期", From: "2026-12-01", To: "2026-12-31", Complete: true, SuccessfulStores: 3, ItemCount: 3, Totals: analysiscore.SalesAnalysisTotals{SaleAmount: 1450000, ReturnAmount: 32000, ReturnQuantity: 423, NetSalesAmount: 1418000, NetQuantity: 12480, TransactionCount: &tx}},
			{Key: "previous", Label: "上期", From: "2026-11-01", To: "2026-11-30", Complete: true, SuccessfulStores: 3, ItemCount: 3, Totals: analysiscore.SalesAnalysisTotals{SaleAmount: 1591600, ReturnAmount: 43780, ReturnQuantity: 510, NetSalesAmount: 1547820, NetQuantity: 13200, TransactionCount: &prevTx}},
			{Key: "yearAgo", Label: "去年同期", From: "2025-12-01", To: "2025-12-31", Complete: true, SuccessfulStores: 3, ItemCount: 3, Totals: analysiscore.SalesAnalysisTotals{SaleAmount: 1534000, ReturnAmount: 34000, ReturnQuantity: 440, NetSalesAmount: 1500500, NetQuantity: 14085, TransactionCount: &prevTx}},
		}
		st.analysisResult.Stores = []analysiscore.SalesAnalysisStoreSummary{
			{BusinessID: "S01", Label: "台北信義店", Totals: analysiscore.SalesAnalysisTotals{NetSalesAmount: 620000, SaleAmount: 635000, ReturnAmount: 15000, NetQuantity: 5400, TransactionCount: &tx}},
			{BusinessID: "S02", Label: "台北中山店", Totals: analysiscore.SalesAnalysisTotals{NetSalesAmount: 480000, SaleAmount: 490000, ReturnAmount: 10000, NetQuantity: 4200, TransactionCount: &tx}},
			{BusinessID: "S03", Label: "新北板橋店", Totals: analysiscore.SalesAnalysisTotals{NetSalesAmount: 318000, SaleAmount: 325000, ReturnAmount: 7000, NetQuantity: 2880, TransactionCount: &tx}},
		}
		st.analysisResult.Periods[0].Stores = st.analysisResult.Stores
		st.analysisResult.Periods[1].Stores = st.analysisResult.Stores
		st.analysisResult.Periods[2].Stores = st.analysisResult.Stores
		st.analysisPeriodItemsOp = st.analysisResult.OperationID
		st.analysisPeriodItems = packPeriods(map[string][]analysiscore.SalesAnalysisItem{
			"current": {
				{StoreID: "S01", Category1: "保健食品", ArticleCode: "929828", ArticleName: "樂道三七金裝植物膠囊60粒", NetSalesAmount: 1958.32, SaleAmount: 1958.32, NetQuantity: 12},
				{StoreID: "S01", Category1: "營養奶品", ArticleCode: "238741", ArticleName: "瑞一寶關節4D羊奶粉", NetSalesAmount: 75628.53, SaleAmount: 81067.53, ReturnAmount: 5439, ReturnQuantity: 18, NetQuantity: 210},
				{StoreID: "S01", Category1: "包袋配件", ArticleCode: "A1001", ArticleName: "經典極簡托特包", NetSalesAmount: 185000, SaleAmount: 185000, NetQuantity: 245},
			},
			"previous": {
				{StoreID: "S01", Category1: "保健食品", ArticleCode: "929828", ArticleName: "樂道三七金裝植物膠囊60粒", NetSalesAmount: 90228, SaleAmount: 90228, NetQuantity: 180},
				{StoreID: "S01", Category1: "營養奶品", ArticleCode: "238741", ArticleName: "瑞一寶關節4D羊奶粉", NetSalesAmount: 6579.73, SaleAmount: 6579.73, NetQuantity: 22},
				{StoreID: "S01", Category1: "包袋配件", ArticleCode: "A1001", ArticleName: "經典極簡托特包", NetSalesAmount: 162000, SaleAmount: 162000, NetQuantity: 220},
			},
			"yearAgo": {
				{StoreID: "S01", Category1: "保健食品", ArticleCode: "929828", ArticleName: "樂道三七金裝植物膠囊60粒", NetSalesAmount: 42000, SaleAmount: 42000, NetQuantity: 90},
				{StoreID: "S01", Category1: "營養奶品", ArticleCode: "238741", ArticleName: "瑞一寶關節4D羊奶粉", NetSalesAmount: 48000, SaleAmount: 48000, NetQuantity: 120},
				{StoreID: "S01", Category1: "包袋配件", ArticleCode: "A1001", ArticleName: "經典極簡托特包", NetSalesAmount: 150000, SaleAmount: 150000, NetQuantity: 205},
			},
		})
		_ = snapDir
	}

	tt := ui.NewTester(st.View, 1400, 880)
	tt.Advance(time.Second)

	// Verify all primary nav and header controls meet 28x28 minimum hit area,
	// and that Relay is no longer a top-level sidebar item.
	if small := smallTargets(tt, 28,
		"銷售分析", "Excel 填表", "帳號管理", "貨號群組", "設定",
		"更改查詢", "匯出", "更多", "篩選",
	); len(small) > 0 {
		t.Fatalf("targets smaller than 28x28: %v", small)
	}
	if _, found := tt.Find("Relay"); found {
		t.Fatalf("expected Relay to be removed from main sidebar")
	}
	if tt.FramePending() {
		t.Fatalf("expected FramePending=false at rest")
	}

	// Capture optional visual review screenshots when RTA_UI_SNAP_DIR is set.
	snapDir := os.Getenv("RTA_UI_SNAP_DIR")
	saveSnap := func(name string) {
		if snapDir == "" {
			return
		}
		if err := os.MkdirAll(snapDir, 0o755); err != nil {
			t.Fatalf("mkdir snap dir: %v", err)
		}
		f, err := os.Create(filepath.Join(snapDir, name+".png"))
		if err != nil {
			t.Fatalf("create snap: %v", err)
		}
		defer f.Close()
		if err := png.Encode(f, tt.Image()); err != nil {
			t.Fatalf("encode snap: %v", err)
		}
	}

	// Populate richer ItemCodes & MCP Relay data for visual review snapshots.
	if snapDir != "" {
		codes := []string{
			"056051", "069112", "090365", "101709", "108811", "113514",
			"114504", "115840", "116129", "116699", "116707", "116715",
			"116723", "116756", "125336", "135962", "138040", "147348",
			"149641", "449074", "474064", "487801", "490136", "492736",
		}
		st.manGroups = []desktop.ManCodeGroup{
			{ID: "g1", Name: "樂道", Codes: codes},
			{ID: "g2", Name: "維特健靈", Codes: []string{"A1001", "A1024", "B2010"}},
			{ID: "g3", Name: "草姬", Codes: []string{"S9001", "S9002"}},
		}
		st.latestArticleNames = map[string]string{
			"056051": "愛完全 孕之海藻鈣60粒",
			"069112": "愛完全抗敏舒醫學級益生菌元配方",
			"090365": "UML 腎立通 60粒",
			"101709": "愛完全超高效脂微體PQQ 60粒",
			"108811": "樂道大學靈芝孢子油30粒",
			"113514": "樂道斷續樂王站 10片",
			"114504": "樂道日本強心丹100粒",
			"115840": "UML德國強效清膽丸60粒",
			"116129": "虎醫生 皮膚冷凍治療劑 50毫升",
			"116699": "樂道 猴頭虎乳芝化痰散(12包)",
			"116707": "禮福堂銀翹風熱感冒膠囊 24粒",
			"116715": "禮福堂西黃膠囊 60粒",
			"116756": "樂道石斛清熱膏40粒",
			"125336": "愛完全兒童藻油DHA 60粒",
		}
		st.ensureManMaps()
		st.settings.MCPTunnelID = "eypzpthib22bwt44"
		st.settings.MCPTunnelSecret = "yg_4wVdIGSxM4TnsmBwtFwBU71iwrOXG-m9nsZQC540"
		secondID, secondSecret, _ := mcptunnel.GenerateTunnelCredentials()
		st.settings.MCPTunnelSessions = []MCPTunnelSession{
			{ID: st.settings.MCPTunnelID, Secret: st.settings.MCPTunnelSecret, Name: "DESKTOP-H360J9C"},
			{ID: secondID, Secret: secondSecret, Name: "DESKTOP-H360J9C 2"},
		}
		st.mcpRelayMu.Lock()
		st.mcpRelaySessions = buildRelaySessions(st.settings.MCPTunnelSessions)
		st.mcpRelayRunning = true
		for _, sess := range st.mcpRelaySessions {
			sess.running = true
			sess.connected = true
			sess.publicURL = "https://mcp.rtasales.com/mcp"
		}
		st.mcpRelayMu.Unlock()
	}

	saveSnap("01_analysis_overview_light")
	if snapDir != "" {
		saved := st.analysisResult
		st.analysisResult = nil
		tt.Frame()
		tt.Advance(time.Second)
		saveSnap("00_setup_light")
		st.monthPickerOpen, st.monthPickerYear = true, 2026
		st.analysisMode = analysisModeMonth
		tt.Frame()
		tt.Advance(time.Second)
		saveSnap("00b_setup_month_light")
		st.monthPickerOpen = false
		st.analysisResult = saved
		st.analysisQueryOpen = true
		tt.Frame()
		tt.Advance(time.Second)
		saveSnap("01d_query_panel_light")
		st.analysisQueryOpen = false
		tt.Frame()
		_ = tt.Click("篩選")
		tt.Advance(time.Second)
		saveSnap("01e_filter_light")
		st.analysisOpenFacet = 0
		tt.Frame()
		_ = tt.Click("匯出")
		tt.Advance(time.Second)
		saveSnap("01f_export_menu_light")
		tt.Key(0, ui.KeyEscape)
		tt.Advance(time.Second)
	}
	st.analysisTab = 1
	tt.Frame()
	tt.Advance(time.Second)
	saveSnap("01b_analysis_stores_light")
	st.analysisTab = 2
	tt.Frame()
	tt.Advance(time.Second)
	saveSnap("02_analysis_categories_light")
	st.analysisTab = 4
	tt.Frame()
	tt.Advance(time.Second)
	saveSnap("02b_analysis_products_light")
	st.analysisTab = 5
	tt.Frame()
	tt.Advance(time.Second)
	saveSnap("02c_analysis_weekly_light")
	st.analysisTab = 0
	st.openExportOptionsDialog()
	tt.Frame()
	tt.Advance(time.Second)
	saveSnap("03_export_modal_light")
	st.exportModalOpen = false
	st.openProductDetails("238741", "瑞一寶關節4D羊奶粉")
	tt.Frame()
	tt.Advance(time.Second)
	saveSnap("03b_product_modal_light")
	st.productDetailOpen = false
	st.activePage = pageAccounts
	tt.Frame()
	tt.Advance(time.Second)
	saveSnap("04_accounts_light")
	st.activePage = pageItemCodes
	tt.Frame()
	tt.Advance(time.Second)
	saveSnap("05_itemcodes_light")
	st.openManBulkDialog(st.manGroups[0])
	tt.Frame()
	tt.Advance(time.Second)
	saveSnap("05b_itemcodes_bulk_light")
	st.manBulkDialogOpen = false
	st.activePage = pageSettings
	st.settingsTab = settingsTabGeneral
	tt.Frame()
	tt.Advance(time.Second)
	saveSnap("07_settings_general_light")
	st.settingsTab = settingsTabMCP
	tt.Frame()
	tt.Advance(time.Second)
	saveSnap("06_settings_mcp_light")
	st.mcpGuideExpanded = true
	st.mcpAdvancedExpanded = true
	tt.Frame()
	tt.Advance(time.Second)
	saveSnap("06b_settings_mcp_expanded_light")
	st.mcpGuideExpanded = false
	st.mcpAdvancedExpanded = false
	st.settingsTab = settingsTabAdvanced
	tt.Frame()
	tt.Advance(time.Second)
	saveSnap("06c_settings_advanced_light")
	st.activePage = pageExcel
	tt.Frame()
	tt.Advance(time.Second)
	saveSnap("07b_excel_light")

	// Switch to dark theme and verify smooth fade settles completely.
	st.settings.Theme = "dark"
	st.activePage = pageAnalysis
	st.analysisTab = 0
	tt.Frame()
	tt.Advance(time.Second)
	if tt.FramePending() {
		t.Fatalf("expected FramePending=false after dark mode fade")
	}
	saveSnap("08_analysis_overview_dark")
	st.activePage = pageAccounts
	tt.Frame()
	tt.Advance(time.Second)
	saveSnap("09b_accounts_dark")
	st.activePage = pageItemCodes
	tt.Frame()
	tt.Advance(time.Second)
	saveSnap("09c_itemcodes_dark")
	st.activePage = pageExcel
	tt.Frame()
	tt.Advance(time.Second)
	saveSnap("09d_excel_dark")
	st.activePage = pageSettings
	st.settingsTab = settingsTabGeneral
	tt.Frame()
	tt.Advance(time.Second)
	saveSnap("10_settings_general_dark")
	st.settingsTab = settingsTabMCP
	tt.Frame()
	tt.Advance(time.Second)
	saveSnap("11_settings_mcp_dark")
	st.settingsTab = settingsTabAdvanced
	tt.Frame()
	tt.Advance(time.Second)
	saveSnap("11c_settings_advanced_dark")
	st.activePage = pageAnalysis
	st.analysisTab = 0
	st.openProductDetails("238741", "瑞一寶關節4D羊奶粉")
	tt.Frame()
	tt.Advance(time.Second)
	saveSnap("11b_product_modal_dark")
	st.productDetailOpen = false
	tt.Frame()
	tt.Advance(time.Second)
	if snapDir != "" {
		// Every dialog and the busier views, in both themes.
		st.analysisSelected = map[string]bool{"S01": true, "S03": true}
		st.analysisStores = []desktop.SalesAnalysisStore{{BusinessID: "S01", Label: "台北信義店"}, {BusinessID: "S02", Label: "台北中山店"}, {BusinessID: "S03", Label: "新北板橋店"}}
		st.analysisPresets = []AnalysisPreset{
			{ID: "pr1", Name: "北區月報", Pinned: true, PeriodMode: analysisModeMonth, MonthMode: "previous", Month: "2026-08", StoreIDs: []string{"S01", "S02"}, GroupID: "g1"},
			{ID: "pr2", Name: "中秋檔期", PeriodMode: analysisModeRange, MonthMode: "fixed", From: "2026-09-10", To: "2026-09-25", StoreIDs: []string{"S01", "S02", "S03"}},
		}
		hist := func(id, name, from, to string, total float64) desktop.HistoryReport {
			return desktop.HistoryReport{ID: id, Name: name, From: from, To: to, ScopeLabel: "3 間門店", SavedAt: "2026-12-01T09:00:00Z", Scope: "all", Complete: true,
				Totals: analysiscore.SalesAnalysisTotals{NetSalesAmount: total}, Stores: st.analysisResult.Stores}
		}
		st.analysisHistory = []desktop.HistoryReport{hist("h1", "12 月全店", "2026-12-01", "2026-12-31", 1418000), hist("h2", "11 月全店", "2026-11-01", "2026-11-30", 1280000)}
		st.historyLeftID, st.historyRightID = "h1", "h2"
		for _, theme := range []string{"dark", "light"} {
			st.settings.Theme = theme
			shot := func(name string, set func(on bool)) {
				set(true)
				tt.Frame()
				tt.Advance(time.Second)
				saveSnap("20_" + name + "_" + theme)
				set(false)
				tt.Frame()
				tt.Advance(time.Second)
			}
			shot("stores_modal", func(on bool) { st.analysisStoreModal = on })
			shot("presets", func(on bool) {
				st.presetsModalOpen = on
				st.presetAction = map[bool]string{true: "rename"}[on]
				st.presetSelectedID = "pr2"
			})
			shot("history", func(on bool) { st.historyModalOpen = on })
			shot("columns", func(on bool) { st.columnPickerTable = map[bool]string{true: "stores"}[on] })
			shot("insights", func(on bool) { st.analysisInsightsBasis = on })
			if theme == "dark" {
				shot("export", func(on bool) { st.exportModalOpen = on })
				shot("filter", func(on bool) { st.analysisOpenFacet = map[bool]int{true: 1}[on] })
				shot("query", func(on bool) { st.analysisQueryOpen = on })
				shot("bulk", func(on bool) {
					st.activePage = map[bool]string{true: pageItemCodes, false: pageAnalysis}[on]
					st.openManBulkDialog(st.manGroups[0])
					st.manBulkDialogOpen = on
				})
				for i, name := range []string{"overview", "stores", "categories", "focus", "products", "weekly"} {
					shot("tab_"+name, func(on bool) { st.analysisTab = map[bool]int{true: i}[on] })
				}
				saved := st.analysisResult
				shot("setup", func(on bool) {
					st.analysisResult = map[bool]*desktop.SalesAnalysisResult{false: saved}[on]
				})
			}
		}
		st.settings.Theme = "dark"
		tt.Frame()
		tt.Advance(time.Second)
	}

	// Minimum window size smoke check (1024x680) across Excel, Settings/MCP & Analysis pages.
	ttMin := ui.NewTester(st.View, 1024, 680)
	saveMinSnap := func(name string) {
		if snapDir == "" {
			return
		}
		if err := os.MkdirAll(snapDir, 0o755); err != nil {
			t.Fatalf("mkdir snap dir: %v", err)
		}
		f, err := os.Create(filepath.Join(snapDir, name+".png"))
		if err != nil {
			t.Fatalf("create snap: %v", err)
		}
		defer f.Close()
		if err := png.Encode(f, ttMin.Image()); err != nil {
			t.Fatalf("encode snap: %v", err)
		}
	}
	st.activePage = pageExcel
	ttMin.Frame()
	ttMin.Advance(time.Second)
	if ttMin.FramePending() {
		t.Fatalf("expected FramePending=false on Excel page at min size")
	}
	st.activePage = pageAnalysis
	st.analysisTab = 0
	ttMin.Frame()
	ttMin.Advance(time.Second)
	if ttMin.FramePending() {
		t.Fatalf("expected FramePending=false on Analysis page at min size")
	}
	saveMinSnap("12_analysis_min_dark")
	st.analysisQueryOpen = true
	st.analysisMode = analysisModeRange
	ttMin.Frame()
	ttMin.Advance(time.Second)
	saveMinSnap("12b_query_min_dark")
	st.analysisQueryOpen = false
	st.activePage = pageSettings
	st.settingsTab = settingsTabMCP
	ttMin.Frame()
	ttMin.Advance(time.Second)
	saveMinSnap("13_settings_mcp_min_dark")
	st.activePage = pageItemCodes
	ttMin.Frame()
	ttMin.Advance(time.Second)
	saveMinSnap("13b_itemcodes_min_dark")
	st.activePage = pageAnalysis
	st.openProductDetails("238741", "瑞一寶關節4D羊奶粉")
	ttMin.Frame()
	ttMin.Advance(time.Second)
	saveMinSnap("13c_product_min_dark")
	st.productDetailOpen = false
	st.settings.Theme = "light"
	st.activePage = pageAnalysis
	st.analysisTab = 0
	ttMin.Frame()
	ttMin.Advance(time.Second)
	saveMinSnap("14_analysis_min_light")
}

func TestAllNativePagesRenderAndNavigate(t *testing.T) {
	ctx := context.Background()
	app, err := desktop.NewHeadlessApp(desktop.HeadlessOptions{
		Root:         t.TempDir(),
		RuntimeLabel: "test-ui",
	})
	if err != nil {
		t.Fatalf("NewHeadlessApp: %v", err)
	}
	desktop.Start(app, ctx)
	defer desktop.Stop(app)

	st := New(app, Options{SystemDarkFn: func() bool { return false }})
	tx := 42.0
	st.analysisResult = &desktop.SalesAnalysisResult{
		OperationID:      "op-test",
		From:             "2026-08-01",
		To:               "2026-08-16",
		Complete:         true,
		SelectedStores:   1,
		SuccessfulStores: 1,
		Totals: analysiscore.SalesAnalysisTotals{
			SaleAmount:       10000,
			ReturnAmount:     500,
			NetSalesAmount:   9500,
			NetQuantity:      100,
			TransactionCount: &tx,
		},
		Stores: []analysiscore.SalesAnalysisStoreSummary{
			{BusinessID: "S01", Label: "測試店", Totals: analysiscore.SalesAnalysisTotals{NetSalesAmount: 9500, TransactionCount: &tx}},
		},
		Periods: []analysiscore.SalesAnalysisPeriodResult{
			{Key: "current", Label: "本期", From: "2026-08-01", To: "2026-08-16", Totals: analysiscore.SalesAnalysisTotals{NetSalesAmount: 9500}},
			{Key: "previous", Label: "上期", From: "2026-07-01", To: "2026-07-16", Totals: analysiscore.SalesAnalysisTotals{NetSalesAmount: 8800}},
		},
	}

	tt := ui.NewTester(st.View, 1280, 820)

	// Initial page: Sales Analysis.
	if err := tt.Click("Excel 填表"); err != nil {
		t.Fatalf("click Excel nav: %v", err)
	}
	if st.activePage != pageExcel {
		t.Fatalf("expected excel page, got %q", st.activePage)
	}

	if err := tt.Click("帳號管理"); err != nil {
		t.Fatalf("click Accounts nav: %v", err)
	}
	if st.activePage != pageAccounts {
		t.Fatalf("expected accounts page, got %q", st.activePage)
	}

	if err := tt.Click("貨號群組"); err != nil {
		t.Fatalf("click Item Codes nav: %v", err)
	}
	if st.activePage != pageItemCodes {
		t.Fatalf("expected itemcodes page, got %q", st.activePage)
	}

	if _, found := tt.Find("Relay"); found {
		t.Fatalf("expected Relay to be removed from main sidebar")
	}

	if err := tt.Click("設定"); err != nil {
		t.Fatalf("click Settings nav: %v", err)
	}
	if st.activePage != pageSettings {
		t.Fatalf("expected settings page, got %q", st.activePage)
	}

	// Verify Settings sub-tabs contain MCP & Relay and Advanced Relay controls.
	if err := tt.Click("AI 助理"); err != nil {
		t.Fatalf("click MCP & Relay tab: %v", err)
	}
	if st.settingsTab != settingsTabMCP {
		t.Fatalf("expected settingsTabMCP, got %d", st.settingsTab)
	}
	if _, found := tt.Find("啟動連線"); !found {
		t.Fatalf("expected Start button for MCP Relay in Settings > MCP & Relay")
	}
	if err := tt.Click("進階"); err != nil {
		t.Fatalf("click Advanced tab: %v", err)
	}
	if st.settingsTab != settingsTabAdvanced {
		t.Fatalf("expected settingsTabAdvanced, got %d", st.settingsTab)
	}
	if _, found := tt.Find("啟動 Relay"); !found {
		t.Fatalf("expected Start Relay button in Settings > Advanced")
	}

	// Language and theme live in Settings > General.
	if err := tt.Click("一般"); err != nil {
		t.Fatalf("click General tab: %v", err)
	}
	if err := tt.Click("English"); err != nil {
		t.Fatalf("click EN toggle: %v", err)
	}
	if st.settings.Locale != "en" {
		t.Fatalf("expected locale en, got %q", st.settings.Locale)
	}

	// Toggle theme light -> dark.
	if err := tt.Click("Dark"); err != nil {
		t.Fatalf("click Dark toggle: %v", err)
	}
	if st.settings.Theme != "dark" {
		t.Fatalf("expected theme dark, got %q", st.settings.Theme)
	}
}

func TestLocalRelayStartHealthAndStop(t *testing.T) {
	ctx := context.Background()
	app, err := desktop.NewHeadlessApp(desktop.HeadlessOptions{
		Root:         t.TempDir(),
		RuntimeLabel: "test-relay",
	})
	if err != nil {
		t.Fatalf("NewHeadlessApp: %v", err)
	}
	desktop.Start(app, ctx)
	defer desktop.Stop(app)

	st := New(app, Options{SystemDarkFn: func() bool { return false }})
	st.StartRelay("127.0.0.1:0", "")
	defer st.StopRelay()

	running, listen, stats, lastErr := st.relayStatus()
	if !running || listen == "" || lastErr != "" {
		t.Fatalf("expected relay running, got running=%t listen=%q err=%q", running, listen, lastErr)
	}
	if stats.Sessions != 0 || stats.Lanes != 0 || stats.Closed {
		t.Fatalf("unexpected initial relay stats: %+v", stats)
	}

	resp, err := http.Get("http://" + listen + "/api/health")
	if err != nil {
		t.Fatalf("GET /api/health: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 from /api/health, got %d", resp.StatusCode)
	}

	st.CheckRemoteRelay("http://" + listen)
	deadline := time.Now().Add(3 * time.Second)
	check := st.remoteRelayCheckStatus()
	for time.Now().Before(deadline) {
		check = st.remoteRelayCheckStatus()
		if !check.Busy {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if !check.HasRes || !check.OK {
		t.Fatalf("expected remote health check OK, got hasRes=%t ok=%t summary=%q err=%q",
			check.HasRes, check.OK, check.Summary, check.Err)
	}

	st.StopRelay()
	running, _, _, _ = st.relayStatus()
	if running {
		t.Fatalf("expected relay stopped")
	}
}

func TestMCPRelayConnectsPublishesOAuthMetadataAndStops(t *testing.T) {
	ctx := context.Background()
	app, err := desktop.NewHeadlessApp(desktop.HeadlessOptions{
		Root:         t.TempDir(),
		RuntimeLabel: "test-mcp-relay",
	})
	if err != nil {
		t.Fatalf("NewHeadlessApp: %v", err)
	}
	desktop.Start(app, ctx)
	defer desktop.Stop(app)
	mcpSrv, err := mcpserver.New(app)
	if err != nil {
		t.Fatalf("mcpserver.New: %v", err)
	}

	// Reserve a free loopback port for the local HTTP MCP upstream.
	probe, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("reserve port: %v", err)
	}
	mcpAddr := probe.Addr().String()
	probe.Close()

	relay := mcptunnel.NewRelay(mcptunnel.RelayConfig{TunnelDomain: "mcp.test", PublicScheme: "http"})
	ts := httptest.NewServer(relay.Handler())
	defer ts.Close()
	defer relay.Close()

	st := New(app, Options{SystemDarkFn: func() bool { return false }, MCPServer: mcpSrv})
	defer st.Close()
	st.settings.MCPHTTPAddr = mcpAddr
	st.settingsMCPAddr = mcpAddr

	st.StartMCPRelay(ts.URL, "")
	deadline := time.Now().Add(8 * time.Second)
	var status mcpRelayStatus
	for time.Now().Before(deadline) {
		status = st.mcpRelayStatus()
		if status.Connected && status.PublicURL != "" {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if !status.Connected || status.PublicURL == "" {
		t.Fatalf("MCP relay did not connect: %+v", status)
	}
	public, err := url.Parse(status.PublicURL)
	if err != nil || !strings.HasSuffix(public.Host, ".mcp.test") || public.Path != "/mcp" {
		t.Fatalf("unexpected public MCP URL %q", status.PublicURL)
	}

	// The public tunnel must forward the OAuth protected-resource metadata with
	// the tunnel origin, so standard clients can discover the local OAuth server.
	req, err := http.NewRequest(http.MethodGet, ts.URL+"/.well-known/oauth-protected-resource/mcp", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Host = public.Host
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("GET tunneled PRM: %v", err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), status.PublicURL) {
		t.Fatalf("tunneled PRM status=%d body=%s (want resource %s)", resp.StatusCode, body, status.PublicURL)
	}

	st.StopMCPRelay()
	deadline = time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if !st.mcpRelayStatus().Running {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if final := st.mcpRelayStatus(); final.Running || final.Connected {
		t.Fatalf("MCP relay did not stop: %+v", final)
	}
}
