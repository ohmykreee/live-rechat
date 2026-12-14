package bilibili

import (
	"strconv"
	"strings"

	"github.com/ohmykreee/live-rechat/internal/domain"
)

// The official identity-code channel pushes LIVE_OPEN_PLATFORM_* commands from
// the live open platform. Their payloads differ from the web protocol: users
// are identified by a string open_id and uid is always 0, and gift prices are
// expressed in 1/1000 CNY.

func openUser(data map[string]any) domain.User {
	guardLevel := int(intAt(data, "guard_level"))
	fanLevel := int(intAt(data, "fans_medal_level"))
	return domain.User{
		ID:        openUserID(data),
		Name:      firstString(data, "uname"),
		Avatar:    avatarURL(firstString(data, "uface")),
		Role:      roleKey(guardLevel),
		RoleLabel: roleLabel(guardLevel, fanLevel, firstString(data, "fans_medal_name")),
	}
}

// openUserID prefers open_id because the open platform keeps uid at 0.
func openUserID(data map[string]any) string {
	if id := stringAt(data, "open_id"); id != "" {
		return id
	}
	if id := stringAt(data, "uid"); id != "" && id != "0" {
		return id
	}
	return ""
}

func (p *parser) openDanmu(root map[string]any) []domain.Event {
	data := mapAt(root, "data")
	if data == nil {
		return nil
	}
	content := strings.TrimSpace(stringAt(data, "msg"))
	if content == "" {
		return nil
	}
	event := p.base(domain.KindMessage)
	event.Content = content
	event.User = openUser(data)
	if event.User.Name == "" {
		return nil
	}
	guardLevel := int(intAt(data, "guard_level"))
	fanLevel := int(intAt(data, "fans_medal_level"))
	fanName := stringAt(data, "fans_medal_name")
	if intAt(data, "is_admin") == 1 {
		event.User.RoleLabel = joinRole("房管", event.User.RoleLabel)
	}
	event.Metadata["guard_level"] = guardLevel
	event.Metadata["fan_medal_level"] = fanLevel
	event.Metadata["fan_medal_name"] = fanName
	if msgID := stringAt(data, "msg_id"); msgID != "" {
		event.Metadata["msg_id"] = msgID
	}
	if ts := int64Value(data["timestamp"]); ts > 0 {
		event.Metadata["platform_ts"] = ts
	}
	if dmType := int(intAt(data, "dm_type")); dmType != 0 {
		event.Metadata["dm_type"] = dmType
	}
	return []domain.Event{event}
}

func (p *parser) openGift(root map[string]any) []domain.Event {
	data := mapAt(root, "data")
	if data == nil {
		return nil
	}
	giftName := strings.TrimSpace(stringAt(data, "gift_name"))
	giftID := stringAt(data, "gift_id")
	if giftID == "" {
		giftID = giftName
	}
	if giftID == "" {
		return nil
	}
	event := p.base(domain.KindGift)
	event.SourceID = giftID
	event.Descriptor = giftName
	event.Item = giftName
	event.Action = "赠送礼物"
	event.User = openUser(data)
	if event.User.Name == "" {
		return nil
	}
	event.Count = int(intAt(data, "gift_num"))
	if event.Count <= 0 {
		event.Count = 1
	}
	price := int64Value(data["price"])
	realPrice := int64Value(data["r_price"])
	unit := realPrice
	if unit <= 0 {
		unit = price
	}
	// The open platform marks free (silver) gifts with paid=false. Older
	// payloads may omit the flag; treat a missing flag as paid.
	paidValue, hasPaid := data["paid"].(bool)
	paid := !hasPaid || paidValue
	if paid {
		event.Amount = float64(unit*int64(event.Count)) / 1000
	}
	event.Currency = "CNY"
	event.Metadata["gift_id"] = giftID
	event.Metadata["gift_name"] = giftName
	event.Metadata["price"] = price
	event.Metadata["r_price"] = realPrice
	event.Metadata["paid"] = paid
	if msgID := stringAt(data, "msg_id"); msgID != "" {
		event.Metadata["msg_id"] = msgID
	}
	if comboID := stringAt(data, "combo_info", "combo_id"); comboID != "" {
		event.Metadata["combo_id"] = comboID
	}
	if ts := int64Value(data["timestamp"]); ts > 0 {
		event.Metadata["timestamp"] = ts
	}
	return []domain.Event{event}
}

