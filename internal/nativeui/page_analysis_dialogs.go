package nativeui

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/Miku0139oao/rta-sales-client-go/desktop"
	"github.com/egoist/mygo/ui"
)

func (s *State) renderStorePickerModal(c *ui.Context, p *palette) {
	if !s.analysisStoreModal {
		return
	}
	ui.Modal(c, &s.analysisStoreModal, func() {
		q := strings.ToLower(strings.TrimSpace(s.analysisStoreSearch))
		var visible []desktop.SalesAnalysisStore
		for _, st := range s.analysisStores {
			if q == "" || strings.Contains(strings.ToLower(st.BusinessID+" "+st.Label), q) {
				visible = append(visible, st)
			}
		}

		ui.Column(c).Width(560).Gap(12).Padding(6).Children(func() {
			cardHeader(c, p,
				s.tr("選擇門店", "Select stores"),
				fmt.Sprintf("%s %d / %d", s.tr("已選", "Selected"), len(s.analysisSelected), len(s.analysisStores)),
				func() {
					if softButton(c, p, s.tr("重新整理", "Refresh"), iconRefresh, s.analysisStoresLoading || s.analysisBusy).Height(28).PaddingX(9).Clicked() {
						s.loadAnalysisStores(true)
					}
				},
			)
			ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
				searchBox(c, p, "store-search", &s.analysisStoreSearch, s.tr("篩選代碼或名稱", "Filter id or name"), 0)
				if softButton(c, p, s.tr("全選符合", "Select matches"), nil, s.analysisBusy || s.analysisStoresLoading || len(visible) == 0).Height(34).Clicked() {
					for _, st := range visible {
						s.analysisSelected[st.BusinessID] = true
					}
					s.persistAnalysisQueryContext()
				}
				if softButton(c, p, s.tr("清除符合", "Clear matches"), nil, s.analysisBusy || s.analysisStoresLoading || len(visible) == 0).Height(34).Clicked() {
					for _, st := range visible {
						delete(s.analysisSelected, st.BusinessID)
					}
					s.persistAnalysisQueryContext()
				}
			})

			if s.analysisStoresErr != "" {
				noticeBannerTone(c, p, p.bad, iconAlert, s.analysisStoresErr)
			}

			ui.Scroll(c).Height(320).FillWidth().Background(p.field).Border(1, p.line).Radius(12).Padding(8).Children(func() {
				if s.analysisStoresLoading {
					ui.Row(c).FillWidth().Padding(24).Center().Gap(8).Children(func() {
						ui.Spinner(c)
						ui.Text(c, s.tr("正在載入門店清單…", "Loading stores…")).FontSize(13.5).TextColor(p.muted)
					})
					return
				}
				if len(s.analysisStores) == 0 {
					ui.Column(c).FillWidth().Padding(24).Center().Gap(6).Children(func() {
						ui.Text(c, s.tr("此帳號沒有可用門店", "No authorized stores found")).FontSize(14).FontWeight(600).TextColor(p.ink)
						ui.Text(c, s.tr("請確認帳號設定或點擊上方「重新整理」。", "Check account credentials or click Refresh above.")).FontSize(12.5).TextColor(p.muted)
					})
					return
				}
				if len(visible) == 0 {
					ui.Column(c).FillWidth().Padding(24).Center().Children(func() {
						ui.Text(c, s.tr("沒有符合搜尋條件的門店", "No stores match your filter")).FontSize(13).TextColor(p.muted)
					})
					return
				}
				ui.Column(c).FillWidth().Gap(3).Children(func() {
					for _, st := range visible {
						checked := s.analysisSelected[st.BusinessID]
						label := fmt.Sprintf("%s — %s", st.BusinessID, st.Label)
						ui.Row(c.Key("st-row-" + st.BusinessID)).FillWidth().Height(32).PaddingX(8).Radius(8).AlignItems(ui.Center).Children(func() {
							cb := ui.Checkbox(c.Key("st-"+st.BusinessID), &checked, label)
							if s.analysisBusy {
								cb.Disabled(true)
							}
							if cb.Changed() {
								if checked {
									s.analysisSelected[st.BusinessID] = true
								} else {
									delete(s.analysisSelected, st.BusinessID)
								}
								s.persistAnalysisQueryContext()
							}
						})
					}
				})
			})
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
				ui.Text(c, fmt.Sprintf("%s %d / %d", s.tr("已選", "Selected"), len(s.analysisSelected), len(s.analysisStores))).FontSize(13).TextColor(p.muted)
				ui.Spacer(c)
				if primaryButton(c, p, s.tr("完成", "Done"), iconCheck, false).Clicked() {
					s.analysisStoreModal = false
				}
			})
		})
	})
}

func (s *State) openProductDetails(code, name string) {
	code = strings.TrimSpace(code)
	if code == "" {
		return
	}
	s.productDetailCode = code
	s.productDetailName = name
	if s.productDetailPeriod == "" {
		s.productDetailPeriod = "current"
	}
	s.productDetailOpen = true
	s.ensureProductImage(code)
	if s.analysisResult != nil && !s.analysisExpired {
		s.hydrateAllPeriods()
	}
}

