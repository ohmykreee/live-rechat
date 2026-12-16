package pipeline

import (
	"context"
	"log/slog"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ohmykreee/live-rechat/internal/domain"
	"github.com/ohmykreee/live-rechat/internal/queuefile"
	"github.com/ohmykreee/live-rechat/internal/store"
)

// Sink is implemented by output-layer consumers.
type Sink interface {
	Consume(message domain.Message)
}

// PresenceSink is implemented by consumers that keep a present list. The middle
// layer forwards presence-relevant event data and leaves retention, expiry,
// clearing and counts to the consumer.
type PresenceSink interface {
	ConsumePresence(data domain.PresenceData)
}

// QueueClearer is implemented by consumers that keep pending messages or
// operations in a queue of their own. Clearing the message queues also drops
// that pending work.
type QueueClearer interface {
	QueueCleared()
}

type inbound struct {
	event   domain.Event
	arrival uint64
}

// queueEntry is one matched message. line is the encoded form used by the
// optional disk queue; it is nil when persistence is off.
type queueEntry struct {
	message domain.Message
	line    []byte
}

// Engine is the middle layer: ordering, mapping, enrichment, the matched
// message queue and its optional disk copy, and fan-out to consumers.
type Engine struct {
	store  *store.Store
	logger *slog.Logger

	input      chan inbound
	ctx        context.Context
	cancel     context.CancelFunc
	wg         sync.WaitGroup
	started    bool
	startMu    sync.Mutex
	nextArrive atomic.Uint64
	seq        atomic.Uint64

	settingsMu  sync.RWMutex
	window      time.Duration
	historySize int
	language    string

	cacheMu      sync.Mutex
	mappingCache map[string]domain.Mapping
	// cacheGeneration is bumped whenever the mapping cache is invalidated. A
	// lookup that missed the cache only stores its fetched mapping when the
	// generation is still the one it saw on the miss.
	cacheGeneration uint64

	sinksMu sync.RWMutex
	sinks   map[string]Sink

	// dispatchMu gates event dispatch against ClearQueue. process holds a read
	// lock for the whole event; ClearQueue takes the write lock so it can wait
	// for in-flight message and presence callbacks before clearing consumers.
	// Do not call ClearQueue from a consumer callback.
	dispatchMu sync.RWMutex

	// historyMu guards the queue and every write to the disk queue, so a
	// rewrite always sees exactly the entries it replaces.
	historyMu  sync.RWMutex
	queue      []queueEntry
	queueBytes int
	queueLog   *queuefile.Log

	metricsMu      sync.Mutex
	totalIn        uint64
	totalOut       uint64
	dropped        uint64
	kindCounts     map[string]uint64
	platformCounts map[string]uint64
	lastEventAt    time.Time
}

// NewEngine creates a middle layer. Call Start once before emitting events.
func NewEngine(repo *store.Store, language string, historySize int, window time.Duration, logger *slog.Logger) *Engine {
	if historySize <= 0 {
		historySize = 200
	}
	if window < 0 {
		window = 0
	}
	if logger == nil {
		logger = slog.Default()
	}
	return &Engine{
		store:          repo,
		logger:         logger,
		input:          make(chan inbound, 4096),
		window:         window,
		historySize:    historySize,
		language:       language,
		mappingCache:   map[string]domain.Mapping{},
		sinks:          map[string]Sink{},
		queue:          make([]queueEntry, 0, historySize),
		kindCounts:     map[string]uint64{},
		platformCounts: map[string]uint64{},
	}
}

func (e *Engine) Start(ctx context.Context) {
	e.startMu.Lock()
	defer e.startMu.Unlock()
	if e.started {
		return
	}
	e.started = true
	e.ctx, e.cancel = context.WithCancel(ctx)
	e.wg.Add(1)
	go e.loop()
	if e.queueLog != nil {
		e.wg.Add(1)
		go e.persistLoop()
	}
}

func (e *Engine) Stop() {
	e.startMu.Lock()
	cancel := e.cancel
	started := e.started
	e.started = false
	e.startMu.Unlock()
	if started && cancel != nil {
		cancel()
		e.wg.Wait()
	}
	log := e.queueLog
	if log == nil {
		return
	}
	// The background loops have exited, so a rewrite requested after their last
	// tick may still be pending. Flush first: it reports a pending rewrite and
	// otherwise writes the buffered tail. Rebuild the file from the current
	// queue when asked (or when the file outgrew the queue), then close it so a
	// clean shutdown leaves the disk copy matching memory.
	rewrite, err := log.Flush()
	if err != nil {
		e.logger.Warn("queue log flush failed", "error", err)
	}
	if rewrite {
		e.compactQueue()
	} else if err == nil {
		e.historyMu.RLock()
		retainedBytes := e.queueBytes
		e.historyMu.RUnlock()
		if log.ShouldCompact(retainedBytes) {
			e.compactQueue()
		}
	}
	if err := log.Close(); err != nil {
		e.logger.Warn("queue log close failed", "error", err)
	}
}

// Emit accepts a raw normalized event from any input layer.
func (e *Engine) Emit(event domain.Event) {
	if event.OccurredAt.IsZero() {
		event.OccurredAt = time.Now()
	}
	if event.Metadata == nil {
		event.Metadata = map[string]any{}
	}
	in := inbound{event: event, arrival: e.nextArrive.Add(1)}
	select {
	case e.input <- in:
		e.metricsMu.Lock()
		e.totalIn++
		e.metricsMu.Unlock()
	default:
		e.metricsMu.Lock()
		e.dropped++
		e.metricsMu.Unlock()
		e.logger.Warn("input queue full, event dropped", "platform", event.Platform, "kind", event.Kind)
	}
}

