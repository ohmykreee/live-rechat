package pipeline

import (
	"context"
	"fmt"
	"testing"

	"github.com/ohmykreee/live-rechat/internal/domain"
	"github.com/ohmykreee/live-rechat/internal/store"
)

func cacheTestMapping(index int) domain.Mapping {
	return domain.Mapping{
		ID:           fmt.Sprintf("map-%d", index),
		Platform:     domain.PlatformBilibili,
		Kind:         domain.KindGift,
		SourceKey:    fmt.Sprintf("gift-%d", index),
		Name:         fmt.Sprintf("Gift %d", index),
		Color:        "#7DCBFF",
		TextTemplate: "{user} {item}",
	}
}

func cacheTestKey(index int) string {
	mapping := cacheTestMapping(index)
	return mappingCacheKey(mapping.Platform, mapping.Kind, mapping.SourceKey)
}

func TestMappingCacheEvictsProbationBeforeProtected(t *testing.T) {
	cache := newMappingCache(4)
	for i := 0; i < 4; i++ {
		if !cache.admit(cacheTestKey(i), cacheTestMapping(i), 0) {
			t.Fatalf("admit mapping %d failed", i)
		}
	}
	for _, index := range []int{1, 2, 3} {
		if _, _, ok := cache.lookup(cacheTestKey(index)); !ok {
			t.Fatalf("mapping %d should be cached", index)
		}
	}
	if !cache.admit(cacheTestKey(4), cacheTestMapping(4), 0) {
		t.Fatal("admitting a fifth mapping failed")
	}
	if _, _, ok := cache.lookup(cacheTestKey(0)); ok {
		t.Fatal("the least recently used probation entry should be evicted")
	}
	for _, index := range []int{1, 2, 3, 4} {
		if _, _, ok := cache.lookup(cacheTestKey(index)); !ok {
			t.Fatalf("mapping %d should still be cached", index)
		}
	}
	stats := cache.stats()
	if stats.Entries != 4 || stats.Protected != 3 || stats.Probation != 1 || stats.Evictions != 1 {
		t.Fatalf("unexpected cache stats: %+v", stats)
	}
}

func TestMappingCacheRejectsStaleGeneration(t *testing.T) {
	cache := newMappingCache(4)
	_, generation, ok := cache.lookup(cacheTestKey(0))
	if ok {
		t.Fatal("empty cache lookup should miss")
	}
	cache.invalidateAll()
	if cache.admit(cacheTestKey(0), cacheTestMapping(0), generation) {
		t.Fatal("a result from before invalidation must not be admitted")
	}
	if _, _, ok := cache.lookup(cacheTestKey(0)); ok {
		t.Fatal("stale result was admitted")
	}
	_, generation, _ = cache.lookup(cacheTestKey(0))
	if !cache.admit(cacheTestKey(0), cacheTestMapping(0), generation) {
		t.Fatal("current generation result was not admitted")
	}
	if _, _, ok := cache.lookup(cacheTestKey(0)); !ok {
		t.Fatal("admitted mapping is missing")
	}
}

func TestMappingCacheInvalidatesOnlyChangedEntry(t *testing.T) {
	cache := newMappingCache(8)
	cache.admit(cacheTestKey(0), cacheTestMapping(0), 0)
	cache.admit(cacheTestKey(1), cacheTestMapping(1), 0)
	cache.recordUse("map-0", 100)
	cache.recordUse("map-1", 200)
	cache.invalidateIDs([]string{"map-0"})
	if _, _, ok := cache.lookup(cacheTestKey(0)); ok {
		t.Fatal("invalidated mapping should miss")
	}
	if _, _, ok := cache.lookup(cacheTestKey(1)); !ok {
		t.Fatal("unrelated mapping should stay cached")
	}
	usage := cache.takeUsage()
	if _, ok := usage["map-0"]; ok {
		t.Fatal("invalidated mapping usage should be dropped")
	}
	if got, ok := usage["map-1"]; !ok || got.UseCount != 1 || got.LastUsedMS != 200 {
		t.Fatalf("unrelated usage = %+v (present=%v)", got, ok)
	}
}

