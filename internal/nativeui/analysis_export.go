package nativeui

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Miku0139oao/rta-sales-client-go/desktop"
	"github.com/Miku0139oao/rta-sales-client-go/internal/analysiscore"
	"github.com/Miku0139oao/rta-sales-client-go/internal/pdfreport"
	"github.com/Miku0139oao/rta-sales-client-go/internal/reportexport"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

const allStoresReportID = "all"

type exportCategoryOption struct {
	ID   string
	Code string
	Name string
}

type exportTarget struct {
	ID    string // "all" or store businessId
	Label string
}

func isAllStoresReport(id string) bool {
	return id == "" || id == allStoresReportID
}

func sanitizeExportFileSegment(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "report"
	}
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_':
			b.WriteRune(r)
		case r > 127:
			b.WriteRune(r)
		default:
			b.WriteByte('-')
		}
	}
	out := strings.Trim(b.String(), "-")
	if out == "" {
		return "report"
	}
	return truncateRunes(out, 40)
}

func salesExportFilename(storeID, from, to, groupName, ext string) string {
	scope := "all-stores"
	if !isAllStoresReport(storeID) {
		scope = "store-" + sanitizeExportFileSegment(storeID)
	}
	if strings.TrimSpace(groupName) != "" {
		scope += "-" + sanitizeExportFileSegment(groupName)
	}
	return fmt.Sprintf("rta-sales-%s-%s-%s%s", scope, from, to, ext)
}

func listSuccessfulReportStores(res *desktop.SalesAnalysisResult) []analysiscore.SalesAnalysisStoreSummary {
	if res == nil {
		return nil
	}
	failed := make(map[string]bool)
	for _, iss := range res.Issues {
		if iss.PeriodKey == "" || iss.PeriodKey == "current" {
			failed[iss.StoreID] = true
		}
	}
	out := make([]analysiscore.SalesAnalysisStoreSummary, 0, len(res.Stores))
	for _, st := range res.Stores {
		if st.BusinessID == "" || failed[st.BusinessID] {
			continue
		}
		out = append(out, st)
	}
	return out
}

func computeExportTargetCount(availableCount int, includeCombined bool, selectedStoreCount int) int {
	if availableCount <= 1 {
		return availableCount
	}
	n := selectedStoreCount
	if includeCombined {
		n++
	}
	return n
}

func computeExportFileCount(
	targetTotal, selectedGroupCount int,
	aiEnabled, jsonEnabled, excelEnabled, pdfEnabled, groupDetail bool,
) int {
	if targetTotal <= 0 || (!aiEnabled && !jsonEnabled && !excelEnabled && !pdfEnabled) {
		return 0
	}
	total := 0
	if pdfEnabled {
		total += targetTotal
		if groupDetail {
			total += targetTotal * selectedGroupCount
		}
	}
	if aiEnabled {
		total += targetTotal
		if groupDetail {
			total += targetTotal * selectedGroupCount
		}
	}
	if jsonEnabled {
		total += targetTotal
		if groupDetail {
			total += targetTotal * selectedGroupCount
		}
	}
	if excelEnabled {
		total += targetTotal
		if groupDetail {
			total += targetTotal * selectedGroupCount
		}
	}
	return total
}

