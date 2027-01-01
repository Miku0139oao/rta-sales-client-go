package nativeui

import (
	"strings"

	"github.com/Miku0139oao/rta-sales-client-go/desktop"
)

const githubReleasesURL = "https://github.com/Miku0139oao/rta-sales-client-go/releases"

// updateIsExclusive reports whether an update phase locks navigation and other tasks,
// matching desktop/frontend/src/lib/updates.ts.
func updateIsExclusive(phase string) bool {
	switch strings.TrimSpace(phase) {
	case "", "idle", "checking", "current", "available", "error":
		return false
	default:
		return true
	}
}

func updateCancellationClosed(phase string) bool {
	p := strings.TrimSpace(phase)
	return p == "committing" || p == "committed"
}

func updateStageText(locale, phase string) string {
	en := locale == "en"
	pick := func(zh, eng string) string {
		if en {
			return eng
		}
		return zh
	}
	switch strings.TrimSpace(phase) {
	case "preparing":
		return pick("準備更新", "Preparing update")
	case "verifying-current":
		return pick("驗證目前執行檔與暫存", "Verifying current executable and staging")
	case "downloading":
		return pick("下載並驗證簽章更新", "Downloading and verifying the signed update")
	case "starting-helper":
		return pick("驗證更新輔助程式就緒狀態", "Verifying helper readiness")
	case "ready":
		return pick("更新輔助程式已就緒", "Helper ready")
	case "cancelling":
		return pick("取消中；等待安全清理", "Cancelling; waiting for safe cleanup")
	case "committing":
		return pick("確認重啟；無法再取消", "Committing restart; cancellation closed")
	case "committed":
		return pick("關閉程式以更新並重啟", "Closing for update and restart")
	case "blocked":
		return pick("請保持程式開啟並重試取消", "Keep this app open; retry cancellation")
	default:
		return ""
	}
}

// updateFailureText mirrors updates.ts recovery guidance for unsafe_owner and unsafe_permissions.
func updateFailureText(locale string, status *desktop.UpdateStatus, raw string) string {
	code := ""
	path := ""
	if status != nil {
		code = status.ErrorCode
		path = status.ErrorPath
	}
	lower := strings.ToLower(raw)
	owner := code == "unsafe_owner" || strings.Contains(lower, "unsafe update path owner")
	permissions := code == "unsafe_permissions" ||
		strings.Contains(lower, "unsafe update path permissions") ||
		strings.Contains(lower, "restrictive dacl") ||
		strings.Contains(lower, "launch-boundary ace")
	if !owner && !permissions {
		return strings.TrimSpace(raw)
	}
	en := locale == "en"
	var reason string
	if en {
		if owner {
			reason = "The update path has an untrusted owner."
		} else {
			reason = "The update path permissions allow unsafe changes."
		}
	} else {
		if owner {
			reason = "更新路徑的擁有者不符合安全要求。"
		} else {
			reason = "更新路徑的權限允許不安全的變更。"
		}
	}
	location := ""
	if strings.TrimSpace(path) != "" {
		if en {
			location = " Affected path: " + path
		} else {
			location = " 問題路徑：" + path
		}
	}
	recovery := " 請關閉程式，下載正式版本手動更新。若要使用自動更新，請將程式放在 Windows 個人使用者目錄下的私人資料夾，再重新檢查；上層資料夾也必須通過驗證。"
	if en {
		recovery = " Close the app and download the official release for a manual update. For automatic updates, use a private folder under your Windows user profile and check again; parent folders must also pass validation."
	}
	return reason + location + recovery
}

func shouldAutoCheckUpdates(settings Settings, status *desktop.UpdateStatus) bool {
	if !settings.autoCheckUpdatesEnabled() {
		return false
	}
	if status != nil && updateIsExclusive(status.Phase) {
		return false
	}
	return true
}
