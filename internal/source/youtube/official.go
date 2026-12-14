package youtube

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/ohmykreee/live-rechat/internal/domain"
	"github.com/ohmykreee/live-rechat/internal/source"
)

const dataAPIBase = "https://youtube.googleapis.com/youtube/v3"

// liveChatMessagesListCost is the documented quota cost of one poll.
const liveChatMessagesListCost = 5

// idleRetryDelay keeps a finished or not-yet-live broadcast from spending the
// daily quota on repeated lookups.
const idleRetryDelay = 5 * time.Minute

var errNotLive = errors.New("the YouTube broadcast is not live; wait for the broadcast to start")
var errChatDisabled = errors.New("live chat is disabled for this YouTube broadcast")

type apiErrorBody struct {
	Error struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
		Errors  []struct {
			Reason  string `json:"reason"`
			Message string `json:"message"`
		} `json:"errors"`
	} `json:"error"`
}

type videoListResponse struct {
	Items []struct {
		Snippet struct {
			Title                string `json:"title"`
			LiveBroadcastContent string `json:"liveBroadcastContent"`
		} `json:"snippet"`
		LiveStreamingDetails struct {
			ActiveLiveChatID  string `json:"activeLiveChatId"`
			ConcurrentViewers string `json:"concurrentViewers"`
			ActualStartTime   string `json:"actualStartTime"`
			ActualEndTime     string `json:"actualEndTime"`
		} `json:"liveStreamingDetails"`
	} `json:"items"`
}

type searchListResponse struct {
	Items []struct {
		ID struct {
			VideoID string `json:"videoId"`
		} `json:"id"`
	} `json:"items"`
}

type channelsListResponse struct {
	Items []struct {
		ID string `json:"id"`
	} `json:"items"`
}

type liveChatListResponse struct {
	NextPageToken         string            `json:"nextPageToken"`
	PollingIntervalMillis int               `json:"pollingIntervalMillis"`
	OfflineAt             string            `json:"offlineAt"`
	Items                 []liveChatMessage `json:"items"`
}

type liveChatMessage struct {
	ID      string `json:"id"`
	Snippet struct {
		Type               string    `json:"type"`
		PublishedAt        time.Time `json:"publishedAt"`
		DisplayMessage     string    `json:"displayMessage"`
		TextMessageDetails struct {
			MessageText string `json:"messageText"`
		} `json:"textMessageDetails"`
		SuperChatDetails struct {
			AmountMicros        string `json:"amountMicros"`
			Currency            string `json:"currency"`
			AmountDisplayString string `json:"amountDisplayString"`
			UserComment         string `json:"userComment"`
			Tier                int    `json:"tier"`
		} `json:"superChatDetails"`
		SuperStickerDetails struct {
			AmountMicros         string `json:"amountMicros"`
			Currency             string `json:"currency"`
			AmountDisplayString  string `json:"amountDisplayString"`
			Tier                 int    `json:"tier"`
			SuperStickerMetadata struct {
				StickerID       string `json:"stickerId"`
				AltText         string `json:"altText"`
				AltTextLanguage string `json:"altTextLanguage"`
			} `json:"superStickerMetadata"`
		} `json:"superStickerDetails"`
		NewSponsorDetails struct {
			MemberLevelName string `json:"memberLevelName"`
			IsUpgrade       bool   `json:"isUpgrade"`
		} `json:"newSponsorDetails"`
		MemberMilestoneChatDetails struct {
			MemberLevelName string `json:"memberLevelName"`
			MemberMonth     int    `json:"memberMonth"`
			UserComment     string `json:"userComment"`
		} `json:"memberMilestoneChatDetails"`
		MembershipGiftingDetails struct {
			GiftMembershipsCount     int    `json:"giftMembershipsCount"`
			GiftMembershipsLevelName string `json:"giftMembershipsLevelName"`
		} `json:"membershipGiftingDetails"`
		GiftMembershipReceivedDetails struct {
			GifterChannelID                      string `json:"gifterChannelId"`
			MemberLevelName                      string `json:"memberLevelName"`
			AssociatedMembershipGiftingMessageID string `json:"associatedMembershipGiftingMessageId"`
		} `json:"giftMembershipReceivedDetails"`
		GiftDetails struct {
			GiftName     string `json:"giftName"`
			JewelsAmount int    `json:"jewelsAmount"`
			ComboCount   int    `json:"comboCount"`
			AltText      string `json:"altText"`
		} `json:"giftDetails"`
	} `json:"snippet"`
	AuthorDetails struct {
		ChannelID       string `json:"channelId"`
		ChannelURL      string `json:"channelUrl"`
		DisplayName     string `json:"displayName"`
		ProfileImageURL string `json:"profileImageUrl"`
		IsVerified      bool   `json:"isVerified"`
		IsChatOwner     bool   `json:"isChatOwner"`
		IsChatSponsor   bool   `json:"isChatSponsor"`
		IsChatModerator bool   `json:"isChatModerator"`
	} `json:"authorDetails"`
}

