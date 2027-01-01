package nativeui

import (
	"crypto/rand"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Miku0139oao/rta-sales-client-go/desktop"
	"github.com/Miku0139oao/rta-sales-client-go/internal/analysiscore"
	"github.com/Miku0139oao/rta-sales-client-go/internal/reportexport"
	"github.com/egoist/mygo/ui"
)

// Tab identifiers for the analysis view.
const (
	tabOverview   = "overview"
	tabStores     = "stores"
	tabCategories = "categories"
	tabFocus      = "focus"
	tabProducts   = "products"
	tabWeekly     = "weekly"
	tabHistory    = "history"
)

func (s *State) activeAnalysisTabs() []struct{ id, label string } {
	tabs := []struct{ id, label string }{
		{tabOverview, s.tr("總覽", "Overview")},
		{tabStores, s.tr("門店比較", "Stores")},
		{tabCategories, s.tr("類別", "Categories")},
		{tabFocus, s.tr("重點商品", "Focus")},
		{tabProducts, s.tr("商品明細", "Products")},
	}
	if strings.TrimSpace(s.analysisGroupID) == "" {
		tabs = append(tabs, struct{ id, label string }{tabWeekly, s.tr("週比較", "Weekly")})
	}
	tabs = append(tabs, struct{ id, label string }{tabHistory, s.tr("歷史", "History")})
	return tabs
}

func (s *State) activeAnalysisTabID() string {
	tabs := s.activeAnalysisTabs()
	index := s.analysisTab
	if index < 0 || index >= len(tabs) {
		index = 0
	}
	return tabs[index].id
}

func (s *State) effectiveItemPeriodKey() string {
	if key := strings.TrimSpace(s.analysisItemPeriod); key != "" {
		return key
	}
	return "current"
}

// activeViewPeriodKeys lists the periods the visible tab actually reads from
// analyzed item rows. The current/previous pair feeds insights and totals on
// every tab; other periods are pulled in only when the active view needs them.
func (s *State) activeViewPeriodKeys() []string {
	if s.analysisResult == nil {
		return nil
	}
	needs := map[string]bool{"current": true, "previous": true}
	f := s.currentFilterSpec()
	scoped := f.hasProductScope() || f.ExcludeZeroGifts || f.ExcludeStamps
	switch s.activeAnalysisTabID() {
	case tabOverview:
		if scoped {
			for _, p := range s.analysisResult.Periods {
				needs[p.Key] = true
			}
		}
	case tabStores:
		if scoped {
			needs["yearAgo"] = true
			needs["lastYear"] = true
		}
	case tabCategories:
		needs["previous2"] = true
		needs["yearAgo"] = true
		needs["lastYear"] = true
	case tabProducts:
		needs[s.effectiveItemPeriodKey()] = true
	}
	if s.productDetailOpen {
		// The product details dialog spans every period and store.
		for _, p := range s.analysisResult.Periods {
			needs[p.Key] = true
		}
	}
	keys := make([]string, 0, len(s.analysisResult.Periods))
	for _, p := range s.analysisResult.Periods {
		if needs[p.Key] {
			keys = append(keys, p.Key)
		}
	}
	return keys
}

// activeViewRequiredPeriodKeys lists the periods whose item rows the visible
// view's export/copy tables actually read. Weekly, Focus and unscoped Stores
// tables come from summaries and need no item rows.
func (s *State) activeViewRequiredPeriodKeys() []string {
	if s.analysisResult == nil {
		return nil
	}
	tab := s.activeAnalysisTabID()
	switch tab {
	case tabWeekly, tabFocus, tabHistory:
		return nil
	case tabStores:
		f := s.currentFilterSpec()
		if !f.hasProductScope() && !f.ExcludeZeroGifts && !f.ExcludeStamps {
			return nil
		}
		return s.activeViewPeriodKeys()
	case tabProducts:
		key := s.effectiveItemPeriodKey()
		for _, p := range s.analysisResult.Periods {
			if p.Key == key {
				return []string{key}
			}
		}
		return nil
	case tabOverview:
		needs := map[string]bool{"current": true, "previous": true}
		f := s.currentFilterSpec()
		if f.hasProductScope() || f.ExcludeZeroGifts || f.ExcludeStamps {
			needs["yearAgo"] = true
			needs["lastYear"] = true
		}
		keys := make([]string, 0, len(s.analysisResult.Periods))
		for _, p := range s.analysisResult.Periods {
			if needs[p.Key] {
				keys = append(keys, p.Key)
			}
		}
		return keys
	}
	return s.activeViewPeriodKeys()
}

// activeViewItemsReady reports whether every period the visible view's tables
// read from item rows has been hydrated. Data actions stay disabled until then.
func (s *State) activeViewItemsReady() bool {
	if s.analysisResult == nil || s.analysisResult.OperationID == "" || s.analysisExpired {
		return true
	}
	for _, key := range s.activeViewRequiredPeriodKeys() {
		if _, ok := s.analysisPeriodItems[key]; !ok {
			return false
		}
	}
	return true
}

// resetHydrationForOperation discards hydrated rows, in-flight requests and
// failures for the report operation so the active view fetches fresh rows.
func (s *State) resetHydrationForOperation(opID string) {
	s.analysisPeriodItems = make(map[string][]analysiscore.SalesAnalysisItem)
	s.analysisPeriodItemsOp = opID
	s.analysisHydrationFailures = make(map[string]string)
	s.analysisHydratingKeys = make(map[string]bool)
	s.analysisItemsEpoch++
	s.analysisHydrationGen++
	s.syncHydrationLoading()
	s.analysisItemResult = reportexport.UnpackedItemPage{}
	s.clearAnalysisDerived()
}

func (s *State) prunePeriodItems(keep map[string]bool) {
	removed := false
	for key := range s.analysisPeriodItems {
		if !keep[key] {
			delete(s.analysisPeriodItems, key)
			removed = true
		}
	}
	failuresChanged := false
	for key := range s.analysisHydrationFailures {
		if !keep[key] {
			delete(s.analysisHydrationFailures, key)
			failuresChanged = true
		}
	}
	pendingChanged := false
	for key := range s.analysisHydratingKeys {
		if !keep[key] {
			pendingChanged = true
			break
		}
	}
	if pendingChanged {
		// Cancel the whole in-flight generation so stale responses from the
		// pruned requests can never touch newly issued ones; ensure callers
		// immediately re-request whatever the active view still needs.
		s.analysisHydratingKeys = make(map[string]bool)
		s.analysisHydrationGen++
	}
	if removed {
		s.analysisItemsEpoch++
	}
	if failuresChanged {
		s.syncHydrationErrSummary()
	}
	if removed || failuresChanged || pendingChanged {
		s.syncHydrationLoading()
	}
}

func (s *State) syncHydrationLoading() {
	if len(s.analysisHydratingKeys) == 0 {
		s.analysisItemsLoading = false
		s.analysisHydratingPeriod = ""
		return
	}
	s.analysisItemsLoading = true
	if s.analysisResult != nil {
		for _, p := range s.analysisResult.Periods {
			if s.analysisHydratingKeys[p.Key] {
				s.analysisHydratingPeriod = periodDisplayLabel(p, s.settings.Locale)
				return
			}
		}
	}
	s.analysisHydratingPeriod = ""
}

// ensureActiveViewHydrated keeps exactly the active view's required periods
// hydrated: releases rows other views pulled in, then requests missing ones.
func (s *State) ensureActiveViewHydrated() {
	if s.analysisResult == nil || s.analysisResult.OperationID == "" || s.analysisExpired {
		return
	}
	keys := s.activeViewPeriodKeys()
	keep := make(map[string]bool, len(keys))
	for _, key := range keys {
		keep[key] = true
	}
	s.prunePeriodItems(keep)
	s.hydratePeriods(keys)
}

// onAnalysisDataReady runs after a new report is in place (query completion,
// retry, restored snapshot or backend update).
func (s *State) onAnalysisDataReady() {
	s.ensureActiveViewHydrated()
	if s.activeAnalysisTabID() == tabProducts {
		s.refreshItemsPage()
	}
	s.loadArticleNamesForCurrent()
}

// loadArticleNamesForCurrent collects code→name pairs from every period's
// packed rows without hydrating full item rows, for the item-code groups page.
func (s *State) loadArticleNamesForCurrent() {
	if s.analysisResult == nil || s.analysisResult.OperationID == "" || s.analysisExpired {
		return
	}
	opID := s.analysisResult.OperationID
	s.runAsync(func() {
		names, err := s.app.GetSalesAnalysisArticleNames(desktop.OperationRequest{OperationID: opID})
		if err != nil || len(names) == 0 {
			return
		}
		s.update(func() {
			if s.analysisResult == nil || s.analysisResult.OperationID != opID {
				return
			}
			if s.latestArticleNames == nil {
				s.latestArticleNames = make(map[string]string, len(names))
			}
			for code, name := range names {
				s.latestArticleNames[code] = name
			}
		})
	})
}

func (s *State) currentFilterSpec() itemFilterSpec {
	f := itemFilterSpec{
		Search:           s.analysisGlobalSearchApplied,
		Facets:           s.analysisFacets,
		ExcludeZeroGifts: s.analysisExclGifts,
		ExcludeStamps:    s.analysisExclStamps,
		Uncategorized:    s.tr("未分類", "Uncategorized"),
	}
	if gid := strings.TrimSpace(s.analysisGroupID); gid != "" {
		codes := make(map[string]struct{})
		for _, g := range s.manGroups {
			if g.ID == gid {
				for _, code := range g.Codes {
					if c := strings.TrimSpace(code); c != "" {
						codes[c] = struct{}{}
					}
				}
				break
			}
		}
		f.GroupCodes = codes
	}
	return f
}

func (s *State) periodByKey(key string) *analysiscore.SalesAnalysisPeriodResult {
	if s.analysisResult == nil {
		return nil
	}
	for i := range s.analysisResult.Periods {
		p := &s.analysisResult.Periods[i]
		if p.Key == key {
			return p
		}
		if key == "yearAgo" && p.Key == "lastYear" {
			return p
		}
		if key == "yearAgoNext" && p.Key == "lastYearNext" {
			return p
		}
	}
	return nil
}

func (s *State) periodMemoByKey(key string) *analysiscore.SalesAnalysisPeriodMemo {
	if s.analysisMemo == nil {
		return nil
	}
	for i := range s.analysisMemo.Periods {
		m := &s.analysisMemo.Periods[i]
		if m.Key == key {
			return m
		}
		if key == "yearAgo" && m.Key == "lastYear" {
			return m
		}
		if key == "yearAgoNext" && m.Key == "lastYearNext" {
			return m
		}
	}
	if key == "current" && len(s.analysisMemo.Periods) > 0 && s.analysisMemo.Periods[0].Key == "" {
		return &s.analysisMemo.Periods[0]
	}
	return nil
}

func (s *State) setPeriodMode(next int) {
	if s.analysisBusy || next == s.analysisMode {
		return
	}
	if s.analysisMode == analysisModeMonth && next != analysisModeMonth {
		if from, to, ok := deriveRangeFromMonth(s.analysisMonth, time.Now()); ok {
			s.analysisFrom = from
			s.analysisTo = to
		}
	}
	s.analysisMode = next
	s.persistAnalysisQueryContext()
}

