package webhook

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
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

func TestCompactionDuringDeliveryHandoff(t *testing.T) {
	dir := t.TempDir()
	log, err := queuefile.Open(queuefile.Options{
		Dir: dir, Name: queuefile.WebhookName, Kind: queuefile.KindWebhook, Logger: testLogger(),
	})
	if err != nil {
		t.Fatal(err)
	}
	defer log.Close()
	// Drive the worker and the compactor separately, without starting HTTP.
	c := &Consumer{enabled: true, queueLog: log, logger: testLogger()}
	c.enqueue(compiledRule{WebhookRule: giftRule("gift", "http://localhost")}, domain.Message{Seq: 42, Kind: domain.KindGift})
	ctx := t.Context()
	taken := make(chan delivery, 1)
	go func() {
		d, _ := c.nextDelivery(ctx)
		taken <- d
	}()
	// Compaction can observe the in-flight entry as soon as it is published,
	// without waiting for nextDelivery to finish copying its return value.
	waitFor(t, 2*time.Second, func() bool {
		c.mu.RLock()
		defer c.mu.RUnlock()
		return c.inflight != nil
	})
	c.compactWebhookQueue()
	d := <-taken
	if d.id == 0 || d.ruleID != "gift" || d.recordBytes == 0 {
		t.Fatalf("invalid delivery after compaction: %+v", d)
	}
	if err := log.Close(); err != nil {
		t.Fatal(err)
	}
	if got := restoredSequences(t, dir, "http://localhost"); len(got) != 1 || got[0] != 42 {
		t.Fatalf("in-flight delivery lost or duplicated during compaction: %v", got)
	}
}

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
	rule := giftRule("gift", slow.URL+"/old-target")
	disabled := giftRule("disabled", slow.URL)
	disabled.MinAmount, disabled.MaxAmount = 21, 30
	removed := giftRule("removed", slow.URL)
	removed.MinAmount, removed.MaxAmount = 31, 40
	first := New(config.WebhookConfig{
		Enabled: true, TimeoutMS: 5000, Rules: []config.WebhookRule{rule, disabled, removed},
	}, testLogger())
	defer first.Stop()
	if _, err := first.EnableQueuePersistence(dir, 5*time.Millisecond); err != nil {
		t.Fatal(err)
	}
	for _, amount := range []float64{15, 25, 35, 16} {
		first.Consume(domain.Message{
			Time: time.Now(), Platform: "bilibili", Kind: domain.KindGift, Amount: amount,
		})
	}
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("first persisted delivery did not start")
	}
	if got := first.Snapshot().Queued; got != 3 {
		t.Fatalf("expected three pending requests besides the in-flight request, got %d", got)
	}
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
	if strings.Contains(string(raw), slow.URL) || strings.Contains(string(raw), "old-target") {
		t.Fatal("the queue log should not contain the target URL")
	}

	rec, target := startRecorder(t)
	disabled.Enabled = false
	next := config.WebhookConfig{
		Enabled: true, TimeoutMS: 2000,
		Rules: []config.WebhookRule{giftRule("gift", target), disabled},
	}
	second := New(next, testLogger())
	defer second.Stop()
	restored, err := second.EnableQueuePersistence(dir, 5*time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	if restored != 2 {
		t.Fatalf("restored %d deliveries, want only the two with a still-active rule", restored)
	}
	waitFor(t, 2*time.Second, func() bool { return second.Snapshot().Delivered == 2 })
	if rec.count() != 2 || rec.last(t).body.Message.Amount != 16 {
		t.Fatal("active deliveries did not reach the new endpoint in order")
	}
	second.Stop()

	// Adding the rules back cannot resurrect skipped deliveries.
	next.Rules = []config.WebhookRule{giftRule("gift", target), giftRule("disabled", target), giftRule("removed", target)}
	third := New(next, testLogger())
	defer third.Stop()
	restored, err = third.EnableQueuePersistence(dir, 5*time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	if restored != 0 {
		t.Fatalf("completed or skipped deliveries returned after restart: %d", restored)
	}
}

func TestFullQueueCompactionPreservesDeliveryOrder(t *testing.T) {
	dir := t.TempDir()
	started := make(chan struct{})
	slow, release := newBlockingWebhookServer(t, sync.OnceFunc(func() { close(started) }))
	defer slow.Close()
	defer close(release)
	_, fast := startRecorder(t)
	cfg := config.WebhookConfig{Enabled: true, TimeoutMS: 5000, Rules: []config.WebhookRule{giftRule("gift", fast)}}
	first := New(cfg, testLogger())
	defer first.Stop()
	if _, err := first.EnableQueuePersistence(dir, 0); err != nil {
		t.Fatal(err)
	}
	msg := domain.Message{ID: "completed-before-compaction", Platform: "bilibili", Kind: domain.KindGift, Amount: 15}
	first.Consume(msg)
	waitFor(t, 2*time.Second, func() bool { return first.Snapshot().Delivered == 1 })
	cfg.Rules = []config.WebhookRule{giftRule("gift", slow.URL)}
	if err := first.Apply(cfg); err != nil {
		t.Fatal(err)
	}
	msg.ID = "pending"
	first.Consume(msg)
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("first delivery did not start")
	}
	const limit = 128
	for msg.Seq = 1; msg.Seq <= limit+1; msg.Seq++ {
		first.Consume(msg)
	}
	if s := first.Snapshot(); s.Queued != limit || s.Dropped != 1 || s.Failed != 0 {
		t.Fatalf("unexpected status at capacity: %+v", s)
	}
	first.compactWebhookQueue()
	first.Stop()

	raw, err := os.ReadFile(filepath.Join(dir, queuefile.WebhookName))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "completed-before-compaction") || strings.Contains(string(raw), `"op":"done"`) {
		t.Fatal("compaction retained records of the completed delivery")
	}
	seqs := restoredSequences(t, dir, slow.URL)
	if len(seqs) != limit+1 {
		t.Fatalf("restored %d deliveries, want %d including the canceled request", len(seqs), limit+1)
	}
	for i, seq := range seqs {
		if seq != uint64(i) {
			t.Fatalf("restored delivery %d has sequence %d", i, seq)
		}
	}
}

