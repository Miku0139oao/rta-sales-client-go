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
	// SetThemeFn gives the title bar and system dialogs the theme picked in
	// Settings: "light", "dark" or "system".
	SetThemeFn func(string)
	OpenURLFn  func(string) error
	MCPServer  *mcpserver.Server
}

// State owns all client-side view state for the MyGo native desktop UI.
type State struct {
	app          *desktop.App
	win          *mygo.Window
	headlessMu   sync.Mutex
	systemDarkFn func() bool
	setThemeFn   func(string)
	openURLFn    func(string) error
	themeOff     func()
	mcpSrv       *mcpserver.Server

	settings     Settings
	settingsErr  string
	settingsMsg  string
	activePage   string
	navOpen      bool
	toastPending string

	// Global profiles cache
	profiles        []desktop.Profile
	profilesLoading bool
	profilesErr     string
	catalogEpoch    int

	// Sales analysis page state
	analysisTab            int
	analysisProfileIdx     int
	analysisProfileID      string
	analysisStores         []desktop.SalesAnalysisStore
	analysisStoresLoading  bool
	analysisStoresErr      string
	analysisStoreLoadGen   int
	analysisSelected       map[string]bool
	analysisStoreModal     bool
	analysisStoreSearch    string
	analysisMode           int // 0: month, 1: date range, 2: week compare
	analysisMonth          string
	analysisFrom           string
	analysisTo             string
	analysisBusy           bool
	analysisCancelling     bool
	analysisExpired        bool
	analysisProgress       float64
	analysisProgressText   string
	analysisPhase          string
	analysisCurrent        int
	analysisTotal          int
	analysisScope          string
	analysisOpID           string
	analysisErr            string
	analysisMsg            string
	analysisSavedAt        string
	analysisRestoredAt     string
	analysisQueriedAt      string
	analysisQueryDurMS     int64
	analysisSummaryOpen    bool
	analysisResult         *desktop.SalesAnalysisResult
	analysisMemo           *desktop.SalesAnalysisReportMemo
	analysisMemoErr        string
	analysisCatLevel       int // 0..4 => category1..category5
	analysisCatSalesPeriod string
	analysisCatQtyPeriod   string
	analysisPerfExpanded   bool
	analysisInsightsBasis  bool
	analysisRankingInput   string
	analysisRankingEditing bool

	// Global report filters (above tabs)
	analysisGlobalSearch        string
	analysisGlobalSearchApplied string
	analysisSearchGen           int
	analysisGroupID             string
	analysisFacets              [5]map[string]bool
	analysisOpenFacet           int  // 0 = closed, 1..5 = filter panel open on that category level
	analysisQueryOpen           bool // query form expanded above an existing report
	monthPickerOpen             bool
	monthPickerYear             int
	analysisFacetSearch         string
	analysisExclGifts           bool
	analysisExclStamps          bool

	// Hydrated unpacked items cache keyed by periodKey for current op.
	// Periods are hydrated lazily: always the base comparison periods plus
	// whatever the active tab needs, so a finished query no longer holds all
	// periods' full item rows in memory at once.
	analysisPeriodItems       map[string]*periodRows
	analysisPeriodItemsOp     string
	analysisHydrationFailures map[string]string
	analysisHydratingKeys     map[string]bool
	analysisHydratingPeriod   string
	analysisHydrationGen      int
	analysisItemsLoading      bool
	analysisItemsErr          string
	analysisItemsEpoch        int
	analysisDerived           derivedSignatureCache
	analysisRowsDerived       derivedSignatureCache
	analysisGroupFilter       groupFilter
	// Codes checked against a search on the item code page, by query.
	// Dropped when product names change.
	manMatches map[string]map[string]bool

	// Products tab state
	analysisItemSearch string
	analysisItemSort   int // 0: amount, 1: qty, 2: code, 3: name
	analysisItemPage   int
	analysisItemResult reportexport.UnpackedItemPage
	analysisItemPeriod string
	analysisItemStore  string
	analysisItemSortSt ui.SortOrder

	// Weekly & Stores tab state
	analysisWeekIdx        int
	analysisWeekSearch     string
	analysisStoreSearchTab string
	analysisTableSearch    map[string]string

	// Table states and sort orders
	analysisTableTop     ui.ListState
	analysisTableTopQty  ui.ListState
	analysisTablePerf    ui.ListState
	analysisTableStores  ui.ListState
	analysisStoreSort    ui.SortOrder
	analysisTableCats    ui.ListState
	analysisCatSort      ui.SortOrder
	analysisTableCatS    ui.ListState
	analysisTableCatQ    ui.ListState
	analysisTableItems   ui.ListState
	analysisTableWeeks   ui.ListState
	analysisWeekSort     ui.SortOrder
	analysisTableFocusS  ui.ListState
	analysisTableFocusQ  ui.ListState
	analysisTableHistory ui.ListState
	analysisHistory      []desktop.HistoryReport
	analysisHistoryDelID string
	analysisHistoryErr   string
	analysisHistoryMsg   string
	analysisHistoryBusy  bool
	analysisHistoryTabOK bool
	historyModalOpen     bool
	historyCurrent       *desktop.HistoryReport
	historyLeftID        string
	historyRightID       string
	historyCompList      ui.ListState
	historyCompSort      ui.SortOrder

	// Table actions (TSV copy & Excel export) state
	tableActionView   string
	tableActionBusy   bool
	tableActionNotice string
	tableActionErr    string
	manualCopyOpen    bool
	manualCopyText    string
	clipboardWriteFn  func(string) error

	// Product details dialog state
	productDetailOpen      bool
	productDetailCode      string
	productDetailName      string
	productDetailPeriod    string
	productDetailStoreSort ui.SortOrder
	productDetailStoreList ui.ListState
	productImageMu         sync.Mutex
	productImages          map[string]*productImageEntry

	// Export options dialog state
	exportModalOpen       bool
	exportCanUseFilters   bool
	exportUseFilters      bool
	exportExclGifts       bool
	exportExclStamps      bool
	exportFormat          int // legacy/quick format
	exportRankLimit       int
	exportRankInput       string
	exportCatMode         string // "blacklist" | "whitelist"
	exportCategories      map[string]bool
	exportCatModalOpen    bool
	exportIncludeCombined bool
	exportStoreIDs        map[string]bool
	exportGroupIDs        map[string]bool
	exportGroupDetail     bool
	exportAIEnabled       bool
	exportJSONEnabled     bool
	exportExcelEnabled    bool
	exportPDFEnabled      bool
	exportCurrent         int
	exportTotal           int
	lastExportDir         string

	// Query presets & workflow state
	analysisPresets      []AnalysisPreset
	presetsModalOpen     bool
	presetSelectedID     string
	presetNewName        string
	presetRenameName     string
	presetAction         string // "", "rename", "update", "delete"
	presetNotice         string
	presetLoadFailed     bool
	presetBusy           bool
	presetNameInput      string
	presetMonthMode      int // 0: fixed, 1: current, 2: previous
	presetRecipePDF      bool
	presetRecipeExcel    bool
	presetRecipeAI       bool
	presetRecipePerStore bool
	presetErr            string
	presetDeleteID       string
	presetLoadErr        string

	// Staged preset & dirty query tracking (Wails parity)
	appliedQuery      *analysisQueryDraft
	beforePresetQuery *analysisQueryDraft
	stagedPreset      *AnalysisPreset
	presetWarning     string

	// One-click preset workflow execution
	workflowRunning bool
	workflowLabel   string
	workflowCancel  context.CancelFunc

	// Per-table column visibility picker
	columnPickerTable string
	productDetailFail map[string]string
	chooseDirFn       func(title string) (string, error)

	// Excel fill page state
	excelPath                 string
	excelSheet                string
	excelFrom                 string
	excelTo                   string
	excelOverwrite            bool
	excelAllowPartial         bool
	excelKeepIssueOriginal    bool
	excelPartialDialog        bool
	excelScan                 *desktop.WorkbookScan
	excelResult               *desktop.AnalysisResult
	excelApplyResult          *desktop.ApplyResult
	excelSavedPath            string
	excelBusy                 bool
	excelOpening              bool
	excelScanning             bool
	excelAnalyzing            bool
	excelCancelling           bool
	excelRetrying             bool
	excelSaving               bool
	excelOpeningSaved         bool
	excelRevealingSaved       bool
	excelGen                  int
	excelOpID                 string
	excelRestored             bool
	excelAccountRefreshNotice bool
	excelCatalogEpoch         int
	excelProgress             float64
	excelProgressText         string
	excelProgressEv           *analysiscore.ProgressEvent
	excelFilter               int // 0: all, 1: change, 2: unchanged, 3: issues/failed
	excelErr                  string
	excelMsg                  string
	excelTable                ui.ListState

	// Accounts page state
	accountsBusy           bool
	accountsErr            string
	accountsMsg            string
	accountDialogErr       string
	accountModalOpen       bool
	accountEditingProfile  *desktop.Profile
	accountEditID          string
	accountDisplayName     string
	accountLogin           string
	accountPassword        string
	accountEnabled         bool
	accountFormErrs        accountFormErrors
	accountSaving          bool
	accountDeletingBusy    bool
	accountEnablePendingID string
	accountReorderBusy     bool
	accountTestingID       string
	accountTestOpID        string
	accountCancellingTest  bool
	accountTestResults     map[string]profileTestState
	accountDeleteID        string
	accountDeleteName      string
	accountDeletingProfile *desktop.Profile
	accountDeleteDialog    bool

	// Item codes page state
	manGroups          []desktop.ManCodeGroup
	manLoading         bool
	manLoadErr         string
	manSearch          string
	manCodeSearch      string
	manCodeList        ui.ListState
	manUndo            manUndoState
	manPasteDrafts     map[string]string
	manGroupDuplicate  map[string]string
	manSelectedID      string
	manEditName        string
	manEditRaw         string
	manNameDialogOpen  bool
	manNameDialogID    string // "" = create, non-empty = rename
	manNameDialogValue string
	manBulkDialogOpen  bool
	manBulkDialogID    string
	manNameErr         string
	manDialogErr       string
	manTransferKind    string // "", "export", "import"
	manTransferNotice  string
	manImportConfirm   bool
	manUnsavedOpen     bool
	manPendingAction   func()
	manCatalogEpoch    int
	manBusy            bool
	manErr             string
	manDeleteConfirm   bool
	latestArticleNames map[string]string

	// Settings page state
	settingsTab                int // 0: general, 1: MCP & Relay, 2: advanced/developer
	mcpGuideExpanded           bool
	mcpAdvancedExpanded        bool
	stdioHintExpanded          bool
	settingsMaxJobsText        string
	settingsConcurrency        int
	settingsSimulateStoreCount int
	settingsRankingLimit       int
	settingsRankingLimitText   string
	settingsUseLocalMapping    bool
	settingsMappingPath        string
	settingsMappingErr         string
	settingsMCPAddr            string
	settingsMCPPublicURL       string
	settingsMCPToken           string
	settingsMCPURLErr          string
	settingsSavedNotice        bool
	settingsResetConfirm       bool
	clearConfirmOpen           bool
	settingsClearBusy          bool
	settingsClearErr           string

	// Updater state
	updateStatus              *desktop.UpdateStatus
	updateChecking            bool
	updateInstalling          bool
	updateErr                 string
	updateConfirmCandidate    string
	updateBusy                bool
	updateNotesExpanded       bool
	updateDialogNotesExpanded bool
	updatePollMu              sync.Mutex
	updatePolling             bool
	updatePollStop            chan struct{}

	// Global activity notice fallback error
	activityError       string
	activityErrorSource string
	exportBusy          bool
	exportLabel         string
	leaseMu             sync.Mutex
	activeExportLeases  int
	beginLeaseFn        func() (string, error)
	endLeaseFn          func(string) error
	errDetailExpanded   map[string]bool
	facetJustClosed     bool

	// Built-in optional MCP HTTP server
	mcpMu      sync.Mutex
	mcpHTTP    *http.Server
	mcpRunning bool
	mcpListen  string
	mcpErr     string

	// MCP Relay (public tunnel exposing the local MCP HTTP server)
	mcpRelayMu       sync.Mutex
	mcpRelayURLInput string
	mcpRelayKeyInput string
	mcpRelayCtx      context.Context
	mcpRelayCancel   context.CancelFunc
	mcpRelayRunning  bool
	mcpRelayErr      string
	mcpRelaySessions []*mcpRelaySession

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
	if strings.TrimSpace(s.MCPRelayConnectKey) == "" {
		s.MCPRelayConnectKey = readSavedRelayConnectKey(desktop.DataRoot(app))
	}
	presets, presetLoadErr := loadPresets(desktop.DataRoot(app))
	initMonth := s.AnalysisMonth
	if !validateMonth(initMonth) {
		initMonth = now.Format("2006-01")
	}
	initFrom := s.AnalysisFrom
	initTo := s.AnalysisTo
	if ok, _ := validateDateRange(initFrom, initTo); !ok {
		initFrom = time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.Local).Format("2006-01-02")
		initTo = now.Format("2006-01-02")
	}
	initSelected := make(map[string]bool, len(s.AnalysisStoreIDs))
	for _, id := range s.AnalysisStoreIDs {
		if id = strings.TrimSpace(id); id != "" {
			initSelected[id] = true
		}
	}
	presetErrText := ""
	presetLoadFailed := false
	if presetLoadErr != nil {
		presetLoadFailed = true
		presetErrText = formatPresetError(s.Locale, presetLoadErr)
	}
	presetSelID := ""
	if len(presets) > 0 {
		presetSelID = presets[0].ID
	}
	initialToken := strings.TrimSpace(s.MCPBearerToken)
	if initialToken == "" {
		initialToken = strings.TrimSpace(os.Getenv("RTA_MCP_TOKEN"))
	}
	st := &State{
		app:                        app,
		systemDarkFn:               opts.SystemDarkFn,
		setThemeFn:                 opts.SetThemeFn,
		openURLFn:                  opts.OpenURLFn,
		mcpSrv:                     opts.MCPServer,
		settings:                   s,
		activePage:                 pageAnalysis,
		navOpen:                    true,
		analysisProfileID:          s.AnalysisProfileID,
		analysisSelected:           initSelected,
		analysisMode:               s.AnalysisMode,
		analysisMonth:              initMonth,
		analysisFrom:               initFrom,
		analysisTo:                 initTo,
		analysisCatLevel:           s.AnalysisCatLevel,
		analysisCatSalesPeriod:     "current",
		analysisCatQtyPeriod:       "current",
		analysisExclGifts:          s.AnalysisExclGifts,
		analysisExclStamps:         s.AnalysisExclStamps,
		analysisRankingInput:       fmt.Sprint(normalizeRankingLimit(s.RankingLimit)),
		analysisPeriodItems:        make(map[string]*periodRows),
		analysisHydrationFailures:  make(map[string]string),
		analysisHydratingKeys:      make(map[string]bool),
		analysisTableSearch:        make(map[string]string),
		analysisItemPeriod:         "current",
		analysisPresets:            presets,
		presetSelectedID:           presetSelID,
		presetLoadFailed:           presetLoadFailed,
		presetLoadErr:              presetErrText,
		errDetailExpanded:          make(map[string]bool),
		presetRecipePDF:            true,
		presetRecipeExcel:          true,
		exportUseFilters:           true,
		exportExclGifts:            true,
		exportExclStamps:           true,
		exportRankLimit:            normalizeRankingLimit(s.RankingLimit),
		exportRankInput:            fmt.Sprint(normalizeRankingLimit(s.RankingLimit)),
		exportCatMode:              "blacklist",
		exportCategories:           make(map[string]bool),
		exportStoreIDs:             make(map[string]bool),
		exportGroupIDs:             make(map[string]bool),
		exportPDFEnabled:           true,
		exportAIEnabled:            false,
		analysisStoreSort:          toUISortOrder(s.TableSorts["stores"]),
		analysisCatSort:            toUISortOrder(s.TableSorts["categories"]),
		analysisWeekSort:           toUISortOrder(s.TableSorts["weekly"]),
		analysisItemSortSt:         toUISortOrder(s.TableSorts["products"]),
		excelFrom:                  "",
		excelTo:                    "",
		accountTestResults:         make(map[string]profileTestState),
		latestArticleNames:         make(map[string]string),
		manPasteDrafts:             make(map[string]string),
		manGroupDuplicate:          make(map[string]string),
		settingsMaxJobsText:        fmt.Sprint(normalizeMaxJobs(s.MaxJobs)),
		settingsConcurrency:        normalizeConcurrency(s.Concurrency),
		settingsSimulateStoreCount: normalizeSimulateStoreCount(s.SimulateStoreCount),
		settingsRankingLimit:       normalizeRankingLimit(s.RankingLimit),
		settingsRankingLimitText:   fmt.Sprint(normalizeRankingLimit(s.RankingLimit)),
		settingsUseLocalMapping:    s.UseLocalMapping,
		settingsMappingPath:        s.MappingPath,
		settingsMCPAddr:            s.MCPHTTPAddr,
		settingsMCPPublicURL:       s.MCPPublicURL,
		settingsMCPToken:           initialToken,
		mcpRelayURLInput:           s.MCPRelayURL,
		mcpRelayKeyInput:           s.MCPRelayConnectKey,
		mcpRelaySessions:           buildRelaySessions(s.MCPTunnelSessions),
		relayListenInput:           s.RelayListenAddr,
		relayStaticInput:           s.RelayStaticDir,
		relayRemoteInput:           s.RelayRemoteURL,
		relayEnabledInput:          s.RelayClientEnabled,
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
	if s.themeOff != nil {
		s.themeOff()
		s.themeOff = nil
	}
	s.win = w
	if w != nil {
		s.syncWindowTitle()
		s.themeOff = mygo.Theme.OnUpdated(func() {
			s.update(func() {})
		})
	}
}

