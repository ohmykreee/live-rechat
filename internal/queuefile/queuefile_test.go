package queuefile

import (
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func testLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func readQueueFile(t *testing.T, path string) []string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(strings.TrimSuffix(string(raw), "\n"), "\n")
}

func TestLogFlushLoadAndReset(t *testing.T) {
	dir := t.TempDir()
	log, err := Open(Options{Dir: dir, Name: "test.aof", Kind: "web", Logger: testLogger()})
	if err != nil {
		t.Fatal(err)
	}
	defer log.Close()
	log.Append([]byte("first\n"))
	log.Append([]byte("second\n"))
	if rewrite, err := log.Flush(); err != nil || rewrite {
		t.Fatalf("flush = %v, %v", rewrite, err)
	}
	lines := readQueueFile(t, log.Path())
	if len(lines) != 3 || lines[0] != strings.TrimSuffix(Header("web"), "\n") {
		t.Fatalf("unexpected log content after flush: %q", lines)
	}
	loaded, reason, err := log.Load(0, nil)
	if err != nil || reason != "" || len(loaded) != 2 || string(loaded[0]) != "first\n" {
		t.Fatalf("load = %q, %q, %v", loaded, reason, err)
	}
	if err := log.Reset([][]byte{[]byte("second\n")}); err != nil {
		t.Fatal(err)
	}
	lines = readQueueFile(t, log.Path())
	if len(lines) != 2 || lines[1] != "second" {
		t.Fatalf("reset should keep only the given records: %q", lines)
	}
}

func TestLogSkipsBufferWhileRewritePending(t *testing.T) {
	dir := t.TempDir()
	log, err := Open(Options{Dir: dir, Name: "test.aof", Kind: "web", Logger: testLogger()})
	if err != nil {
		t.Fatal(err)
	}
	log.Append([]byte("first\n"))
	log.RequestRewrite()
	rewrite, err := log.Flush()
	if err != nil || !rewrite {
		t.Fatalf("a pending rewrite should be reported before writing: %v, %v", rewrite, err)
	}
	if lines := readQueueFile(t, log.Path()); len(lines) != 1 {
		t.Fatalf("buffered records must wait for the rewrite, got %q", lines)
	}
	if err := log.Reset([][]byte{[]byte("first\n")}); err != nil {
		t.Fatal(err)
	}
	if lines := readQueueFile(t, log.Path()); len(lines) != 2 {
		t.Fatalf("the rewrite should include the buffered record, got %q", lines)
	}
	if err := log.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestTruncateRetriesAfterFailedRewrite(t *testing.T) {
	log, err := Open(Options{Dir: t.TempDir(), Name: WebName, Kind: KindWeb, Logger: testLogger()})
	if err != nil {
		t.Fatal(err)
	}
	defer log.Close()
	log.Append([]byte("on disk\n"))
	if _, err := log.Flush(); err != nil {
		t.Fatal(err)
	}
	log.Append([]byte("buffered\n"))
	log.Truncate()

	// Block creation of the replacement file without relying on permissions.
	tmp := log.Path() + ".tmp"
	if err := os.Mkdir(tmp, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := log.Reset(nil); err == nil {
		t.Fatal("rewrite succeeded with a directory in place of the temporary file")
	}
	log.Append([]byte("during failure\n"))
	if rewrite, err := log.Flush(); err != nil || !rewrite {
		t.Fatalf("clear was not scheduled for retry: rewrite=%v err=%v", rewrite, err)
	}
	header := strings.TrimSuffix(Header(KindWeb), "\n")
	if got := readQueueFile(t, log.Path()); !slices.Equal(got, []string{header, "on disk"}) {
		t.Fatalf("failed rewrite changed the previous log: %q", got)
	}
	if err := os.Remove(tmp); err != nil {
		t.Fatal(err)
	}
	if err := log.Reset([][]byte{[]byte("during failure\n")}); err != nil {
		t.Fatal(err)
	}
	log.Append([]byte("after recovery\n"))
	if err := log.Close(); err != nil {
		t.Fatal(err)
	}
	if got := readQueueFile(t, log.Path()); !slices.Equal(got, []string{header, "during failure", "after recovery"}) {
		t.Fatalf("expected only post-clear records, once and in order: %q", got)
	}
}

func TestLogCompactionDecision(t *testing.T) {
	dir := t.TempDir()
	log, err := Open(Options{Dir: dir, Name: "test.aof", Kind: "web", Logger: testLogger()})
	if err != nil {
		t.Fatal(err)
	}
	defer log.Close()
	log.mu.Lock()
	log.size = CompactMinBytes + 1
	log.mu.Unlock()
	if log.ShouldCompact(CompactMinBytes) {
		t.Fatal("a log only slightly larger than the queue should be kept")
	}
	if !log.ShouldCompact(CompactMinBytes / CompactFactor) {
		t.Fatal("a log far larger than the queue should be rewritten")
	}
}

func TestLogRejectsAnotherQueueKind(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "other.aof")
	foreign := Header(KindWeb) + "record\n"
	if err := os.WriteFile(path, []byte(foreign), 0o600); err != nil {
		t.Fatal(err)
	}
	log, err := Open(Options{Dir: dir, Name: "other.aof", Kind: KindMiddleware, Logger: testLogger()})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := log.Load(0, nil); err == nil || !strings.Contains(err.Error(), KindWeb) {
		t.Fatalf("a log for another queue kind should return an error, got %v", err)
	}
	if err := log.Close(); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != foreign {
		t.Fatalf("a foreign log must be left untouched, got %q", raw)
	}
}

func TestLogAcceptsLegacyMiddlewareHeaderOnly(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "queue.aof")
	legacy := "# live-rechat queue v1\nrecord\n"
	if err := os.WriteFile(path, []byte(legacy), 0o600); err != nil {
		t.Fatal(err)
	}
	log, err := Open(Options{Dir: dir, Name: "queue.aof", Kind: KindMiddleware, AcceptLegacy: true, Logger: testLogger()})
	if err != nil {
		t.Fatal(err)
	}
	lines, reason, err := log.Load(0, nil)
	if err != nil || reason != "" || len(lines) != 1 || string(lines[0]) != "record\n" {
		t.Fatalf("legacy load = %q, %q, %v", lines, reason, err)
	}
	if err := log.Close(); err != nil {
		t.Fatal(err)
	}

	web, err := Open(Options{Dir: dir, Name: "queue.aof", Kind: KindWeb, Logger: testLogger()})
	if err != nil {
		t.Fatal(err)
	}
	defer web.Close()
	if _, _, err := web.Load(0, nil); err == nil {
		t.Fatal("a legacy header must only be accepted by the middleware queue")
	}
}
