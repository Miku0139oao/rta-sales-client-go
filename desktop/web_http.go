package desktop

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/netip"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Miku0139oao/rta-sales-client-go/rtasales"
	"golang.org/x/net/publicsuffix"
)

const (
	webSessionCookie       = "rta_web_session"
	webSessionTTL          = 2 * time.Hour
	maximumWebRPCBody      = rtasales.MaximumRelayRequestBytes
	maximumWebSessions     = 64
	maximumRelayLanes      = 160
	maximumRelayResponse   = 64 << 20
	maximumCreationBuckets = 4096
)

type relayLane struct {
	ctx    context.Context
	cancel context.CancelFunc
	client *http.Client
	wg     sync.WaitGroup
}
type webSession struct {
	id       string
	ctx      context.Context
	cancel   context.CancelFunc
	lastUsed time.Time
	active   int
	lanes    map[string]*relayLane
	wg       sync.WaitGroup
}
type creationBucket struct {
	tokens  float64
	updated time.Time
}

// WebServer owns only short-lived HTTP sessions. It has no App, report,
// credential repository, workbook, temporary directory or business-operation RPC.
type WebServer struct {
	Static            string
	UpstreamTransport http.RoundTripper
	TrustedProxies    []netip.Prefix
	sessions          sync.Mutex
	byID              map[string]*webSession
	buckets           map[string]creationBucket
	closed            bool
	ctx               context.Context
	cancel            context.CancelFunc
	start             sync.Once
	requestSlots      chan struct{}
	pow               *powStore
}

func NewWebServer() *WebServer {
	ctx, cancel := context.WithCancel(context.Background())
	return &WebServer{byID: make(map[string]*webSession), buckets: make(map[string]creationBucket), ctx: ctx, cancel: cancel, requestSlots: make(chan struct{}, 32), pow: newPOWStore(0)}
}
func (s *WebServer) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, 200, map[string]bool{"ok": true}) })
	mux.HandleFunc("GET /api/rta/challenge", s.handleChallenge)
	mux.HandleFunc("POST /api/rta/session", s.handleCreateSession)
	mux.HandleFunc("DELETE /api/rta/session", s.handleDeleteSession)
	mux.HandleFunc("POST /api/rta/request", s.handleRelay)
	mux.HandleFunc("DELETE /api/rta/lane/{id}", s.handleDeleteLane)
	mux.HandleFunc("/", s.handleStatic)
	s.start.Do(func() { go s.reapLoop() })
	return securityHeaders(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") && r.Method != http.MethodGet && !sameRelayOrigin(r) {
			relayError(w, 403, "web_origin", "Request origin is not allowed")
			return
		}
		mux.ServeHTTP(w, r)
	}))
}
func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Cross-Origin-Opener-Policy", "same-origin")
		h.Set("Content-Security-Policy", "default-src 'none'; script-src 'self' 'wasm-unsafe-eval'; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; font-src 'self'; connect-src 'self'; worker-src 'self'; base-uri 'none'; object-src 'none'; frame-ancestors 'none'; form-action 'self'")
		if strings.HasPrefix(r.URL.Path, "/api/") {
			h.Set("Cache-Control", "no-store")
		}
		next.ServeHTTP(w, r)
	})
}
func sameRelayOrigin(r *http.Request) bool {
	if r.Header.Get("Sec-Fetch-Site") == "cross-site" {
		return false
	}
	origin := r.Header.Get("Origin")
	if origin == "" {
		return true
	}
	parsed, err := url.Parse(origin)
	return err == nil && (parsed.Scheme == "https" || parsed.Scheme == "http") && parsed.Host == r.Host && parsed.User == nil && parsed.Path == "" && parsed.RawQuery == "" && parsed.Fragment == ""
}
func (s *WebServer) sourceIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	ip, err := netip.ParseAddr(host)
	if err != nil {
		return "unknown"
	}
	trusted := func(address netip.Addr) bool {
		for _, prefix := range s.TrustedProxies {
			if prefix.Contains(address) {
				return true
			}
		}
		return false
	}
	if trusted(ip) {
		chain := strings.Split(r.Header.Get("X-Forwarded-For"), ",")
		if len(chain) <= 32 {
			for index := len(chain) - 1; index >= 0; index-- {
				address, parseErr := netip.ParseAddr(strings.TrimSpace(chain[index]))
				if parseErr != nil {
					break
				}
				ip = address
				if !trusted(address) {
					break
				}
			}
		}
	}
	return ip.Unmap().String()
}
func jsonContentType(r *http.Request) bool {
	value, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	return err == nil && value == "application/json"
}

