package youtube

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/ohmykreee/live-rechat/internal/domain"
	"github.com/ohmykreee/live-rechat/internal/source"
)

const (
	reverseLiveChatURL = "https://www.youtube.com/youtubei/v1/live_chat/get_live_chat"
	reverseOEmbedURL   = "https://www.youtube.com/oembed"
)

type reverseResponse struct {
	ResponseContext struct {
		VisitorData string            `json:"visitorData"`
		Errors      []json.RawMessage `json:"errors"`
	} `json:"responseContext"`
	ContinuationContents *struct {
		LiveChatContinuation *struct {
			Continuations []map[string]json.RawMessage `json:"continuations"`
			Actions       []struct {
				AddChatItemAction *struct {
					Item map[string]json.RawMessage `json:"item"`
				} `json:"addChatItemAction"`
			} `json:"actions"`
		} `json:"liveChatContinuation"`
	} `json:"continuationContents"`
}

type continuationData struct {
	Continuation string `json:"continuation"`
	TimeoutMS    int    `json:"timeoutMs"`
}

type thumbnail struct {
	URL string `json:"url"`
}

type messageRun struct {
	Text  string `json:"text"`
	Emoji *struct {
		EmojiID   string   `json:"emojiId"`
		Shortcuts []string `json:"shortcuts"`
		Image     struct {
			Thumbnails []thumbnail `json:"thumbnails"`
		} `json:"image"`
	} `json:"emoji"`
}

type chatRenderer struct {
	ID            string `json:"id"`
	TimestampUsec string `json:"timestampUsec"`
	AuthorName    struct {
		SimpleText string `json:"simpleText"`
	} `json:"authorName"`
	AuthorPhoto struct {
		Thumbnails []thumbnail `json:"thumbnails"`
	} `json:"authorPhoto"`
	AuthorExternalChannelID string `json:"authorExternalChannelId"`
	AuthorBadges            []struct {
		LiveChatAuthorBadgeRenderer struct {
			Icon struct {
				IconType string `json:"iconType"`
			} `json:"icon"`
			CustomThumbnail struct {
				Thumbnails []thumbnail `json:"thumbnails"`
			} `json:"customThumbnail"`
		} `json:"liveChatAuthorBadgeRenderer"`
	} `json:"authorBadges"`
	Message struct {
		Runs []messageRun `json:"runs"`
	} `json:"message"`
	PurchaseAmountText struct {
		SimpleText string `json:"simpleText"`
	} `json:"purchaseAmountText"`
	HeaderSubtext struct {
		Runs []messageRun `json:"runs"`
	} `json:"headerSubtext"`
	Sticker struct {
		Thumbnails []thumbnail `json:"thumbnails"`
	} `json:"sticker"`
	EventText struct {
		Runs []messageRun `json:"runs"`
	} `json:"eventText"`
	DetailText struct {
		SimpleText string `json:"simpleText"`
	} `json:"detailText"`
	BodyBackgroundColor json.Number `json:"bodyBackgroundColor"`
}

