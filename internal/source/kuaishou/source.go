package kuaishou

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/ohmykreee/live-rechat/internal/domain"
	"github.com/ohmykreee/live-rechat/internal/source"
)

type Config struct {
	Method     string
	Executable string
	Inject     bool
	Room       string
	Cookie     string
	RelayURL   string
	RelayToken string
}

type Source struct {
	cfg                   Config
	logger                *slog.Logger
	gifts                 giftCatalog
	catalogMu             sync.Mutex
	companionSeen         map[string]bool
	companionGiftTotals   map[string]companionComboState
	companionGiftPairs    map[string][]companionGiftPair
	companionInjectCombos map[string]companionComboState
	companionInjectSeen   map[[32]byte]time.Time
	companionCatalogDone  bool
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
	case "companion":
		if s.cfg.Inject {
			return s.runCompanionInjection(ctx, rt)
		}
		return s.runCompanion(ctx, rt)
	default:
		return source.ErrNotConfigured
	}
}
