<script lang="ts">
  import { onMount } from 'svelte';
  import Check from '@lucide/svelte/icons/check';
  import Copy from '@lucide/svelte/icons/copy';
  import LoaderCircle from '@lucide/svelte/icons/loader-circle';
  import RefreshCw from '@lucide/svelte/icons/refresh-cw';
  import { api } from '$lib/api';
  import { formatDuration, t } from '$lib/i18n';
  import type { AppConfig, Diagnostics, RuntimeInfo, StateResponse } from '$lib/types';
  import SourceStatusBadge from '$lib/components/source-status-badge.svelte';
  import { Badge } from '$lib/components/ui/badge';
  import { Button } from '$lib/components/ui/button';
  import { Card, CardAction, CardContent, CardDescription, CardHeader, CardTitle } from '$lib/components/ui/card';
  import { Input } from '$lib/components/ui/input';
  import { Label } from '$lib/components/ui/label';
  import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '$lib/components/ui/select';
  import { Separator } from '$lib/components/ui/separator';
  import { Switch } from '$lib/components/ui/switch';

  type Props = {
    config: AppConfig;
    runtime: RuntimeInfo | null;
    liveState: StateResponse | null;
    notify: (kind: 'success' | 'error' | 'info', text: string) => void;
  };

  let { config, runtime, liveState, notify }: Props = $props();

  let diagnostics = $state<Diagnostics | null>(null);
  let loadingDiagnostics = $state(false);
  let diagnosticError = $state('');
  let copied = $state(false);
  let copyTimer: number | undefined;
  const loginTimeoutSeconds = $derived(Math.max(10, Math.round(config.browser.login_timeout_ms / 1000)));

  const paths = $derived({
    config: runtime?.config_path ?? liveState?.server.config_path ?? '—',
    data: runtime?.data_dir ?? liveState?.server.data_dir ?? '—',
    database: runtime?.database_path ?? liveState?.server.database_path ?? '—',
    executable: runtime?.executable_path ?? '—'
  });
  const overrides = $derived(runtime?.overrides ?? liveState?.server.overrides ?? []);
  const visibleSources = $derived((diagnostics?.sources ?? []).filter((source) => source.id !== 'demo'));

  function methodLabelFor(platform: string, method: string): string {
    const key = `method.${platform}.${method}`;
    const value = t(key);
    const fallback: Record<string, string> = {
      web: t('method.bilibili.web'),
      relay: t('method.kuaishou.relay'),
      official: t('method.bilibili.official'),
      demo: t('method.demo.demo')
    };
    return value === key ? (fallback[method] ?? method) : value;
  }

  async function loadDiagnostics(): Promise<void> {
    loadingDiagnostics = true;
    diagnosticError = '';
    try {
      diagnostics = await api.diagnostics();
    } catch (error) {
      diagnosticError = error instanceof Error ? error.message : String(error);
      notify('error', t('settings.diagnostics.failed'));
    } finally {
      loadingDiagnostics = false;
    }
  }

  function bytesLabel(bytes: number): string {
    if (bytes >= 1024 * 1024) return t('settings.diagnostics.bytesMB', { value: (bytes / (1024 * 1024)).toFixed(1) });
    return t('settings.diagnostics.bytesKB', { value: Math.max(0, bytes / 1024).toFixed(1) });
  }

  async function copyDiagnostics(): Promise<void> {
    if (!diagnostics) return;
    try {
      await navigator.clipboard.writeText(JSON.stringify(diagnostics, null, 2));
      copied = true;
      notify('success', t('settings.diagnostics.copied'));
      window.clearTimeout(copyTimer);
      copyTimer = window.setTimeout(() => (copied = false), 2000);
    } catch {
      notify('error', t('settings.copyFailed'));
    }
  }

  onMount(() => {
    void loadDiagnostics();
    return () => window.clearTimeout(copyTimer);
  });
</script>

