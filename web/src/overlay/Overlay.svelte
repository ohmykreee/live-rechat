<script lang="ts">
  import { onMount } from 'svelte';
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
  import type { ChatMessage, Kind, OverlayConfig, Platform, Present } from '$lib/types';
  import { initials } from '$lib/utils';

  const defaultConfig: OverlayConfig = {
    enabled: true,
    show_present: true,
    font_size: 18,
    animation: true,
    compact: false,
    max_messages: 60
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
  let present = $state<Present[]>([]);
  let connection = $state<'connecting' | 'open' | 'closed'>('connecting');
  let socket: WebSocket | null = null;
  let reconnectTimer: number | undefined;
  let stopped = false;
  let retryDelay = 1200;

  const visiblePresent = $derived(present.slice(0, 16));
  const extraPresent = $derived(Math.max(0, present.length - visiblePresent.length));
  const showStatus = $derived(connection !== 'open');

  function appendMessage(message: ChatMessage): void {
    const next = [...messages, message];
    const limit = Math.max(1, config.max_messages || 60);
    messages = next.length > limit ? next.slice(next.length - limit) : next;
  }

  function handlePayload(raw: string): void {
    let payload: {
      type?: string;
      config?: OverlayConfig;
      messages?: ChatMessage[];
      present?: Present[];
      message?: ChatMessage;
      reset?: boolean;
    };
    try {
      payload = JSON.parse(raw);
    } catch {
      return;
    }
    if (payload.type === 'snapshot') {
      config = { ...defaultConfig, ...(payload.config ?? {}) };
      messages = payload.messages ?? [];
      present = payload.present ?? [];
    } else if (payload.type === 'message' && payload.message) {
      appendMessage(payload.message);
    } else if (payload.type === 'presence') {
      present = payload.present ?? [];
    } else if (payload.type === 'config') {
      config = { ...defaultConfig, ...(payload.config ?? {}) };
      if (payload.reset) messages = [];
      if (payload.present) present = payload.present;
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

  onMount(() => {
    document.title = `${t('app.name')} · ${t('app.overlay')}`;
    connect();
    return () => {
      stopped = true;
      window.clearTimeout(reconnectTimer);
      socket?.close();
    };
  });
</script>

<svelte:head>
  <title>{t('app.name')} · {t('app.overlay')}</title>
</svelte:head>

<main class="overlay-shell" style={`--overlay-font-size: ${config.font_size}px;`}>
  {#if config.show_present && visiblePresent.length > 0}
    <header class="present-bar">
      <div class="present-title">
        <Users class="size-3.5" />
        <span>{t('overlay.presentTitle')}</span>
        <span class="present-count">{present.length}</span>
      </div>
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
    {:else if messages.length === 0 && connection === 'open'}
      <div class="sr-only" aria-live="polite">{t('overlay.empty')}</div>
    {/if}

    {#if messages.length > 0}
      <div class="message-stack" class:compact={config.compact} aria-live="polite">
        {#each messages as message (message.id)}
          {@const Icon = kindIcons[message.kind] ?? MessageCircle}
          {@const color = colorOf(message)}
          {#if isSpecial(message)}
            <article
              class="message-card"
              class:overlay-in={config.animation}
              class:overlay-instant={!config.animation}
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
              class:overlay-in={config.animation}
              class:overlay-instant={!config.animation}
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

  .message-stack {
    display: flex;
    min-height: 0;
    max-width: min(92vw, 980px);
    flex-direction: column;
    justify-content: flex-end;
    gap: 9px;
    overflow: hidden;
  }

  .message-stack.compact {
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
</style>
