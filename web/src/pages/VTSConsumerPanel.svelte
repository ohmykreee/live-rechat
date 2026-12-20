<script lang="ts">
  import { untrack } from "svelte";
  import { flip } from "svelte/animate";
  import { fade } from "svelte/transition";
  import Copy from "@lucide/svelte/icons/copy";
  import GripVertical from "@lucide/svelte/icons/grip-vertical";
  import LoaderCircle from "@lucide/svelte/icons/loader-circle";
  import Pencil from "@lucide/svelte/icons/pencil";
  import Plug from "@lucide/svelte/icons/plug";
  import Plus from "@lucide/svelte/icons/plus";
  import RefreshCw from "@lucide/svelte/icons/refresh-cw";
  import Send from "@lucide/svelte/icons/send";
  import Trash2 from "@lucide/svelte/icons/trash-2";
  import TriangleAlert from "@lucide/svelte/icons/triangle-alert";
  import Unplug from "@lucide/svelte/icons/unplug";
  import { api } from "$lib/api";
  import { t } from "$lib/i18n";
  import {
    contentRegexApplies,
    defaultRuleKind,
    fitRuleName,
  } from "$lib/match-rule";
  import type { MatchRuleFields } from "$lib/match-rule";
  import { takeRuleForUndo, takeVTSParameterForUndo } from "$lib/rule-undo";
  import type {
    AppConfig,
    ImportedSettings,
    Mapping,
    Notify,
    StateResponse,
    VTSParameter,
    VTSRule,
  } from "$lib/types";
  import { PLATFORMS } from "$lib/types";
  import { VTS_MAX_PARAMETERS } from "$lib/vts";
  import { cn, moveItemToIndex, moveItemToPosition } from "$lib/utils";
  import BannerStack, {
    type BannerItem,
  } from "$lib/components/BannerStack.svelte";
  import ImportExportDialog from "$lib/components/ImportExportDialog.svelte";
  import RuleDeleteDialog from "$lib/components/RuleDeleteDialog.svelte";
  import VTSRuleEditor from "$lib/components/VTSRuleEditor.svelte";
  import VTSParameterDialog from "$lib/components/VTSParameterDialog.svelte";
  import { Badge } from "$lib/components/ui/badge";
  import { Button } from "$lib/components/ui/button";
  import {
    Card,
    CardContent,
    CardDescription,
    CardHeader,
    CardTitle,
  } from "$lib/components/ui/card";
  import { Input } from "$lib/components/ui/input";
  import { Label } from "$lib/components/ui/label";
  import { Switch } from "$lib/components/ui/switch";

  type Props = {
    config: AppConfig;
    liveState: StateResponse | null;
    notify: Notify;
    dirty: boolean;
    mappingsRevision: number;
    onImported: (outcome: ImportedSettings) => void;
    onRefreshState?: () => Promise<void> | void;
    onConfigSynced: (config: AppConfig) => void;
  };

  let {
    config,
    liveState,
    notify,
    dirty,
    mappingsRevision,
    onImported,
    onRefreshState,
    onConfigSynced,
  }: Props = $props();

  let mappings = $state<Mapping[]>([]);
  let vtsRuleOpen = $state(false);
  let editingVTSRule = $state(false);
  let vtsDraft = $state<VTSRule>(blankVTSRule());
  let vtsDeleteOpen = $state(false);
  let vtsDeleteTarget = $state<VTSRule | null>(null);
  let testingVTS = $state("");
  let vtsRulesEl = $state<HTMLDivElement | undefined>(undefined);
  let vtsConnecting = $state(false);
  let vtsForgetting = $state(false);
  let vtsRefreshing = $state(false);
  let parameterOpen = $state(false);
  let editingParameter = $state(false);
  let editingParameterOriginal = $state("");
  let parameterDraft = $state<VTSParameter>(blankVTSParameter());
  let draggingRuleId = $state("");
  let dragTargetIndex = $state(-1);
  let orderEditKey = $state("");
  let orderDraft = $state("");
  let initialRefreshRequested = false;
  let vtsRefreshQueued = false;

  const vtsRules = $derived(config.consumers.vts.rules);
  const vtsParameters = $derived(config.consumers.vts.parameters);
  const vtsStatus = $derived(liveState?.vts);
  const vtsHotkeys = $derived(vtsStatus?.hotkeys ?? []);
  const vtsAvailableParameters = $derived(vtsStatus?.parameters ?? []);
  const vtsVerified = $derived(
    vtsStatus?.verified ?? Boolean(config.consumers.vts.authentication_token),
  );
  const vtsConnected = $derived(vtsStatus?.connected ?? false);
  const vtsConnection = $derived(
    vtsStatus?.connection ??
      (config.consumers.vts.enabled ? "unverified" : "disabled"),
  );
  const vtsConnectionLabel = $derived(
    t(`consumers.vts.connection.${vtsConnection}`),
  );
  const vtsTarget = $derived(
    vtsStatus?.target ||
      `${config.consumers.vts.host}:${config.consumers.vts.port}`,
  );
  const vtsErrorBanners = $derived.by<BannerItem[]>(() => {
    const message = vtsStatus?.last_error;
    if (!message) return [];
    return [
      {
        id: "vts-last-error",
        tone: "error",
        icon: TriangleAlert,
        title: t("consumers.vts.lastError"),
        message,
      },
    ];
  });
  const parameterTakenNames = $derived(
    vtsParameters
      .filter(
        (parameter) =>
          !editingParameter || parameter.name !== editingParameterOriginal,
      )
      .map((parameter) => parameter.name),
  );
  const parametersLimitReached = $derived(
    vtsParameters.length >= VTS_MAX_PARAMETERS,
  );

  function nextVTSRuleID(): string {
    const suffix =
      typeof crypto !== "undefined" && "randomUUID" in crypto
        ? crypto.randomUUID().slice(0, 8)
        : String(Date.now());
    return `vts-${suffix}`;
  }

  function blankVTSRule(): VTSRule {
    return {
      id: nextVTSRuleID(),
      name: t("consumers.vts.defaultRuleName"),
      enabled: true,
      platforms: [...PLATFORMS],
      kind: "gift",
      content_regex: "",
      mapping_id: "",
      mapping_name: "",
      min_amount: 0,
      max_amount: 0,
      action: "hotkey",
      hotkey_id: "",
      parameter_name: "",
      value: 1,
      reset_after_ms: 1000,
      reset_value: 0,
    };
  }

  function blankVTSParameter(): VTSParameter {
    return { name: "", explanation: "", min: 0, max: 1, default_value: 0 };
  }

  function hotkeyLabel(hotkeyID: string): string {
    const hotkey = vtsHotkeys.find((item) => item.hotkey_id === hotkeyID);
    if (!hotkey) return hotkeyID;
    return hotkey.name
      ? `${hotkey.name} · ${hotkey.type || t("consumers.vts.hotkey")}`
      : hotkey.hotkey_id;
  }

  function vtsRuleName(rule: VTSRule): string {
    if (rule.name.trim()) return rule.name.trim();
    if (rule.action === "parameter" && rule.parameter_name)
      return rule.parameter_name;
    if (rule.action === "hotkey" && rule.hotkey_id)
      return hotkeyLabel(rule.hotkey_id);
    return t("consumers.vts.unnamedRule");
  }

  function vtsActionLabel(rule: VTSRule): string {
    return rule.action === "parameter"
      ? t("consumers.vts.actionParameter")
      : t("consumers.vts.actionHotkey");
  }

  function vtsActionSummary(rule: VTSRule): string {
    if (rule.action === "parameter")
      return `${rule.parameter_name} = ${rule.value}`;
    return hotkeyLabel(rule.hotkey_id);
  }

  function openNewVTSRule(): void {
    vtsDraft = blankVTSRule();
    editingVTSRule = false;
    vtsRuleOpen = true;
  }

  function openEditVTSRule(rule: VTSRule): void {
    vtsDraft = {
      ...rule,
      platforms:
        rule.platforms.length > 0 ? [...rule.platforms] : [...PLATFORMS],
      kind: defaultRuleKind(rule.kind),
      content_regex: rule.content_regex ?? "",
      hotkey_id: rule.hotkey_id ?? "",
      parameter_name: rule.parameter_name ?? "",
      action: rule.action || "hotkey",
      reset_after_ms: rule.reset_after_ms ?? 0,
      reset_value: rule.reset_value ?? 0,
    };
    editingVTSRule = true;
    vtsRuleOpen = true;
  }

  function saveVTSRule(): void {
    const fallback =
      vtsDraft.action === "parameter"
        ? vtsDraft.parameter_name.trim()
        : hotkeyLabel(vtsDraft.hotkey_id.trim());
    const normalized: VTSRule = {
      ...vtsDraft,
      name: vtsDraft.name.trim() || fallback || t("consumers.vts.unnamedRule"),
      platforms: [...vtsDraft.platforms],
      content_regex: contentRegexApplies(vtsDraft.kind)
        ? vtsDraft.content_regex
        : "",
      action: vtsDraft.action,
      hotkey_id: vtsDraft.action === "hotkey" ? vtsDraft.hotkey_id.trim() : "",
      parameter_name:
        vtsDraft.action === "parameter" ? vtsDraft.parameter_name.trim() : "",
      value: vtsDraft.action === "parameter" ? vtsDraft.value : 0,
      reset_after_ms: Math.trunc(vtsDraft.reset_after_ms),
      reset_value: vtsDraft.action === "parameter" ? vtsDraft.reset_value : 0,
    };
    const existing = config.consumers.vts.rules.some(
      (rule) => rule.id === normalized.id,
    );
    if (existing) {
      config.consumers.vts.rules = config.consumers.vts.rules.map((rule) =>
        rule.id === normalized.id ? normalized : rule,
      );
      notify("info", t("consumers.vts.ruleUpdated"));
    } else {
      config.consumers.vts.rules = [...config.consumers.vts.rules, normalized];
      notify("info", t("consumers.vts.ruleAdded"));
    }
    vtsRuleOpen = false;
  }

  function copyVTSRule(rule: VTSRule): void {
    const copy: VTSRule = {
      ...rule,
      id: nextVTSRuleID(),
      name: fitRuleName(
        t("consumers.vts.ruleCopyName", { name: vtsRuleName(rule) }),
      ),
      platforms: [...rule.platforms],
      kind: defaultRuleKind(rule.kind),
      reset_after_ms: rule.reset_after_ms ?? 0,
      reset_value: rule.reset_value ?? 0,
    };
    config.consumers.vts.rules = [...config.consumers.vts.rules, copy];
    vtsDraft = copy;
    editingVTSRule = true;
    vtsRuleOpen = true;
    notify("info", t("consumers.vts.ruleCopied"));
  }

  function askDeleteVTSRule(rule: VTSRule): void {
    vtsDeleteTarget = { ...rule };
    vtsDeleteOpen = true;
    vtsRuleOpen = false;
  }

  function confirmDeleteVTSRule(): void {
    if (!vtsDeleteTarget) return;
    const id = vtsDeleteTarget.id;
    vtsDeleteOpen = false;
    vtsDeleteTarget = null;
    const action = takeRuleForUndo(config, "vts", id);
    if (action)
      notify("info", t("consumers.vts.ruleDeleted"), { localUndo: action });
  }

  async function testVTSRule(rule: VTSRule): Promise<void> {
    if (dirty) {
      notify("error", t("consumers.vts.testNeedsSave"));
      return;
    }
    testingVTS = rule.id;
    try {
      await api.testVTS(rule);
      await onRefreshState?.();
      notify("success", t("consumers.vts.testSent"));
    } catch (error) {
      notify(
        "error",
        t("consumers.vts.testFailedDetail", { message: errorMessage(error) }),
      );
    } finally {
      testingVTS = "";
    }
  }

  function errorMessage(error: unknown): string {
    return error instanceof Error ? error.message : String(error);
  }

  async function connectVTS(): Promise<void> {
    if (dirty) {
      notify("error", t("consumers.vts.saveFirst"));
      return;
    }
    const wasVerified = vtsVerified;
    vtsConnecting = true;
    try {
      const result = await api.connectVTS();
      onConfigSynced(result.config);
      await onRefreshState?.();
      notify(
        "success",
        t(
          wasVerified ? "consumers.vts.reconnecting" : "consumers.vts.verified",
        ),
      );
    } catch (error) {
      notify(
        "error",
        t("consumers.vts.connectFailed", { message: errorMessage(error) }),
      );
    } finally {
      vtsConnecting = false;
    }
  }

  async function forgetVTS(): Promise<void> {
    if (dirty) {
      notify("error", t("consumers.vts.saveFirst"));
      return;
    }
    vtsForgetting = true;
    try {
      const result = await api.forgetVTS();
      onConfigSynced(result.config);
      await onRefreshState?.();
      notify("success", t("consumers.vts.forgotten"));
    } catch (error) {
      notify(
        "error",
        t("consumers.vts.forgetFailed", { message: errorMessage(error) }),
      );
    } finally {
      vtsForgetting = false;
    }
  }

  async function refreshVTSAssets(silent = false): Promise<void> {
    if (!vtsStatus?.connected) {
      if (!silent) notify("error", t("consumers.vts.refreshNeedsConnection"));
      return;
    }
    if (vtsRefreshing) {
      vtsRefreshQueued = true;
      return;
    }
    vtsRefreshing = true;
    try {
      await api.refreshVTS();
      await onRefreshState?.();
      if (!silent) notify("success", t("consumers.vts.refreshed"));
    } catch (error) {
      if (!silent) {
        notify(
          "error",
          t("consumers.vts.refreshFailed", { message: errorMessage(error) }),
        );
      }
    } finally {
      vtsRefreshing = false;
      if (vtsRefreshQueued) {
        vtsRefreshQueued = false;
        void refreshVTSAssets(true);
      }
    }
  }

  function openNewParameter(): void {
    if (parametersLimitReached) {
      notify(
        "error",
        t("consumers.vts.parametersLimitReached", {
          limit: VTS_MAX_PARAMETERS,
        }),
      );
      return;
    }
    editingParameter = false;
    editingParameterOriginal = "";
    parameterDraft = blankVTSParameter();
    parameterOpen = true;
  }

  function openEditParameter(parameter: VTSParameter): void {
    editingParameter = true;
    editingParameterOriginal = parameter.name;
    parameterDraft = { ...parameter };
    parameterOpen = true;
  }

  function saveParameter(): void {
    const normalized: VTSParameter = {
      name: parameterDraft.name.trim(),
      explanation: parameterDraft.explanation.trim(),
      min: parameterDraft.min,
      max: parameterDraft.max,
      default_value: parameterDraft.default_value,
    };
    if (editingParameter) {
      config.consumers.vts.parameters = config.consumers.vts.parameters.map(
        (parameter) =>
          parameter.name === editingParameterOriginal ? normalized : parameter,
      );
      notify("info", t("consumers.vts.parameterUpdated"));
    } else {
      if (config.consumers.vts.parameters.length >= VTS_MAX_PARAMETERS) {
        notify(
          "error",
          t("consumers.vts.parametersLimitReached", {
            limit: VTS_MAX_PARAMETERS,
          }),
        );
        return;
      }
      config.consumers.vts.parameters = [
        ...config.consumers.vts.parameters,
        normalized,
      ];
      notify("info", t("consumers.vts.parameterAdded"));
    }
    parameterOpen = false;
  }

  function removeParameter(index: number): void {
    const action = takeVTSParameterForUndo(config, index);
    if (action)
      notify("info", t("consumers.vts.parameterRemoved"), {
        localUndo: action,
      });
  }

  function startVTSRuleDrag(event: DragEvent, id: string): void {
    draggingRuleId = id;
    dragTargetIndex = -1;
    if (event.dataTransfer) {
      event.dataTransfer.effectAllowed = "move";
      event.dataTransfer.setData("text/plain", id);
    }
  }

  function endVTSRuleDrag(): void {
    draggingRuleId = "";
    dragTargetIndex = -1;
  }

  function updateVTSDragTarget(clientY: number): void {
    const list = vtsRulesEl;
    const count = config.consumers.vts.rules.length;
    if (!list || count === 0) return;
    const rect = list.getBoundingClientRect();
    if (clientY < rect.top || clientY > rect.bottom) {
      dragTargetIndex = clientY < rect.top + rect.height / 2 ? 0 : count;
      return;
    }
    const cards = Array.from(
      list.querySelectorAll<HTMLElement>('[role="listitem"]'),
    );
    let target = count;
    for (let index = 0; index < cards.length; index += 1) {
      const card = cards[index].getBoundingClientRect();
      if (clientY < card.top + card.height / 2) {
        target = index;
        break;
      }
    }
    dragTargetIndex = target;
  }

  function onVTSRuleListDragOver(event: DragEvent): void {
    if (!draggingRuleId) return;
    event.preventDefault();
    if (event.dataTransfer) event.dataTransfer.dropEffect = "move";
    updateVTSDragTarget(event.clientY);
  }

  function dropVTSRule(): void {
    if (!draggingRuleId || dragTargetIndex < 0) return;
    config.consumers.vts.rules = moveItemToIndex(
      config.consumers.vts.rules,
      draggingRuleId,
      dragTargetIndex,
    );
    endVTSRuleDrag();
  }

  function onWindowDragOver(event: DragEvent): void {
    if (!draggingRuleId) return;
    const list = vtsRulesEl;
    if (list && event.target instanceof Node && list.contains(event.target))
      return;
    event.preventDefault();
    if (event.dataTransfer) event.dataTransfer.dropEffect = "move";
    updateVTSDragTarget(event.clientY);
  }

  function onWindowDrop(event: DragEvent): void {
    if (!draggingRuleId) return;
    const list = vtsRulesEl;
    if (list && event.target instanceof Node && list.contains(event.target))
      return;
    event.preventDefault();
    updateVTSDragTarget(event.clientY);
    dropVTSRule();
  }

  function startOrderEdit(rule: VTSRule, index: number): void {
    orderEditKey = rule.id;
    orderDraft = String(index + 1);
  }

  function cancelOrderEdit(): void {
    orderEditKey = "";
    orderDraft = "";
  }

  function focusOrderInput(node: HTMLInputElement): void {
    node.focus();
    node.select();
  }

  function commitOrderEdit(rule: VTSRule): void {
    if (orderEditKey !== rule.id) return;
    const text = orderDraft.trim();
    cancelOrderEdit();
    const value = text === "" ? Number.NaN : Number(text);
    if (!Number.isFinite(value)) return;
    const target = Math.trunc(value) - 1;
    config.consumers.vts.rules = moveItemToPosition(
      config.consumers.vts.rules,
      rule.id,
      target,
    );
  }

  function scopeLabel(
    values: string[],
    allValues: readonly string[],
    allLabel: string,
  ): string {
    if (
      values.length === 0 ||
      allValues.every((value) => values.includes(value))
    )
      return allLabel;
    return values.map((value) => t(`platform.${value}`)).join("、");
  }

  function ruleFilter(rule: MatchRuleFields): string {
    const platform = scopeLabel(
      rule.platforms,
      PLATFORMS,
      t("rule.platformAny"),
    );
    const kind = rule.kind ? t(`kind.${rule.kind}`) : t("rule.kindAny");
    return `${platform} · ${kind}`;
  }

  function amountLabel(rule: MatchRuleFields): string {
    if (rule.min_amount <= 0 && rule.max_amount <= 0)
      return t("rule.amountAny");
    if (rule.max_amount <= 0)
      return t("rule.amountMinOnly", { min: rule.min_amount });
    if (rule.min_amount <= 0)
      return t("rule.amountMaxOnly", { max: rule.max_amount });
    return t("rule.amountRange", {
      min: rule.min_amount,
      max: rule.max_amount,
    });
  }

  function mappingByID(id: string): Mapping | undefined {
    return mappings.find((mapping) => mapping.id === id);
  }

  const MAPPING_PAGE_SIZE = 500;

  async function loadMappings(): Promise<void> {
    try {
      const items: Mapping[] = [];
      for (;;) {
        const response = await api.mappings({
          limit: MAPPING_PAGE_SIZE,
          offset: items.length,
        });
        items.push(...response.items);
        if (response.items.length === 0 || items.length >= response.total)
          break;
      }
      mappings = items;
    } catch {
      // Keep the last good list: a failed refresh must not empty the picker.
    }
  }

  let loadedRevision = -1;
  $effect(() => {
    const revision = mappingsRevision;
    if (revision === loadedRevision) return;
    loadedRevision = revision;
    untrack(() => void loadMappings());
  });

  $effect(() => {
    if (!vtsRuleOpen) return;
    untrack(() => {
      void loadMappings();
      // Every rule editor opening starts a refresh of the available hotkeys
      // and input parameters; the dialog stays usable while it completes.
      void refreshVTSAssets(true);
    });
  });

  $effect(() => {
    if (initialRefreshRequested || !vtsStatus?.connected) return;
    initialRefreshRequested = true;
    untrack(() => void refreshVTSAssets(true));
  });
