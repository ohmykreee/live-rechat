package main

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/ohmykreee/live-rechat/internal/domain"
)

// The synthetic workload starts at the normalized Event boundary. Each template
// only contains fields that a real input source can produce; the engine and all
// four consumers below that boundary are the production implementations.

type platformWeight struct {
	platform string
	weight   int
}

var maxPlatforms = []platformWeight{
	{domain.PlatformBilibili, 30},
	{domain.PlatformKuaishou, 20},
	{domain.PlatformAcFun, 10},
	{domain.PlatformYouTube, 20},
	{domain.PlatformTwitch, 20},
}

var normalPlatforms = []platformWeight{
	{domain.PlatformBilibili, 50},
	{domain.PlatformYouTube, 25},
	{domain.PlatformTwitch, 25},
}

const activeGiftCount = 32

func coreSourceKeys(platform string) []struct {
	kind     domain.Kind
	sourceID string
	label    string
	item     string
	action   string
} {
	keys := []struct {
		kind     domain.Kind
		sourceID string
		label    string
		item     string
		action   string
	}{
		{domain.KindMessage, "chat", "Chat", "", ""},
		{domain.KindPaidTop, "super_chat", "Super Chat", "", ""},
		{domain.KindInteraction, "like", "Like", "", "like"},
		{domain.KindMembership, "membership", "Membership", "", ""},
		{domain.KindEnter, "enter:normal", "Enter", "", ""},
	}
	for index := 0; index < activeGiftCount; index++ {
		keys = append(keys, struct {
			kind     domain.Kind
			sourceID string
			label    string
			item     string
			action   string
		}{domain.KindGift, fmt.Sprintf("bench:gift:%s:%02d", platform, index), fmt.Sprintf("Bench gift %02d", index), fmt.Sprintf("Gift %02d", index), ""})
	}
	return keys
}

func giftSourceID(platform string, index int) string {
	return fmt.Sprintf("bench:gift:%s:%02d", platform, index%activeGiftCount)
}

func choosePlatform(roll int, weights []platformWeight) string {
	total := 0
	for _, item := range weights {
		total += item.weight
	}
	roll %= total
	for _, item := range weights {
		if roll < item.weight {
			return item.platform
		}
		roll -= item.weight
	}
	return weights[len(weights)-1].platform
}

func stableMix(platform string, index int) domain.Kind {
	// Fixed large-room shape: chat dominates, while every event family remains
	// visible so all mapping kinds and consumer match paths participate.
	switch value := index % 100; {
	case value < 82:
		return domain.KindMessage
	case value < 89:
		return domain.KindEnter
	case value < 93:
		return domain.KindGift
	case value < 97:
		return domain.KindInteraction
	case value < 99:
		return domain.KindMembership
	default:
		return domain.KindPaidTop
	}
}

var chatSamples = []string{
	"这个操作太稳了，学到了。",
	"哈哈哈哈哈哈，主播太有节目效果了",
	"刚进来，请问现在打到哪一关了？",
	"nice play, that was clean",
	"BGM 叫什么名字？求歌名",
	"官方能不能把这个 Bug 修一下",
	"晚上好，今天人好多",
	"6666666666666666666666",
	"watching from the other side of the world",
	"这个礼物特效也太好看了吧",
	"新人报道，先关注了",
	"下一把继续冲榜！",
}

var giftAmounts = []float64{1, 5, 10, 30, 50, 100}

type workload struct {
	profile      string
	platforms    []platformWeight
	users        map[string][]domain.User
	prefillUsers []prefillUser
	events       []domain.Event
	nextNew      atomic.Uint64
}

type prefillUser struct {
	platform string
	user     domain.User
}

