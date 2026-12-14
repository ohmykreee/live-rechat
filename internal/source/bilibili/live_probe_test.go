//go:build bilibili_liveprobe

package bilibili

// Live-room probe for manual protocol checks. The build tag keeps it out of the
// default `go test ./...` run and `_test.go` files never enter a production
// build. See docs/dev/build-test.md for the environment variables.

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/BurntSushi/toml"
	"github.com/gorilla/websocket"

	"github.com/ohmykreee/live-rechat/internal/domain"
)

// probeSettings holds the room and credential the probe connects with. Both
// come from the environment or from a real config file, never from the test.
type probeSettings struct {
	Room   string
	Cookie string
}

func probeEnvironment(t *testing.T) (probeSettings, time.Duration) {
	t.Helper()
	settings := probeSettings{Room: os.Getenv("BILI_ROOM"), Cookie: os.Getenv("BILI_COOKIE")}
	if path := os.Getenv("BILI_CONFIG"); path != "" {
		var decoded struct {
			Sources struct {
				Bilibili struct {
					RoomID string `toml:"room_id"`
					Cookie string `toml:"cookie"`
				} `toml:"bilibili"`
			} `toml:"sources"`
		}
		if _, err := toml.DecodeFile(path, &decoded); err != nil {
			t.Fatalf("cannot read %s: %v", path, err)
		}
		if settings.Room == "" {
			settings.Room = decoded.Sources.Bilibili.RoomID
		}
		if settings.Cookie == "" {
			settings.Cookie = decoded.Sources.Bilibili.Cookie
		}
	}
	if strings.TrimSpace(settings.Room) == "" || strings.TrimSpace(settings.Cookie) == "" {
		t.Skip("set BILI_CONFIG or BILI_ROOM and BILI_COOKIE to run the live probe")
	}
	duration := 90 * time.Second
	if raw := os.Getenv("BILI_DURATION"); raw != "" {
		parsed, err := time.ParseDuration(raw)
		if err != nil {
			t.Fatalf("invalid BILI_DURATION %q: %v", raw, err)
		}
		duration = parsed
	}
	return settings, duration
}

// probeRuntime prints the events the input layer produces, so a probe run shows
// whether a command reached the parser and what it became.
type probeRuntime struct{}

func (probeRuntime) Emit(event domain.Event) {
	fmt.Printf("EVENT kind=%s source_id=%q item=%q amount=%v count=%d user_id=%q user=%q avatar=%q content=%q\n",
		event.Kind, event.SourceID, event.Item, event.Amount, event.Count, event.User.ID, event.User.Name, event.User.Avatar, event.Content)
}

func (probeRuntime) Connected(detail string) { fmt.Println("CONNECTED:", detail) }
func (probeRuntime) Warn(detail string)      { fmt.Println("WARN:", detail) }
func (probeRuntime) CachedGiftCatalog(platform string) []domain.GiftItem {
	return nil
}
func (probeRuntime) NeedsGiftCatalog(platform string) bool { return false }
func (probeRuntime) SaveGiftCatalog(platform string, items []domain.GiftItem) error {
	return nil
}

// TestLiveProbeEvents runs the production input layer against a real room and
// prints every domain.Event it emits.
func TestLiveProbeEvents(t *testing.T) {
	settings, duration := probeEnvironment(t)
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	source := New(Config{Method: "web", RoomID: settings.Room, Cookie: settings.Cookie}, logger)
	ctx, cancel := context.WithTimeout(context.Background(), duration)
	defer cancel()
	started := time.Now()
	err := source.Run(ctx, probeRuntime{})
	fmt.Printf("RUN END after %s: %v\n", time.Since(started).Round(time.Second), err)
}

var probeCommandPattern = regexp.MustCompile(`"cmd":"([^"]+)"`)

