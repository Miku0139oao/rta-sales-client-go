package nativeui

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/Miku0139oao/rta-sales-client-go/desktop"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func (s *State) renderRelayPage(c *ui.Context, p *palette) {
	running, listen, _, lastErr := s.relayStatus()
	check := s.remoteRelayCheckStatus()
	mcp := s.mcpRelayStatus()

	ui.Scroll(c).Fill().Padding(24, 28, 32, 28).Children(func() {
		ui.Column(c).MaxWidth(900).FillWidth().Gap(18).Children(func() {
			// Live status KPIs
			mcpLabel := s.tr("已停止", "Stopped")
			mcpSub := s.tr("尚未連線至 Relay Server", "Not connected to a Relay Server")
			mcpBadge := ""
			mcpTone := p.info
			if mcp.Running {
				mcpLabel = s.tr("連線中…", "Connecting…")
				mcpSub = s.mcpRelayURLInput
				mcpTone = p.info
			}
			if mcp.Connected {
				mcpLabel = s.tr("已連線", "Connected")
				mcpBadge = "LIVE"
				mcpTone = p.good
			}
			tunnelID := mcp.TunnelID
			if tunnelID == "" {
				tunnelID = "—"
			}
			statusLabel := s.tr("已停止", "Stopped")
			statusSub := s.tr("尚未監聽連接埠", "Not listening")
			statusBadge := ""
			statusTone := p.good
			if running {
				statusLabel = s.tr("運作中", "Running")
				statusSub = "http://" + listen
				statusBadge = s.tr("執行中", "LIVE")
			}
			ui.Row(c).FillWidth().Gap(16).AlignItems(ui.Stretch).Wrap().Children(func() {
				kpiMetricCard(c, p, iconShield, s.tr("MCP Relay 狀態", "MCP Relay"), mcpLabel, mcpSub, mcpBadge, mcpTone, nil)
				kpiMetricCard(c, p, iconActivity, s.tr("MCP 通道 ID", "MCP Tunnel ID"), tunnelID, s.tr("公開 URL 見下方", "Public URL below"), "", p.info, nil)
				kpiMetricCard(c, p, iconServer, s.tr("本機 RTA Relay", "Local RTA Relay"), statusLabel, statusSub, statusBadge, statusTone, nil)
			})

			// MCP Relay (public tunnel exposing the local MCP server)
			surfaceCard(c, p).FillWidth().Padding(20, 24, 20, 24).Gap(14).Children(func() {
				cardHeader(c, p,
					s.tr("MCP Relay（本機 MCP 對外通道）", "MCP Relay (Public Tunnel for Local MCP)"),
					s.tr("透過 WebSocket 將本機 MCP 發佈為公開 HTTPS 網址，讓 Copilot Studio、ChatGPT、Claude 等雲端 AI 直接加入，無需開埠。", "Publishes the local MCP server over an outbound WebSocket as a public HTTPS URL for Copilot Studio, ChatGPT and Claude — no port forwarding needed."),
					func() {
						if mcp.Connected {
							statusPill(c, p.good, s.tr("已連線", "Connected"))
						} else if mcp.Running {
							statusPill(c, p.info, s.tr("連線中…", "Connecting…"))
						} else {
							statusPill(c, tone{p.field, p.muted, p.muted}, s.tr("未啟動", "Off"))
						}
					},
				)
				ui.Box(c).FillWidth().Height(1).Background(p.line)

				formRow(c, p, s.tr("Relay Server URL", "Relay Server URL"), 150, func() {
					ui.TextInput(c.Key("mcp-relay-url"), &s.mcpRelayURLInput).Placeholder("https://mcp.rtasales.com").Grow(1).Disabled(mcp.Running)
				})
				formRow(c, p, s.tr("Connect Key（選填）", "Connect Key (optional)"), 150, func() {
					ui.TextInput(c.Key("mcp-relay-key"), &s.mcpRelayKeyInput).Placeholder(s.tr("Relay 設定 --connect-key 時填寫", "Required only when the Relay sets --connect-key")).Grow(1).Disabled(mcp.Running)
				})

				ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
					ui.Text(c, fmt.Sprintf("%s %s", s.tr("本機 MCP 上游：", "Local MCP upstream:"), strings.TrimSpace(s.settings.MCPHTTPAddr))).FontSize(12.5).TextColor(p.muted).SingleLine()
					ui.Spacer(c)
					if mcp.Running {
						if dangerButton(c, p, s.tr("停止 MCP Relay", "Stop MCP Relay"), iconStop, false).Clicked() {
							s.StopMCPRelay()
						}
					} else {
						if softButton(c, p, s.tr("重設通道 ID", "Reset Tunnel ID"), iconRefresh, false).Clicked() {
							s.ResetMCPTunnelCredentials()
						}
						if primaryButton(c, p, s.tr("啟動 MCP Relay", "Start MCP Relay"), iconPlay, false).Clicked() {
							s.StartMCPRelay(s.mcpRelayURLInput, s.mcpRelayKeyInput)
						}
					}
				})

				if mcp.Connected && mcp.PublicURL != "" {
					ui.Column(c).FillWidth().Padding(14, 16, 14, 16).Radius(12).Background(p.codeBg).Border(1, p.line).Gap(8).Children(func() {
						ui.Text(c, s.tr("公開 MCP URL（貼到 AI 服務的 MCP 伺服器設定）", "Public MCP URL (paste into your AI service's MCP server settings)")).FontSize(12.5).Bold().TextColor(p.ink)
						codeStrip(c, p, mcp.PublicURL)
						ui.Text(c, s.tr("Microsoft Copilot Studio／ChatGPT／Claude：新增遠端 MCP 伺服器，傳輸選 Streamable HTTP，驗證選 OAuth（自動探索）。若設定頁有設定存取 Token，授權同意頁需輸入該 Token 作為 PIN；也可作為 API Key 直接填在 Authorization: Bearer。", "Microsoft Copilot Studio / ChatGPT / Claude: add a remote MCP server with Streamable HTTP transport and OAuth (auto-discovery). If an access token is configured in Settings, enter it as the PIN on the consent page; it also works directly as an API key in Authorization: Bearer.")).FontSize(12.5).TextColor(p.muted)
					})
				}
				if mcp.Err != "" {
					errTone := p.bad
					if mcp.Running && !mcp.Connected {
						errTone = p.warn
					}
					noticeBannerTone(c, p, errTone, iconAlert, mcp.Err)
				}
				ui.Text(c, s.tr("需要已部署的 Relay Server（cmd/rta-relay，部署方式見 docs/public-mcp-relay.md）。啟動時會自動開啟本機 HTTP MCP 伺服器（設定頁的位址／Token）。", "Requires a deployed Relay Server (cmd/rta-relay; see docs/public-mcp-relay.md). Starting the tunnel also starts the local HTTP MCP server using the address and token from Settings.")).FontSize(12).TextColor(p.muted)
			})

			// Local built-in relay server card
			surfaceCard(c, p).FillWidth().Padding(20, 24, 20, 24).Gap(14).Children(func() {
				cardHeader(c, p,
					s.tr("本機內建 RTA 中繼伺服器（網頁版用）", "Local Built-in RTA Relay Server (for the web app)"),
					s.tr("重用 desktop.NewWebServer()，僅代理白名單 RTA 端點與短期記憶體 Cookie，不儲存報表或密碼。", "Uses desktop.NewWebServer(). Relays only allowlisted RTA endpoints with in-memory short-lived cookies; never stores reports or passwords."),
					nil,
				)
				ui.Box(c).FillWidth().Height(1).Background(p.line)

				formRow(c, p, s.tr("監聽位址", "Listen Address"), 128, func() {
					ui.TextInput(c.Key("relay-listen"), &s.relayListenInput).Placeholder("127.0.0.1:8787").Width(220).Disabled(running)
					ui.Spacer(c)
					if running {
						if softButton(c, p, s.tr("連線至此本機 Relay", "Use this local Relay"), iconRelay, false).Clicked() {
							s.relayRemoteInput = "http://" + listen
							s.relayEnabledInput = true
							s.applyRelayClientConfig()
						}
						if iconActionButton(c, p, s.tr("重新整理狀態", "Refresh"), iconRefresh, false).Clicked() {
							// Triggers rebuild to sample Stats().
						}
						if dangerButton(c, p, s.tr("停止 Relay", "Stop Relay"), iconStop, false).Clicked() {
							s.StopRelay()
						}
					} else {
						if primaryButton(c, p, s.tr("啟動 Relay", "Start Relay"), iconPlay, false).Clicked() {
							s.StartRelay(s.relayListenInput, s.relayStaticInput)
						}
					}
				})

				formRow(c, p, s.tr("靜態網頁目錄", "Static Web Dir"), 128, func() {
					ui.TextInput(c.Key("relay-static"), &s.relayStaticInput).Placeholder(s.tr("選填（留空僅提供 /api 中繼）", "Optional (blank = API relay only)")).Grow(1).Disabled(running)
					if softButton(c, p, s.tr("選擇", "Browse"), iconFolder, running).Clicked() {
						s.pickRelayStaticDir()
					}
				})

				if host, _, err := net.SplitHostPort(strings.TrimSpace(s.relayListenInput)); err == nil && !isLoopbackHost(host) {
					noticeBannerTone(c, p, p.warn, iconAlert, s.tr("警告：非本機 loopback 位址請務必置於 HTTPS 反向代理後方。", "Warning: non-loopback addresses must be placed behind an HTTPS reverse proxy."))
				}
				if lastErr != "" {
					noticeBannerTone(c, p, p.bad, iconAlert, lastErr)
				}
				if s.relayMsg != "" {
					noticeBannerTone(c, p, p.good, iconCheck, s.relayMsg)
				}

				if running {
					ui.Column(c).FillWidth().Padding(14, 16, 14, 16).Radius(12).Background(p.codeBg).Border(1, p.line).Gap(8).Children(func() {
						ui.Text(c, s.tr("可用端點", "Endpoints")).FontSize(13).Bold().TextColor(p.ink)
						endpoints := []struct{ method, path string }{
							{"GET", "/api/health"},
							{"GET", "/api/rta/challenge"},
							{"POST", "/api/rta/session"},
							{"POST", "/api/rta/request"},
							{"DELETE", "/api/rta/lane/{id}"},
						}
						for _, ep := range endpoints {
							ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
								methodBadge(c, p, ep.method)
								ui.Text(c, fmt.Sprintf("http://%s%s", listen, ep.path)).FontSize(13).TextColor(p.body).SingleLine()
							})
						}
					})
				}
			})

			// Client connection to a Relay Server card
			surfaceCard(c, p).FillWidth().Padding(20, 24, 20, 24).Gap(14).Children(func() {
				cardHeader(c, p,
					s.tr("連線到 Relay Server（客戶端路由）", "Connect to Relay Server"),
					s.tr("啟用後，桌面版 UI 與 MCP Server 的所有 RTA 查詢、登入與驗證碼皆會透過此 Relay Server 轉發（自動處理 PoW 與 Session Cookie）。", "When enabled, all RTA logins and queries from both the desktop UI and MCP server route through this Relay Server (handles PoW and session cookies automatically)."),
					func() {
						if s.relayClientApplied != "" {
							statusPill(c, p.info, s.tr("已啟用 Relay 路由", "Relay routing ON"))
						} else {
							statusPill(c, tone{p.field, p.muted, p.muted}, s.tr("直連 RTA", "Direct RTA"))
						}
					},
				)
				ui.Box(c).FillWidth().Height(1).Background(p.line)

				if ui.Checkbox(c, &s.relayEnabledInput, s.tr("透過 Relay Server 連線 RTA", "Route RTA requests through Relay Server")).Changed() {
					s.applyRelayClientConfig()
				}

				formRow(c, p, s.tr("Relay URL", "Relay URL"), 128, func() {
					ui.TextInput(c.Key("relay-remote"), &s.relayRemoteInput).Placeholder("https://rtasales.com or http://127.0.0.1:8787").Grow(1)
					if softButton(c, p, s.tr("套用並儲存", "Apply & Save"), iconCheck, false).Clicked() {
						s.applyRelayClientConfig()
					}
					if check.Busy {
						ui.Spinner(c)
					} else {
						if primaryButton(c, p, s.tr("測試連線", "Test Health"), iconActivity, false).Clicked() {
							s.CheckRemoteRelay(s.relayRemoteInput)
						}
					}
				})

				if s.relayClientApplied != "" {
					ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
						ui.Text(c, s.tr("目前生效：", "Active route:")).FontSize(13).TextColor(p.muted)
						ui.Text(c, s.relayClientApplied).FontSize(13).FontWeight(600).TextColor(p.accentInk)
					})
				}
				if check.Err != "" {
					noticeBannerTone(c, p, p.bad, iconAlert, check.Err)
				}
				if check.HasRes {
					colors := p.good
					ic := iconCheck
					if !check.OK {
						colors = p.warn
						ic = iconAlert
					}
					noticeBannerTone(c, p, colors, ic, check.Summary)
				}
			})
		})
	})
}

