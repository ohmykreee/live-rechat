package kuaishou

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gorilla/websocket"

	"github.com/ohmykreee/live-rechat/internal/domain"
	"github.com/ohmykreee/live-rechat/internal/source"
)

const relaySource = "relay"

func (s *Source) runRelay(ctx context.Context, rt source.Runtime) error {
	target := strings.TrimSpace(s.cfg.RelayURL)
	if target == "" {
		return errors.New("enter the kuaishou relay URL first")
	}
	header := http.Header{}
	header.Set("User-Agent", defaultUserAgent)
	if token := strings.TrimSpace(s.cfg.RelayToken); token != "" {
		header.Set("Authorization", "Bearer "+token)
		header.Set("X-Token", token)
	}
	dialer := websocket.Dialer{HandshakeTimeout: 15 * time.Second, Proxy: http.ProxyFromEnvironment}
	conn, response, err := dialer.DialContext(ctx, target, header)
	if err != nil {
		if response != nil {
			return fmt.Errorf("the kuaishou relay rejected the connection (%d), check the URL or access token", response.StatusCode)
		}
		return errors.New("cannot reach the kuaishou relay, check the URL and that the relay program is running")
	}
	defer conn.Close()
	conn.SetReadLimit(8 << 20)
	rt.Connected("connected to the Kuaishou relay")
	rt.Warn("relayed content depends on the relay output; common formats are recognized automatically")

	closeDone := make(chan struct{})
	defer close(closeDone)
	go func() {
		select {
		case <-ctx.Done():
			_ = conn.Close()
		case <-closeDone:
		}
	}()
	for {
		messageType, payload, err := conn.ReadMessage()
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return errors.New("kuaishou relay connection lost, reconnecting")
		}
		if messageType != websocket.TextMessage && messageType != websocket.BinaryMessage {
			continue
		}
		s.handleRelayPayload(payload, rt)
	}
}

func (s *Source) handleRelayPayload(payload []byte, rt source.Runtime) {
	trimmed := strings.TrimSpace(string(payload))
	if trimmed == "" {
		return
	}
	if strings.HasPrefix(trimmed, "[") {
		var batch []map[string]any
		if err := decodeJSON(trimmed, &batch); err == nil {
			for _, item := range batch {
				s.handleRelayEnvelope(item, rt)
			}
			return
		}
	}
	var envelope map[string]any
	if err := decodeJSON(trimmed, &envelope); err != nil {
		s.logger.Debug("kuaishou relay message unrecognized", "error", err)
		return
	}
	s.handleRelayEnvelope(envelope, rt)
}

func decodeJSON(raw string, target any) error {
	decoder := json.NewDecoder(strings.NewReader(raw))
	decoder.UseNumber()
	return decoder.Decode(target)
}

