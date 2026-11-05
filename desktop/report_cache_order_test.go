package desktop

import (
	"os"
	"testing"
	"time"
)

func cacheTestDocument(id string) salesReportDocument {
	return salesReportDocument{Result: SalesAnalysisResult{OperationID: id, Complete: true}}
}

func TestReportWriterOrdersClearWithLaterSave(t *testing.T) {
	store, err := newReportCacheStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	// Hold disk publication so updates overlap deterministically.
	store.writeMu.Lock()
	store.enqueueSalesReport(cacheTestDocument("old"))
	store.enqueueSalesReport(cacheTestDocument("middle"))
	cleared := store.enqueueClearSalesReport()
	store.enqueueSalesReport(cacheTestDocument("newest"))
	store.writeMu.Unlock()
	if err := <-cleared; err != nil {
		t.Fatal(err)
	}
	store.close()
	document, ok, err := store.loadSalesReport()
	if err != nil || !ok || document.Result.OperationID != "newest" {
		t.Fatalf("latest=%+v ok=%v err=%v", document.Result, ok, err)
	}
}

func TestReportWriterClearCannotBeUndoneByOlderPendingSave(t *testing.T) {
	store, err := newReportCacheStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	store.writeMu.Lock()
	store.enqueueSalesReport(cacheTestDocument("old"))
	store.enqueueSalesReport(cacheTestDocument("newer"))
	cleared := store.enqueueClearSalesReport()
	store.writeMu.Unlock()
	if err := <-cleared; err != nil {
		t.Fatal(err)
	}
	store.close()
	if _, err := os.Stat(store.salesReportPath()); !os.IsNotExist(err) {
		t.Fatalf("cleared report resurrected: %v", err)
	}
}

func TestReportWriterCloseDrainsAndRejectsNewWork(t *testing.T) {
	store, err := newReportCacheStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	store.writeMu.Lock()
	store.enqueueSalesReport(cacheTestDocument("final"))
	closed := make(chan struct{})
	go func() { store.close(); close(closed) }()
	select {
	case <-closed:
		t.Fatal("close did not drain publication")
	case <-time.After(20 * time.Millisecond):
	}
	store.writeMu.Unlock()
	select {
	case <-closed:
	case <-time.After(time.Second):
		t.Fatal("close failed to finish")
	}
	store.enqueueSalesReport(cacheTestDocument("too-late"))
	if err := <-store.enqueueClearSalesReport(); err == nil {
		t.Fatal("closed writer accepted clear")
	}
	document, ok, err := store.loadSalesReport()
	if err != nil || !ok || document.Result.OperationID != "final" {
		t.Fatal("closed writer accepted new snapshot")
	}
}
