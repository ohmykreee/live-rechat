package webhook

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ohmykreee/live-rechat/internal/config"
	"github.com/ohmykreee/live-rechat/internal/domain"
)

type received struct {
	header http.Header
	body   payload
	raw    string
}

type recorder struct {
	mu       sync.Mutex
	requests []received
	status   int
}

func (r *recorder) handler(w http.ResponseWriter, request *http.Request) {
	raw, _ := io.ReadAll(request.Body)
	item := received{header: request.Header.Clone(), raw: string(raw)}
	_ = json.Unmarshal(raw, &item.body)
	r.mu.Lock()
	r.requests = append(r.requests, item)
	status := r.status
	r.mu.Unlock()
	if status == 0 {
		status = http.StatusOK
	}
	w.WriteHeader(status)
}

func (r *recorder) count() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.requests)
}

func (r *recorder) last(t *testing.T) received {
	t.Helper()
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.requests) == 0 {
		t.Fatal("no webhook request received")
	}
	return r.requests[len(r.requests)-1]
}

func startRecorder(t *testing.T) (*recorder, string) {
	t.Helper()
	rec := &recorder{}
	server := httptest.NewServer(http.HandlerFunc(rec.handler))
	t.Cleanup(server.Close)
	return rec, server.URL
}

func testLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func giftRule(id, target string) config.WebhookRule {
	return config.WebhookRule{
		ID: id, Name: id, Enabled: true, Platforms: []string{"bilibili"},
		Kind: "gift", MinAmount: 10, MaxAmount: 20, URL: target,
	}
}

func waitFor(t *testing.T, timeout time.Duration, condition func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if condition() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("condition not met in time")
}

func TestConsumerPushesMatchedMessage(t *testing.T) {
	rec, target := startRecorder(t)
	consumer := New(config.WebhookConfig{
		Enabled: true, TimeoutMS: 2000, Rules: []config.WebhookRule{giftRule("gift", target)},
	}, testLogger())
	defer consumer.Stop()

	consumer.Consume(domain.Message{
		ID: "m_1", Time: time.Now(), Platform: "bilibili", Source: "gift",
		Kind: domain.KindGift, User: domain.User{ID: "42", Name: "观众"},
		Content: "小心心", Text: "观众 送出 小心心 ×1", Amount: 15, Currency: "CNY",
		Metadata:    map[string]any{"gift_id": "1000", "count": float64(1)},
		RawSourceID: "1000",
	})

	waitFor(t, 2*time.Second, func() bool { return consumer.Snapshot().Delivered == 1 })
	item := rec.last(t)
	if item.body.Event != "message" || item.body.Rule.ID != "gift" || item.body.Rule.Name != "gift" {
		t.Fatalf("unexpected envelope: %+v", item.body)
	}
	if item.body.Test {
		t.Fatal("live push must not be marked as a test")
	}
	if item.body.Message.ID != "m_1" || item.body.Message.Amount != 15 ||
		item.body.Message.Metadata["gift_id"] != "1000" || item.body.Message.RawSourceID != "1000" {
		t.Fatalf("message payload lost data: %+v", item.body.Message)
	}
	if item.header.Get("Content-Type") != "application/json; charset=utf-8" {
		t.Fatalf("unexpected content type %q", item.header.Get("Content-Type"))
	}
	if item.header.Get("X-Live-Rechat-Event") != "message" || item.header.Get("X-Live-Rechat-Rule") != "gift" {
		t.Fatalf("unexpected headers %+v", item.header)
	}
	if !strings.Contains(item.header.Get("User-Agent"), "live-rechat/") {
		t.Fatalf("unexpected user agent %q", item.header.Get("User-Agent"))
	}
	status := consumer.Snapshot()
	if status.Failed != 0 || status.LastError != "" || status.Queued != 0 {
		t.Fatalf("unexpected status %+v", status)
	}
}

