package mcpserver

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"html"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/Miku0139oao/rta-sales-client-go/desktop"
	"github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/modelcontextprotocol/go-sdk/oauthex"
)

func newOAuthTestServer(t *testing.T, opts HTTPOptions) *httptest.Server {
	t.Helper()
	ctx := context.Background()
	app, err := desktop.NewHeadlessApp(desktop.HeadlessOptions{
		Root:           t.TempDir(),
		RuntimeLabel:   "test-mcp-oauth",
		RuntimeVersion: "0.0.1-test",
	})
	if err != nil {
		t.Fatalf("NewHeadlessApp: %v", err)
	}
	desktop.Start(app, ctx)
	t.Cleanup(func() { desktop.Stop(app) })
	srv, err := New(app)
	if err != nil {
		t.Fatalf("mcpserver.New: %v", err)
	}
	mux := http.NewServeMux()
	srv.RegisterHTTP(mux, "/mcp", opts)
	ts := httptest.NewServer(mux)
	t.Cleanup(ts.Close)
	return ts
}

func noRedirectClient() *http.Client {
	return &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

func bearerClient(token string) *http.Client {
	return &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		clone := r.Clone(r.Context())
		clone.Header.Set("Authorization", "Bearer "+token)
		return http.DefaultTransport.RoundTrip(clone)
	})}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

var consentRequestID = regexp.MustCompile(`name="request_id" value="([^"]+)"`)

func startAuthorization(t *testing.T, client *http.Client, authorizeURL string) (requestID, body string) {
	t.Helper()
	resp, err := client.Get(authorizeURL)
	if err != nil {
		t.Fatalf("GET authorize: %v", err)
	}
	raw, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET authorize status=%d body=%s", resp.StatusCode, raw)
	}
	match := consentRequestID.FindSubmatch(raw)
	if match == nil {
		t.Fatalf("consent page missing request_id: %s", raw)
	}
	return string(match[1]), string(raw)
}

