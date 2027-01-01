package nativeui

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/Miku0139oao/rta-sales-client-go/desktop"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func (s *State) renderExcelPage(c *ui.Context, p *palette) {
	busy := s.excelWorkflowBusy()
	step := excelWorkflowStep(s.excelResult != nil, s.excelApplyResult != nil, s.excelAnalyzing, s.excelRetrying, s.excelSaving)

	ui.Scroll(c).Fill().Padding(20, 24, 24, 24).Children(func() {
		ui.Column(c).FillWidth().Gap(16).Children(func() {
			// 3-step workflow indicator
			renderExcelWorkflowSteps(c, p, s.settings.Locale, step)

			if s.excelErr != "" {
				noticeBannerTone(c, p, p.bad, iconAlert, s.excelErr)
			}
			if s.excelMsg != "" {
				noticeBannerTone(c, p, p.good, iconCheck, s.excelMsg)
			}

			// Empty drop target
			if s.excelPath == "" {
				surfaceCard(c, p).FillWidth().Padding(56, 24, 56, 24).Center().Gap(10).Background(p.card).Border(1, p.line.Alpha(0.85)).Children(func() {
					ui.Icon(c, iconExcel).Size(30, 30).TextColor(p.muted.Alpha(0.8)).Margin(0, 0, 2, 0)
					ui.Text(c, s.tr("拖放 .xlsx 到這裡", "Drop an .xlsx here")).FontSize(16.5).Bold().TextColor(p.ink)
					ui.Text(c, s.tr("先掃描活頁簿，再檢查結果，最後另存新檔。", "Scan the workbook, review the results, then save a copy.")).FontSize(13).TextColor(p.muted).TextAlign(ui.Center)
					openLabel := s.tr("開啟 Excel 檔案", "Open Excel file")
					if s.excelOpening {
						openLabel = s.tr("開啟中…", "Opening…")
					}
					if primaryButton(c, p, openLabel, iconFolder, busy).Clicked() {
						s.pickExcelFile()
					}
				})
				return
			}

			// Source file summary card
			fileName := filepath.Base(s.excelPath)
			if s.excelScan != nil && strings.TrimSpace(s.excelScan.FileName) != "" {
				fileName = s.excelScan.FileName
			}
			surfaceCard(c, p).FillWidth().Padding(14, 18, 14, 18).Children(func() {
				ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Children(func() {
					ui.Icon(c, iconFileText).Size(20, 20).TextColor(p.muted).Shrink(0)
					ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
						ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
							ui.Text(c, s.tr("來源檔案", "Source file")).FontSize(12.5).FontWeight(600).TextColor(p.muted).NoWrap()
							if s.excelRestored && s.excelScan != nil && step == 1 {
								statusPill(c, p.info, s.tr("已自動重新開啟上次活頁簿", "Reopened last workbook"))
							}
						})
						ui.Text(c, fileName).FontSize(14.5).Bold().TextColor(p.ink).SingleLine()
						ui.Text(c, s.excelPath).FontSize(12.5).TextColor(p.muted).SingleLine()
						if step > 1 && s.excelSheet != "" {
							rangeText := s.excelFrom
							if s.excelTo != "" && s.excelTo != s.excelFrom {
								rangeText = fmt.Sprintf("%s → %s", s.excelFrom, s.excelTo)
							}
							ui.Text(c, fmt.Sprintf("%s · %s", s.excelSheet, rangeText)).FontSize(12.5).FontWeight(500).TextColor(p.accentInk).SingleLine()
						}
					})
					if softButton(c, p, s.tr("更換檔案", "Choose another file"), iconFolder, busy).Clicked() {
						s.pickExcelFile()
					}
				})
			})

			// Scanning loading card
			if s.excelScanning {
				surfaceCard(c, p).FillWidth().Padding(28, 24, 28, 24).Center().Gap(10).Children(func() {
					ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
						ui.Spinner(c)
						ui.Text(c, s.tr("掃描活頁簿…", "Scanning workbook…")).FontSize(14).FontWeight(500).TextColor(p.ink)
					})
				})
				return
			}

			// Step 1: Pre-analysis controls & scan summary
			if s.excelScan != nil && s.excelResult == nil && !s.excelAnalyzing && !s.excelRetrying && s.excelApplyResult == nil {
				s.renderExcelStep1(c, p, busy)
			}

			// Progress card (analyzing or retrying)
			if s.excelAnalyzing || s.excelRetrying {
				s.renderExcelProgress(c, p)
			}

			// Step 2: Preview & safety-gated apply controls
			if s.excelResult != nil && !s.excelAnalyzing && !s.excelRetrying && s.excelApplyResult == nil {
				s.renderExcelPreview(c, p, busy)
			}

			// Step 3: Apply success card
			if s.excelApplyResult != nil {
				s.renderExcelSuccess(c, p, busy)
			}
		})
	})
}

func renderExcelWorkflowSteps(c *ui.Context, p *palette, locale string, activeStep int) {
	en := locale == "en"
	labels := []string{"選擇範圍", "檢查結果", "另存新檔"}
	if en {
		labels = []string{"Select range", "Review results", "Save a copy"}
	}
	ui.Row(c).FillWidth().Gap(0).AlignItems(ui.Center).Children(func() {
		for i, lbl := range labels {
			stepNum := i + 1
			active := stepNum == activeStep
			complete := stepNum < activeStep
			fg := p.muted
			badgeBg := p.card
			badgeBorder := p.fieldLine
			badgeFg := p.muted
			if active {
				fg = p.ink
				badgeBg = p.accentFill
				badgeBorder = p.accentFill
				badgeFg = p.onAccent
			} else if complete {
				fg = p.accentInk
				badgeBg = p.accentFill
				badgeBorder = p.accentFill
				badgeFg = p.onAccent
			}
			ui.Row(c).Gap(8).AlignItems(ui.Center).Shrink(0).Children(func() {
				ui.Box(c).Size(22, 22).Radius(11).Background(badgeBg).Border(1.25, badgeBorder).Center().Children(func() {
					if complete {
						ui.Icon(c, iconCheck).Size(12, 12).TextColor(badgeFg)
					} else {
						ui.Text(c, fmt.Sprint(stepNum)).FontSize(12.5).Bold().TextColor(badgeFg)
					}
				})
				ui.Text(c, lbl).FontSize(13).FontWeight(labelWeight(active || complete)).TextColor(fg).NoWrap()
			})
			if i < len(labels)-1 {
				lineClr := p.subtleLine
				if complete {
					lineClr = p.accent
				}
				ui.Box(c).Grow(1).MinWidth(24).Height(1).Margin(0, 12, 0, 12).Background(lineClr)
			}
		}
	})
}

