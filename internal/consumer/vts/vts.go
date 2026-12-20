// Package vts connects to one VTube Studio instance and lets matched live
// messages trigger hotkeys or inject input parameter values.
package vts

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ohmykreee/live-rechat/internal/config"
	"github.com/ohmykreee/live-rechat/internal/domain"
	"github.com/ohmykreee/live-rechat/internal/matcher"
)

const (
	// actionQueueSize matches the Coyote consumer's per-connection send queue
	// and VTube Studio's own 32-hotkey pending limit. A full queue drops only
	// the new action, so the middleware and other consumers never block.
	actionQueueSize = 32

	initialRetryDelay    = 2 * time.Second
	maxRetryDelay        = 30 * time.Second
	stableConnection     = 30 * time.Second
	verifyTimeout        = 120 * time.Second
	connectTimeout       = 12 * time.Second
	connectionDisabled   = "disabled"
	connectionUnverified = "unverified"
	connectionConnecting = "connecting"
	connectionConnected  = "connected"
	connectionRetrying   = "retrying"
)

var (
	errNotEnabled   = errors.New("VTube Studio interaction is not enabled, enable and save it first")
	errNotVerified  = errors.New("VTube Studio is not verified, verify and connect it first")
	errNotConnected = errors.New("VTube Studio is not connected, check the instance and reconnect")
)

// Hotkey is one hotkey reported for the model currently loaded in VTube Studio.
type Hotkey struct {
	ID          string `json:"hotkey_id"`
	Name        string `json:"name"`
	Type        string `json:"type"`
	Description string `json:"description"`
	File        string `json:"file,omitempty"`
}

// Parameter is one input parameter reported by VTube Studio. Custom parameters
// include both the ones managed here and parameters created by other plugins.
type Parameter struct {
	Name         string  `json:"name"`
	AddedBy      string  `json:"added_by"`
	Value        float64 `json:"value"`
	Min          float64 `json:"min"`
	Max          float64 `json:"max"`
	DefaultValue float64 `json:"default_value"`
	Custom       bool    `json:"custom"`
}

// Status is shown on the configuration page and in diagnostics.
type Status struct {
	Enabled            bool        `json:"enabled"`
	Verified           bool        `json:"verified"`
	Connected          bool        `json:"connected"`
	Connection         string      `json:"connection"`
	Target             string      `json:"target"`
	Rules              int         `json:"rules"`
	Hotkeys            []Hotkey    `json:"hotkeys"`
	Parameters         []Parameter `json:"parameters"`
	ModelLoaded        bool        `json:"model_loaded"`
	ModelName          string      `json:"model_name"`
	ModelID            string      `json:"model_id"`
	VTubeStudioVersion string      `json:"vtube_studio_version"`
	Sent               uint64      `json:"sent"`
	Missed             uint64      `json:"missed"`
	Dropped            uint64      `json:"dropped"`
	Failed             uint64      `json:"failed"`
	Queued             int         `json:"queued"`
	LastSentAt         time.Time   `json:"last_sent_at,omitempty"`
	HotkeysUpdatedAt   time.Time   `json:"hotkeys_updated_at,omitempty"`
	ParametersUpdated  time.Time   `json:"parameters_updated_at,omitempty"`
	LastError          string      `json:"last_error,omitempty"`
}

type compiledRule struct {
	config.VTSRule
	match matcher.Rule
}

type pendingAction struct {
	generation   uint64
	ruleID       string
	action       string
	hotkeyID     string
	paramName    string
	value        float64
	resetAfterMS int
	resetValue   float64
}

// Consumer owns at most one live VTube Studio connection. Verification tokens
// are stored in the configuration; Apply starts, reconnects, or disconnects the
// single manager goroutine according to the saved instance.
type Consumer struct {
	logger  *slog.Logger
	ctx     context.Context
	cancel  context.CancelFunc
	wg      sync.WaitGroup
	wake    chan struct{}
	actions chan pendingAction

	// dispatchMu serializes sends so a scheduled reset cannot overtake a newer
	// trigger that is already being sent. c.mu may be acquired while holding
	// dispatchMu, but dispatchMu is never acquired while holding c.mu.
	dispatchMu sync.Mutex

	mu sync.RWMutex

	cfg     config.VTSConfig
	rules   []compiledRule
	enabled bool
	client  *vtsClient

	generation uint64
	// resetEpoch changes with configuration and connection lifecycle, but not
	// with queue clearing, so scheduled resets survive QueueCleared.
	resetEpoch           uint64
	resetTimers          map[string]*time.Timer
	ruleGens             map[string]uint64
	connectedAt          time.Time
	retryAt              time.Time
	retryDelay           time.Duration
	refreshPending       bool
	parameterSyncPending bool
	parameterSyncing     bool
	parameterSyncFailed  bool
	handshakeSeq         uint64
	handshakeCancel      context.CancelFunc

	status Status
}

