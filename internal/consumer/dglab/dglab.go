// Package dglab controls a Coyote device through the DG-LAB 4 socket protocol.
// The program hosts the V4 WebSocket endpoint itself, so the app pairs over the
// LAN and no relay server or cloud service is involved.
package dglab

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"

	"github.com/ohmykreee/live-rechat/internal/config"
	"github.com/ohmykreee/live-rechat/internal/domain"
	"github.com/ohmykreee/live-rechat/internal/matcher"
)

const (
	// actionQueueSize bounds per-app pending frames. Pulse requests stay well
	// below one kilobyte and the app acknowledges them as tasks, so a small
	// queue is enough to absorb a burst without blocking the middle layer.
	actionQueueSize = 32
	heartbeatEvery  = 30 * time.Second
	// The official V4 relay pings every 10 seconds and terminates a connection
	// after three missed pongs. The app has no explicit exit frame, so this is
	// how a killed or unreachable app stops looking connected.
	wsPingEvery    = 10 * time.Second
	maxMissedPongs = 3
	probeTimeout   = 900 * time.Millisecond
	writeTimeout   = 10 * time.Second

	// Hard limits mirror the presence tracker: they are internal and far above
	// a normal local DG-LAB setup. The official app brings at most four devices
	// per connection; this device quota leaves room for well-behaved
	// non-standard clients without letting a malicious one exhaust resources.
	// Excess app connections are rejected and excess device entries are ignored
	// so malformed or repeated reports cannot grow retained state without
	// bound.
	clientHardLimit       = 64
	clientDeviceHardLimit = 16

	opAppendPulse      = 0
	opSetTempIntensity = 4
	// opPriorityNormal is the app's default priority for queued tasks.
	opPriorityNormal = 1
)

type Consumer struct {
	logger *slog.Logger

	mu            sync.RWMutex
	cfg           config.DGLabConfig
	rules         []compiledRule
	enabled       bool
	targetID      string
	clients       map[string]*appClient
	clientCounter uint64
	devices       map[string]deviceRecord
	status        Status

	requestCounter atomic.Uint64
	deviceRevision atomic.Uint64
}

type compiledRule struct {
	config.DGLabRule
	match     matcher.Rule
	channel   int
	frames    []string
	duration  int
	intensity int
}

type deviceRecord struct {
	clientID string
	info     deviceInfo
}

// deviceKey scopes a device to the app connection that reported it. Two apps
// may expose the same slot id, so the slot alone is not a unique key.
func deviceKey(clientID, slotID string) string {
	return clientID + "|" + slotID
}

// Device is the device state shown on the configuration page.
type Device struct {
	SlotID string `json:"slot_id"`
	Name   string `json:"name"`
	Type   string `json:"type"`
	// ClientSeq is the 1-based order in which the app client attached. It
	// distinguishes devices that come from different app connections.
	ClientSeq int `json:"client_seq"`
	// DeviceIndex is the 1-based device order inside its app connection, so
	// identical device names can still be told apart.
	DeviceIndex int  `json:"device_index"`
	Battery     int  `json:"battery"`
	IntensityA  int  `json:"intensity_a"`
	IntensityB  int  `json:"intensity_b"`
	Connected   bool `json:"connected"`
	// Supported is false for devices this build cannot control. They stay in
	// the connected list so the page can explain why they are not selectable.
	Supported bool `json:"supported"`
}

// Status is shown on the configuration page and in diagnostics.
type Status struct {
	Enabled    bool      `json:"enabled"`
	Rules      int       `json:"rules"`
	Paired     int       `json:"paired"`
	Devices    []Device  `json:"devices"`
	Sent       uint64    `json:"sent"`
	Missed     uint64    `json:"missed"`
	LastSentAt time.Time `json:"last_sent_at,omitempty"`
	LastError  string    `json:"last_error,omitempty"`
}

var (
	errNotEnabled = errors.New("dglab control is not enabled, enable and save it first")
	errNoDevice   = errors.New("no coyote device is connected, pair the app and keep it open")
)

// New creates the consumer and its pairing id. The id stays stable until the
// process exits so an already paired phone keeps working after a config save.
func New(cfg config.DGLabConfig, logger *slog.Logger) *Consumer {
	if logger == nil {
		logger = slog.Default()
	}
	c := &Consumer{
		logger:   logger,
		targetID: newID(16),
		clients:  map[string]*appClient{},
		devices:  map[string]deviceRecord{},
	}
	if err := c.Apply(cfg); err != nil {
		c.logger.Warn("dglab config not applied", "error", err)
		c.mu.Lock()
		c.status.LastError = err.Error()
		c.mu.Unlock()
	}
	return c
}

