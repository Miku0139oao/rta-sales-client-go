package nativeui

import (
	"fmt"
	"slices"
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
		picked := 0
		for _, st := range s.analysisStores {
			if q == "" || strings.Contains(strings.ToLower(st.BusinessID+" "+st.Label), q) {
				visible = append(visible, st)
				if s.analysisSelected[st.BusinessID] {
					picked++
				}
			}
		}
		locked := s.analysisBusy || s.analysisStoresLoading
		_, winH := c.Size()

		ui.Column(c).Width(480).Gap(14).Children(func() {
			s.dialogHeader(c, p, s.tr("要看哪些門店？", "Which stores?"), "", false, &s.analysisStoreModal, func() {
				if iconActionButton(c.Key("stores-refresh"), p, s.tr("重新載入門店清單", "Reload the store list"), iconRefresh, locked).Clicked() {
					s.loadAnalysisStores(true)
				}
			})
			if len(s.analysisStores) > 6 {
				searchBox(c, p, "store-search", &s.analysisStoreSearch, s.tr("找門店名稱或代碼", "Find a store name or ID"), 0)
			}
			if s.analysisStoresErr != "" {
				noticeBannerTone(c, p, p.bad, iconAlert, s.analysisStoresErr)
			}
			switch {
			case s.analysisStoresLoading:
				ui.Row(c).FillWidth().Padding(36).Center().Gap(8).Children(func() {
					ui.Spinner(c)
					ui.Text(c, s.tr("正在載入門店…", "Loading stores…")).FontSize(14).TextColor(p.muted)
				})
			case len(s.analysisStores) == 0:
				ui.Column(c).FillWidth().Padding(28).Center().Gap(6).Children(func() {
					ui.Text(c, s.tr("這個帳號沒有可以查詢的門店", "This account has no stores to query")).FontSize(15).FontWeight(600).TextColor(p.ink)
					ui.Text(c, s.tr("換一個帳號，或到帳號管理確認登入資料。", "Try another account, or check its sign-in details in Accounts.")).FontSize(13).TextColor(p.muted)
				})
			case len(visible) == 0:
				ui.Row(c).FillWidth().Padding(28).Center().Children(func() {
					ui.Text(c, s.tr("找不到符合的門店。", "No store matches.")).FontSize(13).TextColor(p.muted)
				})
			default:
				ui.Column(c).FillWidth().Gap(4).Children(func() {
					all := picked == len(visible)
					title := s.tr("全部門店", "All stores")
					if q != "" {
						title = s.tr("找到的全部門店", "All stores found")
					}
					if checkRow(c.Key("st-all"), p, &all, title, fmt.Sprint(len(visible)), locked).Changed() {
						for _, st := range visible {
							if all {
								s.analysisSelected[st.BusinessID] = true
							} else {
								delete(s.analysisSelected, st.BusinessID)
							}
						}
						s.persistAnalysisQueryContext()
					}
					ui.Box(c).FillWidth().Height(1).Background(p.line)
					ui.Scroll(c).MaxHeight(max(200, winH-330)).FillWidth().Children(func() {
						ui.Column(c).FillWidth().Gap(2).Children(func() {
							for _, st := range visible {
								on := s.analysisSelected[st.BusinessID]
								if checkRow(c.Key("st-"+st.BusinessID), p, &on, st.Label, st.BusinessID, locked).Changed() {
									if on {
										s.analysisSelected[st.BusinessID] = true
									} else {
										delete(s.analysisSelected, st.BusinessID)
									}
									s.persistAnalysisQueryContext()
								}
							}
						})
					})
				})
			}
			label := s.tr("完成", "Done")
			if n := len(s.analysisSelected); n > 0 {
				label = fmt.Sprintf(s.tr("使用這 %d 間門店", "Use %d stores"), n)
			}
			if primaryButton(c.Key("stores-done"), p, label, nil, false).FillWidth().Height(42).Radius(12).Clicked() {
				s.analysisStoreModal = false
			}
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
		data := rowsValue(s, "product-detail:"+strings.Join([]string{s.productDetailCode, s.productDetailName, s.productDetailPeriod}, "\x00"), func() productDetailData {
			return buildProductDetailData(
				s.productDetailCode,
				s.productDetailName,
				s.analysisResult.Periods,
				s.analysisPeriodItems,
				s.productDetailPeriod,
				s.settings.Locale,
			)
		})
		data.PeriodRows = slices.Clone(data.PeriodRows) // changed below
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
			s.tr("包含報表內所有期間和門店，不受畫面篩選影響。",
				"Covers every period and store in the report, whatever the filters on screen."),
		)
		if s.analysisResult.Pending || s.hasHydrationFailures() {
			detailContext = append(detailContext, s.tr("部分資料", "Partial data"))
		}
		_, winH := c.Size()
		ui.Column(c).Width(720).Gap(16).Children(func() {
			s.renderProductHeader(c, p, data, detailContext)
			ui.Scroll(c.Key("pd-scroll")).MaxHeight(max(260, winH-170)).FillWidth().Children(func() {
				ui.Column(c).FillWidth().Gap(18).Children(func() {
					if s.analysisResult.Pending {
						noticeBannerTone(c, p, p.info, iconInfo, s.tr("還在補上比較期間的資料，部分數字稍後才會出現。", "Comparison periods are still loading; some numbers appear later."))
					}
					if s.hasHydrationFailures() && !s.analysisExpired {
						s.renderHydrationFailuresBanner(c, p, "pd-items-fail")
					}
					s.renderProductHeadline(c, p, data)
					s.renderProductPeriods(c, p, data)
					s.renderProductStores(c, p, data, min(max(150, winH-480), 320))
				})
			})
		})
	})
}

