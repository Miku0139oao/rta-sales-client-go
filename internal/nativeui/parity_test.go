package nativeui

import (
	"context"
	"errors"
	"image/png"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/Miku0139oao/rta-sales-client-go/desktop"
	"github.com/Miku0139oao/rta-sales-client-go/internal/analysiscore"
	"github.com/Miku0139oao/rta-sales-client-go/internal/mcpserver"
	"github.com/egoist/mygo/ui"
)

func TestItemCodesLogic(t *testing.T) {
	got := splitManCodes(" 1001, 1002，1003\n1004\t1005  ")
	want := []string{"1001", "1002", "1003", "1004", "1005"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("splitManCodes=%v want %v", got, want)
	}

	if n := parseUniqueCodeCount("A1，A2, A1\nA3 A2"); n != 3 {
		t.Fatalf("parseUniqueCodeCount=%d want 3", n)
	}

	merged, added, skipped := mergeNewManCodes([]string{"A1", "A2"}, []string{"A2", "A3", "A3", "A4", "A1"})
	if !reflect.DeepEqual(added, []string{"A3", "A4"}) {
		t.Fatalf("added=%v want [A3 A4]", added)
	}
	if skipped != 3 {
		t.Fatalf("skipped=%d want 3", skipped)
	}
	if !reflect.DeepEqual(merged, []string{"A1", "A2", "A3", "A4"}) {
		t.Fatalf("merged=%v want [A1 A2 A3 A4]", merged)
	}

	groups := []desktop.ManCodeGroup{
		{ID: "g1", Name: "保健品", Codes: []string{"H001", "H002"}},
		{ID: "g2", Name: "Skin Care", Codes: []string{"S100"}},
	}
	if f := filterManCodeGroups(groups, "h002"); len(f) != 1 || f[0].ID != "g1" {
		t.Fatalf("filter by code got %+v", f)
	}
	if f := filterManCodeGroups(groups, "skin"); len(f) != 1 || f[0].ID != "g2" {
		t.Fatalf("filter by name got %+v", f)
	}
	if f := filterManCodeGroups(groups, "missing"); len(f) != 0 {
		t.Fatalf("expected no matches, got %+v", f)
	}

	if msg := validateManCodeGroupName("zh-TW", groups, "", "  "); msg == "" {
		t.Fatalf("expected required error for empty name")
	}
	if msg := validateManCodeGroupName("zh-TW", groups, "", "保健品"); !strings.Contains(msg, "已存在") {
		t.Fatalf("expected duplicate name error, got %q", msg)
	}
	if msg := validateManCodeGroupName("zh-TW", groups, "g1", "保健品"); msg != "" {
		t.Fatalf("editing same group with same name should pass, got %q", msg)
	}

	if manEditorDirty(groups, "g1", "保健品", "H001\nH002", "") {
		t.Fatalf("expected clean editor for unmodified saved group")
	}
	if !manEditorDirty(groups, "g1", "保健品", "H001\nH002", "H003") {
		t.Fatalf("expected dirty editor when paste draft is non-empty")
	}
	if !manEditorDirty(groups, "", "新組別", "", "") {
		t.Fatalf("expected dirty editor when creating with name")
	}
	if !reflect.DeepEqual(removeManCode([]string{"A", "B", "C"}, "B"), []string{"A", "C"}) {
		t.Fatalf("removeManCode failed")
	}
}

