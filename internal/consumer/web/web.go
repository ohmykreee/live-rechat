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
	"github.com/ohmykreee/live-rechat/internal/queuefile"
)

type Consumer struct {
	mu             sync.RWMutex
	cfg            config.WebConfig
	language       string
	logger         *slog.Logger
	history        []domain.Message
	historyLines   [][]byte
	historyBytes   int
	historyLog     *queuefile.Log
	highlights     []domain.Message
	highlightLines [][]byte
	highlightBytes int
	highlightLog   *queuefile.Log
	highlightRules []compiledHighlightRule
	highlightOn    bool
	presence       *PresenceTracker
	// Client registration and shutdown share mu: stopped closes the gate for
	// new clients, so Stop can wait for clientWG without racing an Add.
	clients     map[*client]struct{}
	clientLimit int
	clientWG    sync.WaitGroup
	stopped     bool
	accepted    uint64
	stop        chan struct{}
	stopOnce    sync.Once
	wg          sync.WaitGroup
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
	presenceExpireTick = 15 * time.Second
	defaultClientLimit = 32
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
	Present  int    `json:"present"`
}

func New(cfg config.WebConfig, logger *slog.Logger) *Consumer {
	if logger == nil {
		logger = slog.Default()
	}
	if cfg.WSClientLimit < 1 {
		// Loaded configs always pass validation; keep direct callers bounded
		// at the config default.
		cfg.WSClientLimit = defaultClientLimit
	}
	consumer := &Consumer{
		cfg:            cfg,
		logger:         logger,
		history:        []domain.Message{},
		highlights:     []domain.Message{},
		highlightRules: compileHighlightRules(cfg.Highlight.Rules),
		highlightOn:    cfg.Highlight.Enabled && highlightActive(cfg.Highlight.Rules),
		presence:       NewPresenceTracker(time.Duration(cfg.PresentTTLSeconds)*time.Second, cfg.PresentLimit),
		clients:        map[*client]struct{}{},
		clientLimit:    cfg.WSClientLimit,
		stop:           make(chan struct{}),
	}
	consumer.wg.Add(1)
	go consumer.presenceLoop()
	return consumer
}

// Stop ends the presence and persistence loops, closes every connected
// overlay and closes the queue logs. It is safe to call more than once.
func (c *Consumer) Stop() {
	c.stopOnce.Do(func() {
		close(c.stop)
		c.mu.Lock()
		c.stopped = true
		for client := range c.clients {
			c.removeClientLocked(client)
		}
		c.mu.Unlock()
		// Closing the connections unblocks the readers and closing the send
		// channels ends the writers. Registration is gated by the same lock
		// that set stopped, so no client can join while these loops drain.
		c.clientWG.Wait()
		c.wg.Wait()
		c.mu.Lock()
		// The persist loops have stopped, so apply any rewrite they would
		// otherwise have handled before closing the logs. A pending rewrite
		// after a retention shrink must not wait for a tick that never comes.
		if c.historyLog != nil {
			if rewrite, _ := c.historyLog.Flush(); rewrite {
				c.compactHistoryLocked()
			}
		}
		if c.highlightLog != nil {
			if rewrite, _ := c.highlightLog.Flush(); rewrite {
				c.compactHighlightsLocked()
			}
		}
		historyLog := c.historyLog
		highlightLog := c.highlightLog
		c.historyLog = nil
		c.highlightLog = nil
		c.historyLines = nil
		c.highlightLines = nil
		c.historyBytes = 0
		c.highlightBytes = 0
		c.mu.Unlock()
		if historyLog != nil {
			if err := historyLog.Close(); err != nil {
				c.logger.Warn("web queue log close failed", "error", err)
			}
		}
		if highlightLog != nil {
			if err := highlightLog.Close(); err != nil {
				c.logger.Warn("web highlight queue log close failed", "error", err)
			}
		}
	})
}

// SetLanguage changes the language sent to overlays. Existing mappings keep the
// names they were created with.
func (c *Consumer) SetLanguage(language string) {
	c.mu.Lock()
	c.language = language
	c.mu.Unlock()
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
		c.appendHistoryLocked(message)
		c.accepted++
		payload, _ := json.Marshal(map[string]any{"type": "message", "message": message})
		c.broadcastLocked(payload)
	}
	if c.highlightOn && highlightMatches(c.highlightRules, message) {
		c.appendHighlightLocked(message)
		highlightPayload, _ := json.Marshal(map[string]any{"type": "highlight", "message": message})
		c.broadcastLocked(highlightPayload)
	}
	c.mu.Unlock()
}

// QueueCleared drops the visible history, the highlight entries, the present
// list and the room metrics, and tells connected overlays to start from an
// empty list.
func (c *Consumer) QueueCleared() {
	c.mu.Lock()
	c.clearHistoryLocked()
	c.clearHighlightsLocked()
	c.presence.Clear()
	c.broadcastPresenceLocked()
	c.broadcastConfigLocked(true, true)
	c.mu.Unlock()
}