// New creates the consumer and starts its connection and action workers.
func New(cfg config.VTSConfig, logger *slog.Logger) *Consumer {
	if logger == nil {
		logger = slog.Default()
	}
	ctx, cancel := context.WithCancel(context.Background())
	c := &Consumer{
		logger:      logger,
		ctx:         ctx,
		cancel:      cancel,
		wake:        make(chan struct{}, 1),
		actions:     make(chan pendingAction, actionQueueSize),
		resetTimers: make(map[string]*time.Timer),
		ruleGens:    make(map[string]uint64),
		status:      Status{Connection: connectionDisabled, Hotkeys: []Hotkey{}, Parameters: []Parameter{}},
	}
	if err := c.Apply(cfg); err != nil {
		c.logger.Warn("vts config not applied", "error", err)
		c.mu.Lock()
		c.status.LastError = err.Error()
		c.mu.Unlock()
	}
	c.wg.Add(2)
	go c.run()
	go c.actionWorker()
	return c
}

func cloneConfig(cfg config.VTSConfig) config.VTSConfig {
	out := cfg
	out.Parameters = append([]config.VTSParameter(nil), cfg.Parameters...)
	out.Rules = make([]config.VTSRule, len(cfg.Rules))
	for i, rule := range cfg.Rules {
		cloned := rule
		cloned.Platforms = append([]string(nil), rule.Platforms...)
		out.Rules[i] = cloned
	}
	return out
}

func configFingerprint(cfg config.VTSConfig) string {
	return cfg.Host + "\x00" + strconv.Itoa(cfg.Port) + "\x00" + cfg.AuthenticationToken
}

func sameParameters(a, b []config.VTSParameter) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// Apply compiles rules and reconciles the connection. Rules or parameters can
// change without reconnecting; changing the instance, token, or enabled state
// closes the current connection first so only one VTS instance is ever used.
func (c *Consumer) Apply(cfg config.VTSConfig) error {
	rules, err := compileRules(cfg)
	if err != nil {
		return err
	}
	cfg = cloneConfig(cfg)

	c.mu.Lock()
	defer c.mu.Unlock()
	// Every applied configuration supersedes resets scheduled for the previous
	// one. A failed compile returns above and leaves them untouched.
	c.invalidateResetsLocked()

	old := c.cfg
	sameTarget := old.Host == cfg.Host && old.Port == cfg.Port && old.AuthenticationToken == cfg.AuthenticationToken
	paramsChanged := !sameParameters(old.Parameters, cfg.Parameters)

	c.cfg = cfg
	c.rules = rules
	c.enabled = cfg.Enabled
	c.status.Enabled = cfg.Enabled
	c.status.Verified = cfg.AuthenticationToken != ""
	c.status.Rules = len(rules)
	c.status.Target = net.JoinHostPort(cfg.Host, strconv.Itoa(cfg.Port))

	switch {
	case !cfg.Enabled:
		c.closeClientLocked()
		c.clearLiveAssetsLocked()
		c.retryAt = time.Time{}
		c.refreshPending = false
		c.parameterSyncPending = false
		c.parameterSyncFailed = false
		c.status.Connection = connectionDisabled
		c.status.LastError = ""
	case cfg.AuthenticationToken == "":
		c.closeClientLocked()
		c.clearLiveAssetsLocked()
		c.retryAt = time.Time{}
		c.refreshPending = false
		c.parameterSyncPending = false
		c.parameterSyncFailed = false
		c.status.Connection = connectionUnverified
		c.status.LastError = ""
	default:
		if !sameTarget {
			c.closeClientLocked()
			c.clearLiveAssetsLocked()
			c.retryAt = time.Time{}
			c.retryDelay = 0
			c.refreshPending = false
			c.parameterSyncPending = false
			c.parameterSyncFailed = false
			c.status.Connection = connectionConnecting
			c.status.LastError = ""
		} else if !old.Enabled {
			c.retryAt = time.Time{}
			c.status.Connection = connectionConnecting
		}
		if c.client == nil && c.status.Connection == "" {
			c.status.Connection = connectionConnecting
		}
		if paramsChanged {
			c.parameterSyncFailed = false
		}
		if paramsChanged || c.parameterSyncFailed || c.parameterSyncing {
			c.parameterSyncPending = true
		}
	}
	c.signal()
	return nil
}

