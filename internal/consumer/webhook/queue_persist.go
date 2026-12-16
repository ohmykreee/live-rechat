package webhook

import (
	"encoding/json"
	"errors"
	"time"

	"github.com/ohmykreee/live-rechat/internal/queuefile"
)

// queueRecord is one append-only webhook queue record. An add record keeps the
// rendered JSON payload (which contains the matched message) and the rule id;
// the target URL is resolved from the current configuration when restored so
// credentials in webhook addresses never enter the queue file.
type queueRecord struct {
	Op       string          `json:"op"`
	ID       uint64          `json:"id"`
	RuleID   string          `json:"rule_id,omitempty"`
	RuleName string          `json:"rule_name,omitempty"`
	Payload  json.RawMessage `json:"payload,omitempty"`
}

func encodeWebhookAddRecord(d delivery) ([]byte, error) {
	raw, err := json.Marshal(queueRecord{
		Op:       "add",
		ID:       d.id,
		RuleID:   d.ruleID,
		RuleName: d.ruleName,
		Payload:  json.RawMessage(d.payload),
	})
	if err != nil {
		return nil, err
	}
	line := make([]byte, 0, len(raw)+1)
	line = append(line, raw...)
	return append(line, '\n'), nil
}

func encodeWebhookDoneRecord(id uint64) ([]byte, error) {
	raw, err := json.Marshal(queueRecord{Op: "done", ID: id})
	if err != nil {
		return nil, err
	}
	line := make([]byte, 0, len(raw)+1)
	line = append(line, raw...)
	return append(line, '\n'), nil
}

func decodeWebhookRecord(raw []byte) (queueRecord, bool) {
	record := queueRecord{}
	if err := json.Unmarshal(raw, &record); err != nil {
		return queueRecord{}, false
	}
	switch record.Op {
	case "add":
		if record.ID == 0 || record.RuleID == "" || len(record.Payload) == 0 {
			return queueRecord{}, false
		}
	case "done":
		if record.ID == 0 {
			return queueRecord{}, false
		}
	default:
		return queueRecord{}, false
	}
	return record, true
}

func validWebhookRecord(raw []byte) bool {
	_, ok := decodeWebhookRecord(raw)
	return ok
}

// EnableQueuePersistence restores the pending webhook queue and starts writing
// new records to the webhook log in dir. It must be called before messages are
// queued. The add/done record shape avoids rewriting the file for every
// delivery; compaction rewrites only the records still pending.
func (c *Consumer) EnableQueuePersistence(dir string, fsync time.Duration) (int, error) {
	c.mu.Lock()
	if c.queueLog != nil {
		c.mu.Unlock()
		return 0, errors.New("webhook queue persistence is already enabled")
	}
	if len(c.queue) > 0 || c.inflight != nil {
		c.mu.Unlock()
		return 0, errors.New("webhook queue persistence must be enabled before messages are queued")
	}
	c.mu.Unlock()
	log, err := queuefile.Open(queuefile.Options{
		Dir:    dir,
		Name:   queuefile.WebhookName,
		Kind:   queuefile.KindWebhook,
		Fsync:  fsync,
		Logger: c.logger,
	})
	if err != nil {
		return 0, err
	}
	lines, reason, err := log.Load(0, validWebhookRecord)
	if err != nil {
		_ = log.Close()
		return 0, err
	}

	active := make(map[uint64]queueRecord)
	order := make([]uint64, 0)
	var maxID uint64
	for _, line := range lines {
		record, ok := decodeWebhookRecord(line)
		if !ok {
			continue
		}
		if record.ID > maxID {
			maxID = record.ID
		}
		switch record.Op {
		case "add":
			if _, exists := active[record.ID]; !exists {
				order = append(order, record.ID)
			}
			active[record.ID] = record
		case "done":
			delete(active, record.ID)
		}
	}

	c.mu.Lock()
	if c.queueLog != nil {
		c.mu.Unlock()
		_ = log.Close()
		return 0, errors.New("webhook queue persistence is already enabled")
	}
	rules := make(map[string]compiledRule, len(c.rules))
	for _, rule := range c.rules {
		if _, exists := rules[rule.ID]; !exists {
			rules[rule.ID] = rule
		}
	}
	restored := make([]delivery, 0, len(active))
	keptLines := make([][]byte, 0, len(active))
	retainedBytes := 0
	for _, id := range order {
		record, ok := active[id]
		if !ok {
			continue
		}
		rule, exists := rules[record.RuleID]
		if !exists || !rule.Enabled {
			c.logger.Warn("webhook queued delivery skipped", "rule", record.RuleID, "reason", "rule not found or disabled")
			continue
		}
		d := delivery{
			id:       record.ID,
			ruleID:   record.RuleID,
			ruleName: record.RuleName,
			url:      rule.url,
			payload:  append([]byte(nil), record.Payload...),
		}
		line, err := encodeWebhookAddRecord(d)
		if err != nil {
			c.logger.Warn("webhook queue record encode failed", "id", record.ID, "error", err)
			continue
		}
		d.recordBytes = len(line)
		retainedBytes += len(line)
		restored = append(restored, d)
		keptLines = append(keptLines, line)
	}
	c.queue = restored
	c.inflight = nil
	c.nextDeliveryID = maxID
	c.queueBytes = retainedBytes
	c.queueLog = log
	_ = log.Reset(keptLines)
	c.signalWakeLocked()
	c.mu.Unlock()
	if reason != "" {
		c.logger.Warn("webhook queue log was reset", "path", log.Path(), "reason", reason, "entries", len(restored))
	}
	c.wg.Add(1)
	go c.webhookPersistLoop(log)
	return len(restored), nil
}

func (c *Consumer) webhookPersistLoop(log *queuefile.Log) {
	defer c.wg.Done()
	ticker := time.NewTicker(queuefile.FlushInterval)
	defer ticker.Stop()
	for {
		select {
		case <-c.ctx.Done():
			return
		case <-ticker.C:
		}
		rewrite, err := log.Flush()
		if err != nil {
			continue
		}
		if rewrite {
			c.compactWebhookQueue()
			continue
		}
		c.mu.RLock()
		retainedBytes := c.queueBytes
		c.mu.RUnlock()
		if log.ShouldCompact(retainedBytes) {
			c.compactWebhookQueue()
		}
	}
}

func (c *Consumer) compactWebhookQueue() {
	c.mu.Lock()
	log := c.queueLog
	if log == nil {
		c.mu.Unlock()
		return
	}
	lines := make([][]byte, 0, len(c.queue)+1)
	retainedBytes := 0
	if c.inflight != nil {
		// The in-flight delivery is published read-only: re-encode a value copy
		// and never write recordBytes through the shared pointer.
		line, err := encodeWebhookAddRecord(*c.inflight)
		if err != nil {
			c.logger.Warn("webhook queue record encode failed", "id", c.inflight.id, "error", err)
		} else {
			retainedBytes += len(line)
			lines = append(lines, line)
		}
	}
	for i := range c.queue {
		line, err := encodeWebhookAddRecord(c.queue[i])
		if err != nil {
			c.logger.Warn("webhook queue record encode failed", "id", c.queue[i].id, "error", err)
			continue
		}
		// A queued entry is still owned by the consumer, so its record size can
		// be refreshed for the finishDelivery accounting.
		c.queue[i].recordBytes = len(line)
		retainedBytes += len(line)
		lines = append(lines, line)
	}
	_ = log.Reset(lines)
	c.queueBytes = retainedBytes
	c.mu.Unlock()
}
