// Package web implements the browser overlay consumer and its WebSocket hub.
package web

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"net/url"
	"reflect"
	"sync"
	"time"

	"github.com/gorilla/websocket"

	"github.com/ohmykreee/live-rechat/internal/config"
	"github.com/ohmykreee/live-rechat/internal/domain"
)

type Consumer struct {
	mu             sync.RWMutex
	cfg            config.WebConfig
	language       string
	logger         *slog.Logger
	history        []domain.Message
	highlights     []domain.Message
	highlightRules []compiledHighlightRule
	highlightOn    bool
	presence       *PresenceTracker
	present        []domain.Present
	stats          []domain.RoomStats
	clients        map[*client]struct{}
	accepted       uint64
}

type client struct {
	conn *websocket.Conn
	send chan []byte
}

const (
	// The server pings each overlay to reclaim silent connections. The overlay
	// also sends its own heartbeat, so it can notice a dead server instead of
	// waiting for the browser to report a close that may never arrive.
	serverPingInterval = 25 * time.Second
	clientReadTimeout  = 70 * time.Second
	clientWriteTimeout = 10 * time.Second
)

// pongPayload answers one overlay heartbeat. It is never modified.
var pongPayload = []byte(`{"type":"pong"}`)

type OverlayConfig struct {
	Enabled          bool   `json:"enabled"`
	Language         string `json:"language"`
	Theme            string `json:"theme"`
	ShowPresent      bool   `json:"show_present"`
	FontSize         int    `json:"font_size"`
	Animation        bool   `json:"animation"`
	Compact          bool   `json:"compact"`
	MaxMessages      int    `json:"max_messages"`
	Highlight        bool   `json:"highlight_enabled"`
	HighlightHistory int    `json:"highlight_history"`
	CSSOverride      string `json:"css_override"`
}

type Snapshot struct {
	Type       string             `json:"type"`
	Config     OverlayConfig      `json:"config"`
	Messages   []domain.Message   `json:"messages"`
	Highlights []domain.Message   `json:"highlights"`
	Present    []domain.Present   `json:"present"`
	Stats      []domain.RoomStats `json:"stats"`
}

type Status struct {
	Enabled  bool   `json:"enabled"`
	Clients  int    `json:"clients"`
	Messages int    `json:"messages"`
	Accepted uint64 `json:"accepted"`
}

func New(cfg config.WebConfig, logger *slog.Logger) *Consumer {
	if logger == nil {
		logger = slog.Default()
	}
	return &Consumer{
		cfg:            cfg,
		logger:         logger,
		history:        []domain.Message{},
		highlights:     []domain.Message{},
		highlightRules: compileHighlightRules(cfg.Highlight.Rules),
		highlightOn:    cfg.Highlight.Enabled && highlightActive(cfg.Highlight.Rules),
		presence:       NewPresenceTracker(time.Duration(cfg.PresentTTLSeconds)*time.Second, cfg.PresentLimit),
		present:        []domain.Present{},
		stats:          []domain.RoomStats{},
		clients:        map[*client]struct{}{},
	}
}

// SetLanguage changes the language sent to overlays. Existing mappings keep the
// names they were created with.
func (c *Consumer) SetLanguage(language string) {
	c.mu.Lock()
	c.language = language
	c.mu.Unlock()
}

// Presence returns the present-list tracker owned by the web consumer.
func (c *Consumer) Presence() *PresenceTracker {
	return c.presence
}

// Consume records one message. Display filters only gate the visible message
// stream; highlight rules are matched independently so a hidden kind can still
// reach the highlight panel.
func (c *Consumer) Consume(message domain.Message) {
	c.mu.Lock()
	if !c.cfg.Enabled {
		c.mu.Unlock()
		return
	}
	if filterAllows(c.cfg.Filters, message.Platform, message.Kind) {
		c.history = trimMessages(append(c.history, message), c.cfg.MaxMessages)
		c.accepted++
		payload, _ := json.Marshal(map[string]any{"type": "message", "message": message})
		c.broadcastLocked(payload)
	}
	if c.highlightOn && highlightMatches(c.highlightRules, message) {
		c.highlights = trimMessages(append(c.highlights, message), c.cfg.Highlight.History)
		highlightPayload, _ := json.Marshal(map[string]any{"type": "highlight", "message": message})
		c.broadcastLocked(highlightPayload)
	}
	c.mu.Unlock()
}