// closeClientLocked invalidates queued actions and releases the active
// connection. The caller must hold c.mu.
func (c *Consumer) closeClientLocked() {
	c.invalidateResetsLocked()
	c.cancelHandshakeLocked()
	if c.client != nil {
		old := c.client
		c.client = nil
		old.close()
	}
	c.generation++
	c.connectedAt = time.Time{}
	c.status.Connected = false
}

func (c *Consumer) cancelHandshakeLocked() {
	if c.handshakeCancel != nil {
		c.handshakeCancel()
		c.handshakeCancel = nil
	}
}

func (c *Consumer) clearLiveAssetsLocked() {
	c.status.Hotkeys = []Hotkey{}
	c.status.Parameters = []Parameter{}
	c.status.ModelLoaded = false
	c.status.ModelName = ""
	c.status.ModelID = ""
	c.status.HotkeysUpdatedAt = time.Time{}
	c.status.ParametersUpdated = time.Time{}
}

func (c *Consumer) signal() {
	select {
	case c.wake <- struct{}{}:
	default:
	}
}

// Stop cancels the workers, closes the WebSocket, and waits for them to exit.
func (c *Consumer) Stop() {
	c.mu.Lock()
	c.invalidateResetsLocked()
	c.enabled = false
	c.status.Enabled = false
	cancel := c.cancel
	c.cancel = nil
	c.mu.Unlock()
	if cancel == nil {
		return
	}
	cancel()
	c.wg.Wait()
	c.mu.Lock()
	c.closeClientLocked()
	c.status.Connection = connectionDisabled
	c.mu.Unlock()
}

// QueueCleared discards queued actions that have not started sending. Scheduled
// parameter resets, like OSC reset timers, are not canceled by clearing queues.
// The connection and the configured parameters stay intact.
func (c *Consumer) QueueCleared() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.generation++
	// A blocked in-flight action must not keep the freed queue slots occupied
	// by actions that were cleared.
	for {
		select {
		case <-c.actions:
		default:
			return
		}
	}
}

// Verify asks VTube Studio for a new plugin token. The user must approve the
// plugin prompt inside VTube Studio. An existing verification must be forgotten
// first, which keeps this consumer bound to one instance.
func (c *Consumer) Verify(ctx context.Context) (string, error) {
	c.mu.RLock()
	cfg := c.cfg
	enabled := c.enabled
	c.mu.RUnlock()
	if !enabled {
		return "", errNotEnabled
	}
	if cfg.AuthenticationToken != "" {
		return "", errors.New("VTube Studio is already verified; forget the current verification before connecting another instance")
	}
	ctx, cancel := context.WithTimeout(ctx, verifyTimeout)
	defer cancel()

	client, err := dialVTS(ctx, cfg.Host, cfg.Port)
	if err != nil {
		return "", verificationError(err)
	}
	defer client.close()
	if _, err := requestAPIState(ctx, client); err != nil {
		return "", verificationError(err)
	}
	token, err := requestAuthenticationToken(ctx, client)
	if err != nil {
		return "", verificationError(err)
	}
	if err := authenticate(ctx, client, token); err != nil {
		return "", verificationError(err)
	}
	return token, nil
}

func verificationError(err error) error {
	if errors.Is(err, context.DeadlineExceeded) {
		return errors.New("VTube Studio verification timed out; confirm the plugin permission prompt in VTube Studio and try again")
	}
	if errors.Is(err, context.Canceled) {
		return errors.New("VTube Studio verification was cancelled; try again")
	}
	return err
}

