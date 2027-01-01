package mcptunnel

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"
)

const testSecret = "secret-0123456789abcdef"

func newTestRelay(t *testing.T, cfg RelayConfig) (*Relay, *httptest.Server) {
	t.Helper()
	relay := NewRelay(cfg)
	ts := httptest.NewServer(relay.Handler())
	t.Cleanup(func() {
		_ = relay.Close()
		ts.Close()
	})
	return relay, ts
}

// startConnector runs mcptunnel.Run against relayURL and returns a channel
// that receives each public origin reported by the relay's ready frame.
func startConnector(t *testing.T, cfg ClientConfig) <-chan string {
	t.Helper()
	ready := make(chan string, 8)
	callback := cfg.OnReady
	cfg.OnReady = func(origin string) {
		select {
		case ready <- origin:
		default:
		}
		if callback != nil {
			callback(origin)
		}
	}
	if cfg.Logger == nil {
		cfg.Logger = log.New(io.Discard, "", 0)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- Run(ctx, cfg)
	}()
	t.Cleanup(func() {
		cancel()
		select {
		case err := <-done:
			if err != nil && err != context.Canceled {
				t.Errorf("connector stopped with %v", err)
			}
		case <-time.After(10 * time.Second):
			t.Errorf("connector did not stop after context cancel")
		}
	})
	return ready
}

func waitReady(t *testing.T, ready <-chan string) string {
	t.Helper()
	select {
	case origin := <-ready:
		return origin
	case <-time.After(10 * time.Second):
		t.Fatal("timed out waiting for tunnel ready")
		return ""
	}
}

func testClient() *http.Client {
	return &http.Client{
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

func doPublic(t *testing.T, client *http.Client, base, host, method, path string, body []byte, headers map[string]string) (*http.Response, []byte) {
	t.Helper()
	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}
	req, err := http.NewRequest(method, base+path, reader)
	if err != nil {
		t.Fatalf("build request: %v", err)
	}
	req.Host = host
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
		t.Fatalf("read response body: %v", err)
	}
	return resp, data
}

func wsURLFor(base, path string) string {
	switch {
	case strings.HasPrefix(base, "https://"):
		return "wss://" + strings.TrimPrefix(base, "https://") + path
	case strings.HasPrefix(base, "http://"):
		return "ws://" + strings.TrimPrefix(base, "http://") + path
	default:
		return base + path
	}
}

