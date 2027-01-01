package nativeui

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"golang.org/x/text/unicode/norm"
)

const (
	presetsFileName      = "native-ui-presets.json"
	maxAnalysisPresets   = 20
	presetNameMax        = 60
	maxPinnedPresets     = 3
	maxReportBundleBytes = 190 * 1024 * 1024
)

// ReportWorkflow configures which outputs a one-click preset workflow packs into a ZIP bundle.
type ReportWorkflow struct {
	PDF      bool `json:"pdf"`
	Excel    bool `json:"excel"`
	AI       bool `json:"ai"`
	PerStore bool `json:"perStore"`
}

func defaultReportWorkflow() ReportWorkflow {
	return ReportWorkflow{PDF: true, Excel: true, AI: false, PerStore: false}
}

func (w ReportWorkflow) hasOutput() bool {
	return w.PDF || w.Excel || w.AI
}

func (w ReportWorkflow) summaryLabel(locale string) string {
	var parts []string
	if w.PDF {
		parts = append(parts, "PDF")
	}
	if w.Excel {
		parts = append(parts, "Excel")
	}
	if w.AI {
		parts = append(parts, "AI")
	}
	if w.PerStore {
		if locale == "en" {
			parts = append(parts, "per-store")
		} else {
			parts = append(parts, "含單店")
		}
	}
	if len(parts) == 0 {
		return "ZIP"
	}
	return strings.Join(parts, " ") + " · ZIP"
}

// AnalysisPreset stores a local-only query recipe (never credentials or rows).
type AnalysisPreset struct {
	ID          string          `json:"id"`
	Name        string          `json:"name"`
	Pinned      bool            `json:"pinned,omitempty"`
	LastUsedAt  int64           `json:"lastUsedAt,omitempty"`
	ProfileID   string          `json:"profileId"`
	ProfileName string          `json:"profileName,omitempty"`
	PeriodMode  int             `json:"periodMode"` // 0: month, 1: range, 2: week compare
	MonthMode   string          `json:"monthMode"`  // "fixed", "current", "previous"
	Month       string          `json:"month"`
	From        string          `json:"from"`
	To          string          `json:"to"`
	StoreIDs    []string        `json:"storeIds"`
	Search      string          `json:"search,omitempty"`
	GroupID     string          `json:"groupId,omitempty"`
	CatLevel    int             `json:"catLevel"`
	Facets      [5][]string     `json:"facets,omitempty"`
	ExclGifts   bool            `json:"exclGifts,omitempty"`
	ExclStamps  bool            `json:"exclStamps,omitempty"`
	Workflow    *ReportWorkflow `json:"workflow,omitempty"`
}

func (p AnalysisPreset) effectiveWorkflow() ReportWorkflow {
	if p.Workflow == nil {
		return defaultReportWorkflow()
	}
	return *p.Workflow
}

var (
	errPresetInvalid       = errors.New("preset invalid")
	errPresetName          = errors.New("preset name must be 1..60 characters")
	errPresetDuplicate     = errors.New("preset name already exists")
	errPresetLimit         = errors.New("preset limit reached (max 20)")
	errPresetPinLimit      = errors.New("pinned preset limit reached (max 3)")
	errPresetWorkflowEmpty = errors.New("select at least one workflow output (PDF, Excel, or AI)")
)

