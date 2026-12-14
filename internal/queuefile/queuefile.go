// Package queuefile implements the append-only files behind persistent queues.
package queuefile

import (
	"bufio"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	// File names share one persist folder. Each file carries the queue kind in
	// its header, so a file copied to another queue's path is not loaded as that
	// queue.
	MiddlewareName    = "queue.aof"
	WebName           = "web.aof"
	WebHighlightsName = "web-highlights.aof"
	WebhookName       = "webhook.aof"

	KindMiddleware    = "middleware"
	KindWeb           = "web"
	KindWebHighlights = "web-highlights"
	KindWebhook       = "webhook"

	headerPrefix = "# live-rechat queue v2 "
	legacyHeader = "# live-rechat queue v1"

	// FlushInterval bounds how long queued records wait in memory before they
	// reach the file.
	FlushInterval = 100 * time.Millisecond
	// CompactMinBytes keeps small logs untouched: rewriting a fresh log on every
	// flush would cost more than it saves.
	CompactMinBytes = 4 << 20
	// CompactFactor rewrites the log once it has grown this many times larger
	// than the queue it represents.
	CompactFactor = 4
	// EntryMaxBytes is the longest record accepted while loading.
	EntryMaxBytes = 1 << 20
	// BufferMaxBytes caps unflushed bytes when the disk stops accepting writes;
	// beyond it the buffer is dropped in favor of a rewrite.
	BufferMaxBytes = 4 << 20
)

// Header returns the first line written to a queue file of the given kind.
func Header(kind string) string {
	return headerPrefix + kind + "\n"
}

// Options configures one queue file.
type Options struct {
	Dir          string
	Name         string
	Kind         string
	Fsync        time.Duration
	Logger       *slog.Logger
	AcceptLegacy bool
}

// Log is one append-only queue file. It follows the shape of a Redis
// append-only file: records are appended in order, a background flush batches
// the writes, fsync runs on an interval, and the file is rewritten when it
// grows far beyond the queue it represents.
type Log struct {
	mu           sync.Mutex
	path         string
	kind         string
	header       string
	acceptLegacy bool
	file         *os.File
	buffer       []byte
	size         int64
	unsynced     bool
	lastSync     time.Time
	fsync        time.Duration
	rewrite      bool
	clear        bool
	closed       bool
	failure      string
	logger       *slog.Logger
}

// Open creates or opens one queue file. Existing files are not read until Load.
func Open(options Options) (*Log, error) {
	if options.Name == "" || options.Kind == "" {
		return nil, errors.New("queue log requires a name and kind")
	}
	if options.Logger == nil {
		options.Logger = slog.Default()
	}
	if err := os.MkdirAll(options.Dir, 0o755); err != nil {
		return nil, fmt.Errorf("cannot create queue folder: %w", err)
	}
	if options.Fsync < 0 {
		options.Fsync = 0
	}
	log := &Log{
		path:         filepath.Join(options.Dir, options.Name),
		kind:         options.Kind,
		header:       Header(options.Kind),
		acceptLegacy: options.AcceptLegacy,
		fsync:        options.Fsync,
		lastSync:     time.Now(),
		logger:       options.Logger,
	}
	if err := log.reopenLocked(); err != nil {
		return nil, err
	}
	info, err := log.file.Stat()
	if err != nil {
		_ = log.file.Close()
		return nil, fmt.Errorf("cannot read queue log: %w", err)
	}
	log.size = info.Size()
	return log, nil
}

// Path returns the absolute or relative path used by this log.
func (l *Log) Path() string {
	return l.path
}

