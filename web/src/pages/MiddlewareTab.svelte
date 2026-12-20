<script lang="ts">
  import { untrack } from "svelte";
  import ListChecks from "@lucide/svelte/icons/list-checks";
  import LoaderCircle from "@lucide/svelte/icons/loader-circle";
  import Palette from "@lucide/svelte/icons/palette";
  import Pencil from "@lucide/svelte/icons/pencil";
  import RefreshCw from "@lucide/svelte/icons/refresh-cw";
  import Search from "@lucide/svelte/icons/search";
  import Trash2 from "@lucide/svelte/icons/trash-2";
  import { api } from "$lib/api";
  import { t } from "$lib/i18n";
  import type {
    AppConfig,
    ImportedSettings,
    Mapping,
    Notify,
    StateResponse,
  } from "$lib/types";
  import { KINDS, PLATFORMS } from "$lib/types";
  import ImportExportDialog from "$lib/components/ImportExportDialog.svelte";
  import { Badge } from "$lib/components/ui/badge";
  import { Button } from "$lib/components/ui/button";
  import {
    Card,
    CardContent,
    CardDescription,
    CardHeader,
    CardTitle,
  } from "$lib/components/ui/card";
  import { Checkbox } from "$lib/components/ui/checkbox";
  import {
    Dialog,
    DialogContent,
    DialogDescription,
    DialogFooter,
    DialogHeader,
    DialogTitle,
  } from "$lib/components/ui/dialog";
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

  type Props = {
    config: AppConfig;
    liveState: StateResponse | null;
    dirty: boolean;
    notify: Notify;
    mappingsRevision: number;
    onImported: (outcome: ImportedSettings) => void;
  };

  let {
    config,
    liveState,
    dirty,
    notify,
    mappingsRevision,
    onImported,
  }: Props = $props();

  let mappings = $state<Mapping[]>([]);
  let total = $state(0);
  let loading = $state(false);
  let loadError = $state("");
  let query = $state("");
  let platform = $state("all");
  let kind = $state("all");
  let offset = $state(0);
  const limit = 20;

  let appliedQuery = $state("");
  let appliedPlatform = $state("");
  let appliedKind = $state("");
  let selectedIds = $state<string[]>([]);
  let allFilterSelected = $state(false);
  let selectAllBusy = $state(false);
  const selectedCount = $derived(selectedIds.length);

  let editOpen = $state(false);
  let editing = $state<Mapping | null>(null);
  let editName = $state("");
  let editColor = $state("#7DCBFF");
  let editTemplate = $state("");
  let editSaving = $state(false);

  const editNameError = $derived(
    editName.trim() === ""
      ? t("validation.name")
      : [...editName.trim()].length > 100
        ? t("validation.nameLong")
        : "",
  );
  const editTemplateError = $derived(
    editTemplate.trim() === ""
      ? t("validation.template")
      : [...editTemplate.trim()].length > 500
        ? t("validation.templateLong")
        : "",
  );
  const editColorError = $derived(
    /^#[0-9a-fA-F]{6}$/.test(editColor.trim())
      ? ""
      : t("validation.mappingColor"),
  );
  const editInvalid = $derived(
    editNameError !== "" || editTemplateError !== "" || editColorError !== "",
  );

  let deleteOpen = $state(false);
  let deleting = $state<Mapping | null>(null);
  let deleteBusy = $state(false);

  let batchNameOpen = $state(false);
  let batchName = $state("");
  let batchNameSaving = $state(false);
  let batchColorOpen = $state(false);
  let batchColor = $state("#7DCBFF");
  let batchColorSaving = $state(false);
  let batchDeleteOpen = $state(false);
  let batchDeleteBusy = $state(false);
  let clearingQueue = $state(false);

  const batchNameError = $derived(
    batchName.trim() === ""
      ? t("validation.name")
      : [...batchName.trim()].length > 100
        ? t("validation.nameLong")
        : "",
  );
  const batchColorError = $derived(
    /^#[0-9a-fA-F]{6}$/.test(batchColor.trim())
      ? ""
      : t("validation.mappingColor"),
  );

  const page = $derived(Math.floor(offset / limit) + 1);
  const debugIdentity = $derived(
    editing
      ? [
          `id: ${editing.id}`,
          `source_key: ${editing.source_key}`,
          `platform: ${editing.platform}`,
          `kind: ${editing.kind}`,
        ].join("\n")
      : "",
  );
  const shownFrom = $derived(total === 0 ? 0 : offset + 1);
  const shownTo = $derived(Math.min(offset + mappings.length, total));

  async function load(): Promise<void> {
    const filters = {
      q: query.trim(),
      platform: platform === "all" ? "" : platform,
      kind: kind === "all" ? "" : kind,
    };
    loading = true;
    loadError = "";
    try {
      const response = await api.mappings({
        platform: filters.platform,
        kind: filters.kind,
        q: filters.q,
        limit,
        offset,
      });
      mappings = response.items;
      total = response.total;
      appliedQuery = filters.q;
      appliedPlatform = filters.platform;
      appliedKind = filters.kind;
    } catch (error) {
      loadError = error instanceof Error ? error.message : String(error);
    } finally {
      loading = false;
    }
  }

  function applyFilters(): void {
    offset = 0;
    clearSelection();
    void load();
  }

  function clearSelection(): void {
    selectedIds = [];
    allFilterSelected = false;
  }

  function toggleSelection(id: string, checked: boolean): void {
    if (checked) {
      if (!selectedIds.includes(id)) selectedIds = [...selectedIds, id];
      return;
    }
    selectedIds = selectedIds.filter((selected) => selected !== id);
    allFilterSelected = false;
  }

  function removeFromSelection(id: string): void {
    selectedIds = selectedIds.filter((selected) => selected !== id);
    allFilterSelected = false;
  }

  async function fetchAllFiltered(): Promise<Mapping[]> {
    const pageSize = 200;
    const items: Mapping[] = [];
    for (;;) {
      const response = await api.mappings({
        platform: appliedPlatform,
        kind: appliedKind,
        q: appliedQuery,
        limit: pageSize,
        offset: items.length,
      });
      items.push(...response.items);
      if (response.items.length === 0 || items.length >= response.total)
        return items;
    }
  }

  async function toggleSelectAll(): Promise<void> {
    if (allFilterSelected) {
      clearSelection();
      return;
    }
    selectAllBusy = true;
    try {
      const items = await fetchAllFiltered();
      selectedIds = items.map((item) => item.id);
      allFilterSelected = items.length > 0;
    } catch (error) {
      const message = error instanceof Error ? error.message : String(error);
      notify("error", `${t("middleware.batchSelectFailed")}：${message}`);
    } finally {
      selectAllBusy = false;
    }
  }

  function openBatchName(): void {
    batchName = "";
    batchNameOpen = true;
  }

  function openBatchColor(): void {
    batchColor =
      mappings.find((mapping) => selectedIds.includes(mapping.id))?.color ??
      "#7DCBFF";
    batchColorOpen = true;
  }

  async function saveBatchName(): Promise<void> {
    if (batchNameError !== "") {
      notify("error", batchNameError);
      return;
    }
    const ids = [...selectedIds];
    if (ids.length === 0) return;
    batchNameSaving = true;
    try {
      const result = await api.updateMappings(ids, { name: batchName.trim() });
      batchNameOpen = false;
      clearSelection();
      notify(
        "success",
        t("middleware.batchRenamed", { count: result.updated }),
        { undo: result.undo },
      );
      await load();
    } catch (error) {
      const message = error instanceof Error ? error.message : String(error);
      notify(
        "error",
        `${t("middleware.batchUpdateFailed", { count: ids.length })}：${message}`,
      );
    } finally {
      batchNameSaving = false;
    }
  }

  async function saveBatchColor(): Promise<void> {
    if (batchColorError !== "") {
      notify("error", batchColorError);
      return;
    }
    const ids = [...selectedIds];
    if (ids.length === 0) return;
    batchColorSaving = true;
    try {
      const result = await api.updateMappings(ids, {
        color: batchColor.trim(),
      });
      batchColorOpen = false;
      clearSelection();
      notify(
        "success",
        t("middleware.batchRecolored", { count: result.updated }),
        { undo: result.undo },
      );
      await load();
    } catch (error) {
      const message = error instanceof Error ? error.message : String(error);
      notify(
        "error",
        `${t("middleware.batchUpdateFailed", { count: ids.length })}：${message}`,
      );
    } finally {
      batchColorSaving = false;
    }
  }

  async function confirmBatchDelete(): Promise<void> {
    const ids = [...selectedIds];
    if (ids.length === 0) return;
    batchDeleteBusy = true;
    try {
      const result = await api.deleteMappings(ids);
      batchDeleteOpen = false;
      clearSelection();
      notify(
        "success",
        t("middleware.batchDeleted", { count: result.deleted }),
        { undo: result.undo },
      );
      await load();
    } catch (error) {
      batchDeleteOpen = false;
      const message = error instanceof Error ? error.message : String(error);
      notify(
        "error",
        `${t("middleware.batchDeleteFailed", { count: ids.length })}：${message}`,
      );
    } finally {
      batchDeleteBusy = false;
    }
  }

  async function handleImported(outcome: ImportedSettings): Promise<void> {
    clearSelection();
    await load();
    onImported(outcome);
  }

  function openEdit(mapping: Mapping): void {
    editing = mapping;
    editName = mapping.name;
    editColor = mapping.color;
    editTemplate = mapping.text_template;
    editOpen = true;
  }

  async function saveEdit(): Promise<void> {
    if (!editing) return;
    if (editInvalid) {
      notify("error", editNameError || editTemplateError || editColorError);
      return;
    }
    editSaving = true;
    try {
      const result = await api.updateMapping({
        ...editing,
        name: editName.trim(),
        color: editColor,
        text_template: editTemplate,
      });
      editOpen = false;
      notify("success", t("middleware.mappingUpdated"), { undo: result.undo });
      await load();
    } catch (error) {
      const message = error instanceof Error ? error.message : String(error);
      notify("error", `${t("middleware.mappingSaveFailed")}：${message}`);
    } finally {
      editSaving = false;
    }
  }

  function askDelete(mapping: Mapping): void {
    deleting = mapping;
    deleteOpen = true;
  }

  function deleteEditing(): void {
    const mapping = editing;
    if (!mapping) return;
    askDelete(mapping);
    editOpen = false;
  }

  async function confirmDelete(): Promise<void> {
    if (!deleting) return;
    deleteBusy = true;
    try {
      const result = await api.deleteMapping(deleting.id);
      removeFromSelection(deleting.id);
      deleteOpen = false;
      notify("success", t("middleware.mappingDeleted"), { undo: result.undo });
      await load();
    } catch (error) {
      const message = error instanceof Error ? error.message : String(error);
      notify("error", `${t("middleware.mappingDeleteFailed")}：${message}`);
    } finally {
      deleteBusy = false;
    }
  }

  function goto(pageNumber: number): void {
    offset = Math.max(0, (pageNumber - 1) * limit);
    void load();
  }

  // Clearing drops the middleware queue and every consumer's pending queue;
  // the web consumer resets its history, present list and room stats directly.
  async function clearQueue(): Promise<void> {
    if (clearingQueue) return;
    clearingQueue = true;
    try {
      await api.clearQueue();
      notify("success", t("middleware.queueCleared"));
    } catch (error) {
      const message = error instanceof Error ? error.message : String(error);
      notify("error", `${t("middleware.queueClearFailed")}：${message}`);
    } finally {
      clearingQueue = false;
    }
  }

  let loadedRevision = -1;
  $effect(() => {
    const revision = mappingsRevision;
    if (revision === loadedRevision) return;
    loadedRevision = revision;
    untrack(() => void load());
  });
