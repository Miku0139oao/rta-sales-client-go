package nativeui

import (
	"fmt"
	"strings"

	"github.com/Miku0139oao/rta-sales-client-go/desktop"
	"github.com/Miku0139oao/rta-sales-client-go/internal/analysiscore"
	"github.com/Miku0139oao/rta-sales-client-go/internal/reportexport"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

const (
	settingsTabGeneral  = 0
	settingsTabMCP      = 1
	settingsTabAdvanced = 2
)

func (s *State) renderSettingsPage(c *ui.Context, p *palette) {
	dirty := s.isSettingsDirty()
	tabNames := []string{
		s.tr("一般", "General"),
		s.tr("AI 助理", "AI assistant"),
		s.tr("進階", "Advanced"),
	}

	ui.Scroll(c).Fill().Padding(18, 28, 28, 28).Children(func() {
		ui.Column(c).FillWidth().AlignItems(ui.Center).Children(func() {
			ui.Column(c).MaxWidth(960).FillWidth().Gap(12).Children(func() {
				// Clean horizontal sub-tabs so Settings is scannable, not one endless column.
				underlineTabsWidth(c, p, "settings-tabs", s.tr("設定分頁", "Settings sections"), &s.settingsTab, tabNames, 132)

				if dirty {
					ui.Row(c).FillWidth().Padding(9, 14, 9, 12).Gap(10).Radius(10).AlignItems(ui.Center).
						Background(p.warn.background).Border(1, p.warn.dot.Alpha(0.24)).Children(func() {
						ui.Icon(c, iconWarning).Size(15, 15).TextColor(p.warn.ink).Shrink(0)
						ui.Text(c, s.tr("有尚未儲存的變更", "You have unsaved changes")).FontSize(13).TextColor(p.warn.ink).Grow(1).MinWidth(0)
						if softButton(c.Key("set-dirty-save"), p, s.tr("儲存設定", "Save settings"), iconCheck, false).Height(28).PaddingX(11).Clicked() {
							s.saveGeneralSettings()
						}
					})
				} else if s.settingsSavedNotice {
					noticeBannerTone(c, p, p.good, iconCheck, s.tr("設定已儲存", "Settings saved"))
				}
				if s.settingsErr != "" {
					noticeBannerTone(c, p, p.bad, iconAlert, s.settingsErr)
				} else if s.settingsMsg != "" && !s.settingsSavedNotice {
					noticeBannerTone(c, p, p.good, iconCheck, s.settingsMsg)
				}

				switch s.settingsTab {
				case settingsTabMCP:
					s.renderSettingsMCPTab(c, p, dirty)
				case settingsTabAdvanced:
					s.renderSettingsAdvancedTab(c, p, dirty)
				default:
					s.renderSettingsGeneralTab(c, p, dirty)
				}
			})
		})
	})
}

func (s *State) renderSettingsGeneralTab(c *ui.Context, p *palette, dirty bool) {
	// Portable updates card
	s.renderUpdateNotice(c, p, true)

	// Appearance & language card (side-by-side at normal widths)
	surfaceCard(c, p).FillWidth().Padding(14, 20, 14, 20).Gap(10).Children(func() {
		sectionHeader(c, p, s.tr("外觀與語言", "Appearance & Language"), "", nil)
		ui.Box(c).FillWidth().Height(1).Background(p.subtleLine)

		ui.Row(c).FillWidth().Gap(24).AlignItems(ui.Center).Wrap().Children(func() {
			ui.Row(c).Gap(10).AlignItems(ui.Center).Shrink(0).Children(func() {
				ui.Text(c, s.tr("主題", "Theme")).FontSize(13).FontWeight(500).TextColor(p.body).NoWrap()
				themeIdx := 0
				switch s.settings.Theme {
				case "light":
					themeIdx = 1
				case "dark":
					themeIdx = 2
				}
				if segmentedControl(c, p, "set-theme", s.tr("主題", "Theme"), &themeIdx,
					[]string{s.tr("跟隨系統", "System"), s.tr("亮色", "Light"), s.tr("深色", "Dark")}, 88) {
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

			ui.Row(c).Gap(10).AlignItems(ui.Center).Shrink(0).Children(func() {
				ui.Text(c, s.tr("介面語言", "Language")).FontSize(13).FontWeight(500).TextColor(p.body).NoWrap()
				langIdx := 0
				if s.settings.Locale == "en" {
					langIdx = 1
				}
				if segmentedControl(c, p, "set-lang", s.tr("介面語言", "Interface language"), &langIdx,
					[]string{"繁體中文", "English"}, 96) {
					if langIdx == 1 {
						s.settings.Locale = "en"
					} else {
						s.settings.Locale = "zh-TW"
					}
					s.persistSettings()
					s.syncWindowTitle()
				}
			})
		})
	})

	// Workload & ranking card
	surfaceCard(c, p).FillWidth().Padding(14, 20, 14, 20).Gap(10).Children(func() {
		sectionHeader(c, p, s.tr("查詢與排行", "Query & Ranking"), "", nil)
		ui.Box(c).FillWidth().Height(1).Background(p.subtleLine)

		formRow(c, p, s.tr("每次最多查詢工作", "Max jobs per run"), 156, func() {
			in := ui.TextInput(c.Key("set-maxjobs"), &s.settingsMaxJobsText).Width(140).FontFeatures("tnum")
			if in.Changed() {
				s.settingsSavedNotice = false
				s.settingsErr = ""
			}
			if in.Submitted() && dirty {
				s.saveGeneralSettings()
			}
			ui.Text(c, "1 – 2000").FontSize(12.5).TextColor(p.muted).FontFeatures("tnum")
		})

		formRow(c, p, s.tr("查詢並行數", "Query concurrency"), 156, func() {
			opts := make([]string, len(concurrencyChoices))
			for i, ch := range concurrencyChoices {
				opts[i] = fmt.Sprint(ch)
			}
			sel := fmt.Sprint(normalizeConcurrency(s.settingsConcurrency))
			if ui.Select(c.Key("set-conc"), &sel, opts).Width(140).Changed() {
				for _, ch := range concurrencyChoices {
					if fmt.Sprint(ch) == sel {
						s.settingsConcurrency = ch
						s.settingsSavedNotice = false
						s.settingsErr = ""
						break
					}
				}
			}
		})

		formRow(c, p, s.tr("排行筆數", "Ranking limit"), 156, func() {
			ui.Row(c).Gap(6).AlignItems(ui.Center).Wrap().Children(func() {
				for _, ch := range rankingLimitChoices {
					choice := ch
					active := s.settingsRankingLimit == choice
					if choiceChip(c.Key(fmt.Sprintf("set-rank-%d", choice)), p, fmt.Sprintf("%d", choice), active, false).Clicked() {
						s.settingsRankingLimit = choice
						s.settingsRankingLimitText = fmt.Sprint(choice)
						s.settingsSavedNotice = false
						s.settingsErr = ""
					}
				}
				rankIn := ui.TextInput(c.Key("set-rank-custom"), &s.settingsRankingLimitText).Width(78).Placeholder("5-100").FontFeatures("tnum")
				if rankIn.Changed() {
					s.settingsSavedNotice = false
					s.settingsErr = ""
				}
				if rankIn.Submitted() && dirty {
					s.saveGeneralSettings()
				}
				ui.Text(c, "5 – 100").FontSize(12.5).TextColor(p.muted).FontFeatures("tnum")
			})
		})
	})

	// Local data card
	surfaceCard(c, p).FillWidth().Padding(14, 20, 14, 20).Gap(10).Children(func() {
		sectionHeader(c, p,
			s.tr("本機資料", "Local Data"),
			s.tr("共用此裝置前，可清除已保存的帳號與報表。", "Remove saved accounts and reports before sharing this device."),
			nil,
		)
		ui.Box(c).FillWidth().Height(1).Background(p.subtleLine)
		codeStrip(c, p, fmt.Sprintf("%s %s", s.tr("資料夾：", "Folder:"), desktop.DataRoot(s.app)))
		ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
			if softButton(c.Key("set-open-folder"), p, s.tr("開啟資料夾", "Open folder"), iconFolder, false).Clicked() {
				if err := s.app.OpenSavedFolder(desktop.PathRequest{Path: desktop.DataRoot(s.app)}); err != nil {
					s.settingsErr = formatBackendError(s.settings.Locale, err)
				}
			}
			ui.Spacer(c)
			if dangerButton(c.Key("set-clear-data"), p, s.tr("清除應用程式資料", "Clear application data"), iconTrash, s.settingsClearBusy || s.exportInProgress()).Clicked() {
				s.settingsClearErr = ""
				s.clearConfirmOpen = true
			}
		})
	})

	// Footer actions
	ui.Row(c).FillWidth().Padding(4, 0, 8, 0).Gap(10).AlignItems(ui.Center).Justify(ui.End).Children(func() {
		if ghostButton(c.Key("set-reset-btn"), p, s.tr("恢復建議值", "Restore recommended values"), iconRefresh, false).Clicked() {
			s.settingsResetConfirm = true
		}
		if primaryButton(c.Key("set-save-btn"), p, s.tr("儲存設定", "Save settings"), iconCheck, !dirty).Clicked() {
			s.saveGeneralSettings()
		}
	})
}

func (s *State) renderSettingsMCPTab(c *ui.Context, p *palette, dirty bool) {
	// Primary flow: MCP Relay public tunnel
	s.renderMCPRelaySection(c, p)

	// Local HTTP MCP server controls
	mcpRunning, mcpListen, mcpErr := s.mcpHTTPStatus()
	surfaceCard(c, p).FillWidth().Padding(18, 22, 18, 22).Gap(14).Children(func() {
		sectionHeader(c, p,
			s.tr("只在這台電腦使用", "Use on this computer only"),
			s.tr("給裝在這台電腦或同一個網路的 AI 工具用（本機 MCP 伺服器）。一般不用另外開，上面的連線會自動啟動它。", "For AI tools on this computer or network (local MCP server). The connection above starts it for you."),
			func() {
				if s.mcpSrv != nil {
					if mcpRunning {
						inlineStatusDot(c, p.good.dot, p.good.ink, s.tr("執行中", "Running"))
					} else {
						inlineStatusDot(c, p.muted.Alpha(0.55), p.muted, s.tr("已停止", "Stopped"))
					}
				}
			},
		)

		if s.mcpSrv != nil {
			ui.Box(c).FillWidth().Height(1).Background(p.subtleLine)

			formRow(c, p, s.tr("本機位址", "Local address"), 156, func() {
				addrIn := ui.TextInput(c.Key("set-mcp-addr"), &s.settingsMCPAddr).Width(210).Disabled(mcpRunning)
				if addrIn.Changed() {
					s.settingsSavedNotice = false
					s.settingsErr = ""
				}
				if addrIn.Submitted() && dirty && !mcpRunning {
					s.saveGeneralSettings()
				}
				ui.Spacer(c)
				if mcpRunning {
					if dangerButton(c.Key("set-mcp-stop"), p, s.tr("停止", "Stop"), iconStop, false).Clicked() {
						s.StopMCPHTTP()
					}
				} else {
					if primaryButton(c.Key("set-mcp-start"), p, s.tr("啟動", "Start"), iconPlay, false).Clicked() {
						if urlErr := validateMCPPublicURL(s.settings.Locale, s.settingsMCPPublicURL); urlErr != "" {
							s.settingsMCPURLErr = urlErr
						} else {
							s.settingsMCPURLErr = ""
							s.settings.MCPHTTPAddr = strings.TrimSpace(s.settingsMCPAddr)
							s.settings.MCPPublicURL = strings.TrimSpace(s.settingsMCPPublicURL)
							s.settings.MCPBearerToken = strings.TrimSpace(s.settingsMCPToken)
							s.persistSettings()
							s.StartMCPHTTP(s.settings.MCPHTTPAddr)
						}
					}
				}
			})

			ui.Column(c).FillWidth().Gap(4).Children(func() {
				formRow(c, p, s.tr("對外 URL（選填）", "Public URL (optional)"), 156, func() {
					urlIn := ui.TextInput(c.Key("set-mcp-public-url"), &s.settingsMCPPublicURL).
						Placeholder(s.tr("留空自動推導", "Blank = derive automatically")).
						Grow(1).Disabled(mcpRunning)
					if urlIn.Changed() {
						s.settingsMCPURLErr = ""
						s.settingsSavedNotice = false
						s.settingsErr = ""
					}
					if urlIn.Submitted() && dirty && !mcpRunning {
						s.saveGeneralSettings()
					}
				})
				if s.settingsMCPURLErr != "" {
					ui.Text(c, s.settingsMCPURLErr).FontSize(12.5).TextColor(p.bad.ink)
				}
			})

			formRow(c, p, s.tr("存取密碼（選填）", "Access token (optional)"), 156, func() {
				tokIn := ui.TextInput(c.Key("set-mcp-token"), &s.settingsMCPToken).
					Password().
					Placeholder(s.tr("留空不驗證（僅建議本機使用）", "Optional (blank = no auth, loopback only)")).
					Grow(1).Disabled(mcpRunning)
				if tokIn.Changed() {
					s.settingsSavedNotice = false
					s.settingsErr = ""
				}
				if tokIn.Submitted() && dirty && !mcpRunning {
					s.saveGeneralSettings()
				}
				if strings.TrimSpace(s.settingsMCPToken) != "" && !mcpRunning {
					if ghostButton(c.Key("set-mcp-tok-clr"), p, s.tr("清除", "Clear"), nil, false).Height(30).Clicked() {
						s.settingsMCPToken = ""
						s.settingsSavedNotice = false
					}
				}
			})

			if ui.Checkbox(c.Key("set-mcp-auto"), &s.settings.MCPAutoStart, s.tr("啟動程式時自動開啟本機 MCP 伺服器", "Auto-start HTTP MCP on launch")).Changed() {
				s.persistSettings()
			}

			if mcpRunning {
				ui.Column(c).FillWidth().Padding(10, 14, 10, 14).Radius(8).Background(p.codeBg).Gap(4).Children(func() {
					ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
						ui.Text(c, fmt.Sprintf("http://%s/mcp", mcpListen)).FontSize(12.5).FontWeight(600).TextColor(p.ink).Grow(1).SingleLine()
						if softButton(c.Key("set-mcp-copy-ep"), p, s.tr("複製位址", "Copy"), nil, false).Height(26).PaddingX(9).Clicked() {
							mygo.Clipboard.WriteText(fmt.Sprintf("http://%s/mcp", mcpListen))
							s.toast(s.tr("已複製 MCP 位址", "MCP URL copied"))
						}
					})
					ui.Text(c, s.tr("OAuth 探索：/.well-known/oauth-protected-resource/mcp", "OAuth discovery: /.well-known/oauth-protected-resource/mcp")).FontSize(12.5).TextColor(p.muted)
				})
			}

			if mcpErr != "" {
				noticeBannerTone(c, p, p.bad, iconAlert, mcpErr)
			}

			// Quiet expandable disclosure for stdio CLI usage
			disclosureRow(c, p, "mcp-stdio-disclosure", &s.stdioHintExpanded, s.tr("stdio 啟動指令（命令列／開發者）", "stdio command (CLI / developers)"), func() {
				codeStrip(c, p, "rta-mcp --transport stdio   |   rta-native --mcp")
			})

			if dirty {
				ui.Row(c).FillWidth().Justify(ui.End).Children(func() {
					if primaryButton(c.Key("set-mcp-save"), p, s.tr("儲存變更", "Save changes"), iconCheck, false).Clicked() {
						s.saveGeneralSettings()
					}
				})
			}
		}
	})
}

