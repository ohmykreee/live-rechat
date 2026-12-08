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

	"github.com/ohmykreee/live-rechat/internal/consumer/web"
	"github.com/ohmykreee/live-rechat/internal/domain"
	"github.com/ohmykreee/live-rechat/internal/store"
)

// mirrorSink mimics the web consumer: it keeps no queue of its own, but it must
// hear about a cleared or restored queue.
type mirrorSink struct {
	captureSink
	mu      sync.Mutex
	seeded  []domain.Message
	cleared int
}

func (s *mirrorSink) QueueSeeded(messages []domain.Message) {
	s.mu.Lock()
	s.seeded = append([]domain.Message(nil), messages...)
	s.mu.Unlock()
}

func (s *mirrorSink) QueueCleared() {
	s.mu.Lock()
	s.cleared++
	s.mu.Unlock()
}

func (s *mirrorSink) seededCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.seeded)
}

func (s *mirrorSink) clearCount() int {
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
	engine := NewEngine(repo, "zh-Hans", historySize, 0, web.NewPresenceTracker(time.Minute, 20), testLogger())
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
	first := &mirrorSink{}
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

	second := &mirrorSink{}
	restored, _ := startPersistEngine(t, dir, 100, second)
	messages, _ := restored.Snapshot()
	if len(messages) != 3 {
		t.Fatalf("expected 3 restored messages, got %d", len(messages))
	}
	for i, want := range []string{"one", "two", "three"} {
		if messages[i].Content != want {
			t.Fatalf("message %d = %q, want %q", i, messages[i].Content, want)
		}
	}
	if seeded := second.seededCount(); seeded != 3 {
		t.Fatalf("queue mirror should receive the restored entries, got %d", seeded)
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
	all, _ := restored.Snapshot()
	if len(all) != 4 || all[3].Content != "four" {
		t.Fatalf("new messages should follow restored ones: %+v", all)
	}
}

func TestQueuePersistenceHonorsRetention(t *testing.T) {
	dir := t.TempDir()
	sink := &mirrorSink{}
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

	restored, _ := startPersistEngine(t, dir, 2, &mirrorSink{})
	messages, _ := restored.Snapshot()
	if len(messages) != 2 {
		t.Fatalf("restored queue should follow the retention limit, got %d", len(messages))
	}
	if messages[0].Content != "three" || messages[1].Content != "four" {
		t.Fatalf("restored the wrong entries: %+v", messages)
	}
}

func TestClearQueueDropsMemoryDiskAndMirror(t *testing.T) {
	dir := t.TempDir()
	sink := &mirrorSink{}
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
		t.Fatalf("queue mirror should be told once, got %d", sink.clearCount())
	}
	if messages, _ := engine.Snapshot(); len(messages) != 0 {
		t.Fatalf("the in-memory queue should be empty, got %d", len(messages))
	}
	raw, err := os.ReadFile(filepath.Join(dir, queueLogName))
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != queueLogHeader {
		t.Fatalf("the disk queue should only keep the header, got %q", string(raw))
	}
	stop()

	restored, _ := startPersistEngine(t, dir, 100, &mirrorSink{})
	if messages, _ := restored.Snapshot(); len(messages) != 0 {
		t.Fatalf("cleared entries came back after a restart: %+v", messages)
	}
}

func TestQueuePersistenceDropsDamagedTail(t *testing.T) {
	dir := t.TempDir()
	sink := &mirrorSink{}
	engine, stop := startPersistEngine(t, dir, 100, sink)
	base := time.Now()
	emitChat(engine, "one", base)
	emitChat(engine, "two", base.Add(time.Millisecond))
	waitFor(t, func() bool {
		messages, _ := sink.snapshot()
		return len(messages) == 2
	})
	stop()

	path := filepath.Join(dir, queueLogName)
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

	restored, restoredStop := startPersistEngine(t, dir, 100, &mirrorSink{})
	messages, _ := restored.Snapshot()
	if len(messages) != 2 || messages[0].Content != "one" || messages[1].Content != "two" {
		t.Fatalf("a torn tail must not hide complete entries: %+v", messages)
	}
	restoredStop()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) == "" || raw[len(raw)-1] != '\n' {
		t.Fatalf("the rewritten log should end with a complete record: %q", string(raw))
	}
}

