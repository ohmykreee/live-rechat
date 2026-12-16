package acfun

import (
	"context"
	"crypto/md5"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math/rand"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	liveSiteURL     = "https://live.acfun.cn/"
	visitorLoginURL = "https://id.app.acfun.cn/rest/app/visitor/login"
	webTokenURL     = "https://id.app.acfun.cn/rest/web/token/get"
	startPlayURL    = "https://api.kuaishouzt.com/rest/zt/live/web/startPlay"
	liveInfoURL     = "https://live.acfun.cn/api/live/info"
)

var giftListURL = "https://api.kuaishouzt.com/rest/zt/live/web/gift/list"

// Token parameter names differ between the anonymous and the logged-in
// identity, and the room API rejects a session whose name does not match.
const (
	tokenParamVisitor   = "acfun.api.visitor_st"
	tokenParamMidground = "acfun.midground.api_st"
)

const apiTimeout = 20 * time.Second

// errUnauthorized marks a response the platform rejected credentials for, so
// callers can point at the next step instead of a bare status code.
var errUnauthorized = errors.New("acfun rejected the request credentials")

// credential is what the room API and the frame cipher need for one session.
type credential struct {
	userID       int64
	securityKey  []byte
	serviceToken string
	tokenParam   string
	deviceID     string
	cookie       string
}

// playInfo is the room handshake returned by the startPlay endpoint.
type playInfo struct {
	authorID    string
	liveID      string
	tickets     []string
	attach      string
	caption     string
	startTimeMS int64
	panoramic   bool
}

// roomInfo is the public room metadata.
type roomInfo struct {
	title       string
	authorName  string
	onlineCount int
	likeCount   int
	liveID      string
}

// apiClient talks to the AcFun and Kuaishou web endpoints that front the live
// transport.
type apiClient struct {
	http   *http.Client
	cookie string
	did    string
	logger *slog.Logger
}

func newAPIClient(cookie string, logger *slog.Logger) *apiClient {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.TLSHandshakeTimeout = 20 * time.Second
	transport.ResponseHeaderTimeout = 25 * time.Second
	return &apiClient{
		http:   &http.Client{Timeout: apiTimeout, Transport: transport},
		cookie: strings.TrimSpace(cookie),
		logger: logger,
	}
}

// Close releases the idle connections held by the client's transport.
func (c *apiClient) Close() {
	if c == nil || c.http == nil {
		return
	}
	c.http.CloseIdleConnections()
}

// authenticate establishes the identity used for the room handshake.
func (c *apiClient) authenticate(ctx context.Context, method string) (credential, error) {
	if err := c.ensureDeviceID(ctx); err != nil {
		return credential{}, err
	}
	if method == methodLogin {
		return c.loginCredential(ctx)
	}
	return c.visitorCredential(ctx)
}

// ensureDeviceID reuses the device id from the configured cookie and otherwise
// asks the site root for one. The site is not always quick to answer, so a
// failed lookup falls back to a generated id that AcFun also accepts; an
// unusable device id must not block the room connection.
func (c *apiClient) ensureDeviceID(ctx context.Context) error {
	if did := cookieValue(c.cookie, "_did"); did != "" {
		c.did = did
		return nil
	}
	var lastErr error
	for attempt := 0; attempt < 2; attempt++ {
		did, err := c.fetchDeviceID(ctx)
		if err == nil && did != "" {
			c.did = did
			return nil
		}
		lastErr = err
	}
	c.did = fmt.Sprintf("web_%X", rand.Uint64())
	c.logger.Debug("acfun device id unavailable, continuing with a generated one", "error", lastErr)
	return nil
}

// fetchDeviceID reads the _did cookie AcFun sets on the site root.
func (c *apiClient) fetchDeviceID(ctx context.Context) (string, error) {
	requestCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	request, err := http.NewRequestWithContext(requestCtx, http.MethodGet, liveSiteURL, nil)
	if err != nil {
		return "", fmt.Errorf("cannot prepare the AcFun device request: %w", err)
	}
	request.Header.Set("User-Agent", defaultUserAgent)
	request.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")
	response, err := c.http.Do(request)
	if err != nil {
		return "", err
	}
	defer response.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 1<<18))
	for _, setCookie := range response.Cookies() {
		if setCookie.Name == "_did" && setCookie.Value != "" {
			return setCookie.Value, nil
		}
	}
	return "", nil
}

