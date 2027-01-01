package nativeui

import (
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/Miku0139oao/rta-sales-client-go/desktop"
	"github.com/Miku0139oao/rta-sales-client-go/internal/analysiscore"
	"github.com/egoist/mygo/ui"
)

const (
	historyLimit           = 20
	historyMaxBytes        = 2 << 20
	historyCurrentSelector = "__current"
)

type historyScopeJSON struct {
	ProfileID  string        `json:"profileId"`
	Stores     []string      `json:"stores"`
	Search     string        `json:"search"`
	Categories []interface{} `json:"categories"`
	GroupCodes []string      `json:"groupCodes"`
}

// buildHistoryScopeSignature produces a canonical JSON scope signature matching
// AnalysisPage.svelte openHistory() so comparability rules match Wails exactly.
func buildHistoryScopeSignature(profileID string, storeIDs []string, f itemFilterSpec) string {
	stores := append([]string(nil), storeIDs...)
	sort.Strings(stores)

	cats := make([]interface{}, 0, 5)
	for lvl := range 5 {
		vals := make([]string, 0, len(f.Facets[lvl]))
		for v := range f.Facets[lvl] {
			vals = append(vals, v)
		}
		sort.Strings(vals)
		cats = append(cats, []interface{}{fmt.Sprintf("category%d", lvl+1), vals})
	}

	groupCodes := []string{}
	if f.GroupCodes != nil {
		groupCodes = make([]string, 0, len(f.GroupCodes))
		for c := range f.GroupCodes {
			groupCodes = append(groupCodes, c)
		}
		sort.Strings(groupCodes)
	}

	payload := historyScopeJSON{
		ProfileID:  strings.TrimSpace(profileID),
		Stores:     stores,
		Search:     normalizeSearchText(f.Search),
		Categories: cats,
		GroupCodes: groupCodes,
	}
	b, err := json.Marshal(payload)
	if err != nil {
		return ""
	}
	return string(b)
}

func truncateRunes(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max])
}

func buildHistoryReportFromLive(
	res *desktop.SalesAnalysisResult,
	curItems []analysiscore.SalesAnalysisItem,
	profileID, accountName, savedAt string,
	f itemFilterSpec,
	locale string,
	groupName string,
	curTotals analysiscore.SalesAnalysisTotals,
) desktop.HistoryReport {
	en := locale == "en"
	pick := func(zh, eng string) string {
		if en {
			return eng
		}
		return zh
	}
	storeIDs := make([]string, 0, len(res.Stores))
	for _, st := range res.Stores {
		storeIDs = append(storeIDs, st.BusinessID)
	}
	scope := buildHistoryScopeSignature(profileID, storeIDs, f)
	scoped := f.hasProductScope() || f.ExcludeZeroGifts || f.ExcludeStamps

	scopedStores := make([]analysiscore.SalesAnalysisStoreSummary, 0, len(res.Stores))
	for _, st := range res.Stores {
		tot := st.Totals
		if scoped {
			var filtered []analysiscore.SalesAnalysisItem
			for _, it := range curItems {
				if it.StoreID == st.BusinessID && itemMatchesFilter(it, f) {
					filtered = append(filtered, it)
				}
			}
			agg := aggregateItems(filtered)
			tot = analysiscore.SalesAnalysisTotals{
				SaleQuantity:   agg.SaleQuantity,
				SaleAmount:     agg.SaleAmount,
				ReturnQuantity: agg.ReturnQuantity,
				ReturnAmount:   agg.ReturnAmount,
				NetQuantity:    agg.NetQuantity,
				NetSalesAmount: agg.NetSalesAmount,
			}
		}
		cp := st
		cp.Totals = tot
		scopedStores = append(scopedStores, cp)
	}

	if strings.TrimSpace(accountName) == "" {
		accountName = pick("本機報表", "Local report")
	}
	if strings.TrimSpace(savedAt) == "" {
		savedAt = time.Now().Format(time.RFC3339)
	}

	parts := []string{
		fmt.Sprintf("%s · %s — %s · %d %s", accountName, res.From, res.To, res.SelectedStores, pick("間門店", "stores")),
	}
	for lvl := range 5 {
		if len(f.Facets[lvl]) == 0 {
			continue
		}
		vals := make([]string, 0, len(f.Facets[lvl]))
		for v := range f.Facets[lvl] {
			vals = append(vals, v)
		}
		sort.Strings(vals)
		parts = append(parts, fmt.Sprintf("L%d: %s", lvl+1, strings.Join(vals, ", ")))
	}
	if q := strings.TrimSpace(f.Search); q != "" {
		parts = append(parts, fmt.Sprintf("%s: %s", pick("搜尋", "Search"), q))
	}
	if strings.TrimSpace(groupName) != "" {
		parts = append(parts, groupName)
	}
	if f.ExcludeZeroGifts {
		parts = append(parts, pick("排除零元贈品", "Excl. $0 gifts"))
	}
	if f.ExcludeStamps {
		parts = append(parts, pick("排除印花", "Excl. stamps"))
	}

	return desktop.HistoryReport{
		Version:    1,
		ID:         randomUUIDv4(),
		SavedAt:    savedAt,
		Name:       fmt.Sprintf("%s %s — %s", truncateRunes(accountName, 60), res.From, res.To),
		From:       res.From,
		To:         res.To,
		Scope:      scope,
		ScopeLabel: strings.Join(parts, " · "),
		Complete:   res.Complete,
		Totals:     curTotals,
		Stores:     scopedStores,
	}
}

