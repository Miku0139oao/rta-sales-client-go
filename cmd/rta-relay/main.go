// Command rta-relay is the public side of the RTA MCP tunnel.
//
// Local connectors (rta-tunnel) dial out to this server over WebSocket and
// receive forwarded MCP HTTP requests for <tunnel-id>.<tunnel-domain>. The
// relay is meant to sit behind a CDN such as Cloudflare that terminates TLS
// and forwards the per-tunnel hostnames; alternatively it can terminate TLS
// itself with --tls-cert/--tls-key.
package main

import (
	"context"
	"crypto/tls"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/Miku0139oao/rta-sales-client-go/internal/mcptunnel"
)

const (
	defaultListen      = "127.0.0.1:8790"
	minConnectKeyBytes = 16
	minAdminTokenBytes = 24
)

type options struct {
	Listen          string
	PublicHost      string
	TunnelDomain    string
	PublicScheme    string
	TLSCert         string
	TLSKey          string
	CDN             string
	TrustedProxies  string
	ConnectKey      string
	AdminToken      string
	MaxTunnels      int
	MaxTunnelsPerIP int
	MaxInflight     int
	StateFile       string
	AllowPlainHTTP  bool
}

func envOrDefault(getenv func(string) string, key, fallback string) string {
	if value := strings.TrimSpace(getenv(key)); value != "" {
		return value
	}
	return fallback
}

func parseFlags(args []string, getenv func(string) string, output io.Writer) (options, error) {
	var opts options
	fs := flag.NewFlagSet("rta-relay", flag.ContinueOnError)
	fs.SetOutput(output)
	fs.StringVar(&opts.Listen, "listen", envOrDefault(getenv, "RTA_RELAY_LISTEN", defaultListen), "listen address for the relay (behind a CDN or TLS terminator, keep it on loopback)")
	fs.StringVar(&opts.PublicHost, "public-host", envOrDefault(getenv, "RTA_RELAY_PUBLIC_HOST", ""), "shared public host[:port] serving every tunnel at https://<public-host>/mcp with OAuth pairing-code login (e.g. mcp.rtasales.com; when empty the connector handshake Host is used)")
	fs.StringVar(&opts.TunnelDomain, "tunnel-domain", envOrDefault(getenv, "RTA_RELAY_TUNNEL_DOMAIN", ""), "legacy host-per-tunnel DNS suffix, e.g. mcp.example.com serves tunnel abc at https://abc.mcp.example.com/ (optional; ignored when --public-host is set)")
	fs.StringVar(&opts.PublicScheme, "public-scheme", envOrDefault(getenv, "RTA_RELAY_PUBLIC_SCHEME", ""), "scheme used in public tunnel URLs and X-Forwarded-Proto (https or http; default https)")
	fs.StringVar(&opts.TLSCert, "tls-cert", envOrDefault(getenv, "RTA_RELAY_TLS_CERT", ""), "PEM certificate chain for serving HTTPS/WSS directly")
	fs.StringVar(&opts.TLSKey, "tls-key", envOrDefault(getenv, "RTA_RELAY_TLS_KEY", ""), "PEM private key for --tls-cert")
	fs.StringVar(&opts.CDN, "cdn", envOrDefault(getenv, "RTA_RELAY_CDN", ""), "CDN in front of the relay: cloudflare (trusts Cloudflare edge ranges) or empty")
	fs.StringVar(&opts.TrustedProxies, "trusted-proxies", envOrDefault(getenv, "RTA_RELAY_TRUSTED_PROXIES", ""), "extra trusted proxy CIDRs (comma separated) whose forwarded headers are honored")
	fs.StringVar(&opts.ConnectKey, "connect-key", envOrDefault(getenv, "RTA_RELAY_CONNECT_KEY", ""), "shared key connectors must send as X-Relay-Key (optional; 16+ characters)")
	fs.StringVar(&opts.AdminToken, "admin-token", envOrDefault(getenv, "RTA_RELAY_ADMIN_TOKEN", ""), "bearer token for the /admin dashboard and JSON API (optional; 24+ characters; admin disabled when empty)")
	fs.IntVar(&opts.MaxTunnels, "max-tunnels", envInt(getenv, "RTA_RELAY_MAX_TUNNELS", mcptunnel.DefaultMaxTunnels), "maximum registered tunnels")
	fs.IntVar(&opts.MaxTunnelsPerIP, "max-tunnels-per-ip", envInt(getenv, "RTA_RELAY_MAX_TUNNELS_PER_IP", mcptunnel.DefaultMaxTunnelsPerIP), "maximum registered tunnels owned by one client IP")
	fs.IntVar(&opts.MaxInflight, "max-inflight", envInt(getenv, "RTA_RELAY_MAX_INFLIGHT", mcptunnel.DefaultMaxInflight), "maximum concurrent forwarded requests per tunnel")
	fs.StringVar(&opts.StateFile, "state-file", envOrDefault(getenv, "RTA_RELAY_STATE_FILE", ""), "file to persist OAuth dynamic clients and tokens across restarts (optional; in-memory when empty)")
	fs.BoolVar(&opts.AllowPlainHTTP, "allow-plain-http", envBool(getenv, "RTA_RELAY_ALLOW_PLAIN_HTTP", false), "allow serving plain HTTP on a non-loopback address (not recommended; without TLS or a CDN, client secrets cross the network in clear text)")
	if err := fs.Parse(args); err != nil {
		return options{}, err
	}
	if fs.NArg() > 0 {
		return options{}, fmt.Errorf("unexpected argument %q", fs.Arg(0))
	}
	normalized, err := opts.validate()
	if err != nil {
		return options{}, err
	}
	return normalized, nil
}

