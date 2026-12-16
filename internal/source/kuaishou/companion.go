package kuaishou

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/ohmykreee/live-rechat/internal/domain"
	"github.com/ohmykreee/live-rechat/internal/source"
)

const companionSource = "companion"

const (
	companionFeedMarker     = "Parse LiveAryaBroadcastMessage msg:"
	companionActionMarker   = "[magic_effect] Parse msg:"
	companionCommentMarker  = "[InteractiveMessageModule] handleCommentMsg "
	companionGiftMarker     = "[InteractiveGiftsModule] onGift GeneralGift "
	companionBehaviorMarker = "[InteractiveAssistantMessageHostModule] start shifting messages from waiting list to visible list "
)

func (s *Source) runCompanion(ctx context.Context, rt source.Runtime) error {
	directory, err := companionLogDirectory()
	if err != nil {
		return err
	}
	tail, err := newCompanionLogTail(directory)
	if err != nil {
		return err
	}
	defer tail.Close()
	if s.companionSeen == nil {
		s.companionSeen = map[string]bool{}
	}
	if s.companionGiftTotals == nil {
		s.companionGiftTotals = map[string]companionComboState{}
	}
	s.loadCompanionGiftCatalog(ctx, rt)
	rt.Connected("connected to the Kuaishou live companion")
	rt.Warn("only interactions added after connecting are read; keep the live companion open")

	ticker := time.NewTicker(400 * time.Millisecond)
	defer ticker.Stop()
	for {
		lines, err := tail.Read()
		if err != nil {
			return err
		}
		for _, line := range lines {
			s.handleCompanionLine(line, rt)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
	}
}

func (s *Source) loadCompanionGiftCatalog(ctx context.Context, rt source.Runtime) {
	if err := s.refreshCompanionGiftCatalog(ctx, rt, false); err != nil {
		s.logger.Warn("kuaishou gift catalog load failed", "error", err)
	}
}

func (s *Source) refreshCompanionGiftCatalog(ctx context.Context, rt source.Runtime, force bool) error {
	s.catalogMu.Lock()
	defer s.catalogMu.Unlock()

	cached := rt.CachedGiftCatalog(domain.PlatformKuaishou)
	local, localErr := companionGiftItems()
	if localErr != nil {
		s.logger.Debug("companion gift list unreadable, using cache", "error", localErr)
	}
	needsRefresh := false
	if !force {
		needsRefresh = rt.NeedsGiftCatalog(domain.PlatformKuaishou)
	}
	var online []domain.GiftItem
	if force || !s.companionCatalogDone {
		gifts, err := fetchGiftCatalog(ctx, s.httpClient(), s)
		switch {
		case err != nil && force:
			return fmt.Errorf("could not fetch the Kuaishou gift list; check the network and try again: %w", err)
		case err != nil:
			s.logger.Warn("kuaishou online gift catalog failed", "error", err)
		case len(gifts) == 0 && force:
			return errors.New("Kuaishou returned an empty gift list; try again later")
		case len(gifts) == 0:
			s.logger.Warn("kuaishou online gift catalog failed", "error", "empty gift list")
		default:
			online = catalogItems(gifts)
			s.companionCatalogDone = true
		}
	}
	merged := mergeGiftItems(cached, local, online)
	if len(merged) == 0 {
		if force {
			return errors.New("Kuaishou returned no usable gifts; try again later")
		}
		return nil
	}
	s.gifts.set(merged)
	if force || needsRefresh || len(online) > 0 {
		if err := rt.SaveGiftCatalog(domain.PlatformKuaishou, merged); err != nil {
			return fmt.Errorf("cannot save the Kuaishou gift list; try again later: %w", err)
		}
	}
	if len(online) > 0 {
		s.logger.Info("kuaishou gift catalog updated", "count", len(merged))
	}
	return nil
}

// mergeGiftItems combines catalogs by source id. Later groups win for fields
// they actually provide: cached < companion-local < online.
func mergeGiftItems(groups ...[]domain.GiftItem) []domain.GiftItem {
	index := map[string]int{}
	out := []domain.GiftItem{}
	for _, group := range groups {
		for _, item := range group {
			sourceID := strings.TrimSpace(item.SourceID)
			name := strings.TrimSpace(item.Name)
			if sourceID == "" || name == "" {
				continue
			}
			item.SourceID = sourceID
			item.Name = name
			if position, ok := index[sourceID]; ok {
				existing := &out[position]
				if item.Name != "" {
					existing.Name = item.Name
				}
				existing.Price = item.Price
				if item.Currency != "" {
					existing.Currency = item.Currency
				}
				if item.IconURL != "" {
					existing.IconURL = item.IconURL
				}
				if item.Metadata != nil {
					existing.Metadata = item.Metadata
				}
				continue
			}
			index[sourceID] = len(out)
			out = append(out, item)
		}
	}
	return out
}

func (s *Source) handleCompanionLine(line string, rt source.Runtime) {
	line = strings.TrimSpace(line)
	if line == "" {
		return
	}
	if index := strings.Index(line, companionFeedMarker); index >= 0 {
		s.handleCompanionFeed(strings.TrimSpace(line[index+len(companionFeedMarker):]), rt)
		return
	}
	if index := strings.Index(line, companionActionMarker); index >= 0 {
		s.handleCompanionFeed(strings.TrimSpace(line[index+len(companionActionMarker):]), rt)
		return
	}
	if index := strings.Index(line, companionCommentMarker); index >= 0 {
		s.handleCompanionComments(strings.TrimSpace(line[index+len(companionCommentMarker):]), rt)
		return
	}
	if index := strings.Index(line, companionGiftMarker); index >= 0 {
		s.handleCompanionGiftPayload(strings.TrimSpace(line[index+len(companionGiftMarker):]), rt)
		return
	}
	if index := strings.Index(line, companionBehaviorMarker); index >= 0 {
		s.handleCompanionBehaviorPayload(strings.TrimSpace(line[index+len(companionBehaviorMarker):]), rt)
	}
}

func (s *Source) handleCompanionComments(payload string, rt source.Runtime) {
	if payload == "" {
		return
	}
	if strings.HasPrefix(payload, "[") {
		var rows []map[string]any
		if err := decodeJSON(payload, &rows); err != nil {
			s.logger.Debug("companion comment log parse failed", "error", err)
			return
		}
		for _, row := range rows {
			s.emitCompanionComment(row, rt)
		}
		return
	}
	var row map[string]any
	if err := decodeJSON(payload, &row); err != nil {
		s.logger.Debug("companion comment log parse failed", "error", err)
		return
	}
	s.emitCompanionComment(row, rt)
}

func (s *Source) emitCompanionComment(row map[string]any, rt source.Runtime) {
	if row == nil {
		return
	}
	content := stringField(row, "content", "text")
	user := companionUser(row)
	if strings.TrimSpace(content) == "" {
		return
	}
	id := companionID(valueAny(row, "commentId", "comment_id", "id"))
	if id == "" {
		id = fmt.Sprintf("%s:%s:%d", user.ID, content, time.Now().UnixNano())
	}
	if s.companionDuplicate("comment", id) {
		return
	}
	now := time.Now()
	metadata := map[string]any{
		"companion":  true,
		"comment_id": id,
	}
	if identityNotice(content) {
		rt.Emit(domain.Event{
			Platform: domain.PlatformKuaishou, Source: companionSource, Kind: domain.KindMembership,
			SourceID: "fans_club", Descriptor: "粉丝团", Action: "粉丝团变更", Role: "粉丝团",
			User: user, Count: 1, OccurredAt: now, Metadata: metadata,
		})
		return
	}
	rt.Emit(domain.Event{
		Platform: domain.PlatformKuaishou, Source: companionSource, Kind: domain.KindMessage,
		Content: content, User: user, OccurredAt: now, Metadata: metadata,
	})
}

func (s *Source) handleCompanionGiftPayload(payload string, rt source.Runtime) {
	if payload == "" {
		return
	}
	var row map[string]any
	if err := decodeJSON(payload, &row); err != nil {
		s.logger.Debug("companion gift log parse failed", "error", err)
		return
	}
	s.emitCompanionGift(row, rt)
}

func (s *Source) emitCompanionGift(row map[string]any, rt source.Runtime) {
	if row == nil {
		return
	}
	user := companionUser(row)
	id := companionID(valueAny(row, "id", "messageId", "message_id"))
	if id != "" && s.companionDuplicate("gift", id) {
		return
	}
	info := mapAt(row, "giftInfo")
	if info == nil {
		info = mapAt(row, "gift_info")
	}
	giftID := firstNonEmpty(
		companionID(valueAny(info, "id", "giftId", "gift_id")),
		companionID(valueAny(row, "giftId", "gift_id")),
	)
	giftName := firstNonEmpty(
		stringField(info, "name", "giftName", "gift_name"),
		stringField(row, "giftName", "gift_name"),
	)
	if giftID == "" && giftName == "" {
		return
	}
	total := intField(row, "comboCount", "combo_count")
	if batch := intField(row, "batchSize", "batch_size"); batch > total {
		total = batch
	}
	if total <= 0 {
		total = 1
	}
	count := total
	merge := firstNonEmpty(
		stringField(row, "mergeKey", "merge_key"),
		stringField(row, "comboId", "combo_id"),
	)
	if merge != "" {
		if s.companionGiftTotals == nil {
			s.companionGiftTotals = map[string]companionComboState{}
		}
		key := user.ID + ":" + giftID + ":" + merge
		now := time.Now()
		count = observeCompanionCombo(s.companionGiftTotals, key, total, now)
		pruneCompanionCombos(s.companionGiftTotals, now, companionComboTTL, companionComboCap, key)
	}
	count = s.pairCompanionGift(user.ID, giftID, count, "general")
	if count <= 0 {
		return
	}
	metadata := map[string]any{
		"companion":  true,
		"message_id": firstNonEmpty(id, giftID+"@"+merge),
	}
	if merge != "" {
		metadata["merge_key"] = merge
	}
	s.emitCompanionGiftEvent(user, giftID, giftName, count, metadata, rt)
}

func (s *Source) emitCompanionGiftEvent(user domain.User, giftID, giftName string, count int, metadata map[string]any, rt source.Runtime) {
	catalog, known := giftInfo{}, false
	if numeric, err := strconv.ParseUint(giftID, 10, 64); err == nil {
		catalog, known = s.gifts.get(numeric)
	}
	if giftName == "" {
		giftName = catalog.Name
	}
	if giftName == "" {
		giftName = "快手礼物#" + giftID
	}
	amount := 0.0
	if known && catalog.UnitPrice > 0 {
		amount = float64(catalog.UnitPrice) * float64(count) / 10
	}
	if metadata == nil {
		metadata = map[string]any{}
	}
	metadata["companion"] = true
	metadata["gift_id"] = giftID
	metadata["gift_name"] = giftName
	metadata["gift_count"] = count
	if catalog.IconURL != "" {
		metadata["gift_icon"] = catalog.IconURL
	}
	if !known {
		metadata["gift_lookup"] = "unknown"
	}
	sourceID := giftID
	if sourceID == "" {
		sourceID = strings.ToLower(giftName)
	}
	rt.Emit(domain.Event{
		Platform: domain.PlatformKuaishou, Source: companionSource, Kind: domain.KindGift,
		SourceID: sourceID, Descriptor: giftName, Item: giftName, Action: "赠送礼物",
		User: user, Count: count, Amount: amount, Currency: "CNY",
		OccurredAt: time.Now(), Metadata: metadata,
	})
}

type companionGiftPair struct {
	at     time.Time
	source string
	count  int
}

// companionComboState keeps the highest cumulative count seen for one combo
// key and when that key was last observed. Pruning uses the timestamp, so the
// long-lived combo maps stay bounded without timers or goroutines.
type companionComboState struct {
	total int
	seen  time.Time
}

const (
	companionComboTTL       = 20 * time.Minute
	companionComboCap       = 4096
	companionGiftPairWindow = 3 * time.Second
	companionGiftPairKeyCap = 2048
	companionGiftPairPerKey = 100
)

// observeCompanionCombo records the cumulative total reported for a combo key
// and returns how many new units it represents. A repeated or lower total
// keeps the stored cumulative count, but still refreshes last-seen.
func observeCompanionCombo(entries map[string]companionComboState, key string, total int, now time.Time) int {
	if previous, ok := entries[key]; ok && total <= previous.total {
		previous.seen = now
		entries[key] = previous
		return 0
	}
	previous := entries[key].total
	entries[key] = companionComboState{total: total, seen: now}
	return total - previous
}

// pruneCompanionCombos bounds a combo map. It first drops entries that have not
// been seen within ttl, then evicts the least recently seen entries if the map
// is still over cap. The key just touched by the current event is never
// evicted; callers store the current event before pruning.
func pruneCompanionCombos(entries map[string]companionComboState, now time.Time, ttl time.Duration, cap int, keep string) {
	if len(entries) <= cap {
		return
	}
	for key, entry := range entries {
		if now.Sub(entry.seen) > ttl {
			delete(entries, key)
		}
	}
	for len(entries) > cap {
		oldestKey := ""
		var oldest time.Time
		found := false
		for key, entry := range entries {
			if key == keep {
				continue
			}
			if !found || entry.seen.Before(oldest) || (entry.seen.Equal(oldest) && key < oldestKey) {
				oldestKey, oldest, found = key, entry.seen, true
			}
		}
		if !found {
			return
		}
		delete(entries, oldestKey)
	}
}

// pruneCompanionGiftPairs bounds the pair map. It first drops pairs that were
// already consumed or outlived the pairing window, deleting keys left without
// pairs. If the map is still over cap, keys whose newest pair is oldest are
// evicted; the key just touched by the current event is never evicted.
func pruneCompanionGiftPairs(entries map[string][]companionGiftPair, now time.Time, window time.Duration, cap int, keep string) {
	if len(entries) <= cap {
		return
	}
	for key, pairs := range entries {
		kept := pairs[:0]
		for _, pair := range pairs {
			if pair.count > 0 && now.Sub(pair.at) <= window {
				kept = append(kept, pair)
			}
		}
		if len(kept) == 0 {
			delete(entries, key)
			continue
		}
		entries[key] = kept
	}
	for len(entries) > cap {
		oldestKey := ""
		var oldest time.Time
		found := false
		for key, pairs := range entries {
			if key == keep {
				continue
			}
			latest := companionGiftPairLatest(pairs)
			if !found || latest.Before(oldest) || (latest.Equal(oldest) && key < oldestKey) {
				oldestKey, oldest, found = key, latest, true
			}
		}
		if !found {
			return
		}
		delete(entries, oldestKey)
	}
}

func companionGiftPairLatest(pairs []companionGiftPair) time.Time {
	var latest time.Time
	for _, pair := range pairs {
		if pair.at.After(latest) {
			latest = pair.at
		}
	}
	return latest
}

// pairCompanionGift prevents the same gift from being emitted twice when the
// companion logs it once as GeneralGift and once as an assistant behavior.
func (s *Source) pairCompanionGift(userID, giftID string, count int, source string) int {
	if count <= 0 {
		return 0
	}
	if s.companionGiftPairs == nil {
		s.companionGiftPairs = map[string][]companionGiftPair{}
	}
	key := userID + ":" + giftID
	now := time.Now()
	pairs := s.companionGiftPairs[key]
	remaining := count
	for index := range pairs {
		pair := &pairs[index]
		if pair.count <= 0 || pair.source == source || now.Sub(pair.at) > companionGiftPairWindow {
			continue
		}
		matched := remaining
		if pair.count < matched {
			matched = pair.count
		}
		pair.count -= matched
		remaining -= matched
		if remaining == 0 {
			break
		}
	}
	kept := pairs[:0]
	for _, pair := range pairs {
		if pair.count > 0 && now.Sub(pair.at) <= companionGiftPairWindow {
			kept = append(kept, pair)
		}
	}
	pairs = kept
	if remaining > 0 {
		pairs = append(pairs, companionGiftPair{at: now, source: source, count: remaining})
	}
	if len(pairs) > companionGiftPairPerKey {
		pairs = pairs[len(pairs)-companionGiftPairPerKey:]
	}
	if len(pairs) == 0 {
		delete(s.companionGiftPairs, key)
	} else {
		s.companionGiftPairs[key] = pairs
	}
	pruneCompanionGiftPairs(s.companionGiftPairs, now, companionGiftPairWindow, companionGiftPairKeyCap, key)
	return remaining
}

func (s *Source) handleCompanionBehaviorPayload(payload string, rt source.Runtime) {
	if payload == "" {
		return
	}
	var row map[string]any
	if err := decodeJSON(payload, &row); err != nil {
		s.logger.Debug("companion interaction log parse failed", "error", err)
		return
	}
	s.emitCompanionBehavior(row, rt)
}

func (s *Source) emitCompanionBehavior(row map[string]any, rt source.Runtime) {
	if row == nil {
		return
	}
	id := companionID(valueAny(row, "behaviorId"))
	if id == "" {
		if message := mapAt(row, "message"); message != nil {
			id = companionID(valueAny(message, "id"))
		}
	}
	if id == "" || s.companionDuplicate("behavior", id) {
		return
	}
	params := mapAt(row, "behaviorParams")
	message := mapAt(row, "message")
	userID := companionID(valueAny(params, "visitorId"))
	texts := companionBehaviorTexts(message)
	name := ""
	if len(texts) > 0 {
		name = texts[0]
	}
	if userID == "" {
		userID = companionID(valueAny(params, "userId"))
	}
	user := domain.User{ID: userID, Name: name}
	if user.ID == "" && user.Name == "" {
		return
	}
	code := intField(row, "behaviorType")
	if giftID := companionID(valueAny(params, "giftId")); giftID != "" &&
		(intField(params, "giftCount") > 0 || strings.Contains(strings.ToUpper(id), "GIFT")) {
		count := intField(params, "giftCount")
		if count <= 0 {
			count = 1
		}
		giftName := ""
		if len(texts) > 1 {
			giftName = cleanCompanionGiftText(texts[1])
		}
		count = s.pairCompanionGift(user.ID, giftID, count, "assistant")
		if count <= 0 {
			return
		}
		metadata := map[string]any{"companion": true, "behavior_id": id, "behavior_type": code}
		s.emitCompanionGiftEvent(user, giftID, giftName, count, metadata, rt)
		return
	}
	kind := ""
	switch {
	case code == 6 || strings.HasPrefix(id, "LIKE_BEHAVIOR_"):
		kind = "like"
	case code == 4 || strings.HasPrefix(id, "FOLLOW_BEHAVIOR_"):
		kind = "follow"
	case code == 28 || strings.HasPrefix(id, "ENTER_ROOM"):
		kind = "enter"
	}
	if kind == "" {
		return
	}
	metadata := map[string]any{"companion": true, "behavior_id": id, "behavior_type": code}
	now := time.Now()
	switch kind {
	case "like":
		rt.Emit(domain.Event{
			Platform: domain.PlatformKuaishou, Source: companionSource, Kind: domain.KindInteraction,
			SourceID: "like", Descriptor: "点赞直播间", Action: "点赞了直播间",
			User: user, Count: 1, OccurredAt: now, Metadata: metadata,
		})
	case "follow":
		rt.Emit(domain.Event{
			Platform: domain.PlatformKuaishou, Source: companionSource, Kind: domain.KindInteraction,
			SourceID: "follow", Descriptor: "关注主播", Action: "关注了主播",
			User: user, Count: 1, OccurredAt: now, Metadata: metadata,
		})
	case "enter":
		rt.Emit(domain.Event{
			Platform: domain.PlatformKuaishou, Source: companionSource, Kind: domain.KindEnter,
			SourceID: "enter:normal", Descriptor: "观众", Action: "进入直播间",
			User: user, OccurredAt: now, Metadata: metadata,
		})
	}
}

func companionBehaviorTexts(message map[string]any) []string {
	if message == nil {
		return nil
	}
	segments, ok := message["segment"].([]any)
	if !ok {
		return nil
	}
	out := []string{}
	for _, segment := range segments {
		segmentMap, _ := segment.(map[string]any)
		text := stringField(mapAt(segmentMap, "textSegment"), "text")
		if text != "" {
			out = append(out, text)
		}
	}
	return out
}

func cleanCompanionGiftText(raw string) string {
	raw = strings.TrimSpace(raw)
	for _, prefix := range []string{"送出", "赠送", "送了"} {
		raw = strings.TrimSpace(strings.TrimPrefix(raw, prefix))
	}
	for _, separator := range []string{"×", "x", "X"} {
		index := strings.LastIndex(raw, separator)
		if index <= 0 {
			continue
		}
		suffix := strings.TrimSpace(raw[index+len(separator):])
		if suffix == "" {
			continue
		}
		onlyDigits := true
		for _, ch := range suffix {
			if ch < '0' || ch > '9' {
				onlyDigits = false
				break
			}
		}
		if onlyDigits {
			raw = strings.TrimSpace(raw[:index])
			break
		}
	}
	return raw
}

func companionUser(row map[string]any) domain.User {
	user := domain.User{}
	if nested, ok := toObject(valueAny(row, "user", "userInfo", "fromUser", "sender", "fans")); ok {
		user.ID = firstNonEmpty(
			companionID(valueAny(nested, "userId", "user_id", "id", "uid", "principalId", "principal_id")),
			companionID(valueAny(row, "userId", "user_id", "uid", "principalId", "principal_id")),
		)
		user.Name = firstNonEmpty(
			stringField(nested, "userName", "user_name", "nickName", "nick_name", "nickname", "name", "displayName", "display_name"),
			stringField(row, "userName", "user_name", "nickName", "nick_name", "nickname", "display_user_name", "displayUserName"),
		)
		user.Avatar = firstNonEmpty(
			stringField(nested, "headUrl", "head_url", "avatar", "headImage", "head_image"),
			stringField(row, "headUrl", "head_url", "avatar", "headImage", "head_image"),
		)
	}
	if user.Name == "" {
		user.Name = stringField(row, "userName", "user_name", "nickName", "nick_name", "nickname", "display_user_name", "displayUserName")
	}
	if user.ID == "" {
		user.ID = companionID(valueAny(row, "userId", "user_id", "uid", "principalId", "principal_id"))
	}
	return user
}

func companionID(value any) string {
	if object, ok := value.(map[string]any); ok && object != nil {
		low, lowErr := strconv.ParseUint(stringField(object, "low"), 10, 64)
		high, highErr := strconv.ParseUint(stringField(object, "high"), 10, 64)
		if lowErr == nil && highErr == nil && (low != 0 || high != 0) {
			return strconv.FormatUint((high<<32)|(low&0xffffffff), 10)
		}
	}
	return stringField(map[string]any{"value": value}, "value")
}

func (s *Source) companionDuplicate(kind, id string) bool {
	if strings.TrimSpace(id) == "" {
		return false
	}
	if s.companionSeen == nil {
		s.companionSeen = map[string]bool{}
	}
	key := kind + ":" + id
	if s.companionSeen[key] {
		return true
	}
	if len(s.companionSeen) > 20000 {
		s.companionSeen = map[string]bool{}
	}
	s.companionSeen[key] = true
	return false
}
