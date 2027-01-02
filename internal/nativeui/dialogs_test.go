package nativeui

import (
	"fmt"
	"math"
	"slices"
	"testing"
	"time"

	"github.com/Miku0139oao/rta-sales-client-go/desktop"
	"github.com/Miku0139oao/rta-sales-client-go/internal/analysiscore"
	"github.com/egoist/mygo/ui"
)

func contrast(a, b ui.Color) float64 {
	lum := func(c ui.Color) float64 {
		s := c.SRGB()
		lin := func(v uint8) float64 {
			x := float64(v) / 255
			if x <= 0.04045 {
				return x / 12.92
			}
			return math.Pow((x+0.055)/1.055, 2.4)
		}
		return 0.2126*lin(s.R) + 0.7152*lin(s.G) + 0.0722*lin(s.B)
	}
	x, y := lum(a), lum(b)
	return (max(x, y) + 0.05) / (min(x, y) + 0.05)
}

func TestPaletteContrast(t *testing.T) {
	for name, p := range map[string]*palette{"light": &lightPalette, "dark": &darkPalette} {
		check := func(what string, fg, bg ui.Color, want float64) {
			if got := contrast(fg, bg); got < want {
				t.Errorf("%s %s: contrast %.2f, want at least %.1f", name, what, got, want)
			}
		}
		for surface, bg := range map[string]ui.Color{
			"page": p.pageBottom, "rail": p.railTop, "card": p.card, "inner": p.cardInner,
			"inset": p.panelInset, "overlay": p.overlay, "field": p.field, "segment": p.segment,
		} {
			check("ink on "+surface, p.ink, bg, 7)
			check("body on "+surface, p.body, bg, 4.5)
			check("accentInk on "+surface, p.accentInk, bg, 4.5)
			if surface != "segment" { // holds only the chosen label, in accentInk
				check("muted on "+surface, p.muted, bg, 4.5)
				check("good on "+surface, p.good.ink, bg, 4.5)
				check("bad on "+surface, p.bad.ink, bg, 4.5)
				check("warn on "+surface, p.warn.ink, bg, 4.5)
			}
		}
		check("button text", p.onAccent, p.accentFill, 4.5)
		check("button text hovered", p.onAccent, p.accentHover, 4.2)
		check("selected text", p.accentInk, p.navActive, 4.5)
		check("text on selected", p.muted, p.navActive, 4.0)
		for what, colors := range map[string]tone{"good": p.good, "info": p.info, "warn": p.warn, "bad": p.bad} {
			check(what+" notice", colors.ink, colors.background, 4.5)
		}
	}
	p := &darkPalette
	steps := []ui.Color{p.railTop, p.pageBottom, p.card, p.overlay, p.panelInset, p.segment}
	for i := 1; i < len(steps); i++ {
		if contrast(steps[i], ui.Hex("#000000")) <= contrast(steps[i-1], ui.Hex("#000000")) {
			t.Errorf("dark surface %d is not lighter than the one below it", i)
		}
	}
	for i, slice := range p.slices {
		if got := contrast(slice, p.card); got < 3 {
			t.Errorf("dark chart colour %d: contrast %.2f on a card, want at least 3", i, got)
		}
	}
}

func TestThemeChoiceReachesTheWindow(t *testing.T) {
	st := newLayoutState(t)
	var got []string
	st.setThemeFn = func(theme string) { got = append(got, theme) }
	st.activePage, st.settingsTab = pageSettings, settingsTabGeneral
	tt := ui.NewTester(st.View, 1280, 820)
	tt.Frame()
	for _, label := range []string{"深色", "亮色", "跟隨系統"} {
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		tt.Advance(time.Second)
	}
	if want := []string{"dark", "light", "system"}; !slices.Equal(got, want) {
		t.Fatalf("window themes = %q, want %q", got, want)
	}
}

