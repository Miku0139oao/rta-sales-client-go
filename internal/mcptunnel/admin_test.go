package mcptunnel

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
)

const adminTestToken = "test-admin-token-0123456789abcdef"

func adminRequest(t *testing.T, client *http.Client, base, method, path, token string, body any, headers map[string]string) (*http.Response, []byte) {
	t.Helper()
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal body: %v", err)
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, base+path, reader)
	if err != nil {
		t.Fatalf("build admin request: %v", err)
	}
	req.Host = "mcp.test"
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	for key, value := range headers {
		req.Header.Set(key, value)
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read admin response: %v", err)
	}
	return resp, data
}

func decodeAdminJSON(t *testing.T, data []byte, dst any) {
	t.Helper()
	if err := json.Unmarshal(data, dst); err != nil {
		t.Fatalf("decode admin JSON %q: %v", data, err)
	}
}

// pairingTokensForTest runs the approve + token exchange half of the OAuth flow
// and returns the issued access and refresh tokens for admin revocation tests.
func pairingTokensForTest(t *testing.T, client *http.Client, base, clientID, redirectURI, requestID, code string) (access, refresh string) {
	t.Helper()
	resp, body := pairingApprove(t, client, base, requestID, code)
	if resp.StatusCode != http.StatusFound {
		t.Fatalf("approve status=%d body=%s", resp.StatusCode, body)
	}
	location, err := url.Parse(resp.Header.Get("Location"))
	if err != nil {
		t.Fatalf("parse redirect location: %v", err)
	}
	authCode := location.Query().Get("code")
	if authCode == "" {
		t.Fatalf("approve redirect missing code: %q", resp.Header.Get("Location"))
	}
	form := url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {authCode},
		"redirect_uri":  {redirectURI},
		"client_id":     {clientID},
		"code_verifier": {codePairingVerifier},
	}
	tokResp, tokBody := doPublic(t, client, base, "mcp.test", http.MethodPost, "/token", []byte(form.Encode()), map[string]string{"Content-Type": "application/x-www-form-urlencoded"})
	if tokResp.StatusCode != http.StatusOK {
		t.Fatalf("token status=%d body=%s", tokResp.StatusCode, tokBody)
	}
	var payload struct {
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
	}
	decodeAdminJSON(t, tokBody, &payload)
	if payload.AccessToken == "" || payload.RefreshToken == "" {
		t.Fatalf("token response missing tokens: %s", tokBody)
	}
	return payload.AccessToken, payload.RefreshToken
}

func refreshForTest(t *testing.T, client *http.Client, base, clientID, refresh string) (*http.Response, []byte) {
	t.Helper()
	form := url.Values{"grant_type": {"refresh_token"}, "refresh_token": {refresh}, "client_id": {clientID}}
	resp, body := doPublic(t, client, base, "mcp.test", http.MethodPost, "/token", []byte(form.Encode()), map[string]string{"Content-Type": "application/x-www-form-urlencoded"})
	return resp, body
}