type historyComparison struct {
	Comparable bool
	Difference float64
	HasPercent bool
	Percent    float64
}

// compareHistoryReports matches compareHistory in desktop/frontend/src/lib/reportHistory.ts.
func compareHistoryReports(a, b desktop.HistoryReport) historyComparison {
	if !a.Complete || !b.Complete || a.Scope != b.Scope {
		return historyComparison{Comparable: false}
	}
	diff := a.Totals.NetSalesAmount - b.Totals.NetSalesAmount
	base := b.Totals.NetSalesAmount
	cmp := historyComparison{
		Comparable: true,
		Difference: diff,
	}
	if base != 0 && isFinite(diff) && isFinite(base) {
		cmp.Percent = diff / math.Abs(base)
		cmp.HasPercent = isFinite(cmp.Percent)
	}
	return cmp
}

type historyStoreCompRow struct {
	BusinessID string
	Label      string
	AmountA    float64
	HasB       bool
	AmountB    float64
	Diff       float64
	HasPct     bool
	Pct        float64
}

func buildHistoryStoreCompRows(a, b desktop.HistoryReport, sortOrder ui.SortOrder) []historyStoreCompRow {
	priorMap := make(map[string]analysiscore.SalesAnalysisStoreSummary, len(b.Stores))
	for _, st := range b.Stores {
		priorMap[st.BusinessID] = st
	}
	rows := make([]historyStoreCompRow, 0, len(a.Stores))
	for _, st := range a.Stores {
		r := historyStoreCompRow{
			BusinessID: st.BusinessID,
			Label:      st.Label,
			AmountA:    st.Totals.NetSalesAmount,
		}
		if prior, ok := priorMap[st.BusinessID]; ok {
			r.HasB = true
			r.AmountB = prior.Totals.NetSalesAmount
			r.Diff = r.AmountA - r.AmountB
			if r.AmountB != 0 {
				r.Pct = r.Diff / math.Abs(r.AmountB)
				r.HasPct = isFinite(r.Pct)
			}
		}
		rows = append(rows, r)
	}
	if sortOrder.Column != "" {
		sort.SliceStable(rows, func(i, j int) bool {
			x, y := rows[i], rows[j]
			less := false
			switch sortOrder.Column {
			case "store":
				less = x.Label < y.Label
			case "a":
				less = x.AmountA < y.AmountA
			case "b":
				if !x.HasB || !y.HasB {
					if x.HasB == y.HasB {
						return x.BusinessID < y.BusinessID
					}
					return x.HasB
				}
				less = x.AmountB < y.AmountB
			case "diff":
				if !x.HasB || !y.HasB {
					if x.HasB == y.HasB {
						return x.BusinessID < y.BusinessID
					}
					return x.HasB
				}
				less = x.Diff < y.Diff
			case "pct":
				if !x.HasPct || !y.HasPct {
					if x.HasPct == y.HasPct {
						return x.BusinessID < y.BusinessID
					}
					return x.HasPct
				}
				less = x.Pct < y.Pct
			default:
				less = x.Label < y.Label
			}
			if sortOrder.Descending {
				return !less
			}
			return less
		})
	}
	return rows
}