func (s *State) relayStatus() (bool, string, desktop.WebServerStats, string) {
	s.relayMu.Lock()
	srv := s.relayServer
	running := s.relayRunning
	listen := s.relayListen
	lastErr := s.relayErr
	s.relayMu.Unlock()
	var stats desktop.WebServerStats
	if srv != nil {
		stats = srv.Stats()
	}
	return running, listen, stats, lastErr
}

// StartRelay starts the built-in RTA relay server (desktop.NewWebServer).
func (s *State) StartRelay(addr, staticDir string) {
	addr = strings.TrimSpace(addr)
	if addr == "" {
		addr = "127.0.0.1:8787"
	}
	if _, _, err := net.SplitHostPort(addr); err != nil {
		s.relayMu.Lock()
		s.relayErr = s.tr("監聽位址格式無效，請使用 host:port（例如 127.0.0.1:8787）", "Invalid listen address; use host:port (e.g. 127.0.0.1:8787)")
		s.relayMu.Unlock()
		return
	}
	staticDir = strings.TrimSpace(staticDir)

	s.relayMu.Lock()
	if s.relayRunning {
		s.relayMu.Unlock()
		return
	}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		s.relayErr = err.Error()
		s.relayMu.Unlock()
		s.update(func() {})
		return
	}
	webSrv := desktop.NewWebServer()
	webSrv.Static = staticDir
	httpSrv := &http.Server{
		Addr:              ln.Addr().String(),
		Handler:           webSrv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       2 * time.Minute,
		WriteTimeout:      2 * time.Minute,
		IdleTimeout:       120 * time.Second,
	}
	s.relayServer = webSrv
	s.relayHTTP = httpSrv
	s.relayListen = ln.Addr().String()
	s.relayRunning = true
	s.relayErr = ""
	s.relayMsg = s.tr("本機 Relay 已啟動", "Local Relay started")
	s.relayMu.Unlock()

	s.settings.RelayListenAddr = addr
	s.settings.RelayStaticDir = staticDir
	s.persistSettings()

	go func() {
		serveErr := httpSrv.Serve(ln)
		_ = webSrv.Close()
		s.relayMu.Lock()
		s.relayRunning = false
		s.relayHTTP = nil
		s.relayServer = nil
		if serveErr != nil && serveErr != http.ErrServerClosed {
			s.relayErr = serveErr.Error()
		}
		s.relayMu.Unlock()
		s.update(func() {})
	}()
	s.update(func() {})
}

