package nativeui

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/Miku0139oao/rta-sales-client-go/desktop"
	"github.com/Miku0139oao/rta-sales-client-go/internal/analysiscore"
	"github.com/Miku0139oao/rta-sales-client-go/internal/reportexport"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/chart"
)

func (s *State) renderAnalysisPage(c *ui.Context, theme *ui.Theme) {
	ui.Column(c).Fill().Padding(16).Gap(12).Children(func() {
		// Top toolbar card
		card(c, theme, func() {
			ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Wrap().Children(func() {
				// Account selector
				opts := []string{s.tr("全部啟用帳號（自動路由）", "All enabled accounts (auto)")}
				selectedOpt := opts[0]
				for _, p := range s.profiles {
					if !p.Enabled {
						continue
					}
					label := p.DisplayName
					opts = append(opts, label)
					if p.ID == s.analysisProfileID {
						selectedOpt = label
					}
				}
				ui.Text(c, s.tr("帳號", "Account")).FontSize(12).TextColor(theme.TextMuted)
				if ui.Select(c.Key("analysis-profile"), &selectedOpt, opts).Width(190).Changed() {
					s.analysisProfileID = ""
					for _, p := range s.profiles {
						if p.Enabled && p.DisplayName == selectedOpt {
							s.analysisProfileID = p.ID
							break
						}
					}
					s.analysisStores = nil
					s.analysisSelected = make(map[string]bool)
				}

				if ui.Button(c, s.storeButtonLabel()).Disabled(s.analysisBusy).Clicked() {
					s.openStorePicker()
				}

				ui.Segmented(c, &s.analysisMode,
					s.tr("月比較", "Month"),
					s.tr("日期區間", "Date range"),
				)

				if s.analysisMode == 0 {
					ui.Text(c, "YYYY-MM").FontSize(12).TextColor(theme.TextMuted)
					ui.TextInput(c.Key("analysis-month"), &s.analysisMonth).Placeholder("2026-08").Width(100)
				} else {
					ui.TextInput(c.Key("analysis-from"), &s.analysisFrom).Placeholder("YYYY-MM-DD").Width(110)
					ui.Text(c, "~").TextColor(theme.TextMuted)
					ui.TextInput(c.Key("analysis-to"), &s.analysisTo).Placeholder("YYYY-MM-DD").Width(110)
				}

				ui.Spacer(c)

				if s.analysisBusy {
					if ui.Button(c, s.tr("取消", "Cancel")).Clicked() {
						s.cancelSalesAnalysis()
					}
				} else {
					if ui.PrimaryButton(c, s.tr("執行分析", "Run analysis")).Clicked() {
						s.runSalesAnalysis()
					}
				}
				if s.analysisResult != nil && !s.analysisResult.Complete && !s.analysisBusy {
					if ui.Button(c, s.tr("重試失敗", "Retry failed")).Clicked() {
						s.retrySalesAnalysis()
					}
				}
			})

			if s.analysisBusy {
				ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
					ui.Progress(c, s.analysisProgress).Grow(1)
					ui.Text(c, s.analysisProgressText).FontSize(12).TextColor(theme.TextMuted)
				})
			}
			if s.analysisErr != "" {
				noticeBanner(c, theme, theme.Danger, s.analysisErr)
			}
			if s.analysisMsg != "" {
				noticeBanner(c, theme, theme.Success, s.analysisMsg)
			}
			if s.analysisResult != nil && s.analysisSavedAt != "" {
				ui.Text(c, fmt.Sprintf("%s %s",
					s.tr("已載入快取報表時間：", "Cached report saved at:"),
					s.analysisSavedAt,
				)).FontSize(11).TextColor(theme.TextMuted)
			}
		}).FillWidth()

		// Export strip
		if s.analysisResult != nil {
			ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
				if ui.Button(c, s.tr("匯出 AI Markdown (.md)", "Export Markdown (.md)")).Clicked() {
					s.exportSalesText("md")
				}
				if ui.Button(c, s.tr("匯出 JSON (.json)", "Export JSON (.json)")).Clicked() {
					s.exportSalesText("json")
				}
				if ui.Button(c, s.tr("匯出 Excel (.xlsx)", "Export Excel (.xlsx)")).Clicked() {
					s.exportSalesExcel()
				}
				if ui.Button(c, s.tr("儲存到歷史", "Save to history")).Clicked() {
					s.saveCurrentToHistory()
				}
				if ui.Button(c, s.tr("清除報表", "Clear")).Disabled(s.analysisBusy).Clicked() {
					s.clearSalesAnalysis()
				}
				ui.Spacer(c)
				ui.Text(c, s.tr("提示：CJK PDF 報表將於後續版本移植至純 Go", "Note: CJK PDF export will be ported to pure Go in a follow-up")).FontSize(11).TextColor(theme.TextMuted)
			})
		}

		// Sub-tabs
		ui.Tabs(c, &s.analysisTab,
			s.tr("總覽", "Overview"),
			s.tr("門店比較", "Stores"),
			s.tr("類別", "Categories"),
			s.tr("商品明細", "Products"),
			s.tr("週比較", "Weekly"),
			s.tr("歷史", "History"),
		)

		ui.Column(c).Grow(1).FillWidth().Children(func() {
			if s.analysisTab == 5 {
				s.renderAnalysisHistoryTab(c, theme)
				return
			}
			if s.analysisResult == nil {
				card(c, theme, func() {
					ui.Text(c, s.tr("尚無銷售分析報表", "No sales analysis report yet")).FontSize(16).Bold()
					ui.Text(c, s.tr("請先於上方選擇帳號與期間後點擊「執行分析」。", "Select an account and period above, then click Run analysis.")).TextColor(theme.TextMuted)
				}).FillWidth()
				return
			}
			switch s.analysisTab {
			case 0:
				s.renderAnalysisOverviewTab(c, theme)
			case 1:
				s.renderAnalysisStoresTab(c, theme)
			case 2:
				s.renderAnalysisCategoriesTab(c, theme)
			case 3:
				s.renderAnalysisItemsTab(c, theme)
			case 4:
				s.renderAnalysisWeeksTab(c, theme)
			}
		})
	})
}

