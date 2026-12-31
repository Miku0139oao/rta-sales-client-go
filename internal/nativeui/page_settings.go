package nativeui

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/Miku0139oao/rta-sales-client-go/desktop"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func (s *State) renderSettingsPage(c *ui.Context, theme *ui.Theme) {
	ui.Scroll(c).Fill().Padding(16).Children(func() {
		ui.Column(c).MaxWidth(760).FillWidth().Gap(14).Children(func() {
			ui.Text(c, s.tr("設定", "Settings")).FontSize(18).Bold()

			if s.settingsErr != "" {
				noticeBanner(c, theme, theme.Danger, s.settingsErr)
			}
			if s.settingsMsg != "" {
				noticeBanner(c, theme, theme.Success, s.settingsMsg)
			}

			// Appearance & language
			card(c, theme, func() {
				ui.Text(c, s.tr("外觀與語言", "Appearance & Language")).FontSize(14).Bold()
				ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
					ui.Text(c, s.tr("主題", "Theme")).Width(120)
					themeIdx := 0
					switch s.settings.Theme {
					case "light":
						themeIdx = 1
					case "dark":
						themeIdx = 2
					}
					prev := themeIdx
					ui.Segmented(c, &themeIdx, s.tr("跟隨系統", "System"), s.tr("淺色", "Light"), s.tr("深色", "Dark"))
					if themeIdx != prev {
						switch themeIdx {
						case 1:
							s.settings.Theme = "light"
						case 2:
							s.settings.Theme = "dark"
						default:
							s.settings.Theme = "system"
						}
						s.persistSettings()
					}
				})
				ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
					ui.Text(c, s.tr("語言", "Language")).Width(120)
					langIdx := 0
					if s.settings.Locale == "en" {
						langIdx = 1
					}
					prev := langIdx
					ui.Segmented(c, &langIdx, "繁體中文", "English")
					if langIdx != prev {
						if langIdx == 1 {
							s.settings.Locale = "en"
						} else {
							s.settings.Locale = "zh-TW"
						}
						s.persistSettings()
					}
				})
			}).FillWidth()

			// Query performance & mapping
			card(c, theme, func() {
				ui.Text(c, s.tr("查詢與對應檔", "Query & Mapping")).FontSize(14).Bold()
				ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
					ui.Text(c, s.tr("單次最大工作數", "Max jobs per run")).Width(140)
					ui.TextInput(c.Key("set-maxjobs"), &s.settingsMaxJobsText).Width(120)
				})
				ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
					ui.Text(c, s.tr("查詢並發數", "Query concurrency")).Width(140)
					ui.TextInput(c.Key("set-conc"), &s.settingsConcurrencyText).Width(120)
				})
				ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
					ui.Text(c, s.tr("本機對應檔", "Local mapping")).Width(140)
					ui.TextInput(c.Key("set-map"), &s.settingsMappingPath).Grow(1).Placeholder("JSON / CSV")
					if ui.Button(c, s.tr("選擇檔案", "Browse")).Clicked() {
						s.pickMappingFile()
					}
				})
				ui.Row(c).Justify(ui.End).FillWidth().Children(func() {
					if ui.PrimaryButton(c, s.tr("儲存設定", "Save settings")).Clicked() {
						s.saveGeneralSettings()
					}
				})
			}).FillWidth()

			// MCP Server
			card(c, theme, func() {
				ui.Text(c, s.tr("MCP 伺服器（Model Context Protocol）", "MCP Server (Model Context Protocol)")).FontSize(14).Bold()
				ui.Text(c, s.tr("可透過 stdio（執行檔加 --mcp 參數或 rta-mcp）或本地 Streamable HTTP 連線至 AI 代理。", "Connect AI agents via stdio (--mcp flag or rta-mcp binary) or local Streamable HTTP.")).FontSize(12).TextColor(theme.TextMuted)
				ui.Text(c, "stdio: rta-mcp --transport stdio   |   rta-native --mcp").FontSize(12).TextColor(theme.Accent)

				mcpRunning, mcpListen, mcpErr := s.mcpHTTPStatus()
				if s.mcpSrv != nil {
					ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
						ui.Text(c, s.tr("HTTP 位址", "HTTP Address")).Width(120)
						ui.TextInput(c.Key("set-mcp-addr"), &s.settingsMCPAddr).Width(200).Disabled(mcpRunning)
						if mcpRunning {
							ui.Badge(c, s.tr("執行中", "Running")).TextColor(theme.Success)
							if ui.Button(c, s.tr("停止", "Stop")).Clicked() {
								s.StopMCPHTTP()
							}
						} else {
							if ui.PrimaryButton(c, s.tr("啟動 HTTP MCP", "Start HTTP MCP")).Clicked() {
								s.settings.MCPHTTPAddr = strings.TrimSpace(s.settingsMCPAddr)
								s.persistSettings()
								s.StartMCPHTTP(s.settings.MCPHTTPAddr)
							}
						}
					})
					ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
						ui.Text(c, s.tr("Bearer Token", "Bearer Token")).Width(120)
						ui.TextInput(c.Key("set-mcp-token"), &s.settingsMCPToken).Password().Placeholder(s.tr("選填（留空不驗證，僅建議本機使用）", "Optional (blank = no auth, loopback only)")).Grow(1).Disabled(mcpRunning)
					})
					if ui.Checkbox(c, &s.settings.MCPAutoStart, s.tr("啟動程式時自動開啟 HTTP MCP（上方開關亦可隨時切換）", "Auto-start HTTP MCP on launch (also toggleable from the header bar)")).Changed() {
						s.persistSettings()
					}
					if mcpRunning {
						ui.Text(c, fmt.Sprintf("Endpoint: http://%s/mcp", mcpListen)).FontSize(12).TextColor(theme.TextMuted)
					}
					if mcpErr != "" {
						noticeBanner(c, theme, theme.Danger, mcpErr)
					}
				}
			}).FillWidth()

			// Data location & clear
			card(c, theme, func() {
				ui.Text(c, s.tr("本機資料", "Local Data")).FontSize(14).Bold()
				ui.Text(c, fmt.Sprintf("%s %s", s.tr("資料夾：", "Folder:"), desktop.DataRoot(s.app))).FontSize(12).TextColor(theme.TextMuted)
				if s.updateStatus != nil {
					ui.Text(c, fmt.Sprintf("%s %s", s.tr("版本：", "Version:"), s.updateStatus.CurrentVersion)).FontSize(12).TextColor(theme.TextMuted)
				}
				ui.Row(c).Gap(8).Children(func() {
					if ui.Button(c, s.tr("開啟資料夾", "Open folder")).Clicked() {
						_ = s.app.OpenSavedFolder(desktop.PathRequest{Path: desktop.DataRoot(s.app)})
					}
					if ui.Button(c, s.tr("清除本機資料", "Clear local data")).TextColor(theme.Danger).Clicked() {
						s.clearConfirmOpen = true
					}
				})
			}).FillWidth()
		})
	})
}

