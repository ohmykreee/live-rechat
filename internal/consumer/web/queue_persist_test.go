package web

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/ohmykreee/live-rechat/internal/config"
	"github.com/ohmykreee/live-rechat/internal/domain"
	"github.com/ohmykreee/live-rechat/internal/queuefile"
)

func persistedChat(id, platform, content string) domain.Message {
	return domain.Message{
		ID: id, Time: time.Now(), Platform: platform, Kind: domain.KindMessage,
		User: domain.User{ID: "u1", Name: "viewer"}, Content: content, Text: content,
	}
}

func messageLookup(messages ...domain.Message) MessageLookup {
	byID := make(map[string]domain.Message, len(messages))
	for _, message := range messages {
		byID[message.ID] = message
	}
	return func(id string) (domain.Message, bool) {
		message, ok := byID[id]
		return message, ok
	}
}

func TestWebQueuePersistenceRestoresVisibleHistory(t *testing.T) {
	dir := t.TempDir()
	cfg := config.WebConfig{
		Enabled:     true,
		MaxMessages: 3,
		Filters:     map[string]map[string]bool{"bilibili": {"gift": false}},
	}
	first := New(cfg, testLogger())
	t.Cleanup(first.Stop)
	if _, err := first.EnableQueuePersistence(dir, 5*time.Millisecond, messageLookup()); err != nil {
		t.Fatal(err)
	}
	messages := []domain.Message{
		persistedChat("m1", "bilibili", "one"),
		persistedChat("m2", "bilibili", "two"),
		persistedChat("m3", "kuaishou", "three"),
		persistedChat("m4", "bilibili", "four"),
	}
	first.Consume(giftMessage("g1", 1))
	for _, message := range messages {
		first.Consume(message)
	}
	if status := first.Status(); status.Messages != 3 {
		t.Fatalf("visible history before stop should keep 3 messages, got %d", status.Messages)
	}
	first.Stop()

	raw, err := os.ReadFile(filepath.Join(dir, queuefile.WebName))
	if err != nil {
		t.Fatal(err)
	}
	header := queuefile.Header(queuefile.KindWeb)
	if !strings.HasPrefix(string(raw), header) {
		t.Fatalf("web queue log should carry its own header: %q", raw)
	}
	if strings.Contains(string(raw), "three") || strings.Contains(string(raw), `"platform"`) {
		t.Fatalf("web queue log should store references instead of full message bodies: %q", raw)
	}

	lookup := messageLookup(messages...)
	hidden := config.WebConfig{
		Enabled:     true,
		MaxMessages: 2,
		Filters:     map[string]map[string]bool{"kuaishou": {"message": false}},
	}
	second := New(hidden, testLogger())
	t.Cleanup(second.Stop)
	restored, err := second.EnableQueuePersistence(dir, 5*time.Millisecond, lookup)
	if err != nil {
		t.Fatal(err)
	}
	if restored != 2 {
		t.Fatalf("restored history should apply current filters and limit, got %d", restored)
	}
	snapshot := second.snapshotLocked()
	// Filtering m3 before applying the limit leaves room for m2.
	if len(snapshot.Messages) != 2 || snapshot.Messages[0].ID != "m2" || snapshot.Messages[1].ID != "m4" {
		t.Fatalf("unexpected restored history: %+v", snapshot.Messages)
	}
}

func TestWebQueueResizeSurvivesStopBeforeFlush(t *testing.T) {
	checkWebQueueResize(t, false)
}

func TestWebQueueResizeSurvivesPeriodicRewrite(t *testing.T) {
	checkWebQueueResize(t, true)
}

func checkWebQueueResize(t *testing.T, waitForFlush bool) {
	t.Helper()
	dir := t.TempDir()
	synctest.Test(t, func(t *testing.T) {
		cfg := config.WebConfig{
			Enabled: true, MaxMessages: 2,
			Highlight: config.WebHighlightConfig{
				Enabled: true, History: 2,
				Rules: []config.WebHighlightRule{{ID: "gift", Enabled: true, Platforms: []string{"bilibili"}, Kind: "gift"}},
			},
		}
		old, latest := giftMessage("old", 1), giftMessage("latest", 2)
		old.Time, latest.Time = time.Now(), time.Now()
		open := func() *Consumer {
			t.Helper()
			c := New(cfg, testLogger())
			t.Cleanup(c.Stop)
			if _, err := c.EnableQueuePersistence(dir, 0, messageLookup(old, latest)); err != nil {
				t.Fatal(err)
			}
			return c
		}
		checkLatest := func(stage string, got Snapshot) {
			t.Helper()
			if len(got.Messages) != 1 || got.Messages[0].ID != latest.ID ||
				len(got.Highlights) != 1 || got.Highlights[0].ID != latest.ID {
				t.Fatalf("%s: want only the latest gift, got %d messages and %d highlights", stage, len(got.Messages), len(got.Highlights))
			}
		}
		c := open()
		c.Consume(old)
		c.Consume(latest)
		small := cfg
		small.MaxMessages, small.Highlight.History = 1, 1
		c.Apply(small)
		c.Apply(cfg)
		checkLatest("before stop", c.snapshotLocked())
		if waitForFlush {
			time.Sleep(queuefile.FlushInterval)
			synctest.Wait()
		}
		c.Stop()
		checkLatest("after restart", open().snapshotLocked())
	})
}

