package mcpserver

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/modelcontextprotocol/go-sdk/oauthex"
)

// HTTPOptions configures the MCP Streamable HTTP endpoint together with its
// bundled OAuth 2.1 authorization server (MCP authorization spec).
type HTTPOptions struct {
	// AuthToken is an optional static bearer token (API key style, accepted
	// directly on the MCP endpoint). When set it is also required as the
	// consent PIN when a user approves an OAuth authorization request.
	AuthToken string
	// PublicURL is the external origin (scheme://host[:port]) of this server
	// when it runs behind an HTTPS reverse proxy or tunnel. Empty derives the
	// origin from each request's Host / X-Forwarded-Proto.
	PublicURL string
}

const (
	oauthAccessTokenTTL  = time.Hour
	oauthRefreshTokenTTL = 30 * 24 * time.Hour
	oauthCodeTTL         = 5 * time.Minute
	oauthConsentTTL      = 10 * time.Minute
	oauthMaxClients      = 256
	oauthMaxConsents     = 256
	oauthMaxCodes        = 1024
	oauthMaxTokens       = 2048
	oauthMaxPINAttempts  = 5
	oauthMaxRequestBytes = 32 << 10
)

// NormalizeMCPPublicURL validates an optional external origin URL such as
// "https://rta.example.com" and strips any trailing slash.
func NormalizeMCPPublicURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", nil
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return "", errors.New("invalid public URL: expected http(s)://host[:port]")
	}
	if u.Path != "" && u.Path != "/" {
		return "", errors.New("invalid public URL: expected an origin without a path")
	}
	return u.Scheme + "://" + u.Host, nil
}

type oauthClient struct {
	ID           string
	Secret       string
	Name         string
	RedirectURIs []string
	AuthMethod   string
	GrantTypes   []string
	Created      time.Time
}

type oauthConsent struct {
	ID            string
	ClientID      string
	RedirectURI   string
	State         string
	CodeChallenge string
	Scope         string
	Resource      string
	Expires       time.Time
	FailedPINs    int
}

type oauthCode struct {
	ClientID      string
	RedirectURI   string
	CodeChallenge string
	Scope         string
	Resource      string
	Expires       time.Time
}

type oauthGrant struct {
	ClientID string
	Scope    string
	Resource string
	Expires  time.Time
}

type oauthProvider struct {
	mu          sync.Mutex
	now         func() time.Time
	staticToken [32]byte // sha256 of the configured static token; zero value means unset
	hasStatic   bool
	publicURL   string
	mcpPath     string
	clients     map[string]*oauthClient
	consents    map[string]*oauthConsent
	codes       map[string]*oauthCode
	access      map[string]*oauthGrant
	refresh     map[string]*oauthGrant
}

func newOAuthProvider(mcpPath string, opts HTTPOptions) *oauthProvider {
	p := &oauthProvider{
		now:       time.Now,
		publicURL: strings.TrimSpace(opts.PublicURL),
		mcpPath:   mcpPath,
		clients:   make(map[string]*oauthClient),
		consents:  make(map[string]*oauthConsent),
		codes:     make(map[string]*oauthCode),
		access:    make(map[string]*oauthGrant),
		refresh:   make(map[string]*oauthGrant),
	}
	if token := strings.TrimSpace(opts.AuthToken); token != "" {
		p.staticToken = sha256.Sum256([]byte(token))
		p.hasStatic = true
	}
	return p
}

