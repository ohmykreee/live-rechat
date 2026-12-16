package kuaishou

import (
	"strings"
	"time"

	"google.golang.org/protobuf/encoding/protowire"

	"github.com/ohmykreee/live-rechat/internal/domain"
	"github.com/ohmykreee/live-rechat/internal/source"
)

type companionAuthorComment struct {
	ID      string
	User    userInfo
	Content string
}

type companionAuthorLike struct {
	ID   string
	User userInfo
}

type companionAuthorGift struct {
	ID         string
	User       userInfo
	GiftID     string
	ComboID    string
	Count      int
	Cumulative int
}

type companionAuthorUserEvent struct {
	ID                 string
	User               userInfo
	ThirdPartyPlatform uint64
}

type companionAuthorFeed struct {
	Comments  []companionAuthorComment
	Likes     []companionAuthorLike
	Gifts     []companionAuthorGift
	Shares    []companionAuthorUserEvent
	Follows   []companionAuthorUserEvent
	Enters    []companionAuthorUserEvent
	LikeCount int
}

func decodeCompanionAuthorFeed(data []byte) (companionAuthorFeed, error) {
	var feed companionAuthorFeed
	err := walkFields(data, func(number protowire.Number, typ protowire.Type, varint uint64, raw []byte) error {
		switch number {
		case 1:
			if typ == protowire.BytesType {
				feed.Comments = append(feed.Comments, decodeCompanionAuthorComment(raw))
			}
		case 2:
			if typ == protowire.BytesType {
				feed.Likes = append(feed.Likes, decodeCompanionAuthorLike(raw))
			}
		case 4:
			if typ == protowire.BytesType {
				feed.Gifts = append(feed.Gifts, decodeCompanionAuthorGift(raw))
			}
		case 7:
			if typ == protowire.VarintType {
				feed.LikeCount = int(varint)
			}
		case 22:
			if typ == protowire.BytesType {
				feed.Shares = append(feed.Shares, decodeCompanionAuthorUserEvent(raw))
			}
		case 27:
			if typ == protowire.BytesType {
				feed.Follows = append(feed.Follows, decodeCompanionAuthorUserEvent(raw))
			}
		case 28:
			if typ == protowire.BytesType {
				feed.Enters = append(feed.Enters, decodeCompanionAuthorUserEvent(raw))
			}
		}
		return nil
	})
	return feed, err
}

func decodeCompanionAuthorComment(data []byte) companionAuthorComment {
	var item companionAuthorComment
	_ = walkFields(data, func(number protowire.Number, typ protowire.Type, _ uint64, raw []byte) error {
		if typ != protowire.BytesType {
			return nil
		}
		switch number {
		case 1:
			item.ID = string(raw)
		case 2:
			item.User = decodeUserInfo(raw)
		case 4:
			item.Content = string(raw)
		}
		return nil
	})
	return item
}

func decodeCompanionAuthorLike(data []byte) companionAuthorLike {
	var item companionAuthorLike
	_ = walkFields(data, func(number protowire.Number, typ protowire.Type, _ uint64, raw []byte) error {
		if typ != protowire.BytesType {
			return nil
		}
		switch number {
		case 1:
			item.ID = string(raw)
		case 2:
			item.User = decodeUserInfo(raw)
		}
		return nil
	})
	return item
}

func decodeCompanionAuthorGift(data []byte) companionAuthorGift {
	var item companionAuthorGift
	_ = walkFields(data, func(number protowire.Number, typ protowire.Type, varint uint64, raw []byte) error {
		switch number {
		case 1:
			if typ == protowire.BytesType {
				item.ID = string(raw)
			}
		case 2:
			if typ == protowire.BytesType {
				item.User = decodeUserInfo(raw)
			}
		case 4:
			if typ == protowire.BytesType {
				item.GiftID = string(raw)
			}
		case 6:
			if typ == protowire.BytesType {
				item.ComboID = string(raw)
			}
		case 7:
			if typ == protowire.VarintType {
				item.Count = int(varint)
			}
		case 8:
			if typ == protowire.VarintType {
				item.Cumulative = int(varint)
			}
		}
		return nil
	})
	return item
}

func decodeCompanionAuthorUserEvent(data []byte) companionAuthorUserEvent {
	var item companionAuthorUserEvent
	_ = walkFields(data, func(number protowire.Number, typ protowire.Type, varint uint64, raw []byte) error {
		switch number {
		case 1:
			if typ == protowire.BytesType {
				item.ID = string(raw)
			}
		case 2:
			if typ == protowire.BytesType {
				item.User = decodeUserInfo(raw)
			}
		case 4:
			if typ == protowire.VarintType {
				item.ThirdPartyPlatform = varint
			}
		}
		return nil
	})
	return item
}

