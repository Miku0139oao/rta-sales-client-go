package mcptunnel

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/coder/websocket"
)

func newAdminTestRelay(t *testing.T, stateFile string) *Relay {
	t.Helper()
	r := NewRelay(RelayConfig{PublicHost: "mcp.test", AdminToken: adminTestToken, StateFile: stateFile})
	t.Cleanup(func() { _ = r.Close() })
	return r
}

func TestConsentPageNeverAutoRefreshes(t *testing.T) {
	_, ts := newTestRelay(t, RelayConfig{PublicHost: "mcp.test", PublicScheme: "https"})
	client := testClient()
	clientID, redirectURI := pairingRegisterClient(t, client, ts.URL)
	requestID, page := pairingAuthorizePage(t, client, ts.URL, clientID, redirectURI)
	_, rejected := pairingApprove(t, client, ts.URL, requestID, "AAAA-AAAA")
	if !strings.Contains(rejected, "Incorrect pairing code") {
		t.Fatalf("unexpected rejection page: %s", rejected)
	}
	for name, body := range map[string]string{"GET": page, "POST": rejected} {
		if strings.Contains(strings.ToLower(body), "http-equiv") {
			t.Errorf("%s consent page auto-refreshes", name)
		}
	}
}

func TestRevokeMatchingCodesNeedsBothFilters(t *testing.T) {
	for _, tc := range []struct {
		client, tunnel string
		want           int
	}{{"A", "T1", 1}, {"A", "", 2}, {"", "T1", 2}} {
		o := newRelayOAuth("")
		exp := time.Now().Add(time.Hour)
		o.codes["a1"] = &relayCode{ClientID: "A", TunnelID: "T1", Expires: exp}
		o.codes["a2"] = &relayCode{ClientID: "A", TunnelID: "T2", Expires: exp}
		o.codes["b1"] = &relayCode{ClientID: "B", TunnelID: "T1", Expires: exp}
		if _, _, codes := o.revokeMatching(tc.client, tc.tunnel); codes != tc.want || len(o.codes) != 3-tc.want {
			t.Errorf("revoke(%q,%q) removed %d codes, %d left; want %d removed", tc.client, tc.tunnel, codes, len(o.codes), tc.want)
		}
	}
}

func TestRateLimitFloodDoesNotLockOutNewClients(t *testing.T) {
	r := newAdminTestRelay(t, "")
	for i := 0; i < maxAttemptBuckets+50; i++ {
		ip := fmt.Sprintf("10.%d.%d.%d", i>>16, i>>8&255, i&255)
		if !r.allowOAuth(ip) {
			t.Fatalf("new address %d refused", i)
		}
	}
	if n := len(r.attempts["oauth"]); n > maxAttemptBuckets {
		t.Fatalf("bucket map grew to %d", n)
	}
	if !r.allowConnect("203.0.113.1") {
		t.Fatal("OAuth flood affected connector limits")
	}
	// Rotating addresses inside one IPv6 /64 shares a single budget.
	allowed := 0
	for i := 0; i < 40; i++ {
		if r.allowConnect(fmt.Sprintf("2001:db8:1:2::%x", i+1)) {
			allowed++
		}
	}
	if allowed > 21 {
		t.Fatalf("one /64 got %d connects, want about 20", allowed)
	}
	if !r.allowConnect("2001:db8:1:3::1") {
		t.Fatal("a different /64 was limited")
	}
}

func TestPublicFloodCannotEraseAdminEvents(t *testing.T) {
	stateFile := filepath.Join(t.TempDir(), "oauth-state.json")
	r := newAdminTestRelay(t, stateFile)
	r.adminEvent(relayEvent{Type: "admin_ban", Message: "keep-me"})
	r.adminEvent(relayEvent{Type: "pairing_approved", ClientID: "keep-me"})
	adminFile := adminStateFileFor(stateFile)
	before, err := os.ReadFile(adminFile)
	if err != nil {
		t.Fatalf("admin event was not written immediately: %v", err)
	}
	for i := 0; i < 2000; i++ {
		r.adminEvent(relayEvent{Type: "client_registered"})
	}
	if len(before) == 0 {
		t.Fatal("empty admin state")
	}
	check := func(r *Relay) {
		t.Helper()
		events := r.adminEventsSnapshot(200)
		found := map[string]bool{}
		for i, ev := range events {
			found[ev.Type] = true
			if i > 0 && ev.seq >= events[i-1].seq {
				t.Fatal("events are not newest first")
			}
		}
		if len(events) != 200 || !found["admin_ban"] || !found["pairing_approved"] {
			t.Fatalf("%d events, types %v", len(events), found)
		}
	}
	check(r)
	_ = r.Close()
	data, err := os.ReadFile(adminFile)
	if err != nil {
		t.Fatal(err)
	}
	var state relayAdminDiskState
	if err := json.Unmarshal(data, &state); err != nil || len(state.Events) != adminMaxPublicEvents+2 {
		t.Fatalf("persisted %d events, err=%v", len(state.Events), err)
	}
	check(newAdminTestRelay(t, stateFile))
}

