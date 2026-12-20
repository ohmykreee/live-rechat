package dglab

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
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

type receivedFrame struct {
	Type string          `json:"type"`
	Data json.RawMessage `json:"data"`
}

func testLogger() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

func testRule(id, waveform string) config.DGLabRule {
	return config.DGLabRule{
		ID: id, Name: id, Enabled: true, Platforms: []string{"bilibili"}, Kind: "gift",
		MinAmount: 10, Channel: "A", Intensity: 20, DurationMS: 2000, Waveform: waveform,
	}
}

func testConfig(rules ...config.DGLabRule) config.DGLabConfig {
	return config.DGLabConfig{Enabled: true, MaxIntensity: 100, Rules: rules}
}

func giftMessage(amount float64) domain.Message {
	return domain.Message{
		ID: "m_1", Time: time.Now(), Platform: "bilibili", Source: "gift",
		Kind: domain.KindGift, User: domain.User{ID: "42", Name: "viewer"},
		Amount: amount, Currency: "CNY",
	}
}

func startPairing(t *testing.T, consumer *Consumer) (*websocket.Conn, *httptest.Server) {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(consumer.ServeWS))
	t.Cleanup(server.Close)
	url := "ws" + strings.TrimPrefix(server.URL, "http") + "/dglab?tid=" + consumer.TargetID()
	conn, _, err := websocket.DefaultDialer.Dial(url, nil)
	if err != nil {
		t.Fatalf("dial failed: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	return conn, server
}

func readFrame(t *testing.T, conn *websocket.Conn) receivedFrame {
	t.Helper()
	_, payload, err := conn.ReadMessage()
	if err != nil {
		t.Fatalf("read frame: %v", err)
	}
	var frame receivedFrame
	if err := json.Unmarshal(payload, &frame); err != nil {
		t.Fatalf("decode frame %s: %v", payload, err)
	}
	return frame
}

func greet(t *testing.T, conn *websocket.Conn, consumer *Consumer) {
	t.Helper()
	hello := readFrame(t, conn)
	if hello.Type != "hello" {
		t.Fatalf("expected hello, got %+v", hello)
	}
	attached := readFrame(t, conn)
	if attached.Type != "controller_attached" {
		t.Fatalf("expected controller_attached, got %+v", attached)
	}
}

func sendApp(t *testing.T, conn *websocket.Conn, envelope map[string]any) {
	t.Helper()
	payload, err := json.Marshal(envelope)
	if err != nil {
		t.Fatalf("marshal app frame: %v", err)
	}
	if err := conn.WriteMessage(websocket.TextMessage, payload); err != nil {
		t.Fatalf("write app frame: %v", err)
	}
}

func sendDevice(t *testing.T, conn *websocket.Conn, slotID string) {
	t.Helper()
	sendDeviceOfType(t, conn, slotID, "COYOTE_030", 5)
}

func sendDeviceOfType(t *testing.T, conn *websocket.Conn, slotID, deviceType string, intensity int) {
	t.Helper()
	sendApp(t, conn, map[string]any{
		"type": "message",
		"data": map[string]any{
			"t": "ev", "ev": "devices.snapshot",
			"devices": []map[string]any{{
				"id": 0, "slotId": slotID, "name": "Device", "type": deviceType,
				"props":     map[string]any{"power": 80, "intensityA": intensity, "intensityB": 0},
				"slotState": map[string]any{"hasDevice": true, "markLight": "yellow"},
			}},
		},
	})
}

func waitForDevices(t *testing.T, consumer *Consumer) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if len(consumer.Snapshot().Devices) > 0 {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("device snapshot was not stored")
}

func countDevicesForClient(consumer *Consumer, clientID string) int {
	consumer.mu.RLock()
	defer consumer.mu.RUnlock()
	count := 0
	for _, record := range consumer.devices {
		if record.clientID == clientID {
			count++
		}
	}
	return count
}

func collectOperations(t *testing.T, conn *websocket.Conn, count int) []deviceOp {
	t.Helper()
	ops := make([]deviceOp, 0, count)
	for len(ops) < count {
		frame := readFrame(t, conn)
		if frame.Type != "message" {
			continue
		}
		var message appMessage
		if err := json.Unmarshal(frame.Data, &message); err != nil {
			t.Fatalf("decode app message: %v", err)
		}
		if message.Type != "req" || message.Method != "device.op" {
			continue
		}
		var op deviceOp
		var raw struct {
			Data json.RawMessage `json:"data"`
		}
		if err := json.Unmarshal(frame.Data, &raw); err != nil {
			t.Fatalf("decode operation: %v", err)
		}
		if err := json.Unmarshal(raw.Data, &op); err != nil {
			t.Fatalf("decode operation data: %v", err)
		}
		ops = append(ops, op)
	}
	return ops
}

func TestUnsupportedDeviceIsNotSelected(t *testing.T) {
	consumer := New(testConfig(testRule("gift", config.DGLabWaveformBreathe)), testLogger())
	defer consumer.Stop()
	conn, _ := startPairing(t, consumer)
	greet(t, conn, consumer)
	sendDeviceOfType(t, conn, "slot-opossum", "OVC_1", 70)
	waitForDevices(t, consumer)

	devices := consumer.Snapshot().Devices
	if len(devices) != 1 || devices[0].Supported {
		t.Fatalf("unsupported device must stay visible but not supported: %+v", devices)
	}

	consumer.Consume(giftMessage(15))
	status := consumer.Snapshot()
	if status.Missed != 1 || status.Sent != 0 {
		t.Fatalf("unexpected status: %+v", status)
	}
	if !strings.Contains(status.LastError, "coyote") {
		t.Fatalf("last error does not mention Coyote: %q", status.LastError)
	}
}

func TestExplicitUnsupportedSlotIsSkipped(t *testing.T) {
	rule := testRule("gift", config.DGLabWaveformBreathe)
	rule.DeviceSlots = []string{"slot-opossum"}
	consumer := New(testConfig(rule), testLogger())
	defer consumer.Stop()
	conn, _ := startPairing(t, consumer)
	greet(t, conn, consumer)
	sendDeviceOfType(t, conn, "slot-opossum", "OVC_1", 70)
	waitForDevices(t, consumer)

	consumer.Consume(giftMessage(15))
	status := consumer.Snapshot()
	if status.Missed != 1 || status.Sent != 0 {
		t.Fatalf("unexpected status: %+v", status)
	}
	if !strings.Contains(status.LastError, "supported") {
		t.Fatalf("last error does not mention support: %q", status.LastError)
	}
}

func TestCoyoteWinsOverUnsupportedDevice(t *testing.T) {
	consumer := New(testConfig(testRule("gift", config.DGLabWaveformSteady)), testLogger())
	defer consumer.Stop()
	conn, _ := startPairing(t, consumer)
	greet(t, conn, consumer)
	sendApp(t, conn, map[string]any{
		"type": "message",
		"data": map[string]any{
			"t": "ev", "ev": "devices.snapshot",
			"devices": []map[string]any{
				{"id": 0, "slotId": "slot-opossum", "name": "Opossum", "type": "OVC_1", "props": map[string]any{"intensityA": 70}},
				{"id": 1, "slotId": "slot-coyote", "name": "Coyote", "type": "COYOTE_030", "props": map[string]any{"intensityA": 5}},
			},
		},
	})
	waitForDevices(t, consumer)

	consumer.Consume(giftMessage(15))
	ops := collectOperations(t, conn, 1)
	if ops[0].Slot != "slot-coyote" {
		t.Fatalf("trigger targeted %q, want the Coyote", ops[0].Slot)
	}
}

func TestPairingRejectsUnknownAndDisabled(t *testing.T) {
	consumer := New(testConfig(testRule("gift", config.DGLabWaveformBreathe)), testLogger())
	defer consumer.Stop()
	server := httptest.NewServer(http.HandlerFunc(consumer.ServeWS))
	defer server.Close()

	url := "ws" + strings.TrimPrefix(server.URL, "http") + "/dglab?tid=wrong"
	if _, response, err := websocket.DefaultDialer.Dial(url, nil); err == nil {
		t.Fatal("unknown pairing id must be rejected")
	} else if response != nil && response.StatusCode != http.StatusNotFound {
		t.Fatalf("unexpected rejection status: %d", response.StatusCode)
	}

	if err := consumer.Apply(config.DGLabConfig{Enabled: false, MaxIntensity: 100}); err != nil {
		t.Fatalf("disable: %v", err)
	}
	url = "ws" + strings.TrimPrefix(server.URL, "http") + "/dglab?tid=" + consumer.TargetID()
	if _, _, err := websocket.DefaultDialer.Dial(url, nil); err == nil {
		t.Fatal("disabled consumer must reject pairing")
	}
}

func TestGiftTriggerSendsPulseAndIntensity(t *testing.T) {
	consumer := New(testConfig(testRule("gift", config.DGLabWaveformBreathe)), testLogger())
	defer consumer.Stop()
	conn, _ := startPairing(t, consumer)
	greet(t, conn, consumer)
	sendDevice(t, conn, "slot-a")
	waitForDevices(t, consumer)

	consumer.Consume(giftMessage(15))
	ops := collectOperations(t, conn, 2)

	pulse := ops[0]
	if pulse.Type != opAppendPulse || pulse.Slot != "slot-a" || pulse.Channel != 0 {
		t.Fatalf("unexpected pulse operation: %+v", pulse)
	}
	if pulse.Duration != 2000 {
		t.Fatalf("pulse duration = %d, want 2000", pulse.Duration)
	}
	frames, ok := pulse.Value.([]any)
	if !ok || len(frames) == 0 {
		t.Fatalf("pulse frames missing: %+v", pulse.Value)
	}
	for _, raw := range frames {
		text, _ := raw.(string)
		if len(text) != 16 {
			t.Fatalf("frame %q is not 8 bytes", text)
		}
		if _, err := hex.DecodeString(text); err != nil {
			t.Fatalf("frame %q is not hex: %v", text, err)
		}
	}

	intensity := ops[1]
	if intensity.Type != opSetTempIntensity || intensity.Channel != 0 {
		t.Fatalf("unexpected intensity operation: %+v", intensity)
	}
	if value, ok := intensity.Value.(float64); !ok || value != 20 {
		t.Fatalf("intensity value = %+v, want 20", intensity.Value)
	}
	if intensity.Duration != 2000 {
		t.Fatalf("intensity duration = %d, want 2000", intensity.Duration)
	}

	if status := consumer.Snapshot(); status.Sent != 1 || status.Missed != 0 || status.Paired != 1 {
		t.Fatalf("unexpected status: %+v", status)
	}
}

func TestRulePriorityAndFilters(t *testing.T) {
	first := testRule("first", config.DGLabWaveformSteady)
	second := testRule("second", config.DGLabWaveformPulse)
	consumer := New(testConfig(first, second), testLogger())
	defer consumer.Stop()
	conn, _ := startPairing(t, consumer)
	greet(t, conn, consumer)
	sendDevice(t, conn, "slot-a")
	waitForDevices(t, consumer)

	consumer.Consume(domain.Message{
		ID: "m_2", Kind: domain.KindGift, Platform: "bilibili", Amount: 5,
	})
	if status := consumer.Snapshot(); status.Sent != 0 || status.Missed != 0 {
		t.Fatalf("amount below the rule triggered: %+v", status)
	}

	consumer.Consume(giftMessage(15))
	ops := collectOperations(t, conn, 1)
	if ops[0].Type != opAppendPulse {
		t.Fatalf("unexpected operation: %+v", ops[0])
	}
	// The first rule is a steady wave and the second is a short burst, so the
	// frame count tells which rule owned the event.
	if frames, ok := ops[0].Value.([]any); !ok || len(frames) != 20 {
		t.Fatalf("expected the steady rule to win, got %d frames", len(ops[0].Value.([]any)))
	}
}

func TestNoDeviceRecordsMiss(t *testing.T) {
	consumer := New(testConfig(testRule("gift", config.DGLabWaveformBreathe)), testLogger())
	defer consumer.Stop()
	consumer.Consume(giftMessage(15))
	status := consumer.Snapshot()
	if status.Missed != 1 || status.Sent != 0 {
		t.Fatalf("unexpected status: %+v", status)
	}
	if !strings.Contains(status.LastError, "pair") {
		t.Fatalf("last error should explain pairing: %q", status.LastError)
	}
}

func TestManualTestNeedsDevice(t *testing.T) {
	consumer := New(testConfig(testRule("gift", config.DGLabWaveformBreathe)), testLogger())
	defer consumer.Stop()
	if err := consumer.Test("gift"); err == nil {
		t.Fatal("test without a device must fail")
	}
	conn, _ := startPairing(t, consumer)
	greet(t, conn, consumer)
	sendDevice(t, conn, "slot-a")
	waitForDevices(t, consumer)
	if err := consumer.Test("gift"); err != nil {
		t.Fatalf("test failed: %v", err)
	}
	ops := collectOperations(t, conn, 2)
	if len(ops) != 2 {
		t.Fatalf("expected two operations, got %d", len(ops))
	}
	if err := consumer.Test("missing"); err == nil {
		t.Fatal("unknown rule must fail")
	}
}

func TestDisabledRuleRejectsManualTest(t *testing.T) {
	rule := testRule("gift", config.DGLabWaveformBreathe)
	rule.Enabled = false
	consumer := New(testConfig(rule), testLogger())
	defer consumer.Stop()

	if err := consumer.Test("gift"); err == nil || !strings.Contains(err.Error(), "disabled") {
		t.Fatalf("disabled rule test returned %v, want a disabled error", err)
	}
	if status := consumer.Snapshot(); status.Sent != 0 {
		t.Fatalf("disabled rule manual test changed the sent counter: %+v", status)
	}
}

func TestMaxIntensityCapsTotalOutput(t *testing.T) {
	rule := testRule("gift", "")
	rule.Intensity = 150
	cfg := testConfig(rule)
	cfg.MaxIntensity = 60
	consumer := New(cfg, testLogger())
	defer consumer.Stop()
	conn, _ := startPairing(t, consumer)
	greet(t, conn, consumer)
	sendDevice(t, conn, "slot-a")
	waitForDevices(t, consumer)

	consumer.Consume(giftMessage(15))
	ops := collectOperations(t, conn, 1)
	value, ok := ops[0].Value.(float64)
	// The device reports base intensity 5, so the temporary boost is 60 - 5.
	if !ok || value != 55 {
		t.Fatalf("final intensity above the limit: %+v", ops[0].Value)
	}
}

func TestTotalIntensityUsesHighestBaseAcrossDevices(t *testing.T) {
	rule := testRule("multi", "")
	rule.Intensity = 20
	rule.DeviceSlots = []string{"slot-a", "slot-b"}
	cfg := testConfig(rule)
	cfg.MaxIntensity = 60
	consumer := New(cfg, testLogger())
	defer consumer.Stop()
	conn, _ := startPairing(t, consumer)
	greet(t, conn, consumer)
	sendApp(t, conn, map[string]any{
		"type": "message",
		"data": map[string]any{
			"t": "ev", "ev": "devices.snapshot",
			"devices": []map[string]any{
				{"slotId": "slot-a", "name": "A", "type": "COYOTE_030", "props": map[string]any{"intensityA": 5}, "slotState": map[string]any{"hasDevice": true}},
				{"slotId": "slot-b", "name": "B", "type": "COYOTE_030", "props": map[string]any{"intensityA": 50}, "slotState": map[string]any{"hasDevice": true}},
			},
		},
	})
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) && len(consumer.Snapshot().Devices) < 2 {
		time.Sleep(5 * time.Millisecond)
	}

	consumer.Consume(giftMessage(15))
	ops := collectOperations(t, conn, 2)
	for _, op := range ops {
		if value, ok := op.Value.(float64); !ok || value != 10 {
			t.Fatalf("expected a boost of 10 on both devices, got %+v", op.Value)
		}
	}
}

