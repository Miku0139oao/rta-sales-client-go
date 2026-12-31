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
	ui.Column(c).Fill().Padding(20, 24, 24, 24).Gap(16).Children(func() {
		// Step 1: Workbook selection & scan card
		surfaceCard(c, p).FillWidth().Padding(18, 22, 18, 22).Gap(14).Children(func() {
			stepLabel(c, p, 1,
				s.tr("選擇活頁簿與查詢區間", "Select Workbook & Date Range"),
				s.tr("也可以直接拖放 .xlsx 檔案到此視窗", "Or drop an .xlsx file onto this window"),
			)

			ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Wrap().Children(func() {
				if primaryButton(c, p, s.tr("開啟 Excel (.xlsx)", "Open Excel (.xlsx)"), iconFolder, s.excelBusy).Clicked() {
					s.pickExcelFile()
				}
				if s.excelPath != "" {
					ui.Row(c).
						Grow(1).
						MinWidth(180).
						Height(36).
						PaddingX(12).
						Gap(8).
						Radius(10).
						AlignItems(ui.Center).
						Background(p.field).
						Border(1, p.line).
						Children(func() {
							ui.Icon(c, iconExcel).Size(15, 15).TextColor(p.accentInk).Shrink(0)
							ui.Text(c, filepath.Base(s.excelPath)).FontSize(13.5).FontWeight(600).TextColor(p.ink).NoWrap()
							ui.Text(c, s.excelPath).FontSize(12.5).TextColor(p.muted).SingleLine().Grow(1).MinWidth(0)
						})
				} else {
					ui.Text(c, s.tr("尚未選擇檔案", "No file selected")).FontSize(13.5).TextColor(p.muted)
				}
			})

			ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Wrap().Children(func() {
				if s.excelScan != nil && len(s.excelScan.Sheets) > 0 {
					sheetNames := make([]string, 0, len(s.excelScan.Sheets))
					for _, sh := range s.excelScan.Sheets {
						sheetNames = append(sheetNames, sh.Name)
					}
					ui.Text(c, s.tr("工作表", "Sheet")).FontSize(13).FontWeight(500).TextColor(p.muted)
					ui.Select(c.Key("excel-sheet"), &s.excelSheet, sheetNames).Width(168)
				} else {
					ui.Text(c, s.tr("工作表", "Sheet")).FontSize(13).FontWeight(500).TextColor(p.muted)
					ui.TextInput(c.Key("excel-sheet-input"), &s.excelSheet).Placeholder("Dairly").Width(130)
				}

				ui.Text(c, s.tr("起", "From")).FontSize(13).FontWeight(500).TextColor(p.muted)
				ui.TextInput(c.Key("excel-from"), &s.excelFrom).Placeholder("YYYY-MM-DD").Width(120)
				ui.Text(c, s.tr("迄", "To")).FontSize(13).FontWeight(500).TextColor(p.muted)
				ui.TextInput(c.Key("excel-to"), &s.excelTo).Placeholder("YYYY-MM-DD").Width(120)

				if softButton(c, p, s.tr("重新掃描", "Rescan"), iconRefresh, s.excelPath == "" || s.excelBusy).Clicked() {
					s.scanWorkbook()
				}
				ui.Spacer(c)
				if s.excelBusy {
					if dangerButton(c, p, s.tr("取消", "Cancel"), iconStop, false).Clicked() {
						s.cancelExcel()
					}
				} else {
					if primaryButton(c, p, s.tr("開始分析", "Start analysis"), iconPlay, s.excelPath == "").Clicked() {
						s.analyzeExcel()
					}
				}
			})

			if s.excelBusy {
				ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Children(func() {
					ui.Progress(c, s.excelProgress).Grow(1)
					ui.Text(c, fmt.Sprintf("%.0f%%", s.excelProgress*100)).FontSize(12.5).FontWeight(600).TextColor(p.accentInk).NoWrap()
					ui.Text(c, s.excelProgressText).FontSize(12.5).TextColor(p.muted).SingleLine()
				})
			}
			if s.excelErr != "" {
				noticeBannerTone(c, p, p.bad, iconAlert, s.excelErr)
			}
			if s.excelMsg != "" {
				noticeBannerTone(c, p, p.good, iconCheck, s.excelMsg)
			}
		})

		// Scan summary KPIs
		if s.excelScan != nil {
			ui.Row(c).FillWidth().Gap(16).Wrap().Children(func() {
				kpiMetricCard(c, p, iconRows, s.tr("符合列數", "Rows"), fmt.Sprint(s.excelScan.RowCount), s.excelScan.SheetName, "", p.info, nil)
				kpiMetricCard(c, p, iconStore, s.tr("門店數", "Stores"), fmt.Sprint(s.excelScan.StoreCount), fmt.Sprintf("%s ~ %s", s.excelScan.DateMin, s.excelScan.DateMax), "", p.info, nil)
				kpiMetricCard(c, p, iconActivity, s.tr("查詢工作", "Jobs"), fmt.Sprint(s.excelScan.JobCount), "", "", p.info, nil)
				kpiMetricCard(c, p, iconAccounts, s.tr("可用帳號", "Accounts"), fmt.Sprint(s.excelScan.AvailableProfiles), "", "", p.info, nil)
			})
		}

		// Saved copy confirmation card
		if s.excelSavedPath != "" {
			surfaceCard(c, p).FillWidth().Padding(14, 18, 14, 18).Background(p.good.background).Border(1, p.good.dot.Alpha(0.28)).Children(func() {
				ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
					ui.Icon(c, iconCheck).Size(17, 17).TextColor(p.good.ink).Shrink(0)
					ui.Text(c, s.tr("已儲存新檔：", "Saved copy:")).FontSize(13.5).FontWeight(600).TextColor(p.good.ink).NoWrap()
					ui.Text(c, s.excelSavedPath).FontSize(13).TextColor(p.good.ink).Grow(1).MinWidth(0).SingleLine()
					if softButton(c, p, s.tr("開啟檔案", "Open file"), iconFileText, false).Height(32).Clicked() {
						_ = s.app.OpenSavedWorkbook(desktop.PathRequest{Path: s.excelSavedPath})
					}
					if softButton(c, p, s.tr("開啟資料夾", "Show in folder"), iconFolder, false).Height(32).Clicked() {
						_ = s.app.RevealSavedWorkbook(desktop.PathRequest{Path: s.excelSavedPath})
					}
				})
			})
		}

		// Step 2: Analysis preview & apply controls
		if s.excelResult != nil {
			res := s.excelResult
			surfaceCard(c, p).Grow(1).MinHeight(0).FillWidth().Padding(18, 20, 16, 20).Gap(14).Children(func() {
				stepLabel(c, p, 2,
					s.tr("預覽變更並另存寫入", "Preview Changes & Save Copy"),
					"",
				)

				ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Wrap().Children(func() {
					segmentedControl(c, p, "excel-filter", s.tr("篩選結果", "Filter preview"), &s.excelFilter, []string{
						fmt.Sprintf("%s (%d)", s.tr("全部", "All"), len(res.Preview)),
						fmt.Sprintf("%s (%d)", s.tr("將變更", "Change"), res.ChangeCount),
						fmt.Sprintf("%s (%d)", s.tr("無變更", "Same"), res.UnchangedCount),
						fmt.Sprintf("%s (%d)", s.tr("問題/失敗", "Issues"), res.IssueCount+res.FailedCount),
					}, 96)
					ui.Checkbox(c, &s.excelOverwrite, s.tr("覆寫不同值", "Overwrite differing"))
					ui.Checkbox(c, &s.excelSkipIssues, s.tr("略過問題列並寫入其餘", "Skip issues"))
					ui.Spacer(c)
					if res.RetryableCount > 0 && !s.excelBusy {
						if softButton(c, p, s.tr("重試失敗項目", "Retry failed"), iconRefresh, false).Clicked() {
							s.retryExcel()
						}
					}
					if primaryButton(c, p, s.tr("另存並寫入", "Save and write"), iconDownload, s.excelBusy || !res.Complete).Clicked() {
						s.applyExcel()
					}
				})

				rows := s.filteredExcelRows()
				cols := []ui.TableColumn{
					{Title: s.tr("列", "Row"), Width: 60, Align: ui.End},
					{Title: s.tr("日期", "Date"), Width: 108},
					{Title: s.tr("門店", "Store"), Width: 150},
					{Title: s.tr("L 目前→新值", "L (Old→New)"), Width: 175, Align: ui.End},
					{Title: s.tr("AB 目前→新值", "AB (Old→New)"), Width: 155, Align: ui.End},
					{Title: s.tr("狀態", "Status"), Width: 112, Align: ui.Center},
					{Title: s.tr("訊息", "Message")},
				}
				ui.Table(c.Key("excel-preview"), &s.excelTable, cols, len(rows), func(row, col int) {
					r := rows[row]
					switch col {
					case 0:
						ui.Text(c, fmt.Sprint(r.Row)).FontSize(13.5).TextColor(p.muted).SingleLine()
					case 1:
						ui.Text(c, r.Date).FontSize(13.5).TextColor(p.body).SingleLine()
					case 2:
						label := r.StoreLabel
						if label == "" {
							label = r.WorkbookStoreID
						}
						ui.Text(c, label).FontSize(13.5).FontWeight(500).TextColor(p.ink).SingleLine()
					case 3:
						ui.Text(c, fmt.Sprintf("%s → %s", emptyDash(r.CurrentL), emptyDash(r.ProposedL))).FontSize(13.5).TextColor(p.body).SingleLine()
					case 4:
						ui.Text(c, fmt.Sprintf("%s → %s", emptyDash(r.CurrentAB), emptyDash(r.ProposedAB))).FontSize(13.5).TextColor(p.body).SingleLine()
					case 5:
						colors := p.info
						switch strings.ToLower(r.Status) {
						case "change", "update", "will_change":
							colors = p.info
						case "unchanged", "ok":
							colors = p.good
						case "issue", "failed", "error":
							colors = p.bad
						default:
							colors = tone{p.field, p.muted, p.muted}
						}
						statusPill(c, colors, r.Status)
					case 6:
						ui.Text(c, r.Message).FontSize(13).TextColor(p.muted).SingleLine()
					}
				}).Grow(1).FillWidth()
			})
		} else if s.excelScan == nil {
			emptyState(c, p, iconExcel,
				s.tr("尚未載入 Excel 活頁簿", "No Excel workbook loaded"),
				s.tr("點擊上方「開啟 Excel (.xlsx)」或將檔案拖放至視窗即可開始掃描。", "Click Open Excel (.xlsx) above or drag a file into this window to scan."),
			)
		}
	})
}

