package nativeui

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/Miku0139oao/rta-sales-client-go/internal/analysiscore"
	"github.com/egoist/mygo/ui"
)

func toUISortOrder(pref TableSortPref) ui.SortOrder {
	return ui.SortOrder{Column: pref.Column, Descending: pref.Descending}
}

func (s *State) persistTableSort(tableID string, order ui.SortOrder) {
	if s.settings.TableSorts == nil {
		s.settings.TableSorts = make(map[string]TableSortPref)
	}
	if order.Column == "" {
		delete(s.settings.TableSorts, tableID)
	} else {
		s.settings.TableSorts[tableID] = TableSortPref{
			Column:     order.Column,
			Descending: order.Descending,
		}
	}
	s.persistSettings()
}

func (s *State) currentInsightsReport() salesInsightsReport {
	return derivedValue(s, "insights-report", func() salesInsightsReport {
		curP := s.periodByKey("current")
		prevP := s.periodByKey("previous")
		var curItems, prevItems []analysiscore.SalesAnalysisItem
		var curLoaded, prevLoaded bool
		if curP != nil {
			curItems, curLoaded = s.analysisPeriodItems[curP.Key]
		}
		if prevP != nil {
			prevItems, prevLoaded = s.analysisPeriodItems[prevP.Key]
		}
		f := s.currentFilterSpec()
		return buildSalesInsightsReport(
			curP, prevP,
			curItems, curLoaded,
			prevItems, prevLoaded,
			func(it analysiscore.SalesAnalysisItem) bool { return itemMatchesFilter(it, f) },
		)
	})
}

// storeComparisonRows memoizes the (optionally item-filtered) store comparison
// base rows; the stores tab and its export table both read it every frame.
func (s *State) storeComparisonRows() []storeCompRow {
	return derivedValue(s, "store-comparison-rows", func() []storeCompRow {
		return buildStoreComparisonRows(s.analysisResult, s.analysisPeriodItems, s.currentFilterSpec())
	})
}

func (s *State) categoryComparisonRows(level int) []categoryCompRow {
	return derivedValue(s, "category-comparison:"+strconv.Itoa(level), func() []categoryCompRow {
		return buildCategoryComparison(s.analysisPeriodItems, level, s.currentFilterSpec())
	})
}

