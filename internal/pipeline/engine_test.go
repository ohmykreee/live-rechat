package pipeline

import (
	"context"
	"io"
	"log/slog"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ohmykreee/live-rechat/internal/domain"
	"github.com/ohmykreee/live-rechat/internal/store"
)

type captureSink struct {
	mu       sync.Mutex
	messages []domain.Message
	presence []domain.PresenceData
}

func (s *captureSink) Consume(message domain.Message) {
	s.mu.Lock()
	s.messages = append(s.messages, message)
	s.mu.Unlock()
}

func (s *captureSink) ConsumePresence(data domain.PresenceData) {
	s.mu.Lock()
	s.presence = append(s.presence, data)
	s.mu.Unlock()
}

func (s *captureSink) snapshot() ([]domain.Message, []domain.PresenceData) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]domain.Message(nil), s.messages...), append([]domain.PresenceData(nil), s.presence...)
}

func newTestEngine(t *testing.T) (*Engine, *captureSink) {
	t.Helper()
	repo, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = repo.Close() })
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	engine := NewEngine(repo, "zh-Hans", 100, 15*time.Millisecond, logger)
	sink := &captureSink{}
	engine.AddSink("test", sink)
	ctx, cancel := context.WithCancel(context.Background())
	engine.Start(ctx)
	t.Cleanup(func() {
		cancel()
		engine.Stop()
	})
	return engine, sink
}

func waitFor(t *testing.T, predicate func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if predicate() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("condition was not met before timeout")
}

func TestEngineOrdersByTime(t *testing.T) {
	engine, sink := newTestEngine(t)
	base := time.Now()
	engine.Emit(domain.Event{
		Platform: domain.PlatformBilibili, Source: "test", Kind: domain.KindMessage,
		Content: "third", User: domain.User{ID: "3", Name: "C"}, OccurredAt: base.Add(10 * time.Millisecond),
	})
	engine.Emit(domain.Event{
		Platform: domain.PlatformKuaishou, Source: "test", Kind: domain.KindMessage,
		Content: "first", User: domain.User{ID: "1", Name: "A"}, OccurredAt: base.Add(-20 * time.Millisecond),
	})
	engine.Emit(domain.Event{
		Platform: domain.PlatformBilibili, Source: "test", Kind: domain.KindMessage,
		Content: "second", User: domain.User{ID: "2", Name: "B"}, OccurredAt: base.Add(-10 * time.Millisecond),
	})
	waitFor(t, func() bool {
		messages, _ := sink.snapshot()
		return len(messages) == 3
	})
	messages, _ := sink.snapshot()
	if messages[0].Content != "first" || messages[1].Content != "second" || messages[2].Content != "third" {
		t.Fatalf("messages were not ordered by time: %+v", messages)
	}
}

func TestEngineMappingAndMetadata(t *testing.T) {
	engine, sink := newTestEngine(t)
	engine.Emit(domain.Event{
		Platform: domain.PlatformBilibili, Source: "test", Kind: domain.KindGift,
		SourceID: "42", Descriptor: "辣条", Item: "辣条", Action: "赠送礼物",
		User: domain.User{ID: "7", Name: "送礼人"}, Count: 2, Amount: 2, Currency: "CNY",
		OccurredAt: time.Now(),
	})
	engine.Emit(domain.Event{
		Platform: domain.PlatformBilibili, Source: "test", Kind: domain.KindMessage,
		Content: "普通弹幕", User: domain.User{ID: "8", Name: "观众"}, OccurredAt: time.Now(),
	})
	waitFor(t, func() bool {
		messages, _ := sink.snapshot()
		return len(messages) == 2
	})
	messages, _ := sink.snapshot()
	for _, message := range messages {
		if message.Content == "普通弹幕" {
			if message.Mapping == nil || !strings.Contains(message.Mapping.Name, "弹幕") {
				t.Fatalf("plain message should have a chat mapping: %+v", message.Mapping)
			}
			continue
		}
		if message.Mapping == nil {
			t.Fatal("gift should have a mapping")
		}
		if !strings.Contains(message.Mapping.Name, "辣条") || !strings.HasPrefix(message.Mapping.Color, "#") {
			t.Fatalf("unexpected mapping: %+v", message.Mapping)
		}
		if !strings.Contains(message.Text, "送出") || !strings.Contains(message.Text, "×2") {
			t.Fatalf("unexpected rendered text: %q", message.Text)
		}
		if message.Metadata["amount"] != float64(2) {
			t.Fatalf("expected amount metadata, got %+v", message.Metadata)
		}
	}
}

