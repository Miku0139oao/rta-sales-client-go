package browserapp

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	core "github.com/Miku0139oao/rta-sales-client-go/internal/analysiscore"
	"github.com/Miku0139oao/rta-sales-client-go/rtasales"
)

// fakeClient is a scripted RTA transport: stores plus per-store Article rows.
type fakeClient struct {
	mu        sync.Mutex
	stores    []rtasales.Store
	items     map[string][]rtasales.SaleItem
	trend     map[string]float64
	storesErr error
	salesErr  map[string]error
	delay     time.Duration
	queries   []rtasales.SalesQuery
	closed    chan struct{}
}

func (f *fakeClient) Stores(ctx context.Context) ([]rtasales.Store, error) {
	if f.storesErr != nil {
		return nil, f.storesErr
	}
	return append([]rtasales.Store(nil), f.stores...), nil
}

func (f *fakeClient) Sales(ctx context.Context, query rtasales.SalesQuery) (*rtasales.SalesResult, error) {
	f.mu.Lock()
	f.queries = append(f.queries, query)
	err := f.salesErr[query.BusinessStoreID]
	f.mu.Unlock()
	if f.delay > 0 {
		select {
		case <-time.After(f.delay):
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	if err != nil {
		return nil, err
	}
	result := &rtasales.SalesResult{Store: rtasales.Store{BusinessID: query.BusinessStoreID}, Items: append([]rtasales.SaleItem(nil), f.items[query.BusinessStoreID]...)}
	if query.SkipArticle {
		result.Items = nil
		if amount, ok := f.trend[query.BusinessStoreID]; ok {
			transactions := 3.0
			result.TrendGrossSaleAmount = &amount
			result.TotalTransactionCount = &transactions
		}
	}
	return result, nil
}

func item(code string, amount float64) rtasales.SaleItem {
	return rtasales.SaleItem{
		Matnr: code, ArticleName: "Product " + code, BrandName: "Brand",
		PurchaseCategory2Name: "Care", PurchaseCategory2Code: "A02",
		TPTransactionCount: 1, TPSaleQuantity: 2, TPSaleAmount: amount,
		TPGrossSaleQuantity: 2, TPGrossSaleAmount: amount,
	}
}

func newTestApp(t *testing.T, client *fakeClient, profiles ...core.Profile) *App {
	t.Helper()
	secrets := map[string]Secret{}
	for _, profile := range profiles {
		secrets[profile.ID] = Secret{Account: "account", Password: "password"}
	}
	app := New(func(string, Secret) (Client, error) { return client, nil }, nil)
	if err := app.Configure(Config{Profiles: profiles, Secrets: secrets}); err != nil {
		t.Fatalf("configure: %v", err)
	}
	return app
}

func waitFor(t *testing.T, what string, condition func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if condition() {
			return
		}
		time.Sleep(2 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

func baseRequest(stores ...string) core.SalesAnalysisRequest {
	return core.SalesAnalysisRequest{StoreIDs: stores, From: "2026-08-03", To: "2026-08-04", Concurrency: 1}
}

func TestRunPublishesPendingCurrentThenExactlyOneFinalUpdate(t *testing.T) {
	client := &fakeClient{
		stores: []rtasales.Store{{BusinessID: "A", Label: "A"}},
		items:  map[string][]rtasales.SaleItem{"A": {item("a1", 100)}},
		trend:  map[string]float64{"A": 120},
	}
	app := newTestApp(t, client, core.Profile{ID: "p1", Enabled: true, HasCredentials: true})
	var mu sync.Mutex
	var events []string
	app.emit = func(name string, payload any) {
		mu.Lock()
		defer mu.Unlock()
		events = append(events, name)
	}
	request := baseRequest("A")
	request.Periods = []core.SalesAnalysisPeriodRequest{
		{Key: "current", Label: "current", From: "2026-08-03", To: "2026-08-04", IncludeTrend: true},
		{Key: "lastYear", Label: "lastYear", From: "2025-08-03", To: "2025-08-04"},
	}
	initial, err := app.Run(request, false)
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if !initial.Pending || initial.Complete || len(initial.Periods) != 1 {
		t.Fatalf("initial result should be a pending current period: %+v", initial)
	}
	waitFor(t, "final update", func() bool {
		mu.Lock()
		defer mu.Unlock()
		count := 0
		for _, name := range events {
			if name == "rta:sales-analysis-update" {
				count++
			}
		}
		return count > 0
	})
	time.Sleep(50 * time.Millisecond)
	mu.Lock()
	finalUpdates := 0
	for _, name := range events {
		if name == "rta:sales-analysis-update" {
			finalUpdates++
		}
	}
	mu.Unlock()
	if finalUpdates != 1 {
		t.Fatalf("want exactly one final update, got %d (%v)", finalUpdates, events)
	}
	app.mu.Lock()
	result := app.result
	app.mu.Unlock()
	if result == nil || result.Complete != true || len(result.Periods) != 2 {
		t.Fatalf("final result should be complete with both periods: %+v", result)
	}
	if result.Totals.TrendNetSalesAmount == nil || *result.Totals.TrendNetSalesAmount != 120 {
		t.Fatalf("trend total missing: %+v", result.Totals)
	}
}

func TestRunOnlyUsesSelectedStoresForSubsetTrend(t *testing.T) {
	client := &fakeClient{
		stores: []rtasales.Store{{BusinessID: "A", Label: "A"}, {BusinessID: "B", Label: "B"}},
		items:  map[string][]rtasales.SaleItem{"A": {item("a1", 100)}, "B": {item("b1", 50)}},
		trend:  map[string]float64{"A": 120, "B": 60},
	}
	app := newTestApp(t, client, core.Profile{ID: "p1", Enabled: true, HasCredentials: true})
	request := baseRequest("A")
	request.Periods = []core.SalesAnalysisPeriodRequest{{Key: "current", From: "2026-08-03", To: "2026-08-04", IncludeTrend: true}}
	result, err := app.Run(request, false)
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if !result.Pending {
		t.Fatal("single-period trend run should return pending then update")
	}
	waitFor(t, "final result", func() bool {
		app.mu.Lock()
		defer app.mu.Unlock()
		return app.result != nil && !app.result.Pending
	})
	app.mu.Lock()
	final := app.result
	app.mu.Unlock()
	if final.Totals.TrendNetSalesAmount == nil || *final.Totals.TrendNetSalesAmount != 120 {
		t.Fatalf("subset trend should only include store A: %+v", final.Totals)
	}
	client.mu.Lock()
	defer client.mu.Unlock()
	for _, query := range client.queries {
		if query.SkipArticle && query.BusinessStoreID == "B" {
			t.Fatalf("unselected store B was queried for trend")
		}
	}
}

func TestRunRejectsSecondOperationWhileBusy(t *testing.T) {
	client := &fakeClient{
		stores: []rtasales.Store{{BusinessID: "A", Label: "A"}},
		items:  map[string][]rtasales.SaleItem{"A": {item("a1", 100)}},
		delay:  200 * time.Millisecond,
	}
	app := newTestApp(t, client, core.Profile{ID: "p1", Enabled: true, HasCredentials: true})
	started := make(chan struct{})
	go func() {
		close(started)
		_, _ = app.Run(baseRequest("A"), false)
	}()
	<-started
	waitFor(t, "first operation to start", func() bool {
		app.mu.Lock()
		defer app.mu.Unlock()
		return app.active != nil
	})
	if _, err := app.Run(baseRequest("A"), false); err == nil || !strings.Contains(err.Error(), "already running") {
		t.Fatalf("second run should be busy immediately, got %v", err)
	}
	app.Cancel("")
	waitFor(t, "operation to finish", func() bool {
		app.mu.Lock()
		defer app.mu.Unlock()
		return app.active == nil
	})
}

func TestCancelThenRerunSucceeds(t *testing.T) {
	client := &fakeClient{
		stores: []rtasales.Store{{BusinessID: "A", Label: "A"}},
		items:  map[string][]rtasales.SaleItem{"A": {item("a1", 100)}},
		delay:  150 * time.Millisecond,
	}
	app := newTestApp(t, client, core.Profile{ID: "p1", Enabled: true, HasCredentials: true})
	first := make(chan error, 1)
	go func() {
		_, err := app.Run(baseRequest("A"), false)
		first <- err
	}()
	waitFor(t, "first run to start", func() bool {
		app.mu.Lock()
		defer app.mu.Unlock()
		return app.active != nil
	})
	app.Cancel("")
	waitFor(t, "first run to unwind", func() bool {
		app.mu.Lock()
		defer app.mu.Unlock()
		return app.active == nil
	})
	if err := <-first; err == nil {
		t.Fatal("cancelled run should report an error")
	}
	client.mu.Lock()
	client.delay = 0
	client.mu.Unlock()
	result, err := app.Run(baseRequest("A"), false)
	if err != nil {
		t.Fatalf("rerun after cancel: %v", err)
	}
	if result.Totals.NetSalesAmount != 100 {
		t.Fatalf("rerun should return fresh data: %+v", result.Totals)
	}
}

func TestRunRetryPreservesSuccessfulStoresAndOnlyRefetchesFailures(t *testing.T) {
	client := &fakeClient{
		stores:   []rtasales.Store{{BusinessID: "A", Label: "A"}, {BusinessID: "B", Label: "B"}},
		items:    map[string][]rtasales.SaleItem{"A": {item("a1", 100)}, "B": {item("b1", 50)}},
		salesErr: map[string]error{"B": errors.New("query failed")},
	}
	app := newTestApp(t, client, core.Profile{ID: "p1", Enabled: true, HasCredentials: true})
	request := baseRequest("A", "B")
	first, err := app.Run(request, false)
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if first.SuccessfulStores != 1 || len(first.Issues) != 1 {
		t.Fatalf("one store should fail: %+v", first)
	}
	client.mu.Lock()
	client.salesErr = map[string]error{}
	before := len(client.queries)
	client.mu.Unlock()
	second, err := app.Retry()
	if err != nil {
		t.Fatalf("retry: %v", err)
	}
	if !second.Complete || second.SuccessfulStores != 2 || len(second.Issues) != 0 {
		t.Fatalf("retry should complete both stores: %+v", second)
	}
	client.mu.Lock()
	after := client.queries[before:]
	client.mu.Unlock()
	for _, query := range after {
		if query.BusinessStoreID == "A" && !query.SkipArticle {
			t.Fatal("retry must not refetch the store that already succeeded")
		}
	}
}

func TestRunSkipsUncredentialedProfilesWhenSelectingAll(t *testing.T) {
	client := &fakeClient{
		stores: []rtasales.Store{{BusinessID: "A", Label: "A"}},
		items:  map[string][]rtasales.SaleItem{"A": {item("a1", 100)}},
	}
	app := New(func(string, Secret) (Client, error) { return client, nil }, nil)
	if err := app.Configure(Config{Profiles: []core.Profile{
		{ID: "configured", Enabled: true, HasCredentials: true},
		{ID: "empty", Enabled: true},
	}, Secrets: map[string]Secret{"configured": {Account: "a", Password: "b"}}}); err != nil {
		t.Fatalf("configure: %v", err)
	}
	result, err := app.Run(baseRequest("A"), false)
	if err != nil {
		t.Fatalf("run with an unconfigured enabled profile should still succeed: %v", err)
	}
	if result.SuccessfulStores != 1 {
		t.Fatalf("configured profile should supply the store: %+v", result)
	}
}

func TestRunExpandsSimulatedStoresWithoutExtraSessions(t *testing.T) {
	client := &fakeClient{
		stores: []rtasales.Store{{BusinessID: "A", Label: "A"}},
		items:  map[string][]rtasales.SaleItem{"A": {item("a1", 100)}},
	}
	factories := 0
	var mu sync.Mutex
	app := New(func(string, Secret) (Client, error) {
		mu.Lock()
		factories++
		mu.Unlock()
		return client, nil
	}, nil)
	if err := app.Configure(Config{
		Profiles: []core.Profile{{ID: "p1", Enabled: true, HasCredentials: true}},
		Secrets:  map[string]Secret{"p1": {Account: "a", Password: "b"}},
	}); err != nil {
		t.Fatalf("configure: %v", err)
	}
	request := baseRequest("A")
	request.SimulateStoreCount = 3
	result, err := app.Run(request, false)
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	// The request only names the authorized store, so no simulated clone can be
	// selected; the run must still succeed and never invent rows.
	if result.SelectedStores != 1 || result.SuccessfulStores != 1 {
		t.Fatalf("simulation must not change the selected store count: %+v", result)
	}
	mu.Lock()
	defer mu.Unlock()
	if factories > 4 {
		t.Fatalf("simulated stores created %d sessions", factories)
	}
}

func TestClearReportStopsActiveOperationAndDropsDetails(t *testing.T) {
	client := &fakeClient{
		stores: []rtasales.Store{{BusinessID: "A", Label: "A"}},
		items:  map[string][]rtasales.SaleItem{"A": {item("a1", 100)}},
		delay:  100 * time.Millisecond,
	}
	app := newTestApp(t, client, core.Profile{ID: "p1", Enabled: true, HasCredentials: true})
	go func() { _, _ = app.Run(baseRequest("A"), false) }()
	waitFor(t, "operation to start", func() bool {
		app.mu.Lock()
		defer app.mu.Unlock()
		return app.active != nil
	})
	app.ClearReport()
	waitFor(t, "operation to stop", func() bool {
		app.mu.Lock()
		defer app.mu.Unlock()
		return app.active == nil
	})
	app.mu.Lock()
	defer app.mu.Unlock()
	if app.result != nil || app.packed != nil {
		t.Fatalf("clear should drop cached report data: %+v", app.result)
	}
}

func TestItemsRejectsUnknownOperationAndPeriod(t *testing.T) {
	client := &fakeClient{
		stores: []rtasales.Store{{BusinessID: "A", Label: "A"}},
		items:  map[string][]rtasales.SaleItem{"A": {item("a1", 100)}},
	}
	app := newTestApp(t, client, core.Profile{ID: "p1", Enabled: true, HasCredentials: true})
	result, err := app.Run(baseRequest("A"), false)
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if _, err := app.Items(core.SalesAnalysisItemsRequest{OperationID: "other", PeriodKey: "current"}); err == nil {
		t.Fatal("unknown operation must be rejected")
	}
	if _, err := app.Items(core.SalesAnalysisItemsRequest{OperationID: result.OperationID, PeriodKey: "missing"}); err == nil {
		t.Fatal("unknown period must be rejected")
	}
	packed, err := app.Items(core.SalesAnalysisItemsRequest{OperationID: result.OperationID, PeriodKey: "current", StoreID: "A"})
	if err != nil {
		t.Fatalf("items: %v", err)
	}
	items := core.UnpackItems(packed, []core.SalesAnalysisStoreSummary{{BusinessID: "A", Label: "A"}})
	if len(items) != 1 || items[0].ArticleCode != "a1" || items[0].StoreID != "A" {
		t.Fatalf("items lost store identity: %+v", items)
	}
}

func TestPutFileBoundsAndReplacesOldest(t *testing.T) {
	app := New(func(string, Secret) (Client, error) { return nil, nil }, nil)
	if err := app.PutFile("", "a.xlsx", []byte("x")); err == nil {
		t.Fatal("empty id must be rejected")
	}
	if err := app.PutFile("id", "a.xlsx", nil); err == nil {
		t.Fatal("empty data must be rejected")
	}
	for index := 0; index < 6; index++ {
		if err := app.PutFile(fmt.Sprintf("f%d", index), "a.xlsx", []byte("data")); err != nil {
			t.Fatalf("put %d: %v", index, err)
		}
	}
	app.mu.Lock()
	count := len(app.files)
	app.mu.Unlock()
	if count > 4 {
		t.Fatalf("browser keeps at most four source files, got %d", count)
	}
}
