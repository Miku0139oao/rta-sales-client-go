package mcptunnel

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log"
	"math"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"
)

// RelayConfig configures the public tunnel relay.
type RelayConfig struct {
	// PublicHost is the host[:port] of the shared relay host that publishes
	// every tunnel at one common MCP URL, https://<PublicHost>/mcp. The relay
	// runs the OAuth 2.1 authorization server for that URL: when a client
	// signs in, the user picks which connected session to authorize (each
	// connector presents a pairing code), and requests carrying the issued
	// bearer token are forwarded to that session. The connector's ready frame
	// reports https://<PublicHost> as its public base URL (clients append
	// /mcp). When empty and TunnelDomain is also empty, the host from the
	// connector handshake is used.
	PublicHost string
	// TunnelDomain is the legacy public DNS suffix for host-per-tunnel URLs
	// (<id>.<TunnelDomain>, e.g. "mcp.example.com" serves tunnel "abc" at
	// https://abc.mcp.example.com/). Optional; ignored for public URLs when
	// PublicHost is set.
	TunnelDomain string
	// PublicScheme is used in the connector's public URL and forwarded
	// X-Forwarded-Proto when the request does not arrive over TLS or through
	// a trusted proxy that sets X-Forwarded-Proto. Defaults to "https".
	PublicScheme string
	// ConnectKey, when set, must be presented by connectors in the
	// X-Relay-Key header before a new tunnel can be created.
	ConnectKey string
	// TrustedProxies are CDN/reverse-proxy ranges whose forwarding headers
	// (CF-Connecting-IP, X-Forwarded-For, X-Forwarded-Proto) are trusted.
	TrustedProxies []netip.Prefix
	// MaxTunnels caps registered tunnels (default DefaultMaxTunnels).
	MaxTunnels int
	// MaxTunnelsPerIP caps registered tunnels owned by one client IP (default
	// DefaultMaxTunnelsPerIP; 0 uses the default).
	MaxTunnelsPerIP int
	// MaxInflight caps concurrent forwarded requests per tunnel.
	MaxInflight int
	// StateFile optionally persists OAuth dynamic clients and issued tokens so
	// they survive relay restarts. Empty keeps all state in memory.
	StateFile string
	// AdminToken, when non-empty, enables the /admin dashboard and its JSON
	// API. Requests must present it as "Authorization: Bearer <token>".
	// Admin bans/events persist next to StateFile (admin-state.json).
	AdminToken string
	// Logger receives connection diagnostics; nil discards them.
	Logger *log.Logger
}

// Relay is the public side of the MCP tunnel.
type Relay struct {
	cfg      RelayConfig
	tunnels  map[string]*tunnel
	attempts map[string]map[string]*attemptBucket // endpoint class -> client
	oauth    *relayOAuth
	admin    *relayAdmin
	adminAPI http.Handler

	mu        sync.Mutex
	closed    bool
	startOnce sync.Once
	ctx       context.Context
	cancel    context.CancelFunc
}

type tunnel struct {
	id         string
	secretHash [32]byte
	codeHash   [32]byte
	name       string
	// ownerIP is the client IP that registered the tunnel. It is read and
	// written only while Relay.mu is held.
	ownerIP  string
	mu       sync.Mutex
	active   *tunnelConn
	created  time.Time
	lastSeen time.Time
}

type tunnelConn struct {
	tunnel *tunnel
	ws     *websocket.Conn

	writeMu  sync.Mutex
	mu       sync.Mutex
	pending  map[string]*pendingResponse
	inflight int
	closed   bool
}

type attemptBucket struct {
	tokens  float64
	updated time.Time
}

// maxAttemptBuckets caps tracked clients per endpoint class.
const maxAttemptBuckets = 4096

