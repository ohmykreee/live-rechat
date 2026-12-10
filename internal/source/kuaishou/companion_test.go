package kuaishou

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"google.golang.org/protobuf/encoding/protowire"

	"github.com/ohmykreee/live-rechat/internal/domain"
)

func TestCompanionCommentLog(t *testing.T) {
	s := testSource()
	runtime := &fakeRuntime{}
	line := `[20261205/20:00:00:0000][I][/main-window][1][InteractiveMessageModule] handleCommentMsg [{"commentId":"c1","content":"晚上好","user":{"userId":100,"userName":"观众甲","headUrl":"https://example.com/a.png"}}]`
	s.handleCompanionLine(line, runtime)
	s.handleCompanionLine(line, runtime)
	if len(runtime.events) != 1 {
		t.Fatalf("expected one deduplicated comment, got %+v", runtime.events)
	}
	event := runtime.events[0]
	if event.Kind != domain.KindMessage || event.Content != "晚上好" {
		t.Fatalf("unexpected comment event: %+v", event)
	}
	if event.User.ID != "100" || event.User.Name != "观众甲" || event.User.Avatar != "https://example.com/a.png" {
		t.Fatalf("unexpected comment user: %+v", event.User)
	}
	if event.Source != companionSource {
		t.Fatalf("unexpected source: %s", event.Source)
	}
}

func TestCompanionNativeCommentFeed(t *testing.T) {
	s := testSource()
	runtime := &fakeRuntime{}
	line := `12-06 16:21:01.600 [I] [25672] [magic_effect] Parse LiveAryaBroadcastMessage msg:{"comment_feeds":[{"id":"168e892b","user":{"user_id":"2244889189","user_name":"Kre魔王"},"time":"1796545261567","content":"1","comment_id":"b010c7e2"}],"watching_count":"2"}`
	s.handleCompanionLine(line, runtime)
	s.handleCompanionLine(line, runtime)
	if len(runtime.events) != 1 {
		t.Fatalf("expected one deduplicated native comment, got %+v", runtime.events)
	}
	event := runtime.events[0]
	if event.Kind != domain.KindMessage || event.Content != "1" {
		t.Fatalf("unexpected native comment event: %+v", event)
	}
	if event.User.ID != "2244889189" || event.User.Name != "Kre魔王" {
		t.Fatalf("unexpected native comment user: %+v", event.User)
	}
}

func TestCompanionRendererFeed(t *testing.T) {
	s := testSource()
	runtime := &fakeRuntime{}
	feed := `{"commentFeeds":[{"id":"9aefb693","commentId":"391fa04b","content":"55","user":{"userId":"2244889189","userName":"Kre魔王"}}],"watchingCount":"2"}`
	s.handleCompanionFeed(feed, runtime)
	if len(runtime.events) != 1 {
		t.Fatalf("expected one renderer comment, got %+v", runtime.events)
	}
	event := runtime.events[0]
	if event.Kind != domain.KindMessage || event.Content != "55" {
		t.Fatalf("unexpected renderer comment event: %+v", event)
	}
	if event.User.ID != "2244889189" || event.User.Name != "Kre魔王" {
		t.Fatalf("unexpected renderer comment user: %+v", event.User)
	}
}

func TestCompanionInjectionExpressionsStaySmall(t *testing.T) {
	expressions := append(companionHookSetupExpressions(), companionInjectionExpression)
	for index, expression := range expressions {
		if strings.TrimSpace(expression) == "" {
			t.Fatalf("injection expression %d is empty", index)
		}
		if len(expression) > 4096 {
			t.Fatalf("injection expression %d is too large: %d bytes", index, len(expression))
		}
	}
	if !strings.Contains(companionInjectionExpression, "__liveRechatPageHook") {
		t.Fatal("injection expression does not use the uploaded page hook")
	}
}