func (s *State) renderExcelStep1(c *ui.Context, p *palette, busy bool) {
	scan := s.excelScan
	invalidRange := isExcelDateRangeInvalid(s.excelFrom, s.excelTo)
	outOfBounds := !invalidRange && isExcelDateOutOfBounds(s.excelFrom, s.excelTo, scan.DateMin, scan.DateMax)
	controlsDisabled := busy || s.excelResult != nil
	canAnalyze := excelCanAnalyze(scan, s.excelSheet, s.excelFrom, s.excelTo, busy, s.excelResult != nil)

	surfaceCard(c, p).FillWidth().Padding(18, 22, 18, 22).Gap(14).Children(func() {
		stepLabel(c, p, 1,
			s.tr("選擇範圍與覆寫策略", "Select Range & Overwrite Policy"),
			s.tr("切換工作表將自動重新掃描日期與摘要", "Changing the worksheet rescans dates and summary automatically"),
		)

		ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Wrap().Children(func() {
			sheetNames := make([]string, 0, len(scan.Sheets))
			for _, sh := range scan.Sheets {
				sheetNames = append(sheetNames, sh.Name)
			}
			ui.Column(c).Gap(5).Children(func() {
				ui.Text(c, s.tr("工作表", "Worksheet")).FontSize(12.5).FontWeight(500).TextColor(p.muted)
				if len(sheetNames) > 0 {
					sel := ui.Select(c.Key("excel-sheet"), &s.excelSheet, sheetNames).Width(188).Disabled(controlsDisabled)
					if sel.Changed() && !controlsDisabled {
						s.scanWorkbook(s.excelSheet)
					}
				} else {
					ui.TextInput(c.Key("excel-sheet-input"), &s.excelSheet).Placeholder("Dairly").Width(160).Disabled(controlsDisabled)
				}
			})

			ui.Column(c).Gap(5).Children(func() {
				ui.Text(c, s.tr("開始日期", "Start date")).FontSize(12.5).FontWeight(500).TextColor(p.muted)
				ui.TextInput(c.Key("excel-from"), &s.excelFrom).Placeholder("YYYY-MM-DD").Width(134).Disabled(controlsDisabled)
			})

			ui.Column(c).Gap(5).Children(func() {
				ui.Text(c, " ").FontSize(12.5)
				ui.Row(c).Height(34).AlignItems(ui.Center).Children(func() {
					ui.Text(c, "→").FontSize(15).TextColor(p.muted)
				})
			})

			ui.Column(c).Gap(5).Children(func() {
				ui.Text(c, s.tr("結束日期", "End date")).FontSize(12.5).FontWeight(500).TextColor(p.muted)
				ui.TextInput(c.Key("excel-to"), &s.excelTo).Placeholder("YYYY-MM-DD").Width(134).Disabled(controlsDisabled)
			})

			if scan.DateMin != "" || scan.DateMax != "" {
				ui.Column(c).Gap(5).Children(func() {
					ui.Text(c, s.tr("可用區間", "Available range")).FontSize(12.5).FontWeight(500).TextColor(p.muted)
					ui.Row(c).Height(34).AlignItems(ui.Center).Children(func() {
						ui.Text(c, fmt.Sprintf("%s ~ %s", emptyDash(scan.DateMin), emptyDash(scan.DateMax))).FontSize(13).TextColor(p.body)
					})
				})
			}
		})

		if invalidRange {
			noticeBannerTone(c, p, p.bad, iconAlert, s.tr("開始日期不能晚於結束日期（日期格式需為 YYYY-MM-DD）。", "The start date cannot be later than the end date (use YYYY-MM-DD)."))
		} else if outOfBounds {
			noticeBannerTone(c, p, p.warn, iconAlert, fmt.Sprintf("%s (%s ~ %s)", s.tr("所選日期超出工作表可用範圍", "Selected dates lie outside the worksheet range"), scan.DateMin, scan.DateMax))
		}

		ui.Box(c).FillWidth().Height(1).Background(p.line)
		ui.Text(c, s.tr("掃描摘要", "Scan summary")).FontSize(14).Bold().TextColor(p.ink)

		availAccounts := scan.AvailableProfiles
		if availAccounts == 0 && scan.Accounts > 0 {
			availAccounts = scan.Accounts
		}
		rowCount := scan.RowCount
		if rowCount == 0 && scan.Rows > 0 {
			rowCount = scan.Rows
		}
		storeCount := scan.StoreCount
		if storeCount == 0 && scan.Stores > 0 {
			storeCount = scan.Stores
		}

		ui.Row(c).FillWidth().Gap(12).Wrap().Children(func() {
			excelSummaryCard(c, p, iconLayers, s.tr("工作表", "Worksheets"), fmt.Sprint(len(scan.Sheets)), scan.SheetName)
			excelSummaryCard(c, p, iconActivity, s.tr("日期", "Dates"), fmt.Sprint(len(scan.Dates)), fmt.Sprintf("%s ~ %s", emptyDash(scan.DateMin), emptyDash(scan.DateMax)))
			excelSummaryCard(c, p, iconRows, s.tr("資料列", "Data rows"), fmt.Sprint(rowCount), "")
			excelSummaryCard(c, p, iconStore, s.tr("門市", "Stores"), fmt.Sprint(storeCount), "")
			excelSummaryCard(c, p, iconAccounts, s.tr("可用帳號", "Available accounts"), fmt.Sprint(availAccounts), "")
		})

		for _, w := range scan.Warnings {
			if strings.TrimSpace(w) != "" {
				noticeBannerTone(c, p, p.warn, iconAlert, excelIssueLabel(s.settings.Locale, w))
			}
		}

		if availAccounts == 0 {
			ui.Row(c).
				FillWidth().
				Padding(10, 14, 10, 12).
				Gap(10).
				Radius(10).
				AlignItems(ui.Center).
				Background(p.warn.background).
				Border(1, p.warn.dot.Alpha(0.28)).
				Children(func() {
					ui.Icon(c, iconAlert).Size(16, 16).TextColor(p.warn.ink).Shrink(0)
					ui.Text(c, s.tr("沒有可用帳號。請先新增或啟用帳號設定檔。", "No accounts are available. Add or enable an account profile first.")).FontSize(13.5).TextColor(p.warn.ink).Grow(1).MinWidth(0)
					if softButton(c, p, s.tr("管理帳號", "Manage accounts"), iconAccounts, false).Height(30).Clicked() {
						s.activePage = pageAccounts
						s.refreshProfiles()
					}
				})
		} else if s.excelAccountRefreshNotice {
			noticeBannerTone(c, p, p.warn, iconAlert, s.tr("若剛新增或啟用帳號，請重新掃描活頁簿。", "If you just added or enabled an account, scan the workbook again."))
		}

		ui.Box(c).FillWidth().Height(1).Background(p.line)
		ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Wrap().Children(func() {
			cb := ui.Checkbox(c.Key("excel-overwrite"), &s.excelOverwrite, s.tr("允許覆寫全部不同值", "Overwrite all differing values"))
			cb.Disabled(controlsDisabled)
			ui.Spacer(c)
			if softButton(c, p, s.tr("重新掃描", "Rescan"), iconRefresh, busy).Clicked() {
				s.scanWorkbook(s.excelSheet)
			}
			if primaryButton(c, p, s.tr("開始分析", "Start analysis"), iconPlay, !canAnalyze).Clicked() {
				s.analyzeExcel()
			}
		})
	})
}