func (s *State) currentAccountDisplayName() string {
	for _, prof := range s.profiles {
		if prof.ID == s.analysisProfileID && strings.TrimSpace(prof.DisplayName) != "" {
			return prof.DisplayName
		}
	}
	if s.analysisProfileID != "" {
		return s.analysisProfileID
	}
	return s.tr("本機報表", "Local report")
}

func (s *State) currentGroupDisplayName() string {
	gid := strings.TrimSpace(s.analysisGroupID)
	if gid == "" {
		return ""
	}
	for _, g := range s.manGroups {
		if g.ID == gid {
			return g.Name
		}
	}
	return gid
}

func (s *State) buildCurrentHistoryReport() *desktop.HistoryReport {
	if s.analysisResult == nil || !s.analysisResult.Complete || s.analysisResult.Pending {
		return nil
	}
	f := s.currentFilterSpec()
	scoped := f.hasProductScope() || f.ExcludeZeroGifts || f.ExcludeStamps
	curItems := s.analysisPeriodItems["current"]
	if scoped && s.analysisExpired && len(curItems) == 0 {
		return nil
	}
	curTotals := s.analysisResult.Totals
	if t := s.computePeriodTotals("current"); t != nil {
		curTotals = analysiscore.SalesAnalysisTotals{
			SaleQuantity:        t.SaleQuantity,
			SaleAmount:          t.SaleAmount,
			ReturnQuantity:      t.ReturnQuantity,
			ReturnAmount:        t.ReturnAmount,
			NetQuantity:         t.NetQuantity,
			NetSalesAmount:      t.NetSalesAmount,
			TransactionCount:    t.TransactionCount,
			TrendNetSalesAmount: t.TrendNetSales,
		}
	}
	rec := buildHistoryReportFromLive(
		s.analysisResult,
		curItems,
		s.analysisProfileID,
		s.currentAccountDisplayName(),
		s.analysisSavedAt,
		f,
		s.settings.Locale,
		s.currentGroupDisplayName(),
		curTotals,
	)
	return &rec
}

func (s *State) openHistoryDialog() {
	if s.analysisBusy || (s.analysisResult != nil && s.analysisResult.Pending) {
		return
	}
	s.analysisHistoryErr = ""
	s.analysisHistoryMsg = ""
	s.analysisHistoryDelID = ""
	s.historyCurrent = s.buildCurrentHistoryReport()
	if s.historyCurrent != nil {
		s.historyLeftID = historyCurrentSelector
	} else if len(s.analysisHistory) > 0 {
		s.historyLeftID = s.analysisHistory[0].ID
	} else {
		s.historyLeftID = ""
	}
	s.historyRightID = ""
	for _, h := range s.analysisHistory {
		if h.ID != s.historyLeftID {
			s.historyRightID = h.ID
			break
		}
	}
	s.historyModalOpen = true
	s.refreshHistory()
}

func (s *State) syncHistorySelections() {
	validLeft := s.historyLeftID == historyCurrentSelector && s.historyCurrent != nil
	if !validLeft {
		for _, h := range s.analysisHistory {
			if h.ID == s.historyLeftID {
				validLeft = true
				break
			}
		}
	}
	if !validLeft {
		if s.historyCurrent != nil {
			s.historyLeftID = historyCurrentSelector
		} else if len(s.analysisHistory) > 0 {
			s.historyLeftID = s.analysisHistory[0].ID
		} else {
			s.historyLeftID = ""
		}
	}
	validRight := false
	for _, h := range s.analysisHistory {
		if h.ID == s.historyRightID {
			validRight = true
			break
		}
	}
	if !validRight {
		s.historyRightID = ""
		for _, h := range s.analysisHistory {
			if h.ID != s.historyLeftID {
				s.historyRightID = h.ID
				break
			}
		}
	}
}

func (s *State) resolveHistorySelection(id string) *desktop.HistoryReport {
	if id == historyCurrentSelector {
		return s.historyCurrent
	}
	for i := range s.analysisHistory {
		if s.analysisHistory[i].ID == id {
			return &s.analysisHistory[i]
		}
	}
	return nil
}

