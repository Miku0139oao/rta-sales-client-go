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

// renderMCPRelaySection renders the multi-session MCP Relay tunnel controls
// inside Settings > MCP & Relay.
func (s *State) renderMCPRelaySection(c *ui.Context, p *palette) {
	mcp := s.mcpRelayStatus()

	statusLabel := s.tr("未啟動", "Stopped")
	statusDot, statusInk := p.muted.Alpha(0.55), p.muted
	if mcp.Connected {
		if len(mcp.Sessions) > 1 {
			connected := 0
			for _, sess := range mcp.Sessions {
				if sess.Connected {
					connected++
				}
			}
			statusLabel = fmt.Sprintf(s.tr("已連線 %d/%d", "%d/%d connected"), connected, len(mcp.Sessions))
		} else {
			statusLabel = s.tr("已連線", "Connected")
		}
		statusDot, statusInk = p.good.dot, p.good.ink
	} else if mcp.Running {
		statusLabel = s.tr("連線中…", "Connecting…")
		statusDot, statusInk = p.info.dot, p.info.ink
	}

	surfaceCard(c, p).FillWidth().Padding(18, 22, 18, 22).Gap(14).Children(func() {
		sectionHeader(c, p,
			s.tr("MCP 對外通道（Relay）", "MCP Public Tunnel (Relay)"),
			s.tr("透過公開 Relay（mcp.rtasales.com）或自架 Relay，讓 Copilot Studio、ChatGPT 或 Claude 連到這台電腦。可同時綁定多個 Session，各自有獨立的配對碼。", "Connect Copilot Studio, ChatGPT, or Claude to this computer through the public relay (mcp.rtasales.com) or a self-hosted relay. Bind multiple sessions at once, each with its own pairing code."),
			func() {
				ui.Row(c).Gap(12).AlignItems(ui.Center).Shrink(0).Children(func() {
					inlineStatusDot(c, statusDot, statusInk, statusLabel)
					if mcp.Running {
						if dangerButton(c.Key("mcp-relay-stop"), p, s.tr("停止連線", "Stop"), iconStop, false).Clicked() {
							s.StopMCPRelay()
						}
					} else {
						if primaryButton(c.Key("mcp-relay-start"), p, s.tr("啟動連線", "Start"), iconPlay, false).Clicked() {
							s.StartMCPRelay(s.mcpRelayURLInput, s.mcpRelayKeyInput)
						}
					}
				})
			},
		)

		// Connected: one shared Public MCP URL for every session.
		if mcp.Connected && mcp.PublicURL != "" {
			ui.Box(c).FillWidth().Height(1).Background(p.subtleLine)
			ui.Column(c).FillWidth().Gap(8).Children(func() {
				ui.Column(c).FillWidth().Gap(4).Children(func() {
					ui.Text(c, s.tr("公開 MCP URL（所有 Session 共用）", "Public MCP URL (shared by all sessions)")).FontSize(12).FontWeight(600).TextColor(p.muted)
					ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Padding(8, 10, 8, 12).Radius(8).Background(p.codeBg).Border(1, p.subtleLine).Children(func() {
						ui.Text(c, mcp.PublicURL).FontSize(13).FontWeight(500).TextColor(p.ink).Grow(1).MinWidth(0).SingleLine()
						if softButton(c.Key("mcp-relay-copy-url"), p, s.tr("複製 URL", "Copy URL"), nil, false).Height(28).PaddingX(11).Clicked() {
							mygo.Clipboard.WriteText(mcp.PublicURL)
							s.toast(s.tr("已複製公開 MCP URL", "Public MCP URL copied"))
						}
					})
				})
				ui.Text(c, s.tr("在 AI 用戶端的登入頁選擇要連線的 Session，並輸入該 Session 的配對碼即可完成授權。", "On the AI client's login page, pick the session to connect and enter its pairing code to authorize.")).
					FontSize(12.5).TextColor(p.body)
			})
		}

		ui.Box(c).FillWidth().Height(1).Background(p.subtleLine)

		// Bound sessions (each connects as its own relay tunnel)
		ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
				ui.Text(c, s.tr("本機 Session", "Local sessions")).FontSize(13.5).Bold().TextColor(p.ink).Role(ui.RoleHeading)
				ui.Text(c, s.tr("每個 Session 在登入頁各有一組配對碼，可分別授權給不同的 AI 連線。", "Each session appears separately on the login page with its own pairing code and can authorize a different AI connection.")).FontSize(12).TextColor(p.muted)
			})
			if len(mcp.Sessions) < maxMCPTunnelSessions {
				if softButton(c.Key("mcp-relay-add-session"), p, s.tr("新增 Session", "Add session"), iconPlus, false).Clicked() {
					s.AddMCPTunnelSession()
				}
			}
		})

		if len(mcp.Sessions) == 0 {
			ui.Column(c).FillWidth().Padding(14, 16, 14, 16).Radius(8).Background(p.cardInner).Border(1, p.subtleLine).Gap(4).Children(func() {
				ui.Text(c, s.tr("尚未建立 Session", "No sessions yet")).FontSize(13).FontWeight(600).TextColor(p.ink)
				ui.Text(c, s.tr("按「啟動連線」時會自動建立第一個 Session 與配對碼。", "Starting the connection creates the first session and pairing code automatically.")).FontSize(12).TextColor(p.muted)
			})
		}
		for _, sess := range mcp.Sessions {
			s.renderMCPRelaySessionCard(c, p, sess, len(mcp.Sessions))
		}

		// Relay-wide error (invalid URL, missing MCP server, ...)
		if mcp.ConfigErr != "" {
			noticeBannerTone(c, p, p.bad, iconAlert, mcp.ConfigErr)
		}

		ui.Box(c).FillWidth().Height(1).Background(p.subtleLine)

		// Expandable quick guide for cloud AI clients
		disclosureRow(c, p, "mcp-relay-guide", &s.mcpGuideExpanded, s.tr("如何加入 Copilot Studio / ChatGPT / Claude", "How to add to Copilot Studio / ChatGPT / Claude"), func() {
			ui.Text(c, s.tr("1. 新增遠端 MCP 伺服器，貼上上方公開 MCP URL。", "1. Add a remote MCP server and paste the Public MCP URL above.")).FontSize(12.5).TextColor(p.body)
			ui.Text(c, s.tr("2. 傳輸方式選 Streamable HTTP，驗證選 OAuth（自動探索）。", "2. Select Streamable HTTP transport and OAuth (auto-discovery).")).FontSize(12.5).TextColor(p.body)
			ui.Text(c, s.tr("3. 跳轉到登入頁時輸入上方該 Session 的配對碼後按核准；登入頁不會列出裝置名稱。", "3. On the login page enter the session's pairing code from above and approve; the login page never lists device names.")).FontSize(12.5).TextColor(p.body)
			ui.Text(c, s.tr("若下方有設定存取 Token，授權同意頁需輸入該 Token 作為 PIN；也可直接填在 Authorization: Bearer。", "If you set a Bearer Token below, enter it as the PIN on the consent page (or pass it as Authorization: Bearer).")).FontSize(12).TextColor(p.muted)
		})

		// Expandable advanced connection settings (Relay URL, Connect Key)
		disclosureRow(c, p, "mcp-relay-adv", &s.mcpAdvancedExpanded, s.tr("進階設定（Relay URL、Connect Key）", "Advanced settings (Relay URL, Connect Key)"), func() {
			formRow(c, p, s.tr("Relay Server URL", "Relay Server URL"), 156, func() {
				ui.TextInput(c.Key("mcp-relay-url"), &s.mcpRelayURLInput).Placeholder("https://mcp.rtasales.com").Height(36).Grow(1).Disabled(mcp.Running)
			})
			ui.Column(c).FillWidth().Gap(3).Children(func() {
				formRow(c, p, s.tr("Connect Key（選填）", "Connect Key (optional)"), 156, func() {
					ui.TextInput(c.Key("mcp-relay-key"), &s.mcpRelayKeyInput).Placeholder(s.tr("公開 Relay 免填", "Not needed for the public relay")).Height(36).Grow(1).Disabled(mcp.Running)
				})
				ui.Text(c, s.tr("公開 Relay（mcp.rtasales.com）不需要 Connect Key；只有自架且設定 --connect-key 的 Relay 才需填寫，或放在應用程式資料夾的 mcp-relay-connect-key 檔案。", "The public relay (mcp.rtasales.com) needs no Connect Key; only self-hosted relays that set --connect-key require one, or put it in the mcp-relay-connect-key file in the app data folder.")).
					FontSize(11.5).TextColor(p.muted)
			})
			ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Wrap().Children(func() {
				ui.Text(c, fmt.Sprintf("%s %s", s.tr("上游：", "Upstream:"), strings.TrimSpace(s.settings.MCPHTTPAddr))).FontSize(12).TextColor(p.muted)
				ui.Text(c, fmt.Sprintf("%s %d / %d", s.tr("Session 數：", "Sessions:"), len(mcp.Sessions), maxMCPTunnelSessions)).FontSize(12).TextColor(p.muted)
				ui.Spacer(c)
			})
			ui.Text(c, s.tr("啟動通道時會自動開啟本機 HTTP MCP 伺服器。每個 Session 使用自己的通道 ID 與配對碼；重新產生或移除後，舊配對碼與已發出的 token 會失效。自架 Relay 細節請參考專案說明文件（docs/public-mcp-relay.md）。", "Starting the tunnel also starts the local HTTP MCP server. Each session uses its own tunnel ID and pairing code; regenerating or removing one invalidates its old code and issued tokens. Self-hosting details live in docs/public-mcp-relay.md.")).
				FontSize(11.5).TextColor(p.muted)
		})
	})
}

