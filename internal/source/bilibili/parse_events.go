package bilibili

import (
	"encoding/base64"
	"strconv"
	"strings"

	"google.golang.org/protobuf/encoding/protowire"

	"github.com/ohmykreee/live-rechat/internal/domain"
)

func (p *parser) guard(root map[string]any) []domain.Event {
	data := mapAt(root, "data")
	if data == nil {
		return nil
	}
	level := int(intAt(data, "guard_level"))
	if level < 1 || level > 3 {
		return nil
	}
	role := guardRole(level)
	event := p.base(domain.KindMembership)
	event.SourceID = "guard:" + strconv.Itoa(level)
	event.Descriptor = role + "开通"
	event.Action = "开通大航海"
	event.Role = role
	event.User.ID = stringify(data["uid"])
	event.User.Name, _ = data["username"].(string)
	event.User.Role = roleKey(level)
	event.User.RoleLabel = role
	event.Count = int(intAt(data, "num"))
	if event.Count <= 0 {
		event.Count = 1
	}
	price := floatAt(data, "price") / 1000
	event.Amount = price
	event.Currency = "CNY"
	event.Metadata["guard_level"] = level
	event.Metadata["unit_price"] = price
	if giftName, _ := data["gift_name"].(string); giftName != "" {
		event.Item = giftName
	}
	return []domain.Event{event}
}

func (p *parser) interact(root map[string]any) []domain.Event {
	data := mapAt(root, "data")
	if data == nil {
		return []domain.Event{}
	}
	if pb := stringAt(data, "pb"); pb != "" {
		return p.interactV2(pb)
	}
	msgType := int(intAt(data, "msg_type"))
	guardLevel := int(intAt(data, "guard_level"))
	medalLevel := int(intAt(data, "fans_medal", "medal_level"))
	medalName := stringAt(data, "fans_medal", "medal_name")
	user := domain.User{
		ID:        stringify(data["uid"]),
		Name:      stringAt(data, "uname"),
		Level:     int(intAt(data, "uinfo", "base", "level")),
		Role:      roleKey(guardLevel),
		RoleLabel: roleLabel(guardLevel, medalLevel, medalName),
	}
	if user.Avatar == "" {
		user.Avatar = stringAt(data, "uinfo", "base", "face")
	}
	if msgType == 1 {
		event := p.base(domain.KindEnter)
		sourceID, descriptor := enterIdentity(guardLevel, medalLevel, medalName)
		event.SourceID = sourceID
		event.Descriptor = descriptor
		event.Action = "进入直播间"
		event.Role = descriptor
		event.User = user
		event.Metadata["msg_type"] = msgType
		event.Metadata["guard_level"] = guardLevel
		event.Metadata["fan_medal_level"] = medalLevel
		return []domain.Event{event}
	}
	sourceID, descriptor, action := "", "", ""
	switch msgType {
	case 2:
		sourceID, descriptor, action = "follow", "关注主播", "关注了主播"
	case 3:
		sourceID, descriptor, action = "share", "分享直播间", "分享了直播间"
	case 4:
		sourceID, descriptor, action = "special_follow", "特别关注", "特别关注了主播"
	case 5:
		sourceID, descriptor, action = "mutual_follow", "互相关注", "与主播互相关注"
	default:
		return []domain.Event{}
	}
	event := p.base(domain.KindInteraction)
	event.SourceID = sourceID
	event.Descriptor = descriptor
	event.Action = action
	event.User = user
	event.Count = 1
	event.Metadata["msg_type"] = msgType
	event.Metadata["guard_level"] = guardLevel
	return []domain.Event{event}
}