// renderProductHeader shows what the product is, with its image.
func (s *State) renderProductHeader(c *ui.Context, p *palette, data productDetailData, context []string) {
	info := s.productImageState(strings.TrimSpace(s.analysisProfileID), s.productImageStoreID(), data.Code).result
	title := data.Name
	if title == "" || title == data.Code {
		title = strings.TrimSpace(info.GoodsName)
	}
	if title == "" {
		title = data.Code
	}
	sub := []string{data.Code}
	if brand := strings.TrimSpace(data.Brand); brand != "" {
		sub = append(sub, brand)
	} else if brand := strings.TrimSpace(info.Brand); brand != "" {
		sub = append(sub, brand)
	}
	if spec := strings.TrimSpace(info.Spec); spec != "" {
		sub = append(sub, spec)
	}
	ui.Row(c).FillWidth().Gap(16).AlignItems(ui.Start).Children(func() {
		s.renderProductThumbnail(c, p, data.Code)
		ui.Column(c).Grow(1).MinWidth(0).MinHeight(76).Justify(ui.Center).Gap(4).Children(func() {
			ui.Text(c, title).FontSize(19).Bold().TextColor(p.ink).MaxLines(2).Role(ui.RoleHeading)
			ui.Text(c, strings.Join(sub, " · ")).FontSize(13).TextColor(p.muted).SingleLine()
		})
		if data.Loading {
			ui.Spinner(c)
		}
		ready := len(data.PeriodRows) > 0 && !data.Loading
		moreButton(c.Key("pd-more"), p, s.tr("匯出與複製", "Export and copy"), s.tableActionBusy, func(m *ui.Menu) {
			if m.Item(s.tr("匯出 Excel", "Export Excel")).Disabled(!ready || s.hasHydrationFailures()).Chosen() {
				s.exportViewTablesExcel("product-"+sanitizeExportFileSegment(data.Code), []analysisTable{
					buildProductDetailPeriodTable(data, s.settings.Locale),
					buildProductDetailStoreTable(data, s.settings.Locale),
				}, context)
			}
			if m.Item(s.tr("複製各期間的數字", "Copy the period figures")).Disabled(!ready).Chosen() {
				s.copyTableTSV(buildProductDetailPeriodTable(data, s.settings.Locale))
			}
		})
		if iconActionButton(c.Key("dialog-close"), p, s.tr("關閉", "Close"), iconX, s.tableActionBusy).Clicked() {
			s.productDetailOpen = false
		}
	})
}

