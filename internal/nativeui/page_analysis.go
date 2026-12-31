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
)

func (s *State) renderAnalysisPage(c *ui.Context, p *palette) {
	ui.Column(c).Fill().Padding(20, 24, 24, 24).Gap(16).Children(func() {
		// Top filter & action bar card
		surfaceCard(c, p).FillWidth().Padding(14, 18, 14, 18).Gap(12).Children(func() {
			ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Wrap().Children(func() {
				// Account selector
				opts := []string{s.tr("全部啟用帳號（自動路由）", "All enabled accounts (auto)")}
				selectedOpt := opts[0]
				for _, prof := range s.profiles {
					if !prof.Enabled {
						continue
					}
					label := prof.DisplayName
					opts = append(opts, label)
					if prof.ID == s.analysisProfileID {
						selectedOpt = label
					}
				}
				ui.Text(c, s.tr("帳號", "Account")).FontSize(13).FontWeight(500).TextColor(p.muted)
				if ui.Select(c.Key("analysis-profile"), &selectedOpt, opts).Width(235).Changed() {
					s.analysisProfileID = ""
					for _, prof := range s.profiles {
						if prof.Enabled && prof.DisplayName == selectedOpt {
							s.analysisProfileID = prof.ID
							break
						}
					}
					s.analysisStores = nil
					s.analysisSelected = make(map[string]bool)
				}

				if softButton(c, p, s.storeButtonLabel(), iconStore, s.analysisBusy).Clicked() {
					s.openStorePicker()
				}

				segmentedControl(c, p, "analysis-mode", s.tr("查詢模式", "Query mode"), &s.analysisMode,
					[]string{s.tr("月比較", "Month"), s.tr("日期區間", "Date range")}, 88)

				if s.analysisMode == 0 {
					ui.TextInput(c.Key("analysis-month"), &s.analysisMonth).Placeholder("2026-08").Width(108)
				} else {
					ui.TextInput(c.Key("analysis-from"), &s.analysisFrom).Placeholder("YYYY-MM-DD").Width(118)
					ui.Text(c, "~").FontSize(13.5).TextColor(p.muted)
					ui.TextInput(c.Key("analysis-to"), &s.analysisTo).Placeholder("YYYY-MM-DD").Width(118)
				}

				ui.Spacer(c)

				if s.analysisResult != nil && !s.analysisResult.Complete && !s.analysisBusy {
					if softButton(c, p, s.tr("重試失敗", "Retry failed"), iconRefresh, false).Clicked() {
						s.retrySalesAnalysis()
					}
				}
				if s.analysisBusy {
					if dangerButton(c, p, s.tr("取消", "Cancel"), iconStop, false).Clicked() {
						s.cancelSalesAnalysis()
					}
				} else {
					if primaryButton(c, p, s.tr("執行分析", "Run analysis"), iconPlay, false).Clicked() {
						s.runSalesAnalysis()
					}
				}
			})

			if s.analysisBusy {
				ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Children(func() {
					ui.Progress(c, s.analysisProgress).Grow(1)
					ui.Text(c, fmt.Sprintf("%.0f%%", s.analysisProgress*100)).FontSize(12.5).FontWeight(600).TextColor(p.accentInk).NoWrap()
					ui.Text(c, s.analysisProgressText).FontSize(12.5).TextColor(p.muted).SingleLine()
				})
			}
			if s.analysisErr != "" {
				noticeBannerTone(c, p, p.bad, iconAlert, s.analysisErr)
			}
			if s.analysisMsg != "" {
				noticeBannerTone(c, p, p.good, iconCheck, s.analysisMsg)
			}
		})

		// Export strip + saved timestamp
		if s.analysisResult != nil {
			ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
				if softButton(c, p, s.tr("匯出 AI Markdown (.md)", "Export Markdown (.md)"), iconFileText, false).Height(32).Clicked() {
					s.exportSalesText("md")
				}
				if softButton(c, p, s.tr("匯出 JSON (.json)", "Export JSON (.json)"), iconDownload, false).Height(32).Clicked() {
					s.exportSalesText("json")
				}
				if softButton(c, p, s.tr("匯出 Excel (.xlsx)", "Export Excel (.xlsx)"), iconExcel, false).Height(32).Clicked() {
					s.exportSalesExcel()
				}
				if ghostButton(c, p, s.tr("儲存到歷史", "Save to history"), iconBookmark, false).Clicked() {
					s.saveCurrentToHistory()
				}
				if ghostButton(c, p, s.tr("清除報表", "Clear"), iconTrash, s.analysisBusy).Clicked() {
					s.clearSalesAnalysis()
				}
				ui.Spacer(c)
				if s.analysisSavedAt != "" {
					ui.Text(c, fmt.Sprintf("%s %s",
						s.tr("已載入快取報表時間：", "Cached report saved at:"),
						s.analysisSavedAt,
					)).FontSize(12.5).TextColor(p.muted).SingleLine()
				} else {
					ui.Text(c, s.tr("提示：CJK PDF 報表將於後續版本移植至純 Go", "Note: CJK PDF export will be ported to pure Go in a follow-up")).FontSize(12.5).TextColor(p.muted).SingleLine()
				}
			})
		}

		// Sliding underline sub-tabs
		underlineTabs(c, p, "analysis-tabs", s.tr("分析檢視", "Analysis views"), &s.analysisTab, []string{
			s.tr("總覽", "Overview"),
			s.tr("門店比較", "Stores"),
			s.tr("類別", "Categories"),
			s.tr("商品明細", "Products"),
			s.tr("週比較", "Weekly"),
			s.tr("歷史", "History"),
		})

		ui.Column(c).Grow(1).MinHeight(0).FillWidth().Children(func() {
			if s.analysisTab == 5 {
				s.renderAnalysisHistoryTab(c, p)
				return
			}
			if s.analysisResult == nil {
				emptyState(c, p, iconAnalysis,
					s.tr("尚無銷售分析報表", "No sales analysis report yet"),
					s.tr("請先於上方選擇帳號與期間後點擊「執行分析」。", "Select an account and period above, then click Run analysis."),
				)
				return
			}
			switch s.analysisTab {
			case 0:
				s.renderAnalysisOverviewTab(c, p)
			case 1:
				s.renderAnalysisStoresTab(c, p)
			case 2:
				s.renderAnalysisCategoriesTab(c, p)
			case 3:
				s.renderAnalysisItemsTab(c, p)
			case 4:
				s.renderAnalysisWeeksTab(c, p)
			}
		})
	})
}

