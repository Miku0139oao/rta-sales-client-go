package nativeui

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Miku0139oao/rta-sales-client-go/desktop"
	"github.com/egoist/mygo/ui"
)

// categoryLevelNames are the human names of the five category levels.
func categoryLevelNames(locale string) []string {
	if locale == "en" {
		return []string{"Department", "Category", "Subcategory", "Segment", "Subsegment"}
	}
	return []string{"大類", "中類", "小類", "細類", "次細類"}
}

func categoryLevelWidth(locale string) float32 {
	if locale == "en" {
		return 104
	}
	return 76
}

func categoryLevelName(locale string, level int) string {
	names := categoryLevelNames(locale)
	if level < 0 || level >= len(names) {
		return ""
	}
	return names[level]
}

// formatHumanRange turns two ISO dates into the way people say a period:
// a whole month by its name, otherwise days without repeating month or year.
func formatHumanRange(locale, from, to string) string {
	f, okF := parseISODateUTC(from)
	t, okT := parseISODateUTC(to)
	if !okF || !okT {
		return fmt.Sprintf("%s – %s", from, to)
	}
	sameYear := f.Year() == t.Year()
	sameMonth := sameYear && f.Month() == t.Month()
	wholeMonth := sameMonth && f.Day() == 1 && t.AddDate(0, 0, 1).Day() == 1
	if locale == "en" {
		switch {
		case wholeMonth:
			return f.Format("January 2006")
		case f.Equal(t):
			return f.Format("Jan 2, 2006")
		case sameMonth:
			return f.Format("Jan 2") + " – " + t.Format("2, 2006")
		case sameYear:
			return f.Format("Jan 2") + " – " + t.Format("Jan 2, 2006")
		}
		return f.Format("Jan 2, 2006") + " – " + t.Format("Jan 2, 2006")
	}
	switch {
	case wholeMonth:
		return f.Format("2006年1月")
	case f.Equal(t):
		return f.Format("2006年1月2日")
	case sameMonth:
		return f.Format("2006年1月2日") + " – " + t.Format("2日")
	case sameYear:
		return f.Format("2006年1月2日") + " – " + t.Format("1月2日")
	}
	return f.Format("2006年1月2日") + " – " + t.Format("2006年1月2日")
}

// comparisonHint says which periods the query will be compared with.
func (s *State) comparisonHint() string {
	periods, ok := buildPeriodRequests(s.analysisMode, s.analysisMonth, s.analysisFrom, s.analysisTo, s.settings.Locale, time.Now())
	if !ok {
		return ""
	}
	var prev, year string
	for _, per := range periods {
		switch per.Key {
		case "previous":
			prev = formatHumanRange(s.settings.Locale, per.From, per.To)
		case "yearAgo":
			year = formatHumanRange(s.settings.Locale, per.From, per.To)
		}
	}
	return fmt.Sprintf(s.tr("會自動和上期（%s）、去年同期（%s）比較。", "Compared automatically with the previous period (%s) and a year ago (%s)."), prev, year)
}

// analysisBlockedReason explains, in plain words, why the run button is off.
func (s *State) analysisBlockedReason() string {
	switch {
	case s.canRunAnalysis() || s.analysisBusy:
		return ""
	case len(eligibleAnalysisProfiles(s.profiles)) == 0 || s.analysisProfileID == "":
		return s.tr("請先選擇帳號。", "Choose an account first.")
	case s.analysisStoresLoading:
		return s.tr("正在載入門店清單，稍等一下就能查詢。", "Loading stores. You can run in a moment.")
	case s.queryValidationError() != "":
		return s.queryValidationError()
	case len(s.analysisSelected) == 0:
		return s.tr("請至少選一間門店。", "Choose at least one store.")
	}
	return ""
}

func (s *State) renderAnalysisPage(c *ui.Context, p *palette) {
	if s.analysisResult == nil {
		s.renderAnalysisSetup(c, p)
		return
	}
	s.renderAnalysisReport(c, p)
}

// ---------------- Setup: no report yet ----------------

func (s *State) renderAnalysisSetup(c *ui.Context, p *palette) {
	ui.Scroll(c.Key("analysis-setup")).Fill().Padding(36, 28, 36, 28).Children(func() {
		ui.Column(c).FillWidth().AlignItems(ui.Center).Children(func() {
			ui.Column(c).MaxWidth(600).FillWidth().Gap(18).Children(func() {
				if s.analysisBusy || s.workflowRunning {
					s.renderAnalysisRunning(c, p)
					return
				}
				if len(eligibleAnalysisProfiles(s.profiles)) == 0 {
					s.renderAnalysisNoAccount(c, p)
					return
				}

				ui.Column(c).FillWidth().Gap(4).Children(func() {
					ui.Text(c, s.tr("想看哪段期間的銷售？", "Which sales do you want to see?")).FontSize(22).Bold().TextColor(p.ink).Role(ui.RoleHeading)
					ui.Text(c, s.tr("選好門店和期間，就會整理成一份報表。", "Pick stores and a period to get a report.")).FontSize(14).TextColor(p.body)
				})

				if s.analysisErr != "" {
					s.errorNoticeWithDetails(c, p, "analysis-main-err", s.analysisErr)
				}
				s.renderAnalysisMessage(c, p)
				s.renderDirtyNotice(c, p)

				surfaceCard(c, p).FillWidth().Padding(22, 24, 22, 24).Gap(18).Children(func() {
					s.setupField(c, p, s.tr("帳號", "Account"), func() { s.renderAccountSelect(c, 0) })
					s.setupField(c, p, s.tr("門店", "Stores"), func() {
						if fieldButton(c.Key("setup-stores"), p, s.storeButtonLabel(), iconStore, iconChevronRight, false).FillWidth().Clicked() {
							s.openStorePicker()
						}
						s.renderStoresProblem(c, p)
					})
					s.setupField(c, p, s.tr("期間", "Period"), func() {
						s.renderPeriodMode(c, p)
						ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Wrap().Children(func() { s.renderPeriodInputs(c, p) })
						if hint := s.comparisonHint(); hint != "" {
							ui.Text(c, hint).FontSize(12.5).TextColor(p.muted)
						}
					})
					ui.Column(c).FillWidth().Gap(8).Children(func() {
						if primaryButton(c.Key("setup-run"), p, s.tr("執行分析", "Run analysis"), nil, !s.canRunAnalysis()).FillWidth().Height(44).Radius(12).Clicked() {
							s.runSalesAnalysis()
						}
						if reason := s.analysisBlockedReason(); reason != "" {
							ui.Text(c, reason).FontSize(13).TextColor(p.warn.ink)
						}
					})
				})

				s.renderPresetShortcuts(c, p)
				ui.Row(c).FillWidth().Gap(4).AlignItems(ui.Center).Children(func() {
					if ghostButton(c.Key("setup-presets"), p, s.tr("常用查詢", "Saved queries"), iconBookmark, false).Height(36).Clicked() {
						s.openPresetsModal()
					}
					if ghostButton(c.Key("setup-history"), p, s.tr("看以前的報表", "Past reports"), iconClock, false).Height(36).Clicked() {
						s.openHistoryDialog()
					}
				})
			})
		})
	})
}