func envInt(getenv func(string) string, key string, fallback int) int {
	value := strings.TrimSpace(getenv(key))
	if value == "" {
		return fallback
	}
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return fallback
	}
	return parsed
}

func envBool(getenv func(string) string, key string, fallback bool) bool {
	value := strings.TrimSpace(getenv(key))
	if value == "" {
		return fallback
	}
	parsed, err := strconv.ParseBool(value)
	if err != nil {
		return fallback
	}
	return parsed
}

func (o options) validate() (options, error) {
	o.Listen = strings.TrimSpace(o.Listen)
	if o.Listen == "" {
		o.Listen = defaultListen
	}
	if _, _, err := net.SplitHostPort(o.Listen); err != nil {
		return options{}, fmt.Errorf("invalid --listen %q: %w", o.Listen, err)
	}
	o.PublicHost = strings.ToLower(strings.TrimSpace(o.PublicHost))
	if o.PublicHost != "" && !validPublicHost(o.PublicHost) {
		return options{}, fmt.Errorf("invalid --public-host %q: use a host[:port] such as mcp.example.com", o.PublicHost)
	}
	o.TunnelDomain = strings.ToLower(strings.TrimSpace(o.TunnelDomain))
	if o.TunnelDomain != "" && !mcptunnel.ValidateTunnelDomain(o.TunnelDomain) {
		return options{}, fmt.Errorf("invalid --tunnel-domain %q: use a lowercase DNS name such as mcp.example.com", o.TunnelDomain)
	}
	o.TLSCert = strings.TrimSpace(o.TLSCert)
	o.TLSKey = strings.TrimSpace(o.TLSKey)
	if (o.TLSCert == "") != (o.TLSKey == "") {
		return options{}, errors.New("--tls-cert and --tls-key must be set together")
	}
	o.CDN = strings.ToLower(strings.TrimSpace(o.CDN))
	switch o.CDN {
	case "", "none":
		o.CDN = ""
	case "cloudflare":
	default:
		return options{}, fmt.Errorf("unsupported --cdn %q (supported: cloudflare)", o.CDN)
	}
	o.PublicScheme = strings.ToLower(strings.TrimSpace(o.PublicScheme))
	if o.PublicScheme == "" {
		o.PublicScheme = "https"
	}
	if o.PublicScheme != "https" && o.PublicScheme != "http" {
		return options{}, fmt.Errorf("invalid --public-scheme %q: use https or http", o.PublicScheme)
	}
	if o.ConnectKey = strings.TrimSpace(o.ConnectKey); o.ConnectKey != "" {
		if len(o.ConnectKey) < minConnectKeyBytes {
			return options{}, fmt.Errorf("--connect-key must be at least %d characters", minConnectKeyBytes)
		}
		if strings.ContainsAny(o.ConnectKey, " \t\r\n") {
			return options{}, errors.New("--connect-key must not contain whitespace")
		}
	}
	if o.AdminToken = strings.TrimSpace(o.AdminToken); o.AdminToken != "" {
		if len(o.AdminToken) < minAdminTokenBytes {
			return options{}, fmt.Errorf("--admin-token must be at least %d characters", minAdminTokenBytes)
		}
		if strings.ContainsAny(o.AdminToken, " \t\r\n") {
			return options{}, errors.New("--admin-token must not contain whitespace")
		}
	}
	if _, err := o.trustedProxies(); err != nil {
		return options{}, fmt.Errorf("--trusted-proxies: %w", err)
	}
	if o.MaxTunnels <= 0 {
		return options{}, errors.New("--max-tunnels must be positive")
	}
	if o.MaxTunnelsPerIP <= 0 {
		return options{}, errors.New("--max-tunnels-per-ip must be positive")
	}
	if o.MaxInflight <= 0 {
		return options{}, errors.New("--max-inflight must be positive")
	}
	host, _, err := net.SplitHostPort(o.Listen)
	if err != nil {
		return options{}, fmt.Errorf("invalid --listen %q: %w", o.Listen, err)
	}
	if o.TLSCert == "" && !isLoopbackListenHost(host) && !o.AllowPlainHTTP {
		return options{}, fmt.Errorf("refusing to serve plain HTTP on non-loopback address %q: provide --tls-cert/--tls-key, bind loopback behind a CDN/TLS proxy, or pass --allow-plain-http", host)
	}
	return o, nil
}

