package bilibili

import (
	"encoding/base64"
	"encoding/json"
	"strconv"
	"strings"

	"google.golang.org/protobuf/encoding/protowire"

	"github.com/ohmykreee/live-rechat/internal/domain"
)

// dmInteractionFollow marks the aggregated follow card; other card types
// repeat events that arrive on their own channel.
const dmInteractionFollow = 103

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
		Avatar:    avatarURL(stringAt(data, "uinfo", "base", "face")),
		Level:     int(intAt(data, "uinfo", "base", "level")),
		Role:      roleKey(guardLevel),
		RoleLabel: roleLabel(guardLevel, medalLevel, medalName),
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
	var extended interactV2User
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
		case 22:
			value, size := protowire.ConsumeBytes(raw)
			if size < 0 {
				return nil
			}
			extended = decodeInteractV2User(value)
			raw = raw[size:]
		default:
			size := protowire.ConsumeFieldValue(field, wireType, raw)
			if size < 0 {
				return nil
			}
			raw = raw[size:]
		}
	}
	if extended.uid != 0 {
		uid = extended.uid
	}
	if extended.name != "" {
		uname = extended.name
	}
	if medalName == "" && medalLevel == 0 {
		medalLevel, medalName = extended.medal.level, extended.medal.name
	}
	if strings.TrimSpace(uname) == "" {
		return nil
	}
	user := domain.User{
		ID:        strconv.FormatUint(uid, 10),
		Name:      uname,
		Avatar:    avatarURL(extended.face),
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

// interactV2User is the extended sender profile that newer INTERACT_WORD_V2
// frames append as field 22. It repeats the uid and name and is the only
// place the avatar is available on this protobuf event.
type interactV2User struct {
	uid   uint64
	name  string
	face  string
	medal interactV2Medal
}

type interactV2Medal struct {
	level int64
	name  string
}

func decodeInteractV2User(raw []byte) interactV2User {
	var user interactV2User
	forEachProtoField(raw, func(field int, number uint64, data []byte, isBytes bool) {
		if !isBytes {
			if field == 1 {
				user.uid = number
			}
			return
		}
		switch field {
		case 2:
			user.name, user.face = decodeInteractV2Base(data)
		case 3:
			user.medal = decodeInteractV2Medal(data)
		}
	})
	return user
}

func decodeInteractV2Base(raw []byte) (string, string) {
	var name, face string
	forEachProtoField(raw, func(field int, _ uint64, data []byte, isBytes bool) {
		if !isBytes {
			return
		}
		switch field {
		case 1:
			name = string(data)
		case 2:
			face = string(data)
		}
	})
	return name, face
}

// decodeInteractV2Medal reads the medal inside the extended user profile,
// which numbers its fields differently from the event-level medal.
func decodeInteractV2Medal(raw []byte) interactV2Medal {
	var medal interactV2Medal
	forEachProtoField(raw, func(field int, number uint64, data []byte, isBytes bool) {
		if isBytes {
			if field == 1 {
				medal.name = string(data)
			}
			return
		}
		if field == 2 {
			medal.level = int64(number)
		}
	})
	return medal
}

// dmFollow turns the aggregated follow card into one interaction event. The
// card carries a count but no user identity, so the event uses a generated
// name and keeps the regular follow style instead of inventing followers.
// Other aggregate types duplicate events that arrive on their own channel.
func (p *parser) dmFollow(root map[string]any) []domain.Event {
	data := mapAt(root, "data")
	if data == nil {
		return nil
	}
	if int(intAt(data, "type")) != dmInteractionFollow {
		return nil
	}
	if p.seenAggregate(stringify(data["id"])) {
		return nil
	}
	count := int(intAt(interactionPayload(data), "cnt"))
	if count <= 0 {
		count = 1
	}
	event := p.base(domain.KindInteraction)
	event.SourceID = "follow"
	event.Descriptor = "关注主播"
	event.Action = "关注了主播"
	event.Count = count
	event.User.Name = "有 " + strconv.Itoa(count) + " 个人"
	event.Metadata["cnt"] = count
	event.Metadata["aggregate"] = true
	return []domain.Event{event}
}

// seenAggregate reports whether this aggregate card was already reported and
// records it otherwise. The set is capped so a long session cannot grow
// without bound; a reset at worst repeats one older card.
func (p *parser) seenAggregate(id string) bool {
	if id == "" {
		return false
	}
	if p.aggregates == nil {
		p.aggregates = map[string]struct{}{}
	}
	if _, exists := p.aggregates[id]; exists {
		return true
	}
	if len(p.aggregates) >= 512 {
		p.aggregates = map[string]struct{}{}
	}
	p.aggregates[id] = struct{}{}
	return false
}

// interactionPayload reads the inner data of an interaction card, which the
// platform sends either as a JSON string or as a nested object.
func interactionPayload(data map[string]any) map[string]any {
	if inner := mapAt(data, "data"); inner != nil {
		return inner
	}
	raw, _ := data["data"].(string)
	if raw == "" {
		return nil
	}
	var decoded map[string]any
	if json.Unmarshal([]byte(raw), &decoded) != nil {
		return nil
	}
	return decoded
}

// giftV2 decodes the protobuf gift body that rooms push after migrating from
// SEND_GIFT to SEND_GIFT_V2. Field numbers follow the wire format observed in
// live rooms; unknown fields are skipped.
func (p *parser) giftV2(root map[string]any) []domain.Event {
	encoded := stringAt(root, "data", "pb")
	if encoded == "" {
		return nil
	}
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return nil
	}
	decoded := decodeGiftV2(raw)
	giftName := strings.TrimSpace(decoded.gift.name)
	giftID := decoded.gift.id
	if giftID <= 0 && giftName == "" {
		return nil
	}
	event := p.base(domain.KindGift)
	if giftID > 0 {
		event.SourceID = strconv.FormatInt(giftID, 10)
	} else {
		event.SourceID = giftName
	}
	event.Descriptor = giftName
	event.Item = giftName
	event.Action = "赠送礼物"
	sender := decoded.sender
	if sender.uid == 0 {
		sender.uid = decoded.uid
	}
	if sender.uname == "" {
		sender.uname = decoded.uname
	}
	if sender.face == "" {
		sender.face = decoded.face
	}
	if sender.uid > 0 {
		event.User.ID = strconv.FormatUint(sender.uid, 10)
	}
	event.User.Name = sender.uname
	event.User.Avatar = avatarURL(sender.face)
	medal := decoded.medal
	if sender.medal.name != "" || sender.medal.level > 0 {
		medal = sender.medal
	}
	event.User.RoleLabel = roleLabel(0, medal.level, medal.name)
	event.Count = decoded.gift.num
	if event.Count <= 0 {
		event.Count = 1
	}
	totalCoin := decoded.gift.totalCoin
	if totalCoin <= 0 {
		totalCoin = decoded.gift.price * int64(event.Count)
	}
	amount := 0.0
	if decoded.gift.coinType != "silver" {
		amount = float64(totalCoin) / 1000
	}
	event.Amount = amount
	event.Currency = "CNY"
	event.Metadata["gift_id"] = event.SourceID
	event.Metadata["gift_name"] = giftName
	event.Metadata["total_coin"] = totalCoin
	event.Metadata["coin_type"] = decoded.gift.coinType
	event.Metadata["timestamp"] = decoded.gift.timestamp
	if decoded.gift.batch != "" {
		event.Metadata["batch"] = decoded.gift.batch
	}
	return []domain.Event{event}
}

