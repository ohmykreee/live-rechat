// Package webhook pushes matched live messages as JSON to remote HTTP
// endpoints.
package webhook

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/ohmykreee/live-rechat/internal/config"
	"github.com/ohmykreee/live-rechat/internal/domain"
	"github.com/ohmykreee/live-rechat/internal/matcher"
	"github.com/ohmykreee/live-rechat/internal/queuefile"
	"github.com/ohmykreee/live-rechat/internal/version"
)

// queueSize bounds pending deliveries so a slow or unreachable endpoint never
// blocks the middle layer. Overflow is recorded and dropped.
const queueSize = 128

type Consumer struct {
	mu             sync.RWMutex
	client         *http.Client
	rules          []compiledRule
	enabled        bool
	queue          []delivery
	wake           chan struct{}
	queueLog       *queuefile.Log
	queueBytes     int
	nextDeliveryID uint64
	status         Status
	logger         *slog.Logger
	ctx            context.Context
	cancel         context.CancelFunc
	wg             sync.WaitGroup

	// inflight is a read-only snapshot of the delivery handed to the worker. It
	// is replaced on every handoff and never mutated after publication.
	inflight *delivery
}

type compiledRule struct {
	config.WebhookRule
	url   string
	match matcher.Rule
}

type delivery struct {
	id          uint64
	ruleID      string
	ruleName    string
	url         string
	payload     []byte
	recordBytes int
}

// Status is shown in the configuration page and diagnostics.
type Status struct {
	Enabled    bool      `json:"enabled"`
	Rules      int       `json:"rules"`
	Queued     int       `json:"queued"`
	Delivered  uint64    `json:"delivered"`
	Failed     uint64    `json:"failed"`
	Dropped    uint64    `json:"dropped"`
	LastSentAt time.Time `json:"last_sent_at,omitempty"`
	LastError  string    `json:"last_error,omitempty"`
}

// payload is the JSON body sent to a webhook. Message keeps the complete
// domain.Message, including metadata and the raw platform source id.
type payload struct {
	Event   string         `json:"event"`
	SentAt  time.Time      `json:"sent_at"`
	Test    bool           `json:"test,omitempty"`
	Rule    ruleInfo       `json:"rule"`
	Message domain.Message `json:"message"`
}

type ruleInfo struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

func New(cfg config.WebhookConfig, logger *slog.Logger) *Consumer {
	if logger == nil {
		logger = slog.Default()
	}
	ctx, cancel := context.WithCancel(context.Background())
	c := &Consumer{
		logger: logger,
		wake:   make(chan struct{}, 1),
		ctx:    ctx,
		cancel: cancel,
		client: &http.Client{Timeout: timeoutDuration(cfg.TimeoutMS)},
	}
	if err := c.Apply(cfg); err != nil {
		c.logger.Warn("webhook config not applied", "error", err)
		c.mu.Lock()
		c.status.LastError = err.Error()
		c.mu.Unlock()
	}
	c.wg.Add(1)
	go c.run(ctx)
	return c
}

// Apply compiles the rules. An invalid rule keeps the previous set so the
// consumer never runs with a partially valid configuration.
func (c *Consumer) Apply(cfg config.WebhookConfig) error {
	rules, err := compileRules(cfg)
	if err != nil {
		return err
	}
	c.mu.Lock()
	c.rules = rules
	c.enabled = cfg.Enabled
	c.client = &http.Client{Timeout: timeoutDuration(cfg.TimeoutMS)}
	c.status.Enabled = cfg.Enabled
	c.status.Rules = len(rules)
	c.pruneDisabledQueuedLocked()
	if cfg.Enabled {
		c.signalWakeLocked()
	}
	c.mu.Unlock()
	return nil
}