func (s *State) syncWindowTitle() {
	title := s.tr("RTA 銷售分析", "RTA Sales Analyzer")
	if s.win != nil {
		s.win.SetTitle(title)
	}
}

// LoadInitial loads profiles, cached sales report, last workbook, item-code groups,
// report history, and update status asynchronously.
func (s *State) LoadInitial() {
	s.profilesLoading = true
	s.manLoading = true
	s.manLoadErr = ""
	s.runAsync(func() {
		profiles, pErr := s.app.ListProfiles()
		snap, sErr := s.app.LoadSalesAnalysisSnapshot()
		groups, gErr := s.app.ListManCodeGroups()
		history, _ := s.app.ListReportHistory()
		lastWB, _ := s.app.LoadLastWorkbook()
		updateStatus, uErr := s.app.GetUpdateStatus()
		var memo *desktop.SalesAnalysisReportMemo
		var memoErr error
		if snap.Result != nil && snap.Result.OperationID != "" {
			if m, err := s.app.GetSalesAnalysisReportMemo(desktop.SalesAnalysisReportMemoRequest{
				OperationID:      snap.Result.OperationID,
				CategoryLevel:    fmt.Sprintf("category%d", s.analysisCatLevel+1),
				ExcludeZeroGifts: s.analysisExclGifts,
				ExcludeStamps:    s.analysisExclStamps,
			}); err == nil {
				memo = &m
			} else {
				memoErr = err
			}
		}
		var autoCheck bool
		s.update(func() {
			s.profilesLoading = false
			s.manLoading = false
			if pErr != nil {
				s.profilesErr = formatBackendError(s.settings.Locale, pErr)
			} else {
				s.profiles = sortProfilesByPriority(profiles)
				s.profilesErr = ""
			}
			eligible := eligibleAnalysisProfiles(s.profiles)
			if sErr == nil && snap.Result != nil {
				s.analysisResult = snap.Result
				s.analysisOpID = snap.Result.OperationID
				s.analysisSavedAt = snap.SavedAt
				s.analysisRestoredAt = snap.SavedAt
				s.analysisQueriedAt = ""
				s.analysisQueryDurMS = snap.Result.QueryDurationMS
				s.analysisMemo = memo
				s.analysisExpired = isAnalysisExpiredError(memoErr)
				if memoErr != nil && !s.analysisExpired {
					s.analysisMemoErr = formatBackendError(s.settings.Locale, memoErr)
				}
				if snap.ProfileID != "" {
					s.analysisProfileID = snap.ProfileID
				}
				if len(snap.Result.Periods) > 0 {
					s.analysisItemPeriod = snap.Result.Periods[0].Key
					s.analysisCatSalesPeriod = snap.Result.Periods[0].Key
					s.analysisCatQtyPeriod = snap.Result.Periods[0].Key
					if hasWeekAlignedComparison(snap.Result.Periods) {
						s.analysisMode = analysisModeWeek
					}
				}
				if len(s.analysisSelected) == 0 && len(snap.Result.Stores) > 0 {
					for _, st := range snap.Result.Stores {
						if st.BusinessID != "" {
							s.analysisSelected[st.BusinessID] = true
						}
					}
				}
				s.rememberArticleNamesFromResult(snap.Result)
				s.onAnalysisDataReady()
			}
			// Resolve active profile ID against eligible profiles (enabled + credentials).
			if s.analysisProfileID != "" {
				found := false
				for _, prof := range eligible {
					if prof.ID == s.analysisProfileID {
						found = true
						break
					}
				}
				if !found && len(eligible) > 0 {
					s.analysisProfileID = ""
				}
			}
			if s.analysisProfileID == "" && len(eligible) > 0 {
				s.analysisProfileID = eligible[0].ID
			}
			// Auto-load stores for the selected analysis account.
			if len(eligible) > 0 && s.analysisProfileID != "" {
				s.loadAnalysisStores(true)
			}
			if gErr != nil {
				s.manLoadErr = formatBackendError(s.settings.Locale, gErr)
			} else {
				s.manGroups = groups
				s.manLoadErr = ""
				if len(groups) > 0 && s.manSelectedID == "" {
					s.selectManGroup(groups[0])
				}
			}
			s.analysisHistory = history
			if s.excelPath == "" && !s.excelWorkflowBusy() && isXlsxPath(lastWB.InputPath) {
				s.excelPath = strings.TrimSpace(lastWB.InputPath)
				s.excelSheet = strings.TrimSpace(lastWB.SheetName)
				s.excelRestored = true
				s.scanWorkbook(s.excelSheet)
			}
			if uErr == nil && (updateStatus.CurrentVersion != "" || updateStatus.Phase != "") {
				us := updateStatus
				s.updateStatus = &us
				s.syncUpdateBusy()
				s.syncUpdatePolling()
				autoCheck = shouldAutoCheckUpdates(s.settings, s.updateStatus)
			}
		})
		if autoCheck {
			s.checkForUpdate(true)
		}
	})
	if s.settings.MCPAutoStart && s.mcpSrv != nil {
		s.StartMCPHTTP(s.settings.MCPHTTPAddr)
	}
}