// QueueSeeded replaces the visible history with entries restored from the disk
// queue. Display filters still decide what an overlay may show, so a kind
// hidden by the current configuration stays hidden after a restart.
func (c *Consumer) QueueSeeded(messages []domain.Message) {
	c.mu.Lock()
	c.history = make([]domain.Message, 0, len(messages))
	for _, message := range messages {
		if !filterAllows(c.cfg.Filters, message.Platform, message.Kind) {
			continue
		}
		c.history = append(c.history, message)
	}
	c.history = trimMessages(c.history, c.cfg.MaxMessages)
	c.mu.Unlock()
}

// QueueCleared drops the visible history and the highlight entries, and tells
// connected overlays to start from an empty list.
func (c *Consumer) QueueCleared() {
	c.mu.Lock()
	c.history = []domain.Message{}
	c.highlights = []domain.Message{}
	c.broadcastConfigLocked(true, true)
	c.mu.Unlock()
}

func (c *Consumer) PresenceChanged(present []domain.Present, stats []domain.RoomStats) {
	c.mu.Lock()
	c.present = present
	c.stats = stats
	enabled := c.cfg.Enabled
	if enabled {
		payload, _ := json.Marshal(map[string]any{"type": "presence", "present": present, "stats": stats})
		c.broadcastLocked(payload)
	}
	c.mu.Unlock()
}

// Apply changes filters and appearance. Filter changes clear the visible
// history so the message stream always matches the current configuration;
// highlights follow their own settings because display filters do not apply to
// the highlight panel.
func (c *Consumer) Apply(cfg config.WebConfig) {
	c.mu.Lock()
	previous := c.cfg
	reactivated := !previous.Enabled && cfg.Enabled
	reset := reactivated || !sameFilters(previous.Filters, cfg.Filters)
	highlightReset := reactivated ||
		previous.Highlight.Enabled != cfg.Highlight.Enabled ||
		!reflect.DeepEqual(previous.Highlight.Rules, cfg.Highlight.Rules)
	c.cfg = cfg
	c.presence.Configure(time.Duration(cfg.PresentTTLSeconds)*time.Second, cfg.PresentLimit)
	c.present = c.presence.Snapshot()
	c.stats = c.presence.Stats()
	c.highlightOn = cfg.Highlight.Enabled && highlightActive(cfg.Highlight.Rules)
	c.highlightRules = compileHighlightRules(cfg.Highlight.Rules)
	if reset {
		c.history = []domain.Message{}
	}
	if highlightReset {
		c.highlights = []domain.Message{}
	}
	c.history = trimMessages(c.history, cfg.MaxMessages)
	c.highlights = trimMessages(c.highlights, cfg.Highlight.History)
	c.broadcastConfigLocked(reset, highlightReset)
	c.mu.Unlock()
}

// broadcastConfigLocked pushes the current appearance and reset flags. Presence
// is only included while the consumer is enabled, matching the message stream.
func (c *Consumer) broadcastConfigLocked(reset, highlightReset bool) {
	payload := map[string]any{
		"type":            "config",
		"config":          overlayConfig(c.cfg, c.language),
		"reset":           reset,
		"highlight_reset": highlightReset,
	}
	if c.cfg.Enabled {
		payload["present"] = c.present
		payload["stats"] = c.stats
	}
	encoded, _ := json.Marshal(payload)
	c.broadcastLocked(encoded)
}

func (c *Consumer) Status() Status {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return Status{
		Enabled:  c.cfg.Enabled,
		Clients:  len(c.clients),
		Messages: len(c.history),
		Accepted: c.accepted,
	}
}

func (c *Consumer) ServeWS(w http.ResponseWriter, r *http.Request) {
	upgrader := websocket.Upgrader{
		ReadBufferSize:  1024,
		WriteBufferSize: 8192,
		CheckOrigin: func(request *http.Request) bool {
			origin := request.Header.Get("Origin")
			if origin == "" {
				return true
			}
			parsed, err := url.Parse(origin)
			if err != nil {
				return false
			}
			return sameHost(parsed.Host, request.Host)
		},
	}
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	conn.SetReadLimit(1024)
	client := &client{conn: conn, send: make(chan []byte, 64)}
	c.mu.Lock()
	c.clients[client] = struct{}{}
	snapshot := c.snapshotLocked()
	c.mu.Unlock()
	if payload, err := json.Marshal(snapshot); err == nil {
		client.send <- payload
	}
	go c.writeLoop(client)
	c.readLoop(client)
}

func (c *Consumer) snapshotLocked() Snapshot {
	messages := make([]domain.Message, len(c.history))
	copy(messages, c.history)
	highlights := make([]domain.Message, len(c.highlights))
	copy(highlights, c.highlights)
	present := make([]domain.Present, len(c.present))
	copy(present, c.present)
	stats := make([]domain.RoomStats, len(c.stats))
	copy(stats, c.stats)
	return Snapshot{
		Type:       "snapshot",
		Config:     overlayConfig(c.cfg, c.language),
		Messages:   messages,
		Highlights: highlights,
		Present:    present,
		Stats:      stats,
	}
}