func newWorkload(profile string, seed uint64, poolSize int) *workload {
	platforms := maxPlatforms
	if profile == "normal" {
		platforms = normalPlatforms
	}
	if poolSize <= 0 {
		poolSize = 100000
		if profile == "normal" {
			poolSize = 20000
		}
	}
	w := &workload{
		profile: profile, platforms: platforms, users: map[string][]domain.User{},
		prefillUsers: make([]prefillUser, 0, poolSize), events: make([]domain.Event, 1024),
	}
	for index := 0; index < poolSize; index++ {
		platform := platforms[index%len(platforms)]
		name := fmt.Sprintf("viewer_%05d", index)
		if platform.platform == domain.PlatformBilibili {
			name = fmt.Sprintf("观众%05d", index)
		}
		user := domain.User{
			ID:        fmt.Sprintf("%s-u%05d", platform.platform, index),
			Name:      name,
			Avatar:    fmt.Sprintf("https://i0.hdslb.com/bfs/face/bench_%s_%05d.jpg", platform.platform, index),
			Level:     index % 61,
			Role:      "member",
			RoleLabel: "member",
		}
		w.users[platform.platform] = append(w.users[platform.platform], user)
		w.prefillUsers = append(w.prefillUsers, prefillUser{platform: platform.platform, user: user})
	}
	for index := range w.events {
		mixIndex := index + int(seed%97)
		platform := choosePlatform(mixIndex*7+index/3, platforms)
		kind := stableMix(platform, mixIndex)
		platformUsers := w.users[platform]
		user := platformUsers[(index*197+int(seed%1009))%len(platformUsers)]
		event := domain.Event{
			Platform: platform,
			Source:   "bench-" + platform,
			Kind:     kind,
			SourceID: "chat",
			User:     user,
			Metadata: map[string]any{
				"origin":  "bench",
				"worker":  index % 12,
				"badge":   map[string]any{"level": index % 61},
				"is_vip":  index%17 == 0,
				"content": "synthetic",
			},
		}
		switch kind {
		case domain.KindMessage:
			event.Content = chatSamples[index%len(chatSamples)]
		case domain.KindPaidTop:
			event.SourceID = "super_chat"
			event.Descriptor = "Super Chat"
			event.Content = chatSamples[(index+3)%len(chatSamples)]
			event.Amount = giftAmounts[2+(index%4)]
			event.Currency = "CNY"
			event.Metadata["amount"] = event.Amount
		case domain.KindGift:
			giftIndex := index % activeGiftCount
			event.SourceID = giftSourceID(platform, giftIndex)
			event.Descriptor = fmt.Sprintf("Bench gift %02d", giftIndex)
			event.Item = fmt.Sprintf("Gift %02d", giftIndex)
			event.Amount = giftAmounts[index%len(giftAmounts)]
			event.Currency = "CNY"
			event.Count = 1 + index%3
			event.Metadata["amount"] = event.Amount
			event.Metadata["count"] = event.Count
		case domain.KindInteraction:
			event.SourceID = "like"
			event.Descriptor = "Like"
			event.Action = "like"
			event.Count = 1
			event.Metadata["count"] = 1
		case domain.KindMembership:
			event.SourceID = "membership"
			event.Descriptor = "Membership"
			event.Role = "member"
			event.User.RoleLabel = "member"
		case domain.KindEnter:
			event.SourceID = "enter:normal"
			event.Descriptor = "Enter"
		}
		w.events[index] = event
	}
	return w
}

func (w *workload) next(serial uint64, uniquePresence bool, now time.Time) domain.Event {
	event := w.events[serial%uint64(len(w.events))]
	event.OccurredAt = now
	platformUsers := w.users[event.Platform]
	user := platformUsers[(serial*7919+uint64(len(event.User.ID)))%uint64(len(platformUsers))]
	event.User = user
	if uniquePresence && (event.Kind == domain.KindEnter || event.Kind == domain.KindMembership) {
		id := w.nextNew.Add(1)
		event.User.ID = fmt.Sprintf("live-%d-%d", os.Getpid(), id)
		event.User.Name = fmt.Sprintf("new_viewer_%d", id)
		event.User.Avatar = fmt.Sprintf("https://i0.hdslb.com/bfs/face/live_%d.jpg", id)
	}
	return event
}

func (w *workload) prefillEvent(serial uint64, now time.Time) domain.Event {
	entry := w.prefillUsers[int(serial)%len(w.prefillUsers)]
	return domain.Event{
		Platform:   entry.platform,
		Source:     "bench-prefill",
		Kind:       domain.KindEnter,
		SourceID:   "enter:normal",
		Descriptor: "Enter",
		User:       entry.user,
		OccurredAt: now,
		Metadata: map[string]any{
			"origin": "bench-prefill",
			"badge":  map[string]any{"level": serial % 61},
		},
	}
}

func (w *workload) messageOnly(serial uint64, now time.Time) domain.Event {
	event := w.next(serial, false, now)
	event.Kind = domain.KindMessage
	event.SourceID = "chat"
	event.Descriptor = ""
	event.Item = ""
	event.Action = ""
	event.Role = ""
	event.Content = chatSamples[serial%uint64(len(chatSamples))]
	event.Amount = 0
	event.Currency = ""
	event.Count = 0
	event.User.RoleLabel = "member"
	return event
}

func parseRate(raw string) (float64, error) {
	value, err := strconv.ParseFloat(strings.TrimSpace(raw), 64)
	if err != nil || value <= 0 {
		return 0, fmt.Errorf("rate must be a positive number")
	}
	return value, nil
}
