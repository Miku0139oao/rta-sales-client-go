package mcptunnel

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strings"
	"time"
)

// A browser that has entered a session's pairing code once can ask the relay
// to remember it ("記住此瀏覽器"): the consent page then marks that session as
// trusted and approving it again needs no pairing code. Trust is recorded in a
// signed HttpOnly cookie listing tunnel ids together with a fingerprint of each
// session's pairing code, so rotating the connector credentials (which changes
// the pairing code) or a different session with the same id invalidates it.
const (
	relayDeviceCookieName  = "rta_relay_devices"
	relayDeviceCookieTTL   = 90 * 24 * time.Hour
	relayMaxTrustedDevices = 32
	relayDeviceCookieCtx   = "rta-relay-device-cookie:v1\x00"
)

// deviceTrust is one remembered session in the device cookie.
type deviceTrust struct {
	Expires int64  `json:"e"`
	Code    string `json:"c"` // fingerprint of the pairing code at the time it was approved
}

func sessionCodeFingerprint(codeHash [32]byte) string {
	return hex.EncodeToString(codeHash[:8])
}

func relayDeviceCookieSignature(key []byte, payload []byte) []byte {
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(relayDeviceCookieCtx))
	mac.Write(payload)
	return mac.Sum(nil)
}

func encodeDeviceCookie(key []byte, trusts map[string]deviceTrust) (string, error) {
	payload, err := json.Marshal(trusts)
	if err != nil {
		return "", err
	}
	sig := relayDeviceCookieSignature(key, payload)
	return base64.RawURLEncoding.EncodeToString(payload) + "." + base64.RawURLEncoding.EncodeToString(sig), nil
}

func decodeDeviceCookie(key []byte, value string) map[string]deviceTrust {
	out := make(map[string]deviceTrust)
	payloadPart, sigPart, ok := strings.Cut(value, ".")
	if !ok {
		return out
	}
	payload, err := base64.RawURLEncoding.DecodeString(payloadPart)
	if err != nil || len(payload) > 8<<10 {
		return out
	}
	sig, err := base64.RawURLEncoding.DecodeString(sigPart)
	if err != nil || len(sig) != sha256.Size {
		return out
	}
	if subtle.ConstantTimeCompare(relayDeviceCookieSignature(key, payload), sig) != 1 {
		return out
	}
	var stored map[string]deviceTrust
	if err := json.Unmarshal(payload, &stored); err != nil {
		return out
	}
	now := time.Now().Unix()
	for id, trust := range stored {
		if ValidTunnelID(id) && trust.Expires > now {
			out[id] = trust
		}
	}
	return out
}

// trustedSessions returns the remembered sessions from the request's device
// cookie. Unknown, tampered or expired entries are ignored.
func (r *Relay) trustedSessions(req *http.Request) map[string]deviceTrust {
	cookie, err := req.Cookie(relayDeviceCookieName)
	if err != nil || cookie.Value == "" {
		return map[string]deviceTrust{}
	}
	return decodeDeviceCookie(r.oauth.deviceKey, cookie.Value)
}

// sessionTrusted reports whether the connected session sessionID matches a
// remembered device. A session whose connector now presents a different
// pairing code (new credentials) is not trusted.
func (r *Relay) sessionTrusted(sessionID string, trusts map[string]deviceTrust) bool {
	trust, ok := trusts[sessionID]
	if !ok {
		return false
	}
	r.mu.Lock()
	t := r.tunnels[sessionID]
	r.mu.Unlock()
	if t == nil {
		return false
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.active == nil {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(trust.Code), []byte(sessionCodeFingerprint(t.codeHash))) == 1
}

// writeDeviceCookie sets (or clears) the device-trust cookie after a consent
// decision. remember adds sessionID with the tunnel's current pairing-code
// fingerprint; otherwise sessionID is forgotten. Existing remembered sessions
// are preserved.
func (r *Relay) writeDeviceCookie(w http.ResponseWriter, req *http.Request, sessionID, codeFingerprint string, remember bool) {
	trusts := r.trustedSessions(req)
	if remember {
		trusts[sessionID] = deviceTrust{Expires: time.Now().Add(relayDeviceCookieTTL).Unix(), Code: codeFingerprint}
		// Keep the cookie bounded: drop the entries closest to expiry.
		for len(trusts) > relayMaxTrustedDevices {
			oldestID := ""
			var oldest int64
			for id, trust := range trusts {
				if oldestID == "" || trust.Expires < oldest {
					oldestID, oldest = id, trust.Expires
				}
			}
			delete(trusts, oldestID)
		}
	} else {
		delete(trusts, sessionID)
	}
	secure := RequestScheme(req, r.cfg.TrustedProxies, r.cfg.PublicScheme) == "https"
	if len(trusts) == 0 {
		if _, err := req.Cookie(relayDeviceCookieName); err == nil {
			http.SetCookie(w, &http.Cookie{
				Name:     relayDeviceCookieName,
				Value:    "",
				Path:     "/",
				MaxAge:   -1,
				HttpOnly: true,
				Secure:   secure,
				SameSite: http.SameSiteLaxMode,
			})
		}
		return
	}
	value, err := encodeDeviceCookie(r.oauth.deviceKey, trusts)
	if err != nil {
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name:     relayDeviceCookieName,
		Value:    value,
		Path:     "/",
		MaxAge:   int(relayDeviceCookieTTL.Seconds()),
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
	})
}
