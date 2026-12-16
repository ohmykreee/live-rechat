package kuaishou

import (
	"fmt"
	"testing"
	"time"
)

func TestCompanionComboPruneDropsExpiredAndKeepsRecent(t *testing.T) {
	now := time.Now()
	entries := make(map[string]companionComboState, companionComboCap+2)
	for i := 0; i < companionComboCap; i++ {
		entries[fmt.Sprintf("expired-%04d", i)] = companionComboState{
			total: i,
			seen:  now.Add(-companionComboTTL - time.Minute),
		}
	}
	entries["recent"] = companionComboState{total: 11, seen: now.Add(-time.Minute)}
	entries["current"] = companionComboState{total: 5, seen: now}

	pruneCompanionCombos(entries, now, companionComboTTL, companionComboCap, "current")

	if len(entries) != 2 {
		t.Fatalf("expected only the two live entries, got %d entries", len(entries))
	}
	if state, ok := entries["recent"]; !ok || state.total != 11 {
		t.Fatalf("expected the in-TTL entry to survive with total 11, got %+v (present=%v)", state, ok)
	}
	if state, ok := entries["current"]; !ok || state.total != 5 {
		t.Fatalf("expected the current entry to survive with total 5, got %+v (present=%v)", state, ok)
	}
}

func TestCompanionComboPruneEvictsOldestToCap(t *testing.T) {
	now := time.Now()
	entries := make(map[string]companionComboState, companionComboCap+2)
	for i := 0; i < companionComboCap+1; i++ {
		entries[fmt.Sprintf("key-%05d", i)] = companionComboState{
			total: i,
			seen:  now.Add(-time.Duration(companionComboCap+1-i) * time.Millisecond),
		}
	}
	entries["current"] = companionComboState{total: 42, seen: now}

	pruneCompanionCombos(entries, now, companionComboTTL, companionComboCap, "current")

	if len(entries) != companionComboCap {
		t.Fatalf("expected the map to shrink to the cap %d, got %d", companionComboCap, len(entries))
	}
	if _, ok := entries["current"]; !ok {
		t.Fatal("expected the current entry to survive eviction")
	}
	if _, ok := entries["key-00000"]; ok {
		t.Fatal("expected the oldest entry to be evicted")
	}
	if _, ok := entries["key-00001"]; ok {
		t.Fatal("expected the second oldest entry to be evicted")
	}
	if _, ok := entries["key-00002"]; !ok {
		t.Fatal("expected entries newer than the evicted ones to survive")
	}
}

