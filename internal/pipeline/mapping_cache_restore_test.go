package pipeline

import "testing"

func TestMappingCacheRestoreUsageKeepsNewUseAfterInvalidation(t *testing.T) {
	cache := newMappingCache(4)
	cache.recordUse("map", 100)
	oldBatch := cache.takeUsage()

	cache.invalidateIDs([]string{"map"})
	cache.recordUse("map", 200)
	currentBatch := cache.takeUsage()

	cache.restoreUsage(oldBatch)
	cache.restoreUsage(currentBatch)
	got := cache.takeUsage()["map"]
	if got.UseCount != 1 || got.LastUsedMS != 200 {
		t.Fatalf("restored usage after invalidation = %+v", got)
	}
}

func TestMappingCacheRestoreUsageKeepsNewPendingAfterInvalidation(t *testing.T) {
	cache := newMappingCache(4)
	cache.recordUse("map", 100)
	oldBatch := cache.takeUsage()

	cache.invalidateIDs([]string{"map"})
	cache.recordUse("map", 200)
	cache.restoreUsage(oldBatch)
	got := cache.takeUsage()["map"]
	if got.UseCount != 1 || got.LastUsedMS != 200 {
		t.Fatalf("pending usage after restoring an invalidated batch = %+v", got)
	}
}
