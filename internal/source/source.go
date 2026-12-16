// Package source defines the input-layer contract and restart supervision.
package source

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/ohmykreee/live-rechat/internal/domain"
)

// Runtime is handed to an input source for the duration of one connection.
type Runtime interface {
	Emit(event domain.Event)
	// Connected reports that the source can now receive room events.
	Connected(detail string)
	// Warn records a recoverable limitation without dropping the connection.
	Warn(detail string)
	// CachedGiftCatalog returns the persisted platform gift list for this run.
	CachedGiftCatalog(platform string) []domain.GiftItem
	// NeedsGiftCatalog reports whether this connection should fetch a catalog.
	// The app arms one fetch when a catalog platform is enabled, including at
	// process startup, and the persisted catalog is missing, stale, or has no
	// gift mappings.
	NeedsGiftCatalog(platform string) bool
	// SaveGiftCatalog persists a fetched catalog and creates missing mappings.
	SaveGiftCatalog(platform string, items []domain.GiftItem) error
}

// RiskControlReporter is implemented by the supervisor runtime so a source can
// flag a platform-side login/risk-control rejection separately from a normal
// connection failure.
type RiskControlReporter interface {
	RiskControl(detail string)
}

// CredentialWriter is implemented by the supervisor runtime so a source can
// persist rotated OAuth tokens back to the local configuration.
type CredentialWriter interface {
	SaveCredentials(platform string, values map[string]string)
}

// CatalogHooks connects input sources to the local gift catalog store.
type CatalogHooks struct {
	Cached       func(platform string) []domain.GiftItem
	NeedsRefresh func(platform string) bool
	Save         func(platform string, items []domain.GiftItem) error
}

// GiftCatalogRefresher is implemented by sources that can fetch a fresh gift
// catalog without interrupting their live connection. The source replaces its
// in-memory lookup before saving the catalog through runtime.
type GiftCatalogRefresher interface {
	RefreshGiftCatalog(ctx context.Context, runtime Runtime) error
}

// Source connects to one platform using exactly one method. Run blocks until
// the context is cancelled or the connection fails.
type Source interface {
	ID() string
	Platform() string
	Method() string
	Run(ctx context.Context, runtime Runtime) error
}

// Status is safe to send to the configuration UI.
type Status struct {
	ID          string    `json:"id"`
	Platform    string    `json:"platform"`
	Method      string    `json:"method"`
	State       string    `json:"state"` // connecting | online | retrying | error | stopped
	Detail      string    `json:"detail,omitempty"`
	LastError   string    `json:"last_error,omitempty"`
	Warnings    []string  `json:"warnings,omitempty"`
	RiskControl bool      `json:"risk_control,omitempty"`
	Since       time.Time `json:"since"`
	LastEventAt time.Time `json:"last_event_at,omitempty"`
	Attempts    int       `json:"attempts"`
}

// Spec describes a configured source instance. Fingerprint changes cause a restart.
type Spec struct {
	ID          string
	Fingerprint string
	Build       func() (Source, error)
}

// EmitFunc receives normalized input events before mapping.
type EmitFunc func(domain.Event)

// Manager supervises enabled source instances and retries failed connections.
type Manager struct {
	mu          sync.Mutex
	emit        EmitFunc
	catalog     CatalogHooks
	credentials func(platform string, values map[string]string)
	logger      *slog.Logger
	entries     map[string]*entry
	updated     func()
	closed      bool
}

type entry struct {
	spec      Spec
	source    Source
	cancel    context.CancelFunc
	state     Status
	connected bool
	stopped   bool
}

// NewManager creates a supervisor. emit is called from source goroutines.
// credentials may be nil; it persists rotated tokens for sources that support
// token refresh.
func NewManager(emit EmitFunc, catalog CatalogHooks, credentials func(platform string, values map[string]string), logger *slog.Logger, updated func()) *Manager {
	return &Manager{
		emit:        emit,
		catalog:     catalog,
		credentials: credentials,
		logger:      logger,
		entries:     map[string]*entry{},
		updated:     updated,
	}
}

// Apply starts new or changed sources and stops removed ones. Sources whose
// specs are unchanged keep running.
func (m *Manager) Apply(specs []Spec) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return
	}
	next := make(map[string]Spec, len(specs))
	for _, spec := range specs {
		next[spec.ID] = spec
	}
	for id, existing := range m.entries {
		spec, keep := next[id]
		if keep && spec.Fingerprint == existing.spec.Fingerprint && !existing.stopped {
			continue
		}
		m.stopLocked(id, "configuration updated")
	}
	for id, spec := range next {
		if existing, ok := m.entries[id]; ok && !existing.stopped {
			continue
		}
		if _, ok := m.entries[id]; ok {
			delete(m.entries, id)
		}
		m.startLocked(spec)
	}
}