func validPublicHost(raw string) bool {
	if raw == "" || len(raw) > 253 || strings.ContainsAny(raw, "/\\?#@ \t\r\n") {
		return false
	}
	u, err := url.Parse("https://" + raw)
	return err == nil && u.Host == raw && u.Hostname() != "" && u.Path == "" && u.User == nil
}

func isLoopbackListenHost(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(strings.Trim(host, "[]"))
	return ip != nil && ip.IsLoopback()
}

func (o options) trustedProxies() ([]netip.Prefix, error) {
	var trusted []netip.Prefix
	if o.CDN == "cloudflare" {
		trusted = append(trusted, mcptunnel.CloudflareTrustedProxies()...)
	}
	extra, err := mcptunnel.ParseTrustedProxies(o.TrustedProxies)
	if err != nil {
		return nil, err
	}
	return append(trusted, extra...), nil
}

func main() {
	logger := log.New(os.Stderr, "", log.LstdFlags)
	opts, err := parseFlags(os.Args[1:], os.Getenv, os.Stderr)
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return
		}
		fmt.Fprintln(os.Stderr, "rta-relay:", err)
		os.Exit(2)
	}
	if err := run(opts, logger); err != nil {
		logger.Fatalf("rta-relay: %v", err)
	}
}

func run(opts options, logger *log.Logger) error {
	server, relay, err := newRelayServer(opts, logger)
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	serveErr := make(chan error, 1)
	go func() {
		if opts.TLSCert != "" {
			serveErr <- server.ListenAndServeTLS("", "")
		} else {
			serveErr <- server.ListenAndServe()
		}
	}()

	transport := "plain http"
	if opts.TLSCert != "" {
		transport = "https (TLS)"
	}
	logger.Printf("rta-relay: listening on %s [%s], tunnel domain=%s, cdn=%s", opts.Listen, transport, opts.TunnelDomain, opts.CDN)
	if opts.AdminToken != "" {
		logger.Printf("rta-relay: admin dashboard enabled at /admin (bearer token required)")
	}

	select {
	case <-ctx.Done():
		logger.Printf("rta-relay: shutting down")
	case err := <-serveErr:
		_ = relay.Close()
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return nil
	}

	_ = relay.Close()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// newRelayServer builds the HTTP server (including TLS configuration when
// certificates are given) around a fresh mcptunnel.Relay.
func newRelayServer(opts options, logger *log.Logger) (*http.Server, *mcptunnel.Relay, error) {
	if logger == nil {
		logger = log.New(io.Discard, "", 0)
	}
	proxies, err := opts.trustedProxies()
	if err != nil {
		return nil, nil, fmt.Errorf("--trusted-proxies: %w", err)
	}
	relay := mcptunnel.NewRelay(mcptunnel.RelayConfig{
		PublicHost:      opts.PublicHost,
		TunnelDomain:    opts.TunnelDomain,
		PublicScheme:    opts.PublicScheme,
		ConnectKey:      opts.ConnectKey,
		AdminToken:      opts.AdminToken,
		TrustedProxies:  proxies,
		MaxTunnels:      opts.MaxTunnels,
		MaxTunnelsPerIP: opts.MaxTunnelsPerIP,
		MaxInflight:     opts.MaxInflight,
		StateFile:       opts.StateFile,
		Logger:          logger,
	})
	server := &http.Server{
		Addr:              opts.Listen,
		Handler:           relay.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
		MaxHeaderBytes:    1 << 20,
		ErrorLog:          logger,
	}
	if opts.TLSCert != "" {
		cert, err := tls.LoadX509KeyPair(opts.TLSCert, opts.TLSKey)
		if err != nil {
			_ = relay.Close()
			return nil, nil, fmt.Errorf("load TLS certificate: %w", err)
		}
		server.TLSConfig = &tls.Config{
			MinVersion:   tls.VersionTLS12,
			Certificates: []tls.Certificate{cert},
		}
	}
	return server, relay, nil
}
