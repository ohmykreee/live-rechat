package server

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"github.com/ohmykreee/live-rechat/internal/config"
)

type serverFakeVTS struct {
	server *httptest.Server

	mu           sync.Mutex
	token        string
	tokenRequest int
	authRequest  int
	active       int
}

func newServerFakeVTS(t *testing.T) *serverFakeVTS {
	t.Helper()
	fake := &serverFakeVTS{token: "server-token"}
	upgrader := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
	fake.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		fake.mu.Lock()
		fake.active++
		fake.mu.Unlock()
		defer func() {
			fake.mu.Lock()
			fake.active--
			fake.mu.Unlock()
			_ = conn.Close()
		}()
		for {
			_, payload, err := conn.ReadMessage()
			if err != nil {
				return
			}
			var request struct {
				RequestID   string          `json:"requestID"`
				MessageType string          `json:"messageType"`
				Data        json.RawMessage `json:"data"`
			}
			if json.Unmarshal(payload, &request) != nil {
				continue
			}
			messageType := ""
			var data any = map[string]any{}
			switch request.MessageType {
			case "APIStateRequest":
				messageType = "APIStateResponse"
				data = map[string]any{"active": true, "vTubeStudioVersion": "1.9.0"}
			case "AuthenticationTokenRequest":
				fake.mu.Lock()
				fake.tokenRequest++
				token := fake.token
				fake.mu.Unlock()
				messageType = "AuthenticationTokenResponse"
				data = map[string]any{"authenticationToken": token}
			case "AuthenticationRequest":
				var body struct {
					Token string `json:"authenticationToken"`
				}
				_ = json.Unmarshal(request.Data, &body)
				fake.mu.Lock()
				fake.authRequest++
				ok := body.Token == fake.token
				fake.mu.Unlock()
				messageType = "AuthenticationResponse"
				data = map[string]any{"authenticated": ok, "reason": "test"}
			case "EventSubscriptionRequest":
				messageType = "EventSubscriptionResponse"
				data = map[string]any{"subscribedEventCount": 1}
			case "HotkeysInCurrentModelRequest":
				messageType = "HotkeysInCurrentModelResponse"
				data = map[string]any{
					"modelLoaded": true, "modelName": "Server Model", "modelID": "server-model",
					"availableHotkeys": []map[string]any{{"name": "Wave", "type": "TriggerAnimation", "description": "", "hotkeyID": "hk-server"}},
				}
			case "InputParameterListRequest":
				messageType = "InputParameterListResponse"
				data = map[string]any{
					"defaultParameters": []map[string]any{{"name": "FaceAngleX", "addedBy": "VTube Studio", "min": -30, "max": 30, "defaultValue": 0}},
					"customParameters":  []any{},
				}
			default:
				messageType = request.MessageType[:len(request.MessageType)-len("Request")] + "Response"
			}
			rawData, _ := json.Marshal(data)
			response, _ := json.Marshal(map[string]any{
				"apiName": "VTubeStudioPublicAPI", "apiVersion": "1.0", "timestamp": time.Now().UnixMilli(),
				"requestID": request.RequestID, "messageType": messageType, "data": json.RawMessage(rawData),
			})
			_ = conn.WriteMessage(websocket.TextMessage, response)
		}
	}))
	t.Cleanup(fake.server.Close)
	return fake
}

func (f *serverFakeVTS) hostPort(t *testing.T) (string, int) {
	t.Helper()
	parsed, err := url.Parse(f.server.URL)
	if err != nil {
		t.Fatal(err)
	}
	port, err := strconv.Atoi(parsed.Port())
	if err != nil {
		t.Fatal(err)
	}
	return parsed.Hostname(), port
}