func (s *State) renderAnalysisOverviewTab(c *ui.Context, p *palette) {
	res := s.analysisResult
	ui.Scroll(c.Key("tab-overview")).Grow(1).FillWidth().Children(func() {
		ui.Column(c).FillWidth().Gap(18).Padding(0, 2, 16, 0).Children(func() {
			// Compute period delta badge if at least 2 periods exist.
			netDeltaText := ""
			netDeltaTone := p.good
			var netDeltaIcon *ui.SVG
			if len(res.Periods) >= 2 && res.Periods[1].Totals.NetSalesAmount != 0 {
				cur := res.Periods[0].Totals.NetSalesAmount
				base := res.Periods[1].Totals.NetSalesAmount
				netDeltaText = formatPct(cur, base)
				if cur < base {
					netDeltaTone = p.bad
					netDeltaIcon = iconTrendDown
				} else {
					netDeltaTone = p.good
					netDeltaIcon = iconTrendUp
				}
			}

			txText := "-"
			aovText := "-"
			if res.Totals.TransactionCount != nil {
				txText = formatNumber(*res.Totals.TransactionCount)
				if *res.Totals.TransactionCount > 0 {
					aovText = formatMoney(res.Totals.NetSalesAmount / *res.Totals.TransactionCount)
				}
			}

			// Spacious KPI cards row
			ui.Row(c).FillWidth().Gap(16).AlignItems(ui.Stretch).Wrap().Children(func() {
				kpiMetricCard(c, p, iconDollar,
					s.tr("淨銷售額", "Net Sales"),
					formatMoney(res.Totals.NetSalesAmount),
					fmt.Sprintf("%s ~ %s", res.From, res.To),
					netDeltaText, netDeltaTone, netDeltaIcon,
				)
				kpiMetricCard(c, p, iconTrendUp,
					s.tr("銷售額", "Sales Amount"),
					formatMoney(res.Totals.SaleAmount),
					fmt.Sprintf("%s %s", s.tr("退貨", "Returns"), formatMoney(res.Totals.ReturnAmount)),
					"", p.info, nil,
				)
				kpiMetricCard(c, p, iconPackage,
					s.tr("淨數量", "Net Quantity"),
					formatNumber(res.Totals.NetQuantity),
					fmt.Sprintf("%d/%d %s", res.SuccessfulStores, res.SelectedStores, s.tr("門店", "stores")),
					"", p.info, nil,
				)
				kpiMetricCard(c, p, iconReceipt,
					s.tr("交易筆數", "Transactions"),
					txText,
					fmt.Sprintf("%s %s", s.tr("客單價", "Basket"), aovText),
					"", p.info, nil,
				)
			})

			// Issues notice
			if len(res.Issues) > 0 {
				noticeBannerTone(c, p, p.warn, iconAlert,
					fmt.Sprintf("%s (%d)", s.tr("部分查詢發生問題，可點擊「重試失敗」補抓", "Some store queries failed; click Retry failed"), len(res.Issues)),
				)
			}

			// Interactive Period Comparison chart card
			if len(res.Periods) > 0 {
				surfaceCard(c, p).FillWidth().Padding(20, 22, 18, 22).Gap(16).Children(func() {
					labels := make([]string, 0, len(res.Periods))
					vals := make([]float64, 0, len(res.Periods))
					for _, per := range res.Periods {
						labels = append(labels, per.Label)
						vals = append(vals, per.Totals.NetSalesAmount)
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
						return fmt.Sprintf("%s (%s~%s): %s", per.Label, per.From, per.To, formatMoney(per.Totals.NetSalesAmount))
					})
				})
			}

			// Top products card
			var topItems []analysiscore.SalesAnalysisRankedItem
			if s.analysisMemo != nil && len(s.analysisMemo.Periods) > 0 && len(s.analysisMemo.Periods[0].TopAmount) > 0 {
				topItems = s.analysisMemo.Periods[0].TopAmount
			} else if len(res.Periods) > 0 {
				topItems = res.Periods[0].TopAmount
			}
			if len(topItems) > 0 {
				limit := len(topItems)
				if limit > 25 {
					limit = 25
				}
				surfaceCard(c, p).FillWidth().Padding(20, 22, 16, 22).Gap(14).Children(func() {
					cardHeader(c, p,
						s.tr("熱銷商品排行（依金額）", "Top Products (by Amount)"),
						fmt.Sprintf("%s %d %s", s.tr("顯示前", "Showing top"), limit, s.tr("筆商品", "products")),
						nil,
					)
					cols := []ui.TableColumn{
						{Title: "#", Width: 52, Align: ui.Center},
						{Title: s.tr("貨號", "Code"), Width: 120},
						{Title: s.tr("商品名稱", "Name")},
						{Title: s.tr("品牌", "Brand"), Width: 140},
						{Title: s.tr("淨銷售額", "Net Sales"), Width: 130, Align: ui.End},
						{Title: s.tr("淨數量", "Net Qty"), Width: 96, Align: ui.End},
					}
					ui.Table(c.Key("top-products"), &s.analysisTableTop, cols, limit, func(row, col int) {
						it := topItems[row]
						switch col {
						case 0:
							rank := fmt.Sprint(row + 1)
							if row < 3 {
								countPill(c, p, rank, true)
							} else {
								ui.Text(c, rank).FontSize(13).TextColor(p.muted).NoWrap()
							}
						case 1:
							ui.Text(c, it.Code).FontSize(13.5).TextColor(p.muted).SingleLine()
						case 2:
							ui.Text(c, it.Name).FontSize(13.5).FontWeight(500).TextColor(p.ink).SingleLine()
						case 3:
							ui.Text(c, it.Brand).FontSize(13.5).TextColor(p.muted).SingleLine()
						case 4:
							ui.Text(c, formatMoney(it.Amount)).FontSize(13.5).FontWeight(600).TextColor(p.ink).SingleLine()
						case 5:
							ui.Text(c, formatNumber(it.Quantity)).FontSize(13.5).TextColor(p.body).SingleLine()
						}
					}).Height(320).FillWidth()
				})
			}
		})
	})
}

