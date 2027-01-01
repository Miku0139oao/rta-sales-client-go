package mcptunnel

import (
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// relayOAuthDiskState is the durable relay OAuth state: dynamic client
// registrations, pending consent pages (so an open authorize tab survives a
// relay restart), one-time authorization codes and issued access/refresh
// tokens.
type relayOAuthDiskState struct {
	Version int `json:"version"`
	// DeviceKey signs the "remember this browser" cookie (base64url, 32 bytes).
	DeviceKey string                   `json:"device_key,omitempty"`
	Clients   map[string]*relayClient  `json:"clients"`
	Consents  map[string]*relayConsent `json:"consents,omitempty"`
	Codes     map[string]*relayCode    `json:"codes,omitempty"`
	Access    map[string]*relayGrant   `json:"access"`
	Refresh   map[string]*relayGrant   `json:"refresh"`
}

const relayOAuthStateVersion = 1

// loadStateLocked restores clients and tokens saved by saveStateLocked. A
// missing or corrupt file is ignored (the relay starts with fresh state).
func (o *relayOAuth) loadStateLocked() {
	if o.stateFile == "" {
		return
	}
	data, err := os.ReadFile(o.stateFile)
	if err != nil {
		return
	}
	var state relayOAuthDiskState
	if err := json.Unmarshal(data, &state); err != nil || state.Version != relayOAuthStateVersion {
		return
	}
	if key, err := base64.RawURLEncoding.DecodeString(state.DeviceKey); err == nil && len(key) == 32 {
		o.deviceKey = key
	}
	for id, client := range state.Clients {
		if id != "" && client != nil {
			client.ID = id
			o.clients[id] = client
		}
	}
	for id, consent := range state.Consents {
		if id != "" && consent != nil {
			consent.ID = id
			o.consents[id] = consent
		}
	}
	for code, entry := range state.Codes {
		if code != "" && entry != nil {
			o.codes[code] = entry
		}
	}
	for token, grant := range state.Access {
		if token != "" && grant != nil {
			o.access[token] = grant
		}
	}
	for token, grant := range state.Refresh {
		if token != "" && grant != nil {
			o.refresh[token] = grant
		}
	}
}

// saveStateLocked atomically writes the durable OAuth state. Callers must hold
// o.mu. A write failure leaves the previous file intact and does not break the
// in-memory flow.
func (o *relayOAuth) saveStateLocked() {
	if o.stateFile == "" {
		return
	}
	state := relayOAuthDiskState{
		Version:   relayOAuthStateVersion,
		DeviceKey: base64.RawURLEncoding.EncodeToString(o.deviceKey),
		Clients:   make(map[string]*relayClient, len(o.clients)),
		Consents:  make(map[string]*relayConsent, len(o.consents)),
		Codes:     make(map[string]*relayCode, len(o.codes)),
		Access:    make(map[string]*relayGrant, len(o.access)),
		Refresh:   make(map[string]*relayGrant, len(o.refresh)),
	}
	now := o.now()
	for id, client := range o.clients {
		if client != nil {
			state.Clients[id] = client
		}
	}
	for id, consent := range o.consents {
		if consent != nil && now.Before(consent.Expires.Add(relayConsentGrace)) {
			state.Consents[id] = consent
		}
	}
	for code, entry := range o.codes {
		if entry != nil && now.Before(entry.Expires) {
			state.Codes[code] = entry
		}
	}
	for token, grant := range o.access {
		if grant != nil && now.Before(grant.Expires) {
			state.Access[token] = grant
		}
	}
	for token, grant := range o.refresh {
		if grant != nil && now.Before(grant.Expires) {
			state.Refresh[token] = grant
		}
	}
	data, err := json.Marshal(state)
	if err != nil {
		return
	}
	dir := filepath.Dir(o.stateFile)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return
		}
	}
	tmp := o.stateFile + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return
	}
	if err := os.Rename(tmp, o.stateFile); err != nil {
		_ = os.Remove(tmp)
	}
}

// adoptAuthorizeClient re-creates an unknown dynamic client id as a public
// PKCE client bound to the redirect URI presented on the authorize request.
// It returns nil when the id or redirect URI is not acceptable.
func (r *Relay) adoptAuthorizeClient(clientID, redirectURI string) *relayClient {
	clientID = strings.TrimSpace(clientID)
	if clientID == "" || len(clientID) > 128 || !strings.HasPrefix(clientID, "rta_relay_") || strings.ContainsAny(clientID, " \t\r\n") {
		return nil
	}
	if !validRelayRedirectURI(redirectURI) {
		return nil
	}
	o := r.oauth
	o.mu.Lock()
	defer o.mu.Unlock()
	if existing := o.clients[clientID]; existing != nil {
		return existing
	}
	now := o.now()
	o.reapLocked(now)
	evictRelayUntil(o.clients, relayMaxClients, func(c *relayClient) time.Time { return c.Created })
	client := &relayClient{
		ID:           clientID,
		Name:         "MCP client",
		RedirectURIs: []string{redirectURI},
		AuthMethod:   "none",
		GrantTypes:   []string{"authorization_code", "refresh_token"},
		Created:      now,
	}
	o.clients[clientID] = client
	o.saveStateLocked()
	r.cfg.Logger.Printf("mcptunnel: adopted unknown client %s for redirect %s", clientID, redirectURI)
	return client
}
