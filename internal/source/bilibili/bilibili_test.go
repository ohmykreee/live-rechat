package bilibili

import (
	"bytes"
	"compress/zlib"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/andybalholm/brotli"
	"google.golang.org/protobuf/encoding/protowire"

	"github.com/ohmykreee/live-rechat/internal/domain"
)

func TestParseDanmaku(t *testing.T) {
	raw := []byte(`{
		"cmd": "DANMU_MSG",
		"info": [
			[0, 1, 25, 0, 0, 0, 0, 0, 0],
			"晚上好",
			[1001, "测试用户", 0, 0, 0, 1, ""],
			[12, "小电视", "主播", 1, 0, 0, 0, ""],
			[5, 0, 0],
			"",
			"",
			3,
			null,
			{"ct": "abc", "ts": 1700000000}
		]
	}`)
	p := newParser("web")
	p.now = func() time.Time { return time.Unix(1700000000, 0) }
	events := p.parseRaw(raw)
	if len(events) != 1 {
		t.Fatalf("expected 1 event, got %d", len(events))
	}
	event := events[0]
	if event.Kind != domain.KindMessage || event.Content != "晚上好" {
		t.Fatalf("unexpected event: %+v", event)
	}
	if event.User.ID != "1001" || event.User.Name != "测试用户" {
		t.Fatalf("unexpected user: %+v", event.User)
	}
	if event.User.RoleLabel != "舰长 · 小电视 12" {
		t.Fatalf("unexpected role label %q", event.User.RoleLabel)
	}
	if event.User.Level != 5 {
		t.Fatalf("unexpected user level %d", event.User.Level)
	}
}

func TestParseGiftAndGuard(t *testing.T) {
	p := newParser("web")
	giftJSON := []byte(`{
		"cmd":"SEND_GIFT",
		"data":{
			"giftId": 42, "giftName":"辣条", "num":2, "total_coin":2000,
			"coin_type":"gold", "uid":7, "uname":"送礼人", "face":"https://example.com/a.png",
			"guard_level":3, "medal_info":{"medal_name":"粉丝牌","medal_level":9},
			"combo_id":"c1", "timestamp":1700000001
		}
	}`)
	events := p.parseRaw(giftJSON)
	if len(events) != 1 {
		t.Fatalf("expected gift, got %d", len(events))
	}
	gift := events[0]
	if gift.Kind != domain.KindGift || gift.SourceID != "gift:42" || gift.Item != "辣条" || gift.Count != 2 {
		t.Fatalf("unexpected gift: %+v", gift)
	}
	if gift.Amount != 2 {
		t.Fatalf("expected 2 CNY, got %v", gift.Amount)
	}
	if gift.User.RoleLabel != "舰长 · 粉丝牌 9" {
		t.Fatalf("unexpected role %q", gift.User.RoleLabel)
	}

	guardJSON := []byte(`{"cmd":"GUARD_BUY","data":{"uid":8,"username":"舰长买家","guard_level":3,"num":1,"price":198000,"gift_name":"舰长"}}`)
	guards := p.parseRaw(guardJSON)
	if len(guards) != 1 {
		t.Fatalf("expected guard event")
	}
	guard := guards[0]
	if guard.Kind != domain.KindMembership || guard.SourceID != "guard:3" || guard.Role != "舰长" {
		t.Fatalf("unexpected guard: %+v", guard)
	}
	if guard.Amount != 198 {
		t.Fatalf("unexpected guard amount %v", guard.Amount)
	}
}

func TestParseInteractionsAndSuperChat(t *testing.T) {
	p := newParser("web")
	enterJSON := []byte(`{"cmd":"INTERACT_WORD","data":{"uid":9,"uname":"进场人","msg_type":1,"guard_level":2,"fans_medal":{"medal_level":4,"medal_name":"牌"}}}`)
	events := p.parseRaw(enterJSON)
	if len(events) != 1 || events[0].Kind != domain.KindEnter || events[0].SourceID != "enter:guard:2" {
		t.Fatalf("unexpected enter: %+v", events)
	}
	followJSON := []byte(`{"cmd":"INTERACT_WORD","data":{"uid":10,"uname":"关注人","msg_type":2}}`)
	follows := p.parseRaw(followJSON)
	if len(follows) != 1 || follows[0].Kind != domain.KindInteraction || follows[0].SourceID != "follow" {
		t.Fatalf("unexpected follow: %+v", follows)
	}
	scJSON := []byte(`{"cmd":"SUPER_CHAT_MESSAGE","data":{"uid":11,"message":"加油","price":30,"time":60,"id":"sc1","user_info":{"uname":"醒目留言人","face":"https://example.com/sc.png"}}}`)
	superChats := p.parseRaw(scJSON)
	if len(superChats) != 1 || superChats[0].Kind != domain.KindPaidTop || superChats[0].Amount != 30 {
		t.Fatalf("unexpected super chat: %+v", superChats)
	}
}

