package pipeline

import (
	"context"
	"log/slog"

	"github.com/ohmykreee/live-rechat/internal/domain"
	"github.com/ohmykreee/live-rechat/internal/store"
)

type builtin struct {
	id       string
	platform string
	kind     domain.Kind
	key      string
	name     string
	color    string
	template string
}

// SeedBuiltins installs stable mappings. Gift mappings are added from the
// platform catalog when a source connects, and still fall back to creating a
// mapping on first sight.
func SeedBuiltins(ctx context.Context, repo *store.Store, logger *slog.Logger) error {
	entries := []builtin{
		{"seed_bili_message", domain.PlatformBilibili, domain.KindMessage, "chat", "哔哩哔哩 · 弹幕", "#7DCBFF", "{content}"},
		{"seed_ks_message", domain.PlatformKuaishou, domain.KindMessage, "chat", "快手 · 弹幕", "#FFC857", "{content}"},
		{"seed_bili_paid_sc", domain.PlatformBilibili, domain.KindPaidTop, "super_chat", "哔哩哔哩 · 付费置顶 · 醒目留言", "#FF8A5B", "{user} 的醒目留言（{currency} {amount}）：{content}"},
		{"seed_bili_int_follow", domain.PlatformBilibili, domain.KindInteraction, "follow", "哔哩哔哩 · 互动 · 关注主播", "#6EE7B7", "{user} 关注了主播"},
		{"seed_bili_int_share", domain.PlatformBilibili, domain.KindInteraction, "share", "哔哩哔哩 · 互动 · 分享直播间", "#93C5FD", "{user} 分享了直播间"},
		{"seed_bili_int_special", domain.PlatformBilibili, domain.KindInteraction, "special_follow", "哔哩哔哩 · 互动 · 特别关注", "#F9A8D4", "{user} 特别关注了主播"},
		{"seed_bili_int_mutual", domain.PlatformBilibili, domain.KindInteraction, "mutual_follow", "哔哩哔哩 · 互动 · 互相关注", "#FDE68A", "{user} 与主播互相关注"},
		{"seed_bili_int_like", domain.PlatformBilibili, domain.KindInteraction, "like", "哔哩哔哩 · 互动 · 点赞直播间", "#FCA5A5", "{user} 点赞了直播间"},
		{"seed_bili_guard_1", domain.PlatformBilibili, domain.KindMembership, "guard:1", "哔哩哔哩 · 身份 · 总督", "#FFB020", "{user} 开通了总督"},
		{"seed_bili_guard_2", domain.PlatformBilibili, domain.KindMembership, "guard:2", "哔哩哔哩 · 身份 · 提督", "#D97706", "{user} 开通了提督"},
		{"seed_bili_guard_3", domain.PlatformBilibili, domain.KindMembership, "guard:3", "哔哩哔哩 · 身份 · 舰长", "#7C3AED", "{user} 开通了舰长"},
		{"seed_bili_enter_guard_3", domain.PlatformBilibili, domain.KindEnter, "enter:guard:3", "哔哩哔哩 · 进场 · 舰长", "#A78BFA", "{user} 以舰长身份进入直播间"},
		{"seed_bili_enter_guard_2", domain.PlatformBilibili, domain.KindEnter, "enter:guard:2", "哔哩哔哩 · 进场 · 提督", "#C084FC", "{user} 以提督身份进入直播间"},
		{"seed_bili_enter_guard_1", domain.PlatformBilibili, domain.KindEnter, "enter:guard:1", "哔哩哔哩 · 进场 · 总督", "#E879F9", "{user} 以总督身份进入直播间"},
		{"seed_bili_enter_fan", domain.PlatformBilibili, domain.KindEnter, "enter:fan", "哔哩哔哩 · 进场 · 粉丝团", "#38BDF8", "{user} 以粉丝团身份进入直播间"},
		{"seed_bili_enter_normal", domain.PlatformBilibili, domain.KindEnter, "enter:normal", "哔哩哔哩 · 进场 · 观众", "#7DCBFF", "{user} 进入了直播间"},
		{"seed_ks_int_follow", domain.PlatformKuaishou, domain.KindInteraction, "follow", "快手 · 互动 · 关注主播", "#6EE7B7", "{user} 关注了主播"},
		{"seed_ks_int_share", domain.PlatformKuaishou, domain.KindInteraction, "share", "快手 · 互动 · 分享直播间", "#93C5FD", "{user} 分享了直播间"},
		{"seed_ks_int_like", domain.PlatformKuaishou, domain.KindInteraction, "like", "快手 · 互动 · 点赞直播间", "#FCA5A5", "{user} 点赞了直播间"},
		{"seed_ks_member_fans", domain.PlatformKuaishou, domain.KindMembership, "fans_club", "快手 · 身份 · 粉丝团", "#FBBF24", "{user} 的粉丝团身份发生了变化"},
		{"seed_ks_enter_normal", domain.PlatformKuaishou, domain.KindEnter, "enter:normal", "快手 · 进场 · 观众", "#FFC857", "{user} 进入了直播间"},
		{"seed_ks_enter_fans", domain.PlatformKuaishou, domain.KindEnter, "enter:fans", "快手 · 进场 · 粉丝团", "#F59E0B", "{user} 以粉丝团身份进入直播间"},
		{"seed_yt_message", domain.PlatformYouTube, domain.KindMessage, "chat", "YouTube · 弹幕", "#FF6B6B", "{content}"},
		{"seed_yt_paid_sc", domain.PlatformYouTube, domain.KindPaidTop, "super_chat", "YouTube · 付费置顶 · Super Chat", "#FF8A5B", "{user} 的 Super Chat（{currency} {amount}）：{content}"},
		{"seed_yt_gift_sticker", domain.PlatformYouTube, domain.KindGift, "super_sticker", "YouTube · 礼物 · Super Sticker", "#FCA5A5", "{user} 送出 {item} ×{count}"},
		{"seed_yt_member", domain.PlatformYouTube, domain.KindMembership, "membership", "YouTube · 身份 · 频道会员", "#F87171", "{user} 开通了 {role}"},
		{"seed_yt_member_milestone", domain.PlatformYouTube, domain.KindMembership, "membership:milestone", "YouTube · 身份 · 会员里程碑", "#FB7185", "{user} 的会员里程碑：{content}"},
		{"seed_yt_member_gift", domain.PlatformYouTube, domain.KindMembership, "membership:gift", "YouTube · 身份 · 赠送会员", "#FDA4AF", "{user} 赠送了 {count} 份会员"},
		{"seed_tw_message", domain.PlatformTwitch, domain.KindMessage, "chat", "Twitch · 弹幕", "#A970FF", "{content}"},
		{"seed_tw_message_announcement", domain.PlatformTwitch, domain.KindMessage, "announcement", "Twitch · 弹幕 · 公告", "#C4A7FF", "{user} 的公告：{content}"},
		{"seed_tw_gift_bits", domain.PlatformTwitch, domain.KindGift, "bits", "Twitch · 礼物 · Bits", "#9146FF", "{user} 送出 Bits ×{count}"},
		{"seed_tw_sub", domain.PlatformTwitch, domain.KindMembership, "subscription", "Twitch · 身份 · 订阅", "#A970FF", "{user} 订阅了频道"},
		{"seed_tw_sub_resub", domain.PlatformTwitch, domain.KindMembership, "subscription:resub", "Twitch · 身份 · 续订", "#C084FC", "{user} 续订了频道（{count} 个月）"},
		{"seed_tw_sub_gift", domain.PlatformTwitch, domain.KindMembership, "subscription:gift", "Twitch · 身份 · 赠送订阅", "#D8B4FE", "{user} 赠送了订阅"},
		{"seed_tw_sub_upgrade", domain.PlatformTwitch, domain.KindMembership, "subscription:upgrade", "Twitch · 身份 · 升级订阅", "#E9D5FF", "{user} 升级了订阅"},
		{"seed_tw_int_follow", domain.PlatformTwitch, domain.KindInteraction, "follow", "Twitch · 互动 · 关注主播", "#6EE7B7", "{user} 关注了主播"},
		{"seed_tw_int_raid", domain.PlatformTwitch, domain.KindInteraction, "raid", "Twitch · 互动 · 突袭", "#93C5FD", "{user} 带着观众突袭了直播间"},
		{"seed_tw_int_points", domain.PlatformTwitch, domain.KindInteraction, "channel_points", "Twitch · 互动 · 频道点数", "#FDE68A", "{user} 兑换了 {item}"},
	}
	for _, entry := range entries {
		mapping := domain.Mapping{
			ID:           entry.id,
			Platform:     entry.platform,
			Kind:         entry.kind,
			SourceKey:    entry.key,
			Name:         entry.name,
			Color:        entry.color,
			TextTemplate: entry.template,
			Builtin:      true,
		}
		if err := repo.SeedBuiltin(ctx, mapping); err != nil {
			logger.Warn("builtin mapping seed failed", "mapping", entry.id, "error", err)
		}
	}
	if logger != nil {
		logger.Debug("builtin mappings ready", "count", len(entries))
	}
	return nil
}
