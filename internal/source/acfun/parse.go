package acfun

import (
	"bytes"
	"compress/gzip"
	"io"
	"log/slog"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ohmykreee/live-rechat/internal/domain"
	"github.com/ohmykreee/live-rechat/internal/source"
)

// chatSourceID is the fixed style identity of a plain chat message.
const chatSourceID = "chat"

// parser turns decoded AcFun signals into domain events. It keeps the small
// amount of session state the platform requires: the gift catalog and the
// running totals of gift combos.
type parser struct {
	source         string
	logger         *slog.Logger
	gifts          *giftCatalog
	combos         *comboTracker
	refreshCatalog func()
}

// handlePush decodes one Push.ZtLiveInteractive.Message payload.
func (p *parser) handlePush(messageType string, payload []byte, rt source.Runtime) {
	if len(payload) > maxSignalPayload {
		return
	}
	switch messageType {
	case scMessageAction:
		for _, item := range decodeSignalList(payload, true) {
			p.logger.Debug("acfun signal", "message", messageType, "signal", item.signalType)
			for _, body := range item.payloads {
				p.handleAction(item.signalType, body, rt)
			}
		}
	case scMessageState:
		for _, item := range decodeSignalList(payload, false) {
			p.logger.Debug("acfun signal", "message", messageType, "signal", item.signalType)
			for _, body := range item.payloads {
				p.handleState(item.signalType, body, rt)
			}
		}
	case scMessageNotify:
		for _, item := range decodeSignalList(payload, false) {
			p.logger.Debug("acfun signal", "message", messageType, "signal", item.signalType)
			for _, body := range item.payloads {
				p.handleNotify(item.signalType, body)
			}
		}
	}
}

// handleAction maps one room activity signal.
func (p *parser) handleAction(signalType string, payload []byte, rt source.Runtime) {
	switch signalType {
	case signalComment:
		content, sentAt, user := decodeComment(payload)
		if strings.TrimSpace(content) == "" || strings.TrimSpace(user.Name) == "" {
			return
		}
		rt.Emit(domain.Event{
			Platform:   domain.PlatformAcFun,
			Source:     p.source,
			Kind:       domain.KindMessage,
			SourceID:   chatSourceID,
			Content:    content,
			User:       toUser(user),
			OccurredAt: sentAt,
			Metadata:   userMetadata(user),
		})
	case signalRichText:
		content, user, sentAt := decodeRichText(payload)
		if strings.TrimSpace(content) == "" {
			return
		}
		metadata := userMetadata(user)
		metadata["rich_text"] = true
		rt.Emit(domain.Event{
			Platform:   domain.PlatformAcFun,
			Source:     p.source,
			Kind:       domain.KindMessage,
			SourceID:   chatSourceID,
			Content:    content,
			User:       toUser(user),
			OccurredAt: sentAt,
			Metadata:   metadata,
		})
	case signalGift:
		p.emitGift(payload, rt)
	case signalThrowBanana:
		p.emitBanana(payload, rt)
	case signalLike:
		user, sentAt := decodeUserSignal(payload)
		if user.Name == "" {
			return
		}
		rt.Emit(domain.Event{
			Platform:   domain.PlatformAcFun,
			Source:     p.source,
			Kind:       domain.KindInteraction,
			SourceID:   "like",
			Descriptor: "点赞直播间",
			Action:     "点赞了直播间",
			Count:      1,
			User:       toUser(user),
			OccurredAt: sentAt,
			Metadata:   userMetadata(user),
		})
	case signalFollow:
		user, sentAt := decodeUserSignal(payload)
		if user.Name == "" {
			return
		}
		rt.Emit(domain.Event{
			Platform:   domain.PlatformAcFun,
			Source:     p.source,
			Kind:       domain.KindInteraction,
			SourceID:   "follow",
			Descriptor: "关注主播",
			Action:     "关注了主播",
			Count:      1,
			User:       toUser(user),
			OccurredAt: sentAt,
			Metadata:   userMetadata(user),
		})
	case signalShareLive:
		user, platformID, icon, sentAt := decodeShare(payload)
		if user.Name == "" {
			return
		}
		metadata := userMetadata(user)
		metadata["share_platform_id"] = platformID
		if icon != "" {
			metadata["share_platform_icon"] = icon
		}
		rt.Emit(domain.Event{
			Platform:   domain.PlatformAcFun,
			Source:     p.source,
			Kind:       domain.KindInteraction,
			SourceID:   "share",
			Descriptor: "分享直播间",
			Action:     "分享了直播间",
			Count:      1,
			User:       toUser(user),
			OccurredAt: sentAt,
			Metadata:   metadata,
		})
	case signalJoinClub:
		fans, joinedAt := decodeJoinClub(payload)
		if fans.Name == "" {
			return
		}
		metadata := userMetadata(fans)
		rt.Emit(domain.Event{
			Platform:   domain.PlatformAcFun,
			Source:     p.source,
			Kind:       domain.KindMembership,
			SourceID:   "fans_club",
			Descriptor: "粉丝团",
			Action:     "加入了粉丝团",
			Role:       "粉丝团",
			User:       toUser(fans),
			Count:      1,
			OccurredAt: joinedAt,
			Metadata:   metadata,
		})
	case signalEnterRoom:
		user, sentAt := decodeUserSignal(payload)
		if user.Name == "" {
			return
		}
		sourceID := "enter:normal"
		role := ""
		if user.MedalName != "" {
			sourceID = "enter:fan"
			role = "粉丝团"
		}
		rt.Emit(domain.Event{
			Platform:   domain.PlatformAcFun,
			Source:     p.source,
			Kind:       domain.KindEnter,
			SourceID:   sourceID,
			Descriptor: "观众",
			Action:     "进入直播间",
			Role:       role,
			User:       toUser(user),
			OccurredAt: sentAt,
			Metadata:   userMetadata(user),
		})
	default:
		p.logger.Debug("acfun action signal unmapped", "signal", signalType)
	}
}

