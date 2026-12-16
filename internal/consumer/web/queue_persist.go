package web

import (
	"encoding/json"
	"errors"
	"time"

	"github.com/ohmykreee/live-rechat/internal/domain"
	"github.com/ohmykreee/live-rechat/internal/queuefile"
)

// MessageLookup resolves one persisted history reference to the restored
// message it points to. The middle layer owns the message bodies; the web
// consumer only persists references to them.
type MessageLookup func(id string) (domain.Message, bool)

func encodeHistoryReference(id string) ([]byte, error) {
	raw, err := json.Marshal(id)
	if err != nil {
		return nil, err
	}
	line := make([]byte, 0, len(raw)+1)
	line = append(line, raw...)
	return append(line, '\n'), nil
}

func decodeHistoryReference(raw []byte) (string, bool) {
	id := ""
	if err := json.Unmarshal(raw, &id); err != nil || id == "" {
		return "", false
	}
	return id, true
}

func validHistoryReference(raw []byte) bool {
	_, ok := decodeHistoryReference(raw)
	return ok
}

func encodeHighlightEntry(message domain.Message) ([]byte, error) {
	raw, err := json.Marshal(message)
	if err != nil {
		return nil, err
	}
	line := make([]byte, 0, len(raw)+1)
	line = append(line, raw...)
	return append(line, '\n'), nil
}

func decodeHighlightEntry(raw []byte) (domain.Message, bool) {
	message := domain.Message{}
	if err := json.Unmarshal(raw, &message); err != nil {
		return domain.Message{}, false
	}
	if message.ID == "" || message.Platform == "" || !message.Kind.Valid() || message.Time.IsZero() {
		return domain.Message{}, false
	}
	return message, true
}

func validHighlightLine(raw []byte) bool {
	_, ok := decodeHighlightEntry(raw)
	return ok
}

