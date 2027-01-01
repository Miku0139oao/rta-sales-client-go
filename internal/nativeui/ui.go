package nativeui

import (
	"fmt"

	"github.com/egoist/mygo/ui"
)

const (
	sidebarWidth  float32 = 188
	topBarHeight  float32 = 54
	navItemHeight float32 = 40
	navItemGap    float32 = 4
)

type navItemDef struct {
	id    string
	icon  *ui.SVG
	label string
	badge string
	live  bool
}

// View renders the complete MyGo native desktop UI.
func (s *State) View(c *ui.Context) {
	if s.win == nil {
		s.headlessMu.Lock()
		defer s.headlessMu.Unlock()
	}
	dark := resolveDark(s.settings.Theme, s.systemDark())
	darkness := progress(c.Root(), "theme", dark, themeMotion)
	p := fadedPalette(darkness)
	theme := fadedTheme(darkness)
	c.SetTheme(theme)

	if s.toastPending != "" {
		c.Toast(s.toastPending)
		s.toastPending = ""
	}

	root := ui.Row(c).Fill().AlignItems(ui.Stretch).Background(p.pageBottom)
	if files := root.DroppedFiles(); len(files) > 0 {
		s.HandleDroppedFiles(files)
	}

	root.Children(func() {
		s.renderSidebar(c, p)

		ui.Column(c).
			Grow(1).
			Basis(0).
			MinWidth(0).
			FillHeight().
			Background(p.pageBottom).
			Children(func() {
				s.renderHeader(c, p, dark)
				s.renderActivityNotice(c, p)
				if s.activePage != pageSettings && s.activePage != pageRelay {
					s.renderUpdateNotice(c, p, false)
				}

				ui.Column(c.Key("page-" + s.activePage)).
					Grow(1).
					Basis(0).
					MinHeight(0).
					FillWidth().
					Transition(pageEnter).
					Children(func() {
						switch s.activePage {
						case pageAnalysis:
							s.renderAnalysisPage(c, p)
						case pageExcel:
							s.renderExcelPage(c, p)
						case pageAccounts:
							s.renderAccountsPage(c, p)
						case pageItemCodes:
							s.renderItemCodesPage(c, p)
						case pageRelay:
							s.settingsTab = settingsTabMCP
							s.renderSettingsPage(c, p)
						case pageSettings:
							s.renderSettingsPage(c, p)
						default:
							s.renderAnalysisPage(c, p)
						}
					})
			})
	})

	s.renderStorePickerModal(c, p)
	s.renderProductDetailsModal(c, p)
	s.renderHistoryModal(c, p)
	s.renderManualCopyModal(c, p)
	s.renderColumnPickerModal(c, p)
	s.renderExportOptionsModal(c, p)
	s.renderPresetsModal(c, p)
	s.renderAccountModal(c, p)
	s.renderAccountDeleteDialog(c, p)
	s.renderExcelPartialDialog(c, p)
	s.renderSettingsResetDialog(c, p)
	s.renderClearDataDialog(c, p)
	s.renderManNameDialog(c, p)
	s.renderManBulkDialog(c, p)
	s.renderManImportDialog(c, p)
	s.renderManUnsavedDialog(c, p)
	s.renderManDeleteDialog(c, p)
	s.renderUpdateConfirmDialog(c, p)
}

func (s *State) pageTitle() string {
	switch s.activePage {
	case pageExcel:
		return s.tr("Excel 填表", "Excel Fill")
	case pageAccounts:
		return s.tr("帳號管理", "Accounts")
	case pageItemCodes:
		return s.tr("貨號群組", "Item Codes")
	case pageRelay, pageSettings:
		return s.tr("設定", "Settings")
	default:
		return s.tr("銷售分析", "Sales Analysis")
	}
}

func (s *State) pageSubtitle() string {
	switch s.activePage {
	case pageExcel:
		return s.tr("掃描活頁簿、比對 RTA 銷售並安全另存", "Scan workbooks, compare RTA sales, and save a copy")
	case pageAccounts:
		return s.tr("憑證加密保存，清單順序決定優先權", "Credentials stored securely; list order sets priority")
	case pageItemCodes:
		return s.tr("管理銷售分析追蹤用的商品貨號群組", "Manage item-code groups for focused analysis")
	case pageRelay, pageSettings:
		return s.tr("外觀、查詢偏好、MCP 與 Relay 連線", "Appearance, preferences, MCP, and Relay")
	default:
		return s.tr("多門店銷售比較、類別佔比與商品洞察", "Multi-store comparison, category share, and product insights")
	}
}

