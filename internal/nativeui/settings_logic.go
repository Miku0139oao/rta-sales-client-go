package nativeui

import (
	"math"
	"strconv"
	"strings"

	"github.com/Miku0139oao/rta-sales-client-go/internal/mcpserver"
)

const (
	defaultMaxJobs            = 2000
	defaultConcurrency        = 160
	defaultSimulateStoreCount = 0
	maxJobsMin                = 1
	maxJobsMax                = 2000
	rankingLimitMin           = 5
	rankingLimitMax           = 100
)

var (
	concurrencyChoices   = []int{8, 16, 32, 48, 64, 80, 128, 160}
	simulateStoreChoices = []int{0, 16}
)

func clampInt(v, minVal, maxVal int) int {
	if v < minVal {
		return minVal
	}
	if v > maxVal {
		return maxVal
	}
	return v
}

func snapToChoices(v int, choices []int) int {
	if len(choices) == 0 {
		return v
	}
	best := choices[0]
	bestDist := math.Abs(float64(best - v))
	for _, c := range choices[1:] {
		d := math.Abs(float64(c - v))
		if d < bestDist {
			best = c
			bestDist = d
		}
	}
	return best
}

func normalizeMaxJobs(v int) int {
	if v <= 0 {
		return defaultMaxJobs
	}
	return clampInt(v, maxJobsMin, maxJobsMax)
}

func normalizeConcurrency(v int) int {
	if v <= 0 {
		return defaultConcurrency
	}
	return snapToChoices(clampInt(v, 1, 160), concurrencyChoices)
}

func normalizeSimulateStoreCount(v int) int {
	if v <= 0 {
		return defaultSimulateStoreCount
	}
	return snapToChoices(clampInt(v, 0, 32), simulateStoreChoices)
}

func validateMaxJobsText(locale, raw string) (int, string) {
	en := locale == "en"
	v, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || v < maxJobsMin || v > maxJobsMax {
		if en {
			return 0, "Maximum query jobs must be an integer between 1 and 2000."
		}
		return 0, "每次最多查詢工作必須為 1 ~ 2000 的整數。"
	}
	return v, ""
}

func validateRankingLimitText(locale, raw string) (int, string) {
	en := locale == "en"
	v, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || v < rankingLimitMin || v > rankingLimitMax {
		if en {
			return 0, "Ranking limit must be an integer between 5 and 100."
		}
		return 0, "排行筆數必須為 5 ~ 100 的整數。"
	}
	return v, ""
}

func validateMappingFile(locale string, useLocal bool, rawPath string) string {
	if !useLocal {
		return ""
	}
	en := locale == "en"
	path := strings.TrimSpace(rawPath)
	if path == "" {
		if en {
			return "Choose a file before enabling local mapping."
		}
		return "啟用本機對照時，請先選擇檔案。"
	}
	lower := strings.ToLower(path)
	if !strings.HasSuffix(lower, ".json") && !strings.HasSuffix(lower, ".csv") {
		if en {
			return "The mapping file must be a .json or .csv file."
		}
		return "對照檔案必須是 .json 或 .csv。"
	}
	return ""
}

func validateMCPPublicURL(locale, raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	if _, err := mcpserver.NormalizeMCPPublicURL(trimmed); err != nil {
		if locale == "en" {
			return "Public URL must be a valid http(s) origin URL without query strings or fragments."
		}
		return "對外 URL 格式不正確，請輸入有效的 http:// 或 https:// 網址（不含查詢參數或片段）。"
	}
	return ""
}

type settingsDraft struct {
	maxJobsText        string
	concurrency        int
	useLocalMapping    bool
	mappingPath        string
	simulateStoreCount int
	rankingLimit       int
	rankingLimitText   string
	mcpAddr            string
	mcpPublicURL       string
	mcpToken           string
}

func computeSettingsDirty(saved Settings, d settingsDraft) bool {
	if strings.TrimSpace(d.maxJobsText) != strconv.Itoa(normalizeMaxJobs(saved.MaxJobs)) {
		return true
	}
	if normalizeConcurrency(d.concurrency) != normalizeConcurrency(saved.Concurrency) {
		return true
	}
	if d.useLocalMapping != saved.UseLocalMapping {
		return true
	}
	if strings.TrimSpace(d.mappingPath) != strings.TrimSpace(saved.MappingPath) {
		return true
	}
	if normalizeSimulateStoreCount(d.simulateStoreCount) != normalizeSimulateStoreCount(saved.SimulateStoreCount) {
		return true
	}
	if strings.TrimSpace(d.rankingLimitText) != strconv.Itoa(normalizeRankingLimit(saved.RankingLimit)) {
		return true
	}
	if normalizeRankingLimit(d.rankingLimit) != normalizeRankingLimit(saved.RankingLimit) {
		return true
	}
	if strings.TrimSpace(d.mcpAddr) != strings.TrimSpace(saved.MCPHTTPAddr) {
		return true
	}
	if strings.TrimSpace(d.mcpPublicURL) != strings.TrimSpace(saved.MCPPublicURL) {
		return true
	}
	if strings.TrimSpace(d.mcpToken) != strings.TrimSpace(saved.MCPBearerToken) {
		return true
	}
	return false
}

// recommendedSettings resets workload, mapping, store simulation, and ranking limit
// to Wails defaults while preserving appearance, language, auto-check, MCP, and relay prefs.
func recommendedSettings(current Settings) Settings {
	next := current
	next.MaxJobs = defaultMaxJobs
	next.Concurrency = defaultConcurrency
	next.UseLocalMapping = false
	next.MappingPath = ""
	next.SimulateStoreCount = defaultSimulateStoreCount
	next.RankingLimit = defaultRankingLimit
	return next
}

func boolPtr(v bool) *bool {
	return &v
}