func TestCompanionNativeGiftComboDelta(t *testing.T) {
	s := testSource()
	runtime := &fakeRuntime{}
	first := `12-06 20:00:00.000 [I] [1] [magic_effect] Parse LiveAryaBroadcastMessage msg:{"gift_feeds":[{"id":"gift-1","user":{"user_id":"7","user_name":"送礼人"},"gift_id":"7","merge_key":"combo-1","batch_size":"1","combo_count":"3"}]}`
	second := `12-06 20:00:01.000 [I] [1] [magic_effect] Parse LiveAryaBroadcastMessage msg:{"gift_feeds":[{"id":"gift-2","user":{"user_id":"7","user_name":"送礼人"},"gift_id":"7","merge_key":"combo-1","batch_size":"1","combo_count":"5"}]}`
	s.handleCompanionLine(first, runtime)
	s.handleCompanionLine(second, runtime)
	s.handleCompanionLine(second, runtime)
	if len(runtime.events) != 2 {
		t.Fatalf("expected two native gift deltas, got %+v", runtime.events)
	}
	if runtime.events[0].Count != 3 || runtime.events[1].Count != 2 {
		t.Fatalf("unexpected native gift counts: %+v", runtime.events)
	}
	if runtime.events[0].Item != "穿云箭" || runtime.events[0].Amount != 6 {
		t.Fatalf("unexpected native gift event: %+v", runtime.events[0])
	}
}

func TestCompanionNativeUserFeeds(t *testing.T) {
	s := testSource()
	runtime := &fakeRuntime{}
	line := `12-06 20:00:00.000 [I] [1] [magic_effect] Parse LiveAryaBroadcastMessage msg:{"like_feeds":[{"id":"like-1","user":{"user_id":"7","user_name":"点赞人"}}],"share_feeds":[{"id":"share-1","user":{"user_id":"8","user_name":"分享人"}}],"follow_author_feed":{"id":"follow-1","fans":{"user_id":"9","user_name":"关注人"}},"enter_room_feed":{"id":"enter-1","user":{"user_id":"10","user_name":"新观众"}}}`
	s.handleCompanionLine(line, runtime)
	if len(runtime.events) != 4 {
		t.Fatalf("expected four native user events, got %+v", runtime.events)
	}
	want := []domain.Kind{domain.KindInteraction, domain.KindInteraction, domain.KindInteraction, domain.KindEnter}
	for index, event := range runtime.events {
		if event.Kind != want[index] {
			t.Fatalf("unexpected kind at %d: %+v", index, event)
		}
	}
	if runtime.events[3].User.Name != "新观众" || runtime.events[3].SourceID != "enter:normal" {
		t.Fatalf("unexpected enter event: %+v", runtime.events[3])
	}
}

func TestCompanionNativeFollowFeedUsesFans(t *testing.T) {
	s := testSource()
	runtime := &fakeRuntime{}
	line := `12-10 18:35:20.107 [I] [18612] [magic_effect] Parse LiveAryaBroadcastMessage msg:{"watching_count":"2","follow_author_feed":[{"id":"19e2e4a7-4ab6-480b-8eb5-79cc159175dc","fans":{"user_id":"2977936199","user_name":"TurboKre","user_gender":"U"},"time":"1796898919349","suffix_segment":[{"text_segment":{"text":" · 建议感谢，和他聊聊操作技巧"}}],"extra_data":{"hasAiTopic":"true"}}],"time":"1796898920608"}`
	s.handleCompanionLine(line, runtime)
	s.handleCompanionLine(line, runtime)
	if len(runtime.events) != 1 {
		t.Fatalf("expected one deduplicated follow, got %+v", runtime.events)
	}
	event := runtime.events[0]
	if event.Kind != domain.KindInteraction || event.SourceID != "follow" {
		t.Fatalf("unexpected follow event: %+v", event)
	}
	if event.User.ID != "2977936199" || event.User.Name != "TurboKre" {
		t.Fatalf("unexpected follow user: %+v", event.User)
	}
	if event.Metadata["message_id"] != "19e2e4a7-4ab6-480b-8eb5-79cc159175dc" {
		t.Fatalf("unexpected follow metadata: %+v", event.Metadata)
	}
}

