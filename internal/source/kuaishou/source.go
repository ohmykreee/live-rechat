package kuaishou

import (
	"context"
	"log/slog"

	"github.com/ohmykreee/live-rechat/internal/domain"
	"github.com/ohmykreee/live-rechat/internal/source"
)

type Config struct {
	Method     string
	Room       string
	Cookie     string
	RelayURL   string
	RelayToken string
}

type Source struct {
	cfg    Config
	logger *slog.Logger
	gifts  giftCatalog
}

func New(cfg Config, logger *slog.Logger) *Source {
	if logger == nil {
		logger = slog.Default()
	}
	return &Source{cfg: cfg, logger: logger}
}

func (s *Source) ID() string       { return "kuaishou" }
func (s *Source) Platform() string { return domain.PlatformKuaishou }
func (s *Source) Method() string   { return s.cfg.Method }

func (s *Source) Run(ctx context.Context, rt source.Runtime) error {
	switch s.cfg.Method {
	case "web":
		return s.runWeb(ctx, rt)
	case "relay":
		return s.runRelay(ctx, rt)
	default:
		return source.ErrNotConfigured
	}
}