func (s *State) renderAnalysisOverviewTab(c *ui.Context, theme *ui.Theme) {
	res := s.analysisResult
	ui.Scroll(c).Grow(1).FillWidth().Children(func() {
		ui.Column(c).FillWidth().Gap(12).Children(func() {
			// KPI cards
			txText := "-"
			aovText := "-"
			if res.Totals.TransactionCount != nil {
				txText = formatNumber(*res.Totals.TransactionCount)
				if *res.Totals.TransactionCount > 0 {
					aovText = formatMoney(res.Totals.NetSalesAmount / *res.Totals.TransactionCount)
				}
			}
			ui.Row(c).FillWidth().Gap(10).Wrap().Children(func() {
				kpiCard(c, theme, s.tr("淨銷售額", "Net Sales"), formatMoney(res.Totals.NetSalesAmount), fmt.Sprintf("%s ~ %s", res.From, res.To))
				kpiCard(c, theme, s.tr("銷售額", "Sales Amount"), formatMoney(res.Totals.SaleAmount), fmt.Sprintf("%s %s", s.tr("退貨", "Returns"), formatMoney(res.Totals.ReturnAmount)))
				kpiCard(c, theme, s.tr("淨數量", "Net Quantity"), formatNumber(res.Totals.NetQuantity), fmt.Sprintf("%d/%d %s", res.SuccessfulStores, res.SelectedStores, s.tr("門店", "stores")))
				kpiCard(c, theme, s.tr("交易筆數", "Transactions"), txText, fmt.Sprintf("%s %s", s.tr("客單價", "Basket"), aovText))
			})

			// Issues notice
			if len(res.Issues) > 0 {
				noticeBanner(c, theme, theme.Warning, fmt.Sprintf("%s (%d)", s.tr("部分查詢發生問題，可點擊「重試失敗」補抓", "Some store queries failed; click Retry failed"), len(res.Issues)))
			}

			// Period comparison chart
			if len(res.Periods) > 0 {
				card(c, theme, func() {
					ui.Text(c, s.tr("期間淨銷售額比較", "Net Sales by Period")).FontSize(14).Bold()
					labels := make([]string, 0, len(res.Periods))
					vals := make([]float64, 0, len(res.Periods))
					for _, p := range res.Periods {
						labels = append(labels, p.Label)
						vals = append(vals, p.Totals.NetSalesAmount)
					}
					_, hi := chart.Extent(vals...)
					if hi <= 0 {
						hi = 100
					}
					x := chart.NewBand(labels...).Padding(0.3, 0.15)
					y := chart.NewLinear(0, hi).Nice(4)
					ticks := y.Ticks(4)
					chart.Plot(c, chart.Axes{Left: ticks, Bottom: x.Ticks()}, func(area ui.Element) {
						area.Draw(func(p *ui.Painter, r ui.Rect) {
							for _, tick := range ticks {
								p.Line(r.X, chart.Y(r, tick.At), r.X+r.W, chart.Y(r, tick.At), 1, theme.Border)
							}
						})
						for i, v := range vals {
							barColor := theme.Accent
							if i > 0 {
								barColor = theme.Accent.Alpha(0.55)
							}
							if v < 0 {
								barColor = theme.Danger
							}
							chart.Rect(c, x.Band(i), y.Span(0, v)).Radius(4).Background(barColor).
								Tooltip(fmt.Sprintf("%s: %s", labels[i], formatMoney(v)))
						}
					}).Height(220).Gap(6)
				}).FillWidth()
			}

			// Top products
			var topItems []analysiscore.SalesAnalysisRankedItem
			if s.analysisMemo != nil && len(s.analysisMemo.Periods) > 0 && len(s.analysisMemo.Periods[0].TopAmount) > 0 {
				topItems = s.analysisMemo.Periods[0].TopAmount
			} else if len(res.Periods) > 0 {
				topItems = res.Periods[0].TopAmount
			}
			if len(topItems) > 0 {
				card(c, theme, func() {
					ui.Text(c, s.tr("熱銷商品排行（依金額）", "Top Products (by Amount)")).FontSize(14).Bold()
					cols := []ui.TableColumn{
						{Title: s.tr("貨號", "Code"), Width: 110},
						{Title: s.tr("商品名稱", "Name")},
						{Title: s.tr("品牌", "Brand"), Width: 130},
						{Title: s.tr("淨銷售額", "Net Sales"), Width: 120, Align: ui.End},
						{Title: s.tr("淨數量", "Net Qty"), Width: 90, Align: ui.End},
					}
					limit := len(topItems)
					if limit > 25 {
						limit = 25
					}
					ui.Table(c.Key("top-products"), &s.analysisTableTop, cols, limit, func(row, col int) {
						it := topItems[row]
						switch col {
						case 0:
							ui.Text(c, it.Code).SingleLine()
						case 1:
							ui.Text(c, it.Name).SingleLine()
						case 2:
							ui.Text(c, it.Brand).SingleLine().TextColor(theme.TextMuted)
						case 3:
							ui.Text(c, formatMoney(it.Amount)).SingleLine()
						case 4:
							ui.Text(c, formatNumber(it.Quantity)).SingleLine()
						}
					}).Height(280).FillWidth()
				}).FillWidth()
			}
		})
	})
}