func TestParseUnknownAndPrefixDanmaku(t *testing.T) {
	p := newParser("web")
	if events := p.parseRaw([]byte(`{"cmd":"NOT_A_COMMAND"}`)); len(events) != 0 {
		t.Fatalf("expected no events, got %d", len(events))
	}
	events := p.parseRaw([]byte(`{"cmd":"DANMU_MSG:4:0:2:2:2:0","info":[[], "prefix", [1,"A",0,0,0,1,""]]}`))
	if len(events) != 1 || events[0].Content != "prefix" {
		t.Fatalf("unexpected prefixed command result: %+v", events)
	}
}

func TestDecodeCompressedFrames(t *testing.T) {
	inner := encodePacket(0, opCommand, []byte(`{"cmd":"X"}`))
	for _, version := range []uint16{2, 3} {
		var body bytes.Buffer
		if version == 2 {
			writer := zlib.NewWriter(&body)
			if _, err := writer.Write(inner); err != nil {
				t.Fatal(err)
			}
			if err := writer.Close(); err != nil {
				t.Fatal(err)
			}
		} else {
			writer := brotli.NewWriter(&body)
			if _, err := writer.Write(inner); err != nil {
				t.Fatal(err)
			}
			if err := writer.Close(); err != nil {
				t.Fatal(err)
			}
		}
		frame := make([]byte, headerLen+body.Len())
		binary.BigEndian.PutUint32(frame[0:4], uint32(len(frame)))
		binary.BigEndian.PutUint16(frame[4:6], headerLen)
		binary.BigEndian.PutUint16(frame[6:8], version)
		binary.BigEndian.PutUint32(frame[8:12], opCommand)
		binary.BigEndian.PutUint32(frame[12:16], 1)
		copy(frame[16:], body.Bytes())
		packets, err := decodeFrame(frame)
		if err != nil {
			t.Fatalf("version %d: %v", version, err)
		}
		if len(packets) != 1 || packets[0].op != opCommand {
			t.Fatalf("version %d: unexpected packets %+v", version, packets)
		}
		if string(packets[0].body) != `{"cmd":"X"}` {
			t.Fatalf("version %d: unexpected body %q", version, packets[0].body)
		}
	}
}

func TestWIBSigning(t *testing.T) {
	keys := wbiKeys{ImgKey: "7cd084941338484aae1ad9425b84077c", SubKey: "4932caff0ff746eab6f01bf08b70ac45"}
	url := signedDanmuInfoURL(123, keys)
	if !bytes.Contains([]byte(url), []byte("w_rid=")) || !bytes.Contains([]byte(url), []byte("wts=")) {
		t.Fatalf("signed URL missing signature: %s", url)
	}
	if !bytes.Contains([]byte(url), []byte("id=123")) || !bytes.Contains([]byte(url), []byte("type=0")) {
		t.Fatalf("signed URL missing parameters: %s", url)
	}
}

func TestWithCookie(t *testing.T) {
	got := withCookie("SESSDATA=abc; buvid3=old", map[string]string{"buvid3": "new", "buvid4": "v4"})
	if got != "SESSDATA=abc; buvid3=old; buvid4=v4" {
		t.Fatalf("unexpected cookie %q", got)
	}
}

func TestCookieUID(t *testing.T) {
	if got := cookieUID("SESSDATA=abc; DedeUserID=12345; buvid3=old"); got != 12345 {
		t.Fatalf("unexpected uid %d", got)
	}
	for _, cookie := range []string{"", "SESSDATA=abc", "DedeUserID=abc", "DedeUserID=0", "DedeUserID=-3"} {
		if got := cookieUID(cookie); got != 0 {
			t.Fatalf("cookie %q should not produce uid %d", cookie, got)
		}
	}
}

func TestAuthPayloadUsesCookieUID(t *testing.T) {
	var body map[string]any
	if err := json.Unmarshal(authPayload("SESSDATA=abc; DedeUserID=12345; buvid3=old", 42, "token", "buvid"), &body); err != nil {
		t.Fatal(err)
	}
	if body["uid"] != float64(12345) || body["roomid"] != float64(42) {
		t.Fatalf("unexpected auth payload: %#v", body)
	}
	if body["key"] != "token" || body["buvid"] != "buvid" || body["protover"] != float64(3) {
		t.Fatalf("auth payload lost connection fields: %#v", body)
	}

	anonymous := authPayload("buvid3=old", 42, "token", "buvid")
	if err := json.Unmarshal(anonymous, &body); err != nil {
		t.Fatal(err)
	}
	if body["uid"] != float64(0) {
		t.Fatalf("anonymous uid should be 0, got %#v", body["uid"])
	}
}