// pruneDisabledQueuedLocked drops pending deliveries whose rule is no longer
// configured or has been disabled. Records already written to the queue log
// receive a done entry so a restart cannot deliver them again.
func (c *Consumer) pruneDisabledQueuedLocked() {
	if len(c.queue) == 0 {
		return
	}
	active := make(map[string]bool, len(c.rules))
	for _, rule := range c.rules {
		if rule.Enabled {
			active[rule.ID] = true
		}
	}
	kept := c.queue[:0]
	for _, d := range c.queue {
		if active[d.ruleID] {
			kept = append(kept, d)
			continue
		}
		if c.queueBytes >= d.recordBytes {
			c.queueBytes -= d.recordBytes
		} else {
			c.queueBytes = 0
		}
		if c.queueLog != nil {
			line, err := encodeWebhookDoneRecord(d.id)
			if err != nil {
				c.logger.Warn("webhook queue record encode failed", "id", d.id, "error", err)
			} else {
				c.queueLog.Append(line)
			}
		}
	}
	for i := len(kept); i < len(c.queue); i++ {
		c.queue[i] = delivery{}
	}
	if len(kept) == 0 {
		c.queue = nil
	} else {
		c.queue = kept
	}
}

// Stop cancels pending work, waits for the worker to exit, and flushes and
// closes the queue log. An in-flight request canceled by shutdown stays in the
// log for the next start.
func (c *Consumer) Stop() {
	c.mu.Lock()
	c.enabled = false
	c.status.Enabled = false
	cancel := c.cancel
	c.cancel = nil
	log := c.queueLog
	if cancel != nil {
		// Cancel under the lock so a worker that already took a delivery always
		// sees the canceled context and keeps that delivery pending.
		cancel()
	}
	c.mu.Unlock()
	if cancel == nil {
		return
	}
	c.wg.Wait()
	if log != nil {
		if err := log.Close(); err != nil {
			c.logger.Warn("webhook queue log close failed", "error", err)
		}
		c.mu.Lock()
		if c.queueLog == log {
			c.queueLog = nil
		}
		c.mu.Unlock()
	}
}

// QueueCleared drops deliveries that have not started yet. A request already
// in flight finishes, and later messages keep queueing normally. The queue log
// is rewritten empty right away so cleared entries cannot return on restart.
func (c *Consumer) QueueCleared() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.queue = nil
	c.inflight = nil
	c.queueBytes = 0
	if c.queueLog != nil {
		c.queueLog.Truncate()
		_ = c.queueLog.Reset(nil)
	}
}

// Consume matches a mapped message against the configured rules.
func (c *Consumer) Consume(message domain.Message) {
	c.mu.RLock()
	enabled := c.enabled
	rules := append([]compiledRule(nil), c.rules...)
	c.mu.RUnlock()
	if !enabled {
		return
	}
	// Rules are ordered by priority. The first match owns the event, matching
	// the OSC consumer, so one message is never pushed twice.
	for _, rule := range rules {
		if !ruleMatches(rule, message) {
			continue
		}
		c.enqueue(rule, message)
		return
	}
}

// Snapshot returns diagnostics for the configuration page.
func (c *Consumer) Snapshot() Status {
	c.mu.RLock()
	defer c.mu.RUnlock()
	status := c.status
	status.Queued = len(c.queue)
	return status
}

// Test pushes a synthetic message through the selected rule so the user can
// verify the endpoint before a live event arrives.
func (c *Consumer) Test(ruleID string) error {
	c.mu.RLock()
	var selected *compiledRule
	for i := range c.rules {
		if c.rules[i].ID == ruleID {
			rule := c.rules[i]
			selected = &rule
			break
		}
	}
	c.mu.RUnlock()
	if selected == nil {
		return errors.New("webhook rule not found")
	}
	if !selected.Enabled {
		return errors.New("webhook rule is disabled; enable and save it first")
	}
	body, err := buildPayload(*selected, sampleMessage(*selected), true)
	if err != nil {
		return err
	}
	return c.deliver(delivery{
		ruleID:   selected.ID,
		ruleName: selected.Name,
		url:      selected.url,
		payload:  body,
	})
}

func (c *Consumer) run(ctx context.Context) {
	defer c.wg.Done()
	for {
		d, ok := c.nextDelivery(ctx)
		if !ok {
			return
		}
		err := c.deliver(d)
		if err != nil && shutdownInterrupted(ctx, err) {
			// Shutdown canceled the request. Its record stays in the log so the
			// next start can retry it.
			return
		}
		c.finishDelivery(d)
	}
}

