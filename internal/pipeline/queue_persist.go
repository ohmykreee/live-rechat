package pipeline

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/ohmykreee/live-rechat/internal/domain"
)

const (
	// queueLogName is the append-only file inside the persist folder.
	queueLogName = "queue.aof"
	// queueLogHeader identifies the file and its layout version. A file with a
	// different header is replaced instead of being parsed.
	queueLogHeader = "# live-rechat queue v1\n"

	// queueFlushInterval bounds how long a matched message waits in memory
	// before it reaches the file.
	queueFlushInterval = 100 * time.Millisecond
	// queueCompactMinBytes keeps small logs untouched: rewriting a fresh log on
	// every flush would cost more than it saves. A few megabytes are cheap on
	// disk and make a rewrite rare even on a busy stream.
	queueCompactMinBytes = 4 << 20
	// queueCompactFactor rewrites the log once it has grown this many times
	// larger than the queue it represents. One rewrite per factor bytes written
	// bounds the file size without adding noticeable write volume.
	queueCompactFactor = 4
	// queueEntryMaxBytes is the longest record accepted while loading. A longer
	// line means the file was damaged or written by another program.
	queueEntryMaxBytes = 1 << 20
	// queueBufferMaxBytes caps unflushed bytes when the disk stops accepting
	// writes; beyond it the buffer is dropped in favor of a rewrite.
	queueBufferMaxBytes = 4 << 20
)

// queueLog is the disk copy of the matched message queue. It follows the shape
// of a Redis append-only file: every matched message is appended, a background
// flush batches the writes, fsync runs on an interval, and the file is
// rewritten when it grows far beyond the queue it represents.
type queueLog struct {
	mu       sync.Mutex
	path     string
	file     *os.File
	buffer   []byte
	size     int64
	unsynced bool
	lastSync time.Time
	fsync    time.Duration
	rewrite  bool
	clear    bool
	closed   bool
	failure  string
	logger   *slog.Logger
}

