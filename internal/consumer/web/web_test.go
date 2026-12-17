package web

import (
	"bufio"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"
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
	t.Cleanup(consumer.Stop)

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
	t.Cleanup(consumer.Stop)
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
	t.Cleanup(consumer.Stop)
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
	t.Cleanup(consumer.Stop)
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
	t.Cleanup(consumer.Stop)
	consumer.ConsumePresence(domain.PresenceData{
		Platform: "bilibili", Kind: domain.KindEnter,
		User: domain.User{ID: "u1", Name: "观众"},
	})
	consumer.ConsumePresence(domain.PresenceData{
		Platform: "bilibili",
		Room:     &domain.RoomStats{Online: 123, Text: "123", Metric: domain.RoomMetricOnline},
	})
	snapshot := consumer.snapshotLocked()
	if len(snapshot.Present) != 1 || len(snapshot.Stats) != 1 {
		t.Fatalf("unexpected presence snapshot: %+v", snapshot)
	}
	if snapshot.Stats[0].Online != 123 || snapshot.Stats[0].Metric != domain.RoomMetricOnline {
		t.Fatalf("unexpected room stats: %+v", snapshot.Stats)
	}
	if status := consumer.Status(); status.Present != 1 {
		t.Fatalf("present count = %d, want 1", status.Present)
	}
}

func TestConsumePresenceRetainsAndTouchesViewers(t *testing.T) {
	consumer := New(config.WebConfig{Enabled: true}, testLogger())
	t.Cleanup(consumer.Stop)
	mapping := &domain.Mapping{ID: "enter:viewer", Name: "进场", Color: "#123456"}
	consumer.ConsumePresence(domain.PresenceData{
		Platform: "bilibili", Kind: domain.KindEnter,
		User:    domain.User{ID: "u1", Name: "观众甲"},
		Mapping: mapping,
	})
	present := consumer.snapshotLocked().Present
	if len(present) != 1 {
		t.Fatalf("expected one present viewer, got %+v", present)
	}
	if present[0].MappingID != mapping.ID || present[0].Label != mapping.Name || present[0].Color != mapping.Color {
		t.Fatalf("entry should carry the resolved mapping: %+v", present[0])
	}

	consumer.ConsumePresence(domain.PresenceData{
		Platform: "bilibili", Kind: domain.KindMessage,
		User: domain.User{ID: "u1", Name: "观众甲", Avatar: "https://example.test/avatar.png"},
	})
	consumer.ConsumePresence(domain.PresenceData{
		Platform: "bilibili", Kind: domain.KindMessage,
		User: domain.User{ID: "u2", Name: "路人"},
	})
	present = consumer.snapshotLocked().Present
	if len(present) != 1 {
		t.Fatalf("only existing viewers should be touched, got %+v", present)
	}
	if present[0].User.Avatar != "https://example.test/avatar.png" {
		t.Fatalf("touch should update a known avatar, got %q", present[0].User.Avatar)
	}

	consumer.ConsumePresence(domain.PresenceData{
		Platform: "bilibili", Kind: domain.KindMembership,
		User: domain.User{ID: "u2", Name: "新会员"},
	})
	if status := consumer.Status(); status.Present != 2 {
		t.Fatalf("membership should add a viewer, present count = %d", status.Present)
	}
}

func TestPresenceSweepsReleaseViewersBeyondVisibleLimit(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c := New(config.WebConfig{Enabled: true, PresentTTLSeconds: 20, PresentLimit: 1}, testLogger())
		defer c.Stop()
		retained := func() int {
			c.presence.mu.Lock()
			defer c.presence.mu.Unlock()
			return len(c.presence.items)
		}
		for _, id := range []string{"active", "idle"} {
			c.ConsumePresence(domain.PresenceData{Platform: domain.PlatformDemo, Kind: domain.KindEnter, User: domain.User{ID: id}})
			time.Sleep(time.Second)
		}
		if got := c.presence.Snapshot(); len(got) != 1 || got[0].User.ID != "idle" || c.Status().Present != 2 {
			t.Fatalf("the display limit should show only the newest of two viewers: %+v", got)
		}
		time.Sleep(12 * time.Second)
		c.ConsumePresence(domain.PresenceData{Platform: domain.PlatformDemo, Kind: domain.KindMessage, User: domain.User{ID: "active"}})
		time.Sleep(17 * time.Second)
		synctest.Wait()
		// Count and Snapshot hide expired entries even if a sweep never frees them.
		if got, count := c.presence.Snapshot(), retained(); len(got) != 1 || got[0].User.ID != "active" || count != 1 {
			t.Fatalf("only the refreshed viewer should remain: snapshot=%+v retained=%d", got, count)
		}
		time.Sleep(30 * time.Second)
		synctest.Wait()
		if got := retained(); got != 0 {
			t.Fatalf("still retaining %d expired viewers", got)
		}
	})
}