func (s *State) renderExcelProgress(c *ui.Context, p *palette) {
	ev := s.excelProgressEv
	total := len(excelStages)
	current := 0
	stage := "scan"
	if ev != nil {
		if ev.Total > 0 {
			total = ev.Total
		}
		current = ev.Current
		if ev.Stage != "" {
			stage = ev.Stage
		}
	}
	remaining := max(0, total-current)
	ratio := s.excelProgress
	if total > 0 && ev != nil {
		ratio = float64(current) / float64(total)
	}
	if ratio < 0 {
		ratio = 0
	}
	if ratio > 1 {
		ratio = 1
	}
	percent := int(ratio*100 + 0.5)
	activeIdx := excelStageIndex(stage)

	heading := s.tr("分析進度", "Analysis progress")
	if s.excelRetrying {
		heading = s.tr("正在重試", "Retrying")
	}

	surfaceCard(c, p).FillWidth().Padding(20, 24, 20, 24).Gap(16).Children(func() {
		ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Children(func() {
			ui.Spinner(c)
			ui.Text(c, heading).FontSize(16.5).Bold().TextColor(p.ink).Grow(1)
			ui.Text(c, fmt.Sprintf("%d%%", percent)).FontSize(15).Bold().TextColor(p.accentInk).NoWrap()
			ui.Text(c, fmt.Sprintf("%d / %d", current, total)).FontSize(13).TextColor(p.muted).NoWrap()
		})

		ui.Progress(c, ratio).FillWidth()

		// Completed / Remaining / Total stats
		ui.Row(c).FillWidth().Gap(14).Wrap().Children(func() {
			for _, stat := range []struct {
				label string
				val   int
			}{
				{s.tr("完成", "Completed"), current},
				{s.tr("剩餘", "Remaining"), remaining},
				{s.tr("總計", "Total"), total},
			} {
				ui.Column(c).Grow(1).Basis(0).MinWidth(110).Padding(10, 14, 10, 14).Radius(10).Background(p.field).Border(1, p.line).Gap(2).Children(func() {
					ui.Text(c, stat.label).FontSize(12.5).TextColor(p.muted)
					ui.Text(c, fmt.Sprint(stat.val)).FontSize(18).Bold().TextColor(p.ink)
				})
			}
		})

		// Latest job card when in query stage
		if strings.ToLower(stage) == "query" {
			if ev != nil && (ev.StoreID != "" || ev.Date != "" || ev.Profile != "") {
				cardTone := p.good
				statusLabel := s.tr("查詢成功", "Query succeeded")
				cardIcon := iconCheck
				if strings.ToLower(ev.Status) == "issue" || strings.ToLower(ev.Status) == "failed" {
					cardTone = p.bad
					statusLabel = s.tr("需要處理", "Needs attention")
					cardIcon = iconAlert
				}
				ui.Row(c).FillWidth().Padding(12, 16, 12, 14).Gap(12).Radius(10).AlignItems(ui.Center).
					Background(cardTone.background).Border(1, cardTone.dot.Alpha(0.26)).Children(func() {
					ui.Icon(c, cardIcon).Size(17, 17).TextColor(cardTone.ink).Shrink(0)
					ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
						ui.Text(c, s.tr("最新完成", "Latest completed")).FontSize(12.5).TextColor(cardTone.ink)
						ui.Text(c, fmt.Sprintf("%s %s · %s", s.tr("門店", "Store"), emptyDash(ev.StoreID), emptyDash(ev.Date))).FontSize(13.5).FontWeight(600).TextColor(cardTone.ink).SingleLine()
					})
					ui.Column(c).AlignItems(ui.End).Gap(2).Children(func() {
						if ev.Profile != "" {
							ui.Text(c, fmt.Sprintf("%s %s", s.tr("帳號", "Account"), ev.Profile)).FontSize(12.5).TextColor(cardTone.ink).NoWrap()
						}
						ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
							ui.Text(c, statusLabel).FontSize(12.5).Bold().TextColor(cardTone.ink).NoWrap()
							if ev.Attempt > 1 {
								ui.Text(c, fmt.Sprintf("(%s %d)", s.tr("嘗試", "attempt"), ev.Attempt)).FontSize(12.5).TextColor(cardTone.ink).NoWrap()
							}
						})
					})
				})
			} else {
				noticeBannerTone(c, p, p.info, iconActivity, s.tr("等待第一筆查詢結果…", "Waiting for the first query result…"))
			}
		}

		// 5-step stage list
		ui.Row(c).FillWidth().Gap(8).Wrap().Children(func() {
			for i, st := range excelStages {
				complete := activeIdx > i
				active := activeIdx == i
				bg := p.field
				fg := p.muted
				border := p.line
				if complete {
					bg = p.good.background
					fg = p.good.ink
					border = p.good.dot.Alpha(0.24)
				} else if active {
					bg = p.info.background
					fg = p.info.ink
					border = p.info.dot.Alpha(0.28)
				}
				ui.Row(c).Height(30).Padding(0, 12, 0, 10).Gap(6).Radius(15).AlignItems(ui.Center).Background(bg).Border(1, border).Children(func() {
					if complete {
						ui.Icon(c, iconCheck).Size(13, 13).TextColor(fg)
					} else if active {
						ui.Spinner(c)
					} else {
						ui.Box(c).Size(6, 6).Radius(3).Background(p.muted.Alpha(0.45))
					}
					ui.Text(c, excelStageLabel(s.settings.Locale, st)).FontSize(12.5).FontWeight(labelWeight(active || complete)).TextColor(fg).NoWrap()
				})
			}
		})

		ui.Row(c).FillWidth().Justify(ui.End).Children(func() {
			cancelDisabled := s.excelCancelling || s.excelOpID == ""
			cancelLabel := s.tr("取消分析", "Cancel analysis")
			if s.excelCancelling {
				cancelLabel = s.tr("正在取消…", "Cancelling…")
			}
			if dangerButton(c, p, cancelLabel, iconStop, cancelDisabled).Clicked() {
				s.cancelExcel()
			}
		})
	})
}