func (m *Manager) startLocked(spec Spec) {
	src, err := spec.Build()
	if err != nil {
		m.entries[spec.ID] = &entry{
			spec:    spec,
			stopped: true,
			state: Status{
				ID:        spec.ID,
				State:     "error",
				LastError: err.Error(),
				Detail:    "invalid configuration",
				Since:     time.Now(),
			},
		}
		m.logger.Error("source config invalid", "source", spec.ID, "error", err)
		return
	}
	runCtx, cancel := context.WithCancel(context.Background())
	e := &entry{
		spec:   spec,
		source: src,
		cancel: cancel,
		state: Status{
			ID:       spec.ID,
			Platform: src.Platform(),
			Method:   src.Method(),
			State:    "connecting",
			Detail:   "connecting",
			Since:    time.Now(),
		},
	}
	m.entries[spec.ID] = e
	go m.supervise(runCtx, e)
}

func (m *Manager) supervise(ctx context.Context, e *entry) {
	backoff := 2 * time.Second
	for {
		if ctx.Err() != nil {
			return
		}
		started := time.Now()
		m.setStatus(e, func(s *Status) {
			s.State = "connecting"
			s.Detail = "connecting"
			s.Since = started
			s.Warnings = nil
		})
		err := e.source.Run(ctx, managerRuntime{ctx: ctx, manager: m, entry: e})
		if ctx.Err() != nil {
			m.setStatus(e, func(s *Status) {
				s.State = "stopped"
				s.Detail = "stopped"
			})
			return
		}
		// A source that stayed healthy for a while starts over with a short delay.
		if time.Since(started) > 30*time.Second {
			backoff = 2 * time.Second
		}
		m.mu.Lock()
		if e.stopped || m.entries[e.spec.ID] != e {
			m.mu.Unlock()
			return
		}
		e.state.Attempts++
		e.state.LastError = "connection lost"
		if err != nil {
			e.state.LastError = err.Error()
		}
		e.state.State = "retrying"
		e.state.Detail = fmt.Sprintf("reconnecting in %d seconds", int(backoff/time.Second))
		e.state.Since = time.Now()
		m.mu.Unlock()
		m.changed()
		m.logger.Warn("source disconnected, retrying", "source", e.spec.ID, "error", err, "retry_in", backoff)
		timer := time.NewTimer(backoff)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
		if backoff < 30*time.Second {
			backoff *= 2
			if backoff > 30*time.Second {
				backoff = 30 * time.Second
			}
		}
	}
}

func (m *Manager) stopLocked(id, detail string) {
	e, ok := m.entries[id]
	if !ok {
		return
	}
	e.stopped = true
	if e.cancel != nil {
		e.cancel()
	}
	if e.state.State != "error" {
		e.state.State = "stopped"
		e.state.Detail = detail
		e.state.Since = time.Now()
	}
	delete(m.entries, id)
	m.changed()
}

// StopAll stops every source, used during shutdown.
func (m *Manager) StopAll() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.closed = true
	for id := range m.entries {
		e := m.entries[id]
		e.stopped = true
		if e.cancel != nil {
			e.cancel()
		}
	}
	m.entries = map[string]*entry{}
}

// RefreshGiftCatalog asks the running source to fetch a fresh catalog without
// restarting its connection.
func (m *Manager) RefreshGiftCatalog(ctx context.Context, id string) error {
	m.mu.Lock()
	existing, ok := m.entries[id]
	var src Source
	if ok && !existing.stopped {
		src = existing.source
	}
	m.mu.Unlock()
	if src == nil {
		return fmt.Errorf("source %s is not running; check the connection settings and try again", id)
	}
	refresher, ok := src.(GiftCatalogRefresher)
	if !ok {
		return fmt.Errorf("source %s does not provide a gift catalog", id)
	}
	return refresher.RefreshGiftCatalog(ctx, managerRuntime{ctx: ctx, manager: m, entry: existing})
}

// Restart stops and removes a source; the next Apply starts it again.
func (m *Manager) Restart(id string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if existing, ok := m.entries[id]; ok {
		existing.stopped = true
		if existing.cancel != nil {
			existing.cancel()
		}
		delete(m.entries, id)
	}
}