// NewRelay creates a relay with cfg applied.
func NewRelay(cfg RelayConfig) *Relay {
	if cfg.MaxTunnels <= 0 {
		cfg.MaxTunnels = DefaultMaxTunnels
	}
	if cfg.MaxTunnelsPerIP == 0 {
		cfg.MaxTunnelsPerIP = DefaultMaxTunnelsPerIP
	}
	if cfg.MaxInflight <= 0 {
		cfg.MaxInflight = DefaultMaxInflight
	}
	if cfg.PublicScheme != "http" && cfg.PublicScheme != "https" {
		cfg.PublicScheme = "https"
	}
	cfg.TunnelDomain = strings.ToLower(strings.TrimSpace(cfg.TunnelDomain))
	cfg.PublicHost = strings.ToLower(strings.TrimSpace(cfg.PublicHost))
	logger := cfg.Logger
	if logger == nil {
		logger = log.New(io.Discard, "", 0)
	}
	cfg.Logger = logger
	ctx, cancel := context.WithCancel(context.Background())
	r := &Relay{
		cfg:      cfg,
		tunnels:  make(map[string]*tunnel),
		attempts: make(map[string]map[string]*attemptBucket),
		oauth:    newRelayOAuth(cfg.StateFile),
		admin:    newRelayAdmin(cfg.AdminToken, adminStateFileFor(cfg.StateFile)),
		ctx:      ctx,
		cancel:   cancel,
	}
	r.adminAPI = r.adminRoutes()
	return r
}

// sharedMode reports whether tunnels are published at the shared
// <public-origin>/mcp endpoint with the relay's OAuth pairing-code login instead
// of legacy host-per-tunnel URLs.
func (r *Relay) sharedMode() bool {
	return r.cfg.PublicHost != "" || r.cfg.TunnelDomain == ""
}

// Handler returns the relay HTTP handler: relay control endpoints, the shared
// MCP endpoint and its OAuth 2.1 endpoints (OAuth flow, token, metadata) when
// in shared mode, and legacy per-tunnel requests on <id>.<tunnel-domain> hosts
// when TunnelDomain is configured.
func (r *Relay) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", r.handleHealth)
	mux.HandleFunc("GET /api/tunnels/{id}/connect", r.handleConnect)
	r.startOnce.Do(func() { go r.reapLoop() })
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if id, ok := r.tunnelIDForHost(req.Host); ok {
			r.serveTunnel(w, req, id, req.URL.Path, "")
			return
		}
		if isAdminPath(req.URL.Path) {
			r.handleAdmin(w, req)
			return
		}
		if r.sharedMode() && r.handleShared(w, req) {
			return
		}
		mux.ServeHTTP(w, req)
	})
}

// handleShared serves the shared-host endpoints: one public /mcp endpoint
// authenticated by relay-issued OAuth tokens plus the OAuth 2.1 authorization
// server that binds each token to the session chosen at login time.
func (r *Relay) handleShared(w http.ResponseWriter, req *http.Request) bool {
	path := req.URL.Path
	switch path {
	case "/":
		r.handleLanding(w, req)
		return true
	case "/mcp":
		r.handleRelayMCP(w, req)
		return true
	case "/register":
		if req.Method != http.MethodPost {
			relayMethodNotAllowed(w)
			return true
		}
		r.handleRegister(w, req)
		return true
	case "/authorize":
		switch req.Method {
		case http.MethodGet:
			r.handleAuthorizeGet(w, req)
		case http.MethodPost:
			r.handleAuthorizePost(w, req)
		default:
			relayMethodNotAllowed(w)
		}
		return true
	case "/token":
		if req.Method != http.MethodPost {
			relayMethodNotAllowed(w)
			return true
		}
		r.handleToken(w, req)
		return true
	case "/.well-known/oauth-protected-resource", "/.well-known/oauth-protected-resource/mcp":
		r.handleProtectedResourceMetadata(w, req)
		return true
	case "/.well-known/oauth-authorization-server", "/.well-known/openid-configuration":
		r.handleAuthServerMetadata(w, req)
		return true
	}
	if strings.HasPrefix(path, "/.well-known/") || strings.HasPrefix(path, "/s/") {
		writeRelayError(w, http.StatusNotFound, "not_found", "Not found")
		return true
	}
	return false
}

