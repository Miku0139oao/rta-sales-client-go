package main

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"io"
	"log"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Miku0139oao/rta-sales-client-go/internal/mcptunnel"
)

func noEnv(string) string { return "" }

func envMap(values map[string]string) func(string) string {
	return func(key string) string { return values[key] }
}

func TestParseFlagsValidation(t *testing.T) {
	valid, err := parseFlags([]string{"--tunnel-domain", "mcp.example.com"}, noEnv, io.Discard)
	if err != nil {
		t.Fatalf("minimal flags: %v", err)
	}
	if valid.Listen != defaultListen || valid.PublicScheme != "https" || valid.MaxTunnels != mcptunnel.DefaultMaxTunnels || valid.MaxTunnelsPerIP != mcptunnel.DefaultMaxTunnelsPerIP || valid.MaxInflight != mcptunnel.DefaultMaxInflight {
		t.Errorf("defaults not applied: %+v", valid)
	}

	withCDN, err := parseFlags([]string{"--tunnel-domain", "MCP.Example.com", "--cdn", "Cloudflare", "--trusted-proxies", "10.0.0.0/8"}, noEnv, io.Discard)
	if err != nil {
		t.Fatalf("cdn flags: %v", err)
	}
	if withCDN.TunnelDomain != "mcp.example.com" || withCDN.CDN != "cloudflare" {
		t.Errorf("normalization failed: %+v", withCDN)
	}
	proxies, err := withCDN.trustedProxies()
	if err != nil {
		t.Fatalf("trustedProxies: %v", err)
	}
	if len(proxies) != len(mcptunnel.CloudflarePrefixStrings)+1 {
		t.Errorf("trusted proxies = %d, want %d", len(proxies), len(mcptunnel.CloudflarePrefixStrings)+1)
	}

	pathMode, err := parseFlags([]string{"--public-host", "MCP.Rtasales.com"}, noEnv, io.Discard)
	if err != nil {
		t.Fatalf("public-host flags: %v", err)
	}
	if pathMode.PublicHost != "mcp.rtasales.com" || pathMode.TunnelDomain != "" {
		t.Errorf("public-host normalization failed: %+v", pathMode)
	}
	if bare, err := parseFlags(nil, noEnv, io.Discard); err != nil || bare.PublicHost != "" {
		t.Errorf("flags without tunnel-domain/public-host should be valid: %+v, %v", bare, err)
	}

	fromEnv, err := parseFlags(nil, envMap(map[string]string{
		"RTA_RELAY_PUBLIC_HOST":        "mcp.example.com",
		"RTA_RELAY_TUNNEL_DOMAIN":      "mcp.example.com",
		"RTA_RELAY_LISTEN":             "0.0.0.0:9443",
		"RTA_RELAY_TLS_CERT":           "cert.pem",
		"RTA_RELAY_TLS_KEY":            "key.pem",
		"RTA_RELAY_CDN":                "cloudflare",
		"RTA_RELAY_CONNECT_KEY":        "connector-shared-key-123",
		"RTA_RELAY_ADMIN_TOKEN":        "admin-token-0123456789abcdef",
		"RTA_RELAY_MAX_TUNNELS":        "12",
		"RTA_RELAY_MAX_TUNNELS_PER_IP": "6",
		"RTA_RELAY_MAX_INFLIGHT":       "4",
	}), io.Discard)
	if err != nil {
		t.Fatalf("env flags: %v", err)
	}
	if fromEnv.Listen != "0.0.0.0:9443" || fromEnv.TLSCert != "cert.pem" || fromEnv.ConnectKey != "connector-shared-key-123" || fromEnv.AdminToken != "admin-token-0123456789abcdef" || fromEnv.MaxTunnels != 12 || fromEnv.MaxTunnelsPerIP != 6 || fromEnv.MaxInflight != 4 || fromEnv.PublicHost != "mcp.example.com" {
		t.Errorf("env values not applied: %+v", fromEnv)
	}

	overridden, err := parseFlags([]string{"--max-tunnels", "3"}, envMap(map[string]string{
		"RTA_RELAY_TUNNEL_DOMAIN": "mcp.example.com",
		"RTA_RELAY_MAX_TUNNELS":   "12",
	}), io.Discard)
	if err != nil || overridden.MaxTunnels != 3 {
		t.Errorf("explicit flag should override env: %+v, %v", overridden, err)
	}

	invalid := [][]string{
		{"--tunnel-domain", "https://mcp.example.com"},            // not a domain
		{"--public-host", "https://mcp.example.com"},              // not a bare host
		{"--public-host", "mcp.example.com/path"},                 // path not allowed
		{"--tunnel-domain", "mcp.example.com", "--tls-cert", "c"}, // cert without key
		{"--tunnel-domain", "mcp.example.com", "--tls-key", "k"},  // key without cert
		{"--tunnel-domain", "mcp.example.com", "--cdn", "akamai"}, // unknown cdn
		{"--tunnel-domain", "mcp.example.com", "--connect-key", "short"},
		{"--tunnel-domain", "mcp.example.com", "--admin-token", "too-short"},
		{"--tunnel-domain", "mcp.example.com", "--admin-token", "admin token with spaces 0123456789"},
		{"--tunnel-domain", "mcp.example.com", "--trusted-proxies", "bogus"},
		{"--tunnel-domain", "mcp.example.com", "--listen", "nope"},
		{"--tunnel-domain", "mcp.example.com", "--max-tunnels", "0"},
		{"--tunnel-domain", "mcp.example.com", "--max-tunnels-per-ip", "0"},
		{"--tunnel-domain", "mcp.example.com", "extra"},
		// Plain HTTP on a non-loopback address needs TLS or explicit opt-in.
		{"--tunnel-domain", "mcp.example.com", "--listen", "0.0.0.0:8790"},
	}
	for _, args := range invalid {
		if opts, err := parseFlags(args, noEnv, io.Discard); err == nil {
			t.Errorf("parseFlags(%q) accepted: %+v", args, opts)
		}
	}

	if _, err := parseFlags([]string{"--tunnel-domain", "mcp.example.com", "--listen", "0.0.0.0:8790", "--allow-plain-http"}, noEnv, io.Discard); err != nil {
		t.Errorf("--allow-plain-http should permit non-loopback plain HTTP: %v", err)
	}
}