func TestParseInteractWordV2(t *testing.T) {
	var medal []byte
	medal = protowire.AppendTag(medal, 2, protowire.VarintType)
	medal = protowire.AppendVarint(medal, 7)
	medal = protowire.AppendTag(medal, 3, protowire.BytesType)
	medal = protowire.AppendString(medal, "粉丝牌")
	var payload []byte
	payload = protowire.AppendTag(payload, 1, protowire.VarintType)
	payload = protowire.AppendVarint(payload, 42)
	payload = protowire.AppendTag(payload, 2, protowire.BytesType)
	payload = protowire.AppendString(payload, "弹幕观众")
	payload = protowire.AppendTag(payload, 5, protowire.VarintType)
	payload = protowire.AppendVarint(payload, 1)
	payload = protowire.AppendTag(payload, 9, protowire.BytesType)
	payload = protowire.AppendBytes(payload, medal)

	raw, err := json.Marshal(map[string]any{
		"cmd":  "INTERACT_WORD_V2",
		"data": map[string]any{"pb": base64.StdEncoding.EncodeToString(payload)},
	})
	if err != nil {
		t.Fatal(err)
	}
	p := newParser("web")
	events := p.parseRaw(raw)
	if len(events) != 1 || events[0].Kind != domain.KindEnter {
		t.Fatalf("expected one enter event, got %+v", events)
	}
	event := events[0]
	if event.User.ID != "42" || event.User.Name != "弹幕观众" {
		t.Fatalf("unexpected user: %+v", event.User)
	}
	if event.SourceID != "enter:fan" || !strings.Contains(event.User.RoleLabel, "粉丝牌") {
		t.Fatalf("unexpected enter role: %s / %s", event.SourceID, event.User.RoleLabel)
	}
}

func TestParseOnlineStats(t *testing.T) {
	p := newParser("web")
	p.now = func() time.Time { return time.Unix(1700000000, 0) }
	events := p.parseRaw([]byte(`{"cmd":"ONLINE_RANK_COUNT","data":{"count":100,"count_text":"100","online_count":120,"online_count_text":"120"}}`))
	if len(events) != 1 || events[0].Room == nil {
		t.Fatalf("expected one room stats event, got %+v", events)
	}
	stats := events[0].Room
	if stats.Online != 120 || stats.Text != "120" || stats.Metric != domain.RoomMetricOnline {
		t.Fatalf("unexpected stats: %+v", stats)
	}
	if events[0].Kind != "" || events[0].User.Name != "" {
		t.Fatalf("room stats must not carry a message kind or user: %+v", events[0])
	}
}

func TestParseOpenPlatformDanmaku(t *testing.T) {
	p := newParser("official")
	p.now = func() time.Time { return time.Unix(1700000000, 0) }
	raw := []byte(`{
		"cmd": "LIVE_OPEN_PLATFORM_DM",
		"data": {
			"room_id": 13611497,
			"uid": 0,
			"open_id": "open-1",
			"union_id": "U_1",
			"uname": "官方弹幕用户",
			"msg": "晚上好",
			"msg_id": "m1",
			"fans_medal_level": 7,
			"fans_medal_name": "粉丝牌",
			"fans_medal_wearing_status": true,
			"guard_level": 3,
			"timestamp": 1700000001,
			"uface": "https://example.test/face.png",
			"dm_type": 0,
			"is_admin": 1
		}
	}`)
	events := p.parseRaw(raw)
	if len(events) != 1 {
		t.Fatalf("expected one event, got %d", len(events))
	}
	event := events[0]
	if event.Kind != domain.KindMessage || event.Content != "晚上好" || event.Source != "official" {
		t.Fatalf("unexpected event: %+v", event)
	}
	if event.User.ID != "open-1" || event.User.Name != "官方弹幕用户" {
		t.Fatalf("unexpected user: %+v", event.User)
	}
	if event.User.RoleLabel != "房管 · 舰长 · 粉丝牌 7" {
		t.Fatalf("unexpected role label %q", event.User.RoleLabel)
	}
	if event.Metadata["msg_id"] != "m1" {
		t.Fatalf("missing message id: %+v", event.Metadata)
	}
}