func (s *State) renderSettingsAdvancedTab(c *ui.Context, p *palette, dirty bool) {
	// Local mapping & test store simulation
	surfaceCard(c, p).FillWidth().Padding(18, 22, 18, 22).Gap(14).Children(func() {
		sectionHeader(c, p, s.tr("本機對照與測試", "Local Mapping & Testing"), "", nil)
		ui.Box(c).FillWidth().Height(1).Background(p.subtleLine)

		ui.Column(c).FillWidth().Gap(4).Children(func() {
			formRow(c, p, s.tr("模擬多門店（測試）", "Simulate extra stores"), 156, func() {
				offLbl := s.tr("關閉", "Off")
				onLbl := s.tr("16 間門店", "16 stores")
				simOpts := []string{offLbl, onLbl}
				simSel := offLbl
				if normalizeSimulateStoreCount(s.settingsSimulateStoreCount) == 16 {
					simSel = onLbl
				}
				if ui.Select(c.Key("set-sim-stores"), &simSel, simOpts).Width(160).Changed() {
					if simSel == onLbl {
						s.settingsSimulateStoreCount = 16
					} else {
						s.settingsSimulateStoreCount = 0
					}
					s.settingsSavedNotice = false
					s.settingsErr = ""
				}
			})
			ui.Text(c, s.tr("複製已授權門店以測試多店並行，請求量與真實多店相同。", "Clones authorized stores to test multi-store load.")).
				FontSize(12.5).TextColor(p.muted)
		})

		ui.Box(c).FillWidth().Height(1).Background(p.subtleLine)

		if ui.Checkbox(c.Key("set-use-map"), &s.settingsUseLocalMapping, s.tr("啟用本機門店對照檔", "Enable local mapping file")).Changed() {
			s.settingsMappingErr = ""
			s.settingsSavedNotice = false
			s.settingsErr = ""
		}
		if s.settingsUseLocalMapping {
			ui.Column(c).FillWidth().Gap(5).Children(func() {
				formRow(c, p, s.tr("對照檔路徑", "Mapping file"), 156, func() {
					mapIn := ui.TextInput(c.Key("set-map"), &s.settingsMappingPath).Grow(1).Placeholder("JSON / CSV")
					if mapIn.Changed() {
						s.settingsMappingErr = ""
						s.settingsSavedNotice = false
						s.settingsErr = ""
					}
					if mapIn.Submitted() && dirty {
						s.saveGeneralSettings()
					}
					if softButton(c.Key("set-map-browse"), p, s.tr("瀏覽", "Browse"), iconFolder, false).Clicked() {
						s.pickMappingFile()
					}
				})
				if s.settingsMappingErr != "" {
					ui.Text(c, s.settingsMappingErr).FontSize(12.5).TextColor(p.bad.ink)
				}
			})
		}

		if dirty {
			ui.Row(c).FillWidth().Justify(ui.End).Children(func() {
				if primaryButton(c.Key("set-adv-save"), p, s.tr("儲存變更", "Save changes"), iconCheck, false).Clicked() {
					s.saveGeneralSettings()
				}
			})
		}
	})

	// Local built-in RTA relay server + client routing (moved from old Relay page)
	s.renderAdvancedRelaySection(c, p)
}

