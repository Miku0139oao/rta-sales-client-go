// Package mcptunnel implements a public MCP tunnel: a relay server reachable
// through a CDN/TLS forwards HTTP requests (MCP Streamable HTTP and the OAuth
// endpoints of the local MCP server) over a single outbound WebSocket
// connection to a connector running next to the local MCP server.
//
// The public side addresses each connector through its own host name
// (<tunnel-id>.<tunnel-domain>), so MCP OAuth metadata and the consent form's
// root-relative paths resolve to the public origin without prefix rewriting.
package mcptunnel

import (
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