func (s *State) renderHeader(c *ui.Context, p *palette, dark bool) {
	mcpRunning, mcpListen, _ := s.mcpHTTPStatus()
	winW, _ := c.Size()
	compact := winW < 1180

	ui.Row(c).
		FillWidth().
		Height(topBarHeight).
		Padding(0, 20, 0, 24).
		Gap(10).
		AlignItems(ui.Center).
		Background(p.bar).
		BorderWidth(0, 0, 1, 0).
		BorderColor(p.subtleLine).
		Shrink(0).
		Children(func() {
			ui.Column(c).MinWidth(0).Grow(1).Shrink(1).Gap(1).Children(func() {
				ui.Text(c, s.pageTitle()).FontSize(17.5).Bold().TextColor(p.ink).SingleLine().Role(ui.RoleHeading)
				if !compact {
					ui.Text(c, s.pageSubtitle()).FontSize(11.5).TextColor(p.muted).SingleLine()
				}
			})

			// Compact right-side utility group (never clips at 1024px–1400px)
			ui.Row(c).Gap(8).AlignItems(ui.Center).Shrink(0).Children(func() {
				if !compact && s.relayClientApplied != "" {
					inlineStatusDot(c, p.info.dot, p.info.ink, s.tr("Relay 路由", "Via Relay"))
				}
				if relayRunning, _, _, _ := s.relayStatus(); relayRunning && !compact {
					inlineStatusDot(c, p.good.dot, p.good.ink, s.tr("RTA Relay", "RTA Relay"))
				}
				if mcpRelay := s.mcpRelayStatus(); mcpRelay.Connected && !compact {
					inlineStatusDot(c, p.good.dot, p.good.ink, s.tr("通道已連線", "Tunnel live"))
				}

				if s.mcpSrv != nil {
					mcpOn := mcpRunning
					label := "MCP"
					if mcpRunning && !compact {
						label = fmt.Sprintf("MCP %s", mcpListen)
					} else if mcpRunning {
						label = "MCP ON"
					}
					ui.Row(c).
						Height(30).
						Padding(0, 6, 0, 10).
						Gap(7).
						Radius(15).
						AlignItems(ui.Center).
						Background(p.panelInset).
						Border(1, p.line.Alpha(0.75)).
						Shrink(0).
						Children(func() {
							dotColor := p.muted.Alpha(0.55)
							if mcpRunning {
								dotColor = p.good.dot
							}
							ui.Box(c).Size(6.5, 6.5).Radius(3.25).Background(dotColor).Shrink(0)
							ui.Text(c, label).FontSize(11.5).FontWeight(500).TextColor(p.body).NoWrap()
							if ui.Switch(c.Key("header-mcp-switch"), &mcpOn).Label("MCP Server").Changed() {
								if mcpOn {
									s.StartMCPHTTP(s.settings.MCPHTTPAddr)
								} else {
									s.StopMCPRelay()
									s.StopMCPHTTP()
								}
							}
						})
				}

				langLabel := "EN"
				if s.settings.Locale == "en" {
					langLabel = "繁中"
				}
				if ghostButton(c, p, langLabel, nil, false).Height(30).PaddingX(9).Clicked() {
					if s.settings.Locale == "en" {
						s.settings.Locale = "zh-TW"
					} else {
						s.settings.Locale = "en"
					}
					s.persistSettings()
					s.syncWindowTitle()
				}

				themeOn := dark
				themeLabel := s.tr("深色", "Dark")
				if dark {
					themeLabel = s.tr("淺色", "Light")
				}
				themeSwitch(c, p, &themeOn, themeLabel, func() {
					if themeOn {
						s.settings.Theme = "dark"
					} else {
						s.settings.Theme = "light"
					}
					s.persistSettings()
				})
			})
		})
}