// Reconnect drops the active socket and reconnects immediately with the saved
// verification. A successful login restores hotkeys and params automatically.
func (c *Consumer) Reconnect() error {
	c.mu.Lock()
	if !c.enabled {
		c.mu.Unlock()
		return errNotEnabled
	}
	if c.cfg.AuthenticationToken == "" {
		c.mu.Unlock()
		return errNotVerified
	}
	old := c.client
	c.client = nil
	c.generation++
	c.invalidateResetsLocked()
	c.connectedAt = time.Time{}
	c.retryAt = time.Time{}
	c.retryDelay = 0
	c.refreshPending = false
	c.parameterSyncPending = false
	c.parameterSyncFailed = false
	c.status.Connected = false
	c.status.Connection = connectionConnecting
	c.status.LastError = ""
	c.clearLiveAssetsLocked()
	c.cancelHandshakeLocked()
	c.mu.Unlock()
	if old != nil {
		old.close()
	}
	c.signal()
	return nil
}

// Refresh re-reads hotkeys and input parameters from the connected instance.
func (c *Consumer) Refresh(ctx context.Context) error {
	c.mu.RLock()
	client := c.client
	enabled := c.enabled
	c.mu.RUnlock()
	if !enabled {
		return errNotEnabled
	}
	if client == nil {
		return errNotConnected
	}
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	if err := c.refreshAssets(ctx, client); err != nil {
		c.recordErrorFor(client, err)
		return err
	}
	return nil
}

// Consume matches a mapped message against the rule list. The first match owns
// the event, matching the other rule consumers.
func (c *Consumer) Consume(message domain.Message) {
	c.mu.RLock()
	if !c.enabled {
		c.mu.RUnlock()
		return
	}
	rules := append([]compiledRule(nil), c.rules...)
	c.mu.RUnlock()
	for _, rule := range rules {
		if rule.Enabled && rule.match.Match(message) {
			c.submit(rule)
			return
		}
	}
}

func (c *Consumer) submit(rule compiledRule) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.enabled {
		return
	}
	if c.client == nil || c.status.Connection != connectionConnected {
		c.status.Missed++
		return
	}
	action := pendingAction{
		generation:   c.generation,
		ruleID:       rule.ID,
		action:       rule.Action,
		hotkeyID:     rule.HotkeyID,
		paramName:    rule.ParameterName,
		value:        rule.Value,
		resetAfterMS: rule.ResetAfterMS,
		resetValue:   rule.ResetValue,
	}
	select {
	case c.actions <- action:
	default:
		c.status.Dropped++
		c.status.LastError = "VTube Studio action queue is full; the trigger was dropped"
		c.logger.Warn("vts action queue full")
	}
}

// Test performs one configured rule immediately, without waiting for a live
// event. It uses the same hotkey and parameter requests as a matched message.
func (c *Consumer) Test(ctx context.Context, ruleID string) error {
	c.mu.RLock()
	enabled := c.enabled
	client := c.client
	epoch := c.resetEpoch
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
		return errors.New("VTube Studio rule not found")
	}
	if !selected.Enabled {
		return errors.New("VTube Studio rule is disabled; enable and save it first")
	}
	if !enabled {
		return errNotEnabled
	}
	if client == nil {
		return errNotConnected
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	action := pendingAction{
		ruleID:       selected.ID,
		action:       selected.Action,
		hotkeyID:     selected.HotkeyID,
		paramName:    selected.ParameterName,
		value:        selected.Value,
		resetAfterMS: selected.ResetAfterMS,
		resetValue:   selected.ResetValue,
	}
	c.dispatchMu.Lock()
	defer c.dispatchMu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := performAction(ctx, client, action); err != nil {
		c.mu.Lock()
		c.status.Failed++
		if c.client == client {
			c.status.LastError = err.Error()
		}
		c.mu.Unlock()
		return err
	}
	c.finishActionSuccess(client, action, epoch)
	return nil
}

// Snapshot returns a copy of the status safe for concurrent readers.
func (c *Consumer) Snapshot() Status {
	c.mu.RLock()
	defer c.mu.RUnlock()
	status := c.status
	status.Queued = len(c.actions)
	status.Hotkeys = append([]Hotkey{}, c.status.Hotkeys...)
	status.Parameters = append([]Parameter{}, c.status.Parameters...)
	if status.Hotkeys == nil {
		status.Hotkeys = []Hotkey{}
	}
	if status.Parameters == nil {
		status.Parameters = []Parameter{}
	}
	return status
}