func formatPresetError(locale string, err error) string {
	en := locale == "en"
	pick := func(zh, eng string) string {
		if en {
			return eng
		}
		return zh
	}
	if err == nil {
		return ""
	}
	switch {
	case errors.Is(err, errPresetName):
		return pick("請輸入 1–60 字的名稱。", "Enter a name between 1 and 60 characters.")
	case errors.Is(err, errPresetDuplicate):
		return pick("已有相同名稱，請使用不同名稱，或選擇更新既有條件。", "This name is already used. Choose another name or update the existing preset.")
	case errors.Is(err, errPresetLimit):
		return pick("最多可儲存 20 組條件；請先刪除不用的條件，或更新既有條件。", "Up to 20 presets can be saved. Delete an unused preset or update an existing one.")
	case errors.Is(err, errPresetPinLimit):
		return pick("最多釘選 3 組條件，請先取消另一組釘選。", "You can pin up to 3 conditions. Unpin another one first.")
	case errors.Is(err, errPresetWorkflowEmpty):
		return pick("請至少勾選一種輸出格式（PDF / Excel / AI）。", "Select at least one output format (PDF / Excel / AI).")
	case errors.Is(err, errPresetInvalid):
		return pick("條件資料無效，請檢查日期、帳號及門店選擇。", "Invalid conditions. Check the dates, account, and selected stores.")
	default:
		return formatBackendError(locale, err)
	}
}

func presetTrimmedText(raw string, maxLen int, required bool) (string, error) {
	if len([]rune(raw)) > maxLen {
		return "", errPresetInvalid
	}
	trimmed := strings.TrimSpace(raw)
	if required && trimmed == "" {
		return "", errPresetInvalid
	}
	return trimmed, nil
}

func presetUniqueStrings(raw []string, maxCount int) ([]string, error) {
	if len(raw) > maxCount {
		return nil, errPresetInvalid
	}
	seen := make(map[string]bool, len(raw))
	out := make([]string, 0, len(raw))
	for _, item := range raw {
		val, err := presetTrimmedText(item, 256, true)
		if err != nil {
			return nil, err
		}
		if !seen[val] {
			seen[val] = true
			out = append(out, val)
		}
	}
	return out, nil
}

// normalizePresetDraft validates and normalizes a preset draft matching
// desktop/frontend/src/lib/analysisPresets.ts normalizePresetDraft.
func normalizePresetDraft(p AnalysisPreset) (AnalysisPreset, error) {
	out := p
	if out.PeriodMode != analysisModeMonth && out.PeriodMode != analysisModeRange && out.PeriodMode != analysisModeWeek {
		return out, errPresetInvalid
	}
	if out.MonthMode == "" {
		out.MonthMode = "fixed"
	}
	if out.MonthMode != "fixed" && out.MonthMode != "current" && out.MonthMode != "previous" {
		return out, errPresetInvalid
	}
	month, err := presetTrimmedText(out.Month, 7, false)
	if err != nil || !validateMonth(month) {
		return out, errPresetInvalid
	}
	from, err := presetTrimmedText(out.From, 10, false)
	if err != nil || !validISODate(from) {
		return out, errPresetInvalid
	}
	to, err := presetTrimmedText(out.To, 10, false)
	if err != nil || !validISODate(to) {
		return out, errPresetInvalid
	}
	if out.PeriodMode != analysisModeMonth {
		if from > to || out.MonthMode != "fixed" {
			return out, errPresetInvalid
		}
	}
	if out.CatLevel < 0 || out.CatLevel > 4 {
		return out, errPresetInvalid
	}
	profileID, err := presetTrimmedText(out.ProfileID, 256, true)
	if err != nil {
		return out, err
	}
	profileName, err := presetTrimmedText(out.ProfileName, 256, false)
	if err != nil {
		return out, err
	}
	search, err := presetTrimmedText(out.Search, 1000, false)
	if err != nil {
		return out, err
	}
	groupID, err := presetTrimmedText(out.GroupID, 256, false)
	if err != nil {
		return out, err
	}
	storeIDs, err := presetUniqueStrings(out.StoreIDs, 2000)
	if err != nil || len(storeIDs) == 0 {
		return out, errPresetInvalid
	}
	var facets [5][]string
	for lvl := range 5 {
		if len(out.Facets[lvl]) == 0 {
			continue
		}
		clean, err := presetUniqueStrings(out.Facets[lvl], 1000)
		if err != nil {
			return out, err
		}
		facets[lvl] = clean
	}
	if out.Workflow != nil {
		if !out.Workflow.hasOutput() {
			return out, errPresetWorkflowEmpty
		}
		wf := *out.Workflow
		out.Workflow = &wf
	}
	out.ProfileID = profileID
	out.ProfileName = profileName
	out.Month = month
	out.From = from
	out.To = to
	out.StoreIDs = storeIDs
	out.Search = search
	out.GroupID = groupID
	out.Facets = facets
	return out, nil
}

