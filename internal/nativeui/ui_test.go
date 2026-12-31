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

	tt := ui.NewTester(st.View, 1400, 880)
	tt.Advance(time.Second)

	// Verify all primary nav and header controls meet 28x28 minimum hit area.
	if small := smallTargets(tt, 28,
		"銷售分析", "Excel 填表", "帳號管理", "貨號群組", "Relay", "設定",
		"EN", "深色", "執行分析", "全部門店",
	); len(small) > 0 {
		t.Fatalf("targets smaller than 28x28: %v", small)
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

	saveSnap("01_analysis_overview_light")
	st.analysisTab = 2
	tt.Frame()
	tt.Advance(time.Second)
	saveSnap("02_analysis_categories_light")
	st.analysisTab = 4
	tt.Frame()
	tt.Advance(time.Second)
	saveSnap("03_analysis_weekly_light")
	st.activePage = pageAccounts
	tt.Frame()
	tt.Advance(time.Second)
	saveSnap("04_accounts_light")
	st.activePage = pageItemCodes
	tt.Frame()
	tt.Advance(time.Second)
	saveSnap("05_itemcodes_light")
	st.activePage = pageRelay
	tt.Frame()
	tt.Advance(time.Second)
	saveSnap("06_relay_light")
	st.activePage = pageSettings
	tt.Frame()
	tt.Advance(time.Second)
	saveSnap("07_settings_light")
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
	st.analysisTab = 2
	tt.Frame()
	tt.Advance(time.Second)
	saveSnap("09_analysis_categories_dark")
	st.activePage = pageSettings
	tt.Frame()
	tt.Advance(time.Second)
	saveSnap("10_settings_dark")

	// Minimum window size smoke check (1024x680) across Excel & Analysis pages.
	ttMin := ui.NewTester(st.View, 1024, 680)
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

	if err := tt.Click("Relay"); err != nil {
		t.Fatalf("click Relay nav: %v", err)
	}
	if st.activePage != pageRelay {
		t.Fatalf("expected relay page, got %q", st.activePage)
	}

	if err := tt.Click("設定"); err != nil {
		t.Fatalf("click Settings nav: %v", err)
	}
	if st.activePage != pageSettings {
		t.Fatalf("expected settings page, got %q", st.activePage)
	}

	// Toggle locale zh-TW -> en -> zh-TW.
	if err := tt.Click("EN"); err != nil {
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