</script>

{#snippet ruleDropPlaceholder()}
  <div
    class="h-14 rounded-lg border-2 border-dashed border-primary/40 bg-primary/5"
    data-rule-drop-placeholder
    transition:fade={{ duration: 120 }}
    aria-hidden="true"
  ></div>
{/snippet}

{#snippet matchesSummary(rule: VTSRule)}
  <span>{ruleFilter(rule)}</span>
  <span>·</span>
  <span>{amountLabel(rule)}</span>
  {#if rule.content_regex}
    <span>·</span>
    <span class="max-w-48 truncate font-mono" title={rule.content_regex}>
      /{rule.content_regex}/
    </span>
  {/if}
  {#if (rule.reset_after_ms ?? 0) > 0}
    <span>·</span>
    <span>
      {rule.action === "hotkey"
        ? t("consumers.vts.hotkeyResetShort", { ms: rule.reset_after_ms ?? 0 })
        : t("rule.resetValueShort", { ms: rule.reset_after_ms ?? 0 })}
    </span>
  {/if}
  {#if rule.mapping_name || rule.mapping_id}
    <span>·</span>
    <span class="truncate">
      {t("rule.mappingSummary", {
        name:
          rule.mapping_name ||
          mappingByID(rule.mapping_id)?.name ||
          rule.mapping_id,
      })}
    </span>
  {/if}
{/snippet}

{#snippet vtsRuleInfo(rule: VTSRule)}
  <div class="flex flex-wrap items-center gap-2">
    <span class="text-sm font-medium">{vtsRuleName(rule)}</span>
    <Badge
      variant={rule.enabled ? "secondary" : "outline"}
      class={rule.enabled ? "border-success/30 bg-success/10 text-success" : ""}
    >
      {rule.enabled ? t("common.enabled") : t("consumers.vts.ruleDisabled")}
    </Badge>
    <Badge variant="secondary">{vtsActionLabel(rule)}</Badge>
  </div>
  <div
    class="mt-1.5 flex flex-wrap items-center gap-x-2 gap-y-1 text-xs text-muted-foreground"
  >
    {@render matchesSummary(rule)}
  </div>
  <p class="mt-1.5 break-all font-mono text-xs text-muted-foreground">
    {vtsActionSummary(rule)}
  </p>
{/snippet}

<svelte:window ondragover={onWindowDragOver} ondrop={onWindowDrop} />

<Card>
  <CardHeader>
    <div class="space-y-1">
      <div class="flex items-center gap-4">
        <CardTitle>{t("consumers.vts.title")}</CardTitle>
        <Switch
          bind:checked={config.consumers.vts.enabled}
          aria-label={t("consumers.vts.enabled")}
        />
      </div>
      <CardDescription>{t("consumers.vts.description")}</CardDescription>
    </div>
  </CardHeader>
  <CardContent class="space-y-5">
    <div
      class="flex flex-wrap items-center gap-x-2 gap-y-1 rounded-lg border bg-muted/40 px-3 py-2 text-xs text-muted-foreground"
    >
      <Badge
        variant={vtsConnected ? "secondary" : "outline"}
        class={vtsConnected
          ? "border-success/30 bg-success/10 text-success"
          : ""}
      >
        {vtsConnectionLabel}
      </Badge>
      <span>{vtsTarget}</span>
      <span>·</span>
      <span>
        {t("consumers.vts.sentStatus", { count: vtsStatus?.sent ?? 0 })}
      </span>
      <span>·</span>
      <span class={cn((vtsStatus?.missed ?? 0) > 0 && "text-destructive")}>
        {t("consumers.vts.missedStatus", { count: vtsStatus?.missed ?? 0 })}
      </span>
      <span>·</span>
      <span class={cn((vtsStatus?.dropped ?? 0) > 0 && "text-destructive")}>
        {t("consumers.vts.droppedStatus", { count: vtsStatus?.dropped ?? 0 })}
      </span>
      <span>·</span>
      <span>
        {t("consumers.vts.queuedStatus", { count: vtsStatus?.queued ?? 0 })}
      </span>
      <span>·</span>
      <span class={cn((vtsStatus?.failed ?? 0) > 0 && "text-destructive")}>
        {t("consumers.vts.failedStatus", { count: vtsStatus?.failed ?? 0 })}
      </span>
    </div>

    <BannerStack items={vtsErrorBanners} class="mb-0" />

    <div class="space-y-4 rounded-lg border p-4">
      <div>
        <p class="text-sm font-medium">{t("consumers.vts.connectionTitle")}</p>
        <p class="mt-1 text-xs text-muted-foreground">
          {t("consumers.vts.connectionHint")}
        </p>
      </div>

      <div class="grid gap-3 sm:grid-cols-[1fr_170px]">
        <div class="space-y-2">
          <Label for="vts-host">{t("consumers.vts.host")}</Label>
          <Input
            id="vts-host"
            bind:value={config.consumers.vts.host}
            disabled={vtsVerified}
            class="font-mono"
          />
        </div>
        <div class="space-y-2">
          <Label for="vts-port">{t("consumers.vts.port")}</Label>
          <Input
            id="vts-port"
            type="number"
            min="1"
            max="65535"
            step="1"
            bind:value={config.consumers.vts.port}
            disabled={vtsVerified}
            onblur={() => {
              if (Number.isFinite(config.consumers.vts.port)) {
                config.consumers.vts.port = Math.trunc(
                  config.consumers.vts.port,
                );
              }
            }}
          />
        </div>
      </div>

      <div class="flex flex-wrap items-center gap-2">
        {#if vtsVerified}
          <Button
            size="sm"
            variant="outline"
            disabled={vtsForgetting || vtsConnecting || dirty}
            title={dirty
              ? t("consumers.vts.saveFirst")
              : t("consumers.vts.forgetHint")}
            onclick={() => void forgetVTS()}
          >
            {#if vtsForgetting}
              <LoaderCircle class="size-3.5 animate-spin" />
            {:else}
              <Unplug class="size-3.5" />
            {/if}
            {t("consumers.vts.forget")}
          </Button>
        {/if}
        <Button
          size="sm"
          disabled={dirty ||
            !config.consumers.vts.enabled ||
            vtsConnecting ||
            vtsForgetting}
          onclick={() => void connectVTS()}
        >
          {#if vtsConnecting}
            <LoaderCircle class="size-3.5 animate-spin" />
          {:else}
            <Plug class="size-3.5" />
          {/if}
          {vtsVerified
            ? t("consumers.vts.reconnect")
            : t("consumers.vts.verifyAndConnect")}
        </Button>
      </div>

      <p class="text-xs text-muted-foreground">
        {vtsVerified
          ? t("consumers.vts.verifiedHint")
          : t("consumers.vts.verifyHint")}
      </p>
      {#if dirty}
        <p class="text-xs text-muted-foreground">
          {t("consumers.vts.saveFirst")}
        </p>
      {/if}
    </div>

    <div class="space-y-3 rounded-lg border p-4">
      <div class="flex flex-wrap items-start justify-between gap-3">
        <div>
          <p class="text-sm font-medium">
            {t("consumers.vts.customParametersTitle")}
          </p>
          <p class="mt-1 text-xs text-muted-foreground">
            {t("consumers.vts.customParametersHint", {
              limit: VTS_MAX_PARAMETERS,
            })}
          </p>
        </div>
        <div class="flex flex-wrap items-center gap-2">
          <Badge variant="outline">
            {t("consumers.vts.parameterCount", {
              count: vtsParameters.length,
              limit: VTS_MAX_PARAMETERS,
            })}
          </Badge>
          <Button
            size="sm"
            variant="outline"
            disabled={parametersLimitReached}
            title={parametersLimitReached
              ? t("consumers.vts.parametersLimitReached", {
                  limit: VTS_MAX_PARAMETERS,
                })
              : undefined}
            onclick={openNewParameter}
          >
            <Plus class="size-3.5" />
            {t("consumers.vts.addParameter")}
          </Button>
        </div>
      </div>
      {#if vtsParameters.length === 0}
        <p
          class="rounded-lg border border-dashed px-4 py-6 text-center text-xs text-muted-foreground"
        >
          {t("consumers.vts.customParametersEmpty")}
        </p>
      {:else}
        <div class="divide-y rounded-lg border">
          {#each vtsParameters as parameter, index (parameter.name + ":" + index)}
            <div
              class="flex flex-wrap items-center justify-between gap-3 px-3 py-2.5"
            >
              <div class="min-w-0 flex-1">
                <div class="flex flex-wrap items-baseline gap-x-2 gap-y-1">
                  <span class="font-mono text-sm">{parameter.name}</span>
                  <span class="font-mono text-[11px] text-muted-foreground">
                    {parameter.min} ~ {parameter.max}
                  </span>
                  <span class="text-[11px] text-muted-foreground">
                    {t("consumers.vts.parameterDefaultShort", {
                      value: parameter.default_value,
                    })}
                  </span>
                </div>
                {#if parameter.explanation}
                  <p class="mt-0.5 text-xs text-muted-foreground">
                    {parameter.explanation}
                  </p>
                {/if}
              </div>
              <div class="flex shrink-0 items-center gap-1">
                <Button
                  variant="ghost"
                  size="icon-sm"
                  onclick={() => openEditParameter(parameter)}
                  aria-label={t("consumers.vts.editParameterAria", {
                    name: parameter.name,
                  })}
                >
                  <Pencil class="size-3.5" />
                </Button>
                <Button
                  variant="ghost"
                  size="icon-sm"
                  class="text-muted-foreground hover:text-destructive"
                  onclick={() => removeParameter(index)}
                  aria-label={t("consumers.vts.deleteParameterAria", {
                    name: parameter.name,
                  })}
                >
                  <Trash2 class="size-3.5" />
                </Button>
              </div>
            </div>
          {/each}
        </div>
      {/if}
      <p class="text-xs text-muted-foreground">
        {t("consumers.vts.customParametersSaveHint")}
      </p>
    </div>

    <div class="space-y-3">
      <div class="flex flex-wrap items-start justify-between gap-3">
        <div>
          <p class="text-sm font-medium">{t("consumers.vts.rulesTitle")}</p>
          <p class="mt-1 text-xs text-muted-foreground">
            {t("consumers.vts.rulesDescription")}
          </p>
        </div>
        <div class="flex flex-wrap items-center gap-2">
          <Badge variant="outline">
            {t("consumers.vts.totalRules", { count: vtsRules.length })}
          </Badge>
          <Button
            size="sm"
            variant="outline"
            disabled={!vtsConnected || vtsRefreshing}
            onclick={() => void refreshVTSAssets(false)}
          >
            {#if vtsRefreshing}
              <LoaderCircle class="size-3.5 animate-spin" />
            {:else}
              <RefreshCw class="size-3.5" />
            {/if}
            {t("consumers.vts.refreshAssets")}
          </Button>
          <ImportExportDialog
            scope="rule:vts"
            {config}
            {liveState}
            {dirty}
            {notify}
            {onImported}
          />
          <Button size="sm" variant="outline" onclick={openNewVTSRule}>
            <Plus class="size-3.5" />
            {t("consumers.vts.addRule")}
          </Button>
        </div>
      </div>

      {#if vtsRules.length === 0}
        <div
          class="rounded-lg border border-dashed px-6 py-10 text-center text-sm text-muted-foreground"
        >
          {t("consumers.vts.emptyRules")}
        </div>
      {:else}
        <div
          class="space-y-2"
          role="list"
          bind:this={vtsRulesEl}
          ondragover={onVTSRuleListDragOver}
          ondrop={(event) => {
            event.preventDefault();
            dropVTSRule();
          }}
        >
          {#each vtsRules as rule, index (rule.id)}
            <div
              class={cn(
                "space-y-2",
                draggingRuleId === rule.id && "h-0 overflow-hidden",
              )}
              animate:flip={{ duration: 160 }}
            >
              {#if dragTargetIndex === index}{@render ruleDropPlaceholder()}{/if}
              <div
                role="listitem"
                class={cn(
                  "rounded-lg border p-3",
                  !rule.enabled && "opacity-60",
                )}
              >
                <div class="flex flex-wrap items-start justify-between gap-3">
                  <div class="flex min-w-0 flex-1 items-start gap-2">
                    <div
                      class="flex shrink-0 flex-col items-center justify-between gap-1 self-stretch"
                    >
                      <button
                        type="button"
                        class="mt-0.5 flex size-8 shrink-0 cursor-grab items-center justify-center rounded-md text-muted-foreground hover:bg-accent hover:text-foreground active:cursor-grabbing"
                        draggable="true"
                        ondragstart={(event) =>
                          startVTSRuleDrag(event, rule.id)}
                        ondragend={endVTSRuleDrag}
                        aria-label={t("common.dragRuleAria", {
                          name: vtsRuleName(rule),
                        })}
                        title={t("common.dragRule")}
                      >
                        <GripVertical class="size-4" />
                      </button>
                      {#if orderEditKey === rule.id}
                        <input
                          class="h-6 w-10 shrink-0 rounded-md border border-input bg-background px-1 text-center text-xs tabular-nums outline-none focus-visible:border-ring focus-visible:ring-[3px] focus-visible:ring-ring/50"
                          type="text"
                          inputmode="numeric"
                          autocomplete="off"
                          bind:value={orderDraft}
                          use:focusOrderInput
                          aria-label={t("common.ruleOrderInputAria", {
                            name: vtsRuleName(rule),
                          })}
                          onblur={() => commitOrderEdit(rule)}
                          onkeydown={(event) => {
                            if (event.key === "Enter") {
                              event.preventDefault();
                              (event.currentTarget as HTMLInputElement).blur();
                            } else if (event.key === "Escape") {
                              event.preventDefault();
                              cancelOrderEdit();
                              (event.currentTarget as HTMLInputElement).blur();
                            }
                          }}
                        />
                      {:else}
                        <button
                          type="button"
                          class="flex h-6 min-w-6 shrink-0 cursor-pointer items-center justify-center rounded-md px-1 text-xs tabular-nums text-muted-foreground hover:bg-accent hover:text-foreground"
                          title={t("common.ruleOrderEdit")}
                          aria-label={t("common.ruleOrderEditAria", {
                            name: vtsRuleName(rule),
                          })}
                          onclick={() => startOrderEdit(rule, index)}
                        >
                          {index + 1}
                        </button>
                      {/if}
                    </div>
                    <div class="min-w-0 flex-1">
                      {@render vtsRuleInfo(rule)}
                    </div>
                  </div>
                  <div class="flex shrink-0 items-center gap-1">
                    <Button
                      variant="ghost"
                      size="sm"
                      disabled={dirty ||
                        testingVTS === rule.id ||
                        !rule.enabled}
                      title={dirty
                        ? t("consumers.vts.testNeedsSave")
                        : t("consumers.vts.ruleTest")}
                      onclick={() => void testVTSRule(rule)}
                    >
                      {#if testingVTS === rule.id}
                        <LoaderCircle class="size-3.5 animate-spin" />
                      {:else}
                        <Send class="size-3.5" />
                      {/if}
                      {t("consumers.vts.ruleTest")}
                    </Button>
                    <Button
                      variant="ghost"
                      size="icon-sm"
                      onclick={() => copyVTSRule(rule)}
                      aria-label={t("consumers.vts.copyRuleAria", {
                        name: vtsRuleName(rule),
                      })}
                    >
                      <Copy class="size-3.5" />
                    </Button>
                    <Button
                      variant="ghost"
                      size="icon-sm"
                      onclick={() => openEditVTSRule(rule)}
                      aria-label={t("consumers.vts.editRuleAria", {
                        name: vtsRuleName(rule),
                      })}
                    >
                      <Pencil class="size-3.5" />
                    </Button>
                    <Button
                      variant="ghost"
                      size="icon-sm"
                      class="text-muted-foreground hover:text-destructive"
                      onclick={() => askDeleteVTSRule(rule)}
                      aria-label={t("consumers.vts.deleteRuleAria", {
                        name: vtsRuleName(rule),
                      })}
                    >
                      <Trash2 class="size-3.5" />
                    </Button>
                  </div>
                </div>
              </div>
            </div>
          {/each}
          {#if dragTargetIndex === vtsRules.length}{@render ruleDropPlaceholder()}{/if}
        </div>
      {/if}
      <p class="text-xs text-muted-foreground">
        {t("rule.saveHint")}
        {t("common.ruleOrderHint")}
      </p>
    </div>
  </CardContent>
</Card>

<VTSRuleEditor
  bind:open={vtsRuleOpen}
  rule={vtsDraft}
  {mappings}
  hotkeys={vtsHotkeys}
  parameters={vtsAvailableParameters}
  editing={editingVTSRule}
  onSave={saveVTSRule}
  onCancel={() => (vtsRuleOpen = false)}
  onDelete={() => {
    if (vtsDraft) askDeleteVTSRule(vtsDraft);
  }}
/>

<VTSParameterDialog
  bind:open={parameterOpen}
  parameter={parameterDraft}
  takenNames={parameterTakenNames}
  editing={editingParameter}
  onSave={saveParameter}
  onCancel={() => (parameterOpen = false)}
/>

<RuleDeleteDialog
  bind:open={vtsDeleteOpen}
  title={t("consumers.vts.ruleDeleteTitle")}
  description={t("consumers.vts.ruleDeleteDescription")}
  onConfirm={confirmDeleteVTSRule}
>
  {#if vtsDeleteTarget}{@render vtsRuleInfo(vtsDeleteTarget)}{/if}
</RuleDeleteDialog>
