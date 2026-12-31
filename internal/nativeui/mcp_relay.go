package nativeui

import (
	"context"
	"fmt"
	"net"
	"strings"

	"github.com/Miku0139oao/rta-sales-client-go/internal/mcptunnel"
)

// mcpRelayStatus is a race-safe snapshot of the MCP relay tunnel state shared
// between the UI thread and the background connector goroutine.
type mcpRelayStatus struct {
	Running   bool
	Connected bool
	PublicURL string
	TunnelID  string
	Err       string
}

func (s *State) mcpRelayStatus() mcpRelayStatus {
	s.mcpRelayMu.Lock()
	defer s.mcpRelayMu.Unlock()
	return mcpRelayStatus{
		Running:   s.mcpRelayRunning,
		Connected: s.mcpRelayConnected,
		PublicURL: s.mcpRelayPublicURL,
		TunnelID:  s.mcpRelayTunnelID,
		Err:       s.mcpRelayErr,
	}
}

// localMCPOrigin converts a local listen address (e.g. 127.0.0.1:8788) into
// the HTTP origin the tunnel connector forwards requests to.
func localMCPOrigin(addr string) (string, error) {
	addr = strings.TrimSpace(addr)
	if addr == "" {
		addr = "127.0.0.1:8788"
	}
	host, port, err := net.SplitHostPort(addr)
	if err != nil || port == "" {
		return "", fmt.Errorf("invalid local MCP listen address %q: expected host:port", addr)
	}
	if host == "" || host == "0.0.0.0" || host == "::" {
		host = "127.0.0.1"
	}
	return mcptunnel.NormalizeUpstreamURL("http://" + net.JoinHostPort(host, port))
}

// ensureTunnelCredentials returns the persisted tunnel id/secret, generating a
// fresh DNS-safe pair when none is saved yet (or the saved one is invalid).
func (s *State) ensureTunnelCredentials() (string, string, bool, error) {
	id := strings.TrimSpace(s.settings.MCPTunnelID)
	secret := strings.TrimSpace(s.settings.MCPTunnelSecret)
	if mcptunnel.ValidTunnelID(id) && mcptunnel.ValidSecret(secret) {
		return id, secret, false, nil
	}
	id, secret, err := mcptunnel.GenerateTunnelCredentials()
	if err != nil {
		return "", "", false, err
	}
	return id, secret, true, nil
}

func (s *State) failMCPRelay(message string) {
	s.mcpRelayMu.Lock()
	s.mcpRelayErr = message
	s.mcpRelayMu.Unlock()
	s.update(func() {})
}