func (s *State) setupField(c *ui.Context, p *palette, label string, content func()) {
	ui.Column(c).FillWidth().Gap(8).Children(func() {
		ui.Text(c, label).FontSize(14).FontWeight(600).TextColor(p.ink)
		content()
	})
}

func (s *State) renderAnalysisNoAccount(c *ui.Context, p *palette) {
	surfaceCard(c, p).FillWidth().Padding(44, 28, 44, 28).Center().Gap(10).Children(func() {
		if s.profilesLoading {
			ui.Spinner(c)
			ui.Text(c, s.tr("正在載入帳號…", "Loading accounts…")).FontSize(14).TextColor(p.muted)
			return
		}
		title := s.tr("先加入一個 RTA 帳號", "Add an RTA account first")
		body := s.tr("加入後就能查詢這個帳號底下所有門店的銷售。", "Then you can query sales for every store it can access.")
		if len(s.profiles) > 0 {
			title = s.tr("沒有已啟用的帳號", "No account is turned on")
			body = s.tr("到帳號管理啟用一個帳號，就可以開始查詢。", "Turn one on in Accounts to start.")
		}
		ui.Icon(c, iconAccounts).Size(30, 30).TextColor(p.muted).Margin(0, 0, 4, 0)
		ui.Text(c, title).FontSize(18).Bold().TextColor(p.ink).Role(ui.RoleHeading)
		ui.Text(c, body).FontSize(14).TextColor(p.body).TextAlign(ui.Center)
		if primaryButton(c.Key("setup-accounts"), p, s.tr("前往帳號管理", "Open Accounts"), nil, false).Height(40).Margin(8, 0, 0, 0).Clicked() {
			s.navigateTo(pageAccounts)
		}
	})
}

func (s *State) renderAnalysisRunning(c *ui.Context, p *palette) {
	surfaceCard(c, p).FillWidth().Padding(32, 28, 28, 28).Gap(14).Children(func() {
		ui.Text(c, s.tr("正在整理報表", "Preparing your report")).FontSize(18).Bold().TextColor(p.ink).Role(ui.RoleHeading)
		s.renderAnalysisProgress(c, p)
		ui.Row(c).FillWidth().Justify(ui.End).Children(func() { s.renderCancelButton(c, p) })
	})
}

func (s *State) renderAnalysisProgress(c *ui.Context, p *palette) {
	text := s.analysisProgressText
	if text == "" && s.analysisResult != nil && s.analysisResult.Pending {
		text = s.tr("正在補上比較期間的資料…", "Adding the comparison periods…")
	}
	ui.Column(c).FillWidth().Gap(6).Children(func() {
		ui.Progress(c, s.analysisProgress).FillWidth()
		ui.Row(c).FillWidth().Gap(12).Children(func() {
			ui.Text(c, text).FontSize(13).TextColor(p.body).Grow(1).MinWidth(0).SingleLine()
			ui.Text(c, fmt.Sprintf("%.0f%%", s.analysisProgress*100)).FontSize(13).FontWeight(600).TextColor(p.ink).NoWrap().FontFeatures("tnum")
		})
	})
}

func (s *State) renderCancelButton(c *ui.Context, p *palette) {
	label := s.tr("取消", "Cancel")
	if s.analysisCancelling {
		label = s.tr("取消中…", "Cancelling…")
	}
	if softButton(c.Key("analysis-cancel"), p, label, iconStop, s.analysisCancelling || (!s.workflowRunning && s.analysisOpID == "")).Height(36).Clicked() {
		if s.workflowRunning {
			s.cancelPresetWorkflow()
		} else {
			s.cancelSalesAnalysis()
		}
	}
}

// ---------------- Query fields shared by setup and the report panel ----------------

