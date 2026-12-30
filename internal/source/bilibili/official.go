package bilibili

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/ohmykreee/live-rechat/internal/source"
)

const (
	defaultOfficialAppID   = "1800837288258"
	defaultOfficialSignURL = "https://rechat.kre3.net/sign/bopen"
)

var (
	officialStartURL     = "https://live-open.biliapi.com/v2/app/start"
	officialHeartbeatURL = "https://live-open.biliapi.com/v2/app/heartbeat"
	officialEndURL       = "https://live-open.biliapi.com/v2/app/end"
)

// errOfficialSessionExpired ends the current long-link connection so the
// supervisor opens a new session with a new game_id.
var errOfficialSessionExpired = errors.New("bilibili official room heartbeat expired (7003), reconnecting")

type openStartResponse struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    struct {
		GameInfo struct {
			GameID string `json:"game_id"`
		} `json:"game_info"`
		AnchorInfo struct {
			RoomID int64 `json:"room_id"`
		} `json:"anchor_info"`
		WebsocketInfo struct {
			AuthBody string   `json:"auth_body"`
			WSSLink  []string `json:"wss_link"`
		} `json:"websocket_info"`
	} `json:"data"`
}

func (s *Source) runOfficial(ctx context.Context, rt source.Runtime) error {
	if strings.TrimSpace(s.cfg.IdentityCode) == "" {
		return errors.New("enter the bilibili identity code first")
	}
	client := &http.Client{Timeout: 20 * time.Second}
	info, err := s.fetchOfficialStart(ctx, client)
	if err != nil {
		return err
	}
	s.officialRoomID.Store(info.Data.AnchorInfo.RoomID)
	// Release the session on every exit path. The open platform limits how many
	// sessions one room may start, so leaving them behind blocks reconnects.
	defer s.endOfficialGame(client, info.Data.GameInfo.GameID)
	catalogCtx, cancelCatalog := context.WithTimeout(ctx, 12*time.Second)
	s.loadGiftCatalog(catalogCtx, client, info.Data.AnchorInfo.RoomID, rt)
	cancelCatalog()

	if info.Data.WebsocketInfo.AuthBody == "" || len(info.Data.WebsocketInfo.WSSLink) == 0 {
		return errors.New("bilibili did not return a usable official room connection, check that the identity code is valid and the stream is live")
	}
	serverHost := ""
	for _, link := range info.Data.WebsocketInfo.WSSLink {
		parsed, parseErr := url.Parse(link)
		if parseErr == nil && parsed.Hostname() != "" {
			serverHost = parsed.Hostname()
			break
		}
	}
	if serverHost == "" {
		return errors.New("bilibili returned an unrecognized official room address, try again later")
	}
	dialer := &net.Dialer{Timeout: 15 * time.Second, KeepAlive: 20 * time.Second}
	conn, err := dialer.DialContext(ctx, "tcp", net.JoinHostPort(serverHost, "2243"))
	if err != nil {
		return errors.New("cannot reach the bilibili official danmaku server, check the network and try again")
	}
	defer conn.Close()
	var writeMu sync.Mutex
	write := func(version uint16, op int32, body []byte) error {
		writeMu.Lock()
		defer writeMu.Unlock()
		_ = conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
		_, err := conn.Write(encodePacket(version, op, body))
		return err
	}
	authBody := []byte(info.Data.WebsocketInfo.AuthBody)
	if err := write(3, opAuth, authBody); err != nil {
		return errors.New("cannot authenticate with the bilibili official danmaku server, try again later")
	}
	rt.Connected(fmt.Sprintf("connected to Bilibili official room %d (identity code)", info.Data.AnchorInfo.RoomID))
	rt.Warn("the official identity-code channel does not provide viewer counts")
	s.logger.Info("bilibili official connected", "room", info.Data.AnchorInfo.RoomID, "game_id", info.Data.GameInfo.GameID)

	done := make(chan struct{})
	defer close(done)
	sessionCtx, cancelSession := context.WithCancelCause(ctx)
	defer cancelSession(nil)
	go func() {
		select {
		case <-sessionCtx.Done():
			_ = conn.Close()
		case <-done:
		}
	}()
	go s.officialLongLinkHeartbeat(sessionCtx, 25*time.Second, func() error {
		return write(3, opHeartbeat, authBody)
	}, func() {
		_ = conn.Close()
	})
	go func() {
		if err := s.officialPlatformHeartbeat(sessionCtx, client, info.Data.GameInfo.GameID, rt, 60*time.Second); err != nil {
			cancelSession(err)
		}
	}()

	decoder := newParser("official")
	for {
		_ = conn.SetReadDeadline(time.Now().Add(90 * time.Second))
		if cause := context.Cause(sessionCtx); cause != nil {
			return cause
		}
		frame, err := readFrame(conn)
		if err != nil {
			if cause := context.Cause(sessionCtx); cause != nil {
				return cause
			}
			s.logger.Warn("bilibili official read failed", "error", err)
			return errors.New("bilibili official danmaku connection lost, reconnecting")
		}
		packets := decodeLoose(frame)
		for _, pkt := range packets {
			if pkt.op != opCommand {
				continue
			}
			switch openCommand(pkt.body) {
			case "LIVE_OPEN_PLATFORM_LIVE_END":
				s.logger.Info("bilibili live ended", "room", info.Data.AnchorInfo.RoomID)
				return errors.New("bilibili stream has ended, waiting for the streamer to go live again")
			case "LIVE_OPEN_PLATFORM_INTERACTION_END":
				s.logger.Info("bilibili official push ended", "room", info.Data.AnchorInfo.RoomID)
				return errors.New("bilibili official message push ended, reconnecting")
			}
			s.logger.Debug("bilibili official payload", "payload", truncate(string(pkt.body), 800))
			for _, event := range decoder.parseRaw(pkt.body) {
				rt.Emit(event)
			}
		}
	}
}

