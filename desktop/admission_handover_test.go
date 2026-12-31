package desktop

import (
	"testing"
	"time"
)

func TestSalesAnalysisBusyVersusCancelledHandover(t *testing.T) {
	app, _, _ := newTestApp(t, new(fakeEngine), fakeClients{})
	_, finish, err := app.beginSalesAnalysisOperation("first")
	if err != nil {
		t.Fatal(err)
	}
	started := time.Now()
	if _, _, err := app.beginSalesAnalysisOperation("duplicate"); err == nil {
		t.Fatal("ordinary duplicate was queued")
	}
	if time.Since(started) > 100*time.Millisecond {
		t.Fatal("busy admission did not fail promptly")
	}
	if err := app.CancelSalesAnalysis(OperationRequest{OperationID: "first"}); err != nil {
		t.Fatal(err)
	}
	entered := make(chan struct{})
	result := make(chan error, 1)
	go func() {
		close(entered)
		_, release, err := app.beginSalesAnalysisOperation("second")
		if err == nil {
			release()
		}
		result <- err
	}()
	<-entered
	select {
	case err := <-result:
		t.Fatalf("handover returned before worker exit: %v", err)
	case <-time.After(20 * time.Millisecond):
	}
	finish()
	finish() // Cleanup is idempotent and never double-closes done.
	select {
	case err := <-result:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("cancelled run did not hand over")
	}
}

func TestSalesAnalysisHandoverStopsOnShutdown(t *testing.T) {
	app, _, _ := newTestApp(t, new(fakeEngine), fakeClients{})
	_, finish, err := app.beginSalesAnalysisOperation("first")
	if err != nil {
		t.Fatal(err)
	}
	defer finish()
	if err := app.CancelSalesAnalysis(OperationRequest{OperationID: "first"}); err != nil {
		t.Fatal(err)
	}
	started := make(chan struct{})
	result := make(chan error, 1)
	go func() { close(started); _, _, err := app.beginSalesAnalysisOperation("second"); result <- err }()
	<-started
	Stop(app)
	select {
	case err := <-result:
		if err == nil {
			t.Fatal("shutdown admitted work")
		}
	case <-time.After(time.Second):
		t.Fatal("shutdown did not wake handover")
	}
}
