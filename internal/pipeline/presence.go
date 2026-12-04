package pipeline

import (
	"sort"
	"sync"
	"time"

	"ohmykreee/live-rechat/internal/domain"
)

// PresenceTracker keeps a bounded, expiring list of people currently known to
// be in each room.
type PresenceTracker struct {
	mu    sync.Mutex
	items map[string]domain.Present
	ttl   time.Duration
	limit int
}

func NewPresenceTracker(ttl time.Duration, limit int) *PresenceTracker {
	if ttl <= 0 {
		ttl = 15 * time.Minute
	}
	if limit <= 0 {
		limit = 50
	}
	return &PresenceTracker{items: map[string]domain.Present{}, ttl: ttl, limit: limit}
}

func (p *PresenceTracker) Configure(ttl time.Duration, limit int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if ttl > 0 {
		p.ttl = ttl
	}
	if limit > 0 {
		p.limit = limit
	}
}

func presentKey(platform string, user domain.User) string {
	id := user.ID
	if id == "" {
		id = user.Name
	}
	return platform + ":" + id
}

// Enter adds or refreshes a person. It returns true when the visible list changed.
func (p *PresenceTracker) Enter(platform string, user domain.User, mapping *domain.Mapping, label string) bool {
	if user.Name == "" && user.ID == "" {
		return false
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	key := presentKey(platform, user)
	existing, exists := p.items[key]
	now := time.Now()
	if label == "" {
		label = user.RoleLabel
	}
	next := domain.Present{
		Platform: selfOrZero(platform, existing.Platform),
		User:     user,
		LastSeen: now,
		Label:    label,
	}
	if mapping != nil {
		next.MappingID = mapping.ID
		next.Color = mapping.Color
	} else {
		next.Color = existing.Color
	}
	if next.Color == "" {
		next.Color = platformColor(platform)
	}
	if exists && existing.User.Name == next.User.Name && existing.User.Avatar == next.User.Avatar &&
		existing.User.RoleLabel == next.User.RoleLabel && existing.Label == next.Label &&
		existing.Color == next.Color {
		// Still refresh the entry in place so TTL is extended.
		existing.LastSeen = now
		p.items[key] = existing
		return false
	}
	p.items[key] = next
	return true
}

func selfOrZero(value, fallback string) string {
	if value != "" {
		return value
	}
	return fallback
}

// Touch extends TTL only for someone already present.
func (p *PresenceTracker) Touch(platform string, user domain.User) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	key := presentKey(platform, user)
	item, exists := p.items[key]
	if !exists {
		return false
	}
	item.LastSeen = time.Now()
	p.items[key] = item
	return false
}

// Expire removes people not seen for the TTL.
func (p *PresenceTracker) Expire(now time.Time) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	changed := false
	for key, item := range p.items {
		if now.Sub(item.LastSeen) > p.ttl {
			delete(p.items, key)
			changed = true
		}
	}
	return changed
}

// Snapshot returns a stable, newest-first copy.
func (p *PresenceTracker) Snapshot() []domain.Present {
	p.mu.Lock()
	items := make([]domain.Present, 0, len(p.items))
	cutoff := time.Now().Add(-p.ttl)
	for _, item := range p.items {
		if item.LastSeen.After(cutoff) {
			items = append(items, item)
		}
	}
	p.mu.Unlock()
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].LastSeen.Equal(items[j].LastSeen) {
			return items[i].User.Name < items[j].User.Name
		}
		return items[i].LastSeen.After(items[j].LastSeen)
	})
	if len(items) > p.limit {
		items = items[:p.limit]
	}
	return items
}

func (p *PresenceTracker) Count() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.items)
}