func TestShorterTTLPreventsChatFromRevivingExpiredViewer(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		cfg := config.WebConfig{Enabled: true, PresentTTLSeconds: 60}
		c := New(cfg, testLogger())
		defer c.Stop()
		viewer := domain.PresenceData{Platform: "bilibili", Kind: domain.KindEnter, User: domain.User{ID: "u1"}}
		c.ConsumePresence(viewer)
		time.Sleep(6 * time.Second) // Advance virtual time without reaching the next sweep.
		if c.Status().Present != 1 {
			t.Fatal("viewer should still be present under the original TTL")
		}
		cfg.PresentTTLSeconds = 5
		c.Apply(cfg)
		if c.Status().Present != 0 {
			t.Fatal("shortening the TTL should immediately expire the viewer")
		}
		viewer.Kind = domain.KindMessage
		c.ConsumePresence(viewer)
		if c.Status().Present != 0 {
			t.Fatal("chat must not revive an expired viewer before the next sweep")
		}
	})
}

func TestPresenceExpiryBroadcastsEmptyList(t *testing.T) {
	consumer := New(config.WebConfig{Enabled: true, PresentTTLSeconds: 60, PresentLimit: 10}, testLogger())
	t.Cleanup(consumer.Stop)
	consumer.ConsumePresence(domain.PresenceData{
		Platform: "bilibili", Kind: domain.KindEnter,
		User: domain.User{ID: "u1", Name: "观众"},
	})
	server := httptest.NewServer(http.HandlerFunc(consumer.ServeWS))
	defer server.Close()
	wsURL := "ws" + strings.TrimPrefix(server.URL, "http")
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("dial overlay websocket: %v", err)
	}
	defer conn.Close()
	_ = conn.SetReadDeadline(time.Now().Add(3 * time.Second))
	var frame map[string]any
	if err := conn.ReadJSON(&frame); err != nil || frame["type"] != "snapshot" {
		t.Fatalf("read snapshot: %v, %+v", err, frame)
	}
	if present, ok := frame["present"].([]any); !ok || len(present) != 1 {
		t.Fatalf("snapshot should contain the present viewer: %+v", frame["present"])
	}

	consumer.expirePresence(time.Now().Add(61 * time.Second))
	if err := conn.ReadJSON(&frame); err != nil {
		t.Fatalf("read presence frame: %v", err)
	}
	if frame["type"] != "presence" {
		t.Fatalf("expiry should broadcast a presence frame, got %+v", frame)
	}
	if present, ok := frame["present"].([]any); !ok || len(present) != 0 {
		t.Fatalf("expired viewer should be removed from the broadcast: %+v", frame["present"])
	}
	if status := consumer.Status(); status.Present != 0 {
		t.Fatalf("present count after expiry = %d, want 0", status.Present)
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
	t.Cleanup(consumer.Stop)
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
	t.Cleanup(consumer.Stop)
	if got := consumer.snapshotLocked().Config.CSSOverride; got != ".lr-chat-text { color: red; }" {
		t.Fatalf("css override not forwarded: %q", got)
	}

	consumer = New(config.WebConfig{Enabled: true, CSSOverride: `</style><script>alert(1)</script>`}, testLogger())
	t.Cleanup(consumer.Stop)
	if got := consumer.snapshotLocked().Config.CSSOverride; got != "" {
		t.Fatalf("unsafe css override should be dropped, got %q", got)
	}
}

