package bilibili

import (
	"encoding/json"
	"strings"
	"time"

	"github.com/ohmykreee/live-rechat/internal/domain"
)

const biliSource = "bilibili"

type parser struct {
	source string
	now    func() time.Time
	// aggregates remembers interaction cards already turned into one message.
	aggregates map[string]struct{}
}

func newParser(method string) *parser { return &parser{source: method, now: time.Now} }

func (p *parser) parseRaw(raw []byte) []domain.Event {
	var root map[string]any
	decoder := json.NewDecoder(strings.NewReader(string(raw)))
	decoder.UseNumber()
	if err := decoder.Decode(&root); err != nil {
		return nil
	}
	cmd, _ := root["cmd"].(string)
	if cmd == "" {
		return nil
	}
	// Some commands carry a colon-suffixed variant, e.g. DANMU_MSG:4:0:2:2:2:0.
	if index := strings.IndexByte(cmd, ':'); index > 0 {
		cmd = cmd[:index]
	}
	if strings.HasPrefix(cmd, "DANMU_MSG") {
		return p.danmu(root)
	}
	switch cmd {
	case "SUPER_CHAT_MESSAGE", "SUPER_CHAT_MESSAGE_JPN", "SUPER_CHAT_MESSAGE_JP":
		return p.superChat(root)
	case "SEND_GIFT":
		return p.gift(root)
	case "SEND_GIFT_V2":
		return p.giftV2(root)
	case "GUARD_BUY":
		return p.guard(root)
	case "INTERACT_WORD", "INTERACT_WORD_V2":
		return p.interact(root)
	case "DM_INTERACTION":
		return p.dmFollow(root)
	case "WELCOME_GUARD", "WELCOME":
		return p.welcome(root)
	case "ENTRY_EFFECT":
		return p.entryEffect(root)
	case "LIKE_INFO_V3_CLICK":
		return p.like(root)
	case "ONLINE_RANK_COUNT":
		return p.onlineStats(root)
	case "LIVE_OPEN_PLATFORM_DM":
		return p.openDanmu(root)
	case "LIVE_OPEN_PLATFORM_SEND_GIFT":
		return p.openGift(root)
	case "LIVE_OPEN_PLATFORM_GUARD":
		return p.openGuard(root)
	case "LIVE_OPEN_PLATFORM_SUPER_CHAT":
		return p.openSuperChat(root)
	case "LIVE_OPEN_PLATFORM_LIKE":
		return p.openLike(root)
	case "LIVE_OPEN_PLATFORM_LIVE_ROOM_ENTER", "LIVE_OPEN_PLATFORM_ENTER_ROOM":
		return p.openEnter(root)
	default:
		return nil
	}
}

func (p *parser) base(kind domain.Kind) domain.Event {
	return domain.Event{
		Platform:   domain.PlatformBilibili,
		Source:     p.source,
		Kind:       kind,
		OccurredAt: p.now(),
		Metadata:   map[string]any{},
	}
}

func (p *parser) danmu(root map[string]any) []domain.Event {
	info, _ := root["info"].([]any)
	if len(info) < 3 {
		return nil
	}
	content, _ := info[1].(string)
	userInfo, _ := info[2].([]any)
	if len(userInfo) < 2 {
		return nil
	}
	event := p.base(domain.KindMessage)
	event.User.ID = stringify(userInfo[0])
	event.User.Name, _ = userInfo[1].(string)
	event.User.Avatar = avatarURL(danmuAvatar(info))
	event.Content = strings.TrimSpace(content)
	if event.Content == "" {
		return nil
	}
	event.User.Level = int(arrayIntAt(info, 4, 0))
	guardLevel := int(arrayIntAt(info, 7))
	fanLevel, fanName := fanMedal(info, 3)
	event.User.RoleLabel = roleLabel(guardLevel, fanLevel, fanName)
	event.User.Role = roleKey(guardLevel)
	event.Metadata["guard_level"] = guardLevel
	event.Metadata["fan_medal_level"] = fanLevel
	event.Metadata["fan_medal_name"] = fanName
	if isAdmin, _ := boolAt(userInfo, 2); isAdmin {
		event.User.RoleLabel = joinRole("房管", event.User.RoleLabel)
	}
	if color := stringAt(root, "data", "color"); color != "" {
		event.Metadata["bilibili_color"] = color
	}
	if len(info) > 9 {
		if extra, ok := info[9].(map[string]any); ok {
			event.Metadata["msg_id"] = stringify(extra["ct"])
			if ts := int64Value(extra["ts"]); ts > 0 {
				event.Metadata["platform_ts"] = ts
			}
		}
	}
	return []domain.Event{event}
}

func (p *parser) superChat(root map[string]any) []domain.Event {
	data := mapAt(root, "data")
	if data == nil {
		return nil
	}
	userInfo := mapAt(data, "user_info")
	if userInfo == nil {
		return nil
	}
	event := p.base(domain.KindPaidTop)
	event.SourceID = "super_chat"
	event.Descriptor = "醒目留言"
	event.Action = "醒目留言"
	event.Content, _ = data["message"].(string)
	event.User.ID = stringify(data["uid"])
	event.User.Name, _ = userInfo["uname"].(string)
	event.User.Avatar = avatarURL(firstString(userInfo, "face"))
	price := floatAt(data, "price")
	event.Amount = price
	event.Currency = "CNY"
	event.Count = 1
	event.Metadata["price"] = price
	event.Metadata["duration"] = int64Value(data["time"])
	event.Metadata["background_color"] = stringAt(data, "background_color")
	event.Metadata["message_id"] = stringify(data["id"])
	if event.Content == "" {
		return nil
	}
	return []domain.Event{event}
}

func (p *parser) gift(root map[string]any) []domain.Event {
	data := mapAt(root, "data")
	if data == nil {
		return nil
	}
	giftName, _ := data["giftName"].(string)
	giftID := stringify(data["giftId"])
	if giftID == "" {
		giftID = giftName
	}
	if giftID == "" {
		return nil
	}
	event := p.base(domain.KindGift)
	event.SourceID = giftID
	event.Descriptor = strings.TrimSpace(giftName)
	event.Item = giftName
	event.Action = "赠送礼物"
	event.User.ID = stringify(data["uid"])
	event.User.Name, _ = data["uname"].(string)
	avatar := firstString(data, "face")
	if avatar == "" {
		avatar = stringAt(data, "sender_uinfo", "base", "face")
	}
	event.User.Avatar = avatarURL(avatar)
	event.Count = int(intAt(data, "num"))
	if event.Count <= 0 {
		event.Count = 1
	}
	totalCoin := floatAt(data, "total_coin")
	coinType, _ := data["coin_type"].(string)
	amount := 0.0
	if coinType != "silver" {
		amount = totalCoin / 1000
	}
	event.Amount = amount
	event.Currency = "CNY"
	guardLevel := int(intAt(data, "guard_level"))
	medalName := stringAt(data, "medal_info", "medal_name")
	medalLevel := int(intAt(data, "medal_info", "medal_level"))
	event.User.Role = roleKey(guardLevel)
	event.User.RoleLabel = roleLabel(guardLevel, medalLevel, medalName)
	event.Metadata["gift_id"] = giftID
	event.Metadata["gift_name"] = giftName
	event.Metadata["total_coin"] = totalCoin
	event.Metadata["coin_type"] = coinType
	event.Metadata["combo_id"] = stringify(data["combo_id"])
	event.Metadata["timestamp"] = int64Value(data["timestamp"])
	return []domain.Event{event}
}
