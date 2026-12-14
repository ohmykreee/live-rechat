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

	"github.com/ohmykreee/live-rechat/internal/consumer/web"
	"github.com/ohmykreee/live-rechat/internal/domain"
	"github.com/ohmykreee/live-rechat/internal/store"
)

type captureSink struct {
	mu       sync.Mutex
	messages []domain.Message
	present  []domain.Present
	stats    []domain.RoomStats
}

func (s *captureSink) Consume(message domain.Message) {
	s.mu.Lock()
	s.messages = append(s.messages, message)
	s.mu.Unlock()
}

func (s *captureSink) PresenceChanged(present []domain.Present, stats []domain.RoomStats) {
	s.mu.Lock()
	s.present = present
	s.stats = stats
	s.mu.Unlock()
}

func (s *captureSink) snapshot() ([]domain.Message, []domain.Present) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]domain.Message(nil), s.messages...), append([]domain.Present(nil), s.present...)
}

func (s *captureSink) statsSnapshot() []domain.RoomStats {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]domain.RoomStats(nil), s.stats...)
}

func newTestEngine(t *testing.T) (*Engine, *captureSink) {
	t.Helper()
	repo, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = repo.Close() })
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	engine := NewEngine(repo, "zh-Hans", 100, 15*time.Millisecond, web.NewPresenceTracker(time.Minute, 20), logger)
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

func TestEnginePresenceAndSnapshotOnly(t *testing.T) {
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
		_, present := sink.snapshot()
		return len(present) == 2
	})
	messages, present := sink.snapshot()
	if len(messages) != 1 {
		t.Fatalf("snapshot-only enter should not create a display message, got %d", len(messages))
	}
	if len(present) != 2 {
		t.Fatalf("expected 2 present people, got %+v", present)
	}
	_, enginePresent := engine.Snapshot()
	if len(enginePresent) != 2 {
		t.Fatalf("engine snapshot should include present people: %+v", enginePresent)
	}
	stats := engine.Stats()
	if stats.TotalOut != 1 || stats.Present != 2 {
		t.Fatalf("unexpected stats: %+v", stats)
	}
}

func TestEngineRoomStatsDoNotCreateMessages(t *testing.T) {
	engine, sink := newTestEngine(t)
	engine.Emit(domain.Event{
		Platform: domain.PlatformBilibili, Source: "test",
		Room: &domain.RoomStats{Online: 123, Text: "123", Metric: domain.RoomMetricOnline},
	})
	waitFor(t, func() bool { return len(sink.statsSnapshot()) == 1 })
	messages, present := sink.snapshot()
	if len(messages) != 0 || len(present) != 0 {
		t.Fatalf("room stats must not create messages or present people: %+v / %+v", messages, present)
	}
	if stats := sink.statsSnapshot(); stats[0].Online != 123 || stats[0].Platform != domain.PlatformBilibili {
		t.Fatalf("unexpected room stats: %+v", stats)
	}
}

func TestClearQueueEmptiesPresence(t *testing.T) {
	engine, sink := newTestEngine(t)
	now := time.Now()
	engine.Emit(domain.Event{
		Platform: domain.PlatformBilibili, Source: "test", Kind: domain.KindEnter,
		SourceID: "enter:viewer", User: domain.User{ID: "u1", Name: "进场观众"}, OccurredAt: now,
	})
	engine.Emit(domain.Event{
		Platform: domain.PlatformBilibili, Source: "test",
		Room: &domain.RoomStats{Online: 123, Text: "123", Metric: domain.RoomMetricOnline},
	})
	waitFor(t, func() bool {
		_, present := sink.snapshot()
		return len(present) == 1 && len(sink.statsSnapshot()) == 1
	})

	if cleared := engine.ClearQueue(); cleared != 1 {
		t.Fatalf("ClearQueue() = %d, want 1", cleared)
	}
	if _, present := sink.snapshot(); len(present) != 0 {
		t.Fatalf("overlay should hear an empty present list, got %+v", present)
	}
	if stats := sink.statsSnapshot(); len(stats) != 0 {
		t.Fatalf("overlay should hear empty room metrics, got %+v", stats)
	}
	if messages, present := engine.Snapshot(); len(messages) != 0 || len(present) != 0 {
		t.Fatalf("engine snapshot should be empty after the clear: %+v / %+v", messages, present)
	}
	if stats := engine.Stats(); stats.Present != 0 || stats.History != 0 {
		t.Fatalf("unexpected engine stats after the clear: %+v", stats)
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