func (s *State) renderProductDetailsModal(c *ui.Context, p *palette) {
	if !s.productDetailOpen || s.analysisResult == nil {
		return
	}
	guardedModal(c, &s.productDetailOpen, s.tableActionBusy, func() {
		data := buildProductDetailData(
			s.productDetailCode,
			s.productDetailName,
			s.analysisResult.Periods,
			s.analysisPeriodItems,
			s.productDetailPeriod,
			s.settings.Locale,
		)
		// Reflect per-period hydration failures in status labels (matching Wails ProductDetailsDialog).
		failedStatus := s.tr("載入失敗", "Failed")
		for i := range data.PeriodRows {
			if _, failed := s.analysisHydrationFailures[data.PeriodRows[i].Key]; failed {
				data.PeriodRows[i].Status = failedStatus
			}
		}
		if _, failed := s.analysisHydrationFailures["current"]; failed {
			data.CurrentStatus = failedStatus
			data.Loading = false
		}
		if _, failed := s.analysisHydrationFailures[s.productDetailPeriod]; failed {
			data.Loading = false
		}
		detailContext := append([]string(nil), s.currentDataContext("")...)
		detailContext = append(detailContext,
			fmt.Sprintf("%s: %s", s.tr("商品代碼", "Code"), data.Code),
			fmt.Sprintf("%s: %s", s.tr("商品名稱", "Product"), data.Name),
			s.tr("詳情顯示該商品編碼於分析範圍內的完整期間與門店資料（不套用分類篩選）。",
				"Shows full period and store figures for this SKU within the report (category filters excluded)."),
		)
		if s.analysisResult.Pending || s.hasHydrationFailures() {
			detailContext = append(detailContext, s.tr("部分資料", "Partial data"))
		}
		ui.Column(c).Width(860).MaxHeight(640).Gap(12).Padding(6).Children(func() {
			imgState := s.productImageState(strings.TrimSpace(s.analysisProfileID), s.productImageStoreID(), data.Code)
			title := data.Name
			if (title == "" || title == data.Code) && strings.TrimSpace(imgState.result.GoodsName) != "" {
				title = strings.TrimSpace(imgState.result.GoodsName)
			}
			if title == "" {
				title = data.Code
			}
			brand := data.Brand
			if brand == "" {
				brand = strings.TrimSpace(imgState.result.Brand)
			}
			sub := data.Code
			if brand != "" {
				sub = fmt.Sprintf("%s · %s", data.Code, brand)
			}
			if spec := strings.TrimSpace(imgState.result.Spec); spec != "" {
				sub += " · " + spec
			}
			ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Children(func() {
				s.renderProductThumbnail(c, p, data.Code)
				ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
					ui.Text(c, title).FontSize(15).Bold().TextColor(p.ink).SingleLine().Role(ui.RoleHeading)
					if sub != "" {
						ui.Text(c, sub).FontSize(12.5).TextColor(p.muted).SingleLine()
					}
				})
				if data.Loading {
					ui.Spinner(c)
				}
				if softButton(c, p, s.tr("關閉", "Close"), nil, s.tableActionBusy).Height(30).Clicked() {
					s.productDetailOpen = false
				}
			})

			// Pending / failure / loading banners (Wails ProductDetailsDialog parity)
			if s.analysisResult.Pending {
				noticeBannerTone(c, p, p.info, iconInfo, s.tr("正在補充比較期間資料，部分數值尚未就緒。", "Loading comparison periods; some values are not ready yet."))
			}
			if s.hasHydrationFailures() && !s.analysisExpired {
				s.renderHydrationFailuresBanner(c, p, "pd-items-fail")
			} else if data.Loading {
				noticeBannerTone(c, p, p.info, iconInfo, s.tr("正在補充其他期間的商品明細，缺少數值不代表零銷售。", "Loading item details for other periods; missing values are not zero sales."))
			}
			curAmt := "-"
			if data.CurrentAmount != nil {
				curAmt = formatMoney(*data.CurrentAmount)
			}
			curQty := "-"
			if data.CurrentQty != nil {
				curQty = formatNumber(*data.CurrentQty)
			}
			vsPrev := "-"
			vsTone := p.info
			if data.VsPrevious != nil {
				vsPrev = formatDeltaRatio(*data.VsPrevious, true)
				if *data.VsPrevious < 0 {
					vsTone = p.bad
				} else {
					vsTone = p.good
				}
			}
			coverageStr := fmt.Sprintf("- / %d", data.StoresTotal)
			if data.StoresWithSales != nil {
				coverageStr = fmt.Sprintf("%d / %d", *data.StoresWithSales, data.StoresTotal)
			}
			// Compact flat 4-column metric strip (avoids oversized nested KPI cards inside modal)
			metricItems := []struct {
				label, value, sub string
				valColor          ui.Color
			}{
				{s.tr("本期淨銷售", "Current Net Sales"), curAmt, data.CurrentStatus, p.ink},
				{s.tr("本期淨數量", "Current Qty"), curQty, fmt.Sprintf("%s ~ %s", data.CurrentFrom, data.CurrentTo), p.ink},
				{s.tr("較上期", "vs Previous"), vsPrev, data.CurrentLabel, vsTone.ink},
				{s.tr("有銷售門店", "Stores with sales"), coverageStr, s.tr("依所選期間", "Selected period"), p.ink},
			}
			if vsPrev == "-" {
				metricItems[2].valColor = p.muted
			}
			ui.Row(c).FillWidth().Padding(10, 4, 10, 4).Radius(10).Background(p.panelInset).Border(1, p.subtleLine).AlignItems(ui.Stretch).Children(func() {
				for i, mi := range metricItems {
					if i > 0 {
						ui.Box(c).Width(1).Background(p.subtleLine).Margin(4, 0, 4, 0).Shrink(0)
					}
					ui.Column(c).Grow(1).Basis(0).MinWidth(0).Padding(0, 14, 0, 14).Gap(2).Children(func() {
						ui.Text(c, mi.label).FontSize(12.5).FontWeight(500).TextColor(p.muted).SingleLine()
						ui.Text(c, mi.value).FontSize(18.5).Bold().TextColor(mi.valColor).SingleLine().FontFeatures("tnum")
						ui.Text(c, mi.sub).FontSize(12.5).TextColor(p.muted).SingleLine().FontFeatures("tnum")
					})
				}
			})
			ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
				ui.Text(c, s.tr("詳情顯示該商品編碼於分析範圍內的完整期間與門店資料（不套用分類篩選）。",
					"Shows full period and store figures for this SKU within the report (category filters excluded).")).
					FontSize(12.5).TextColor(p.muted).Grow(1).MinWidth(0)
				if softButton(c.Key("pd-copy-tsv"), p, s.tr("複製期間摘要", "Copy periods"), iconFileText, len(data.PeriodRows) == 0 || data.Loading).Height(28).PaddingX(9).Clicked() {
					s.copyTableTSV(buildProductDetailPeriodTable(data, s.settings.Locale))
				}
				if softButton(c.Key("pd-export-xlsx"), p, s.tr("匯出 Excel", "Export Excel"), iconExcel, len(data.PeriodRows) == 0 || data.Loading || s.hasHydrationFailures() || s.tableActionBusy).Height(28).PaddingX(9).Clicked() {
					safeCode := sanitizeExportFileSegment(data.Code)
					s.exportViewTablesExcel("product-"+safeCode, []analysisTable{
						buildProductDetailPeriodTable(data, s.settings.Locale),
						buildProductDetailStoreTable(data, s.settings.Locale),
					}, detailContext)
				}
			})

			// Per-period summary table
			ui.Text(c, s.tr("各期間銷售摘要", "Period Summary")).FontSize(14).Bold().TextColor(p.ink)
			pRows := append([]productDetailPeriodRow(nil), data.PeriodRows...)
			if s.productDetailPeriodSort.Column != "" {
				sort.SliceStable(pRows, func(i, j int) bool {
					a, b := pRows[i], pRows[j]
					var less bool
					switch s.productDetailPeriodSort.Column {
					case "period":
						less = a.Label < b.Label
					case "amt":
						less = a.Amount < b.Amount
					case "qty":
						less = a.Quantity < b.Quantity
					case "ret":
						less = a.Returns < b.Returns
					default:
						less = a.From < b.From
					}
					if s.productDetailPeriodSort.Descending {
						return !less
					}
					return less
				})
			}
			pCols := []ui.TableColumn{
				{ID: "period", Title: s.tr("期間", "Period"), Width: 140, Sortable: true},
				{ID: "from", Title: s.tr("區間", "Range"), Sortable: true},
				{ID: "amt", Title: s.tr("淨銷售額", "Net Sales"), Width: 112, Align: ui.End, Sortable: true},
				{ID: "qty", Title: s.tr("淨數量", "Net Qty"), Width: 84, Align: ui.End, Sortable: true},
				{ID: "ret", Title: s.tr("退貨", "Returns"), Width: 96, Align: ui.End, Sortable: true},
				{ID: "vs", Title: s.tr("較上期", "vs Prev"), Width: 88, Align: ui.End},
				{ID: "status", Title: s.tr("狀態", "Status"), Width: 84, Align: ui.Center},
			}
			s.productDetailPeriodList.Sort = &s.productDetailPeriodSort
			ui.Table(c.Key("pd-periods"), &s.productDetailPeriodList, pCols, len(pRows), func(row, col int) {
				r := pRows[row]
				switch col {
				case 0:
					ui.Text(c, r.Label).FontSize(13).FontWeight(500).TextColor(p.ink).SingleLine()
				case 1:
					ui.Text(c, fmt.Sprintf("%s ~ %s", r.From, r.To)).FontSize(12.5).TextColor(p.muted).SingleLine().FontFeatures("tnum")
				case 2:
					if r.HasData {
						ui.Text(c, formatMoney(r.Amount)).FontSize(13).FontWeight(600).TextColor(p.ink).SingleLine().FontFeatures("tnum")
					} else {
						ui.Text(c, "-").TextColor(p.muted)
					}
				case 3:
					if r.HasData {
						ui.Text(c, formatNumber(r.Quantity)).FontSize(13).TextColor(p.body).SingleLine().FontFeatures("tnum")
					} else {
						ui.Text(c, "-").TextColor(p.muted)
					}
				case 4:
					if r.HasData {
						ui.Text(c, formatMoney(r.Returns)).FontSize(12.5).TextColor(p.muted).SingleLine().FontFeatures("tnum")
					} else {
						ui.Text(c, "-").TextColor(p.muted)
					}
				case 5:
					if r.VsPrevious != nil {
						ui.Text(c, formatDeltaRatio(*r.VsPrevious, true)).FontSize(12.5).TextColor(deltaColor(p, *r.VsPrevious, true)).SingleLine().FontFeatures("tnum")
					} else {
						ui.Text(c, "-").TextColor(p.muted)
					}
				case 6:
					ui.Text(c, r.Status).FontSize(12.5).TextColor(p.muted).SingleLine()
				}
			}).Height(168).FillWidth()

			// Per-store table with period selector
			ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Wrap().Children(func() {
				ui.Text(c, s.tr("門店明細：", "By store:")).FontSize(14).Bold().TextColor(p.ink)
				for _, per := range s.analysisResult.Periods {
					if choiceChip(c.Key("pd-per-"+per.Key), p, periodDisplayLabel(per, s.settings.Locale), s.productDetailPeriod == per.Key, false).Clicked() {
						s.productDetailPeriod = per.Key
					}
				}
			})

			sRows := append([]productDetailStoreRow(nil), data.StoreRows...)
			sSort := s.productDetailStoreSort
			sort.SliceStable(sRows, func(i, j int) bool {
				a, b := sRows[i], sRows[j]
				var less bool
				switch sSort.Column {
				case "id":
					less = a.StoreID < b.StoreID
				case "name":
					less = a.StoreLabel < b.StoreLabel
				case "qty":
					less = a.Quantity < b.Quantity
				case "gross":
					less = a.Gross < b.Gross
				case "ret":
					less = a.Returns < b.Returns
				default:
					less = a.Amount < b.Amount
				}
				if sSort.Descending {
					return !less
				}
				return less
			})
			sCols := []ui.TableColumn{
				{ID: "id", Title: s.tr("代碼", "ID"), Width: 76, Sortable: true},
				{ID: "name", Title: s.tr("門店名稱", "Store"), Sortable: true},
				{ID: "amt", Title: s.tr("淨銷售額", "Net Sales"), Width: 112, Align: ui.End, Sortable: true},
				{ID: "qty", Title: s.tr("淨數量", "Qty"), Width: 82, Align: ui.End, Sortable: true},
				{ID: "gross", Title: s.tr("銷售額", "Gross"), Width: 102, Align: ui.End, Sortable: true},
				{ID: "ret", Title: s.tr("退貨", "Returns"), Width: 92, Align: ui.End, Sortable: true},
				{ID: "status", Title: s.tr("狀態", "Status"), Width: 86, Align: ui.Center},
			}
			s.productDetailStoreList.Sort = &s.productDetailStoreSort
			ui.Table(c.Key("pd-stores"), &s.productDetailStoreList, sCols, len(sRows), func(row, col int) {
				r := sRows[row]
				switch col {
				case 0:
					ui.Text(c, r.StoreID).FontSize(12.5).TextColor(p.muted).SingleLine().FontFeatures("tnum")
				case 1:
					ui.Text(c, r.StoreLabel).FontSize(13).FontWeight(500).TextColor(p.ink).SingleLine()
				case 2:
					if r.HasData {
						ui.Text(c, formatMoney(r.Amount)).FontSize(13).FontWeight(600).TextColor(p.ink).SingleLine().FontFeatures("tnum")
					} else {
						ui.Text(c, "-").TextColor(p.muted)
					}
				case 3:
					if r.HasData {
						ui.Text(c, formatNumber(r.Quantity)).FontSize(12.5).TextColor(p.body).SingleLine().FontFeatures("tnum")
					} else {
						ui.Text(c, "-").TextColor(p.muted)
					}
				case 4:
					if r.HasData {
						ui.Text(c, formatMoney(r.Gross)).FontSize(12.5).TextColor(p.body).SingleLine().FontFeatures("tnum")
					} else {
						ui.Text(c, "-").TextColor(p.muted)
					}
				case 5:
					if r.HasData {
						ui.Text(c, formatMoney(r.Returns)).FontSize(12.5).TextColor(p.muted).SingleLine().FontFeatures("tnum")
					} else {
						ui.Text(c, "-").TextColor(p.muted)
					}
				case 6:
					ui.Text(c, r.Status).FontSize(12.5).TextColor(p.muted).SingleLine()
				}
			}).Height(200).FillWidth()
		})
	})
}