func (p *parser) openGuard(root map[string]any) []domain.Event {
	data := mapAt(root, "data")
	if data == nil {
		return nil
	}
	level := int(intAt(data, "guard_level"))
	if level < 1 || level > 3 {
		return nil
	}
	role := guardRole(level)
	userData := mapAt(data, "user_info")
	if userData == nil {
		userData = data
	}
	user := openUser(userData)
	if user.Name == "" {
		return nil
	}
	user.Role = roleKey(level)
	user.RoleLabel = role
	event := p.base(domain.KindMembership)
	event.SourceID = "guard:" + strconv.Itoa(level)
	event.Descriptor = role + "开通"
	event.Action = "开通大航海"
	event.Role = role
	event.User = user
	event.Count = int(intAt(data, "guard_num"))
	if event.Count <= 0 {
		event.Count = 1
	}
	event.Amount = floatAt(data, "price") / 1000
	event.Currency = "CNY"
	event.Metadata["guard_level"] = level
	event.Metadata["unit_price"] = event.Amount
	if unit := stringAt(data, "guard_unit"); unit != "" {
		event.Metadata["guard_unit"] = unit
	}
	if msgID := stringAt(data, "msg_id"); msgID != "" {
		event.Metadata["msg_id"] = msgID
	}
	if ts := int64Value(data["timestamp"]); ts > 0 {
		event.Metadata["timestamp"] = ts
	}
	return []domain.Event{event}
}

func (p *parser) openSuperChat(root map[string]any) []domain.Event {
	data := mapAt(root, "data")
	if data == nil {
		return nil
	}
	content := strings.TrimSpace(stringAt(data, "message"))
	if content == "" {
		return nil
	}
	event := p.base(domain.KindPaidTop)
	event.SourceID = "super_chat"
	event.Descriptor = "醒目留言"
	event.Action = "醒目留言"
	event.Content = content
	event.User = openUser(data)
	if event.User.Name == "" {
		return nil
	}
	event.Amount = floatAt(data, "rmb")
	event.Currency = "CNY"
	event.Count = 1
	event.Metadata["price"] = event.Amount
	event.Metadata["duration"] = int64Value(data["end_time"]) - int64Value(data["start_time"])
	messageID := stringAt(data, "message_id")
	if messageID == "" {
		messageID = stringAt(data, "msg_id")
	}
	if messageID != "" {
		event.Metadata["message_id"] = messageID
	}
	if msgID := stringAt(data, "msg_id"); msgID != "" {
		event.Metadata["msg_id"] = msgID
	}
	if ts := int64Value(data["timestamp"]); ts > 0 {
		event.Metadata["timestamp"] = ts
	}
	return []domain.Event{event}
}

func (p *parser) openLike(root map[string]any) []domain.Event {
	data := mapAt(root, "data")
	if data == nil {
		return nil
	}
	event := p.base(domain.KindInteraction)
	event.SourceID = "like"
	event.Descriptor = "点赞直播间"
	event.Action = "点赞了直播间"
	event.User = openUser(data)
	if event.User.Name == "" {
		return nil
	}
	event.Count = int(intAt(data, "like_count"))
	if event.Count <= 0 {
		event.Count = 1
	}
	if text := stringAt(data, "like_text"); text != "" {
		event.Metadata["platform_text"] = text
	}
	if msgID := stringAt(data, "msg_id"); msgID != "" {
		event.Metadata["msg_id"] = msgID
	}
	if ts := int64Value(data["timestamp"]); ts > 0 {
		event.Metadata["timestamp"] = ts
	}
	return []domain.Event{event}
}

// openEnter is the LIVE_OPEN_PLATFORM_LIVE_ROOM_ENTER message. The platform
// throttles these pushes (never below 10 QPS), so the presence list is derived
// from a rate-limited stream rather than a full snapshot.
func (p *parser) openEnter(root map[string]any) []domain.Event {
	data := mapAt(root, "data")
	if data == nil {
		return nil
	}
	event := p.base(domain.KindEnter)
	event.SourceID, event.Descriptor = enterIdentity(0, 0, "")
	event.Action = "进入直播间"
	event.User = openUser(data)
	if event.User.Name == "" {
		return nil
	}
	if msgID := stringAt(data, "msg_id"); msgID != "" {
		event.Metadata["msg_id"] = msgID
	}
	if ts := int64Value(data["timestamp"]); ts > 0 {
		event.Metadata["timestamp"] = ts
	}
	return []domain.Event{event}
}
