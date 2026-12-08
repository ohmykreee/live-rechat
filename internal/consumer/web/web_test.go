package web

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"github.com/ohmykreee/live-rechat/internal/config"
	"github.com/ohmykreee/live-rechat/internal/domain"
)

func testLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func giftMessage(id string, amount float64) domain.Message {
	return domain.Message{
		ID: id, Platform: "bilibili", Kind: domain.KindGift,
		Amount: amount, Metadata: map[string]any{"amount": amount},
	}
}

func TestHighlightRuleMatches(t *testing.T) {
	rules := compileHighlightRules([]config.WebHighlightRule{
		{
			ID: "gift", Name: "gift", Enabled: true,
			Platforms: []string{"bilibili"}, Kind: "gift",
			MinAmount: 5, MaxAmount: 20,
		},
		{
			ID: "chat", Name: "chat", Enabled: true,
			Platforms: []string{"bilibili", "kuaishou"}, Kind: "message",
			ContentRegex: "抽奖|上车",
			MappingID:    "mapping-chat",
		},
	})
	if len(rules) != 2 {
		t.Fatalf("expected 2 compiled rules, got %d", len(rules))
	}

	chat := domain.Message{
		Platform: "bilibili", Kind: domain.KindMessage, Content: "我要上车",
		Mapping: &domain.Mapping{ID: "mapping-chat"},
	}
	cases := []struct {
		name    string
		message domain.Message
		want    bool
	}{
		{"gift in range", giftMessage("g1", 10), true},
		{"gift too low", giftMessage("g2", 1), false},
		{"gift too high", giftMessage("g3", 30), false},
		{"other platform", domain.Message{Platform: "kuaishou", Kind: domain.KindGift, Amount: 10}, false},
		{"chat keyword", chat, true},
		{"chat keyword miss", domain.Message{Platform: "bilibili", Kind: domain.KindMessage, Content: "普通弹幕", Mapping: &domain.Mapping{ID: "mapping-chat"}}, false},
		{"chat wrong mapping", domain.Message{Platform: "bilibili", Kind: domain.KindMessage, Content: "我要上车", Mapping: &domain.Mapping{ID: "other"}}, false},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			if got := highlightMatches(rules, test.message); got != test.want {
				t.Fatalf("highlightMatches() = %v, want %v", got, test.want)
			}
		})
	}
}

func TestHighlightHistoryKeepsLatest(t *testing.T) {
	consumer := New(config.WebConfig{
		Enabled: true,
		Highlight: config.WebHighlightConfig{
			Enabled: true, History: 2,
			Rules: []config.WebHighlightRule{{ID: "gift", Enabled: true, Platforms: []string{"bilibili"}, Kind: "gift"}},
		},
	}, testLogger())

	for _, id := range []string{"g1", "g2", "g3", "g4"} {
		consumer.Consume(giftMessage(id, 1))
	}
	consumer.Consume(domain.Message{ID: "chat", Platform: "bilibili", Kind: domain.KindMessage})

	if len(consumer.history) != 5 {
		t.Fatalf("expected 5 left messages, got %d", len(consumer.history))
	}
	if len(consumer.highlights) != 2 {
		t.Fatalf("expected 2 highlights, got %d", len(consumer.highlights))
	}
	if consumer.highlights[0].ID != "g3" || consumer.highlights[1].ID != "g4" {
		t.Fatalf("unexpected highlight order: %s, %s", consumer.highlights[0].ID, consumer.highlights[1].ID)
	}

	snapshot := consumer.snapshotLocked()
	if len(snapshot.Highlights) != 2 || !snapshot.Config.Highlight || snapshot.Config.HighlightHistory != 2 {
		t.Fatalf("unexpected snapshot: %+v", snapshot)
	}
}

func TestHighlightIgnoresFilters(t *testing.T) {
	consumer := New(config.WebConfig{
		Enabled: true,
		Filters: map[string]map[string]bool{"bilibili": {"gift": false}},
		Highlight: config.WebHighlightConfig{
			Enabled: true, History: 5,
			Rules: []config.WebHighlightRule{{ID: "gift", Enabled: true, Platforms: []string{"bilibili"}, Kind: "gift"}},
		},
	}, testLogger())
	consumer.Consume(giftMessage("hidden", 1))
	if len(consumer.history) != 0 {
		t.Fatal("filtered messages must stay out of the message stream")
	}
	if len(consumer.highlights) != 1 || consumer.highlights[0].ID != "hidden" {
		t.Fatal("filtered messages must still match highlight rules")
	}

	consumer = New(config.WebConfig{
		Enabled: true,
		Highlight: config.WebHighlightConfig{
			Enabled: false, History: 5,
			Rules: []config.WebHighlightRule{{ID: "gift", Enabled: true, Platforms: []string{"bilibili"}, Kind: "gift"}},
		},
	}, testLogger())
	consumer.Consume(giftMessage("off", 1))
	if len(consumer.highlights) != 0 {
		t.Fatal("master switch off must disable the highlight panel")
	}
	if snapshot := consumer.snapshotLocked(); snapshot.Config.Highlight {
		t.Fatal("overlay config should report highlight as disabled")
	}
}