func (s *Source) runWeb(ctx context.Context, rt source.Runtime) error {
	client := s.client()
	videoID := parseVideoID(s.cfg.Target)
	if videoID == "" {
		return errors.New("the web method needs a YouTube video or live URL; channel URLs are only supported by the official method")
	}
	channelID, err := s.resolveReverseChannelID(ctx, client, videoID)
	if err != nil {
		return err
	}
	continuation := buildLiveContinuation(videoID, channelID, time.Now())
	visitorData := ""
	connected := false
	for {
		response, err := s.fetchReverseLiveChat(ctx, client, continuation, visitorData)
		if err != nil {
			if errors.Is(err, errChatEnded) || errors.Is(err, errNotLive) {
				rt.Warn(err.Error())
				_ = wait(ctx, idleRetryDelay)
			}
			return err
		}
		if response.ResponseContext.VisitorData != "" {
			visitorData = response.ResponseContext.VisitorData
		}
		if len(response.ResponseContext.Errors) > 0 {
			return errors.New("YouTube rejected the live chat request; check the video and try again later")
		}
		if response.ContinuationContents == nil || response.ContinuationContents.LiveChatContinuation == nil {
			rt.Warn(errChatEnded.Error())
			_ = wait(ctx, idleRetryDelay)
			return errChatEnded
		}
		chat := response.ContinuationContents.LiveChatContinuation
		for _, action := range chat.Actions {
			if action.AddChatItemAction == nil {
				continue
			}
			item := action.AddChatItemAction.Item
			if !s.firstSeen(reverseItemID(item)) {
				continue
			}
			for _, event := range reverseItemEvents(item) {
				rt.Emit(event)
			}
		}
		next, timeout, ended, err := nextContinuation(chat.Continuations)
		if err != nil {
			return err
		}
		if ended {
			rt.Warn(errChatEnded.Error())
			_ = wait(ctx, idleRetryDelay)
			return errChatEnded
		}
		continuation = next
		if !connected {
			connected = true
			rt.Connected(fmt.Sprintf("connected to YouTube live chat (web, video %s)", videoID))
			s.logger.Info("youtube live chat connected", "method", "web", "video", videoID)
		}
		interval := s.pollInterval()
		if timeout > 0 {
			if server := time.Duration(timeout) * time.Millisecond; server < interval {
				interval = server
			}
		}
		if err := wait(ctx, interval); err != nil {
			return err
		}
	}
}