func (s *Source) runOfficial(ctx context.Context, rt source.Runtime) error {
	client := s.client()
	// A channel target needs search.list to find the live video, and that
	// method has its own 100 calls per day budget.
	idle := idleRetryDelay
	if parseVideoID(s.cfg.Target) == "" {
		idle = 15 * time.Minute
	}
	quotaUsed := 0
	liveChatID, title, viewers, err := s.resolveOfficialLiveChat(ctx, client, &quotaUsed)
	if err != nil {
		if isIdleError(err) {
			rt.Warn(err.Error())
			_ = wait(ctx, idle)
		}
		return err
	}
	emitViewerStats(rt, viewers)
	rt.Connected(fmt.Sprintf("connected to YouTube live chat %q (connect cost: %d quota units)", title, quotaUsed))
	s.logger.Info("youtube live chat connected", "method", "official", "live_chat_id", liveChatID, "quota_units", quotaUsed)

	pageToken := ""
	connected := false
	for {
		response, err := s.fetchLiveChatPage(ctx, client, liveChatID, pageToken)
		if err != nil {
			if failure, ok := asAPIFailure(err); ok {
				if failure.hasReason("rateLimitExceeded") {
					if waitErr := wait(ctx, s.pollInterval()); waitErr != nil {
						return waitErr
					}
					continue
				}
				if failure.hasReason("liveChatEnded") || failure.hasReason("liveChatDisabled") {
					rt.Warn(failure.Message)
					_ = wait(ctx, idle)
					return errChatEnded
				}
				if failure.hasReason("pageTokenInvalid") {
					return errors.New("YouTube rejected the chat position, reconnecting")
				}
				if failure.hasReason("quotaExceeded") {
					rt.Warn(failure.Message)
					_ = wait(ctx, idle)
				}
			}
			return err
		}
		quotaUsed += liveChatMessagesListCost
		if response.OfflineAt != "" {
			_ = wait(ctx, idle)
			return errChatEnded
		}
		for _, item := range response.Items {
			if !s.firstSeen(item.ID) {
				continue
			}
			for _, event := range officialEvents(item) {
				rt.Emit(event)
			}
		}
		if !connected {
			connected = true
			rt.Connected(fmt.Sprintf("connected to YouTube live chat %q (connect cost: %d quota units)", title, quotaUsed))
		}
		pageToken = response.NextPageToken
		interval := s.pollInterval()
		if response.PollingIntervalMillis > 0 {
			if server := time.Duration(response.PollingIntervalMillis) * time.Millisecond; server > interval {
				interval = server
			}
		}
		if err := wait(ctx, interval); err != nil {
			return err
		}
	}
}

func isIdleError(err error) bool {
	if errors.Is(err, errNotLive) || errors.Is(err, errChatEnded) || errors.Is(err, errChatDisabled) {
		return true
	}
	if failure, ok := asAPIFailure(err); ok {
		return failure.hasReason("quotaExceeded") || failure.hasReason("liveChatEnded") || failure.hasReason("liveChatDisabled")
	}
	return false
}

