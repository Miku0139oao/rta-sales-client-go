package nativeui

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"

	"github.com/Miku0139oao/rta-sales-client-go/desktop"
	"github.com/Miku0139oao/rta-sales-client-go/internal/mcptunnel"
)

// relayConnectKeyFileName is the file under the app data directory (see
// docs/public-mcp-relay.md) that can store a self-hosted relay's --connect-key.
// The Relay page falls back to it when the Connect Key field is left empty; the
// hosted public relay (mcp.rtasales.com) needs no key at all.
const relayConnectKeyFileName = "mcp-relay-connect-key"

// maxMCPTunnelSessions caps how many relay sessions one desktop client can
// bind at the same time. Each session connects as its own relay tunnel with
// its own tunnel id and pairing code.
const maxMCPTunnelSessions = 8

// readSavedRelayConnectKey loads the shared connect key from the app data
// directory; it returns "" when the file is absent or unreadable.
func readSavedRelayConnectKey(dataRoot string) string {
	dataRoot = strings.TrimSpace(dataRoot)
	if dataRoot == "" {
		return ""
	}
	data, err := os.ReadFile(filepath.Join(dataRoot, relayConnectKeyFileName))
	if err != nil {
		return ""
	}
	key := strings.TrimSpace(string(data))
	if len(key) > 4096 {
		return ""
	}
	return key
}

// sanitizeMCPTunnelName normalizes a session label kept for diagnostics (the
// login page never displays it): control characters and runs of whitespace
// become one space and the label is capped at 64 runes.
func sanitizeMCPTunnelName(raw string) string {
	var b strings.Builder
	lastSpace := false
	count := 0
	for _, r := range strings.TrimSpace(raw) {
		if r < 0x20 || r == 0x7f {
			r = ' '
		}
		if r == ' ' {
			if lastSpace || b.Len() == 0 {
				continue
			}
			lastSpace = true
		} else {
			lastSpace = false
		}
		if count >= 64 {
			break
		}
		b.WriteRune(r)
		count++
	}
	return strings.TrimSpace(b.String())
}

func localHostLabel() string {
	host, err := os.Hostname()
	if err != nil {
		return ""
	}
	return sanitizeMCPTunnelName(host)
}

// normalizeMCPTunnelSessions validates persisted session records, drops
// duplicates and folds the legacy single tunnel id/secret into the list so
// existing installs keep their pairing code after upgrading.
func normalizeMCPTunnelSessions(list []MCPTunnelSession, legacyID, legacySecret string) []MCPTunnelSession {
	out := make([]MCPTunnelSession, 0, len(list)+1)
	seen := make(map[string]bool, len(list)+1)
	add := func(id, secret, name string) {
		id = strings.TrimSpace(id)
		secret = strings.TrimSpace(secret)
		if len(out) >= maxMCPTunnelSessions || seen[id] || !mcptunnel.ValidTunnelID(id) || !mcptunnel.ValidSecret(secret) {
			return
		}
		seen[id] = true
		out = append(out, MCPTunnelSession{ID: id, Secret: secret, Name: sanitizeMCPTunnelName(name)})
	}
	for _, sess := range list {
		add(sess.ID, sess.Secret, sess.Name)
	}
	add(legacyID, legacySecret, "")
	return out
}

func buildRelaySessions(list []MCPTunnelSession) []*mcpRelaySession {
	out := make([]*mcpRelaySession, 0, len(list))
	for _, sess := range list {
		out = append(out, &mcpRelaySession{ID: sess.ID, Secret: sess.Secret, Name: sess.Name})
	}
	return out
}

// mcpRelaySession is one relay tunnel session bound to this desktop client.
// Every field except the immutable credential snapshot is guarded by
// State.mcpRelayMu.
type mcpRelaySession struct {
	ID     string
	Secret string
	// Name is a connector label kept for diagnostics; the login page never
	// displays it. Empty lets the connector fall back to the local host name.
	Name      string
	gen       uint64
	cancel    context.CancelFunc
	running   bool
	connected bool
	publicURL string
	err       string
}

// mcpPairingCodeFor derives the 8-character pairing code for tunnel
// credentials, or "" when they are invalid.
func mcpPairingCodeFor(id, secret string) string {
	id = strings.TrimSpace(id)
	secret = strings.TrimSpace(secret)
	if !mcptunnel.ValidTunnelID(id) || !mcptunnel.ValidSecret(secret) {
		return ""
	}
	return mcptunnel.SessionCodeFor(id, secret)
}

