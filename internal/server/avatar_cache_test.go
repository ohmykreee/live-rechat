package server

import "testing"

func TestAvatarCacheEvictsLeastRecentlyUsed(t *testing.T) {
	cache := newAvatarCache(2, 32)
	cache.put("a", "image/jpeg", []byte("aaaa"))
	cache.put("b", "image/jpeg", []byte("bbbb"))
	if _, _, ok := cache.get("a"); !ok {
		t.Fatal("expected a in cache")
	}
	cache.put("c", "image/jpeg", []byte("cccc"))

	if _, _, ok := cache.get("b"); ok {
		t.Fatal("b should have been evicted")
	}
	if _, _, ok := cache.get("a"); !ok {
		t.Fatal("a should still be cached")
	}
	if _, _, ok := cache.get("c"); !ok {
		t.Fatal("c should still be cached")
	}
}

func TestAvatarCacheRespectsByteLimit(t *testing.T) {
	cache := newAvatarCache(8, 10)
	cache.put("a", "image/jpeg", []byte("aaaaaa"))
	cache.put("b", "image/jpeg", []byte("bbbbbb"))

	if _, _, ok := cache.get("a"); ok {
		t.Fatal("a should have been evicted by the byte limit")
	}
	if _, _, ok := cache.get("b"); !ok {
		t.Fatal("b should still be cached")
	}
}

func TestAvatarCacheStats(t *testing.T) {
	cache := newAvatarCache(4, 64)
	cache.put("a", "image/jpeg", []byte("aaaa"))
	cache.put("b", "image/png", []byte("bbbbbb"))
	stats := cache.stats()
	if stats.Entries != 2 || stats.Bytes != 10 {
		t.Fatalf("stats = %+v", stats)
	}
	if stats.MaxEntries != 4 || stats.MaxBytes != 64 {
		t.Fatalf("limits = %+v", stats)
	}
}
