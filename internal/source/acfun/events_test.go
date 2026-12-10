package acfun

import (
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/ohmykreee/live-rechat/internal/domain"
)

// fakeRuntime records the events a source emits during a test.
type fakeRuntime struct {
	events  []domain.Event
	gifts   []domain.GiftItem
	saves   int
	needs   bool
	details []string
}

func (r *fakeRuntime) Emit(event domain.Event) { r.events = append(r.events, event) }
func (r *fakeRuntime) Connected(detail string) { r.details = append(r.details, detail) }
func (r *fakeRuntime) Warn(detail string)      { r.details = append(r.details, detail) }

func (r *fakeRuntime) CachedGiftCatalog(string) []domain.GiftItem { return r.gifts }
func (r *fakeRuntime) NeedsGiftCatalog(string) bool               { return r.needs }
func (r *fakeRuntime) SaveGiftCatalog(platform string, items []domain.GiftItem) error {
	r.saves++
	r.gifts = items
	return nil
}

func testParser() *parser {
	catalog := &giftCatalog{}
	catalog.set(map[int64]giftInfo{
		17: {ID: 17, Name: "快乐水", Price: 0.1},
		1:  {ID: 1, Name: "香蕉"},
	})
	return &parser{
		source: methodAnonymous,
		logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
		gifts:  catalog,
		combos: newComboTracker(),
	}
}

func signalBody(signalType string, payloads ...[]byte) []byte {
	item := appendStringField(nil, 1, signalType)
	for _, payload := range payloads {
		item = appendBytesField(item, 2, payload)
	}
	return appendBytesField(nil, 1, item)
}

func TestCommentBecomesMessage(t *testing.T) {
	parser := testParser()
	runtime := &fakeRuntime{}
	user := appendVarintField(nil, 1, 509259)
	user = appendStringField(user, 2, "观众")
	payload := appendStringField(nil, 1, "晚上好")
	payload = appendVarintField(payload, 2, time.Now().UnixMilli())
	payload = appendBytesField(payload, 3, user)

	parser.handlePush(scMessageAction, signalBody(signalComment, payload), runtime)

	if len(runtime.events) != 1 {
		t.Fatalf("expected one event, got %d", len(runtime.events))
	}
	event := runtime.events[0]
	if event.SourceID != "chat" {
		t.Fatalf("a plain comment must use the chat style identity, got %q", event.SourceID)
	}
	if event.Kind != domain.KindMessage || event.Content != "晚上好" || event.User.Name != "观众" {
		t.Fatalf("unexpected event: %+v", event)
	}
	if event.Platform != domain.PlatformAcFun || event.Source != methodAnonymous {
		t.Fatalf("unexpected identity: %s / %s", event.Platform, event.Source)
	}
}

func TestGiftUsesCatalogPriceAndComboDelta(t *testing.T) {
	parser := testParser()
	runtime := &fakeRuntime{}
	user := appendVarintField(nil, 1, 1)
	user = appendStringField(user, 2, "送礼人")

	giftPayload := func(combo int) []byte {
		payload := appendBytesField(nil, 1, user)
		payload = appendVarintField(payload, 2, time.Now().UnixMilli())
		payload = appendVarintField(payload, 3, 17)
		payload = appendVarintField(payload, 4, 1)
		payload = appendVarintField(payload, 5, int64(combo))
		return appendStringField(payload, 7, "combo-a")
	}

	parser.handlePush(scMessageAction, signalBody(signalGift, giftPayload(1)), runtime)
	parser.handlePush(scMessageAction, signalBody(signalGift, giftPayload(3)), runtime)

	if len(runtime.events) != 2 {
		t.Fatalf("expected two events, got %d", len(runtime.events))
	}
	first, second := runtime.events[0], runtime.events[1]
	if first.Count != 1 || first.SourceID != "17" || first.Item != "快乐水" {
		t.Fatalf("unexpected first gift: %+v", first)
	}
	if second.Count != 2 {
		t.Fatalf("the combo delta should be 2, got %d", second.Count)
	}
	// 0.1 CNY per unit, two new units in the second push.
	if second.Amount < 0.199 || second.Amount > 0.201 {
		t.Fatalf("unexpected amount %.4f", second.Amount)
	}
	if second.Currency != "CNY" {
		t.Fatalf("unexpected currency %q", second.Currency)
	}
}

func TestFreeGiftHasNoAmount(t *testing.T) {
	parser := testParser()
	runtime := &fakeRuntime{}
	visitor := appendVarintField(nil, 1, 2)
	visitor = appendStringField(visitor, 2, "投蕉人")
	payload := appendBytesField(nil, 1, visitor)
	payload = appendVarintField(payload, 2, 5)
	payload = appendVarintField(payload, 3, time.Now().UnixMilli())

	parser.handlePush(scMessageAction, signalBody(signalThrowBanana, payload), runtime)

	if len(runtime.events) != 1 {
		t.Fatalf("expected one event, got %d", len(runtime.events))
	}
	event := runtime.events[0]
	if event.Kind != domain.KindGift || event.Amount != 0 || event.Count != 5 {
		t.Fatalf("unexpected banana event: %+v", event)
	}
	if event.SourceID != "1" {
		t.Fatalf("banana must reuse the catalog id, got %q", event.SourceID)
	}
}

