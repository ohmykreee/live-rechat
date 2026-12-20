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
	"unicode/utf16"
	"unicode/utf8"

	"github.com/ohmykreee/live-rechat/internal/config"
	"github.com/ohmykreee/live-rechat/internal/domain"
	"github.com/ohmykreee/live-rechat/internal/matcher"
)

type Consumer struct {
	mu          sync.RWMutex
	cfg         config.OSCConfig
	conn        net.Conn
	logger      *slog.Logger
	enabled     bool
	rules       []compiledRule
	status      Status
	ruleGens    map[string]uint64
	resetTimers map[string]*time.Timer
	resetEpoch  uint64
	target      string
	// parameterSeq invalidates in-flight parameter-list fetches whenever the
	// target, prefix, enabled state, or a newer fetch supersedes them.
	parameterSeq uint64
}

type compiledRule struct {
	config.OSCRule
	value      any
	resetValue any
	address    string
	match      matcher.Rule
}

type Status struct {
	Enabled             bool              `json:"enabled"`
	Target              string            `json:"target"`
	Rules               int               `json:"rules"`
	Parameters          []string          `json:"parameters"`
	ParameterTypes      map[string]string `json:"parameter_types"`
	ParametersUpdatedAt time.Time         `json:"parameters_updated_at,omitempty"`
	Sent                uint64            `json:"sent"`
	LastSentAt          time.Time         `json:"last_sent_at,omitempty"`
	LastError           string            `json:"last_error,omitempty"`
}

func New(cfg config.OSCConfig, logger *slog.Logger) *Consumer {
	if logger == nil {
		logger = slog.Default()
	}
	c := &Consumer{
		logger: logger, cfg: cfg,
		status:      Status{Parameters: []string{}, ParameterTypes: map[string]string{}},
		ruleGens:    map[string]uint64{},
		resetTimers: map[string]*time.Timer{},
	}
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
	// A compiled Apply supersedes every pending reset, including when the dial
	// below fails. Compile errors return before this point and leave the
	// active rules and their timers untouched.
	c.cancelResetTimersLocked()
	old := c.cfg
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
			c.target = target
			c.resetEpoch++
			c.reconcileParameterCacheLocked(old)
			return errors.New("cannot connect to the osc target, check the address and port")
		}
		c.conn = conn
	}
	c.cfg = cfg
	c.rules = rules
	c.enabled = cfg.Enabled
	c.target = target
	// Any Apply supersedes resets scheduled for the previous configuration.
	c.resetEpoch++
	c.status.Enabled = cfg.Enabled
	c.status.Target = target
	c.status.Rules = len(rules)
	c.reconcileParameterCacheLocked(old)
	return nil
}

func (c *Consumer) Stop() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.cancelResetTimersLocked()
	c.enabled = false
	c.resetEpoch++
	c.parameterSeq++
	c.clearParametersLocked()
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
	// Rules are ordered by priority. The first match owns the event: lower
	// rules must not fire a second OSC parameter for the same message.
	for _, rule := range rules {
		if !ruleMatches(rule, message) {
			continue
		}
		if err := c.trigger(rule); err != nil && !errors.Is(err, errNotRunning) {
			c.recordError(err)
		}
		break
	}
}

// Snapshot returns diagnostics.
func (c *Consumer) Snapshot() Status {
	c.mu.RLock()
	defer c.mu.RUnlock()
	status := c.status
	status.Parameters = append([]string{}, c.status.Parameters...)
	status.ParameterTypes = make(map[string]string, len(c.status.ParameterTypes))
	for name, valueType := range c.status.ParameterTypes {
		status.ParameterTypes[name] = valueType
	}
	return status
}

// Test sends one configured rule value without needing a live event. It
// follows the rule's reset setting, so a test looks exactly like a real
// trigger on the VRChat side.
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
		return errors.New("osc rule not found")
	}
	if !selected.Enabled {
		return errors.New("osc rule is disabled; enable and save it first")
	}
	return c.trigger(*selected)
}

// trigger sends the rule value and, when the rule asks for it, schedules the
// reset value. Both live events and manual tests go through here.
func (c *Consumer) trigger(rule compiledRule) error {
	packet, err := packMessage(rule.address, rule.value)
	if err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.conn == nil || !c.enabled {
		return errNotRunning
	}
	if _, err := c.conn.Write(packet); err != nil {
		return fmt.Errorf("osc send failed: %w", err)
	}
	c.status.Sent++
	c.status.LastSentAt = time.Now()
	c.status.LastError = ""
	// A successful trigger always supersedes this rule's pending reset, even
	// when it no longer schedules one. The epoch and target are captured under
	// the same lock as the send so a concurrent Apply cannot validate a reset
	// meant for the previous configuration.
	c.cancelResetTimerLocked(rule.ID)
	c.ruleGens[rule.ID]++
	generation := c.ruleGens[rule.ID]
	epoch := c.resetEpoch
	target := c.target
	if rule.ResetAfterMS > 0 {
		c.scheduleResetLocked(rule, generation, epoch, target)
	}
	return nil
}

var errNotRunning = errors.New("vrchat interaction is not enabled, enable and save it first")

// cancelResetTimerLocked stops the rule's pending reset, if any. The caller
// must hold c.mu.
func (c *Consumer) cancelResetTimerLocked(ruleID string) {
	if timer := c.resetTimers[ruleID]; timer != nil {
		timer.Stop()
		delete(c.resetTimers, ruleID)
	}
}

