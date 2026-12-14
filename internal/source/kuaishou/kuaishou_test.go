package kuaishou

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"google.golang.org/protobuf/encoding/protowire"

	"github.com/ohmykreee/live-rechat/internal/domain"
	"github.com/ohmykreee/live-rechat/internal/source"
)

type fakeRuntime struct {
	events     []domain.Event
	connected  string
	warnings   []string
	gifts      []domain.GiftItem
	needsCalls int
}

func (f *fakeRuntime) Emit(event domain.Event) { f.events = append(f.events, event) }
func (f *fakeRuntime) Connected(detail string) { f.connected = detail }
func (f *fakeRuntime) Warn(detail string)      { f.warnings = append(f.warnings, detail) }
func (f *fakeRuntime) CachedGiftCatalog(string) []domain.GiftItem {
	return f.gifts
}
func (f *fakeRuntime) NeedsGiftCatalog(string) bool {
	f.needsCalls++
	return false
}
func (f *fakeRuntime) SaveGiftCatalog(_ string, items []domain.GiftItem) error {
	f.gifts = items
	return nil
}

var _ source.Runtime = (*fakeRuntime)(nil)

func fieldString(number protowire.Number, value string) []byte {
	out := protowire.AppendTag(nil, number, protowire.BytesType)
	return protowire.AppendString(out, value)
}

func fieldBytes(number protowire.Number, value []byte) []byte {
	out := protowire.AppendTag(nil, number, protowire.BytesType)
	return protowire.AppendBytes(out, value)
}

func concat(parts ...[]byte) []byte {
	return bytes.Join(parts, nil)
}

func testSource() *Source {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	s := New(Config{}, logger)
	s.gifts.items = map[uint64]giftInfo{
		7: {ID: 7, Name: "穿云箭", UnitPrice: 20},
	}
	return s
}

func TestSocketMessageAndFeed(t *testing.T) {
	user := concat(fieldString(1, "u100"), fieldString(2, "测试观众"), fieldString(3, "https://example.com/a.png"))
	comment := concat(
		fieldString(1, "c1"),
		fieldBytes(2, user),
		fieldString(3, "主播晚上好"),
		fieldString(6, "#FFFFFF"),
	)
	gift := concat(
		fieldString(1, "g1"),
		fieldBytes(2, user),
		protowire.AppendTag(nil, 4, protowire.VarintType),
		protowire.AppendVarint(nil, 7),
		protowire.AppendTag(nil, 8, protowire.VarintType),
		protowire.AppendVarint(nil, 5),
	)
	feed := concat(
		fieldString(1, "88"),
		fieldString(2, "120"),
		fieldBytes(5, comment),
		fieldString(6, ""),
		fieldBytes(9, gift),
	)
	socket := concat(
		protowire.AppendTag(nil, 1, protowire.VarintType),
		protowire.AppendVarint(nil, 310),
		protowire.AppendTag(nil, 2, protowire.VarintType),
		protowire.AppendVarint(nil, 1),
		fieldBytes(3, feed),
	)
	message, err := decodeSocketMessage(socket)
	if err != nil {
		t.Fatal(err)
	}
	if message.payloadType != 310 || message.compression != 1 {
		t.Fatalf("unexpected socket message: %+v", message)
	}
	decoded, err := decodeFeedPush(message.payload)
	if err != nil {
		t.Fatal(err)
	}
	if len(decoded.Comments) != 1 || decoded.Comments[0].Content != "主播晚上好" {
		t.Fatalf("unexpected comments: %+v", decoded.Comments)
	}
	if len(decoded.Gifts) != 1 || decoded.Gifts[0].GiftID != 7 || decoded.Gifts[0].ComboCount != 5 {
		t.Fatalf("unexpected gifts: %+v", decoded.Gifts)
	}

	s := testSource()
	runtime := &fakeRuntime{}
	s.emitFeed(runtime, decoded)
	if len(runtime.events) != 3 {
		t.Fatalf("expected stats, chat and gift events, got %d: %+v", len(runtime.events), runtime.events)
	}
	if runtime.events[0].Room == nil || runtime.events[0].Room.Text == "" || runtime.events[0].Room.Metric != domain.RoomMetricWatching {
		t.Fatalf("unexpected room stats: %+v", runtime.events[0])
	}
	if runtime.events[1].Kind != domain.KindMessage || runtime.events[1].Content != "主播晚上好" {
		t.Fatalf("unexpected chat event: %+v", runtime.events[1])
	}
	giftEvent := runtime.events[2]
	if giftEvent.Kind != domain.KindGift || giftEvent.Count != 5 || giftEvent.Item != "穿云箭" {
		t.Fatalf("unexpected gift event: %+v", giftEvent)
	}
	if giftEvent.Amount != 10 {
		t.Fatalf("expected 10 CNY, got %v", giftEvent.Amount)
	}
}

