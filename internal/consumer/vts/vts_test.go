package vts

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"image/png"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"github.com/ohmykreee/live-rechat/assets"
	"github.com/ohmykreee/live-rechat/internal/config"
	"github.com/ohmykreee/live-rechat/internal/domain"
)

type fakeVTS struct {
	server *httptest.Server

	mu sync.Mutex

	version       string
	token         string
	nextToken     string
	denyToken     bool
	rejectAuth    bool
	rejectReason  string
	beforeState   func()
	active        map[*websocket.Conn]bool
	connectionSeq int

	tokenRequests  int
	authRequests   int
	tokenIcon      string
	authIcon       string
	subscribeCount int
	created        []config.VTSParameter
	failParameters map[string]bool
	hotkeys        []Hotkey
	defaultParams  []Parameter
	customParams   []Parameter
	modelLoaded    bool
	modelName      string
	modelID        string
	hotkeyTriggers []string
	injections     []injectedValue
	rejectInjects  bool
	holdTriggers   chan struct{}
	triggerEntered chan struct{}
	holdInjections chan struct{}
	injectEntered  chan struct{}
}

type injectedValue struct {
	Name  string
	Value float64
}

func newFakeVTS(t *testing.T) *fakeVTS {
	t.Helper()
	fake := &fakeVTS{
		version:        "1.9.0",
		token:          "test-token-123",
		nextToken:      "test-token-123",
		active:         map[*websocket.Conn]bool{},
		modelLoaded:    true,
		modelName:      "Test Model",
		modelID:        "0123456789abcdef0123456789abcdef",
		hotkeys:        []Hotkey{{ID: "hk-1", Name: "Wave", Type: "TriggerAnimation", Description: "Wave hello"}},
		defaultParams:  []Parameter{{Name: "FaceAngleX", AddedBy: "VTube Studio", Min: -30, Max: 30}},
		created:        []config.VTSParameter{},
		failParameters: map[string]bool{},
	}
	upgrader := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
	fake.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		fake.mu.Lock()
		fake.active[conn] = true
		fake.connectionSeq++
		fake.mu.Unlock()
		defer func() {
			fake.mu.Lock()
			delete(fake.active, conn)
			fake.mu.Unlock()
			_ = conn.Close()
		}()
		for {
			_, payload, err := conn.ReadMessage()
			if err != nil {
				return
			}
			var request envelope
			if err := json.Unmarshal(payload, &request); err != nil {
				continue
			}
			fake.handle(conn, request)
		}
	}))
	t.Cleanup(fake.server.Close)
	return fake
}

func (f *fakeVTS) handle(conn *websocket.Conn, request envelope) {
	if request.MessageType == "APIStateRequest" && f.beforeState != nil {
		f.beforeState()
	}
	responseType := strings.TrimSuffix(request.MessageType, "Request") + "Response"
	var data any = map[string]any{}
	f.mu.Lock()
	switch request.MessageType {
	case "APIStateRequest":
		responseType = "APIStateResponse"
		data = map[string]any{"active": true, "vTubeStudioVersion": f.version, "currentSessionAuthenticated": false}
	case "AuthenticationTokenRequest":
		f.tokenRequests++
		var body struct {
			PluginIcon string `json:"pluginIcon"`
		}
		_ = json.Unmarshal(request.Data, &body)
		f.tokenIcon = body.PluginIcon
		if f.denyToken {
			f.mu.Unlock()
			f.writeResponse(conn, request.RequestID, "APIError", map[string]any{"errorID": 50, "message": "User has denied API access for your plugin."})
			return
		}
		if f.nextToken != "" {
			f.token = f.nextToken
		}
		responseType = "AuthenticationTokenResponse"
		data = map[string]any{"authenticationToken": f.token}
	case "AuthenticationRequest":
		f.authRequests++
		var body struct {
			Token      string `json:"authenticationToken"`
			PluginIcon string `json:"pluginIcon"`
		}
		_ = json.Unmarshal(request.Data, &body)
		f.authIcon = body.PluginIcon
		ok := !f.rejectAuth && body.Token == f.token && f.token != ""
		reason := "Token valid."
		if !ok {
			reason = "Token invalid."
			if f.rejectReason != "" {
				reason = f.rejectReason
			}
		}
		responseType = "AuthenticationResponse"
		data = map[string]any{"authenticated": ok, "reason": reason}
	case "EventSubscriptionRequest":
		f.subscribeCount++
		responseType = "EventSubscriptionResponse"
		data = map[string]any{"subscribedEventCount": 1, "subscribedEvents": []string{"ModelLoadedEvent"}}
	case "HotkeysInCurrentModelRequest":
		if !f.modelLoaded {
			responseType = "HotkeysInCurrentModelResponse"
			data = map[string]any{"modelLoaded": false, "availableHotkeys": []any{}}
			break
		}
		hotkeys := make([]map[string]any, 0, len(f.hotkeys))
		for _, hotkey := range f.hotkeys {
			hotkeys = append(hotkeys, map[string]any{
				"name": hotkey.Name, "type": hotkey.Type, "description": hotkey.Description,
				"file": hotkey.File, "hotkeyID": hotkey.ID,
			})
		}
		responseType = "HotkeysInCurrentModelResponse"
		data = map[string]any{"modelLoaded": true, "modelName": f.modelName, "modelID": f.modelID, "availableHotkeys": hotkeys}
	case "InputParameterListRequest":
		custom := make([]map[string]any, 0, len(f.customParams))
		for _, p := range f.customParams {
			custom = append(custom, map[string]any{
				"name": p.Name, "addedBy": p.AddedBy, "value": p.Value, "min": p.Min, "max": p.Max, "defaultValue": p.DefaultValue,
			})
		}
		defaults := make([]map[string]any, 0, len(f.defaultParams))
		for _, p := range f.defaultParams {
			defaults = append(defaults, map[string]any{
				"name": p.Name, "addedBy": p.AddedBy, "value": p.Value, "min": p.Min, "max": p.Max, "defaultValue": p.DefaultValue,
			})
		}
		responseType = "InputParameterListResponse"
		data = map[string]any{"customParameters": custom, "defaultParameters": defaults}
	case "ParameterCreationRequest":
		var body struct {
			Name         string  `json:"parameterName"`
			Explanation  string  `json:"explanation"`
			Min          float64 `json:"min"`
			Max          float64 `json:"max"`
			DefaultValue float64 `json:"defaultValue"`
		}
		_ = json.Unmarshal(request.Data, &body)
		if f.failParameters[body.Name] {
			f.mu.Unlock()
			f.writeResponse(conn, request.RequestID, "APIError", map[string]any{"errorID": 1, "message": "parameter creation rejected"})
			return
		}
		f.created = append(f.created, config.VTSParameter{
			Name: body.Name, Explanation: body.Explanation, Min: body.Min, Max: body.Max, DefaultValue: body.DefaultValue,
		})
		replaced := false
		for i := range f.customParams {
			if f.customParams[i].Name == body.Name {
				f.customParams[i].Min = body.Min
				f.customParams[i].Max = body.Max
				f.customParams[i].DefaultValue = body.DefaultValue
				replaced = true
				break
			}
		}
		if !replaced {
			f.customParams = append(f.customParams, Parameter{
				Name: body.Name, AddedBy: pluginName, Min: body.Min, Max: body.Max, DefaultValue: body.DefaultValue,
			})
		}
		responseType = "ParameterCreationResponse"
		data = map[string]any{"parameterName": body.Name}
	case "HotkeyTriggerRequest":
		var body struct {
			HotKeyID string `json:"hotkeyID"`
		}
		_ = json.Unmarshal(request.Data, &body)
		f.hotkeyTriggers = append(f.hotkeyTriggers, body.HotKeyID)
		hold := f.holdTriggers
		entered := f.triggerEntered
		f.mu.Unlock()
		if entered != nil {
			select {
			case entered <- struct{}{}:
			default:
			}
		}
		if hold != nil {
			<-hold
		}
		f.writeResponse(conn, request.RequestID, "HotkeyTriggerResponse", map[string]any{"hotkeyID": body.HotKeyID})
		return
	case "InjectParameterDataRequest":
		var body struct {
			Mode            string `json:"mode"`
			ParameterValues []struct {
				ID    string  `json:"id"`
				Value float64 `json:"value"`
			} `json:"parameterValues"`
		}
		_ = json.Unmarshal(request.Data, &body)
		for _, value := range body.ParameterValues {
			f.injections = append(f.injections, injectedValue{Name: value.ID, Value: value.Value})
		}
		if f.rejectInjects {
			f.mu.Unlock()
			f.writeResponse(conn, request.RequestID, "APIError", map[string]any{"errorID": 1100, "message": "parameter not found"})
			return
		}
		responseType = "InjectParameterDataResponse"
		hold := f.holdInjections
		entered := f.injectEntered
		f.mu.Unlock()
		if entered != nil {
			select {
			case entered <- struct{}{}:
			default:
			}
		}
		if hold != nil {
			<-hold
		}
		f.writeResponse(conn, request.RequestID, responseType, data)
		return
	default:
		f.mu.Unlock()
		f.writeResponse(conn, request.RequestID, "APIError", map[string]any{"errorID": 999, "message": "unsupported request in test"})
		return
	}
	f.mu.Unlock()
	f.writeResponse(conn, request.RequestID, responseType, data)
}