func (s *State) renderAccountSelect(c *ui.Context, width float32) {
	eligible := eligibleAnalysisProfiles(s.profiles)
	labels := make([]string, 0, len(eligible))
	ids := make([]string, 0, len(eligible))
	selected := ""
	for _, prof := range eligible {
		label := prof.DisplayName
		if label == "" {
			label = prof.ID
		}
		for _, existing := range labels {
			if existing == label {
				label = fmt.Sprintf("%s (%s)", label, shortID(prof.ID))
				break
			}
		}
		labels = append(labels, label)
		ids = append(ids, prof.ID)
		if prof.ID == s.analysisProfileID {
			selected = label
		}
	}
	if len(labels) == 0 {
		labels = []string{s.tr("沒有已啟用的帳號", "No enabled accounts")}
		ids = []string{""}
	}
	if selected == "" {
		selected = labels[0]
		s.analysisProfileID = ids[0]
	}
	sel := ui.Select(c.Key("analysis-profile"), &selected, labels).Height(40).Disabled(s.analysisBusy || len(eligible) == 0)
	if width > 0 {
		sel.Width(width)
	} else {
		sel.FillWidth()
	}
	if !sel.Changed() {
		return
	}
	for i, label := range labels {
		if label == selected && ids[i] != s.analysisProfileID {
			s.analysisProfileID = ids[i]
			s.analysisStores = nil
			s.analysisStoresErr = ""
			s.analysisSelected = make(map[string]bool)
			s.persistAnalysisQueryContext()
			s.loadAnalysisStores(false)
			return
		}
	}
}

func (s *State) renderStoresProblem(c *ui.Context, p *palette) {
	if s.analysisStoresErr == "" {
		return
	}
	ui.Row(c.Key("stores-problem")).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
		ui.Text(c, s.tr("門店載入失敗：", "Could not load stores: ")+s.analysisStoresErr).FontSize(13).TextColor(p.bad.ink).Grow(1).MinWidth(0)
		if softButton(c.Key("stores-retry"), p, s.tr("重試", "Retry"), iconRefresh, s.analysisStoresLoading).Clicked() {
			s.loadAnalysisStores(true)
		}
	})
}

func (s *State) renderPeriodMode(c *ui.Context, p *palette) {
	mode := s.analysisMode
	if segmentedControl(c, p, "analysis-mode", s.tr("查詢方式", "Period type"), &mode, []string{
		s.tr("整個月", "Month"),
		s.tr("自訂日期", "Dates"),
		s.tr("對齊星期", "Weekdays"),
	}, 92) {
		s.setPeriodMode(mode)
	}
}

func (s *State) renderPeriodInputs(c *ui.Context, p *palette) {
	if s.analysisMode == analysisModeMonth {
		s.renderMonthPicker(c, p)
		return
	}
	s.renderDateField(c, "analysis-from", s.tr("開始日期", "Start date"), &s.analysisFrom)
	ui.Text(c, s.tr("到", "to")).FontSize(13).TextColor(p.muted)
	s.renderDateField(c, "analysis-to", s.tr("結束日期", "End date"), &s.analysisTo)
	for _, days := range []int{7, 30} {
		label := fmt.Sprintf(s.tr("最近 %d 天", "Last %d days"), days)
		end := time.Now().AddDate(0, 0, -1)
		from, to := end.AddDate(0, 0, 1-days).Format("2006-01-02"), end.Format("2006-01-02")
		if choiceChip(c.Key(fmt.Sprintf("quick-%d", days)), p, label, s.analysisFrom == from && s.analysisTo == to, s.analysisBusy).Height(32).Clicked() {
			s.analysisFrom, s.analysisTo = from, to
			s.persistAnalysisQueryContext()
		}
	}
}

func (s *State) renderDateField(c *ui.Context, key, label string, value *string) {
	date, ok := parseISODateUTC(*value)
	if !ok {
		now := time.Now()
		date = time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
		*value = date.Format("2006-01-02")
	}
	if ui.DateInput(c.Key(key), &date).Label(label).Width(138).Height(40).Disabled(s.analysisBusy).Changed() {
		*value = date.Format("2006-01-02")
		s.persistAnalysisQueryContext()
	}
}

func (s *State) setAnalysisMonth(year int, month time.Month) {
	s.analysisMonth = fmt.Sprintf("%04d-%02d", year, int(month))
	s.persistAnalysisQueryContext()
}

// renderMonthPicker steps one month at a time, or opens a year of months.
func (s *State) renderMonthPicker(c *ui.Context, p *palette) {
	now := time.Now()
	current, err := time.Parse("2006-01", s.analysisMonth)
	if err != nil {
		current = time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
		s.analysisMonth = current.Format("2006-01")
	}
	isFuture := func(y int, m time.Month) bool { return y > now.Year() || (y == now.Year() && m > now.Month()) }
	step := func(delta int) {
		next := current.AddDate(0, delta, 0)
		s.setAnalysisMonth(next.Year(), next.Month())
	}
	next := current.AddDate(0, 1, 0)

	ui.Row(c.Key("month-picker")).Gap(4).AlignItems(ui.Center).Shrink(0).Children(func() {
		if iconActionButton(c.Key("month-prev"), p, s.tr("上個月", "Previous month"), iconChevronLeft, s.analysisBusy).Size(40, 40).Clicked() {
			step(-1)
		}
		label := current.Format("2006年1月")
		if s.settings.Locale == "en" {
			label = current.Format("January 2006")
		}
		btn := fieldButton(c.Key("month-open"), p, label, nil, iconChevronDown, s.analysisBusy).Width(168)
		if btn.Clicked() {
			s.monthPickerOpen = !s.monthPickerOpen
			s.monthPickerYear = current.Year()
		}
		if s.monthPickerOpen {
			pop := ui.Popover(c.Key("month-pop"), btn, &s.monthPickerOpen, func() {
				ui.Column(c).Width(264).Gap(10).Padding(6).Children(func() {
					ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
						if iconActionButton(c.Key("year-prev"), p, s.tr("前一年", "Previous year"), iconChevronLeft, false).Clicked() {
							s.monthPickerYear--
						}
						ui.Text(c, strconv.Itoa(s.monthPickerYear)).FontSize(15).Bold().TextColor(p.ink).Grow(1).TextAlign(ui.Center).FontFeatures("tnum")
						if iconActionButton(c.Key("year-next"), p, s.tr("後一年", "Next year"), iconChevronRight, s.monthPickerYear >= now.Year()).Clicked() {
							s.monthPickerYear++
						}
					})
					for row := range 3 {
						ui.Row(c).FillWidth().Gap(6).Children(func() {
							for col := range 4 {
								m := time.Month(row*4 + col + 1)
								name := fmt.Sprintf("%d月", int(m))
								if s.settings.Locale == "en" {
									name = m.String()[:3]
								}
								chosen := s.monthPickerYear == current.Year() && m == current.Month()
								if choiceChip(c.Key("month-"+strconv.Itoa(int(m))), p, name, chosen, isFuture(s.monthPickerYear, m)).Size(58.5, 36).Clicked() {
									s.setAnalysisMonth(s.monthPickerYear, m)
									s.monthPickerOpen = false
								}
							}
						})
					}
				})
			})
			pop.Background(p.overlay)
			if pop.Dismissed() {
				s.monthPickerOpen = false
			}
		}
		if iconActionButton(c.Key("month-next"), p, s.tr("下個月", "Next month"), iconChevronRight, s.analysisBusy || isFuture(next.Year(), next.Month())).Size(40, 40).Clicked() {
			step(1)
		}
	})
}