// StopRelay gracefully shuts down the built-in RTA relay server.
func (s *State) StopRelay() {
	s.relayMu.Lock()
	httpSrv := s.relayHTTP
	webSrv := s.relayServer
	s.relayHTTP = nil
	s.relayServer = nil
	s.relayRunning = false
	s.relayMsg = ""
	s.relayMu.Unlock()
	if webSrv != nil {
		_ = webSrv.Close()
	}
	if httpSrv != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = httpSrv.Shutdown(ctx)
	}
	s.update(func() {})
}

func (s *State) pickRelayStaticDir() {
	s.runAsync(func() {
		dirs, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:    s.win,
			Title:     s.tr("選擇靜態網頁資料夾", "Choose static web folder"),
			Directory: true,
		})
		if err != nil || len(dirs) == 0 || dirs[0] == "" {
			return
		}
		s.update(func() {
			s.relayStaticInput = dirs[0]
		})
	})
}

func validateRelayOriginURL(raw string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return "", fmt.Errorf("invalid relay URL: expected http(s)://host[:port]")
	}
	return strings.TrimRight(u.String(), "/"), nil
}

func (s *State) applyRelayClientConfig() {
	if !s.relayEnabledInput {
		_ = desktop.SetRelayURL(s.app, "")
		s.relayClientApplied = ""
		s.settings.RelayClientEnabled = false
		if clean, err := desktop.ValidateRelayURL(s.relayRemoteInput); err == nil && clean != "" {
			s.relayRemoteInput = clean
			s.settings.RelayRemoteURL = clean
		}
		s.persistSettings()
		s.setRelayCheck(func() { s.relayCheckErr = "" })
		s.toast(s.tr("已切換回直連 RTA", "Switched back to direct RTA"))
		return
	}
	clean, err := desktop.ValidateRelayURL(s.relayRemoteInput)
	if err != nil || clean == "" {
		s.setRelayCheck(func() {
			s.relayCheckErr = s.tr("請輸入有效的 Relay URL（http:// 或 https://）", "Enter a valid Relay URL (http:// or https://)")
			s.relayCheckHasRes = false
		})
		return
	}
	if err := desktop.SetRelayURL(s.app, clean); err != nil {
		s.setRelayCheck(func() {
			s.relayCheckErr = err.Error()
			s.relayCheckHasRes = false
		})
		return
	}
	s.relayRemoteInput = clean
	s.relayClientApplied = clean
	s.settings.RelayRemoteURL = clean
	s.settings.RelayClientEnabled = true
	s.persistSettings()
	s.setRelayCheck(func() { s.relayCheckErr = "" })
	s.toast(s.tr("已啟用 Relay 連線：", "Relay routing enabled: ") + clean)
}

