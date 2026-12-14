<script lang="ts">
  import { onMount, untrack } from 'svelte';
  import BadgeCheck from '@lucide/svelte/icons/badge-check';
  import CircleAlert from '@lucide/svelte/icons/circle-alert';
  import Crown from '@lucide/svelte/icons/crown';
  import DoorOpen from '@lucide/svelte/icons/door-open';
  import ExternalLink from '@lucide/svelte/icons/external-link';
  import Gamepad2 from '@lucide/svelte/icons/gamepad-2';
  import Gem from '@lucide/svelte/icons/gem';
  import Gift from '@lucide/svelte/icons/gift';
  import Heart from '@lucide/svelte/icons/heart';
  import LoaderCircle from '@lucide/svelte/icons/loader-circle';
  import Medal from '@lucide/svelte/icons/medal';
  import MessageSquare from '@lucide/svelte/icons/message-square';
  import MessagesSquare from '@lucide/svelte/icons/messages-square';
  import Pin from '@lucide/svelte/icons/pin';
  import RefreshCw from '@lucide/svelte/icons/refresh-cw';
  import TriangleAlert from '@lucide/svelte/icons/triangle-alert';
  import Webhook from '@lucide/svelte/icons/webhook';
  import Zap from '@lucide/svelte/icons/zap';
  import { api } from '$lib/api';
  import { sortByInitial } from '$lib/name-sort';
  import { t } from '$lib/i18n';
  import { sponsorSources } from '$lib/project';
  import type { AppConfig, Kind, SourceStatus, StateResponse } from '$lib/types';
  import { KINDS, PLATFORMS } from '$lib/types';
  import { initials, shortTime } from '$lib/utils';
  import PlatformIcon from '$lib/components/platform-icon.svelte';
  import { Badge } from '$lib/components/ui/badge';
  import { Button } from '$lib/components/ui/button';
  import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '$lib/components/ui/card';

  type Props = {
    config: AppConfig;
    liveState: StateResponse | null;
    mappingsRevision: number;
  };

  let { config, liveState, mappingsRevision }: Props = $props();

  type Sponsor = { name: string; avatar: string; description: string; url: string };
  type SponsorTiers = { diamond: Sponsor[]; platinum: Sponsor[]; gold: Sponsor[] };

  const TIERS = [
    {
      key: 'diamond',
      label: 'overview.tierDiamond',
      icon: Gem,
      hoverBorder: 'hover:border-sky-400 hover:ring-sky-400/30'
    },
    {
      key: 'platinum',
      label: 'overview.tierPlatinum',
      icon: Crown,
      hoverBorder: 'hover:border-slate-400 hover:ring-slate-400/30'
    },
    {
      key: 'gold',
      label: 'overview.tierGold',
      icon: Medal,
      hoverBorder: 'hover:border-amber-400 hover:ring-amber-400/30'
    }
  ] as const;
  const KIND_ICONS: Record<Kind, typeof MessageSquare> = {
    message: MessageSquare,
    paid_top: Pin,
    gift: Gift,
    interaction: Heart,
    membership: BadgeCheck,
    enter: DoorOpen
  };
  function statusLabel(state: SourceStatus['state']): string {
    const key = `status.${state}`;
    const value = t(key);
    return value === key ? state : value;
  }

  let kindCounts = $state<Record<string, number>>({});
  let stylesLoading = $state(true);
  let stylesFailed = $state(false);
  let sponsors = $state<SponsorTiers | null>(null);
  let sponsorLoading = $state(true);
  let sponsorFailed = $state(false);

  const platformRows = $derived(
    PLATFORMS.map((platform) => ({
      platform,
      source: liveState?.sources.find((item) => item.id === platform)
    }))
  );
  const webEnabled = $derived(liveState?.web.enabled ?? config.consumers.web.enabled);
  const oscEnabled = $derived(liveState?.osc.enabled ?? config.consumers.osc.enabled);
  const dglabEnabled = $derived(liveState?.dglab.enabled ?? config.consumers.dglab.enabled);
  const webhookEnabled = $derived(liveState?.webhook.enabled ?? config.consumers.webhook.enabled);
  const sponsorCount = $derived(
    sponsors ? sponsors.diamond.length + sponsors.platinum.length + sponsors.gold.length : 0
  );

  function methodLabel(source: SourceStatus): string {
    const key = `method.${source.platform}.${source.method}`;
    const value = t(key);
    return value === key ? t('common.unknown') : value;
  }

  function statusVariant(state: SourceStatus['state']): 'secondary' | 'outline' | 'destructive' {
    if (state === 'online' || state === 'connecting') return 'secondary';
    if (state === 'error') return 'destructive';
    return 'outline';
  }

  function hasEventTime(value: string | undefined): boolean {
    if (!value) return false;
    const year = new Date(value).getUTCFullYear();
    return Number.isFinite(year) && year > 2000;
  }

  function normalizeSponsors(value: unknown): Sponsor[] {
    if (!Array.isArray(value)) return [];
    const out: Sponsor[] = [];
    for (const item of value) {
      if (!item || typeof item !== 'object') continue;
      const record = item as Record<string, unknown>;
      const name = typeof record.name === 'string' ? record.name.trim() : '';
      if (!name) continue;
      out.push({
        name,
        avatar: typeof record.avatar === 'string' ? record.avatar.trim() : '',
        description: typeof record.description === 'string' ? record.description.trim() : '',
        url: normalizeSponsorURL(record.url)
      });
    }
    return out;
  }

  async function fetchSponsorTiers(url: string): Promise<SponsorTiers | null> {
    const controller = new AbortController();
    const timer = window.setTimeout(() => controller.abort(), 8000);
    try {
      const response = await fetch(url, {
        cache: 'no-store',
        referrerPolicy: 'no-referrer',
        signal: controller.signal
      });
      if (!response.ok) return null;
      const payload: unknown = await response.json();
      if (!payload || typeof payload !== 'object' || Array.isArray(payload)) return null;
      const record = payload as Record<string, unknown>;
      return {
        diamond: normalizeSponsors(record.diamond),
        platinum: normalizeSponsors(record.platinum),
        gold: normalizeSponsors(record.gold)
      };
    } catch {
      return null;
    } finally {
      window.clearTimeout(timer);
    }
  }

  function mergeSponsorTiers(primary: SponsorTiers | null, fallback: SponsorTiers | null): SponsorTiers {
    const sortByName = (list: Sponsor[]) => sortByInitial(list, (sponsor) => sponsor.name);
    const mergeTier = (first: Sponsor[], second: Sponsor[]): Sponsor[] => {
      const seen = new Set<string>();
      const merged: Sponsor[] = [];
      for (const sponsor of [...(first ?? []), ...(second ?? [])]) {
        if (seen.has(sponsor.name)) continue;
        seen.add(sponsor.name);
        merged.push(sponsor);
      }
      return sortByName(merged);
    };
    return {
      diamond: mergeTier(primary?.diamond ?? [], fallback?.diamond ?? []),
      platinum: mergeTier(primary?.platinum ?? [], fallback?.platinum ?? []),
      gold: mergeTier(primary?.gold ?? [], fallback?.gold ?? [])
    };
  }

  function normalizeSponsorURL(value: unknown): string {
    if (typeof value !== 'string') return '';
    const trimmed = value.trim();
    return /^https?:\/\//i.test(trimmed) ? trimmed : '';
  }

  async function loadKindCounts(): Promise<void> {
    stylesLoading = true;
    stylesFailed = false;
    try {
      const response = await api.mappingStats();
      kindCounts = response.kinds;
    } catch {
      stylesFailed = true;
    } finally {
      stylesLoading = false;
    }
  }

  async function loadSponsors(): Promise<void> {
    sponsorLoading = true;
    sponsorFailed = false;
    const primary = await fetchSponsorTiers(sponsorSources[0]);
    const fallback = await fetchSponsorTiers(sponsorSources[1]);
    if (!primary && !fallback) {
      sponsors = null;
      sponsorFailed = true;
    } else {
      sponsors = mergeSponsorTiers(primary, fallback);
    }
    sponsorLoading = false;
  }

  let loadedRevision = -1;
  $effect(() => {
    const revision = mappingsRevision;
    if (revision === loadedRevision) return;
    loadedRevision = revision;
    untrack(() => void loadKindCounts());
  });

  onMount(() => {
    void loadSponsors();
  });
