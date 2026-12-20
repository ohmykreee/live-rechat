<script lang="ts">
  import { onDestroy, untrack } from "svelte";
  import { flip } from "svelte/animate";
  import { fade } from "svelte/transition";
  import QRCode from "qrcode";
  import Check from "@lucide/svelte/icons/check";
  import Copy from "@lucide/svelte/icons/copy";
  import Eye from "@lucide/svelte/icons/eye";
  import GripVertical from "@lucide/svelte/icons/grip-vertical";
  import LoaderCircle from "@lucide/svelte/icons/loader-circle";
  import Pencil from "@lucide/svelte/icons/pencil";
  import Plus from "@lucide/svelte/icons/plus";
  import RefreshCw from "@lucide/svelte/icons/refresh-cw";
  import Send from "@lucide/svelte/icons/send";
  import Trash2 from "@lucide/svelte/icons/trash-2";
  import TriangleAlert from "@lucide/svelte/icons/triangle-alert";
  import Upload from "@lucide/svelte/icons/upload";
  import Zap from "@lucide/svelte/icons/zap";
  import { api } from "$lib/api";
  import { t } from "$lib/i18n";
  import {
    DGLAB_PULSE_MAX_BYTES,
    dglabCustomSlotID,
    dglabCustomWaveformAvailable,
    parseDGLabPulse,
  } from "$lib/dglab-pulse";
  import {
    DGLAB_BUILTIN_WAVEFORMS,
    type DGLabBuiltinWaveform,
  } from "$lib/dglab-waveforms";
  import type { MatchRuleForm } from "$lib/match-rule";
  import {
    contentRegexApplies,
    defaultRuleKind,
    fitRuleName,
  } from "$lib/match-rule";
  import {
    amountLabel,
    mappingByID,
    nextID,
    ruleFilter,
  } from "$lib/rule-summary";
  import type {
    AppConfig,
    DGLabDevice,
    DGLabPairing,
    DGLabRule,
    ImportedSettings,
    Mapping,
    Notify,
    StateResponse,
  } from "$lib/types";
  import { PLATFORMS } from "$lib/types";
  import { takeRuleForUndo } from "$lib/rule-undo";
  import { cn, moveItemToIndex, moveItemToPosition } from "$lib/utils";
  import DGLabRuleEditor from "$lib/components/DGLabRuleEditor.svelte";
  import DGLabWaveformPreview from "$lib/components/DGLabWaveformPreview.svelte";
  import ImportExportDialog from "$lib/components/ImportExportDialog.svelte";
  import RuleDeleteDialog from "$lib/components/RuleDeleteDialog.svelte";
  import UrlCodeBlock from "$lib/components/UrlCodeBlock.svelte";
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
  import {
    Select,
    SelectContent,
    SelectItem,
    SelectTrigger,
    SelectValue,
  } from "$lib/components/ui/select";
  import { Switch } from "$lib/components/ui/switch";

  type Props = {
    config: AppConfig;
    liveState: StateResponse | null;
    notify: Notify;
    dirty: boolean;
    mappings: Mapping[];
    onImported: (outcome: ImportedSettings) => void;
    onRefreshState?: () => Promise<void> | void;
    onDialogOpen: () => void;
    active: boolean;
  };

  let {
    config,
    liveState,
    notify,
    dirty,
    mappings,
    onImported,
    onRefreshState,
    onDialogOpen,
    active,
  }: Props = $props();

  let dglabOpen = $state(false);
  let dglabPreviewOpen = $state(false);
  let dglabPreviewText = $state("");
  let dglabPreviewTitle = $state("");
  let dglabPreviewPicker = $state(false);
  let dglabPreviewWaveform = $state<DGLabBuiltinWaveform>("tide");
  let editingDGLab = $state(false);
  let dglabDraft = $state<DGLabRule>(blankDGLabRule());
  let dglabDeleteOpen = $state(false);
  let dglabDeleteTarget = $state<DGLabRule | null>(null);
  let testingDGLab = $state("");
  let dglabRefreshing = $state(false);
  let dglabPairing = $state<DGLabPairing | null>(null);
  let dglabPairIndex = $state(0);
  let dglabPairCustom = $state(false);
  let dglabCustomScheme = $state<"ws" | "wss">("ws");
  let dglabCustomHost = $state("");
  let dglabCustomPort = $state("");
  let dglabQR = $state("");
  let dglabPairingLoading = $state(false);
  let dglabLinkCopied = $state(false);
  let dglabCopyTimer: number | undefined;
  let draggingRuleId = $state("");
  let dragTargetIndex = $state(-1);
  let orderEditKey = $state("");
  let orderDraft = $state("");
  let dglabRulesEl = $state<HTMLDivElement | undefined>(undefined);
  let dragGhost: HTMLImageElement | undefined;

  const dglabRules = $derived(config.consumers.dglab.rules);
  const dglabStatus = $derived(liveState?.dglab);
  const dglabDevices = $derived(dglabStatus?.devices ?? []);
  const dglabUnsupportedSlots = $derived(
    new Set(
      dglabDevices
        .filter((device) => !device.supported)
        .map((device) => device.slot_id),
    ),
  );
  const dglabCustomWaveforms = $derived(
    config.consumers.dglab.custom_waveforms,
  );
  const dglabCustomSummaries = $derived(
    dglabCustomWaveforms.map((text) => {
      const trimmed = text.trim();
      if (!trimmed) return null;
      const result = parseDGLabPulse(trimmed);
      return result.ok ? result.summary : null;
    }),
  );
  const dglabPairURL = $derived.by(() => {
    if (!dglabPairing) return "";
    if (dglabPairCustom) return customDGLabPairURL(dglabPairing);
    return dglabPairing.urls[dglabPairIndex] ?? "";
  });

  function nextDGLabID(): string {
    return nextID("dglab");
  }

  function blankDGLabRule(): DGLabRule {
    return {
      id: nextDGLabID(),
      name: t("consumers.dglab.defaultRuleName"),
      enabled: true,
      platforms: [...PLATFORMS],
      kind: "gift",
      mapping_id: "",
      mapping_name: "",
      content_regex: "",
      min_amount: 0,
      max_amount: 0,
      device_slots: [],
      channel: "A",
      intensity: 20,
      duration_ms: 3000,
      waveform: "breathe",
    };
  }

  function openNewDGLab(): void {
    dglabDraft = blankDGLabRule();
    editingDGLab = false;
    dglabOpen = true;
    onDialogOpen();
  }

  function openEditDGLab(rule: DGLabRule): void {
    dglabDraft = {
      ...rule,
      platforms:
        rule.platforms.length > 0 ? [...rule.platforms] : [...PLATFORMS],
      kind: defaultRuleKind(rule.kind),
      content_regex: rule.content_regex ?? "",
      device_slots: dglabEditableDeviceSlots(rule.device_slots ?? []),
      channel: rule.channel === "B" ? "B" : "A",
      waveform: rule.waveform ?? "",
    };
    editingDGLab = true;
    dglabOpen = true;
    onDialogOpen();
  }

  function saveDGLab(): void {
    const fallbackName = dglabDraft.kind
      ? t(`kind.${dglabDraft.kind}`)
      : t("consumers.dglab.defaultRuleName");
    const normalized: DGLabRule = {
      ...dglabDraft,
      name: dglabDraft.name.trim() || fallbackName,
      platforms: [...dglabDraft.platforms],
      content_regex: contentRegexApplies(dglabDraft.kind)
        ? dglabDraft.content_regex
        : "",
      device_slots: dglabEditableDeviceSlots(dglabDraft.device_slots),
      intensity: Math.trunc(dglabDraft.intensity),
      duration_ms: Math.trunc(dglabDraft.duration_ms),
    };
    const existing = config.consumers.dglab.rules.some(
      (rule) => rule.id === normalized.id,
    );
    if (existing) {
      config.consumers.dglab.rules = config.consumers.dglab.rules.map((rule) =>
        rule.id === normalized.id ? normalized : rule,
      );
      notify("info", t("consumers.dglab.ruleUpdated"));
    } else {
      config.consumers.dglab.rules = [
        ...config.consumers.dglab.rules,
        normalized,
      ];
      notify("info", t("consumers.dglab.ruleAdded"));
    }
    dglabOpen = false;
  }

  function copyDGLabRule(rule: DGLabRule): void {
    const copy: DGLabRule = {
      ...rule,
      id: nextDGLabID(),
      name: fitRuleName(
        t("consumers.dglab.ruleCopyName", { name: dglabRuleName(rule) }),
      ),
      platforms: [...rule.platforms],
      kind: defaultRuleKind(rule.kind),
      device_slots: dglabEditableDeviceSlots(rule.device_slots),
      content_regex: rule.content_regex ?? "",
    };
    config.consumers.dglab.rules = [...config.consumers.dglab.rules, copy];
    dglabDraft = copy;
    editingDGLab = true;
    dglabOpen = true;
    notify("info", t("consumers.dglab.ruleCopied"));
    onDialogOpen();
  }

  function askDeleteDGLab(rule: DGLabRule): void {
    dglabDeleteTarget = { ...rule };
    dglabDeleteOpen = true;
    dglabOpen = false;
  }

  function confirmDeleteDGLab(): void {
    if (!dglabDeleteTarget) return;
    const id = dglabDeleteTarget.id;
    dglabDeleteOpen = false;
    dglabDeleteTarget = null;
    const action = takeRuleForUndo(config, "dglab", id);
    if (action)
      notify("info", t("consumers.dglab.ruleDeleted"), { localUndo: action });
  }

  function dglabRuleName(rule: DGLabRule): string {
    return (
      rule.name.trim() ||
      (rule.kind ? t(`kind.${rule.kind}`) : t("consumers.dglab.unnamedRule"))
    );
  }

  function dglabWaveformLabel(value: string): string {
    if (!value) return t("consumers.dglab.waveformNone");
    const key = value.charAt(0).toUpperCase() + value.slice(1);
    return t(`consumers.dglab.waveform${key}`);
  }

  function dglabCustomSlotName(index: number): string {
    return t(`consumers.dglab.waveformCustom${index + 1}`);
  }

  async function uploadDGLabWaveform(
    index: number,
    event: Event,
  ): Promise<void> {
    const input = event.currentTarget as HTMLInputElement;
    const file = input.files?.[0];
    input.value = "";
    if (!file) return;
    if (file.size > DGLAB_PULSE_MAX_BYTES) {
      notify(
        "error",
        t("consumers.dglab.customWaveformTooLarge", {
          limit: DGLAB_PULSE_MAX_BYTES / 1024,
        }),
      );
      return;
    }
    let text = "";
    try {
      text = await file.text();
    } catch {
      notify("error", t("consumers.dglab.customWaveformReadFailed"));
      return;
    }
    const result = parseDGLabPulse(text);
    if (!result.ok) {
      notify(
        "error",
        t("consumers.dglab.customWaveformInvalid", {
          message: t(result.error.key, result.error.params),
        }),
      );
      return;
    }
    try {
      await api.dglabWaveformPreview(text.trim());
    } catch (error) {
      notify(
        "error",
        t("consumers.dglab.customWaveformInvalid", {
          message: error instanceof Error ? error.message : String(error),
        }),
      );
      return;
    }
    config.consumers.dglab.custom_waveforms[index] = text.trim();
    notify(
      "success",
      t("consumers.dglab.customWaveformSaved", {
        index: index + 1,
        sections: result.summary.sections,
        seconds: (result.summary.duration_ms / 1000).toFixed(1),
      }),
    );
  }

  function clearDGLabWaveform(index: number): void {
    config.consumers.dglab.custom_waveforms[index] = "";
    const id = dglabCustomSlotID(index);
    let affected = 0;
    config.consumers.dglab.rules = config.consumers.dglab.rules.map((rule) => {
      if (rule.waveform !== id) return rule;
      affected += 1;
      return { ...rule, waveform: "" };
    });
    notify(
      "info",
      affected > 0
        ? t("consumers.dglab.customWaveformClearRules", {
            index: index + 1,
            count: affected,
          })
        : t("consumers.dglab.customWaveformCleared", { index: index + 1 }),
    );
  }

  function dglabDeviceLabel(device: DGLabDevice): string {
    return `${device.name.trim() || device.slot_id} ${device.device_index}`;
  }

  function dglabClientLabel(clientSeq: number): string {
    return t("consumers.dglab.appNumber", { index: clientSeq });
  }

  function dglabMultipleClients(): boolean {
    return new Set(dglabDevices.map((device) => device.client_seq)).size > 1;
  }

  function dglabEditableDeviceSlots(slots: string[]): string[] {
    return slots.filter((slot) => !dglabUnsupportedSlots.has(slot));
  }

  function openDGLabPreview(index: number): void {
    dglabPreviewPicker = false;
    dglabPreviewText = config.consumers.dglab.custom_waveforms[index] ?? "";
    dglabPreviewTitle = `${dglabCustomSlotName(index)} · ${t("consumers.dglab.previewTitle")}`;
    dglabPreviewOpen = true;
  }

  function openBuiltinDGLabPreview(): void {
    dglabPreviewPicker = true;
    dglabPreviewText = "";
    dglabPreviewTitle = t("consumers.dglab.builtinWaveformDialogTitle");
    dglabPreviewOpen = true;
  }

  function dglabRuleSummary(rule: DGLabRule): string {
    const multipleClients = dglabMultipleClients();
    const slots = dglabEditableDeviceSlots(rule.device_slots);
    const devices =
      slots.length > 0
        ? slots.map((slot) => {
            const device = dglabDevices.find((item) => item.slot_id === slot);
            if (!device) return slot;
            const label = dglabDeviceLabel(device);
            return multipleClients
              ? `${label} · ${dglabClientLabel(device.client_seq)}`
              : label;
          })
        : [t("consumers.dglab.deviceAutomatic")];
    const parts = [
      devices.join(" · "),
      t("consumers.dglab.summaryChannel", { channel: rule.channel }),
    ];
    if (rule.intensity > 0)
      parts.push(
        t("consumers.dglab.summaryIntensity", { intensity: rule.intensity }),
      );
    parts.push(
      t("consumers.dglab.summaryDuration", {
        seconds: String(rule.duration_ms / 1000),
      }),
    );
    if (rule.waveform) parts.push(dglabWaveformLabel(rule.waveform));
    return parts.join(" · ");
  }

  async function testDGLabRule(rule: DGLabRule): Promise<void> {
    if (dirty) {
      notify("error", t("consumers.dglab.testNeedsSave"));
      return;
    }
    testingDGLab = rule.id;
    try {
      await api.testDGLab(rule);
      notify("success", t("consumers.dglab.testSent"));
    } catch (error) {
      notify(
        "error",
        t("consumers.dglab.testFailedDetail", {
          message: error instanceof Error ? error.message : String(error),
        }),
      );
    } finally {
      testingDGLab = "";
    }
  }

  async function renderDGLabQR(url: string): Promise<void> {
    if (!url) {
      dglabQR = "";
      return;
    }
    const content = `https://dungeon-lab.cn/s/?v=1&action=socket&url=${encodeURIComponent(url)}`;
    try {
      dglabQR = await QRCode.toDataURL(content, {
        margin: 1,
        width: 220,
        errorCorrectionLevel: "M",
      });
    } catch {
      dglabQR = "";
    }
  }

  async function refreshDGLabState(): Promise<void> {
    if (dglabRefreshing) return;
    dglabRefreshing = true;
    try {
      await api.refreshDGLab();
      await onRefreshState?.();
    } catch (error) {
      notify(
        "error",
        t("consumers.dglab.refreshFailed", {
          message: error instanceof Error ? error.message : String(error),
        }),
      );
    } finally {
      dglabRefreshing = false;
    }
  }

  async function refreshDGLabPairing(): Promise<void> {
    dglabPairingLoading = true;
    try {
      const pairing = await api.dglabPairing();
      dglabPairing = pairing;
      if (!dglabPairCustom && dglabPairIndex >= pairing.urls.length)
        dglabPairIndex = 0;
      const url = dglabPairCustom
        ? customDGLabPairURL(pairing)
        : (pairing.urls[dglabPairIndex] ?? "");
      await renderDGLabQR(url);
    } catch (error) {
      notify("error", error instanceof Error ? error.message : String(error));
    } finally {
      dglabPairingLoading = false;
    }
  }

  function customDGLabPairURL(pairing: DGLabPairing): string {
    const host = dglabCustomHost.trim();
    if (!host || /[\s/?#@]/.test(host)) return "";
    const portText = dglabCustomPort.trim();
    let portPart = "";
    if (portText !== "") {
      if (!/^\d+$/.test(portText)) return "";
      const port = Number(portText);
      if (!Number.isInteger(port) || port < 1 || port > 65535) return "";
      portPart = `:${port}`;
    }
    const hostPart =
      host.includes(":") && !host.startsWith("[") ? `[${host}]` : host;
    const url = `${dglabCustomScheme}://${hostPart}${portPart}/dglab?tid=${encodeURIComponent(pairing.target_id)}`;
    try {
      if (!new URL(url).hostname) return "";
      return url;
    } catch {
      return "";
    }
  }

  function prefillDGLabCustom(): void {
    const source =
      dglabPairing?.urls[dglabPairIndex] ?? dglabPairing?.urls[0] ?? "";
    if (!source) return;
    try {
      const parsed = new URL(source);
      if (!dglabCustomHost.trim()) {
        dglabCustomHost = parsed.hostname;
        dglabCustomScheme = parsed.protocol === "wss:" ? "wss" : "ws";
      }
      if (!dglabCustomPort.trim()) dglabCustomPort = parsed.port;
    } catch {
      // Keep the current custom values.
    }
  }

  function selectDGLabCustomScheme(value: string): void {
    dglabCustomScheme = value === "wss" ? "wss" : "ws";
  }

  function selectDGLabPairURL(value: string): void {
    if (value === "custom") {
      dglabPairCustom = true;
      prefillDGLabCustom();
    } else {
      dglabPairCustom = false;
      dglabPairIndex = Number(value);
    }
    const url = dglabPairCustom
      ? dglabPairing
        ? customDGLabPairURL(dglabPairing)
        : ""
      : (dglabPairing?.urls[dglabPairIndex] ?? "");
    void renderDGLabQR(url);
  }

  function pairingHost(url: string): string {
    try {
      return new URL(url).host;
    } catch {
      return url;
    }
  }

  async function copyDGLabLink(): Promise<void> {
    const url = dglabPairURL;
    if (!url) {
      notify("error", t("consumers.dglab.pairingMissing"));
      return;
    }
    try {
      await navigator.clipboard.writeText(url);
      dglabLinkCopied = true;
      if (dglabCopyTimer !== undefined) window.clearTimeout(dglabCopyTimer);
      dglabCopyTimer = window.setTimeout(() => (dglabLinkCopied = false), 1600);
      notify("success", t("consumers.dglab.linkCopySuccess"));
    } catch {
      notify("error", t("consumers.dglab.linkCopyFailed"));
    }
  }

  function startRuleDrag(event: DragEvent, id: string): void {
    draggingRuleId = id;
    dragTargetIndex = -1;
    if (event.dataTransfer) {
      dragGhost ??= new Image();
      dragGhost.src =
        "data:image/gif;base64,R0lGODlhAQABAIAAAAAAAP///ywAAAAAAQABAAACAUwAOw==";
      event.dataTransfer.setDragImage(dragGhost, 0, 0);
      event.dataTransfer.effectAllowed = "move";
      event.dataTransfer.setData("text/plain", id);
    }
  }

  function endRuleDrag(): void {
    draggingRuleId = "";
    dragTargetIndex = -1;
  }

  function startOrderEdit(id: string, index: number): void {
    orderEditKey = id;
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

  function commitOrderEdit(id: string): void {
    if (orderEditKey !== id) return;
    const text = orderDraft.trim();
    cancelOrderEdit();
    const value = text === "" ? Number.NaN : Number(text);
    if (!Number.isFinite(value)) return;
    const target = Math.trunc(value) - 1;
    config.consumers.dglab.rules = moveItemToPosition(
      config.consumers.dglab.rules,
      id,
      target,
    );
  }

  function updateDragTarget(clientX: number, clientY: number): void {
    const list = dglabRulesEl;
    const count = dglabRules.length;
    if (!list || count === 0) return;
    const rect = list.getBoundingClientRect();
    const inside =
      clientX >= rect.left &&
      clientX <= rect.right &&
      clientY >= rect.top &&
      clientY <= rect.bottom;
    if (!inside) {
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

  function onRuleListDragOver(event: DragEvent): void {
    if (!draggingRuleId) return;
    event.preventDefault();
    if (event.dataTransfer) event.dataTransfer.dropEffect = "move";
    updateDragTarget(event.clientX, event.clientY);
  }

  function onWindowDragOver(event: DragEvent): void {
    if (!draggingRuleId) return;
    if (
      dglabRulesEl &&
      event.target instanceof Node &&
      dglabRulesEl.contains(event.target)
    )
      return;
    event.preventDefault();
    if (event.dataTransfer) event.dataTransfer.dropEffect = "move";
    updateDragTarget(event.clientX, event.clientY);
  }

  function dropDGLabRule(): void {
    if (!draggingRuleId || dragTargetIndex < 0) return;
    config.consumers.dglab.rules = moveItemToIndex(
      config.consumers.dglab.rules,
      draggingRuleId,
      dragTargetIndex,
    );
    endRuleDrag();
  }

  function onWindowDrop(event: DragEvent): void {
    if (!draggingRuleId) return;
    if (
      dglabRulesEl &&
      event.target instanceof Node &&
      dglabRulesEl.contains(event.target)
    )
      return;
    event.preventDefault();
    updateDragTarget(event.clientX, event.clientY);
    dropDGLabRule();
  }

  $effect(() => {
    if (!active) return;
    // Refresh on every visit so a server restart with a new pairing id cannot
    // leave an outdated QR code on screen.
    untrack(() => void refreshDGLabPairing());
  });

  $effect(() => {
    if (!dglabPairCustom || !dglabPairing) return;
    const url = dglabPairURL;
    untrack(() => void renderDGLabQR(url));
  });

  onDestroy(() => {
    if (dglabCopyTimer !== undefined) window.clearTimeout(dglabCopyTimer);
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

{#snippet ruleHandle(id: string, index: number, name: string)}
  <div
    class="flex shrink-0 flex-col items-center justify-between gap-1 self-stretch"
  >
    <button
      type="button"
      class="mt-0.5 flex size-8 shrink-0 cursor-grab items-center justify-center rounded-md text-muted-foreground hover:bg-accent hover:text-foreground active:cursor-grabbing"
      draggable="true"
      ondragstart={(event) => startRuleDrag(event, id)}
      ondragend={endRuleDrag}
      aria-label={t("common.dragRuleAria", { name })}
      title={t("common.dragRule")}
    >
      <GripVertical class="size-4" />
    </button>
    {#if orderEditKey === id}
      <input
        class="h-6 w-10 shrink-0 rounded-md border border-input bg-background px-1 text-center text-xs tabular-nums outline-none focus-visible:border-ring focus-visible:ring-[3px] focus-visible:ring-ring/50"
        type="text"
        inputmode="numeric"
        autocomplete="off"
        bind:value={orderDraft}
        use:focusOrderInput
        aria-label={t("common.ruleOrderInputAria", { name })}
        onblur={() => commitOrderEdit(id)}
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
        aria-label={t("common.ruleOrderEditAria", { name })}
        onclick={() => startOrderEdit(id, index)}
      >
        {index + 1}
      </button>
    {/if}
  </div>
{/snippet}

{#snippet matchRuleSummary(rule: MatchRuleForm, resetAfterMs: number)}
  <span>{ruleFilter(rule)}</span>
  <span>·</span>
  <span>{amountLabel(rule)}</span>
  {#if rule.content_regex}
    <span>·</span>
    <span class="max-w-48 truncate font-mono" title={rule.content_regex}>
      /{rule.content_regex}/
    </span>
  {/if}
  {#if resetAfterMs > 0}
    <span>·</span>
    <span>{t("rule.resetValueShort", { ms: resetAfterMs })}</span>
  {/if}
  {#if rule.mapping_name || rule.mapping_id}
    <span>·</span>
    <span class="truncate">
      {t("rule.mappingSummary", {
        name:
          rule.mapping_name ||
          mappingByID(mappings, rule.mapping_id)?.name ||
          rule.mapping_id,
      })}
    </span>
  {/if}
{/snippet}

{#snippet dglabRuleInfo(rule: DGLabRule)}
  <div class="flex flex-wrap items-center gap-2">
    <span class="text-sm font-medium">{dglabRuleName(rule)}</span>
    <Badge
      variant={rule.enabled ? "secondary" : "outline"}
      class={rule.enabled ? "border-success/30 bg-success/10 text-success" : ""}
    >
      {rule.enabled ? t("common.enabled") : t("consumers.dglab.ruleDisabled")}
    </Badge>
  </div>
  <div
    class="mt-1.5 flex flex-wrap items-center gap-x-2 gap-y-1 text-xs text-muted-foreground"
  >
    {@render matchRuleSummary(rule, 0)}
  </div>
  <p class="mt-1.5 text-xs text-muted-foreground">{dglabRuleSummary(rule)}</p>
{/snippet}

{#snippet dglabRefreshButton()}
  <Button
    size="sm"
    variant="outline"
    class="shrink-0"
    disabled={dglabPairingLoading}
    onclick={() => void refreshDGLabPairing()}
  >
    {#if dglabPairingLoading}
      <LoaderCircle class="size-3.5 animate-spin" />
    {:else}
      <RefreshCw class="size-3.5" />
    {/if}
    {t("consumers.dglab.refresh")}
  </Button>
{/snippet}

<Card>
  <CardHeader>
    <div class="space-y-1">
      <div class="flex flex-wrap items-center gap-3">
        <CardTitle>{t("consumers.dglab.title")}</CardTitle>
        <Switch
          bind:checked={config.consumers.dglab.enabled}
          aria-label={t("consumers.dglab.enabled")}
        />
      </div>
      <CardDescription>{t("consumers.dglab.description")}</CardDescription>
    </div>
  </CardHeader>
  <CardContent class="space-y-5">
    <div
      class="flex flex-wrap items-center gap-x-2 gap-y-1 rounded-lg border bg-muted/40 px-3 py-2 text-xs text-muted-foreground"
    >
      <Badge variant={liveState?.dglab.enabled ? "secondary" : "outline"}>
        {liveState?.dglab.enabled ? t("common.enabled") : t("status.disabled")}
      </Badge>
      <span>
        {t("consumers.dglab.pairedStatus", { count: dglabStatus?.paired ?? 0 })}
      </span>
      <span>·</span>
      <span>
        {t("consumers.dglab.sentStatus", { count: dglabStatus?.sent ?? 0 })}
      </span>
      <span>·</span>
      <span class={cn((dglabStatus?.missed ?? 0) > 0 && "text-destructive")}>
        {t("consumers.dglab.missedStatus", { count: dglabStatus?.missed ?? 0 })}
      </span>
    </div>

    <div class="rounded-lg border p-4">
      <div class="min-w-0">
        <p class="text-sm font-medium">{t("consumers.dglab.pairingTitle")}</p>
        <p class="mt-1 max-w-2xl text-xs text-muted-foreground">
          {t("consumers.dglab.pairingDescription")}
        </p>
      </div>

      <div class="mt-4 flex flex-col gap-4 sm:flex-row sm:items-center">
        <div
          class="flex size-[220px] shrink-0 items-center justify-center rounded-lg border bg-white p-2"
        >
          {#if dglabQR}
            <img
              src={dglabQR}
              alt={t("consumers.dglab.pairingQR")}
              class="size-full"
            />
          {:else if dglabPairingLoading}
            <LoaderCircle class="size-5 animate-spin text-muted-foreground" />
          {:else}
            <span class="px-3 text-center text-xs text-muted-foreground">
              {t("consumers.dglab.pairingMissing")}
            </span>
          {/if}
        </div>
        <div class="min-w-0 flex-1 space-y-3">
          {#if dglabPairing}
            <div class="flex flex-wrap items-center gap-2">
              <Select
                type="single"
                value={dglabPairCustom ? "custom" : String(dglabPairIndex)}
                onValueChange={(next) => selectDGLabPairURL(next)}
              >
                <SelectTrigger class="w-full sm:w-72">
                  <SelectValue>
                    {dglabPairCustom
                      ? t("consumers.dglab.pairingCustom")
                      : pairingHost(dglabPairURL)}
                  </SelectValue>
                </SelectTrigger>
                <SelectContent>
                  {#each dglabPairing.urls as url, index (url)}
                    <SelectItem value={String(index)} label={pairingHost(url)}>
                      {pairingHost(url)}
                    </SelectItem>
                  {/each}
                  <SelectItem
                    value="custom"
                    label={t("consumers.dglab.pairingCustom")}
                  >
                    {t("consumers.dglab.pairingCustom")}
                  </SelectItem>
                </SelectContent>
              </Select>
              {@render dglabRefreshButton()}
            </div>
            {#if dglabPairCustom}
              <div class="grid gap-3 sm:grid-cols-[96px_minmax(0,1fr)_120px]">
                <div class="space-y-1.5">
                  <Label for="dglab-custom-scheme">
                    {t("consumers.dglab.pairingCustomScheme")}
                  </Label>
                  <Select
                    type="single"
                    value={dglabCustomScheme}
                    onValueChange={(next) => selectDGLabCustomScheme(next)}
                  >
                    <SelectTrigger id="dglab-custom-scheme" class="w-full">
                      <SelectValue>{dglabCustomScheme}</SelectValue>
                    </SelectTrigger>
                    <SelectContent>
                      <SelectItem value="ws" label="ws">ws</SelectItem>
                      <SelectItem value="wss" label="wss">wss</SelectItem>
                    </SelectContent>
                  </Select>
                </div>
                <div class="space-y-1.5">
                  <Label for="dglab-custom-host">
                    {t("consumers.dglab.pairingCustomHost")}
                  </Label>
                  <Input
                    id="dglab-custom-host"
                    bind:value={dglabCustomHost}
                    placeholder={t(
                      "consumers.dglab.pairingCustomHostPlaceholder",
                    )}
                    autocomplete="off"
                    spellcheck="false"
                  />
                </div>
                <div class="space-y-1.5">
                  <Label for="dglab-custom-port">
                    {t("consumers.dglab.pairingCustomPort")}
                  </Label>
                  <Input
                    id="dglab-custom-port"
                    bind:value={dglabCustomPort}
                    inputmode="numeric"
                    placeholder={dglabCustomScheme === "wss" ? "443" : "80"}
                    autocomplete="off"
                  />
                </div>
              </div>
              {#if dglabPairURL}
                <p class="text-xs text-muted-foreground">
                  {t("consumers.dglab.pairingCustomHint")}
                </p>
              {:else}
                <p class="text-xs text-destructive">
                  {t("consumers.dglab.pairingCustomInvalid")}
                </p>
              {/if}
            {/if}
            {#if dglabPairURL}
              <UrlCodeBlock value={dglabPairURL} class="min-w-0 text-xs" />
            {:else if !dglabPairCustom}
              <p class="min-w-0 text-xs text-muted-foreground">
                {t("consumers.dglab.pairingMissing")}
              </p>
            {/if}
            <div class="flex flex-wrap items-center gap-2">
              <Button
                size="sm"
                variant="outline"
                disabled={!dglabPairURL}
                onclick={() => void copyDGLabLink()}
              >
                {#if dglabLinkCopied}
                  <Check class="size-3.5" />
                {:else}
                  <Copy class="size-3.5" />
                {/if}
                {dglabLinkCopied
                  ? t("consumers.dglab.linkCopied")
                  : t("consumers.dglab.copyLink")}
              </Button>
              <Badge
                variant={(dglabStatus?.paired ?? 0) > 0
                  ? "secondary"
                  : "outline"}
              >
                {(dglabStatus?.paired ?? 0) > 0
                  ? t("consumers.dglab.pairedStatus", {
                      count: dglabStatus?.paired ?? 0,
                    })
                  : t("consumers.dglab.pairingWaiting")}
              </Badge>
            </div>
          {:else if !dglabPairingLoading}
            <div class="flex flex-wrap items-center gap-2">
              <p class="min-w-0 text-xs text-muted-foreground">
                {t("consumers.dglab.pairingMissing")}
              </p>
              {@render dglabRefreshButton()}
            </div>
          {/if}
          {#if dglabPairing?.loopback}
            <div
              class="flex items-start gap-2 rounded-lg border border-warning/30 bg-warning/10 px-3 py-2 text-xs"
            >
              <TriangleAlert class="mt-0.5 size-4 shrink-0 text-warning" />
              <div>
                <p class="font-medium">
                  {t("consumers.dglab.pairingLoopbackTitle")}
                </p>
                <p class="mt-1 text-muted-foreground">
                  {t("consumers.dglab.pairingLoopbackHint")}
                </p>
              </div>
            </div>
          {/if}
          <p class="text-xs text-muted-foreground">
            {t("consumers.dglab.pairingHint")}
          </p>
        </div>
      </div>

      {#if dglabPairing?.https}
        <div
          class="mt-4 flex items-start gap-2 rounded-lg border border-warning/30 bg-warning/10 px-3 py-2 text-xs"
        >
          <TriangleAlert class="mt-0.5 size-4 shrink-0 text-warning" />
          <p class="text-muted-foreground">
            {t("consumers.dglab.pairingHTTPSHint")}
          </p>
        </div>
      {/if}
    </div>

    <div class="grid gap-4">
      <div class="rounded-lg border p-3">
        <div class="space-y-2">
          <Label for="dglab-max-intensity" class="text-sm font-medium">
            {t("consumers.dglab.maxIntensity")}
          </Label>
          <Input
            id="dglab-max-intensity"
            class="w-full"
            type="number"
            min="1"
            max="200"
            step="1"
            bind:value={config.consumers.dglab.max_intensity}
            onblur={() => {
              const value = config.consumers.dglab.max_intensity;
              if (Number.isFinite(value)) {
                config.consumers.dglab.max_intensity = Math.min(
                  200,
                  Math.max(1, Math.trunc(value)),
                );
              }
            }}
          />
          <p class="text-xs text-muted-foreground">
            {t("consumers.dglab.maxIntensityHint")}
          </p>
        </div>
      </div>
      <div class="rounded-lg border p-3">
        <p class="text-sm font-medium">
          {t("consumers.dglab.customWaveformTitle")}
        </p>
        <p class="mt-1 text-xs text-muted-foreground">
          {t("consumers.dglab.customWaveformHint")}
        </p>
        <ul class="mt-2 space-y-2">
          {#each dglabCustomWaveforms as text, index (index)}
            <li class="rounded-md border bg-muted/20 p-2">
              <div class="flex flex-wrap items-center gap-2">
                <span class="min-w-0 flex-1">
                  <span class="block text-xs font-medium">
                    {dglabCustomSlotName(index)}
                  </span>
                  <span class="block text-[11px] text-muted-foreground">
                    {#if dglabCustomSummaries[index]}
                      {t("consumers.dglab.customWaveformSet", {
                        sections: dglabCustomSummaries[index]?.sections,
                        seconds: (
                          (dglabCustomSummaries[index]?.duration_ms ?? 0) / 1000
                        ).toFixed(1),
                      })}
                    {:else if text.trim()}
                      {t("consumers.dglab.customWaveformBroken")}
                    {:else}
                      {t("consumers.dglab.customWaveformEmpty")}
                    {/if}
                  </span>
                </span>
                <input
                  id={`dglab-custom-file-${index}`}
                  type="file"
                  accept=".pulse,text/plain"
                  class="hidden"
                  onchange={(event) => void uploadDGLabWaveform(index, event)}
                />
                <Button
                  size="sm"
                  variant="outline"
                  class="h-7 gap-1 px-2 text-xs"
                  onclick={() =>
                    document
                      .getElementById(`dglab-custom-file-${index}`)
                      ?.click()}
                >
                  <Upload class="size-3" />
                  {text.trim()
                    ? t("consumers.dglab.customWaveformReplace")
                    : t("consumers.dglab.customWaveformUpload")}
                </Button>
                {#if text.trim()}
                  <Button
                    size="sm"
                    variant="outline"
                    class="h-7 gap-1 px-2 text-xs"
                    onclick={() => openDGLabPreview(index)}
                  >
                    <Eye class="size-3" />
                    {t("consumers.dglab.customWaveformPreview")}
                  </Button>
                  <Button
                    size="icon"
                    variant="ghost"
                    class="size-7 text-muted-foreground hover:text-destructive"
                    aria-label={t("consumers.dglab.customWaveformClear")}
                    onclick={() => clearDGLabWaveform(index)}
                  >
                    <Trash2 class="size-3.5" />
                  </Button>
                {/if}
              </div>
            </li>
          {/each}
          <li class="rounded-md border bg-muted/20 p-2">
            <div class="flex flex-wrap items-center gap-2">
              <span class="min-w-0 flex-1">
                <span class="block text-xs font-medium">
                  {t("consumers.dglab.builtinWaveformTitle")}
                </span>
                <span class="block text-[11px] text-muted-foreground">
                  {t("consumers.dglab.builtinWaveformHint", {
                    count: DGLAB_BUILTIN_WAVEFORMS.length,
                  })}
                </span>
              </span>
              <Button
                size="sm"
                variant="outline"
                class="h-7 gap-1 px-2 text-xs"
                onclick={openBuiltinDGLabPreview}
              >
                <Eye class="size-3" />
                {t("consumers.dglab.customWaveformPreview")}
              </Button>
            </div>
          </li>
        </ul>
        <p class="mt-2 text-[11px] text-muted-foreground">
          {t("consumers.dglab.customWaveformHardwareHint")}
        </p>
      </div>
    </div>

    <div class="rounded-lg border p-3">
      <div class="flex flex-wrap items-center justify-between gap-2">
        <p class="text-sm font-medium">
          {t("consumers.dglab.connectedDevices")}
        </p>
        <Button
          size="sm"
          variant="outline"
          class="h-7 shrink-0 px-2 text-xs"
          disabled={dglabRefreshing}
          onclick={() => void refreshDGLabState()}
        >
          {#if dglabRefreshing}
            <LoaderCircle class="size-3.5 animate-spin" />
          {:else}
            <RefreshCw class="size-3.5" />
          {/if}
          {t("consumers.dglab.refreshDevices")}
        </Button>
      </div>
      {#if dglabDevices.length > 0}
        <ul
          class="mt-2 grid gap-x-6 gap-y-2 text-xs text-muted-foreground sm:grid-cols-2"
        >
          {#each dglabDevices as device (device.slot_id)}
            <li class="flex items-start gap-2">
              <span
                class={cn(
                  "mt-0.5 flex size-6 shrink-0 items-center justify-center rounded-md",
                  device.connected
                    ? "bg-success/10 text-success"
                    : "bg-muted text-muted-foreground",
                )}
              >
                <Zap class="size-3.5" />
              </span>
              <span class="min-w-0 flex-1 space-y-0.5">
                <span class="flex flex-wrap items-center gap-x-2 gap-y-0.5">
                  <span
                    class={cn(
                      "font-medium text-foreground",
                      !device.connected && "text-muted-foreground",
                    )}
                  >
                    {dglabDeviceLabel(device)}
                  </span>
                  {#if !device.supported}
                    <span class="text-[11px] text-muted-foreground">
                      {t("consumers.dglab.deviceUnsupported")}
                    </span>
                  {/if}
                  <Badge
                    variant="outline"
                    class="h-4 px-1.5 text-[11px] font-normal"
                  >
                    {dglabClientLabel(device.client_seq)}
                  </Badge>
                </span>
                <span class="block">
                  {device.type} · {t("consumers.dglab.deviceIntensity", {
                    a: device.intensity_a,
                    b: device.intensity_b,
                  })} · {t("consumers.dglab.deviceBattery", {
                    battery: device.battery,
                  })}{#if !device.connected}
                    · {t("consumers.dglab.deviceDisconnected")}{/if}
                </span>
              </span>
            </li>
          {/each}
        </ul>
      {:else}
        <p class="mt-2 text-xs text-muted-foreground">
          {t("consumers.dglab.noDevices")}
        </p>
      {/if}
      {#if dglabDevices.some((device) => !device.supported)}
        <p class="mt-2 text-[11px] text-muted-foreground">
          {t("consumers.dglab.deviceUnsupportedHint")}
        </p>
      {/if}
    </div>

    {#if dglabStatus?.last_error}
      <p
        class="rounded-lg border border-destructive/30 px-3 py-2 text-xs text-destructive"
      >
        {t("consumers.dglab.lastError", { message: dglabStatus.last_error })}
      </p>
    {/if}

    <div class="space-y-3">
      <div class="flex flex-wrap items-start justify-between gap-3">
        <div>
          <p class="text-sm font-medium">{t("consumers.dglab.rulesTitle")}</p>
          <p class="mt-1 text-xs text-muted-foreground">
            {t("consumers.dglab.rulesDescription")}
          </p>
        </div>
        <div class="flex flex-wrap items-center gap-2">
          <Badge variant="outline">
            {t("consumers.dglab.totalRules", { count: dglabRules.length })}
          </Badge>
          <ImportExportDialog
            scope="rule:dglab"
            {config}
            {liveState}
            {dirty}
            {notify}
            {onImported}
          />
          <Button size="sm" variant="outline" onclick={openNewDGLab}>
            <Plus class="size-3.5" />
            {t("consumers.dglab.addRule")}
          </Button>
        </div>
      </div>

      {#if dglabRules.length === 0}
        <div
          class="rounded-lg border border-dashed px-6 py-10 text-center text-sm text-muted-foreground"
        >
          {t("consumers.dglab.empty")}
        </div>
      {:else}
        <div
          class="space-y-2"
          role="list"
          bind:this={dglabRulesEl}
          ondragover={onRuleListDragOver}
          ondrop={(event) => {
            event.preventDefault();
            dropDGLabRule();
          }}
        >
          {#each dglabRules as rule, index (rule.id)}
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
                    {@render ruleHandle(rule.id, index, dglabRuleName(rule))}
                    <div class="min-w-0 flex-1">
                      {@render dglabRuleInfo(rule)}
                    </div>
                  </div>
                  <div class="flex shrink-0 items-center gap-1">
                    <Button
                      variant="ghost"
                      size="sm"
                      disabled={dirty ||
                        testingDGLab === rule.id ||
                        !rule.enabled}
                      title={dirty
                        ? t("consumers.dglab.testNeedsSave")
                        : t("consumers.dglab.ruleTest")}
                      onclick={() => void testDGLabRule(rule)}
                    >
                      {#if testingDGLab === rule.id}
                        <LoaderCircle class="size-3.5 animate-spin" />
                      {:else}
                        <Send class="size-3.5" />
                      {/if}
                      {t("consumers.dglab.ruleTest")}
                    </Button>
                    <Button
                      variant="ghost"
                      size="icon-sm"
                      onclick={() => copyDGLabRule(rule)}
                      aria-label={t("consumers.dglab.copyRuleAria", {
                        name: dglabRuleName(rule),
                      })}
                    >
                      <Copy class="size-3.5" />
                    </Button>
                    <Button
                      variant="ghost"
                      size="icon-sm"
                      onclick={() => openEditDGLab(rule)}
                      aria-label={t("consumers.dglab.editRuleAria", {
                        name: dglabRuleName(rule),
                      })}
                    >
                      <Pencil class="size-3.5" />
                    </Button>
                    <Button
                      variant="ghost"
                      size="icon-sm"
                      class="text-muted-foreground hover:text-destructive"
                      onclick={() => askDeleteDGLab(rule)}
                      aria-label={t("consumers.dglab.deleteRuleAria", {
                        name: dglabRuleName(rule),
                      })}
                    >
                      <Trash2 class="size-3.5" />
                    </Button>
                  </div>
                </div>
              </div>
            </div>
          {/each}
          {#if dragTargetIndex === dglabRules.length}{@render ruleDropPlaceholder()}{/if}
        </div>
      {/if}
      <p class="text-xs text-muted-foreground">
        {t("consumers.dglab.saveHint")}
        {t("common.ruleOrderHint")}
      </p>
    </div>
  </CardContent>
</Card>

<svelte:window ondragover={onWindowDragOver} ondrop={onWindowDrop} />

<DGLabRuleEditor
  bind:open={dglabOpen}
  rule={dglabDraft}
  {mappings}
  devices={dglabDevices}
  customWaveforms={dglabCustomWaveforms}
  editing={editingDGLab}
  onSave={saveDGLab}
  onCancel={() => (dglabOpen = false)}
  onDelete={() => {
    if (dglabDraft) askDeleteDGLab(dglabDraft);
  }}
/>

<DGLabWaveformPreview
  bind:open={dglabPreviewOpen}
  bind:selected={dglabPreviewWaveform}
  text={dglabPreviewText}
  picker={dglabPreviewPicker}
  title={dglabPreviewTitle}
/>

<RuleDeleteDialog
  bind:open={dglabDeleteOpen}
  title={t("consumers.dglab.ruleDeleteTitle")}
  description={t("consumers.dglab.ruleDeleteDescription")}
  onConfirm={confirmDeleteDGLab}
>
  {#if dglabDeleteTarget}{@render dglabRuleInfo(dglabDeleteTarget)}{/if}
</RuleDeleteDialog>