func dialTunnel(t *testing.T, base, id, secret, connectKey string, client *http.Client) (*websocket.Conn, *http.Response, error) {
	t.Helper()
	header := http.Header{}
	if secret != "" {
		header.Set("Authorization", "Bearer "+secret)
	}
	if connectKey != "" {
		header.Set("X-Relay-Key", connectKey)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	ws, resp, err := websocket.Dial(ctx, wsURLFor(base, "/api/tunnels/"+url.PathEscape(id)+"/connect"), &websocket.DialOptions{HTTPHeader: header, HTTPClient: client})
	if ws != nil {
		t.Cleanup(func() { _ = ws.CloseNow() })
		ws.SetReadLimit(MaxMessageBytes)
	}
	return ws, resp, err
}

func readFrame(t *testing.T, ws *websocket.Conn) frame {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	typ, data, err := ws.Read(ctx)
	if err != nil {
		t.Fatalf("read frame: %v", err)
	}
	if typ != websocket.MessageText {
		t.Fatalf("frame type = %v, want text", typ)
	}
	var f frame
	if err := json.Unmarshal(data, &f); err != nil {
		t.Fatalf("decode frame: %v", err)
	}
	return f
}

func waitCondition(t *testing.T, timeout time.Duration, what string, check func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for !check() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestTunnelForwardsRequestsWithPublicOrigin(t *testing.T) {
	trusted, err := ParseTrustedProxies("127.0.0.0/8")
	if err != nil {
		t.Fatal(err)
	}
	_, ts := newTestRelay(t, RelayConfig{
		TunnelDomain:   "mcp.test",
		PublicScheme:   "https",
		TrustedProxies: trusted,
	})

	type upstreamSeen struct {
		method, uri, host, proto, xff, realIP, session, contentType, body, hop string
	}
	seen := make(chan upstreamSeen, 1)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		seen <- upstreamSeen{
			method:      r.Method,
			uri:         r.URL.RequestURI(),
			host:        r.Host,
			proto:       r.Header.Get("X-Forwarded-Proto"),
			xff:         r.Header.Get("X-Forwarded-For"),
			realIP:      r.Header.Get("X-Real-IP"),
			session:     r.Header.Get("Mcp-Session-Id"),
			contentType: r.Header.Get("Content-Type"),
			body:        string(body),
			hop:         r.Header.Get("X-Secret-Hop"),
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Mcp-Session-Id", "sess-1")
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(map[string]string{
			"origin": "https://" + r.Host,
			"uri":    r.URL.RequestURI(),
		})
	}))
	defer upstream.Close()

	ready := startConnector(t, ClientConfig{
		RelayURL: ts.URL,
		TunnelID: "abc",
		Secret:   testSecret,
		Upstream: upstream.URL,
	})
	if origin := waitReady(t, ready); origin != "https://abc.mcp.test" {
		t.Fatalf("public origin = %q, want https://abc.mcp.test", origin)
	}

	payload := []byte(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)
	resp, data := doPublic(t, testClient(), ts.URL, "abc.mcp.test", http.MethodPost, "/mcp?tool=list", payload, map[string]string{
		"Content-Type":     "application/json",
		"Mcp-Session-Id":   "client-session",
		"Connection":       "X-Secret-Hop",
		"X-Secret-Hop":     "must-not-forward",
		"CF-Connecting-IP": "203.0.113.7",
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("status = %d, body = %s", resp.StatusCode, data)
	}
	if got := resp.Header.Get("Mcp-Session-Id"); got != "sess-1" {
		t.Errorf("Mcp-Session-Id = %q, want sess-1", got)
	}
	if got := resp.Header.Get("Strict-Transport-Security"); !strings.Contains(got, "max-age=31536000") {
		t.Errorf("Strict-Transport-Security = %q, want max-age=31536000", got)
	}
	var echoed map[string]string
	if err := json.Unmarshal(data, &echoed); err != nil {
		t.Fatalf("decode upstream response %q: %v", data, err)
	}
	if echoed["origin"] != "https://abc.mcp.test" {
		t.Errorf("upstream-derived OAuth origin = %q, want https://abc.mcp.test", echoed["origin"])
	}
	if echoed["uri"] != "/mcp?tool=list" {
		t.Errorf("upstream uri = %q, want /mcp?tool=list", echoed["uri"])
	}

	got := <-seen
	if got.method != http.MethodPost {
		t.Errorf("method = %q", got.method)
	}
	if got.uri != "/mcp?tool=list" {
		t.Errorf("uri = %q", got.uri)
	}
	if got.host != "abc.mcp.test" {
		t.Errorf("Host = %q, want abc.mcp.test", got.host)
	}
	if got.proto != "https" {
		t.Errorf("X-Forwarded-Proto = %q, want https", got.proto)
	}
	if got.xff != "203.0.113.7" || got.realIP != "203.0.113.7" {
		t.Errorf("client ip headers = %q / %q, want 203.0.113.7", got.xff, got.realIP)
	}
	if got.session != "client-session" {
		t.Errorf("Mcp-Session-Id = %q, want client-session", got.session)
	}
	if got.contentType != "application/json" {
		t.Errorf("Content-Type = %q", got.contentType)
	}
	if got.body != string(payload) {
		t.Errorf("body = %q, want %q", got.body, payload)
	}
	if got.hop != "" {
		t.Errorf("connection-listed header leaked upstream: %q", got.hop)
	}
}

func TestTunnelIgnoresForwardingHeadersFromUntrustedPeers(t *testing.T) {
	_, ts := newTestRelay(t, RelayConfig{TunnelDomain: "mcp.test", PublicScheme: "https"})
	seen := make(chan map[string]string, 1)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen <- map[string]string{
			"proto": r.Header.Get("X-Forwarded-Proto"),
			"xff":   r.Header.Get("X-Forwarded-For"),
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer upstream.Close()

	ready := startConnector(t, ClientConfig{RelayURL: ts.URL, TunnelID: "abc", Secret: testSecret, Upstream: upstream.URL})
	waitReady(t, ready)

	resp, _ := doPublic(t, testClient(), ts.URL, "abc.mcp.test", http.MethodGet, "/mcp", nil, map[string]string{
		"X-Forwarded-Proto": "http",
		"X-Forwarded-For":   "203.0.113.9",
		"CF-Connecting-IP":  "203.0.113.9",
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d", resp.StatusCode)
	}
	got := <-seen
	if got["proto"] != "https" {
		t.Errorf("X-Forwarded-Proto = %q, want https (fallback)", got["proto"])
	}
	if got["xff"] == "203.0.113.9" {
		t.Errorf("untrusted X-Forwarded-For was honored: %q", got["xff"])
	}
}

func TestTunnelStreamsResponseChunks(t *testing.T) {
	_, ts := newTestRelay(t, RelayConfig{TunnelDomain: "mcp.test", PublicScheme: "https"})
	release := make(chan struct{})
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		flusher, ok := w.(http.Flusher)
		if !ok {
			t.Error("upstream lacks flusher")
			return
		}
		_, _ = io.WriteString(w, "data: one\n\n")
		flusher.Flush()
		select {
		case <-release:
		case <-r.Context().Done():
			return
		}
		_, _ = io.WriteString(w, "data: two\n\n")
		flusher.Flush()
	}))
	defer upstream.Close()
	t.Cleanup(func() {
		select {
		case <-release:
		default:
			close(release)
		}
	})

	ready := startConnector(t, ClientConfig{RelayURL: ts.URL, TunnelID: "abc", Secret: testSecret, Upstream: upstream.URL})
	waitReady(t, ready)

	req, err := http.NewRequest(http.MethodGet, ts.URL+"/mcp", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Host = "abc.mcp.test"
	req.Header.Set("Accept", "text/event-stream")
	resp, err := testClient().Do(req)
	if err != nil {
		t.Fatalf("public request: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d", resp.StatusCode)
	}
	if got := resp.Header.Get("Content-Type"); got != "text/event-stream" {
		t.Errorf("Content-Type = %q", got)
	}

	reader := bufio.NewReader(resp.Body)
	first := make(chan string, 1)
	go func() {
		line, readErr := reader.ReadString('\n')
		if readErr != nil {
			first <- "error: " + readErr.Error()
			return
		}
		first <- line
	}()
	select {
	case line := <-first:
		if line != "data: one\n" {
			t.Fatalf("first streamed line = %q, want %q", line, "data: one\n")
		}
	case <-time.After(10 * time.Second):
		t.Fatal("first streamed chunk was buffered instead of flushed")
	}

	close(release)
	rest, err := io.ReadAll(reader)
	if err != nil {
		t.Fatalf("read remaining stream: %v", err)
	}
	if got := string(rest); got != "\ndata: two\n\n" {
		t.Errorf("remaining stream = %q, want %q", got, "\ndata: two\n\n")
	}
}

func TestTunnelCancelPropagatesToUpstream(t *testing.T) {
	_, ts := newTestRelay(t, RelayConfig{TunnelDomain: "mcp.test", PublicScheme: "https"})
	started := make(chan struct{})
	canceled := make(chan struct{})
	var startOnce, cancelOnce sync.Once
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body) // drain so net/http watches the connection for close
		startOnce.Do(func() { close(started) })
		<-r.Context().Done()
		cancelOnce.Do(func() { close(canceled) })
	}))
	defer upstream.Close()

	ready := startConnector(t, ClientConfig{RelayURL: ts.URL, TunnelID: "abc", Secret: testSecret, Upstream: upstream.URL})
	waitReady(t, ready)

	client := &http.Client{Transport: &http.Transport{DisableKeepAlives: true}}
	ctx, cancel := context.WithCancel(context.Background())
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, ts.URL+"/mcp", strings.NewReader(`{"id":1}`))
	if err != nil {
		t.Fatal(err)
	}
	req.Host = "abc.mcp.test"
	done := make(chan struct{})
	go func() {
		defer close(done)
		resp, err := client.Do(req)
		if err == nil {
			_, _ = io.Copy(io.Discard, resp.Body)
			resp.Body.Close()
		}
	}()

	select {
	case <-started:
	case <-time.After(10 * time.Second):
		t.Fatal("upstream never received the request")
	}
	cancel()
	select {
	case <-canceled:
	case <-time.After(10 * time.Second):
		t.Fatal("upstream request was not canceled after the public client disconnected")
	}
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("public request did not return after cancel")
	}
}

func TestConnectAuthentication(t *testing.T) {
	_, ts := newTestRelay(t, RelayConfig{TunnelDomain: "mcp.test", PublicScheme: "https"})

	// Missing bearer secret.
	ws, resp, err := dialTunnel(t, ts.URL, "abc", "", "", nil)
	if err == nil || ws != nil {
		t.Fatal("dial without secret unexpectedly succeeded")
	}
	if resp == nil || resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("missing secret status = %v, want 401", resp)
	}
	if !strings.Contains(resp.Header.Get("WWW-Authenticate"), "Bearer") {
		t.Errorf("WWW-Authenticate = %q", resp.Header.Get("WWW-Authenticate"))
	}

	// Invalid tunnel id.
	req, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/tunnels/BAD_ID/connect", nil)
	req.Header.Set("Authorization", "Bearer "+testSecret)
	badResp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	badBody, _ := io.ReadAll(badResp.Body)
	badResp.Body.Close()
	if badResp.StatusCode != http.StatusBadRequest {
		t.Fatalf("invalid id status = %d, body = %s", badResp.StatusCode, badBody)
	}

	// Register a tunnel with the right secret, then reject a different one.
	first, _, err := dialTunnel(t, ts.URL, "abc", testSecret, "", nil)
	if err != nil {
		t.Fatalf("dial with valid secret: %v", err)
	}
	if f := readFrame(t, first); f.Type != frameReady || f.TunnelID != "abc" || f.PublicURL != "https://abc.mcp.test" {
		t.Fatalf("ready frame = %+v", f)
	}
	first.Close(websocket.StatusNormalClosure, "")

	_, wrongResp, err := dialTunnel(t, ts.URL, "abc", "another-secret-0123456789", "", nil)
	if err == nil {
		t.Fatal("dial with wrong secret unexpectedly succeeded")
	}
	if wrongResp == nil || wrongResp.StatusCode != http.StatusForbidden {
		t.Fatalf("wrong secret status = %v, want 403", wrongResp)
	}
}