</script>

{#snippet statusPill(label: string, variant: 'secondary' | 'outline' | 'destructive', success: boolean)}
  <Badge {variant} class={success ? 'text-[var(--success)]' : ''}>{label}</Badge>
{/snippet}

{#snippet sponsorCard(sponsor: Sponsor)}
  <span class="relative flex size-10 shrink-0 items-center justify-center overflow-hidden rounded-full bg-muted text-xs font-medium text-muted-foreground">
    {initials(sponsor.name)}
    {#if sponsor.avatar}
      <img
        src={sponsor.avatar}
        alt=""
        class="absolute inset-0 size-full object-cover"
        loading="lazy"
        referrerpolicy="no-referrer"
        onerror={(event) => (event.currentTarget as HTMLImageElement).remove()}
      />
    {/if}
  </span>
  <div class="min-w-0 flex-1">
    <p class="truncate text-sm font-medium">{sponsor.name}</p>
    {#if sponsor.description}
      <p class="mt-0.5 text-xs text-muted-foreground">{sponsor.description}</p>
    {/if}
  </div>
  {#if sponsor.url}
    <ExternalLink class="size-3.5 shrink-0 text-muted-foreground opacity-0 transition-opacity group-hover:opacity-100 group-focus-visible:opacity-100" />
  {/if}
{/snippet}

<div class="space-y-5">
  <Card>
    <CardHeader>
      <CardTitle>{t('overview.systemTitle')}</CardTitle>
      <CardDescription>{t('overview.systemDescription')}</CardDescription>
    </CardHeader>
    <CardContent>
      <div class="grid overflow-hidden rounded-lg border lg:grid-cols-3">
        <section class="min-w-0 border-b p-4 lg:border-r lg:border-b-0">
          <h2 class="text-sm font-medium">{t('overview.platformsTitle')}</h2>
          <ul class="mt-3 space-y-3">
            {#each platformRows as row (row.platform)}
              <li>
                <div class="flex items-center justify-between gap-2">
                  <div class="flex min-w-0 items-center gap-2">
                    <PlatformIcon platform={row.platform} />
                    <span class="truncate text-sm font-medium">{t(`platform.${row.platform}`)}</span>
                    {#if row.source}
                      <span class="shrink-0 whitespace-nowrap text-xs text-muted-foreground">{methodLabel(row.source)}</span>
                    {/if}
                  </div>
                  {#if row.source}
                    {@const state = row.source.state}
                    {@render statusPill(statusLabel(state), statusVariant(state), state === 'online')}
                  {:else}
                    <Badge variant="outline">{t('common.unknown')}</Badge>
                  {/if}
                </div>
                {#if row.source && hasEventTime(row.source.last_event_at)}
                  <p class="mt-1 pl-[22px] text-xs text-muted-foreground">
                    {t('status.lastEvent', { time: shortTime(row.source.last_event_at) })}
                  </p>
                {/if}
                {#if row.source?.detail && row.source.detail !== row.source.state}
                  <p class="mt-1 pl-[22px] text-xs text-muted-foreground">{row.source.detail}</p>
                {/if}
                {#if row.source?.last_error && row.source.state !== 'online'}
                  <p class="mt-1 pl-[22px] text-xs text-destructive">{t('status.lastError')}：{row.source.last_error}</p>
                {/if}
                {#each row.source?.warnings ?? [] as warning}
                  <p class="mt-1 flex items-start gap-1.5 pl-[22px] text-xs text-muted-foreground">
                    <TriangleAlert class="mt-0.5 size-3.5 shrink-0" />
                    <span>{warning}</span>
                  </p>
                {/each}
              </li>
            {/each}
          </ul>
        </section>

        <section class="min-w-0 border-b p-4 lg:border-r lg:border-b-0">
          <h2 class="text-sm font-medium">{t('overview.stylesTitle')}</h2>
          {#if stylesLoading}
            <div class="mt-3 flex items-center gap-2 text-xs text-muted-foreground">
              <LoaderCircle class="size-3.5 animate-spin" />
              {t('overview.stylesLoading')}
            </div>
          {:else if stylesFailed}
            <p class="mt-3 text-xs text-destructive">{t('overview.stylesFailed')}</p>
          {:else}
            <ul class="mt-3 space-y-2.5">
              {#each KINDS as kind (kind)}
                {@const Icon = KIND_ICONS[kind]}
                <li class="flex items-center justify-between gap-2">
                  <div class="flex min-w-0 items-center gap-2">
                    <Icon class="size-3.5 shrink-0" />
                    <span class="truncate text-sm">{t(`kind.${kind}`)}</span>
                  </div>
                  <span class="shrink-0 text-xs text-muted-foreground tabular-nums">
                    {t('overview.stylesKindCount', { count: kindCounts[kind] ?? 0 })}
                  </span>
                </li>
              {/each}
            </ul>
          {/if}
        </section>

        <section class="min-w-0 p-4">
          <h2 class="text-sm font-medium">{t('overview.consumersTitle')}</h2>
          <ul class="mt-3 space-y-3">
            <li class="flex items-center justify-between gap-2">
              <div class="flex min-w-0 items-center gap-2">
                <MessagesSquare class="size-3.5 shrink-0" />
                <span class="truncate text-sm">{t('consumers.web.title')}</span>
              </div>
              {@render statusPill(webEnabled ? t('common.enabled') : t('status.disabled'), webEnabled ? 'secondary' : 'outline', webEnabled)}
            </li>
            <li class="flex items-center justify-between gap-2">
              <div class="flex min-w-0 items-center gap-2">
                <Gamepad2 class="size-3.5 shrink-0" />
                <span class="truncate text-sm">{t('consumers.osc.title')}</span>
              </div>
              {@render statusPill(oscEnabled ? t('common.enabled') : t('status.disabled'), oscEnabled ? 'secondary' : 'outline', oscEnabled)}
            </li>
            <li class="flex items-center justify-between gap-2">
              <div class="flex min-w-0 items-center gap-2">
                <Zap class="size-3.5 shrink-0" />
                <span class="truncate text-sm">{t('consumers.dglab.title')}</span>
              </div>
              {@render statusPill(dglabEnabled ? t('common.enabled') : t('status.disabled'), dglabEnabled ? 'secondary' : 'outline', dglabEnabled)}
            </li>
            <li class="flex items-center justify-between gap-2">
              <div class="flex min-w-0 items-center gap-2">
                <Webhook class="size-3.5 shrink-0" />
                <span class="truncate text-sm">{t('consumers.webhook.title')}</span>
              </div>
              {@render statusPill(webhookEnabled ? t('common.enabled') : t('status.disabled'), webhookEnabled ? 'secondary' : 'outline', webhookEnabled)}
            </li>
          </ul>
        </section>
      </div>
    </CardContent>
  </Card>

  <Card>
    <CardHeader>
      <CardTitle>{t('overview.sponsorTitle')}</CardTitle>
      <CardDescription>{t('overview.sponsorDescription')}</CardDescription>
    </CardHeader>
    <CardContent>
      {#if sponsorLoading}
        <div class="flex items-center justify-center gap-2 py-10 text-sm text-muted-foreground">
          <LoaderCircle class="size-4 animate-spin" />
          {t('overview.sponsorLoading')}
        </div>
      {:else if sponsorFailed}
        <div class="rounded-lg border border-dashed px-4 py-8 text-center">
          <CircleAlert class="mx-auto size-5 text-destructive" />
          <p class="mt-2 text-sm text-muted-foreground">{t('overview.sponsorFailed')}</p>
          <Button variant="outline" size="sm" class="mt-4" onclick={() => void loadSponsors()}>
            <RefreshCw class="size-3.5" />
            {t('app.retry')}
          </Button>
        </div>
      {:else if sponsorCount === 0}
        <div class="rounded-lg border border-dashed px-4 py-10 text-center text-sm text-muted-foreground">
          {t('overview.sponsorEmpty')}
        </div>
      {:else}
        <div class="space-y-4">
          {#each TIERS as tier (tier.key)}
            {@const list = sponsors?.[tier.key] ?? []}
            {#if list.length > 0}
              {@const TierIcon = tier.icon}
              <section class="space-y-3 rounded-lg border p-4">
                <div class="flex items-center justify-between gap-2">
                  <h2 class="flex items-center gap-2 text-sm font-medium">
                    <TierIcon class="size-3.5 text-muted-foreground" />
                    {t(tier.label)}
                  </h2>
                  <Badge variant="outline">{t('overview.tierCount', { count: list.length })}</Badge>
                </div>
                <ul class="flex flex-wrap justify-center gap-2">
                  {#each list as sponsor}
                    <li class="w-full sm:w-[calc(30%-0.25rem)]">
                      <a
                        class="group flex h-full items-center gap-3 rounded-lg border-2 bg-muted/20 px-3 py-2.5 transition-all duration-200 hover:-translate-y-0.5 hover:shadow-sm hover:ring-2 motion-reduce:transform-none motion-reduce:transition-none {tier.hoverBorder}"
                        href={sponsor.url || undefined}
                        target={sponsor.url ? '_blank' : undefined}
                        rel={sponsor.url ? 'noreferrer' : undefined}
                      >
                        {@render sponsorCard(sponsor)}
                      </a>
                    </li>
                  {/each}
                </ul>
              </section>
            {/if}
          {/each}
        </div>
      {/if}
    </CardContent>
  </Card>
</div>