// Apply compiles the rules. An invalid rule keeps the previous set so the
// consumer never runs with a partially valid configuration.
func (c *Consumer) Apply(cfg config.DGLabConfig) error {
	rules, err := compileRules(cfg)
	if err != nil {
		return err
	}
	c.mu.Lock()
	c.cfg = cfg
	c.rules = rules
	c.enabled = cfg.Enabled
	c.status.Enabled = cfg.Enabled
	c.status.Rules = len(rules)
	c.mu.Unlock()
	if !cfg.Enabled {
		c.closeClients()
	}
	return nil
}

// Stop disables the consumer and closes every paired app connection.
func (c *Consumer) Stop() {
	c.mu.Lock()
	c.enabled = false
	c.status.Enabled = false
	c.mu.Unlock()
	c.closeClients()
}

// TargetID is the pairing id the app passes back as the tid query parameter.
func (c *Consumer) TargetID() string { return c.targetID }

func (c *Consumer) isEnabled() bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.enabled
}

func (c *Consumer) ruleEnabled(ruleID string) bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if !c.enabled {
		return false
	}
	for _, rule := range c.rules {
		if rule.ID == ruleID && rule.Enabled {
			return true
		}
	}
	return false
}

// ServeWS accepts one DG-LAB app connection. Only a client that knows the
// current pairing id is attached; unknown ids get the documented
// controller_not_found response before the upgrade.
func (c *Consumer) ServeWS(w http.ResponseWriter, r *http.Request) {
	if !c.isEnabled() {
		http.Error(w, "dglab control is not enabled", http.StatusNotFound)
		return
	}
	tid := r.URL.Query().Get("tid")
	if subtle.ConstantTimeCompare([]byte(tid), []byte(c.targetID)) != 1 {
		http.Error(w, "controller_not_found", http.StatusNotFound)
		return
	}
	c.mu.RLock()
	atLimit := len(c.clients) >= clientHardLimit
	c.mu.RUnlock()
	if atLimit {
		http.Error(w, "dglab app connection limit reached, close an unused app connection and retry", http.StatusServiceUnavailable)
		return
	}
	upgrader := websocket.Upgrader{
		ReadBufferSize:  4096,
		WriteBufferSize: 4096,
		// The pairing id authorizes the connection; the app is a native client
		// that sends no usable Origin, and a LAN page cannot guess the id.
		CheckOrigin: func(*http.Request) bool { return true },
	}
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	conn.SetReadLimit(1 << 20)
	client := &appClient{
		id:       "app-" + newID(6),
		consumer: c,
		conn:     conn,
		wake:     make(chan struct{}, 1),
		pong:     make(chan struct{}, 1),
		done:     make(chan struct{}),
	}
	if !c.addClient(client) {
		_ = conn.Close()
		return
	}
	client.run()
}

// Consume matches a mapped message against the configured rules.
func (c *Consumer) Consume(message domain.Message) {
	c.mu.RLock()
	enabled := c.enabled
	rules := append([]compiledRule(nil), c.rules...)
	c.mu.RUnlock()
	if !enabled {
		return
	}
	// Rules are ordered by priority. The first match owns the event, matching
	// OSC and webhook, so one message never fires two device actions.
	for _, rule := range rules {
		if !rule.Enabled || !rule.match.Match(message) {
			continue
		}
		if err := c.fire(rule); err != nil {
			c.recordMiss(err)
		}
		return
	}
}

// QueueCleared drops device operations that have not been written yet. Already
// sent tasks and the app connection stay as they are, including protocol frames
// waiting on the same write queue.
func (c *Consumer) QueueCleared() {
	c.mu.RLock()
	clients := make([]*appClient, 0, len(c.clients))
	for _, client := range c.clients {
		clients = append(clients, client)
	}
	c.mu.RUnlock()
	for _, client := range clients {
		client.clearPendingOperations()
	}
}

// Snapshot returns diagnostics for the configuration page.
func (c *Consumer) Snapshot() Status {
	c.mu.RLock()
	defer c.mu.RUnlock()
	status := c.status
	status.Paired = len(c.clients)
	status.Devices = c.devicesLocked()
	return status
}