func (s *State) persistAnalysisQueryContext() {
	s.settings.AnalysisProfileID = s.analysisProfileID
	s.settings.AnalysisMode = s.analysisMode
	s.settings.AnalysisMonth = s.analysisMonth
	s.settings.AnalysisFrom = s.analysisFrom
	s.settings.AnalysisTo = s.analysisTo
	s.settings.AnalysisCatLevel = s.analysisCatLevel
	s.settings.AnalysisExclGifts = s.analysisExclGifts
	s.settings.AnalysisExclStamps = s.analysisExclStamps
	ids := make([]string, 0, len(s.analysisSelected))
	for id, ok := range s.analysisSelected {
		if ok {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	s.settings.AnalysisStoreIDs = ids
	s.persistSettings()
}

func (s *State) scheduleGlobalSearch(val string) {
	s.analysisGlobalSearch = val
	s.analysisSearchGen++
	gen := s.analysisSearchGen
	s.runAsync(func() {
		time.Sleep(200 * time.Millisecond)
		s.update(func() {
			if s.analysisSearchGen != gen {
				return
			}
			s.analysisGlobalSearchApplied = strings.TrimSpace(s.analysisGlobalSearch)
			s.analysisItemPage = 0
			s.reloadMemo()
			s.refreshItemsPage()
		})
	})
}

func (s *State) clearGlobalFilters() {
	s.analysisGlobalSearch = ""
	s.analysisGlobalSearchApplied = ""
	s.analysisSearchGen++
	s.analysisGroupID = ""
	s.analysisFacets = [5]map[string]bool{}
	s.analysisOpenFacet = 0
	s.analysisFacetSearch = ""
	s.analysisItemPage = 0
	s.reloadMemo()
	s.refreshItemsPage()
}

func (s *State) toggleFacetValue(level int, value string) {
	if level < 0 || level >= 5 {
		return
	}
	if s.analysisFacets[level] == nil {
		s.analysisFacets[level] = make(map[string]bool)
	}
	if s.analysisFacets[level][value] {
		delete(s.analysisFacets[level], value)
		if len(s.analysisFacets[level]) == 0 {
			s.analysisFacets[level] = nil
		}
	} else {
		s.analysisFacets[level][value] = true
	}
	s.analysisItemPage = 0
	s.reloadMemo()
	s.refreshItemsPage()
}

func (s *State) hasActiveGlobalFilters() bool {
	if strings.TrimSpace(s.analysisGlobalSearchApplied) != "" || strings.TrimSpace(s.analysisGroupID) != "" {
		return true
	}
	for i := range 5 {
		if len(s.analysisFacets[i]) > 0 {
			return true
		}
	}
	return false
}

func (s *State) queryValidationError() string {
	eligible := eligibleAnalysisProfiles(s.profiles)
	if len(eligible) == 0 {
		return ""
	}
	if s.analysisMode == analysisModeMonth {
		if !validateMonth(s.analysisMonth) {
			return s.tr("月份格式錯誤，請輸入 YYYY-MM", "Invalid month format; use YYYY-MM")
		}
	} else {
		ok, reason := validateDateRange(s.analysisFrom, s.analysisTo)
		if !ok {
			if reason == "inverted" {
				return s.tr("結束日期不可早於開始日期", "End date cannot be earlier than start date")
			}
			return s.tr("日期格式錯誤，請輸入 YYYY-MM-DD", "Invalid date format; use YYYY-MM-DD")
		}
	}
	return ""
}

func (s *State) canRunAnalysis() bool {
	if s.analysisBusy || s.analysisStoresLoading {
		return false
	}
	if s.queryValidationError() != "" {
		return false
	}
	if len(eligibleAnalysisProfiles(s.profiles)) == 0 || s.analysisProfileID == "" {
		return false
	}
	if len(s.analysisSelected) == 0 {
		return false
	}
	return true
}

func (s *State) renderAnalysisPage(c *ui.Context, p *palette) {
	isPending := s.analysisResult != nil && s.analysisResult.Pending
	inlineErr := s.queryValidationError()
	tabs := s.activeAnalysisTabs()
	if s.analysisTab >= len(tabs) {
		s.analysisTab = 0
	}
	activeTabID := tabs[s.analysisTab].id

	winW, _ := c.Size()
	compact := winW < 1180
	ui.Column(c).Fill().Padding(12, 20, 16, 20).Gap(8).Children(func() {
		// Top query & action bar — calm single surface with balanced two-zone alignment.
		surfaceCard(c, p).FillWidth().Padding(9, 12, 9, 12).Gap(7).Children(func() {
			renderQueryInputs := func() {
				eligible := eligibleAnalysisProfiles(s.profiles)
				opts := make([]string, 0, len(eligible)+1)
				optIDs := make([]string, 0, len(eligible)+1)
				selectedOpt := ""
				if len(eligible) == 0 {
					opts = append(opts, s.tr("無可用啟用帳號", "No enabled accounts"))
					optIDs = append(optIDs, "")
					selectedOpt = opts[0]
				} else {
					for _, prof := range eligible {
						label := prof.DisplayName
						if label == "" {
							label = prof.ID
						}
						// Ensure unique display labels if duplicates exist.
						dup := false
						for _, existing := range opts {
							if existing == label {
								dup = true
								break
							}
						}
						if dup {
							label = fmt.Sprintf("%s (%s)", label, shortID(prof.ID))
						}
						opts = append(opts, label)
						optIDs = append(optIDs, prof.ID)
						if prof.ID == s.analysisProfileID {
							selectedOpt = label
						}
					}
					if selectedOpt == "" {
						selectedOpt = opts[0]
						s.analysisProfileID = optIDs[0]
					}
				}
				ui.Row(c).Gap(6).AlignItems(ui.Center).Shrink(0).Children(func() {
					ui.Text(c, s.tr("帳號", "Account")).FontSize(12).FontWeight(500).TextColor(p.muted)
					accW := float32(152)
					if compact {
						accW = 140
					}
					if ui.Select(c.Key("analysis-profile"), &selectedOpt, opts).Width(accW).Height(36).Disabled(s.analysisBusy || len(eligible) == 0).Changed() {
						for i, lbl := range opts {
							if lbl == selectedOpt {
								if optIDs[i] != s.analysisProfileID {
									s.analysisProfileID = optIDs[i]
									s.analysisStores = nil
									s.analysisStoresErr = ""
									s.analysisSelected = make(map[string]bool)
									s.persistAnalysisQueryContext()
									if s.analysisProfileID != "" {
										s.loadAnalysisStores(false)
									}
								}
								break
							}
						}
					}
				})

				storeBtnLbl := s.storeButtonLabel()
				if softButton(c, p, storeBtnLbl, iconStore, s.analysisBusy).Height(36).Clicked() {
					s.openStorePicker()
				}

				modeVal := s.analysisMode
				if segmentedControl(c, p, "analysis-mode", s.tr("查詢模式", "Query mode"), &modeVal,
					[]string{
						s.tr("月比較", "Month"),
						s.tr("日期區間", "Range"),
						s.tr("週比較", "Week"),
					}, 72) {
					s.setPeriodMode(modeVal)
				}

				if s.analysisMode == analysisModeMonth {
					if ui.TextInput(c.Key("analysis-month"), &s.analysisMonth).Placeholder("2026-08").Width(100).Height(36).Disabled(s.analysisBusy).Changed() {
						s.persistAnalysisQueryContext()
					}
				} else {
					ui.Row(c).Gap(6).AlignItems(ui.Center).Shrink(0).Children(func() {
						if ui.TextInput(c.Key("analysis-from"), &s.analysisFrom).Placeholder("YYYY-MM-DD").Width(112).Height(36).Disabled(s.analysisBusy).Changed() {
							s.persistAnalysisQueryContext()
						}
						ui.Text(c, "–").FontSize(13).TextColor(p.muted)
						if ui.TextInput(c.Key("analysis-to"), &s.analysisTo).Placeholder("YYYY-MM-DD").Width(112).Height(36).Disabled(s.analysisBusy).Changed() {
							s.persistAnalysisQueryContext()
						}
					})
				}
			}

			renderQueryActions := func() {
				ui.Row(c).Gap(4).AlignItems(ui.Center).Shrink(0).Children(func() {
					if ghostButton(c, p, s.tr("常用", "Presets"), iconBookmark, s.analysisBusy).Height(34).PaddingX(10).Clicked() {
						s.presetErr = ""
						s.presetNotice = ""
						s.presetAction = ""
						s.presetsModalOpen = true
					}
					if ghostButton(c, p, s.tr("歷史比較", "History"), iconClock, s.analysisBusy || isPending).Height(34).PaddingX(10).Clicked() {
						s.openHistoryDialog()
					}
				})

				ui.Box(c).Width(1).Height(20).Background(p.subtleLine).Margin(0, 2, 0, 2).Shrink(0)

				if s.analysisResult != nil && !s.analysisResult.Complete && !isPending && !s.analysisBusy {
					if softButton(c, p, s.tr("重試失敗", "Retry failed"), iconRefresh, s.analysisExpired).Height(36).Clicked() {
						s.retrySalesAnalysis()
					}
				}
				if s.analysisBusy || isPending || s.workflowRunning {
					cancelLbl := s.tr("取消", "Cancel")
					if s.analysisCancelling {
						cancelLbl = s.tr("取消中…", "Cancelling…")
					}
					if dangerButton(c, p, cancelLbl, iconStop, s.analysisCancelling || (!s.workflowRunning && s.analysisOpID == "")).Height(36).Clicked() {
						if s.workflowRunning {
							s.cancelPresetWorkflow()
						} else {
							s.cancelSalesAnalysis()
						}
					}
				} else {
					runLbl := s.tr("執行分析", "Run analysis")
					if s.analysisResult != nil && s.isQueryDirty() {
						runLbl = s.tr("重新執行", "Re-run")
					}
					if primaryButton(c, p, runLbl, iconPlay, !s.canRunAnalysis()).Height(36).Clicked() {
						s.runSalesAnalysis()
					}
				}
			}

			if compact {
				ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Wrap().Children(renderQueryInputs)
				ui.Box(c).FillWidth().Height(1).Background(p.subtleLine)
				ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Justify(ui.End).Children(renderQueryActions)
			} else {
				ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
					renderQueryInputs()
					ui.Spacer(c)
					renderQueryActions()
				})
			}

			// Staged-preset / dirty-query notice (matching Wails AnalysisPage.svelte)
			if s.isQueryDirty() {
				noticeMsg := s.tr("查詢條件已變更，按「重新執行」以更新報表。", "Query changed. Click Re-run to refresh the report.")
				btnLbl := s.tr("還原查詢", "Restore query")
				if s.stagedPreset != nil {
					if s.analysisResult == nil {
						noticeMsg = fmt.Sprintf(s.tr("已載入範本「%s」，按「執行分析」後套用條件與篩選。", "Preset \"%s\" staged. Click Run to apply query and filters."), s.stagedPreset.Name)
						btnLbl = s.tr("捨棄範本", "Discard preset")
					} else {
						noticeMsg = fmt.Sprintf(s.tr("已載入範本「%s」，按「重新執行」後套用條件與篩選。", "Preset \"%s\" staged. Click Re-run to apply query and filters."), s.stagedPreset.Name)
					}
				}
				if s.presetWarning != "" {
					noticeMsg += " · " + s.presetWarning
				}
				ui.Row(c).FillWidth().Padding(8, 12, 8, 12).Gap(10).Radius(10).AlignItems(ui.Center).
					Background(p.info.background).Children(func() {
					ui.Icon(c, iconInfo).Size(15, 15).TextColor(p.info.ink).Shrink(0)
					ui.Text(c, noticeMsg).FontSize(12.5).TextColor(p.info.ink).Grow(1).MinWidth(0)
					if ghostButton(c.Key("restore-query"), p, btnLbl, iconRefresh, s.analysisBusy || s.exportBusy || s.workflowRunning).Height(28).PaddingX(9).Clicked() {
						s.restoreQuery()
					}
				})
			}

			// Pinned & recent preset quick-apply strip
			pinned, recent := presetShortcuts(s.analysisPresets)
			if len(pinned) > 0 || len(recent) > 0 {
				ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Wrap().Children(func() {
					ui.Text(c, s.tr("快捷：", "Quick:")).FontSize(12).TextColor(p.muted)
					for _, pr := range pinned {
						if softButton(c.Key("pin-pr-"+pr.ID), p, pr.Name, iconStarFilled, s.analysisBusy).Height(28).PaddingX(10).Clicked() {
							s.applyPreset(pr, false)
						}
					}
					for _, pr := range recent {
						if ghostButton(c.Key("rec-pr-"+pr.ID), p, pr.Name, nil, s.analysisBusy).Height(28).PaddingX(9).Clicked() {
							s.applyPreset(pr, false)
						}
					}
				})
			}

			if inlineErr != "" {
				noticeBannerTone(c, p, p.bad, iconAlert, inlineErr)
			}
			if s.analysisStoresLoading {
				ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Spinner(c)
					ui.Text(c, s.tr("正在載入門店清單…", "Loading authorized stores…")).FontSize(12.5).TextColor(p.muted)
				})
			} else if s.analysisStoresErr != "" {
				noticeBannerTone(c, p, p.warn, iconAlert, s.tr("門店載入失敗：", "Store load failed: ")+s.analysisStoresErr)
			} else if len(eligibleAnalysisProfiles(s.profiles)) > 0 && len(s.analysisStores) > 0 && len(s.analysisSelected) == 0 {
				noticeBannerTone(c, p, p.warn, iconAlert, s.tr("請至少選取一間門店才能執行分析。", "Select at least one store before running analysis."))
			}

			if s.analysisBusy || isPending {
				ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Children(func() {
					ui.Progress(c, s.analysisProgress).Grow(1)
					ui.Text(c, fmt.Sprintf("%.0f%%", s.analysisProgress*100)).FontSize(12.5).FontWeight(600).TextColor(p.accentInk).NoWrap()
					txt := s.analysisProgressText
					if txt == "" && isPending {
						txt = s.tr("正在補充比較期間資料…", "Supplementing comparison periods…")
					}
					ui.Text(c, txt).FontSize(12.5).TextColor(p.muted).SingleLine()
				})
			}

			if s.analysisExpired && s.analysisResult != nil {
				ui.Row(c).FillWidth().Padding(8, 12, 8, 12).Gap(10).Radius(10).AlignItems(ui.Center).
					Background(p.warn.background).Children(func() {
					ui.Icon(c, iconAlert).Size(15, 15).TextColor(p.warn.ink).Shrink(0)
					ui.Text(c, s.tr("此快取報表的明細已過期（記憶體已釋放）。摘要仍可檢視，如需明細篩選或重試請重新執行查詢。",
						"Detailed items for this cached report have expired from memory. Summary remains visible; rerun to reload details or retry.")).
						FontSize(12.5).TextColor(p.warn.ink).Grow(1).MinWidth(0)
					if softButton(c, p, s.tr("重新開啟查詢", "Reopen query"), iconRefresh, s.analysisBusy).Height(28).Clicked() {
						s.reopenExpiredQuery()
					}
				})
			}

			if s.analysisErr != "" {
				s.errorNoticeWithDetails(c, p, "analysis-main-err", s.analysisErr)
			}
		})

		// Calm inline notice only for explicit actions (export saved, history loaded) — dismissible!
		if s.analysisMsg != "" {
			ui.Row(c.Key("analysis-msg-notice")).FillWidth().Padding(7, 12, 7, 12).Gap(10).Radius(10).AlignItems(ui.Center).
				Background(p.good.background).Children(func() {
				ui.Icon(c, iconCheck).Size(14, 14).TextColor(p.good.ink).Shrink(0)
				ui.Text(c, s.analysisMsg).FontSize(12.5).TextColor(p.good.ink).Grow(1).MinWidth(0)
				if ghostButton(c.Key("analysis-msg-dismiss"), p, s.tr("關閉", "Dismiss"), nil, false).Height(24).PaddingX(8).Clicked() {
					s.analysisMsg = ""
				}
			})
		}

		// Restored report notice with dismiss (Wails parity)
		if s.analysisRestoredAt != "" && s.analysisResult != nil && !s.analysisResult.Pending {
			ui.Row(c.Key("restored-notice")).FillWidth().Padding(7, 12, 7, 12).Gap(10).Radius(10).AlignItems(ui.Center).
				Background(p.info.background).Children(func() {
				ui.Icon(c, iconClock).Size(14, 14).TextColor(p.info.ink).Shrink(0)
				ui.Text(c, fmt.Sprintf(s.tr("已還原先前儲存的報表（%s）。", "Restored saved report from %s."), formatSavedTime(s.analysisRestoredAt, s.settings.Locale))).
					FontSize(12.5).TextColor(p.info.ink).Grow(1).MinWidth(0)
				if ghostButton(c.Key("restored-dismiss"), p, s.tr("關閉", "Dismiss"), nil, false).Height(24).PaddingX(8).Clicked() {
					s.analysisRestoredAt = ""
				}
			})
		}

		// Compact, borderless report metadata + export actions row (directly on canvas — no card soup!)
		if s.analysisResult != nil {
			res := s.analysisResult
			statusTxt := s.tr("完成", "Complete")
			dotClr, inkClr := p.good.dot, p.good.ink
			if s.analysisExpired || s.hasHydrationFailures() {
				statusTxt = s.tr("明細未就緒", "Details unavailable")
				dotClr, inkClr = p.warn.dot, p.warn.ink
			} else if res.Pending {
				statusTxt = s.tr("補齊比較期間中", "Loading comparison")
				dotClr, inkClr = p.info.dot, p.info.ink
			} else if !res.Complete {
				statusTxt = s.tr("部分資料", "Partial")
				dotClr, inkClr = p.warn.dot, p.warn.ink
			}
			ui.Column(c).FillWidth().Gap(4).Padding(0, 2, 0, 2).Children(func() {
				renderSummaryLeft := func() {
					ui.Text(c, fmt.Sprintf("%s — %s", res.From, res.To)).FontSize(12.5).Bold().TextColor(p.ink).NoWrap()
					ui.Text(c, fmt.Sprintf("%s · %d %s", s.currentAccountDisplayName(), res.SelectedStores, s.tr("間門店", "stores"))).FontSize(12).TextColor(p.muted).NoWrap()
					inlineStatusDot(c, dotClr, inkClr, statusTxt)
					detLbl := s.tr("摘要詳細", "Details")
					if s.analysisSummaryOpen {
						detLbl = s.tr("收合詳細", "Hide details")
					}
					if ghostButton(c.Key("summary-details-toggle"), p, detLbl, nil, false).Height(26).PaddingX(6).Clicked() {
						s.analysisSummaryOpen = !s.analysisSummaryOpen
					}
				}
				renderSummaryActions := func() {
					// Grouped export action hierarchy: primary dialog trigger | quick formats pill | record actions
					if softButton(c, p, s.tr("匯出選項", "Export…"), iconDownload, s.analysisBusy || s.exportBusy).Height(28).PaddingX(10).Clicked() {
						s.openExportOptionsDialog()
					}
					ui.Row(c).Height(28).PaddingX(3).Gap(1).Radius(14).AlignItems(ui.Center).
						Background(p.panelInset).Border(1, p.subtleLine).Shrink(0).Children(func() {
						if ghostButton(c, p, "PDF", nil, s.analysisBusy || s.exportBusy).Height(22).PaddingX(8).Clicked() {
							s.exportQuickPDF(s.hasActiveGlobalFilters(), s.analysisExclGifts, s.analysisExclStamps, normalizeRankingLimit(s.settings.RankingLimit))
						}
						if ghostButton(c, p, "MD", nil, s.analysisBusy || s.exportBusy).Height(22).PaddingX(7).Clicked() {
							s.exportSalesText("md", s.hasActiveGlobalFilters(), s.analysisExclGifts, s.analysisExclStamps, normalizeRankingLimit(s.settings.RankingLimit))
						}
						if ghostButton(c, p, "JSON", nil, s.analysisBusy || s.exportBusy).Height(22).PaddingX(7).Clicked() {
							s.exportSalesText("json", s.hasActiveGlobalFilters(), s.analysisExclGifts, s.analysisExclStamps, normalizeRankingLimit(s.settings.RankingLimit))
						}
						if ghostButton(c, p, "Excel", nil, s.analysisBusy || s.exportBusy).Height(22).PaddingX(8).Clicked() {
							s.exportSalesExcel(s.hasActiveGlobalFilters(), s.analysisExclGifts, s.analysisExclStamps, normalizeRankingLimit(s.settings.RankingLimit))
						}
					})
					ui.Box(c).Width(1).Height(16).Background(p.line).Margin(0, 2, 0, 2).Shrink(0)
					if ghostButton(c, p, s.tr("儲存", "Save"), iconBookmark, s.analysisBusy || !s.analysisResult.Complete).Height(28).PaddingX(7).Clicked() {
						s.saveCurrentToHistory()
					}
					if s.lastExportDir != "" {
						if ghostButton(c, p, s.tr("資料夾", "Folder"), iconFolder, false).Height(28).PaddingX(7).Clicked() {
							dir := s.lastExportDir
							s.runAsync(func() {
								if err := s.app.OpenSavedFolder(desktop.PathRequest{Path: dir}); err != nil {
									s.update(func() { s.analysisErr = formatBackendError(s.settings.Locale, err) })
								}
							})
						}
					}
					if ghostButton(c, p, s.tr("清除", "Clear"), iconTrash, s.analysisBusy).Height(28).PaddingX(7).Clicked() {
						s.clearSalesAnalysis()
					}
				}
				if compact {
					ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(renderSummaryLeft)
					ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Justify(ui.End).Children(renderSummaryActions)
				} else {
					ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
						renderSummaryLeft()
						ui.Spacer(c)
						renderSummaryActions()
					})
				}
				if s.analysisSummaryOpen {
					dataTime := s.tr("先前已儲存", "Previously saved")
					if s.analysisQueriedAt != "" {
						dataTime = formatSavedTime(s.analysisQueriedAt, s.settings.Locale)
					} else if s.analysisRestoredAt != "" {
						dataTime = formatSavedTime(s.analysisRestoredAt, s.settings.Locale)
					} else if s.analysisSavedAt != "" {
						dataTime = formatSavedTime(s.analysisSavedAt, s.settings.Locale)
					}
					durMS := s.analysisQueryDurMS
					if durMS == 0 {
						durMS = res.QueryDurationMS
					}
					ui.Row(c).FillWidth().Gap(20).AlignItems(ui.Center).Wrap().Padding(6, 12, 6, 12).Radius(8).Background(p.field).Children(func() {
						ui.Text(c, fmt.Sprintf("%s: %s", s.tr("資料時間", "Data time"), dataTime)).FontSize(12).TextColor(p.body)
						ui.Text(c, fmt.Sprintf("%s: %.1fs", s.tr("查詢耗時", "Query time"), float64(durMS)/1000.0)).FontSize(12).TextColor(p.body)
						if s.analysisSavedAt != "" {
							ui.Text(c, fmt.Sprintf("%s %s", s.tr("快取時間：", "Cached:"), formatSavedTime(s.analysisSavedAt, s.settings.Locale))).FontSize(12).TextColor(p.muted)
						}
					})
				}
			})
		}

		// Underline sub-tabs flush on canvas above filter bar & data
		tabLabels := make([]string, len(tabs))
		for i, tb := range tabs {
			tabLabels[i] = tb.label
		}
		prevTab := s.analysisTab
		underlineTabs(c, p, "analysis-tabs", s.tr("分析檢視", "Analysis views"), &s.analysisTab, tabLabels)
		if s.analysisTab != prevTab {
			s.analysisOpenFacet = 0
			s.ensureActiveViewHydrated()
			if tabs[s.analysisTab].id == tabHistory {
				s.refreshHistory()
			}
			if tabs[s.analysisTab].id == tabProducts {
				s.refreshItemsPage()
			}
			// Render the newly selected tab in this frame; hydration above
			// already targets its period set.
			activeTabID = tabs[s.analysisTab].id
		}

		// Borderless filter toolbar directly on canvas (no card soup!)
		if s.analysisResult != nil && activeTabID != tabHistory {
			s.renderGlobalFilterBar(c, p)
		}

		ui.Column(c).Grow(1).MinHeight(0).FillWidth().Gap(8).Children(func() {
			if activeTabID == tabHistory {
				s.renderAnalysisHistoryTab(c, p)
				return
			}
			if s.analysisResult == nil {
				emptyState(c, p, iconAnalysis,
					s.tr("尚無銷售分析報表", "No sales analysis report yet"),
					s.tr("請先於上方選擇帳號、門店與期間後點擊「執行分析」。", "Select an account, stores, and period above, then click Run analysis."),
				)
				return
			}
			if !s.analysisExpired && s.hasHydrationFailures() {
				s.renderHydrationFailuresBanner(c, p, "analysis-items-fail")
			} else if s.analysisItemsErr != "" && !s.analysisExpired {
				noticeBannerTone(c, p, p.warn, iconAlert, s.tr("明細載入警告：", "Item hydration warning: ")+s.analysisItemsErr)
			}
			s.renderDataActionsBar(c, p, activeTabID, s.analysisBusy)
			switch activeTabID {
			case tabOverview:
				s.renderAnalysisOverviewTab(c, p)
			case tabStores:
				s.renderAnalysisStoresTab(c, p)
			case tabCategories:
				s.renderAnalysisCategoriesTab(c, p)
			case tabFocus:
				s.renderAnalysisFocusTab(c, p)
			case tabProducts:
				s.renderAnalysisItemsTab(c, p)
			case tabWeekly:
				s.renderAnalysisWeeksTab(c, p)
			}
		})
	})
}