func TestHelpIsNotAnError(t *testing.T) {
	var buf bytes.Buffer
	_, err := parseFlags([]string{"--help"}, noEnv, &buf)
	if err == nil || !strings.Contains(err.Error(), "flag: help requested") {
		t.Fatalf("--help err = %v", err)
	}
	if !strings.Contains(buf.String(), "-tunnel-domain") {
		t.Errorf("help output missing flags: %s", buf.String())
	}
}

func TestLoopbackListenHost(t *testing.T) {
	for _, host := range []string{"127.0.0.1", "127.0.0.2", "::1", "localhost"} {
		if !isLoopbackListenHost(host) {
			t.Errorf("isLoopbackListenHost(%q) = false, want true", host)
		}
	}
	for _, host := range []string{"", "0.0.0.0", "::", "192.168.1.10", "example.com"} {
		if isLoopbackListenHost(host) {
			t.Errorf("isLoopbackListenHost(%q) = true, want false", host)
		}
	}
}

func TestPlainHTTPLoopbackServer(t *testing.T) {
	opts, err := parseFlags([]string{"--tunnel-domain", "mcp.test"}, noEnv, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	opts.Listen = "127.0.0.1:0"
	server, relay, err := newRelayServer(opts, log.New(io.Discard, "", 0))
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = relay.Close()
		_ = server.Close()
	}()
	if server.TLSConfig != nil {
		t.Fatal("plain HTTP server should not configure TLS")
	}
	listener, err := net.Listen("tcp", opts.Listen)
	if err != nil {
		t.Fatal(err)
	}
	go func() { _ = server.Serve(listener) }()
	defer listener.Close()

	resp, err := http.Get("http://" + listener.Addr().String() + "/api/health")
	if err != nil {
		t.Fatalf("health request: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("health status = %d", resp.StatusCode)
	}
}

func writeSelfSignedCert(t *testing.T, dir string) (certPath, keyPath string, pool *x509.CertPool) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 120))
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{
		SerialNumber:          serial,
		Subject:               pkix.Name{CommonName: "mcp.test"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(24 * time.Hour),
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
		DNSNames:              []string{"mcp.test", "abc.mcp.test"},
		IPAddresses:           []net.IP{net.ParseIP("127.0.0.1")},
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	keyDER, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER})
	certPath = filepath.Join(dir, "cert.pem")
	keyPath = filepath.Join(dir, "key.pem")
	if err := os.WriteFile(certPath, certPEM, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(keyPath, keyPEM, 0o600); err != nil {
		t.Fatal(err)
	}
	pool = x509.NewCertPool()
	if !pool.AppendCertsFromPEM(certPEM) {
		t.Fatal("failed to add test certificate to pool")
	}
	return certPath, keyPath, pool
}