// visitorCredential requests an anonymous identity.
func (c *apiClient) visitorCredential(ctx context.Context) (credential, error) {
	form := url.Values{"sid": {"acfun.api.visitor"}}
	var payload struct {
		Result       int    `json:"result"`
		ErrorMsg     string `json:"error_msg"`
		UserID       int64  `json:"userId"`
		Security     string `json:"acSecurity"`
		VisitorToken string `json:"acfun.api.visitor_st"`
	}
	if err := c.postForm(ctx, visitorLoginURL, form, liveSiteURL, c.cookieWith("_did", c.did), &payload); err != nil {
		if errors.Is(err, errUnauthorized) {
			return credential{}, fmt.Errorf("AcFun refused the anonymous session, try again later")
		}
		return credential{}, err
	}
	if payload.Result != 0 {
		return credential{}, fmt.Errorf("AcFun refused the anonymous session (%d %s), try again later", payload.Result, strings.TrimSpace(payload.ErrorMsg))
	}
	if payload.UserID == 0 || strings.TrimSpace(payload.VisitorToken) == "" {
		return credential{}, fmt.Errorf("AcFun did not return an anonymous session, try again later")
	}
	key, err := decodeSecurityKey(payload.Security)
	if err != nil {
		return credential{}, err
	}
	return credential{
		userID:       payload.UserID,
		securityKey:  key,
		serviceToken: strings.TrimSpace(payload.VisitorToken),
		tokenParam:   tokenParamVisitor,
		deviceID:     c.did,
		cookie:       c.cookieWith("_did", c.did),
	}, nil
}

// loginCredential exchanges the configured browser cookies for an account
// identity.
func (c *apiClient) loginCredential(ctx context.Context) (credential, error) {
	cookie := c.cookieWith("_did", c.did)
	form := url.Values{"sid": {"acfun.midground.api"}}
	var payload struct {
		Result    int    `json:"result"`
		ErrorMsg  string `json:"error_msg"`
		UserID    int64  `json:"userId"`
		Security  string `json:"ssecurity"`
		Midground string `json:"acfun.midground.api_st"`
	}
	if err := c.postForm(ctx, webTokenURL, form, liveSiteURL, cookie, &payload); err != nil {
		if errors.Is(err, errUnauthorized) {
			return credential{}, fmt.Errorf("AcFun rejected the saved login, log in to AcFun again or switch to the anonymous method")
		}
		return credential{}, err
	}
	if payload.Result != 0 || payload.UserID == 0 || strings.TrimSpace(payload.Midground) == "" {
		return credential{}, fmt.Errorf("AcFun rejected the saved login, log in to AcFun again or switch to the anonymous method")
	}
	key, err := decodeSecurityKey(payload.Security)
	if err != nil {
		return credential{}, err
	}
	return credential{
		userID:       payload.UserID,
		securityKey:  key,
		serviceToken: strings.TrimSpace(payload.Midground),
		tokenParam:   tokenParamMidground,
		deviceID:     c.did,
		cookie:       cookie,
	}, nil
}

// startPlay reserves the room session and returns its tickets.
func (c *apiClient) startPlay(ctx context.Context, authorID string, cred credential) (playInfo, error) {
	var payload struct {
		Result   int    `json:"result"`
		ErrorMsg string `json:"error_msg"`
		Data     struct {
			LiveID           string   `json:"liveId"`
			AvailableTickets []string `json:"availableTickets"`
			EnterRoomAttach  string   `json:"enterRoomAttach"`
			Caption          string   `json:"caption"`
			LiveStartTime    int64    `json:"liveStartTime"`
			Panoramic        bool     `json:"panoramic"`
		} `json:"data"`
	}
	form := url.Values{"authorId": {authorID}, "pullStreamType": {"FLV"}}
	endpoint := roomEndpoint(startPlayURL, c.did, cred)
	if err := c.postForm(ctx, endpoint, form, livePageURL(authorID), cred.cookie, &payload); err != nil {
		return playInfo{}, err
	}
	if payload.Result != 1 {
		return playInfo{}, roomSessionError(payload.Result, payload.ErrorMsg)
	}
	if payload.Data.LiveID == "" || len(payload.Data.AvailableTickets) == 0 {
		return playInfo{}, fmt.Errorf("AcFun did not return a room session, the room may have just closed, try again")
	}
	return playInfo{
		authorID:    authorID,
		liveID:      payload.Data.LiveID,
		tickets:     payload.Data.AvailableTickets,
		attach:      payload.Data.EnterRoomAttach,
		caption:     payload.Data.Caption,
		startTimeMS: payload.Data.LiveStartTime,
		panoramic:   payload.Data.Panoramic,
	}, nil
}

