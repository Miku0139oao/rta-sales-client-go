// Command rta-tunnel connects a local MCP HTTP server (rta-mcp) to a public
// rta-relay over an outbound WebSocket, so cloud AI clients can reach it at
// https://<tunnel-id>.<tunnel-domain>/mcp without opening any local port.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"

	"github.com/Miku0139oao/rta-sales-client-go/internal/mcptunnel"
	"github.com/Miku0139oao/rta-sales-client-go/securestore"
)

const (
	defaultUpstream = "http://127.0.0.1:8788"
	defaultMCPPath  = "/mcp"
	stateFileName   = "mcp-tunnel.json"
)

type options struct {
	Relay         string
	Upstream      string
	UpstreamToken string
	SessionName   string
	TunnelID      string
	Secret        string
	ConnectKey    string
	StatePath     string
	MCPPath       string
	Reset         bool
}

// tunnelState is persisted between runs so the public tunnel id and its
// secret stay stable; the secret never leaves this file and the relay.
type tunnelState struct {
	Relay    string `json:"relay"`
	TunnelID string `json:"tunnelId"`
	Secret   string `json:"secret"`
}

func envOrDefault(getenv func(string) string, key, fallback string) string {
	if value := strings.TrimSpace(getenv(key)); value != "" {
		return value
	}
	return fallback
}

func parseFlags(args []string, getenv func(string) string, output io.Writer) (options, error) {
	var opts options
	fs := flag.NewFlagSet("rta-tunnel", flag.ContinueOnError)
	fs.SetOutput(output)
	fs.StringVar(&opts.Relay, "relay", envOrDefault(getenv, "RTA_TUNNEL_RELAY", ""), "public relay origin, e.g. https://mcp.example.com (required)")
	fs.StringVar(&opts.Upstream, "upstream", envOrDefault(getenv, "RTA_TUNNEL_UPSTREAM", defaultUpstream), "local MCP HTTP origin to expose, e.g. http://127.0.0.1:8788")
	fs.StringVar(&opts.UpstreamToken, "upstream-token", envOrDefault(getenv, "RTA_TUNNEL_UPSTREAM_TOKEN", ""), "optional bearer token/PIN of the local MCP HTTP server (rta-mcp --auth-token); when empty the connector obtains a local OAuth token automatically")
	fs.StringVar(&opts.SessionName, "session-name", envOrDefault(getenv, "RTA_TUNNEL_SESSION_NAME", ""), "connector label kept for diagnostics; the login page never displays it (default: local host name)")
	fs.StringVar(&opts.TunnelID, "id", envOrDefault(getenv, "RTA_TUNNEL_ID", ""), "session id (DNS label); defaults to the saved state or a generated id")
	fs.StringVar(&opts.Secret, "secret", envOrDefault(getenv, "RTA_TUNNEL_SECRET", ""), "tunnel secret; defaults to the saved state or a generated secret")
	fs.StringVar(&opts.ConnectKey, "connect-key", envOrDefault(getenv, "RTA_TUNNEL_CONNECT_KEY", ""), "X-Relay-Key shared with the relay, if it requires one")
	fs.StringVar(&opts.StatePath, "state", envOrDefault(getenv, "RTA_TUNNEL_STATE", ""), "path of the tunnel credential state file (default: user config dir/RTA Excel Filler/mcp-tunnel.json)")
	fs.StringVar(&opts.MCPPath, "mcp-path", envOrDefault(getenv, "RTA_TUNNEL_MCP_PATH", defaultMCPPath), "MCP endpoint path appended to the printed public URL")
	fs.BoolVar(&opts.Reset, "reset", envBool(getenv, "RTA_TUNNEL_RESET", false), "discard saved tunnel credentials and register a new tunnel id")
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
	o.Relay = strings.TrimSpace(o.Relay)
	if o.Relay == "" {
		return options{}, errors.New("--relay is required (e.g. https://mcp.example.com)")
	}
	relay, err := mcptunnel.NormalizeRelayURL(o.Relay)
	if err != nil {
		return options{}, fmt.Errorf("invalid --relay: %w", err)
	}
	o.Relay = relay

	upstream, err := mcptunnel.NormalizeUpstreamURL(o.Upstream)
	if err != nil {
		return options{}, fmt.Errorf("invalid --upstream: %w", err)
	}
	o.Upstream = upstream

	o.UpstreamToken = strings.TrimSpace(o.UpstreamToken)
	o.SessionName = strings.TrimSpace(o.SessionName)

	o.TunnelID = strings.TrimSpace(o.TunnelID)
	o.Secret = strings.TrimSpace(o.Secret)
	if (o.TunnelID == "") != (o.Secret == "") {
		return options{}, errors.New("--id and --secret must be provided together")
	}
	if o.TunnelID != "" {
		if !mcptunnel.ValidTunnelID(o.TunnelID) {
			return options{}, errors.New("invalid --id: use 1-63 lowercase letters, digits or hyphens")
		}
		if !mcptunnel.ValidSecret(o.Secret) {
			return options{}, errors.New("invalid --secret")
		}
	}

	if o.MCPPath = strings.TrimSpace(o.MCPPath); o.MCPPath == "" {
		o.MCPPath = defaultMCPPath
	}
	if !strings.HasPrefix(o.MCPPath, "/") {
		o.MCPPath = "/" + o.MCPPath
	}
	return o, nil
}