// Pause snapshot encoding so a live message arrives during the handshake.
type snapshotField struct {
	encoding chan struct{}
	resume   chan struct{}
}

func (f snapshotField) MarshalJSON() ([]byte, error) {
	close(f.encoding)
	select {
	case <-f.resume:
	case <-time.After(time.Second): // Also allow writers that serialize under a lock.
	}
	return []byte(`"value"`), nil
}

func TestSnapshotPrecedesConcurrentLiveMessage(t *testing.T) {
	c := New(config.WebConfig{Enabled: true, MaxMessages: 10}, testLogger())
	defer c.Stop()
	field := snapshotField{encoding: make(chan struct{}), resume: make(chan struct{})}
	c.mu.Lock()
	c.history = []domain.Message{{ID: "previous", Metadata: map[string]any{"field": field}}}
	c.mu.Unlock()
	server := httptest.NewServer(http.HandlerFunc(c.ServeWS))
	defer server.Close()
	conn, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(server.URL, "http"), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	select {
	case <-field.encoding:
	case <-time.After(2 * time.Second):
		t.Fatal("snapshot encoding did not start")
	}
	c.Consume(giftMessage("live", 5))
	close(field.resume)
	_ = conn.SetReadDeadline(time.Now().Add(3 * time.Second))
	var snapshot Snapshot
	if err := conn.ReadJSON(&snapshot); err != nil {
		t.Fatal(err)
	}
	if snapshot.Type != "snapshot" || len(snapshot.Messages) != 1 || snapshot.Messages[0].ID != "previous" {
		t.Fatalf("expected initial history before live updates, got first frame %q with %d messages", snapshot.Type, len(snapshot.Messages))
	}
	var frame struct {
		Type    string
		Message domain.Message
	}
	if err := conn.ReadJSON(&frame); err != nil || frame.Type != "message" || frame.Message.ID != "live" {
		t.Fatalf("expected the concurrent message after the snapshot, got %+v, %v", frame, err)
	}
}

type pipeResponseWriter struct {
	*httptest.ResponseRecorder
	conn net.Conn
}

func (w pipeResponseWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	return w.conn, bufio.NewReadWriter(bufio.NewReader(w.conn), bufio.NewWriter(w.conn)), nil
}

func TestSlowOverlayDoesNotBlockBroadcast(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c := New(config.WebConfig{Enabled: true}, testLogger())
		defer c.Stop()
		connect := func() *websocket.Conn {
			t.Helper()
			server, peer := net.Pipe()
			go func() {
				defer server.Close()
				req, err := http.ReadRequest(bufio.NewReader(server))
				if err != nil {
					t.Error(err)
					return
				}
				c.ServeWS(pipeResponseWriter{httptest.NewRecorder(), server}, req)
			}()
			dialer := websocket.Dialer{NetDial: func(string, string) (net.Conn, error) { return peer, nil }}
			conn, _, err := dialer.Dial("ws://overlay.test/overlay/ws", nil)
			if err != nil {
				t.Fatal(err)
			}
			return conn
		}
		slow := connect()
		defer slow.Close()
		fast := connect()
		defer fast.Close()
		_ = fast.SetReadDeadline(time.Now().Add(time.Second))
		if _, _, err := fast.ReadMessage(); err != nil {
			t.Fatal(err)
		}
		synctest.Wait() // The slow writer is blocked on the snapshot in the unbuffered pipe.
		for i := range 65 {
			id := strconv.Itoa(i)
			c.Consume(giftMessage(id, 1))
			var frame struct{ Message domain.Message }
			if err := fast.ReadJSON(&frame); err != nil || frame.Message.ID != id {
				t.Fatalf("fast overlay: want message %s, got %q, err = %v", id, frame.Message.ID, err)
			}
			if i == 63 && c.Status().Clients != 2 {
				t.Fatal("both clients should remain connected through 64 queued frames")
			}
		}
		if c.Status().Clients != 1 {
			t.Fatal("only the slow client should be disconnected on queue overflow")
		}
	})
}