func mcpWithToken(t *testing.T, client *http.Client, base, access string) (*http.Response, []byte) {
	t.Helper()
	return doPublic(t, client, base, "mcp.test", http.MethodPost, "/mcp", []byte(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`), map[string]string{
		"Authorization": "Bearer " + access,
		"Content-Type":  "application/json",
	})
}

type adminTunnelList struct {
	OK      bool              `json:"ok"`
	Tunnels []adminTunnelInfo `json:"tunnels"`
}

type adminClientList struct {
	OK      bool              `json:"ok"`
	Clients []adminClientInfo `json:"clients"`
}

type adminGrantList struct {
	OK     bool             `json:"ok"`
	Grants []adminGrantInfo `json:"grants"`
}

type adminBanList struct {
	OK   bool       `json:"ok"`
	Bans []relayBan `json:"bans"`
}

type adminEventList struct {
	OK     bool         `json:"ok"`
	Events []relayEvent `json:"events"`
}

type adminOverview struct {
	OK            bool             `json:"ok"`
	UptimeSeconds int64            `json:"uptimeSeconds"`
	Tunnels       map[string]int   `json:"tunnels"`
	OAuth         map[string]int   `json:"oauth"`
	Bans          int              `json:"bans"`
	Counters      map[string]int64 `json:"counters"`
}

// TestRelayAdminDisabledWithoutToken verifies the admin surface does not exist
// unless an admin token is configured.
func TestRelayAdminDisabledWithoutToken(t *testing.T) {
	_, ts := newTestRelay(t, RelayConfig{PublicHost: "mcp.test", PublicScheme: "https"})
	client := testClient()
	for _, path := range []string{"/admin", "/admin/app.js", "/admin/app.css", "/admin/api/overview", "/admin/api/tunnels"} {
		resp, body := adminRequest(t, client, ts.URL, http.MethodGet, path, "", nil, nil)
		if resp.StatusCode != http.StatusNotFound {
			t.Errorf("GET %s without admin token: status=%d body=%s, want 404", path, resp.StatusCode, body)
		}
	}
}

// TestRelayAdminAuthAndAssets verifies token auth on the JSON API and that the
// dashboard assets are served with a script-src 'self' CSP.
func TestRelayAdminAuthAndAssets(t *testing.T) {
	_, ts := newTestRelay(t, RelayConfig{PublicHost: "mcp.test", PublicScheme: "https", AdminToken: adminTestToken})
	client := testClient()

	// Static shell is public but carries no data and no token.
	resp, html := adminRequest(t, client, ts.URL, http.MethodGet, "/admin", "", nil, nil)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(html), `src="/admin/app.js"`) {
		t.Fatalf("admin page: status=%d body=%s", resp.StatusCode, html)
	}
	csp := resp.Header.Get("Content-Security-Policy")
	if !strings.Contains(csp, "script-src 'self'") || strings.Contains(csp, "unsafe-inline") {
		t.Errorf("admin page CSP = %q", csp)
	}
	if strings.Contains(string(html), adminTestToken) {
		t.Fatal("admin page leaked the admin token")
	}
	resp, js := adminRequest(t, client, ts.URL, http.MethodGet, "/admin/app.js", "", nil, nil)
	if resp.StatusCode != http.StatusOK || !strings.Contains(resp.Header.Get("Content-Type"), "javascript") || len(js) == 0 {
		t.Fatalf("admin app.js: status=%d type=%q len=%d", resp.StatusCode, resp.Header.Get("Content-Type"), len(js))
	}
	resp, css := adminRequest(t, client, ts.URL, http.MethodGet, "/admin/app.css", "", nil, nil)
	if resp.StatusCode != http.StatusOK || !strings.Contains(resp.Header.Get("Content-Type"), "text/css") || len(css) == 0 {
		t.Fatalf("admin app.css: status=%d type=%q len=%d", resp.StatusCode, resp.Header.Get("Content-Type"), len(css))
	}

	// API requires the bearer token.
	resp, body := adminRequest(t, client, ts.URL, http.MethodGet, "/admin/api/overview", "", nil, nil)
	if resp.StatusCode != http.StatusUnauthorized || !strings.Contains(resp.Header.Get("WWW-Authenticate"), "Bearer") {
		t.Fatalf("overview without token: status=%d body=%s", resp.StatusCode, body)
	}
	resp, body = adminRequest(t, client, ts.URL, http.MethodGet, "/admin/api/overview", "wrong-token-0123456789", nil, nil)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("overview with wrong token: status=%d body=%s", resp.StatusCode, body)
	}
	resp, body = adminRequest(t, client, ts.URL, http.MethodGet, "/admin/api/overview", adminTestToken, nil, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("overview with token: status=%d body=%s", resp.StatusCode, body)
	}
	var overview adminOverview
	decodeAdminJSON(t, body, &overview)
	if !overview.OK || overview.Tunnels["total"] != 0 {
		t.Errorf("overview = %+v", overview)
	}
	// Wrong method on an API route is rejected.
	resp, _ = adminRequest(t, client, ts.URL, http.MethodPost, "/admin/api/overview", adminTestToken, map[string]any{}, nil)
	if resp.StatusCode != http.StatusMethodNotAllowed {
		t.Errorf("POST overview status=%d, want 405", resp.StatusCode)
	}
	// Unknown admin path is 404.
	resp, _ = adminRequest(t, client, ts.URL, http.MethodGet, "/admin/nope", adminTestToken, nil, nil)
	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("GET /admin/nope status=%d, want 404", resp.StatusCode)
	}
}

// TestRelayAdminFailedAuthRateLimited verifies repeated bad tokens hit the
// stricter admin-auth bucket.
func TestRelayAdminFailedAuthRateLimited(t *testing.T) {
	_, ts := newTestRelay(t, RelayConfig{PublicHost: "mcp.test", PublicScheme: "https", AdminToken: adminTestToken})
	client := testClient()
	for i := 0; i < 10; i++ {
		resp, _ := adminRequest(t, client, ts.URL, http.MethodGet, "/admin/api/overview", "bad-token", nil, nil)
		if resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("attempt %d status=%d, want 401", i+1, resp.StatusCode)
		}
	}
	resp, _ := adminRequest(t, client, ts.URL, http.MethodGet, "/admin/api/overview", "bad-token", nil, nil)
	if resp.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("attempt 11 status=%d, want 429", resp.StatusCode)
	}
	// The valid token still works: the auth bucket only throttles failures.
	resp, body := adminRequest(t, client, ts.URL, http.MethodGet, "/admin/api/overview", adminTestToken, nil, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("valid token after failures: status=%d body=%s", resp.StatusCode, body)
	}
}

func waitTunnelConnected(t *testing.T, client *http.Client, base, id string, want bool) adminTunnelInfo {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	var last adminTunnelList
	for time.Now().Before(deadline) {
		_, body := adminRequest(t, client, base, http.MethodGet, "/admin/api/tunnels", adminTestToken, nil, nil)
		decodeAdminJSON(t, body, &last)
		for _, entry := range last.Tunnels {
			if entry.ID == id && entry.Connected == want {
				return entry
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("tunnel %s never reached connected=%v; last=%+v", id, want, last.Tunnels)
	return adminTunnelInfo{}
}

// TestRelayAdminTunnelsListDisconnectDelete covers listing connected tunnels,
// disconnecting (with reconnect), and deleting a tunnel together with its
// grants.
func TestRelayAdminTunnelsListDisconnectDelete(t *testing.T) {
	_, ts := newTestRelay(t, RelayConfig{PublicHost: "mcp.test", PublicScheme: "https", AdminToken: adminTestToken})
	client := testClient()
	const (
		id     = "adminone"
		secret = "secret-admin-one-0123456789"
		name   = "Admin Visible Laptop"
	)
	dial := func() *websocket.Conn {
		ws, resp, err := dialTunnelWithHeaders(t, ts.URL, id, secret, "", map[string]string{
			"X-Session-Code": SessionCodeFor(id, secret),
			"X-Session-Name": name,
		})
		if err != nil {
			t.Fatalf("dial tunnel: %v (resp=%v)", err, resp)
		}
		if ready := readFrame(t, ws); ready.Type != frameReady {
			t.Fatalf("ready frame = %+v", ready)
		}
		return ws
	}
	ws := dial()

	_, body := adminRequest(t, client, ts.URL, http.MethodGet, "/admin/api/tunnels", adminTestToken, nil, nil)
	var tunnels adminTunnelList
	decodeAdminJSON(t, body, &tunnels)
	if len(tunnels.Tunnels) != 1 {
		t.Fatalf("tunnels = %+v, want 1", tunnels.Tunnels)
	}
	info := tunnels.Tunnels[0]
	if info.ID != id || info.Name != name || !info.Connected || info.OwnerIP != "127.0.0.1" || info.Created.IsZero() || info.AccessGrants != 0 || info.RefreshGrants != 0 {
		t.Fatalf("tunnel info = %+v", info)
	}
	if jsonBody, _ := json.Marshal(info); strings.Contains(string(jsonBody), secret) || strings.Contains(string(jsonBody), SessionCodeFor(id, secret)) {
		t.Fatal("tunnel list leaked credentials")
	}

	// Pair a client so the tunnel owns one access and one refresh grant.
	clientID, redirectURI := pairingRegisterClient(t, client, ts.URL)
	requestID, _ := pairingAuthorizePage(t, client, ts.URL, clientID, redirectURI)
	access, refresh := pairingTokensForTest(t, client, ts.URL, clientID, redirectURI, requestID, SessionCodeFor(id, secret))

	_, body = adminRequest(t, client, ts.URL, http.MethodGet, "/admin/api/tunnels", adminTestToken, nil, nil)
	decodeAdminJSON(t, body, &tunnels)
	if got := tunnels.Tunnels[0]; got.AccessGrants != 1 || got.RefreshGrants != 1 {
		t.Fatalf("grant counts = %d/%d, want 1/1", got.AccessGrants, got.RefreshGrants)
	}

	// Disconnect drops the active connector connection but keeps the tunnel.
	resp, body := adminRequest(t, client, ts.URL, http.MethodPost, "/admin/api/tunnels/"+id+"/disconnect", adminTestToken, map[string]any{}, nil)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), `"wasConnected":true`) {
		t.Fatalf("disconnect: status=%d body=%s", resp.StatusCode, body)
	}
	readCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	_, _, readErr := ws.Read(readCtx)
	cancel()
	if readErr == nil {
		t.Fatal("tunnel socket stayed open after admin disconnect")
	}
	waitTunnelConnected(t, client, ts.URL, id, false)

	// Unknown tunnel action is 404.
	resp, _ = adminRequest(t, client, ts.URL, http.MethodPost, "/admin/api/tunnels/missing/disconnect", adminTestToken, map[string]any{}, nil)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("disconnect unknown: status=%d, want 404", resp.StatusCode)
	}
	// Disconnecting an offline tunnel reports wasConnected=false.
	resp, body = adminRequest(t, client, ts.URL, http.MethodPost, "/admin/api/tunnels/"+id+"/disconnect", adminTestToken, map[string]any{}, nil)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), `"wasConnected":false`) {
		t.Fatalf("disconnect offline: status=%d body=%s", resp.StatusCode, body)
	}

	// The connector can reconnect with the same credentials.
	ws2 := dial()
	waitTunnelConnected(t, client, ts.URL, id, true)

	// Delete removes the tunnel, closes the socket and revokes its grants.
	resp, body = adminRequest(t, client, ts.URL, http.MethodPost, "/admin/api/tunnels/"+id+"/delete", adminTestToken, map[string]any{}, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("delete: status=%d body=%s", resp.StatusCode, body)
	}
	var deleted struct {
		OK             bool `json:"ok"`
		WasConnected   bool `json:"wasConnected"`
		AccessRevoked  int  `json:"accessRevoked"`
		RefreshRevoked int  `json:"refreshRevoked"`
	}
	decodeAdminJSON(t, body, &deleted)
	if !deleted.OK || !deleted.WasConnected || deleted.AccessRevoked != 1 || deleted.RefreshRevoked != 1 {
		t.Fatalf("delete response = %+v", deleted)
	}
	readCtx, cancel = context.WithTimeout(context.Background(), 5*time.Second)
	_, _, readErr = ws2.Read(readCtx)
	cancel()
	if readErr == nil {
		t.Fatal("tunnel socket stayed open after admin delete")
	}
	_, body = adminRequest(t, client, ts.URL, http.MethodGet, "/admin/api/tunnels", adminTestToken, nil, nil)
	decodeAdminJSON(t, body, &tunnels)
	if len(tunnels.Tunnels) != 0 {
		t.Fatalf("tunnels after delete = %+v, want none", tunnels.Tunnels)
	}
	_, body = adminRequest(t, client, ts.URL, http.MethodGet, "/admin/api/grants", adminTestToken, nil, nil)
	var grants adminGrantList
	decodeAdminJSON(t, body, &grants)
	if len(grants.Grants) != 0 {
		t.Fatalf("grants after delete = %+v, want none", grants.Grants)
	}

	// Revoked credentials stop working.
	resp, body = mcpWithToken(t, client, ts.URL, access)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("revoked access token: status=%d body=%s, want 401", resp.StatusCode, body)
	}
	resp, body = refreshForTest(t, client, ts.URL, clientID, refresh)
	if resp.StatusCode != http.StatusBadRequest || !strings.Contains(string(body), "invalid_grant") {
		t.Fatalf("revoked refresh token: status=%d body=%s, want 400 invalid_grant", resp.StatusCode, body)
	}
}

// TestRelayAdminClientsAndRevoke covers client listing (without secrets),
// revoking a client's grants and deleting a client registration.
func TestRelayAdminClientsAndRevoke(t *testing.T) {
	_, ts := newTestRelay(t, RelayConfig{PublicHost: "mcp.test", PublicScheme: "https", AdminToken: adminTestToken})
	client := testClient()
	const (
		id     = "clientone"
		secret = "secret-client-one-0123456789"
	)
	ws, _, err := dialTunnelWithHeaders(t, ts.URL, id, secret, "", map[string]string{
		"X-Session-Code": SessionCodeFor(id, secret),
	})
	if err != nil {
		t.Fatalf("dial tunnel: %v", err)
	}
	if ready := readFrame(t, ws); ready.Type != frameReady {
		t.Fatalf("ready frame = %+v", ready)
	}

	clientID, redirectURI := pairingRegisterClient(t, client, ts.URL)
	requestID, _ := pairingAuthorizePage(t, client, ts.URL, clientID, redirectURI)
	access, refresh := pairingTokensForTest(t, client, ts.URL, clientID, redirectURI, requestID, SessionCodeFor(id, secret))

	// Listing never exposes client secrets.
	_, body := adminRequest(t, client, ts.URL, http.MethodGet, "/admin/api/clients", adminTestToken, nil, nil)
	if strings.Contains(string(body), `"secret"`) {
		t.Fatalf("client list includes a secret field: %s", body)
	}
	var clients adminClientList
	decodeAdminJSON(t, body, &clients)
	if len(clients.Clients) != 1 {
		t.Fatalf("clients = %+v, want 1", clients.Clients)
	}
	entry := clients.Clients[0]
	if entry.ID != clientID || entry.Name != "pairing-test" || len(entry.RedirectURIs) != 1 || entry.RedirectURIs[0] != redirectURI || entry.AuthMethod != "none" || entry.AccessGrants != 1 || entry.RefreshGrants != 1 {
		t.Fatalf("client entry = %+v", entry)
	}

	// Grants list exposes only metadata and short fingerprints, never tokens.
	_, body = adminRequest(t, client, ts.URL, http.MethodGet, "/admin/api/grants", adminTestToken, nil, nil)
	if strings.Contains(string(body), access) || strings.Contains(string(body), refresh) {
		t.Fatal("grants list leaked a token value")
	}
	var grants adminGrantList
	decodeAdminJSON(t, body, &grants)
	if len(grants.Grants) != 2 {
		t.Fatalf("grants = %+v, want access + refresh", grants.Grants)
	}
	kinds := map[string]bool{}
	for _, grant := range grants.Grants {
		kinds[grant.Kind] = true
		if grant.ClientID != clientID || grant.TunnelID != id || grant.ClientName != "pairing-test" || grant.Expires.IsZero() || grant.ID == "" {
			t.Errorf("grant entry = %+v", grant)
		}
	}
	if !kinds["access"] || !kinds["refresh"] {
		t.Fatalf("grant kinds = %v, want access and refresh", kinds)
	}

	// Revoking the client's grants leaves the client registered but logged out.
	resp, body := adminRequest(t, client, ts.URL, http.MethodPost, "/admin/api/clients/"+clientID+"/revoke", adminTestToken, map[string]any{}, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("client revoke: status=%d body=%s", resp.StatusCode, body)
	}
	var revoked struct {
		AccessRevoked  int `json:"accessRevoked"`
		RefreshRevoked int `json:"refreshRevoked"`
	}
	decodeAdminJSON(t, body, &revoked)
	if revoked.AccessRevoked != 1 || revoked.RefreshRevoked != 1 {
		t.Fatalf("client revoke response = %+v", revoked)
	}
	resp, body = mcpWithToken(t, client, ts.URL, access)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("access after client revoke: status=%d body=%s, want 401", resp.StatusCode, body)
	}
	resp, body = refreshForTest(t, client, ts.URL, clientID, refresh)
	if resp.StatusCode != http.StatusBadRequest || !strings.Contains(string(body), "invalid_grant") {
		t.Fatalf("refresh after client revoke: status=%d body=%s, want 400 invalid_grant", resp.StatusCode, body)
	}
	_, body = adminRequest(t, client, ts.URL, http.MethodGet, "/admin/api/grants", adminTestToken, nil, nil)
	decodeAdminJSON(t, body, &grants)
	if len(grants.Grants) != 0 {
		t.Fatalf("grants after revoke = %+v, want none", grants.Grants)
	}

	// Unknown client operations are 404.
	resp, _ = adminRequest(t, client, ts.URL, http.MethodPost, "/admin/api/clients/rta_relay_missing/revoke", adminTestToken, map[string]any{}, nil)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("revoke unknown client: status=%d, want 404", resp.StatusCode)
	}

	// Pair again, then delete the client registration outright.
	requestID, _ = pairingAuthorizePage(t, client, ts.URL, clientID, redirectURI)
	access, refresh = pairingTokensForTest(t, client, ts.URL, clientID, redirectURI, requestID, SessionCodeFor(id, secret))
	resp, body = adminRequest(t, client, ts.URL, http.MethodPost, "/admin/api/clients/"+clientID+"/delete", adminTestToken, map[string]any{}, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("client delete: status=%d body=%s", resp.StatusCode, body)
	}
	_, body = adminRequest(t, client, ts.URL, http.MethodGet, "/admin/api/clients", adminTestToken, nil, nil)
	decodeAdminJSON(t, body, &clients)
	if len(clients.Clients) != 0 {
		t.Fatalf("clients after delete = %+v, want none", clients.Clients)
	}
	resp, body = mcpWithToken(t, client, ts.URL, access)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("access after client delete: status=%d body=%s, want 401", resp.StatusCode, body)
	}
	resp, body = refreshForTest(t, client, ts.URL, clientID, refresh)
	if resp.StatusCode != http.StatusUnauthorized || !strings.Contains(string(body), "invalid_client") {
		t.Fatalf("refresh after client delete: status=%d body=%s, want 401 invalid_client", resp.StatusCode, body)
	}
}

// TestRelayAdminRevokeEndpoint covers the combined /admin/api/revoke mutation.
func TestRelayAdminRevokeEndpoint(t *testing.T) {
	_, ts := newTestRelay(t, RelayConfig{PublicHost: "mcp.test", PublicScheme: "https", AdminToken: adminTestToken})
	client := testClient()
	const (
		id     = "revoketunnel"
		secret = "secret-revoke-0123456789"
	)
	ws, _, err := dialTunnelWithHeaders(t, ts.URL, id, secret, "", map[string]string{"X-Session-Code": SessionCodeFor(id, secret)})
	if err != nil {
		t.Fatalf("dial tunnel: %v", err)
	}
	if ready := readFrame(t, ws); ready.Type != frameReady {
		t.Fatalf("ready frame = %+v", ready)
	}
	clientID, redirectURI := pairingRegisterClient(t, client, ts.URL)
	requestID, _ := pairingAuthorizePage(t, client, ts.URL, clientID, redirectURI)
	access, refresh := pairingTokensForTest(t, client, ts.URL, clientID, redirectURI, requestID, SessionCodeFor(id, secret))

	// Missing selectors are rejected.
	resp, body := adminRequest(t, client, ts.URL, http.MethodPost, "/admin/api/revoke", adminTestToken, map[string]any{}, nil)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("revoke without selectors: status=%d body=%s, want 400", resp.StatusCode, body)
	}
	// Invalid JSON is rejected.
	req, _ := http.NewRequest(http.MethodPost, ts.URL+"/admin/api/revoke", strings.NewReader("not json"))
	req.Host = "mcp.test"
	req.Header.Set("Authorization", "Bearer "+adminTestToken)
	badResp, err := client.Do(req)
	if err != nil {
		t.Fatalf("bad json revoke: %v", err)
	}
	badResp.Body.Close()
	if badResp.StatusCode != http.StatusBadRequest {
		t.Fatalf("bad json revoke: status=%d, want 400", badResp.StatusCode)
	}

	// Revoking by tunnel id revokes the grants but keeps the tunnel.
	resp, body = adminRequest(t, client, ts.URL, http.MethodPost, "/admin/api/revoke", adminTestToken, map[string]string{"tunnelId": id}, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("revoke by tunnel: status=%d body=%s", resp.StatusCode, body)
	}
	var revoked struct {
		AccessRevoked  int `json:"accessRevoked"`
		RefreshRevoked int `json:"refreshRevoked"`
	}
	decodeAdminJSON(t, body, &revoked)
	if revoked.AccessRevoked != 1 || revoked.RefreshRevoked != 1 {
		t.Fatalf("revoke by tunnel response = %+v", revoked)
	}
	resp, body = mcpWithToken(t, client, ts.URL, access)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("access after revoke: status=%d body=%s, want 401", resp.StatusCode, body)
	}
	resp, body = refreshForTest(t, client, ts.URL, clientID, refresh)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("refresh after revoke: status=%d body=%s, want 400", resp.StatusCode, body)
	}
	_, body = adminRequest(t, client, ts.URL, http.MethodGet, "/admin/api/tunnels", adminTestToken, nil, nil)
	var tunnels adminTunnelList
	decodeAdminJSON(t, body, &tunnels)
	if len(tunnels.Tunnels) != 1 || !tunnels.Tunnels[0].Connected || tunnels.Tunnels[0].AccessGrants != 0 {
		t.Fatalf("tunnel after revoke = %+v", tunnels.Tunnels)
	}
	// Revoking a client that has no grants succeeds with zero counts.
	resp, body = adminRequest(t, client, ts.URL, http.MethodPost, "/admin/api/revoke", adminTestToken, map[string]string{"clientId": clientID}, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("revoke by client: status=%d body=%s", resp.StatusCode, body)
	}
}

// TestRelayAdminBanBlocksAndUnbans covers IP bans: existing tunnels from the
// banned address are kicked and deleted with their grants, new connects and
// OAuth requests from the address are refused, and admin access keeps working.
func TestRelayAdminBanBlocksAndUnbans(t *testing.T) {
	_, ts := newTestRelay(t, RelayConfig{PublicHost: "mcp.test", PublicScheme: "https", AdminToken: adminTestToken})
	client := testClient()
	const (
		id     = "bantunnel"
		secret = "secret-ban-0123456789"
	)
	ws, _, err := dialTunnelWithHeaders(t, ts.URL, id, secret, "", map[string]string{"X-Session-Code": SessionCodeFor(id, secret)})
	if err != nil {
		t.Fatalf("dial tunnel: %v", err)
	}
	if ready := readFrame(t, ws); ready.Type != frameReady {
		t.Fatalf("ready frame = %+v", ready)
	}
	clientID, redirectURI := pairingRegisterClient(t, client, ts.URL)
	requestID, _ := pairingAuthorizePage(t, client, ts.URL, clientID, redirectURI)
	access, refresh := pairingTokensForTest(t, client, ts.URL, clientID, redirectURI, requestID, SessionCodeFor(id, secret))

	// Invalid ban targets are rejected.
	for _, target := range []string{"", "not-an-ip", "999.1.1.1", "10.0.0.0/33", "1.2.3.4 5.6.7.8"} {
		resp, body := adminRequest(t, client, ts.URL, http.MethodPost, "/admin/api/bans", adminTestToken, map[string]string{"target": target}, nil)
		if resp.StatusCode != http.StatusBadRequest {
			t.Errorf("ban target %q: status=%d body=%s, want 400", target, resp.StatusCode, body)
		}
	}

	resp, body := adminRequest(t, client, ts.URL, http.MethodPost, "/admin/api/bans", adminTestToken, map[string]string{"target": "127.0.0.1", "reason": "abuse test"}, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("ban: status=%d body=%s", resp.StatusCode, body)
	}
	var banned struct {
		OK             bool     `json:"ok"`
		Ban            relayBan `json:"ban"`
		Kicked         int      `json:"kicked"`
		TunnelsRemoved int      `json:"tunnelsRemoved"`
		AccessRevoked  int      `json:"accessRevoked"`
		RefreshRevoked int      `json:"refreshRevoked"`
	}
	decodeAdminJSON(t, body, &banned)
	if !banned.OK || banned.Ban.Target != "127.0.0.1" || banned.Ban.Reason != "abuse test" || banned.Kicked != 1 || banned.TunnelsRemoved != 1 || banned.AccessRevoked != 1 || banned.RefreshRevoked != 1 {
		t.Fatalf("ban response = %+v", banned)
	}
	readCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	_, _, readErr := ws.Read(readCtx)
	cancel()
	if readErr == nil {
		t.Fatal("banned tunnel socket stayed open")
	}
	_, body = adminRequest(t, client, ts.URL, http.MethodGet, "/admin/api/tunnels", adminTestToken, nil, nil)
	var tunnels adminTunnelList
	decodeAdminJSON(t, body, &tunnels)
	if len(tunnels.Tunnels) != 0 {
		t.Fatalf("tunnels after ban = %+v, want none", tunnels.Tunnels)
	}
	_, body = adminRequest(t, client, ts.URL, http.MethodGet, "/admin/api/bans", adminTestToken, nil, nil)
	var bans adminBanList
	decodeAdminJSON(t, body, &bans)
	if len(bans.Bans) != 1 || bans.Bans[0].Target != "127.0.0.1" || bans.Bans[0].Reason != "abuse test" {
		t.Fatalf("bans = %+v", bans.Bans)
	}

	// New tunnel connections from the banned address are refused.
	if _, resp, err := dialTunnelWithHeaders(t, ts.URL, "bannext", "secret-ban-next-0123456789", "", map[string]string{
		"X-Session-Code": SessionCodeFor("bannext", "secret-ban-next-0123456789"),
	}); err == nil || resp == nil || resp.StatusCode != http.StatusForbidden {
		t.Fatalf("banned connect: err=%v resp=%v, want 403", err, resp)
	}
	// Reconnect of the deleted tunnel is refused too.
	if _, resp, err := dialTunnelWithHeaders(t, ts.URL, id, secret, "", map[string]string{"X-Session-Code": SessionCodeFor(id, secret)}); err == nil || resp == nil || resp.StatusCode != http.StatusForbidden {
		t.Fatalf("banned reconnect: err=%v resp=%v, want 403", err, resp)
	}
	// OAuth endpoints refuse the banned address.
	registerBody := `{"client_name":"banned","redirect_uris":["https://example.com/cb"]}`
	resp, body = doPublic(t, client, ts.URL, "mcp.test", http.MethodPost, "/register", []byte(registerBody), map[string]string{"Content-Type": "application/json"})
	if resp.StatusCode != http.StatusForbidden || !strings.Contains(string(body), "access_denied") {
		t.Fatalf("banned register: status=%d body=%s, want 403", resp.StatusCode, body)
	}
	resp, body = doPublic(t, client, ts.URL, "mcp.test", http.MethodGet, relayAuthorizeURL(clientID, redirectURI), nil, nil)
	if resp.StatusCode != http.StatusForbidden || !strings.Contains(string(body), "封鎖") {
		t.Fatalf("banned authorize page: status=%d body=%s, want 403 notice", resp.StatusCode, body)
	}
	resp, body = refreshForTest(t, client, ts.URL, clientID, refresh)
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("banned token: status=%d body=%s, want 403", resp.StatusCode, body)
	}

	// The admin API is exempt from the ban so the operator cannot lock
	// themselves out.
	resp, body = adminRequest(t, client, ts.URL, http.MethodGet, "/admin/api/overview", adminTestToken, nil, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("admin overview from banned IP: status=%d body=%s", resp.StatusCode, body)
	}
	var overview adminOverview
	decodeAdminJSON(t, body, &overview)
	if overview.Bans != 1 || overview.Counters["blocked_requests"] < 1 {
		t.Errorf("overview after ban = %+v", overview)
	}

	// Unban restores access.
	resp, body = adminRequest(t, client, ts.URL, http.MethodPost, "/admin/api/unban", adminTestToken, map[string]string{"target": "127.0.0.1"}, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("unban: status=%d body=%s", resp.StatusCode, body)
	}
	ws2, _, err := dialTunnelWithHeaders(t, ts.URL, "bannext", "secret-ban-next-0123456789", "", map[string]string{
		"X-Session-Code": SessionCodeFor("bannext", "secret-ban-next-0123456789"),
	})
	if err != nil {
		t.Fatalf("connect after unban: %v", err)
	}
	if ready := readFrame(t, ws2); ready.Type != frameReady {
		t.Fatalf("ready frame after unban = %+v", ready)
	}
	resp, _ = adminRequest(t, client, ts.URL, http.MethodPost, "/admin/api/unban", adminTestToken, map[string]string{"target": "127.0.0.1"}, nil)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("second unban: status=%d, want 404", resp.StatusCode)
	}
	// The revoked access and refresh tokens stay dead after the unban.
	if resp, _ := mcpWithToken(t, client, ts.URL, access); resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("access after unban: status=%d, want 401", resp.StatusCode)
	}
	if resp, _ := refreshForTest(t, client, ts.URL, clientID, refresh); resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("refresh after unban: status=%d, want 400", resp.StatusCode)
	}
}

// TestRelayAdminBanCIDRWithTrustedProxy verifies CIDR bans match client IPs
// resolved through a trusted proxy's X-Forwarded-For chain.
func TestRelayAdminBanCIDRWithTrustedProxy(t *testing.T) {
	proxies, err := ParseTrustedProxies("127.0.0.1/32")
	if err != nil {
		t.Fatalf("parse proxies: %v", err)
	}
	_, ts := newTestRelay(t, RelayConfig{PublicHost: "mcp.test", PublicScheme: "https", AdminToken: adminTestToken, TrustedProxies: proxies})
	client := testClient()

	resp, body := adminRequest(t, client, ts.URL, http.MethodPost, "/admin/api/bans", adminTestToken, map[string]string{"target": "203.0.113.77/24", "reason": "range"}, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("cidr ban: status=%d body=%s", resp.StatusCode, body)
	}
	var banned struct {
		Ban relayBan `json:"ban"`
	}
	decodeAdminJSON(t, body, &banned)
	if banned.Ban.Target != "203.0.113.0/24" {
		t.Fatalf("canonical ban target = %q, want 203.0.113.0/24", banned.Ban.Target)
	}
	// Inside the range: refused.
	secret := "secret-cidr-0123456789"
	if _, resp, err := dialTunnelWithHeaders(t, ts.URL, "cidrtunnel", secret, "", map[string]string{
		"X-Session-Code":  SessionCodeFor("cidrtunnel", secret),
		"X-Forwarded-For": "203.0.113.9",
	}); err == nil || resp == nil || resp.StatusCode != http.StatusForbidden {
		t.Fatalf("connect inside banned CIDR: err=%v resp=%v, want 403", err, resp)
	}
	// Outside the range: allowed.
	ws, _, err := dialTunnelWithHeaders(t, ts.URL, "cidrtunnel", secret, "", map[string]string{
		"X-Session-Code":  SessionCodeFor("cidrtunnel", secret),
		"X-Forwarded-For": "198.51.100.9",
	})
	if err != nil {
		t.Fatalf("connect outside banned CIDR: %v", err)
	}
	if ready := readFrame(t, ws); ready.Type != frameReady {
		t.Fatalf("ready frame = %+v", ready)
	}
}

// TestRelayAdminEventsAndCounters verifies the audit trail, its newest-first
// order and that no secrets ever reach the event log, plus the overview
// counters.
func TestRelayAdminEventsAndCounters(t *testing.T) {
	_, ts := newTestRelay(t, RelayConfig{PublicHost: "mcp.test", PublicScheme: "https", AdminToken: adminTestToken})
	client := testClient()
	const (
		id     = "eventtunnel"
		secret = "secret-event-0123456789"
	)
	ws, _, err := dialTunnelWithHeaders(t, ts.URL, id, secret, "", map[string]string{
		"X-Session-Code": SessionCodeFor(id, secret),
		"X-Session-Name": "Event Session",
	})
	if err != nil {
		t.Fatalf("dial tunnel: %v", err)
	}
	if ready := readFrame(t, ws); ready.Type != frameReady {
		t.Fatalf("ready frame = %+v", ready)
	}
	clientID, redirectURI := pairingRegisterClient(t, client, ts.URL)

	// Wrong pairing code first so a pairing_code_rejected event is recorded.
	requestID, _ := pairingAuthorizePage(t, client, ts.URL, clientID, redirectURI)
	approveResp, approveBody := pairingApprove(t, client, ts.URL, requestID, "AAAA-BBBB")
	if approveResp.StatusCode != http.StatusBadRequest {
		t.Fatalf("wrong code: status=%d body=%s", approveResp.StatusCode, approveBody)
	}
	// Then the correct code and a token exchange.
	requestID, _ = pairingAuthorizePage(t, client, ts.URL, clientID, redirectURI)
	access, refresh := pairingTokensForTest(t, client, ts.URL, clientID, redirectURI, requestID, SessionCodeFor(id, secret))
	// Refresh once.
	refreshResp, refreshBody := refreshForTest(t, client, ts.URL, clientID, refresh)
	if refreshResp.StatusCode != http.StatusOK {
		t.Fatalf("refresh: status=%d body=%s", refreshResp.StatusCode, refreshBody)
	}
	var refreshed struct {
		RefreshToken string `json:"refresh_token"`
	}
	decodeAdminJSON(t, refreshBody, &refreshed)
	refresh = refreshed.RefreshToken

	// Admin actions: revoke, disconnect, ban, unban.
	adminRequest(t, client, ts.URL, http.MethodPost, "/admin/api/revoke", adminTestToken, map[string]string{"tunnelId": id}, nil)
	adminRequest(t, client, ts.URL, http.MethodPost, "/admin/api/tunnels/"+id+"/disconnect", adminTestToken, map[string]any{}, nil)
	// The fake connector never answers the close handshake, so drop the socket
	// from this side to let the server notice the disconnect promptly.
	_ = ws.CloseNow()
	adminRequest(t, client, ts.URL, http.MethodPost, "/admin/api/bans", adminTestToken, map[string]string{"target": "198.51.100.0/24", "reason": "audit"}, nil)
	adminRequest(t, client, ts.URL, http.MethodPost, "/admin/api/unban", adminTestToken, map[string]string{"target": "198.51.100.0/24"}, nil)

	// Wait until the disconnect event from the closed socket has landed.
	deadline := time.Now().Add(10 * time.Second)
	var events adminEventList
	var rawEvents []byte
	for {
		_, rawEvents = adminRequest(t, client, ts.URL, http.MethodGet, "/admin/api/events?limit=200", adminTestToken, nil, nil)
		decodeAdminJSON(t, rawEvents, &events)
		seen := map[string]bool{}
		for _, ev := range events.Events {
			seen[ev.Type] = true
		}
		if seen["tunnel_disconnected"] && seen["admin_unban"] {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("expected events missing; have %v", seen)
		}
		time.Sleep(20 * time.Millisecond)
	}

	seen := map[string]bool{}
	for i, ev := range events.Events {
		seen[ev.Type] = true
		if ev.Time.IsZero() {
			t.Errorf("event %d (%s) has zero time", i, ev.Type)
		}
		if i > 0 && ev.Time.After(events.Events[i-1].Time) {
			t.Errorf("events not newest-first at %d: %v after %v", i, ev.Time, events.Events[i-1].Time)
		}
	}
	for _, want := range []string{
		"tunnel_connected", "client_registered", "pairing_code_rejected", "pairing_approved",
		"token_issued", "token_refreshed", "admin_revoke", "admin_disconnect_tunnel",
		"admin_ban", "admin_unban", "tunnel_disconnected",
	} {
		if !seen[want] {
			t.Errorf("event log missing %q; have %v", want, seen)
		}
	}

	// No secrets in the audit log.
	logText := string(rawEvents)
	for _, secretValue := range []string{access, refresh, secret, SessionCodeFor(id, secret), "AAAA-BBBB", adminTestToken} {
		if secretValue != "" && strings.Contains(logText, secretValue) {
			t.Errorf("audit events leaked a secret value %q", secretValue)
		}
	}

	// Approval event carries the session and client metadata.
	for _, ev := range events.Events {
		if ev.Type == "pairing_approved" && (ev.TunnelID != id || ev.ClientID != clientID || ev.ClientName != "pairing-test" || ev.IP == "") {
			t.Errorf("pairing_approved event = %+v", ev)
		}
		if ev.Type == "admin_ban" && ev.Message != "target=198.51.100.0/24 reason=audit" {
			t.Errorf("admin_ban event = %+v", ev)
		}
	}

	// Limit parameter trims the list.
	_, limited := adminRequest(t, client, ts.URL, http.MethodGet, "/admin/api/events?limit=2", adminTestToken, nil, nil)
	var limitedEvents adminEventList
	decodeAdminJSON(t, limited, &limitedEvents)
	if len(limitedEvents.Events) != 2 {
		t.Fatalf("events?limit=2 returned %d", len(limitedEvents.Events))
	}

	// Counters reflect the activity.
	_, overviewBody := adminRequest(t, client, ts.URL, http.MethodGet, "/admin/api/overview", adminTestToken, nil, nil)
	var overview adminOverview
	decodeAdminJSON(t, overviewBody, &overview)
	for key, min := range map[string]int64{
		"tunnel_connect":          1,
		"clients_registered":      1,
		"authorize_get":           2,
		"authorize_code_rejected": 1,
		"authorize_approved":      1,
		"token_issued":            1,
		"token_refreshed":         1,
	} {
		if overview.Counters[key] < min {
			t.Errorf("counter %s = %d, want >= %d", key, overview.Counters[key], min)
		}
	}
}

// TestRelayAdminStatePersistsAcrossRestart verifies bans and audit events are
// written to admin-state.json next to the OAuth state file and reloaded on
// restart.
func TestRelayAdminStatePersistsAcrossRestart(t *testing.T) {
	proxies, err := ParseTrustedProxies("127.0.0.1/32")
	if err != nil {
		t.Fatalf("parse proxies: %v", err)
	}
	dir := t.TempDir()
	stateFile := filepath.Join(dir, "oauth-state.json")
	cfg := RelayConfig{
		PublicHost:     "mcp.test",
		PublicScheme:   "https",
		StateFile:      stateFile,
		AdminToken:     adminTestToken,
		TrustedProxies: proxies,
	}
	relay1, ts1 := newTestRelay(t, cfg)
	client := testClient()
	clientID, _ := pairingRegisterClient(t, client, ts1.URL)
	resp, body := adminRequest(t, client, ts1.URL, http.MethodPost, "/admin/api/bans", adminTestToken, map[string]string{"target": "198.51.100.0/24", "reason": "persisted"}, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("ban: status=%d body=%s", resp.StatusCode, body)
	}
	_ = relay1.Close()
	ts1.Close()

	if _, err := os.Stat(filepath.Join(dir, "admin-state.json")); err != nil {
		t.Fatalf("admin-state.json not written next to the oauth state file: %v", err)
	}

	_, ts2 := newTestRelay(t, cfg)
	client2 := testClient()

	_, body = adminRequest(t, client2, ts2.URL, http.MethodGet, "/admin/api/bans", adminTestToken, nil, nil)
	var bans adminBanList
	decodeAdminJSON(t, body, &bans)
	if len(bans.Bans) != 1 || bans.Bans[0].Target != "198.51.100.0/24" || bans.Bans[0].Reason != "persisted" {
		t.Fatalf("bans after restart = %+v", bans.Bans)
	}
	_, body = adminRequest(t, client2, ts2.URL, http.MethodGet, "/admin/api/events", adminTestToken, nil, nil)
	var events adminEventList
	decodeAdminJSON(t, body, &events)
	foundBanEvent := false
	for _, ev := range events.Events {
		if ev.Type == "admin_ban" && strings.Contains(ev.Message, "198.51.100.0/24") {
			foundBanEvent = true
		}
	}
	if !foundBanEvent {
		t.Fatalf("admin_ban event did not survive restart: %+v", events.Events)
	}
	// The OAuth client state persists in the same directory as before.
	_, body = adminRequest(t, client2, ts2.URL, http.MethodGet, "/admin/api/clients", adminTestToken, nil, nil)
	var clients adminClientList
	decodeAdminJSON(t, body, &clients)
	if len(clients.Clients) != 1 || clients.Clients[0].ID != clientID {
		t.Fatalf("clients after restart = %+v", clients.Clients)
	}

	// The persisted ban is enforced: connect from inside the range is refused,
	// from outside it succeeds.
	const (
		id     = "persisttunnel"
		secret = "secret-persist-0123456789"
	)
	if _, resp, err := dialTunnelWithHeaders(t, ts2.URL, id, secret, "", map[string]string{
		"X-Session-Code":  SessionCodeFor(id, secret),
		"X-Forwarded-For": "198.51.100.5",
	}); err == nil || resp == nil || resp.StatusCode != http.StatusForbidden {
		t.Fatalf("connect under persisted ban: err=%v resp=%v, want 403", err, resp)
	}
	ws, _, err := dialTunnelWithHeaders(t, ts2.URL, id, secret, "", map[string]string{
		"X-Session-Code":  SessionCodeFor(id, secret),
		"X-Forwarded-For": "203.0.113.5",
	})
	if err != nil {
		t.Fatalf("connect outside persisted ban: %v", err)
	}
	if ready := readFrame(t, ws); ready.Type != frameReady {
		t.Fatalf("ready frame = %+v", ready)
	}
	// Close the connector and wait for the asynchronous tunnel_disconnected
	// audit write so nothing touches the temp dir during cleanup.
	_ = ws.CloseNow()
	waitAdminEventType(t, client2, ts2.URL, "tunnel_disconnected")
}

func waitAdminEventType(t *testing.T, client *http.Client, base, eventType string) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		_, body := adminRequest(t, client, base, http.MethodGet, "/admin/api/events?limit=50", adminTestToken, nil, nil)
		var events adminEventList
		decodeAdminJSON(t, body, &events)
		for _, ev := range events.Events {
			if ev.Type == eventType {
				return
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("event %q never appeared", eventType)
}

func TestNormalizeBanTarget(t *testing.T) {
	valid := []struct {
		in, canonical string
		bits          int
	}{
		{"203.0.113.7", "203.0.113.7", 32},
		{" 203.0.113.7 ", "203.0.113.7", 32},
		{"203.0.113.77/24", "203.0.113.0/24", 24},
		{"::ffff:203.0.113.7", "203.0.113.7", 32},
		{"::ffff:203.0.113.7/120", "203.0.113.0/24", 24},
		{"2001:db8::1", "2001:db8::1", 128},
		{"2001:db8::1/64", "2001:db8::/64", 64},
	}
	for _, tc := range valid {
		canonical, prefix, ok := normalizeBanTarget(tc.in)
		if !ok || canonical != tc.canonical || prefix.Bits() != tc.bits {
			t.Errorf("normalizeBanTarget(%q) = %q %v %v, want %q /%d", tc.in, canonical, prefix, ok, tc.canonical, tc.bits)
		}
	}
	for _, bad := range []string{"", "host.example.com", "999.0.0.1", "10.0.0.0/33", "1.2.3.4 5.6.7.8", "2001:db8::1/129", "::ffff:1.2.3.4/64"} {
		if canonical, _, ok := normalizeBanTarget(bad); ok {
			t.Errorf("normalizeBanTarget(%q) accepted as %q", bad, canonical)
		}
	}
}

func TestRelayAdminIsBannedMatching(t *testing.T) {
	a := newRelayAdmin(adminTestToken, "")
	if _, err := a.addBan("10.0.0.0/8", "range"); err != nil {
		t.Fatalf("addBan: %v", err)
	}
	if _, err := a.addBan("2001:db8::1", "v6"); err != nil {
		t.Fatalf("addBan v6: %v", err)
	}
	cases := map[string]bool{
		"10.0.0.1":        true,
		"10.255.255.255":  true,
		"::ffff:10.1.2.3": true,
		"11.0.0.1":        false,
		"2001:db8::1":     true,
		"2001:db8::2":     false,
		"not-an-ip":       false,
		"":                false,
	}
	for ip, want := range cases {
		if got := a.isBanned(ip); got != want {
			t.Errorf("isBanned(%q) = %v, want %v", ip, got, want)
		}
	}
	// A disabled admin never bans anything.
	disabled := newRelayAdmin("", "")
	if disabled.isBanned("10.0.0.1") {
		t.Error("disabled admin should never report IPs as banned")
	}
}

// TestRelayAdminBanFormGuard verifies that the dashboard's bot/abuse limit on
// the number of bans is enforced.
func TestRelayAdminBanLimit(t *testing.T) {
	a := newRelayAdmin(adminTestToken, "")
	for i := 0; i < adminMaxBans; i++ {
		target := "10." + strconv.Itoa(i/256) + "." + strconv.Itoa(i%256) + ".1"
		if _, err := a.addBan(target, ""); err != nil {
			t.Fatalf("ban %d (%s): %v", i, target, err)
		}
	}
	if _, err := a.addBan("192.0.2.1", ""); err == nil {
		t.Fatal("addBan beyond the limit succeeded")
	}
	// Re-banning an existing target is still allowed (updates the reason).
	if _, err := a.addBan("10.0.0.1", "updated"); err != nil {
		t.Fatalf("update existing ban: %v", err)
	}
}