func (s *State) presetFilterLabels(pr AnalysisPreset) []string {
	var labels []string
	if q := strings.TrimSpace(pr.Search); q != "" {
		labels = append(labels, fmt.Sprintf("%s: %s", s.tr("搜尋", "Search"), q))
	}
	if gid := strings.TrimSpace(pr.GroupID); gid != "" {
		name := s.tr("找不到群組", "Missing group")
		for _, g := range s.manGroups {
			if g.ID == gid {
				name = g.Name
				break
			}
		}
		labels = append(labels, name)
	}
	for lvl := range 5 {
		for _, v := range pr.Facets[lvl] {
			labels = append(labels, fmt.Sprintf("%s: %s", categoryLevelName(s.settings.Locale, lvl), v))
		}
	}
	return labels
}

func (s *State) reloadPresetsFromDisk() {
	list, err := loadPresets(desktop.DataRoot(s.app))
	if err != nil {
		s.presetLoadFailed = true
		s.presetLoadErr = formatPresetError(s.settings.Locale, err)
		return
	}
	s.analysisPresets = list
	s.presetLoadFailed = false
	s.presetLoadErr = ""
	if len(list) > 0 && s.presetSelectedID == "" {
		s.presetSelectedID = list[0].ID
	}
}

func (s *State) renderPresetsModal(c *ui.Context, p *palette) {
	if !s.presetsModalOpen {
		return
	}
	if s.presetSelectedID == "" && len(s.analysisPresets) > 0 {
		s.presetSelectedID = s.analysisPresets[0].ID
	}
	var selected *AnalysisPreset
	for i := range s.analysisPresets {
		if s.analysisPresets[i].ID == s.presetSelectedID {
			selected = &s.analysisPresets[i]
			break
		}
	}
	guardedModal(c, &s.presetsModalOpen, s.presetBusy, func() {
		ui.Column(c).Width(740).MaxHeight(680).Gap(12).Padding(6).Children(func() {
			cardHeader(c, p,
				s.tr("常用查詢範本", "Query Presets"),
				fmt.Sprintf("%d / %d", len(s.analysisPresets), maxAnalysisPresets),
				func() {
					if softButton(c, p, s.tr("關閉", "Close"), nil, s.presetBusy).Height(28).Clicked() {
						s.presetsModalOpen = false
					}
				},
			)
			if s.presetLoadErr != "" {
				ui.Row(c).FillWidth().Padding(8, 12, 8, 12).Gap(10).Radius(10).AlignItems(ui.Center).
					Background(p.warn.background).Border(1, p.warn.dot.Alpha(0.28)).Children(func() {
					ui.Icon(c, iconAlert).Size(15, 15).TextColor(p.warn.ink).Shrink(0)
					ui.Text(c, s.presetLoadErr).FontSize(12.5).TextColor(p.warn.ink).Grow(1).MinWidth(0)
					if softButton(c.Key("pr-retry-read"), p, s.tr("重新讀取", "Retry"), iconRefresh, s.presetBusy).Height(28).Clicked() {
						s.reloadPresetsFromDisk()
					}
				})
			}
			if s.presetErr != "" {
				s.errorNoticeWithDetails(c, p, "preset-err-notice", s.presetErr)
			}
			if s.presetNotice != "" {
				noticeBannerTone(c, p, p.good, iconCheck, s.presetNotice)
			}

			ui.Scroll(c.Key("presets-modal-scroll")).Grow(1).MinHeight(0).MaxHeight(560).FillWidth().Children(func() {
				ui.Column(c).FillWidth().Gap(12).Padding(0, 4, 4, 0).Children(func() {
					// Save/update form
					surfaceCard(c, p).FillWidth().Padding(12, 14, 12, 14).Gap(8).Children(func() {
						ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
							nameIn := ui.TextInput(c.Key("preset-name"), &s.presetNameInput).
								Placeholder(s.tr("範本名稱（1–60 字）", "Preset name (1–60 chars)")).
								Disabled(s.presetBusy || s.presetLoadFailed).
								Grow(1).MinWidth(180)
							if nameIn.Submitted() && !s.presetBusy && !s.presetLoadFailed && len(s.analysisSelected) > 0 {
								s.saveCurrentPreset()
							}
							segmentedControl(c, p, "preset-month-mode", s.tr("月份模式", "Month mode"), &s.presetMonthMode,
								[]string{s.tr("固定", "Fixed"), s.tr("本月", "Current"), s.tr("上月", "Previous")}, 66)
							btnLbl := s.tr("儲存目前條件", "Save current")
							if s.presetEditID != "" {
								btnLbl = s.tr("更新範本", "Update")
							}
							if primaryButton(c, p, btnLbl, iconBookmark, s.presetBusy || s.presetLoadFailed || len(s.analysisSelected) == 0).Height(34).Clicked() {
								s.saveCurrentPreset()
							}
							if s.presetEditID != "" {
								if ghostButton(c, p, s.tr("取消編輯", "Cancel edit"), nil, s.presetBusy).Height(30).Clicked() {
									s.presetEditID = ""
									s.presetNameInput = ""
									s.presetRecipePDF = true
									s.presetRecipeExcel = true
									s.presetRecipeAI = false
									s.presetRecipePerStore = false
								}
							}
						})
						ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Wrap().Children(func() {
							ui.Text(c, s.tr("一鍵流程輸出（ZIP）：", "Workflow outputs (ZIP):")).FontSize(12.5).FontWeight(600).TextColor(p.body)
							ui.Checkbox(c.Key("pr-wf-pdf"), &s.presetRecipePDF, "PDF").Disabled(s.presetBusy)
							ui.Checkbox(c.Key("pr-wf-xlsx"), &s.presetRecipeExcel, "Excel").Disabled(s.presetBusy)
							ui.Checkbox(c.Key("pr-wf-ai"), &s.presetRecipeAI, s.tr("AI 簡報 (.md)", "AI briefing (.md)")).Disabled(s.presetBusy)
							ui.Checkbox(c.Key("pr-wf-perstore"), &s.presetRecipePerStore, s.tr("含各門店檔案", "Per-store files")).Disabled(s.presetBusy)
						})
						if !s.presetRecipePDF && !s.presetRecipeExcel && !s.presetRecipeAI {
							ui.Text(c, s.tr("請至少勾選一種輸出格式（PDF / Excel / AI）。", "Select at least one output format (PDF / Excel / AI).")).FontSize(12.5).TextColor(p.bad.ink)
						}
					})

					// Selected preset summary + separate rename / update / delete confirmations (Wails parity)
					if selected != nil {
						pr := *selected
						surfaceCard(c, p).FillWidth().Padding(12, 14, 12, 14).Gap(8).Children(func() {
							profLabel := pr.ProfileName
							if profLabel == "" {
								profLabel = pr.ProfileID
							}
							perLbl := resolvePresetMonth(pr, time.Now())
							if pr.PeriodMode == analysisModeMonth && pr.MonthMode != "fixed" {
								if pr.MonthMode == "current" {
									perLbl = fmt.Sprintf("%s · %s", s.tr("本月", "Current month"), perLbl)
								} else {
									perLbl = fmt.Sprintf("%s · %s", s.tr("上月", "Previous month"), perLbl)
								}
							} else if pr.PeriodMode != analysisModeMonth {
								perLbl = fmt.Sprintf("%s — %s", pr.From, pr.To)
								if pr.PeriodMode == analysisModeWeek {
									perLbl += " · " + s.tr("週比較", "Week compare")
								}
							}
							ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
								ui.Text(c, pr.Name).FontSize(14.5).Bold().TextColor(p.ink).Grow(1)
								countPill(c, p, pr.effectiveWorkflow().summaryLabel(s.settings.Locale), true)
							})
							ui.Text(c, fmt.Sprintf("%s · %s", profLabel, perLbl)).FontSize(12.5).TextColor(p.body)
							ui.Text(c, fmt.Sprintf("%s: %d (%s)", s.tr("門店", "Stores"), len(pr.StoreIDs), strings.Join(pr.StoreIDs, ", "))).FontSize(12.5).TextColor(p.muted)
							if pr.LastUsedAt > 0 {
								tStr := time.UnixMilli(pr.LastUsedAt).Local().Format("2006/01/02 15:04")
								if s.settings.Locale == "en" {
									tStr = time.UnixMilli(pr.LastUsedAt).Local().Format("2006-01-02 15:04")
								}
								ui.Text(c, fmt.Sprintf("%s: %s", s.tr("上次使用", "Last used"), tStr)).FontSize(12.5).TextColor(p.muted)
							}
							if fLabels := s.presetFilterLabels(pr); len(fLabels) > 0 {
								ui.Text(c, fmt.Sprintf("%s (%d): %s", s.tr("篩選條件", "Filters"), len(fLabels), strings.Join(fLabels, " · "))).FontSize(12.5).TextColor(p.muted)
							} else {
								ui.Text(c, s.tr("無額外篩選條件", "No additional filters")).FontSize(12.5).TextColor(p.muted)
							}
							ui.Row(c).FillWidth().Gap(6).Wrap().Children(func() {
								if primaryButton(c.Key("pr-sel-wf"), p, s.tr("執行流程 ZIP", "Run ZIP"), iconDownload, s.presetBusy || s.analysisBusy || s.workflowRunning).Height(28).PaddingX(9).Clicked() {
									s.presetsModalOpen = false
									s.runPresetWorkflow(pr)
								}
								if softButton(c.Key("pr-sel-apply"), p, s.tr("套用條件", "Apply"), nil, s.presetBusy || s.presetLoadFailed).Height(28).PaddingX(9).Clicked() {
									s.stagePresetAsync(pr, func(errMsg string) {
										if errMsg != "" {
											s.presetErr = errMsg
										} else {
											s.presetsModalOpen = false
										}
									})
								}
								if softButton(c.Key("pr-sel-run"), p, s.tr("立即查詢", "Run now"), iconPlay, s.presetBusy || s.analysisBusy).Height(28).PaddingX(9).Clicked() {
									if errMsg := s.validatePresetStage(pr); errMsg != "" {
										s.presetErr = errMsg
									} else {
										s.applyPreset(pr, true)
										s.presetsModalOpen = false
									}
								}
								if softButton(c.Key("pr-sel-ren"), p, s.tr("重新命名", "Rename"), nil, s.presetBusy || s.presetLoadFailed).Height(28).PaddingX(9).Clicked() {
									s.presetAction = "rename"
									s.presetRenameName = pr.Name
									s.presetErr = ""
									s.presetNotice = ""
								}
								if softButton(c.Key("pr-sel-upd"), p, s.tr("覆寫條件", "Update"), nil, s.presetBusy || s.presetLoadFailed || len(s.analysisSelected) == 0).Height(28).PaddingX(9).Clicked() {
									s.presetAction = "update"
									s.presetErr = ""
									s.presetNotice = ""
								}
								if dangerButton(c.Key("pr-sel-del"), p, s.tr("刪除", "Delete"), nil, s.presetBusy || s.presetLoadFailed).Height(28).PaddingX(9).Clicked() {
									s.presetAction = "delete"
									s.presetErr = ""
									s.presetNotice = ""
								}
							})
							if s.presetAction != "" {
								ui.Column(c.Key("pr-confirm-box")).FillWidth().Padding(10, 12, 10, 12).Gap(8).Radius(10).Background(p.field).Border(1, p.line).Children(func() {
									switch s.presetAction {
									case "rename":
										renIn := ui.TextInput(c.Key("preset-rename-input"), &s.presetRenameName).
											Placeholder(s.tr("輸入新名稱（1–60 字）", "New preset name (1–60 chars)")).
											Disabled(s.presetBusy)
										if renIn.Submitted() && !s.presetBusy {
											s.confirmPresetAction(pr)
										}
									case "update":
										ui.Text(c, fmt.Sprintf(s.tr("確定要以目前的查詢條件覆寫「%s」？", "Overwrite \"%s\" with the current query and filters?"), pr.Name)).FontSize(12.5).TextColor(p.ink)
									case "delete":
										ui.Text(c, fmt.Sprintf(s.tr("確定要刪除「%s」？", "Delete preset \"%s\"?"), pr.Name)).FontSize(12.5).TextColor(p.bad.ink)
									}
									ui.Row(c).FillWidth().Gap(8).Justify(ui.End).Children(func() {
										if ghostButton(c.Key("pr-act-cancel"), p, s.tr("取消", "Cancel"), nil, s.presetBusy).Height(28).Clicked() {
											s.presetAction = ""
											s.presetErr = ""
										}
										if s.presetAction == "delete" {
											if dangerButton(c.Key("pr-act-confirm"), p, s.tr("確認刪除", "Confirm"), nil, s.presetBusy).Height(28).Clicked() {
												s.confirmPresetAction(pr)
											}
										} else {
											if primaryButton(c.Key("pr-act-confirm"), p, s.tr("確認", "Confirm"), iconCheck, s.presetBusy).Height(28).Clicked() {
												s.confirmPresetAction(pr)
											}
										}
									})
								})
							}
						})
					}

					// Saved presets list
					ui.Scroll(c).Height(220).FillWidth().Background(p.field).Border(1, p.line).Radius(12).Padding(8).Children(func() {
						if len(s.analysisPresets) == 0 {
							ui.Column(c).FillWidth().Padding(24).Center().Children(func() {
								ui.Text(c, s.tr("尚未儲存任何查詢範本", "No presets saved yet")).FontSize(13).TextColor(p.muted)
							})
							return
						}
						ui.Column(c).FillWidth().Gap(6).Children(func() {
							for _, pr := range s.analysisPresets {
								row := ui.Row(c.Key("pr-row-"+pr.ID)).FillWidth().Padding(8, 10, 8, 10).Gap(8).Radius(10).Background(p.card).AlignItems(ui.Center)
								if pr.ID == s.presetSelectedID {
									row.Border(1, p.accent)
								} else {
									row.Border(1, p.line)
								}
								row.Children(func() {
									pinIcon := iconStar
									pinLabel := s.tr("釘選範本", "Pin preset")
									pinFg := p.muted
									if pr.Pinned {
										pinIcon = iconStarFilled
										pinLabel = s.tr("取消釘選", "Unpin preset")
										pinFg = p.accent
									}
									pinBtn := pressable(ui.ButtonBase(c.Key("pr-pin-"+pr.ID)), 0.90).
										Label(pinLabel).
										Tooltip(pinLabel).
										Disabled(s.presetBusy || s.presetLoadFailed).
										Size(30, 30).
										Radius(15).
										Center().
										Shrink(0)
									phov := progress(pinBtn, "hover", pinBtn.Hovered() && !s.presetBusy && !s.presetLoadFailed, fadeMotion)
									pinBtn.Background(p.hover.Alpha(phov)).Children(func() {
										ui.Icon(c, pinIcon).Size(15, 15).TextColor(pinFg)
									})
									if pinBtn.Clicked() {
										next, err := togglePresetPin(s.analysisPresets, pr.ID)
										if err != nil {
											s.presetErr = formatPresetError(s.settings.Locale, err)
										} else {
											s.analysisPresets = next
											s.presetErr = ""
											if err := savePresets(desktop.DataRoot(s.app), s.analysisPresets); err != nil {
												s.presetErr = formatPresetError(s.settings.Locale, err)
											}
										}
									}
									selBtn := ui.ButtonBase(c.Key("pr-sel-" + pr.ID)).Grow(1).MinWidth(0).Justify(ui.Start).AlignItems(ui.Start)
									if selBtn.Clicked() {
										s.presetSelectedID = pr.ID
										s.presetAction = ""
										s.presetErr = ""
										s.presetNotice = ""
									}
									selBtn.Children(func() {
										ui.Column(c).FillWidth().MinWidth(0).Gap(1).Children(func() {
											ui.Text(c, pr.Name).FontSize(13.5).FontWeight(600).TextColor(p.ink).SingleLine()
											meta := fmt.Sprintf("%s · %d %s · %s", pr.Month, len(pr.StoreIDs), s.tr("店", "stores"), pr.effectiveWorkflow().summaryLabel(s.settings.Locale))
											if pr.PeriodMode != analysisModeMonth {
												meta = fmt.Sprintf("%s~%s · %d %s · %s", pr.From, pr.To, len(pr.StoreIDs), s.tr("店", "stores"), pr.effectiveWorkflow().summaryLabel(s.settings.Locale))
											}
											ui.Text(c, meta).FontSize(12.5).TextColor(p.muted).SingleLine()
										})
									})
									if softButton(c.Key("pr-apply-"+pr.ID), p, s.tr("套用", "Apply"), nil, s.presetBusy || s.presetLoadFailed).Height(28).PaddingX(9).Clicked() {
										s.presetSelectedID = pr.ID
										s.stagePresetAsync(pr, func(errMsg string) {
											if errMsg != "" {
												s.presetErr = errMsg
											} else {
												s.presetsModalOpen = false
											}
										})
									}
									if primaryButton(c.Key("pr-wf-"+pr.ID), p, s.tr("執行流程 ZIP", "Run ZIP"), iconDownload, s.presetBusy || s.analysisBusy || s.workflowRunning).Height(28).PaddingX(9).Clicked() {
										s.presetsModalOpen = false
										s.runPresetWorkflow(pr)
									}
								})
							}
						})
					})
				})
			})
		})
	})
}

