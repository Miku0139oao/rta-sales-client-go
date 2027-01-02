// Package mcptunnel implements a public MCP tunnel: a relay server reachable
// through a CDN/TLS forwards HTTP requests over a single outbound WebSocket
// connection to a connector running next to the local MCP server.
//
// In shared mode every connector is published at the same public MCP URL
// (https://<relay-host>/mcp). The relay runs the OAuth 2.1 authorization
// server for that URL: on the login/consent page the user enters a connected
// session's pairing code (sessions are matched by code and are never listed),
// and access tokens issued afterwards route MCP requests to that connector.
// A legacy host-per-tunnel mode (<tunnel-id>.<tunnel-domain>) is still
// available for relays configured with only a tunnel domain.
package mcptunnel

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base32"
	"encoding/base64"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode"
)

const (
	// MaxRequestBodyBytes bounds a forwarded request body (MCP JSON-RPC
	// messages and OAuth form posts are small).
	MaxRequestBodyBytes = 4 << 20
	// MaxMessageBytes bounds one WebSocket message. Bodies are base64 encoded
	// in JSON frames, so this leaves headroom above MaxRequestBodyBytes.
	MaxMessageBytes = 8 << 20
	// FrameChunkBytes is the size of one streamed response body frame.
	FrameChunkBytes = 32 << 10
	// DefaultMaxTunnels caps concurrently registered tunnels.
	DefaultMaxTunnels = 1024
	// DefaultMaxTunnelsPerIP caps concurrently registered tunnels owned by one
	// client IP so a single source cannot exhaust a public relay's capacity.
	DefaultMaxTunnelsPerIP = 32
	// DefaultMaxInflight caps concurrent forwarded requests per tunnel.
	DefaultMaxInflight = 32
	// TunnelRetention keeps a disconnected tunnel's credentials so the same
	// connector can reconnect without re-registering.
	TunnelRetention = 10 * time.Minute

	frameWriteTimeout = 15 * time.Second
	connectReadyWait  = 15 * time.Second
	pingInterval      = 25 * time.Second
	pingTimeout       = 10 * time.Second
)

// frameType values of the relay <-> connector WebSocket protocol.
const (
	frameReady    = "ready"
	frameRequest  = "request"
	frameCancel   = "cancel"
	frameResponse = "response"
	frameBody     = "body"
	frameError    = "error"
)

// frame is one JSON WebSocket message exchanged between the relay and the
// local connector. Data and Body are []byte, which encoding/json renders as
// base64 strings.
type frame struct {
	Type string `json:"type"`

	ID         string      `json:"id,omitempty"`
	Method     string      `json:"method,omitempty"`
	Path       string      `json:"path,omitempty"`
	RawQuery   string      `json:"rawQuery,omitempty"`
	Host       string      `json:"host,omitempty"`
	Scheme     string      `json:"scheme,omitempty"`
	RemoteAddr string      `json:"remoteAddr,omitempty"`
	Headers    http.Header `json:"headers,omitempty"`
	Body       []byte      `json:"body,omitempty"`

	Status  int    `json:"status,omitempty"`
	Data    []byte `json:"data,omitempty"`
	EOF     bool   `json:"eof,omitempty"`
	Message string `json:"message,omitempty"`

	TunnelID  string `json:"tunnelId,omitempty"`
	PublicURL string `json:"publicUrl,omitempty"`
}

