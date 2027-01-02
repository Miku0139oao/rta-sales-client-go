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
		_, winH := c.Size()
		ui.Column(c).Width(780).Gap(14).Children(func() {
			s.dialogHeader(c, p, s.tr("以前的報表", "Past reports"),
				s.tr("存下來的報表可以重新打開，也可以拿來和別份比較。", "Reopen a saved report, or compare it with another."),
				s.analysisHistoryBusy, &s.historyModalOpen, nil)
			ui.Scroll(c.Key("history-modal-scroll")).MaxHeight(max(260, winH-170)).FillWidth().Children(func() {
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
	saved := false
	if cur != nil {
		for _, h := range s.analysisHistory {
			saved = saved || h.ID == cur.ID
		}
	}

	ui.Column(c).FillWidth().Gap(18).Padding(0, 4, 8, 0).Children(func() {
		if s.analysisHistoryErr != "" {
			s.actionNotice(c, p, "hist-retry", p.bad, iconAlert, s.analysisHistoryErr, s.tr("重試", "Retry"), s.analysisHistoryBusy, s.refreshHistory)
		}
		if s.analysisHistoryMsg != "" {
			noticeBannerTone(c, p, p.good, iconCheck, s.analysisHistoryMsg)
		}
		if cur != nil && !saved {
			full := len(s.analysisHistory) >= historyLimit
			message := s.tr("目前這份報表還沒存。", "The report on screen is not saved yet.")
			if full {
				message = fmt.Sprintf(s.tr("已經存滿 %d 份，刪掉舊的才能再存。", "All %d slots are used. Delete an old report to save this one."), historyLimit)
			}
			s.actionNotice(c, p, "hist-save", p.info, iconBookmark, message, s.tr("儲存這份報表", "Save this report"),
				s.analysisHistoryBusy || full, func() { s.saveHistorySnapshot(*cur) })
		}
		if len(s.analysisHistory) == 0 {
			ui.Column(c).FillWidth().Padding(36, 24, 36, 24).Center().Gap(6).Children(func() {
				ui.Text(c, s.tr("還沒有存過報表", "No saved reports yet")).FontSize(15).FontWeight(600).TextColor(p.ink)
				hint := s.tr("查詢完成後回到這裡，就能把報表存下來。", "Finish a query, then come back here to save its report.")
				if cur != nil {
					hint = s.tr("存下兩份以後，就能互相比較。", "Save reports to compare them later.")
				}
				ui.Text(c, hint).FontSize(13).TextColor(p.muted).TextAlign(ui.Center)
			})
			return
		}
		s.renderHistoryList(c, p, inModal)
		if len(s.analysisHistory) > 1 || cur != nil {
			s.renderHistoryCompare(c, p, cur)
		}
	})
}

func (s *State) renderHistoryList(c *ui.Context, p *palette, inModal bool) {
	ui.Column(c).FillWidth().Children(func() {
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Baseline).Padding(0, 0, 4, 0).Children(func() {
			ui.Text(c, s.tr("存下來的報表", "Saved reports")).FontSize(15).Bold().TextColor(p.ink).Grow(1).Role(ui.RoleHeading)
			ui.Text(c, fmt.Sprintf(s.tr("%d 份，最多 %d 份", "%d of %d"), len(s.analysisHistory), historyLimit)).FontSize(13).TextColor(p.muted)
		})
		for _, h := range s.analysisHistory {
			ui.Row(c.Key("hrec-"+h.ID)).FillWidth().Padding(10, 0, 10, 0).Gap(8).BorderWidth(0, 0, 1, 0).BorderColor(p.subtleLine).AlignItems(ui.Center).Children(func() {
				if s.analysisHistoryDelID == h.ID {
					ui.Text(c, fmt.Sprintf(s.tr("刪除「%s」？", "Delete “%s”?"), h.Name)).FontSize(14).TextColor(p.ink).Grow(1).MinWidth(0).SingleLine()
					if ghostButton(c.Key("hxdel"), p, s.tr("取消", "Cancel"), nil, s.analysisHistoryBusy).Clicked() {
						s.analysisHistoryDelID = ""
					}
					if dangerButton(c.Key("hcdel"), p, s.tr("刪除", "Delete"), nil, s.analysisHistoryBusy).Clicked() {
						s.deleteHistory(h.ID)
					}
					return
				}
				ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
					ui.Text(c, h.Name).FontSize(14).FontWeight(600).TextColor(p.ink).SingleLine()
					meta := []string{formatHKDMoney(h.Totals.NetSalesAmount, false)}
					if h.ScopeLabel != "" {
						meta = append(meta, h.ScopeLabel)
					}
					meta = append(meta, fmt.Sprintf(s.tr("%s 儲存", "saved %s"), formatSavedTime(h.SavedAt, s.settings.Locale)))
					ui.Text(c, strings.Join(meta, " · ")).FontSize(13).TextColor(p.muted).SingleLine().FontFeatures("tnum")
				})
				if softButton(c.Key("hopen"), p, s.tr("打開", "Open"), nil, s.analysisHistoryBusy).Clicked() {
					s.restoreHistoryReport(h)
					if inModal {
						s.historyModalOpen = false
					}
				}
				moreButton(c.Key("hmore"), p, s.tr("更多動作", "More actions"), s.analysisHistoryBusy, func(m *ui.Menu) {
					if m.Item(s.tr("匯出備份檔…", "Export a backup…")).Chosen() {
						s.exportHistoryJSONBackup(h)
					}
					m.Separator()
					if m.Item(s.tr("刪除…", "Delete…")).Danger().Chosen() {
						s.analysisHistoryDelID = h.ID
					}
				})
			})
		}
	})
}