// OnBackendEvent forwards backend progress and live update events into the native UI thread.
func (s *State) OnBackendEvent(name string, payload any) {
	switch name {
	case "rta:progress":
		var ev analysiscore.ProgressEvent
		switch p := payload.(type) {
		case analysiscore.ProgressEvent:
			ev = p
		case *analysiscore.ProgressEvent:
			if p == nil {
				return
			}
			ev = *p
		default:
			return
		}
		s.update(func() {
			s.routeProgressEvent(ev)
		})

	case "rta:sales-analysis-progress":
		var ev analysiscore.SalesAnalysisProgress
		switch p := payload.(type) {
		case analysiscore.SalesAnalysisProgress:
			ev = p
		case *analysiscore.SalesAnalysisProgress:
			if p == nil {
				return
			}
			ev = *p
		default:
			return
		}
		s.update(func() {
			active := s.analysisBusy || (s.analysisResult != nil && s.analysisResult.Pending)
			if !active {
				return
			}
			if s.analysisOpID != "" && ev.OperationID != "" && ev.OperationID != s.analysisOpID {
				return
			}
			if ev.OperationID != "" {
				s.analysisOpID = ev.OperationID
			}
			if ev.Total > 0 {
				s.analysisProgress = float64(ev.Current) / float64(ev.Total)
			}
			s.analysisCurrent = ev.Current
			s.analysisTotal = ev.Total
			if strings.TrimSpace(ev.Phase) != "" {
				s.analysisPhase = strings.TrimSpace(ev.Phase)
			}
			var parts []string
			if lbl := strings.TrimSpace(ev.PeriodLabel); lbl != "" {
				parts = append(parts, lbl)
			} else if lbl := strings.TrimSpace(ev.PeriodKey); lbl != "" {
				parts = append(parts, periodLabel(lbl, s.settings.Locale))
			}
			if st := strings.TrimSpace(ev.StoreLabel); st != "" {
				parts = append(parts, st)
			} else if st := strings.TrimSpace(ev.StoreID); st != "" {
				parts = append(parts, st)
			}
			if msg := strings.TrimSpace(ev.Message); msg != "" && len(parts) == 0 {
				parts = append(parts, msg)
			}
			if len(parts) == 0 && ev.Phase != "" {
				parts = append(parts, ev.Phase)
			}
			text := strings.Join(parts, " · ")
			s.analysisScope = text
			if ev.Total > 0 {
				text = fmt.Sprintf("%s (%d/%d)", text, ev.Current, ev.Total)
			}
			s.analysisProgressText = text
		})

	case "rta:sales-analysis-update":
		var res analysiscore.SalesAnalysisResult
		switch p := payload.(type) {
		case analysiscore.SalesAnalysisResult:
			res = p
		case *analysiscore.SalesAnalysisResult:
			if p == nil {
				return
			}
			res = *p
		default:
			return
		}
		s.update(func() {
			if s.analysisResult == nil || s.analysisResult.OperationID == "" || res.OperationID != s.analysisResult.OperationID {
				return
			}
			s.analysisResult = &res
			s.analysisOpID = res.OperationID
			if !res.Pending {
				s.analysisBusy = false
				s.analysisCancelling = false
				s.analysisProgress = 0
				s.analysisProgressText = ""
				s.analysisPhase = ""
				s.analysisCurrent = 0
				s.analysisTotal = 0
				s.analysisScope = ""
				if res.Complete {
					s.analysisMsg = s.tr("銷售分析完成", "Sales analysis complete")
				} else if len(res.Issues) > 0 {
					s.analysisErr = fmt.Sprintf("%s (%d)", s.tr("部分門店查詢失敗，可點擊「重試失敗」補抓", "Some store queries failed; click Retry failed"), len(res.Issues))
					s.activityError = s.analysisErr
					s.activityErrorSource = "analysis"
				}
			}
			// Same-operation updates (supplement completion, retry) rewrite the
			// backend's packed rows, so discard anything hydrated or in flight.
			s.resetHydrationForOperation(res.OperationID)
			s.rememberArticleNamesFromResult(&res)
			s.reloadMemo()
			s.onAnalysisDataReady()
		})
	}
}

