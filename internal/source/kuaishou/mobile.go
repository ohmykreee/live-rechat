package kuaishou

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

const mobileUserAgent = "Mozilla/5.0 (iPhone; CPU iPhone OS 16_6 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/16.6 Mobile/15E148 Safari/604.1 Edg/122.0.0.0"

// Kuaishou's mobile H5 share page exposes a separate room bootstrap endpoint.
// It is used as a fallback when the desktop web API returns result=2 (risk
// control) or no usable websocket address.
var mobilePageBase = "https://live.kuaishou.com/u/"
var mobileByUserEndpoint = "https://v.m.chenzhongtech.com/rest/k/live/byUser?kpn=KUAISHOU&kpf=OUTSIDE_IOS_H5&captchaToken="

var mobileEIDPattern = regexp.MustCompile(`/fw/(?:live|photo)/([A-Za-z0-9_-]+)`)

type mobileRoomResponse struct {
	Result   int    `json:"result"`
	ErrorMsg string `json:"error_msg"`
	Token    string `json:"token"`
	// H5 payloads put the stream id under liveStream.liveStreamId; some
	// versions expose the plain id instead.
	LiveStream struct {
		LiveStreamID string `json:"liveStreamId"`
		ID           string `json:"id"`
	} `json:"liveStream"`
	WebSocketAddresses []string `json:"webSocketAddresses"`
	Author             struct {
		Name string `json:"name"`
	} `json:"author"`
}

func (s *Source) fetchMobileRoomInfo(ctx context.Context, client *http.Client, principal, pageURL string) (roomInfo, error) {
	ctx, cancel := context.WithTimeout(ctx, mobileTimeout)
	defer cancel()
	eid, finalURL, err := s.fetchMobilePage(ctx, client, principal, pageURL)
	if err != nil {
		return roomInfo{}, err
	}
	byUser, err := s.fetchMobileByUser(ctx, client, eid, finalURL)
	if err != nil {
		return roomInfo{}, err
	}
	if strings.TrimSpace(byUser.Token) == "" || len(byUser.WebSocketAddresses) == 0 {
		return roomInfo{}, errors.New("the kuaishou mobile API did not return a usable danmaku connection")
	}
	streamID := firstNonEmpty(byUser.LiveStream.LiveStreamID, byUser.LiveStream.ID)
	if streamID == "" {
		return roomInfo{}, errors.New("the kuaishou mobile API did not return a live stream ID")
	}
	return roomInfo{
		PrincipalID:   principal,
		LiveStreamID:  streamID,
		Token:         byUser.Token,
		WebSocketURLs: byUser.WebSocketAddresses,
		DisplayName:   byUser.Author.Name,
		PageURL:       finalURL,
		Mobile:        true,
	}, nil
}

func (s *Source) fetchMobilePage(ctx context.Context, client *http.Client, principal, pageURL string) (string, string, error) {
	target := strings.TrimSpace(pageURL)
	if target == "" || !strings.HasPrefix(target, "http") {
		target = mobilePageBase + url.PathEscape(principal)
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return "", "", err
	}
	header := request.Header
	header.Set("User-Agent", mobileUserAgent)
	header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")
	header.Set("Accept-Language", "zh-CN,zh;q=0.9")
	header.Set("Referer", "https://live.kuaishou.com/")
	response, err := client.Do(request)
	if err != nil {
		return "", "", err
	}
	defer response.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 4<<20))
	finalURL := response.Request.URL.String()
	eid := ""
	if match := mobileEIDPattern.FindStringSubmatch(finalURL); len(match) > 1 {
		eid = match[1]
	}
	if eid == "" && looksLikeIdentifier(principal) {
		eid = principal
	}
	if eid == "" {
		return "", "", errors.New("cannot identify the room from the kuaishou mobile page")
	}
	return eid, finalURL, nil
}

func (s *Source) fetchMobileByUser(ctx context.Context, client *http.Client, eid, referer string) (mobileRoomResponse, error) {
	body, err := json.Marshal(map[string]any{
		"source":      6,
		"eid":         eid,
		"shareMethod": "card",
		"clientType":  "WEB_OUTSIDE_SHARE_H5",
	})
	if err != nil {
		return mobileRoomResponse{}, err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, mobileByUserEndpoint, bytes.NewReader(body))
	if err != nil {
		return mobileRoomResponse{}, err
	}
	request.Header.Set("User-Agent", mobileUserAgent)
	request.Header.Set("Accept", "*/*")
	request.Header.Set("Accept-Encoding", "gzip")
	request.Header.Set("Accept-Language", "zh-CN,zh;q=0.9")
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Origin", "https://v.m.chenzhongtech.com")
	if referer != "" {
		request.Header.Set("Referer", referer)
	}
	response, err := client.Do(request)
	if err != nil {
		return mobileRoomResponse{}, err
	}
	defer response.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(response.Body, 4<<20))
	if err != nil {
		return mobileRoomResponse{}, err
	}
	if strings.Contains(strings.ToLower(response.Header.Get("Content-Encoding")), "gzip") || bytes.HasPrefix(raw, []byte{0x1f, 0x8b}) {
		reader, err := gzip.NewReader(bytes.NewReader(raw))
		if err != nil {
			return mobileRoomResponse{}, err
		}
		defer reader.Close()
		raw, err = io.ReadAll(io.LimitReader(reader, 4<<20))
		if err != nil {
			return mobileRoomResponse{}, err
		}
	}
	if response.StatusCode != http.StatusOK {
		return mobileRoomResponse{}, fmt.Errorf("kuaishou mobile API returned status %d", response.StatusCode)
	}
	var result mobileRoomResponse
	if err := json.Unmarshal(raw, &result); err != nil {
		return mobileRoomResponse{}, err
	}
	if result.Result != 1 {
		message := strings.TrimSpace(result.ErrorMsg)
		if result.Result == 2 && mobileRiskMessage(message) {
			return mobileRoomResponse{}, errKuaishouRiskControl
		}
		if message != "" {
			return mobileRoomResponse{}, fmt.Errorf("kuaishou mobile API returned an error: %s", message)
		}
		return mobileRoomResponse{}, errors.New("kuaishou mobile API returned an error")
	}
	return result, nil
}

// mobileRiskMessage distinguishes the H5 endpoint's rate-limit response from a
// normal "not live" result. The wording changes between deployments.
func mobileRiskMessage(message string) bool {
	message = strings.ToLower(message)
	return message == "" ||
		strings.Contains(message, "操作太快") ||
		strings.Contains(message, "频繁") ||
		strings.Contains(message, "风控") ||
		strings.Contains(message, "frequent") ||
		strings.Contains(message, "too many") ||
		strings.Contains(message, "try again later")
}

// mobileTimeout keeps the fallback from delaying the main reconnect loop for
// too long when the H5 endpoint is slow.
const mobileTimeout = 15 * time.Second