// historyPicker is a labelled select over the saved reports.
func (s *State) historyPicker(c *ui.Context, p *palette, label string, id *string, names, ids []string) {
	ui.Column(c).Grow(1).Basis(0).MinWidth(0).Gap(6).Children(func() {
		ui.Text(c, label).FontSize(13).FontWeight(600).TextColor(p.body).SingleLine()
		chosen := names[0]
		for i := range ids {
			if ids[i] == *id {
				chosen = names[i]
			}
		}
		if ui.Select(c.Key("select"), &chosen, names).Label(label).FillWidth().Height(38).Disabled(s.analysisHistoryBusy).Changed() {
			for i := range names {
				if names[i] == chosen {
					*id = ids[i]
					return
				}
			}
		}
	})
}

func (s *State) renderHistoryCompare(c *ui.Context, p *palette, cur *desktop.HistoryReport) {
	var leftNames, leftIDs []string
	if cur != nil {
		leftNames = append(leftNames, fmt.Sprintf("%s · %s", s.tr("目前報表", "Report on screen"), formatHumanRange(s.settings.Locale, cur.From, cur.To)))
		leftIDs = append(leftIDs, historyCurrentSelector)
	}
	rightNames, rightIDs := []string{s.tr("選一份報表", "Choose a report")}, []string{""}
	for _, h := range s.analysisHistory {
		name := fmt.Sprintf("%s · %s", h.Name, formatSavedTime(h.SavedAt, s.settings.Locale))
		leftNames, leftIDs = append(leftNames, name), append(leftIDs, h.ID)
		rightNames, rightIDs = append(rightNames, name), append(rightIDs, h.ID)
	}
	ui.Column(c).FillWidth().Gap(12).Children(func() {
		ui.Text(c, s.tr("比較兩份報表", "Compare two reports")).FontSize(15).Bold().TextColor(p.ink).Role(ui.RoleHeading)
		ui.Row(c).FillWidth().Gap(12).Children(func() {
			s.historyPicker(c.Key("hist-a"), p, s.tr("這份報表", "This report"), &s.historyLeftID, leftNames, leftIDs)
			s.historyPicker(c.Key("hist-b"), p, s.tr("和哪一份比", "Compared with"), &s.historyRightID, rightNames, rightIDs)
		})
		a, b := s.resolveHistorySelection(s.historyLeftID), s.resolveHistorySelection(s.historyRightID)
		if a == nil || b == nil {
			return
		}
		cmp := compareHistoryReports(*a, *b)
		if !cmp.Comparable {
			noticeBannerTone(c, p, p.warn, iconAlert,
				s.tr("這兩份的帳號、門店或篩選不同，或資料不完整，所以不能直接比較。",
					"These reports cover different accounts, stores or filters, or are incomplete, so they cannot be compared."))
			return
		}
		ui.Column(c).FillWidth().Gap(2).Children(func() {
			text := s.tr("兩份的淨銷售額一樣", "Net sales are the same")
			if cmp.Difference > 0 {
				text = fmt.Sprintf(s.tr("多了 %s", "%s more"), formatHKDMoney(cmp.Difference, false))
			} else if cmp.Difference < 0 {
				text = fmt.Sprintf(s.tr("少了 %s", "%s less"), formatHKDMoney(-cmp.Difference, false))
			}
			if cmp.HasPercent && cmp.Difference != 0 {
				text += fmt.Sprintf("（%s）", formatDeltaRatio(cmp.Percent, true))
			}
			ui.Text(c, text).FontSize(24).Bold().TextColor(deltaColor(p, cmp.Difference, true)).FontFeatures("tnum")
			ui.Text(c, fmt.Sprintf(s.tr("%s 淨銷售 %s，%s 淨銷售 %s", "%s: %s, %s: %s"),
				formatHumanRange(s.settings.Locale, a.From, a.To), formatHKDMoney(a.Totals.NetSalesAmount, false),
				formatHumanRange(s.settings.Locale, b.From, b.To), formatHKDMoney(b.Totals.NetSalesAmount, false))).
				FontSize(13).TextColor(p.body).FontFeatures("tnum")
		})
		s.renderHistoryCompareTable(c, p, *a, *b)
	})
}