func (s *Source) handleRelayEnvelope(envelope map[string]any, rt source.Runtime) {
	typeValue := valueAny(envelope, "Type", "type", "msgType", "msg_type")
	if typeValue == nil {
		return
	}
	dataValue := valueAny(envelope, "Data", "data", "payload")
	data, ok := toObject(dataValue)
	if !ok || data == nil {
		return
	}
	typeNumber, typeName := relayType(typeValue)
	if typeNumber == 0 && typeName == "" {
		return
	}
	user := relayUser(data)
	baseMetadata := map[string]any{
		"relay_type": typeNumber,
		"relay_name": typeName,
	}
	if roomID := stringField(data, "RoomId", "roomId", "rid"); roomID != "" {
		baseMetadata["room_id"] = roomID
	}
	content := stringField(data, "Content", "content", "Msg", "msg", "Comment", "comment")
	now := time.Now()
	if count := stringField(data, "WatchingCount", "watchingCount", "OnlineCount", "onlineCount", "ViewerCount", "viewerCount"); count != "" {
		s.emitWatchingStats(rt, count)
	}

	switch {
	case typeName == "chat" || typeNumber == 3:
		if strings.TrimSpace(content) == "" || user.Name == "" {
			return
		}
		baseMetadata["msg_id"] = stringField(data, "MsgId", "msgId", "id")
		rt.Emit(domain.Event{
			Platform: domain.PlatformKuaishou, Source: relaySource, Kind: domain.KindMessage,
			Content: content, User: user, OccurredAt: now, Metadata: baseMetadata,
		})
	case typeName == "enterroom" || typeNumber == 1:
		rt.Emit(enterEvent(data, user, now, baseMetadata, domain.PlatformKuaishou, relaySource))
	case typeName == "follow" || typeName == "social" || typeNumber == 2:
		rt.Emit(domain.Event{
			Platform: domain.PlatformKuaishou, Source: relaySource, Kind: domain.KindInteraction,
			SourceID: "follow", Descriptor: "关注主播", Action: "关注了主播",
			User: user, Count: 1, OccurredAt: now, Metadata: baseMetadata,
		})
	case typeName == "like" || typeNumber == 4:
		count := intField(data, "Count", "count", "LikeCount", "likeCount")
		if count <= 0 {
			count = 1
		}
		baseMetadata["like_count"] = count
		rt.Emit(domain.Event{
			Platform: domain.PlatformKuaishou, Source: relaySource, Kind: domain.KindInteraction,
			SourceID: "like", Descriptor: "点赞直播间", Action: "点赞了直播间",
			User: user, Count: count, OccurredAt: now, Metadata: baseMetadata,
		})
	case typeName == "share" || typeNumber == 6:
		rt.Emit(domain.Event{
			Platform: domain.PlatformKuaishou, Source: relaySource, Kind: domain.KindInteraction,
			SourceID: "share", Descriptor: "分享直播间", Action: "分享了直播间",
			User: user, Count: 1, OccurredAt: now, Metadata: baseMetadata,
		})
	case typeName == "gift" || typeNumber == 5:
		s.emitRelayGift(data, user, now, baseMetadata, rt)
	case typeName == "fansclub" || typeName == "member" || typeNumber == 9:
		rt.Emit(enterEvent(data, user, now, baseMetadata, domain.PlatformKuaishou, relaySource))
		clubName := stringField(data, "ClubName", "clubName", "FansClubName", "fansClubName")
		if clubName == "" {
			if club, ok := toObject(valueAny(data, "FansClub", "fansClub")); ok {
				clubName = stringField(club, "ClubName", "clubName", "Name", "name")
			}
		}
		if clubName == "" {
			clubName = "粉丝团"
		}
		baseMetadata["fans_club"] = clubName
		role := domain.User{ID: user.ID, Name: user.Name, Avatar: user.Avatar, RoleLabel: clubName}
		rt.Emit(domain.Event{
			Platform: domain.PlatformKuaishou, Source: relaySource, Kind: domain.KindMembership,
			SourceID: "fans_club", Descriptor: clubName, Action: "粉丝团变更", Role: clubName,
			User: role, Count: 1, OccurredAt: now, Metadata: baseMetadata,
		})
	default:
		s.logger.Debug("kuaishou relay type unmapped", "type", typeNumber, "name", typeName)
	}
}

func (s *Source) emitRelayGift(data map[string]any, user domain.User, now time.Time, metadata map[string]any, rt source.Runtime) {
	if user.Name == "" {
		return
	}
	giftName := stringField(data, "GiftName", "giftName", "Name", "name", "Item", "item")
	giftID := stringField(data, "GiftId", "giftId", "GiftID", "gift_id")
	if giftID == "" {
		giftID = giftName
	}
	if giftID == "" {
		return
	}
	count := intField(data, "GiftCount", "giftCount", "ComboCount", "comboCount", "RepeatCount", "repeatCount", "Num", "num")
	if count <= 0 {
		count = 1
	}
	price := floatField(data, "Price", "price", "Amount", "amount")
	diamond := intField(data, "DiamondCount", "diamondCount")
	currency := stringField(data, "Currency", "currency")
	if currency == "" && price > 0 {
		currency = "CNY"
	}
	metadata["gift_id"] = giftID
	metadata["gift_name"] = giftName
	metadata["diamond_count"] = diamond
	metadata["msg_id"] = stringField(data, "MsgId", "msgId", "id")
	rt.Emit(domain.Event{
		Platform: domain.PlatformKuaishou, Source: relaySource, Kind: domain.KindGift,
		SourceID: "gift:" + giftID, Descriptor: giftName, Item: giftName, Action: "赠送礼物",
		User: user, Count: count, Amount: price, Currency: currency, OccurredAt: now, Metadata: metadata,
	})
}