// shutdownInterrupted reports whether shutdown stopped a delivery before it
// reached a final outcome. A completed HTTP failure is still finished even
// when Stop runs while that failure is being recorded.
func shutdownInterrupted(ctx context.Context, err error) bool {
	if ctx.Err() == nil {
		return false
	}
	// errNotRunning means the worker took the delivery but shutdown disabled
	// the consumer before the request started, so it is still pending. Stop
	// cancels the context while holding c.mu, so this state always sees a
	// canceled context too.
	return errors.Is(err, context.Canceled) || errors.Is(err, errNotRunning)
}

func (c *Consumer) nextDelivery(ctx context.Context) (delivery, bool) {
	for {
		c.mu.Lock()
		if c.enabled && len(c.queue) > 0 {
			d := c.queue[0]
			copy(c.queue, c.queue[1:])
			c.queue[len(c.queue)-1] = delivery{}
			c.queue = c.queue[:len(c.queue)-1]
			if len(c.queue) == 0 {
				c.queue = nil
			}
			// Publish a read-only copy: the worker receives a separate value, so
			// compaction never mutates the object being handed off.
			inflight := d
			c.inflight = &inflight
			c.mu.Unlock()
			return d, true
		}
		c.mu.Unlock()
		select {
		case <-ctx.Done():
			return delivery{}, false
		case <-c.wake:
		}
	}
}

func (c *Consumer) signalWakeLocked() {
	select {
	case c.wake <- struct{}{}:
	default:
	}
}

func (c *Consumer) finishDelivery(d delivery) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.inflight == nil || c.inflight.id != d.id {
		return
	}
	c.inflight = nil
	if c.queueLog != nil {
		if d.recordBytes > 0 {
			c.queueBytes -= d.recordBytes
			if c.queueBytes < 0 {
				c.queueBytes = 0
			}
		}
		line, err := encodeWebhookDoneRecord(d.id)
		if err != nil {
			c.logger.Warn("webhook queue record encode failed", "id", d.id, "error", err)
		} else {
			c.queueLog.Append(line)
		}
	}
}

func (c *Consumer) enqueue(rule compiledRule, message domain.Message) {
	body, err := buildPayload(rule, message, false)
	if err != nil {
		c.recordError(fmt.Errorf("build push payload: %w", err), rule.Name)
		return
	}
	c.mu.Lock()
	if !c.enabled {
		c.mu.Unlock()
		return
	}
	if len(c.queue) >= queueSize {
		c.status.Dropped++
		c.status.LastError = "push queue is full, message not sent"
		c.mu.Unlock()
		c.logger.Warn("webhook queue full", "rule", rule.Name)
		return
	}
	id := c.nextDeliveryID + 1
	d := delivery{id: id, ruleID: rule.ID, ruleName: rule.Name, url: rule.url, payload: body}
	if c.queueLog != nil {
		line, err := encodeWebhookAddRecord(d)
		if err != nil {
			c.logger.Warn("webhook queue record encode failed", "id", id, "error", err)
		} else {
			d.recordBytes = len(line)
			c.queueBytes += len(line)
			c.queueLog.Append(line)
		}
	}
	c.nextDeliveryID = id
	c.queue = append(c.queue, d)
	c.signalWakeLocked()
	c.mu.Unlock()
}

var errNotRunning = errors.New("webhook push is not enabled, enable and save it first")

func (c *Consumer) deliver(d delivery) error {
	c.mu.RLock()
	client := c.client
	enabled := c.enabled
	c.mu.RUnlock()
	if client == nil || !enabled {
		return errNotRunning
	}
	if err := c.post(client, d); err != nil {
		c.recordError(err, d.ruleName)
		return err
	}
	c.mu.Lock()
	c.status.Delivered++
	c.status.LastSentAt = time.Now()
	c.status.LastError = ""
	c.mu.Unlock()
	return nil
}

// headerValue keeps a user-supplied rule id usable as a header value.
func headerValue(value string) string {
	return strings.Map(func(r rune) rune {
		if r == 10 || r == 13 { // LF / CR
			return -1
		}
		return r
	}, value)
}

