package nativeui

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Miku0139oao/rta-sales-client-go/internal/mcptunnel"
)

func waitForCondition(t *testing.T, timeout time.Duration, label string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", label)
}

func TestMCPRelayMultipleSessionsConnectAndManage(t *testing.T) {
	relay := mcptunnel.NewRelay(mcptunnel.RelayConfig{TunnelDomain: "mcp.test", PublicScheme: "http"})
	ts := httptest.NewServer(relay.Handler())
	defer ts.Close()
	defer relay.Close()

	root := t.TempDir()
	st, cleanup := newRelayState(t, root, ts.URL)
	defer cleanup()

	// Starting creates the first session; adding more binds extra sessions that
	// connect right away, each as its own relay tunnel with its own code.
	st.StartMCPRelay(ts.URL, "")
	waitRelayStatus(t, st, func(s mcpRelayStatus) bool {
		return s.Connected && len(s.Sessions) == 1 && s.Sessions[0].Connected
	})
	st.AddMCPTunnelSession()
	waitRelayStatus(t, st, func(s mcpRelayStatus) bool {
		if len(s.Sessions) != 2 {
			return false
		}
		for _, sess := range s.Sessions {
			if !sess.Connected || sess.PublicURL == "" {
				return false
			}
		}
		return true
	})
	waitForCondition(t, 8*time.Second, "two relay tunnels connected", func() bool {
		return relay.Stats().Connected == 2
	})

	status := st.mcpRelayStatus()
	if status.Sessions[0].ID == status.Sessions[1].ID {
		t.Fatalf("sessions share tunnel id %q", status.Sessions[0].ID)
	}
	if status.Sessions[0].PairingCode == "" || status.Sessions[1].PairingCode == "" || status.Sessions[0].PairingCode == status.Sessions[1].PairingCode {
		t.Fatalf("pairing codes not distinct: %+v", status.Sessions)
	}
	if status.Sessions[0].Name == status.Sessions[1].Name {
		t.Fatalf("session labels duplicate: %q", status.Sessions[0].Name)
	}
	if !strings.HasSuffix(status.PublicURL, ".mcp.test/mcp") {
		t.Fatalf("aggregate public URL = %q", status.PublicURL)
	}

	// A third session joins the running relay group immediately.
	st.AddMCPTunnelSession()
	waitRelayStatus(t, st, func(s mcpRelayStatus) bool {
		if len(s.Sessions) != 3 {
			return false
		}
		for _, sess := range s.Sessions {
			if !sess.Connected {
				return false
			}
		}
		return true
	})
	waitForCondition(t, 8*time.Second, "three relay tunnels connected", func() bool {
		return relay.Stats().Connected == 3
	})

	// Removing one session closes only its connector.
	removedID := st.mcpRelayStatus().Sessions[1].ID
	st.RemoveMCPTunnelSession(removedID)
	waitRelayStatus(t, st, func(s mcpRelayStatus) bool {
		if len(s.Sessions) != 2 {
			return false
		}
		for _, sess := range s.Sessions {
			if sess.ID == removedID || !sess.Connected {
				return false
			}
		}
		return true
	})
	waitForCondition(t, 8*time.Second, "two relay tunnels after remove", func() bool {
		return relay.Stats().Connected == 2
	})

	// Regenerating a session replaces its tunnel id and pairing code and
	// reconnects it while the other sessions stay untouched.
	before := st.mcpRelayStatus().Sessions
	oldID, oldCode := before[0].ID, before[0].PairingCode
	otherID := before[1].ID
	st.ResetMCPTunnelSession(oldID)
	waitRelayStatus(t, st, func(s mcpRelayStatus) bool {
		if len(s.Sessions) != 2 {
			return false
		}
		foundNew, foundOther := false, false
		for _, sess := range s.Sessions {
			if sess.ID == otherID && sess.Connected {
				foundOther = true
			}
			if sess.ID != oldID && sess.ID != otherID && sess.Connected && sess.PairingCode != "" && sess.PairingCode != oldCode {
				foundNew = true
			}
		}
		return foundNew && foundOther
	})
	waitForCondition(t, 8*time.Second, "two relay tunnels after reset", func() bool {
		return relay.Stats().Connected == 2
	})

	// Stopping ends every connector.
	st.StopMCPRelay()
	if final := st.mcpRelayStatus(); final.Running || final.Connected {
		t.Fatalf("relay still running after stop: %+v", final)
	}
	waitForCondition(t, 8*time.Second, "all relay tunnels disconnected", func() bool {
		return relay.Stats().Connected == 0
	})

	// The bound sessions persist across a restart with the same credentials.
	finalStatus := st.mcpRelayStatus()
	reloaded := loadSettings(root)
	if len(reloaded.MCPTunnelSessions) != len(finalStatus.Sessions) {
		t.Fatalf("persisted sessions = %d, want %d", len(reloaded.MCPTunnelSessions), len(finalStatus.Sessions))
	}
	for i, sess := range finalStatus.Sessions {
		stored := reloaded.MCPTunnelSessions[i]
		if stored.ID != sess.ID || stored.Secret == "" {
			t.Fatalf("persisted session %d = %+v, want id %s", i, stored, sess.ID)
		}
		if got := mcpPairingCodeFor(stored.ID, stored.Secret); got != sess.PairingCode {
			t.Fatalf("persisted pairing code = %q, want %q", got, sess.PairingCode)
		}
	}
	if reloaded.MCPTunnelID != finalStatus.Sessions[0].ID || reloaded.MCPTunnelSecret != reloaded.MCPTunnelSessions[0].Secret {
		t.Fatalf("legacy primary tunnel fields not synced: %q", reloaded.MCPTunnelID)
	}
}