func TestEnginePresenceDataAndSnapshotOnly(t *testing.T) {
	engine, sink := newTestEngine(t)
	now := time.Now()
	engine.Emit(domain.Event{
		Platform: domain.PlatformBilibili, Source: "test", Kind: domain.KindEnter,
		SourceID: "enter:guard:3", Descriptor: "舰长", Role: "舰长",
		User: domain.User{ID: "u1", Name: "舰长观众", RoleLabel: "舰长"}, OccurredAt: now,
	})
	engine.Emit(domain.Event{
		Platform: domain.PlatformKuaishou, Source: "test", Kind: domain.KindEnter,
		SourceID: "enter:normal", Descriptor: "观众", User: domain.User{ID: "u2", Name: "进场观众"},
		OccurredAt: now, Metadata: map[string]any{"presence_snapshot": true},
	})
	waitFor(t, func() bool {
		messages, presence := sink.snapshot()
		return len(messages) == 1 && len(presence) == 2
	})
	messages, presence := sink.snapshot()
	if len(messages) != 1 {
		t.Fatalf("snapshot-only enter should not create a display message, got %d", len(messages))
	}
	if presence[0].Platform != domain.PlatformBilibili || presence[0].Kind != domain.KindEnter || presence[0].User.ID != "u1" {
		t.Fatalf("unexpected first presence data: %+v", presence[0])
	}
	if presence[1].Platform != domain.PlatformKuaishou || presence[1].Kind != domain.KindEnter || presence[1].User.ID != "u2" {
		t.Fatalf("snapshot-only event should still forward presence data: %+v", presence[1])
	}
	if presence[0].Mapping == nil || presence[1].Mapping == nil {
		t.Fatal("presence data should carry the resolved mapping")
	}
	if messages := engine.Snapshot(); len(messages) != 1 {
		t.Fatalf("engine snapshot should contain only messages, got %d", len(messages))
	}
	stats := engine.Stats()
	if stats.TotalOut != 1 || stats.History != 1 {
		t.Fatalf("unexpected stats: %+v", stats)
	}
}

func TestEngineForwardsPresenceDataForMessages(t *testing.T) {
	engine, sink := newTestEngine(t)
	engine.Emit(domain.Event{
		Platform: domain.PlatformBilibili, Source: "test", Kind: domain.KindMessage,
		Content: "hello", User: domain.User{ID: "u1", Name: "viewer"}, OccurredAt: time.Now(),
	})
	waitFor(t, func() bool {
		messages, presence := sink.snapshot()
		return len(messages) == 1 && len(presence) == 1
	})
	_, presence := sink.snapshot()
	if presence[0].Kind != domain.KindMessage || presence[0].User.ID != "u1" || presence[0].Mapping == nil {
		t.Fatalf("unexpected presence data: %+v", presence[0])
	}
}

func TestEngineRoomStatsDoNotCreateMessages(t *testing.T) {
	engine, sink := newTestEngine(t)
	engine.Emit(domain.Event{
		Platform: domain.PlatformBilibili, Source: "test",
		Room: &domain.RoomStats{Online: 123, Text: "123", Metric: domain.RoomMetricOnline},
	})
	waitFor(t, func() bool {
		_, presence := sink.snapshot()
		return len(presence) == 1
	})
	messages, presence := sink.snapshot()
	if len(messages) != 0 {
		t.Fatalf("room stats must not create messages: %+v", messages)
	}
	if presence[0].Room == nil || presence[0].Room.Online != 123 || presence[0].Platform != domain.PlatformBilibili {
		t.Fatalf("unexpected room stats data: %+v", presence[0])
	}
}

