<script lang="ts">
  import ArrowDownUp from "@lucide/svelte/icons/arrow-down-up";
  import Download from "@lucide/svelte/icons/download";
  import FileJson from "@lucide/svelte/icons/file-json";
  import LoaderCircle from "@lucide/svelte/icons/loader-circle";
  import TriangleAlert from "@lucide/svelte/icons/triangle-alert";
  import { api } from "$lib/api";
  import { t } from "$lib/i18n";
  import { dglabCustomWaveformAvailable } from "$lib/dglab-pulse";
  import { defaultRuleKind } from "$lib/match-rule";
  import type {
    AppConfig,
    DGLabRule,
    ImportedSettings,
    Mapping,
    Notify,
    OSCRule,
    RuleScope,
    StateResponse,
    TransferData,
    TransferScope,
    VTSRule,
    WebHighlightRule,
    WebhookRule,
  } from "$lib/types";
  import { formatTime } from "$lib/utils";
  import { Badge } from "$lib/components/ui/badge";
  import { Button } from "$lib/components/ui/button";
  import {
    Dialog,
    DialogContent,
    DialogDescription,
    DialogFooter,
    DialogHeader,
    DialogTitle,
  } from "$lib/components/ui/dialog";

  const TRANSFER_FORMAT = "live-rechat-transfer";
  const TRANSFER_FORMAT_VERSION = 1;
  const MAX_FILE_BYTES = 16 * 1024 * 1024;
  const TRANSFER_SCOPES: TransferScope[] = [
    "styles",
    "rule:highlight",
    "rule:osc",
    "rule:vts",
    "rule:dglab",
    "rule:webhook",
  ];
  const scopeLabelKeys: Record<TransferScope, string> = {
    styles: "transfer.scope.styles",
    "rule:highlight": "transfer.scope.highlight",
    "rule:osc": "transfer.scope.osc",
    "rule:vts": "transfer.scope.vts",
    "rule:dglab": "transfer.scope.dglab",
    "rule:webhook": "transfer.scope.webhook",
  };

  type Props = {
    scope: TransferScope;
    config: AppConfig;
    liveState: StateResponse | null;
    dirty: boolean;
    notify: Notify;
    onImported: (outcome: ImportedSettings) => void | Promise<void>;
  };

  let { scope, config, liveState, dirty, notify, onImported }: Props = $props();

  let open = $state(false);
  let stage = $state<"main" | "confirm">("main");
  let exporting = $state(false);
  let dragging = $state(false);
  let importing = $state(false);
  let fileInput = $state<HTMLInputElement | undefined>(undefined);
  let pending = $state<TransferData | null>(null);
  let pendingFileName = $state("");
  let fileError = $state("");
  let importError = $state("");

  const scopeLabel = $derived(t(scopeLabelKeys[scope]));
  const currentVersion = $derived(liveState?.version ?? "");
  const currentVersionDisplay = $derived(
    liveState?.version_display || liveState?.version || "",
  );
  const currentChannel = $derived(liveState?.channel ?? "");
  const itemCount = $derived(pending?.items.length ?? 0);
  const fileChannel = $derived(pending?.channel ?? "");
  const versionMismatch = $derived(
    pending !== null &&
      (pending.version !== currentVersion || fileChannel !== currentChannel),
  );

  $effect(() => {
    if (!open) {
      stage = "main";
      dragging = false;
      pending = null;
      pendingFileName = "";
      fileError = "";
      importError = "";
    }
  });

  function channelText(value: string): string {
    return value || "Unknown";
  }

  function isTransferScope(value: unknown): value is TransferScope {
    return (
      typeof value === "string" && (TRANSFER_SCOPES as string[]).includes(value)
    );
  }

  function scopeLabelOf(value: TransferScope): string {
    return t(scopeLabelKeys[value]);
  }

  function exportFileName(target: TransferScope, exportedAt: string): string {
    const date = new Date(exportedAt);
    const pad = (value: number): string => String(value).padStart(2, "0");
    const stamp = `${date.getFullYear()}${pad(date.getMonth() + 1)}${pad(date.getDate())}-${pad(date.getHours())}${pad(date.getMinutes())}${pad(date.getSeconds())}`;
    return `live-rechat-${target.replace(":", "-")}-${stamp}.json`;
  }

  function downloadJSON(payload: TransferData, filename: string): void {
    const blob = new Blob([JSON.stringify(payload, null, 2)], {
      type: "application/json",
    });
    const url = URL.createObjectURL(blob);
    const link = document.createElement("a");
    link.href = url;
    link.download = filename;
    document.body.appendChild(link);
    link.click();
    link.remove();
    window.setTimeout(() => URL.revokeObjectURL(url), 1000);
  }

  async function fetchAllMappings(): Promise<Mapping[]> {
    const pageSize = 500;
    const items: Mapping[] = [];
    for (;;) {
      const response = await api.mappings({
        limit: pageSize,
        offset: items.length,
      });
      items.push(...response.items);
      if (response.items.length === 0 || items.length >= response.total)
        return items;
    }
  }

  async function collectItems(): Promise<unknown[]> {
    switch (scope) {
      case "styles":
        return await fetchAllMappings();
      case "rule:highlight":
        return config.consumers.web.highlight.rules;
      case "rule:osc":
        return config.consumers.osc.rules;
      case "rule:vts":
        return config.consumers.vts.rules;
      case "rule:dglab":
        return config.consumers.dglab.rules;
      case "rule:webhook":
        return config.consumers.webhook.rules;
    }
  }

  async function exportSettings(): Promise<void> {
    exporting = true;
    try {
      const items = await collectItems();
      const exportedAt = new Date().toISOString();
      const channel = liveState?.channel ?? "";
      downloadJSON(
        {
          format: TRANSFER_FORMAT,
          format_version: TRANSFER_FORMAT_VERSION,
          scope,
          version: liveState?.version ?? "",
          version_display: liveState?.version_display ?? "",
          ...(channel ? { channel } : {}),
          commit: liveState?.commit ?? "",
          exported_at: exportedAt,
          items,
        },
        exportFileName(scope, exportedAt),
      );
      notify("success", t("transfer.exportSuccess"));
    } catch (error) {
      const message = error instanceof Error ? error.message : String(error);
      notify("error", `${t("transfer.exportFailed")}：${message}`);
    } finally {
      exporting = false;
    }
  }

  function parseTransfer(raw: unknown): TransferData | string {
    if (!raw || typeof raw !== "object" || Array.isArray(raw))
      return t("transfer.invalidFile");
    const value = raw as Partial<TransferData>;
    if (value.format !== TRANSFER_FORMAT) return t("transfer.invalidFile");
    if (value.format_version !== TRANSFER_FORMAT_VERSION)
      return t("transfer.formatUnsupported");
    if (!isTransferScope(value.scope)) return t("transfer.structureInvalid");
    if (!Array.isArray(value.items)) return t("transfer.structureInvalid");
    if (
      value.items.some(
        (item) =>
          item === null || typeof item !== "object" || Array.isArray(item),
      )
    ) {
      return t("transfer.structureInvalid");
    }
    if (
      typeof value.version !== "string" ||
      (value.channel !== undefined &&
        value.channel !== null &&
        typeof value.channel !== "string") ||
      typeof value.exported_at !== "string" ||
      Number.isNaN(Date.parse(value.exported_at))
    ) {
      return t("transfer.structureInvalid");
    }
    if (value.scope !== scope) {
      return t("transfer.scopeMismatch", {
        fileScope: scopeLabelOf(value.scope),
        expectedScope: scopeLabelOf(scope),
      });
    }
    return value as TransferData;
  }

  async function acceptFile(file: File): Promise<void> {
    if (importing) return;
    stage = "main";
    fileError = "";
    pending = null;
    pendingFileName = file.name;
    if (file.size > MAX_FILE_BYTES) {
      fileError = t("transfer.fileTooLarge");
      return;
    }
    let raw: unknown;
    try {
      raw = JSON.parse(await file.text());
    } catch {
      fileError = t("transfer.invalidFile");
      return;
    }
    const parsed = parseTransfer(raw);
    if (typeof parsed === "string") {
      fileError = parsed;
      return;
    }
    pending = parsed;
    stage = "confirm";
  }

  function onFileChange(event: Event): void {
    const input = event.currentTarget as HTMLInputElement;
    const file = input.files?.[0];
    input.value = "";
    if (file) void acceptFile(file);
  }

  function handleDragOver(event: DragEvent): void {
    if (importing || !event.dataTransfer) return;
    if (!Array.from(event.dataTransfer.types).includes("Files")) return;
    event.preventDefault();
    event.dataTransfer.dropEffect = "copy";
    dragging = true;
  }

  function handleDragLeave(event: DragEvent): void {
    const current = event.currentTarget as HTMLElement | null;
    const next = event.relatedTarget as Node | null;
    if (current && next && current.contains(next)) return;
    dragging = false;
  }

  function handleDrop(event: DragEvent): void {
    if (importing) return;
    event.preventDefault();
    dragging = false;
    const file = event.dataTransfer?.files?.[0];
    if (file) void acceptFile(file);
  }

  function collectRuleIDs(cfg: AppConfig, seen: Set<string>): void {
    for (const rule of cfg.consumers.web.highlight.rules) seen.add(rule.id);
    for (const rule of cfg.consumers.osc.rules) seen.add(rule.id);
    for (const rule of cfg.consumers.vts.rules) seen.add(rule.id);
    for (const rule of cfg.consumers.dglab.rules) seen.add(rule.id);
    for (const rule of cfg.consumers.webhook.rules) seen.add(rule.id);
  }

  function nextRuleID(seen: Set<string>): string {
    for (;;) {
      const suffix =
        typeof crypto !== "undefined" && "randomUUID" in crypto
          ? crypto.randomUUID().slice(0, 8)
          : String(Date.now());
      const id = `rule-${suffix}`;
      if (!seen.has(id)) {
        seen.add(id);
        return id;
      }
    }
  }

  function assignRuleIDs<T extends { id: string; kind: string }>(
    items: T[],
    seen: Set<string>,
    added: string[],
  ): T[] {
    return items.map((rule) => {
      const id = nextRuleID(seen);
      added.push(id);
      return { ...rule, id, kind: defaultRuleKind(rule.kind) };
    });
  }

  async function confirmImport(): Promise<void> {
    if (!pending || importing || itemCount === 0) return;
    importing = true;
    importError = "";
    try {
      if (scope === "styles") {
        const result = await api.importMappings(pending.items as Mapping[]);
        open = false;
        notify(
          "success",
          t("transfer.importedStyles", {
            count: result.created + result.updated,
          }),
          { undo: result.undo },
        );
        await onImported({ scope, config: null, restartRequired: [] });
        return;
      }
      const next = JSON.parse(JSON.stringify(config)) as AppConfig;
      const seen = new Set<string>();
      collectRuleIDs(config, seen);
      const count = pending.items.length;
      const addedIDs: string[] = [];
      const ruleScope: RuleScope =
        scope === "rule:highlight"
          ? "highlight"
          : scope === "rule:osc"
            ? "osc"
            : scope === "rule:vts"
              ? "vts"
              : scope === "rule:dglab"
                ? "dglab"
                : "webhook";
      if (scope === "rule:highlight") {
        next.consumers.web.highlight.rules = [
          ...next.consumers.web.highlight.rules,
          ...assignRuleIDs(pending.items as WebHighlightRule[], seen, addedIDs),
        ];
      } else if (scope === "rule:osc") {
        next.consumers.osc.rules = [
          ...next.consumers.osc.rules,
          ...assignRuleIDs(pending.items as OSCRule[], seen, addedIDs),
        ];
      } else if (scope === "rule:vts") {
        const imported = assignRuleIDs(
          pending.items as VTSRule[],
          seen,
          addedIDs,
        ).map((rule) => ({
          ...rule,
          reset_after_ms: rule.reset_after_ms ?? 0,
          reset_value: rule.reset_value ?? 0,
        }));
        next.consumers.vts.rules = [...next.consumers.vts.rules, ...imported];
      } else if (scope === "rule:dglab") {
        const imported = assignRuleIDs(
          pending.items as DGLabRule[],
          seen,
          addedIDs,
        );
        next.consumers.dglab.rules = [
          ...next.consumers.dglab.rules,
          ...imported.map((rule) =>
            rule.waveform.startsWith("custom") &&
            !dglabCustomWaveformAvailable(
              next.consumers.dglab.custom_waveforms,
              rule.waveform,
            )
              ? { ...rule, waveform: "" as const }
              : rule,
          ),
        ];
      } else {
        next.consumers.webhook.rules = [
          ...next.consumers.webhook.rules,
          ...assignRuleIDs(pending.items as WebhookRule[], seen, addedIDs),
        ];
      }
      await onImported({
        scope,
        config: next,
        restartRequired: [],
        saved: false,
      });
      open = false;
      notify("success", t("transfer.importedRules", { count }), {
        localUndo: { kind: "remove-rules", scope: ruleScope, ids: addedIDs },
      });
    } catch (error) {
      importError = error instanceof Error ? error.message : String(error);
    } finally {
      importing = false;
    }
  }
