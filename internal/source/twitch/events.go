package twitch

import (
	"encoding/json"
	"strconv"
	"strings"
	"time"

	"github.com/ohmykreee/live-rechat/internal/domain"
)

type badge struct {
	SetID string `json:"set_id"`
	ID    string `json:"id"`
	Info  string `json:"info"`
}

type messageFragment struct {
	Type      string `json:"type"`
	Text      string `json:"text"`
	Cheermote *struct {
		Prefix string `json:"prefix"`
		Bits   int    `json:"bits"`
		Tier   int    `json:"tier"`
	} `json:"cheermote"`
	Emote *struct {
		ID string `json:"id"`
	} `json:"emote"`
	Mention *struct {
		UserID   string `json:"user_id"`
		UserName string `json:"user_name"`
	} `json:"mention"`
}

// EventSub chat payloads and IRC tags carry no avatar. Twitch exposes profile
// images only through the separate Helix users endpoint, which these input
// methods do not query, so User.Avatar stays empty.
type chatEvent struct {
	BroadcasterUserID    string           `json:"broadcaster_user_id"`
	BroadcasterUserLogin string           `json:"broadcaster_user_login"`
	ChatterUserID        string           `json:"chatter_user_id"`
	ChatterUserLogin     string           `json:"chatter_user_login"`
	ChatterUserName      string           `json:"chatter_user_name"`
	MessageID            string           `json:"message_id"`
	Message              chatEventMessage `json:"message"`
	MessageType          string           `json:"message_type"`
	Badges               []badge          `json:"badges"`
	Cheer                *struct {
		Bits int `json:"bits"`
	} `json:"cheer"`
	Color                       string `json:"color"`
	ChannelPointsCustomRewardID string `json:"channel_points_custom_reward_id"`
	SourceBroadcasterUserID     string `json:"source_broadcaster_user_id"`
	SourceBroadcasterUserLogin  string `json:"source_broadcaster_user_login"`
	SourceMessageID             string `json:"source_message_id"`
	IsSourceOnly                *bool  `json:"is_source_only"`
}

type chatEventMessage struct {
	Text      string            `json:"text"`
	Fragments []messageFragment `json:"fragments"`
}

type notificationEvent struct {
	ChatterUserID      string  `json:"chatter_user_id"`
	ChatterUserLogin   string  `json:"chatter_user_login"`
	ChatterUserName    string  `json:"chatter_user_name"`
	ChatterIsAnonymous bool    `json:"chatter_is_anonymous"`
	Color              string  `json:"color"`
	Badges             []badge `json:"badges"`
	SystemMessage      string  `json:"system_message"`
	MessageID          string  `json:"message_id"`
	Message            struct {
		Text string `json:"text"`
	} `json:"message"`
	NoticeType string `json:"notice_type"`
	Sub        *struct {
		SubTier        string `json:"sub_tier"`
		IsPrime        bool   `json:"is_prime"`
		DurationMonths int    `json:"duration_months"`
	} `json:"sub"`
	Resub *struct {
		CumulativeMonths int    `json:"cumulative_months"`
		DurationMonths   int    `json:"duration_months"`
		SubTier          string `json:"sub_tier"`
		IsPrime          bool   `json:"is_prime"`
		IsGift           bool   `json:"is_gift"`
		GifterUserName   string `json:"gifter_user_name"`
	} `json:"resub"`
	SubGift *struct {
		DurationMonths     int    `json:"duration_months"`
		RecipientUserID    string `json:"recipient_user_id"`
		RecipientUserName  string `json:"recipient_user_name"`
		RecipientUserLogin string `json:"recipient_user_login"`
		SubTier            string `json:"sub_tier"`
	} `json:"sub_gift"`
	CommunitySubGift *struct {
		ID      string `json:"id"`
		Total   int    `json:"total"`
		SubTier string `json:"sub_tier"`
	} `json:"community_sub_gift"`
	Raid *struct {
		UserID      string `json:"user_id"`
		UserName    string `json:"user_name"`
		UserLogin   string `json:"user_login"`
		ViewerCount int    `json:"viewer_count"`
	} `json:"raid"`
	Announcement *struct {
		Color string `json:"color"`
	} `json:"announcement"`
}

