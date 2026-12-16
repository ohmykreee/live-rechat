package web

import (
	"container/heap"
	"sort"
	"sync"
	"time"

	"github.com/ohmykreee/live-rechat/internal/domain"
)

const (
	// presenceHardLimit is deliberately internal and far above normal room
	// populations; present_limit only controls what an overlay displays. This
	// bounds retained user data even in very high-churn rooms.
	presenceHardLimit = 100_000
	// Evict a batch when the limit is reached instead of scanning and sorting
	// the whole map for every new viewer.
	presenceEvictBatch = 10_000
)

// PresenceTracker keeps a bounded, expiring list of people currently known to
// be in each room.
type PresenceTracker struct {
	mu    sync.Mutex
	items map[string]domain.Present
	stats map[string]domain.RoomStats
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
	return &PresenceTracker{items: map[string]domain.Present{}, stats: map[string]domain.RoomStats{}, ttl: ttl, limit: limit}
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
	// Some platforms send an entry event without an avatar and repeat the
	// viewer later with one. Keep the known avatar instead of clearing it.
	if user.Avatar == "" && exists {
		user.Avatar = existing.User.Avatar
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
	if !exists && len(p.items) >= presenceHardLimit {
		p.evictLocked(now)
	}
	if exists && !p.expiredLocked(existing, now) &&
		existing.User.Name == next.User.Name && existing.User.Avatar == next.User.Avatar &&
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

// evictLocked makes room for one new viewer. Expired entries are always
// dropped first; if the hard limit is still reached, the least recently seen
// entries are removed in a batch. The caller must hold p.mu.
func (p *PresenceTracker) evictLocked(now time.Time) {
	type candidate struct {
		key      string
		lastSeen time.Time
	}
	live := make([]candidate, 0, len(p.items))
	for key, item := range p.items {
		if p.expiredLocked(item, now) {
			delete(p.items, key)
			continue
		}
		live = append(live, candidate{key: key, lastSeen: item.LastSeen})
	}
	if len(p.items) < presenceHardLimit {
		return
	}
	sort.Slice(live, func(i, j int) bool {
		if live[i].lastSeen.Equal(live[j].lastSeen) {
			return live[i].key < live[j].key
		}
		return live[i].lastSeen.After(live[j].lastSeen)
	})
	target := presenceHardLimit - presenceEvictBatch
	for _, item := range live[target:] {
		delete(p.items, item.key)
	}
}

func presentRanksBefore(a, b domain.Present) bool {
	if a.LastSeen.Equal(b.LastSeen) {
		return a.User.Name < b.User.Name
	}
	return a.LastSeen.After(b.LastSeen)
}

// presentHeap keeps the worst of the retained entries at the root. Snapshot
// uses it to retain only the displayed top entries instead of copying and
// sorting every person in the map.
type presentHeap []domain.Present

func (h presentHeap) Len() int           { return len(h) }
func (h presentHeap) Less(i, j int) bool { return presentRanksBefore(h[j], h[i]) }
func (h presentHeap) Swap(i, j int)      { h[i], h[j] = h[j], h[i] }
func (h *presentHeap) Push(value any)    { *h = append(*h, value.(domain.Present)) }
func (h *presentHeap) Pop() any {
	old := *h
	last := len(old) - 1
	item := old[last]
	*h = old[:last]
	return item
}

func selfOrZero(value, fallback string) string {
	if value != "" {
		return value
	}
	return fallback
}

// UpdateStats records the latest room-level metric for a platform. It returns
// true when the visible value changed.
func (p *PresenceTracker) UpdateStats(platform string, stats domain.RoomStats) bool {
	if platform == "" || (stats.Text == "" && stats.Online <= 0) {
		return false
	}
	stats.Platform = platform
	stats.UpdatedAt = time.Now()
	p.mu.Lock()
	defer p.mu.Unlock()
	previous, exists := p.stats[platform]
	if exists && previous.Online == stats.Online && previous.Text == stats.Text && previous.Metric == stats.Metric {
		return false
	}
	p.stats[platform] = stats
	return true
}

// Stats returns the latest room metrics in platform display order.
func (p *PresenceTracker) Stats() []domain.RoomStats {
	p.mu.Lock()
	items := make([]domain.RoomStats, 0, len(p.stats))
	for _, item := range p.stats {
		items = append(items, item)
	}
	p.mu.Unlock()
	rank := map[string]int{
		domain.PlatformBilibili: 0,
		domain.PlatformKuaishou: 1,
		domain.PlatformAcFun:    2,
		domain.PlatformYouTube:  3,
		domain.PlatformTwitch:   4,
	}
	sort.SliceStable(items, func(i, j int) bool {
		ri, iok := rank[items[i].Platform]
		rj, jok := rank[items[j].Platform]
		if !iok {
			ri = len(rank)
		}
		if !jok {
			rj = len(rank)
		}
		if ri != rj {
			return ri < rj
		}
		return items[i].Platform < items[j].Platform
	})
	return items
}

// Touch extends TTL only for someone already present.
func (p *PresenceTracker) Touch(platform string, user domain.User) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	key := presentKey(platform, user)
	item, exists := p.items[key]
	now := time.Now()
	if !exists || p.expiredLocked(item, now) {
		return false
	}
	item.LastSeen = now
	changed := false
	if user.Avatar != "" && item.User.Avatar != user.Avatar {
		item.User.Avatar = user.Avatar
		changed = true
	}
	p.items[key] = item
	return changed
}

// expiredLocked reports whether an entry has reached the end of the current
// TTL. Every path that reads or refreshes presence uses this predicate so they
// agree about which entries are still visible.
func (p *PresenceTracker) expiredLocked(item domain.Present, now time.Time) bool {
	return now.Sub(item.LastSeen) >= p.ttl
}

// Expire removes people not seen for the TTL.
func (p *PresenceTracker) Expire(now time.Time) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	changed := false
	for key, item := range p.items {
		if p.expiredLocked(item, now) {
			delete(p.items, key)
			changed = true
		}
	}
	return changed
}

