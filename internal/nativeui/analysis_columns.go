package nativeui

import (
	"fmt"
	"sort"
	"strings"

	"github.com/Miku0139oao/rta-sales-client-go/desktop"
	"github.com/egoist/mygo/ui"
)

// analysisQueryDraft captures the editable query inputs for dirty-check & restore parity.
type analysisQueryDraft struct {
	ProfileID string
	Mode      int
	Month     string
	From      string
	To        string
	StoreIDs  []string
	Stores    []desktop.SalesAnalysisStore
}

func (d analysisQueryDraft) equal(o analysisQueryDraft) bool {
	if d.ProfileID != o.ProfileID || d.Mode != o.Mode {
		return false
	}
	if d.Mode == analysisModeMonth {
		if d.Month != o.Month {
			return false
		}
	} else {
		if d.From != o.From || d.To != o.To {
			return false
		}
	}
	if len(d.StoreIDs) != len(o.StoreIDs) {
		return false
	}
	for i := range d.StoreIDs {
		if d.StoreIDs[i] != o.StoreIDs[i] {
			return false
		}
	}
	return true
}

func (s *State) captureQueryDraft() analysisQueryDraft {
	ids := make([]string, 0, len(s.analysisSelected))
	for id, ok := range s.analysisSelected {
		if ok {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	stores := make([]desktop.SalesAnalysisStore, len(s.analysisStores))
	copy(stores, s.analysisStores)
	return analysisQueryDraft{
		ProfileID: s.analysisProfileID,
		Mode:      s.analysisMode,
		Month:     strings.TrimSpace(s.analysisMonth),
		From:      strings.TrimSpace(s.analysisFrom),
		To:        strings.TrimSpace(s.analysisTo),
		StoreIDs:  ids,
		Stores:    stores,
	}
}

func (s *State) isQueryDirty() bool {
	if s.stagedPreset != nil {
		return true
	}
	if s.analysisResult == nil || s.appliedQuery == nil {
		return false
	}
	return !s.captureQueryDraft().equal(*s.appliedQuery)
}

func (s *State) restoreQuery() {
	saved := s.beforePresetQuery
	if saved == nil {
		saved = s.appliedQuery
	}
	if saved == nil || s.analysisBusy || s.exportBusy || s.workflowRunning {
		return
	}
	s.analysisStoreLoadGen++
	s.analysisStoresLoading = false
	s.analysisProfileID = saved.ProfileID
	s.analysisMode = saved.Mode
	s.analysisMonth = saved.Month
	s.analysisFrom = saved.From
	s.analysisTo = saved.To
	s.analysisStores = make([]desktop.SalesAnalysisStore, len(saved.Stores))
	copy(s.analysisStores, saved.Stores)
	s.analysisSelected = make(map[string]bool, len(saved.StoreIDs))
	for _, id := range saved.StoreIDs {
		s.analysisSelected[id] = true
	}
	s.stagedPreset = nil
	s.beforePresetQuery = nil
	s.presetWarning = ""
	s.analysisErr = ""
	s.persistAnalysisQueryContext()
}

// ---------------- Per-table column visibility ----------------

type tableColumnSpec struct {
	ID    string
	Label string
}

// resolveVisibleColumnIDs returns the set of visible column IDs for tableID.
// When no valid saved preference exists, all columns are visible (matching Wails readColumns).
func resolveVisibleColumnIDs(prefs map[string][]string, tableID string, allIDs []string) map[string]bool {
	out := make(map[string]bool, len(allIDs))
	valid := make(map[string]bool, len(allIDs))
	for _, id := range allIDs {
		valid[id] = true
	}
	if saved := prefs[tableID]; len(saved) > 0 {
		for _, id := range saved {
			if valid[id] {
				out[id] = true
			}
		}
	}
	if len(out) == 0 {
		for _, id := range allIDs {
			out[id] = true
		}
	}
	return out
}

func (s *State) tableVisibleSet(tableID string, specs []tableColumnSpec) map[string]bool {
	ids := make([]string, len(specs))
	for i, sp := range specs {
		ids[i] = sp.ID
	}
	return resolveVisibleColumnIDs(s.settings.TableColumns, tableID, ids)
}

func (s *State) toggleTableColumn(tableID string, specs []tableColumnSpec, colID string) {
	vis := s.tableVisibleSet(tableID, specs)
	if vis[colID] {
		if len(vis) <= 1 {
			return // Keep at least one column visible (matching Wails AnalysisDataTable).
		}
		delete(vis, colID)
	} else {
		vis[colID] = true
	}
	var kept []string
	for _, sp := range specs {
		if vis[sp.ID] {
			kept = append(kept, sp.ID)
		}
	}
	if s.settings.TableColumns == nil {
		s.settings.TableColumns = make(map[string][]string)
	}
	if len(kept) == len(specs) {
		delete(s.settings.TableColumns, tableID)
	} else {
		s.settings.TableColumns[tableID] = kept
	}
	s.persistSettings()
}

func (s *State) resetTableColumns(tableID string) {
	if s.settings.TableColumns == nil {
		return
	}
	delete(s.settings.TableColumns, tableID)
	s.persistSettings()
}

func filterTableColsByIDs[T any](allCols []T, ids []string, vis map[string]bool) (cols []T, origIdx []int) {
	for i, id := range ids {
		if vis[id] {
			cols = append(cols, allCols[i])
			origIdx = append(origIdx, i)
		}
	}
	if len(cols) == 0 && len(allCols) > 0 {
		for i := range allCols {
			cols = append(cols, allCols[i])
			origIdx = append(origIdx, i)
		}
	}
	return cols, origIdx
}

func filterAnalysisTableVisible(tbl analysisTable, prefs map[string][]string) analysisTable {
	if len(tbl.Columns) == 0 {
		return tbl
	}
	ids := make([]string, len(tbl.Columns))
	for i, c := range tbl.Columns {
		ids[i] = c.ID
	}
	vis := resolveVisibleColumnIDs(prefs, tbl.ID, ids)
	if len(vis) == len(tbl.Columns) {
		return tbl
	}
	keptCols := make([]analysisTableCol, 0, len(vis))
	keptIdx := make([]int, 0, len(vis))
	for i, c := range tbl.Columns {
		if vis[c.ID] {
			keptCols = append(keptCols, c)
			keptIdx = append(keptIdx, i)
		}
	}
	if len(keptCols) == 0 {
		return tbl
	}
	rows := make([]analysisTableRow, len(tbl.Rows))
	for ri, r := range tbl.Rows {
		cells := make([]any, len(keptIdx))
		for ci, oi := range keptIdx {
			if oi < len(r.Cells) {
				cells[ci] = r.Cells[oi]
			}
		}
		rows[ri] = analysisTableRow{Cells: cells, Fixed: r.Fixed, Group: r.Group}
	}
	return analysisTable{
		ID:      tbl.ID,
		Name:    tbl.Name,
		Columns: keptCols,
		Rows:    rows,
	}
}

func (s *State) tableSpecsForID(tableID string) (title string, specs []tableColumnSpec) {
	en := s.settings.Locale == "en"
	pick := func(zh, eng string) string {
		if en {
			return eng
		}
		return zh
	}
	switch tableID {
	case "stores":
		return pick("門店銷售比較", "Store Comparison"), []tableColumnSpec{
			{"id", pick("代碼", "ID")},
			{"name", pick("門店名稱", "Store Name")},
			{"cur", pick("本期", "Current")},
			{"prev", pick("上期", "Previous")},
			{"yoy", pick("去年同期", "Year ago")},
			{"vsPrev", pick("較上期", "vs Prev")},
			{"vsYoY", pick("較去年", "vs YoY")},
			{"tx", pick("交易數", "Tx")},
			{"basket", pick("客單價", "Basket")},
		}
	case "categories":
		return pick("類別期間比較", "Category Comparison"), []tableColumnSpec{
			{"name", pick("類別名稱", "Category")},
			{"cur", pick("本期", "Current")},
			{"share", pick("佔比", "Share")},
			{"prev", pick("上期", "Prev")},
			{"prev2", pick("前期", "Prev 2")},
			{"yoy", pick("去年", "YoY")},
			{"vsPrev", pick("較上期", "vs Prev")},
			{"vsYoY", pick("較去年", "vs YoY")},
		}
	case "products":
		return pick("商品明細", "Products"), []tableColumnSpec{
			{"store", pick("門店", "Store")},
			{"cat", pick("分類", "Category")},
			{"code", pick("貨號", "Code")},
			{"name", pick("商品名稱 / 品牌", "Product / Brand")},
			{"tx", pick("交易數", "Tx")},
			{"gross", pick("銷售額", "Gross")},
			{"ret", pick("退貨", "Returns")},
			{"qty", pick("淨數量", "Qty")},
			{"amount", pick("淨銷售額", "Net Sales")},
		}
	case "weekly":
		return pick("門店週表現明細", "Weekly Store Breakdown"), []tableColumnSpec{
			{"store", pick("門店 / 分類", "Store / Segment")},
			{"tw", pick("本週／本期", "This week / Current")},
			{"lw", pick("上週／上期", "Last week / Previous")},
			{"var", pick("差異", "Variance")},
			{"varPct", pick("差異 %", "Var %")},
			{"wkday", pick("平日 %", "Weekday %")},
			{"wkend", pick("假日 %", "Weekend %")},
			{"cust", pick("客數 %", "Cust %")},
		}
	case "top-sales", "top-quantity":
		lbl := pick("熱銷商品排行（金額）", "Top Products (Amount)")
		if tableID == "top-quantity" {
			lbl = pick("熱銷商品排行（數量）", "Top Products (Quantity)")
		}
		return lbl, []tableColumnSpec{
			{"rank", "#"},
			{"code", pick("貨號", "Code")},
			{"name", pick("商品名稱", "Name")},
			{"amount", pick("淨銷售額", "Net Sales")},
			{"qty", pick("淨數量", "Qty")},
		}
	case "focus-sales", "focus-quantity":
		lbl := pick("重點商品（依金額）", "Focus Products (Sales)")
		if tableID == "focus-quantity" {
			lbl = pick("重點商品（依數量）", "Focus Products (Quantity)")
		}
		return lbl, []tableColumnSpec{
			{"group", pick("群組", "Group")},
			{"code", pick("貨號", "Code")},
			{"name", pick("商品名稱", "Name")},
			{"amount", pick("基準金額", "Base Amt")},
			{"qty", pick("基準量", "Base Qty")},
			{"curAmt", pick("本期金額", "Current Amt")},
		}
	case "hist-cmp":
		return pick("歷史比較", "History Comparison"), []tableColumnSpec{
			{"store", pick("門店", "Store")},
			{"a", "A"},
			{"b", "B"},
			{"diff", pick("差異", "Difference")},
			{"pct", pick("變化 %", "Change %")},
		}
	}
	return "", nil
}

func (s *State) columnPickerButton(c *ui.Context, p *palette, tableID string) {
	_, specs := s.tableSpecsForID(tableID)
	if len(specs) == 0 {
		return
	}
	vis := s.tableVisibleSet(tableID, specs)
	lbl := s.tr("欄位", "Columns")
	if len(vis) < len(specs) {
		lbl = fmt.Sprintf("%s (%d/%d)", s.tr("欄位", "Columns"), len(vis), len(specs))
	}
	if ghostButton(c.Key("colbtn-"+tableID), p, lbl, iconColumns, false).Height(28).PaddingX(9).Clicked() {
		s.columnPickerTable = tableID
	}
}

func (s *State) renderColumnPickerModal(c *ui.Context, p *palette) {
	if s.columnPickerTable == "" {
		return
	}
	tableID := s.columnPickerTable
	title, specs := s.tableSpecsForID(tableID)
	if len(specs) == 0 {
		s.columnPickerTable = ""
		return
	}
	open := true
	ui.Modal(c, &open, func() {
		vis := s.tableVisibleSet(tableID, specs)
		ui.Column(c).Width(360).Gap(12).Padding(6).Children(func() {
			cardHeader(c, p,
				s.tr("顯示欄位", "Visible columns"),
				title,
				func() {
					if ghostButton(c, p, s.tr("重設", "Reset"), nil, len(vis) == len(specs)).Height(28).PaddingX(8).Clicked() {
						s.resetTableColumns(tableID)
					}
				},
			)
			ui.Column(c).FillWidth().Gap(6).Padding(8, 10, 8, 10).Radius(10).Background(p.field).Border(1, p.line).Children(func() {
				for _, sp := range specs {
					checked := vis[sp.ID]
					disabled := checked && len(vis) <= 1
					if ui.Checkbox(c.Key("colvis-"+tableID+"-"+sp.ID), &checked, sp.Label).Disabled(disabled).Changed() {
						s.toggleTableColumn(tableID, specs, sp.ID)
					}
				}
			})
			ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
				ui.Text(c, s.tr("至少保留一欄；偏好會自動儲存。", "Keep at least one column; saved automatically.")).FontSize(12.5).TextColor(p.muted)
				ui.Spacer(c)
				if primaryButton(c, p, s.tr("完成", "Done"), iconCheck, false).Height(30).Clicked() {
					open = false
				}
			})
		})
	})
	if !open {
		s.columnPickerTable = ""
	}
}