func (s *State) currentPresetDraft(id, name string) AnalysisPreset {
	mm := "fixed"
	switch s.presetMonthMode {
	case 1:
		mm = "current"
	case 2:
		mm = "previous"
	}
	storeIDs := make([]string, 0, len(s.analysisSelected))
	for sid, ok := range s.analysisSelected {
		if ok {
			storeIDs = append(storeIDs, sid)
		}
	}
	sort.Strings(storeIDs)
	var facets [5][]string
	for lvl := range 5 {
		for v := range s.analysisFacets[lvl] {
			facets[lvl] = append(facets[lvl], v)
		}
		sort.Strings(facets[lvl])
	}
	profName := ""
	for _, pr := range s.profiles {
		if pr.ID == s.analysisProfileID {
			profName = pr.DisplayName
			break
		}
	}
	wf := ReportWorkflow{
		PDF:      s.presetRecipePDF,
		Excel:    s.presetRecipeExcel,
		AI:       s.presetRecipeAI,
		PerStore: s.presetRecipePerStore,
	}
	mode := s.analysisMode
	if mm != "fixed" {
		mode = analysisModeMonth
	}
	return AnalysisPreset{
		ID:          id,
		Name:        name,
		ProfileID:   s.analysisProfileID,
		ProfileName: profName,
		PeriodMode:  mode,
		MonthMode:   mm,
		Month:       s.analysisMonth,
		From:        s.analysisFrom,
		To:          s.analysisTo,
		StoreIDs:    storeIDs,
		Search:      s.analysisGlobalSearchApplied,
		GroupID:     s.analysisGroupID,
		CatLevel:    s.analysisCatLevel,
		Facets:      facets,
		ExclGifts:   s.analysisExclGifts,
		ExclStamps:  s.analysisExclStamps,
		Workflow:    &wf,
	}
}

