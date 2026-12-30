package bilibili

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ohmykreee/live-rechat/internal/domain"
)

type officialTestRuntime struct {
	warnings atomic.Int32
}

func (r *officialTestRuntime) Emit(domain.Event)                               {}
func (r *officialTestRuntime) Connected(string)                                {}
func (r *officialTestRuntime) Warn(string)                                     { r.warnings.Add(1) }
func (r *officialTestRuntime) CachedGiftCatalog(string) []domain.GiftItem      { return nil }
func (r *officialTestRuntime) NeedsGiftCatalog(string) bool                    { return false }
func (r *officialTestRuntime) SaveGiftCatalog(string, []domain.GiftItem) error { return nil }

func TestOfficialLongLinkHeartbeatClosesConnectionOnFailure(t *testing.T) {
	client, peer := net.Pipe()
	defer peer.Close()
	source := New(Config{Method: "official"}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	closed := make(chan struct{})
	go source.officialLongLinkHeartbeat(ctx, time.Millisecond, func() error {
		return errors.New("write failed")
	}, func() {
		close(closed)
		_ = client.Close()
	})

	_ = peer.SetReadDeadline(time.Now().Add(2 * time.Second))
	if _, err := peer.Read(make([]byte, 1)); err == nil {
		t.Fatal("expected the peer to observe the closed connection")
	} else {
		var netErr net.Error
		if errors.As(err, &netErr) && netErr.Timeout() {
			t.Fatal("long-link heartbeat failure did not close the connection")
		}
	}
	select {
	case <-closed:
	default:
		t.Fatal("long-link heartbeat failure did not run the failure handler")
	}
}

func TestOfficialPlatformHeartbeatStopsOnExpiredSession(t *testing.T) {
	var signBody string
	var heartbeatBody string
	signer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		signBody = string(body)
		_, _ = io.WriteString(w, `{"x-bili-timestamp":"1700000000","authorization":"sig"}`)
	}))
	defer signer.Close()
	heartbeat := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		heartbeatBody = string(body)
		if got := r.Header.Get("x-bili-timestamp"); got != "1700000000" {
			t.Errorf("signature headers were not forwarded, got %q", got)
		}
		_, _ = io.WriteString(w, `{"code":7003,"message":"heartbeat expired"}`)
	}))
	defer heartbeat.Close()

	oldHeartbeatURL := officialHeartbeatURL
	officialHeartbeatURL = heartbeat.URL
	t.Cleanup(func() { officialHeartbeatURL = oldHeartbeatURL })

	source := New(Config{Method: "official", SignURL: signer.URL}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	err := source.officialPlatformHeartbeat(ctx, heartbeat.Client(), "game-1", &officialTestRuntime{}, 2*time.Millisecond)
	if !errors.Is(err, errOfficialSessionExpired) {
		t.Fatalf("expected session expiry, got %v", err)
	}
	if signBody != `{"game_id":"game-1"}` || heartbeatBody != signBody {
		t.Fatalf("unexpected heartbeat payloads: signed %q, sent %q", signBody, heartbeatBody)
	}
}

func TestOfficialPlatformHeartbeatRetriesOtherFailures(t *testing.T) {
	signer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"x-bili-timestamp":"1700000000","authorization":"sig"}`)
	}))
	defer signer.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	var requests atomic.Int32
	heartbeat := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if requests.Add(1) >= 3 {
			cancel()
		}
		_, _ = io.WriteString(w, `{"code":7001,"message":"request cooldown"}`)
	}))
	defer heartbeat.Close()

	oldHeartbeatURL := officialHeartbeatURL
	officialHeartbeatURL = heartbeat.URL
	t.Cleanup(func() { officialHeartbeatURL = oldHeartbeatURL })

	runtime := &officialTestRuntime{}
	source := New(Config{Method: "official", SignURL: signer.URL}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	err := source.officialPlatformHeartbeat(ctx, heartbeat.Client(), "game-1", runtime, 2*time.Millisecond)
	if err != nil {
		t.Fatalf("other heartbeat failures should be retried, got %v", err)
	}
	if requests.Load() < 3 {
		t.Fatalf("expected repeated heartbeats, got %d requests", requests.Load())
	}
	if got := runtime.warnings.Load(); got != 1 {
		t.Fatalf("expected one warning for repeated failures, got %d", got)
	}
}