// RegisterHTTP mounts the MCP Streamable HTTP endpoint at endpointPath plus
// the OAuth 2.1 discovery, dynamic client registration, authorization and
// token endpoints used by standard remote MCP clients (ChatGPT connectors,
// Claude connectors, Microsoft Copilot Studio, VS Code/Cursor, ...).
func (s *Server) RegisterHTTP(mux *http.ServeMux, endpointPath string, opts HTTPOptions) {
	path := strings.TrimSpace(endpointPath)
	if path == "" {
		path = "/mcp"
	}
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	if path != "/" {
		path = strings.TrimRight(path, "/")
	}
	p := newOAuthProvider(path, opts)
	// The SDK rejects non-localhost Host headers on loopback listeners as DNS
	// rebinding protection. Behind the public MCP tunnel or a reverse proxy the
	// legitimate Host is the public origin (e.g. mcp.rtasales.com), so that
	// check is disabled here; every MCP request still has to pass the OAuth
	// bearer protection middleware below.
	streamable := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return s.mcp }, &mcp.StreamableHTTPOptions{DisableLocalhostProtection: true})
	mux.Handle(path, p.protect(streamable))
	mux.HandleFunc("/.well-known/oauth-protected-resource", p.handleProtectedResourceMetadata(false))
	if path != "/" {
		mux.HandleFunc("/.well-known/oauth-protected-resource"+path, p.handleProtectedResourceMetadata(true))
	}
	mux.HandleFunc("/.well-known/oauth-authorization-server", p.handleAuthServerMetadata)
	mux.HandleFunc("/.well-known/openid-configuration", p.handleAuthServerMetadata)
	mux.HandleFunc("/register", p.handleRegister)
	mux.HandleFunc("/authorize", p.handleAuthorize)
	mux.HandleFunc("/token", p.handleToken)
}

func (p *oauthProvider) origin(r *http.Request) string {
	if p.publicURL != "" {
		return p.publicURL
	}
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	if proto := r.Header.Get("X-Forwarded-Proto"); proto != "" {
		proto = strings.ToLower(strings.TrimSpace(strings.Split(proto, ",")[0]))
		if proto == "https" || proto == "http" {
			scheme = proto
		}
	}
	host := r.Host
	if host == "" {
		host = "localhost"
	}
	return scheme + "://" + host
}

// publicPrefix returns the validated path prefix a reverse proxy or tunnel
// forwards in X-Forwarded-Prefix (for example "/s/abc" for a shared-host
// session URL https://mcp.example.com/s/abc/mcp). Empty when absent/invalid.
func (p *oauthProvider) publicPrefix(r *http.Request) string {
	raw := strings.TrimSpace(r.Header.Get("X-Forwarded-Prefix"))
	if raw == "" || raw == "/" || len(raw) > 128 || !strings.HasPrefix(raw, "/") {
		return ""
	}
	raw = strings.TrimRight(raw, "/")
	segments := strings.Split(strings.TrimPrefix(raw, "/"), "/")
	for _, segment := range segments {
		if segment == "" || segment == "." || segment == ".." || len(segment) > 63 {
			return ""
		}
		for _, c := range segment {
			if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '_' || c == '.') {
				return ""
			}
		}
	}
	return "/" + strings.Join(segments, "/")
}

// issuer is the OAuth issuer / authorization-server base URL: the request
// origin plus any X-Forwarded-Prefix path prefix.
func (p *oauthProvider) issuer(r *http.Request) string {
	return p.origin(r) + p.publicPrefix(r)
}

func (p *oauthProvider) resourceFor(r *http.Request) string {
	issuer := p.issuer(r)
	if p.mcpPath == "" || p.mcpPath == "/" {
		return issuer
	}
	return issuer + p.mcpPath
}

func (p *oauthProvider) protectedResourceMetadataURL(r *http.Request) string {
	base := p.origin(r) + "/.well-known/oauth-protected-resource" + p.publicPrefix(r)
	if p.mcpPath == "" || p.mcpPath == "/" {
		return base
	}
	return base + p.mcpPath
}

func (p *oauthProvider) protect(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fields := strings.Fields(r.Header.Get("Authorization"))
		if len(fields) == 2 && strings.EqualFold(fields[0], "bearer") {
			if p.accepts(fields[1], r) {
				next.ServeHTTP(w, r)
				return
			}
			w.Header().Set("WWW-Authenticate", fmt.Sprintf("Bearer error=%q, resource_metadata=%q", "invalid_token", p.protectedResourceMetadataURL(r)))
			http.Error(w, "invalid or expired token", http.StatusUnauthorized)
			return
		}
		w.Header().Set("WWW-Authenticate", fmt.Sprintf("Bearer resource_metadata=%q", p.protectedResourceMetadataURL(r)))
		http.Error(w, "bearer token required", http.StatusUnauthorized)
	})
}

