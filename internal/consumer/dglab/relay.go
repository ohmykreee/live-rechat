package dglab

import (
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"
)

// The DG-LAB 4 socket protocol uses a small outer frame type around RPC
// requests. The program is the controller: it sends device operations and
// reads device events from the paired app.

type messageFrame struct {
	Type     string `json:"type"`
	ClientID string `json:"clientId,omitempty"`
	Data     any    `json:"data,omitempty"`
	TS       int64  `json:"ts,omitempty"`
}

type rpcRequest struct {
	Type   string   `json:"t"`
	ReqID  string   `json:"reqId"`
	Method string   `json:"m"`
	Data   deviceOp `json:"data"`
}

type devicesRequest struct {
	Type   string `json:"t"`
	ReqID  string `json:"reqId"`
	Method string `json:"m"`
}

type deviceOp struct {
	Slot     string `json:"s"`
	Type     int    `json:"t"`
	Channel  int    `json:"c"`
	Priority int    `json:"p,omitempty"`
	Duration int    `json:"d,omitempty"`
	Value    any    `json:"v,omitempty"`
}

type incomingFrame struct {
	Type string          `json:"type"`
	Data json.RawMessage `json:"data"`
}

type appMessage struct {
	Type    string          `json:"t"`
	ReqID   string          `json:"reqId"`
	Method  string          `json:"m"`
	Error   string          `json:"error"`
	Result  json.RawMessage `json:"result"`
	Event   string          `json:"ev"`
	Action  *int            `json:"action"`
	Devices []deviceInfo    `json:"devices"`
	Added   []deviceInfo    `json:"added"`
	Removed []string        `json:"removed"`
	Slots   []slotPatch     `json:"slots"`
}

type deviceInfo struct {
	ID        int            `json:"id"`
	SlotID    string         `json:"slotId"`
	Name      string         `json:"name"`
	Type      string         `json:"type"`
	Props     map[string]any `json:"props"`
	SlotState map[string]any `json:"slotState"`
}

type slotPatch struct {
	SlotID    string         `json:"slotId"`
	Props     map[string]any `json:"props"`
	SlotState map[string]any `json:"slotState"`
}

func (d deviceInfo) connected() bool {
	if value, ok := d.SlotState["hasDevice"].(bool); ok {
		return value
	}
	return true
}

type appClient struct {
	id                  string
	seq                 int
	consumer            *Consumer
	conn                *websocket.Conn
	wake                chan struct{}
	outboxMu            sync.Mutex
	outbox              []outboundFrame
	pong                chan struct{}
	done                chan struct{}
	closeOnce           sync.Once
	pongSeq             atomic.Uint64
	operationGeneration atomic.Uint64
}

// outboundFrame is one queued WebSocket frame. Only message-triggered device
// operations are tagged, so clearing pending operations leaves protocol frames
// such as hello, pongs and device refreshes on the same queue untouched.
type outboundFrame struct {
	payload    []byte
	operation  bool
	generation uint64
	ruleID     string
}

func (a *appClient) close() {
	a.closeOnce.Do(func() {
		close(a.done)
		_ = a.conn.Close()
	})
}

func (a *appClient) enqueue(payload []byte) error {
	return a.enqueueFrame(outboundFrame{payload: payload})
}

func (a *appClient) enqueueOperation(ruleID string, payload []byte) error {
	return a.enqueueFrame(outboundFrame{
		payload:    payload,
		operation:  true,
		generation: a.operationGeneration.Load(),
		ruleID:     ruleID,
	})
}

func (a *appClient) enqueueFrame(frame outboundFrame) error {
	select {
	case <-a.done:
		return errors.New("dglab app disconnected")
	default:
	}
	a.outboxMu.Lock()
	if len(a.outbox) >= actionQueueSize {
		a.outboxMu.Unlock()
		return errors.New("dglab app is busy, event skipped")
	}
	a.outbox = append(a.outbox, frame)
	a.outboxMu.Unlock()
	select {
	case a.wake <- struct{}{}:
	default:
	}
	return nil
}

func (a *appClient) dequeueFrame() (outboundFrame, bool) {
	a.outboxMu.Lock()
	defer a.outboxMu.Unlock()
	if len(a.outbox) == 0 {
		return outboundFrame{}, false
	}
	frame := a.outbox[0]
	copy(a.outbox, a.outbox[1:])
	a.outbox[len(a.outbox)-1] = outboundFrame{}
	a.outbox = a.outbox[:len(a.outbox)-1]
	return frame, true
}