// CheckRemoteRelay probes GET <baseURL>/api/health with a short timeout.
func (s *State) CheckRemoteRelay(rawURL string) {
	clean, err := validateRelayOriginURL(rawURL)
	if err != nil {
		s.setRelayCheck(func() {
			s.relayCheckErr = err.Error()
			s.relayCheckHasRes = false
		})
		return
	}
	s.relayRemoteInput = clean
	s.setRelayCheck(func() {
		s.relayCheckBusy = true
		s.relayCheckErr = ""
		s.relayCheckHasRes = false
	})

	s.runAsync(func() {
		start := time.Now()
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, clean+"/api/health", nil)
		if err != nil {
			s.queueRelayCheck(func() {
				s.relayCheckBusy = false
				s.relayCheckErr = err.Error()
			})
			return
		}
		resp, err := http.DefaultClient.Do(req)
		elapsed := time.Since(start).Milliseconds()
		if err != nil {
			s.queueRelayCheck(func() {
				s.relayCheckBusy = false
				s.relayCheckErr = fmt.Sprintf("%s (%dms): %v", s.tr("連線失敗", "Connection failed"), elapsed, err)
			})
			return
		}
		defer resp.Body.Close()
		var body struct {
			OK bool `json:"ok"`
		}
		_ = json.NewDecoder(resp.Body).Decode(&body)
		ok := resp.StatusCode == http.StatusOK && body.OK
		s.queueRelayCheck(func() {
			s.relayCheckBusy = false
			s.relayCheckHasRes = true
			s.relayCheckOK = ok
			s.relayCheckSummary = fmt.Sprintf("HTTP %d · ok=%t · %dms (%s/api/health)", resp.StatusCode, body.OK, elapsed, clean)
		})
	})
}

func isLoopbackHost(host string) bool {
	if host == "" || host == "localhost" || host == "127.0.0.1" || host == "::1" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