func (s *State) renderGlobalFilterBar(c *ui.Context, p *palette) {
	winW, _ := c.Size()
	srchW := float32(236)
	grpW := float32(144)
	if winW < 1180 {
		srchW = 196
		grpW = 124
	}
	ui.Column(c).FillWidth().Gap(6).Padding(2, 0, 2, 0).Children(func() {
		ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Wrap().Children(func() {
			// Debounced global product search
			searchVal := s.analysisGlobalSearch
			if _, changed := searchBox(c, p, "global-search", &searchVal, s.tr("搜尋貨號/品名/品牌…", "Search code/name/brand…"), srchW); changed {
				s.scheduleGlobalSearch(searchVal)
			}

			// Promoter group selector from s.manGroups
			groupOpts := []string{s.tr("全部貨號", "All items")}
			groupIDs := []string{""}
			selGroup := groupOpts[0]
			for _, g := range s.manGroups {
				groupOpts = append(groupOpts, fmt.Sprintf("%s (%d)", g.Name, len(g.Codes)))
				groupIDs = append(groupIDs, g.ID)
				if g.ID == s.analysisGroupID {
					selGroup = groupOpts[len(groupOpts)-1]
				}
			}
			if ui.Select(c.Key("global-group"), &selGroup, groupOpts).Width(grpW).Height(36).Disabled(s.analysisBusy).Changed() {
				for i, lbl := range groupOpts {
					if lbl == selGroup {
						if s.analysisGroupID != groupIDs[i] {
							s.analysisGroupID = groupIDs[i]
							s.analysisItemPage = 0
							s.reloadMemo()
							s.refreshItemsPage()
						}
						break
					}
				}
			}

			// L1..L5 facet chip pills with native Popover
			ui.Row(c).Gap(4).AlignItems(ui.Center).Shrink(0).Children(func() {
				for lvl := range 5 {
					n := len(s.analysisFacets[lvl])
					lbl := fmt.Sprintf("L%d", lvl+1)
					if n > 0 {
						lbl = fmt.Sprintf("L%d (%d)", lvl+1, n)
					}
					active := s.analysisOpenFacet == lvl+1 || n > 0
					chipBg := p.card
					chipBorder := p.subtleLine
					if p.dark {
						chipBg = p.cardInner
					}
					if active {
						chipBg = p.navActive
						chipBorder = p.activeLine
					}
					btn := ghostButton(c.Key(fmt.Sprintf("facet-btn-%d", lvl)), p, lbl, nil, s.analysisExpired).
						Height(30).PaddingX(9).Radius(8).Background(chipBg).Border(1, chipBorder)
					if btn.Clicked() {
						if s.analysisOpenFacet == lvl+1 {
							s.analysisOpenFacet = 0
						} else {
							s.analysisOpenFacet = lvl + 1
							s.analysisFacetSearch = ""
						}
					}
					open := s.analysisOpenFacet == lvl+1
					if open {
						lvlCopy := lvl
						pop := ui.Popover(c.Key(fmt.Sprintf("facet-pop-%d", lvlCopy)), btn, &open, func() {
							// Re-read filter and rows at popover render time: the group
							// selector above can change them earlier in this frame.
							popFilter := s.currentFilterSpec()
							popItems := s.analysisPeriodItems["current"]
							options := derivedValue(s, "facet-options:"+strconv.Itoa(lvlCopy), func() []string {
								return facetOptionsForLevel(popItems, popFilter, lvlCopy)
							})
							q := strings.ToLower(strings.TrimSpace(s.analysisFacetSearch))
							var filteredOpts []string
							for _, opt := range options {
								if q == "" || strings.Contains(strings.ToLower(opt), q) {
									filteredOpts = append(filteredOpts, opt)
								}
							}
							ui.Column(c).Width(360).MaxHeight(260).Gap(8).Padding(4).Children(func() {
								ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
									ui.Text(c, fmt.Sprintf("L%d %s", lvlCopy+1, s.tr("分類篩選", "facet filter"))).FontSize(12.5).FontWeight(600).TextColor(p.ink).Grow(1)
									if ghostButton(c, p, s.tr("收合", "Close"), nil, false).Height(26).PaddingX(8).Clicked() {
										s.analysisOpenFacet = 0
									}
								})
								fSearch, _ := searchBox(c, p, fmt.Sprintf("facet-search-%d", lvlCopy), &s.analysisFacetSearch, s.tr("搜尋選項…", "Search options…"), 0)
								if fSearch.Shortcut(0, ui.KeyEscape) && s.analysisFacetSearch == "" {
									s.analysisOpenFacet = 0
								}
								ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
									if softButton(c, p, s.tr("全選符合", "Select matches"), nil, len(filteredOpts) == 0).Height(26).PaddingX(8).Clicked() {
										if s.analysisFacets[lvlCopy] == nil {
											s.analysisFacets[lvlCopy] = make(map[string]bool)
										}
										for _, opt := range filteredOpts {
											s.analysisFacets[lvlCopy][opt] = true
										}
										s.analysisItemPage = 0
										s.reloadMemo()
										s.refreshItemsPage()
									}
									if softButton(c, p, s.tr("清除此層", "Clear level"), nil, len(s.analysisFacets[lvlCopy]) == 0).Height(26).PaddingX(8).Clicked() {
										s.analysisFacets[lvlCopy] = nil
										s.analysisItemPage = 0
										s.reloadMemo()
										s.refreshItemsPage()
									}
								})
								if len(filteredOpts) == 0 {
									msg := s.tr("沒有符合的分類選項（請確認明細已載入）。", "No matching facet options (ensure items are loaded).")
									if s.analysisItemsLoading {
										msg = s.tr("正在載入商品明細…", "Loading item details…")
									}
									ui.Text(c, msg).FontSize(12.5).TextColor(p.muted)
								} else {
									ui.Scroll(c.Key(fmt.Sprintf("facet-scroll-%d", lvlCopy))).MaxHeight(160).FillWidth().Children(func() {
										ui.Column(c).FillWidth().Gap(4).Children(func() {
											for _, opt := range filteredOpts {
												checked := s.analysisFacets[lvlCopy][opt]
												if ui.Checkbox(c.Key(fmt.Sprintf("fc-%d-%s", lvlCopy, opt)), &checked, opt).Changed() {
													s.toggleFacetValue(lvlCopy, opt)
												}
											}
										})
									})
								}
							})
						})
						if pop.Dismissed() || !open {
							s.analysisOpenFacet = 0
						}
					}
				}
			})

			ui.Box(c).Width(1).Height(18).Background(p.line).Margin(0, 2, 0, 2).Shrink(0)

			if ui.Checkbox(c.Key("global-excl-gifts"), &s.analysisExclGifts, s.tr("排除零元贈品", "Excl. $0 gifts")).Changed() {
				s.persistAnalysisQueryContext()
				s.analysisItemPage = 0
				s.reloadMemo()
				s.refreshItemsPage()
			}
			if ui.Checkbox(c.Key("global-excl-stamps"), &s.analysisExclStamps, s.tr("排除印花", "Excl. stamps")).Changed() {
				s.persistAnalysisQueryContext()
				s.analysisItemPage = 0
				s.reloadMemo()
				s.refreshItemsPage()
			}

			if s.analysisItemsLoading {
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					ui.Spinner(c)
					if s.analysisHydratingPeriod != "" {
						ui.Text(c, fmt.Sprintf("%s %s", s.tr("載入明細：", "Loading:"), s.analysisHydratingPeriod)).FontSize(12).TextColor(p.muted)
					}
				})
			}
			ui.Spacer(c)
			if s.hasActiveGlobalFilters() {
				if ghostButton(c, p, s.tr("清除篩選", "Clear filters"), iconTrash, false).Height(28).Clicked() {
					s.clearGlobalFilters()
				}
			}
		})

		// Active filter chips with individual remove
		if s.hasActiveGlobalFilters() {
			ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Wrap().Children(func() {
				if q := strings.TrimSpace(s.analysisGlobalSearchApplied); q != "" {
					if removableChip(c.Key("chip-search"), p, fmt.Sprintf("%s: %s", s.tr("搜尋", "Search"), q), false).Clicked() {
						s.analysisGlobalSearch = ""
						s.analysisGlobalSearchApplied = ""
						s.analysisSearchGen++
						s.reloadMemo()
						s.refreshItemsPage()
					}
				}
				if gid := strings.TrimSpace(s.analysisGroupID); gid != "" {
					name := gid
					for _, g := range s.manGroups {
						if g.ID == gid {
							name = g.Name
							break
						}
					}
					if removableChip(c.Key("chip-group"), p, fmt.Sprintf("%s: %s", s.tr("貨號群組", "Group"), name), false).Clicked() {
						s.analysisGroupID = ""
						s.reloadMemo()
						s.refreshItemsPage()
					}
				}
				for lvl := range 5 {
					vals := make([]string, 0, len(s.analysisFacets[lvl]))
					for v := range s.analysisFacets[lvl] {
						vals = append(vals, v)
					}
					sort.Strings(vals)
					for _, v := range vals {
						if removableChip(c.Key(fmt.Sprintf("chip-f-%d-%s", lvl, v)), p, fmt.Sprintf("L%d: %s", lvl+1, v), false).Clicked() {
							s.toggleFacetValue(lvl, v)
						}
					}
				}
			})
		}
	})
}

func (s *State) computePeriodTotals(key string) *filteredTotals {
	return derivedValue(s, "period-totals:"+key, func() *filteredTotals {
		return s.computePeriodTotalsUncached(key)
	})
}

func (s *State) computePeriodTotalsUncached(key string) *filteredTotals {
	p := s.periodByKey(key)
	if p == nil {
		return nil
	}
	f := s.currentFilterSpec()
	scoped := f.hasProductScope() || f.ExcludeZeroGifts || f.ExcludeStamps
	if scoped {
		if items, ok := s.analysisPeriodItems[p.Key]; ok {
			t := aggregateItems(filterItems(items, f))
			t.TransactionCount = p.Totals.TransactionCount
			t.TrendNetSales = p.Totals.TrendNetSalesAmount
			return &t
		}
		if m := s.periodMemoByKey(p.Key); m != nil && m.Totals != nil {
			return &filteredTotals{
				SaleQuantity:     m.Totals.SaleQuantity,
				SaleAmount:       m.Totals.SaleAmount,
				ReturnQuantity:   m.Totals.ReturnQuantity,
				ReturnAmount:     m.Totals.ReturnAmount,
				NetQuantity:      m.Totals.NetQuantity,
				NetSalesAmount:   m.Totals.NetSalesAmount,
				TransactionCount: p.Totals.TransactionCount,
				TrendNetSales:    p.Totals.TrendNetSalesAmount,
			}
		}
	}
	skuCount := 0
	if items, ok := s.analysisPeriodItems[p.Key]; ok {
		seen := make(map[string]struct{}, 64)
		for _, it := range items {
			if c := strings.TrimSpace(it.ArticleCode); c != "" {
				seen[c] = struct{}{}
			}
		}
		skuCount = len(seen)
	} else {
		skuCount = p.ItemCount
	}
	tot := p.Totals
	if key == "current" && s.analysisResult != nil &&
		tot.SaleAmount == 0 && tot.ReturnAmount == 0 && tot.NetQuantity == 0 && tot.TransactionCount == nil &&
		(s.analysisResult.Totals.SaleAmount != 0 || s.analysisResult.Totals.NetQuantity != 0 || s.analysisResult.Totals.TransactionCount != nil) {
		tot = s.analysisResult.Totals
	}
	return &filteredTotals{
		SaleQuantity:     tot.SaleQuantity,
		SaleAmount:       tot.SaleAmount,
		ReturnQuantity:   tot.ReturnQuantity,
		ReturnAmount:     tot.ReturnAmount,
		NetQuantity:      tot.NetQuantity,
		NetSalesAmount:   tot.NetSalesAmount,
		SKUCount:         skuCount,
		TransactionCount: tot.TransactionCount,
		TrendNetSales:    tot.TrendNetSalesAmount,
	}
}