func TestSaturatedChannelSkipsBoost(t *testing.T) {
	rule := testRule("gift", "")
	rule.Intensity = 20
	cfg := testConfig(rule)
	cfg.MaxIntensity = 60
	consumer := New(cfg, testLogger())
	defer consumer.Stop()
	conn, _ := startPairing(t, consumer)
	greet(t, conn, consumer)
	sendApp(t, conn, map[string]any{
		"type": "message",
		"data": map[string]any{
			"t": "ev", "ev": "devices.snapshot",
			"devices": []map[string]any{{
				"slotId": "slot-a", "name": "A", "type": "COYOTE_030",
				"props": map[string]any{"intensityA": 60}, "slotState": map[string]any{"hasDevice": true},
			}},
		},
	})
	waitForDevices(t, consumer)

	consumer.Consume(giftMessage(15))
	status := consumer.Snapshot()
	if status.Sent != 0 || status.Missed != 1 {
		t.Fatalf("a saturated channel must not send a boost: %+v", status)
	}
	if !strings.Contains(status.LastError, "intensity limit") {
		t.Fatalf("unexpected error: %q", status.LastError)
	}
}

func TestPreferredDeviceAndChannel(t *testing.T) {
	rule := testRule("gift", config.DGLabWaveformTap)
	rule.Channel = "B"
	rule.DeviceSlots = []string{"slot-b"}
	consumer := New(testConfig(rule), testLogger())
	defer consumer.Stop()
	conn, _ := startPairing(t, consumer)
	greet(t, conn, consumer)
	sendApp(t, conn, map[string]any{
		"type": "message",
		"data": map[string]any{
			"t": "ev", "ev": "devices.snapshot",
			"devices": []map[string]any{
				{"slotId": "slot-a", "name": "A", "type": "COYOTE_030", "slotState": map[string]any{"hasDevice": true}},
				{"slotId": "slot-b", "name": "B", "type": "COYOTE_030", "slotState": map[string]any{"hasDevice": true}},
			},
		},
	})
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) && len(consumer.Snapshot().Devices) < 2 {
		time.Sleep(5 * time.Millisecond)
	}
	consumer.Consume(giftMessage(15))
	ops := collectOperations(t, conn, 2)
	if ops[0].Slot != "slot-b" || ops[0].Channel != 1 {
		t.Fatalf("unexpected target: %+v", ops[0])
	}
}