// clearPendingOperations removes queued device operations and invalidates any
// operation the writer has already taken. Protocol frames stay queued and the
// freed operation slots are immediately available to new events.
func (a *appClient) clearPendingOperations() {
	a.operationGeneration.Add(1)
	a.outboxMu.Lock()
	kept := a.outbox[:0]
	for _, frame := range a.outbox {
		if !frame.operation {
			kept = append(kept, frame)
		}
	}
	for i := len(kept); i < len(a.outbox); i++ {
		a.outbox[i] = outboundFrame{}
	}
	a.outbox = kept
	a.outboxMu.Unlock()
}

func (a *appClient) currentFrame(frame outboundFrame) bool {
	return !frame.operation || frame.generation == a.operationGeneration.Load()
}

func (a *appClient) frameAllowed(frame outboundFrame) bool {
	if !a.currentFrame(frame) {
		return false
	}
	return !frame.operation || (a.consumer != nil && a.consumer.ruleEnabled(frame.ruleID))
}

func (a *appClient) run() {
	defer a.consumer.removeClient(a)
	a.conn.SetPongHandler(func(string) error {
		a.notePong()
		return nil
	})
	go a.writeLoop()
	_ = a.enqueue(mustMarshal(messageFrame{Type: "hello", ClientID: a.id}))
	_ = a.enqueue(mustMarshal(messageFrame{Type: "controller_attached", ClientID: a.consumer.targetID}))
	a.consumer.requestDevices(a)
	for {
		_, payload, err := a.conn.ReadMessage()
		if err != nil {
			return
		}
		a.consumer.handleFrame(a, payload)
	}
}

func (a *appClient) writeLoop() {
	heartbeat := time.NewTicker(heartbeatEvery)
	defer heartbeat.Stop()
	ping := time.NewTicker(wsPingEvery)
	defer ping.Stop()
	missed := 0
	for {
		select {
		case <-a.done:
			return
		case <-a.pong:
			missed = 0
		case <-a.wake:
			for {
				frame, ok := a.dequeueFrame()
				if !ok {
					break
				}
				if !a.frameAllowed(frame) {
					continue
				}
				_ = a.conn.SetWriteDeadline(time.Now().Add(writeTimeout))
				if err := a.conn.WriteMessage(websocket.TextMessage, frame.payload); err != nil {
					a.close()
					return
				}
			}
		case <-heartbeat.C:
			_ = a.conn.SetWriteDeadline(time.Now().Add(writeTimeout))
			if err := a.conn.WriteMessage(websocket.TextMessage, heartbeatFrame); err != nil {
				a.close()
				return
			}
		case <-ping.C:
			if missed >= maxMissedPongs {
				a.close()
				return
			}
			if err := a.conn.WriteControl(websocket.PingMessage, nil, time.Now().Add(writeTimeout)); err != nil {
				a.close()
				return
			}
			missed++
		}
	}
}

func (a *appClient) notePong() {
	a.pongSeq.Add(1)
	select {
	case a.pong <- struct{}{}:
	default:
	}
}

func (a *appClient) isClosed() bool {
	select {
	case <-a.done:
		return true
	default:
		return false
	}
}

// probe sends a ping and reports whether the app answered it. A pong received
// after probe starts counts, including one answering the periodic ping.
func (a *appClient) probe(timeout time.Duration) bool {
	if a.isClosed() {
		return false
	}
	// Count pongs rather than comparing timestamps: the system clock can have
	// coarse granularity, and a pong in the same tick as the probe would look
	// older than the probe start.
	before := a.pongSeq.Load()
	if err := a.conn.WriteControl(websocket.PingMessage, []byte("probe"), time.Now().Add(writeTimeout)); err != nil {
		return false
	}
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if a.isClosed() {
			return false
		}
		if a.pongSeq.Load() != before {
			return true
		}
		time.Sleep(20 * time.Millisecond)
	}
	return false
}

var heartbeatFrame = []byte(`{"type":"heartbeat"}`)

func (c *Consumer) requestDevices(client *appClient) {
	request := devicesRequest{Type: "req", ReqID: fmt.Sprintf("lr-devices-%d", c.requestCounter.Add(1)), Method: "devices.get"}
	payload := messageFrame{Type: "message", ClientID: client.id, Data: request}
	if err := client.enqueue(mustMarshal(payload)); err != nil {
		c.logger.Debug("dglab device request not sent", "error", err)
	}
}

func (c *Consumer) handleFrame(client *appClient, payload []byte) {
	var frame incomingFrame
	if err := json.Unmarshal(payload, &frame); err != nil {
		return
	}
	switch frame.Type {
	case "ping":
		// The app may probe the relay; answer with the server-level pong frame.
		_ = client.enqueue(mustMarshal(messageFrame{Type: "pong", TS: time.Now().UnixMilli()}))
	case "message":
		c.handleMessage(client, frame.Data)
	}
}

