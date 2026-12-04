// Package osc forwards mapped live events as OSC UDP messages.
package osc

import (
	"encoding/binary"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"net"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"ohmykreee/live-rechat/internal/config"
	"ohmykreee/live-rechat/internal/domain"
)

type Consumer struct {
	mu       sync.RWMutex
	cfg      config.OSCConfig
	conn     net.Conn
	logger   *slog.Logger
	enabled  bool
	rules    []compiledRule
	status   Status
	ruleGens map[string]uint64
}

type compiledRule struct {
	config.OSCRule
	value        any
	resetValue   any
	address      string
	contentRegex *regexp.Regexp
}

type Status struct {
	Enabled    bool      `json:"enabled"`
	Target     string    `json:"target"`
	Rules      int       `json:"rules"`
	Sent       uint64    `json:"sent"`
	LastSentAt time.Time `json:"last_sent_at,omitempty"`
	LastError  string    `json:"last_error,omitempty"`
}

func New(cfg config.OSCConfig, logger *slog.Logger) *Consumer {
	if logger == nil {
		logger = slog.Default()
	}
	c := &Consumer{logger: logger, cfg: cfg, ruleGens: map[string]uint64{}}
	c.Apply(cfg)
	return c
}

// Apply validates rules and opens a UDP socket if the target changed.
func (c *Consumer) Apply(cfg config.OSCConfig) error {
	rules, err := compileRules(cfg)
	if err != nil {
		return err
	}
	target := net.JoinHostPort(cfg.Host, strconv.Itoa(cfg.Port))
	c.mu.Lock()
	defer c.mu.Unlock()
	oldTarget := net.JoinHostPort(c.cfg.Host, strconv.Itoa(c.cfg.Port))
	needsDial := cfg.Enabled && (c.conn == nil || oldTarget != target)
	if c.conn != nil && (!cfg.Enabled || oldTarget != target) {
		_ = c.conn.Close()
		c.conn = nil
	}
	if needsDial {
		conn, dialErr := net.DialTimeout("udp", target, 3*time.Second)
		if dialErr != nil {
			c.status.LastError = dialErr.Error()
			c.cfg = cfg
			c.rules = rules
			c.enabled = false
			return errors.New("无法连接 OSC 目标，请检查地址和端口")
		}
		c.conn = conn
	}
	c.cfg = cfg
	c.rules = rules
	c.enabled = cfg.Enabled
	c.status.Enabled = cfg.Enabled
	c.status.Target = target
	c.status.Rules = len(rules)
	return nil
}

func (c *Consumer) Stop() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.enabled = false
	if c.conn != nil {
		_ = c.conn.Close()
		c.conn = nil
	}
}

// Consume matches a mapped message against the configured rules.
func (c *Consumer) Consume(message domain.Message) {
	c.mu.Lock()
	if !c.enabled || c.conn == nil {
		c.mu.Unlock()
		return
	}
	rules := append([]compiledRule(nil), c.rules...)
	c.mu.Unlock()
	for _, rule := range rules {
		if !ruleMatches(rule, message) {
			continue
		}
		packet, err := packMessage(rule.address, rule.value)
		if err == nil {
			c.mu.Lock()
			if c.conn != nil && c.enabled {
				_, err = c.conn.Write(packet)
				if err == nil {
					c.status.Sent++
					c.status.LastSentAt = time.Now()
					c.status.LastError = ""
				}
			}
			c.mu.Unlock()
		}
		if err != nil {
			c.recordError(err)
			continue
		}
		if rule.ResetAfterMS > 0 {
			c.scheduleReset(rule)
		}
	}
}

func (c *Consumer) PresenceChanged([]domain.Present) {}

// Snapshot returns diagnostics.
func (c *Consumer) Snapshot() Status {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.status
}

// Test sends one configured rule value without needing a live event.
func (c *Consumer) Test(ruleID string) error {
	c.mu.RLock()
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
		return errors.New("OSC 规则不存在")
	}
	packet, err := packMessage(selected.address, selected.value)
	if err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.conn == nil || !c.enabled {
		return errors.New("VRChat 互动未开启")
	}
	if _, err := c.conn.Write(packet); err != nil {
		return fmt.Errorf("OSC 发送失败：%w", err)
	}
	c.status.Sent++
	c.status.LastSentAt = time.Now()
	return nil
}

func (c *Consumer) scheduleReset(rule compiledRule) {
	c.mu.Lock()
	c.ruleGens[rule.ID]++
	generation := c.ruleGens[rule.ID]
	c.mu.Unlock()
	time.AfterFunc(ruleDuration(rule), func() {
		c.mu.Lock()
		if c.ruleGens[rule.ID] != generation || c.conn == nil || !c.enabled {
			c.mu.Unlock()
			return
		}
		packet, err := packMessage(rule.address, rule.resetValue)
		if err == nil {
			_, err = c.conn.Write(packet)
		}
		c.mu.Unlock()
		if err != nil {
			c.recordError(err)
		}
	})
}

func ruleDuration(rule compiledRule) time.Duration {
	return time.Duration(rule.ResetAfterMS) * time.Millisecond
}

func (c *Consumer) recordError(err error) {
	c.mu.Lock()
	c.status.LastError = err.Error()
	c.mu.Unlock()
	c.logger.Warn("OSC 发送失败", "error", err)
}