func TestRulesTargetDifferentDevices(t *testing.T) {
	gift := testRule("gift", config.DGLabWaveformSteady)
	gift.DeviceSlots = []string{"slot-a"}
	chat := testRule("chat", config.DGLabWaveformSteady)
	chat.Kind = "message"
	chat.ContentRegex = "boost"
	chat.MinAmount = 0
	chat.DeviceSlots = []string{"slot-b"}
	chat.Channel = "B"
	consumer := New(testConfig(gift, chat), testLogger())
	defer consumer.Stop()
	conn, _ := startPairing(t, consumer)
	greet(t, conn, consumer)
	sendApp(t, conn, map[string]any{
		"type": "message",
		"data": map[string]any{
			"t": "ev", "ev": "devices.snapshot",
			"devices": []map[string]any{
				{"slotId": "slot-a", "name": "A", "type": "COYOTE_030", "slotState": map[string]any{"hasDevice": true}},
				{"slotId": "slot-b", "name": "B", "type": "COYOTE_030", "slotState": map[string]any{"hasDevice": true}},
			},
		},
	})
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) && len(consumer.Snapshot().Devices) < 2 {
		time.Sleep(5 * time.Millisecond)
	}

	consumer.Consume(giftMessage(15))
	first := collectOperations(t, conn, 2)
	if first[0].Slot != "slot-a" || first[0].Channel != 0 {
		t.Fatalf("gift rule fired the wrong device: %+v", first[0])
	}

	consumer.Consume(domain.Message{
		ID: "m_chat", Kind: domain.KindMessage, Platform: "bilibili", Content: "boost now",
	})
	second := collectOperations(t, conn, 2)
	if second[0].Slot != "slot-b" || second[0].Channel != 1 {
		t.Fatalf("chat rule fired the wrong device: %+v", second[0])
	}
}