// Close terminates all tunnel connections and stops background work.
func (r *Relay) Close() error {
	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		return nil
	}
	r.closed = true
	active := make([]*tunnelConn, 0, len(r.tunnels))
	for _, t := range r.tunnels {
		t.mu.Lock()
		if t.active != nil {
			active = append(active, t.active)
		}
		t.mu.Unlock()
	}
	r.mu.Unlock()
	r.cancel()
	for _, tc := range active {
		tc.shutdown(websocket.StatusGoingAway, "relay shutting down")
	}
	r.admin.close()
	return nil
}

// RelayStats reports live relay usage.
type RelayStats struct {
	Tunnels   int `json:"tunnels"`
	Connected int `json:"connected"`
}

// Stats returns a snapshot of registered and connected tunnels.
func (r *Relay) Stats() RelayStats {
	r.mu.Lock()
	defer r.mu.Unlock()
	stats := RelayStats{Tunnels: len(r.tunnels)}
	for _, t := range r.tunnels {
		t.mu.Lock()
		if t.active != nil {
			stats.Connected++
		}
		t.mu.Unlock()
	}
	return stats
}

func (r *Relay) handleHealth(w http.ResponseWriter, _ *http.Request) {
	stats := r.Stats()
	writeRelayJSON(w, http.StatusOK, map[string]any{"ok": true, "tunnels": stats.Tunnels, "connected": stats.Connected})
}

func (r *Relay) tunnelIDForHost(host string) (string, bool) {
	host = strings.ToLower(strings.TrimSpace(host))
	if h, _, err := splitHostPortLoose(host); err == nil {
		host = h
	}
	domain := r.cfg.TunnelDomain
	if domain == "" || host == domain {
		return "", false
	}
	suffix := "." + domain
	if !strings.HasSuffix(host, suffix) {
		return "", false
	}
	id := strings.TrimSuffix(host, suffix)
	if strings.Contains(id, ".") || !ValidTunnelID(id) {
		return "", false
	}
	return id, true
}

// publicOrigin returns the public origin visitors use to reach the relay on
// the shared host (scheme://host[:port]).
func (r *Relay) publicOrigin(req *http.Request) string {
	scheme := r.cfg.PublicScheme
	if req != nil {
		scheme = RequestScheme(req, r.cfg.TrustedProxies, r.cfg.PublicScheme)
	}
	host := r.cfg.PublicHost
	if host == "" && req != nil {
		host = strings.ToLower(strings.TrimSpace(req.Host))
	}
	if host == "" {
		host = "localhost"
	}
	return scheme + "://" + host
}

// publicBaseURL returns the public base URL of tunnel id as reported in the
// ready frame. Callers append their MCP path (typically "/mcp").
func (r *Relay) publicBaseURL(id string, req *http.Request) string {
	if r.sharedMode() {
		return r.publicOrigin(req)
	}
	return r.cfg.PublicScheme + "://" + id + "." + r.cfg.TunnelDomain
}