func (s *Source) resolveOfficialLiveChat(ctx context.Context, client *http.Client, quotaUsed *int) (liveChatID, title, viewers string, err error) {
	target := strings.TrimSpace(s.cfg.Target)
	if target == "" {
		return "", "", "", errors.New("enter a YouTube video, live URL or channel first")
	}
	videoID := parseVideoID(target)
	if videoID == "" {
		ref := parseChannelRef(target)
		if ref.id == "" && ref.handle == "" && ref.username == "" {
			return "", "", "", errors.New("enter a YouTube video URL, channel URL or @handle, then try again")
		}
		channelID, resolveErr := s.resolveChannelID(ctx, client, ref, quotaUsed)
		if resolveErr != nil {
			return "", "", "", resolveErr
		}
		videoID, resolveErr = s.findLiveVideo(ctx, client, channelID, quotaUsed)
		if resolveErr != nil {
			return "", "", "", resolveErr
		}
	}
	details, err := s.fetchVideoDetails(ctx, client, videoID, quotaUsed)
	if err != nil {
		return "", "", "", err
	}
	if strings.TrimSpace(details.ActiveLiveChatID) == "" {
		if details.ActualEndTime != "" {
			return "", "", "", errChatEnded
		}
		if details.LiveBroadcastContent == "live" {
			return "", "", "", errChatDisabled
		}
		return "", "", "", errNotLive
	}
	return details.ActiveLiveChatID, details.Title, details.ConcurrentViewers, nil
}

type videoDetails struct {
	Title                string
	LiveBroadcastContent string
	ActiveLiveChatID     string
	ConcurrentViewers    string
	ActualEndTime        string
}

func (s *Source) resolveChannelID(ctx context.Context, client *http.Client, ref channelRef, quotaUsed *int) (string, error) {
	if ref.id != "" {
		return ref.id, nil
	}
	query := url.Values{"part": {"id"}}
	if ref.handle != "" {
		query.Set("forHandle", ref.handle)
	} else {
		query.Set("forUsername", ref.username)
	}
	var response channelsListResponse
	if err := s.apiGet(ctx, client, dataAPIBase+"/channels", query, &response); err != nil {
		return "", err
	}
	*quotaUsed = *quotaUsed + 1
	if len(response.Items) == 0 {
		return "", errors.New("YouTube did not find that channel; check the channel URL or @handle")
	}
	return response.Items[0].ID, nil
}

func (s *Source) findLiveVideo(ctx context.Context, client *http.Client, channelID string, quotaUsed *int) (string, error) {
	query := url.Values{
		"part":       {"snippet"},
		"channelId":  {channelID},
		"eventType":  {"live"},
		"type":       {"video"},
		"maxResults": {"5"},
	}
	var response searchListResponse
	if err := s.apiGet(ctx, client, dataAPIBase+"/search", query, &response); err != nil {
		return "", err
	}
	*quotaUsed = *quotaUsed + 1
	for _, item := range response.Items {
		if item.ID.VideoID != "" {
			return item.ID.VideoID, nil
		}
	}
	return "", errNotLive
}

func (s *Source) fetchVideoDetails(ctx context.Context, client *http.Client, videoID string, quotaUsed *int) (videoDetails, error) {
	query := url.Values{
		"part": {"snippet,liveStreamingDetails"},
		"id":   {videoID},
	}
	var response videoListResponse
	if err := s.apiGet(ctx, client, dataAPIBase+"/videos", query, &response); err != nil {
		return videoDetails{}, err
	}
	*quotaUsed = *quotaUsed + 1
	if len(response.Items) == 0 {
		return videoDetails{}, errors.New("YouTube did not find that video; check the link and try again")
	}
	item := response.Items[0]
	return videoDetails{
		Title:                item.Snippet.Title,
		LiveBroadcastContent: item.Snippet.LiveBroadcastContent,
		ActiveLiveChatID:     item.LiveStreamingDetails.ActiveLiveChatID,
		ConcurrentViewers:    item.LiveStreamingDetails.ConcurrentViewers,
		ActualEndTime:        item.LiveStreamingDetails.ActualEndTime,
	}, nil
}

func (s *Source) fetchLiveChatPage(ctx context.Context, client *http.Client, liveChatID, pageToken string) (liveChatListResponse, error) {
	query := url.Values{
		"liveChatId":       {liveChatID},
		"part":             {"id,snippet,authorDetails"},
		"maxResults":       {"200"},
		"profileImageSize": {"88"},
	}
	if pageToken != "" {
		query.Set("pageToken", pageToken)
	}
	var response liveChatListResponse
	err := s.apiGet(ctx, client, dataAPIBase+"/liveChat/messages", query, &response)
	return response, err
}