func TestRuleTriggersMultipleDevices(t *testing.T) {
	rule := testRule("multi", config.DGLabWaveformSteady)
	rule.DeviceSlots = []string{"slot-a", "slot-b"}
	consumer := New(testConfig(rule), testLogger())
	defer consumer.Stop()
	conn, _ := startPairing(t, consumer)
	greet(t, conn, consumer)
	sendApp(t, conn, map[string]any{
		"type": "message",
		"data": map[string]any{
			"t": "ev", "ev": "devices.snapshot",
			"devices": []map[string]any{
				{"slotId": "slot-a", "name": "A", "type": "COYOTE_030", "slotState": map[string]any{"hasDevice": true}},
				{"slotId": "slot-b", "name": "B", "type": "COYOTE_030", "slotState": map[string]any{"hasDevice": true}},
			},
		},
	})
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) && len(consumer.Snapshot().Devices) < 2 {
		time.Sleep(5 * time.Millisecond)
	}
	devices := consumer.Snapshot().Devices
	if len(devices) != 2 || devices[0].ClientSeq != 1 || devices[1].ClientSeq != 1 ||
		devices[0].DeviceIndex != 1 || devices[1].DeviceIndex != 2 {
		t.Fatalf("one app should number its devices under the same client: %+v", devices)
	}

	consumer.Consume(giftMessage(15))
	ops := collectOperations(t, conn, 4)
	slots := map[string]bool{}
	for _, op := range ops {
		slots[op.Slot] = true
	}
	if !slots["slot-a"] || !slots["slot-b"] || len(slots) != 2 {
		t.Fatalf("both selected devices should be triggered: %+v", ops)
	}
	if status := consumer.Snapshot(); status.Sent != 1 {
		t.Fatalf("one rule match counts as one trigger: %+v", status)
	}
}