func (s *State) renderAnalysisOverviewTab(c *ui.Context, p *palette) {
	res := s.analysisResult
	f := s.currentFilterSpec()
	scoped := f.hasProductScope() || f.ExcludeZeroGifts || f.ExcludeStamps
	curT := s.computePeriodTotals("current")
	prevT := s.computePeriodTotals("previous")
	yoyT := s.computePeriodTotals("yearAgo")
	if curT == nil {
		curT = &filteredTotals{
			SaleQuantity:     res.Totals.SaleQuantity,
			SaleAmount:       res.Totals.SaleAmount,
			ReturnQuantity:   res.Totals.ReturnQuantity,
			ReturnAmount:     res.Totals.ReturnAmount,
			NetQuantity:      res.Totals.NetQuantity,
			NetSalesAmount:   res.Totals.NetSalesAmount,
			TransactionCount: res.Totals.TransactionCount,
			TrendNetSales:    res.Totals.TrendNetSalesAmount,
		}
	}

	ui.Scroll(c.Key("tab-overview")).Grow(1).FillWidth().Children(func() {
		ui.Column(c).FillWidth().Gap(16).Padding(0, 2, 16, 0).Children(func() {
			makeDelta := func(cur float64, base *filteredTotals, pick func(*filteredTotals) float64, label string) (string, tone, *ui.SVG) {
				if base == nil {
					return "", p.info, nil
				}
				r, ok := relativeChange(cur, pick(base))
				if !ok {
					return "", p.info, nil
				}
				txt := fmt.Sprintf("%s %s", label, formatDeltaRatio(r, ok))
				if r < 0 {
					return txt, p.bad, iconTrendDown
				}
				return txt, p.good, iconTrendUp
			}

			netBadge, netTone, netIcon := makeDelta(curT.NetSalesAmount, yoyT, func(t *filteredTotals) float64 { return t.NetSalesAmount }, s.tr("去年", "YoY"))
			grossBadge, grossTone, grossIcon := makeDelta(curT.SaleAmount, prevT, func(t *filteredTotals) float64 { return t.SaleAmount }, s.tr("上期", "MoM"))
			retBadge, retTone, retIcon := makeDelta(curT.ReturnAmount, prevT, func(t *filteredTotals) float64 { return t.ReturnAmount }, s.tr("上期", "MoM"))
			qtyBadge, qtyTone, qtyIcon := makeDelta(curT.NetQuantity, yoyT, func(t *filteredTotals) float64 { return t.NetQuantity }, s.tr("去年", "YoY"))

			txText := "-"
			aovText := "-"
			if curT.TransactionCount != nil {
				txText = formatNumber(*curT.TransactionCount)
				if *curT.TransactionCount > 0 {
					base := curT.NetSalesAmount
					if curT.TrendNetSales != nil {
						base = *curT.TrendNetSales
					}
					aovText = formatMoney(base / *curT.TransactionCount)
				}
			}

			// Primary KPI row — first tile has Wails signature teal wash highlight.
			winW, _ := c.Size()
			netSub := fmt.Sprintf("%s ~ %s", res.From, res.To)
			if winW < 1180 && len(res.From) == 10 && len(res.To) == 10 && res.From[:4] == res.To[:4] {
				netSub = fmt.Sprintf("%s–%s", res.From[5:], res.To[5:])
			}
			ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Stretch).Wrap().Children(func() {
				kpiPrimaryMetricCard(c, p, iconDollar,
					s.tr("淨銷售額", "Net Sales"),
					formatMoney(curT.NetSalesAmount),
					netSub,
					netBadge, netTone, netIcon,
				)
				kpiMetricCard(c, p, iconTrendUp,
					s.tr("銷售總額", "Gross Sales"),
					formatMoney(curT.SaleAmount),
					fmt.Sprintf("%d/%d %s", res.SuccessfulStores, res.SelectedStores, s.tr("門店", "stores")),
					grossBadge, grossTone, grossIcon,
				)
				kpiMetricCard(c, p, iconAlert,
					s.tr("退貨金額", "Returns"),
					formatMoney(curT.ReturnAmount),
					fmt.Sprintf("%s %s", s.tr("退貨量", "Qty"), formatNumber(curT.ReturnQuantity)),
					retBadge, retTone, retIcon,
				)
				kpiMetricCard(c, p, iconPackage,
					s.tr("淨數量", "Net Quantity"),
					formatNumber(curT.NetQuantity),
					fmt.Sprintf("SKU: %s", formatNumber(float64(curT.SKUCount))),
					qtyBadge, qtyTone, qtyIcon,
				)
			})

			// Secondary KPIs inline directly on canvas with vertical dividers (Wails .analysis-secondary-kpis)
			ui.Row(c).FillWidth().Gap(0).Padding(1, 4, 1, 4).AlignItems(ui.Center).Wrap().Children(func() {
				ui.Row(c).Gap(8).Padding(0, 18, 0, 4).AlignItems(ui.Baseline).Children(func() {
					ui.Text(c, s.tr("交易筆數", "Transactions")).FontSize(12).TextColor(p.muted)
					ui.Text(c, txText).FontSize(16).Bold().TextColor(p.ink).FontFeatures("tnum")
				})
				ui.Box(c).Width(1).Height(16).Background(p.line)
				ui.Row(c).Gap(8).Padding(0, 18, 0, 18).AlignItems(ui.Baseline).Children(func() {
					ui.Text(c, s.tr("客單價（趨勢淨銷/交易）", "Basket (trend net/tx)")).FontSize(12).TextColor(p.muted)
					ui.Text(c, aovText).FontSize(16).Bold().TextColor(p.ink).FontFeatures("tnum")
				})
				ui.Box(c).Width(1).Height(16).Background(p.line)
				ui.Row(c).Gap(8).Padding(0, 18, 0, 18).AlignItems(ui.Baseline).Children(func() {
					ui.Text(c, s.tr("SKU 數", "SKUs")).FontSize(12).TextColor(p.muted)
					ui.Text(c, formatNumber(float64(curT.SKUCount))).FontSize(16).Bold().TextColor(p.ink).FontFeatures("tnum")
				})
				ui.Spacer(c)
				if scoped {
					ui.Text(c, s.tr("註：交易數與客單價為全店口徑", "Note: Tx & basket are whole-store")).FontSize(11.5).TextColor(p.muted)
				}
			})

			// Issues notice
			if len(res.Issues) > 0 {
				noticeBannerTone(c, p, p.warn, iconAlert,
					fmt.Sprintf("%s (%d)", s.tr("部分查詢發生問題，可點擊「重試失敗」補抓", "Some store queries failed; click Retry failed"), len(res.Issues)),
				)
			}

			// Collapsible performance table (calm compact accordion row when collapsed)
			perfPadY := float32(9)
			if s.analysisPerfExpanded {
				perfPadY = 12
			}
			surfaceCard(c, p).FillWidth().Padding(perfPadY, 16, perfPadY, 16).Gap(10).Children(func() {
				ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
					ui.Column(c).Grow(1).MinWidth(0).Gap(1).Children(func() {
						ui.Text(c, s.tr("期間績效對照表", "Performance Summary")).FontSize(14).Bold().TextColor(p.ink).SingleLine()
						if !s.analysisPerfExpanded {
							ui.Text(c, s.tr("展開檢視本期、上期與去年同期指標對照", "Expand to compare current, previous, and year-ago metrics")).FontSize(11.5).TextColor(p.muted).SingleLine()
						}
					})
					lbl := s.tr("展開", "Expand")
					ic := iconChevronDown
					if s.analysisPerfExpanded {
						lbl = s.tr("收合", "Collapse")
						ic = iconChevronUp
					}
					if ghostButton(c, p, lbl, ic, false).Height(28).PaddingX(10).Clicked() {
						s.analysisPerfExpanded = !s.analysisPerfExpanded
					}
				})
				if s.analysisPerfExpanded {
					rows := buildPerformanceRows(curT, prevT, yoyT,
						s.tr("銷售總額", "Gross Sales"),
						s.tr("退貨金額", "Returns"),
						s.tr("淨銷售額", "Net Sales"),
						s.tr("淨數量", "Net Qty"),
						s.tr("交易筆數", "Transactions"),
						s.tr("客單價", "Basket"),
					)
					cols := []ui.TableColumn{
						{Title: s.tr("指標", "Metric"), Width: 150},
						{Title: s.tr("本期", "Current"), Align: ui.End},
						{Title: s.tr("上期", "Previous"), Align: ui.End},
						{Title: s.tr("去年同期", "Year ago"), Align: ui.End},
						{Title: s.tr("較上期", "vs Prev"), Width: 100, Align: ui.End},
						{Title: s.tr("較去年", "vs YoY"), Width: 100, Align: ui.End},
					}
					ui.Table(c.Key("perf-table"), &s.analysisTablePerf, cols, len(rows), func(row, col int) {
						r := rows[row]
						fmtVal := func(vp *float64) string {
							if vp == nil {
								return "-"
							}
							if r.IsMoney {
								return formatMoney(*vp)
							}
							return formatNumber(*vp)
						}
						switch col {
						case 0:
							ui.Text(c, r.Label).FontSize(13).FontWeight(500).TextColor(p.ink)
						case 1:
							ui.Text(c, fmtVal(r.Current)).FontSize(13).FontWeight(600).TextColor(p.ink).FontFeatures("tnum")
						case 2:
							ui.Text(c, fmtVal(r.Previous)).FontSize(13).TextColor(p.body).FontFeatures("tnum")
						case 3:
							ui.Text(c, fmtVal(r.YearAgo)).FontSize(13).TextColor(p.body).FontFeatures("tnum")
						case 4:
							if r.Current != nil && r.Previous != nil {
								ratio, ok := relativeChange(*r.Current, *r.Previous)
								ui.Text(c, formatDeltaRatio(ratio, ok)).FontSize(13).TextColor(deltaColor(p, ratio, ok)).FontFeatures("tnum")
							} else {
								ui.Text(c, "-").TextColor(p.muted)
							}
						case 5:
							if r.Current != nil && r.YearAgo != nil {
								ratio, ok := relativeChange(*r.Current, *r.YearAgo)
								ui.Text(c, formatDeltaRatio(ratio, ok)).FontSize(13).TextColor(deltaColor(p, ratio, ok)).FontFeatures("tnum")
							} else {
								ui.Text(c, "-").TextColor(p.muted)
							}
						}
					}).Height(230).FillWidth()
				}
			})

			// Insights & sales contributions card (full Wails parity)
			s.renderInsightsCard(c, p)

			// Period comparison bar chart
			if len(res.Periods) > 0 {
				surfaceCard(c, p).FillWidth().Padding(18, 22, 16, 22).Gap(14).Children(func() {
					labels := make([]string, 0, len(res.Periods))
					vals := make([]float64, 0, len(res.Periods))
					for _, per := range res.Periods {
						labels = append(labels, periodDisplayLabel(per, s.settings.Locale))
						t := s.computePeriodTotals(per.Key)
						if t != nil {
							vals = append(vals, t.NetSalesAmount)
						} else {
							vals = append(vals, per.Totals.NetSalesAmount)
						}
					}
					cardHeader(c, p,
						s.tr("期間淨銷售額比較", "Net Sales by Period"),
						s.tr("將滑鼠移至長條或使用方向鍵檢視詳細金額", "Hover a bar or use arrow keys to inspect exact figures"),
						func() {
							countPill(c, p, fmt.Sprintf("%d %s", len(res.Periods), s.tr("期", "periods")), false)
						},
					)
					periodBarChart(c, p, s.tr("期間淨銷售額比較", "Net Sales by Period"), labels, vals, func(i int) string {
						per := res.Periods[i]
						return fmt.Sprintf("%s (%s~%s): %s", periodDisplayLabel(per, s.settings.Locale), per.From, per.To, formatMoney(vals[i]))
					})
				})
			}

			// Ranking limit selector + Top Sales & Top Quantity cards
			rankLimit := normalizeRankingLimit(s.settings.RankingLimit)
			ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
				ui.Text(c, s.tr("排行顯示筆數", "Ranking count")).FontSize(13).FontWeight(500).TextColor(p.muted)
				for _, choice := range rankingLimitChoices {
					lbl := fmt.Sprint(choice)
					if choiceChip(c.Key("rank-"+lbl), p, lbl, rankLimit == choice, false).Clicked() {
						s.settings.RankingLimit = choice
						s.analysisRankingInput = lbl
						s.persistSettings()
					}
				}
				rankInput := ui.TextInput(c.Key("rank-custom"), &s.analysisRankingInput).Placeholder("5-100").Width(68).FontFeatures("tnum")
				if rankInput.Changed() {
					s.analysisRankingEditing = true
				}
				if rankInput.Submitted() {
					if v, err := strconv.Atoi(strings.TrimSpace(s.analysisRankingInput)); err == nil {
						s.settings.RankingLimit = normalizeRankingLimit(v)
						s.analysisRankingInput = strconv.Itoa(s.settings.RankingLimit)
						s.persistSettings()
					} else {
						s.analysisRankingInput = strconv.Itoa(normalizeRankingLimit(s.settings.RankingLimit))
					}
					s.analysisRankingEditing = false
				}
				if rankInput.Shortcut(0, ui.KeyEscape) {
					s.analysisRankingInput = strconv.Itoa(normalizeRankingLimit(s.settings.RankingLimit))
					s.analysisRankingEditing = false
				}
				ui.Text(c, s.tr("(自訂 5–100，點擊品名檢視明細)", "(Custom 5–100; click product name for details)")).FontSize(12).TextColor(p.muted)
			})

			topSales := s.topRankedForCurrent("amount", rankLimit)
			topQty := s.topRankedForCurrent("quantity", rankLimit)
			ui.Row(c).FillWidth().Gap(14).AlignItems(ui.Stretch).Wrap().Children(func() {
				s.renderTopRankedCard(c, p, "top-sales", &s.analysisTableTop,
					s.tr("熱銷商品排行（金額）", "Top Products (Amount)"), topSales, true)
				s.renderTopRankedCard(c, p, "top-qty", &s.analysisTableTopQty,
					s.tr("熱銷商品排行（數量）", "Top Products (Quantity)"), topQty, false)
			})
		})
	})
}

func (s *State) topRankedForCurrent(metric string, limit int) []analysiscore.SalesAnalysisRankedItem {
	return derivedValue(s, "top-ranked:"+metric+":"+strconv.Itoa(limit), func() []analysiscore.SalesAnalysisRankedItem {
		return s.topRankedForCurrentUncached(metric, limit)
	})
}

func (s *State) topRankedForCurrentUncached(metric string, limit int) []analysiscore.SalesAnalysisRankedItem {
	f := s.currentFilterSpec()
	if items, ok := s.analysisPeriodItems["current"]; ok && len(items) > 0 {
		return buildTopRankedItems(filterItems(items, f), metric, limit)
	}
	var src []analysiscore.SalesAnalysisRankedItem
	if m := s.periodMemoByKey("current"); m != nil {
		if metric == "quantity" {
			src = m.TopQuantity
		} else {
			src = m.TopAmount
		}
	}
	if len(src) == 0 {
		if cur := s.periodByKey("current"); cur != nil {
			if metric == "quantity" {
				src = cur.TopQuantity
			} else {
				src = cur.TopAmount
			}
		}
	}
	if len(src) > limit {
		return src[:limit]
	}
	return src
}

func (s *State) renderTopRankedCard(c *ui.Context, p *palette, key string, list *ui.ListState, title string, items []analysiscore.SalesAnalysisRankedItem, amountFirst bool) {
	tableID := "top-sales"
	if !amountFirst {
		tableID = "top-quantity"
	}
	q := s.tableSearchQuery(tableID)
	if term := normalizeSearchText(q); term != "" {
		filtered := make([]analysiscore.SalesAnalysisRankedItem, 0, len(items))
		for _, it := range items {
			if strings.Contains(normalizeSearchText(it.Code+" "+it.Name), term) {
				filtered = append(filtered, it)
			}
		}
		items = filtered
	}
	surfaceCard(c, p).Grow(1).Basis(0).MinWidth(420).Padding(16, 18, 14, 18).Gap(10).Children(func() {
		cardHeader(c, p, title, fmt.Sprintf("%s %d %s", s.tr("前", "Top"), len(items), s.tr("筆", "items")), func() {
			if _, changed := searchBox(c, p, "tbl-srch-"+tableID, &q, s.tr("篩選…", "Filter…"), 130); changed {
				s.setTableSearchQuery(tableID, q)
			}
			s.columnPickerButton(c, p, tableID)
		})
		if len(items) == 0 {
			ui.Text(c, s.tr("無符合商品資料", "No matching products")).FontSize(13).TextColor(p.muted).Padding(16, 0, 16, 0)
			return
		}
		allCols := []ui.TableColumn{
			{ID: "rank", Title: "#", Width: 44, Align: ui.Center},
			{ID: "code", Title: s.tr("貨號", "Code"), Width: 96},
			{ID: "name", Title: s.tr("商品名稱", "Name")},
			{ID: "amount", Title: s.tr("淨銷售額", "Net Sales"), Width: 108, Align: ui.End},
			{ID: "qty", Title: s.tr("淨數量", "Qty"), Width: 76, Align: ui.End},
		}
		ids := []string{"rank", "code", "name", "amount", "qty"}
		if !amountFirst {
			allCols[3], allCols[4] = allCols[4], allCols[3]
			ids[3], ids[4] = ids[4], ids[3]
		}
		_, specs := s.tableSpecsForID(tableID)
		cols, origIdx := filterTableColsByIDs(allCols, ids, s.tableVisibleSet(tableID, specs))
		ui.Table(c.Key(key), list, cols, len(items), func(row, col int) {
			it := items[row]
			switch origIdx[col] {
			case 0:
				rank := fmt.Sprint(row + 1)
				if row < 3 {
					countPill(c, p, rank, true)
				} else {
					ui.Text(c, rank).FontSize(12.5).TextColor(p.muted).NoWrap()
				}
			case 1:
				ui.Text(c, it.Code).FontSize(12.5).TextColor(p.muted).SingleLine().FontFeatures("tnum")
			case 2:
				btn := ui.ButtonBase(c.Key(key + "-open-" + it.Code + "-" + fmt.Sprint(row))).FillWidth().Height(28).AlignItems(ui.Center)
				if btn.Clicked() {
					s.openProductDetails(it.Code, it.Name)
				}
				btn.Children(func() {
					ui.Text(c, it.Name).FontSize(13).FontWeight(500).TextColor(p.accentInk).SingleLine()
				})
			case 3:
				if amountFirst {
					ui.Text(c, formatMoney(it.Amount)).FontSize(13).FontWeight(600).TextColor(p.ink).SingleLine().FontFeatures("tnum")
				} else {
					ui.Text(c, formatNumber(it.Quantity)).FontSize(13).FontWeight(600).TextColor(p.ink).SingleLine().FontFeatures("tnum")
				}
			case 4:
				if amountFirst {
					ui.Text(c, formatNumber(it.Quantity)).FontSize(13).TextColor(p.body).SingleLine().FontFeatures("tnum")
				} else {
					ui.Text(c, formatMoney(it.Amount)).FontSize(13).TextColor(p.body).SingleLine().FontFeatures("tnum")
				}
			}
		}).Height(320).FillWidth()
	})
}

func (s *State) renderAnalysisStoresTab(c *ui.Context, p *palette) {
	allRows := s.storeComparisonRows()
	if len(allRows) == 0 {
		emptyState(c, p, iconStore, s.tr("無門店資料", "No store data"), "")
		return
	}
	rows := s.sortedFilteredStoreRows()

	surfaceCard(c, p).Fill().Padding(16, 20, 14, 20).Gap(10).Children(func() {
		ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Wrap().Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
				ui.Text(c, s.tr("門店銷售比較", "Store Comparison")).FontSize(17).Bold().TextColor(p.ink).SingleLine().Role(ui.RoleHeading)
				ui.Text(c, fmt.Sprintf("%d / %d %s", len(rows), len(allRows), s.tr("間門店（可點欄首排序）", "stores (click headers to sort)"))).FontSize(12.5).TextColor(p.muted).SingleLine()
			})
			searchBox(c, p, "stores-tab-search", &s.analysisStoreSearchTab, s.tr("搜尋門店代碼或名稱…", "Search store ID or name…"), 220)
			s.columnPickerButton(c, p, "stores")
		})
		if len(rows) == 0 {
			emptyState(c, p, iconSearch, s.tr("沒有符合搜尋條件的門店", "No matching stores"), s.tr("請調整或清除上方門店搜尋關鍵字。", "Adjust or clear the store search filter above."))
			return
		}
		allCols := []ui.TableColumn{
			{ID: "id", Title: s.tr("代碼", "ID"), Width: 76, Sortable: true},
			{ID: "name", Title: s.tr("門店名稱", "Store Name"), Sortable: true},
			{ID: "cur", Title: s.tr("本期", "Current"), Width: 118, Align: ui.End, Sortable: true},
			{ID: "prev", Title: s.tr("上期", "Previous"), Width: 118, Align: ui.End, Sortable: true},
			{ID: "yoy", Title: s.tr("去年同期", "Year ago"), Width: 118, Align: ui.End, Sortable: true},
			{ID: "vsPrev", Title: s.tr("較上期", "vs Prev"), Width: 88, Align: ui.End, Sortable: true},
			{ID: "vsYoY", Title: s.tr("較去年", "vs YoY"), Width: 88, Align: ui.End, Sortable: true},
			{ID: "tx", Title: s.tr("交易數", "Tx"), Width: 82, Align: ui.End, Sortable: true},
			{ID: "basket", Title: s.tr("客單價", "Basket"), Width: 88, Align: ui.End, Sortable: true},
		}
		_, stSpecs := s.tableSpecsForID("stores")
		cols, origIdx := filterTableColsByIDs(allCols, []string{"id", "name", "cur", "prev", "yoy", "vsPrev", "vsYoY", "tx", "basket"}, s.tableVisibleSet("stores", stSpecs))
		prevSort := s.analysisStoreSort
		s.analysisTableStores.Sort = &s.analysisStoreSort
		ui.Table(c.Key("stores-table"), &s.analysisTableStores, cols, len(rows), func(row, col int) {
			st := rows[row]
			switch origIdx[col] {
			case 0:
				ui.Text(c, st.BusinessID).FontSize(13).TextColor(p.muted).SingleLine().FontFeatures("tnum")
			case 1:
				ui.Text(c, st.Label).FontSize(13).FontWeight(500).TextColor(p.ink).SingleLine()
			case 2:
				ui.Text(c, formatMoney(st.CurrentNet)).FontSize(13).FontWeight(600).TextColor(p.ink).SingleLine().FontFeatures("tnum")
			case 3:
				if st.HasPrev {
					ui.Text(c, formatMoney(st.PrevNet)).FontSize(13).TextColor(p.body).SingleLine().FontFeatures("tnum")
				} else {
					ui.Text(c, "-").TextColor(p.muted)
				}
			case 4:
				if st.HasYearAgo {
					ui.Text(c, formatMoney(st.YearAgoNet)).FontSize(13).TextColor(p.body).SingleLine().FontFeatures("tnum")
				} else {
					ui.Text(c, "-").TextColor(p.muted)
				}
			case 5:
				if st.HasPrev {
					r, ok := relativeChange(st.CurrentNet, st.PrevNet)
					ui.Text(c, formatDeltaRatio(r, ok)).FontSize(13).TextColor(deltaColor(p, r, ok)).SingleLine().FontFeatures("tnum")
				} else {
					ui.Text(c, "-").TextColor(p.muted)
				}
			case 6:
				if st.HasYearAgo {
					r, ok := relativeChange(st.CurrentNet, st.YearAgoNet)
					ui.Text(c, formatDeltaRatio(r, ok)).FontSize(13).TextColor(deltaColor(p, r, ok)).SingleLine().FontFeatures("tnum")
				} else {
					ui.Text(c, "-").TextColor(p.muted)
				}
			case 7:
				if st.TxCount != nil {
					ui.Text(c, formatNumber(*st.TxCount)).FontSize(13).TextColor(p.body).SingleLine().FontFeatures("tnum")
				} else {
					ui.Text(c, "-").TextColor(p.muted)
				}
			case 8:
				if st.Basket != nil {
					ui.Text(c, formatMoney(*st.Basket)).FontSize(13).TextColor(p.body).SingleLine().FontFeatures("tnum")
				} else {
					ui.Text(c, "-").TextColor(p.muted)
				}
			}
		}).Grow(1).FillWidth()
		if s.analysisStoreSort != prevSort {
			s.persistTableSort("stores", s.analysisStoreSort)
		}
	})
}