// handleChallenge issues one proof-of-work puzzle. A session can only be
// created by redeeming one, so the relay cannot be driven by a plain script.
func (s *WebServer) handleChallenge(w http.ResponseWriter, r *http.Request) {
	seed, difficulty, err := s.pow.issue(time.Now())
	if err != nil {
		relayError(w, 503, "web_capacity", "Too many pending challenges")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, map[string]any{"challenge": seed, "difficulty": difficulty, "expiresIn": int(powChallengeTTL.Seconds())})
}

func (s *WebServer) handleCreateSession(w http.ResponseWriter, r *http.Request) {
	if !jsonContentType(r) {
		relayError(w, 415, "web_request", "JSON request required")
		return
	}
	defer r.Body.Close()
	body, err := io.ReadAll(io.LimitReader(r.Body, maximumWebRPCBody+1))
	if err != nil || int64(len(body)) > maximumWebRPCBody {
		relayError(w, 413, "web_request", "Request exceeds size limit")
		return
	}
	now := time.Now()
	s.sessions.Lock()
	s.reapLocked(now)
	if s.closed {
		s.sessions.Unlock()
		relayError(w, 503, "web_unavailable", "Relay is shutting down")
		return
	}
	// An existing session is refreshed without a new puzzle; the check runs
	// before redemption so a returning tab does not have to solve one again.
	// The solution is one-shot only against a *missing* session: a live cookie
	// means this caller already proved work, so the refresh is not a replay of
	// the nonce in the body.
	if cookie, err := r.Cookie(webSessionCookie); err == nil {
		if session := s.byID[cookie.Value]; session != nil {
			session.lastUsed = now
			s.sessions.Unlock()
			s.setCookie(w, r, session.id, int(webSessionTTL.Seconds()))
			writeJSON(w, 200, map[string]bool{"ok": true})
			return
		}
	}
	s.sessions.Unlock()
	seed, nonce, err := powSolutionFromJSON(body)
	if err != nil {
		relayError(w, 400, "web_proof_required", "Proof of work is required")
		return
	}
	if err := s.pow.redeem(seed, nonce, now); err != nil {
		relayError(w, 400, "web_proof_invalid", err.Error())
		return
	}
	s.sessions.Lock()
	// Checked again after the puzzle was solved in case the server closed or a
	// concurrent request filled the pool while the client was hashing.
	if s.closed {
		s.sessions.Unlock()
		relayError(w, 503, "web_unavailable", "Relay is shutting down")
		return
	}
	key := s.sourceIP(r)
	bucket, ok := s.buckets[key]
	if !ok {
		if len(s.buckets) >= maximumCreationBuckets {
			// Evict the least recently used source instead of refusing all new
			// sources: a single client cycling spoofed addresses must not be
			// able to hold the map full and lock out every genuine visitor.
			s.evictOldestBucketLocked()
		}
		bucket = creationBucket{10, now}
	}
	bucket.tokens = min(10, bucket.tokens+now.Sub(bucket.updated).Minutes()*10)
	bucket.updated = now
	if bucket.tokens < 1 {
		s.buckets[key] = bucket
		s.sessions.Unlock()
		w.Header().Set("Retry-After", "6")
		relayError(w, 429, "web_rate_limit", "Too many new relay sessions")
		return
	}
	if len(s.byID) >= maximumWebSessions {
		s.sessions.Unlock()
		relayError(w, 503, "web_capacity", "Relay session capacity reached")
		return
	}
	id, err := randomSessionID()
	if err != nil {
		s.sessions.Unlock()
		relayError(w, 503, "web_unavailable", "Cannot create relay session")
		return
	}
	bucket.tokens--
	s.buckets[key] = bucket
	ctx, cancel := context.WithCancel(s.ctx)
	session := &webSession{id: id, ctx: ctx, cancel: cancel, lastUsed: now, lanes: make(map[string]*relayLane)}
	s.byID[id] = session
	s.sessions.Unlock()
	s.setCookie(w, r, id, int(webSessionTTL.Seconds()))
	writeJSON(w, 200, map[string]bool{"ok": true})
}
func (s *WebServer) setCookie(w http.ResponseWriter, r *http.Request, value string, maxAge int) {
	host := r.Host
	if parsed, _, err := net.SplitHostPort(host); err == nil {
		host = parsed
	}
	ip := net.ParseIP(host)
	local := host == "localhost" || ip != nil && ip.IsLoopback()
	http.SetCookie(w, &http.Cookie{Name: webSessionCookie, Value: value, Path: "/api/rta", HttpOnly: true, Secure: r.TLS != nil || !local, SameSite: http.SameSiteStrictMode, MaxAge: maxAge})
}
func (s *WebServer) lookupLocked(r *http.Request) *webSession {
	cookie, err := r.Cookie(webSessionCookie)
	if err != nil {
		return nil
	}
	session := s.byID[cookie.Value]
	if session != nil {
		session.lastUsed = time.Now()
	}
	return session
}
func (s *WebServer) handleDeleteSession(w http.ResponseWriter, r *http.Request) {
	s.sessions.Lock()
	session := s.lookupLocked(r)
	if session != nil {
		delete(s.byID, session.id)
		session.cancel()
	}
	s.sessions.Unlock()
	if session != nil {
		session.wg.Wait()
	}
	s.setCookie(w, r, "", -1)
	writeJSON(w, 200, map[string]bool{"ok": true})
}
func (s *WebServer) handleDeleteLane(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !rtasales.ValidRelayLane(id) {
		relayError(w, 400, "web_request", "Invalid relay lane")
		return
	}
	s.sessions.Lock()
	session := s.lookupLocked(r)
	var lane *relayLane
	if session != nil {
		lane = session.lanes[id]
		if lane != nil {
			delete(session.lanes, id)
			lane.cancel()
		}
	}
	s.sessions.Unlock()
	if session == nil {
		relayError(w, 401, "web_session_expired", "Relay session expired")
		return
	}
	if lane != nil {
		lane.wg.Wait()
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}
func (s *WebServer) acquire(r *http.Request, id string) (*webSession, *relayLane, error) {
	s.sessions.Lock()
	defer s.sessions.Unlock()
	s.reapLocked(time.Now())
	session := s.lookupLocked(r)
	if session == nil {
		return nil, nil, errors.New("web_session_expired")
	}
	lane := session.lanes[id]
	if lane == nil {
		if len(session.lanes) >= maximumRelayLanes {
			return nil, nil, errors.New("web_lane_capacity")
		}
		jar, err := cookiejar.New(&cookiejar.Options{PublicSuffixList: publicsuffix.List})
		if err != nil {
			return nil, nil, errors.New("web_unavailable")
		}
		ctx, cancel := context.WithCancel(session.ctx)
		transport := s.UpstreamTransport
		if transport == nil {
			transport = http.DefaultTransport
		}
		lane = &relayLane{ctx: ctx, cancel: cancel, client: &http.Client{Jar: jar, Transport: transport, Timeout: 60 * time.Second, CheckRedirect: func(next *http.Request, via []*http.Request) error {
			if len(via) >= 5 || !rtasales.RelayRedirectAllowed(next) {
				return errors.New("RTA redirect is not allowed")
			}
			return nil
		}}}
		session.lanes[id] = lane
	}
	session.active++
	session.wg.Add(1)
	lane.wg.Add(1)
	return session, lane, nil
}
func (s *WebServer) handleRelay(w http.ResponseWriter, r *http.Request) {
	if !jsonContentType(r) {
		relayError(w, 415, "web_request", "JSON request required")
		return
	}
	// Authenticate before allocating a request body, and bound all concurrent
	// decoders/forwarders. Queued browser queries remain cancellable and do not
	// allocate their maximum-size JSON buffers while waiting.
	s.sessions.Lock()
	s.reapLocked(time.Now())
	authenticated := s.lookupLocked(r)
	s.sessions.Unlock()
	if authenticated == nil {
		relayError(w, 401, "web_session_expired", "Relay session expired")
		return
	}
	select {
	case s.requestSlots <- struct{}{}:
		defer func() { <-s.requestSlots }()
	case <-authenticated.ctx.Done():
		relayError(w, 401, "web_session_expired", "Relay session expired")
		return
	case <-r.Context().Done():
		return
	}
	stopReading := context.AfterFunc(authenticated.ctx, func() { _ = r.Body.Close() })
	defer stopReading()
	var envelope rtasales.RelayRequest
	if err := decodeJSONBody(r, &envelope); err != nil {
		relayError(w, 400, "web_request", "Invalid or oversized relay request")
		return
	}
	if !rtasales.ValidRelayLane(envelope.Lane) {
		relayError(w, 400, "web_request", "Invalid relay lane")
		return
	}
	if _, err := rtasales.BuildRelayUpstream(r.Context(), envelope); err != nil {
		relayError(w, 400, "web_request", err.Error())
		return
	}
	session, lane, err := s.acquire(r, envelope.Lane)
	if err != nil {
		status := 503
		if err.Error() == "web_session_expired" {
			status = 401
		}
		relayError(w, status, err.Error(), "Relay session is unavailable")
		return
	}
	defer func() { s.sessions.Lock(); session.active--; s.sessions.Unlock(); lane.wg.Done(); session.wg.Done() }()
	ctx, cancel := context.WithCancel(r.Context())
	stop := context.AfterFunc(lane.ctx, cancel)
	defer stop()
	defer cancel()
	request, err := rtasales.BuildRelayUpstream(ctx, envelope)
	if err != nil {
		relayError(w, 400, "web_request", "Invalid relay request")
		return
	}
	response, err := lane.client.Do(request)
	if err != nil {
		code := "web_upstream"
		status := 502
		if ctx.Err() != nil {
			code = "cancelled"
			status = 408
		} else if network, ok := err.(net.Error); ok && network.Timeout() {
			code = "web_timeout"
			status = 504
		}
		relayError(w, status, code, "RTA connection failed")
		return
	}
	defer response.Body.Close()
	if response.ContentLength > maximumRelayResponse {
		relayError(w, 502, "web_response_size", "RTA response exceeds size limit")
		return
	}
	for _, key := range []string{"Content-Type", "Retry-After"} {
		if value := response.Header.Get(key); value != "" {
			w.Header().Set(key, value)
		}
	}
	w.WriteHeader(response.StatusCode)
	limited := &io.LimitedReader{R: response.Body, N: maximumRelayResponse}
	if _, err := io.Copy(w, limited); err != nil {
		return
	}
	if limited.N == 0 {
		var extra [1]byte
		if n, _ := response.Body.Read(extra[:]); n > 0 {
			panic(http.ErrAbortHandler)
		}
	}
}
func (s *WebServer) handleStatic(w http.ResponseWriter, r *http.Request) {
	if strings.HasPrefix(r.URL.Path, "/api/") || (r.Method != http.MethodGet && r.Method != http.MethodHead) || strings.TrimSpace(s.Static) == "" {
		http.NotFound(w, r)
		return
	}
	root, err := filepath.Abs(s.Static)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	cleaned := path.Clean("/" + r.URL.Path)
	if cleaned == "/" {
		cleaned = "/index.html"
	}
	full := filepath.Join(root, filepath.FromSlash(strings.TrimPrefix(cleaned, "/")))
	rel, err := filepath.Rel(root, full)
	// Reject dot-prefixed names anywhere in the path, not just the base: a
	// deploy root that happens to contain .git/ or .env would otherwise serve
	// those files anonymously while only the bare directory 404s.
	if err != nil || !filepath.IsLocal(rel) || hasDotSegment(rel) {
		http.NotFound(w, r)
		return
	}
	info, err := os.Stat(full)
	if err != nil || info.IsDir() {
		if path.Ext(cleaned) != "" {
			http.NotFound(w, r)
			return
		}
		full = filepath.Join(root, "index.html")
	}
	if strings.HasPrefix(cleaned, "/wasm/") {
		// Runtime and WASM names are stable; revalidate them together after a
		// deployment rather than pairing an old runtime with a new Go binary.
		w.Header().Set("Cache-Control", "no-cache")
	}
	if cleaned == "/wasm/rta-browser.wasm" {
		w.Header().Set("Vary", "Accept-Encoding")
		w.Header().Set("Content-Type", "application/wasm")
		if acceptsGzip(r.Header.Get("Accept-Encoding")) {
			if compressed, err := os.Stat(full + ".gz"); err == nil && compressed.Mode().IsRegular() {
				full += ".gz"
				w.Header().Set("Content-Encoding", "gzip")
			}
		}
	}
	http.ServeFile(w, r, full)
}

// hasDotSegment reports whether any path component starts with a dot, so a
// deploy root containing .git/, .env or similar can never be served.
func hasDotSegment(relative string) bool {
	for _, segment := range strings.Split(filepath.ToSlash(relative), "/") {
		if strings.HasPrefix(segment, ".") {
			return true
		}
	}
	return false
}

func acceptsGzip(value string) bool {
	for _, entry := range strings.Split(value, ",") {
		parts := strings.Split(entry, ";")
		if !strings.EqualFold(strings.TrimSpace(parts[0]), "gzip") {
			continue
		}
		quality := 1.0
		for _, parameter := range parts[1:] {
			key, value, found := strings.Cut(strings.TrimSpace(parameter), "=")
			if found && strings.EqualFold(key, "q") {
				parsed, err := strconv.ParseFloat(value, 64)
				if err != nil {
					quality = 0
				} else {
					quality = parsed
				}
			}
		}
		return quality > 0 && quality <= 1
	}
	return false
}

// evictOldestBucketLocked frees one creation-bucket slot. Callers hold s.sessions.
func (s *WebServer) evictOldestBucketLocked() {
	var oldestKey string
	var oldest time.Time
	for key, bucket := range s.buckets {
		if oldestKey == "" || bucket.updated.Before(oldest) {
			oldestKey, oldest = key, bucket.updated
		}
	}
	if oldestKey != "" {
		delete(s.buckets, oldestKey)
	}
}

func (s *WebServer) reapLocked(now time.Time) {
	for id, session := range s.byID {
		if session.active == 0 && now.Sub(session.lastUsed) >= webSessionTTL {
			delete(s.byID, id)
			session.cancel()
		}
	}
	for key, bucket := range s.buckets {
		if now.Sub(bucket.updated) > time.Hour {
			delete(s.buckets, key)
		}
	}
}
func (s *WebServer) reapLoop() {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-s.ctx.Done():
			return
		case now := <-ticker.C:
			s.sessions.Lock()
			s.reapLocked(now)
			s.sessions.Unlock()
		}
	}
}
func (s *WebServer) Close() error {
	s.sessions.Lock()
	s.closed = true
	s.cancel()
	closing := s.byID
	s.byID = make(map[string]*webSession)
	for _, session := range closing {
		session.cancel()
	}
	s.sessions.Unlock()
	for _, session := range closing {
		session.wg.Wait()
	}
	return nil
}
// WebServerStats reports live session and lane counts without exposing IDs or cookies.
type WebServerStats struct {
	Sessions int  `json:"sessions"`
	Lanes    int  `json:"lanes"`
	Closed   bool `json:"closed"`
}