func TestCompanionGiftComboDeltaSurvivesPrune(t *testing.T) {
	s := testSource()
	runtime := &fakeRuntime{}
	key := "7:7:combo-1"
	giftLine := func(id string, total int) string {
		return fmt.Sprintf(`[20261205/20:00:00:0000][I][/main-window][1][InteractiveGiftsModule] onGift GeneralGift {"id":%q,"mergeKey":"combo-1","comboCount":%d,"user":{"userId":7,"userName":"送礼人"},"giftInfo":{"id":7,"name":"穿云箭"}}`, id, total)
	}

	s.handleCompanionLine(giftLine("gift-1", 3), runtime)
	if len(runtime.events) != 1 || runtime.events[0].Count != 3 {
		t.Fatalf("expected the first delta to be 3, got %+v", runtime.events)
	}

	// Push the combo map over its cap with expired entries and age the live
	// key, so only the refresh in the next event keeps it alive.
	old := time.Now().Add(-companionComboTTL - time.Minute)
	for i := 0; i < companionComboCap; i++ {
		s.companionGiftTotals[fmt.Sprintf("stale-%04d:7:combo", i)] = companionComboState{total: 1, seen: old}
	}
	s.companionGiftTotals[key] = companionComboState{total: 3, seen: old}

	s.handleCompanionLine(giftLine("gift-2", 5), runtime)
	if len(runtime.events) != 2 || runtime.events[1].Count != 2 {
		t.Fatalf("expected delta 2 after pruning, got %+v", runtime.events)
	}
	if len(s.companionGiftTotals) != 1 {
		t.Fatalf("expected expired combo entries to be dropped, got %d entries", len(s.companionGiftTotals))
	}
	state, ok := s.companionGiftTotals[key]
	if !ok || state.total != 5 {
		t.Fatalf("expected the live combo to keep total 5, got %+v (present=%v)", state, ok)
	}
	if time.Since(state.seen) > time.Minute {
		t.Fatalf("expected the live combo last-seen to be refreshed, got %s ago", time.Since(state.seen))
	}

	// A repeated cumulative count emits nothing but still refreshes recency.
	s.companionGiftTotals[key] = companionComboState{total: 5, seen: old}
	s.handleCompanionLine(giftLine("gift-3", 5), runtime)
	if len(runtime.events) != 2 {
		t.Fatalf("expected a duplicate cumulative count to emit nothing, got %+v", runtime.events)
	}
	state, ok = s.companionGiftTotals[key]
	if !ok || state.total != 5 {
		t.Fatalf("expected the live combo to keep total 5 after a duplicate, got %+v (present=%v)", state, ok)
	}
	if !state.seen.After(old) || time.Since(state.seen) > time.Minute {
		t.Fatalf("expected a duplicate cumulative count to refresh last-seen, got %s", state.seen)
	}

	s.handleCompanionLine(giftLine("gift-4", 7), runtime)
	if len(runtime.events) != 3 || runtime.events[2].Count != 2 {
		t.Fatalf("expected delta 2 after the pruned combo resumed, got %+v", runtime.events)
	}
	if state := s.companionGiftTotals[key]; state.total != 7 {
		t.Fatalf("expected the live combo total to reach 7, got %+v", state)
	}
}

func TestCompanionGiftComboMapBoundedThroughHandler(t *testing.T) {
	s := testSource()
	runtime := &fakeRuntime{}
	const events = companionComboCap + 64
	for i := 0; i < events; i++ {
		line := fmt.Sprintf(`[20261205/20:00:00:0000][I][/main-window][1][InteractiveGiftsModule] onGift GeneralGift {"id":"gift-%d","mergeKey":"combo-%d","comboCount":1,"user":{"userId":%d,"userName":"观众"},"giftInfo":{"id":7,"name":"穿云箭"}}`, i, i, i)
		s.handleCompanionLine(line, runtime)
	}
	if len(runtime.events) != events {
		t.Fatalf("expected %d gift events, got %d", events, len(runtime.events))
	}
	if len(s.companionGiftTotals) > companionComboCap {
		t.Fatalf("expected combo totals to stay within cap %d, got %d", companionComboCap, len(s.companionGiftTotals))
	}
	newest := fmt.Sprintf("%d:7:combo-%d", events-1, events-1)
	if _, ok := s.companionGiftTotals[newest]; !ok {
		t.Fatalf("expected the newest combo key %q to survive", newest)
	}
	if _, ok := s.companionGiftTotals["0:7:combo-0"]; ok {
		t.Fatal("expected the oldest combo key to be evicted")
	}
	if len(s.companionGiftPairs) > companionGiftPairKeyCap {
		t.Fatalf("expected gift pair keys to stay within cap %d, got %d", companionGiftPairKeyCap, len(s.companionGiftPairs))
	}
}