func TestMCPHTTPOAuthDiscoveryAndPKCEFlow(t *testing.T) {
	ts := newOAuthTestServer(t, HTTPOptions{AuthToken: "pin-1234"})
	httpClient := noRedirectClient()

	// 1. Unauthenticated MCP request advertises protected-resource metadata.
	resp, err := http.Post(ts.URL+"/mcp", "application/json", strings.NewReader(`{}`))
	if err != nil {
		t.Fatalf("POST /mcp: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 without token, got %d", resp.StatusCode)
	}
	challenge := resp.Header.Get("WWW-Authenticate")
	prmURL := ts.URL + "/.well-known/oauth-protected-resource/mcp"
	if !strings.Contains(challenge, `resource_metadata="`+prmURL+`"`) {
		t.Fatalf("WWW-Authenticate missing resource_metadata: %q", challenge)
	}

	// 2. Protected resource metadata (path variant and root variant).
	var prm oauthex.ProtectedResourceMetadata
	getJSON(t, ts.URL, prmURL, &prm)
	if prm.Resource != ts.URL+"/mcp" || len(prm.AuthorizationServers) != 1 || prm.AuthorizationServers[0] != ts.URL {
		t.Fatalf("unexpected path PRM: %+v", prm)
	}
	if len(prm.BearerMethodsSupported) != 1 || prm.BearerMethodsSupported[0] != "header" {
		t.Fatalf("unexpected bearer methods: %+v", prm.BearerMethodsSupported)
	}
	var rootPRM oauthex.ProtectedResourceMetadata
	getJSON(t, ts.URL, ts.URL+"/.well-known/oauth-protected-resource", &rootPRM)
	if rootPRM.Resource != ts.URL || len(rootPRM.AuthorizationServers) != 1 || rootPRM.AuthorizationServers[0] != ts.URL {
		t.Fatalf("unexpected root PRM: %+v", rootPRM)
	}

	// 3. Authorization server metadata.
	var asm oauthex.AuthServerMeta
	getJSON(t, ts.URL, ts.URL+"/.well-known/oauth-authorization-server", &asm)
	if asm.Issuer != ts.URL || asm.AuthorizationEndpoint != ts.URL+"/authorize" || asm.TokenEndpoint != ts.URL+"/token" || asm.RegistrationEndpoint != ts.URL+"/register" {
		t.Fatalf("unexpected AS metadata: %+v", asm)
	}
	if len(asm.CodeChallengeMethodsSupported) != 1 || asm.CodeChallengeMethodsSupported[0] != "S256" {
		t.Fatalf("AS metadata must advertise S256 PKCE: %+v", asm.CodeChallengeMethodsSupported)
	}

	// 4. Dynamic client registration.
	clientID, registerResp := registerOAuthClient(t, httpClient, ts.URL, map[string]any{
		"client_name":                   `<script>alert("x")</script> ChatGPT Test`,
		"redirect_uris":                 []string{"https://chatgpt.com/connector_platform_oauth_redirect"},
		"token_endpoint_auth_method":    "none",
		"grant_types":                   []string{"authorization_code", "refresh_token"},
		"response_types":                []string{"code"},
		"unused_metadata_should_ignore": true,
	})
	if registerResp.AuthMethod != "none" || registerResp.ClientID == "" {
		t.Fatalf("unexpected registration response: %+v", registerResp)
	}
	redirectURI := "https://chatgpt.com/connector_platform_oauth_redirect"
	verifier := strings.Repeat("v", 48) + "pkce-test-verifier"
	challengeSum := sha256.Sum256([]byte(verifier))
	codeChallenge := base64.RawURLEncoding.EncodeToString(challengeSum[:])

	authorizeURL := ts.URL + "/authorize?" + url.Values{
		"response_type":         {"code"},
		"client_id":             {clientID},
		"redirect_uri":          {redirectURI},
		"state":                 {"state-xyz"},
		"code_challenge":        {codeChallenge},
		"code_challenge_method": {"S256"},
		"resource":              {ts.URL + "/mcp"},
	}.Encode()

	// 5. Consent page escapes client name and requires the configured PIN.
	requestID, page := startAuthorization(t, httpClient, authorizeURL)
	if strings.Contains(page, `<script>alert`) {
		t.Fatal("consent page rendered unescaped client name")
	}
	if !strings.Contains(page, html.EscapeString(`<script>alert("x")</script> ChatGPT Test`)) {
		t.Fatalf("consent page missing escaped client name")
	}
	if !strings.Contains(page, `name="pin"`) {
		t.Fatal("consent page must request the PIN when a static token is configured")
	}

	// Wrong PIN re-renders the consent form without issuing a code.
	badPIN, err := httpClient.PostForm(ts.URL+"/authorize", url.Values{"request_id": {requestID}, "decision": {"approve"}, "pin": {"wrong"}})
	if err != nil {
		t.Fatalf("POST authorize wrong PIN: %v", err)
	}
	badBody, _ := io.ReadAll(badPIN.Body)
	badPIN.Body.Close()
	if badPIN.StatusCode != http.StatusBadRequest || badPIN.Header.Get("Location") != "" || !strings.Contains(string(badBody), "PIN") {
		t.Fatalf("wrong PIN must not authorize: status=%d location=%q", badPIN.StatusCode, badPIN.Header.Get("Location"))
	}

	// Correct PIN redirects with code and state.
	approve, err := httpClient.PostForm(ts.URL+"/authorize", url.Values{"request_id": {requestID}, "decision": {"approve"}, "pin": {"pin-1234"}})
	if err != nil {
		t.Fatalf("POST authorize approve: %v", err)
	}
	approve.Body.Close()
	if approve.StatusCode != http.StatusFound {
		t.Fatalf("approve status=%d", approve.StatusCode)
	}
	location, err := url.Parse(approve.Header.Get("Location"))
	if err != nil || location.Scheme+"://"+location.Host+location.Path != redirectURI {
		t.Fatalf("unexpected redirect location: %q", approve.Header.Get("Location"))
	}
	if location.Query().Get("state") != "state-xyz" || location.Query().Get("code") == "" {
		t.Fatalf("redirect missing state/code: %q", location.RawQuery)
	}
	code := location.Query().Get("code")

	// 6. Wrong PKCE verifier is rejected and consumes the code.
	wrongExchange := postToken(t, httpClient, ts.URL, url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {code},
		"redirect_uri":  {redirectURI},
		"client_id":     {clientID},
		"code_verifier": {strings.Repeat("x", 50)},
	})
	if wrongExchange.StatusCode != http.StatusBadRequest || wrongExchange.Body["error"] != "invalid_grant" {
		t.Fatalf("wrong verifier must fail: %d %v", wrongExchange.StatusCode, wrongExchange.Body)
	}

	// Re-run authorization to get fresh code; correct exchange yields tokens.
	requestID, _ = startAuthorization(t, httpClient, authorizeURL)
	approve, err = httpClient.PostForm(ts.URL+"/authorize", url.Values{"request_id": {requestID}, "decision": {"approve"}, "pin": {"pin-1234"}})
	if err != nil {
		t.Fatalf("POST authorize approve: %v", err)
	}
	approve.Body.Close()
	loc, _ := url.Parse(approve.Header.Get("Location"))
	code = loc.Query().Get("code")
	exchange := postToken(t, httpClient, ts.URL, url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {code},
		"redirect_uri":  {redirectURI},
		"client_id":     {clientID},
		"code_verifier": {verifier},
		"resource":      {ts.URL + "/mcp"},
	})
	if exchange.StatusCode != http.StatusOK || exchange.Body["access_token"] == "" || exchange.Body["refresh_token"] == "" || exchange.Body["token_type"] != "Bearer" {
		t.Fatalf("token exchange failed: %d %v", exchange.StatusCode, exchange.Body)
	}
	accessToken := exchange.Body["access_token"]
	refreshToken := exchange.Body["refresh_token"]

	// Codes are single-use.
	replay := postToken(t, httpClient, ts.URL, url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {code},
		"redirect_uri":  {redirectURI},
		"client_id":     {clientID},
		"code_verifier": {verifier},
	})
	if replay.StatusCode != http.StatusBadRequest || replay.Body["error"] != "invalid_grant" {
		t.Fatalf("code replay must fail: %d %v", replay.StatusCode, replay.Body)
	}

	// 7. The OAuth access token works on the real Streamable HTTP MCP endpoint.
	assertMCPClientListsTools(t, ts.URL, bearerClient(accessToken))
	// The static token (API key style, e.g. Copilot Studio API key / VS Code header) still works.
	assertMCPClientListsTools(t, ts.URL, bearerClient("pin-1234"))
	// Invalid tokens are rejected.
	unauthorizedClient := bearerClient("not-a-token")
	if _, err := newTestMCPClient(ts.URL, unauthorizedClient); err == nil {
		t.Fatal("expected invalid token to be rejected")
	}

	// 8. Refresh token rotation.
	refresh := postToken(t, httpClient, ts.URL, url.Values{
		"grant_type":    {"refresh_token"},
		"refresh_token": {refreshToken},
		"client_id":     {clientID},
	})
	if refresh.StatusCode != http.StatusOK || refresh.Body["access_token"] == "" || refresh.Body["refresh_token"] == "" {
		t.Fatalf("refresh failed: %d %v", refresh.StatusCode, refresh.Body)
	}
	if refresh.Body["refresh_token"] == refreshToken || refresh.Body["access_token"] == accessToken {
		t.Fatal("refresh must rotate both tokens")
	}
	reuseRefresh := postToken(t, httpClient, ts.URL, url.Values{
		"grant_type":    {"refresh_token"},
		"refresh_token": {refreshToken},
		"client_id":     {clientID},
	})
	if reuseRefresh.StatusCode != http.StatusBadRequest || reuseRefresh.Body["error"] != "invalid_grant" {
		t.Fatalf("rotated refresh token reuse must fail: %d %v", reuseRefresh.StatusCode, reuseRefresh.Body)
	}
	assertMCPClientListsTools(t, ts.URL, bearerClient(refresh.Body["access_token"]))

	// 9. Deny flow.
	requestID, _ = startAuthorization(t, httpClient, authorizeURL)
	deny, err := httpClient.PostForm(ts.URL+"/authorize", url.Values{"request_id": {requestID}, "decision": {"deny"}})
	if err != nil {
		t.Fatalf("POST authorize deny: %v", err)
	}
	deny.Body.Close()
	denyLoc, _ := url.Parse(deny.Header.Get("Location"))
	if deny.StatusCode != http.StatusFound || denyLoc.Query().Get("error") != "access_denied" || denyLoc.Query().Get("state") != "state-xyz" {
		t.Fatalf("deny flow failed: status=%d location=%q", deny.StatusCode, deny.Header.Get("Location"))
	}

	// 10. Unregistered redirect_uri is rejected without redirecting.
	badAuthorize, err := httpClient.Get(ts.URL + "/authorize?" + url.Values{
		"response_type":         {"code"},
		"client_id":             {clientID},
		"redirect_uri":          {"https://evil.example/callback"},
		"code_challenge":        {codeChallenge},
		"code_challenge_method": {"S256"},
	}.Encode())
	if err != nil {
		t.Fatalf("GET authorize bad redirect: %v", err)
	}
	badAuthorize.Body.Close()
	if badAuthorize.StatusCode != http.StatusBadRequest || badAuthorize.Header.Get("Location") != "" {
		t.Fatalf("unregistered redirect_uri must get 400: %d %q", badAuthorize.StatusCode, badAuthorize.Header.Get("Location"))
	}

	// 11. Confidential clients (client_secret_post) authenticate at the token endpoint.
	secretID, secretResp := registerOAuthClient(t, httpClient, ts.URL, map[string]any{
		"client_name":                "Copilot Studio Test",
		"redirect_uris":              []string{"https://copilotstudio.microsoft.com/oauth/callback"},
		"token_endpoint_auth_method": "client_secret_post",
		"grant_types":                []string{"authorization_code"},
		"response_types":             []string{"code"},
	})
	if secretResp.ClientSecret == "" || secretResp.AuthMethod != "client_secret_post" {
		t.Fatalf("confidential registration failed: %+v", secretResp)
	}
	secretChallenge := base64.RawURLEncoding.EncodeToString(challengeSum[:])
	secretAuthorize := ts.URL + "/authorize?" + url.Values{
		"response_type":         {"code"},
		"client_id":             {secretID},
		"redirect_uri":          {"https://copilotstudio.microsoft.com/oauth/callback"},
		"state":                 {"state-4"},
		"code_challenge":        {secretChallenge},
		"code_challenge_method": {"S256"},
	}.Encode()
	secretRequestID, _ := startAuthorization(t, httpClient, secretAuthorize)
	secretApprove, err := httpClient.PostForm(ts.URL+"/authorize", url.Values{"request_id": {secretRequestID}, "decision": {"approve"}, "pin": {"pin-1234"}})
	if err != nil {
		t.Fatalf("POST authorize confidential: %v", err)
	}
	secretApprove.Body.Close()
	secretLoc, _ := url.Parse(secretApprove.Header.Get("Location"))
	secretCode := secretLoc.Query().Get("code")
	if secretCode == "" {
		t.Fatalf("confidential authorize failed: %q", secretApprove.Header.Get("Location"))
	}
	noSecret := postToken(t, httpClient, ts.URL, url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {secretCode},
		"redirect_uri":  {"https://copilotstudio.microsoft.com/oauth/callback"},
		"client_id":     {secretID},
		"code_verifier": {verifier},
	})
	if noSecret.StatusCode != http.StatusUnauthorized {
		t.Fatalf("missing client_secret must get 401, got %d %v", noSecret.StatusCode, noSecret.Body)
	}
}