// giftList reads the gift catalog of one live room.
func (c *apiClient) giftList(ctx context.Context, authorID string, cred credential, liveID string) ([]giftEntry, error) {
	var payload struct {
		Result   int    `json:"result"`
		ErrorMsg string `json:"error_msg"`
		Data     struct {
			GiftList []giftEntry `json:"giftList"`
		} `json:"data"`
	}
	form := url.Values{
		"visitorId": {strconv.FormatInt(cred.userID, 10)},
		"liveId":    {liveID},
	}
	endpoint := roomEndpoint(giftListURL, c.did, cred)
	if err := c.postForm(ctx, endpoint, form, livePageURL(authorID), cred.cookie, &payload); err != nil {
		return nil, err
	}
	if payload.Result != 1 {
		return nil, fmt.Errorf("AcFun refused the gift list (%d); try again later", payload.Result)
	}
	return payload.Data.GiftList, nil
}

// fetchRoomInfo reads the public room metadata.
func (c *apiClient) fetchRoomInfo(ctx context.Context, authorID string) (roomInfo, error) {
	var payload struct {
		Result      int    `json:"result"`
		Title       string `json:"title"`
		LiveID      string `json:"liveId"`
		OnlineCount int    `json:"onlineCount"`
		LikeCount   int    `json:"likeCount"`
		User        struct {
			Name string `json:"name"`
		} `json:"user"`
	}
	query := url.Values{"authorId": {authorID}}
	endpoint := liveInfoURL + "?" + query.Encode()
	if err := c.getJSON(ctx, endpoint, liveSiteURL, c.cookieWith("_did", c.did), &payload); err != nil {
		return roomInfo{}, err
	}
	if payload.Result != 0 {
		return roomInfo{}, fmt.Errorf("AcFun did not return room information")
	}
	return roomInfo{
		title:       payload.Title,
		authorName:  payload.User.Name,
		onlineCount: payload.OnlineCount,
		likeCount:   payload.LikeCount,
		liveID:      payload.LiveID,
	}, nil
}

// roomEndpoint builds one Kuaishou room endpoint URL.
func roomEndpoint(base, did string, cred credential) string {
	query := url.Values{}
	query.Set("subBiz", subBiz)
	query.Set("kpn", kpn)
	query.Set("kpf", kpf)
	query.Set("userId", strconv.FormatInt(cred.userID, 10))
	query.Set("did", did)
	query.Set(cred.tokenParam, cred.serviceToken)
	return base + "?" + query.Encode()
}

// livePageURL is the referer the room endpoints validate.
func livePageURL(authorID string) string {
	return "https://live.acfun.cn/live/" + authorID
}

// roomSessionError turns a room result code into a next step.
func roomSessionError(result int, message string) error {
	switch result {
	case 129004:
		return errors.New("the AcFun room is not live right now, start the stream and try again")
	case 129015:
		return errors.New("AcFun restricted this account, log in again or switch to the anonymous method")
	case 380205:
		return errors.New("this AcFun room needs a paid ticket, which is not supported")
	case -401, 401, 10026:
		return errors.New("AcFun rejected the session, log in again or switch to the anonymous method")
	}
	detail := strings.TrimSpace(message)
	if detail == "" {
		detail = "code " + strconv.Itoa(result)
	}
	return fmt.Errorf("AcFun refused the room session (%s), check the room and try again", detail)
}

// postForm sends a form request and decodes the JSON body.
func (c *apiClient) postForm(ctx context.Context, endpoint string, form url.Values, referer, cookie string, target any) error {
	return c.do(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()), "application/x-www-form-urlencoded", referer, cookie, target)
}