func validISODate(v string) bool {
	if len(v) != 10 {
		return false
	}
	t, err := time.Parse("2006-01-02", v)
	return err == nil && t.Format("2006-01-02") == v
}

// normalizePresetList validates a saved preset list matching normalizeList in
// desktop/frontend/src/lib/analysisPresets.ts.
func normalizePresetList(list []AnalysisPreset) ([]AnalysisPreset, error) {
	if len(list) > maxAnalysisPresets {
		return nil, errPresetLimit
	}
	ids := make(map[string]bool, len(list))
	names := make(map[string]bool, len(list))
	pinnedCount := 0
	out := make([]AnalysisPreset, 0, len(list))
	for _, entry := range list {
		id, err := presetTrimmedText(entry.ID, 80, true)
		if err != nil {
			return nil, errPresetInvalid
		}
		name, err := presetTrimmedText(entry.Name, presetNameMax, true)
		if err != nil {
			return nil, errPresetName
		}
		nk := presetNameKey(name)
		if ids[id] || names[nk] {
			return nil, errPresetDuplicate
		}
		ids[id] = true
		names[nk] = true
		if entry.LastUsedAt < 0 || entry.LastUsedAt > 8640000000000000 {
			return nil, errPresetInvalid
		}
		if entry.Pinned {
			pinnedCount++
			if pinnedCount > maxPinnedPresets {
				return nil, errPresetPinLimit
			}
		}
		normEntry, err := normalizePresetDraft(entry)
		if err != nil {
			return nil, err
		}
		normEntry.ID = id
		normEntry.Name = name
		out = append(out, normEntry)
	}
	return out, nil
}

func loadPresets(dataRoot string) ([]AnalysisPreset, error) {
	if dataRoot == "" {
		return nil, nil
	}
	data, err := os.ReadFile(filepath.Join(dataRoot, presetsFileName))
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var list []AnalysisPreset
	if err := json.Unmarshal(data, &list); err != nil {
		return nil, errPresetInvalid
	}
	return normalizePresetList(list)
}

func savePresets(dataRoot string, list []AnalysisPreset) error {
	if dataRoot == "" {
		return nil
	}
	normalized, err := normalizePresetList(list)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dataRoot, 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(normalized, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dataRoot, presetsFileName), data, 0o600)
}

func presetNameKey(name string) string {
	return strings.ToLower(norm.NFKC.String(strings.TrimSpace(name)))
}

func putPreset(list []AnalysisPreset, p AnalysisPreset) ([]AnalysisPreset, AnalysisPreset, error) {
	p.Name = strings.TrimSpace(p.Name)
	if len([]rune(p.Name)) == 0 || len([]rune(p.Name)) > presetNameMax {
		return list, p, errPresetName
	}
	if p.MonthMode != "current" && p.MonthMode != "previous" {
		p.MonthMode = "fixed"
	}
	// Backfill missing From/To for legacy month-only drafts when validating.
	if p.PeriodMode == analysisModeMonth {
		if !validISODate(p.From) || !validISODate(p.To) {
			if f, t, ok := deriveRangeFromMonth(p.Month, time.Now()); ok {
				if !validISODate(p.From) {
					p.From = f
				}
				if !validISODate(p.To) {
					p.To = t
				}
			}
		}
	}
	normalized, err := normalizePresetDraft(p)
	if err != nil {
		return list, p, err
	}
	p = normalized
	key := presetNameKey(p.Name)
	for _, existing := range list {
		if existing.ID != p.ID && presetNameKey(existing.Name) == key {
			return list, p, errPresetDuplicate
		}
	}
	if p.ID == "" {
		if len(list) >= maxAnalysisPresets {
			return list, p, errPresetLimit
		}
		p.ID = randomUUIDv4()
		return append(append([]AnalysisPreset(nil), list...), p), p, nil
	}
	out := make([]AnalysisPreset, len(list))
	found := false
	for i, existing := range list {
		if existing.ID == p.ID {
			p.Pinned = existing.Pinned
			p.LastUsedAt = existing.LastUsedAt
			out[i] = p
			found = true
		} else {
			out[i] = existing
		}
	}
	if !found {
		return list, p, errPresetInvalid
	}
	return out, p, nil
}

