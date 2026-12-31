package nativeui

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/Miku0139oao/rta-sales-client-go/desktop"
	"github.com/Miku0139oao/rta-sales-client-go/internal/analysiscore"
	"github.com/Miku0139oao/rta-sales-client-go/internal/mcpserver"
	"github.com/Miku0139oao/rta-sales-client-go/internal/reportexport"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

const (
	pageAnalysis  = "analysis"
	pageExcel     = "excel"
	pageAccounts  = "accounts"
	pageItemCodes = "itemcodes"
	pageRelay     = "relay"
	pageSettings  = "settings"
)

// Options configures a native UI State.
type Options struct {
	SystemDarkFn func() bool
	MCPServer    *mcpserver.Server
}

// State owns all client-side view state for the MyGo native desktop UI.
type State struct {
	app          *desktop.App
	win          *mygo.Window
	systemDarkFn func() bool
	mcpSrv       *mcpserver.Server

	settings     Settings
	settingsErr  string
	settingsMsg  string
	activePage   string
	navOpen      bool
	toastPending string

	// Global profiles cache
	profiles    []desktop.Profile
	profilesErr string

	// Sales analysis page state
	analysisTab          int
	analysisProfileIdx   int
	analysisProfileID    string
	analysisStores       []desktop.SalesAnalysisStore
	analysisSelected     map[string]bool
	analysisStoreModal   bool
	analysisStoreSearch  string
	analysisMode         int // 0: month comparison, 1: date range
	analysisMonth        string
	analysisFrom         string
	analysisTo           string
	analysisBusy         bool
	analysisProgress     float64
	analysisProgressText string
	analysisOpID         string
	analysisErr          string
	analysisMsg          string
	analysisSavedAt      string
	analysisResult       *desktop.SalesAnalysisResult
	analysisMemo         *desktop.SalesAnalysisReportMemo
	analysisCatLevel     int // 0..4 => category1..category5
	analysisItemSearch   string
	analysisItemSort     int // 0: amount, 1: qty, 2: code, 3: name
	analysisExclGifts    bool
	analysisExclStamps   bool
	analysisItemPage     int
	analysisItemResult   reportexport.UnpackedItemPage
	analysisItemPeriod   string
	analysisItemStore    string
	analysisTableStores  ui.ListState
	analysisTableCats    ui.ListState
	analysisTableItems   ui.ListState
	analysisTableWeeks   ui.ListState
	analysisTableTop     ui.ListState
	analysisHistory      []desktop.HistoryReport
	analysisTableHistory ui.ListState

	// Excel fill page state
	excelPath         string
	excelSheet        string
	excelFrom         string
	excelTo           string
	excelOverwrite    bool
	excelSkipIssues   bool
	excelScan         *desktop.WorkbookScan
	excelResult       *desktop.AnalysisResult
	excelSavedPath    string
	excelBusy         bool
	excelProgress     float64
	excelProgressText string
	excelFilter       int // 0: all, 1: change, 2: unchanged, 3: issues/failed
	excelErr          string
	excelMsg          string
	excelTable        ui.ListState

	// Accounts page state
	accountsBusy        bool
	accountsErr         string
	accountsMsg         string
	accountModalOpen    bool
	accountEditID       string
	accountDisplayName  string
	accountLogin        string
	accountPassword     string
	accountEnabled      bool
	accountDeleteID     string
	accountDeleteName   string
	accountDeleteDialog bool

	// Item codes page state
	manGroups        []desktop.ManCodeGroup
	manSelectedID    string
	manEditName      string
	manEditRaw       string
	manBusy          bool
	manErr           string
	manMsg           string
	manDeleteConfirm bool

	// Settings page state
	settingsMaxJobsText     string
	settingsConcurrencyText string
	settingsMappingPath     string
	settingsMCPAddr         string
	settingsMCPPublicURL    string
	settingsMCPToken        string
	clearConfirmOpen        bool
	updateStatus            *desktop.UpdateStatus
	updateBusy              bool

	// Built-in optional MCP HTTP server
	mcpMu      sync.Mutex
	mcpHTTP    *http.Server
	mcpRunning bool
	mcpListen  string
	mcpErr     string

	// MCP Relay (public tunnel exposing the local MCP HTTP server)
	mcpRelayMu        sync.Mutex
	mcpRelayURLInput  string
	mcpRelayKeyInput  string
	mcpRelayCancel    context.CancelFunc
	mcpRelayRunning   bool
	mcpRelayConnected bool
	mcpRelayPublicURL string
	mcpRelayTunnelID  string
	mcpRelayErr       string

	// Relay page state (local built-in WebServer + client routing)
	relayListenInput   string
	relayStaticInput   string
	relayRemoteInput   string
	relayEnabledInput  bool
	relayClientApplied string
	relayCheckBusy     bool
	relayCheckOK       bool
	relayCheckHasRes   bool
	relayCheckSummary  string
	relayCheckErr      string
	relayCheckMu       sync.Mutex
	relayMu            sync.Mutex
	relayServer        *desktop.WebServer
	relayHTTP          *http.Server
	relayRunning       bool
	relayListen        string
	relayErr           string
	relayMsg           string
}