func openQueueLog(dir string, fsync time.Duration, logger *slog.Logger) (*queueLog, error) {
	if logger == nil {
		logger = slog.Default()
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("cannot create queue folder: %w", err)
	}
	if fsync < 0 {
		fsync = 0
	}
	log := &queueLog{
		path:     filepath.Join(dir, queueLogName),
		fsync:    fsync,
		lastSync: time.Now(),
		logger:   logger,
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

// encodeQueueEntry returns one file record: the message as compact JSON with a
// trailing newline. Encoding happens once per message; the same bytes are used
// for appends and for rewrites.
func encodeQueueEntry(message domain.Message) ([]byte, error) {
	raw, err := json.Marshal(message)
	if err != nil {
		return nil, err
	}
	line := make([]byte, 0, len(raw)+1)
	line = append(line, raw...)
	return append(line, '\n'), nil
}

// load reads the newest entries, at most limit. A torn tail or an unreadable
// record stops the read: everything before it is kept, because a crash during
// a write can only damage the last record. The returned reason is non-empty
// when the file had to be replaced, so the caller can log it.
func (l *queueLog) load(limit int) ([]queueEntry, string, error) {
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
	scanner.Buffer(make([]byte, 64<<10), queueEntryMaxBytes)
	entries := make([]queueEntry, 0, limit)
	header := true
	for scanner.Scan() {
		raw := scanner.Bytes()
		if header {
			header = false
			if string(raw) != strings.TrimSuffix(queueLogHeader, "\n") {
				return nil, "unknown format", nil
			}
			continue
		}
		if len(raw) == 0 {
			return trimQueueEntries(entries, limit), "damaged record", nil
		}
		message := domain.Message{}
		if err := json.Unmarshal(raw, &message); err != nil || !queueMessageValid(message) {
			return trimQueueEntries(entries, limit), "damaged record", nil
		}
		line := make([]byte, 0, len(raw)+1)
		line = append(append(line, raw...), '\n')
		entries = append(entries, queueEntry{message: message, line: line})
	}
	if err := scanner.Err(); err != nil {
		if errors.Is(err, bufio.ErrTooLong) {
			return trimQueueEntries(entries, limit), "oversized record", nil
		}
		return nil, "", fmt.Errorf("cannot read queue log: %w", err)
	}
	if header {
		return nil, "unknown format", nil
	}
	return trimQueueEntries(entries, limit), "", nil
}

func trimQueueEntries(entries []queueEntry, limit int) []queueEntry {
	if limit > 0 && len(entries) > limit {
		return entries[len(entries)-limit:]
	}
	return entries
}

func queueMessageValid(message domain.Message) bool {
	return message.ID != "" && message.Platform != "" && message.Kind.Valid() && !message.Time.IsZero()
}

// append buffers one encoded entry. A flush writes the whole buffer with a
// single write call.
func (l *queueLog) append(line []byte) {
	if len(line) == 0 {
		return
	}
	l.mu.Lock()
	if !l.closed {
		l.buffer = append(l.buffer, line...)
	}
	l.mu.Unlock()
}

// requestRewrite asks for the file to be rebuilt from the in-memory queue, for
// example after the retention limit shrank.
func (l *queueLog) requestRewrite() {
	l.mu.Lock()
	if !l.closed {
		l.rewrite = true
	}
	l.mu.Unlock()
}

// truncate drops buffered entries and asks for the file to be rebuilt empty.
// Entries queued after the call survive the rebuild.
func (l *queueLog) truncate() {
	l.mu.Lock()
	if !l.closed {
		l.clear = true
		l.buffer = nil
	}
	l.mu.Unlock()
}

// flush writes buffered entries and applies the sync policy. The returned flag
// asks the caller to rebuild the file from the current queue.
func (l *queueLog) flush() (bool, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.closed {
		return false, nil
	}
	if l.rewrite || l.clear {
		// The rewrite writes the whole queue to a new file. Appending the buffer to
		// the old file first would duplicate entries after a failed rename.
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
	if len(l.buffer) > queueBufferMaxBytes {
		// The disk stopped accepting writes. Drop the pending bytes and rebuild
		// from the current queue instead of growing without bound.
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

// reset rewrites the file so it contains exactly lines, in order. The temp file
// is synced before the atomic rename, so a crash leaves either the old or the
// new complete log and never a half-written one. Failures are logged once per
// distinct error; the caller only decides whether to try again.
func (l *queueLog) reset(lines [][]byte) error {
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

func (l *queueLog) resetLocked(lines [][]byte) error {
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
	size := int64(len(queueLogHeader))
	if _, err := writer.WriteString(queueLogHeader); err != nil {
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

// shouldCompact reports whether the log has grown far beyond the queue it
// represents, including the empty queue case after a clear.
func (l *queueLog) shouldCompact(retainedBytes int) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.closed || l.size <= queueCompactMinBytes {
		return false
	}
	return l.size > int64(retainedBytes)*queueCompactFactor
}

func (l *queueLog) close() error {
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

func (l *queueLog) syncLocked(force bool) error {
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

func (l *queueLog) reopenLocked() error {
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
		if _, err := file.WriteString(queueLogHeader); err != nil {
			_ = file.Close()
			return fmt.Errorf("cannot write queue log: %w", err)
		}
	}
	l.file = file
	return nil
}

func (l *queueLog) reportLocked(failure error) {
	message := failure.Error()
	if l.failure == message {
		return
	}
	l.failure = message
	l.logger.Warn("queue persistence write failed", "path", l.path, "error", failure)
}

// EnableQueuePersistence restores the disk queue and starts writing new
// entries to dir. Call it before Start. On error matching stays in memory only.
func (e *Engine) EnableQueuePersistence(dir string, fsync time.Duration) (int, error) {
	e.startMu.Lock()
	started := e.started
	e.startMu.Unlock()
	if started {
		return 0, errors.New("queue persistence must be enabled before the engine starts")
	}
	if e.queueLog != nil {
		return 0, errors.New("queue persistence is already enabled")
	}
	log, err := openQueueLog(dir, fsync, e.logger)
	if err != nil {
		return 0, err
	}
	entries, reason, err := log.load(e.queueLimit())
	if err != nil {
		_ = log.close()
		return 0, err
	}
	lines := make([][]byte, 0, len(entries))
	retainedBytes := 0
	for _, entry := range entries {
		lines = append(lines, entry.line)
		retainedBytes += len(entry.line)
	}
	// Rewrite once so the file matches the retention limit and a torn tail or an
	// unknown layout never reaches the next start. A failure is already logged;
	// matching continues with the memory queue.
	_ = log.reset(lines)
	e.historyMu.Lock()
	e.queue = entries
	e.queueBytes = retainedBytes
	e.queueLog = log
	e.historyMu.Unlock()
	if reason != "" {
		e.logger.Warn("queue log was reset", "path", log.path, "reason", reason, "entries", len(entries))
	}
	messages := make([]domain.Message, len(entries))
	for i := range entries {
		messages[i] = entries[i].message
	}
	e.seedQueueMirrors(messages)
	return len(entries), nil
}

// persistLoop batches queue writes and rewrites the file when it has grown far
// beyond the current queue. It runs until the engine context is cancelled; the
// final flush happens in Stop.
func (e *Engine) persistLoop() {
	defer e.wg.Done()
	log := e.queueLog
	if log == nil {
		return
	}
	ticker := time.NewTicker(queueFlushInterval)
	defer ticker.Stop()
	for {
		select {
		case <-e.ctx.Done():
			return
		case <-ticker.C:
		}
		rewrite, err := log.flush()
		if err != nil {
			// The failure is already logged; the unwritten tail is retried on the
			// next tick.
			continue
		}
		if rewrite {
			e.compactQueue()
			continue
		}
		e.historyMu.RLock()
		retainedBytes := e.queueBytes
		e.historyMu.RUnlock()
		if log.shouldCompact(retainedBytes) {
			e.compactQueue()
		}
	}
}

func (e *Engine) compactQueue() {
	e.historyMu.Lock()
	log := e.queueLog
	if log == nil {
		e.historyMu.Unlock()
		return
	}
	lines := make([][]byte, 0, len(e.queue))
	for _, entry := range e.queue {
		if len(entry.line) > 0 {
			lines = append(lines, entry.line)
		}
	}
	// Holding the queue lock for the whole rewrite keeps new appends out of the
	// old file while the new one is written. reset logs its own failures; a
	// pending rewrite is retried by the loop.
	_ = log.reset(lines)
	e.historyMu.Unlock()
}

// ClearQueue drops every matched message from the in-memory queue and from the
// disk queue, empties the present list and room metrics, then tells consumers
// that mirror the queue. It returns the number of removed messages.
func (e *Engine) ClearQueue() int {
	e.historyMu.Lock()
	cleared := len(e.queue)
	clear(e.queue)
	e.queue = e.queue[:0]
	e.queueBytes = 0
	hasLog := e.queueLog != nil
	if e.queueLog != nil {
		// Drop buffered entries first so a rewrite failure cannot resurrect them
		// on the next flush.
		e.queueLog.truncate()
	}
	e.historyMu.Unlock()
	if hasLog {
		// Rewrite right away: shutting down before the next flush must not bring
		// the cleared entries back on the following start.
		e.compactQueue()
	}
	// The overlay shows the present list and the platform metrics next to the
	// messages, so a clear starts those from empty as well.
	e.presence.Clear()
	e.publishPresence()
	e.clearQueueMirrors()
	return cleared
}

func (e *Engine) clearQueueMirrors() {
	for _, mirror := range e.queueMirrors() {
		safeMirror("queue clear", mirror.QueueCleared)
	}
}

func (e *Engine) seedQueueMirrors(messages []domain.Message) {
	for _, mirror := range e.queueMirrors() {
		safeMirror("queue seed", func() { mirror.QueueSeeded(messages) })
	}
}

// safeMirror keeps a misbehaving consumer from blocking the middle layer.
func safeMirror(action string, call func()) {
	defer func() {
		if recovered := recover(); recovered != nil {
			slog.Error("consumer panic: "+action, "error", recovered)
		}
	}()
	call()
}

func (e *Engine) queueMirrors() []QueueMirror {
	e.sinksMu.RLock()
	defer e.sinksMu.RUnlock()
	mirrors := make([]QueueMirror, 0, 1)
	for _, sink := range e.sinks {
		if mirror, ok := sink.(QueueMirror); ok {
			mirrors = append(mirrors, mirror)
		}
	}
	return mirrors
}