// Test fires one rule without a live event so a paired device can be checked
// before going live. It reports actionable errors back to the page.
func (c *Consumer) Test(ruleID string) error {
	c.mu.RLock()
	enabled := c.enabled
	var selected *compiledRule
	for i := range c.rules {
		if c.rules[i].ID == ruleID {
			rule := c.rules[i]
			selected = &rule
			break
		}
	}
	c.mu.RUnlock()
	if selected == nil {
		return errors.New("dglab rule not found, save the configuration and try again")
	}
	if !selected.Enabled {
		return errors.New("dglab rule is disabled; enable and save it first")
	}
	if !enabled {
		return errNotEnabled
	}
	return c.fire(*selected)
}

// fire resolves the target device, builds the device operations and queues them
// for the app. Both live events and manual tests go through here.
func (c *Consumer) fire(rule compiledRule) error {
	c.mu.RLock()
	maxIntensity := c.cfg.MaxIntensity
	targets := c.selectDevicesLocked(rule.DeviceSlots)
	// The limit covers the final output: the app's base intensity plus the
	// temporary boost. Use the highest reported base so every selected device
	// stays within the limit, and never let a saturated channel add more.
	baseIntensity := 0
	for _, target := range targets {
		if value := channelIntensity(target.info, rule.channel); value > baseIntensity {
			baseIntensity = value
		}
	}
	allowed := maxIntensity - baseIntensity
	if allowed < 0 {
		allowed = 0
	}
	intensity := rule.intensity
	if intensity > allowed {
		intensity = allowed
	}
	c.mu.RUnlock()
	if len(targets) == 0 {
		if len(rule.DeviceSlots) > 0 {
			return fmt.Errorf("the devices selected by rule \"%s\" are not connected or are not supported, connect a Coyote device and try again", rule.Name)
		}
		return errNoDevice
	}
	if len(rule.frames) == 0 && rule.intensity == 0 {
		return errors.New("dglab rule has neither a waveform nor an intensity change")
	}
	if len(rule.frames) == 0 && intensity == 0 {
		return fmt.Errorf("the channel is already at or above the %d intensity limit, no temporary boost was applied", maxIntensity)
	}
	for _, target := range targets {
		ops := make([]deviceOp, 0, 2)
		if len(rule.frames) > 0 {
			ops = append(ops, deviceOp{
				Slot: target.info.SlotID, Type: opAppendPulse, Channel: rule.channel,
				Priority: opPriorityNormal, Duration: rule.duration, Value: rule.frames,
			})
		}
		if intensity > 0 {
			ops = append(ops, deviceOp{
				Slot: target.info.SlotID, Type: opSetTempIntensity, Channel: rule.channel,
				Priority: opPriorityNormal, Duration: rule.duration, Value: intensity,
			})
		}
		for _, op := range ops {
			if err := c.sendOperation(target.clientID, op, rule.ID); err != nil {
				return err
			}
		}
	}
	c.mu.Lock()
	c.status.Sent++
	c.status.LastSentAt = time.Now()
	c.status.LastError = ""
	c.mu.Unlock()
	return nil
}

func (c *Consumer) sendOperation(clientID string, op deviceOp, ruleID string) error {
	c.mu.RLock()
	client := c.clients[clientID]
	c.mu.RUnlock()
	if client == nil {
		return errNoDevice
	}
	request := rpcRequest{
		Type:   "req",
		ReqID:  fmt.Sprintf("lr-%d", c.requestCounter.Add(1)),
		Method: "device.op",
		Data:   op,
	}
	payload := messageFrame{Type: "message", ClientID: clientID, Data: request}
	raw, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("build dglab request: %w", err)
	}
	if err := client.enqueueOperation(ruleID, raw); err != nil {
		return err
	}
	return nil
}