func (s *Source) fetchReverseLiveChat(ctx context.Context, client *http.Client, continuation, visitorData string) (reverseResponse, error) {
	var response reverseResponse
	payload := map[string]any{
		"context": map[string]any{
			"client": map[string]any{
				"visitorData":   visitorData,
				"userAgent":     defaultUserAgent,
				"clientName":    "WEB",
				"clientVersion": reverseClientVersion(time.Now()),
			},
		},
		"continuation": continuation,
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return response, errors.New("cannot prepare the YouTube live chat request")
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, reverseLiveChatURL, bytes.NewReader(raw))
	if err != nil {
		return response, errors.New("cannot prepare the YouTube live chat request")
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json")
	request.Header.Set("User-Agent", defaultUserAgent)
	httpResponse, err := client.Do(request)
	if err != nil {
		if ctx.Err() != nil {
			return response, ctx.Err()
		}
		return response, errors.New("cannot reach YouTube, check the network and try again")
	}
	defer httpResponse.Body.Close()
	body, err := io.ReadAll(io.LimitReader(httpResponse.Body, 16<<20))
	if err != nil {
		return response, errors.New("cannot read the YouTube response, try again later")
	}
	if httpResponse.StatusCode != http.StatusOK {
		return response, fmt.Errorf("YouTube returned status %d; check the video link and try again", httpResponse.StatusCode)
	}
	if err := json.Unmarshal(body, &response); err != nil {
		return response, errors.New("YouTube returned unreadable live chat data, try again later")
	}
	return response, nil
}

func reverseClientVersion(now time.Time) string {
	return "2." + now.AddDate(0, 0, -1).Format("20060102") + ".01.00"
}

func nextContinuation(items []map[string]json.RawMessage) (string, int, bool, error) {
	if len(items) == 0 {
		return "", 0, false, errors.New("YouTube returned no live chat continuation, reconnecting")
	}
	for _, key := range []string{"invalidationContinuationData", "timedContinuationData", "reloadContinuationData", "liveChatReplayContinuationData"} {
		raw, ok := items[0][key]
		if !ok {
			continue
		}
		var data continuationData
		if err := json.Unmarshal(raw, &data); err != nil || data.Continuation == "" {
			return "", 0, false, errors.New("YouTube returned an unreadable live chat continuation, reconnecting")
		}
		timeout := data.TimeoutMS
		if timeout <= 0 {
			timeout = 5000
		}
		return data.Continuation, timeout, false, nil
	}
	if _, ok := items[0]["playerSeekContinuationData"]; ok {
		return "", 0, true, nil
	}
	for key := range items[0] {
		return "", 0, false, fmt.Errorf("YouTube returned an unknown live chat continuation %q, reconnecting", key)
	}
	return "", 0, false, errors.New("YouTube returned an empty live chat continuation, reconnecting")
}

var reverseChannelPattern = regexp.MustCompile(`"channelId"\s*:\s*"([A-Za-z0-9_-]{24})"`)
var reverseExternalIDPattern = regexp.MustCompile(`"externalId"\s*:\s*"(UC[0-9A-Za-z_-]{22})"`)
var reverseOEmbedChannelPattern = regexp.MustCompile(`/channel/(UC[0-9A-Za-z_-]{22})`)

// resolveReverseChannelID finds the channel id the video belongs to. The live
// chat continuation needs it; YouTube exposes it through oEmbed and page data
// rather than a documented endpoint.
func (s *Source) resolveReverseChannelID(ctx context.Context, client *http.Client, videoID string) (string, error) {
	oembed := reverseOEmbedURL + "?url=" + url.QueryEscape("https://www.youtube.com/watch?v="+videoID) + "&format=json"
	if body, err := s.getPage(ctx, client, oembed, defaultUserAgent); err == nil {
		var payload struct {
			AuthorURL string `json:"author_url"`
		}
		if json.Unmarshal(body, &payload) == nil && payload.AuthorURL != "" {
			if match := reverseOEmbedChannelPattern.FindStringSubmatch(payload.AuthorURL); len(match) == 2 {
				return match[1], nil
			}
			if about, err := s.getPage(ctx, client, strings.TrimSuffix(payload.AuthorURL, "/")+"/about", defaultUserAgent); err == nil {
				if match := reverseExternalIDPattern.FindStringSubmatch(string(about)); len(match) == 2 {
					return match[1], nil
				}
			}
		}
	}
	if body, err := s.getPage(ctx, client, "https://www.youtube.com/embed/"+videoID, defaultUserAgent); err == nil {
		if match := reverseChannelPattern.FindStringSubmatch(string(body)); len(match) == 2 {
			return match[1], nil
		}
	}
	mobileUA := "Mozilla/5.0 (Linux; Android 13) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Mobile Safari/537.36"
	if body, err := s.getPage(ctx, client, "https://m.youtube.com/watch?v="+videoID, mobileUA); err == nil {
		if match := reverseChannelPattern.FindStringSubmatch(string(body)); len(match) == 2 {
			return match[1], nil
		}
	}
	return "", errors.New("cannot find the YouTube channel for that video; check that the video is a public live broadcast")
}

func (s *Source) getPage(ctx context.Context, client *http.Client, endpoint, userAgent string) ([]byte, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("User-Agent", userAgent)
	request.Header.Set("Accept-Language", "en-US,en;q=0.9")
	response, err := client.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("status %d", response.StatusCode)
	}
	return io.ReadAll(io.LimitReader(response.Body, 8<<20))
}

func reverseItemID(item map[string]json.RawMessage) string {
	for _, candidate := range reverseRendererKeys {
		raw, ok := item[candidate]
		if !ok {
			continue
		}
		var identified struct {
			ID string `json:"id"`
		}
		if json.Unmarshal(raw, &identified) == nil {
			return identified.ID
		}
	}
	return ""
}

var reverseRendererKeys = []string{
	"liveChatTextMessageRenderer",
	"liveChatPaidMessageRenderer",
	"liveChatPaidStickerRenderer",
	"liveChatMembershipItemRenderer",
	"liveChatLegacyPaidMessageRenderer",
	"liveChatDonationAnnouncementRenderer",
}

