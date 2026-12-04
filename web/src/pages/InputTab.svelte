<script lang="ts">
  import LoaderCircle from '@lucide/svelte/icons/loader-circle';
  import LogIn from '@lucide/svelte/icons/log-in';
  import RefreshCw from '@lucide/svelte/icons/refresh-cw';
  import TriangleAlert from '@lucide/svelte/icons/triangle-alert';
  import TvMinimalPlay from '@lucide/svelte/icons/tv-minimal-play';
  import Video from '@lucide/svelte/icons/video';
  import { api } from '$lib/api';
  import { t } from '$lib/i18n';
  import type { AppConfig, SourceStatus, StateResponse } from '$lib/types';
  import { cn, shortTime } from '$lib/utils';
  import { Badge } from '$lib/components/ui/badge';
  import { Button } from '$lib/components/ui/button';
  import { Card, CardAction, CardContent, CardDescription, CardHeader, CardTitle } from '$lib/components/ui/card';
  import { Input } from '$lib/components/ui/input';
  import { Label } from '$lib/components/ui/label';
  import { Switch } from '$lib/components/ui/switch';
  import { Tabs, TabsContent, TabsList, TabsTrigger } from '$lib/components/ui/tabs';
  import SourceStatusBadge from '$lib/components/source-status-badge.svelte';

  type Props = {
    config: AppConfig;
    liveState: StateResponse | null;
    loginPending: '' | 'bilibili' | 'kuaishou';
    onLogin: (platform: 'bilibili' | 'kuaishou') => Promise<void>;
    notify: (kind: 'success' | 'error' | 'info', text: string) => void;
  };

  let { config, liveState, loginPending, onLogin, notify }: Props = $props();
  let platformTab = $state('bilibili');
  let restarting = $state('');

  const visibleSources = $derived(
    (liveState?.sources ?? []).filter((source) => source.id === 'bilibili' || source.id === 'kuaishou')
  );

  function methodLabel(source: SourceStatus): string {
    const key = `method.${source.platform}.${source.method}`;
    const value = t(key);
    return value === key ? t('common.unknown') : value;
  }

  function hasEventTime(value: string | undefined): boolean {
    if (!value) return false;
    const year = new Date(value).getUTCFullYear();
    return Number.isFinite(year) && year > 2000;
  }

  async function restart(id: string): Promise<void> {
    restarting = id;
    try {
      await api.restartSource(id);
      notify('success', t('toast.sourceRestarted'));
    } catch (error) {
      notify('error', t('toast.actionFailed', { message: error instanceof Error ? error.message : String(error) }));
    } finally {
      restarting = '';
    }
  }
</script>