// EnableQueuePersistence restores the visible history and highlight history
// from their own logs and starts writing updates to dir. It must be called
// before messages are consumed. Visible history stores only message references
// because full message bodies stay in the middle-layer queue file; highlight
// history stores full messages because a busy visible history may have already
// dropped them before a restart.
func (c *Consumer) EnableQueuePersistence(dir string, fsync time.Duration, lookup MessageLookup) (int, error) {
	c.mu.Lock()
	if c.historyLog != nil || c.highlightLog != nil {
		c.mu.Unlock()
		return 0, errors.New("web queue persistence is already enabled")
	}
	c.mu.Unlock()
	if lookup == nil {
		return 0, errors.New("web queue persistence requires a message lookup")
	}
	historyLog, err := queuefile.Open(queuefile.Options{
		Dir:    dir,
		Name:   queuefile.WebName,
		Kind:   queuefile.KindWeb,
		Fsync:  fsync,
		Logger: c.logger,
	})
	if err != nil {
		return 0, err
	}
	lines, reason, err := historyLog.Load(0, validHistoryReference)
	if err != nil {
		_ = historyLog.Close()
		return 0, err
	}
	highlightLog, err := queuefile.Open(queuefile.Options{
		Dir:    dir,
		Name:   queuefile.WebHighlightsName,
		Kind:   queuefile.KindWebHighlights,
		Fsync:  fsync,
		Logger: c.logger,
	})
	if err != nil {
		_ = historyLog.Close()
		return 0, err
	}
	highlightLines, highlightReason, err := highlightLog.Load(0, validHighlightLine)
	if err != nil {
		_ = historyLog.Close()
		_ = highlightLog.Close()
		return 0, err
	}

	c.mu.Lock()
	if c.historyLog != nil || c.highlightLog != nil {
		c.mu.Unlock()
		_ = historyLog.Close()
		_ = highlightLog.Close()
		return 0, errors.New("web queue persistence is already enabled")
	}
	type restoredEntry struct {
		message domain.Message
		line    []byte
	}
	restored := make([]restoredEntry, 0, len(lines))
	for _, line := range lines {
		id, ok := decodeHistoryReference(line)
		if !ok {
			continue
		}
		message, found := lookup(id)
		if !found || !filterAllows(c.cfg.Filters, message.Platform, message.Kind) {
			continue
		}
		restored = append(restored, restoredEntry{message: message, line: line})
	}
	if c.cfg.MaxMessages > 0 && len(restored) > c.cfg.MaxMessages {
		restored = restored[len(restored)-c.cfg.MaxMessages:]
	}
	messages := make([]domain.Message, len(restored))
	keptLines := make([][]byte, len(restored))
	retainedBytes := 0
	for i, entry := range restored {
		messages[i] = entry.message
		keptLines[i] = entry.line
		retainedBytes += len(entry.line)
	}
	restoredHighlights := make([]restoredEntry, 0, len(highlightLines))
	for _, line := range highlightLines {
		message, ok := decodeHighlightEntry(line)
		if !ok {
			continue
		}
		restoredHighlights = append(restoredHighlights, restoredEntry{message: message, line: line})
	}
	if c.cfg.Highlight.History > 0 && len(restoredHighlights) > c.cfg.Highlight.History {
		restoredHighlights = restoredHighlights[len(restoredHighlights)-c.cfg.Highlight.History:]
	}
	highlights := make([]domain.Message, len(restoredHighlights))
	keptHighlightLines := make([][]byte, len(restoredHighlights))
	highlightBytes := 0
	for i, entry := range restoredHighlights {
		highlights[i] = entry.message
		keptHighlightLines[i] = entry.line
		highlightBytes += len(entry.line)
	}
	c.history = messages
	c.historyLines = keptLines
	c.historyBytes = retainedBytes
	c.historyLog = historyLog
	c.highlights = highlights
	c.highlightLines = keptHighlightLines
	c.highlightBytes = highlightBytes
	c.highlightLog = highlightLog
	_ = historyLog.Reset(keptLines)
	_ = highlightLog.Reset(keptHighlightLines)
	c.mu.Unlock()
	if reason != "" {
		c.logger.Warn("web queue log was reset", "path", historyLog.Path(), "reason", reason, "entries", len(messages))
	}
	if highlightReason != "" {
		c.logger.Warn("web highlight queue log was reset", "path", highlightLog.Path(), "reason", highlightReason, "entries", len(highlights))
	}
	c.wg.Add(2)
	go c.historyPersistLoop(historyLog)
	go c.highlightPersistLoop(highlightLog)
	return len(messages), nil
}

func (c *Consumer) historyPersistLoop(log *queuefile.Log) {
	defer c.wg.Done()
	ticker := time.NewTicker(queuefile.FlushInterval)
	defer ticker.Stop()
	for {
		select {
		case <-c.stop:
			return
		case <-ticker.C:
		}
		rewrite, err := log.Flush()
		if err != nil {
			continue
		}
		if rewrite {
			c.compactHistory()
			continue
		}
		c.mu.RLock()
		retainedBytes := c.historyBytes
		c.mu.RUnlock()
		if log.ShouldCompact(retainedBytes) {
			c.compactHistory()
		}
	}
}

func (c *Consumer) compactHistory() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.compactHistoryLocked()
}

// compactHistoryLocked rewrites the visible-history log from the retained
// entries. The caller must hold c.mu.
func (c *Consumer) compactHistoryLocked() {
	log := c.historyLog
	if log == nil {
		return
	}
	lines := make([][]byte, 0, len(c.historyLines))
	retainedBytes := 0
	for _, line := range c.historyLines {
		if len(line) == 0 {
			continue
		}
		lines = append(lines, line)
		retainedBytes += len(line)
	}
	_ = log.Reset(lines)
	c.historyBytes = retainedBytes
}

func (c *Consumer) appendHistoryLocked(message domain.Message) {
	if c.historyLog == nil {
		c.history = trimMessages(append(c.history, message), c.cfg.MaxMessages)
		return
	}
	line, err := encodeHistoryReference(message.ID)
	if err != nil {
		c.logger.Warn("web queue entry encode failed", "id", message.ID, "error", err)
		line = nil
	}
	c.history = append(c.history, message)
	c.historyLines = append(c.historyLines, line)
	if len(line) > 0 {
		c.historyBytes += len(line)
		c.historyLog.Append(line)
	}
	c.trimPersistedHistoryLocked(c.cfg.MaxMessages)
}