func TestParseOpenPlatformGiftAndGuard(t *testing.T) {
	p := newParser("official")
	giftRaw := []byte(`{
		"cmd": "LIVE_OPEN_PLATFORM_SEND_GIFT",
		"data": {
			"room_id": 1, "open_id": "open-2", "uname": "送礼人",
			"gift_id": 31036, "gift_name": "辣条", "gift_num": 2,
			"price": 100, "r_price": 100, "paid": true,
			"fans_medal_level": 9, "fans_medal_name": "粉丝牌", "guard_level": 3,
			"timestamp": 1700000002, "msg_id": "g1",
			"combo_info": {"combo_id": "c1"}
		}
	}`)
	events := p.parseRaw(giftRaw)
	if len(events) != 1 {
		t.Fatalf("expected gift, got %d", len(events))
	}
	gift := events[0]
	if gift.Kind != domain.KindGift || gift.SourceID != "gift:31036" || gift.Item != "辣条" || gift.Count != 2 {
		t.Fatalf("unexpected gift: %+v", gift)
	}
	if gift.Amount != 0.2 || gift.Currency != "CNY" {
		t.Fatalf("unexpected gift amount %v %s", gift.Amount, gift.Currency)
	}
	if gift.Metadata["combo_id"] != "c1" {
		t.Fatalf("missing combo id: %+v", gift.Metadata)
	}

	freeRaw := []byte(`{"cmd":"LIVE_OPEN_PLATFORM_SEND_GIFT","data":{"open_id":"open-3","uname":"白嫖党","gift_id":1,"gift_name":"小心心","gift_num":5,"price":100,"paid":false}}`)
	free := p.parseRaw(freeRaw)
	if len(free) != 1 || free[0].Amount != 0 {
		t.Fatalf("free gift should cost nothing: %+v", free)
	}

	guardRaw := []byte(`{
		"cmd": "LIVE_OPEN_PLATFORM_GUARD",
		"data": {
			"user_info": {"uid": 0, "open_id": "open-4", "uname": "上舰人", "uface": ""},
			"guard_level": 3, "guard_num": 1, "guard_unit": "月", "price": 198000,
			"fans_medal_level": 24, "fans_medal_name": "粉丝牌",
			"timestamp": 1700000003, "room_id": 1, "msg_id": "gd1"
		}
	}`)
	guards := p.parseRaw(guardRaw)
	if len(guards) != 1 {
		t.Fatalf("expected guard, got %d", len(guards))
	}
	guard := guards[0]
	if guard.Kind != domain.KindMembership || guard.SourceID != "guard:3" || guard.Role != "舰长" {
		t.Fatalf("unexpected guard: %+v", guard)
	}
	if guard.Amount != 198 || guard.User.ID != "open-4" || guard.User.Name != "上舰人" {
		t.Fatalf("unexpected guard payload: %+v", guard)
	}
}

func TestParseOpenPlatformSuperChatAndLike(t *testing.T) {
	p := newParser("official")
	scRaw := []byte(`{
		"cmd": "LIVE_OPEN_PLATFORM_SUPER_CHAT",
		"data": {
			"room_id": 1, "open_id": "open-5", "uname": "醒目留言人", "uface": "",
			"message_id": 123, "message": "加油", "rmb": 30,
			"timestamp": 1700000004, "start_time": 1700000000, "end_time": 1700000060,
			"guard_level": 2, "fans_medal_level": 6, "fans_medal_name": "粉丝牌", "msg_id": "sc1"
		}
	}`)
	events := p.parseRaw(scRaw)
	if len(events) != 1 {
		t.Fatalf("expected super chat, got %d", len(events))
	}
	sc := events[0]
	if sc.Kind != domain.KindPaidTop || sc.SourceID != "super_chat" || sc.Content != "加油" {
		t.Fatalf("unexpected super chat: %+v", sc)
	}
	if sc.Amount != 30 || sc.Currency != "CNY" || sc.Count != 1 {
		t.Fatalf("unexpected super chat amount: %+v", sc)
	}
	if sc.Metadata["duration"] != int64(60) || sc.Metadata["message_id"] != "123" {
		t.Fatalf("unexpected super chat metadata: %+v", sc.Metadata)
	}

	likeRaw := []byte(`{
		"cmd": "LIVE_OPEN_PLATFORM_LIKE",
		"data": {"open_id": "open-6", "uname": "点赞人", "like_count": 5, "like_text": "为主播点赞了", "timestamp": 1700000005, "msg_id": "l1"}
	}`)
	likes := p.parseRaw(likeRaw)
	if len(likes) != 1 {
		t.Fatalf("expected like, got %d", len(likes))
	}
	like := likes[0]
	if like.Kind != domain.KindInteraction || like.SourceID != "like" || like.Count != 5 {
		t.Fatalf("unexpected like: %+v", like)
	}
	if like.Metadata["platform_text"] != "为主播点赞了" {
		t.Fatalf("unexpected like metadata: %+v", like.Metadata)
	}
}