// StartMCPRelay connects the local MCP HTTP server to a public MCP relay over
// an outbound WebSocket so cloud AI clients (Microsoft Copilot Studio,
// ChatGPT, Claude, ...) can reach https://<tunnel-id>.<relay-domain>/mcp
// without opening any inbound port.
func (s *State) StartMCPRelay(relayURL, connectKey string) {
	relayClean, err := mcptunnel.NormalizeRelayURL(relayURL)
	if err != nil {
		s.failMCPRelay(s.tr("請輸入有效的 Relay URL（https://mcp.example.com）", "Enter a valid Relay URL (https://mcp.example.com)"))
		return
	}
	if s.mcpSrv == nil {
		s.failMCPRelay(s.tr("MCP 伺服器尚未初始化", "MCP server is not initialized"))
		return
	}
	addr := strings.TrimSpace(s.settings.MCPHTTPAddr)
	if addr == "" {
		addr = "127.0.0.1:8788"
	}
	upstream, err := localMCPOrigin(addr)
	if err != nil {
		s.failMCPRelay(err.Error())
		return
	}
	connectKey = strings.TrimSpace(connectKey)

	s.mcpRelayMu.Lock()
	if s.mcpRelayRunning {
		s.mcpRelayMu.Unlock()
		return
	}
	id, secret, _, credErr := s.ensureTunnelCredentials()
	if credErr != nil {
		s.mcpRelayErr = credErr.Error()
		s.mcpRelayMu.Unlock()
		s.update(func() {})
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.mcpRelayCancel = cancel
	s.mcpRelayRunning = true
	s.mcpRelayConnected = false
	s.mcpRelayPublicURL = ""
	s.mcpRelayErr = ""
	s.mcpRelayTunnelID = id
	s.mcpRelayURLInput = relayClean
	s.mcpRelayKeyInput = connectKey
	s.mcpRelayMu.Unlock()

	s.settings.MCPRelayURL = relayClean
	s.settings.MCPRelayConnectKey = connectKey
	s.settings.MCPTunnelID = id
	s.settings.MCPTunnelSecret = secret
	s.persistSettings()

	// The tunnel forwards to the local HTTP MCP server, so make sure it runs.
	if running, listen, _ := s.mcpHTTPStatus(); !running {
		s.StartMCPHTTP(addr)
	} else if listen != "" {
		if origin, originErr := localMCPOrigin(listen); originErr == nil {
			upstream = origin
		}
	}

	// Snapshot values for the connector goroutine.
	secretForConn := secret
	idForConn := id
	disconnectedMsg := s.tr("連線中斷，正在重試…", "Disconnected, retrying…")
	disconnectPrefix := s.tr("連線中斷，正在重試：", "Disconnected, retrying: ")
	s.update(func() {})

	go func() {
		runErr := mcptunnel.Run(ctx, mcptunnel.ClientConfig{
			RelayURL:   relayClean,
			TunnelID:   idForConn,
			Secret:     secretForConn,
			ConnectKey: connectKey,
			Upstream:   upstream,
			OnReady: func(publicOrigin string) {
				s.update(func() {
					s.mcpRelayMu.Lock()
					s.mcpRelayConnected = true
					s.mcpRelayPublicURL = strings.TrimRight(publicOrigin, "/") + "/mcp"
					s.mcpRelayErr = ""
					s.mcpRelayMu.Unlock()
				})
			},
			OnDisconnect: func(disconnectErr error) {
				message := disconnectedMsg
				if disconnectErr != nil {
					message = disconnectPrefix + disconnectErr.Error()
				}
				s.update(func() {
					s.mcpRelayMu.Lock()
					s.mcpRelayConnected = false
					s.mcpRelayErr = message
					s.mcpRelayMu.Unlock()
				})
			},
		})
		s.update(func() {
			s.mcpRelayMu.Lock()
			s.mcpRelayRunning = false
			s.mcpRelayConnected = false
			s.mcpRelayCancel = nil
			if runErr != nil && runErr != context.Canceled && ctx.Err() == nil && s.mcpRelayErr == "" {
				s.mcpRelayErr = runErr.Error()
			}
			s.mcpRelayMu.Unlock()
		})
	}()
}

// StopMCPRelay stops the MCP relay tunnel connector.
func (s *State) StopMCPRelay() {
	s.mcpRelayMu.Lock()
	cancel := s.mcpRelayCancel
	s.mcpRelayCancel = nil
	s.mcpRelayRunning = false
	s.mcpRelayConnected = false
	s.mcpRelayPublicURL = ""
	s.mcpRelayErr = ""
	s.mcpRelayMu.Unlock()
	if cancel != nil {
		cancel()
	}
	s.update(func() {})
}

// ResetMCPTunnelCredentials generates a new tunnel id/secret pair. The public
// MCP URL changes, so the tunnel must be stopped first.
func (s *State) ResetMCPTunnelCredentials() {
	s.mcpRelayMu.Lock()
	if s.mcpRelayRunning {
		s.mcpRelayMu.Unlock()
		return
	}
	id, secret, err := mcptunnel.GenerateTunnelCredentials()
	if err != nil {
		s.mcpRelayErr = err.Error()
		s.mcpRelayMu.Unlock()
		s.update(func() {})
		return
	}
	s.mcpRelayTunnelID = id
	s.mcpRelayPublicURL = ""
	s.mcpRelayErr = ""
	s.settings.MCPTunnelID = id
	s.settings.MCPTunnelSecret = secret
	s.mcpRelayMu.Unlock()
	s.persistSettings()
	s.toast(s.tr("已產生新的 MCP Relay 通道 ID", "Generated a new MCP Relay tunnel ID"))
	s.update(func() {})
}