func parseFlagsErr(err error) bool {
	return errors.Is(err, flag.ErrHelp)
}

func main() {
	logger := log.New(os.Stderr, "", log.LstdFlags)
	opts, err := parseFlags(os.Args[1:], os.Getenv, os.Stderr)
	if err != nil {
		if parseFlagsErr(err) {
			return
		}
		fmt.Fprintln(os.Stderr, "rta-tunnel:", err)
		os.Exit(2)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, opts, logger); err != nil {
		logger.Fatalf("rta-tunnel: %v", err)
	}
}

func run(ctx context.Context, opts options, logger *log.Logger) error {
	statePath := opts.StatePath
	if strings.TrimSpace(statePath) == "" {
		root, err := securestore.DefaultRoot()
		if err != nil {
			return err
		}
		statePath = filepath.Join(root, stateFileName)
	}
	resolved, err := resolveCredentials(opts, statePath, logger)
	if err != nil {
		return err
	}
	sessionCode := mcptunnel.SessionCodeFor(resolved.TunnelID, resolved.Secret)
	logger.Printf("rta-tunnel: connecting to %s as session %s (upstream %s)", opts.Relay, resolved.TunnelID, opts.Upstream)
	logger.Printf("rta-tunnel: session pairing code: %s (enter it on the relay login page to authorize this session)", sessionCode)
	err = mcptunnel.Run(ctx, mcptunnel.ClientConfig{
		RelayURL:      opts.Relay,
		TunnelID:      resolved.TunnelID,
		Secret:        resolved.Secret,
		SessionCode:   sessionCode,
		SessionName:   opts.SessionName,
		ConnectKey:    opts.ConnectKey,
		Upstream:      opts.Upstream,
		UpstreamToken: opts.UpstreamToken,
		Logger:        logger,
		OnReady: func(publicOrigin string) {
			publicURL := strings.TrimRight(publicOrigin, "/") + opts.MCPPath
			logger.Printf("rta-tunnel: public MCP URL: %s", publicURL)
		},
		OnDisconnect: func(err error) {
			logger.Printf("rta-tunnel: disconnected (%v); retrying", err)
		},
	})
	if ctx.Err() != nil {
		return nil
	}
	return err
}

// resolveCredentials chooses the tunnel id/secret: explicit flags win, then a
// saved state for the same relay, otherwise freshly generated credentials.
// Newly chosen credentials are written to statePath with owner-only mode.
func resolveCredentials(opts options, statePath string, logger *log.Logger) (tunnelState, error) {
	if opts.TunnelID != "" && opts.Secret != "" {
		state := tunnelState{Relay: opts.Relay, TunnelID: opts.TunnelID, Secret: opts.Secret}
		if err := saveState(statePath, state); err != nil {
			logger.Printf("rta-tunnel: warning: cannot save tunnel credentials to %s: %v", statePath, err)
		}
		return state, nil
	}
	if !opts.Reset {
		saved, err := loadState(statePath)
		if err == nil && saved.Relay == opts.Relay && mcptunnel.ValidTunnelID(saved.TunnelID) && mcptunnel.ValidSecret(saved.Secret) {
			// Upgrade a relay stored in ws:// form if the file is older.
			saved.Relay = opts.Relay
			return saved, nil
		}
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			logger.Printf("rta-tunnel: ignoring unusable state file %s: %v", statePath, err)
		}
	}
	id, secret, err := mcptunnel.GenerateTunnelCredentials()
	if err != nil {
		return tunnelState{}, fmt.Errorf("generate tunnel credentials: %w", err)
	}
	state := tunnelState{Relay: opts.Relay, TunnelID: id, Secret: secret}
	if err := saveState(statePath, state); err != nil {
		return tunnelState{}, fmt.Errorf("save tunnel credentials to %s: %w", statePath, err)
	}
	return state, nil
}

func loadState(path string) (tunnelState, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return tunnelState{}, err
	}
	var state tunnelState
	if err := json.Unmarshal(data, &state); err != nil {
		return tunnelState{}, err
	}
	if normalized, err := mcptunnel.NormalizeRelayURL(state.Relay); err == nil {
		state.Relay = normalized
	}
	return state, nil
}

func saveState(path string, state tunnelState) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	tmp, err := os.CreateTemp(dir, ".mcp-tunnel-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpPath, path)
}
