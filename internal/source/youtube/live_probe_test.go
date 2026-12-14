//go:build youtube_liveprobe

package youtube

// Live-room probe for manual protocol checks. The build tag keeps it out of
// the default test run and production builds.

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"testing"
	"time"

	"github.com/ohmykreee/live-rechat/internal/domain"
)

type probeRuntime struct{}

func (probeRuntime) Emit(event domain.Event) {
	fmt.Printf("EVENT kind=%s source_id=%q user_id=%q user=%q avatar=%q content=%q\n",
		event.Kind, event.SourceID, event.User.ID, event.User.Name, event.User.Avatar, event.Content)
}
func (probeRuntime) Connected(detail string) { fmt.Println("CONNECTED:", detail) }
func (probeRuntime) Warn(detail string)      { fmt.Println("WARN:", detail) }
func (probeRuntime) CachedGiftCatalog(string) []domain.GiftItem {
	return nil
}
func (probeRuntime) NeedsGiftCatalog(string) bool { return false }
func (probeRuntime) SaveGiftCatalog(string, []domain.GiftItem) error {
	return nil
}

func TestLiveProbeWeb(t *testing.T) {
	video := os.Getenv("YT_VIDEO")
	if video == "" {
		t.Skip("set YT_VIDEO to a live video id")
	}
	duration := 45 * time.Second
	if raw := os.Getenv("YT_DURATION"); raw != "" {
		parsed, err := time.ParseDuration(raw)
		if err != nil {
			t.Fatalf("invalid YT_DURATION %q: %v", raw, err)
		}
		duration = parsed
	}
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	source := New(Config{Method: "web", Target: video, PollIntervalMS: 1000}, logger)
	ctx, cancel := context.WithTimeout(context.Background(), duration)
	defer cancel()
	err := source.Run(ctx, probeRuntime{})
	fmt.Println("RUN END:", err)
}
