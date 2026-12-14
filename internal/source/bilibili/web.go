package bilibili

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"

	"github.com/ohmykreee/live-rechat/internal/domain"
	"github.com/ohmykreee/live-rechat/internal/source"
)

const defaultUserAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"

// Config is the Bilibili-specific part of the input configuration.
type Config struct {
	Method       string
	RoomID       string
	Cookie       string
	IdentityCode string
	AppID        string
	SignURL      string
	UserAgent    string
}

// Source implements exactly one Bilibili method per instance.
type Source struct {
	cfg            Config
	logger         *slog.Logger
	catalogMu      sync.Mutex
	officialRoomID atomic.Int64
}

func New(cfg Config, logger *slog.Logger) *Source {
	if logger == nil {
		logger = slog.Default()
	}
	return &Source{cfg: cfg, logger: logger}
}

func (s *Source) ID() string       { return "bilibili" }
func (s *Source) Platform() string { return domain.PlatformBilibili }
func (s *Source) Method() string   { return s.cfg.Method }

func (s *Source) Run(ctx context.Context, rt source.Runtime) error {
	switch s.cfg.Method {
	case "web":
		return s.runWeb(ctx, rt)
	case "official":
		return s.runOfficial(ctx, rt)
	default:
		return source.ErrNotConfigured
	}
}

type danmuHost struct {
	Host    string `json:"host"`
	Port    int    `json:"port"`
	WssPort int    `json:"wss_port"`
	WsPort  int    `json:"ws_port"`
}

type danmuInfo struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    struct {
		Token    string      `json:"token"`
		HostList []danmuHost `json:"host_list"`
	} `json:"data"`
}

func (s *Source) runWeb(ctx context.Context, rt source.Runtime) error {
	client := &http.Client{Timeout: 15 * time.Second}
	headers := s.httpHeaders()
	roomID, err := s.resolveRoom(ctx, client, headers)
	if err != nil {
		return err
	}
	buvid3 := cookieValue(s.cfg.Cookie, "buvid3")
	buvid4 := cookieValue(s.cfg.Cookie, "buvid4")
	if buvid3 == "" || buvid4 == "" {
		credential := fetchBuvidCredential(ctx, client, headers)
		if buvid3 == "" {
			buvid3 = credential.Buvid3
		}
		if buvid4 == "" {
			buvid4 = credential.Buvid4
		}
	}
	if buvid3 != "" || buvid4 != "" {
		headers.Set("Cookie", withCookie(headers.Get("Cookie"), map[string]string{
			"buvid3": buvid3,
			"buvid4": buvid4,
			"b_nut":  strconv.FormatInt(time.Now().Unix(), 10),
		}))
	}
	catalogCtx, cancelCatalog := context.WithTimeout(ctx, 12*time.Second)
	s.loadGiftCatalog(catalogCtx, client, roomID, rt)
	cancelCatalog()

	info, err := fetchDanmuInfo(ctx, client, roomID, headers)
	if err != nil {
		s.logger.Warn("bilibili danmu info failed", "error", err)
		return err
	}
	host := pickDanmuHost(info.Data.HostList)
	if host.Host == "" {
		return errors.New("bilibili did not return a usable danmaku server, try again later")
	}
	port := host.WssPort
	if port == 0 {
		port = 443
	}
	wsURL := fmt.Sprintf("wss://%s:%d/sub", host.Host, port)
	dialer := websocket.Dialer{
		HandshakeTimeout: 15 * time.Second,
		Proxy:            http.ProxyFromEnvironment,
	}
	header := http.Header{}
	header.Set("User-Agent", s.userAgent())
	header.Set("Origin", "https://live.bilibili.com")
	header.Set("Referer", fmt.Sprintf("https://live.bilibili.com/%d", roomID))
	if cookie := headers.Get("Cookie"); cookie != "" {
		header.Set("Cookie", cookie)
	}
	conn, response, err := dialer.DialContext(ctx, wsURL, header)
	if err != nil {
		if response != nil {
			s.logger.Warn("bilibili websocket rejected", "status", response.Status)
			return fmt.Errorf("bilibili rejected the danmaku connection (%d), check the login credentials or try again later", response.StatusCode)
		}
		return errors.New("cannot reach the bilibili danmaku server, check the network and try again")
	}
	defer conn.Close()
	join := authPayload(s.cfg.Cookie, roomID, info.Data.Token, buvid3)
	var writeMu sync.Mutex
	write := func(version uint16, op int32, body []byte) error {
		writeMu.Lock()
		defer writeMu.Unlock()
		_ = conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
		return conn.WriteMessage(websocket.BinaryMessage, encodePacket(version, op, body))
	}
	if err := write(1, opAuth, join); err != nil {
		return errors.New("cannot authenticate with the bilibili danmaku server, try again later")
	}
	rt.Connected(fmt.Sprintf("connected to Bilibili room %d (web)", roomID))
	s.logger.Info("bilibili connected", "room", roomID, "host", host.Host)

	closeDone := make(chan struct{})
	go func() {
		select {
		case <-ctx.Done():
			_ = conn.Close()
		case <-closeDone:
		}
	}()
	defer close(closeDone)

	heartbeatCtx, heartbeatCancel := context.WithCancel(ctx)
	defer heartbeatCancel()
	go func() {
		ticker := time.NewTicker(25 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-heartbeatCtx.Done():
				return
			case <-ticker.C:
				if err := write(1, opHeartbeat, []byte("[object Object]")); err != nil {
					return
				}
			}
		}
	}()

	decoder := newParser("web")
	_ = conn.SetReadDeadline(time.Now().Add(90 * time.Second))
	conn.SetPongHandler(func(string) error {
		return conn.SetReadDeadline(time.Now().Add(90 * time.Second))
	})
	for {
		messageType, payload, err := conn.ReadMessage()
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			s.logger.Warn("bilibili websocket lost", "error", err)
			return errors.New("bilibili danmaku connection lost, reconnecting")
		}
		if messageType != websocket.BinaryMessage && messageType != websocket.TextMessage {
			continue
		}
		_ = conn.SetReadDeadline(time.Now().Add(90 * time.Second))
		packets, err := decodeFrame(payload)
		if err != nil {
			s.logger.Warn("bilibili frame decode failed", "error", err)
			continue
		}
		for _, pkt := range packets {
			if pkt.op != opCommand {
				continue
			}
			if s.logger.Enabled(ctx, slog.LevelDebug) {
				s.logger.Debug("bilibili frame", "payload", truncate(string(pkt.body), 800))
			}
			for _, event := range decoder.parseRaw(pkt.body) {
				rt.Emit(event)
			}
		}
	}
}