// renderMCPRelaySessionCard renders one bound relay session: its online state,
// tunnel id, pairing code and per-session actions.
func (s *State) renderMCPRelaySessionCard(c *ui.Context, p *palette, sess mcpRelaySessionStatus, total int) {
	dotColor, dotInk, stateLabel := p.muted.Alpha(0.55), p.muted, s.tr("未連線", "Offline")
	if sess.Connected {
		dotColor, dotInk, stateLabel = p.good.dot, p.good.ink, s.tr("已連線", "Connected")
	} else if sess.Running {
		dotColor, dotInk, stateLabel = p.info.dot, p.info.ink, s.tr("連線中…", "Connecting…")
	}
	keyPrefix := "mcp-sess-" + sess.ID + "-"
	ui.Column(c).FillWidth().Gap(8).Padding(12, 14, 12, 14).Radius(9).Background(p.cardInner).Border(1, p.subtleLine).Children(func() {
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			inlineStatusDot(c, dotColor, dotInk, stateLabel)
			ui.Text(c, sess.Name).FontSize(13).FontWeight(600).TextColor(p.ink).Grow(1).MinWidth(0).SingleLine()
			if iconActionButton(c.Key(keyPrefix+"reset"), p, s.tr("重新產生配對碼（舊配對碼與 token 會失效）", "Regenerate pairing code (old code and tokens stop working)"), iconRefresh, false).Clicked() {
				s.ResetMCPTunnelSession(sess.ID)
			}
			if total > 1 {
				if iconActionButton(c.Key(keyPrefix+"remove"), p, s.tr("移除此 Session", "Remove this session"), iconTrash, false).Clicked() {
					s.RemoveMCPTunnelSession(sess.ID)
				}
			}
		})
		if sess.PairingCode != "" {
			ui.Column(c).FillWidth().Gap(4).Children(func() {
				ui.Text(c, s.tr("Session 配對碼", "Session Pairing Code")).FontSize(11.5).FontWeight(600).TextColor(p.muted)
				ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Padding(8, 10, 8, 14).Radius(8).Background(p.codeBg).Border(1, p.subtleLine).Children(func() {
					ui.Text(c, sess.PairingCode).FontSize(18).Bold().TextColor(p.ink).Grow(1).MinWidth(0).SingleLine().FontFeatures("tnum").LetterSpacing(1.2)
					if softButton(c.Key(keyPrefix+"copy"), p, s.tr("複製配對碼", "Copy code"), nil, false).Height(28).PaddingX(11).Clicked() {
						mygo.Clipboard.WriteText(sess.PairingCode)
						s.toast(s.tr("已複製配對碼", "Pairing code copied"))
					}
				})
			})
		}
		ui.Text(c, fmt.Sprintf("%s %s", s.tr("通道 ID：", "Tunnel ID:"), sess.ID)).FontSize(11.5).TextColor(p.muted).SingleLine()
		if sess.Err != "" {
			errTone := p.bad
			if sess.Running && !sess.Connected {
				errTone = p.warn
			}
			noticeBannerTone(c, p, errTone, iconAlert, sess.Err)
		}
	})
}