func getJSON(t *testing.T, origin, endpoint string, out any) {
	t.Helper()
	resp, err := http.Get(endpoint)
	if err != nil {
		t.Fatalf("GET %s: %v", endpoint, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		raw, _ := io.ReadAll(resp.Body)
		t.Fatalf("GET %s status=%d body=%s", endpoint, resp.StatusCode, raw)
	}
	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		t.Fatalf("decode %s: %v", endpoint, err)
	}
}

type registeredClient struct {
	ClientID     string
	ClientSecret string
	AuthMethod   string
}

func registerOAuthClient(t *testing.T, client *http.Client, origin string, metadata map[string]any) (string, registeredClient) {
	t.Helper()
	payload, err := json.Marshal(metadata)
	if err != nil {
		t.Fatal(err)
	}
	req, _ := http.NewRequest(http.MethodPost, origin+"/register", strings.NewReader(string(payload)))
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("POST /register: %v", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("registration status=%d body=%s", resp.StatusCode, raw)
	}
	var parsed struct {
		ClientID     string `json:"client_id"`
		ClientSecret string `json:"client_secret"`
		AuthMethod   string `json:"token_endpoint_auth_method"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		t.Fatalf("decode registration: %v", err)
	}
	return parsed.ClientID, registeredClient{ClientID: parsed.ClientID, ClientSecret: parsed.ClientSecret, AuthMethod: parsed.AuthMethod}
}

type tokenResult struct {
	StatusCode int
	Body       map[string]string
}

func postToken(t *testing.T, client *http.Client, origin string, form url.Values) tokenResult {
	t.Helper()
	resp, err := client.PostForm(origin+"/token", form)
	if err != nil {
		t.Fatalf("POST /token: %v", err)
	}
	defer resp.Body.Close()
	var body map[string]string
	raw, _ := io.ReadAll(resp.Body)
	_ = json.Unmarshal(raw, &body)
	return tokenResult{StatusCode: resp.StatusCode, Body: body}
}

func newTestMCPClient(origin string, httpClient *http.Client) (*mcp.ClientSession, error) {
	client := mcp.NewClient(&mcp.Implementation{Name: "oauth-test-client", Version: "1.0.0"}, nil)
	return client.Connect(context.Background(), &mcp.StreamableClientTransport{
		Endpoint:             origin + "/mcp",
		HTTPClient:           httpClient,
		DisableStandaloneSSE: true,
	}, nil)
}

func assertMCPClientListsTools(t *testing.T, origin string, httpClient *http.Client) {
	t.Helper()
	session, err := newTestMCPClient(origin, httpClient)
	if err != nil {
		t.Fatalf("MCP connect: %v", err)
	}
	defer session.Close()
	found := false
	for tool, err := range session.Tools(context.Background(), nil) {
		if err != nil {
			t.Fatalf("list tools: %v", err)
		}
		if tool.Name == "check_runtime" {
			found = true
		}
	}
	if !found {
		t.Fatal("MCP tools list missing check_runtime")
	}
	result, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: "check_runtime"})
	if err != nil || result.IsError {
		t.Fatalf("check_runtime failed: res=%+v err=%v", result, err)
	}
}

// TestMCPOAuthStandardGoSDKClientEndToEnd drives discovery, dynamic client
// registration, PKCE authorization, token exchange and authenticated MCP calls
// with the Go SDK's standard MCP OAuth client implementation.
func TestMCPOAuthStandardGoSDKClientEndToEnd(t *testing.T) {
	ts := newOAuthTestServer(t, HTTPOptions{})
	redirectURI := "http://127.0.0.1:8976/callback"
	fetcher := func(ctx context.Context, args *auth.AuthorizationArgs) (*auth.AuthorizationResult, error) {
		parsed, err := url.Parse(args.URL)
		if err != nil {
			return nil, err
		}
		origin := parsed.Scheme + "://" + parsed.Host
		browser := noRedirectClient()
		resp, err := browser.Get(args.URL)
		if err != nil {
			return nil, err
		}
		page, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		match := consentRequestID.FindSubmatch(page)
		if match == nil {
			return nil, io.ErrUnexpectedEOF
		}
		approve, err := browser.PostForm(origin+"/authorize", url.Values{"request_id": {string(match[1])}, "decision": {"approve"}})
		if err != nil {
			return nil, err
		}
		approve.Body.Close()
		location, err := url.Parse(approve.Header.Get("Location"))
		if err != nil {
			return nil, err
		}
		query := location.Query()
		if query.Get("error") != "" {
			return nil, io.ErrUnexpectedEOF
		}
		return &auth.AuthorizationResult{Code: query.Get("code"), State: query.Get("state")}, nil
	}
	handler, err := auth.NewAuthorizationCodeHandler(&auth.AuthorizationCodeHandlerConfig{
		DynamicClientRegistrationConfig: &auth.DynamicClientRegistrationConfig{
			Metadata: &oauthex.ClientRegistrationMetadata{
				RedirectURIs:            []string{redirectURI},
				ClientName:              "Claude Desktop Test",
				TokenEndpointAuthMethod: "none",
				GrantTypes:              []string{"authorization_code", "refresh_token"},
				ResponseTypes:           []string{"code"},
			},
		},
		RedirectURL:              redirectURI,
		AuthorizationCodeFetcher: fetcher,
		RequestRefreshToken:      true,
	})
	if err != nil {
		t.Fatalf("NewAuthorizationCodeHandler: %v", err)
	}
	client := mcp.NewClient(&mcp.Implementation{Name: "oauth-e2e", Version: "1.0.0"}, nil)
	session, err := client.Connect(context.Background(), &mcp.StreamableClientTransport{
		Endpoint:             ts.URL + "/mcp",
		OAuthHandler:         handler,
		DisableStandaloneSSE: true,
	}, nil)
	if err != nil {
		t.Fatalf("MCP connect with OAuth handler: %v", err)
	}
	defer session.Close()
	result, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: "check_runtime"})
	if err != nil || result.IsError {
		t.Fatalf("check_runtime failed: res=%+v err=%v", result, err)
	}
}

func TestNormalizeMCPPublicURL(t *testing.T) {
	cases := map[string]string{
		"":                               "",
		"https://rta.example.com/":       "https://rta.example.com",
		"http://127.0.0.1:8788":          "http://127.0.0.1:8788",
		" https://rta.example.com/base ": "",
	}
	for input, want := range cases {
		got, err := NormalizeMCPPublicURL(input)
		if want == "" && input != "" {
			if err == nil {
				t.Errorf("NormalizeMCPPublicURL(%q) expected error, got %q", input, got)
			}
			continue
		}
		if err != nil || got != want {
			t.Errorf("NormalizeMCPPublicURL(%q) = %q, %v; want %q", input, got, err, want)
		}
	}
}

// TestConsentCSPAllowsCrossOriginRedirect guards against a "form-action 'self'"
// CSP directive on the consent page: Chromium applies form-action to redirects
// after a form submission, which silently blocks the 302 back to the client's
// redirect_uri (a different origin) and makes Approve appear to do nothing.
func TestConsentCSPAllowsCrossOriginRedirect(t *testing.T) {
	rec := httptest.NewRecorder()
	setConsentHeaders(rec)
	csp := rec.Header().Get("Content-Security-Policy")
	if csp == "" {
		t.Fatal("consent response missing Content-Security-Policy")
	}
	if strings.Contains(strings.ToLower(csp), "form-action") {
		t.Fatalf("consent CSP must not restrict form-action redirects: %q", csp)
	}
	if !strings.Contains(csp, "frame-ancestors 'none'") {
		t.Fatalf("consent CSP lost frame-ancestors: %q", csp)
	}
}