func (s *Source) resolveRoom(ctx context.Context, client *http.Client, headers http.Header) (int64, error) {
	raw := strings.TrimSpace(s.cfg.RoomID)
	if raw == "" {
		return 0, errors.New("enter a bilibili room ID first")
	}
	digits := strings.TrimSpace(extractDigits(raw))
	if digits == "" {
		return 0, errors.New("invalid room ID, enter a numeric room ID or room URL")
	}
	id, err := strconv.ParseInt(digits, 10, 64)
	if err != nil || id <= 0 {
		return 0, errors.New("invalid room ID, check it and try again")
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, bilibiliRoomInitURL+"?id="+strconv.FormatInt(id, 10), nil)
	if err != nil {
		return id, nil
	}
	for key, values := range headers {
		for _, value := range values {
			request.Header.Add(key, value)
		}
	}
	response, err := client.Do(request)
	if err != nil {
		return id, nil
	}
	defer response.Body.Close()
	var body struct {
		Code int `json:"code"`
		Data struct {
			RoomID int64 `json:"room_id"`
		} `json:"data"`
	}
	if response.StatusCode == http.StatusOK && json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(&body) == nil && body.Code == 0 && body.Data.RoomID > 0 {
		return body.Data.RoomID, nil
	}
	return id, nil
}

