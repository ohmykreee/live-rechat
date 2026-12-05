package twitch

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/ohmykreee/live-rechat/internal/domain"
)

func TestParseIRCLine(t *testing.T) {
	line := `@badge-info=subscriber/16;badges=broadcaster/1;color=#0000FF;display-name=foo\sbar;emotes=;id=f80a19d6;mod=0;room-id=713936733;tmi-sent-ts=1642696567751;user-id=713936733 :foofoo!foofoo@foofoo.tmi.twitch.tv PRIVMSG #bar :bleedPurple`
	message := parseIRCLine(line)
	if message.Command != "PRIVMSG" {
		t.Fatalf("command = %q", message.Command)
	}
	if message.Tags["display-name"] != "foo bar" {
		t.Fatalf("tag unescape = %q", message.Tags["display-name"])
	}
	if len(message.Params) != 1 || message.Params[0] != "#bar" {
		t.Fatalf("params = %#v", message.Params)
	}
	if message.Trailing != "bleedPurple" {
		t.Fatalf("trailing = %q", message.Trailing)
	}
	if nickFromPrefix(message.Prefix) != "foofoo" {
		t.Fatalf("nick = %q", nickFromPrefix(message.Prefix))
	}
}

func TestUnescapeTag(t *testing.T) {
	cases := map[string]string{
		`a\sb`:   "a b",
		`a\:b`:   "a;b",
		`a\\b`:   `a\b`,
		`a\rb`:   "a\rb",
		`a\nb`:   "a\nb",
		`a\qb`:   "aqb",
		`trail\`: "trail",
	}
	for input, want := range cases {
		if got := unescapeTag(input); got != want {
			t.Errorf("unescapeTag(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestIRCChatMessage(t *testing.T) {
	message := parseIRCLine(`@badges=moderator/1,subscriber/12;badge-info=subscriber/16;color=#FF0000;display-name=Viewer;id=abc;tmi-sent-ts=1642696567751;user-id=42 :viewer!viewer@viewer.tmi.twitch.tv PRIVMSG #chan :hello world`)
	events := ircEvents(message)
	if len(events) != 1 {
		t.Fatalf("events = %d", len(events))
	}
	event := events[0]
	if event.Kind != domain.KindMessage || event.Content != "hello world" {
		t.Fatalf("unexpected event: %+v", event)
	}
	if event.User.ID != "42" || event.User.Name != "Viewer" {
		t.Fatalf("unexpected user: %+v", event.User)
	}
	if !strings.Contains(event.User.RoleLabel, "房管") || !strings.Contains(event.User.RoleLabel, "16 个月") {
		t.Fatalf("role label = %q", event.User.RoleLabel)
	}
	if event.OccurredAt.UnixMilli() != 1642696567751 {
		t.Fatalf("time = %v", event.OccurredAt)
	}
}

func TestIRCCheer(t *testing.T) {
	message := parseIRCLine(`@bits=150;display-name=Cheerer;user-id=7;tmi-sent-ts=1642696567751 :cheerer!cheerer@cheerer.tmi.twitch.tv PRIVMSG #chan :cheer100 nice`)
	events := ircEvents(message)
	if len(events) != 1 || events[0].Kind != domain.KindGift || events[0].Count != 150 {
		t.Fatalf("unexpected events: %+v", events)
	}
	if events[0].Content != "cheer100 nice" {
		t.Fatalf("content = %q", events[0].Content)
	}
}

func TestIRCUserNoticeResub(t *testing.T) {
	message := parseIRCLine(`@badge-info=subscriber/16;badges=subscriber/12;display-name=Viewer;msg-id=resub;msg-param-cumulative-months=16;msg-param-sub-plan=1000;system-msg=Viewer\ssubscribed\sat\sTier\s1;tmi-sent-ts=1642696567751;user-id=42 :viewer!viewer@viewer.tmi.twitch.tv USERNOTICE #chan :still here`)
	events := ircEvents(message)
	if len(events) != 1 {
		t.Fatalf("events = %d", len(events))
	}
	event := events[0]
	if event.Kind != domain.KindMembership || event.Count != 16 || event.Content != "still here" {
		t.Fatalf("unexpected event: %+v", event)
	}
	if event.SourceID != "subscription:resub" {
		t.Fatalf("source id = %q", event.SourceID)
	}
}

func TestChatMessageEventBits(t *testing.T) {
	raw := []byte(`{
		"broadcaster_user_id": "1",
		"chatter_user_id": "42",
		"chatter_user_login": "viewer",
		"chatter_user_name": "Viewer",
		"message_id": "m1",
		"message": {"text": "cheer100 nice", "fragments": [{"type": "cheermote", "cheermote": {"bits": 100}}]},
		"message_type": "text",
		"badges": [{"set_id": "subscriber", "id": "12", "info": "16"}],
		"cheer": {"bits": 100},
		"color": "#FF0000"
	}`)
	events := eventsubEvents("channel.chat.message", raw)
	if len(events) != 1 {
		t.Fatalf("events = %d", len(events))
	}
	event := events[0]
	if event.Kind != domain.KindGift || event.Count != 100 || event.SourceID != "bits" {
		t.Fatalf("unexpected event: %+v", event)
	}
	if event.Metadata["bits"] != 100 {
		t.Fatalf("bits metadata = %v", event.Metadata["bits"])
	}
	if !strings.Contains(event.User.RoleLabel, "16 个月") {
		t.Fatalf("role label = %q", event.User.RoleLabel)
	}
}

func TestChatMessageEventPlain(t *testing.T) {
	raw := []byte(`{
		"chatter_user_id": "42", "chatter_user_login": "viewer", "chatter_user_name": "Viewer",
		"message_id": "m2", "message": {"text": "hello"}, "message_type": "text", "badges": []
	}`)
	events := eventsubEvents("channel.chat.message", raw)
	if len(events) != 1 || events[0].Kind != domain.KindMessage || events[0].Content != "hello" {
		t.Fatalf("unexpected events: %+v", events)
	}
}

func TestChatNotificationRaid(t *testing.T) {
	raw := []byte(`{
		"chatter_user_id": "9", "chatter_user_login": "raider", "chatter_user_name": "Raider",
		"notice_type": "raid", "system_message": "Raider is raiding with 50 viewers",
		"raid": {"user_id": "9", "user_name": "Raider", "user_login": "raider", "viewer_count": 50}
	}`)
	events := eventsubEvents("channel.chat.notification", raw)
	if len(events) != 1 {
		t.Fatalf("events = %d", len(events))
	}
	event := events[0]
	if event.Kind != domain.KindInteraction || event.SourceID != "raid" || event.Count != 50 {
		t.Fatalf("unexpected event: %+v", event)
	}
}

func TestChatNotificationSubGift(t *testing.T) {
	raw := []byte(`{
		"chatter_user_id": "9", "chatter_user_name": "Gifter", "notice_type": "community_sub_gift",
		"system_message": "Gifter gifted 5 subscriptions",
		"community_sub_gift": {"id": "g1", "total": 5, "sub_tier": "1000"}
	}`)
	events := eventsubEvents("channel.chat.notification", raw)
	if len(events) != 1 || events[0].Kind != domain.KindMembership || events[0].Count != 5 {
		t.Fatalf("unexpected events: %+v", events)
	}
}

func TestSeenIDs(t *testing.T) {
	seen := newSeenIDs(2)
	if seen.add("a") {
		t.Fatal("first add must be unseen")
	}
	if !seen.add("a") {
		t.Fatal("second add must be seen")
	}
	seen.add("b")
	seen.add("c")
	if !seen.add("b") {
		t.Fatal("expected eviction of the oldest id")
	}
	if seen.add("") {
		t.Fatal("empty ids are never seen")
	}
}

func TestChannelLogin(t *testing.T) {
	cases := map[string]string{
		"SomeChannel":                        "somechannel",
		"#SomeChannel":                       "somechannel",
		"https://www.twitch.tv/SomeChannel":  "somechannel",
		"twitch.tv/SomeChannel?foo=bar":      "somechannel",
		"https://www.twitch.tv/SomeChannel/": "somechannel",
	}
	for input, want := range cases {
		if got := channelLogin(input); got != want {
			t.Errorf("channelLogin(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestEventsubEventsIgnoresUnknown(t *testing.T) {
	var payload map[string]any
	if err := json.Unmarshal([]byte(`{"notice_type":"watch_streak"}`), &payload); err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(payload)
	if events := eventsubEvents("channel.chat.notification", raw); len(events) != 0 {
		t.Fatalf("unexpected events: %+v", events)
	}
}
