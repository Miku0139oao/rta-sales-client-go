// Package nativeui implements the pure-Go MyGo native desktop interface for
// RTA Sales Analyzer, backed directly by *desktop.App.
package nativeui

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
)

const settingsFileName = "native-ui-settings.json"

// TableSortPref stores persisted sort column and direction for an analysis table.
type TableSortPref struct {
	Column     string `json:"column"`
	Descending bool   `json:"descending,omitempty"`
}

// MCPTunnelSession stores one relay tunnel session bound to this desktop
// client. Each session connects to the relay as its own tunnel and has its own
// pairing code.
type MCPTunnelSession struct {
	ID     string `json:"id"`
	Secret string `json:"secret"`
	Name   string `json:"name,omitempty"`
}

// Settings holds persisted preferences for the MyGo native UI.
type Settings struct {
	Theme              string                   `json:"theme"`  // "system", "light", "dark"
	Locale             string                   `json:"locale"` // "zh-TW", "en"
	AutoCheckUpdates   *bool                    `json:"autoCheckUpdates,omitempty"`
	MaxJobs            int                      `json:"maxJobs"`
	Concurrency        int                      `json:"concurrency"`
	SimulateStoreCount int                      `json:"simulateStoreCount,omitempty"`
	RankingLimit       int                      `json:"rankingLimit,omitempty"`
	AnalysisProfileID  string                   `json:"analysisProfileId,omitempty"`
	AnalysisMode       int                      `json:"analysisMode,omitempty"`
	AnalysisMonth      string                   `json:"analysisMonth,omitempty"`
	AnalysisFrom       string                   `json:"analysisFrom,omitempty"`
	AnalysisTo         string                   `json:"analysisTo,omitempty"`
	AnalysisCatLevel   int                      `json:"analysisCatLevel,omitempty"`
	AnalysisStoreIDs   []string                 `json:"analysisStoreIds,omitempty"`
	AnalysisExclGifts  bool                     `json:"analysisExclGifts,omitempty"`
	AnalysisExclStamps bool                     `json:"analysisExclStamps,omitempty"`
	TableSorts         map[string]TableSortPref `json:"tableSorts,omitempty"`
	TableColumns       map[string][]string      `json:"tableColumns,omitempty"`
	MappingPath        string                   `json:"mappingPath,omitempty"`
	UseLocalMapping    bool                     `json:"useLocalMapping,omitempty"`
	MCPHTTPAddr        string                   `json:"mcpHttpAddr,omitempty"`
	MCPPublicURL       string                   `json:"mcpPublicUrl,omitempty"`
	MCPBearerToken     string                   `json:"mcpBearerToken,omitempty"`
	MCPAutoStart       bool                     `json:"mcpAutoStart,omitempty"`
	MCPRelayURL        string                   `json:"mcpRelayUrl,omitempty"`
	MCPRelayConnectKey string                   `json:"mcpRelayConnectKey,omitempty"`
	// MCPTunnelID/MCPTunnelSecret mirror the first session for older builds;
	// MCPTunnelSessions is the authoritative list.
	MCPTunnelID        string             `json:"mcpTunnelId,omitempty"`
	MCPTunnelSecret    string             `json:"mcpTunnelSecret,omitempty"`
	MCPTunnelSessions  []MCPTunnelSession `json:"mcpTunnelSessions,omitempty"`
	RelayListenAddr    string             `json:"relayListenAddr,omitempty"`
	RelayStaticDir     string             `json:"relayStaticDir,omitempty"`
	RelayRemoteURL     string             `json:"relayRemoteUrl,omitempty"`
	RelayClientEnabled bool               `json:"relayClientEnabled,omitempty"`
}

func (s Settings) autoCheckUpdatesEnabled() bool {
	return s.AutoCheckUpdates == nil || *s.AutoCheckUpdates
}

func defaultSettings() Settings {
	return Settings{
		Theme:              "system",
		Locale:             "zh-TW",
		AutoCheckUpdates:   boolPtr(true),
		MaxJobs:            defaultMaxJobs,
		Concurrency:        defaultConcurrency,
		SimulateStoreCount: defaultSimulateStoreCount,
		RankingLimit:       defaultRankingLimit,
		MCPHTTPAddr:        "127.0.0.1:8788",
		// The hosted public relay works without a connect key; users only need
		// their session pairing code. Self-hosted relays can override this.
		MCPRelayURL:     "https://mcp.rtasales.com",
		RelayListenAddr: "127.0.0.1:8787",
		RelayRemoteURL:  "https://rtasales.com",
	}
}