// getJSON sends a GET request and decodes the JSON body.
func (c *apiClient) getJSON(ctx context.Context, endpoint, referer, cookie string, target any) error {
	return c.do(ctx, http.MethodGet, endpoint, nil, "", referer, cookie, target)
}

func (c *apiClient) do(ctx context.Context, method, endpoint string, body io.Reader, contentType, referer, cookie string, target any) error {
	request, err := http.NewRequestWithContext(ctx, method, endpoint, body)
	if err != nil {
		return fmt.Errorf("cannot prepare the AcFun request: %w", err)
	}
	request.Header.Set("User-Agent", defaultUserAgent)
	request.Header.Set("Accept", "application/json, text/plain, */*")
	request.Header.Set("Referer", referer)
	if contentType != "" {
		request.Header.Set("Content-Type", contentType)
	}
	if cookie != "" {
		request.Header.Set("Cookie", withRequestIDs(cookie, referer, isAcFunHost(endpoint)))
	}
	response, err := c.http.Do(request)
	if err != nil {
		return fmt.Errorf("cannot reach AcFun, check the network and try again: %w", err)
	}
	defer response.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(response.Body, 4<<20))
	if err != nil {
		return fmt.Errorf("cannot read the AcFun response, try again later: %w", err)
	}
	if response.StatusCode == http.StatusUnauthorized || response.StatusCode == http.StatusForbidden {
		return fmt.Errorf("%w (status %d)", errUnauthorized, response.StatusCode)
	}
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("AcFun returned status %d, try again later", response.StatusCode)
	}
	decoder := json.NewDecoder(strings.NewReader(string(raw)))
	decoder.UseNumber()
	if err := decoder.Decode(target); err != nil {
		return fmt.Errorf("AcFun returned an unreadable response, try again later: %w", err)
	}
	return nil
}

// cookieWith returns the cookie header with one value replaced.
func (c *apiClient) cookieWith(name, value string) string {
	if value == "" {
		return c.cookie
	}
	parts := []string{}
	replaced := false
	for _, part := range strings.Split(c.cookie, ";") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		key := part
		if index := strings.Index(part, "="); index >= 0 {
			key = part[:index]
		}
		if key == name {
			parts = append(parts, name+"="+value)
			replaced = true
			continue
		}
		parts = append(parts, part)
	}
	if !replaced {
		parts = append(parts, name+"="+value)
	}
	return strings.Join(parts, "; ")
}

// withRequestIDs adds the per-request cookies the AcFun web client sends.
// Missing them can trigger the platform anti-bot checks.
func withRequestIDs(cookie, referer string, add bool) string {
	if !add {
		return cookie
	}
	sum := md5.Sum([]byte(referer))
	id := fmt.Sprintf("%s_self_%x", randomDigits(), sum)
	return cookie + "; cur_req_id=" + id + "; cur_group_id=" + id + "_0"
}

// isAcFunHost reports whether the endpoint belongs to the AcFun site itself.
// The Kuaishou room endpoints reject these cookies, so they are only added for
// acfun.cn requests.
func isAcFunHost(endpoint string) bool {
	parsed, err := url.Parse(endpoint)
	if err != nil {
		return false
	}
	return strings.HasSuffix(strings.ToLower(parsed.Host), "acfun.cn")
}

func randomDigits() string {
	const hex = "0123456789ABCDEF"
	chars := make([]byte, 7)
	for i := range chars {
		chars[i] = hex[rand.Intn(len(hex))]
	}
	return fmt.Sprintf("%d%s", rand.Intn(1e9), string(chars))
}

// cookieValue reads one value out of a cookie header.
func cookieValue(cookie, name string) string {
	for _, part := range strings.Split(cookie, ";") {
		keyValue := strings.SplitN(strings.TrimSpace(part), "=", 2)
		if len(keyValue) == 2 && keyValue[0] == name {
			return keyValue[1]
		}
	}
	return ""
}

// decodeSecurityKey decodes the base64 AES key AcFun returns with a session.
func decodeSecurityKey(value string) ([]byte, error) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return nil, fmt.Errorf("AcFun did not return a session key, try again later")
	}
	key, err := base64.StdEncoding.DecodeString(trimmed)
	if err != nil || len(key) != 16 {
		return nil, fmt.Errorf("AcFun returned an unusable session key, try again later")
	}
	return key, nil
}