func TestWebhookPersistenceFlushesBeforeStop(t *testing.T) {
	dir := t.TempDir()
	slow, release := newBlockingWebhookServer(t, nil)
	var releaseOnce sync.Once
	unblock := func() { releaseOnce.Do(func() { close(release) }) }
	defer func() {
		unblock()
		slow.Close()
	}()
	consumer := New(config.WebhookConfig{
		Enabled: true, TimeoutMS: 5000, Rules: []config.WebhookRule{giftRule("gift", slow.URL)},
	}, testLogger())
	defer consumer.Stop()
	if _, err := consumer.EnableQueuePersistence(dir, 0); err != nil {
		t.Fatal(err)
	}
	consumer.Consume(domain.Message{Seq: 7, Platform: "bilibili", Kind: domain.KindGift, Amount: 15})
	path := filepath.Join(dir, queuefile.WebhookName)
	readLog := func() string {
		raw, _ := os.ReadFile(path)
		return string(raw)
	}
	waitFor(t, 2*time.Second, func() bool {
		raw := readLog()
		return strings.Contains(raw, `"op":"add"`) && strings.Contains(raw, `"seq":7`)
	})

	unblock()
	waitFor(t, 2*time.Second, func() bool { return consumer.Snapshot().Delivered == 1 })
	waitFor(t, 2*time.Second, func() bool {
		return strings.Contains(readLog(), `"op":"done"`)
	})
}