// mcpRelayPairingCode returns the session pairing code of the primary tunnel
// credentials in the saved settings.
func (s *State) mcpRelayPairingCode() string {
	return mcpPairingCodeFor(s.settings.MCPTunnelID, s.settings.MCPTunnelSecret)
}

// mcpRelaySessionStatus is a race-safe snapshot of one bound session.
type mcpRelaySessionStatus struct {
	ID          string
	Name        string
	PairingCode string
	Running     bool
	Connected   bool
	PublicURL   string
	Err         string
}

// mcpRelayStatus is a race-safe snapshot of the MCP relay tunnel state shared
// between the UI thread and the background connector goroutines. The scalar
// fields summarize the sessions (first connected URL, first error) for the
// header indicators; Sessions carries the per-session detail.
type mcpRelayStatus struct {
	Running   bool
	Connected bool
	PublicURL string
	TunnelID  string
	Err       string
	// ConfigErr holds a relay-wide configuration/start error (invalid URL,
	// missing MCP server, ...) that is not tied to a single session.
	ConfigErr string
	Sessions  []mcpRelaySessionStatus
}

func (s *State) sessionLabelLocked(sess *mcpRelaySession) string {
	if name := strings.TrimSpace(sess.Name); name != "" {
		return name
	}
	if host := localHostLabel(); host != "" {
		return host
	}
	return "RTA MCP session"
}

// nextSessionNameLocked returns a distinct default label for a new session.
func (s *State) nextSessionNameLocked() string {
	host := localHostLabel()
	if host == "" {
		host = "RTA MCP session"
	}
	used := make(map[string]bool, len(s.mcpRelaySessions)+1)
	for _, sess := range s.mcpRelaySessions {
		used[strings.ToLower(s.sessionLabelLocked(sess))] = true
	}
	if len(s.mcpRelaySessions) == 0 && !used[strings.ToLower(host)] {
		return host
	}
	for n := len(s.mcpRelaySessions) + 1; ; n++ {
		candidate := fmt.Sprintf("%s %d", host, n)
		if !used[strings.ToLower(candidate)] {
			return candidate
		}
	}
}

func (s *State) mcpRelayStatus() mcpRelayStatus {
	s.mcpRelayMu.Lock()
	defer s.mcpRelayMu.Unlock()
	st := mcpRelayStatus{
		Running:   s.mcpRelayRunning,
		Err:       s.mcpRelayErr,
		ConfigErr: s.mcpRelayErr,
		Sessions:  make([]mcpRelaySessionStatus, 0, len(s.mcpRelaySessions)),
	}
	for _, sess := range s.mcpRelaySessions {
		snap := mcpRelaySessionStatus{
			ID:          sess.ID,
			Name:        s.sessionLabelLocked(sess),
			PairingCode: mcpPairingCodeFor(sess.ID, sess.Secret),
			Running:     sess.running,
			Connected:   sess.connected,
			PublicURL:   sess.publicURL,
			Err:         sess.err,
		}
		st.Sessions = append(st.Sessions, snap)
		if st.TunnelID == "" {
			st.TunnelID = sess.ID
		}
		if snap.Connected {
			st.Connected = true
			if st.PublicURL == "" {
				st.PublicURL = snap.PublicURL
			}
		}
		if st.Err == "" && snap.Err != "" {
			st.Err = snap.Err
		}
	}
	return st
}

// localMCPOrigin converts a local listen address (e.g. 127.0.0.1:8788) into
// the HTTP origin the tunnel connector forwards to.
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

// mcpRelayUpstream resolves the local MCP HTTP origin the tunnel forwards to,
// preferring the running local server's actual listen address.
func (s *State) mcpRelayUpstream() (string, error) {
	addr := strings.TrimSpace(s.settings.MCPHTTPAddr)
	if addr == "" {
		addr = "127.0.0.1:8788"
	}
	if running, listen, _ := s.mcpHTTPStatus(); running && strings.TrimSpace(listen) != "" {
		addr = listen
	}
	return localMCPOrigin(addr)
}

// persistRelaySessionsLocked mirrors the in-memory session list into settings
// (MCPTunnelSessions plus the legacy primary MCPTunnelID/MCPTunnelSecret
// fields). Callers hold s.mcpRelayMu.
func (s *State) persistRelaySessionsLocked() {
	list := make([]MCPTunnelSession, 0, len(s.mcpRelaySessions))
	for _, sess := range s.mcpRelaySessions {
		list = append(list, MCPTunnelSession{ID: sess.ID, Secret: sess.Secret, Name: sanitizeMCPTunnelName(sess.Name)})
	}
	s.settings.MCPTunnelSessions = list
	if len(list) > 0 {
		s.settings.MCPTunnelID = list[0].ID
		s.settings.MCPTunnelSecret = list[0].Secret
	} else {
		s.settings.MCPTunnelID = ""
		s.settings.MCPTunnelSecret = ""
	}
}

