package mcptunnel

import (
	"crypto/sha256"
	"crypto/subtle"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"
)

// The admin dashboard is a small static single-page app served by the relay
// itself. It authenticates every JSON API call with the admin token supplied
// as a Bearer header; the token is never embedded in the HTML.
//
//go:embed admin_assets/admin.html admin_assets/admin.css admin_assets/admin.js
var adminAssets embed.FS

const (
	adminStateVersion = 1
	// Operator actions and public traffic are capped separately so that
	// unauthenticated requests can never push admin actions out of the log.
	adminMaxEvents       = 500
	adminMaxPublicEvents = 200 // per public event type
	adminSaveDelay       = 2 * time.Second
	adminMaxBans         = 1024
	adminMaxBodyBytes    = 8 << 10
	adminReasonMaxLen    = 200
)

// relayEvent is one audit-log entry shown in the admin dashboard. Entries must
// never contain secrets: no tokens, pairing codes, connector secrets or
// client secrets.
type relayEvent struct {
	Time       time.Time `json:"time"`
	Type       string    `json:"type"`
	IP         string    `json:"ip,omitempty"`
	TunnelID   string    `json:"tunnelId,omitempty"`
	ClientID   string    `json:"clientId,omitempty"`
	ClientName string    `json:"clientName,omitempty"`
	Message    string    `json:"message,omitempty"`

	// seq orders events across rings; timestamps alone can tie.
	seq uint64
}

// relayBan blocks one client IP or CIDR prefix from the relay.
type relayBan struct {
	Target  string    `json:"target"`
	Reason  string    `json:"reason,omitempty"`
	Created time.Time `json:"created"`
}

type relayAdminDiskState struct {
	Version int          `json:"version"`
	Bans    []relayBan   `json:"bans,omitempty"`
	Events  []relayEvent `json:"events,omitempty"`
}

// relayAdmin holds the relay operator's management state: the admin token
// verifier, IP bans, the audit-event rings and since-start counters.
//
// Lock ordering: Relay.mu may be held while taking relayAdmin.mu (rate
// limiting, ban checks), so relayAdmin.mu is a leaf lock and nothing here may
// acquire Relay.mu, tunnel.mu or relayOAuth.mu while holding it.
type relayAdmin struct {
	enabled   bool
	tokenHash [32]byte
	stateFile string

	mu       sync.Mutex
	started  time.Time
	bans     map[string]*relayBan
	events   map[string][]relayEvent // ring key (see eventRing) -> oldest first
	eventSeq uint64
	counters map[string]int64
	// saveTimer is the pending debounced write, nil when none is scheduled.
	saveTimer *time.Timer
	closed    bool

	// saveMu serializes state-file writes and is taken before mu, so disk I/O
	// never blocks the request path.
	saveMu sync.Mutex
}

// adminStateFileFor derives the persisted admin state path (bans + audit
// events) from the relay's OAuth state file so both live in the same data
// directory. An empty state file keeps admin state in memory only.
func adminStateFileFor(stateFile string) string {
	stateFile = strings.TrimSpace(stateFile)
	if stateFile == "" {
		return ""
	}
	return filepath.Join(filepath.Dir(stateFile), "admin-state.json")
}

func newRelayAdmin(token, stateFile string) *relayAdmin {
	token = strings.TrimSpace(token)
	a := &relayAdmin{
		enabled:   token != "",
		tokenHash: sha256.Sum256([]byte(token)),
		stateFile: strings.TrimSpace(stateFile),
		started:   time.Now(),
		bans:      make(map[string]*relayBan),
		events:    make(map[string][]relayEvent),
		counters:  make(map[string]int64),
	}
	if a.enabled {
		a.loadLocked()
	}
	return a
}

func (a *relayAdmin) loadLocked() {
	if a.stateFile == "" {
		return
	}
	data, err := os.ReadFile(a.stateFile)
	if err != nil {
		return
	}
	var state relayAdminDiskState
	if err := json.Unmarshal(data, &state); err != nil || state.Version != adminStateVersion {
		return
	}
	for _, ban := range state.Bans {
		canonical, _, ok := normalizeBanTarget(ban.Target)
		if !ok {
			continue
		}
		entry := ban
		entry.Target = canonical
		a.bans[canonical] = &entry
	}
	for _, ev := range state.Events {
		a.recordLocked(ev)
	}
}