// interactV2 decodes the protobuf payload used by INTERACT_WORD_V2. Only the
// fields needed for presence and interaction messages are read.
func (p *parser) interactV2(encoded string) []domain.Event {
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return nil
	}
	var uid uint64
	var uname string
	var msgType int64
	var medalLevel int64
	var medalName string
	for len(raw) > 0 {
		field, wireType, n := protowire.ConsumeTag(raw)
		if n < 0 {
			return nil
		}
		raw = raw[n:]
		switch field {
		case 1:
			value, size := protowire.ConsumeVarint(raw)
			if size < 0 {
				return nil
			}
			uid = value
			raw = raw[size:]
		case 2:
			value, size := protowire.ConsumeString(raw)
			if size < 0 {
				return nil
			}
			uname = value
			raw = raw[size:]
		case 5:
			value, size := protowire.ConsumeVarint(raw)
			if size < 0 {
				return nil
			}
			msgType = int64(value)
			raw = raw[size:]
		case 9:
			value, size := protowire.ConsumeBytes(raw)
			if size < 0 {
				return nil
			}
			medalLevel, medalName = parseInteractMedal(value)
			raw = raw[size:]
		default:
			size := protowire.ConsumeFieldValue(field, wireType, raw)
			if size < 0 {
				return nil
			}
			raw = raw[size:]
		}
	}
	if strings.TrimSpace(uname) == "" {
		return nil
	}
	user := domain.User{
		ID:        strconv.FormatUint(uid, 10),
		Name:      uname,
		RoleLabel: roleLabel(0, int(medalLevel), medalName),
	}
	if user.ID == "0" {
		user.ID = ""
	}
	now := p.now()
	base := func(kind domain.Kind) domain.Event {
		return domain.Event{
			Platform:   domain.PlatformBilibili,
			Source:     p.source,
			Kind:       kind,
			User:       user,
			OccurredAt: now,
			Metadata: map[string]any{
				"msg_type":        msgType,
				"fan_medal_level": medalLevel,
				"fan_medal_name":  medalName,
			},
		}
	}
	switch msgType {
	case 1:
		event := base(domain.KindEnter)
		event.SourceID, event.Descriptor = enterIdentity(0, int(medalLevel), medalName)
		event.Role = event.Descriptor
		event.Action = "进入直播间"
		return []domain.Event{event}
	case 2, 3, 4, 5:
		sourceID, descriptor, action := "", "", ""
		switch msgType {
		case 2:
			sourceID, descriptor, action = "follow", "关注主播", "关注了主播"
		case 3:
			sourceID, descriptor, action = "share", "分享直播间", "分享了直播间"
		case 4:
			sourceID, descriptor, action = "special_follow", "特别关注", "特别关注了主播"
		case 5:
			sourceID, descriptor, action = "mutual_follow", "互相关注", "与主播互相关注"
		}
		event := base(domain.KindInteraction)
		event.SourceID = sourceID
		event.Descriptor = descriptor
		event.Action = action
		event.Count = 1
		return []domain.Event{event}
	default:
		return nil
	}
}

func parseInteractMedal(raw []byte) (int64, string) {
	var level int64
	var name string
	for len(raw) > 0 {
		field, wireType, n := protowire.ConsumeTag(raw)
		if n < 0 {
			return 0, ""
		}
		raw = raw[n:]
		switch field {
		case 2:
			value, size := protowire.ConsumeVarint(raw)
			if size < 0 {
				return 0, ""
			}
			level = int64(value)
			raw = raw[size:]
		case 3:
			value, size := protowire.ConsumeString(raw)
			if size < 0 {
				return 0, ""
			}
			name = value
			raw = raw[size:]
		default:
			size := protowire.ConsumeFieldValue(field, wireType, raw)
			if size < 0 {
				return 0, ""
			}
			raw = raw[size:]
		}
	}
	return level, name
}

func (p *parser) welcome(root map[string]any) []domain.Event {
	data := mapAt(root, "data")
	if data == nil {
		return nil
	}
	level := int(intAt(data, "guard_level"))
	role := guardRole(level)
	event := p.base(domain.KindEnter)
	event.User.ID = stringify(data["uid"])
	event.User.Name = firstString(data, "username", "uname")
	if event.User.Name == "" {
		return nil
	}
	if level > 0 {
		event.SourceID = "enter:guard:" + strconv.Itoa(level)
		event.Descriptor = role
		event.Role = role
		event.User.RoleLabel = role
		event.User.Role = roleKey(level)
	} else {
		event.SourceID = "enter:normal"
		event.Descriptor = "观众"
	}
	event.Action = "进入直播间"
	event.Metadata["guard_level"] = level
	return []domain.Event{event}
}