func reverseItemEvents(item map[string]json.RawMessage) []domain.Event {
	if len(item) == 0 {
		return nil
	}
	key := ""
	var raw json.RawMessage
	for _, candidate := range reverseRendererKeys {
		if value, ok := item[candidate]; ok {
			key, raw = candidate, value
			break
		}
	}
	if key == "" {
		return nil
	}
	var renderer chatRenderer
	if err := json.Unmarshal(raw, &renderer); err != nil {
		return nil
	}
	user := reverseUser(renderer)
	occurred := reverseOccurred(renderer.TimestampUsec)
	metadata := map[string]any{"message_id": renderer.ID}
	switch key {
	case "liveChatTextMessageRenderer":
		content := strings.TrimSpace(runsText(renderer.Message.Runs))
		if content == "" {
			return nil
		}
		return []domain.Event{{
			Platform: domain.PlatformYouTube, Source: "web", Kind: domain.KindMessage,
			Content: content, User: user, OccurredAt: occurred, Metadata: metadata,
		}}
	case "liveChatPaidMessageRenderer":
		amount, currency := parseDisplayAmount(renderer.PurchaseAmountText.SimpleText)
		if renderer.BodyBackgroundColor != "" {
			metadata["background_color"] = renderer.BodyBackgroundColor.String()
		}
		return []domain.Event{{
			Platform: domain.PlatformYouTube, Source: "web", Kind: domain.KindPaidTop,
			SourceID: "super_chat", Descriptor: "Super Chat", Action: "Super Chat",
			Content: runsText(renderer.Message.Runs), User: user, Amount: amount, Currency: currency,
			Count: 1, OccurredAt: occurred, Metadata: metadata,
		}}
	case "liveChatPaidStickerRenderer":
		amount, currency := parseDisplayAmount(renderer.PurchaseAmountText.SimpleText)
		name := "Super Sticker"
		if len(renderer.Sticker.Thumbnails) > 0 {
			metadata["sticker_url"] = normalizeThumbnailURL(renderer.Sticker.Thumbnails[0].URL)
		}
		return []domain.Event{{
			Platform: domain.PlatformYouTube, Source: "web", Kind: domain.KindGift,
			SourceID: "super_sticker", Descriptor: name, Item: name, Action: "送出 Super Sticker",
			User: user, Amount: amount, Currency: currency, Count: 1,
			OccurredAt: occurred, Metadata: metadata,
		}}
	case "liveChatMembershipItemRenderer":
		content := strings.TrimSpace(runsText(renderer.HeaderSubtext.Runs))
		if content == "" {
			content = "Welcome New Member!"
		}
		user.RoleLabel = joinRoleLabel(user.RoleLabel, "会员")
		return []domain.Event{{
			Platform: domain.PlatformYouTube, Source: "web", Kind: domain.KindMembership,
			SourceID: "membership", Descriptor: "频道会员", Action: "成为频道会员",
			Content: content, Role: "频道会员", User: user, Count: 1,
			OccurredAt: occurred, Metadata: metadata,
		}}
	case "liveChatLegacyPaidMessageRenderer":
		content := strings.TrimSpace(runsText(renderer.EventText.Runs))
		if detail := strings.TrimSpace(renderer.DetailText.SimpleText); detail != "" {
			content = strings.TrimSpace(content + " / " + detail)
		}
		return []domain.Event{{
			Platform: domain.PlatformYouTube, Source: "web", Kind: domain.KindMembership,
			SourceID: "membership", Descriptor: "频道会员", Action: "成为频道会员",
			Content: content, Role: "频道会员", User: user, Count: 1,
			OccurredAt: occurred, Metadata: metadata,
		}}
	case "liveChatDonationAnnouncementRenderer":
		return nil
	default:
		return nil
	}
}

