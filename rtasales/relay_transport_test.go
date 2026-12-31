package rtasales

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type relayTransportTestFunc func(*http.Request) (*http.Response, error)

func (f relayTransportTestFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestRelayTransportForwardsOnlyStructuredParameters(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/rta/request" || r.Method != "POST" || r.URL.RawQuery != "" {
			t.Errorf("unexpected relay request %s %s", r.Method, r.URL)
		}
		if r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" || r.Header.Get("Origin") != "" {
			t.Error("forwarded caller headers")
		}
		var body RelayRequest
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if body.Lane != "browser-lane" || body.Target != "login" || body.Params.Get("account") != "account" || body.Params.Get("password") != "already-hashed" {
			t.Errorf("envelope=%+v", body)
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Retry-After", "2")
		io.WriteString(w, `{"code":"0000"}`)
	}))
	defer server.Close()
	transport, err := NewRelayTransport(server.URL, "browser-lane", server.Client())
	if err != nil {
		t.Fatal(err)
	}
	request, _ := http.NewRequest("GET", "https://mansso.rta-os.com/doLogin?account=account&password=already-hashed&redirectURL=https%3A%2F%2Fpartner.rta-os.com%2F%23index%2Fpartner%2Findex", nil)
	request.Header.Set("Cookie", "must-not-forward=secret")
	request.Header.Set("Authorization", "secret")
	response, err := transport.RoundTrip(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != 200 || response.Header.Get("Retry-After") != "2" {
		t.Fatal("lost upstream metadata")
	}
}
func TestRelayTransportRejectsNonAllowlistedRequests(t *testing.T) {
	transport, err := NewRelayTransport("https://rtasales.com", "lane", nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, address := range []string{"https://evil.example/doLogin", "http://mansso.rta-os.com/doLogin", "https://mansso.rta-os.com/private", "https://user:secret@mansso.rta-os.com/doLogin"} {
		request, _ := http.NewRequest("GET", address, nil)
		if _, err := transport.RoundTrip(request); err == nil {
			t.Fatalf("allowed %s", address)
		}
	}
}
func TestRTAHTTPFailureDoesNotDiscloseLoginQuery(t *testing.T) {
	offline := errors.New("network offline")
	client := &Client{httpClient: &http.Client{Transport: relayTransportTestFunc(func(*http.Request) (*http.Response, error) { return nil, offline })}}
	_, _, _, err := client.roundTrip(context.Background(), "login", func(ctx context.Context) (*http.Request, error) {
		return http.NewRequestWithContext(ctx, "GET", "https://mansso.rta-os.com/doLogin?account=private&password=replayable-secret", nil)
	})
	if err == nil || strings.Contains(err.Error(), "private") || strings.Contains(err.Error(), "replayable-secret") || !errors.Is(err, offline) {
		t.Fatalf("unsafe or unclassifiable error: %v", err)
	}
}
