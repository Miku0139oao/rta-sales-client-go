package nativeui

import (
	"fmt"

	"github.com/egoist/mygo/ui"
)

const (
	sidebarWidth  float32 = 236
	topBarHeight  float32 = 64
	navItemHeight float32 = 42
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
	dark := resolveDark(s.settings.Theme, s.systemDark())
	darkness := progress(c.Root(), "theme", dark, themeMotion)
	p := fadedPalette(darkness)
	theme := fadedTheme(darkness)
	c.SetTheme(theme)

	if s.toastPending != "" {
		c.Toast(s.toastPending)
		s.toastPending = ""
	}

	root := ui.Row(c).Fill().AlignItems(ui.Stretch).Background(p.pageTop)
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
			LinearGradient(ui.LinearGradient{
				From:  p.pageTop,
				To:    p.pageBottom,
				Angle: 180,
				Start: 0.45,
				End:   1,
			}).
			Children(func() {
				s.renderHeader(c, p, dark)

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
							s.renderRelayPage(c, p)
						case pageSettings:
							s.renderSettingsPage(c, p)
						default:
							s.renderAnalysisPage(c, p)
						}
					})
			})
	})

	s.renderStorePickerModal(c, p)
	s.renderAccountModal(c, p)
	s.renderAccountDeleteDialog(c)
	s.renderClearDataDialog(c)
	s.renderManDeleteDialog(c)
}

func (s *State) pageTitle() string {
	switch s.activePage {
	case pageExcel:
		return s.tr("Excel 填表", "Excel Fill")
	case pageAccounts:
		return s.tr("帳號管理", "Accounts")
	case pageItemCodes:
		return s.tr("貨號群組", "Item Codes")
	case pageRelay:
		return "Relay"
	case pageSettings:
		return s.tr("設定", "Settings")
	default:
		return s.tr("銷售分析", "Sales Analysis")
	}
}

func (s *State) pageSubtitle() string {
	switch s.activePage {
	case pageExcel:
		return s.tr("掃描活頁簿、比對 RTA 銷售額與客數並另存寫入", "Scan workbooks, compare RTA sales and counts, and write a safe copy")
	case pageAccounts:
		return s.tr("密碼加密儲存於 Windows 認證管理員，清單順序決定優先權", "Credentials stored in Windows Credential Manager; order sets priority")
	case pageItemCodes:
		return s.tr("管理用於銷售分析重點追蹤的商品貨號群組", "Manage item-code prefix groups for focused sales analysis")
	case pageRelay:
		return s.tr("將本機 MCP 透過 Relay Server 發佈給 Copilot Studio、ChatGPT、Claude 等雲端 AI", "Publish the local MCP server through a Relay Server for Copilot Studio, ChatGPT, Claude and more")
	case pageSettings:
		return s.tr("外觀、查詢並發、MCP 伺服器與本機資料", "Appearance, query concurrency, MCP server, and local data")
	default:
		return s.tr("多門店銷售比較、類別佔比與商品明細洞察", "Multi-store sales comparison, category share, and product insights")
	}
}