func (s *State) renderAnalysisStoresTab(c *ui.Context, p *palette) {
	stores := s.analysisResult.Stores
	if len(stores) == 0 {
		emptyState(c, p, iconStore, s.tr("無門店資料", "No store data"), "")
		return
	}
	surfaceCard(c, p).Fill().Padding(18, 20, 16, 20).Gap(12).Children(func() {
		cardHeader(c, p,
			s.tr("門店銷售比較", "Store Comparison"),
			fmt.Sprintf("%d %s", len(stores), s.tr("間門店", "stores")),
			nil,
		)
		cols := []ui.TableColumn{
			{Title: s.tr("門店代碼", "Store ID"), Width: 112},
			{Title: s.tr("門店名稱", "Store Name")},
			{Title: s.tr("淨銷售額", "Net Sales"), Width: 132, Align: ui.End},
			{Title: s.tr("銷售額", "Sales"), Width: 132, Align: ui.End},
			{Title: s.tr("退貨額", "Returns"), Width: 120, Align: ui.End},
			{Title: s.tr("淨數量", "Net Qty"), Width: 100, Align: ui.End},
			{Title: s.tr("交易筆數", "Transactions"), Width: 100, Align: ui.End},
			{Title: s.tr("客單價", "Basket"), Width: 100, Align: ui.End},
		}
		ui.Table(c.Key("stores-table"), &s.analysisTableStores, cols, len(stores), func(row, col int) {
			st := stores[row]
			switch col {
			case 0:
				ui.Text(c, st.BusinessID).FontSize(13.5).TextColor(p.muted).SingleLine()
			case 1:
				ui.Text(c, st.Label).FontSize(13.5).FontWeight(500).TextColor(p.ink).SingleLine()
			case 2:
				ui.Text(c, formatMoney(st.Totals.NetSalesAmount)).FontSize(13.5).FontWeight(600).TextColor(p.ink).SingleLine()
			case 3:
				ui.Text(c, formatMoney(st.Totals.SaleAmount)).FontSize(13.5).TextColor(p.body).SingleLine()
			case 4:
				ui.Text(c, formatMoney(st.Totals.ReturnAmount)).FontSize(13.5).TextColor(p.muted).SingleLine()
			case 5:
				ui.Text(c, formatNumber(st.Totals.NetQuantity)).FontSize(13.5).TextColor(p.body).SingleLine()
			case 6:
				if st.Totals.TransactionCount != nil {
					ui.Text(c, formatNumber(*st.Totals.TransactionCount)).FontSize(13.5).TextColor(p.body).SingleLine()
				} else {
					ui.Text(c, "-").TextColor(p.muted)
				}
			case 7:
				if st.Totals.TransactionCount != nil && *st.Totals.TransactionCount > 0 {
					ui.Text(c, formatMoney(st.Totals.NetSalesAmount / *st.Totals.TransactionCount)).FontSize(13.5).TextColor(p.body).SingleLine()
				} else {
					ui.Text(c, "-").TextColor(p.muted)
				}
			}
		}).Grow(1).FillWidth()
	})
}

