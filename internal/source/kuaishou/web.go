package kuaishou

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"

	"github.com/ohmykreee/live-rechat/internal/source"
)

func (s *Source) runWeb(ctx context.Context, rt source.Runtime) error {
	client := s.httpClient()
	giftCtx, cancelGifts := context.WithTimeout(ctx, 30*time.Second)
	s.loadGiftCatalog(giftCtx, client, rt)
	cancelGifts()
	info, err := s.resolveRoom(ctx, client)
	if err != nil {
		if errors.Is(err, errKuaishouRiskControl) {
			if reporter, ok := rt.(source.RiskControlReporter); ok {
				reporter.RiskControl(err.Error())
			} else {
				rt.Warn(err.Error())
			}
		}
		return err
	}

	wsURL := ""
	for _, candidate := range info.WebSocketURLs {
		normalized := normalizeWebSocketURL(candidate)
		if strings.HasPrefix(normalized, "wss://") || strings.HasPrefix(normalized, "ws://") {
			wsURL = normalized
			break
		}
	}
	if wsURL == "" {
		return errors.New("kuaishou did not return a usable danmaku connection, try again later or switch to the relay")
	}
	header := http.Header{}
	header.Set("User-Agent", defaultUserAgent)
	header.Set("Origin", "https://live.kuaishou.com")
	header.Set("Referer", info.PageURL)
	if strings.TrimSpace(s.cfg.Cookie) != "" {
		header.Set("Cookie", strings.TrimSpace(s.cfg.Cookie))
	}
	dialer := websocket.Dialer{
		HandshakeTimeout: 15 * time.Second,
		Proxy:            http.ProxyFromEnvironment,
	}
	conn, response, err := dialer.DialContext(ctx, wsURL, header)
	if err != nil {
		if response != nil {
			s.logger.Warn("kuaishou websocket rejected", "status", response.Status)
			return fmt.Errorf("kuaishou rejected the danmaku connection (%d), update the login credentials or switch to the relay", response.StatusCode)
		}
		return errors.New("cannot reach the kuaishou danmaku server, check the network or switch to the relay")
	}
	defer conn.Close()
	conn.SetReadLimit(maxKuaishouPayload)
	var writeMu sync.Mutex
	write := func(payload []byte) error {
		writeMu.Lock()
		defer writeMu.Unlock()
		_ = conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
		return conn.WriteMessage(websocket.BinaryMessage, payload)
	}
	pageID := makePageID()
	if err := write(buildEnterRoom(info.Token, info.LiveStreamID, pageID)); err != nil {
		return errors.New("cannot join the kuaishou room, try again later")
	}
	name := strings.TrimSpace(info.DisplayName)
	if name == "" {
		name = info.PrincipalID
	}
	rt.Connected("connected to Kuaishou room " + name)
	rt.Warn("the Kuaishou direct connection only carries public interactions; some follow or enter events may be missing")
	s.logger.Info("kuaishou connected", "principal", info.PrincipalID, "stream", info.LiveStreamID, "gifts", s.gifts.count())

	closeDone := make(chan struct{})
	defer close(closeDone)
	go func() {
		select {
		case <-ctx.Done():
			_ = conn.Close()
		case <-closeDone:
		}
	}()
	heartbeatCtx, cancelHeartbeat := context.WithCancel(ctx)
	defer cancelHeartbeat()
	go func() {
		ticker := time.NewTicker(20 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-heartbeatCtx.Done():
				return
			case <-ticker.C:
				if write(buildHeartbeat(uint64(time.Now().UnixMilli()))) != nil {
					return
				}
			}
		}
	}()

	for {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		_ = conn.SetReadDeadline(time.Now().Add(75 * time.Second))
		messageType, payload, err := conn.ReadMessage()
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			s.logger.Warn("kuaishou websocket lost", "error", err)
			return errors.New("kuaishou danmaku connection lost, reconnecting")
		}
		if messageType != websocket.BinaryMessage {
			continue
		}
		_ = conn.SetReadDeadline(time.Now().Add(75 * time.Second))
		if err := s.handleSocketPayload(payload, rt); err != nil {
			return err
		}
	}
}

func (s *Source) handleSocketPayload(payload []byte, rt source.Runtime) error {
	message, err := decodeSocketMessage(payload)
	if err != nil {
		s.logger.Debug("kuaishou envelope decode failed", "error", err)
		return nil
	}
	data, err := decompressPayload(message.compression, message.payload)
	if err != nil {
		s.logger.Warn("kuaishou payload decompress failed", "error", err)
		return nil
	}
	switch message.payloadType {
	case 101, 102, 104, 105, 300:
		return nil
	case 103:
		code, text := decodeError(data)
		s.logger.Warn("kuaishou error response", "code", code, "message", text)
		if text == "" {
			text = fmt.Sprintf("error code %d", code)
		}
		return fmt.Errorf("kuaishou danmaku server returned an error (%s), try again later or switch to the relay", text)
	case 310:
		feed, err := decodeFeedPush(data)
		if err != nil {
			s.logger.Debug("kuaishou interaction decode failed", "error", err)
			return nil
		}
		s.emitFeed(rt, feed)
		return nil
	case 340:
		list := decodeWatchingList(data)
		s.emitWatching(rt, list)
		return nil
	case 325:
		return errors.New("kuaishou stream has ended, waiting for the streamer to go live again")
	default:
		s.logger.Debug("kuaishou message ignored", "type", message.payloadType, "size", len(data))
		return nil
	}
}

func makePageID() string {
	buf := make([]byte, 8)
	_, _ = rand.Read(buf)
	randomPart := hex.EncodeToString(buf)
	if len(randomPart) < 16 {
		randomPart += "0000000000000000"
	}
	return randomPart[:16] + "_" + fmt.Sprintf("%d", time.Now().UnixMilli())
}