func (s *State) renderInsightsCard(c *ui.Context, p *palette) {
	rep := s.currentInsightsReport()
	surfaceCard(c, p).FillWidth().Padding(16, 18, 16, 18).Gap(12).Children(func() {
		ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Wrap().Children(func() {
			ui.Text(c, s.tr("分析重點", "Key insights")).FontSize(16).Bold().TextColor(p.ink).Role(ui.RoleHeading)
			ui.Spacer(c)
			ui.Text(c, s.tr("本機計算，不外傳資料", "Local calculation, no data leaves device")).FontSize(12.5).TextColor(p.muted)
		})

		if rep.Reason != reasonReady {
			noticeBannerTone(c, p, p.info, iconAlert, insightReasonMessage(rep.Reason, s.settings.Locale))
		}

		if len(rep.Entries) > 0 {
			ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Stretch).Wrap().Children(func() {
				for _, ins := range rep.Entries {
					s.ensureProductImage(ins.Code)
					kindLabel := s.tr("本期主要營收商品", "Leading revenue product")
					insTone := p.info
					switch ins.Kind {
					case "decline":
						kindLabel = s.tr("淨銷售下滑最多", "Largest net decline")
						insTone = p.bad
					case "growth":
						kindLabel = s.tr("淨銷售成長最多", "Largest net growth")
						insTone = p.good
					case "returns":
						kindLabel = s.tr("退款金額最高", "Highest refunds")
						insTone = p.warn
					}
					valStr := formatHKDMoney(ins.Current, false)
					switch ins.Kind {
					case "growth":
						valStr = formatHKDMoney(ins.Difference, true)
					case "decline":
						valStr = formatHKDMoney(ins.Difference, true)
					case "returns":
						valStr = formatHKDMoney(ins.Refunds, false)
					}
					valColor := p.accentInk
					if ins.Kind == "decline" {
						valColor = p.bad.ink
					} else if ins.Kind == "returns" {
						valColor = p.warn.ink
					} else if ins.Kind == "growth" {
						valColor = p.good.ink
					}

					btn := pressable(ui.ButtonBase(c.Key("ins-"+ins.Kind+"-"+ins.Code)), 0.99).
						Grow(1).Basis(0).MinWidth(215).Padding(13, 15, 12, 15).
						Radius(9).Justify(ui.Start).AlignItems(ui.Start)
					hov := progress(btn, "hover", btn.Hovered(), fadeMotion)
					cardBorder := p.subtleLine.Mix(p.line, hov)
					btn.Background(p.cardInner.Mix(p.hover, hov*0.55)).Border(1, cardBorder)
					if btn.Clicked() {
						s.openProductDetails(ins.Code, ins.Name)
					}
					btn.Children(func() {
						ui.Column(c).FillWidth().AlignItems(ui.Start).Gap(6).Children(func() {
							inlineStatusDot(c, insTone.dot, insTone.ink, kindLabel)
							ui.Text(c, valStr).FontSize(20).Bold().TextColor(valColor).SingleLine().FontFeatures("tnum")
							ui.Row(c).FillWidth().Gap(9).AlignItems(ui.Center).Children(func() {
								s.productImageThumbnailOptional(c, p, ins.Code, 36)
								ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
									ui.Text(c, ins.Name).FontSize(13).FontWeight(600).TextColor(p.ink).SingleLine()
									ui.Text(c, ins.Code).FontSize(12.5).TextColor(p.muted).SingleLine().FontFeatures("tnum")
								})
							})
							var basis string
							if ins.Kind == "decline" || ins.Kind == "growth" {
								rateStr := s.tr("上期為零，不計算變化率", "Zero baseline; no rate")
								if ins.HasPct {
									rateStr = fmt.Sprintf("%s %s", formatDeltaRatio(ins.Percent, true), s.tr("較上期", "vs previous"))
								}
								basis = fmt.Sprintf("%s %s → %s %s · %s",
									s.tr("上期", "Prev"), formatHKDMoney(ins.Previous, false),
									s.tr("本期", "Cur"), formatHKDMoney(ins.Current, false), rateStr)
							} else if ins.Kind == "returns" {
								basis = s.tr("退款金額的絕對值；不推定退貨原因。", "Absolute refund amount; does not infer return cause.")
							} else {
								basis = s.tr("依本期淨銷售額排序。", "Ranked by current-period net sales.")
							}
							ui.Box(c).FillWidth().Height(1).Background(p.subtleLine.Alpha(0.8)).Margin(2, 0, 1, 0)
							ui.Text(c, basis).FontSize(12.5).TextColor(p.body.Mix(p.muted, 0.55)).FontFeatures("tnum")
						})
					})
				}
			})
		} else if rep.Reason == reasonReady {
			ui.Text(c, s.tr("此範圍目前沒有可列出的銷售重點。", "No insights to list for this filter.")).FontSize(13).TextColor(p.muted)
		}

		// Collapsible methodology & sales contributions disclosure
		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			lbl := s.tr("計算依據與範圍（門店／分類差額拆解）", "Calculation basis & contributions")
			ic := iconChevronRight
			if s.analysisInsightsBasis {
				ic = iconChevronDown
			}
			if ghostButton(c.Key("insights-basis-toggle"), p, lbl, ic, false).Height(28).PaddingX(8).Clicked() {
				s.analysisInsightsBasis = !s.analysisInsightsBasis
			}
		})

		if s.analysisInsightsBasis {
			ui.Column(c).FillWidth().Padding(12, 14, 12, 14).Gap(8).Radius(10).Background(p.panelInset).Border(1, p.subtleLine).Children(func() {
				if rep.Current != nil {
					ui.Text(c, fmt.Sprintf("%s · %s — %s", periodDisplayLabel(*rep.Current, s.settings.Locale), rep.Current.From, rep.Current.To)).
						FontSize(12.5).TextColor(p.body)
				}
				if rep.Previous != nil {
					ui.Text(c, fmt.Sprintf("%s · %s — %s", periodDisplayLabel(*rep.Previous, s.settings.Locale), rep.Previous.From, rep.Previous.To)).
						FontSize(12.5).TextColor(p.body)
				}
				ui.Text(c, s.tr("成長與下滑以完整、相同門店範圍的期間總額差排序；未按期間天數調整，也不推測成因。",
					"Growth and decline rank total net sales differences across complete, identical store sets without day-count adjustment or causal claims.")).
					FontSize(12.5).TextColor(p.muted)
				ui.Text(c, s.tr("重點依目前畫面篩選計算；點商品可追查該編碼在報表內的完整門店與期間資料，詳情不套用分類篩選。",
					"Insights follow the current screen filter; click a product to inspect its full store and period details without category filters.")).
					FontSize(12.5).TextColor(p.muted)
				s.renderContributionsSection(c, p, rep.Contributions)
			})
		}
	})
}