func waitIdle(t *testing.T, tt *ui.Tester, busy func() bool) {
	t.Helper()
	for range 400 {
		tt.Frame()
		if !busy() {
			tt.Advance(time.Second)
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("still busy")
}

func TestItemCodeGroupAddRemoveUndo(t *testing.T) {
	st := newLayoutState(t)
	group, err := st.app.SaveManCodeGroup(desktop.SaveManCodeGroupRequest{Name: "樂道", Codes: []string{"100001", "100002", "100003"}})
	if err != nil {
		t.Fatal(err)
	}
	other, err := st.app.SaveManCodeGroup(desktop.SaveManCodeGroupRequest{Name: "草姬", Codes: []string{"200001"}})
	if err != nil {
		t.Fatal(err)
	}
	st.manGroups = []desktop.ManCodeGroup{group, other}
	st.latestArticleNames = map[string]string{"100002": "靈芝孢子油", "200001": "草本膠囊"}
	st.selectManGroup(group)
	st.activePage = pageItemCodes
	tt := ui.NewTester(st.View, 1024, 680)
	tt.Frame()
	busy := func() bool {
		st.headlessMu.Lock()
		defer st.headlessMu.Unlock()
		return st.manBusy
	}
	codes := func() []string { g, _ := findManCodeGroup(st.manGroups, group.ID); return g.Codes }

	// A column copied from Excel, with one code that is already there.
	if err := tt.Click("要加入的貨號"); err != nil {
		t.Fatal(err)
	}
	tt.SetClipboard("100004\r\n100002\r\n100005\r\n")
	tt.Key(ui.Cmd, ui.KeyV)
	tt.Frame()
	if !tt.HasText("其中 1 個已經在這一組，會自動略過。") {
		t.Fatalf("expected a duplicate hint, got %q", tt.Texts())
	}
	if err := tt.Click("加入 2 個"); err != nil {
		t.Fatal(err)
	}
	waitIdle(t, tt, busy)
	if want := []string{"100001", "100002", "100003", "100004", "100005"}; !slices.Equal(codes(), want) {
		t.Fatalf("codes after paste = %q, want %q", codes(), want)
	}

	if err := tt.Click("移除 靈芝孢子油"); err != nil {
		t.Fatal(err)
	}
	waitIdle(t, tt, busy)
	if slices.Contains(codes(), "100002") || !tt.HasText("已移除「靈芝孢子油」。") {
		t.Fatalf("expected the product gone with an undo, got %q", codes())
	}
	if err := tt.Click("復原"); err != nil {
		t.Fatal(err)
	}
	waitIdle(t, tt, busy)
	if got := codes(); len(got) != 5 || got[1] != "100002" {
		t.Fatalf("expected undo to restore the order, got %q", got)
	}

	// Searching by product name finds the group that holds it.
	st.manSearch = "草本"
	tt.Frame()
	if _, ok := tt.Find("樂道"); !ok || !tt.HasText("草本膠囊") {
		t.Fatalf("expected the matching product under its group, got %q", tt.Texts())
	}
	if err := tt.Click("草姬"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if st.manSelectedID != other.ID {
		t.Fatal("expected a click to open the other group")
	}
	if err := tt.Click("看這組的銷售"); err != nil {
		t.Fatal(err)
	}
	if st.activePage != pageAnalysis || st.analysisGroupID != other.ID {
		t.Fatalf("expected sales filtered to the group, got page %q group %q", st.activePage, st.analysisGroupID)
	}
}

func TestProductDetailsPutSellingStoresFirst(t *testing.T) {
	st := newLayoutState(t)
	stores := []analysiscore.SalesAnalysisStoreSummary{{BusinessID: "S01", Label: "信義店"}, {BusinessID: "S02", Label: "中山店"}, {BusinessID: "S03", Label: "板橋店"}}
	period := func(key, from, to string) analysiscore.SalesAnalysisPeriodResult {
		return analysiscore.SalesAnalysisPeriodResult{Key: key, From: from, To: to, Complete: true, SuccessfulStores: 3, ItemCount: 2, Stores: stores}
	}
	sale := func(store string, amount, qty float64) analysiscore.SalesAnalysisItem {
		return analysiscore.SalesAnalysisItem{StoreID: store, ArticleCode: "A1", ArticleName: "托特包", NetSalesAmount: amount, SaleAmount: amount, NetQuantity: qty}
	}
	st.analysisResult = &desktop.SalesAnalysisResult{From: "2026-08-01", To: "2026-08-31", Complete: true, Periods: []analysiscore.SalesAnalysisPeriodResult{
		period("current", "2026-08-01", "2026-08-31"), period("previous", "2026-07-01", "2026-07-31"),
	}}
	st.analysisPeriodItems = packPeriods(map[string][]analysiscore.SalesAnalysisItem{
		"current":  {sale("S01", 100, 1), sale("S03", 300, 3)},
		"previous": {sale("S02", 500, 5)},
	})
	tt := ui.NewTester(st.View, 1024, 680)
	tt.Frame()
	st.openProductDetails("A1", "托特包")
	tt.Frame()
	tt.Advance(time.Second)
	for _, want := range []string{"HK$400", "比上期少 HK$100（-20.0%）", "沒有賣出：中山店", "2 間，共 3 間"} {
		if !tt.HasText(want) {
			t.Errorf("missing %q in %q", want, tt.Texts())
		}
	}
	best, _ := tt.Find("板橋店")
	next, _ := tt.Find("信義店")
	if best.Y >= next.Y {
		t.Errorf("expected the best-selling store first: %v, %v", best, next)
	}

	// Picking a period switches the store list to it.
	if err := tt.Click("上期"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if !tt.HasText("沒有賣出：信義店、板橋店") {
		t.Errorf("expected last period's stores, got %q", tt.Texts())
	}
	if err := tt.Click("關閉"); err != nil {
		t.Fatal(err)
	}
	if st.productDetailOpen {
		t.Error("expected the close button to close the dialog")
	}
}

func TestStorePickerRowsAndSavedQueryMenu(t *testing.T) {
	st := newLayoutState(t)
	st.profiles = []desktop.Profile{{ID: "p1", DisplayName: "主帳號", Enabled: true, HasCredentials: true}}
	st.analysisProfileID = "p1"
	for i := range 3 {
		st.analysisStores = append(st.analysisStores, desktop.SalesAnalysisStore{BusinessID: fmt.Sprintf("S%d", i), Label: fmt.Sprintf("第%d店", i)})
	}
	st.analysisSelected = map[string]bool{}
	st.analysisStoreModal = true
	tt := ui.NewTester(st.View, 1024, 680)
	tt.Frame()
	tt.Advance(time.Second)
	// The far end of a row works too, not only its box.
	r, ok := tt.Find("S1")
	if !ok {
		t.Fatal("no store row")
	}
	tt.ClickAt(r.X+r.W/2, r.Y+r.H/2)
	if !st.analysisSelected["S1"] || len(st.analysisSelected) != 1 {
		t.Fatalf("expected one store picked, got %v", st.analysisSelected)
	}
	if err := tt.Click("全部門店"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("使用這 3 間門店"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if st.analysisStoreModal {
		t.Fatal("expected the picker to close")
	}

	st.analysisPresets = []AnalysisPreset{{ID: "a", Name: "北區月報", PeriodMode: analysisModeMonth, MonthMode: "current", Month: "2026-08", ProfileID: "p1", StoreIDs: []string{"S0"}}}
	st.openPresetsModal()
	tt.Frame()
	tt.Advance(time.Second)
	if !tt.HasText("每次查本月 · 1 間門店") {
		t.Fatalf("expected a plain summary, got %q", tt.Texts())
	}
	if err := tt.Click("更多動作"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if err := tt.ChooseMenuItem("刪除…"); err != nil {
		t.Fatalf("%v; menu %q", err, tt.Menu())
	}
	tt.Advance(time.Second)
	if len(st.analysisPresets) != 1 || !tt.HasText("刪除「北區月報」？") {
		t.Fatal("expected a question before deleting")
	}
	if err := tt.Click("刪除"); err != nil {
		t.Fatal(err)
	}
	if len(st.analysisPresets) != 0 {
		t.Fatal("expected the saved query to be deleted")
	}
}
