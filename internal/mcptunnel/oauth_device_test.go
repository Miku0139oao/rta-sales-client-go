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

func deviceTestSession(t *testing.T, ts *httptest.Server) {
	t.Helper()
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	t.Cleanup(upstream.Close)
	ready := startConnector(t, ClientConfig{
		RelayURL:      ts.URL,
		TunnelID:      "abc",
		Secret:        testSecret,
		SessionName:   "Test Laptop",
		Upstream:      upstream.URL,
		UpstreamToken: "local-token-0123456789",
	})
	waitReady(t, ready)
}

func deviceTestRegister(t *testing.T, client *http.Client, base string) (clientID, redirectURI string) {
	t.Helper()
	redirectURI = "http://127.0.0.1:8765/callback"
	body := `{"client_name":"device-test","redirect_uris":["` + redirectURI + `"],"token_endpoint_auth_method":"none"}`
	resp, data := doPublic(t, client, base, "mcp.test", http.MethodPost, "/register", []byte(body), map[string]string{"Content-Type": "application/json"})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("register status=%d body=%s", resp.StatusCode, data)
	}
	var registered struct {
		ClientID string `json:"client_id"`
	}
	if err := json.Unmarshal(data, &registered); err != nil || registered.ClientID == "" {
		t.Fatalf("register response %q", data)
	}
	return registered.ClientID, redirectURI
}