func (f *fakeVTS) writeResponse(conn *websocket.Conn, requestID, messageType string, data any) {
	raw, _ := json.Marshal(data)
	payload, _ := json.Marshal(map[string]any{
		"apiName": vtsAPIName, "apiVersion": vtsAPIVersion, "timestamp": time.Now().UnixMilli(),
		"requestID": requestID, "messageType": messageType, "data": json.RawMessage(raw),
	})
	// One writer per connection is enough in the fake. A test that sends a
	// model event concurrently uses broadcast, which uses this same mutex.
	f.mu.Lock()
	defer f.mu.Unlock()
	_ = conn.WriteMessage(websocket.TextMessage, payload)
}

func (f *fakeVTS) setHotkeys(hotkeys ...Hotkey) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.hotkeys = hotkeys
}

func (f *fakeVTS) broadcast(messageType string, data any) {
	f.mu.Lock()
	defer f.mu.Unlock()
	raw, _ := json.Marshal(data)
	payload, _ := json.Marshal(map[string]any{
		"apiName": vtsAPIName, "apiVersion": vtsAPIVersion, "timestamp": time.Now().UnixMilli(),
		"messageType": messageType, "data": json.RawMessage(raw),
	})
	for conn := range f.active {
		_ = conn.WriteMessage(websocket.TextMessage, payload)
	}
}

func (f *fakeVTS) activeCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.active)
}

func (f *fakeVTS) injectedValues() []injectedValue {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]injectedValue(nil), f.injections...)
}

func pendingResetCount(consumer *Consumer) int {
	consumer.mu.RLock()
	defer consumer.mu.RUnlock()
	return len(consumer.resetTimers)
}

func (f *fakeVTS) config(token string) config.VTSConfig {
	parsed, _ := url.Parse(f.server.URL)
	port, _ := strconv.Atoi(parsed.Port())
	return config.VTSConfig{Enabled: true, Host: parsed.Hostname(), Port: port, AuthenticationToken: token}
}

func testLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func waitFor(t *testing.T, timeout time.Duration, what string, condition func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if condition() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

func waitConnected(t *testing.T, consumer *Consumer) Status {
	t.Helper()
	var status Status
	waitFor(t, 3*time.Second, "vts connection and initial assets", func() bool {
		status = consumer.Snapshot()
		return status.Connected && len(status.Hotkeys) > 0 && len(status.Parameters) > 0
	})
	return status
}

func giftMessage(amount float64, platform string) domain.Message {
	return domain.Message{
		ID: "m_1", Time: time.Now(), Platform: platform, Source: "gift", Kind: domain.KindGift,
		User: domain.User{ID: "42", Name: "viewer"}, Amount: amount, Currency: "CNY",
	}
}

func TestVerifyConnectAndForgetLifecycle(t *testing.T) {
	fake := newFakeVTS(t)
	cfg := fake.config("")
	consumer := New(cfg, testLogger())
	defer consumer.Stop()

	status := consumer.Snapshot()
	if status.Verified || status.Connected || status.Connection != connectionUnverified {
		t.Fatalf("unexpected initial status: %+v", status)
	}
	if err := consumer.Reconnect(); !errors.Is(err, errNotVerified) {
		t.Fatalf("reconnect without verification should fail, got %v", err)
	}

	token, err := consumer.Verify(context.Background())
	if err != nil {
		t.Fatalf("verify failed: %v", err)
	}
	if token != "test-token-123" {
		t.Fatalf("token = %q", token)
	}
	fake.mu.Lock()
	tokenRequests, authRequests := fake.tokenRequests, fake.authRequests
	fake.mu.Unlock()
	if tokenRequests != 1 || authRequests != 1 {
		t.Fatalf("verification requests = %d/%d, want 1/1", tokenRequests, authRequests)
	}

	cfg.AuthenticationToken = token
	if err := consumer.Apply(cfg); err != nil {
		t.Fatal(err)
	}
	waitConnected(t, consumer)
	if active := fake.activeCount(); active != 1 {
		t.Fatalf("active connections = %d, want 1", active)
	}
	if _, err := consumer.Verify(context.Background()); err == nil || !strings.Contains(err.Error(), "forget") {
		t.Fatalf("second verification should require forgetting first, got %v", err)
	}

	cfg.AuthenticationToken = ""
	if err := consumer.Apply(cfg); err != nil {
		t.Fatal(err)
	}
	status = consumer.Snapshot()
	if status.Verified || status.Connected || status.Connection != connectionUnverified {
		t.Fatalf("forgetting did not clear the connection: %+v", status)
	}
	waitFor(t, 2*time.Second, "old connection closed", func() bool { return fake.activeCount() == 0 })

	tokenAgain, err := consumer.Verify(context.Background())
	if err != nil || tokenAgain != token {
		t.Fatalf("verify after forget = %q, %v", tokenAgain, err)
	}
}

func TestAuthenticationTokenRequestIncludesPluginIcon(t *testing.T) {
	fake := newFakeVTS(t)
	consumer := New(fake.config(""), testLogger())
	defer consumer.Stop()

	if _, err := consumer.Verify(context.Background()); err != nil {
		t.Fatalf("verify failed: %v", err)
	}
	fake.mu.Lock()
	encoded, authIcon := fake.tokenIcon, fake.authIcon
	fake.mu.Unlock()
	if encoded == "" {
		t.Fatal("authentication token request did not include pluginIcon")
	}
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		t.Fatalf("pluginIcon is not raw base64: %v", err)
	}
	if !bytes.Equal(raw, assets.VTSPluginIcon) {
		t.Fatal("pluginIcon does not match the embedded application icon")
	}
	iconConfig, err := png.DecodeConfig(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("pluginIcon is not a PNG image: %v", err)
	}
	if iconConfig.Width != 128 || iconConfig.Height != 128 {
		t.Fatalf("pluginIcon dimensions = %dx%d, want 128x128", iconConfig.Width, iconConfig.Height)
	}
	if authIcon != "" {
		t.Fatal("authentication request should not send pluginIcon again")
	}
}