func (s *State) openPresetsModal() {
	s.presetErr = ""
	s.presetNotice = ""
	s.presetAction = ""
	s.presetsModalOpen = true
}

func (s *State) renderPresetShortcuts(c *ui.Context, p *palette) {
	pinned, recent := presetShortcuts(s.analysisPresets)
	if len(pinned)+len(recent) == 0 {
		return
	}
	ui.Row(c.Key("preset-shortcuts")).FillWidth().Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
		ui.Text(c, s.tr("快速套用", "Quick apply")).FontSize(13).TextColor(p.muted)
		for _, pr := range pinned {
			if softButton(c.Key("pin-pr-"+pr.ID), p, pr.Name, iconStarFilled, s.analysisBusy).Height(32).Clicked() {
				s.applyPreset(pr, false)
			}
		}
		for _, pr := range recent {
			if softButton(c.Key("rec-pr-"+pr.ID), p, pr.Name, nil, s.analysisBusy).Height(32).Clicked() {
				s.applyPreset(pr, false)
			}
		}
	})
}

func (s *State) renderDirtyNotice(c *ui.Context, p *palette) {
	if !s.isQueryDirty() {
		return
	}
	message := s.tr("條件已經改了，下面還是舊的報表。按「重新執行」更新。", "You changed the query; the report below is still the old one. Press Re-run to update it.")
	button := s.tr("還原查詢", "Restore query")
	if s.stagedPreset != nil {
		message = fmt.Sprintf(s.tr("已套用常用查詢「%s」，按「重新執行」就會更新報表。", "Saved query \"%s\" is ready. Press Re-run to update the report."), s.stagedPreset.Name)
		if s.analysisResult == nil {
			message = fmt.Sprintf(s.tr("已套用常用查詢「%s」，按「執行分析」開始。", "Saved query \"%s\" is ready. Press Run analysis to start."), s.stagedPreset.Name)
			button = s.tr("不使用", "Discard")
		}
	}
	if s.presetWarning != "" {
		message += " " + s.presetWarning
	}
	s.actionNotice(c, p, "restore-query", p.info, iconInfo, message, button, s.analysisBusy || s.exportBusy || s.workflowRunning, s.restoreQuery)
}

// actionNotice is a one-line notice with a single button at its end.
func (s *State) actionNotice(c *ui.Context, p *palette, key string, colors tone, icon *ui.SVG, message, button string, disabled bool, run func()) {
	ui.Row(c.Key(key+"-notice")).FillWidth().Padding(8, 8, 8, 14).Gap(10).Radius(10).AlignItems(ui.Center).
		Background(colors.background).Children(func() {
		ui.Icon(c, icon).Size(16, 16).TextColor(colors.ink).Shrink(0)
		ui.Text(c, message).FontSize(13).TextColor(colors.ink).Grow(1).MinWidth(0)
		if softButton(c.Key(key), p, button, nil, disabled).Height(30).Clicked() {
			run()
		}
	})
}

// ---------------- Report ----------------

