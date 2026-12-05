// Package logging owns the runtime log level and optional file output.
package logging

import (
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	OutputStdout = "stdout"
	OutputFile   = "file"
)

var Level = new(slog.LevelVar)

// ParseLevel converts the configured level name to a slog level. Unknown names
// fall back to info so a hand-edited config never silences the application.
func ParseLevel(level string) slog.Level {
	switch strings.ToLower(strings.TrimSpace(level)) {
	case "debug":
		return slog.LevelDebug
	case "warn", "warning":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}

func Configure(level string) {
	Level.Set(ParseLevel(level))
}

// Options selects console-only logging or one text file per process using a
// folder. File mode also mirrors records to stdout.
type Options struct {
	Output   string
	Dir      string
	ExeDir   string
	MaxBytes int64
}

type nopCloser struct{}

func (nopCloser) Close() error { return nil }

// New builds the process logger. On file setup failure it falls back to
// stdout and returns the setup error so the caller can report it.
func New(opts Options) (*slog.Logger, io.Closer, string, error) {
	if strings.EqualFold(strings.TrimSpace(opts.Output), OutputStdout) {
		return stdoutLogger(), nopCloser{}, "", nil
	}

	dir := strings.TrimSpace(opts.Dir)
	if dir == "" {
		dir = filepath.Join(opts.ExeDir, "logs")
	}
	if !filepath.IsAbs(dir) {
		dir = filepath.Join(opts.ExeDir, dir)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return stdoutLogger(), nopCloser{}, "", fmt.Errorf("create log directory: %w", err)
	}
	if opts.MaxBytes > 0 {
		pruneLogs(dir, opts.MaxBytes, "")
	}
	path, err := nextLogPath(dir, time.Now())
	if err != nil {
		return stdoutLogger(), nopCloser{}, "", fmt.Errorf("create log file: %w", err)
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return stdoutLogger(), nopCloser{}, "", fmt.Errorf("open log file: %w", err)
	}
	writer := &limitedWriter{file: file, dir: dir, maxBytes: opts.MaxBytes, current: path}
	logger := slog.New(slog.NewTextHandler(io.MultiWriter(os.Stdout, writer), textHandlerOptions()))
	return logger, writer, path, nil
}

func stdoutLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(os.Stdout, textHandlerOptions()))
}

func textHandlerOptions() *slog.HandlerOptions {
	return &slog.HandlerOptions{
		Level: Level,
		ReplaceAttr: func(_ []string, attr slog.Attr) slog.Attr {
			if attr.Key == slog.TimeKey {
				return slog.String(slog.TimeKey, time.Now().Format("15:04:05"))
			}
			return attr
		},
	}
}

type limitedWriter struct {
	mu        sync.Mutex
	file      *os.File
	dir       string
	maxBytes  int64
	current   string
	lastPrune time.Time
}

func (w *limitedWriter) Write(p []byte) (int, error) {
	n, err := w.file.Write(p)
	if err != nil {
		return n, err
	}
	w.mu.Lock()
	if w.maxBytes > 0 && time.Since(w.lastPrune) > 5*time.Second {
		pruneLogs(w.dir, w.maxBytes, w.current)
		w.lastPrune = time.Now()
	}
	w.mu.Unlock()
	return n, nil
}

func (w *limitedWriter) Close() error {
	w.mu.Lock()
	if w.maxBytes > 0 {
		pruneLogs(w.dir, w.maxBytes, w.current)
	}
	w.mu.Unlock()
	return w.file.Close()
}

func nextLogPath(dir string, now time.Time) (string, error) {
	base := "live-rechat-" + now.Format("20060102-150405")
	for i := 0; i < 1000; i++ {
		name := base + ".log"
		if i > 0 {
			name = fmt.Sprintf("%s-%d.log", base, i+1)
		}
		path := filepath.Join(dir, name)
		_, err := os.Stat(path)
		if errors.Is(err, os.ErrNotExist) {
			return path, nil
		}
		if err != nil {
			return "", err
		}
	}
	return "", errors.New("generate unique log file name")
}

type logFile struct {
	path    string
	size    int64
	modTime time.Time
}

// pruneLogs removes the oldest .log files until the folder fits maxBytes.
// The current file is never removed.
func pruneLogs(dir string, maxBytes int64, keep string) {
	if maxBytes <= 0 {
		return
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	files := make([]logFile, 0, len(entries))
	var total int64
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(strings.ToLower(entry.Name()), ".log") {
			continue
		}
		path := filepath.Join(dir, entry.Name())
		info, err := entry.Info()
		if err != nil {
			continue
		}
		files = append(files, logFile{path: path, size: info.Size(), modTime: info.ModTime()})
		total += info.Size()
	}
	sort.Slice(files, func(i, j int) bool {
		return files[i].modTime.Before(files[j].modTime)
	})
	for _, file := range files {
		if total <= maxBytes {
			return
		}
		if file.path == keep {
			continue
		}
		if err := os.Remove(file.path); err == nil {
			total -= file.size
		}
	}
}