type giftV2Medal struct {
	level int
	name  string
}

type giftV2User struct {
	uid   uint64
	uname string
	face  string
	medal giftV2Medal
}

type giftV2Gift struct {
	id        int64
	name      string
	num       int
	price     int64
	totalCoin int64
	coinType  string
	timestamp int64
	batch     string
}

type giftV2Message struct {
	uid    uint64
	uname  string
	face   string
	medal  giftV2Medal
	gift   giftV2Gift
	sender giftV2User
}

func decodeGiftV2(raw []byte) giftV2Message {
	var message giftV2Message
	forEachProtoField(raw, func(field int, number uint64, data []byte, isBytes bool) {
		if !isBytes {
			if field == 1 {
				message.uid = number
			}
			return
		}
		switch field {
		case 2:
			message.uname = string(data)
		case 3:
			message.face = string(data)
		case 8:
			message.medal = decodeGiftV2Medal(data)
		case 10:
			message.gift = decodeGiftV2Gift(data)
		case 15:
			message.sender = decodeGiftV2User(data)
		}
	})
	return message
}

func decodeGiftV2User(raw []byte) giftV2User {
	var user giftV2User
	forEachProtoField(raw, func(field int, number uint64, data []byte, isBytes bool) {
		if !isBytes {
			if field == 1 {
				user.uid = number
			}
			return
		}
		switch field {
		case 2:
			forEachProtoField(data, func(baseField int, _ uint64, baseData []byte, baseIsBytes bool) {
				if !baseIsBytes {
					return
				}
				switch baseField {
				case 1:
					user.uname = string(baseData)
				case 2:
					user.face = string(baseData)
				}
			})
		case 3:
			user.medal = decodeGiftV2SenderMedal(data)
		}
	})
	return user
}