func (s *State) filteredExcelRows() []desktop.PreviewRow {
	if s.excelResult == nil {
		return nil
	}
	if s.excelFilter == 0 {
		return s.excelResult.Preview
	}
	out := make([]desktop.PreviewRow, 0, len(s.excelResult.Preview))
	for _, r := range s.excelResult.Preview {
		st := strings.ToLower(r.Status)
		switch s.excelFilter {
		case 1:
			if st == "change" || st == "update" || st == "will_change" {
				out = append(out, r)
			}
		case 2:
			if st == "unchanged" || st == "ok" {
				out = append(out, r)
			}
		case 3:
			if st != "change" && st != "update" && st != "will_change" && st != "unchanged" && st != "ok" {
				out = append(out, r)
			}
		}
	}
	return out
}

func (s *State) pickExcelFile() {
	s.runAsync(func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:  s.win,
			Title:   s.tr("選擇 Excel 活頁簿", "Open Excel workbook"),
			Filters: []mygo.FileFilter{{Name: "Excel Workbook", Extensions: []string{"xlsx"}}},
		})
		if err != nil || len(paths) == 0 || paths[0] == "" {
			return
		}
		path := paths[0]
		s.update(func() {
			s.excelPath = path
			s.excelResult = nil
			s.excelSavedPath = ""
			s.scanWorkbook()
		})
	})
}

