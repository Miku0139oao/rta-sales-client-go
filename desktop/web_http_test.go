package desktop

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"github.com/Miku0139oao/rta-sales-client-go/rtasales"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type relayTestTransport func(*http.Request) (*http.Response, error)

func (f relayTestTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func relayResponse(code int, body string) *http.Response {
	return &http.Response{StatusCode: code, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body)), ContentLength: int64(len(body))}
}
func relayFixture(t *testing.T, transport http.RoundTripper) (*WebServer, *httptest.Server, *http.Client) {
	t.Helper()
	relay := NewWebServer()
	relay.UpstreamTransport = transport
	server := httptest.NewServer(relay.Handler())
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	t.Cleanup(func() { relay.Close(); server.Close() })
	createRelaySession(t, client, server.URL)
	return relay, server, client
}
func createRelaySession(t *testing.T, client *http.Client, base string) {
	t.Helper()
	response, err := client.Post(base+"/api/rta/session", "application/json", strings.NewReader(powBody(t, client, base)))
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != 200 {
		body, _ := io.ReadAll(response.Body)
		t.Fatalf("create=%d %s", response.StatusCode, body)
	}
}
func sendRelay(t *testing.T, client *http.Client, base, lane, target string, params url.Values) *http.Response {
	t.Helper()
	body, _ := json.Marshal(rtasales.RelayRequest{Lane: lane, Target: target, Params: params})
	response, err := client.Post(base+"/api/rta/request", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	return response
}
func TestWebRelayIsTransportOnly(t *testing.T) {
	relay, server, client := relayFixture(t, relayTestTransport(func(r *http.Request) (*http.Response, error) { return relayResponse(200, "{}"), nil }))
	relay.Static = t.TempDir()
	for _, endpoint := range []string{"/api/session", "/api/rpc", "/api/upload", "/api/download", "/api/events"} {
		request, _ := http.NewRequest("POST", server.URL+endpoint, strings.NewReader("{}"))
		response, err := client.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		response.Body.Close()
		if response.StatusCode != 404 {
			t.Fatalf("legacy endpoint %s=%d", endpoint, response.StatusCode)
		}
	}
	response, err := client.Get(server.URL + "/api/health")
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.Header.Get("Cache-Control") != "no-store" || response.Header.Get("X-Content-Type-Options") != "nosniff" || !strings.Contains(response.Header.Get("Content-Security-Policy"), "wasm-unsafe-eval") || response.Header.Get("X-Frame-Options") != "DENY" {
		t.Fatalf("missing security headers: %v", response.Header)
	}
}
func TestWebRelayCookieLanesAndSessionIsolation(t *testing.T) {
	_, server, client := relayFixture(t, relayTestTransport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Path == "/doLogin" {
			response := relayResponse(200, "{}")
			response.Header.Set("Set-Cookie", "auth="+r.URL.Query().Get("account")+"; Domain=rta-os.com; Path=/; HttpOnly; Secure")
			return response, nil
		}
		cookie, _ := r.Cookie("auth")
		value := "none"
		if cookie != nil {
			value = cookie.Value
		}
		response := relayResponse(200, value)
		response.Header.Set("Set-Cookie", "must-not-leak=secret")
		return response, nil
	}))
	response := sendRelay(t, client, server.URL, "lane-a", "login", url.Values{"redirectURL": {"https://partner.rta-os.com/#index/partner/index"}, "account": {"one"}, "password": {"hashed-secret"}})
	response.Body.Close()
	if response.StatusCode != 200 {
		t.Fatal(response.Status)
	}
	for _, lane := range []string{"lane-a", "lane-b"} {
		response = sendRelay(t, client, server.URL, lane, "stores", nil)
		body, _ := io.ReadAll(response.Body)
		response.Body.Close()
		expected := "none"
		if lane == "lane-a" {
			expected = "one"
		}
		if string(body) != expected || response.Header.Get("Set-Cookie") != "" {
			t.Fatalf("lane=%s body=%s headers=%v", lane, body, response.Header)
		}
	}
	jar, _ := cookiejar.New(nil)
	other := &http.Client{Jar: jar}
	createRelaySession(t, other, server.URL)
	response = sendRelay(t, other, server.URL, "lane-a", "stores", nil)
	body, _ := io.ReadAll(response.Body)
	response.Body.Close()
	if string(body) != "none" {
		t.Fatalf("other browser sees cookies %s", body)
	}
	request, _ := http.NewRequest("DELETE", server.URL+"/api/rta/lane/lane-a", nil)
	response, err := client.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	response = sendRelay(t, client, server.URL, "lane-a", "stores", nil)
	body, _ = io.ReadAll(response.Body)
	response.Body.Close()
	if string(body) != "none" {
		t.Fatalf("deleted lane retained cookies: %s", body)
	}
}
func TestWebRelayAtomicSessionCapacity(t *testing.T) {
	relay := NewWebServer()
	defer relay.Close()
	// Capacity accounting is what this test asserts. Keep the puzzle cheap:
	// 100 concurrent 22-bit solves under -race on a 2-core CI runner can
	// outlive the 2-minute challenge TTL and turn valid requests into 400s.
	relay.pow = newPOWStore(8)
	handler := relay.Handler()
	var successes atomic.Int32
	var wait sync.WaitGroup
	for index := 0; index < 100; index++ {
		wait.Add(1)
		go func(index int) {
			defer wait.Done()
			request := httptest.NewRequest("POST", "http://localhost/api/rta/session", strings.NewReader(powBodyFor(t, handler)))
			request.Header.Set("Content-Type", "application/json")
			request.RemoteAddr = fmt.Sprintf("192.0.2.%d:1234", index+1)
			recorder := httptest.NewRecorder()
			handler.ServeHTTP(recorder, request)
			if recorder.Code == 200 {
				successes.Add(1)
			} else if recorder.Code != 503 {
				t.Errorf("status=%d", recorder.Code)
			}
		}(index)
	}
	wait.Wait()
	relay.sessions.Lock()
	count := len(relay.byID)
	relay.sessions.Unlock()
	if count != 64 || successes.Load() != 64 {
		t.Fatalf("sessions=%d successes=%d", count, successes.Load())
	}
}
func TestWebRelayRateLimitAndOrigin(t *testing.T) {
	relay := NewWebServer()
	defer relay.Close()
	handler := relay.Handler()
	// Solve first, then pin the bucket to zero tokens immediately before the
	// request: the limit itself, not the refill rate, is what this asserts,
	// and solving the puzzle can take several seconds under -race on CI.
	body := powBodyFor(t, handler)
	relay.sessions.Lock()
	relay.buckets["192.0.2.1"] = creationBucket{tokens: 0, updated: time.Now()}
	relay.sessions.Unlock()
	request := httptest.NewRequest("POST", "http://localhost/api/rta/session", strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-Forwarded-For", "203.0.113.7")
	request.RemoteAddr = "192.0.2.1:1234"
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != 429 {
		t.Fatalf("exhausted bucket=%d", recorder.Code)
	}
	if recorder.Header().Get("Retry-After") == "" {
		t.Fatal("missing retry-after")
	}

	// A source with tokens left is still admitted.
	request = httptest.NewRequest("POST", "http://localhost/api/rta/session", strings.NewReader(powBodyFor(t, handler)))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-Forwarded-For", "203.0.113.8")
	request.RemoteAddr = "192.0.2.2:1234"
	recorder = httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != 200 {
		t.Fatalf("fresh source=%d", recorder.Code)
	}

	request = httptest.NewRequest("POST", "http://localhost/api/rta/session", strings.NewReader(powBodyFor(t, handler)))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Origin", "https://evil.example")
	recorder = httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != 403 {
		t.Fatalf("cross-origin=%d", recorder.Code)
	}
}
func TestWebRelayRejectsArbitraryRequestsAndRedirects(t *testing.T) {
	var calls atomic.Int32
	relay, server, client := relayFixture(t, relayTestTransport(func(r *http.Request) (*http.Response, error) {
		calls.Add(1)
		response := relayResponse(302, "")
		response.Header.Set("Location", "http://127.0.0.1/private?password=secret")
		return response, nil
	}))
	for _, payload := range []string{`{"lane":"x","target":"https://evil.example","params":{}}`, `{"lane":"x","target":"stores","params":{"url":["http://localhost"]}}`, `{"lane":"x","target":"stores","params":{},"headers":{"Cookie":"secret"}}`} {
		response, err := client.Post(server.URL+"/api/rta/request", "application/json", strings.NewReader(payload))
		if err != nil {
			t.Fatal(err)
		}
		response.Body.Close()
		if response.StatusCode != 400 {
			t.Fatalf("invalid=%d", response.StatusCode)
		}
	}
	relay.sessions.Lock()
	for _, session := range relay.byID {
		if len(session.lanes) != 0 {
			t.Fatal("invalid request allocated lane")
		}
	}
	relay.sessions.Unlock()
	response := sendRelay(t, client, server.URL, "x", "stores", nil)
	body, _ := io.ReadAll(response.Body)
	response.Body.Close()
	if response.StatusCode != 502 || calls.Load() != 1 || strings.Contains(string(body), "secret") {
		t.Fatalf("redirect status=%d calls=%d body=%s", response.StatusCode, calls.Load(), body)
	}
}
func TestWebRelayDeleteCancelsActiveWork(t *testing.T) {
	entered := make(chan struct{})
	cancelled := make(chan struct{})
	relay, server, client := relayFixture(t, relayTestTransport(func(r *http.Request) (*http.Response, error) {
		close(entered)
		<-r.Context().Done()
		close(cancelled)
		return nil, fmt.Errorf("GET %s: %w", r.URL, r.Context().Err())
	}))
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		body, _ := json.Marshal(rtasales.RelayRequest{Lane: "active", Target: "stores"})
		response, err := client.Post(server.URL+"/api/rta/request", "application/json", bytes.NewReader(body))
		if err == nil {
			io.Copy(io.Discard, response.Body)
			response.Body.Close()
		}
	}()
	<-entered
	// Expired-but-active sessions must not be evicted while handlers hold leases.
	relay.sessions.Lock()
	for _, session := range relay.byID {
		session.lastUsed = time.Now().Add(-3 * time.Hour)
	}
	relay.reapLocked(time.Now())
	remaining := len(relay.byID)
	relay.sessions.Unlock()
	if remaining != 1 {
		t.Fatal("active session was evicted")
	}
	request, _ := http.NewRequest("DELETE", server.URL+"/api/rta/session", nil)
	response, err := client.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	select {
	case <-cancelled:
	case <-time.After(time.Second):
		t.Fatal("upstream was not cancelled")
	}
	select {
	case <-finished:
	case <-time.After(time.Second):
		t.Fatal("handler did not finish")
	}
	relay.sessions.Lock()
	remaining = len(relay.byID)
	relay.sessions.Unlock()
	if remaining != 0 {
		t.Fatal("deleted session remains")
	}
}
func TestWebRelayBoundsResponsesAndRequestBodies(t *testing.T) {
	_, server, client := relayFixture(t, relayTestTransport(func(r *http.Request) (*http.Response, error) {
		response := relayResponse(200, "")
		response.ContentLength = maximumRelayResponse + 1
		return response, nil
	}))
	response := sendRelay(t, client, server.URL, "x", "stores", nil)
	response.Body.Close()
	if response.StatusCode != 502 {
		t.Fatalf("oversized response=%d", response.StatusCode)
	}
	response, err := client.Post(server.URL+"/api/rta/request", "application/json", io.LimitReader(repeatingReader{}, maximumWebRPCBody+1))
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != 400 {
		t.Fatalf("oversized request=%d", response.StatusCode)
	}
}

type repeatingReader struct{}

func (repeatingReader) Read(p []byte) (int, error) {
	for i := range p {
		p[i] = 'x'
	}
	return len(p), nil
}
func TestWebRelayRequestContextCancellation(t *testing.T) {
	request, err := rtasales.BuildRelayUpstream(context.Background(), rtasales.RelayRequest{Lane: "x", Target: "stores"})
	if err != nil || request.URL.Scheme != "https" {
		t.Fatal(err)
	}
	for _, address := range []string{"http://mansso.rta-os.com/doLogin", "https://evil.example/open/data/query", "https://user:secret@mansso.rta-os.com/doLogin", "https://mansso.rta-os.com/doLogin/../private"} {
		req, _ := http.NewRequest("GET", address, nil)
		if rtasales.RelayRedirectAllowed(req) {
			t.Fatalf("allowed %s", address)
		}
	}
}
