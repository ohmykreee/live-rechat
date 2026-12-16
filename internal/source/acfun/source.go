package acfun

import (
	"context"
	"log/slog"
	"strconv"
	"sync"
	"time"

	"github.com/ohmykreee/live-rechat/internal/domain"
	"github.com/ohmykreee/live-rechat/internal/source"
)

// Connection methods. Both read the same room feed; they differ only in the
// identity that requests the room ticket.
const (
	methodAnonymous = "anonymous"
	methodLogin     = "login"
)

// defaultUserAgent is the browser identity the AcFun web endpoints expect.
const defaultUserAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"

// Config is the AcFun-specific part of the input configuration.
type Config struct {
	Method string
	Room   string
	Cookie string
}

// Source implements exactly one AcFun connection method per instance.
type Source struct {
	cfg            Config
	logger         *slog.Logger
	gifts          giftCatalog
	catalogMu      sync.Mutex
	catalogStateMu sync.RWMutex
	catalogSession *giftCatalogSession
}

func New(cfg Config, logger *slog.Logger) *Source {
	if logger == nil {
		logger = slog.Default()
	}
	return &Source{cfg: cfg, logger: logger}
}

func (s *Source) ID() string       { return "acfun" }
func (s *Source) Platform() string { return domain.PlatformAcFun }
func (s *Source) Method() string   { return s.cfg.Method }

func (s *Source) Run(ctx context.Context, rt source.Runtime) error {
	switch s.cfg.Method {
	case methodAnonymous, methodLogin:
		return s.run(ctx, rt)
	default:
		return source.ErrNotConfigured
	}
}

// run resolves the room, joins it, and serves messages until the connection
// ends. Room entry and the gift catalog are re-established on every attempt.
func (s *Source) run(ctx context.Context, rt source.Runtime) error {
	authorID, err := parseAuthorID(s.cfg.Room)
	if err != nil {
		return err
	}
	client := newAPIClient(s.cfg.Cookie, s.logger)
	defer client.Close()
	cred, err := client.authenticate(ctx, s.cfg.Method)
	if err != nil {
		return err
	}
	play, err := client.startPlay(ctx, authorID, cred)
	if err != nil {
		return err
	}
	session := &giftCatalogSession{client: client, authorID: authorID, cred: cred, play: play}
	s.setGiftCatalogSession(session)
	defer s.clearGiftCatalogSession(session)

	s.emitRoomInfo(ctx, rt, client, authorID)
	s.loadGiftCatalog(ctx, session, rt)

	parser := &parser{
		source: s.cfg.Method,
		logger: s.logger,
		gifts:  &s.gifts,
		combos: newComboTracker(),
	}
	parser.refreshCatalog = s.catalogRefresher(ctx, session, rt)

	return s.runSession(ctx, rt, cred, play, parser)
}

// catalogRefresher returns a one-shot catalog fetch for gifts that popped up
// after the initial load.
func (s *Source) catalogRefresher(ctx context.Context, session *giftCatalogSession, rt source.Runtime) func() {
	used := false
	return func() {
		if used || ctx.Err() != nil {
			return
		}
		used = true
		fetchCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		if err := s.refreshGiftCatalog(fetchCtx, session, rt); err != nil {
			s.logger.Warn("acfun gift catalog load failed", "error", err)
		}
	}
}

// emitRoomInfo publishes the public viewer count before the feed starts so the
// overlay has a number even when the first state signal is late.
func (s *Source) emitRoomInfo(ctx context.Context, rt source.Runtime, client *apiClient, authorID string) {
	infoCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	info, err := client.fetchRoomInfo(infoCtx, authorID)
	if err != nil {
		s.logger.Debug("acfun room info unavailable", "error", err)
		return
	}
	if info.onlineCount <= 0 {
		return
	}
	rt.Emit(domain.Event{
		Platform:   domain.PlatformAcFun,
		Source:     s.cfg.Method,
		OccurredAt: time.Now(),
		Metadata:   map[string]any{"like_count": info.likeCount, "title": info.title},
		Room: &domain.RoomStats{
			Online: info.onlineCount,
			Text:   strconv.Itoa(info.onlineCount),
			Metric: domain.RoomMetricWatching,
		},
	})
}