// renderAdvancedRelaySection renders the local built-in RTA relay server and
// Relay Server client routing controls under Settings > Advanced.
func (s *State) renderAdvancedRelaySection(c *ui.Context, p *palette) {
	running, listen, _, lastErr := s.relayStatus()
	check := s.remoteRelayCheckStatus()

	// Local built-in RTA relay server
	surfaceCard(c, p).FillWidth().Padding(18, 22, 18, 22).Gap(14).Children(func() {
		sectionHeader(c, p,
			s.tr("本機 RTA 中繼伺服器", "Local RTA Relay Server"),
			s.tr("供網頁版在本機透過 /api 中繼呼叫 RTA。", "Relays allowlisted RTA endpoints for the web app."),
			func() {
				if running {
					inlineStatusDot(c, p.good.dot, p.good.ink, s.tr("運作中", "Running"))
				} else {
					inlineStatusDot(c, p.muted.Alpha(0.55), p.muted, s.tr("已停止", "Stopped"))
				}
			},
		)
		ui.Box(c).FillWidth().Height(1).Background(p.subtleLine)

		formRow(c, p, s.tr("監聽位址", "Listen Address"), 156, func() {
			ui.TextInput(c.Key("relay-listen"), &s.relayListenInput).Placeholder("127.0.0.1:8787").Width(210).Disabled(running)
			ui.Spacer(c)
			if running {
				if softButton(c.Key("relay-use-local"), p, s.tr("連線至此本機 Relay", "Use this local Relay"), iconRelay, false).Clicked() {
					s.relayRemoteInput = "http://" + listen
					s.relayEnabledInput = true
					s.applyRelayClientConfig()
				}
				if iconActionButton(c.Key("relay-refresh"), p, s.tr("重新整理狀態", "Refresh"), iconRefresh, false).Clicked() {
					// Triggers rebuild to sample Stats().
				}
				if dangerButton(c.Key("relay-stop"), p, s.tr("停止 Relay", "Stop Relay"), iconStop, false).Clicked() {
					s.StopRelay()
				}
			} else {
				if primaryButton(c.Key("relay-start"), p, s.tr("啟動 Relay", "Start Relay"), iconPlay, false).Clicked() {
					s.StartRelay(s.relayListenInput, s.relayStaticInput)
				}
			}
		})

		formRow(c, p, s.tr("靜態網頁目錄", "Static Web Dir"), 156, func() {
			ui.TextInput(c.Key("relay-static"), &s.relayStaticInput).Placeholder(s.tr("選填（留空僅提供 /api 中繼）", "Optional (blank = API relay only)")).Grow(1).Disabled(running)
			if softButton(c.Key("relay-browse"), p, s.tr("選擇", "Browse"), iconFolder, running).Clicked() {
				s.pickRelayStaticDir()
			}
		})

		if host, _, err := net.SplitHostPort(strings.TrimSpace(s.relayListenInput)); err == nil && !isLoopbackHost(host) {
			noticeBannerTone(c, p, p.warn, iconAlert, s.tr("警告：非本機位址請務必置於 HTTPS 反向代理後方。", "Warning: non-loopback addresses must sit behind an HTTPS reverse proxy."))
		}
		if lastErr != "" {
			noticeBannerTone(c, p, p.bad, iconAlert, lastErr)
		}
		if s.relayMsg != "" {
			noticeBannerTone(c, p, p.good, iconCheck, s.relayMsg)
		}

		if running {
			ui.Column(c).FillWidth().Padding(10, 14, 10, 14).Radius(8).Background(p.codeBg).Border(1, p.subtleLine).Gap(6).Children(func() {
				ui.Text(c, s.tr("可用端點", "Endpoints")).FontSize(12).FontWeight(600).TextColor(p.muted)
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
						ui.Text(c, fmt.Sprintf("http://%s%s", listen, ep.path)).FontSize(12.5).TextColor(p.body).SingleLine()
					})
				}
			})
		}

		ui.Text(c, s.tr("技術說明：使用短期記憶體 Cookie 代理白名單端點，不儲存報表或密碼。", "Technical note: proxies allowlisted endpoints with in-memory cookies; never stores reports or passwords.")).
			FontSize(11.5).TextColor(p.muted)
	})

	// Client routing through a Relay Server
	surfaceCard(c, p).FillWidth().Padding(18, 22, 18, 22).Gap(14).Children(func() {
		sectionHeader(c, p,
			s.tr("透過 Relay Server 轉發 RTA 連線", "Route RTA via Relay Server"),
			s.tr("啟用後，桌面版與 MCP 的 RTA 查詢都會改經此伺服器轉發。", "Routes desktop and MCP RTA requests through the selected server."),
			func() {
				if s.relayClientApplied != "" {
					inlineStatusDot(c, p.info.dot, p.info.ink, s.tr("已啟用", "Enabled"))
				} else {
					inlineStatusDot(c, p.muted.Alpha(0.55), p.muted, s.tr("直連 RTA", "Direct"))
				}
			},
		)
		ui.Box(c).FillWidth().Height(1).Background(p.subtleLine)

		if ui.Checkbox(c.Key("relay-client-en"), &s.relayEnabledInput, s.tr("透過 Relay Server 連線 RTA", "Route RTA requests through Relay Server")).Changed() {
			s.applyRelayClientConfig()
		}

		formRow(c, p, s.tr("Relay URL", "Relay URL"), 156, func() {
			ui.TextInput(c.Key("relay-remote"), &s.relayRemoteInput).Placeholder("https://rtasales.com or http://127.0.0.1:8787").Grow(1)
			if softButton(c.Key("relay-apply"), p, s.tr("套用並儲存", "Apply & Save"), iconCheck, false).Clicked() {
				s.applyRelayClientConfig()
			}
			if check.Busy {
				ui.Spinner(c)
			} else {
				if primaryButton(c.Key("relay-test"), p, s.tr("測試連線", "Test Health"), iconActivity, false).Clicked() {
					s.CheckRemoteRelay(s.relayRemoteInput)
				}
			}
		})

		if s.relayClientApplied != "" {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, s.tr("目前生效：", "Active route:")).FontSize(12.5).TextColor(p.muted)
				ui.Text(c, s.relayClientApplied).FontSize(12.5).FontWeight(600).TextColor(p.accentInk)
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