func TestDecodeGzipAndAESPlaceholder(t *testing.T) {
	inner := []byte("hello kuaishou")
	var compressed bytes.Buffer
	writer := gzip.NewWriter(&compressed)
	_, _ = writer.Write(inner)
	_ = writer.Close()
	got, err := decompressPayload(2, compressed.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, inner) {
		t.Fatalf("unexpected gzip result %q", got)
	}
	if _, err := decompressPayload(99, inner); err == nil {
		t.Fatal("expected unsupported compression error")
	}
}

func TestBuildEnterRoom(t *testing.T) {
	packet := buildEnterRoom("token-1", "stream-1", "page-1")
	var payloadType uint64
	var payload []byte
	if err := walkFields(packet, func(number protowire.Number, typ protowire.Type, varint uint64, raw []byte) error {
		if number == 1 {
			payloadType = varint
		}
		if number == 3 {
			payload = append([]byte(nil), raw...)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if payloadType != 200 {
		t.Fatalf("expected CS_ENTER_ROOM, got %d", payloadType)
	}
	values := map[protowire.Number]string{}
	_ = walkFields(payload, func(number protowire.Number, typ protowire.Type, _ uint64, raw []byte) error {
		values[number] = string(raw)
		return nil
	})
	if values[1] != "token-1" || values[2] != "stream-1" || values[7] != "page-1" {
		t.Fatalf("unexpected enter payload values: %+v", values)
	}
}

func TestWatchingListAndPresenceSnapshot(t *testing.T) {
	user := concat(fieldString(1, "u1"), fieldString(2, "在场观众"))
	watched := concat(fieldBytes(1, user), protowire.AppendTag(nil, 2, protowire.VarintType), protowire.AppendVarint(nil, 0))
	list := concat(fieldBytes(1, watched), fieldString(2, "500"))
	decoded := decodeWatchingList(list)
	if len(decoded.Users) != 1 || decoded.Users[0].User.UserName != "在场观众" {
		t.Fatalf("unexpected watching list %+v", decoded)
	}
	s := testSource()
	runtime := &fakeRuntime{}
	s.emitWatching(runtime, decoded)
	if len(runtime.events) != 2 || runtime.events[0].Room == nil || runtime.events[1].Kind != domain.KindEnter {
		t.Fatalf("expected room stats and enter event, got %+v", runtime.events)
	}
	if runtime.events[0].Room.Text != "500" {
		t.Fatalf("unexpected watching count: %+v", runtime.events[0].Room)
	}
	if snapshot, _ := runtime.events[1].Metadata["presence_snapshot"].(bool); !snapshot {
		t.Fatal("watching list event should be marked as a presence snapshot")
	}
}

func TestRelayMessages(t *testing.T) {
	s := testSource()
	runtime := &fakeRuntime{}
	s.handleRelayPayload([]byte(`{"Type":3,"Data":{"User":{"Id":1,"NickName":"聊天人"},"Content":"你好"}}`), runtime)
	s.handleRelayPayload([]byte(`{"Type":2,"Data":{"User":{"Id":2,"NickName":"关注人"}}}`), runtime)
	s.handleRelayPayload([]byte(`{"Type":1,"Data":{"User":{"Id":3,"NickName":"进入人"}}}`), runtime)
	s.handleRelayPayload([]byte(`{"Type":5,"Data":{"GiftId":99,"GiftName":"大啤酒","ComboCount":3,"DiamondCount":10,"User":{"Id":4,"NickName":"送礼人"}}}`), runtime)
	if len(runtime.events) != 4 {
		t.Fatalf("expected 4 relay events, got %d: %+v", len(runtime.events), runtime.events)
	}
	if runtime.events[0].Kind != domain.KindMessage || runtime.events[0].Content != "你好" {
		t.Fatalf("unexpected relay chat: %+v", runtime.events[0])
	}
	if runtime.events[1].SourceID != "follow" || runtime.events[1].Kind != domain.KindInteraction {
		t.Fatalf("unexpected relay follow: %+v", runtime.events[1])
	}
	if runtime.events[2].Kind != domain.KindEnter {
		t.Fatalf("unexpected relay enter: %+v", runtime.events[2])
	}
	if runtime.events[3].Kind != domain.KindGift || runtime.events[3].Count != 3 || runtime.events[3].SourceID != "99" {
		t.Fatalf("unexpected relay gift: %+v", runtime.events[3])
	}
}

func TestRelaySourceConnectsAndEmits(t *testing.T) {
	upgrader := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
	messages := []string{
		`{"Type":3,"Data":{"User":{"Id":1,"NickName":"聊天人"},"Content":"来自转发"}}`,
		`{"Type":5,"Data":{"GiftId":1,"GiftName":"礼物","ComboCount":1,"User":{"Id":2,"NickName":"送礼人"}}}`,
	}
	connected := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()
		close(connected)
		for _, message := range messages {
			if err := conn.WriteMessage(websocket.TextMessage, []byte(message)); err != nil {
				return
			}
		}
		time.Sleep(300 * time.Millisecond)
	}))
	defer server.Close()

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	src := New(Config{Method: "relay", RelayURL: "ws" + strings.TrimPrefix(server.URL, "http")}, logger)
	runtime := &fakeRuntime{}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- src.Run(ctx, runtime) }()
	select {
	case <-connected:
	case <-time.After(2 * time.Second):
		cancel()
		t.Fatal("relay source did not connect")
	}
	time.Sleep(300 * time.Millisecond)
	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("relay source did not stop")
	}
	if len(runtime.events) != 2 {
		t.Fatalf("expected 2 relay events, got %d: %+v", len(runtime.events), runtime.events)
	}
	if runtime.events[0].Content != "来自转发" || runtime.events[1].Kind != domain.KindGift {
		t.Fatalf("unexpected relay events: %+v", runtime.events)
	}
}