func TestCompanionNativeFanClubJoin(t *testing.T) {
	s := testSource()
	runtime := &fakeRuntime{}
	line := `18:40:20.361 [I] [34544] [magic_effect] Parse msg:{"fans_group_join_feed":[{"id":"51f4524e-d35f-4353-b1b2-2bf44f1c9c7f","user":{"user_id":"2977936199","user_name":"TurboKre","user_gender":"U"},"device_hash":"qTWXig==","user_state":{"fans_group_intimacy_level":1,"live_fans_group_state":{"intimacy_level":1}},"time":"1796899220256","join_source":2}]}`
	s.handleCompanionLine(line, runtime)
	s.handleCompanionLine(line, runtime)
	if len(runtime.events) != 1 {
		t.Fatalf("expected one deduplicated fan club join, got %+v", runtime.events)
	}
	event := runtime.events[0]
	if event.Kind != domain.KindMembership || event.SourceID != "fans_club" || event.Action != "加入粉丝团" {
		t.Fatalf("unexpected fan club event: %+v", event)
	}
	if event.User.ID != "2977936199" || event.User.Name != "TurboKre" {
		t.Fatalf("unexpected fan club user: %+v", event.User)
	}
	if event.Metadata["join_source"] != 2 || event.Metadata["intimacy_level"] != 1 {
		t.Fatalf("unexpected fan club metadata: %+v", event.Metadata)
	}
}

func TestCompanionNativeFanClubEnter(t *testing.T) {
	s := testSource()
	runtime := &fakeRuntime{}
	normal := `18:39:25.401 [I] [1] [magic_effect] Parse LiveAryaBroadcastMessage msg:{"enter_room_feed":[{"id":"enter-2977936199-a","user":{"user_id":"2977936199","user_name":"TurboKre"},"time":"1796899164300","sender_state":{"wealth_grade":1,"user_crowd_tag":[3,2,7,103,101,102]}}]}`
	fan := `18:40:38.394 [I] [1] [magic_effect] Parse LiveAryaBroadcastMessage msg:{"enter_room_feed":[{"id":"enter-2977936199-b","user":{"user_id":"2977936199","user_name":"TurboKre"},"time":"1796899237018","sender_state":{"fans_group_intimacy_level":1,"live_fans_group_state":{"intimacy_level":1},"wealth_grade":1,"user_state_segment":[{"segment_name":"wealthGrade"},{"segment_name":"fansGroup"}],"user_crowd_tag":[3,2,7,6,103,101,102]}}]}`
	s.handleCompanionLine(normal, runtime)
	s.handleCompanionLine(fan, runtime)
	if len(runtime.events) != 2 {
		t.Fatalf("expected two enter events, got %+v", runtime.events)
	}
	if runtime.events[0].SourceID != "enter:normal" || runtime.events[0].Role != "" {
		t.Fatalf("unexpected normal enter: %+v", runtime.events[0])
	}
	fanEvent := runtime.events[1]
	if fanEvent.Kind != domain.KindEnter || fanEvent.SourceID != "enter:fans" || fanEvent.Role != "粉丝团" {
		t.Fatalf("unexpected fan enter: %+v", fanEvent)
	}
	if fanEvent.Metadata["intimacy_level"] != 1 {
		t.Fatalf("unexpected fan enter metadata: %+v", fanEvent.Metadata)
	}
}

func TestCompanionGiftComboDelta(t *testing.T) {
	s := testSource()
	runtime := &fakeRuntime{}
	first := `[20261205/20:00:00:0000][I][/main-window][1][InteractiveGiftsModule] onGift GeneralGift {"id":"gift-1","mergeKey":"combo-1","comboCount":3,"user":{"userId":7,"userName":"送礼人"},"giftInfo":{"id":7,"name":"穿云箭"}}`
	second := `[20261205/20:00:01:0000][I][/main-window][1][InteractiveGiftsModule] onGift GeneralGift {"id":"gift-2","mergeKey":"combo-1","comboCount":5,"user":{"userId":7,"userName":"送礼人"},"giftInfo":{"id":7,"name":"穿云箭"}}`
	s.handleCompanionLine(first, runtime)
	s.handleCompanionLine(second, runtime)
	s.handleCompanionLine(second, runtime)
	if len(runtime.events) != 2 {
		t.Fatalf("expected two gift deltas, got %+v", runtime.events)
	}
	if runtime.events[0].Count != 3 || runtime.events[1].Count != 2 {
		t.Fatalf("unexpected gift counts: %+v", runtime.events)
	}
	if runtime.events[0].Item != "穿云箭" || runtime.events[0].Amount != 6 {
		t.Fatalf("unexpected gift event: %+v", runtime.events[0])
	}
	if runtime.events[0].SourceID != "7" {
		t.Fatalf("unexpected gift source id: %s", runtime.events[0].SourceID)
	}
}