func TestMCPRelaySessionLimitAndRemoveFloor(t *testing.T) {
	st, cleanup := newRelayState(t, t.TempDir(), "http://127.0.0.1:1")
	defer cleanup()

	for i := 0; i < maxMCPTunnelSessions+2; i++ {
		st.AddMCPTunnelSession()
	}
	status := st.mcpRelayStatus()
	if len(status.Sessions) != maxMCPTunnelSessions {
		t.Fatalf("sessions = %d, want cap %d", len(status.Sessions), maxMCPTunnelSessions)
	}

	// Removing never leaves the client without a session.
	for len(st.mcpRelayStatus().Sessions) > 1 {
		st.RemoveMCPTunnelSession(st.mcpRelayStatus().Sessions[0].ID)
	}
	last := st.mcpRelayStatus().Sessions
	if len(last) != 1 {
		t.Fatalf("sessions after removals = %d, want 1", len(last))
	}
	st.RemoveMCPTunnelSession(last[0].ID)
	if got := st.mcpRelayStatus().Sessions; len(got) != 1 || got[0].ID != last[0].ID {
		t.Fatalf("removing the last session changed sessions: %+v", got)
	}
}

func TestLoadSettingsNormalizesTunnelSessions(t *testing.T) {
	root := t.TempDir()
	legacyID := "eypzpthib22bwt44"
	legacySecret := "yg_4wVdIGSxM4TnsmBwtFwBU71iwrOXG-m9nsZQC540"
	extraID, extraSecret, err := mcptunnel.GenerateTunnelCredentials()
	if err != nil {
		t.Fatal(err)
	}

	// Legacy single-tunnel settings migrate into a one-entry session list.
	legacy := `{"theme":"dark","mcpTunnelId":"` + legacyID + `","mcpTunnelSecret":"` + legacySecret + `"}`
	if err := os.WriteFile(filepath.Join(root, settingsFileName), []byte(legacy), 0o600); err != nil {
		t.Fatal(err)
	}
	got := loadSettings(root)
	if len(got.MCPTunnelSessions) != 1 || got.MCPTunnelSessions[0].ID != legacyID || got.MCPTunnelSessions[0].Secret != legacySecret {
		t.Fatalf("legacy migration sessions = %+v", got.MCPTunnelSessions)
	}
	if got.MCPTunnelID != legacyID || mcpPairingCodeFor(got.MCPTunnelID, got.MCPTunnelSecret) != mcptunnel.SessionCodeFor(legacyID, legacySecret) {
		t.Fatalf("legacy primary credentials lost: %+v", got)
	}

	// Duplicate/invalid entries are dropped, labels sanitized, and a legacy
	// duplicate of an existing session is not added twice.
	settings := defaultSettings()
	settings.MCPTunnelID = legacyID
	settings.MCPTunnelSecret = legacySecret
	settings.MCPTunnelSessions = []MCPTunnelSession{
		{ID: legacyID, Secret: legacySecret, Name: "  Main\tPC  "},
		{ID: legacyID, Secret: legacySecret, Name: "duplicate"},
		{ID: "bad id", Secret: "too-short"},
		{ID: extraID, Secret: extraSecret, Name: "  Work   laptop \n"},
	}
	if err := saveSettings(root, settings); err != nil {
		t.Fatal(err)
	}
	got = loadSettings(root)
	if len(got.MCPTunnelSessions) != 2 {
		t.Fatalf("normalized sessions = %+v, want 2", got.MCPTunnelSessions)
	}
	if got.MCPTunnelSessions[0].Name != "Main PC" || got.MCPTunnelSessions[1].Name != "Work laptop" {
		t.Fatalf("sanitized names = %q, %q", got.MCPTunnelSessions[0].Name, got.MCPTunnelSessions[1].Name)
	}
	if got.MCPTunnelSessions[0].ID != legacyID || got.MCPTunnelSessions[1].ID != extraID {
		t.Fatalf("normalized ids = %+v", got.MCPTunnelSessions)
	}
}

func TestDefaultSettingsUsesPublicRelayURL(t *testing.T) {
	s := defaultSettings()
	if s.MCPRelayURL != "https://mcp.rtasales.com" {
		t.Fatalf("default MCPRelayURL = %q, want https://mcp.rtasales.com", s.MCPRelayURL)
	}
	root := t.TempDir()
	// Existing settings saved before the public relay default fall back to it.
	if err := os.WriteFile(filepath.Join(root, settingsFileName), []byte(`{"theme":"dark"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := loadSettings(root).MCPRelayURL; got != "https://mcp.rtasales.com" {
		t.Fatalf("loaded MCPRelayURL = %q, want public relay default", got)
	}
	// An explicitly configured relay URL is preserved.
	if err := os.WriteFile(filepath.Join(root, settingsFileName), []byte(`{"mcpRelayUrl":"https://relay.example.com"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := loadSettings(root).MCPRelayURL; got != "https://relay.example.com" {
		t.Fatalf("custom MCPRelayURL = %q", got)
	}
}