type runWork struct {
	connect bool
	client  *vtsClient
	refresh bool
	sync    bool
}

func (c *Consumer) nextWork() runWork {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.enabled || c.cfg.AuthenticationToken == "" {
		return runWork{}
	}
	if c.client == nil {
		if !c.retryAt.IsZero() && time.Now().Before(c.retryAt) {
			return runWork{}
		}
		c.retryAt = time.Time{}
		c.status.Connection = connectionConnecting
		return runWork{connect: true}
	}
	work := runWork{client: c.client}
	if c.refreshPending {
		c.refreshPending = false
		work.refresh = true
	}
	if c.parameterSyncPending {
		c.parameterSyncPending = false
		c.parameterSyncing = true
		work.sync = true
	}
	return work
}

func (c *Consumer) run() {
	defer c.wg.Done()
	for {
		if c.ctx.Err() != nil {
			c.mu.Lock()
			c.closeClientLocked()
			c.mu.Unlock()
			return
		}
		work := c.nextWork()
		if work.connect {
			c.connectOnce()
			continue
		}
		if work.client != nil && work.sync {
			c.syncConfiguredParameters(work.client)
		}
		if work.client != nil && work.refresh {
			ctx, cancel := context.WithTimeout(c.ctx, requestTimeout)
			err := c.refreshAssets(ctx, work.client)
			cancel()
			if err != nil {
				c.recordErrorFor(work.client, err)
			}
		}
		if work.connect || work.sync || work.refresh {
			continue
		}

		var clientDone <-chan struct{}
		client := work.client
		if client != nil {
			clientDone = client.done
		}
		c.mu.RLock()
		retryAt := c.retryAt
		c.mu.RUnlock()
		wait := time.Hour
		if client == nil && !retryAt.IsZero() {
			wait = time.Until(retryAt)
			if wait < 0 {
				wait = 0
			}
		}
		timer := time.NewTimer(wait)
		select {
		case <-c.ctx.Done():
			timer.Stop()
			c.mu.Lock()
			c.closeClientLocked()
			c.mu.Unlock()
			return
		case <-c.wake:
			timer.Stop()
		case <-clientDone:
			timer.Stop()
			c.disconnected(client)
		case <-timer.C:
		}
	}
}

func (c *Consumer) connectOnce() {
	c.mu.Lock()
	cfg := c.cfg
	fp := configFingerprint(cfg)
	if !c.enabled || cfg.AuthenticationToken == "" || c.client != nil {
		c.mu.Unlock()
		return
	}
	c.handshakeSeq++
	attempt := c.handshakeSeq
	ctx, cancel := context.WithTimeout(c.ctx, connectTimeout)
	c.handshakeCancel = cancel
	c.mu.Unlock()
	defer func() {
		cancel()
		c.mu.Lock()
		if c.handshakeSeq == attempt {
			c.handshakeCancel = nil
		}
		c.mu.Unlock()
	}()

	client, err := dialVTS(ctx, cfg.Host, cfg.Port)
	if err != nil {
		if errors.Is(ctx.Err(), context.Canceled) {
			return
		}
		c.connectFailed(fp, err)
		return
	}
	state, err := requestAPIState(ctx, client)
	if err != nil {
		client.close()
		if errors.Is(ctx.Err(), context.Canceled) {
			return
		}
		c.connectFailed(fp, err)
		return
	}
	if errors.Is(ctx.Err(), context.Canceled) {
		client.close()
		return
	}
	if err := authenticate(ctx, client, cfg.AuthenticationToken); err != nil {
		client.close()
		if errors.Is(ctx.Err(), context.Canceled) {
			return
		}
		c.connectFailed(fp, err)
		return
	}

	c.mu.Lock()
	if !c.enabled || c.cfg.AuthenticationToken == "" || configFingerprint(c.cfg) != fp {
		c.mu.Unlock()
		client.close()
		return
	}
	if c.client != nil {
		old := c.client
		c.client = nil
		old.close()
	}
	c.client = client
	c.generation++
	c.invalidateResetsLocked()
	c.connectedAt = time.Now()
	c.retryAt = time.Time{}
	c.parameterSyncFailed = false
	c.status.Connected = true
	c.status.Connection = connectionConnected
	c.status.LastError = ""
	c.status.VTubeStudioVersion = state.VTubeStudioVer
	c.refreshPending = true
	c.parameterSyncPending = true
	c.mu.Unlock()

	client.setOnEvent(func(message envelope) {
		c.handleEvent(client, message)
	})
	subCtx, cancelSubscribe := context.WithTimeout(c.ctx, requestTimeout)
	if err := subscribeModelLoaded(subCtx, client); err != nil {
		c.logger.Warn("vts model change subscription failed", "error", err)
	}
	cancelSubscribe()
	c.signal()
}