// emitGift maps a paid or free gift. AcFun repeats the running total of a combo
// on every push, so only the increment becomes an event.
func (p *parser) emitGift(payload []byte, rt source.Runtime) {
	gift, err := decodeGift(payload)
	if err != nil {
		p.logger.Debug("acfun gift payload unreadable", "error", err)
		return
	}
	user := gift.user
	if user.Name == "" {
		return
	}
	count := gift.total()
	delta := p.combos.delta(gift.comboKey, count)
	if delta <= 0 {
		return
	}
	info, known := p.gifts.get(gift.giftID)
	if !known && p.refreshCatalog != nil {
		p.refreshCatalog()
		info, known = p.gifts.get(gift.giftID)
	}
	metadata := userMetadata(user)
	metadata["gift_id"] = gift.giftID
	metadata["gift_name"] = info.Name
	metadata["batch_size"] = gift.batchSize
	metadata["combo_count"] = gift.comboCount
	if gift.comboKey != "" {
		metadata["combo_key"] = gift.comboKey
	}
	if gift.rank > 0 {
		metadata["gift_rank"] = gift.rank
	}
	if info.IconURL != "" {
		metadata["gift_icon"] = info.IconURL
	}
	if !known {
		metadata["gift_lookup"] = "unknown"
	}
	amount := 0.0
	if info.Price > 0 {
		amount = info.Price * float64(delta)
		metadata["unit_price"] = info.Price
	}
	rt.Emit(domain.Event{
		Platform:   domain.PlatformAcFun,
		Source:     p.source,
		Kind:       domain.KindGift,
		SourceID:   strconv.FormatInt(gift.giftID, 10),
		Descriptor: info.Name,
		Item:       info.Name,
		Action:     "赠送礼物",
		User:       toUser(user),
		Count:      delta,
		Amount:     amount,
		Currency:   "CNY",
		OccurredAt: gift.sentAt,
		Metadata:   metadata,
	})
}

// emitBanana maps a thrown banana. Bananas are free, so the amount stays zero.
func (p *parser) emitBanana(payload []byte, rt source.Runtime) {
	user, count, sentAt := decodeBanana(payload)
	if user.Name == "" || count <= 0 {
		return
	}
	info, known := p.gifts.get(bananaGiftID)
	name := info.Name
	if name == "" {
		name = "香蕉"
	}
	metadata := userMetadata(user)
	metadata["gift_id"] = bananaGiftID
	metadata["gift_name"] = name
	if info.IconURL != "" {
		metadata["gift_icon"] = info.IconURL
	}
	if !known {
		metadata["gift_lookup"] = "unknown"
	}
	rt.Emit(domain.Event{
		Platform:   domain.PlatformAcFun,
		Source:     p.source,
		Kind:       domain.KindGift,
		SourceID:   strconv.FormatInt(bananaGiftID, 10),
		Descriptor: name,
		Item:       name,
		Action:     "赠送礼物",
		User:       toUser(user),
		Count:      count,
		Currency:   "CNY",
		OccurredAt: sentAt,
		Metadata:   metadata,
	})
}