// Statuses returns a copy of all current statuses.
func (m *Manager) Statuses() []Status {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]Status, 0, len(m.entries))
	for _, e := range m.entries {
		out = append(out, e.state)
	}
	return out
}

// Get returns one status by ID.
func (m *Manager) Get(id string) (Status, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	e, ok := m.entries[id]
	if !ok {
		return Status{}, false
	}
	return e.state, true
}

func (m *Manager) setStatus(e *entry, mutate func(*Status)) {
	m.mu.Lock()
	if e.stopped || m.entries[e.spec.ID] != e {
		m.mu.Unlock()
		return
	}
	mutate(&e.state)
	m.mu.Unlock()
	m.changed()
}

func (m *Manager) changed() {
	if m.updated != nil {
		m.updated()
	}
}

type managerRuntime struct {
	ctx     context.Context
	manager *Manager
	entry   *entry
}

// activeLocked reports whether r still owns the live entry for its source.
// Callers must hold r.manager.mu.
func (r managerRuntime) activeLocked() bool {
	return r.entry != nil && !r.entry.stopped &&
		r.manager.entries[r.entry.spec.ID] == r.entry && r.ctx.Err() == nil
}

// active reports whether r still owns the live entry for its source.
func (r managerRuntime) active() bool {
	r.manager.mu.Lock()
	active := r.activeLocked()
	r.manager.mu.Unlock()
	return active
}

func (r managerRuntime) Emit(event domain.Event) {
	if !r.active() {
		return
	}
	r.manager.emit(event)
	r.manager.mu.Lock()
	if r.activeLocked() {
		r.entry.state.LastEventAt = time.Now()
		if r.entry.state.State == "connecting" {
			r.entry.state.State = "online"
		}
	}
	r.manager.mu.Unlock()
}

func (r managerRuntime) Connected(detail string) {
	r.manager.mu.Lock()
	if !r.activeLocked() {
		r.manager.mu.Unlock()
		return
	}
	e := r.entry
	e.connected = true
	e.state.State = "online"
	e.state.Detail = detail
	e.state.LastError = ""
	e.state.RiskControl = false
	e.state.Since = time.Now()
	if e.state.Attempts > 0 {
		e.state.Attempts = 0
	}
	r.manager.mu.Unlock()
	r.manager.changed()
}

func (r managerRuntime) Warn(detail string) {
	if detail == "" {
		return
	}
	r.manager.mu.Lock()
	if !r.activeLocked() {
		r.manager.mu.Unlock()
		return
	}
	for _, existing := range r.entry.state.Warnings {
		if existing == detail {
			r.manager.mu.Unlock()
			return
		}
	}
	r.entry.state.Warnings = append(r.entry.state.Warnings, detail)
	r.manager.mu.Unlock()
	r.manager.changed()
}

func (r managerRuntime) RiskControl(detail string) {
	r.manager.mu.Lock()
	if !r.activeLocked() {
		r.manager.mu.Unlock()
		return
	}
	e := r.entry
	if detail != "" {
		duplicate := false
		for _, existing := range e.state.Warnings {
			if existing == detail {
				duplicate = true
				break
			}
		}
		if !duplicate {
			e.state.Warnings = append(e.state.Warnings, detail)
		}
	}
	e.state.RiskControl = true
	r.manager.mu.Unlock()
	r.manager.changed()
}

func (r managerRuntime) CachedGiftCatalog(platform string) []domain.GiftItem {
	if r.manager.catalog.Cached == nil || !r.active() {
		return nil
	}
	return r.manager.catalog.Cached(platform)
}

func (r managerRuntime) NeedsGiftCatalog(platform string) bool {
	return r.manager.catalog.NeedsRefresh != nil && r.active() && r.manager.catalog.NeedsRefresh(platform)
}

func (r managerRuntime) SaveGiftCatalog(platform string, items []domain.GiftItem) error {
	if r.manager.catalog.Save == nil {
		return errors.New("gift catalog store is not configured")
	}
	if !r.active() {
		return errors.New("source is no longer running")
	}
	return r.manager.catalog.Save(platform, items)
}

func (r managerRuntime) SaveCredentials(platform string, values map[string]string) {
	if r.manager.credentials != nil && r.active() {
		r.manager.credentials(platform, values)
	}
}

// ErrNotConfigured is returned by factories when a required field is absent.
var ErrNotConfigured = errors.New("missing required connection details")