func (s *State) renderContributionsSection(c *ui.Context, p *palette, data salesContributions) {
	if !data.Ready || data.Store == nil || data.Category == nil {
		if reason := insightReasonMessage(data.Reason, s.settings.Locale); reason != "" {
			ui.Text(c, s.tr("差額拆解已停用：", "Contributions suppressed: ")+reason).FontSize(12.5).TextColor(p.warn.ink)
		}
		return
	}
	uncat := s.tr("未分類", "Uncategorized")
	ui.Column(c).FillWidth().Gap(8).Margin(6, 0, 0, 0).Children(func() {
		ui.Box(c).FillWidth().Height(1).Background(p.line)
		ui.Text(c, s.tr("下面把同一篩選後的港元淨銷售差額，分別按門店與最上層分類加總。兩個拆解各自對回總差額，不可相加，也不表示因果。",
			"Below, the same filtered HKD net sales change is summed by store and by top-level category. Both reconcile to the overall delta; do not add them together.")).
			FontSize(12.5).TextColor(p.muted)
		ui.Text(c, s.tr("只在兩期明細完整、門店集合相同時拆解；可比範圍內沒有列才當零。金額是加總後的淨銷售額，不是占比。總差額為負或接近零時，不以百分比解讀貢獻。",
			"Computed only when both periods are complete across the exact same stores. Amounts are HKD net sales deltas, not shares; percentages are omitted.")).
			FontSize(12.5).TextColor(p.muted)

		views := []*contributionDimensionView{data.Store, data.Category}
		for _, view := range views {
			title := s.tr("依門店拆解", "By store")
			if view.Dimension == "category" {
				title = s.tr("依最上層分類拆解", "By top-level category")
			}
			ui.Column(c.Key("contrib-dim-"+view.Dimension)).FillWidth().Gap(5).Padding(10, 12, 10, 12).Radius(8).Background(p.cardInner).Border(1, p.subtleLine).Children(func() {
				ui.Text(c, title).FontSize(12.5).Bold().TextColor(p.ink)
				if view.Dimension == "category" {
					ui.Text(c, s.tr("以最上層的「大類」統計。",
						"Grouped by top-level department.")).
						FontSize(12.5).TextColor(p.muted)
					if len(view.Transfers) > 0 {
						ui.Text(c, s.tr("同一分類代碼在兩期名稱不同時會標示，不當成新分類。",
							"Renamed category codes are flagged below instead of treated as new categories.")).
							FontSize(12.5).TextColor(p.warn.ink)
					}
				}
				if len(view.Gains) == 0 && len(view.Losses) == 0 && view.Remainder == nil {
					ui.Text(c, s.tr("此篩選目前沒有可列出的增減項目。", "No store or category gains or losses to list for this filter.")).
						FontSize(12.5).TextColor(p.muted)
				} else {
					for _, g := range view.Gains {
						ui.Row(c.Key("cg-" + view.Dimension + "-" + g.Key)).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
							ui.Text(c, contributionGroupLabel(g, uncat)).FontSize(12.5).TextColor(p.body).Grow(1).MinWidth(0).SingleLine()
							ui.Text(c, formatHKDMoney(g.Delta, true)).FontSize(12.5).FontWeight(600).TextColor(p.good.ink).NoWrap().FontFeatures("tnum")
						})
					}
					for _, g := range view.Losses {
						ui.Row(c.Key("cl-" + view.Dimension + "-" + g.Key)).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
							ui.Text(c, contributionGroupLabel(g, uncat)).FontSize(12.5).TextColor(p.body).Grow(1).MinWidth(0).SingleLine()
							ui.Text(c, formatHKDMoney(g.Delta, true)).FontSize(12.5).FontWeight(600).TextColor(p.bad.ink).NoWrap().FontFeatures("tnum")
						})
					}
				}
				if view.Remainder != nil {
					ui.Text(c, fmt.Sprintf(s.tr("其餘 %d 組合計 %s，與上列一併對回總差額。", "Remaining %d groups total %s and complete the overall delta."),
						view.Remainder.Count, formatHKDMoney(view.Remainder.Delta, true))).
						FontSize(12.5).TextColor(p.muted).FontFeatures("tnum")
				}
				ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Padding(4, 0, 0, 0).BorderWidth(1, 0, 0, 0).BorderColor(p.line).Children(func() {
					ui.Text(c, s.tr("篩選後總差額", "Filtered overall change")).FontSize(12.5).FontWeight(600).TextColor(p.ink).Grow(1)
					ui.Text(c, formatHKDMoney(view.TotalDelta, true)).FontSize(12.5).Bold().TextColor(deltaColor(p, view.TotalDelta, true)).NoWrap().FontFeatures("tnum")
				})
				if view.Dimension == "category" && len(view.Transfers) > 0 {
					limit := contributionPreviewLimit
					if len(view.Transfers) < limit {
						limit = len(view.Transfers)
					}
					for _, tr := range view.Transfers[:limit] {
						lbl := tr.CurrentName
						if tr.Code != "" {
							lbl = fmt.Sprintf("%s (%s)", tr.CurrentName, tr.Code)
						}
						ui.Text(c, fmt.Sprintf("%s · %s", lbl, contributionTransferNote(tr.PreviousName, tr.CurrentName, s.settings.Locale))).
							FontSize(12.5).TextColor(p.warn.ink)
					}
					if len(view.Transfers) > contributionPreviewLimit {
						ui.Text(c, fmt.Sprintf(s.tr("另有 %d 筆名稱變更列於匯出證據中。", "%d more name changes are in the exported evidence."),
							len(view.Transfers)-contributionPreviewLimit)).
							FontSize(12.5).TextColor(p.muted)
					}
				}
			})
		}
	})
}