func deviceTestAuthorizePage(t *testing.T, client *http.Client, base, clientID, redirectURI, cookie string) (requestID, page string) {
	t.Helper()
	query := url.Values{
		"response_type":         {"code"},
		"client_id":             {clientID},
		"redirect_uri":          {redirectURI},
		"code_challenge":        {relayPKCEChallenge("device-test-verifier-0123456789abcdefghijklmnopqrstuvwxyz")},
		"code_challenge_method": {"S256"},
		"state":                 {"device-state"},
		"resource":              {"https://mcp.test/mcp"},
	}
	headers := map[string]string{}
	if cookie != "" {
		headers["Cookie"] = cookie
	}
	resp, body := doPublic(t, client, base, "mcp.test", http.MethodGet, "/authorize?"+query.Encode(), nil, headers)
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

func deviceTestApprove(t *testing.T, client *http.Client, base, requestID, sessionID, accessCode, cookie string, remember bool) (*http.Response, string) {
	t.Helper()
	form := url.Values{
		"request_id":  {requestID},
		"decision":    {"approve"},
		"session_id":  {sessionID},
		"access_code": {accessCode},
	}
	if remember {
		form.Set("remember", "1")
	}
	headers := map[string]string{"Content-Type": "application/x-www-form-urlencoded"}
	if cookie != "" {
		headers["Cookie"] = cookie
	}
	resp, body := doPublic(t, client, base, "mcp.test", http.MethodPost, "/authorize", []byte(form.Encode()), headers)
	return resp, string(body)
}

func deviceTestSetCookie(t *testing.T, resp *http.Response) string {
	t.Helper()
	for _, cookie := range resp.Cookies() {
		if cookie.Name == relayDeviceCookieName && cookie.Value != "" {
			if !cookie.HttpOnly {
				t.Errorf("device cookie is not HttpOnly")
			}
			if !cookie.Secure {
				t.Errorf("device cookie is not Secure over https")
			}
			return cookie.Name + "=" + cookie.Value
		}
	}
	t.Fatalf("response has no %s cookie; headers=%v", relayDeviceCookieName, resp.Header.Values("Set-Cookie"))
	return ""
}

func TestRelayRememberBrowserSkipsPairingCode(t *testing.T) {
	_, ts := newTestRelay(t, RelayConfig{PublicHost: "mcp.test", PublicScheme: "https"})
	deviceTestSession(t, ts)
	client := testClient()
	clientID, redirectURI := deviceTestRegister(t, client, ts.URL)

	// First visit: no remembered session, the remember checkbox is offered.
	requestID, page := deviceTestAuthorizePage(t, client, ts.URL, clientID, redirectURI, "")
	if strings.Contains(page, "已記住此瀏覽器，免再輸入配對碼") {
		t.Fatalf("fresh browser should not show a remembered session")
	}
	if !strings.Contains(page, `name="remember"`) {
		t.Fatalf("authorize page missing remember checkbox")
	}
	if strings.Contains(page, `name="access_code" type="text" autocomplete="off" autocapitalize="characters" spellcheck="false" required`) {
		t.Errorf("pairing code input must not be HTML-required so remembered sessions can submit empty")
	}

	// Approve with the pairing code and "remember this browser".
	resp, body := deviceTestApprove(t, client, ts.URL, requestID, "abc", SessionCodeFor("abc", testSecret), "", true)
	if resp.StatusCode != http.StatusFound {
		t.Fatalf("approve with code: status=%d body=%s", resp.StatusCode, body)
	}
	cookieHeader := deviceTestSetCookie(t, resp)

	// Next visit with the cookie: the session is marked remembered and
	// approving with an empty pairing code succeeds.
	requestID, page = deviceTestAuthorizePage(t, client, ts.URL, clientID, redirectURI, cookieHeader)
	if !strings.Contains(page, "已記住此瀏覽器，免再輸入配對碼") {
		t.Fatalf("remembered session not marked on authorize page")
	}
	resp, body = deviceTestApprove(t, client, ts.URL, requestID, "abc", "", cookieHeader, true)
	if resp.StatusCode != http.StatusFound {
		t.Fatalf("approve remembered session without code: status=%d body=%s", resp.StatusCode, body)
	}
	location, err := url.Parse(resp.Header.Get("Location"))
	if err != nil || location.Query().Get("code") == "" {
		t.Fatalf("approve remembered session redirect = %q (%v)", resp.Header.Get("Location"), err)
	}

	// Without the cookie an empty pairing code is still rejected.
	requestID, _ = deviceTestAuthorizePage(t, client, ts.URL, clientID, redirectURI, "")
	if resp, body := deviceTestApprove(t, client, ts.URL, requestID, "abc", "", "", true); resp.StatusCode != http.StatusBadRequest || !strings.Contains(body, "請輸入此 session 的配對碼") {
		t.Fatalf("empty code without cookie: status=%d", resp.StatusCode)
	}

	// A tampered cookie is ignored.
	payloadPart, sigPart, _ := strings.Cut(strings.TrimPrefix(cookieHeader, relayDeviceCookieName+"="), ".")
	tamperedPayload := "x" + payloadPart[1:]
	tampered := relayDeviceCookieName + "=" + tamperedPayload + "." + sigPart
	requestID, page = deviceTestAuthorizePage(t, client, ts.URL, clientID, redirectURI, tampered)
	if strings.Contains(page, "已記住此瀏覽器，免再輸入配對碼") {
		t.Fatalf("tampered cookie was accepted")
	}
	if resp, body := deviceTestApprove(t, client, ts.URL, requestID, "abc", "", tampered, true); resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("empty code with tampered cookie: status=%d body=%s", resp.StatusCode, body)
	}

	// Unchecking "remember" forgets the session again.
	requestID, _ = deviceTestAuthorizePage(t, client, ts.URL, clientID, redirectURI, cookieHeader)
	resp, body = deviceTestApprove(t, client, ts.URL, requestID, "abc", SessionCodeFor("abc", testSecret), cookieHeader, false)
	if resp.StatusCode != http.StatusFound {
		t.Fatalf("approve without remember: status=%d body=%s", resp.StatusCode, body)
	}
	cleared := false
	for _, cookie := range resp.Cookies() {
		if cookie.Name == relayDeviceCookieName && cookie.MaxAge < 0 {
			cleared = true
		}
	}
	if !cleared {
		t.Fatalf("unchecking remember should clear the device cookie; Set-Cookie=%v", resp.Header.Values("Set-Cookie"))
	}
}

