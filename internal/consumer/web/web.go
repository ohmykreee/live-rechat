// Package web implements the browser overlay consumer and its WebSocket hub.
package web

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"net/url"
	"sync"
	"time"

	"github.com/gorilla/websocket"

	"ohmykreee/live-rechat/internal/config"
	"ohmykreee/live-rechat/internal/domain"
)

type Consumer struct {
	mu       sync.RWMutex
	cfg      config.WebConfig
	logger   *slog.Logger
	history  []domain.Message
	present  []domain.Present
	clients  map[*client]struct{}
	accepted uint64
}

type client struct {
	conn *websocket.Conn
	send chan []byte
}

type OverlayConfig struct {
	Enabled     bool `json:"enabled"`
	ShowPresent bool `json:"show_present"`
	FontSize    int  `json:"font_size"`
	Animation   bool `json:"animation"`
	Compact     bool `json:"compact"`
	MaxMessages int  `json:"max_messages"`
}

type Snapshot struct {
	Type     string           `json:"type"`
	Config   OverlayConfig    `json:"config"`
	Messages []domain.Message `json:"messages"`
	Present  []domain.Present `json:"present"`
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
		cfg:     cfg,
		logger:  logger,
		history: []domain.Message{},
		present: []domain.Present{},
		clients: map[*client]struct{}{},
	}
}

func (c *Consumer) Consume(message domain.Message) {
	c.mu.Lock()
	if !c.cfg.Enabled {
		c.mu.Unlock()
		return
	}
	if !filterAllows(c.cfg.Filters, message.Platform, message.Kind) {
		c.mu.Unlock()
		return
	}
	c.history = append(c.history, message)
	if max := c.cfg.MaxMessages; max > 0 && len(c.history) > max {
		c.history = c.history[len(c.history)-max:]
	}
	c.accepted++
	payload, _ := json.Marshal(map[string]any{"type": "message", "message": message})
	c.broadcastLocked(payload)
	c.mu.Unlock()
}

func (c *Consumer) PresenceChanged(present []domain.Present) {
	c.mu.Lock()
	c.present = present
	enabled := c.cfg.Enabled
	if enabled {
		payload, _ := json.Marshal(map[string]any{"type": "presence", "present": present})
		c.broadcastLocked(payload)
	}
	c.mu.Unlock()
}

// Apply changes filters and appearance. Filter changes clear stale history so
// the visible overlay always matches the current configuration.
func (c *Consumer) Apply(cfg config.WebConfig) {
	c.mu.Lock()
	previous := c.cfg
	reset := !previous.Enabled && cfg.Enabled || !sameFilters(previous.Filters, cfg.Filters)
	c.cfg = cfg
	if reset {
		c.history = []domain.Message{}
	}
	if max := cfg.MaxMessages; max > 0 && len(c.history) > max {
		c.history = c.history[len(c.history)-max:]
	}
	overlayConfig := overlayConfig(cfg)
	var payload []byte
	if cfg.Enabled {
		payload, _ = json.Marshal(map[string]any{
			"type":    "config",
			"config":  overlayConfig,
			"reset":   reset,
			"present": c.present,
		})
	} else {
		payload, _ = json.Marshal(map[string]any{
			"type":   "config",
			"config": overlayConfig,
			"reset":  reset,
		})
	}
	c.broadcastLocked(payload)
	c.mu.Unlock()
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
	present := make([]domain.Present, len(c.present))
	copy(present, c.present)
	return Snapshot{
		Type:     "snapshot",
		Config:   overlayConfig(c.cfg),
		Messages: messages,
		Present:  present,
	}
}

func (c *Consumer) readLoop(client *client) {
	defer c.removeClient(client)
	_ = client.conn.SetReadDeadline(time.Now().Add(70 * time.Second))
	client.conn.SetPongHandler(func(string) error {
		return client.conn.SetReadDeadline(time.Now().Add(70 * time.Second))
	})
	for {
		if _, _, err := client.conn.ReadMessage(); err != nil {
			return
		}
		_ = client.conn.SetReadDeadline(time.Now().Add(70 * time.Second))
	}
}

func (c *Consumer) writeLoop(client *client) {
	ticker := time.NewTicker(25 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case payload, ok := <-client.send:
			if !ok {
				return
			}
			_ = client.conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
			if err := client.conn.WriteMessage(websocket.TextMessage, payload); err != nil {
				c.removeClient(client)
				return
			}
		case <-ticker.C:
			_ = client.conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
			if err := client.conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				c.removeClient(client)
				return
			}
		}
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

func overlayConfig(cfg config.WebConfig) OverlayConfig {
	return OverlayConfig{
		Enabled:     cfg.Enabled,
		ShowPresent: cfg.ShowPresent,
		FontSize:    cfg.FontSize,
		Animation:   cfg.Animation,
		Compact:     cfg.Compact,
		MaxMessages: cfg.MaxMessages,
	}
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
