package mcptunnel

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
)

func TestSharedRelayEmptyPairingCodeMessage(t *testing.T) {
	_, ts := newTestRelay(t, RelayConfig{PublicHost: "mcp.test", PublicScheme: "https"})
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
	registerBody := `{"client_name":"empty-code-test","redirect_uris":["` + redirectURI + `"],"token_endpoint_auth_method":"none","grant_types":["authorization_code","refresh_token"],"response_types":["code"]}`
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
	form := url.Values{"request_id": {match[1]}, "decision": {"approve"}, "access_code": {""}}
	resp, body = doPublic(t, client, ts.URL, "mcp.test", http.MethodPost, "/authorize", []byte(form.Encode()), map[string]string{"Content-Type": "application/x-www-form-urlencoded"})
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("empty code status=%d body=%s", resp.StatusCode, body)
	}
	page := string(body)
	if !strings.Contains(page, "Enter the pairing code") || !strings.Contains(page, "請輸入配對碼") {
		t.Fatalf("empty code page missing pairing-code guidance: %s", page)
	}
	if strings.Contains(page, "Session not found or offline") {
		t.Fatalf("empty code page should not claim session is offline: %s", page)
	}
	if strings.Contains(page, "Test Laptop") || strings.Contains(page, `name="session_id"`) {
		t.Fatalf("authorize page must not list or name sessions: %s", page)
	}
}
