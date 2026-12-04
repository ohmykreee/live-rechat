package kuaishou

import (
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

const defaultUserAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"

type roomInfo struct {
	PrincipalID   string
	LiveStreamID  string
	Token         string
	WebSocketURLs []string
	DisplayName   string
	Avatar        string
	PageURL       string
	WatchingCount string
}

func (s *Source) httpClient() *http.Client {
	return &http.Client{Timeout: 20 * time.Second}
}

func (s *Source) requestHeaders(referer string) http.Header {
	header := http.Header{}
	header.Set("User-Agent", defaultUserAgent)
	header.Set("Accept", "application/json, text/plain, */*")
	header.Set("Accept-Language", "zh-CN,zh;q=0.9")
	if referer == "" {
		referer = "https://live.kuaishou.com/"
	}
	header.Set("Referer", referer)
	header.Set("Origin", "https://live.kuaishou.com")
	if strings.TrimSpace(s.cfg.Cookie) != "" {
		header.Set("Cookie", strings.TrimSpace(s.cfg.Cookie))
	}
	return header
}

func (s *Source) resolveRoom(ctx context.Context, client *http.Client) (roomInfo, error) {
	raw := strings.TrimSpace(s.cfg.Room)
	if raw == "" {
		return roomInfo{}, errors.New("请先填写快手直播间地址或快手号")
	}
	inputURL := extractURL(raw)
	var pageURL string
	principal := ""
	if inputURL != "" {
		finalURL, body, err := s.fetchPage(ctx, client, inputURL)
		if err == nil {
			pageURL = finalURL
			principal = extractPrincipal(finalURL)
			if principal == "" {
				principal = extractPrincipalFromBody(body)
			}
		}
	} else if looksLikeIdentifier(raw) {
		principal = raw
	}
	if principal == "" && looksLikeIdentifier(raw) {
		// A share code is not a principal id. Resolve it once before giving up.
		shortURL := "https://v.kuaishou.com/" + raw
		finalURL, body, err := s.fetchPage(ctx, client, shortURL)
		if err == nil {
			pageURL = finalURL
			principal = extractPrincipal(finalURL)
			if principal == "" {
				principal = extractPrincipalFromBody(body)
			}
		}
		if principal == "" {
			principal = raw
		}
	}
	if principal == "" {
		return roomInfo{}, errors.New("无法识别快手直播间地址，请填写直播链接或快手号")
	}
	if pageURL == "" {
		pageURL = "https://live.kuaishou.com/u/" + url.PathEscape(principal)
	}
	info := roomInfo{PrincipalID: principal, PageURL: pageURL}
	detail, err := s.fetchLiveDetail(ctx, client, principal, pageURL)
	if err == nil {
		mergeRoomInfo(&info, detail)
	}
	if info.LiveStreamID == "" || info.Token == "" || len(info.WebSocketURLs) == 0 {
		pageData, pageErr := s.fetchPageData(ctx, client, pageURL)
		if pageErr == nil {
			mergeRoomInfo(&info, pageData)
		}
	}
	if info.LiveStreamID != "" && (info.Token == "" || len(info.WebSocketURLs) == 0) {
		wsData, wsErr := s.fetchWebSocketInfo(ctx, client, info.LiveStreamID, pageURL)
		if wsErr == nil {
			mergeRoomInfo(&info, wsData)
		}
	}
	if info.LiveStreamID == "" {
		if err != nil {
			return info, errors.New("没有找到这个快手直播间，请检查链接或快手号")
		}
		return info, errors.New("主播当前未开播，程序会自动重试")
	}
	if info.Token == "" || len(info.WebSocketURLs) == 0 {
		return info, errors.New("快手没有返回可用的弹幕连接，请检查登录凭证或稍后重试；也可以改用转发服务")
	}
	return info, nil
}

func (s *Source) fetchPage(ctx context.Context, client *http.Client, target string) (string, []byte, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return "", nil, err
	}
	for key, values := range s.requestHeaders("") {
		for _, value := range values {
			request.Header.Add(key, value)
		}
	}
	response, err := client.Do(request)
	if err != nil {
		return target, nil, err
	}
	defer response.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(response.Body, 4<<20))
	return response.Request.URL.String(), body, nil
}

func (s *Source) fetchLiveDetail(ctx context.Context, client *http.Client, principal, pageURL string) (map[string]any, error) {
	endpoint := "https://live.kuaishou.com/live_api/liveroom/livedetail?principalId=" + url.QueryEscape(principal)
	return s.fetchJSONMap(ctx, client, http.MethodGet, endpoint, pageURL)
}

func (s *Source) fetchWebSocketInfo(ctx context.Context, client *http.Client, liveStreamID, pageURL string) (map[string]any, error) {
	endpoint := "https://live.kuaishou.com/live_api/liveroom/websocketinfo?liveStreamId=" + url.QueryEscape(liveStreamID)
	return s.fetchJSONMap(ctx, client, http.MethodGet, endpoint, pageURL)
}

func (s *Source) fetchJSONMap(ctx context.Context, client *http.Client, method, endpoint, referer string) (map[string]any, error) {
	request, err := http.NewRequestWithContext(ctx, method, endpoint, nil)
	if err != nil {
		return nil, err
	}
	for key, values := range s.requestHeaders(referer) {
		for _, value := range values {
			request.Header.Add(key, value)
		}
	}
	response, err := client.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(response.Body, 8<<20))
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("status %d", response.StatusCode)
	}
	var result map[string]any
	if err := json.Unmarshal(raw, &result); err != nil {
		return nil, err
	}
	data, _ := result["data"].(map[string]any)
	if data == nil {
		return nil, errors.New("missing data")
	}
	return data, nil
}