func TestHeartbeatIsAnsweredWithPong(t *testing.T) {
	consumer := New(config.WebConfig{Enabled: true}, testLogger())
	t.Cleanup(consumer.Stop)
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

func TestQueueClearedResetsConnectedOverlay(t *testing.T) {
	consumer := New(config.WebConfig{
		Enabled: true, MaxMessages: 10,
		Highlight: config.WebHighlightConfig{
			Enabled: true, History: 5,
			Rules: []config.WebHighlightRule{{ID: "gift", Enabled: true, Platforms: []string{"bilibili"}, Kind: "gift"}},
		},
	}, testLogger())
	t.Cleanup(consumer.Stop)
	consumer.Consume(domain.Message{ID: "m1", Platform: "bilibili", Kind: domain.KindMessage})
	consumer.Consume(giftMessage("g1", 5))
	consumer.ConsumePresence(domain.PresenceData{
		Platform: "bilibili", Kind: domain.KindEnter,
		User: domain.User{ID: "u1", Name: "观众"},
	})
	consumer.ConsumePresence(domain.PresenceData{
		Platform: "bilibili",
		Room:     &domain.RoomStats{Online: 123, Text: "123", Metric: domain.RoomMetricOnline},
	})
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
	if present, ok := snapshot["present"].([]any); !ok || len(present) != 1 {
		t.Fatalf("snapshot should carry the present viewer: %+v", snapshot["present"])
	}
	if stats, ok := snapshot["stats"].([]any); !ok || len(stats) != 1 {
		t.Fatalf("snapshot should carry the room stats: %+v", snapshot["stats"])
	}

	consumer.QueueCleared()
	var frame map[string]any
	if err := conn.ReadJSON(&frame); err != nil {
		t.Fatalf("read presence frame: %v", err)
	}
	if frame["type"] != "presence" {
		t.Fatalf("queue clear should first broadcast an empty presence frame: %+v", frame)
	}
	if present, ok := frame["present"].([]any); !ok || len(present) != 0 {
		t.Fatalf("queue clear should empty the present list: %+v", frame["present"])
	}
	if stats, ok := frame["stats"].([]any); !ok || len(stats) != 0 {
		t.Fatalf("queue clear should empty the room stats: %+v", frame["stats"])
	}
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
	if status := consumer.Status(); status.Present != 0 {
		t.Fatalf("present count should be zero after a queue clear, got %d", status.Present)
	}
	if snapshot := consumer.snapshotLocked(); len(snapshot.Present) != 0 || len(snapshot.Stats) != 0 {
		t.Fatalf("presence snapshot should be empty after a queue clear: %+v", snapshot)
	}
}

func TestLanguageReachesOverlaySnapshotAndUpdates(t *testing.T) {
	cfg := config.WebConfig{Enabled: true}
	consumer := New(cfg, testLogger())
	t.Cleanup(consumer.Stop)
	consumer.SetLanguage("ja")
	server := httptest.NewServer(http.HandlerFunc(consumer.ServeWS))
	defer server.Close()

	wsURL := "ws" + strings.TrimPrefix(server.URL, "http")
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("dial overlay websocket: %v", err)
	}
	defer conn.Close()
	_ = conn.SetReadDeadline(time.Now().Add(3 * time.Second))
	var snapshot Snapshot
	if err := conn.ReadJSON(&snapshot); err != nil {
		t.Fatalf("read snapshot: %v", err)
	}
	if snapshot.Type != "snapshot" || snapshot.Config.Language != "ja" {
		t.Fatalf("snapshot language = %q, want ja", snapshot.Config.Language)
	}

	consumer.SetLanguage("en")
	consumer.Apply(cfg)
	var update struct {
		Type   string
		Config struct {
			Language string
		}
	}
	if err := conn.ReadJSON(&update); err != nil {
		t.Fatalf("read config update: %v", err)
	}
	if update.Type != "config" || update.Config.Language != "en" {
		t.Fatalf("config update language = %q, want en", update.Config.Language)
	}
}