func (s *State) renderExcelPreview(c *ui.Context, p *palette, busy bool) {
	res := s.excelResult
	counts := computeExcelCounts(res)
	canSave, blocker, blockerCount := excelSaveGate(res, busy, s.excelAllowPartial, s.excelKeepIssueOriginal)
	partialAllowed := excelPartialToggleAllowed(res, busy)

	// Header & actions
	surfaceCard(c, p).FillWidth().Padding(18, 22, 18, 22).Gap(14).Children(func() {
		ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Wrap().Children(func() {
			ui.Column(c).Grow(1).MinWidth(180).Gap(2).Children(func() {
				ui.Text(c, s.tr("檢查分析結果", "Review analysis results")).FontSize(16.5).Bold().TextColor(p.ink)
				ui.Row(c).Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
					statusPill(c, p.info, fmt.Sprintf("%s %d", s.tr("變更格", "Changed cells"), counts.ChangedCells))
					if counts.Failed > 0 {
						statusPill(c, p.bad, fmt.Sprintf("%s %d", s.tr("查詢失敗", "Failed"), counts.Failed))
					}
					if counts.IssueOnly > 0 {
						statusPill(c, p.warn, fmt.Sprintf("%s %d", s.tr("問題", "Issues"), counts.IssueOnly))
					}
					if counts.Retryable > 0 {
						statusPill(c, p.warn, fmt.Sprintf("%s %d", s.tr("可重試", "Retryable"), counts.Retryable))
					}
					if res.CanApply {
						statusPill(c, p.good, s.tr("可直接套用", "Ready to apply"))
					}
				})
			})
			if softButton(c, p, s.tr("修改範圍", "Edit range"), iconEdit, busy).Clicked() {
				s.editExcelSelection()
			}
			if counts.Retryable > 0 {
				retryLabel := s.tr("重試失敗項目", "Retry failed items")
				if s.excelRetrying {
					retryLabel = s.tr("正在重試", "Retrying")
				}
				if softButton(c, p, retryLabel, iconRefresh, busy).Clicked() {
					s.retryExcel()
				}
			}
			saveLabel := s.tr("另存並寫入", "Save and write")
			if s.excelSaving {
				saveLabel = s.tr("正在寫入", "Writing file")
			}
			if primaryButton(c, p, saveLabel, iconDownload, !canSave).Clicked() {
				s.requestExcelSave()
			}
		})

		// Overlap warning & analysis warnings
		if res.OverlapCount > 0 {
			overlapBody := fmt.Sprintf(
				s.tr("有 %d 個門市可由多個帳號存取，已依帳號優先順序選用。", "%d stores are available to multiple accounts. Account priority was used to select one."),
				res.OverlapCount,
			)
			noticeBannerTone(c, p, p.warn, iconAlert, s.tr("帳號授權範圍重疊：", "Overlapping account authorization: ")+overlapBody)
		}
		for _, w := range res.Warnings {
			if strings.TrimSpace(w) != "" {
				noticeBannerTone(c, p, p.warn, iconAlert, excelIssueLabel(s.settings.Locale, w))
			}
		}

		// Write options (overwrite locked + partial toggle + blocker message)
		ui.Box(c).FillWidth().Height(1).Background(p.line)
		ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Wrap().Children(func() {
			ui.Text(c, s.tr("允許覆寫全部不同值", "Overwrite all differing values")).FontSize(13.5).FontWeight(500).TextColor(p.body)
			if s.excelOverwrite {
				statusPill(c, p.good, s.tr("開啟", "On"))
			} else {
				statusPill(c, tone{p.field, p.muted, p.muted}, s.tr("關閉", "Off"))
			}
			ui.Text(c, s.tr("覆寫政策已在分析時套用。要更改請先修改範圍。", "Overwrite was locked when analysis started. Change the range to edit it.")).FontSize(12.5).TextColor(p.muted)
		})

		ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Wrap().Children(func() {
			partialChecked := s.excelAllowPartial
			cb := ui.Checkbox(c.Key("excel-partial"), &partialChecked, s.tr("略過全部問題列並寫入其他列", "Skip all issue rows and write the rest"))
			cb.Disabled(!partialAllowed)
			if cb.Changed() && partialAllowed {
				s.excelAllowPartial = partialChecked
				s.excelKeepIssueOriginal = partialChecked
			}
		})

		if blocker != "" {
			blockerText := ""
			blockerTone := p.warn
			switch blocker {
			case "incompleteBlock":
				blockerText = s.tr("分析仍有未完成的工作。請先重試可重試項目，完成後才能另存。", "The analysis still has incomplete work. Retry available items before saving.")
			case "aggregateBlock":
				blockerTone = p.bad
				blockerText = fmt.Sprintf(s.tr("分析回報 %d 個阻擋問題，必須先處理才能另存。", "The analysis reported %d blocking problems that must be resolved before saving."), blockerCount)
			case "noChanges":
				blockerTone = p.info
				blockerText = s.tr("沒有可寫入的變更。", "There are no writable changes.")
			case "issueBlock":
				blockerText = fmt.Sprintf(s.tr("還有 %d 個問題；可略過問題列後繼續。", "%d issues remain; skip those rows to continue."), blockerCount)
			}
			if blockerText != "" {
				noticeBannerTone(c, p, blockerTone, iconAlert, blockerText)
			}
		}

		// Filter bar & preview table
		ui.Box(c).FillWidth().Height(1).Background(p.line)
		ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Wrap().Children(func() {
			filterWrap := ui.Row(c).Disabled(busy)
			filterWrap.Children(func() {
				segmentedControl(c, p, "excel-filter", s.tr("篩選預覽列", "Filter preview rows"), &s.excelFilter, []string{
					fmt.Sprintf("%s (%d)", s.tr("全部", "All"), len(excelPreviewRows(res))),
					fmt.Sprintf("%s (%d)", s.tr("將變更", "Change"), counts.Change),
					fmt.Sprintf("%s (%d)", s.tr("不變", "Same"), counts.Unchanged),
					fmt.Sprintf("%s (%d)", s.tr("問題", "Issues"), counts.IssueTotal),
				}, 102)
			})
		})

		rows := s.filteredExcelRows()
		if len(rows) == 0 {
			ui.Row(c).FillWidth().Padding(32, 16, 32, 16).Center().Radius(10).Background(p.field).Border(1, p.line).Children(func() {
				ui.Text(c, s.tr("這個篩選條件下沒有預覽列。", "No preview rows match this filter.")).FontSize(13.5).TextColor(p.muted)
			})
			return
		}

		cols := []ui.TableColumn{
			{Title: s.tr("日期", "Date"), Width: 96},
			{Title: s.tr("列", "Row"), Width: 44, Align: ui.End},
			{Title: s.tr("門市", "Store"), Width: 118},
			{Title: s.tr("帳號", "Profile"), Width: 88},
			{Title: s.tr("目前 L", "Cur L"), Width: 66, Align: ui.End},
			{Title: s.tr("建議 L", "New L"), Width: 66, Align: ui.End},
			{Title: s.tr("目前 AB", "Cur AB"), Width: 76, Align: ui.End},
			{Title: s.tr("建議 AB", "New AB"), Width: 76, Align: ui.End},
			{Title: s.tr("狀態", "Status"), Width: 152, Align: ui.Center},
			{Title: s.tr("訊息", "Message")},
		}
		ui.Table(c.Key("excel-preview"), &s.excelTable, cols, len(rows), func(row, col int) {
			r := rows[row]
			isIssue := strings.ToLower(r.Status) == "issue" || strings.ToLower(r.Status) == "failed"
			switch col {
			case 0:
				ui.Text(c, r.Date).FontSize(12.5).TextColor(p.body).SingleLine()
			case 1:
				ui.Text(c, fmt.Sprint(r.Row)).FontSize(12.5).TextColor(p.muted).SingleLine()
			case 2:
				label := r.StoreLabel
				if label == "" {
					label = r.WorkbookStoreID
				}
				ui.Text(c, emptyDash(label)).FontSize(12.5).FontWeight(600).TextColor(p.ink).SingleLine()
			case 3:
				label := r.ProfileLabel
				if label == "" {
					label = r.ProfileDisplayName
				}
				ui.Text(c, emptyDash(label)).FontSize(12.5).TextColor(p.body).SingleLine()
			case 4:
				ui.Text(c, emptyDash(r.CurrentL)).FontSize(12.5).TextColor(p.muted).SingleLine()
			case 5:
				colColor := p.ink
				bold := false
				if strings.ToLower(r.Status) == "change" {
					colColor = p.accentInk
					bold = true
				}
				t := ui.Text(c, emptyDash(r.ProposedL)).FontSize(12.5).TextColor(colColor).SingleLine()
				if bold {
					t.FontWeight(600)
				}
			case 6:
				ui.Text(c, emptyDash(r.CurrentAB)).FontSize(12.5).TextColor(p.muted).SingleLine()
			case 7:
				colColor := p.ink
				bold := false
				if strings.ToLower(r.Status) == "change" {
					colColor = p.accentInk
					bold = true
				}
				t := ui.Text(c, emptyDash(r.ProposedAB)).FontSize(12.5).TextColor(colColor).SingleLine()
				if bold {
					t.FontWeight(600)
				}
			case 8:
				colors := p.info
				switch strings.ToLower(r.Status) {
				case "change":
					colors = p.info
				case "unchanged":
					colors = p.good
				case "failed", "issue":
					colors = p.bad
				default:
					colors = tone{p.field, p.muted, p.muted}
				}
				if permissionIssueCodes[strings.TrimSpace(r.Message)] {
					colors = p.warn
				}
				statusPill(c, colors, excelStatusLabel(s.settings.Locale, r.Status, r.Message))
			case 9:
				msg := excelIssueLabel(s.settings.Locale, r.Message)
				msgColor := p.muted
				if isIssue {
					msgColor = p.bad.ink
				}
				ui.Text(c, msg).FontSize(12.5).TextColor(msgColor).SingleLine()
			}
		}).Height(420).FillWidth()
	})
}

