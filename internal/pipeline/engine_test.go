package pipeline

import (
	"context"
	"io"
	"log/slog"
	"path/filepath"
	"strconv"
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

type pausedSink chan struct{}

func (s pausedSink) Consume(domain.Message) { <-s }

func TestEngineRecoversAfterInputSaturation(t *testing.T) {
	const limit = 8
	engine := NewEngine(newTestStore(t), "en", limit, 0, testLogger())
	paused := make(pausedSink)
	resume := sync.OnceFunc(func() { close(paused) })
	engine.AddSink("slow", paused)
	engine.Start(t.Context())
	defer engine.Stop()
	defer resume()

	// Stall the first delivery so the entire burst arrives before any of it
	// can be processed. Equal timestamps must preserve arrival order.
	at := time.Unix(1700000000, 0)
	emitChat(engine, "hold", at)
	waitFor(t, func() bool { return engine.Stats().TotalOut == 1 })
	capacity := cap(engine.input)
	for i := range capacity {
		emitChat(engine, strconv.Itoa(i), at)
	}
	done := make(chan struct{})
	go func() {
		emitChat(engine, "overflow", at)
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("a full queue blocked the producer")
	}
	resume()
	waitFor(t, func() bool { return engine.Stats().TotalOut == uint64(capacity+1) })
	emitChat(engine, "resumed", at)
	waitFor(t, func() bool { return engine.Stats().TotalOut == uint64(capacity+2) })

	stats := engine.Stats()
	if stats.Dropped != 1 || stats.TotalIn != stats.TotalOut || stats.History != limit {
		t.Fatalf("unexpected counters after draining the burst: %+v", stats)
	}
	last := engine.Recent(3)
	if len(last) != 3 || last[0].Content != strconv.Itoa(capacity-2) ||
		last[1].Content != strconv.Itoa(capacity-1) || last[2].Content != "resumed" {
		t.Fatalf("unexpected queue tail after recovery: %+v", last)
	}
}

type panickingSink struct{ messages, presence, clears int }

func (s *panickingSink) Consume(domain.Message) {
	s.messages++
	panic("message failed")
}

func (s *panickingSink) ConsumePresence(domain.PresenceData) {
	s.presence++
	panic("presence failed")
}

func (s *panickingSink) QueueCleared() {
	s.clears++
	panic("clear failed")
}

func TestConsumerPanicsDoNotInterruptOtherSinks(t *testing.T) {
	previousLogger := slog.Default()
	slog.SetDefault(testLogger())
	t.Cleanup(func() { slog.SetDefault(previousLogger) })

	engine := NewEngine(newTestStore(t), "en", 10, 0, testLogger())
	bad, good := &panickingSink{}, &clearSink{}
	engine.AddSink("broken", bad)
	engine.AddSink("healthy", good)
	event := domain.Event{Platform: domain.PlatformDemo, Kind: domain.KindMessage, Content: "before"}
	engine.process(event)
	engine.ClearQueue()
	event.Content = "after"
	engine.process(event)

	if bad.messages != 2 || bad.presence != 2 || bad.clears != 1 {
		t.Fatalf("missing callbacks on failing consumer: %+v", bad)
	}
	messages, presence := good.snapshot()
	if len(messages) != 2 || messages[0].Content != "before" || messages[1].Content != "after" {
		t.Fatalf("unexpected messages at healthy consumer: %+v", messages)
	}
	if len(presence) != 2 || good.clearCount() != 1 {
		t.Fatalf("healthy consumer saw %d presence events and %d clears", len(presence), good.clearCount())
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
	if first[0].Mapping == nil {
		t.Fatal("membership event should be mapped")
	}
	saved, err := engine.store.GetByID(t.Context(), first[0].Mapping.ID)
	if err != nil {
		t.Fatal(err)
	}
	if saved.SourceKey != event.SourceID || saved.Name != first[0].Mapping.Name {
		t.Fatalf("persisted style does not match the first event: %+v", saved)
	}
	engine.InvalidateMappingCache()
	event.Descriptor = "Updated description"
	engine.Emit(event)
	waitFor(t, func() bool {
		messages, _ := sink.snapshot()
		return len(messages) == 2
	})
	second, _ := sink.snapshot()
	if got := second[1].Mapping; got == nil || got.ID != saved.ID || got.Name != saved.Name {
		t.Fatalf("expected persisted style %+v, got %+v", saved, got)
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
	styles, _, err := engine.store.List(ctx, store.ListFilter{Platform: domain.PlatformBilibili, Kind: "gift"})
	if err != nil {
		t.Fatal(err)
	}
	if len(styles) != 1 || styles[0].SourceKey != "99" {
		t.Fatalf("expected a style before the first gift arrived, got %+v", styles)
	}
	edited, err := engine.store.UpdateMapping(ctx, styles[0].ID, "Custom gift", "#123456", "Thanks, {user}")
	if err != nil {
		t.Fatal(err)
	}
	items[0].Name = "Renamed rocket"
	if err := engine.SeedGiftCatalog(ctx, domain.PlatformBilibili, items); err != nil {
		t.Fatal(err)
	}
	engine.Emit(domain.Event{
		Platform: domain.PlatformBilibili, Source: "test", Kind: domain.KindGift,
		SourceID: "99", Descriptor: items[0].Name, Item: items[0].Name,
		User: domain.User{ID: "1", Name: "Ada"}, OccurredAt: time.Now(),
	})
	waitFor(t, func() bool {
		messages, _ := sink.snapshot()
		return len(messages) == 1
	})
	messages, _ := sink.snapshot()
	msg := messages[0]
	if msg.Mapping == nil || msg.Mapping.ID != edited.ID || msg.Mapping.Name != edited.Name || msg.Color != edited.Color || msg.Text != "Thanks, Ada" {
		t.Fatalf("gift did not reuse the edited style after catalog refresh: %+v", msg)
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
	styles, _, err := engine.store.List(ctx, store.ListFilter{Platform: domain.PlatformBilibili, Kind: "gift"})
	if err != nil {
		t.Fatal(err)
	}
	bySource := make(map[string]domain.Mapping)
	for _, style := range styles {
		bySource[style.SourceKey] = style
	}
	first, second := bySource["101"], bySource["102"]
	if first.ID == "" || second.ID == "" || first.ID == second.ID || first.Name != second.Name {
		t.Fatalf("duplicate gift names should keep separate IDs: %+v", styles)
	}
}