// officialLongLinkHeartbeat sends the protocol heartbeat until the session
// ends. A write failure closes the connection so the reader stops waiting for
// the platform to drop it.
func (s *Source) officialLongLinkHeartbeat(ctx context.Context, interval time.Duration, send func() error, onFailure func()) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := send(); err != nil {
				s.logger.Warn("bilibili official long-link heartbeat failed", "error", err)
				onFailure()
				return
			}
		}
	}
}

// openCommand decodes only the command name so control messages can be handled
// before the regular parser sees them.
func openCommand(body []byte) string {
	var envelope struct {
		Cmd string `json:"cmd"`
	}
	if err := json.Unmarshal(body, &envelope); err != nil {
		return ""
	}
	return envelope.Cmd
}

func (s *Source) officialAppID() string {
	if value := strings.TrimSpace(s.cfg.AppID); value != "" {
		return value
	}
	return defaultOfficialAppID
}

func (s *Source) officialSignURL() string {
	if value := strings.TrimSpace(s.cfg.SignURL); value != "" {
		return value
	}
	return defaultOfficialSignURL
}

func (s *Source) fetchOfficialStart(ctx context.Context, client *http.Client) (openStartResponse, error) {
	var out openStartResponse
	payload := map[string]any{
		"code":   strings.TrimSpace(s.cfg.IdentityCode),
		"app_id": s.officialAppID(),
	}
	signHeaders, err := s.sign(ctx, client, payload)
	if err != nil {
		return out, err
	}
	raw, _ := json.Marshal(payload)
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, officialStartURL, bytes.NewReader(raw))
	if err != nil {
		return out, errors.New("cannot prepare the bilibili official room request")
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json")
	for key, values := range signHeaders {
		for _, value := range values {
			request.Header.Set(key, value)
		}
	}
	response, err := client.Do(request)
	if err != nil {
		return out, errors.New("cannot connect to the bilibili official room, check the network and try again")
	}
	defer response.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(response.Body, 2<<20))
	if response.StatusCode != http.StatusOK {
		return out, fmt.Errorf("bilibili official room returned status %d, check the identity code and try again", response.StatusCode)
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return out, errors.New("bilibili official room returned unreadable data, try again later")
	}
	if out.Code != 0 {
		message := strings.TrimSpace(out.Message)
		if message == "" {
			message = fmt.Sprintf("error code %d", out.Code)
		}
		return out, fmt.Errorf("bilibili did not start the official room (%s), check that the identity code is valid and the stream has started", message)
	}
	return out, nil
}

