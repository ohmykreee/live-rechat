package server

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestAccessLogRecordsForwardedClientIP(t *testing.T) {
	var output bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&output, &slog.HandlerOptions{Level: slog.LevelInfo}))
	s := &Server{logger: logger, proxy: newProxyResolver("127.0.0.1")}
	request := httptest.NewRequest(http.MethodGet, "/api/state", nil)
	request.RemoteAddr = "127.0.0.1:54321"
	request.Header.Set("X-Real-IP", "203.0.113.9")
	recorder := &accessWriter{ResponseWriter: httptest.NewRecorder()}
	recorder.WriteHeader(http.StatusOK)
	s.logAccess(request, recorder, 12*time.Millisecond)

	logged := output.String()
	for _, want := range []string{
		"http request", "method=GET", "path=/api/state", "status=200",
		"remote_ip=127.0.0.1", "client_ip=203.0.113.9", "via=X-Real-IP",
	} {
		if !strings.Contains(logged, want) {
			t.Fatalf("access log missing %q:\n%s", want, logged)
		}
	}
}

func TestAccessLogIgnoresForwardedHeadersFromUntrustedPeer(t *testing.T) {
	var output bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&output, &slog.HandlerOptions{Level: slog.LevelInfo}))
	s := &Server{logger: logger, proxy: newProxyResolver("10.0.0.0/8")}
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	request.RemoteAddr = "198.51.100.5:54321"
	request.Header.Set("X-Forwarded-For", "203.0.113.9")
	recorder := &accessWriter{ResponseWriter: httptest.NewRecorder()}
	s.logAccess(request, recorder, time.Millisecond)

	logged := output.String()
	if !strings.Contains(logged, "client_ip=198.51.100.5") {
		t.Fatalf("expected direct peer as client IP:\n%s", logged)
	}
	if strings.Contains(logged, "203.0.113.9") || strings.Contains(logged, "via=") {
		t.Fatalf("untrusted forwarded header leaked into log:\n%s", logged)
	}
}