func TestStopDoesNotReplayCompletedHTTPFailure(t *testing.T) {
	dir := t.TempDir()
	server := httptest.NewServer(http.NotFoundHandler())
	defer server.Close()
	cfg := config.WebhookConfig{Enabled: true, Rules: []config.WebhookRule{giftRule("gift", server.URL)}}
	// Hold the worker in failure logging until Stop, after the HTTP 404 is known.
	r, w := io.Pipe()
	defer w.Close()
	first := New(cfg, slog.New(slog.NewTextHandler(w, &slog.HandlerOptions{Level: slog.LevelWarn})))
	context.AfterFunc(first.ctx, func() { _ = r.Close() })
	defer first.Stop()
	if _, err := first.EnableQueuePersistence(dir, 0); err != nil {
		t.Fatal(err)
	}
	first.Consume(domain.Message{Seq: 1, Platform: "bilibili", Kind: domain.KindGift, Amount: 15})
	waitFor(t, 2*time.Second, func() bool { return strings.Contains(first.Snapshot().LastError, "404") })
	first.Stop()

	if seqs := restoredSequences(t, dir, server.URL); len(seqs) != 0 {
		t.Fatalf("completed HTTP 404 was queued for retry: %v", seqs)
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
	consumer.Consume(domain.Message{Seq: 3, Platform: "bilibili", Kind: domain.KindGift, Amount: 15})
	if s := consumer.Snapshot(); s.Queued != 1 || s.Dropped != 0 || s.Failed != 0 {
		t.Fatalf("unexpected status after queueing a new delivery: %+v", s)
	}
	consumer.Stop()
	if seqs := restoredSequences(t, dir, slow.URL); len(seqs) != 1 || seqs[0] != 3 {
		t.Fatalf("restored sequences after clear = %v, want [3]", seqs)
	}
}

func TestDisabledRuleQueuedDeliveriesStayDroppedAfterRestart(t *testing.T) {
	dir := t.TempDir()
	started := make(chan struct{})
	slow, release := newBlockingWebhookServer(t, sync.OnceFunc(func() { close(started) }))
	unblock := sync.OnceFunc(func() { close(release) })
	defer func() {
		unblock()
		slow.Close()
	}()
	rule := giftRule("gift", slow.URL)
	cfg := config.WebhookConfig{Enabled: true, TimeoutMS: 5000, Rules: []config.WebhookRule{rule}}
	consumer := New(cfg, testLogger())
	if _, err := consumer.EnableQueuePersistence(dir, 0); err != nil {
		t.Fatal(err)
	}
	consumer.Consume(domain.Message{ID: "in-flight", Platform: "bilibili", Kind: domain.KindGift, Amount: 15})
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("first delivery did not start")
	}
	for seq := uint64(1); seq <= 2; seq++ {
		consumer.Consume(domain.Message{
			Seq: seq, Platform: "bilibili", Kind: domain.KindGift, Amount: 15,
		})
	}
	waitFor(t, 2*time.Second, func() bool { return consumer.Snapshot().Queued == 2 })
	cfg.Rules[0].Enabled = false
	if err := consumer.Apply(cfg); err != nil {
		t.Fatal(err)
	}
	unblock()
	waitFor(t, 2*time.Second, func() bool { return consumer.Snapshot().Delivered == 1 })
	consumer.Stop()

	// Enable the rule again only after persisting the drops. A missing done
	// record would make the old pending deliveries eligible for delivery.
	cfg.Rules[0].Enabled = true
	restored := New(cfg, testLogger())
	defer restored.Stop()
	count, err := restored.EnableQueuePersistence(dir, 0)
	if err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("restored %d deliveries for the disabled rule, want 0", count)
	}
}

func restoredSequences(t *testing.T, dir, target string) []uint64 {
	t.Helper()
	// Keep delivery disabled so the worker cannot drain the restored queue.
	c := New(config.WebhookConfig{Rules: []config.WebhookRule{giftRule("gift", target)}}, testLogger())
	defer c.Stop()
	if _, err := c.EnableQueuePersistence(dir, 0); err != nil {
		t.Fatal(err)
	}
	var seqs []uint64
	for _, d := range c.queue {
		var body payload
		if err := json.Unmarshal(d.payload, &body); err != nil {
			t.Fatal(err)
		}
		seqs = append(seqs, body.Message.Seq)
	}
	return seqs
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
