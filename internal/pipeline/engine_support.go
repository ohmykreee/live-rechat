package pipeline

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/ohmykreee/live-rechat/internal/domain"
	"github.com/ohmykreee/live-rechat/internal/store"
)

func (e *Engine) resolveMapping(event domain.Event) (*domain.Mapping, bool) {
	if !event.Kind.RequiresMapping() {
		return nil, false
	}
	sourceID := strings.TrimSpace(event.SourceID)
	if event.Kind == domain.KindMessage && sourceID == "" {
		sourceID = "chat"
	}
	key := mappingCacheKey(event.Platform, event.Kind, sourceID)
	e.cacheMu.Lock()
	if cached, ok := e.mappingCache[key]; ok {
		e.cacheMu.Unlock()
		copy := cached
		return &copy, true
	}
	e.cacheMu.Unlock()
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
	}, nil)
	if err != nil {
		e.logger.Error("mapping upsert failed", "platform", event.Platform, "kind", event.Kind, "source", sourceID, "error", err)
		return nil, false
	}
	e.cacheMu.Lock()
	e.mappingCache[key] = mapping
	e.cacheMu.Unlock()
	copy := mapping
	return &copy, true
}

func mappingCacheKey(platform string, kind domain.Kind, sourceID string) string {
	return platform + "|" + string(kind) + "|" + sourceID
}

func (e *Engine) ephemeralMapping(event domain.Event) *domain.Mapping {
	name := platformDisplay(event.Platform) + " · " + kindDisplay(event.Kind) + " · "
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
		descriptor = "未知 " + shortID(event.Platform+"|"+event.SourceID)
	}
	name += descriptor
	return &domain.Mapping{
		ID:           "ephemeral-" + shortID(event.Platform+"|"+string(event.Kind)+"|"+event.SourceID),
		Platform:     event.Platform,
		Kind:         event.Kind,
		SourceKey:    event.SourceID,
		Name:         name,
		Color:        platformColor(event.Platform),
		TextTemplate: domain.DefaultTemplate(event.Kind, event.Descriptor, event.Item, event.Action, event.Role),
	}
}

func (e *Engine) appendHistory(message domain.Message) {
	e.historyMu.Lock()
	defer e.historyMu.Unlock()
	e.history = append(e.history, message)
	e.settingsMu.RLock()
	limit := e.historySize
	e.settingsMu.RUnlock()
	if len(e.history) > limit {
		drop := len(e.history) - limit
		copy(e.history, e.history[drop:])
		e.history = e.history[:limit]
	}
}

func (e *Engine) deliver(message domain.Message) {
	e.sinksMu.RLock()
	sinks := make([]Sink, 0, len(e.sinks))
	for _, sink := range e.sinks {
		sinks = append(sinks, sink)
	}
	e.sinksMu.RUnlock()
	for _, sink := range sinks {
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

func (e *Engine) publishPresence() {
	present := e.presence.Snapshot()
	stats := e.presence.Stats()
	e.sinksMu.RLock()
	sinks := make([]Sink, 0, len(e.sinks))
	for _, sink := range e.sinks {
		sinks = append(sinks, sink)
	}
	e.sinksMu.RUnlock()
	for _, sink := range sinks {
		func(sink Sink) {
			defer func() {
				if recovered := recover(); recovered != nil {
					slog.Error("consumer panic: presence", "error", recovered)
				}
			}()
			sink.PresenceChanged(present, stats)
		}(sink)
	}
}

// AddSink registers a consumer. Register consumers before Start.
func (e *Engine) AddSink(id string, sink Sink) {
	e.sinksMu.Lock()
	defer e.sinksMu.Unlock()
	e.sinks[id] = sink
}

// Snapshot returns the current middle-layer history and presence.
func (e *Engine) Snapshot() ([]domain.Message, []domain.Present) {
	e.historyMu.RLock()
	messages := make([]domain.Message, len(e.history))
	copy(messages, e.history)
	e.historyMu.RUnlock()
	return messages, e.presence.Snapshot()
}

// Recent returns up to limit messages, newest last.
func (e *Engine) Recent(limit int) []domain.Message {
	messages, _ := e.Snapshot()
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
			Action:     "赠送礼物",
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
	e.InvalidateMappingCache()
	e.logger.Info("gift catalog applied", "platform", platform, "count", len(items), "created", created)
	return firstErr
}

func (e *Engine) InvalidateMappingCache() {
	e.cacheMu.Lock()
	e.mappingCache = map[string]domain.Mapping{}
	e.cacheMu.Unlock()
}

// SetConfig updates ordering and history limits live.
func (e *Engine) SetConfig(reorderWindow time.Duration, historySize int) {
	e.settingsMu.Lock()
	if reorderWindow >= 0 {
		e.window = reorderWindow
	}
	if historySize > 0 {
		e.historySize = historySize
	}
	e.settingsMu.Unlock()
	e.historyMu.Lock()
	e.settingsMu.RLock()
	limit := e.historySize
	e.settingsMu.RUnlock()
	if len(e.history) > limit {
		e.history = e.history[len(e.history)-limit:]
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
	Present     int               `json:"present"`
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
	stats.History = len(e.history)
	e.historyMu.RUnlock()
	stats.Present = e.presence.Count()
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

func platformDisplay(platform string) string {
	switch platform {
	case domain.PlatformBilibili:
		return "哔哩哔哩"
	case domain.PlatformKuaishou:
		return "快手"
	case domain.PlatformYouTube:
		return "YouTube"
	case domain.PlatformTwitch:
		return "Twitch"
	case domain.PlatformDemo:
		return "演示"
	default:
		return platform
	}
}

func kindDisplay(kind domain.Kind) string {
	switch kind {
	case domain.KindMessage:
		return "弹幕"
	case domain.KindPaidTop:
		return "付费置顶"
	case domain.KindGift:
		return "礼物"
	case domain.KindInteraction:
		return "互动"
	case domain.KindMembership:
		return "身份"
	case domain.KindEnter:
		return "进场"
	default:
		return string(kind)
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