func TestApplyKeepsHighlightsWhenFiltersChange(t *testing.T) {
	cfg := config.WebConfig{
		Enabled: true,
		Filters: map[string]map[string]bool{"bilibili": {"gift": true}},
		Highlight: config.WebHighlightConfig{
			Enabled: true, History: 5,
			Rules: []config.WebHighlightRule{{ID: "gift", Enabled: true, Platforms: []string{"bilibili"}, Kind: "gift"}},
		},
	}
	consumer := New(cfg, testLogger())
	consumer.Consume(giftMessage("g1", 1))
	if len(consumer.highlights) != 1 || len(consumer.history) != 1 {
		t.Fatalf("unexpected state before apply: %d highlights, %d messages", len(consumer.highlights), len(consumer.history))
	}

	hidden := cfg
	hidden.Filters = map[string]map[string]bool{"bilibili": {"gift": false}}
	consumer.Apply(hidden)
	if len(consumer.history) != 0 {
		t.Fatal("filter changes should clear the visible history")
	}
	if len(consumer.highlights) != 1 {
		t.Fatal("filter changes must not clear highlights")
	}

	consumer.Consume(giftMessage("g2", 1))
	if len(consumer.history) != 0 {
		t.Fatal("hidden kinds must stay out of the message stream")
	}
	if len(consumer.highlights) != 2 {
		t.Fatal("hidden kinds must still reach the highlight panel")
	}
}

func TestPresenceStatsSnapshot(t *testing.T) {
	consumer := New(config.WebConfig{Enabled: true}, testLogger())
	consumer.PresenceChanged(
		[]domain.Present{{Platform: "bilibili", User: domain.User{ID: "u1", Name: "观众"}}},
		[]domain.RoomStats{{Platform: "bilibili", Online: 123, Text: "123", Metric: domain.RoomMetricOnline}},
	)
	snapshot := consumer.snapshotLocked()
	if len(snapshot.Present) != 1 || len(snapshot.Stats) != 1 {
		t.Fatalf("unexpected presence snapshot: %+v", snapshot)
	}
	if snapshot.Stats[0].Online != 123 || snapshot.Stats[0].Metric != domain.RoomMetricOnline {
		t.Fatalf("unexpected room stats: %+v", snapshot.Stats)
	}
}

func TestApplyResetsHighlights(t *testing.T) {
	cfg := config.WebConfig{
		Enabled: true,
		Highlight: config.WebHighlightConfig{
			Enabled: true, History: 5,
			Rules: []config.WebHighlightRule{{ID: "gift", Enabled: true, Platforms: []string{"bilibili"}, Kind: "gift"}},
		},
	}
	consumer := New(cfg, testLogger())
	consumer.Consume(giftMessage("g1", 1))
	if len(consumer.highlights) != 1 {
		t.Fatal("expected one highlight")
	}

	changed := cfg
	changed.Highlight.Rules = []config.WebHighlightRule{{ID: "gift", Enabled: true, Platforms: []string{"bilibili"}, Kind: "membership"}}
	consumer.Apply(changed)
	if len(consumer.highlights) != 0 {
		t.Fatal("changing rules should clear stale highlights")
	}

	consumer.Consume(giftMessage("g2", 1))
	if len(consumer.highlights) != 0 {
		t.Fatal("messages must not match after rules change")
	}
}

func TestOverlayConfigCarriesSanitizedCSSOverride(t *testing.T) {
	consumer := New(config.WebConfig{Enabled: true, CSSOverride: ".lr-chat-text { color: red; }"}, testLogger())
	if got := consumer.snapshotLocked().Config.CSSOverride; got != ".lr-chat-text { color: red; }" {
		t.Fatalf("css override not forwarded: %q", got)
	}

	consumer = New(config.WebConfig{Enabled: true, CSSOverride: `</style><script>alert(1)</script>`}, testLogger())
	if got := consumer.snapshotLocked().Config.CSSOverride; got != "" {
		t.Fatalf("unsafe css override should be dropped, got %q", got)
	}
}

