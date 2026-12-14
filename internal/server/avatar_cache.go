package server

import (
	"container/list"
	"sync"
	"time"
)

const (
	avatarCacheMaxEntries = 256
	avatarCacheMaxBytes   = 32 << 20
	avatarCacheTTL        = 24 * time.Hour
)

type avatarCacheEntry struct {
	key         string
	contentType string
	body        []byte
	expires     time.Time
}

// avatarCache is a small LRU with both entry and byte limits. Avatars repeat
// between messages and the present list, so caching them avoids fetching the
// same URL from the platform CDN on every overlay connection.
type avatarCache struct {
	mu         sync.Mutex
	maxEntries int
	maxBytes   int
	bytes      int
	order      *list.List
	entries    map[string]*list.Element
}

type avatarCacheStats struct {
	Entries    int   `json:"entries"`
	Bytes      int64 `json:"bytes"`
	MaxEntries int   `json:"max_entries"`
	MaxBytes   int64 `json:"max_bytes"`
}

func newAvatarCache(maxEntries, maxBytes int) *avatarCache {
	if maxEntries <= 0 {
		maxEntries = 1
	}
	if maxBytes <= 0 {
		maxBytes = 1
	}
	return &avatarCache{
		maxEntries: maxEntries,
		maxBytes:   maxBytes,
		order:      list.New(),
		entries:    make(map[string]*list.Element),
	}
}

func (c *avatarCache) get(key string) (string, []byte, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	element, ok := c.entries[key]
	if !ok {
		return "", nil, false
	}
	entry := element.Value.(*avatarCacheEntry)
	if time.Now().After(entry.expires) {
		c.removeElement(element)
		return "", nil, false
	}
	c.order.MoveToFront(element)
	return entry.contentType, entry.body, true
}

func (c *avatarCache) put(key, contentType string, body []byte) {
	if key == "" || len(body) == 0 || len(body) > c.maxBytes {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	expires := time.Now().Add(avatarCacheTTL)
	if element, ok := c.entries[key]; ok {
		entry := element.Value.(*avatarCacheEntry)
		c.bytes -= len(entry.body)
		entry.contentType = contentType
		entry.body = body
		entry.expires = expires
		c.bytes += len(body)
		c.order.MoveToFront(element)
	} else {
		entry := &avatarCacheEntry{key: key, contentType: contentType, body: body, expires: expires}
		c.entries[key] = c.order.PushFront(entry)
		c.bytes += len(body)
	}
	for c.order.Len() > c.maxEntries || c.bytes > c.maxBytes {
		element := c.order.Back()
		if element == nil {
			break
		}
		c.removeElement(element)
	}
}

func (c *avatarCache) stats() avatarCacheStats {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := time.Now()
	entries := 0
	var bytes int64
	for _, element := range c.entries {
		entry := element.Value.(*avatarCacheEntry)
		if now.After(entry.expires) {
			continue
		}
		entries++
		bytes += int64(len(entry.body))
	}
	return avatarCacheStats{
		Entries:    entries,
		Bytes:      bytes,
		MaxEntries: c.maxEntries,
		MaxBytes:   int64(c.maxBytes),
	}
}

func (c *avatarCache) removeElement(element *list.Element) {
	entry := element.Value.(*avatarCacheEntry)
	c.order.Remove(element)
	delete(c.entries, entry.key)
	c.bytes -= len(entry.body)
}