func (s *State) renderAnalysisCategoriesTab(c *ui.Context, p *palette) {
	ui.Scroll(c.Key("tab-categories")).Grow(1).FillWidth().Children(func() {
		ui.Column(c).FillWidth().Gap(14).Padding(0, 2, 16, 0).Children(func() {
			ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Children(func() {
				ui.Text(c, s.tr("類別階層", "Category level")).FontSize(13.5).FontWeight(500).TextColor(p.body)
				if segmentedControl(c, p, "cat-level", s.tr("類別階層", "Category level"), &s.analysisCatLevel, []string{"L1", "L2", "L3", "L4", "L5"}, 52) {
					s.persistAnalysisQueryContext()
					s.reloadMemo()
				}
				ui.Spacer(c)
			})

			compRows := s.categoryComparisonRows(s.analysisCatLevel)
			var memoGroups []analysiscore.SalesAnalysisCategoryGroup
			if m := s.periodMemoByKey("current"); m != nil {
				memoGroups = m.AmountGroups
			}
			// Build donut groups from compRows when hydrated, else fallback to memoGroups.
			donutGroups := memoGroups
			var totalCur float64
			if len(compRows) > 0 {
				donutGroups = make([]analysiscore.SalesAnalysisCategoryGroup, 0, len(compRows))
				for _, r := range compRows {
					totalCur += r.Current
					donutGroups = append(donutGroups, analysiscore.SalesAnalysisCategoryGroup{
						ID: r.ID, Code: r.Code, Name: r.Name, Amount: r.Current, Quantity: r.QtyCur,
					})
				}
			} else {
				for _, g := range memoGroups {
					totalCur += g.Amount
				}
			}

			if len(donutGroups) == 0 {
				msg := s.tr("尚無類別彙總資料", "No category summary available")
				if s.analysisItemsLoading {
					msg = s.tr("正在載入商品明細…", "Loading item details…")
				} else if s.hasHydrationFailures() {
					msg = s.tr("部分期間明細載入失敗，請重試後再檢視。", "Item details failed to load for some periods. Retry to view.")
				}
				emptyState(c, p, iconLayers, msg, "")
				return
			}

			winW, _ := c.Size()
			if winW >= 1120 {
				ui.Row(c).FillWidth().Gap(14).AlignItems(ui.Stretch).Children(func() {
					surfaceCard(c, p).Width(300).Padding(18, 18, 16, 18).Gap(12).Shrink(0).Children(func() {
						cardHeader(c, p, s.tr("類別佔比", "Category Share"), fmt.Sprintf("L%d", s.analysisCatLevel+1), nil)
						categoryDonutChart(c, p, s.tr("類別佔比", "Category Share"), s.tr("總淨銷售額", "Total"), s.tr("其他", "Others"), donutGroups, totalCur)
					})
					s.renderCategoryCompCard(c, p, compRows, donutGroups, totalCur)
				})
			} else {
				s.renderCategoryCompCard(c, p, compRows, donutGroups, totalCur)
			}

			// Category sales & quantity rankings with period tabs
			salesPerKeys := []string{"current", "yearAgo", "yearAgoNext"}
			qtyPerKeys := []string{"current", "previous", "previous2"}
			ui.Row(c).FillWidth().Gap(14).AlignItems(ui.Stretch).Wrap().Children(func() {
				s.renderCategoryRankingCard(c, p, "cat-rank-sales", &s.analysisTableCatS,
					s.tr("類別銷售排行", "Category Sales Ranking"), salesPerKeys, &s.analysisCatSalesPeriod, true)
				s.renderCategoryRankingCard(c, p, "cat-rank-qty", &s.analysisTableCatQ,
					s.tr("類別數量排行", "Category Quantity Ranking"), qtyPerKeys, &s.analysisCatQtyPeriod, false)
			})
		})
	})
}

func (s *State) renderCategoryCompCard(c *ui.Context, p *palette, compRows []categoryCompRow, fallback []analysiscore.SalesAnalysisCategoryGroup, totalCur float64) {
	catQ := s.tableSearchQuery("categories")
	if term := normalizeSearchText(catQ); term != "" {
		if len(compRows) > 0 {
			filtered := make([]categoryCompRow, 0, len(compRows))
			for _, r := range compRows {
				if strings.Contains(normalizeSearchText(r.Code+" "+r.Name), term) {
					filtered = append(filtered, r)
				}
			}
			compRows = filtered
		}
		if len(fallback) > 0 {
			filtered := make([]analysiscore.SalesAnalysisCategoryGroup, 0, len(fallback))
			for _, g := range fallback {
				if strings.Contains(normalizeSearchText(g.Code+" "+g.Name), term) {
					filtered = append(filtered, g)
				}
			}
			fallback = filtered
		}
	}
	surfaceCard(c, p).Grow(1).MinWidth(0).Padding(16, 18, 14, 18).Gap(10).Children(func() {
		count := len(compRows)
		if count == 0 {
			count = len(fallback)
		}
		cardHeader(c, p,
			s.tr("類別期間比較", "Category Comparison"),
			fmt.Sprintf("%d %s", count, s.tr("個類別", "categories")),
			func() {
				if _, changed := searchBox(c, p, "tbl-srch-categories", &catQ, s.tr("搜尋類別…", "Search categories…"), 160); changed {
					s.setTableSearchQuery("categories", catQ)
				}
				s.columnPickerButton(c, p, "categories")
			},
		)
		if len(compRows) > 0 {
			allCols := []ui.TableColumn{
				{ID: "name", Title: s.tr("類別名稱", "Category"), Sortable: true},
				{ID: "cur", Title: s.tr("本期", "Current"), Width: 108, Align: ui.End, Sortable: true},
				{ID: "share", Title: s.tr("佔比", "Share"), Width: 112},
				{ID: "prev", Title: s.tr("上期", "Prev"), Width: 98, Align: ui.End, Sortable: true},
				{ID: "prev2", Title: s.tr("前期", "Prev 2"), Width: 98, Align: ui.End, Sortable: true},
				{ID: "yoy", Title: s.tr("去年", "YoY"), Width: 98, Align: ui.End, Sortable: true},
				{ID: "vsPrev", Title: s.tr("較上期", "vs Prev"), Width: 76, Align: ui.End},
				{ID: "vsYoY", Title: s.tr("較去年", "vs YoY"), Width: 76, Align: ui.End},
			}
			_, catSpecs := s.tableSpecsForID("categories")
			cols, origIdx := filterTableColsByIDs(allCols, []string{"name", "cur", "share", "prev", "prev2", "yoy", "vsPrev", "vsYoY"}, s.tableVisibleSet("categories", catSpecs))
			prevCatSort := s.analysisCatSort
			s.analysisTableCats.Sort = &s.analysisCatSort
			// compRows may be the memoized comparison slice shared with export
			// tables; sort a copy so the cached canonical order stays intact.
			compRows = append([]categoryCompRow(nil), compRows...)
			sort.SliceStable(compRows, func(i, j int) bool {
				a, b := compRows[i], compRows[j]
				less := false
				switch s.analysisCatSort.Column {
				case "name":
					less = a.Name < b.Name
				case "prev":
					less = a.Previous < b.Previous
				case "prev2":
					less = a.Previous2 < b.Previous2
				case "yoy":
					less = a.YearAgo < b.YearAgo
				default:
					less = a.Current < b.Current
				}
				if s.analysisCatSort.Descending {
					return !less
				}
				return less
			})
			ui.Table(c.Key("categories-table"), &s.analysisTableCats, cols, len(compRows), func(row, col int) {
				r := compRows[row]
				switch origIdx[col] {
				case 0:
					lbl := r.Name
					if r.Code != "" && r.Code != r.Name {
						lbl = r.Code + " " + r.Name
					}
					ui.Text(c, lbl).FontSize(13).FontWeight(500).TextColor(p.ink).SingleLine()
				case 1:
					ui.Text(c, formatMoney(r.Current)).FontSize(13).FontWeight(600).TextColor(p.ink).SingleLine().FontFeatures("tnum")
				case 2:
					ratio := 0.0
					if totalCur > 0 {
						ratio = r.Current / totalCur
					}
					inlineShareBar(c, p, ratio, formatShare(r.Current, totalCur))
				case 3:
					if r.HasPrev {
						ui.Text(c, formatMoney(r.Previous)).FontSize(12.5).TextColor(p.body).SingleLine().FontFeatures("tnum")
					} else {
						ui.Text(c, "-").TextColor(p.muted)
					}
				case 4:
					if r.HasPrev2 {
						ui.Text(c, formatMoney(r.Previous2)).FontSize(12.5).TextColor(p.body).SingleLine().FontFeatures("tnum")
					} else {
						ui.Text(c, "-").TextColor(p.muted)
					}
				case 5:
					if r.HasYoY {
						ui.Text(c, formatMoney(r.YearAgo)).FontSize(12.5).TextColor(p.body).SingleLine().FontFeatures("tnum")
					} else {
						ui.Text(c, "-").TextColor(p.muted)
					}
				case 6:
					if r.HasPrev {
						rt, ok := relativeChange(r.Current, r.Previous)
						ui.Text(c, formatDeltaRatio(rt, ok)).FontSize(12.5).TextColor(deltaColor(p, rt, ok)).SingleLine().FontFeatures("tnum")
					} else {
						ui.Text(c, "-").TextColor(p.muted)
					}
				case 7:
					if r.HasYoY {
						rt, ok := relativeChange(r.Current, r.YearAgo)
						ui.Text(c, formatDeltaRatio(rt, ok)).FontSize(12.5).TextColor(deltaColor(p, rt, ok)).SingleLine().FontFeatures("tnum")
					} else {
						ui.Text(c, "-").TextColor(p.muted)
					}
				}
			}).Height(320).FillWidth()
			if s.analysisCatSort != prevCatSort {
				s.persistTableSort("categories", s.analysisCatSort)
			}
			return
		}
		// Fallback to memo single-period table
		cols := []ui.TableColumn{
			{Title: s.tr("代碼", "Code"), Width: 92},
			{Title: s.tr("類別名稱", "Category")},
			{Title: s.tr("淨銷售額", "Net Sales"), Width: 120, Align: ui.End},
			{Title: s.tr("佔比", "Share"), Width: 140},
			{Title: s.tr("淨數量", "Net Qty"), Width: 96, Align: ui.End},
		}
		ui.Table(c.Key("categories-table-memo"), &s.analysisTableCats, cols, len(fallback), func(row, col int) {
			g := fallback[row]
			switch col {
			case 0:
				ui.Text(c, g.Code).FontSize(13).TextColor(p.muted).SingleLine()
			case 1:
				ui.Text(c, g.Name).FontSize(13).FontWeight(500).TextColor(p.ink).SingleLine()
			case 2:
				ui.Text(c, formatMoney(g.Amount)).FontSize(13).FontWeight(600).TextColor(p.ink).SingleLine()
			case 3:
				ratio := 0.0
				if totalCur > 0 {
					ratio = g.Amount / totalCur
				}
				inlineShareBar(c, p, ratio, formatShare(g.Amount, totalCur))
			case 4:
				ui.Text(c, formatNumber(g.Quantity)).FontSize(13).TextColor(p.body).SingleLine()
			}
		}).Height(320).FillWidth()
	})
}

func (s *State) renderCategoryRankingCard(c *ui.Context, p *palette, key string, list *ui.ListState, title string, periodKeys []string, selected *string, byAmount bool) {
	tableID := "category-sales"
	if !byAmount {
		tableID = "category-quantity"
	}
	q := s.tableSearchQuery(tableID)
	surfaceCard(c, p).Grow(1).Basis(0).MinWidth(420).Padding(16, 18, 14, 18).Gap(10).Children(func() {
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
			ui.Text(c, title).FontSize(15).Bold().TextColor(p.ink)
			ui.Spacer(c)
			if _, changed := searchBox(c, p, "tbl-srch-"+tableID, &q, s.tr("篩選…", "Filter…"), 130); changed {
				s.setTableSearchQuery(tableID, q)
			}
			for _, pk := range periodKeys {
				if s.periodByKey(pk) == nil {
					continue
				}
				if choiceChip(c.Key(key+"-p-"+pk), p, periodLabel(pk, s.settings.Locale), *selected == pk, false).Clicked() {
					*selected = pk
				}
			}
		})
		type flatRow struct {
			cat, code, name string
			amt, qty        float64
		}
		term := normalizeSearchText(q)
		var rows []flatRow
		if m := s.periodMemoByKey(*selected); m != nil {
			groups := m.AmountGroups
			if !byAmount {
				groups = m.QuantityGroups
			}
			for _, g := range groups {
				for _, it := range g.Items {
					if term != "" && !strings.Contains(normalizeSearchText(g.Name+" "+it.Code+" "+it.Name), term) {
						continue
					}
					rows = append(rows, flatRow{cat: g.Name, code: it.Code, name: it.Name, amt: it.Amount, qty: it.Quantity})
					if len(rows) >= normalizeRankingLimit(s.settings.RankingLimit)*3 {
						break
					}
				}
				if len(rows) >= normalizeRankingLimit(s.settings.RankingLimit)*3 {
					break
				}
			}
		}
		if len(rows) == 0 {
			ui.Text(c, s.tr("無排行資料", "No ranking data")).FontSize(13).TextColor(p.muted).Padding(12, 0, 12, 0)
			return
		}
		cols := []ui.TableColumn{
			{Title: s.tr("類別", "Category"), Width: 112},
			{Title: s.tr("商品名稱", "Name")},
			{Title: s.tr("淨銷售額", "Net Sales"), Width: 100, Align: ui.End},
			{Title: s.tr("數量", "Qty"), Width: 68, Align: ui.End},
		}
		ui.Table(c.Key(key), list, cols, len(rows), func(row, col int) {
			r := rows[row]
			switch col {
			case 0:
				ui.Text(c, r.cat).FontSize(12.5).TextColor(p.muted).SingleLine()
			case 1:
				btn := ui.ButtonBase(c.Key(fmt.Sprintf("%s-it-%d-%s", key, row, r.code))).FillWidth().Height(28).AlignItems(ui.Center)
				if btn.Clicked() {
					s.openProductDetails(r.code, r.name)
				}
				btn.Children(func() {
					ui.Text(c, r.name).FontSize(13).FontWeight(500).TextColor(p.accentInk).SingleLine()
				})
			case 2:
				ui.Text(c, formatMoney(r.amt)).FontSize(12.5).FontWeight(600).TextColor(p.ink).SingleLine().FontFeatures("tnum")
			case 3:
				ui.Text(c, formatNumber(r.qty)).FontSize(12.5).TextColor(p.body).SingleLine().FontFeatures("tnum")
			}
		}).Height(260).FillWidth()
	})
}

func (s *State) renderAnalysisFocusTab(c *ui.Context, p *palette) {
	var focusGroups []analysiscore.SalesAnalysisFocusGroup
	if m := s.periodMemoByKey("yearAgoNext"); m != nil && len(m.FocusGroups) > 0 {
		focusGroups = m.FocusGroups
	} else if m := s.periodMemoByKey("current"); m != nil && len(m.FocusGroups) > 0 {
		focusGroups = m.FocusGroups
	}
	if len(focusGroups) == 0 {
		title := s.tr("尚無重點商品追蹤資料", "No focus product data")
		sub := s.tr("請先在「貨號群組」設定追蹤貨號，或確認報表包含去年下月／A01-A03 類別商品。",
			"Configure promoter groups under Item Codes, or ensure the report includes Next Month Last Year / A01–A03 items.")
		if s.analysisItemsLoading {
			title = s.tr("正在載入商品明細…", "Loading item details…")
			sub = s.analysisHydratingPeriod
		} else if s.hasHydrationFailures() {
			title = s.tr("部分期間明細載入失敗", "Item details failed for some periods")
			sub = s.tr("請點擊上方「重試失敗明細」以重新載入。", "Click Retry failed details above to reload.")
		}
		emptyState(c, p, iconItemCode, title, sub)
		return
	}
	focusLabel := func(g analysiscore.SalesAnalysisFocusGroup) string {
		if strings.TrimSpace(g.Name) != "" {
			return g.Name
		}
		switch g.ID {
		case "health":
			return s.tr("保健 (A01)", "Health (A01)")
		case "skin":
			return s.tr("護膚 (A02)", "Skincare (A02)")
		case "pc":
			return s.tr("個護 (A03)", "Personal Care (A03)")
		default:
			if g.Prefix != "" {
				return g.Prefix
			}
			return g.ID
		}
	}
	type focusRow struct {
		group, code, name string
		amt, qty, curAmt  float64
	}
	var salesRows, qtyRows []focusRow
	for _, g := range focusGroups {
		gl := focusLabel(g)
		for _, it := range g.Sales {
			salesRows = append(salesRows, focusRow{group: gl, code: it.Code, name: it.Name, amt: it.Amount, qty: it.Quantity, curAmt: it.CurrentAmount})
		}
		for _, it := range g.Quantity {
			qtyRows = append(qtyRows, focusRow{group: gl, code: it.Code, name: it.Name, amt: it.Amount, qty: it.Quantity, curAmt: it.CurrentAmount})
		}
	}

	ui.Scroll(c.Key("tab-focus")).Grow(1).FillWidth().Children(func() {
		ui.Column(c).FillWidth().Gap(14).Padding(0, 2, 16, 0).Children(func() {
			renderTable := func(key string, list *ui.ListState, title string, rows []focusRow) {
				tableID := "focus-sales"
				if key == "focus-qty" {
					tableID = "focus-quantity"
				}
				q := s.tableSearchQuery(tableID)
				if term := normalizeSearchText(q); term != "" {
					filtered := make([]focusRow, 0, len(rows))
					for _, r := range rows {
						if strings.Contains(normalizeSearchText(r.group+" "+r.code+" "+r.name), term) {
							filtered = append(filtered, r)
						}
					}
					rows = filtered
				}
				surfaceCard(c, p).FillWidth().Padding(16, 18, 14, 18).Gap(10).Children(func() {
					cardHeader(c, p, title, fmt.Sprintf("%d %s", len(rows), s.tr("筆", "items")), func() {
						if _, changed := searchBox(c, p, "tbl-srch-"+tableID, &q, s.tr("篩選…", "Filter…"), 150); changed {
							s.setTableSearchQuery(tableID, q)
						}
						s.columnPickerButton(c, p, tableID)
					})
					allCols := []ui.TableColumn{
						{ID: "group", Title: s.tr("群組", "Group"), Width: 120},
						{ID: "code", Title: s.tr("貨號", "Code"), Width: 100},
						{ID: "name", Title: s.tr("商品名稱", "Name")},
						{ID: "amount", Title: s.tr("基準金額", "Base Amt"), Width: 112, Align: ui.End},
						{ID: "qty", Title: s.tr("基準量", "Base Qty"), Width: 84, Align: ui.End},
						{ID: "curAmt", Title: s.tr("本期金額", "Current Amt"), Width: 112, Align: ui.End},
					}
					_, fSpecs := s.tableSpecsForID(tableID)
					cols, origIdx := filterTableColsByIDs(allCols, []string{"group", "code", "name", "amount", "qty", "curAmt"}, s.tableVisibleSet(tableID, fSpecs))
					ui.Table(c.Key(key), list, cols, len(rows), func(row, col int) {
						r := rows[row]
						switch origIdx[col] {
						case 0:
							ui.Text(c, r.group).FontSize(12.5).TextColor(p.muted).SingleLine()
						case 1:
							ui.Text(c, r.code).FontSize(12.5).TextColor(p.muted).SingleLine().FontFeatures("tnum")
						case 2:
							btn := ui.ButtonBase(c.Key(fmt.Sprintf("%s-o-%d-%s", key, row, r.code))).FillWidth().Height(28).AlignItems(ui.Center)
							if btn.Clicked() {
								s.openProductDetails(r.code, r.name)
							}
							btn.Children(func() {
								ui.Text(c, r.name).FontSize(13).FontWeight(500).TextColor(p.accentInk).SingleLine()
							})
						case 3:
							ui.Text(c, formatMoney(r.amt)).FontSize(13).FontWeight(600).TextColor(p.ink).SingleLine().FontFeatures("tnum")
						case 4:
							ui.Text(c, formatNumber(r.qty)).FontSize(13).TextColor(p.body).SingleLine().FontFeatures("tnum")
						case 5:
							ui.Text(c, formatMoney(r.curAmt)).FontSize(13).TextColor(p.body).SingleLine().FontFeatures("tnum")
						}
					}).Height(260).FillWidth()
				})
			}
			renderTable("focus-sales", &s.analysisTableFocusS, s.tr("重點商品（依金額）", "Focus Products (Sales)"), salesRows)
			renderTable("focus-qty", &s.analysisTableFocusQ, s.tr("重點商品（依數量）", "Focus Products (Quantity)"), qtyRows)
		})
	})
}