func TestRelayRememberedSessionBindsPairingCode(t *testing.T) {
	relay, ts := newTestRelay(t, RelayConfig{PublicHost: "mcp.test", PublicScheme: "https"})
	deviceTestSession(t, ts)
	client := testClient()
	clientID, redirectURI := deviceTestRegister(t, client, ts.URL)

	// A cookie that trusts session abc but with a different pairing-code
	// fingerprint (the connector's credentials changed) is not sufficient.
	value, err := encodeDeviceCookie(relay.oauth.deviceKey, map[string]deviceTrust{
		"abc": {Expires: time.Now().Add(time.Hour).Unix(), Code: "0000000000000000"},
	})
	if err != nil {
		t.Fatalf("encode cookie: %v", err)
	}
	cookieHeader := relayDeviceCookieName + "=" + value
	requestID, page := deviceTestAuthorizePage(t, client, ts.URL, clientID, redirectURI, cookieHeader)
	if strings.Contains(page, "已記住此瀏覽器，免再輸入配對碼") {
		t.Fatalf("cookie with stale pairing-code fingerprint was treated as trusted")
	}
	if resp, body := deviceTestApprove(t, client, ts.URL, requestID, "abc", "", cookieHeader, true); resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("stale fingerprint approved without code: status=%d body=%s", resp.StatusCode, body)
	}
}

func TestRelayRememberedBrowserSurvivesRestart(t *testing.T) {
	stateFile := t.TempDir() + "/oauth-state.json"
	cfg := RelayConfig{PublicHost: "mcp.test", PublicScheme: "https", StateFile: stateFile}
	relayA, tsA := newTestRelay(t, cfg)
	deviceTestSession(t, tsA)
	client := testClient()
	clientID, redirectURI := deviceTestRegister(t, client, tsA.URL)
	requestID, _ := deviceTestAuthorizePage(t, client, tsA.URL, clientID, redirectURI, "")
	resp, body := deviceTestApprove(t, client, tsA.URL, requestID, "abc", SessionCodeFor("abc", testSecret), "", true)
	if resp.StatusCode != http.StatusFound {
		t.Fatalf("approve: status=%d body=%s", resp.StatusCode, body)
	}
	cookieHeader := deviceTestSetCookie(t, resp)
	_ = relayA.Close()
	tsA.Close()

	_, tsB := newTestRelay(t, cfg)
	deviceTestSession(t, tsB)
	requestID, page := deviceTestAuthorizePage(t, client, tsB.URL, clientID, redirectURI, cookieHeader)
	if !strings.Contains(page, "已記住此瀏覽器，免再輸入配對碼") {
		t.Fatalf("remembered browser not trusted after relay restart")
	}
	if resp, body := deviceTestApprove(t, client, tsB.URL, requestID, "abc", "", cookieHeader, true); resp.StatusCode != http.StatusFound {
		t.Fatalf("approve after restart without code: status=%d body=%s", resp.StatusCode, body)
	}
}

func TestRelayEmptySessionsAutoRefreshAndLanding(t *testing.T) {
	_, ts := newTestRelay(t, RelayConfig{PublicHost: "mcp.test", PublicScheme: "https"})
	client := testClient()
	clientID, redirectURI := deviceTestRegister(t, client, ts.URL)

	// Landing page explains the flow and reports online sessions.
	resp, body := doPublic(t, client, ts.URL, "mcp.test", http.MethodGet, "/", nil, nil)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), "https://mcp.test/mcp") || !strings.Contains(string(body), "目前有 0 個") {
		t.Fatalf("landing page: status=%d body=%.200s", resp.StatusCode, body)
	}
	if resp, _ := doPublic(t, client, ts.URL, "mcp.test", http.MethodPost, "/", nil, nil); resp.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("POST / status=%d, want 405", resp.StatusCode)
	}

	// No session online: the authorize page refreshes itself until one shows up.
	_, page := deviceTestAuthorizePage(t, client, ts.URL, clientID, redirectURI, "")
	if !strings.Contains(page, `http-equiv="refresh"`) {
		t.Fatalf("authorize page with no sessions should auto-refresh")
	}

	deviceTestSession(t, ts)
	_, page = deviceTestAuthorizePage(t, client, ts.URL, clientID, redirectURI, "")
	if strings.Contains(page, `http-equiv="refresh"`) {
		t.Fatalf("authorize page with a session online should not auto-refresh")
	}
	resp, body = doPublic(t, client, ts.URL, "mcp.test", http.MethodGet, "/", nil, nil)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), "目前有 1 個") {
		t.Fatalf("landing page with session: status=%d body=%.200s", resp.StatusCode, body)
	}
}