// apiGet performs one Data API request and converts Google errors into
// actionable messages.
func (s *Source) apiGet(ctx context.Context, client *http.Client, endpoint string, query url.Values, out any) error {
	query.Set("key", strings.TrimSpace(s.cfg.APIKey))
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint+"?"+query.Encode(), nil)
	if err != nil {
		return errors.New("cannot prepare the YouTube request, try again")
	}
	request.Header.Set("Accept", "application/json")
	response, err := client.Do(request)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return errors.New("cannot reach YouTube, check the network and try again")
	}
	defer response.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(response.Body, 8<<20))
	if err != nil {
		return errors.New("cannot read the YouTube response, try again later")
	}
	if response.StatusCode != http.StatusOK {
		return decodeAPIFailure(response.StatusCode, raw)
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return errors.New("YouTube returned unreadable data, try again later")
	}
	return nil
}

func decodeAPIFailure(status int, raw []byte) error {
	var body apiErrorBody
	_ = json.Unmarshal(raw, &body)
	failure := &apiFailure{Status: status, Message: strings.TrimSpace(body.Error.Message)}
	for _, item := range body.Error.Errors {
		if item.Reason != "" {
			failure.Reasons = append(failure.Reasons, item.Reason)
		}
	}
	switch {
	case failure.hasReason("quotaExceeded"):
		failure.Message = "the YouTube Data API daily quota is exhausted; wait for the Pacific midnight reset or raise the quota, then reconnect"
	case failure.hasReason("rateLimitExceeded"):
		failure.Message = "YouTube asked to slow down live chat polling; the client will retry"
	case failure.hasReason("liveChatEnded"):
		failure.Message = "the YouTube live chat ended"
	case failure.hasReason("liveChatDisabled"):
		failure.Message = "live chat is disabled for this YouTube broadcast"
	case failure.hasReason("liveChatNotFound"), failure.hasReason("videoNotFound"):
		failure.Message = "YouTube did not find that live chat; check the video link and try again"
	case failure.hasReason("pageTokenInvalid"):
		failure.Message = "YouTube rejected the chat position"
	case failure.hasReason("authTokenExpired"), failure.hasReason("invalidCredentials"), failure.hasReason("loginRequired"):
		failure.Message = "the YouTube credentials are not accepted; check the API key restrictions"
	case failure.hasReason("forbidden"), failure.hasReason("insufficientPermissions"):
		failure.Message = "the YouTube API key or account is not allowed to read this live chat; check API key restrictions or use a members-only capable login"
	case failure.Message == "":
		failure.Message = fmt.Sprintf("YouTube returned status %d, try again later", status)
	}
	return failure
}

