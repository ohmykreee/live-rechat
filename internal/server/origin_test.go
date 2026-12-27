package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestMutationOriginMustMatchRequestHost(t *testing.T) {
	ts, application := newTestServer(t)
	before := application.Config()
	next := before
	next.Middleware.HistorySize++
	body, err := json.Marshal(map[string]any{"config": next})
	if err != nil {
		t.Fatal(err)
	}
	request := func(method, target, host, origin string, body []byte) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, target, bytes.NewReader(body))
		req.Host = host
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		recorder := httptest.NewRecorder()
		ts.Config.Handler.ServeHTTP(recorder, req)
		return recorder
	}

	rejected := request(http.MethodPut, "/api/config", "console.test:8420", "https://attacker.test", body)
	var response struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if err := json.Unmarshal(rejected.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode rejection: %v; body=%s", err, rejected.Body.String())
	}
	if rejected.Code != http.StatusForbidden || response.Error.Code != "origin_rejected" {
		t.Fatalf("foreign origin update = %d %+v, want 403 origin_rejected", rejected.Code, response.Error)
	}
	if got := application.Config().Middleware.HistorySize; got != before.Middleware.HistorySize {
		t.Fatalf("a rejected request changed history size from %d to %d", before.Middleware.HistorySize, got)
	}

	rejectedPatch := request(http.MethodPatch, "/api/config", "console.test:8420", "https://attacker.test", []byte(`{"config":{"middleware":{"history_size":999}}}`))
	if rejectedPatch.Code != http.StatusForbidden {
		t.Fatalf("foreign origin PATCH = %d, want 403", rejectedPatch.Code)
	}
	if got := application.Config().Middleware.HistorySize; got != before.Middleware.HistorySize {
		t.Fatalf("a rejected PATCH changed history size from %d to %d", before.Middleware.HistorySize, got)
	}

	allowed := request(http.MethodPut, "/api/config", "Console.Test:8420", "https://console.test:8420", body)
	if allowed.Code != http.StatusOK {
		t.Fatalf("same-host update = %d, body=%s", allowed.Code, allowed.Body.String())
	}
	if got := application.Config().Middleware.HistorySize; got != next.Middleware.HistorySize {
		t.Fatalf("an allowed request left history size at %d, want %d", got, next.Middleware.HistorySize)
	}

	read := request(http.MethodGet, "/api/health", "console.test:8420", "https://attacker.test", nil)
	if read.Code != http.StatusOK {
		t.Fatalf("GET with a foreign origin = %d, want 200", read.Code)
	}
}