<div class="space-y-5">
  <div class="grid gap-5 lg:grid-cols-2">
    <Card>
      <CardHeader>
        <CardTitle>{t('settings.generalTitle')}</CardTitle>
        <CardDescription>{t('settings.generalHint')}</CardDescription>
      </CardHeader>
      <CardContent class="space-y-4">
        <div class="flex items-center justify-between gap-4 rounded-lg border p-3">
          <div>
            <p class="text-sm font-medium">{t('settings.debug')}</p>
            <p class="mt-0.5 text-xs text-muted-foreground">{t('settings.debugHint')}</p>
          </div>
          <Switch bind:checked={config.app.debug} aria-label={t('settings.debug')} />
        </div>

        <div class="grid gap-3 sm:grid-cols-[1fr_170px]">
          <div class="space-y-2">
            <Label for="server-host">{t('settings.host')}</Label>
            <Input id="server-host" bind:value={config.server.host} class="font-mono" />
          </div>
          <div class="space-y-2">
            <div class="flex flex-wrap items-center justify-between gap-1">
              <Label for="server-port">{t('settings.port')}</Label>
              <Badge variant="outline">{t('settings.restartBadge')}</Badge>
            </div>
            <Input id="server-port" type="number" min="1" max="65535" bind:value={config.server.port} />
          </div>
        </div>
        <p class="text-xs text-muted-foreground">{t('settings.hostHint')} {t('settings.restartNeededHint')}</p>

        <Separator />

        <div class="flex items-center justify-between gap-4">
          <div>
            <p class="text-sm font-medium">{t('settings.autoOpen')}</p>
            <p class="mt-0.5 text-xs text-muted-foreground">{t('settings.autoOpenHint')}</p>
          </div>
          <Switch bind:checked={config.server.auto_open} aria-label={t('settings.autoOpen')} />
        </div>

        <div class="space-y-2">
          <Label for="open-path">{t('settings.openPath')}</Label>
          <Select type="single" bind:value={config.server.open_path}>
            <SelectTrigger class="w-full">
              <SelectValue>{config.server.open_path === '/overlay' ? t('settings.openPathOverlay') : t('settings.openPathConsole')}</SelectValue>
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="/" label={t('settings.openPathConsole')}>{t('settings.openPathConsole')}</SelectItem>
              <SelectItem value="/overlay" label={t('settings.openPathOverlay')}>{t('settings.openPathOverlay')}</SelectItem>
            </SelectContent>
          </Select>
          <p class="text-xs text-muted-foreground">{t('settings.openPathHint')}</p>
        </div>
      </CardContent>
    </Card>

    <Card>
      <CardHeader>
        <CardTitle>{t('settings.browserTitle')}</CardTitle>
        <CardDescription>{t('settings.browserDescription')}</CardDescription>
      </CardHeader>
      <CardContent class="space-y-4">
        <div class="space-y-2">
          <Label for="browser-exe">{t('settings.browserExecutable')}</Label>
          <Input id="browser-exe" bind:value={config.browser.executable} placeholder={t('settings.browserExecutablePlaceholder')} class="font-mono text-xs" />
          <p class="text-xs text-muted-foreground">{t('settings.browserExecutableHint')}</p>
        </div>
        <div class="space-y-2">
          <Label for="browser-timeout">{t('settings.loginTimeout')}</Label>
          <div class="flex items-center gap-2">
            <Input
              id="browser-timeout"
              type="number"
              min="10"
              step="1"
              value={loginTimeoutSeconds}
              oninput={(event) => (config.browser.login_timeout_ms = Math.max(10, Number(event.currentTarget.value) || 10) * 1000)}
            />
            <span class="shrink-0 text-xs text-muted-foreground">{t('common.unitSeconds')}</span>
          </div>
          <p class="text-xs text-muted-foreground">{t('settings.loginTimeoutHint')}</p>
        </div>
      </CardContent>
    </Card>
  </div>

  <Card>
    <CardHeader>
      <CardTitle>{t('settings.pathsTitle')}</CardTitle>
      <CardDescription>{t('settings.pathsHint')}</CardDescription>
    </CardHeader>
    <CardContent class="space-y-2">
      {#each [
        { label: t('settings.configPath'), value: paths.config },
        { label: t('settings.dataDir'), value: paths.data },
        { label: t('settings.databasePath'), value: paths.database },
        { label: t('settings.executablePath'), value: paths.executable }
      ] as item}
        <div class="flex flex-col gap-1 rounded-lg border bg-muted/30 px-3 py-2 sm:flex-row sm:items-center sm:gap-4">
          <span class="w-24 shrink-0 text-xs text-muted-foreground">{item.label}</span>
          <code class="min-w-0 break-all font-mono text-xs">{item.value}</code>
        </div>
      {/each}
      {#if overrides.length > 0}
        <p class="pt-1 text-xs text-muted-foreground">{t('settings.runtimeOverrideHint', { items: overrides.join('、') })}</p>
      {:else}
        <p class="pt-1 text-xs text-muted-foreground">{t('settings.diagnostics.noOverrides')}</p>
      {/if}
    </CardContent>
  </Card>

  <Card>
    <CardHeader>
      <div>
        <CardTitle>{t('settings.diagnosticsTitle')}</CardTitle>
        <CardDescription>{t('settings.diagnosticsDescription')}</CardDescription>
      </div>
      <CardAction class="flex items-center gap-2">
        <Button variant="outline" size="icon-sm" disabled={loadingDiagnostics} onclick={() => void loadDiagnostics()} aria-label={t('settings.diagnostics.refresh')}>
          {#if loadingDiagnostics}<LoaderCircle class="size-3.5 animate-spin" />{:else}<RefreshCw class="size-3.5" />{/if}
        </Button>
        <Button variant="outline" size="sm" disabled={!diagnostics} onclick={() => void copyDiagnostics()}>
          {#if copied}<Check class="size-3.5" />{:else}<Copy class="size-3.5" />{/if}
          {t('settings.diagnostics.copy')}
        </Button>
      </CardAction>
    </CardHeader>
    <CardContent class="space-y-4">
      {#if diagnosticError}
        <div class="rounded-lg border px-3 py-2.5 text-sm text-destructive">{t('settings.diagnostics.failed')}：{diagnosticError}</div>
      {/if}

      {#if diagnostics}
        <div class="grid gap-2 sm:grid-cols-2 lg:grid-cols-4">
          {#each [
            { label: t('settings.diagnostics.version'), value: diagnostics.version },
            { label: t('settings.diagnostics.commit'), value: diagnostics.commit },
            { label: t('settings.diagnostics.go'), value: diagnostics.go_version },
            { label: t('settings.diagnostics.system'), value: `${diagnostics.os} / ${diagnostics.arch}` },
            { label: t('settings.diagnostics.uptime'), value: formatDuration(diagnostics.uptime_seconds) },
            { label: t('settings.diagnostics.host'), value: `${diagnostics.host}:${diagnostics.port}` },
            { label: t('settings.diagnostics.sources'), value: `${visibleSources.filter((source) => source.state === 'online').length}` },
            { label: t('settings.diagnostics.engine'), value: `${diagnostics.engine.total_out}` },
            { label: t('settings.diagnostics.dropped'), value: `${diagnostics.engine.dropped}` },
            { label: t('settings.diagnostics.present'), value: `${diagnostics.engine.present}` },
            { label: t('settings.diagnostics.webClients'), value: `${diagnostics.web_consumer.clients}` },
            { label: t('settings.diagnostics.oscSent'), value: `${diagnostics.osc_consumer.sent}` },
            { label: t('settings.diagnostics.mappings'), value: `${diagnostics.mapping_total - (diagnostics.mapping_counts.demo ?? 0)}` },
            { label: t('settings.diagnostics.dbSize'), value: bytesLabel(diagnostics.database_bytes) },
            { label: t('settings.diagnostics.goroutines'), value: `${diagnostics.goroutines}` },
            { label: t('settings.diagnostics.memory'), value: t('settings.diagnostics.memoryValue', { value: (diagnostics.memory_alloc / (1024 * 1024)).toFixed(1) }) }
          ] as metric}
            <div class="rounded-lg border px-3 py-2.5">
              <p class="text-xs text-muted-foreground">{metric.label}</p>
              <p class="mt-1 truncate font-mono text-xs">{metric.value}</p>
            </div>
          {/each}
        </div>

        <Separator />

        <div class="space-y-2">
          <div class="flex flex-wrap items-center justify-between gap-2">
            <p class="text-sm font-medium">{t('settings.diagnostics.sourceStatus')}</p>
            <span class="text-xs text-muted-foreground">{t('settings.diagnostics.buildTime')}：{diagnostics.build_time}</span>
          </div>
          {#if visibleSources.length === 0}
            <p class="text-sm text-muted-foreground">{t('settings.diagnostics.sourceNone')}</p>
          {:else}
            <div class="grid gap-2 sm:grid-cols-2">
              {#each visibleSources as source (source.id)}
                <div class="flex flex-wrap items-center justify-between gap-2 rounded-lg border px-3 py-2.5">
                  <div class="flex items-center gap-2">
                    <span class="text-sm">{t(`platform.${source.platform}`)}</span>
                    <span class="text-xs text-muted-foreground">{methodLabelFor(source.platform, source.method)}</span>
                  </div>
                  <SourceStatusBadge status={source} compact />
                </div>
              {/each}
            </div>
          {/if}
        </div>

        <p class="text-xs text-muted-foreground">{t('settings.diagnostics.refreshHint')}</p>
      {:else if loadingDiagnostics}
        <div class="flex items-center justify-center gap-2 py-10 text-sm text-muted-foreground">
          <LoaderCircle class="size-4 animate-spin" />
          {t('common.loading')}
        </div>
      {/if}
    </CardContent>
  </Card>
</div>