// Load reads the newest records, at most limit. A torn tail or an invalid
// record stops the read: everything before it is kept, because a crash during a
// write can only damage the last record. The returned reason is non-empty when
// the file had to be replaced, so the caller can log it. A recognized header
// for another queue kind returns an error and leaves the file untouched.
func (l *Log) Load(limit int, valid func([]byte) bool) ([][]byte, string, error) {
	file, err := os.Open(l.path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, "", nil
	}
	if err != nil {
		return nil, "", fmt.Errorf("cannot open queue log: %w", err)
	}
	defer file.Close()
	if l.size == 0 {
		return nil, "", nil
	}
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 64<<10), EntryMaxBytes)
	lines := make([][]byte, 0, limit)
	headerSeen := false
	for scanner.Scan() {
		raw := scanner.Bytes()
		if !headerSeen {
			headerSeen = true
			text := string(raw)
			if text == strings.TrimSuffix(l.header, "\n") {
				continue
			}
			if text == legacyHeader {
				if l.acceptLegacy {
					continue
				}
				return nil, "", fmt.Errorf("legacy queue log belongs to %s, want %s", KindMiddleware, l.kind)
			}
			if rest, ok := strings.CutPrefix(text, headerPrefix); ok && rest != "" {
				return nil, "", fmt.Errorf("queue log belongs to %s, want %s", rest, l.kind)
			}
			return nil, "unknown format", nil
		}
		if len(raw) == 0 {
			return trimLines(lines, limit), "damaged record", nil
		}
		if valid != nil && !valid(raw) {
			return trimLines(lines, limit), "damaged record", nil
		}
		line := make([]byte, 0, len(raw)+1)
		line = append(append(line, raw...), '\n')
		lines = append(lines, line)
	}
	if err := scanner.Err(); err != nil {
		if errors.Is(err, bufio.ErrTooLong) {
			return trimLines(lines, limit), "oversized record", nil
		}
		return nil, "", fmt.Errorf("cannot read queue log: %w", err)
	}
	if !headerSeen {
		return nil, "unknown format", nil
	}
	return trimLines(lines, limit), "", nil
}

func trimLines(lines [][]byte, limit int) [][]byte {
	if limit > 0 && len(lines) > limit {
		return lines[len(lines)-limit:]
	}
	return lines
}

// Append buffers one encoded record. A flush writes the whole buffer with a
// single write call.
func (l *Log) Append(line []byte) {
	if len(line) == 0 {
		return
	}
	l.mu.Lock()
	if !l.closed {
		l.buffer = append(l.buffer, line...)
	}
	l.mu.Unlock()
}

// RequestRewrite asks for the file to be rebuilt from the in-memory queue, for
// example after the retention limit shrank.
func (l *Log) RequestRewrite() {
	l.mu.Lock()
	if !l.closed {
		l.rewrite = true
	}
	l.mu.Unlock()
}

// Truncate drops buffered records and asks for the file to be rebuilt empty.
// Records queued after the call survive the rebuild.
func (l *Log) Truncate() {
	l.mu.Lock()
	if !l.closed {
		l.clear = true
		l.buffer = nil
	}
	l.mu.Unlock()
}

// Flush writes buffered records and applies the sync policy. The returned flag
// asks the caller to rebuild the file from the current queue.
func (l *Log) Flush() (bool, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.closed {
		return false, nil
	}
	if l.rewrite || l.clear {
		// The rewrite writes the whole queue to a new file. Appending the buffer
		// first would duplicate records after a failed rename.
		return true, nil
	}
	var failure error
	if l.file == nil {
		if err := l.reopenLocked(); err != nil {
			failure = err
		}
	}
	if l.file != nil && len(l.buffer) > 0 {
		written, err := l.file.Write(l.buffer)
		if written > 0 {
			l.size += int64(written)
			l.unsynced = true
			l.buffer = l.buffer[written:]
		}
		if err != nil {
			failure = fmt.Errorf("cannot write queue log: %w", err)
		}
	}
	if len(l.buffer) == 0 {
		l.buffer = nil
	}
	if err := l.syncLocked(false); err != nil && failure == nil {
		failure = err
	}
	rewrite := false
	if len(l.buffer) > BufferMaxBytes {
		l.buffer = nil
		rewrite = true
	}
	if failure != nil {
		l.reportLocked(failure)
	} else {
		l.failure = ""
	}
	return rewrite, failure
}

// Reset rewrites the file so it contains exactly lines, in order. The temp
// file is synced before the atomic rename, so a crash leaves either the old or
// the new complete log and never a half-written one.
func (l *Log) Reset(lines [][]byte) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.closed {
		return nil
	}
	if err := l.resetLocked(lines); err != nil {
		l.reportLocked(err)
		return err
	}
	l.failure = ""
	return nil
}