func TestWebQueuePersistenceClearsWithQueue(t *testing.T) {
	dir := t.TempDir()
	cfg := config.WebConfig{
		Enabled: true, MaxMessages: 10,
		Highlight: config.WebHighlightConfig{
			Enabled: true, History: 5,
			Rules: []config.WebHighlightRule{{ID: "gift", Enabled: true, Platforms: []string{"bilibili"}, Kind: "gift"}},
		},
	}
	message := persistedChat("m1", "bilibili", "one")
	highlight := domain.Message{
		ID: "h1", Time: time.Now(), Platform: "bilibili", Kind: domain.KindGift,
		User: domain.User{ID: "u1", Name: "viewer"}, Text: "gift one",
	}
	lookup := messageLookup(message)
	first := New(cfg, testLogger())
	t.Cleanup(first.Stop)
	if _, err := first.EnableQueuePersistence(dir, 5*time.Millisecond, lookup); err != nil {
		t.Fatal(err)
	}
	first.Consume(message)
	first.Consume(highlight)
	first.QueueCleared()
	first.Stop()

	raw, err := os.ReadFile(filepath.Join(dir, queuefile.WebName))
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != queuefile.Header(queuefile.KindWeb) {
		t.Fatalf("cleared web queue should keep only its header, got %q", raw)
	}
	raw, err = os.ReadFile(filepath.Join(dir, queuefile.WebHighlightsName))
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != queuefile.Header(queuefile.KindWebHighlights) {
		t.Fatalf("cleared highlight queue should keep only its header, got %q", raw)
	}

	second := New(cfg, testLogger())
	t.Cleanup(second.Stop)
	restored, err := second.EnableQueuePersistence(dir, 5*time.Millisecond, lookup)
	if err != nil {
		t.Fatal(err)
	}
	if restored != 0 || len(second.snapshotLocked().Messages) != 0 {
		t.Fatalf("cleared history returned after restart: %d messages", restored)
	}
	if len(second.highlights) != 0 {
		t.Fatalf("cleared highlights returned after restart: %+v", second.highlights)
	}
}

func TestWebHighlightPersistenceRestoresFullMessages(t *testing.T) {
	dir := t.TempDir()
	cfg := config.WebConfig{
		Enabled: true, MaxMessages: 1,
		Highlight: config.WebHighlightConfig{
			Enabled: true, History: 2,
			Rules: []config.WebHighlightRule{{ID: "gift", Enabled: true, Platforms: []string{"bilibili"}, Kind: "gift"}},
		},
	}
	first := New(cfg, testLogger())
	t.Cleanup(first.Stop)
	if _, err := first.EnableQueuePersistence(dir, 5*time.Millisecond, messageLookup()); err != nil {
		t.Fatal(err)
	}
	gift := func(id, text string) domain.Message {
		return domain.Message{
			ID: id, Time: time.Now(), Platform: "bilibili", Kind: domain.KindGift,
			User: domain.User{ID: "u1", Name: "viewer"}, Text: text, Color: "#7c9c86",
		}
	}
	first.Consume(persistedChat("chat", "bilibili", "chat"))
	first.Consume(gift("h1", "gift one"))
	first.Consume(gift("h2", "gift two"))
	if status := first.Status(); status.Messages != 1 {
		t.Fatalf("visible history should be limited to one message, got %d", status.Messages)
	}
	if len(first.highlights) != 2 {
		t.Fatalf("highlight history should hold two gifts, got %d", len(first.highlights))
	}
	first.Stop()

	raw, err := os.ReadFile(filepath.Join(dir, queuefile.WebHighlightsName))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(raw), queuefile.Header(queuefile.KindWebHighlights)) {
		t.Fatalf("highlight queue log should carry its own header: %q", raw)
	}
	if !strings.Contains(string(raw), "gift one") || !strings.Contains(string(raw), "gift two") {
		t.Fatalf("highlight queue log should store full messages: %q", raw)
	}

	// An empty lookup cannot resolve visible-history references, but highlights
	// carry their own complete messages and must still restore.
	second := New(cfg, testLogger())
	t.Cleanup(second.Stop)
	restored, err := second.EnableQueuePersistence(dir, 5*time.Millisecond, messageLookup())
	if err != nil {
		t.Fatal(err)
	}
	if restored != 0 {
		t.Fatalf("unresolved history references should not restore, got %d", restored)
	}
	snapshot := second.snapshotLocked()
	if len(snapshot.Messages) != 0 {
		t.Fatalf("visible history should depend on resolved references, got %d", len(snapshot.Messages))
	}
	if len(snapshot.Highlights) != 2 || snapshot.Highlights[0].ID != "h1" || snapshot.Highlights[1].ID != "h2" {
		t.Fatalf("highlights should restore from their full messages: %+v", snapshot.Highlights)
	}
	if snapshot.Highlights[0].Text != "gift one" || snapshot.Highlights[1].Color != "#7c9c86" {
		t.Fatalf("restored highlights lost message data: %+v", snapshot.Highlights)
	}
}