// flush atomically writes bans and audit events. Callers must not hold a.mu:
// the state is copied under the lock and written outside it.
func (a *relayAdmin) flush() {
	if a.stateFile == "" {
		return
	}
	a.saveMu.Lock()
	defer a.saveMu.Unlock()
	a.mu.Lock()
	if a.saveTimer != nil {
		a.saveTimer.Stop()
		a.saveTimer = nil
	}
	state := relayAdminDiskState{Version: adminStateVersion, Events: a.eventsLocked()}
	for _, ban := range a.bans {
		if ban != nil {
			state.Bans = append(state.Bans, *ban)
		}
	}
	a.mu.Unlock()
	sort.Slice(state.Bans, func(i, j int) bool {
		if !state.Bans[i].Created.Equal(state.Bans[j].Created) {
			return state.Bans[i].Created.Before(state.Bans[j].Created)
		}
		return state.Bans[i].Target < state.Bans[j].Target
	})
	data, err := json.Marshal(state)
	if err != nil {
		return
	}
	dir := filepath.Dir(a.stateFile)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return
		}
	}
	tmp := a.stateFile + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return
	}
	if err := os.Rename(tmp, a.stateFile); err != nil {
		_ = os.Remove(tmp)
	}
}

// close writes any pending events. Events recorded afterwards (connectors
// dropping during shutdown) are written immediately instead of debounced.
func (a *relayAdmin) close() {
	if !a.enabled {
		return
	}
	a.mu.Lock()
	a.closed = true
	a.mu.Unlock()
	a.flush()
}

func (a *relayAdmin) authorized(req *http.Request) bool {
	if a == nil || !a.enabled {
		return false
	}
	token := bearerToken(req.Header.Get("Authorization"))
	if token == "" {
		return false
	}
	sum := sha256.Sum256([]byte(token))
	return subtle.ConstantTimeCompare(sum[:], a.tokenHash[:]) == 1
}

// normalizeBanTarget accepts a single IP address or a CIDR prefix and returns
// its canonical text plus parsed prefix. IPv4-mapped IPv6 addresses are
// normalized to plain IPv4.
func normalizeBanTarget(raw string) (string, netip.Prefix, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" || len(raw) > 64 || strings.ContainsAny(raw, " \t\r\n") {
		return "", netip.Prefix{}, false
	}
	if addr, err := netip.ParseAddr(raw); err == nil {
		addr = addr.Unmap()
		bits := 32
		if addr.Is6() {
			bits = 128
		}
		return addr.String(), netip.PrefixFrom(addr, bits), true
	}
	prefix, err := netip.ParsePrefix(raw)
	if err != nil {
		return "", netip.Prefix{}, false
	}
	addr := prefix.Addr()
	bits := prefix.Bits()
	if addr.Is4In6() {
		if bits < 96 {
			return "", netip.Prefix{}, false
		}
		addr = addr.Unmap()
		bits -= 96
	}
	addr = addr.Unmap()
	masked := netip.PrefixFrom(addr, bits).Masked()
	if !masked.IsValid() {
		return "", netip.Prefix{}, false
	}
	return masked.String(), masked, true
}

func (a *relayAdmin) isBanned(ip string) bool {
	if a == nil || !a.enabled {
		return false
	}
	addr, err := netip.ParseAddr(strings.TrimSpace(ip))
	if err != nil {
		return false
	}
	addr = addr.Unmap()
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, ban := range a.bans {
		if _, prefix, ok := normalizeBanTarget(ban.Target); ok && prefix.Contains(addr) {
			return true
		}
	}
	return false
}

func (a *relayAdmin) addBan(target, reason string) (relayBan, error) {
	canonical, _, ok := normalizeBanTarget(target)
	if !ok {
		return relayBan{}, errors.New("target must be an IP address or CIDR prefix (for example 203.0.113.7 or 203.0.113.0/24)")
	}
	reason = strings.TrimSpace(reason)
	reason = truncateRunes(reason, adminReasonMaxLen)
	a.mu.Lock()
	if _, exists := a.bans[canonical]; !exists && len(a.bans) >= adminMaxBans {
		a.mu.Unlock()
		return relayBan{}, errors.New("too many bans; remove some before adding more")
	}
	ban := relayBan{Target: canonical, Reason: reason, Created: time.Now().UTC()}
	a.bans[canonical] = &ban
	a.mu.Unlock()
	a.flush()
	return ban, nil
}

// truncateRunes shortens s to at most limit characters without splitting a
// multi-byte character.
func truncateRunes(s string, limit int) string {
	if runes := []rune(s); len(runes) > limit {
		return string(runes[:limit])
	}
	return s
}

func (a *relayAdmin) removeBan(target string) bool {
	canonical, _, ok := normalizeBanTarget(target)
	if !ok {
		return false
	}
	a.mu.Lock()
	_, exists := a.bans[canonical]
	delete(a.bans, canonical)
	a.mu.Unlock()
	if exists {
		a.flush()
	}
	return exists
}