func TestMappingCachePreloadIsBoundedAndProtected(t *testing.T) {
	cache := newMappingCache(5)
	hot := make([]domain.Mapping, 8)
	for i := range hot {
		hot[i] = cacheTestMapping(i)
	}
	if added := cache.preload(hot); added != 5 {
		t.Fatalf("preloaded entries = %d, want capacity 5", added)
	}
	stats := cache.stats()
	if stats.Entries != 5 || stats.Protected != 4 || stats.Probation != 1 {
		t.Fatalf("unexpected preload stats: %+v", stats)
	}
	for i := 0; i < 5; i++ {
		if cache.entries[cacheTestKey(i)] == nil {
			t.Fatalf("hot mapping %d was not preloaded", i)
		}
	}
	if cache.entries[cacheTestKey(5)] != nil {
		t.Fatal("preload exceeded capacity")
	}
	if !cache.admit(cacheTestKey(99), cacheTestMapping(99), 0) {
		t.Fatal("admit after preload failed")
	}
	if cache.entries[cacheTestKey(4)] != nil {
		t.Fatal("the least hot preloaded probation entry should be evicted first")
	}
}

func TestMappingCacheUsageRoundTrip(t *testing.T) {
	cache := newMappingCache(4)
	cache.recordUse("map-a", 50)
	cache.recordUse("map-a", 100)
	cache.recordUse("map-a", 70)
	usage := cache.takeUsage()
	if got := usage["map-a"]; got.LastUsedMS != 100 || got.UseCount != 3 {
		t.Fatalf("accumulated usage = %+v", got)
	}
	if len(cache.takeUsage()) != 0 {
		t.Fatal("takeUsage should clear the pending batch")
	}
	cache.recordUse("map-a", 120)
	cache.restoreUsage(usage)
	restored := cache.takeUsage()
	if got := restored["map-a"]; got.LastUsedMS != 120 || got.UseCount != 4 {
		t.Fatalf("restored usage = %+v", got)
	}
}

func TestMappingCacheRestoreUsageHonorsInvalidation(t *testing.T) {
	cache := newMappingCache(4)
	cache.recordUse("changed", 100)
	cache.recordUse("other", 200)
	batch := cache.takeUsage()

	// The edit commits while the flush is in flight, then the flush fails.
	cache.invalidateIDs([]string{"changed"})
	cache.restoreUsage(batch)
	retry := cache.takeUsage()
	if got, ok := retry["changed"]; ok {
		t.Errorf("retry resurrected invalidated usage: %+v", got)
	}
	if got := retry["other"]; got.UseCount != 1 || got.LastUsedMS != 200 {
		t.Errorf("unrelated usage was not retained for retry: %+v", got)
	}
}

func TestMappingCacheRestoreUsageRespectsPendingLimit(t *testing.T) {
	cache := newMappingCache(2)
	for i := 0; i < cache.pendingLimit; i++ {
		cache.recordUse(cacheTestMapping(i).ID, 100)
	}
	batch := cache.takeUsage()
	cache.recordUse("new", 200)
	cache.restoreUsage(batch)
	if got := cache.stats().PendingUsage; got > cache.pendingLimit {
		t.Fatalf("pending usage after retry = %d, limit %d", got, cache.pendingLimit)
	}
}

func TestMappingCachePendingUsageIsBounded(t *testing.T) {
	cache := newMappingCache(2)
	for i := 0; i < 10; i++ {
		cache.recordUse(fmt.Sprintf("map-%d", i), int64(i+1))
	}
	stats := cache.stats()
	if stats.PendingUsage != 4 {
		t.Fatalf("pending usage entries = %d, want capacity-derived limit 4", stats.PendingUsage)
	}
	cache.recordUse("map-0", 100)
	if got := cache.takeUsage()["map-0"]; got.UseCount != 2 || got.LastUsedMS != 100 {
		t.Fatalf("existing pending usage was not updated at the limit: %+v", got)
	}
}

