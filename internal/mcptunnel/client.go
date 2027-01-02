package mcptunnel

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"
)

// ErrConnectKeyRejected wraps connector 403 responses from the relay, which
// happen when the relay requires a different (or missing) X-Relay-Key or when
// the tunnel credentials no longer match a registered tunnel.
var ErrConnectKeyRejected = errors.New("relay rejected the connector (403 Forbidden): connect key missing/invalid or tunnel credentials do not match")

// ClientConfig configures the local connector that exposes a local MCP HTTP
// server through a public relay.
type ClientConfig struct {
	// RelayURL is the relay origin, e.g. https://mcp.example.com (or wss://).
	RelayURL string
	// TunnelID and Secret are the connector credentials; see
	// GenerateTunnelCredentials. In shared-relay mode the public MCP URL is
	// the relay origin + "/mcp" for every connector, and the user selects this
	// session on the relay's OAuth login page with its pairing code.
	TunnelID string
	Secret   string
	// SessionCode is the pairing code the user enters on the relay login page;
	// empty derives SessionCodeFor(TunnelID, Secret).
	SessionCode string
	// SessionName is a connector label kept for diagnostics; the login page
	// never displays it. Empty uses the local host name.
	SessionName string
	// ConnectKey is presented as X-Relay-Key when the relay requires one.
	ConnectKey string
	// Upstream is the local MCP HTTP origin, e.g. http://127.0.0.1:8788.
	Upstream string
	// UpstreamToken is an optional static bearer token of the local MCP server
	// (rta-mcp --auth-token). When empty, the connector obtains a local OAuth
	// token automatically on the first 401 from the local server.
	UpstreamToken string
	// HTTPClient optionally overrides the WebSocket dial client (TLS roots,
	// test servers). Nil uses an HTTP client with default TLS settings.
	HTTPClient *http.Client
	// Logger receives diagnostics; nil discards them.
	Logger *log.Logger
	// OnReady is called after each successful handshake with the public origin
	// that serves this tunnel.
	OnReady func(publicOrigin string)
	// OnDisconnect is called when an established connection ends before the
	// connector reconnects.
	OnDisconnect func(error)
}

// NormalizeRelayURL validates a relay origin and returns its https/http form
// (for display and configuration). Plain http is accepted for loopback hosts
// only.
func NormalizeRelayURL(raw string) (string, error) {
	ws, err := normalizeRelayURL(raw)
	if err != nil {
		return "", err
	}
	if origin, ok := strings.CutPrefix(ws, "wss://"); ok {
		return "https://" + origin, nil
	}
	return "http://" + strings.TrimPrefix(ws, "ws://"), nil
}

// NormalizeUpstreamURL validates a local MCP HTTP upstream origin.
func NormalizeUpstreamURL(raw string) (string, error) {
	return normalizeUpstreamURL(raw)
}

// Run connects to the relay and serves forwarded requests until ctx is
// canceled. Dropped connections are retried with exponential backoff.
func Run(ctx context.Context, cfg ClientConfig) error {
	wsBase, err := normalizeRelayURL(cfg.RelayURL)
	if err != nil {
		return err
	}
	upstream, err := normalizeUpstreamURL(cfg.Upstream)
	if err != nil {
		return err
	}
	if !ValidTunnelID(cfg.TunnelID) {
		return errors.New("invalid tunnel id: use 1-63 lowercase letters, digits or hyphens")
	}
	if !ValidSecret(cfg.Secret) {
		return errors.New("invalid tunnel secret")
	}
	if strings.TrimSpace(cfg.SessionCode) != "" && NormalizeSessionCode(cfg.SessionCode) == "" {
		return errors.New("invalid session code: expected XXXX-XXXX")
	}
	logger := cfg.Logger
	if logger == nil {
		logger = log.New(io.Discard, "", 0)
	}

	backoff := time.Second
	for {
		started := time.Now()
		err := runClientOnce(ctx, cfg, wsBase, upstream, logger)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		logger.Printf("mcptunnel: relay connection ended: %v", err)
		if cfg.OnDisconnect != nil {
			cfg.OnDisconnect(err)
		}
		if time.Since(started) > 30*time.Second {
			backoff = time.Second
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(backoff):
		}
		backoff *= 2
		if backoff > 30*time.Second {
			backoff = 30 * time.Second
		}
	}
}