func (c *Consumer) post(client *http.Client, d delivery) error {
	request, err := http.NewRequestWithContext(c.ctx, http.MethodPost, d.url, bytes.NewReader(d.payload))
	if err != nil {
		return errors.New("invalid webhook url, check the address")
	}
	request.Header.Set("Content-Type", "application/json; charset=utf-8")
	request.Header.Set("Accept", "application/json")
	request.Header.Set("User-Agent", "live-rechat/"+version.Version)
	request.Header.Set("X-Live-Rechat-Event", "message")
	request.Header.Set("X-Live-Rechat-Rule", headerValue(d.ruleID))
	response, err := client.Do(request)
	if err != nil {
		return fmt.Errorf("cannot reach the webhook endpoint, check the address and network: %w", transportError(err))
	}
	defer func() { _ = response.Body.Close() }()
	_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 16<<10))
	if response.StatusCode < 200 || response.StatusCode > 299 {
		return fmt.Errorf("webhook returned status %d, check the receiving endpoint", response.StatusCode)
	}
	return nil
}

func (c *Consumer) recordError(err error, ruleName string) {
	c.mu.Lock()
	c.status.Failed++
	c.status.LastError = err.Error()
	c.mu.Unlock()
	c.logger.Warn("webhook push failed", "rule", ruleName, "error", err)
}

func compileRules(cfg config.WebhookConfig) ([]compiledRule, error) {
	out := make([]compiledRule, 0, len(cfg.Rules))
	for _, rule := range cfg.Rules {
		label := ruleLabel(rule)
		target := strings.TrimSpace(rule.URL)
		if target == "" {
			return nil, fmt.Errorf("webhook rule \"%s\" is missing a push URL", label)
		}
		parsed, err := url.Parse(target)
		if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
			return nil, fmt.Errorf("webhook rule \"%s\" must have a push URL starting with http:// or https://", label)
		}
		pattern := strings.TrimSpace(rule.ContentRegex)
		if rule.Kind != string(domain.KindMessage) && rule.Kind != string(domain.KindPaidTop) {
			pattern = ""
		}
		if pattern == "" && rule.Kind == string(domain.KindMessage) {
			return nil, fmt.Errorf("webhook rule \"%s\" chat messages require a regular expression", label)
		}
		var contentRegex *regexp.Regexp
		if pattern != "" {
			contentRegex, err = regexp.Compile(pattern)
			if err != nil {
				return nil, fmt.Errorf("webhook rule \"%s\" has an invalid regular expression: %w", label, err)
			}
		}
		out = append(out, compiledRule{
			WebhookRule: rule,
			url:         target,
			match: matcher.Rule{
				Platforms: rule.Platforms, Kind: rule.Kind, MappingID: rule.MappingID, MappingName: rule.MappingName,
				ContentRegex: contentRegex, MinAmount: rule.MinAmount, MaxAmount: rule.MaxAmount,
			},
		})
	}
	return out, nil
}

func ruleLabel(rule config.WebhookRule) string {
	if name := strings.TrimSpace(rule.Name); name != "" {
		return name
	}
	return rule.ID
}

func ruleMatches(rule compiledRule, message domain.Message) bool {
	return rule.Enabled && rule.match.Match(message)
}

func buildPayload(rule compiledRule, message domain.Message, test bool) ([]byte, error) {
	return json.Marshal(payload{
		Event:   "message",
		SentAt:  time.Now(),
		Test:    test,
		Rule:    ruleInfo{ID: rule.ID, Name: rule.Name},
		Message: message,
	})
}

func sampleMessage(rule compiledRule) domain.Message {
	platform := domain.PlatformBilibili
	if len(rule.Platforms) > 0 {
		platform = rule.Platforms[0]
	}
	kind := domain.KindMessage
	if domain.Kind(rule.Kind).Valid() {
		kind = domain.Kind(rule.Kind)
	}
	return domain.Message{
		ID:       "webhook-test",
		Time:     time.Now(),
		Platform: platform,
		Source:   "test",
		Kind:     kind,
		User:     domain.User{ID: "test", Name: "test viewer"},
		Content:  "test message",
		Text:     "test viewer: test message",
		Color:    "#7c9c86",
		Metadata: map[string]any{"test": true},
	}
}

func timeoutDuration(ms int) time.Duration {
	if ms <= 0 {
		ms = 5000
	}
	return time.Duration(ms) * time.Millisecond
}

// transportError drops the request URL from client errors so a webhook address
// that embeds a token never reaches the log or the configuration page.
func transportError(err error) error {
	var urlErr *url.Error
	if errors.As(err, &urlErr) {
		return urlErr.Err
	}
	return err
}