func TestSettingsLogicAndPersistence(t *testing.T) {
	if got := normalizeMaxJobs(5000); got != 2000 {
		t.Fatalf("normalizeMaxJobs(5000)=%d want 2000", got)
	}
	if got := normalizeMaxJobs(0); got != 2000 {
		t.Fatalf("normalizeMaxJobs(0)=%d want 2000", got)
	}
	if got := normalizeConcurrency(50); got != 48 {
		t.Fatalf("normalizeConcurrency(50)=%d want 48", got)
	}
	if got := normalizeConcurrency(100); got != 80 {
		t.Fatalf("normalizeConcurrency(100)=%d want 80", got)
	}
	if got := normalizeConcurrency(160); got != 160 {
		t.Fatalf("normalizeConcurrency(160)=%d want 160", got)
	}
	if got := normalizeSimulateStoreCount(12); got != 16 {
		t.Fatalf("normalizeSimulateStoreCount(12)=%d want 16", got)
	}
	if got := normalizeSimulateStoreCount(3); got != 0 {
		t.Fatalf("normalizeSimulateStoreCount(3)=%d want 0", got)
	}

	if _, err := validateMaxJobsText("zh-TW", "2001"); err == "" {
		t.Fatalf("expected error for maxJobs > 2000")
	}
	if _, err := validateRankingLimitText("zh-TW", "4"); err == "" {
		t.Fatalf("expected error for rankingLimit < 5")
	}
	if err := validateMappingFile("zh-TW", true, ""); err == "" {
		t.Fatalf("expected error when mapping enabled with empty path")
	}
	if err := validateMappingFile("zh-TW", true, "C:/tmp/map.xlsx"); err == "" {
		t.Fatalf("expected error for non-json/csv mapping")
	}
	if err := validateMappingFile("zh-TW", true, "C:/tmp/map.csv"); err != "" {
		t.Fatalf("expected valid csv mapping, got %q", err)
	}
	if err := validateMappingFile("zh-TW", false, "invalid.txt"); err != "" {
		t.Fatalf("expected disabled mapping to skip validation, got %q", err)
	}
	if err := validateMCPPublicURL("zh-TW", "https://rta.example.com"); err != "" {
		t.Fatalf("expected valid https origin URL, got %q", err)
	}
	if err := validateMCPPublicURL("zh-TW", "ftp://bad.example.com"); err == "" {
		t.Fatalf("expected invalid scheme error")
	}

	saved := defaultSettings()
	draft := settingsDraft{
		maxJobsText:        "2000",
		concurrency:        160,
		useLocalMapping:    false,
		mappingPath:        "",
		simulateStoreCount: 0,
		rankingLimit:       24,
		rankingLimitText:   "24",
		mcpAddr:            saved.MCPHTTPAddr,
		mcpPublicURL:       "",
		mcpToken:           "",
	}
	if computeSettingsDirty(saved, draft) {
		t.Fatalf("expected clean settings draft")
	}
	draft.mcpToken = "secret-123"
	if !computeSettingsDirty(saved, draft) {
		t.Fatalf("expected dirty when MCP bearer token changed")
	}

	custom := defaultSettings()
	custom.Theme = "dark"
	custom.Locale = "en"
	custom.AutoCheckUpdates = boolPtr(false)
	custom.MaxJobs = 500
	custom.Concurrency = 32
	custom.SimulateStoreCount = 16
	custom.RankingLimit = 10
	custom.UseLocalMapping = true
	custom.MappingPath = "C:/map.json"
	reset := recommendedSettings(custom)
	if reset.Theme != "dark" || reset.Locale != "en" || reset.autoCheckUpdatesEnabled() {
		t.Fatalf("recommendedSettings must preserve theme, locale, and autoCheckUpdates: %+v", reset)
	}
	if reset.MaxJobs != 2000 || reset.Concurrency != 160 || reset.SimulateStoreCount != 0 || reset.RankingLimit != 24 || reset.UseLocalMapping || reset.MappingPath != "" {
		t.Fatalf("recommendedSettings did not reset workload fields: %+v", reset)
	}

	dir := t.TempDir()
	custom.MCPBearerToken = "tok-persist"
	if err := saveSettings(dir, custom); err != nil {
		t.Fatalf("saveSettings: %v", err)
	}
	loaded := loadSettings(dir)
	if loaded.MCPBearerToken != "tok-persist" || loaded.SimulateStoreCount != 16 || loaded.autoCheckUpdatesEnabled() {
		t.Fatalf("loaded settings mismatch: %+v", loaded)
	}
}