func (s *State) renderExcelSuccess(c *ui.Context, p *palette, busy bool) {
	res := s.excelApplyResult
	changed := res.ChangedCells
	if changed == 0 && res.ChangedCellCount > 0 {
		changed = res.ChangedCellCount
	}
	skipped := res.SkippedRows
	if skipped == 0 && res.ProblemCount > 0 {
		skipped = res.ProblemCount
	}
	fileName, folder := splitSavedPath(res.OutputPath)
	actionBusy := s.excelOpeningSaved || s.excelRevealingSaved || res.OutputPath == ""

	surfaceCard(c, p).FillWidth().Padding(24, 24, 24, 24).Gap(16).
		Background(p.good.background).Border(1, p.good.dot.Alpha(0.28)).Children(func() {
		ui.Row(c).FillWidth().Gap(14).AlignItems(ui.Center).Children(func() {
			ui.Box(c).Size(44, 44).Radius(22).Background(p.good.dot).Center().Shrink(0).Children(func() {
				ui.Icon(c, iconCheck).Size(22, 22).TextColor(p.onAccent)
			})
			ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
				ui.Text(c, s.tr("已建立新檔案", "New file created")).FontSize(17.5).Bold().TextColor(p.good.ink)
				ui.Text(c, fmt.Sprintf(
					s.tr("已變更 %d 個儲存格，略過 %d 列。", "%d cells changed and %d rows skipped."),
					changed, skipped,
				)).FontSize(13.5).TextColor(p.good.ink)
			})
		})

		ui.Column(c).FillWidth().Padding(14, 16, 14, 16).Radius(10).Background(p.card).Border(1, p.good.dot.Alpha(0.22)).Gap(8).Children(func() {
			ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
				ui.Text(c, s.tr("檔案名稱", "File name")).FontSize(12.5).FontWeight(600).TextColor(p.muted).Width(78).Shrink(0)
				if ghostButton(c, p, emptyDash(fileName), iconFileText, actionBusy).Clicked() {
					s.openSavedExcel()
				}
			})
			if folder != "" {
				ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
					ui.Text(c, s.tr("位置", "Location")).FontSize(12.5).FontWeight(600).TextColor(p.muted).Width(78).Shrink(0)
					ui.Text(c, folder).FontSize(12.5).TextColor(p.body).SingleLine().Grow(1).MinWidth(0)
				})
			}
		})

		ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Wrap().Children(func() {
			openLabel := s.tr("開啟檔案", "Open file")
			if s.excelOpeningSaved {
				openLabel = s.tr("正在開啟…", "Opening…")
			}
			if primaryButton(c, p, openLabel, iconFileText, actionBusy).Clicked() {
				s.openSavedExcel()
			}
			revealLabel := s.tr("在資料夾中顯示", "Show in folder")
			if s.excelRevealingSaved {
				revealLabel = s.tr("正在開啟資料夾…", "Opening folder…")
			}
			if softButton(c, p, revealLabel, iconFolder, actionBusy).Clicked() {
				s.revealSavedExcel()
			}
			ui.Spacer(c)
			if softButton(c, p, s.tr("處理另一個檔案", "Process another file"), iconRefresh, busy).Clicked() {
				s.startAnotherExcel()
			}
		})
	})
}