// trimPersistedHistoryLocked drops the oldest visible entries and keeps the
// parallel encoded lines aligned. It reports whether anything was removed.
func (c *Consumer) trimPersistedHistoryLocked(limit int) bool {
	if limit <= 0 || len(c.history) <= limit {
		return false
	}
	drop := len(c.history) - limit
	if c.historyLog != nil && len(c.historyLines) == len(c.history) {
		for _, line := range c.historyLines[:drop] {
			c.historyBytes -= len(line)
		}
		if c.historyBytes < 0 {
			c.historyBytes = 0
		}
		c.historyLines = append([][]byte(nil), c.historyLines[drop:]...)
	}
	c.history = append([]domain.Message(nil), c.history[drop:]...)
	return true
}

func (c *Consumer) clearHistoryLocked() {
	c.history = []domain.Message{}
	c.historyLines = nil
	c.historyBytes = 0
	if c.historyLog != nil {
		c.historyLog.Truncate()
		_ = c.historyLog.Reset(nil)
	}
}

func (c *Consumer) highlightPersistLoop(log *queuefile.Log) {
	defer c.wg.Done()
	ticker := time.NewTicker(queuefile.FlushInterval)
	defer ticker.Stop()
	for {
		select {
		case <-c.stop:
			return
		case <-ticker.C:
		}
		rewrite, err := log.Flush()
		if err != nil {
			continue
		}
		if rewrite {
			c.compactHighlights()
			continue
		}
		c.mu.RLock()
		retainedBytes := c.highlightBytes
		c.mu.RUnlock()
		if log.ShouldCompact(retainedBytes) {
			c.compactHighlights()
		}
	}
}

func (c *Consumer) compactHighlights() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.compactHighlightsLocked()
}

// compactHighlightsLocked rewrites the highlight log from the retained
// entries. The caller must hold c.mu.
func (c *Consumer) compactHighlightsLocked() {
	log := c.highlightLog
	if log == nil {
		return
	}
	lines := make([][]byte, 0, len(c.highlightLines))
	retainedBytes := 0
	for _, line := range c.highlightLines {
		if len(line) == 0 {
			continue
		}
		lines = append(lines, line)
		retainedBytes += len(line)
	}
	_ = log.Reset(lines)
	c.highlightBytes = retainedBytes
}

func (c *Consumer) appendHighlightLocked(message domain.Message) {
	if c.highlightLog == nil {
		c.highlights = trimMessages(append(c.highlights, message), c.cfg.Highlight.History)
		return
	}
	line, err := encodeHighlightEntry(message)
	if err != nil {
		c.logger.Warn("web highlight queue entry encode failed", "id", message.ID, "error", err)
		line = nil
	}
	c.highlights = append(c.highlights, message)
	c.highlightLines = append(c.highlightLines, line)
	if len(line) > 0 {
		c.highlightBytes += len(line)
		c.highlightLog.Append(line)
	}
	c.trimPersistedHighlightsLocked(c.cfg.Highlight.History)
}

func (c *Consumer) trimPersistedHighlightsLocked(limit int) bool {
	if limit <= 0 || len(c.highlights) <= limit {
		return false
	}
	drop := len(c.highlights) - limit
	if c.highlightLog != nil && len(c.highlightLines) == len(c.highlights) {
		for _, line := range c.highlightLines[:drop] {
			c.highlightBytes -= len(line)
		}
		if c.highlightBytes < 0 {
			c.highlightBytes = 0
		}
		c.highlightLines = append([][]byte(nil), c.highlightLines[drop:]...)
	}
	c.highlights = append([]domain.Message(nil), c.highlights[drop:]...)
	return true
}

func (c *Consumer) clearHighlightsLocked() {
	c.highlights = []domain.Message{}
	c.highlightLines = nil
	c.highlightBytes = 0
	if c.highlightLog != nil {
		c.highlightLog.Truncate()
		_ = c.highlightLog.Reset(nil)
	}
}