// cancelResetTimersLocked stops every pending reset. The caller must hold c.mu.
func (c *Consumer) cancelResetTimersLocked() {
	for ruleID, timer := range c.resetTimers {
		timer.Stop()
		delete(c.resetTimers, ruleID)
	}
}

// scheduleResetLocked registers the rule's only pending reset timer and
// records it in the map before the lock is released. The caller must hold c.mu.
func (c *Consumer) scheduleResetLocked(rule compiledRule, generation, epoch uint64, target string) {
	var timer *time.Timer
	timer = time.AfterFunc(ruleDuration(rule), func() {
		c.mu.Lock()
		// A callback whose timer was already replaced, canceled or cleared must
		// not touch the rule's current state or remove its newer timer.
		if c.resetTimers[rule.ID] != timer {
			c.mu.Unlock()
			return
		}
		delete(c.resetTimers, rule.ID)
		if c.ruleGens[rule.ID] != generation || c.resetEpoch != epoch || c.target != target || c.conn == nil || !c.enabled {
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
	c.resetTimers[rule.ID] = timer
}

func ruleDuration(rule compiledRule) time.Duration {
	return time.Duration(rule.ResetAfterMS) * time.Millisecond
}

func (c *Consumer) recordError(err error) {
	c.mu.Lock()
	c.status.LastError = err.Error()
	c.mu.Unlock()
	c.logger.Warn("osc send failed", "error", err)
}

func compileRules(cfg config.OSCConfig) ([]compiledRule, error) {
	var out []compiledRule
	prefix := normalizedAddressPrefix(cfg.AddressPrefix)
	for _, rule := range cfg.Rules {
		if strings.TrimSpace(rule.Param) == "" {
			return nil, fmt.Errorf("osc rule \"%s\" is missing a parameter name", rule.Name)
		}
		address := prefix + escapeParamName(strings.Trim(strings.TrimSpace(rule.Param), "/"))
		value, err := parseValue(rule.ValueType, rule.Value)
		if err != nil {
			return nil, fmt.Errorf("osc rule \"%s\": %w", rule.Name, err)
		}
		reset := zeroValue(rule.ValueType)
		if strings.TrimSpace(rule.ResetValue) != "" {
			reset, err = parseValue(rule.ValueType, rule.ResetValue)
			if err != nil {
				return nil, fmt.Errorf("osc rule \"%s\" reset value: %w", rule.Name, err)
			}
		}
		pattern := strings.TrimSpace(rule.ContentRegex)
		if rule.Kind != string(domain.KindMessage) && rule.Kind != string(domain.KindPaidTop) {
			pattern = ""
		}
		if pattern == "" && rule.Kind == string(domain.KindMessage) {
			return nil, fmt.Errorf("osc rule \"%s\" chat messages require a regular expression", rule.Name)
		}
		var contentRegex *regexp.Regexp
		if pattern != "" {
			contentRegex, err = regexp.Compile(pattern)
			if err != nil {
				return nil, fmt.Errorf("osc rule \"%s\" has an invalid regular expression: %w", rule.Name, err)
			}
		}
		out = append(out, compiledRule{
			OSCRule: rule, value: value, resetValue: reset, address: address,
			match: matcher.Rule{
				Platforms: rule.Platforms, Kind: rule.Kind, MappingID: rule.MappingID, MappingName: rule.MappingName,
				ContentRegex: contentRegex, MinAmount: rule.MinAmount, MaxAmount: rule.MaxAmount,
			},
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
			return nil, errors.New("bool value must be true or false")
		}
	case "int":
		n, err := strconv.ParseInt(raw, 10, 32)
		if err != nil {
			return nil, errors.New("int value must fit in a 32-bit integer")
		}
		return int32(n), nil
	case "float":
		f, err := strconv.ParseFloat(raw, 32)
		if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
			return nil, errors.New("invalid float value")
		}
		return float32(f), nil
	default:
		return nil, errors.New("value type must be bool, int or float")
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

func ruleMatches(rule compiledRule, message domain.Message) bool {
	if !rule.Enabled {
		return false
	}
	return rule.match.Match(message)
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
		return nil, errors.New("unsupported osc argument type")
	}
	out := appendOSCString(nil, address)
	out = appendOSCString(out, ","+string(typeTag))
	out = append(out, payload[:]...)
	return out, nil
}

// escapeParamName rewrites non-ASCII runes the way VRChat writes parameter
// addresses: every UTF-16 code unit becomes a literal \uXXXX escape. VRChat
// matches the escaped text, not the raw UTF-8 bytes, so a Chinese parameter
// name only triggers when the address carries these escapes.
func escapeParamName(name string) string {
	ascii := true
	for i := 0; i < len(name); i++ {
		if name[i] >= utf8.RuneSelf {
			ascii = false
			break
		}
	}
	if ascii {
		return name
	}
	var b strings.Builder
	b.Grow(len(name) * 6)
	for _, r := range name {
		if r < utf8.RuneSelf {
			b.WriteByte(byte(r))
			continue
		}
		for _, unit := range utf16.Encode([]rune{r}) {
			b.WriteString("\\u")
			for shift := 12; shift >= 0; shift -= 4 {
				b.WriteByte("0123456789abcdef"[unit>>uint(shift)&0xf])
			}
		}
	}
	return b.String()
}

func appendOSCString(dst []byte, value string) []byte {
	dst = append(dst, value...)
	dst = append(dst, 0)
	for len(dst)%4 != 0 {
		dst = append(dst, 0)
	}
	return dst
}
