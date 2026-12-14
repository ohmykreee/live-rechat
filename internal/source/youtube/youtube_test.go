package youtube

import (
	"encoding/base64"
	"encoding/json"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/ohmykreee/live-rechat/internal/domain"
)

func TestParseVideoID(t *testing.T) {
	cases := map[string]string{
		"dQw4w9WgXcQ": "dQw4w9WgXcQ",
		"https://www.youtube.com/watch?v=dQw4w9WgXcQ":              "dQw4w9WgXcQ",
		"https://youtu.be/dQw4w9WgXcQ?t=10":                        "dQw4w9WgXcQ",
		"https://www.youtube.com/live/dQw4w9WgXcQ":                 "dQw4w9WgXcQ",
		"https://www.youtube.com/embed/dQw4w9WgXcQ":                "dQw4w9WgXcQ",
		"https://www.youtube.com/@somebody/live":                   "",
		"https://www.youtube.com/channel/UCuAXFkgsw1L7xaCfnd5JJOw": "",
	}
	for input, want := range cases {
		if got := parseVideoID(input); got != want {
			t.Errorf("parseVideoID(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestParseChannelRef(t *testing.T) {
	if ref := parseChannelRef("https://www.youtube.com/@somebody/live"); ref.handle != "somebody" {
		t.Errorf("handle = %q, want somebody", ref.handle)
	}
	if ref := parseChannelRef("@somebody"); ref.handle != "somebody" {
		t.Errorf("bare handle = %q, want somebody", ref.handle)
	}
	if ref := parseChannelRef("https://www.youtube.com/channel/UCuAXFkgsw1L7xaCfnd5JJOw"); ref.id != "UCuAXFkgsw1L7xaCfnd5JJOw" {
		t.Errorf("channel id = %q", ref.id)
	}
	if ref := parseChannelRef("https://www.youtube.com/user/somebody"); ref.username != "somebody" {
		t.Errorf("username = %q", ref.username)
	}
}

func TestBuildLiveContinuation(t *testing.T) {
	now := time.Unix(1796515200, 0).UTC()
	got := buildLiveContinuation("dQw4w9WgXcQ", "UCuAXFkgsw1L7xaCfnd5JJOw", now)
	want := "0ofMyAPFARpsQ2pnYURRb0xaRkYzTkhjNVYyZFlZMUVxSndvWVZVTjFRVmhHYTJkemR6Rk1OM2hoUTJadVpEVktTazkzRWd0a1VYYzBkemxYWjFoalVSb1Q2cWpkdVFFTkNndGtVWGMwZHpsWFoxaGpVU0FCKIDA0dK8vZgDMAA4AEABShsIABAAGAAgADoAQABKAFCAwNHSvL2YA1gDeABQwLKa0by9mANYgLTEtLq9mANoAYIBAggBiAEAmgECCACgAYDA0dK8vZgD"
	if got != want {
		t.Fatalf("continuation mismatch\n got: %s\nwant: %s", got, want)
	}
	if _, err := base64.URLEncoding.DecodeString(strings.ReplaceAll(got, "%3D", "=")); err != nil {
		t.Fatalf("continuation is not valid base64: %v", err)
	}
}

func TestNextContinuation(t *testing.T) {
	items := []map[string]json.RawMessage{{
		"invalidationContinuationData": json.RawMessage(`{"continuation":"abc","timeoutMs":7000}`),
	}}
	next, timeout, ended, err := nextContinuation(items)
	if err != nil || ended || next != "abc" || timeout != 7000 {
		t.Fatalf("next=%q timeout=%d ended=%v err=%v", next, timeout, ended, err)
	}
	if _, _, ended, err := nextContinuation([]map[string]json.RawMessage{{"playerSeekContinuationData": json.RawMessage(`{}`)}}); err != nil || !ended {
		t.Fatalf("playerSeek ended=%v err=%v", ended, err)
	}
}

func TestParseDisplayAmount(t *testing.T) {
	cases := []struct {
		text     string
		amount   float64
		currency string
	}{
		{"￥800", 800, "CNY"},
		{"$1.50", 1.5, "USD"},
		{"1,50 €", 1.5, "EUR"},
		{"1,234.56", 1234.56, ""},
		{"", 0, ""},
	}
	for _, test := range cases {
		amount, currency := parseDisplayAmount(test.text)
		if amount != test.amount || currency != test.currency {
			t.Errorf("parseDisplayAmount(%q) = %v %q, want %v %q", test.text, amount, currency, test.amount, test.currency)
		}
	}
}

func TestOfficialTextMessage(t *testing.T) {
	raw := `{
		"id": "msg-1",
		"snippet": {"type": "textMessageEvent", "publishedAt": "2026-12-05T12:00:00.000Z", "textMessageDetails": {"messageText": "hello"}},
		"authorDetails": {"channelId": "UC123", "displayName": "Viewer", "profileImageUrl": "http://example.com/a.png", "isChatModerator": true}
	}`
	var message liveChatMessage
	if err := json.Unmarshal([]byte(raw), &message); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	events := officialEvents(message)
	if len(events) != 1 {
		t.Fatalf("events = %d, want 1", len(events))
	}
	event := events[0]
	if event.Kind != domain.KindMessage || event.Content != "hello" || event.User.Name != "Viewer" || event.User.RoleLabel != "房管" {
		t.Fatalf("unexpected event: %+v", event)
	}
	if event.User.Avatar != "https://example.com/a.png" {
		t.Fatalf("unexpected avatar %q", event.User.Avatar)
	}
}

func TestOfficialSuperChat(t *testing.T) {
	raw := `{
		"id": "msg-2",
		"snippet": {
			"type": "superChatEvent",
			"publishedAt": "2026-12-05T12:00:00.000Z",
			"superChatDetails": {"amountMicros": "1750000", "currency": "USD", "amountDisplayString": "$1.75", "userComment": "nice", "tier": 1}
		},
		"authorDetails": {"channelId": "UC456", "displayName": "Supporter", "profileImageUrl": "https://example.com/supporter.png"}
	}`
	var message liveChatMessage
	if err := json.Unmarshal([]byte(raw), &message); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	events := officialEvents(message)
	if len(events) != 1 {
		t.Fatalf("events = %d, want 1", len(events))
	}
	event := events[0]
	if event.Kind != domain.KindPaidTop || event.Amount != 1.75 || event.Currency != "USD" || event.Content != "nice" {
		t.Fatalf("unexpected event: %+v", event)
	}
	if event.SourceID != "super_chat" {
		t.Fatalf("source id = %q", event.SourceID)
	}
	if event.User.Avatar != "https://example.com/supporter.png" {
		t.Fatalf("unexpected avatar %q", event.User.Avatar)
	}
}

func TestOfficialMembershipEvents(t *testing.T) {
	raw := `{
		"id": "msg-3",
		"snippet": {
			"type": "newSponsorEvent",
			"publishedAt": "2026-12-05T12:00:00.000Z",
			"newSponsorDetails": {"memberLevelName": "Member", "isUpgrade": false}
		},
		"authorDetails": {"channelId": "UC789", "displayName": "Member"}
	}`
	var message liveChatMessage
	if err := json.Unmarshal([]byte(raw), &message); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	events := officialEvents(message)
	if len(events) != 1 || events[0].Kind != domain.KindMembership || events[0].Role != "Member" {
		t.Fatalf("unexpected events: %+v", events)
	}
}

func TestReversePaidMessage(t *testing.T) {
	item := map[string]json.RawMessage{
		"liveChatPaidMessageRenderer": json.RawMessage(`{
			"id": "c-1",
			"timestampUsec": "1796515200000000",
			"authorName": {"simpleText": "Viewer"},
			"authorPhoto": {"thumbnails": [{"url": "//a"}, {"url": "//b"}]},
			"authorExternalChannelId": "UC999",
			"authorBadges": [{"liveChatAuthorBadgeRenderer": {"icon": {"iconType": "OWNER"}}}],
			"message": {"runs": [{"text": "nice"}]},
			"purchaseAmountText": {"simpleText": "￥800"},
			"bodyBackgroundColor": 4278190080
		}`),
	}
	events := reverseItemEvents(item)
	if len(events) != 1 {
		t.Fatalf("events = %d, want 1", len(events))
	}
	event := events[0]
	if event.Kind != domain.KindPaidTop || event.Amount != 800 || event.Currency != "CNY" {
		t.Fatalf("unexpected event: %+v", event)
	}
	if event.User.Avatar != "https://b" || event.User.RoleLabel != "主播" {
		t.Fatalf("unexpected user: %+v", event.User)
	}
	if event.OccurredAt.Unix() != 1796515200 {
		t.Fatalf("occurred = %v", event.OccurredAt)
	}
}

func TestReverseTextAndMembership(t *testing.T) {
	text := map[string]json.RawMessage{
		"liveChatTextMessageRenderer": json.RawMessage(`{
			"id": "c-2", "timestampUsec": "1796515200000000",
			"authorName": {"simpleText": "Viewer"}, "authorExternalChannelId": "UC1",
			"authorPhoto": {"thumbnails": [{"url": "//a"}, {"url": "//b"}]},
			"message": {"runs": [{"text": "hi "}, {"emoji": {"shortcuts": ["Kappa"]}}]}
		}`),
	}
	events := reverseItemEvents(text)
	if len(events) != 1 || events[0].Content != "hi Kappa" {
		t.Fatalf("unexpected text events: %+v", events)
	}
	if events[0].User.Avatar != "https://b" {
		t.Fatalf("unexpected text avatar %q", events[0].User.Avatar)
	}
	member := map[string]json.RawMessage{
		"liveChatMembershipItemRenderer": json.RawMessage(`{
			"id": "c-3", "timestampUsec": "1796515200000000",
			"authorName": {"simpleText": "Member"}, "authorExternalChannelId": "UC2",
			"authorPhoto": {"thumbnails": [{"url": "http://example.com/member.png"}]},
			"headerSubtext": {"runs": [{"text": "Welcome New Member!"}]}
		}`),
	}
	events = reverseItemEvents(member)
	if len(events) != 1 || events[0].Kind != domain.KindMembership {
		t.Fatalf("unexpected membership events: %+v", events)
	}
	if events[0].User.Avatar != "https://example.com/member.png" {
		t.Fatalf("unexpected membership avatar %q", events[0].User.Avatar)
	}
}

func TestDecodeAPIFailure(t *testing.T) {
	raw := []byte(`{"error":{"code":403,"message":"quota","errors":[{"reason":"quotaExceeded","message":"quota"}]}}`)
	err := decodeAPIFailure(403, raw)
	failure, ok := asAPIFailure(err)
	if !ok {
		t.Fatalf("expected an api failure, got %v", err)
	}
	if !failure.hasReason("quotaExceeded") {
		t.Fatalf("reasons = %v", failure.Reasons)
	}
	if !strings.Contains(failure.Error(), "quota") {
		t.Fatalf("message = %q", failure.Error())
	}
	ended := decodeAPIFailure(403, []byte(`{"error":{"code":403,"message":"ended","errors":[{"reason":"liveChatEnded"}]}}`))
	if failure, ok := asAPIFailure(ended); !ok || !failure.hasReason("liveChatEnded") {
		t.Fatalf("unexpected ended failure: %v", ended)
	}
}

func TestReverseEndpointCarriesNoCredential(t *testing.T) {
	parsed, err := url.Parse(reverseLiveChatURL)
	if err != nil {
		t.Fatalf("parse endpoint: %v", err)
	}
	if parsed.RawQuery != "" {
		t.Fatalf("reverse endpoint must not carry query parameters, got %q", parsed.RawQuery)
	}
	if strings.Contains(reverseLiveChatURL, "key=") {
		t.Fatal("reverse endpoint must not embed an API key")
	}
}
