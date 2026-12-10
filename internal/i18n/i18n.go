// Package i18n holds every backend string that follows the app language:
// the startup banner, --help text, and the names and templates of mappings
// created from that point on. Logs, errors, and API responses stay English.
package i18n

import "strings"

// Supported language tags. They are stored in app.language and sent to the
// console, which uses the same tags.
const (
	LangSimplifiedChinese  = "zh-Hans"
	LangTraditionalChinese = "zh-Hant"
	LangJapanese           = "ja"
	LangEnglish            = "en"
)

// Languages lists the supported tags in display order.
var Languages = []string{LangSimplifiedChinese, LangTraditionalChinese, LangJapanese, LangEnglish}

// Parse maps a TOML value or a system locale to a supported language tag. It
// returns false for empty or unsupported input so validation can tell a typo
// apart from an unset language.
func Parse(raw string) (string, bool) {
	tag := strings.ToLower(strings.ReplaceAll(strings.TrimSpace(raw), "_", "-"))
	if cut := strings.IndexAny(tag, ".@"); cut >= 0 {
		tag = tag[:cut]
	}
	switch {
	case tag == "":
		return "", false
	case tag == "zh", tag == "zh-hans",
		strings.HasPrefix(tag, "zh-cn"), strings.HasPrefix(tag, "zh-sg"), strings.HasPrefix(tag, "zh-my"):
		return LangSimplifiedChinese, true
	case tag == "zh-hant",
		strings.HasPrefix(tag, "zh-tw"), strings.HasPrefix(tag, "zh-hk"), strings.HasPrefix(tag, "zh-mo"):
		return LangTraditionalChinese, true
	case tag == "ja", tag == "jp", strings.HasPrefix(tag, "ja-"):
		return LangJapanese, true
	case tag == "en", strings.HasPrefix(tag, "en-"):
		return LangEnglish, true
	}
	return "", false
}

// Supported reports whether tag is one of the stored language tags.
func Supported(tag string) bool {
	for _, language := range Languages {
		if tag == language {
			return true
		}
	}
	return false
}

// DetectLanguage returns the language of the current system, falling back to
// English. It is used when app.language is empty.
func DetectLanguage() string {
	return systemLanguage()
}

// Text returns the message for key in tag. Unknown languages fall back to
// English, matching the system-locale mapping.
func Text(tag, key string) string {
	dictionary, ok := messages[tag]
	if !ok {
		dictionary = messages[LangEnglish]
	}
	if text, ok := dictionary[key]; ok {
		return text
	}
	return key
}

// PlatformLabel is the display name generated for a platform. Unknown platforms
// keep their raw id.
func PlatformLabel(tag, platform string) string {
	key := "platform." + platform
	if text := Text(tag, key); text != key {
		return text
	}
	return platform
}

// KindLabel is the short display name generated for a message kind. Unknown
// kinds keep their raw id.
func KindLabel(tag, kind string) string {
	key := "kind." + kind
	if text := Text(tag, key); text != key {
		return text
	}
	return kind
}

// UnknownDescriptor names a generated mapping whose platform did not provide a
// descriptor.
func UnknownDescriptor(tag, kind string) string {
	return format(Text(tag, "mapping.unknownKind"), map[string]string{"kind": KindLabel(tag, kind)})
}

// MappingTemplate builds the default template for a newly created mapping.
// Platform-provided subject, action, and role values are inserted verbatim.
func MappingTemplate(tag, kind, descriptor, item, action, role string) string {
	subject := strings.TrimSpace(descriptor)
	if subject == "" {
		subject = item
	}
	switch kind {
	case "paid_top":
		return Text(tag, "template.paidTop")
	case "gift":
		if strings.TrimSpace(subject) != "" {
			return format(Text(tag, "template.gift"), map[string]string{"subject": subject})
		}
		return Text(tag, "template.giftFallback")
	case "interaction":
		if strings.TrimSpace(action) != "" {
			return format(Text(tag, "template.interaction"), map[string]string{"action": action})
		}
		return Text(tag, "template.interactionFallback")
	case "membership":
		if strings.TrimSpace(role) != "" {
			return format(Text(tag, "template.membership"), map[string]string{"role": role})
		}
		return Text(tag, "template.membershipFallback")
	case "enter":
		if strings.TrimSpace(role) != "" {
			return format(Text(tag, "template.enter"), map[string]string{"role": role})
		}
		return Text(tag, "template.enterFallback")
	default:
		if strings.TrimSpace(subject) != "" {
			return format(Text(tag, "template.default"), map[string]string{"subject": subject})
		}
		return Text(tag, "template.defaultFallback")
	}
}

// Builtin returns the stored name and template of a seeded mapping. Keys follow
// the frontend platform, kind, and source ids, for example
// builtin.bilibili.interaction.follow.name.
func Builtin(tag, platform, kind, sourceKey string) (name, template string) {
	base := "builtin." + platform + "." + kind + "." + strings.ReplaceAll(sourceKey, ":", ".")
	return Text(tag, base+".name"), Text(tag, base+".template")
}

func format(text string, values map[string]string) string {
	for name, value := range values {
		text = strings.ReplaceAll(text, "{"+name+"}", value)
	}
	return text
}

type textSet map[string]string