func TestConnectKeyIsEnforced(t *testing.T) {
	const connectKey = "relay-shared-key-123456"
	_, ts := newTestRelay(t, RelayConfig{TunnelDomain: "mcp.test", PublicScheme: "https", ConnectKey: connectKey})

	if _, resp, err := dialTunnel(t, ts.URL, "abc", testSecret, "", nil); err == nil || resp == nil || resp.StatusCode != http.StatusForbidden {
		t.Fatalf("dial without connect key: err=%v resp=%v, want 403", err, resp)
	}
	if _, resp, err := dialTunnel(t, ts.URL, "abc", testSecret, "wrong-key-000000000000", nil); err == nil || resp == nil || resp.StatusCode != http.StatusForbidden {
		t.Fatalf("dial with wrong connect key: err=%v resp=%v, want 403", err, resp)
	}
	ws, _, err := dialTunnel(t, ts.URL, "abc", testSecret, connectKey, nil)
	if err != nil {
		t.Fatalf("dial with connect key: %v", err)
	}
	if f := readFrame(t, ws); f.Type != frameReady {
		t.Fatalf("ready frame = %+v", f)
	}
}

func TestTunnelOfflineAndUnknownHosts(t *testing.T) {
	relay, ts := newTestRelay(t, RelayConfig{TunnelDomain: "mcp.test", PublicScheme: "https"})

	client := testClient()
	resp, body := doPublic(t, client, ts.URL, "nope.mcp.test", http.MethodPost, "/mcp", []byte("{}"), nil)
	if resp.StatusCode != http.StatusNotFound || !strings.Contains(string(body), "tunnel_not_found") {
		t.Fatalf("unknown host: status=%d body=%s", resp.StatusCode, body)
	}
	resp, body = doPublic(t, client, ts.URL, "abc.mcp.test", http.MethodPost, "/mcp", []byte("{}"), nil)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("unregistered tunnel host: status=%d body=%s", resp.StatusCode, body)
	}

	ws, _, err := dialTunnel(t, ts.URL, "abc", testSecret, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if f := readFrame(t, ws); f.Type != frameReady {
		t.Fatalf("ready frame = %+v", f)
	}
	_ = ws.Close(websocket.StatusNormalClosure, "")
	waitCondition(t, 5*time.Second, "tunnel to disconnect", func() bool {
		return relay.Stats().Connected == 0
	})

	resp, body = doPublic(t, client, ts.URL, "abc.mcp.test", http.MethodPost, "/mcp", []byte("{}"), nil)
	if resp.StatusCode != http.StatusBadGateway || !strings.Contains(string(body), "tunnel_offline") {
		t.Fatalf("offline tunnel: status=%d body=%s", resp.StatusCode, body)
	}
}

func TestHealthEndpoint(t *testing.T) {
	relay, ts := newTestRelay(t, RelayConfig{TunnelDomain: "mcp.test"})
	resp, body := doPublic(t, testClient(), ts.URL, "relay.example.com", http.MethodGet, "/api/health", nil, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d body=%s", resp.StatusCode, body)
	}
	var health struct {
		OK        bool `json:"ok"`
		Tunnels   int  `json:"tunnels"`
		Connected int  `json:"connected"`
	}
	if err := json.Unmarshal(body, &health); err != nil {
		t.Fatalf("decode health %q: %v", body, err)
	}
	if !health.OK || health.Tunnels != 0 || health.Connected != 0 {
		t.Fatalf("health = %+v", health)
	}
	_ = relay
}

func TestReconnectReplacesOldConnection(t *testing.T) {
	relay, ts := newTestRelay(t, RelayConfig{TunnelDomain: "mcp.test", PublicScheme: "https"})
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "from-upstream")
	}))
	defer upstream.Close()

	old, _, err := dialTunnel(t, ts.URL, "abc", testSecret, "", nil)
	if err != nil {
		t.Fatalf("first raw dial: %v", err)
	}
	if f := readFrame(t, old); f.Type != frameReady {
		t.Fatalf("ready frame = %+v", f)
	}

	ready := startConnector(t, ClientConfig{RelayURL: ts.URL, TunnelID: "abc", Secret: testSecret, Upstream: upstream.URL})
	waitReady(t, ready)

	readCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_, _, err = old.Read(readCtx)
	if err == nil {
		t.Fatal("old connection stayed open after reconnect")
	}
	if status := websocket.CloseStatus(err); status != websocket.StatusPolicyViolation {
		t.Errorf("old connection close status = %v, want %v (%v)", status, websocket.StatusPolicyViolation, err)
	}

	resp, body := doPublic(t, testClient(), ts.URL, "abc.mcp.test", http.MethodGet, "/mcp", nil, nil)
	if resp.StatusCode != http.StatusOK || string(body) != "from-upstream" {
		t.Fatalf("request after reconnect: status=%d body=%q", resp.StatusCode, body)
	}
	stats := relay.Stats()
	if stats.Tunnels != 1 || stats.Connected != 1 {
		t.Fatalf("stats = %+v, want 1 tunnel, 1 connected", stats)
	}
}

func TestRequestBodyLimit(t *testing.T) {
	_, ts := newTestRelay(t, RelayConfig{TunnelDomain: "mcp.test", PublicScheme: "https"})
	var hits atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer upstream.Close()

	ready := startConnector(t, ClientConfig{RelayURL: ts.URL, TunnelID: "abc", Secret: testSecret, Upstream: upstream.URL})
	waitReady(t, ready)

	oversized := bytes.Repeat([]byte("a"), MaxRequestBodyBytes+1)
	resp, body := doPublic(t, testClient(), ts.URL, "abc.mcp.test", http.MethodPost, "/mcp", oversized, nil)
	if resp.StatusCode != http.StatusRequestEntityTooLarge || !strings.Contains(string(body), "request_too_large") {
		t.Fatalf("oversized body: status=%d body=%s", resp.StatusCode, body)
	}
	if hits.Load() != 0 {
		t.Fatalf("upstream received %d requests for an oversized body", hits.Load())
	}
}