// HandleDroppedFiles accepts workbook drops only when on the Excel workflow
// and not busy; non-.xlsx files surface a localized error without resetting.
func (s *State) HandleDroppedFiles(paths []string) {
	if s.activePage != pageExcel || s.excelWorkflowBusy() || len(paths) == 0 {
		return
	}
	selected := paths[0]
	for _, p := range paths {
		if isXlsxPath(p) {
			selected = p
			break
		}
	}
	s.acceptWorkbook(selected)
}

func (s *State) routeProgressEvent(ev analysiscore.ProgressEvent) {
	evCopy := ev
	var ratio float64
	if ev.Total > 0 {
		ratio = float64(ev.Current) / float64(ev.Total)
		if ratio > 1 {
			ratio = 1
		}
	}
	msg := strings.TrimSpace(ev.Message)
	if ev.StoreID != "" && msg == "" {
		msg = ev.StoreID
	}
	if ev.Total > 0 {
		msg = fmt.Sprintf("%s (%d/%d)", msg, ev.Current, ev.Total)
	}

	// 1. Account test operation routing (by explicit opID or sole active test).
	if s.accountTestingID != "" {
		if ev.OperationID != "" && ev.OperationID == s.accountTestOpID {
			return
		}
		if s.accountTestOpID == "" && ev.OperationID != "" &&
			!s.excelAnalyzing && !s.excelRetrying && !s.analysisBusy &&
			ev.OperationID != s.excelOpID && ev.OperationID != s.analysisOpID {
			s.accountTestOpID = ev.OperationID
			return
		}
	}

	// 2. Excel workflow routing (by explicit opID or active Excel op).
	excelActive := s.excelAnalyzing || s.excelRetrying || s.excelScanning
	if excelActive {
		if ev.OperationID != "" && (ev.OperationID == s.analysisOpID || ev.OperationID == s.accountTestOpID) {
			// Belongs to another subsystem.
		} else if s.excelOpID == "" || ev.OperationID == "" || ev.OperationID == s.excelOpID {
			if ev.OperationID != "" && (s.excelAnalyzing || s.excelRetrying) {
				s.excelOpID = ev.OperationID
			}
			s.excelProgressEv = &evCopy
			s.excelProgress = ratio
			s.excelProgressText = msg
			return
		}
	}

	// 3. Sales analysis routing (preserve existing behavior).
	if s.analysisBusy || (s.analysisResult != nil && s.analysisResult.Pending) {
		if ev.OperationID != "" && (ev.OperationID == s.excelOpID || ev.OperationID == s.accountTestOpID) {
			return
		}
		if ev.OperationID != "" && (s.analysisOpID == "" || s.analysisOpID == ev.OperationID) {
			s.analysisOpID = ev.OperationID
		}
		s.analysisProgress = ratio
		s.analysisProgressText = msg
	}
}