func (s *State) scanWorkbook() {
	if s.excelPath == "" {
		return
	}
	s.excelErr = ""
	s.excelMsg = ""
	req := desktop.ScanWorkbookRequest{
		InputPath:   s.excelPath,
		MappingPath: s.settings.MappingPath,
		Sheet:       s.excelSheet,
		From:        s.excelFrom,
		To:          s.excelTo,
	}
	s.runAsync(func() {
		scan, err := s.app.ScanWorkbook(req)
		s.update(func() {
			if err != nil {
				s.excelErr = err.Error()
				return
			}
			s.excelScan = &scan
			if scan.SheetName != "" {
				s.excelSheet = scan.SheetName
			}
			if scan.DateMin != "" && s.excelFrom == "" {
				s.excelFrom = scan.DateMin
			}
			if scan.DateMax != "" && s.excelTo == "" {
				s.excelTo = scan.DateMax
			}
		})
	})
}

func (s *State) analyzeExcel() {
	s.excelErr = ""
	s.excelMsg = ""
	s.excelSavedPath = ""
	s.excelBusy = true
	s.excelProgress = 0
	s.excelProgressText = s.tr("正在分析活頁簿…", "Analyzing workbook…")
	req := desktop.AnalyzeRequest{
		InputPath:          s.excelPath,
		MappingPath:        s.settings.MappingPath,
		UseLocalMapping:    strings.TrimSpace(s.settings.MappingPath) != "",
		Sheet:              s.excelSheet,
		From:               s.excelFrom,
		To:                 s.excelTo,
		Overwrite:          s.excelOverwrite,
		MaxJobs:            s.settings.MaxJobs,
		AccountConcurrency: s.settings.Concurrency,
	}
	s.runAsync(func() {
		res, err := s.app.Analyze(req)
		s.update(func() {
			s.excelBusy = false
			s.excelProgress = 0
			s.excelProgressText = ""
			if err != nil {
				s.excelErr = err.Error()
				return
			}
			s.excelResult = &res
			s.excelMsg = s.tr("活頁簿分析完成", "Workbook analysis complete")
		})
	})
}