func (s *State) renderAnalysisCategoriesTab(c *ui.Context, p *palette) {
	ui.Column(c).Fill().Gap(14).Children(func() {
		ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Children(func() {
			ui.Text(c, s.tr("類別階層", "Category level")).FontSize(13.5).FontWeight(500).TextColor(p.body)
			if segmentedControl(c, p, "cat-level", s.tr("類別階層", "Category level"), &s.analysisCatLevel, []string{"L1", "L2", "L3", "L4", "L5"}, 52) {
				s.reloadMemo()
			}
			ui.Spacer(c)
		})
		var groups []analysiscore.SalesAnalysisCategoryGroup
		if s.analysisMemo != nil && len(s.analysisMemo.Periods) > 0 {
			groups = s.analysisMemo.Periods[0].AmountGroups
		}
		if len(groups) == 0 {
			emptyState(c, p, iconLayers, s.tr("尚無類別彙總資料", "No category summary available"), "")
			return
		}
		var total float64
		for _, g := range groups {
			total += g.Amount
		}
		winW, _ := c.Size()
		if winW >= 1120 {
			ui.Row(c).Grow(1).MinHeight(0).FillWidth().Gap(16).AlignItems(ui.Stretch).Children(func() {
				surfaceCard(c, p).Width(310).FillHeight().Padding(20, 20, 18, 20).Gap(14).Shrink(0).Children(func() {
					cardHeader(c, p, s.tr("類別佔比", "Category Share"), fmt.Sprintf("L%d", s.analysisCatLevel+1), nil)
					categoryDonutChart(c, p, s.tr("類別佔比", "Category Share"), s.tr("總淨銷售額", "Total"), s.tr("其他", "Others"), groups, total)
				})
				s.renderCategoryTableCard(c, p, groups, total)
			})
		} else {
			s.renderCategoryTableCard(c, p, groups, total)
		}
	})
}