func (c *Consumer) handleMessage(client *appClient, raw json.RawMessage) {
	var message appMessage
	if err := json.Unmarshal(raw, &message); err != nil {
		return
	}
	switch message.Type {
	case "ev":
		c.handleEvent(client, message)
	case "resp":
		if message.Error != "" {
			c.logger.Debug("dglab app request failed", "method", message.Method, "error", message.Error)
			return
		}
		c.handleResponse(client, message)
	}
}

func (c *Consumer) handleEvent(client *appClient, message appMessage) {
	switch message.Event {
	case "devices.snapshot":
		c.replaceDevices(client.id, message.Devices)
	case "devices.patch":
		c.patchDevices(client.id, message.Added, message.Removed)
	case "slots.patch":
		c.patchSlots(client.id, message.Slots)
	case "custom.action":
		if message.Action != nil {
			c.logger.Debug("dglab app action", "action", *message.Action)
		}
	}
}

func (c *Consumer) handleResponse(client *appClient, message appMessage) {
	if len(message.Result) == 0 {
		return
	}
	var result struct {
		Devices []deviceInfo `json:"devices"`
	}
	if err := json.Unmarshal(message.Result, &result); err != nil {
		return
	}
	if result.Devices != nil {
		c.replaceDevices(client.id, result.Devices)
	}
}

func (c *Consumer) replaceDevices(clientID string, devices []deviceInfo) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for key, record := range c.devices {
		if record.clientID == clientID {
			delete(c.devices, key)
		}
	}
	c.addDevicesLocked(clientID, devices)
	c.deviceRevision.Add(1)
}

func (c *Consumer) patchDevices(clientID string, added []deviceInfo, removed []string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, slot := range removed {
		delete(c.devices, deviceKey(clientID, slot))
	}
	c.addDevicesLocked(clientID, added)
	c.deviceRevision.Add(1)
}

// addDevicesLocked stores a device report while keeping each app connection
// within its device quota. Existing slots can always be updated; new entries
// beyond the quota are ignored. The caller must hold c.mu.
func (c *Consumer) addDevicesLocked(clientID string, devices []deviceInfo) {
	count := 0
	for _, record := range c.devices {
		if record.clientID == clientID {
			count++
		}
	}
	for _, device := range devices {
		if device.SlotID == "" {
			continue
		}
		key := deviceKey(clientID, device.SlotID)
		if _, exists := c.devices[key]; !exists {
			if count >= clientDeviceHardLimit {
				continue
			}
			count++
		}
		c.devices[key] = deviceRecord{clientID: clientID, info: limitDeviceInfo(device)}
	}
}

func (c *Consumer) patchSlots(clientID string, patches []slotPatch) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, patch := range patches {
		key := deviceKey(clientID, patch.SlotID)
		record, ok := c.devices[key]
		if !ok {
			continue
		}
		record.info.Props = mergeValues(record.info.Props, patch.Props)
		record.info.SlotState = mergeValues(record.info.SlotState, patch.SlotState)
		c.devices[key] = record
	}
	c.deviceRevision.Add(1)
}

func mergeValues(base, patch map[string]any) map[string]any {
	if len(patch) == 0 {
		return base
	}
	capacity := len(base) + len(patch)
	if capacity > deviceStateKeyHardLimit {
		capacity = deviceStateKeyHardLimit
	}
	merged := make(map[string]any, capacity)
	for key, value := range base {
		merged[key] = value
	}
	for key, value := range patch {
		if _, exists := merged[key]; !exists && len(merged) >= deviceStateKeyHardLimit {
			continue
		}
		merged[key] = value
	}
	if len(merged) > deviceStateKeyHardLimit {
		merged = limitDeviceMap(merged)
	}
	return merged
}

// deviceStateKeyHardLimit bounds the props and slotState maps retained per
// device. Patches may still update known keys but cannot grow a map past it.
const deviceStateKeyHardLimit = 128

func limitDeviceInfo(info deviceInfo) deviceInfo {
	info.Props = limitDeviceMap(info.Props)
	info.SlotState = limitDeviceMap(info.SlotState)
	return info
}

func limitDeviceMap(values map[string]any) map[string]any {
	if len(values) <= deviceStateKeyHardLimit {
		return values
	}
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	limited := make(map[string]any, deviceStateKeyHardLimit)
	for _, key := range keys[:deviceStateKeyHardLimit] {
		limited[key] = values[key]
	}
	return limited
}

func mustMarshal(value any) []byte {
	payload, err := json.Marshal(value)
	if err != nil {
		return []byte("{}")
	}
	return payload
}