func (r *Relay) handleConnect(w http.ResponseWriter, req *http.Request) {
	id := req.PathValue("id")
	if !ValidTunnelID(id) {
		writeRelayError(w, http.StatusBadRequest, "invalid_tunnel_id", "Invalid tunnel id")
		return
	}
	secret := bearerToken(req.Header.Get("Authorization"))
	if !ValidSecret(secret) {
		w.Header().Set("WWW-Authenticate", `Bearer realm="rta-mcp-tunnel"`)
		writeRelayError(w, http.StatusUnauthorized, "unauthorized", "Connector secret is required")
		return
	}
	if r.cfg.ConnectKey != "" {
		got := req.Header.Get("X-Relay-Key")
		if len(got) != len(r.cfg.ConnectKey) || subtle.ConstantTimeCompare([]byte(got), []byte(r.cfg.ConnectKey)) != 1 {
			writeRelayError(w, http.StatusForbidden, "forbidden", "Connect key is not valid")
			return
		}
	}
	ip := ClientIP(req, r.cfg.TrustedProxies)
	if r.admin.isBanned(ip) {
		r.adminCount("blocked_requests")
		writeRelayError(w, http.StatusForbidden, "access_denied", "This address is blocked by the relay administrator")
		return
	}
	if !r.allowConnect(ip) {
		w.Header().Set("Retry-After", "30")
		writeRelayError(w, http.StatusTooManyRequests, "rate_limited", "Too many tunnel connection attempts")
		return
	}
	sessionCode := NormalizeSessionCode(req.Header.Get("X-Session-Code"))
	if r.sharedMode() && sessionCode == "" {
		writeRelayError(w, http.StatusBadRequest, "session_code_required", "Connector must present a valid X-Session-Code (XXXX-XXXX)")
		return
	}
	sessionName := sanitizeSessionName(req.Header.Get("X-Session-Name"))
	if sessionName == "" {
		sessionName = "RTA MCP session"
	}

	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		writeRelayError(w, http.StatusServiceUnavailable, "relay_unavailable", "Relay is shutting down")
		return
	}
	t := r.tunnels[id]
	created := false
	if t != nil {
		if !secretMatches(t.secretHash, secret) {
			r.mu.Unlock()
			writeRelayError(w, http.StatusForbidden, "forbidden", "Tunnel credentials do not match")
			return
		}
		// A connector that reconnects from a new address moves the tunnel's
		// ownership so the per-IP budget follows it.
		t.ownerIP = ip
	} else {
		if len(r.tunnels) >= r.cfg.MaxTunnels {
			r.reapStaleTunnelsLocked(time.Now())
		}
		if len(r.tunnels) >= r.cfg.MaxTunnels {
			r.mu.Unlock()
			writeRelayError(w, http.StatusServiceUnavailable, "tunnel_capacity", "Relay tunnel capacity reached")
			return
		}
		if r.cfg.MaxTunnelsPerIP > 0 && r.tunnelsOwnedByIPLocked(ip) >= r.cfg.MaxTunnelsPerIP {
			r.mu.Unlock()
			w.Header().Set("Retry-After", "60")
			writeRelayError(w, http.StatusTooManyRequests, "too_many_tunnels", "Too many tunnels from this address")
			return
		}
		now := time.Now()
		t = &tunnel{id: id, secretHash: hashSecret(secret), name: sessionName, ownerIP: ip, created: now, lastSeen: now}
		if sessionCode != "" {
			t.codeHash = sessionCodeHash(sessionCode)
		}
		r.tunnels[id] = t
		created = true
	}
	r.mu.Unlock()

	ws, err := websocket.Accept(w, req, nil)
	if err != nil {
		if created {
			r.dropTunnelIfEmpty(t)
		}
		return
	}
	ws.SetReadLimit(MaxMessageBytes)
	tc := &tunnelConn{tunnel: t, ws: ws, pending: make(map[string]*pendingResponse)}

	// The accept above ran without r.mu, so the relay may have closed, the
	// address may have been banned or the tunnel deleted meanwhile. Rechecking
	// and registering under one r.mu hold means a ban or delete either is seen
	// here or finds this connection in its own sweep.
	r.mu.Lock()
	rejectCode, rejectReason := websocket.StatusCode(0), ""
	switch {
	case r.closed:
		rejectCode, rejectReason = websocket.StatusGoingAway, "relay shutting down"
	case r.admin.isBanned(ip):
		rejectCode, rejectReason = websocket.StatusPolicyViolation, "address blocked by relay administrator"
	case r.tunnels[id] != t:
		rejectCode, rejectReason = websocket.StatusTryAgainLater, "tunnel was removed while connecting"
	}
	if rejectReason != "" {
		r.mu.Unlock()
		tc.shutdown(rejectCode, rejectReason)
		if created {
			r.dropTunnelIfEmpty(t)
		}
		return
	}
	t.ownerIP = ip
	t.mu.Lock()
	if sessionCode != "" {
		t.codeHash = sessionCodeHash(sessionCode)
	}
	if sessionName != "" {
		t.name = sessionName
	}
	old := t.active
	t.active = tc
	t.lastSeen = time.Now()
	t.mu.Unlock()
	r.mu.Unlock()

	if old != nil {
		go old.shutdown(websocket.StatusPolicyViolation, "tunnel reconnected from another connection")
	}
	if err := tc.writeFrame(r.ctx, frame{
		Type:      frameReady,
		TunnelID:  id,
		PublicURL: r.publicBaseURL(id, req),
	}); err != nil {
		tc.shutdown(websocket.StatusInternalError, "cannot send ready frame")
		r.detach(t, tc)
		return
	}
	r.cfg.Logger.Printf("mcptunnel: tunnel %s connected from %s", id, ip)
	r.adminCount("tunnel_connect")
	r.adminEvent(relayEvent{Type: "tunnel_connected", IP: ip, TunnelID: id, Message: sessionName})
	tc.readLoop(r.ctx)
	if r.detach(t, tc) {
		r.cfg.Logger.Printf("mcptunnel: tunnel %s disconnected", id)
		r.adminEvent(relayEvent{Type: "tunnel_disconnected", IP: ip, TunnelID: id})
	}
}