type apiErrorResponse struct {
	Error struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

func postJSONResponse(t *testing.T, target string, body any) (int, []byte) {
	t.Helper()
	raw, _ := json.Marshal(body)
	response, err := http.Post(target, "application/json", bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	payload, _ := io.ReadAll(response.Body)
	return response.StatusCode, payload
}

func TestVTSStateAndEndpointErrors(t *testing.T) {
	ts, application := newTestServer(t)
	var state struct {
		VTS struct {
			Enabled    bool   `json:"enabled"`
			Verified   bool   `json:"verified"`
			Connected  bool   `json:"connected"`
			Connection string `json:"connection"`
			Hotkeys    []any  `json:"hotkeys"`
			Parameters []any  `json:"parameters"`
		} `json:"vts"`
	}
	getJSON(t, ts.URL+"/api/state", &state)
	if state.VTS.Enabled || state.VTS.Verified || state.VTS.Connected || state.VTS.Connection != "disabled" {
		t.Fatalf("unexpected default VTS state: %+v", state.VTS)
	}
	if state.VTS.Hotkeys == nil || state.VTS.Parameters == nil {
		t.Fatalf("VTS lists should be empty arrays, not null: %+v", state.VTS)
	}
	var diagnostics struct {
		VTS struct {
			Connection string `json:"connection"`
		} `json:"vts_consumer"`
	}
	getJSON(t, ts.URL+"/api/diagnostics", &diagnostics)
	if diagnostics.VTS.Connection != "disabled" {
		t.Fatalf("diagnostics VTS status = %+v", diagnostics.VTS)
	}

	status, payload := postJSONResponse(t, ts.URL+"/api/consumers/vts/connect", map[string]any{})
	var connectErr apiErrorResponse
	_ = json.Unmarshal(payload, &connectErr)
	if status != http.StatusBadRequest || connectErr.Error.Code != "vts_connect_failed" || !bytes.Contains(payload, []byte("not enabled")) {
		t.Fatalf("disabled connect response: status=%d body=%s", status, payload)
	}
	status, payload = postJSONResponse(t, ts.URL+"/api/consumers/vts/refresh", map[string]any{})
	var refreshErr apiErrorResponse
	_ = json.Unmarshal(payload, &refreshErr)
	if status != http.StatusBadRequest || refreshErr.Error.Code != "vts_refresh_failed" {
		t.Fatalf("disconnected refresh response: status=%d body=%s", status, payload)
	}
	status, payload = postJSONResponse(t, ts.URL+"/api/consumers/vts/test", map[string]any{})
	var testErr apiErrorResponse
	_ = json.Unmarshal(payload, &testErr)
	if status != http.StatusBadRequest || testErr.Error.Code != "missing_rule" {
		t.Fatalf("missing rule response: status=%d body=%s", status, payload)
	}
	_ = application
}

func TestVTSConnectAndForgetEndpoints(t *testing.T) {
	fake := newServerFakeVTS(t)
	host, port := fake.hostPort(t)
	ts, application := newTestServer(t)
	cfg := application.Config()
	cfg.Consumers.VTS.Enabled = true
	cfg.Consumers.VTS.Host = host
	cfg.Consumers.VTS.Port = port
	if _, _, err := application.UpdateConfigWithSnapshot(cfg); err != nil {
		t.Fatal(err)
	}

	status, payload := postJSONResponse(t, ts.URL+"/api/consumers/vts/connect", map[string]any{})
	if status != http.StatusOK {
		t.Fatalf("connect response: status=%d body=%s", status, payload)
	}
	var connectResult struct {
		OK       bool          `json:"ok"`
		Verified bool          `json:"verified"`
		Config   config.Config `json:"config"`
	}
	if err := json.Unmarshal(payload, &connectResult); err != nil {
		t.Fatal(err)
	}
	if !connectResult.OK || !connectResult.Verified || connectResult.Config.Consumers.VTS.AuthenticationToken != config.SecretMarker {
		t.Fatalf("connect did not return the verified config: %+v", connectResult)
	}
	if got := application.Config().Consumers.VTS.AuthenticationToken; got != fake.token {
		t.Fatalf("verified token was not stored: %q", got)
	}
	fake.mu.Lock()
	tokenRequests := fake.tokenRequest
	fake.mu.Unlock()
	if tokenRequests != 1 {
		t.Fatalf("token requests = %d, want 1", tokenRequests)
	}

	var state struct {
		VTS struct {
			Connected  bool   `json:"connected"`
			Connection string `json:"connection"`
			Target     string `json:"target"`
		} `json:"vts"`
	}
	deadline := time.Now().Add(3 * time.Second)
	for {
		getJSON(t, ts.URL+"/api/state", &state)
		if state.VTS.Connected && state.VTS.Connection == "connected" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("VTS did not connect after verification: %+v", state.VTS)
		}
		time.Sleep(10 * time.Millisecond)
	}

	var configResponse struct {
		Config config.Config `json:"config"`
	}
	getJSON(t, ts.URL+"/api/config", &configResponse)
	if configResponse.Config.Consumers.VTS.AuthenticationToken != config.SecretMarker {
		t.Fatalf("config response did not hide the saved token: %+v", configResponse.Config.Consumers.VTS)
	}

	status, payload = postJSONResponse(t, ts.URL+"/api/consumers/vts/connect", map[string]any{})
	if status != http.StatusOK {
		t.Fatalf("reconnect response: status=%d body=%s", status, payload)
	}
	fake.mu.Lock()
	if fake.tokenRequest != 1 {
		fake.mu.Unlock()
		t.Fatalf("reconnect requested a new token: count=%d", fake.tokenRequest)
	}
	fake.mu.Unlock()

	status, payload = postJSONResponse(t, ts.URL+"/api/consumers/vts/forget", map[string]any{})
	if status != http.StatusOK {
		t.Fatalf("forget response: status=%d body=%s", status, payload)
	}
	var forgetResult struct {
		OK     bool          `json:"ok"`
		Config config.Config `json:"config"`
	}
	if err := json.Unmarshal(payload, &forgetResult); err != nil {
		t.Fatal(err)
	}
	if !forgetResult.OK || forgetResult.Config.Consumers.VTS.AuthenticationToken != "" {
		t.Fatalf("forget did not clear the token: %+v", forgetResult)
	}
	deadline = time.Now().Add(2 * time.Second)
	for {
		getJSON(t, ts.URL+"/api/state", &state)
		fake.mu.Lock()
		active := fake.active
		fake.mu.Unlock()
		if !state.VTS.Connected && state.VTS.Connection == "unverified" && active == 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("forget did not close VTS: state=%+v active=%d", state.VTS, active)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestVTSConfigSaveRequiresForgetBeforeMovingInstance(t *testing.T) {
	ts, application := newTestServer(t)
	cfg := application.Config()
	cfg.Consumers.VTS.Enabled = true
	cfg.Consumers.VTS.Port = 1
	cfg.Consumers.VTS.AuthenticationToken = "saved-token"
	doJSON(t, http.MethodPut, ts.URL+"/api/config", map[string]any{"config": cfg}, nil)

	next := cfg
	next.Consumers.VTS.Port = 2
	raw, _ := json.Marshal(map[string]any{"config": next})
	request, err := http.NewRequest(http.MethodPut, ts.URL+"/api/config", bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	data, _ := io.ReadAll(response.Body)
	if response.StatusCode != http.StatusBadRequest || !bytes.Contains(data, []byte("forget the current VTube Studio verification")) {
		t.Fatalf("moving a verified instance response: status=%d body=%s", response.StatusCode, data)
	}
}