func TestAuthenticationDenialAndRejectionAreActionable(t *testing.T) {
	fake := newFakeVTS(t)
	fake.denyToken = true
	consumer := New(fake.config(""), testLogger())
	defer consumer.Stop()
	if _, err := consumer.Verify(context.Background()); err == nil || !strings.Contains(err.Error(), "denied") {
		t.Fatalf("denied verification should explain the refusal, got %v", err)
	}

	fake.denyToken = false
	fake.token = "saved-token"
	fake.rejectAuth = true
	cfg := fake.config("saved-token")
	if err := consumer.Apply(cfg); err != nil {
		t.Fatal(err)
	}
	waitFor(t, 3*time.Second, "authentication failure status", func() bool {
		status := consumer.Snapshot()
		return status.Connection == connectionRetrying && strings.Contains(status.LastError, "forget the verification")
	})
	if status := consumer.Snapshot(); status.Connected {
		t.Fatalf("rejected authentication must not report connected: %+v", status)
	}
}

func TestApplySwitchesOneConnectionAtATime(t *testing.T) {
	first := newFakeVTS(t)
	second := newFakeVTS(t)
	first.nextToken = "token-first"
	first.token = "token-first"
	second.nextToken = "token-second"
	second.token = "token-second"
	cfg := first.config("")
	consumer := New(cfg, testLogger())
	defer consumer.Stop()
	token, err := consumer.Verify(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	cfg.AuthenticationToken = token
	if err := consumer.Apply(cfg); err != nil {
		t.Fatal(err)
	}
	waitConnected(t, consumer)
	if first.activeCount() != 1 || second.activeCount() != 0 {
		t.Fatalf("unexpected active connections before switch: %d/%d", first.activeCount(), second.activeCount())
	}

	next := second.config("token-second")
	if err := consumer.Apply(next); err != nil {
		t.Fatal(err)
	}
	waitFor(t, 3*time.Second, "new instance connected", func() bool {
		status := consumer.Snapshot()
		return status.Connected && strings.HasPrefix(status.Target, next.Host+":")
	})
	waitFor(t, 2*time.Second, "old instance disconnected", func() bool { return first.activeCount() == 0 })
	if active := second.activeCount(); active != 1 {
		t.Fatalf("second instance active connections = %d, want 1", active)
	}
}

func TestRulesTriggerHotkeyOrParameterAndStopAtFirstMatch(t *testing.T) {
	fake := newFakeVTS(t)
	fake.customParams = append(fake.customParams, Parameter{Name: "GiftMood", AddedBy: "other-plugin", Min: 0, Max: 1})
	cfg := fake.config("test-token-123")
	cfg.Rules = []config.VTSRule{
		{
			ID: "hotkey", Name: "hotkey", Enabled: true, Platforms: []string{"bilibili"}, Kind: "gift",
			MinAmount: 10, Action: "hotkey", HotkeyID: "hk-1",
		},
		{
			ID: "parameter", Name: "parameter", Enabled: true, Platforms: []string{"bilibili"}, Kind: "gift",
			Action: "parameter", ParameterName: "GiftMood", Value: 0.75,
		},
		{
			ID: "lower", Name: "lower", Enabled: true, Platforms: []string{"bilibili"}, Kind: "gift",
			Action: "hotkey", HotkeyID: "hk-2",
		},
	}
	consumer := New(cfg, testLogger())
	defer consumer.Stop()
	waitConnected(t, consumer)

	consumer.Consume(giftMessage(15, "bilibili"))
	waitFor(t, 2*time.Second, "hotkey trigger", func() bool {
		fake.mu.Lock()
		defer fake.mu.Unlock()
		return len(fake.hotkeyTriggers) == 1
	})
	fake.mu.Lock()
	if got := fake.hotkeyTriggers[0]; got != "hk-1" {
		t.Fatalf("hotkey trigger = %q, want hk-1", got)
	}
	if len(fake.injections) != 0 {
		t.Fatalf("lower or non-matching actions fired: %+v", fake.injections)
	}
	fake.mu.Unlock()

	consumer.Consume(giftMessage(5, "bilibili"))
	waitFor(t, 2*time.Second, "parameter injection", func() bool {
		fake.mu.Lock()
		defer fake.mu.Unlock()
		return len(fake.injections) == 1
	})
	fake.mu.Lock()
	if got := fake.injections[0]; got.Name != "GiftMood" || got.Value != 0.75 {
		t.Fatalf("injected parameter = %+v", got)
	}
	if len(fake.hotkeyTriggers) != 1 {
		t.Fatalf("first matching rule should stop matching, triggers = %v", fake.hotkeyTriggers)
	}
	fake.mu.Unlock()

	consumer.Consume(giftMessage(20, "kuaishou"))
	time.Sleep(50 * time.Millisecond)
	if status := consumer.Snapshot(); status.Sent != 2 || status.Missed != 0 {
		t.Fatalf("unexpected counters after non-match: %+v", status)
	}

	if err := consumer.Test(context.Background(), "parameter"); err != nil {
		t.Fatalf("parameter test failed: %v", err)
	}
	fake.mu.Lock()
	gotInjections := len(fake.injections)
	fake.mu.Unlock()
	if gotInjections != 2 {
		t.Fatalf("test did not inject the parameter, injections = %d", gotInjections)
	}
	if err := consumer.Test(context.Background(), "missing"); err == nil {
		t.Fatal("missing rule should fail")
	}
}

func TestConfiguredParametersAreCreatedAndRefreshed(t *testing.T) {
	fake := newFakeVTS(t)
	cfg := fake.config("test-token-123")
	cfg.Parameters = []config.VTSParameter{{
		Name: "GiftMood", Explanation: "Gift reaction", Min: 0, Max: 1, DefaultValue: 0,
	}}
	consumer := New(cfg, testLogger())
	defer consumer.Stop()
	status := waitConnected(t, consumer)
	fake.mu.Lock()
	created := append([]config.VTSParameter(nil), fake.created...)
	connections := fake.connectionSeq
	fake.mu.Unlock()
	if len(created) != 1 || created[0].Name != "GiftMood" || created[0].Max != 1 {
		t.Fatalf("created parameters = %+v", created)
	}
	found := false
	for _, parameter := range status.Parameters {
		if parameter.Name == "GiftMood" && parameter.Custom && parameter.AddedBy == pluginName {
			found = true
		}
	}
	if !found {
		t.Fatalf("created parameter is missing from available parameters: %+v", status.Parameters)
	}

	cfg.Parameters = append(cfg.Parameters, config.VTSParameter{
		Name: "GiftBoost", Explanation: "Second reaction", Min: -5, Max: 5, DefaultValue: 1,
	})
	if err := consumer.Apply(cfg); err != nil {
		t.Fatal(err)
	}
	waitFor(t, 2*time.Second, "new parameter created", func() bool {
		status = consumer.Snapshot()
		for _, parameter := range status.Parameters {
			if parameter.Name == "GiftBoost" {
				return true
			}
		}
		return false
	})
	fake.mu.Lock()
	if fake.connectionSeq != connections {
		t.Fatalf("saving parameters reconnected VTS: connections %d -> %d", connections, fake.connectionSeq)
	}
	fake.mu.Unlock()
}

func TestParameterCreationFailureDoesNotDropConnection(t *testing.T) {
	fake := newFakeVTS(t)
	fake.failParameters["BadParam"] = true
	cfg := fake.config("test-token-123")
	cfg.Parameters = []config.VTSParameter{{Name: "BadParam", Min: 0, Max: 1}}
	consumer := New(cfg, testLogger())
	defer consumer.Stop()
	waitConnected(t, consumer)
	waitFor(t, 2*time.Second, "parameter error status", func() bool {
		status := consumer.Snapshot()
		return status.Connected && strings.Contains(status.LastError, "parameter creation rejected")
	})
}

func TestModelLoadedEventRefreshesHotkeys(t *testing.T) {
	fake := newFakeVTS(t)
	consumer := New(fake.config("test-token-123"), testLogger())
	defer consumer.Stop()
	waitConnected(t, consumer)
	fake.mu.Lock()
	subscribed := fake.subscribeCount
	fake.mu.Unlock()
	if subscribed != 1 {
		t.Fatalf("model subscription count = %d, want 1", subscribed)
	}

	fake.mu.Lock()
	fake.hotkeys = []Hotkey{{ID: "hk-new", Name: "Smile", Type: "ToggleExpression"}}
	fake.modelName = "Second Model"
	fake.mu.Unlock()
	fake.broadcast("ModelLoadedEvent", map[string]any{
		"modelLoaded": true, "modelName": "Second Model", "modelID": "another-model-id",
	})
	waitFor(t, 2*time.Second, "hotkeys refreshed after model load", func() bool {
		status := consumer.Snapshot()
		return len(status.Hotkeys) == 1 && status.Hotkeys[0].ID == "hk-new" && status.ModelName == "Second Model"
	})

	fake.mu.Lock()
	fake.hotkeys = []Hotkey{{ID: "hk-manual", Name: "Manual"}}
	fake.mu.Unlock()
	if err := consumer.Refresh(context.Background()); err != nil {
		t.Fatalf("manual refresh failed: %v", err)
	}
	if status := consumer.Snapshot(); len(status.Hotkeys) != 1 || status.Hotkeys[0].ID != "hk-manual" {
		t.Fatalf("manual refresh did not update hotkeys: %+v", status.Hotkeys)
	}
}

func TestFailedInjectionsCountForLiveAndTestActions(t *testing.T) {
	fake := newFakeVTS(t)
	cfg := fake.config("test-token-123")
	cfg.Rules = []config.VTSRule{{
		ID: "parameter", Name: "parameter", Enabled: true, Platforms: []string{"bilibili"}, Kind: "gift",
		Action: "parameter", ParameterName: "GiftMood", Value: 0.5,
	}}
	consumer := New(cfg, testLogger())
	defer consumer.Stop()
	waitConnected(t, consumer)
	fake.mu.Lock()
	fake.rejectInjects = true
	fake.mu.Unlock()

	consumer.Consume(giftMessage(1, "bilibili"))
	waitFor(t, 2*time.Second, "failed live action", func() bool {
		status := consumer.Snapshot()
		return status.Failed == 1 && strings.Contains(status.LastError, "parameter not found")
	})
	if err := consumer.Test(context.Background(), "parameter"); err == nil || !strings.Contains(err.Error(), "parameter not found") {
		t.Fatalf("test action error = %v", err)
	}
	if status := consumer.Snapshot(); status.Failed != 2 || status.Sent != 0 {
		t.Fatalf("test failure counters: %+v", status)
	}
}

func TestParameterRuleResetsAfterDelay(t *testing.T) {
	fake := newFakeVTS(t)
	cfg := fake.config("test-token-123")
	cfg.Rules = []config.VTSRule{{
		ID: "parameter", Name: "parameter", Enabled: true, Platforms: []string{"bilibili"}, Kind: "gift",
		Action: "parameter", ParameterName: "FaceAngleX", Value: 0.8, ResetAfterMS: 100, ResetValue: 0.1,
	}}
	consumer := New(cfg, testLogger())
	defer consumer.Stop()
	waitConnected(t, consumer)

	start := time.Now()
	consumer.Consume(giftMessage(1, "bilibili"))
	waitFor(t, 2*time.Second, "parameter reset after its delay", func() bool {
		return len(fake.injectedValues()) == 2
	})
	if elapsed := time.Since(start); elapsed < 80*time.Millisecond {
		t.Fatalf("reset was sent after %v, before the configured delay", elapsed)
	}
	injections := fake.injectedValues()
	if injections[0] != (injectedValue{Name: "FaceAngleX", Value: 0.8}) ||
		injections[1] != (injectedValue{Name: "FaceAngleX", Value: 0.1}) {
		t.Fatalf("injections = %+v, want trigger then reset value", injections)
	}
	status := consumer.Snapshot()
	if status.Sent != 1 || status.Failed != 0 || status.LastError != "" {
		t.Fatalf("reset should not add action counters or errors: %+v", status)
	}
	if got := pendingResetCount(consumer); got != 0 {
		t.Fatalf("pending reset count after firing = %d, want 0", got)
	}
}

func TestParameterTestSchedulesResetAndRepeatedTestReplacesTimer(t *testing.T) {
	fake := newFakeVTS(t)
	cfg := fake.config("test-token-123")
	cfg.Rules = []config.VTSRule{{
		ID: "parameter", Name: "parameter", Enabled: true, Platforms: []string{"bilibili"}, Kind: "gift",
		Action: "parameter", ParameterName: "FaceAngleX", Value: 0.75, ResetAfterMS: 120, ResetValue: -0.25,
	}}
	consumer := New(cfg, testLogger())
	defer consumer.Stop()
	waitConnected(t, consumer)

	if err := consumer.Test(context.Background(), "parameter"); err != nil {
		t.Fatal(err)
	}
	if err := consumer.Test(context.Background(), "parameter"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, 2*time.Second, "reset after the repeated test", func() bool {
		return len(fake.injectedValues()) == 3
	})
	if got := pendingResetCount(consumer); got != 0 {
		t.Fatalf("pending reset count after firing = %d, want 0", got)
	}
	time.Sleep(180 * time.Millisecond)
	injections := fake.injectedValues()
	if len(injections) != 3 {
		t.Fatalf("repeated tests should keep only the last reset, injections = %+v", injections)
	}
	if injections[1] != (injectedValue{Name: "FaceAngleX", Value: 0.75}) ||
		injections[2] != (injectedValue{Name: "FaceAngleX", Value: -0.25}) {
		t.Fatalf("injections = %+v, want two triggers followed by one reset", injections)
	}
	if status := consumer.Snapshot(); status.Sent != 2 || status.Failed != 0 {
		t.Fatalf("test reset counters: %+v", status)
	}
}

func TestLifecycleChangesCancelPendingResets(t *testing.T) {
	newScheduled := func(t *testing.T) (*fakeVTS, *Consumer, config.VTSConfig) {
		t.Helper()
		fake := newFakeVTS(t)
		cfg := fake.config("test-token-123")
		cfg.Rules = []config.VTSRule{{
			ID: "parameter", Name: "parameter", Enabled: true, Platforms: []string{"bilibili"}, Kind: "gift",
			Action: "parameter", ParameterName: "FaceAngleX", Value: 0.75, ResetAfterMS: 180, ResetValue: 0.1,
		}}
		consumer := New(cfg, testLogger())
		t.Cleanup(consumer.Stop)
		waitConnected(t, consumer)
		if err := consumer.Test(context.Background(), "parameter"); err != nil {
			t.Fatal(err)
		}
		if got := pendingResetCount(consumer); got != 1 {
			t.Fatalf("pending reset count = %d, want 1", got)
		}
		return fake, consumer, cfg
	}
	assertNoReset := func(t *testing.T, fake *fakeVTS, consumer *Consumer) {
		t.Helper()
		if got := pendingResetCount(consumer); got != 0 {
			t.Fatalf("pending reset count = %d, want 0", got)
		}
		time.Sleep(pendingResetWait)
		if injections := fake.injectedValues(); len(injections) != 1 {
			t.Fatalf("canceled reset was sent: %+v", injections)
		}
	}

	t.Run("apply", func(t *testing.T) {
		fake, consumer, cfg := newScheduled(t)
		cfg.Rules[0].ResetAfterMS = 0
		if err := consumer.Apply(cfg); err != nil {
			t.Fatal(err)
		}
		assertNoReset(t, fake, consumer)
	})
	t.Run("stop", func(t *testing.T) {
		fake, consumer, _ := newScheduled(t)
		consumer.Stop()
		assertNoReset(t, fake, consumer)
	})
}

const pendingResetWait = 260 * time.Millisecond

func TestQueueClearingKeepsScheduledReset(t *testing.T) {
	fake := newFakeVTS(t)
	cfg := fake.config("test-token-123")
	cfg.Rules = []config.VTSRule{{
		ID: "parameter", Name: "parameter", Enabled: true, Platforms: []string{"bilibili"}, Kind: "gift",
		Action: "parameter", ParameterName: "FaceAngleX", Value: 0.75, ResetAfterMS: 120, ResetValue: 0.1,
	}}
	consumer := New(cfg, testLogger())
	defer consumer.Stop()
	waitConnected(t, consumer)
	if err := consumer.Test(context.Background(), "parameter"); err != nil {
		t.Fatal(err)
	}
	consumer.QueueCleared()
	if got := pendingResetCount(consumer); got != 1 {
		t.Fatalf("queue clearing canceled the scheduled reset: pending = %d", got)
	}
	waitFor(t, 2*time.Second, "reset preserved across queue clearing", func() bool {
		return len(fake.injectedValues()) == 2
	})
	injections := fake.injectedValues()
	if injections[1] != (injectedValue{Name: "FaceAngleX", Value: 0.1}) {
		t.Fatalf("reset value after queue clearing = %+v", injections[1])
	}
}

func TestInFlightParameterSchedulesResetAfterQueueClearing(t *testing.T) {
	fake := newFakeVTS(t)
	fake.holdInjections = make(chan struct{})
	fake.injectEntered = make(chan struct{}, 2)
	cfg := fake.config("test-token-123")
	cfg.Rules = []config.VTSRule{{
		ID: "parameter", Name: "parameter", Enabled: true, Platforms: []string{"bilibili"}, Kind: "gift",
		Action: "parameter", ParameterName: "FaceAngleX", Value: 0.75, ResetAfterMS: 80, ResetValue: 0.1,
	}}
	consumer := New(cfg, testLogger())
	defer consumer.Stop()
	waitConnected(t, consumer)

	consumer.Consume(giftMessage(1, "bilibili"))
	select {
	case <-fake.injectEntered:
	case <-time.After(2 * time.Second):
		t.Fatal("parameter injection did not reach the fake VTS")
	}
	consumer.QueueCleared()
	close(fake.holdInjections)
	waitFor(t, 2*time.Second, "reset after the in-flight trigger", func() bool {
		return len(fake.injectedValues()) == 2
	})
	injections := fake.injectedValues()
	if injections[0] != (injectedValue{Name: "FaceAngleX", Value: 0.75}) ||
		injections[1] != (injectedValue{Name: "FaceAngleX", Value: 0.1}) {
		t.Fatalf("injections = %+v, want the in-flight trigger and its reset", injections)
	}
	if status := consumer.Snapshot(); status.Sent != 1 || status.Failed != 0 {
		t.Fatalf("in-flight action counters: %+v", status)
	}
}

func TestRejectedApplyKeepsPendingReset(t *testing.T) {
	fake := newFakeVTS(t)
	cfg := fake.config("test-token-123")
	cfg.Rules = []config.VTSRule{{
		ID: "parameter", Name: "parameter", Enabled: true, Platforms: []string{"bilibili"}, Kind: "gift",
		Action: "parameter", ParameterName: "FaceAngleX", Value: 0.75, ResetAfterMS: 120, ResetValue: 0.1,
	}}
	consumer := New(cfg, testLogger())
	defer consumer.Stop()
	waitConnected(t, consumer)
	if err := consumer.Test(context.Background(), "parameter"); err != nil {
		t.Fatal(err)
	}
	invalid := cfg
	invalid.Rules = append([]config.VTSRule(nil), cfg.Rules...)
	invalid.Rules[0].Action = "dance"
	if err := consumer.Apply(invalid); err == nil {
		t.Fatal("invalid rule change should fail compilation")
	}
	if got := pendingResetCount(consumer); got != 1 {
		t.Fatalf("a rejected apply must keep the pending reset, got %d", got)
	}
	waitFor(t, 2*time.Second, "the existing reset still fires", func() bool {
		return len(fake.injectedValues()) == 2
	})
}

func TestFailedResetUpdatesLastErrorWithoutCountingTriggerFailure(t *testing.T) {
	fake := newFakeVTS(t)
	cfg := fake.config("test-token-123")
	cfg.Rules = []config.VTSRule{{
		ID: "parameter", Name: "parameter", Enabled: true, Platforms: []string{"bilibili"}, Kind: "gift",
		Action: "parameter", ParameterName: "FaceAngleX", Value: 0.75, ResetAfterMS: 150, ResetValue: 0.1,
	}}
	consumer := New(cfg, testLogger())
	defer consumer.Stop()
	waitConnected(t, consumer)
	if err := consumer.Test(context.Background(), "parameter"); err != nil {
		t.Fatal(err)
	}
	fake.mu.Lock()
	fake.rejectInjects = true
	fake.mu.Unlock()
	waitFor(t, 2*time.Second, "reset failure in status", func() bool {
		status := consumer.Snapshot()
		return strings.Contains(status.LastError, "cannot reset VTube Studio parameter") &&
			strings.Contains(status.LastError, "parameter not found")
	})
	if status := consumer.Snapshot(); status.Sent != 1 || status.Failed != 0 {
		t.Fatalf("failed reset should not change action counters: %+v", status)
	}
}

func TestHotkeyRuleTriggersAgainAfterDelay(t *testing.T) {
	fake := newFakeVTS(t)
	cfg := fake.config("test-token-123")
	cfg.Rules = []config.VTSRule{{
		ID: "hotkey", Name: "hotkey", Enabled: true, Platforms: []string{"bilibili"}, Kind: "gift",
		Action: "hotkey", HotkeyID: "hk-1", ResetAfterMS: 100, ResetValue: 0.25,
	}}
	consumer := New(cfg, testLogger())
	defer consumer.Stop()
	waitConnected(t, consumer)

	start := time.Now()
	consumer.Consume(giftMessage(1, "bilibili"))
	waitFor(t, 2*time.Second, "hotkey retrigger after its delay", func() bool {
		fake.mu.Lock()
		defer fake.mu.Unlock()
		return len(fake.hotkeyTriggers) == 2
	})
	if elapsed := time.Since(start); elapsed < 80*time.Millisecond {
		t.Fatalf("hotkey was triggered again after %v, before the configured delay", elapsed)
	}
	if got := pendingResetCount(consumer); got != 0 {
		t.Fatalf("pending hotkey reset count after firing = %d, want 0", got)
	}
	fake.mu.Lock()
	if fake.hotkeyTriggers[0] != "hk-1" || fake.hotkeyTriggers[1] != "hk-1" {
		t.Fatalf("hotkey triggers = %v, want the same hotkey twice", fake.hotkeyTriggers)
	}
	fake.mu.Unlock()
	if injections := fake.injectedValues(); len(injections) != 0 {
		t.Fatalf("hotkey reset injected parameters: %+v", injections)
	}
	if status := consumer.Snapshot(); status.Sent != 1 || status.Failed != 0 || status.LastError != "" {
		t.Fatalf("hotkey reset should not add action counters or errors: %+v", status)
	}

	if err := consumer.Test(context.Background(), "hotkey"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, 2*time.Second, "test hotkey retrigger", func() bool {
		fake.mu.Lock()
		defer fake.mu.Unlock()
		return len(fake.hotkeyTriggers) == 4
	})
	fake.mu.Lock()
	for i := 2; i < 4; i++ {
		if fake.hotkeyTriggers[i] != "hk-1" {
			t.Fatalf("test hotkey trigger %d = %q, want hk-1", i, fake.hotkeyTriggers[i])
		}
	}
	fake.mu.Unlock()
	if status := consumer.Snapshot(); status.Sent != 2 || status.Failed != 0 {
		t.Fatalf("test hotkey retrigger counters: %+v", status)
	}
}

func TestActionQueueIsBounded(t *testing.T) {
	fake := newFakeVTS(t)
	fake.holdTriggers = make(chan struct{})
	fake.triggerEntered = make(chan struct{}, 2)
	cfg := fake.config("test-token-123")
	cfg.Rules = []config.VTSRule{{
		ID: "hotkey", Name: "hotkey", Enabled: true, Platforms: []string{"bilibili"}, Kind: "gift",
		Action: "hotkey", HotkeyID: "hk-1",
	}}
	consumer := New(cfg, testLogger())
	defer consumer.Stop()
	waitConnected(t, consumer)

	consumer.Consume(giftMessage(1, "bilibili"))
	select {
	case <-fake.triggerEntered:
	case <-time.After(2 * time.Second):
		t.Fatal("first trigger did not reach the fake VTS")
	}
	for i := 0; i < actionQueueSize+10; i++ {
		consumer.Consume(giftMessage(1, "bilibili"))
	}
	if status := consumer.Snapshot(); status.Dropped == 0 {
		t.Fatalf("full queue should report dropped triggers: %+v", status)
	}
	close(fake.holdTriggers)
	waitFor(t, 3*time.Second, "queued triggers drained", func() bool {
		status := consumer.Snapshot()
		return status.Sent >= uint64(actionQueueSize)
	})
}

func TestQueueClearedDropsPendingActions(t *testing.T) {
	fake := newFakeVTS(t)
	fake.holdTriggers = make(chan struct{})
	fake.triggerEntered = make(chan struct{}, 2)
	cfg := fake.config("test-token-123")
	cfg.Rules = []config.VTSRule{{
		ID: "hotkey", Name: "hotkey", Enabled: true, Platforms: []string{"bilibili"}, Kind: "gift",
		Action: "hotkey", HotkeyID: "hk-1",
	}}
	consumer := New(cfg, testLogger())
	defer consumer.Stop()
	waitConnected(t, consumer)

	consumer.Consume(giftMessage(1, "bilibili"))
	select {
	case <-fake.triggerEntered:
	case <-time.After(2 * time.Second):
		t.Fatal("first trigger did not reach the fake VTS")
	}
	for i := 0; i < 5; i++ {
		consumer.Consume(giftMessage(1, "bilibili"))
	}
	consumer.QueueCleared()
	close(fake.holdTriggers)
	waitFor(t, 2*time.Second, "cleared queue drained", func() bool {
		status := consumer.Snapshot()
		return status.Sent == 1 && status.Queued == 0
	})
	if status := consumer.Snapshot(); status.Dropped != 0 {
		t.Fatalf("cleared actions should be discarded silently, got %+v", status)
	}
}

func TestClosedConnectionCountsMissed(t *testing.T) {
	fake := newFakeVTS(t)
	cfg := fake.config("test-token-123")
	cfg.Rules = []config.VTSRule{{
		ID: "hotkey", Name: "hotkey", Enabled: true, Platforms: []string{"bilibili"}, Kind: "gift",
		Action: "hotkey", HotkeyID: "hk-1",
	}}
	consumer := New(cfg, testLogger())
	defer consumer.Stop()
	waitConnected(t, consumer)
	cfg.Enabled = false
	if err := consumer.Apply(cfg); err != nil {
		t.Fatal(err)
	}
	consumer.Consume(giftMessage(1, "bilibili"))
	if status := consumer.Snapshot(); status.Sent != 0 || status.Failed != 0 {
		t.Fatalf("disabled consumer must not send: %+v", status)
	}
	cfg.Enabled = true
	if err := consumer.Apply(cfg); err != nil {
		t.Fatal(err)
	}
	waitConnected(t, consumer)
	cfg.AuthenticationToken = ""
	if err := consumer.Apply(cfg); err != nil {
		t.Fatal(err)
	}
	consumer.Consume(giftMessage(1, "bilibili"))
	status := consumer.Snapshot()
	if status.Missed == 0 || status.Sent != 0 {
		t.Fatalf("trigger while disconnected should be counted as missed: %+v", status)
	}
}

func TestCompileRulesRejectsInvalidAction(t *testing.T) {
	_, err := compileRules(config.VTSConfig{Rules: []config.VTSRule{{Name: "bad", Action: "dance"}}})
	if err == nil {
		t.Fatal("unknown action must fail compilation")
	}
	if _, err := compileRules(config.VTSConfig{Rules: []config.VTSRule{{
		Name: "bad", Kind: "message", Action: "parameter", ParameterName: "GiftMood", ContentRegex: "(",
	}}}); err == nil {
		t.Fatal("invalid regular expression must fail compilation")
	}
}

func TestContentRegexOnlyAppliesToChatAndPaidTop(t *testing.T) {
	rules, err := compileRules(config.VTSConfig{Rules: []config.VTSRule{{
		ID: "gift", Name: "gift", Enabled: true, Platforms: []string{"bilibili"}, Kind: "gift",
		ContentRegex: "^never$", Action: "hotkey", HotkeyID: "hk-1",
	}}})
	if err != nil {
		t.Fatal(err)
	}
	if !rules[0].match.Match(giftMessage(1, "bilibili")) {
		t.Fatal("content regex must be ignored for gift rules, matching the other consumers")
	}
	if _, err := compileRules(config.VTSConfig{Rules: []config.VTSRule{{
		ID: "chat", Name: "chat", Enabled: true, Platforms: []string{"bilibili"}, Kind: "message",
		Action: "hotkey", HotkeyID: "hk-1",
	}}}); err == nil {
		t.Fatal("chat rules without a content regex must fail compilation")
	}
}

func TestVerificationTimeoutMessage(t *testing.T) {
	fake := newFakeVTS(t)
	consumer := New(fake.config(""), testLogger())
	defer consumer.Stop()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := consumer.Verify(ctx)
	if err == nil || !strings.Contains(err.Error(), "cancelled") {
		t.Fatalf("cancelled verification should be explained, got %v", err)
	}
}

func TestForgetDuringHandshakeDoesNotSendOldToken(t *testing.T) {
	fake := newFakeVTS(t)
	entered, release := make(chan struct{}), make(chan struct{})
	fake.beforeState = func() {
		close(entered)
		<-release
	}
	cfg := fake.config(fake.token)
	consumer := New(cfg, testLogger())
	defer consumer.Stop()
	resume := sync.OnceFunc(func() { close(release) })
	defer resume()
	select {
	case <-entered:
	case <-time.After(2 * time.Second):
		t.Fatal("VTS did not receive the API state request")
	}
	cfg.AuthenticationToken = ""
	if err := consumer.Apply(cfg); err != nil {
		t.Fatal(err)
	}
	resume()
	waitFor(t, 2*time.Second, "handshake connection to close", func() bool { return fake.activeCount() == 0 })
	fake.mu.Lock()
	defer fake.mu.Unlock()
	if fake.authRequests != 0 {
		t.Errorf("sent %d authentication requests after forgetting verification", fake.authRequests)
	}
}

func TestRejectedTokenIsRedactedFromStatusAndLogs(t *testing.T) {
	fake := newFakeVTS(t)
	fake.rejectAuth = true
	fake.rejectReason = "Rejected token: " + fake.token
	var logs bytes.Buffer
	consumer := New(fake.config(fake.token), slog.New(slog.NewTextHandler(&logs, nil)))
	t.Cleanup(consumer.Stop)
	waitFor(t, 2*time.Second, "rejected token", func() bool {
		return consumer.Snapshot().Connection == connectionRetrying
	})
	status := consumer.Snapshot()
	consumer.Stop() // Wait for the connection worker to finish logging.
	if strings.Contains(status.LastError, fake.token) {
		t.Error("authentication failure exposed the saved token in status and diagnostics")
	}
	if strings.Contains(logs.String(), fake.token) {
		t.Error("authentication failure exposed the saved token in logs")
	}
}

func TestShortConnectionsKeepRetryBackoffUntilStable(t *testing.T) {
	fake := newFakeVTS(t)
	// Drive the manager one connection at a time without sleeping through retries.
	consumer := &Consumer{ctx: t.Context(), logger: testLogger()}
	if err := consumer.Apply(fake.config(fake.token)); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct{ uptime, delay time.Duration }{
		{time.Second, 2 * time.Second},
		{time.Second, 4 * time.Second},
		{stableConnection, 2 * time.Second},
	} {
		consumer.connectOnce()
		client := consumer.client
		if client == nil {
			t.Fatalf("connection failed: %s", consumer.Snapshot().LastError)
		}
		client.close()
		consumer.connectedAt = time.Now().Add(-test.uptime)
		before := time.Now()
		consumer.disconnected(client)
		if consumer.retryAt.Before(before.Add(test.delay)) || consumer.retryAt.After(time.Now().Add(test.delay)) {
			t.Errorf("retry after %v of uptime scheduled in %v, want %v", test.uptime, consumer.retryAt.Sub(before), test.delay)
		}
	}
}

func TestSavingRulesRetriesFailedParameterCreation(t *testing.T) {
	t.Parallel()
	fake := newFakeVTS(t)
	fake.failParameters["GiftMood"] = true
	cfg := fake.config(fake.token)
	cfg.Parameters = []config.VTSParameter{{Name: "GiftMood", Max: 1}}
	consumer := New(cfg, testLogger())
	defer consumer.Stop()
	if status := waitConnected(t, consumer); !strings.Contains(status.LastError, "parameter creation rejected") {
		t.Fatal("expected initial parameter creation to fail")
	}
	fake.mu.Lock()
	delete(fake.failParameters, "GiftMood")
	fake.mu.Unlock()
	cfg.Rules = []config.VTSRule{{ID: "gift", Enabled: true, Kind: "gift", Action: "parameter", ParameterName: "GiftMood", Value: 1}}
	if err := consumer.Apply(cfg); err != nil {
		t.Fatal(err)
	}
	waitFor(t, 2*time.Second, "saving a rule to retry creation of the unchanged GiftMood parameter", func() bool {
		for _, p := range consumer.Snapshot().Parameters {
			if p.Custom && p.Name == "GiftMood" {
				return true
			}
		}
		return false
	})
}

func TestCanceledRuleTestDoesNotTriggerHotkey(t *testing.T) {
	fake := newFakeVTS(t)
	cfg := fake.config(fake.token)
	cfg.Rules = []config.VTSRule{{ID: "wave", Enabled: true, Action: "hotkey", HotkeyID: "hk-1"}}
	consumer := New(cfg, testLogger())
	defer consumer.Stop()
	waitConnected(t, consumer)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := consumer.Test(ctx, "wave"); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled test returned %v, want context.Canceled", err)
	}
	// A successful refresh on the same socket proves all earlier frames were read.
	if err := consumer.Refresh(t.Context()); err != nil {
		t.Fatal(err)
	}
	fake.mu.Lock()
	defer fake.mu.Unlock()
	if len(fake.hotkeyTriggers) != 0 {
		t.Errorf("already canceled test triggered hotkeys: %v", fake.hotkeyTriggers)
	}
}

