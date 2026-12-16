package pipeline

import (
	"encoding/json"
	"errors"
	"log/slog"
	"time"

	"github.com/ohmykreee/live-rechat/internal/domain"
	"github.com/ohmykreee/live-rechat/internal/queuefile"
)

func openQueueLog(dir string, fsync time.Duration, logger *slog.Logger) (*queuefile.Log, error) {
	return queuefile.Open(queuefile.Options{
		Dir:          dir,
		Name:         queuefile.MiddlewareName,
		Kind:         queuefile.KindMiddleware,
		Fsync:        fsync,
		Logger:       logger,
		AcceptLegacy: true,
	})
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

func decodeQueueEntry(raw []byte) (domain.Message, bool) {
	message := domain.Message{}
	if err := json.Unmarshal(raw, &message); err != nil || !queueMessageValid(message) {
		return domain.Message{}, false
	}
	return message, true
}

func validQueueLine(raw []byte) bool {
	_, ok := decodeQueueEntry(raw)
	return ok
}

func queueMessageValid(message domain.Message) bool {
	return message.ID != "" && message.Platform != "" && message.Kind.Valid() && !message.Time.IsZero()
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
	lines, reason, err := log.Load(e.queueLimit(), validQueueLine)
	if err != nil {
		_ = log.Close()
		return 0, err
	}
	entries := make([]queueEntry, 0, len(lines))
	retainedLines := make([][]byte, 0, len(lines))
	retainedBytes := 0
	var maxSeq uint64
	for _, line := range lines {
		message, ok := decodeQueueEntry(line)
		if !ok {
			continue
		}
		if message.Seq > maxSeq {
			maxSeq = message.Seq
		}
		entries = append(entries, queueEntry{message: message, line: line})
		retainedLines = append(retainedLines, line)
		retainedBytes += len(line)
	}
	// Rewrite once so the file matches the retention limit and a torn tail or an
	// unknown layout never reaches the next start. A failure is already logged;
	// matching continues with the memory queue.
	_ = log.Reset(retainedLines)
	e.historyMu.Lock()
	e.queue = entries
	e.queueBytes = retainedBytes
	e.queueLog = log
	e.historyMu.Unlock()
	// Continue the sequence after the restored records so new message IDs do
	// not collide with restored ones when a restart sees the same timestamp.
	if current := e.seq.Load(); maxSeq > current {
		e.seq.Store(maxSeq)
	}
	if reason != "" {
		e.logger.Warn("queue log was reset", "path", log.Path(), "reason", reason, "entries", len(entries))
	}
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
	ticker := time.NewTicker(queuefile.FlushInterval)
	defer ticker.Stop()
	for {
		select {
		case <-e.ctx.Done():
			return
		case <-ticker.C:
		}
		rewrite, err := log.Flush()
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
		if log.ShouldCompact(retainedBytes) {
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
	// old file while the new one is written. Reset logs its own failures; a
	// pending rewrite is retried by the loop.
	_ = log.Reset(lines)
	e.historyMu.Unlock()
}

// ClearQueue drops every matched message from the in-memory queue and from the
// disk queue, then tells consumers to clear their own queues. It returns the
// number of removed middle-layer messages.
func (e *Engine) ClearQueue() int {
	// Serialize with in-flight event dispatch: once this returns, no callback
	// from an event that started before the clear can still reach consumers.
	e.dispatchMu.Lock()
	defer e.dispatchMu.Unlock()
	e.historyMu.Lock()
	cleared := len(e.queue)
	clear(e.queue)
	e.queue = e.queue[:0]
	e.queueBytes = 0
	hasLog := e.queueLog != nil
	if e.queueLog != nil {
		// Drop buffered entries first so a rewrite failure cannot resurrect them
		// on the next flush.
		e.queueLog.Truncate()
	}
	e.historyMu.Unlock()
	if hasLog {
		// Rewrite right away: shutting down before the next flush must not bring
		// the cleared entries back on the following start.
		e.compactQueue()
	}
	e.clearConsumerQueues()
	return cleared
}

func (e *Engine) clearConsumerQueues() {
	for _, sink := range e.sinksSnapshot() {
		clearer, ok := sink.(QueueClearer)
		if !ok {
			continue
		}
		safeQueueCall("queue clear", clearer.QueueCleared)
	}
}

// safeQueueCall keeps a misbehaving consumer from blocking the middle layer.
func safeQueueCall(action string, call func()) {
	defer func() {
		if recovered := recover(); recovered != nil {
			slog.Error("consumer panic: "+action, "error", recovered)
		}
	}()
	call()
}
