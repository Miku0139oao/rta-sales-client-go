package mcptunnel

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/coder/websocket"
)

const codePairingVerifier = "shared-flow-verifier-0123456789abcdefghijklmnopqrstuvwxyz"

func pairingRegisterClient(t *testing.T, client *http.Client, base string) (clientID, redirectURI string) {
	t.Helper()
	redirectURI = "http://127.0.0.1:8765/callback"
	body := `{"client_name":"pairing-test","redirect_uris":["` + redirectURI + `"],"token_endpoint_auth_method":"none","grant_types":["authorization_code","refresh_token"],"response_types":["code"]}`
	resp, data := doPublic(t, client, base, "mcp.test", http.MethodPost, "/register", []byte(body), map[string]string{"Content-Type": "application/json"})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("register status=%d body=%s", resp.StatusCode, data)
	}
	var registered struct {
		ClientID string `json:"client_id"`
	}
	if err := json.Unmarshal(data, &registered); err != nil || registered.ClientID == "" {
		t.Fatalf("register response %q: %v", data, err)
	}
	return registered.ClientID, redirectURI
}

func pairingAuthorizePage(t *testing.T, client *http.Client, base, clientID, redirectURI string) (requestID, page string) {
	t.Helper()
	resp, body := doPublic(t, client, base, "mcp.test", http.MethodGet, relayAuthorizeURL(clientID, redirectURI), nil, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("authorize page status=%d body=%s", resp.StatusCode, body)
	}
	page = string(body)
	match := regexp.MustCompile(`name="request_id" value="([^"]+)"`).FindStringSubmatch(page)
	if match == nil {
		t.Fatalf("authorize page missing request_id: %s", page)
	}
	return match[1], page
}

func pairingApprove(t *testing.T, client *http.Client, base, requestID, code string) (*http.Response, string) {
	t.Helper()
	form := url.Values{"request_id": {requestID}, "decision": {"approve"}, "access_code": {code}}
	resp, body := doPublic(t, client, base, "mcp.test", http.MethodPost, "/authorize", []byte(form.Encode()), map[string]string{"Content-Type": "application/x-www-form-urlencoded"})
	return resp, string(body)
}

