package mcptunnel

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"
)

// localAuth obtains bearer tokens for the local rta-mcp HTTP server when the
// relay authenticates the public client itself. The connector acts as its own
// OAuth client of the local server: it registers once, approves its own
// consent request (no PIN unless the local server enforces a static token,
// which is supplied separately as --upstream-token), and refreshes tokens as
// they expire or when the local server restarts and forgets them.
//
// Tokens issued by the local server are bound to an OAuth resource identifier
// derived from the request Host and X-Forwarded-Proto. Relayed MCP requests
// reach the local server with the public Host (e.g. mcp.rtasales.com), so the
// connector's own OAuth requests must present the same public origin (and
// resource) or the token would only be valid for http://127.0.0.1:<port>/mcp.
type localAuth struct {
	upstream    string
	client      *http.Client
	redirectURI string

	mu            sync.Mutex
	clientID      string
	accessToken   string
	refreshToken  string
	expires       time.Time
	boundResource string
}

var localConsentRequestID = regexp.MustCompile(`name="request_id" value="([^"]+)"`)

func newLocalAuth(upstream string, client *http.Client) *localAuth {
	return &localAuth{
		upstream:    strings.TrimRight(upstream, "/"),
		client:      client,
		redirectURI: "http://127.0.0.1:9/rta-tunnel-callback",
	}
}

// cached returns the current access token if it is still valid and was issued
// for the given public resource origin (for example
// https://mcp.rtasales.com/mcp).
func (a *localAuth) cached(resource string) string {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.accessToken != "" && a.boundResource == resource && time.Now().Before(a.expires.Add(-30*time.Second)) {
		return a.accessToken
	}
	return ""
}

// bearer returns a valid local bearer token for resource. stale is the token
// the local server just rejected (empty on the first attempt); it forces a
// refresh or a fresh local authorization instead of returning the rejected
// token again.
func (a *localAuth) bearer(ctx context.Context, stale, resource string) (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.accessToken != "" && a.accessToken != stale && a.boundResource == resource && time.Now().Before(a.expires.Add(-30*time.Second)) {
		return a.accessToken, nil
	}
	if a.refreshToken != "" && a.clientID != "" {
		if token, err := a.refreshLocked(ctx, resource); err == nil {
			return token, nil
		}
		a.refreshToken = ""
	}
	return a.authorizeLocked(ctx, resource)
}

// applyPublicOrigin makes a request to the local server look like the relayed
// public request it will accompany, so the local server derives the same OAuth
// resource identifier.
func applyPublicOrigin(req *http.Request, resource string) {
	if resource == "" {
		return
	}
	u, err := url.Parse(resource)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return
	}
	req.Host = u.Host
	req.Header.Set("X-Forwarded-Proto", u.Scheme)
}

func (a *localAuth) registerLocked(ctx context.Context) (string, error) {
	payload, err := json.Marshal(map[string]any{
		"client_name":                "rta-tunnel",
		"redirect_uris":              []string{a.redirectURI},
		"token_endpoint_auth_method": "none",
		"grant_types":                []string{"authorization_code", "refresh_token"},
		"response_types":             []string{"code"},
	})
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, a.upstream+"/register", bytes.NewReader(payload))
	if err != nil {
		return "", fmt.Errorf("local MCP register: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := a.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("local MCP register: %w", err)
	}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		return "", fmt.Errorf("local MCP register: status %d: %s", resp.StatusCode, snippet(body))
	}
	var registered struct {
		ClientID string `json:"client_id"`
	}
	if err := json.Unmarshal(body, &registered); err != nil || registered.ClientID == "" {
		return "", errors.New("local MCP register: response missing client_id")
	}
	a.clientID = registered.ClientID
	return registered.ClientID, nil
}