func (c *Consumer) connectFailed(fp string, err error) {
	if c.ctx.Err() != nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.enabled || c.cfg.AuthenticationToken == "" || configFingerprint(c.cfg) != fp || c.client != nil {
		return
	}
	if c.retryDelay < initialRetryDelay {
		c.retryDelay = initialRetryDelay
	}
	c.retryAt = time.Now().Add(c.retryDelay)
	c.retryDelay *= 2
	if c.retryDelay > maxRetryDelay {
		c.retryDelay = maxRetryDelay
	}
	c.clearLiveAssetsLocked()
	c.status.Connected = false
	c.status.Connection = connectionRetrying
	c.status.LastError = err.Error()
	c.logger.Warn("vts connection failed", "target", net.JoinHostPort(c.cfg.Host, strconv.Itoa(c.cfg.Port)), "error", err)
}

func (c *Consumer) disconnected(client *vtsClient) {
	c.mu.Lock()
	if c.client != client {
		c.mu.Unlock()
		return
	}
	err := client.error()
	wasStable := time.Since(c.connectedAt) >= stableConnection
	c.client = nil
	c.generation++
	c.invalidateResetsLocked()
	c.connectedAt = time.Time{}
	c.refreshPending = false
	c.parameterSyncPending = false
	c.parameterSyncFailed = false
	c.clearLiveAssetsLocked()
	c.status.Connected = false

	if !c.enabled {
		c.status.Connection = connectionDisabled
		c.retryAt = time.Time{}
		c.mu.Unlock()
		return
	}
	if c.cfg.AuthenticationToken == "" {
		c.status.Connection = connectionUnverified
		c.retryAt = time.Time{}
		c.mu.Unlock()
		return
	}
	if wasStable || c.retryDelay < initialRetryDelay {
		c.retryDelay = initialRetryDelay
	}
	c.retryAt = time.Now().Add(c.retryDelay)
	c.retryDelay *= 2
	if c.retryDelay > maxRetryDelay {
		c.retryDelay = maxRetryDelay
	}
	c.status.Connection = connectionRetrying
	if err != nil {
		c.status.LastError = err.Error()
	}
	c.mu.Unlock()
	c.logger.Warn("vts connection lost", "error", err)
}

func (c *Consumer) handleEvent(client *vtsClient, message envelope) {
	if message.MessageType != "ModelLoadedEvent" {
		return
	}
	var data struct {
		ModelLoaded bool   `json:"modelLoaded"`
		ModelName   string `json:"modelName"`
		ModelID     string `json:"modelID"`
	}
	if err := json.Unmarshal(message.Data, &data); err != nil {
		return
	}
	c.mu.Lock()
	if c.client != client {
		c.mu.Unlock()
		return
	}
	c.status.ModelLoaded = data.ModelLoaded
	c.status.ModelName = boundedText(data.ModelName, 256)
	c.status.ModelID = boundedText(data.ModelID, 64)
	c.refreshPending = true
	c.mu.Unlock()
	c.signal()
}

func (c *Consumer) syncConfiguredParameters(client *vtsClient) {
	c.mu.RLock()
	parameters := append([]config.VTSParameter(nil), c.cfg.Parameters...)
	c.mu.RUnlock()
	ctx, cancel := context.WithTimeout(c.ctx, 30*time.Second)
	defer cancel()
	var failure error
	for _, parameter := range parameters {
		if err := createParameter(ctx, client, parameter); err != nil {
			if failure == nil {
				failure = fmt.Errorf("cannot create VTube Studio parameter %q: %w", parameter.Name, err)
			}
		}
	}
	c.mu.Lock()
	c.parameterSyncing = false
	if c.client == client {
		c.parameterSyncFailed = failure != nil
		if failure != nil {
			c.status.LastError = failure.Error()
		}
		c.refreshPending = true
	}
	c.mu.Unlock()
	if failure != nil {
		c.logger.Warn("vts parameter creation failed", "error", failure)
	}
	c.signal()
}