func TestTunnelInflightLimit(t *testing.T) {
	_, ts := newTestRelay(t, RelayConfig{TunnelDomain: "mcp.test", PublicScheme: "https", MaxInflight: 1})
	started := make(chan struct{})
	release := make(chan struct{})
	var startOnce sync.Once
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		startOnce.Do(func() { close(started) })
		<-release
		_, _ = io.WriteString(w, "ok")
	}))
	defer upstream.Close()
	t.Cleanup(func() {
		select {
		case <-release:
		default:
			close(release)
		}
	})

	ready := startConnector(t, ClientConfig{RelayURL: ts.URL, TunnelID: "abc", Secret: testSecret, Upstream: upstream.URL})
	waitReady(t, ready)

	client := testClient()
	firstDone := make(chan int, 1)
	// Start the first request in a goroutine and wait until upstream is busy.
	go func() {
		req, _ := http.NewRequest(http.MethodGet, ts.URL+"/mcp", nil)
		req.Host = "abc.mcp.test"
		resp, err := client.Do(req)
		if err != nil {
			firstDone <- -1
			return
		}
		_, _ = io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
		firstDone <- resp.StatusCode
	}()
	select {
	case <-started:
	case <-time.After(10 * time.Second):
		t.Fatal("first request never reached upstream")
	}

	resp, body := doPublic(t, testClient(), ts.URL, "abc.mcp.test", http.MethodGet, "/mcp", nil, nil)
	if resp.StatusCode != http.StatusServiceUnavailable || !strings.Contains(string(body), "tunnel_busy") {
		t.Fatalf("second concurrent request: status=%d body=%s", resp.StatusCode, body)
	}

	close(release)
	if status := <-firstDone; status != http.StatusOK {
		t.Fatalf("first request status = %d, want 200", status)
	}
}

func TestTLSEndToEndWSS(t *testing.T) {
	relay := NewRelay(RelayConfig{TunnelDomain: "mcp.test", PublicScheme: "http"})
	ts := httptest.NewUnstartedServer(relay.Handler())
	ts.StartTLS()
	t.Cleanup(func() {
		_ = relay.Close()
		ts.Close()
	})

	seen := make(chan string, 1)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen <- r.Header.Get("X-Forwarded-Proto")
		_, _ = io.WriteString(w, "secure-ok")
	}))
	defer upstream.Close()

	ready := startConnector(t, ClientConfig{
		RelayURL:   ts.URL,
		TunnelID:   "abc",
		Secret:     testSecret,
		Upstream:   upstream.URL,
		HTTPClient: ts.Client(),
	})
	// PublicScheme stays "http" on purpose: the upstream must still see
	// X-Forwarded-Proto=https because the public request arrived over TLS.
	if origin := waitReady(t, ready); origin != "http://abc.mcp.test" {
		t.Fatalf("public origin = %q", origin)
	}

	resp, body := doPublic(t, ts.Client(), ts.URL, "abc.mcp.test", http.MethodPost, "/mcp", []byte(`{"ping":1}`), nil)
	if resp.StatusCode != http.StatusOK || string(body) != "secure-ok" {
		t.Fatalf("TLS request: status=%d body=%q", resp.StatusCode, body)
	}
	if proto := <-seen; proto != "https" {
		t.Errorf("X-Forwarded-Proto = %q, want https (detected from TLS listener)", proto)
	}
	if resp.TLS == nil {
		t.Error("public response did not arrive over TLS")
	}
}

func TestConnectorReportsDisconnectAndRetries(t *testing.T) {
	relay, ts := newTestRelay(t, RelayConfig{TunnelDomain: "mcp.test", PublicScheme: "https"})
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer upstream.Close()

	disconnected := make(chan error, 4)
	ready := startConnector(t, ClientConfig{
		RelayURL: ts.URL,
		TunnelID: "abc",
		Secret:   testSecret,
		Upstream: upstream.URL,
		OnDisconnect: func(err error) {
			select {
			case disconnected <- err:
			default:
			}
		},
	})
	waitReady(t, ready)

	_ = relay.Close()
	select {
	case <-disconnected:
	case <-time.After(10 * time.Second):
		t.Fatal("connector did not observe relay shutdown")
	}
}

func dialTunnelWithHeaders(t *testing.T, base, id, secret, connectKey string, extra map[string]string) (*websocket.Conn, *http.Response, error) {
	t.Helper()
	header := http.Header{}
	if secret != "" {
		header.Set("Authorization", "Bearer "+secret)
	}
	if connectKey != "" {
		header.Set("X-Relay-Key", connectKey)
	}
	for key, value := range extra {
		header.Set(key, value)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	ws, resp, err := websocket.Dial(ctx, wsURLFor(base, "/api/tunnels/"+url.PathEscape(id)+"/connect"), &websocket.DialOptions{HTTPHeader: header})
	if ws != nil {
		t.Cleanup(func() { _ = ws.CloseNow() })
		ws.SetReadLimit(MaxMessageBytes)
	}
	return ws, resp, err
}

func TestSharedRelayConnectRequiresSessionCode(t *testing.T) {
	_, ts := newTestRelay(t, RelayConfig{PublicHost: "mcp.test", PublicScheme: "https"})

	if _, resp, err := dialTunnel(t, ts.URL, "abc", testSecret, "", nil); err == nil || resp == nil || resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("dial without session code: err=%v resp=%v, want 400", err, resp)
	}
	if _, resp, err := dialTunnelWithHeaders(t, ts.URL, "abc", testSecret, "", map[string]string{"X-Session-Code": "nope"}); err == nil || resp == nil || resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("dial with invalid session code: err=%v resp=%v, want 400", err, resp)
	}
	ws, _, err := dialTunnelWithHeaders(t, ts.URL, "abc", testSecret, "", map[string]string{
		"X-Session-Code": SessionCodeFor("abc", testSecret),
		"X-Session-Name": "Test Laptop",
	})
	if err != nil {
		t.Fatalf("dial with valid session code: %v", err)
	}
	ready := readFrame(t, ws)
	if ready.Type != frameReady || ready.PublicURL != "https://mcp.test" {
		t.Fatalf("ready frame = %+v, want public base https://mcp.test", ready)
	}
}