func (a *localAuth) authorizeLocked(ctx context.Context, resource string) (string, error) {
	clientID, err := a.registerLocked(ctx)
	if err != nil {
		return "", err
	}
	verifier, err := localRandomToken(32)
	if err != nil {
		return "", err
	}
	state, err := localRandomToken(16)
	if err != nil {
		return "", err
	}
	query := url.Values{
		"response_type":         {"code"},
		"client_id":             {clientID},
		"redirect_uri":          {a.redirectURI},
		"code_challenge":        {relayPKCEChallenge(verifier)},
		"code_challenge_method": {"S256"},
		"state":                 {state},
	}
	if resource != "" {
		query.Set("resource", resource)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, a.upstream+"/authorize?"+query.Encode(), nil)
	if err != nil {
		return "", fmt.Errorf("local authorize: %w", err)
	}
	applyPublicOrigin(req, resource)
	resp, err := a.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("local authorize: %w", err)
	}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("local authorize: status %d: %s", resp.StatusCode, snippet(body))
	}
	match := localConsentRequestID.FindSubmatch(body)
	if match == nil {
		return "", errors.New("local authorize: consent form missing request_id")
	}
	form := url.Values{
		"request_id": {string(match[1])},
		"decision":   {"approve"},
	}
	req, err = http.NewRequestWithContext(ctx, http.MethodPost, a.upstream+"/authorize", strings.NewReader(form.Encode()))
	if err != nil {
		return "", fmt.Errorf("local authorize approval: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	applyPublicOrigin(req, resource)
	resp, err = a.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("local authorize approval: %w", err)
	}
	approvalBody, _ := io.ReadAll(io.LimitReader(resp.Body, 16<<10))
	resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusFound:
	case http.StatusBadRequest, http.StatusUnauthorized, http.StatusTooManyRequests:
		return "", errors.New("local MCP rejected the connector's authorization (it requires its access token/PIN; pass --upstream-token)")
	default:
		return "", fmt.Errorf("local authorize approval: status %d: %s", resp.StatusCode, snippet(approvalBody))
	}
	location, err := url.Parse(resp.Header.Get("Location"))
	if err != nil {
		return "", fmt.Errorf("local authorize redirect: %w", err)
	}
	redirectQuery := location.Query()
	if got := redirectQuery.Get("state"); got != state {
		return "", errors.New("local authorize: state mismatch")
	}
	if errCode := redirectQuery.Get("error"); errCode != "" {
		return "", fmt.Errorf("local authorize: %s", errCode)
	}
	code := redirectQuery.Get("code")
	if code == "" {
		return "", errors.New("local authorize: redirect missing code")
	}
	exchange := url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {code},
		"redirect_uri":  {a.redirectURI},
		"client_id":     {clientID},
		"code_verifier": {verifier},
	}
	return a.tokenLocked(ctx, exchange, resource)
}

func (a *localAuth) refreshLocked(ctx context.Context, resource string) (string, error) {
	form := url.Values{
		"grant_type":    {"refresh_token"},
		"refresh_token": {a.refreshToken},
		"client_id":     {a.clientID},
	}
	return a.tokenLocked(ctx, form, resource)
}

func (a *localAuth) tokenLocked(ctx context.Context, form url.Values, resource string) (string, error) {
	if resource != "" {
		form.Set("resource", resource)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, a.upstream+"/token", strings.NewReader(form.Encode()))
	if err != nil {
		return "", fmt.Errorf("local token: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	applyPublicOrigin(req, resource)
	resp, err := a.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("local token: %w", err)
	}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("local token: status %d: %s", resp.StatusCode, snippet(body))
	}
	var tokens struct {
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
		ExpiresIn    int    `json:"expires_in"`
	}
	if err := json.Unmarshal(body, &tokens); err != nil || tokens.AccessToken == "" {
		return "", errors.New("local token: response missing access_token")
	}
	ttl := time.Duration(tokens.ExpiresIn) * time.Second
	if ttl <= 0 {
		ttl = time.Hour
	}
	a.accessToken = tokens.AccessToken
	if tokens.RefreshToken != "" {
		a.refreshToken = tokens.RefreshToken
	}
	a.expires = time.Now().Add(ttl)
	a.boundResource = resource
	return a.accessToken, nil
}

func localRandomToken(byteCount int) (string, error) {
	buf := make([]byte, byteCount)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

func snippet(body []byte) string {
	text := strings.TrimSpace(string(body))
	if len(text) > 200 {
		text = text[:200] + "..."
	}
	return text
}
