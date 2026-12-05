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