func (s *State) renderAnalysisStoresTab(c *ui.Context, theme *ui.Theme) {
	stores := s.analysisResult.Stores
	if len(stores) == 0 {
		ui.Text(c, s.tr("無門店資料", "No store data")).TextColor(theme.TextMuted)
		return
	}
	cols := []ui.TableColumn{
		{Title: s.tr("門店代碼", "Store ID"), Width: 110},
		{Title: s.tr("門店名稱", "Store Name")},
		{Title: s.tr("淨銷售額", "Net Sales"), Width: 130, Align: ui.End},
		{Title: s.tr("銷售額", "Sales"), Width: 130, Align: ui.End},
		{Title: s.tr("退貨額", "Returns"), Width: 120, Align: ui.End},
		{Title: s.tr("淨數量", "Net Qty"), Width: 100, Align: ui.End},
		{Title: s.tr("交易筆數", "Transactions"), Width: 100, Align: ui.End},
		{Title: s.tr("客單價", "Basket"), Width: 100, Align: ui.End},
	}
	ui.Table(c.Key("stores-table"), &s.analysisTableStores, cols, len(stores), func(row, col int) {
		st := stores[row]
		switch col {
		case 0:
			ui.Text(c, st.BusinessID).SingleLine()
		case 1:
			ui.Text(c, st.Label).SingleLine()
		case 2:
			ui.Text(c, formatMoney(st.Totals.NetSalesAmount)).SingleLine()
		case 3:
			ui.Text(c, formatMoney(st.Totals.SaleAmount)).SingleLine()
		case 4:
			ui.Text(c, formatMoney(st.Totals.ReturnAmount)).SingleLine()
		case 5:
			ui.Text(c, formatNumber(st.Totals.NetQuantity)).SingleLine()
		case 6:
			if st.Totals.TransactionCount != nil {
				ui.Text(c, formatNumber(*st.Totals.TransactionCount)).SingleLine()
			} else {
				ui.Text(c, "-").TextColor(theme.TextMuted)
			}
		case 7:
			if st.Totals.TransactionCount != nil && *st.Totals.TransactionCount > 0 {
				ui.Text(c, formatMoney(st.Totals.NetSalesAmount / *st.Totals.TransactionCount)).SingleLine()
			} else {
				ui.Text(c, "-").TextColor(theme.TextMuted)
			}
		}
	}).Grow(1).FillWidth()
}