func eventsubEvents(subscriptionType string, raw json.RawMessage) []domain.Event {
	switch subscriptionType {
	case "channel.chat.message":
		var event chatEvent
		if err := json.Unmarshal(raw, &event); err != nil {
			return nil
		}
		return chatMessageEvents(event)
	case "channel.chat.notification":
		var event notificationEvent
		if err := json.Unmarshal(raw, &event); err != nil {
			return nil
		}
		return chatNotificationEvents(event)
	case "channel.follow":
		var event struct {
			UserID     string `json:"user_id"`
			UserLogin  string `json:"user_login"`
			UserName   string `json:"user_name"`
			FollowedAt string `json:"followed_at"`
		}
		if err := json.Unmarshal(raw, &event); err != nil || event.UserName == "" {
			return nil
		}
		metadata := map[string]any{"followed_at": event.FollowedAt}
		return []domain.Event{{
			Platform: domain.PlatformTwitch, Source: "eventsub", Kind: domain.KindInteraction,
			SourceID: "follow", Descriptor: "关注主播", Action: "关注了主播",
			User: domain.User{ID: event.UserID, Name: event.UserName}, Count: 1,
			OccurredAt: time.Now(), Metadata: metadata,
		}}
	case "channel.channel_points_custom_reward_redemption.add":
		var event struct {
			ID        string `json:"id"`
			UserID    string `json:"user_id"`
			UserLogin string `json:"user_login"`
			UserName  string `json:"user_name"`
			UserInput string `json:"user_input"`
			Status    string `json:"status"`
			Reward    struct {
				ID    string `json:"id"`
				Title string `json:"title"`
				Cost  int    `json:"cost"`
			} `json:"reward"`
		}
		if err := json.Unmarshal(raw, &event); err != nil || event.UserName == "" {
			return nil
		}
		title := strings.TrimSpace(event.Reward.Title)
		if title == "" {
			title = "频道点数奖励"
		}
		return []domain.Event{{
			Platform: domain.PlatformTwitch, Source: "eventsub", Kind: domain.KindInteraction,
			SourceID: "channel_points", Descriptor: title, Item: title, Action: "兑换了频道点数奖励",
			Content: event.UserInput, Count: 1,
			User: domain.User{ID: event.UserID, Name: event.UserName}, OccurredAt: time.Now(),
			Metadata: map[string]any{
				"redemption_id": event.ID, "reward_id": event.Reward.ID,
				"reward_cost": event.Reward.Cost, "status": event.Status,
			},
		}}
	default:
		return nil
	}
}

func chatMessageEvents(event chatEvent) []domain.Event {
	user := domain.User{
		ID:        event.ChatterUserID,
		Name:      event.ChatterUserName,
		RoleLabel: badgeLabel(event.Badges),
	}
	if user.Name == "" {
		user.Name = event.ChatterUserLogin
	}
	content := cleanMessageText(event.Message.Text)
	metadata := map[string]any{
		"message_id":   event.MessageID,
		"message_type": event.MessageType,
		"color":        event.Color,
	}
	if badges := badgeTags(event.Badges); len(badges) > 0 {
		metadata["badges"] = badges
	}
	if event.SourceBroadcasterUserLogin != "" {
		metadata["shared_chat_source"] = event.SourceBroadcasterUserLogin
	}
	bits := 0
	if event.Cheer != nil {
		bits = event.Cheer.Bits
	}
	if bits == 0 {
		for _, fragment := range event.Message.Fragments {
			if fragment.Cheermote != nil {
				bits += fragment.Cheermote.Bits
			}
		}
	}
	if bits > 0 {
		metadata["bits"] = bits
		return []domain.Event{{
			Platform: domain.PlatformTwitch, Source: "eventsub", Kind: domain.KindGift,
			SourceID: "bits", Descriptor: "Bits", Item: "Bits", Action: "送出 Bits",
			Content: content, User: user, Count: bits, OccurredAt: time.Now(), Metadata: metadata,
		}}
	}
	if content == "" {
		return nil
	}
	return []domain.Event{{
		Platform: domain.PlatformTwitch, Source: "eventsub", Kind: domain.KindMessage,
		Content: content, User: user, OccurredAt: time.Now(), Metadata: metadata,
	}}
}