func officialEvents(item liveChatMessage) []domain.Event {
	author := item.AuthorDetails
	user := domain.User{
		ID:        author.ChannelID,
		Name:      strings.TrimSpace(author.DisplayName),
		Avatar:    normalizeThumbnailURL(author.ProfileImageURL),
		RoleLabel: authorRoleLabel(author.IsChatOwner, author.IsChatModerator, author.IsChatSponsor, author.IsVerified),
	}
	occurred := item.Snippet.PublishedAt
	if occurred.IsZero() {
		occurred = time.Now()
	}
	metadata := map[string]any{"message_id": item.ID}
	switch item.Snippet.Type {
	case "textMessageEvent":
		content := strings.TrimSpace(item.Snippet.TextMessageDetails.MessageText)
		if content == "" {
			content = strings.TrimSpace(item.Snippet.DisplayMessage)
		}
		if content == "" {
			return nil
		}
		return []domain.Event{{
			Platform: domain.PlatformYouTube, Source: "api", Kind: domain.KindMessage,
			Content: content, User: user, OccurredAt: occurred, Metadata: metadata,
		}}
	case "superChatEvent":
		details := item.Snippet.SuperChatDetails
		amount := microsToAmount(details.AmountMicros)
		metadata["tier"] = details.Tier
		metadata["amount_display"] = details.AmountDisplayString
		return []domain.Event{{
			Platform: domain.PlatformYouTube, Source: "api", Kind: domain.KindPaidTop,
			SourceID: "super_chat", Descriptor: "Super Chat", Action: "Super Chat",
			Content: details.UserComment, User: user, Amount: amount, Currency: details.Currency,
			Count: 1, OccurredAt: occurred, Metadata: metadata,
		}}
	case "superStickerEvent":
		details := item.Snippet.SuperStickerDetails
		amount := microsToAmount(details.AmountMicros)
		name := strings.TrimSpace(details.SuperStickerMetadata.AltText)
		if name == "" {
			name = "Super Sticker"
		}
		metadata["tier"] = details.Tier
		metadata["sticker_id"] = details.SuperStickerMetadata.StickerID
		metadata["amount_display"] = details.AmountDisplayString
		return []domain.Event{{
			Platform: domain.PlatformYouTube, Source: "api", Kind: domain.KindGift,
			SourceID: "super_sticker", Descriptor: name, Item: name, Action: "送出 Super Sticker",
			User: user, Amount: amount, Currency: details.Currency, Count: 1,
			OccurredAt: occurred, Metadata: metadata,
		}}
	case "newSponsorEvent":
		details := item.Snippet.NewSponsorDetails
		role := strings.TrimSpace(details.MemberLevelName)
		if role == "" {
			role = "频道会员"
		}
		sourceID := "membership"
		if details.IsUpgrade {
			sourceID = "membership:upgrade"
		}
		return []domain.Event{{
			Platform: domain.PlatformYouTube, Source: "api", Kind: domain.KindMembership,
			SourceID: sourceID, Descriptor: role, Action: "成为频道会员", Role: role,
			User: user, Count: 1, OccurredAt: occurred, Metadata: metadata,
		}}
	case "memberMilestoneChatEvent":
		details := item.Snippet.MemberMilestoneChatDetails
		role := strings.TrimSpace(details.MemberLevelName)
		if role == "" {
			role = "频道会员"
		}
		metadata["member_month"] = details.MemberMonth
		return []domain.Event{{
			Platform: domain.PlatformYouTube, Source: "api", Kind: domain.KindMembership,
			SourceID: "membership:milestone", Descriptor: role, Action: "会员里程碑",
			Content: details.UserComment, Role: role, User: user, Count: details.MemberMonth,
			OccurredAt: occurred, Metadata: metadata,
		}}
	case "membershipGiftingEvent":
		details := item.Snippet.MembershipGiftingDetails
		role := strings.TrimSpace(details.GiftMembershipsLevelName)
		if role == "" {
			role = "频道会员"
		}
		return []domain.Event{{
			Platform: domain.PlatformYouTube, Source: "api", Kind: domain.KindMembership,
			SourceID: "membership:gift", Descriptor: role, Action: "赠送会员",
			Role: role, User: user, Count: details.GiftMembershipsCount,
			OccurredAt: occurred, Metadata: metadata,
		}}
	case "giftMembershipReceivedEvent":
		details := item.Snippet.GiftMembershipReceivedDetails
		role := strings.TrimSpace(details.MemberLevelName)
		if role == "" {
			role = "频道会员"
		}
		metadata["gifter_channel_id"] = details.GifterChannelID
		return []domain.Event{{
			Platform: domain.PlatformYouTube, Source: "api", Kind: domain.KindMembership,
			SourceID: "membership:gift_received", Descriptor: role, Action: "收到会员赠送",
			Role: role, User: user, Count: 1, OccurredAt: occurred, Metadata: metadata,
		}}
	case "giftEvent":
		details := item.Snippet.GiftDetails
		name := strings.TrimSpace(details.GiftName)
		if name == "" {
			name = "YouTube 礼物"
		}
		count := details.ComboCount
		if count <= 0 {
			count = 1
		}
		metadata["jewels"] = details.JewelsAmount
		return []domain.Event{{
			Platform: domain.PlatformYouTube, Source: "api", Kind: domain.KindGift,
			SourceID: "gift:" + name, Descriptor: name, Item: name, Action: "赠送礼物",
			User: user, Count: count, OccurredAt: occurred, Metadata: metadata,
		}}
	default:
		return nil
	}
}

func microsToAmount(raw string) float64 {
	value, err := strconv.ParseFloat(strings.TrimSpace(raw), 64)
	if err != nil || value <= 0 {
		return 0
	}
	return value / 1_000_000
}

func authorRoleLabel(owner, moderator, sponsor, verified bool) string {
	parts := []string{}
	if owner {
		parts = append(parts, "主播")
	}
	if moderator {
		parts = append(parts, "房管")
	}
	if sponsor {
		parts = append(parts, "会员")
	}
	if verified {
		parts = append(parts, "认证")
	}
	return strings.Join(parts, " · ")
}
