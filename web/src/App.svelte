<script lang="ts">
  import { onMount } from "svelte";
  import { flip } from "svelte/animate";
  import { fade, fly } from "svelte/transition";
  import ArrowUp from "@lucide/svelte/icons/arrow-up";
  import CircleAlert from "@lucide/svelte/icons/circle-alert";
  import CircleCheck from "@lucide/svelte/icons/circle-check";
  import ExternalLink from "@lucide/svelte/icons/external-link";
  import Info from "@lucide/svelte/icons/info";
  import LayoutDashboard from "@lucide/svelte/icons/layout-dashboard";
  import LoaderCircle from "@lucide/svelte/icons/loader-circle";
  import MonitorPlay from "@lucide/svelte/icons/monitor-play";
  import Palette from "@lucide/svelte/icons/palette";
  import RadioTower from "@lucide/svelte/icons/radio-tower";
  import Save from "@lucide/svelte/icons/save";
  import Settings2 from "@lucide/svelte/icons/settings-2";
  import TriangleAlert from "@lucide/svelte/icons/triangle-alert";
  import Undo2 from "@lucide/svelte/icons/undo-2";
  import X from "@lucide/svelte/icons/x";
  import { api, ApiError } from "$lib/api";
  import { applyConfigPatch, configPatch } from "$lib/config-patch";
  import { hasUnsafeCSSOverride } from "$lib/css-override";
  import { setLanguage, t } from "$lib/i18n";
  import { licenseURL, projectURL } from "$lib/project";
  import { applyLocalUndo } from "$lib/rule-undo";
  import type {
    AppConfig,
    ImportedSettings,
    LocalUndo,
    NotifyOptions,
    RuntimeInfo,
    StateResponse,
    ToastKind,
    UndoToken,
    UpdateStatus,
  } from "$lib/types";
  import { cn } from "$lib/utils";
  import { VTS_MAX_PARAMETERS } from "$lib/vts";
  import { Badge } from "$lib/components/ui/badge";
  import { Button } from "$lib/components/ui/button";
  import {
    Tabs,
    TabsContent,
    TabsList,
    TabsTrigger,
  } from "$lib/components/ui/tabs";
  import BannerStack, {
    type BannerItem,
  } from "$lib/components/BannerStack.svelte";
  import TabsScroller from "$lib/components/TabsScroller.svelte";
  import InputTab from "./pages/InputTab.svelte";
  import MiddlewareTab from "./pages/MiddlewareTab.svelte";
  import ConsumersTab from "./pages/ConsumersTab.svelte";
  import OverviewTab from "./pages/OverviewTab.svelte";
  import SettingsTab from "./pages/SettingsTab.svelte";

  type Tab = "overview" | "platforms" | "styles" | "output" | "settings";
  type Toast = {
    id: number;
    kind: ToastKind;
    text: string;
    undo: UndoToken | null;
    localUndo: LocalUndo | null;
  };
  const toastDuration = 5000;

  function initialTab(): Tab {
    const requested = new URLSearchParams(window.location.search).get("tab");
    return requested === "platforms" ||
      requested === "styles" ||
      requested === "output" ||
      requested === "settings"
      ? requested
      : "overview";
  }

  let config = $state<AppConfig | null>(null);
  let runtime = $state<RuntimeInfo | null>(null);
  let liveState = $state<StateResponse | null>(null);
  let activeTab = $state<Tab>(initialTab());
  let original = $state("");
  let loading = $state(true);
  let loadError = $state("");
  let saving = $state(false);
  let restartRequired = $state<string[]>([]);
  let loginPending = $state<"" | "bilibili" | "kuaishou" | "acfun">("");
  let companionPending = $state(false);
  let toasts = $state<Toast[]>([]);
  let toastSeq = 0;
  let mappingsRevision = $state(0);
  const toastTimers = new Map<number, number>();
  let systemDark = $state(
    window.matchMedia("(prefers-color-scheme: dark)").matches,
  );

  const dirty = $derived(config ? JSON.stringify(config) !== original : false);

  $effect(() => {
    if (!dirty) return;
    const onBeforeUnload = (event: BeforeUnloadEvent) => {
      event.preventDefault();
      event.returnValue = "";
    };
    window.addEventListener("beforeunload", onBeforeUnload);
    return () => window.removeEventListener("beforeunload", onBeforeUnload);
  });
  const onlineCount = $derived(
    liveState?.sources.filter(
      (source) => source.id !== "demo" && source.state === "online",
    ).length ?? 0,
  );
  const kuaishouRiskSources = $derived(
    (liveState?.sources ?? []).filter(
      (source) => source.platform === "kuaishou" && source.risk_control,
    ),
  );
  const updateInfo = $derived(liveState?.update ?? null);
  const updateAvailable = $derived(
    updateInfo?.state === "available" && updateInfo.latest !== "",
  );
  const updateReleaseURL = $derived(
    updateInfo?.release_url || `${projectURL}/releases/latest`,
  );
  const banners = $derived.by<BannerItem[]>(() => {
    const items: BannerItem[] = [];
    if (kuaishouRiskSources.length > 0) {
      items.push({
        id: "risk-control",
        tone: "error",
        icon: TriangleAlert,
        title: t("banner.kuaishouRiskControlTitle"),
        message: t("banner.kuaishouRiskControlHint"),
      });
    }
    if (updateAvailable && updateInfo) {
      items.push({
        id: "update",
        tone: "warning",
        icon: ArrowUp,
        message: t("banner.updateAvailable", { version: updateInfo.latest }),
        link: { label: t("banner.updateDownload"), href: updateReleaseURL },
      });
    }
    if (restartRequired.length > 0) {
      items.push({
        id: "restart",
        tone: "warning",
        icon: CircleAlert,
        message: t("app.restartRequired"),
      });
    }
    return items;
  });

  const headings = $derived<
    Record<Tab, { title: string; description: string }>
  >({
    overview: {
      title: t("overview.title"),
      description: t("overview.description"),
    },
    platforms: { title: t("input.title"), description: t("input.description") },
    styles: {
      title: t("middleware.title"),
      description: t("middleware.description"),
    },
    output: {
      title: t("consumers.title"),
      description: t("consumers.description"),
    },
    settings: {
      title: t("settings.title"),
      description: t("settings.description"),
    },
  });

  function notify(
    kind: ToastKind,
    text: string,
    options?: NotifyOptions,
  ): void {
    const id = ++toastSeq;
    if (options?.undo) {
      // Only the newest database write owns the undo slot. Remove older undo
      // affordances immediately instead of letting them fail at the server.
      toasts = toasts.map((toast) =>
        toast.undo ? { ...toast, undo: null } : toast,
      );
    }
    toasts = [
      ...toasts,
      {
        id,
        kind,
        text,
        undo: options?.undo ?? null,
        localUndo: options?.localUndo ?? null,
      },
    ];
    toastTimers.set(
      id,
      window.setTimeout(() => dismiss(id), toastDuration),
    );
  }

  function dismiss(id: number): void {
    const timer = toastTimers.get(id);
    if (timer !== undefined) {
      window.clearTimeout(timer);
      toastTimers.delete(id);
    }
    toasts = toasts.filter((toast) => toast.id !== id);
  }

  async function undoToast(toast: Toast): Promise<void> {
    // Rule and VTS parameter edits are local config drafts. Their undo is local
    // too, and every such toast keeps its own action, so several edits can be
    // undone in turn.
    if (toast.localUndo) {
      const action = toast.localUndo;
      dismiss(toast.id);
      try {
        if (!config) throw new Error(t("app.loadFailedHint"));
        if (!applyLocalUndo(config, action)) {
          notify(
            "error",
            t("toast.undoFailed", {
              message: t("consumers.vts.parametersLimitReached", {
                limit: VTS_MAX_PARAMETERS,
              }),
            }),
          );
          return;
        }
        notify("success", t("toast.undoneLocal"));
      } catch (error) {
        const message = error instanceof Error ? error.message : String(error);
        notify("error", t("toast.undoFailed", { message }));
      }
      return;
    }
    if (!toast.undo) return;
    const token = toast.undo.token;
    // The user already made a choice; close the toast instead of keeping it
    // for the rest of its display window while the request is in flight.
    dismiss(toast.id);
    try {
      await api.undo(token);
      mappingsRevision += 1;
      notify("success", t("toast.undone"));
    } catch (error) {
      const message =
        error instanceof ApiError
          ? error.message
          : error instanceof Error
            ? error.message
            : String(error);
      notify("error", t("toast.undoFailed", { message }));
    }
  }

  function toastTone(kind: ToastKind): string {
    if (kind === "error") return "var(--destructive)";
    if (kind === "success") return "var(--success)";
    return "var(--warning)";
  }

  function selectTab(value: string): void {
    activeTab = value as Tab;
    const url = new URL(window.location.href);
    if (activeTab === "overview") url.searchParams.delete("tab");
    else url.searchParams.set("tab", activeTab);
    window.history.replaceState({}, "", url);
  }

  async function loadAll(): Promise<void> {
    loading = true;
    loadError = "";
    try {
      const [configResponse, currentState] = await Promise.all([
        api.config(),
        api.state(),
      ]);
      config = configResponse.config;
      runtime = configResponse.runtime;
      original = JSON.stringify(configResponse.config);
      liveState = currentState;
    } catch (error) {
      loadError = error instanceof Error ? error.message : String(error);
    } finally {
      loading = false;
    }
  }

  async function pollState(): Promise<void> {
    try {
      liveState = await api.state();
    } catch {
      // Ignore transient status refresh errors while editing.
    }
  }

  function applyUpdate(status: UpdateStatus): void {
    if (liveState) liveState = { ...liveState, update: status };
  }

  async function save(): Promise<void> {
    if (!config || saving) return;
    const override = config.consumers.web.css_override?.trim() ?? "";
    if (override && hasUnsafeCSSOverride(override)) {
      notify("error", t("consumers.web.cssOverrideUnsafe"));
      return;
    }
    if (override && new TextEncoder().encode(override).length > 64 * 1024) {
      notify("error", t("consumers.web.cssOverrideTooLong"));
      return;
    }
    if (config.consumers.web.max_messages > config.middleware.history_size) {
      notify(
        "error",
        t("consumers.web.maxMessagesTooHigh", {
          limit: config.middleware.history_size,
        }),
      );
      return;
    }
    saving = true;
    restartRequired = [];
    try {
      const previous = JSON.parse(original) as AppConfig;
      const submitted = JSON.parse(JSON.stringify(config)) as AppConfig;
      const patch = configPatch(previous, submitted);
      const response = await api.patchConfig(patch);
      const latest = JSON.parse(JSON.stringify(config)) as AppConfig;
      config = applyConfigPatch(
        response.config,
        configPatch(submitted, latest),
      );
      original = JSON.stringify(response.config);
      restartRequired = response.restart_required;
      await pollState();
      notify("success", t("toast.saved"));
      if (response.restart_required.length > 0)
        notify("info", t("app.restartRequired"));
    } catch (error) {
      const message =
        error instanceof ApiError
          ? error.message
          : error instanceof Error
            ? error.message
            : String(error);
      notify("error", t("toast.saveFailed", { message }));
    } finally {
      saving = false;
    }
  }

  function applyImportedSettings(outcome: ImportedSettings): void {
    if (!outcome.config) return;
    config = outcome.config;
    if (outcome.saved !== false) original = JSON.stringify(outcome.config);
    restartRequired = outcome.restartRequired;
    void pollState();
  }

  function isConfigRecord(value: unknown): value is Record<string, unknown> {
    return typeof value === "object" && value !== null && !Array.isArray(value);
  }

  function applyServerChanges(
    target: Record<string, unknown>,
    before: Record<string, unknown>,
    next: Record<string, unknown>,
  ): void {
    for (const key of Object.keys(next)) {
      if (JSON.stringify(before[key]) === JSON.stringify(next[key])) continue;
      const targetValue = target[key];
      if (
        isConfigRecord(before[key]) &&
        isConfigRecord(next[key]) &&
        isConfigRecord(targetValue)
      ) {
        applyServerChanges(targetValue, before[key], next[key]);
      } else {
        target[key] = structuredClone(next[key]);
      }
    }
  }

  function applySyncedConfig(next: AppConfig): void {
    // Verification persists credentials while a request may be waiting for
    // approval. Apply only what changed on the server and keep local drafts
    // created after the request started.
    if (!config || !original) {
      config = next;
      original = JSON.stringify(next);
    } else {
      const before = JSON.parse(original) as AppConfig;
      applyServerChanges(
        config as unknown as Record<string, unknown>,
        before as unknown as Record<string, unknown>,
        next as unknown as Record<string, unknown>,
      );
      original = JSON.stringify(next);
    }
    void pollState();
  }

  async function login(
    platform: "bilibili" | "kuaishou" | "acfun",
  ): Promise<void> {
    if (loginPending) return;
    loginPending = platform;
    notify("info", t("toast.loginPending"));
    try {
      await api.login(platform);
      const fresh = await api.config();
      const cookie = fresh.config.sources[platform].cookie;
      if (config) {
        config.sources[platform].cookie = cookie;
        if (original) {
          const saved = JSON.parse(original) as AppConfig;
          saved.sources[platform].cookie = cookie;
          original = JSON.stringify(saved);
        }
      }
      runtime = fresh.runtime;
      notify("success", t("toast.loginSuccess"));
      await pollState();
    } catch (error) {
      const message = error instanceof Error ? error.message : String(error);
      notify("error", t("toast.loginFailed", { message }));
    } finally {
      loginPending = "";
    }
  }

  async function openCompanion(): Promise<void> {
    if (companionPending) return;
    companionPending = true;
    notify("info", t("toast.companionOpening"));
    try {
      await api.openKuaishouCompanion();
      notify("success", t("toast.companionOpened"));
      await pollState();
    } catch (error) {
      const message = error instanceof Error ? error.message : String(error);
      notify("error", t("toast.actionFailed", { message }));
    } finally {
      companionPending = false;
    }
  }

  function openOverlay(): void {
    window.open("/overlay", "_blank", "noopener");
  }

  $effect(() => {
    if (config) setLanguage(config.app.language);
  });

  $effect(() => {
    const preference = config?.app.theme ?? "auto";
    const dark = preference === "dark" || (preference === "auto" && systemDark);
    document.documentElement.classList.toggle("dark", dark);
    document.documentElement.style.colorScheme = dark ? "dark" : "light";
  });

  onMount(() => {
    const media = window.matchMedia("(prefers-color-scheme: dark)");
    systemDark = media.matches;
    const onSchemeChange = (event: MediaQueryListEvent) => {
      systemDark = event.matches;
    };
    media.addEventListener("change", onSchemeChange);
    void loadAll();
    const timer = window.setInterval(() => void pollState(), 2500);
    return () => {
      window.clearInterval(timer);
      media.removeEventListener("change", onSchemeChange);
    };
  });
