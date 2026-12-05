package kuaishou

import (
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/ohmykreee/live-rechat/internal/domain"
	"github.com/ohmykreee/live-rechat/internal/source"
)

const directSource = "web"

func (s *Source) emitFeed(rt source.Runtime, feed feedPush) {
	s.emitWatchingStats(rt, feed.DisplayWatchingCount)
	now := time.Now()
	common := map[string]any{
		"watching_count": feed.DisplayWatchingCount,
		"like_count":     feed.DisplayLikeCount,
	}
	for _, comment := range feed.Comments {
		if strings.TrimSpace(comment.Content) == "" || comment.User.UserName == "" {
			continue
		}
		metadata := cloneMeta(common)
		metadata["comment_id"] = comment.ID
		metadata["platform_color"] = comment.Color
		event := domain.Event{
			Platform:   domain.PlatformKuaishou,
			Source:     directSource,
			Kind:       domain.KindMessage,
			Content:    comment.Content,
			User:       toUser(comment.User),
			OccurredAt: now,
			Metadata:   metadata,
		}
		rt.Emit(event)
	}
	for _, like := range feed.Likes {
		if like.User.UserName == "" {
			continue
		}
		metadata := cloneMeta(common)
		metadata["like_feed_id"] = like.ID
		rt.Emit(domain.Event{
			Platform:   domain.PlatformKuaishou,
			Source:     directSource,
			Kind:       domain.KindInteraction,
			SourceID:   "like",
			Descriptor: "点赞直播间",
			Action:     "点赞了直播间",
			Count:      1,
			User:       toUser(like.User),
			OccurredAt: now,
			Metadata:   metadata,
		})
	}
	for _, share := range feed.Shares {
		if share.User.UserName == "" {
			continue
		}
		metadata := cloneMeta(common)
		metadata["share_id"] = share.ID
		metadata["third_party_platform"] = share.ThirdPartyPlatform
		rt.Emit(domain.Event{
			Platform:   domain.PlatformKuaishou,
			Source:     directSource,
			Kind:       domain.KindInteraction,
			SourceID:   "share",
			Descriptor: "分享直播间",
			Action:     "分享了直播间",
			Count:      1,
			User:       toUser(share.User),
			OccurredAt: now,
			Metadata:   metadata,
		})
	}
	for _, gift := range feed.Gifts {
		if gift.User.UserName == "" {
			continue
		}
		count := int(gift.ComboCount)
		if count <= 0 {
			count = int(gift.BatchSize)
		}
		if count <= 0 {
			count = 1
		}
		info, known := s.gifts.get(gift.GiftID)
		item := info.Name
		amount := 0.0
		if info.UnitPrice > 0 {
			// Kuaishou web prices are in Kuaishou coins; 10 coins = 1 CNY.
			amount = float64(info.UnitPrice) * float64(count) / 10
		}
		metadata := cloneMeta(common)
		metadata["gift_id"] = strconv.FormatUint(gift.GiftID, 10)
		metadata["gift_name"] = item
		metadata["unit_price_coin"] = info.UnitPrice
		metadata["gift_feed_id"] = gift.ID
		metadata["merge_key"] = gift.MergeKey
		metadata["gift_icon"] = info.IconURL
		if !known {
			metadata["gift_lookup"] = "unknown"
		}
		event := domain.Event{
			Platform:   domain.PlatformKuaishou,
			Source:     directSource,
			Kind:       domain.KindGift,
			SourceID:   "gift:" + strconv.FormatUint(gift.GiftID, 10),
			Descriptor: item,
			Item:       item,
			Action:     "赠送礼物",
			User:       toUser(gift.User),
			Count:      count,
			Amount:     amount,
			Currency:   "CNY",
			OccurredAt: now,
			Metadata:   metadata,
		}
		rt.Emit(event)
	}
	for _, notice := range feed.SystemNotices {
		if !identityNotice(notice.Content) || notice.User.UserName == "" {
			continue
		}
		metadata := cloneMeta(common)
		metadata["notice_id"] = notice.ID
		metadata["platform_text"] = notice.Content
		rt.Emit(domain.Event{
			Platform:   domain.PlatformKuaishou,
			Source:     directSource,
			Kind:       domain.KindMembership,
			SourceID:   "fans_club",
			Descriptor: "粉丝团",
			Action:     "粉丝团变更",
			Role:       "粉丝团",
			User:       toUser(notice.User),
			Count:      1,
			OccurredAt: now,
			Metadata:   metadata,
		})
	}
}

func (s *Source) emitWatching(rt source.Runtime, list watchingList) {
	s.emitWatchingStats(rt, list.DisplayWatchingCount)
	limit := 50
	for index, watched := range list.Users {
		if index >= limit {
			break
		}
		if watched.Offline || watched.User.UserName == "" {
			continue
		}
		event := domain.Event{
			Platform:   domain.PlatformKuaishou,
			Source:     directSource,
			Kind:       domain.KindEnter,
			SourceID:   "enter:normal",
			Descriptor: "观众",
			Action:     "进入直播间",
			User:       toUser(watched.User),
			OccurredAt: time.Now(),
			Metadata: map[string]any{
				"presence_snapshot": true,
				"watching_count":    list.DisplayWatchingCount,
			},
		}
		if watched.Tuhao {
			event.Metadata["local_tycoon"] = true
		}
		rt.Emit(event)
	}
}

// emitWatchingStats publishes the platform-provided viewer count without
// creating a message or mapping.
func (s *Source) emitWatchingStats(rt source.Runtime, display string) {
	text := strings.TrimSpace(display)
	if text == "" {
		return
	}
	online, _ := strconv.Atoi(text)
	rt.Emit(domain.Event{
		Platform:   domain.PlatformKuaishou,
		Source:     directSource,
		OccurredAt: time.Now(),
		Room: &domain.RoomStats{
			Online: online,
			Text:   text,
			Metric: domain.RoomMetricWatching,
		},
	})
}

func toUser(info userInfo) domain.User {
	return domain.User{
		ID:     info.PrincipalID,
		Name:   info.UserName,
		Avatar: info.HeadURL,
	}
}

func cloneMeta(input map[string]any) map[string]any {
	out := make(map[string]any, len(input)+8)
	for key, value := range input {
		out[key] = value
	}
	return out
}

var identityNoticePattern = regexp.MustCompile(`(加入|开通|升级|续费|成为).{0,12}(粉丝团|守护|贵族|会员)`)

func identityNotice(content string) bool {
	return identityNoticePattern.MatchString(content)
}