func (e *Engine) loop() {
	defer e.wg.Done()
	e.settingsMu.RLock()
	window := e.window
	e.settingsMu.RUnlock()
	tick := 5 * time.Millisecond
	flushTicker := time.NewTicker(tick)
	defer flushTicker.Stop()
	pending := make([]inbound, 0, 128)
	for {
		select {
		case <-e.ctx.Done():
			e.flush(pending, true)
			return
		case in := <-e.input:
			pending = append(pending, in)
			if len(pending) >= 512 {
				e.flush(pending, true)
				pending = pending[:0]
			}
		case <-flushTicker.C:
			if len(pending) == 0 {
				continue
			}
			cutoff := time.Now().Add(-window)
			e.settingsMu.RLock()
			window = e.window
			e.settingsMu.RUnlock()
			cutoff = time.Now().Add(-window)
			n := e.eligible(pending, cutoff)
			if n > 0 {
				e.flush(pending[:n], true)
				pending = append(pending[:0], pending[n:]...)
			}
		}
	}
}

func (e *Engine) eligible(pending []inbound, cutoff time.Time) int {
	sort.SliceStable(pending, func(i, j int) bool {
		if pending[i].event.OccurredAt.Equal(pending[j].event.OccurredAt) {
			return pending[i].arrival < pending[j].arrival
		}
		return pending[i].event.OccurredAt.Before(pending[j].event.OccurredAt)
	})
	count := 0
	for count < len(pending) && !pending[count].event.OccurredAt.After(cutoff) {
		count++
	}
	return count
}

func (e *Engine) flush(pending []inbound, force bool) {
	if len(pending) == 0 {
		return
	}
	sort.SliceStable(pending, func(i, j int) bool {
		if pending[i].event.OccurredAt.Equal(pending[j].event.OccurredAt) {
			return pending[i].arrival < pending[j].arrival
		}
		return pending[i].event.OccurredAt.Before(pending[j].event.OccurredAt)
	})
	for _, in := range pending {
		if in.event.OccurredAt.IsZero() {
			in.event.OccurredAt = time.Now()
		}
		e.process(in.event)
	}
}

func (e *Engine) process(event domain.Event) {
	// Keep ClearQueue from completing while this event is mid-dispatch: either
	// the clear waits for both deliver calls to finish, or this event waits
	// until the clear is done and then enqueues normally.
	e.dispatchMu.RLock()
	defer e.dispatchMu.RUnlock()
	if event.Room != nil {
		if event.Platform == "" {
			e.logger.Warn("room state ignored: missing platform")
			return
		}
		e.deliverPresence(domain.PresenceData{Platform: event.Platform, Room: event.Room})
		return
	}
	if !event.Kind.Valid() || event.Platform == "" {
		e.logger.Warn("event ignored: incomplete", "platform", event.Platform, "kind", event.Kind)
		return
	}
	mapping, _ := e.resolveMapping(event)
	if mapping == nil {
		mapping = e.ephemeralMapping(event)
	}
	seq := e.seq.Add(1)
	now := event.OccurredAt
	if now.IsZero() {
		now = time.Now()
	}
	message := e.buildMessage(seq, event, mapping, now)
	presenceData := domain.PresenceData{
		Platform: event.Platform,
		Kind:     event.Kind,
		User:     event.User,
		Mapping:  mapping,
	}
	snapshotOnly := false
	if value, ok := event.Metadata["presence_snapshot"].(bool); ok && value {
		snapshotOnly = true
	}
	if snapshotOnly {
		e.deliverPresence(presenceData)
		return
	}
	e.appendQueue(message)
	e.metricsMu.Lock()
	e.totalOut++
	e.kindCounts[string(event.Kind)]++
	e.platformCounts[event.Platform]++
	e.lastEventAt = time.Now()
	e.metricsMu.Unlock()
	e.deliver(message)
	e.deliverPresence(presenceData)
}

func (e *Engine) buildMessage(seq uint64, event domain.Event, mapping *domain.Mapping, now time.Time) domain.Message {
	user := event.User
	if user.Name == "" {
		user.Name = "匿名观众"
	}
	message := domain.Message{
		ID:          domain.SnowflakeID(seq, now),
		Seq:         seq,
		Time:        now,
		Platform:    event.Platform,
		Source:      event.Source,
		Kind:        event.Kind,
		User:        user,
		Content:     event.Content,
		Amount:      event.Amount,
		Currency:    event.Currency,
		Count:       event.Count,
		Metadata:    cloneMetadata(event.Metadata),
		RawSourceID: event.SourceID,
		Color:       platformColor(event.Platform),
	}
	if mapping != nil {
		message.Mapping = mapping
		message.Color = mapping.Color
	}
	if event.Kind == domain.KindMessage {
		message.Text = event.Content
		if strings.TrimSpace(message.Text) == "" {
			message.Text = "（空消息）"
		}
	} else if mapping != nil {
		message.Text = domain.RenderText(mapping.TextTemplate, event)
	} else {
		message.Text = event.Content
	}
	if event.Amount == 0 {
		if amount, ok := domain.MetadataFloat(event.Metadata, "amount", "price", "total_coin", "coin"); ok {
			message.Amount = amount
		}
	}
	if message.Amount != 0 {
		message.Metadata["amount"] = message.Amount
	}
	if message.Currency != "" {
		message.Metadata["currency"] = message.Currency
	}
	if message.Count != 0 {
		message.Metadata["count"] = message.Count
	}
	if event.Item != "" {
		message.Metadata["item"] = event.Item
	}
	if event.Action != "" {
		message.Metadata["action"] = event.Action
	}
	if user.RoleLabel != "" {
		message.Metadata["role"] = user.RoleLabel
	}
	return message
}
