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
	MCPAutoStart       bool   `json:"mcpAutoStart,omitempty"`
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
	if addr := strings.TrimSpace(parsed.RelayListenAddr); addr != "" {
		s.RelayListenAddr = addr
	}
	s.RelayStaticDir = strings.TrimSpace(parsed.RelayStaticDir)
	if u := strings.TrimSpace(parsed.RelayRemoteURL); u != "" {
		s.RelayRemoteURL = u
	}
	s.MCPAutoStart = parsed.MCPAutoStart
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
	dark := systemDark
	switch pref {
	case "light":
		dark = false
	case "dark":
		dark = true
	}
	var t *ui.Theme
	if dark {
		t = ui.DarkTheme()
		t.Background = ui.Hex("#0f1417")
		t.Surface = ui.Hex("#182024")
		t.SurfaceHover = ui.Hex("#202a2f")
		t.SurfacePressed = ui.Hex("#27343a")
		t.Border = ui.Hex("#2a373d")
		t.Text = ui.Hex("#e8f0f2")
		t.TextMuted = ui.Hex("#93a8b0")
		t.Accent = ui.Hex("#2bb3aa")
		t.AccentHover = ui.Hex("#39c5bc")
		t.AccentPressed = ui.Hex("#229991")
		t.AccentText = ui.Hex("#071615")
		t.Success = ui.Hex("#34c77b")
		t.Warning = ui.Hex("#e5a93c")
		t.Danger = ui.Hex("#e86363")
	} else {
		t = ui.LightTheme()
		t.Background = ui.Hex("#f4f7f8")
		t.Surface = ui.Hex("#ffffff")
		t.SurfaceHover = ui.Hex("#edf3f4")
		t.SurfacePressed = ui.Hex("#e1ebed")
		t.Border = ui.Hex("#d5e1e4")
		t.Text = ui.Hex("#142226")
		t.TextMuted = ui.Hex("#586e75")
		t.Accent = ui.Hex("#087f78")
		t.AccentHover = ui.Hex("#0a6d67")
		t.AccentPressed = ui.Hex("#065853")
		t.AccentText = ui.Hex("#ffffff")
		t.Success = ui.Hex("#177e4e")
		t.Warning = ui.Hex("#b57308")
		t.Danger = ui.Hex("#c53939")
	}
	t.Radius = 8
	t.Spacing = 4
	return t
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