func (s *State) renderAnalysisItemsTab(c *ui.Context, p *palette) {
	ui.Column(c).Fill().Gap(12).Children(func() {
		surfaceCard(c, p).FillWidth().Padding(10, 14, 10, 14).Children(func() {
			ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
				// Period selector
				perOpts := []string{}
				perKeys := []string{}
				selPer := ""
				for _, per := range s.analysisResult.Periods {
					lbl := periodDisplayLabel(per, s.settings.Locale)
					perOpts = append(perOpts, lbl)
					perKeys = append(perKeys, per.Key)
					if per.Key == s.analysisItemPeriod {
						selPer = lbl
					}
				}
				if len(perOpts) > 0 {
					if selPer == "" {
						selPer = perOpts[0]
					}
					if ui.Select(c.Key("item-period"), &selPer, perOpts).Width(140).Changed() {
						for i, lbl := range perOpts {
							if lbl == selPer {
								s.analysisItemPeriod = perKeys[i]
								s.analysisItemPage = 0
								s.refreshItemsPage()
								break
							}
						}
					}
				}

				// Store selector
				storeOpts := []string{s.tr("全部門店", "All stores")}
				storeIDs := []string{""}
				selStore := storeOpts[0]
				for _, st := range s.analysisResult.Stores {
					storeOpts = append(storeOpts, fmt.Sprintf("%s %s", st.BusinessID, st.Label))
					storeIDs = append(storeIDs, st.BusinessID)
					if st.BusinessID == s.analysisItemStore {
						selStore = storeOpts[len(storeOpts)-1]
					}
				}
				if ui.Select(c.Key("item-store"), &selStore, storeOpts).Width(165).Changed() {
					for i, lbl := range storeOpts {
						if lbl == selStore {
							s.analysisItemStore = storeIDs[i]
							s.analysisItemPage = 0
							s.refreshItemsPage()
							break
						}
					}
				}

				if _, changed := searchBox(c, p, "item-search", &s.analysisItemSearch, s.tr("搜尋貨號/品名/品牌", "Search code/name/brand"), 200); changed {
					s.analysisItemPage = 0
					s.refreshItemsPage()
				}

				if s.analysisItemsLoading {
					ui.Spinner(c)
				}
				ui.Spacer(c)
				countPill(c, p, fmt.Sprintf("%d %s", s.analysisItemResult.Total, s.tr("筆", "rows")), false)
				if softButton(c, p, s.tr("上一頁", "Prev"), nil, s.analysisItemPage <= 0).Height(30).Clicked() {
					s.analysisItemPage--
					s.refreshItemsPage()
				}
				maxPage := 0
				if s.analysisItemResult.Limit > 0 && s.analysisItemResult.Total > 0 {
					maxPage = (s.analysisItemResult.Total - 1) / s.analysisItemResult.Limit
				}
				ui.Text(c, fmt.Sprintf("%d / %d", s.analysisItemPage+1, maxPage+1)).FontSize(13).FontWeight(500).TextColor(p.body).NoWrap().FontFeatures("tnum")
				if softButton(c, p, s.tr("下一頁", "Next"), nil, s.analysisItemPage >= maxPage).Height(30).Clicked() {
					s.analysisItemPage++
					s.refreshItemsPage()
				}
				s.columnPickerButton(c, p, "products")
			})
		})

		surfaceCard(c, p).Grow(1).MinHeight(0).FillWidth().Padding(12, 16, 12, 16).Children(func() {
			items := s.analysisItemResult.Items
			if len(items) == 0 {
				msg := s.tr("尚無符合條件的商品明細", "No matching item details")
				sub := s.tr("請調整搜尋關鍵字、門店或篩選條件，或切換其他期間檢視。", "Adjust search, store, or filters, or switch to another period.")
				if s.analysisItemsLoading {
					msg = s.tr("正在載入商品明細…", "Loading item details…")
					sub = s.analysisHydratingPeriod
				} else if s.hasHydrationFailures() {
					msg = s.tr("此期間明細載入失敗", "Item details failed to load for this period")
					sub = s.tr("請點擊上方「重試失敗明細」以重新載入。", "Click Retry failed details above to reload.")
				}
				ui.Column(c).Fill().Center().Padding(32, 20, 32, 20).Gap(8).Children(func() {
					ui.Icon(c, iconPackage).Size(26, 26).TextColor(p.muted.Alpha(0.75))
					ui.Text(c, msg).FontSize(14.5).Bold().TextColor(p.ink)
					if sub != "" {
						ui.Text(c, sub).FontSize(12.5).TextColor(p.muted).TextAlign(ui.Center)
					}
				})
				return
			}
			allCols := []ui.TableColumn{
				{ID: "store", Title: s.tr("門店", "Store"), Width: 96, Sortable: true},
				{ID: "cat", Title: s.tr("分類", "Category"), Width: 112},
				{ID: "code", Title: s.tr("貨號", "Code"), Width: 98, Sortable: true},
				{ID: "name", Title: s.tr("商品名稱 / 品牌", "Product / Brand"), Sortable: true},
				{ID: "tx", Title: s.tr("交易數", "Tx"), Width: 68, Align: ui.End, Sortable: true},
				{ID: "gross", Title: s.tr("銷售額", "Gross"), Width: 98, Align: ui.End, Sortable: true},
				{ID: "ret", Title: s.tr("退貨", "Returns"), Width: 88, Align: ui.End, Sortable: true},
				{ID: "qty", Title: s.tr("淨數量", "Qty"), Width: 72, Align: ui.End, Sortable: true},
				{ID: "amount", Title: s.tr("淨銷售額", "Net Sales"), Width: 106, Align: ui.End, Sortable: true},
			}
			_, pSpecs := s.tableSpecsForID("products")
			cols, origIdx := filterTableColsByIDs(allCols, []string{"store", "cat", "code", "name", "tx", "gross", "ret", "qty", "amount"}, s.tableVisibleSet("products", pSpecs))
			prevSort := s.analysisItemSortSt
			s.analysisTableItems.Sort = &s.analysisItemSortSt
			ui.Table(c.Key("items-table"), &s.analysisTableItems, cols, len(items), func(row, col int) {
				it := items[row]
				switch origIdx[col] {
				case 0:
					ui.Text(c, it.StoreID).FontSize(12.5).TextColor(p.body).SingleLine()
				case 1:
					cat := it.Category4
					if cat == "" {
						cat = it.Category5
					}
					if cat == "" {
						cat = it.Category1
					}
					ui.Text(c, cat).FontSize(12.5).TextColor(p.muted).SingleLine()
				case 2:
					ui.Text(c, it.ArticleCode).FontSize(12.5).TextColor(p.muted).SingleLine().FontFeatures("tnum")
				case 3:
					btn := ui.ButtonBase(c.Key(fmt.Sprintf("it-open-%d-%s", row, it.ArticleCode))).FillWidth().Height(28).AlignItems(ui.Center)
					if btn.Clicked() {
						s.openProductDetails(it.ArticleCode, it.ArticleName)
					}
					btn.Children(func() {
						label := it.ArticleName
						if it.BrandName != "" {
							label = fmt.Sprintf("%s  ·  %s", it.ArticleName, it.BrandName)
						}
						ui.Text(c, label).FontSize(13).FontWeight(500).TextColor(p.accentInk).SingleLine()
					})
				case 4:
					ui.Text(c, formatNumber(it.TransactionCount)).FontSize(12.5).TextColor(p.body).SingleLine().FontFeatures("tnum")
				case 5:
					ui.Text(c, formatMoney(it.SaleAmount)).FontSize(12.5).TextColor(p.body).SingleLine().FontFeatures("tnum")
				case 6:
					ui.Text(c, formatMoney(it.ReturnAmount)).FontSize(12.5).TextColor(p.muted).SingleLine().FontFeatures("tnum")
				case 7:
					ui.Text(c, formatNumber(it.NetQuantity)).FontSize(12.5).TextColor(p.body).SingleLine().FontFeatures("tnum")
				case 8:
					ui.Text(c, formatMoney(it.NetSalesAmount)).FontSize(13).FontWeight(600).TextColor(p.ink).SingleLine().FontFeatures("tnum")
				}
			}).Grow(1).FillWidth()
			if s.analysisItemSortSt != prevSort {
				s.analysisItemPage = 0
				s.persistTableSort("products", s.analysisItemSortSt)
				s.refreshItemsPage()
			}
		})
	})
}

func (s *State) renderAnalysisWeeksTab(c *ui.Context, p *palette) {
	weeks := s.analysisResult.Weeks
	if len(weeks) == 0 {
		emptyState(c, p, iconActivity, s.tr("此報表未包含週比較資料", "No weekly comparison data in this report"), "")
		return
	}
	if s.analysisWeekIdx >= len(weeks) {
		s.analysisWeekIdx = len(weeks) - 1
	}
	if s.analysisWeekIdx < 0 {
		s.analysisWeekIdx = 0
	}
	week := weeks[s.analysisWeekIdx]
	weekAligned := hasWeekAlignedComparison(s.analysisResult.Periods)

	ui.Scroll(c.Key("tab-weeks")).Grow(1).FillWidth().Children(func() {
		ui.Column(c).FillWidth().Gap(14).Padding(0, 2, 16, 0).Children(func() {
			// Week selector chips when multiple weeks exist
			if len(weeks) > 1 {
				ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Wrap().Children(func() {
					ui.Text(c, s.tr("選擇週次：", "Week:")).FontSize(13).TextColor(p.muted)
					for i, w := range weeks {
						lbl := fmt.Sprintf("%s ~ %s", w.From, w.To)
						if choiceChip(c.Key("wk-chip-"+fmt.Sprint(i)), p, lbl, i == s.analysisWeekIdx, false).Clicked() {
							s.analysisWeekIdx = i
						}
					}
				})
			}

			surfaceCard(c, p).FillWidth().Padding(18, 20, 16, 20).Gap(12).Children(func() {
				hint := s.tr("ISO 週比較口徑（本週 vs 上週）", "ISO week comparison (this week vs last week)")
				if weekAligned {
					hint = s.tr("已對齊星期比較區間（本期 vs 上期）", "Weekday-aligned comparison windows (current vs previous)")
				}
				cardHeader(c, p,
					s.tr("週銷售額對比", "Weekly Sales Comparison"),
					hint,
					func() {
						countPill(c, p, fmt.Sprintf("%d %s", len(weeks), s.tr("週", "weeks")), false)
					},
				)
				weeklyCompareChart(c, p,
					s.tr("週銷售額對比", "Weekly Sales Comparison"),
					s.tr("本週銷售", "Sales TW"),
					s.tr("上週銷售", "Sales LW"),
					weeks,
				)
			})

			// Segmented store breakdown (Local vs Tourist + subtotals + all-store total)
			rows := s.filteredSortedWeeklyRows(week)

			surfaceCard(c, p).FillWidth().Padding(16, 18, 14, 18).Gap(10).Children(func() {
				ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
					ui.Text(c, fmt.Sprintf("%s (%s ~ %s)", s.tr("門店週表現明細", "Weekly Store Breakdown"), week.From, week.To)).
						FontSize(15).Bold().TextColor(p.ink)
					ui.Spacer(c)
					searchBox(c, p, "week-search", &s.analysisWeekSearch, s.tr("篩選門店…", "Filter stores…"), 180)
					s.columnPickerButton(c, p, "weekly")
				})
				if len(rows) == 0 {
					if strings.TrimSpace(s.analysisWeekSearch) != "" {
						ui.Text(c, s.tr("沒有符合搜尋條件的門店。", "No matching stores for this search.")).FontSize(13).TextColor(p.muted)
					} else {
						ui.Text(c, s.tr("此週無分店明細資料（僅包含合計）。", "No per-store rows for this week (totals only).")).FontSize(13).TextColor(p.muted)
					}
					return
				}
				twLbl := s.tr("本週", "This week")
				lwLbl := s.tr("上週", "Last week")
				if weekAligned {
					twLbl = s.tr("本期", "Current")
					lwLbl = s.tr("上期", "Previous")
				}
				allCols := []ui.TableColumn{
					{ID: "store", Title: s.tr("門店 / 分類", "Store / Segment"), Width: 176, Sortable: true},
					{ID: "tw", Title: twLbl, Width: 112, Align: ui.End, Sortable: true},
					{ID: "lw", Title: lwLbl, Width: 112, Align: ui.End, Sortable: true},
					{ID: "var", Title: s.tr("差異", "Variance"), Width: 108, Align: ui.End, Sortable: true},
					{ID: "varPct", Title: s.tr("差異 %", "Var %"), Width: 84, Align: ui.End, Sortable: true},
					{ID: "wkday", Title: s.tr("平日 %", "Weekday %"), Width: 86, Align: ui.End, Sortable: true},
					{ID: "wkend", Title: s.tr("假日 %", "Weekend %"), Width: 86, Align: ui.End, Sortable: true},
					{ID: "cust", Title: s.tr("客數 %", "Cust %"), Width: 84, Align: ui.End, Sortable: true},
				}
				_, wSpecs := s.tableSpecsForID("weekly")
				cols, origIdx := filterTableColsByIDs(allCols, []string{"store", "tw", "lw", "var", "varPct", "wkday", "wkend", "cust"}, s.tableVisibleSet("weekly", wSpecs))
				prevWeekSort := s.analysisWeekSort
				s.analysisTableWeeks.Sort = &s.analysisWeekSort
				ui.Table(c.Key("weeks-store-table"), &s.analysisTableWeeks, cols, len(rows), func(row, col int) {
					r := rows[row]
					isTotal := r.Kind != weeklyRowStore
					fw := 500
					if isTotal {
						fw = 700
					}
					v := r.Values
					diff := v.SalesTW - v.SalesLW
					switch origIdx[col] {
					case 0:
						lbl := r.Label
						if !isTotal && r.Sub != "" && r.Sub != r.Label {
							lbl = r.Label + " · " + r.Sub
						}
						clr := p.ink
						if r.Kind == weeklyRowAllTotal {
							clr = p.accentInk
						}
						ui.Text(c, lbl).FontSize(13).FontWeight(fw).TextColor(clr).SingleLine()
					case 1:
						ui.Text(c, formatMoney(v.SalesTW)).FontSize(13).FontWeight(fw).TextColor(p.ink).SingleLine().FontFeatures("tnum")
					case 2:
						ui.Text(c, formatMoney(v.SalesLW)).FontSize(13).TextColor(p.body).SingleLine().FontFeatures("tnum")
					case 3:
						clr := p.body
						if diff > 0 {
							clr = p.good.ink
						} else if diff < 0 {
							clr = p.bad.ink
						}
						ui.Text(c, formatMoney(diff)).FontSize(13).FontWeight(fw).TextColor(clr).SingleLine().FontFeatures("tnum")
					case 4:
						rt, ok := relativeChange(v.SalesTW, v.SalesLW)
						ui.Text(c, formatDeltaRatio(rt, ok)).FontSize(13).FontWeight(fw).TextColor(deltaColor(p, rt, ok)).SingleLine().FontFeatures("tnum")
					case 5:
						rt, ok := relativeChange(v.WeekdaySalesTW, v.WeekdaySalesLW)
						ui.Text(c, formatDeltaRatio(rt, ok)).FontSize(13).TextColor(deltaColor(p, rt, ok)).SingleLine().FontFeatures("tnum")
					case 6:
						rt, ok := relativeChange(v.WeekendSalesTW, v.WeekendSalesLW)
						ui.Text(c, formatDeltaRatio(rt, ok)).FontSize(13).TextColor(deltaColor(p, rt, ok)).SingleLine().FontFeatures("tnum")
					case 7:
						rt, ok := relativeChange(v.CustomersTW, v.CustomersLW)
						ui.Text(c, formatDeltaRatio(rt, ok)).FontSize(13).TextColor(deltaColor(p, rt, ok)).SingleLine().FontFeatures("tnum")
					}
				}).Height(min(float32(380), float32(42+len(rows)*34))).FillWidth()
				if s.analysisWeekSort != prevWeekSort {
					s.persistTableSort("weekly", s.analysisWeekSort)
				}
			})
		})
	})
}

func (s *State) renderAnalysisHistoryTab(c *ui.Context, p *palette) {
	ui.Scroll(c.Key("tab-history")).Grow(1).FillWidth().Children(func() {
		s.renderHistoryBody(c, p, false)
	})
}

func deltaColor(p *palette, ratio float64, ok bool) ui.Color {
	if !ok {
		return p.muted
	}
	if ratio > 0 {
		return p.good.ink
	}
	if ratio < 0 {
		return p.bad.ink
	}
	return p.body
}

func shortID(id string) string {
	if len(id) <= 6 {
		return id
	}
	return id[:6]
}

// ---------------- Backend actions ----------------

func (s *State) storeButtonLabel() string {
	total := len(s.analysisStores)
	sel := len(s.analysisSelected)
	if s.analysisStoresLoading {
		return s.tr("載入門店…", "Loading…")
	}
	if total == 0 {
		if sel > 0 {
			return fmt.Sprintf("%s (%d)", s.tr("已選門店", "Stores"), sel)
		}
		return s.tr("選擇門店", "Select stores")
	}
	if sel == total {
		return fmt.Sprintf("%s (%d)", s.tr("全部門店", "All stores"), total)
	}
	return fmt.Sprintf("%s (%d/%d)", s.tr("已選門店", "Stores"), sel, total)
}