func (s *State) renderAnalysisCategoriesTab(c *ui.Context, theme *ui.Theme) {
	ui.Column(c).Fill().Gap(10).Children(func() {
		ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
			ui.Text(c, s.tr("類別階層", "Category level")).FontSize(12).TextColor(theme.TextMuted)
			prevLevel := s.analysisCatLevel
			ui.Segmented(c, &s.analysisCatLevel, "L1", "L2", "L3", "L4", "L5")
			if s.analysisCatLevel != prevLevel {
				s.reloadMemo()
			}
		})
		var groups []analysiscore.SalesAnalysisCategoryGroup
		if s.analysisMemo != nil && len(s.analysisMemo.Periods) > 0 {
			groups = s.analysisMemo.Periods[0].AmountGroups
		}
		if len(groups) == 0 {
			ui.Text(c, s.tr("尚無類別彙總資料", "No category summary available")).TextColor(theme.TextMuted)
			return
		}
		var total float64
		for _, g := range groups {
			total += g.Amount
		}
		cols := []ui.TableColumn{
			{Title: s.tr("代碼", "Code"), Width: 110},
			{Title: s.tr("類別名稱", "Category")},
			{Title: s.tr("淨銷售額", "Net Sales"), Width: 140, Align: ui.End},
			{Title: s.tr("佔比", "Share"), Width: 100, Align: ui.End},
			{Title: s.tr("淨數量", "Net Qty"), Width: 110, Align: ui.End},
		}
		ui.Table(c.Key("categories-table"), &s.analysisTableCats, cols, len(groups), func(row, col int) {
			g := groups[row]
			switch col {
			case 0:
				ui.Text(c, g.Code).SingleLine()
			case 1:
				ui.Text(c, g.Name).SingleLine()
			case 2:
				ui.Text(c, formatMoney(g.Amount)).SingleLine()
			case 3:
				ui.Text(c, formatShare(g.Amount, total)).SingleLine()
			case 4:
				ui.Text(c, formatNumber(g.Quantity)).SingleLine()
			}
		}).Grow(1).FillWidth()
	})
}

func (s *State) renderAnalysisItemsTab(c *ui.Context, theme *ui.Theme) {
	ui.Column(c).Fill().Gap(10).Children(func() {
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
			if ui.SearchField(c.Key("item-search"), &s.analysisItemSearch).Placeholder(s.tr("搜尋貨號/品名/品牌/分類", "Search code/name/brand")).Width(240).Changed() {
				s.analysisItemPage = 0
				s.refreshItemsPage()
			}
			prevSort := s.analysisItemSort
			ui.Segmented(c, &s.analysisItemSort, s.tr("金額", "Amount"), s.tr("數量", "Qty"), s.tr("貨號", "Code"))
			if s.analysisItemSort != prevSort {
				s.analysisItemPage = 0
				s.refreshItemsPage()
			}
			if ui.Checkbox(c, &s.analysisExclGifts, s.tr("排除零元贈品", "Excl. $0 gifts")).Changed() {
				s.analysisItemPage = 0
				s.refreshItemsPage()
			}
			if ui.Checkbox(c, &s.analysisExclStamps, s.tr("排除印花", "Excl. stamps")).Changed() {
				s.analysisItemPage = 0
				s.refreshItemsPage()
			}
			ui.Spacer(c)
			ui.Text(c, fmt.Sprintf("%d %s", s.analysisItemResult.Total, s.tr("筆", "rows"))).FontSize(12).TextColor(theme.TextMuted)
			if ui.Button(c, s.tr("上一頁", "Prev")).Disabled(s.analysisItemPage <= 0).Clicked() {
				s.analysisItemPage--
				s.refreshItemsPage()
			}
			maxPage := 0
			if s.analysisItemResult.Limit > 0 && s.analysisItemResult.Total > 0 {
				maxPage = (s.analysisItemResult.Total - 1) / s.analysisItemResult.Limit
			}
			ui.Text(c, fmt.Sprintf("%d/%d", s.analysisItemPage+1, maxPage+1)).FontSize(12)
			if ui.Button(c, s.tr("下一頁", "Next")).Disabled(s.analysisItemPage >= maxPage).Clicked() {
				s.analysisItemPage++
				s.refreshItemsPage()
			}
		})

		items := s.analysisItemResult.Items
		cols := []ui.TableColumn{
			{Title: s.tr("門店", "Store"), Width: 110},
			{Title: s.tr("貨號", "Code"), Width: 100},
			{Title: s.tr("商品名稱", "Name")},
			{Title: s.tr("品牌", "Brand"), Width: 110},
			{Title: s.tr("分類1", "Cat 1"), Width: 110},
			{Title: s.tr("淨銷售額", "Net Sales"), Width: 110, Align: ui.End},
			{Title: s.tr("淨數量", "Net Qty"), Width: 85, Align: ui.End},
		}
		ui.Table(c.Key("items-table"), &s.analysisTableItems, cols, len(items), func(row, col int) {
			it := items[row]
			switch col {
			case 0:
				ui.Text(c, it.StoreLabel).SingleLine()
			case 1:
				ui.Text(c, it.ArticleCode).SingleLine()
			case 2:
				ui.Text(c, it.ArticleName).SingleLine()
			case 3:
				ui.Text(c, it.BrandName).SingleLine().TextColor(theme.TextMuted)
			case 4:
				ui.Text(c, it.Category1).SingleLine().TextColor(theme.TextMuted)
			case 5:
				ui.Text(c, formatMoney(it.NetSalesAmount)).SingleLine()
			case 6:
				ui.Text(c, formatNumber(it.NetQuantity)).SingleLine()
			}
		}).Grow(1).FillWidth()
	})
}

