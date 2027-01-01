package main

import (
	"bytes"
	"encoding/json"
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Miku0139oao/rta-sales-client-go/internal/mcptunnel"
)

func noEnv(string) string { return "" }

func envMap(values map[string]string) func(string) string {
	return func(key string) string { return values[key] }
}

func TestParseFlagsValidation(t *testing.T) {
	opts, err := parseFlags([]string{"--relay", "https://mcp.example.com/"}, noEnv, io.Discard)
	if err != nil {
		t.Fatalf("minimal flags: %v", err)
	}
	if opts.Relay != "https://mcp.example.com" || opts.Upstream != defaultUpstream || opts.MCPPath != "/mcp" {
		t.Errorf("defaults not applied: %+v", opts)
	}

	withID, err := parseFlags([]string{"--relay", "wss://mcp.example.com", "--id", "abc", "--secret", "secret-0123456789abcdef", "--mcp-path", "rpc"}, noEnv, io.Discard)
	if err != nil {
		t.Fatalf("explicit credentials: %v", err)
	}
	if withID.Relay != "https://mcp.example.com" || withID.MCPPath != "/rpc" {
		t.Errorf("normalization failed: %+v", withID)
	}

	fromEnv, err := parseFlags(nil, envMap(map[string]string{
		"RTA_TUNNEL_RELAY":          "https://mcp.example.com",
		"RTA_TUNNEL_UPSTREAM":       "http://127.0.0.1:9000/",
		"RTA_TUNNEL_CONNECT_KEY":    "connector-shared-key-123",
		"RTA_TUNNEL_UPSTREAM_TOKEN": "local-mcp-token-123456",
		"RTA_TUNNEL_SESSION_NAME":   "Office PC",
		"RTA_TUNNEL_STATE":          "custom-state.json",
		"RTA_TUNNEL_MCP_PATH":       "/mcp",
		"RTA_TUNNEL_RESET":          "true",
		"RTA_TUNNEL_ID":             "fromenv",
		"RTA_TUNNEL_SECRET":         "secret-0123456789abcdef",
	}), io.Discard)
	if err != nil {
		t.Fatalf("env flags: %v", err)
	}
	if fromEnv.Upstream != "http://127.0.0.1:9000" || fromEnv.ConnectKey != "connector-shared-key-123" || fromEnv.UpstreamToken != "local-mcp-token-123456" || fromEnv.SessionName != "Office PC" || fromEnv.StatePath != "custom-state.json" || !fromEnv.Reset || fromEnv.TunnelID != "fromenv" {
		t.Errorf("env values not applied: %+v", fromEnv)
	}

	overridden, err := parseFlags([]string{"--reset=false"}, envMap(map[string]string{
		"RTA_TUNNEL_RELAY": "https://mcp.example.com",
		"RTA_TUNNEL_RESET": "true",
	}), io.Discard)
	if err != nil || overridden.Reset {
		t.Errorf("explicit --reset=false should override env: %+v, %v", overridden, err)
	}

	invalid := [][]string{
		{},                                    // missing relay
		{"--relay", "http://mcp.example.com"}, // plain http to a public host
		{"--relay", "https://mcp.example.com/path"},                     // relay must be an origin
		{"--relay", "https://mcp.example.com", "--upstream", "ftp://x"}, // bad upstream
		{"--relay", "https://mcp.example.com", "--id", "abc"},           // id without secret
		{"--relay", "https://mcp.example.com", "--secret", "secret-0123456789abcdef"},
		{"--relay", "https://mcp.example.com", "--id", "BAD_ID", "--secret", "secret-0123456789abcdef"},
		{"--relay", "https://mcp.example.com", "--id", "abc", "--secret", "short"},
		{"--relay", "https://mcp.example.com", "extra"},
	}
	for _, args := range invalid {
		if parsed, err := parseFlags(args, noEnv, io.Discard); err == nil {
			t.Errorf("parseFlags(%q) accepted: %+v", args, parsed)
		}
	}
}

func TestHelpOutput(t *testing.T) {
	var buf bytes.Buffer
	_, err := parseFlags([]string{"--help"}, noEnv, &buf)
	if err == nil || !strings.Contains(err.Error(), "flag: help requested") {
		t.Fatalf("--help err = %v", err)
	}
	if !strings.Contains(buf.String(), "-relay") {
		t.Errorf("help output missing flags: %s", buf.String())
	}
}

