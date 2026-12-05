// Package youtube implements the YouTube live chat input methods.
package youtube

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ohmykreee/live-rechat/internal/domain"
	"github.com/ohmykreee/live-rechat/internal/source"
)

const defaultUserAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"

// Config is the YouTube-specific part of the input configuration.
type Config struct {
	Method         string
	Target         string
	APIKey         string
	PollIntervalMS int
}

// Source implements exactly one YouTube method per instance.
type Source struct {
	cfg    Config
	logger *slog.Logger

	seenMu sync.Mutex
	seen   map[string]bool
}

func New(cfg Config, logger *slog.Logger) *Source {
	if logger == nil {
		logger = slog.Default()
	}
	return &Source{cfg: cfg, logger: logger, seen: map[string]bool{}}
}

func (s *Source) ID() string       { return "youtube" }
func (s *Source) Platform() string { return domain.PlatformYouTube }
func (s *Source) Method() string   { return s.cfg.Method }

func (s *Source) Run(ctx context.Context, rt source.Runtime) error {
	switch s.cfg.Method {
	case "official":
		return s.runOfficial(ctx, rt)
	case "web":
		return s.runWeb(ctx, rt)
	default:
		return source.ErrNotConfigured
	}
}

func (s *Source) pollInterval() time.Duration {
	interval := time.Duration(s.cfg.PollIntervalMS) * time.Millisecond
	if interval < time.Second {
		interval = time.Second
	}
	if interval > time.Minute {
		interval = time.Minute
	}
	return interval
}

// firstSeen reports whether the platform message id is new for this source
// instance. It keeps the initial page from replaying messages after a reconnect.
func (s *Source) firstSeen(id string) bool {
	id = strings.TrimSpace(id)
	if id == "" {
		return true
	}
	s.seenMu.Lock()
	defer s.seenMu.Unlock()
	if s.seen[id] {
		return false
	}
	if len(s.seen) > 8000 {
		s.seen = map[string]bool{}
	}
	s.seen[id] = true
	return true
}

func (s *Source) client() *http.Client {
	return &http.Client{Timeout: 20 * time.Second}
}

// wait sleeps or returns the context error.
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

var videoIDPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{11}$`)
var channelIDPattern = regexp.MustCompile(`^UC[0-9A-Za-z_-]{22}$`)

// parseVideoID extracts an 11 character video id from a bare id or a YouTube
// video URL. Channel URLs are not video URLs and return an empty string.
func parseVideoID(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if videoIDPattern.MatchString(raw) {
		return raw
	}
	if !strings.Contains(raw, "://") && !strings.HasPrefix(raw, "youtu") && !strings.HasPrefix(raw, "www.") && !strings.HasPrefix(raw, "m.") {
		// A bare value such as "watch?v=..." from a copied link fragment.
		if match := watchParamPattern.FindStringSubmatch(raw); len(match) == 2 {
			return match[1]
		}
		return ""
	}
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	parsed, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	host := strings.ToLower(strings.TrimPrefix(strings.TrimPrefix(parsed.Host, "www."), "m."))
	path := strings.Trim(parsed.Path, "/")
	segments := strings.Split(path, "/")
	if host == "youtu.be" && len(segments) > 0 {
		if id := segments[0]; videoIDPattern.MatchString(id) {
			return id
		}
		return ""
	}
	if host != "youtube.com" && !strings.HasSuffix(host, ".youtube.com") && host != "youtube-nocookie.com" {
		return ""
	}
	switch segments[0] {
	case "watch", "watch_popup":
		if id := parsed.Query().Get("v"); videoIDPattern.MatchString(id) {
			return id
		}
	case "live", "embed", "v", "e":
		if len(segments) > 1 && videoIDPattern.MatchString(segments[1]) {
			return segments[1]
		}
	case "shorts":
		if len(segments) > 1 && videoIDPattern.MatchString(segments[1]) {
			return segments[1]
		}
	}
	return ""
}

var watchParamPattern = regexp.MustCompile(`(?:^|[?&])v=([A-Za-z0-9_-]{11})`)

// channelRef is a channel lookup taken from a URL, @handle or channel id.
type channelRef struct {
	id       string
	handle   string
	username string
}

func parseChannelRef(raw string) channelRef {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return channelRef{}
	}
	if channelIDPattern.MatchString(raw) {
		return channelRef{id: raw}
	}
	if strings.HasPrefix(raw, "@") {
		return channelRef{handle: strings.TrimPrefix(raw, "@")}
	}
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	parsed, err := url.Parse(raw)
	if err != nil {
		return channelRef{}
	}
	host := strings.ToLower(strings.TrimPrefix(strings.TrimPrefix(parsed.Host, "www."), "m."))
	if host != "youtube.com" && !strings.HasSuffix(host, ".youtube.com") && host != "youtube-nocookie.com" {
		return channelRef{}
	}
	segments := strings.Split(strings.Trim(parsed.Path, "/"), "/")
	if len(segments) == 0 {
		return channelRef{}
	}
	switch segments[0] {
	case "channel":
		if len(segments) > 1 && channelIDPattern.MatchString(segments[1]) {
			return channelRef{id: segments[1]}
		}
	case "user":
		if len(segments) > 1 {
			return channelRef{username: segments[1]}
		}
	case "c":
		if len(segments) > 1 {
			return channelRef{handle: segments[1]}
		}
	case "shorts", "live", "watch", "embed", "v", "e":
		if id := parseVideoID(raw); id != "" {
			return channelRef{}
		}
	default:
		if strings.HasPrefix(segments[0], "@") {
			return channelRef{handle: strings.TrimPrefix(segments[0], "@")}
		}
	}
	return channelRef{}
}

func emitViewerStats(rt source.Runtime, viewers string) {
	viewers = strings.TrimSpace(viewers)
	if viewers == "" {
		return
	}
	count, err := strconv.Atoi(viewers)
	if err != nil || count < 0 {
		return
	}
	rt.Emit(domain.Event{
		Platform:   domain.PlatformYouTube,
		Source:     "api",
		OccurredAt: time.Now(),
		Room: &domain.RoomStats{
			Online: count,
			Text:   viewers,
			Metric: domain.RoomMetricWatching,
		},
	})
}

func truncate(value string, limit int) string {
	runes := []rune(value)
	if len(runes) <= limit {
		return value
	}
	return string(runes[:limit]) + "…"
}

var errChatEnded = errors.New("the YouTube live chat ended, waiting for the next broadcast")

type apiFailure struct {
	Status  int
	Message string
	Reasons []string
}

func (e *apiFailure) Error() string {
	message := strings.TrimSpace(e.Message)
	if message == "" {
		message = fmt.Sprintf("HTTP %d", e.Status)
	}
	if len(e.Reasons) > 0 {
		return fmt.Sprintf("%s (%s)", message, strings.Join(e.Reasons, ", "))
	}
	return message
}

func (e *apiFailure) hasReason(reason string) bool {
	for _, candidate := range e.Reasons {
		if candidate == reason {
			return true
		}
	}
	return false
}

func asAPIFailure(err error) (*apiFailure, bool) {
	var failure *apiFailure
	if errors.As(err, &failure) {
		return failure, true
	}
	return nil, false
}