// handleState maps room counters. Only the viewer count becomes room stats.
func (p *parser) handleState(signalType string, payload []byte, rt source.Runtime) {
	switch signalType {
	case signalDisplayInfo:
		watching, likes := decodeDisplayInfo(payload)
		if watching == "" {
			return
		}
		online, _ := strconv.Atoi(watching)
		rt.Emit(domain.Event{
			Platform:   domain.PlatformAcFun,
			Source:     p.source,
			OccurredAt: time.Now(),
			Metadata:   map[string]any{"like_count": likes},
			Room: &domain.RoomStats{
				Online: online,
				Text:   watching,
				Metric: domain.RoomMetricWatching,
			},
		})
	case signalBananaInfo:
		// The banana total is a room decoration, not a viewer-facing number.
	case signalRecentComment:
		// Recent comments replay messages already delivered by the action
		// signals, so they do not become events. Decoding them is still useful
		// as a check that the comment fields match what the room sends.
		p.logger.Debug("acfun recent comments on join", "count", countRecentComments(payload))
	case signalTopUsers:
		// A gift ranking, not a member list, so it does not become a present.
	default:
		p.logger.Debug("acfun state signal unmapped", "signal", signalType)
	}
}

// handleNotify logs account-level notifications. They stay out of the message
// stream because they describe the reader, not the room.
func (p *parser) handleNotify(signalType string, payload []byte) {
	switch signalType {
	case notifyKickedOut:
		p.logger.Warn("acfun closed the connection", "reason", firstVarint(payload))
	case notifyViolation:
		p.logger.Warn("acfun reported a stream violation", "detail", firstString(payload))
	case notifyLiveManager:
		p.logger.Debug("acfun live manager state changed", "state", firstVarint(payload))
	default:
		p.logger.Debug("acfun notify signal unmapped", "signal", signalType)
	}
}