func (s *State) relaySessionMemberLocked(sess *mcpRelaySession) bool {
	for _, cur := range s.mcpRelaySessions {
		if cur == sess {
			return true
		}
	}
	return false
}

// relaySessionCurrentLocked reports whether callbacks for generation gen of
// sess should still update state: the session must still be bound and the
// connector run must not have been superseded by a reset/restart.
func (s *State) relaySessionCurrentLocked(sess *mcpRelaySession, gen uint64) bool {
	return sess != nil && sess.gen == gen && s.relaySessionMemberLocked(sess)
}

// refreshRelayRunningLocked clears the group-level running flag once no
// session connector is alive any more.
func (s *State) refreshRelayRunningLocked() {
	any := false
	for _, sess := range s.mcpRelaySessions {
		if sess.running {
			any = true
			break
		}
	}
	if !any {
		s.mcpRelayRunning = false
		s.mcpRelayCancel = nil
		s.mcpRelayCtx = nil
	}
}

// startRelaySessionLocked spawns the connector goroutine for sess. Callers
// hold s.mcpRelayMu and pass the parent context of the running relay group.
func (s *State) startRelaySessionLocked(sess *mcpRelaySession, parent context.Context, relayURL, connectKey, upstream string) {
	sess.gen++
	gen := sess.gen
	ctx, cancel := context.WithCancel(parent)
	sess.cancel = cancel
	sess.running = true
	sess.connected = false
	sess.publicURL = ""
	sess.err = ""

	id, secret, name := sess.ID, sess.Secret, strings.TrimSpace(sess.Name)
	disconnectedMsg := s.tr("連線中斷，正在重試…", "Disconnected, retrying…")
	disconnectPrefix := s.tr("連線中斷，正在重試：", "Disconnected, retrying: ")
	rejectedMsg := s.tr("Relay 拒絕連線（403 Forbidden）：公開 Relay（mcp.rtasales.com）不需要 Connect Key；若是自架 Relay，請確認 --connect-key 與 Connect Key 欄位相符（或資料夾中的 mcp-relay-connect-key 檔案），也可按該 Session 的「重新產生」後再試。", "Relay rejected the connection (403 Forbidden): the public relay (mcp.rtasales.com) needs no Connect Key; for a self-hosted relay check that the Connect Key matches its --connect-key (or the mcp-relay-connect-key file in the app data folder), or use Regenerate for this session and try again.")
	go func() {
		runErr := mcptunnel.Run(ctx, mcptunnel.ClientConfig{
			RelayURL:    relayURL,
			TunnelID:    id,
			Secret:      secret,
			SessionName: name,
			ConnectKey:  connectKey,
			Upstream:    upstream,
			OnReady: func(publicOrigin string) {
				s.update(func() {
					s.mcpRelayMu.Lock()
					if s.relaySessionCurrentLocked(sess, gen) {
						sess.connected = true
						sess.publicURL = strings.TrimRight(publicOrigin, "/") + "/mcp"
						sess.err = ""
					}
					s.mcpRelayMu.Unlock()
				})
			},
			OnDisconnect: func(disconnectErr error) {
				message := disconnectedMsg
				if disconnectErr != nil {
					if errors.Is(disconnectErr, mcptunnel.ErrConnectKeyRejected) {
						message = rejectedMsg
					} else {
						message = disconnectPrefix + disconnectErr.Error()
					}
				}
				s.update(func() {
					s.mcpRelayMu.Lock()
					if s.relaySessionCurrentLocked(sess, gen) {
						sess.connected = false
						sess.publicURL = ""
						sess.err = message
					}
					s.mcpRelayMu.Unlock()
				})
			},
		})
		s.update(func() {
			s.mcpRelayMu.Lock()
			if s.relaySessionCurrentLocked(sess, gen) {
				sess.running = false
				sess.connected = false
				sess.publicURL = ""
				sess.cancel = nil
				if runErr != nil && runErr != context.Canceled && ctx.Err() == nil && sess.err == "" {
					sess.err = runErr.Error()
				}
				s.refreshRelayRunningLocked()
			}
			s.mcpRelayMu.Unlock()
		})
	}()
}

func (s *State) failMCPRelay(message string) {
	s.mcpRelayMu.Lock()
	s.mcpRelayErr = message
	s.mcpRelayMu.Unlock()
	s.update(func() {})
}