func (a *relayAdmin) bansSnapshot() []relayBan {
	a.mu.Lock()
	defer a.mu.Unlock()
	list := make([]relayBan, 0, len(a.bans))
	for _, ban := range a.bans {
		if ban != nil {
			list = append(list, *ban)
		}
	}
	sort.Slice(list, func(i, j int) bool {
		if !list[i].Created.Equal(list[j].Created) {
			return list[i].Created.After(list[j].Created)
		}
		return list[i].Target < list[j].Target
	})
	return list
}

// eventRing returns the ring an event type is kept in and its capacity. All
// operator actions share one ring; every public type has its own, so flooding
// one type only evicts older events of that same type.
func eventRing(eventType string) (string, int) {
	if strings.HasPrefix(eventType, "admin_") {
		return "admin", adminMaxEvents
	}
	return eventType, adminMaxPublicEvents
}

func (a *relayAdmin) recordLocked(ev relayEvent) {
	if ev.Time.IsZero() {
		ev.Time = time.Now().UTC()
	}
	a.eventSeq++
	ev.seq = a.eventSeq
	key, limit := eventRing(ev.Type)
	ring := append(a.events[key], ev)
	if len(ring) > limit {
		ring = ring[len(ring)-limit:]
	}
	a.events[key] = ring
}

// eventsLocked returns every retained event, oldest first.
func (a *relayAdmin) eventsLocked() []relayEvent {
	var all []relayEvent
	for _, ring := range a.events {
		all = append(all, ring...)
	}
	sort.Slice(all, func(i, j int) bool { return all[i].seq < all[j].seq })
	return all
}

// adminEvent appends an audit event. Operator actions are written to disk
// right away; public events are coalesced into one delayed write so traffic
// cannot drive disk I/O. It is a no-op when the admin dashboard is disabled.
func (r *Relay) adminEvent(ev relayEvent) {
	a := r.admin
	if a == nil || !a.enabled {
		return
	}
	a.mu.Lock()
	a.recordLocked(ev)
	immediate := a.closed || strings.HasPrefix(ev.Type, "admin_")
	if !immediate && a.stateFile != "" && a.saveTimer == nil {
		a.saveTimer = time.AfterFunc(adminSaveDelay, a.flush)
	}
	a.mu.Unlock()
	if immediate {
		a.flush()
	}
}

// adminCount increments a since-start counter shown in the overview.
func (r *Relay) adminCount(key string) {
	a := r.admin
	if a == nil || !a.enabled {
		return
	}
	a.mu.Lock()
	a.counters[key]++
	a.mu.Unlock()
}

// adminEventsSnapshot returns up to limit events, newest first. When more are
// retained, each ring is guaranteed an equal share before the newest remaining
// events fill the rest, so a flood of one type cannot hide the others.
func (r *Relay) adminEventsSnapshot(limit int) []relayEvent {
	if limit <= 0 || limit > adminMaxEvents {
		limit = adminMaxEvents
	}
	a := r.admin
	a.mu.Lock()
	defer a.mu.Unlock()
	all := a.eventsLocked()
	if len(all) > limit {
		share := limit / len(a.events)
		guaranteed := make(map[uint64]bool, limit)
		for _, ring := range a.events {
			for _, ev := range ring[max(0, len(ring)-share):] {
				guaranteed[ev.seq] = true
			}
		}
		spare := limit - len(guaranteed)
		kept := make([]relayEvent, 0, limit)
		for i := len(all) - 1; i >= 0; i-- {
			if guaranteed[all[i].seq] {
				kept = append(kept, all[i])
			} else if spare > 0 {
				kept = append(kept, all[i])
				spare--
			}
		}
		return kept
	}
	out := make([]relayEvent, 0, len(all))
	for i := len(all) - 1; i >= 0; i-- {
		out = append(out, all[i])
	}
	return out
}

// ---- HTTP routing ----------------------------------------------------------

func isAdminPath(path string) bool {
	return path == "/admin" || strings.HasPrefix(path, "/admin/")
}

func (r *Relay) adminRoutes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /admin/api/overview", r.handleAdminOverview)
	mux.HandleFunc("GET /admin/api/tunnels", r.handleAdminTunnels)
	mux.HandleFunc("POST /admin/api/tunnels/{id}/disconnect", r.handleAdminTunnelDisconnect)
	mux.HandleFunc("POST /admin/api/tunnels/{id}/delete", r.handleAdminTunnelDelete)
	mux.HandleFunc("GET /admin/api/clients", r.handleAdminClients)
	mux.HandleFunc("POST /admin/api/clients/{id}/revoke", r.handleAdminClientRevoke)
	mux.HandleFunc("POST /admin/api/clients/{id}/delete", r.handleAdminClientDelete)
	mux.HandleFunc("GET /admin/api/grants", r.handleAdminGrants)
	mux.HandleFunc("POST /admin/api/revoke", r.handleAdminRevoke)
	mux.HandleFunc("GET /admin/api/bans", r.handleAdminBans)
	mux.HandleFunc("POST /admin/api/bans", r.handleAdminBan)
	mux.HandleFunc("POST /admin/api/unban", r.handleAdminUnban)
	mux.HandleFunc("GET /admin/api/events", r.handleAdminEvents)
	return mux
}

