package desktop

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Miku0139oao/rta-sales-client-go/rtasales"
)

func TestWaitSalesAnalysisReturnsSettledReport(t *testing.T) {
	release := make(chan struct{})
	client := &salesAnalysisFakeClient{
		stores:  []rtasales.Store{{BusinessID: "107", Label: "107 - First"}},
		results: map[string]*rtasales.SalesResult{"107": {Items: []rtasales.SaleItem{{Matnr: "1", TPGrossSaleAmount: 10}}}},
		hold: func(query rtasales.SalesQuery) <-chan struct{} {
			if query.StartDate.Year() == 2025 {
				return release
			}
			return nil
		},
	}
	app, _, _ := newTestApp(t, new(fakeEngine), fakeClients{byAccount: map[string]accountClient{"analysis-account": client}})
	profile, err := app.CreateOrUpdateProfile(ProfileUpsertRequest{
		DisplayName: "Analysis", Account: "analysis-account", Password: "password", Enabled: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	result, err := app.RunSalesAnalysis(SalesAnalysisRequest{
		ProfileID: profile.ID, StoreIDs: []string{"107"}, Concurrency: 2,
		Periods: []SalesAnalysisPeriodRequest{
			{Key: "current", Label: "Current", From: "2026-08-01", To: "2026-08-31"},
			{Key: "yearAgo", Label: "Year ago", From: "2025-08-01", To: "2025-08-31"},
		},
	})
	if err != nil || !result.Pending {
		t.Fatalf("pending=%t err=%v, want a pending report", result.Pending, err)
	}

	// The caller's deadline ends the wait while the supplement is held back.
	short, cancelShort := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancelShort()
	if _, err := WaitSalesAnalysis(short, app, result.OperationID); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("wait under deadline: %v", err)
	}

	close(release)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	// The second call covers a supplement that already finished.
	for range 2 {
		settled, err := WaitSalesAnalysis(ctx, app, result.OperationID)
		if err != nil || settled.Pending || !settled.Complete || len(settled.Periods) != 2 {
			t.Fatalf("settled pending=%t complete=%t periods=%d err=%v", settled.Pending, settled.Complete, len(settled.Periods), err)
		}
	}
	if _, err := WaitSalesAnalysis(ctx, app, "other"); !errors.Is(err, ErrSalesAnalysisExpired) {
		t.Fatalf("unknown operation: %v", err)
	}
}
