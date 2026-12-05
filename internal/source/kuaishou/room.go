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

var errKuaishouRiskControl = errors.New("kuaishou login expired or risk control was triggered, sign in to kuaishou again or switch to the relay")

type roomInfo struct {
	PrincipalID   string
	LiveStreamID  string
	Token         string
	WebSocketURLs []string
	DisplayName   string
	Avatar        string
	PageURL       string
	WatchingCount string
	Mobile        bool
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
	if cookie := strings.TrimSpace(s.cfg.Cookie); cookie != "" {
		header.Set("Cookie", cookie)
		// The live API expects the webweapon fingerprint as the kww header.
		// Browsers reuse the kwfv1 cookie for this value.
		if kww := cookieValue(cookie, "kwfv1"); kww != "" {
			header.Set("kww", kww)
		}
	}
	return header
}

func (s *Source) resolveRoom(ctx context.Context, client *http.Client) (roomInfo, error) {
	raw := strings.TrimSpace(s.cfg.Room)
	if raw == "" {
		return roomInfo{}, errors.New("enter a kuaishou room URL or account ID first")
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
		return roomInfo{}, errors.New("unrecognized kuaishou room URL, enter a live link or account ID")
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
	var riskErr error
	if info.LiveStreamID != "" && (info.Token == "" || len(info.WebSocketURLs) == 0) {
		wsData, wsErr := s.fetchWebSocketInfo(ctx, client, info.LiveStreamID, pageURL)
		if errors.Is(wsErr, errKuaishouRiskControl) {
			riskErr = wsErr
		} else if wsErr == nil {
			mergeRoomInfo(&info, wsData)
		}
	}
	if info.LiveStreamID == "" || info.Token == "" || len(info.WebSocketURLs) == 0 {
		mobileInfo, mobileErr := s.fetchMobileRoomInfo(ctx, client, principal, pageURL)
		if mobileErr == nil {
			info.LiveStreamID = firstNonEmpty(mobileInfo.LiveStreamID, info.LiveStreamID)
			info.Token = mobileInfo.Token
			info.WebSocketURLs = mobileInfo.WebSocketURLs
			info.DisplayName = firstNonEmpty(mobileInfo.DisplayName, info.DisplayName)
			info.PageURL = firstNonEmpty(mobileInfo.PageURL, info.PageURL)
			info.Mobile = true
			s.logger.Info("kuaishou desktop api unavailable, using mobile", "principal", principal, "stream", info.LiveStreamID)
		} else {
			s.logger.Debug("kuaishou mobile fallback failed", "error", mobileErr)
			if errors.Is(mobileErr, errKuaishouRiskControl) {
				riskErr = mobileErr
			}
		}
	}
	if riskErr != nil && (info.LiveStreamID == "" || info.Token == "" || len(info.WebSocketURLs) == 0) {
		return info, riskErr
	}
	if info.LiveStreamID == "" {
		if err != nil {
			return info, errors.New("kuaishou room not found, check the link or account ID")
		}
		return info, errors.New("the streamer is offline, retrying automatically")
	}
	if info.Token == "" || len(info.WebSocketURLs) == 0 {
		return info, errors.New("kuaishou did not return a usable danmaku connection, check the login credentials or try again later, or switch to the relay")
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
	endpoint := "https://live.kuaishou.com/live_api/liveroom/websocketinfo?caver=2&liveStreamId=" + url.QueryEscape(liveStreamID)
	data, err := s.fetchJSONMap(ctx, client, http.MethodGet, endpoint, pageURL)
	if err != nil {
		return nil, err
	}
	if result, ok := data["result"].(float64); ok && result == 2 {
		return nil, errKuaishouRiskControl
	}
	return data, nil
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

func sanitizeJSONUndefined(input string) string {
	var out strings.Builder
	out.Grow(len(input))
	inString := false
	escaped := false
	for index := 0; index < len(input); {
		ch := input[index]
		if inString {
			out.WriteByte(ch)
			if escaped {
				escaped = false
			} else if ch == '\\' {
				escaped = true
			} else if ch == '"' {
				inString = false
			}
			index++
			continue
		}
		if ch == '"' {
			inString = true
			out.WriteByte(ch)
			index++
			continue
		}
		if strings.HasPrefix(input[index:], "undefined") && jsonTokenBoundary(input, index, len("undefined")) {
			out.WriteString("null")
			index += len("undefined")
			continue
		}
		if strings.HasPrefix(input[index:], "void 0") && jsonTokenBoundary(input, index, len("void 0")) {
			out.WriteString("null")
			index += len("void 0")
			continue
		}
		out.WriteByte(ch)
		index++
	}
	return out.String()
}

func jsonTokenBoundary(input string, start, length int) bool {
	if start > 0 && isJSONIdentifier(input[start-1]) {
		return false
	}
	end := start + length
	return end >= len(input) || !isJSONIdentifier(input[end])
}

func isJSONIdentifier(ch byte) bool {
	return ch == '_' || ch == '$' || ch >= '0' && ch <= '9' || ch >= 'a' && ch <= 'z' || ch >= 'A' && ch <= 'Z'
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
	payload := sanitizeJSONUndefined(text[index+len(marker):])
	decoder := json.NewDecoder(strings.NewReader(payload))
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
	if liveroom != nil {
		mergePlayList(info, liveroom)
	}
	// Some page states nest the room data one level deeper.
	if info.LiveStreamID == "" {
		if inner, ok := data["data"].(map[string]any); ok && inner != nil {
			mergeRoomInfo(info, inner)
		}
	}
}

func mergePlayList(info *roomInfo, liveroom map[string]any) {
	if info == nil || liveroom == nil {
		return
	}
	playList, _ := liveroom["playList"].([]any)
	for _, entry := range playList {
		item, _ := entry.(map[string]any)
		if item == nil {
			continue
		}
		stream := mapAt(item, "liveStream")
		author := mapAt(item, "author")
		websocket := mapAt(item, "websocketInfo")
		if info.LiveStreamID == "" {
			info.LiveStreamID = stringAt(stream, "id")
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
		if info.Token == "" {
			info.Token = firstNonEmpty(stringAt(websocket, "token"), stringAt(item, "token"))
		}
		if len(info.WebSocketURLs) == 0 {
			info.WebSocketURLs = firstStringList(
				websocket, "webSocketAddresses",
				websocket, "websocketUrls",
				item, "websocketUrls",
				item, "webSocketAddresses",
			)
		}
		if info.LiveStreamID != "" && info.Token != "" && len(info.WebSocketURLs) > 0 {
			return
		}
	}
}

func cookieValue(cookie, name string) string {
	for _, part := range strings.Split(cookie, ";") {
		part = strings.TrimSpace(part)
		key, value, ok := strings.Cut(part, "=")
		if ok && strings.TrimSpace(key) == name {
			return strings.TrimSpace(value)
		}
	}
	return ""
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