func (s *State) confirmPresetAction(target AnalysisPreset) {
	s.presetErr = ""
	s.presetNotice = ""
	switch s.presetAction {
	case "delete":
		next := deletePresetByID(s.analysisPresets, target.ID)
		if err := savePresets(desktop.DataRoot(s.app), next); err != nil {
			s.presetErr = formatPresetError(s.settings.Locale, err)
			return
		}
		s.analysisPresets = next
		s.presetAction = ""
		if len(next) > 0 {
			s.presetSelectedID = next[0].ID
		} else {
			s.presetSelectedID = ""
		}
		s.presetNotice = s.tr("已刪除範本。", "Preset deleted.")
	case "rename":
		draft := target
		draft.Name = s.presetRenameName
		next, _, err := putPreset(s.analysisPresets, draft)
		if err != nil {
			s.presetErr = formatPresetError(s.settings.Locale, err)
			return
		}
		if err := savePresets(desktop.DataRoot(s.app), next); err != nil {
			s.presetErr = formatPresetError(s.settings.Locale, err)
			return
		}
		s.analysisPresets = next
		s.presetAction = ""
		s.presetNotice = s.tr("已重新命名範本。", "Preset renamed.")
	case "update":
		draft := s.currentPresetDraft(target.ID, target.Name)
		next, _, err := putPreset(s.analysisPresets, draft)
		if err != nil {
			s.presetErr = formatPresetError(s.settings.Locale, err)
			return
		}
		if err := savePresets(desktop.DataRoot(s.app), next); err != nil {
			s.presetErr = formatPresetError(s.settings.Locale, err)
			return
		}
		s.analysisPresets = next
		s.presetAction = ""
		s.presetNotice = s.tr("已更新範本條件。", "Preset updated.")
	}
}

