package pipeline

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/ohmykreee/live-rechat/internal/domain"
	"github.com/ohmykreee/live-rechat/internal/i18n"
	"github.com/ohmykreee/live-rechat/internal/store"
)

const mappingUsageFlushInterval = time.Minute

func (e *Engine) resolveMapping(event domain.Event) (*domain.Mapping, bool) {
	if !event.Kind.RequiresMapping() {
		return nil, false
	}
	sourceID := strings.TrimSpace(event.SourceID)
	if event.Kind == domain.KindMessage && sourceID == "" {
		sourceID = "chat"
	}
	key := mappingCacheKey(event.Platform, event.Kind, sourceID)
	cached, generation, ok := e.mappingCache.lookup(key)
	if ok {
		e.mappingCache.recordUse(cached.ID, time.Now().UnixMilli())
		copy := cached
		return &copy, true
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	mapping, _, err := e.store.EnsureMapping(ctx, store.MappingInput{
		Platform:   event.Platform,
		Kind:       event.Kind,
		SourceKey:  sourceID,
		Descriptor: event.Descriptor,
		Item:       event.Item,
		Action:     event.Action,
		Role:       event.Role,
		Language:   e.currentLanguage(),
	}, nil)
	if err != nil {
		e.logger.Error("mapping upsert failed", "platform", event.Platform, "kind", event.Kind, "source", sourceID, "error", err)
		return nil, false
	}
	e.mappingCache.recordUse(mapping.ID, time.Now().UnixMilli())
	// An invalidation may have run while the database query was in flight; in
	// that case this result predates it and is not admitted to the cache.
	e.mappingCache.admit(key, mapping, generation)
	copy := mapping
	return &copy, true
}

func mappingCacheKey(platform string, kind domain.Kind, sourceID string) string {
	return platform + "|" + string(kind) + "|" + sourceID
}

func (e *Engine) currentLanguage() string {
	e.settingsMu.RLock()
	defer e.settingsMu.RUnlock()
	return e.language
}

func (e *Engine) ephemeralMapping(event domain.Event) *domain.Mapping {
	language := e.currentLanguage()
	name := i18n.PlatformLabel(language, event.Platform) + " · " + i18n.KindLabel(language, string(event.Kind)) + " · "
	descriptor := event.Descriptor
	if descriptor == "" {
		descriptor = event.Item
	}
	if descriptor == "" {
		descriptor = event.Action
	}
	if descriptor == "" {
		descriptor = event.Role
	}
	if descriptor == "" {
		descriptor = i18n.UnknownDescriptor(language, string(event.Kind)) + " " + shortID(event.Platform+"|"+event.SourceID)
	}
	name += descriptor
	return &domain.Mapping{
		ID:           "ephemeral-" + shortID(event.Platform+"|"+string(event.Kind)+"|"+event.SourceID),
		Platform:     event.Platform,
		Kind:         event.Kind,
		SourceKey:    event.SourceID,
		Name:         name,
		Color:        platformColor(event.Platform),
		TextTemplate: domain.DefaultTemplate(language, event.Kind, event.Descriptor, event.Item, event.Action, event.Role),
	}
}

// appendQueue adds one matched message to the bounded in-memory queue. The
// entry is written to the disk queue in the same critical section, so a
// concurrent rewrite can never drop an entry it has not seen yet.
func (e *Engine) appendQueue(message domain.Message) {
	entry := queueEntry{message: message}
	if e.queueLog != nil {
		line, err := encodeQueueEntry(message)
		if err != nil {
			e.logger.Warn("queue entry encode failed", "id", message.ID, "error", err)
		} else {
			entry.line = line
		}
	}
	limit := e.queueLimit()
	e.historyMu.Lock()
	e.queue = append(e.queue, entry)
	e.queueBytes += len(entry.line)
	if drop := len(e.queue) - limit; drop > 0 {
		for _, old := range e.queue[:drop] {
			e.queueBytes -= len(old.line)
		}
		copy(e.queue, e.queue[drop:])
		clear(e.queue[len(e.queue)-drop:])
		e.queue = e.queue[:limit]
	}
	if e.queueLog != nil && len(entry.line) > 0 {
		e.queueLog.Append(entry.line)
	}
	e.historyMu.Unlock()
}

func (e *Engine) queueLimit() int {
	e.settingsMu.RLock()
	defer e.settingsMu.RUnlock()
	return e.historySize
}

func (e *Engine) deliver(message domain.Message) {
	for _, sink := range e.sinksSnapshot() {
		safeConsume(sink, message)
	}
}

func safeConsume(sink Sink, message domain.Message) {
	defer func() {
		if recovered := recover(); recovered != nil {
			slog.Error("consumer panic: message", "error", recovered, "message", message.ID)
		}
	}()
	sink.Consume(message)
}

func (e *Engine) deliverPresence(data domain.PresenceData) {
	for _, sink := range e.sinksSnapshot() {
		presenceSink, ok := sink.(PresenceSink)
		if !ok {
			continue
		}
		safeConsumePresence(presenceSink, data)
	}
}

func safeConsumePresence(sink PresenceSink, data domain.PresenceData) {
	defer func() {
		if recovered := recover(); recovered != nil {
			slog.Error("consumer panic: presence data", "error", recovered)
		}
	}()
	sink.ConsumePresence(data)
}

func (e *Engine) sinksSnapshot() []Sink {
	e.sinksMu.RLock()
	defer e.sinksMu.RUnlock()
	sinks := make([]Sink, 0, len(e.sinks))
	for _, sink := range e.sinks {
		sinks = append(sinks, sink)
	}
	return sinks
}

// AddSink registers a consumer. Register consumers before Start.
func (e *Engine) AddSink(id string, sink Sink) {
	e.sinksMu.Lock()
	e.sinks[id] = sink
	e.sinksMu.Unlock()
}

// Snapshot returns a copy of the current middle-layer message queue.
func (e *Engine) Snapshot() []domain.Message {
	e.historyMu.RLock()
	messages := make([]domain.Message, len(e.queue))
	for i, entry := range e.queue {
		messages[i] = entry.message
	}
	e.historyMu.RUnlock()
	return messages
}

// Recent returns up to limit messages, newest last.
func (e *Engine) Recent(limit int) []domain.Message {
	messages := e.Snapshot()
	if limit > 0 && len(messages) > limit {
		messages = messages[len(messages)-limit:]
	}
	return messages
}

// SeedGiftCatalog creates missing gift mappings from a platform catalog.
// Existing mappings and their IDs are kept.
func (e *Engine) SeedGiftCatalog(ctx context.Context, platform string, items []domain.GiftItem) error {
	var firstErr error
	created := 0
	for _, item := range items {
		name := strings.TrimSpace(item.Name)
		sourceID := strings.TrimSpace(item.SourceID)
		if name == "" || sourceID == "" {
			continue
		}
		_, inserted, err := e.store.EnsureMapping(ctx, store.MappingInput{
			Platform:   platform,
			Kind:       domain.KindGift,
			SourceKey:  sourceID,
			Descriptor: name,
			Item:       name,
			Language:   e.currentLanguage(),
		}, nil)
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		if inserted {
			created++
		}
	}
	e.logger.Info("gift catalog applied", "platform", platform, "count", len(items), "created", created)
	return firstErr
}

func (e *Engine) InvalidateMappingCache() {
	e.mappingCache.invalidateAll()
}

// InvalidateMappingIDs removes only the changed mappings from the hot cache.
// Other entries stay resident so an edit does not force a burst of database
// reads for the whole live working set.
func (e *Engine) InvalidateMappingIDs(ids ...string) {
	e.mappingCache.invalidateIDs(ids)
}

func (e *Engine) preloadMappingCache() {
	if e.store == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	mappings, err := e.store.HotMappings(ctx, e.mappingCache.capacityLimit())
	if err != nil {
		e.logger.Warn("mapping cache preload failed", "error", err)
		return
	}
	if added := e.mappingCache.preload(mappings); added > 0 {
		e.logger.Debug("mapping cache preloaded", "entries", added)
	}
}

func (e *Engine) flushMappingUsage() {
	if e.store == nil {
		return
	}
	batch := e.mappingCache.takeUsage()
	if len(batch) == 0 {
		return
	}
	entries := make([]store.MappingUsage, 0, len(batch))
	for mappingID, usage := range batch {
		entries = append(entries, store.MappingUsage{
			MappingID:  mappingID,
			LastUsedMS: usage.LastUsedMS,
			UseCount:   usage.UseCount,
		})
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := e.store.RecordMappingUsage(ctx, entries); err != nil {
		e.mappingCache.restoreUsage(batch)
		e.logger.Warn("mapping usage flush failed", "error", err)
		return
	}
	e.mappingCache.confirmUsage(batch)
}

// SetConfig updates ordering, queue size and the language used for new
// mappings. Existing mappings and the mapping cache are left untouched.
func (e *Engine) SetConfig(reorderWindow time.Duration, historySize int, language string) {
	e.settingsMu.Lock()
	if reorderWindow >= 0 {
		e.window = reorderWindow
	}
	retentionChanged := false
	if historySize > 0 && historySize != e.historySize {
		e.historySize = historySize
		retentionChanged = true
	}
	if language != "" {
		e.language = language
	}
	limit := e.historySize
	e.settingsMu.Unlock()
	e.historyMu.Lock()
	if drop := len(e.queue) - limit; drop > 0 {
		for _, old := range e.queue[:drop] {
			e.queueBytes -= len(old.line)
		}
		copy(e.queue, e.queue[drop:])
		clear(e.queue[len(e.queue)-drop:])
		e.queue = e.queue[:limit]
	}
	if e.queueLog != nil && retentionChanged {
		// The disk copy must not keep entries the queue has dropped.
		e.queueLog.RequestRewrite()
	}
	e.historyMu.Unlock()
}

// Stats is a snapshot for diagnostics.
type Stats struct {
	TotalIn     uint64            `json:"total_in"`
	TotalOut    uint64            `json:"total_out"`
	Dropped     uint64            `json:"dropped"`
	Kinds       map[string]uint64 `json:"kinds"`
	Platforms   map[string]uint64 `json:"platforms"`
	History     int               `json:"history"`
	LastEventAt time.Time         `json:"last_event_at,omitempty"`
}

func (e *Engine) Stats() Stats {
	e.metricsMu.Lock()
	stats := Stats{
		TotalIn:     e.totalIn,
		TotalOut:    e.totalOut,
		Dropped:     e.dropped,
		Kinds:       cloneCounts(e.kindCounts),
		Platforms:   cloneCounts(e.platformCounts),
		LastEventAt: e.lastEventAt,
	}
	e.metricsMu.Unlock()
	e.historyMu.RLock()
	stats.History = len(e.queue)
	e.historyMu.RUnlock()
	return stats
}

func cloneCounts(input map[string]uint64) map[string]uint64 {
	out := make(map[string]uint64, len(input))
	for key, value := range input {
		out[key] = value
	}
	return out
}

func cloneMetadata(input map[string]any) map[string]any {
	out := make(map[string]any, len(input)+4)
	for key, value := range input {
		switch key {
		case "raw", "event", "payload":
			// Raw platform payloads can be large; they stay in debug logs if needed.
			continue
		default:
			out[key] = value
		}
	}
	return out
}

func platformColor(platform string) string {
	switch platform {
	case domain.PlatformBilibili:
		return "#7DCBFF"
	case domain.PlatformKuaishou:
		return "#FFC857"
	case domain.PlatformAcFun:
		return "#FF6B35"
	case domain.PlatformYouTube:
		return "#FF6B6B"
	case domain.PlatformTwitch:
		return "#A970FF"
	case domain.PlatformDemo:
		return "#C4A7FF"
	default:
		return "#E5E7EB"
	}
}

func shortID(input string) string {
	var h uint32 = 2166136261
	for i := 0; i < len(input); i++ {
		h ^= uint32(input[i])
		h *= 16777619
	}
	return fmt.Sprintf("%08x", h)
}
