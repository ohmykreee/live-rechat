package logging

import (
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestStdoutModeCreatesNoFile(t *testing.T) {
	dir := t.TempDir()
	logger, closer, path, err := New(Options{Output: OutputStdout, Dir: dir, ExeDir: dir})
	if err != nil {
		t.Fatal(err)
	}
	defer closer.Close()
	if path != "" {
		t.Fatalf("stdout mode returned a path: %q", path)
	}
	if logger == nil {
		t.Fatal("nil logger")
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 0 {
		t.Fatalf("stdout mode created files: %v", entries)
	}
}

func TestFileModeWritesTimestampedLog(t *testing.T) {
	dir := t.TempDir()
	logger, closer, path, err := New(Options{Output: OutputFile, Dir: dir, ExeDir: dir, MaxBytes: 1 << 20})
	if err != nil {
		t.Fatal(err)
	}
	logger.Info("hello", "value", 1)
	if err := closer.Close(); err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(path, ".log") {
		t.Fatalf("unexpected log path: %q", path)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "hello") || !strings.Contains(string(data), "value=1") {
		t.Fatalf("unexpected log content: %s", data)
	}
}

func TestPruneLogsRemovesOldest(t *testing.T) {
	dir := t.TempDir()
	old := filepath.Join(dir, "live-rechat-20200101-000000.log")
	newer := filepath.Join(dir, "live-rechat-20200102-000000.log")
	if err := os.WriteFile(old, []byte(strings.Repeat("a", 2048)), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(newer, []byte(strings.Repeat("b", 2048)), 0o644); err != nil {
		t.Fatal(err)
	}
	oldTime := time.Now().Add(-2 * time.Hour)
	newTime := time.Now().Add(-time.Hour)
	_ = os.Chtimes(old, oldTime, oldTime)
	_ = os.Chtimes(newer, newTime, newTime)
	pruneLogs(dir, 3000, "")
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Fatal("oldest log was not removed")
	}
	if _, err := os.Stat(newer); err != nil {
		t.Fatal("newer log should remain")
	}
}

func TestDefaultDirIsExeLogs(t *testing.T) {
	root := t.TempDir()
	logger, closer, path, err := New(Options{Output: OutputFile, ExeDir: root, MaxBytes: 1 << 20})
	if err != nil {
		t.Fatal(err)
	}
	defer closer.Close()
	logger.Debug("ignored at info level")
	if filepath.Dir(path) != filepath.Join(root, "logs") {
		t.Fatalf("unexpected default dir: %q", path)
	}
}

func TestConfigureLevels(t *testing.T) {
	previous := Level.Level()
	defer Level.Set(previous)
	for _, test := range []struct {
		level string
		want  slog.Level
	}{
		{"debug", slog.LevelDebug},
		{"info", slog.LevelInfo},
		{"warn", slog.LevelWarn},
		{"ERROR", slog.LevelError},
		{"verbose", slog.LevelInfo},
	} {
		Configure(test.level)
		if got := Level.Level(); got != test.want {
			t.Fatalf("Configure(%q) = %v, want %v", test.level, got, test.want)
		}
	}
}