// detach clears tc as the tunnel's active connection and reports whether tc
// was still the active connection (false when a newer connection replaced it).
func (r *Relay) detach(t *tunnel, tc *tunnelConn) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	wasActive := t.active == tc
	if wasActive {
		t.active = nil
	}
	t.lastSeen = time.Now()
	return wasActive
}

func (r *Relay) dropTunnelIfEmpty(t *tunnel) {
	r.mu.Lock()
	defer r.mu.Unlock()
	t.mu.Lock()
	empty := t.active == nil
	t.mu.Unlock()
	if empty && r.tunnels[t.id] == t {
		delete(r.tunnels, t.id)
	}
}

// tunnelsOwnedByIPLocked counts registered tunnels owned by ip. Callers hold
// r.mu.
func (r *Relay) tunnelsOwnedByIPLocked(ip string) int {
	if ip == "" {
		return 0
	}
	count := 0
	for _, t := range r.tunnels {
		if t.ownerIP == ip {
			count++
		}
	}
	return count
}

func (r *Relay) allowConnect(ip string) bool {
	return r.allowRequest("connect", ip, 20, 20)
}

// allowOAuth rate-limits the relay's OAuth endpoints per client IP so a
// public relay cannot be flooded with registrations, consents or pairing-code
// guesses. The limit is generous for real users sharing one NAT address.
func (r *Relay) allowOAuth(ip string) bool {
	return r.allowRequest("oauth", ip, 120, 120)
}

// rateLimitKey groups IPv6 clients by /64, the smallest block one customer
// normally controls, so rotating addresses inside it gains nothing.
func rateLimitKey(ip string) string {
	addr, err := netip.ParseAddr(ip)
	if err != nil {
		return ip
	}
	if addr = addr.Unmap(); addr.Is4() {
		return addr.String()
	}
	return netip.PrefixFrom(addr.WithZone(""), 64).Masked().String()
}

// makeBucketRoom frees space in a full bucket map. Buckets that have fully
// refilled carry no information and go first; otherwise the longest-idle one
// is dropped, so a flood of addresses never locks out new clients.
func makeBucketRoom(buckets map[string]*attemptBucket, now time.Time, burst, perMinute float64) {
	oldestKey := ""
	var oldest time.Time
	for key, b := range buckets {
		if b.tokens+now.Sub(b.updated).Minutes()*perMinute >= burst {
			delete(buckets, key)
		} else if oldestKey == "" || b.updated.Before(oldest) {
			oldestKey, oldest = key, b.updated
		}
	}
	if len(buckets) >= maxAttemptBuckets {
		delete(buckets, oldestKey)
	}
}