var (
	iconAnalysis = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M3 3v18h18"/><rect x="7" y="12" width="3" height="6" rx="1"/><rect x="12" y="8" width="3" height="10" rx="1"/><rect x="17" y="5" width="3" height="13" rx="1"/></svg>`))
	iconExcel    = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><rect x="3" y="4" width="18" height="16" rx="2"/><path d="M3 10h18M9 4v16"/></svg>`))
	iconAccounts = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="9" cy="8" r="4"/><path d="M2 20a7 7 0 0 1 14 0"/><path d="M16 11h6M19 8v6"/></svg>`))
	iconItemCode = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M20.59 13.41 11 3H4v7l9.59 9.59a2 2 0 0 0 2.82 0l4.18-4.18a2 2 0 0 0 0-2.82Z"/><circle cx="7.5" cy="7.5" r="1.5"/></svg>`))
	iconRelay    = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="5" cy="12" r="2.5"/><circle cx="19" cy="6" r="2.5"/><circle cx="19" cy="18" r="2.5"/><path d="M7.5 11 16.5 7M7.5 13 16.5 17"/></svg>`))
	iconSettings = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="3"/><path d="M19.4 15a1.65 1.65 0 0 0 .33 1.82l.06.06a2 2 0 1 1-2.83 2.83l-.06-.06a1.65 1.65 0 0 0-1.82-.33 1.65 1.65 0 0 0-1 1.51V21a2 2 0 0 1-4 0v-.09a1.65 1.65 0 0 0-1-1.51 1.65 1.65 0 0 0-1.82.33l-.06.06a2 2 0 1 1-2.83-2.83l.06-.06a1.65 1.65 0 0 0 .33-1.82 1.65 1.65 0 0 0-1.51-1H3a2 2 0 0 1 0-4h.09a1.65 1.65 0 0 0 1.51-1 1.65 1.65 0 0 0-.33-1.82l-.06-.06a2 2 0 1 1 2.83-2.83l.06.06a1.65 1.65 0 0 0 1.82.33h.01a1.65 1.65 0 0 0 1-1.51V3a2 2 0 0 1 4 0v.09a1.65 1.65 0 0 0 1 1.51 1.65 1.65 0 0 0 1.82-.33l.06-.06a2 2 0 1 1 2.83 2.83l-.06.06a1.65 1.65 0 0 0-.33 1.82v.01a1.65 1.65 0 0 0 1.51 1H21a2 2 0 0 1 0 4h-.09a1.65 1.65 0 0 0-1.51 1Z"/></svg>`))
)

// New creates a new native UI State backed by app.
func New(app *desktop.App, opts Options) *State {
	now := time.Now()
	s := loadSettings(desktop.DataRoot(app))
	st := &State{
		app:                     app,
		systemDarkFn:            opts.SystemDarkFn,
		mcpSrv:                  opts.MCPServer,
		settings:                s,
		activePage:              pageAnalysis,
		navOpen:                 true,
		analysisSelected:        make(map[string]bool),
		analysisMonth:           now.Format("2006-01"),
		analysisFrom:            time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.Local).Format("2006-01-02"),
		analysisTo:              now.Format("2006-01-02"),
		analysisItemPeriod:      "current",
		excelFrom:               now.Format("2006-01-02"),
		excelTo:                 now.Format("2006-01-02"),
		settingsMaxJobsText:     fmt.Sprint(s.MaxJobs),
		settingsConcurrencyText: fmt.Sprint(s.Concurrency),
		settingsMappingPath:     s.MappingPath,
		settingsMCPAddr:         s.MCPHTTPAddr,
		settingsMCPPublicURL:    s.MCPPublicURL,
		settingsMCPToken:        os.Getenv("RTA_MCP_TOKEN"),
		mcpRelayURLInput:        s.MCPRelayURL,
		mcpRelayKeyInput:        s.MCPRelayConnectKey,
		mcpRelayTunnelID:        s.MCPTunnelID,
		relayListenInput:        s.RelayListenAddr,
		relayStaticInput:        s.RelayStaticDir,
		relayRemoteInput:        s.RelayRemoteURL,
		relayEnabledInput:       s.RelayClientEnabled,
	}
	// Honor CLI --relay-url if already configured on app; otherwise apply persisted setting.
	if existing := desktop.RelayURL(app); existing != "" {
		st.relayEnabledInput = true
		st.relayRemoteInput = existing
		st.relayClientApplied = existing
	} else if s.RelayClientEnabled && strings.TrimSpace(s.RelayRemoteURL) != "" {
		if err := desktop.SetRelayURL(app, s.RelayRemoteURL); err == nil {
			st.relayClientApplied = desktop.RelayURL(app)
		} else {
			st.relayCheckErr = err.Error()
		}
	}
	return st
}