// renderProductHeadline answers "how is it selling?" in one number and a
// sentence comparing it with the previous period.
func (s *State) renderProductHeadline(c *ui.Context, p *palette, data productDetailData) {
	var cur, prev *productDetailPeriodRow
	for i := range data.PeriodRows {
		switch data.PeriodRows[i].Key {
		case "current":
			cur = &data.PeriodRows[i]
		case "previous":
			prev = &data.PeriodRows[i]
		}
	}
	ui.Column(c).FillWidth().Gap(2).Children(func() {
		ui.Text(c, fmt.Sprintf(s.tr("%s淨銷售", "Net sales, %s"), formatHumanRange(s.settings.Locale, data.CurrentFrom, data.CurrentTo))).
			FontSize(13).TextColor(p.muted)
		if data.CurrentAmount == nil {
			ui.Text(c, data.CurrentStatus).FontSize(22).Bold().TextColor(p.muted)
			return
		}
		ui.Row(c).FillWidth().Gap(14).AlignItems(ui.Baseline).Wrap().Children(func() {
			ui.Text(c, formatHKDMoney(*data.CurrentAmount, false)).FontSize(30).Bold().TextColor(p.ink).NoWrap().FontFeatures("tnum")
			if data.VsPrevious != nil && prev != nil {
				diff := *data.CurrentAmount - prev.Amount
				text := s.tr("和上期一樣", "Same as the previous period")
				if diff > 0 {
					text = fmt.Sprintf(s.tr("比上期多 %s（%s）", "%s more than the previous period (%s)"), formatHKDMoney(diff, false), formatDeltaRatio(*data.VsPrevious, true))
				} else if diff < 0 {
					text = fmt.Sprintf(s.tr("比上期少 %s（%s）", "%s less than the previous period (%s)"), formatHKDMoney(-diff, false), formatDeltaRatio(*data.VsPrevious, true))
				}
				ui.Text(c, text).FontSize(14).FontWeight(600).TextColor(deltaColor(p, diff, true)).FontFeatures("tnum")
			}
		})
		if cur != nil {
			text := fmt.Sprintf(s.tr("賣出 %s 件", "%s sold"), formatNumber(cur.Quantity))
			if cur.Returns != 0 {
				text += fmt.Sprintf(s.tr("，退貨 %s", ", %s returned"), formatHKDMoney(cur.Returns, false))
			}
			ui.Text(c, text).FontSize(14).TextColor(p.body).FontFeatures("tnum")
		}
	})
}