func TestSharedRelayOAuthFlow(t *testing.T) {
	_, ts := newTestRelay(t, RelayConfig{PublicHost: "mcp.test", PublicScheme: "https"})

	type upstreamSeen struct {
		path, host, proto, prefix, auth, sessionHeader, body string
	}
	seen := make(chan upstreamSeen, 8)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		seen <- upstreamSeen{
			path:          r.URL.Path,
			host:          r.Host,
			proto:         r.Header.Get("X-Forwarded-Proto"),
			prefix:        r.Header.Get("X-Forwarded-Prefix"),
			auth:          r.Header.Get("Authorization"),
			sessionHeader: r.Header.Get("X-Rta-Relay-Session"),
			body:          string(body),
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"ok":true}`)
	}))
	defer upstream.Close()

	const localToken = "local-mcp-token-0123456789"
	ready := startConnector(t, ClientConfig{
		RelayURL:      ts.URL,
		TunnelID:      "abc",
		Secret:        testSecret,
		SessionName:   "Test Laptop",
		Upstream:      upstream.URL,
		UpstreamToken: localToken,
	})
	if origin := waitReady(t, ready); origin != "https://mcp.test" {
		t.Fatalf("public base = %q, want https://mcp.test", origin)
	}

	client := testClient()
	// 1. Unauthenticated shared /mcp advertises the relay's metadata.
	resp, body := doPublic(t, client, ts.URL, "mcp.test", http.MethodPost, "/mcp", []byte(`{"jsonrpc":"2.0"}`), map[string]string{"Content-Type": "application/json"})
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("unauthenticated /mcp status=%d body=%s", resp.StatusCode, body)
	}
	if got := resp.Header.Get("WWW-Authenticate"); !strings.Contains(got, `resource_metadata="https://mcp.test/.well-known/oauth-protected-resource/mcp"`) {
		t.Fatalf("WWW-Authenticate = %q", got)
	}

	// 2. Discovery metadata for the shared endpoint.
	resp, body = doPublic(t, client, ts.URL, "mcp.test", http.MethodGet, "/.well-known/oauth-protected-resource/mcp", nil, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("protected resource metadata status=%d body=%s", resp.StatusCode, body)
	}
	var prm map[string]any
	if err := json.Unmarshal(body, &prm); err != nil {
		t.Fatalf("decode protected resource metadata: %v", err)
	}
	if prm["resource"] != "https://mcp.test/mcp" {
		t.Errorf("resource = %v, want https://mcp.test/mcp", prm["resource"])
	}
	if servers, _ := prm["authorization_servers"].([]any); len(servers) != 1 || servers[0] != "https://mcp.test" {
		t.Errorf("authorization_servers = %v", prm["authorization_servers"])
	}
	resp, body = doPublic(t, client, ts.URL, "mcp.test", http.MethodGet, "/.well-known/oauth-authorization-server", nil, nil)
	var asm map[string]any
	if err := json.Unmarshal(body, &asm); err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("auth server metadata status=%d body=%s", resp.StatusCode, body)
	}
	if asm["issuer"] != "https://mcp.test" || asm["authorization_endpoint"] != "https://mcp.test/authorize" || asm["token_endpoint"] != "https://mcp.test/token" || asm["registration_endpoint"] != "https://mcp.test/register" {
		t.Errorf("auth server metadata = %v", asm)
	}

	// 3. Dynamic client registration.
	redirectURI := "http://127.0.0.1:8765/callback"
	registerBody := `{"client_name":"flow-test","redirect_uris":["` + redirectURI + `"],"token_endpoint_auth_method":"none","grant_types":["authorization_code","refresh_token"],"response_types":["code"]}`
	resp, body = doPublic(t, client, ts.URL, "mcp.test", http.MethodPost, "/register", []byte(registerBody), map[string]string{"Content-Type": "application/json"})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("register status=%d body=%s", resp.StatusCode, body)
	}
	var registered struct {
		ClientID string `json:"client_id"`
	}
	if err := json.Unmarshal(body, &registered); err != nil || registered.ClientID == "" {
		t.Fatalf("register response %q: %v", body, err)
	}

	// 4. Login page shows only the pairing-code form: connected sessions (names
	// and ids) are never listed. The user enters the code shown on the computer.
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
	page := string(body)
	for _, want := range []string{`action="/authorize"`, `name="access_code"`, "目前有 1 個"} {
		if !strings.Contains(page, want) {
			t.Errorf("authorize page missing %q", want)
		}
	}
	for _, leak := range []string{"Test Laptop", `value="abc"`, `name="session_id"`, `name="remember"`} {
		if strings.Contains(page, leak) {
			t.Errorf("authorize page must not expose %q: %s", leak, page)
		}
	}
	match := regexp.MustCompile(`name="request_id" value="([^"]+)"`).FindStringSubmatch(page)
	if match == nil {
		t.Fatalf("authorize page missing request_id: %s", page)
	}
	requestID := match[1]
	approve := func(accessCode string) (*http.Response, string) {
		form := url.Values{"request_id": {requestID}, "decision": {"approve"}, "access_code": {accessCode}}
		resp, body := doPublic(t, client, ts.URL, "mcp.test", http.MethodPost, "/authorize", []byte(form.Encode()), map[string]string{"Content-Type": "application/x-www-form-urlencoded"})
		return resp, string(body)
	}

	// Codes that match no connected session are rejected; the consent stays usable.
	if resp, page := approve(SessionCodeFor("missing", testSecret)); resp.StatusCode != http.StatusBadRequest || !strings.Contains(page, "Incorrect pairing code") {
		t.Fatalf("unknown session code: status=%d page has error=%v", resp.StatusCode, strings.Contains(page, "Incorrect pairing code"))
	}
	if resp, page := approve("AAAA-AAAA"); resp.StatusCode != http.StatusBadRequest || !strings.Contains(page, "Incorrect pairing code") {
		t.Fatalf("wrong code: status=%d page=%s", resp.StatusCode, page)
	}

	// 5. Correct pairing code issues an authorization code bound to session abc.
	resp, approvePage := approve(strings.ToLower(strings.ReplaceAll(SessionCodeFor("abc", testSecret), "-", " ")))
	if resp.StatusCode != http.StatusFound {
		t.Fatalf("approve status=%d body=%s", resp.StatusCode, approvePage)
	}
	location, err := url.Parse(resp.Header.Get("Location"))
	if err != nil {
		t.Fatalf("authorize redirect: %v", err)
	}
	if location.Query().Get("state") != "shared-state" || location.Query().Get("code") == "" {
		t.Fatalf("authorize redirect = %s", location)
	}
	authCode := location.Query().Get("code")

	// 6. Token exchange.
	tokenForm := url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {authCode},
		"redirect_uri":  {redirectURI},
		"client_id":     {registered.ClientID},
		"code_verifier": {verifier},
		"resource":      {"https://mcp.test/mcp"},
	}
	resp, body = doPublic(t, client, ts.URL, "mcp.test", http.MethodPost, "/token", []byte(tokenForm.Encode()), map[string]string{"Content-Type": "application/x-www-form-urlencoded"})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("token status=%d body=%s", resp.StatusCode, body)
	}
	var tokens struct {
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
		TokenType    string `json:"token_type"`
	}
	if err := json.Unmarshal(body, &tokens); err != nil || tokens.AccessToken == "" || tokens.RefreshToken == "" || tokens.TokenType != "Bearer" {
		t.Fatalf("token response %q: %v", body, err)
	}

	// 7. The bearer token routes /mcp to session abc; the connector swaps the
	// relay token for the local MCP token and never leaks the internal marker.
	mcpBody := `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`
	resp, body = doPublic(t, client, ts.URL, "mcp.test", http.MethodPost, "/mcp", []byte(mcpBody), map[string]string{
		"Authorization": "Bearer " + tokens.AccessToken,
		"Content-Type":  "application/json",
	})
	if resp.StatusCode != http.StatusOK || string(body) != `{"ok":true}` {
		t.Fatalf("authenticated /mcp status=%d body=%q", resp.StatusCode, body)
	}
	got := <-seen
	if got.path != "/mcp" || got.host != "mcp.test" || got.proto != "https" || got.prefix != "" || got.auth != "Bearer "+localToken || got.sessionHeader != "" || got.body != mcpBody {
		t.Errorf("upstream saw %+v", got)
	}

	// 8. Invalid tokens are rejected with the metadata hint.
	resp, _ = doPublic(t, client, ts.URL, "mcp.test", http.MethodPost, "/mcp", []byte(mcpBody), map[string]string{"Authorization": "Bearer not-a-token"})
	if resp.StatusCode != http.StatusUnauthorized || !strings.Contains(resp.Header.Get("WWW-Authenticate"), `error="invalid_token"`) {
		t.Fatalf("invalid token: status=%d auth=%q", resp.StatusCode, resp.Header.Get("WWW-Authenticate"))
	}

	// 9. Refresh rotates the refresh token and the new access token works.
	refreshForm := url.Values{"grant_type": {"refresh_token"}, "refresh_token": {tokens.RefreshToken}, "client_id": {registered.ClientID}}
	resp, body = doPublic(t, client, ts.URL, "mcp.test", http.MethodPost, "/token", []byte(refreshForm.Encode()), map[string]string{"Content-Type": "application/x-www-form-urlencoded"})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("refresh status=%d body=%s", resp.StatusCode, body)
	}
	var refreshed struct {
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
	}
	if err := json.Unmarshal(body, &refreshed); err != nil || refreshed.AccessToken == "" || refreshed.AccessToken == tokens.AccessToken || refreshed.RefreshToken == tokens.RefreshToken {
		t.Fatalf("refresh response %q: %v", body, err)
	}
	resp, body = doPublic(t, client, ts.URL, "mcp.test", http.MethodPost, "/token", []byte(refreshForm.Encode()), map[string]string{"Content-Type": "application/x-www-form-urlencoded"})
	if resp.StatusCode != http.StatusBadRequest || !strings.Contains(string(body), "invalid_grant") {
		t.Fatalf("reused refresh token: status=%d body=%s", resp.StatusCode, body)
	}
	resp, _ = doPublic(t, client, ts.URL, "mcp.test", http.MethodPost, "/mcp", []byte(mcpBody), map[string]string{
		"Authorization": "Bearer " + refreshed.AccessToken,
		"Content-Type":  "application/json",
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("refreshed access token status=%d", resp.StatusCode)
	}
	<-seen
}

