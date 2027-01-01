package mcptunnel

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"html/template"
	"net"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	relayAccessTokenTTL  = time.Hour
	relayRefreshTokenTTL = 30 * 24 * time.Hour
	relayCodeTTL         = 5 * time.Minute
	relayConsentTTL      = 10 * time.Minute
	// relayConsentGrace keeps expired consents around briefly so a stale
	// consent form can be transparently re-issued instead of dead-ending.
	relayConsentGrace    = 30 * time.Minute
	relayMaxClients      = 512
	relayMaxConsents     = 512
	relayMaxCodes        = 1024
	relayMaxAccess       = 4096
	relayMaxRefresh      = 2048
	relayMaxCodeAttempts = 5
	relayMaxRequestBytes = 32 << 10
)

// relayOAuth holds the relay's OAuth 2.1 authorization server state: dynamic
// clients, pending consent pages, authorization codes and access/refresh
// tokens bound to a tunnel id.
type relayOAuth struct {
	mu        sync.Mutex
	now       func() time.Time
	stateFile string
	// deviceKey signs the "remember this browser" cookie. It is generated on
	// first start and persisted in the state file so remembered browsers stay
	// trusted across relay restarts.
	deviceKey []byte
	clients   map[string]*relayClient
	consents  map[string]*relayConsent
	codes     map[string]*relayCode
	access    map[string]*relayGrant
	refresh   map[string]*relayGrant
}

type relayClient struct {
	ID           string
	Secret       string
	Name         string
	RedirectURIs []string
	AuthMethod   string
	GrantTypes   []string
	Created      time.Time
}

type relayConsent struct {
	ID            string
	ClientID      string
	RedirectURI   string
	State         string
	CodeChallenge string
	Scope         string
	Resource      string
	// ReturnTo is the original /authorize request URI (path + query) shown in
	// the consent form. A stale or resubmitted form can replay it to rebuild
	// the pending consent instead of dead-ending on an expired page.
	ReturnTo       string
	Expires        time.Time
	FailedAttempts int
}

type relayCode struct {
	ClientID      string
	RedirectURI   string
	CodeChallenge string
	Scope         string
	Resource      string
	TunnelID      string
	Expires       time.Time
}

type relayGrant struct {
	ClientID string
	Scope    string
	Resource string
	TunnelID string
	Expires  time.Time
}

func newRelayOAuth(stateFile string) *relayOAuth {
	o := &relayOAuth{
		now:       time.Now,
		stateFile: strings.TrimSpace(stateFile),
		clients:   make(map[string]*relayClient),
		consents:  make(map[string]*relayConsent),
		codes:     make(map[string]*relayCode),
		access:    make(map[string]*relayGrant),
		refresh:   make(map[string]*relayGrant),
	}
	o.loadStateLocked()
	if len(o.deviceKey) == 0 {
		key := make([]byte, 32)
		if _, err := rand.Read(key); err == nil {
			o.deviceKey = key
		}
		// Persist the freshly generated device key right away so remembered
		// browsers survive a restart even before any other OAuth change.
		o.saveStateLocked()
	}
	o.reapLocked(o.now())
	return o
}

func (o *relayOAuth) reapLocked(now time.Time) {
	for id, consent := range o.consents {
		if now.After(consent.Expires.Add(relayConsentGrace)) {
			delete(o.consents, id)
		}
	}
	for code, entry := range o.codes {
		if now.After(entry.Expires) {
			delete(o.codes, code)
		}
	}
	for token, grant := range o.access {
		if now.After(grant.Expires) {
			delete(o.access, token)
		}
	}
	for token, grant := range o.refresh {
		if now.After(grant.Expires) {
			delete(o.refresh, token)
		}
	}
}

func evictRelayUntil[V any](entries map[string]V, limit int, expiry func(V) time.Time) {
	for len(entries) >= limit {
		var oldestKey string
		var oldest time.Time
		for key, value := range entries {
			if oldestKey == "" || expiry(value).Before(oldest) {
				oldestKey, oldest = key, expiry(value)
			}
		}
		if oldestKey == "" {
			return
		}
		delete(entries, oldestKey)
	}
}

// resourceURL is the protected resource identifier advertised to MCP clients.
func (r *Relay) resourceURL(req *http.Request) string {
	return r.publicOrigin(req) + "/mcp"
}

func trimResourceSlash(raw string) string {
	return strings.TrimRight(strings.TrimSpace(raw), "/")
}

// lookupAccessToken returns the grant for a relay access token, or nil when
// the token is unknown or expired.
func (r *Relay) lookupAccessToken(token string) *relayGrant {
	if token == "" {
		return nil
	}
	o := r.oauth
	o.mu.Lock()
	defer o.mu.Unlock()
	grant := o.access[token]
	if grant == nil {
		return nil
	}
	if o.now().After(grant.Expires) {
		delete(o.access, token)
		o.saveStateLocked()
		return nil
	}
	return grant
}

func relayMethodNotAllowed(w http.ResponseWriter) {
	w.Header().Set("Allow", "GET, POST")
	writeRelayError(w, http.StatusMethodNotAllowed, "method_not_allowed", "Method not allowed")
}

func writeRelayOAuthError(w http.ResponseWriter, status int, code, description string) {
	writeRelayJSON(w, status, map[string]string{"error": code, "error_description": description})
}

func writeRelayOAuthJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type, Mcp-Session-Id, Mcp-Protocol-Version")
	writeRelayJSON(w, status, payload)
}

func relayRandomSecret(byteCount int) (string, error) {
	buf := make([]byte, byteCount)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

// handleProtectedResourceMetadata serves RFC 9728 metadata for the shared MCP
// endpoint so clients discover the relay as their authorization server.
func (r *Relay) handleProtectedResourceMetadata(w http.ResponseWriter, req *http.Request) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Methods", "GET, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
	if req.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if req.Method != http.MethodGet {
		relayMethodNotAllowed(w)
		return
	}
	origin := r.publicOrigin(req)
	writeRelayJSON(w, http.StatusOK, map[string]any{
		"resource":                 origin + "/mcp",
		"authorization_servers":    []string{origin},
		"bearer_methods_supported": []string{"header"},
		"resource_name":            "RTA 銷售分析 MCP",
	})
}