func TestTLSServerEndToEnd(t *testing.T) {
	dir := t.TempDir()
	certPath, keyPath, pool := writeSelfSignedCert(t, dir)

	opts, err := parseFlags([]string{
		"--listen", "127.0.0.1:0",
		"--tunnel-domain", "mcp.test",
		"--tls-cert", certPath,
		"--tls-key", keyPath,
	}, noEnv, io.Discard)
	if err != nil {
		t.Fatalf("flags: %v", err)
	}
	server, relay, err := newRelayServer(opts, log.New(io.Discard, "", 0))
	if err != nil {
		t.Fatalf("newRelayServer: %v", err)
	}
	defer func() {
		_ = relay.Close()
		_ = server.Close()
	}()
	if server.TLSConfig == nil {
		t.Fatal("TLSConfig missing")
	}
	if server.TLSConfig.MinVersion != tls.VersionTLS12 {
		t.Errorf("MinVersion = %x, want TLS 1.2", server.TLSConfig.MinVersion)
	}
	if len(server.TLSConfig.Certificates) != 1 {
		t.Fatalf("Certificates = %d, want 1", len(server.TLSConfig.Certificates))
	}

	listener, err := net.Listen("tcp", opts.Listen)
	if err != nil {
		t.Fatal(err)
	}
	serveErr := make(chan error, 1)
	go func() { serveErr <- server.ServeTLS(listener, "", "") }()
	t.Cleanup(func() {
		_ = relay.Close()
		_ = server.Close()
		select {
		case err := <-serveErr:
			if err != nil && err != http.ErrServerClosed {
				t.Errorf("ServeTLS: %v", err)
			}
		case <-time.After(5 * time.Second):
			t.Errorf("TLS server did not stop")
		}
	})

	addr := listener.Addr().String()
	baseURL := "https://" + addr
	client := &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: pool}}}

	// Old TLS versions must be refused.
	oldTLS := &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: pool, MaxVersion: tls.VersionTLS11}}}
	if resp, err := oldTLS.Get(baseURL + "/api/health"); err == nil {
		resp.Body.Close()
		t.Fatal("TLS 1.1 client unexpectedly connected")
	}

	// Plain HTTP against the TLS port must not produce a tunnel.
	plainResp, err := http.Get("http://" + addr + "/api/health")
	if err == nil {
		plainResp.Body.Close()
		if plainResp.StatusCode == http.StatusOK {
			t.Fatal("plain HTTP succeeded against TLS listener")
		}
	}

	healthResp, err := client.Get(baseURL + "/api/health")
	if err != nil {
		t.Fatalf("HTTPS health: %v", err)
	}
	healthBody, _ := io.ReadAll(healthResp.Body)
	healthResp.Body.Close()
	if healthResp.StatusCode != http.StatusOK || !strings.Contains(string(healthBody), `"ok":true`) {
		t.Fatalf("health: status=%d body=%s", healthResp.StatusCode, healthBody)
	}
	if healthResp.TLS == nil || healthResp.TLS.Version < tls.VersionTLS12 {
		t.Fatalf("health connection TLS = %+v", healthResp.TLS)
	}

	// A connector dials the relay over wss and serves a local MCP upstream.
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("X-Forwarded-Proto"); got != "https" {
			t.Errorf("upstream X-Forwarded-Proto = %q, want https", got)
		}
		if r.Host != "abc.mcp.test" {
			t.Errorf("upstream Host = %q, want abc.mcp.test", r.Host)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"ok":true}`)
	}))
	defer upstream.Close()

	ready := make(chan string, 1)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- mcptunnel.Run(ctx, mcptunnel.ClientConfig{
			RelayURL:   baseURL,
			TunnelID:   "abc",
			Secret:     "secret-0123456789abcdef",
			Upstream:   upstream.URL,
			HTTPClient: client,
			Logger:     log.New(io.Discard, "", 0),
			OnReady:    func(origin string) { ready <- origin },
		})
	}()
	t.Cleanup(func() {
		cancel()
		select {
		case <-done:
		case <-time.After(10 * time.Second):
			t.Errorf("connector did not stop")
		}
	})
	select {
	case origin := <-ready:
		if origin != "https://abc.mcp.test" {
			t.Fatalf("ready origin = %q, want https://abc.mcp.test", origin)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("connector never became ready over wss")
	}

	req, err := http.NewRequest(http.MethodPost, baseURL+"/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"initialize"}`))
	if err != nil {
		t.Fatal(err)
	}
	req.Host = "abc.mcp.test"
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("public TLS request: %v", err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || string(body) != `{"ok":true}` {
		t.Fatalf("public TLS request: status=%d body=%q", resp.StatusCode, body)
	}
	if resp.Header.Get("Strict-Transport-Security") == "" {
		t.Error("Strict-Transport-Security missing on https tunnel response")
	}
}

func TestNewRelayServerRejectsMissingCertificate(t *testing.T) {
	opts, err := parseFlags([]string{
		"--tunnel-domain", "mcp.test",
		"--tls-cert", filepath.Join(t.TempDir(), "missing.pem"),
		"--tls-key", filepath.Join(t.TempDir(), "missing-key.pem"),
	}, noEnv, io.Discard)
	if err != nil {
		t.Fatalf("flags: %v", err)
	}
	if _, relay, err := newRelayServer(opts, log.New(io.Discard, "", 0)); err == nil {
		_ = relay.Close()
		t.Fatal("newRelayServer accepted missing certificate files")
	}
}

func TestHealthJSONShape(t *testing.T) {
	opts, err := parseFlags([]string{"--tunnel-domain", "mcp.test"}, noEnv, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	opts.Listen = "127.0.0.1:0"
	server, relay, err := newRelayServer(opts, log.New(io.Discard, "", 0))
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = relay.Close()
		_ = server.Close()
	}()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "http://relay.example.com/api/health", nil)
	server.Handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	var payload map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("health JSON: %v", err)
	}
	if payload["ok"] != true {
		t.Errorf("health payload = %v", payload)
	}
}