</script>

<div class="min-h-screen bg-background">
  <header class="sticky top-0 z-30 border-b bg-background">
    <div
      class="mx-auto flex h-14 max-w-6xl items-center justify-between gap-3 px-4 sm:px-6"
    >
      <div class="flex min-w-0 items-center gap-2.5">
        <img src="/favicon.svg" alt="" class="size-9 shrink-0" />
        <div class="flex min-w-0 items-baseline gap-2">
          <span class="text-sm font-semibold tracking-tight">
            {t("app.name")}
          </span>
          <span class="hidden text-xs text-muted-foreground sm:inline">
            {t("app.controlCenter")}
          </span>
        </div>
      </div>
      <div class="flex items-center gap-2">
        <div
          class="hidden items-center gap-2 text-xs text-muted-foreground sm:flex"
        >
          <span
            class={cn(
              "size-1.5 rounded-full",
              onlineCount > 0
                ? "bg-[var(--success)]"
                : "bg-muted-foreground/50",
            )}
          ></span>
          {onlineCount > 0
            ? t("app.onlineSources", { count: onlineCount })
            : t("app.noOnlineSources")}
        </div>
        <Button variant="outline" size="sm" onclick={openOverlay}>
          <ExternalLink class="size-3.5" />
          <span class="hidden sm:inline">{t("app.openOverlay")}</span>
        </Button>
        {#if dirty}
          <Badge variant="outline" class="text-[var(--warning)]">
            {t("app.unsaved")}
          </Badge>
        {/if}
        <Button
          size="sm"
          disabled={!dirty || saving || loading}
          onclick={() => void save()}
        >
          {#if saving}
            <LoaderCircle class="size-3.5 animate-spin" />
          {:else}
            <Save class="size-3.5" />
          {/if}
          {t("app.save")}
        </Button>
      </div>
    </div>
  </header>

  <main class="mx-auto max-w-6xl px-4 py-7 sm:px-6">
    {#if loading}
      <div
        class="flex min-h-80 items-center justify-center gap-2 text-sm text-muted-foreground"
      >
        <LoaderCircle class="size-4 animate-spin" />
        {t("app.loading")}
      </div>
    {:else if loadError || !config}
      <div class="rounded-xl border bg-card p-8 text-center">
        <CircleAlert class="mx-auto size-5 text-destructive" />
        <h1 class="mt-3 text-base font-semibold">{t("app.loadFailed")}</h1>
        <p class="mt-1.5 text-sm text-muted-foreground">
          {loadError || t("app.loadFailedHint")}
        </p>
        <Button
          variant="outline"
          size="sm"
          class="mt-4"
          onclick={() => void loadAll()}
        >
          {t("app.retry")}
        </Button>
      </div>
    {:else}
      <div class="mb-6 space-y-1">
        <h1 class="text-2xl font-semibold tracking-tight">
          {headings[activeTab].title}
        </h1>
        <p class="max-w-2xl text-sm text-muted-foreground">
          {headings[activeTab].description}
        </p>
      </div>

      <BannerStack items={banners} />

      <Tabs bind:value={activeTab} onValueChange={selectTab} class="gap-5">
        <TabsScroller
          variant="pill"
          class="w-max max-w-full rounded-lg bg-muted"
        >
          <TabsList
            class="w-max min-w-full justify-start bg-transparent sm:min-w-0"
          >
            <TabsTrigger value="overview" class="flex-none gap-2 px-3">
              <LayoutDashboard class="size-3.5" />
              {t("tab.overview")}
            </TabsTrigger>
            <TabsTrigger value="platforms" class="flex-none gap-2 px-3">
              <RadioTower class="size-3.5" />
              {t("tab.platforms")}
            </TabsTrigger>
            <TabsTrigger value="styles" class="flex-none gap-2 px-3">
              <Palette class="size-3.5" />
              {t("tab.styles")}
            </TabsTrigger>
            <TabsTrigger value="output" class="flex-none gap-2 px-3">
              <MonitorPlay class="size-3.5" />
              {t("tab.output")}
            </TabsTrigger>
            <TabsTrigger value="settings" class="flex-none gap-2 px-3">
              <Settings2 class="size-3.5" />
              {t("tab.settings")}
            </TabsTrigger>
          </TabsList>
        </TabsScroller>

        <TabsContent value="overview">
          {#if activeTab === "overview"}<OverviewTab
              {config}
              {liveState}
              {mappingsRevision}
            />{/if}
        </TabsContent>
        <TabsContent value="platforms">
          <InputTab
            {config}
            {liveState}
            {loginPending}
            {companionPending}
            {dirty}
            onLogin={login}
            onOpenCompanion={openCompanion}
            {notify}
          />
        </TabsContent>
        <TabsContent value="styles">
          <MiddlewareTab
            {config}
            {liveState}
            {dirty}
            {notify}
            {mappingsRevision}
            onImported={applyImportedSettings}
          />
        </TabsContent>
        <TabsContent value="output">
          <ConsumersTab
            {config}
            {liveState}
            {notify}
            {dirty}
            {mappingsRevision}
            onImported={applyImportedSettings}
            onRefreshState={pollState}
            onConfigSynced={applySyncedConfig}
          />
        </TabsContent>
        <TabsContent value="settings">
          <SettingsTab
            {config}
            {runtime}
            {liveState}
            {notify}
            onUpdateChecked={applyUpdate}
          />
        </TabsContent>
      </Tabs>
    {/if}

    <footer
      class="mt-10 flex flex-wrap items-center justify-center gap-x-4 gap-y-1.5 border-t pt-4 text-xs text-muted-foreground"
    >
      <span class="font-medium text-foreground">{t("app.footerTagline")}</span>
      <a
        class="inline-flex items-center gap-1 underline decoration-border underline-offset-2 transition-colors hover:text-foreground hover:decoration-foreground"
        href={projectURL}
        target="_blank"
        rel="noreferrer"
      >
        {t("app.footerGitHub")}
        <ExternalLink class="size-3" />
      </a>
      <a
        class="underline decoration-border underline-offset-2 transition-colors hover:text-foreground hover:decoration-foreground"
        href={licenseURL}
        target="_blank"
        rel="noreferrer"
      >
        {t("app.footerLicense")}
      </a>
      {#if liveState?.version_display}
        <span>
          {t("app.footerVersion", { version: liveState.version_display })}
        </span>
      {/if}
    </footer>
  </main>

  <!-- Portal overlays (dialogs and selects) use z-50; toasts stay above them so
       a validation message is readable and clickable while its dialog is open. -->
  <div
    class="pointer-events-none fixed right-4 top-20 z-[60] flex w-[min(92vw,380px)] flex-col gap-2"
  >
    {#each toasts as toast (toast.id)}
      <div
        data-slot="toast"
        class="pointer-events-auto relative flex items-start gap-2.5 overflow-hidden rounded-lg border bg-popover px-3.5 py-3 text-sm text-popover-foreground shadow-lg"
        in:fly={{ y: -20, duration: 200 }}
        out:fade={{ duration: 140 }}
        animate:flip={{ duration: 160 }}
      >
        {#if toast.kind === "error"}
          <CircleAlert class="mt-0.5 size-4 shrink-0 text-destructive" />
        {:else if toast.kind === "success"}
          <CircleCheck class="mt-0.5 size-4 shrink-0 text-[var(--success)]" />
        {:else}
          <Info class="mt-0.5 size-4 shrink-0 text-muted-foreground" />
        {/if}
        <span class="min-w-0 flex-1 break-words">{toast.text}</span>
        <div class="flex shrink-0 items-center gap-0.5">
          {#if toast.undo || toast.localUndo}
            <Button
              variant="ghost"
              size="xs"
              class="px-1.5 text-primary hover:text-primary"
              onclick={() => void undoToast(toast)}
            >
              <Undo2 class="size-3" />
              {t("toast.undo")}
            </Button>
          {/if}
          <button
            type="button"
            class="text-muted-foreground hover:text-foreground"
            onclick={() => dismiss(toast.id)}
            aria-label={t("app.dismiss")}
          >
            <X class="size-3.5" />
          </button>
        </div>
        <span
          aria-hidden="true"
          class="absolute inset-x-0 bottom-0 h-0.5 origin-right"
          style:background-color={toastTone(toast.kind)}
          style:animation={`toast-countdown ${toastDuration}ms linear forwards`}
        ></span>
      </div>
    {/each}
  </div>
</div>