func (s *State) retryExcel() {
	if s.excelResult == nil {
		return
	}
	opID := s.excelResult.OperationID
	s.excelBusy = true
	s.excelErr = ""
	s.runAsync(func() {
		res, err := s.app.RetryFailed(desktop.OperationRequest{OperationID: opID})
		s.update(func() {
			s.excelBusy = false
			if err != nil {
				s.excelErr = err.Error()
				return
			}
			s.excelResult = &res
		})
	})
}

func (s *State) cancelExcel() {
	if s.excelResult == nil {
		return
	}
	opID := s.excelResult.OperationID
	s.runAsync(func() {
		_ = s.app.Cancel(desktop.OperationRequest{OperationID: opID})
	})
}

func (s *State) applyExcel() {
	if s.excelResult == nil {
		return
	}
	opID := s.excelResult.OperationID
	inputPath := s.excelPath
	from := s.excelFrom
	to := s.excelTo
	allowPartial := s.excelSkipIssues
	s.runAsync(func() {
		outputPath, err := s.app.SaveWorkbook(desktop.SaveWorkbookRequest{
			InputPath: inputPath,
			From:      from,
			To:        to,
		})
		if err != nil || outputPath == "" {
			if err != nil {
				s.update(func() { s.excelErr = err.Error() })
			}
			return
		}
		s.update(func() {
			s.excelBusy = true
			s.excelErr = ""
		})
		res, err := s.app.Apply(desktop.ApplyRequest{
			OperationID:       opID,
			InputPath:         inputPath,
			OutputPath:        outputPath,
			Overwrite:         s.excelOverwrite,
			AllowPartial:      allowPartial,
			KeepIssueOriginal: allowPartial,
		})
		s.update(func() {
			s.excelBusy = false
			if err != nil {
				s.excelErr = err.Error()
				return
			}
			s.excelSavedPath = res.OutputPath
			s.excelMsg = fmt.Sprintf("%s (%d %s)", s.tr("已寫入新檔", "Wrote workbook copy"), res.ChangedCellCount, s.tr("格", "cells"))
			s.toast(s.tr("Excel 寫入完成", "Workbook saved"))
		})
	})
}

func emptyDash(s string) string {
	if strings.TrimSpace(s) == "" {
		return "-"
	}
	return s
}