func chatNotificationEvents(event notificationEvent) []domain.Event {
	user := domain.User{
		ID:        event.ChatterUserID,
		Name:      event.ChatterUserName,
		RoleLabel: badgeLabel(event.Badges),
	}
	if user.Name == "" {
		user.Name = event.ChatterUserLogin
	}
	if event.ChatterIsAnonymous && user.Name == "" {
		user.Name = "匿名观众"
	}
	metadata := map[string]any{"message_id": event.MessageID, "notice_type": event.NoticeType}
	if event.Color != "" {
		metadata["color"] = event.Color
	}
	now := time.Now()
	switch event.NoticeType {
	case "sub", "resub":
		role := "会员"
		count := 1
		sourceID := "subscription"
		if event.NoticeType == "resub" {
			sourceID = "subscription:resub"
		}
		content := cleanMessageText(event.Message.Text)
		if content == "" {
			content = event.SystemMessage
		}
		if event.Resub != nil {
			count = event.Resub.CumulativeMonths
			if count <= 0 {
				count = event.Resub.DurationMonths
			}
			if event.Resub.SubTier != "" {
				metadata["tier"] = event.Resub.SubTier
			}
			if event.Resub.IsPrime {
				role = "Prime 会员"
			}
		}
		if event.Sub != nil {
			count = event.Sub.DurationMonths
			if count <= 0 {
				count = 1
			}
			if event.Sub.SubTier != "" {
				metadata["tier"] = event.Sub.SubTier
			}
			if event.Sub.IsPrime {
				role = "Prime 会员"
			}
			content = event.SystemMessage
		}
		if count <= 0 {
			count = 1
		}
		return []domain.Event{{
			Platform: domain.PlatformTwitch, Source: "eventsub", Kind: domain.KindMembership,
			SourceID: sourceID, Descriptor: role, Action: "订阅了频道", Content: content,
			Role: role, User: user, Count: count, OccurredAt: now, Metadata: metadata,
		}}
	case "sub_gift":
		count := 1
		role := "会员"
		if event.SubGift != nil {
			if event.SubGift.SubTier != "" {
				metadata["tier"] = event.SubGift.SubTier
			}
			metadata["recipient"] = event.SubGift.RecipientUserName
			metadata["recipient_id"] = event.SubGift.RecipientUserID
		}
		return []domain.Event{{
			Platform: domain.PlatformTwitch, Source: "eventsub", Kind: domain.KindMembership,
			SourceID: "subscription:gift", Descriptor: role, Action: "赠送了订阅",
			Content: event.SystemMessage, Role: role, User: user, Count: count,
			OccurredAt: now, Metadata: metadata,
		}}
	case "community_sub_gift":
		count := 1
		if event.CommunitySubGift != nil && event.CommunitySubGift.Total > 0 {
			count = event.CommunitySubGift.Total
		}
		return []domain.Event{{
			Platform: domain.PlatformTwitch, Source: "eventsub", Kind: domain.KindMembership,
			SourceID: "subscription:gift", Descriptor: "会员", Action: "赠送了订阅",
			Content: event.SystemMessage, Role: "会员", User: user, Count: count,
			OccurredAt: now, Metadata: metadata,
		}}
	case "raid":
		count := 0
		if event.Raid != nil {
			count = event.Raid.ViewerCount
			if event.Raid.UserName != "" {
				user.Name = event.Raid.UserName
			}
			if event.Raid.UserID != "" {
				user.ID = event.Raid.UserID
			}
		}
		return []domain.Event{{
			Platform: domain.PlatformTwitch, Source: "eventsub", Kind: domain.KindInteraction,
			SourceID: "raid", Descriptor: "突袭", Action: "带着观众突袭了直播间",
			Content: event.SystemMessage, User: user, Count: count,
			OccurredAt: now, Metadata: metadata,
		}}
	case "announcement":
		content := cleanMessageText(event.Message.Text)
		if content == "" {
			content = event.SystemMessage
		}
		if content == "" {
			return nil
		}
		return []domain.Event{{
			Platform: domain.PlatformTwitch, Source: "eventsub", Kind: domain.KindMessage,
			SourceID: "announcement", Descriptor: "公告", Content: content,
			User: user, OccurredAt: now, Metadata: metadata,
		}}
	default:
		return nil
	}
}