<div class="space-y-5">
  <Tabs bind:value={platformTab} class="gap-4">
    <TabsList variant="line" class="w-full justify-start border-b pb-0">
      <TabsTrigger value="bilibili" class="flex-none gap-2 px-3">
        <TvMinimalPlay class="size-3.5" />
        {t('platform.bilibili')}
      </TabsTrigger>
      <TabsTrigger value="kuaishou" class="flex-none gap-2 px-3">
        <Video class="size-3.5" />
        {t('platform.kuaishou')}
      </TabsTrigger>
    </TabsList>

    <TabsContent value="bilibili">
      <Card>
        <CardHeader>
          <div class="space-y-1">
            <CardTitle>{t('input.bilibili.title')}</CardTitle>
            <CardDescription>{t('input.bilibili.description')}</CardDescription>
          </div>
          <CardAction>
            <Switch bind:checked={config.sources.bilibili.enabled} aria-label={t('input.bilibili.title')} />
          </CardAction>
        </CardHeader>
        <CardContent class="space-y-5">
          <div class="flex flex-wrap items-center justify-between gap-2 rounded-lg border bg-muted/40 px-3 py-2">
            <div class="flex flex-wrap items-center gap-2">
              {#if config.sources.bilibili.enabled}
                <SourceStatusBadge
                  status={liveState?.sources.find((source) => source.id === 'bilibili') ?? {
                    id: 'bilibili',
                    platform: 'bilibili',
                    method: config.sources.bilibili.method,
                    state: 'connecting',
                    since: new Date().toISOString(),
                    attempts: 0
                  }}
                />
              {:else}
                <Badge variant="outline">{t('status.disabled')}</Badge>
              {/if}
              <Badge variant="secondary">{t(`method.bilibili.${config.sources.bilibili.method}`)}</Badge>
            </div>
            <Button
              variant="outline"
              size="sm"
              disabled={!config.sources.bilibili.enabled || restarting === 'bilibili'}
              onclick={() => void restart('bilibili')}
            >
              {#if restarting === 'bilibili'}<LoaderCircle class="size-3.5 animate-spin" />{:else}<RefreshCw class="size-3.5" />{/if}
              {t('common.restartSource')}
            </Button>
          </div>

          <div class="space-y-2">
            <Label>{t('input.bilibili.method')}</Label>
            <div class="grid gap-2 sm:grid-cols-2">
              {#each [
                { value: 'web', title: t('input.bilibili.methodWeb'), hint: t('input.bilibili.methodWebHint') },
                { value: 'official', title: t('input.bilibili.methodOfficial'), hint: t('input.bilibili.methodOfficialHint') }
              ] as method}
                <button
                  type="button"
                  onclick={() => (config.sources.bilibili.method = method.value as 'web' | 'official')}
                  class={cn(
                    'rounded-lg border bg-transparent px-3 py-2.5 text-left transition-colors',
                    config.sources.bilibili.method === method.value ? 'border-ring bg-accent' : 'hover:bg-muted/50'
                  )}
                >
                  <span class="block text-sm font-medium">{method.title}</span>
                  <span class="mt-0.5 block text-xs text-muted-foreground">{method.hint}</span>
                </button>
              {/each}
            </div>
          </div>

          {#if config.sources.bilibili.method === 'web'}
            <div class="space-y-2">
              <Label for="bili-room">{t('input.bilibili.roomId')}</Label>
              <Input id="bili-room" bind:value={config.sources.bilibili.room_id} placeholder={t('input.bilibili.roomPlaceholder')} />
              <p class="text-xs text-muted-foreground">{t('input.bilibili.roomIdHint')}</p>
            </div>
          {:else}
            <div class="grid gap-4 sm:grid-cols-2">
              <div class="space-y-2 sm:col-span-2">
                <Label for="bili-identity">{t('input.bilibili.identityCode')}</Label>
                <Input id="bili-identity" type="password" autocomplete="off" bind:value={config.sources.bilibili.identity_code} placeholder={t('input.bilibili.identityPlaceholder')} />
                <p class="text-xs text-muted-foreground">{t('input.bilibili.identityCodeHint')}</p>
              </div>
              <div class="space-y-2">
                <Label for="bili-appid">{t('input.bilibili.appId')}</Label>
                <Input id="bili-appid" bind:value={config.sources.bilibili.app_id} />
              </div>
              <div class="space-y-2">
                <Label for="bili-sign">{t('input.bilibili.signUrl')}</Label>
                <Input id="bili-sign" bind:value={config.sources.bilibili.sign_url} />
              </div>
            </div>
            <div class="flex items-start gap-2 rounded-lg border bg-muted/40 px-3 py-2.5 text-xs text-muted-foreground">
              <TriangleAlert class="mt-0.5 size-4 shrink-0" />
              <span>{t('input.bilibili.officialWarning')} {t('input.bilibili.signUrlHint')}</span>
            </div>
          {/if}

          <div class="space-y-2">
            <Label for="bili-cookie">{t('input.bilibili.cookie')}</Label>
            <div class="flex flex-col gap-2 sm:flex-row">
              <Input id="bili-cookie" type="password" autocomplete="off" bind:value={config.sources.bilibili.cookie} placeholder={t('input.bilibili.cookieHint')} />
              <Button variant="outline" class="shrink-0" disabled={loginPending !== ''} onclick={() => void onLogin('bilibili')}>
                {#if loginPending === 'bilibili'}<LoaderCircle class="size-3.5 animate-spin" />{:else}<LogIn class="size-3.5" />{/if}
                {t('input.bilibili.login')}
              </Button>
            </div>
            <p class="text-xs text-muted-foreground">{t('input.bilibili.cookieHint')} {t('common.loginTip')}</p>
          </div>

          <p class="border-t pt-3 text-xs text-muted-foreground">{t('input.bilibili.scope')}</p>
        </CardContent>
      </Card>
    </TabsContent>

    <TabsContent value="kuaishou">
      <Card>
        <CardHeader>
          <div class="space-y-1">
            <CardTitle>{t('input.kuaishou.title')}</CardTitle>
            <CardDescription>{t('input.kuaishou.description')}</CardDescription>
          </div>
          <CardAction>
            <Switch bind:checked={config.sources.kuaishou.enabled} aria-label={t('input.kuaishou.title')} />
          </CardAction>
        </CardHeader>
        <CardContent class="space-y-5">
          <div class="flex flex-wrap items-center justify-between gap-2 rounded-lg border bg-muted/40 px-3 py-2">
            <div class="flex flex-wrap items-center gap-2">
              {#if config.sources.kuaishou.enabled}
                <SourceStatusBadge
                  status={liveState?.sources.find((source) => source.id === 'kuaishou') ?? {
                    id: 'kuaishou',
                    platform: 'kuaishou',
                    method: config.sources.kuaishou.method,
                    state: 'connecting',
                    since: new Date().toISOString(),
                    attempts: 0
                  }}
                />
              {:else}
                <Badge variant="outline">{t('status.disabled')}</Badge>
              {/if}
              <Badge variant="secondary">{t(`method.kuaishou.${config.sources.kuaishou.method}`)}</Badge>
            </div>
            <Button
              variant="outline"
              size="sm"
              disabled={!config.sources.kuaishou.enabled || restarting === 'kuaishou'}
              onclick={() => void restart('kuaishou')}
            >
              {#if restarting === 'kuaishou'}<LoaderCircle class="size-3.5 animate-spin" />{:else}<RefreshCw class="size-3.5" />{/if}
              {t('common.restartSource')}
            </Button>
          </div>

          <div class="space-y-2">
            <Label>{t('input.kuaishou.method')}</Label>
            <div class="grid gap-2 sm:grid-cols-2">
              {#each [
                { value: 'web', title: t('input.kuaishou.methodWeb'), hint: t('input.kuaishou.methodWebHint') },
                { value: 'relay', title: t('input.kuaishou.methodRelay'), hint: t('input.kuaishou.methodRelayHint') }
              ] as method}
                <button
                  type="button"
                  onclick={() => (config.sources.kuaishou.method = method.value as 'web' | 'relay')}
                  class={cn(
                    'rounded-lg border bg-transparent px-3 py-2.5 text-left transition-colors',
                    config.sources.kuaishou.method === method.value ? 'border-ring bg-accent' : 'hover:bg-muted/50'
                  )}
                >
                  <span class="block text-sm font-medium">{method.title}</span>
                  <span class="mt-0.5 block text-xs text-muted-foreground">{method.hint}</span>
                </button>
              {/each}
            </div>
          </div>

          {#if config.sources.kuaishou.method === 'web'}
            <div class="space-y-2">
              <Label for="ks-room">{t('input.kuaishou.room')}</Label>
              <Input id="ks-room" bind:value={config.sources.kuaishou.room} placeholder={t('input.kuaishou.roomPlaceholder')} />
              <p class="text-xs text-muted-foreground">{t('input.kuaishou.roomHint')}</p>
            </div>
          {:else}
            <div class="grid gap-4 sm:grid-cols-2">
              <div class="space-y-2">
                <Label for="ks-relay">{t('input.kuaishou.relayUrl')}</Label>
                <Input id="ks-relay" bind:value={config.sources.kuaishou.relay_url} placeholder={t('input.kuaishou.relayPlaceholder')} />
              </div>
              <div class="space-y-2">
                <Label for="ks-token">{t('input.kuaishou.relayToken')}</Label>
                <Input id="ks-token" type="password" autocomplete="off" bind:value={config.sources.kuaishou.relay_token} />
              </div>
            </div>
            <p class="text-xs text-muted-foreground">{t('input.kuaishou.relayUrlHint')} {t('input.kuaishou.relayTokenHint')}</p>
          {/if}

          <div class="space-y-2">
            <Label for="ks-cookie">{t('input.kuaishou.cookie')}</Label>
            <div class="flex flex-col gap-2 sm:flex-row">
              <Input id="ks-cookie" type="password" autocomplete="off" bind:value={config.sources.kuaishou.cookie} placeholder={t('input.kuaishou.cookieHint')} />
              <Button variant="outline" class="shrink-0" disabled={loginPending !== ''} onclick={() => void onLogin('kuaishou')}>
                {#if loginPending === 'kuaishou'}<LoaderCircle class="size-3.5 animate-spin" />{:else}<LogIn class="size-3.5" />{/if}
                {t('input.kuaishou.login')}
              </Button>
            </div>
            <p class="text-xs text-muted-foreground">{t('input.kuaishou.cookieHint')} {t('common.loginTip')}</p>
          </div>

          <p class="border-t pt-3 text-xs text-muted-foreground">{t('input.kuaishou.scope')}</p>
        </CardContent>
      </Card>
    </TabsContent>
  </Tabs>

  <Card>
    <CardHeader>
      <CardTitle>{t('input.status.title')}</CardTitle>
      <CardDescription>{t('input.status.description')}</CardDescription>
    </CardHeader>
    <CardContent class="space-y-2">
      {#each visibleSources as source (source.id)}
        <div class="rounded-lg border px-3 py-2.5">
          <div class="flex flex-wrap items-center justify-between gap-2">
            <div class="flex items-center gap-2">
              <span class="text-sm font-medium">{t(`platform.${source.platform}`)}</span>
              <Badge variant="secondary">{methodLabel(source)}</Badge>
              <SourceStatusBadge status={source} compact />
            </div>
            {#if hasEventTime(source.last_event_at)}
              <span class="text-xs text-muted-foreground">{t('status.lastEvent', { time: shortTime(source.last_event_at) })}</span>
            {/if}
          </div>
          {#if source.detail}<p class="mt-1.5 text-xs text-muted-foreground">{source.detail}</p>{/if}
          {#if source.last_error && source.state !== 'online'}
            <p class="mt-1.5 text-xs text-destructive">{t('input.status.lastError')}：{source.last_error}</p>
          {/if}
          {#each source.warnings ?? [] as warning}
            <p class="mt-1.5 flex items-start gap-1.5 text-xs text-muted-foreground">
              <TriangleAlert class="mt-0.5 size-3.5 shrink-0" />
              <span>{warning}</span>
            </p>
          {/each}
        </div>
      {/each}
    </CardContent>
  </Card>
</div>