func (s *State) renderSettingsResetDialog(c *ui.Context, p *palette) {
	if !s.settingsResetConfirm {
		return
	}
	ui.Modal(c, &s.settingsResetConfirm, func() {
		ui.Column(c).Width(420).Gap(14).Padding(6).Children(func() {
			ui.Text(c, s.tr("重設設定？", "Reset settings?")).FontSize(17).Bold().TextColor(p.ink)
			ui.Text(c, s.tr("工作數量、對應檔與排名筆數會回復預設（排名 24 筆）；語言與主題會保留。", "Workload, mapping and ranking limit return to defaults (24 ranked items). Language and theme are preserved.")).
				FontSize(13.5).TextColor(p.body)
			ui.Row(c).FillWidth().Justify(ui.End).Gap(8).Margin(4, 0, 0, 0).Children(func() {
				if softButton(c.Key("set-rst-cancel"), p, s.tr("取消", "Cancel"), nil, false).Clicked() {
					s.settingsResetConfirm = false
				}
				if primaryButton(c.Key("set-rst-confirm"), p, s.tr("確認重設", "Reset settings"), iconCheck, false).Clicked() {
					s.resetRecommendedSettings()
					s.settingsResetConfirm = false
				}
			})
		})
	})
}

func (s *State) renderClearDataDialog(c *ui.Context, p *palette) {
	if !s.clearConfirmOpen {
		return
	}
	modal := ui.Modal(c, &s.clearConfirmOpen, func() {
		ui.Column(c).Width(440).Gap(14).Padding(6).Children(func() {
			ui.Text(c, s.tr("清除此裝置的應用程式資料？", "Clear application data from this device?")).FontSize(17).Bold().TextColor(p.ink)
			ui.Text(c, s.tr("執行中的工作會停止，帳號、已存密碼、報表、歷史及設定會刪除；已下載檔案會保留。", "Running tasks will stop. Accounts, saved passwords, reports, history and settings will be removed. Downloaded files are preserved.")).
				FontSize(13.5).TextColor(p.body)
			if s.exportInProgress() {
				noticeBannerTone(c, p, p.warn, iconWarning, s.tr("目前有匯出作業正在執行，請等待完成後再清除應用程式資料。", "An export is currently in progress. Wait for it to finish before clearing application data."))
			}
			if s.settingsClearErr != "" {
				noticeBannerTone(c, p, p.bad, iconAlert, s.settingsClearErr)
			}
			ui.Row(c).FillWidth().Justify(ui.End).Gap(8).Margin(4, 0, 0, 0).Children(func() {
				if softButton(c.Key("clr-cancel"), p, s.tr("取消", "Cancel"), nil, s.settingsClearBusy).Clicked() {
					s.clearConfirmOpen = false
					s.settingsClearErr = ""
				}
				delLabel := s.tr("清除應用程式資料", "Clear application data")
				if s.settingsClearBusy {
					delLabel = s.tr("清除中…", "Clearing…")
				}
				if dangerButton(c.Key("clr-confirm"), p, delLabel, iconTrash, s.settingsClearBusy || s.exportInProgress()).Clicked() {
					s.clearAllLocalData()
				}
			})
		})
	})
	if modal.Dismissed() {
		if s.settingsClearBusy {
			s.clearConfirmOpen = true
		} else {
			s.settingsClearErr = ""
		}
	}
}