var messages = map[string]textSet{
	LangSimplifiedChinese: {
		"banner.tagline":               "live-rechat · 直播消息汇流",
		"banner.console":               "控制台",
		"banner.configFile":            "配置文件",
		"banner.database":              "数据库",
		"banner.log":                   "日志",
		"banner.logConsoleOnly":        "仅控制台",
		"banner.note":                  "提示",
		"banner.exposedWarning":        "当前监听地址可被其他设备访问，请确认网络环境安全。",
		"banner.exitHint":              "按 Ctrl+C 退出",
		"help.title":                   "live-rechat — 聚合直播弹幕、礼物与在场状态",
		"help.usage":                   "用法：live-rechat [选项]",
		"help.versionCommand":          "      live-rechat version",
		"help.options":                 "选项：",
		"help.environment":             "环境变量：",
		"help.examples":                "示例：",
		"list.separator":               "、",
		"flag.config":                  "配置文件路径",
		"flag.dataDir":                 "数据目录",
		"flag.db":                      "数据库文件路径",
		"flag.host":                    "网页监听地址",
		"flag.port":                    "网页监听端口",
		"flag.https":                   "启用 HTTPS",
		"flag.tlsCert":                 "HTTPS 证书文件路径（PEM）",
		"flag.tlsKey":                  "HTTPS 私钥文件路径（PEM）",
		"flag.logLevel":                "日志级别：debug、info、warn、error",
		"flag.debug":                   "输出调试日志（等同 --loglevel debug）",
		"flag.open":                    "启动后打开控制台",
		"flag.log":                     "日志输出：stdout 或文件夹路径",
		"flag.logMaxMB":                "日志总大小上限（MB）",
		"flag.browser":                 "浏览器可执行文件路径",
		"flag.persistQueue":            "把消息队列持久化到数据库所在目录（崩溃或重启后恢复）",
		"platform.bilibili":            "哔哩哔哩",
		"platform.kuaishou":            "快手",
		"platform.acfun":               "AcFun",
		"platform.youtube":             "YouTube",
		"platform.twitch":              "Twitch",
		"platform.demo":                "调试数据",
		"kind.message":                 "弹幕",
		"kind.paid_top":                "付费置顶",
		"kind.gift":                    "礼物",
		"kind.interaction":             "互动",
		"kind.membership":              "身份",
		"kind.enter":                   "进场",
		"mapping.unknownKind":          "未知{kind}",
		"template.paidTop":             "{user} 的醒目留言（{currency} {amount}）：{content}",
		"template.gift":                "{user} 送出 {subject} ×{count}",
		"template.giftFallback":        "{user} 送出了礼物 ×{count}",
		"template.interaction":         "{user} {action}",
		"template.interactionFallback": "{user} 与主播互动",
		"template.membership":          "{user} 开通了 {role}",
		"template.membershipFallback":  "{user} 的粉丝身份发生了变化",
		"template.enter":               "{user} 以 {role} 身份进入直播间",
		"template.enterFallback":       "{user} 进入了直播间",
		"template.default":             "{user} {subject}",
		"template.defaultFallback":     "{user}：{content}",

		"builtin.bilibili.message.chat.name":                       "哔哩哔哩 · 弹幕",
		"builtin.bilibili.message.chat.template":                   "{content}",
		"builtin.kuaishou.message.chat.name":                       "快手 · 弹幕",
		"builtin.kuaishou.message.chat.template":                   "{content}",
		"builtin.bilibili.paid_top.super_chat.name":                "哔哩哔哩 · 付费置顶 · 醒目留言",
		"builtin.bilibili.paid_top.super_chat.template":            "{user} 的醒目留言（{currency} {amount}）：{content}",
		"builtin.bilibili.interaction.follow.name":                 "哔哩哔哩 · 互动 · 关注主播",
		"builtin.bilibili.interaction.follow.template":             "{user} 关注了主播",
		"builtin.bilibili.interaction.share.name":                  "哔哩哔哩 · 互动 · 分享直播间",
		"builtin.bilibili.interaction.share.template":              "{user} 分享了直播间",
		"builtin.bilibili.interaction.special_follow.name":         "哔哩哔哩 · 互动 · 特别关注",
		"builtin.bilibili.interaction.special_follow.template":     "{user} 特别关注了主播",
		"builtin.bilibili.interaction.mutual_follow.name":          "哔哩哔哩 · 互动 · 互相关注",
		"builtin.bilibili.interaction.mutual_follow.template":      "{user} 与主播互相关注",
		"builtin.bilibili.interaction.like.name":                   "哔哩哔哩 · 互动 · 点赞直播间",
		"builtin.bilibili.interaction.like.template":               "{user} 点赞了直播间",
		"builtin.bilibili.membership.guard.1.name":                 "哔哩哔哩 · 身份 · 总督",
		"builtin.bilibili.membership.guard.1.template":             "{user} 开通了总督",
		"builtin.bilibili.membership.guard.2.name":                 "哔哩哔哩 · 身份 · 提督",
		"builtin.bilibili.membership.guard.2.template":             "{user} 开通了提督",
		"builtin.bilibili.membership.guard.3.name":                 "哔哩哔哩 · 身份 · 舰长",
		"builtin.bilibili.membership.guard.3.template":             "{user} 开通了舰长",
		"builtin.bilibili.enter.enter.guard.3.name":                "哔哩哔哩 · 进场 · 舰长",
		"builtin.bilibili.enter.enter.guard.3.template":            "{user} 以舰长身份进入直播间",
		"builtin.bilibili.enter.enter.guard.2.name":                "哔哩哔哩 · 进场 · 提督",
		"builtin.bilibili.enter.enter.guard.2.template":            "{user} 以提督身份进入直播间",
		"builtin.bilibili.enter.enter.guard.1.name":                "哔哩哔哩 · 进场 · 总督",
		"builtin.bilibili.enter.enter.guard.1.template":            "{user} 以总督身份进入直播间",
		"builtin.bilibili.enter.enter.fan.name":                    "哔哩哔哩 · 进场 · 粉丝团",
		"builtin.bilibili.enter.enter.fan.template":                "{user} 以粉丝团身份进入直播间",
		"builtin.bilibili.enter.enter.normal.name":                 "哔哩哔哩 · 进场 · 观众",
		"builtin.bilibili.enter.enter.normal.template":             "{user} 进入了直播间",
		"builtin.kuaishou.interaction.follow.name":                 "快手 · 互动 · 关注主播",
		"builtin.kuaishou.interaction.follow.template":             "{user} 关注了主播",
		"builtin.kuaishou.interaction.share.name":                  "快手 · 互动 · 分享直播间",
		"builtin.kuaishou.interaction.share.template":              "{user} 分享了直播间",
		"builtin.kuaishou.interaction.like.name":                   "快手 · 互动 · 点赞直播间",
		"builtin.kuaishou.interaction.like.template":               "{user} 点赞了直播间",
		"builtin.kuaishou.membership.fans_club.name":               "快手 · 身份 · 粉丝团",
		"builtin.kuaishou.membership.fans_club.template":           "{user} 的粉丝团身份发生了变化",
		"builtin.kuaishou.enter.enter.normal.name":                 "快手 · 进场 · 观众",
		"builtin.kuaishou.enter.enter.normal.template":             "{user} 进入了直播间",
		"builtin.kuaishou.enter.enter.fans.name":                   "快手 · 进场 · 粉丝团",
		"builtin.kuaishou.enter.enter.fans.template":               "{user} 以粉丝团身份进入直播间",
		"builtin.acfun.message.chat.name":                          "AcFun · 弹幕",
		"builtin.acfun.message.chat.template":                      "{content}",
		"builtin.acfun.interaction.like.name":                      "AcFun · 互动 · 点赞直播间",
		"builtin.acfun.interaction.like.template":                  "{user} 点赞了直播间",
		"builtin.acfun.interaction.follow.name":                    "AcFun · 互动 · 关注主播",
		"builtin.acfun.interaction.follow.template":                "{user} 关注了主播",
		"builtin.acfun.interaction.share.name":                     "AcFun · 互动 · 分享直播间",
		"builtin.acfun.interaction.share.template":                 "{user} 分享了直播间",
		"builtin.acfun.membership.fans_club.name":                  "AcFun · 身份 · 粉丝团",
		"builtin.acfun.membership.fans_club.template":              "{user} 加入了粉丝团",
		"builtin.acfun.enter.enter.normal.name":                    "AcFun · 进场 · 观众",
		"builtin.acfun.enter.enter.normal.template":                "{user} 进入了直播间",
		"builtin.acfun.enter.enter.fan.name":                       "AcFun · 进场 · 粉丝团",
		"builtin.acfun.enter.enter.fan.template":                   "{user} 以粉丝团身份进入直播间",
		"builtin.youtube.message.chat.name":                        "YouTube · 弹幕",
		"builtin.youtube.message.chat.template":                    "{content}",
		"builtin.youtube.paid_top.super_chat.name":                 "YouTube · 付费置顶 · Super Chat",
		"builtin.youtube.paid_top.super_chat.template":             "{user} 的 Super Chat（{currency} {amount}）：{content}",
		"builtin.youtube.gift.super_sticker.name":                  "YouTube · 礼物 · Super Sticker",
		"builtin.youtube.gift.super_sticker.template":              "{user} 送出 {item} ×{count}",
		"builtin.youtube.membership.membership.name":               "YouTube · 身份 · 频道会员",
		"builtin.youtube.membership.membership.template":           "{user} 开通了 {role}",
		"builtin.youtube.membership.membership.milestone.name":     "YouTube · 身份 · 会员里程碑",
		"builtin.youtube.membership.membership.milestone.template": "{user} 的会员里程碑：{content}",
		"builtin.youtube.membership.membership.gift.name":          "YouTube · 身份 · 赠送会员",
		"builtin.youtube.membership.membership.gift.template":      "{user} 赠送了 {count} 份会员",
		"builtin.twitch.message.chat.name":                         "Twitch · 弹幕",
		"builtin.twitch.message.chat.template":                     "{content}",
		"builtin.twitch.message.announcement.name":                 "Twitch · 弹幕 · 公告",
		"builtin.twitch.message.announcement.template":             "{user} 的公告：{content}",
		"builtin.twitch.gift.bits.name":                            "Twitch · 礼物 · Bits",
		"builtin.twitch.gift.bits.template":                        "{user} 送出 Bits ×{count}",
		"builtin.twitch.membership.subscription.name":              "Twitch · 身份 · 订阅",
		"builtin.twitch.membership.subscription.template":          "{user} 订阅了频道",
		"builtin.twitch.membership.subscription.resub.name":        "Twitch · 身份 · 续订",
		"builtin.twitch.membership.subscription.resub.template":    "{user} 续订了频道（{count} 个月）",
		"builtin.twitch.membership.subscription.gift.name":         "Twitch · 身份 · 赠送订阅",
		"builtin.twitch.membership.subscription.gift.template":     "{user} 赠送了订阅",
		"builtin.twitch.membership.subscription.upgrade.name":      "Twitch · 身份 · 升级订阅",
		"builtin.twitch.membership.subscription.upgrade.template":  "{user} 升级了订阅",
		"builtin.twitch.interaction.follow.name":                   "Twitch · 互动 · 关注主播",
		"builtin.twitch.interaction.follow.template":               "{user} 关注了主播",
		"builtin.twitch.interaction.raid.name":                     "Twitch · 互动 · 突袭",
		"builtin.twitch.interaction.raid.template":                 "{user} 带着观众突袭了直播间",
		"builtin.twitch.interaction.channel_points.name":           "Twitch · 互动 · 频道点数",
		"builtin.twitch.interaction.channel_points.template":       "{user} 兑换了 {item}",
	},

	LangTraditionalChinese: {
		"banner.tagline":               "live-rechat · 直播訊息匯流",
		"banner.console":               "主控台",
		"banner.configFile":            "設定檔",
		"banner.database":              "資料庫",
		"banner.log":                   "日誌",
		"banner.logConsoleOnly":        "僅主控台",
		"banner.note":                  "提示",
		"banner.exposedWarning":        "目前監聽位址可被其他裝置存取，請確認網路環境安全。",
		"banner.exitHint":              "按 Ctrl+C 結束",
		"help.title":                   "live-rechat — 彙整直播彈幕、禮物與在場狀態",
		"help.usage":                   "用法：live-rechat [選項]",
		"help.versionCommand":          "      live-rechat version",
		"help.options":                 "選項：",
		"help.environment":             "環境變數：",
		"help.examples":                "範例：",
		"list.separator":               "、",
		"flag.config":                  "設定檔路徑",
		"flag.dataDir":                 "資料目錄",
		"flag.db":                      "資料庫檔案路徑",
		"flag.host":                    "網頁監聽位址",
		"flag.port":                    "網頁監聽埠",
		"flag.https":                   "啟用 HTTPS",
		"flag.tlsCert":                 "HTTPS 憑證檔案路徑（PEM）",
		"flag.tlsKey":                  "HTTPS 私密金鑰檔案路徑（PEM）",
		"flag.logLevel":                "日誌等級：debug、info、warn、error",
		"flag.debug":                   "輸出偵錯日誌（等同 --loglevel debug）",
		"flag.open":                    "啟動後開啟主控台",
		"flag.log":                     "日誌輸出：stdout 或資料夾路徑",
		"flag.logMaxMB":                "日誌總大小上限（MB）",
		"flag.browser":                 "瀏覽器執行檔路徑",
		"flag.persistQueue":            "將訊息佇列持久化到資料庫所在目錄（崩潰或重啟後恢復）",
		"platform.bilibili":            "嗶哩嗶哩",
		"platform.kuaishou":            "快手",
		"platform.acfun":               "AcFun",
		"platform.youtube":             "YouTube",
		"platform.twitch":              "Twitch",
		"platform.demo":                "偵錯資料",
		"kind.message":                 "彈幕",
		"kind.paid_top":                "付費置頂",
		"kind.gift":                    "禮物",
		"kind.interaction":             "互動",
		"kind.membership":              "身分",
		"kind.enter":                   "進場",
		"mapping.unknownKind":          "未知{kind}",
		"template.paidTop":             "{user} 的醒目留言（{currency} {amount}）：{content}",
		"template.gift":                "{user} 送出 {subject} ×{count}",
		"template.giftFallback":        "{user} 送出了禮物 ×{count}",
		"template.interaction":         "{user} {action}",
		"template.interactionFallback": "{user} 與主播互動",
		"template.membership":          "{user} 開通了 {role}",
		"template.membershipFallback":  "{user} 的粉絲身分發生了變化",
		"template.enter":               "{user} 以 {role} 身分進入直播間",
		"template.enterFallback":       "{user} 進入了直播間",
		"template.default":             "{user} {subject}",
		"template.defaultFallback":     "{user}：{content}",

		"builtin.bilibili.message.chat.name":                       "嗶哩嗶哩 · 彈幕",
		"builtin.bilibili.message.chat.template":                   "{content}",
		"builtin.kuaishou.message.chat.name":                       "快手 · 彈幕",
		"builtin.kuaishou.message.chat.template":                   "{content}",
		"builtin.bilibili.paid_top.super_chat.name":                "嗶哩嗶哩 · 付費置頂 · 醒目留言",
		"builtin.bilibili.paid_top.super_chat.template":            "{user} 的醒目留言（{currency} {amount}）：{content}",
		"builtin.bilibili.interaction.follow.name":                 "嗶哩嗶哩 · 互動 · 關注主播",
		"builtin.bilibili.interaction.follow.template":             "{user} 關注了主播",
		"builtin.bilibili.interaction.share.name":                  "嗶哩嗶哩 · 互動 · 分享直播間",
		"builtin.bilibili.interaction.share.template":              "{user} 分享了直播間",
		"builtin.bilibili.interaction.special_follow.name":         "嗶哩嗶哩 · 互動 · 特別關注",
		"builtin.bilibili.interaction.special_follow.template":     "{user} 特別關注了主播",
		"builtin.bilibili.interaction.mutual_follow.name":          "嗶哩嗶哩 · 互動 · 互相關注",
		"builtin.bilibili.interaction.mutual_follow.template":      "{user} 與主播互相關注",
		"builtin.bilibili.interaction.like.name":                   "嗶哩嗶哩 · 互動 · 點讚直播間",
		"builtin.bilibili.interaction.like.template":               "{user} 點讚了直播間",
		"builtin.bilibili.membership.guard.1.name":                 "嗶哩嗶哩 · 身分 · 總督",
		"builtin.bilibili.membership.guard.1.template":             "{user} 開通了總督",
		"builtin.bilibili.membership.guard.2.name":                 "嗶哩嗶哩 · 身分 · 提督",
		"builtin.bilibili.membership.guard.2.template":             "{user} 開通了提督",
		"builtin.bilibili.membership.guard.3.name":                 "嗶哩嗶哩 · 身分 · 艦長",
		"builtin.bilibili.membership.guard.3.template":             "{user} 開通了艦長",
		"builtin.bilibili.enter.enter.guard.3.name":                "嗶哩嗶哩 · 進場 · 艦長",
		"builtin.bilibili.enter.enter.guard.3.template":            "{user} 以艦長身分進入直播間",
		"builtin.bilibili.enter.enter.guard.2.name":                "嗶哩嗶哩 · 進場 · 提督",
		"builtin.bilibili.enter.enter.guard.2.template":            "{user} 以提督身分進入直播間",
		"builtin.bilibili.enter.enter.guard.1.name":                "嗶哩嗶哩 · 進場 · 總督",
		"builtin.bilibili.enter.enter.guard.1.template":            "{user} 以總督身分進入直播間",
		"builtin.bilibili.enter.enter.fan.name":                    "嗶哩嗶哩 · 進場 · 粉絲團",
		"builtin.bilibili.enter.enter.fan.template":                "{user} 以粉絲團身分進入直播間",
		"builtin.bilibili.enter.enter.normal.name":                 "嗶哩嗶哩 · 進場 · 觀眾",
		"builtin.bilibili.enter.enter.normal.template":             "{user} 進入了直播間",
		"builtin.kuaishou.interaction.follow.name":                 "快手 · 互動 · 關注主播",
		"builtin.kuaishou.interaction.follow.template":             "{user} 關注了主播",
		"builtin.kuaishou.interaction.share.name":                  "快手 · 互動 · 分享直播間",
		"builtin.kuaishou.interaction.share.template":              "{user} 分享了直播間",
		"builtin.kuaishou.interaction.like.name":                   "快手 · 互動 · 點讚直播間",
		"builtin.kuaishou.interaction.like.template":               "{user} 點讚了直播間",
		"builtin.kuaishou.membership.fans_club.name":               "快手 · 身分 · 粉絲團",
		"builtin.kuaishou.membership.fans_club.template":           "{user} 的粉絲團身分發生了變化",
		"builtin.kuaishou.enter.enter.normal.name":                 "快手 · 進場 · 觀眾",
		"builtin.kuaishou.enter.enter.normal.template":             "{user} 進入了直播間",
		"builtin.kuaishou.enter.enter.fans.name":                   "快手 · 進場 · 粉絲團",
		"builtin.kuaishou.enter.enter.fans.template":               "{user} 以粉絲團身分進入直播間",
		"builtin.acfun.message.chat.name":                          "AcFun · 彈幕",
		"builtin.acfun.message.chat.template":                      "{content}",
		"builtin.acfun.interaction.like.name":                      "AcFun · 互動 · 點讚直播間",
		"builtin.acfun.interaction.like.template":                  "{user} 點讚了直播間",
		"builtin.acfun.interaction.follow.name":                    "AcFun · 互動 · 關注主播",
		"builtin.acfun.interaction.follow.template":                "{user} 關注了主播",
		"builtin.acfun.interaction.share.name":                     "AcFun · 互動 · 分享直播間",
		"builtin.acfun.interaction.share.template":                 "{user} 分享了直播間",
		"builtin.acfun.membership.fans_club.name":                  "AcFun · 身分 · 粉絲團",
		"builtin.acfun.membership.fans_club.template":              "{user} 加入了粉絲團",
		"builtin.acfun.enter.enter.normal.name":                    "AcFun · 進場 · 觀眾",
		"builtin.acfun.enter.enter.normal.template":                "{user} 進入了直播間",
		"builtin.acfun.enter.enter.fan.name":                       "AcFun · 進場 · 粉絲團",
		"builtin.acfun.enter.enter.fan.template":                   "{user} 以粉絲團身分進入直播間",
		"builtin.youtube.message.chat.name":                        "YouTube · 彈幕",
		"builtin.youtube.message.chat.template":                    "{content}",
		"builtin.youtube.paid_top.super_chat.name":                 "YouTube · 付費置頂 · Super Chat",
		"builtin.youtube.paid_top.super_chat.template":             "{user} 的 Super Chat（{currency} {amount}）：{content}",
		"builtin.youtube.gift.super_sticker.name":                  "YouTube · 禮物 · Super Sticker",
		"builtin.youtube.gift.super_sticker.template":              "{user} 送出 {item} ×{count}",
		"builtin.youtube.membership.membership.name":               "YouTube · 身分 · 頻道會員",
		"builtin.youtube.membership.membership.template":           "{user} 開通了 {role}",
		"builtin.youtube.membership.membership.milestone.name":     "YouTube · 身分 · 會員里程碑",
		"builtin.youtube.membership.membership.milestone.template": "{user} 的會員里程碑：{content}",
		"builtin.youtube.membership.membership.gift.name":          "YouTube · 身分 · 贈送會員",
		"builtin.youtube.membership.membership.gift.template":      "{user} 贈送了 {count} 份會員",
		"builtin.twitch.message.chat.name":                         "Twitch · 彈幕",
		"builtin.twitch.message.chat.template":                     "{content}",
		"builtin.twitch.message.announcement.name":                 "Twitch · 彈幕 · 公告",
		"builtin.twitch.message.announcement.template":             "{user} 的公告：{content}",
		"builtin.twitch.gift.bits.name":                            "Twitch · 禮物 · Bits",
		"builtin.twitch.gift.bits.template":                        "{user} 送出 Bits ×{count}",
		"builtin.twitch.membership.subscription.name":              "Twitch · 身分 · 訂閱",
		"builtin.twitch.membership.subscription.template":          "{user} 訂閱了頻道",
		"builtin.twitch.membership.subscription.resub.name":        "Twitch · 身分 · 續訂",
		"builtin.twitch.membership.subscription.resub.template":    "{user} 續訂了頻道（{count} 個月）",
		"builtin.twitch.membership.subscription.gift.name":         "Twitch · 身分 · 贈送訂閱",
		"builtin.twitch.membership.subscription.gift.template":     "{user} 贈送了訂閱",
		"builtin.twitch.membership.subscription.upgrade.name":      "Twitch · 身分 · 升級訂閱",
		"builtin.twitch.membership.subscription.upgrade.template":  "{user} 升級了訂閱",
		"builtin.twitch.interaction.follow.name":                   "Twitch · 互動 · 關注主播",
		"builtin.twitch.interaction.follow.template":               "{user} 關注了主播",
		"builtin.twitch.interaction.raid.name":                     "Twitch · 互動 · 突襲",
		"builtin.twitch.interaction.raid.template":                 "{user} 帶著觀眾突襲了直播間",
		"builtin.twitch.interaction.channel_points.name":           "Twitch · 互動 · 頻道點數",
		"builtin.twitch.interaction.channel_points.template":       "{user} 兌換了 {item}",
	},

	LangJapanese: {
		"banner.tagline":               "live-rechat · ライブ配信メッセージ集約",
		"banner.console":               "コンソール",
		"banner.configFile":            "設定ファイル",
		"banner.database":              "データベース",
		"banner.log":                   "ログ",
		"banner.logConsoleOnly":        "コンソールのみ",
		"banner.note":                  "注意",
		"banner.exposedWarning":        "このアドレスは他の端末からアクセスできます。ネットワーク環境を確認してください。",
		"banner.exitHint":              "Ctrl+C で終了",
		"help.title":                   "live-rechat — ライブ配信のコメント・ギフト・在席状況をまとめて表示",
		"help.usage":                   "使い方：live-rechat [オプション]",
		"help.versionCommand":          "      live-rechat version",
		"help.options":                 "オプション：",
		"help.environment":             "環境変数：",
		"help.examples":                "例：",
		"list.separator":               "、",
		"flag.config":                  "設定ファイルのパス",
		"flag.dataDir":                 "データディレクトリ",
		"flag.db":                      "データベースファイルのパス",
		"flag.host":                    "コンソールの待受アドレス",
		"flag.port":                    "コンソールの待受ポート",
		"flag.https":                   "HTTPS を有効にする",
		"flag.tlsCert":                 "HTTPS 証明書ファイルのパス（PEM）",
		"flag.tlsKey":                  "HTTPS 秘密鍵ファイルのパス（PEM）",
		"flag.logLevel":                "ログレベル：debug、info、warn、error",
		"flag.debug":                   "デバッグログを出力（--loglevel debug と同じ）",
		"flag.open":                    "起動後にコンソールを開く",
		"flag.log":                     "ログ出力：stdout またはフォルダーのパス",
		"flag.logMaxMB":                "ログの合計サイズ上限（MB）",
		"flag.browser":                 "ブラウザーの実行ファイルパス",
		"flag.persistQueue":            "メッセージキューをデータベースと同じ場所に保存する（クラッシュや再起動後に復元）",
		"platform.bilibili":            "Bilibili",
		"platform.kuaishou":            "Kuaishou",
		"platform.acfun":               "AcFun",
		"platform.youtube":             "YouTube",
		"platform.twitch":              "Twitch",
		"platform.demo":                "デモデータ",
		"kind.message":                 "コメント",
		"kind.paid_top":                "有料ピン留め",
		"kind.gift":                    "ギフト",
		"kind.interaction":             "リアクション",
		"kind.membership":              "メンバーシップ",
		"kind.enter":                   "入室",
		"mapping.unknownKind":          "不明な{kind}",
		"template.paidTop":             "{user} の有料コメント（{currency} {amount}）：{content}",
		"template.gift":                "{user} が {subject} ×{count} を送りました",
		"template.giftFallback":        "{user} がギフト ×{count} を送りました",
		"template.interaction":         "{user} {action}",
		"template.interactionFallback": "{user} が配信者と交流しました",
		"template.membership":          "{user} が {role} を開設しました",
		"template.membershipFallback":  "{user} のファン身分が変わりました",
		"template.enter":               "{user} が {role} として配信に入室しました",
		"template.enterFallback":       "{user} が配信に入室しました",
		"template.default":             "{user} {subject}",
		"template.defaultFallback":     "{user}：{content}",

		"builtin.bilibili.message.chat.name":                       "Bilibili · コメント",
		"builtin.bilibili.message.chat.template":                   "{content}",
		"builtin.kuaishou.message.chat.name":                       "Kuaishou · コメント",
		"builtin.kuaishou.message.chat.template":                   "{content}",
		"builtin.bilibili.paid_top.super_chat.name":                "Bilibili · 有料ピン留め · スーパーチャット",
		"builtin.bilibili.paid_top.super_chat.template":            "{user} のスーパーチャット（{currency} {amount}）：{content}",
		"builtin.bilibili.interaction.follow.name":                 "Bilibili · リアクション · フォロー",
		"builtin.bilibili.interaction.follow.template":             "{user} が配信者をフォローしました",
		"builtin.bilibili.interaction.share.name":                  "Bilibili · リアクション · シェア",
		"builtin.bilibili.interaction.share.template":              "{user} が配信をシェアしました",
		"builtin.bilibili.interaction.special_follow.name":         "Bilibili · リアクション · 特別フォロー",
		"builtin.bilibili.interaction.special_follow.template":     "{user} が配信者を特別フォローしました",
		"builtin.bilibili.interaction.mutual_follow.name":          "Bilibili · リアクション · 相互フォロー",
		"builtin.bilibili.interaction.mutual_follow.template":      "{user} と配信者が相互フォローしました",
		"builtin.bilibili.interaction.like.name":                   "Bilibili · リアクション · いいね",
		"builtin.bilibili.interaction.like.template":               "{user} が配信にいいねしました",
		"builtin.bilibili.membership.guard.1.name":                 "Bilibili · メンバーシップ · 総督",
		"builtin.bilibili.membership.guard.1.template":             "{user} が総督を開設しました",
		"builtin.bilibili.membership.guard.2.name":                 "Bilibili · メンバーシップ · 提督",
		"builtin.bilibili.membership.guard.2.template":             "{user} が提督を開設しました",
		"builtin.bilibili.membership.guard.3.name":                 "Bilibili · メンバーシップ · 艦長",
		"builtin.bilibili.membership.guard.3.template":             "{user} が艦長を開設しました",
		"builtin.bilibili.enter.enter.guard.3.name":                "Bilibili · 入室 · 艦長",
		"builtin.bilibili.enter.enter.guard.3.template":            "{user} が艦長として配信に入室しました",
		"builtin.bilibili.enter.enter.guard.2.name":                "Bilibili · 入室 · 提督",
		"builtin.bilibili.enter.enter.guard.2.template":            "{user} が提督として配信に入室しました",
		"builtin.bilibili.enter.enter.guard.1.name":                "Bilibili · 入室 · 総督",
		"builtin.bilibili.enter.enter.guard.1.template":            "{user} が総督として配信に入室しました",
		"builtin.bilibili.enter.enter.fan.name":                    "Bilibili · 入室 · ファンクラブ",
		"builtin.bilibili.enter.enter.fan.template":                "{user} がファンクラブとして配信に入室しました",
		"builtin.bilibili.enter.enter.normal.name":                 "Bilibili · 入室 · 視聴者",
		"builtin.bilibili.enter.enter.normal.template":             "{user} が配信に入室しました",
		"builtin.kuaishou.interaction.follow.name":                 "Kuaishou · リアクション · フォロー",
		"builtin.kuaishou.interaction.follow.template":             "{user} が配信者をフォローしました",
		"builtin.kuaishou.interaction.share.name":                  "Kuaishou · リアクション · シェア",
		"builtin.kuaishou.interaction.share.template":              "{user} が配信をシェアしました",
		"builtin.kuaishou.interaction.like.name":                   "Kuaishou · リアクション · いいね",
		"builtin.kuaishou.interaction.like.template":               "{user} が配信にいいねしました",
		"builtin.kuaishou.membership.fans_club.name":               "Kuaishou · メンバーシップ · ファンクラブ",
		"builtin.kuaishou.membership.fans_club.template":           "{user} のファンクラブ身分が変わりました",
		"builtin.kuaishou.enter.enter.normal.name":                 "Kuaishou · 入室 · 視聴者",
		"builtin.kuaishou.enter.enter.normal.template":             "{user} が配信に入室しました",
		"builtin.kuaishou.enter.enter.fans.name":                   "Kuaishou · 入室 · ファンクラブ",
		"builtin.kuaishou.enter.enter.fans.template":               "{user} がファンクラブとして配信に入室しました",
		"builtin.acfun.message.chat.name":                          "AcFun · コメント",
		"builtin.acfun.message.chat.template":                      "{content}",
		"builtin.acfun.interaction.like.name":                      "AcFun · リアクション · いいね",
		"builtin.acfun.interaction.like.template":                  "{user} が配信にいいねしました",
		"builtin.acfun.interaction.follow.name":                    "AcFun · リアクション · フォロー",
		"builtin.acfun.interaction.follow.template":                "{user} が配信者をフォローしました",
		"builtin.acfun.interaction.share.name":                     "AcFun · リアクション · シェア",
		"builtin.acfun.interaction.share.template":                 "{user} が配信をシェアしました",
		"builtin.acfun.membership.fans_club.name":                  "AcFun · メンバーシップ · ファンクラブ",
		"builtin.acfun.membership.fans_club.template":              "{user} がファンクラブに加入しました",
		"builtin.acfun.enter.enter.normal.name":                    "AcFun · 入室 · 視聴者",
		"builtin.acfun.enter.enter.normal.template":                "{user} が配信に入室しました",
		"builtin.acfun.enter.enter.fan.name":                       "AcFun · 入室 · ファンクラブ",
		"builtin.acfun.enter.enter.fan.template":                   "{user} がファンクラブとして配信に入室しました",
		"builtin.youtube.message.chat.name":                        "YouTube · コメント",
		"builtin.youtube.message.chat.template":                    "{content}",
		"builtin.youtube.paid_top.super_chat.name":                 "YouTube · 有料ピン留め · Super Chat",
		"builtin.youtube.paid_top.super_chat.template":             "{user} の Super Chat（{currency} {amount}）：{content}",
		"builtin.youtube.gift.super_sticker.name":                  "YouTube · ギフト · Super Sticker",
		"builtin.youtube.gift.super_sticker.template":              "{user} が {item} ×{count} を送りました",
		"builtin.youtube.membership.membership.name":               "YouTube · メンバーシップ · チャンネルメンバー",
		"builtin.youtube.membership.membership.template":           "{user} が {role} を開設しました",
		"builtin.youtube.membership.membership.milestone.name":     "YouTube · メンバーシップ · メンバーマイルストーン",
		"builtin.youtube.membership.membership.milestone.template": "{user} のメンバーマイルストーン：{content}",
		"builtin.youtube.membership.membership.gift.name":          "YouTube · メンバーシップ · メンバーギフト",
		"builtin.youtube.membership.membership.gift.template":      "{user} がメンバーを {count} 件贈りました",
		"builtin.twitch.message.chat.name":                         "Twitch · コメント",
		"builtin.twitch.message.chat.template":                     "{content}",
		"builtin.twitch.message.announcement.name":                 "Twitch · コメント · お知らせ",
		"builtin.twitch.message.announcement.template":             "{user} のお知らせ：{content}",
		"builtin.twitch.gift.bits.name":                            "Twitch · ギフト · Bits",
		"builtin.twitch.gift.bits.template":                        "{user} が Bits ×{count} を送りました",
		"builtin.twitch.membership.subscription.name":              "Twitch · メンバーシップ · サブスク",
		"builtin.twitch.membership.subscription.template":          "{user} がチャンネルをサブスクしました",
		"builtin.twitch.membership.subscription.resub.name":        "Twitch · メンバーシップ · 継続サブスク",
		"builtin.twitch.membership.subscription.resub.template":    "{user} がチャンネルを {count} か月継続サブスクしました",
		"builtin.twitch.membership.subscription.gift.name":         "Twitch · メンバーシップ · サブスクギフト",
		"builtin.twitch.membership.subscription.gift.template":     "{user} がサブスクを贈りました",
		"builtin.twitch.membership.subscription.upgrade.name":      "Twitch · メンバーシップ · サブスクアップグレード",
		"builtin.twitch.membership.subscription.upgrade.template":  "{user} がサブスクをアップグレードしました",
		"builtin.twitch.interaction.follow.name":                   "Twitch · リアクション · フォロー",
		"builtin.twitch.interaction.follow.template":               "{user} が配信者をフォローしました",
		"builtin.twitch.interaction.raid.name":                     "Twitch · リアクション · レイド",
		"builtin.twitch.interaction.raid.template":                 "{user} が視聴者と一緒にレイドしました",
		"builtin.twitch.interaction.channel_points.name":           "Twitch · リアクション · チャンネルポイント",
		"builtin.twitch.interaction.channel_points.template":       "{user} が {item} を交換しました",
	},

	LangEnglish: {
		"banner.tagline":               "live-rechat · live chat relay",
		"banner.console":               "Console",
		"banner.configFile":            "Config",
		"banner.database":              "Database",
		"banner.log":                   "Log",
		"banner.logConsoleOnly":        "console only",
		"banner.note":                  "Note",
		"banner.exposedWarning":        "This address is reachable from other devices. Make sure the network is trusted.",
		"banner.exitHint":              "Press Ctrl+C to exit",
		"help.title":                   "live-rechat — live chat, gifts, and presence in one place",
		"help.usage":                   "Usage: live-rechat [options]",
		"help.versionCommand":          "      live-rechat version",
		"help.options":                 "Options:",
		"help.environment":             "Environment:",
		"help.examples":                "Examples:",
		"list.separator":               ", ",
		"flag.config":                  "Config file path",
		"flag.dataDir":                 "Data directory",
		"flag.db":                      "Database file path",
		"flag.host":                    "Console listen address",
		"flag.port":                    "Console listen port",
		"flag.https":                   "Enable HTTPS",
		"flag.tlsCert":                 "HTTPS certificate file path (PEM)",
		"flag.tlsKey":                  "HTTPS private key file path (PEM)",
		"flag.logLevel":                "Log level: debug, info, warn, error",
		"flag.debug":                   "Write debug logs (same as --loglevel debug)",
		"flag.open":                    "Open the console after startup",
		"flag.log":                     "Log output: stdout or a folder path",
		"flag.logMaxMB":                "Total log size limit (MB)",
		"flag.browser":                 "Browser executable path",
		"flag.persistQueue":            "Keep the message queue next to the database and restore it after a crash or restart",
		"platform.bilibili":            "Bilibili",
		"platform.kuaishou":            "Kuaishou",
		"platform.acfun":               "AcFun",
		"platform.youtube":             "YouTube",
		"platform.twitch":              "Twitch",
		"platform.demo":                "Demo data",
		"kind.message":                 "Chat",
		"kind.paid_top":                "Paid pin",
		"kind.gift":                    "Gift",
		"kind.interaction":             "Interaction",
		"kind.membership":              "Membership",
		"kind.enter":                   "Enter",
		"mapping.unknownKind":          "Unknown {kind}",
		"template.paidTop":             "{user}'s paid message ({currency} {amount}): {content}",
		"template.gift":                "{user} sent {subject} ×{count}",
		"template.giftFallback":        "{user} sent a gift ×{count}",
		"template.interaction":         "{user} {action}",
		"template.interactionFallback": "{user} interacted with the streamer",
		"template.membership":          "{user} subscribed as {role}",
		"template.membershipFallback":  "{user}'s membership changed",
		"template.enter":               "{user} entered as {role}",
		"template.enterFallback":       "{user} entered the stream",
		"template.default":             "{user} {subject}",
		"template.defaultFallback":     "{user}: {content}",

		"builtin.bilibili.message.chat.name":                       "Bilibili · Chat",
		"builtin.bilibili.message.chat.template":                   "{content}",
		"builtin.kuaishou.message.chat.name":                       "Kuaishou · Chat",
		"builtin.kuaishou.message.chat.template":                   "{content}",
		"builtin.bilibili.paid_top.super_chat.name":                "Bilibili · Paid pin · Super Chat",
		"builtin.bilibili.paid_top.super_chat.template":            "{user}'s Super Chat ({currency} {amount}): {content}",
		"builtin.bilibili.interaction.follow.name":                 "Bilibili · Interaction · Follow",
		"builtin.bilibili.interaction.follow.template":             "{user} followed the streamer",
		"builtin.bilibili.interaction.share.name":                  "Bilibili · Interaction · Share",
		"builtin.bilibili.interaction.share.template":              "{user} shared the stream",
		"builtin.bilibili.interaction.special_follow.name":         "Bilibili · Interaction · Special follow",
		"builtin.bilibili.interaction.special_follow.template":     "{user} specially followed the streamer",
		"builtin.bilibili.interaction.mutual_follow.name":          "Bilibili · Interaction · Mutual follow",
		"builtin.bilibili.interaction.mutual_follow.template":      "{user} and the streamer followed each other",
		"builtin.bilibili.interaction.like.name":                   "Bilibili · Interaction · Like",
		"builtin.bilibili.interaction.like.template":               "{user} liked the stream",
		"builtin.bilibili.membership.guard.1.name":                 "Bilibili · Membership · Governor",
		"builtin.bilibili.membership.guard.1.template":             "{user} became a Governor",
		"builtin.bilibili.membership.guard.2.name":                 "Bilibili · Membership · Admiral",
		"builtin.bilibili.membership.guard.2.template":             "{user} became an Admiral",
		"builtin.bilibili.membership.guard.3.name":                 "Bilibili · Membership · Captain",
		"builtin.bilibili.membership.guard.3.template":             "{user} became a Captain",
		"builtin.bilibili.enter.enter.guard.3.name":                "Bilibili · Enter · Captain",
		"builtin.bilibili.enter.enter.guard.3.template":            "{user} entered as a Captain",
		"builtin.bilibili.enter.enter.guard.2.name":                "Bilibili · Enter · Admiral",
		"builtin.bilibili.enter.enter.guard.2.template":            "{user} entered as an Admiral",
		"builtin.bilibili.enter.enter.guard.1.name":                "Bilibili · Enter · Governor",
		"builtin.bilibili.enter.enter.guard.1.template":            "{user} entered as a Governor",
		"builtin.bilibili.enter.enter.fan.name":                    "Bilibili · Enter · Fan club",
		"builtin.bilibili.enter.enter.fan.template":                "{user} entered as a fan club member",
		"builtin.bilibili.enter.enter.normal.name":                 "Bilibili · Enter · Viewer",
		"builtin.bilibili.enter.enter.normal.template":             "{user} entered the stream",
		"builtin.kuaishou.interaction.follow.name":                 "Kuaishou · Interaction · Follow",
		"builtin.kuaishou.interaction.follow.template":             "{user} followed the streamer",
		"builtin.kuaishou.interaction.share.name":                  "Kuaishou · Interaction · Share",
		"builtin.kuaishou.interaction.share.template":              "{user} shared the stream",
		"builtin.kuaishou.interaction.like.name":                   "Kuaishou · Interaction · Like",
		"builtin.kuaishou.interaction.like.template":               "{user} liked the stream",
		"builtin.kuaishou.membership.fans_club.name":               "Kuaishou · Membership · Fan club",
		"builtin.kuaishou.membership.fans_club.template":           "{user}'s fan club membership changed",
		"builtin.kuaishou.enter.enter.normal.name":                 "Kuaishou · Enter · Viewer",
		"builtin.kuaishou.enter.enter.normal.template":             "{user} entered the stream",
		"builtin.kuaishou.enter.enter.fans.name":                   "Kuaishou · Enter · Fan club",
		"builtin.kuaishou.enter.enter.fans.template":               "{user} entered as a fan club member",
		"builtin.acfun.message.chat.name":                          "AcFun · Chat",
		"builtin.acfun.message.chat.template":                      "{content}",
		"builtin.acfun.interaction.like.name":                      "AcFun · Interaction · Like",
		"builtin.acfun.interaction.like.template":                  "{user} liked the stream",
		"builtin.acfun.interaction.follow.name":                    "AcFun · Interaction · Follow",
		"builtin.acfun.interaction.follow.template":                "{user} followed the streamer",
		"builtin.acfun.interaction.share.name":                     "AcFun · Interaction · Share",
		"builtin.acfun.interaction.share.template":                 "{user} shared the stream",
		"builtin.acfun.membership.fans_club.name":                  "AcFun · Membership · Fan club",
		"builtin.acfun.membership.fans_club.template":              "{user} joined the fan club",
		"builtin.acfun.enter.enter.normal.name":                    "AcFun · Enter · Viewer",
		"builtin.acfun.enter.enter.normal.template":                "{user} entered the stream",
		"builtin.acfun.enter.enter.fan.name":                       "AcFun · Enter · Fan club",
		"builtin.acfun.enter.enter.fan.template":                   "{user} entered as a fan club member",
		"builtin.youtube.message.chat.name":                        "YouTube · Chat",
		"builtin.youtube.message.chat.template":                    "{content}",
		"builtin.youtube.paid_top.super_chat.name":                 "YouTube · Paid pin · Super Chat",
		"builtin.youtube.paid_top.super_chat.template":             "{user}'s Super Chat ({currency} {amount}): {content}",
		"builtin.youtube.gift.super_sticker.name":                  "YouTube · Gift · Super Sticker",
		"builtin.youtube.gift.super_sticker.template":              "{user} sent {item} ×{count}",
		"builtin.youtube.membership.membership.name":               "YouTube · Membership · Channel membership",
		"builtin.youtube.membership.membership.template":           "{user} joined {role}",
		"builtin.youtube.membership.membership.milestone.name":     "YouTube · Membership · Membership milestone",
		"builtin.youtube.membership.membership.milestone.template": "{user}'s membership milestone: {content}",
		"builtin.youtube.membership.membership.gift.name":          "YouTube · Membership · Gifted membership",
		"builtin.youtube.membership.membership.gift.template":      "{user} gifted {count} memberships",
		"builtin.twitch.message.chat.name":                         "Twitch · Chat",
		"builtin.twitch.message.chat.template":                     "{content}",
		"builtin.twitch.message.announcement.name":                 "Twitch · Chat · Announcement",
		"builtin.twitch.message.announcement.template":             "{user}'s announcement: {content}",
		"builtin.twitch.gift.bits.name":                            "Twitch · Gift · Bits",
		"builtin.twitch.gift.bits.template":                        "{user} sent Bits ×{count}",
		"builtin.twitch.membership.subscription.name":              "Twitch · Membership · Subscription",
		"builtin.twitch.membership.subscription.template":          "{user} subscribed to the channel",
		"builtin.twitch.membership.subscription.resub.name":        "Twitch · Membership · Resubscription",
		"builtin.twitch.membership.subscription.resub.template":    "{user} resubscribed for {count} months",
		"builtin.twitch.membership.subscription.gift.name":         "Twitch · Membership · Gifted subscription",
		"builtin.twitch.membership.subscription.gift.template":     "{user} gifted a subscription",
		"builtin.twitch.membership.subscription.upgrade.name":      "Twitch · Membership · Subscription upgrade",
		"builtin.twitch.membership.subscription.upgrade.template":  "{user} upgraded the subscription",
		"builtin.twitch.interaction.follow.name":                   "Twitch · Interaction · Follow",
		"builtin.twitch.interaction.follow.template":               "{user} followed the streamer",
		"builtin.twitch.interaction.raid.name":                     "Twitch · Interaction · Raid",
		"builtin.twitch.interaction.raid.template":                 "{user} raided with viewers",
		"builtin.twitch.interaction.channel_points.name":           "Twitch · Interaction · Channel points",
		"builtin.twitch.interaction.channel_points.template":       "{user} redeemed {item}",
	},
}

// languageFromWindowsLangID maps a Windows LANGID to a supported language.
// Chinese sub-languages that use Traditional characters cover Taiwan, Hong
// Kong and Macau; every other Chinese sub-language uses Simplified characters.
// Unlisted languages fall back to English.
func languageFromWindowsLangID(langID uint16) string {
	primary := langID & 0x03ff
	sublanguage := langID >> 10
	switch primary {
	case 0x04:
		switch sublanguage {
		case 0x01, 0x03, 0x05:
			return LangTraditionalChinese
		default:
			return LangSimplifiedChinese
		}
	case 0x11:
		return LangJapanese
	default:
		return LangEnglish
	}
}
