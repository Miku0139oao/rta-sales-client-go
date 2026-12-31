package desktop

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Miku0139oao/rta-sales-client-go/rtasales"
)

// ValidateRelayURL normalizes and validates a Relay Server origin URL.
// An empty string returns "" (meaning direct RTA connection).
func ValidateRelayURL(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", nil
	}
	parsed, err := url.Parse(trimmed)
	if err != nil || parsed.Host == "" || (parsed.Scheme != "https" && parsed.Scheme != "http") || parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" {
		return "", errors.New("invalid relay URL: expected http(s)://host[:port]")
	}
	return strings.TrimRight(parsed.String(), "/"), nil
}

// SetRelayURL configures the App to route all subsequent RTA requests through
// the given Relay Server origin URL (or "" to connect directly to RTA).
// Cached query sessions are discarded so the new route applies immediately.
func SetRelayURL(a *App, rawURL string) error {
	if a == nil {
		return errors.New("desktop application is required")
	}
	clean, err := ValidateRelayURL(rawURL)
	if err != nil {
		return err
	}
	if a.relayPool == nil {
		a.relayPool = newRelayClientPool()
	}
	a.relayPool.SetBaseURL(clean)
	a.querySessionMu.Lock()
	a.querySessions = make(map[string]querySessionPool)
	a.querySessionMu.Unlock()
	return nil
}

// RelayURL returns the configured Relay Server origin URL, or "" for direct RTA.
func RelayURL(a *App) string {
	if a == nil || a.relayPool == nil {
		return ""
	}
	return a.relayPool.BaseURL()
}

type relayClientPool struct {
	mu      sync.Mutex
	baseURL string
	client  *http.Client
	ready   bool
	laneSeq atomic.Uint64
}

func newRelayClientPool() *relayClientPool {
	return &relayClientPool{}
}

func (p *relayClientPool) BaseURL() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.baseURL
}

func (p *relayClientPool) SetBaseURL(baseURL string) {
	p.mu.Lock()
	if p.baseURL == baseURL {
		p.mu.Unlock()
		return
	}
	oldClient := p.client
	oldBase := p.baseURL
	p.baseURL = baseURL
	p.client = nil
	p.ready = false
	p.mu.Unlock()
	if oldClient != nil && oldBase != "" {
		go deleteRelaySession(oldClient, oldBase)
	}
}

func (p *relayClientPool) newHTTPClient() *http.Client {
	lane := fmt.Sprintf("native-%d", p.laneSeq.Add(1))
	return &http.Client{
		Transport: &relayPoolTransport{
			pool: p,
			lane: lane,
		},
		CheckRedirect: func(req *http.Request, _ []*http.Request) error {
			if !rtasales.RelayRedirectAllowed(req) {
				return http.ErrUseLastResponse
			}
			return nil
		},
	}
}

func (p *relayClientPool) ensureSession(ctx context.Context, forceRefresh bool) (string, *http.Client, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.baseURL == "" {
		return "", nil, errors.New("relay URL is not configured")
	}
	if p.client != nil && p.ready && !forceRefresh {
		return p.baseURL, p.client, nil
	}
	if p.client == nil {
		jar, err := cookiejar.New(nil)
		if err != nil {
			return "", nil, err
		}
		p.client = &http.Client{
			Jar:     jar,
			Timeout: 60 * time.Second,
		}
	}
	if err := openRelaySession(ctx, p.client, p.baseURL); err != nil {
		return "", nil, err
	}
	p.ready = true
	return p.baseURL, p.client, nil
}

func openRelaySession(ctx context.Context, client *http.Client, baseURL string) error {
	chReq, err := http.NewRequestWithContext(ctx, http.MethodGet, baseURL+"/api/rta/challenge", nil)
	if err != nil {
		return err
	}
	chResp, err := client.Do(chReq)
	if err != nil {
		return fmt.Errorf("relay challenge failed: %w", err)
	}
	defer chResp.Body.Close()
	if chResp.StatusCode != http.StatusOK {
		return fmt.Errorf("relay challenge returned HTTP %d", chResp.StatusCode)
	}
	var ch struct {
		Challenge  string `json:"challenge"`
		Difficulty int    `json:"difficulty"`
	}
	if err := json.NewDecoder(io.LimitReader(chResp.Body, 4096)).Decode(&ch); err != nil {
		return fmt.Errorf("invalid relay challenge response: %w", err)
	}
	if len(ch.Challenge) != 32 || ch.Difficulty < 1 || ch.Difficulty > 32 {
		return errors.New("invalid relay challenge parameters")
	}
	nonce, err := solveRelayPOW(ctx, ch.Challenge, ch.Difficulty)
	if err != nil {
		return err
	}
	payload, err := json.Marshal(map[string]string{
		"challenge": ch.Challenge,
		"nonce":     nonce,
	})
	if err != nil {
		return err
	}
	sessReq, err := http.NewRequestWithContext(ctx, http.MethodPost, baseURL+"/api/rta/session", bytes.NewReader(payload))
	if err != nil {
		return err
	}
	sessReq.Header.Set("Content-Type", "application/json")
	sessResp, err := client.Do(sessReq)
	if err != nil {
		return fmt.Errorf("relay session creation failed: %w", err)
	}
	defer sessResp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(sessResp.Body, 4096))
	if sessResp.StatusCode != http.StatusOK {
		return fmt.Errorf("relay session returned HTTP %d", sessResp.StatusCode)
	}
	return nil
}

func deleteRelaySession(client *http.Client, baseURL string) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, baseURL+"/api/rta/session", nil)
	if err != nil {
		return
	}
	if resp, err := client.Do(req); err == nil {
		resp.Body.Close()
	}
}

func solveRelayPOW(ctx context.Context, seed string, difficulty int) (string, error) {
	var nonce uint64
	for {
		if nonce&0x3fff == 0 && ctx.Err() != nil {
			return "", ctx.Err()
		}
		candidate := strconv.FormatUint(nonce, 36)
		if solvesPOW(seed, candidate, difficulty) {
			return candidate, nil
		}
		nonce++
	}
}

type relayPoolTransport struct {
	pool *relayClientPool
	lane string
}

func (t *relayPoolTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	// Buffer the body once so we can transparently replay after a session refresh.
	var bodyBytes []byte
	if request.Body != nil {
		defer request.Body.Close()
		var err error
		bodyBytes, err = io.ReadAll(io.LimitReader(request.Body, rtasales.MaximumRelayRequestBytes+1))
		if err != nil || len(bodyBytes) > rtasales.MaximumRelayRequestBytes {
			return nil, errors.New("cannot read bounded RTA relay parameters")
		}
	}

	for attempt := 0; attempt < 2; attempt++ {
		baseURL, sessClient, err := t.pool.ensureSession(request.Context(), attempt > 0)
		if err != nil {
			return nil, err
		}
		rt, err := rtasales.NewRelayTransport(baseURL, t.lane, sessClient)
		if err != nil {
			return nil, err
		}
		cloned := request.Clone(request.Context())
		if bodyBytes != nil {
			cloned.Body = io.NopCloser(bytes.NewReader(bodyBytes))
		}
		resp, err := rt.RoundTrip(cloned)
		if err != nil && attempt == 0 && strings.Contains(err.Error(), "web_session_expired") {
			continue
		}
		return resp, err
	}
	return nil, errors.New("relay session expired")
}