// ConsumePresence applies presence data forwarded by the middle layer. The
// consumer owns the present list: it decides when entries enter, refresh,
// expire or clear and how many are present.
func (c *Consumer) ConsumePresence(data domain.PresenceData) {
	c.mu.Lock()
	defer c.mu.Unlock()
	changed := false
	if data.Room != nil {
		changed = c.presence.UpdateStats(data.Platform, *data.Room)
	} else if data.Kind == domain.KindEnter || data.Kind == domain.KindMembership {
		label := data.User.RoleLabel
		if label == "" && data.Mapping != nil {
			label = data.Mapping.Name
		}
		changed = c.presence.Enter(data.Platform, data.User, data.Mapping, label)
	} else {
		changed = c.presence.Touch(data.Platform, data.User)
	}
	if changed {
		c.broadcastPresenceLocked()
	}
}

func (c *Consumer) presenceLoop() {
	defer c.wg.Done()
	ticker := time.NewTicker(presenceExpireTick)
	defer ticker.Stop()
	for {
		select {
		case <-c.stop:
			return
		case now := <-ticker.C:
			c.expirePresence(now)
		}
	}
}

func (c *Consumer) expirePresence(now time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.presence.Expire(now) {
		c.broadcastPresenceLocked()
	}
}

func (c *Consumer) broadcastPresenceLocked() {
	if !c.cfg.Enabled {
		return
	}
	payload, _ := json.Marshal(map[string]any{
		"type":    "presence",
		"present": c.presence.Snapshot(),
		"stats":   c.presence.Stats(),
	})
	c.broadcastLocked(payload)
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
	// clientLimit is intentionally not changed here: ws_client_limit only takes
	// effect on the next start, as the saved config tells the user.
	c.presence.Configure(time.Duration(cfg.PresentTTLSeconds)*time.Second, cfg.PresentLimit)
	c.highlightOn = cfg.Highlight.Enabled && highlightActive(cfg.Highlight.Rules)
	c.highlightRules = compileHighlightRules(cfg.Highlight.Rules)
	if reset {
		c.clearHistoryLocked()
	} else if c.historyLog != nil {
		if c.trimPersistedHistoryLocked(cfg.MaxMessages) {
			c.historyLog.RequestRewrite()
		}
	} else {
		c.history = trimMessages(c.history, cfg.MaxMessages)
	}
	if highlightReset {
		c.clearHighlightsLocked()
	} else if c.highlightLog != nil {
		if c.trimPersistedHighlightsLocked(cfg.Highlight.History) {
			c.highlightLog.RequestRewrite()
		}
	} else {
		c.highlights = trimMessages(c.highlights, cfg.Highlight.History)
	}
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
		payload["present"] = c.presence.Snapshot()
		payload["stats"] = c.presence.Stats()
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
		Present:  c.presence.Count(),
	}
}

func (c *Consumer) ServeWS(w http.ResponseWriter, r *http.Request) {
	c.mu.RLock()
	stopped := c.stopped
	limitReached := len(c.clients) >= c.clientLimit
	c.mu.RUnlock()
	if stopped {
		http.Error(w, "overlay websocket is unavailable: consumer stopped", http.StatusServiceUnavailable)
		return
	}
	if limitReached {
		http.Error(w, "overlay websocket client limit reached, close an unused overlay or raise consumers.web.ws_client_limit and restart", http.StatusServiceUnavailable)
		return
	}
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
	if c.stopped || len(c.clients) >= c.clientLimit {
		// Stop may have started, or another handshake may have taken the last
		// client slot, while this handshake was in flight. Registration shares
		// this lock with both checks, so this client is rejected here and never
		// becomes reachable.
		c.mu.Unlock()
		_ = conn.Close()
		return
	}
	c.clients[client] = struct{}{}
	c.clientWG.Add(2)
	snapshot := c.snapshotLocked()
	payload, err := json.Marshal(snapshot)
	if err == nil {
		// Queue the snapshot before releasing the lock so no live frame can
		// overtake it for this client.
		client.send <- payload
	}
	c.mu.Unlock()
	go c.writeLoop(client)
	c.readLoop(client)
}

func (c *Consumer) snapshotLocked() Snapshot {
	messages := make([]domain.Message, len(c.history))
	copy(messages, c.history)
	highlights := make([]domain.Message, len(c.highlights))
	copy(highlights, c.highlights)
	return Snapshot{
		Type:       "snapshot",
		Config:     overlayConfig(c.cfg, c.language),
		Messages:   messages,
		Highlights: highlights,
		Present:    c.presence.Snapshot(),
		Stats:      c.presence.Stats(),
	}
}

func (c *Consumer) readLoop(client *client) {
	defer c.clientWG.Done()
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
	defer c.clientWG.Done()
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