func (r *Relay) handleAdmin(w http.ResponseWriter, req *http.Request) {
	a := r.admin
	if a == nil || !a.enabled {
		writeRelayError(w, http.StatusNotFound, "not_found", "Not found")
		return
	}
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("X-Frame-Options", "DENY")
	ip := ClientIP(req, r.cfg.TrustedProxies)
	// The strict limit covers anonymous requests only. A valid token gets a far
	// larger budget because each open dashboard polls several endpoints, and
	// operators behind one NAT share an address.
	allowed := false
	if a.authorized(req) {
		allowed = r.allowRequest("admin-authorized", ip, 1200, 1200)
	} else {
		allowed = r.allowRequest("admin", ip, 120, 120)
	}
	if !allowed {
		w.Header().Set("Retry-After", "30")
		writeRelayError(w, http.StatusTooManyRequests, "rate_limited", "Too many admin requests")
		return
	}
	switch req.URL.Path {
	case "/admin", "/admin/":
		serveAdminAsset(w, req, "admin_assets/admin.html", "text/html; charset=utf-8")
		return
	case "/admin/app.css":
		serveAdminAsset(w, req, "admin_assets/admin.css", "text/css; charset=utf-8")
		return
	case "/admin/app.js":
		serveAdminAsset(w, req, "admin_assets/admin.js", "text/javascript; charset=utf-8")
		return
	}
	if !strings.HasPrefix(req.URL.Path, "/admin/api/") {
		writeRelayError(w, http.StatusNotFound, "not_found", "Not found")
		return
	}
	if !a.authorized(req) {
		if !r.allowRequest("admin-auth", ip, 10, 10) {
			w.Header().Set("Retry-After", "60")
			writeRelayJSON(w, http.StatusTooManyRequests, map[string]any{"ok": false, "error": "rate_limited"})
			return
		}
		w.Header().Set("WWW-Authenticate", `Bearer realm="rta-relay-admin"`)
		writeRelayJSON(w, http.StatusUnauthorized, map[string]any{"ok": false, "error": "unauthorized"})
		return
	}
	r.adminAPI.ServeHTTP(w, req)
}

func serveAdminAsset(w http.ResponseWriter, req *http.Request, name, contentType string) {
	if req.Method != http.MethodGet && req.Method != http.MethodHead {
		relayMethodNotAllowed(w)
		return
	}
	data, err := adminAssets.ReadFile(name)
	if err != nil {
		writeRelayError(w, http.StatusInternalServerError, "server_error", "admin asset unavailable")
		return
	}
	header := w.Header()
	header.Set("Content-Type", contentType)
	header.Set("Cache-Control", "no-store")
	header.Set("X-Content-Type-Options", "nosniff")
	header.Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; connect-src 'self'; img-src 'self' data:; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
	w.WriteHeader(http.StatusOK)
	if req.Method != http.MethodHead {
		_, _ = w.Write(data)
	}
}

// ---- JSON API --------------------------------------------------------------

func decodeAdminBody(w http.ResponseWriter, req *http.Request, dst any) error {
	req.Body = http.MaxBytesReader(w, req.Body, adminMaxBodyBytes)
	decoder := json.NewDecoder(req.Body)
	if err := decoder.Decode(dst); err != nil {
		return errors.New("invalid JSON body")
	}
	return nil
}

func (r *Relay) handleAdminOverview(w http.ResponseWriter, _ *http.Request) {
	stats := r.Stats()
	counts := r.oauth.adminCounts()
	a := r.admin
	a.mu.Lock()
	bans := len(a.bans)
	counters := make(map[string]int64, len(a.counters))
	for key, value := range a.counters {
		counters[key] = value
	}
	a.mu.Unlock()
	writeRelayJSON(w, http.StatusOK, map[string]any{
		"ok":            true,
		"now":           time.Now().UTC(),
		"startedAt":     a.started.UTC(),
		"uptimeSeconds": int64(time.Since(a.started).Seconds()),
		"publicHost":    r.cfg.PublicHost,
		"tunnels":       map[string]int{"total": stats.Tunnels, "connected": stats.Connected},
		"oauth": map[string]int{
			"clients":       counts.clients,
			"consents":      counts.consents,
			"codes":         counts.codes,
			"accessGrants":  counts.access,
			"refreshGrants": counts.refresh,
		},
		"bans":     bans,
		"counters": counters,
	})
}

