//go:build acfun_liveprobe

package acfun

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/url"
	"os"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/ohmykreee/live-rechat/internal/domain"
	"github.com/ohmykreee/live-rechat/internal/source"
)

// TestLiveProbe connects to one real AcFun room and reports which event types
// arrive. It needs network access and a room that is currently live.
//
//	go test -tags acfun_liveprobe ./internal/source/acfun -run TestLiveProbe -v -timeout 45m
//
// ACFUN_ROOM selects the room; when it is empty the probe picks the busiest
// live room automatically. ACFUN_PROBE_MINUTES overrides the 30 minute limit
// and ACFUN_PROBE_METHOD selects anonymous or login.
const defaultProbeMinutes = 30

// probeRuntime records events so the probe can report coverage.
type probeRuntime struct {
	events  []domain.Event
	counts  map[string]int
	first   map[string]time.Time
	details []string
}

func newProbeRuntime() *probeRuntime {
	return &probeRuntime{counts: map[string]int{}, first: map[string]time.Time{}}
}

func (r *probeRuntime) Emit(event domain.Event) {
	if event.Room != nil {
		r.record("room:watching", event)
		return
	}
	key := string(event.Kind) + ":" + event.SourceID
	r.record(key, event)
}

func (r *probeRuntime) record(key string, event domain.Event) {
	r.events = append(r.events, event)
	r.counts[key]++
	if _, seen := r.first[key]; !seen {
		r.first[key] = time.Now()
	}
}

func (r *probeRuntime) Connected(detail string) { r.details = append(r.details, detail) }
func (r *probeRuntime) Warn(detail string)      { r.details = append(r.details, "warning: "+detail) }
func (r *probeRuntime) CachedGiftCatalog(string) []domain.GiftItem {
	return nil
}
func (r *probeRuntime) NeedsGiftCatalog(string) bool { return true }
func (r *probeRuntime) SaveGiftCatalog(string, []domain.GiftItem) error {
	return nil
}

// wishlist is the full set of event families the probe tries to observe.
var wishlist = []string{
	"message:chat",
	"gift:",
	"interaction:like",
	"interaction:follow",
	"interaction:share",
	"membership:fans_club",
	"enter:enter:normal",
	"enter:enter:fan",
	"room:watching",
}

func TestLiveProbe(t *testing.T) {
	minutes := defaultProbeMinutes
	if raw := os.Getenv("ACFUN_PROBE_MINUTES"); raw != "" {
		value, err := strconv.Atoi(raw)
		if err != nil || value <= 0 {
			t.Fatalf("ACFUN_PROBE_MINUTES must be a positive number, got %q", raw)
		}
		minutes = value
	}
	method := os.Getenv("ACFUN_PROBE_METHOD")
	if method == "" {
		method = methodAnonymous
	}
	room := strings.TrimSpace(os.Getenv("ACFUN_ROOM"))
	if room == "" {
		discovered, err := busiestRoom()
		if err != nil {
			t.Fatalf("cannot find a live room: %v", err)
		}
		room = discovered
	}
	t.Logf("probing AcFun room %s with method %s for up to %d minutes", room, method, minutes)

	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelDebug}))
	runtime := newProbeRuntime()

	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(minutes)*time.Minute)
	defer cancel()

	// The program supervisor retries a failed connection, so the probe does the
	// same; a transient failure must not end a long observation window.
	done := make(chan error, 1)
	go func() {
		for ctx.Err() == nil {
			src := New(Config{Method: method, Room: room, Cookie: os.Getenv("ACFUN_COOKIE")}, logger)
			if err := src.Run(ctx, runtime); err != nil {
				if ctx.Err() != nil {
					done <- ctx.Err()
					return
				}
				logger.Warn("acfun probe connection ended, retrying", "error", err)
				select {
				case <-ctx.Done():
					done <- ctx.Err()
					return
				case <-time.After(5 * time.Second):
				}
			}
		}
		done <- ctx.Err()
	}()

	ticker := time.NewTicker(20 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case err := <-done:
			t.Logf("connection ended: %v", err)
			report(t, runtime)
			return
		case <-ticker.C:
			if missing := missingFromWishlist(runtime); len(missing) == 0 {
				t.Logf("every event family was observed, stopping early")
				report(t, runtime)
				return
			}
		}
	}
}

// missingFromWishlist lists the families that have not arrived yet.
func missingFromWishlist(runtime *probeRuntime) []string {
	missing := []string{}
	for _, key := range wishlist {
		if key == "gift:" {
			found := false
			for existing := range runtime.counts {
				if strings.HasPrefix(existing, "gift:") && existing != "gift:" {
					found = true
					break
				}
			}
			if !found {
				missing = append(missing, "gift")
			}
			continue
		}
		if runtime.counts[key] == 0 {
			missing = append(missing, key)
		}
	}
	return missing
}

// report prints the observed event families and the ones that never arrived.
func report(t *testing.T, runtime *probeRuntime) {
	keys := make([]string, 0, len(runtime.counts))
	for key := range runtime.counts {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	t.Logf("observed %d events across %d families", len(runtime.events), len(keys))
	for _, key := range keys {
		t.Logf("  %-28s %4d  first at %s", key, runtime.counts[key], runtime.first[key].Format("15:04:05"))
	}
	if missing := missingFromWishlist(runtime); len(missing) > 0 {
		t.Logf("not observed: %s", strings.Join(missing, ", "))
	}
	for _, detail := range runtime.details {
		t.Logf("status: %s", detail)
	}
}

// busiestRoom asks the public channel list for the room with the most viewers.
func busiestRoom() (string, error) {
	client := newAPIClient("", slog.New(slog.NewTextHandler(io.Discard, nil)))
	defer client.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if err := client.ensureDeviceID(ctx); err != nil {
		return "", err
	}
	endpoint := "https://live.acfun.cn/api/channel/list?" + url.Values{"count": {"60"}, "pcursor": {"0"}}.Encode()
	var payload struct {
		ChannelListData struct {
			LiveList []struct {
				AuthorID    json.Number `json:"authorId"`
				OnlineCount int         `json:"onlineCount"`
				Title       string      `json:"title"`
			} `json:"liveList"`
		} `json:"channelListData"`
	}
	if err := client.getJSON(ctx, endpoint, liveSiteURL, client.cookieWith("_did", client.did), &payload); err != nil {
		return "", err
	}
	best := ""
	bestCount := -1
	for _, item := range payload.ChannelListData.LiveList {
		if item.AuthorID == "" || item.OnlineCount <= bestCount {
			continue
		}
		bestCount = item.OnlineCount
		best = item.AuthorID.String()
	}
	if best == "" {
		return "", fmt.Errorf("the channel list returned no live room")
	}
	return best, nil
}

var _ source.Runtime = (*probeRuntime)(nil)