func (s *State) renderAnalysisReport(c *ui.Context, p *palette) {
	tabs := s.activeAnalysisTabs()
	if s.analysisTab >= len(tabs) {
		s.analysisTab = 0
	}
	busy := s.analysisBusy || s.analysisResult.Pending || s.workflowRunning

	ui.Column(c).Fill().Padding(16, 24, 16, 24).Gap(10).Children(func() {
		s.renderReportHeader(c, p, busy)
		if !busy && (s.analysisQueryOpen || s.isQueryDirty()) {
			s.renderQueryPanel(c, p)
		}
		if busy {
			s.renderAnalysisProgress(c, p)
		}
		if s.analysisErr != "" {
			s.errorNoticeWithDetails(c, p, "analysis-main-err", s.analysisErr)
		}
		if s.analysisExpired {
			s.actionNotice(c, p, "reopen-expired", p.warn, iconAlert,
				s.tr("這份報表只剩摘要，要看商品明細請重新查詢。", "Only the summary of this report is left. Query again to see product details."),
				s.tr("重新查詢", "Query again"), s.analysisBusy, s.reopenExpiredQuery)
		}
		s.renderAnalysisMessage(c, p)
		if s.analysisRestoredAt != "" && !s.analysisResult.Pending {
			s.actionNotice(c, p, "restored-dismiss", p.info, iconClock,
				fmt.Sprintf(s.tr("已還原先前儲存的報表（%s）。", "Restored saved report from %s."), formatSavedTime(s.analysisRestoredAt, s.settings.Locale)),
				s.tr("關閉", "Dismiss"), false, func() { s.analysisRestoredAt = "" })
		}

		labels := make([]string, len(tabs))
		for i, tab := range tabs {
			labels[i] = tab.label
		}
		if underlineTabs(c, p, "analysis-tabs", s.tr("報表內容", "Report views"), &s.analysisTab, labels) {
			s.analysisOpenFacet = 0
			s.ensureActiveViewHydrated()
			switch tabs[s.analysisTab].id {
			case tabHistory:
				s.refreshHistory()
			case tabProducts:
				s.refreshItemsPage()
			}
		}
		active := tabs[s.analysisTab].id
		if active != tabHistory {
			s.renderGlobalFilterBar(c, p)
			s.renderTableActionNotices(c, p, active)
		}

		ui.Column(c).Grow(1).MinHeight(0).FillWidth().Gap(8).Children(func() {
			if active == tabHistory {
				s.renderAnalysisHistoryTab(c, p)
				return
			}
			if !s.analysisExpired && s.hasHydrationFailures() {
				s.renderHydrationFailuresBanner(c, p, "analysis-items-fail")
			} else if s.analysisItemsErr != "" && !s.analysisExpired {
				noticeBannerTone(c, p, p.warn, iconAlert, s.tr("有些商品明細沒有載入：", "Some product details did not load: ")+s.analysisItemsErr)
			}
			switch active {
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

func (s *State) renderReportHeader(c *ui.Context, p *palette, busy bool) {
	res := s.analysisResult
	status, dot, ink := "", p.good.dot, p.good.ink
	switch {
	case s.analysisExpired || s.hasHydrationFailures():
		status, dot, ink = s.tr("明細不完整", "Details incomplete"), p.warn.dot, p.warn.ink
	case res.Pending:
		status, dot, ink = s.tr("補上比較資料中", "Adding comparisons"), p.info.dot, p.info.ink
	case !res.Complete:
		status, dot, ink = s.tr("部分門店沒有資料", "Some stores are missing"), p.warn.dot, p.warn.ink
	}

	ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
			ui.Text(c, formatHumanRange(s.settings.Locale, res.From, res.To)).FontSize(20).Bold().TextColor(p.ink).SingleLine().Role(ui.RoleHeading)
			ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
				ui.Text(c, fmt.Sprintf(s.tr("%s · %d 間門店", "%s · %d stores"), s.currentAccountDisplayName(), res.SelectedStores)).FontSize(13).TextColor(p.muted).SingleLine()
				if status != "" {
					inlineStatusDot(c, dot, ink, status)
				}
			})
		})

		if busy {
			s.renderCancelButton(c, p)
		} else {
			if !res.Complete {
				if softButton(c.Key("retry-failed"), p, s.tr("重試失敗的門店", "Retry failed stores"), iconRefresh, s.analysisExpired).Height(36).Clicked() {
					s.retrySalesAnalysis()
				}
			}
			if softButton(c.Key("edit-query"), p, s.tr("更改查詢", "Change query"), iconEdit, false).Height(36).Clicked() {
				s.analysisQueryOpen = !s.analysisQueryOpen
			}
		}
		exportLabel := s.tr("匯出", "Export")
		if s.exportBusy || s.tableActionBusy {
			exportLabel = s.tr("匯出中…", "Exporting…")
		}
		export := primaryButton(c.Key("export-menu"), p, exportLabel, iconDownload, s.analysisBusy || s.exportBusy || s.tableActionBusy).Height(36)
		attachMenu(p, export, s.buildExportMenu)
		attachMenu(p, iconActionButton(c.Key("report-more"), p, s.tr("更多", "More"), iconMore, false).Size(36, 36), s.buildReportMenu)
	})

	if s.analysisSummaryOpen {
		s.renderReportDetails(c, p)
	}
}

// attachMenu opens a themed menu under the end of a header button.
func attachMenu(p *palette, button ui.Element, build func(m *ui.Menu)) {
	button.PopoverMenuButton(build, ui.PopoverMenuButtonOptions{
		At: ui.AnchorBottomEnd, Self: ui.AnchorTopEnd,
		Panel: func(panel ui.Element) { panel.Radius(12).Background(p.overlay) },
	})
}