// renderProductPeriods compares the periods as bars. Picking one decides which
// period the store list below shows.
func (s *State) renderProductPeriods(c *ui.Context, p *palette, data productDetailData) {
	if len(data.PeriodRows) == 0 {
		return
	}
	top := 0.0
	for _, r := range data.PeriodRows {
		if r.HasData {
			top = max(top, r.Amount)
		}
	}
	complete := s.tr("完整", "Complete")
	ui.Column(c).FillWidth().Gap(4).Children(func() {
		ui.Text(c, s.tr("和其他期間比", "Compared with other periods")).FontSize(15).Bold().TextColor(p.ink).Margin(0, 0, 4, 0).Role(ui.RoleHeading)
		for _, r := range data.PeriodRows {
			selected := s.productDetailPeriod == r.Key
			btn := ui.ButtonBase(c.Key("pd-per-" + r.Key)).Label(r.Label).FillWidth().Height(48).PaddingX(12).Gap(14).
				Radius(8).Justify(ui.Start).AlignItems(ui.Center)
			hover := progress(btn, "hover", btn.Hovered() && !selected, fadeMotion)
			lit := progress(btn, "selected", selected, fadeMotion)
			if btn.Clicked() {
				s.productDetailPeriod = r.Key
			}
			btn.Background(p.hover.Alpha(hover).Mix(p.navActive, lit)).Children(func() {
				ui.Column(c).Width(190).Shrink(0).Gap(1).AlignItems(ui.Start).Children(func() {
					ui.Text(c, r.Label).FontSize(14).FontWeight(600).TextColor(p.ink.Mix(p.accentInk, lit)).SingleLine()
					ui.Text(c, formatHumanRange(s.settings.Locale, r.From, r.To)).FontSize(12.5).TextColor(p.muted).SingleLine().FontFeatures("tnum")
				})
				if !r.HasData {
					ui.Text(c, r.Status).FontSize(13).TextColor(p.muted).Grow(1).TextAlign(ui.End)
					return
				}
				ui.Box(c).Grow(1).MinWidth(40).Height(8).Draw(func(pt *ui.Painter, rect ui.Rect) {
					if r.Amount > 0 && top > 0 {
						fill := p.accent.Alpha(0.45)
						if r.Key == "current" {
							fill = p.accent
						}
						pt.Fill(ui.Rect{X: rect.X, Y: rect.Y, W: max(4, rect.W*float32(r.Amount/top)), H: rect.H}, fill, 4)
					}
				})
				if r.Status != complete {
					ui.Text(c, r.Status).FontSize(12.5).TextColor(p.warn.ink).NoWrap()
				}
				ui.Text(c, formatHKDMoney(r.Amount, false)).FontSize(14).FontWeight(600).TextColor(p.ink).Width(126).TextAlign(ui.End).SingleLine().FontFeatures("tnum")
				ui.Text(c, fmt.Sprintf(s.tr("%s 件", "%s pcs"), formatNumber(r.Quantity))).FontSize(13).TextColor(p.body).Width(78).TextAlign(ui.End).SingleLine().FontFeatures("tnum")
			})
		}
	})
}

