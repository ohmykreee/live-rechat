package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"
)

type dgLabMock struct {
	conn   *websocket.Conn
	ops    atomic.Uint64
	frames atomic.Uint64
	closed atomic.Bool
}

func dialDGLabMock(webPort int, targetID string) (*dgLabMock, error) {
	url := fmt.Sprintf("ws://127.0.0.1:%d/dglab?tid=%s", webPort, targetID)
	dialer := *websocket.DefaultDialer
	dialer.HandshakeTimeout = 10 * time.Second
	conn, _, err := dialer.Dial(url, nil)
	if err != nil {
		return nil, fmt.Errorf("dial dglab mock: %w", err)
	}
	m := &dgLabMock{conn: conn}
	go m.readLoop()
	return m, nil
}

func (m *dgLabMock) readLoop() {
	for {
		_, payload, err := m.conn.ReadMessage()
		if err != nil {
			return
		}
		m.frames.Add(1)
		var envelope struct {
			Type string          `json:"type"`
			Data json.RawMessage `json:"data"`
		}
		if json.Unmarshal(payload, &envelope) != nil {
			continue
		}
		switch envelope.Type {
		case "controller_attached":
			snapshot := map[string]any{
				"type": "message",
				"data": map[string]any{
					"t": "ev", "ev": "devices.snapshot",
					"devices": []map[string]any{{
						"id": 0, "slotId": "bench-slot", "name": "Stress Coyote", "type": "COYOTE_030",
						"props":     map[string]any{"power": 80, "intensityA": 0, "intensityB": 0},
						"slotState": map[string]any{"hasDevice": true, "markLight": "yellow"},
					}},
				},
			}
			_ = m.conn.WriteJSON(snapshot)
		case "message":
			var inner struct {
				T string `json:"t"`
				M string `json:"m"`
			}
			if json.Unmarshal(envelope.Data, &inner) == nil && inner.T == "req" && inner.M == "device.op" {
				m.ops.Add(1)
			}
		}
	}
}

func (m *dgLabMock) close() {
	if m == nil || m.closed.Swap(true) {
		return
	}
	_ = m.conn.Close()
}

type wsClientGroup struct {
	conns     []*websocket.Conn
	frames    atomic.Uint64
	bytes     atomic.Uint64
	errors    atomic.Uint64
	connected atomic.Int64
	snapshots atomic.Uint64
	closing   atomic.Bool
}

func connectWSClients(webPort, count int) (*wsClientGroup, error) {
	group := &wsClientGroup{}
	if count <= 0 {
		return group, nil
	}
	url := fmt.Sprintf("ws://127.0.0.1:%d/overlay/ws", webPort)
	type outcome struct {
		conn *websocket.Conn
		err  error
	}
	results := make(chan outcome, count)
	gate := make(chan struct{}, 32)
	if count < 32 {
		gate = make(chan struct{}, count)
	}
	for index := 0; index < count; index++ {
		go func() {
			gate <- struct{}{}
			defer func() { <-gate }()
			dialer := *websocket.DefaultDialer
			dialer.HandshakeTimeout = 30 * time.Second
			conn, _, err := dialer.Dial(url, nil)
			results <- outcome{conn: conn, err: err}
		}()
	}
	for index := 0; index < count; index++ {
		result := <-results
		if result.err != nil {
			group.errors.Add(1)
			continue
		}
		group.conns = append(group.conns, result.conn)
		group.connected.Add(1)
		go group.readLoop(result.conn)
	}
	if len(group.conns) == 0 {
		return group, fmt.Errorf("no overlay websocket client connected")
	}
	return group, nil
}

func (g *wsClientGroup) readLoop(conn *websocket.Conn) {
	for {
		_, payload, err := conn.ReadMessage()
		if err != nil {
			if !g.closing.Load() {
				g.errors.Add(1)
			}
			return
		}
		g.frames.Add(1)
		g.bytes.Add(uint64(len(payload)))
		if bytes.HasPrefix(payload, []byte(`{"type":"snapshot"`)) {
			g.snapshots.Add(1)
		}
	}
}

func (g *wsClientGroup) waitSnapshots(timeout time.Duration) error {
	if g == nil || len(g.conns) == 0 {
		return nil
	}
	deadline := time.Now().Add(timeout)
	expected := uint64(len(g.conns))
	for time.Now().Before(deadline) {
		if g.snapshots.Load() >= expected {
			// Let the server-side writer return to its idle select after the
			// snapshot write. This prevents measurement startup from racing a
			// still-draining snapshot frame.
			time.Sleep(200 * time.Millisecond)
			return nil
		}
		time.Sleep(20 * time.Millisecond)
	}
	return fmt.Errorf("only %d of %d overlay snapshots arrived", g.snapshots.Load(), expected)
}

func (g *wsClientGroup) close() {
	if g == nil || !g.closing.CompareAndSwap(false, true) {
		return
	}
	for _, conn := range g.conns {
		_ = conn.Close()
	}
}

// WaitConnected waits until the server reports the expected number of clients.
func waitConnected(control *controlClient, expected int, timeout time.Duration) (int, error) {
	deadline := time.Now().Add(timeout)
	last := 0
	for time.Now().Before(deadline) {
		st, err := control.getState(true)
		if err == nil && st.Web != nil {
			last = st.Web.Clients
			if last >= expected {
				return last, nil
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
	return last, fmt.Errorf("only %d of %d overlay websocket clients registered", last, expected)
}

type runClients struct {
	ws   *wsClientGroup
	dg   *dgLabMock
	mu   sync.Mutex
	once sync.Once
}

func (c *runClients) close() {
	c.once.Do(func() {
		c.mu.Lock()
		defer c.mu.Unlock()
		if c.ws != nil {
			c.ws.close()
		}
		if c.dg != nil {
			c.dg.close()
		}
	})
}
