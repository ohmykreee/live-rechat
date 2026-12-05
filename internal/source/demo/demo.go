// Package demo provides synthetic input for trying the overlay and OSC rules.
package demo

import (
	"context"
	"log/slog"
	"time"

	"github.com/ohmykreee/live-rechat/internal/domain"
	"github.com/ohmykreee/live-rechat/internal/source"
)

type Source struct {
	interval time.Duration
	logger   *slog.Logger
}

func New(interval time.Duration, logger *slog.Logger) *Source {
	if interval <= 0 {
		interval = 5 * time.Second
	}
	if logger == nil {
		logger = slog.Default()
	}
	return &Source{interval: interval, logger: logger}
}

func (s *Source) ID() string       { return "demo" }
func (s *Source) Platform() string { return domain.PlatformDemo }
func (s *Source) Method() string   { return "demo" }

func (s *Source) Run(ctx context.Context, rt source.Runtime) error {
	rt.Connected("generating one demo event every " + s.interval.String())
	rt.Warn("demo input is for preview only and does not represent real viewers")
	ticker := time.NewTicker(s.interval)
	defer ticker.Stop()
	index := 0
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
			rt.Emit(Sample(index))
			index++
		}
	}
}

type sampleUser struct {
	id   string
	name string
}

var users = []sampleUser{
	{"demo-1", "橘子汽水"},
	{"demo-2", "晚风"},
	{"demo-3", "一块小饼干"},
	{"demo-4", "月球漫游"},
	{"demo-5", "栗子同学"},
}

// Sample returns deterministic demo data for previews and manual tests.
func Sample(index int) domain.Event {
	user := users[index%len(users)]
	now := time.Now()
	base := domain.Event{
		Platform: domain.PlatformDemo, Source: "demo", OccurredAt: now,
		Metadata: map[string]any{"demo": true},
		User:     domain.User{ID: user.id, Name: user.name, Level: 12 + index%30},
	}
	switch index % 6 {
	case 0:
		base.Kind = domain.KindMessage
		base.Content = []string{"这个界面很适合放在副屏", "刚才那波操作太精彩了", "晚上好，今天播到几点？", "颜色搭配很好看"}[index/6%4]
	case 1:
		base.Kind = domain.KindGift
		base.SourceID = "gift:1001"
		base.Descriptor = "星光瓶"
		base.Item = "星光瓶"
		base.Action = "赠送礼物"
		base.Count = 1 + index%5
		base.Amount = 1
		base.Currency = "CNY"
		base.Metadata["amount"] = 1
	case 2:
		base.Kind = domain.KindInteraction
		base.SourceID = "follow"
		base.Descriptor = "关注主播"
		base.Action = "关注了主播"
		base.Count = 1
		base.User.RoleLabel = ""
	case 3:
		base.Kind = domain.KindPaidTop
		base.SourceID = "super_chat"
		base.Descriptor = "醒目留言"
		base.Item = "醒目留言"
		base.Content = "支持一下，希望今天也能看到精彩操作！"
		base.Amount = 30
		base.Currency = "CNY"
		base.Count = 1
		base.Metadata["amount"] = 30
	case 4:
		base.Kind = domain.KindMembership
		base.SourceID = "guard:3"
		base.Descriptor = "舰长开通"
		base.Role = "舰长"
		base.Action = "开通大航海"
		base.Count = 1
		base.User.RoleLabel = "舰长"
	case 5:
		base.Kind = domain.KindEnter
		base.SourceID = "enter:normal"
		base.Descriptor = "观众"
		base.Action = "进入直播间"
	}
	return base
}
