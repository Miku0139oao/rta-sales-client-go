package mcpserver

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

// prefixTransport emulates the public MCP relay in front of the local server:
// a client talks to https://mcp.rtasales.com/s/abc123/... (and the matching
// path-inserted OAuth discovery URLs); the transport strips the public session
// prefix like rta-relay does and adds the path-prefix identities the relay
// forwards.
type prefixTransport struct {
	target *url.URL
	host   string
	prefix string
}

func (p prefixTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	publicPath := r.URL.Path
	forwardPath := publicPath
	prefixed := false
	wellKnown := func(base string) bool {
		rest, found := strings.CutPrefix(publicPath, base+p.prefix)
		if !found {
			return false
		}
		forwardPath = base + rest
		prefixed = true
		return true
	}
	switch {
	case strings.HasPrefix(publicPath, p.prefix):
		forwardPath = strings.TrimPrefix(publicPath, p.prefix)
		if forwardPath == "" {
			forwardPath = "/"
		}
		prefixed = true
	case wellKnown("/.well-known/oauth-protected-resource"),
		wellKnown("/.well-known/oauth-authorization-server"),
		wellKnown("/.well-known/openid-configuration"):
	default:
		return nil, &url.Error{Op: "RoundTrip", URL: r.URL.String(), Err: errNoRoute}
	}
	clone := r.Clone(r.Context())
	clone.URL.Scheme = p.target.Scheme
	clone.URL.Host = p.target.Host
	clone.URL.Path = forwardPath
	clone.URL.RawPath = ""
	clone.Host = p.host
	clone.Header.Set("X-Forwarded-Proto", "https")
	if prefixed {
		clone.Header.Set("X-Forwarded-Prefix", p.prefix)
	}
	return http.DefaultTransport.RoundTrip(clone)
}

type noRouteError struct{}

func (noRouteError) Error() string { return "no route in prefix transport" }

var errNoRoute = noRouteError{}