func (s *Source) fetchPageData(ctx context.Context, client *http.Client, pageURL string) (map[string]any, error) {
	_, body, err := s.fetchPage(ctx, client, pageURL)
	if err != nil {
		return nil, err
	}
	text := string(body)
	marker := "window.__INITIAL_STATE__="
	index := strings.Index(text, marker)
	if index < 0 {
		return nil, errors.New("initial state not found")
	}
	decoder := json.NewDecoder(strings.NewReader(text[index+len(marker):]))
	var state map[string]any
	if err := decoder.Decode(&state); err != nil {
		return nil, err
	}
	return state, nil
}

func mergeRoomInfo(info *roomInfo, data map[string]any) {
	if data == nil {
		return
	}
	liveStream := mapAt(data, "liveStream")
	config := mapAt(data, "config")
	author := mapAt(data, "author")
	if info.LiveStreamID == "" {
		info.LiveStreamID = firstNonEmpty(
			stringAt(liveStream, "id"),
			stringAt(config, "liveStreamId"),
		)
	}
	if info.DisplayName == "" {
		info.DisplayName = stringAt(author, "name")
	}
	if info.Avatar == "" {
		info.Avatar = stringAt(author, "avatar")
	}
	if info.WatchingCount == "" {
		info.WatchingCount = stringAt(author, "watchingCount")
	}
	websocketInfo := mapAt(data, "websocketInfo")
	liveroom := mapAt(data, "liveroom")
	if info.Token == "" {
		info.Token = firstNonEmpty(
			stringAt(websocketInfo, "token"),
			stringAt(liveroom, "token"),
			stringAt(data, "token"),
		)
	}
	if len(info.WebSocketURLs) == 0 {
		info.WebSocketURLs = firstStringList(
			websocketInfo, "websocketUrls",
			websocketInfo, "webSocketAddresses",
			liveroom, "websocketUrls",
			data, "websocketUrls",
			data, "webSocketAddresses",
		)
	}
	if info.LiveStreamID == "" {
		if playList, ok := liveroom["playList"].([]any); ok {
			for _, entry := range playList {
				entryMap, _ := entry.(map[string]any)
				stream := mapAt(entryMap, "liveStream")
				if id := stringAt(stream, "id"); id != "" {
					info.LiveStreamID = id
					break
				}
			}
		}
	}
	// Some page states nest the room data one level deeper.
	if info.LiveStreamID == "" {
		if inner, ok := data["data"].(map[string]any); ok && inner != nil {
			mergeRoomInfo(info, inner)
		}
	}
}

func firstStringList(pairs ...any) []string {
	for i := 0; i+1 < len(pairs); i += 2 {
		root, _ := pairs[i].(map[string]any)
		key, _ := pairs[i+1].(string)
		if root == nil {
			continue
		}
		raw, ok := root[key].([]any)
		if !ok {
			continue
		}
		var out []string
		for _, item := range raw {
			if text, ok := item.(string); ok && strings.TrimSpace(text) != "" {
				out = append(out, text)
			}
		}
		if len(out) > 0 {
			return out
		}
	}
	return nil
}

func mapAt(root map[string]any, key string) map[string]any {
	if root == nil {
		return nil
	}
	if nested, ok := root[key].(map[string]any); ok {
		return nested
	}
	return nil
}

func stringAt(root map[string]any, key string) string {
	if root == nil {
		return ""
	}
	switch value := root[key].(type) {
	case string:
		return value
	case json.Number:
		return value.String()
	case float64:
		return fmt.Sprintf("%.0f", value)
	default:
		return ""
	}
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

var urlPattern = regexp.MustCompile(`https?://[^\s<>"']+`)
var principalPattern = regexp.MustCompile(`/(?:u|profile)/([A-Za-z0-9_-]+)`)
var principalBodyPattern = regexp.MustCompile(`"principalId"\s*:\s*"([A-Za-z0-9_-]+)"`)
var identifierPattern = regexp.MustCompile(`^[A-Za-z0-9_.-]{3,64}$`)

func extractURL(raw string) string {
	match := urlPattern.FindString(raw)
	return strings.TrimRight(match, "，。,.）);；")
}

func extractPrincipal(rawURL string) string {
	if parsed, err := url.Parse(rawURL); err == nil {
		if match := principalPattern.FindStringSubmatch(parsed.Path); len(match) > 1 {
			return match[1]
		}
		if id := parsed.Query().Get("principalId"); identifierPattern.MatchString(id) {
			return id
		}
	}
	return ""
}

func extractPrincipalFromBody(body []byte) string {
	match := principalBodyPattern.FindStringSubmatch(string(body))
	if len(match) > 1 {
		return match[1]
	}
	return extractPrincipal(string(body))
}

func looksLikeIdentifier(raw string) bool {
	return identifierPattern.MatchString(strings.TrimSpace(raw))
}

func normalizeWebSocketURL(raw string) string {
	raw = strings.TrimSpace(raw)
	switch {
	case strings.HasPrefix(raw, "https://"):
		return "wss://" + strings.TrimPrefix(raw, "https://")
	case strings.HasPrefix(raw, "http://"):
		return "ws://" + strings.TrimPrefix(raw, "http://")
	case strings.HasPrefix(raw, "//"):
		return "wss:" + raw
	default:
		return raw
	}
}