func TestCompanionInjectComboDeltaSurvivesPrune(t *testing.T) {
	s := testSource()
	runtime := &fakeRuntime{}
	key := "7:7:combo-1"
	feed := func(cumulative int) companionAuthorFeed {
		return companionAuthorFeed{Gifts: []companionAuthorGift{{
			ID:         fmt.Sprintf("gift-%d", cumulative),
			User:       userInfo{PrincipalID: "7", UserName: "送礼人"},
			GiftID:     "7",
			ComboID:    "combo-1",
			Count:      1,
			Cumulative: cumulative,
		}}}
	}

	s.emitCompanionAuthorFeed(feed(3), runtime)
	if len(runtime.events) != 1 || runtime.events[0].Count != 3 {
		t.Fatalf("expected the first injected delta to be 3, got %+v", runtime.events)
	}

	old := time.Now().Add(-companionComboTTL - time.Minute)
	for i := 0; i < companionComboCap; i++ {
		s.companionInjectCombos[fmt.Sprintf("stale-%04d:7:combo", i)] = companionComboState{total: 1, seen: old}
	}
	s.companionInjectCombos[key] = companionComboState{total: 3, seen: old}

	s.emitCompanionAuthorFeed(feed(5), runtime)
	if len(runtime.events) != 2 || runtime.events[1].Count != 2 {
		t.Fatalf("expected injected delta 2 after pruning, got %+v", runtime.events)
	}
	if len(s.companionInjectCombos) != 1 {
		t.Fatalf("expected expired injected combo entries to be dropped, got %d entries", len(s.companionInjectCombos))
	}
	state, ok := s.companionInjectCombos[key]
	if !ok || state.total != 5 {
		t.Fatalf("expected the live injected combo to keep total 5, got %+v (present=%v)", state, ok)
	}
	if time.Since(state.seen) > time.Minute {
		t.Fatalf("expected the injected combo last-seen to be refreshed, got %s ago", time.Since(state.seen))
	}

	// A repeated cumulative count emits nothing but still refreshes recency.
	s.companionInjectCombos[key] = companionComboState{total: 5, seen: old}
	s.emitCompanionAuthorFeed(feed(5), runtime)
	if len(runtime.events) != 2 {
		t.Fatalf("expected a duplicate cumulative count to emit nothing, got %+v", runtime.events)
	}
	state, ok = s.companionInjectCombos[key]
	if !ok || state.total != 5 {
		t.Fatalf("expected the live injected combo to keep total 5 after a duplicate, got %+v (present=%v)", state, ok)
	}
	if !state.seen.After(old) || time.Since(state.seen) > time.Minute {
		t.Fatalf("expected a duplicate cumulative count to refresh last-seen, got %s", state.seen)
	}

	s.emitCompanionAuthorFeed(feed(9), runtime)
	if len(runtime.events) != 3 || runtime.events[2].Count != 4 {
		t.Fatalf("expected injected delta 4 after the pruned combo resumed, got %+v", runtime.events)
	}
	if state := s.companionInjectCombos[key]; state.total != 9 {
		t.Fatalf("expected the live injected combo total to reach 9, got %+v", state)
	}
}

func TestCompanionGiftPairCleanup(t *testing.T) {
	t.Run("expired pair is dropped and does not consume gifts", func(t *testing.T) {
		s := testSource()
		old := time.Now().Add(-companionGiftPairWindow - time.Second)
		s.companionGiftPairs = map[string][]companionGiftPair{
			"u:g": {{at: old, source: "general", count: 5}},
		}
		if got := s.pairCompanionGift("u", "g", 3, "assistant"); got != 3 {
			t.Fatalf("expected an expired pair not to consume gifts, got %d remaining", got)
		}
		pairs := s.companionGiftPairs["u:g"]
		if len(pairs) != 1 || pairs[0].source != "assistant" || pairs[0].count != 3 {
			t.Fatalf("expected only the fresh assistant pair, got %+v", pairs)
		}
	})

	t.Run("outer key is removed when no pairs remain", func(t *testing.T) {
		s := testSource()
		now := time.Now()
		s.companionGiftPairs = map[string][]companionGiftPair{
			"u:g": {
				{at: now.Add(-companionGiftPairWindow - time.Second), source: "general", count: 5},
				{at: now, source: "general", count: 1},
			},
		}
		if got := s.pairCompanionGift("u", "g", 1, "assistant"); got != 0 {
			t.Fatalf("expected the fresh general pair to consume the gift, got %d remaining", got)
		}
		if pairs, ok := s.companionGiftPairs["u:g"]; ok {
			t.Fatalf("expected the empty gift pair key to be removed, got %+v", pairs)
		}
	})

	t.Run("per-key pair cap is preserved", func(t *testing.T) {
		s := testSource()
		for i := 0; i < companionGiftPairPerKey+20; i++ {
			if got := s.pairCompanionGift("u", "g", 1, "general"); got != 1 {
				t.Fatalf("expected the same-source gift to stay unpaired, got %d remaining", got)
			}
		}
		pairs := s.companionGiftPairs["u:g"]
		if len(pairs) != companionGiftPairPerKey {
			t.Fatalf("expected the pair slice to stay at %d, got %d", companionGiftPairPerKey, len(pairs))
		}
	})
}