func TestOAuthSessionPathPrefixEndToEnd(t *testing.T) {
	ts := newOAuthTestServer(t, HTTPOptions{})
	target, err := url.Parse(ts.URL)
	if err != nil {
		t.Fatal(err)
	}
	const (
		publicHost = "mcp.rtasales.com"
		prefix     = "/s/abc123"
	)
	transport := prefixTransport{target: target, host: publicHost, prefix: prefix}
	noRedirect := &http.Client{
		Transport: transport,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	publicBase := "https://" + publicHost + prefix
	resource := publicBase + "/mcp"

	// 1. Unauthorized MCP request advertises RFC 9728 path-inserted metadata.
	resp, err := noRedirect.Post(resource, "application/json", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}`))
	if err != nil {
		t.Fatalf("unauthorized MCP request: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("unauthorized status = %d, want 401", resp.StatusCode)
	}
	wantMetadata := "https://" + publicHost + "/.well-known/oauth-protected-resource" + prefix + "/mcp"
	if got := resp.Header.Get("WWW-Authenticate"); !strings.Contains(got, `resource_metadata="`+wantMetadata+`"`) {
		t.Fatalf("WWW-Authenticate = %q, want resource_metadata %q", got, wantMetadata)
	}

	// 2. Protected resource metadata uses the prefixed public resource and issuer.
	getJSONDoc := func(rawURL string) map[string]any {
		t.Helper()
		resp, err := noRedirect.Get(rawURL)
		if err != nil {
			t.Fatalf("GET %s: %v", rawURL, err)
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(resp.Body)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("GET %s status=%d body=%s", rawURL, resp.StatusCode, body)
		}
		var doc map[string]any
		if err := json.Unmarshal(body, &doc); err != nil {
			t.Fatalf("GET %s: decode %q: %v", rawURL, body, err)
		}
		return doc
	}
	meta := getJSONDoc(wantMetadata)
	if meta["resource"] != resource {
		t.Errorf("protected resource metadata resource = %v, want %s", meta["resource"], resource)
	}
	servers, _ := meta["authorization_servers"].([]any)
	if len(servers) != 1 || servers[0] != publicBase {
		t.Errorf("authorization_servers = %v, want [%s]", meta["authorization_servers"], publicBase)
	}

	// 3. Authorization server metadata lives at the RFC 8414 path-inserted URL
	// and advertises prefixed endpoints.
	asm := getJSONDoc("https://" + publicHost + "/.well-known/oauth-authorization-server" + prefix)
	if asm["issuer"] != publicBase {
		t.Errorf("issuer = %v, want %s", asm["issuer"], publicBase)
	}
	for field, suffix := range map[string]string{
		"authorization_endpoint": "/authorize",
		"token_endpoint":         "/token",
		"registration_endpoint":  "/register",
	} {
		if asm[field] != publicBase+suffix {
			t.Errorf("%s = %v, want %s", field, asm[field], publicBase+suffix)
		}
	}

	// 4. Dynamic client registration under the session prefix.
	redirectURI := "http://127.0.0.1:8765/callback"
	registerBody := `{"client_name":"prefix-test","redirect_uris":["` + redirectURI + `"],"token_endpoint_auth_method":"none","grant_types":["authorization_code","refresh_token"],"response_types":["code"]}`
	resp, err = noRedirect.Post(publicBase+"/register", "application/json", strings.NewReader(registerBody))
	if err != nil {
		t.Fatalf("register: %v", err)
	}
	raw, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("register status=%d body=%s", resp.StatusCode, raw)
	}
	var registered struct {
		ClientID string `json:"client_id"`
	}
	if err := json.Unmarshal(raw, &registered); err != nil || registered.ClientID == "" {
		t.Fatalf("register response %q: %v", raw, err)
	}

	// 5. Authorization consent page posts back to the prefixed authorize URL.
	verifier := "prefix-test-verifier-0123456789abcdefghijklmnopqrstuvwxyz"
	sum := sha256.Sum256([]byte(verifier))
	challenge := base64.RawURLEncoding.EncodeToString(sum[:])
	authorizeQuery := url.Values{
		"response_type":         {"code"},
		"client_id":             {registered.ClientID},
		"redirect_uri":          {redirectURI},
		"code_challenge":        {challenge},
		"code_challenge_method": {"S256"},
		"state":                 {"st-1"},
		"resource":              {resource},
	}
	resp, err = noRedirect.Get(publicBase + "/authorize?" + authorizeQuery.Encode())
	if err != nil {
		t.Fatalf("authorize GET: %v", err)
	}
	consentHTML, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("authorize status=%d body=%s", resp.StatusCode, consentHTML)
	}
	if !strings.Contains(string(consentHTML), `action="`+prefix+`/authorize"`) {
		t.Fatalf("consent form action is not session-prefixed: %s", consentHTML)
	}
	match := consentRequestID.FindSubmatch(consentHTML)
	if match == nil {
		t.Fatalf("consent page missing request_id: %s", consentHTML)
	}
	form := url.Values{
		"request_id": {string(match[1])},
		"decision":   {"approve"},
	}
	resp, err = noRedirect.Post(publicBase+"/authorize", "application/x-www-form-urlencoded", strings.NewReader(form.Encode()))
	if err != nil {
		t.Fatalf("authorize POST: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusFound {
		t.Fatalf("authorize POST status=%d, want 302", resp.StatusCode)
	}
	location, err := url.Parse(resp.Header.Get("Location"))
	if err != nil {
		t.Fatalf("authorize redirect: %v", err)
	}
	code := location.Query().Get("code")
	if code == "" || location.Query().Get("state") != "st-1" {
		t.Fatalf("authorize redirect = %s", location)
	}

	// 6. Token exchange with the public resource parameter.
	tokenForm := url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {code},
		"redirect_uri":  {redirectURI},
		"client_id":     {registered.ClientID},
		"code_verifier": {verifier},
		"resource":      {resource},
	}
	resp, err = noRedirect.Post(publicBase+"/token", "application/x-www-form-urlencoded", strings.NewReader(tokenForm.Encode()))
	if err != nil {
		t.Fatalf("token: %v", err)
	}
	raw, _ = io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("token status=%d body=%s", resp.StatusCode, raw)
	}
	var tokens struct {
		AccessToken string `json:"access_token"`
		TokenType   string `json:"token_type"`
	}
	if err := json.Unmarshal(raw, &tokens); err != nil || tokens.AccessToken == "" {
		t.Fatalf("token response %q: %v", raw, err)
	}

	// 7. The issued token is accepted on the session-scoped MCP endpoint.
	initBody := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"prefix-test","version":"1.0"}}}`
	req, err := http.NewRequest(http.MethodPost, resource, strings.NewReader(initBody))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	req.Header.Set("Authorization", "Bearer "+tokens.AccessToken)
	resp, err = noRedirect.Do(req)
	if err != nil {
		t.Fatalf("MCP initialize: %v", err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("MCP initialize status=%d body=%s", resp.StatusCode, body)
	}
	if resp.Header.Get("Mcp-Session-Id") == "" {
		t.Errorf("MCP initialize response missing Mcp-Session-Id (body=%s)", body)
	}

	// 8. A token bound to the prefixed resource is rejected without the prefix
	// (i.e. on a different public URL).
	req, err = http.NewRequest(http.MethodPost, "https://"+publicHost+"/mcp", strings.NewReader(initBody))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	req.Header.Set("Authorization", "Bearer "+tokens.AccessToken)
	// Bypass the transport's prefix requirement: point directly at the local
	// server without an X-Forwarded-Prefix header.
	direct := *req
	direct.URL, _ = url.Parse(ts.URL + "/mcp")
	direct.Host = publicHost
	direct.Header.Set("X-Forwarded-Proto", "https")
	resp, err = http.DefaultClient.Do(&direct)
	if err != nil {
		t.Fatalf("unprefixed MCP request: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("unprefixed MCP request with prefixed token status = %d, want 401", resp.StatusCode)
	}
}

func TestPublicPrefixValidation(t *testing.T) {
	p := newOAuthProvider("/mcp", HTTPOptions{})
	cases := map[string]string{
		"":                             "",
		"/":                            "",
		"/s/abc123":                    "/s/abc123",
		"/s/abc123/":                   "/s/abc123",
		"/s/a-b_c.d":                   "/s/a-b_c.d",
		"relative":                     "",
		"/s/../x":                      "",
		"/s/./x":                       "",
		"/s//x":                        "",
		"/s/a b":                       "",
		"/s/a%2fb":                     "",
		"/" + strings.Repeat("a", 129): "",
	}
	for raw, want := range cases {
		req, _ := http.NewRequest(http.MethodGet, "http://127.0.0.1/mcp", nil)
		if raw != "" {
			req.Header.Set("X-Forwarded-Prefix", raw)
		}
		if got := p.publicPrefix(req); got != want {
			t.Errorf("publicPrefix(%q) = %q, want %q", raw, got, want)
		}
	}
}
