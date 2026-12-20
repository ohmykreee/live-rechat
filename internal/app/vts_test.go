package app

import (
	"context"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"github.com/ohmykreee/live-rechat/internal/config"
)

func newVTSApp(t *testing.T) *App {
	t.Helper()
	dir := t.TempDir()
	cfg, rt, err := config.Load(config.Overrides{
		ConfigPath: filepath.Join(dir, "config.toml"),
		DataDir:    filepath.Join(dir, "data"),
	})
	if err != nil {
		t.Fatal(err)
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	application, err := New(cfg, rt, logger)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(application.Stop)
	return application
}

func TestVTSVerificationPinsOneTargetUntilForgotten(t *testing.T) {
	application := newVTSApp(t)
	cfg := application.Config()
	cfg.Consumers.VTS.Enabled = true
	cfg.Consumers.VTS.Port = 1
	cfg.Consumers.VTS.AuthenticationToken = "saved-token"
	if _, _, err := application.UpdateConfigWithSnapshot(cfg); err != nil {
		t.Fatalf("save first verification target: %v", err)
	}

	changedPort := application.Config()
	changedPort.Consumers.VTS.Port = 2
	if _, _, err := application.UpdateConfigWithSnapshot(changedPort); err == nil || !strings.Contains(err.Error(), "forget the current VTube Studio verification") {
		t.Fatalf("port change without forgetting should fail, got %v", err)
	}
	changedHost := application.Config()
	changedHost.Consumers.VTS.Host = "localhost"
	if _, _, err := application.UpdateConfigWithSnapshot(changedHost); err == nil || !strings.Contains(err.Error(), "forget the current VTube Studio verification") {
		t.Fatalf("host change without forgetting should fail, got %v", err)
	}
	if got := application.Config().Consumers.VTS.Port; got != 1 {
		t.Fatalf("rejected target change was saved: port = %d", got)
	}

	forgotten, err := application.ForgetVTSVerification()
	if err != nil {
		t.Fatalf("forget verification: %v", err)
	}
	if forgotten.Consumers.VTS.AuthenticationToken != "" || forgotten.Consumers.VTS.Port != 1 {
		t.Fatalf("unexpected config after forget: %+v", forgotten.Consumers.VTS)
	}
	status := application.VTS().Snapshot()
	if status.Verified || status.Connected || status.Connection != "unverified" {
		t.Fatalf("consumer did not drop verification: %+v", status)
	}

	target := forgotten
	target.Consumers.VTS.Port = 2
	if _, _, err := application.UpdateConfigWithSnapshot(target); err != nil {
		t.Fatalf("changing target after forgetting should succeed: %v", err)
	}
}

func TestVTSApprovalPreservesRotatedSourceCredentials(t *testing.T) {
	application := newVTSApp(t)
	upgrader := websocket.Upgrader{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()
		for {
			var request struct{ RequestID, MessageType string }
			if err := conn.ReadJSON(&request); err != nil {
				return
			}
			var data map[string]any
			switch request.MessageType {
			case "APIStateRequest":
				data = map[string]any{"active": true}
			case "AuthenticationTokenRequest":
				// A source rotates its credentials while the approval prompt is open.
				application.saveCredentials("twitch", map[string]string{"refresh_token": "rotated"})
				if application.Config().Sources.Twitch.RefreshToken != "rotated" {
					t.Error("source credentials did not rotate before approval")
					return
				}
				data = map[string]any{"authenticationToken": "approved"}
			case "AuthenticationRequest":
				data = map[string]any{"authenticated": true}
			default:
				return
			}
			if err := conn.WriteJSON(map[string]any{
				"requestID": request.RequestID, "data": data,
				"messageType": strings.TrimSuffix(request.MessageType, "Request") + "Response",
			}); err != nil {
				return
			}
		}
	}))
	defer server.Close()
	cfg := application.Config()
	cfg.Sources.Twitch.RefreshToken = "previous"
	cfg.Consumers.VTS.Enabled = true
	cfg.Consumers.VTS.Port = server.Listener.Addr().(*net.TCPAddr).Port
	if _, err := application.UpdateConfig(cfg); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	if _, err := application.ConnectVTS(ctx); err != nil {
		t.Fatal(err)
	}
	rt := application.RuntimeInfo()
	saved, _, err := config.Load(config.Overrides{ConfigPath: rt.ConfigPath, DataDir: rt.DataDir})
	if err != nil {
		t.Fatal(err)
	}
	for name, snapshot := range map[string]config.Config{"runtime": application.Config(), "disk": saved} {
		if snapshot.Consumers.VTS.AuthenticationToken != "approved" {
			t.Errorf("VTS approval missing from %s config", name)
		}
		if snapshot.Sources.Twitch.RefreshToken != "rotated" {
			t.Errorf("VTS approval overwrote rotated Twitch credentials in %s config", name)
		}
	}
}

func TestVTSSuccessfulSaveAppliesChatRuleWithEscapedSpace(t *testing.T) {
	application := newVTSApp(t)
	cfg := application.Config()
	cfg.Consumers.VTS.Enabled = true
	cfg.Consumers.VTS.Rules = []config.VTSRule{{
		ID: "command", Enabled: true, Kind: "message", ContentRegex: `^!wave\ `,
		Action: "hotkey", HotkeyID: "wave",
	}}
	if _, err := application.UpdateConfig(cfg); err != nil {
		t.Fatal(err)
	}
	if status := application.VTS().Snapshot(); !status.Enabled || status.Rules != 1 {
		t.Fatalf("save succeeded but VTS reported enabled=%t rules=%d, want true and 1", status.Enabled, status.Rules)
	}
}