func (s *Source) sign(ctx context.Context, client *http.Client, payload map[string]any) (http.Header, error) {
	signURL := s.officialSignURL()
	raw, _ := json.Marshal(payload)
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, signURL, bytes.NewReader(raw))
	if err != nil {
		return nil, errors.New("signature service URL is invalid, check it and try again")
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json")
	response, err := client.Do(request)
	if err != nil {
		return nil, errors.New("identity code signature service is unavailable, try again later or use another signature service URL")
	}
	defer response.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return nil, fmt.Errorf("identity code signature service returned status %d, try again later", response.StatusCode)
	}
	var fields map[string]any
	if err := json.Unmarshal(body, &fields); err != nil {
		return nil, errors.New("identity code signature service returned unreadable data, try again later")
	}
	headers := http.Header{}
	allowed := 0
	for key, value := range fields {
		text, ok := value.(string)
		if !ok || text == "" {
			continue
		}
		headers.Set(key, text)
		allowed++
	}
	if allowed == 0 {
		return nil, errors.New("identity code signature service returned no signature headers, check the identity code and the service URL")
	}
	return headers, nil
}

// officialPlatformHeartbeat keeps the open-platform session alive. It returns
// errOfficialSessionExpired when the platform reports that the session is gone.
func (s *Source) officialPlatformHeartbeat(ctx context.Context, client *http.Client, gameID string, rt source.Runtime, interval time.Duration) error {
	if strings.TrimSpace(gameID) == "" {
		return nil
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	failed := false
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			payload := map[string]any{"game_id": gameID}
			headers, err := s.sign(ctx, client, payload)
			if err != nil {
				if !failed {
					rt.Warn("the official room heartbeat could not be renewed; retrying")
					failed = true
				}
				continue
			}
			raw, _ := json.Marshal(payload)
			request, err := http.NewRequestWithContext(ctx, http.MethodPost, officialHeartbeatURL, bytes.NewReader(raw))
			if err != nil {
				continue
			}
			request.Header.Set("Content-Type", "application/json")
			request.Header.Set("Accept", "application/json")
			for key, values := range headers {
				for _, value := range values {
					request.Header.Set(key, value)
				}
			}
			response, err := client.Do(request)
			if err != nil {
				if !failed {
					rt.Warn("the official room heartbeat could not be renewed; retrying")
					failed = true
				}
				continue
			}
			body, readErr := io.ReadAll(io.LimitReader(response.Body, 1<<20))
			_ = response.Body.Close()
			var result struct {
				Code int `json:"code"`
			}
			decoded := readErr == nil && json.Unmarshal(body, &result) == nil
			if response.StatusCode == http.StatusOK && decoded && result.Code == 0 {
				failed = false
				continue
			}
			if decoded && result.Code == 7003 {
				return errOfficialSessionExpired
			}
			if !failed {
				rt.Warn("the official room heartbeat could not be renewed; retrying")
				failed = true
			}
		}
	}
}

// endOfficialGame tells the open platform that this session is over. It runs
// with its own context because the connection context is already cancelled.
func (s *Source) endOfficialGame(client *http.Client, gameID string) {
	gameID = strings.TrimSpace(gameID)
	if gameID == "" {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	payload := map[string]any{"app_id": s.officialAppID(), "game_id": gameID}
	headers, err := s.sign(ctx, client, payload)
	if err != nil {
		return
	}
	raw, _ := json.Marshal(payload)
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, officialEndURL, bytes.NewReader(raw))
	if err != nil {
		return
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json")
	for key, values := range headers {
		for _, value := range values {
			request.Header.Set(key, value)
		}
	}
	response, err := client.Do(request)
	if err != nil {
		return
	}
	_ = response.Body.Close()
}