func (s *State) pickMappingFile() {
	s.runAsync(func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:  s.win,
			Title:   s.tr("選擇門店對照檔", "Choose store mapping file"),
			Filters: []mygo.FileFilter{{Name: "Mapping (JSON/CSV)", Extensions: []string{"json", "csv"}}},
		})
		if err != nil {
			s.update(func() {
				s.settingsMappingErr = formatBackendError(s.settings.Locale, err)
			})
			return
		}
		if len(paths) == 0 || paths[0] == "" {
			return
		}
		path := paths[0]
		s.update(func() {
			s.settingsMappingPath = path
			s.settingsMappingErr = ""
			s.settingsSavedNotice = false
		})
	})
}

func (s *State) saveGeneralSettings() {
	if !s.isSettingsDirty() {
		return
	}
	s.settingsErr = ""
	s.settingsMsg = ""
	s.settingsSavedNotice = false
	maxJobs, mjErr := validateMaxJobsText(s.settings.Locale, s.settingsMaxJobsText)
	if mjErr != "" {
		s.settingsErr = mjErr
		return
	}
	rankLimit, rkErr := validateRankingLimitText(s.settings.Locale, s.settingsRankingLimitText)
	if rkErr != "" {
		s.settingsErr = rkErr
		return
	}
	mapErr := validateMappingFile(s.settings.Locale, s.settingsUseLocalMapping, s.settingsMappingPath)
	s.settingsMappingErr = mapErr
	if mapErr != "" {
		return
	}
	urlErr := validateMCPPublicURL(s.settings.Locale, s.settingsMCPPublicURL)
	s.settingsMCPURLErr = urlErr
	if urlErr != "" {
		return
	}
	s.settings.MaxJobs = normalizeMaxJobs(maxJobs)
	s.settings.Concurrency = normalizeConcurrency(s.settingsConcurrency)
	s.settings.SimulateStoreCount = normalizeSimulateStoreCount(s.settingsSimulateStoreCount)
	s.settings.RankingLimit = normalizeRankingLimit(rankLimit)
	s.settings.UseLocalMapping = s.settingsUseLocalMapping
	s.settings.MappingPath = strings.TrimSpace(s.settingsMappingPath)
	s.settings.MCPHTTPAddr = strings.TrimSpace(s.settingsMCPAddr)
	s.settings.MCPPublicURL = strings.TrimSpace(s.settingsMCPPublicURL)
	s.settings.MCPBearerToken = strings.TrimSpace(s.settingsMCPToken)
	s.analysisRankingInput = fmt.Sprint(s.settings.RankingLimit)
	s.exportRankLimit = s.settings.RankingLimit
	s.persistSettings()
	s.syncSettingsDraftFromSaved()
	if s.settingsErr == "" {
		s.settingsSavedNotice = true
	}
}