func (s *State) renderCategoryTableCard(c *ui.Context, p *palette, groups []analysiscore.SalesAnalysisCategoryGroup, total float64) {
	surfaceCard(c, p).Grow(1).MinWidth(0).FillHeight().Padding(18, 20, 16, 20).Gap(12).Children(func() {
		cardHeader(c, p,
			s.tr("類別彙總明細", "Category Breakdown"),
			fmt.Sprintf("%d %s", len(groups), s.tr("個類別", "categories")),
			nil,
		)
		cols := []ui.TableColumn{
			{Title: s.tr("代碼", "Code"), Width: 100},
			{Title: s.tr("類別名稱", "Category")},
			{Title: s.tr("淨銷售額", "Net Sales"), Width: 132, Align: ui.End},
			{Title: s.tr("佔比", "Share"), Width: 150},
			{Title: s.tr("淨數量", "Net Qty"), Width: 100, Align: ui.End},
		}
		ui.Table(c.Key("categories-table"), &s.analysisTableCats, cols, len(groups), func(row, col int) {
			g := groups[row]
			switch col {
			case 0:
				ui.Text(c, g.Code).FontSize(13.5).TextColor(p.muted).SingleLine()
			case 1:
				ui.Text(c, g.Name).FontSize(13.5).FontWeight(500).TextColor(p.ink).SingleLine()
			case 2:
				ui.Text(c, formatMoney(g.Amount)).FontSize(13.5).FontWeight(600).TextColor(p.ink).SingleLine()
			case 3:
				ratio := 0.0
				if total > 0 {
					ratio = g.Amount / total
				}
				inlineShareBar(c, p, ratio, formatShare(g.Amount, total))
			case 4:
				ui.Text(c, formatNumber(g.Quantity)).FontSize(13.5).TextColor(p.body).SingleLine()
			}
		}).Grow(1).FillWidth()
	})
}