func TestOverlayWebSocketRejectsForeignOrigin(t *testing.T) {
	consumer := New(config.WebConfig{Enabled: true}, testLogger())
	t.Cleanup(consumer.Stop)
	server := httptest.NewServer(http.HandlerFunc(consumer.ServeWS))
	defer server.Close()
	wsURL := "ws" + strings.TrimPrefix(server.URL, "http")

	conn, response, err := websocket.DefaultDialer.Dial(wsURL, http.Header{"Origin": {"https://attacker.test"}})
	if err == nil {
		_ = conn.Close()
		t.Fatal("a foreign origin must not open the overlay websocket")
	}
	if response == nil || response.StatusCode != http.StatusForbidden {
		t.Fatalf("foreign origin response = %#v, want 403", response)
	}
	_ = response.Body.Close()

	conn, response, err = websocket.DefaultDialer.Dial(wsURL, http.Header{"Origin": {"http://" + server.Listener.Addr().String()}})
	if err != nil {
		if response != nil {
			_ = response.Body.Close()
		}
		t.Fatalf("same-host origin was rejected: %v", err)
	}
	defer conn.Close()
	_ = conn.SetReadDeadline(time.Now().Add(3 * time.Second))
	var snapshot Snapshot
	if err := conn.ReadJSON(&snapshot); err != nil || snapshot.Type != "snapshot" {
		t.Fatalf("same-host websocket did not receive a snapshot: %+v, %v", snapshot, err)
	}
}

func TestOverlayWebSocketClientLimit(t *testing.T) {
	consumer := New(config.WebConfig{Enabled: true, WSClientLimit: 1}, testLogger())
	t.Cleanup(consumer.Stop)
	server := httptest.NewServer(http.HandlerFunc(consumer.ServeWS))
	defer server.Close()
	wsURL := "ws" + strings.TrimPrefix(server.URL, "http")

	first, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("dial first overlay websocket: %v", err)
	}
	defer first.Close()
	_ = first.SetReadDeadline(time.Now().Add(3 * time.Second))
	var snapshot Snapshot
	if err := first.ReadJSON(&snapshot); err != nil || snapshot.Type != "snapshot" {
		t.Fatalf("first overlay snapshot: %+v, %v", snapshot, err)
	}

	rejected, response, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err == nil {
		_ = rejected.Close()
		t.Fatal("a second overlay connection must be rejected at the client limit")
	}
	if response == nil || response.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("rejected overlay response = %#v, want 503", response)
	}
	_ = response.Body.Close()
	if got := consumer.Status().Clients; got != 1 {
		t.Fatalf("connected overlay clients = %d, want 1", got)
	}

	consumer.Apply(config.WebConfig{Enabled: true, WSClientLimit: 2})
	stillLimited, response, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err == nil {
		_ = stillLimited.Close()
		t.Fatal("changing ws_client_limit must not take effect before restart")
	}
	if response == nil || response.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("response after live config apply = %#v, want 503", response)
	}
	_ = response.Body.Close()

	if err := first.Close(); err != nil {
		t.Fatalf("close first overlay websocket: %v", err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for consumer.Status().Clients != 0 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if got := consumer.Status().Clients; got != 0 {
		t.Fatalf("connected overlay clients after close = %d, want 0", got)
	}
	replacement, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("dial overlay after a slot was freed: %v", err)
	}
	defer replacement.Close()
	_ = replacement.SetReadDeadline(time.Now().Add(3 * time.Second))
	if err := replacement.ReadJSON(&snapshot); err != nil || snapshot.Type != "snapshot" {
		t.Fatalf("replacement overlay snapshot: %+v, %v", snapshot, err)
	}
}