func TestQueuePersistenceReplacesUnknownFormat(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, queueLogName)
	if err := os.WriteFile(path, []byte("other tool\n{\"id\":\"x\"}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	engine, _ := startPersistEngine(t, dir, 100, &mirrorSink{})
	if messages, _ := engine.Snapshot(); len(messages) != 0 {
		t.Fatalf("an unknown format must not be parsed: %+v", messages)
	}
}

func readQueueLog(t *testing.T, dir string) []string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(dir, queueLogName))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSuffix(string(raw), "\n"), "\n")
	return lines
}

func TestQueueLogFlushAndReset(t *testing.T) {
	dir := t.TempDir()
	log, err := openQueueLog(dir, 0, testLogger())
	if err != nil {
		t.Fatal(err)
	}
	first, _ := encodeQueueEntry(domain.Message{ID: "m1", Platform: "bilibili", Kind: domain.KindMessage, Time: time.Now()})
	second, _ := encodeQueueEntry(domain.Message{ID: "m2", Platform: "bilibili", Kind: domain.KindMessage, Time: time.Now()})
	log.append(first)
	log.append(second)
	if rewrite, err := log.flush(); err != nil || rewrite {
		t.Fatalf("flush = %v, %v", rewrite, err)
	}
	lines := readQueueLog(t, dir)
	if len(lines) != 3 || lines[0] != strings.TrimSuffix(queueLogHeader, "\n") {
		t.Fatalf("unexpected log content after flush: %q", lines)
	}
	if err := log.reset([][]byte{second}); err != nil {
		t.Fatal(err)
	}
	lines = readQueueLog(t, dir)
	if len(lines) != 2 || lines[1] != strings.TrimSuffix(string(second), "\n") {
		t.Fatalf("reset should keep only the given lines: %q", lines)
	}
	if err := log.close(); err != nil {
		t.Fatal(err)
	}
}

func TestQueueLogSkipsBufferWhileRewritePending(t *testing.T) {
	dir := t.TempDir()
	log, err := openQueueLog(dir, 0, testLogger())
	if err != nil {
		t.Fatal(err)
	}
	entry, _ := encodeQueueEntry(domain.Message{ID: "m1", Platform: "bilibili", Kind: domain.KindMessage, Time: time.Now()})
	log.append(entry)
	log.requestRewrite()
	rewrite, err := log.flush()
	if err != nil || !rewrite {
		t.Fatalf("a pending rewrite should be reported before writing: %v, %v", rewrite, err)
	}
	if lines := readQueueLog(t, dir); len(lines) != 1 {
		t.Fatalf("buffered entries must wait for the rewrite, got %q", lines)
	}
	if err := log.reset([][]byte{entry}); err != nil {
		t.Fatal(err)
	}
	if lines := readQueueLog(t, dir); len(lines) != 2 {
		t.Fatalf("the rewrite should include the buffered entry, got %q", lines)
	}
	if err := log.close(); err != nil {
		t.Fatal(err)
	}
}

func TestQueueLogCompactionDecision(t *testing.T) {
	dir := t.TempDir()
	log, err := openQueueLog(dir, 0, testLogger())
	if err != nil {
		t.Fatal(err)
	}
	defer log.close()
	log.mu.Lock()
	log.size = queueCompactMinBytes + 1
	log.mu.Unlock()
	if log.shouldCompact(queueCompactMinBytes) {
		t.Fatal("a log only slightly larger than the queue should be kept")
	}
	if !log.shouldCompact(queueCompactMinBytes / queueCompactFactor) {
		t.Fatal("a log far larger than the queue should be rewritten")
	}
}