func (s *State) renderAnalysisWeeksTab(c *ui.Context, theme *ui.Theme) {
	weeks := s.analysisResult.Weeks
	if len(weeks) == 0 {
		ui.Text(c, s.tr("此報表未包含週比較資料", "No weekly comparison data in this report")).TextColor(theme.TextMuted)
		return
	}
	cols := []ui.TableColumn{
		{Title: s.tr("週區間", "Week"), Width: 190},
		{Title: s.tr("本週銷售", "Sales TW"), Width: 120, Align: ui.End},
		{Title: s.tr("上週銷售", "Sales LW"), Width: 120, Align: ui.End},
		{Title: s.tr("週增減", "WoW"), Width: 90, Align: ui.End},
		{Title: s.tr("平日(本)", "Weekday TW"), Width: 120, Align: ui.End},
		{Title: s.tr("假日(本)", "Weekend TW"), Width: 120, Align: ui.End},
		{Title: s.tr("本週客數", "Cust TW"), Width: 100, Align: ui.End},
		{Title: s.tr("上週客數", "Cust LW"), Width: 100, Align: ui.End},
	}
	ui.Table(c.Key("weeks-table"), &s.analysisTableWeeks, cols, len(weeks), func(row, col int) {
		w := weeks[row]
		switch col {
		case 0:
			ui.Text(c, fmt.Sprintf("%s ~ %s", w.From, w.To)).SingleLine()
		case 1:
			ui.Text(c, formatMoney(w.Totals.SalesTW)).SingleLine()
		case 2:
			ui.Text(c, formatMoney(w.Totals.SalesLW)).SingleLine()
		case 3:
			ui.Text(c, formatPct(w.Totals.SalesTW, w.Totals.SalesLW)).SingleLine()
		case 4:
			ui.Text(c, formatMoney(w.Totals.WeekdaySalesTW)).SingleLine()
		case 5:
			ui.Text(c, formatMoney(w.Totals.WeekendSalesTW)).SingleLine()
		case 6:
			ui.Text(c, formatNumber(w.Totals.CustomersTW)).SingleLine()
		case 7:
			ui.Text(c, formatNumber(w.Totals.CustomersLW)).SingleLine()
		}
	}).Grow(1).FillWidth()
}

func (s *State) renderAnalysisHistoryTab(c *ui.Context, theme *ui.Theme) {
	ui.Column(c).Fill().Gap(8).Children(func() {
		ui.Row(c).Gap(8).Children(func() {
			if ui.Button(c, s.tr("重新整理", "Refresh")).Clicked() {
				s.refreshHistory()
			}
			ui.Spacer(c)
			ui.Text(c, fmt.Sprintf("%d %s", len(s.analysisHistory), s.tr("筆歷史紀錄", "saved reports"))).FontSize(12).TextColor(theme.TextMuted)
		})
		if len(s.analysisHistory) == 0 {
			ui.Text(c, s.tr("尚無儲存的歷史摘要", "No saved report history yet")).TextColor(theme.TextMuted)
			return
		}
		cols := []ui.TableColumn{
			{Title: s.tr("名稱", "Name")},
			{Title: s.tr("區間", "Range"), Width: 185},
			{Title: s.tr("淨銷售額", "Net Sales"), Width: 130, Align: ui.End},
			{Title: s.tr("門店數", "Stores"), Width: 80, Align: ui.End},
			{Title: s.tr("儲存時間", "Saved"), Width: 170},
			{Title: s.tr("操作", "Action"), Width: 90},
		}
		ui.Table(c.Key("history-table"), &s.analysisTableHistory, cols, len(s.analysisHistory), func(row, col int) {
			h := s.analysisHistory[row]
			switch col {
			case 0:
				ui.Text(c, h.Name).SingleLine()
			case 1:
				ui.Text(c, fmt.Sprintf("%s ~ %s", h.From, h.To)).SingleLine()
			case 2:
				ui.Text(c, formatMoney(h.Totals.NetSalesAmount)).SingleLine()
			case 3:
				ui.Text(c, fmt.Sprint(len(h.Stores))).SingleLine()
			case 4:
				ui.Text(c, h.SavedAt).SingleLine().TextColor(theme.TextMuted)
			case 5:
				if ui.Button(c.Key("del-"+h.ID), s.tr("刪除", "Delete")).Clicked() {
					s.deleteHistory(h.ID)
				}
			}
		}).Grow(1).FillWidth()
	})
}