// SetWindow attaches the host mygo.Window so background goroutines can update UI safely.
func (s *State) SetWindow(w *mygo.Window) {
	s.win = w
}

// LoadInitial loads profiles, cached sales report, last workbook, item-code groups,
// and report history asynchronously.
func (s *State) LoadInitial() {
	s.runAsync(func() {
		profiles, pErr := s.app.ListProfiles()
		snap, sErr := s.app.LoadSalesAnalysisSnapshot()
		groups, _ := s.app.ListManCodeGroups()
		history, _ := s.app.ListReportHistory()
		lastWB, _ := s.app.LoadLastWorkbook()
		updateStatus, _ := s.app.GetUpdateStatus()
		var memo *desktop.SalesAnalysisReportMemo
		if snap.Result != nil && snap.Result.OperationID != "" {
			if m, err := s.app.GetSalesAnalysisReportMemo(desktop.SalesAnalysisReportMemoRequest{
				OperationID:   snap.Result.OperationID,
				CategoryLevel: "category1",
			}); err == nil {
				memo = &m
			}
		}
		s.update(func() {
			if pErr != nil {
				s.profilesErr = pErr.Error()
			} else {
				s.profiles = profiles
				s.profilesErr = ""
			}
			if sErr == nil && snap.Result != nil {
				s.analysisResult = snap.Result
				s.analysisOpID = snap.Result.OperationID
				s.analysisSavedAt = snap.SavedAt
				s.analysisMemo = memo
				if len(snap.Result.Periods) > 0 {
					s.analysisItemPeriod = snap.Result.Periods[0].Key
				}
				s.refreshItemsPage()
			}
			s.manGroups = groups
			if len(groups) > 0 && s.manSelectedID == "" {
				s.selectManGroup(groups[0])
			}
			s.analysisHistory = history
			if lastWB.InputPath != "" {
				s.excelPath = lastWB.InputPath
				s.excelSheet = lastWB.SheetName
			}
			if updateStatus.CurrentVersion != "" {
				us := updateStatus
				s.updateStatus = &us
			}
		})
	})
	if s.settings.MCPAutoStart && s.mcpSrv != nil {
		s.StartMCPHTTP(s.settings.MCPHTTPAddr)
	}
}

// OnBackendEvent forwards backend progress events into the native UI thread.
func (s *State) OnBackendEvent(name string, payload any) {
	if name != "rta:progress" {
		return
	}
	ev, ok := payload.(analysiscore.ProgressEvent)
	if !ok {
		return
	}
	s.update(func() {
		var ratio float64
		if ev.Total > 0 {
			ratio = float64(ev.Current) / float64(ev.Total)
		}
		msg := ev.Message
		if ev.StoreID != "" && msg == "" {
			msg = ev.StoreID
		}
		if ev.Total > 0 {
			msg = fmt.Sprintf("%s (%d/%d)", msg, ev.Current, ev.Total)
		}
		if s.analysisBusy {
			s.analysisProgress = ratio
			s.analysisProgressText = msg
		}
		if s.excelBusy {
			s.excelProgress = ratio
			s.excelProgressText = msg
		}
	})
}

// HandleDroppedFiles accepts .xlsx paths dropped onto the window.
func (s *State) HandleDroppedFiles(paths []string) {
	for _, p := range paths {
		if strings.HasSuffix(strings.ToLower(p), ".xlsx") {
			s.activePage = pageExcel
			s.excelPath = p
			s.scanWorkbook()
			return
		}
	}
}

func (s *State) update(fn func()) {
	if s.win != nil {
		s.win.Update(fn)
		return
	}
	fn()
}

// remoteRelayCheckStatus is a consistent snapshot of the remote Relay health
// check state shared between the UI and the background probe goroutine.
type remoteRelayCheckStatus struct {
	Busy    bool
	HasRes  bool
	OK      bool
	Summary string
	Err     string
}

