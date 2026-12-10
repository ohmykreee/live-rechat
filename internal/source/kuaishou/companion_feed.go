package kuaishou

import (
	"strings"
	"time"

	"github.com/ohmykreee/live-rechat/internal/domain"
	"github.com/ohmykreee/live-rechat/internal/source"
)

// handleCompanionFeed parses the author-side feed pushes the live companion
// writes to its native log. This is the non-injection path: the log already
// contains the decoded JSON payload, so no debugger or WebSocket client is
// needed.
func (s *Source) handleCompanionFeed(payload string, rt source.Runtime) {
	if strings.TrimSpace(payload) == "" {
		return
	}
	var feed map[string]any
	if err := decodeJSON(payload, &feed); err != nil {
		s.logger.Debug("companion feed log parse failed", "error", err)
		return
	}
	for _, row := range companionFeedRows(feed, "comment_feeds", "commentFeeds") {
		s.emitCompanionComment(row, rt)
	}
	for _, row := range companionFeedRows(feed, "gift_feeds", "giftFeeds") {
		s.emitCompanionGift(row, rt)
	}
	for _, row := range companionFeedRows(feed, "like_feeds", "likeFeeds") {
		s.emitCompanionFeedInteraction(row, "like", rt)
	}
	for _, row := range companionFeedRows(feed, "share_feeds", "shareFeeds") {
		s.emitCompanionFeedInteraction(row, "share", rt)
	}
	for _, row := range companionFeedRows(feed, "follow_author_feed", "followAuthorFeed") {
		s.emitCompanionFeedInteraction(row, "follow", rt)
	}
	for _, row := range companionFeedRows(feed, "enter_room_feed", "enterRoomFeed") {
		s.emitCompanionFeedInteraction(row, "enter", rt)
	}
	for _, row := range companionFeedRows(feed, "fans_group_join_feed", "fansGroupJoinFeed") {
		s.emitCompanionFanClubJoin(row, rt)
	}
}

// emitCompanionFanClubJoin turns the author-side fan club join signal into a
// membership event. The signal arrives on its own action feed, not in the
// regular feed push, and carries no text the app can rely on.
func (s *Source) emitCompanionFanClubJoin(row map[string]any, rt source.Runtime) {
	if row == nil {
		return
	}
	user := companionUser(row)
	if user.ID == "" && user.Name == "" {
		return
	}
	id := companionID(valueAny(row, "id", "behavior_id", "behaviorId"))
	if id != "" && s.companionDuplicate("fans-group", id) {
		return
	}
	metadata := map[string]any{"companion": true, "companion_log": true}
	if id != "" {
		metadata["message_id"] = id
	}
	if joinSource := intField(row, "join_source", "joinSource"); joinSource > 0 {
		metadata["join_source"] = joinSource
	}
	if state, ok := toObject(valueAny(row, "user_state", "userState")); ok {
		if level := intField(state, "fans_group_intimacy_level", "fansGroupIntimacyLevel"); level > 0 {
			metadata["intimacy_level"] = level
		}
	}
	rt.Emit(domain.Event{
		Platform: domain.PlatformKuaishou, Source: companionSource, Kind: domain.KindMembership,
		SourceID: "fans_club", Descriptor: "粉丝团", Action: "加入粉丝团",
		Role: "粉丝团", User: user, Count: 1, OccurredAt: time.Now(), Metadata: metadata,
	})
}

func companionFeedRows(feed map[string]any, keys ...string) []map[string]any {
	value := valueAny(feed, keys...)
	switch rows := value.(type) {
	case []any:
		out := make([]map[string]any, 0, len(rows))
		for _, row := range rows {
			if object, ok := toObject(row); ok {
				out = append(out, object)
			}
		}
		return out
	case map[string]any:
		if rows != nil {
			return []map[string]any{rows}
		}
	}
	return nil
}

func (s *Source) emitCompanionFeedInteraction(row map[string]any, kind string, rt source.Runtime) {
	if row == nil {
		return
	}
	user := companionUser(row)
	if user.ID == "" && user.Name == "" {
		return
	}
	id := companionID(valueAny(row, "id", "behavior_id", "behaviorId"))
	if id != "" && s.companionDuplicate("feed-"+kind, id) {
		return
	}
	count := 1
	if kind == "like" {
		if value := intField(row, "like_count", "likeCount", "count"); value > 0 {
			count = value
		}
	}
	metadata := map[string]any{"companion": true, "companion_log": true}
	if id != "" {
		metadata["message_id"] = id
	}
	if kind == "share" {
		if platform := intField(row, "third_party_platform", "thirdPartyPlatform"); platform > 0 {
			metadata["third_party_platform"] = platform
		}
	}
	now := time.Now()
	switch kind {
	case "like":
		rt.Emit(domain.Event{
			Platform: domain.PlatformKuaishou, Source: companionSource, Kind: domain.KindInteraction,
			SourceID: "like", Descriptor: "点赞直播间", Action: "点赞了直播间",
			User: user, Count: count, OccurredAt: now, Metadata: metadata,
		})
	case "share":
		rt.Emit(domain.Event{
			Platform: domain.PlatformKuaishou, Source: companionSource, Kind: domain.KindInteraction,
			SourceID: "share", Descriptor: "分享直播间", Action: "分享了直播间",
			User: user, Count: count, OccurredAt: now, Metadata: metadata,
		})
	case "follow":
		rt.Emit(domain.Event{
			Platform: domain.PlatformKuaishou, Source: companionSource, Kind: domain.KindInteraction,
			SourceID: "follow", Descriptor: "关注主播", Action: "关注了主播",
			User: user, Count: count, OccurredAt: now, Metadata: metadata,
		})
	case "enter":
		sourceID, descriptor := "enter:normal", "观众"
		role := ""
		if fanClub, level := companionFanClubState(row); fanClub {
			sourceID, descriptor, role = "enter:fans", "粉丝团", "粉丝团"
			if level > 0 {
				metadata["intimacy_level"] = level
			}
		}
		rt.Emit(domain.Event{
			Platform: domain.PlatformKuaishou, Source: companionSource, Kind: domain.KindEnter,
			SourceID: sourceID, Descriptor: descriptor, Action: "进入直播间", Role: role,
			User: user, Count: count, OccurredAt: now, Metadata: metadata,
		})
	}
}

// companionFanClubState reports whether the sender carries the fan club badge
// and its intimacy level. Enter rows keep the badge in sender_state, either as
// the intimacy level fields or as a fansGroup segment.
func companionFanClubState(row map[string]any) (bool, int) {
	state, ok := toObject(valueAny(row, "sender_state", "senderState"))
	if !ok {
		state, ok = toObject(valueAny(row, "user_state", "userState"))
	}
	if !ok {
		return false, 0
	}
	level := intField(state, "fans_group_intimacy_level", "fansGroupIntimacyLevel")
	if level <= 0 {
		if live, ok := toObject(valueAny(state, "live_fans_group_state", "liveFansGroupState")); ok {
			level = intField(live, "intimacy_level", "intimacyLevel")
		}
	}
	if level > 0 {
		return true, level
	}
	for _, key := range []string{
		"user_state_segment", "userStateSegment",
		"user_state_segment_for_author", "userStateSegmentForAuthor",
	} {
		segments, _ := valueAny(state, key).([]any)
		for _, segment := range segments {
			object, ok := toObject(segment)
			if !ok {
				continue
			}
			if stringField(object, "segment_name", "segmentName") == "fansGroup" {
				return true, 0
			}
		}
	}
	return false, 0
}