func compileRules(cfg config.OSCConfig) ([]compiledRule, error) {
	var out []compiledRule
	prefix := strings.TrimSpace(cfg.AddressPrefix)
	if prefix == "" {
		prefix = "/avatar/parameters/"
	}
	if !strings.HasPrefix(prefix, "/") {
		prefix = "/" + prefix
	}
	if !strings.HasSuffix(prefix, "/") {
		prefix += "/"
	}
	for _, rule := range cfg.Rules {
		if strings.TrimSpace(rule.Param) == "" {
			return nil, fmt.Errorf("OSC 规则“%s”缺少参数名", rule.Name)
		}
		address := prefix + strings.Trim(strings.TrimSpace(rule.Param), "/")
		value, err := parseValue(rule.ValueType, rule.Value)
		if err != nil {
			return nil, fmt.Errorf("OSC 规则“%s”：%w", rule.Name, err)
		}
		reset := zeroValue(rule.ValueType)
		if strings.TrimSpace(rule.ResetValue) != "" {
			reset, err = parseValue(rule.ValueType, rule.ResetValue)
			if err != nil {
				return nil, fmt.Errorf("OSC 规则“%s”的恢复值：%w", rule.Name, err)
			}
		}
		pattern := strings.TrimSpace(rule.ContentRegex)
		if rule.Kind != string(domain.KindMessage) && rule.Kind != string(domain.KindPaidTop) {
			pattern = ""
		}
		if pattern == "" && rule.Kind == string(domain.KindMessage) {
			return nil, fmt.Errorf("OSC 规则“%s”的普通弹幕需要填写正则表达式", rule.Name)
		}
		var contentRegex *regexp.Regexp
		if pattern != "" {
			contentRegex, err = regexp.Compile(pattern)
			if err != nil {
				return nil, fmt.Errorf("OSC 规则“%s”的正则表达式无效：%w", rule.Name, err)
			}
		}
		out = append(out, compiledRule{
			OSCRule: rule, value: value, resetValue: reset, address: address, contentRegex: contentRegex,
		})
	}
	return out, nil
}

func parseValue(valueType, raw string) (any, error) {
	raw = strings.TrimSpace(raw)
	switch valueType {
	case "bool":
		if raw == "" {
			return true, nil
		}
		switch strings.ToLower(raw) {
		case "1", "true", "yes", "on":
			return true, nil
		case "0", "false", "no", "off":
			return false, nil
		default:
			return nil, errors.New("布尔值需为 true 或 false")
		}
	case "int":
		n, err := strconv.ParseInt(raw, 10, 32)
		if err != nil {
			return nil, errors.New("整数值需在 32 位整数范围内")
		}
		return int32(n), nil
	case "float":
		f, err := strconv.ParseFloat(raw, 32)
		if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
			return nil, errors.New("浮点值无效")
		}
		return float32(f), nil
	default:
		return nil, errors.New("值类型需为布尔、整数或浮点")
	}
}

func zeroValue(valueType string) any {
	switch valueType {
	case "int":
		return int32(0)
	case "float":
		return float32(0)
	default:
		return false
	}
}

func scopeMatches(scope []string, value string) bool {
	if len(scope) == 0 {
		return true
	}
	for _, item := range scope {
		if item == value {
			return true
		}
	}
	return false
}

func ruleMatches(rule compiledRule, message domain.Message) bool {
	if !rule.Enabled {
		return false
	}
	if !scopeMatches(rule.Platforms, message.Platform) {
		return false
	}
	if rule.Kind != "" && rule.Kind != "*" && rule.Kind != string(message.Kind) {
		return false
	}
	if rule.contentRegex != nil {
		text := message.Content
		if text == "" {
			text = message.Text
		}
		if !rule.contentRegex.MatchString(text) {
			return false
		}
	}
	if rule.MappingID != "" {
		if message.Mapping == nil || message.Mapping.ID != rule.MappingID {
			return false
		}
	}
	amount := message.Amount
	if amount == 0 {
		if found, ok := domain.MetadataFloat(message.Metadata, "amount"); ok {
			amount = found
		}
	}
	if rule.MinAmount > 0 && amount < rule.MinAmount {
		return false
	}
	if rule.MaxAmount > 0 && amount > rule.MaxAmount {
		return false
	}
	return true
}

// packMessage builds an OSC 1.0 message with one argument.
func packMessage(address string, value any) ([]byte, error) {
	var typeTag byte
	var payload [4]byte
	switch v := value.(type) {
	case bool:
		typeTag = 'i'
		if v {
			binary.BigEndian.PutUint32(payload[:], 1)
		}
	case int32:
		typeTag = 'i'
		binary.BigEndian.PutUint32(payload[:], uint32(v))
	case float32:
		typeTag = 'f'
		binary.BigEndian.PutUint32(payload[:], math.Float32bits(v))
	default:
		return nil, errors.New("不支持的 OSC 参数类型")
	}
	out := appendOSCString(nil, address)
	out = appendOSCString(out, ","+string(typeTag))
	out = append(out, payload[:]...)
	return out, nil
}

func appendOSCString(dst []byte, value string) []byte {
	dst = append(dst, value...)
	dst = append(dst, 0)
	for len(dst)%4 != 0 {
		dst = append(dst, 0)
	}
	return dst
}