func TestMissingSelectedDeviceDoesNotFallBack(t *testing.T) {
	rule := testRule("missing", config.DGLabWaveformSteady)
	rule.DeviceSlots = []string{"slot-missing"}
	consumer := New(testConfig(rule), testLogger())
	defer consumer.Stop()
	conn, _ := startPairing(t, consumer)
	greet(t, conn, consumer)
	sendDevice(t, conn, "slot-a")
	waitForDevices(t, consumer)

	consumer.Consume(giftMessage(15))
	status := consumer.Snapshot()
	if status.Sent != 0 || status.Missed != 1 {
		t.Fatalf("a missing selected device must not use another one: %+v", status)
	}
	if !strings.Contains(status.LastError, "not connected") {
		t.Fatalf("unexpected error: %q", status.LastError)
	}
}

func TestDeviceStatusDistinguishesClients(t *testing.T) {
	consumer := New(testConfig(), testLogger())
	defer consumer.Stop()
	first, _ := startPairing(t, consumer)
	greet(t, first, consumer)
	second, _ := startPairing(t, consumer)
	greet(t, second, consumer)
	sendDevice(t, first, "slot-a")
	sendDevice(t, second, "slot-b")
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) && len(consumer.Snapshot().Devices) < 2 {
		time.Sleep(5 * time.Millisecond)
	}
	devices := consumer.Snapshot().Devices
	if len(devices) != 2 {
		t.Fatalf("expected two devices, got %+v", devices)
	}
	clients := map[int]bool{}
	for _, device := range devices {
		clients[device.ClientSeq] = true
		if device.DeviceIndex != 1 {
			t.Fatalf("each app should start numbering at 1: %+v", device)
		}
	}
	if !clients[1] || !clients[2] || len(clients) != 2 {
		t.Fatalf("devices should keep their client order: %+v", devices)
	}
}