func TestEngineMappingPersists(t *testing.T) {
	engine, sink := newTestEngine(t)
	event := domain.Event{
		Platform: domain.PlatformKuaishou, Source: "test", Kind: domain.KindMembership,
		SourceID: "fans_club", Descriptor: "粉丝团", Action: "加入粉丝团",
		User: domain.User{ID: "u3", Name: "新粉丝"}, OccurredAt: time.Now(),
	}
	engine.Emit(event)
	waitFor(t, func() bool {
		messages, _ := sink.snapshot()
		return len(messages) == 1
	})
	first, _ := sink.snapshot()
	engine.Emit(event)
	waitFor(t, func() bool {
		messages, _ := sink.snapshot()
		return len(messages) == 2
	})
	second, _ := sink.snapshot()
	if first[0].Mapping == nil || second[1].Mapping == nil {
		t.Fatal("membership event should be mapped")
	}
	if first[0].Mapping.ID != second[1].Mapping.ID || first[0].Mapping.Name != second[1].Mapping.Name {
		t.Fatalf("mapping should be stable: %+v vs %+v", first[0].Mapping, second[1].Mapping)
	}
}

func TestSeedGiftCatalogKeepsMappingID(t *testing.T) {
	engine, sink := newTestEngine(t)
	ctx := context.Background()
	items := []domain.GiftItem{{
		Platform: domain.PlatformBilibili, SourceID: "99", Name: "火箭", Price: 100, Currency: "CNY",
	}}
	if err := engine.SeedGiftCatalog(ctx, domain.PlatformBilibili, items); err != nil {
		t.Fatal(err)
	}
	first, _, err := engine.store.EnsureMapping(ctx, store.MappingInput{
		Platform: domain.PlatformBilibili, Kind: domain.KindGift, SourceKey: "99", Descriptor: "火箭",
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := engine.SeedGiftCatalog(ctx, domain.PlatformBilibili, items); err != nil {
		t.Fatal(err)
	}
	second, _, err := engine.store.EnsureMapping(ctx, store.MappingInput{
		Platform: domain.PlatformBilibili, Kind: domain.KindGift, SourceKey: "99", Descriptor: "火箭",
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if first.ID != second.ID {
		t.Fatalf("catalog refresh changed mapping id: %s != %s", first.ID, second.ID)
	}
	engine.Emit(domain.Event{
		Platform: domain.PlatformBilibili, Source: "test", Kind: domain.KindGift,
		SourceID: "99", Descriptor: "火箭", Item: "火箭", Action: "赠送礼物",
		User: domain.User{ID: "1", Name: "观众"}, OccurredAt: time.Now(),
	})
	waitFor(t, func() bool {
		messages, _ := sink.snapshot()
		return len(messages) == 1
	})
	messages, _ := sink.snapshot()
	if messages[0].Mapping == nil || messages[0].Mapping.ID != first.ID {
		t.Fatalf("gift did not reuse catalog mapping: %+v", messages[0].Mapping)
	}
}

func TestSeedGiftCatalogAllowsDuplicateNames(t *testing.T) {
	engine, _ := newTestEngine(t)
	ctx := context.Background()
	items := []domain.GiftItem{
		{Platform: domain.PlatformBilibili, SourceID: "101", Name: "辣条", Price: 0.1, Currency: "CNY"},
		{Platform: domain.PlatformBilibili, SourceID: "102", Name: "辣条", Price: 0.2, Currency: "CNY"},
	}
	if err := engine.SeedGiftCatalog(ctx, domain.PlatformBilibili, items); err != nil {
		t.Fatal(err)
	}
	first, _, err := engine.store.EnsureMapping(ctx, store.MappingInput{
		Platform: domain.PlatformBilibili, Kind: domain.KindGift, SourceKey: "101", Descriptor: "辣条",
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	second, _, err := engine.store.EnsureMapping(ctx, store.MappingInput{
		Platform: domain.PlatformBilibili, Kind: domain.KindGift, SourceKey: "102", Descriptor: "辣条",
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if first.ID == second.ID || first.Name != second.Name {
		t.Fatalf("duplicate gift names should keep separate IDs: %+v %+v", first, second)
	}
}
