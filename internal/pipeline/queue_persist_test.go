package pipeline

import (
	"context"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ohmykreee/live-rechat/internal/domain"
	"github.com/ohmykreee/live-rechat/internal/queuefile"
	"github.com/ohmykreee/live-rechat/internal/store"
)

// clearSink records queue-clear notifications from the middle layer.
type clearSink struct {
	captureSink
	mu      sync.Mutex
	cleared int
}

func (s *clearSink) QueueCleared() {
	s.mu.Lock()
	s.cleared++
	s.mu.Unlock()
}

func (s *clearSink) clearCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cleared
}

func testLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

// startPersistEngine creates an engine that writes its queue to dir. The
// returned stop function shuts the engine down and flushes the disk queue.
func startPersistEngine(t *testing.T, dir string, historySize int, sink Sink) (*Engine, func()) {
	t.Helper()
	repo, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = repo.Close() })
	engine := NewEngine(repo, "zh-Hans", historySize, 0, testLogger())
	engine.AddSink("test", sink)
	if _, err := engine.EnableQueuePersistence(dir, 5*time.Millisecond); err != nil {
		t.Fatalf("enable queue persistence: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	engine.Start(ctx)
	stop := func() {
		cancel()
		engine.Stop()
	}
	t.Cleanup(stop)
	return engine, stop
}

func emitChat(engine *Engine, content string, at time.Time) {
	engine.Emit(domain.Event{
		Platform: domain.PlatformBilibili, Source: "test", Kind: domain.KindMessage,
		Content: content, User: domain.User{ID: "u1", Name: "viewer"}, OccurredAt: at,
	})
}

func TestQueuePersistenceRestoresWithoutRedelivery(t *testing.T) {
	dir := t.TempDir()
	first := &clearSink{}
	engine, stop := startPersistEngine(t, dir, 100, first)
	base := time.Now()
	for i, content := range []string{"one", "two", "three"} {
		emitChat(engine, content, base.Add(time.Duration(i)*time.Millisecond))
	}
	waitFor(t, func() bool {
		messages, _ := first.snapshot()
		return len(messages) == 3
	})
	stop()

	second := &clearSink{}
	restored, _ := startPersistEngine(t, dir, 100, second)
	messages := restored.Snapshot()
	if len(messages) != 3 {
		t.Fatalf("expected 3 restored messages, got %d", len(messages))
	}
	for i, want := range []string{"one", "two", "three"} {
		if messages[i].Content != want {
			t.Fatalf("message %d = %q, want %q", i, messages[i].Content, want)
		}
	}
	time.Sleep(60 * time.Millisecond)
	if delivered, _ := second.snapshot(); len(delivered) != 0 {
		t.Fatalf("restored entries must not reach consumers again, got %d", len(delivered))
	}

	emitChat(restored, "four", time.Now())
	waitFor(t, func() bool {
		delivered, _ := second.snapshot()
		return len(delivered) == 1
	})
	time.Sleep(60 * time.Millisecond)
	all := restored.Snapshot()
	if len(all) != 4 || all[3].Content != "four" {
		t.Fatalf("new messages should follow restored ones: %+v", all)
	}
}

func TestQueuePersistenceHonorsRetention(t *testing.T) {
	dir := t.TempDir()
	sink := &clearSink{}
	engine, stop := startPersistEngine(t, dir, 2, sink)
	base := time.Now()
	for i, content := range []string{"one", "two", "three", "four"} {
		emitChat(engine, content, base.Add(time.Duration(i)*time.Millisecond))
	}
	waitFor(t, func() bool {
		messages, _ := sink.snapshot()
		return len(messages) == 4
	})
	stop()

	restored, _ := startPersistEngine(t, dir, 2, &clearSink{})
	messages := restored.Snapshot()
	if len(messages) != 2 {
		t.Fatalf("restored queue should follow the retention limit, got %d", len(messages))
	}
	if messages[0].Content != "three" || messages[1].Content != "four" {
		t.Fatalf("restored the wrong entries: %+v", messages)
	}
}

func TestClearQueueDropsMemoryDiskAndNotifiesSink(t *testing.T) {
	dir := t.TempDir()
	sink := &clearSink{}
	engine, stop := startPersistEngine(t, dir, 100, sink)
	base := time.Now()
	emitChat(engine, "one", base)
	emitChat(engine, "two", base.Add(time.Millisecond))
	waitFor(t, func() bool {
		messages, _ := sink.snapshot()
		return len(messages) == 2
	})

	if cleared := engine.ClearQueue(); cleared != 2 {
		t.Fatalf("ClearQueue() = %d, want 2", cleared)
	}
	if sink.clearCount() != 1 {
		t.Fatalf("queue consumer should be told once, got %d", sink.clearCount())
	}
	if messages := engine.Snapshot(); len(messages) != 0 {
		t.Fatalf("the in-memory queue should be empty, got %d", len(messages))
	}
	raw, err := os.ReadFile(filepath.Join(dir, queuefile.MiddlewareName))
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != queuefile.Header(queuefile.KindMiddleware) {
		t.Fatalf("the disk queue should only keep the header, got %q", string(raw))
	}
	stop()

	restored, _ := startPersistEngine(t, dir, 100, &clearSink{})
	if messages := restored.Snapshot(); len(messages) != 0 {
		t.Fatalf("cleared entries came back after a restart: %+v", messages)
	}
}

func TestQueuePersistenceDropsDamagedTail(t *testing.T) {
	dir := t.TempDir()
	sink := &clearSink{}
	engine, stop := startPersistEngine(t, dir, 100, sink)
	base := time.Now()
	emitChat(engine, "one", base)
	emitChat(engine, "two", base.Add(time.Millisecond))
	waitFor(t, func() bool {
		messages, _ := sink.snapshot()
		return len(messages) == 2
	})
	stop()

	path := filepath.Join(dir, queuefile.MiddlewareName)
	file, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.WriteString(`{"id":"torn`); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}

	restored, restoredStop := startPersistEngine(t, dir, 100, &clearSink{})
	messages := restored.Snapshot()
	if len(messages) != 2 || messages[0].Content != "one" || messages[1].Content != "two" {
		t.Fatalf("a torn tail must not hide complete entries: %+v", messages)
	}
	restoredStop()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(raw) == 0 || raw[len(raw)-1] != '\n' {
		t.Fatalf("the rewritten log should end with a complete record: %q", string(raw))
	}
}