func (p *oauthProvider) accepts(token string, r *http.Request) bool {
	if token == "" {
		return false
	}
	if p.hasStatic {
		sum := sha256.Sum256([]byte(token))
		if subtle.ConstantTimeCompare(sum[:], p.staticToken[:]) == 1 {
			return true
		}
	}
	now := p.now()
	p.mu.Lock()
	defer p.mu.Unlock()
	grant, ok := p.access[token]
	if !ok {
		return false
	}
	if now.After(grant.Expires) {
		delete(p.access, token)
		return false
	}
	if grant.Resource != "" && subtle.ConstantTimeCompare([]byte(grant.Resource), []byte(p.resourceFor(r))) != 1 {
		return false
	}
	return true
}

func (p *oauthProvider) handleProtectedResourceMetadata(fullResource bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		resource := p.issuer(r)
		if fullResource {
			resource = p.resourceFor(r)
		}
		meta := oauthex.ProtectedResourceMetadata{
			Resource:               resource,
			AuthorizationServers:   []string{p.issuer(r)},
			BearerMethodsSupported: []string{"header"},
			ResourceName:           "RTA 銷售分析 MCP",
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		_ = json.NewEncoder(w).Encode(meta)
	}
}

func (p *oauthProvider) handleAuthServerMetadata(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Methods", "GET, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	issuer := p.issuer(r)
	meta := oauthex.AuthServerMeta{
		Issuer:                            issuer,
		AuthorizationEndpoint:             issuer + "/authorize",
		TokenEndpoint:                     issuer + "/token",
		RegistrationEndpoint:              issuer + "/register",
		ResponseTypesSupported:            []string{"code"},
		ResponseModesSupported:            []string{"query"},
		GrantTypesSupported:               []string{"authorization_code", "refresh_token"},
		TokenEndpointAuthMethodsSupported: []string{"none", "client_secret_post", "client_secret_basic"},
		CodeChallengeMethodsSupported:     []string{"S256"},
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(meta)
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeOAuthError(w http.ResponseWriter, status int, code, description string) {
	writeJSON(w, status, map[string]string{"error": code, "error_description": description})
}

func randomSecret(byteCount int) (string, error) {
	buf := make([]byte, byteCount)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

func (p *oauthProvider) handleRegister(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	contentType := strings.ToLower(strings.TrimSpace(strings.Split(r.Header.Get("Content-Type"), ";")[0]))
	if contentType != "application/json" {
		writeOAuthError(w, http.StatusBadRequest, "invalid_client_metadata", "JSON registration metadata required")
		return
	}
	var req struct {
		RedirectURIs            []string `json:"redirect_uris"`
		TokenEndpointAuthMethod string   `json:"token_endpoint_auth_method"`
		GrantTypes              []string `json:"grant_types"`
		ResponseTypes           []string `json:"response_types"`
		ClientName              string   `json:"client_name"`
		Scope                   string   `json:"scope"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, oauthMaxRequestBytes))
	if err := decoder.Decode(&req); err != nil {
		writeOAuthError(w, http.StatusBadRequest, "invalid_client_metadata", "invalid JSON body")
		return
	}
	if len(req.RedirectURIs) == 0 || len(req.RedirectURIs) > 8 {
		writeOAuthError(w, http.StatusBadRequest, "invalid_redirect_uri", "one to eight redirect_uris are required")
		return
	}
	for _, uri := range req.RedirectURIs {
		if !validRedirectURI(uri) {
			writeOAuthError(w, http.StatusBadRequest, "invalid_redirect_uri", "redirect_uris must be https, loopback http, or an application scheme")
			return
		}
	}
	method := strings.TrimSpace(req.TokenEndpointAuthMethod)
	switch method {
	case "", "none":
		method = "none"
	case "client_secret_post", "client_secret_basic":
	default:
		writeOAuthError(w, http.StatusBadRequest, "invalid_client_metadata", "unsupported token_endpoint_auth_method")
		return
	}
	grants := req.GrantTypes
	if len(grants) == 0 {
		grants = []string{"authorization_code", "refresh_token"}
	}
	hasAuthCode := false
	for _, grant := range grants {
		if grant == "authorization_code" {
			hasAuthCode = true
		} else if grant != "refresh_token" {
			writeOAuthError(w, http.StatusBadRequest, "invalid_client_metadata", "unsupported grant_types")
			return
		}
	}
	if !hasAuthCode {
		writeOAuthError(w, http.StatusBadRequest, "invalid_client_metadata", "authorization_code grant is required")
		return
	}
	for _, responseType := range req.ResponseTypes {
		if responseType != "code" {
			writeOAuthError(w, http.StatusBadRequest, "invalid_client_metadata", "only response_type=code is supported")
			return
		}
	}
	name := strings.TrimSpace(req.ClientName)
	if name == "" {
		name = "MCP client"
	}
	if len(name) > 120 {
		name = name[:120]
	}
	clientID, err := randomSecret(18)
	if err != nil {
		writeOAuthError(w, http.StatusInternalServerError, "server_error", "cannot allocate client")
		return
	}
	clientID = "rta_mcp_" + clientID
	secret := ""
	if method != "none" {
		secret, err = randomSecret(32)
		if err != nil {
			writeOAuthError(w, http.StatusInternalServerError, "server_error", "cannot allocate client secret")
			return
		}
	}
	now := p.now()
	p.mu.Lock()
	p.reapLocked(now)
	if len(p.clients) >= oauthMaxClients {
		var oldestID string
		var oldest time.Time
		for id, client := range p.clients {
			if oldestID == "" || client.Created.Before(oldest) {
				oldestID, oldest = id, client.Created
			}
		}
		delete(p.clients, oldestID)
	}
	client := &oauthClient{
		ID:           clientID,
		Secret:       secret,
		Name:         name,
		RedirectURIs: append([]string(nil), req.RedirectURIs...),
		AuthMethod:   method,
		GrantTypes:   append([]string(nil), grants...),
		Created:      now,
	}
	p.clients[clientID] = client
	p.mu.Unlock()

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
	if scope := strings.TrimSpace(req.Scope); scope != "" {
		response["scope"] = scope
	}
	writeJSON(w, http.StatusCreated, response)
}

func validRedirectURI(raw string) bool {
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
		for _, r := range u.Scheme {
			if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '+' || r == '-' || r == '.') {
				return false
			}
		}
		return u.Host != "" || u.Path != ""
	}
}

func (p *oauthProvider) reapLocked(now time.Time) {
	for id, consent := range p.consents {
		if now.After(consent.Expires) {
			delete(p.consents, id)
		}
	}
	for code, entry := range p.codes {
		if now.After(entry.Expires) {
			delete(p.codes, code)
		}
	}
	for token, grant := range p.access {
		if now.After(grant.Expires) {
			delete(p.access, token)
		}
	}
	for token, grant := range p.refresh {
		if now.After(grant.Expires) {
			delete(p.refresh, token)
		}
	}
}

// evictUntil makes room for one new entry in a bounded map by removing the
// entry with the earliest expiry.
func evictUntil[V any](entries map[string]V, limit int, expiry func(V) time.Time) {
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

var consentPage = template.Must(template.New("consent").Parse(`<!doctype html>
<html lang="zh-Hant">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>RTA 銷售分析 MCP — 授權連線 / Authorize</title>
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
label{display:block;font-size:13px;font-weight:600;margin:0 0 6px}
input[type=password]{width:100%;box-sizing:border-box;padding:10px 12px;border:1px solid #c9d3d9;border-radius:8px;font-size:14px;margin:0 0 18px}
.actions{display:flex;gap:10px;justify-content:flex-end}
button{min-height:38px;padding:0 18px;border-radius:8px;font-size:14px;font-weight:600;cursor:pointer;border:1px solid #c9d3d9;background:#fff;color:#16232a}
button.primary{background:#087f78;border-color:#087f78;color:#fff}
</style>
</head>
<body>
<main class="card">
<h1>授權 AI 用戶端連線 / Authorize MCP client</h1>
<p class="sub">RTA 銷售分析 MCP (Model Context Protocol)</p>
{{if .Error}}<p class="error">{{.Error}}</p>{{end}}
<dl>
<dt>用戶端 / Client</dt><dd>{{.ClientName}}<br><span style="color:#55666f">{{.ClientID}}</span></dd>
<dt>回呼 / Redirect</dt><dd>{{.RedirectURI}}</dd>
<dt>資源 / Resource</dt><dd>{{.Resource}}</dd>
{{if .Scope}}<dt>Scope</dt><dd>{{.Scope}}</dd>{{end}}
</dl>
<p class="warn">核准後，此用戶端將能以你已設定的 RTA 帳號查詢銷售報表、分析資料，並可分析／填寫 Excel 活頁簿（不會取得你的帳號密碼）。若這不是你剛啟動的連線，請按「拒絕」。</p>
<form method="post" action="{{.AuthorizeAction}}">
<input type="hidden" name="request_id" value="{{.RequestID}}">
{{if .PINRequired}}
<label for="pin">存取密碼 / Access token (PIN)</label>
<input id="pin" name="pin" type="password" autocomplete="off" autofocus required placeholder="輸入 MCP Bearer Token">
{{end}}
<div class="actions">
<button type="submit" name="decision" value="deny">拒絕 / Deny</button>
<button type="submit" name="decision" value="approve" class="primary">核准 / Approve</button>
</div>
</form>
</main>
</body>
</html>`))

func setConsentHeaders(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Pragma", "no-cache")
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("Referrer-Policy", "no-referrer")
	// No form-action directive: Chromium applies form-action to redirects that
	// follow a form submission, so "form-action 'self'" blocks the 302 back to
	// the client's redirect_uri (a different origin) and the Approve button
	// appears to do nothing.
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; frame-ancestors 'none'; base-uri 'none'")
}

func (p *oauthProvider) renderConsent(w http.ResponseWriter, status int, data map[string]any) {
	setConsentHeaders(w)
	w.WriteHeader(status)
	_ = consentPage.Execute(w, data)
}

func redirectAuthorize(w http.ResponseWriter, r *http.Request, redirectURI, state, code, errCode string) {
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
	http.Redirect(w, r, target.String(), http.StatusFound)
}

func (p *oauthProvider) handleAuthorize(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		p.handleAuthorizeGet(w, r)
	case http.MethodPost:
		p.handleAuthorizePost(w, r)
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (p *oauthProvider) handleAuthorizeGet(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	clientID := query.Get("client_id")
	redirectURI := query.Get("redirect_uri")
	state := query.Get("state")

	p.mu.Lock()
	client := p.clients[clientID]
	p.mu.Unlock()
	if client == nil {
		http.Error(w, "unknown client_id", http.StatusBadRequest)
		return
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
		return
	}
	if query.Get("response_type") != "code" {
		redirectAuthorize(w, r, redirectURI, state, "", "unsupported_response_type")
		return
	}
	challenge := query.Get("code_challenge")
	if challenge == "" || len(challenge) > 128 || query.Get("code_challenge_method") != "S256" {
		redirectAuthorize(w, r, redirectURI, state, "", "invalid_request")
		return
	}
	resource := strings.TrimSpace(query.Get("resource"))
	if resource != "" && strings.TrimRight(resource, "/") != p.resourceFor(r) {
		redirectAuthorize(w, r, redirectURI, state, "", "invalid_target")
		return
	}
	scope := strings.TrimSpace(query.Get("scope"))
	if len(scope) > 256 {
		redirectAuthorize(w, r, redirectURI, state, "", "invalid_scope")
		return
	}
	consentID, err := randomSecret(18)
	if err != nil {
		redirectAuthorize(w, r, redirectURI, state, "", "server_error")
		return
	}
	now := p.now()
	p.mu.Lock()
	p.reapLocked(now)
	evictUntil(p.consents, oauthMaxConsents, func(c *oauthConsent) time.Time { return c.Expires })
	p.consents[consentID] = &oauthConsent{
		ID:            consentID,
		ClientID:      client.ID,
		RedirectURI:   redirectURI,
		State:         state,
		CodeChallenge: challenge,
		Scope:         scope,
		Resource:      resource,
		Expires:       now.Add(oauthConsentTTL),
	}
	p.mu.Unlock()

	p.renderConsent(w, http.StatusOK, map[string]any{
		"ClientName":      client.Name,
		"ClientID":        client.ID,
		"RedirectURI":     redirectURI,
		"Resource":        p.resourceFor(r),
		"Scope":           scope,
		"RequestID":       consentID,
		"PINRequired":     p.hasStatic,
		"AuthorizeAction": p.publicPrefix(r) + "/authorize",
	})
}

func (p *oauthProvider) handleAuthorizePost(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, oauthMaxRequestBytes)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "invalid form submission", http.StatusBadRequest)
		return
	}
	requestID := r.PostForm.Get("request_id")
	decision := r.PostForm.Get("decision")

	now := p.now()
	p.mu.Lock()
	p.reapLocked(now)
	consent := p.consents[requestID]
	if consent == nil {
		p.mu.Unlock()
		http.Error(w, "authorization request expired; close this page and try connecting again", http.StatusBadRequest)
		return
	}
	client := p.clients[consent.ClientID]
	if client == nil {
		delete(p.consents, requestID)
		p.mu.Unlock()
		http.Error(w, "client is no longer registered", http.StatusBadRequest)
		return
	}
	redirectURI := consent.RedirectURI
	state := consent.State
	if decision == "deny" {
		delete(p.consents, requestID)
		p.mu.Unlock()
		redirectAuthorize(w, r, redirectURI, state, "", "access_denied")
		return
	}
	if decision != "approve" {
		p.mu.Unlock()
		http.Error(w, "invalid decision", http.StatusBadRequest)
		return
	}
	if p.hasStatic {
		pin := r.PostForm.Get("pin")
		sum := sha256.Sum256([]byte(pin))
		if subtle.ConstantTimeCompare(sum[:], p.staticToken[:]) != 1 {
			consent.FailedPINs++
			failed := consent.FailedPINs
			if failed >= oauthMaxPINAttempts {
				delete(p.consents, requestID)
			}
			p.mu.Unlock()
			if failed >= oauthMaxPINAttempts {
				http.Error(w, "too many incorrect PIN attempts; authorization request discarded", http.StatusTooManyRequests)
				return
			}
			p.renderConsent(w, http.StatusBadRequest, map[string]any{
				"ClientName":      client.Name,
				"ClientID":        client.ID,
				"RedirectURI":     redirectURI,
				"Resource":        p.resourceFor(r),
				"Scope":           consent.Scope,
				"RequestID":       requestID,
				"PINRequired":     true,
				"AuthorizeAction": p.publicPrefix(r) + "/authorize",
				"Error":           "PIN 不正確，請重新輸入。Incorrect access token (PIN).",
			})
			return
		}
	}
	code, err := randomSecret(32)
	if err != nil {
		p.mu.Unlock()
		redirectAuthorize(w, r, redirectURI, state, "", "server_error")
		return
	}
	evictUntil(p.codes, oauthMaxCodes, func(c *oauthCode) time.Time { return c.Expires })
	p.codes[code] = &oauthCode{
		ClientID:      consent.ClientID,
		RedirectURI:   redirectURI,
		CodeChallenge: consent.CodeChallenge,
		Scope:         consent.Scope,
		Resource:      consent.Resource,
		Expires:       now.Add(oauthCodeTTL),
	}
	delete(p.consents, requestID)
	p.mu.Unlock()
	redirectAuthorize(w, r, redirectURI, state, code, "")
}

// authenticateClient resolves the client for a token request. It returns the
// client and an OAuth error description when authentication fails.
func (p *oauthProvider) authenticateClient(r *http.Request, formClientID, formSecret string) (*oauthClient, string, string) {
	clientID, secret := formClientID, formSecret
	usedBasic := false
	if basicID, basicSecret, ok := r.BasicAuth(); ok {
		clientID, secret = basicID, basicSecret
		usedBasic = true
	}
	p.mu.Lock()
	client := p.clients[clientID]
	p.mu.Unlock()
	if client == nil {
		return nil, "invalid_client", "unknown client_id"
	}
	switch client.AuthMethod {
	case "none":
		return client, "", ""
	case "client_secret_post":
		if formSecret == "" || subtle.ConstantTimeCompare([]byte(formSecret), []byte(client.Secret)) != 1 {
			return nil, "invalid_client", "invalid client_secret"
		}
	case "client_secret_basic":
		if !usedBasic || subtle.ConstantTimeCompare([]byte(secret), []byte(client.Secret)) != 1 {
			return nil, "invalid_client", "invalid client credentials"
		}
	default:
		return nil, "invalid_client", "unsupported client authentication"
	}
	return client, "", ""
}

func validPKCEVerifier(verifier string) bool {
	if len(verifier) < 43 || len(verifier) > 128 {
		return false
	}
	for _, r := range verifier {
		if !(r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || strings.ContainsRune("-._~", r)) {
			return false
		}
	}
	return true
}

func pkceChallenge(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

func (p *oauthProvider) handleToken(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, oauthMaxRequestBytes)
	if err := r.ParseForm(); err != nil {
		writeOAuthError(w, http.StatusBadRequest, "invalid_request", "invalid form body")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Pragma", "no-cache")
	switch r.PostForm.Get("grant_type") {
	case "authorization_code":
		p.handleTokenAuthorizationCode(w, r)
	case "refresh_token":
		p.handleTokenRefresh(w, r)
	default:
		writeOAuthError(w, http.StatusBadRequest, "unsupported_grant_type", "grant_type must be authorization_code or refresh_token")
	}
}

func (p *oauthProvider) issueTokensLocked(clientID, scope, resource string, now time.Time, allowRefresh bool) (accessToken, refreshToken string, expiresIn int, err error) {
	accessToken, err = randomSecret(32)
	if err != nil {
		return "", "", 0, err
	}
	evictUntil(p.access, oauthMaxTokens, func(g *oauthGrant) time.Time { return g.Expires })
	p.access[accessToken] = &oauthGrant{ClientID: clientID, Scope: scope, Resource: resource, Expires: now.Add(oauthAccessTokenTTL)}
	if allowRefresh {
		refreshToken, err = randomSecret(32)
		if err != nil {
			return "", "", 0, err
		}
		evictUntil(p.refresh, oauthMaxTokens, func(g *oauthGrant) time.Time { return g.Expires })
		p.refresh[refreshToken] = &oauthGrant{ClientID: clientID, Scope: scope, Resource: resource, Expires: now.Add(oauthRefreshTokenTTL)}
	}
	return accessToken, refreshToken, int(oauthAccessTokenTTL.Seconds()), nil
}

func tokenResponse(accessToken, refreshToken, scope string, expiresIn int) map[string]any {
	response := map[string]any{
		"access_token": accessToken,
		"token_type":   "Bearer",
		"expires_in":   expiresIn,
	}
	if refreshToken != "" {
		response["refresh_token"] = refreshToken
	}
	if scope != "" {
		response["scope"] = scope
	}
	return response
}

func (p *oauthProvider) handleTokenAuthorizationCode(w http.ResponseWriter, r *http.Request) {
	form := r.PostForm
	client, errCode, errDesc := p.authenticateClient(r, form.Get("client_id"), form.Get("client_secret"))
	if errCode != "" {
		writeOAuthError(w, http.StatusUnauthorized, errCode, errDesc)
		return
	}
	code := form.Get("code")
	redirectURI := form.Get("redirect_uri")
	verifier := form.Get("code_verifier")
	resource := strings.TrimSpace(form.Get("resource"))
	now := p.now()

	p.mu.Lock()
	p.reapLocked(now)
	entry := p.codes[code]
	if entry != nil {
		delete(p.codes, code)
	}
	p.mu.Unlock()
	if entry == nil {
		writeOAuthError(w, http.StatusBadRequest, "invalid_grant", "unknown or expired authorization code")
		return
	}
	if entry.ClientID != client.ID || entry.RedirectURI != redirectURI {
		writeOAuthError(w, http.StatusBadRequest, "invalid_grant", "authorization code was issued to another client or redirect_uri")
		return
	}
	if resource != "" && strings.TrimRight(resource, "/") != strings.TrimRight(entry.Resource, "/") && strings.TrimRight(resource, "/") != strings.TrimRight(p.resourceFor(r), "/") {
		writeOAuthError(w, http.StatusBadRequest, "invalid_target", "resource does not match the authorization request")
		return
	}
	if !validPKCEVerifier(verifier) || subtle.ConstantTimeCompare([]byte(pkceChallenge(verifier)), []byte(entry.CodeChallenge)) != 1 {
		writeOAuthError(w, http.StatusBadRequest, "invalid_grant", "code_verifier does not match code_challenge")
		return
	}
	allowRefresh := false
	for _, grant := range client.GrantTypes {
		if grant == "refresh_token" {
			allowRefresh = true
			break
		}
	}
	boundResource := entry.Resource
	if boundResource == "" {
		boundResource = p.resourceFor(r)
	}
	p.mu.Lock()
	accessToken, refreshToken, expiresIn, err := p.issueTokensLocked(client.ID, entry.Scope, boundResource, now, allowRefresh)
	p.mu.Unlock()
	if err != nil {
		writeOAuthError(w, http.StatusInternalServerError, "server_error", "cannot allocate tokens")
		return
	}
	writeJSON(w, http.StatusOK, tokenResponse(accessToken, refreshToken, entry.Scope, expiresIn))
}

func (p *oauthProvider) handleTokenRefresh(w http.ResponseWriter, r *http.Request) {
	form := r.PostForm
	client, errCode, errDesc := p.authenticateClient(r, form.Get("client_id"), form.Get("client_secret"))
	if errCode != "" {
		writeOAuthError(w, http.StatusUnauthorized, errCode, errDesc)
		return
	}
	refreshToken := form.Get("refresh_token")
	resource := strings.TrimSpace(form.Get("resource"))
	now := p.now()

	p.mu.Lock()
	p.reapLocked(now)
	grant := p.refresh[refreshToken]
	if grant != nil {
		delete(p.refresh, refreshToken)
	}
	p.mu.Unlock()
	if grant == nil {
		writeOAuthError(w, http.StatusBadRequest, "invalid_grant", "unknown or expired refresh token")
		return
	}
	if grant.ClientID != client.ID {
		writeOAuthError(w, http.StatusBadRequest, "invalid_grant", "refresh token was issued to another client")
		return
	}
	if resource != "" && grant.Resource != "" && strings.TrimRight(resource, "/") != strings.TrimRight(grant.Resource, "/") {
		writeOAuthError(w, http.StatusBadRequest, "invalid_target", "resource does not match the original grant")
		return
	}
	allowRefresh := false
	for _, allowed := range client.GrantTypes {
		if allowed == "refresh_token" {
			allowRefresh = true
			break
		}
	}
	p.mu.Lock()
	accessToken, newRefresh, expiresIn, err := p.issueTokensLocked(client.ID, grant.Scope, grant.Resource, now, allowRefresh)
	p.mu.Unlock()
	if err != nil {
		writeOAuthError(w, http.StatusInternalServerError, "server_error", "cannot allocate tokens")
		return
	}
	writeJSON(w, http.StatusOK, tokenResponse(accessToken, newRefresh, grant.Scope, expiresIn))
}