// handleAuthServerMetadata serves RFC 8414 metadata for the relay's OAuth
// server (also at the OpenID Connect discovery path some clients try).
func (r *Relay) handleAuthServerMetadata(w http.ResponseWriter, req *http.Request) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Methods", "GET, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
	if req.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if req.Method != http.MethodGet {
		relayMethodNotAllowed(w)
		return
	}
	origin := r.publicOrigin(req)
	writeRelayJSON(w, http.StatusOK, map[string]any{
		"issuer":                                origin,
		"authorization_endpoint":                origin + "/authorize",
		"token_endpoint":                        origin + "/token",
		"registration_endpoint":                 origin + "/register",
		"response_types_supported":              []string{"code"},
		"response_modes_supported":              []string{"query"},
		"grant_types_supported":                 []string{"authorization_code", "refresh_token"},
		"token_endpoint_auth_methods_supported": []string{"none", "client_secret_post", "client_secret_basic"},
		"code_challenge_methods_supported":      []string{"S256"},
	})
}

func validRelayRedirectURI(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme == "" || u.Fragment != "" || u.User != nil || len(raw) > 2048 {
		return false
	}
	host := u.Hostname()
	switch strings.ToLower(u.Scheme) {
	case "https":
		return host != ""
	case "http":
		if host == "localhost" {
			return true
		}
		ip := net.ParseIP(host)
		return ip != nil && ip.IsLoopback()
	case "javascript", "data", "vbscript", "file", "about", "blob":
		return false
	default:
		for _, c := range u.Scheme {
			if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '+' || c == '-' || c == '.') {
				return false
			}
		}
		return u.Host != "" || u.Path != ""
	}
}

