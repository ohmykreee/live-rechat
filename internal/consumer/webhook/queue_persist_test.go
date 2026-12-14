package webhook

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ohmykreee/live-rechat/internal/config"
	"github.com/ohmykreee/live-rechat/internal/domain"
	"github.com/ohmykreee/live-rechat/internal/queuefile"
)

func TestQueuePersistenceRestoresPendingDeliveries(t *testing.T) {
	dir := t.TempDir()
	started := make(chan struct{})
	var startOnce sync.Once
	slow, releaseSlow := newBlockingWebhookServer(t, func() {
		startOnce.Do(func() { close(started) })
	})
	defer func() {
		close(releaseSlow)
		slow.Close()
	}()
	rule := giftRule("gift", slow.URL)
	first := New(config.WebhookConfig{
		Enabled: true, TimeoutMS: 5000, Rules: []config.WebhookRule{rule},
	}, testLogger())
	defer first.Stop()
	if _, err := first.EnableQueuePersistence(dir, 5*time.Millisecond); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 3; i++ {
		first.Consume(domain.Message{
			ID: "m_1", Time: time.Now(), Platform: "bilibili",
			Kind: domain.KindGift, Amount: 15,
		})
	}
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("first persisted delivery did not start")
	}
	waitFor(t, 2*time.Second, func() bool { return first.Snapshot().Queued == 2 })
	first.Stop()

	raw, err := os.ReadFile(filepath.Join(dir, queuefile.WebhookName))
	if err != nil {
		t.Fatal(err)
	}
	header := queuefile.Header(queuefile.KindWebhook)
	if !strings.HasPrefix(string(raw), header) {
		t.Fatalf("webhook queue log should carry its own header: %q", raw)
	}
	if !strings.Contains(string(raw), `"op":"add"`) {
		t.Fatalf("webhook queue log should contain add records: %q", raw)
	}

	rec, target := startRecorder(t)
	next := config.WebhookConfig{
		Enabled: true, TimeoutMS: 2000,
		Rules: []config.WebhookRule{giftRule("gift", target)},
	}
	second := New(next, testLogger())
	defer second.Stop()
	restored, err := second.EnableQueuePersistence(dir, 5*time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	if restored != 3 {
		t.Fatalf("restored pending deliveries = %d, want 3", restored)
	}
	waitFor(t, 2*time.Second, func() bool { return second.Snapshot().Delivered == 3 })
	if rec.count() != 3 {
		t.Fatalf("restored deliveries reached the new endpoint %d times, want 3", rec.count())
	}
	second.Stop()

	third := New(next, testLogger())
	defer third.Stop()
	restored, err = third.EnableQueuePersistence(dir, 5*time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	if restored != 0 {
		t.Fatalf("completed deliveries returned after restart: %d", restored)
	}
}

func TestQueueClearedEmptiesPersistedPendingDeliveries(t *testing.T) {
	dir := t.TempDir()
	slow, releaseSlow := newBlockingWebhookServer(t, nil)
	defer func() {
		close(releaseSlow)
		slow.Close()
	}()
	rule := giftRule("gift", slow.URL)
	consumer := New(config.WebhookConfig{
		Enabled: true, TimeoutMS: 5000, Rules: []config.WebhookRule{rule},
	}, testLogger())
	defer consumer.Stop()
	if _, err := consumer.EnableQueuePersistence(dir, 5*time.Millisecond); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		consumer.Consume(domain.Message{
			ID: "m_clear", Time: time.Now(), Platform: "bilibili",
			Kind: domain.KindGift, Amount: 15,
		})
	}
	waitFor(t, 2*time.Second, func() bool { return consumer.Snapshot().Queued == 1 })
	consumer.QueueCleared()
	if queued := consumer.Snapshot().Queued; queued != 0 {
		t.Fatalf("webhook pending queue after clear = %d, want 0", queued)
	}

	raw, err := os.ReadFile(filepath.Join(dir, queuefile.WebhookName))
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != queuefile.Header(queuefile.KindWebhook) {
		t.Fatalf("cleared webhook queue should keep only its header, got %q", raw)
	}
}

func newBlockingWebhookServer(t *testing.T, onRequest func()) (*httptest.Server, chan struct{}) {
	t.Helper()
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if onRequest != nil {
			onRequest()
		}
		select {
		case <-r.Context().Done():
		case <-release:
		}
	}))
	return server, release
}