func TestRequestHeadersIncludeWebweaponKww(t *testing.T) {
	s := New(Config{Cookie: "did=web_test; kwfv1=fingerprint; userId=1"}, nil)
	header := s.requestHeaders("https://live.kuaishou.com/u/test")
	if got := header.Get("kww"); got != "fingerprint" {
		t.Fatalf("expected kww fingerprint, got %q", got)
	}
}

func TestSanitizeJSONUndefined(t *testing.T) {
	input := `{"authToken":undefined,"text":"undefined","voidValue":void 0,"ok":1}`
	var decoded map[string]any
	if err := json.Unmarshal([]byte(sanitizeJSONUndefined(input)), &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded["authToken"] != nil || decoded["voidValue"] != nil {
		t.Fatalf("undefined should become null: %+v", decoded)
	}
	if decoded["text"] != "undefined" {
		t.Fatalf("string content should not change: %+v", decoded)
	}
}

func TestMergeRoomInfoFromPlayList(t *testing.T) {
	state := map[string]any{
		"liveroom": map[string]any{
			"playList": []any{
				map[string]any{
					"liveStream": map[string]any{"id": "stream-1"},
					"author":     map[string]any{"name": "主播", "watchingCount": "12"},
					"websocketInfo": map[string]any{
						"token":              "token-1",
						"webSocketAddresses": []any{"wss://example.test/ws"},
					},
				},
			},
		},
	}
	info := roomInfo{}
	mergeRoomInfo(&info, state)
	if info.LiveStreamID != "stream-1" || info.Token != "token-1" || len(info.WebSocketURLs) != 1 {
		t.Fatalf("unexpected room info: %+v", info)
	}
	if info.DisplayName != "主播" || info.WatchingCount != "12" {
		t.Fatalf("unexpected author info: %+v", info)
	}
}

func TestMobileEIDPattern(t *testing.T) {
	cases := map[string]string{
		"https://livev.m.chenzhongtech.com/fw/live/nvshen721?cc=share": "nvshen721",
		"https://livev.m.chenzhongtech.com/fw/photo/abc_123?x=1":       "abc_123",
		"https://live.kuaishou.com/u/nvshen721":                        "",
	}
	for input, want := range cases {
		match := mobileEIDPattern.FindStringSubmatch(input)
		got := ""
		if len(match) > 1 {
			got = match[1]
		}
		if got != want {
			t.Fatalf("%s: got %q want %q", input, got, want)
		}
	}
}

func TestFetchMobileByUser(t *testing.T) {
	original := mobileByUserEndpoint
	t.Cleanup(func() { mobileByUserEndpoint = original })

	var compressed bytes.Buffer
	writer := gzip.NewWriter(&compressed)
	_, _ = writer.Write([]byte(`{"result":1,"token":"mobile-token","liveStream":{"liveStreamId":"stream-mobile"},"webSocketAddresses":["wss://example.test/group5"]}`))
	_ = writer.Close()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Fatalf("unexpected method %s", r.Method)
		}
		w.Header().Set("Content-Encoding", "gzip")
		_, _ = w.Write(compressed.Bytes())
	}))
	defer server.Close()
	mobileByUserEndpoint = server.URL

	s := testSource()
	result, err := s.fetchMobileByUser(context.Background(), server.Client(), "eid", "https://live.kuaishou.com/u/eid")
	if err != nil {
		t.Fatal(err)
	}
	if result.Token != "mobile-token" || result.LiveStream.LiveStreamID != "stream-mobile" || len(result.WebSocketAddresses) != 1 {
		t.Fatalf("unexpected mobile response: %+v", result)
	}
}