func reverseUser(renderer chatRenderer) domain.User {
	user := domain.User{
		ID:     renderer.AuthorExternalChannelID,
		Name:   strings.TrimSpace(renderer.AuthorName.SimpleText),
		Avatar: "",
	}
	if len(renderer.AuthorPhoto.Thumbnails) > 1 {
		user.Avatar = normalizeThumbnailURL(renderer.AuthorPhoto.Thumbnails[1].URL)
	} else if len(renderer.AuthorPhoto.Thumbnails) == 1 {
		user.Avatar = normalizeThumbnailURL(renderer.AuthorPhoto.Thumbnails[0].URL)
	}
	for _, badge := range renderer.AuthorBadges {
		label := badge.LiveChatAuthorBadgeRenderer
		switch label.Icon.IconType {
		case "OWNER":
			user.RoleLabel = joinRoleLabel(user.RoleLabel, "主播")
		case "MODERATOR":
			user.RoleLabel = joinRoleLabel(user.RoleLabel, "房管")
		case "VERIFIED":
			user.RoleLabel = joinRoleLabel(user.RoleLabel, "认证")
		default:
			if len(label.CustomThumbnail.Thumbnails) > 0 {
				user.RoleLabel = joinRoleLabel(user.RoleLabel, "会员")
			}
		}
	}
	return user
}

func runsText(runs []messageRun) string {
	var builder strings.Builder
	for _, run := range runs {
		if run.Text != "" {
			builder.WriteString(run.Text)
			continue
		}
		if run.Emoji != nil {
			if len(run.Emoji.Shortcuts) > 0 && run.Emoji.Shortcuts[0] != "" {
				builder.WriteString(run.Emoji.Shortcuts[0])
			} else if run.Emoji.EmojiID != "" && !strings.Contains(run.Emoji.EmojiID, "/") {
				builder.WriteString(run.Emoji.EmojiID)
			}
		}
	}
	return builder.String()
}

func reverseOccurred(raw string) time.Time {
	value, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
	if err != nil || value <= 0 {
		return time.Now()
	}
	return time.UnixMicro(value)
}

func normalizeThumbnailURL(raw string) string {
	value := strings.TrimSpace(raw)
	switch {
	case strings.HasPrefix(strings.ToLower(value), "http://"):
		return "https://" + value[len("http://"):]
	case strings.HasPrefix(value, "//"):
		return "https:" + value
	default:
		return value
	}
}

func joinRoleLabel(current, addition string) string {
	if addition == "" {
		return current
	}
	if current == "" {
		return addition
	}
	for _, part := range strings.Split(current, " · ") {
		if part == addition {
			return current
		}
	}
	return current + " · " + addition
}

var amountPattern = regexp.MustCompile(`\d[\d,]*(?:\.\d+)?`)

var currencySymbols = map[string]string{
	"$": "USD", "US$": "USD", "A$": "AUD", "CA$": "CAD", "HK$": "HKD", "NT$": "TWD",
	"MX$": "MXN", "R$": "BRL", "S$": "SGD", "NZ$": "NZD",
	"¥": "CNY", "￥": "CNY", "CN¥": "CNY",
	"€": "EUR", "£": "GBP", "₹": "INR", "₩": "KRW", "₽": "RUB",
	"₺": "TRY", "₱": "PHP", "฿": "THB", "₫": "VND", "₪": "ILS",
}

func parseDisplayAmount(text string) (float64, string) {
	text = strings.TrimSpace(text)
	if text == "" {
		return 0, ""
	}
	match := amountPattern.FindString(text)
	if match == "" {
		return 0, ""
	}
	normalized := match
	if !strings.Contains(normalized, ".") {
		if comma := strings.LastIndex(normalized, ","); comma >= 0 && len(normalized)-comma == 3 {
			// One comma followed by two digits is a decimal comma, not a
			// thousands separator.
			normalized = strings.ReplaceAll(normalized, ",", ".")
		}
	}
	amount, err := strconv.ParseFloat(strings.ReplaceAll(normalized, ",", ""), 64)
	if err != nil {
		return 0, ""
	}
	symbol := strings.TrimSpace(strings.Replace(text, match, "", 1))
	currency := currencySymbols[symbol]
	if currency == "" {
		currency = strings.TrimSpace(strings.TrimSuffix(symbol, "\u00a0"))
	}
	return amount, currency
}