func TestConsumerFiltersAndDisabledState(t *testing.T) {
	rec, target := startRecorder(t)
	rule := giftRule("gift", target)
	consumer := New(config.WebhookConfig{Enabled: true, Rules: []config.WebhookRule{rule}}, testLogger())
	defer consumer.Stop()

	consumer.Consume(domain.Message{Platform: "kuaishou", Kind: domain.KindGift, Amount: 15})
	consumer.Consume(domain.Message{Platform: "bilibili", Kind: domain.KindGift, Amount: 5})
	consumer.Consume(domain.Message{Platform: "bilibili", Kind: domain.KindMessage, Amount: 15})
	if err := consumer.Apply(config.WebhookConfig{Enabled: false, Rules: []config.WebhookRule{rule}}); err != nil {
		t.Fatal(err)
	}
	consumer.Consume(domain.Message{Platform: "bilibili", Kind: domain.KindGift, Amount: 15})
	if status := consumer.Snapshot(); status.Enabled || status.Queued != 0 {
		t.Fatalf("disabled consumer should have no pending deliveries: %+v", status)
	}
	if err := consumer.Apply(config.WebhookConfig{Enabled: true, Rules: []config.WebhookRule{rule}}); err != nil {
		t.Fatal(err)
	}
	// The worker processes the queue in order. This delivery also completes
	// any earlier work that might have been incorrectly accepted.
	consumer.Consume(domain.Message{ID: "after-enable", Platform: "bilibili", Kind: domain.KindGift, Amount: 15})
	waitFor(t, 2*time.Second, func() bool { return rec.count() > 0 })
	if rec.count() != 1 || rec.last(t).body.Message.ID != "after-enable" {
		t.Fatal("only the matching message after re-enabling should be sent")
	}
}

func TestConsumerStopsAfterFirstMatchingRule(t *testing.T) {
	recFirst, first := startRecorder(t)
	recSecond, second := startRecorder(t)
	consumer := New(config.WebhookConfig{
		Enabled: true,
		Rules:   []config.WebhookRule{giftRule("first", first), giftRule("second", second)},
	}, testLogger())
	defer consumer.Stop()

	for range 2 {
		consumer.Consume(domain.Message{Platform: "bilibili", Kind: domain.KindGift, Amount: 15})
	}
	// A second delivery to the first rule must follow the first message
	// without an intervening delivery to the lower-priority rule.
	waitFor(t, 2*time.Second, func() bool { return recFirst.count() == 2 })
	if recSecond.count() != 0 {
		t.Fatal("lower-priority rules must not push after a match")
	}
}

func TestQueueClearedDropsPendingDeliveries(t *testing.T) {
	var rec recorder
	started := make(chan struct{})
	release := make(chan struct{})
	unblock := sync.OnceFunc(func() { close(release) })
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rec.handler(w, r)
		if rec.count() == 1 {
			close(started)
			<-release
		}
	}))
	defer server.Close()
	defer unblock()
	consumer := New(config.WebhookConfig{
		Enabled: true, TimeoutMS: 5000, Rules: []config.WebhookRule{giftRule("gift", server.URL)},
	}, testLogger())
	defer consumer.Stop()

	consumer.Consume(domain.Message{Platform: "bilibili", Kind: domain.KindGift, Amount: 15})
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("first delivery did not start")
	}
	for i := 0; i < 3; i++ {
		consumer.Consume(domain.Message{Platform: "bilibili", Kind: domain.KindGift, Amount: 15})
	}
	waitFor(t, 2*time.Second, func() bool { return consumer.Snapshot().Queued == 3 })

	consumer.QueueCleared()
	if queued := consumer.Snapshot().Queued; queued != 0 {
		t.Fatalf("pending deliveries after clear = %d, want 0", queued)
	}
	consumer.Consume(domain.Message{ID: "after-clear", Platform: "bilibili", Kind: domain.KindGift, Amount: 15})
	unblock()
	waitFor(t, 2*time.Second, func() bool { return consumer.Snapshot().Delivered >= 2 })
	if rec.count() != 2 || rec.last(t).body.Message.ID != "after-clear" {
		t.Fatal("expected only the in-flight request and the new message after clear")
	}
}