func (s *State) loadAnalysisStores(preserveSelection bool) {
	profileID := s.analysisProfileID
	if profileID == "" {
		return
	}
	s.analysisStoreLoadGen++
	gen := s.analysisStoreLoadGen
	s.analysisStoresLoading = true
	s.analysisStoresErr = ""
	s.runAsync(func() {
		stores, err := s.app.ListSalesAnalysisStores(desktop.ProfileIDRequest{
			ProfileID:          profileID,
			SimulateStoreCount: normalizeSimulateStoreCount(s.settings.SimulateStoreCount),
		})
		s.update(func() {
			if gen != s.analysisStoreLoadGen {
				return
			}
			s.analysisStoresLoading = false
			if err != nil {
				s.analysisStoresErr = formatBackendError(s.settings.Locale, err)
				return
			}
			s.analysisStores = stores
			s.analysisStoresErr = ""
			if preserveSelection && len(s.analysisSelected) > 0 {
				avail := make(map[string]bool, len(stores))
				for _, st := range stores {
					avail[st.BusinessID] = true
				}
				next := make(map[string]bool, len(s.analysisSelected))
				for id, ok := range s.analysisSelected {
					if ok && avail[id] {
						next[id] = true
					}
				}
				if len(next) == 0 {
					for _, st := range stores {
						next[st.BusinessID] = true
					}
				}
				s.analysisSelected = next
			} else {
				// Default new store load selects ALL stores (matching Wails).
				next := make(map[string]bool, len(stores))
				for _, st := range stores {
					next[st.BusinessID] = true
				}
				s.analysisSelected = next
			}
			s.persistAnalysisQueryContext()
		})
	})
}

func (s *State) openStorePicker() {
	s.analysisStoreModal = true
	if len(s.analysisStores) == 0 && !s.analysisStoresLoading && s.analysisProfileID != "" {
		s.loadAnalysisStores(true)
	}
}

func (s *State) runSalesAnalysis() {
	if !s.canRunAnalysis() {
		return
	}
	periods, ok := buildPeriodRequests(s.analysisMode, s.analysisMonth, s.analysisFrom, s.analysisTo, s.settings.Locale, time.Now())
	if !ok || len(periods) == 0 {
		s.analysisErr = s.queryValidationError()
		return
	}
	if len(s.analysisSelected) == 0 {
		s.analysisErr = s.tr("請至少選取一間門店", "Select at least one store")
		return
	}
	req := desktop.SalesAnalysisRequest{
		ProfileID:          s.analysisProfileID,
		Concurrency:        s.settings.Concurrency,
		SimulateStoreCount: normalizeSimulateStoreCount(s.settings.SimulateStoreCount),
		Periods:            periods,
	}
	for id, sel := range s.analysisSelected {
		if sel {
			req.StoreIDs = append(req.StoreIDs, id)
		}
	}
	sort.Strings(req.StoreIDs)
	s.persistAnalysisQueryContext()

	submittedPreset := s.stagedPreset
	submittedDraft := s.captureQueryDraft()

	prevOpID := s.analysisOpID
	s.analysisBusy = true
	s.analysisCancelling = false
	s.analysisExpired = false
	s.analysisErr = ""
	s.analysisMsg = ""
	s.analysisMemoErr = ""
	s.analysisItemsErr = ""
	s.analysisHydrationFailures = make(map[string]string)
	s.analysisHydratingKeys = make(map[string]bool)
	s.syncHydrationLoading()
	s.analysisRestoredAt = ""
	s.analysisQueriedAt = ""
	s.analysisQueryDurMS = 0
	s.analysisProgress = 0
	s.analysisProgressText = s.tr("正在登入並準備查詢…", "Signing in and preparing queries…")

	// Clear old report immediately like Wails and reset derived state.
	s.analysisResult = nil
	s.analysisMemo = nil
	s.analysisOpID = ""
	s.analysisSavedAt = ""
	s.clearAnalysisDerived()
	s.analysisPeriodItems = make(map[string][]analysiscore.SalesAnalysisItem)
	s.analysisItemsEpoch++
	s.analysisHydrationGen++
	s.analysisPeriodItemsOp = ""
	s.analysisItemResult = reportexport.UnpackedItemPage{}
	s.analysisGlobalSearch = ""
	s.analysisGlobalSearchApplied = ""
	s.analysisGroupID = ""
	s.analysisFacets = [5]map[string]bool{}
	s.analysisOpenFacet = 0
	s.analysisItemPage = 0
	s.analysisWeekIdx = 0
	s.analysisTab = 0
	s.clearAllTableSearches()

	startedAt := time.Now()
	s.runAsync(func() {
		if prevOpID != "" {
			_ = s.app.CancelSalesAnalysis(desktop.OperationRequest{OperationID: prevOpID})
		}
		res, err := s.app.RunSalesAnalysis(req)
		elapsedMS := time.Since(startedAt).Milliseconds()
		var memo *desktop.SalesAnalysisReportMemo
		var memoErr error
		if err == nil && res.OperationID != "" {
			if m, mErr := s.app.GetSalesAnalysisReportMemo(desktop.SalesAnalysisReportMemoRequest{
				OperationID:      res.OperationID,
				CategoryLevel:    fmt.Sprintf("category%d", s.analysisCatLevel+1),
				ExcludeZeroGifts: s.analysisExclGifts,
				ExcludeStamps:    s.analysisExclStamps,
			}); mErr == nil {
				memo = &m
			} else {
				memoErr = mErr
			}
		}
		s.update(func() {
			s.analysisBusy = false
			s.analysisCancelling = false
			if err != nil {
				s.analysisProgress = 0
				s.analysisProgressText = ""
				s.analysisPhase = ""
				s.analysisCurrent = 0
				s.analysisTotal = 0
				s.analysisScope = ""
				s.analysisErr = formatBackendErrorMultiline(s.settings.Locale, err)
				if !isCancelledError(err) {
					s.activityError = formatBackendError(s.settings.Locale, err)
					s.activityErrorSource = "analysis"
				}
				return
			}
			s.analysisResult = &res
			s.analysisOpID = res.OperationID
			s.analysisSavedAt = ""
			s.analysisRestoredAt = ""
			s.analysisQueriedAt = time.Now().Format(time.RFC3339)
			if res.QueryDurationMS > 0 {
				s.analysisQueryDurMS = res.QueryDurationMS
			} else {
				s.analysisQueryDurMS = elapsedMS
			}
			s.analysisMemo = memo
			s.appliedQuery = ptrDraft(submittedDraft)
			if submittedPreset != nil {
				s.analysisGlobalSearch = submittedPreset.Search
				s.analysisGlobalSearchApplied = submittedPreset.Search
				s.analysisGroupID = submittedPreset.GroupID
				s.analysisCatLevel = submittedPreset.CatLevel
				s.analysisExclGifts = submittedPreset.ExclGifts
				s.analysisExclStamps = submittedPreset.ExclStamps
				s.analysisFacets = [5]map[string]bool{}
				for lvl := range 5 {
					if len(submittedPreset.Facets[lvl]) > 0 {
						m := make(map[string]bool, len(submittedPreset.Facets[lvl]))
						for _, v := range submittedPreset.Facets[lvl] {
							m[v] = true
						}
						s.analysisFacets[lvl] = m
					}
				}
				s.markPresetUsed(submittedPreset.ID)
			}
			s.stagedPreset = nil
			s.beforePresetQuery = nil
			s.presetWarning = ""
			if memoErr != nil {
				if isAnalysisExpiredError(memoErr) {
					s.analysisExpired = true
				} else {
					s.analysisMemoErr = formatBackendError(s.settings.Locale, memoErr)
				}
			}
			if len(res.Periods) > 0 {
				s.analysisItemPeriod = res.Periods[0].Key
				s.analysisCatSalesPeriod = res.Periods[0].Key
				s.analysisCatQtyPeriod = res.Periods[0].Key
			}
			if !res.Pending {
				s.analysisProgress = 0
				s.analysisProgressText = ""
				if res.Complete {
					s.toast(s.tr("銷售分析完成", "Sales analysis complete"))
				} else {
					s.analysisErr = fmt.Sprintf("%s (%d)", s.tr("部分門店查詢失敗，可點擊「重試失敗」補抓", "Some store queries failed; click Retry failed"), len(res.Issues))
				}
			}
			s.onAnalysisDataReady()
		})
	})
}

func (s *State) retrySalesAnalysis() {
	if s.analysisOpID == "" || s.analysisBusy {
		return
	}
	opID := s.analysisOpID
	s.analysisBusy = true
	s.analysisCancelling = false
	s.analysisErr = ""
	s.analysisMsg = ""
	s.analysisProgress = 0
	s.analysisProgressText = s.tr("重試失敗門店…", "Retrying failed stores…")
	s.runAsync(func() {
		res, err := s.app.RetrySalesAnalysis(desktop.OperationRequest{OperationID: opID})
		s.update(func() {
			s.analysisBusy = false
			s.analysisCancelling = false
			s.analysisProgress = 0
			s.analysisProgressText = ""
			if err != nil {
				if isAnalysisExpiredError(err) {
					s.analysisExpired = true
				}
				s.analysisErr = formatBackendErrorMultiline(s.settings.Locale, err)
				return
			}
			s.analysisResult = &res
			s.analysisOpID = res.OperationID
			s.analysisExpired = false
			// Retry rewrites packed rows for every period, so drop previously
			// hydrated rows and pull fresh ones for the active view.
			s.resetHydrationForOperation(res.OperationID)
			s.analysisItemsErr = ""
			s.analysisRestoredAt = ""
			s.analysisQueriedAt = time.Now().Format(time.RFC3339)
			if res.QueryDurationMS > 0 {
				s.analysisQueryDurMS = res.QueryDurationMS
			}
			s.reloadMemo()
			s.onAnalysisDataReady()
			if res.Complete {
				s.analysisMsg = s.tr("重試完成，所有門店已補抓成功", "Retry complete; all stores succeeded")
			} else {
				s.analysisErr = fmt.Sprintf("%s (%d)", s.tr("仍有部分查詢失敗", "Some queries still failed"), len(res.Issues))
			}
		})
	})
}

func (s *State) cancelSalesAnalysis() {
	opID := s.analysisOpID
	if opID == "" && s.analysisResult != nil {
		opID = s.analysisResult.OperationID
	}
	if opID == "" || s.analysisCancelling {
		return
	}
	s.analysisCancelling = true
	s.analysisProgressText = s.tr("正在取消查詢…", "Cancelling query…")
	s.runAsync(func() {
		err := s.app.CancelSalesAnalysis(desktop.OperationRequest{OperationID: opID})
		s.update(func() {
			s.analysisCancelling = false
			if err != nil {
				s.analysisErr = formatBackendError(s.settings.Locale, err)
				return
			}
			s.analysisBusy = false
			s.analysisProgress = 0
			s.analysisProgressText = ""
			if s.analysisResult != nil && s.analysisResult.Pending {
				cp := *s.analysisResult
				cp.Pending = false
				s.analysisResult = &cp
			}
			s.toast(s.tr("已取消查詢", "Query cancelled"))
		})
	})
}

func (s *State) reopenExpiredQuery() {
	s.analysisExpired = false
	s.analysisErr = ""
	if s.analysisProfileID != "" && len(s.analysisStores) == 0 {
		s.loadAnalysisStores(true)
	}
	s.toast(s.tr("已還原查詢條件，點擊「執行分析」重新載入", "Query restored; click Run analysis to reload"))
}

func (s *State) clearSalesAnalysis() {
	opID := s.analysisOpID
	s.runAsync(func() {
		err := s.app.ClearSalesAnalysis(desktop.OperationRequest{OperationID: opID})
		s.update(func() {
			if err != nil {
				s.analysisErr = formatBackendError(s.settings.Locale, err)
				return
			}
			s.analysisResult = nil
			s.analysisMemo = nil
			s.analysisOpID = ""
			s.analysisSavedAt = ""
			s.clearAnalysisDerived()
			s.analysisRestoredAt = ""
			s.analysisQueriedAt = ""
			s.analysisQueryDurMS = 0
			s.analysisExpired = false
			s.analysisErr = ""
			s.analysisMsg = ""
			s.analysisMemoErr = ""
			s.analysisItemsErr = ""
			s.analysisHydrationFailures = make(map[string]string)
			s.analysisHydratingKeys = make(map[string]bool)
			s.syncHydrationLoading()
			s.analysisProgress = 0
			s.analysisProgressText = ""
			s.analysisPeriodItems = make(map[string][]analysiscore.SalesAnalysisItem)
			s.analysisItemsEpoch++
			s.analysisHydrationGen++
			s.analysisPeriodItemsOp = ""
			s.analysisItemResult = reportexport.UnpackedItemPage{}
			s.analysisGlobalSearch = ""
			s.analysisGlobalSearchApplied = ""
			s.analysisGroupID = ""
			s.analysisFacets = [5]map[string]bool{}
			s.analysisOpenFacet = 0
			s.analysisTab = 0
			s.clearAllTableSearches()
			s.toast(s.tr("已清除報表", "Report cleared"))
		})
	})
}

func (s *State) hasHydrationFailures() bool {
	return len(s.analysisHydrationFailures) > 0
}

func (s *State) syncHydrationErrSummary() {
	if len(s.analysisHydrationFailures) == 0 {
		s.analysisItemsErr = ""
		return
	}
	var keys []string
	for k := range s.analysisHydrationFailures {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	s.analysisItemsErr = fmt.Sprintf(s.tr("%d 個期間的明細未載入", "Details unavailable for %d periods"), len(keys))
}

func (s *State) renderHydrationFailuresBanner(c *ui.Context, p *palette, key string) {
	if !s.hasHydrationFailures() {
		return
	}
	var keys []string
	for k := range s.analysisHydrationFailures {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	ui.Column(c.Key(key)).FillWidth().Padding(10, 14, 10, 12).Gap(6).Radius(10).
		Background(p.bad.background).Border(1, p.bad.dot.Alpha(0.28)).Children(func() {
		ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, iconAlert).Size(16, 16).TextColor(p.bad.ink).Shrink(0)
			ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
				ui.Text(c, fmt.Sprintf(s.tr("%d 個期間的明細未載入", "Details unavailable for %d periods"), len(keys))).
					FontSize(13).Bold().TextColor(p.bad.ink)
				ui.Text(c, s.tr("部分表格與匯出會等明細完整後才能使用；點擊右側按鈕僅重試失敗期間。", "Some tables and exports wait for complete details. Click retry to reload only failed periods.")).
					FontSize(12).TextColor(p.bad.ink)
			})
			if softButton(c.Key(key+"-retry"), p, s.tr("重試失敗明細", "Retry failed details"), iconRefresh, s.analysisItemsLoading || s.analysisBusy || s.exportBusy).Height(28).Clicked() {
				s.retryItemHydration()
			}
		})
		for _, k := range keys {
			lbl := periodLabel(k, s.settings.Locale)
			if per := s.periodByKey(k); per != nil {
				lbl = periodDisplayLabel(*per, s.settings.Locale)
			}
			ui.Text(c, fmt.Sprintf("• %s · %s", lbl, s.analysisHydrationFailures[k])).FontSize(12).TextColor(p.bad.ink)
		}
	})
}

func (s *State) retryItemHydration() {
	if s.analysisItemsLoading || s.analysisBusy || s.exportBusy || s.analysisResult == nil || s.analysisExpired {
		return
	}
	failed := make([]string, 0, len(s.analysisHydrationFailures))
	for k := range s.analysisHydrationFailures {
		failed = append(failed, k)
	}
	sort.Strings(failed)
	if len(failed) == 0 {
		s.hydrateAllPeriods()
		return
	}
	for _, k := range failed {
		delete(s.analysisHydrationFailures, k)
	}
	s.syncHydrationErrSummary()
	s.hydratePeriods(failed)
}

func (s *State) hydrateAllPeriods() {
	if s.analysisResult == nil {
		return
	}
	keys := make([]string, 0, len(s.analysisResult.Periods))
	for _, p := range s.analysisResult.Periods {
		keys = append(keys, p.Key)
	}
	s.hydratePeriods(keys)
}

// hydratePeriods requests packed rows for the given period keys and unpacks
// them into analysisPeriodItems. It is safe to call repeatedly: keys already
// hydrated, failed, or in flight are skipped, and results from an older
// operation are discarded. Results for keys pruned while in flight are dropped.
func (s *State) hydratePeriods(keys []string) {
	if s.analysisResult == nil || s.analysisResult.OperationID == "" || s.analysisExpired {
		return
	}
	opID := s.analysisResult.OperationID
	if s.analysisPeriodItemsOp != opID {
		s.analysisPeriodItems = make(map[string][]analysiscore.SalesAnalysisItem)
		s.analysisHydrationFailures = make(map[string]string)
		s.analysisHydratingKeys = make(map[string]bool)
		s.analysisPeriodItemsOp = opID
		s.analysisItemsEpoch++
		s.analysisHydrationGen++
	}
	if s.analysisHydrationFailures == nil {
		s.analysisHydrationFailures = make(map[string]string)
	}
	if s.analysisHydratingKeys == nil {
		s.analysisHydratingKeys = make(map[string]bool)
	}
	if s.analysisPeriodItems == nil {
		s.analysisPeriodItems = make(map[string][]analysiscore.SalesAnalysisItem)
	}
	want := make(map[string]bool, len(keys))
	for _, k := range keys {
		want[k] = true
	}
	type target struct {
		key       string
		label     string
		itemCount int
		stores    []analysiscore.SalesAnalysisStoreSummary
	}
	var targets []target
	for _, p := range s.analysisResult.Periods {
		if !want[p.Key] {
			continue
		}
		if _, exists := s.analysisPeriodItems[p.Key]; exists {
			continue
		}
		if _, failed := s.analysisHydrationFailures[p.Key]; failed {
			continue
		}
		if s.analysisHydratingKeys[p.Key] {
			continue
		}
		st := p.Stores
		if len(st) == 0 {
			st = s.analysisResult.Stores
		}
		targets = append(targets, target{
			key:       p.Key,
			label:     periodDisplayLabel(p, s.settings.Locale),
			itemCount: p.ItemCount,
			stores:    st,
		})
	}
	if len(targets) == 0 {
		s.syncHydrationLoading()
		return
	}
	for _, tg := range targets {
		s.analysisHydratingKeys[tg.key] = true
	}
	s.syncHydrationLoading()
	locale := s.settings.Locale
	incompleteMsg := s.tr("明細筆數不完整，請重試。", "Returned item details were incomplete. Please retry.")
	gen := s.analysisHydrationGen
	s.runAsync(func() {
		expired := false
		for _, tg := range targets {
			packed, err := s.app.GetSalesAnalysisItems(desktop.SalesAnalysisItemsRequest{
				OperationID: opID,
				PeriodKey:   tg.key,
			})
			if err != nil {
				if isAnalysisExpiredError(err) {
					expired = true
					break
				}
				msg := formatBackendError(locale, err)
				s.update(func() {
					if s.analysisHydrationGen != gen || s.analysisResult == nil || s.analysisResult.OperationID != opID || !s.analysisHydratingKeys[tg.key] {
						return
					}
					delete(s.analysisHydratingKeys, tg.key)
					s.analysisHydrationFailures[tg.key] = msg
					s.syncHydrationErrSummary()
					s.syncHydrationLoading()
				})
				continue
			}
			items := unpackAllPeriodItems(packed, tg.stores)
			if len(items) < tg.itemCount {
				s.update(func() {
					if s.analysisHydrationGen != gen || s.analysisResult == nil || s.analysisResult.OperationID != opID || !s.analysisHydratingKeys[tg.key] {
						return
					}
					delete(s.analysisHydratingKeys, tg.key)
					s.analysisHydrationFailures[tg.key] = incompleteMsg
					s.syncHydrationErrSummary()
					s.syncHydrationLoading()
				})
				continue
			}
			s.update(func() {
				if s.analysisHydrationGen != gen || s.analysisResult == nil || s.analysisResult.OperationID != opID || !s.analysisHydratingKeys[tg.key] {
					return
				}
				delete(s.analysisHydratingKeys, tg.key)
				delete(s.analysisHydrationFailures, tg.key)
				s.analysisPeriodItems[tg.key] = items
				s.analysisItemsEpoch++
				s.rememberArticleNames(items)
				s.syncHydrationErrSummary()
				s.syncHydrationLoading()
				if s.activeAnalysisTabID() == tabProducts && s.effectiveItemPeriodKey() == tg.key {
					s.refreshItemsPage()
				}
			})
		}
		s.update(func() {
			if s.analysisHydrationGen != gen || s.analysisResult == nil || s.analysisResult.OperationID != opID {
				return
			}
			if expired {
				for _, tg := range targets {
					delete(s.analysisHydratingKeys, tg.key)
				}
				s.analysisExpired = true
				s.analysisHydrationFailures = make(map[string]string)
				s.analysisItemsErr = ""
			} else {
				s.syncHydrationErrSummary()
			}
			s.syncHydrationLoading()
		})
	})
}