func TestPublicEventsAreWrittenAfterDelay(t *testing.T) {
	stateFile := filepath.Join(t.TempDir(), "oauth-state.json")
	r := newAdminTestRelay(t, stateFile)
	r.adminEvent(relayEvent{Type: "client_registered"})
	if _, err := os.Stat(adminStateFileFor(stateFile)); err == nil {
		t.Fatal("public event was written synchronously")
	}
	waitCondition(t, adminSaveDelay+5*time.Second, "debounced admin state write", func() bool {
		_, err := os.Stat(adminStateFileFor(stateFile))
		return err == nil
	})
}

// hijackHook runs a callback while websocket.Accept is upgrading, which is
// exactly the window between handleConnect's first check and registration.
type hijackHook struct {
	http.ResponseWriter
	hook func()
}

func (h hijackHook) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	h.hook()
	return h.ResponseWriter.(http.Hijacker).Hijack()
}

func TestConnectRechecksBanAndDeletionAfterAccept(t *testing.T) {
	const id, secret = "racetunnel", "secret-race-0123456789"
	for name, hook := range map[string]func(*Relay){
		"ban": func(r *Relay) {
			ban, err := r.admin.addBan("127.0.0.1", "")
			if err != nil {
				t.Error(err)
			}
			_, prefix, _ := normalizeBanTarget(ban.Target)
			r.adminApplyBanToTunnels(prefix)
		},
		"delete": func(r *Relay) { r.adminDeleteTunnel(id, "deleted") },
	} {
		t.Run(name, func(t *testing.T) {
			r := newAdminTestRelay(t, "")
			handler := r.Handler()
			ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				handler.ServeHTTP(hijackHook{w, func() { hook(r) }}, req)
			}))
			defer ts.Close()
			ws, _, err := dialTunnelWithHeaders(t, ts.URL, id, secret, "", map[string]string{"X-Session-Code": SessionCodeFor(id, secret)})
			if err != nil {
				t.Fatalf("dial: %v", err)
			}
			defer ws.CloseNow()
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			if _, data, err := ws.Read(ctx); err == nil {
				t.Fatalf("connector received %s, want close", data)
			} else if websocket.CloseStatus(err) == -1 {
				t.Fatalf("connection was not closed by the relay: %v", err)
			}
			if stats := r.Stats(); stats.Tunnels != 0 || stats.Connected != 0 {
				t.Fatalf("stats = %+v, want none", stats)
			}
		})
	}
}

func TestAdminTokenIsNotHeldToAnonymousLimit(t *testing.T) {
	_, ts := newTestRelay(t, RelayConfig{PublicHost: "mcp.test", PublicScheme: "https", AdminToken: adminTestToken})
	client := testClient()
	for i := 0; i < 300; i++ {
		resp, _ := adminRequest(t, client, ts.URL, http.MethodGet, "/admin/api/bans", adminTestToken, nil, nil)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("authorized request %d status=%d", i+1, resp.StatusCode)
		}
	}
	limited := false
	for i := 0; i < 200 && !limited; i++ {
		resp, _ := adminRequest(t, client, ts.URL, http.MethodGet, "/admin", "", nil, nil)
		limited = resp.StatusCode == http.StatusTooManyRequests
	}
	if !limited {
		t.Fatal("anonymous admin requests are not limited")
	}
}

func TestDeletedClientIsNotReadopted(t *testing.T) {
	stateFile := filepath.Join(t.TempDir(), "oauth-state.json")
	r := newAdminTestRelay(t, stateFile)
	const id, redirect = "rta_relay_deleted", "https://client.example/callback"
	if r.adoptAuthorizeClient(id, redirect) == nil {
		t.Fatal("unknown client should be adopted")
	}
	r.oauth.deleteClient(id)
	if r.adoptAuthorizeClient(id, redirect) != nil {
		t.Fatal("deleted client was re-adopted")
	}
	_ = r.Close()
	if newAdminTestRelay(t, stateFile).adoptAuthorizeClient(id, redirect) != nil {
		t.Fatal("deleted client was re-adopted after restart")
	}
}

func TestBanReasonTruncatesByCharacter(t *testing.T) {
	r := newAdminTestRelay(t, "")
	for length, want := range map[int]int{100: 100, 200: 200, 250: 200} {
		ban, err := r.admin.addBan("203.0.113.7", strings.Repeat("濫", length))
		if err != nil {
			t.Fatal(err)
		}
		if got := utf8.RuneCountInString(ban.Reason); got != want || !utf8.ValidString(ban.Reason) {
			t.Errorf("%d characters kept %d (valid=%t), want %d", length, got, utf8.ValidString(ban.Reason), want)
		}
	}
}