func (c *Consumer) refreshAssets(ctx context.Context, client *vtsClient) error {
	hotkeysData, hotkeys, err := fetchHotkeys(ctx, client)
	if err != nil {
		return err
	}
	parameters, err := fetchParameters(ctx, client)
	if err != nil {
		return err
	}
	now := time.Now()
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.client != client {
		return nil
	}
	c.status.Hotkeys = hotkeys
	c.status.ModelLoaded = hotkeysData.ModelLoaded
	c.status.ModelName = boundedText(hotkeysData.ModelName, 256)
	c.status.ModelID = boundedText(hotkeysData.ModelID, 64)
	c.status.HotkeysUpdatedAt = now
	c.status.Parameters = parameters
	c.status.ParametersUpdated = now
	return nil
}

func (c *Consumer) recordErrorFor(client *vtsClient, err error) {
	if err == nil {
		return
	}
	c.mu.Lock()
	if c.client == client {
		c.status.LastError = err.Error()
	}
	c.mu.Unlock()
}

func (c *Consumer) cancelResetTimerLocked(ruleID string) {
	if timer := c.resetTimers[ruleID]; timer != nil {
		timer.Stop()
		delete(c.resetTimers, ruleID)
	}
}

// invalidateResetsLocked stops every scheduled reset and also invalidates
// callbacks that already fired and are waiting to send. The caller must hold c.mu.
func (c *Consumer) invalidateResetsLocked() {
	for ruleID, timer := range c.resetTimers {
		timer.Stop()
		delete(c.resetTimers, ruleID)
	}
	c.resetEpoch++
}

// finishActionSuccess records a successful action and, for a rule with a
// positive reset delay, replaces that rule's pending reset. Parameter rules
// reset by injecting resetValue; hotkey rules reset by triggering the same
// hotkey again. The caller must hold c.dispatchMu. A reset is only scheduled
// when the connection and reset epoch captured before the send are still
// current. Clearing the action queue does not change that epoch, so an
// already-sent action keeps its reset.
func (c *Consumer) finishActionSuccess(client *vtsClient, action pendingAction, epoch uint64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.status.Sent++
	c.status.LastSentAt = time.Now()
	if c.client == client {
		c.status.LastError = ""
	}
	if !c.enabled || c.client != client || c.resetEpoch != epoch {
		return
	}
	c.cancelResetTimerLocked(action.ruleID)
	c.ruleGens[action.ruleID]++
	ruleGeneration := c.ruleGens[action.ruleID]
	if action.resetAfterMS <= 0 {
		return
	}
	c.resetTimers[action.ruleID] = time.AfterFunc(time.Duration(action.resetAfterMS)*time.Millisecond, func() {
		c.runScheduledReset(client, action, epoch, ruleGeneration)
	})
}

// runScheduledReset injects the reset value or triggers the hotkey again unless
// the timer was superseded or its connection or configuration is no longer
// current. Reset requests extend an already-triggered action, so they update
// LastError on failure but do not change the action counters.
func (c *Consumer) runScheduledReset(client *vtsClient, action pendingAction, epoch, ruleGeneration uint64) {
	c.dispatchMu.Lock()
	defer c.dispatchMu.Unlock()

	c.mu.Lock()
	if c.resetTimers[action.ruleID] == nil || c.ruleGens[action.ruleID] != ruleGeneration {
		c.mu.Unlock()
		return
	}
	delete(c.resetTimers, action.ruleID)
	valid := c.enabled && c.client == client && c.resetEpoch == epoch &&
		c.ruleGens[action.ruleID] == ruleGeneration
	c.mu.Unlock()
	if !valid {
		return
	}

	resetAction := action
	resetAction.value = action.resetValue
	if err := performAction(c.ctx, client, resetAction); err != nil {
		resetErr := fmt.Errorf("cannot reset VTube Studio parameter %q: %w", action.paramName, err)
		if action.action == "hotkey" {
			resetErr = fmt.Errorf("cannot trigger VTube Studio hotkey %q again: %w", action.hotkeyID, err)
		}
		c.mu.Lock()
		if c.client == client && c.resetEpoch == epoch {
			c.status.LastError = resetErr.Error()
		}
		c.mu.Unlock()
		c.logger.Warn("vts scheduled reset failed", "rule_id", action.ruleID, "action", action.action, "error", err)
	}
}

