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
	"github.com/ohmykreee/live-rechat/internal/store"
)

// Sink is implemented by output-layer consumers.
type Sink interface {
	Consume(message domain.Message)
	PresenceChanged(present []domain.Present, stats []domain.RoomStats)
}

// Presence is implemented by the web consumer, which owns the present list.
type Presence interface {
	Enter(platform string, user domain.User, mapping *domain.Mapping, label string) bool
	Touch(platform string, user domain.User) bool
	UpdateStats(platform string, stats domain.RoomStats) bool
	Expire(now time.Time) bool
	Clear()
	Snapshot() []domain.Present
	Stats() []domain.RoomStats
	Count() int
}

// QueueMirror is implemented by consumers that keep their own copy of the
// matched message queue. Clearing or restoring the queue is announced so an
// overlay never shows entries the middle layer no longer has.
type QueueMirror interface {
	QueueSeeded(messages []domain.Message)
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

// Engine is the middle layer: ordering, mapping, enrichment, presence, the
// matched message queue and its optional disk copy.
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

	sinksMu sync.RWMutex
	sinks   map[string]Sink

	// historyMu guards the queue and every write to the disk queue, so a
	// rewrite always sees exactly the entries it replaces.
	historyMu  sync.RWMutex
	queue      []queueEntry
	queueBytes int
	queueLog   *queueLog

	presence Presence

	metricsMu      sync.Mutex
	totalIn        uint64
	totalOut       uint64
	dropped        uint64
	kindCounts     map[string]uint64
	platformCounts map[string]uint64
	lastEventAt    time.Time
}

// NewEngine creates a middle layer. Call Start once before emitting events.
func NewEngine(repo *store.Store, language string, historySize int, window time.Duration, presence Presence, logger *slog.Logger) *Engine {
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
		presence:       presence,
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
	if e.queueLog != nil {
		// Every queued entry has been handed to the log by now; flush and close
		// it so a clean shutdown loses nothing.
		if err := e.queueLog.close(); err != nil {
			e.logger.Warn("queue log close failed", "error", err)
		}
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
	expireTicker := time.NewTicker(15 * time.Second)
	defer expireTicker.Stop()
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
		case now := <-expireTicker.C:
			if e.presence.Expire(now) {
				e.publishPresence()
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
	if event.Room != nil {
		if event.Platform == "" {
			e.logger.Warn("room state ignored: missing platform")
			return
		}
		if e.presence.UpdateStats(event.Platform, *event.Room) {
			e.publishPresence()
		}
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
	presenceChanged := false
	if event.Kind == domain.KindEnter || event.Kind == domain.KindMembership {
		label := event.User.RoleLabel
		if label == "" && mapping != nil {
			label = mapping.Name
		}
		if e.presence.Enter(event.Platform, event.User, mapping, label) {
			presenceChanged = true
		}
	} else {
		if e.presence.Touch(event.Platform, event.User) {
			presenceChanged = true
		}
	}
	snapshotOnly := false
	if value, ok := event.Metadata["presence_snapshot"].(bool); ok && value {
		snapshotOnly = true
	}
	if snapshotOnly {
		if presenceChanged {
			e.publishPresence()
		}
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
	if presenceChanged {
		e.publishPresence()
	}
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