func (s *State) renderExcelPartialDialog(c *ui.Context, p *palette) {
	if !s.excelPartialDialog {
		return
	}
	modal := ui.Modal(c, &s.excelPartialDialog, func() {
		ui.Column(c).Width(420).Gap(14).Padding(6).Children(func() {
			ui.Text(c, s.tr("確認部分寫入", "Confirm partial write")).FontSize(17).Bold().TextColor(p.ink)
			ui.Text(c, s.tr("問題列會保留原值，只寫入其餘列。", "Issue rows keep their original values; only the remaining rows are written.")).FontSize(13.5).TextColor(p.body)
			ui.Row(c).FillWidth().Justify(ui.End).Gap(8).Margin(4, 0, 0, 0).Children(func() {
				if softButton(c, p, s.tr("取消", "Cancel"), nil, s.excelSaving).Clicked() {
					s.excelPartialDialog = false
				}
				if primaryButton(c, p, s.tr("確認", "Confirm"), iconCheck, s.excelSaving).Clicked() {
					s.excelPartialDialog = false
					s.applyExcel()
				}
			})
		})
	})
	if modal.Dismissed() && s.excelWorkflowBusy() {
		s.excelPartialDialog = true
	}
}

func (s *State) filteredExcelRows() []desktop.PreviewRow {
	rows := excelPreviewRows(s.excelResult)
	if len(rows) == 0 || s.excelFilter == 0 {
		return rows
	}
	out := make([]desktop.PreviewRow, 0, len(rows))
	for _, r := range rows {
		st := strings.ToLower(r.Status)
		switch s.excelFilter {
		case 1:
			if st == "change" {
				out = append(out, r)
			}
		case 2:
			if st == "unchanged" {
				out = append(out, r)
			}
		case 3:
			if st == "issue" || st == "failed" {
				out = append(out, r)
			}
		}
	}
	return out
}

func (s *State) resetExcelWriteOptions() {
	s.excelOverwrite = false
	s.excelAllowPartial = false
	s.excelKeepIssueOriginal = false
	s.excelPartialDialog = false
}

func (s *State) resetExcelWorkflow() {
	s.excelGen++
	s.excelPath = ""
	s.excelSheet = ""
	s.excelFrom = ""
	s.excelTo = ""
	s.excelScan = nil
	s.excelResult = nil
	s.excelApplyResult = nil
	s.excelSavedPath = ""
	s.excelOpID = ""
	s.excelRestored = false
	s.excelAccountRefreshNotice = false
	s.excelProgress = 0
	s.excelProgressText = ""
	s.excelProgressEv = nil
	s.excelFilter = 0
	s.excelErr = ""
	s.excelMsg = ""
	s.excelOpeningSaved = false
	s.excelRevealingSaved = false
	s.excelCancelling = false
	s.resetExcelWriteOptions()
}

func (s *State) pickExcelFile() {
	if s.excelWorkflowBusy() {
		return
	}
	s.excelGen++
	gen := s.excelGen
	s.excelOpening = true
	s.syncExcelBusy()
	s.excelErr = ""
	s.excelMsg = ""
	s.runAsync(func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:  s.win,
			Title:   s.tr("開啟 Excel 檔案", "Open Excel file"),
			Filters: []mygo.FileFilter{{Name: "Excel Workbook", Extensions: []string{"xlsx"}}},
		})
		s.update(func() {
			if gen != s.excelGen {
				return
			}
			s.excelOpening = false
			s.syncExcelBusy()
			if err != nil {
				s.excelErr = formatBackendError(s.settings.Locale, err)
				return
			}
			if len(paths) == 0 || strings.TrimSpace(paths[0]) == "" {
				return
			}
			s.acceptWorkbook(paths[0])
		})
	})
}

func (s *State) acceptWorkbook(path string) {
	if s.excelWorkflowBusy() {
		return
	}
	if !isXlsxPath(path) {
		s.excelErr = s.tr("僅支援 .xlsx 活頁簿。", "Only .xlsx workbooks are supported.")
		s.excelMsg = ""
		return
	}
	s.resetExcelWorkflow()
	s.excelPath = strings.TrimSpace(path)
	s.excelCatalogEpoch = s.catalogEpoch
	s.scanWorkbook("")
}