func fetchDanmuInfo(ctx context.Context, client *http.Client, roomID int64, headers http.Header) (danmuInfo, error) {
	var info danmuInfo
	keys, keyErr := fetchWBIKeys(ctx, client, headers)
	endpoint := fmt.Sprintf("https://api.live.bilibili.com/xlive/web-room/v1/index/getDanmuInfo?id=%d&type=0", roomID)
	if keyErr == nil {
		endpoint = signedDanmuInfoURL(roomID, keys)
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return info, errors.New("cannot prepare the bilibili danmaku info request")
	}
	for key, values := range headers {
		for _, value := range values {
			request.Header.Add(key, value)
		}
	}
	response, err := client.Do(request)
	if err != nil {
		return info, errors.New("cannot reach the bilibili danmaku server, check the network and try again")
	}
	defer response.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(response.Body, 2<<20))
	if err != nil {
		return info, errors.New("cannot read the bilibili danmaku info response, try again later")
	}
	if response.StatusCode != http.StatusOK {
		return info, fmt.Errorf("bilibili danmaku info returned status %d, try again later", response.StatusCode)
	}
	if err := json.Unmarshal(raw, &info); err != nil {
		return info, errors.New("bilibili returned unreadable danmaku info, try again later")
	}
	if info.Code != 0 {
		message := strings.TrimSpace(info.Message)
		if message == "" {
			message = fmt.Sprintf("error code %d", info.Code)
		}
		return info, fmt.Errorf("bilibili denied the danmaku connection (%s), check the room ID and update the credentials in login settings", message)
	}
	if info.Data.Token == "" {
		return info, errors.New("bilibili did not return a danmaku token, try again later")
	}
	return info, nil
}

func (s *Source) httpHeaders() http.Header {
	header := http.Header{}
	header.Set("User-Agent", s.userAgent())
	header.Set("Referer", "https://live.bilibili.com/")
	header.Set("Accept", "application/json, text/plain, */*")
	if strings.TrimSpace(s.cfg.Cookie) != "" {
		header.Set("Cookie", strings.TrimSpace(s.cfg.Cookie))
	}
	return header
}

func (s *Source) userAgent() string {
	if strings.TrimSpace(s.cfg.UserAgent) != "" {
		return strings.TrimSpace(s.cfg.UserAgent)
	}
	return defaultUserAgent
}

func pickDanmuHost(hosts []danmuHost) danmuHost {
	for _, host := range hosts {
		if host.Host != "" && host.WssPort > 0 {
			return host
		}
	}
	for _, host := range hosts {
		if host.Host != "" {
			return host
		}
	}
	return danmuHost{}
}

// authPayload builds the danmu authentication frame. The server rejects a
// connection that carries a login cookie but authenticates as uid 0.
func authPayload(cookie string, roomID int64, token, buvid string) []byte {
	join, _ := json.Marshal(map[string]any{
		"uid":      cookieUID(cookie),
		"roomid":   roomID,
		"protover": 3,
		"platform": "web",
		"type":     2,
		"key":      token,
		"buvid":    buvid,
	})
	return join
}

func cookieValue(cookie, key string) string {
	for _, part := range strings.Split(cookie, ";") {
		keyValue := strings.SplitN(strings.TrimSpace(part), "=", 2)
		if len(keyValue) == 2 && keyValue[0] == key {
			return keyValue[1]
		}
	}
	return ""
}

// cookieUID reads the logged-in account ID from the cookie. It returns 0 when
// the cookie has no usable DedeUserID.
func cookieUID(cookie string) int64 {
	raw := strings.TrimSpace(cookieValue(cookie, "DedeUserID"))
	if raw == "" {
		return 0
	}
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		return 0
	}
	return id
}

var digitsOnly = regexp.MustCompile(`\d+`)

func extractDigits(raw string) string {
	if id, err := strconv.ParseInt(raw, 10, 64); err == nil && id > 0 {
		return raw
	}
	if parsed, err := url.Parse(raw); err == nil && parsed.Host != "" {
		path := strings.Trim(parsed.Path, "/")
		segments := strings.Split(path, "/")
		for i := len(segments) - 1; i >= 0; i-- {
			if digitsOnly.MatchString(segments[i]) {
				return digitsOnly.FindString(segments[i])
			}
		}
	}
	if match := digitsOnly.FindString(raw); match != "" {
		return match
	}
	return ""
}

func truncate(value string, limit int) string {
	runes := []rune(value)
	if len(runes) <= limit {
		return value
	}
	return string(runes[:limit]) + "…"
}
