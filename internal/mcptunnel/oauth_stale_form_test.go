package mcptunnel

import (
	"encoding/json"
	"html"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
)

var (
	relayReturnToPattern = regexp.MustCompile(`name="return_to" value="([^"]*)"`)
	relayRequestPattern  = regexp.MustCompile(`name="request_id" value="([^"]+)"`)
)

const staleFormVerifier = "shared-flow-verifier-0123456789abcdefghijklmnopqrstuvwxyz"

func registerStaleFormClient(t *testing.T, client *http.Client, base, redirectURI string) string {
	t.Helper()
	body := `{"client_name":"stale-form","redirect_uris":["` + redirectURI + `"],"token_endpoint_auth_method":"none","grant_types":["authorization_code","refresh_token"],"response_types":["code"]}`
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
	return registered.ClientID
}

func renderStaleForm(t *testing.T, client *http.Client, base, clientID, redirectURI string) (requestID, returnTo string) {
	t.Helper()
	resp, body := doPublic(t, client, base, "mcp.test", http.MethodGet, relayAuthorizeURL(clientID, redirectURI), nil, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("authorize page status=%d body=%s", resp.StatusCode, body)
	}
	page := string(body)
	reqMatch := relayRequestPattern.FindStringSubmatch(page)
	retMatch := relayReturnToPattern.FindStringSubmatch(page)
	if reqMatch == nil || retMatch == nil || retMatch[1] == "" {
		t.Fatalf("authorize page missing request_id/return_to: %s", page)
	}
	return reqMatch[1], html.UnescapeString(retMatch[1])
}

func startStaleRelaySession(t *testing.T, relayURL string) {
	t.Helper()
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	t.Cleanup(upstream.Close)
	ready := startConnector(t, ClientConfig{
		RelayURL:      relayURL,
		TunnelID:      "abc",
		Secret:        testSecret,
		SessionName:   "Test Laptop",
		Upstream:      upstream.URL,
		UpstreamToken: "local-mcp-token-0123456789",
	})
	waitReady(t, ready)
}

// TestRelayStaleAuthorizeFormIsReissuedOnSubmit covers a consent form that was
// rendered by an earlier relay process (or left open long enough to expire):
// submitting it must rebuild the authorization request from the form's own
// return_to instead of dead-ending on the "Authorization request expired" page.
func TestRelayStaleAuthorizeFormIsReissuedOnSubmit(t *testing.T) {
	relayA, tsA := newTestRelay(t, RelayConfig{PublicHost: "mcp.test", PublicScheme: "https"})
	_ = relayA
	client := testClient()
	redirectURI := "https://global.consent.azure-apim.net/redirect/stale-form"
	clientID := registerStaleFormClient(t, client, tsA.URL, redirectURI)
	oldRequestID, returnTo := renderStaleForm(t, client, tsA.URL, clientID, redirectURI)
	if !strings.HasPrefix(returnTo, "/authorize?") {
		t.Fatalf("return_to = %q, want /authorize?...", returnTo)
	}

	// A fresh relay with no shared state has neither the consent nor the
	// dynamic client; recovery must re-adopt the client and issue a new code.
	_, tsB := newTestRelay(t, RelayConfig{PublicHost: "mcp.test", PublicScheme: "https"})
	startStaleRelaySession(t, tsB.URL)

	form := url.Values{
		"request_id":  {oldRequestID},
		"return_to":   {returnTo},
		"decision":    {"approve"},
		"session_id":  {"abc"},
		"access_code": {SessionCodeFor("abc", testSecret)},
	}
	resp, body := doPublic(t, client, tsB.URL, "mcp.test", http.MethodPost, "/authorize", []byte(form.Encode()), map[string]string{"Content-Type": "application/x-www-form-urlencoded"})
	if resp.StatusCode != http.StatusFound {
		t.Fatalf("stale form approve status=%d body=%s", resp.StatusCode, body)
	}
	location, err := url.Parse(resp.Header.Get("Location"))
	if err != nil || !strings.HasPrefix(resp.Header.Get("Location"), redirectURI) {
		t.Fatalf("stale form redirect = %q (err %v)", resp.Header.Get("Location"), err)
	}
	if location.Query().Get("state") != "state-1" {
		t.Fatalf("stale form redirect state = %q, want state-1", location.Query().Get("state"))
	}
	code := location.Query().Get("code")
	if code == "" {
		t.Fatalf("stale form redirect missing code: %q", resp.Header.Get("Location"))
	}

	exchange := url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {code},
		"redirect_uri":  {redirectURI},
		"client_id":     {clientID},
		"code_verifier": {staleFormVerifier},
	}
	resp, body = doPublic(t, client, tsB.URL, "mcp.test", http.MethodPost, "/token", []byte(exchange.Encode()), map[string]string{"Content-Type": "application/x-www-form-urlencoded"})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("token exchange after stale form status=%d body=%s", resp.StatusCode, body)
	}
	var tokens struct {
		AccessToken string `json:"access_token"`
	}
	if err := json.Unmarshal(body, &tokens); err != nil || tokens.AccessToken == "" {
		t.Fatalf("token response %q: %v", body, err)
	}
}

func TestRelayStaleAuthorizeFormRejectsUnsafeReturnTo(t *testing.T) {
	_, tsA := newTestRelay(t, RelayConfig{PublicHost: "mcp.test", PublicScheme: "https"})
	client := testClient()
	redirectURI := "https://global.consent.azure-apim.net/redirect/stale-form"
	clientID := registerStaleFormClient(t, client, tsA.URL, redirectURI)
	oldRequestID, _ := renderStaleForm(t, client, tsA.URL, clientID, redirectURI)

	_, tsB := newTestRelay(t, RelayConfig{PublicHost: "mcp.test", PublicScheme: "https"})
	startStaleRelaySession(t, tsB.URL)

	cases := map[string]string{
		"external url":   "https://evil.example/authorize?client_id=" + clientID,
		"other path":     "/token?client_id=" + clientID,
		"protocol relat": "//evil.example/authorize?client_id=" + clientID,
		"empty":          "",
		"garbage":        "not a url",
	}
	for name, returnTo := range cases {
		t.Run(name, func(t *testing.T) {
			form := url.Values{
				"request_id":  {oldRequestID},
				"return_to":   {returnTo},
				"decision":    {"approve"},
				"session_id":  {"abc"},
				"access_code": {SessionCodeFor("abc", testSecret)},
			}
			resp, body := doPublic(t, client, tsB.URL, "mcp.test", http.MethodPost, "/authorize", []byte(form.Encode()), map[string]string{"Content-Type": "application/x-www-form-urlencoded"})
			if resp.StatusCode != http.StatusBadRequest {
				t.Fatalf("unsafe return_to status=%d body=%s", resp.StatusCode, body)
			}
			if !strings.Contains(string(body), "Authorization request expired") {
				t.Fatalf("unsafe return_to should show the expired notice: %s", body)
			}
		})
	}
}