// ircEvents converts one parsed IRC line into normalized events.
func ircEvents(message ircMessage) []domain.Event {
	tags := message.Tags
	now := ircTime(tags["tmi-sent-ts"])
	user := domain.User{
		ID:        firstNonEmpty(tags["user-id"], nickFromPrefix(message.Prefix)),
		Name:      firstNonEmpty(tags["display-name"], nickFromPrefix(message.Prefix)),
		RoleLabel: ircBadgeLabel(tags),
	}
	metadata := map[string]any{}
	if id := tags["id"]; id != "" {
		metadata["message_id"] = id
	}
	if color := tags["color"]; color != "" {
		metadata["color"] = color
	}
	if room := tags["room-id"]; room != "" {
		metadata["room_id"] = room
	}
	switch message.Command {
	case "PRIVMSG":
		content := cleanMessageText(message.Trailing)
		bits, _ := strconv.Atoi(tags["bits"])
		if bits > 0 {
			metadata["bits"] = bits
			return []domain.Event{{
				Platform: domain.PlatformTwitch, Source: "irc", Kind: domain.KindGift,
				SourceID: "bits", Descriptor: "Bits", Item: "Bits", Action: "送出 Bits",
				Content: content, User: user, Count: bits, OccurredAt: now, Metadata: metadata,
			}}
		}
		if content == "" {
			return nil
		}
		return []domain.Event{{
			Platform: domain.PlatformTwitch, Source: "irc", Kind: domain.KindMessage,
			Content: content, User: user, OccurredAt: now, Metadata: metadata,
		}}
	case "USERNOTICE":
		msgID := tags["msg-id"]
		metadata["notice_type"] = msgID
		metadata["system_message"] = tags["system-msg"]
		content := cleanMessageText(message.Trailing)
		switch msgID {
		case "sub", "resub":
			count := atoiOr(tags["msg-param-cumulative-months"], atoiOr(tags["msg-param-months"], 1))
			role := ircSubRole(tags)
			sourceID := "subscription"
			if msgID == "resub" {
				sourceID = "subscription:resub"
			}
			if content == "" {
				content = tags["system-msg"]
			}
			return []domain.Event{{
				Platform: domain.PlatformTwitch, Source: "irc", Kind: domain.KindMembership,
				SourceID: sourceID, Descriptor: role, Action: "订阅了频道", Content: content,
				Role: role, User: user, Count: count, OccurredAt: now, Metadata: metadata,
			}}
		case "subgift":
			role := ircSubRole(tags)
			metadata["recipient"] = tags["msg-param-recipient-display-name"]
			metadata["recipient_id"] = tags["msg-param-recipient-id"]
			return []domain.Event{{
				Platform: domain.PlatformTwitch, Source: "irc", Kind: domain.KindMembership,
				SourceID: "subscription:gift", Descriptor: role, Action: "赠送了订阅",
				Content: tags["system-msg"], Role: role, User: user, Count: 1,
				OccurredAt: now, Metadata: metadata,
			}}
		case "giftpaidupgrade", "anongiftpaidupgrade":
			role := ircSubRole(tags)
			return []domain.Event{{
				Platform: domain.PlatformTwitch, Source: "irc", Kind: domain.KindMembership,
				SourceID: "subscription:upgrade", Descriptor: role, Action: "升级了订阅",
				Content: tags["system-msg"], Role: role, User: user, Count: 1,
				OccurredAt: now, Metadata: metadata,
			}}
		case "submysterygift":
			count := atoiOr(tags["msg-param-mass-gift-count"], 1)
			return []domain.Event{{
				Platform: domain.PlatformTwitch, Source: "irc", Kind: domain.KindMembership,
				SourceID: "subscription:gift", Descriptor: "会员", Action: "赠送了订阅",
				Content: tags["system-msg"], Role: "会员", User: user, Count: count,
				OccurredAt: now, Metadata: metadata,
			}}
		case "raid":
			count := atoiOr(tags["msg-param-viewerCount"], 0)
			return []domain.Event{{
				Platform: domain.PlatformTwitch, Source: "irc", Kind: domain.KindInteraction,
				SourceID: "raid", Descriptor: "突袭", Action: "带着观众突袭了直播间",
				Content: tags["system-msg"], User: user, Count: count,
				OccurredAt: now, Metadata: metadata,
			}}
		case "announcement":
			if content == "" {
				content = tags["system-msg"]
			}
			return []domain.Event{{
				Platform: domain.PlatformTwitch, Source: "irc", Kind: domain.KindMessage,
				SourceID: "announcement", Descriptor: "公告", Content: content,
				User: user, OccurredAt: now, Metadata: metadata,
			}}
		default:
			return nil
		}
	default:
		return nil
	}
}