func (s *State) renderStorePickerModal(c *ui.Context, theme *ui.Theme) {
	if !s.analysisStoreModal {
		return
	}
	ui.Modal(c, &s.analysisStoreModal, func() {
		ui.Column(c).Width(520).Gap(10).Children(func() {
			ui.Text(c, s.tr("選擇門店", "Select stores")).FontSize(16).Bold()
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.SearchField(c.Key("store-search"), &s.analysisStoreSearch).Placeholder(s.tr("篩選代碼或名稱", "Filter id or name")).Grow(1)
				if ui.Button(c, s.tr("全選", "All")).Clicked() {
					for _, st := range s.analysisStores {
						s.analysisSelected[st.BusinessID] = true
					}
				}
				if ui.Button(c, s.tr("清除", "Clear")).Clicked() {
					s.analysisSelected = make(map[string]bool)
				}
			})
			q := strings.ToLower(strings.TrimSpace(s.analysisStoreSearch))
			ui.Scroll(c).Height(320).FillWidth().Border(1, theme.Border).Radius(theme.Radius).Padding(8).Children(func() {
				ui.Column(c).FillWidth().Gap(4).Children(func() {
					for _, st := range s.analysisStores {
						if q != "" && !strings.Contains(strings.ToLower(st.BusinessID+" "+st.Label), q) {
							continue
						}
						checked := s.analysisSelected[st.BusinessID]
						label := fmt.Sprintf("%s — %s", st.BusinessID, st.Label)
						if ui.Checkbox(c.Key("st-"+st.BusinessID), &checked, label).Changed() {
							if checked {
								s.analysisSelected[st.BusinessID] = true
							} else {
								delete(s.analysisSelected, st.BusinessID)
							}
						}
					}
				})
			})
			ui.Row(c).FillWidth().Justify(ui.End).Gap(8).Children(func() {
				ui.Text(c, fmt.Sprintf("%s %d / %d", s.tr("已選", "Selected"), len(s.analysisSelected), len(s.analysisStores))).TextColor(theme.TextMuted)
				ui.Spacer(c)
				if ui.PrimaryButton(c, s.tr("完成", "Done")).Clicked() {
					s.analysisStoreModal = false
				}
			})
		})
	})
}

func (s *State) storeButtonLabel() string {
	n := len(s.analysisSelected)
	if n == 0 {
		return s.tr("全部門店", "All stores")
	}
	return fmt.Sprintf("%s (%d)", s.tr("已選門店", "Stores"), n)
}

func (s *State) openStorePicker() {
	if len(s.analysisStores) > 0 {
		s.analysisStoreModal = true
		return
	}
	s.analysisErr = ""
	profileID := s.analysisProfileID
	s.runAsync(func() {
		stores, err := s.app.ListSalesAnalysisStores(desktop.ProfileIDRequest{ProfileID: profileID})
		s.update(func() {
			if err != nil {
				s.analysisErr = err.Error()
				return
			}
			s.analysisStores = stores
			s.analysisStoreModal = true
		})
	})
}

