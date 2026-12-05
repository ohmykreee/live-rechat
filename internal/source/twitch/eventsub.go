package twitch

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"

	"github.com/ohmykreee/live-rechat/internal/source"
)

type eventsubWelcomePayload struct {
	Session struct {
		ID                      string  `json:"id"`
		Status                  string  `json:"status"`
		KeepaliveTimeoutSeconds int     `json:"keepalive_timeout_seconds"`
		ReconnectURL            *string `json:"reconnect_url"`
	} `json:"session"`
}

type eventsubFrame struct {
	Metadata struct {
		MessageID        string `json:"message_id"`
		MessageType      string `json:"message_type"`
		MessageTimestamp string `json:"message_timestamp"`
	} `json:"metadata"`
	Payload json.RawMessage `json:"payload"`
}

type eventsubNotification struct {
	Subscription struct {
		ID      string `json:"id"`
		Type    string `json:"type"`
		Version string `json:"version"`
		Status  string `json:"status"`
	} `json:"subscription"`
	Event json.RawMessage `json:"event"`
}

type eventsubReconnect struct {
	Session struct {
		ID           string `json:"id"`
		Status       string `json:"status"`
		ReconnectURL string `json:"reconnect_url"`
	} `json:"session"`
}

type subscriptionRequest struct {
	Type      string            `json:"type"`
	Version   string            `json:"version"`
	Condition map[string]string `json:"condition"`
	Transport struct {
		Method    string `json:"method"`
		SessionID string `json:"session_id"`
	} `json:"transport"`
}

type subscriptionSpec struct {
	Type      string
	Version   string
	Condition map[string]string
	Required  bool
}

func (s *Source) runEventSub(ctx context.Context, rt source.Runtime) error {
	client := s.client()
	auth := newAuth(s.cfg, rt, s.logger)
	if err := auth.ensure(ctx, client); err != nil {
		return err
	}
	if !auth.hasScope("user:read:chat") {
		return errors.New("the Twitch access token is missing the user:read:chat scope; regenerate it with that scope and reconnect")
	}
	broadcasterID, broadcasterLogin, err := resolveBroadcaster(ctx, client, auth, s.cfg.Channel)
	if err != nil {
		return err
	}
	conn, sessionID, keepalive, err := dialEventSub(ctx, eventsubURL, true)
	if err != nil {
		return err
	}
	defer conn.Close()

	_, _, userID, _ := auth.current()
	specs := []subscriptionSpec{
		{
			Type:    "channel.chat.message",
			Version: "1",
			Condition: map[string]string{
				"broadcaster_user_id": broadcasterID,
				"user_id":             userID,
			},
			Required: true,
		},
		{
			Type:    "channel.chat.notification",
			Version: "1",
			Condition: map[string]string{
				"broadcaster_user_id": broadcasterID,
				"user_id":             userID,
			},
		},
		{
			Type:    "channel.follow",
			Version: "2",
			Condition: map[string]string{
				"broadcaster_user_id": broadcasterID,
				"moderator_user_id":   userID,
			},
		},
		{
			Type:    "channel.channel_points_custom_reward_redemption.add",
			Version: "1",
			Condition: map[string]string{
				"broadcaster_user_id": broadcasterID,
			},
		},
	}
	for _, spec := range specs {
		if err := createSubscription(ctx, client, auth, sessionID, spec); err != nil {
			if spec.Required {
				return fmt.Errorf("cannot subscribe to %s: %w", spec.Type, err)
			}
			rt.Warn(fmt.Sprintf("Twitch event %s is unavailable: %s", spec.Type, err.Error()))
			s.logger.Warn("twitch subscription unavailable", "type", spec.Type, "error", err)
		}
	}
	rt.Connected(fmt.Sprintf("connected to Twitch #%s (EventSub)", broadcasterLogin))
	s.logger.Info("twitch eventsub connected", "channel", broadcasterLogin)

	refreshCtx, cancelRefresh := context.WithCancel(ctx)
	defer cancelRefresh()
	go func() {
		ticker := time.NewTicker(10 * time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-refreshCtx.Done():
				return
			case <-ticker.C:
				if err := auth.ensure(refreshCtx, client); err != nil {
					s.logger.Warn("twitch token refresh failed", "error", err)
				}
			}
		}
	}()

	return s.readEventSub(refreshCtx, rt, conn, keepalive)
}

