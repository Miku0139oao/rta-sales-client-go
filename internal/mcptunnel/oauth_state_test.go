package mcptunnel

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

func relayAuthorizeURL(clientID, redirectURI string) string {
	q := url.Values{
		"response_type":         {"code"},
		"client_id":             {clientID},
		"redirect_uri":          {redirectURI},
		"code_challenge":        {relayPKCEChallenge("shared-flow-verifier-0123456789abcdefghijklmnopqrstuvwxyz")},
		"code_challenge_method": {"S256"},
		"state":                 {"state-1"},
		"resource":              {"https://mcp.test/mcp"},
	}
	return "/authorize?" + q.Encode()
}

func TestRelayOAuthStatePersistsAcrossRestart(t *testing.T) {
	stateFile := filepath.Join(t.TempDir(), "nested", "oauth-state.json")
	relayA, tsA := newTestRelay(t, RelayConfig{PublicHost: "mcp.test", PublicScheme: "https", StateFile: stateFile})
	client := testClient()
	redirectURI := "https://global.consent.azure-apim.net/redirect/test"
	registerBody := `{"client_name":"persisted","redirect_uris":["` + redirectURI + `"],"token_endpoint_auth_method":"none","grant_types":["authorization_code","refresh_token"],"response_types":["code"]}`
	resp, body := doPublic(t, client, tsA.URL, "mcp.test", http.MethodPost, "/register", []byte(registerBody), map[string]string{"Content-Type": "application/json"})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("register status=%d body=%s", resp.StatusCode, body)
	}
	var registered struct {
		ClientID string `json:"client_id"`
	}
	if err := json.Unmarshal(body, &registered); err != nil || registered.ClientID == "" {
		t.Fatalf("register response %q: %v", body, err)
	}
	relayA.oauth.mu.Lock()
	access, refresh, _, err := relayA.oauth.issueLocked(registered.ClientID, "", "https://mcp.test/mcp", "abc", relayA.oauth.now())
	relayA.oauth.mu.Unlock()
	if err != nil {
		t.Fatalf("issue tokens: %v", err)
	}

	// A fresh relay instance (simulating a process restart) restores clients
	// and tokens from the state file.
	relayB, tsB := newTestRelay(t, RelayConfig{PublicHost: "mcp.test", PublicScheme: "https", StateFile: stateFile})
	resp, body = doPublic(t, client, tsB.URL, "mcp.test", http.MethodGet, relayAuthorizeURL(registered.ClientID, redirectURI), nil, nil)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), `action="/authorize"`) {
		t.Fatalf("persisted client authorize status=%d body=%s", resp.StatusCode, body)
	}
	if grant := relayB.lookupAccessToken(access); grant == nil || grant.TunnelID != "abc" {
		t.Fatalf("persisted access token grant = %+v", grant)
	}
	relayB.oauth.mu.Lock()
	refreshGrant := relayB.oauth.refresh[refresh]
	relayB.oauth.mu.Unlock()
	if refreshGrant == nil || refreshGrant.TunnelID != "abc" {
		t.Fatalf("persisted refresh token grant = %+v", refreshGrant)
	}
}

func TestRelayAuthorizeAdoptsCachedDynamicClient(t *testing.T) {
	_, ts := newTestRelay(t, RelayConfig{PublicHost: "mcp.test", PublicScheme: "https"})
	redirectURI := "https://global.consent.azure-apim.net/redirect/cached"
	resp, body := doPublic(t, testClient(), ts.URL, "mcp.test", http.MethodGet, relayAuthorizeURL("rta_relay_cachedClientId123", redirectURI), nil, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("cached client authorize status=%d body=%s", resp.StatusCode, body)
	}
	page := string(body)
	if !strings.Contains(page, `action="/authorize"`) || regexp.MustCompile(`name="request_id" value="[^"]+"`).FindString(page) == "" {
		t.Fatalf("cached client authorize page missing consent form: %s", page)
	}
}