// allowRequest takes one token from the client's bucket for an endpoint class.
// Each class has its own map, so flooding one cannot affect another.
func (r *Relay) allowRequest(class, ip string, burst, perMinute float64) bool {
	key := rateLimitKey(ip)
	r.mu.Lock()
	defer r.mu.Unlock()
	now := time.Now()
	buckets := r.attempts[class]
	if buckets == nil {
		buckets = make(map[string]*attemptBucket)
		r.attempts[class] = buckets
	}
	b := buckets[key]
	if b == nil {
		if len(buckets) >= maxAttemptBuckets {
			makeBucketRoom(buckets, now, burst, perMinute)
		}
		b = &attemptBucket{tokens: burst, updated: now}
		buckets[key] = b
	}
	b.tokens = math.Min(burst, b.tokens+now.Sub(b.updated).Minutes()*perMinute)
	b.updated = now
	if b.tokens < 1 {
		r.adminCount("rate_limited")
		return false
	}
	b.tokens--
	return true
}

func (r *Relay) reapLoop() {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-r.ctx.Done():
			return
		case now := <-ticker.C:
			r.mu.Lock()
			r.reapStaleTunnelsLocked(now)
			for _, buckets := range r.attempts {
				for key, bucket := range buckets {
					if now.Sub(bucket.updated) > time.Hour {
						delete(buckets, key)
					}
				}
			}
			r.mu.Unlock()
		}
	}
}

func (r *Relay) reapStaleTunnelsLocked(now time.Time) {
	for id, t := range r.tunnels {
		t.mu.Lock()
		stale := t.active == nil && now.Sub(t.lastSeen) > TunnelRetention
		t.mu.Unlock()
		if stale {
			delete(r.tunnels, id)
		}
	}
}

func (tc *tunnelConn) writeFrame(ctx context.Context, f frame) error {
	data, err := json.Marshal(f)
	if err != nil {
		return err
	}
	tc.writeMu.Lock()
	defer tc.writeMu.Unlock()
	writeCtx, cancel := context.WithTimeout(ctx, frameWriteTimeout)
	defer cancel()
	return tc.ws.Write(writeCtx, websocket.MessageText, data)
}

func (tc *tunnelConn) readLoop(ctx context.Context) {
	defer tc.shutdown(websocket.StatusNormalClosure, "")
	for {
		typ, data, err := tc.ws.Read(ctx)
		if err != nil {
			return
		}
		if typ != websocket.MessageText {
			continue
		}
		var f frame
		if err := json.Unmarshal(data, &f); err != nil {
			continue
		}
		tc.dispatch(f)
	}
}

func (tc *tunnelConn) dispatch(f frame) {
	tc.mu.Lock()
	p := tc.pending[f.ID]
	tc.mu.Unlock()
	if p == nil {
		return
	}
	switch f.Type {
	case frameResponse:
		p.push(pendingEvent{kind: eventStart, status: f.Status, headers: f.Headers})
	case frameBody:
		if len(f.Data) > 0 {
			p.push(pendingEvent{kind: eventChunk, data: f.Data})
		}
		if f.EOF {
			p.push(pendingEvent{kind: eventEnd})
		}
	case frameError:
		p.push(pendingEvent{kind: eventFail, status: f.Status, message: f.Message})
	}
}

func (tc *tunnelConn) enter(limit int) bool {
	tc.mu.Lock()
	defer tc.mu.Unlock()
	if tc.closed || tc.inflight >= limit {
		return false
	}
	tc.inflight++
	return true
}

func (tc *tunnelConn) leave() {
	tc.mu.Lock()
	if tc.inflight > 0 {
		tc.inflight--
	}
	tc.mu.Unlock()
}

// shutdown fails every in-flight public request and closes the WebSocket.
func (tc *tunnelConn) shutdown(code websocket.StatusCode, reason string) {
	tc.mu.Lock()
	if tc.closed {
		tc.mu.Unlock()
		return
	}
	tc.closed = true
	pending := tc.pending
	tc.pending = make(map[string]*pendingResponse)
	tc.mu.Unlock()
	for _, p := range pending {
		p.push(pendingEvent{kind: eventFail, status: http.StatusBadGateway, message: reason})
	}
	if code == websocket.StatusNormalClosure {
		_ = tc.ws.Close(code, "")
	} else {
		_ = tc.ws.Close(code, reason)
	}
}