func (p *parser) entryEffect(root map[string]any) []domain.Event {
	data := mapAt(root, "data")
	if data == nil {
		return nil
	}
	level := int(intAt(data, "privilege_type"))
	role := guardRole(level)
	userName := extractEntryName(stringAt(data, "copy_writing"))
	if userName == "" {
		return nil
	}
	event := p.base(domain.KindEnter)
	event.User.ID = stringify(data["uid"])
	event.User.Name = userName
	if level > 0 {
		event.SourceID = "enter:guard:" + strconv.Itoa(level)
		event.Descriptor = role
		event.Role = role
		event.User.RoleLabel = role
		event.User.Role = roleKey(level)
	} else {
		event.SourceID = "enter:normal"
		event.Descriptor = "观众"
	}
	event.Action = "进入直播间"
	event.Metadata["privilege_type"] = level
	return []domain.Event{event}
}

// onlineStats emits room-level viewer count. It deliberately has no kind or
// user: the middle layer treats it as room information, not a message.
func (p *parser) onlineStats(root map[string]any) []domain.Event {
	data := mapAt(root, "data")
	if data == nil {
		return nil
	}
	count := int(intAt(data, "online_count"))
	if count <= 0 {
		count = int(intAt(data, "count"))
	}
	text := stringAt(data, "online_count_text")
	if text == "" {
		text = stringAt(data, "count_text")
	}
	if count <= 0 && text == "" {
		return nil
	}
	return []domain.Event{{
		Platform:   domain.PlatformBilibili,
		Source:     p.source,
		OccurredAt: p.now(),
		Room: &domain.RoomStats{
			Online: count,
			Text:   text,
			Metric: domain.RoomMetricOnline,
		},
	}}
}

func (p *parser) like(root map[string]any) []domain.Event {
	data := mapAt(root, "data")
	if data == nil {
		return nil
	}
	name := firstString(data, "uname")
	if name == "" {
		name = stringAt(data, "uinfo", "base", "name")
	}
	if name == "" {
		return nil
	}
	event := p.base(domain.KindInteraction)
	event.SourceID = "like"
	event.Descriptor = "点赞直播间"
	event.Action = "点赞了直播间"
	event.Count = 1
	event.User.ID = stringify(data["uid"])
	event.User.Name = name
	event.User.Avatar = stringAt(data, "uinfo", "base", "face")
	event.User.RoleLabel = roleLabel(int(intAt(data, "guard_level")), int(intAt(data, "fans_medal", "medal_level")), stringAt(data, "fans_medal", "medal_name"))
	if text := stringAt(data, "like_text"); text != "" {
		event.Metadata["platform_text"] = text
	}
	return []domain.Event{event}
}

func guardRole(level int) string {
	switch level {
	case 1:
		return "总督"
	case 2:
		return "提督"
	case 3:
		return "舰长"
	default:
		return ""
	}
}

func roleKey(level int) string {
	if level > 0 {
		return "guard:" + strconv.Itoa(level)
	}
	return ""
}

func roleLabel(guardLevel, fanLevel int, fanName string) string {
	parts := []string{}
	if role := guardRole(guardLevel); role != "" {
		parts = append(parts, role)
	}
	if fanLevel > 0 && fanName != "" {
		parts = append(parts, fanName+" "+strconv.Itoa(fanLevel))
	}
	return strings.Join(parts, " · ")
}

func enterIdentity(guardLevel, fanLevel int, fanName string) (string, string) {
	if level := guardRole(guardLevel); level != "" {
		return "enter:guard:" + strconv.Itoa(guardLevel), level
	}
	if fanLevel > 0 {
		return "enter:fan", "粉丝团"
	}
	_ = fanName
	return "enter:normal", "观众"
}
