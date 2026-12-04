package osc

import (
	"io"
	"log/slog"
	"net"
	"testing"
	"time"

	"ohmykreee/live-rechat/internal/config"
	"ohmykreee/live-rechat/internal/domain"
)

func startReceiver(t *testing.T) (*net.UDPConn, int) {
	t.Helper()
	conn, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 0})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return conn, conn.LocalAddr().(*net.UDPAddr).Port
}

func receive(t *testing.T, conn *net.UDPConn, timeout time.Duration) (oscMessage, bool) {
	t.Helper()
	buf := make([]byte, 4096)
	_ = conn.SetReadDeadline(time.Now().Add(timeout))
	n, _, err := conn.ReadFromUDP(buf)
	if err != nil {
		return oscMessage{}, false
	}
	message, err := decodeOSC(buf[:n])
	if err != nil {
		t.Fatalf("decode OSC: %v", err)
	}
	return message, true
}

func boolRule(id, param string, min, max float64) config.OSCRule {
	return config.OSCRule{
		ID: id, Name: id, Enabled: true, Platform: "bilibili", Kind: "gift",
		Param: param, ValueType: "bool", Value: "true", MinAmount: min, MaxAmount: max,
		ResetAfterMS: 60, ResetValue: "false",
	}
}

func TestConsumerSendsBoolAndResets(t *testing.T) {
	receiver, port := startReceiver(t)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	consumer := New(config.OSCConfig{
		Enabled: true, Host: "127.0.0.1", Port: port,
		AddressPrefix: "/avatar/parameters/",
		Rules:         []config.OSCRule{boolRule("gift", "GiftTrigger", 10, 20)},
	}, logger)
	defer consumer.Stop()

	consumer.Consume(domain.Message{
		Platform: "bilibili", Kind: domain.KindGift, Amount: 15, Currency: "CNY",
	})
	first, ok := receive(t, receiver, time.Second)
	if !ok {
		t.Fatal("expected first OSC packet")
	}
	if first.Address != "/avatar/parameters/GiftTrigger" {
		t.Fatalf("unexpected address %q", first.Address)
	}
	if len(first.Args) != 1 || first.Args[0] != int32(1) {
		t.Fatalf("unexpected bool args %+v", first.Args)
	}

	reset, ok := receive(t, receiver, time.Second)
	if !ok {
		t.Fatal("expected reset OSC packet")
	}
	if len(reset.Args) != 1 || reset.Args[0] != int32(0) {
		t.Fatalf("unexpected reset args %+v", reset.Args)
	}

	consumer.Consume(domain.Message{
		Platform: "bilibili", Kind: domain.KindGift, Amount: 5,
	})
	if _, ok := receive(t, receiver, 120*time.Millisecond); ok {
		t.Fatal("out-of-range amount should not trigger")
	}

	consumer.Consume(domain.Message{
		Platform: "kuaishou", Kind: domain.KindGift, Amount: 15,
	})
	if _, ok := receive(t, receiver, 120*time.Millisecond); ok {
		t.Fatal("wrong platform should not trigger")
	}
}

func TestConsumerSendsIntAndFloat(t *testing.T) {
	receiver, port := startReceiver(t)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	consumer := New(config.OSCConfig{
		Enabled: true, Host: "127.0.0.1", Port: port,
		AddressPrefix: "/avatar/parameters",
		Rules: []config.OSCRule{
			{ID: "int", Name: "int", Enabled: true, Platform: "*", Kind: "*", Param: "IntValue", ValueType: "int", Value: "3"},
			{ID: "float", Name: "float", Enabled: true, Platform: "*", Kind: "*", Param: "FloatValue", ValueType: "float", Value: "0.75"},
		},
	}, logger)
	defer consumer.Stop()

	if err := consumer.Test("int"); err != nil {
		t.Fatal(err)
	}
	message, ok := receive(t, receiver, time.Second)
	if !ok || message.Address != "/avatar/parameters/IntValue" {
		t.Fatalf("unexpected int message %+v", message)
	}
	if message.Args[0] != int32(3) {
		t.Fatalf("unexpected int value %+v", message.Args)
	}
	if err := consumer.Test("float"); err != nil {
		t.Fatal(err)
	}
	message, ok = receive(t, receiver, time.Second)
	if !ok || message.Address != "/avatar/parameters/FloatValue" {
		t.Fatalf("unexpected float message %+v", message)
	}
	if message.Args[0] != float32(0.75) {
		t.Fatalf("unexpected float value %+v", message.Args)
	}
}

func TestRuleAmountMetadataFallback(t *testing.T) {
	receiver, port := startReceiver(t)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	consumer := New(config.OSCConfig{
		Enabled: true, Host: "127.0.0.1", Port: port,
		AddressPrefix: "/avatar/parameters/",
		Rules:         []config.OSCRule{boolRule("gift", "GiftTrigger", 5, 0)},
	}, logger)
	defer consumer.Stop()

	consumer.Consume(domain.Message{
		Platform: "bilibili", Kind: domain.KindGift,
		Metadata: map[string]any{"amount": float64(6)},
	})
	if _, ok := receive(t, receiver, time.Second); !ok {
		t.Fatal("expected amount from metadata to trigger")
	}
	// Drain reset.
	_, _ = receive(t, receiver, time.Second)
}

func TestInvalidRules(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	consumer := New(config.OSCConfig{
		Enabled: true, Host: "127.0.0.1", Port: 9999,
		Rules: []config.OSCRule{{ID: "bad", Name: "bad", Param: "X", ValueType: "int", Value: "nope"}},
	}, logger)
	if err := consumer.Apply(config.OSCConfig{
		Enabled: true, Host: "127.0.0.1", Port: 9999,
		Rules: []config.OSCRule{{ID: "bad", Name: "bad", ValueType: "int", Value: "nope"}},
	}); err == nil {
		t.Fatal("expected invalid int value error")
	}
}