// fakeLocalMCP mimics the local rta-mcp OAuth server and protected /mcp
// endpoint: it requires a local bearer token that the connector must obtain on
// its own via dynamic registration + authorization + token exchange. Like the
// real rta-mcp server, issued tokens are bound to the OAuth resource derived
// from each request's Host and X-Forwarded-Proto, so a token obtained for the
// loopback address is rejected when the relayed request arrives with the
// public Host.
type fakeLocalMCP struct {
	mu              sync.Mutex
	clients         map[string]bool
	codes           map[string]fakeLocalCode
	access          map[string]string
	refresh         map[string]string
	grants          int
	tokenSeq        int
	pendingRedirect string
	pendingState    string
	pendingResource string
}

type fakeLocalCode struct {
	redirect string
	resource string
}

func fakeLocalResourceFor(r *http.Request) string {
	scheme := "http"
	if proto := strings.ToLower(strings.TrimSpace(r.Header.Get("X-Forwarded-Proto"))); proto == "https" || proto == "http" {
		scheme = proto
	}
	return scheme + "://" + r.Host + "/mcp"
}

func newFakeLocalMCP(t *testing.T) (*httptest.Server, *fakeLocalMCP) {
	t.Helper()
	f := &fakeLocalMCP{
		clients: make(map[string]bool),
		codes:   make(map[string]fakeLocalCode),
		access:  make(map[string]string),
		refresh: make(map[string]string),
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/register", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			RedirectURIs []string `json:"redirect_uris"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || len(body.RedirectURIs) == 0 {
			http.Error(w, "bad registration", http.StatusBadRequest)
			return
		}
		f.mu.Lock()
		f.grants++
		id := fmt.Sprintf("local-client-%d", f.grants)
		f.clients[id] = true
		f.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(map[string]any{"client_id": id, "redirect_uris": body.RedirectURIs})
	})
	mux.HandleFunc("/authorize", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			resource := strings.TrimSpace(r.URL.Query().Get("resource"))
			if resource != "" && strings.TrimRight(resource, "/") != fakeLocalResourceFor(r) {
				target, _ := url.Parse(r.URL.Query().Get("redirect_uri"))
				query := target.Query()
				query.Set("error", "invalid_target")
				query.Set("state", r.URL.Query().Get("state"))
				target.RawQuery = query.Encode()
				http.Redirect(w, r, target.String(), http.StatusFound)
				return
			}
			f.mu.Lock()
			f.pendingRedirect = r.URL.Query().Get("redirect_uri")
			f.pendingState = r.URL.Query().Get("state")
			f.pendingResource = resource
			f.mu.Unlock()
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = io.WriteString(w, `<form method="post" action="/authorize"><input type="hidden" name="request_id" value="local-req-1"></form>`)
			return
		}
		_ = r.ParseForm()
		if r.PostForm.Get("request_id") != "local-req-1" || r.PostForm.Get("decision") != "approve" {
			http.Error(w, "bad consent", http.StatusBadRequest)
			return
		}
		f.mu.Lock()
		code := fmt.Sprintf("local-code-%d", len(f.codes)+1)
		f.codes[code] = fakeLocalCode{redirect: f.pendingRedirect, resource: f.pendingResource}
		target, _ := url.Parse(f.pendingRedirect)
		query := target.Query()
		query.Set("code", code)
		query.Set("state", f.pendingState)
		target.RawQuery = query.Encode()
		f.mu.Unlock()
		w.Header().Set("Cache-Control", "no-store")
		http.Redirect(w, r, target.String(), http.StatusFound)
	})
	issue := func(w http.ResponseWriter, resource string) {
		f.mu.Lock()
		f.tokenSeq++
		access := fmt.Sprintf("local-access-%d", f.tokenSeq)
		refresh := fmt.Sprintf("local-refresh-%d", f.tokenSeq)
		f.access[access] = resource
		f.refresh[refresh] = resource
		f.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"access_token":  access,
			"token_type":    "Bearer",
			"expires_in":    3600,
			"refresh_token": refresh,
		})
	}
	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		requestResource := strings.TrimSpace(r.PostForm.Get("resource"))
		localResource := fakeLocalResourceFor(r)
		switch r.PostForm.Get("grant_type") {
		case "authorization_code":
			f.mu.Lock()
			entry, ok := f.codes[r.PostForm.Get("code")]
			if ok {
				delete(f.codes, r.PostForm.Get("code"))
			}
			f.mu.Unlock()
			if !ok || entry.redirect != r.PostForm.Get("redirect_uri") || r.PostForm.Get("code_verifier") == "" {
				http.Error(w, `{"error":"invalid_grant"}`, http.StatusBadRequest)
				return
			}
			if requestResource != "" && requestResource != entry.resource && requestResource != localResource {
				http.Error(w, `{"error":"invalid_target"}`, http.StatusBadRequest)
				return
			}
			bound := entry.resource
			if bound == "" {
				bound = localResource
			}
			issue(w, bound)
		case "refresh_token":
			f.mu.Lock()
			bound, ok := f.refresh[r.PostForm.Get("refresh_token")]
			if ok {
				delete(f.refresh, r.PostForm.Get("refresh_token"))
			}
			f.mu.Unlock()
			if !ok {
				http.Error(w, `{"error":"invalid_grant"}`, http.StatusBadRequest)
				return
			}
			if requestResource != "" && bound != "" && requestResource != bound {
				http.Error(w, `{"error":"invalid_target"}`, http.StatusBadRequest)
				return
			}
			issue(w, bound)
		default:
			http.Error(w, `{"error":"unsupported_grant_type"}`, http.StatusBadRequest)
		}
	})
	mux.HandleFunc("/mcp", func(w http.ResponseWriter, r *http.Request) {
		token := bearerToken(r.Header.Get("Authorization"))
		f.mu.Lock()
		bound, ok := f.access[token]
		f.mu.Unlock()
		if !ok || bound != fakeLocalResourceFor(r) {
			w.Header().Set("WWW-Authenticate", `Bearer resource_metadata="http://127.0.0.1/.well-known/oauth-protected-resource/mcp"`)
			http.Error(w, "invalid or expired token", http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"local":true}`)
	})
	ts := httptest.NewServer(mux)
	t.Cleanup(ts.Close)
	return ts, f
}

func (f *fakeLocalMCP) localGrants() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.grants
}

func TestSharedRelayAutoLocalOAuth(t *testing.T) {
	_, ts := newTestRelay(t, RelayConfig{PublicHost: "mcp.test", PublicScheme: "https"})
	local, fake := newFakeLocalMCP(t)

	ready := startConnector(t, ClientConfig{
		RelayURL: ts.URL,
		TunnelID: "abc",
		Secret:   testSecret,
		Upstream: local.URL,
	})
	waitReady(t, ready)

	// Complete the relay's OAuth flow to obtain a relay access token.
	client := testClient()
	redirectURI := "http://127.0.0.1:8765/callback"
	registerBody := `{"client_name":"auto-local","redirect_uris":["` + redirectURI + `"],"token_endpoint_auth_method":"none"}`
	resp, body := doPublic(t, client, ts.URL, "mcp.test", http.MethodPost, "/register", []byte(registerBody), map[string]string{"Content-Type": "application/json"})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("register status=%d body=%s", resp.StatusCode, body)
	}
	var registered struct {
		ClientID string `json:"client_id"`
	}
	_ = json.Unmarshal(body, &registered)
	verifier := "auto-local-verifier-0123456789abcdefghijklmnopqrstuvwxyz"
	authorizeQuery := url.Values{
		"response_type":         {"code"},
		"client_id":             {registered.ClientID},
		"redirect_uri":          {redirectURI},
		"code_challenge":        {relayPKCEChallenge(verifier)},
		"code_challenge_method": {"S256"},
		"state":                 {"auto-state"},
	}
	resp, body = doPublic(t, client, ts.URL, "mcp.test", http.MethodGet, "/authorize?"+authorizeQuery.Encode(), nil, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("authorize status=%d body=%s", resp.StatusCode, body)
	}
	requestID := regexp.MustCompile(`name="request_id" value="([^"]+)"`).FindStringSubmatch(string(body))[1]
	form := url.Values{"request_id": {requestID}, "decision": {"approve"}, "session_id": {"abc"}, "access_code": {SessionCodeFor("abc", testSecret)}}
	resp, body = doPublic(t, client, ts.URL, "mcp.test", http.MethodPost, "/authorize", []byte(form.Encode()), map[string]string{"Content-Type": "application/x-www-form-urlencoded"})
	if resp.StatusCode != http.StatusFound {
		t.Fatalf("approve status=%d body=%s", resp.StatusCode, body)
	}
	location, _ := url.Parse(resp.Header.Get("Location"))
	tokenForm := url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {location.Query().Get("code")},
		"redirect_uri":  {redirectURI},
		"client_id":     {registered.ClientID},
		"code_verifier": {verifier},
	}
	resp, body = doPublic(t, client, ts.URL, "mcp.test", http.MethodPost, "/token", []byte(tokenForm.Encode()), map[string]string{"Content-Type": "application/x-www-form-urlencoded"})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("token status=%d body=%s", resp.StatusCode, body)
	}
	var tokens struct {
		AccessToken string `json:"access_token"`
	}
	_ = json.Unmarshal(body, &tokens)

	// First relayed request gets a local 401, the connector authorizes itself
	// against the local MCP server and retries.
	headers := map[string]string{"Authorization": "Bearer " + tokens.AccessToken, "Content-Type": "application/json"}
	resp, body = doPublic(t, client, ts.URL, "mcp.test", http.MethodPost, "/mcp", []byte(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`), headers)
	if resp.StatusCode != http.StatusOK || string(body) != `{"local":true}` {
		t.Fatalf("first relayed request: status=%d body=%q", resp.StatusCode, body)
	}
	if fake.localGrants() != 1 {
		t.Fatalf("local client registrations = %d, want 1", fake.localGrants())
	}
	// Second request reuses the cached local token.
	resp, body = doPublic(t, client, ts.URL, "mcp.test", http.MethodPost, "/mcp", []byte(`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`), headers)
	if resp.StatusCode != http.StatusOK || string(body) != `{"local":true}` {
		t.Fatalf("second relayed request: status=%d body=%q", resp.StatusCode, body)
	}
	if fake.localGrants() != 1 {
		t.Fatalf("local client registrations after second request = %d, want 1", fake.localGrants())
	}
}

func TestRelayURLNormalization(t *testing.T) {
	valid := map[string]string{
		"https://mcp.example.com":      "https://mcp.example.com",
		"wss://mcp.example.com":        "https://mcp.example.com",
		"https://mcp.example.com/":     "https://mcp.example.com",
		"https://mcp.example.com:8443": "https://mcp.example.com:8443",
		"http://127.0.0.1:8790":        "http://127.0.0.1:8790",
		"ws://localhost:8790":          "http://localhost:8790",
		"http://[::1]:8790":            "http://[::1]:8790",
	}
	for raw, want := range valid {
		got, err := NormalizeRelayURL(raw)
		if err != nil || got != want {
			t.Errorf("NormalizeRelayURL(%q) = %q, %v; want %q", raw, got, err, want)
		}
	}
	invalid := []string{
		"",
		"ftp://mcp.example.com",
		"http://mcp.example.com",
		"ws://mcp.example.com",
		"https://user:pass@mcp.example.com",
		"https://mcp.example.com/path",
		"https://mcp.example.com?x=1",
		"https://mcp.example.com#frag",
		"not a url",
	}
	for _, raw := range invalid {
		if got, err := NormalizeRelayURL(raw); err == nil {
			t.Errorf("NormalizeRelayURL(%q) = %q, want error", raw, got)
		}
	}
}

func TestUpstreamURLNormalization(t *testing.T) {
	got, err := NormalizeUpstreamURL("http://127.0.0.1:8788/")
	if err != nil || got != "http://127.0.0.1:8788" {
		t.Errorf("NormalizeUpstreamURL = %q, %v", got, err)
	}
	for _, raw := range []string{"", "ftp://127.0.0.1", "http://127.0.0.1/path", "http://user@127.0.0.1"} {
		if _, err := NormalizeUpstreamURL(raw); err == nil {
			t.Errorf("NormalizeUpstreamURL(%q) accepted, want error", raw)
		}
	}
}

func TestTunnelIDAndDomainValidation(t *testing.T) {
	for _, id := range []string{"a", "abc", "a-b", "abc123", "my-tunnel-01", strings.Repeat("a", 63)} {
		if !ValidTunnelID(id) {
			t.Errorf("ValidTunnelID(%q) = false, want true", id)
		}
	}
	for _, id := range []string{"", "A", "-a", "a-", "a_b", "a.b", strings.Repeat("a", 64), "a b"} {
		if ValidTunnelID(id) {
			t.Errorf("ValidTunnelID(%q) = true, want false", id)
		}
	}
	for _, domain := range []string{"mcp.example.com", "mcp.rtasales.com", "localhost"} {
		if !ValidateTunnelDomain(domain) {
			t.Errorf("ValidateTunnelDomain(%q) = false, want true", domain)
		}
	}
	for _, domain := range []string{"", "MCP.example.com", "https://mcp.example.com", "mcp.example.com/path", "mcp..example.com", "-mcp.example.com"} {
		if ValidateTunnelDomain(domain) {
			t.Errorf("ValidateTunnelDomain(%q) = true, want false", domain)
		}
	}
}

func TestSecretValidationAndGeneration(t *testing.T) {
	if ValidSecret("short") || ValidSecret(strings.Repeat("a", 257)) || ValidSecret("has space inside xx") || ValidSecret("unicode-\u00e9\u00e9\u00e9\u00e9\u00e9\u00e9\u00e9") {
		t.Error("invalid secrets were accepted")
	}
	seen := map[string]bool{}
	for i := 0; i < 8; i++ {
		id, secret, err := GenerateTunnelCredentials()
		if err != nil {
			t.Fatalf("GenerateTunnelCredentials: %v", err)
		}
		if !ValidTunnelID(id) {
			t.Errorf("generated id %q is invalid", id)
		}
		if !ValidSecret(secret) {
			t.Errorf("generated secret is invalid")
		}
		if seen[id] {
			t.Errorf("generated id collision: %q", id)
		}
		seen[id] = true
	}
}

func TestTunnelIDForHost(t *testing.T) {
	r := NewRelay(RelayConfig{TunnelDomain: "MCP.Test"})
	cases := map[string]string{
		"abc.mcp.test":         "abc",
		"ABC.mcp.test:443":     "abc",
		"a-b.mcp.test":         "a-b",
		"x.abc.mcp.test":       "",
		"mcp.test":             "",
		"abc.mcp.test.evil.co": "",
		"abc_mcp.test":         "",
		"-abc.mcp.test":        "",
	}
	for host, want := range cases {
		got, ok := r.tunnelIDForHost(host)
		if want == "" {
			if ok {
				t.Errorf("tunnelIDForHost(%q) = %q, want none", host, got)
			}
			continue
		}
		if !ok || got != want {
			t.Errorf("tunnelIDForHost(%q) = %q, %v; want %q", host, got, ok, want)
		}
	}
}

func TestClientIPAndScheme(t *testing.T) {
	trusted := []netip.Prefix{
		netip.MustParsePrefix("127.0.0.0/8"),
		netip.MustParsePrefix("198.51.100.0/24"),
	}
	req := httptest.NewRequest(http.MethodGet, "http://abc.mcp.test/mcp", nil)
	req.RemoteAddr = "127.0.0.1:5555"
	req.Header.Set("CF-Connecting-IP", "203.0.113.50")
	if got := ClientIP(req, trusted); got != "203.0.113.50" {
		t.Errorf("ClientIP with CF-Connecting-IP = %q", got)
	}
	req.Header.Del("CF-Connecting-IP")
	req.Header.Set("X-Forwarded-For", "203.0.113.5, 198.51.100.10")
	if got := ClientIP(req, trusted); got != "203.0.113.5" {
		t.Errorf("ClientIP with XFF chain = %q, want 203.0.113.5", got)
	}
	req.Header.Set("X-Forwarded-For", "not-an-ip")
	if got := ClientIP(req, trusted); got != "127.0.0.1" {
		t.Errorf("ClientIP with malformed XFF = %q, want 127.0.0.1", got)
	}

	untrusted := httptest.NewRequest(http.MethodGet, "http://abc.mcp.test/mcp", nil)
	untrusted.RemoteAddr = "192.0.2.10:4444"
	untrusted.Header.Set("X-Forwarded-For", "203.0.113.9")
	untrusted.Header.Set("X-Forwarded-Proto", "http")
	if got := ClientIP(untrusted, trusted); got != "192.0.2.10" {
		t.Errorf("ClientIP from untrusted peer = %q, want 192.0.2.10", got)
	}
	if got := RequestScheme(untrusted, trusted, "https"); got != "https" {
		t.Errorf("RequestScheme from untrusted peer = %q, want fallback https", got)
	}

	proxied := httptest.NewRequest(http.MethodGet, "http://abc.mcp.test/mcp", nil)
	proxied.RemoteAddr = "127.0.0.1:5555"
	proxied.Header.Set("X-Forwarded-Proto", "http")
	if got := RequestScheme(proxied, trusted, "https"); got != "http" {
		t.Errorf("RequestScheme from trusted proxy = %q, want http", got)
	}
	proxied.Header.Set("X-Forwarded-Proto", "https")
	if got := RequestScheme(proxied, trusted, "http"); got != "https" {
		t.Errorf("RequestScheme from trusted proxy = %q, want https", got)
	}
}

func TestParseTrustedProxies(t *testing.T) {
	prefixes, err := ParseTrustedProxies(" 10.0.0.0/8 , , 192.168.0.0/16 ")
	if err != nil {
		t.Fatalf("ParseTrustedProxies: %v", err)
	}
	if len(prefixes) != 2 {
		t.Fatalf("prefixes = %v, want 2", prefixes)
	}
	if _, err := ParseTrustedProxies("not-a-cidr"); err == nil {
		t.Error("invalid CIDR accepted")
	}
	if got := CloudflareTrustedProxies(); len(got) != len(CloudflarePrefixStrings) {
		t.Errorf("CloudflareTrustedProxies len = %d, want %d", len(got), len(CloudflarePrefixStrings))
	}
}

func TestStripHopByHop(t *testing.T) {
	in := http.Header{
		"Connection":        {"keep-alive, X-Custom-Hop"},
		"Keep-Alive":        {"timeout=5"},
		"X-Custom-Hop":      {"secret"},
		"Transfer-Encoding": {"chunked"},
		"Content-Length":    {"12"},
		"Content-Type":      {"application/json"},
		"Mcp-Session-Id":    {"sess-1"},
	}
	out := stripHopByHop(in)
	for _, gone := range []string{"Connection", "Keep-Alive", "X-Custom-Hop", "Transfer-Encoding", "Content-Length"} {
		if _, ok := out[gone]; ok {
			t.Errorf("header %s survived stripHopByHop", gone)
		}
	}
	if out.Get("Content-Type") != "application/json" || out.Get("Mcp-Session-Id") != "sess-1" {
		t.Errorf("end-to-end headers lost: %v", out)
	}
}

func TestPendingResponseOverflowAndCancel(t *testing.T) {
	p := newPendingResponse()
	for i := 0; i < maxPendingEvents+10; i++ {
		p.push(pendingEvent{kind: eventChunk, data: []byte{1}})
	}
	ev, ok := p.next(context.Background())
	if !ok || ev.kind != eventFail {
		t.Fatalf("overflow event = %+v ok=%v, want eventFail", ev, ok)
	}

	canceled := newPendingResponse()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	ev, ok = canceled.next(ctx)
	if !ok || ev.kind != eventCanceled {
		t.Fatalf("canceled event = %+v ok=%v, want eventCanceled", ev, ok)
	}
}