func (s *State) saveHistorySnapshot(rec desktop.HistoryReport) {
	if s.analysisHistoryBusy {
		return
	}
	if !rec.Complete {
		s.analysisHistoryErr = s.tr("只能儲存完整查詢的報表", "Only complete reports can be saved to history")
		return
	}
	if len(s.analysisHistory) >= historyLimit {
		s.analysisHistoryErr = s.tr("已達 20 份上限，請先刪除舊報表", "Limit of 20 reports reached; delete an old report first")
		return
	}
	raw, err := json.Marshal(rec)
	if err != nil || len(raw) > historyMaxBytes {
		s.analysisHistoryErr = s.tr("歷史報表過大，無法儲存", "History report is too large to save")
		return
	}
	s.analysisHistoryBusy = true
	s.analysisHistoryErr = ""
	s.analysisHistoryMsg = ""
	s.runAsync(func() {
		err := s.app.SaveReportHistory(rec)
		history, lErr := s.app.ListReportHistory()
		s.update(func() {
			s.analysisHistoryBusy = false
			if err != nil {
				s.analysisHistoryErr = formatBackendError(s.settings.Locale, err)
				return
			}
			if lErr != nil {
				s.analysisHistoryErr = formatBackendError(s.settings.Locale, lErr)
			} else {
				s.analysisHistory = history
				s.analysisHistoryErr = ""
			}
			s.analysisHistoryMsg = s.tr("報表已儲存至本機歷史紀錄", "Report saved locally")
			s.toast(s.tr("已儲存至歷史紀錄", "Saved to history"))
			s.syncHistorySelections()
		})
	})
}

func (s *State) exportHistoryJSONBackup(h desktop.HistoryReport) {
	if s.analysisHistoryBusy {
		return
	}
	data, err := json.MarshalIndent(h, "", "  ")
	if err != nil {
		s.analysisHistoryErr = formatBackendError(s.settings.Locale, err)
		return
	}
	leaseID, leaseErr := s.acquireExportLease()
	if leaseErr != nil {
		s.analysisHistoryErr = formatBackendError(s.settings.Locale, leaseErr)
		return
	}
	s.analysisHistoryBusy = true
	s.analysisHistoryErr = ""
	s.analysisHistoryMsg = ""
	s.runAsync(func() {
		defer func() {
			s.releaseExportLease(leaseID)
			s.update(func() { s.analysisHistoryBusy = false })
		}()
		dir, err := s.chooseExportDirectory(s.tr("選擇備份儲存資料夾", "Choose backup folder"))
		if err != nil || dir == "" {
			return
		}
		filename := fmt.Sprintf("RTA-history-%s-%s.json", h.From, h.ID)
		saved, err := s.app.ExportSalesAnalysisTextToPath(dir, filename, data)
		s.update(func() {
			if err != nil {
				s.analysisHistoryErr = formatBackendError(s.settings.Locale, err)
				return
			}
			s.analysisHistoryMsg = s.tr("已匯出 JSON 備份：", "Exported JSON backup: ") + saved
			s.toast(s.tr("已匯出歷史備份", "History backup exported"))
		})
	})
}

func (s *State) renderHistoryModal(c *ui.Context, p *palette) {
	if !s.historyModalOpen {
		return
	}
	guardedModal(c, &s.historyModalOpen, s.analysisHistoryBusy, func() {
		ui.Column(c).Width(900).MaxHeight(680).Gap(12).Padding(6).Children(func() {
			cardHeader(c, p,
				s.tr("報表歷史與比較", "Report history and comparison"),
				s.tr("已儲存的摘要僅留在本機裝置，上限 20 份。", "Saved summaries stay on this device. Maximum 20 reports."),
				func() {
					if softButton(c, p, s.tr("重新整理", "Refresh"), iconRefresh, s.analysisHistoryBusy).Height(30).Clicked() {
						s.refreshHistory()
					}
					if softButton(c, p, s.tr("關閉", "Close"), nil, s.analysisHistoryBusy).Height(30).Clicked() {
						s.historyModalOpen = false
					}
				},
			)
			ui.Scroll(c.Key("history-modal-scroll")).Grow(1).MinHeight(0).MaxHeight(580).FillWidth().Children(func() {
				s.renderHistoryBody(c, p, true)
			})
		})
	})
}