func (s *State) exportCategoryOptions() []exportCategoryOption {
	uncat := s.tr("未分類", "Uncategorized")
	grouped := make(map[string]exportCategoryOption)
	if items := s.analysisPeriodItems["current"]; len(items) > 0 {
		for _, it := range items {
			code, name := itemCatCodeName(it, s.analysisCatLevel)
			id := code
			if id == "" {
				id = name
			}
			if id == "" {
				id = uncat
			}
			disp := name
			if disp == "" {
				disp = code
			}
			if disp == "" {
				disp = uncat
			}
			grouped[id] = exportCategoryOption{ID: id, Code: code, Name: disp}
		}
	} else if m := s.periodMemoByKey("current"); m != nil {
		for _, g := range m.AmountGroups {
			id := g.ID
			if id == "" {
				id = g.Code
			}
			if id == "" {
				id = g.Name
			}
			grouped[id] = exportCategoryOption{ID: id, Code: g.Code, Name: g.Name}
		}
	}
	out := make([]exportCategoryOption, 0, len(grouped))
	for _, opt := range grouped {
		out = append(out, opt)
	}
	sort.Slice(out, func(i, j int) bool {
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out
}

func (s *State) selectedExportStores() []analysiscore.SalesAnalysisStoreSummary {
	avail := listSuccessfulReportStores(s.analysisResult)
	if len(avail) <= 1 {
		return avail
	}
	out := make([]analysiscore.SalesAnalysisStoreSummary, 0, len(avail))
	for _, st := range avail {
		if s.exportStoreIDs[st.BusinessID] {
			out = append(out, st)
		}
	}
	return out
}

func (s *State) selectedExportGroups() []desktop.ManCodeGroup {
	out := make([]desktop.ManCodeGroup, 0, len(s.manGroups))
	for _, g := range s.manGroups {
		if s.exportGroupIDs[g.ID] {
			out = append(out, g)
		}
	}
	return out
}

func (s *State) openExportOptionsDialog() {
	if s.analysisResult == nil || s.analysisBusy || s.exportBusy {
		return
	}
	avail := listSuccessfulReportStores(s.analysisResult)
	s.exportIncludeCombined = len(avail) > 1
	s.exportStoreIDs = make(map[string]bool)
	s.exportGroupIDs = make(map[string]bool)
	if gid := strings.TrimSpace(s.analysisGroupID); gid != "" {
		s.exportGroupIDs[gid] = true
	}
	s.exportGroupDetail = false
	s.exportAIEnabled = false
	s.exportJSONEnabled = false
	s.exportExcelEnabled = false
	s.exportPDFEnabled = true
	s.exportCatMode = "blacklist"
	s.exportCategories = make(map[string]bool)
	s.exportCanUseFilters = s.hasActiveGlobalFilters()
	s.exportUseFilters = s.exportCanUseFilters
	s.exportExclGifts = s.analysisExclGifts
	s.exportExclStamps = s.analysisExclStamps
	s.exportRankLimit = normalizeRankingLimit(s.settings.RankingLimit)
	s.exportRankInput = strconv.Itoa(s.exportRankLimit)
	s.exportCatModalOpen = false
	s.exportModalOpen = true
}

func (s *State) renderExportOptionsModal(c *ui.Context, p *palette) {
	if !s.exportModalOpen || s.analysisResult == nil {
		return
	}
	availStores := listSuccessfulReportStores(s.analysisResult)
	selStores := s.selectedExportStores()
	selGroups := s.selectedExportGroups()
	targetTotal := computeExportTargetCount(len(availStores), s.exportIncludeCombined, len(selStores))
	fileCount := computeExportFileCount(
		targetTotal, len(selGroups),
		s.exportAIEnabled, s.exportJSONEnabled, s.exportExcelEnabled, s.exportPDFEnabled,
		s.exportGroupDetail,
	)
	whitelistEmpty := !s.exportUseFilters && s.exportCatMode == "whitelist" && len(s.exportCategories) == 0

	guardedModal(c, &s.exportModalOpen, s.exportBusy, func() {
		ui.Column(c).Width(760).MaxHeight(680).Gap(12).Padding(6).Children(func() {
			cardHeader(c, p,
				s.tr("匯出篩選與格式", "Export filters & formats"),
				s.tr("PDF / Markdown / JSON / Excel 套用相同篩選條件", "PDF, Markdown, JSON, and Excel share the same filters"),
				func() {
					countPill(c, p, fmt.Sprintf("%d %s", fileCount, s.tr("個檔案", "files")), fileCount > 0)
					if softButton(c, p, s.tr("關閉", "Close"), nil, s.exportBusy).Height(28).Clicked() {
						s.exportModalOpen = false
					}
				},
			)

			ui.Scroll(c.Key("export-modal-scroll")).Grow(1).MinHeight(0).MaxHeight(520).FillWidth().Children(func() {
				ui.Column(c).FillWidth().Gap(12).Padding(0, 4, 4, 0).Children(func() {
					// 1. Content scope & exclusions
					ui.Column(c).FillWidth().Padding(12, 14, 12, 14).Gap(8).Radius(10).Background(p.cardInner).Children(func() {
						ui.Text(c, s.tr("報表內容範圍", "Report contents")).FontSize(13.5).Bold().TextColor(p.ink)
						if s.exportCanUseFilters {
							scopeIdx := 0
							if s.exportUseFilters {
								scopeIdx = 1
							}
							if segmentedControl(c, p, "export-scope", s.tr("資料範圍", "Scope"), &scopeIdx,
								[]string{s.tr("忽略畫面篩選", "All products"), s.tr("套用目前篩選", "Screen filters")}, 136) {
								s.exportUseFilters = scopeIdx == 1
							}
							if s.exportUseFilters {
								ui.Text(c, s.tr("目前篩選：", "Active filters: ")+s.exportScopeLabel(true)).
									FontSize(12).TextColor(p.muted)
							}
						} else {
							ui.Text(c, s.tr("此次匯出包含分析內全部商品。", "This export includes every product in the analysis.")).
								FontSize(12.5).TextColor(p.muted)
						}
						ui.Row(c).FillWidth().Gap(16).AlignItems(ui.Center).Wrap().Children(func() {
							ui.Checkbox(c.Key("exp-gifts"), &s.exportExclGifts, s.tr("忽略零元贈品（保留現金券）", "Ignore zero-value gifts (keep cash coupons)")).Disabled(s.exportBusy)
							ui.Checkbox(c.Key("exp-stamps"), &s.exportExclStamps, s.tr("忽略印花商品", "Ignore stamp items")).Disabled(s.exportBusy)
						})

						// Category blacklist/whitelist mode when not using screen filters
						if !s.exportUseFilters {
							modeIdx := 0
							if s.exportCatMode == "whitelist" {
								modeIdx = 1
							}
							if segmentedControl(c, p, "export-cat-mode", s.tr("分類篩選模式", "Category mode"), &modeIdx,
								[]string{s.tr("排除下列分類", "Blacklist (exclude)"), s.tr("僅保留下列分類", "Whitelist (keep only)")}, 170) {
								if modeIdx == 1 {
									s.exportCatMode = "whitelist"
									if len(s.exportCategories) == 0 {
										for _, opt := range s.exportCategoryOptions() {
											s.exportCategories[opt.ID] = true
										}
									}
								} else {
									s.exportCatMode = "blacklist"
								}
							}
							catOpts := s.exportCategoryOptions()
							ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
								hdr := s.tr("排除這些分類", "Exclude these categories")
								if s.exportCatMode == "whitelist" {
									hdr = s.tr("僅保留這些分類", "Keep only these categories")
								}
								ui.Text(c, fmt.Sprintf("%s (%d/%d)", hdr, len(s.exportCategories), len(catOpts))).FontSize(12.5).FontWeight(600).TextColor(p.body)
								ui.Spacer(c)
								if ghostButton(c, p, s.tr("全選", "Select all"), nil, s.exportBusy).Height(26).PaddingX(8).Clicked() {
									for _, opt := range catOpts {
										s.exportCategories[opt.ID] = true
									}
								}
								if ghostButton(c, p, s.tr("清除", "Clear"), nil, s.exportBusy).Height(26).PaddingX(8).Clicked() {
									s.exportCategories = make(map[string]bool)
								}
							})
							if len(catOpts) == 0 {
								ui.Text(c, s.tr("尚無可選分類。", "No categories available.")).FontSize(12).TextColor(p.muted)
							} else {
								ui.Scroll(c.Key("exp-cat-scroll")).MaxHeight(120).FillWidth().Background(p.card).Border(1, p.subtleLine).Radius(8).Padding(8).Children(func() {
									ui.Row(c).FillWidth().Gap(6).Wrap().Children(func() {
										for _, opt := range catOpts {
											checked := s.exportCategories[opt.ID]
											lbl := opt.Name
											if opt.Code != "" && opt.Code != opt.Name {
												lbl = opt.Code + " " + opt.Name
											}
											if ui.Checkbox(c.Key("exp-cat-"+opt.ID), &checked, lbl).Disabled(s.exportBusy).Changed() {
												if checked {
													s.exportCategories[opt.ID] = true
												} else {
													delete(s.exportCategories, opt.ID)
												}
											}
										}
									})
								})
							}
						}
					})

					// 2. Output formats + Ranking limit
					ui.Column(c).FillWidth().Padding(12, 14, 12, 14).Gap(8).Radius(10).Background(p.cardInner).Children(func() {
						ui.Text(c, s.tr("輸出格式", "Export formats")).FontSize(13.5).Bold().TextColor(p.ink)
						ui.Row(c).FillWidth().Gap(14).AlignItems(ui.Center).Wrap().Children(func() {
							ui.Checkbox(c.Key("exp-pdf"), &s.exportPDFEnabled, s.tr("PDF 報表 (.pdf)", "PDF report (.pdf)")).Disabled(s.exportBusy)
							ui.Checkbox(c.Key("exp-ai"), &s.exportAIEnabled, s.tr("AI 分析簡報 (.md)", "AI briefing (.md)")).Disabled(s.exportBusy)
							ui.Checkbox(c.Key("exp-json"), &s.exportJSONEnabled, s.tr("結構化資料 (.json)", "Structured JSON (.json)")).Disabled(s.exportBusy)
							ui.Checkbox(c.Key("exp-xlsx"), &s.exportExcelEnabled, s.tr("Excel 活頁簿 (.xlsx)", "Excel workbook (.xlsx)")).Disabled(s.exportBusy)
						})
						ui.Text(c, s.tr("純 Go 內建 Noto Sans TC 字型，可輸出完整繁中／英文 A4 橫向 PDF 報表（支援文字選取與複製）。",
							"Pure-Go embedded Noto Sans TC font generates full zh-TW/en landscape A4 PDFs with selectable text.")).
							FontSize(12).TextColor(p.muted)

						ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
							ui.Text(c, s.tr("排行上限", "Ranking limit")).FontSize(12.5).TextColor(p.body)
							for _, choice := range rankingLimitChoices {
								lbl := strconv.Itoa(choice)
								if choiceChip(c.Key("exp-rank-"+lbl), p, lbl, s.exportRankLimit == choice, s.exportBusy).Clicked() {
									s.exportRankLimit = choice
									s.exportRankInput = lbl
									s.settings.RankingLimit = choice
									s.analysisRankingInput = lbl
									s.persistSettings()
								}
							}
							rankIn := ui.TextInput(c.Key("exp-rank-custom"), &s.exportRankInput).Width(68).FontFeatures("tnum").Disabled(s.exportBusy)
							if rankIn.Changed() {
								if v, err := strconv.Atoi(strings.TrimSpace(s.exportRankInput)); err == nil {
									s.exportRankLimit = normalizeRankingLimit(v)
									s.settings.RankingLimit = s.exportRankLimit
									s.analysisRankingInput = strconv.Itoa(s.exportRankLimit)
									s.persistSettings()
								}
							}
							if rankIn.Submitted() {
								if v, err := strconv.Atoi(strings.TrimSpace(s.exportRankInput)); err == nil {
									s.exportRankLimit = normalizeRankingLimit(v)
								}
								s.exportRankInput = strconv.Itoa(s.exportRankLimit)
								s.settings.RankingLimit = s.exportRankLimit
								s.analysisRankingInput = s.exportRankInput
								s.persistSettings()
								if !s.exportBusy && fileCount > 0 && !whitelistEmpty {
									s.runMultiFileExport()
								}
							}
							ui.Text(c, "(5–100)").FontSize(12).TextColor(p.muted)
						})
					})

					// 3. Combined vs per-store files
					if len(availStores) > 1 {
						ui.Column(c).FillWidth().Padding(12, 14, 12, 14).Gap(8).Radius(10).Background(p.cardInner).Children(func() {
							ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
								ui.Text(c, s.tr("輸出目標門店", "Report files")).FontSize(13.5).Bold().TextColor(p.ink)
								ui.Spacer(c)
								countPill(c, p, fmt.Sprintf("%d %s", targetTotal, s.tr("組目標", "targets")), targetTotal > 0)
							})
							ui.Checkbox(c.Key("exp-combined"), &s.exportIncludeCombined, s.tr("全部門店合併報表", "Combined report (all stores)")).Disabled(s.exportBusy)
							ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
								ui.Text(c, fmt.Sprintf("%s (%d/%d)", s.tr("個別門店報表", "Store reports"), len(selStores), len(availStores))).FontSize(12.5).FontWeight(600).TextColor(p.body)
								ui.Spacer(c)
								if ghostButton(c, p, s.tr("全選", "Select all"), nil, s.exportBusy).Height(26).PaddingX(8).Clicked() {
									for _, st := range availStores {
										s.exportStoreIDs[st.BusinessID] = true
									}
								}
								if ghostButton(c, p, s.tr("清除", "Clear"), nil, s.exportBusy).Height(26).PaddingX(8).Clicked() {
									s.exportStoreIDs = make(map[string]bool)
								}
							})
							ui.Scroll(c.Key("exp-store-scroll")).MaxHeight(110).FillWidth().Background(p.card).Border(1, p.subtleLine).Radius(8).Padding(8).Children(func() {
								ui.Row(c).FillWidth().Gap(6).Wrap().Children(func() {
									for _, st := range availStores {
										checked := s.exportStoreIDs[st.BusinessID]
										lbl := fmt.Sprintf("%s %s", st.BusinessID, st.Label)
										if ui.Checkbox(c.Key("exp-st-"+st.BusinessID), &checked, lbl).Disabled(s.exportBusy).Changed() {
											if checked {
												s.exportStoreIDs[st.BusinessID] = true
											} else {
												delete(s.exportStoreIDs, st.BusinessID)
											}
										}
									}
								})
							})
						})
					}

					// 4. Promoter group scope & detail files
					if len(s.manGroups) > 0 {
						ui.Column(c).FillWidth().Padding(12, 14, 12, 14).Gap(8).Radius(10).Background(p.cardInner).Children(func() {
							ui.Text(c, s.tr("推廣群組報告", "Promoter group reports")).FontSize(13.5).Bold().TextColor(p.ink)
							grpMode := 0
							if s.exportGroupDetail {
								grpMode = 1
							}
							if segmentedControl(c, p, "export-grp-mode", s.tr("群組輸出模式", "Group mode"), &grpMode,
								[]string{s.tr("主報告僅保留總結", "Summary only"), s.tr("獨立群組明細檔", "Separate group files")}, 160) {
								s.exportGroupDetail = grpMode == 1
							}
							ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
								ui.Text(c, fmt.Sprintf("%s (%d/%d)", s.tr("包含群組", "Groups to include"), len(selGroups), len(s.manGroups))).FontSize(12.5).FontWeight(600).TextColor(p.body)
								ui.Spacer(c)
								if ghostButton(c, p, s.tr("全選", "Select all"), nil, s.exportBusy).Height(26).PaddingX(8).Clicked() {
									for _, g := range s.manGroups {
										s.exportGroupIDs[g.ID] = true
									}
								}
								if ghostButton(c, p, s.tr("清除", "Clear"), nil, s.exportBusy).Height(26).PaddingX(8).Clicked() {
									s.exportGroupIDs = make(map[string]bool)
								}
							})
							ui.Scroll(c.Key("exp-grp-scroll")).MaxHeight(100).FillWidth().Background(p.card).Border(1, p.subtleLine).Radius(8).Padding(8).Children(func() {
								ui.Row(c).FillWidth().Gap(6).Wrap().Children(func() {
									for _, g := range s.manGroups {
										checked := s.exportGroupIDs[g.ID]
										lbl := fmt.Sprintf("%s (%d)", g.Name, len(g.Codes))
										if ui.Checkbox(c.Key("exp-grp-"+g.ID), &checked, lbl).Disabled(s.exportBusy).Changed() {
											if checked {
												s.exportGroupIDs[g.ID] = true
											} else {
												delete(s.exportGroupIDs, g.ID)
											}
										}
									}
								})
							})
						})
					}

					if s.analysisResult.Pending {
						noticeBannerTone(c, p, p.warn, iconAlert, s.tr("其他比較期間仍在載入，未就緒的排行將略過。", "Other periods are still loading; incomplete rankings will be skipped."))
					}
					if targetTotal == 0 {
						noticeBannerTone(c, p, p.bad, iconAlert, s.tr("請勾選合併報表或至少一間門店。", "Select the combined report or at least one store."))
					} else if !s.exportAIEnabled && !s.exportJSONEnabled && !s.exportExcelEnabled && !s.exportPDFEnabled {
						noticeBannerTone(c, p, p.bad, iconAlert, s.tr("請至少選擇一種輸出格式。", "Select at least one export format."))
					} else if whitelistEmpty {
						noticeBannerTone(c, p, p.bad, iconAlert, s.tr("白名單模式至少須選擇一個分類。", "Select at least one category in whitelist mode."))
					}
				})
			})

			ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, fmt.Sprintf("%s: %d", s.tr("將產生檔案數", "Files to generate"), fileCount)).FontSize(12.5).TextColor(p.muted)
				ui.Spacer(c)
				if softButton(c, p, s.tr("取消", "Cancel"), nil, s.exportBusy).Clicked() {
					s.exportModalOpen = false
				}
				confirmLbl := s.tr("選擇資料夾並匯出", "Choose folder & export")
				if s.exportBusy && s.exportTotal > 0 {
					confirmLbl = fmt.Sprintf(s.tr("匯出中 %d/%d…", "Exporting %d/%d…"), s.exportCurrent, s.exportTotal)
				}
				if primaryButton(c, p, confirmLbl, iconDownload, s.exportBusy || fileCount == 0 || whitelistEmpty).Clicked() {
					s.runMultiFileExport()
				}
			})
		})
	})
}