func (s *State) scanWorkbook(requestedSheet string) {
	if strings.TrimSpace(s.excelPath) == "" {
		return
	}
	s.excelGen++
	gen := s.excelGen
	requestedInput := s.excelPath
	mappingPath := ""
	if s.settings.UseLocalMapping {
		mappingPath = strings.TrimSpace(s.settings.MappingPath)
	}
	s.excelScanning = true
	s.syncExcelBusy()
	s.excelErr = ""
	s.excelMsg = ""
	s.excelResult = nil
	s.excelApplyResult = nil
	s.excelSavedPath = ""
	s.excelProgressEv = nil
	s.excelProgress = 0
	s.excelProgressText = ""
	s.resetExcelWriteOptions()
	req := desktop.ScanWorkbookRequest{
		InputPath:   requestedInput,
		MappingPath: mappingPath,
		Sheet:       requestedSheet,
		SheetName:   requestedSheet,
	}
	s.runAsync(func() {
		scan, err := s.app.ScanWorkbook(req)
		s.update(func() {
			if gen != s.excelGen || s.excelPath != requestedInput {
				return
			}
			s.excelScanning = false
			s.syncExcelBusy()
			if err != nil {
				s.excelScan = nil
				s.excelRestored = false
				s.excelErr = formatBackendError(s.settings.Locale, err)
				return
			}
			s.excelScan = &scan
			s.excelAccountRefreshNotice = false
			s.excelCatalogEpoch = s.catalogEpoch
			sheet := strings.TrimSpace(requestedSheet)
			if sheet == "" {
				sheet = strings.TrimSpace(scan.SheetName)
			}
			if sheet == "" && len(scan.Sheets) > 0 {
				sheet = scan.Sheets[0].Name
			}
			s.excelSheet = sheet
			from := strings.TrimSpace(scan.DateMin)
			if from == "" && len(scan.Dates) > 0 {
				from = scan.Dates[0]
			}
			maxDate := strings.TrimSpace(scan.DateMax)
			if maxDate == "" && len(scan.Dates) > 0 {
				maxDate = scan.Dates[len(scan.Dates)-1]
			}
			if maxDate == "" {
				maxDate = from
			}
			s.excelFrom = from
			s.excelTo = defaultWorkbookEndDate(from, maxDate, localDateKeyNow())
		})
	})
}

func (s *State) analyzeExcel() {
	if !excelCanAnalyze(s.excelScan, s.excelSheet, s.excelFrom, s.excelTo, s.excelWorkflowBusy(), s.excelResult != nil) {
		return
	}
	s.excelGen++
	gen := s.excelGen
	requestedInput := s.excelPath
	s.excelAllowPartial = false
	s.excelKeepIssueOriginal = false
	s.excelPartialDialog = false
	s.excelResult = nil
	s.excelApplyResult = nil
	s.excelSavedPath = ""
	s.excelErr = ""
	s.excelMsg = ""
	s.excelOpID = ""
	s.excelCancelling = false
	s.excelAnalyzing = true
	s.syncExcelBusy()
	s.excelFilter = 0
	s.excelProgress = 0
	s.excelProgressText = s.tr("掃描活頁簿", "Scan workbook")
	s.excelProgressEv = &desktop.ProgressEvent{
		Stage:   "scan",
		Current: 0,
		Total:   len(excelStages),
	}
	mappingPath := ""
	if s.settings.UseLocalMapping {
		mappingPath = strings.TrimSpace(s.settings.MappingPath)
	}
	singleDate := ""
	if s.excelFrom == s.excelTo {
		singleDate = s.excelFrom
	}
	req := desktop.AnalyzeRequest{
		InputPath:          requestedInput,
		MappingPath:        mappingPath,
		UseLocalMapping:    s.settings.UseLocalMapping && mappingPath != "",
		Sheet:              s.excelSheet,
		SheetName:          s.excelSheet,
		From:               s.excelFrom,
		To:                 s.excelTo,
		Date:               singleDate,
		Overwrite:          s.excelOverwrite,
		MaxJobs:            s.settings.MaxJobs,
		AccountConcurrency: s.settings.Concurrency,
	}
	s.runAsync(func() {
		res, err := s.app.Analyze(req)
		s.update(func() {
			if gen != s.excelGen || s.excelPath != requestedInput {
				return
			}
			s.excelAnalyzing = false
			s.excelCancelling = false
			s.syncExcelBusy()
			if err != nil {
				s.excelProgress = 0
				s.excelProgressText = ""
				s.excelProgressEv = nil
				s.excelOpID = ""
				if !isCancelledError(err) {
					s.excelErr = formatBackendError(s.settings.Locale, err)
				}
				return
			}
			s.excelResult = &res
			s.excelOpID = res.OperationID
			s.excelFilter = initialPreviewFilter(&res)
			s.excelProgress = 1
			s.excelProgressText = ""
			s.excelProgressEv = &desktop.ProgressEvent{
				OperationID: res.OperationID,
				Stage:       "preview",
				Current:     len(excelStages),
				Total:       len(excelStages),
			}
		})
	})
}

func (s *State) retryExcel() {
	if s.excelResult == nil || s.excelWorkflowBusy() {
		return
	}
	counts := computeExcelCounts(s.excelResult)
	if counts.Retryable == 0 {
		return
	}
	s.excelGen++
	gen := s.excelGen
	opID := s.excelResult.OperationID
	requestedInput := s.excelPath
	s.excelRetrying = true
	s.excelCancelling = false
	s.excelOpID = opID
	s.syncExcelBusy()
	s.excelErr = ""
	s.excelMsg = ""
	s.excelProgress = 0
	s.excelProgressText = s.tr("正在重試", "Retrying")
	s.excelProgressEv = &desktop.ProgressEvent{
		OperationID: opID,
		Stage:       "query",
		Current:     0,
		Total:       max(1, counts.Retryable),
	}
	s.runAsync(func() {
		res, err := s.app.RetryFailed(desktop.OperationRequest{OperationID: opID})
		s.update(func() {
			if gen != s.excelGen || s.excelPath != requestedInput || s.excelResult == nil || s.excelResult.OperationID != opID {
				return
			}
			s.excelRetrying = false
			s.excelCancelling = false
			s.syncExcelBusy()
			if err != nil {
				s.excelProgress = 0
				s.excelProgressText = ""
				s.excelProgressEv = nil
				if !isCancelledError(err) {
					s.excelErr = formatBackendError(s.settings.Locale, err)
				}
				return
			}
			s.excelResult = &res
			s.excelProgress = 1
			s.excelProgressEv = &desktop.ProgressEvent{
				OperationID: opID,
				Stage:       "preview",
				Current:     len(excelStages),
				Total:       len(excelStages),
			}
		})
	})
}