type adminTunnelInfo struct {
	ID            string    `json:"id"`
	Name          string    `json:"name,omitempty"`
	Connected     bool      `json:"connected"`
	OwnerIP       string    `json:"ownerIp,omitempty"`
	Created       time.Time `json:"created"`
	LastSeen      time.Time `json:"lastSeen"`
	AccessGrants  int       `json:"accessGrants"`
	RefreshGrants int       `json:"refreshGrants"`
}

func (r *Relay) handleAdminTunnels(w http.ResponseWriter, _ *http.Request) {
	accessByTunnel, refreshByTunnel := r.oauth.grantsByTunnel()
	r.mu.Lock()
	list := make([]adminTunnelInfo, 0, len(r.tunnels))
	for _, t := range r.tunnels {
		t.mu.Lock()
		info := adminTunnelInfo{
			ID:        t.id,
			Name:      t.name,
			Connected: t.active != nil,
			OwnerIP:   t.ownerIP,
			Created:   t.created,
			LastSeen:  t.lastSeen,
		}
		t.mu.Unlock()
		info.AccessGrants = accessByTunnel[t.id]
		info.RefreshGrants = refreshByTunnel[t.id]
		list = append(list, info)
	}
	r.mu.Unlock()
	sort.Slice(list, func(i, j int) bool {
		if list[i].Connected != list[j].Connected {
			return list[i].Connected
		}
		return list[i].ID < list[j].ID
	})
	writeRelayJSON(w, http.StatusOK, map[string]any{"ok": true, "tunnels": list})
}

// adminDisconnectTunnel closes the tunnel's active connector connection but
// keeps the tunnel registration so the connector can reconnect.
func (r *Relay) adminDisconnectTunnel(id, reason string) (found, wasConnected bool) {
	r.mu.Lock()
	t := r.tunnels[id]
	r.mu.Unlock()
	if t == nil {
		return false, false
	}
	t.mu.Lock()
	tc := t.active
	t.mu.Unlock()
	if tc == nil {
		return true, false
	}
	// Close asynchronously: a graceful websocket close waits for the connector
	// to echo the close frame, which should not hold up the admin request.
	go tc.shutdown(websocket.StatusPolicyViolation, reason)
	return true, true
}

// adminDeleteTunnel removes the tunnel registration, closes its connector
// connection and revokes every OAuth grant bound to the tunnel.
func (r *Relay) adminDeleteTunnel(id, reason string) (found, wasConnected bool, access, refresh, codes int) {
	r.mu.Lock()
	t := r.tunnels[id]
	if t != nil {
		delete(r.tunnels, id)
	}
	r.mu.Unlock()
	if t == nil {
		return false, false, 0, 0, 0
	}
	t.mu.Lock()
	tc := t.active
	t.mu.Unlock()
	if tc != nil {
		go tc.shutdown(websocket.StatusPolicyViolation, reason)
		wasConnected = true
	}
	access, refresh, codes = r.oauth.revokeMatching("", id)
	return true, wasConnected, access, refresh, codes
}

func (r *Relay) handleAdminTunnelDisconnect(w http.ResponseWriter, req *http.Request) {
	id := req.PathValue("id")
	found, wasConnected := r.adminDisconnectTunnel(id, "disconnected by relay administrator")
	if !found {
		writeRelayError(w, http.StatusNotFound, "not_found", "Unknown tunnel")
		return
	}
	r.adminEvent(relayEvent{
		Type:     "admin_disconnect_tunnel",
		IP:       ClientIP(req, r.cfg.TrustedProxies),
		TunnelID: id,
		Message:  disconnectMessage(wasConnected),
	})
	writeRelayJSON(w, http.StatusOK, map[string]any{"ok": true, "id": id, "wasConnected": wasConnected})
}

func disconnectMessage(wasConnected bool) string {
	if wasConnected {
		return "active connection closed"
	}
	return "tunnel was not connected"
}

func (r *Relay) handleAdminTunnelDelete(w http.ResponseWriter, req *http.Request) {
	id := req.PathValue("id")
	found, wasConnected, access, refresh, codes := r.adminDeleteTunnel(id, "tunnel removed by relay administrator")
	if !found {
		writeRelayError(w, http.StatusNotFound, "not_found", "Unknown tunnel")
		return
	}
	r.adminEvent(relayEvent{
		Type:     "admin_delete_tunnel",
		IP:       ClientIP(req, r.cfg.TrustedProxies),
		TunnelID: id,
		Message:  revokeMessage(access, refresh, codes),
	})
	writeRelayJSON(w, http.StatusOK, map[string]any{
		"ok":               true,
		"id":               id,
		"wasConnected":     wasConnected,
		"accessRevoked":    access,
		"refreshRevoked":   refresh,
		"authCodesRevoked": codes,
	})
}