func TestStopClosesActiveOverlayWebSockets(t *testing.T) {
	const clientCount = 2
	consumer := New(config.WebConfig{Enabled: true}, testLogger())
	handlersDone := make(chan struct{}, clientCount)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		consumer.ServeWS(w, r)
		handlersDone <- struct{}{}
	}))
	defer server.Close()

	wsURL := "ws" + strings.TrimPrefix(server.URL, "http")
	conns := make([]*websocket.Conn, 0, clientCount)
	defer func() {
		for _, conn := range conns {
			_ = conn.Close()
		}
	}()
	for i := 0; i < clientCount; i++ {
		conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
		if err != nil {
			t.Fatalf("dial overlay websocket %d: %v", i, err)
		}
		conns = append(conns, conn)
		_ = conn.SetReadDeadline(time.Now().Add(3 * time.Second))
		var snapshot Snapshot
		if err := conn.ReadJSON(&snapshot); err != nil || snapshot.Type != "snapshot" {
			t.Fatalf("client %d read snapshot: %+v, %v", i, snapshot, err)
		}
	}
	if got := consumer.Status().Clients; got != clientCount {
		t.Fatalf("clients before Stop = %d, want %d", got, clientCount)
	}
	select {
	case <-handlersDone:
		t.Fatal("an overlay handler returned while its client was connected")
	default:
	}

	consumer.Stop()
	if got := consumer.Status().Clients; got != 0 {
		t.Fatalf("clients after Stop = %d, want 0", got)
	}

	for i, conn := range conns {
		// A stopped consumer must not answer a heartbeat or deliver any frame.
		_ = conn.WriteMessage(websocket.TextMessage, []byte(`{"type":"ping"}`))
		_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
		if _, payload, err := conn.ReadMessage(); err == nil {
			t.Fatalf("client %d received a frame after Stop: %s", i, payload)
		}
	}

	deadline := time.After(3 * time.Second)
	for i := 0; i < clientCount; i++ {
		select {
		case <-handlersDone:
		case <-deadline:
			t.Fatal("an overlay handler did not return after Stop")
		}
	}

	consumer.Stop() // A repeated Stop must remain safe.
	if got := consumer.Status().Clients; got != 0 {
		t.Fatalf("clients after repeated Stop = %d, want 0", got)
	}
}

func TestOverlayWebSocketRejectedAfterStop(t *testing.T) {
	consumer := New(config.WebConfig{Enabled: true}, testLogger())
	consumer.Stop()
	server := httptest.NewServer(http.HandlerFunc(consumer.ServeWS))
	defer server.Close()
	wsURL := "ws" + strings.TrimPrefix(server.URL, "http")

	conn, response, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err == nil {
		_ = conn.Close()
		t.Fatal("overlay websocket must not open after Stop")
	}
	if response == nil || response.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("websocket response after Stop = %#v, want 503", response)
	}
	defer response.Body.Close()
	body, readErr := io.ReadAll(response.Body)
	if readErr != nil {
		t.Fatalf("read rejection body: %v", readErr)
	}
	if !strings.Contains(string(body), "unavailable") {
		t.Fatalf("rejection body = %q, want an English unavailable message", body)
	}
}

// stopOnHijackWriter stops the consumer as soon as the upgrade hijacks the
// connection. This reproduces Stop starting after the pre-upgrade check but
// before the client can register.
type stopOnHijackWriter struct {
	http.ResponseWriter
	stop func()
}

func (w *stopOnHijackWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	w.stop()
	hijacker, ok := w.ResponseWriter.(http.Hijacker)
	if !ok {
		return nil, nil, errors.New("response writer does not support hijacking")
	}
	return hijacker.Hijack()
}

func TestOverlayWebSocketClosedWhenStopStartsMidHandshake(t *testing.T) {
	consumer := New(config.WebConfig{Enabled: true}, testLogger())
	handlerDone := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		consumer.ServeWS(&stopOnHijackWriter{ResponseWriter: w, stop: consumer.Stop}, r)
		close(handlerDone)
	}))
	defer server.Close()
	wsURL := "ws" + strings.TrimPrefix(server.URL, "http")

	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err == nil {
		defer conn.Close()
		_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
		if _, payload, readErr := conn.ReadMessage(); readErr == nil {
			t.Fatalf("a client that registered after Stop received a frame: %s", payload)
		}
	}

	select {
	case <-handlerDone:
	case <-time.After(3 * time.Second):
		t.Fatal("overlay handler did not return after Stop started during the handshake")
	}
	if got := consumer.Status().Clients; got != 0 {
		t.Fatalf("clients registered after Stop = %d, want 0", got)
	}
	consumer.Stop()
}
