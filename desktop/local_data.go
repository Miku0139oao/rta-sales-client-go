package desktop

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Miku0139oao/rta-sales-client-go/securestore"
)

// ClearLocalData is called only after the UI's explicit deletion confirmation.
// It drains work before deleting application-owned records. Downloaded or
// source workbooks and unrelated files under the application directory remain.
func (a *App) ClearLocalData() error {
	a.operationMu.Lock()
	if a.updateReserved {
		a.operationMu.Unlock()
		return errUpdateReserved
	}
	if a.shuttingDown || a.localDataClearing {
		a.operationMu.Unlock()
		return errors.New("another account or workbook operation is already running")
	}
	a.localDataClearing = true
	var cancels []context.CancelFunc
	if a.active != nil && a.active.cancel != nil {
		cancels = append(cancels, a.active.cancel)
	}
	if a.profileTestCancel != nil {
		cancels = append(cancels, a.profileTestCancel)
	}
	if a.salesAnalysisCancel != nil {
		cancels = append(cancels, a.salesAnalysisCancel)
		a.salesAnalysisCancelling = true
	}
	a.operationMu.Unlock()
	defer func() { a.operationMu.Lock(); a.localDataClearing = false; a.operationMu.Unlock() }()
	for _, cancel := range cancels {
		cancel()
	}
	deadline := time.NewTimer(15 * time.Second)
	defer deadline.Stop()
	poll := time.NewTicker(10 * time.Millisecond)
	defer poll.Stop()
	for {
		a.operationMu.Lock()
		busy := a.workAdmissions != 0 || a.profileMutationRunning || a.profileTestRunning || a.salesAnalysisRunning || a.active != nil && a.active.running || len(a.exportLeases) != 0
		shuttingDown := a.shuttingDown
		a.operationMu.Unlock()
		if shuttingDown {
			return errors.New("application is shutting down")
		}
		if !busy {
			break
		}
		select {
		case <-deadline.C:
			return errors.New("work is still running; retry clearing after it stops")
		case <-a.appContext().Done():
			return a.appContext().Err()
		case <-poll.C:
		}
	}
	profiles, err := a.profiles.List()
	if err != nil {
		return err
	}
	// Keep metadata until every account secret is removed, so a failed vault
	// operation remains visible and deletion can be retried safely.
	for _, profile := range profiles {
		if err := a.credentials.Delete(profile.ID); err != nil && !errors.Is(err, securestore.ErrNotFound) {
			return err
		}
		if err := a.cookies.DeleteCookie(profile.ID); err != nil && !errors.Is(err, securestore.ErrNotFound) {
			return err
		}
	}
	a.querySessionMu.Lock()
	a.querySessions = make(map[string]querySessionPool)
	a.querySessionMu.Unlock()
	a.salesResultMu.Lock()
	a.salesResult = nil
	a.salesPacked = nil
	a.salesRetry = nil
	a.salesProfileID = ""
	a.salesSavedAt = time.Time{}
	var cleared <-chan error
	if a.reportCache != nil {
		cleared = a.reportCache.enqueueClearSalesReport()
	}
	a.salesResultMu.Unlock()
	if cleared != nil {
		if err := <-cleared; err != nil {
			return err
		}
	}
	if a.reportCache != nil {
		if err := a.reportCache.clearWorkbookSession(); err != nil {
			return err
		}
		if err := a.clearOwnedHistory(); err != nil {
			return err
		}
	}
	if err := a.mancodes.Replace([]ManCodeGroup{}); err != nil {
		return err
	}
	if err := a.profiles.Replace([]profileRecord{}); err != nil {
		return err
	}
	a.operationMu.Lock()
	a.active = nil
	a.operationMu.Unlock()
	return nil
}

func (a *App) clearOwnedHistory() error {
	root, err := a.historyRoot()
	if err != nil {
		return err
	}
	root, err = filepath.Abs(root)
	if err != nil {
		return err
	}
	relative, err := filepath.Rel(a.reportCache.root, root)
	if err != nil || relative != "report-history-v1" {
		return errors.New("invalid application history directory")
	}
	a.reportCache.writeMu.Lock()
	defer a.reportCache.writeMu.Unlock()
	// Never traverse symlinks/junctions or recursively delete a computed path.
	info, err := os.Lstat(root)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return errors.New("application history directory is not a regular directory")
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		name := entry.Name()
		owned := strings.HasSuffix(name, ".json") && historyID.MatchString(strings.TrimSuffix(name, ".json")) || strings.HasPrefix(name, ".history-")
		if !owned || entry.IsDir() {
			continue
		}
		if err := os.Remove(filepath.Join(root, name)); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	return nil
}