func TestUpdaterLogicAndErrors(t *testing.T) {
	for _, phase := range []string{"", "idle", "checking", "current", "available", "error"} {
		if updateIsExclusive(phase) {
			t.Fatalf("phase %q must not be exclusive", phase)
		}
	}
	for _, phase := range []string{"preparing", "verifying-current", "downloading", "starting-helper", "ready", "cancelling", "committing", "committed", "blocked"} {
		if !updateIsExclusive(phase) {
			t.Fatalf("phase %q must be exclusive", phase)
		}
		if updateStageText("zh-TW", phase) == "" || updateStageText("en", phase) == "" {
			t.Fatalf("phase %q missing localized text", phase)
		}
	}
	if !updateCancellationClosed("committing") || !updateCancellationClosed("committed") || updateCancellationClosed("ready") {
		t.Fatalf("updateCancellationClosed mismatch")
	}
	ownerMsg := updateFailureText("zh-TW", &desktop.UpdateStatus{ErrorCode: "unsafe_owner", ErrorPath: `C:\app`}, "raw")
	if !strings.Contains(ownerMsg, "擁有者") || !strings.Contains(ownerMsg, `C:\app`) {
		t.Fatalf("unexpected unsafe_owner message: %q", ownerMsg)
	}
	permMsg := updateFailureText("en", &desktop.UpdateStatus{ErrorCode: "unsafe_permissions", ErrorPath: `C:\app`}, "raw")
	if !strings.Contains(permMsg, "permissions") || !strings.Contains(permMsg, `C:\app`) {
		t.Fatalf("unexpected unsafe_permissions message: %q", permMsg)
	}

	s := defaultSettings()
	if !shouldAutoCheckUpdates(s, nil) {
		t.Fatalf("expected auto-check enabled by default")
	}
	s.AutoCheckUpdates = boolPtr(false)
	if shouldAutoCheckUpdates(s, nil) {
		t.Fatalf("expected auto-check disabled when false")
	}
	s.AutoCheckUpdates = boolPtr(true)
	if shouldAutoCheckUpdates(s, &desktop.UpdateStatus{Phase: "downloading"}) {
		t.Fatalf("expected auto-check skipped during exclusive phase")
	}

	// Ensure zh-TW backend errors do not leak raw English Go errors for known or unknown codes.
	if msg := formatBackendError("zh-TW", errors.New("group name already exists")); !strings.Contains(msg, "已存在") {
		t.Fatalf("expected localized itemcode duplicate error, got %q", msg)
	}
	if msg := formatBackendError("zh-TW", errors.New("some weird internal english error")); strings.Contains(msg, "weird") {
		t.Fatalf("zh-TW must not leak raw English backend error: %q", msg)
	}
}

func TestActivityNoticeAndParitySnapshots(t *testing.T) {
	ctx := context.Background()
	app, err := desktop.NewHeadlessApp(desktop.HeadlessOptions{
		Root:         t.TempDir(),
		RuntimeLabel: "test-parity",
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

	st := New(app, Options{SystemDarkFn: func() bool { return false }, MCPServer: mcpSrv})
	if _, vis := st.currentActivity(); vis {
		t.Fatalf("expected activity hidden when idle")
	}
	st.analysisBusy = true
	st.analysisPhase = "current"
	st.analysisCurrent = 3
	st.analysisTotal = 10
	st.analysisScope = "本期 · 台北信義店"
	st.analysisOpID = "op-1"
	act, vis := st.currentActivity()
	if !vis || act.Phase != "current" || act.Current != 3 || act.Total != 10 || !st.canCancelActivity(act) {
		t.Fatalf("unexpected active analysis activity: %+v vis=%v", act, vis)
	}

	st.manGroups = []desktop.ManCodeGroup{
		{ID: "g1", Name: "主力商品", Codes: []string{"552646", "552647", "552648"}},
		{ID: "g2", Name: "護膚重點", Codes: []string{"610001"}},
	}
	st.rememberArticleNames([]analysiscore.SalesAnalysisItem{
		{ArticleCode: "552646", ArticleName: "保濕修護精華液 50ml"},
		{ArticleCode: "552647", ArticleName: "極效維他命 C 錠"},
	})
	st.selectManGroup(st.manGroups[0])
	st.updateStatus = &desktop.UpdateStatus{
		CurrentVersion:   "v1.4.0",
		Phase:            "available",
		CandidateID:      "cand-1",
		AvailableVersion: "v1.5.0",
		ReleaseNotes:     "- 改善查詢穩定度\n- 新增更新視窗",
		ChangelogVersion: "1.5.0",
		ChangelogBody:    "- 改善查詢穩定度\n- 新增更新視窗",
		InstallSupported: true,
	}

	tt := ui.NewTester(st.View, 1400, 880)
	st.activePage = pageItemCodes
	tt.Frame()
	tt.Advance(time.Second)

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

	saveSnap("11_itemcodes_parity_with_notices")

	st.analysisBusy = false
	st.activityError = "RTA 請求過於頻繁，請稍後重試。"
	st.activityErrorSource = "analysis"
	st.activePage = pageSettings
	st.settingsMaxJobsText = "1200" // trigger dirty banner + nav dirty dot
	tt.Frame()
	tt.Advance(time.Second)
	saveSnap("12_settings_parity_dirty_updater")
}