func badgeLabel(badges []badge) string {
	parts := []string{}
	add := func(label string) {
		for _, existing := range parts {
			if existing == label {
				return
			}
		}
		parts = append(parts, label)
	}
	for _, item := range badges {
		switch item.SetID {
		case "broadcaster":
			add("主播")
		case "moderator":
			add("房管")
		case "vip":
			add("VIP")
		case "subscriber":
			label := "会员"
			if item.Info != "" && item.Info != "0" {
				label = "会员 " + monthsLabel(item.Info)
			}
			add(label)
		case "premium":
			add("Prime")
		}
	}
	return strings.Join(parts, " · ")
}

func badgeTags(badges []badge) []string {
	out := make([]string, 0, len(badges))
	for _, item := range badges {
		if item.SetID == "" {
			continue
		}
		value := item.SetID + "/" + item.ID
		if item.Info != "" {
			value += "/" + item.Info
		}
		out = append(out, value)
	}
	return out
}

func monthsLabel(raw string) string {
	months, err := strconv.Atoi(raw)
	if err != nil || months <= 0 {
		return ""
	}
	return strconv.Itoa(months) + " 个月"
}

func ircBadgeLabel(tags map[string]string) string {
	badgesTag := tags["badges"]
	if badgesTag == "" {
		return ""
	}
	info := map[string]string{}
	for _, part := range strings.Split(tags["badge-info"], ",") {
		keyValue := strings.SplitN(part, "/", 2)
		if len(keyValue) == 2 {
			info[keyValue[0]] = keyValue[1]
		}
	}
	parts := []string{}
	for _, part := range strings.Split(badgesTag, ",") {
		segments := strings.Split(part, "/")
		if len(segments) == 0 {
			continue
		}
		switch segments[0] {
		case "broadcaster":
			parts = appendUnique(parts, "主播")
		case "moderator":
			parts = appendUnique(parts, "房管")
		case "vip":
			parts = appendUnique(parts, "VIP")
		case "subscriber":
			label := "会员"
			if months := monthsLabel(info["subscriber"]); months != "" {
				label = "会员 " + months
			}
			parts = appendUnique(parts, label)
		case "premium":
			parts = appendUnique(parts, "Prime")
		}
	}
	return strings.Join(parts, " · ")
}

func appendUnique(list []string, value string) []string {
	if value == "" {
		return list
	}
	for _, existing := range list {
		if existing == value {
			return list
		}
	}
	return append(list, value)
}

func ircSubRole(tags map[string]string) string {
	if strings.EqualFold(tags["msg-param-sub-plan"], "Prime") {
		return "Prime 会员"
	}
	return "会员"
}

func ircTime(raw string) time.Time {
	millis, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
	if err != nil || millis <= 0 {
		return time.Now()
	}
	return time.UnixMilli(millis)
}

func atoiOr(raw string, fallback int) int {
	value, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil {
		return fallback
	}
	return value
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}

// cleanMessageText removes the IRC action wrapper used by /me messages.
func cleanMessageText(text string) string {
	text = strings.TrimSpace(text)
	text = strings.TrimPrefix(text, "\u0001ACTION ")
	text = strings.TrimSuffix(text, "\u0001")
	return strings.TrimSpace(text)
}
