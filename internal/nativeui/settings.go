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

// Settings holds persisted preferences for the MyGo native UI.
type Settings struct {
	Theme              string `json:"theme"`  // "system", "light", "dark"
	Locale             string `json:"locale"` // "zh-TW", "en"
	MaxJobs            int    `json:"maxJobs"`
	Concurrency        int    `json:"concurrency"`
	MappingPath        string `json:"mappingPath,omitempty"`
	MCPHTTPAddr        string `json:"mcpHttpAddr,omitempty"`
	MCPPublicURL       string `json:"mcpPublicUrl,omitempty"`
	MCPAutoStart       bool   `json:"mcpAutoStart,omitempty"`
	MCPRelayURL        string `json:"mcpRelayUrl,omitempty"`
	MCPRelayConnectKey string `json:"mcpRelayConnectKey,omitempty"`
	MCPTunnelID        string `json:"mcpTunnelId,omitempty"`
	MCPTunnelSecret    string `json:"mcpTunnelSecret,omitempty"`
	RelayListenAddr    string `json:"relayListenAddr,omitempty"`
	RelayStaticDir     string `json:"relayStaticDir,omitempty"`
	RelayRemoteURL     string `json:"relayRemoteUrl,omitempty"`
	RelayClientEnabled bool   `json:"relayClientEnabled,omitempty"`
}

func defaultSettings() Settings {
	return Settings{
		Theme:           "system",
		Locale:          "zh-TW",
		MaxJobs:         2000,
		Concurrency:     160,
		MCPHTTPAddr:     "127.0.0.1:8788",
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
	if parsed.MaxJobs > 0 {
		s.MaxJobs = parsed.MaxJobs
	}
	if parsed.Concurrency > 0 {
		s.Concurrency = parsed.Concurrency
	}
	s.MappingPath = strings.TrimSpace(parsed.MappingPath)
	if addr := strings.TrimSpace(parsed.MCPHTTPAddr); addr != "" {
		s.MCPHTTPAddr = addr
	}
	s.MCPPublicURL = strings.TrimSpace(parsed.MCPPublicURL)
	if addr := strings.TrimSpace(parsed.RelayListenAddr); addr != "" {
		s.RelayListenAddr = addr
	}
	s.RelayStaticDir = strings.TrimSpace(parsed.RelayStaticDir)
	if u := strings.TrimSpace(parsed.RelayRemoteURL); u != "" {
		s.RelayRemoteURL = u
	}
	s.MCPAutoStart = parsed.MCPAutoStart
	s.MCPRelayURL = strings.TrimSpace(parsed.MCPRelayURL)
	s.MCPRelayConnectKey = strings.TrimSpace(parsed.MCPRelayConnectKey)
	s.MCPTunnelID = strings.TrimSpace(parsed.MCPTunnelID)
	s.MCPTunnelSecret = strings.TrimSpace(parsed.MCPTunnelSecret)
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