func TestDisablingRuleDropsQueuedDeliveries(t *testing.T) {
	var rec recorder
	started := make(chan struct{})
	release := make(chan struct{})
	unblock := sync.OnceFunc(func() { close(release) })
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rec.handler(w, r)
		if rec.count() == 1 {
			close(started)
			<-release
		}
	}))
	defer server.Close()
	defer unblock()
	rule := giftRule("gift", server.URL)
	consumer := New(config.WebhookConfig{
		Enabled: true, TimeoutMS: 5000, Rules: []config.WebhookRule{rule},
	}, testLogger())
	defer consumer.Stop()

	consumer.Consume(domain.Message{ID: "in-flight", Platform: "bilibili", Kind: domain.KindGift, Amount: 15})
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("first delivery did not start")
	}
	for seq := uint64(1); seq <= 3; seq++ {
		consumer.Consume(domain.Message{
			Seq: seq, Platform: "bilibili", Kind: domain.KindGift, Amount: 15,
		})
	}
	waitFor(t, 2*time.Second, func() bool { return consumer.Snapshot().Queued == 3 })

	rule.Enabled = false
	if err := consumer.Apply(config.WebhookConfig{
		Enabled: true, TimeoutMS: 5000, Rules: []config.WebhookRule{rule},
	}); err != nil {
		t.Fatal(err)
	}
	if status := consumer.Snapshot(); status.Queued != 0 || status.Failed != 0 {
		t.Fatalf("disabling a rule kept its pending deliveries: %+v", status)
	}
	unblock()
	waitFor(t, 2*time.Second, func() bool { return consumer.Snapshot().Delivered == 1 })
	if rec.count() != 1 {
		t.Fatalf("disabled rule deliveries = %d, want only the in-flight request", rec.count())
	}

	rule.Enabled = true
	if err := consumer.Apply(config.WebhookConfig{
		Enabled: true, TimeoutMS: 5000, Rules: []config.WebhookRule{rule},
	}); err != nil {
		t.Fatal(err)
	}
	consumer.Consume(domain.Message{ID: "after-enable", Platform: "bilibili", Kind: domain.KindGift, Amount: 15})
	waitFor(t, 2*time.Second, func() bool { return consumer.Snapshot().Delivered == 2 })
	if rec.count() != 2 || rec.last(t).body.Message.ID != "after-enable" {
		t.Fatal("new deliveries did not continue after the disabled queue entries were dropped")
	}
}

func TestConsumerRecordsFailure(t *testing.T) {
	rec, target := startRecorder(t)
	rec.status = http.StatusInternalServerError
	consumer := New(config.WebhookConfig{
		Enabled: true, Rules: []config.WebhookRule{giftRule("gift", target)},
	}, testLogger())
	defer consumer.Stop()

	consumer.Consume(domain.Message{Platform: "bilibili", Kind: domain.KindGift, Amount: 15})
	waitFor(t, 2*time.Second, func() bool { return consumer.Snapshot().Failed == 1 })
	status := consumer.Snapshot()
	if status.Delivered != 0 {
		t.Fatalf("failed push must not count as delivered: %+v", status)
	}
	if !strings.Contains(status.LastError, "500") {
		t.Fatalf("last error should mention the status code: %q", status.LastError)
	}
}

func TestConsumerTestRule(t *testing.T) {
	rec, target := startRecorder(t)
	consumer := New(config.WebhookConfig{
		Enabled: true, Rules: []config.WebhookRule{giftRule("gift", target)},
	}, testLogger())
	defer consumer.Stop()

	if err := consumer.Test("gift"); err != nil {
		t.Fatal(err)
	}
	item := rec.last(t)
	if !item.body.Test {
		t.Fatal("manual test must be marked in the payload")
	}
	if item.body.Message.Platform != "bilibili" || item.body.Message.Kind != domain.KindGift {
		t.Fatalf("test message should follow the rule scope: %+v", item.body.Message)
	}
	if status := consumer.Snapshot(); status.Delivered != 1 {
		t.Fatalf("test delivery should be counted: %+v", status)
	}

	if err := consumer.Test("missing"); err == nil {
		t.Fatal("unknown rule should fail")
	}
}

