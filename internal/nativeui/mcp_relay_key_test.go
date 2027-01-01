package nativeui

import (
	"context"
	"net"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Miku0139oao/rta-sales-client-go/desktop"
	"github.com/Miku0139oao/rta-sales-client-go/internal/mcpserver"
	"github.com/Miku0139oao/rta-sales-client-go/internal/mcptunnel"
)

func TestReadSavedRelayConnectKey(t *testing.T) {
	root := t.TempDir()
	if got := readSavedRelayConnectKey(root); got != "" {
		t.Fatalf("missing file key = %q, want empty", got)
	}
	if err := os.WriteFile(filepath.Join(root, relayConnectKeyFileName), []byte("  shared-key-0123456789 \r\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := readSavedRelayConnectKey(root); got != "shared-key-0123456789" {
		t.Fatalf("saved key = %q", got)
	}
	if got := readSavedRelayConnectKey(""); got != "" {
		t.Fatalf("empty root key = %q", got)
	}
}

func newRelayState(t *testing.T, root string, relayURL string) (*State, func()) {
	t.Helper()
	ctx := context.Background()
	app, err := desktop.NewHeadlessApp(desktop.HeadlessOptions{Root: root, RuntimeLabel: "test-mcp-relay-key"})
	if err != nil {
		t.Fatalf("NewHeadlessApp: %v", err)
	}
	desktop.Start(app, ctx)
	mcpSrv, err := mcpserver.New(app)
	if err != nil {
		desktop.Stop(app)
		t.Fatalf("mcpserver.New: %v", err)
	}
	probe, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		desktop.Stop(app)
		t.Fatalf("reserve port: %v", err)
	}
	mcpAddr := probe.Addr().String()
	probe.Close()
	st := New(app, Options{SystemDarkFn: func() bool { return false }, MCPServer: mcpSrv})
	st.settings.MCPHTTPAddr = mcpAddr
	st.settingsMCPAddr = mcpAddr
	return st, func() {
		st.Close()
		desktop.Stop(app)
	}
}

func waitRelayStatus(t *testing.T, st *State, cond func(mcpRelayStatus) bool) mcpRelayStatus {
	t.Helper()
	deadline := time.Now().Add(8 * time.Second)
	var status mcpRelayStatus
	for time.Now().Before(deadline) {
		status = st.mcpRelayStatus()
		if cond(status) {
			return status
		}
		time.Sleep(20 * time.Millisecond)
	}
	return status
}

func TestMCPRelayPairingCodeMatchesTunnelCredentials(t *testing.T) {
	const id = "eypzpthib22bwt44"
	const secret = "yg_4wVdIGSxM4TnsmBwtFwBU71iwrOXG-m9nsZQC540"
	st := &State{}
	st.settings.MCPTunnelID = id
	st.settings.MCPTunnelSecret = secret
	want := mcptunnel.SessionCodeFor(id, secret)
	if got := st.mcpRelayPairingCode(); got != want || len(got) != 9 || got[4] != '-' {
		t.Fatalf("pairing code = %q, want %q", got, want)
	}
	st.settings.MCPTunnelSecret = "bad"
	if got := st.mcpRelayPairingCode(); got != "" {
		t.Fatalf("invalid credentials pairing code = %q, want empty", got)
	}
}

func TestMCPRelayUsesSavedConnectKeyFromDataFolder(t *testing.T) {
	const connectKey = "shared-connect-key-0123456789"
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, relayConnectKeyFileName), []byte(connectKey+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	relay := mcptunnel.NewRelay(mcptunnel.RelayConfig{TunnelDomain: "mcp.test", PublicScheme: "http", ConnectKey: connectKey})
	ts := httptest.NewServer(relay.Handler())
	defer ts.Close()
	defer relay.Close()

	st, cleanup := newRelayState(t, root, ts.URL)
	defer cleanup()
	if st.mcpRelayKeyInput != connectKey {
		t.Fatalf("key input = %q, want saved key", st.mcpRelayKeyInput)
	}
	// Even with an empty Connect Key field the saved key file must be used.
	st.StartMCPRelay(ts.URL, "")
	status := waitRelayStatus(t, st, func(s mcpRelayStatus) bool { return s.Connected && s.PublicURL != "" })
	if !status.Connected || status.PublicURL == "" {
		t.Fatalf("MCP relay did not connect with saved connect key: %+v", status)
	}
	st.StopMCPRelay()
}

func TestMCPRelay403ShowsLocalizedConnectKeyMessage(t *testing.T) {
	relay := mcptunnel.NewRelay(mcptunnel.RelayConfig{TunnelDomain: "mcp.test", PublicScheme: "http", ConnectKey: "shared-connect-key-0123456789"})
	ts := httptest.NewServer(relay.Handler())
	defer ts.Close()
	defer relay.Close()

	st, cleanup := newRelayState(t, t.TempDir(), ts.URL)
	defer cleanup()
	st.StartMCPRelay(ts.URL, "wrong-key-0123456789")
	status := waitRelayStatus(t, st, func(s mcpRelayStatus) bool { return s.Err != "" })
	if status.Err == "" {
		t.Fatal("expected a 403 connect error")
	}
	if !strings.Contains(status.Err, "403") || !strings.Contains(status.Err, "Connect Key") {
		t.Fatalf("error = %q, want localized 403 Connect Key guidance", status.Err)
	}
	st.StopMCPRelay()
}