// renderProductStores lists the stores that sold the product in the picked
// period, best first, and names the others in one line.
func (s *State) renderProductStores(c *ui.Context, p *palette, data productDetailData, maxHeight float32) {
	period := ""
	for _, r := range data.PeriodRows {
		if r.Key == s.productDetailPeriod {
			period = formatHumanRange(s.settings.Locale, r.From, r.To)
		}
	}
	var rows []productDetailStoreRow
	var unsold, unknown []string
	for _, r := range data.StoreRows {
		switch {
		case !r.HasData:
			unknown = append(unknown, r.StoreLabel)
		case r.Amount == 0 && r.Quantity == 0 && r.Gross == 0 && r.Returns == 0:
			unsold = append(unsold, r.StoreLabel)
		default:
			rows = append(rows, r)
		}
	}
	sortProductStoreRows(rows, s.productDetailStoreSort)

	ui.Column(c).FillWidth().Gap(8).Children(func() {
		ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Baseline).Children(func() {
			ui.Text(c, s.tr("哪些門店有賣出", "Which stores sold it")).FontSize(15).Bold().TextColor(p.ink).Role(ui.RoleHeading)
			ui.Text(c, period).FontSize(13).TextColor(p.muted).Grow(1).MinWidth(0).SingleLine()
			if data.StoresTotal > 0 && len(unknown) == 0 {
				ui.Text(c, fmt.Sprintf(s.tr("%d 間，共 %d 間", "%d of %d stores"), len(rows), data.StoresTotal)).FontSize(13).TextColor(p.muted).NoWrap()
			}
		})
		if len(rows) > 0 {
			cols := []ui.TableColumn{
				{ID: "name", Title: s.tr("門店", "Store"), Sortable: true},
				{ID: "amt", Title: s.tr("淨銷售額", "Net sales"), Width: 128, Align: ui.End, Sortable: true},
				{ID: "qty", Title: s.tr("數量", "Qty"), Width: 88, Align: ui.End, Sortable: true},
				{ID: "ret", Title: s.tr("退貨", "Returns"), Width: 110, Align: ui.End, Sortable: true},
			}
			s.productDetailStoreList.Sort = &s.productDetailStoreSort
			ui.Table(c.Key("pd-stores"), &s.productDetailStoreList, cols, len(rows), func(row, col int) {
				r := rows[row]
				switch col {
				case 0:
					ui.Text(c, r.StoreLabel).FontSize(14).FontWeight(500).TextColor(p.ink).SingleLine()
				case 1:
					ui.Text(c, formatMoney(r.Amount)).FontSize(14).FontWeight(600).TextColor(p.ink).SingleLine().FontFeatures("tnum")
				case 2:
					ui.Text(c, formatNumber(r.Quantity)).FontSize(13).TextColor(p.body).SingleLine().FontFeatures("tnum")
				case 3:
					ui.Text(c, formatMoney(r.Returns)).FontSize(13).TextColor(p.muted).SingleLine().FontFeatures("tnum")
				}
			}).Height(min(maxHeight, float32(36+len(rows)*34))).FillWidth()
		}
		sep := s.tr("、", ", ")
		if len(unsold) > 0 {
			ui.Text(c, s.tr("沒有賣出：", "No sales: ")+strings.Join(unsold, sep)).FontSize(13).TextColor(p.muted)
		}
		if len(unknown) > 0 {
			ui.Text(c, s.tr("還沒有資料：", "No data yet: ")+strings.Join(unknown, sep)).FontSize(13).TextColor(p.muted)
		}
	})
}