func TestRelayAuthorizeUnknownClientShowsHelpfulPage(t *testing.T) {
	_, ts := newTestRelay(t, RelayConfig{PublicHost: "mcp.test", PublicScheme: "https"})
	resp, body := doPublic(t, testClient(), ts.URL, "mcp.test", http.MethodGet, relayAuthorizeURL("not-a-registered-client", "https://example.test/cb"), nil, nil)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("unknown client status=%d", resp.StatusCode)
	}
	if !strings.Contains(string(body), "Unknown client") || !strings.Contains(string(body), "re-add") {
		t.Fatalf("unknown client page should guide the user: %s", body)
	}
}

func TestRelayPendingConsentSurvivesRestart(t *testing.T) {
	stateFile := filepath.Join(t.TempDir(), "oauth-state.json")
	_, tsA := newTestRelay(t, RelayConfig{PublicHost: "mcp.test", PublicScheme: "https", StateFile: stateFile})
	client := testClient()
	redirectURI := "https://global.consent.azure-apim.net/redirect/consent-restart"
	registerBody := `{"client_name":"consent-restart","redirect_uris":["` + redirectURI + `"],"token_endpoint_auth_method":"none","grant_types":["authorization_code","refresh_token"],"response_types":["code"]}`
	resp, body := doPublic(t, client, tsA.URL, "mcp.test", http.MethodPost, "/register", []byte(registerBody), map[string]string{"Content-Type": "application/json"})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("register status=%d body=%s", resp.StatusCode, body)
	}
	var registered struct {
		ClientID string `json:"client_id"`
	}
	if err := json.Unmarshal(body, &registered); err != nil || registered.ClientID == "" {
		t.Fatalf("register response %q: %v", body, err)
	}
	resp, body = doPublic(t, client, tsA.URL, "mcp.test", http.MethodGet, relayAuthorizeURL(registered.ClientID, redirectURI), nil, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("authorize page status=%d body=%s", resp.StatusCode, body)
	}
	match := regexp.MustCompile(`name="request_id" value="([^"]+)"`).FindStringSubmatch(string(body))
	if match == nil {
		t.Fatalf("authorize page missing request_id")
	}
	requestID := match[1]

	// Restart: a new relay process with the same state file plus a live session.
	_, tsB := newTestRelay(t, RelayConfig{PublicHost: "mcp.test", PublicScheme: "https", StateFile: stateFile})
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer upstream.Close()
	ready := startConnector(t, ClientConfig{
		RelayURL:      tsB.URL,
		TunnelID:      "abc",
		Secret:        testSecret,
		Upstream:      upstream.URL,
		UpstreamToken: "local-mcp-token-0123456789",
	})
	waitReady(t, ready)

	form := url.Values{"request_id": {requestID}, "decision": {"approve"}, "session_id": {"abc"}, "access_code": {SessionCodeFor("abc", testSecret)}}
	resp, body = doPublic(t, client, tsB.URL, "mcp.test", http.MethodPost, "/authorize", []byte(form.Encode()), map[string]string{"Content-Type": "application/x-www-form-urlencoded"})
	if resp.StatusCode != http.StatusFound {
		t.Fatalf("approve pending consent after restart status=%d body=%s", resp.StatusCode, body)
	}
	location, err := url.Parse(resp.Header.Get("Location"))
	if err != nil || location.Query().Get("code") == "" {
		t.Fatalf("approve after restart redirect = %q (err %v)", resp.Header.Get("Location"), err)
	}
}

func TestRelayOAuthStateExpiresOldGrants(t *testing.T) {
	stateFile := filepath.Join(t.TempDir(), "oauth-state.json")
	relayA := NewRelay(RelayConfig{PublicHost: "mcp.test", StateFile: stateFile})
	relayA.oauth.mu.Lock()
	_, _, _, err := relayA.oauth.issueLocked("c1", "", "https://mcp.test/mcp", "abc", relayA.oauth.now().Add(-31*24*time.Hour))
	relayA.oauth.mu.Unlock()
	if err != nil {
		t.Fatalf("issue: %v", err)
	}
	// Tokens that already expired are neither written nor resurrected by a
	// restart.
	relayB := NewRelay(RelayConfig{PublicHost: "mcp.test", StateFile: stateFile})
	relayB.oauth.mu.Lock()
	count := len(relayB.oauth.access) + len(relayB.oauth.refresh)
	relayB.oauth.mu.Unlock()
	if count != 0 {
		t.Fatalf("expired grants restored: %d", count)
	}
	_ = relayA.Close()
	_ = relayB.Close()
}
