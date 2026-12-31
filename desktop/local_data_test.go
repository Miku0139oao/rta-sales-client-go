package desktop

import (
	"context"
	"errors"
	"github.com/Miku0139oao/rta-sales-client-go/securestore"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestClearLocalDataRemovesOnlyOwnedRecords(t *testing.T) {
	app, root, _ := newTestApp(t, new(fakeEngine), fakeClients{})
	profile, err := app.CreateOrUpdateProfile(ProfileUpsertRequest{DisplayName: "Private", Account: "private-account", Password: "secret"})
	if err != nil {
		t.Fatal(err)
	}
	store, err := app.cookies.CookieStore(profile.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Save([]byte("session secret")); err != nil {
		t.Fatal(err)
	}
	if _, err := app.SaveManCodeGroup(SaveManCodeGroupRequest{Name: "Private catalog", Codes: []string{"123"}}); err != nil {
		t.Fatal(err)
	}
	app.rememberSalesAnalysisFor(profile.ID, SalesAnalysisResult{OperationID: "saved", Complete: true}, nil)
	workbook := filepath.Join(root, "customer-workbook.xlsx")
	if err := os.WriteFile(workbook, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	app.rememberWorkbookSession(workbook, "Sheet1")
	historyRoot := filepath.Join(root, "report-history-v1")
	if err := os.MkdirAll(historyRoot, 0700); err != nil {
		t.Fatal(err)
	}
	own := filepath.Join(historyRoot, "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee.json")
	unrelated := filepath.Join(historyRoot, "personal-notes.txt")
	if err := os.WriteFile(own, []byte("owned history, possibly corrupt"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(unrelated, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := app.ClearLocalData(); err != nil {
		t.Fatal(err)
	}
	if _, err := app.credentials.Get(profile.ID); !errors.Is(err, securestore.ErrNotFound) {
		t.Fatalf("credentials remain: %v", err)
	}
	profiles, err := app.ListProfiles()
	if err != nil || len(profiles) != 0 {
		t.Fatalf("profiles=%v err=%v", profiles, err)
	}
	groups, err := app.ListManCodeGroups()
	if err != nil || len(groups) != 0 {
		t.Fatalf("catalog=%v err=%v", groups, err)
	}
	for _, name := range []string{own, filepath.Join(root, salesReportCacheFile), filepath.Join(root, workbookSessionFile)} {
		if _, err := os.Stat(name); !os.IsNotExist(err) {
			t.Fatalf("owned data remains %s: %v", name, err)
		}
	}
	for _, name := range []string{workbook, unrelated} {
		if _, err := os.Stat(name); err != nil {
			t.Fatalf("user file changed %s: %v", name, err)
		}
	}
	if _, err := app.CreateOrUpdateProfile(ProfileUpsertRequest{DisplayName: "New", Account: "new", Password: "new-secret"}); err != nil {
		t.Fatalf("app cannot be reused after clear: %v", err)
	}
}
func TestClearLocalDataCancelsAndDrainsExistingWork(t *testing.T) {
	app, _, _ := newTestApp(t, new(fakeEngine), fakeClients{})
	ctx, finish, err := app.beginSalesAnalysisOperation("running")
	if err != nil {
		t.Fatal(err)
	}
	release, err := app.admitWork()
	if err != nil {
		t.Fatal(err)
	}
	drained := make(chan struct{})
	go func() {
		<-ctx.Done()
		defer close(drained)
		if releaseNew, err := app.admitWork(); err == nil {
			releaseNew()
			t.Error("clear admitted concurrent work")
		}
		release()
		finish()
	}()
	if err := app.ClearLocalData(); err != nil {
		t.Fatal(err)
	}
	select {
	case <-drained:
	case <-time.After(time.Second):
		t.Fatal("clear returned without drain")
	}
	app.salesResultMu.Lock()
	result := app.salesResult
	app.salesResultMu.Unlock()
	if result != nil {
		t.Fatal("cleared result resurrected")
	}
}
func TestClearLocalDataHonorsCancelledAppContext(t *testing.T) {
	app, _, _ := newTestApp(t, new(fakeEngine), fakeClients{})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	Start(app, ctx)
	release, err := app.admitWork()
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	if err := app.ClearLocalData(); !errors.Is(err, context.Canceled) {
		t.Fatalf("clear error=%v", err)
	}
}
