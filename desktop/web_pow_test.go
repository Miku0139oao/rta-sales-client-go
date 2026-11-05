package desktop

import (
	"crypto/sha256"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func solveChallenge(seed string, difficulty int) string {
	for counter := 0; ; counter++ {
		nonce := intToBase36(counter)
		if solvesPOW(seed, nonce, difficulty) {
			return nonce
		}
	}
}

func intToBase36(value int) string {
	const digits = "0123456789abcdefghijklmnopqrstuvwxyz"
	if value == 0 {
		return "0"
	}
	out := ""
	for value > 0 {
		out = string(digits[value%36]) + out
		value /= 36
	}
	return out
}

func TestSolvesPOWMatchesDifficulty(t *testing.T) {
	seed := strings.Repeat("a", 32)
	nonce := solveChallenge(seed, 12)
	hash := sha256.Sum256([]byte(seed + ":" + nonce))
	if hash[0] != 0 || hash[1]>>4 != 0 {
		t.Fatalf("solution does not satisfy 12 leading zero bits: %x", hash[:2])
	}
	if solvesPOW(seed, nonce, 13) && (hash[1]&0x08) != 0 {
		t.Fatal("difficulty check accepted an insufficiently hard nonce")
	}
	if solvesPOW(seed, nonce+"x", 12) {
		t.Fatal("a different nonce should not verify")
	}
}

func TestChallengeIsOneShotAndExpires(t *testing.T) {
	store := newPOWStore(12)
	now := time.Now()
	seed, difficulty, err := store.issue(now)
	if err != nil {
		t.Fatal(err)
	}
	nonce := solveChallenge(seed, difficulty)
	if err := store.redeem(seed, nonce, now); err != nil {
		t.Fatalf("valid solution rejected: %v", err)
	}
	if err := store.redeem(seed, nonce, now); err == nil {
		t.Fatal("a challenge was redeemed twice")
	}

	expired, difficulty, err := store.issue(now)
	if err != nil {
		t.Fatal(err)
	}
	late := now.Add(powChallengeTTL + time.Second)
	if err := store.redeem(expired, solveChallenge(expired, difficulty), late); err == nil {
		t.Fatal("an expired challenge was accepted")
	}
	store.mu.Lock()
	remaining := len(store.pending)
	store.mu.Unlock()
	if remaining != 0 {
		t.Fatalf("expired challenges retained: %d", remaining)
	}
}

func TestChallengeRejectsMalformedSolutions(t *testing.T) {
	store := newPOWStore(12)
	now := time.Now()
	seed, difficulty, err := store.issue(now)
	if err != nil {
		t.Fatal(err)
	}
	good := solveChallenge(seed, difficulty)
	for name, pair := range map[string][2]string{
		"empty":       {"", ""},
		"unknown":     {strings.Repeat("b", 32), good},
		"wrong nonce": {seed, "not-a-solution"},
		"non-alnum":   {seed, "../../etc/passwd"},
		"too long":    {seed, strings.Repeat("z", 40)},
	} {
		if err := store.redeem(pair[0], pair[1], now); err == nil {
			t.Fatalf("%s was accepted", name)
		}
	}
}

func TestSessionCreationRequiresProofOfWork(t *testing.T) {
	server := NewWebServer()
	defer server.Close()
	handler := server.Handler()

	post := func(body string) *httptest.ResponseRecorder {
		request := httptest.NewRequest("POST", "http://localhost/api/rta/session", strings.NewReader(body))
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set("Origin", "http://localhost")
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, request)
		return recorder
	}

	if recorder := post(`{}`); recorder.Code != http.StatusBadRequest {
		t.Fatalf("empty body status = %d, want 400", recorder.Code)
	}
	if recorder := post(`{"challenge":"short","nonce":"1"}`); recorder.Code != http.StatusBadRequest {
		t.Fatalf("short challenge status = %d, want 400", recorder.Code)
	}
	if recorder := post(`{"challenge":"` + strings.Repeat("c", 32) + `","nonce":"1"}`); recorder.Code != http.StatusBadRequest {
		t.Fatalf("unknown challenge status = %d, want 400", recorder.Code)
	}

	// A real challenge must still work end to end.
	challengeRecorder := httptest.NewRecorder()
	handler.ServeHTTP(challengeRecorder, httptest.NewRequest("GET", "http://localhost/api/rta/challenge", nil))
	if challengeRecorder.Code != http.StatusOK {
		t.Fatalf("challenge status = %d", challengeRecorder.Code)
	}
	var puzzle struct {
		Challenge  string `json:"challenge"`
		Difficulty int    `json:"difficulty"`
	}
	if err := json.Unmarshal(challengeRecorder.Body.Bytes(), &puzzle); err != nil {
		t.Fatal(err)
	}
	if puzzle.Difficulty < 16 {
		t.Fatalf("difficulty %d is too low to slow a script", puzzle.Difficulty)
	}
	nonce := solveChallenge(puzzle.Challenge, puzzle.Difficulty)
	body, _ := json.Marshal(map[string]string{"challenge": puzzle.Challenge, "nonce": nonce})
	created := post(string(body))
	if created.Code != http.StatusOK {
		t.Fatalf("solved challenge status = %d body=%s", created.Code, created.Body.String())
	}
	// The same solution must not mint a second session.
	if replay := post(string(body)); replay.Code != http.StatusBadRequest {
		t.Fatalf("replayed solution status = %d, want 400", replay.Code)
	}
}

