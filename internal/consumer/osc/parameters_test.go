package osc

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ohmykreee/live-rechat/internal/config"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(request *http.Request) (*http.Response, error) {
	return f(request)
}

type captureLogHandler struct {
	mu     sync.Mutex
	levels []slog.Level
}

func (h *captureLogHandler) Enabled(context.Context, slog.Level) bool { return true }

func (h *captureLogHandler) Handle(_ context.Context, record slog.Record) error {
	h.mu.Lock()
	h.levels = append(h.levels, record.Level)
	h.mu.Unlock()
	return nil
}

func (h *captureLogHandler) WithAttrs([]slog.Attr) slog.Handler { return h }
func (h *captureLogHandler) WithGroup(string) slog.Handler      { return h }

func fakeOSCQuery(t *testing.T, handler http.HandlerFunc) (int, *atomic.Int32) {
	t.Helper()
	var hits atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		handler(w, r)
	}))
	t.Cleanup(server.Close)
	parsed, err := url.Parse(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	port, err := strconv.Atoi(parsed.Port())
	if err != nil {
		t.Fatal(err)
	}
	return port, &hits
}

func oscConfigForQuery(port int) config.OSCConfig {
	return config.OSCConfig{
		Enabled:       true,
		Host:          "127.0.0.1",
		Port:          port - 1,
		AddressPrefix: "/avatar/parameters/",
	}
}

func stubOSCQueryDiscovery(t *testing.T, services []oscQueryService, err error) {
	t.Helper()
	previous := discoverOSCQuery
	discoverOSCQuery = func(context.Context) ([]oscQueryService, error) {
		return services, err
	}
	t.Cleanup(func() { discoverOSCQuery = previous })
}