// Stats returns a thread-safe snapshot of active relay sessions and lanes.
func (s *WebServer) Stats() WebServerStats {
	s.sessions.Lock()
	defer s.sessions.Unlock()
	lanes := 0
	for _, session := range s.byID {
		lanes += len(session.lanes)
	}
	return WebServerStats{
		Sessions: len(s.byID),
		Lanes:    lanes,
		Closed:   s.closed,
	}
}

func randomSessionID() (string, error) {
	var raw [32]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(raw[:]), nil
}
func decodeJSONBody(r *http.Request, dest any) error {
	defer r.Body.Close()
	data, err := io.ReadAll(io.LimitReader(r.Body, maximumWebRPCBody+1))
	if err != nil || len(data) > maximumWebRPCBody {
		return errors.New("request exceeds size limit")
	}
	decoder := json.NewDecoder(strings.NewReader(string(data)))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(dest); err != nil {
		return errors.New("invalid relay request")
	}
	if decoder.Decode(new(any)) != io.EOF {
		return errors.New("invalid relay request")
	}
	return nil
}
func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}
func relayError(w http.ResponseWriter, status int, code, message string) {
	w.Header().Set("X-RTA-Relay-Error", code)
	writeJSON(w, status, map[string]any{"error": map[string]string{"code": code, "message": message}})
}