func (s *State) sortedFilteredStoreRows() []storeCompRow {
	return derivedValue(s, "sorted-store-rows", func() []storeCompRow {
		rows := s.storeComparisonRows()
		rows = filterStoreComparisonRows(rows, s.analysisStoreSearchTab)
		if len(rows) > 0 {
			// filterStoreComparisonRows may return the cached slice unchanged; sort a copy.
			rows = append([]storeCompRow(nil), rows...)
		}
		sortOrder := s.analysisStoreSort
		sort.SliceStable(rows, func(i, j int) bool {
			a, b := rows[i], rows[j]
			// Unknown/missing values always come last in either direction (matching Wails sortAnalysisTable).
			optCmp := func(okA bool, valA float64, okB bool, valB float64) (bool, bool) {
				if !okA || !okB {
					if okA == okB {
						return a.BusinessID < b.BusinessID, true
					}
					return okA, true
				}
				return valA < valB, false
			}
			var less, handled bool
			switch sortOrder.Column {
			case "id":
				less = a.BusinessID < b.BusinessID
			case "name":
				less = strings.ToLower(a.Label) < strings.ToLower(b.Label)
			case "prev":
				less, handled = optCmp(a.HasPrev, a.PrevNet, b.HasPrev, b.PrevNet)
			case "yoy":
				less, handled = optCmp(a.HasYearAgo, a.YearAgoNet, b.HasYearAgo, b.YearAgoNet)
			case "vsPrev":
				ra, okA := relativeChange(a.CurrentNet, a.PrevNet)
				rb, okB := relativeChange(b.CurrentNet, b.PrevNet)
				less, handled = optCmp(a.HasPrev && okA, ra, b.HasPrev && okB, rb)
			case "vsYoY":
				ra, okA := relativeChange(a.CurrentNet, a.YearAgoNet)
				rb, okB := relativeChange(b.CurrentNet, b.YearAgoNet)
				less, handled = optCmp(a.HasYearAgo && okA, ra, b.HasYearAgo && okB, rb)
			case "tx":
				va, vb := 0.0, 0.0
				if a.TxCount != nil {
					va = *a.TxCount
				}
				if b.TxCount != nil {
					vb = *b.TxCount
				}
				less, handled = optCmp(a.TxCount != nil, va, b.TxCount != nil, vb)
			case "basket":
				va, vb := 0.0, 0.0
				if a.Basket != nil {
					va = *a.Basket
				}
				if b.Basket != nil {
					vb = *b.Basket
				}
				less, handled = optCmp(a.Basket != nil, va, b.Basket != nil, vb)
			case "":
				// Until a column is picked, the best-selling store comes first.
				return a.CurrentNet > b.CurrentNet
			default:
				less = a.CurrentNet < b.CurrentNet
			}
			if handled {
				return less
			}
			if sortOrder.Descending {
				return !less
			}
			return less
		})
		return rows
	})
}

