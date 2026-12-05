package kuaishou

import (
	"os"
	"path/filepath"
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
	if runtime.events[0].SourceID != "gift:7" {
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
	if len(items) != 1 || items[0].Name != "玫瑰" || items[0].Price != 2 || items[0].SourceID != "gift:7" {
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
	cached := []domain.GiftItem{{Platform: domain.PlatformKuaishou, SourceID: "gift:1", Name: "旧名字", Price: 1, Currency: "CNY"}}
	local := []domain.GiftItem{
		{Platform: domain.PlatformKuaishou, SourceID: "gift:1", Name: "本地名字", Price: 2, Currency: "CNY", IconURL: "https://local"},
		{Platform: domain.PlatformKuaishou, SourceID: "gift:2", Name: "本地礼物", Price: 3, Currency: "CNY"},
	}
	online := []domain.GiftItem{{Platform: domain.PlatformKuaishou, SourceID: "gift:1", Name: "在线名字", Price: 4, Currency: "CNY"}}
	merged := mergeGiftItems(cached, local, online)
	if len(merged) != 2 {
		t.Fatalf("expected two merged gifts, got %+v", merged)
	}
	if merged[0].Name != "在线名字" || merged[0].Price != 4 || merged[0].IconURL != "https://local" {
		t.Fatalf("unexpected merged first gift: %+v", merged[0])
	}
	if merged[1].SourceID != "gift:2" || merged[1].Name != "本地礼物" {
		t.Fatalf("unexpected merged second gift: %+v", merged[1])
	}
}