// sortProductStoreRows sorts by the picked column, or best-selling first.
func sortProductStoreRows(rows []productDetailStoreRow, order ui.SortOrder) {
	if order.Column == "" {
		order = ui.SortOrder{Column: "amt", Descending: true}
	}
	sort.SliceStable(rows, func(i, j int) bool {
		a, b := rows[i], rows[j]
		if order.Descending {
			a, b = b, a
		}
		switch order.Column {
		case "name":
			return a.StoreLabel < b.StoreLabel
		case "qty":
			return a.Quantity < b.Quantity
		case "ret":
			return a.Returns < b.Returns
		}
		return a.Amount < b.Amount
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
	guardedModal(c, &s.presetsModalOpen, s.presetBusy, func() {
		_, winH := c.Size()
		ui.Column(c).Width(640).Gap(14).Children(func() {
			s.dialogHeader(c, p, s.tr("常用查詢", "Saved queries"),
				s.tr("存下常用的門店、期間和篩選，下次按一下就能查。", "Keep the stores, period and filters you use often, and run them in one click."),
				s.presetBusy, &s.presetsModalOpen, nil)
			if s.presetLoadErr != "" {
				s.actionNotice(c, p, "pr-retry-read", p.warn, iconAlert, s.presetLoadErr, s.tr("重新讀取", "Retry"), s.presetBusy, s.reloadPresetsFromDisk)
			}
			if s.presetErr != "" {
				s.errorNoticeWithDetails(c, p, "preset-err-notice", s.presetErr)
			}
			if s.presetNotice != "" {
				noticeBannerTone(c, p, p.good, iconCheck, s.presetNotice)
			}
			ui.Scroll(c.Key("presets-modal-scroll")).MaxHeight(max(260, winH-190)).FillWidth().Children(func() {
				ui.Column(c).FillWidth().Gap(18).Children(func() {
					if len(s.analysisPresets) > 0 {
						ui.Column(c).FillWidth().Children(func() {
							for _, pr := range s.analysisPresets {
								s.renderPresetRow(c.Key("pr-row-"+pr.ID), p, pr)
							}
						})
					}
					s.renderPresetSaveForm(c, p)
				})
			})
		})
	})
}

// presetPeriodText says which period a saved query covers each time it runs.
func (s *State) presetPeriodText(pr AnalysisPreset) string {
	if pr.PeriodMode == analysisModeMonth {
		switch pr.MonthMode {
		case "current":
			return s.tr("每次查本月", "Always this month")
		case "previous":
			return s.tr("每次查上個月", "Always last month")
		}
		if from, err := time.Parse("2006-01", pr.Month); err == nil {
			return formatHumanRange(s.settings.Locale, from.Format("2006-01-02"), from.AddDate(0, 1, -1).Format("2006-01-02"))
		}
		return pr.Month
	}
	return formatHumanRange(s.settings.Locale, pr.From, pr.To)
}

func (s *State) renderPresetRow(c *ui.Context, p *palette, pr AnalysisPreset) {
	idle := !s.presetBusy && !s.presetLoadFailed
	ui.Column(c).FillWidth().Padding(12, 2, 12, 2).Gap(10).BorderWidth(0, 0, 1, 0).BorderColor(p.subtleLine).Children(func() {
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
				ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
					ui.Text(c, pr.Name).FontSize(15).FontWeight(600).TextColor(p.ink).SingleLine().Shrink(1).MinWidth(0)
					if pr.Pinned {
						ui.Icon(c, iconStarFilled).Size(13, 13).TextColor(p.accent).Shrink(0)
					}
				})
				meta := []string{s.presetPeriodText(pr), fmt.Sprintf(s.tr("%d 間門店", "%d stores"), len(pr.StoreIDs))}
				meta = append(meta, s.presetFilterLabels(pr)...)
				ui.Text(c, strings.Join(meta, " · ")).FontSize(13).TextColor(p.muted).SingleLine()
			})
			if softButton(c.Key("pr-zip"), p, s.tr("匯出檔案", "Export files"), iconDownload, s.presetBusy || s.analysisBusy || s.workflowRunning).
				Tooltip(fmt.Sprintf(s.tr("查詢後把 %s 存成一個壓縮檔", "Run it and save %s"), pr.effectiveWorkflow().summaryLabel(s.settings.Locale))).Clicked() {
				s.presetsModalOpen = false
				s.runPresetWorkflow(pr)
			}
			if primaryButton(c.Key("pr-run"), p, s.tr("查詢", "Run"), nil, s.presetBusy || s.analysisBusy).Height(34).Clicked() {
				if errMsg := s.validatePresetStage(pr); errMsg != "" {
					s.presetErr = errMsg
				} else {
					s.applyPreset(pr, true)
					s.presetsModalOpen = false
				}
			}
			moreButton(c.Key("pr-more"), p, s.tr("更多動作", "More actions"), !idle, func(m *ui.Menu) {
				if m.Item(s.tr("只帶入條件，先不查詢", "Fill in the query without running it")).Chosen() {
					s.stagePresetAsync(pr, func(errMsg string) {
						s.presetErr = errMsg
						s.presetsModalOpen = errMsg != ""
					})
				}
				pin := s.tr("固定在查詢頁", "Pin to the query page")
				if pr.Pinned {
					pin = s.tr("取消固定", "Unpin")
				}
				if m.Item(pin).Chosen() {
					s.togglePinnedPreset(pr.ID)
				}
				m.Separator()
				ask := func(action string) {
					s.presetSelectedID, s.presetAction, s.presetRenameName = pr.ID, action, pr.Name
					s.presetErr, s.presetNotice = "", ""
				}
				if m.Item(s.tr("重新命名…", "Rename…")).Chosen() {
					ask("rename")
				}
				if m.Item(s.tr("換成目前的條件…", "Replace with the current query…")).Disabled(len(s.analysisSelected) == 0).Chosen() {
					ask("update")
				}
				if m.Item(s.tr("刪除…", "Delete…")).Danger().Chosen() {
					ask("delete")
				}
			})
		})
		if s.presetAction != "" && s.presetSelectedID == pr.ID {
			s.renderPresetConfirm(c, p, pr)
		}
	})
}