// gunzipPayload expands a compressed push payload.
func gunzipPayload(payload []byte) ([]byte, error) {
	reader, err := gzip.NewReader(bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	defer reader.Close()
	return io.ReadAll(io.LimitReader(reader, maxSignalPayload))
}

func toUser(user liveUser) domain.User {
	out := domain.User{ID: user.ID, Name: user.Name, Avatar: user.Avatar}
	labels := []string{}
	if user.IsManager {
		labels = append(labels, "房管")
	}
	if user.MedalName != "" {
		label := user.MedalName
		if user.MedalLevel > 0 {
			label += " " + strconv.Itoa(user.MedalLevel)
		}
		labels = append(labels, label)
		out.RoleLabel = label
	}
	if len(labels) > 0 {
		out.RoleLabel = strings.Join(labels, " · ")
	}
	return out
}

func userMetadata(user liveUser) map[string]any {
	metadata := map[string]any{}
	if user.IsManager {
		metadata["manager"] = true
	}
	if user.MedalName != "" {
		metadata["medal_name"] = user.MedalName
		if user.MedalLevel > 0 {
			metadata["medal_level"] = user.MedalLevel
		}
	}
	return metadata
}

// commentSignal is a decoded chat message.
type commentSignal struct {
	content string
	sentAt  time.Time
	user    liveUser
}

func decodeComment(data []byte) (string, time.Time, liveUser) {
	var content string
	var sentAt time.Time
	var user liveUser
	_ = walkFrameFields(data, func(field frameField) error {
		switch field.number {
		case 1:
			content = string(field.raw)
		case 2:
			sentAt = eventTime(int64(field.varint))
		case 3:
			user = decodeLiveUser(field.raw)
		}
		return nil
	})
	if sentAt.IsZero() {
		sentAt = time.Now()
	}
	return strings.TrimSpace(content), sentAt, user
}

func decodeUserSignal(data []byte) (liveUser, time.Time) {
	var sentAt time.Time
	var user liveUser
	_ = walkFrameFields(data, func(field frameField) error {
		switch field.number {
		case 1:
			user = decodeLiveUser(field.raw)
		case 2:
			sentAt = eventTime(int64(field.varint))
		}
		return nil
	})
	if sentAt.IsZero() {
		sentAt = time.Now()
	}
	return user, sentAt
}

type giftSignal struct {
	user       liveUser
	sentAt     time.Time
	giftID     int64
	batchSize  int
	comboCount int
	rank       int64
	comboKey   string
}

// total is the running gift count carried by one push.
func (g giftSignal) total() int {
	batch := g.batchSize
	if batch <= 0 {
		batch = 1
	}
	combo := g.comboCount
	if combo <= 0 {
		combo = 1
	}
	return batch * combo
}

func decodeGift(data []byte) (giftSignal, error) {
	var gift giftSignal
	err := walkFrameFields(data, func(field frameField) error {
		switch field.number {
		case 1:
			gift.user = decodeLiveUser(field.raw)
		case 2:
			gift.sentAt = eventTime(int64(field.varint))
		case 3:
			gift.giftID = int64(field.varint)
		case 4:
			gift.batchSize = int(int64(field.varint))
		case 5:
			gift.comboCount = int(int64(field.varint))
		case 6:
			gift.rank = int64(field.varint)
		case 7:
			gift.comboKey = string(field.raw)
		}
		return nil
	})
	if gift.sentAt.IsZero() {
		gift.sentAt = time.Now()
	}
	return gift, err
}

func decodeBanana(data []byte) (liveUser, int, time.Time) {
	var user liveUser
	var count int
	var sentAt time.Time
	_ = walkFrameFields(data, func(field frameField) error {
		switch field.number {
		case 1:
			user = decodeAcFunUser(field.raw)
		case 2:
			count = int(int64(field.varint))
		case 3:
			sentAt = eventTime(int64(field.varint))
		}
		return nil
	})
	if sentAt.IsZero() {
		sentAt = time.Now()
	}
	return user, count, sentAt
}

func decodeJoinClub(data []byte) (liveUser, time.Time) {
	var fans liveUser
	var joinedAt time.Time
	_ = walkFrameFields(data, func(field frameField) error {
		switch field.number {
		case 1:
			fans = decodeAcFunUser(field.raw)
		case 3:
			joinedAt = eventTime(int64(field.varint))
		}
		return nil
	})
	if joinedAt.IsZero() {
		joinedAt = time.Now()
	}
	return fans, joinedAt
}

// decodeAcFunUser reads the reduced AcFunUserInfo used by legacy signals.
func decodeAcFunUser(data []byte) liveUser {
	var user liveUser
	_ = walkFrameFields(data, func(field frameField) error {
		switch field.number {
		case 1:
			user.ID = strconv.FormatInt(int64(field.varint), 10)
		case 2:
			user.Name = string(field.raw)
		}
		return nil
	})
	return user
}

func decodeShare(data []byte) (liveUser, int, string, time.Time) {
	var user liveUser
	var platformID int
	var icon string
	var sentAt time.Time
	_ = walkFrameFields(data, func(field frameField) error {
		switch field.number {
		case 1:
			user = decodeLiveUser(field.raw)
		case 2:
			platformID = int(int64(field.varint))
		case 3:
			icon = string(field.raw)
		case 4:
			sentAt = eventTime(int64(field.varint))
		}
		return nil
	})
	if sentAt.IsZero() {
		sentAt = time.Now()
	}
	return user, platformID, icon, sentAt
}

// decodeRichText joins the visible text of a rich comment. Images fall back to
// their alternative text, and the first user segment is the sender.
func decodeRichText(data []byte) (string, liveUser, time.Time) {
	var sentAt time.Time
	var user liveUser
	segments := []string{}
	_ = walkFrameFields(data, func(field frameField) error {
		switch field.number {
		case 1:
			text, sender, ok := decodeRichTextSegment(field.raw)
			if ok && user.Name == "" {
				user = sender
			}
			if text != "" {
				segments = append(segments, text)
			}
		case 2:
			sentAt = eventTime(int64(field.varint))
		}
		return nil
	})
	if sentAt.IsZero() {
		sentAt = time.Now()
	}
	return strings.Join(segments, ""), user, sentAt
}

// decodeRichTextSegment returns the text of one segment, plus the sender when
// the segment is a user-info segment.
func decodeRichTextSegment(data []byte) (string, liveUser, bool) {
	text := ""
	var user liveUser
	sender := false
	_ = walkFrameFields(data, func(field frameField) error {
		switch field.number {
		case 1:
			sender = true
			_ = walkFrameFields(field.raw, func(inner frameField) error {
				if inner.number == 1 && user.Name == "" {
					user = decodeLiveUser(inner.raw)
				}
				return nil
			})
		case 2:
			_ = walkFrameFields(field.raw, func(inner frameField) error {
				if inner.number == 1 && text == "" {
					text = string(inner.raw)
				}
				return nil
			})
		case 3:
			_ = walkFrameFields(field.raw, func(inner frameField) error {
				if inner.number == 2 && text == "" {
					text = string(inner.raw)
				}
				return nil
			})
		}
		return nil
	})
	return text, user, sender
}

// countRecentComments reports how many recent comments decode completely.
func countRecentComments(data []byte) int {
	count := 0
	_ = walkFrameFields(data, func(field frameField) error {
		if field.number != 1 {
			return nil
		}
		content, _, user := decodeComment(field.raw)
		if content != "" && user.Name != "" {
			count++
		}
		return nil
	})
	return count
}

func decodeDisplayInfo(data []byte) (string, string) {
	var watching, likes string
	_ = walkFrameFields(data, func(field frameField) error {
		switch field.number {
		case 1:
			watching = strings.TrimSpace(string(field.raw))
		case 2:
			likes = strings.TrimSpace(string(field.raw))
		case 3:
			if likes == "" {
				likes = strconv.FormatInt(int64(field.varint), 10)
			}
		}
		return nil
	})
	return watching, likes
}

func firstString(data []byte) string {
	value := ""
	_ = walkFrameFields(data, func(field frameField) error {
		if field.number == 1 && value == "" {
			value = string(field.raw)
		}
		return nil
	})
	return value
}

func firstVarint(data []byte) int64 {
	value := int64(0)
	_ = walkFrameFields(data, func(field frameField) error {
		if field.number == 1 {
			value = int64(field.varint)
		}
		return nil
	})
	return value
}

func eventTime(milliseconds int64) time.Time {
	if milliseconds <= 0 {
		return time.Time{}
	}
	return time.UnixMilli(milliseconds)
}

// comboTracker turns AcFun's repeating combo totals into incremental counts.
// The platform repeats the running total of a gift while a combo is open.
type comboTracker struct {
	mu      sync.Mutex
	entries map[string]comboEntry
}

type comboEntry struct {
	total int
	seen  time.Time
}

const (
	comboEntryLimit = 512
	comboEntryTTL   = 30 * time.Second
)

func newComboTracker() *comboTracker {
	return &comboTracker{entries: map[string]comboEntry{}}
}

// delta returns how many gifts are new since the previous push of the combo.
func (c *comboTracker) delta(key string, total int) int {
	if key == "" {
		return total
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	now := time.Now()
	previous := c.entries[key].total
	delta := total - previous
	if delta <= 0 {
		// A restarted counter reports a smaller positive total and is all new;
		// a repeated or invalid total emits nothing.
		if total > 0 && delta < 0 {
			delta = total
		} else {
			delta = 0
		}
	}
	c.entries[key] = comboEntry{total: total, seen: now}
	if len(c.entries) > comboEntryLimit {
		c.prune(now, key)
	}
	return delta
}

// prune bounds the combo map with a hard cap, like the Kuaishou companion
// tracker. It first removes entries inactive for longer than the TTL, then
// evicts the least recently seen entries while keeping the current key.
// The caller must hold c.mu.
func (c *comboTracker) prune(now time.Time, keep string) {
	for key, entry := range c.entries {
		if now.Sub(entry.seen) > comboEntryTTL {
			delete(c.entries, key)
		}
	}
	for len(c.entries) > comboEntryLimit {
		oldestKey := ""
		var oldest time.Time
		found := false
		for key, entry := range c.entries {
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
		delete(c.entries, oldestKey)
	}
}