func revokeMessage(access, refresh, codes int) string {
	return "access=" + strconv.Itoa(access) + " refresh=" + strconv.Itoa(refresh) + " codes=" + strconv.Itoa(codes)
}

func (r *Relay) handleAdminClients(w http.ResponseWriter, _ *http.Request) {
	writeRelayJSON(w, http.StatusOK, map[string]any{"ok": true, "clients": r.oauth.adminClients()})
}

func (r *Relay) handleAdminClientRevoke(w http.ResponseWriter, req *http.Request) {
	id := req.PathValue("id")
	if _, exists := r.oauth.clientExists(id); !exists {
		writeRelayError(w, http.StatusNotFound, "not_found", "Unknown client")
		return
	}
	access, refresh, codes := r.oauth.revokeMatching(id, "")
	r.adminEvent(relayEvent{
		Type:     "admin_revoke_client",
		IP:       ClientIP(req, r.cfg.TrustedProxies),
		ClientID: id,
		Message:  revokeMessage(access, refresh, codes),
	})
	writeRelayJSON(w, http.StatusOK, map[string]any{
		"ok":               true,
		"clientId":         id,
		"accessRevoked":    access,
		"refreshRevoked":   refresh,
		"authCodesRevoked": codes,
	})
}

func (r *Relay) handleAdminClientDelete(w http.ResponseWriter, req *http.Request) {
	id := req.PathValue("id")
	found, access, refresh, codes, consents := r.oauth.deleteClient(id)
	if !found {
		writeRelayError(w, http.StatusNotFound, "not_found", "Unknown client")
		return
	}
	r.adminEvent(relayEvent{
		Type:     "admin_delete_client",
		IP:       ClientIP(req, r.cfg.TrustedProxies),
		ClientID: id,
		Message:  revokeMessage(access, refresh, codes) + " consents=" + strconv.Itoa(consents),
	})
	writeRelayJSON(w, http.StatusOK, map[string]any{
		"ok":               true,
		"clientId":         id,
		"accessRevoked":    access,
		"refreshRevoked":   refresh,
		"authCodesRevoked": codes,
		"consentsRemoved":  consents,
	})
}

func (r *Relay) handleAdminGrants(w http.ResponseWriter, _ *http.Request) {
	writeRelayJSON(w, http.StatusOK, map[string]any{"ok": true, "grants": r.oauth.adminGrants()})
}