func decodeGiftV2Medal(raw []byte) giftV2Medal {
	var medal giftV2Medal
	forEachProtoField(raw, func(field int, number uint64, data []byte, isBytes bool) {
		if isBytes {
			if field == 6 {
				medal.name = string(data)
			}
			return
		}
		if field == 5 {
			medal.level = int(number)
		}
	})
	return medal
}

// decodeGiftV2SenderMedal reads the medal embedded in the sender profile,
// which numbers its fields differently from the gift-level medal.
func decodeGiftV2SenderMedal(raw []byte) giftV2Medal {
	var medal giftV2Medal
	forEachProtoField(raw, func(field int, number uint64, data []byte, isBytes bool) {
		if isBytes {
			if field == 1 {
				medal.name = string(data)
			}
			return
		}
		if field == 2 {
			medal.level = int(number)
		}
	})
	return medal
}

func decodeGiftV2Gift(raw []byte) giftV2Gift {
	var gift giftV2Gift
	forEachProtoField(raw, func(field int, number uint64, data []byte, isBytes bool) {
		if isBytes {
			switch field {
			case 2:
				gift.name = string(data)
			case 8:
				gift.coinType = string(data)
			case 12:
				gift.batch = string(data)
			}
			return
		}
		switch field {
		case 1:
			gift.id = int64(number)
		case 3:
			gift.num = int(number)
		case 5:
			gift.price = int64(number)
		case 6:
			gift.totalCoin = int64(number)
		case 10:
			gift.timestamp = int64(number)
		}
	})
	return gift
}

// forEachProtoField walks one protobuf message and reports every readable
// field. A malformed field ends the walk, matching the other protobuf paths.
func forEachProtoField(raw []byte, visit func(field int, number uint64, data []byte, isBytes bool)) {
	for len(raw) > 0 {
		field, wireType, n := protowire.ConsumeTag(raw)
		if n < 0 {
			return
		}
		raw = raw[n:]
		switch wireType {
		case protowire.VarintType:
			number, size := protowire.ConsumeVarint(raw)
			if size < 0 {
				return
			}
			visit(int(field), number, nil, false)
			raw = raw[size:]
		case protowire.BytesType:
			data, size := protowire.ConsumeBytes(raw)
			if size < 0 {
				return
			}
			visit(int(field), 0, data, true)
			raw = raw[size:]
		default:
			size := protowire.ConsumeFieldValue(field, wireType, raw)
			if size < 0 {
				return
			}
			raw = raw[size:]
		}
	}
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
	event.User.Avatar = avatarURL(firstString(data, "face"))
	if event.User.Avatar == "" {
		event.User.Avatar = avatarURL(stringAt(data, "uinfo", "base", "face"))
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
	event.User.Avatar = avatarURL(stringAt(data, "uinfo", "base", "face"))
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