func loadSettings(dataRoot string) Settings {
	s := defaultSettings()
	if dataRoot == "" {
		return s
	}
	data, err := os.ReadFile(filepath.Join(dataRoot, settingsFileName))
	if err != nil {
		return s
	}
	var parsed Settings
	if err := json.Unmarshal(data, &parsed); err != nil {
		return s
	}
	if parsed.Theme == "light" || parsed.Theme == "dark" || parsed.Theme == "system" {
		s.Theme = parsed.Theme
	}
	if parsed.Locale == "en" || parsed.Locale == "zh-TW" {
		s.Locale = parsed.Locale
	}
	if parsed.AutoCheckUpdates != nil {
		s.AutoCheckUpdates = boolPtr(*parsed.AutoCheckUpdates)
	}
	if parsed.MaxJobs > 0 {
		s.MaxJobs = normalizeMaxJobs(parsed.MaxJobs)
	}
	if parsed.Concurrency > 0 {
		s.Concurrency = normalizeConcurrency(parsed.Concurrency)
	}
	s.SimulateStoreCount = normalizeSimulateStoreCount(parsed.SimulateStoreCount)
	s.RankingLimit = normalizeRankingLimit(parsed.RankingLimit)
	s.AnalysisProfileID = strings.TrimSpace(parsed.AnalysisProfileID)
	if parsed.AnalysisMode >= analysisModeMonth && parsed.AnalysisMode <= analysisModeWeek {
		s.AnalysisMode = parsed.AnalysisMode
	}
	if validateMonth(parsed.AnalysisMonth) {
		s.AnalysisMonth = strings.TrimSpace(parsed.AnalysisMonth)
	}
	if ok, _ := validateDateRange(parsed.AnalysisFrom, parsed.AnalysisTo); ok {
		s.AnalysisFrom = strings.TrimSpace(parsed.AnalysisFrom)
		s.AnalysisTo = strings.TrimSpace(parsed.AnalysisTo)
	}
	if parsed.AnalysisCatLevel >= 0 && parsed.AnalysisCatLevel <= 4 {
		s.AnalysisCatLevel = parsed.AnalysisCatLevel
	}
	if len(parsed.AnalysisStoreIDs) > 0 {
		s.AnalysisStoreIDs = parsed.AnalysisStoreIDs
	}
	s.AnalysisExclGifts = parsed.AnalysisExclGifts
	s.AnalysisExclStamps = parsed.AnalysisExclStamps
	if len(parsed.TableSorts) > 0 {
		s.TableSorts = parsed.TableSorts
	}
	if len(parsed.TableColumns) > 0 {
		s.TableColumns = parsed.TableColumns
	}
	s.MappingPath = strings.TrimSpace(parsed.MappingPath)
	s.UseLocalMapping = parsed.UseLocalMapping
	if addr := strings.TrimSpace(parsed.MCPHTTPAddr); addr != "" {
		s.MCPHTTPAddr = addr
	}
	s.MCPPublicURL = strings.TrimSpace(parsed.MCPPublicURL)
	s.MCPBearerToken = strings.TrimSpace(parsed.MCPBearerToken)
	if addr := strings.TrimSpace(parsed.RelayListenAddr); addr != "" {
		s.RelayListenAddr = addr
	}
	s.RelayStaticDir = strings.TrimSpace(parsed.RelayStaticDir)
	if u := strings.TrimSpace(parsed.RelayRemoteURL); u != "" {
		s.RelayRemoteURL = u
	}
	s.MCPAutoStart = parsed.MCPAutoStart
	if u := strings.TrimSpace(parsed.MCPRelayURL); u != "" {
		s.MCPRelayURL = u
	}
	s.MCPRelayConnectKey = strings.TrimSpace(parsed.MCPRelayConnectKey)
	s.MCPTunnelID = strings.TrimSpace(parsed.MCPTunnelID)
	s.MCPTunnelSecret = strings.TrimSpace(parsed.MCPTunnelSecret)
	s.MCPTunnelSessions = normalizeMCPTunnelSessions(parsed.MCPTunnelSessions, s.MCPTunnelID, s.MCPTunnelSecret)
	if len(s.MCPTunnelSessions) > 0 {
		s.MCPTunnelID = s.MCPTunnelSessions[0].ID
		s.MCPTunnelSecret = s.MCPTunnelSessions[0].Secret
	}
	s.RelayClientEnabled = parsed.RelayClientEnabled
	return s
}

func saveSettings(dataRoot string, s Settings) error {
	if dataRoot == "" {
		return nil
	}
	if err := os.MkdirAll(dataRoot, 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dataRoot, settingsFileName), data, 0o600)
}

func (s *State) tr(zh, en string) string {
	if s.settings.Locale == "en" {
		return en
	}
	return zh
}

func buildTheme(pref string, systemDark bool) *ui.Theme {
	if resolveDark(pref, systemDark) {
		return darkPalette.theme(true)
	}
	return lightPalette.theme(false)
}

func formatMoney(v float64) string {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return "-"
	}
	neg := v < 0
	if neg {
		v = -v
	}
	whole := int64(math.Round(v))
	if math.Abs(v-math.Floor(v)) >= 0.005 {
		frac := fmt.Sprintf("%.2f", v-math.Floor(v))
		s := addCommas(strconv.FormatInt(int64(math.Floor(v)), 10)) + frac[1:]
		if neg {
			return "-" + s
		}
		return s
	}
	s := addCommas(strconv.FormatInt(whole, 10))
	if neg {
		return "-" + s
	}
	return s
}

func formatNumber(v float64) string {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return "-"
	}
	if math.Abs(v-math.Round(v)) < 0.005 {
		return addCommas(strconv.FormatInt(int64(math.Round(v)), 10))
	}
	return fmt.Sprintf("%.2f", v)
}

func formatPct(cur, base float64) string {
	if base == 0 || math.IsNaN(cur) || math.IsNaN(base) {
		return "-"
	}
	return fmt.Sprintf("%+.1f%%", (cur-base)/math.Abs(base)*100)
}

func formatShare(part, total float64) string {
	if total == 0 || math.IsNaN(part) || math.IsNaN(total) {
		return "-"
	}
	return fmt.Sprintf("%.1f%%", part/total*100)
}

func addCommas(s string) string {
	if len(s) <= 3 {
		return s
	}
	var b strings.Builder
	rem := len(s) % 3
	if rem > 0 {
		b.WriteString(s[:rem])
		if len(s) > rem {
			b.WriteByte(',')
		}
	}
	for i := rem; i < len(s); i += 3 {
		b.WriteString(s[i : i+3])
		if i+3 < len(s) {
			b.WriteByte(',')
		}
	}
	return b.String()
}