var tunnelIDPattern = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$`)

// ValidTunnelID reports whether id is a lowercase DNS label suitable as the
// public subdomain of a tunnel.
func ValidTunnelID(id string) bool {
	return tunnelIDPattern.MatchString(id)
}

// ValidSecret reports whether secret is an acceptable connector secret.
func ValidSecret(secret string) bool {
	if len(secret) < 16 || len(secret) > 256 {
		return false
	}
	for _, r := range secret {
		if r <= ' ' || r > '~' {
			return false
		}
	}
	return true
}

// GenerateTunnelCredentials returns a fresh DNS-safe tunnel ID and an
// unguessable connector secret.
func GenerateTunnelCredentials() (id, secret string, err error) {
	var idRaw [10]byte
	if _, err := rand.Read(idRaw[:]); err != nil {
		return "", "", err
	}
	var secretRaw [32]byte
	if _, err := rand.Read(secretRaw[:]); err != nil {
		return "", "", err
	}
	id = strings.ToLower(base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(idRaw[:]))
	return id, base64.RawURLEncoding.EncodeToString(secretRaw[:]), nil
}

// hashSecret derives the stored verifier for a connector secret.
func hashSecret(secret string) [32]byte {
	return sha256.Sum256([]byte(secret))
}

// sessionCodeAlphabet omits characters that are easy to confuse when typed
// from another screen (I, O, 0, 1).
const sessionCodeAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"

// SessionCodeFor derives the 8-character pairing code (shown as XXXX-XXXX) for
// a tunnel from its credentials. The connector presents it when it connects;
// the relay's OAuth login page asks for it, so only someone who can read the
// code on the local machine can authorize that session.
func SessionCodeFor(tunnelID, secret string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte("rta-session-code:" + tunnelID))
	sum := mac.Sum(nil)
	var b strings.Builder
	for i := 0; i < 8; i++ {
		b.WriteByte(sessionCodeAlphabet[int(sum[i])%len(sessionCodeAlphabet)])
	}
	raw := b.String()
	return raw[:4] + "-" + raw[4:]
}

// NormalizeSessionCode canonicalizes a connector- or user-supplied session
// code ("abcd efgh" -> "ABCD-EFGH") and returns "" when it is not a valid code.
func NormalizeSessionCode(raw string) string {
	raw = strings.ToUpper(strings.TrimSpace(raw))
	var b strings.Builder
	for _, r := range raw {
		if r == '-' || unicode.IsSpace(r) {
			continue
		}
		if !strings.ContainsRune(sessionCodeAlphabet, r) {
			return ""
		}
		b.WriteRune(r)
	}
	if b.Len() != 8 {
		return ""
	}
	digits := b.String()
	return digits[:4] + "-" + digits[4:]
}

func sessionCodeHash(normalized string) [32]byte {
	return sha256.Sum256([]byte(normalized))
}

// sanitizeSessionName trims the connector label to printable single-spaced
// text of at most 64 characters. The label is never shown on the login page.
func sanitizeSessionName(raw string) string {
	var b strings.Builder
	lastSpace := false
	count := 0
	for _, r := range strings.TrimSpace(raw) {
		if unicode.IsControl(r) || unicode.IsSpace(r) {
			r = ' '
		}
		if r == ' ' {
			if lastSpace || b.Len() == 0 {
				continue
			}
			lastSpace = true
		} else {
			lastSpace = false
		}
		if count >= 64 {
			break
		}
		b.WriteRune(r)
		count++
	}
	return strings.TrimSpace(b.String())
}

func secretMatches(hash [32]byte, secret string) bool {
	sum := hashSecret(secret)
	return subtle.ConstantTimeCompare(hash[:], sum[:]) == 1
}

// normalizeRelayURL validates a relay origin (https:// or wss://; plain
// http:// or ws:// only for loopback hosts) and returns the WebSocket scheme
// and origin without a trailing slash or path.
func normalizeRelayURL(raw string) (wsOrigin string, err error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", errors.New("relay URL is required (for example https://mcp.example.com)")
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return "", errors.New("invalid relay URL: expected https://host[:port] or wss://host[:port]")
	}
	if u.Path != "" && u.Path != "/" {
		return "", errors.New("invalid relay URL: expected an origin without a path")
	}
	if _, err := url.ParseRequestURI("/" + u.Host); err != nil {
		return "", errors.New("invalid relay URL host")
	}
	switch strings.ToLower(u.Scheme) {
	case "https":
		return "wss://" + u.Host, nil
	case "wss":
		return "wss://" + u.Host, nil
	case "http", "ws":
		host := u.Hostname()
		if !isLoopbackHost(host) {
			return "", errors.New("invalid relay URL: plain ws/http is only allowed for loopback relay hosts; use https:// or wss://")
		}
		return "ws://" + u.Host, nil
	default:
		return "", errors.New("invalid relay URL: expected https://host[:port] or wss://host[:port]")
	}
}

// normalizeUpstreamURL validates the local MCP HTTP upstream base URL.
func normalizeUpstreamURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return "", errors.New("invalid upstream URL: expected http://host[:port]")
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return "", errors.New("invalid upstream URL: expected http://host[:port]")
	}
	if u.Path != "" && u.Path != "/" {
		return "", errors.New("invalid upstream URL: expected an origin without a path")
	}
	return u.Scheme + "://" + u.Host, nil
}

func isLoopbackHost(host string) bool {
	if host == "" || strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// ValidateTunnelDomain validates the public suffix tunnels are served under.
func ValidateTunnelDomain(domain string) bool {
	domain = strings.TrimSpace(domain)
	if domain == "" || len(domain) > 253 || strings.ContainsAny(domain, "/:\\@ ") {
		return false
	}
	labels := strings.Split(domain, ".")
	for _, label := range labels {
		if !tunnelIDPattern.MatchString(label) {
			return false
		}
	}
	return true
}

var hopByHopHeaders = map[string]bool{
	"Connection":          true,
	"Proxy-Connection":    true,
	"Keep-Alive":          true,
	"Proxy-Authenticate":  true,
	"Proxy-Authorization": true,
	"Te":                  true,
	"Trailer":             true,
	"Transfer-Encoding":   true,
	"Upgrade":             true,
}

// stripHopByHop copies headers without hop-by-hop headers, Content-Length and
// Host. Connection-listed header names are removed as well.
func stripHopByHop(h http.Header) http.Header {
	out := make(http.Header, len(h))
	var connectionListed []string
	for key, values := range h {
		canonical := http.CanonicalHeaderKey(key)
		if canonical == "Connection" {
			for _, value := range values {
				for _, field := range strings.Split(value, ",") {
					if name := strings.TrimSpace(field); name != "" {
						connectionListed = append(connectionListed, http.CanonicalHeaderKey(name))
					}
				}
			}
			continue
		}
		if hopByHopHeaders[canonical] || canonical == "Content-Length" || canonical == "Host" {
			continue
		}
		out[canonical] = append([]string(nil), values...)
	}
	for _, name := range connectionListed {
		out.Del(name)
	}
	return out
}

// CloudflarePrefixStrings lists Cloudflare's published edge IP ranges
// (https://www.cloudflare.com/ips/). They are trusted only when the relay is
// deployed behind Cloudflare.
var CloudflarePrefixStrings = []string{
	"173.245.48.0/20", "103.21.244.0/22", "103.22.200.0/22", "103.31.4.0/22",
	"141.101.64.0/18", "108.162.192.0/18", "190.93.240.0/20", "188.114.96.0/20",
	"197.234.240.0/22", "198.41.128.0/17", "162.158.0.0/15", "104.16.0.0/13",
	"104.24.0.0/14", "172.64.0.0/13", "131.0.72.0/22",
	"2400:cb00::/32", "2606:4700::/32", "2803:f800::/32", "2405:b500::/32",
	"2405:8100::/32", "2a06:98c0::/29", "2c0f:f248::/32",
}

// CloudflareTrustedProxies returns Cloudflare's edge ranges as prefixes.
func CloudflareTrustedProxies() []netip.Prefix {
	out := make([]netip.Prefix, 0, len(CloudflarePrefixStrings))
	for _, raw := range CloudflarePrefixStrings {
		out = append(out, netip.MustParsePrefix(raw))
	}
	return out
}

// ParseTrustedProxies parses a comma-separated list of CIDR prefixes.
func ParseTrustedProxies(values string) ([]netip.Prefix, error) {
	var out []netip.Prefix
	for _, raw := range strings.Split(values, ",") {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}
		prefix, err := netip.ParsePrefix(raw)
		if err != nil {
			return nil, fmt.Errorf("invalid trusted proxy CIDR %q", raw)
		}
		out = append(out, prefix)
	}
	return out, nil
}

func peerAddr(r *http.Request) (netip.Addr, bool) {
	host := r.RemoteAddr
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	addr, err := netip.ParseAddr(host)
	if err != nil {
		return netip.Addr{}, false
	}
	return addr.Unmap(), true
}

func isTrusted(addr netip.Addr, trusted []netip.Prefix) bool {
	for _, prefix := range trusted {
		if prefix.Contains(addr) {
			return true
		}
	}
	return false
}

// ClientIP returns the visitor address, honoring CF-Connecting-IP and
// X-Forwarded-For only when the direct TCP peer is a trusted proxy/CDN.
func ClientIP(r *http.Request, trusted []netip.Prefix) string {
	peer, ok := peerAddr(r)
	if !ok {
		return "unknown"
	}
	if !isTrusted(peer, trusted) {
		return peer.String()
	}
	if value := strings.TrimSpace(r.Header.Get("CF-Connecting-IP")); value != "" {
		if addr, err := netip.ParseAddr(value); err == nil {
			return addr.Unmap().String()
		}
	}
	ip := peer
	chain := strings.Split(r.Header.Get("X-Forwarded-For"), ",")
	if len(chain) > 32 {
		return ip.String()
	}
	for index := len(chain) - 1; index >= 0; index-- {
		addr, err := netip.ParseAddr(strings.TrimSpace(chain[index]))
		if err != nil {
			break
		}
		ip = addr.Unmap()
		if !isTrusted(ip, trusted) {
			break
		}
	}
	return ip.String()
}

// RequestScheme reports the scheme the visitor used. TLS terminating proxies
// and CDNs set X-Forwarded-Proto; it is honored only from trusted peers.
func RequestScheme(r *http.Request, trusted []netip.Prefix, fallback string) string {
	if r.TLS != nil {
		return "https"
	}
	if peer, ok := peerAddr(r); ok && isTrusted(peer, trusted) {
		proto := strings.ToLower(strings.TrimSpace(strings.Split(r.Header.Get("X-Forwarded-Proto"), ",")[0]))
		if proto == "https" || proto == "http" {
			return proto
		}
	}
	if fallback == "https" || fallback == "http" {
		return fallback
	}
	return "https"
}
