package web

import (
	"fmt"
	"testing"
	"time"

	"github.com/ohmykreee/live-rechat/internal/domain"
)

func TestPresenceStatsDeduplicatesAndOrders(t *testing.T) {
	tracker := NewPresenceTracker(0, 0)
	if tracker.UpdateStats(domain.PlatformBilibili, domain.RoomStats{Online: 100, Text: "100", Metric: domain.RoomMetricOnline}) != true {
		t.Fatal("first stats update should change state")
	}
	if tracker.UpdateStats(domain.PlatformBilibili, domain.RoomStats{Online: 100, Text: "100", Metric: domain.RoomMetricOnline}) != false {
		t.Fatal("identical stats update should be ignored")
	}
	if tracker.UpdateStats(domain.PlatformKuaishou, domain.RoomStats{Text: "1.2万", Metric: domain.RoomMetricWatching}) != true {
		t.Fatal("second platform stats should be accepted")
	}
	stats := tracker.Stats()
	if len(stats) != 2 || stats[0].Platform != domain.PlatformBilibili || stats[1].Platform != domain.PlatformKuaishou {
		t.Fatalf("unexpected stats order: %+v", stats)
	}
	if stats[0].Online != 100 || stats[1].Text != "1.2万" {
		t.Fatalf("unexpected stats values: %+v", stats)
	}
}

func TestPresenceKeepsAndUpgradesAvatar(t *testing.T) {
	tracker := NewPresenceTracker(0, 0)
	if !tracker.Enter(domain.PlatformBilibili, domain.User{ID: "1", Name: "观众甲"}, nil, "") {
		t.Fatal("first enter should change the list")
	}
	if got := tracker.Snapshot()[0].User.Avatar; got != "" {
		t.Fatalf("unexpected initial avatar %q", got)
	}

	// A later event without an avatar must not clear the known one.
	tracker.Touch(domain.PlatformBilibili, domain.User{ID: "1", Name: "观众甲", Avatar: "https://i0.hdslb.com/bfs/face/a.png"})
	if got := tracker.Snapshot()[0].User.Avatar; got != "https://i0.hdslb.com/bfs/face/a.png" {
		t.Fatalf("unexpected avatar after touch %q", got)
	}
	tracker.Enter(domain.PlatformBilibili, domain.User{ID: "1", Name: "观众甲"}, nil, "")
	if got := tracker.Snapshot()[0].User.Avatar; got != "https://i0.hdslb.com/bfs/face/a.png" {
		t.Fatalf("unexpected avatar after enter %q", got)
	}

	// A repeated event may replace the avatar, but only with a non-empty one.
	if !tracker.Touch(domain.PlatformBilibili, domain.User{ID: "1", Name: "观众甲", Avatar: "https://i0.hdslb.com/bfs/face/b.png"}) {
		t.Fatal("a changed avatar should change the list")
	}
	if got := tracker.Snapshot()[0].User.Avatar; got != "https://i0.hdslb.com/bfs/face/b.png" {
		t.Fatalf("unexpected avatar after update %q", got)
	}
}

func TestPresenceClearDropsPeopleAndStats(t *testing.T) {
	tracker := NewPresenceTracker(0, 0)
	tracker.Enter(domain.PlatformBilibili, domain.User{ID: "1", Name: "观众甲"}, nil, "")
	tracker.UpdateStats(domain.PlatformBilibili, domain.RoomStats{Online: 100, Text: "100", Metric: domain.RoomMetricOnline})
	if len(tracker.Snapshot()) != 1 || len(tracker.Stats()) != 1 {
		t.Fatal("presence should hold one person and one metric before the clear")
	}

	tracker.Clear()

	if people := tracker.Snapshot(); len(people) != 0 {
		t.Fatalf("present people should be empty after the clear, got %+v", people)
	}
	if stats := tracker.Stats(); len(stats) != 0 {
		t.Fatalf("room metrics should be empty after the clear, got %+v", stats)
	}
	if count := tracker.Count(); count != 0 {
		t.Fatalf("present count should be zero after the clear, got %d", count)
	}
}

func TestPresenceSnapshotKeepsNewestVisibleInOrder(t *testing.T) {
	tracker := NewPresenceTracker(time.Hour, 2)
	platform := domain.PlatformBilibili
	viewers := []domain.User{
		{ID: "a", Name: "A"},
		{ID: "b", Name: "Zed"},
		{ID: "c", Name: "Amy"},
		{ID: "d", Name: "D"},
	}
	for _, user := range viewers {
		tracker.Enter(platform, user, nil, "")
	}
	base := time.Now()
	tracker.mu.Lock()
	for _, user := range viewers {
		key := presentKey(platform, user)
		item := tracker.items[key]
		switch user.ID {
		case "a":
			item.LastSeen = base.Add(-time.Hour)
		case "b", "c":
			item.LastSeen = base
		case "d":
			item.LastSeen = base.Add(-time.Minute)
		}
		tracker.items[key] = item
	}
	tracker.mu.Unlock()

	got := tracker.Snapshot()
	if len(got) != 2 {
		t.Fatalf("snapshot length = %d, want 2", len(got))
	}
	if got[0].User.Name != "Amy" || got[1].User.Name != "Zed" {
		t.Fatalf("snapshot order = [%s, %s], want [Amy, Zed]", got[0].User.Name, got[1].User.Name)
	}
}

func TestPresenceHardLimitEvictsOldest(t *testing.T) {
	tracker := NewPresenceTracker(time.Hour, 1000)
	platform := domain.PlatformBilibili
	for i := 0; i < presenceHardLimit; i++ {
		id := fmt.Sprintf("old-%05d", i)
		tracker.Enter(platform, domain.User{ID: id, Name: id}, nil, "")
	}
	oldSeen := time.Now().Add(-time.Minute)
	tracker.mu.Lock()
	for key, item := range tracker.items {
		item.LastSeen = oldSeen
		tracker.items[key] = item
	}
	tracker.mu.Unlock()

	newUser := domain.User{ID: "new-0", Name: "new-0"}
	if !tracker.Enter(platform, newUser, nil, "") {
		t.Fatal("new viewer should change the list")
	}
	if got := len(tracker.items); got > presenceHardLimit {
		t.Fatalf("retained viewers = %d, exceeds hard limit %d", got, presenceHardLimit)
	}
	if got := tracker.Count(); got != len(tracker.items) {
		t.Fatalf("count = %d, retained = %d; want the same count", got, len(tracker.items))
	}
	tracker.mu.Lock()
	_, kept := tracker.items[presentKey(platform, newUser)]
	tracker.mu.Unlock()
	if !kept {
		t.Fatal("the newest viewer should survive eviction")
	}
	if got := tracker.Snapshot(); len(got) != 1000 || got[0].User.ID != "new-0" {
		t.Fatalf("snapshot should keep the newest viewer first and fill the display limit, got %d rows", len(got))
	}

	for i := 1; i <= presenceEvictBatch+20; i++ {
		id := fmt.Sprintf("new-%05d", i)
		tracker.Enter(platform, domain.User{ID: id, Name: id}, nil, "")
	}
	if got := len(tracker.items); got > presenceHardLimit {
		t.Fatalf("retained viewers = %d after sustained inserts, exceeds hard limit %d", got, presenceHardLimit)
	}
}