func (s *State) runSalesAnalysis() {
	s.analysisErr = ""
	s.analysisMsg = ""
	req := desktop.SalesAnalysisRequest{
		ProfileID:   s.analysisProfileID,
		Concurrency: s.settings.Concurrency,
	}
	for id, ok := range s.analysisSelected {
		if ok {
			req.StoreIDs = append(req.StoreIDs, id)
		}
	}
	if s.analysisMode == 0 {
		parts := strings.Split(strings.TrimSpace(s.analysisMonth), "-")
		if len(parts) != 2 {
			s.analysisErr = s.tr("月份格式錯誤，請輸入 YYYY-MM", "Invalid month format; use YYYY-MM")
			return
		}
		year, errY := strconv.Atoi(parts[0])
		monthInt, errM := strconv.Atoi(parts[1])
		if errY != nil || errM != nil || monthInt < 1 || monthInt > 12 {
			s.analysisErr = s.tr("月份格式錯誤，請輸入 YYYY-MM", "Invalid month format; use YYYY-MM")
			return
		}
		req.Periods = reportexport.BuildMonthComparisonPeriods(year, time.Month(monthInt), time.Now())
	} else {
		req.From = strings.TrimSpace(s.analysisFrom)
		req.To = strings.TrimSpace(s.analysisTo)
	}

	s.analysisBusy = true
	s.analysisProgress = 0
	s.analysisProgressText = s.tr("正在登入並準備查詢…", "Signing in and preparing queries…")

	s.runAsync(func() {
		res, err := s.app.RunSalesAnalysis(req)
		var memo *desktop.SalesAnalysisReportMemo
		if err == nil && res.OperationID != "" {
			if m, mErr := s.app.GetSalesAnalysisReportMemo(desktop.SalesAnalysisReportMemoRequest{
				OperationID:   res.OperationID,
				CategoryLevel: fmt.Sprintf("category%d", s.analysisCatLevel+1),
			}); mErr == nil {
				memo = &m
			}
		}
		s.update(func() {
			s.analysisBusy = false
			s.analysisProgress = 0
			s.analysisProgressText = ""
			if err != nil {
				s.analysisErr = err.Error()
				return
			}
			s.analysisResult = &res
			s.analysisOpID = res.OperationID
			s.analysisSavedAt = ""
			s.analysisMemo = memo
			if len(res.Periods) > 0 {
				s.analysisItemPeriod = res.Periods[0].Key
			}
			s.analysisItemPage = 0
			s.refreshItemsPage()
			s.analysisMsg = s.tr("銷售分析完成", "Sales analysis complete")
		})
	})
}

func (s *State) retrySalesAnalysis() {
	if s.analysisOpID == "" {
		return
	}
	opID := s.analysisOpID
	s.analysisBusy = true
	s.analysisErr = ""
	s.analysisProgressText = s.tr("重試失敗門店…", "Retrying failed stores…")
	s.runAsync(func() {
		res, err := s.app.RetrySalesAnalysis(desktop.OperationRequest{OperationID: opID})
		s.update(func() {
			s.analysisBusy = false
			s.analysisProgressText = ""
			if err != nil {
				s.analysisErr = err.Error()
				return
			}
			s.analysisResult = &res
			s.analysisOpID = res.OperationID
			s.reloadMemo()
			s.refreshItemsPage()
		})
	})
}

func (s *State) cancelSalesAnalysis() {
	if s.analysisOpID == "" {
		return
	}
	opID := s.analysisOpID
	s.runAsync(func() {
		_ = s.app.CancelSalesAnalysis(desktop.OperationRequest{OperationID: opID})
	})
}

func (s *State) clearSalesAnalysis() {
	opID := s.analysisOpID
	s.runAsync(func() {
		err := s.app.ClearSalesAnalysis(desktop.OperationRequest{OperationID: opID})
		s.update(func() {
			if err != nil {
				s.analysisErr = err.Error()
				return
			}
			s.analysisResult = nil
			s.analysisMemo = nil
			s.analysisOpID = ""
			s.analysisSavedAt = ""
			s.analysisItemResult = reportexport.UnpackedItemPage{}
			s.toast(s.tr("已清除報表", "Report cleared"))
		})
	})
}

func (s *State) reloadMemo() {
	if s.analysisResult == nil || s.analysisResult.OperationID == "" {
		return
	}
	opID := s.analysisResult.OperationID
	level := fmt.Sprintf("category%d", s.analysisCatLevel+1)
	s.runAsync(func() {
		m, err := s.app.GetSalesAnalysisReportMemo(desktop.SalesAnalysisReportMemoRequest{
			OperationID:   opID,
			CategoryLevel: level,
		})
		if err != nil {
			return
		}
		s.update(func() {
			s.analysisMemo = &m
		})
	})
}

func (s *State) refreshItemsPage() {
	if s.analysisResult == nil || s.analysisResult.OperationID == "" {
		return
	}
	opID := s.analysisResult.OperationID
	periodKey := s.analysisItemPeriod
	if periodKey == "" {
		periodKey = "current"
	}
	var stores []analysiscore.SalesAnalysisStoreSummary
	for _, p := range s.analysisResult.Periods {
		if p.Key == periodKey && len(p.Stores) > 0 {
			stores = p.Stores
			break
		}
	}
	if len(stores) == 0 {
		stores = s.analysisResult.Stores
	}
	sortBy := "amount"
	switch s.analysisItemSort {
	case 1:
		sortBy = "qty"
	case 2:
		sortBy = "code"
	}
	filter := reportexport.ItemFilter{
		Search:           s.analysisItemSearch,
		ExcludeZeroGifts: s.analysisExclGifts,
		ExcludeStamps:    s.analysisExclStamps,
		SortBy:           sortBy,
		Descending:       s.analysisItemSort != 2,
		Offset:           s.analysisItemPage * 50,
		Limit:            50,
	}
	s.runAsync(func() {
		packed, err := s.app.GetSalesAnalysisItems(desktop.SalesAnalysisItemsRequest{
			OperationID: opID,
			PeriodKey:   periodKey,
		})
		if err != nil {
			return
		}
		page := reportexport.UnpackAndFilterItems(packed, stores, filter)
		s.update(func() {
			s.analysisItemResult = page
		})
	})
}

