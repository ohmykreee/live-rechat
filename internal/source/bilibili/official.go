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
		return errors.New("请先填写 B 站主播身份码")
	}
	client := &http.Client{Timeout: 20 * time.Second}
	info, err := s.fetchOfficialStart(ctx, client)
	if err != nil {
		return err
	}
	// Release the session on every exit path. The open platform limits how many
	// sessions one room may start, so leaving them behind blocks reconnects.
	defer s.endOfficialGame(client, info.Data.GameInfo.GameID)
	catalogCtx, cancelCatalog := context.WithTimeout(ctx, 12*time.Second)
	s.loadGiftCatalog(catalogCtx, client, info.Data.AnchorInfo.RoomID, rt)
	cancelCatalog()

	if info.Data.WebsocketInfo.AuthBody == "" || len(info.Data.WebsocketInfo.WSSLink) == 0 {
		return errors.New("B站没有返回可用的官方直播间连接，请确认主播身份码有效并已开播")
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
		return errors.New("B站返回的官方直播间地址无法识别，请稍后重试")
	}
	dialer := &net.Dialer{Timeout: 15 * time.Second, KeepAlive: 20 * time.Second}
	conn, err := dialer.DialContext(ctx, "tcp", net.JoinHostPort(serverHost, "2243"))
	if err != nil {
		return errors.New("无法连接B站官方弹幕服务，请检查网络后重试")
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
		return errors.New("无法向B站官方弹幕服务完成认证，请稍后重试")
	}
	rt.Connected(fmt.Sprintf("已连接 B 站官方直播间 %d（身份码）", info.Data.AnchorInfo.RoomID))
	rt.Warn("官方身份码通道不提供在线人数。")
	s.logger.Info("B站官方身份码弹幕已连接", "room", info.Data.AnchorInfo.RoomID, "game_id", info.Data.GameInfo.GameID)

	done := make(chan struct{})
	defer close(done)
	go func() {
		select {
		case <-ctx.Done():
			_ = conn.Close()
		case <-done:
		}
	}()
	heartbeatCtx, cancelHeartbeat := context.WithCancel(ctx)
	defer cancelHeartbeat()
	go func() {
		ticker := time.NewTicker(25 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-heartbeatCtx.Done():
				return
			case <-ticker.C:
				if err := write(3, opHeartbeat, authBody); err != nil {
					return
				}
			}
		}
	}()
	go s.officialPlatformHeartbeat(heartbeatCtx, client, info.Data.GameInfo.GameID, rt)

	decoder := newParser("official")
	for {
		_ = conn.SetReadDeadline(time.Now().Add(90 * time.Second))
		if ctx.Err() != nil {
			return ctx.Err()
		}
		frame, err := readFrame(conn)
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			s.logger.Warn("B站官方弹幕读取失败", "error", err)
			return errors.New("B站官方弹幕连接中断，正在自动重连")
		}
		packets := decodeLoose(frame)
		for _, pkt := range packets {
			if pkt.op != opCommand {
				continue
			}
			switch openCommand(pkt.body) {
			case "LIVE_OPEN_PLATFORM_LIVE_END":
				s.logger.Info("B站直播已结束", "room", info.Data.AnchorInfo.RoomID)
				return errors.New("B站直播已结束，等待主播重新开播")
			case "LIVE_OPEN_PLATFORM_INTERACTION_END":
				s.logger.Info("B站官方消息推送已结束", "room", info.Data.AnchorInfo.RoomID)
				return errors.New("B站官方消息推送已结束，正在重新连接")
			}
			s.logger.Debug("B站官方弹幕原文", "payload", truncate(string(pkt.body), 800))
			for _, event := range decoder.parseRaw(pkt.body) {
				rt.Emit(event)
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

func (s *Source) fetchOfficialStart(ctx context.Context, client *http.Client) (openStartResponse, error) {
	var out openStartResponse
	payload := map[string]any{
		"code":   strings.TrimSpace(s.cfg.IdentityCode),
		"app_id": s.cfg.AppID,
	}
	signHeaders, err := s.sign(ctx, client, payload)
	if err != nil {
		return out, err
	}
	raw, _ := json.Marshal(payload)
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://live-open.biliapi.com/v2/app/start", bytes.NewReader(raw))
	if err != nil {
		return out, errors.New("无法准备B站官方直播间请求")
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
		return out, errors.New("连接B站官方直播间失败，请检查网络后重试")
	}
	defer response.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(response.Body, 2<<20))
	if response.StatusCode != http.StatusOK {
		return out, fmt.Errorf("B站官方直播间返回异常状态（%d），请检查身份码后重试", response.StatusCode)
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return out, errors.New("B站官方直播间返回了无法识别的数据，请稍后重试")
	}
	if out.Code != 0 {
		message := strings.TrimSpace(out.Message)
		if message == "" {
			message = fmt.Sprintf("错误码 %d", out.Code)
		}
		return out, fmt.Errorf("B站没有启动官方直播间（%s），请确认身份码有效且直播已开始", message)
	}
	return out, nil
}

func (s *Source) sign(ctx context.Context, client *http.Client, payload map[string]any) (http.Header, error) {
	signURL := strings.TrimSpace(s.cfg.SignURL)
	if signURL == "" {
		return nil, errors.New("签名服务地址为空，请在设置页填写")
	}
	raw, _ := json.Marshal(payload)
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, signURL, bytes.NewReader(raw))
	if err != nil {
		return nil, errors.New("签名服务地址格式不正确，请检查后重试")
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json")
	response, err := client.Do(request)
	if err != nil {
		return nil, errors.New("身份码签名服务暂时不可用，请稍后重试或更换签名服务地址")
	}
	defer response.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return nil, fmt.Errorf("身份码签名服务返回异常状态（%d），请稍后重试", response.StatusCode)
	}
	var fields map[string]any
	if err := json.Unmarshal(body, &fields); err != nil {
		return nil, errors.New("身份码签名服务返回了无法识别的数据，请稍后重试")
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
		return nil, errors.New("身份码签名服务没有返回签名信息，请检查身份码和服务地址")
	}
	return headers, nil
}

func (s *Source) officialPlatformHeartbeat(ctx context.Context, client *http.Client, gameID string, rt source.Runtime) {
	if strings.TrimSpace(gameID) == "" {
		return
	}
	ticker := time.NewTicker(60 * time.Second)
	defer ticker.Stop()
	failed := false
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			payload := map[string]any{"game_id": gameID}
			headers, err := s.sign(ctx, client, payload)
			if err != nil {
				if !failed {
					rt.Warn("官方直播间心跳未能续期，如果消息中断请重新连接。")
					failed = true
				}
				continue
			}
			raw, _ := json.Marshal(payload)
			request, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://live-open.biliapi.com/v2/app/heartbeat", bytes.NewReader(raw))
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
					rt.Warn("官方直播间心跳未能续期，如果消息中断请重新连接。")
					failed = true
				}
				continue
			}
			_ = response.Body.Close()
			failed = false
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
	payload := map[string]any{"app_id": s.cfg.AppID, "game_id": gameID}
	headers, err := s.sign(ctx, client, payload)
	if err != nil {
		return
	}
	raw, _ := json.Marshal(payload)
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://live-open.biliapi.com/v2/app/end", bytes.NewReader(raw))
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