func (r *Relay) serveTunnel(w http.ResponseWriter, req *http.Request, id, forwardPath, prefix string) {
	if r.admin.isBanned(ClientIP(req, r.cfg.TrustedProxies)) {
		r.adminCount("blocked_requests")
		writeRelayError(w, http.StatusForbidden, "access_denied", "This address is blocked by the relay administrator")
		return
	}
	if forwardPath == "" {
		forwardPath = "/"
	}
	if !strings.HasPrefix(forwardPath, "/") {
		forwardPath = "/" + forwardPath
	}
	r.mu.Lock()
	t := r.tunnels[id]
	r.mu.Unlock()
	if t == nil {
		writeRelayError(w, http.StatusNotFound, "tunnel_not_found", "Unknown tunnel")
		return
	}
	t.mu.Lock()
	tc := t.active
	t.lastSeen = time.Now()
	t.mu.Unlock()
	if tc == nil {
		writeRelayError(w, http.StatusBadGateway, "tunnel_offline", "Tunnel connector is offline")
		return
	}

	body, err := io.ReadAll(io.LimitReader(req.Body, MaxRequestBodyBytes+1))
	if err != nil {
		writeRelayError(w, http.StatusBadRequest, "request_body", "Cannot read request body")
		return
	}
	if len(body) > MaxRequestBodyBytes {
		writeRelayError(w, http.StatusRequestEntityTooLarge, "request_too_large", "Request body is too large")
		return
	}
	if !tc.enter(r.cfg.MaxInflight) {
		writeRelayError(w, http.StatusServiceUnavailable, "tunnel_busy", "Too many concurrent requests for this tunnel")
		return
	}
	defer tc.leave()

	requestID, err := randomRequestID()
	if err != nil {
		writeRelayError(w, http.StatusInternalServerError, "relay_error", "Cannot allocate request id")
		return
	}
	pending := newPendingResponse()
	tc.mu.Lock()
	if tc.closed {
		tc.mu.Unlock()
		writeRelayError(w, http.StatusBadGateway, "tunnel_offline", "Tunnel connector is offline")
		return
	}
	tc.pending[requestID] = pending
	tc.mu.Unlock()
	defer func() {
		tc.mu.Lock()
		delete(tc.pending, requestID)
		tc.mu.Unlock()
	}()

	scheme := RequestScheme(req, r.cfg.TrustedProxies, r.cfg.PublicScheme)
	headers := stripHopByHop(req.Header)
	headers.Del("X-Forwarded-Prefix")
	if prefix != "" {
		headers.Set("X-Forwarded-Prefix", prefix)
	}
	requestFrame := frame{
		Type:       frameRequest,
		ID:         requestID,
		Method:     req.Method,
		Path:       forwardPath,
		RawQuery:   req.URL.RawQuery,
		Host:       req.Host,
		Scheme:     scheme,
		RemoteAddr: ClientIP(req, r.cfg.TrustedProxies),
		Headers:    headers,
		Body:       body,
	}
	if err := tc.writeFrame(r.ctx, requestFrame); err != nil {
		writeRelayError(w, http.StatusBadGateway, "tunnel_unreachable", "Tunnel connection failed")
		return
	}

	started := false
	for {
		ev, ok := pending.next(req.Context())
		if !ok {
			if !started {
				writeRelayError(w, http.StatusBadGateway, "tunnel_unreachable", "Tunnel connection closed")
			}
			return
		}
		switch ev.kind {
		case eventCanceled:
			_ = tc.writeFrame(r.ctx, frame{Type: frameCancel, ID: requestID})
			return
		case eventFail:
			r.cfg.Logger.Printf("mcptunnel: tunnel %s upstream error: %s", id, ev.message)
			if !started {
				writeRelayError(w, http.StatusBadGateway, "tunnel_upstream_error", "MCP upstream request failed")
			}
			return
		case eventStart:
			if started {
				continue
			}
			started = true
			header := w.Header()
			for key, values := range ev.headers {
				canonical := http.CanonicalHeaderKey(key)
				if hopByHopHeaders[canonical] || canonical == "Content-Length" {
					continue
				}
				header[canonical] = append([]string(nil), values...)
			}
			if scheme == "https" && header.Get("Strict-Transport-Security") == "" {
				header.Set("Strict-Transport-Security", "max-age=31536000")
			}
			status := ev.status
			if status < 100 || status > 999 {
				status = http.StatusBadGateway
			}
			w.WriteHeader(status)
			flushResponse(w)
		case eventChunk:
			if !started {
				continue
			}
			if _, err := w.Write(ev.data); err != nil {
				_ = tc.writeFrame(r.ctx, frame{Type: frameCancel, ID: requestID})
				return
			}
			flushResponse(w)
		case eventEnd:
			if !started {
				writeRelayError(w, http.StatusBadGateway, "tunnel_upstream_error", "MCP upstream returned no response")
				return
			}
			flushResponse(w)
			return
		}
	}
}

