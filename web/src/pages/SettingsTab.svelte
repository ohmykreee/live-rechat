<script lang="ts">
  import { untrack } from "svelte";
  import Activity from "@lucide/svelte/icons/activity";
  import ArrowUp from "@lucide/svelte/icons/arrow-up";
  import Cable from "@lucide/svelte/icons/cable";
  import Check from "@lucide/svelte/icons/check";
  import CircleAlert from "@lucide/svelte/icons/circle-alert";
  import ExternalLink from "@lucide/svelte/icons/external-link";
  import FileKey from "@lucide/svelte/icons/file-key";
  import Gift from "@lucide/svelte/icons/gift";
  import Globe from "@lucide/svelte/icons/globe";
  import LoaderCircle from "@lucide/svelte/icons/loader-circle";
  import RefreshCw from "@lucide/svelte/icons/refresh-cw";
  import Settings2 from "@lucide/svelte/icons/settings-2";
  import ShieldCheck from "@lucide/svelte/icons/shield-check";
  import Trash from "@lucide/svelte/icons/trash";
  import Upload from "@lucide/svelte/icons/upload";
  import { ApiError, api } from "$lib/api";
  import { formatDuration, t } from "$lib/i18n";
  import { projectURL } from "$lib/project";
  import type {
    AppConfig,
    Diagnostics,
    Notify,
    RuntimeInfo,
    StateResponse,
    UpdateStatus,
  } from "$lib/types";
  import LanguageSelect from "$lib/components/LanguageSelect.svelte";
  import ThemeSelect from "$lib/components/ThemeSelect.svelte";
  import { Badge } from "$lib/components/ui/badge";
  import { Button } from "$lib/components/ui/button";
  import {
    Card,
    CardAction,
    CardContent,
    CardDescription,
    CardHeader,
    CardTitle,
  } from "$lib/components/ui/card";
  import { Input } from "$lib/components/ui/input";
  import { Label } from "$lib/components/ui/label";
  import {
    Select,
    SelectContent,
    SelectItem,
    SelectTrigger,
    SelectValue,
  } from "$lib/components/ui/select";
  import { Separator } from "$lib/components/ui/separator";
  import { Switch } from "$lib/components/ui/switch";
  import {
    Tabs,
    TabsContent,
    TabsList,
    TabsTrigger,
  } from "$lib/components/ui/tabs";
  import TabsScroller from "$lib/components/TabsScroller.svelte";

  type Props = {
    config: AppConfig;
    runtime: RuntimeInfo | null;
    liveState: StateResponse | null;
    notify: Notify;
    onUpdateChecked: (status: UpdateStatus) => void;
  };

  let { config, runtime, liveState, notify, onUpdateChecked }: Props = $props();

  let sectionTab = $state("general");
  let diagnostics = $state<Diagnostics | null>(null);
  let loadingDiagnostics = $state(false);
  let diagnosticError = $state("");
  let refreshingGifts = $state(false);
  let fixingFirewall = $state(false);
  let certInput: HTMLInputElement | undefined = $state();
  let keyInput: HTMLInputElement | undefined = $state();
  let certFileName = $state("");
  let keyFileName = $state("");
  let updateOverride = $state<UpdateStatus | null>(null);
  let checkingUpdate = $state(false);
  const loginTimeoutSeconds = $derived(
    Math.max(10, Math.round(config.browser.login_timeout_ms / 1000)),
  );

  const externalCert = $derived(
    Boolean(config.server.tls_cert_file || config.server.tls_key_file),
  );
  const httpsIncomplete = $derived(
    config.server.https &&
      !externalCert &&
      (!config.server.tls_cert_pem || !config.server.tls_key_pem),
  );

  const paths = $derived({
    config: runtime?.config_path ?? liveState?.server.config_path ?? "—",
    data: runtime?.data_dir ?? liveState?.server.data_dir ?? "—",
    database: runtime?.database_path ?? liveState?.server.database_path ?? "—",
    executable: runtime?.executable_path ?? "—",
  });
  const overrides = $derived(
    runtime?.overrides ?? liveState?.server.overrides ?? [],
  );
  const firewallFixAvailable = $derived(
    liveState?.server.firewall_fix ?? false,
  );
  const firewallFixDisabled = $derived(isLoopbackHost(config.server.host));
  const visibleSources = $derived(
    (diagnostics?.sources ?? []).filter((source) => source.id !== "demo"),
  );
  const updateStatus = $derived(updateOverride ?? liveState?.update ?? null);
  const updateReleaseURL = $derived(
    updateStatus?.release_url || `${projectURL}/releases/latest`,
  );

  function isLoopbackHost(host: string): boolean {
    const value = host.trim().toLowerCase();
    if (value === "localhost") return true;
    const bare =
      value.startsWith("[") && value.endsWith("]") ? value.slice(1, -1) : value;
    if (bare === "::1" || bare === "0:0:0:0:0:0:0:1") return true;
    const ipv4 = bare.startsWith("::ffff:") ? bare.slice(7) : bare;
    const parts = ipv4.split(".");
    return (
      parts.length === 4 &&
      parts.every((part) => /^\d{1,3}$/.test(part)) &&
      Number(parts[0]) === 127
    );
  }

  async function loadDiagnostics(): Promise<void> {
    if (loadingDiagnostics) return;
    loadingDiagnostics = true;
    diagnosticError = "";
    try {
      diagnostics = await api.diagnostics();
    } catch (error) {
      diagnosticError = error instanceof Error ? error.message : String(error);
      notify("error", t("settings.diagnostics.failed"));
    } finally {
      loadingDiagnostics = false;
    }
  }

  function bytesLabel(bytes: number): string {
    if (bytes >= 1024 * 1024)
      return t("settings.diagnostics.bytesMB", {
        value: (bytes / (1024 * 1024)).toFixed(1),
      });
    return t("settings.diagnostics.bytesKB", {
      value: Math.max(0, bytes / 1024).toFixed(1),
    });
  }

  async function refreshGifts(): Promise<void> {
    if (refreshingGifts) return;
    refreshingGifts = true;
    try {
      const result = await api.refreshGiftCatalog();
      if (result.failures.length > 0) {
        const message = result.failures
          .map(
            (failure) =>
              `${t(`platform.${failure.platform}`)}: ${failure.message}`,
          )
          .join("; ");
        notify(
          "error",
          t(
            result.platforms.length > 0
              ? "settings.giftsRefreshPartial"
              : "settings.giftsRefreshFailed",
            { message },
          ),
        );
        return;
      }
      notify("success", t("settings.giftsRefreshed"));
    } catch (error) {
      const message = error instanceof Error ? error.message : String(error);
      notify("error", t("settings.giftsRefreshFailed", { message }));
    } finally {
      refreshingGifts = false;
    }
  }

  async function checkUpdate(): Promise<void> {
    if (checkingUpdate) return;
    checkingUpdate = true;
    try {
      const status = await api.checkUpdate();
      updateOverride = status;
      onUpdateChecked(status);
    } catch (error) {
      const message = error instanceof Error ? error.message : String(error);
      notify("error", t("settings.update.refreshFailed", { message }));
    } finally {
      checkingUpdate = false;
    }
  }

  async function fixFirewall(): Promise<void> {
    if (fixingFirewall) return;
    fixingFirewall = true;
    try {
      const result = await api.fixFirewall();
      notify("success", t("settings.firewallFixed", { port: result.port }));
    } catch (error) {
      const message = error instanceof Error ? error.message : String(error);
      if (error instanceof ApiError && error.code === "firewall_cancelled") {
        notify("error", t("settings.firewallCancelled"));
      } else if (
        error instanceof ApiError &&
        error.code === "firewall_local_only"
      ) {
        notify("error", t("settings.firewallLocalOnly"));
      } else if (error instanceof ApiError && error.code === "loopback_only") {
        notify("error", t("settings.firewallLoopback"));
      } else if (
        error instanceof ApiError &&
        error.code === "firewall_unsupported"
      ) {
        notify("error", t("settings.firewallUnsupported"));
      } else {
        notify("error", t("settings.firewallFixFailed", { message }));
      }
    } finally {
      fixingFirewall = false;
    }
  }

  function logLevelLabel(level: string): string {
    const key = `settings.logLevel${level.charAt(0).toUpperCase()}${level.slice(1)}`;
    const value = t(key);
    return value === key ? level : value;
  }

  async function importCertificate(
    event: Event,
    kind: "cert" | "key",
  ): Promise<void> {
    const input = event.currentTarget as HTMLInputElement;
    const file = input.files?.[0];
    input.value = "";
    if (!file) return;
    if (file.size > 512 * 1024) {
      notify(
        "error",
        t("settings.certReadFailed", { message: t("settings.certTooLarge") }),
      );
      return;
    }
    let text = "";
    try {
      text = await file.text();
    } catch (error) {
      const message = error instanceof Error ? error.message : String(error);
      notify("error", t("settings.certReadFailed", { message }));
      return;
    }
    const normalized = text.replace(/\r\n?/g, "\n").trim();
    if (
      kind === "cert" &&
      !normalized.includes("-----BEGIN CERTIFICATE-----")
    ) {
      notify("error", t("settings.certInvalid"));
      return;
    }
    if (
      kind === "key" &&
      !/-----BEGIN [A-Z0-9 ]*PRIVATE KEY-----/.test(normalized)
    ) {
      notify("error", t("settings.keyInvalid"));
      return;
    }
    if (kind === "cert") {
      config.server.tls_cert_pem = `${normalized}\n`;
      certFileName = file.name;
    } else {
      config.server.tls_key_pem = `${normalized}\n`;
      keyFileName = file.name;
    }
    notify("info", t("settings.certImportedHint"));
  }

  function clearCertificate(): void {
    config.server.tls_cert_pem = "";
    config.server.tls_key_pem = "";
    config.server.https = false;
    certFileName = "";
    keyFileName = "";
    notify("info", t("settings.certCleared"));
  }

  $effect(() => {
    if (sectionTab !== "diagnostics") return;
    // Entering diagnostics refreshes both the diagnostics and the version
    // check. Untrack the helpers' loading flags so toggling them does not
    // schedule another refresh.
    untrack(() => {
      void loadDiagnostics();
      void checkUpdate();
    });
  });