func (r *Relay) handleAdminRevoke(w http.ResponseWriter, req *http.Request) {
	var body struct {
		ClientID string `json:"clientId"`
		TunnelID string `json:"tunnelId"`
	}
	if err := decodeAdminBody(w, req, &body); err != nil {
		writeRelayError(w, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}
	body.ClientID = strings.TrimSpace(body.ClientID)
	body.TunnelID = strings.TrimSpace(body.TunnelID)
	if body.ClientID == "" && body.TunnelID == "" {
		writeRelayError(w, http.StatusBadRequest, "invalid_request", "clientId or tunnelId is required")
		return
	}
	access, refresh, codes := r.oauth.revokeMatching(body.ClientID, body.TunnelID)
	r.adminEvent(relayEvent{
		Type:     "admin_revoke",
		IP:       ClientIP(req, r.cfg.TrustedProxies),
		TunnelID: body.TunnelID,
		ClientID: body.ClientID,
		Message:  revokeMessage(access, refresh, codes),
	})
	writeRelayJSON(w, http.StatusOK, map[string]any{
		"ok":               true,
		"accessRevoked":    access,
		"refreshRevoked":   refresh,
		"authCodesRevoked": codes,
	})
}

func (r *Relay) handleAdminBans(w http.ResponseWriter, _ *http.Request) {
	writeRelayJSON(w, http.StatusOK, map[string]any{"ok": true, "bans": r.admin.bansSnapshot()})
}

// adminApplyBanToTunnels closes and deletes every tunnel whose owner IP falls
// inside prefix and revokes the grants bound to those tunnels.
func (r *Relay) adminApplyBanToTunnels(prefix netip.Prefix) (kicked, removed, access, refresh int) {
	var conns []*tunnelConn
	var ids []string
	r.mu.Lock()
	for id, t := range r.tunnels {
		addr, err := netip.ParseAddr(strings.TrimSpace(t.ownerIP))
		if err != nil || !prefix.Contains(addr.Unmap()) {
			continue
		}
		delete(r.tunnels, id)
		ids = append(ids, id)
		t.mu.Lock()
		if t.active != nil {
			conns = append(conns, t.active)
		}
		t.mu.Unlock()
	}
	r.mu.Unlock()
	for _, tc := range conns {
		go tc.shutdown(websocket.StatusPolicyViolation, "address blocked by relay administrator")
	}
	for _, id := range ids {
		a, rf, _ := r.oauth.revokeMatching("", id)
		access += a
		refresh += rf
	}
	return len(conns), len(ids), access, refresh
}

func (r *Relay) handleAdminBan(w http.ResponseWriter, req *http.Request) {
	var body struct {
		Target string `json:"target"`
		Reason string `json:"reason"`
	}
	if err := decodeAdminBody(w, req, &body); err != nil {
		writeRelayError(w, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}
	ban, err := r.admin.addBan(body.Target, body.Reason)
	if err != nil {
		writeRelayError(w, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}
	_, prefix, _ := normalizeBanTarget(ban.Target)
	kicked, removed, access, refresh := r.adminApplyBanToTunnels(prefix)
	message := "target=" + ban.Target
	if ban.Reason != "" {
		message += " reason=" + ban.Reason
	}
	r.adminEvent(relayEvent{
		Type:    "admin_ban",
		IP:      ClientIP(req, r.cfg.TrustedProxies),
		Message: message,
	})
	writeRelayJSON(w, http.StatusOK, map[string]any{
		"ok":             true,
		"ban":            ban,
		"kicked":         kicked,
		"tunnelsRemoved": removed,
		"accessRevoked":  access,
		"refreshRevoked": refresh,
	})
}

func (r *Relay) handleAdminUnban(w http.ResponseWriter, req *http.Request) {
	var body struct {
		Target string `json:"target"`
	}
	if err := decodeAdminBody(w, req, &body); err != nil {
		writeRelayError(w, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}
	canonical, _, ok := normalizeBanTarget(body.Target)
	if !ok {
		writeRelayError(w, http.StatusBadRequest, "invalid_request", "target must be an IP address or CIDR prefix")
		return
	}
	if !r.admin.removeBan(canonical) {
		writeRelayError(w, http.StatusNotFound, "not_found", "Ban not found")
		return
	}
	r.adminEvent(relayEvent{
		Type:    "admin_unban",
		IP:      ClientIP(req, r.cfg.TrustedProxies),
		Message: "target=" + canonical,
	})
	writeRelayJSON(w, http.StatusOK, map[string]any{"ok": true, "target": canonical})
}

func (r *Relay) handleAdminEvents(w http.ResponseWriter, req *http.Request) {
	limit := 200
	if raw := strings.TrimSpace(req.URL.Query().Get("limit")); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil && parsed > 0 {
			limit = parsed
		}
	}
	writeRelayJSON(w, http.StatusOK, map[string]any{"ok": true, "events": r.adminEventsSnapshot(limit)})
}

// ---- OAuth state helpers for the admin API ----------------------------------

type oauthAdminCounts struct {
	clients, consents, codes, access, refresh int
}

func (o *relayOAuth) adminCounts() oauthAdminCounts {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.reapLocked(o.now())
	return oauthAdminCounts{
		clients:  len(o.clients),
		consents: len(o.consents),
		codes:    len(o.codes),
		access:   len(o.access),
		refresh:  len(o.refresh),
	}
}

type adminClientInfo struct {
	ID            string    `json:"id"`
	Name          string    `json:"name,omitempty"`
	RedirectURIs  []string  `json:"redirectUris"`
	AuthMethod    string    `json:"authMethod"`
	Created       time.Time `json:"created"`
	AccessGrants  int       `json:"accessGrants"`
	RefreshGrants int       `json:"refreshGrants"`
}

// adminClients lists registered OAuth clients without exposing their secrets.
func (o *relayOAuth) adminClients() []adminClientInfo {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.reapLocked(o.now())
	accessBy := make(map[string]int)
	refreshBy := make(map[string]int)
	for _, grant := range o.access {
		accessBy[grant.ClientID]++
	}
	for _, grant := range o.refresh {
		refreshBy[grant.ClientID]++
	}
	list := make([]adminClientInfo, 0, len(o.clients))
	for _, client := range o.clients {
		if client == nil {
			continue
		}
		list = append(list, adminClientInfo{
			ID:            client.ID,
			Name:          client.Name,
			RedirectURIs:  append([]string(nil), client.RedirectURIs...),
			AuthMethod:    client.AuthMethod,
			Created:       client.Created,
			AccessGrants:  accessBy[client.ID],
			RefreshGrants: refreshBy[client.ID],
		})
	}
	sort.Slice(list, func(i, j int) bool {
		if !list[i].Created.Equal(list[j].Created) {
			return list[i].Created.After(list[j].Created)
		}
		return list[i].ID < list[j].ID
	})
	return list
}

func (o *relayOAuth) clientExists(id string) (relayClient, bool) {
	o.mu.Lock()
	defer o.mu.Unlock()
	client := o.clients[id]
	if client == nil {
		return relayClient{}, false
	}
	return *client, true
}

type adminGrantInfo struct {
	ID         string    `json:"id"`
	Kind       string    `json:"kind"`
	ClientID   string    `json:"clientId"`
	ClientName string    `json:"clientName,omitempty"`
	TunnelID   string    `json:"tunnelId,omitempty"`
	Scope      string    `json:"scope,omitempty"`
	Resource   string    `json:"resource,omitempty"`
	Expires    time.Time `json:"expires"`
}

// adminGrantID is a short non-reversible label for a token so the dashboard can
// tell tokens apart without ever receiving the token itself.
func adminGrantID(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:6])
}

func (o *relayOAuth) adminGrants() []adminGrantInfo {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.reapLocked(o.now())
	list := make([]adminGrantInfo, 0, len(o.access)+len(o.refresh))
	add := func(kind, token string, grant *relayGrant) {
		if grant == nil {
			return
		}
		info := adminGrantInfo{
			ID:       adminGrantID(token),
			Kind:     kind,
			ClientID: grant.ClientID,
			TunnelID: grant.TunnelID,
			Scope:    grant.Scope,
			Resource: grant.Resource,
			Expires:  grant.Expires,
		}
		if client := o.clients[grant.ClientID]; client != nil {
			info.ClientName = client.Name
		}
		list = append(list, info)
	}
	for token, grant := range o.access {
		add("access", token, grant)
	}
	for token, grant := range o.refresh {
		add("refresh", token, grant)
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].TunnelID != list[j].TunnelID {
			return list[i].TunnelID < list[j].TunnelID
		}
		if list[i].ClientID != list[j].ClientID {
			return list[i].ClientID < list[j].ClientID
		}
		if list[i].Kind != list[j].Kind {
			return list[i].Kind < list[j].Kind
		}
		return list[i].ID < list[j].ID
	})
	return list
}