func (l *Log) resetLocked(lines [][]byte) error {
	tmp := l.path + ".tmp"
	file, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return fmt.Errorf("cannot create queue log: %w", err)
	}
	closed := false
	abort := func(failure error) error {
		if !closed {
			_ = file.Close()
		}
		_ = os.Remove(tmp)
		return failure
	}
	writer := bufio.NewWriterSize(file, 64<<10)
	size := int64(len(l.header))
	if _, err := writer.WriteString(l.header); err != nil {
		return abort(fmt.Errorf("cannot write queue log: %w", err))
	}
	for _, line := range lines {
		if len(line) == 0 {
			continue
		}
		if _, err := writer.Write(line); err != nil {
			return abort(fmt.Errorf("cannot write queue log: %w", err))
		}
		size += int64(len(line))
	}
	if err := writer.Flush(); err != nil {
		return abort(fmt.Errorf("cannot write queue log: %w", err))
	}
	if err := file.Sync(); err != nil {
		return abort(fmt.Errorf("cannot sync queue log: %w", err))
	}
	if err := file.Close(); err != nil {
		return abort(fmt.Errorf("cannot close queue log: %w", err))
	}
	closed = true
	// Windows cannot replace a file that is still open, so the append handle
	// is closed before the rename and reopened afterwards.
	if l.file != nil {
		_ = l.file.Close()
		l.file = nil
	}
	if err := os.Rename(tmp, l.path); err != nil {
		_ = l.reopenLocked()
		return fmt.Errorf("cannot replace queue log: %w", err)
	}
	if err := l.reopenLocked(); err != nil {
		return err
	}
	l.buffer = nil
	l.size = size
	l.unsynced = false
	l.lastSync = time.Now()
	l.clear = false
	l.rewrite = false
	return nil
}

// ShouldCompact reports whether the log has grown far beyond the queue it
// represents, including the empty queue case after a clear.
func (l *Log) ShouldCompact(retainedBytes int) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.closed || l.size <= CompactMinBytes {
		return false
	}
	return l.size > int64(retainedBytes)*CompactFactor
}

// Close flushes the remaining buffered records and closes the file.
func (l *Log) Close() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.closed {
		return nil
	}
	l.closed = true
	var failure error
	if l.file != nil {
		if len(l.buffer) > 0 {
			written, err := l.file.Write(l.buffer)
			if written > 0 {
				l.size += int64(written)
				l.unsynced = true
			}
			l.buffer = nil
			if err != nil {
				failure = fmt.Errorf("cannot write queue log: %w", err)
			}
		}
		if err := l.syncLocked(true); err != nil && failure == nil {
			failure = err
		}
		if err := l.file.Close(); err != nil && failure == nil {
			failure = fmt.Errorf("cannot close queue log: %w", err)
		}
		l.file = nil
	}
	return failure
}

func (l *Log) syncLocked(force bool) error {
	if l.file == nil || !l.unsynced {
		return nil
	}
	if !force {
		if l.fsync <= 0 {
			return nil
		}
		if time.Since(l.lastSync) < l.fsync {
			return nil
		}
	}
	if err := l.file.Sync(); err != nil {
		return fmt.Errorf("cannot sync queue log: %w", err)
	}
	l.unsynced = false
	l.lastSync = time.Now()
	return nil
}

func (l *Log) reopenLocked() error {
	file, err := os.OpenFile(l.path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return fmt.Errorf("cannot open queue log: %w", err)
	}
	info, err := file.Stat()
	if err != nil {
		_ = file.Close()
		return fmt.Errorf("cannot read queue log: %w", err)
	}
	if info.Size() == 0 {
		// A log without a header would be rejected on the next start.
		if _, err := file.WriteString(l.header); err != nil {
			_ = file.Close()
			return fmt.Errorf("cannot write queue log: %w", err)
		}
	}
	l.file = file
	return nil
}

func (l *Log) reportLocked(failure error) {
	message := failure.Error()
	if l.failure == message {
		return
	}
	l.failure = message
	l.logger.Warn("queue persistence write failed", "path", l.path, "error", failure)
}