func TestDecodeOSCUnicodeEscapes(t *testing.T) {
	cases := map[string]string{
		"GiftTrigger":                "GiftTrigger",
		`\u6d4b\u8bd5\u5f00\u5173`:   "测试开关",
		`Gift\ud83d\ude00`:           "Gift😀",
		`pre\u6d4bpost`:              "pre测post",
		`backslash and \u12 invalid`: `backslash and \u12 invalid`,
		`\u4e2d\u6587-\u0041\u0042`:  "中文-AB",
		`\u6D4B\u8BD5`:               "测试",
	}
	for input, want := range cases {
		if got := decodeOSCUnicodeEscapes(input); got != want {
			t.Errorf("decodeOSCUnicodeEscapes(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestParseAvatarParameters(t *testing.T) {
	body := []byte(`{
		"FULL_PATH": "/avatar/parameters",
		"CONTENTS": {
			"GiftTrigger": {"FULL_PATH": "/avatar/parameters/GiftTrigger", "ACCESS": 3, "TYPE": "T"},
			"中文参数": {"FULL_PATH": "/avatar/parameters/中文参数", "ACCESS": 3, "TYPE": "f"},
			"帽\\u5b50": {"FULL_PATH": "/avatar/parameters/帽\\u5b50", "TYPE": "i"},
			"\\ud83d\\ude00表情": {"TYPE": "F"},
			"bad name": {},
			"a/b": {"CONTENTS": {"Nested": {}}},
			"UnsupportedType": {"TYPE": "s"},
			"测试开关": {},
			"\\u6d4b\\u8bd5\\u5f00\\u5173": {"TYPE": "T"}
		}
	}`)
	got, err := parseAvatarParameters(body)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"GiftTrigger":     "bool",
		"中文参数":            "float",
		"帽子":              "int",
		"😀表情":             "bool",
		"UnsupportedType": "",
		"测试开关":            "bool",
	}
	if len(got) != len(want) {
		t.Fatalf("parseAvatarParameters() = %v, want %d unique valid names", got, len(want))
	}
	for _, parameter := range got {
		valueType, ok := want[parameter.Name]
		if !ok {
			t.Errorf("unexpected parameter %q in %v", parameter.Name, got)
			continue
		}
		if parameter.ValueType != valueType {
			t.Errorf("parameter %q type = %q, want %q", parameter.Name, parameter.ValueType, valueType)
		}
		delete(want, parameter.Name)
	}
	if generated, err := parseAvatarParameters([]byte(`{"FULL_PATH":"/"}`)); err == nil || generated != nil {
		t.Fatalf("a response without an avatar parameters node should fail, got %v, %v", generated, err)
	}
	if fallback, err := parseAvatarParameters([]byte(`{"CONTENTS":{"Fallback":{}}}`)); err != nil ||
		len(fallback) != 1 || fallback[0].Name != "Fallback" || fallback[0].ValueType != "" {
		t.Fatalf("a bare CONTENTS response should still parse, got %v, %v", fallback, err)
	}
}

func TestParseAvatarParametersCapsStoredList(t *testing.T) {
	contents := make(map[string]map[string]any, 1105)
	for index := 0; index < 1105; index++ {
		contents["Param"+strconv.Itoa(index)] = map[string]any{}
	}
	body, err := json.Marshal(map[string]any{
		"FULL_PATH": "/avatar/parameters",
		"CONTENTS":  contents,
	})
	if err != nil {
		t.Fatal(err)
	}
	got, err := parseAvatarParameters(body)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != maxStoredParameters {
		t.Fatalf("stored parameter count = %d, want %d", len(got), maxStoredParameters)
	}
	seen := make(map[string]bool, len(got))
	for _, parameter := range got {
		if seen[parameter.Name] {
			t.Fatalf("duplicate parameter %q", parameter.Name)
		}
		seen[parameter.Name] = true
	}
}

func TestRefreshParametersFetchesFromVRChatOSCQuery(t *testing.T) {
	port, hits := fakeOSCQuery(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/avatar/parameters" || r.URL.RawQuery != "" {
			t.Errorf("unexpected oscquery request: %s %s?%s", r.Method, r.URL.Path, r.URL.RawQuery)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{
			"FULL_PATH": "/avatar/parameters",
			"CONTENTS": {
				"ZParam": {"FULL_PATH": "/avatar/parameters/ZParam", "TYPE": "f"},
				"AParam": {"FULL_PATH": "/avatar/parameters/AParam", "TYPE": "T"},
				"中文参数": {"FULL_PATH": "/avatar/parameters/中文参数", "TYPE": "i"}
			}
		}`)
	})
	consumer := New(oscConfigForQuery(port), slog.New(slog.NewTextHandler(io.Discard, nil)))
	defer consumer.Stop()

	list := consumer.RefreshParameterList(context.Background())
	got := list.Names
	want := []string{"AParam", "ZParam", "中文参数"}
	if len(got) != len(want) {
		t.Fatalf("RefreshParameters() = %v, want %v", got, want)
	}
	for index := range want {
		if got[index] != want[index] {
			t.Fatalf("RefreshParameters() = %v, want %v", got, want)
		}
	}
	if hits.Load() != 1 {
		t.Fatalf("oscquery request count = %d, want 1", hits.Load())
	}
	wantTypes := map[string]string{"AParam": "bool", "ZParam": "float", "中文参数": "int"}
	if len(list.ValueTypes) != len(wantTypes) {
		t.Fatalf("ValueTypes = %v, want %v", list.ValueTypes, wantTypes)
	}
	for name, valueType := range wantTypes {
		if list.ValueTypes[name] != valueType {
			t.Fatalf("ValueTypes[%q] = %q, want %q", name, list.ValueTypes[name], valueType)
		}
	}
	status := consumer.Snapshot()
	if len(status.Parameters) != len(want) || status.Parameters[0] != "AParam" {
		t.Fatalf("cached parameters = %v, want %v", status.Parameters, want)
	}
	if status.ParametersUpdatedAt.IsZero() {
		t.Fatal("a successful fetch should record parameters_updated_at")
	}
	if status.LastError != "" {
		t.Fatalf("a successful fetch changed last_error: %q", status.LastError)
	}
	if len(status.ParameterTypes) != len(wantTypes) || status.ParameterTypes["ZParam"] != "float" {
		t.Fatalf("cached parameter types = %v, want %v", status.ParameterTypes, wantTypes)
	}

	// The returned values are copies: callers cannot mutate the cached state.
	got[0] = "Changed"
	list.ValueTypes["AParam"] = "float"
	if consumer.Snapshot().Parameters[0] != "AParam" {
		t.Fatal("RefreshParameters returned a slice aliasing the cached status")
	}
	if consumer.Snapshot().ParameterTypes["AParam"] != "bool" {
		t.Fatal("RefreshParameterList returned a map aliasing the cached status")
	}

	if second := consumer.RefreshParameters(context.Background()); len(second) != len(want) {
		t.Fatalf("second RefreshParameters() = %v, want %v", second, want)
	}
	if hits.Load() != 2 {
		t.Fatalf("each refresh should query VRChat again, got %d requests", hits.Load())
	}
}

func TestRefreshParametersFailureIsSilent(t *testing.T) {
	stubOSCQueryDiscovery(t, nil, nil)
	previous := oscQueryClient
	oscQueryClient = &http.Client{
		Timeout: oscQueryFetchTimeout,
		Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
			return nil, errors.New("connection refused")
		}),
	}
	t.Cleanup(func() { oscQueryClient = previous })

	handler := &captureLogHandler{}
	consumer := New(oscConfigForQuery(9000), slog.New(handler))
	defer consumer.Stop()
	got := consumer.RefreshParameters(context.Background())
	if got == nil || len(got) != 0 {
		t.Fatalf("a failed fetch should return an empty non-nil list, got %#v", got)
	}
	status := consumer.Snapshot()
	if len(status.Parameters) != 0 {
		t.Fatalf("a failed fetch should clear the cached list, got %v", status.Parameters)
	}
	if status.LastError != "" {
		t.Fatalf("best-effort fetch failure should not set last_error, got %q", status.LastError)
	}
	handler.mu.Lock()
	levels := append([]slog.Level{}, handler.levels...)
	handler.mu.Unlock()
	if len(levels) == 0 {
		t.Fatal("a failed fetch should still leave a debug log")
	}
	for _, level := range levels {
		if level >= slog.LevelInfo {
			t.Fatalf("best-effort fetch logged at %s, only debug is allowed", level)
		}
	}
}

func TestRefreshParametersHonorsSavedConfiguration(t *testing.T) {
	port, hits := fakeOSCQuery(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `{"FULL_PATH":"/avatar/parameters","CONTENTS":{"Face":{}}}`)
	})
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	cfg := oscConfigForQuery(port)
	cfg.Enabled = false
	consumer := New(cfg, logger)
	defer consumer.Stop()
	if got := consumer.RefreshParameters(context.Background()); len(got) != 0 {
		t.Fatalf("disabled consumer returned %v", got)
	}
	if hits.Load() != 0 {
		t.Fatalf("disabled consumer queried oscquery %d times", hits.Load())
	}

	cfg.Enabled = true
	cfg.AddressPrefix = "/avatar/parameters/custom/"
	if err := consumer.Apply(cfg); err != nil {
		t.Fatal(err)
	}
	if got := consumer.RefreshParameters(context.Background()); len(got) != 0 {
		t.Fatalf("custom prefix returned %v", got)
	}
	if hits.Load() != 0 {
		t.Fatalf("custom prefix queried oscquery %d times", hits.Load())
	}

	// A prefix without the trailing slash compiles to the same OSC address
	// prefix, so it sees the same saved behavior.
	cfg.AddressPrefix = "/avatar/parameters"
	if err := consumer.Apply(cfg); err != nil {
		t.Fatal(err)
	}
	if got := consumer.RefreshParameters(context.Background()); len(got) != 1 || got[0] != "Face" {
		t.Fatalf("normalized avatar prefix returned %v", got)
	}
	if hits.Load() != 1 {
		t.Fatalf("avatar prefix queried oscquery %d times, want 1", hits.Load())
	}

	// A rules-only update keeps the cached list for the same target and
	// prefix, while disabling or retargeting clears it and blocks fetching.
	cfg.Rules = []config.OSCRule{{
		ID: "rule", Name: "rule", Enabled: true, Kind: "gift",
		Param: "Gift", ValueType: "bool", Value: "true",
	}}
	if err := consumer.Apply(cfg); err != nil {
		t.Fatal(err)
	}
	if got := consumer.Snapshot().Parameters; len(got) != 1 || got[0] != "Face" {
		t.Fatalf("rules-only update cleared cached parameters: %v", got)
	}

	cfg.Enabled = false
	if err := consumer.Apply(cfg); err != nil {
		t.Fatal(err)
	}
	if got := consumer.Snapshot().Parameters; len(got) != 0 {
		t.Fatalf("disabling did not clear cached parameters: %v", got)
	}
	cfg.Enabled = true
	cfg.AddressPrefix = "/avatar/parameters/"
	if err := consumer.Apply(cfg); err != nil {
		t.Fatal(err)
	}
	if got := consumer.RefreshParameters(context.Background()); len(got) != 1 {
		t.Fatalf("re-enabled avatar prefix returned %v", got)
	}
	cfg.Port = port - 2
	if err := consumer.Apply(cfg); err != nil {
		t.Fatal(err)
	}
	if got := consumer.Snapshot().Parameters; len(got) != 0 {
		t.Fatalf("target change did not clear cached parameters: %v", got)
	}
}

func TestRefreshParametersRespectsContextCancellation(t *testing.T) {
	previous := oscQueryClient
	var requests atomic.Int32
	oscQueryClient = &http.Client{
		Timeout: oscQueryFetchTimeout,
		Transport: roundTripFunc(func(request *http.Request) (*http.Response, error) {
			requests.Add(1)
			return nil, request.Context().Err()
		}),
	}
	t.Cleanup(func() { oscQueryClient = previous })
	consumer := New(oscConfigForQuery(9000), slog.New(slog.NewTextHandler(io.Discard, nil)))
	defer consumer.Stop()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	start := time.Now()
	if got := consumer.RefreshParameters(ctx); len(got) != 0 {
		t.Fatalf("cancelled fetch returned %v", got)
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Fatalf("cancelled fetch should return immediately, took %s", elapsed)
	}
}

func TestRefreshParametersDropsSupersededResponse(t *testing.T) {
	previous := oscQueryClient
	var calls atomic.Int32
	firstStarted := make(chan struct{})
	releaseFirst := make(chan struct{})
	oscQueryClient = &http.Client{
		Timeout: oscQueryFetchTimeout,
		Transport: roundTripFunc(func(request *http.Request) (*http.Response, error) {
			body := `{"FULL_PATH":"/avatar/parameters","CONTENTS":{"Old":{}}}`
			if calls.Add(1) > 1 {
				body = `{"FULL_PATH":"/avatar/parameters","CONTENTS":{"New":{}}}`
			} else {
				close(firstStarted)
				select {
				case <-releaseFirst:
				case <-request.Context().Done():
					return nil, request.Context().Err()
				}
			}
			return &http.Response{
				StatusCode: http.StatusOK,
				Status:     "200 OK",
				Body:       io.NopCloser(strings.NewReader(body)),
				Header:     make(http.Header),
				Request:    request,
			}, nil
		}),
	}
	t.Cleanup(func() { oscQueryClient = previous })
	consumer := New(oscConfigForQuery(9000), slog.New(slog.NewTextHandler(io.Discard, nil)))
	defer consumer.Stop()

	older := make(chan []string, 1)
	go func() { older <- consumer.RefreshParameters(context.Background()) }()
	select {
	case <-firstStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("the first parameter fetch did not start")
	}
	newer := consumer.RefreshParameters(context.Background())
	if len(newer) != 1 || newer[0] != "New" {
		t.Fatalf("newer RefreshParameters() = %v, want [New]", newer)
	}
	close(releaseFirst)
	select {
	case late := <-older:
		if len(late) != 1 || late[0] != "New" {
			t.Fatalf("late RefreshParameters() = %v, want the newer cached [New]", late)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the late parameter fetch did not return")
	}
	if got := consumer.Snapshot().Parameters; len(got) != 1 || got[0] != "New" {
		t.Fatalf("late response overwrote the cached parameters: %v", got)
	}
}

func TestOSCQueryCandidatePorts(t *testing.T) {
	cases := []struct {
		port int
		want []int
	}{
		{9000, []int{9001}},
		{9010, []int{9011, 9001}},
		{65535, []int{9001}},
	}
	for _, test := range cases {
		got := oscQueryCandidatePorts(test.port)
		if len(got) != len(test.want) {
			t.Fatalf("oscQueryCandidatePorts(%d) = %v, want %v", test.port, got, test.want)
		}
		for index := range got {
			if got[index] != test.want[index] {
				t.Fatalf("oscQueryCandidatePorts(%d) = %v, want %v", test.port, got, test.want)
			}
		}
	}
}

func TestFetchOSCQueryFallsBackToDefaultPort(t *testing.T) {
	// Replace the client to observe both candidates without requiring ports
	// 9001 or a particular random port to be free on the test machine.
	previous := oscQueryClient
	var attempted []string
	oscQueryClient = &http.Client{
		Timeout: oscQueryFetchTimeout,
		Transport: roundTripFunc(func(request *http.Request) (*http.Response, error) {
			attempted = append(attempted, request.URL.Host)
			if strings.HasSuffix(request.URL.Host, ":9001") {
				return &http.Response{
					StatusCode: http.StatusOK,
					Status:     "200 OK",
					Body:       io.NopCloser(strings.NewReader(`{"FULL_PATH":"/avatar/parameters","CONTENTS":{"Face":{}}}`)),
					Header:     make(http.Header),
					Request:    request,
				}, nil
			}
			return nil, errors.New("connection refused")
		}),
	}
	t.Cleanup(func() { oscQueryClient = previous })
	got, err := fetchOSCQueryParameters(context.Background(), "127.0.0.1", 9010)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Name != "Face" {
		t.Fatalf("fallback fetch returned %v", got)
	}
	if len(attempted) != 2 || !strings.HasSuffix(attempted[0], ":9011") || !strings.HasSuffix(attempted[1], ":9001") {
		t.Fatalf("unexpected candidate attempts: %v", attempted)
	}
}

func TestFetchOSCQueryRejectsInvalidResponses(t *testing.T) {
	stubOSCQueryDiscovery(t, nil, nil)
	previous := oscQueryClient
	oscQueryClient = &http.Client{
		Timeout: oscQueryFetchTimeout,
		Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
			return nil, errors.New("connection refused")
		}),
	}
	t.Cleanup(func() { oscQueryClient = previous })
	if got, err := fetchOSCQueryParameters(context.Background(), "127.0.0.1", 9000); err == nil || got != nil {
		t.Fatalf("failed oscquery fetch returned %v, %v", got, err)
	}
	if _, err := parseAvatarParameters([]byte("not json")); err == nil {
		t.Fatal("invalid JSON should fail parsing")
	}
}

func TestFetchOSCQueryUsesDiscoveredServicePort(t *testing.T) {
	previous := oscQueryClient
	var requested []string
	oscQueryClient = &http.Client{
		Timeout: oscQueryFetchTimeout,
		Transport: roundTripFunc(func(request *http.Request) (*http.Response, error) {
			requested = append(requested, request.URL.Host)
			if request.URL.Host == "127.0.0.1:52173" {
				return &http.Response{
					StatusCode: http.StatusOK,
					Status:     "200 OK",
					Body:       io.NopCloser(strings.NewReader(`{"FULL_PATH":"/avatar/parameters","CONTENTS":{"Face":{"TYPE":"f"},"测试开关":{"TYPE":"T"}}}`)),
					Header:     make(http.Header),
					Request:    request,
				}, nil
			}
			return nil, errors.New("connection refused")
		}),
	}
	t.Cleanup(func() { oscQueryClient = previous })
	stubOSCQueryDiscovery(t, []oscQueryService{{
		Instance:  "vrchat-client-test._oscjson._tcp.local",
		Port:      52173,
		Addresses: []string{"127.0.0.1"},
	}}, nil)

	got, err := fetchOSCQueryParameters(context.Background(), "localhost", 9000)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Name != "Face" || got[1].Name != "测试开关" {
		t.Fatalf("discovered service fetch returned %v", got)
	}
	if got[0].ValueType != "float" || got[1].ValueType != "bool" {
		t.Fatalf("discovered service fetch returned types %+v", got)
	}
	want := []string{"localhost:9001", "localhost:52173", "127.0.0.1:52173"}
	if len(requested) != len(want) {
		t.Fatalf("requested %v, want %v", requested, want)
	}
	for index := range want {
		if requested[index] != want[index] {
			t.Fatalf("requested %v, want %v", requested, want)
		}
	}
}