func (o *relayOAuth) grantsByTunnel() (access, refresh map[string]int) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.reapLocked(o.now())
	access = make(map[string]int)
	refresh = make(map[string]int)
	for _, grant := range o.access {
		access[grant.TunnelID]++
	}
	for _, grant := range o.refresh {
		refresh[grant.TunnelID]++
	}
	return access, refresh
}

// revokeMatching deletes access tokens, refresh tokens and pending
// authorization codes matching clientID and/or tunnelID (an empty argument
// matches everything; both filters must match). It returns how many entries of each kind were removed.
func (o *relayOAuth) revokeMatching(clientID, tunnelID string) (access, refresh, codes int) {
	o.mu.Lock()
	defer o.mu.Unlock()
	matchIDs := func(client, tunnel string) bool {
		return (clientID == "" || client == clientID) && (tunnelID == "" || tunnel == tunnelID)
	}
	match := func(g *relayGrant) bool { return g != nil && matchIDs(g.ClientID, g.TunnelID) }
	for token, grant := range o.access {
		if match(grant) {
			delete(o.access, token)
			access++
		}
	}
	for token, grant := range o.refresh {
		if match(grant) {
			delete(o.refresh, token)
			refresh++
		}
	}
	for code, entry := range o.codes {
		if entry != nil && matchIDs(entry.ClientID, entry.TunnelID) {
			delete(o.codes, code)
			codes++
		}
	}
	if access+refresh+codes > 0 {
		o.saveStateLocked()
	}
	return access, refresh, codes
}

// deleteClient removes a dynamic client registration along with its pending
// consents, authorization codes and grants. The id is remembered so a client
// that cached it has to register again instead of being re-adopted.
func (o *relayOAuth) deleteClient(clientID string) (found bool, access, refresh, codes, consents int) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if _, exists := o.clients[clientID]; exists {
		delete(o.clients, clientID)
		found = true
		evictRelayUntil(o.deleted, relayMaxDeleted, func(at time.Time) time.Time { return at })
		o.deleted[clientID] = o.now()
	}
	for key, consent := range o.consents {
		if consent != nil && consent.ClientID == clientID {
			delete(o.consents, key)
			consents++
		}
	}
	for code, entry := range o.codes {
		if entry != nil && entry.ClientID == clientID {
			delete(o.codes, code)
			codes++
		}
	}
	for token, grant := range o.access {
		if grant != nil && grant.ClientID == clientID {
			delete(o.access, token)
			access++
		}
	}
	for token, grant := range o.refresh {
		if grant != nil && grant.ClientID == clientID {
			delete(o.refresh, token)
			refresh++
		}
	}
	if found || access+refresh+codes+consents > 0 {
		o.saveStateLocked()
	}
	return found, access, refresh, codes, consents
}
