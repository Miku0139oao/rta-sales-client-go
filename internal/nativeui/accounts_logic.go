package nativeui

import (
	"sort"
	"strings"

	"github.com/Miku0139oao/rta-sales-client-go/desktop"
)

type profileTestState struct {
	Status     string // "untested", "testing", "success", "failed"
	Message    string
	StoreCount int
}

type accountFormErrors struct {
	DisplayName string
	Account     string
	Password    string
}

func (e accountFormErrors) HasAny() bool {
	return e.DisplayName != "" || e.Account != "" || e.Password != ""
}

// validateAccountForm matches Wails AccountsPage.svelte validate() plus the
// backend 80-rune displayName limit.
func validateAccountForm(locale string, editing *desktop.Profile, displayName, account, password string) accountFormErrors {
	en := locale == "en"
	pick := func(zh, eng string) string {
		if en {
			return eng
		}
		return zh
	}
	required := pick("此欄位為必填", "This field is required")

	var errs accountFormErrors
	trimmedName := strings.TrimSpace(displayName)
	if trimmedName == "" {
		errs.DisplayName = required
	} else if len([]rune(trimmedName)) > 80 {
		errs.DisplayName = pick("顯示名稱不可超過 80 個字元", "Display name must not exceed 80 characters")
	}

	trimmedAccount := strings.TrimSpace(account)
	if editing == nil {
		if trimmedAccount == "" {
			errs.Account = required
		}
		if password == "" {
			errs.Password = required
		}
	} else if !editing.HasCredentials && (trimmedAccount != "" || password != "") {
		if trimmedAccount == "" {
			errs.Account = required
		}
		if password == "" {
			errs.Password = required
		}
	}
	return errs
}

func accountCredentialsChanged(editing *desktop.Profile, account, password string) bool {
	return editing == nil || strings.TrimSpace(account) != "" || password != ""
}

func accountActivationLocked(editing *desktop.Profile, account, password string) bool {
	return editing == nil || !editing.HasCredentials || strings.TrimSpace(account) != "" || password != ""
}

func sortProfilesByPriority(profiles []desktop.Profile) []desktop.Profile {
	out := append([]desktop.Profile(nil), profiles...)
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Priority == out[j].Priority {
			return out[i].ID < out[j].ID
		}
		return out[i].Priority < out[j].Priority
	})
	return out
}

func normalizeProfilePriorities(profiles []desktop.Profile) []desktop.Profile {
	out := append([]desktop.Profile(nil), profiles...)
	for i := range out {
		out[i].Priority = i
	}
	return out
}

func profileTestBadge(locale string, st profileTestState, isTesting bool) (kind, label string) {
	en := locale == "en"
	pick := func(zh, eng string) string {
		if en {
			return eng
		}
		return zh
	}
	if isTesting || st.Status == "testing" {
		return "testing", pick("測試中…", "Testing…")
	}
	switch st.Status {
	case "success":
		return "success", pick("連線測試成功", "Connection test succeeded")
	case "failed":
		return "failed", pick("連線測試失敗", "Connection test failed")
	default:
		return "neutral", pick("尚未測試", "Not tested yet")
	}
}

func profileTestButtonLabel(locale string, p desktop.Profile, isTesting bool) string {
	en := locale == "en"
	pick := func(zh, eng string) string {
		if en {
			return eng
		}
		return zh
	}
	if isTesting {
		return pick("測試中…", "Testing…")
	}
	if p.Enabled {
		return pick("測試", "Test")
	}
	return pick("測試並啟用", "Test and enable")
}

func canToggleProfileEnabled(p desktop.Profile, busy bool) bool {
	if busy {
		return false
	}
	return p.HasCredentials || p.Enabled
}