func TestConsumerTestRejectsDisabledRule(t *testing.T) {
	rec, target := startRecorder(t)
	rule := giftRule("gift", target)
	rule.Enabled = false
	consumer := New(config.WebhookConfig{
		Enabled: true, TimeoutMS: 2000, Rules: []config.WebhookRule{rule},
	}, testLogger())
	defer consumer.Stop()

	if err := consumer.Test("gift"); err == nil || !strings.Contains(err.Error(), "disabled") {
		t.Fatalf("disabled rule test returned %v, want a disabled error", err)
	}
	if rec.count() != 0 {
		t.Fatalf("disabled rule manual test made %d requests", rec.count())
	}
	if status := consumer.Snapshot(); status.Delivered != 0 {
		t.Fatalf("disabled rule manual test changed the delivered counter: %+v", status)
	}
}

func TestConsumerTestRequiresEnabled(t *testing.T) {
	_, target := startRecorder(t)
	consumer := New(config.WebhookConfig{
		Enabled: false, Rules: []config.WebhookRule{giftRule("gift", target)},
	}, testLogger())
	defer consumer.Stop()

	if err := consumer.Test("gift"); err == nil || !strings.Contains(err.Error(), "not enabled") {
		t.Fatalf("expected a disabled error, got %v", err)
	}
}

func TestApplyRejectsInvalidRules(t *testing.T) {
	consumer := New(config.WebhookConfig{}, testLogger())
	defer consumer.Stop()

	tests := []struct {
		name string
		rule config.WebhookRule
		want string
	}{
		{"empty url", config.WebhookRule{ID: "x", Name: "x"}, "missing a push URL"},
		{"bad scheme", config.WebhookRule{ID: "x", Name: "x", URL: "ftp://example.com/hook"}, "must have a push URL starting with http:// or https://"},
		{"missing host", config.WebhookRule{ID: "x", Name: "x", URL: "http://"}, "must have a push URL starting with http:// or https://"},
		{"message regex", config.WebhookRule{ID: "x", Name: "x", URL: "https://example.com", Kind: "message"}, "require a regular expression"},
		{"bad regex", config.WebhookRule{ID: "x", Name: "x", URL: "https://example.com", Kind: "paid_top", ContentRegex: "("}, "invalid regular expression"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := consumer.Apply(config.WebhookConfig{Enabled: true, Rules: []config.WebhookRule{test.rule}})
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("expected error containing %q, got %v", test.want, err)
			}
		})
	}
}

func TestPayloadShape(t *testing.T) {
	rule := compiledRule{
		WebhookRule: giftRule("gift", "https://example.com/hook"),
		url:         "https://example.com/hook",
	}
	raw, err := buildPayload(rule, domain.Message{ID: "m_1", Platform: "bilibili", Kind: domain.KindGift}, false)
	if err != nil {
		t.Fatal(err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"event", "sent_at", "rule", "message"} {
		if _, ok := decoded[key]; !ok {
			t.Fatalf("payload missing %q: %s", key, raw)
		}
	}
	if _, ok := decoded["test"]; ok {
		t.Fatalf("live payload must omit the test flag: %s", raw)
	}
	message, ok := decoded["message"].(map[string]any)
	if !ok || message["id"] != "m_1" || message["platform"] != "bilibili" {
		t.Fatalf("unexpected message payload: %s", raw)
	}
}

func TestFailureDoesNotLeakWebhookURL(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	target := server.URL + "/hook?token=secret"
	server.Close()

	consumer := New(config.WebhookConfig{
		Enabled: true, TimeoutMS: 1000,
		Rules: []config.WebhookRule{giftRule("gift", target)},
	}, testLogger())
	defer consumer.Stop()

	consumer.Consume(domain.Message{Platform: "bilibili", Kind: domain.KindGift, Amount: 15})
	waitFor(t, 3*time.Second, func() bool { return consumer.Snapshot().Failed == 1 })
	if message := consumer.Snapshot().LastError; strings.Contains(message, "secret") {
		t.Fatalf("webhook token leaked into the error: %q", message)
	}
}
