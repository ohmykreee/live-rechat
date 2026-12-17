package pipeline

import (
	"container/list"
	"sort"
	"sync"

	"github.com/ohmykreee/live-rechat/internal/domain"
)

// mappingCacheCapacity bounds the mapping cache. A typical mapping uses a few
// hundred bytes, so this stays small even for a long-lived database.
const mappingCacheCapacity = 4096

// mappingUsage is a pending usage update for one mapping. It is accumulated in
// memory and flushed to the store in batches.
type mappingUsage struct {
	LastUsedMS int64
	UseCount   int64
	// version is the usage generation when the entry was last recorded. It
	// lets a failed batch be retried without reviving invalidated entries.
	version uint64
}

type mappingCacheEntry struct {
	key       string
	mapping   domain.Mapping
	element   *list.Element
	protected bool
}

type mappingCacheStats struct {
	Capacity       int
	ProtectedLimit int
	Entries        int
	Protected      int
	Probation      int
	Hits           uint64
	Misses         uint64
	Evictions      uint64
	PendingUsage   int
}

// mappingCache is a small segmented LRU in front of the mappings table.
// Newly loaded entries enter the probation segment and must be used again to
// reach the protected segment, so a burst of one-off cold mappings cannot push
// out the working set. The zero generation is captured by a lookup and checked
// when its database result is inserted, rejecting results that raced with an
// invalidation.
type mappingCache struct {
	mu             sync.Mutex
	capacity       int
	protectedLimit int
	entries        map[string]*mappingCacheEntry
	protected      *list.List
	probation      *list.List
	generation     uint64
	pendingUsage   map[string]mappingUsage
	pendingLimit   int
	// usageVersion advances on targeted invalidation. invalidUsage stores the
	// cutoff for IDs whose batches were in flight at that moment; inflightUsage
	// counts those batches so the metadata can be released when they settle.
	usageVersion  uint64
	inflightUsage map[string]int
	invalidUsage  map[string]uint64
	hits          uint64
	misses        uint64
	evictions     uint64
}

func newMappingCache(capacity int) *mappingCache {
	if capacity < 1 {
		capacity = 1
	}
	protectedLimit := capacity * 4 / 5
	if protectedLimit >= capacity {
		protectedLimit = capacity - 1
	}
	return &mappingCache{
		capacity:       capacity,
		protectedLimit: protectedLimit,
		entries:        map[string]*mappingCacheEntry{},
		protected:      list.New(),
		probation:      list.New(),
		pendingUsage:   map[string]mappingUsage{},
		pendingLimit:   capacity * 2,
		inflightUsage:  map[string]int{},
		invalidUsage:   map[string]uint64{},
	}
}

// lookup returns a cached mapping and the current invalidation generation. A
// hit updates the segment ordering and returns the generation unused by the
// caller; a miss returns the generation that admitted results must match.
func (c *mappingCache) lookup(key string) (domain.Mapping, uint64, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	entry, ok := c.entries[key]
	if !ok {
		c.misses++
		return domain.Mapping{}, c.generation, false
	}
	c.hits++
	c.touchLocked(entry)
	return entry.mapping, c.generation, true
}

func (c *mappingCache) admit(key string, mapping domain.Mapping, generation uint64) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if generation != c.generation {
		return false
	}
	if entry, ok := c.entries[key]; ok {
		entry.mapping = mapping
		c.touchLocked(entry)
		return true
	}
	entry := &mappingCacheEntry{key: key, mapping: mapping}
	entry.element = c.probation.PushFront(entry)
	c.entries[key] = entry
	for len(c.entries) > c.capacity {
		c.evictLocked()
	}
	return true
}

func (c *mappingCache) touchLocked(entry *mappingCacheEntry) {
	if entry.protected {
		c.protected.MoveToFront(entry.element)
		return
	}
	if c.protectedLimit == 0 {
		c.probation.MoveToFront(entry.element)
		return
	}
	c.probation.Remove(entry.element)
	entry.protected = true
	entry.element = c.protected.PushFront(entry)
	for c.protected.Len() > c.protectedLimit {
		tail := c.protected.Back()
		demoted := tail.Value.(*mappingCacheEntry)
		c.protected.Remove(tail)
		demoted.protected = false
		demoted.element = c.probation.PushFront(demoted)
	}
}

func (c *mappingCache) evictLocked() {
	tail := c.probation.Back()
	if tail == nil {
		tail = c.protected.Back()
	}
	if tail == nil {
		return
	}
	entry := tail.Value.(*mappingCacheEntry)
	if entry.protected {
		c.protected.Remove(tail)
	} else {
		c.probation.Remove(tail)
	}
	delete(c.entries, entry.key)
	c.evictions++
}

// recordUse adds one use to the pending batch. It never touches the database;
// the engine flushes batches periodically and on shutdown.
func (c *mappingCache) recordUse(mappingID string, usedMS int64) {
	if mappingID == "" || usedMS < 0 {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	usage, exists := c.pendingUsage[mappingID]
	if !exists && len(c.pendingUsage) >= c.pendingLimit {
		return
	}
	if usedMS > usage.LastUsedMS {
		usage.LastUsedMS = usedMS
	}
	usage.UseCount++
	usage.version = c.usageVersion
	c.pendingUsage[mappingID] = usage
}

func (c *mappingCache) takeUsage() map[string]mappingUsage {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.pendingUsage) == 0 {
		return nil
	}
	out := c.pendingUsage
	c.pendingUsage = map[string]mappingUsage{}
	for mappingID := range out {
		c.inflightUsage[mappingID]++
	}
	return out
}