</script>

{#snippet mappingInfo(mapping: Mapping, full: boolean)}
  <span
    class="size-2.5 shrink-0 rounded-full"
    style={`background-color: ${mapping.color}`}
  ></span>
  <div class="min-w-0 flex-1">
    <div class="flex flex-wrap items-center gap-2">
      <span class="truncate text-sm font-medium">{mapping.name}</span>
      {#if mapping.builtin}
        <Badge variant="outline">{t("middleware.mappingBuiltin")}</Badge>
      {:else if mapping.auto_generated}
        <Badge variant="outline">{t("middleware.mappingAuto")}</Badge>
      {/if}
    </div>
    <div
      class="mt-0.5 flex flex-wrap items-center gap-1.5 text-xs text-muted-foreground"
    >
      <span>{t(`platform.${mapping.platform}`)}</span>
      <span>·</span>
      <span>{t(`kind.${mapping.kind}`)}</span>
      <span>·</span>
      <span class={full ? "break-all" : "truncate"}>
        {mapping.text_template}
      </span>
    </div>
  </div>
{/snippet}

<div class="space-y-5">
  <Card>
    <CardHeader class="gap-3">
      <div class="flex flex-wrap items-start justify-between gap-3">
        <div>
          <CardTitle>{t("middleware.mappingTitle")}</CardTitle>
          <CardDescription class="mt-1">
            {t("middleware.mappingDescription")}
          </CardDescription>
        </div>
      </div>
      <div class="flex flex-wrap items-center gap-2 pt-1">
        <div class="relative min-w-48 flex-1">
          <Search
            class="pointer-events-none absolute top-1/2 left-2.5 size-4 -translate-y-1/2 text-muted-foreground"
          />
          <Input
            class="pl-8"
            bind:value={query}
            placeholder={t("middleware.mappingSearch")}
            onkeydown={(event: KeyboardEvent) => {
              if (event.key === "Enter") applyFilters();
            }}
          />
        </div>
        <Select
          type="single"
          bind:value={platform}
          onValueChange={applyFilters}
        >
          <SelectTrigger class="w-[130px]">
            <SelectValue
              placeholder={t("middleware.mappingFilterAllPlatforms")}
            >
              {platform === "all"
                ? t("middleware.mappingFilterAllPlatforms")
                : t(`platform.${platform}`)}
            </SelectValue>
          </SelectTrigger>
          <SelectContent>
            <SelectItem
              value="all"
              label={t("middleware.mappingFilterAllPlatforms")}
            >
              {t("middleware.mappingFilterAllPlatforms")}
            </SelectItem>
            {#each PLATFORMS as item}
              <SelectItem value={item} label={t(`platform.${item}`)}>
                {t(`platform.${item}`)}
              </SelectItem>
            {/each}
          </SelectContent>
        </Select>
        <Select type="single" bind:value={kind} onValueChange={applyFilters}>
          <SelectTrigger class="w-[130px]">
            <SelectValue placeholder={t("middleware.mappingFilterAllKinds")}>
              {kind === "all"
                ? t("middleware.mappingFilterAllKinds")
                : t(`kind.${kind}`)}
            </SelectValue>
          </SelectTrigger>
          <SelectContent>
            <SelectItem
              value="all"
              label={t("middleware.mappingFilterAllKinds")}
            >
              {t("middleware.mappingFilterAllKinds")}
            </SelectItem>
            {#each KINDS as item}
              <SelectItem value={item} label={t(`kind.${item}`)}>
                {t(`kind.${item}`)}
              </SelectItem>
            {/each}
          </SelectContent>
        </Select>
        <Button variant="outline" size="sm" onclick={applyFilters}>
          {t("middleware.mappingSearchButton")}
        </Button>
        <Button
          variant="ghost"
          size="icon"
          onclick={() => void load()}
          aria-label={t("middleware.mappingRefresh")}
        >
          {#if loading}<LoaderCircle
              class="size-4 animate-spin"
            />{:else}<RefreshCw class="size-4" />{/if}
        </Button>
      </div>
      <div class="flex flex-wrap items-center gap-2">
        <Button
          variant="outline"
          size="sm"
          class="gap-1.5"
          disabled={selectAllBusy || (total === 0 && !allFilterSelected)}
          title={allFilterSelected
            ? t("middleware.batchClearSelection")
            : t("middleware.batchSelectAllHint")}
          onclick={() => void toggleSelectAll()}
        >
          {#if selectAllBusy}
            <LoaderCircle class="size-3.5 animate-spin" />
          {:else}
            <ListChecks class="size-3.5" />
          {/if}
          {allFilterSelected
            ? t("middleware.batchClearSelection")
            : t("middleware.batchSelectAll")}
        </Button>
        {#if selectedCount > 0}
          <span class="text-xs text-muted-foreground">
            {t("middleware.batchSelected", { count: selectedCount })}
          </span>
          <div class="flex flex-wrap items-center gap-1.5">
            <Button variant="outline" size="sm" onclick={openBatchName}>
              <Pencil class="size-3.5" />
              {t("middleware.batchRename")}
            </Button>
            <Button variant="outline" size="sm" onclick={openBatchColor}>
              <Palette class="size-3.5" />
              {t("middleware.batchColor")}
            </Button>
            <Button
              variant="ghost"
              size="sm"
              class="text-muted-foreground hover:text-destructive"
              onclick={() => (batchDeleteOpen = true)}
            >
              <Trash2 class="size-3.5" />
              {t("middleware.batchDelete")}
            </Button>
          </div>
        {/if}
        <div class="ml-auto">
          <ImportExportDialog
            scope="styles"
            {config}
            {liveState}
            {dirty}
            {notify}
            onImported={handleImported}
          />
        </div>
      </div>
    </CardHeader>
    <CardContent class="space-y-2">
      {#if loading && mappings.length === 0}
        <div
          class="flex items-center justify-center gap-2 py-14 text-sm text-muted-foreground"
        >
          <LoaderCircle class="size-4 animate-spin" />
          {t("middleware.loadingMappings")}
        </div>
      {:else if loadError}
        <div class="rounded-lg border px-4 py-3 text-sm text-destructive">
          {t("middleware.mappingLoadFailed")}：{loadError}
        </div>
      {:else if mappings.length === 0}
        <div
          class="rounded-lg border border-dashed px-6 py-14 text-center text-sm text-muted-foreground"
        >
          {query || platform !== "all" || kind !== "all"
            ? t("middleware.mappingEmptyFiltered")
            : t("middleware.mappingEmpty")}
        </div>
      {:else}
        <div class="divide-y rounded-lg border">
          {#each mappings as mapping (mapping.id)}
            <div class="flex flex-wrap items-center gap-3 px-3 py-2.5">
              <Checkbox
                checked={selectedIds.includes(mapping.id)}
                onCheckedChange={(checked) =>
                  toggleSelection(mapping.id, checked === true)}
                aria-label={t("middleware.mappingSelect", {
                  name: mapping.name,
                })}
              />
              {@render mappingInfo(mapping, false)}
              <div class="flex items-center gap-1">
                <Button
                  variant="ghost"
                  size="icon-sm"
                  onclick={() => openEdit(mapping)}
                  aria-label={t("common.edit")}
                >
                  <Pencil class="size-3.5" />
                </Button>
                <Button
                  variant="ghost"
                  size="icon-sm"
                  class="text-muted-foreground hover:text-destructive"
                  onclick={() => askDelete(mapping)}
                  aria-label={t("common.delete")}
                >
                  <Trash2 class="size-3.5" />
                </Button>
              </div>
            </div>
          {/each}
        </div>
        <div class="flex flex-wrap items-center justify-between gap-2 pt-2">
          <span class="text-xs text-muted-foreground">
            {t("middleware.mappingShowing", {
              from: shownFrom,
              to: shownTo,
              total,
            })}
          </span>
          <div class="flex items-center gap-2">
            <Button
              variant="outline"
              size="sm"
              disabled={offset === 0 || loading}
              onclick={() => goto(page - 1)}
            >
              {t("middleware.mappingPrev")}
            </Button>
            <span class="text-xs text-muted-foreground">
              {t("middleware.mappingPage", { page })}
            </span>
            <Button
              variant="outline"
              size="sm"
              disabled={offset + limit >= total || loading}
              onclick={() => goto(page + 1)}
            >
              {t("middleware.mappingNext")}
            </Button>
          </div>
        </div>
      {/if}
      <p class="pt-1 text-xs text-muted-foreground">
        {t("middleware.emptyHistoryNote")}
        {t("middleware.mappingNote")}
      </p>
    </CardContent>
  </Card>

  <Card>
    <CardHeader>
      <CardTitle>{t("middleware.settingsTitle")}</CardTitle>
      <CardDescription>{t("middleware.settingsDescription")}</CardDescription>
    </CardHeader>
    <CardContent class="space-y-4">
      <div class="grid gap-4 sm:grid-cols-2">
        <div class="space-y-2">
          <Label for="reorder-window">{t("middleware.reorderWindow")}</Label>
          <Input
            id="reorder-window"
            type="number"
            min="0"
            max="5000"
            step="1"
            bind:value={config.middleware.reorder_window_ms}
            onblur={() => {
              const value = config.middleware.reorder_window_ms;
              if (Number.isFinite(value))
                config.middleware.reorder_window_ms = Math.trunc(value);
            }}
          />
          <p class="text-xs text-muted-foreground">
            {t("middleware.reorderWindowHint")}
          </p>
        </div>
        <div class="space-y-2">
          <Label for="history-size">{t("middleware.history")}</Label>
          <Input
            id="history-size"
            type="number"
            min="1"
            max="50000"
            step="1"
            bind:value={config.middleware.history_size}
            onblur={() => {
              const value = config.middleware.history_size;
              if (Number.isFinite(value))
                config.middleware.history_size = Math.trunc(value);
            }}
          />
          <p class="text-xs text-muted-foreground">
            {t("middleware.historyHint")}
          </p>
        </div>
      </div>
      <Separator />
      <div class="flex flex-wrap items-center justify-between gap-3">
        <div class="min-w-0">
          <p class="text-sm font-medium">{t("middleware.queueTitle")}</p>
          <p class="mt-0.5 text-xs text-muted-foreground">
            {t("middleware.queueHint")}
          </p>
        </div>
        <Button
          variant="outline"
          size="sm"
          class="text-muted-foreground hover:text-destructive"
          disabled={clearingQueue}
          onclick={() => void clearQueue()}
        >
          {#if clearingQueue}
            <LoaderCircle class="size-3.5 animate-spin" />
          {:else}
            <Trash2 class="size-3.5" />
          {/if}
          {t("middleware.queueClear")}
        </Button>
      </div>
    </CardContent>
  </Card>
</div>

<Dialog bind:open={editOpen}>
  <DialogContent>
    <DialogHeader>
      <DialogTitle>{t("middleware.mappingEditTitle")}</DialogTitle>
      <DialogDescription>{t("middleware.mappingEditorHint")}</DialogDescription>
    </DialogHeader>
    <div class="space-y-4">
      <div class="space-y-2">
        <Label for="mapping-name">{t("middleware.mappingName")}</Label>
        <Input
          id="mapping-name"
          bind:value={editName}
          placeholder={t("middleware.mappingNamePlaceholder")}
          aria-invalid={editNameError !== ""}
        />
        {#if editNameError}
          <p class="text-xs text-destructive">{editNameError}</p>
        {/if}
      </div>
      <div class="grid gap-3 sm:grid-cols-[96px_1fr]">
        <div class="space-y-2">
          <Label for="mapping-color">{t("middleware.mappingColor")}</Label>
          <input
            id="mapping-color"
            type="color"
            bind:value={editColor}
            class="h-9 w-full cursor-pointer rounded-md border bg-transparent p-1"
            class:border-destructive={editColorError !== ""}
          />
        </div>
        <div class="space-y-2">
          <Label for="mapping-hex">{t("middleware.mappingColorHex")}</Label>
          <Input
            id="mapping-hex"
            bind:value={editColor}
            class="font-mono uppercase"
            aria-invalid={editColorError !== ""}
          />
          {#if editColorError}
            <p class="text-xs text-destructive">{editColorError}</p>
          {/if}
        </div>
      </div>
      <p class="text-xs text-muted-foreground">
        {t("middleware.mappingColorHint")}
      </p>
      <div class="space-y-2">
        <Label for="mapping-template">{t("middleware.mappingTemplate")}</Label>
        <Input
          id="mapping-template"
          bind:value={editTemplate}
          placeholder={t("middleware.mappingTemplatePlaceholder")}
          aria-invalid={editTemplateError !== ""}
        />
        {#if editTemplateError}
          <p class="text-xs text-destructive">{editTemplateError}</p>
        {:else}
          <p class="text-xs text-muted-foreground">
            {t("middleware.mappingTemplateHint")}
          </p>
        {/if}
      </div>
      {#if editing}
        <div class="space-y-1.5 border-t pt-4">
          <div class="flex flex-wrap items-center justify-between gap-1">
            <p class="text-xs font-medium">
              {t("middleware.mappingDebugTitle")}
            </p>
            <p class="text-[11px] text-muted-foreground">
              {t("middleware.mappingDebugHint")}
            </p>
          </div>
          <pre
            class="select-all overflow-x-auto rounded-lg border bg-muted/50 px-3 py-2.5 font-mono text-[11px] leading-relaxed text-muted-foreground"><code
              >{debugIdentity}</code
            ></pre>
        </div>
      {/if}
    </div>
    <DialogFooter>
      {#if editing}
        <Button
          variant="ghost"
          size="sm"
          class="mr-auto text-muted-foreground hover:text-destructive"
          onclick={deleteEditing}
        >
          {t("common.delete")}
        </Button>
      {/if}
      <Button variant="outline" size="sm" onclick={() => (editOpen = false)}>
        {t("common.cancel")}
      </Button>
      <Button
        size="sm"
        disabled={editSaving || editInvalid}
        onclick={() => void saveEdit()}
      >
        {#if editSaving}<LoaderCircle class="size-3.5 animate-spin" />{/if}
        {t("common.save")}
      </Button>
    </DialogFooter>
  </DialogContent>
</Dialog>

<Dialog bind:open={deleteOpen}>
  <DialogContent>
    <DialogHeader>
      <DialogTitle>{t("middleware.mappingDeleteTitle")}</DialogTitle>
      <DialogDescription>
        {t("middleware.mappingDeleteDescription")}
      </DialogDescription>
    </DialogHeader>
    <div class="rounded-lg border bg-muted/40 px-3 py-2.5">
      {#if deleting}
        <div class="flex flex-wrap items-center gap-3">
          {@render mappingInfo(deleting, true)}
        </div>
      {/if}
    </div>
    <DialogFooter>
      <Button variant="outline" size="sm" onclick={() => (deleteOpen = false)}>
        {t("common.cancel")}
      </Button>
      <Button
        variant="destructive"
        size="sm"
        disabled={deleteBusy}
        onclick={() => void confirmDelete()}
      >
        {#if deleteBusy}<LoaderCircle class="size-3.5 animate-spin" />{/if}
        {t("middleware.mappingDeleteConfirm")}
      </Button>
    </DialogFooter>
  </DialogContent>
</Dialog>

<Dialog bind:open={batchNameOpen}>
  <DialogContent>
    <DialogHeader>
      <DialogTitle>{t("middleware.batchRenameTitle")}</DialogTitle>
      <DialogDescription>
        {t("middleware.batchRenameDescription", { count: selectedCount })}
      </DialogDescription>
    </DialogHeader>
    <div class="space-y-2">
      <Label for="batch-mapping-name">{t("middleware.mappingName")}</Label>
      <Input
        id="batch-mapping-name"
        bind:value={batchName}
        placeholder={t("middleware.mappingNamePlaceholder")}
        aria-invalid={batchNameError !== ""}
      />
      {#if batchNameError}
        <p class="text-xs text-destructive">{batchNameError}</p>
      {/if}
      <p class="text-xs text-muted-foreground">
        {t("middleware.batchRenameHint")}
      </p>
    </div>
    <DialogFooter>
      <Button
        variant="outline"
        size="sm"
        onclick={() => (batchNameOpen = false)}
      >
        {t("common.cancel")}
      </Button>
      <Button
        size="sm"
        disabled={batchNameSaving ||
          batchNameError !== "" ||
          selectedCount === 0}
        onclick={() => void saveBatchName()}
      >
        {#if batchNameSaving}<LoaderCircle class="size-3.5 animate-spin" />{/if}
        {t("common.save")}
      </Button>
    </DialogFooter>
  </DialogContent>
</Dialog>

<Dialog bind:open={batchColorOpen}>
  <DialogContent>
    <DialogHeader>
      <DialogTitle>{t("middleware.batchColorTitle")}</DialogTitle>
      <DialogDescription>
        {t("middleware.batchColorDescription", { count: selectedCount })}
      </DialogDescription>
    </DialogHeader>
    <div class="space-y-4">
      <div class="grid gap-3 sm:grid-cols-[96px_1fr]">
        <div class="space-y-2">
          <Label for="batch-mapping-color">
            {t("middleware.mappingColor")}
          </Label>
          <input
            id="batch-mapping-color"
            type="color"
            bind:value={batchColor}
            class="h-9 w-full cursor-pointer rounded-md border bg-transparent p-1"
            class:border-destructive={batchColorError !== ""}
          />
        </div>
        <div class="space-y-2">
          <Label for="batch-mapping-hex">
            {t("middleware.mappingColorHex")}
          </Label>
          <Input
            id="batch-mapping-hex"
            bind:value={batchColor}
            class="font-mono uppercase"
            aria-invalid={batchColorError !== ""}
          />
        </div>
      </div>
      {#if batchColorError}
        <p class="text-xs text-destructive">{batchColorError}</p>
      {:else}
        <p class="text-xs text-muted-foreground">
          {t("middleware.mappingColorHint")}
        </p>
      {/if}
      <p class="text-xs text-muted-foreground">
        {t("middleware.batchColorHint")}
      </p>
    </div>
    <DialogFooter>
      <Button
        variant="outline"
        size="sm"
        onclick={() => (batchColorOpen = false)}
      >
        {t("common.cancel")}
      </Button>
      <Button
        size="sm"
        disabled={batchColorSaving ||
          batchColorError !== "" ||
          selectedCount === 0}
        onclick={() => void saveBatchColor()}
      >
        {#if batchColorSaving}<LoaderCircle
            class="size-3.5 animate-spin"
          />{/if}
        {t("common.save")}
      </Button>
    </DialogFooter>
  </DialogContent>
</Dialog>

<Dialog bind:open={batchDeleteOpen}>
  <DialogContent>
    <DialogHeader>
      <DialogTitle>{t("middleware.batchDeleteTitle")}</DialogTitle>
      <DialogDescription>
        {t("middleware.batchDeleteDescription", { count: selectedCount })}
      </DialogDescription>
    </DialogHeader>
    <DialogFooter>
      <Button
        variant="outline"
        size="sm"
        onclick={() => (batchDeleteOpen = false)}
      >
        {t("common.cancel")}
      </Button>
      <Button
        variant="destructive"
        size="sm"
        disabled={batchDeleteBusy || selectedCount === 0}
        onclick={() => void confirmBatchDelete()}
      >
        {#if batchDeleteBusy}<LoaderCircle class="size-3.5 animate-spin" />{/if}
        {t("middleware.mappingDeleteConfirm")}
      </Button>
    </DialogFooter>
  </DialogContent>
</Dialog>
