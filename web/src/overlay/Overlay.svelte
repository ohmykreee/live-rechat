<script lang="ts">
  import { onMount } from "svelte";
  import { fly } from "svelte/transition";
  import type { Component } from "svelte";
  import Gift from "@lucide/svelte/icons/gift";
  import Heart from "@lucide/svelte/icons/heart";
  import LoaderCircle from "@lucide/svelte/icons/loader-circle";
  import LogIn from "@lucide/svelte/icons/log-in";
  import MessageCircle from "@lucide/svelte/icons/message-circle";
  import Pin from "@lucide/svelte/icons/pin";
  import Crown from "@lucide/svelte/icons/crown";
  import Sparkles from "@lucide/svelte/icons/sparkles";
  import Users from "@lucide/svelte/icons/users";
  import WifiOff from "@lucide/svelte/icons/wifi-off";
  import { setLanguage, t } from "$lib/i18n";
  import { projectURL } from "$lib/project";
  import PlatformIcon from "$lib/components/platform-icon.svelte";
  import type {
    ChatMessage,
    Kind,
    OverlayConfig,
    Platform,
    Present,
    RoomStats,
  } from "$lib/types";
  import { clockTime, initials } from "$lib/utils";
  import { avatarImage } from "./avatar";
  import MessageAvatar from "./MessageAvatar.svelte";

  const defaultConfig: OverlayConfig = {
    enabled: true,
    language: "en",
    theme: "auto",
    show_present: true,
    font_size: 18,
    animation: true,
    compact: false,
    max_messages: 60,
    highlight_enabled: false,
    highlight_history: 5,
    css_override: "",
  };

  const kindIcons: Record<
    Kind,
    Component<{ class?: string; strokeWidth?: number | string }>
  > = {
    message: MessageCircle,
    paid_top: Pin,
    gift: Gift,
    interaction: Heart,
    membership: Crown,
    enter: LogIn,
  };

  let config = $state<OverlayConfig>({ ...defaultConfig });
  let messages = $state<ChatMessage[]>([]);
  let highlights = $state<ChatMessage[]>([]);
  let present = $state<Present[]>([]);
  let stats = $state<RoomStats[]>([]);
  let messageStack = $state<HTMLDivElement>();
  let highlightStack = $state<HTMLDivElement>();
  let stickMessages = true;
  let stickHighlights = true;
  let systemDark = $state(
    window.matchMedia("(prefers-color-scheme: dark)").matches,
  );
  let connection = $state<"connecting" | "open" | "closed">("connecting");
  const heartbeatInterval = 20000;
  const heartbeatTimeout = 10000;
  const retryBaseDelay = 1200;
  const retryMaxDelay = 10000;
  const repositoryLabel = projectURL.replace(/^https?:\/\//, "");

  // The console can add these query parameters to an overlay address for a
  // one-off variant of the page. They are read from the address only and never
  // saved, so the stored configuration stays unchanged.
  const overlayQuery = new URLSearchParams(window.location.search);
  const hideHighlight = overlayQuery.has("hide_highlight");
  const hidePresent = overlayQuery.has("hide_present");
  const showInfo = overlayQuery.has("show_info");

  let socket: WebSocket | null = null;
  let reconnectTimer: number | undefined;
  let heartbeatTimer: number | undefined;
  let ackTimer: number | undefined;
  let stopped = false;
  let retryDelay = retryBaseDelay;
  let overrideStyle: HTMLStyleElement | null = null;

  const visiblePresent = $derived(present.slice(0, 16));
  const extraPresent = $derived(
    Math.max(0, present.length - visiblePresent.length),
  );
  const showStatus = $derived(connection !== "open");
  const darkTheme = $derived(
    config.theme === "dark" || (config.theme === "auto" && systemDark),
  );

  function appendMessage(message: ChatMessage): void {
    const next = [...messages, message];
    const limit = Math.max(1, config.max_messages || 60);
    messages = next.length > limit ? next.slice(next.length - limit) : next;
  }

  function trimHighlights(items: ChatMessage[]): ChatMessage[] {
    const limit = Math.max(1, config.highlight_history || 5);
    return items.length > limit ? items.slice(items.length - limit) : items;
  }

  function appendHighlight(message: ChatMessage): void {
    highlights = trimHighlights([...highlights, message]);
  }

  function nearBottom(element: HTMLDivElement): boolean {
    return element.scrollHeight - element.scrollTop - element.clientHeight < 32;
  }

  function onMessagesScroll(): void {
    if (messageStack) stickMessages = nearBottom(messageStack);
  }

  function onHighlightsScroll(): void {
    if (highlightStack) stickHighlights = nearBottom(highlightStack);
  }

  $effect(() => {
    void messages;
    if (messageStack && stickMessages)
      messageStack.scrollTop = messageStack.scrollHeight;
  });

  $effect(() => {
    void highlights;
    if (highlightStack && stickHighlights)
      highlightStack.scrollTop = highlightStack.scrollHeight;
  });

  function handlePayload(raw: string): void {
    let payload: {
      type?: string;
      config?: OverlayConfig;
      messages?: ChatMessage[];
      present?: Present[];
      stats?: RoomStats[];
      highlights?: ChatMessage[];
      message?: ChatMessage;
      reset?: boolean;
      highlight_reset?: boolean;
    };
    try {
      payload = JSON.parse(raw);
    } catch {
      return;
    }
    if (payload.type === "snapshot") {
      config = { ...defaultConfig, ...(payload.config ?? {}) };
      if (config.language) setLanguage(config.language);
      messages = payload.messages ?? [];
      highlights = trimHighlights(payload.highlights ?? []);
      present = payload.present ?? [];
      stats = payload.stats ?? [];
      stickMessages = true;
      stickHighlights = true;
    } else if (payload.type === "message" && payload.message) {
      appendMessage(payload.message);
    } else if (payload.type === "highlight" && payload.message) {
      appendHighlight(payload.message);
    } else if (payload.type === "presence") {
      present = payload.present ?? [];
      stats = payload.stats ?? [];
    } else if (payload.type === "config") {
      config = { ...defaultConfig, ...(payload.config ?? {}) };
      if (config.language) setLanguage(config.language);
      if (payload.reset) {
        messages = [];
        stickMessages = true;
      }
      if (payload.highlight_reset) {
        highlights = [];
        stickHighlights = true;
      }
      highlights = trimHighlights(highlights);
      if (payload.present) present = payload.present;
      if (payload.stats) stats = payload.stats;
      if (messages.length > config.max_messages) {
        messages = messages.slice(messages.length - config.max_messages);
      }
    }
  }

  function detachSocket(): void {
    stopHeartbeat();
    const current = socket;
    socket = null;
    if (!current) return;
    current.onopen = null;
    current.onmessage = null;
    current.onerror = null;
    current.onclose = null;
    try {
      current.close();
    } catch {
      // already closed
    }
  }

  function connect(): void {
    if (stopped) return;
    detachSocket();
    connection = "connecting";
    const protocol = window.location.protocol === "https:" ? "wss:" : "ws:";
    let next: WebSocket;
    try {
      next = new WebSocket(`${protocol}//${window.location.host}/overlay/ws`);
    } catch {
      connection = "closed";
      scheduleReconnect();
      return;
    }
    socket = next;
    next.onopen = () => {
      if (socket !== next) return;
      connection = "open";
      retryDelay = retryBaseDelay;
      startHeartbeat();
    };
    next.onmessage = (event) => {
      if (socket !== next || typeof event.data !== "string") return;
      // Any frame proves the server is alive; a heartbeat is answered with pong.
      window.clearTimeout(ackTimer);
      ackTimer = undefined;
      handlePayload(event.data);
    };
    next.onerror = () => {
      if (socket === next) connection = "closed";
    };
    next.onclose = () => {
      if (socket !== next) return;
      detachSocket();
      if (stopped) return;
      connection = "closed";
      scheduleReconnect();
    };
  }

  function startHeartbeat(): void {
    stopHeartbeat();
    sendHeartbeat();
    heartbeatTimer = window.setInterval(sendHeartbeat, heartbeatInterval);
  }

  function stopHeartbeat(): void {
    window.clearInterval(heartbeatTimer);
    window.clearTimeout(ackTimer);
    heartbeatTimer = undefined;
    ackTimer = undefined;
  }

  function sendHeartbeat(): void {
    const current = socket;
    if (!current || current.readyState !== WebSocket.OPEN) return;
    try {
      current.send(JSON.stringify({ type: "ping" }));
    } catch {
      heartbeatExpired();
      return;
    }
    window.clearTimeout(ackTimer);
    ackTimer = window.setTimeout(heartbeatExpired, heartbeatTimeout);
  }

  // A dead server leaves the socket "open" without any close event, so the
  // heartbeat is the only reliable signal. Reconnect right away: the new
  // connection receives a full snapshot, which refreshes the overlay.
  function heartbeatExpired(): void {
    if (stopped) return;
    detachSocket();
    window.clearTimeout(reconnectTimer);
    retryDelay = retryBaseDelay;
    connect();
  }

  function scheduleReconnect(): void {
    window.clearTimeout(reconnectTimer);
    reconnectTimer = window.setTimeout(() => {
      retryDelay = Math.min(retryDelay * 1.6, retryMaxDelay);
      connect();
    }, retryDelay);
  }

  function platformLabel(platform: Platform): string {
    return t(`platform.${platform}`);
  }

  function mappingTag(message: ChatMessage): string {
    return message.mapping?.name || platformLabel(message.platform);
  }

  function metricLabel(metric?: string): string {
    if (metric === "watching") return t("overlay.metric.watching");
    if (metric === "heat") return t("overlay.metric.heat");
    return t("overlay.metric.online");
  }

  function statValue(stat: RoomStats): string {
    const text = stat.text?.trim();
    if (text) return text;
    if (typeof stat.online === "number" && stat.online > 0)
      return stat.online.toLocaleString("zh-CN");
    return "—";
  }

  function bodyText(message: ChatMessage): string {
    if (message.kind === "message") return message.content || message.text;
    const name = message.user.name?.trim();
    let text = message.text?.trim() || message.content || "";
    if (name && text.startsWith(name)) {
      text = text.slice(name.length).replace(/^[\s：:·,，-]+/, "");
    }
    return text || message.content || mappingTag(message);
  }

  function colorOf(message: ChatMessage): string {
    return /^#[0-9a-fA-F]{6}$/.test(message.color) ? message.color : "#E5E7EB";
  }

  function isSpecial(message: ChatMessage): boolean {
    return message.kind !== "message";
  }

  // The override is stored as text and never parsed as HTML. The backend
  // already removes markup; the style element is appended last so equal
  // specificity rules win over the built-in overlay stylesheet.
  function applyCSSOverride(raw?: string): void {
    const css = (raw ?? "").trim();
    if (!css) {
      overrideStyle?.remove();
      overrideStyle = null;
      return;
    }
    if (!overrideStyle) {
      overrideStyle = document.createElement("style");
      overrideStyle.id = "lr-css-override";
      document.head.appendChild(overrideStyle);
    }
    if (overrideStyle.textContent !== css) overrideStyle.textContent = css;
  }

  $effect(() => {
    applyCSSOverride(config.css_override);
  });

  $effect(() => {
    document.documentElement.classList.toggle("dark", darkTheme);
    document.documentElement.style.colorScheme = darkTheme ? "dark" : "light";
  });

  onMount(() => {
    const media = window.matchMedia("(prefers-color-scheme: dark)");
    systemDark = media.matches;
    const onSchemeChange = (event: MediaQueryListEvent) => {
      systemDark = event.matches;
    };
    media.addEventListener("change", onSchemeChange);
    document.title = `${t("app.name")} · ${t("app.overlay")}`;
    connect();
    return () => {
      stopped = true;
      window.clearTimeout(reconnectTimer);
      detachSocket();
      overrideStyle?.remove();
      media.removeEventListener("change", onSchemeChange);
    };
  });
</script>

<svelte:head>
  <title>{t("app.name")} · {t("app.overlay")}</title>
</svelte:head>

<main
  class="lr-overlay {darkTheme ? 'lr-theme-dark' : 'lr-theme-light'}"
  style={`--lr-font-size: ${config.font_size}px;`}
>
  {#if config.show_present && !hidePresent && (stats.length > 0 || visiblePresent.length > 0)}
    <header class="lr-present-bar">
      {#if stats.length > 0}
        <div class="lr-present-stats" aria-label={t("overlay.presentTitle")}>
          {#each stats as stat (stat.platform)}
            <span class="lr-stat-pill">
              {#if stat.platform === "bilibili" || stat.platform === "kuaishou" || stat.platform === "youtube" || stat.platform === "twitch"}
                <PlatformIcon
                  platform={stat.platform}
                  class="lr-icon size-3 opacity-60"
                />
              {:else}
                <Users class="lr-icon size-3 opacity-60" />
              {/if}
              <span class="lr-stat-platform">
                {platformLabel(stat.platform)}
              </span>
              <span class="lr-stat-metric">{metricLabel(stat.metric)}</span>
              <span class="lr-stat-value">{statValue(stat)}</span>
            </span>
          {/each}
        </div>
      {:else}
        <div class="lr-present-title">
          <Users class="lr-icon size-3.5" />
          <span class="lr-present-label">{t("overlay.presentTitle")}</span>
        </div>
      {/if}
      <div class="lr-present-scroll">
        {#each visiblePresent as person, index (person.platform + ":" + (person.user.id || person.user.name) + ":" + index)}
          <div
            class="lr-present-chip"
            style={`--lr-accent: ${person.color || "#E5E7EB"};`}
          >
            <span class="lr-present-avatar">
              <span class="lr-present-avatar-initials">
                {initials(person.user.name)}
              </span>
              {#if person.user.avatar}
                <span
                  class="lr-present-avatar-image"
                  style={avatarImage(person.user.avatar)}
                ></span>
              {/if}
            </span>
            <span class="lr-present-name">{person.user.name}</span>
            {#if person.label && person.label !== person.user.name && person.label.length <= 18}
              <span class="lr-present-role">{person.label}</span>
            {/if}
          </div>
        {/each}
        {#if extraPresent > 0}
          <div class="lr-present-chip lr-present-more">
            {t("overlay.morePresent", { count: extraPresent })}
          </div>
        {/if}
      </div>
    </header>
  {/if}

  <div class="lr-stage">
    {#if !config.enabled}
      <div class="lr-state-card">
        <img
          class="lr-info-icon"
          src="/overlay/favicon.svg"
          alt=""
          width="28"
          height="28"
        />
        <span class="lr-state-title text-[15px] font-medium text-white/85">
          {t("overlay.disabled")}
        </span>
        <span class="lr-state-hint text-[12px] text-white/38">
          {t("overlay.disabledHint")}
        </span>
      </div>
    {:else}
      <div class="lr-columns">
        <div class="lr-stream" aria-label={t("overlay.streamAria")}>
          {#if messages.length === 0 && connection === "open"}
            <div class="lr-empty-notice lr-sr-only" aria-live="polite">
              {t("overlay.empty")}
            </div>
          {/if}

          {#if messages.length > 0}
            <div
              class="lr-message-stack"
              bind:this={messageStack}
              onscroll={onMessagesScroll}
              aria-live="polite"
            >
              <div
                class="lr-message-stack-inner {config.compact
                  ? 'lr-compact'
                  : ''}"
              >
                {#each messages as message (message.id)}
                  {@const Icon = kindIcons[message.kind] ?? MessageCircle}
                  {@const color = colorOf(message)}
                  {@const clock = clockTime(message.time)}
                  {#if isSpecial(message)}
                    <article
                      class="lr-message-card lr-kind-{message.kind} lr-platform-{message.platform}"
                      in:fly={{ y: 10, duration: config.animation ? 260 : 0 }}
                      style={`--lr-accent: ${color};`}
                    >
                      <MessageAvatar src={message.user.avatar} />
                      <div class="lr-event-icon">
                        <Icon class="lr-icon size-4" strokeWidth={2} />
                      </div>
                      <div class="lr-message-main">
                        <div class="lr-message-heading">
                          {#if clock}
                            <time
                              class="lr-message-time"
                              datetime={message.time}
                            >
                              {clock}
                            </time>
                          {/if}
                          <span class="lr-user-name">{message.user.name}</span>
                          {#if message.user.role_label}
                            <span class="lr-role-tag">
                              {message.user.role_label}
                            </span>
                          {/if}
                          <span class="lr-mapping-tag">
                            {mappingTag(message)}
                          </span>
                          {#if message.amount && message.amount > 0}
                            <span class="lr-amount-tag">
                              {t("overlay.currency.amount", {
                                amount: message.amount.toFixed(
                                  message.amount % 1 === 0 ? 0 : 2,
                                ),
                              })}
                            </span>
                          {/if}
                        </div>
                        <p class="lr-message-text">{bodyText(message)}</p>
                      </div>
                    </article>
                  {:else}
                    <article
                      class="lr-chat-line lr-kind-{message.kind} lr-platform-{message.platform}"
                      in:fly={{ y: 10, duration: config.animation ? 260 : 0 }}
                      style={`--lr-accent: ${color};`}
                    >
                      <span class="lr-chat-glow"></span>
                      <MessageAvatar src={message.user.avatar} />
                      <div class="lr-chat-body">
                        <div class="lr-chat-meta">
                          {#if clock}
                            <time class="lr-chat-time" datetime={message.time}>
                              {clock}
                            </time>
                          {/if}
                          <span class="lr-chat-name">{message.user.name}</span>
                          {#if message.user.role_label}
                            <span class="lr-chat-role">
                              {message.user.role_label}
                            </span>
                          {/if}
                          <span class="lr-chat-platform">
                            {platformLabel(message.platform)}
                          </span>
                        </div>
                        <p class="lr-chat-text">{bodyText(message)}</p>
                      </div>
                    </article>
                  {/if}
                {/each}
              </div>
            </div>
          {/if}
        </div>

        {#if config.highlight_enabled && !hideHighlight}
          <aside
            class="lr-highlight-panel"
            aria-label={t("overlay.highlightTitle")}
          >
            <header class="lr-highlight-head">
              <span class="lr-highlight-title">
                <Sparkles class="lr-icon size-3.5" />
                {t("overlay.highlightTitle")}
              </span>
              <span class="lr-highlight-count">{highlights.length}</span>
            </header>

            {#if highlights.length === 0}
              <div class="lr-highlight-empty">
                <Sparkles class="lr-icon size-4" />
                <span class="lr-highlight-empty-label">
                  {t("overlay.highlightEmpty")}
                </span>
              </div>
            {:else}
              <div
                class="lr-highlight-stack"
                bind:this={highlightStack}
                onscroll={onHighlightsScroll}
                aria-live="polite"
              >
                <div class="lr-highlight-stack-inner">
                  {#each highlights as message (message.id)}
                    {@const Icon = kindIcons[message.kind] ?? MessageCircle}
                    {@const color = colorOf(message)}
                    {@const clock = clockTime(message.time)}
                    <article
                      class="lr-highlight-card lr-kind-{message.kind} lr-platform-{message.platform}"
                      in:fly={{ y: 10, duration: config.animation ? 260 : 0 }}
                      style={`--lr-accent: ${color};`}
                    >
                      <MessageAvatar src={message.user.avatar} />
                      <div class="lr-event-icon">
                        <Icon class="lr-icon size-4" strokeWidth={2} />
                      </div>
                      <div class="lr-message-main">
                        <div class="lr-message-heading">
                          {#if clock}
                            <time
                              class="lr-message-time"
                              datetime={message.time}
                            >
                              {clock}
                            </time>
                          {/if}
                          <span class="lr-user-name">{message.user.name}</span>
                          {#if message.user.role_label}
                            <span class="lr-role-tag">
                              {message.user.role_label}
                            </span>
                          {/if}
                          <span class="lr-mapping-tag">
                            {mappingTag(message)}
                          </span>
                          {#if message.amount && message.amount > 0}
                            <span class="lr-amount-tag">
                              {t("overlay.currency.amount", {
                                amount: message.amount.toFixed(
                                  message.amount % 1 === 0 ? 0 : 2,
                                ),
                              })}
                            </span>
                          {/if}
                        </div>
                        <p class="lr-message-text">{bodyText(message)}</p>
                      </div>
                    </article>
                  {/each}
                </div>
              </div>
            {/if}
          </aside>
        {/if}
      </div>
    {/if}
  </div>

  {#if showStatus}
    <div
      class="lr-status-pill {connection === 'closed' ? 'lr-status-error' : ''}"
    >
      {#if connection === "connecting"}
        <LoaderCircle class="lr-icon size-3.5 animate-spin" />
        <span class="lr-status-text">{t("overlay.connecting")}</span>
      {:else}
        <WifiOff class="lr-icon size-3.5" />
        <span class="lr-status-text">{t("overlay.disconnected")}</span>
      {/if}
    </div>
  {/if}

  {#if showInfo}
    <footer class="lr-info-bar">
      <img
        class="lr-info-icon"
        src="/overlay/favicon.svg"
        alt=""
        width="28"
        height="28"
      />
      <div class="lr-info-text">
        <span class="lr-info-powered">powered by ReChat</span>
        <a
          class="lr-info-link"
          href={projectURL}
          target="_blank"
          rel="noreferrer noopener"
        >
          {repositoryLabel}
        </a>
      </div>
    </footer>
  {/if}
</main>