// relayPKCEChallenge returns the S256 challenge for a verifier.
func relayPKCEChallenge(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

func (r *Relay) handleRegister(w http.ResponseWriter, req *http.Request) {
	contentType := strings.ToLower(strings.TrimSpace(strings.Split(req.Header.Get("Content-Type"), ";")[0]))
	if contentType != "application/json" {
		writeRelayOAuthError(w, http.StatusBadRequest, "invalid_client_metadata", "JSON registration metadata required")
		return
	}
	var body struct {
		RedirectURIs            []string `json:"redirect_uris"`
		TokenEndpointAuthMethod string   `json:"token_endpoint_auth_method"`
		GrantTypes              []string `json:"grant_types"`
		ResponseTypes           []string `json:"response_types"`
		ClientName              string   `json:"client_name"`
		Scope                   string   `json:"scope"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, req.Body, relayMaxRequestBytes))
	if err := decoder.Decode(&body); err != nil {
		writeRelayOAuthError(w, http.StatusBadRequest, "invalid_client_metadata", "invalid JSON body")
		return
	}
	if len(body.RedirectURIs) == 0 || len(body.RedirectURIs) > 8 {
		writeRelayOAuthError(w, http.StatusBadRequest, "invalid_redirect_uri", "one to eight redirect_uris are required")
		return
	}
	for _, uri := range body.RedirectURIs {
		if !validRelayRedirectURI(uri) {
			writeRelayOAuthError(w, http.StatusBadRequest, "invalid_redirect_uri", "redirect_uris must be https, loopback http, or an application scheme")
			return
		}
	}
	method := strings.TrimSpace(body.TokenEndpointAuthMethod)
	switch method {
	case "", "none":
		method = "none"
	case "client_secret_post", "client_secret_basic":
	default:
		writeRelayOAuthError(w, http.StatusBadRequest, "invalid_client_metadata", "unsupported token_endpoint_auth_method")
		return
	}
	grants := body.GrantTypes
	if len(grants) == 0 {
		grants = []string{"authorization_code", "refresh_token"}
	}
	hasAuthCode := false
	for _, grant := range grants {
		if grant == "authorization_code" {
			hasAuthCode = true
		} else if grant != "refresh_token" {
			writeRelayOAuthError(w, http.StatusBadRequest, "invalid_client_metadata", "unsupported grant_types")
			return
		}
	}
	if !hasAuthCode {
		writeRelayOAuthError(w, http.StatusBadRequest, "invalid_client_metadata", "authorization_code grant is required")
		return
	}
	for _, responseType := range body.ResponseTypes {
		if responseType != "code" {
			writeRelayOAuthError(w, http.StatusBadRequest, "invalid_client_metadata", "only response_type=code is supported")
			return
		}
	}
	name := strings.TrimSpace(body.ClientName)
	if name == "" {
		name = "MCP client"
	}
	if len(name) > 120 {
		name = name[:120]
	}
	clientID, err := relayRandomSecret(18)
	if err != nil {
		writeRelayOAuthError(w, http.StatusInternalServerError, "server_error", "cannot allocate client")
		return
	}
	clientID = "rta_relay_" + clientID
	secret := ""
	if method != "none" {
		secret, err = relayRandomSecret(32)
		if err != nil {
			writeRelayOAuthError(w, http.StatusInternalServerError, "server_error", "cannot allocate client secret")
			return
		}
	}
	o := r.oauth
	now := o.now()
	o.mu.Lock()
	o.reapLocked(now)
	evictRelayUntil(o.clients, relayMaxClients, func(c *relayClient) time.Time { return c.Created })
	client := &relayClient{
		ID:           clientID,
		Secret:       secret,
		Name:         name,
		RedirectURIs: append([]string(nil), body.RedirectURIs...),
		AuthMethod:   method,
		GrantTypes:   append([]string(nil), grants...),
		Created:      now,
	}
	o.clients[client.ID] = client
	o.saveStateLocked()
	o.mu.Unlock()
	r.cfg.Logger.Printf("mcptunnel: dynamic client %s registered (%q)", client.ID, client.Name)

	response := map[string]any{
		"client_id":                  client.ID,
		"client_id_issued_at":        now.Unix(),
		"client_name":                client.Name,
		"redirect_uris":              client.RedirectURIs,
		"grant_types":                client.GrantTypes,
		"response_types":             []string{"code"},
		"token_endpoint_auth_method": client.AuthMethod,
	}
	if client.Secret != "" {
		response["client_secret"] = client.Secret
		response["client_secret_expires_at"] = 0
	}
	if scope := strings.TrimSpace(body.Scope); scope != "" {
		response["scope"] = scope
	}
	writeRelayOAuthJSON(w, http.StatusCreated, response)
}

// relaySessionOption is one connected session shown on the login page.
type relaySessionOption struct {
	ID       string
	Name     string
	Label    string
	Selected bool
	// Trusted means this browser already approved this session's pairing code
	// and chose to be remembered, so re-approving it needs no code.
	Trusted bool
}

func (r *Relay) onlineSessionOptions(selectedID string, trusted map[string]deviceTrust) []relaySessionOption {
	r.mu.Lock()
	tunnels := make([]*tunnel, 0, len(r.tunnels))
	for _, t := range r.tunnels {
		tunnels = append(tunnels, t)
	}
	r.mu.Unlock()
	options := make([]relaySessionOption, 0, len(tunnels))
	for _, t := range tunnels {
		t.mu.Lock()
		connected := t.active != nil
		name := t.name
		codeHash := t.codeHash
		t.mu.Unlock()
		if !connected {
			continue
		}
		if name == "" {
			name = "RTA MCP session"
		}
		isTrusted := false
		if trust, ok := trusted[t.id]; ok {
			isTrusted = subtle.ConstantTimeCompare([]byte(trust.Code), []byte(sessionCodeFingerprint(codeHash))) == 1
		}
		options = append(options, relaySessionOption{
			ID:       t.id,
			Name:     name,
			Label:    fmt.Sprintf("%s (%s)", name, t.id),
			Selected: t.id == selectedID,
			Trusted:  isTrusted,
		})
	}
	sort.Slice(options, func(i, j int) bool { return options[i].ID < options[j].ID })
	return options
}

// sessionCodeFingerprintOf returns the pairing-code fingerprint of a
// connected session, or "" when it is unknown or offline.
func (r *Relay) sessionCodeFingerprintOf(sessionID string) string {
	r.mu.Lock()
	t := r.tunnels[sessionID]
	r.mu.Unlock()
	if t == nil {
		return ""
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.active == nil {
		return ""
	}
	return sessionCodeFingerprint(t.codeHash)
}

const (
	sessionCodeOK = iota
	sessionMissing
	sessionBadCode
)

// checkSessionCode reports whether sessionID is a connected tunnel whose
// pairing code matches normalizedCode.
func (r *Relay) checkSessionCode(sessionID, normalizedCode string) int {
	if sessionID == "" || normalizedCode == "" {
		return sessionMissing
	}
	r.mu.Lock()
	t := r.tunnels[sessionID]
	r.mu.Unlock()
	if t == nil {
		return sessionMissing
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.active == nil {
		return sessionMissing
	}
	sum := sessionCodeHash(normalizedCode)
	if subtle.ConstantTimeCompare(sum[:], t.codeHash[:]) != 1 {
		return sessionBadCode
	}
	return sessionCodeOK
}

var relayConsentPage = template.Must(template.New("relay-consent").Parse(`<!doctype html>
<html lang="zh-Hant">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
{{if not .Sessions}}<meta http-equiv="refresh" content="5">{{end}}
<title>RTA MCP Relay — 選擇連線 Session / Authorize</title>
<style>
body{font-family:system-ui,-apple-system,"Segoe UI","Microsoft JhengHei",sans-serif;background:#f4f6f8;color:#16232a;margin:0;padding:32px 16px}
.card{max-width:560px;margin:0 auto;background:#fff;border-radius:14px;box-shadow:0 2px 16px rgba(0,0,0,.08);padding:28px}
h1{font-size:20px;margin:0 0 6px}
.sub{color:#55666f;font-size:13px;margin:0 0 20px}
dl{display:grid;grid-template-columns:110px 1fr;gap:8px 12px;font-size:13px;margin:0 0 20px}
dt{color:#55666f}
dd{margin:0;word-break:break-all}
.warn{background:#fff7e6;border:1px solid #f0d49a;color:#7a5200;border-radius:10px;padding:12px;font-size:13px;margin:0 0 18px}
.error{background:#fdecec;border:1px solid #f1b5b5;color:#8a1f1f;border-radius:10px;padding:12px;font-size:13px;margin:0 0 18px}
fieldset{border:1px solid #d6dee3;border-radius:10px;padding:10px 12px;margin:0 0 16px}
legend{font-size:13px;font-weight:600;padding:0 4px}
.session{display:flex;gap:8px;align-items:flex-start;padding:8px 4px;font-size:14px;border-bottom:1px solid #eef2f4}
.session:last-child{border-bottom:0}
.session small{display:block;color:#55666f}
.session .remembered{color:#087f78;font-weight:600}
.empty{color:#55666f;font-size:13px;padding:6px 4px}
label.code{display:block;font-size:13px;font-weight:600;margin:0 0 6px}
input[type=text]{width:100%;box-sizing:border-box;padding:10px 12px;border:1px solid #c9d3d9;border-radius:8px;font-size:16px;letter-spacing:.12em;text-transform:uppercase;margin:0 0 14px}
label.remember{display:flex;gap:8px;align-items:center;font-size:13px;color:#33454e;margin:0 0 16px}
label.remember input{margin:0}
.actions{display:flex;gap:10px;justify-content:flex-end}
button{min-height:38px;padding:0 18px;border-radius:8px;font-size:14px;font-weight:600;cursor:pointer;border:1px solid #c9d3d9;background:#fff;color:#16232a}
button.primary{background:#087f78;border-color:#087f78;color:#fff}
</style>
</head>
<body>
<main class="card">
<h1>選擇要授權的本機 Session / Choose a session</h1>
<p class="sub">RTA 銷售分析 MCP (Model Context Protocol) · mcp.rtasales.com</p>
{{if .Error}}<p class="error">{{.Error}}</p>{{end}}
<dl>
<dt>用戶端 / Client</dt><dd>{{.ClientName}}<br><span style="color:#55666f">{{.ClientID}}</span></dd>
<dt>回呼 / Redirect</dt><dd>{{.RedirectURI}}</dd>
<dt>資源 / Resource</dt><dd>{{.Resource}}</dd>
{{if .Scope}}<dt>Scope</dt><dd>{{.Scope}}</dd>{{end}}
</dl>
<form method="post" action="/authorize">
<input type="hidden" name="request_id" value="{{.RequestID}}">
<input type="hidden" name="return_to" value="{{.ReturnTo}}">
<fieldset>
<legend>本機 Session / Local sessions online now</legend>
{{if .Sessions}}
{{range .Sessions}}
<label class="session">
<input type="radio" name="session_id" value="{{.ID}}" {{if .Selected}}checked{{end}} required>
<span>{{.Name}}<small>{{.ID}}{{if .Trusted}} · <span class="remembered">已記住此瀏覽器，免再輸入配對碼 / remembered — no code needed</span>{{end}}</small></span>
</label>
{{end}}
{{else}}
<div class="empty">目前沒有已連線的 session。請先在本機啟動 MCP Relay（rta-tunnel 或桌面 App 的 Relay 頁面），此頁會自動重新整理。<br>No session is connected yet. Start the connector on your machine (rta-tunnel or the desktop app's Relay page); this page refreshes automatically.</div>
{{end}}
</fieldset>
<label class="code" for="access_code">Session 配對碼（已記住的 session 免填）/ Session pairing code</label>
<input id="access_code" name="access_code" type="text" autocomplete="off" autocapitalize="characters" spellcheck="false" placeholder="XXXX-XXXX" value="{{.AccessCode}}">
<label class="remember"><input type="checkbox" name="remember" value="1" checked> 記住此瀏覽器 90 天（下次免輸入配對碼） / Remember this browser</label>
<p class="warn">配對碼顯示在你要連線的電腦上（rta-tunnel 日誌或桌面 App 的 MCP Relay 頁面）。只能授權你本人持有配對碼的 session。若這不是你剛啟動的連線，請按「拒絕」。</p>
<div class="actions">
<button type="submit" name="decision" value="deny" formnovalidate>拒絕 / Deny</button>
<button type="submit" name="decision" value="approve" class="primary">核准 / Approve</button>
</div>
</form>
</main>
</body>
</html>`))

type relayConsentData struct {
	ClientName  string
	ClientID    string
	RedirectURI string
	Resource    string
	Scope       string
	RequestID   string
	ReturnTo    string
	Sessions    []relaySessionOption
	Error       string
	AccessCode  string
}

func setRelayConsentHeaders(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Pragma", "no-cache")
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; form-action 'self'; frame-ancestors 'none'; base-uri 'none'")
}

func (r *Relay) renderRelayConsent(w http.ResponseWriter, status int, client *relayClient, consent *relayConsent, resource, errorMessage, selectedID string, trusted map[string]deviceTrust) {
	data := relayConsentData{
		ClientName:  client.Name,
		ClientID:    client.ID,
		RedirectURI: consent.RedirectURI,
		Resource:    resource,
		Scope:       consent.Scope,
		RequestID:   consent.ID,
		ReturnTo:    consent.ReturnTo,
		Sessions:    r.onlineSessionOptions(selectedID, trusted),
		Error:       errorMessage,
		AccessCode:  "",
	}
	setRelayConsentHeaders(w)
	w.WriteHeader(status)
	_ = relayConsentPage.Execute(w, data)
}

var relayNoticePage = template.Must(template.New("relay-notice").Parse(`<!doctype html>
<html lang="zh-Hant">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>RTA MCP Relay — {{.Title}}</title>
<style>
body{font-family:system-ui,-apple-system,"Segoe UI","Microsoft JhengHei",sans-serif;background:#f4f6f8;color:#16232a;margin:0;padding:32px 16px}
.card{max-width:560px;margin:0 auto;background:#fff;border-radius:14px;box-shadow:0 2px 16px rgba(0,0,0,.08);padding:28px}
h1{font-size:20px;margin:0 0 10px}
p{font-size:14px;line-height:1.6;color:#33454e;margin:0 0 10px;white-space:pre-line}
</style>
</head>
<body>
<main class="card">
<h1>{{.Title}}</h1>
<p>{{.Message}}</p>
</main>
</body>
</html>`))

func renderRelayNotice(w http.ResponseWriter, status int, title, message string) {
	setRelayConsentHeaders(w)
	w.WriteHeader(status)
	_ = relayNoticePage.Execute(w, struct{ Title, Message string }{Title: title, Message: message})
}

var relayLandingPage = template.Must(template.New("relay-landing").Parse(`<!doctype html>
<html lang="zh-Hant">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>RTA 銷售分析 MCP Relay</title>
<style>
body{font-family:system-ui,-apple-system,"Segoe UI","Microsoft JhengHei",sans-serif;background:#f4f6f8;color:#16232a;margin:0;padding:32px 16px}
.card{max-width:620px;margin:0 auto;background:#fff;border-radius:14px;box-shadow:0 2px 16px rgba(0,0,0,.08);padding:28px}
h1{font-size:22px;margin:0 0 8px}
.lead{font-size:14px;line-height:1.7;color:#33454e;margin:0 0 18px}
ol{font-size:14px;line-height:1.7;color:#33454e;padding-left:22px;margin:0 0 18px}
li{margin:0 0 8px}
code{font-family:ui-monospace,SFMono-Regular,Consolas,monospace;font-size:13px;background:#eef3f5;border-radius:6px;padding:2px 6px;word-break:break-all}
.status{background:#eef7f6;border:1px solid #b9dfdb;color:#0a5f5a;border-radius:10px;padding:12px;font-size:13px;margin:0 0 14px}
.foot{font-size:12px;color:#55666f;line-height:1.7;margin:0}
</style>
</head>
<body>
<main class="card">
<h1>RTA 銷售分析 MCP Relay</h1>
<p class="lead">這是 RTA 銷售分析 MCP 的公開中繼站。所有 AI 用戶端（Microsoft Copilot Studio、ChatGPT、Claude、VS Code 等）都使用同一個 MCP URL；連線時再於登入頁選擇要連到哪一台電腦上的 rta-mcp，不需要為每台電腦設定不同網址。</p>
<ol>
<li>在 AI 用戶端新增遠端 MCP 伺服器，URL 填 <code>{{.Endpoint}}</code>，需要驗證時選擇 OAuth／依畫面登入。</li>
<li>瀏覽器會開啟此站台的登入頁：選擇你要連線的本機 session（電腦名稱），輸入桌面 App 的 MCP Relay 頁或 rta-tunnel 啟動時顯示的配對碼 <code>XXXX-XXXX</code>，再按「核准」。</li>
<li>勾選「記住此瀏覽器」後，同一台電腦下次重新登入只要選取已記住的 session 直接按「核准」，不必再輸入配對碼。</li>
</ol>
<p class="status">目前有 {{.Online}} 個本機 session 上線中（名稱與配對在登入頁顯示）。</p>
<p class="foot">MCP endpoint：<code>{{.Endpoint}}</code><br>OAuth metadata：<code>{{.Origin}}/.well-known/oauth-protected-resource/mcp</code></p>
</main>
</body>
</html>`))

// handleLanding serves a small human-readable page at "/" so opening the MCP
// host in a browser explains how to connect instead of showing a 404.
func (r *Relay) handleLanding(w http.ResponseWriter, req *http.Request) {
	if req.Method != http.MethodGet && req.Method != http.MethodHead {
		relayMethodNotAllowed(w)
		return
	}
	origin := r.publicOrigin(req)
	setRelayConsentHeaders(w)
	_ = relayLandingPage.Execute(w, struct {
		Origin   string
		Endpoint string
		Online   int
	}{
		Origin:   origin,
		Endpoint: origin + "/mcp",
		Online:   r.Stats().Connected,
	})
}

func relayRedirectAuthorize(w http.ResponseWriter, req *http.Request, redirectURI, state, code, errCode string) {
	target, err := url.Parse(redirectURI)
	if err != nil {
		http.Error(w, "invalid redirect_uri", http.StatusBadRequest)
		return
	}
	query := target.Query()
	if errCode != "" {
		query.Set("error", errCode)
	} else {
		query.Set("code", code)
	}
	if state != "" {
		query.Set("state", state)
	}
	target.RawQuery = query.Encode()
	w.Header().Set("Cache-Control", "no-store")
	http.Redirect(w, req, target.String(), http.StatusFound)
}

// authorizeReturnToQuery extracts the OAuth query parameters from the
// /authorize request URI carried by a consent form. It accepts only a
// same-origin /authorize path so the hidden field cannot be abused as an open
// redirect.
func authorizeReturnToQuery(raw string) (url.Values, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" || len(raw) > relayMaxRequestBytes || raw[0] != '/' || strings.HasPrefix(raw, "//") {
		return nil, false
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "" || u.Host != "" || u.User != nil || u.Fragment != "" || u.Path != "/authorize" {
		return nil, false
	}
	return u.Query(), true
}

// createConsentForAuthorize validates an /authorize query exactly like a fresh
// authorization request and stores a pending consent for it. returnTo is the
// original request URI embedded in the form so a stale submission can rebuild
// the consent. On failure the appropriate response is written and ok is false.
func (r *Relay) createConsentForAuthorize(w http.ResponseWriter, req *http.Request, query url.Values, returnTo string) (*relayClient, *relayConsent, bool) {
	clientID := query.Get("client_id")
	redirectURI := query.Get("redirect_uri")
	state := query.Get("state")
	o := r.oauth
	o.mu.Lock()
	client := o.clients[clientID]
	o.mu.Unlock()
	if client == nil {
		// Dynamic client registrations are persisted, but an AI client may
		// still hold a client_id from before the state file existed (or from a
		// wiped state). Dynamic registration is open to anyone, so re-adopting
		// the unknown id as a public PKCE client bound to this authorize
		// request's redirect URI is equivalent and avoids a dead-end page.
		if adopted := r.adoptAuthorizeClient(clientID, redirectURI); adopted != nil {
			client = adopted
		}
	}
	if client == nil {
		renderRelayNotice(w, http.StatusBadRequest,
			"未知的用戶端 / Unknown client",
			"發起授權的應用程式尚未在此 Relay 註冊（Relay 可能曾重新啟動或狀態已清除）。\n請關閉此頁面，回到 AI 服務（例如 Copilot Studio、ChatGPT、Claude）刪除舊連線後重新新增／連線，讓它重新註冊並開啟新的授權頁面。\nThis client is not registered with this relay. Close this tab and re-add/reconnect the server in your AI client so it registers again.")
		return nil, nil, false
	}
	registered := false
	for _, uri := range client.RedirectURIs {
		if uri == redirectURI {
			registered = true
			break
		}
	}
	if !registered {
		http.Error(w, "redirect_uri is not registered for this client", http.StatusBadRequest)
		return nil, nil, false
	}
	if query.Get("response_type") != "code" {
		relayRedirectAuthorize(w, req, redirectURI, state, "", "unsupported_response_type")
		return nil, nil, false
	}
	challenge := query.Get("code_challenge")
	if len(challenge) < 43 || len(challenge) > 128 || query.Get("code_challenge_method") != "S256" {
		relayRedirectAuthorize(w, req, redirectURI, state, "", "invalid_request")
		return nil, nil, false
	}
	resource := strings.TrimSpace(query.Get("resource"))
	if resource != "" && trimResourceSlash(resource) != trimResourceSlash(r.resourceURL(req)) {
		relayRedirectAuthorize(w, req, redirectURI, state, "", "invalid_target")
		return nil, nil, false
	}
	if resource == "" {
		resource = r.resourceURL(req)
	}
	scope := strings.TrimSpace(query.Get("scope"))
	if len(scope) > 256 {
		relayRedirectAuthorize(w, req, redirectURI, state, "", "invalid_scope")
		return nil, nil, false
	}
	consentID, err := relayRandomSecret(18)
	if err != nil {
		relayRedirectAuthorize(w, req, redirectURI, state, "", "server_error")
		return nil, nil, false
	}
	now := o.now()
	o.mu.Lock()
	o.reapLocked(now)
	evictRelayUntil(o.consents, relayMaxConsents, func(c *relayConsent) time.Time { return c.Expires })
	consent := &relayConsent{
		ID:            consentID,
		ClientID:      client.ID,
		RedirectURI:   redirectURI,
		State:         state,
		CodeChallenge: challenge,
		Scope:         scope,
		Resource:      resource,
		ReturnTo:      returnTo,
		Expires:       now.Add(relayConsentTTL),
	}
	o.consents[consentID] = consent
	o.saveStateLocked()
	o.mu.Unlock()
	return client, consent, true
}

func (r *Relay) handleAuthorizeGet(w http.ResponseWriter, req *http.Request) {
	query := req.URL.Query()
	returnTo := req.URL.RequestURI()
	if len(returnTo) > relayMaxRequestBytes {
		returnTo = ""
	}
	client, consent, ok := r.createConsentForAuthorize(w, req, query, returnTo)
	if !ok {
		return
	}
	resource := consent.Resource

	trusted := r.trustedSessions(req)
	selected := ""
	sessions := r.onlineSessionOptions("", trusted)
	if len(sessions) == 1 {
		selected = sessions[0].ID
	} else {
		// With several sessions online, preselect the one this browser has
		// already paired with when there is exactly one such session.
		trustedID := ""
		trustedCount := 0
		for _, session := range sessions {
			if session.Trusted {
				trustedID = session.ID
				trustedCount++
			}
		}
		if trustedCount == 1 {
			selected = trustedID
		}
	}
	r.renderRelayConsent(w, http.StatusOK, client, consent, resource, "", selected, trusted)
}

func (r *Relay) handleAuthorizePost(w http.ResponseWriter, req *http.Request) {
	req.Body = http.MaxBytesReader(w, req.Body, relayMaxRequestBytes)
	if err := req.ParseForm(); err != nil {
		http.Error(w, "invalid form submission", http.StatusBadRequest)
		return
	}
	requestID := req.PostForm.Get("request_id")
	decision := req.PostForm.Get("decision")
	trusted := r.trustedSessions(req)
	o := r.oauth

	o.mu.Lock()
	o.reapLocked(o.now())
	consent := o.consents[requestID]
	o.mu.Unlock()

	if consent == nil {
		// The consent may be gone because the relay restarted without this
		// request in its state, the form sat open past its lifetime, or the
		// page was resubmitted after the request completed. The form carries
		// the original /authorize query, so a fresh pending consent can be
		// rebuilt and this very submission can still complete instead of
		// dead-ending on an "expired" notice.
		returnTo := strings.TrimSpace(req.PostForm.Get("return_to"))
		query, recoverable := authorizeReturnToQuery(returnTo)
		if !recoverable {
			r.cfg.Logger.Printf("mcptunnel: authorize form expired without recovery data")
			renderRelayNotice(w, http.StatusBadRequest,
				"授權請求已失效 / Authorization request expired",
				"此授權頁面已失效（Relay 可能曾重新啟動，或這個請求已完成）。\n請關閉此頁面，回到 AI 服務（例如 Copilot Studio、ChatGPT、Claude）重新按連線／授權，再開啟新的授權頁面。\nThis authorization page is no longer valid. Close this tab and start the connection again from your AI client.")
			return
		}
		_, fresh, ok := r.createConsentForAuthorize(w, req, query, returnTo)
		if !ok {
			return
		}
		r.cfg.Logger.Printf("mcptunnel: authorize form re-issued for client %s", fresh.ClientID)
		requestID = fresh.ID
	}

	o.mu.Lock()
	now := o.now()
	o.reapLocked(now)
	consent = o.consents[requestID]
	if consent == nil {
		o.mu.Unlock()
		renderRelayNotice(w, http.StatusBadRequest,
			"授權請求已失效 / Authorization request expired",
			"此授權頁面已失效（Relay 可能曾重新啟動，或這個請求已完成）。\n請關閉此頁面，回到 AI 服務（例如 Copilot Studio、ChatGPT、Claude）重新按連線／授權，再開啟新的授權頁面。\nThis authorization page is no longer valid. Close this tab and start the connection again from your AI client.")
		return
	}
	rotated := false
	if now.After(consent.Expires) {
		newID, err := relayRandomSecret(18)
		if err != nil {
			o.mu.Unlock()
			renderRelayNotice(w, http.StatusInternalServerError, "伺服器錯誤 / Server error", "無法重新建立授權請求，請關閉此頁面並從 AI 服務重新連線。\nCould not refresh the authorization request. Close this tab and retry from your AI client.")
			return
		}
		fresh := &relayConsent{
			ID:            newID,
			ClientID:      consent.ClientID,
			RedirectURI:   consent.RedirectURI,
			State:         consent.State,
			CodeChallenge: consent.CodeChallenge,
			Scope:         consent.Scope,
			Resource:      consent.Resource,
			ReturnTo:      consent.ReturnTo,
			Expires:       now.Add(relayConsentTTL),
		}
		delete(o.consents, requestID)
		evictRelayUntil(o.consents, relayMaxConsents, func(c *relayConsent) time.Time { return c.Expires })
		o.consents[newID] = fresh
		consent = fresh
		rotated = true
		o.saveStateLocked()
	}
	client := o.clients[consent.ClientID]
	if client == nil {
		delete(o.consents, consent.ID)
		o.saveStateLocked()
		o.mu.Unlock()
		renderRelayNotice(w, http.StatusBadRequest,
			"用戶端已失效 / Client no longer registered",
			"發起授權的應用程式已失效，請關閉此頁面並從 AI 服務重新連線。\nThe client that started this authorization is no longer registered. Close this tab and retry from your AI client.")
		return
	}
	if rotated {
		snap := *consent
		o.mu.Unlock()
		selected := strings.TrimSpace(req.PostForm.Get("session_id"))
		r.renderRelayConsent(w, http.StatusBadRequest, client, &snap, snap.Resource,
			"授權請求已過期，已重新整理此頁面。請重新確認 session（已記住的 session 免輸入配對碼）後再按核准。The authorization request expired; the form was refreshed. Confirm the session (no pairing code is needed for remembered sessions) and approve again.", selected, trusted)
		return
	}
	if decision == "deny" {
		redirectURI, state := consent.RedirectURI, consent.State
		delete(o.consents, requestID)
		o.saveStateLocked()
		o.mu.Unlock()
		relayRedirectAuthorize(w, req, redirectURI, state, "", "access_denied")
		return
	}
	if decision != "approve" {
		o.mu.Unlock()
		http.Error(w, "invalid decision", http.StatusBadRequest)
		return
	}
	consentSnapshot := *consent
	o.mu.Unlock()

	sessionID := strings.TrimSpace(req.PostForm.Get("session_id"))
	accessCode := NormalizeSessionCode(req.PostForm.Get("access_code"))
	remember := req.PostForm.Get("remember") != ""
	result := sessionMissing
	trustedSession := sessionID != "" && r.sessionTrusted(sessionID, trusted)
	if sessionID != "" && accessCode == "" && trustedSession {
		// This browser already entered the pairing code for this session and
		// chose to be remembered; re-approving it needs no code.
		result = sessionCodeOK
	} else if sessionID != "" && accessCode == "" {
		// Distinguish an empty pairing-code field from an offline session so
		// users are told exactly what to fill in.
		r.renderRelayConsent(w, http.StatusBadRequest, client, &consentSnapshot, consentSnapshot.Resource, "請輸入此 session 的配對碼（桌面 App 的 MCP Relay 頁或 rta-tunnel 啟動時會顯示，格式 XXXX-XXXX）。Enter this session's pairing code (shown on the desktop app's MCP Relay page or by rta-tunnel at startup, format XXXX-XXXX).", sessionID, trusted)
		return
	} else if sessionID != "" {
		result = r.checkSessionCode(sessionID, accessCode)
	}

	switch result {
	case sessionCodeOK:
		o.mu.Lock()
		current := o.consents[requestID]
		if current == nil {
			o.mu.Unlock()
			renderRelayNotice(w, http.StatusBadRequest,
				"授權請求已失效 / Authorization request expired",
				"此授權頁面已失效（可能已完成或已過期）。\n請關閉此頁面，回到 AI 服務重新按連線／授權，再開啟新的授權頁面。\nThis authorization page is no longer valid. Close this tab and start the connection again from your AI client.")
			return
		}
		code, err := relayRandomSecret(32)
		if err != nil {
			delete(o.consents, requestID)
			o.mu.Unlock()
			relayRedirectAuthorize(w, req, current.RedirectURI, current.State, "", "server_error")
			return
		}
		now := o.now()
		evictRelayUntil(o.codes, relayMaxCodes, func(c *relayCode) time.Time { return c.Expires })
		o.codes[code] = &relayCode{
			ClientID:      current.ClientID,
			RedirectURI:   current.RedirectURI,
			CodeChallenge: current.CodeChallenge,
			Scope:         current.Scope,
			Resource:      current.Resource,
			TunnelID:      sessionID,
			Expires:       now.Add(relayCodeTTL),
		}
		redirectURI, state, clientID := current.RedirectURI, current.State, current.ClientID
		delete(o.consents, requestID)
		o.saveStateLocked()
		o.mu.Unlock()
		r.cfg.Logger.Printf("mcptunnel: session %s authorized for client %s", sessionID, clientID)
		if fingerprint := r.sessionCodeFingerprintOf(sessionID); fingerprint != "" {
			r.writeDeviceCookie(w, req, sessionID, fingerprint, remember)
		}
		relayRedirectAuthorize(w, req, redirectURI, state, code, "")
	case sessionBadCode:
		o.mu.Lock()
		current := o.consents[requestID]
		if current == nil {
			o.mu.Unlock()
			renderRelayNotice(w, http.StatusBadRequest,
				"授權請求已失效 / Authorization request expired",
				"此授權頁面已失效（可能已完成或已過期）。\n請關閉此頁面，回到 AI 服務重新按連線／授權，再開啟新的授權頁面。\nThis authorization page is no longer valid. Close this tab and start the connection again from your AI client.")
			return
		}
		current.FailedAttempts++
		attempts := current.FailedAttempts
		if attempts >= relayMaxCodeAttempts {
			delete(o.consents, requestID)
		}
		o.saveStateLocked()
		o.mu.Unlock()
		r.cfg.Logger.Printf("mcptunnel: pairing code rejected for session %s (attempt %d/%d)", sessionID, attempts, relayMaxCodeAttempts)
		if attempts >= relayMaxCodeAttempts {
			http.Error(w, "too many incorrect session codes; close this page and start the connection again", http.StatusTooManyRequests)
			return
		}
		r.renderRelayConsent(w, http.StatusBadRequest, client, &consentSnapshot, consentSnapshot.Resource, "配對碼不正確，請確認所選 session 與電腦上顯示的配對碼。Incorrect session pairing code.", sessionID, trusted)
	default:
		message := "請選擇已連線的 session，並輸入該 session 的配對碼（已記住的 session 免填）。Select a connected session and enter its pairing code (not needed for remembered sessions)."
		if sessionID != "" {
			message = "找不到此 session，或該 session 目前已離線。Session not found or offline."
		}
		r.cfg.Logger.Printf("mcptunnel: authorize rejected for session %q (missing or offline)", sessionID)
		r.renderRelayConsent(w, http.StatusBadRequest, client, &consentSnapshot, consentSnapshot.Resource, message, sessionID, trusted)
	}
}

func relayClientAuthOK(client *relayClient, secret string, usedBasic bool) bool {
	switch client.AuthMethod {
	case "none":
		return true
	case "client_secret_basic":
		if !usedBasic {
			return false
		}
	case "client_secret_post":
		if usedBasic {
			return false
		}
	}
	if client.Secret == "" || secret == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(client.Secret), []byte(secret)) == 1
}

func (o *relayOAuth) issueLocked(clientID, scope, resource, tunnelID string, now time.Time) (accessToken, refreshToken string, expiresIn int, err error) {
	accessToken, err = relayRandomSecret(32)
	if err != nil {
		return "", "", 0, err
	}
	refreshToken, err = relayRandomSecret(32)
	if err != nil {
		return "", "", 0, err
	}
	evictRelayUntil(o.access, relayMaxAccess, func(g *relayGrant) time.Time { return g.Expires })
	evictRelayUntil(o.refresh, relayMaxRefresh, func(g *relayGrant) time.Time { return g.Expires })
	o.access[accessToken] = &relayGrant{ClientID: clientID, Scope: scope, Resource: resource, TunnelID: tunnelID, Expires: now.Add(relayAccessTokenTTL)}
	o.refresh[refreshToken] = &relayGrant{ClientID: clientID, Scope: scope, Resource: resource, TunnelID: tunnelID, Expires: now.Add(relayRefreshTokenTTL)}
	o.saveStateLocked()
	return accessToken, refreshToken, int(relayAccessTokenTTL / time.Second), nil
}

func writeRelayTokenResponse(w http.ResponseWriter, accessToken, refreshToken, scope string, expiresIn int) {
	response := map[string]any{
		"access_token":  accessToken,
		"token_type":    "Bearer",
		"expires_in":    expiresIn,
		"refresh_token": refreshToken,
	}
	if scope != "" {
		response["scope"] = scope
	}
	writeRelayOAuthJSON(w, http.StatusOK, response)
}

func (r *Relay) handleToken(w http.ResponseWriter, req *http.Request) {
	req.Body = http.MaxBytesReader(w, req.Body, relayMaxRequestBytes)
	if err := req.ParseForm(); err != nil {
		writeRelayOAuthError(w, http.StatusBadRequest, "invalid_request", "cannot parse form body")
		return
	}
	form := req.PostForm
	clientID, secret := form.Get("client_id"), form.Get("client_secret")
	usedBasic := false
	if basicID, basicSecret, ok := req.BasicAuth(); ok {
		clientID, secret, usedBasic = basicID, basicSecret, true
	}
	o := r.oauth
	o.mu.Lock()
	client := o.clients[clientID]
	o.mu.Unlock()
	if client == nil || !relayClientAuthOK(client, secret, usedBasic) {
		r.cfg.Logger.Printf("mcptunnel: token rejected: invalid_client (basic=%t)", usedBasic)
		if usedBasic {
			w.Header().Set("WWW-Authenticate", `Basic realm="rta-mcp-relay"`)
		}
		writeRelayOAuthError(w, http.StatusUnauthorized, "invalid_client", "client authentication failed")
		return
	}
	resourceURL := r.resourceURL(req)
	switch form.Get("grant_type") {
	case "authorization_code":
		codeValue := form.Get("code")
		redirectURI := form.Get("redirect_uri")
		verifier := form.Get("code_verifier")
		if codeValue == "" || redirectURI == "" || len(verifier) < 43 || len(verifier) > 128 {
			r.cfg.Logger.Printf("mcptunnel: token rejected: invalid_request client=%s code=%t redirect_uri=%t verifier_len=%d", client.ID, codeValue != "", redirectURI != "", len(verifier))
			writeRelayOAuthError(w, http.StatusBadRequest, "invalid_request", "code, redirect_uri and a valid code_verifier are required")
			return
		}
		o.mu.Lock()
		now := o.now()
		o.reapLocked(now)
		entry := o.codes[codeValue]
		if entry == nil {
			o.mu.Unlock()
			r.cfg.Logger.Printf("mcptunnel: token rejected: invalid_grant code unknown or expired for client %s", client.ID)
			writeRelayOAuthError(w, http.StatusBadRequest, "invalid_grant", "authorization code is invalid or expired")
			return
		}
		delete(o.codes, codeValue)
		if entry.ClientID != client.ID || entry.RedirectURI != redirectURI || relayPKCEChallenge(verifier) != entry.CodeChallenge {
			o.saveStateLocked()
			o.mu.Unlock()
			r.cfg.Logger.Printf("mcptunnel: token rejected: invalid_grant mismatch for client %s (client=%t redirect=%t pkce=%t)", client.ID, entry.ClientID == client.ID, entry.RedirectURI == redirectURI, relayPKCEChallenge(verifier) == entry.CodeChallenge)
			writeRelayOAuthError(w, http.StatusBadRequest, "invalid_grant", "authorization code is invalid or expired")
			return
		}
		if resource := trimResourceSlash(form.Get("resource")); resource != "" && resource != trimResourceSlash(entry.Resource) && resource != trimResourceSlash(resourceURL) {
			o.saveStateLocked()
			o.mu.Unlock()
			r.cfg.Logger.Printf("mcptunnel: token rejected: invalid_target resource %q for client %s (grant bound to %q)", resource, client.ID, entry.Resource)
			writeRelayOAuthError(w, http.StatusBadRequest, "invalid_target", "resource does not match this authorization server")
			return
		}
		boundResource := entry.Resource
		if boundResource == "" {
			boundResource = resourceURL
		}
		accessToken, refreshToken, expiresIn, err := o.issueLocked(client.ID, entry.Scope, boundResource, entry.TunnelID, now)
		tunnelID := entry.TunnelID
		o.mu.Unlock()
		if err != nil {
			writeRelayOAuthError(w, http.StatusInternalServerError, "server_error", "cannot issue tokens")
			return
		}
		r.cfg.Logger.Printf("mcptunnel: access token issued for client %s tunnel %s", client.ID, tunnelID)
		writeRelayTokenResponse(w, accessToken, refreshToken, entry.Scope, expiresIn)
	case "refresh_token":
		refreshValue := form.Get("refresh_token")
		if refreshValue == "" {
			writeRelayOAuthError(w, http.StatusBadRequest, "invalid_request", "refresh_token is required")
			return
		}
		o.mu.Lock()
		now := o.now()
		o.reapLocked(now)
		grant := o.refresh[refreshValue]
		if grant == nil || grant.ClientID != client.ID || now.After(grant.Expires) {
			o.mu.Unlock()
			r.cfg.Logger.Printf("mcptunnel: refresh rejected: invalid_grant for client %s", client.ID)
			writeRelayOAuthError(w, http.StatusBadRequest, "invalid_grant", "refresh token is invalid or expired")
			return
		}
		if resource := trimResourceSlash(form.Get("resource")); resource != "" && resource != trimResourceSlash(grant.Resource) && resource != trimResourceSlash(resourceURL) {
			o.mu.Unlock()
			r.cfg.Logger.Printf("mcptunnel: refresh rejected: invalid_target resource %q for client %s", resource, client.ID)
			writeRelayOAuthError(w, http.StatusBadRequest, "invalid_target", "resource does not match this authorization server")
			return
		}
		delete(o.refresh, refreshValue)
		accessToken, refreshToken, expiresIn, err := o.issueLocked(client.ID, grant.Scope, grant.Resource, grant.TunnelID, now)
		tunnelID := grant.TunnelID
		o.mu.Unlock()
		if err != nil {
			writeRelayOAuthError(w, http.StatusInternalServerError, "server_error", "cannot issue tokens")
			return
		}
		r.cfg.Logger.Printf("mcptunnel: access token refreshed for client %s tunnel %s", client.ID, tunnelID)
		writeRelayTokenResponse(w, accessToken, refreshToken, grant.Scope, expiresIn)
	default:
		r.cfg.Logger.Printf("mcptunnel: token rejected: unsupported_grant_type %q for client %s", form.Get("grant_type"), client.ID)
		writeRelayOAuthError(w, http.StatusBadRequest, "unsupported_grant_type", "grant_type must be authorization_code or refresh_token")
	}
}

// handleRelayMCP authenticates a request to the shared /mcp endpoint with a
// relay-issued bearer token and forwards it to the tunnel selected at login.
func (r *Relay) handleRelayMCP(w http.ResponseWriter, req *http.Request) {
	origin := r.publicOrigin(req)
	metadataURL := origin + "/.well-known/oauth-protected-resource/mcp"
	token := bearerToken(req.Header.Get("Authorization"))
	if token == "" {
		w.Header().Set("WWW-Authenticate", fmt.Sprintf("Bearer resource_metadata=%q", metadataURL))
		writeRelayError(w, http.StatusUnauthorized, "unauthorized", "Bearer token required")
		return
	}
	grant := r.lookupAccessToken(token)
	if grant == nil {
		r.cfg.Logger.Printf("mcptunnel: mcp request rejected: invalid or expired bearer token")
		w.Header().Set("WWW-Authenticate", fmt.Sprintf("Bearer error=%q, resource_metadata=%q", "invalid_token", metadataURL))
		writeRelayError(w, http.StatusUnauthorized, "unauthorized", "Invalid or expired bearer token")
		return
	}
	// The relay's token is consumed here; the connector adds the local MCP
	// credential. The session marker tells the connector this is a
	// relay-authenticated request.
	cloned := req.Clone(req.Context())
	cloned.Header.Del("Authorization")
	cloned.Header.Del("X-Rta-Relay-Session")
	cloned.Header.Set("X-Rta-Relay-Session", grant.TunnelID)
	r.serveTunnel(w, cloned, grant.TunnelID, "/mcp", "")
}