func (s *State) saveCurrentPreset() {
	draft := s.currentPresetDraft(s.presetEditID, s.presetNameInput)
	next, saved, err := putPreset(s.analysisPresets, draft)
	if err != nil {
		s.presetErr = formatPresetError(s.settings.Locale, err)
		return
	}
	if err := savePresets(desktop.DataRoot(s.app), next); err != nil {
		s.presetErr = formatPresetError(s.settings.Locale, err)
		return
	}
	s.analysisPresets = next
	s.presetSelectedID = saved.ID
	s.presetErr = ""
	s.presetNameInput = ""
	s.presetEditID = ""
	s.presetNotice = s.tr("已儲存範本。", "Preset saved.")
}

func (s *State) markPresetUsed(id string) {
	if id == "" {
		return
	}
	nowMS := time.Now().UnixMilli()
	changed := false
	for i := range s.analysisPresets {
		if s.analysisPresets[i].ID == id {
			s.analysisPresets[i].LastUsedAt = nowMS
			changed = true
		}
	}
	if changed {
		_ = savePresets(desktop.DataRoot(s.app), s.analysisPresets)
	}
}

func (s *State) validatePresetStage(pr AnalysisPreset) string {
	if s.analysisBusy || s.exportBusy || s.workflowRunning {
		return s.tr("目前有工作正在執行，無法套用範本。", "Cannot apply preset while a task is running.")
	}
	if len(s.profiles) > 0 {
		found := false
		for _, prof := range s.profiles {
			if prof.ID == pr.ProfileID {
				found = true
				break
			}
		}
		if !found {
			return s.tr("找不到此範本使用的帳號設定檔。", "The account used by this preset is no longer available.")
		}
	}
	if gid := strings.TrimSpace(pr.GroupID); gid != "" {
		found := false
		for _, g := range s.manGroups {
			if g.ID == gid {
				found = true
				break
			}
		}
		if !found {
			return s.tr("找不到此範本使用的推廣群組。", "The promoter group used by this preset is no longer available.")
		}
	}
	return ""
}

