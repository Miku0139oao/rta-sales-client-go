package nativeui

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/Miku0139oao/rta-sales-client-go/desktop"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func (s *State) renderSettingsPage(c *ui.Context, p *palette) {
	ui.Scroll(c).Fill().Padding(24, 28, 32, 28).Children(func() {
		ui.Column(c).MaxWidth(900).FillWidth().Gap(18).Children(func() {
			if s.settingsErr != "" {
				noticeBannerTone(c, p, p.bad, iconAlert, s.settingsErr)
			}
			if s.settingsMsg != "" {
				noticeBannerTone(c, p, p.good, iconCheck, s.settingsMsg)
			}

			// Appearance & language card
			surfaceCard(c, p).FillWidth().Padding(20, 24, 20, 24).Gap(16).Children(func() {
				cardHeader(c, p, s.tr("外觀與語言", "Appearance & Language"), "", nil)
				ui.Box(c).FillWidth().Height(1).Background(p.line)

				formRow(c, p, s.tr("主題", "Theme"), 148, func() {
					themeIdx := 0
					switch s.settings.Theme {
					case "light":
						themeIdx = 1
					case "dark":
						themeIdx = 2
					}
					if segmentedControl(c, p, "set-theme", s.tr("主題", "Theme"), &themeIdx,
						[]string{s.tr("跟隨系統", "System"), s.tr("淺色", "Light"), s.tr("深色", "Dark")}, 92) {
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

				formRow(c, p, s.tr("語言", "Language"), 148, func() {
					langIdx := 0
					if s.settings.Locale == "en" {
						langIdx = 1
					}
					if segmentedControl(c, p, "set-lang", s.tr("語言", "Language"), &langIdx,
						[]string{"繁體中文", "English"}, 100) {
						if langIdx == 1 {
							s.settings.Locale = "en"
						} else {
							s.settings.Locale = "zh-TW"
						}
						s.persistSettings()
					}
				})
			})

			// Query performance & mapping card
			surfaceCard(c, p).FillWidth().Padding(20, 24, 20, 24).Gap(14).Children(func() {
				cardHeader(c, p, s.tr("查詢與對應檔", "Query & Mapping"), "", nil)
				ui.Box(c).FillWidth().Height(1).Background(p.line)

				formRow(c, p, s.tr("單次最大工作數", "Max jobs per run"), 148, func() {
					ui.TextInput(c.Key("set-maxjobs"), &s.settingsMaxJobsText).Width(140)
				})
				formRow(c, p, s.tr("查詢並發數", "Query concurrency"), 148, func() {
					ui.TextInput(c.Key("set-conc"), &s.settingsConcurrencyText).Width(140)
				})
				formRow(c, p, s.tr("本機對應檔", "Local mapping"), 148, func() {
					ui.TextInput(c.Key("set-map"), &s.settingsMappingPath).Grow(1).Placeholder("JSON / CSV")
					if softButton(c, p, s.tr("選擇檔案", "Browse"), iconFolder, false).Clicked() {
						s.pickMappingFile()
					}
				})
				ui.Row(c).Justify(ui.End).FillWidth().Margin(4, 0, 0, 0).Children(func() {
					if primaryButton(c, p, s.tr("儲存設定", "Save settings"), iconCheck, false).Clicked() {
						s.saveGeneralSettings()
					}
				})
			})

			// MCP Server card
			mcpRunning, mcpListen, mcpErr := s.mcpHTTPStatus()
			surfaceCard(c, p).FillWidth().Padding(20, 24, 20, 24).Gap(14).Children(func() {
				cardHeader(c, p,
					s.tr("MCP 伺服器（Model Context Protocol）", "MCP Server (Model Context Protocol)"),
					"",
					func() {
						if s.mcpSrv != nil {
							if mcpRunning {
								statusPill(c, p.good, s.tr("執行中", "Running"))
							} else {
								statusPill(c, tone{p.field, p.muted, p.muted}, s.tr("已停止", "Stopped"))
							}
						}
					},
				)
				ui.Text(c, s.tr("可透過 stdio（執行檔加 --mcp 參數或 rta-mcp）或 Streamable HTTP 連線至 AI 代理；HTTP 模式內建 OAuth 2.1 授權（ChatGPT 連接器、Claude 連接器、Microsoft Copilot Studio／GitHub Copilot、VS Code、Cursor 等標準 MCP 用戶端皆可連線）。", "Connect AI agents via stdio (--mcp flag or rta-mcp binary) or Streamable HTTP. The HTTP endpoint includes OAuth 2.1 authorization so standard remote MCP clients (ChatGPT connectors, Claude connectors, Microsoft Copilot Studio / GitHub Copilot, VS Code, Cursor) can connect.")).FontSize(13).TextColor(p.muted)
				codeStrip(c, p, "stdio: rta-mcp --transport stdio   |   rta-native --mcp")

				if s.mcpSrv != nil {
					ui.Box(c).FillWidth().Height(1).Background(p.line)

					formRow(c, p, s.tr("HTTP 位址", "HTTP Address"), 148, func() {
						ui.TextInput(c.Key("set-mcp-addr"), &s.settingsMCPAddr).Width(210).Disabled(mcpRunning)
						ui.Spacer(c)
						if mcpRunning {
							if dangerButton(c, p, s.tr("停止", "Stop"), iconStop, false).Clicked() {
								s.StopMCPHTTP()
							}
						} else {
							if primaryButton(c, p, s.tr("啟動 HTTP MCP", "Start HTTP MCP"), iconPlay, false).Clicked() {
								s.settings.MCPHTTPAddr = strings.TrimSpace(s.settingsMCPAddr)
								s.settings.MCPPublicURL = strings.TrimSpace(s.settingsMCPPublicURL)
								s.persistSettings()
								s.StartMCPHTTP(s.settings.MCPHTTPAddr)
							}
						}
					})
					formRow(c, p, s.tr("對外 URL（選填）", "Public URL (optional)"), 148, func() {
						ui.TextInput(c.Key("set-mcp-public-url"), &s.settingsMCPPublicURL).Placeholder("https://rta.example.com（HTTPS 反向代理／通道用，留空依請求推導）").Grow(1).Disabled(mcpRunning)
					})
					formRow(c, p, s.tr("Bearer Token", "Bearer Token"), 148, func() {
						ui.TextInput(c.Key("set-mcp-token"), &s.settingsMCPToken).Password().Placeholder(s.tr("選填（留空不驗證，僅建議本機使用）", "Optional (blank = no auth, loopback only)")).Grow(1).Disabled(mcpRunning)
					})
					if ui.Checkbox(c, &s.settings.MCPAutoStart, s.tr("啟動程式時自動開啟 HTTP MCP（上方開關亦可隨時切換）", "Auto-start HTTP MCP on launch (also toggleable from the header bar)")).Changed() {
						s.persistSettings()
					}
					if mcpRunning {
						ui.Column(c).FillWidth().Padding(12, 14, 12, 14).Radius(10).Background(p.codeBg).Border(1, p.line).Gap(4).Children(func() {
							ui.Text(c, fmt.Sprintf("Endpoint: http://%s/mcp", mcpListen)).FontSize(12.5).FontWeight(500).TextColor(p.ink)
							ui.Text(c, s.tr("OAuth 探索：/.well-known/oauth-protected-resource/mcp（外部 AI 服務請透過 HTTPS 反向代理或通道連線）", "OAuth discovery: /.well-known/oauth-protected-resource/mcp (expose via an HTTPS reverse proxy or tunnel for remote AI services)")).FontSize(12.5).TextColor(p.muted)
						})
					}
					if mcpErr != "" {
						noticeBannerTone(c, p, p.bad, iconAlert, mcpErr)
					}
				}
			})

			// Data location & clear card
			surfaceCard(c, p).FillWidth().Padding(20, 24, 20, 24).Gap(14).Children(func() {
				cardHeader(c, p, s.tr("本機資料", "Local Data"), "", func() {
					if s.updateStatus != nil && s.updateStatus.CurrentVersion != "" {
						countPill(c, p, fmt.Sprintf("v%s", strings.TrimPrefix(s.updateStatus.CurrentVersion, "v")), false)
					}
				})
				ui.Box(c).FillWidth().Height(1).Background(p.line)
				codeStrip(c, p, fmt.Sprintf("%s %s", s.tr("資料夾：", "Folder:"), desktop.DataRoot(s.app)))
				ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
					if softButton(c, p, s.tr("開啟資料夾", "Open folder"), iconFolder, false).Clicked() {
						_ = s.app.OpenSavedFolder(desktop.PathRequest{Path: desktop.DataRoot(s.app)})
					}
					ui.Spacer(c)
					if dangerButton(c, p, s.tr("清除本機資料", "Clear local data"), iconTrash, false).Clicked() {
						s.clearConfirmOpen = true
					}
				})
			})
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
	s.settings.MCPPublicURL = strings.TrimSpace(s.settingsMCPPublicURL)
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