func (c *Consumer) readLoop(client *client) {
	defer c.removeClient(client)
	_ = client.conn.SetReadDeadline(time.Now().Add(clientReadTimeout))
	client.conn.SetPongHandler(func(string) error {
		return client.conn.SetReadDeadline(time.Now().Add(clientReadTimeout))
	})
	for {
		_, payload, err := client.conn.ReadMessage()
		if err != nil {
			return
		}
		_ = client.conn.SetReadDeadline(time.Now().Add(clientReadTimeout))
		if isHeartbeat(payload) {
			c.reply(client, pongPayload)
		}
	}
}

func (c *Consumer) writeLoop(client *client) {
	ticker := time.NewTicker(serverPingInterval)
	defer ticker.Stop()
	for {
		select {
		case payload, ok := <-client.send:
			if !ok {
				return
			}
			_ = client.conn.SetWriteDeadline(time.Now().Add(clientWriteTimeout))
			if err := client.conn.WriteMessage(websocket.TextMessage, payload); err != nil {
				c.removeClient(client)
				return
			}
		case <-ticker.C:
			_ = client.conn.SetWriteDeadline(time.Now().Add(clientWriteTimeout))
			if err := client.conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				c.removeClient(client)
				return
			}
		}
	}
}

func isHeartbeat(payload []byte) bool {
	var frame struct {
		Type string `json:"type"`
	}
	if err := json.Unmarshal(payload, &frame); err != nil {
		return false
	}
	return frame.Type == "ping"
}

// reply queues one frame for a single client without blocking the reader. A
// full queue drops that client, the same as a broadcast would.
func (c *Consumer) reply(client *client, payload []byte) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, ok := c.clients[client]; !ok {
		return
	}
	select {
	case client.send <- payload:
	default:
		c.removeClientLocked(client)
	}
}

func (c *Consumer) broadcastLocked(payload []byte) {
	if len(payload) == 0 {
		return
	}
	for client := range c.clients {
		select {
		case client.send <- payload:
		default:
			// A slow overlay must not stall the middle layer.
			c.removeClientLocked(client)
		}
	}
}

func (c *Consumer) removeClient(client *client) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.removeClientLocked(client)
}

func (c *Consumer) removeClientLocked(client *client) {
	if _, ok := c.clients[client]; !ok {
		return
	}
	delete(c.clients, client)
	close(client.send)
	_ = client.conn.Close()
}

func overlayConfig(cfg config.WebConfig, language string) OverlayConfig {
	return OverlayConfig{
		Enabled:          cfg.Enabled,
		Language:         language,
		Theme:            cfg.Theme,
		ShowPresent:      cfg.ShowPresent,
		FontSize:         cfg.FontSize,
		Animation:        cfg.Animation,
		Compact:          cfg.Compact,
		MaxMessages:      cfg.MaxMessages,
		Highlight:        cfg.Highlight.Enabled && highlightActive(cfg.Highlight.Rules),
		HighlightHistory: cfg.Highlight.History,
		CSSOverride:      config.SanitizeCSSOverride(cfg.CSSOverride),
	}
}

func trimMessages(messages []domain.Message, limit int) []domain.Message {
	if limit > 0 && len(messages) > limit {
		return messages[len(messages)-limit:]
	}
	return messages
}

func filterAllows(filters map[string]map[string]bool, platform string, kind domain.Kind) bool {
	if filters == nil {
		return true
	}
	byKind, ok := filters[platform]
	if !ok {
		return true
	}
	value, ok := byKind[string(kind)]
	if !ok {
		return true
	}
	return value
}

func sameFilters(a, b map[string]map[string]bool) bool {
	if len(a) != len(b) {
		return false
	}
	for platform, aKinds := range a {
		bKinds, ok := b[platform]
		if !ok || len(aKinds) != len(bKinds) {
			return false
		}
		for kind, value := range aKinds {
			if bValue, ok := bKinds[kind]; !ok || bValue != value {
				return false
			}
		}
	}
	return true
}

func sameHost(a, b string) bool {
	return equalFold(a, b)
}

func equalFold(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := 0; i < len(a); i++ {
		ca, cb := a[i], b[i]
		if ca >= 'A' && ca <= 'Z' {
			ca += 'a' - 'A'
		}
		if cb >= 'A' && cb <= 'Z' {
			cb += 'a' - 'A'
		}
		if ca != cb {
			return false
		}
	}
	return true
}
