package acfun

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestAPIClientCloseReleasesIdleConnections(t *testing.T) {
	closed := make(chan struct{}, 1)
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"result":1}`)
	}))
	server.Config.ConnState = func(_ net.Conn, state http.ConnState) {
		if state == http.StateClosed {
			select {
			case closed <- struct{}{}:
			default:
			}
		}
	}
	server.Start()
	defer server.Close()

	client := newAPIClient("", testLogger())
	var payload struct {
		Result int `json:"result"`
	}
	if err := client.getJSON(context.Background(), server.URL, server.URL, "", &payload); err != nil {
		t.Fatalf("getJSON returned an error: %v", err)
	}
	client.Close()
	select {
	case <-closed:
	case <-time.After(2 * time.Second):
		t.Fatal("apiClient.Close did not release the idle connection")
	}
}