func (s *State) resetRecommendedSettings() {
	s.settings = recommendedSettings(s.settings)
	s.analysisRankingInput = fmt.Sprint(s.settings.RankingLimit)
	s.exportRankLimit = s.settings.RankingLimit
	s.persistSettings()
	s.syncSettingsDraftFromSaved()
	if s.settingsErr == "" {
		s.settingsSavedNotice = true
	}
}

func (s *State) clearAllLocalData() {
	if s.settingsClearBusy {
		return
	}
	if s.exportInProgress() {
		s.settingsClearErr = s.tr("目前有匯出作業正在執行，請等待完成後再清除應用程式資料。", "An export is currently in progress. Wait for it to finish before clearing application data.")
		return
	}
	s.settingsClearBusy = true
	s.settingsClearErr = ""
	s.runAsync(func() {
		err := s.app.ClearLocalData()
		s.update(func() {
			s.settingsClearBusy = false
			if err != nil {
				s.settingsClearErr = formatBackendError(s.settings.Locale, err)
				return
			}
			s.clearConfirmOpen = false
			s.settingsClearErr = ""
			s.resetAllInMemoryStateAfterClear()
			s.settingsMsg = s.tr("已清除本機資料", "Local data cleared")
		})
	})
}

func (s *State) resetAllInMemoryStateAfterClear() {
	// Profiles / accounts
	s.profiles = nil
	s.profilesErr = ""
	s.profilesLoading = false
	s.accountsErr = ""
	s.accountsMsg = ""
	s.accountDialogErr = ""
	s.accountModalOpen = false
	s.clearAccountModalFields()
	s.accountDeleteDialog = false
	s.accountDeletingProfile = nil
	s.accountDeleteID = ""
	s.accountDeleteName = ""
	s.accountTestResults = make(map[string]profileTestState)

	// Item codes
	s.manGroups = nil
	s.manSearch = ""
	s.manLastSearchExpand = ""
	s.manExpanded = make(map[string]bool)
	s.manPasteDrafts = make(map[string]string)
	s.manGroupDuplicate = make(map[string]string)
	s.manSelectedID = ""
	s.manEditName = ""
	s.manEditRaw = ""
	s.manPasteDraft = ""
	s.manNameDialogOpen = false
	s.manNameDialogID = ""
	s.manNameDialogValue = ""
	s.manBulkDialogOpen = false
	s.manBulkDialogID = ""
	s.manNameErr = ""
	s.manDialogErr = ""
	s.manErr = ""
	s.manMsg = ""
	s.manLoadErr = ""
	s.manDuplicateNotice = ""
	s.manTransferNotice = ""
	s.manDeleteConfirm = false
	s.manImportConfirm = false
	s.manUnsavedOpen = false
	s.manPendingAction = nil
	s.latestArticleNames = make(map[string]string)

	// Sales analysis & history & filters
	s.analysisProfileID = ""
	s.analysisProfileIdx = 0
	s.analysisStores = nil
	s.analysisStoresErr = ""
	s.analysisStoresLoading = false
	s.analysisSelected = make(map[string]bool)
	s.analysisStoreModal = false
	s.analysisStoreSearch = ""
	s.analysisResult = nil
	s.analysisMemo = nil
	s.analysisMemoErr = ""
	s.analysisHistory = nil
	s.analysisHistoryDelID = ""
	s.analysisHistoryErr = ""
	s.analysisHistoryMsg = ""
	s.analysisOpID = ""
	s.analysisSavedAt = ""
	s.analysisRestoredAt = ""
	s.analysisQueriedAt = ""
	s.analysisQueryDurMS = 0
	s.analysisErr = ""
	s.analysisMsg = ""
	s.analysisExpired = false
	s.analysisBusy = false
	s.analysisCancelling = false
	s.analysisProgress = 0
	s.analysisProgressText = ""
	s.analysisPhase = ""
	s.analysisCurrent = 0
	s.analysisTotal = 0
	s.analysisScope = ""
	s.clearAnalysisDerived()
	s.analysisPeriodItems = make(map[string][]analysiscore.SalesAnalysisItem)
	s.analysisItemsEpoch++
	s.analysisHydrationGen++
	s.analysisPeriodItemsOp = ""
	s.analysisHydrationFailures = make(map[string]string)
	s.analysisHydratingKeys = make(map[string]bool)
	s.syncHydrationLoading()
	s.analysisItemsErr = ""
	s.analysisItemResult = reportexport.UnpackedItemPage{}
	s.analysisItemSearch = ""
	s.analysisItemStore = ""
	s.analysisItemPage = 0
	s.analysisGlobalSearch = ""
	s.analysisGlobalSearchApplied = ""
	s.analysisGroupID = ""
	s.analysisFacets = [5]map[string]bool{}
	s.analysisOpenFacet = 0
	s.analysisFacetSearch = ""
	s.analysisTab = 0
	s.analysisWeekIdx = 0
	s.analysisWeekSearch = ""
	s.analysisStoreSearchTab = ""
	s.analysisTableSearch = make(map[string]string)
	s.productDetailOpen = false
	s.exportModalOpen = false
	s.activityError = ""
	s.activityErrorSource = ""

	// Excel workflow
	s.resetExcelWorkflow()

	// Settings: preserve appearance/locale prefs on disk, reset workload/analysis/MCP forms consistently
	prevTheme := s.settings.Theme
	prevLocale := s.settings.Locale
	prevAutoCheck := s.settings.AutoCheckUpdates
	s.settings = defaultSettings()
	s.settings.Theme = prevTheme
	s.settings.Locale = prevLocale
	s.settings.AutoCheckUpdates = prevAutoCheck
	s.analysisRankingInput = fmt.Sprint(s.settings.RankingLimit)
	s.exportRankLimit = s.settings.RankingLimit
	s.persistSettings()
	s.syncSettingsDraftFromSaved()
	s.settingsSavedNotice = false
	s.bumpCatalogEpoch()
}

// disclosureRow renders a quiet, non-card expandable disclosure section.
func disclosureRow(c *ui.Context, p *palette, key string, expanded *bool, title string, content func()) {
	ui.Column(c.Key(key)).FillWidth().Gap(8).Children(func() {
		icon := iconChevronDown
		if *expanded {
			icon = iconChevronUp
		}
		btn := pressable(ui.ButtonBase(c.Key(key+"-btn")), 0.99).
			Label(title).
			FillWidth().
			Height(32).
			PaddingX(6).
			Gap(6).
			Radius(6).
			Justify(ui.Start).
			AlignItems(ui.Center)
		hov := progress(btn, "hover", btn.Hovered(), fadeMotion)
		btn.Background(p.hover.Alpha(hov * 0.65)).Children(func() {
			ui.Icon(c, icon).Size(14, 14).TextColor(p.muted).Shrink(0)
			ui.Text(c, title).FontSize(12.5).FontWeight(500).TextColor(p.body)
		})
		if btn.Clicked() {
			*expanded = !*expanded
		}
		if *expanded && content != nil {
			ui.Column(c).FillWidth().Padding(4, 10, 4, 20).Gap(10).Children(content)
		}
	})
}