func TestRefreshDevicesRequestsFreshState(t *testing.T) {
	consumer := New(testConfig(), testLogger())
	defer consumer.Stop()
	conn, _ := startPairing(t, consumer)
	greet(t, conn, consumer)

	frames := make(chan receivedFrame, 32)
	go func() {
		defer close(frames)
		for {
			_, payload, err := conn.ReadMessage()
			if err != nil {
				return
			}
			var frame receivedFrame
			if json.Unmarshal(payload, &frame) == nil {
				frames <- frame
			}
		}
	}()
	nextRequest := func() appMessage {
		for frame := range frames {
			if frame.Type != "message" {
				continue
			}
			var message appMessage
			if json.Unmarshal(frame.Data, &message) == nil && message.Type == "req" {
				return message
			}
		}
		t.Fatal("no request received")
		return appMessage{}
	}
	// The attach flow already asks for devices once.
	if request := nextRequest(); request.Method != "devices.get" {
		t.Fatalf("unexpected attach request: %+v", request)
	}

	refreshed := make(chan int, 1)
	go func() { refreshed <- consumer.RefreshDevices() }()
	request := nextRequest()
	if request.Method != "devices.get" {
		t.Fatalf("refresh should request devices, got %+v", request)
	}
	sendDevice(t, conn, "slot-a")
	select {
	case count := <-refreshed:
		if count != 1 {
			t.Fatalf("refresh reported %d clients, want 1", count)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("refresh did not finish")
	}
	waitForDevices(t, consumer)
}

func TestRefreshDevicesDropsSilentClient(t *testing.T) {
	consumer := New(testConfig(), testLogger())
	defer consumer.Stop()
	conn, _ := startPairing(t, consumer)
	greet(t, conn, consumer)
	// This client never reads, so it never answers the pong for the probe.
	count := consumer.RefreshDevices()
	if count != 0 {
		t.Fatalf("a silent client should be removed, got %d clients", count)
	}
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		if consumer.Snapshot().Paired == 0 {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("silent client was not removed: %+v", consumer.Snapshot())
}

func TestRefreshDevicesWithoutApp(t *testing.T) {
	consumer := New(testConfig(), testLogger())
	defer consumer.Stop()
	if count := consumer.RefreshDevices(); count != 0 {
		t.Fatalf("expected no clients, got %d", count)
	}
}

func TestSlotPatchUpdatesDeviceState(t *testing.T) {
	consumer := New(testConfig(testRule("gift", config.DGLabWaveformBreathe)), testLogger())
	defer consumer.Stop()
	conn, _ := startPairing(t, consumer)
	greet(t, conn, consumer)
	sendDevice(t, conn, "slot-a")
	waitForDevices(t, consumer)
	sendApp(t, conn, map[string]any{
		"type": "message",
		"data": map[string]any{
			"t": "ev", "ev": "slots.patch",
			"slots": []map[string]any{{
				"slotId": "slot-a",
				"props":  map[string]any{"intensityA": 33},
			}},
		},
	})
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		devices := consumer.Snapshot().Devices
		if len(devices) == 1 && devices[0].IntensityA == 33 {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("slot patch was not applied: %+v", consumer.Snapshot().Devices)
}

func TestDevicePatchesAndResponsesUpdateOnlyReportingClient(t *testing.T) {
	consumer := New(testConfig(), testLogger())
	defer consumer.Stop()
	consumer.replaceDevices("client-a", []deviceInfo{{ID: 1, SlotID: "slot-a", Name: "Old A"}})
	consumer.replaceDevices("client-b", []deviceInfo{{ID: 1, SlotID: "slot-b", Name: "B"}})
	consumer.patchDevices("client-a", []deviceInfo{{ID: 2, SlotID: "slot-c", Name: "C"}}, []string{"slot-a"})

	bySlot := func() map[string]Device {
		devices := consumer.Snapshot().Devices
		out := make(map[string]Device, len(devices))
		for _, device := range devices {
			out[device.SlotID] = device
		}
		return out
	}
	afterPatch := bySlot()
	if len(afterPatch) != 2 || afterPatch["slot-c"].Name != "C" || afterPatch["slot-b"].Name != "B" {
		t.Fatalf("device patch should replace one slot and preserve the other client: %+v", afterPatch)
	}
	if _, exists := afterPatch["slot-a"]; exists {
		t.Fatalf("removed slot-a is still reported: %+v", afterPatch)
	}

	consumer.handleResponse(&appClient{id: "client-a"}, appMessage{
		Result: json.RawMessage(`{"devices":[{"id":3,"slotId":"slot-d","name":"D"}]}`),
	})
	afterResponse := bySlot()
	if len(afterResponse) != 2 || afterResponse["slot-d"].Name != "D" || afterResponse["slot-b"].Name != "B" {
		t.Fatalf("devices.get response should replace only the requesting client: %+v", afterResponse)
	}
	if _, exists := afterResponse["slot-c"]; exists {
		t.Fatalf("devices.get response kept a stale slot for the requesting client: %+v", afterResponse)
	}
}

func TestDisconnectClearsDevices(t *testing.T) {
	consumer := New(testConfig(testRule("gift", config.DGLabWaveformBreathe)), testLogger())
	defer consumer.Stop()
	conn, _ := startPairing(t, consumer)
	greet(t, conn, consumer)
	sendDevice(t, conn, "slot-a")
	waitForDevices(t, consumer)
	_ = conn.Close()
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		status := consumer.Snapshot()
		if status.Paired == 0 && len(status.Devices) == 0 {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("disconnect was not reflected: %+v", consumer.Snapshot())
}

func TestApplyRejectsInvalidRule(t *testing.T) {
	consumer := New(testConfig(), testLogger())
	defer consumer.Stop()
	rule := testRule("bad", config.DGLabWaveformBreathe)
	rule.Channel = "C"
	if err := consumer.Apply(testConfig(rule)); err == nil {
		t.Fatal("invalid channel must be rejected")
	}
	rule = testRule("bad", "unknown")
	if err := consumer.Apply(testConfig(rule)); err == nil {
		t.Fatal("unknown waveform must be rejected")
	}
	rule = testRule("bad", "custom1")
	if err := consumer.Apply(testConfig(rule)); err == nil {
		t.Fatal("an empty custom waveform slot must be rejected")
	}
}

func TestCompileCustomWaveform(t *testing.T) {
	cfg := testConfig(testRule("custom", "custom1"))
	cfg.CustomWaveforms = []string{"Dungeonlab+pulse:35,1,8=0,20,0,1,1/0-1,20-0,40-0,60-0,80-0,100-1,100-1,100-1"}
	rules, err := compileRules(cfg)
	if err != nil {
		t.Fatalf("compileRules: %v", err)
	}
	if len(rules) != 1 {
		t.Fatalf("compiled rules = %d, want 1", len(rules))
	}
	if len(rules[0].frames) != 20 {
		t.Fatalf("custom frames = %d, want 20", len(rules[0].frames))
	}
}

func TestQueueClearedDropsPendingOperationsButKeepsProtocolFrames(t *testing.T) {
	client := &appClient{
		wake: make(chan struct{}, 1),
		done: make(chan struct{}),
	}
	consumer := &Consumer{clients: map[string]*appClient{"app": client}}
	if err := client.enqueueOperation("gift", []byte("old-op")); err != nil {
		t.Fatal(err)
	}
	if err := client.enqueue([]byte("hello")); err != nil {
		t.Fatal(err)
	}

	consumer.QueueCleared()
	if err := client.enqueueOperation("gift", []byte("new-op")); err != nil {
		t.Fatal(err)
	}
	kept := make([]string, 0, 2)
	for {
		frame, ok := client.dequeueFrame()
		if !ok {
			break
		}
		if client.currentFrame(frame) {
			kept = append(kept, string(frame.payload))
		}
	}
	if len(kept) != 2 || kept[0] != "hello" || kept[1] != "new-op" {
		t.Fatalf("unexpected frames after clear: %v", kept)
	}
}

func TestQueueClearReleasesCapacityBeforeInFlightOperationFinishes(t *testing.T) {
	client := &appClient{
		wake: make(chan struct{}, 1),
		done: make(chan struct{}),
	}
	consumer := &Consumer{clients: map[string]*appClient{"app": client}}
	if err := client.enqueueOperation("gift", []byte("in-flight")); err != nil {
		t.Fatal(err)
	}
	if _, ok := client.dequeueFrame(); !ok {
		t.Fatal("expected an in-flight operation")
	}
	for range actionQueueSize {
		if err := client.enqueueOperation("gift", []byte("pending")); err != nil {
			t.Fatal(err)
		}
	}
	consumer.QueueCleared()
	if err := client.enqueueOperation("gift", []byte("new-op")); err != nil {
		t.Fatalf("queue capacity was not released by clearing: %v", err)
	}
	frame, ok := client.dequeueFrame()
	if !ok || string(frame.payload) != "new-op" || !client.currentFrame(frame) {
		t.Fatalf("unexpected frame after clearing the queue: %+v, %t", frame, ok)
	}
	if _, ok := client.dequeueFrame(); ok {
		t.Fatal("cleared operations remained queued")
	}
}

func TestDisabledRuleStopsQueuedOperations(t *testing.T) {
	rule := testRule("gift", config.DGLabWaveformBreathe)
	consumer := New(testConfig(rule), testLogger())
	defer consumer.Stop()
	client := &appClient{consumer: consumer, wake: make(chan struct{}, 1), done: make(chan struct{})}
	if err := client.enqueueOperation(rule.ID, []byte("operation")); err != nil {
		t.Fatal(err)
	}
	rule.Enabled = false
	if err := consumer.Apply(testConfig(rule)); err != nil {
		t.Fatal(err)
	}
	frame, ok := client.dequeueFrame()
	if !ok {
		t.Fatal("expected a queued operation")
	}
	if client.frameAllowed(frame) {
		t.Fatal("queued operation for a disabled rule was allowed to send")
	}
}

func TestClientHardLimitRejectsExtraApps(t *testing.T) {
	consumer := New(testConfig(), testLogger())
	t.Cleanup(func() {
		consumer.mu.Lock()
		consumer.clients = map[string]*appClient{}
		consumer.mu.Unlock()
		consumer.Stop()
	})
	for i := 0; i < clientHardLimit; i++ {
		if !consumer.addClient(&appClient{id: fmt.Sprintf("app-%02d", i)}) {
			t.Fatalf("addClient rejected client %d before the hard limit", i)
		}
	}
	if consumer.addClient(&appClient{id: "app-overflow"}) {
		t.Fatal("addClient accepted a client beyond the hard limit")
	}
	if got := consumer.Snapshot().Paired; got != clientHardLimit {
		t.Fatalf("paired apps = %d, want hard limit %d", got, clientHardLimit)
	}
	recorder := httptest.NewRecorder()
	consumer.ServeWS(recorder, httptest.NewRequest(http.MethodGet, "/dglab?tid="+consumer.TargetID(), nil))
	if recorder.Code != http.StatusServiceUnavailable {
		t.Fatalf("ServeWS status at the client hard limit = %d, want 503", recorder.Code)
	}
}

func TestClientDeviceHardLimit(t *testing.T) {
	consumer := New(testConfig(), testLogger())
	defer consumer.Stop()
	devices := make([]deviceInfo, clientDeviceHardLimit+8)
	for i := range devices {
		devices[i] = deviceInfo{
			SlotID: fmt.Sprintf("slot-%03d", i), Name: "Device", Type: "COYOTE_030",
			Props: map[string]any{"intensityA": 1}, SlotState: map[string]any{"hasDevice": true},
		}
	}
	consumer.replaceDevices("app-1", devices)
	if got := countDevicesForClient(consumer, "app-1"); got != clientDeviceHardLimit {
		t.Fatalf("stored devices = %d, want hard limit %d", got, clientDeviceHardLimit)
	}
	consumer.mu.RLock()
	_, truncated := consumer.devices[deviceKey("app-1", fmt.Sprintf("slot-%03d", clientDeviceHardLimit))]
	consumer.mu.RUnlock()
	if truncated {
		t.Fatal("a device beyond the per-client hard limit was stored")
	}

	consumer.patchSlots("app-1", []slotPatch{{SlotID: "slot-000", Props: map[string]any{"intensityA": 77}}})
	consumer.mu.RLock()
	record := consumer.devices[deviceKey("app-1", "slot-000")]
	consumer.mu.RUnlock()
	if got := intValue(record.info.Props["intensityA"]); got != 77 {
		t.Fatalf("existing device update was dropped at the hard limit: intensity = %d", got)
	}

	consumer.patchDevices("app-1", []deviceInfo{
		devices[0],
		{SlotID: "slot-extra", Name: "Extra", Type: "COYOTE_030", SlotState: map[string]any{"hasDevice": true}},
	}, nil)
	if got := countDevicesForClient(consumer, "app-1"); got != clientDeviceHardLimit {
		t.Fatalf("patchDevices changed the device count beyond the hard limit: %d", got)
	}
	consumer.mu.RLock()
	_, extraStored := consumer.devices[deviceKey("app-1", "slot-extra")]
	consumer.mu.RUnlock()
	if extraStored {
		t.Fatal("patchDevices stored a device beyond the per-client hard limit")
	}

	consumer.replaceDevices("app-2", devices[:2])
	if got := countDevicesForClient(consumer, "app-2"); got != 2 {
		t.Fatalf("second app stored %d devices, want 2", got)
	}
	consumer.patchDevices("app-1", nil, []string{"slot-000"})
	consumer.patchDevices("app-1", []deviceInfo{{SlotID: "slot-new", Name: "New", Type: "COYOTE_030", SlotState: map[string]any{"hasDevice": true}}}, nil)
	if got := countDevicesForClient(consumer, "app-1"); got != clientDeviceHardLimit {
		t.Fatalf("device count after removal and add = %d, want %d", got, clientDeviceHardLimit)
	}
	consumer.mu.RLock()
	_, added := consumer.devices[deviceKey("app-1", "slot-new")]
	consumer.mu.RUnlock()
	if !added {
		t.Fatal("a device slot freed by removal was not reusable")
	}
}

func TestDeviceStateMapsRespectHardLimit(t *testing.T) {
	consumer := New(testConfig(), testLogger())
	defer consumer.Stop()
	consumer.replaceDevices("app-1", []deviceInfo{{
		SlotID: "slot-1", Name: "Device", Type: "COYOTE_030",
		Props: map[string]any{}, SlotState: map[string]any{"hasDevice": true},
	}})
	props := make(map[string]any, deviceStateKeyHardLimit+16)
	states := make(map[string]any, deviceStateKeyHardLimit+16)
	for i := 0; i < deviceStateKeyHardLimit+16; i++ {
		props[fmt.Sprintf("prop-%03d", i)] = i
		states[fmt.Sprintf("state-%03d", i)] = i
	}
	consumer.patchSlots("app-1", []slotPatch{{SlotID: "slot-1", Props: props, SlotState: states}})

	consumer.mu.RLock()
	record := consumer.devices[deviceKey("app-1", "slot-1")]
	propCount, stateCount := len(record.info.Props), len(record.info.SlotState)
	_, connected := record.info.SlotState["hasDevice"]
	var existingKey string
	for key := range record.info.Props {
		existingKey = key
		break
	}
	consumer.mu.RUnlock()
	if propCount != deviceStateKeyHardLimit || stateCount != deviceStateKeyHardLimit {
		t.Fatalf("device state map sizes = %d props, %d slot states, want hard limit %d", propCount, stateCount, deviceStateKeyHardLimit)
	}
	if !connected {
		t.Fatal("slot state existing before the limit was lost while capping patches")
	}

	consumer.patchSlots("app-1", []slotPatch{{
		SlotID: "slot-1",
		Props:  map[string]any{existingKey: "updated", "prop-overflow": true},
	}})
	consumer.mu.RLock()
	record = consumer.devices[deviceKey("app-1", "slot-1")]
	updated := record.info.Props[existingKey]
	propCount = len(record.info.Props)
	_, overflow := record.info.Props["prop-overflow"]
	consumer.mu.RUnlock()
	if updated != "updated" || propCount != deviceStateKeyHardLimit || overflow {
		t.Fatalf("patch at the state hard limit: updated=%v, size=%d, overflow=%v", updated, propCount, overflow)
	}

	big := make(map[string]any, deviceStateKeyHardLimit+10)
	for i := 0; i < deviceStateKeyHardLimit+10; i++ {
		big[fmt.Sprintf("snap-%03d", i)] = i
	}
	consumer.replaceDevices("app-3", []deviceInfo{{
		SlotID: "slot-3", Name: "Device", Type: "COYOTE_030",
		Props: big, SlotState: map[string]any{"hasDevice": true},
	}})
	consumer.mu.RLock()
	snapshotProps := len(consumer.devices[deviceKey("app-3", "slot-3")].info.Props)
	consumer.mu.RUnlock()
	if snapshotProps != deviceStateKeyHardLimit {
		t.Fatalf("snapshot props = %d, want hard limit %d", snapshotProps, deviceStateKeyHardLimit)
	}
}