func (s *State) renderAnalysisItemsTab(c *ui.Context, p *palette) {
	ui.Column(c).Fill().Gap(14).Children(func() {
		surfaceCard(c, p).FillWidth().Padding(12, 16, 12, 16).Children(func() {
			ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Wrap().Children(func() {
				if _, changed := searchBox(c, p, "item-search", &s.analysisItemSearch, s.tr("搜尋貨號/品名/品牌/分類", "Search code/name/brand"), 260); changed {
					s.analysisItemPage = 0
					s.refreshItemsPage()
				}
				if segmentedControl(c, p, "item-sort", s.tr("排序", "Sort"), &s.analysisItemSort,
					[]string{s.tr("金額", "Amount"), s.tr("數量", "Qty"), s.tr("貨號", "Code")}, 66) {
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
				countPill(c, p, fmt.Sprintf("%d %s", s.analysisItemResult.Total, s.tr("筆", "rows")), false)
				if softButton(c, p, s.tr("上一頁", "Prev"), nil, s.analysisItemPage <= 0).Height(32).Clicked() {
					s.analysisItemPage--
					s.refreshItemsPage()
				}
				maxPage := 0
				if s.analysisItemResult.Limit > 0 && s.analysisItemResult.Total > 0 {
					maxPage = (s.analysisItemResult.Total - 1) / s.analysisItemResult.Limit
				}
				ui.Text(c, fmt.Sprintf("%d / %d", s.analysisItemPage+1, maxPage+1)).FontSize(13).FontWeight(500).TextColor(p.body).NoWrap()
				if softButton(c, p, s.tr("下一頁", "Next"), nil, s.analysisItemPage >= maxPage).Height(32).Clicked() {
					s.analysisItemPage++
					s.refreshItemsPage()
				}
			})
		})

		surfaceCard(c, p).Grow(1).MinHeight(0).FillWidth().Padding(14, 18, 14, 18).Children(func() {
			items := s.analysisItemResult.Items
			cols := []ui.TableColumn{
				{Title: s.tr("門店", "Store"), Width: 112},
				{Title: s.tr("貨號", "Code"), Width: 108},
				{Title: s.tr("商品名稱", "Name")},
				{Title: s.tr("品牌", "Brand"), Width: 120},
				{Title: s.tr("分類1", "Cat 1"), Width: 116},
				{Title: s.tr("淨銷售額", "Net Sales"), Width: 120, Align: ui.End},
				{Title: s.tr("淨數量", "Net Qty"), Width: 90, Align: ui.End},
			}
			ui.Table(c.Key("items-table"), &s.analysisTableItems, cols, len(items), func(row, col int) {
				it := items[row]
				switch col {
				case 0:
					ui.Text(c, it.StoreLabel).FontSize(13.5).TextColor(p.body).SingleLine()
				case 1:
					ui.Text(c, it.ArticleCode).FontSize(13.5).TextColor(p.muted).SingleLine()
				case 2:
					ui.Text(c, it.ArticleName).FontSize(13.5).FontWeight(500).TextColor(p.ink).SingleLine()
				case 3:
					ui.Text(c, it.BrandName).FontSize(13.5).TextColor(p.muted).SingleLine()
				case 4:
					ui.Text(c, it.Category1).FontSize(13.5).TextColor(p.muted).SingleLine()
				case 5:
					ui.Text(c, formatMoney(it.NetSalesAmount)).FontSize(13.5).FontWeight(600).TextColor(p.ink).SingleLine()
				case 6:
					ui.Text(c, formatNumber(it.NetQuantity)).FontSize(13.5).TextColor(p.body).SingleLine()
				}
			}).Grow(1).FillWidth()
		})
	})
}

func (s *State) renderAnalysisWeeksTab(c *ui.Context, p *palette) {
	weeks := s.analysisResult.Weeks
	if len(weeks) == 0 {
		emptyState(c, p, iconActivity, s.tr("此報表未包含週比較資料", "No weekly comparison data in this report"), "")
		return
	}
	ui.Scroll(c.Key("tab-weeks")).Grow(1).FillWidth().Children(func() {
		ui.Column(c).FillWidth().Gap(16).Padding(0, 2, 16, 0).Children(func() {
			surfaceCard(c, p).FillWidth().Padding(20, 22, 18, 22).Gap(14).Children(func() {
				cardHeader(c, p,
					s.tr("週銷售額對比", "Weekly Sales Comparison"),
					fmt.Sprintf("%d %s", len(weeks), s.tr("週", "weeks")),
					nil,
				)
				weeklyCompareChart(c, p,
					s.tr("週銷售額對比", "Weekly Sales Comparison"),
					s.tr("本週銷售", "Sales TW"),
					s.tr("上週銷售", "Sales LW"),
					weeks,
				)
			})

			surfaceCard(c, p).FillWidth().Padding(18, 20, 16, 20).Gap(12).Children(func() {
				cols := []ui.TableColumn{
					{Title: s.tr("週區間", "Week"), Width: 196},
					{Title: s.tr("本週銷售", "Sales TW"), Width: 124, Align: ui.End},
					{Title: s.tr("上週銷售", "Sales LW"), Width: 124, Align: ui.End},
					{Title: s.tr("週增減", "WoW"), Width: 102, Align: ui.Center},
					{Title: s.tr("平日(本)", "Weekday TW"), Width: 120, Align: ui.End},
					{Title: s.tr("假日(本)", "Weekend TW"), Width: 120, Align: ui.End},
					{Title: s.tr("本週客數", "Cust TW"), Width: 96, Align: ui.End},
					{Title: s.tr("上週客數", "Cust LW"), Width: 96, Align: ui.End},
				}
				ui.Table(c.Key("weeks-table"), &s.analysisTableWeeks, cols, len(weeks), func(row, col int) {
					w := weeks[row]
					switch col {
					case 0:
						ui.Text(c, fmt.Sprintf("%s ~ %s", w.From, w.To)).FontSize(13.5).FontWeight(500).TextColor(p.ink).SingleLine()
					case 1:
						ui.Text(c, formatMoney(w.Totals.SalesTW)).FontSize(13.5).FontWeight(600).TextColor(p.ink).SingleLine()
					case 2:
						ui.Text(c, formatMoney(w.Totals.SalesLW)).FontSize(13.5).TextColor(p.muted).SingleLine()
					case 3:
						pct := formatPct(w.Totals.SalesTW, w.Totals.SalesLW)
						if pct == "-" {
							ui.Text(c, "-").TextColor(p.muted)
						} else if w.Totals.SalesTW >= w.Totals.SalesLW {
							deltaPill(c, p, pct, p.good, nil)
						} else {
							deltaPill(c, p, pct, p.bad, nil)
						}
					case 4:
						ui.Text(c, formatMoney(w.Totals.WeekdaySalesTW)).FontSize(13.5).TextColor(p.body).SingleLine()
					case 5:
						ui.Text(c, formatMoney(w.Totals.WeekendSalesTW)).FontSize(13.5).TextColor(p.body).SingleLine()
					case 6:
						ui.Text(c, formatNumber(w.Totals.CustomersTW)).FontSize(13.5).TextColor(p.body).SingleLine()
					case 7:
						ui.Text(c, formatNumber(w.Totals.CustomersLW)).FontSize(13.5).TextColor(p.muted).SingleLine()
					}
				}).Height(280).FillWidth()
			})
		})
	})
}

func (s *State) renderAnalysisHistoryTab(c *ui.Context, p *palette) {
	ui.Column(c).Fill().Gap(14).Children(func() {
		ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
			if softButton(c, p, s.tr("重新整理", "Refresh"), iconRefresh, false).Clicked() {
				s.refreshHistory()
			}
			ui.Spacer(c)
			countPill(c, p, fmt.Sprintf("%d %s", len(s.analysisHistory), s.tr("筆歷史紀錄", "saved reports")), false)
		})
		if len(s.analysisHistory) == 0 {
			emptyState(c, p, iconBookmark, s.tr("尚無儲存的歷史摘要", "No saved report history yet"), s.tr("執行完整查詢後點擊「儲存到歷史」即可建立紀錄。", "Run a complete analysis and click Save to history to keep a snapshot."))
			return
		}
		surfaceCard(c, p).Grow(1).MinHeight(0).FillWidth().Padding(14, 18, 14, 18).Children(func() {
			cols := []ui.TableColumn{
				{Title: s.tr("名稱", "Name")},
				{Title: s.tr("區間", "Range"), Width: 192},
				{Title: s.tr("淨銷售額", "Net Sales"), Width: 132, Align: ui.End},
				{Title: s.tr("門店數", "Stores"), Width: 84, Align: ui.End},
				{Title: s.tr("儲存時間", "Saved"), Width: 176},
				{Title: s.tr("操作", "Action"), Width: 96, Align: ui.Center},
			}
			ui.Table(c.Key("history-table"), &s.analysisTableHistory, cols, len(s.analysisHistory), func(row, col int) {
				h := s.analysisHistory[row]
				switch col {
				case 0:
					ui.Text(c, h.Name).FontSize(13.5).FontWeight(500).TextColor(p.ink).SingleLine()
				case 1:
					ui.Text(c, fmt.Sprintf("%s ~ %s", h.From, h.To)).FontSize(13.5).TextColor(p.body).SingleLine()
				case 2:
					ui.Text(c, formatMoney(h.Totals.NetSalesAmount)).FontSize(13.5).FontWeight(600).TextColor(p.ink).SingleLine()
				case 3:
					ui.Text(c, fmt.Sprint(len(h.Stores))).FontSize(13.5).TextColor(p.body).SingleLine()
				case 4:
					ui.Text(c, h.SavedAt).FontSize(12.5).TextColor(p.muted).SingleLine()
				case 5:
					if dangerButton(c.Key("del-"+h.ID), p, s.tr("刪除", "Delete"), nil, false).Height(28).PaddingX(10).Clicked() {
						s.deleteHistory(h.ID)
					}
				}
			}).Grow(1).FillWidth()
		})
	})
}