func newBlockedHotkey(t *testing.T) (*Consumer, *fakeVTS, config.VTSConfig, func()) {
	t.Helper()
	fake := newFakeVTS(t)
	fake.holdTriggers = make(chan struct{})
	fake.triggerEntered = make(chan struct{}, 1)
	cfg := fake.config(fake.token)
	cfg.Rules = []config.VTSRule{
		{ID: "wave", Enabled: true, Kind: "gift", MinAmount: 10, Action: "hotkey", HotkeyID: "hk-1"},
		{ID: "angle", Enabled: true, Kind: "gift", Action: "parameter", ParameterName: "FaceAngleX", Value: 3},
	}
	consumer := New(cfg, testLogger())
	t.Cleanup(consumer.Stop)
	release := sync.OnceFunc(func() { close(fake.holdTriggers) })
	t.Cleanup(release)
	waitConnected(t, consumer)
	consumer.Consume(giftMessage(10, "bilibili"))
	select {
	case <-fake.triggerEntered:
	case <-time.After(2 * time.Second):
		t.Fatal("first trigger did not reach VTS")
	}
	return consumer, fake, cfg, release
}

func TestQueueClearReleasesCapacityBeforeInFlightActionFinishes(t *testing.T) {
	consumer, _, _, _ := newBlockedHotkey(t)
	for range actionQueueSize {
		consumer.Consume(giftMessage(10, "bilibili"))
	}
	consumer.QueueCleared()
	consumer.Consume(giftMessage(1, "bilibili"))
	if status := consumer.Snapshot(); status.Queued != 1 || status.Dropped != 0 {
		t.Fatalf("after clear and one new gift: queued=%d dropped=%d, want 1 and 0", status.Queued, status.Dropped)
	}
}