func TestCompanionBehaviorGiftPairing(t *testing.T) {
	s := testSource()
	runtime := &fakeRuntime{}
	assistant := `[20261205/20:00:00:0000][I][/main-window][1][InteractiveAssistantMessageHostModule] start shifting messages from waiting list to visible list {"behaviorId":"GIFT_1","behaviorParams":{"visitorId":7,"giftId":7,"giftCount":1},"message":{"segment":[{"textSegment":{"text":"送礼人"}},{"textSegment":{"text":"送出穿云箭 ×1"}}]}}`
	general := `[20261205/20:00:00:1000][I][/main-window][1][InteractiveGiftsModule] onGift GeneralGift {"mergeKey":"combo-1","comboCount":3,"user":{"userId":7,"userName":"送礼人"},"giftInfo":{"id":7,"name":"穿云箭"}}`
	s.handleCompanionLine(assistant, runtime)
	s.handleCompanionLine(general, runtime)
	if len(runtime.events) != 2 {
		t.Fatalf("expected paired assistant and general gifts, got %+v", runtime.events)
	}
	total := 0
	for _, event := range runtime.events {
		total += event.Count
	}
	if total != 3 {
		t.Fatalf("expected three gifts after pairing, got %+v", runtime.events)
	}
	if runtime.events[0].Item != "穿云箭" {
		t.Fatalf("unexpected assistant gift name: %+v", runtime.events[0])
	}
}

func TestCompanionObjectUserIDAndEmptyName(t *testing.T) {
	s := testSource()
	runtime := &fakeRuntime{}
	line := `[20261205/20:00:00:0000][I][/main-window][1][InteractiveMessageModule] handleCommentMsg {"commentId":"c-object","content":"你好","user":{"userId":{"low":12,"high":1}}}`
	s.handleCompanionLine(line, runtime)
	if len(runtime.events) != 1 {
		t.Fatalf("expected one comment, got %+v", runtime.events)
	}
	if runtime.events[0].User.ID != "4294967308" {
		t.Fatalf("unexpected object user id: %+v", runtime.events[0].User)
	}
}

func TestCompanionBehaviorEnter(t *testing.T) {
	s := testSource()
	runtime := &fakeRuntime{}
	line := `[20261205/20:00:00:0000][I][/main-window][1][InteractiveAssistantMessageHostModule] start shifting messages from waiting list to visible list {"behaviorId":"ENTER_ROOM_1","behaviorType":28,"behaviorParams":{"visitorId":42},"message":{"segment":[{"textSegment":{"text":"新观众"}}]}}`
	s.handleCompanionLine(line, runtime)
	if len(runtime.events) != 1 {
		t.Fatalf("expected one enter event, got %+v", runtime.events)
	}
	event := runtime.events[0]
	if event.Kind != domain.KindEnter || event.SourceID != "enter:normal" || event.User.Name != "新观众" {
		t.Fatalf("unexpected enter event: %+v", event)
	}
}