func (s *State) buildExportMenu(m *ui.Menu) {
	scoped := s.hasActiveGlobalFilters()
	limit := normalizeRankingLimit(s.settings.RankingLimit)
	if m.Item(s.tr("PDF 報表", "PDF report")).Chosen() {
		s.exportQuickPDF(scoped, s.analysisExclGifts, s.analysisExclStamps, limit)
	}
	if m.Item(s.tr("Excel 活頁簿", "Excel workbook")).Chosen() {
		s.exportSalesExcel(scoped, s.analysisExclGifts, s.analysisExclStamps, limit)
	}
	if m.Item(s.tr("給 AI 讀的摘要", "Summary for AI")).Trailing("Markdown").Chosen() {
		s.exportSalesText("md", scoped, s.analysisExclGifts, s.analysisExclStamps, limit)
	}
	if m.Item(s.tr("原始資料", "Raw data")).Trailing("JSON").Chosen() {
		s.exportSalesText("json", scoped, s.analysisExclGifts, s.analysisExclStamps, limit)
	}
	if m.Item(s.tr("分店、分組匯出…", "Export by store or group…")).Chosen() {
		s.openExportOptionsDialog()
	}

	view := s.activeAnalysisTabID()
	if view == tabHistory {
		return
	}
	ready := s.activeViewItemsReady()
	if view == tabProducts {
		// This table has a line per store and product, so it is only built
		// once it is asked for, and not kept.
		disabled := !ready || s.analysisItemResult.Total == 0
		m.Separator()
		if m.Item(s.tr("只匯出這一頁（Excel）", "This page only (Excel)")).Disabled(disabled).Chosen() {
			s.exportViewTablesExcel(view, s.buildViewTables(view))
		}
		if m.Item(s.tr("複製這一頁的表格", "Copy this page's table")).Disabled(disabled).Chosen() {
			s.copyTableTSV(s.buildViewTables(view)[0])
		}
		return
	}
	tables := s.viewTablesFor(view)
	if len(tables) == 0 {
		return
	}
	anyRows := false
	for _, t := range tables {
		anyRows = anyRows || len(t.Rows) > 0
	}
	m.Separator()
	if m.Item(s.tr("只匯出這一頁（Excel）", "This page only (Excel)")).Disabled(!ready || !anyRows).Chosen() {
		s.exportViewTablesExcel(view, tables)
	}
	if len(tables) == 1 {
		if m.Item(s.tr("複製這一頁的表格", "Copy this page's table")).Disabled(!ready || !anyRows).Chosen() {
			s.copyTableTSV(tables[0])
		}
		return
	}
	m.Submenu(s.tr("複製表格", "Copy table"), func(sub *ui.Menu) {
		for _, t := range tables {
			if sub.Item(t.Name).ID(t.ID).Disabled(!ready || len(t.Rows) == 0).Chosen() {
				s.copyTableTSV(t)
			}
		}
	})
}

func (s *State) buildReportMenu(m *ui.Menu) {
	if m.Item(s.tr("儲存到歷史", "Save to history")).Disabled(s.analysisBusy || !s.analysisResult.Complete).Chosen() {
		s.saveCurrentToHistory()
	}
	if m.Item(s.tr("常用查詢…", "Saved queries…")).Disabled(s.analysisBusy).Chosen() {
		s.openPresetsModal()
	}
	if s.lastExportDir != "" {
		if m.Item(s.tr("開啟匯出資料夾", "Open export folder")).Chosen() {
			s.openLastExportFolder()
		}
	}
	if m.Item(s.tr("顯示查詢時間", "Show query time")).Checked(s.analysisSummaryOpen).Chosen() {
		s.analysisSummaryOpen = !s.analysisSummaryOpen
	}
	m.Separator()
	if m.Item(s.tr("關閉這份報表", "Close this report")).Danger().Disabled(s.analysisBusy).Chosen() {
		s.clearSalesAnalysis()
	}
}

func (s *State) openLastExportFolder() {
	dir := s.lastExportDir
	s.runAsync(func() {
		if err := s.app.OpenSavedFolder(desktop.PathRequest{Path: dir}); err != nil {
			s.update(func() { s.analysisErr = formatBackendError(s.settings.Locale, err) })
		}
	})
}

func (s *State) renderReportDetails(c *ui.Context, p *palette) {
	dataTime := s.tr("先前已儲存", "Previously saved")
	for _, at := range []string{s.analysisQueriedAt, s.analysisRestoredAt, s.analysisSavedAt} {
		if at != "" {
			dataTime = formatSavedTime(at, s.settings.Locale)
			break
		}
	}
	duration := s.analysisQueryDurMS
	if duration == 0 {
		duration = s.analysisResult.QueryDurationMS
	}
	ui.Row(c.Key("report-details")).FillWidth().Gap(20).AlignItems(ui.Center).Wrap().Children(func() {
		ui.Text(c, fmt.Sprintf("%s: %s", s.tr("資料時間", "Data time"), dataTime)).FontSize(13).TextColor(p.body)
		ui.Text(c, fmt.Sprintf("%s: %.1fs", s.tr("查詢耗時", "Query time"), float64(duration)/1000)).FontSize(13).TextColor(p.body)
		if s.analysisSavedAt != "" {
			ui.Text(c, fmt.Sprintf("%s: %s", s.tr("暫存時間", "Cached"), formatSavedTime(s.analysisSavedAt, s.settings.Locale))).FontSize(13).TextColor(p.body)
		}
	})
}

// renderQueryPanel edits the query of the report on screen.
func (s *State) renderQueryPanel(c *ui.Context, p *palette) {
	dirty := s.isQueryDirty()
	surfaceCard(c.Key("query-panel"), p).FillWidth().Padding(16, 18, 16, 18).Gap(12).Children(func() {
		ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Wrap().Children(func() {
			s.renderAccountSelect(c, 168)
			if fieldButton(c.Key("panel-stores"), p, s.storeButtonLabel(), iconStore, iconChevronRight, false).Width(190).Clicked() {
				s.openStorePicker()
			}
			s.renderPeriodMode(c, p)
			s.renderPeriodInputs(c, p)
		})
		s.renderStoresProblem(c, p)
		s.renderPresetShortcuts(c, p)
		s.renderDirtyNotice(c, p)
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			note, ink := s.comparisonHint(), p.muted
			if reason := s.analysisBlockedReason(); reason != "" {
				note, ink = reason, p.warn.ink
			}
			ui.Text(c, note).FontSize(12.5).TextColor(ink).Grow(1).MinWidth(0)
			if !dirty {
				if ghostButton(c.Key("panel-close"), p, s.tr("收起", "Close"), nil, false).Height(36).Clicked() {
					s.analysisQueryOpen = false
				}
			}
			if primaryButton(c.Key("panel-run"), p, s.tr("重新執行", "Re-run"), nil, !s.canRunAnalysis()).Height(36).Clicked() {
				s.analysisQueryOpen = false
				s.runSalesAnalysis()
			}
		})
	})
}