// renderPresetConfirm asks, under its row, before changing a saved query.
func (s *State) renderPresetConfirm(c *ui.Context, p *palette, pr AnalysisPreset) {
	ui.Row(c.Key("pr-confirm")).FillWidth().Padding(8, 8, 8, 14).Gap(8).Radius(10).Background(p.panelInset).AlignItems(ui.Center).Children(func() {
		label := s.tr("儲存", "Save")
		switch s.presetAction {
		case "rename":
			input := ui.TextInput(c.Key("preset-rename-input"), &s.presetRenameName).Label(s.tr("新名稱", "New name")).
				AutoFocus().Grow(1).MinWidth(0).Height(34).Disabled(s.presetBusy)
			if input.Submitted() && !s.presetBusy {
				s.confirmPresetAction(pr)
			}
		case "update":
			label = s.tr("換掉", "Replace")
			ui.Text(c, s.tr("用目前的門店、期間和篩選換掉原本的內容？", "Replace it with the current stores, period and filters?")).FontSize(13).TextColor(p.ink).Grow(1).MinWidth(0)
		case "delete":
			ui.Text(c, fmt.Sprintf(s.tr("刪除「%s」？", "Delete “%s”?"), pr.Name)).FontSize(13).TextColor(p.ink).Grow(1).MinWidth(0)
		}
		if ghostButton(c.Key("pr-act-cancel"), p, s.tr("取消", "Cancel"), nil, s.presetBusy).Clicked() {
			s.presetAction, s.presetErr = "", ""
		}
		if s.presetAction == "delete" {
			if dangerButton(c.Key("pr-act-confirm"), p, s.tr("刪除", "Delete"), nil, s.presetBusy).Clicked() {
				s.confirmPresetAction(pr)
			}
		} else if s.presetAction != "" && primaryButton(c.Key("pr-act-confirm"), p, label, nil, s.presetBusy).Height(34).Clicked() {
			s.confirmPresetAction(pr)
		}
	})
}

func (s *State) togglePinnedPreset(id string) {
	next, err := togglePresetPin(s.analysisPresets, id)
	if err == nil {
		s.analysisPresets = next
		err = savePresets(desktop.DataRoot(s.app), next)
	}
	s.presetErr = ""
	if err != nil {
		s.presetErr = formatPresetError(s.settings.Locale, err)
	}
}

