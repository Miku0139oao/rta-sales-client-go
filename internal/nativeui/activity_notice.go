package nativeui

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
)

type activitySnapshot struct {
	Phase   string
	Scope   string
	Error   string
	Current int
	Total   int
	Source  string // "analysis", "excel", "account-test", "export"
}

func activityPhaseLabel(locale, phase string) string {
	en := locale == "en"
	pick := func(zh, eng string) string {
		if en {
			return eng
		}
		return zh
	}
	switch strings.ToLower(strings.TrimSpace(phase)) {
	case "authorizing", "login":
		return pick("登入並載入門店", "Signing in and loading stores")
	case "current":
		return pick("查詢本期銷售", "Querying current sales")
	case "comparison":
		return pick("補齊比較期間", "Loading comparison periods")
	case "trend":
		return pick("補齊交易趨勢", "Loading transaction trends")
	case "export":
		return pick("產生報表", "Generating reports")
	case "workflow":
		return pick("執行報表流程", "Running report workflow")
	case "scan":
		return pick("掃描活頁簿", "Scanning workbook")
	case "stores":
		return pick("解析門市", "Resolving stores")
	case "query":
		return pick("查詢 Excel 資料", "Querying Excel data")
	case "preview":
		return pick("建立預覽", "Building preview")
	case "saving":
		return pick("正在寫入檔案", "Writing file")
	case "error":
		return pick("需要處理", "Action required")
	default:
		return pick("查詢進行中", "Query in progress")
	}
}

func (s *State) currentActivity() (activitySnapshot, bool) {
	if s.exportBusy {
		scope := s.exportLabel
		if scope == "" {
			scope = s.tr("銷售分析報表", "Sales analysis report")
		}
		return activitySnapshot{
			Phase:  "export",
			Scope:  scope,
			Source: "export",
		}, true
	}
	if s.analysisBusy || (s.analysisResult != nil && s.analysisResult.Pending) {
		phase := s.analysisPhase
		if phase == "" {
			if s.analysisResult != nil && s.analysisResult.Pending {
				phase = "comparison"
			} else {
				phase = "current"
			}
		}
		scope := s.analysisScope
		if scope == "" {
			scope = s.analysisProgressText
		}
		return activitySnapshot{
			Phase:   phase,
			Scope:   scope,
			Current: s.analysisCurrent,
			Total:   s.analysisTotal,
			Source:  "analysis",
		}, true
	}
	if s.excelScanning || s.excelAnalyzing || s.excelRetrying || s.excelSaving {
		phase := "workflow"
		switch {
		case s.excelScanning:
			phase = "scan"
		case s.excelSaving:
			phase = "saving"
		case s.excelProgressEv != nil && s.excelProgressEv.Stage != "":
			phase = s.excelProgressEv.Stage
		default:
			phase = "query"
		}
		cur, total := 0, 0
		if s.excelProgressEv != nil {
			cur = s.excelProgressEv.Current
			total = s.excelProgressEv.Total
		}
		scope := s.excelProgressText
		if scope == "" {
			scope = s.excelPath
		}
		return activitySnapshot{
			Phase:   phase,
			Scope:   scope,
			Current: cur,
			Total:   total,
			Source:  "excel",
		}, true
	}
	if s.accountTestingID != "" {
		name := s.accountTestingID
		for _, prof := range s.profiles {
			if prof.ID == s.accountTestingID {
				name = prof.DisplayName
				break
			}
		}
		return activitySnapshot{
			Phase:  "authorizing",
			Scope:  name,
			Source: "account-test",
		}, true
	}
	if strings.TrimSpace(s.activityError) != "" {
		return activitySnapshot{
			Phase:  "error",
			Error:  s.activityError,
			Source: s.activityErrorSource,
		}, true
	}
	return activitySnapshot{}, false
}

func (s *State) openActivityTarget(source string) {
	switch source {
	case "excel":
		s.navigateTo(pageExcel)
	case "account-test":
		s.navigateTo(pageAccounts)
	default:
		s.navigateTo(pageAnalysis)
	}
}

func (s *State) cancelActivity(source string) {
	switch source {
	case "analysis":
		s.cancelSalesAnalysis()
	case "excel":
		s.cancelExcel()
	case "account-test":
		s.cancelAccountTest()
	}
}

func (s *State) canCancelActivity(act activitySnapshot) bool {
	if act.Error != "" || act.Phase == "export" || act.Phase == "saving" || act.Phase == "scan" {
		return false
	}
	switch act.Source {
	case "analysis":
		return !s.analysisCancelling && s.analysisOpID != ""
	case "excel":
		return (s.excelAnalyzing || s.excelRetrying) && !s.excelCancelling && s.excelOpID != ""
	case "account-test":
		return s.accountTestingID != "" && !s.accountCancellingTest && s.accountTestOpID != ""
	default:
		return false
	}
}

// renderActivityNotice renders a sticky global activity notice bar at the top of
// the main content area across all pages (matching Wails AnalysisActivityNotice).
func (s *State) renderActivityNotice(c *ui.Context, p *palette) {
	act, visible := s.currentActivity()
	if !visible {
		return
	}
	bg := p.info.background
	border := p.info.dot.Alpha(0.28)
	ink := p.info.ink
	if act.Error != "" {
		bg = p.bad.background
		border = p.bad.dot.Alpha(0.32)
		ink = p.bad.ink
	}

	ui.Row(c.Key("global-activity-notice")).
		FillWidth().
		Padding(9, 24, 9, 24).
		Gap(12).
		AlignItems(ui.Center).
		Background(bg).
		BorderWidth(0, 0, 1, 0).
		BorderColor(border).
		Shrink(0).
		Wrap().
		Children(func() {
			if act.Error != "" {
				ui.Icon(c, iconAlert).Size(16, 16).TextColor(ink).Shrink(0)
			} else {
				ui.Spinner(c)
			}

			ui.Column(c).Grow(1).MinWidth(160).Gap(1).Children(func() {
				ui.Text(c, activityPhaseLabel(s.settings.Locale, act.Phase)).
					FontSize(13).Bold().TextColor(ink).SingleLine()
				if act.Error != "" {
					ui.Text(c, act.Error).FontSize(12.5).TextColor(ink).SingleLine()
				} else if act.Scope != "" {
					ui.Text(c, act.Scope).FontSize(12.5).TextColor(p.body).SingleLine()
				}
			})

			if act.Total > 0 {
				ui.Text(c, fmt.Sprintf("%d / %d", act.Current, act.Total)).
					FontSize(12.5).FontWeight(600).TextColor(ink).NoWrap()
				ratio := float64(act.Current) / float64(act.Total)
				if ratio < 0 {
					ratio = 0
				}
				if ratio > 1 {
					ratio = 1
				}
				ui.Progress(c, ratio).Width(110)
			}

			if softButton(c.Key("act-view"), p, s.tr("查看任務", "View task"), nil, false).Height(30).PaddingX(12).Clicked() {
				s.openActivityTarget(act.Source)
			}
			if s.canCancelActivity(act) {
				if dangerButton(c.Key("act-cancel"), p, s.tr("取消", "Cancel"), iconStop, false).Height(30).PaddingX(12).Clicked() {
					s.cancelActivity(act.Source)
				}
			}
			if act.Error != "" {
				if ghostButton(c.Key("act-dismiss"), p, s.tr("關閉", "Dismiss"), nil, false).Height(30).PaddingX(10).Clicked() {
					s.activityError = ""
					s.activityErrorSource = ""
				}
			}
		})
}