// TestLiveProbeRaw writes every command frame of a real room to NDJSON:
// {"cmd":"SEND_GIFT_V2","body":"<base64 of the raw body>"}. The body is either
// JSON or a protobuf payload, so it can be decoded offline without guessing.
func TestLiveProbeRaw(t *testing.T) {
	settings, duration := probeEnvironment(t)
	outPath := os.Getenv("BILI_OUT")
	if outPath == "" {
		outPath = ".tmp-bili-raw.ndjson"
	}
	file, err := os.Create(outPath)
	if err != nil {
		t.Fatalf("cannot create %s: %v", outPath, err)
	}
	defer file.Close()
	encoder := json.NewEncoder(file)

	ctx, cancel := context.WithTimeout(context.Background(), duration)
	defer cancel()
	conn, roomID := probeDial(t, ctx, settings)
	defer conn.Close()
	fmt.Printf("CAPTURE room=%d output=%s duration=%s\n", roomID, outPath, duration)

	counts := map[string]int{}
	total := 0
	for {
		_, payload, err := conn.ReadMessage()
		if err != nil {
			if ctx.Err() != nil {
				fmt.Println("CAPTURE END", total, "packets")
				probeReport(counts)
				return
			}
			t.Fatalf("websocket closed: %v", err)
		}
		packets, err := decodeFrame(payload)
		if err != nil {
			t.Logf("frame decode failed: %v", err)
			continue
		}
		for _, packet := range packets {
			if packet.op != opCommand {
				continue
			}
			cmd := ""
			if match := probeCommandPattern.FindSubmatch(packet.body); len(match) == 2 {
				cmd = string(match[1])
			}
			if err := encoder.Encode(map[string]string{
				"cmd":  cmd,
				"body": base64.StdEncoding.EncodeToString(packet.body),
			}); err != nil {
				t.Fatalf("cannot write capture: %v", err)
			}
			counts[cmd]++
			total++
		}
	}
}

func probeReport(counts map[string]int) {
	fmt.Println("--- commands seen ---")
	for cmd, count := range counts {
		fmt.Printf("%6d %s\n", count, cmd)
	}
}

// probeDial opens one authenticated danmaku connection using the same helpers
// as the web source, so the probe observes the same frames the program does.
func probeDial(t *testing.T, ctx context.Context, settings probeSettings) (*websocket.Conn, int64) {
	t.Helper()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	source := New(Config{Method: "web", RoomID: settings.Room, Cookie: settings.Cookie}, logger)
	client := &http.Client{Timeout: 15 * time.Second}
	headers := source.httpHeaders()
	roomID, err := source.resolveRoom(ctx, client, headers)
	if err != nil {
		t.Fatalf("resolve room: %v", err)
	}
	info, err := fetchDanmuInfo(ctx, client, roomID, headers)
	if err != nil {
		t.Fatalf("danmu info: %v", err)
	}
	host := pickDanmuHost(info.Data.HostList)
	if host.Host == "" {
		t.Fatal("the room returned no danmaku server")
	}
	port := host.WssPort
	if port == 0 {
		port = 443
	}
	dialer := websocket.Dialer{HandshakeTimeout: 15 * time.Second, Proxy: http.ProxyFromEnvironment}
	header := http.Header{}
	header.Set("User-Agent", source.userAgent())
	header.Set("Origin", "https://live.bilibili.com")
	header.Set("Referer", fmt.Sprintf("https://live.bilibili.com/%d", roomID))
	header.Set("Cookie", settings.Cookie)
	conn, _, err := dialer.DialContext(ctx, fmt.Sprintf("wss://%s:%d/sub", host.Host, port), header)
	if err != nil {
		t.Fatalf("danmaku dial: %v", err)
	}
	join := authPayload(settings.Cookie, roomID, info.Data.Token, cookieValue(settings.Cookie, "buvid3"))
	_ = conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
	if err := conn.WriteMessage(websocket.BinaryMessage, encodePacket(1, opAuth, join)); err != nil {
		conn.Close()
		t.Fatalf("danmaku auth: %v", err)
	}
	go func() {
		ticker := time.NewTicker(25 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				_ = conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
				if err := conn.WriteMessage(websocket.BinaryMessage, encodePacket(1, opHeartbeat, []byte("[object Object]"))); err != nil {
					return
				}
			}
		}
	}()
	return conn, roomID
}