// Clear drops every known person and room metric.
func (p *PresenceTracker) Clear() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.items = map[string]domain.Present{}
	p.stats = map[string]domain.RoomStats{}
}

// Snapshot returns a stable, newest-first copy. It keeps only the display
// limit in memory and uses a small top-N heap while scanning, so the work no
// longer grows with a full sort of every known viewer.
func (p *PresenceTracker) Snapshot() []domain.Present {
	p.mu.Lock()
	now := time.Now()
	limit := p.limit
	capacity := limit
	if capacity > len(p.items) {
		capacity = len(p.items)
	}
	best := make(presentHeap, 0, capacity)
	for _, item := range p.items {
		if !p.expiredLocked(item, now) {
			if best.Len() < limit {
				heap.Push(&best, item)
			} else if presentRanksBefore(item, best[0]) {
				best[0] = item
				heap.Fix(&best, 0)
			}
		}
	}
	p.mu.Unlock()
	sort.Slice(best, func(i, j int) bool { return presentRanksBefore(best[i], best[j]) })
	return []domain.Present(best)
}

func (p *PresenceTracker) Count() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	now := time.Now()
	count := 0
	for _, item := range p.items {
		if !p.expiredLocked(item, now) {
			count++
		}
	}
	return count
}

func platformColor(platform string) string {
	switch platform {
	case domain.PlatformBilibili:
		return "#7DCBFF"
	case domain.PlatformKuaishou:
		return "#FFC857"
	case domain.PlatformAcFun:
		return "#FF6B35"
	case domain.PlatformYouTube:
		return "#FF6B6B"
	case domain.PlatformTwitch:
		return "#A970FF"
	case domain.PlatformDemo:
		return "#C4A7FF"
	default:
		return "#E5E7EB"
	}
}