// renderPresetSaveForm saves the query that is set up right now.
func (s *State) renderPresetSaveForm(c *ui.Context, p *palette) {
	title := s.tr("把目前的條件存起來", "Save the current query")
	if len(s.analysisSelected) == 0 {
		ui.Column(c).FillWidth().Gap(4).Children(func() {
			ui.Text(c, title).FontSize(15).Bold().TextColor(p.ink)
			ui.Text(c, s.tr("先在查詢頁選好門店，再回來儲存。", "Pick stores on the query page first, then come back.")).FontSize(13).TextColor(p.muted)
		})
		return
	}
	if len(s.analysisPresets) >= maxAnalysisPresets {
		ui.Text(c, fmt.Sprintf(s.tr("已經存滿 %d 個，刪掉不用的才能再存。", "All %d slots are used. Delete one to save another."), maxAnalysisPresets)).FontSize(13).TextColor(p.muted)
		return
	}
	locked := s.presetBusy || s.presetLoadFailed
	fixed := s.presetPeriodText(AnalysisPreset{PeriodMode: s.analysisMode, MonthMode: "fixed", Month: s.analysisMonth, From: s.analysisFrom, To: s.analysisTo})
	noOutput := !s.presetRecipePDF && !s.presetRecipeExcel && !s.presetRecipeAI
	ui.Column(c).FillWidth().Gap(12).Children(func() {
		ui.Column(c).FillWidth().Gap(2).Children(func() {
			ui.Text(c, title).FontSize(15).Bold().TextColor(p.ink).Role(ui.RoleHeading)
			ui.Text(c, fmt.Sprintf(s.tr("%s · %d 間門店", "%s · %d stores"), fixed, len(s.analysisSelected))).FontSize(13).TextColor(p.muted)
		})
		submit := false
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			input := ui.TextInput(c.Key("preset-name"), &s.presetNameInput).Label(s.tr("名稱", "Name")).
				Placeholder(s.tr("取個名字，例如：北區月報", "Name it, e.g. North monthly")).
				Disabled(locked).Grow(1).MinWidth(0).Height(38)
			submit = input.Submitted()
			months := []string{fixed, s.tr("每次查本月", "Always this month"), s.tr("每次查上個月", "Always last month")}
			month := months[min(max(s.presetMonthMode, 0), 2)]
			if ui.Select(c.Key("preset-month"), &month, months).Label(s.tr("期間", "Period")).Width(210).Height(38).Disabled(locked).Changed() {
				for i, m := range months {
					if m == month {
						s.presetMonthMode = i
					}
				}
			}
		})
		ui.Row(c).FillWidth().Gap(16).AlignItems(ui.Center).Wrap().Children(func() {
			ui.Text(c, s.tr("「匯出檔案」包含", "“Export files” includes")).FontSize(13).TextColor(p.body)
			ui.Checkbox(c.Key("pr-wf-pdf"), &s.presetRecipePDF, "PDF").Height(28).Disabled(locked)
			ui.Checkbox(c.Key("pr-wf-xlsx"), &s.presetRecipeExcel, "Excel").Height(28).Disabled(locked)
			ui.Checkbox(c.Key("pr-wf-ai"), &s.presetRecipeAI, s.tr("給 AI 的摘要", "Summary for AI")).Height(28).Disabled(locked)
			ui.Checkbox(c.Key("pr-wf-perstore"), &s.presetRecipePerStore, s.tr("每間門店各一份", "A copy per store")).Height(28).Disabled(locked)
		})
		ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
			hint := ""
			if noOutput {
				hint = s.tr("至少選一種檔案。", "Pick at least one file type.")
			}
			ui.Text(c, hint).FontSize(13).TextColor(p.bad.ink).Grow(1).MinWidth(0)
			disabled := locked || noOutput || strings.TrimSpace(s.presetNameInput) == ""
			if (primaryButton(c.Key("preset-save"), p, s.tr("儲存", "Save"), iconBookmark, disabled).Height(38).Clicked() || submit) && !disabled {
				s.saveCurrentPreset()
			}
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
		s.presetNotice = s.tr("已刪除。", "Deleted.")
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
		s.presetNotice = s.tr("已重新命名。", "Renamed.")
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
		s.presetNotice = s.tr("已換成目前的條件。", "Preset updated.")
	}
}

func (s *State) saveCurrentPreset() {
	draft := s.currentPresetDraft("", s.presetNameInput)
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
	s.presetNotice = s.tr("已儲存。", "Saved.")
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
		return s.tr("目前有工作正在執行，無法套用常用查詢。", "Cannot apply preset while a task is running.")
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
			return s.tr("找不到這個常用查詢使用的帳號。", "The account used by this preset is no longer available.")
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
			return s.tr("找不到這個常用查詢使用的貨號群組。", "The promoter group used by this preset is no longer available.")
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
		return s.tr("這個常用查詢的門店在目前帳號皆不可用。", "None of the preset's stores are available for this account.")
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
					onDone(s.tr("套用常用查詢失敗，請重試。", "Could not apply preset. Please try again."))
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