// StartMCPRelay connects every bound session to the public MCP relay over its
// own outbound WebSocket so cloud AI clients (Microsoft Copilot Studio,
// ChatGPT, Claude, ...) can reach this computer without opening any inbound
// port. Each session is listed separately on the relay login page with its
// own pairing code.
func (s *State) StartMCPRelay(relayURL, connectKey string) {
	relayClean, err := mcptunnel.NormalizeRelayURL(relayURL)
	if err != nil {
		s.failMCPRelay(s.tr("請輸入有效的 Relay URL（例如 https://mcp.rtasales.com）", "Enter a valid Relay URL (e.g. https://mcp.rtasales.com)"))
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
	if connectKey == "" {
		connectKey = readSavedRelayConnectKey(desktop.DataRoot(s.app))
	}

	s.mcpRelayMu.Lock()
	if s.mcpRelayRunning {
		s.mcpRelayMu.Unlock()
		return
	}
	if len(s.mcpRelaySessions) == 0 {
		id, secret, credErr := mcptunnel.GenerateTunnelCredentials()
		if credErr != nil {
			s.mcpRelayErr = credErr.Error()
			s.mcpRelayMu.Unlock()
			s.update(func() {})
			return
		}
		name := s.nextSessionNameLocked()
		s.mcpRelaySessions = append(s.mcpRelaySessions, &mcpRelaySession{ID: id, Secret: secret, Name: name})
	}
	parent, cancel := context.WithCancel(context.Background())
	s.mcpRelayCtx = parent
	s.mcpRelayCancel = cancel
	s.mcpRelayRunning = true
	s.mcpRelayErr = ""
	s.mcpRelayURLInput = relayClean
	s.mcpRelayKeyInput = connectKey
	s.persistRelaySessionsLocked()
	s.settings.MCPRelayURL = relayClean
	s.settings.MCPRelayConnectKey = connectKey
	sessionPtrs := append([]*mcpRelaySession(nil), s.mcpRelaySessions...)
	s.mcpRelayMu.Unlock()

	s.persistSettings()

	// The tunnel forwards to the local HTTP MCP server, so make sure it runs.
	if running, listen, _ := s.mcpHTTPStatus(); !running {
		s.StartMCPHTTP(addr)
	} else if listen != "" {
		if origin, originErr := localMCPOrigin(listen); originErr == nil {
			upstream = origin
		}
	}

	s.mcpRelayMu.Lock()
	if !s.mcpRelayRunning || s.mcpRelayCtx != parent {
		s.mcpRelayMu.Unlock()
		return
	}
	for _, sess := range sessionPtrs {
		s.startRelaySessionLocked(sess, parent, relayClean, connectKey, upstream)
	}
	s.mcpRelayMu.Unlock()
	s.update(func() {})
}

// StopMCPRelay stops every connector of the MCP relay tunnel.
func (s *State) StopMCPRelay() {
	s.mcpRelayMu.Lock()
	cancel := s.mcpRelayCancel
	s.mcpRelayCancel = nil
	s.mcpRelayCtx = nil
	s.mcpRelayRunning = false
	s.mcpRelayErr = ""
	for _, sess := range s.mcpRelaySessions {
		sess.gen++
		sess.running = false
		sess.connected = false
		sess.publicURL = ""
		sess.err = ""
		sess.cancel = nil
	}
	s.mcpRelayMu.Unlock()
	if cancel != nil {
		cancel()
	}
	s.update(func() {})
}

// AddMCPTunnelSession binds another relay session to this desktop client with
// fresh tunnel credentials. When the relay is running, the new session
// connects immediately.
func (s *State) AddMCPTunnelSession() {
	id, secret, err := mcptunnel.GenerateTunnelCredentials()
	if err != nil {
		s.failMCPRelay(err.Error())
		return
	}
	s.mcpRelayMu.Lock()
	if len(s.mcpRelaySessions) >= maxMCPTunnelSessions {
		s.mcpRelayMu.Unlock()
		s.toast(fmt.Sprintf(s.tr("最多只能綁定 %d 個 Session", "At most %d sessions can be bound"), maxMCPTunnelSessions))
		s.update(func() {})
		return
	}
	sess := &mcpRelaySession{ID: id, Secret: secret, Name: s.nextSessionNameLocked()}
	s.mcpRelaySessions = append(s.mcpRelaySessions, sess)
	s.persistRelaySessionsLocked()
	running := s.mcpRelayRunning && s.mcpRelayCtx != nil
	parent := s.mcpRelayCtx
	relayURL, connectKey := s.mcpRelayURLInput, s.mcpRelayKeyInput
	s.mcpRelayMu.Unlock()

	s.persistSettings()
	if running {
		if upstream, upErr := s.mcpRelayUpstream(); upErr == nil {
			s.mcpRelayMu.Lock()
			if s.mcpRelayRunning && s.mcpRelayCtx == parent && s.relaySessionMemberLocked(sess) {
				s.startRelaySessionLocked(sess, parent, relayURL, connectKey, upstream)
			}
			s.mcpRelayMu.Unlock()
		}
	}
	s.toast(s.tr("已新增 Session", "Session added"))
	s.update(func() {})
}

// RemoveMCPTunnelSession unbinds one session and closes its connector. At
// least one session is always kept; use ResetMCPTunnelSession to replace the
// credentials of the last one.
func (s *State) RemoveMCPTunnelSession(id string) {
	s.mcpRelayMu.Lock()
	if len(s.mcpRelaySessions) <= 1 {
		s.mcpRelayMu.Unlock()
		return
	}
	idx := -1
	for i, sess := range s.mcpRelaySessions {
		if sess.ID == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		s.mcpRelayMu.Unlock()
		return
	}
	sess := s.mcpRelaySessions[idx]
	cancel := sess.cancel
	sess.gen++
	sess.running = false
	sess.connected = false
	sess.publicURL = ""
	sess.err = ""
	sess.cancel = nil
	s.mcpRelaySessions = append(s.mcpRelaySessions[:idx], s.mcpRelaySessions[idx+1:]...)
	s.persistRelaySessionsLocked()
	s.mcpRelayMu.Unlock()
	if cancel != nil {
		cancel()
	}
	s.persistSettings()
	s.toast(s.tr("已移除 Session", "Session removed"))
	s.update(func() {})
}

// ResetMCPTunnelSession replaces one session's tunnel credentials, giving it
// a new tunnel id and pairing code. Relay tokens issued for the old session
// stop working. A running connector reconnects with the new credentials.
func (s *State) ResetMCPTunnelSession(id string) {
	newID, newSecret, err := mcptunnel.GenerateTunnelCredentials()
	if err != nil {
		s.failMCPRelay(err.Error())
		return
	}
	s.mcpRelayMu.Lock()
	var target *mcpRelaySession
	for _, sess := range s.mcpRelaySessions {
		if sess.ID == id {
			target = sess
			break
		}
	}
	if target == nil {
		s.mcpRelayMu.Unlock()
		return
	}
	oldCancel := target.cancel
	target.gen++
	target.ID = newID
	target.Secret = newSecret
	target.connected = false
	target.publicURL = ""
	target.err = ""
	restart := s.mcpRelayRunning && s.mcpRelayCtx != nil
	parent := s.mcpRelayCtx
	relayURL, connectKey := s.mcpRelayURLInput, s.mcpRelayKeyInput
	s.persistRelaySessionsLocked()
	s.mcpRelayMu.Unlock()
	if oldCancel != nil {
		oldCancel()
	}
	s.persistSettings()
	if restart {
		if upstream, upErr := s.mcpRelayUpstream(); upErr == nil {
			s.mcpRelayMu.Lock()
			if s.mcpRelayRunning && s.mcpRelayCtx == parent && s.relaySessionMemberLocked(target) {
				s.startRelaySessionLocked(target, parent, relayURL, connectKey, upstream)
			}
			s.mcpRelayMu.Unlock()
		}
	}
	s.toast(s.tr("已重新產生 Session 配對碼", "Session pairing code regenerated"))
	s.update(func() {})
}

// ResetMCPTunnelCredentials regenerates the primary session's credentials.
func (s *State) ResetMCPTunnelCredentials() {
	s.mcpRelayMu.Lock()
	if len(s.mcpRelaySessions) == 0 {
		s.mcpRelayMu.Unlock()
		id, secret, err := mcptunnel.GenerateTunnelCredentials()
		if err != nil {
			s.failMCPRelay(err.Error())
			return
		}
		s.mcpRelayMu.Lock()
		s.mcpRelaySessions = append(s.mcpRelaySessions, &mcpRelaySession{ID: id, Secret: secret, Name: localHostLabel()})
		s.persistRelaySessionsLocked()
		s.mcpRelayMu.Unlock()
		s.persistSettings()
		s.toast(s.tr("已產生新的 MCP Relay 通道 ID", "Generated a new MCP Relay tunnel ID"))
		s.update(func() {})
		return
	}
	primary := s.mcpRelaySessions[0].ID
	s.mcpRelayMu.Unlock()
	s.ResetMCPTunnelSession(primary)
}
