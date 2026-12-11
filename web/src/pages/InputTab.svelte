<script lang="ts">
  import Circle from '@lucide/svelte/icons/circle';
  import ExternalLink from '@lucide/svelte/icons/external-link';
  import LoaderCircle from '@lucide/svelte/icons/loader-circle';
  import LogIn from '@lucide/svelte/icons/log-in';
  import RefreshCw from '@lucide/svelte/icons/refresh-cw';
  import SquareArrowOutUpRight from '@lucide/svelte/icons/square-arrow-out-up-right';
  import TriangleAlert from '@lucide/svelte/icons/triangle-alert';
  import { api } from '$lib/api';
  import { t } from '$lib/i18n';
  import type { AppConfig, Notify, StateResponse } from '$lib/types';
  import { cn } from '$lib/utils';
  import { Badge } from '$lib/components/ui/badge';
  import { Button } from '$lib/components/ui/button';
  import { Card, CardAction, CardContent, CardDescription, CardHeader, CardTitle } from '$lib/components/ui/card';
  import { Input } from '$lib/components/ui/input';
  import { Label } from '$lib/components/ui/label';
  import { Switch } from '$lib/components/ui/switch';
  import { Tabs, TabsContent, TabsList, TabsTrigger } from '$lib/components/ui/tabs';
  import TabsScroller from '$lib/components/TabsScroller.svelte';
  import PlatformIcon from '$lib/components/platform-icon.svelte';

  type Props = {
    config: AppConfig;
    liveState: StateResponse | null;
    loginPending: '' | 'bilibili' | 'kuaishou' | 'acfun';
    companionPending: boolean;
    dirty: boolean;
    onLogin: (platform: 'bilibili' | 'kuaishou' | 'acfun') => Promise<void>;
    onOpenCompanion: () => Promise<void>;
    notify: Notify;
  };

  let { config, liveState, loginPending, companionPending, dirty, onLogin, onOpenCompanion, notify }: Props = $props();
  let platformTab = $state('bilibili');
  let restarting = $state('');

  const bilibiliLoggedIn = $derived(config.sources.bilibili.cookie.trim() !== '');
  const kuaishouLoggedIn = $derived(config.sources.kuaishou.cookie.trim() !== '');
  const acfunLoggedIn = $derived(config.sources.acfun.cookie.trim() !== '');
  const bilibiliStatus = $derived(platformStatus('bilibili'));
  const kuaishouStatus = $derived(platformStatus('kuaishou'));
  const acfunStatus = $derived(platformStatus('acfun'));
  const youtubeStatus = $derived(platformStatus('youtube'));
  const twitchStatus = $derived(platformStatus('twitch'));

  function platformStatus(id: string): { dot: string; label: string } {
    const source = liveState?.sources.find((item) => item.id === id);
    if (!source) {
      return { dot: 'bg-muted-foreground/40', label: t('common.unknown') };
    }
    if (source.state === 'disabled') {
      return { dot: 'bg-muted-foreground/40', label: t('status.disabled') };
    }
    if (source.state === 'online') {
      return { dot: 'bg-[var(--success)]', label: t('status.online') };
    }
    const key = `status.${source.state}`;
    const label = t(key);
    return { dot: 'bg-destructive', label: label === key ? t('status.error') : label };
  }

  function commitYouTubePollInterval(): void {
    const value = config.sources.youtube.poll_interval_ms;
    if (Number.isFinite(value)) {
      config.sources.youtube.poll_interval_ms = Math.min(60000, Math.max(1000, Math.trunc(value)));
    }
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
    <TabsScroller variant="line">
      <TabsList variant="line" class="w-max min-w-full justify-start border-b pb-[5px]">
        <TabsTrigger value="bilibili" class="flex-none gap-2 px-3">
          <PlatformIcon platform="bilibili" />
          {t('platform.bilibili')}
          <span class={cn('size-2 rounded-full', bilibiliStatus.dot)} role="img" aria-label={bilibiliStatus.label} title={bilibiliStatus.label}></span>
        </TabsTrigger>
        <TabsTrigger value="kuaishou" class="flex-none gap-2 px-3">
          <PlatformIcon platform="kuaishou" />
          {t('platform.kuaishou')}
          <span class={cn('size-2 rounded-full', kuaishouStatus.dot)} role="img" aria-label={kuaishouStatus.label} title={kuaishouStatus.label}></span>
        </TabsTrigger>
        <TabsTrigger value="acfun" class="flex-none gap-2 px-3">
          <PlatformIcon platform="acfun" />
          {t('platform.acfun')}
          <span class={cn('size-2 rounded-full', acfunStatus.dot)} role="img" aria-label={acfunStatus.label} title={acfunStatus.label}></span>
        </TabsTrigger>
        <TabsTrigger value="youtube" class="flex-none gap-2 px-3">
          <PlatformIcon platform="youtube" />
          {t('platform.youtube')}
          <span class={cn('size-2 rounded-full', youtubeStatus.dot)} role="img" aria-label={youtubeStatus.label} title={youtubeStatus.label}></span>
        </TabsTrigger>
        <TabsTrigger value="twitch" class="flex-none gap-2 px-3">
          <PlatformIcon platform="twitch" />
          {t('platform.twitch')}
          <span class={cn('size-2 rounded-full', twitchStatus.dot)} role="img" aria-label={twitchStatus.label} title={twitchStatus.label}></span>
        </TabsTrigger>
      </TabsList>
    </TabsScroller>

    <TabsContent value="bilibili">
      <Card>
        <CardHeader>
          <div class="space-y-1">
            <div class="flex items-center gap-4">
              <CardTitle>{t('input.bilibili.title')}</CardTitle>
              <Switch bind:checked={config.sources.bilibili.enabled} aria-label={t('input.bilibili.title')} />
            </div>
            <CardDescription>{t('input.bilibili.description')}</CardDescription>
          </div>
          <CardAction>
            <Button
              variant="outline"
              size="sm"
              disabled={!config.sources.bilibili.enabled || restarting === 'bilibili'}
              onclick={() => void restart('bilibili')}
            >
              {#if restarting === 'bilibili'}<LoaderCircle class="size-3.5 animate-spin" />{:else}<RefreshCw class="size-3.5" />{/if}
              {t('common.restartSource')}
            </Button>
          </CardAction>
        </CardHeader>
        <CardContent class="space-y-5">
          <div class="space-y-2">
            <Label>{t('input.bilibili.method')}</Label>
            <div class="grid gap-2 sm:grid-cols-2">
              {#each [
                { value: 'official', title: t('input.bilibili.methodOfficial'), hint: t('input.bilibili.methodOfficialHint') },
                { value: 'web', title: t('input.bilibili.methodWeb'), hint: t('input.bilibili.methodWebHint') }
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
            {#if config.sources.bilibili.method === 'web'}
              <div class="flex flex-wrap items-center justify-between gap-2 rounded-lg border bg-muted/40 px-3 py-2">
                <Badge variant={bilibiliLoggedIn ? 'secondary' : 'outline'} class={bilibiliLoggedIn ? 'text-[var(--success)]' : ''}>
                  {#if bilibiliLoggedIn}<Circle class="fill-current" />{:else}<Circle />{/if}
                  {bilibiliLoggedIn ? t('common.loggedIn') : t('common.loggedOut')}
                </Badge>
                <Button variant="outline" size="sm" disabled={loginPending !== ''} onclick={() => void onLogin('bilibili')}>
                  {#if loginPending === 'bilibili'}<LoaderCircle class="size-3.5 animate-spin" />{:else}<LogIn class="size-3.5" />{/if}
                  {bilibiliLoggedIn ? t('common.relogin') : t('common.login')}
                </Button>
              </div>
            {/if}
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
                <p class="text-xs text-muted-foreground">{t('input.bilibili.signUrlHint')}</p>
              </div>
            </div>
          {/if}
          <div class="flex items-start gap-2 rounded-lg border bg-muted/40 px-3 py-2.5 text-xs text-muted-foreground">
            <TriangleAlert class="mt-0.5 size-4 shrink-0" />
            <div class="space-y-1">
              <p>{t('input.bilibili.noticeOfficial')}</p>
              <p>{t('input.bilibili.noticeWeb')}</p>
              <p>
                {t('input.bilibili.appIdCreditPrefix')}<a
                  class="inline-flex items-center gap-0.5 font-medium text-foreground underline decoration-border underline-offset-2 hover:decoration-foreground"
                  href="https://github.com/copyliu/bililive_dm"
                  target="_blank"
                  rel="noreferrer"
                >{t('input.bilibili.appIdCreditProject')}<ExternalLink class="size-3" /></a>{t('input.bilibili.appIdCreditSuffix')}
              </p>
            </div>
          </div>
        </CardContent>
      </Card>
    </TabsContent>

    <TabsContent value="kuaishou">
      <Card>
        <CardHeader>
          <div class="space-y-1">
            <div class="flex items-center gap-4">
              <CardTitle>{t('input.kuaishou.title')}</CardTitle>
              <Switch bind:checked={config.sources.kuaishou.enabled} aria-label={t('input.kuaishou.title')} />
            </div>
            <CardDescription>{t('input.kuaishou.description')}</CardDescription>
          </div>
          <CardAction>
            <Button
              variant="outline"
              size="sm"
              disabled={!config.sources.kuaishou.enabled || restarting === 'kuaishou'}
              onclick={() => void restart('kuaishou')}
            >
              {#if restarting === 'kuaishou'}<LoaderCircle class="size-3.5 animate-spin" />{:else}<RefreshCw class="size-3.5" />{/if}
              {t('common.restartSource')}
            </Button>
          </CardAction>
        </CardHeader>
        <CardContent class="space-y-5">
          <div class="space-y-2">
            <Label>{t('input.kuaishou.method')}</Label>
            <div class="grid gap-2 sm:grid-cols-3">
              {#each [
                { value: 'companion', title: t('input.kuaishou.methodCompanion'), hint: t('input.kuaishou.methodCompanionHint') },
                { value: 'relay', title: t('input.kuaishou.methodRelay'), hint: t('input.kuaishou.methodRelayHint') },
                { value: 'web', title: t('input.kuaishou.methodWeb'), hint: t('input.kuaishou.methodWebHint') }
              ] as method}
                <button
                  type="button"
                  onclick={() => (config.sources.kuaishou.method = method.value as 'web' | 'companion' | 'relay')}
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
            {#if config.sources.kuaishou.method === 'web'}
              <div class="flex flex-wrap items-center justify-between gap-2 rounded-lg border bg-muted/40 px-3 py-2">
                <Badge variant={kuaishouLoggedIn ? 'secondary' : 'outline'} class={kuaishouLoggedIn ? 'text-[var(--success)]' : ''}>
                  {#if kuaishouLoggedIn}<Circle class="fill-current" />{:else}<Circle />{/if}
                  {kuaishouLoggedIn ? t('common.loggedIn') : t('common.loggedOut')}
                </Badge>
                <Button variant="outline" size="sm" disabled={loginPending !== ''} onclick={() => void onLogin('kuaishou')}>
                  {#if loginPending === 'kuaishou'}<LoaderCircle class="size-3.5 animate-spin" />{:else}<LogIn class="size-3.5" />{/if}
                  {kuaishouLoggedIn ? t('common.relogin') : t('common.login')}
                </Button>
              </div>
            {:else if config.sources.kuaishou.method === 'companion'}
              <div class="flex flex-wrap items-center justify-between gap-2 rounded-lg border bg-muted/40 px-3 py-2">
                <div class="flex items-center gap-2">
                  <span class="text-xs text-muted-foreground">{t('input.kuaishou.connectionStatus')}</span>
                  <Badge variant="outline" class="gap-1.5">
                    <span class={cn('size-2 rounded-full', kuaishouStatus.dot)} role="img" aria-label={kuaishouStatus.label}></span>
                    {kuaishouStatus.label}
                  </Badge>
                </div>
                <Button variant="outline" size="sm" disabled={companionPending || dirty} onclick={() => void onOpenCompanion()}>
                  {#if !dirty}
                    {#if companionPending}<LoaderCircle class="size-3.5 animate-spin" />{:else}<SquareArrowOutUpRight class="size-3.5" />{/if}
                  {/if}
                  {dirty ? t('input.kuaishou.saveBeforeOpen') : t('input.kuaishou.openCompanion')}
                </Button>
              </div>
            {/if}
          </div>

          {#if config.sources.kuaishou.method === 'web'}
            <div class="space-y-2">
              <Label for="ks-room">{t('input.kuaishou.room')}</Label>
              <Input id="ks-room" bind:value={config.sources.kuaishou.room} placeholder={t('input.kuaishou.roomPlaceholder')} />
              <p class="text-xs text-muted-foreground">{t('input.kuaishou.roomHint')}</p>
            </div>
          {:else if config.sources.kuaishou.method === 'companion'}
            <div class="space-y-1">
              <div class="flex items-center gap-4">
                <p class="text-sm font-medium">{t('input.kuaishou.inject')}</p>
                <Switch bind:checked={config.sources.kuaishou.inject} aria-label={t('input.kuaishou.inject')} />
              </div>
              <p class="text-xs text-muted-foreground">{t('input.kuaishou.injectHint')}</p>
            </div>
            <div class="space-y-2">
              <Label for="ks-companion-exe">{t('input.kuaishou.companionExecutable')}</Label>
              <Input
                id="ks-companion-exe"
                bind:value={config.sources.kuaishou.executable}
                placeholder={t('input.kuaishou.companionExecutablePlaceholder')}
                class="font-mono text-xs"
              />
              <p class="text-xs text-muted-foreground">{t('input.kuaishou.companionExecutableHint')}</p>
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
          <div class="flex items-start gap-2 rounded-lg border bg-muted/40 px-3 py-2.5 text-xs text-muted-foreground">
            <TriangleAlert class="mt-0.5 size-4 shrink-0" />
            <div class="space-y-1">
              <p>{t('input.kuaishou.noticeCompanion')}</p>
              <p>{t('input.kuaishou.noticeWeb')}</p>
              <p>{t('input.kuaishou.noticeRelay')}</p>
            </div>
          </div>
        </CardContent>
      </Card>
    </TabsContent>

    <TabsContent value="acfun">
      <Card>
        <CardHeader>
          <div class="space-y-1">
            <div class="flex items-center gap-4">
              <CardTitle>{t('input.acfun.title')}</CardTitle>
              <Switch bind:checked={config.sources.acfun.enabled} aria-label={t('input.acfun.title')} />
            </div>
            <CardDescription>{t('input.acfun.description')}</CardDescription>
          </div>
          <CardAction>
            <Button
              variant="outline"
              size="sm"
              disabled={!config.sources.acfun.enabled || restarting === 'acfun'}
              onclick={() => void restart('acfun')}
            >
              {#if restarting === 'acfun'}<LoaderCircle class="size-3.5 animate-spin" />{:else}<RefreshCw class="size-3.5" />{/if}
              {t('common.restartSource')}
            </Button>
          </CardAction>
        </CardHeader>
        <CardContent class="space-y-5">
          <div class="space-y-2">
            <Label>{t('input.acfun.method')}</Label>
            <div class="grid gap-2 sm:grid-cols-2">
              {#each [
                { value: 'anonymous', title: t('input.acfun.methodAnonymous'), hint: t('input.acfun.methodAnonymousHint') },
                { value: 'login', title: t('input.acfun.methodLogin'), hint: t('input.acfun.methodLoginHint') }
              ] as method}
                <button
                  type="button"
                  onclick={() => (config.sources.acfun.method = method.value as 'anonymous' | 'login')}
                  class={cn(
                    'rounded-lg border bg-transparent px-3 py-2.5 text-left transition-colors',
                    config.sources.acfun.method === method.value ? 'border-ring bg-accent' : 'hover:bg-muted/50'
                  )}
                >
                  <span class="block text-sm font-medium">{method.title}</span>
                  <span class="mt-0.5 block text-xs text-muted-foreground">{method.hint}</span>
                </button>
              {/each}
            </div>
            {#if config.sources.acfun.method === 'login'}
              <div class="flex flex-wrap items-center justify-between gap-2 rounded-lg border bg-muted/40 px-3 py-2">
                <Badge variant={acfunLoggedIn ? 'secondary' : 'outline'} class={acfunLoggedIn ? 'text-[var(--success)]' : ''}>
                  {#if acfunLoggedIn}<Circle class="fill-current" />{:else}<Circle />{/if}
                  {acfunLoggedIn ? t('common.loggedIn') : t('common.loggedOut')}
                </Badge>
                <Button variant="outline" size="sm" disabled={loginPending !== ''} onclick={() => void onLogin('acfun')}>
                  {#if loginPending === 'acfun'}<LoaderCircle class="size-3.5 animate-spin" />{:else}<LogIn class="size-3.5" />{/if}
                  {acfunLoggedIn ? t('common.relogin') : t('common.login')}
                </Button>
              </div>
            {/if}
          </div>

          <div class="space-y-2">
            <Label for="ac-room">{t('input.acfun.room')}</Label>
            <Input id="ac-room" bind:value={config.sources.acfun.room} placeholder={t('input.acfun.roomPlaceholder')} />
            <p class="text-xs text-muted-foreground">{t('input.acfun.roomHint')}</p>
          </div>

          <div class="flex items-start gap-2 rounded-lg border bg-muted/40 px-3 py-2.5 text-xs text-muted-foreground">
            <TriangleAlert class="mt-0.5 size-4 shrink-0" />
            <div class="space-y-1">
              <p>{t('input.acfun.noticeAnonymous')}</p>
              <p>{t('input.acfun.noticeLogin')}</p>
            </div>
          </div>
        </CardContent>
      </Card>
    </TabsContent>

    <TabsContent value="youtube">
      <Card>
        <CardHeader>
          <div class="space-y-1">
            <div class="flex items-center gap-4">
              <CardTitle>{t('input.youtube.title')}</CardTitle>
              <Switch bind:checked={config.sources.youtube.enabled} aria-label={t('input.youtube.title')} />
            </div>
            <CardDescription>{t('input.youtube.description')}</CardDescription>
          </div>
          <CardAction>
            <Button
              variant="outline"
              size="sm"
              disabled={!config.sources.youtube.enabled || restarting === 'youtube'}
              onclick={() => void restart('youtube')}
            >
              {#if restarting === 'youtube'}<LoaderCircle class="size-3.5 animate-spin" />{:else}<RefreshCw class="size-3.5" />{/if}
              {t('common.restartSource')}
            </Button>
          </CardAction>
        </CardHeader>
        <CardContent class="space-y-5">
          <div class="space-y-2">
            <Label>{t('input.youtube.method')}</Label>
            <div class="grid gap-2 sm:grid-cols-2">
              {#each [
                { value: 'official', title: t('input.youtube.methodOfficial'), hint: t('input.youtube.methodOfficialHint') },
                { value: 'web', title: t('input.youtube.methodWeb'), hint: t('input.youtube.methodWebHint') }
              ] as method}
                <button
                  type="button"
                  onclick={() => (config.sources.youtube.method = method.value as 'official' | 'web')}
                  class={cn(
                    'rounded-lg border bg-transparent px-3 py-2.5 text-left transition-colors',
                    config.sources.youtube.method === method.value ? 'border-ring bg-accent' : 'hover:bg-muted/50'
                  )}
                >
                  <span class="block text-sm font-medium">{method.title}</span>
                  <span class="mt-0.5 block text-xs text-muted-foreground">{method.hint}</span>
                </button>
              {/each}
            </div>
          </div>

          <div class="space-y-2">
            <Label for="yt-target">{t('input.youtube.target')}</Label>
            <Input id="yt-target" bind:value={config.sources.youtube.target} placeholder={t('input.youtube.targetPlaceholder')} />
            <p class="text-xs text-muted-foreground">{t('input.youtube.targetHint')}</p>
          </div>

          {#if config.sources.youtube.method === 'official'}
            <div class="grid gap-4 sm:grid-cols-2">
              <div class="space-y-2">
                <Label for="yt-key">{t('input.youtube.apiKey')}</Label>
                <Input id="yt-key" type="password" autocomplete="off" bind:value={config.sources.youtube.api_key} />
                <p class="text-xs text-muted-foreground">{t('input.youtube.apiKeyHint')}</p>
              </div>
              <div class="space-y-2">
                <Label for="yt-interval">{t('input.youtube.pollInterval')}</Label>
                <Input id="yt-interval" type="number" step="500" min="1000" max="60000" bind:value={config.sources.youtube.poll_interval_ms} onblur={commitYouTubePollInterval} />
                <p class="text-xs text-muted-foreground">{t('input.youtube.pollIntervalHint')}</p>
              </div>
            </div>
          {:else}
            <div class="max-w-sm space-y-2">
              <Label for="yt-interval">{t('input.youtube.pollInterval')}</Label>
              <Input id="yt-interval" type="number" step="500" min="1000" max="60000" bind:value={config.sources.youtube.poll_interval_ms} onblur={commitYouTubePollInterval} />
              <p class="text-xs text-muted-foreground">{t('input.youtube.pollIntervalHint')}</p>
            </div>
          {/if}
          <div class="flex items-start gap-2 rounded-lg border bg-muted/40 px-3 py-2.5 text-xs text-muted-foreground">
            <TriangleAlert class="mt-0.5 size-4 shrink-0" />
            <div class="space-y-1">
              <p>{t('input.youtube.noticeOfficial')}</p>
              <p>{t('input.youtube.noticeWeb')}</p>
            </div>
          </div>
        </CardContent>
      </Card>
    </TabsContent>

    <TabsContent value="twitch">
      <Card>
        <CardHeader>
          <div class="space-y-1">
            <div class="flex items-center gap-4">
              <CardTitle>{t('input.twitch.title')}</CardTitle>
              <Switch bind:checked={config.sources.twitch.enabled} aria-label={t('input.twitch.title')} />
            </div>
            <CardDescription>{t('input.twitch.description')}</CardDescription>
          </div>
          <CardAction>
            <Button
              variant="outline"
              size="sm"
              disabled={!config.sources.twitch.enabled || restarting === 'twitch'}
              onclick={() => void restart('twitch')}
            >
              {#if restarting === 'twitch'}<LoaderCircle class="size-3.5 animate-spin" />{:else}<RefreshCw class="size-3.5" />{/if}
              {t('common.restartSource')}
            </Button>
          </CardAction>
        </CardHeader>
        <CardContent class="space-y-5">
          <div class="space-y-2">
            <Label>{t('input.twitch.method')}</Label>
            <div class="grid gap-2 sm:grid-cols-2">
              {#each [
                { value: 'eventsub', title: t('input.twitch.methodEventSub'), hint: t('input.twitch.methodEventSubHint') },
                { value: 'irc', title: t('input.twitch.methodIRC'), hint: t('input.twitch.methodIRCHint') }
              ] as method}
                <button
                  type="button"
                  onclick={() => (config.sources.twitch.method = method.value as 'eventsub' | 'irc')}
                  class={cn(
                    'rounded-lg border bg-transparent px-3 py-2.5 text-left transition-colors',
                    config.sources.twitch.method === method.value ? 'border-ring bg-accent' : 'hover:bg-muted/50'
                  )}
                >
                  <span class="block text-sm font-medium">{method.title}</span>
                  <span class="mt-0.5 block text-xs text-muted-foreground">{method.hint}</span>
                </button>
              {/each}
            </div>
          </div>

          <div class="space-y-2">
            <Label for="tw-channel">{t('input.twitch.channel')}</Label>
            <Input id="tw-channel" bind:value={config.sources.twitch.channel} placeholder={t('input.twitch.channelPlaceholder')} />
            <p class="text-xs text-muted-foreground">{t('input.twitch.channelHint')}</p>
          </div>

          <div class="space-y-2">
            <Label for="tw-token">{t('input.twitch.accessToken')}</Label>
            <Input id="tw-token" type="password" autocomplete="off" bind:value={config.sources.twitch.access_token} />
            <p class="text-xs text-muted-foreground">
              {config.sources.twitch.method === 'eventsub' ? t('input.twitch.accessTokenHintEventSub') : t('input.twitch.accessTokenHintIRC')}
            </p>
          </div>

          {#if config.sources.twitch.method === 'eventsub'}
            <div class="grid gap-4 sm:grid-cols-2">
              <div class="space-y-2">
                <Label for="tw-client">{t('input.twitch.clientId')}</Label>
                <Input id="tw-client" bind:value={config.sources.twitch.client_id} />
                <p class="text-xs text-muted-foreground">{t('input.twitch.clientIdHint')}</p>
              </div>
              <div class="space-y-2">
                <Label for="tw-secret">{t('input.twitch.clientSecret')}</Label>
                <Input id="tw-secret" type="password" autocomplete="off" bind:value={config.sources.twitch.client_secret} />
                <p class="text-xs text-muted-foreground">{t('input.twitch.clientSecretHint')}</p>
              </div>
            </div>
            <div class="space-y-2">
              <Label for="tw-refresh">{t('input.twitch.refreshToken')}</Label>
              <Input id="tw-refresh" type="password" autocomplete="off" bind:value={config.sources.twitch.refresh_token} />
              <p class="text-xs text-muted-foreground">{t('input.twitch.refreshTokenHint')}</p>
            </div>
          {:else}
            <div class="space-y-4 border-t pt-4">
              <div class="space-y-1">
                <p class="text-sm font-medium">{t('input.twitch.renewalTitle')}</p>
                <p class="text-xs text-muted-foreground">{t('input.twitch.renewalHint')}</p>
              </div>
              <div class="grid gap-4 sm:grid-cols-2">
                <div class="space-y-2">
                  <Label for="tw-client">{t('input.twitch.clientId')}</Label>
                  <Input id="tw-client" bind:value={config.sources.twitch.client_id} />
                  <p class="text-xs text-muted-foreground">{t('input.twitch.clientIdOptionalHint')}</p>
                </div>
                <div class="space-y-2">
                  <Label for="tw-secret">{t('input.twitch.clientSecret')}</Label>
                  <Input id="tw-secret" type="password" autocomplete="off" bind:value={config.sources.twitch.client_secret} />
                  <p class="text-xs text-muted-foreground">{t('input.twitch.clientSecretHint')}</p>
                </div>
              </div>
              <div class="space-y-2">
                <Label for="tw-refresh">{t('input.twitch.refreshToken')}</Label>
                <Input id="tw-refresh" type="password" autocomplete="off" bind:value={config.sources.twitch.refresh_token} />
                <p class="text-xs text-muted-foreground">{t('input.twitch.refreshTokenHint')}</p>
              </div>
            </div>
          {/if}
          <div class="flex items-start gap-2 rounded-lg border bg-muted/40 px-3 py-2.5 text-xs text-muted-foreground">
            <TriangleAlert class="mt-0.5 size-4 shrink-0" />
            <div class="space-y-1">
              <p>{t('input.twitch.noticeEventSub')}</p>
              <p>{t('input.twitch.noticeIRC')}</p>
            </div>
          </div>
        </CardContent>
      </Card>
    </TabsContent>
  </Tabs>
</div>