func (s *State) applyStagedPresetWithStores(pr AnalysisPreset, listed []desktop.SalesAnalysisStore) string {
	avail := make(map[string]bool, len(listed))
	for _, st := range listed {
		avail[st.BusinessID] = true
	}
	var validIDs, skipped []string
	for _, id := range pr.StoreIDs {
		if len(listed) == 0 || avail[id] {
			validIDs = append(validIDs, id)
		} else {
			skipped = append(skipped, id)
		}
	}
	if len(validIDs) == 0 {
		return s.tr("此範本的門店在目前帳號皆不可用。", "None of the preset's stores are available for this account.")
	}
	if s.beforePresetQuery == nil {
		d := s.captureQueryDraft()
		s.beforePresetQuery = &d
	}
	if pr.ProfileID != "" {
		s.analysisProfileID = pr.ProfileID
	}
	if len(listed) > 0 {
		s.analysisStores = listed
	}
	s.analysisStoreSearch = ""
	s.analysisMode = pr.PeriodMode
	s.analysisMonth = resolvePresetMonth(pr, time.Now())
	if pr.From != "" {
		s.analysisFrom = pr.From
	}
	if pr.To != "" {
		s.analysisTo = pr.To
	}
	s.analysisSelected = make(map[string]bool, len(validIDs))
	for _, id := range validIDs {
		s.analysisSelected[id] = true
	}
	cp := pr
	s.stagedPreset = &cp
	if len(skipped) > 0 {
		s.presetWarning = fmt.Sprintf(
			s.tr("已略過 %d 間不可用門店：%s。請確認剩餘門店後再分析。", "Skipped %d unavailable stores: %s. Check the remaining selection before running."),
			len(skipped), strings.Join(skipped, ", "),
		)
	} else {
		s.presetWarning = ""
	}
	s.analysisErr = ""
	s.persistAnalysisQueryContext()
	return ""
}