func (s *State) reloadMemo() {
	if s.analysisResult == nil || s.analysisResult.OperationID == "" || s.analysisExpired {
		return
	}
	s.ensureActiveViewHydrated()
	opID := s.analysisResult.OperationID
	f := s.currentFilterSpec()
	req := desktop.SalesAnalysisReportMemoRequest{
		OperationID:      opID,
		GroupID:          strings.TrimSpace(s.analysisGroupID),
		CategoryLevel:    fmt.Sprintf("category%d", s.analysisCatLevel+1),
		ExcludeZeroGifts: s.analysisExclGifts,
		ExcludeStamps:    s.analysisExclStamps,
		Mode:             "blacklist",
		Facets:           f.facetsMap(),
		Search:           strings.TrimSpace(s.analysisGlobalSearchApplied),
		Uncategorized:    s.tr("未分類", "Uncategorized"),
	}
	s.runAsync(func() {
		m, err := s.app.GetSalesAnalysisReportMemo(req)
		s.update(func() {
			if s.analysisResult == nil || s.analysisResult.OperationID != opID {
				return
			}
			if err != nil {
				if isAnalysisExpiredError(err) {
					s.analysisExpired = true
				} else {
					s.analysisMemoErr = formatBackendError(s.settings.Locale, err)
				}
				return
			}
			s.analysisMemo = &m
			s.analysisMemoErr = ""
		})
	})
}

func (s *State) refreshItemsPage() {
	if s.analysisResult == nil || s.analysisResult.OperationID == "" {
		return
	}
	periodKey := s.effectiveItemPeriodKey()
	// If hydrated in memory, filter + sort + paginate locally with full global filter parity!
	if allItems, ok := s.analysisPeriodItems[periodKey]; ok {
		f := s.currentFilterSpec()
		combined := filterItems(allItems, f)
		storeID := strings.TrimSpace(s.analysisItemStore)
		localSearch := strings.ToLower(strings.TrimSpace(s.analysisItemSearch))
		filtered := make([]analysiscore.SalesAnalysisItem, 0, len(combined))
		for _, it := range combined {
			if storeID != "" && it.StoreID != storeID {
				continue
			}
			if localSearch != "" && !itemMatchesSearch(it, localSearch) {
				continue
			}
			filtered = append(filtered, it)
		}
		sortCol := s.analysisItemSortSt.Column
		desc := s.analysisItemSortSt.Descending
		if sortCol == "" {
			sortCol = "amount"
			desc = true
		}
		sort.SliceStable(filtered, func(i, j int) bool {
			a, b := filtered[i], filtered[j]
			var less bool
			switch sortCol {
			case "store":
				less = a.StoreID < b.StoreID
			case "code":
				less = a.ArticleCode < b.ArticleCode
			case "name":
				less = a.ArticleName < b.ArticleName
			case "tx":
				less = a.TransactionCount < b.TransactionCount
			case "gross":
				less = a.SaleAmount < b.SaleAmount
			case "ret":
				less = a.ReturnAmount < b.ReturnAmount
			case "qty":
				less = a.NetQuantity < b.NetQuantity
			default:
				less = a.NetSalesAmount < b.NetSalesAmount
			}
			if desc {
				return !less
			}
			return less
		})
		total := len(filtered)
		limit := 50
		offset := s.analysisItemPage * limit
		if offset < 0 {
			offset = 0
		}
		if offset > total {
			offset = total
		}
		end := offset + limit
		if end > total {
			end = total
		}
		s.analysisItemResult = reportexport.UnpackedItemPage{
			Total: total, Offset: offset, Limit: limit, Items: filtered[offset:end],
		}
		return
	}

	if s.analysisExpired {
		return
	}
	// Never keep a previous period's rows on screen under a new period label.
	cleared := reportexport.UnpackedItemPage{Offset: s.analysisItemPage * 50, Limit: 50}
	if s.analysisHydratingKeys[periodKey] {
		s.analysisItemResult = cleared
		return
	}
	if _, failed := s.analysisHydrationFailures[periodKey]; failed {
		s.analysisItemResult = cleared
		return
	}
	s.analysisItemResult = cleared
	// The page is produced from hydrated rows; asking for the selected period
	// pulls it through the shared hydration pipeline. Completion refreshes this
	// page when the products tab is showing that period.
	s.hydratePeriods([]string{periodKey})
}

func (s *State) exportSalesText(format string, useFilters, exclGifts, exclStamps bool, rankLimit int) {
	if s.analysisResult == nil || s.exportBusy {
		return
	}
	if s.analysisItemsLoading {
		s.analysisErr = formatBackendError(s.settings.Locale, fmt.Errorf("pdf_loading"))
		return
	}
	if s.hasHydrationFailures() && !s.analysisExpired {
		s.analysisErr = s.tr("部分期間明細載入失敗，請先重試失敗明細再匯出。", "Some period details failed to load. Retry failed details before exporting.")
		return
	}
	leaseID, leaseErr := s.acquireExportLease()
	if leaseErr != nil {
		s.analysisErr = formatBackendError(s.settings.Locale, leaseErr)
		return
	}
	res := s.analysisResult
	memo := s.analysisMemo
	scopeLabel := s.exportScopeLabel(useFilters)
	locale := s.settings.Locale
	s.exportBusy = true
	s.exportLabel = strings.ToUpper(format)
	s.runAsync(func() {
		defer func() {
			s.releaseExportLease(leaseID)
			s.update(func() {
				s.exportBusy = false
				s.exportLabel = ""
			})
		}()
		// Fetch tailored memo when filters or exclusions differ from current memo.
		if !s.analysisExpired && res.OperationID != "" {
			req := desktop.SalesAnalysisReportMemoRequest{
				OperationID:      res.OperationID,
				CategoryLevel:    fmt.Sprintf("category%d", s.analysisCatLevel+1),
				ExcludeZeroGifts: exclGifts,
				ExcludeStamps:    exclStamps,
				Mode:             "blacklist",
				Uncategorized:    s.tr("未分類", "Uncategorized"),
			}
			if useFilters {
				f := s.currentFilterSpec()
				req.GroupID = strings.TrimSpace(s.analysisGroupID)
				req.Facets = f.facetsMap()
				req.Search = strings.TrimSpace(s.analysisGlobalSearchApplied)
			}
			m, err := s.app.GetSalesAnalysisReportMemo(req)
			if err != nil {
				s.update(func() { s.analysisErr = formatBackendError(locale, err) })
				return
			}
			memo = &m
		}
		dir, err := s.chooseExportDirectory(s.tr("選擇匯出資料夾", "Choose export folder"))
		if err != nil || dir == "" {
			return
		}
		opts := reportexport.BriefingOptions{
			ScopeLabel:    scopeLabel,
			MaxItems:      rankLimit,
			MaxCategories: rankLimit,
			Memo:          memo,
		}
		var data []byte
		ext := format
		if format == "json" {
			data, err = reportexport.BuildJSONBriefing(res, opts)
		} else {
			ext = "md"
			data = []byte(reportexport.BuildMarkdownBriefing(res, opts))
		}
		if err != nil {
			s.update(func() { s.analysisErr = formatBackendError(locale, err) })
			return
		}
		filename := fmt.Sprintf("rta-sales-%s-%s.%s", res.From, res.To, ext)
		saved, err := s.app.ExportSalesAnalysisTextToPath(dir, filename, data)
		s.update(func() {
			if err != nil {
				s.analysisErr = formatBackendError(locale, err)
				return
			}
			s.lastExportDir = dir
			s.analysisMsg = s.tr("已匯出：", "Exported: ") + saved
			s.toast(s.tr("匯出完成", "Export complete"))
		})
	})
}

func (s *State) exportSalesExcel(useFilters, exclGifts, exclStamps bool, rankLimit int) {
	if s.analysisResult == nil || s.exportBusy {
		return
	}
	if s.analysisItemsLoading {
		s.analysisErr = formatBackendError(s.settings.Locale, fmt.Errorf("pdf_loading"))
		return
	}
	if s.hasHydrationFailures() && !s.analysisExpired {
		s.analysisErr = s.tr("部分期間明細載入失敗，請先重試失敗明細再匯出。", "Some period details failed to load. Retry failed details before exporting.")
		return
	}
	leaseID, leaseErr := s.acquireExportLease()
	if leaseErr != nil {
		s.analysisErr = formatBackendError(s.settings.Locale, leaseErr)
		return
	}
	res := s.analysisResult
	memo := s.analysisMemo
	locale := s.settings.Locale
	s.exportBusy = true
	s.exportLabel = "Excel"
	s.runAsync(func() {
		defer func() {
			s.releaseExportLease(leaseID)
			s.update(func() {
				s.exportBusy = false
				s.exportLabel = ""
			})
		}()
		if !s.analysisExpired && res.OperationID != "" {
			req := desktop.SalesAnalysisReportMemoRequest{
				OperationID:      res.OperationID,
				CategoryLevel:    fmt.Sprintf("category%d", s.analysisCatLevel+1),
				ExcludeZeroGifts: exclGifts,
				ExcludeStamps:    exclStamps,
				Mode:             "blacklist",
				Uncategorized:    s.tr("未分類", "Uncategorized"),
			}
			if useFilters {
				f := s.currentFilterSpec()
				req.GroupID = strings.TrimSpace(s.analysisGroupID)
				req.Facets = f.facetsMap()
				req.Search = strings.TrimSpace(s.analysisGlobalSearchApplied)
			}
			m, err := s.app.GetSalesAnalysisReportMemo(req)
			if err != nil {
				s.update(func() { s.analysisErr = formatBackendError(locale, err) })
				return
			}
			memo = &m
		}
		dir, err := s.chooseExportDirectory(s.tr("選擇匯出資料夾", "Choose export folder"))
		if err != nil || dir == "" {
			return
		}
		filename := fmt.Sprintf("rta-sales-%s-%s.xlsx", res.From, res.To)
		wbReq := reportexport.BuildAnalysisWorkbookRequest(filename, res, memo)
		saved, err := s.app.WriteSalesAnalysisWorkbookToPath(dir, wbReq)
		s.update(func() {
			if err != nil {
				s.analysisErr = formatBackendError(locale, err)
				return
			}
			s.lastExportDir = dir
			s.analysisMsg = s.tr("已匯出 Excel：", "Exported Excel: ") + saved
			s.toast(s.tr("Excel 匯出完成", "Excel exported"))
		})
	})
}

func (s *State) exportScopeLabel(useFilters bool) string {
	if !useFilters || !s.hasActiveGlobalFilters() {
		return s.tr("全部資料", "All data")
	}
	var parts []string
	if q := strings.TrimSpace(s.analysisGlobalSearchApplied); q != "" {
		parts = append(parts, fmt.Sprintf("%s=%s", s.tr("搜尋", "Search"), q))
	}
	if gid := strings.TrimSpace(s.analysisGroupID); gid != "" {
		parts = append(parts, fmt.Sprintf("%s=%s", s.tr("群組", "Group"), gid))
	}
	for lvl := range 5 {
		if len(s.analysisFacets[lvl]) > 0 {
			parts = append(parts, fmt.Sprintf("L%d(%d)", lvl+1, len(s.analysisFacets[lvl])))
		}
	}
	return strings.Join(parts, ", ")
}

func (s *State) refreshHistory() {
	s.runAsync(func() {
		history, err := s.app.ListReportHistory()
		s.update(func() {
			if err != nil {
				s.analysisHistoryErr = formatBackendError(s.settings.Locale, err)
				return
			}
			s.analysisHistory = history
			s.analysisHistoryErr = ""
		})
	})
}

func (s *State) saveCurrentToHistory() {
	if s.analysisResult == nil || !s.analysisResult.Complete {
		s.analysisHistoryErr = s.tr("只能儲存完整查詢的報表", "Only complete reports can be saved to history")
		return
	}
	if len(s.analysisHistory) >= 20 {
		s.analysisHistoryErr = s.tr("已達 20 份上限，請先刪除舊報表", "Limit of 20 reports reached; delete an old report first")
		return
	}
	res := s.analysisResult
	accName := s.analysisProfileID
	for _, prof := range s.profiles {
		if prof.ID == s.analysisProfileID && prof.DisplayName != "" {
			accName = prof.DisplayName
			break
		}
	}
	if accName == "" {
		accName = s.tr("本機報表", "Local report")
	}
	storeIDs := make([]string, 0, len(res.Stores))
	for _, st := range res.Stores {
		storeIDs = append(storeIDs, st.BusinessID)
	}
	sort.Strings(storeIDs)
	scopeLabel := fmt.Sprintf("%s · %d %s", accName, len(res.Stores), s.tr("間門店", "stores"))
	rec := desktop.HistoryReport{
		Version:    1,
		ID:         randomUUIDv4(),
		SavedAt:    time.Now().Format(time.RFC3339),
		Name:       fmt.Sprintf("%s (%s ~ %s)", accName, res.From, res.To),
		From:       res.From,
		To:         res.To,
		Scope:      strings.Join(storeIDs, ","),
		ScopeLabel: scopeLabel,
		Complete:   true,
		Totals:     res.Totals,
		Stores:     res.Stores,
	}
	s.runAsync(func() {
		err := s.app.SaveReportHistory(rec)
		history, _ := s.app.ListReportHistory()
		s.update(func() {
			if err != nil {
				s.analysisHistoryErr = formatBackendError(s.settings.Locale, err)
				return
			}
			s.analysisHistory = history
			s.analysisHistoryErr = ""
			s.analysisHistoryMsg = s.tr("已儲存至歷史紀錄", "Saved to history")
			s.toast(s.tr("已儲存至歷史紀錄", "Saved to history"))
		})
	})
}

func (s *State) restoreHistoryReport(h desktop.HistoryReport) {
	s.analysisResult = &desktop.SalesAnalysisResult{
		OperationID:      "",
		From:             h.From,
		To:               h.To,
		Complete:         h.Complete,
		SelectedStores:   len(h.Stores),
		SuccessfulStores: len(h.Stores),
		Totals:           h.Totals,
		Stores:           h.Stores,
		Periods: []analysiscore.SalesAnalysisPeriodResult{
			{
				Key:              "current",
				Label:            periodLabel("current", s.settings.Locale),
				From:             h.From,
				To:               h.To,
				Complete:         h.Complete,
				SuccessfulStores: len(h.Stores),
				Totals:           h.Totals,
				Stores:           h.Stores,
			},
		},
	}
	s.analysisMemo = nil
	s.analysisOpID = ""
	s.analysisSavedAt = h.SavedAt
	s.analysisRestoredAt = h.SavedAt
	s.analysisQueriedAt = ""
	s.analysisQueryDurMS = 0
	s.analysisExpired = true
	s.clearAnalysisDerived()
	s.analysisPeriodItems = make(map[string][]analysiscore.SalesAnalysisItem)
	s.analysisItemsEpoch++
	s.analysisHydrationGen++
	s.analysisHydrationFailures = make(map[string]string)
	s.analysisHydratingKeys = make(map[string]bool)
	s.syncHydrationLoading()
	s.analysisItemsErr = ""
	s.analysisItemResult = reportexport.UnpackedItemPage{}
	s.analysisTab = 0
	s.clearAllTableSearches()
	s.analysisMsg = s.tr("已載入歷史摘要（僅含門店與整體彙總）", "Loaded history summary (totals & stores only)")
}

func (s *State) deleteHistory(id string) {
	s.runAsync(func() {
		err := s.app.DeleteReportHistory(id)
		history, lErr := s.app.ListReportHistory()
		s.update(func() {
			s.analysisHistoryDelID = ""
			if err != nil {
				s.analysisHistoryErr = formatBackendError(s.settings.Locale, err)
				return
			}
			if lErr != nil {
				s.analysisHistoryErr = formatBackendError(s.settings.Locale, lErr)
			} else {
				s.analysisHistory = history
				s.analysisHistoryErr = ""
				s.analysisHistoryMsg = s.tr("已刪除歷史紀錄", "Deleted history report")
			}
		})
	})
}

func randomUUIDv4() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		now := uint64(time.Now().UnixNano())
		return fmt.Sprintf("%08x-%04x-4%03x-a%03x-%012x",
			uint32(now>>32), uint16(now>>16), uint16(now&0x0fff), uint16((now>>8)&0x0fff), now&0xffffffffffff)
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x",
		b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

var _ = math.Abs
