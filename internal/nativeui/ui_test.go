package nativeui

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/Miku0139oao/rta-sales-client-go/desktop"
	"github.com/Miku0139oao/rta-sales-client-go/internal/analysiscore"
	"github.com/egoist/mygo/ui"
)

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