func TestDisablingRuleStopsQueuedHotkeys(t *testing.T) {
	consumer, fake, cfg, release := newBlockedHotkey(t)
	consumer.Consume(giftMessage(10, "bilibili"))
	cfg.Rules[0].Enabled = false
	if err := consumer.Apply(cfg); err != nil {
		t.Fatal(err)
	}
	// The parameter action is a FIFO barrier behind the queued hotkey.
	consumer.Consume(giftMessage(1, "bilibili"))
	release()
	waitFor(t, 2*time.Second, "parameter action after disabling the hotkey", func() bool {
		return len(fake.injectedValues()) == 1
	})
	fake.mu.Lock()
	defer fake.mu.Unlock()
	if len(fake.hotkeyTriggers) != 1 {
		t.Errorf("received %d hotkeys, want only the one already in flight", len(fake.hotkeyTriggers))
	}
}

func TestDisabledRuleRejectsManualTrigger(t *testing.T) {
	fake := newFakeVTS(t)
	cfg := fake.config(fake.token)
	cfg.Rules = []config.VTSRule{{ID: "wave", Enabled: false, Action: "hotkey", HotkeyID: "hk-1"}}
	consumer := New(cfg, testLogger())
	defer consumer.Stop()
	waitConnected(t, consumer)
	if err := consumer.Test(t.Context(), "wave"); err == nil {
		t.Error("manual test of a disabled rule succeeded")
	}
	fake.mu.Lock()
	defer fake.mu.Unlock()
	if len(fake.hotkeyTriggers) != 0 {
		t.Errorf("disabled rule triggered hotkeys: %v", fake.hotkeyTriggers)
	}
}
