// Package twitch implements the Twitch live chat input methods.
package twitch

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/ohmykreee/live-rechat/internal/domain"
	"github.com/ohmykreee/live-rechat/internal/source"
)

const (
	helixBase    = "https://api.twitch.tv/helix"
	oauthBase    = "https://id.twitch.tv/oauth2"
	eventsubURL  = "wss://eventsub.wss.twitch.tv/ws"
	ircAddress   = "irc.chat.twitch.tv:6697"
	ircPlainAddr = "irc.chat.twitch.tv:6667"
)

// Config is the Twitch-specific part of the input configuration.
type Config struct {
	Method       string
	Channel      string
	ClientID     string
	ClientSecret string
	AccessToken  string
	RefreshToken string
}

// Source implements exactly one Twitch method per instance.
type Source struct {
	cfg    Config
	logger *slog.Logger
}

func New(cfg Config, logger *slog.Logger) *Source {
	if logger == nil {
		logger = slog.Default()
	}
	return &Source{cfg: cfg, logger: logger}
}

func (s *Source) ID() string       { return "twitch" }
func (s *Source) Platform() string { return domain.PlatformTwitch }
func (s *Source) Method() string   { return s.cfg.Method }

func (s *Source) Run(ctx context.Context, rt source.Runtime) error {
	switch s.cfg.Method {
	case "eventsub":
		return s.runEventSub(ctx, rt)
	case "irc":
		return s.runIRC(ctx, rt)
	default:
		return source.ErrNotConfigured
	}
}

func (s *Source) client() *http.Client {
	return &http.Client{Timeout: 20 * time.Second}
}

// channelLogin normalizes a Twitch channel URL, #channel or login to a login.
func channelLogin(raw string) string {
	value := strings.TrimSpace(raw)
	if value == "" {
		return ""
	}
	if strings.Contains(value, "://") || strings.HasPrefix(value, "www.") || strings.Contains(value, "twitch.tv") {
		if !strings.Contains(value, "://") {
			value = "https://" + value
		}
		if parsed, err := url.Parse(value); err == nil {
			segments := strings.Split(strings.Trim(parsed.Path, "/"), "/")
			if len(segments) > 0 && segments[0] != "" {
				value = segments[0]
			}
		}
	}
	value = strings.TrimPrefix(value, "#")
	value = strings.TrimSpace(value)
	return strings.ToLower(value)
}

func wait(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return nil
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

type badRequestError struct {
	Status  int
	Message string
}

func (e *badRequestError) Error() string {
	if strings.TrimSpace(e.Message) == "" {
		return "Twitch returned status " + strconv.Itoa(e.Status)
	}
	return e.Message
}

func decodeError(status int, body []byte) error {
	var payload struct {
		Message string `json:"message"`
		Error   string `json:"error"`
	}
	if err := json.Unmarshal(body, &payload); err == nil {
		message := strings.TrimSpace(payload.Message)
		if message == "" {
			message = strings.TrimSpace(payload.Error)
		}
		if message != "" {
			return &badRequestError{Status: status, Message: message}
		}
	}
	return &badRequestError{Status: status}
}

var errAccessTokenRejected = errors.New("twitch access token rejected")