func performAction(ctx context.Context, client *vtsClient, action pendingAction) error {
	callCtx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	switch action.action {
	case "hotkey":
		return triggerHotkey(callCtx, client, action.hotkeyID)
	case "parameter":
		return injectParameter(callCtx, client, action.paramName, action.value)
	default:
		return fmt.Errorf("unknown VTube Studio action %q", action.action)
	}
}

func (c *Consumer) actionWorker() {
	defer c.wg.Done()
	for {
		select {
		case <-c.ctx.Done():
			return
		case action := <-c.actions:
			c.dispatchMu.Lock()
			c.mu.RLock()
			enabled := c.enabled
			client := c.client
			generation := c.generation
			epoch := c.resetEpoch
			configured := c.actionStillConfiguredLocked(action)
			c.mu.RUnlock()
			if !enabled || client == nil || action.generation != generation || !configured {
				// Clearing the queue or losing the connection invalidates
				// pending actions without counting them as queue-full drops,
				// matching the other consumer queues.
				c.dispatchMu.Unlock()
				continue
			}
			err := performAction(c.ctx, client, action)
			if err == nil {
				c.finishActionSuccess(client, action, epoch)
				c.dispatchMu.Unlock()
				continue
			}
			c.mu.Lock()
			current := c.client == client && c.generation == action.generation
			c.status.Failed++
			if current {
				c.status.LastError = err.Error()
			}
			c.mu.Unlock()
			c.dispatchMu.Unlock()
			if current {
				c.logger.Warn("vts action failed", "rule_id", action.ruleID, "error", err)
			}
		}
	}
}

func (c *Consumer) actionStillConfiguredLocked(action pendingAction) bool {
	for _, rule := range c.rules {
		if rule.ID != action.ruleID || !rule.Enabled {
			continue
		}
		if rule.Action == action.action &&
			rule.HotkeyID == action.hotkeyID &&
			rule.ParameterName == action.paramName &&
			rule.Value == action.value &&
			rule.ResetAfterMS == action.resetAfterMS &&
			rule.ResetValue == action.resetValue {
			return true
		}
	}
	return false
}

func compileRules(cfg config.VTSConfig) ([]compiledRule, error) {
	rules := make([]compiledRule, 0, len(cfg.Rules))
	for _, rule := range cfg.Rules {
		label := vtsRuleLabel(rule)
		if rule.Action != "hotkey" && rule.Action != "parameter" {
			return nil, fmt.Errorf("vts rule %q has invalid action %q", label, rule.Action)
		}
		pattern := rule.ContentRegex
		if rule.Kind != string(domain.KindMessage) && rule.Kind != string(domain.KindPaidTop) {
			pattern = ""
		}
		if strings.TrimSpace(pattern) == "" && rule.Kind == string(domain.KindMessage) {
			return nil, fmt.Errorf("vts rule %q chat messages require a regular expression", label)
		}
		var contentRegex *regexp.Regexp
		if strings.TrimSpace(pattern) != "" {
			compiled, err := regexp.Compile(pattern)
			if err != nil {
				return nil, fmt.Errorf("vts rule %q has an invalid regular expression: %w", label, err)
			}
			contentRegex = compiled
		}
		if rule.Action == "hotkey" && strings.TrimSpace(rule.HotkeyID) == "" {
			return nil, fmt.Errorf("vts rule %q must select a hotkey", label)
		}
		if rule.Action == "parameter" && strings.TrimSpace(rule.ParameterName) == "" {
			return nil, fmt.Errorf("vts rule %q must select a parameter", label)
		}
		rules = append(rules, compiledRule{
			VTSRule: rule,
			match: matcher.Rule{
				Platforms: rule.Platforms, Kind: rule.Kind, MappingID: rule.MappingID, MappingName: rule.MappingName,
				ContentRegex: contentRegex, MinAmount: rule.MinAmount, MaxAmount: rule.MaxAmount,
			},
		})
	}
	return rules, nil
}

func vtsRuleLabel(rule config.VTSRule) string {
	if name := strings.TrimSpace(rule.Name); name != "" {
		return name
	}
	return rule.ID
}