func (s *State) runMultiFileExport() {
	res := s.analysisResult
	if res == nil || s.exportBusy {
		return
	}
	if s.analysisItemsLoading {
		s.analysisErr = formatBackendError(s.settings.Locale, errors.New("pdf_loading"))
		return
	}
	if s.hasHydrationFailures() && !s.analysisExpired {
		s.analysisErr = s.tr("部分期間明細載入失敗，請先重試失敗明細再匯出。", "Some period details failed to load. Retry failed details before exporting.")
		return
	}
	avail := listSuccessfulReportStores(res)
	if len(avail) == 0 {
		s.analysisErr = formatBackendError(s.settings.Locale, errors.New("pdf_no_stores"))
		return
	}
	var targets []exportTarget
	if len(avail) == 1 {
		targets = []exportTarget{{ID: avail[0].BusinessID, Label: avail[0].Label}}
	} else {
		if s.exportIncludeCombined {
			targets = append(targets, exportTarget{ID: allStoresReportID, Label: s.tr("全部門店", "All stores")})
		}
		for _, st := range s.selectedExportStores() {
			targets = append(targets, exportTarget{ID: st.BusinessID, Label: st.Label})
		}
	}
	groups := s.selectedExportGroups()
	totalFiles := computeExportFileCount(
		len(targets), len(groups),
		s.exportAIEnabled, s.exportJSONEnabled, s.exportExcelEnabled, s.exportPDFEnabled,
		s.exportGroupDetail,
	)
	if totalFiles == 0 {
		return
	}
	leaseID, leaseErr := s.acquireExportLease()
	if leaseErr != nil {
		s.analysisErr = formatBackendError(s.settings.Locale, leaseErr)
		return
	}

	// Capture options snapshot before async execution.
	useFilters := s.exportUseFilters
	exclGifts := s.exportExclGifts
	exclStamps := s.exportExclStamps
	catMode := s.exportCatMode
	var categories []string
	if !useFilters {
		for id, ok := range s.exportCategories {
			if ok {
				categories = append(categories, id)
			}
		}
		sort.Strings(categories)
	}
	f := s.currentFilterSpec()
	var facetsMap map[string][]string
	searchText := ""
	if useFilters {
		facetsMap = f.facetsMap()
		searchText = strings.TrimSpace(s.analysisGlobalSearchApplied)
	}
	catLevel := fmt.Sprintf("category%d", s.analysisCatLevel+1)
	uncat := s.tr("未分類", "Uncategorized")
	rankLimit := normalizeRankingLimit(s.exportRankLimit)
	aiEnabled := s.exportAIEnabled
	jsonEnabled := s.exportJSONEnabled
	excelEnabled := s.exportExcelEnabled
	pdfEnabled := s.exportPDFEnabled
	groupDetail := s.exportGroupDetail
	locale := s.settings.Locale
	scopeLabel := s.exportScopeLabel(useFilters)
	expired := s.analysisExpired
	fallbackMemo := s.analysisMemo

	s.exportBusy = true
	s.exportCurrent = 0
	s.exportTotal = totalFiles
	s.exportLabel = fmt.Sprintf("0/%d", totalFiles)
	s.analysisErr = ""
	s.analysisMsg = ""

	s.runAsync(func() {
		defer func() {
			s.releaseExportLease(leaseID)
			s.update(func() {
				s.exportBusy = false
				s.exportLabel = ""
				s.exportCurrent = 0
				s.exportTotal = 0
				s.exportModalOpen = false
			})
		}()
		dir, err := s.chooseExportDirectory(s.tr("選擇匯出資料夾", "Choose export folder"))
		if err != nil || dir == "" {
			return
		}
		loadMemo := func(storeID, groupID string) (*desktop.SalesAnalysisReportMemo, error) {
			if expired || res.OperationID == "" {
				return fallbackMemo, nil
			}
			reqStore := ""
			if !isAllStoresReport(storeID) {
				reqStore = storeID
			}
			m, err := s.app.GetSalesAnalysisReportMemo(desktop.SalesAnalysisReportMemoRequest{
				OperationID:      res.OperationID,
				StoreID:          reqStore,
				GroupID:          groupID,
				CategoryLevel:    catLevel,
				ExcludeZeroGifts: exclGifts,
				ExcludeStamps:    exclStamps,
				Mode:             catMode,
				Categories:       categories,
				Facets:           facetsMap,
				Search:           searchText,
				Uncategorized:    uncat,
			})
			if err != nil {
				return nil, err
			}
			return &m, nil
		}
		written := 0
		var firstErr error
		bump := func() {
			written++
			cur := written
			s.update(func() {
				s.exportCurrent = cur
				s.exportLabel = fmt.Sprintf("%d/%d", cur, totalFiles)
			})
		}

		writeText := func(name string, data []byte) {
			if _, err := s.app.ExportSalesAnalysisTextToPath(dir, name, data); err != nil && firstErr == nil {
				firstErr = err
			}
			bump()
		}
		writePDF := func(name string, data []byte) {
			if _, err := s.app.WriteSalesAnalysisPDFToPath(dir, name, data); err != nil && firstErr == nil {
				firstErr = err
			}
			bump()
		}
		writeXLSX := func(name string, memo *desktop.SalesAnalysisReportMemo) {
			wbReq := reportexport.BuildAnalysisWorkbookRequest(name, res, memo)
			if _, err := s.app.WriteSalesAnalysisWorkbookToPath(dir, wbReq); err != nil && firstErr == nil {
				firstErr = err
			}
			bump()
		}

		for _, tg := range targets {
			baseMemo, mErr := loadMemo(tg.ID, "")
			if mErr != nil {
				if firstErr == nil {
					firstErr = mErr
				}
				continue
			}
			groupEntries := make([]aiGroupEntry, 0, len(groups))
			extraChapters := make([]pdfreport.GroupChapter, 0, len(groups))
			for _, g := range groups {
				gm, gErr := loadMemo(tg.ID, g.ID)
				if gErr != nil {
					if firstErr == nil {
						firstErr = gErr
					}
					continue
				}
				groupEntries = append(groupEntries, aiGroupEntry{
					GroupID:       g.ID,
					GroupName:     g.Name,
					ItemCodeCount: len(g.Codes),
					Memo:          gm,
				})
				extraChapters = append(extraChapters, pdfreport.GroupChapter{
					Scope: pdfreport.GroupScope{GroupID: g.ID, GroupName: g.Name, ItemCodes: g.Codes},
					Memo:  gm,
				})
			}
			if pdfEnabled {
				pdfStoreID := tg.ID
				if isAllStoresReport(tg.ID) {
					pdfStoreID = pdfreport.AllStoresReportID
				}
				pdfBytes, err := pdfreport.BuildPDF(pdfreport.ReportInput{
					Result:        res,
					StoreID:       pdfStoreID,
					StoreLabel:    tg.Label,
					CategoryLevel: catLevel,
					Locale:        locale,
					RankingLimit:  rankLimit,
					BaseMemo:      baseMemo,
					ExtraChapters: extraChapters,
					FilterNote:    scopeLabel,
				})
				if err != nil && firstErr == nil {
					firstErr = err
				} else if err == nil {
					writePDF(pdfreport.Filename(pdfStoreID, res.From, res.To, ""), pdfBytes)
				}
				if groupDetail {
					for _, ch := range extraChapters {
						sc := ch.Scope
						gBytes, err := pdfreport.BuildPDF(pdfreport.ReportInput{
							Result:        res,
							StoreID:       pdfStoreID,
							StoreLabel:    tg.Label,
							CategoryLevel: catLevel,
							Locale:        locale,
							RankingLimit:  rankLimit,
							BaseMemo:      ch.Memo,
							Scope:         &sc,
							FilterNote:    scopeLabel + " · " + sc.GroupName,
						})
						if err != nil && firstErr == nil {
							firstErr = err
						} else if err == nil {
							writePDF(pdfreport.Filename(pdfStoreID, res.From, res.To, sc.GroupName), gBytes)
						}
					}
				}
			}
			if aiEnabled {
				md := buildWailsStyleAIMarkdown(locale, tg.ID, tg.Label, res, catLevel, catMode, exclGifts, exclStamps, categories, scopeLabel, rankLimit, baseMemo, groupEntries)
				writeText(salesExportFilename(tg.ID, res.From, res.To, "", "-ai.md"), []byte(md))
				if groupDetail {
					for _, ge := range groupEntries {
						gmd := buildWailsStyleAIMarkdown(locale, tg.ID, tg.Label, res, catLevel, catMode, exclGifts, exclStamps, categories, scopeLabel+" · "+ge.GroupName, rankLimit, ge.Memo, nil)
						writeText(salesExportFilename(tg.ID, res.From, res.To, ge.GroupName, "-ai.md"), []byte(gmd))
					}
				}
			}
			if jsonEnabled {
				data, err := reportexport.BuildJSONBriefing(res, reportexport.BriefingOptions{
					ScopeLabel:    scopeLabel,
					StoreID:       tg.ID,
					StoreLabel:    tg.Label,
					MaxItems:      rankLimit,
					MaxCategories: rankLimit,
					Memo:          baseMemo,
				})
				if err != nil && firstErr == nil {
					firstErr = err
				} else {
					writeText(salesExportFilename(tg.ID, res.From, res.To, "", ".json"), data)
				}
				if groupDetail {
					for _, ge := range groupEntries {
						gdata, err := reportexport.BuildJSONBriefing(res, reportexport.BriefingOptions{
							ScopeLabel:    scopeLabel + " · " + ge.GroupName,
							StoreID:       tg.ID,
							StoreLabel:    tg.Label,
							MaxItems:      rankLimit,
							MaxCategories: rankLimit,
							Memo:          ge.Memo,
						})
						if err != nil && firstErr == nil {
							firstErr = err
						} else {
							writeText(salesExportFilename(tg.ID, res.From, res.To, ge.GroupName, ".json"), gdata)
						}
					}
				}
			}
			if excelEnabled {
				writeXLSX(salesExportFilename(tg.ID, res.From, res.To, "", ".xlsx"), baseMemo)
				if groupDetail {
					for _, ge := range groupEntries {
						writeXLSX(salesExportFilename(tg.ID, res.From, res.To, ge.GroupName, ".xlsx"), ge.Memo)
					}
				}
			}
		}

		s.update(func() {
			s.lastExportDir = dir
			if firstErr != nil {
				s.analysisErr = formatBackendError(locale, firstErr)
				return
			}
			s.analysisMsg = fmt.Sprintf(s.tr("已匯出 %d 個檔案至：%s", "Exported %d files to: %s"), written, dir)
			s.toast(s.tr("匯出完成", "Export complete"))
		})
	})
}

