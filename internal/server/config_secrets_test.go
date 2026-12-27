package server

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/ohmykreee/live-rechat/internal/config"
)

func TestConfigAPIHidesCredentialsAndPatchUpdatesSelectedFields(t *testing.T) {
	ts, application := newTestServer(t)
	certPEM, keyPEM := selfSignedCertificate(t, "example.com")
	cfg := application.Config()
	cfg.Server.TLSCertPEM = certPEM
	cfg.Server.TLSKeyPEM = keyPEM
	cfg.Sources.Bilibili.Cookie = "bilibili-cookie"
	cfg.Sources.Bilibili.IdentityCode = "bilibili-identity"
	cfg.Sources.Kuaishou.Cookie = "kuaishou-cookie"
	cfg.Sources.Kuaishou.RelayToken = "kuaishou-relay-token"
	cfg.Sources.AcFun.Cookie = "acfun-cookie"
	cfg.Sources.YouTube.APIKey = "youtube-key"
	cfg.Sources.Twitch.ClientSecret = "twitch-secret"
	cfg.Sources.Twitch.AccessToken = "twitch-access"
	cfg.Sources.Twitch.RefreshToken = "twitch-refresh"
	cfg.Consumers.VTS.AuthenticationToken = "vts-token"
	cfg.Consumers.Webhook.Rules = []config.WebhookRule{{
		ID: "hook", Name: "hook", Kind: "gift", URL: "https://example.com/hook?token=hook-token",
	}}
	if _, err := application.UpdateConfig(cfg); err != nil {
		t.Fatal(err)
	}

	var fetched struct {
		Config config.Config `json:"config"`
	}
	getJSON(t, ts.URL+"/api/config", &fetched)
	sent := fetched.Config
	for _, test := range []struct {
		name string
		got  string
		want string
	}{
		{"bilibili cookie", sent.Sources.Bilibili.Cookie, config.SecretMarker},
		{"kuaishou cookie", sent.Sources.Kuaishou.Cookie, config.SecretMarker},
		{"kuaishou relay token", sent.Sources.Kuaishou.RelayToken, config.SecretMarker},
		{"acfun cookie", sent.Sources.AcFun.Cookie, config.SecretMarker},
		{"youtube api key", sent.Sources.YouTube.APIKey, config.SecretMarker},
		{"twitch client secret", sent.Sources.Twitch.ClientSecret, config.SecretMarker},
		{"twitch access token", sent.Sources.Twitch.AccessToken, config.SecretMarker},
		{"twitch refresh token", sent.Sources.Twitch.RefreshToken, config.SecretMarker},
		{"tls private key", sent.Server.TLSKeyPEM, config.SecretMarker},
		{"vts token", sent.Consumers.VTS.AuthenticationToken, config.SecretMarker},
		{"bilibili identity code", sent.Sources.Bilibili.IdentityCode, config.SecretMarker},
		{"tls certificate", sent.Server.TLSCertPEM, config.SecretMarker},
		{"webhook url", sent.Consumers.Webhook.Rules[0].URL, "https://example.com/hook?token=hook-token"},
	} {
		if test.got != test.want {
			t.Fatalf("%s = %q, want %q", test.name, test.got, test.want)
		}
	}

	// A full PUT of the masked response must not overwrite stored credentials.
	var saved struct {
		OK              bool          `json:"ok"`
		RestartRequired []string      `json:"restart_required"`
		Config          config.Config `json:"config"`
	}
	doJSON(t, http.MethodPut, ts.URL+"/api/config", map[string]any{"config": sent}, &saved)
	if !saved.OK || saved.Config.Sources.Bilibili.Cookie != config.SecretMarker || saved.Config.Server.TLSKeyPEM != config.SecretMarker {
		t.Fatalf("PUT response was not masked or failed: %+v", saved)
	}
	if got := application.Config().Sources.Bilibili.Cookie; got != "bilibili-cookie" {
		t.Fatalf("masked PUT overwrote the stored cookie with %q", got)
	}
	if got := application.Config().Server.TLSKeyPEM; got != keyPEM {
		t.Fatalf("masked PUT overwrote the stored TLS key: %q", got)
	}
	if got := application.Config().Server.TLSCertPEM; got != certPEM {
		t.Fatalf("masked PUT overwrote the stored TLS certificate: %q", got)
	}
	if got := application.Config().Sources.Bilibili.IdentityCode; got != "bilibili-identity" {
		t.Fatalf("masked PUT overwrote the identity code with %q", got)
	}

	var patched struct {
		OK              bool          `json:"ok"`
		RestartRequired []string      `json:"restart_required"`
		Config          config.Config `json:"config"`
	}
	doJSON(t, http.MethodPatch, ts.URL+"/api/config", map[string]any{
		"config": map[string]any{
			"middleware": map[string]any{"history_size": 321},
			"sources": map[string]any{
				"bilibili": map[string]any{"cookie": config.SecretMarker},
				"acfun":    map[string]any{"cookie": ""},
				"youtube":  map[string]any{"api_key": "replacement-key"},
			},
		},
	}, &patched)
	if !patched.OK {
		t.Fatalf("PATCH did not succeed: %+v", patched)
	}
	stored := application.Config()
	if stored.Middleware.HistorySize != 321 {
		t.Fatalf("PATCH did not update history_size: %d", stored.Middleware.HistorySize)
	}
	if stored.Sources.YouTube.APIKey != "replacement-key" {
		t.Fatalf("PATCH did not replace the YouTube API key: %q", stored.Sources.YouTube.APIKey)
	}
	if stored.Sources.Bilibili.Cookie != "bilibili-cookie" {
		t.Fatalf("PATCH marker replaced the stored cookie: %q", stored.Sources.Bilibili.Cookie)
	}
	if stored.Sources.Bilibili.IdentityCode != "bilibili-identity" {
		t.Fatalf("PATCH changed the stored identity code: %q", stored.Sources.Bilibili.IdentityCode)
	}
	if stored.Sources.AcFun.Cookie != "" {
		t.Fatalf("PATCH empty value did not clear the AcFun cookie: %q", stored.Sources.AcFun.Cookie)
	}
	if stored.Sources.Kuaishou.RelayToken != "kuaishou-relay-token" || stored.Consumers.VTS.AuthenticationToken != "vts-token" {
		t.Fatal("PATCH changed credentials that were not part of the request")
	}
	if patched.Config.Sources.YouTube.APIKey != config.SecretMarker || patched.Config.Sources.AcFun.Cookie != "" {
		t.Fatalf("PATCH response did not report credential presence: %+v", patched.Config.Sources)
	}

	body, err := json.Marshal(map[string]any{
		"config": map[string]any{"middleware": map[string]any{"unknown": true}},
	})
	if err != nil {
		t.Fatal(err)
	}
	request, err := http.NewRequest(http.MethodPatch, ts.URL+"/api/config", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	errorBody, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != http.StatusBadRequest || !strings.Contains(string(errorBody), "unrecognized field") {
		t.Fatalf("unknown PATCH field response: status=%d body=%s", response.StatusCode, errorBody)
	}
	if got := application.Config().Middleware.HistorySize; got != 321 {
		t.Fatalf("rejected PATCH changed history_size to %d", got)
	}
}

func TestConfigPatchRejectsInvalidFieldsAtomically(t *testing.T) {
	for _, tc := range []struct {
		name, field string
	}{
		{"case variant of read-only schema version", `"SCHEMA_VERSION":0`},
		{"unknown filter kind with null value", `"consumers":{"web":{"filters":{"bilibili":{"mesage":null}}}}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ts, application := newTestServer(t)
			current := application.Config()
			path := application.RuntimeInfo().ConfigPath
			if err := config.Save(path, current); err != nil {
				t.Fatal(err)
			}
			before, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}

			body := `{"config":{"middleware":{"history_size":321},` + tc.field + `}}`
			req := httptest.NewRequest(http.MethodPatch, "/api/config", strings.NewReader(body))
			req.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			ts.Config.Handler.ServeHTTP(w, req)
			var response struct {
				Error struct{ Code string }
			}
			if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
				t.Fatal(err)
			}
			if w.Code != http.StatusBadRequest || (response.Error.Code != "bad_json" && response.Error.Code != "invalid_config") {
				t.Errorf("invalid PATCH returned status %d, code %q, want a configuration error (400)", w.Code, response.Error.Code)
			}
			if got := application.Config().Middleware.HistorySize; got != current.Middleware.HistorySize {
				t.Errorf("invalid PATCH changed live history size to %d", got)
			}
			after, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(before, after) {
				t.Error("invalid PATCH changed the saved TOML")
			}
		})
	}
}

func TestConfigPatchDeletionKeepsWebCollectionsUsable(t *testing.T) {
	ts, _ := newTestServer(t)
	var saved struct {
		Config config.Config `json:"config"`
	}
	doJSON(t, http.MethodPatch, ts.URL+"/api/config", json.RawMessage(`{
		"config":{"consumers":{"web":{"filters":null,"highlight":{"rules":null}}}}
	}`), &saved)
	// The console indexes filters by platform and reads the rule count directly.
	if saved.Config.Consumers.Web.Filters == nil {
		t.Error("PATCH returned null instead of a web filter object")
	}
	if saved.Config.Consumers.Web.Highlight.Rules == nil {
		t.Error("PATCH returned null instead of a highlight rule array")
	}
}