func TestHeartbeatIsAnsweredWithPong(t *testing.T) {
	consumer := New(config.WebConfig{Enabled: true}, testLogger())
	server := httptest.NewServer(http.HandlerFunc(consumer.ServeWS))
	defer server.Close()

	wsURL := "ws" + strings.TrimPrefix(server.URL, "http")
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("dial overlay websocket: %v", err)
	}
	defer conn.Close()

	_ = conn.SetReadDeadline(time.Now().Add(3 * time.Second))
	var first map[string]any
	if err := conn.ReadJSON(&first); err != nil {
		t.Fatalf("read snapshot: %v", err)
	}
	if first["type"] != "snapshot" {
		t.Fatalf("first frame should be a snapshot, got %v", first["type"])
	}

	if err := conn.WriteMessage(websocket.TextMessage, []byte(`{"type":"ping"}`)); err != nil {
		t.Fatalf("send heartbeat: %v", err)
	}
	var reply map[string]any
	if err := conn.ReadJSON(&reply); err != nil {
		t.Fatalf("read pong: %v", err)
	}
	if reply["type"] != "pong" {
		t.Fatalf("heartbeat should be answered with pong, got %v", reply["type"])
	}

	if status := consumer.Status(); status.Clients != 1 {
		t.Fatalf("heartbeat must keep the client connected, got %d clients", status.Clients)
	}
}

func TestOverlayConfigCarriesLanguage(t *testing.T) {
	cfg := overlayConfig(config.WebConfig{Enabled: true}, "ja")
	if cfg.Language != "ja" {
		t.Fatalf("overlay config language = %q; want ja", cfg.Language)
	}
}

func TestQueueSeededAppliesFiltersAndLimit(t *testing.T) {
	consumer := New(config.WebConfig{
		Enabled:     true,
		MaxMessages: 2,
		Filters:     map[string]map[string]bool{"bilibili": {"gift": false}},
	}, testLogger())
	consumer.QueueSeeded([]domain.Message{
		giftMessage("g1", 1),
		{ID: "m1", Platform: "bilibili", Kind: domain.KindMessage},
		{ID: "m2", Platform: "kuaishou", Kind: domain.KindMessage},
		{ID: "m3", Platform: "bilibili", Kind: domain.KindMessage},
	})
	if len(consumer.history) != 2 {
		t.Fatalf("seeded history should keep the newest entries within the limit, got %d", len(consumer.history))
	}
	if consumer.history[0].ID != "m2" || consumer.history[1].ID != "m3" {
		t.Fatalf("unexpected seeded history: %s, %s", consumer.history[0].ID, consumer.history[1].ID)
	}
}

func TestQueueClearedResetsConnectedOverlay(t *testing.T) {
	consumer := New(config.WebConfig{
		Enabled: true, MaxMessages: 10,
		Highlight: config.WebHighlightConfig{
			Enabled: true, History: 5,
			Rules: []config.WebHighlightRule{{ID: "gift", Enabled: true, Platforms: []string{"bilibili"}, Kind: "gift"}},
		},
	}, testLogger())
	consumer.Consume(domain.Message{ID: "m1", Platform: "bilibili", Kind: domain.KindMessage})
	consumer.Consume(giftMessage("g1", 5))
	server := httptest.NewServer(http.HandlerFunc(consumer.ServeWS))
	defer server.Close()

	wsURL := "ws" + strings.TrimPrefix(server.URL, "http")
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("dial overlay websocket: %v", err)
	}
	defer conn.Close()

	_ = conn.SetReadDeadline(time.Now().Add(3 * time.Second))
	var snapshot map[string]any
	if err := conn.ReadJSON(&snapshot); err != nil {
		t.Fatalf("read snapshot: %v", err)
	}
	if messages, ok := snapshot["messages"].([]any); !ok || len(messages) != 2 {
		t.Fatalf("snapshot should carry the queued messages: %+v", snapshot["messages"])
	}
	if highlights, ok := snapshot["highlights"].([]any); !ok || len(highlights) != 1 {
		t.Fatalf("snapshot should carry the highlight: %+v", snapshot["highlights"])
	}

	consumer.QueueCleared()
	var frame map[string]any
	if err := conn.ReadJSON(&frame); err != nil {
		t.Fatalf("read config frame: %v", err)
	}
	if frame["type"] != "config" || frame["reset"] != true || frame["highlight_reset"] != true {
		t.Fatalf("queue clear should ask the overlay to reset both lists: %+v", frame)
	}
	if status := consumer.Status(); status.Messages != 0 {
		t.Fatalf("history should be empty after a queue clear, got %d", status.Messages)
	}
	if len(consumer.highlights) != 0 {
		t.Fatalf("highlights should be empty after a queue clear, got %d", len(consumer.highlights))
	}
}
