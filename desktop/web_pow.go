package desktop

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"sync"
	"time"
)

const (
	// powDifficulty is the number of leading zero bits the client must find.
	// 22 bits averages roughly one second on a desktop browser and a few
	// seconds on a phone, while costing a script proportionally for every
	// session it tries to open.
	powDifficulty = 22
	// powChallengeTTL bounds how long an issued challenge can be redeemed.
	powChallengeTTL = 2 * time.Minute
	// powMaximumPending caps live challenges so an attacker cannot make the
	// server hold unbounded state by requesting challenges without solving.
	powMaximumPending = 8192
)

// powChallenge is a one-shot puzzle. It exists only in memory and is deleted on
// redemption, so a solved nonce cannot be replayed for a second session.
type powChallenge struct {
	seed     string
	issuedAt time.Time
}

type powStore struct {
	mu         sync.Mutex
	pending    map[string]powChallenge
	difficulty int
}

func newPOWStore(difficulty int) *powStore {
	if difficulty <= 0 {
		difficulty = powDifficulty
	}
	return &powStore{pending: make(map[string]powChallenge), difficulty: difficulty}
}

func (p *powStore) issue(now time.Time) (string, int, error) {
	var raw [16]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", 0, err
	}
	seed := hex.EncodeToString(raw[:])
	p.mu.Lock()
	defer p.mu.Unlock()
	p.expireLocked(now)
	if len(p.pending) >= powMaximumPending {
		return "", 0, errors.New("web_capacity")
	}
	p.pending[seed] = powChallenge{seed: seed, issuedAt: now}
	return seed, p.difficulty, nil
}

func (p *powStore) expireLocked(now time.Time) {
	for seed, challenge := range p.pending {
		if now.Sub(challenge.issuedAt) > powChallengeTTL {
			delete(p.pending, seed)
		}
	}
}

// redeem verifies a solution and consumes the challenge. It always deletes the
// entry, so a failed attempt cannot be retried against the same seed.
func (p *powStore) redeem(seed, nonce string, now time.Time) error {
	if seed == "" || nonce == "" {
		return errors.New("proof of work is required")
	}
	p.mu.Lock()
	challenge, ok := p.pending[seed]
	if ok {
		delete(p.pending, seed)
	}
	p.expireLocked(now)
	p.mu.Unlock()
	if !ok {
		return errors.New("unknown or expired challenge")
	}
	if now.Sub(challenge.issuedAt) > powChallengeTTL {
		return errors.New("unknown or expired challenge")
	}
	if !solvesPOW(seed, nonce, p.difficulty) {
		return errors.New("proof of work is incorrect")
	}
	return nil
}

// solvesPOW checks that sha256(seed + ":" + nonce) starts with difficulty zero bits.
func solvesPOW(seed, nonce string, difficulty int) bool {
	hash := sha256.Sum256([]byte(seed + ":" + nonce))
	full := difficulty / 8
	for index := 0; index < full; index++ {
		if hash[index] != 0 {
			return false
		}
	}
	remainder := difficulty % 8
	if remainder == 0 {
		return true
	}
	mask := byte(0xFF << (8 - remainder))
	return hash[full]&mask == 0
}

// powNonceValid keeps nonces small and alphanumeric so they cannot be abused
// to smuggle data back into the server.
func powNonceValid(nonce string) bool {
	if len(nonce) == 0 || len(nonce) > 32 {
		return false
	}
	for _, character := range nonce {
		if !(character >= '0' && character <= '9' || character >= 'a' && character <= 'z' || character >= 'A' && character <= 'Z') {
			return false
		}
	}
	return true
}

func powEqual(left, right string) bool {
	return subtle.ConstantTimeCompare([]byte(left), []byte(right)) == 1
}

// powSolutionFromJSON decodes only the two fields the challenge needs. The
// body is already bounded by the caller.
func powSolutionFromJSON(body []byte) (seed, nonce string, err error) {
	var payload struct {
		Challenge string `json:"challenge"`
		Nonce     string `json:"nonce"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return "", "", errors.New("proof of work is required")
	}
	if !powNonceValid(payload.Nonce) || len(payload.Challenge) != 32 {
		return "", "", errors.New("proof of work is required")
	}
	return payload.Challenge, payload.Nonce, nil
}
