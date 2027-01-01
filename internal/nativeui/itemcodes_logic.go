package nativeui

import (
	"strings"
	"unicode"

	"github.com/Miku0139oao/rta-sales-client-go/desktop"
)

// splitManCodes splits raw item-code input on any unicode whitespace, ASCII comma,
// or full-width comma (，), matching Wails manCodes.ts and desktop/mancodes.go.
func splitManCodes(raw string) []string {
	fields := strings.FieldsFunc(raw, func(r rune) bool {
		return unicode.IsSpace(r) || r == ',' || r == '，'
	})
	codes := make([]string, 0, len(fields))
	for _, f := range fields {
		f = strings.TrimSpace(f)
		if f != "" {
			codes = append(codes, f)
		}
	}
	return codes
}

// uniqueManCodes deduplicates codes while preserving first-seen order.
func uniqueManCodes(values []string) (unique []string, duplicateCount int) {
	seen := make(map[string]struct{}, len(values))
	unique = make([]string, 0, len(values))
	for _, v := range values {
		v = strings.TrimSpace(v)
		if v == "" {
			continue
		}
		if _, exists := seen[v]; exists {
			duplicateCount++
			continue
		}
		seen[v] = struct{}{}
		unique = append(unique, v)
	}
	return unique, duplicateCount
}

// parseUniqueCodeCount splits raw input (including full-width commas) and counts unique codes.
func parseUniqueCodeCount(raw string) int {
	unique, _ := uniqueManCodes(splitManCodes(raw))
	return len(unique)
}

// mergeNewManCodes adds parsed incoming codes to existing codes, skipping codes
// already in existing or repeated inside incoming.
func mergeNewManCodes(existing, incoming []string) (merged []string, added []string, skipped int) {
	seen := make(map[string]struct{}, len(existing)+len(incoming))
	merged = make([]string, 0, len(existing)+len(incoming))
	for _, c := range existing {
		c = strings.TrimSpace(c)
		if c == "" {
			continue
		}
		if _, ok := seen[c]; !ok {
			seen[c] = struct{}{}
			merged = append(merged, c)
		}
	}
	for _, c := range incoming {
		c = strings.TrimSpace(c)
		if c == "" {
			continue
		}
		if _, ok := seen[c]; ok {
			skipped++
			continue
		}
		seen[c] = struct{}{}
		added = append(added, c)
		merged = append(merged, c)
	}
	return merged, added, skipped
}

// filterManCodeGroups filters groups by name or any code (case-insensitive trimmed).
func filterManCodeGroups(groups []desktop.ManCodeGroup, query string) []desktop.ManCodeGroup {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return groups
	}
	out := make([]desktop.ManCodeGroup, 0, len(groups))
	for _, g := range groups {
		if strings.Contains(strings.ToLower(g.Name), q) {
			out = append(out, g)
			continue
		}
		matched := false
		for _, code := range g.Codes {
			if strings.Contains(strings.ToLower(code), q) {
				matched = true
				break
			}
		}
		if matched {
			out = append(out, g)
		}
	}
	return out
}

// validateManCodeGroupName mirrors Wails ItemCodesPage client-side validation.
func validateManCodeGroupName(locale string, groups []desktop.ManCodeGroup, editingID, rawName string) string {
	name := strings.TrimSpace(rawName)
	en := locale == "en"
	if name == "" {
		if en {
			return "This field is required"
		}
		return "此欄位為必填"
	}
	for _, g := range groups {
		if g.ID != editingID && g.Name == name {
			if en {
				return "A group with this name already exists"
			}
			return "組別名稱已存在"
		}
	}
	return ""
}

// findManCodeGroup returns the saved group matching id, if present.
func findManCodeGroup(groups []desktop.ManCodeGroup, id string) (desktop.ManCodeGroup, bool) {
	if id == "" {
		return desktop.ManCodeGroup{}, false
	}
	for _, g := range groups {
		if g.ID == id {
			return g, true
		}
	}
	return desktop.ManCodeGroup{}, false
}

// manEditorDirty reports whether the item-code editor has unsaved changes.
func manEditorDirty(groups []desktop.ManCodeGroup, selectedID, editName, editRaw, pasteDraft string) bool {
	if strings.TrimSpace(pasteDraft) != "" {
		return true
	}
	if selectedID == "" {
		return strings.TrimSpace(editName) != "" || strings.TrimSpace(editRaw) != ""
	}
	saved, ok := findManCodeGroup(groups, selectedID)
	if !ok {
		return strings.TrimSpace(editName) != "" || strings.TrimSpace(editRaw) != ""
	}
	if strings.TrimSpace(editName) != strings.TrimSpace(saved.Name) {
		return true
	}
	return strings.TrimSpace(editRaw) != strings.TrimSpace(strings.Join(saved.Codes, "\n"))
}

// removeManCode returns a copy of codes with target removed.
func removeManCode(codes []string, target string) []string {
	out := make([]string, 0, len(codes))
	for _, c := range codes {
		if c != target {
			out = append(out, c)
		}
	}
	return out
}