func resolveBroadcaster(ctx context.Context, client *http.Client, auth *authState, raw string) (string, string, error) {
	channel := channelLogin(raw)
	if channel == "" {
		return "", "", errors.New("enter a Twitch channel before enabling Twitch")
	}
	query := url.Values{}
	if _, err := strconv.ParseInt(channel, 10, 64); err == nil {
		query.Set("id", channel)
	} else {
		query.Set("login", channel)
	}
	body, err := auth.doHelix(ctx, client, http.MethodGet, "/users", query, nil)
	if err != nil {
		return "", "", err
	}
	var payload struct {
		Data []struct {
			ID    string `json:"id"`
			Login string `json:"login"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return "", "", errors.New("Twitch returned an unreadable channel lookup, try again later")
	}
	if len(payload.Data) == 0 {
		return "", "", errors.New("Twitch did not find that channel; check the channel name and try again")
	}
	return payload.Data[0].ID, payload.Data[0].Login, nil
}

func dialEventSub(ctx context.Context, endpoint string, addKeepalive bool) (*websocket.Conn, string, time.Duration, error) {
	if addKeepalive && !strings.Contains(endpoint, "keepalive_timeout_seconds=") {
		separator := "?"
		if strings.Contains(endpoint, "?") {
			separator = "&"
		}
		endpoint += separator + "keepalive_timeout_seconds=20"
	}
	dialer := websocket.Dialer{
		HandshakeTimeout: 15 * time.Second,
		Proxy:            http.ProxyFromEnvironment,
	}
	conn, response, err := dialer.DialContext(ctx, endpoint, nil)
	if err != nil {
		if ctx.Err() != nil {
			return nil, "", 0, ctx.Err()
		}
		if response != nil {
			return nil, "", 0, fmt.Errorf("Twitch rejected the EventSub connection (%d), try again later", response.StatusCode)
		}
		return nil, "", 0, errors.New("cannot reach Twitch EventSub, check the network and try again")
	}
	conn.SetReadLimit(4 << 20)
	sessionID, keepalive, err := readWelcome(conn)
	if err != nil {
		conn.Close()
		return nil, "", 0, err
	}
	return conn, sessionID, keepalive, nil
}

func readWelcome(conn *websocket.Conn) (string, time.Duration, error) {
	_ = conn.SetReadDeadline(time.Now().Add(30 * time.Second))
	_, data, err := conn.ReadMessage()
	if err != nil {
		return "", 0, errors.New("Twitch EventSub did not send a welcome message, try again later")
	}
	var frame eventsubFrame
	if err := json.Unmarshal(data, &frame); err != nil || frame.Metadata.MessageType != "session_welcome" {
		return "", 0, errors.New("Twitch EventSub sent an unexpected welcome message, try again later")
	}
	var payload eventsubWelcomePayload
	if err := json.Unmarshal(frame.Payload, &payload); err != nil || payload.Session.ID == "" {
		return "", 0, errors.New("Twitch EventSub sent an unreadable welcome message, try again later")
	}
	keepalive := time.Duration(payload.Session.KeepaliveTimeoutSeconds) * time.Second
	if keepalive <= 0 {
		keepalive = 10 * time.Second
	}
	return payload.Session.ID, keepalive, nil
}

func createSubscription(ctx context.Context, client *http.Client, auth *authState, sessionID string, spec subscriptionSpec) error {
	var request subscriptionRequest
	request.Type = spec.Type
	request.Version = spec.Version
	request.Condition = spec.Condition
	request.Transport.Method = "websocket"
	request.Transport.SessionID = sessionID
	_, err := auth.doHelix(ctx, client, http.MethodPost, "/eventsub/subscriptions", nil, request)
	if err == nil {
		return nil
	}
	var bad *badRequestError
	if errors.As(err, &bad) {
		if bad.Status == http.StatusConflict {
			return nil
		}
		if bad.Status == http.StatusForbidden {
			return errors.New("the access token is missing the required scope for this event, grant it and reconnect")
		}
		if bad.Status == http.StatusTooManyRequests {
			return errors.New("Twitch subscription limits were reached, disable other clients and reconnect")
		}
	}
	return err
}

func (s *Source) readEventSub(ctx context.Context, rt source.Runtime, conn *websocket.Conn, keepalive time.Duration) error {
	deadline := func() {
		_ = conn.SetReadDeadline(time.Now().Add(keepalive + 20*time.Second))
	}
	deadline()
	stopWatch := watchConnection(ctx, conn)
	defer func() {
		stopWatch()
		_ = conn.Close()
	}()
	seen := newSeenIDs(2000)
	for {
		_, data, err := conn.ReadMessage()
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return errors.New("Twitch EventSub connection lost, reconnecting")
		}
		var frame eventsubFrame
		if err := json.Unmarshal(data, &frame); err != nil {
			continue
		}
		switch frame.Metadata.MessageType {
		case "session_keepalive":
			deadline()
		case "notification":
			deadline()
			var notification eventsubNotification
			if err := json.Unmarshal(frame.Payload, &notification); err != nil {
				continue
			}
			if seen.add(eventIdentifier(notification.Event)) {
				continue
			}
			for _, event := range eventsubEvents(notification.Subscription.Type, notification.Event) {
				rt.Emit(event)
			}
		case "session_reconnect":
			deadline()
			var reconnect eventsubReconnect
			if err := json.Unmarshal(frame.Payload, &reconnect); err != nil || reconnect.Session.ReconnectURL == "" {
				return errors.New("Twitch EventSub asked to reconnect without a usable address")
			}
			next, _, nextKeepalive, err := dialEventSub(ctx, reconnect.Session.ReconnectURL, false)
			if err != nil {
				return err
			}
			old := conn
			stopWatch()
			conn = next
			keepalive = nextKeepalive
			stopWatch = watchConnection(ctx, conn)
			deadline()
			s.logger.Info("twitch eventsub session migrated")
			_ = old.Close()
		case "revocation":
			deadline()
			var revocation struct {
				Subscription struct {
					Type   string `json:"type"`
					Status string `json:"status"`
				} `json:"subscription"`
			}
			if json.Unmarshal(frame.Payload, &revocation) == nil {
				rt.Warn(fmt.Sprintf("Twitch revoked %s (%s)", revocation.Subscription.Type, revocation.Subscription.Status))
			}
		default:
			deadline()
		}
	}
}

// watchConnection closes the current WebSocket when the source is cancelled so
// shutdown does not wait for the next keepalive deadline.
func watchConnection(ctx context.Context, conn *websocket.Conn) func() {
	done := make(chan struct{})
	go func() {
		select {
		case <-ctx.Done():
			_ = conn.Close()
		case <-done:
		}
	}()
	var once sync.Once
	return func() {
		once.Do(func() { close(done) })
	}
}

// eventIdentifier returns the platform message id used for duplicate
// suppression; Twitch delivers at least once.
func eventIdentifier(raw json.RawMessage) string {
	var payload struct {
		MessageID string `json:"message_id"`
		ID        string `json:"id"`
	}
	if json.Unmarshal(raw, &payload) == nil {
		if payload.MessageID != "" {
			return payload.MessageID
		}
		return payload.ID
	}
	return ""
}

type seenIDs struct {
	order []string
	set   map[string]bool
	limit int
}

func newSeenIDs(limit int) *seenIDs {
	return &seenIDs{set: map[string]bool{}, limit: limit}
}

// add reports true when the id was already seen.
func (s *seenIDs) add(id string) bool {
	id = strings.TrimSpace(id)
	if id == "" {
		return false
	}
	if s.set[id] {
		return true
	}
	s.set[id] = true
	s.order = append(s.order, id)
	if len(s.order) > s.limit {
		delete(s.set, s.order[0])
		s.order = s.order[1:]
	}
	return false
}