func (s *State) bumpCatalogEpoch() {
	s.catalogEpoch++
	if s.excelScan != nil && s.excelResult == nil && s.excelApplyResult == nil && !s.excelWorkflowBusy() {
		s.excelAccountRefreshNotice = true
	}
	s.excelCatalogEpoch = s.catalogEpoch
}

func (s *State) syncExcelBusy() {
	s.excelBusy = s.excelWorkflowBusy()
}

func (s *State) excelWorkflowBusy() bool {
	return s.excelOpening || s.excelScanning || s.excelAnalyzing || s.excelRetrying || s.excelSaving
}

func (s *State) syncAccountsBusy() {
	s.accountsBusy = s.accountWorkflowBusy()
}

func (s *State) accountWorkflowBusy() bool {
	return s.accountTestingID != "" || s.accountSaving || s.accountDeletingBusy ||
		s.accountEnablePendingID != "" || s.accountReorderBusy
}

func (s *State) update(fn func()) {
	if s.win != nil {
		s.win.Update(fn)
		return
	}
	s.headlessMu.Lock()
	defer s.headlessMu.Unlock()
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

// SyncNativeTheme applies the saved theme to the parts the system draws.
func (s *State) SyncNativeTheme() {
	if s.setThemeFn != nil {
		s.setThemeFn(s.settings.Theme)
	}
}

func (s *State) persistSettings() {
	if err := saveSettings(desktop.DataRoot(s.app), s.settings); err != nil {
		s.settingsErr = formatBackendError(s.settings.Locale, err)
	} else {
		s.settingsErr = ""
	}
}

func (s *State) isSettingsDirty() bool {
	return computeSettingsDirty(s.settings, settingsDraft{
		maxJobsText:        s.settingsMaxJobsText,
		concurrency:        s.settingsConcurrency,
		useLocalMapping:    s.settingsUseLocalMapping,
		mappingPath:        s.settingsMappingPath,
		simulateStoreCount: s.settingsSimulateStoreCount,
		rankingLimit:       s.settingsRankingLimit,
		rankingLimitText:   s.settingsRankingLimitText,
		mcpAddr:            s.settingsMCPAddr,
		mcpPublicURL:       s.settingsMCPPublicURL,
		mcpToken:           s.settingsMCPToken,
	})
}

func (s *State) syncSettingsDraftFromSaved() {
	s.settingsMaxJobsText = fmt.Sprint(normalizeMaxJobs(s.settings.MaxJobs))
	s.settingsConcurrency = normalizeConcurrency(s.settings.Concurrency)
	s.settingsSimulateStoreCount = normalizeSimulateStoreCount(s.settings.SimulateStoreCount)
	s.settingsRankingLimit = normalizeRankingLimit(s.settings.RankingLimit)
	s.settingsRankingLimitText = fmt.Sprint(normalizeRankingLimit(s.settings.RankingLimit))
	s.settingsUseLocalMapping = s.settings.UseLocalMapping
	s.settingsMappingPath = s.settings.MappingPath
	s.settingsMappingErr = ""
	s.settingsMCPAddr = s.settings.MCPHTTPAddr
	s.settingsMCPPublicURL = s.settings.MCPPublicURL
	tok := strings.TrimSpace(s.settings.MCPBearerToken)
	if tok == "" {
		tok = strings.TrimSpace(os.Getenv("RTA_MCP_TOKEN"))
	}
	s.settingsMCPToken = tok
	s.settingsMCPURLErr = ""
}

func (s *State) rememberArticleNames(items []analysiscore.SalesAnalysisItem) {
	if len(items) == 0 {
		return
	}
	if s.latestArticleNames == nil {
		s.latestArticleNames = make(map[string]string, len(items))
	}
	s.manMatches = nil
	for _, it := range items {
		code := strings.TrimSpace(it.ArticleCode)
		name := strings.TrimSpace(it.ArticleName)
		if code != "" && name != "" {
			s.latestArticleNames[code] = name
		}
	}
}

func (s *State) rememberRowNames(rows *periodRows) {
	if s.latestArticleNames == nil {
		s.latestArticleNames = make(map[string]string, len(rows.groups))
	}
	s.manMatches = nil
	for _, g := range rows.groups {
		if g.code != "" && g.name != "" {
			s.latestArticleNames[g.code] = g.name
		}
	}
}

func (s *State) rememberArticleNamesFromResult(res *desktop.SalesAnalysisResult) {
	if res == nil {
		return
	}
	s.rememberArticleNames(res.Items)
	for _, p := range res.Periods {
		s.rememberArticleNames(p.Items)
	}
}

func (s *State) refreshArticleNamesFromState() {
	s.rememberArticleNamesFromResult(s.analysisResult)
	for _, rows := range s.analysisPeriodItems {
		s.rememberRowNames(rows)
	}
}

func (s *State) openExternalURL(url string) {
	if s.openURLFn != nil {
		_ = s.openURLFn(url)
		return
	}
	if s.win != nil {
		s.runAsync(func() {
			_ = mygo.Shell.OpenExternal(url)
		})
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
		s.mcpErr = formatBackendError(s.settings.Locale, pubErr)
		s.mcpMu.Unlock()
		s.update(func() {})
		return
	}
	mux := http.NewServeMux()
	token := strings.TrimSpace(s.settingsMCPToken)
	if token == "" {
		token = strings.TrimSpace(s.settings.MCPBearerToken)
	}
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
			s.mcpErr = formatBackendError(s.settings.Locale, err)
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
	s.stopUpdatePolling()
	if s.themeOff != nil {
		s.themeOff()
		s.themeOff = nil
	}
	s.StopMCPRelay()
	s.StopMCPHTTP()
	s.StopRelay()
}

func (s *State) refreshProfiles() {
	s.profilesLoading = true
	s.runAsync(func() {
		profiles, err := s.app.ListProfiles()
		s.update(func() {
			s.profilesLoading = false
			if err != nil {
				s.profilesErr = formatBackendError(s.settings.Locale, err)
				return
			}
			s.profiles = sortProfilesByPriority(profiles)
			s.profilesErr = ""
		})
	})
}

func (s *State) isBusy() bool {
	return s.analysisBusy || s.excelBusy || s.accountsBusy || s.manBusy || s.updateBusy
}