</script>

<Button variant="outline" size="sm" onclick={() => (open = true)}>
  <ArrowDownUp class="size-3.5" />
  {t("transfer.button")}
</Button>

<Dialog bind:open>
  <DialogContent
    class={stage === "main" ? "sm:max-w-3xl" : "sm:max-w-lg"}
    ondragover={handleDragOver}
    ondragleave={handleDragLeave}
    ondrop={handleDrop}
  >
    <div
      class="relative max-h-[calc(100dvh-5rem)] space-y-4 overflow-y-auto"
      role="presentation"
    >
      <DialogHeader>
        <DialogTitle>
          {stage === "main" ? t("transfer.title") : t("transfer.confirmTitle")}
        </DialogTitle>
        <DialogDescription>
          {stage === "main"
            ? t("transfer.description", { scope: scopeLabel })
            : t(
                scope === "styles"
                  ? "transfer.confirmDescriptionStyles"
                  : "transfer.confirmDescriptionRules",
              )}
        </DialogDescription>
      </DialogHeader>

      {#if stage === "main"}
        <div class="grid gap-3 sm:grid-cols-2">
          <div class="flex flex-col rounded-lg border p-4">
            <p class="text-sm font-medium">{t("transfer.exportTitle")}</p>
            <p class="mt-1 text-xs text-muted-foreground">
              {t("transfer.exportDescription")}
            </p>
            <div class="flex flex-1 items-center justify-center py-8">
              <Button
                size="sm"
                disabled={exporting}
                onclick={() => void exportSettings()}
              >
                {#if exporting}
                  <LoaderCircle class="size-3.5 animate-spin" />
                {:else}
                  <Download class="size-3.5" />
                {/if}
                {exporting
                  ? t("transfer.exporting")
                  : t("transfer.exportButton")}
              </Button>
            </div>
          </div>

          <div class="flex flex-col rounded-lg border p-4">
            <p class="text-sm font-medium">{t("transfer.importTitle")}</p>
            <p class="mt-1 text-xs text-muted-foreground">
              {t("transfer.importDescription")}
            </p>
            <div class="flex flex-1 items-center justify-center py-4">
              <button
                type="button"
                class="m-1 flex min-h-40 w-full flex-col items-center justify-center gap-2 rounded-lg border border-dashed px-4 py-6 text-center transition-colors hover:border-primary/60 hover:bg-muted/40 focus-visible:ring-3 focus-visible:ring-ring/50 focus-visible:outline-none"
                onclick={() => fileInput?.click()}
              >
                <FileJson class="size-5 text-muted-foreground" />
                <span class="text-sm font-medium">
                  {t("transfer.dropHere")}
                </span>
                <span class="text-xs text-muted-foreground">
                  {t("transfer.dropHint")}
                </span>
                {#if pendingFileName}
                  <span
                    class="max-w-full truncate text-xs text-foreground"
                    title={pendingFileName}
                  >
                    {pendingFileName}
                  </span>
                {/if}
              </button>
              <input
                bind:this={fileInput}
                type="file"
                accept=".json,application/json"
                class="hidden"
                onchange={onFileChange}
              />
            </div>
            {#if fileError}
              <p class="text-xs text-destructive">{fileError}</p>
            {/if}
          </div>
        </div>
      {:else if pending}
        <div class="space-y-3">
          <div class="rounded-lg border bg-muted/40 px-3 py-2.5">
            <div class="flex items-center justify-between gap-2">
              <p class="truncate text-sm font-medium" title={pendingFileName}>
                {pendingFileName}
              </p>
              <Badge variant="outline">{scopeLabel}</Badge>
            </div>
            <p class="mt-1 text-xs text-muted-foreground">
              {t("transfer.exportedAt", {
                time: formatTime(pending.exported_at),
              })}
            </p>
            <p class="text-xs text-muted-foreground">
              {t("transfer.versionInfo", {
                version: pending.version_display || pending.version || "—",
                channel: channelText(fileChannel),
              })}
            </p>
          </div>

          <div
            class="flex items-center justify-between rounded-lg border px-3 py-2.5 text-sm"
          >
            <span>
              {scope === "styles"
                ? t("transfer.itemsStyles")
                : t("transfer.itemsRules")}
            </span>
            <span class="font-medium">{itemCount}</span>
          </div>

          {#if versionMismatch}
            <div
              class="flex items-start gap-2 rounded-lg border border-warning/30 bg-warning/10 px-3 py-2.5 text-xs"
            >
              <TriangleAlert class="mt-0.5 size-4 shrink-0 text-warning" />
              <p>
                {t("transfer.versionMismatch", {
                  fileVersion:
                    pending.version_display || pending.version || "—",
                  fileChannel: channelText(fileChannel),
                  currentVersion: currentVersionDisplay || "—",
                  currentChannel: channelText(currentChannel),
                })}
              </p>
            </div>
          {/if}

          {#if itemCount === 0}
            <div
              class="rounded-lg border border-warning/30 bg-warning/10 px-3 py-2.5 text-xs"
            >
              {t("transfer.noItems")}
            </div>
          {/if}

          {#if dirty && scope !== "styles"}
            <div
              class="rounded-lg border border-warning/30 bg-warning/10 px-3 py-2.5 text-xs"
            >
              {t("transfer.unsavedWarning")}
            </div>
          {/if}

          <p class="text-xs text-muted-foreground">
            {scope === "styles"
              ? t("transfer.mappingHint")
              : t("transfer.ruleHint")}
          </p>

          {#if importError}
            <p class="text-xs text-destructive">
              {t("transfer.importFailed", { message: importError })}
            </p>
          {/if}
        </div>
      {/if}

      {#if stage === "confirm"}
        <DialogFooter>
          <Button
            variant="outline"
            size="sm"
            disabled={importing}
            onclick={() => (stage = "main")}
          >
            {t("transfer.back")}
          </Button>
          <Button
            size="sm"
            disabled={importing || itemCount === 0}
            onclick={() => void confirmImport()}
          >
            {#if importing}<LoaderCircle class="size-3.5 animate-spin" />{/if}
            {importing ? t("transfer.importing") : t("transfer.confirmButton")}
          </Button>
        </DialogFooter>
      {/if}
    </div>
    {#if dragging}
      <div
        class="pointer-events-none absolute inset-0 z-20 flex flex-col items-center justify-center gap-2 rounded-xl border-2 border-dashed border-primary bg-background/90"
      >
        <FileJson class="size-6 text-primary" />
        <p class="text-sm font-medium">{t("transfer.dropOverlay")}</p>
      </div>
    {/if}
  </DialogContent>
</Dialog>