func (s *State) renderSidebar(c *ui.Context, p *palette) {
	relayRunning, _, _, _ := s.relayStatus()
	mcpRelayOn := s.mcpRelayStatus().Connected
	relayLive := relayRunning || mcpRelayOn
	items := []navItemDef{
		{id: pageAnalysis, icon: iconAnalysis, label: s.tr("銷售分析", "Sales Analysis")},
		{id: pageExcel, icon: iconExcel, label: s.tr("Excel 填表", "Excel Fill")},
		{id: pageAccounts, icon: iconAccounts, label: s.tr("帳號管理", "Accounts")},
		{id: pageItemCodes, icon: iconItemCode, label: s.tr("貨號群組", "Item Codes")},
		{id: pageSettings, icon: iconSettings, label: s.tr("設定", "Settings"), live: relayLive},
	}
	if len(s.profiles) > 0 {
		items[2].badge = fmt.Sprint(len(s.profiles))
	}
	if len(s.manGroups) > 0 {
		items[3].badge = fmt.Sprint(len(s.manGroups))
	}

	activePage := s.activePage
	if activePage == pageRelay {
		activePage = pageSettings
	}
	activeIdx := 0
	for i, it := range items {
		if it.id == activePage {
			activeIdx = i
			break
		}
	}

	ui.Column(c).
		Width(sidebarWidth).
		FillHeight().
		Background(p.railTop).
		BorderWidth(0, 1, 0, 0).
		BorderColor(p.subtleLine).
		Shrink(0).
		Children(func() {
			// Brand header aligned cleanly to the top bar height.
			ui.Row(c).
				FillWidth().
				Height(topBarHeight).
				Padding(0, 14, 0, 16).
				Gap(10).
				AlignItems(ui.Center).
				BorderWidth(0, 0, 1, 0).
				BorderColor(p.subtleLine).
				Children(func() {
					brandLogo(c, p)
					ui.Text(c, s.tr("RTA 銷售分析", "RTA Sales")).
						FontSize(15).
						Bold().
						TextColor(p.ink).
						SingleLine()
				})

			// Sliding-pill navigation rail with Wails left teal indicator bar.
			settingsDirty := s.isSettingsDirty()
			navLocked := s.updateBusy
			nav := ui.Column(c).FillWidth().Padding(14, 10, 0, 10).Gap(navItemGap)
			pillY := nav.AnimateTo("pill", float32(activeIdx)*(navItemHeight+navItemGap), pillMotion)
			nav.Draw(func(pt *ui.Painter, r ui.Rect) {
				pill := ui.Rect{X: r.X + 10, Y: r.Y + 14 + pillY, W: r.W - 20, H: navItemHeight}
				pt.Fill(pill, p.navActive, 10)
				// Signature Wails 3px teal accent bar on the active item
				pt.Fill(ui.Rect{X: pill.X, Y: pill.Y + 8, W: 3, H: pill.H - 16}, p.accent, 1.5)
			}).Children(func() {
				for i, it := range items {
					selected := i == activeIdx
					disabled := navLocked && !selected
					btn := pressable(ui.ButtonBase(c.Key("nav-"+it.id)), 0.98).
						Label(it.label).
						Disabled(disabled).
						FillWidth().
						Height(navItemHeight).
						Padding(0, 10, 0, 13).
						Gap(10).
						Radius(10).
						Justify(ui.Start).
						AlignItems(ui.Center)
					if disabled {
						btn.Tooltip(s.tr("請待目前更新工作完成後再切換頁面", "Wait for the current update task to finish before switching pages"))
					}
					hov := progress(btn, "hover", btn.Hovered() && !selected && !disabled, fadeMotion)
					sel := progress(btn, "selected", selected, fadeMotion)
					btn.Background(p.hover.Alpha(hov))
					ink := p.muted.Mix(p.accentInk, sel)
					if disabled {
						ink = p.muted.Alpha(0.55)
					}
					btn.Children(func() {
						ui.Icon(c, it.icon).Size(18, 18).TextColor(ink).Shrink(0)
						ui.Text(c, it.label).
							FontSize(13.5).
							FontWeight(labelWeight(selected)).
							TextColor(ink).
							Grow(1).
							MinWidth(0).
							SingleLine()
						if it.id == pageSettings && settingsDirty {
							ui.Box(c).Size(7, 7).Radius(3.5).Background(p.accent).Shrink(0)
						} else if it.id == pageSettings && it.live {
							ui.Box(c).Size(7, 7).Radius(3.5).Background(p.good.dot).Shrink(0)
						} else if it.badge != "" {
							countPill(c, p, it.badge, selected)
						}
					})
					if btn.Clicked() && !disabled {
						target := it.id
						if s.activePage != target {
							if s.activePage == pageItemCodes && s.isManEditorDirty() {
								s.requestManAction(func() {
									s.navigateTo(target)
								})
							} else {
								s.navigateTo(target)
							}
						}
					}
				}
			})

			ui.Spacer(c)
		})
}

func (s *State) navigateTo(target string) {
	if s.updateBusy && target != s.activePage {
		return
	}
	prev := s.activePage
	if prev == target {
		return
	}
	s.activePage = target
	if prev == pageAnalysis && target != pageAnalysis {
		// Release memoized view tables and hydrated item rows while the
		// analysis screen is off-screen; returning re-hydrates the active view.
		// An expired report can no longer be re-fetched, so its rows stay.
		s.clearAnalysisDerived()
		if !s.analysisExpired {
			s.prunePeriodItems(map[string]bool{})
		}
	}
	switch target {
	case pageAnalysis:
		s.ensureActiveViewHydrated()
		if len(s.analysisHistory) == 0 {
			s.refreshHistory()
		}
		if prev == pageAccounts || prev == pageItemCodes {
			s.refreshProfiles()
			s.refreshManGroups()
			if s.analysisProfileID != "" && !s.analysisStoresLoading {
				s.loadAnalysisStores(true)
			}
		}
	case pageAccounts:
		if !s.accountWorkflowBusy() {
			s.refreshProfiles()
		}
	case pageItemCodes:
		s.refreshArticleNamesFromState()
		if !s.manBusy && s.manTransferKind == "" {
			s.refreshManGroups()
		}
	case pageExcel:
		if (prev == pageAccounts || prev == pageItemCodes) &&
			s.catalogEpoch > s.excelCatalogEpoch && s.excelScan != nil &&
			s.excelResult == nil && s.excelApplyResult == nil && !s.excelWorkflowBusy() {
			s.excelAccountRefreshNotice = true
			s.excelCatalogEpoch = s.catalogEpoch
		}
	}
}