func togglePresetPin(list []AnalysisPreset, id string) ([]AnalysisPreset, error) {
	pinnedCount := 0
	targetIdx := -1
	for i, p := range list {
		if p.Pinned {
			pinnedCount++
		}
		if p.ID == id {
			targetIdx = i
		}
	}
	if targetIdx < 0 {
		return list, errors.New("preset not found")
	}
	out := append([]AnalysisPreset(nil), list...)
	if !out[targetIdx].Pinned && pinnedCount >= maxPinnedPresets {
		return list, errPresetPinLimit
	}
	out[targetIdx].Pinned = !out[targetIdx].Pinned
	return out, nil
}

func deletePresetByID(list []AnalysisPreset, id string) []AnalysisPreset {
	out := make([]AnalysisPreset, 0, len(list))
	for _, p := range list {
		if p.ID != id {
			out = append(out, p)
		}
	}
	return out
}

func resolvePresetMonth(p AnalysisPreset, now time.Time) string {
	if p.PeriodMode != analysisModeMonth || p.MonthMode == "fixed" {
		return p.Month
	}
	offset := 0
	if p.MonthMode == "previous" {
		offset = -1
	}
	d := time.Date(now.Year(), now.Month()+time.Month(offset), 1, 0, 0, 0, 0, time.Local)
	return d.Format("2006-01")
}

func presetShortcuts(list []AnalysisPreset) (pinned, recent []AnalysisPreset) {
	for _, p := range list {
		if p.Pinned && len(pinned) < maxPinnedPresets {
			pinned = append(pinned, p)
		} else if !p.Pinned && p.LastUsedAt > 0 {
			recent = append(recent, p)
		}
	}
	sort.Slice(recent, func(i, j int) bool { return recent[i].LastUsedAt > recent[j].LastUsedAt })
	if len(recent) > 3 {
		recent = recent[:3]
	}
	return pinned, recent
}

// reportBundleEntry is one file placed inside a workflow ZIP archive.
type reportBundleEntry struct {
	Name string
	Data []byte
}

// buildReportBundleZIP builds a flat, validated ZIP archive matching Wails reportBundle.ts.
func buildReportBundleZIP(entries []reportBundleEntry) ([]byte, error) {
	if len(entries) == 0 {
		return nil, errors.New("no report files to export")
	}
	seen := make(map[string]bool, len(entries))
	totalBytes := 0
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, e := range entries {
		name := strings.TrimSpace(e.Name)
		if name == "" || strings.ContainsAny(name, `/\:`) || seen[name] {
			return nil, fmt.Errorf("invalid or duplicate report filename: %q", e.Name)
		}
		if totalBytes+len(e.Data) > maxReportBundleBytes {
			return nil, errors.New("report bundle exceeds 190 MiB")
		}
		totalBytes += len(e.Data)
		seen[name] = true
		hdr := &zip.FileHeader{
			Name:   name,
			Method: zip.Store, // PDFs and XLSX are already compressed
		}
		w, err := zw.CreateHeader(hdr)
		if err != nil {
			return nil, err
		}
		if _, err := w.Write(e.Data); err != nil {
			return nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
