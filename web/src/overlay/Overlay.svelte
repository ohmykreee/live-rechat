<script lang="ts">
  import { onMount } from 'svelte';
  import { fly } from 'svelte/transition';
  import type { Component } from 'svelte';
  import Gift from '@lucide/svelte/icons/gift';
  import Heart from '@lucide/svelte/icons/heart';
  import LoaderCircle from '@lucide/svelte/icons/loader-circle';
  import LogIn from '@lucide/svelte/icons/log-in';
  import MessageCircle from '@lucide/svelte/icons/message-circle';
  import Pin from '@lucide/svelte/icons/pin';
  import Crown from '@lucide/svelte/icons/crown';
  import Sparkles from '@lucide/svelte/icons/sparkles';
  import Users from '@lucide/svelte/icons/users';
  import WifiOff from '@lucide/svelte/icons/wifi-off';
  import { t } from '$lib/i18n';
  import PlatformIcon from '$lib/components/platform-icon.svelte';
  import type { ChatMessage, Kind, OverlayConfig, Platform, Present, RoomStats } from '$lib/types';
  import { initials } from '$lib/utils';

  const defaultConfig: OverlayConfig = {
    enabled: true,
    theme: 'auto',
    show_present: true,
    font_size: 18,
    animation: true,
    compact: false,
    max_messages: 60,
    highlight_enabled: false,
    highlight_history: 5
  };

  const kindIcons: Record<Kind, Component<{ class?: string; strokeWidth?: number | string }>> = {
    message: MessageCircle,
    paid_top: Pin,
    gift: Gift,
    interaction: Heart,
    membership: Crown,
    enter: LogIn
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
  let systemDark = $state(window.matchMedia('(prefers-color-scheme: dark)').matches);
  let connection = $state<'connecting' | 'open' | 'closed'>('connecting');
  let socket: WebSocket | null = null;
  let reconnectTimer: number | undefined;
  let stopped = false;
  let retryDelay = 1200;

  const visiblePresent = $derived(present.slice(0, 16));
  const extraPresent = $derived(Math.max(0, present.length - visiblePresent.length));
  const showStatus = $derived(connection !== 'open');
  const darkTheme = $derived(config.theme === 'dark' || (config.theme === 'auto' && systemDark));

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
    if (messageStack && stickMessages) messageStack.scrollTop = messageStack.scrollHeight;
  });

  $effect(() => {
    void highlights;
    if (highlightStack && stickHighlights) highlightStack.scrollTop = highlightStack.scrollHeight;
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
    if (payload.type === 'snapshot') {
      config = { ...defaultConfig, ...(payload.config ?? {}) };
      messages = payload.messages ?? [];
      highlights = trimHighlights(payload.highlights ?? []);
      present = payload.present ?? [];
      stats = payload.stats ?? [];
      stickMessages = true;
      stickHighlights = true;
    } else if (payload.type === 'message' && payload.message) {
      appendMessage(payload.message);
    } else if (payload.type === 'highlight' && payload.message) {
      appendHighlight(payload.message);
    } else if (payload.type === 'presence') {
      present = payload.present ?? [];
      stats = payload.stats ?? [];
    } else if (payload.type === 'config') {
      config = { ...defaultConfig, ...(payload.config ?? {}) };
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

  function connect(): void {
    if (stopped) return;
    connection = 'connecting';
    const protocol = window.location.protocol === 'https:' ? 'wss:' : 'ws:';
    try {
      socket = new WebSocket(`${protocol}//${window.location.host}/ws`);
    } catch {
      connection = 'closed';
      scheduleReconnect();
      return;
    }
    socket.onopen = () => {
      connection = 'open';
      retryDelay = 1200;
    };
    socket.onmessage = (event) => {
      if (typeof event.data === 'string') handlePayload(event.data);
    };
    socket.onerror = () => {
      connection = 'closed';
    };
    socket.onclose = () => {
      if (stopped) return;
      connection = 'closed';
      scheduleReconnect();
    };
  }

  function scheduleReconnect(): void {
    window.clearTimeout(reconnectTimer);
    reconnectTimer = window.setTimeout(() => {
      retryDelay = Math.min(retryDelay * 1.6, 10000);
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
    if (metric === 'watching') return t('overlay.metric.watching');
    if (metric === 'heat') return t('overlay.metric.heat');
    return t('overlay.metric.online');
  }

  function statValue(stat: RoomStats): string {
    const text = stat.text?.trim();
    if (text) return text;
    if (typeof stat.online === 'number' && stat.online > 0) return stat.online.toLocaleString('zh-CN');
    return '—';
  }

  function bodyText(message: ChatMessage): string {
    if (message.kind === 'message') return message.content || message.text;
    const name = message.user.name?.trim();
    let text = message.text?.trim() || message.content || '';
    if (name && text.startsWith(name)) {
      text = text.slice(name.length).replace(/^[\s：:·,，-]+/, '');
    }
    return text || message.content || mappingTag(message);
  }

  function colorOf(message: ChatMessage): string {
    return /^#[0-9a-fA-F]{6}$/.test(message.color) ? message.color : '#E5E7EB';
  }

  function avatarStyle(avatar?: string): string {
    if (!avatar) return '';
    return `background-image: url("${avatar.replaceAll('"', '%22')}")`;
  }

  function isSpecial(message: ChatMessage): boolean {
    return message.kind !== 'message';
  }

  $effect(() => {
    document.documentElement.classList.toggle('dark', darkTheme);
    document.documentElement.style.colorScheme = darkTheme ? 'dark' : 'light';
  });

  onMount(() => {
    const media = window.matchMedia('(prefers-color-scheme: dark)');
    systemDark = media.matches;
    const onSchemeChange = (event: MediaQueryListEvent) => {
      systemDark = event.matches;
    };
    media.addEventListener('change', onSchemeChange);
    document.title = `${t('app.name')} · ${t('app.overlay')}`;
    connect();
    return () => {
      stopped = true;
      window.clearTimeout(reconnectTimer);
      socket?.close();
      media.removeEventListener('change', onSchemeChange);
    };
  });
</script>

<svelte:head>
  <title>{t('app.name')} · {t('app.overlay')}</title>
</svelte:head>

<main class="overlay-shell" class:overlay-light={!darkTheme} style={`--overlay-font-size: ${config.font_size}px;`}>
  {#if config.show_present && (stats.length > 0 || visiblePresent.length > 0)}
    <header class="present-bar">
      {#if stats.length > 0}
        <div class="present-stats" aria-label={t('overlay.presentTitle')}>
          {#each stats as stat (stat.platform)}
            <span class="stat-pill">
              {#if stat.platform === 'bilibili' || stat.platform === 'kuaishou'}
                <PlatformIcon platform={stat.platform} class="size-3 opacity-60" />
              {:else}
                <Users class="size-3 opacity-60" />
              {/if}
              <span class="stat-platform">{platformLabel(stat.platform)}</span>
              <span class="stat-metric">{metricLabel(stat.metric)}</span>
              <span class="stat-value">{statValue(stat)}</span>
            </span>
          {/each}
        </div>
      {:else}
        <div class="present-title">
          <Users class="size-3.5" />
          <span>{t('overlay.presentTitle')}</span>
          <span class="present-count">{present.length}</span>
        </div>
      {/if}
      <div class="present-scroll">
        {#each visiblePresent as person, index (person.platform + ':' + (person.user.id || person.user.name) + ':' + index)}
          <div class="present-chip">
            <span class="present-avatar" style={`--chip-color: ${person.color || '#E5E7EB'}`}>
              <span>{initials(person.user.name)}</span>
              {#if person.user.avatar}
                <span class="present-avatar-image" style={avatarStyle(person.user.avatar)}></span>
              {/if}
            </span>
            <span class="present-name" style={`color: ${person.color || '#E5E7EB'}`}>{person.user.name}</span>
            {#if person.label && person.label !== person.user.name && person.label.length <= 18}
              <span class="present-role">{person.label}</span>
            {/if}
          </div>
        {/each}
        {#if extraPresent > 0}
          <div class="present-chip present-more">{t('overlay.morePresent', { count: extraPresent })}</div>
        {/if}
      </div>
    </header>
  {/if}

  <div class="overlay-stage">
    {#if !config.enabled}
      <div class="overlay-state-card">
        <Sparkles class="size-5 text-primary/70" />
        <span class="text-[15px] font-medium text-white/85">{t('overlay.disabled')}</span>
        <span class="text-[12px] text-white/38">{t('overlay.disabledHint')}</span>
      </div>
    {:else}
      <div class="overlay-columns">
        <div class="overlay-stream" aria-label={t('overlay.streamAria')}>
          {#if messages.length === 0 && connection === 'open'}
            <div class="sr-only" aria-live="polite">{t('overlay.empty')}</div>
          {/if}

          {#if messages.length > 0}
            <div class="message-stack" bind:this={messageStack} onscroll={onMessagesScroll} aria-live="polite">
              <div class="message-stack-inner" class:compact={config.compact}>
                {#each messages as message (message.id)}
                {@const Icon = kindIcons[message.kind] ?? MessageCircle}
                {@const color = colorOf(message)}
                {#if isSpecial(message)}
                  <article
                    class="message-card"
                    in:fly={{ y: 10, duration: config.animation ? 260 : 0 }}
                    style={`--accent:${color};`}
                  >
                    <div class="event-icon" style={`color:${color};`}>
                      <Icon class="size-4" strokeWidth={2} />
                    </div>
                    <div class="message-main">
                      <div class="message-heading">
                        <span class="user-name" style={`color:${color};`}>{message.user.name}</span>
                        {#if message.user.role_label}
                          <span class="role-tag" style={`color:${color};`}>{message.user.role_label}</span>
                        {/if}
                        <span class="mapping-tag" style={`color:${color};`}>{mappingTag(message)}</span>
                        {#if message.amount && message.amount > 0}
                          <span class="amount-tag" style={`color:${color};`}>{t('overlay.currency.amount', { amount: message.amount.toFixed(message.amount % 1 === 0 ? 0 : 2) })}</span>
                        {/if}
                      </div>
                      <p class="message-text">{bodyText(message)}</p>
                    </div>
                  </article>
                {:else}
                  <article
                    class="chat-line"
                    in:fly={{ y: 10, duration: config.animation ? 260 : 0 }}
                  >
                    <span class="chat-glow" style={`background:${color};`}></span>
                    <div class="chat-body">
                      <div class="chat-meta">
                        <span class="chat-name" style={`color:${color};`}>{message.user.name}</span>
                        {#if message.user.role_label}
                          <span class="chat-role" style={`color:${color};`}>{message.user.role_label}</span>
                        {/if}
                        <span class="chat-platform">{platformLabel(message.platform)}</span>
                      </div>
                      <p class="chat-text">{bodyText(message)}</p>
                    </div>
                  </article>
                {/if}
                {/each}
              </div>
            </div>
          {/if}
        </div>

        {#if config.highlight_enabled}
          <aside class="highlight-panel" aria-label={t('overlay.highlightTitle')}>
            <header class="highlight-head">
              <span class="highlight-title">
                <Sparkles class="size-3.5" />
                {t('overlay.highlightTitle')}
              </span>
              <span class="highlight-count">{highlights.length}</span>
            </header>

            {#if highlights.length === 0}
              <div class="highlight-empty">
                <Sparkles class="size-4" />
                <span>{t('overlay.highlightEmpty')}</span>
              </div>
            {:else}
              <div class="highlight-stack" bind:this={highlightStack} onscroll={onHighlightsScroll} aria-live="polite">
                <div class="highlight-stack-inner">
                  {#each highlights as message (message.id)}
                  {@const Icon = kindIcons[message.kind] ?? MessageCircle}
                  {@const color = colorOf(message)}
                  <article
                    class="highlight-card"
                    in:fly={{ y: 10, duration: config.animation ? 260 : 0 }}
                    style={`--accent:${color};`}
                  >
                    <div class="event-icon" style={`color:${color};`}>
                      <Icon class="size-4" strokeWidth={2} />
                    </div>
                    <div class="message-main">
                      <div class="message-heading">
                        <span class="user-name" style={`color:${color};`}>{message.user.name}</span>
                        {#if message.user.role_label}
                          <span class="role-tag" style={`color:${color};`}>{message.user.role_label}</span>
                        {/if}
                        <span class="mapping-tag" style={`color:${color};`}>{mappingTag(message)}</span>
                        {#if message.amount && message.amount > 0}
                          <span class="amount-tag" style={`color:${color};`}>{t('overlay.currency.amount', { amount: message.amount.toFixed(message.amount % 1 === 0 ? 0 : 2) })}</span>
                        {/if}
                      </div>
                      <p class="message-text">{bodyText(message)}</p>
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
    <div class="status-pill" class:status-error={connection === 'closed'}>
      {#if connection === 'connecting'}
        <LoaderCircle class="size-3.5 animate-spin" />
        <span>{t('overlay.connecting')}</span>
      {:else}
        <WifiOff class="size-3.5" />
        <span>{t('overlay.disconnected')}</span>
      {/if}
    </div>
  {/if}
</main>

<style>
  .overlay-shell {
    position: fixed;
    inset: 0;
    display: flex;
    flex-direction: column;
    justify-content: space-between;
    gap: clamp(12px, 2vh, 24px);
    padding: clamp(18px, 3.2vw, 44px);
    background: transparent;
    overflow: hidden;
    pointer-events: none;
    font-family: "Segoe UI Variable", "Microsoft YaHei UI", "Microsoft YaHei", sans-serif;
    text-shadow: 0 1px 14px rgba(0, 0, 0, 0.42);
  }

  .present-bar {
    display: flex;
    align-items: center;
    gap: 14px;
    max-width: min(92vw, 1180px);
    min-height: 42px;
    padding: 8px 14px;
    border: 1px solid rgba(255, 255, 255, 0.09);
    border-radius: 999px;
    background: linear-gradient(100deg, rgba(6, 12, 16, 0.72), rgba(8, 16, 20, 0.54));
    box-shadow: 0 12px 40px rgba(0, 0, 0, 0.18);
    backdrop-filter: blur(18px) saturate(130%);
  }

  .present-stats {
    display: flex;
    flex-shrink: 0;
    align-items: center;
    gap: 6px;
  }

  .stat-pill {
    display: flex;
    align-items: center;
    gap: 5px;
    padding: 5px 9px;
    border: 1px solid rgba(255, 255, 255, 0.08);
    border-radius: 999px;
    background: rgba(255, 255, 255, 0.04);
    color: rgba(255, 255, 255, 0.55);
    font-size: 10px;
    white-space: nowrap;
  }

  .stat-platform {
    color: rgba(255, 255, 255, 0.55);
  }

  .stat-metric {
    color: rgba(255, 255, 255, 0.35);
  }

  .stat-value {
    color: rgba(255, 255, 255, 0.82);
    font-weight: 600;
    font-variant-numeric: tabular-nums;
  }

  .present-title {
    display: flex;
    flex-shrink: 0;
    align-items: center;
    gap: 6px;
    color: rgba(255, 255, 255, 0.45);
    font-size: 10px;
    letter-spacing: 0.12em;
  }

  .present-count {
    min-width: 16px;
    padding: 1px 5px;
    border-radius: 999px;
    background: rgba(255, 255, 255, 0.07);
    color: rgba(255, 255, 255, 0.58);
    font-variant-numeric: tabular-nums;
    text-align: center;
    letter-spacing: 0;
  }

  .present-scroll {
    display: flex;
    min-width: 0;
    overflow: hidden;
    align-items: center;
    gap: 7px;
  }

  .present-chip {
    display: flex;
    flex-shrink: 0;
    align-items: center;
    gap: 6px;
    padding: 4px 8px 4px 5px;
    border-radius: 999px;
    background: rgba(255, 255, 255, 0.035);
  }

  .present-avatar {
    position: relative;
    display: flex;
    width: 21px;
    height: 21px;
    flex-shrink: 0;
    overflow: hidden;
    align-items: center;
    justify-content: center;
    border: 1px solid color-mix(in srgb, var(--chip-color) 30%, transparent);
    border-radius: 50%;
    background: color-mix(in srgb, var(--chip-color) 16%, #101820);
    color: var(--chip-color);
    font-size: 8px;
    font-weight: 600;
  }

  .present-avatar-image {
    position: absolute;
    inset: 0;
    background-position: center;
    background-size: cover;
  }

  .present-name {
    font-size: 11px;
    font-weight: 600;
    white-space: nowrap;
  }

  .present-role {
    max-width: 90px;
    overflow: hidden;
    color: rgba(255, 255, 255, 0.36);
    font-size: 8.5px;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .present-more {
    color: rgba(255, 255, 255, 0.5);
    font-size: 10px;
    padding-inline: 10px;
  }

  .overlay-stage {
    display: flex;
    min-height: 0;
    flex: 1;
    flex-direction: column;
    justify-content: flex-end;
    overflow: hidden;
  }

  .overlay-state-card {
    position: absolute;
    top: 50%;
    left: 50%;
    display: flex;
    transform: translate(-50%, -50%);
    flex-direction: column;
    align-items: center;
    align-self: center;
    gap: 7px;
    max-width: 360px;
    padding: 22px 34px;
    border: 1px solid rgba(255, 255, 255, 0.08);
    border-radius: 20px;
    background: rgba(6, 12, 16, 0.64);
    text-align: center;
    backdrop-filter: blur(20px);
  }

  .overlay-columns {
    display: flex;
    min-height: 0;
    flex: 1;
    align-items: stretch;
    gap: clamp(16px, 2.2vw, 34px);
  }

  .overlay-stream {
    display: flex;
    min-width: 0;
    flex: 1;
    flex-direction: column;
    justify-content: flex-end;
    overflow: hidden;
  }

  .message-stack {
    display: flex;
    min-height: 0;
    max-width: min(92vw, 980px);
    max-height: 100%;
    flex-direction: column;
    overflow-x: hidden;
    overflow-y: auto;
    pointer-events: auto;
    overscroll-behavior: contain;
    scrollbar-width: thin;
    scrollbar-color: rgba(255, 255, 255, 0.26) transparent;
  }

  .message-stack-inner {
    display: flex;
    flex-direction: column;
    gap: 9px;
    margin-top: auto;
  }

  .message-stack-inner.compact {
    gap: 5px;
  }

  .chat-line {
    display: flex;
    align-items: flex-start;
    gap: 8px;
    max-width: min(88vw, 720px);
    padding: 4px 0;
  }

  .chat-glow {
    width: 2px;
    height: 15px;
    margin-top: 4px;
    flex-shrink: 0;
    border-radius: 999px;
    opacity: 0.72;
    box-shadow: 0 0 12px currentColor;
  }

  .chat-body {
    min-width: 0;
  }

  .chat-meta {
    display: flex;
    align-items: baseline;
    gap: 7px;
  }

  .chat-name {
    font-size: 12px;
    font-weight: 700;
    letter-spacing: 0.01em;
  }

  .chat-role {
    border: 1px solid currentColor;
    border-radius: 4px;
    padding: 0 3px;
    font-size: 8px;
    font-weight: 500;
    opacity: 0.72;
  }

  .chat-platform {
    color: rgba(255, 255, 255, 0.27);
    font-size: 8.5px;
    letter-spacing: 0.08em;
  }

  .chat-text {
    margin: 1px 0 0;
    color: rgba(255, 255, 255, 0.92);
    font-size: var(--overlay-font-size);
    font-weight: 500;
    line-height: 1.42;
    overflow-wrap: anywhere;
    text-wrap: pretty;
  }

  .message-card {
    display: flex;
    align-items: flex-start;
    gap: 10px;
    max-width: min(90vw, 800px);
    padding: 10px 14px;
    border: 1px solid color-mix(in srgb, var(--accent) 24%, transparent);
    border-radius: 14px;
    background:
      linear-gradient(100deg, color-mix(in srgb, var(--accent) 8%, transparent), transparent 72%),
      linear-gradient(108deg, rgba(5, 11, 15, 0.82), rgba(8, 15, 20, 0.65));
    box-shadow:
      inset 0 1px 0 rgba(255, 255, 255, 0.035),
      0 14px 42px rgba(0, 0, 0, 0.16);
    backdrop-filter: blur(18px) saturate(120%);
  }

  .event-icon {
    display: flex;
    width: 27px;
    height: 27px;
    flex-shrink: 0;
    align-items: center;
    justify-content: center;
    margin-top: 1px;
    border: 1px solid color-mix(in srgb, var(--accent) 25%, transparent);
    border-radius: 8px;
    background: color-mix(in srgb, var(--accent) 9%, transparent);
  }

  .message-main {
    min-width: 0;
  }

  .message-heading {
    display: flex;
    align-items: center;
    gap: 7px;
    flex-wrap: wrap;
  }

  .user-name {
    font-size: 12px;
    font-weight: 700;
  }

  .role-tag {
    border: 1px solid currentColor;
    border-radius: 4px;
    padding: 0 3px;
    font-size: 8px;
    opacity: 0.76;
  }

  .mapping-tag {
    padding: 1px 6px;
    border-radius: 5px;
    background: color-mix(in srgb, var(--accent) 12%, transparent);
    font-size: 8.5px;
    font-weight: 600;
    letter-spacing: 0.02em;
    opacity: 0.9;
  }

  .amount-tag {
    font-family: "Cascadia Code", Consolas, monospace;
    font-size: 9.5px;
    font-weight: 600;
    opacity: 0.9;
  }

  .message-text {
    margin: 3px 0 0;
    color: rgba(255, 255, 255, 0.88);
    font-size: calc(var(--overlay-font-size) - 2px);
    line-height: 1.45;
    overflow-wrap: anywhere;
  }

  .highlight-panel {
    display: flex;
    width: clamp(300px, 30vw, 460px);
    max-width: 42vw;
    flex-shrink: 0;
    flex-direction: column;
    min-height: 0;
    padding: 14px;
    border: 1px solid rgba(255, 255, 255, 0.08);
    border-radius: 18px;
    background: rgba(6, 12, 16, 0.68);
    backdrop-filter: blur(16px) saturate(120%);
  }

  .highlight-head {
    display: flex;
    flex-shrink: 0;
    align-items: center;
    justify-content: space-between;
    gap: 10px;
    padding: 0 3px 10px;
    border-bottom: 1px solid rgba(255, 255, 255, 0.07);
  }

  .highlight-title {
    display: flex;
    align-items: center;
    gap: 6px;
    color: rgba(255, 255, 255, 0.62);
    font-size: 10px;
    font-weight: 600;
    letter-spacing: 0.12em;
  }

  .highlight-count {
    min-width: 16px;
    padding: 1px 5px;
    border-radius: 999px;
    background: rgba(255, 255, 255, 0.07);
    color: rgba(255, 255, 255, 0.58);
    font-variant-numeric: tabular-nums;
    font-size: 10px;
    text-align: center;
  }

  .highlight-empty {
    display: flex;
    flex: 1;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    gap: 8px;
    color: rgba(255, 255, 255, 0.28);
    font-size: 11px;
  }

  .highlight-stack {
    display: flex;
    min-height: 0;
    flex: 1;
    flex-direction: column;
    padding-top: 12px;
    overflow-x: hidden;
    overflow-y: auto;
    pointer-events: auto;
    overscroll-behavior: contain;
    scrollbar-width: thin;
    scrollbar-color: rgba(255, 255, 255, 0.26) transparent;
  }

  .highlight-stack-inner {
    display: flex;
    flex-direction: column;
    gap: 9px;
    margin-top: auto;
  }

  .highlight-card {
    display: flex;
    align-items: flex-start;
    gap: 10px;
    padding: 10px 12px;
    border: 1px solid color-mix(in srgb, var(--accent) 30%, transparent);
    border-radius: 12px;
    background:
      linear-gradient(100deg, color-mix(in srgb, var(--accent) 9%, transparent), transparent 70%),
      rgba(7, 13, 17, 0.82);
  }

  .message-stack::-webkit-scrollbar,
  .highlight-stack::-webkit-scrollbar {
    width: 6px;
  }

  .message-stack::-webkit-scrollbar-track,
  .highlight-stack::-webkit-scrollbar-track {
    background: transparent;
  }

  .message-stack::-webkit-scrollbar-thumb,
  .highlight-stack::-webkit-scrollbar-thumb {
    border-radius: 999px;
    background: rgba(255, 255, 255, 0.26);
  }

  .status-pill {
    display: inline-flex;
    align-items: center;
    align-self: flex-start;
    gap: 7px;
    padding: 7px 11px;
    border: 1px solid rgba(255, 255, 255, 0.08);
    border-radius: 999px;
    background: rgba(5, 10, 14, 0.68);
    color: rgba(255, 255, 255, 0.52);
    font-size: 10.5px;
    backdrop-filter: blur(15px);
  }

  .status-error {
    color: #ffb4a8;
    border-color: rgba(255, 120, 100, 0.18);
  }

  .sr-only {
    position: absolute;
    width: 1px;
    height: 1px;
    padding: 0;
    margin: -1px;
    overflow: hidden;
    clip: rect(0, 0, 0, 0);
    white-space: nowrap;
    border-width: 0;
  }
  .overlay-light {
    text-shadow: none;
  }

  .overlay-light .present-bar,
  .overlay-light .highlight-panel,
  .overlay-light .overlay-state-card,
  .overlay-light .status-pill {
    border-color: rgba(15, 23, 42, 0.12);
    background: rgba(255, 255, 255, 0.74);
    box-shadow: 0 12px 40px rgba(15, 23, 42, 0.12);
  }

  .overlay-light .present-title,
  .overlay-light .present-role,
  .overlay-light .present-more,
  .overlay-light .chat-platform,
  .overlay-light .highlight-title,
  .overlay-light .highlight-empty,
  .overlay-light .stat-platform,
  .overlay-light .stat-metric,
  .overlay-light .status-pill {
    color: rgba(15, 23, 42, 0.55);
  }

  .overlay-light .present-count,
  .overlay-light .highlight-count {
    background: rgba(15, 23, 42, 0.06);
    color: rgba(15, 23, 42, 0.62);
  }

  .overlay-light .present-chip,
  .overlay-light .stat-pill {
    border-color: rgba(15, 23, 42, 0.1);
    background: rgba(15, 23, 42, 0.045);
    color: rgba(15, 23, 42, 0.62);
  }

  .overlay-light .stat-value {
    color: rgba(15, 23, 42, 0.86);
  }

  .overlay-light .present-avatar {
    background: color-mix(in srgb, var(--chip-color) 16%, #fff);
  }

  .overlay-light .chat-text,
  .overlay-light .message-text {
    color: rgba(15, 23, 42, 0.9);
  }

  .overlay-light .message-card,
  .overlay-light .highlight-card {
    border-color: color-mix(in srgb, var(--accent) 28%, rgba(15, 23, 42, 0.12));
    background:
      linear-gradient(100deg, color-mix(in srgb, var(--accent) 10%, transparent), transparent 72%),
      rgba(255, 255, 255, 0.84);
    box-shadow: 0 12px 30px rgba(15, 23, 42, 0.08);
  }

  .overlay-light .event-icon {
    background: color-mix(in srgb, var(--accent) 12%, #fff);
  }

  .overlay-light .message-stack,
  .overlay-light .highlight-stack {
    scrollbar-color: rgba(15, 23, 42, 0.22) transparent;
  }

  .overlay-light .message-stack::-webkit-scrollbar-thumb,
  .overlay-light .highlight-stack::-webkit-scrollbar-thumb {
    background: rgba(15, 23, 42, 0.22);
  }

  .overlay-light .status-error {
    color: #b42318;
    border-color: rgba(180, 35, 24, 0.2);
  }
</style>