func (s *State) cancelExcel() {
	opID := s.excelOpID
	if opID == "" && s.excelResult != nil {
		opID = s.excelResult.OperationID
	}
	if (!s.excelAnalyzing && !s.excelRetrying) || s.excelCancelling || opID == "" {
		return
	}
	s.excelCancelling = true
	s.runAsync(func() {
		err := s.app.Cancel(desktop.OperationRequest{OperationID: opID})
		if err != nil {
			s.update(func() {
				s.excelCancelling = false
				if !isCancelledError(err) {
					s.excelErr = formatBackendError(s.settings.Locale, err)
				}
			})
		}
	})
}

func (s *State) editExcelSelection() {
	if s.excelWorkflowBusy() {
		return
	}
	s.excelGen++
	s.excelResult = nil
	s.excelApplyResult = nil
	s.excelSavedPath = ""
	s.excelOpID = ""
	s.excelProgress = 0
	s.excelProgressText = ""
	s.excelProgressEv = nil
	s.excelFilter = 0
	s.excelAllowPartial = false
	s.excelKeepIssueOriginal = false
	s.excelPartialDialog = false
	s.excelErr = ""
	s.excelMsg = ""
}

func (s *State) requestExcelSave() {
	canSave, _, _ := excelSaveGate(s.excelResult, s.excelWorkflowBusy(), s.excelAllowPartial, s.excelKeepIssueOriginal)
	if !canSave {
		return
	}
	if s.excelAllowPartial {
		s.excelPartialDialog = true
		return
	}
	s.applyExcel()
}

func (s *State) applyExcel() {
	if s.excelResult == nil || s.excelSaving || s.excelWorkflowBusy() || s.excelApplyResult != nil {
		return
	}
	s.excelGen++
	gen := s.excelGen
	opID := s.excelResult.OperationID
	inputPath := s.excelPath
	from := s.excelFrom
	to := s.excelTo
	overwrite := s.excelOverwrite
	allowPartial := s.excelAllowPartial
	keepIssueOriginal := s.excelKeepIssueOriginal
	s.excelSaving = true
	s.syncExcelBusy()
	s.excelErr = ""
	s.excelMsg = ""
	s.runAsync(func() {
		outputPath, err := s.app.SaveWorkbook(desktop.SaveWorkbookRequest{
			InputPath: inputPath,
			From:      from,
			To:        to,
		})
		if err != nil {
			s.update(func() {
				if gen != s.excelGen {
					return
				}
				s.excelSaving = false
				s.syncExcelBusy()
				if !isCancelledError(err) {
					s.excelErr = formatBackendError(s.settings.Locale, err)
				}
			})
			return
		}
		if strings.TrimSpace(outputPath) == "" {
			s.update(func() {
				if gen != s.excelGen {
					return
				}
				s.excelSaving = false
				s.syncExcelBusy()
			})
			return
		}
		if normalizeComparablePath(outputPath) == normalizeComparablePath(inputPath) {
			s.update(func() {
				if gen != s.excelGen {
					return
				}
				s.excelSaving = false
				s.syncExcelBusy()
				s.excelErr = s.tr("輸出檔案不能與來源檔案相同。", "The output file cannot be the source file.")
			})
			return
		}
		res, err := s.app.Apply(desktop.ApplyRequest{
			OperationID:       opID,
			InputPath:         inputPath,
			OutputPath:        outputPath,
			Overwrite:         overwrite,
			AllowPartial:      allowPartial,
			KeepIssueOriginal: keepIssueOriginal,
		})
		s.update(func() {
			if gen != s.excelGen || s.excelPath != inputPath || s.excelResult == nil || s.excelResult.OperationID != opID {
				return
			}
			s.excelSaving = false
			s.syncExcelBusy()
			if err != nil {
				s.excelErr = formatBackendError(s.settings.Locale, err)
				return
			}
			s.excelApplyResult = &res
			s.excelSavedPath = res.OutputPath
			s.toast(s.tr("已建立新檔案", "New file created"))
		})
	})
}

func (s *State) openSavedExcel() {
	if s.excelApplyResult == nil || s.excelApplyResult.OutputPath == "" || s.excelOpeningSaved || s.excelRevealingSaved {
		return
	}
	target := s.excelApplyResult.OutputPath
	s.excelOpeningSaved = true
	s.excelErr = ""
	s.runAsync(func() {
		err := s.app.OpenSavedWorkbook(desktop.PathRequest{Path: target})
		s.update(func() {
			s.excelOpeningSaved = false
			if err != nil {
				s.excelErr = formatBackendError(s.settings.Locale, err)
			}
		})
	})
}

func (s *State) revealSavedExcel() {
	if s.excelApplyResult == nil || s.excelApplyResult.OutputPath == "" || s.excelOpeningSaved || s.excelRevealingSaved {
		return
	}
	target := s.excelApplyResult.OutputPath
	s.excelRevealingSaved = true
	s.excelErr = ""
	s.runAsync(func() {
		err := s.app.RevealSavedWorkbook(desktop.PathRequest{Path: target})
		s.update(func() {
			s.excelRevealingSaved = false
			if err != nil {
				s.excelErr = formatBackendError(s.settings.Locale, err)
			}
		})
	})
}

func (s *State) startAnotherExcel() {
	if s.excelWorkflowBusy() {
		return
	}
	s.resetExcelWorkflow()
}

func excelSummaryCard(c *ui.Context, p *palette, icon *ui.SVG, label, value, sub string) {
	ui.Column(c).
		Grow(1).
		Basis(0).
		MinWidth(148).
		MinHeight(94).
		Padding(14, 16, 14, 16).
		Radius(12).
		Background(p.field).
		Border(1, p.line).
		Justify(ui.SpaceBetween).
		Gap(6).
		Children(func() {
			ui.Row(c).FillWidth().Gap(7).AlignItems(ui.Center).Children(func() {
				if icon != nil {
					ui.Icon(c, icon).Size(15, 15).TextColor(p.muted).Shrink(0)
				}
				ui.Text(c, label).FontSize(12.5).FontWeight(500).TextColor(p.body).SingleLine().Grow(1).MinWidth(0)
			})
			ui.Text(c, value).FontSize(24).Bold().TextColor(p.ink).NoWrap()
			if sub != "" {
				ui.Text(c, sub).FontSize(12.5).TextColor(p.muted).SingleLine()
			} else {
				ui.Text(c, " ").FontSize(12.5)
			}
		})
}

func emptyDash(s string) string {
	if strings.TrimSpace(s) == "" {
		return "—"
	}
	return s
}

func localDateKeyNow() string {
	return localDateKey(nowLocalTime())
}