func (s *Source) emitCompanionAuthorFeed(feed companionAuthorFeed, rt source.Runtime) {
	now := time.Now()
	for _, comment := range feed.Comments {
		if strings.TrimSpace(comment.Content) == "" {
			continue
		}
		if comment.ID != "" && s.companionDuplicate("inject-comment", comment.ID) {
			continue
		}
		user := toUser(comment.User)
		metadata := map[string]any{"companion": true, "companion_inject": true, "comment_id": comment.ID}
		if identityNotice(comment.Content) {
			rt.Emit(domain.Event{
				Platform: domain.PlatformKuaishou, Source: companionSource, Kind: domain.KindMembership,
				SourceID: "fans_club", Descriptor: "粉丝团", Action: "粉丝团变更", Role: "粉丝团",
				User: user, Count: 1, OccurredAt: now, Metadata: metadata,
			})
			continue
		}
		rt.Emit(domain.Event{
			Platform: domain.PlatformKuaishou, Source: companionSource, Kind: domain.KindMessage,
			Content: comment.Content, User: user, OccurredAt: now, Metadata: metadata,
		})
	}
	for index, gift := range feed.Gifts {
		user := toUser(gift.User)
		if gift.GiftID == "" {
			continue
		}
		count := gift.Count
		if gift.ComboID != "" && gift.Cumulative > 0 {
			if s.companionInjectCombos == nil {
				s.companionInjectCombos = map[string]companionComboState{}
			}
			key := user.ID + ":" + gift.GiftID + ":" + gift.ComboID
			delta := observeCompanionCombo(s.companionInjectCombos, key, gift.Cumulative, now)
			pruneCompanionCombos(s.companionInjectCombos, now, companionComboTTL, companionComboCap, key)
			if delta <= 0 {
				continue
			}
			count = delta
		}
		if count <= 0 {
			count = 1
		}
		metadata := map[string]any{
			"companion": true, "companion_inject": true, "frame_gift_index": index,
			"gift_id": gift.GiftID, "combo_id": gift.ComboID, "cumulative": gift.Cumulative,
		}
		s.emitCompanionGiftEvent(user, gift.GiftID, "", count, metadata, rt)
	}
	for _, like := range feed.Likes {
		user := toUser(like.User)
		if user.Name == "" && user.ID == "" {
			continue
		}
		count := 1
		if len(feed.Likes) == 1 && feed.LikeCount > 0 {
			count = feed.LikeCount
		}
		rt.Emit(domain.Event{
			Platform: domain.PlatformKuaishou, Source: companionSource, Kind: domain.KindInteraction,
			SourceID: "like", Descriptor: "点赞直播间", Action: "点赞了直播间",
			User: user, Count: count, OccurredAt: now,
			Metadata: map[string]any{"companion": true, "companion_inject": true, "like_id": like.ID},
		})
	}
	for _, share := range feed.Shares {
		user := toUser(share.User)
		rt.Emit(domain.Event{
			Platform: domain.PlatformKuaishou, Source: companionSource, Kind: domain.KindInteraction,
			SourceID: "share", Descriptor: "分享直播间", Action: "分享了直播间",
			User: user, Count: 1, OccurredAt: now,
			Metadata: map[string]any{"companion": true, "companion_inject": true, "share_id": share.ID, "third_party_platform": share.ThirdPartyPlatform},
		})
	}
	for _, follow := range feed.Follows {
		rt.Emit(domain.Event{
			Platform: domain.PlatformKuaishou, Source: companionSource, Kind: domain.KindInteraction,
			SourceID: "follow", Descriptor: "关注主播", Action: "关注了主播",
			User: toUser(follow.User), Count: 1, OccurredAt: now,
			Metadata: map[string]any{"companion": true, "companion_inject": true, "follow_id": follow.ID},
		})
	}
	for _, enter := range feed.Enters {
		rt.Emit(domain.Event{
			Platform: domain.PlatformKuaishou, Source: companionSource, Kind: domain.KindEnter,
			SourceID: "enter:normal", Descriptor: "观众", Action: "进入直播间",
			User: toUser(enter.User), OccurredAt: now,
			Metadata: map[string]any{"companion": true, "companion_inject": true, "enter_id": enter.ID},
		})
	}
}