func TestEnterWithMedalUsesFanSourceID(t *testing.T) {
	parser := testParser()
	runtime := &fakeRuntime{}
	user := appendVarintField(nil, 1, 3)
	user = appendStringField(user, 2, "粉丝")
	user = appendStringField(user, 4, `{"medalInfo":{"clubName":"糖芯蛋","level":16}}`)
	payload := appendBytesField(nil, 1, user)
	payload = appendVarintField(payload, 2, time.Now().UnixMilli())

	parser.handlePush(scMessageAction, signalBody(signalEnterRoom, payload), runtime)

	if len(runtime.events) != 1 {
		t.Fatalf("expected one event, got %d", len(runtime.events))
	}
	event := runtime.events[0]
	if event.SourceID != "enter:fan" || event.Role != "粉丝团" {
		t.Fatalf("unexpected enter event: %+v", event)
	}
	if event.User.RoleLabel != "糖芯蛋 16" {
		t.Fatalf("unexpected role label %q", event.User.RoleLabel)
	}
}

func TestPlainEnterUsesNormalSourceID(t *testing.T) {
	parser := testParser()
	runtime := &fakeRuntime{}
	user := appendVarintField(nil, 1, 4)
	user = appendStringField(user, 2, "路人")
	payload := appendBytesField(nil, 1, user)

	parser.handlePush(scMessageAction, signalBody(signalEnterRoom, payload), runtime)

	if len(runtime.events) != 1 || runtime.events[0].SourceID != "enter:normal" {
		t.Fatalf("unexpected events: %+v", runtime.events)
	}
}

func TestDisplayInfoBecomesRoomStats(t *testing.T) {
	parser := testParser()
	runtime := &fakeRuntime{}
	payload := appendStringField(nil, 1, "109")
	payload = appendStringField(payload, 2, "2122")

	parser.handlePush(scMessageState, signalBody(signalDisplayInfo, payload), runtime)

	if len(runtime.events) != 1 {
		t.Fatalf("expected one event, got %d", len(runtime.events))
	}
	event := runtime.events[0]
	if event.Room == nil {
		t.Fatal("room stats were not set")
	}
	if event.Room.Online != 109 || event.Room.Text != "109" || event.Room.Metric != domain.RoomMetricWatching {
		t.Fatalf("unexpected room stats: %+v", event.Room)
	}
	if event.Kind != "" {
		t.Fatalf("room stats must not create a message, got kind %q", event.Kind)
	}
}

func TestJoinClubBecomesMembership(t *testing.T) {
	parser := testParser()
	runtime := &fakeRuntime{}
	fans := appendVarintField(nil, 1, 5)
	fans = appendStringField(fans, 2, "新粉丝")
	uper := appendVarintField(nil, 1, 9)
	uper = appendStringField(uper, 2, "主播")
	payload := appendBytesField(nil, 1, fans)
	payload = appendBytesField(payload, 2, uper)
	payload = appendVarintField(payload, 3, time.Now().UnixMilli())

	parser.handlePush(scMessageAction, signalBody(signalJoinClub, payload), runtime)

	if len(runtime.events) != 1 {
		t.Fatalf("expected one event, got %d", len(runtime.events))
	}
	event := runtime.events[0]
	if event.Kind != domain.KindMembership || event.SourceID != "fans_club" || event.User.Name != "新粉丝" {
		t.Fatalf("unexpected membership event: %+v", event)
	}
}

func TestRecentCommentsAreNotReplayed(t *testing.T) {
	parser := testParser()
	runtime := &fakeRuntime{}
	payload := appendStringField(nil, 1, "很久以前")

	parser.handlePush(scMessageState, signalBody(signalRecentComment, payload), runtime)

	if len(runtime.events) != 0 {
		t.Fatalf("recent comments must not be replayed, got %d events", len(runtime.events))
	}
}

func TestEmptyCommentIsDropped(t *testing.T) {
	parser := testParser()
	runtime := &fakeRuntime{}
	user := appendVarintField(nil, 1, 6)
	user = appendStringField(user, 2, "静默")
	payload := appendStringField(nil, 1, "   ")
	payload = appendBytesField(payload, 3, user)

	parser.handlePush(scMessageAction, signalBody(signalComment, payload), runtime)

	if len(runtime.events) != 0 {
		t.Fatalf("an empty comment must be dropped, got %d events", len(runtime.events))
	}
}

func TestCatalogConversionUsesAcCoins(t *testing.T) {
	entries := []giftEntry{
		{ID: 17, Name: "快乐水", Price: 1, PayType: 1, PngPic: []imageNode{{URL: "http://example.invalid/a.png"}}},
		{ID: 1, Name: "香蕉", Price: 1, PayType: 2},
		{ID: 0, Name: "坏数据", Price: 10, PayType: 1},
		{ID: 61, Name: "  ", Price: 10, PayType: 1},
	}
	source := &Source{logger: slog.New(slog.NewTextHandler(io.Discard, nil))}
	runtime := &fakeRuntime{needs: false}

	items := map[int64]giftInfo{}
	for _, entry := range entries {
		if entry.ID <= 0 || entry.Name == "" {
			continue
		}
		price := 0.0
		if entry.PayType != 2 && entry.Price > 0 {
			price = float64(entry.Price) / acfunCoinsPerCNY
		}
		items[entry.ID] = giftInfo{ID: entry.ID, Name: entry.Name, Price: price, IconURL: entry.icon()}
	}
	source.gifts.set(items)

	paid, ok := source.gifts.get(17)
	if !ok || paid.Price != 0.1 {
		t.Fatalf("unexpected paid gift: %+v", paid)
	}
	if paid.IconURL != "https://example.invalid/a.png" {
		t.Fatalf("icon should be upgraded to https, got %q", paid.IconURL)
	}
	free, ok := source.gifts.get(1)
	if !ok || free.Price != 0 {
		t.Fatalf("a free gift must have no price: %+v", free)
	}
	runtime.needs = false
	if runtime.saves != 0 {
		t.Fatal("the catalog must not be saved without a runtime save")
	}
}