func (s *State) renderAnalysisMessage(c *ui.Context, p *palette) {
	if s.analysisMsg == "" {
		return
	}
	ui.Row(c.Key("analysis-msg-notice")).FillWidth().Padding(8, 8, 8, 14).Gap(8).Radius(10).AlignItems(ui.Center).
		Background(p.good.background).Children(func() {
		ui.Icon(c, iconCheck).Size(16, 16).TextColor(p.good.ink).Shrink(0)
		ui.Text(c, s.analysisMsg).FontSize(13).TextColor(p.good.ink).Grow(1).MinWidth(0)
		if s.lastExportDir != "" && strings.Contains(s.analysisMsg, s.lastExportDir) {
			if softButton(c.Key("analysis-msg-folder"), p, s.tr("開啟資料夾", "Open folder"), iconFolder, false).Height(30).Clicked() {
				s.openLastExportFolder()
			}
		}
		if iconActionButton(c.Key("analysis-msg-dismiss"), p, s.tr("關閉", "Dismiss"), iconX, false).Size(30, 30).Clicked() {
			s.analysisMsg = ""
		}
	})
}

// renderTableActionNotices shows the outcome of copying or exporting one page.
func (s *State) renderTableActionNotices(c *ui.Context, p *palette, viewID string) {
	if s.tableActionView != viewID {
		s.tableActionView = viewID
		s.tableActionNotice = ""
		s.tableActionErr = ""
	}
	dismiss := func() { s.tableActionNotice, s.tableActionErr = "", "" }
	if s.tableActionNotice != "" {
		s.actionNotice(c, p, "table-ok", p.good, iconCheck, s.tableActionNotice, s.tr("關閉", "Dismiss"), false, dismiss)
	}
	if s.tableActionErr != "" {
		s.actionNotice(c, p, "table-err", p.bad, iconAlert, s.tableActionErr, s.tr("關閉", "Dismiss"), false, dismiss)
	}
}

// ---------------- Filters ----------------

func (s *State) refreshFilteredViews() {
	s.analysisItemPage = 0
	s.reloadMemo()
	s.refreshItemsPage()
}

func (s *State) clearAllFilters() {
	if s.analysisExclGifts || s.analysisExclStamps {
		s.analysisExclGifts, s.analysisExclStamps = false, false
		s.persistAnalysisQueryContext()
	}
	s.clearGlobalFilters()
}

func (s *State) renderGlobalFilterBar(c *ui.Context, p *palette) {
	panelFilters := 0
	for level := range s.analysisFacets {
		panelFilters += len(s.analysisFacets[level])
	}
	for _, on := range []bool{s.analysisExclGifts, s.analysisExclStamps} {
		if on {
			panelFilters++
		}
	}

	ui.Column(c).FillWidth().Gap(8).Children(func() {
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			search := s.analysisGlobalSearch
			if _, changed := searchBox(c, p, "global-search", &search, s.tr("搜尋商品名稱、貨號或品牌", "Search product, code, or brand"), 280); changed {
				s.scheduleGlobalSearch(search)
			}
			if len(s.manGroups) > 0 || s.analysisGroupID != "" {
				s.renderGroupSelect(c)
			}
			label := s.tr("篩選", "Filter")
			if panelFilters > 0 {
				label = fmt.Sprintf("%s (%d)", label, panelFilters)
			}
			button := softButton(c.Key("filter-open"), p, label, iconFilter, s.analysisExpired).Height(36).Radius(10)
			if button.Clicked() {
				if s.analysisOpenFacet > 0 {
					s.analysisOpenFacet = 0
				} else {
					s.analysisOpenFacet = 1
					s.analysisFacetSearch = ""
				}
			}
			if s.analysisOpenFacet > 0 {
				open := true
				pop := ui.Popover(c.Key("filter-pop"), button, &open, func() { s.renderFilterPanel(c, p) })
				pop.Background(p.overlay)
				if pop.Dismissed() || !open {
					s.analysisOpenFacet = 0
				}
			}
			ui.Spacer(c)
			if s.analysisItemsLoading {
				ui.Spinner(c)
				ui.Text(c, s.tr("載入商品明細…", "Loading product details…")).FontSize(13).TextColor(p.muted).NoWrap()
			}
		})
		if s.hasActiveGlobalFilters() || panelFilters > 0 {
			s.renderFilterChips(c, p)
		}
	})
}

func (s *State) renderGroupSelect(c *ui.Context) {
	labels := []string{s.tr("全部商品", "All products")}
	ids := []string{""}
	selected := labels[0]
	for _, g := range s.manGroups {
		labels = append(labels, fmt.Sprintf("%s (%d)", g.Name, len(g.Codes)))
		ids = append(ids, g.ID)
		if g.ID == s.analysisGroupID {
			selected = labels[len(labels)-1]
		}
	}
	if !ui.Select(c.Key("global-group"), &selected, labels).Width(168).Height(36).Disabled(s.analysisBusy).Changed() {
		return
	}
	for i, label := range labels {
		if label == selected {
			if s.analysisGroupID != ids[i] {
				s.analysisGroupID = ids[i]
				s.refreshFilteredViews()
			}
			return
		}
	}
}