func (s *State) chooseExportDirectory(title string) (string, error) {
	if s.chooseDirFn != nil {
		return s.chooseDirFn(title)
	}
	dirs, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Parent:    s.win,
		Title:     title,
		Directory: true,
	})
	if err != nil || len(dirs) == 0 || dirs[0] == "" {
		return "", err
	}
	return dirs[0], nil
}

func (s *State) exportQuickPDF(useFilters, exclGifts, exclStamps bool, rankLimit int) {
	if s.analysisResult == nil || s.exportBusy || s.analysisBusy {
		return
	}
	if s.analysisItemsLoading {
		s.analysisErr = formatBackendError(s.settings.Locale, errors.New("pdf_loading"))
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
	catLevel := fmt.Sprintf("category%d", s.analysisCatLevel+1)
	locale := s.settings.Locale
	scopeLabel := s.exportScopeLabel(useFilters)
	uncat := s.tr("未分類", "Uncategorized")
	expired := s.analysisExpired
	var facetsMap map[string][]string
	groupID := ""
	searchText := ""
	if useFilters {
		f := s.currentFilterSpec()
		facetsMap = f.facetsMap()
		groupID = strings.TrimSpace(s.analysisGroupID)
		searchText = strings.TrimSpace(s.analysisGlobalSearchApplied)
	}

	s.exportBusy = true
	s.exportLabel = "PDF"
	s.analysisErr = ""
	s.analysisMsg = ""
	s.runAsync(func() {
		defer func() {
			s.releaseExportLease(leaseID)
			s.update(func() {
				s.exportBusy = false
				s.exportLabel = ""
			})
		}()
		dir, err := s.chooseExportDirectory(s.tr("選擇匯出資料夾", "Choose export folder"))
		if err != nil || dir == "" {
			return
		}
		if !expired && res.OperationID != "" {
			m, mErr := s.app.GetSalesAnalysisReportMemo(desktop.SalesAnalysisReportMemoRequest{
				OperationID:      res.OperationID,
				GroupID:          groupID,
				CategoryLevel:    catLevel,
				ExcludeZeroGifts: exclGifts,
				ExcludeStamps:    exclStamps,
				Mode:             "blacklist",
				Facets:           facetsMap,
				Search:           searchText,
				Uncategorized:    uncat,
			})
			if mErr != nil {
				s.update(func() { s.analysisErr = formatBackendError(locale, mErr) })
				return
			}
			memo = &m
		}
		pdfBytes, err := pdfreport.BuildPDF(pdfreport.ReportInput{
			Result:        res,
			StoreID:       pdfreport.AllStoresReportID,
			CategoryLevel: catLevel,
			Locale:        locale,
			RankingLimit:  normalizeRankingLimit(rankLimit),
			BaseMemo:      memo,
			FilterNote:    scopeLabel,
		})
		if err != nil {
			s.update(func() { s.analysisErr = formatBackendError(locale, err) })
			return
		}
		saved, err := s.app.WriteSalesAnalysisPDFToPath(dir, pdfreport.Filename(pdfreport.AllStoresReportID, res.From, res.To, ""), pdfBytes)
		s.update(func() {
			if err != nil {
				s.analysisErr = formatBackendError(locale, err)
				return
			}
			s.lastExportDir = dir
			s.analysisMsg = s.tr("已匯出 PDF：", "Exported PDF: ") + saved
			s.toast(s.tr("PDF 匯出完成", "PDF exported"))
		})
	})
}

func (s *State) cancelPresetWorkflow() {
	if s.workflowCancel != nil {
		s.workflowCancel()
	}
	if s.analysisOpID != "" {
		s.cancelSalesAnalysis()
	}
}

// adoptIncompleteWorkflowResult shows a workflow report that cannot be
// exported yet. It starts loading the new operation's rows and memo itself
// because no update event is guaranteed to follow.
func (s *State) adoptIncompleteWorkflowResult(res *desktop.SalesAnalysisResult) {
	s.analysisResult = res
	s.analysisOpID = res.OperationID
	s.analysisExpired = false
	s.analysisMemo = nil
	s.analysisMemoErr = ""
	s.resetHydrationForOperation(res.OperationID)
	s.reloadMemo()
	s.onAnalysisDataReady()
}

// runPresetWorkflow ports Wails runWorkflow(): stages a preset, executes the
// analysis (waiting with a 20m deadline and cancel path), packages configured
// outputs (Excel, PDF, AI markdown, per-store) into a ZIP bundle, writes it via
// WriteReportBundleToPath, and marks the preset used.
func (s *State) runPresetWorkflow(pr AnalysisPreset) {
	if s.analysisBusy || s.exportBusy || s.workflowRunning {
		return
	}
	recipe := pr.effectiveWorkflow()
	if !recipe.hasOutput() {
		s.analysisErr = s.tr("此範本未啟用任何輸出格式（PDF / Excel / AI）。", "This preset has no output enabled (PDF / Excel / AI).")
		return
	}
	if len(pr.StoreIDs) == 0 {
		s.analysisErr = s.tr("此範本未包含任何門店。", "This preset has no stores.")
		return
	}
	if errMsg := s.validatePresetStage(pr); errMsg != "" {
		s.analysisErr = errMsg
		return
	}
	// Stage query immediately on UI thread.
	s.stagePreset(pr)
	resolvedMonth := resolvePresetMonth(pr, time.Now())
	periods, ok := buildPeriodRequests(pr.PeriodMode, resolvedMonth, pr.From, pr.To, s.settings.Locale, time.Now())
	if !ok || len(periods) == 0 {
		s.analysisErr = s.tr("範本期間格式不正確。", "Invalid period in preset.")
		return
	}
	leaseID, leaseErr := s.acquireExportLease()
	if leaseErr != nil {
		s.analysisErr = formatBackendError(s.settings.Locale, leaseErr)
		return
	}
	locale := s.settings.Locale
	catLevel := fmt.Sprintf("category%d", pr.CatLevel+1)
	uncat := s.tr("未分類", "Uncategorized")
	rankLimit := normalizeRankingLimit(s.settings.RankingLimit)
	simCount := normalizeSimulateStoreCount(s.settings.SimulateStoreCount)
	concurrency := s.settings.Concurrency
	var facetsMap map[string][]string
	for lvl := range 5 {
		if len(pr.Facets[lvl]) > 0 {
			if facetsMap == nil {
				facetsMap = make(map[string][]string)
			}
			facetsMap[fmt.Sprintf("category%d", lvl+1)] = append([]string(nil), pr.Facets[lvl]...)
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Minute)
	s.workflowCancel = cancel
	s.workflowRunning = true
	s.workflowLabel = pr.Name
	s.analysisBusy = true
	s.analysisErr = ""
	s.analysisMsg = ""
	s.analysisProgress = 0
	s.analysisProgressText = s.tr("流程執行中：", "Running workflow: ") + pr.Name

	s.runAsync(func() {
		defer func() {
			cancel()
			s.releaseExportLease(leaseID)
			s.update(func() {
				s.workflowRunning = false
				s.workflowLabel = ""
				s.workflowCancel = nil
				s.analysisBusy = false
				s.analysisProgress = 0
				s.analysisProgressText = ""
			})
		}()

		dir, err := s.chooseExportDirectory(s.tr("選擇 ZIP 報表包輸出資料夾", "Choose folder for ZIP report bundle"))
		if err != nil || dir == "" {
			return
		}
		if ctx.Err() != nil {
			return
		}

		// Filter to currently available stores if possible.
		listed, lErr := s.app.ListSalesAnalysisStores(desktop.ProfileIDRequest{
			ProfileID:          pr.ProfileID,
			SimulateStoreCount: simCount,
		})
		validStores := append([]string(nil), pr.StoreIDs...)
		var skipped []string
		if lErr == nil && len(listed) > 0 {
			avail := make(map[string]bool, len(listed))
			for _, st := range listed {
				avail[st.BusinessID] = true
			}
			validStores = validStores[:0]
			for _, id := range pr.StoreIDs {
				if avail[id] {
					validStores = append(validStores, id)
				} else {
					skipped = append(skipped, id)
				}
			}
		}
		if len(validStores) == 0 {
			s.update(func() {
				s.analysisErr = s.tr("此範本的門店在目前帳號皆不可用。", "None of the preset's stores are available for this account.")
			})
			return
		}
		if len(skipped) > 0 {
			s.update(func() {
				s.presetWarning = fmt.Sprintf(s.tr("已略過 %d 間不可用門店：%s", "Skipped %d unavailable stores: %s"), len(skipped), strings.Join(skipped, ", "))
			})
		}

		req := desktop.SalesAnalysisRequest{
			ProfileID:          pr.ProfileID,
			Concurrency:        concurrency,
			SimulateStoreCount: simCount,
			Periods:            periods,
			StoreIDs:           validStores,
		}
		res, err := s.app.RunSalesAnalysis(req)
		if err != nil {
			s.update(func() {
				s.analysisErr = formatBackendError(locale, err)
			})
			return
		}
		if res.Pending {
			// Comparison periods are still loading in the background. Publish
			// the operation id so Cancel reaches it, then wait for the rest.
			opID := res.OperationID
			s.update(func() { s.analysisOpID = opID })
			settled, waitErr := desktop.WaitSalesAnalysis(ctx, s.app, opID)
			if waitErr == nil {
				res = settled
			} else if ctx.Err() == nil {
				s.update(func() { s.analysisErr = formatBackendError(locale, waitErr) })
				return
			}
		}
		if ctx.Err() != nil {
			_ = s.app.CancelSalesAnalysis(desktop.OperationRequest{OperationID: res.OperationID})
			// The backend already replaced the previous report, so show what
			// was fetched before the cancellation or timeout.
			timedOut := errors.Is(ctx.Err(), context.DeadlineExceeded)
			res.Pending = false
			s.update(func() {
				s.adoptIncompleteWorkflowResult(&res)
				if timedOut {
					s.analysisErr = s.tr("流程逾時，未匯出 ZIP。", "The workflow timed out; no ZIP was exported.")
				}
			})
			return
		}
		if !res.Complete {
			s.update(func() {
				s.adoptIncompleteWorkflowResult(&res)
				s.analysisErr = s.tr("查詢不完整，請先重試失敗項目再匯出 ZIP。", "Query is incomplete. Retry failed queries before exporting ZIP.")
			})
			return
		}

		loadMemo := func(storeID string) *desktop.SalesAnalysisReportMemo {
			m, mErr := s.app.GetSalesAnalysisReportMemo(desktop.SalesAnalysisReportMemoRequest{
				OperationID:      res.OperationID,
				StoreID:          storeID,
				GroupID:          strings.TrimSpace(pr.GroupID),
				CategoryLevel:    catLevel,
				ExcludeZeroGifts: pr.ExclGifts,
				ExcludeStamps:    pr.ExclStamps,
				Mode:             "blacklist",
				Facets:           facetsMap,
				Search:           strings.TrimSpace(pr.Search),
				Uncategorized:    uncat,
			})
			if mErr != nil {
				return nil
			}
			return &m
		}

		baseMemo := loadMemo("")
		s.update(func() {
			s.analysisResult = &res
			s.analysisOpID = res.OperationID
			s.analysisExpired = false
			s.analysisMemo = baseMemo
			s.appliedQuery = ptrDraft(s.captureQueryDraft())
			s.stagedPreset = nil
			s.beforePresetQuery = nil
			s.markPresetUsed(pr.ID)
			s.onAnalysisDataReady()
			s.analysisProgressText = s.tr("正在打包 ZIP 報表…", "Packaging ZIP report bundle…")
		})

		baseName := fmt.Sprintf("RTA-%s-%s", res.From, res.To)
		var entries []reportBundleEntry

		if recipe.Excel {
			wbReq := reportexport.BuildAnalysisWorkbookRequest(baseName+".xlsx", &res, baseMemo)
			wbBytes, err := analysiscore.BuildWorkbook(wbReq)
			if err != nil {
				s.update(func() { s.analysisErr = formatBackendError(locale, err) })
				return
			}
			entries = append(entries, reportBundleEntry{Name: baseName + ".xlsx", Data: wbBytes})
		}

		if recipe.PDF || recipe.AI {
			var targets []exportTarget
			availStores := listSuccessfulReportStores(&res)
			if len(availStores) <= 1 {
				for _, st := range availStores {
					targets = append(targets, exportTarget{ID: st.BusinessID, Label: st.Label})
				}
			} else {
				targets = append(targets, exportTarget{ID: allStoresReportID, Label: s.tr("全部門店", "All stores")})
				if recipe.PerStore {
					for _, st := range availStores {
						targets = append(targets, exportTarget{ID: st.BusinessID, Label: st.Label})
					}
				}
			}
			for _, tg := range targets {
				if ctx.Err() != nil {
					return
				}
				memo := baseMemo
				pdfStoreID := pdfreport.AllStoresReportID
				if !isAllStoresReport(tg.ID) {
					pdfStoreID = tg.ID
					memo = loadMemo(tg.ID)
				}
				if recipe.PDF {
					pdfBytes, err := pdfreport.BuildPDF(pdfreport.ReportInput{
						Result:        &res,
						StoreID:       pdfStoreID,
						StoreLabel:    tg.Label,
						CategoryLevel: catLevel,
						Locale:        locale,
						RankingLimit:  rankLimit,
						BaseMemo:      memo,
						FilterNote:    pr.Name,
					})
					if err != nil {
						s.update(func() { s.analysisErr = formatBackendError(locale, err) })
						return
					}
					entries = append(entries, reportBundleEntry{
						Name: pdfreport.Filename(pdfStoreID, res.From, res.To, ""),
						Data: pdfBytes,
					})
				}
				if recipe.AI {
					md := buildWailsStyleAIMarkdown(locale, tg.ID, tg.Label, &res, catLevel, "blacklist", pr.ExclGifts, pr.ExclStamps, nil, pr.Name, rankLimit, memo, nil)
					entries = append(entries, reportBundleEntry{
						Name: salesExportFilename(tg.ID, res.From, res.To, "", "-ai.md"),
						Data: []byte(md),
					})
				}
			}
		}

		zipBytes, err := buildReportBundleZIP(entries)
		if err != nil {
			s.update(func() { s.analysisErr = formatBackendError(locale, err) })
			return
		}
		savedPath, err := s.app.WriteReportBundleToPath(dir, baseName+".zip", zipBytes)
		if err != nil {
			s.update(func() { s.analysisErr = formatBackendError(locale, err) })
			return
		}
		s.update(func() {
			s.lastExportDir = dir
			s.analysisMsg = fmt.Sprintf(s.tr("流程完成，已儲存 ZIP 報表包（%d 個檔案）：%s", "Workflow complete; saved ZIP bundle (%d files): %s"), len(entries), savedPath)
			s.toast(s.tr("ZIP 報表包已匯出", "ZIP report bundle exported"))
		})
	})
}

func ptrDraft(d analysisQueryDraft) *analysisQueryDraft {
	return &d
}

var _ = errors.New

type aiGroupEntry struct {
	GroupID       string
	GroupName     string
	ItemCodeCount int
	Memo          *desktop.SalesAnalysisReportMemo
}

// buildWailsStyleAIMarkdown ports the key sections and YAML frontmatter of
// desktop/frontend/src/lib/sales-report-ai.ts.
func buildWailsStyleAIMarkdown(
	locale, storeID, storeLabel string,
	res *desktop.SalesAnalysisResult,
	catLevel, catMode string,
	exclGifts, exclStamps bool,
	categories []string,
	scopeLabel string,
	rankLimit int,
	base *desktop.SalesAnalysisReportMemo,
	groups []aiGroupEntry,
) string {
	en := locale == "en"
	pick := func(zh, eng string) string {
		if en {
			return eng
		}
		return zh
	}
	if isAllStoresReport(storeID) {
		storeLabel = pick("全部門店", "All stores")
	} else if storeLabel == "" {
		storeLabel = storeID
	}
	limit := normalizeRankingLimit(rankLimit)
	findMemo := func(m *desktop.SalesAnalysisReportMemo, key string) *analysiscore.SalesAnalysisPeriodMemo {
		if m == nil {
			return nil
		}
		for i := range m.Periods {
			if m.Periods[i].Key == key {
				return &m.Periods[i]
			}
		}
		if key == "current" && len(m.Periods) > 0 && m.Periods[0].Key == "" {
			return &m.Periods[0]
		}
		return nil
	}
	curMemo := findMemo(base, "current")
	prevMemo := findMemo(base, "previous")
	yoyMemo := findMemo(base, "yearAgo")
	ynMemo := findMemo(base, "yearAgoNext")

	var b strings.Builder
	fmt.Fprintf(&b, "---\ntitle: %q\npurpose: auto-run-sales-briefing\nstore: %q\nperiod: %s / %s\ncurrency: HKD\n---\n\n",
		pick("RTA 銷售分析", "RTA sales analysis")+" — "+storeLabel, storeLabel, res.From, res.To)
	fmt.Fprintf(&b, "# %s — %s\n\n", pick("RTA 銷售分析", "RTA sales analysis"), storeLabel)
	fmt.Fprintf(&b, "%s\n\n", pick(
		"這份檔就是完整任務與資料。收到後立刻寫出報告，使用者不會再另外下指令。",
		"This file is the complete task and the data. Write the report immediately using only figures in this file.",
	))
	fmt.Fprintf(&b, "## %s\n\n", pick("範圍與總數", "Scope and totals"))
	fmt.Fprintf(&b, "- %s: %s\n- %s: %s → %s\n- %s: HKD / HK$\n- %s: %s\n",
		pick("門店", "Store"), storeLabel,
		pick("期間", "Period"), res.From, res.To,
		pick("幣別", "Currency"),
		pick("資料範圍", "Coverage"), scopeLabel,
	)
	if exclGifts {
		fmt.Fprintf(&b, "  - %s\n", pick("已排除零元贈品（保留現金券）", "Zero-value gifts excluded (cash coupons kept)"))
	}
	if exclStamps {
		fmt.Fprintf(&b, "  - %s\n", pick("已排除印花商品", "Stamp items excluded"))
	}
	if len(categories) > 0 {
		modeText := pick("排除", "Exclude")
		if catMode == "whitelist" {
			modeText = pick("只保留", "Keep only")
		}
		fmt.Fprintf(&b, "  - %s: %s\n", modeText, strings.Join(categories, "；"))
	}

	b.WriteString("\n### " + pick("各期間總數", "Totals by period") + "\n\n")
	fmt.Fprintf(&b, "| %s | %s | %s | %s |\n| --- | --- | ---: | ---: |\n",
		pick("期間", "Period"), pick("日期", "Dates"), pick("淨銷售額", "Net sales"), pick("淨數量", "Net qty"))
	for _, p := range res.Periods {
		netS := p.Totals.NetSalesAmount
		netQ := p.Totals.NetQuantity
		if pm := findMemo(base, p.Key); pm != nil && pm.Totals != nil {
			netS = pm.Totals.NetSalesAmount
			netQ = pm.Totals.NetQuantity
		}
		fmt.Fprintf(&b, "| %s | %s → %s | HK$%s | %s |\n",
			periodDisplayLabel(p, locale), p.From, p.To, formatMoney(netS), formatNumber(netQ))
	}

	if len(groups) > 0 {
		b.WriteString("\n## " + pick("Promoter group 總結", "Promoter group summary") + "\n\n")
		fmt.Fprintf(&b, "| %s | %s | %s |\n| --- | ---: | ---: |\n",
			pick("群組", "Group"), pick("貨號數", "Codes"), pick("本期淨銷售額", "Current net sales"))
		for _, g := range groups {
			amt := 0.0
			if gm := findMemo(g.Memo, "current"); gm != nil && gm.Totals != nil {
				amt = gm.Totals.NetSalesAmount
			}
			fmt.Fprintf(&b, "| %s | %d | HK$%s |\n", g.GroupName, g.ItemCodeCount, formatMoney(amt))
		}
	}

	if curMemo != nil && len(curMemo.AmountGroups) > 0 {
		b.WriteString("\n## " + pick("分類表現", "Category performance") + "\n\n")
		var curTot, prevTot, yoyTot float64
		prevMap := make(map[string]float64)
		yoyMap := make(map[string]float64)
		for _, g := range curMemo.AmountGroups {
			curTot += g.Amount
		}
		if prevMemo != nil {
			for _, g := range prevMemo.AmountGroups {
				prevTot += g.Amount
				prevMap[g.ID] = g.Amount
			}
		}
		if yoyMemo != nil {
			for _, g := range yoyMemo.AmountGroups {
				yoyTot += g.Amount
				yoyMap[g.ID] = g.Amount
			}
		}
		fmt.Fprintf(&b, "| %s | %s | %s | %s | %s | %s |\n| --- | ---: | ---: | ---: | ---: | ---: |\n",
			pick("分類", "Category"), pick("本期", "Current"), pick("佔比", "Share"),
			pick("上期", "Previous"), pick("較上期", "vs Prev"), pick("較去年", "vs YoY"))
		for i, g := range curMemo.AmountGroups {
			if i >= 12 {
				break
			}
			lbl := g.Name
			if g.Code != "" {
				lbl = g.Code + " " + g.Name
			}
			pv := prevMap[g.ID]
			yv := yoyMap[g.ID]
			pr, okP := relativeChange(g.Amount, pv)
			yr, okY := relativeChange(g.Amount, yv)
			fmt.Fprintf(&b, "| %s | HK$%s | %s | HK$%s | %s | %s |\n",
				lbl, formatMoney(g.Amount), formatShare(g.Amount, curTot),
				formatMoney(pv), formatDeltaRatio(pr, okP), formatDeltaRatio(yr, okY))
		}
		_ = prevTot
		_ = yoyTot
	}

	writeRanked := func(title string, items []analysiscore.SalesAnalysisRankedItem) {
		fmt.Fprintf(&b, "\n## %s\n\n", title)
		if len(items) == 0 {
			b.WriteString(pick("這個區塊沒有資料。", "No rows in this section.") + "\n")
			return
		}
		fmt.Fprintf(&b, "| # | %s | %s | %s |\n| ---: | --- | ---: | ---: |\n",
			pick("商品", "Product"), pick("銷售額", "Sales"), pick("銷量", "Qty"))
		for i, it := range items {
			if i >= limit {
				break
			}
			fmt.Fprintf(&b, "| %d | %s `%s` | HK$%s | %s |\n", i+1, it.Name, it.Code, formatMoney(it.Amount), formatNumber(it.Quantity))
		}
	}
	if curMemo != nil {
		writeRanked(pick("銷售額 Top 商品", "Top products by sales"), curMemo.TopAmount)
		writeRanked(pick("銷量 Top 商品", "Top products by quantity"), curMemo.TopQuantity)
	}

	if ynMemo != nil && len(ynMemo.FocusGroups) > 0 {
		b.WriteString("\n## " + pick("去年下月關注", "Focus: next month last year") + "\n\n")
		for _, fg := range ynMemo.FocusGroups {
			name := fg.Name
			if name == "" {
				name = fg.ID
			}
			fmt.Fprintf(&b, "### %s\n\n", name)
			for i, it := range fg.Sales {
				if i >= 8 {
					break
				}
				fmt.Fprintf(&b, "- %s `%s`: HK$%s (%s)\n", it.Name, it.Code, formatMoney(it.Amount), formatNumber(it.Quantity))
			}
			b.WriteByte('\n')
		}
	}

	payload := map[string]any{
		"storeId":       storeID,
		"storeLabel":    storeLabel,
		"from":          res.From,
		"to":            res.To,
		"categoryLevel": catLevel,
		"currency":      "HKD",
		"filter": map[string]any{
			"mode":             catMode,
			"excludeZeroGifts": exclGifts,
			"excludeStamps":    exclStamps,
			"categories":       categories,
		},
		"totals": res.Totals,
	}
	if curMemo != nil {
		payload["topSales"] = curMemo.TopAmount
		payload["topQuantity"] = curMemo.TopQuantity
	}
	if raw, err := json.MarshalIndent(payload, "", "  "); err == nil {
		b.WriteString("\n## " + pick("機器可讀資料", "Machine-readable data") + "\n\n```json\n")
		b.Write(raw)
		b.WriteString("\n```\n")
	}
	return b.String()
}

var _ = math.Abs