func (s *State) filteredSortedWeeklyRows(week analysiscore.SalesAnalysisWeek) []weeklySegmentRow {
	segStores := week.Stores
	if q := normalizeSearchText(s.analysisWeekSearch); q != "" {
		filtered := make([]analysiscore.SalesAnalysisWeekStore, 0, len(segStores))
		for _, st := range segStores {
			if strings.Contains(normalizeSearchText(st.BusinessID+" "+st.Label), q) {
				filtered = append(filtered, st)
			}
		}
		segStores = filtered
	}
	rows := buildWeeklySegmentRows(segStores,
		s.tr("本地店小計", "Local subtotal"),
		s.tr("觀光店小計", "Tourist subtotal"),
		s.tr("全店合計", "All stores total"),
	)
	return sortWeeklySegmentRows(rows, s.analysisWeekSort)
}

func (s *State) allFilteredSortedProductRows() []analysiscore.SalesAnalysisItem {
	return derivedValue(s, "product-rows", func() []analysiscore.SalesAnalysisItem {
		return s.allFilteredSortedProductRowsUncached()
	})
}

func (s *State) allFilteredSortedProductRowsUncached() []analysiscore.SalesAnalysisItem {
	periodKey := s.analysisItemPeriod
	if periodKey == "" {
		periodKey = "current"
	}
	allItems, ok := s.analysisPeriodItems[periodKey]
	if !ok {
		return s.analysisItemResult.Items
	}
	f := s.currentFilterSpec()
	combined := filterItems(allItems, f)
	storeID := strings.TrimSpace(s.analysisItemStore)
	localSearch := normalizeSearchText(s.analysisItemSearch)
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
	return filtered
}
