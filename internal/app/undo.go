package app

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/ohmykreee/live-rechat/internal/domain"
	"github.com/ohmykreee/live-rechat/internal/store"
)

// undoWindow is how long the most recent mapping write can be undone. The
// window is intentionally short and the undo state is intentionally in memory:
// every write is already committed, so a crash, kill or restart only loses the
// ability to undo, never the data itself.
const undoWindow = 5 * time.Second

var (
	// ErrUndoUnavailable means there is no recent change to undo.
	ErrUndoUnavailable = errors.New("nothing to undo")
	// ErrUndoExpired means the five-second window has passed.
	ErrUndoExpired = errors.New("undo window has passed")
	// ErrUndoSuperseded means a newer write replaced the previous undo.
	ErrUndoSuperseded = errors.New("undo was replaced by a newer database change")
	// ErrUndoConflict means reverting would overwrite newer data, so the undo
	// was skipped and the database left untouched.
	ErrUndoConflict = errors.New("undo would overwrite newer data")
)

// UndoToken is returned with a successful mapping write. Only the newest
// token is accepted; the token and the window start after the write commits.
type UndoToken struct {
	Token       string `json:"token"`
	ExpiresInMS int    `json:"expires_in_ms"`
}

// UndoResult describes what an undo restored.
type UndoResult struct {
	Operation string `json:"operation"`
	Restored  int    `json:"restored"`
	Deleted   int    `json:"deleted"`
}

type undoEntry struct {
	token     string
	change    store.Change
	expiresAt time.Time
	timer     *time.Timer
}

// undoManager serializes every undoable mapping write and the undo call. The
// lock guarantees that "commit the write and replace the slot" and "validate
// the token and revert" cannot interleave, so only the globally newest write
// can ever be undone.
type undoManager struct {
	mu         sync.Mutex
	repo       *store.Store
	window     time.Duration
	now        func() time.Time
	invalidate func(store.Change)
	seq        uint64
	current    *undoEntry
}

func newUndoManager(repo *store.Store, window time.Duration, invalidate func(store.Change)) *undoManager {
	if window <= 0 {
		window = undoWindow
	}
	return &undoManager{
		repo:       repo,
		window:     window,
		now:        time.Now,
		invalidate: invalidate,
	}
}

func (m *undoManager) updateMapping(ctx context.Context, id, name, color, template string) (domain.Mapping, *UndoToken, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	updated, change, err := m.repo.UpdateMappingWithChange(ctx, id, name, color, template)
	if err != nil {
		return domain.Mapping{}, nil, err
	}
	return updated, m.commitLocked(change), nil
}

func (m *undoManager) updateMappings(ctx context.Context, ids []string, name, color *string) (int, *UndoToken, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	updated, change, err := m.repo.UpdateMappingsWithChange(ctx, ids, name, color)
	if err != nil {
		return 0, nil, err
	}
	return updated, m.commitLocked(change), nil
}

func (m *undoManager) deleteMapping(ctx context.Context, id string) (*UndoToken, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	change, err := m.repo.DeleteMappingWithChange(ctx, id)
	if err != nil {
		return nil, err
	}
	return m.commitLocked(change), nil
}

func (m *undoManager) deleteMappings(ctx context.Context, ids []string) (int, *UndoToken, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	deleted, change, err := m.repo.DeleteMappingsWithChange(ctx, ids)
	if err != nil {
		return 0, nil, err
	}
	return deleted, m.commitLocked(change), nil
}

func (m *undoManager) importMappings(ctx context.Context, mappings []domain.Mapping) (created, updated int, token *UndoToken, err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	created, updated, change, err := m.repo.ImportMappingsWithChange(ctx, mappings)
	if err != nil {
		return 0, 0, nil, err
	}
	return created, updated, m.commitLocked(change), nil
}

// commitLocked publishes the undo slot for a write that has already committed.
// An empty change touched no rows and must not replace a valid previous undo.
func (m *undoManager) commitLocked(change store.Change) *UndoToken {
	if m.invalidate != nil {
		m.invalidate(change)
	}
	if change.Empty() {
		return nil
	}
	m.seq++
	token := m.newTokenLocked()
	m.stopCurrentLocked()
	entry := &undoEntry{
		token:     token,
		change:    change,
		expiresAt: m.now().Add(m.window),
	}
	m.current = entry
	entry.timer = time.AfterFunc(m.window, func() {
		m.expire(token)
	})
	expires := int(m.window / time.Millisecond)
	return &UndoToken{Token: token, ExpiresInMS: expires}
}

func (m *undoManager) newTokenLocked() string {
	var buf [16]byte
	if _, err := rand.Read(buf[:]); err == nil {
		return hex.EncodeToString(buf[:])
	}
	return fmt.Sprintf("%d-%d", m.now().UnixNano(), m.seq)
}

func (m *undoManager) expire(token string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.current != nil && m.current.token == token {
		m.current = nil
	}
}

func (m *undoManager) undo(ctx context.Context, token string) (UndoResult, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	entry := m.current
	if entry == nil {
		return UndoResult{}, ErrUndoUnavailable
	}
	if token != entry.token {
		return UndoResult{}, ErrUndoSuperseded
	}
	if !m.now().Before(entry.expiresAt) {
		m.stopCurrentLocked()
		return UndoResult{}, ErrUndoExpired
	}
	if err := m.repo.Revert(ctx, entry.change); err != nil {
		if errors.Is(err, store.ErrUndoConflict) {
			// The data changed after the write; retrying cannot succeed and
			// must not partially overwrite the newer state.
			m.stopCurrentLocked()
			return UndoResult{}, fmt.Errorf("%w: %v", ErrUndoConflict, err)
		}
		return UndoResult{}, err
	}
	result := UndoResult{
		Operation: string(entry.change.Kind),
		Restored:  len(entry.change.Before),
		Deleted:   len(entry.change.Created),
	}
	m.stopCurrentLocked()
	if m.invalidate != nil {
		m.invalidate(entry.change)
	}
	return result, nil
}

func (m *undoManager) stopCurrentLocked() {
	if m.current != nil && m.current.timer != nil {
		m.current.timer.Stop()
	}
	m.current = nil
}

func (m *undoManager) stop() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.stopCurrentLocked()
}