func TestFetchMobileRoomInfoFallback(t *testing.T) {
	originalPage := mobilePageBase
	originalByUser := mobileByUserEndpoint
	t.Cleanup(func() {
		mobilePageBase = originalPage
		mobileByUserEndpoint = originalByUser
	})

	var byUser bytes.Buffer
	writer := gzip.NewWriter(&byUser)
	_, _ = writer.Write([]byte(`{"result":1,"token":"mobile-token","liveStream":{"liveStreamId":"stream-mobile"},"webSocketAddresses":["wss://example.test/group5"],"author":{"name":"移动端主播"}}`))
	_ = writer.Close()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/u/principal" {
			http.Redirect(w, r, "/fw/live/eid-mobile?from=share", http.StatusFound)
			return
		}
		if r.URL.Path == "/byUser" {
			w.Header().Set("Content-Encoding", "gzip")
			_, _ = w.Write(byUser.Bytes())
			return
		}
		http.NotFound(w, r)
	}))
	defer server.Close()
	mobilePageBase = server.URL + "/u/"
	mobileByUserEndpoint = server.URL + "/byUser"

	s := testSource()
	info, err := s.fetchMobileRoomInfo(context.Background(), server.Client(), "principal", server.URL+"/u/principal")
	if err != nil {
		t.Fatal(err)
	}
	if info.LiveStreamID != "stream-mobile" || info.Token != "mobile-token" || !info.Mobile {
		t.Fatalf("unexpected mobile room info: %+v", info)
	}
	if info.DisplayName != "移动端主播" {
		t.Fatalf("unexpected display name: %q", info.DisplayName)
	}
}

func TestFetchMobileByUserRiskControl(t *testing.T) {
	original := mobileByUserEndpoint
	t.Cleanup(func() { mobileByUserEndpoint = original })
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"result":2,"error_msg":"操作太快了，请稍微休息一下"}`))
	}))
	defer server.Close()
	mobileByUserEndpoint = server.URL
	s := testSource()
	_, err := s.fetchMobileByUser(context.Background(), server.Client(), "eid", "")
	if !errors.Is(err, errKuaishouRiskControl) {
		t.Fatalf("expected risk-control error, got %v", err)
	}
}
