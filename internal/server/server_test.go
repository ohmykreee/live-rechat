package server

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/gorilla/websocket"

	"github.com/ohmykreee/live-rechat/internal/app"
	"github.com/ohmykreee/live-rechat/internal/config"
	"github.com/ohmykreee/live-rechat/internal/domain"
	"github.com/ohmykreee/live-rechat/internal/store"
	"github.com/ohmykreee/live-rechat/internal/update"
	"github.com/ohmykreee/live-rechat/internal/version"
)

func newTestServer(t *testing.T) (*httptest.Server, *app.App) {
	t.Helper()
	dir := t.TempDir()
	cfg := config.Default()
	cfg.Server.Port = 18420
	cfg.Sources.Demo.IntervalSeconds = 60
	runtime := config.Runtime{
		ConfigPath:   filepath.Join(dir, "config.toml"),
		ConfigDir:    dir,
		DataDir:      filepath.Join(dir, "data"),
		DatabasePath: filepath.Join(dir, "data", "live-rechat.db"),
	}
	if err := os.MkdirAll(filepath.Dir(runtime.DatabasePath), 0o755); err != nil {
		t.Fatal(err)
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	application, err := app.New(cfg, runtime, logger)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	application.Start(ctx)
	s := New(application, logger, fstest.MapFS{
		"index.html":                 &fstest.MapFile{Data: []byte("<!doctype html><title>console</title>")},
		"favicon.svg":                &fstest.MapFile{Data: []byte("<svg><title>console</title></svg>")},
		"assets/main.js":             &fstest.MapFile{Data: []byte("console asset")},
		"overlay/overlay.html":       &fstest.MapFile{Data: []byte("<!doctype html><title>overlay</title>")},
		"overlay/favicon.svg":        &fstest.MapFile{Data: []byte("<svg><title>overlay</title></svg>")},
		"overlay/assets/overlay.js":  &fstest.MapFile{Data: []byte("overlay asset")},
		"overlay/assets/overlay.css": &fstest.MapFile{Data: []byte("body{}")},
	})
	testServer := httptest.NewServer(s.handler)
	t.Cleanup(func() {
		testServer.Close()
		cancel()
		application.Stop()
	})
	return testServer, application
}

func getJSON(t *testing.T, target string, output any) {
	t.Helper()
	response, err := http.Get(target)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(response.Body)
		t.Fatalf("GET %s: status %d body %s", target, response.StatusCode, body)
	}
	if err := json.NewDecoder(response.Body).Decode(output); err != nil {
		t.Fatal(err)
	}
}

func postJSON(t *testing.T, target string, body any, output any) {
	t.Helper()
	raw, _ := json.Marshal(body)
	response, err := http.Post(target, "application/json", bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		data, _ := io.ReadAll(response.Body)
		t.Fatalf("POST %s: status %d body %s", target, response.StatusCode, data)
	}
	if output != nil {
		if err := json.NewDecoder(response.Body).Decode(output); err != nil {
			t.Fatal(err)
		}
	}
}

func doJSON(t *testing.T, method, target string, body any, output any) {
	t.Helper()
	raw, _ := json.Marshal(body)
	request, err := http.NewRequest(method, target, bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		data, _ := io.ReadAll(response.Body)
		t.Fatalf("%s %s: status %d body %s", method, target, response.StatusCode, data)
	}
	if output != nil {
		if err := json.NewDecoder(response.Body).Decode(output); err != nil {
			t.Fatal(err)
		}
	}
}