</script>

{#snippet restartBadge()}
  <Badge variant="outline" class="shrink-0">{t("settings.restartBadge")}</Badge>
{/snippet}

<Tabs bind:value={sectionTab} class="gap-4">
  <TabsScroller variant="line">
    <TabsList
      variant="line"
      class="w-max min-w-full justify-start border-b pb-[5px]"
    >
      <TabsTrigger value="general" class="flex-none gap-2 px-3">
        <Settings2 class="size-3.5" />
        {t("settings.generalTitle")}
      </TabsTrigger>
      <TabsTrigger value="connection" class="flex-none gap-2 px-3">
        <Cable class="size-3.5" />
        {t("settings.connectionTitle")}
      </TabsTrigger>
      <TabsTrigger value="browser" class="flex-none gap-2 px-3">
        <Globe class="size-3.5" />
        {t("settings.browserAutomationTitle")}
      </TabsTrigger>
      <TabsTrigger value="diagnostics" class="flex-none gap-2 px-3">
        <Activity class="size-3.5" />
        {t("settings.diagnosticsTitle")}
      </TabsTrigger>
    </TabsList>
  </TabsScroller>

  <TabsContent value="general">
    <Card>
      <CardHeader>
        <CardTitle>{t("settings.generalTitle")}</CardTitle>
        <CardDescription>{t("settings.generalHint")}</CardDescription>
      </CardHeader>
      <CardContent class="space-y-4">
        <div class="space-y-2">
          <p class="text-sm font-medium">{t("settings.themeTitle")}</p>
          <p class="text-xs text-muted-foreground">{t("settings.themeHint")}</p>
          <ThemeSelect
            bind:value={config.app.theme}
            label={t("settings.themeTitle")}
          />
        </div>

        <div class="space-y-2">
          <p class="text-sm font-medium">{t("settings.languageTitle")}</p>
          <p class="text-xs text-muted-foreground">
            {t("settings.languageHint")}
          </p>
          <LanguageSelect
            bind:value={config.app.language}
            label={t("settings.languageTitle")}
          />
        </div>

        <Separator />

        <div class="flex items-start justify-between gap-4">
          <div>
            <p class="text-sm font-medium">{t("settings.gifts")}</p>
            <p class="mt-0.5 text-xs text-muted-foreground">
              {t("settings.giftsHint")}
            </p>
          </div>
          <Button
            variant="outline"
            size="sm"
            disabled={refreshingGifts}
            onclick={() => void refreshGifts()}
          >
            {#if refreshingGifts}
              <LoaderCircle class="size-3.5 animate-spin" />
            {:else}
              <Gift class="size-3.5" />
            {/if}
            {refreshingGifts
              ? t("settings.giftsRefreshing")
              : t("settings.refreshGifts")}
          </Button>
        </div>

        <Separator />

        <div class="space-y-3">
          <p class="text-sm font-medium">{t("settings.logTitle")}</p>
          <div class="grid gap-4 sm:grid-cols-2">
            <div class="space-y-2">
              <div class="flex h-5 items-center">
                <Label for="log-level">{t("settings.logLevel")}</Label>
              </div>
              <Select type="single" bind:value={config.app.loglevel}>
                <SelectTrigger id="log-level" class="w-full">
                  <SelectValue>
                    {logLevelLabel(config.app.loglevel)}
                  </SelectValue>
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value="debug" label={t("settings.logLevelDebug")}>
                    {t("settings.logLevelDebug")}
                  </SelectItem>
                  <SelectItem value="info" label={t("settings.logLevelInfo")}>
                    {t("settings.logLevelInfo")}
                  </SelectItem>
                  <SelectItem value="warn" label={t("settings.logLevelWarn")}>
                    {t("settings.logLevelWarn")}
                  </SelectItem>
                  <SelectItem value="error" label={t("settings.logLevelError")}>
                    {t("settings.logLevelError")}
                  </SelectItem>
                </SelectContent>
              </Select>
              <p class="text-xs text-muted-foreground">
                {t("settings.logLevelHint")}
              </p>
            </div>
            <div class="space-y-2">
              <div class="flex h-5 items-center gap-2">
                <Label for="log-output">{t("settings.logOutput")}</Label>
                {@render restartBadge()}
              </div>
              <Select type="single" bind:value={config.app.log_output}>
                <SelectTrigger id="log-output" class="w-full">
                  <SelectValue>
                    {config.app.log_output === "stdout"
                      ? t("settings.logOutputStdout")
                      : t("settings.logOutputFile")}
                  </SelectValue>
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value="file" label={t("settings.logOutputFile")}>
                    {t("settings.logOutputFile")}
                  </SelectItem>
                  <SelectItem
                    value="stdout"
                    label={t("settings.logOutputStdout")}
                  >
                    {t("settings.logOutputStdout")}
                  </SelectItem>
                </SelectContent>
              </Select>
              <p class="text-xs text-muted-foreground">
                {t("settings.logOutputHint")}
              </p>
            </div>
          </div>
          {#if config.app.log_output === "file"}
            <div class="grid gap-4 sm:grid-cols-2">
              <div class="space-y-2">
                <Label for="log-dir">{t("settings.logDir")}</Label>
                <Input
                  id="log-dir"
                  bind:value={config.app.log_dir}
                  placeholder={t("settings.logDirPlaceholder")}
                  class="font-mono text-xs"
                />
                <p class="text-xs text-muted-foreground">
                  {t("settings.logDirHint")}
                </p>
              </div>
              <div class="space-y-2">
                <Label for="log-max">{t("settings.logMax")}</Label>
                <Input
                  id="log-max"
                  type="number"
                  min="1"
                  max="1024"
                  step="1"
                  bind:value={config.app.log_max_mb}
                  onblur={() => {
                    const value = config.app.log_max_mb;
                    if (Number.isFinite(value))
                      config.app.log_max_mb = Math.min(
                        1024,
                        Math.max(1, Math.trunc(value)),
                      );
                  }}
                />
                <p class="text-xs text-muted-foreground">
                  {t("settings.logMaxHint")}
                </p>
              </div>
            </div>
          {/if}
        </div>
      </CardContent>
    </Card>
  </TabsContent>

  <TabsContent value="connection">
    <Card>
      <CardHeader>
        <CardTitle>{t("settings.connectionTitle")}</CardTitle>
        <CardDescription>{t("settings.connectionHint")}</CardDescription>
      </CardHeader>
      <CardContent class="space-y-4">
        <div class="grid gap-3 sm:grid-cols-[1fr_170px]">
          <div class="space-y-2">
            <div class="flex h-5 items-center gap-2">
              <Label for="server-host">{t("settings.host")}</Label>
              {@render restartBadge()}
            </div>
            <Input
              id="server-host"
              bind:value={config.server.host}
              class="font-mono"
            />
          </div>
          <div class="space-y-2">
            <div class="flex h-5 items-center">
              <Label for="server-port">{t("settings.port")}</Label>
            </div>
            <Input
              id="server-port"
              type="number"
              min="1"
              max="65535"
              step="1"
              bind:value={config.server.port}
              onblur={() => {
                const value = config.server.port;
                if (Number.isFinite(value))
                  config.server.port = Math.trunc(value);
              }}
            />
          </div>
        </div>
        <p class="text-xs text-muted-foreground">{t("settings.hostHint")}</p>

        {#if firewallFixAvailable}
          <div>
            <Button
              variant="outline"
              size="sm"
              disabled={fixingFirewall || firewallFixDisabled}
              onclick={() => void fixFirewall()}
            >
              {#if fixingFirewall}
                <LoaderCircle class="size-3.5 animate-spin" />
              {:else}
                <ShieldCheck class="size-3.5" />
              {/if}
              {fixingFirewall
                ? t("settings.firewallFixing")
                : t("settings.firewallFix")}
            </Button>
          </div>
        {/if}

        <Separator />

        <div class="space-y-3">
          <div class="space-y-1">
            <div class="flex items-center gap-4">
              <div class="flex h-5 items-center gap-2">
                <p class="text-sm font-medium">{t("settings.httpsTitle")}</p>
                {@render restartBadge()}
              </div>
              <Switch
                bind:checked={config.server.https}
                aria-label={t("settings.httpsEnabled")}
              />
            </div>
            <p class="text-xs text-muted-foreground">
              {t("settings.httpsHint")}
            </p>
          </div>
          {#if httpsIncomplete}
            <p class="text-xs text-destructive">{t("settings.httpsMissing")}</p>
          {/if}
          <div class="space-y-3 rounded-lg border px-3 py-3">
            <div class="flex items-center gap-2">
              <FileKey class="size-4 text-muted-foreground" />
              <p class="text-sm font-medium">{t("settings.certTitle")}</p>
            </div>
            <div class="flex flex-wrap items-center justify-between gap-2">
              <div class="min-w-0">
                <p class="text-sm">{t("settings.certLabel")}</p>
                <p
                  class="truncate text-xs text-muted-foreground"
                  class:font-mono={externalCert}
                  title={config.server.tls_cert_file || undefined}
                >
                  {externalCert
                    ? config.server.tls_cert_file
                    : config.server.tls_cert_pem
                      ? certFileName || t("settings.certImported")
                      : t("settings.certNotImported")}
                </p>
              </div>
              {#if !externalCert}
                <Button
                  variant="outline"
                  size="sm"
                  aria-label={`${t("settings.certLabel")} ${t("settings.certChoose")}`}
                  onclick={() => certInput?.click()}
                >
                  <Upload class="size-3.5" />
                  {t("settings.certChoose")}
                </Button>
              {/if}
            </div>
            {#if !externalCert}
              <input
                bind:this={certInput}
                class="hidden"
                type="file"
                accept=".pem,.crt,.cer"
                onchange={(event) => void importCertificate(event, "cert")}
              />
            {/if}
            <Separator />
            <div class="flex flex-wrap items-center justify-between gap-2">
              <div class="min-w-0">
                <p class="text-sm">{t("settings.keyLabel")}</p>
                <p
                  class="truncate text-xs text-muted-foreground"
                  class:font-mono={externalCert}
                  title={config.server.tls_key_file || undefined}
                >
                  {externalCert
                    ? config.server.tls_key_file
                    : config.server.tls_key_pem
                      ? keyFileName || t("settings.certImported")
                      : t("settings.certNotImported")}
                </p>
              </div>
              {#if !externalCert}
                <Button
                  variant="outline"
                  size="sm"
                  aria-label={`${t("settings.keyLabel")} ${t("settings.certChoose")}`}
                  onclick={() => keyInput?.click()}
                >
                  <Upload class="size-3.5" />
                  {t("settings.certChoose")}
                </Button>
              {/if}
            </div>
            {#if !externalCert}
              <input
                bind:this={keyInput}
                class="hidden"
                type="file"
                accept=".pem,.key"
                onchange={(event) => void importCertificate(event, "key")}
              />
            {/if}
            {#if !externalCert && (config.server.tls_cert_pem || config.server.tls_key_pem)}
              <div class="flex justify-end">
                <Button
                  variant="ghost"
                  size="sm"
                  class="text-muted-foreground hover:text-destructive"
                  onclick={clearCertificate}
                >
                  <Trash class="size-3.5" />
                  {t("settings.certClear")}
                </Button>
              </div>
            {/if}
          </div>
          <div class="space-y-1">
            <p class="text-xs text-muted-foreground">
              {externalCert
                ? t("settings.certExternalHint")
                : t("settings.certHint")}
            </p>
            {#if !externalCert}
              <p class="text-xs text-muted-foreground">
                {t("settings.certFileHint")}
              </p>
            {/if}
          </div>
        </div>

        <Separator />

        <div class="space-y-2">
          <div class="flex h-5 items-center gap-2">
            <p class="text-sm font-medium">{t("settings.proxyTitle")}</p>
            {@render restartBadge()}
          </div>
          <Label for="trusted-proxies">{t("settings.trustedProxies")}</Label>
          <Input
            id="trusted-proxies"
            bind:value={config.server.trusted_proxies}
            placeholder={t("settings.trustedProxiesPlaceholder")}
            class="font-mono text-xs"
          />
          <p class="text-xs text-muted-foreground">
            {t("settings.trustedProxiesHint")}
          </p>
          <p class="text-xs text-muted-foreground">
            {t("settings.trustedProxiesNote")}
          </p>
        </div>
      </CardContent>
    </Card>
  </TabsContent>

  <TabsContent value="browser">
    <Card>
      <CardHeader>
        <CardTitle>{t("settings.browserAutomationTitle")}</CardTitle>
        <CardDescription>
          {t("settings.browserAutomationDescription")}
        </CardDescription>
      </CardHeader>
      <CardContent class="space-y-4">
        <div class="space-y-2">
          <Label for="browser-exe">{t("settings.browserExecutable")}</Label>
          <Input
            id="browser-exe"
            bind:value={config.browser.executable}
            placeholder={t("settings.browserExecutablePlaceholder")}
            class="font-mono text-xs"
          />
          <p class="text-xs text-muted-foreground">
            {t("settings.browserExecutableHint")}
          </p>
        </div>
        <div class="space-y-2">
          <Label for="browser-timeout">{t("settings.loginTimeout")}</Label>
          <Input
            id="browser-timeout"
            type="number"
            min="10"
            max="3600"
            step="1"
            value={loginTimeoutSeconds}
            onchange={(event) =>
              (config.browser.login_timeout_ms =
                Math.max(
                  10,
                  Math.trunc(Number(event.currentTarget.value) || 10),
                ) * 1000)}
          />
          <p class="text-xs text-muted-foreground">
            {t("settings.loginTimeoutHint")}
          </p>
        </div>
      </CardContent>
    </Card>
  </TabsContent>

  <TabsContent value="diagnostics">
    <div class="space-y-4">
      <Card size="sm">
        <CardContent class="flex-row items-center gap-3">
          {#if updateStatus === null}
            <span
              class="flex size-9 shrink-0 items-center justify-center rounded-full bg-muted text-muted-foreground"
              aria-hidden="true"
            >
              <LoaderCircle class="size-5 animate-spin" />
            </span>
            <p class="min-w-0 flex-1 text-sm text-muted-foreground">
              {t("settings.update.checking")}
            </p>
            <Button variant="outline" size="sm" disabled>
              <RefreshCw class="size-3.5" />
              {t("settings.update.refresh")}
            </Button>
          {:else}
            {@const update = updateStatus}
            <span
              class="flex size-9 shrink-0 items-center justify-center rounded-full text-black {update.state ===
              'up_to_date'
                ? 'bg-success'
                : 'bg-warning'}"
              aria-hidden="true"
            >
              {#if update.state === "available"}
                <ArrowUp class="size-5" strokeWidth={2.5} />
              {:else if update.state === "failed"}
                <CircleAlert class="size-5" strokeWidth={2.5} />
              {:else}
                <Check class="size-5" strokeWidth={2.5} />
              {/if}
            </span>
            <p class="min-w-0 flex-1 text-sm">
              {update.state === "available"
                ? t("settings.update.available", { version: update.latest })
                : update.state === "failed"
                  ? t("settings.update.failed")
                  : t("settings.update.upToDate")}
            </p>
            {#if update.state === "available"}
              <Button
                variant="outline"
                size="sm"
                href={updateReleaseURL}
                target="_blank"
                rel="noreferrer"
              >
                <ExternalLink class="size-3.5" />
                {t("settings.update.download")}
              </Button>
            {:else}
              <Button
                variant="outline"
                size="sm"
                disabled={checkingUpdate}
                onclick={() => void checkUpdate()}
              >
                {#if checkingUpdate}
                  <LoaderCircle class="size-3.5 animate-spin" />
                {:else}
                  <RefreshCw class="size-3.5" />
                {/if}
                {t("settings.update.refresh")}
              </Button>
            {/if}
          {/if}
        </CardContent>
      </Card>

      <Card>
        <CardHeader>
          <div>
            <CardTitle>{t("settings.diagnosticsTitle")}</CardTitle>
            <CardDescription>
              {t("settings.diagnosticsDescription")}
            </CardDescription>
          </div>
          <CardAction class="flex items-center gap-2">
            <Button
              variant="outline"
              size="icon-sm"
              disabled={loadingDiagnostics}
              onclick={() => void loadDiagnostics()}
              aria-label={t("settings.diagnostics.refresh")}
            >
              {#if loadingDiagnostics}<LoaderCircle
                  class="size-3.5 animate-spin"
                />{:else}<RefreshCw class="size-3.5" />{/if}
            </Button>
          </CardAction>
        </CardHeader>
        <CardContent class="space-y-4">
          {#if diagnosticError}
            <div class="rounded-lg border px-3 py-2.5 text-sm text-destructive">
              {t("settings.diagnostics.failed")}：{diagnosticError}
            </div>
          {/if}

          {#if diagnostics}
            <div class="grid gap-2 sm:grid-cols-2 lg:grid-cols-4">
              {#each [{ label: t("settings.diagnostics.version"), value: diagnostics.version_display }, { label: t("settings.diagnostics.commit"), value: diagnostics.commit }, { label: t("settings.diagnostics.buildTime"), value: diagnostics.build_time }, { label: t("settings.diagnostics.go"), value: diagnostics.go_version }, { label: t("settings.diagnostics.system"), value: `${diagnostics.os} / ${diagnostics.arch}` }, { label: t("settings.diagnostics.uptime"), value: formatDuration(diagnostics.uptime_seconds) }, { label: t("settings.diagnostics.host"), value: `${diagnostics.host}:${diagnostics.port}` }, { label: t("settings.diagnostics.sources"), value: `${visibleSources.filter((source) => source.state === "online").length}` }, { label: t("settings.diagnostics.engine"), value: `${diagnostics.engine.total_out}` }, { label: t("settings.diagnostics.dropped"), value: `${diagnostics.engine.dropped}` }, { label: t("settings.diagnostics.present"), value: `${diagnostics.web_consumer.present}` }, { label: t("settings.diagnostics.webClients"), value: `${diagnostics.web_consumer.clients}` }, { label: t("settings.diagnostics.avatarCache"), value: `${diagnostics.avatar_cache.entries} / ${diagnostics.avatar_cache.max_entries}` }, { label: t("settings.diagnostics.oscSent"), value: `${diagnostics.osc_consumer.sent}` }, { label: t("settings.diagnostics.webhookSent"), value: `${diagnostics.webhook_consumer.delivered}` }, { label: t("settings.diagnostics.mappings"), value: `${diagnostics.mapping_total - (diagnostics.mapping_counts.demo ?? 0)}` }, { label: t("settings.diagnostics.dbSize"), value: bytesLabel(diagnostics.database_bytes) }, { label: t("settings.diagnostics.goroutines"), value: `${diagnostics.goroutines}` }, { label: t("settings.diagnostics.memory"), value: t( "settings.diagnostics.memoryValue", { value: (diagnostics.memory_alloc / (1024 * 1024)).toFixed(1) } ) }] as metric}
                <div class="rounded-lg border px-3 py-2.5">
                  <p class="text-xs text-muted-foreground">{metric.label}</p>
                  <p class="mt-1 truncate font-mono text-xs">{metric.value}</p>
                </div>
              {/each}
            </div>

            <p class="text-xs text-muted-foreground">
              {t("settings.diagnostics.refreshHint")}
            </p>
          {:else if loadingDiagnostics}
            <div
              class="flex items-center justify-center gap-2 py-10 text-sm text-muted-foreground"
            >
              <LoaderCircle class="size-4 animate-spin" />
              {t("common.loading")}
            </div>
          {/if}
        </CardContent>
      </Card>

      <Card>
        <CardHeader>
          <CardTitle>{t("settings.diagnostics.pathsTitle")}</CardTitle>
          <CardDescription>
            {t("settings.diagnostics.pathsHint")}
          </CardDescription>
        </CardHeader>
        <CardContent class="space-y-3">
          <div class="overflow-hidden rounded-lg border">
            <table class="w-full text-sm">
              <thead class="bg-muted/40 text-xs text-muted-foreground">
                <tr>
                  <th class="w-28 px-3 py-2 text-left font-medium">
                    {t("settings.diagnostics.pathsFile")}
                  </th>
                  <th class="px-3 py-2 text-left font-medium">
                    {t("settings.diagnostics.pathsLocation")}
                  </th>
                </tr>
              </thead>
              <tbody class="divide-y">
                {#each [{ label: t("settings.diagnostics.pathsConfig"), value: paths.config }, { label: t("settings.diagnostics.pathsData"), value: paths.data }, { label: t("settings.diagnostics.pathsDatabase"), value: paths.database }, { label: t("settings.diagnostics.pathsExecutable"), value: paths.executable }] as item}
                  <tr>
                    <td
                      class="px-3 py-2.5 align-top text-xs text-muted-foreground"
                    >
                      {item.label}
                    </td>
                    <td class="min-w-0 px-3 py-2.5 align-top">
                      <code class="break-all font-mono text-xs">
                        {item.value}
                      </code>
                    </td>
                  </tr>
                {/each}
              </tbody>
            </table>
          </div>
          {#if overrides.length > 0}
            <p class="text-xs text-muted-foreground">
              {t("settings.diagnostics.pathsOverrideHint", {
                items: overrides.join("、"),
              })}
            </p>
          {:else}
            <p class="text-xs text-muted-foreground">
              {t("settings.diagnostics.pathsNoOverrides")}
            </p>
          {/if}
        </CardContent>
      </Card>
    </div>
  </TabsContent>
</Tabs>