func testOptions(t *testing.T, relay string) options {
	t.Helper()
	opts, err := parseFlags([]string{"--relay", relay}, noEnv, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	return opts
}

func TestResolveCredentialsGeneratesAndPersists(t *testing.T) {
	statePath := filepath.Join(t.TempDir(), "nested", stateFileName)
	logger := log.New(io.Discard, "", 0)
	opts := testOptions(t, "https://mcp.example.com")

	first, err := resolveCredentials(opts, statePath, logger)
	if err != nil {
		t.Fatalf("first resolve: %v", err)
	}
	if !mcptunnel.ValidTunnelID(first.TunnelID) || !mcptunnel.ValidSecret(first.Secret) {
		t.Fatalf("generated credentials invalid: %+v", first)
	}
	if first.Relay != "https://mcp.example.com" {
		t.Errorf("state relay = %q", first.Relay)
	}

	data, err := os.ReadFile(statePath)
	if err != nil {
		t.Fatalf("state file: %v", err)
	}
	var onDisk tunnelState
	if err := json.Unmarshal(data, &onDisk); err != nil {
		t.Fatalf("state JSON: %v", err)
	}
	if onDisk != first {
		t.Errorf("on-disk state = %+v, want %+v", onDisk, first)
	}

	// Second run reuses the same tunnel id and secret.
	second, err := resolveCredentials(opts, statePath, logger)
	if err != nil {
		t.Fatalf("second resolve: %v", err)
	}
	if second != first {
		t.Errorf("second resolve = %+v, want %+v", second, first)
	}

	// A different relay (e.g. wss spelling of the same origin) reuses it.
	sameOrigin := testOptions(t, "wss://mcp.example.com")
	if third, err := resolveCredentials(sameOrigin, statePath, logger); err != nil || third != first {
		t.Errorf("same origin resolve = %+v, %v; want %+v", third, err, first)
	}

	// Switching relays generates fresh credentials for the new relay.
	otherRelay := testOptions(t, "https://other.example.com")
	moved, err := resolveCredentials(otherRelay, statePath, logger)
	if err != nil {
		t.Fatalf("other relay resolve: %v", err)
	}
	if moved.Relay != "https://other.example.com" || moved.TunnelID == first.TunnelID || moved.Secret == first.Secret {
		t.Errorf("other relay resolve = %+v", moved)
	}

	// --reset forces a new tunnel id even for the same relay.
	resetOpts, err := parseFlags([]string{"--relay", "https://other.example.com", "--reset"}, noEnv, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	reset, err := resolveCredentials(resetOpts, statePath, logger)
	if err != nil {
		t.Fatalf("reset resolve: %v", err)
	}
	if reset.TunnelID == moved.TunnelID || reset.Secret == moved.Secret {
		t.Errorf("--reset reused credentials: %+v vs %+v", reset, moved)
	}
}

func TestResolveCredentialsExplicitOverridesState(t *testing.T) {
	statePath := filepath.Join(t.TempDir(), stateFileName)
	logger := log.New(io.Discard, "", 0)

	generated, err := resolveCredentials(testOptions(t, "https://mcp.example.com"), statePath, logger)
	if err != nil {
		t.Fatal(err)
	}

	explicitOpts, err := parseFlags([]string{
		"--relay", "https://mcp.example.com",
		"--id", "explicit-id",
		"--secret", "explicit-secret-0123456789",
	}, noEnv, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	explicit, err := resolveCredentials(explicitOpts, statePath, logger)
	if err != nil {
		t.Fatalf("explicit resolve: %v", err)
	}
	if explicit.TunnelID != "explicit-id" || explicit.Secret != "explicit-secret-0123456789" {
		t.Errorf("explicit credentials not used: %+v", explicit)
	}
	saved, err := loadState(statePath)
	if err != nil {
		t.Fatalf("loadState: %v", err)
	}
	if saved != explicit || saved == generated {
		t.Errorf("saved state = %+v, want explicit %+v", saved, explicit)
	}
}

func TestResolveCredentialsRecoversFromCorruptState(t *testing.T) {
	dir := t.TempDir()
	statePath := filepath.Join(dir, stateFileName)
	if err := os.WriteFile(statePath, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	resolved, err := resolveCredentials(testOptions(t, "https://mcp.example.com"), statePath, log.New(io.Discard, "", 0))
	if err != nil {
		t.Fatalf("resolve over corrupt state: %v", err)
	}
	if !mcptunnel.ValidTunnelID(resolved.TunnelID) || !mcptunnel.ValidSecret(resolved.Secret) {
		t.Errorf("resolved invalid credentials: %+v", resolved)
	}
	saved, err := loadState(statePath)
	if err != nil {
		t.Fatalf("state was not rewritten: %v", err)
	}
	if saved != resolved {
		t.Errorf("rewritten state = %+v, want %+v", saved, resolved)
	}
}

func TestLoadStateRejectsInvalidSavedCredentials(t *testing.T) {
	statePath := filepath.Join(t.TempDir(), stateFileName)
	bad := tunnelState{Relay: "https://mcp.example.com", TunnelID: "BAD_ID", Secret: "short"}
	data, _ := json.Marshal(bad)
	if err := os.WriteFile(statePath, data, 0o600); err != nil {
		t.Fatal(err)
	}
	resolved, err := resolveCredentials(testOptions(t, "https://mcp.example.com"), statePath, log.New(io.Discard, "", 0))
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if resolved.TunnelID == bad.TunnelID || resolved.Secret == bad.Secret {
		t.Errorf("invalid saved credentials were reused: %+v", resolved)
	}
}

func TestSaveStateLeavesNoTempFiles(t *testing.T) {
	dir := t.TempDir()
	statePath := filepath.Join(dir, stateFileName)
	if err := saveState(statePath, tunnelState{Relay: "https://mcp.example.com", TunnelID: "abc", Secret: "secret-0123456789abcdef"}); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != stateFileName {
		t.Errorf("state dir entries = %v, want only %s", entries, stateFileName)
	}
}
