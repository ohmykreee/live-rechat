package web

import (
	"testing"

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
