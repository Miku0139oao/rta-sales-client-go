package mcptunnel

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"
)

func TestSharedRelayExpiredConsentRefreshesForm(t *testing.T) {
	relay, ts := newTestRelay(t, RelayConfig{PublicHost: "mcp.test", PublicScheme: "https"})
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer upstream.Close()
	ready := startConnector(t, ClientConfig{
		RelayURL:      ts.URL,
		TunnelID:      "abc",
		Secret:        testSecret,
		SessionName:   "Test Laptop",
		Upstream:      upstream.URL,
		UpstreamToken: "local-mcp-token-0123456789",
	})
	if origin := waitReady(t, ready); origin != "https://mcp.test" {
		t.Fatalf("public base = %q, want https://mcp.test", origin)
	}

	client := testClient()
	redirectURI := "http://127.0.0.1:8765/callback"
	registerBody := `{"client_name":"expiry-test","redirect_uris":["` + redirectURI + `"],"token_endpoint_auth_method":"none","grant_types":["authorization_code","refresh_token"],"response_types":["code"]}`
	resp, body := doPublic(t, client, ts.URL, "mcp.test", http.MethodPost, "/register", []byte(registerBody), map[string]string{"Content-Type": "application/json"})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("register status=%d body=%s", resp.StatusCode, body)
	}
	var registered struct {
		ClientID string `json:"client_id"`
	}
	if err := json.Unmarshal(body, &registered); err != nil || registered.ClientID == "" {
		t.Fatalf("register response %q: %v", body, err)
	}
	verifier := "shared-flow-verifier-0123456789abcdefghijklmnopqrstuvwxyz"
	authorizeQuery := url.Values{
		"response_type":         {"code"},
		"client_id":             {registered.ClientID},
		"redirect_uri":          {redirectURI},
		"code_challenge":        {relayPKCEChallenge(verifier)},
		"code_challenge_method": {"S256"},
		"state":                 {"shared-state"},
		"resource":              {"https://mcp.test/mcp"},
	}
	resp, body = doPublic(t, client, ts.URL, "mcp.test", http.MethodGet, "/authorize?"+authorizeQuery.Encode(), nil, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("authorize page status=%d body=%s", resp.StatusCode, body)
	}
	match := regexp.MustCompile(`name="request_id" value="([^"]+)"`).FindStringSubmatch(string(body))
	if match == nil {
		t.Fatalf("authorize page missing request_id")
	}
	oldRequestID := match[1]

	relay.oauth.mu.Lock()
	if consent := relay.oauth.consents[oldRequestID]; consent != nil {
		consent.Expires = time.Now().Add(-time.Minute)
	}
	relay.oauth.mu.Unlock()

	code := SessionCodeFor("abc", testSecret)
	form := url.Values{"request_id": {oldRequestID}, "decision": {"approve"}, "session_id": {"abc"}, "access_code": {code}}
	resp, body = doPublic(t, client, ts.URL, "mcp.test", http.MethodPost, "/authorize", []byte(form.Encode()), map[string]string{"Content-Type": "application/x-www-form-urlencoded"})
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expired consent status=%d body=%s", resp.StatusCode, body)
	}
	page := string(body)
	if !strings.Contains(page, "form was refreshed") || !strings.Contains(page, `action="/authorize"`) {
		t.Fatalf("expired consent should re-render the form: %s", page)
	}
	refreshed := regexp.MustCompile(`name="request_id" value="([^"]+)"`).FindStringSubmatch(page)
	if refreshed == nil || refreshed[1] == oldRequestID {
		t.Fatalf("expired consent did not issue a fresh request_id")
	}
	form.Set("request_id", refreshed[1])
	resp, body = doPublic(t, client, ts.URL, "mcp.test", http.MethodPost, "/authorize", []byte(form.Encode()), map[string]string{"Content-Type": "application/x-www-form-urlencoded"})
	if resp.StatusCode != http.StatusFound {
		t.Fatalf("approve after refresh status=%d body=%s", resp.StatusCode, body)
	}
	location, err := url.Parse(resp.Header.Get("Location"))
	if err != nil || location.Query().Get("code") == "" {
		t.Fatalf("approve after refresh redirect = %q (err %v)", resp.Header.Get("Location"), err)
	}
}
