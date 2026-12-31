package desktop

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

type stubRoundTripFunc func(*http.Request) (*http.Response, error)

func (f stubRoundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func TestRelayClientPoolRoutesThroughWebServerWithPOW(t *testing.T) {
	var upstreamCalls atomic.Int32
	ws := NewWebServer()
	ws.pow = newPOWStore(8) // Fast difficulty for unit test
	ws.UpstreamTransport = stubRoundTripFunc(func(r *http.Request) (*http.Response, error) {
		upstreamCalls.Add(1)
		if r.URL.Host != "manrdprequisition-partner.rta-os.com" || r.URL.Path != "/appQuery/listStore" {
			t.Errorf("unexpected upstream request: %s", r.URL.String())
		}
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": []string{"application/json"}},
			Body:       io.NopCloser(strings.NewReader(`{"ok":true,"stores":[]}`)),
			Request:    r,
		}, nil
	})
	defer ws.Close()

	srv := httptest.NewServer(ws.Handler())
	defer srv.Close()

	app, _ := installFixture()
	if err := SetRelayURL(app, "ftp://invalid.example"); err == nil {
		t.Fatal("expected invalid scheme error")
	}
	if err := SetRelayURL(app, "https://user:pass@example.com"); err == nil {
		t.Fatal("expected userinfo rejection")
	}
	if err := SetRelayURL(app, srv.URL+"/"); err != nil {
		t.Fatalf("SetRelayURL: %v", err)
	}
	if got := RelayURL(app); got != srv.URL {
		t.Fatalf("RelayURL = %q, want %q", got, srv.URL)
	}

	client := app.relayPool.newHTTPClient()
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, "https://manrdprequisition-partner.rta-os.com/appQuery/listStore", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("relay client request failed: %v", err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()

	if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), `"ok":true`) {
		t.Fatalf("unexpected response: status=%d body=%s", resp.StatusCode, string(body))
	}
	if upstreamCalls.Load() != 1 {
		t.Fatalf("expected 1 upstream call via relay, got %d", upstreamCalls.Load())
	}
	if stats := ws.Stats(); stats.Sessions != 1 || stats.Lanes != 1 {
		t.Fatalf("expected 1 session and 1 lane on relay server, got %+v", stats)
	}

	// Clearing relay URL restores direct mode.
	if err := SetRelayURL(app, ""); err != nil {
		t.Fatalf("clear SetRelayURL: %v", err)
	}
	if got := RelayURL(app); got != "" {
		t.Fatalf("expected empty RelayURL, got %q", got)
	}
}