func TestBatchMappingUpdateAndDelete(t *testing.T) {
	ts, application := newTestServer(t)
	ctx := context.Background()
	first, _, err := application.Repo().EnsureMapping(ctx, store.MappingInput{
		Platform: domain.PlatformBilibili, Kind: domain.KindGift, SourceKey: "batch-a", Descriptor: "礼物 A", Language: "zh-Hans",
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	second, _, err := application.Repo().EnsureMapping(ctx, store.MappingInput{
		Platform: domain.PlatformBilibili, Kind: domain.KindGift, SourceKey: "batch-b", Descriptor: "礼物 B", Language: "zh-Hans",
	}, nil)
	if err != nil {
		t.Fatal(err)
	}

	doJSON(t, http.MethodPatch, ts.URL+"/api/mappings/"+first.ID, map[string]any{
		"name":          "单条名称",
		"color":         first.Color,
		"text_template": first.TextTemplate,
	}, nil)
	got, err := application.Repo().GetByID(ctx, first.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "单条名称" {
		t.Fatalf("single mapping update should keep working, got %q", got.Name)
	}

	var updated struct {
		OK      bool `json:"ok"`
		Updated int  `json:"updated"`
	}
	doJSON(t, http.MethodPatch, ts.URL+"/api/mappings", map[string]any{
		"ids":   []string{first.ID, second.ID, first.ID},
		"name":  "批量名称",
		"color": "#123456",
	}, &updated)
	if !updated.OK || updated.Updated != 2 {
		t.Fatalf("unexpected batch update response: %+v", updated)
	}
	got, err = application.Repo().GetByID(ctx, first.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "批量名称" || got.Color != "#123456" || got.TextTemplate != first.TextTemplate {
		t.Fatalf("batch update changed the wrong fields: %+v", got)
	}

	var deleted struct {
		OK      bool `json:"ok"`
		Deleted int  `json:"deleted"`
	}
	doJSON(t, http.MethodDelete, ts.URL+"/api/mappings", map[string]any{
		"ids": []string{first.ID, second.ID, second.ID},
	}, &deleted)
	if !deleted.OK || deleted.Deleted != 2 {
		t.Fatalf("unexpected batch delete response: %+v", deleted)
	}
	if _, err := application.Repo().GetByID(ctx, first.ID); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("deleted mapping should be gone, got %v", err)
	}

	raw, _ := json.Marshal(map[string]any{"ids": []string{}})
	request, _ := http.NewRequest(http.MethodPatch, ts.URL+"/api/mappings", bytes.NewReader(raw))
	request.Header.Set("Content-Type", "application/json")
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusBadRequest {
		t.Fatalf("empty batch should be rejected, got status %d", response.StatusCode)
	}
}

func TestImportMappingsAPI(t *testing.T) {
	ts, application := newTestServer(t)
	ctx := context.Background()
	existing, _, err := application.Repo().EnsureMapping(ctx, store.MappingInput{
		Platform: domain.PlatformBilibili, Kind: domain.KindGift, SourceKey: "api-import-a", Descriptor: "礼物 A", Language: "zh-Hans",
	}, nil)
	if err != nil {
		t.Fatal(err)
	}

	var result struct {
		OK      bool `json:"ok"`
		Created int  `json:"created"`
		Updated int  `json:"updated"`
	}
	doJSON(t, http.MethodPost, ts.URL+"/api/mappings/import", map[string]any{
		"mappings": []map[string]any{
			{
				"id": existing.ID, "platform": existing.Platform, "kind": existing.Kind, "source_key": existing.SourceKey,
				"name": "API 导入名称", "color": "#0F0F0F", "text_template": "API 导入模板",
			},
			{
				"id": "map_api_import_new", "platform": domain.PlatformBilibili, "kind": domain.KindGift, "source_key": "api-import-b",
				"name": "API 新增样式", "color": "#101010", "text_template": "API 新增模板", "auto_generated": true,
			},
		},
	}, &result)
	if !result.OK || result.Created != 1 || result.Updated != 1 {
		t.Fatalf("unexpected mapping import response: %+v", result)
	}
	got, err := application.Repo().GetByID(ctx, existing.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "API 导入名称" || got.TextTemplate != "API 导入模板" {
		t.Fatalf("existing style was not updated: %+v", got)
	}
	got, err = application.Repo().GetByID(ctx, "map_api_import_new")
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "API 新增样式" || !got.AutoGenerated {
		t.Fatalf("new style was not inserted: %+v", got)
	}
}

func TestHealthConfigAndDiagnostics(t *testing.T) {
	ts, application := newTestServer(t)
	var health map[string]any
	getJSON(t, ts.URL+"/api/health", &health)
	if health["ok"] != true {
		t.Fatalf("unexpected health response: %+v", health)
	}
	var configResponse struct {
		Config  config.Config  `json:"config"`
		Runtime config.Runtime `json:"runtime"`
	}
	getJSON(t, ts.URL+"/api/config", &configResponse)
	if configResponse.Runtime.DatabasePath == "" || configResponse.Config.SchemaVersion == 0 {
		t.Fatalf("unexpected config response: %+v", configResponse)
	}

	// The default empty values cannot distinguish a redacted response from
	// the editable config. Keep both the source and the webhook disabled.
	cfg := configResponse.Config
	cfg.Sources.Bilibili.Cookie = "sample-cookie"
	const target = "https://example.invalid/hook/sample-target"
	cfg.Consumers.Webhook.Rules = []config.WebhookRule{{ID: "gift", Name: "gift", Kind: "gift", URL: target}}
	if _, err := application.UpdateConfig(cfg); err != nil {
		t.Fatal(err)
	}
	var diagnostics struct {
		Version        string           `json:"version"`
		VersionDisplay string           `json:"version_display"`
		Channel        string           `json:"channel"`
		AvatarCache    avatarCacheStats `json:"avatar_cache"`
		Config         config.Config    `json:"config"`
	}
	getJSON(t, ts.URL+"/api/diagnostics", &diagnostics)
	if diagnostics.Version == "" || diagnostics.VersionDisplay == "" || diagnostics.Channel == "" {
		t.Fatal("diagnostics should include version and channel information")
	}
	cache := diagnostics.AvatarCache
	if cache.MaxEntries != avatarCacheMaxEntries || cache.MaxBytes != avatarCacheMaxBytes {
		t.Fatalf("unexpected avatar cache limits: %+v", cache)
	}
	rules := diagnostics.Config.Consumers.Webhook.Rules
	if diagnostics.Config.Sources.Bilibili.Cookie != "configured" || len(rules) != 1 || rules[0].URL != "configured" {
		t.Fatal("diagnostics should replace the cookie and webhook URL with markers")
	}
	getJSON(t, ts.URL+"/api/config", &configResponse)
	rules = configResponse.Config.Consumers.Webhook.Rules
	if configResponse.Config.Sources.Bilibili.Cookie != "configured" || len(rules) != 1 || rules[0].URL != target {
		t.Fatal("config response should hide the cookie but keep editable fields")
	}
	if got := application.Config().Sources.Bilibili.Cookie; got != "sample-cookie" {
		t.Fatalf("reading diagnostics or config changed the stored cookie: %q", got)
	}
	var state map[string]any
	getJSON(t, ts.URL+"/api/state", &state)
	if state["channel"] == "" || state["channel"] == nil {
		t.Fatalf("state should expose the build channel: %+v", state)
	}
}

func TestOverlayAllowsCrossOriginFraming(t *testing.T) {
	ts, _ := newTestServer(t)
	for _, tc := range []struct {
		path string
		want string
	}{
		{path: "/", want: "SAMEORIGIN"},
		{path: "/overlay", want: ""},
		{path: "/overlay/", want: ""},
		{path: "/api/health", want: "SAMEORIGIN"},
	} {
		response, err := http.Get(ts.URL + tc.path)
		if err != nil {
			t.Fatal(err)
		}
		response.Body.Close()
		if got := response.Header.Get("X-Frame-Options"); got != tc.want {
			t.Fatalf("GET %s: X-Frame-Options = %q, want %q", tc.path, got, tc.want)
		}
	}
}

func TestOverlayAllowsExternalImageReferrers(t *testing.T) {
	ts, _ := newTestServer(t)
	for _, tc := range []struct {
		path string
		want string
	}{
		{path: "/", want: "same-origin"},
		{path: "/overlay", want: "no-referrer"},
		{path: "/api/health", want: "same-origin"},
	} {
		response, err := http.Get(ts.URL + tc.path)
		if err != nil {
			t.Fatal(err)
		}
		response.Body.Close()
		if got := response.Header.Get("Referrer-Policy"); got != tc.want {
			t.Fatalf("GET %s: Referrer-Policy = %q, want %q", tc.path, got, tc.want)
		}
	}
}

func TestOverlayServesSeparateEntry(t *testing.T) {
	ts, _ := newTestServer(t)
	for _, tc := range []struct {
		path string
		want string
	}{
		{path: "/", want: "console"},
		{path: "/overlay", want: "overlay"},
		{path: "/overlay/", want: "overlay"},
	} {
		response, err := http.Get(ts.URL + tc.path)
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(response.Body)
		response.Body.Close()
		if !strings.Contains(string(body), tc.want) {
			t.Fatalf("GET %s: body %q does not contain %q", tc.path, body, tc.want)
		}
	}
}

func TestOverlayResourcesStayUnderOverlayPath(t *testing.T) {
	ts, _ := newTestServer(t)
	for _, tc := range []struct {
		path string
		body string
	}{
		{path: "/overlay/assets/overlay.js", body: "overlay asset"},
		{path: "/overlay/assets/overlay.css", body: "body{}"},
		{path: "/overlay/favicon.svg", body: "<title>overlay</title>"},
		{path: "/favicon.svg", body: "<title>console</title>"},
		{path: "/assets/main.js", body: "console asset"},
	} {
		response, err := http.Get(ts.URL + tc.path)
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(response.Body)
		response.Body.Close()
		if response.StatusCode != http.StatusOK {
			t.Fatalf("GET %s: status = %d, want 200", tc.path, response.StatusCode)
		}
		if !strings.Contains(string(body), tc.body) {
			t.Fatalf("GET %s: body %q does not contain %q", tc.path, body, tc.body)
		}
	}
}

func TestWebSocketSnapshotAndDemoEvent(t *testing.T) {
	ts, _ := newTestServer(t)
	wsURL := "ws" + strings.TrimPrefix(ts.URL, "http") + "/overlay/ws"
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_ = conn.SetReadDeadline(time.Now().Add(3 * time.Second))
	var snapshot map[string]any
	if err := conn.ReadJSON(&snapshot); err != nil {
		t.Fatal(err)
	}
	if snapshot["type"] != "snapshot" {
		t.Fatalf("unexpected first websocket message: %+v", snapshot)
	}

	postJSON(t, ts.URL+"/api/demo/event", map[string]any{"index": 0}, nil)
	_ = conn.SetReadDeadline(time.Now().Add(3 * time.Second))
	for {
		var payload map[string]any
		if err := conn.ReadJSON(&payload); err != nil {
			t.Fatal(err)
		}
		if payload["type"] == "message" {
			message := payload["message"].(map[string]any)
			if message["content"] != "这个界面很适合放在副屏" {
				t.Fatalf("unexpected demo message: %+v", message)
			}
			break
		}
	}

	var state struct {
		Engine map[string]any `json:"engine"`
	}
	getJSON(t, ts.URL+"/api/state", &state)
	if state.Engine["total_out"].(float64) < 1 {
		t.Fatalf("expected an emitted event, got %+v", state.Engine)
	}
}

func TestMappingListAndStatsExcludeDemoByDefault(t *testing.T) {
	ts, application := newTestServer(t)
	type counts struct {
		Kinds map[string]int `json:"kinds"`
		Total int            `json:"total"`
	}
	var before, after counts
	getJSON(t, ts.URL+"/api/mappings/stats", &before)
	for _, platform := range []string{domain.PlatformDemo, domain.PlatformBilibili} {
		if _, _, err := application.Repo().EnsureMapping(t.Context(), store.MappingInput{
			Platform: platform, Kind: domain.KindGift, SourceKey: "list-test-gift", Descriptor: "Rose",
		}, nil); err != nil {
			t.Fatal(err)
		}
	}
	var list struct {
		Total int              `json:"total"`
		Items []domain.Mapping `json:"items"`
	}
	query := ts.URL + "/api/mappings?kind=gift&q=list-test-gift"
	getJSON(t, query, &list)
	if list.Total != 1 || len(list.Items) != 1 || list.Items[0].Platform != domain.PlatformBilibili {
		t.Fatalf("expected just the non-demo gift, got %+v", list)
	}
	getJSON(t, query+"&include_demo=true&limit=1&offset=1", &list)
	if list.Total != 2 || len(list.Items) != 1 || list.Items[0].Platform != domain.PlatformDemo {
		t.Fatalf("expected the demo gift on the second page and an unpaged total, got %+v", list)
	}

	getJSON(t, ts.URL+"/api/mappings/stats", &after)
	if after.Kinds["gift"] != before.Kinds["gift"]+1 || after.Total != before.Total+1 {
		t.Fatalf("only the non-demo gift should count: before=%+v after=%+v", before, after)
	}
	sum := 0
	for _, count := range after.Kinds {
		sum += count
	}
	getJSON(t, ts.URL+"/api/mappings", &list)
	if sum != after.Total || after.Total != list.Total {
		t.Fatalf("inconsistent totals: sum=%d stats=%d list=%d", sum, after.Total, list.Total)
	}
}

type pausedConfigResponse struct {
	*httptest.ResponseRecorder
	beforeHeaders func()
}

func (w pausedConfigResponse) Header() http.Header {
	w.beforeHeaders()
	return w.ResponseRecorder.Header()
}

func TestConcurrentConfigSavesReturnTheirOwnSettings(t *testing.T) {
	ts, application := newTestServer(t)
	s := &Server{app: application, logger: slog.Default()}
	first := application.Config()
	first.Server.Port++
	second := application.Config()
	second.App.Language = "ja"
	body, err := json.Marshal(map[string]config.Config{"config": first})
	if err != nil {
		t.Fatal(err)
	}
	// Complete the second save while the first handler prepares its response.
	w := pausedConfigResponse{httptest.NewRecorder(), sync.OnceFunc(func() {
		doJSON(t, http.MethodPut, ts.URL+"/api/config", map[string]config.Config{"config": second}, nil)
	})}
	s.handlePutConfig(w, httptest.NewRequest(http.MethodPut, "/api/config", bytes.NewReader(body)))
	var response struct {
		Config          config.Config `json:"config"`
		RestartRequired []string      `json:"restart_required"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if w.Code != http.StatusOK || len(response.RestartRequired) != 1 || response.RestartRequired[0] != "server.port" {
		t.Fatalf("unexpected first save: status=%d restart=%v", w.Code, response.RestartRequired)
	}
	if got := response.Config.Server.Port; got != first.Server.Port {
		t.Fatalf("first save returned port %d from a later write, want %d", got, first.Server.Port)
	}
}

func TestUpdateConfigHotApplyAndRestartNotice(t *testing.T) {
	ts, application := newTestServer(t)
	conn, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(ts.URL, "http")+"/overlay/ws", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_ = conn.SetReadDeadline(time.Now().Add(3 * time.Second))
	if _, _, err := conn.ReadMessage(); err != nil {
		t.Fatal(err)
	}
	next := application.Config()
	next.Middleware.HistorySize = 123
	next.Consumers.Web.MaxMessages = 23
	next.App.Language = "ja"
	var update struct {
		RestartRequired []string `json:"restart_required"`
	}
	doJSON(t, http.MethodPut, ts.URL+"/api/config", map[string]config.Config{"config": next}, &update)
	if len(update.RestartRequired) != 0 || application.Config().Middleware.HistorySize != 123 {
		t.Fatalf("history changes should apply live: %+v", update)
	}
	var frame struct {
		Type   string
		Config struct {
			Language    string
			MaxMessages int `json:"max_messages"`
		}
	}
	if err := conn.ReadJSON(&frame); err != nil {
		t.Fatal(err)
	}
	if frame.Type != "config" || frame.Config.Language != "ja" || frame.Config.MaxMessages != 23 {
		t.Fatalf("connected overlay missed the new settings: %+v", frame)
	}
	next.Server.Port++
	doJSON(t, http.MethodPut, ts.URL+"/api/config", map[string]config.Config{"config": next}, &update)
	if len(update.RestartRequired) != 1 || update.RestartRequired[0] != "server.port" {
		t.Fatalf("expected only a port restart notice, got %+v", update.RestartRequired)
	}
}

func TestConfigAPIRejectsSchemaVersionMismatchAndHidesTLSFileOverrides(t *testing.T) {
	ts, application := newTestServer(t)
	var raw map[string]any
	getJSON(t, ts.URL+"/api/config", &raw)
	configMap, ok := raw["config"].(map[string]any)
	if !ok {
		t.Fatalf("missing config object: %+v", raw)
	}
	if _, ok := configMap["schema_version"]; !ok {
		t.Fatal("config response should keep schema_version for round trips")
	}
	serverMap, ok := configMap["server"].(map[string]any)
	if !ok {
		t.Fatalf("missing config.server object: %+v", configMap)
	}
	for _, key := range []string{"tls_cert_file", "tls_key_file"} {
		if _, ok := serverMap[key]; ok {
			t.Fatalf("config response should omit %s", key)
		}
	}

	next := application.Config()
	next.SchemaVersion++
	next.Middleware.HistorySize = 321
	body, err := json.Marshal(map[string]config.Config{"config": next})
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodPut, "/api/config", bytes.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	ts.Config.Handler.ServeHTTP(w, request)
	var payload struct {
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if w.Code != http.StatusBadRequest || payload.Error.Code != "invalid_config" || !strings.Contains(payload.Error.Message, "schema_version") {
		t.Fatalf("unexpected mismatch response: status=%d error=%+v", w.Code, payload.Error)
	}
	if got := application.Config().SchemaVersion; got != config.Default().SchemaVersion {
		t.Fatalf("rejected save changed schema_version to %d", got)
	}
	if got := application.Config().Middleware.HistorySize; got != config.Default().Middleware.HistorySize {
		t.Fatalf("rejected save changed history_size to %d", got)
	}
}

func TestInvalidConfigJSONLeavesLiveAndSavedSettingsIntact(t *testing.T) {
	ts, application := newTestServer(t)
	path := application.RuntimeInfo().ConfigPath
	current := application.Config()
	if err := config.Save(path, current); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	next := current
	next.Middleware.HistorySize++
	raw, err := json.Marshal(map[string]config.Config{"config": next})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, body, detail string
	}{
		{"fractional timeout", `{"config":{"consumers":{"webhook":{"timeout_ms":100.5}}}}`, "consumers.webhook.timeout_ms"},
		{"unknown field", `{"config":{"middleware":{"history_sise":80}}}`, "history_sise"},
		{"runtime cert file", `{"config":{"server":{"tls_cert_file":"/tmp/cert.pem"}}}`, "tls_cert_file"},
		{"runtime key file", `{"config":{"server":{"tls_key_file":"/tmp/key.pem"}}}`, "tls_key_file"},
		{"invalid syntax", `{"config":}`, "json"},
		{"second document", string(raw) + ` {}`, ""},
		{"over two MiB", strings.Repeat(" ", 2<<20) + string(raw), ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPut, "/api/config", strings.NewReader(tc.body))
			req.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			ts.Config.Handler.ServeHTTP(w, req)
			var response struct {
				Error struct{ Code, Message string }
			}
			if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
				t.Fatal(err)
			}
			if w.Code != http.StatusBadRequest || response.Error.Code != "bad_json" ||
				response.Error.Message == "" || !strings.Contains(response.Error.Message, tc.detail) {
				t.Errorf("unexpected response: %d %+v", w.Code, response.Error)
			}
			if got := application.Config().Middleware.HistorySize; got != current.Middleware.HistorySize {
				t.Errorf("rejected config changed live history size to %d", got)
			}
			after, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(before, after) {
				t.Error("rejected config changed the saved TOML")
			}
		})
	}
}

func TestFirewallFixRejectsLoopbackListener(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Default()
	cfg.Server.Host = "127.0.0.1"
	cfg.Server.Port = 0
	runtime := config.Runtime{
		ConfigPath:   filepath.Join(dir, "config.toml"),
		ConfigDir:    dir,
		DataDir:      filepath.Join(dir, "data"),
		DatabasePath: filepath.Join(dir, "data", "live-rechat.db"),
	}
	if err := os.MkdirAll(filepath.Dir(runtime.DatabasePath), 0o755); err != nil {
		t.Fatal(err)
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	application, err := app.New(cfg, runtime, logger)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	application.Start(ctx)
	s := New(application, logger, fstest.MapFS{})
	if _, err := s.Listen(); err != nil {
		cancel()
		application.Stop()
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = s.listener.Close()
		cancel()
		application.Stop()
	})

	request := httptest.NewRequest(http.MethodPost, "/api/server/firewall/fix", nil)
	request.RemoteAddr = "127.0.0.1:1234"
	recorder := httptest.NewRecorder()
	s.handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("POST firewall fix on loopback: status %d body %s", recorder.Code, recorder.Body.String())
	}
	var body struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Error.Code != "loopback_only" {
		t.Fatalf("unexpected firewall error: %+v", body)
	}

	remoteRequest := httptest.NewRequest(http.MethodPost, "/api/server/firewall/fix", nil)
	remoteRequest.RemoteAddr = "192.0.2.1:1234"
	remoteRecorder := httptest.NewRecorder()
	s.handler.ServeHTTP(remoteRecorder, remoteRequest)
	if remoteRecorder.Code != http.StatusForbidden {
		t.Fatalf("POST firewall fix from a remote caller: status %d body %s", remoteRecorder.Code, remoteRecorder.Body.String())
	}
	if err := json.Unmarshal(remoteRecorder.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Error.Code != "firewall_local_only" {
		t.Fatalf("unexpected remote firewall error: %+v", body)
	}
}

func TestWebhookTestEndpoint(t *testing.T) {
	ts, _ := newTestServer(t)
	received := make(chan string, 1)
	hook := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		received <- r.Header.Get("X-Live-Rechat-Rule") + " " + string(body)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer hook.Close()

	var current struct {
		Config config.Config `json:"config"`
	}
	getJSON(t, ts.URL+"/api/config", &current)
	current.Config.Consumers.Webhook = config.WebhookConfig{
		Enabled: true, TimeoutMS: 2000,
		Rules: []config.WebhookRule{{
			ID: "gift-hook", Name: "礼物推送", Enabled: true,
			Platforms: []string{"bilibili"}, Kind: "gift", URL: hook.URL,
		}},
	}
	raw, _ := json.Marshal(current.Config)
	request, _ := http.NewRequest(http.MethodPut, ts.URL+"/api/config", bytes.NewReader([]byte(`{"config":`+string(raw)+`}`)))
	request.Header.Set("Content-Type", "application/json")
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(response.Body)
		t.Fatalf("webhook config was rejected: %d %s", response.StatusCode, body)
	}

	var result map[string]any
	postJSON(t, ts.URL+"/api/consumers/webhook/test", map[string]string{"rule_id": "gift-hook"}, &result)
	select {
	case body := <-received:
		if !strings.HasPrefix(body, "gift-hook ") || !strings.Contains(body, `"test":true`) {
			t.Fatalf("unexpected webhook payload: %s", body)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("webhook endpoint did not receive the test push")
	}

	var state struct {
		Webhook struct {
			Delivered uint64 `json:"delivered"`
		} `json:"webhook"`
	}
	getJSON(t, ts.URL+"/api/state", &state)
	if state.Webhook.Delivered != 1 {
		t.Fatalf("unexpected webhook state: %+v", state.Webhook)
	}
}

func TestDGLabPairingEndpoint(t *testing.T) {
	ts, _ := newTestServer(t)
	var pairing struct {
		TargetID string   `json:"target_id"`
		URLs     []string `json:"urls"`
		Loopback bool     `json:"loopback"`
		HTTPS    bool     `json:"https"`
	}
	getJSON(t, ts.URL+"/api/consumers/dglab/pairing", &pairing)
	if pairing.TargetID == "" {
		t.Fatal("pairing id is empty")
	}
	if len(pairing.URLs) != 1 || !strings.HasPrefix(pairing.URLs[0], "ws://127.0.0.1:") {
		t.Fatalf("unexpected pairing urls: %+v", pairing.URLs)
	}
	if !strings.Contains(pairing.URLs[0], "/dglab?tid="+pairing.TargetID) {
		t.Fatalf("pairing url does not carry the id: %s", pairing.URLs[0])
	}
	if !pairing.Loopback || pairing.HTTPS {
		t.Fatalf("unexpected pairing state: %+v", pairing)
	}

	response, err := http.Get(ts.URL + "/dglab?tid=wrong")
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusNotFound {
		t.Fatalf("unknown pairing id must be rejected, got %d", response.StatusCode)
	}

	var state struct {
		DGLab struct {
			Enabled bool `json:"enabled"`
		} `json:"dglab"`
	}
	getJSON(t, ts.URL+"/api/state", &state)
	if state.DGLab.Enabled {
		t.Fatal("dglab is disabled by default")
	}
}

func TestDGLabRefreshEndpoint(t *testing.T) {
	ts, _ := newTestServer(t)
	var result struct {
		OK      bool `json:"ok"`
		Clients int  `json:"clients"`
	}
	postJSON(t, ts.URL+"/api/consumers/dglab/refresh", map[string]any{}, &result)
	if !result.OK || result.Clients != 0 {
		t.Fatalf("unexpected refresh result: %+v", result)
	}
}

func TestDGLabWaveformPreviewEndpoint(t *testing.T) {
	ts, _ := newTestServer(t)
	var preview struct {
		Speed      int  `json:"speed"`
		Sections   int  `json:"sections"`
		RestMS     int  `json:"rest_ms"`
		DurationMS int  `json:"duration_ms"`
		RenderedMS int  `json:"rendered_ms"`
		Frames     int  `json:"frames"`
		Truncated  bool `json:"truncated"`
		Samples    []struct {
			TimeMS    int `json:"time_ms"`
			Amplitude int `json:"amplitude"`
			PeriodMS  int `json:"period_ms"`
			Section   int `json:"section"`
		} `json:"samples"`
	}
	postJSON(t, ts.URL+"/api/consumers/dglab/waveform/preview", map[string]any{
		"text": "Dungeonlab+pulse:35,1,8=0,20,0,1,1/0-1,100-1",
	}, &preview)
	if preview.Speed != 1 || preview.Sections != 1 || preview.RestMS != 3500 {
		t.Fatalf("unexpected preview summary: %+v", preview)
	}
	if preview.DurationMS != 3700 || preview.RenderedMS != 3700 || preview.Frames != 37 || preview.Truncated {
		t.Fatalf("unexpected preview timing: %+v", preview)
	}
	if len(preview.Samples) != 148 {
		t.Fatalf("preview samples = %d, want 148", len(preview.Samples))
	}
	if preview.Samples[8].Section != 0 || preview.Samples[8].Amplitude != 0 {
		t.Fatalf("unexpected rest sample: %+v", preview.Samples[8])
	}

	var builtin struct {
		Sections   int  `json:"sections"`
		Speed      int  `json:"speed"`
		RestMS     int  `json:"rest_ms"`
		DurationMS int  `json:"duration_ms"`
		RenderedMS int  `json:"rendered_ms"`
		Frames     int  `json:"frames"`
		Truncated  bool `json:"truncated"`
		Samples    []struct {
			TimeMS    int `json:"time_ms"`
			Amplitude int `json:"amplitude"`
			PeriodMS  int `json:"period_ms"`
			Section   int `json:"section"`
		} `json:"samples"`
	}
	postJSON(t, ts.URL+"/api/consumers/dglab/waveform/preview", map[string]any{"waveform": "tide"}, &builtin)
	if builtin.Sections != 1 || builtin.Speed != 1 || builtin.RestMS != 0 || builtin.DurationMS != 2300 {
		t.Fatalf("unexpected built-in summary: %+v", builtin)
	}
	if builtin.Frames != 23 || len(builtin.Samples) != 92 || builtin.Truncated {
		t.Fatalf("unexpected built-in timing: %+v", builtin)
	}
	if builtin.Samples[0].Section != 1 || builtin.Samples[0].Amplitude != 0 || builtin.Samples[0].PeriodMS != 10 {
		t.Fatalf("unexpected built-in sample: %+v", builtin.Samples[0])
	}

	body, _ := json.Marshal(map[string]string{"text": "not a pulse file"})
	response, err := http.Post(ts.URL+"/api/consumers/dglab/waveform/preview", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusBadRequest {
		t.Fatalf("invalid waveform status = %d, want 400", response.StatusCode)
	}
	var failure struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if err := json.NewDecoder(response.Body).Decode(&failure); err != nil {
		t.Fatal(err)
	}
	if failure.Error.Code != "dglab_waveform_invalid" {
		t.Fatalf("unexpected error code: %+v", failure)
	}
}

func TestCheckUpdateRefreshesState(t *testing.T) {
	ts, application := newTestServer(t)
	tag, latest := newerRelease(t)
	releaseServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(fmt.Sprintf(`{"tag_name":%q}`, tag)))
	}))
	defer releaseServer.Close()
	application.SetUpdateChecker(&update.Checker{Client: releaseServer.Client(), APIURL: releaseServer.URL})

	var status struct {
		State  string `json:"state"`
		Latest string `json:"latest"`
	}
	postJSON(t, ts.URL+"/api/update/check", nil, &status)
	if status.State != string(update.StateAvailable) || status.Latest != latest {
		t.Fatalf("unexpected update response: %+v", status)
	}

	var state struct {
		Update *struct {
			Latest string `json:"latest"`
		} `json:"update"`
	}
	getJSON(t, ts.URL+"/api/state", &state)
	if state.Update == nil || state.Update.Latest != latest {
		t.Fatalf("state does not expose the release check: %+v", state.Update)
	}
}

func TestStartupUpdateCheckAppearsInState(t *testing.T) {
	ts, application := newTestServer(t)
	tag, latest := newerRelease(t)
	releaseServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(fmt.Sprintf(`{"tag_name":%q}`, tag)))
	}))
	defer releaseServer.Close()
	application.SetUpdateChecker(&update.Checker{Client: releaseServer.Client(), APIURL: releaseServer.URL})

	// main starts the silent check right after the layers start; the console
	// reads its result from /api/state on the next poll.
	application.RefreshUpdate(context.Background())

	var state struct {
		Update *update.Status `json:"update"`
	}
	getJSON(t, ts.URL+"/api/state", &state)
	if state.Update == nil {
		t.Fatal("state does not contain the startup release check")
	}
	if state.Update.State != update.StateAvailable || state.Update.Latest != latest {
		t.Fatalf("unexpected startup check result: %+v", state.Update)
	}
}

// newerRelease returns a tag far above the running build so the wiring tests do
// not need a new fixture after every version bump.
func newerRelease(t *testing.T) (tag, latest string) {
	t.Helper()
	raw := strings.TrimPrefix(version.Version, "v")
	majorText, rest, _ := strings.Cut(raw, ".")
	major, err := strconv.Atoi(majorText)
	if err != nil {
		t.Fatalf("cannot parse the build version %q: %v", version.Version, err)
	}
	if rest == "" {
		rest = "0.0"
	}
	latest = fmt.Sprintf("%d.%s", major+100, rest)
	return "v" + latest, latest
}

func TestClearQueueEndpoint(t *testing.T) {
	ts, application := newTestServer(t)
	application.EmitEvent(domain.Event{
		Platform: domain.PlatformBilibili, Source: "test", Kind: domain.KindMessage,
		Content: "queue entry", User: domain.User{ID: "u1", Name: "viewer"}, OccurredAt: time.Now(),
	})
	application.EmitEvent(domain.Event{
		Platform: domain.PlatformBilibili, Source: "test", Kind: domain.KindEnter,
		SourceID: "enter:viewer", User: domain.User{ID: "u1", Name: "viewer"}, OccurredAt: time.Now(),
	})
	deadline := time.Now().Add(2 * time.Second)
	for application.WebConsumer().Status().Present == 0 || application.EngineStats().History != 2 {
		if time.Now().After(deadline) {
			t.Fatal("the queue and present list did not populate")
		}
		time.Sleep(5 * time.Millisecond)
	}

	var result struct {
		OK      bool `json:"ok"`
		Cleared int  `json:"cleared"`
	}
	postJSON(t, ts.URL+"/api/queue/clear", map[string]any{}, &result)
	if !result.OK || result.Cleared != 2 {
		t.Fatalf("unexpected clear response: %+v", result)
	}
	if stats := application.EngineStats(); stats.History != 0 {
		t.Fatalf("queue should be empty after the clear, got %d", stats.History)
	}
	if status := application.WebConsumer().Status(); status.Present != 0 || status.Messages != 0 {
		t.Fatalf("expected empty overlay and present list after clear, got %+v", status)
	}
}

func TestClearQueueEndpointDropsWebhookPending(t *testing.T) {
	ts, application := newTestServer(t)
	var mu sync.Mutex
	requests := 0
	started := make(chan struct{})
	release := make(chan struct{})
	released := false
	hook := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		mu.Lock()
		requests++
		first := requests == 1
		mu.Unlock()
		if first {
			close(started)
			<-release
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer hook.Close()
	defer func() {
		if !released {
			close(release)
		}
	}()

	var current struct {
		Config config.Config `json:"config"`
	}
	getJSON(t, ts.URL+"/api/config", &current)
	current.Config.Consumers.Webhook = config.WebhookConfig{
		Enabled: true, TimeoutMS: 2000,
		Rules: []config.WebhookRule{{
			ID: "gift-hook", Name: "gift hook", Enabled: true,
			Platforms: []string{"bilibili"}, Kind: "gift", URL: hook.URL,
		}},
	}
	raw, _ := json.Marshal(current.Config)
	request, _ := http.NewRequest(http.MethodPut, ts.URL+"/api/config", bytes.NewReader([]byte(`{"config":`+string(raw)+`}`)))
	request.Header.Set("Content-Type", "application/json")
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(response.Body)
		t.Fatalf("webhook config was rejected: %d %s", response.StatusCode, body)
	}

	for i := 0; i < 4; i++ {
		application.EmitEvent(domain.Event{
			Platform: domain.PlatformBilibili, Source: "test", Kind: domain.KindGift,
			SourceID: "gift:slow", Descriptor: "gift", Amount: 15, Currency: "CNY",
			User: domain.User{ID: "u1", Name: "viewer"}, OccurredAt: time.Now(),
		})
	}
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("the first webhook delivery did not start")
	}
	deadline := time.Now().Add(2 * time.Second)
	for application.Webhook().Snapshot().Queued != 3 {
		if time.Now().After(deadline) {
			t.Fatalf("pending webhook deliveries did not queue: %+v", application.Webhook().Snapshot())
		}
		time.Sleep(5 * time.Millisecond)
	}

	var result struct {
		OK      bool `json:"ok"`
		Cleared int  `json:"cleared"`
	}
	postJSON(t, ts.URL+"/api/queue/clear", map[string]any{}, &result)
	if !result.OK || result.Cleared != 4 {
		t.Fatalf("unexpected clear response: %+v", result)
	}
	if queued := application.Webhook().Snapshot().Queued; queued != 0 {
		t.Fatalf("webhook pending queue should be empty after the clear, got %d", queued)
	}
	close(release)
	released = true
	deadline = time.Now().Add(2 * time.Second)
	for application.Webhook().Snapshot().Delivered != 1 {
		if time.Now().After(deadline) {
			t.Fatalf("the in-flight request was not delivered: %+v", application.Webhook().Snapshot())
		}
		time.Sleep(5 * time.Millisecond)
	}
	time.Sleep(100 * time.Millisecond)
	mu.Lock()
	total := requests
	mu.Unlock()
	if total != 1 {
		t.Fatalf("cleared webhook deliveries were sent: got %d requests", total)
	}
}