func (s *State) exportSalesText(format string) {
	if s.analysisResult == nil {
		return
	}
	res := s.analysisResult
	memo := s.analysisMemo
	s.runAsync(func() {
		dirs, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:    s.win,
			Title:     s.tr("選擇匯出資料夾", "Choose export folder"),
			Directory: true,
		})
		if err != nil || len(dirs) == 0 || dirs[0] == "" {
			return
		}
		dir := dirs[0]
		var data []byte
		ext := format
		if format == "json" {
			data, err = reportexport.BuildJSONBriefing(res, reportexport.BriefingOptions{Memo: memo})
		} else {
			ext = "md"
			data = []byte(reportexport.BuildMarkdownBriefing(res, reportexport.BriefingOptions{Memo: memo}))
		}
		if err != nil {
			s.update(func() { s.analysisErr = err.Error() })
			return
		}
		filename := fmt.Sprintf("rta-sales-%s-%s.%s", res.From, res.To, ext)
		saved, err := s.app.ExportSalesAnalysisTextToPath(dir, filename, data)
		s.update(func() {
			if err != nil {
				s.analysisErr = err.Error()
				return
			}
			s.analysisMsg = s.tr("已匯出：", "Exported: ") + saved
			s.toast(s.tr("匯出完成", "Export complete"))
		})
	})
}

func (s *State) exportSalesExcel() {
	if s.analysisResult == nil {
		return
	}
	res := s.analysisResult
	memo := s.analysisMemo
	s.runAsync(func() {
		dirs, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:    s.win,
			Title:     s.tr("選擇匯出資料夾", "Choose export folder"),
			Directory: true,
		})
		if err != nil || len(dirs) == 0 || dirs[0] == "" {
			return
		}
		dir := dirs[0]
		filename := fmt.Sprintf("rta-sales-%s-%s.xlsx", res.From, res.To)
		wbReq := reportexport.BuildAnalysisWorkbookRequest(filename, res, memo)
		saved, err := s.app.WriteSalesAnalysisWorkbookToPath(dir, wbReq)
		s.update(func() {
			if err != nil {
				s.analysisErr = err.Error()
				return
			}
			s.analysisMsg = s.tr("已匯出 Excel：", "Exported Excel: ") + saved
			s.toast(s.tr("Excel 匯出完成", "Excel exported"))
		})
	})
}

func (s *State) refreshHistory() {
	s.runAsync(func() {
		history, err := s.app.ListReportHistory()
		if err != nil {
			return
		}
		s.update(func() {
			s.analysisHistory = history
		})
	})
}

func (s *State) saveCurrentToHistory() {
	if s.analysisResult == nil || !s.analysisResult.Complete {
		s.analysisErr = s.tr("只能儲存完整查詢的報表", "Only complete reports can be saved to history")
		return
	}
	res := s.analysisResult
	id := randomUUIDv4()
	rec := desktop.HistoryReport{
		Version:    1,
		ID:         id,
		SavedAt:    time.Now().Format(time.RFC3339),
		Name:       fmt.Sprintf("%s ~ %s", res.From, res.To),
		From:       res.From,
		To:         res.To,
		Scope:      "native",
		ScopeLabel: fmt.Sprintf("%d stores", res.SuccessfulStores),
		Complete:   true,
		Totals:     res.Totals,
		Stores:     res.Stores,
	}
	s.runAsync(func() {
		err := s.app.SaveReportHistory(rec)
		history, _ := s.app.ListReportHistory()
		s.update(func() {
			if err != nil {
				s.analysisErr = err.Error()
				return
			}
			s.analysisHistory = history
			s.toast(s.tr("已儲存至歷史紀錄", "Saved to history"))
		})
	})
}

func (s *State) deleteHistory(id string) {
	s.runAsync(func() {
		_ = s.app.DeleteReportHistory(id)
		history, _ := s.app.ListReportHistory()
		s.update(func() {
			s.analysisHistory = history
		})
	})
}

func randomUUIDv4() string {
	now := uint64(time.Now().UnixNano())
	return fmt.Sprintf("%08x-%04x-4%03x-a%03x-%012x",
		uint32(now>>32), uint16(now>>16), uint16(now&0x0fff), uint16((now>>8)&0x0fff), now&0xffffffffffff)
}

var _ = math.Abs