func (s *State) renderFilterPanel(c *ui.Context, p *palette) {
	// Re-read the filter and rows here: the group selector can change them
	// earlier in this frame.
	level := max(s.analysisOpenFacet, 1) - 1
	levelWidth := categoryLevelWidth(s.settings.Locale)
	ui.Column(c).Width(5*levelWidth + 18).Gap(12).Padding(8).Children(func() {
		picked := level
		if segmentedControl(c, p, "filter-level", s.tr("分類層級", "Category level"), &picked, categoryLevelNames(s.settings.Locale), levelWidth) {
			level = picked
			s.analysisOpenFacet = level + 1
			s.analysisFacetSearch = ""
		}
		options := rowsValue(s, "facet-options:"+strconv.Itoa(level), func() []string {
			return s.analysisPeriodItems["current"].facetOptions(s.currentFilterSpec(), level)
		})
		query := strings.ToLower(strings.TrimSpace(s.analysisFacetSearch))
		var matches []string
		for _, option := range options {
			if query == "" || strings.Contains(strings.ToLower(option), query) {
				matches = append(matches, option)
			}
		}

		field, _ := searchBox(c, p, fmt.Sprintf("facet-search-%d", level), &s.analysisFacetSearch, s.tr("搜尋分類", "Search categories"), 0)
		field.FillWidth()
		if len(matches) == 0 {
			message := s.tr("沒有符合的分類。", "No matching categories.")
			if s.analysisItemsLoading {
				message = s.tr("正在載入商品明細…", "Loading product details…")
			}
			ui.Text(c, message).FontSize(13).TextColor(p.muted).Padding(8, 0, 8, 0)
		} else {
			ui.Scroll(c.Key(fmt.Sprintf("facet-scroll-%d", level))).MaxHeight(212).FillWidth().Children(func() {
				ui.Column(c).FillWidth().Gap(6).Children(func() {
					for _, option := range matches {
						checked := s.analysisFacets[level][option]
						if ui.Checkbox(c.Key(fmt.Sprintf("fc-%d-%s", level, option)), &checked, option).Changed() {
							s.toggleFacetValue(level, option)
						}
					}
				})
			})
			ui.Row(c).FillWidth().Gap(4).Children(func() {
				if ghostButton(c.Key("facet-all"), p, s.tr("全選", "Select all"), nil, false).Clicked() {
					if s.analysisFacets[level] == nil {
						s.analysisFacets[level] = make(map[string]bool)
					}
					for _, option := range matches {
						s.analysisFacets[level][option] = true
					}
					s.refreshFilteredViews()
				}
				if ghostButton(c.Key("facet-none"), p, s.tr("全不選", "Select none"), nil, len(s.analysisFacets[level]) == 0).Clicked() {
					s.analysisFacets[level] = nil
					s.refreshFilteredViews()
				}
			})
		}

		ui.Box(c).FillWidth().Height(1).Background(p.subtleLine)
		if ui.Checkbox(c.Key("global-excl-gifts"), &s.analysisExclGifts, s.tr("不計零元贈品", "Leave out $0 gifts")).Changed() {
			s.persistAnalysisQueryContext()
			s.refreshFilteredViews()
		}
		if ui.Checkbox(c.Key("global-excl-stamps"), &s.analysisExclStamps, s.tr("不計印花", "Leave out stamps")).Changed() {
			s.persistAnalysisQueryContext()
			s.refreshFilteredViews()
		}
	})
}

func (s *State) renderFilterChips(c *ui.Context, p *palette) {
	ui.Row(c.Key("filter-chips")).FillWidth().Gap(6).AlignItems(ui.Center).Wrap().Children(func() {
		if q := strings.TrimSpace(s.analysisGlobalSearchApplied); q != "" {
			if removableChip(c.Key("chip-search"), p, fmt.Sprintf(s.tr("搜尋「%s」", "Search “%s”"), q), false).Clicked() {
				s.analysisGlobalSearch = ""
				s.analysisGlobalSearchApplied = ""
				s.analysisSearchGen++
				s.refreshFilteredViews()
			}
		}
		if s.analysisGroupID != "" {
			name := s.analysisGroupID
			for _, g := range s.manGroups {
				if g.ID == s.analysisGroupID {
					name = g.Name
					break
				}
			}
			if removableChip(c.Key("chip-group"), p, fmt.Sprintf(s.tr("群組：%s", "Group: %s"), name), false).Clicked() {
				s.analysisGroupID = ""
				s.refreshFilteredViews()
			}
		}
		for level := range s.analysisFacets {
			values := make([]string, 0, len(s.analysisFacets[level]))
			for value := range s.analysisFacets[level] {
				values = append(values, value)
			}
			sort.Strings(values)
			for _, value := range values {
				if removableChip(c.Key(fmt.Sprintf("chip-f-%d-%s", level, value)), p, fmt.Sprintf("%s: %s", categoryLevelName(s.settings.Locale, level), value), false).Clicked() {
					s.toggleFacetValue(level, value)
				}
			}
		}
		if s.analysisExclGifts && removableChip(c.Key("chip-gifts"), p, s.tr("不計零元贈品", "No $0 gifts"), false).Clicked() {
			s.analysisExclGifts = false
			s.persistAnalysisQueryContext()
			s.refreshFilteredViews()
		}
		if s.analysisExclStamps && removableChip(c.Key("chip-stamps"), p, s.tr("不計印花", "No stamps"), false).Clicked() {
			s.analysisExclStamps = false
			s.persistAnalysisQueryContext()
			s.refreshFilteredViews()
		}
		if ghostButton(c.Key("chips-clear"), p, s.tr("全部清除", "Clear all"), nil, false).Height(28).Clicked() {
			s.clearAllFilters()
		}
	})
}
