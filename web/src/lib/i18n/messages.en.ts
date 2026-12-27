import type { MessageKey } from "./messages.zh-Hans";

export const messages = {
  "app.name": "ReChat",
  "app.controlCenter": "Web console",
  "app.overlay": "Overlay",
  "app.loading": "Loading configuration…",
  "app.loadFailed": "Could not load configuration",
  "app.loadFailedHint":
    "Make sure the app is still running, then refresh the page.",
  "app.unsaved": "Unsaved",
  "app.save": "Save",
  "app.openOverlay": "Open overlay",
  "app.retry": "Retry",
  "app.dismiss": "Dismiss",
  "app.onlineSources": "{count} platforms connected",
  "app.noOnlineSources": "No platform connected yet",
  "app.restartRequired":
    "Some settings are saved and take effect after the app restarts.",
  "app.footerTagline":
    "ReChat · Live interaction aggregation and redistribution",
  "app.footerGitHub": "GitHub",
  "app.footerLicense": "MIT License",
  "app.footerVersion": "Version {version}",

  "banner.updateAvailable": "New version available: v{version}.",
  "banner.updateDownload": "Click here to open the download page",
  "banner.kuaishouRiskControlTitle": "Cannot connect to Kuaishou directly",
  "banner.kuaishouRiskControlHint":
    "Your login may have expired or the network may be restricted by the platform. Log in again, switch networks, or use Live Companion or a relay service.",

  "api.requestFailed": "Request failed ({status})",

  "tab.overview": "Overview",
  "tab.platforms": "Platforms",
  "tab.styles": "Message styles",
  "tab.output": "Display & interaction",
  "tab.settings": "Settings",

  "theme.auto": "Auto",
  "theme.light": "Light",
  "theme.dark": "Dark",

  "common.save": "Save",
  "common.cancel": "Cancel",
  "common.close": "Close",
  "common.delete": "Delete",
  "common.edit": "Edit",
  "common.dragRule": "Drag to reorder",
  "common.dragRuleAria": "Drag {name} to reorder",
  "common.ruleOrderEdit": "Click to reorder",
  "common.ruleOrderEditAria": "Reorder {name}",
  "common.ruleOrderInputAria": "Enter a new position for {name}",
  "common.ruleOrderHint":
    "Rules are matched from top to bottom and stop at the first match. You can also click a number to reorder.",
  "common.searchStyles": "Search styles",
  "common.noMatchingStyles": "No matching styles",
  "common.enabled": "Enabled",
  "common.loading": "Loading…",
  "common.unknown": "Unknown",
  "duration.days": "{days} days {hours} hours",
  "duration.hours": "{hours} hours {minutes} minutes",
  "duration.minutes": "{minutes} minutes {seconds} seconds",
  "duration.seconds": "{seconds} seconds",
  "common.login": "Log in",
  "common.relogin": "Log in again",
  "common.loggedIn": "Logged in",
  "common.loggedOut": "Not logged in",
  "common.secretConfigured": "Configured. Enter a new value to replace it.",
  "common.clearSecret": "Clear configured value",
  "common.restartSource": "Reconnect",
  "common.closeDialog": "Close dialog",

  "platform.bilibili": "Bilibili",
  "platform.kuaishou": "Kuaishou",
  "platform.acfun": "AcFun",
  "platform.youtube": "YouTube",
  "platform.twitch": "Twitch",
  "platform.demo": "Demo data",
  "kind.message": "Chat",
  "kind.paid_top": "Paid pin",
  "kind.gift": "Gifts",
  "kind.interaction": "Interactions",
  "kind.membership": "Membership",
  "kind.enter": "Enter & presence",

  "status.disabled": "Off",
  "status.connecting": "Connecting",
  "status.online": "Connected",
  "status.retrying": "Waiting to reconnect",
  "status.error": "Connection failed",
  "status.stopped": "Stopped",
  "status.warning": "Warning",
  "status.lastEvent": "Latest message {time}",
  "status.lastError": "Latest error",
  "method.bilibili.web": "Direct room connection",
  "method.bilibili.official": "Official identity code",
  "method.demo.demo": "Demo data",
  "method.kuaishou.web": "Direct room connection",
  "method.kuaishou.companion": "Live Companion",
  "method.kuaishou.relay": "Relay service",
  "method.acfun.anonymous": "Anonymous",
  "method.acfun.login": "Logged in",
  "method.youtube.official": "Official method",
  "method.youtube.web": "Web method",
  "method.twitch.eventsub": "EventSub",
  "method.twitch.irc": "IRC",

  "overview.title": "Overview",
  "overview.description":
    "See platform connections, message styles, and display and interaction status on one page.",
  "overview.systemTitle": "System overview",
  "overview.systemDescription":
    "Current status of platforms, styles, and forwarding services.",
  "overview.platformsTitle": "Platforms",
  "overview.stylesTitle": "Message styles",
  "overview.stylesKindCount": "{count} styles",
  "overview.stylesLoading": "Counting styles…",
  "overview.stylesFailed": "Could not read the style count",
  "overview.consumersTitle": "Display & interaction",
  "overview.sponsorTitle": "Sponsors & promotion",
  "overview.sponsorDescription":
    "Thanks to every sponsor. The list is grouped by tier and sorted alphabetically within each tier.",
  "overview.sponsorLoading": "Loading sponsors…",
  "overview.sponsorFailed": "Could not load the sponsor list. Try again later.",
  "overview.sponsorEmpty": "No sponsors yet.",
  "overview.tierDiamond": "Diamond sponsor",
  "overview.tierPlatinum": "Platinum sponsor",
  "overview.tierGold": "Gold sponsor",
  "overview.tierCount": "{count} sponsors",
  "overview.supportMessage": "Support the developer and go further together.",
  "overview.supportAfdian": "Afdian",
  "overview.supportPatreon": "Patreon",

  "input.title": "Platforms",
  "input.description":
    "Choose a platform and connection method, fill in the room details, then save. Each platform uses only one method.",
  "input.bilibili.title": "Bilibili Live",
  "input.bilibili.description":
    "Receive Bilibili chat messages, gifts, and present viewers.",
  "input.bilibili.method": "Connection method",
  "input.bilibili.methodWeb": "Direct room connection",
  "input.bilibili.methodWebHint":
    "Enter the room ID. Less stable, but messages are more complete.",
  "input.bilibili.methodOfficial": "Official identity code",
  "input.bilibili.methodOfficialHint":
    "Connect with the streamer identity code.",
  "input.bilibili.roomId": "Room ID",
  "input.bilibili.roomIdHint": "A room ID or a link both work.",
  "input.bilibili.identityCode": "Streamer identity code",
  "input.bilibili.identityCodeHint":
    "Get it from the live open platform; used only with the official identity code.",
  "input.bilibili.signUrl": "Identity code signing service",
  "input.bilibili.signUrlHint":
    "The identity code is sent to this service, so enter an address you trust.",
  "input.bilibili.appId": "Open platform app ID",
  "input.bilibili.appIdCreditPrefix":
    "The default app ID and signing service come from ",
  "input.bilibili.appIdCreditProject": "copyliu/bililive_dm",
  "input.bilibili.appIdCreditSuffix":
    ", with thanks to that project for the integration reference.",
  "input.bilibili.noticeOfficial":
    "The official identity code is more stable, but it provides no viewer counts, follow events, or share events, and entry messages are rate-limited.",
  "input.bilibili.noticeWeb":
    "The direct room connection relies on internal interfaces, so its stability varies.",
  "input.bilibili.roomPlaceholder": "Room ID or live room link",
  "input.bilibili.identityPlaceholder": "Enter the streamer identity code",
  "input.kuaishou.title": "Kuaishou Live",
  "input.kuaishou.description":
    "Receive Kuaishou live room messages, and read relays from Live Companion or other tools.",
  "input.kuaishou.method": "Connection method",
  "input.kuaishou.methodWeb": "Direct room connection",
  "input.kuaishou.methodWebHint": "Receive live room messages directly",
  "input.kuaishou.methodCompanion": "Live Companion",
  "input.kuaishou.methodCompanionHint": "Read messages from Live Companion",
  "input.kuaishou.methodRelay": "Relay service",
  "input.kuaishou.methodRelayHint": "Receive messages relayed by other tools",
  "input.kuaishou.connectionStatus": "Connection status",
  "input.kuaishou.room": "Live room address or Kuaishou ID",
  "input.kuaishou.roomHint":
    "A live link, share link, or Kuaishou ID all work.",
  "input.kuaishou.relayUrl": "Relay service address",
  "input.kuaishou.relayUrlHint": "ws:// and wss:// are supported.",
  "input.kuaishou.relayToken": "Access token",
  "input.kuaishou.relayTokenHint":
    "Fill in if the service requires authentication, otherwise leave blank.",
  "input.kuaishou.openCompanion": "Open Live Companion",
  "input.kuaishou.noticeCompanion":
    "Injection mode requires launching Live Companion from this app; after connecting, only new messages are read. Injection mode does not provide fan club joins, and Live Companion does not provide viewer counts.",
  "input.kuaishou.noticeWeb":
    "The direct room connection relies on internal interfaces, may trigger account risk controls, and does not provide follows or some identity events, so its stability varies.",
  "input.kuaishou.noticeRelay":
    "What a relay service can show depends on the relaying program.",
  "input.kuaishou.saveBeforeOpen": "Save before opening",
  "input.kuaishou.companionExecutable": "Live Companion path",
  "input.kuaishou.companionExecutableHint":
    "Leave blank to find it automatically, or enter the full path to kwailive.exe.",
  "input.kuaishou.companionExecutablePlaceholder":
    "Leave blank to find automatically",
  "input.kuaishou.inject": "Use injection",
  "input.kuaishou.injectHint":
    "When on, fully quit and reopen Live Companion; when off, the companion log is read. Injection may be detected by the platform, so assess the risk yourself.",
  "input.kuaishou.roomPlaceholder": "Live room link or Kuaishou ID",
  "input.kuaishou.relayPlaceholder": "ws://127.0.0.1:8888",
  "input.youtube.title": "YouTube Live",
  "input.acfun.title": "AcFun Live",
  "input.acfun.description":
    "Receive chat, gifts, and viewer entries from an AcFun live room.",
  "input.acfun.method": "Connection method",
  "input.acfun.methodAnonymous": "Anonymous",
  "input.acfun.methodAnonymousHint": "No account needed",
  "input.acfun.methodLogin": "Logged in",
  "input.acfun.methodLoginHint": "Connect with your AcFun account",
  "input.acfun.room": "Room link or room number",
  "input.acfun.roomHint": "A room link or a room number both work.",
  "input.acfun.roomPlaceholder": "Room link or room number",
  "input.acfun.noticeAnonymous":
    "The anonymous method relies on internal interfaces, so its stability varies.",
  "input.acfun.noticeLogin":
    "The logged-in method relies on the same interfaces; use it when the anonymous method fails.",
  "input.youtube.description":
    "Receive YouTube live chat, Super Chat, and membership messages.",
  "input.youtube.method": "Connection method",
  "input.youtube.methodOfficial": "Official method",
  "input.youtube.methodOfficialHint": "Read chat with an API key",
  "input.youtube.methodWeb": "Web method",
  "input.youtube.methodWebHint": "Read web chat without an API key",
  "input.youtube.target": "Live room or video address",
  "input.youtube.targetHint":
    "The official method supports videos, channel links, and @names; channel lookup uses up the daily search quota. The web method supports video links only.",
  "input.youtube.targetPlaceholder": "Video link, channel link, or @name",
  "input.youtube.apiKey": "API key",
  "input.youtube.apiKeyHint":
    "Create a YouTube Data API v3 key in Google Cloud.",
  "input.youtube.pollInterval": "Poll interval (ms)",
  "input.youtube.pollIntervalHint":
    "1000–60000. Shorter is more timely, but the official method uses up the daily quota faster.",
  "input.youtube.noticeOfficial":
    "The official method needs an API key: each poll costs 5 units of a default 10000 per day, the remaining quota cannot be queried, and only public chat is available; members-only chat is not supported.",
  "input.youtube.noticeWeb":
    "The web method needs no key but relies on internal interfaces, so its stability varies, and it provides no viewer count.",
  "input.twitch.title": "Twitch Live",
  "input.twitch.description":
    "Receive Twitch chat, subscriptions, Bits, and channel points.",
  "input.twitch.method": "Connection method",
  "input.twitch.methodEventSub": "EventSub",
  "input.twitch.methodEventSubHint":
    "Official real-time events with more complete messages",
  "input.twitch.methodIRCHint":
    "Read the IRC stream; requires chat permissions",
  "input.twitch.methodIRC": "IRC",
  "input.twitch.channel": "Channel",
  "input.twitch.channelHint": "A channel name, link, or numeric ID all work.",
  "input.twitch.channelPlaceholder": "Channel name or channel address",
  "input.twitch.accessToken": "Access token",
  "input.twitch.accessTokenHintEventSub":
    "Requires the user:read:chat scope; subscriptions, Bits, follows, and channel points need their own scopes. Create an app in the Twitch developer console to get one.",
  "input.twitch.accessTokenHintIRC":
    "Requires the chat:read scope. Create an app in the Twitch developer console to get one.",
  "input.twitch.renewalTitle": "Automatic renewal (optional)",
  "input.twitch.renewalHint":
    "IRC needs only a channel and an access token. Add the app details and a refresh token to renew automatically after expiry.",
  "input.twitch.clientId": "App client ID",
  "input.twitch.clientIdHint":
    "Required for EventSub. Create an app in the Twitch developer console to get one.",
  "input.twitch.clientIdOptionalHint":
    "Optional for IRC; with a refresh token, it enables automatic renewal.",
  "input.twitch.clientSecret": "App client secret",
  "input.twitch.clientSecretHint":
    "Used to renew the token after expiry; stored only on this machine.",
  "input.twitch.refreshToken": "Refresh token",
  "input.twitch.refreshTokenHint":
    "Optional; with the client ID and client secret, enables automatic renewal.",
  "input.twitch.noticeEventSub":
    "The more modern EventSub method is recommended: subscriptions to your own authorized channel do not count against the EventSub subscription limit, but it does not provide viewer counts.",
  "input.twitch.noticeIRC":
    "IRC does not provide follows, channel points, or viewer counts.",

  "middleware.title": "Message styles",
  "middleware.description":
    "Gifts, membership, and interactions get a name and color automatically the first time they appear, and you can change them anytime.",
  "middleware.settingsTitle": "Message processing",
  "middleware.settingsDescription":
    "Set the wait time before sorting and how many recent messages to keep.",
  "middleware.reorderWindow": "Message sorting wait (ms)",
  "middleware.reorderWindowHint":
    "When messages from several platforms arrive at once, a short wait makes sorting more reliable at the cost of a little delay.",
  "middleware.history": "Messages to keep",
  "middleware.historyHint": "How many recent messages to keep.",
  "middleware.mappingTitle": "Message styles",
  "middleware.mappingDescription":
    "Each platform and message type can have its own name and color.",
  "middleware.mappingSearch": "Search names",
  "middleware.mappingName": "Display name",
  "middleware.mappingColor": "Color",
  "middleware.mappingTemplate": "Message template",
  "middleware.mappingTemplateHint":
    "Available variables: {user}, {item}, {count}, {amount}, {currency}, {content}, {role}, {action}.",
  "middleware.mappingDebugTitle": "Internal details",
  "middleware.mappingDebugHint":
    "Include these raw IDs when reporting a problem.",
  "middleware.mappingAuto": "Auto-generated",
  "middleware.mappingBuiltin": "Built-in",
  "middleware.mappingEditTitle": "Edit message style",
  "middleware.mappingEmpty":
    "No styles yet. They are generated automatically when matching messages arrive.",
  "middleware.mappingEmptyFiltered": "No styles match the filter.",
  "middleware.mappingUpdated": "Message style saved",
  "middleware.mappingDeleted":
    "Style deleted. A new one is generated when the same kind of message arrives again.",
  "middleware.mappingDeleteTitle": "Delete this style?",
  "middleware.mappingDeleteDescription":
    "After deletion, a name and color are generated automatically the next time a message of the same kind appears.",
  "middleware.mappingNamePlaceholder":
    "For example: Bilibili · Gifts · Little Heart",
  "middleware.mappingTemplatePlaceholder": "{user} sent {item} ×{count}",
  "middleware.mappingNote": "Only affects messages received afterward.",
  "middleware.mappingPrev": "Previous page",
  "middleware.mappingNext": "Next page",
  "middleware.mappingPage": "Page {page}",
  "middleware.mappingShowing": "{from}–{to} of {total}",
  "middleware.mappingLoadFailed": "Could not load message styles",
  "middleware.mappingSaveFailed": "Could not save the message style",
  "middleware.mappingDeleteFailed": "Could not delete the message style",
  "middleware.mappingColorHex": "Hex color",
  "middleware.mappingColorHint": "Click a swatch or enter #RRGGBB.",
  "middleware.mappingDeleteConfirm": "Confirm delete",
  "middleware.mappingFilterAllPlatforms": "All platforms",
  "middleware.mappingFilterAllKinds": "All types",
  "middleware.mappingSearchButton": "Search",
  "middleware.mappingRefresh": "Refresh styles",
  "middleware.mappingEditorHint":
    "The name appears next to messages; the color is used for the name and event markers.",
  "middleware.mappingSelect": "Select {name}",
  "middleware.batchSelectAll": "Select all",
  "middleware.batchSelectAllHint":
    "Select every style matching the current search and filters.",
  "middleware.batchClearSelection": "Clear selection",
  "middleware.batchSelected": "{count} selected",
  "middleware.batchRename": "Rename",
  "middleware.batchColor": "Change color",
  "middleware.batchDelete": "Delete",
  "middleware.batchRenameTitle": "Rename selected styles",
  "middleware.batchRenameDescription":
    "All {count} selected styles will use this display name.",
  "middleware.batchRenameHint": "Message templates and colors stay the same.",
  "middleware.batchColorTitle": "Change color of selected styles",
  "middleware.batchColorDescription":
    "All {count} selected styles will use this color.",
  "middleware.batchColorHint":
    "Display names and message templates stay the same.",
  "middleware.batchDeleteTitle": "Delete the selected styles?",
  "middleware.batchDeleteDescription":
    "This deletes the {count} selected styles. After deletion, a name and color are generated automatically the next time a message of the same kind appears. Custom names and colors are not kept.",
  "middleware.batchRenamed": "Renamed {count} styles",
  "middleware.batchRecolored": "Changed the color of {count} styles",
  "middleware.batchDeleted":
    "Deleted {count} styles. New ones are generated when the same kind of message arrives again.",
  "middleware.batchUpdateFailed": "Could not update {count} styles",
  "middleware.batchDeleteFailed": "Could not delete {count} styles",
  "middleware.batchSelectFailed":
    "Could not select all styles in the current filter. Try again",
  "middleware.loadingMappings": "Loading message styles…",
  "middleware.queueTitle": "Clear all message queues",
  "middleware.queueHint":
    "Clears the middleware and overlay history, pending Webhook messages, pending Coyote operations, the online list and platform viewer counts right away. Requests already in flight finish, and new messages keep arriving.",
  "middleware.queueClear": "Clear",
  "middleware.queueClearFailed": "Could not clear all message queues",
  "middleware.queueCleared": "Cleared all message queues",
  "middleware.emptyHistoryNote":
    "By default history is cleared on restart; styles are kept.",

  "rule.enabled": "Enable rule",
  "rule.saveHint": "Takes effect after saving.",
  "rule.name": "Rule name",
  "rule.namePlaceholder": "For example: Trigger on Captain gifts",
  "rule.platform": "Platform",
  "rule.platformHint": "Multiple selections allowed",
  "rule.platformRequired": "Select at least one platform.",
  "rule.platformAny": "All platforms",
  "rule.kind": "Message type",
  "rule.kindHint": "Single selection",
  "rule.kindRequired": "Select a message type.",
  "rule.kindAny": "All types",
  "rule.mapping": "Style",
  "rule.mappingAny": "Any style",
  "rule.mappingHint":
    "Matches by display name, and styles with the same name match together; leave blank for any.",
  "rule.mappingSummary": "Style: {name}",
  "rule.mappingEmpty": "No styles available",
  "rule.contentRegex": "Content regex",
  "rule.contentRegexPlaceholder": "For example: giveaway|join",
  "rule.messageRegexHint": "Required; the message must match to trigger.",
  "rule.paidTopRegexHint": "Optional; leave blank to match any content.",
  "rule.regexRequired": "Enter a chat regex.",
  "rule.regexInvalid": "The regex format is invalid. Check it and try again.",
  "rule.amount": "Amount range (CNY, 0 for no limit)",
  "rule.minAmount": "Minimum amount",
  "rule.maxAmount": "Maximum amount",
  "rule.amountRange": "{min}–{max} CNY",
  "rule.amountMinOnly": "≥ {min} CNY",
  "rule.amountMaxOnly": "≤ {max} CNY",
  "rule.amountAny": "Any amount",
  "rule.resetAfter": "Auto reset (ms)",
  "rule.resetAfterHint": "0 means no reset.",
  "rule.resetAfterInvalid": "Auto reset must be between 0 and {max} ms.",
  "rule.resetValue": "Reset value",
  "rule.resetValueDisabledHint":
    "When the reset time is 0, no reset value is sent.",
  "rule.resetValueShort": "Reset after {ms} ms",

  "consumers.title": "Display & interaction",
  "consumers.description":
    "Show live messages on the overlay, trigger VRChat or VTube Studio, control a Coyote device, or push them to your service; all can be on at once.",
  "consumers.web.title": "Web overlay",
  "consumers.web.themeTitle": "Overlay theme",
  "consumers.web.themeHint":
    "Auto: follows the light or dark setting of the browser that opens the overlay.",
  "consumers.web.description":
    "Transparent background, messages scroll upward, and present viewers are shown at the top.",
  "consumers.web.enabled": "Enable web overlay",
  "consumers.web.showPresent": "Show present list",
  "consumers.web.presentTtl": "Present retention (s)",
  "consumers.web.presentTtlHint":
    "Viewers leave the present list after the set time without reappearing.",
  "consumers.web.presentLimit": "Present viewers",
  "consumers.web.presentLimitHint":
    "How many people the list keeps at most, preferring those seen most recently.",
  "consumers.web.maxMessages": "Message limit",
  "consumers.web.fontSize": "Font size (px)",
  "consumers.web.animation": "Message animation",
  "consumers.web.compact": "Compact layout",
  "consumers.web.linkTitle": "Overlay link",
  "consumers.web.copyLink": "Copy link",
  "consumers.web.linkCopied": "Copied",
  "consumers.web.linkCopySuccess": "Link copied",
  "consumers.web.linkCopyFailed":
    "Could not copy. Select the address and copy it manually.",
  "consumers.web.linkHideHighlight": "Hide highlighted area",
  "consumers.web.linkHidePresent": "Hide present list",
  "consumers.web.linkShowInfo": "Show software info",
  "consumers.web.linkOptionsHint":
    "Changes only the link above and what gets copied; nothing is saved.",
  "consumers.web.filtersTitle": "Chat stream filters",
  "consumers.web.filtersDescription":
    "Filters only the chat stream on the left; a hidden type that matches a highlight rule still appears on the right.",
  "consumers.web.filterAria": "Show {kind} from {platform}",
  "consumers.web.maxMessagesHint":
    'How many messages the overlay shows at once. Cannot exceed "Messages to keep" under "Message processing".',
  "consumers.web.maxMessagesTooHigh":
    'The message limit cannot exceed "Messages to keep" ({limit}). Lower the message limit or raise the retention count.',
  "consumers.web.fontSizeHint": "Adjust the overlay text size.",
  "consumers.web.highlightTitle": "Highlighted messages",
  "consumers.web.highlightDescription":
    "When on, the left shows the full chat stream and the right keeps matching messages; the right side is not affected by the left filters.",
  "consumers.web.highlightEnabled": "Show highlighted area",
  "consumers.web.highlightHistory": "Messages to keep",
  "consumers.web.highlightHistoryHint":
    "How many matching messages the right side keeps.",
  "consumers.web.highlightCount": "{count} rules",
  "consumers.web.highlightAdd": "Add highlight rule",
  "consumers.web.highlightEmpty":
    "No highlight rules yet. Once you add one, matching messages stay on the right.",
  "consumers.web.highlightRuleDisabled": "Disabled",
  "consumers.web.highlightDialogNew": "Add highlight rule",
  "consumers.web.highlightDialogEdit": "Edit highlight rule",
  "consumers.web.highlightDialogDescription":
    "Matching messages appear on the right; whether they also appear on the left still depends on the chat stream filters.",
  "consumers.web.highlightSaveHint": "Takes effect after saving.",
  "consumers.web.highlightAdded":
    "Highlight rule added. It takes effect after saving.",
  "consumers.web.highlightUpdated":
    "Highlight rule updated. It takes effect after saving.",
  "consumers.web.highlightRuleCopyName": "{name} copy",
  "consumers.web.highlightRuleCopied":
    "Highlight rule copied. It takes effect after saving.",
  "consumers.web.highlightCopyAria": "Copy {name}",
  "consumers.web.highlightDeleted":
    "Highlight rule deleted. It takes effect after saving.",
  "consumers.web.highlightDeleteTitle": "Delete this highlight rule?",
  "consumers.web.highlightDeleteDescription":
    "Affects the highlighted area on the right only; the left chat stream and message styles are unchanged.",
  "consumers.web.highlightEditAria": "Edit {name}",
  "consumers.web.highlightDeleteAria": "Delete {name}",
  "consumers.web.cssOverrideTitle": "Custom CSS",
  "consumers.web.cssOverrideDescription":
    "Leave blank to use the default look; anything entered only changes the appearance of the web overlay.",
  "consumers.web.cssOverrideHint": "See docs/dev/overlay-css.md.",
  "consumers.web.cssOverridePlaceholder":
    ".lr-chat-text {\n  font-size: 20px;\n}",
  "consumers.web.cssOverrideOff": "Default style",
  "consumers.web.cssOverrideOn": "Custom style",
  "consumers.web.cssOverrideUnsafe":
    "The CSS contains unsafe or unsupported content (such as style/script, @import, javascript:). Remove it before saving.",
  "consumers.web.cssOverrideTooLong":
    "The CSS is too long. Shorten it before saving.",
  "consumers.osc.title": "VRChat interaction",
  "consumers.osc.description":
    "Let live messages trigger VRChat avatar parameters.",
  "consumers.osc.enabled": "Enable VRChat interaction",
  "consumers.osc.host": "Target address",
  "consumers.osc.hostHint": "Usually 127.0.0.1.",
  "consumers.osc.port": "Target port",
  "consumers.osc.portHint": "VRChat uses 9000 by default.",
  "consumers.osc.prefix": "Address prefix",
  "consumers.osc.prefixHint":
    "Defaults to /avatar/parameters/ for avatar parameters.",
  "consumers.osc.rulesTitle": "Trigger rules",
  "consumers.osc.rulesDescription":
    "Filter which messages trigger by platform, type, style, and amount.",
  "consumers.osc.defaultRuleName": "Gift trigger",
  "consumers.osc.ruleTest": "Send test",
  "consumers.osc.ruleDisabled": "Disabled",
  "consumers.osc.sentStatus": "Sent {count} times",
  "consumers.osc.editRuleAria": "Edit rule {name}",
  "consumers.osc.copyRuleAria": "Copy rule {name}",
  "consumers.osc.ruleCopyName": "{name} copy",
  "consumers.osc.ruleCopied": "Rule copied. It takes effect after saving",
  "consumers.osc.deleteRuleAria": "Delete rule {name}",
  "consumers.osc.dialogTitleNew": "Add interaction rule",
  "consumers.osc.dialogTitleEdit": "Edit interaction rule",
  "consumers.osc.dialogDescription":
    "When a message matches, send the specified value to a VRChat avatar parameter.",
  "consumers.osc.addRule": "Add rule",
  "consumers.osc.param": "Parameter name",
  "consumers.osc.paramHint": "The full address is filled in automatically.",
  "consumers.osc.paramPlaceholder": "For example: GiftTrigger",
  "consumers.osc.paramSearchEmpty":
    "No matching parameters. You can still save the current input.",
  "consumers.osc.paramSearchHint": "Type to start searching",
  "consumers.osc.paramSearchLimit": "Showing the first {limit} results.",
  "consumers.osc.paramSearchResults": "Parameter search results",
  "consumers.osc.valueType": "Parameter type",
  "consumers.osc.valueTypeBool": "Switch (bool)",
  "consumers.osc.valueTypeInt": "Integer (int)",
  "consumers.osc.valueTypeFloat": "Decimal (float)",
  "consumers.osc.valueTypeShortBool": "Switch",
  "consumers.osc.valueTypeShortInt": "Integer",
  "consumers.osc.valueTypeShortFloat": "Decimal",
  "consumers.osc.value": "Trigger value",
  "consumers.osc.valueHintInt": "32-bit integer",
  "consumers.osc.valueHintFloat": "For example: 1.0",
  "consumers.osc.empty":
    "No rules yet. Once you add one, matching messages can trigger VRChat avatar parameters.",
  "consumers.osc.testNeedsSave": "Save first, then send a test",
  "consumers.osc.testFailed": "Test failed",
  "consumers.osc.invalidValue": "The trigger value does not match the type",
  "consumers.osc.totalRules": "{count} rules",
  "consumers.osc.lastError": "Latest error: {message}",
  "consumers.osc.testSent": "Test sent",
  "consumers.osc.ruleAdded": "Rule added. It takes effect after saving",
  "consumers.osc.ruleUpdated": "Rule updated. It takes effect after saving",
  "consumers.osc.ruleDeleted": "Rule deleted. It takes effect after saving",
  "consumers.osc.ruleDeleteTitle": "Delete this rule?",
  "consumers.osc.ruleDeleteDescription":
    "After deletion, this rule no longer triggers avatar parameters.",

  "consumers.vts.action": "Action",
  "consumers.vts.actionHotkey": "Trigger hotkey",
  "consumers.vts.actionParameter": "Inject parameter",
  "consumers.vts.addParameter": "Add parameter",
  "consumers.vts.addRule": "Add rule",
  "consumers.vts.connectFailed": "Connection failed: {message}",
  "consumers.vts.connection.connected": "Connected",
  "consumers.vts.connection.connecting": "Connecting",
  "consumers.vts.connection.disabled": "Disabled",
  "consumers.vts.connection.retrying": "Waiting to reconnect",
  "consumers.vts.connection.unverified": "Not verified",
  "consumers.vts.connectionHint":
    "Allow plugin API access in VTube Studio first. Verification opens an authorization prompt that you need to approve in VTube Studio.",
  "consumers.vts.connectionTitle": "VTube Studio instance",
  "consumers.vts.copyRuleAria": "Copy rule {name}",
  "consumers.vts.customParametersEmpty":
    "No custom parameters yet. Add one and save; it is created when connected.",
  "consumers.vts.customParametersHint":
    "Add parameters manually and save; they are sent to VTube Studio to be created. Each plugin is limited to 100.",
  "consumers.vts.customParametersSaveHint":
    "Names use 4–32 ASCII letters or digits. Removing an entry does not delete an already-created parameter from VTube Studio.",
  "consumers.vts.customParametersTitle": "Custom parameters",
  "consumers.vts.defaultRuleName": "Interaction trigger",
  "consumers.vts.deleteParameterAria": "Remove parameter {name}",
  "consumers.vts.deleteRuleAria": "Delete rule {name}",
  "consumers.vts.description":
    "Connect one VTube Studio instance and let matched live messages trigger hotkeys or inject input parameter values for the current model.",
  "consumers.vts.dialogDescription":
    "When a message matches, trigger a VTube Studio hotkey or inject a value into an input parameter.",
  "consumers.vts.dialogTitleEdit": "Edit VTS rule",
  "consumers.vts.dialogTitleNew": "Add VTS rule",
  "consumers.vts.droppedStatus": "Dropped {count} because the queue was full",
  "consumers.vts.editParameterAria": "Edit parameter {name}",
  "consumers.vts.editRuleAria": "Edit rule {name}",
  "consumers.vts.emptyRules":
    "No rules yet. Add one and matched messages will trigger a hotkey or inject a parameter.",
  "consumers.vts.enabled": "Enable VTube Studio interaction",
  "consumers.vts.forget": "Forget verification",
  "consumers.vts.forgetFailed": "Could not forget verification: {message}",
  "consumers.vts.forgetHint":
    "Disconnect the current instance and clear its verification. You must do this before connecting another instance.",
  "consumers.vts.forgotten":
    "Current verification forgotten and connection closed",
  "consumers.vts.host": "Instance address",
  "consumers.vts.hotkey": "Hotkey",
  "consumers.vts.hotkeyEmpty":
    "No hotkeys available. Connect to VTube Studio and load a model first.",
  "consumers.vts.hotkeyHint":
    "Hotkeys come from the connected VTube Studio model; the list refreshes after a model change.",
  "consumers.vts.hotkeyInvalid":
    "The hotkey ID is invalid or too long; choose it again.",
  "consumers.vts.hotkeyPlaceholder": "Choose an available hotkey",
  "consumers.vts.hotkeyRequired": "Choose a hotkey to trigger.",
  "consumers.vts.hotkeyResetHint":
    "0 means no reset; otherwise the same hotkey is triggered again after the delay.",
  "consumers.vts.hotkeyResetShort": "Trigger again after {ms} ms",
  "consumers.vts.hotkeyStale": "Not currently available: {id}",
  "consumers.vts.lastError": "Last error",
  "consumers.vts.missedStatus": "Skipped {count} while disconnected",
  "consumers.vts.noMatchingOptions": "No matching options",
  "consumers.vts.parameter": "Input parameter",
  "consumers.vts.parameterAdded": "Parameter added; save to create it",
  "consumers.vts.parameterCount": "{count} / {limit}",
  "consumers.vts.parameterDefault": "Default value",
  "consumers.vts.parameterDefaultRange":
    "The default value must be between the minimum and maximum.",
  "consumers.vts.parameterDefaultShort": "default {value}",
  "consumers.vts.parameterDialogDescription":
    "After you save the configuration and connect, this parameter is created or updated in VTube Studio.",
  "consumers.vts.parameterDialogEdit": "Edit custom parameter",
  "consumers.vts.parameterDialogNew": "Add custom parameter",
  "consumers.vts.parameterEmpty":
    "No parameters available. Connect to VTube Studio first.",
  "consumers.vts.parameterExplanation": "Description (optional)",
  "consumers.vts.parameterExplanationHint": "Up to {limit} characters.",
  "consumers.vts.parameterExplanationPlaceholder":
    "For example: play a reaction when a gift arrives",
  "consumers.vts.parameterExplanationTooLong":
    "The description must be at most {limit} characters.",
  "consumers.vts.parameterHint":
    "Without auto reset, the value is injected once. VTube Studio reverts it to another input source after about one second without another update; with auto reset, the reset value is injected again after the chosen delay.",
  "consumers.vts.parameterInvalid":
    "The parameter name is invalid; choose it again.",
  "consumers.vts.parameterMax": "Maximum",
  "consumers.vts.parameterMin": "Minimum",
  "consumers.vts.parameterName": "Parameter name",
  "consumers.vts.parameterNameDuplicate":
    "A custom parameter with this name already exists.",
  "consumers.vts.parameterNameHint":
    "4–32 ASCII letters or digits, with no spaces or punctuation.",
  "consumers.vts.parameterNameInvalid":
    "Parameter names must be 4–32 ASCII letters or digits.",
  "consumers.vts.parameterNamePlaceholder": "For example GiftReaction",
  "consumers.vts.parameterNameRequired": "Enter a parameter name.",
  "consumers.vts.parameterPlaceholder": "Choose an available parameter",
  "consumers.vts.parameterRangeInvalid":
    "The minimum must not exceed the maximum.",
  "consumers.vts.parameterRemoved":
    "Parameter removed from the list; save to apply",
  "consumers.vts.parameterRequired": "Choose a parameter to inject.",
  "consumers.vts.parameterStale": "Not currently available: {name}",
  "consumers.vts.parameterUpdated": "Parameter updated; save to apply",
  "consumers.vts.parameterValueLimit":
    "Values must be between -{limit} and {limit}.",
  "consumers.vts.parameterValuesFinite": "Enter valid numbers.",
  "consumers.vts.parameterValuesHint":
    "Values range from -{limit} to {limit}; the default must be between the minimum and maximum.",
  "consumers.vts.parametersLimitReached":
    "You can add at most {limit} custom parameters; this is VTube Studio's per-plugin limit.",
  "consumers.vts.resetValueInvalid":
    "The reset value must be a number from -{limit} to {limit}.",
  "consumers.vts.port": "API port",
  "consumers.vts.reconnecting": "Reconnecting to VTube Studio",
  "consumers.vts.verified":
    "Verification succeeded; connecting to VTube Studio",
  "consumers.vts.reconnect": "Reconnect",
  "consumers.vts.refreshAssets": "Refresh hotkeys and parameters",
  "consumers.vts.refreshFailed": "Refresh failed: {message}",
  "consumers.vts.refreshNeedsConnection": "Connect to VTube Studio first.",
  "consumers.vts.refreshed": "Hotkeys and parameters refreshed",
  "consumers.vts.ruleAdded": "Rule added; save to apply",
  "consumers.vts.ruleCopied": "Rule copied; save to apply",
  "consumers.vts.ruleCopyName": "{name} copy",
  "consumers.vts.ruleDeleteDescription":
    "After deletion, this rule will no longer trigger a hotkey or inject a parameter.",
  "consumers.vts.ruleDeleteTitle": "Delete this VTS rule?",
  "consumers.vts.ruleDeleted": "Rule deleted; save to apply",
  "consumers.vts.ruleDisabled": "Disabled",
  "consumers.vts.ruleNamePlaceholder":
    "For example: gift plays a shy expression",
  "consumers.vts.ruleTest": "Send test",
  "consumers.vts.ruleUpdated": "Rule updated; save to apply",
  "consumers.vts.rulesDescription":
    "Match messages by platform, kind, style and amount. The first matching rule from top to bottom wins and triggers a hotkey or injects a parameter.",
  "consumers.vts.rulesTitle": "Trigger rules",
  "consumers.vts.saveFirst":
    "Save the current changes before verifying or connecting.",
  "consumers.vts.searchHotkeys": "Search hotkey name, type or ID",
  "consumers.vts.searchParameters": "Search parameter name or creator",
  "consumers.vts.sentStatus": "Triggered {count} times",
  "consumers.vts.queuedStatus": "{count} queued",
  "consumers.vts.failedStatus": "{count} failed",
  "consumers.vts.testFailedDetail": "Test failed: {message}",
  "consumers.vts.testNeedsSave": "Save first, then send a test",
  "consumers.vts.testSent": "Test sent",
  "consumers.vts.title": "VTube Studio interaction",
  "consumers.vts.totalRules": "{count} rules",
  "consumers.vts.unnamedRule": "Unnamed rule",
  "consumers.vts.value": "Injected value",
  "consumers.vts.valueHint": "Range: -{limit} to {limit}.",
  "consumers.vts.valueInvalid":
    "The injected value must be a number from -{limit} to {limit}.",
  "consumers.vts.verifiedHint":
    "The current verification belongs only to this instance address and port. To connect another instance, forget the verification first and verify again.",
  "consumers.vts.verifyAndConnect": "Verify and connect",
  "consumers.vts.verifyHint":
    "The default is 127.0.0.1 on port 8001. Save the enable switch and instance address before connecting.",
  "consumers.dglab.title": "Coyote control",
  "consumers.dglab.description":
    "Pair the DG-LAB 4 app, then matched live messages briefly raise a channel's intensity and play the selected waveform.",
  "consumers.dglab.enabled": "Enable Coyote control",
  "consumers.dglab.pairedStatus": "App connections: {count}",
  "consumers.dglab.sentStatus": "Triggered {count} times",
  "consumers.dglab.missedStatus": "Skipped {count} times",
  "consumers.dglab.lastError": "Latest error: {message}",
  "consumers.dglab.pairingTitle": "Pair your phone",
  "consumers.dglab.pairingDescription":
    "In the DG-LAB 4 app, open Socket control and scan the code below.",
  "consumers.dglab.pairingQR": "Pairing QR code",
  "consumers.dglab.copyLink": "Copy pairing link",
  "consumers.dglab.linkCopied": "Copied",
  "consumers.dglab.linkCopySuccess": "Pairing link copied",
  "consumers.dglab.linkCopyFailed":
    "Copy failed. Select and copy the address manually.",
  "consumers.dglab.refresh": "Refresh addresses",
  "consumers.dglab.refreshDevices": "Refresh devices",
  "consumers.dglab.refreshFailed": "Refresh failed: {message}",
  "consumers.dglab.pairingHint":
    "The phone and this computer must be on the same network.",
  "consumers.dglab.pairingLoopbackTitle": "The phone cannot connect yet",
  "consumers.dglab.pairingLoopbackHint":
    "The web server currently listens on this computer only. Set the listen address to 0.0.0.0 in Settings, restart, then reopen the console over the LAN address.",
  "consumers.dglab.pairingHTTPSHint":
    "HTTPS is enabled. The phone must trust the current certificate, or pairing fails. You can also turn HTTPS off temporarily while pairing.",
  "consumers.dglab.pairingCustom": "Custom",
  "consumers.dglab.pairingCustomScheme": "Protocol",
  "consumers.dglab.pairingCustomHost": "IP or domain",
  "consumers.dglab.pairingCustomPort": "Port",
  "consumers.dglab.pairingCustomHostPlaceholder":
    "e.g. 192.168.1.10 or example.com",
  "consumers.dglab.pairingCustomHint":
    "A custom address only changes the pairing link and QR code on this page. It is not saved and resets when the page reloads. Leave the port empty to use the protocol's default port.",
  "consumers.dglab.pairingCustomInvalid":
    "Enter a valid IP or domain. Leave the port empty or enter a value from 1 to 65535.",
  "consumers.dglab.pairingWaiting": "Waiting for the phone…",
  "consumers.dglab.pairingMissing":
    "No pairing address is available. Check the listen address and port.",
  "consumers.dglab.deviceTitle": "Control device",
  "consumers.dglab.deviceAutomatic": "Choose automatically",
  "consumers.dglab.deviceHint":
    "Choosing Automatic uses the first connected Coyote. Selecting several devices triggers all of them.",
  "consumers.dglab.deviceBattery": "Battery {battery}%",
  "consumers.dglab.deviceIntensity": "A {a} / B {b}",
  "consumers.dglab.deviceConnected": "Connected",
  "consumers.dglab.deviceDisconnected": "Not connected",
  "consumers.dglab.deviceUnsupported": "(unsupported)",
  "consumers.dglab.deviceUnsupportedHint":
    "Other DG-LAB devices stay visible here, but this version can only control Coyote devices, so they cannot be used in rules.",
  "consumers.dglab.maxIntensity": "Intensity limit",
  "consumers.dglab.maxIntensityHint":
    "The final output intensity (base intensity in the app plus the temporary boost) never exceeds this value (1–200). A base intensity already above the limit gets no temporary boost, and the app's own comfort limit may be lower.",
  "consumers.dglab.customWaveformTitle": "Available waveforms",
  "consumers.dglab.builtinWaveformTitle": "Built-in waveforms",
  "consumers.dglab.builtinWaveformHint":
    "{count} built-in waveforms; choose one to preview without changing rules.",
  "consumers.dglab.builtinWaveformDialogTitle": "Built-in waveform preview",
  "consumers.dglab.previewWaveformSelect": "Choose a built-in waveform",
  "consumers.dglab.customWaveformHint":
    "Upload a .pulse file exported by the app; its text is saved with the configuration. Each file may be at most 128 KB, with up to 10 sections and 2–10000 shape points per section. All four frequency modes, 1x/2x/4x speed and the rest period are supported. A trigger runs for at most 60 seconds, so later parts are not played.",
  "consumers.dglab.customWaveformHardwareHint":
    "The parsed frames only drive the intensity envelope. Actual intensity, frequency and sensation depend on the hardware and the app.",
  "consumers.dglab.customWaveformEmpty": "Not set",
  "consumers.dglab.customWaveformSet":
    "Set · {sections} sections · {seconds} s",
  "consumers.dglab.customWaveformBroken":
    "Invalid content. Upload the file again.",
  "consumers.dglab.customWaveformUpload": "Upload",
  "consumers.dglab.customWaveformReplace": "Replace",
  "consumers.dglab.customWaveformClear": "Clear",
  "consumers.dglab.customWaveformCleared":
    "Custom waveform {index} cleared. Save to apply.",
  "consumers.dglab.customWaveformClearRules":
    "Custom waveform {index} cleared; {count} rules no longer play a waveform. Save to apply.",
  "consumers.dglab.customWaveformSaved":
    "Custom waveform {index} loaded: {sections} sections, {seconds} s. Save to write it to the configuration.",
  "consumers.dglab.customWaveformInvalid":
    "Cannot parse the .pulse file: {message}",
  "consumers.dglab.customWaveformTooLarge": "File exceeds {limit} KB",
  "consumers.dglab.customWaveformReadFailed":
    "Could not read the file. Try again.",
  "consumers.dglab.customWaveformMissing":
    "The custom waveform used by this rule is no longer set. Choose another waveform.",
  "consumers.dglab.customWaveformPreview": "Preview",
  "consumers.dglab.previewTitle": "Waveform preview",
  "consumers.dglab.previewDescription":
    "The preview is for reference only. Actual intensity, frequency and sensation depend on the hardware and the app.",
  "consumers.dglab.previewLoading": "Parsing waveform…",
  "consumers.dglab.previewEmpty": "This slot has no waveform yet.",
  "consumers.dglab.previewFailed": "Could not parse the waveform: {message}",
  "consumers.dglab.previewPlay": "Play",
  "consumers.dglab.previewPause": "Pause",
  "consumers.dglab.previewSeek": "Playback position",
  "consumers.dglab.previewAmplitude": "Amplitude",
  "consumers.dglab.previewFrequency": "Frequency",
  "consumers.dglab.previewSection": "Section",
  "consumers.dglab.previewRest": "Rest",
  "consumers.dglab.previewFrame": "Frame",
  "consumers.dglab.previewSections": "Sections",
  "consumers.dglab.previewSpeed": "Speed",
  "consumers.dglab.previewDuration": "Preview length",
  "consumers.dglab.previewRestTime": "Rest",
  "consumers.dglab.previewFrames": "Preview frames",
  "consumers.dglab.previewTruncated":
    "This waveform is longer than 60 seconds; the preview and triggers use the first 60 seconds.",
  "consumers.dglab.rulesTitle": "Trigger rules",
  "consumers.dglab.rulesDescription":
    "Filter by platform, type, style, and amount. Each rule chooses its device, channel, waveform and intensity; a match raises the channel intensity temporarily and plays the waveform.",
  "consumers.dglab.connectedDevices": "Connected devices",
  "consumers.dglab.appNumber": "App {index}",
  "consumers.dglab.noDevices": "No devices connected",
  "consumers.dglab.addRule": "Add rule",
  "consumers.dglab.totalRules": "{count} rules",
  "consumers.dglab.empty":
    "No rules yet. Once you add one, matching messages trigger the Coyote device.",
  "consumers.dglab.defaultRuleName": "Gift trigger",
  "consumers.dglab.unnamedRule": "Unnamed rule",
  "consumers.dglab.ruleDisabled": "Disabled",
  "consumers.dglab.ruleTest": "Send test",
  "consumers.dglab.testNeedsSave": "Save first, then send a test",
  "consumers.dglab.testSent": "Test sent",
  "consumers.dglab.testFailedDetail": "Test failed: {message}",
  "consumers.dglab.ruleAdded": "Rule added. Save to apply.",
  "consumers.dglab.ruleUpdated": "Rule updated. Save to apply.",
  "consumers.dglab.ruleDeleted": "Rule deleted. Save to apply.",
  "consumers.dglab.ruleCopied": "Rule copied. Save to apply.",
  "consumers.dglab.ruleCopyName": "{name} copy",
  "consumers.dglab.copyRuleAria": "Copy rule {name}",
  "consumers.dglab.editRuleAria": "Edit rule {name}",
  "consumers.dglab.deleteRuleAria": "Delete rule {name}",
  "consumers.dglab.ruleDeleteTitle": "Delete this control rule?",
  "consumers.dglab.ruleDeleteDescription":
    "The rule stops triggering the Coyote device.",
  "consumers.dglab.dialogTitleNew": "Add control rule",
  "consumers.dglab.dialogTitleEdit": "Edit control rule",
  "consumers.dglab.dialogDescription":
    "A match raises the channel intensity temporarily and plays the selected waveform; both revert when the duration ends.",
  "consumers.dglab.ruleNamePlaceholder": "For example: high-value gifts",
  "consumers.dglab.saveHint": "Saved rules apply immediately.",
  "consumers.dglab.channel": "Channel",
  "consumers.dglab.channelA": "Channel A",
  "consumers.dglab.channelB": "Channel B",
  "consumers.dglab.intensity": "Temporary intensity",
  "consumers.dglab.intensityHint": "0 adds no extra intensity (0–200).",
  "consumers.dglab.duration": "Duration (ms)",
  "consumers.dglab.durationHint":
    "100–60000 ms. The temporary intensity returns to zero when the duration ends.",
  "consumers.dglab.waveform": "Waveform",
  "consumers.dglab.waveformNone": "No waveform",
  "consumers.dglab.waveformSteady": "Shade",
  "consumers.dglab.waveformBreathe": "Breathing",
  "consumers.dglab.waveformTide": "Tide",
  "consumers.dglab.waveformPulse": "Pulse",
  "consumers.dglab.waveformTap": "Tempo tap",
  "consumers.dglab.waveformHeartbeat": "Heartbeat",
  "consumers.dglab.waveformBubble": "Bubble",
  "consumers.dglab.waveformRhythm": "Rhythm",
  "consumers.dglab.waveformWave": "Air Waves",
  "consumers.dglab.waveformClimb": "Climb",
  "consumers.dglab.waveformCustom1": "Custom 1",
  "consumers.dglab.waveformCustom2": "Custom 2",
  "consumers.dglab.waveformCustom3": "Custom 3",
  "consumers.dglab.waveformHint":
    "Use a built-in waveform or a filled slot under Custom waveforms.",
  "consumers.dglab.pulseErrEmpty": "The file is empty.",
  "consumers.dglab.pulseErrSize": "The file exceeds {limit} KB.",
  "consumers.dglab.pulseErrPrefix":
    "The Dungeonlab+pulse: prefix is missing, so this is not a .pulse file exported by the app.",
  "consumers.dglab.pulseErrMeta":
    "The parameters at the start of the file are malformed.",
  "consumers.dglab.pulseErrSpeed":
    "Only 1x, 2x and 4x playback speeds are supported.",
  "consumers.dglab.pulseErrRest":
    "The rest period exceeds the {limit}-second limit.",
  "consumers.dglab.pulseErrSections":
    "The file has more than {limit} sections.",
  "consumers.dglab.pulseErrNoSection": "The file has no enabled sections.",
  "consumers.dglab.pulseErrSection": "Section {section} could not be parsed.",
  "consumers.dglab.pulseErrPoints":
    "Section {section} must have {min}–{max} shape points.",
  "consumers.dglab.pulseErrDuration":
    "The waveform lasts {seconds} seconds, over the {limit}-second limit.",
  "consumers.dglab.summaryChannel": "Channel {channel}",
  "consumers.dglab.summaryIntensity": "Intensity +{intensity}",
  "consumers.dglab.summaryDuration": "{seconds} s",
  "consumers.dglab.actionRequired":
    "Choose a waveform or enter a temporary intensity.",
  "consumers.dglab.intensityInvalid":
    "Temporary intensity must be between 0 and 200.",
  "consumers.dglab.durationInvalid":
    "Duration must be between 100 and 60000 ms.",

  "consumers.webhook.title": "Webhook push",
  "consumers.webhook.description":
    "When a message matches, push the full JSON payload to your service.",
  "consumers.webhook.enabled": "Enable Webhook push",
  "consumers.webhook.timeout": "Request timeout (ms)",
  "consumers.webhook.deliveredStatus": "Delivered {count} times",
  "consumers.webhook.failedStatus": "Failed {count} times",
  "consumers.webhook.queuedStatus": "{count} queued",
  "consumers.webhook.droppedStatus": "{count} skipped",
  "consumers.webhook.lastError": "Latest error: {message}",
  "consumers.webhook.rulesTitle": "Trigger rules",
  "consumers.webhook.rulesDescription":
    "Filter by platform, type, style, and amount, then push matches to the address in the rule.",
  "consumers.webhook.addRule": "Add rule",
  "consumers.webhook.totalRules": "{count} rules",
  "consumers.webhook.empty":
    "No rules yet. Once you add one, matching messages are pushed to the address you enter.",
  "consumers.webhook.defaultRuleName": "Gift push",
  "consumers.webhook.unnamedRule": "Unnamed rule",
  "consumers.webhook.url": "Push address",
  "consumers.webhook.urlPlaceholder": "https://example.com/live-rechat",
  "consumers.webhook.urlHint":
    "An http:// or https:// address that accepts POST.",
  "consumers.webhook.urlRequired": "Enter the push address",
  "consumers.webhook.urlInvalid":
    "The address must start with http:// or https://.",
  "consumers.webhook.payloadNote":
    "The JSON contains the rule ID, send time, and full message.",
  "consumers.webhook.dialogTitleNew": "Add push rule",
  "consumers.webhook.dialogTitleEdit": "Edit push rule",
  "consumers.webhook.dialogDescription":
    "On a match, send the full message as JSON to the specified address.",
  "consumers.webhook.ruleNamePlaceholder":
    "For example: Push high-value gifts to my service",
  "consumers.webhook.ruleTest": "Send test",
  "consumers.webhook.testSent": "Test delivered",
  "consumers.webhook.testFailedDetail": "Test failed: {message}",
  "consumers.webhook.testNeedsSave": "Save first, then send a test",
  "consumers.webhook.ruleAdded": "Rule added. It takes effect after saving",
  "consumers.webhook.ruleUpdated": "Rule updated. It takes effect after saving",
  "consumers.webhook.ruleDeleted": "Rule deleted. It takes effect after saving",
  "consumers.webhook.ruleCopied": "Rule copied. It takes effect after saving",
  "consumers.webhook.ruleCopyName": "{name} copy",
  "consumers.webhook.copyRuleAria": "Copy rule {name}",
  "consumers.webhook.editRuleAria": "Edit rule {name}",
  "consumers.webhook.deleteRuleAria": "Delete rule {name}",
  "consumers.webhook.ruleDisabled": "Disabled",
  "consumers.webhook.ruleDeleteTitle": "Delete this push rule?",
  "consumers.webhook.ruleDeleteDescription":
    "After deletion, messages are no longer pushed to this address.",
  "consumers.webhook.saveHint": "Takes effect after saving.",

  "settings.title": "Settings",
  "settings.description":
    "Manage runtime, connection, browser automation, and diagnostic information. Items marked “Restart required” apply only after a restart.",
  "settings.generalTitle": "Runtime settings",
  "settings.gifts": "Gift list",
  "settings.giftsHint":
    "Updated as needed at startup and refreshed after 24 hours.",
  "settings.refreshGifts": "Refresh gift list",
  "settings.giftsRefreshing": "Refreshing gifts…",
  "settings.giftsRefreshed": "Gift list updated",
  "settings.giftsRefreshPartial":
    "Some platforms could not refresh their gift lists: {message}",
  "settings.giftsRefreshFailed": "Could not refresh the gift list: {message}",
  "settings.themeTitle": "App theme",
  "settings.themeHint": "Auto: follows the browser light or dark setting.",
  "settings.languageTitle": "Interface language",
  "settings.languageHint":
    "The interface updates immediately; the choice is written to the configuration file on save, and the terminal startup message applies on the next start.",
  "settings.logTitle": "Logs",
  "settings.logLevel": "Log level",
  "settings.logLevelHint":
    "“Debug” records more detail; “Info” records runtime status and page access.",
  "settings.logLevelDebug": "Debug",
  "settings.logLevelInfo": "Info",
  "settings.logLevelWarn": "Warning",
  "settings.logLevelError": "Error",
  "settings.logOutput": "Log output",
  "settings.logOutputFile": "Console and file",
  "settings.logOutputStdout": "Console only",
  "settings.logOutputHint":
    "“Console and file” writes to the log folder; “Console only” creates no file.",
  "settings.logDir": "Log folder",
  "settings.logDirPlaceholder": "Default: program folder/logs",
  "settings.logDirHint": "Relative paths are based on the program folder.",
  "settings.logMax": "Log size limit (MB)",
  "settings.logMaxHint":
    "The oldest logs are removed when the limit is exceeded.",
  "settings.connectionTitle": "Connection settings",
  "settings.connectionHint":
    "Control console access, HTTPS, and the trusted reverse proxy.",
  "settings.host": "Web listen address",
  "settings.hostHint":
    "127.0.0.1 allows this machine only; 0.0.0.0 lets other devices connect.",
  "settings.firewallFix": "Fix connection settings",
  "settings.firewallFixing": "Waiting for administrator approval…",
  "settings.firewallFixed":
    "Temporarily allowed TCP port {port}; the rule expires when the app exits or the system restarts",
  "settings.firewallCancelled":
    "Administrator permission was not granted. Try again and allow the prompt.",
  "settings.firewallLocalOnly": "Run this on the computer that runs the app.",
  "settings.firewallLoopback":
    "First change the web listen address to 0.0.0.0 or a LAN address, save, restart, then try again.",
  "settings.firewallUnsupported":
    "This system does not support temporary firewall rules. Allow the port in the system firewall manually.",
  "settings.firewallFixFailed": "Firewall setup did not complete: {message}",
  "settings.port": "Web port",
  "settings.httpsTitle": "HTTPS",
  "settings.httpsEnabled": "Enable HTTPS",
  "settings.httpsHint":
    "When on, both the console and the overlay use https addresses.",
  "settings.httpsMissing":
    "Import a certificate and private key before enabling HTTPS.",
  "settings.certTitle": "Certificate and private key",
  "settings.certLabel": "Certificate (public key)",
  "settings.keyLabel": "Private key",
  "settings.certChoose": "Choose file",
  "settings.certImported": "Imported, contents hidden",
  "settings.certNotImported": "Not imported",
  "settings.certClear": "Clear certificate",
  "settings.certHint":
    "Choose an unencrypted PEM certificate and private key; they are stored only on this machine.",
  "settings.certFileHint":
    "If you already have certificate files, you can also specify them with a startup argument or environment variable.",
  "settings.certExternalHint":
    "The certificate and private key come from a startup argument or environment variable, so importing on this page is disabled.",
  "settings.certReadFailed": "Could not read the file: {message}",
  "settings.certTooLarge":
    "The file must be 512 KB or smaller. Choose another file.",
  "settings.certInvalid":
    "The certificate is not a valid PEM file. Choose another file.",
  "settings.keyInvalid":
    "The private key is not a valid PEM file. Choose another file.",
  "settings.certImportedHint":
    "Imported; takes effect after saving and restarting.",
  "settings.certCleared": "Cleared; takes effect after saving and restarting.",
  "settings.proxyTitle": "Trusted reverse proxy",
  "settings.trustedProxies": "Proxy addresses or IP ranges",
  "settings.trustedProxiesPlaceholder": "127.0.0.1, 10.0.0.0/8",
  "settings.trustedProxiesHint":
    "Access logs for these proxies record the real visitor address; separate multiple entries with commas.",
  "settings.trustedProxiesNote":
    "The visitor address is used only for logs and does not affect access.",
  "settings.browserAutomationTitle": "Browser automation",
  "settings.browserExecutable": "Browser program",
  "settings.browserExecutableHint":
    "Leave blank to try the default browser, Chrome, and Edge; Firefox and its derivatives cannot read login information automatically.",
  "settings.browserAutomationDescription":
    "Logging in opens a separate window and saves automatically when done, without affecting your everyday browser.",
  "settings.loginTimeout": "Login wait (s)",
  "settings.loginTimeoutHint": "You can retry after a timeout.",
  "settings.diagnosticsTitle": "System diagnostics",
  "settings.diagnosticsDescription":
    "If connections or performance are abnormal, copy this information and include it with your report.",
  "settings.diagnostics.version": "App version",
  "settings.diagnostics.commit": "Commit",
  "settings.diagnostics.buildTime": "Build time",
  "settings.diagnostics.go": "Compiled with Go",
  "settings.diagnostics.system": "System",
  "settings.diagnostics.uptime": "Uptime",
  "settings.diagnostics.host": "Listen address",
  "settings.diagnostics.sources": "Connected platforms",
  "settings.diagnostics.engine": "Messages processed",
  "settings.diagnostics.dropped": "Messages dropped",
  "settings.diagnostics.present": "Present viewers kept",
  "settings.diagnostics.webClients": "Overlay clients",
  "settings.diagnostics.oscSent": "OSC sent",
  "settings.diagnostics.webhookSent": "Webhook delivered",
  "settings.diagnostics.mappings": "Message styles",
  "settings.diagnostics.dbSize": "Database size",
  "settings.diagnostics.goroutines": "Goroutine count",
  "settings.diagnostics.memory": "Memory usage",
  "settings.diagnostics.memoryValue": "{value} MB",
  "settings.diagnostics.avatarCache": "Cached avatars",
  "settings.diagnostics.failed": "Could not read diagnostics",
  "settings.restartBadge": "Restart required",
  "settings.browserExecutablePlaceholder":
    "Enter the full path to the browser program",
  "settings.generalHint": "Changes how the app runs.",
  "settings.diagnostics.bytesMB": "{value} MB",
  "settings.diagnostics.bytesKB": "{value} KB",
  "settings.diagnostics.refreshHint":
    "If connections are abnormal, refresh first, then send the diagnostics to the maintainer.",
  "settings.diagnostics.refresh": "Refresh diagnostics",
  "settings.diagnostics.pathsTitle": "File locations",
  "settings.diagnostics.pathsHint":
    "Follow the folder containing the app by default.",
  "settings.diagnostics.pathsFile": "File",
  "settings.diagnostics.pathsLocation": "Location",
  "settings.diagnostics.pathsConfig": "Configuration file",
  "settings.diagnostics.pathsData": "Data folder",
  "settings.diagnostics.pathsDatabase": "Database",
  "settings.diagnostics.pathsExecutable": "App location",
  "settings.diagnostics.pathsOverrideHint":
    "These items are set by an environment variable or the command line: {items}. Changes in the interface apply on the next start.",
  "settings.diagnostics.pathsNoOverrides": "No startup argument overrides.",
  "settings.update.checking": "Checking for updates…",
  "settings.update.upToDate": "Up to date",
  "settings.update.available": "New version available: v{version}",
  "settings.update.failed": "Could not check. Try again later",
  "settings.update.refresh": "Refresh",
  "settings.update.download": "Go to download",
  "settings.update.refreshFailed": "Could not check for updates: {message}",

  "toast.saved": "Configuration saved",
  "toast.saveFailed": "Could not save: {message}",
  "toast.loginSuccess": "Logged in",
  "toast.loginFailed": "Login not completed: {message}",
  "toast.loginPending":
    "Finish logging in using the browser window that opened…",
  "toast.companionOpened":
    "Live Companion opened. New messages are received once it connects",
  "toast.companionOpening": "Opening Live Companion…",
  "toast.sourceRestarted": "Reconnecting to live platforms",
  "toast.actionFailed": "Action failed: {message}",
  "toast.undo": "Undo",
  "toast.undone": "Undone",
  "toast.undoFailed": "Could not undo: {message}",
  "toast.undoneLocal": "Undone; save to apply",

  "overlay.disabled": "Web overlay is off",
  "overlay.disabledHint":
    "Turn it on under “Display & interaction” in the console.",
  "overlay.disconnected": "Disconnected, reconnecting…",
  "overlay.connecting": "Connecting to chat…",
  "overlay.empty": "Waiting for the first message…",
  "overlay.presentTitle": "Present",
  "overlay.metric.online": "Online",
  "overlay.metric.watching": "Watching",
  "overlay.metric.heat": "Heat",
  "overlay.highlightTitle": "Highlighted messages",
  "overlay.highlightEmpty": "Waiting for highlighted messages…",
  "overlay.streamAria": "Chat stream",
  "overlay.currency.amount": "¥{amount}",
  "overlay.morePresent": "+{count}",

  "transfer.button": "Import/Export",
  "transfer.title": "Import/Export",
  "transfer.description":
    "Current list: {scope}. The file records where it was exported; only files from the same list can be imported here.",
  "transfer.exportTitle": "Export",
  "transfer.exportDescription": "Export every item in this list.",
  "transfer.exportButton": "Export JSON",
  "transfer.exporting": "Exporting…",
  "transfer.exportSuccess": "Settings exported",
  "transfer.exportFailed": "Could not export settings",
  "transfer.importTitle": "Import",
  "transfer.importDescription":
    "Choose or drop a JSON file exported from the same list. You can drop it here.",
  "transfer.dropHere": "Drop a JSON file here",
  "transfer.dropHint": "or click to choose a file",
  "transfer.dropOverlay": "Release to import the JSON file",
  "transfer.fileTooLarge": "The file is larger than 16 MB.",
  "transfer.invalidFile":
    "Could not read this file. Choose a JSON file exported by this app.",
  "transfer.formatUnsupported": "This export format version is not supported.",
  "transfer.scopeMismatch":
    "This file was exported from {fileScope} and cannot be imported into {expectedScope}.",
  "transfer.structureInvalid":
    "The file structure is not valid. Choose an export from the matching list.",
  "transfer.exportedAt": "Exported at: {time}",
  "transfer.versionInfo": "Exported from {version} · {channel}",
  "transfer.versionMismatch":
    "The file was exported from {fileVersion} ({fileChannel}), but this app is {currentVersion} ({currentChannel}). The version or update channel differs, so check compatibility before importing.",
  "transfer.itemsStyles": "Message styles",
  "transfer.itemsRules": "Rules",
  "transfer.noItems": "The file contains no items to import.",
  "transfer.unsavedWarning":
    "Importing appends to the current configuration and keeps unsaved changes; it takes effect after you save.",
  "transfer.mappingHint":
    "Styles with the same ID update their name, color, and message template. Other styles are added; existing styles are not deleted.",
  "transfer.ruleHint":
    "Imported rules are appended to the end of the list with new rule IDs. Existing rules are not modified and take effect after you save.",
  "transfer.confirmTitle": "Confirm import",
  "transfer.confirmDescriptionStyles":
    "Review the import. It is saved to this computer immediately, and no existing items are deleted.",
  "transfer.confirmDescriptionRules":
    "Review the import. The rules are applied to this page and take effect after you save; no existing rules are deleted.",
  "transfer.confirmButton": "Import",
  "transfer.back": "Back",
  "transfer.importing": "Importing…",
  "transfer.importedStyles": "Imported {count} message styles",
  "transfer.importedRules": "Imported {count} rules; save to apply",
  "transfer.importFailed": "Could not import: {message}",
  "transfer.scope.styles": "Message styles",
  "transfer.scope.highlight": "Highlight rules",
  "transfer.scope.osc": "VRChat interaction rules",
  "transfer.scope.vts": "VTS interaction rules",
  "transfer.scope.dglab": "Coyote control rules",
  "transfer.scope.webhook": "Webhook rules",

  "validation.numberNotNegative": "{field} cannot be negative",
  "validation.name": "Enter a name",
  "validation.nameLong": "Names can be up to 100 characters",
  "validation.template": "Enter a message template",
  "validation.templateLong": "Message templates can be up to 500 characters",
  "validation.mappingColor": "Colors must use the #RRGGBB format",
  "validation.amount":
    "Amounts cannot be negative, and the maximum cannot be lower than the minimum",
  "validation.param": "Enter a parameter name",
  "validation.amountFlow":
    "The maximum amount cannot be lower than the minimum amount",
  "validation.paramName":
    "Use letters, digits, underscores, dots, or non-ASCII characters (support may be incomplete).",
} satisfies Record<MessageKey, string>;