func pairingTokenAndCall(t *testing.T, client *http.Client, base, clientID, redirectURI, location string) string {
	t.Helper()
	parsed, err := url.Parse(location)
	if err != nil {
		t.Fatalf("redirect location %q: %v", location, err)
	}
	code := parsed.Query().Get("code")
	if code == "" {
		t.Fatalf("redirect missing code: %q", location)
	}
	tokenForm := url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {code},
		"redirect_uri":  {redirectURI},
		"client_id":     {clientID},
		"code_verifier": {codePairingVerifier},
	}
	resp, body := doPublic(t, client, base, "mcp.test", http.MethodPost, "/token", []byte(tokenForm.Encode()), map[string]string{"Content-Type": "application/x-www-form-urlencoded"})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("token status=%d body=%s", resp.StatusCode, body)
	}
	var tokens struct {
		AccessToken string `json:"access_token"`
	}
	if err := json.Unmarshal(body, &tokens); err != nil || tokens.AccessToken == "" {
		t.Fatalf("token response %q: %v", body, err)
	}
	resp, body = doPublic(t, client, base, "mcp.test", http.MethodPost, "/mcp", []byte(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`), map[string]string{
		"Authorization": "Bearer " + tokens.AccessToken,
		"Content-Type":  "application/json",
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("authenticated /mcp status=%d body=%s", resp.StatusCode, body)
	}
	return string(body)
}

// TestRelayAuthorizePageHidesSessionsAndPairsByCode covers the public-relay
// login flow: the page never lists connected sessions (no names or ids) and
// the pairing code alone selects which connected session to authorize.
func TestRelayAuthorizePageHidesSessionsAndPairsByCode(t *testing.T) {
	_, ts := newTestRelay(t, RelayConfig{PublicHost: "mcp.test", PublicScheme: "https"})

	upstreamA := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"session":"A"}`))
	}))
	defer upstreamA.Close()
	upstreamB := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"session":"B"}`))
	}))
	defer upstreamB.Close()

	const (
		idA     = "laptopone"
		secretA = "secret-one-0123456789abcdef"
		idB     = "laptoptwo"
		secretB = "secret-two-0123456789abcdef"
	)
	readyA := startConnector(t, ClientConfig{
		RelayURL:      ts.URL,
		TunnelID:      idA,
		Secret:        secretA,
		SessionName:   "Alice Secret Laptop",
		Upstream:      upstreamA.URL,
		UpstreamToken: "local-mcp-token-0123456789",
	})
	if origin := waitReady(t, readyA); origin != "https://mcp.test" {
		t.Fatalf("public base A = %q", origin)
	}
	readyB := startConnector(t, ClientConfig{
		RelayURL:      ts.URL,
		TunnelID:      idB,
		Secret:        secretB,
		SessionName:   "Bob Secret Desktop",
		Upstream:      upstreamB.URL,
		UpstreamToken: "local-mcp-token-0123456789",
	})
	if origin := waitReady(t, readyB); origin != "https://mcp.test" {
		t.Fatalf("public base B = %q", origin)
	}

	client := testClient()
	clientID, redirectURI := pairingRegisterClient(t, client, ts.URL)

	requestID, page := pairingAuthorizePage(t, client, ts.URL, clientID, redirectURI)
	for _, want := range []string{`name="access_code"`, `action="/authorize"`, "目前有 2 個"} {
		if !strings.Contains(page, want) {
			t.Errorf("authorize page missing %q", want)
		}
	}
	for _, leak := range []string{"Alice Secret Laptop", "Bob Secret Desktop", idA, idB, `name="session_id"`, `name="remember"`} {
		if strings.Contains(page, leak) {
			t.Errorf("authorize page exposed %q", leak)
		}
	}

	// The pairing code of session B alone selects session B.
	resp, body := pairingApprove(t, client, ts.URL, requestID, SessionCodeFor(idB, secretB))
	if resp.StatusCode != http.StatusFound {
		t.Fatalf("approve B status=%d body=%s", resp.StatusCode, body)
	}
	for _, cookie := range resp.Cookies() {
		if strings.Contains(cookie.Name, "device") {
			t.Errorf("pairing must not set a remembered-browser cookie: %v", cookie.Name)
		}
	}
	if got := pairingTokenAndCall(t, client, ts.URL, clientID, redirectURI, resp.Header.Get("Location")); got != `{"session":"B"}` {
		t.Fatalf("code B routed to %q, want upstream B", got)
	}

	// The pairing code of session A selects session A.
	requestID, _ = pairingAuthorizePage(t, client, ts.URL, clientID, redirectURI)
	resp, body = pairingApprove(t, client, ts.URL, requestID, SessionCodeFor(idA, secretA))
	if resp.StatusCode != http.StatusFound {
		t.Fatalf("approve A status=%d body=%s", resp.StatusCode, body)
	}
	if got := pairingTokenAndCall(t, client, ts.URL, clientID, redirectURI, resp.Header.Get("Location")); got != `{"session":"A"}` {
		t.Fatalf("code A routed to %q, want upstream A", got)
	}
}

// TestRelayPairingCodeLockoutAfterWrongAttempts verifies that guessing pairing
// codes is capped per consent and that the correct code cannot be used after
// the consent is discarded.
func TestRelayPairingCodeLockoutAfterWrongAttempts(t *testing.T) {
	_, ts := newTestRelay(t, RelayConfig{PublicHost: "mcp.test", PublicScheme: "https"})
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer upstream.Close()
	ready := startConnector(t, ClientConfig{
		RelayURL:      ts.URL,
		TunnelID:      "abc",
		Secret:        testSecret,
		Upstream:      upstream.URL,
		UpstreamToken: "local-mcp-token-0123456789",
	})
	waitReady(t, ready)

	client := testClient()
	clientID, redirectURI := pairingRegisterClient(t, client, ts.URL)
	requestID, _ := pairingAuthorizePage(t, client, ts.URL, clientID, redirectURI)

	for attempt := 1; attempt < relayMaxCodeAttempts; attempt++ {
		resp, body := pairingApprove(t, client, ts.URL, requestID, "AAAA-AAAA")
		if resp.StatusCode != http.StatusBadRequest || !strings.Contains(body, "Incorrect pairing code") {
			t.Fatalf("attempt %d: status=%d body=%s", attempt, resp.StatusCode, body)
		}
	}
	resp, body := pairingApprove(t, client, ts.URL, requestID, "AAAA-AAAA")
	if resp.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("final wrong attempt status=%d body=%s", resp.StatusCode, body)
	}
	// The consent is discarded, so even the real code cannot complete it.
	resp, body = pairingApprove(t, client, ts.URL, requestID, SessionCodeFor("abc", testSecret))
	if resp.StatusCode == http.StatusFound {
		t.Fatalf("consent stayed usable after lockout: body=%s", body)
	}
	if strings.Contains(body, "code=") {
		t.Fatalf("locked-out response leaked a redirect: %s", body)
	}
}

// TestRelayOAuthRateLimitPerIP verifies that the OAuth endpoints are rate
// limited per client IP while other IPs stay unaffected.
func TestRelayOAuthRateLimitPerIP(t *testing.T) {
	proxies, err := ParseTrustedProxies("127.0.0.1/32")
	if err != nil {
		t.Fatalf("parse proxies: %v", err)
	}
	_, ts := newTestRelay(t, RelayConfig{PublicHost: "mcp.test", PublicScheme: "https", TrustedProxies: proxies})
	client := testClient()
	clientID, redirectURI := pairingRegisterClient(t, client, ts.URL)
	authPath := relayAuthorizeURL(clientID, redirectURI)
	headers := map[string]string{"X-Forwarded-For": "203.0.113.7"}

	for i := 0; i < 120; i++ {
		resp, body := doPublic(t, client, ts.URL, "mcp.test", http.MethodGet, authPath, nil, headers)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("request %d status=%d body=%s", i+1, resp.StatusCode, body)
		}
	}
	resp, body := doPublic(t, client, ts.URL, "mcp.test", http.MethodGet, authPath, nil, headers)
	if resp.StatusCode != http.StatusTooManyRequests || !strings.Contains(string(body), "Too many requests") {
		t.Fatalf("rate limited request status=%d body=%s", resp.StatusCode, body)
	}
	other := map[string]string{"X-Forwarded-For": "203.0.113.8"}
	resp, body = doPublic(t, client, ts.URL, "mcp.test", http.MethodGet, authPath, nil, other)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("other IP status=%d body=%s", resp.StatusCode, body)
	}
}

// TestRelayTunnelCapPerIP verifies that one client IP cannot register more
// than MaxTunnelsPerIP tunnels, while reconnecting an existing tunnel works.
func TestRelayTunnelCapPerIP(t *testing.T) {
	proxies, err := ParseTrustedProxies("127.0.0.1/32")
	if err != nil {
		t.Fatalf("parse proxies: %v", err)
	}
	_, ts := newTestRelay(t, RelayConfig{PublicHost: "mcp.test", PublicScheme: "https", MaxTunnelsPerIP: 2, TrustedProxies: proxies})
	const secret = "secret-0123456789abcdef"
	dial := func(id string) (*websocket.Conn, *http.Response, error) {
		return dialTunnelWithHeaders(t, ts.URL, id, secret, "", map[string]string{
			"X-Session-Code": SessionCodeFor(id, secret),
		})
	}
	ws1, _, err := dial("tunnelone")
	if err != nil {
		t.Fatalf("first tunnel: %v", err)
	}
	if ready := readFrame(t, ws1); ready.Type != frameReady {
		t.Fatalf("first tunnel ready frame = %+v", ready)
	}
	ws2, _, err := dial("tunneltwo")
	if err != nil {
		t.Fatalf("second tunnel: %v", err)
	}
	if ready := readFrame(t, ws2); ready.Type != frameReady {
		t.Fatalf("second tunnel ready frame = %+v", ready)
	}
	if _, resp, err := dial("tunnelthree"); err == nil || resp == nil || resp.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("third tunnel from same IP: err=%v resp=%v, want 429", err, resp)
	}
	// Reconnecting an existing tunnel replaces the old connection and does not
	// consume another per-IP slot.
	ws1b, _, err := dial("tunnelone")
	if err != nil {
		t.Fatalf("reconnect first tunnel: %v", err)
	}
	if ready := readFrame(t, ws1b); ready.Type != frameReady {
		t.Fatalf("reconnect ready frame = %+v", ready)
	}
	// A different client IP still has capacity.
	ws4, _, err := dialTunnelWithHeaders(t, ts.URL, "tunnelfour", secret, "", map[string]string{
		"X-Session-Code":  SessionCodeFor("tunnelfour", secret),
		"X-Forwarded-For": "203.0.113.50",
	})
	if err != nil {
		t.Fatalf("tunnel from another IP: %v", err)
	}
	if ready := readFrame(t, ws4); ready.Type != frameReady {
		t.Fatalf("fourth tunnel ready frame = %+v", ready)
	}
}

// TestRelayConsentCSPAllowsCrossOriginRedirect guards against a "form-action
// 'self'" CSP directive on the login page: Chromium applies form-action to
// redirects after a form submission, which silently blocked the 302 back to
// the client's redirect_uri and made the Approve button appear to do nothing.
func TestRelayConsentCSPAllowsCrossOriginRedirect(t *testing.T) {
	_, ts := newTestRelay(t, RelayConfig{PublicHost: "mcp.test", PublicScheme: "https"})
	client := ts.Client()
	clientID, redirectURI := pairingRegisterClient(t, client, ts.URL)
	resp, body := doPublic(t, client, ts.URL, "mcp.test", http.MethodGet, relayAuthorizeURL(clientID, redirectURI), nil, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("authorize page status=%d body=%s", resp.StatusCode, body)
	}
	csp := resp.Header.Get("Content-Security-Policy")
	if csp == "" {
		t.Fatal("consent page missing Content-Security-Policy")
	}
	if strings.Contains(strings.ToLower(csp), "form-action") {
		t.Fatalf("consent CSP must not restrict form-action redirects: %q", csp)
	}
	if !strings.Contains(csp, "frame-ancestors 'none'") {
		t.Fatalf("consent CSP lost frame-ancestors: %q", csp)
	}
}
