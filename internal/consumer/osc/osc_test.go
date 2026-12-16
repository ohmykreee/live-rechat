package osc

import (
	"io"
	"log/slog"
	"net"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/ohmykreee/live-rechat/internal/config"
	"github.com/ohmykreee/live-rechat/internal/domain"
	"github.com/ohmykreee/live-rechat/internal/matcher"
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
		ID: id, Name: id, Enabled: true, Platforms: []string{"bilibili"}, Kind: "gift",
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

func TestConsumerStopsAfterFirstMatchingRule(t *testing.T) {
	receiver, port := startReceiver(t)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	rule := func(id, param string) config.OSCRule {
		return config.OSCRule{
			ID: id, Name: id, Enabled: true, Platforms: []string{"bilibili"}, Kind: "gift",
			Param: param, ValueType: "bool", Value: "true",
		}
	}
	consumer := New(config.OSCConfig{
		Enabled: true, Host: "127.0.0.1", Port: port,
		AddressPrefix: "/avatar/parameters/",
		Rules:         []config.OSCRule{rule("first", "FirstParam"), rule("second", "SecondParam")},
	}, logger)
	defer consumer.Stop()

	consumer.Consume(domain.Message{Platform: "bilibili", Kind: domain.KindGift})
	message, ok := receive(t, receiver, time.Second)
	if !ok || message.Address != "/avatar/parameters/FirstParam" {
		t.Fatalf("expected the first rule to own the event, got %+v", message)
	}
	if _, ok := receive(t, receiver, 150*time.Millisecond); ok {
		t.Fatal("lower-priority rules must not fire after a match")
	}
}

func TestConsumerSendsIntAndFloat(t *testing.T) {
	receiver, port := startReceiver(t)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	consumer := New(config.OSCConfig{
		Enabled: true, Host: "127.0.0.1", Port: port,
		AddressPrefix: "/avatar/parameters",
		Rules: []config.OSCRule{
			{ID: "int", Name: "int", Enabled: true, Param: "IntValue", ValueType: "int", Value: "3"},
			{ID: "float", Name: "float", Enabled: true, Param: "FloatValue", ValueType: "float", Value: "0.75"},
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

func TestTestSendFollowsReset(t *testing.T) {
	receiver, port := startReceiver(t)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	consumer := New(config.OSCConfig{
		Enabled: true, Host: "127.0.0.1", Port: port,
		AddressPrefix: "/avatar/parameters/",
		Rules:         []config.OSCRule{boolRule("gift", "GiftTrigger", 0, 0)},
	}, logger)
	defer consumer.Stop()

	start := time.Now()
	if err := consumer.Test("gift"); err != nil {
		t.Fatal(err)
	}
	trigger, ok := receive(t, receiver, time.Second)
	if !ok || trigger.Address != "/avatar/parameters/GiftTrigger" {
		t.Fatalf("unexpected test message %+v", trigger)
	}
	if len(trigger.Args) != 1 || trigger.Args[0] != int32(1) {
		t.Fatalf("unexpected test args %+v", trigger.Args)
	}

	reset, ok := receive(t, receiver, time.Second)
	if !ok {
		t.Fatal("test send must schedule the rule reset value")
	}
	if reset.Address != "/avatar/parameters/GiftTrigger" {
		t.Fatalf("unexpected reset address %q", reset.Address)
	}
	if len(reset.Args) != 1 || reset.Args[0] != int32(0) {
		t.Fatalf("unexpected reset args %+v", reset.Args)
	}
	if elapsed := time.Since(start); elapsed < 40*time.Millisecond {
		t.Fatalf("reset came after %v, want the configured %dms", elapsed, 60)
	}
}

func TestRepeatedTestKeepsOneReset(t *testing.T) {
	receiver, port := startReceiver(t)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	rule := boolRule("gift", "GiftTrigger", 0, 0)
	rule.ResetAfterMS = 150
	consumer := New(config.OSCConfig{
		Enabled: true, Host: "127.0.0.1", Port: port,
		AddressPrefix: "/avatar/parameters/",
		Rules:         []config.OSCRule{rule},
	}, logger)
	defer consumer.Stop()

	if err := consumer.Test("gift"); err != nil {
		t.Fatal(err)
	}
	if _, ok := receive(t, receiver, time.Second); !ok {
		t.Fatal("expected first test message")
	}
	if err := consumer.Test("gift"); err != nil {
		t.Fatal(err)
	}
	if _, ok := receive(t, receiver, time.Second); !ok {
		t.Fatal("expected second test message")
	}
	reset, ok := receive(t, receiver, time.Second)
	if !ok {
		t.Fatal("expected one reset after the last test")
	}
	if len(reset.Args) != 1 || reset.Args[0] != int32(0) {
		t.Fatalf("unexpected reset args %+v", reset.Args)
	}
	if extra, ok := receive(t, receiver, 250*time.Millisecond); ok {
		t.Fatalf("stale reset timer should be dropped, got %+v", extra)
	}
}

type packetCounter struct {
	net.Conn
	writes int
}

func (c *packetCounter) Write(p []byte) (int, error) {
	c.writes++
	return len(p), nil
}

func TestRetriggerWithoutResetSupersedesPendingReset(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		local, peer := net.Pipe()
		defer peer.Close()
		conn := &packetCounter{Conn: local}
		consumer := New(config.OSCConfig{}, nil)
		consumer.conn = conn
		defer consumer.Stop()
		rule := boolRule("gift", "GiftTrigger", 0, 0)
		for _, delay := range []int{100, 0} {
			rule.ResetAfterMS = delay
			if err := consumer.Apply(config.OSCConfig{Enabled: true, Rules: []config.OSCRule{rule}}); err != nil {
				t.Fatal(err)
			}
			if err := consumer.Test(rule.ID); err != nil {
				t.Fatal(err)
			}
		}
		time.Sleep(time.Second)
		synctest.Wait()
		if conn.writes != 2 {
			t.Fatalf("expected two triggers and no stale reset, got %d packets", conn.writes)
		}
	})
}

func TestTargetSwitchDropsPendingResets(t *testing.T) {
	oldReceiver, oldPort := startReceiver(t)
	newReceiver, newPort := startReceiver(t)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	rule := boolRule("gift", "GiftTrigger", 0, 0)
	rule.ResetAfterMS = 500
	consumer := New(config.OSCConfig{
		Enabled: true, Host: "127.0.0.1", Port: oldPort,
		AddressPrefix: "/avatar/parameters/", Rules: []config.OSCRule{rule},
	}, logger)
	defer consumer.Stop()
	if err := consumer.Test(rule.ID); err != nil {
		t.Fatal(err)
	}
	if _, ok := receive(t, oldReceiver, time.Second); !ok {
		t.Fatal("expected the trigger on the old target")
	}

	rule.ResetAfterMS = 0
	if err := consumer.Apply(config.OSCConfig{
		Enabled: true, Host: "127.0.0.1", Port: newPort,
		AddressPrefix: "/avatar/parameters/", Rules: []config.OSCRule{rule},
	}); err != nil {
		t.Fatal(err)
	}
	if stale, ok := receive(t, newReceiver, time.Second); ok {
		t.Fatalf("a reset scheduled for the old target reached the new target: %+v", stale)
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

func TestInvalidRuleUpdateKeepsPreviousValue(t *testing.T) {
	receiver, port := startReceiver(t)
	rule := config.OSCRule{ID: "gift", Name: "gift", Enabled: true, Param: "Gift", ValueType: "int", Value: "7"}
	cfg := config.OSCConfig{Enabled: true, Host: "127.0.0.1", Port: port, Rules: []config.OSCRule{rule}}
	consumer := New(cfg, slog.New(slog.NewTextHandler(io.Discard, nil)))
	defer consumer.Stop()

	for _, tc := range []struct{ param, value, want string }{
		{"Gift", "nope", "int value"},
		{"", "9", "parameter name"},
	} {
		rule.Param, rule.Value = tc.param, tc.value
		cfg.Rules = []config.OSCRule{rule}
		if err := consumer.Apply(cfg); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Fatalf("expected %q error, got %v", tc.want, err)
		}
	}
	if err := consumer.Test(rule.ID); err != nil {
		t.Fatal(err)
	}
	if got, ok := receive(t, receiver, time.Second); !ok || len(got.Args) != 1 || got.Args[0] != int32(7) {
		t.Fatalf("rejected update changed the active rule: %+v", got)
	}
}

func TestRuleMatchesMultipleScopes(t *testing.T) {
	rule := compiledRule{
		OSCRule: config.OSCRule{
			Enabled:   true,
			Platforms: []string{"bilibili", "kuaishou"},
			Kind:      "gift",
		},
		match: matcher.Rule{Platforms: []string{"bilibili", "kuaishou"}, Kind: "gift"},
	}
	cases := []struct {
		name    string
		message domain.Message
		want    bool
	}{
		{"bilibili gift", domain.Message{Platform: "bilibili", Kind: domain.KindGift}, true},
		{"kuaishou membership", domain.Message{Platform: "kuaishou", Kind: domain.KindMembership}, false},
		{"kuaishou message", domain.Message{Platform: "kuaishou", Kind: domain.KindMessage}, false},
		{"demo gift", domain.Message{Platform: "demo", Kind: domain.KindGift}, false},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			if got := ruleMatches(rule, test.message); got != test.want {
				t.Fatalf("ruleMatches() = %v, want %v", got, test.want)
			}
		})
	}
}

func TestContentRegexMatching(t *testing.T) {
	rules, err := compileRules(config.OSCConfig{
		AddressPrefix: "/avatar/parameters/",
		Rules: []config.OSCRule{
			{
				ID: "chat", Name: "chat", Enabled: true, Platforms: []string{"bilibili"},
				Kind: "message", ContentRegex: "抽奖|上车", Param: "ChatTrigger",
				ValueType: "bool", Value: "true",
			},
			{
				ID: "sc", Name: "sc", Enabled: true, Platforms: []string{"bilibili"},
				Kind: "paid_top", Param: "SuperChat", ValueType: "bool", Value: "true",
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name    string
		message domain.Message
		want    int
	}{
		{"chat match", domain.Message{Platform: "bilibili", Kind: domain.KindMessage, Content: "我要上车"}, 1},
		{"chat miss", domain.Message{Platform: "bilibili", Kind: domain.KindMessage, Content: "普通弹幕"}, 0},
		{"paid top any", domain.Message{Platform: "bilibili", Kind: domain.KindPaidTop, Content: "任意内容"}, 1},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			matched := 0
			for _, rule := range rules {
				if ruleMatches(rule, test.message) {
					matched++
				}
			}
			if matched != test.want {
				t.Fatalf("matched = %d, want %d", matched, test.want)
			}
		})
	}
	if _, err := compileRules(config.OSCConfig{
		AddressPrefix: "/avatar/parameters/",
		Rules:         []config.OSCRule{{ID: "bad", Name: "bad", Enabled: true, Kind: "paid_top", ContentRegex: "(", Param: "Bad", ValueType: "bool", Value: "true"}},
	}); err == nil {
		t.Fatal("invalid regex should fail compilation")
	}
}

func TestEscapeParamName(t *testing.T) {
	cases := map[string]string{
		"GiftTrigger": "GiftTrigger",
		"测试开关":        `\u6d4b\u8bd5\u5f00\u5173`,
		"Gift😀":       `Gift\ud83d\ude00`,
		"VF_帽子/测试":    `VF_\u5e3d\u5b50/\u6d4b\u8bd5`,
	}
	for input, want := range cases {
		if got := escapeParamName(input); got != want {
			t.Errorf("escapeParamName(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestConsumerEscapesNonASCIIParameter(t *testing.T) {
	receiver, port := startReceiver(t)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	consumer := New(config.OSCConfig{
		Enabled: true, Host: "127.0.0.1", Port: port,
		AddressPrefix: "/avatar/parameters/",
		Rules: []config.OSCRule{{
			ID: "toggle", Name: "toggle", Enabled: true, Platforms: []string{"bilibili"}, Kind: "gift",
			Param: "测试开关", ValueType: "bool", Value: "true",
		}},
	}, logger)
	defer consumer.Stop()

	consumer.Consume(domain.Message{Platform: "bilibili", Kind: domain.KindGift})
	message, ok := receive(t, receiver, time.Second)
	if !ok {
		t.Fatal("expected OSC packet for a non-ASCII parameter")
	}
	want := `/avatar/parameters/\u6d4b\u8bd5\u5f00\u5173`
	if message.Address != want {
		t.Fatalf("unexpected address %q, want %q", message.Address, want)
	}
	if len(message.Args) != 1 || message.Args[0] != int32(1) {
		t.Fatalf("unexpected args %+v", message.Args)
	}
}