func TestParseOpenPlatformEnterAndControl(t *testing.T) {
	p := newParser("official")
	enterRaw := []byte(`{
		"cmd": "LIVE_OPEN_PLATFORM_LIVE_ROOM_ENTER",
		"data": {"room_id": 13611497, "uface": "https://example.test/a.png", "uname": "进场观众", "open_id": "open-7", "union_id": "U_7", "timestamp": 1700000006, "msg_id": "e1"}
	}`)
	events := p.parseRaw(enterRaw)
	if len(events) != 1 {
		t.Fatalf("expected enter, got %d", len(events))
	}
	enter := events[0]
	if enter.Kind != domain.KindEnter || enter.SourceID != "enter:normal" || enter.Action != "进入直播间" {
		t.Fatalf("unexpected enter: %+v", enter)
	}
	if enter.User.ID != "open-7" || enter.User.Name != "进场观众" || enter.User.Avatar == "" {
		t.Fatalf("unexpected enter user: %+v", enter.User)
	}

	// Control messages are handled by the connection loop, not the parser.
	for _, cmd := range []string{"LIVE_OPEN_PLATFORM_LIVE_START", "LIVE_OPEN_PLATFORM_LIVE_END", "LIVE_OPEN_PLATFORM_INTERACTION_END", "LIVE_OPEN_PLATFORM_DM_MIRROR"} {
		if got := p.parseRaw([]byte(`{"cmd":"` + cmd + `","data":{}}`)); len(got) != 0 {
			t.Fatalf("%s should not create events, got %+v", cmd, got)
		}
	}
	if got := openCommand([]byte(`{"cmd":"LIVE_OPEN_PLATFORM_LIVE_ROOM_ENTER","data":{}}`)); got != "LIVE_OPEN_PLATFORM_LIVE_ROOM_ENTER" {
		t.Fatalf("unexpected control command %q", got)
	}
}

func TestParseGiftCatalog(t *testing.T) {
	raw := []byte(`{
		"code": 0,
		"data": {
			"gift_config": {
				"base_config": {
					"list": [
						{"id": 31036, "name": "小花花", "price": 100, "coin_type": "gold", "img_basic": "https://example.test/flower.png"},
						{"id": 31037, "name": "小花花", "price": 200, "coin_type": "gold"},
						{"id": 1, "name": "免费礼物", "price": 0, "coin_type": "silver"},
						{"id": 0, "name": "无效"}
					]
				}
			}
		}
	}`)
	items, err := parseGiftCatalog(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 3 {
		t.Fatalf("unexpected items: %#v", items)
	}
	if items[0].SourceID != "gift:31036" || items[0].Name != "小花花" || items[0].Price != 0.1 {
		t.Fatalf("unexpected gift: %+v", items[0])
	}
	if items[1].SourceID != "gift:31037" || items[1].Name != items[0].Name || items[1].Price != 0.2 {
		t.Fatalf("duplicate name should keep a separate gift: %+v", items[1])
	}
	if items[2].Price != 0 {
		t.Fatalf("silver gift should be free: %+v", items[2])
	}
}

func TestDecodeLooseToleratesMislabelledFrames(t *testing.T) {
	// The official channel labels some heartbeat replies as version 3 even
	// though the body is a plain viewer count.
	control := make([]byte, headerLen+4)
	binary.BigEndian.PutUint32(control[0:4], uint32(len(control)))
	binary.BigEndian.PutUint16(control[4:6], headerLen)
	binary.BigEndian.PutUint16(control[6:8], 3)
	binary.BigEndian.PutUint32(control[8:12], opHeartbeatReply)
	binary.BigEndian.PutUint32(control[12:16], 1)
	copy(control[16:], []byte{0, 0, 0, 42})
	packets := decodeLoose(control)
	if len(packets) != 1 || packets[0].op != opHeartbeatReply || len(packets[0].body) != 4 {
		t.Fatalf("unexpected control packets: %+v", packets)
	}

	// A command frame labelled version 3 but carrying plain JSON must still
	// reach the parser.
	jsonBody := []byte(`{"cmd":"LIVE_OPEN_PLATFORM_DM","data":{}}`)
	packets = decodeLoose(encodePacket(3, opCommand, jsonBody))
	if len(packets) != 1 || string(packets[0].body) != string(jsonBody) {
		t.Fatalf("unexpected command packets: %+v", packets)
	}
}