// RefreshDevices asks every paired app for its current device list and waits
// briefly for a response so the page can show fresh data right away.
func (c *Consumer) RefreshDevices() int {
	c.mu.RLock()
	clients := make([]*appClient, 0, len(c.clients))
	for _, client := range c.clients {
		clients = append(clients, client)
	}
	c.mu.RUnlock()
	if len(clients) == 0 {
		return 0
	}
	// Probe each connection first: the app can disappear without a close frame
	// (phone sleep, process kill), and the stored device list would otherwise
	// keep looking connected until the periodic ping gives up.
	alive := make([]*appClient, 0, len(clients))
	for _, client := range clients {
		if client.probe(probeTimeout) {
			alive = append(alive, client)
		} else {
			client.close()
		}
	}
	for _, client := range clients {
		if client.isClosed() {
			c.waitClientGone(client, 300*time.Millisecond)
		}
	}
	before := c.deviceRevision.Load()
	for _, client := range alive {
		if !client.isClosed() {
			c.requestDevices(client)
		}
	}
	deadline := time.Now().Add(400 * time.Millisecond)
	for time.Now().Before(deadline) {
		if c.deviceRevision.Load() != before {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	c.mu.RLock()
	count := len(c.clients)
	c.mu.RUnlock()
	return count
}

func (c *Consumer) waitClientGone(client *appClient, timeout time.Duration) {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		c.mu.RLock()
		_, exists := c.clients[client.id]
		c.mu.RUnlock()
		if !exists {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func (c *Consumer) recordMiss(err error) {
	c.mu.Lock()
	c.status.Missed++
	c.status.LastError = err.Error()
	c.mu.Unlock()
	c.logger.Debug("dglab trigger skipped", "error", err)
}

// selectDevicesLocked resolves the devices a rule should trigger. Empty slots
// mean the first connected Coyote; otherwise every selected device that is
// currently connected is used, and an unavailable selection never falls back to
// a different device.
func (c *Consumer) selectDevicesLocked(slots []string) []deviceRecord {
	records := c.sortedRecordsLocked()
	if len(slots) == 0 {
		for _, record := range records {
			if record.info.connected() && supportedDeviceType(record.info.Type) {
				return []deviceRecord{record}
			}
		}
		return nil
	}
	wanted := make(map[string]bool, len(slots))
	for _, slot := range slots {
		wanted[slot] = true
	}
	selected := make([]deviceRecord, 0, len(slots))
	seen := make(map[string]bool, len(slots))
	for _, record := range records {
		if !record.info.connected() || !wanted[record.info.SlotID] || seen[record.info.SlotID] || !supportedDeviceType(record.info.Type) {
			continue
		}
		seen[record.info.SlotID] = true
		selected = append(selected, record)
	}
	return selected
}

// sortedRecordsLocked returns devices in a stable order so target selection
// does not depend on map iteration order.
func (c *Consumer) sortedRecordsLocked() []deviceRecord {
	records := make([]deviceRecord, 0, len(c.devices))
	for _, record := range c.devices {
		records = append(records, record)
	}
	sort.Slice(records, func(i, j int) bool {
		if records[i].info.SlotID != records[j].info.SlotID {
			return records[i].info.SlotID < records[j].info.SlotID
		}
		return records[i].clientID < records[j].clientID
	})
	return records
}

func (c *Consumer) devicesLocked() []Device {
	records := c.sortedRecordsLocked()
	devices := make([]Device, 0, len(records))
	seen := make(map[string]bool, len(records))
	clientCounts := make(map[string]int, len(records))
	for _, record := range records {
		// Two apps may report the same slot id. The list is keyed by slot on the
		// page, so the first record wins and the others are ignored.
		if seen[record.info.SlotID] {
			continue
		}
		seen[record.info.SlotID] = true
		device := deviceFromInfo(record.info)
		clientCounts[record.clientID]++
		device.DeviceIndex = clientCounts[record.clientID]
		if client := c.clients[record.clientID]; client != nil {
			device.ClientSeq = client.seq
		}
		devices = append(devices, device)
	}
	return devices
}

func deviceFromInfo(info deviceInfo) Device {
	return Device{
		SlotID:     info.SlotID,
		Name:       info.Name,
		Type:       info.Type,
		Battery:    intValue(info.Props["power"]),
		IntensityA: intValue(info.Props["intensityA"]),
		IntensityB: intValue(info.Props["intensityB"]),
		Connected:  info.connected(),
		Supported:  supportedDeviceType(info.Type),
	}
}

// supportedDeviceType reports whether this build can control the device. The
// V4 app currently reports COYOTE_020 and COYOTE_030; other device types stay
// visible on the page but cannot be selected by a rule.
func supportedDeviceType(deviceType string) bool {
	return strings.HasPrefix(strings.ToUpper(deviceType), "COYOTE")
}

func channelIntensity(info deviceInfo, channel int) int {
	key := "intensityA"
	if channel == 1 {
		key = "intensityB"
	}
	return intValue(info.Props[key])
}

func intValue(value any) int {
	switch typed := value.(type) {
	case float64:
		return int(typed)
	case int:
		return typed
	case int64:
		return int(typed)
	case json.Number:
		if parsed, err := typed.Int64(); err == nil {
			return int(parsed)
		}
	}
	return 0
}

func (c *Consumer) addClient(client *appClient) bool {
	c.mu.Lock()
	if !c.enabled || len(c.clients) >= clientHardLimit {
		c.mu.Unlock()
		return false
	}
	c.clientCounter++
	client.seq = int(c.clientCounter)
	c.clients[client.id] = client
	c.status.Paired = len(c.clients)
	c.mu.Unlock()
	c.logger.Info("dglab app connected", "client", client.id, "seq", client.seq)
	return true
}

func (c *Consumer) removeClient(client *appClient) {
	c.mu.Lock()
	if _, exists := c.clients[client.id]; exists {
		delete(c.clients, client.id)
	}
	for slot, record := range c.devices {
		if record.clientID == client.id {
			delete(c.devices, slot)
		}
	}
	c.status.Paired = len(c.clients)
	c.mu.Unlock()
	client.close()
	c.logger.Info("dglab app disconnected", "client", client.id)
}

func (c *Consumer) closeClients() {
	c.mu.RLock()
	clients := make([]*appClient, 0, len(c.clients))
	for _, client := range c.clients {
		clients = append(clients, client)
	}
	c.mu.RUnlock()
	for _, client := range clients {
		client.close()
	}
}

func compileRules(cfg config.DGLabConfig) ([]compiledRule, error) {
	out := make([]compiledRule, 0, len(cfg.Rules))
	for _, rule := range cfg.Rules {
		label := strings.TrimSpace(rule.Name)
		if label == "" {
			label = rule.ID
		}
		channel := 0
		switch strings.ToUpper(strings.TrimSpace(rule.Channel)) {
		case "", "A":
		case "B":
			channel = 1
		default:
			return nil, fmt.Errorf("dglab rule \"%s\" channel must be A or B", label)
		}
		pattern := strings.TrimSpace(rule.ContentRegex)
		if rule.Kind != string(domain.KindMessage) && rule.Kind != string(domain.KindPaidTop) {
			pattern = ""
		}
		if pattern == "" && rule.Kind == string(domain.KindMessage) {
			return nil, fmt.Errorf("dglab rule \"%s\" chat messages require a regular expression", label)
		}
		var contentRegex *regexp.Regexp
		var err error
		if pattern != "" {
			contentRegex, err = regexp.Compile(pattern)
			if err != nil {
				return nil, fmt.Errorf("dglab rule \"%s\" has an invalid regular expression: %w", label, err)
			}
		}
		duration := rule.DurationMS
		if duration < config.DGLabDurationMinMS || duration > config.DGLabDurationMaxMS {
			return nil, fmt.Errorf("dglab rule \"%s\" duration must be between %d and %d ms", label, config.DGLabDurationMinMS, config.DGLabDurationMaxMS)
		}
		if rule.Intensity < 0 || rule.Intensity > config.DGLabIntensityMax {
			return nil, fmt.Errorf("dglab rule \"%s\" intensity must be between 0 and %d", label, config.DGLabIntensityMax)
		}
		waveform := strings.ToLower(strings.TrimSpace(rule.Waveform))
		frames, err := waveformFrames(waveform, duration, cfg.CustomWaveforms)
		if err != nil {
			return nil, fmt.Errorf("dglab rule \"%s\": %w", label, err)
		}
		out = append(out, compiledRule{
			DGLabRule: rule,
			channel:   channel,
			frames:    frames,
			duration:  duration,
			intensity: rule.Intensity,
			match: matcher.Rule{
				Platforms: rule.Platforms, Kind: rule.Kind, MappingID: rule.MappingID, MappingName: rule.MappingName,
				ContentRegex: contentRegex, MinAmount: rule.MinAmount, MaxAmount: rule.MaxAmount,
			},
		})
	}
	return out, nil
}

// newID returns a random lowercase hex id. The pairing id must stay
// unguessable because it is the only credential on the LAN endpoint.
func newID(bytes int) string {
	buffer := make([]byte, bytes)
	if _, err := rand.Read(buffer); err != nil {
		return fmt.Sprintf("%x", time.Now().UnixNano())
	}
	return hex.EncodeToString(buffer)
}