func TestQueuePersistenceReplacesUnknownFormat(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, queuefile.MiddlewareName)
	if err := os.WriteFile(path, []byte("other tool\n{\"id\":\"x\"}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	engine, _ := startPersistEngine(t, dir, 100, &clearSink{})
	if messages := engine.Snapshot(); len(messages) != 0 {
		t.Fatalf("an unknown format must not be parsed: %+v", messages)
	}
}

func TestQueuePersistenceRejectsAnotherQueueFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, queuefile.MiddlewareName)
	foreign := queuefile.Header(queuefile.KindWeb) + "{\"id\":\"m1\"}\n"
	if err := os.WriteFile(path, []byte(foreign), 0o600); err != nil {
		t.Fatal(err)
	}
	repo, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = repo.Close() })
	engine := NewEngine(repo, "zh-Hans", 100, 0, testLogger())
	if _, err := engine.EnableQueuePersistence(dir, 0); err == nil {
		t.Fatal("a log for another queue kind must be rejected")
	}
	if messages := engine.Snapshot(); len(messages) != 0 {
		t.Fatalf("a foreign queue log must not be parsed: %+v", messages)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != foreign {
		t.Fatalf("a foreign queue log must be left untouched, got %q", string(raw))
	}
}

func TestQueuePersistenceMigratesV1Header(t *testing.T) {
	dir := t.TempDir()
	line, err := encodeQueueEntry(domain.Message{
		ID: "m_old", Time: time.Now(), Platform: domain.PlatformBilibili,
		Kind: domain.KindMessage, Text: "legacy",
	})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, queuefile.MiddlewareName)
	legacy := append([]byte("# live-rechat queue v1\n"), line...)
	if err := os.WriteFile(path, legacy, 0o600); err != nil {
		t.Fatal(err)
	}
	engine, stop := startPersistEngine(t, dir, 100, &clearSink{})
	if messages := engine.Snapshot(); len(messages) != 1 || messages[0].ID != "m_old" {
		t.Fatalf("legacy v1 queue was not restored: %+v", messages)
	}
	stop()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(raw), queuefile.Header(queuefile.KindMiddleware)) {
		t.Fatalf("legacy queue was not migrated to v2: %q", raw)
	}
}