func TestCompanionGiftPairPrune(t *testing.T) {
	t.Run("expired keys are dropped", func(t *testing.T) {
		s := testSource()
		now := time.Now()
		s.companionGiftPairs = map[string][]companionGiftPair{}
		for i := 0; i < companionGiftPairKeyCap+32; i++ {
			s.companionGiftPairs[fmt.Sprintf("expired-%04d:7", i)] = []companionGiftPair{
				{at: now.Add(-companionGiftPairWindow - time.Minute), source: "general", count: 1},
			}
		}
		s.companionGiftPairs["live:7"] = []companionGiftPair{{at: now, source: "general", count: 1}}
		if got := s.pairCompanionGift("new", "7", 1, "general"); got != 1 {
			t.Fatalf("expected the new gift to pair as itself, got %d remaining", got)
		}
		if len(s.companionGiftPairs) > companionGiftPairKeyCap {
			t.Fatalf("expected the pair map within cap %d, got %d", companionGiftPairKeyCap, len(s.companionGiftPairs))
		}
		if _, ok := s.companionGiftPairs["live:7"]; !ok {
			t.Fatal("expected the live pair key to survive")
		}
		if _, ok := s.companionGiftPairs["new:7"]; !ok {
			t.Fatal("expected the new pair key to survive")
		}
		if _, ok := s.companionGiftPairs["expired-0000:7"]; ok {
			t.Fatal("expected expired pair keys to be dropped")
		}
	})

	t.Run("oldest keys are evicted to cap", func(t *testing.T) {
		s := testSource()
		now := time.Now()
		s.companionGiftPairs = map[string][]companionGiftPair{}
		for i := 0; i < companionGiftPairKeyCap; i++ {
			key := fmt.Sprintf("fresh-%04d:7", i)
			s.companionGiftPairs[key] = []companionGiftPair{{
				at:     now.Add(-time.Duration(companionGiftPairKeyCap-i) * 10 * time.Microsecond),
				source: "general",
				count:  1,
			}}
		}
		if got := s.pairCompanionGift("new", "7", 1, "general"); got != 1 {
			t.Fatalf("expected the new gift to pair as itself, got %d remaining", got)
		}
		if len(s.companionGiftPairs) > companionGiftPairKeyCap {
			t.Fatalf("expected the pair map within cap %d, got %d", companionGiftPairKeyCap, len(s.companionGiftPairs))
		}
		if _, ok := s.companionGiftPairs["new:7"]; !ok {
			t.Fatal("expected the newest pair key to survive eviction")
		}
		if _, ok := s.companionGiftPairs["fresh-0000:7"]; ok {
			t.Fatal("expected the oldest pair key to be evicted")
		}
		freshest := fmt.Sprintf("fresh-%04d:7", companionGiftPairKeyCap-1)
		if _, ok := s.companionGiftPairs[freshest]; !ok {
			t.Fatalf("expected the freshest pair key %q to survive eviction", freshest)
		}
	})
}