func (s *State) renderStorePickerModal(c *ui.Context, p *palette) {
	if !s.analysisStoreModal {
		return
	}
	ui.Modal(c, &s.analysisStoreModal, func() {
		ui.Column(c).Width(540).Gap(14).Padding(4).Children(func() {
			cardHeader(c, p,
				s.tr("選擇門店", "Select stores"),
				fmt.Sprintf("%s %d / %d", s.tr("已選", "Selected"), len(s.analysisSelected), len(s.analysisStores)),
				nil,
			)
			ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
				searchBox(c, p, "store-search", &s.analysisStoreSearch, s.tr("篩選代碼或名稱", "Filter id or name"), 0)
				if softButton(c, p, s.tr("全選", "All"), nil, false).Height(36).Clicked() {
					for _, st := range s.analysisStores {
						s.analysisSelected[st.BusinessID] = true
					}
				}
				if softButton(c, p, s.tr("清除", "Clear"), nil, false).Height(36).Clicked() {
					s.analysisSelected = make(map[string]bool)
				}
			})
			q := strings.ToLower(strings.TrimSpace(s.analysisStoreSearch))
			ui.Scroll(c).Height(330).FillWidth().Background(p.field).Border(1, p.line).Radius(12).Padding(8).Children(func() {
				ui.Column(c).FillWidth().Gap(4).Children(func() {
					for _, st := range s.analysisStores {
						if q != "" && !strings.Contains(strings.ToLower(st.BusinessID+" "+st.Label), q) {
							continue
						}
						checked := s.analysisSelected[st.BusinessID]
						label := fmt.Sprintf("%s — %s", st.BusinessID, st.Label)
						ui.Row(c.Key("st-row-" + st.BusinessID)).FillWidth().Height(32).PaddingX(8).Radius(8).AlignItems(ui.Center).Children(func() {
							if ui.Checkbox(c.Key("st-"+st.BusinessID), &checked, label).Changed() {
								if checked {
									s.analysisSelected[st.BusinessID] = true
								} else {
									delete(s.analysisSelected, st.BusinessID)
								}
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