func TestCompanionLogTailPrefersNativeLog(t *testing.T) {
	dir := t.TempDir()
	frontend := filepath.Join(dir, "electron-frontend-2026-12-05.log")
	native := filepath.Join(dir, "2026-12-06 16-19-56.txt")
	if err := os.WriteFile(frontend, []byte("frontend\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(native, []byte("native\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	path, err := latestCompanionLog(dir)
	if err != nil {
		t.Fatal(err)
	}
	if path != native {
		t.Fatalf("expected native log %s, got %s", native, path)
	}
}

func TestCompanionLogTailSkipsHistory(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "electron-frontend-2026-12-05.log")
	if err := os.WriteFile(path, []byte("old line\npartial"), 0o600); err != nil {
		t.Fatal(err)
	}
	tail, err := newCompanionLogTail(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer tail.Close()
	if err := os.WriteFile(path, []byte("old line\npartial complete\nnew line\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	lines, err := tail.Read()
	if err != nil {
		t.Fatal(err)
	}
	// The fragment that existed at attach time is discarded; complete lines
	// written afterwards are delivered.
	if len(lines) != 1 || lines[0] != "new line" {
		t.Fatalf("unexpected tail lines: %#v", lines)
	}
}

func TestCompanionVersionCompare(t *testing.T) {
	if compareCompanionVersion("5.174.0.4155", "5.173.1.4146") <= 0 {
		t.Fatal("newer version should compare greater")
	}
	if compareCompanionVersion("5.173.1.4146", "5.174.0.4155") >= 0 {
		t.Fatal("older version should compare less")
	}
}

func TestCompanionGiftList(t *testing.T) {
	appData := t.TempDir()
	t.Setenv("APPDATA", appData)
	dir := filepath.Join(appData, "KwaiLive", "gift")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	payload := `{"result":1,"gifts":[{"id":7,"name":"玫瑰","unitPrice":20,"picUrl":[{"url":"http://example.com/rose.jpg"}]}]}`
	if err := os.WriteFile(filepath.Join(dir, "gift_list.json"), []byte(payload), 0o600); err != nil {
		t.Fatal(err)
	}
	items, err := companionGiftItems()
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].Name != "玫瑰" || items[0].Price != 2 || items[0].SourceID != "7" {
		t.Fatalf("unexpected gift catalog: %+v", items)
	}
	if items[0].IconURL != "https://example.com/rose.jpg" {
		t.Fatalf("unexpected gift icon: %s", items[0].IconURL)
	}
}

func TestFindNewestCompanionExecutable(t *testing.T) {
	root := t.TempDir()
	for _, version := range []string{"5.173.1.4146", "5.174.0.4155", "5.174.0.4155_deleted"} {
		dir := filepath.Join(root, "bin", version)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, companionExecutableName), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	path, ok := findCompanionInRoot(root)
	if !ok {
		t.Fatal("expected an installed companion")
	}
	want := filepath.Join(root, "bin", "5.174.0.4155", companionExecutableName)
	if path != want {
		t.Fatalf("expected %s, got %s", want, path)
	}
}

func TestCompanionAuthorFrame(t *testing.T) {
	user := concat(fieldString(1, "u1"), fieldString(2, "注入观众"))
	comment := concat(fieldString(1, "c1"), fieldBytes(2, user), fieldString(4, "注入弹幕"))
	gift := concat(
		fieldString(1, "g1"),
		fieldBytes(2, user),
		fieldString(4, "7"),
		fieldString(6, "combo-1"),
		protowire.AppendTag(nil, 7, protowire.VarintType),
		protowire.AppendVarint(nil, 3),
		protowire.AppendTag(nil, 8, protowire.VarintType),
		protowire.AppendVarint(nil, 3),
	)
	feed := concat(fieldBytes(1, comment), fieldBytes(4, gift))
	frame := concat(
		protowire.AppendTag(nil, 1, protowire.VarintType),
		protowire.AppendVarint(nil, 310),
		fieldBytes(3, feed),
	)
	s := testSource()
	runtime := &fakeRuntime{}
	if err := s.handleCompanionAuthorFrame(frame, runtime); err != nil {
		t.Fatal(err)
	}
	if len(runtime.events) != 2 {
		t.Fatalf("expected comment and gift, got %+v", runtime.events)
	}
	if runtime.events[0].Content != "注入弹幕" || runtime.events[0].User.Name != "注入观众" {
		t.Fatalf("unexpected injected comment: %+v", runtime.events[0])
	}
	if runtime.events[1].Count != 3 || runtime.events[1].Item != "穿云箭" || runtime.events[1].Amount != 6 {
		t.Fatalf("unexpected injected gift: %+v", runtime.events[1])
	}
}

func TestMergeGiftItems(t *testing.T) {
	cached := []domain.GiftItem{{Platform: domain.PlatformKuaishou, SourceID: "1", Name: "旧名字", Price: 1, Currency: "CNY"}}
	local := []domain.GiftItem{
		{Platform: domain.PlatformKuaishou, SourceID: "1", Name: "本地名字", Price: 2, Currency: "CNY", IconURL: "https://local"},
		{Platform: domain.PlatformKuaishou, SourceID: "2", Name: "本地礼物", Price: 3, Currency: "CNY"},
	}
	online := []domain.GiftItem{{Platform: domain.PlatformKuaishou, SourceID: "1", Name: "在线名字", Price: 4, Currency: "CNY"}}
	merged := mergeGiftItems(cached, local, online)
	if len(merged) != 2 {
		t.Fatalf("expected two merged gifts, got %+v", merged)
	}
	if merged[0].Name != "在线名字" || merged[0].Price != 4 || merged[0].IconURL != "https://local" {
		t.Fatalf("unexpected merged first gift: %+v", merged[0])
	}
	if merged[1].SourceID != "2" || merged[1].Name != "本地礼物" {
		t.Fatalf("unexpected merged second gift: %+v", merged[1])
	}
}
