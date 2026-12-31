package nativeui

import (
	"fmt"

	"github.com/egoist/mygo/ui"
)

// View renders the complete MyGo native desktop UI.
func (s *State) View(c *ui.Context) {
	theme := buildTheme(s.settings.Theme, s.systemDark())
	c.SetTheme(theme)

	if s.toastPending != "" {
		c.Toast(s.toastPending)
		s.toastPending = ""
	}

	root := ui.Column(c).Fill().Background(theme.Background)
	if files := root.DroppedFiles(); len(files) > 0 {
		s.HandleDroppedFiles(files)
	}

	root.Children(func() {
		s.renderHeader(c, theme)
		ui.Divider(c)
		ui.Row(c).Grow(1).FillWidth().Children(func() {
			s.renderSidebar(c, theme)
			ui.Divider(c)
			ui.Column(c).Grow(1).FillHeight().Background(theme.Background).Children(func() {
				switch s.activePage {
				case pageAnalysis:
					s.renderAnalysisPage(c, theme)
				case pageExcel:
					s.renderExcelPage(c, theme)
				case pageAccounts:
					s.renderAccountsPage(c, theme)
				case pageItemCodes:
					s.renderItemCodesPage(c, theme)
				case pageRelay:
					s.renderRelayPage(c, theme)
				case pageSettings:
					s.renderSettingsPage(c, theme)
				default:
					s.renderAnalysisPage(c, theme)
				}
			})
		})
	})

	s.renderStorePickerModal(c, theme)
	s.renderAccountModal(c, theme)
	s.renderAccountDeleteDialog(c)
	s.renderClearDataDialog(c)
	s.renderManDeleteDialog(c)
}

func (s *State) renderHeader(c *ui.Context, theme *ui.Theme) {
	mcpRunning, mcpListen, _ := s.mcpHTTPStatus()
	ui.Row(c).FillWidth().Height(52).PaddingX(16).Gap(12).AlignItems(ui.Center).Background(theme.Surface).Children(func() {
		ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, iconAnalysis).Width(20).Height(20).TextColor(theme.Accent)
			ui.Text(c, s.tr("RTA 銷售分析", "RTA Sales Analyzer")).FontSize(16).Bold().TextColor(theme.Text)
			ui.Badge(c, "MyGo Native").TextColor(theme.Accent)
		})
		ui.Spacer(c)
		if s.analysisBusy || s.excelBusy {
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Spinner(c)
				ui.Text(c, s.tr("查詢執行中…", "Query running…")).FontSize(12).TextColor(theme.TextMuted)
			})
		}
		if s.relayClientApplied != "" {
			ui.Badge(c, s.tr("Relay 連線中", "Via Relay")).TextColor(theme.Accent)
		}
		if relayRunning, relayListen, _, _ := s.relayStatus(); relayRunning {
			ui.Badge(c, fmt.Sprintf("Relay %s", relayListen)).TextColor(theme.Success)
		}
		if s.mcpSrv != nil {
			mcpOn := mcpRunning
			label := "MCP"
			if mcpRunning {
				label = fmt.Sprintf("MCP %s", mcpListen)
			}
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Text(c, label).FontSize(12).TextColor(theme.TextMuted)
				if ui.Switch(c.Key("header-mcp-switch"), &mcpOn).Changed() {
					if mcpOn {
						s.StartMCPHTTP(s.settings.MCPHTTPAddr)
					} else {
						s.StopMCPHTTP()
					}
				}
			})
		}
		langLabel := "EN"
		if s.settings.Locale == "en" {
			langLabel = "繁中"
		}
		if ui.Button(c, langLabel).Clicked() {
			if s.settings.Locale == "en" {
				s.settings.Locale = "zh-TW"
			} else {
				s.settings.Locale = "en"
			}
			s.persistSettings()
		}
		themeLabel := s.tr("深色", "Dark")
		if theme.Dark {
			themeLabel = s.tr("淺色", "Light")
		}
		if ui.Button(c, themeLabel).Clicked() {
			if theme.Dark {
				s.settings.Theme = "light"
			} else {
				s.settings.Theme = "dark"
			}
			s.persistSettings()
		}
	})
}

func (s *State) renderSidebar(c *ui.Context, theme *ui.Theme) {
	selected := s.activePage
	ui.Column(c).Width(210).FillHeight().Background(theme.Surface).Padding(8).Children(func() {
		ui.Sidebar(c, &selected, func() {
			ui.SidebarSection(c, s.tr("功能", "Workspace"), nil, func() {
				ui.SidebarItem(c, pageAnalysis, iconAnalysis, s.tr("銷售分析", "Sales Analysis"))
				ui.SidebarItem(c, pageExcel, iconExcel, s.tr("Excel 填表", "Excel Fill"))
				ui.SidebarItem(c, pageAccounts, iconAccounts, s.tr("帳號管理", "Accounts")).Children(func() {
					if len(s.profiles) > 0 {
						ui.Badge(c, fmt.Sprint(len(s.profiles)))
					}
				})
				ui.SidebarItem(c, pageItemCodes, iconItemCode, s.tr("貨號群組", "Item Codes")).Children(func() {
					if len(s.manGroups) > 0 {
						ui.Badge(c, fmt.Sprint(len(s.manGroups)))
					}
				})
				ui.SidebarItem(c, pageRelay, iconRelay, "Relay").Children(func() {
					if running, _, _, _ := s.relayStatus(); running {
						ui.Badge(c, "ON").TextColor(theme.Success)
					}
				})
				ui.SidebarItem(c, pageSettings, iconSettings, s.tr("設定", "Settings"))
			})
		}).Grow(1)
		ui.Spacer(c)
		ui.Text(c, s.tr("無 WebView2 依賴", "Zero WebView2")).FontSize(11).TextColor(theme.TextMuted).Padding(8)
	})
	if selected != s.activePage && selected != "" {
		s.activePage = selected
		if selected == pageAnalysis && len(s.analysisHistory) == 0 {
			s.refreshHistory()
		}
	}
}

func card(c *ui.Context, theme *ui.Theme, fn func()) ui.Element {
	return ui.Column(c).
		Background(theme.Surface).
		Border(1, theme.Border).
		Radius(theme.Radius).
		Padding(14).
		Gap(8).
		Children(fn)
}

func kpiCard(c *ui.Context, theme *ui.Theme, label, value, sub string) ui.Element {
	return ui.Column(c).
		Grow(1).
		MinWidth(150).
		Background(theme.Surface).
		Border(1, theme.Border).
		Radius(theme.Radius).
		Padding(12).
		Gap(4).
		Children(func() {
			ui.Text(c, label).FontSize(12).TextColor(theme.TextMuted)
			ui.Text(c, value).FontSize(22).Bold().TextColor(theme.Text)
			if sub != "" {
				ui.Text(c, sub).FontSize(12).TextColor(theme.TextMuted)
			}
		})
}

func noticeBanner(c *ui.Context, theme *ui.Theme, color ui.Color, text string) {
	ui.Row(c).
		FillWidth().
		Padding(10).
		Radius(theme.Radius).
		Border(1, color).
		Background(color.Alpha(0.10)).
		Children(func() {
			ui.Text(c, text).TextColor(theme.Text).FontSize(13)
		})
}