// stagePresetAsync mirrors Wails AnalysisPage.svelte stagePreset(): validates
// profile & promoter group, reloads stores, drops unavailable store IDs with a
// warning, snapshots beforePresetQuery, and defers filter application until run.
func (s *State) stagePresetAsync(pr AnalysisPreset, onDone func(errMsg string)) {
	if errMsg := s.validatePresetStage(pr); errMsg != "" {
		if onDone != nil {
			onDone(errMsg)
		}
		return
	}
	s.analysisStoreLoadGen++
	gen := s.analysisStoreLoadGen
	s.presetBusy = true
	s.analysisStoresLoading = true
	simCount := normalizeSimulateStoreCount(s.settings.SimulateStoreCount)
	s.runAsync(func() {
		listed, err := s.app.ListSalesAnalysisStores(desktop.ProfileIDRequest{
			ProfileID:          pr.ProfileID,
			SimulateStoreCount: simCount,
		})
		s.update(func() {
			s.presetBusy = false
			if gen != s.analysisStoreLoadGen {
				if onDone != nil {
					onDone(s.tr("套用範本失敗，請重試。", "Could not apply preset. Please try again."))
				}
				return
			}
			s.analysisStoresLoading = false
			if err != nil {
				if onDone != nil {
					onDone(formatBackendError(s.settings.Locale, err))
				}
				return
			}
			errMsg := s.applyStagedPresetWithStores(pr, listed)
			if onDone != nil {
				onDone(errMsg)
			}
		})
	})
}

func (s *State) stagePreset(pr AnalysisPreset) {
	if errMsg := s.validatePresetStage(pr); errMsg != "" {
		s.presetErr = errMsg
		s.analysisErr = errMsg
		return
	}
	var listed []desktop.SalesAnalysisStore
	if pr.ProfileID == s.analysisProfileID && len(s.analysisStores) > 0 {
		listed = s.analysisStores
	}
	if errMsg := s.applyStagedPresetWithStores(pr, listed); errMsg != "" {
		s.presetErr = errMsg
		s.analysisErr = errMsg
		return
	}
	if s.analysisProfileID != "" && len(listed) == 0 {
		s.loadAnalysisStores(true)
	}
}

func buildProductDetailPeriodTable(data productDetailData, locale string) analysisTable {
	en := locale == "en"
	pick := func(zh, eng string) string {
		if en {
			return eng
		}
		return zh
	}
	rows := make([]analysisTableRow, 0, len(data.PeriodRows))
	for _, r := range data.PeriodRows {
		var amt, qty, ret, vs any
		if r.HasData {
			amt = r.Amount
			qty = r.Quantity
			ret = r.Returns
		}
		if r.VsPrevious != nil {
			vs = *r.VsPrevious
		}
		rows = append(rows, analysisTableRow{Cells: []any{r.Label, r.From + " ~ " + r.To, amt, qty, ret, vs, r.Status}})
	}
	return analysisTable{
		ID:   "product-periods",
		Name: pick("各期間銷售摘要", "Period Summary"),
		Columns: []analysisTableCol{
			{ID: "period", Label: pick("期間", "Period"), Format: colFmtText},
			{ID: "range", Label: pick("區間", "Range"), Format: colFmtText},
			{ID: "amt", Label: pick("淨銷售額", "Net Sales"), Format: colFmtMoney},
			{ID: "qty", Label: pick("淨數量", "Net Qty"), Format: colFmtNumber},
			{ID: "ret", Label: pick("退貨", "Returns"), Format: colFmtMoney},
			{ID: "vs", Label: pick("較上期", "vs Prev"), Format: colFmtPercent},
			{ID: "status", Label: pick("狀態", "Status"), Format: colFmtText},
		},
		Rows: rows,
	}
}

func buildProductDetailStoreTable(data productDetailData, locale string) analysisTable {
	en := locale == "en"
	pick := func(zh, eng string) string {
		if en {
			return eng
		}
		return zh
	}
	rows := make([]analysisTableRow, 0, len(data.StoreRows))
	for _, r := range data.StoreRows {
		var amt, qty, gross, ret any
		if r.HasData {
			amt = r.Amount
			qty = r.Quantity
			gross = r.Gross
			ret = r.Returns
		}
		rows = append(rows, analysisTableRow{Cells: []any{r.StoreID, r.StoreLabel, amt, qty, gross, ret, r.Status}})
	}
	return analysisTable{
		ID:   "product-stores",
		Name: pick("門店明細", "By Store"),
		Columns: []analysisTableCol{
			{ID: "id", Label: pick("代碼", "ID"), Format: colFmtText},
			{ID: "name", Label: pick("門店名稱", "Store"), Format: colFmtText},
			{ID: "amt", Label: pick("淨銷售額", "Net Sales"), Format: colFmtMoney},
			{ID: "qty", Label: pick("淨數量", "Qty"), Format: colFmtNumber},
			{ID: "gross", Label: pick("銷售額", "Gross"), Format: colFmtMoney},
			{ID: "ret", Label: pick("退貨", "Returns"), Format: colFmtMoney},
			{ID: "status", Label: pick("狀態", "Status"), Format: colFmtText},
		},
		Rows: rows,
	}
}

func (s *State) applyPreset(pr AnalysisPreset, runNow bool) {
	if pr.ProfileID != "" && pr.ProfileID != s.analysisProfileID {
		s.analysisProfileID = pr.ProfileID
		s.analysisStores = nil
	}
	s.analysisMode = pr.PeriodMode
	s.analysisMonth = resolvePresetMonth(pr, time.Now())
	if pr.From != "" {
		s.analysisFrom = pr.From
	}
	if pr.To != "" {
		s.analysisTo = pr.To
	}
	s.analysisSelected = make(map[string]bool, len(pr.StoreIDs))
	for _, id := range pr.StoreIDs {
		s.analysisSelected[id] = true
	}
	s.analysisCatLevel = pr.CatLevel
	s.analysisGlobalSearch = pr.Search
	s.analysisGlobalSearchApplied = pr.Search
	s.analysisGroupID = pr.GroupID
	s.analysisExclGifts = pr.ExclGifts
	s.analysisExclStamps = pr.ExclStamps
	s.analysisFacets = [5]map[string]bool{}
	for lvl := range 5 {
		if len(pr.Facets[lvl]) > 0 {
			m := make(map[string]bool, len(pr.Facets[lvl]))
			for _, v := range pr.Facets[lvl] {
				m[v] = true
			}
			s.analysisFacets[lvl] = m
		}
	}
	// Mark lastUsedAt
	s.markPresetUsed(pr.ID)
	s.stagedPreset = nil
	s.beforePresetQuery = nil
	s.presetWarning = ""
	s.persistAnalysisQueryContext()
	if s.analysisProfileID != "" && len(s.analysisStores) == 0 {
		s.loadAnalysisStores(true)
	}
	if runNow && s.canRunAnalysis() {
		s.runSalesAnalysis()
	} else {
		s.reloadMemo()
		s.refreshItemsPage()
	}
}