func flushResponse(w http.ResponseWriter) {
	if flusher, ok := w.(http.Flusher); ok {
		flusher.Flush()
	}
}

func bearerToken(header string) string {
	fields := strings.Fields(header)
	if len(fields) == 2 && strings.EqualFold(fields[0], "bearer") {
		return fields[1]
	}
	return ""
}

func splitHostPortLoose(host string) (string, string, error) {
	index := strings.LastIndex(host, ":")
	if index < 0 || strings.HasSuffix(host, "]") {
		return "", "", errors.New("no port")
	}
	port := host[index+1:]
	for _, r := range port {
		if r < '0' || r > '9' {
			return "", "", errors.New("no port")
		}
	}
	return strings.Trim(host[:index], "[]"), port, nil
}

func randomRequestID() (string, error) {
	var raw [12]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(raw[:]), nil
}

func writeRelayJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeRelayError(w http.ResponseWriter, status int, code, message string) {
	writeRelayJSON(w, status, map[string]string{"error": code, "message": message})
}

// pendingEvent is one step of a streamed response to a public request.
type pendingEvent struct {
	kind    int
	status  int
	headers http.Header
	data    []byte
	message string
}

const (
	eventStart = iota + 1
	eventChunk
	eventEnd
	eventFail
	eventCanceled
)

const maxPendingEvents = 1024 // 1024 * FrameChunkBytes = 32 MiB queued per request

type pendingResponse struct {
	mu       sync.Mutex
	cond     *sync.Cond
	events   []pendingEvent
	overflow bool
	canceled bool
	closed   bool
}

func newPendingResponse() *pendingResponse {
	p := &pendingResponse{}
	p.cond = sync.NewCond(&p.mu)
	return p
}

func (p *pendingResponse) push(ev pendingEvent) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return
	}
	if p.overflow {
		return
	}
	if len(p.events) >= maxPendingEvents {
		p.overflow = true
		p.events = []pendingEvent{{kind: eventFail, status: http.StatusBadGateway, message: "response buffer overflow"}}
		p.cond.Broadcast()
		return
	}
	p.events = append(p.events, ev)
	p.cond.Broadcast()
}

// next returns the next response event, or ok=false when the queue closed.
func (p *pendingResponse) next(ctx context.Context) (pendingEvent, bool) {
	stop := context.AfterFunc(ctx, func() {
		p.mu.Lock()
		p.canceled = true
		p.cond.Broadcast()
		p.mu.Unlock()
	})
	defer stop()
	p.mu.Lock()
	defer p.mu.Unlock()
	for len(p.events) == 0 && !p.canceled && !p.closed {
		p.cond.Wait()
	}
	if len(p.events) > 0 {
		ev := p.events[0]
		p.events = p.events[1:]
		return ev, true
	}
	if p.canceled {
		return pendingEvent{kind: eventCanceled}, true
	}
	return pendingEvent{}, false
}