// powBody returns a request body that solves a freshly issued challenge, for
// tests that need a real session without duplicating the hashing loop.
func powBody(t *testing.T, client *http.Client, base string) string {
	t.Helper()
	response, err := client.Get(base + "/api/rta/challenge")
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != 200 {
		body, _ := io.ReadAll(response.Body)
		t.Fatalf("challenge=%d %s", response.StatusCode, body)
	}
	var puzzle struct {
		Challenge  string `json:"challenge"`
		Difficulty int    `json:"difficulty"`
	}
	if err := json.NewDecoder(response.Body).Decode(&puzzle); err != nil {
		t.Fatal(err)
	}
	body, _ := json.Marshal(map[string]string{"challenge": puzzle.Challenge, "nonce": solveChallenge(puzzle.Challenge, puzzle.Difficulty)})
	return string(body)
}

// powBodyFor is the in-process variant of powBody for handlers driven directly
// through httptest without a live server.
func powBodyFor(t *testing.T, handler http.Handler) string {
	t.Helper()
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest("GET", "http://localhost/api/rta/challenge", nil))
	if recorder.Code != 200 {
		t.Fatalf("challenge=%d", recorder.Code)
	}
	var puzzle struct {
		Challenge  string `json:"challenge"`
		Difficulty int    `json:"difficulty"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &puzzle); err != nil {
		t.Fatal(err)
	}
	body, _ := json.Marshal(map[string]string{"challenge": puzzle.Challenge, "nonce": solveChallenge(puzzle.Challenge, puzzle.Difficulty)})
	return string(body)
}

func TestCreationBucketExhaustionDoesNotLockOutNewSources(t *testing.T) {
	relay := NewWebServer()
	defer relay.Close()
	handler := relay.Handler()

	// Prefill the bucket map as a client cycling spoofed addresses would.
	relay.sessions.Lock()
	for index := 0; index < maximumCreationBuckets; index++ {
		relay.buckets["198.51.100."+intToBase36(index)] = creationBucket{tokens: 10, updated: time.Now().Add(-time.Duration(index) * time.Second)}
	}
	full := len(relay.buckets)
	relay.sessions.Unlock()
	if full < maximumCreationBuckets {
		t.Fatalf("setup did not fill the bucket map: %d", full)
	}

	// A genuine first-time visitor must still be able to create a session.
	request := httptest.NewRequest("POST", "http://localhost/api/rta/session", strings.NewReader(powBodyFor(t, handler)))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-Forwarded-For", "203.0.113.250")
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != 200 {
		t.Fatalf("genuine source locked out: status=%d body=%s", recorder.Code, recorder.Body.String())
	}

	relay.sessions.Lock()
	buckets := len(relay.buckets)
	relay.sessions.Unlock()
	if buckets > maximumCreationBuckets {
		t.Fatalf("bucket map grew past its cap: %d", buckets)
	}
}