func (s *State) renderHistoryBody(c *ui.Context, p *palette, inModal bool) {
	s.syncHistorySelections()
	cur := s.historyCurrent
	if !inModal {
		cur = s.buildCurrentHistoryReport()
		s.historyCurrent = cur
	}
	alreadySaved := false
	if cur != nil {
		for _, h := range s.analysisHistory {
			if h.ID == cur.ID {
				alreadySaved = true
				break
			}
		}
	}

	ui.Column(c).FillWidth().Gap(12).Padding(0, 4, 8, 0).Children(func() {
		if s.analysisHistoryErr != "" {
			ui.Row(c).FillWidth().Padding(10, 14, 10, 12).Gap(10).Radius(10).AlignItems(ui.Center).
				Background(p.bad.background).Border(1, p.bad.dot.Alpha(0.28)).Children(func() {
				ui.Icon(c, iconAlert).Size(16, 16).TextColor(p.bad.ink).Shrink(0)
				ui.Text(c, s.analysisHistoryErr).FontSize(13).TextColor(p.bad.ink).Grow(1).MinWidth(0)
				if softButton(c, p, s.tr("重試", "Retry"), iconRefresh, s.analysisHistoryBusy).Height(28).Clicked() {
					s.refreshHistory()
				}
			})
		}
		if s.analysisHistoryMsg != "" {
			noticeBannerTone(c, p, p.good, iconCheck, s.analysisHistoryMsg)
		}

		// Save current report action row
		ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Wrap().Children(func() {
			saveDisabled := s.analysisHistoryBusy || cur == nil || alreadySaved || len(s.analysisHistory) >= historyLimit
			if primaryButton(c, p, s.tr("儲存目前完成報表", "Save current finished report"), iconBookmark, saveDisabled).Height(34).Clicked() {
				if cur != nil {
					s.saveHistorySnapshot(*cur)
				}
			}
			if !inModal {
				if softButton(c, p, s.tr("重新整理", "Refresh"), iconRefresh, s.analysisHistoryBusy).Height(34).Clicked() {
					s.refreshHistory()
				}
			}
			if cur == nil {
				ui.Text(c, s.tr("完成一次完整查詢後即可儲存報表；仍可比較現有紀錄。", "Finish a query to save its report. Existing reports can still be compared.")).
					FontSize(12.5).TextColor(p.muted)
			}
			ui.Spacer(c)
			countPill(c, p, fmt.Sprintf("%d / %d", len(s.analysisHistory), historyLimit), len(s.analysisHistory) >= historyLimit)
		})

		// A / B Selectors
		if len(s.analysisHistory) > 0 || cur != nil {
			leftOpts := []string{}
			leftIDs := []string{}
			leftSel := ""
			if cur != nil {
				lbl := fmt.Sprintf("%s · %s — %s", s.tr("目前報表", "Current report"), cur.From, cur.To)
				leftOpts = append(leftOpts, lbl)
				leftIDs = append(leftIDs, historyCurrentSelector)
				if s.historyLeftID == historyCurrentSelector {
					leftSel = lbl
				}
			}
			for _, h := range s.analysisHistory {
				lbl := fmt.Sprintf("%s · %s", h.Name, formatSavedTime(h.SavedAt, s.settings.Locale))
				leftOpts = append(leftOpts, lbl)
				leftIDs = append(leftIDs, h.ID)
				if s.historyLeftID == h.ID {
					leftSel = lbl
				}
			}
			if len(leftOpts) > 0 && leftSel == "" {
				leftSel = leftOpts[0]
			}

			rightOpts := []string{s.tr("選擇報表", "Choose a report")}
			rightIDs := []string{""}
			rightSel := rightOpts[0]
			for _, h := range s.analysisHistory {
				lbl := fmt.Sprintf("%s · %s", h.Name, formatSavedTime(h.SavedAt, s.settings.Locale))
				rightOpts = append(rightOpts, lbl)
				rightIDs = append(rightIDs, h.ID)
				if s.historyRightID == h.ID {
					rightSel = lbl
				}
			}

			surfaceCard(c, p).FillWidth().Padding(14, 16, 14, 16).Gap(12).Children(func() {
				ui.Row(c).FillWidth().Gap(14).AlignItems(ui.End).Wrap().Children(func() {
					ui.Column(c).Grow(1).Basis(0).MinWidth(240).Gap(4).Children(func() {
						ui.Text(c, s.tr("報表 A", "Report A")).FontSize(12.5).FontWeight(600).TextColor(p.body)
						if ui.Select(c.Key("hist-sel-a"), &leftSel, leftOpts).FillWidth().Disabled(s.analysisHistoryBusy || len(leftOpts) == 0).Changed() {
							for i, l := range leftOpts {
								if l == leftSel {
									s.historyLeftID = leftIDs[i]
									break
								}
							}
						}
					})
					ui.Column(c).Grow(1).Basis(0).MinWidth(240).Gap(4).Children(func() {
						ui.Text(c, s.tr("報表 B", "Report B")).FontSize(12.5).FontWeight(600).TextColor(p.body)
						if ui.Select(c.Key("hist-sel-b"), &rightSel, rightOpts).FillWidth().Disabled(s.analysisHistoryBusy).Changed() {
							for i, l := range rightOpts {
								if l == rightSel {
									s.historyRightID = rightIDs[i]
									break
								}
							}
						}
					})
				})

				repA := s.resolveHistorySelection(s.historyLeftID)
				repB := s.resolveHistorySelection(s.historyRightID)
				if repA != nil && repB != nil {
					ui.Text(c, fmt.Sprintf("%s — %s  /  %s — %s", repA.From, repA.To, repB.From, repB.To)).
						FontSize(12.5).TextColor(p.muted)
					if repA.ScopeLabel != "" {
						ui.Text(c, repA.ScopeLabel).FontSize(12.5).TextColor(p.muted)
					}
					cmp := compareHistoryReports(*repA, *repB)
					if !cmp.Comparable {
						noticeBannerTone(c, p, p.warn, iconAlert,
							s.tr("門店／帳號／篩選範圍不同，或資料未完整，總額不可比較。",
								"Store/account/filter scope differs or data is incomplete. Totals cannot be compared."))
					} else {
						pctStr := "—"
						diffTone := p.info
						if cmp.Difference > 0 {
							diffTone = p.good
						} else if cmp.Difference < 0 {
							diffTone = p.bad
						}
						if cmp.HasPercent {
							pctStr = fmt.Sprintf("%+.2f%%", cmp.Percent*100)
						}
						ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Stretch).Wrap().Children(func() {
							kpiMetricCard(c, p, nil, "A", formatMoney(repA.Totals.NetSalesAmount), repA.From+" — "+repA.To, "", p.info, nil)
							kpiMetricCard(c, p, nil, "B", formatMoney(repB.Totals.NetSalesAmount), repB.From+" — "+repB.To, "", p.info, nil)
							kpiMetricCard(c, p, nil, s.tr("差異", "Difference"), formatMoney(cmp.Difference), "A − B", "", diffTone, nil)
							kpiMetricCard(c, p, nil, s.tr("變化", "Change"), pctStr, s.tr("基準為 B 絕對值", "vs |B|"), "", diffTone, nil)
						})
						ui.Text(c, s.tr("A 減 B；百分比以 B 絕對值計算，基準為零不顯示百分比。",
							"A minus B; percentage uses absolute B. A zero baseline has no percentage.")).
							FontSize(12.5).TextColor(p.muted)

						rows := buildHistoryStoreCompRows(*repA, *repB, s.historyCompSort)
						if q := normalizeSearchText(s.tableSearchQuery("hist-cmp")); q != "" {
							filtered := make([]historyStoreCompRow, 0, len(rows))
							for _, r := range rows {
								if strings.Contains(normalizeSearchText(r.BusinessID+" "+r.Label), q) {
									filtered = append(filtered, r)
								}
							}
							rows = filtered
						}
						allCols := []ui.TableColumn{
							{ID: "store", Title: s.tr("門店", "Store"), Sortable: true},
							{ID: "a", Title: "A", Width: 120, Align: ui.End, Sortable: true},
							{ID: "b", Title: "B", Width: 120, Align: ui.End, Sortable: true},
							{ID: "diff", Title: s.tr("差異", "Difference"), Width: 120, Align: ui.End, Sortable: true},
							{ID: "pct", Title: s.tr("變化 %", "Change %"), Width: 92, Align: ui.End, Sortable: true},
						}
						_, hSpecs := s.tableSpecsForID("hist-cmp")
						hVis := s.tableVisibleSet("hist-cmp", hSpecs)
						hIDs := []string{"store", "a", "b", "diff", "pct"}
						cols, origIdx := filterTableColsByIDs(allCols, hIDs, hVis)
						histQ := s.tableSearchQuery("hist-cmp")
						ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
							if _, changed := searchBox(c, p, "hist-cmp-search", &histQ, s.tr("搜尋門店…", "Search stores…"), 180); changed {
								s.setTableSearchQuery("hist-cmp", histQ)
							}
							ui.Spacer(c)
							s.columnPickerButton(c, p, "hist-cmp")
						})
						s.historyCompList.Sort = &s.historyCompSort
						ui.Table(c.Key("hist-cmp-table"), &s.historyCompList, cols, len(rows), func(row, col int) {
							r := rows[row]
							switch origIdx[col] {
							case 0:
								lbl := r.Label
								if lbl == "" {
									lbl = r.BusinessID
								}
								ui.Text(c, lbl).FontSize(13).FontWeight(500).TextColor(p.ink).SingleLine()
							case 1:
								ui.Text(c, formatMoney(r.AmountA)).FontSize(13).FontWeight(600).TextColor(p.ink).SingleLine()
							case 2:
								if r.HasB {
									ui.Text(c, formatMoney(r.AmountB)).FontSize(13).TextColor(p.body).SingleLine()
								} else {
									ui.Text(c, "—").TextColor(p.muted)
								}
							case 3:
								if r.HasB {
									ui.Text(c, formatMoney(r.Diff)).FontSize(13).TextColor(deltaColor(p, r.Diff, true)).SingleLine()
								} else {
									ui.Text(c, "—").TextColor(p.muted)
								}
							case 4:
								if r.HasPct {
									ui.Text(c, formatDeltaRatio(r.Pct, true)).FontSize(12.5).TextColor(deltaColor(p, r.Pct, true)).SingleLine()
								} else {
									ui.Text(c, "—").TextColor(p.muted)
								}
							}
						}).Height(min(float32(260), float32(42+len(rows)*34))).FillWidth()
					}
				}
			})
		}

		// Saved reports list
		ui.Text(c, fmt.Sprintf("%s (%d/%d)", s.tr("已儲存報表", "Saved reports"), len(s.analysisHistory), historyLimit)).
			FontSize(14).Bold().TextColor(p.ink)

		if len(s.analysisHistory) == 0 {
			emptyState(c, p, iconBookmark,
				s.tr("尚未儲存任何歷史報表。", "No saved reports yet."),
				s.tr("執行完整查詢後點擊「儲存目前完成報表」即可建立紀錄。", "Run a complete analysis and click Save current finished report."),
			)
			return
		}

		ui.Column(c).FillWidth().Gap(8).Children(func() {
			for _, h := range s.analysisHistory {
				ui.Row(c.Key("hrec-"+h.ID)).FillWidth().Padding(10, 14, 10, 14).Gap(10).Radius(12).
					Background(p.card).Border(1, p.line).AlignItems(ui.Center).Wrap().Children(func() {
					ui.Column(c).Grow(1).MinWidth(200).Gap(2).Children(func() {
						ui.Text(c, h.Name).FontSize(13.5).FontWeight(600).TextColor(p.ink).SingleLine()
						meta := formatSavedTime(h.SavedAt, s.settings.Locale)
						if h.ScopeLabel != "" {
							meta = h.ScopeLabel + " · " + meta
						}
						ui.Text(c, meta).FontSize(12.5).TextColor(p.muted).SingleLine()
					})
					ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
						if softButton(c.Key("hopen-"+h.ID), p, s.tr("載入", "Open"), nil, s.analysisHistoryBusy).Height(28).PaddingX(9).Clicked() {
							s.restoreHistoryReport(h)
							if inModal {
								s.historyModalOpen = false
							}
						}
						if softButton(c.Key("hbak-"+h.ID), p, s.tr("匯出備份", "Export backup"), iconDownload, s.analysisHistoryBusy).Height(28).PaddingX(9).Clicked() {
							s.exportHistoryJSONBackup(h)
						}
						if s.analysisHistoryDelID == h.ID {
							ui.Text(c, s.tr("確定刪除？", "Delete this saved report?")).FontSize(12.5).TextColor(p.bad.ink)
							if dangerButton(c.Key("hcdel-"+h.ID), p, s.tr("確認刪除", "Confirm deletion"), nil, s.analysisHistoryBusy).Height(28).PaddingX(8).Clicked() {
								s.deleteHistory(h.ID)
							}
							if ghostButton(c.Key("hxdel-"+h.ID), p, s.tr("取消", "Cancel"), nil, s.analysisHistoryBusy).Height(28).PaddingX(8).Clicked() {
								s.analysisHistoryDelID = ""
							}
						} else {
							if dangerButton(c.Key("hdel-"+h.ID), p, s.tr("刪除", "Delete"), nil, s.analysisHistoryBusy).Height(28).PaddingX(9).Clicked() {
								s.analysisHistoryDelID = h.ID
							}
						}
					})
				})
			}
		})
	})
}