func (s *State) renderHeader(c *ui.Context, p *palette, dark bool) {
	mcpRunning, mcpListen, _ := s.mcpHTTPStatus()
	ui.Row(c).
		FillWidth().
		Height(topBarHeight).
		Padding(0, 24, 0, 24).
		Gap(12).
		AlignItems(ui.Center).
		Background(p.bar).
		BorderWidth(0, 0, 1, 0).
		BorderColor(p.line).
		Shrink(0).
		Children(func() {
			ui.Column(c).MinWidth(0).Grow(1).Gap(1).Children(func() {
				ui.Text(c, s.pageTitle()).FontSize(19).Bold().TextColor(p.ink).SingleLine().Role(ui.RoleHeading)
				ui.Text(c, s.pageSubtitle()).FontSize(12.5).TextColor(p.muted).SingleLine()
			})

			if s.analysisBusy || s.excelBusy {
				ui.Row(c).
					Height(28).
					PaddingX(10).
					Gap(7).
					Radius(14).
					AlignItems(ui.Center).
					Background(p.info.background).
					Shrink(0).
					Children(func() {
						ui.Spinner(c)
						ui.Text(c, s.tr("查詢執行中…", "Query running…")).FontSize(12.5).FontWeight(600).TextColor(p.info.ink).NoWrap()
					})
			}

			if s.relayClientApplied != "" {
				statusPill(c, p.info, s.tr("Relay 連線中", "Via Relay"))
			}
			if relayRunning, relayListen, _, _ := s.relayStatus(); relayRunning {
				statusPill(c, p.good, fmt.Sprintf("Relay %s", relayListen))
			}
			if mcpRelay := s.mcpRelayStatus(); mcpRelay.Connected {
				statusPill(c, p.good, s.tr("MCP Relay 已連線", "MCP Relay live"))
			}

			if s.mcpSrv != nil {
				mcpOn := mcpRunning
				label := "MCP"
				if mcpRunning {
					label = fmt.Sprintf("MCP %s", mcpListen)
				}
				ui.Row(c).
					Height(32).
					Padding(0, 8, 0, 10).
					Gap(8).
					Radius(8).
					AlignItems(ui.Center).
					Background(p.field).
					Border(1, p.line).
					Shrink(0).
					Children(func() {
						dotColor := p.muted.Alpha(0.6)
						if mcpRunning {
							dotColor = p.good.dot
						}
						ui.Box(c).Size(7, 7).Radius(3.5).Background(dotColor).Shrink(0)
						ui.Text(c, label).FontSize(12.5).FontWeight(500).TextColor(p.body).NoWrap()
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
			if softButton(c, p, langLabel, nil, false).Height(32).PaddingX(11).Clicked() {
				if s.settings.Locale == "en" {
					s.settings.Locale = "zh-TW"
				} else {
					s.settings.Locale = "en"
				}
				s.persistSettings()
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
		{id: pageRelay, icon: iconRelay, label: "Relay", live: relayLive},
		{id: pageSettings, icon: iconSettings, label: s.tr("設定", "Settings")},
	}
	if len(s.profiles) > 0 {
		items[2].badge = fmt.Sprint(len(s.profiles))
	}
	if len(s.manGroups) > 0 {
		items[3].badge = fmt.Sprint(len(s.manGroups))
	}
	if relayLive {
		items[4].badge = "ON"
	}

	activeIdx := 0
	for i, it := range items {
		if it.id == s.activePage {
			activeIdx = i
			break
		}
	}

	ui.Column(c).
		Width(sidebarWidth).
		FillHeight().
		Gradient(p.railTop, p.railBottom, 180).
		BorderWidth(0, 1, 0, 0).
		BorderColor(p.line).
		Shrink(0).
		Children(func() {
			// Brand header aligned to the top bar height.
			ui.Row(c).
				FillWidth().
				Height(topBarHeight).
				Padding(0, 18, 0, 20).
				Gap(10).
				AlignItems(ui.Center).
				BorderWidth(0, 0, 1, 0).
				BorderColor(p.line.Alpha(0.65)).
				Children(func() {
					brandLogo(c, p)
					ui.Text(c, s.tr("RTA 銷售分析", "RTA Sales")).
						FontSize(17.5).
						Bold().
						TextColor(p.ink).
						SingleLine()
				})

			ui.Text(c, s.tr("工作區", "WORKSPACE")).
				FontSize(12.5).
				FontWeight(600).
				TextColor(p.muted).
				Padding(20, 22, 8, 22)

			// Sliding-pill navigation rail.
			nav := ui.Column(c).FillWidth().PaddingX(12).Gap(navItemGap)
			pillY := nav.AnimateTo("pill", float32(activeIdx)*(navItemHeight+navItemGap), pillMotion)
			nav.Draw(func(pt *ui.Painter, r ui.Rect) {
				pt.Fill(ui.Rect{X: r.X + 12, Y: r.Y + pillY, W: r.W - 24, H: navItemHeight}, p.navActive, 12)
			}).Children(func() {
				for i, it := range items {
					selected := i == activeIdx
					btn := pressable(ui.ButtonBase(c.Key("nav-"+it.id)), 0.98).
						Label(it.label).
						FillWidth().
						Height(navItemHeight).
						Padding(0, 12, 0, 14).
						Gap(12).
						Radius(12).
						Justify(ui.Start).
						AlignItems(ui.Center)
					hov := progress(btn, "hover", btn.Hovered() && !selected, fadeMotion)
					sel := progress(btn, "selected", selected, fadeMotion)
					btn.Background(p.hover.Alpha(hov))
					ink := p.body.Mix(p.accentInk, sel)
					btn.Children(func() {
						ui.Icon(c, it.icon).Size(19, 19).TextColor(ink).Shrink(0)
						ui.Text(c, it.label).
							FontSize(14.5).
							FontWeight(labelWeight(selected)).
							TextColor(ink).
							Grow(1).
							MinWidth(0).
							SingleLine()
						if it.live && it.badge != "" {
							statusPill(c, p.good, it.badge)
						} else if it.badge != "" {
							countPill(c, p, it.badge, selected)
						}
					})
					if btn.Clicked() {
						if s.activePage != it.id {
							s.activePage = it.id
							if it.id == pageAnalysis && len(s.analysisHistory) == 0 {
								s.refreshHistory()
							}
						}
					}
				}
			})

			ui.Spacer(c)
		})
}
