package pipeline

import (
	"context"
	"log/slog"

	"github.com/ohmykreee/live-rechat/internal/domain"
	"github.com/ohmykreee/live-rechat/internal/i18n"
	"github.com/ohmykreee/live-rechat/internal/store"
)

type builtin struct {
	id       string
	platform string
	kind     domain.Kind
	key      string
	color    string
}

var builtinEntries = []builtin{
	{"seed_bili_message", domain.PlatformBilibili, domain.KindMessage, "chat", "#7DCBFF"},
	{"seed_ks_message", domain.PlatformKuaishou, domain.KindMessage, "chat", "#FFC857"},
	{"seed_bili_paid_sc", domain.PlatformBilibili, domain.KindPaidTop, "super_chat", "#FF8A5B"},
	{"seed_bili_int_follow", domain.PlatformBilibili, domain.KindInteraction, "follow", "#6EE7B7"},
	{"seed_bili_int_share", domain.PlatformBilibili, domain.KindInteraction, "share", "#93C5FD"},
	{"seed_bili_int_special", domain.PlatformBilibili, domain.KindInteraction, "special_follow", "#F9A8D4"},
	{"seed_bili_int_mutual", domain.PlatformBilibili, domain.KindInteraction, "mutual_follow", "#FDE68A"},
	{"seed_bili_int_like", domain.PlatformBilibili, domain.KindInteraction, "like", "#FCA5A5"},
	{"seed_bili_guard_1", domain.PlatformBilibili, domain.KindMembership, "guard:1", "#FFB020"},
	{"seed_bili_guard_2", domain.PlatformBilibili, domain.KindMembership, "guard:2", "#D97706"},
	{"seed_bili_guard_3", domain.PlatformBilibili, domain.KindMembership, "guard:3", "#7C3AED"},
	{"seed_bili_enter_guard_3", domain.PlatformBilibili, domain.KindEnter, "enter:guard:3", "#A78BFA"},
	{"seed_bili_enter_guard_2", domain.PlatformBilibili, domain.KindEnter, "enter:guard:2", "#C084FC"},
	{"seed_bili_enter_guard_1", domain.PlatformBilibili, domain.KindEnter, "enter:guard:1", "#E879F9"},
	{"seed_bili_enter_fan", domain.PlatformBilibili, domain.KindEnter, "enter:fan", "#38BDF8"},
	{"seed_bili_enter_normal", domain.PlatformBilibili, domain.KindEnter, "enter:normal", "#7DCBFF"},
	{"seed_ks_int_follow", domain.PlatformKuaishou, domain.KindInteraction, "follow", "#6EE7B7"},
	{"seed_ks_int_share", domain.PlatformKuaishou, domain.KindInteraction, "share", "#93C5FD"},
	{"seed_ks_int_like", domain.PlatformKuaishou, domain.KindInteraction, "like", "#FCA5A5"},
	{"seed_ks_member_fans", domain.PlatformKuaishou, domain.KindMembership, "fans_club", "#FBBF24"},
	{"seed_ks_enter_normal", domain.PlatformKuaishou, domain.KindEnter, "enter:normal", "#FFC857"},
	{"seed_ks_enter_fans", domain.PlatformKuaishou, domain.KindEnter, "enter:fans", "#F59E0B"},
	{"seed_ac_message", domain.PlatformAcFun, domain.KindMessage, "chat", "#FF6B35"},
	{"seed_ac_int_like", domain.PlatformAcFun, domain.KindInteraction, "like", "#FFA940"},
	{"seed_ac_int_follow", domain.PlatformAcFun, domain.KindInteraction, "follow", "#FFD666"},
	{"seed_ac_int_share", domain.PlatformAcFun, domain.KindInteraction, "share", "#FF9C6E"},
	{"seed_ac_member_fans", domain.PlatformAcFun, domain.KindMembership, "fans_club", "#F5222D"},
	{"seed_ac_enter_normal", domain.PlatformAcFun, domain.KindEnter, "enter:normal", "#FFB37A"},
	{"seed_ac_enter_fan", domain.PlatformAcFun, domain.KindEnter, "enter:fan", "#FF7A45"},
	{"seed_yt_message", domain.PlatformYouTube, domain.KindMessage, "chat", "#FF6B6B"},
	{"seed_yt_paid_sc", domain.PlatformYouTube, domain.KindPaidTop, "super_chat", "#FF8A5B"},
	{"seed_yt_gift_sticker", domain.PlatformYouTube, domain.KindGift, "super_sticker", "#FCA5A5"},
	{"seed_yt_member", domain.PlatformYouTube, domain.KindMembership, "membership", "#F87171"},
	{"seed_yt_member_milestone", domain.PlatformYouTube, domain.KindMembership, "membership:milestone", "#FB7185"},
	{"seed_yt_member_gift", domain.PlatformYouTube, domain.KindMembership, "membership:gift", "#FDA4AF"},
	{"seed_tw_message", domain.PlatformTwitch, domain.KindMessage, "chat", "#A970FF"},
	{"seed_tw_message_announcement", domain.PlatformTwitch, domain.KindMessage, "announcement", "#C4A7FF"},
	{"seed_tw_gift_bits", domain.PlatformTwitch, domain.KindGift, "bits", "#9146FF"},
	{"seed_tw_sub", domain.PlatformTwitch, domain.KindMembership, "subscription", "#A970FF"},
	{"seed_tw_sub_resub", domain.PlatformTwitch, domain.KindMembership, "subscription:resub", "#C084FC"},
	{"seed_tw_sub_gift", domain.PlatformTwitch, domain.KindMembership, "subscription:gift", "#D8B4FE"},
	{"seed_tw_sub_upgrade", domain.PlatformTwitch, domain.KindMembership, "subscription:upgrade", "#E9D5FF"},
	{"seed_tw_int_follow", domain.PlatformTwitch, domain.KindInteraction, "follow", "#6EE7B7"},
	{"seed_tw_int_raid", domain.PlatformTwitch, domain.KindInteraction, "raid", "#93C5FD"},
	{"seed_tw_int_points", domain.PlatformTwitch, domain.KindInteraction, "channel_points", "#FDE68A"},
}

// SeedBuiltins installs mappings in the language used when they are first
// created. Existing rows are never rewritten, so changing the language later
// only affects mappings added afterwards.
func SeedBuiltins(ctx context.Context, repo *store.Store, logger *slog.Logger, language string) error {
	for _, entry := range builtinEntries {
		name, template := i18n.Builtin(language, entry.platform, string(entry.kind), entry.key)
		mapping := domain.Mapping{
			ID:           entry.id,
			Platform:     entry.platform,
			Kind:         entry.kind,
			SourceKey:    entry.key,
			Name:         name,
			Color:        entry.color,
			TextTemplate: template,
			Builtin:      true,
		}
		if err := repo.SeedBuiltin(ctx, mapping); err != nil {
			logger.Warn("builtin mapping seed failed", "mapping", entry.id, "error", err)
		}
	}
	if logger != nil {
		logger.Debug("builtin mappings ready", "count", len(builtinEntries))
	}
	return nil
}
