package nativeui

import (
	"fmt"
	"testing"
	"time"

	"github.com/Miku0139oao/rta-sales-client-go/desktop"
	"github.com/Miku0139oao/rta-sales-client-go/internal/analysiscore"
	"github.com/egoist/mygo/ui"
)

func TestFormatHumanRange(t *testing.T) {
	cases := []struct{ locale, from, to, want string }{
		{"zh-TW", "2026-08-01", "2026-08-31", "2026年8月"},
		{"zh-TW", "2026-08-01", "2026-08-16", "2026年8月1日 – 16日"},
		{"zh-TW", "2026-07-20", "2026-08-16", "2026年7月20日 – 8月16日"},
		{"zh-TW", "2026-12-20", "2027-01-02", "2026年12月20日 – 2027年1月2日"},
		{"zh-TW", "2026-08-05", "2026-08-05", "2026年8月5日"},
		{"en", "2026-02-01", "2026-02-28", "February 2026"},
		{"en", "2026-08-01", "2026-08-16", "Aug 1 – 16, 2026"},
		{"en", "x", "y", "x – y"},
	}
	for _, tc := range cases {
		if got := formatHumanRange(tc.locale, tc.from, tc.to); got != tc.want {
			t.Errorf("%s %s..%s: got %q, want %q", tc.locale, tc.from, tc.to, got, tc.want)
		}
	}
}

func newLayoutState(t *testing.T) *State {
	t.Helper()
	app, err := desktop.NewHeadlessApp(desktop.HeadlessOptions{Root: t.TempDir(), RuntimeLabel: "test-layout"})
	if err != nil {
		t.Fatalf("NewHeadlessApp: %v", err)
	}
	st := New(app, Options{SystemDarkFn: func() bool { return false }})
	st.settings.Locale = "zh-TW"
	st.activePage = pageAnalysis
	st.profilesLoading = false
	return st
}

func TestSetupSaysWhatIsMissing(t *testing.T) {
	st := newLayoutState(t)
	st.profiles = nil
	tt := ui.NewTester(st.View, 1280, 820)
	tt.Frame()
	if !tt.HasText("先加入一個 RTA 帳號") {
		t.Fatalf("expected the no-account guide, got %q", tt.Texts())
	}

	st.profiles = []desktop.Profile{{ID: "p1", DisplayName: "主帳號", Enabled: true, HasCredentials: true}}
	st.analysisProfileID = "p1"
	st.analysisStores = []desktop.SalesAnalysisStore{{BusinessID: "S01"}}
	st.analysisSelected = map[string]bool{}
	tt.Frame()
	if !tt.HasText("請至少選一間門店。") {
		t.Fatalf("expected the missing-store reason, got %q", tt.Texts())
	}
	st.analysisSelected = map[string]bool{"S01": true}
	tt.Frame()
	if !st.canRunAnalysis() || tt.HasText("請至少選一間門店。") {
		t.Fatalf("expected a runnable query without a blocking reason")
	}
}

func TestMonthPickerStepsAndPicks(t *testing.T) {
	st := newLayoutState(t)
	st.profiles = []desktop.Profile{{ID: "p1", DisplayName: "主帳號", Enabled: true, HasCredentials: true}}
	st.analysisProfileID = "p1"
	st.analysisMode = analysisModeMonth
	last := time.Now().Year() - 1
	st.analysisMonth = fmt.Sprintf("%d-03", last)
	tt := ui.NewTester(st.View, 1280, 820)
	tt.Frame()
	if err := tt.Click("上個月"); err != nil {
		t.Fatal(err)
	}
	if want := fmt.Sprintf("%d-02", last); st.analysisMonth != want {
		t.Fatalf("previous month: got %q, want %q", st.analysisMonth, want)
	}
	if err := tt.Click(fmt.Sprintf("%d年2月", last)); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if err := tt.Click("11月"); err != nil {
		t.Fatal(err)
	}
	if want := fmt.Sprintf("%d-11", last); st.analysisMonth != want || st.monthPickerOpen {
		t.Fatalf("picked month: got %q open=%v, want %q closed", st.analysisMonth, st.monthPickerOpen, want)
	}
}

func TestReportMenusAndFilterPanel(t *testing.T) {
	st := newLayoutState(t)
	st.analysisResult = &desktop.SalesAnalysisResult{
		From: "2026-08-01", To: "2026-08-16", Complete: true, SelectedStores: 1, SuccessfulStores: 1,
		Periods: []analysiscore.SalesAnalysisPeriodResult{{Key: "current", From: "2026-08-01", To: "2026-08-16"}},
	}
	tt := ui.NewTester(st.View, 1280, 820)
	tt.Frame()

	if err := tt.Click("匯出"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if err := tt.ChooseMenuItem("分店、分組匯出…"); err != nil {
		t.Fatalf("%v; menu %q", err, tt.Menu())
	}
	tt.Advance(time.Second)
	if !st.exportModalOpen {
		t.Fatal("expected the export dialog to open from the menu")
	}
	st.exportModalOpen = false
	tt.Frame()
	tt.Advance(time.Second)

	// The filter button toggles its panel, and an exclusion shows as a chip.
	for i, want := range []bool{true, false, true} {
		r, ok := tt.Find("篩選")
		if !ok {
			t.Fatal("no filter button")
		}
		// At a point, since the open panel takes the press first.
		tt.ClickAt(r.X+r.W/2, r.Y+r.H/2)
		tt.Advance(time.Second)
		if open := st.analysisOpenFacet > 0; open != want {
			t.Fatalf("click %d: filter panel open=%v, want %v", i+1, open, want)
		}
	}
	if err := tt.Click("不計印花"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyEscape)
	tt.Advance(time.Second)
	if !st.analysisExclStamps || !tt.HasText("篩選 (1)") {
		t.Fatalf("expected one active filter, got %q", tt.Texts())
	}
	if err := tt.Click("全部清除"); err != nil {
		t.Fatal(err)
	}
	if st.analysisExclStamps {
		t.Fatal("expected Clear all to drop the exclusion too")
	}
}