// confirmUsage releases a batch after it has been persisted. Invalidation
// still applies to earlier batches with the same mapping IDs.
func (c *mappingCache) confirmUsage(batch map[string]mappingUsage) {
	if len(batch) == 0 {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	for mappingID := range batch {
		c.releaseInflightUsageLocked(mappingID)
	}
}

// restoreUsage merges a failed batch back into the bounded pending map. Entries
// invalidated while the batch was in flight are dropped, and newer pending
// entries are kept before older ones when restoring would exceed the limit.
func (c *mappingCache) restoreUsage(batch map[string]mappingUsage) {
	if len(batch) == 0 {
		return
	}
	type candidate struct {
		mappingID string
		usage     mappingUsage
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	candidates := make([]candidate, 0, len(batch))
	for mappingID, usage := range batch {
		if cutoff, ok := c.invalidUsage[mappingID]; ok && usage.version < cutoff {
			c.releaseInflightUsageLocked(mappingID)
			continue
		}
		if pending, ok := c.pendingUsage[mappingID]; ok {
			if usage.LastUsedMS > pending.LastUsedMS {
				pending.LastUsedMS = usage.LastUsedMS
			}
			pending.UseCount += usage.UseCount
			if usage.version > pending.version {
				pending.version = usage.version
			}
			c.pendingUsage[mappingID] = pending
			c.releaseInflightUsageLocked(mappingID)
			continue
		}
		candidates = append(candidates, candidate{mappingID: mappingID, usage: usage})
	}
	sort.Slice(candidates, func(i, j int) bool {
		if candidates[i].usage.UseCount != candidates[j].usage.UseCount {
			return candidates[i].usage.UseCount > candidates[j].usage.UseCount
		}
		if candidates[i].usage.LastUsedMS != candidates[j].usage.LastUsedMS {
			return candidates[i].usage.LastUsedMS > candidates[j].usage.LastUsedMS
		}
		return candidates[i].mappingID < candidates[j].mappingID
	})
	for _, item := range candidates {
		if len(c.pendingUsage) < c.pendingLimit {
			c.pendingUsage[item.mappingID] = item.usage
		}
		c.releaseInflightUsageLocked(item.mappingID)
	}
}

func (c *mappingCache) releaseInflightUsageLocked(mappingID string) {
	count := c.inflightUsage[mappingID]
	if count <= 1 {
		delete(c.inflightUsage, mappingID)
		delete(c.invalidUsage, mappingID)
		return
	}
	c.inflightUsage[mappingID] = count - 1
}

// preload fills the protected segment with the hottest entries and puts the
// rest in probation. Callers pass the result of the bounded hot query, so it
// never loads the whole mappings table.
func (c *mappingCache) preload(mappings []domain.Mapping) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	available := c.capacity - len(c.entries)
	if available <= 0 {
		return 0
	}
	limit := len(mappings)
	if limit > available {
		limit = available
	}
	protected := limit
	if protected > c.protectedLimit {
		protected = c.protectedLimit
	}
	added := 0
	for index := protected - 1; index >= 0; index-- {
		mapping := mappings[index]
		key := mappingCacheKey(mapping.Platform, mapping.Kind, mapping.SourceKey)
		if _, exists := c.entries[key]; exists {
			continue
		}
		entry := &mappingCacheEntry{key: key, mapping: mapping, protected: true}
		entry.element = c.protected.PushFront(entry)
		c.entries[key] = entry
		added++
	}
	for index := limit - 1; index >= protected; index-- {
		mapping := mappings[index]
		key := mappingCacheKey(mapping.Platform, mapping.Kind, mapping.SourceKey)
		if _, exists := c.entries[key]; exists {
			continue
		}
		entry := &mappingCacheEntry{key: key, mapping: mapping}
		entry.element = c.probation.PushFront(entry)
		c.entries[key] = entry
		added++
	}
	return added
}

func (c *mappingCache) invalidateAll() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.entries = map[string]*mappingCacheEntry{}
	c.protected.Init()
	c.probation.Init()
	c.generation++
}

// invalidateIDs removes the changed mappings from both cache segments and
// discards their pending usage so a deletion or edit cannot leave stale state
// behind. Other hot entries stay resident.
func (c *mappingCache) invalidateIDs(ids []string) {
	if len(ids) == 0 {
		return
	}
	wanted := make(map[string]struct{}, len(ids))
	for _, id := range ids {
		if id != "" {
			wanted[id] = struct{}{}
		}
	}
	if len(wanted) == 0 {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	for key, entry := range c.entries {
		if _, ok := wanted[entry.mapping.ID]; !ok {
			continue
		}
		if entry.protected {
			c.protected.Remove(entry.element)
		} else {
			c.probation.Remove(entry.element)
		}
		delete(c.entries, key)
	}
	for id := range wanted {
		if c.inflightUsage[id] > 0 {
			c.invalidUsage[id] = c.usageVersion + 1
		}
		delete(c.pendingUsage, id)
	}
	c.usageVersion++
	c.generation++
}

func (c *mappingCache) stats() mappingCacheStats {
	c.mu.Lock()
	defer c.mu.Unlock()
	return mappingCacheStats{
		Capacity:       c.capacity,
		ProtectedLimit: c.protectedLimit,
		Entries:        len(c.entries),
		Protected:      c.protected.Len(),
		Probation:      c.probation.Len(),
		Hits:           c.hits,
		Misses:         c.misses,
		Evictions:      c.evictions,
		PendingUsage:   len(c.pendingUsage),
	}
}

func (c *mappingCache) capacityLimit() int {
	return c.capacity
}
