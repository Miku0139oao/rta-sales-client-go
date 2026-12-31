package nativeui

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/Miku0139oao/rta-sales-client-go/desktop"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func (s *State) renderExcelPage(c *ui.Context, theme *ui.Theme) {
	ui.Column(c).Fill().Padding(16).Gap(12).Children(func() {
		// Step 1: Workbook selection & scan
		card(c, theme, func() {
			ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Wrap().Children(func() {
				if ui.PrimaryButton(c, s.tr("開啟 Excel (.xlsx)", "Open Excel (.xlsx)")).Disabled(s.excelBusy).Clicked() {
					s.pickExcelFile()
				}
				if s.excelPath != "" {
					ui.Text(c, filepath.Base(s.excelPath)).Bold().SingleLine()
					ui.Text(c, s.excelPath).FontSize(12).TextColor(theme.TextMuted).SingleLine().Grow(1)
				} else {
					ui.Text(c, s.tr("也可以直接拖放 .xlsx 檔案到此視窗", "Or drop an .xlsx file onto this window")).TextColor(theme.TextMuted)
				}
			})

			ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Wrap().Children(func() {
				if s.excelScan != nil && len(s.excelScan.Sheets) > 0 {
					sheetNames := make([]string, 0, len(s.excelScan.Sheets))
					for _, sh := range s.excelScan.Sheets {
						sheetNames = append(sheetNames, sh.Name)
					}
					ui.Text(c, s.tr("工作表", "Sheet")).FontSize(12).TextColor(theme.TextMuted)
					ui.Select(c.Key("excel-sheet"), &s.excelSheet, sheetNames).Width(160)
				} else {
					ui.Text(c, s.tr("工作表", "Sheet")).FontSize(12).TextColor(theme.TextMuted)
					ui.TextInput(c.Key("excel-sheet-input"), &s.excelSheet).Placeholder("Dairly").Width(120)
				}

				ui.Text(c, s.tr("起", "From")).FontSize(12).TextColor(theme.TextMuted)
				ui.TextInput(c.Key("excel-from"), &s.excelFrom).Placeholder("YYYY-MM-DD").Width(115)
				ui.Text(c, s.tr("迄", "To")).FontSize(12).TextColor(theme.TextMuted)
				ui.TextInput(c.Key("excel-to"), &s.excelTo).Placeholder("YYYY-MM-DD").Width(115)

				if ui.Button(c, s.tr("重新掃描", "Rescan")).Disabled(s.excelPath == "" || s.excelBusy).Clicked() {
					s.scanWorkbook()
				}
				ui.Spacer(c)
				if s.excelBusy {
					if ui.Button(c, s.tr("取消", "Cancel")).Clicked() {
						s.cancelExcel()
					}
				} else {
					if ui.PrimaryButton(c, s.tr("開始分析", "Start analysis")).Disabled(s.excelPath == "").Clicked() {
						s.analyzeExcel()
					}
				}
			})

			if s.excelBusy {
				ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
					ui.Progress(c, s.excelProgress).Grow(1)
					ui.Text(c, s.excelProgressText).FontSize(12).TextColor(theme.TextMuted)
				})
			}
			if s.excelErr != "" {
				noticeBanner(c, theme, theme.Danger, s.excelErr)
			}
			if s.excelMsg != "" {
				noticeBanner(c, theme, theme.Success, s.excelMsg)
			}
		}).FillWidth()

		// Scan summary KPIs
		if s.excelScan != nil {
			ui.Row(c).FillWidth().Gap(10).Wrap().Children(func() {
				kpiCard(c, theme, s.tr("符合列數", "Rows"), fmt.Sprint(s.excelScan.RowCount), s.excelScan.SheetName)
				kpiCard(c, theme, s.tr("門店數", "Stores"), fmt.Sprint(s.excelScan.StoreCount), fmt.Sprintf("%s ~ %s", s.excelScan.DateMin, s.excelScan.DateMax))
				kpiCard(c, theme, s.tr("查詢工作", "Jobs"), fmt.Sprint(s.excelScan.JobCount), "")
				kpiCard(c, theme, s.tr("可用帳號", "Accounts"), fmt.Sprint(s.excelScan.AvailableProfiles), "")
			})
		}

		// Analysis preview & apply controls
		if s.excelResult != nil {
			res := s.excelResult
			ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Wrap().Children(func() {
				ui.Segmented(c, &s.excelFilter,
					fmt.Sprintf("%s (%d)", s.tr("全部", "All"), len(res.Preview)),
					fmt.Sprintf("%s (%d)", s.tr("將變更", "Change"), res.ChangeCount),
					fmt.Sprintf("%s (%d)", s.tr("無變更", "Same"), res.UnchangedCount),
					fmt.Sprintf("%s (%d)", s.tr("問題/失敗", "Issues"), res.IssueCount+res.FailedCount),
				)
				ui.Checkbox(c, &s.excelOverwrite, s.tr("覆寫不同值", "Overwrite differing"))
				ui.Checkbox(c, &s.excelSkipIssues, s.tr("略過問題列並寫入其餘", "Skip issues"))
				ui.Spacer(c)
				if res.RetryableCount > 0 && !s.excelBusy {
					if ui.Button(c, s.tr("重試失敗項目", "Retry failed")).Clicked() {
						s.retryExcel()
					}
				}
				if ui.PrimaryButton(c, s.tr("另存並寫入", "Save and write")).Disabled(s.excelBusy || !res.Complete).Clicked() {
					s.applyExcel()
				}
			})

			if s.excelSavedPath != "" {
				card(c, theme, func() {
					ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
						ui.Text(c, s.tr("已儲存新檔：", "Saved copy:")).Bold()
						ui.Text(c, s.excelSavedPath).Grow(1).SingleLine()
						if ui.Button(c, s.tr("開啟檔案", "Open file")).Clicked() {
							_ = s.app.OpenSavedWorkbook(desktop.PathRequest{Path: s.excelSavedPath})
						}
						if ui.Button(c, s.tr("開啟資料夾", "Show in folder")).Clicked() {
							_ = s.app.RevealSavedWorkbook(desktop.PathRequest{Path: s.excelSavedPath})
						}
					})
				}).FillWidth()
			}

			rows := s.filteredExcelRows()
			cols := []ui.TableColumn{
				{Title: s.tr("列", "Row"), Width: 55, Align: ui.End},
				{Title: s.tr("日期", "Date"), Width: 100},
				{Title: s.tr("門店", "Store"), Width: 140},
				{Title: s.tr("L 目前→新值", "L (Old→New)"), Width: 165, Align: ui.End},
				{Title: s.tr("AB 目前→新值", "AB (Old→New)"), Width: 145, Align: ui.End},
				{Title: s.tr("狀態", "Status"), Width: 95},
				{Title: s.tr("訊息", "Message")},
			}
			ui.Table(c.Key("excel-preview"), &s.excelTable, cols, len(rows), func(row, col int) {
				r := rows[row]
				switch col {
				case 0:
					ui.Text(c, fmt.Sprint(r.Row)).SingleLine()
				case 1:
					ui.Text(c, r.Date).SingleLine()
				case 2:
					label := r.StoreLabel
					if label == "" {
						label = r.WorkbookStoreID
					}
					ui.Text(c, label).SingleLine()
				case 3:
					ui.Text(c, fmt.Sprintf("%s → %s", emptyDash(r.CurrentL), emptyDash(r.ProposedL))).SingleLine()
				case 4:
					ui.Text(c, fmt.Sprintf("%s → %s", emptyDash(r.CurrentAB), emptyDash(r.ProposedAB))).SingleLine()
				case 5:
					color := theme.TextMuted
					switch strings.ToLower(r.Status) {
					case "change", "update", "will_change":
						color = theme.Accent
					case "unchanged", "ok":
						color = theme.Success
					case "issue", "failed", "error":
						color = theme.Danger
					}
					ui.Badge(c, r.Status).TextColor(color)
				case 6:
					ui.Text(c, r.Message).SingleLine().TextColor(theme.TextMuted)
				}
			}).Grow(1).FillWidth()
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