func (s *State) renderClearDataDialog(c *ui.Context) {
	if !s.clearConfirmOpen {
		return
	}
	btn := ui.AlertDialog(c, &s.clearConfirmOpen,
		s.tr("清除所有本機資料？", "Clear all local data?"),
		s.tr("這會移除所有帳號、憑證、登入狀態、報表快取與歷史紀錄。已匯出檔案不受影響。", "This removes all accounts, credentials, login state, report cache, and history. Exported files remain."),
		s.tr("取消", "Cancel"),
		s.tr("確認清除", "Clear all"),
	)
	if btn == 1 {
		s.clearAllLocalData()
	}
}

func (s *State) pickMappingFile() {
	s.runAsync(func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:  s.win,
			Title:   s.tr("選擇門店對應檔", "Choose store mapping file"),
			Filters: []mygo.FileFilter{{Name: "Mapping (JSON/CSV)", Extensions: []string{"json", "csv"}}},
		})
		if err != nil || len(paths) == 0 || paths[0] == "" {
			return
		}
		path := paths[0]
		s.update(func() {
			s.settingsMappingPath = path
		})
	})
}

func (s *State) saveGeneralSettings() {
	maxJobs, err1 := strconv.Atoi(strings.TrimSpace(s.settingsMaxJobsText))
	conc, err2 := strconv.Atoi(strings.TrimSpace(s.settingsConcurrencyText))
	if err1 != nil || maxJobs < 1 || maxJobs > 100000 {
		s.settingsErr = s.tr("最大工作數必須為 1 ~ 100000 的整數", "Max jobs must be between 1 and 100000")
		return
	}
	if err2 != nil || conc < 1 || conc > 512 {
		s.settingsErr = s.tr("並發數必須為 1 ~ 512 的整數", "Concurrency must be between 1 and 512")
		return
	}
	s.settings.MaxJobs = maxJobs
	s.settings.Concurrency = conc
	s.settings.MappingPath = strings.TrimSpace(s.settingsMappingPath)
	s.settings.MCPHTTPAddr = strings.TrimSpace(s.settingsMCPAddr)
	s.persistSettings()
	if s.settingsErr == "" {
		s.settingsMsg = s.tr("設定已儲存", "Settings saved")
		s.toast(s.tr("設定已儲存", "Settings saved"))
	}
}

func (s *State) clearAllLocalData() {
	s.runAsync(func() {
		err := s.app.ClearLocalData()
		s.update(func() {
			if err != nil {
				s.settingsErr = err.Error()
				return
			}
			s.profiles = nil
			s.analysisResult = nil
			s.analysisMemo = nil
			s.analysisHistory = nil
			s.manGroups = nil
			s.settingsMsg = s.tr("已清除本機資料", "Local data cleared")
			s.toast(s.tr("已清除本機資料", "Local data cleared"))
		})
	})
}
