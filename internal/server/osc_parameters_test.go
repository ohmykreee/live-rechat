package server

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"sync/atomic"
	"testing"

	"github.com/ohmykreee/live-rechat/internal/config"
)

func TestOSCParameterListEndpoint(t *testing.T) {
	var hits atomic.Int32
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if r.URL.Path != "/avatar/parameters" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{
			"FULL_PATH": "/avatar/parameters",
			"CONTENTS": {
				"GiftTrigger": {"FULL_PATH": "/avatar/parameters/GiftTrigger", "TYPE": "T"},
				"中文参数": {"FULL_PATH": "/avatar/parameters/中文参数", "TYPE": "f"}
			}
		}`)
	}))
	t.Cleanup(fake.Close)
	parsed, err := url.Parse(fake.URL)
	if err != nil {
		t.Fatal(err)
	}
	port, err := strconv.Atoi(parsed.Port())
	if err != nil {
		t.Fatal(err)
	}

	ts, application := newTestServer(t)
	cfg := config.OSCConfig{
		Enabled:       true,
		Host:          "127.0.0.1",
		Port:          port - 1,
		AddressPrefix: "/avatar/parameters/",
	}
	if err := application.OSC().Apply(cfg); err != nil {
		t.Fatal(err)
	}

	var response struct {
		OK             bool              `json:"ok"`
		Parameters     []string          `json:"parameters"`
		ParameterTypes map[string]string `json:"parameter_types"`
	}
	postJSON(t, ts.URL+"/api/consumers/osc/parameters", map[string]any{}, &response)
	if !response.OK {
		t.Fatal("the parameter endpoint should report ok")
	}
	if len(response.Parameters) != 2 || response.Parameters[0] != "GiftTrigger" || response.Parameters[1] != "中文参数" {
		t.Fatalf("unexpected parameters response: %v", response.Parameters)
	}
	if len(response.ParameterTypes) != 2 || response.ParameterTypes["GiftTrigger"] != "bool" ||
		response.ParameterTypes["中文参数"] != "float" {
		t.Fatalf("unexpected parameter types response: %v", response.ParameterTypes)
	}
	if hits.Load() != 1 {
		t.Fatalf("oscquery request count = %d, want 1", hits.Load())
	}

	var state struct {
		OSC struct {
			Enabled        bool              `json:"enabled"`
			Parameters     []string          `json:"parameters"`
			ParameterTypes map[string]string `json:"parameter_types"`
		} `json:"osc"`
	}
	getJSON(t, ts.URL+"/api/state", &state)
	if len(state.OSC.Parameters) != 2 || state.OSC.Parameters[0] != "GiftTrigger" {
		t.Fatalf("state should expose the cached parameters, got %v", state.OSC.Parameters)
	}
	if state.OSC.ParameterTypes["GiftTrigger"] != "bool" || state.OSC.ParameterTypes["中文参数"] != "float" {
		t.Fatalf("state should expose the cached parameter types, got %v", state.OSC.ParameterTypes)
	}

	cfg.Enabled = false
	if err := application.OSC().Apply(cfg); err != nil {
		t.Fatal(err)
	}
	hits.Store(0)
	response = struct {
		OK             bool              `json:"ok"`
		Parameters     []string          `json:"parameters"`
		ParameterTypes map[string]string `json:"parameter_types"`
	}{}
	postJSON(t, ts.URL+"/api/consumers/osc/parameters", map[string]any{}, &response)
	if !response.OK || len(response.Parameters) != 0 {
		t.Fatalf("disabled OSC should return an empty list, got %+v", response)
	}
	if hits.Load() != 0 {
		t.Fatalf("disabled OSC should not query VRChat, got %d requests", hits.Load())
	}
}