func enterEvent(data map[string]any, user domain.User, now time.Time, metadata map[string]any, platform, sourceName string) domain.Event {
	sourceID := "enter:normal"
	role := ""
	if club, ok := toObject(valueAny(data, "FansClub", "fansClub", "User")); ok {
		if nested, ok := toObject(valueAny(club, "FansClub", "fansClub")); ok {
			club = nested
		}
		if stringField(club, "ClubName", "clubName", "Name", "name") != "" {
			sourceID = "enter:fans"
			role = "粉丝团"
		}
	}
	if clubName := stringField(data, "FansClubName", "fansClubName"); clubName != "" {
		sourceID = "enter:fans"
		role = clubName
	}
	event := domain.Event{
		Platform: platform, Source: sourceName, Kind: domain.KindEnter,
		SourceID: sourceID, Descriptor: role, Action: "进入直播间", Role: role,
		User: user, OccurredAt: now, Metadata: metadata,
	}
	if role == "" {
		event.Descriptor = "观众"
	}
	return event
}

func relayType(value any) (int, string) {
	switch v := value.(type) {
	case json.Number:
		n, _ := v.Int64()
		return int(n), ""
	case float64:
		return int(v), ""
	case int:
		return v, ""
	case string:
		trimmed := strings.TrimSpace(v)
		if number, err := strconv.Atoi(trimmed); err == nil {
			return number, ""
		}
		return 0, strings.ToLower(strings.ReplaceAll(strings.ReplaceAll(trimmed, "_", ""), " ", ""))
	default:
		return 0, ""
	}
}

func relayUser(data map[string]any) domain.User {
	user := domain.User{}
	if nested, ok := toObject(valueAny(data, "User", "user", "FromUser", "fromUser", "Sender", "sender")); ok {
		user.ID = stringField(nested, "Id", "id", "UserId", "userId", "SecUid", "secUid")
		user.Name = stringField(nested, "NickName", "nickName", "nickname", "UserName", "userName", "Name", "name")
		user.Avatar = stringField(nested, "Avatar", "avatar", "AvatarUrl", "avatarUrl", "HeadImg", "headImg")
		user.Level = intField(nested, "Level", "level", "PayLevel", "payLevel")
		if club, ok := toObject(valueAny(nested, "FansClub", "fansClub")); ok {
			clubName := stringField(club, "ClubName", "clubName", "Name", "name")
			clubLevel := intField(club, "Level", "level")
			if clubName != "" {
				user.RoleLabel = clubName
				if clubLevel > 0 {
					user.RoleLabel += " " + strconv.Itoa(clubLevel)
				}
			}
		}
	}
	if user.Name == "" {
		user.Name = stringField(data, "NickName", "nickName", "UserName", "userName", "Name", "name")
	}
	if user.ID == "" {
		user.ID = stringField(data, "UserId", "userId", "Uid", "uid")
	}
	if user.Avatar == "" {
		user.Avatar = stringField(data, "Avatar", "avatar", "AvatarUrl", "avatarUrl")
	}
	return user
}

func toObject(value any) (map[string]any, bool) {
	object, ok := value.(map[string]any)
	return object, ok && object != nil
}

func valueAny(object map[string]any, keys ...string) any {
	for _, key := range keys {
		if value, ok := object[key]; ok {
			return value
		}
	}
	for existingKey, value := range object {
		for _, key := range keys {
			if strings.EqualFold(existingKey, key) {
				return value
			}
		}
	}
	return nil
}

func stringField(object map[string]any, keys ...string) string {
	value := valueAny(object, keys...)
	switch v := value.(type) {
	case string:
		return strings.TrimSpace(v)
	case json.Number:
		return v.String()
	case float64:
		if math.Trunc(v) == v {
			return strconv.FormatInt(int64(v), 10)
		}
		return strconv.FormatFloat(v, 'f', -1, 64)
	case int:
		return strconv.Itoa(v)
	default:
		return ""
	}
}

func intField(object map[string]any, keys ...string) int {
	value := valueAny(object, keys...)
	switch v := value.(type) {
	case json.Number:
		n, _ := v.Int64()
		return int(n)
	case float64:
		return int(v)
	case int:
		return v
	case string:
		n, _ := strconv.Atoi(strings.TrimSpace(v))
		return n
	default:
		return 0
	}
}

func floatField(object map[string]any, keys ...string) float64 {
	value := valueAny(object, keys...)
	switch v := value.(type) {
	case json.Number:
		f, _ := v.Float64()
		return f
	case float64:
		return v
	case int:
		return float64(v)
	case string:
		f, _ := strconv.ParseFloat(strings.TrimSpace(v), 64)
		return f
	default:
		return 0
	}
}