func TestEnginePreloadsHotMappingsAtStart(t *testing.T) {
	repo := newTestStore(t)
	ctx := context.Background()
	for i := 0; i < 5; i++ {
		mapping, _, err := repo.EnsureMapping(ctx, store.MappingInput{
			Platform: domain.PlatformBilibili, Kind: domain.KindGift,
			SourceKey: fmt.Sprintf("gift-%d", i), Descriptor: fmt.Sprintf("Gift %d", i),
		}, nil)
		if err != nil {
			t.Fatal(err)
		}
		if err := repo.RecordMappingUsage(ctx, []store.MappingUsage{
			{MappingID: mapping.ID, LastUsedMS: int64(1000 + i), UseCount: int64(10 + i)},
		}); err != nil {
			t.Fatal(err)
		}
	}
	engine := NewEngine(repo, "en", 10, 0, testLogger())
	engine.mappingCache = newMappingCache(3)
	engine.Start(t.Context())
	defer engine.Stop()
	stats := engine.mappingCache.stats()
	if stats.Entries != 3 || stats.Protected != 2 || stats.Probation != 1 {
		t.Fatalf("preloaded cache stats = %+v", stats)
	}
	for i := 2; i < 5; i++ {
		if _, _, ok := engine.mappingCache.lookup(cacheTestKey(i)); !ok {
			t.Fatalf("hot mapping %d should be preloaded", i)
		}
	}
	if _, _, ok := engine.mappingCache.lookup(cacheTestKey(0)); ok {
		t.Fatal("mapping below the hot limit should not be preloaded")
	}
}

func TestEngineFlushesMappingUsageAndStopFlushesPending(t *testing.T) {
	repo := newTestStore(t)
	ctx := context.Background()
	event := domain.Event{
		Platform: domain.PlatformBilibili, Source: "test", Kind: domain.KindGift,
		SourceID: "gift-0", Item: "Gift 0", Descriptor: "Gift 0",
		User: domain.User{ID: "u1", Name: "viewer"},
	}
	engine := NewEngine(repo, "en", 10, 0, testLogger())
	first, ok := engine.resolveMapping(event)
	if !ok || first == nil {
		t.Fatal("mapping did not resolve")
	}
	engine.flushMappingUsage()
	hot, err := repo.HotMappings(ctx, 10)
	if err != nil || len(hot) != 1 || hot[0].ID != first.ID {
		t.Fatalf("usage was not flushed: %+v, %v", hot, err)
	}
	if _, ok := engine.resolveMapping(event); !ok {
		t.Fatal("second mapping resolution failed")
	}
	engine.flushMappingUsage()
	other, _, err := repo.EnsureMapping(ctx, store.MappingInput{
		Platform: domain.PlatformBilibili, Kind: domain.KindGift, SourceKey: "gift-other", Descriptor: "Other",
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := repo.RecordMappingUsage(ctx, []store.MappingUsage{
		{MappingID: other.ID, LastUsedMS: 1, UseCount: 3},
	}); err != nil {
		t.Fatal(err)
	}
	hot, err = repo.HotMappings(ctx, 10)
	if err != nil || len(hot) != 2 || hot[0].ID != other.ID {
		t.Fatalf("expected the higher-count mapping first: %+v, %v", hot, err)
	}
	// Accumulate two more uses; stopping the engine must persist the pending batch.
	if _, ok := engine.resolveMapping(event); !ok {
		t.Fatal("third mapping resolution failed")
	}
	if _, ok := engine.resolveMapping(event); !ok {
		t.Fatal("fourth mapping resolution failed")
	}
	engine.Stop()
	hot, err = repo.HotMappings(ctx, 10)
	if err != nil || len(hot) != 2 || hot[0].ID != first.ID {
		t.Fatalf("stop did not flush the pending usage: %+v, %v", hot, err)
	}
}