func runClientOnce(ctx context.Context, cfg ClientConfig, wsBase, upstream string, logger *log.Logger) error {
	wsURL := wsBase + "/api/tunnels/" + url.PathEscape(cfg.TunnelID) + "/connect"
	header := http.Header{}
	header.Set("Authorization", "Bearer "+cfg.Secret)
	if cfg.ConnectKey != "" {
		header.Set("X-Relay-Key", cfg.ConnectKey)
	}
	sessionCode := NormalizeSessionCode(cfg.SessionCode)
	if sessionCode == "" {
		sessionCode = SessionCodeFor(cfg.TunnelID, cfg.Secret)
	}
	sessionName := sanitizeSessionName(cfg.SessionName)
	if sessionName == "" {
		if hostname, hostErr := os.Hostname(); hostErr == nil {
			sessionName = sanitizeSessionName(hostname)
		}
	}
	header.Set("X-Session-Code", sessionCode)
	if sessionName != "" {
		header.Set("X-Session-Name", sessionName)
	}
	header.Set("User-Agent", "rta-mcp-tunnel/1")

	dialCtx, cancelDial := context.WithTimeout(ctx, connectReadyWait)
	ws, resp, err := websocket.Dial(dialCtx, wsURL, &websocket.DialOptions{HTTPClient: cfg.HTTPClient, HTTPHeader: header})
	cancelDial()
	if err != nil {
		status := ""
		if resp != nil {
			status = resp.Status
		}
		if resp != nil && resp.StatusCode == http.StatusForbidden {
			return fmt.Errorf("%w (%s)", ErrConnectKeyRejected, status)
		}
		if status != "" {
			return fmt.Errorf("connect relay: %w (%s)", err, status)
		}
		return fmt.Errorf("connect relay: %w", err)
	}
	ws.SetReadLimit(MaxMessageBytes)

	readyCtx, cancelReady := context.WithTimeout(ctx, connectReadyWait)
	typ, data, err := ws.Read(readyCtx)
	cancelReady()
	if err != nil {
		ws.CloseNow()
		return fmt.Errorf("relay handshake: %w", err)
	}
	var ready frame
	if typ != websocket.MessageText || json.Unmarshal(data, &ready) != nil || ready.Type != frameReady {
		ws.CloseNow()
		return errors.New("relay handshake: unexpected reply")
	}
	publicOrigin := strings.TrimSpace(ready.PublicURL)
	if cfg.OnReady != nil {
		cfg.OnReady(publicOrigin)
	}
	logger.Printf("mcptunnel: tunnel %s ready at %s (upstream %s)", cfg.TunnelID, publicOrigin, upstream)

	connCtx, cancelConn := context.WithCancel(ctx)
	defer cancelConn()

	var writeMu sync.Mutex
	send := func(f frame) error {
		payload, err := json.Marshal(f)
		if err != nil {
			return err
		}
		writeMu.Lock()
		defer writeMu.Unlock()
		writeCtx, cancel := context.WithTimeout(connCtx, frameWriteTimeout)
		defer cancel()
		return ws.Write(writeCtx, websocket.MessageText, payload)
	}

	transport := &http.Transport{
		Proxy:               nil,
		DisableCompression:  true,
		DialContext:         (&net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
		ForceAttemptHTTP2:   false,
		MaxIdleConns:        64,
		MaxIdleConnsPerHost: 16,
		IdleConnTimeout:     90 * time.Second,
	}
	client := &http.Client{
		Transport: transport,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	local := &upstreamAuth{
		upstreamToken: strings.TrimSpace(cfg.UpstreamToken),
		auth:          newLocalAuth(upstream, client),
	}

	var pingWg sync.WaitGroup
	pingWg.Add(1)
	go func() {
		defer pingWg.Done()
		ticker := time.NewTicker(pingInterval)
		defer ticker.Stop()
		for {
			select {
			case <-connCtx.Done():
				return
			case <-ticker.C:
				pingCtx, cancel := context.WithTimeout(connCtx, pingTimeout)
				err := ws.Ping(pingCtx)
				cancel()
				if err != nil {
					cancelConn()
					ws.CloseNow()
					return
				}
			}
		}
	}()

	var mu sync.Mutex
	requests := make(map[string]context.CancelFunc)
	var wg sync.WaitGroup
	defer func() {
		cancelConn()
		mu.Lock()
		for _, cancel := range requests {
			cancel()
		}
		mu.Unlock()
		wg.Wait()
		transport.CloseIdleConnections()
		ws.CloseNow()
		pingWg.Wait()
	}()

	for {
		typ, data, err := ws.Read(connCtx)
		if err != nil {
			return err
		}
		if typ != websocket.MessageText {
			continue
		}
		var f frame
		if json.Unmarshal(data, &f) != nil {
			continue
		}
		switch f.Type {
		case frameRequest:
			if f.ID == "" {
				continue
			}
			reqCtx, cancel := context.WithCancel(connCtx)
			mu.Lock()
			requests[f.ID] = cancel
			mu.Unlock()
			wg.Add(1)
			go func(f frame, reqCtx context.Context) {
				defer wg.Done()
				defer func() {
					mu.Lock()
					delete(requests, f.ID)
					mu.Unlock()
					cancel()
				}()
				serveUpstream(connCtx, reqCtx, upstream, f, client, local, send, logger)
			}(f, reqCtx)
		case frameCancel:
			mu.Lock()
			cancel := requests[f.ID]
			mu.Unlock()
			if cancel != nil {
				cancel()
			}
		}
	}
}

// upstreamAuth carries the local MCP credentials a relay-authenticated
// request needs once the connector has consumed the relay's own token.
type upstreamAuth struct {
	upstreamToken string
	auth          *localAuth
}

func serveUpstream(connCtx, reqCtx context.Context, upstream string, f frame, client *http.Client, local *upstreamAuth, send func(frame) error, logger *log.Logger) {
	fail := func(message string) {
		_ = send(frame{Type: frameError, ID: f.ID, Status: http.StatusBadGateway, Message: message})
	}
	path := f.Path
	if path == "" {
		path = "/"
	}
	if !strings.HasPrefix(path, "/") {
		fail("invalid request path")
		return
	}
	target := upstream + path
	if f.RawQuery != "" {
		target += "?" + f.RawQuery
	}
	gateway := strings.TrimSpace(f.Headers.Get("X-Rta-Relay-Session")) != ""
	scheme := f.Scheme
	if scheme != "http" && scheme != "https" {
		scheme = "https"
	}
	// resource mirrors the OAuth resource identifier the local MCP server
	// derives from the relayed request (public scheme, Host and endpoint
	// path). The local server binds its tokens to it, so the connector's own
	// local authorization requests must use the same value.
	resource := ""
	if gateway && f.Host != "" {
		resource = scheme + "://" + f.Host
		if path != "/" {
			resource += path
		}
	}
	buildRequest := func(bearer string) (*http.Request, error) {
		var body io.Reader = http.NoBody
		if len(f.Body) > 0 || (f.Method != http.MethodGet && f.Method != http.MethodHead && f.Method != http.MethodDelete) {
			body = bytes.NewReader(f.Body)
		}
		req, err := http.NewRequestWithContext(reqCtx, f.Method, target, body)
		if err != nil {
			return nil, err
		}
		if f.Host != "" {
			req.Host = f.Host
		}
		for key, values := range stripHopByHop(f.Headers) {
			canonical := http.CanonicalHeaderKey(key)
			switch canonical {
			case "X-Forwarded-For", "X-Real-Ip", "X-Forwarded-Proto", "X-Forwarded-Host", "X-Rta-Relay-Session":
				continue
			case "Authorization":
				if gateway {
					continue
				}
			}
			for _, value := range values {
				req.Header.Add(canonical, value)
			}
		}
		req.Header.Set("X-Forwarded-Proto", scheme)
		if f.Host != "" {
			req.Header.Set("X-Forwarded-Host", f.Host)
		}
		if clientIP := hostWithoutPort(f.RemoteAddr); clientIP != "" {
			req.Header.Set("X-Forwarded-For", clientIP)
			req.Header.Set("X-Real-IP", clientIP)
		}
		if bearer != "" {
			req.Header.Set("Authorization", "Bearer "+bearer)
		}
		return req, nil
	}

	bearer := ""
	if gateway && local != nil {
		if local.upstreamToken != "" {
			bearer = local.upstreamToken
		} else if local.auth != nil {
			bearer = local.auth.cached(resource)
		}
	}
	var resp *http.Response
	for attempt := 0; attempt < 2; attempt++ {
		req, err := buildRequest(bearer)
		if err != nil {
			fail("invalid upstream request")
			return
		}
		resp, err = client.Do(req)
		if err != nil {
			if reqCtx.Err() != nil || connCtx.Err() != nil {
				return
			}
			logger.Printf("mcptunnel: request %s %s failed: %v", f.Method, path, err)
			fail("upstream unavailable")
			return
		}
		if attempt == 0 && gateway && local != nil && local.upstreamToken == "" && local.auth != nil && resp.StatusCode == http.StatusUnauthorized {
			_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 16<<10))
			resp.Body.Close()
			token, authErr := local.auth.bearer(reqCtx, bearer, resource)
			if authErr != nil {
				if reqCtx.Err() != nil || connCtx.Err() != nil {
					return
				}
				logger.Printf("mcptunnel: local MCP authentication failed: %v", authErr)
				fail("local MCP authentication failed")
				return
			}
			bearer = token
			continue
		}
		break
	}
	defer resp.Body.Close()
	if err := send(frame{Type: frameResponse, ID: f.ID, Status: resp.StatusCode, Headers: stripHopByHop(resp.Header)}); err != nil {
		return
	}
	buffer := make([]byte, FrameChunkBytes)
	for {
		n, readErr := resp.Body.Read(buffer)
		if n > 0 {
			chunk := append([]byte(nil), buffer[:n]...)
			if err := send(frame{Type: frameBody, ID: f.ID, Data: chunk}); err != nil {
				return
			}
		}
		if readErr != nil {
			if readErr != io.EOF && reqCtx.Err() == nil && connCtx.Err() == nil {
				logger.Printf("mcptunnel: upstream response read stopped: %v", readErr)
			}
			_ = send(frame{Type: frameBody, ID: f.ID, EOF: true})
			return
		}
		if reqCtx.Err() != nil {
			_ = send(frame{Type: frameBody, ID: f.ID, EOF: true})
			return
		}
	}
}

func hostWithoutPort(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if host, _, err := net.SplitHostPort(raw); err == nil {
		return strings.Trim(host, "[]")
	}
	return strings.Trim(raw, "[]")
}