// setRelayCheck mutates the remote Relay health-check state under relayCheckMu.
func (s *State) setRelayCheck(fn func()) {
	s.relayCheckMu.Lock()
	defer s.relayCheckMu.Unlock()
	fn()
}

// queueRelayCheck applies fn to the health-check state: on the UI thread when
// a window is attached, or under relayCheckMu directly in headless hosts.
func (s *State) queueRelayCheck(fn func()) {
	s.update(func() {
		s.relayCheckMu.Lock()
		defer s.relayCheckMu.Unlock()
		fn()
	})
}

// remoteRelayCheckStatus returns a race-safe snapshot of the health-check state.
func (s *State) remoteRelayCheckStatus() remoteRelayCheckStatus {
	s.relayCheckMu.Lock()
	defer s.relayCheckMu.Unlock()
	return remoteRelayCheckStatus{
		Busy:    s.relayCheckBusy,
		HasRes:  s.relayCheckHasRes,
		OK:      s.relayCheckOK,
		Summary: s.relayCheckSummary,
		Err:     s.relayCheckErr,
	}
}

func (s *State) runAsync(fn func()) {
	go fn()
}

func (s *State) toast(msg string) {
	s.toastPending = msg
}

func (s *State) systemDark() bool {
	if s.systemDarkFn != nil {
		return s.systemDarkFn()
	}
	return false
}

func (s *State) persistSettings() {
	if err := saveSettings(desktop.DataRoot(s.app), s.settings); err != nil {
		s.settingsErr = err.Error()
	} else {
		s.settingsErr = ""
	}
}

func (s *State) mcpHTTPStatus() (bool, string, string) {
	s.mcpMu.Lock()
	defer s.mcpMu.Unlock()
	return s.mcpRunning, s.mcpListen, s.mcpErr
}

// StartMCPHTTP starts the optional local Streamable HTTP MCP server with
// its bundled OAuth 2.1 authorization server for remote AI connectors.
func (s *State) StartMCPHTTP(addr string) {
	if s.mcpSrv == nil {
		return
	}
	addr = strings.TrimSpace(addr)
	if addr == "" {
		addr = "127.0.0.1:8788"
	}
	publicURL, pubErr := mcpserver.NormalizeMCPPublicURL(s.settings.MCPPublicURL)
	s.mcpMu.Lock()
	if s.mcpRunning {
		s.mcpMu.Unlock()
		return
	}
	if pubErr != nil {
		s.mcpErr = pubErr.Error()
		s.mcpMu.Unlock()
		s.update(func() {})
		return
	}
	mux := http.NewServeMux()
	token := strings.TrimSpace(s.settingsMCPToken)
	if token == "" {
		token = os.Getenv("RTA_MCP_TOKEN")
	}
	s.mcpSrv.RegisterHTTP(mux, "/mcp", mcpserver.HTTPOptions{AuthToken: token, PublicURL: publicURL})
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true}`))
	})
	srv := &http.Server{
		Addr:              addr,
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
	s.mcpHTTP = srv
	s.mcpListen = addr
	s.mcpRunning = true
	s.mcpErr = ""
	s.mcpMu.Unlock()

	go func() {
		err := srv.ListenAndServe()
		s.mcpMu.Lock()
		s.mcpRunning = false
		s.mcpHTTP = nil
		if err != nil && err != http.ErrServerClosed {
			s.mcpErr = err.Error()
		}
		s.mcpMu.Unlock()
		s.update(func() {})
	}()
	s.update(func() {})
}

// StopMCPHTTP gracefully shuts down the optional local HTTP MCP server.
func (s *State) StopMCPHTTP() {
	s.mcpMu.Lock()
	srv := s.mcpHTTP
	s.mcpHTTP = nil
	s.mcpRunning = false
	s.mcpMu.Unlock()
	if srv != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = srv.Shutdown(ctx)
	}
	s.update(func() {})
}

// Close cleans up optional background resources such as HTTP MCP and Relay servers.
func (s *State) Close() {
	s.StopMCPRelay()
	s.StopMCPHTTP()
	s.StopRelay()
}

func (s *State) refreshProfiles() {
	s.runAsync(func() {
		profiles, err := s.app.ListProfiles()
		s.update(func() {
			if err != nil {
				s.profilesErr = err.Error()
				return
			}
			s.profiles = profiles
			s.profilesErr = ""
		})
	})
}

func (s *State) isBusy() bool {
	return s.analysisBusy || s.excelBusy || s.accountsBusy || s.manBusy || s.updateBusy
}