func (s *State) renderHistoryCompareTable(c *ui.Context, p *palette, a, b desktop.HistoryReport) {
	rows := buildHistoryStoreCompRows(a, b, s.historyCompSort)
	query := s.tableSearchQuery("hist-cmp")
	if q := normalizeSearchText(query); q != "" {
		filtered := make([]historyStoreCompRow, 0, len(rows))
		for _, r := range rows {
			if strings.Contains(normalizeSearchText(r.BusinessID+" "+r.Label), q) {
				filtered = append(filtered, r)
			}
		}
		rows = filtered
	}
	_, specs := s.tableSpecsForID("hist-cmp")
	cols, orig := filterTableColsByIDs([]ui.TableColumn{
		{ID: "store", Title: s.tr("門店", "Store"), Sortable: true},
		{ID: "a", Title: s.tr("這份報表", "This report"), Width: 128, Align: ui.End, Sortable: true},
		{ID: "b", Title: s.tr("比較對象", "Compared with"), Width: 128, Align: ui.End, Sortable: true},
		{ID: "diff", Title: s.tr("差異", "Difference"), Width: 128, Align: ui.End, Sortable: true},
		{ID: "pct", Title: s.tr("變化 %", "Change %"), Width: 96, Align: ui.End, Sortable: true},
	}, []string{"store", "a", "b", "diff", "pct"}, s.tableVisibleSet("hist-cmp", specs))
	ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
		if _, changed := searchBox(c, p, "hist-cmp-search", &query, s.tr("找門店", "Find a store"), 200); changed {
			s.setTableSearchQuery("hist-cmp", query)
		}
		ui.Spacer(c)
		s.columnPickerButton(c, p, "hist-cmp")
	})
	s.historyCompList.Sort = &s.historyCompSort
	ui.Table(c.Key("hist-cmp-table"), &s.historyCompList, cols, len(rows), func(row, col int) {
		r := rows[row]
		number := func(known bool, text string, ink ui.Color, weight int) {
			if !known {
				text, ink = "—", p.muted
			}
			ui.Text(c, text).FontSize(13).FontWeight(weight).TextColor(ink).SingleLine().FontFeatures("tnum")
		}
		switch orig[col] {
		case 0:
			label := r.Label
			if label == "" {
				label = r.BusinessID
			}
			ui.Text(c, label).FontSize(14).FontWeight(500).TextColor(p.ink).SingleLine()
		case 1:
			number(true, formatMoney(r.AmountA), p.ink, 600)
		case 2:
			number(r.HasB, formatMoney(r.AmountB), p.body, 400)
		case 3:
			number(r.HasB, formatMoney(r.Diff), deltaColor(p, r.Diff, true), 500)
		case 4:
			number(r.HasPct, formatDeltaRatio(r.Pct, true), deltaColor(p, r.Pct, true), 500)
		}
	}).Height(min(260, float32(42+len(rows)*34))).FillWidth()
}
