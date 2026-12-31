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

func (s *State) renderRelayPage(c *ui.Context, theme *ui.Theme) {
	running, listen, stats, lastErr := s.relayStatus()
	check := s.remoteRelayCheckStatus()

	ui.Scroll(c).Fill().Padding(16).Children(func() {
		ui.Column(c).MaxWidth(820).FillWidth().Gap(14).Children(func() {
			ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
				ui.Column(c).Gap(2).Children(func() {
					ui.Text(c, "Relay").FontSize(18).Bold()
					ui.Text(c, s.tr("管理本機內建 RTA 中繼伺服器，並檢查遠端 Relay 服務健康狀態。", "Manage the built-in local RTA relay server and check remote Relay health.")).FontSize(12).TextColor(theme.TextMuted)
				})
				ui.Spacer(c)
				if running {
					ui.Badge(c, s.tr("執行中", "Running")).TextColor(theme.Success)
				} else {
					ui.Badge(c, s.tr("已停止", "Stopped")).TextColor(theme.TextMuted)
				}
			})

			// Live status KPIs
			statusLabel := s.tr("已停止", "Stopped")
			statusSub := s.tr("尚未監聽連接埠", "Not listening")
			if running {
				statusLabel = s.tr("運作中", "Running")
				statusSub = "http://" + listen
			}
			ui.Row(c).FillWidth().Gap(10).Wrap().Children(func() {
				kpiCard(c, theme, s.tr("本機 Relay 狀態", "Local Relay"), statusLabel, statusSub)
				kpiCard(c, theme, s.tr("活躍 Session", "Active Sessions"), fmt.Sprint(stats.Sessions), s.tr("上限 64", "Max 64"))
				kpiCard(c, theme, s.tr("活躍 Lane", "Active Lanes"), fmt.Sprint(stats.Lanes), s.tr("每 Session 上限 160", "Max 160 / session"))
			})

			// Local built-in relay server card
			card(c, theme, func() {
				ui.Text(c, s.tr("本機內建 Relay 伺服器", "Local Built-in Relay Server")).FontSize(14).Bold()
				ui.Text(c, s.tr("重用 desktop.NewWebServer()，僅代理白名單 RTA 端點與短期記憶體 Cookie，不儲存報表或密碼。", "Uses desktop.NewWebServer(). Relays only allowlisted RTA endpoints with in-memory short-lived cookies; never stores reports or passwords.")).FontSize(12).TextColor(theme.TextMuted)

				ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
					ui.Text(c, s.tr("監聽位址", "Listen Address")).Width(120)
					ui.TextInput(c.Key("relay-listen"), &s.relayListenInput).Placeholder("127.0.0.1:8787").Width(220).Disabled(running)
					ui.Spacer(c)
					if running {
						if ui.Button(c, s.tr("連線至此本機 Relay", "Use this local Relay")).Clicked() {
							s.relayRemoteInput = "http://" + listen
							s.relayEnabledInput = true
							s.applyRelayClientConfig()
						}
						if ui.Button(c, s.tr("重新整理狀態", "Refresh")).Clicked() {
							// Triggers rebuild to sample Stats().
						}
						if ui.Button(c, s.tr("停止 Relay", "Stop Relay")).Clicked() {
							s.StopRelay()
						}
					} else {
						if ui.PrimaryButton(c, s.tr("啟動 Relay", "Start Relay")).Clicked() {
							s.StartRelay(s.relayListenInput, s.relayStaticInput)
						}
					}
				})

				ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
					ui.Text(c, s.tr("靜態網頁目錄", "Static Web Dir")).Width(120)
					ui.TextInput(c.Key("relay-static"), &s.relayStaticInput).Placeholder(s.tr("選填（留空僅提供 /api 中繼）", "Optional (blank = API relay only)")).Grow(1).Disabled(running)
					if ui.Button(c, s.tr("選擇", "Browse")).Disabled(running).Clicked() {
						s.pickRelayStaticDir()
					}
				})

				if host, _, err := net.SplitHostPort(strings.TrimSpace(s.relayListenInput)); err == nil && !isLoopbackHost(host) {
					noticeBanner(c, theme, theme.Warning, s.tr("警告：非本機 loopback 位址請務必置於 HTTPS 反向代理後方。", "Warning: non-loopback addresses must be placed behind an HTTPS reverse proxy."))
				}
				if lastErr != "" {
					noticeBanner(c, theme, theme.Danger, lastErr)
				}
				if s.relayMsg != "" {
					noticeBanner(c, theme, theme.Success, s.relayMsg)
				}

				if running {
					ui.Column(c).FillWidth().Padding(10).Radius(theme.Radius).Background(theme.Background).Border(1, theme.Border).Gap(4).Children(func() {
						ui.Text(c, s.tr("可用端點", "Endpoints")).FontSize(12).Bold()
						ui.Text(c, fmt.Sprintf("GET    http://%s/api/health", listen)).FontSize(12).TextColor(theme.TextMuted)
						ui.Text(c, fmt.Sprintf("GET    http://%s/api/rta/challenge", listen)).FontSize(12).TextColor(theme.TextMuted)
						ui.Text(c, fmt.Sprintf("POST   http://%s/api/rta/session", listen)).FontSize(12).TextColor(theme.TextMuted)
						ui.Text(c, fmt.Sprintf("POST   http://%s/api/rta/request", listen)).FontSize(12).TextColor(theme.TextMuted)
						ui.Text(c, fmt.Sprintf("DELETE http://%s/api/rta/lane/{id}", listen)).FontSize(12).TextColor(theme.TextMuted)
					})
				}
			}).FillWidth()

			// Client connection to a Relay Server
			card(c, theme, func() {
				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
					ui.Text(c, s.tr("連線到 Relay Server（客戶端路由）", "Connect to Relay Server")).FontSize(14).Bold()
					ui.Spacer(c)
					if s.relayClientApplied != "" {
						ui.Badge(c, s.tr("已啟用 Relay 路由", "Relay routing ON")).TextColor(theme.Accent)
					} else {
						ui.Badge(c, s.tr("直連 RTA", "Direct RTA")).TextColor(theme.TextMuted)
					}
				})
				ui.Text(c, s.tr("啟用後，桌面版 UI 與 MCP Server 的所有 RTA 查詢、登入與驗證碼皆會透過此 Relay Server 轉發（自動處理 PoW 與 Session Cookie）。", "When enabled, all RTA logins and queries from both the desktop UI and MCP server route through this Relay Server (handles PoW and session cookies automatically).")).FontSize(12).TextColor(theme.TextMuted)

				ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
					if ui.Checkbox(c, &s.relayEnabledInput, s.tr("透過 Relay Server 連線 RTA", "Route RTA requests through Relay Server")).Changed() {
						s.applyRelayClientConfig()
					}
				})

				ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
					ui.Text(c, s.tr("Relay URL", "Relay URL")).Width(120)
					ui.TextInput(c.Key("relay-remote"), &s.relayRemoteInput).Placeholder("https://rtasales.com or http://127.0.0.1:8787").Grow(1)
					if ui.Button(c, s.tr("套用並儲存", "Apply & Save")).Clicked() {
						s.applyRelayClientConfig()
					}
					if check.Busy {
						ui.Spinner(c)
					} else {
						if ui.PrimaryButton(c, s.tr("測試連線", "Test Health")).Clicked() {
							s.CheckRemoteRelay(s.relayRemoteInput)
						}
					}
				})
				if s.relayClientApplied != "" {
					ui.Text(c, fmt.Sprintf("%s %s", s.tr("目前生效：", "Active route:"), s.relayClientApplied)).FontSize(12).TextColor(theme.Accent)
				}
				if check.Err != "" {
					noticeBanner(c, theme, theme.Danger, check.Err)
				}
				if check.HasRes {
					color := theme.Success
					if !check.OK {
						color = theme.Warning
					}
					noticeBanner(c, theme, color, check.Summary)
				}
			}).FillWidth()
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
