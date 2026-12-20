<script lang="ts">
  import { onDestroy } from "svelte";
  import { flip } from "svelte/animate";
  import { fade } from "svelte/transition";
  import Check from "@lucide/svelte/icons/check";
  import Copy from "@lucide/svelte/icons/copy";
  import ExternalLink from "@lucide/svelte/icons/external-link";
  import GripVertical from "@lucide/svelte/icons/grip-vertical";
  import Pencil from "@lucide/svelte/icons/pencil";
  import Plus from "@lucide/svelte/icons/plus";
  import Trash2 from "@lucide/svelte/icons/trash-2";
  import { t } from "$lib/i18n";
  import { projectURL } from "$lib/project";
  import type { MatchRuleForm } from "$lib/match-rule";
  import {
    contentRegexApplies,
    defaultRuleKind,
    fitRuleName,
  } from "$lib/match-rule";
  import type {
    AppConfig,
    ImportedSettings,
    Kind,
    Mapping,
    Notify,
    Platform,
    StateResponse,
    WebHighlightRule,
  } from "$lib/types";
  import { KINDS, PLATFORMS } from "$lib/types";
  import {
    amountLabel,
    mappingByID,
    nextID,
    ruleFilter,
  } from "$lib/rule-summary";
  import { takeRuleForUndo } from "$lib/rule-undo";
  import { cn, moveItemToIndex, moveItemToPosition } from "$lib/utils";
  import HighlightRuleEditor from "$lib/components/HighlightRuleEditor.svelte";
  import ImportExportDialog from "$lib/components/ImportExportDialog.svelte";
  import RuleDeleteDialog from "$lib/components/RuleDeleteDialog.svelte";
  import ThemeSelect from "$lib/components/ThemeSelect.svelte";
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
  import { Switch } from "$lib/components/ui/switch";
  import { Textarea } from "$lib/components/ui/textarea";

  type Props = {
    config: AppConfig;
    liveState: StateResponse | null;
    notify: Notify;
    dirty: boolean;
    mappings: Mapping[];
    onImported: (outcome: ImportedSettings) => void;
    onDialogOpen: () => void;
  };

  let {
    config,
    liveState,
    notify,
    dirty,
    mappings,
    onImported,
    onDialogOpen,
  }: Props = $props();

  let linkCopied = $state(false);
  let linkHideHighlight = $state(false);
  let linkHidePresent = $state(false);
  let linkShowInfo = $state(false);
  let linkCopyTimer: number | undefined;
  let highlightOpen = $state(false);
  let editingHighlight = $state(false);
  let highlightDraft = $state<WebHighlightRule>(blankHighlightRule());
  let highlightDeleteOpen = $state(false);
  let highlightDeleteTarget = $state<WebHighlightRule | null>(null);
  let draggingRuleId = $state("");
  let dragTargetIndex = $state(-1);
  let orderEditKey = $state("");
  let orderDraft = $state("");
  let highlightRulesEl = $state<HTMLDivElement | undefined>(undefined);
  let dragGhost: HTMLImageElement | undefined;

  const highlightRules = $derived(config.consumers.web.highlight.rules);
  const cssOverrideActive = $derived(
    (config.consumers.web.css_override ?? "").trim().length > 0,
  );
  const maxMessagesError = $derived(
    config.consumers.web.max_messages > config.middleware.history_size
      ? t("consumers.web.maxMessagesTooHigh", {
          limit: config.middleware.history_size,
        })
      : "",
  );
  const overlayURL = $derived.by(() => {
    const url = new URL("/overlay", window.location.origin);
    if (linkHideHighlight) url.searchParams.set("hide_highlight", "1");
    if (linkHidePresent) url.searchParams.set("hide_present", "1");
    if (linkShowInfo) url.searchParams.set("show_info", "1");
    return url.toString();
  });

  function nextHighlightID(): string {
    return nextID("highlight");
  }

  function blankHighlightRule(): WebHighlightRule {
    return {
      id: nextHighlightID(),
      name: t("consumers.web.highlightTitle"),
      enabled: true,
      platforms: [...PLATFORMS],
      kind: "gift",
      mapping_id: "",
      mapping_name: "",
      content_regex: "",
      min_amount: 0,
      max_amount: 0,
    };
  }

  function openNewHighlight(): void {
    highlightDraft = blankHighlightRule();
    editingHighlight = false;
    highlightOpen = true;
    onDialogOpen();
  }

  function openEditHighlight(rule: WebHighlightRule): void {
    highlightDraft = {
      ...rule,
      platforms:
        rule.platforms.length > 0 ? [...rule.platforms] : [...PLATFORMS],
      kind: defaultRuleKind(rule.kind),
      content_regex: rule.content_regex ?? "",
    };
    editingHighlight = true;
    highlightOpen = true;
    onDialogOpen();
  }

  function saveHighlight(): void {
    const fallbackName = highlightDraft.kind
      ? t(`kind.${highlightDraft.kind}`)
      : t("consumers.web.highlightTitle");
    const normalized: WebHighlightRule = {
      ...highlightDraft,
      name: highlightDraft.name.trim() || fallbackName,
      platforms: [...highlightDraft.platforms],
      content_regex: contentRegexApplies(highlightDraft.kind)
        ? highlightDraft.content_regex
        : "",
    };
    const existing = config.consumers.web.highlight.rules.some(
      (rule) => rule.id === normalized.id,
    );
    if (existing) {
      config.consumers.web.highlight.rules =
        config.consumers.web.highlight.rules.map((rule) =>
          rule.id === normalized.id ? normalized : rule,
        );
      notify("info", t("consumers.web.highlightUpdated"));
    } else {
      config.consumers.web.highlight.rules = [
        ...config.consumers.web.highlight.rules,
        normalized,
      ];
      notify("info", t("consumers.web.highlightAdded"));
    }
    highlightOpen = false;
  }

  function copyHighlightRule(rule: WebHighlightRule): void {
    const copy: WebHighlightRule = {
      ...rule,
      id: nextHighlightID(),
      name: fitRuleName(
        t("consumers.web.highlightRuleCopyName", {
          name: highlightRuleName(rule),
        }),
      ),
      platforms: [...rule.platforms],
      kind: defaultRuleKind(rule.kind),
      content_regex: rule.content_regex ?? "",
    };
    config.consumers.web.highlight.rules = [
      ...config.consumers.web.highlight.rules,
      copy,
    ];
    highlightDraft = copy;
    editingHighlight = true;
    highlightOpen = true;
    notify("info", t("consumers.web.highlightRuleCopied"));
    onDialogOpen();
  }

  function askDeleteHighlight(rule: WebHighlightRule): void {
    highlightDeleteTarget = { ...rule };
    highlightDeleteOpen = true;
    highlightOpen = false;
  }

  function confirmDeleteHighlight(): void {
    if (!highlightDeleteTarget) return;
    const id = highlightDeleteTarget.id;
    highlightDeleteOpen = false;
    highlightDeleteTarget = null;
    const action = takeRuleForUndo(config, "highlight", id);
    if (action)
      notify("info", t("consumers.web.highlightDeleted"), {
        localUndo: action,
      });
  }

  function highlightRuleName(rule: WebHighlightRule): string {
    return (
      rule.name.trim() ||
      (rule.kind ? t(`kind.${rule.kind}`) : t("consumers.web.highlightTitle"))
    );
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
    config.consumers.web.highlight.rules = moveItemToPosition(
      config.consumers.web.highlight.rules,
      id,
      target,
    );
  }

  function updateDragTarget(clientX: number, clientY: number): void {
    const list = highlightRulesEl;
    const count = highlightRules.length;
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
      highlightRulesEl &&
      event.target instanceof Node &&
      highlightRulesEl.contains(event.target)
    )
      return;
    event.preventDefault();
    if (event.dataTransfer) event.dataTransfer.dropEffect = "move";
    updateDragTarget(event.clientX, event.clientY);
  }

  function dropHighlightRule(): void {
    if (!draggingRuleId || dragTargetIndex < 0) return;
    config.consumers.web.highlight.rules = moveItemToIndex(
      config.consumers.web.highlight.rules,
      draggingRuleId,
      dragTargetIndex,
    );
    endRuleDrag();
  }

  function onWindowDrop(event: DragEvent): void {
    if (!draggingRuleId) return;
    if (
      highlightRulesEl &&
      event.target instanceof Node &&
      highlightRulesEl.contains(event.target)
    )
      return;
    event.preventDefault();
    updateDragTarget(event.clientX, event.clientY);
    dropHighlightRule();
  }

  function toggleFilter(
    platform: Platform,
    kind: Kind,
    checked: boolean,
  ): void {
    const current = config.consumers.web.filters[platform];
    config.consumers.web.filters[platform] = { ...current, [kind]: checked };
  }

  async function copyOverlayLink(): Promise<void> {
    try {
      await navigator.clipboard.writeText(overlayURL);
      linkCopied = true;
      notify("success", t("consumers.web.linkCopySuccess"));
      window.clearTimeout(linkCopyTimer);
      linkCopyTimer = window.setTimeout(() => (linkCopied = false), 2000);
    } catch {
      notify("error", t("consumers.web.linkCopyFailed"));
    }
  }

  onDestroy(() => {
    window.clearTimeout(linkCopyTimer);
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

{#snippet highlightRuleInfo(rule: WebHighlightRule)}
  <div class="flex flex-wrap items-center gap-2">
    <span class="text-sm font-medium">{highlightRuleName(rule)}</span>
    <Badge
      variant={rule.enabled ? "secondary" : "outline"}
      class={rule.enabled ? "border-success/30 bg-success/10 text-success" : ""}
    >
      {rule.enabled
        ? t("common.enabled")
        : t("consumers.web.highlightRuleDisabled")}
    </Badge>
  </div>
  <div
    class="mt-1.5 flex flex-wrap items-center gap-x-2 gap-y-1 text-xs text-muted-foreground"
  >
    {@render matchRuleSummary(rule, 0)}
  </div>
{/snippet}

<Card>
  <CardHeader>
    <div class="space-y-1">
      <div class="flex items-center gap-4">
        <CardTitle>{t("consumers.web.title")}</CardTitle>
        <Switch
          bind:checked={config.consumers.web.enabled}
          aria-label={t("consumers.web.enabled")}
        />
      </div>
      <CardDescription>{t("consumers.web.description")}</CardDescription>
    </div>
  </CardHeader>
  <CardContent class="space-y-5">
    <div class="space-y-4 rounded-lg border p-4">
      <div class="grid gap-3 sm:grid-cols-[1fr_320px] sm:items-center">
        <div>
          <p class="text-sm font-medium">{t("consumers.web.themeTitle")}</p>
          <p class="mt-0.5 text-xs text-muted-foreground">
            {t("consumers.web.themeHint")}
          </p>
        </div>
        <ThemeSelect
          bind:value={config.consumers.web.theme}
          label={t("consumers.web.themeTitle")}
        />
      </div>

      <div class="grid gap-x-8 gap-y-4 sm:grid-cols-2">
        <div class="space-y-3">
          <div class="space-y-2">
            <Label for="web-max">{t("consumers.web.maxMessages")}</Label>
            <Input
              id="web-max"
              type="number"
              min="1"
              max="1000"
              step="1"
              aria-invalid={maxMessagesError !== ""}
              bind:value={config.consumers.web.max_messages}
              onblur={() => {
                const value = config.consumers.web.max_messages;
                if (Number.isFinite(value))
                  config.consumers.web.max_messages = Math.trunc(value);
              }}
            />
            {#if maxMessagesError}
              <p class="text-xs text-destructive">{maxMessagesError}</p>
            {:else}
              <p class="text-xs text-muted-foreground">
                {t("consumers.web.maxMessagesHint")}
              </p>
            {/if}
          </div>
          <div class="space-y-2">
            <Label for="web-font">{t("consumers.web.fontSize")}</Label>
            <Input
              id="web-font"
              type="number"
              min="1"
              max="64"
              step="1"
              bind:value={config.consumers.web.font_size}
              onblur={() => {
                const value = config.consumers.web.font_size;
                if (Number.isFinite(value))
                  config.consumers.web.font_size = Math.trunc(value);
              }}
            />
            <p class="text-xs text-muted-foreground">
              {t("consumers.web.fontSizeHint")}
            </p>
          </div>
          <div class="flex items-center gap-4">
            <span class="text-sm">{t("consumers.web.animation")}</span>
            <Switch
              bind:checked={config.consumers.web.animation}
              aria-label={t("consumers.web.animation")}
            />
          </div>
          <div class="flex items-center gap-4">
            <span class="text-sm">{t("consumers.web.compact")}</span>
            <Switch
              bind:checked={config.consumers.web.compact}
              aria-label={t("consumers.web.compact")}
            />
          </div>
        </div>
        <div class="space-y-3">
          <div class="flex items-center gap-4">
            <span class="text-sm">{t("consumers.web.showPresent")}</span>
            <Switch
              bind:checked={config.consumers.web.show_present}
              aria-label={t("consumers.web.showPresent")}
            />
          </div>
          <div class="space-y-2">
            <Label for="web-present-ttl">{t("consumers.web.presentTtl")}</Label>
            <Input
              id="web-present-ttl"
              type="number"
              min="1"
              max="86400"
              step="1"
              bind:value={config.consumers.web.present_ttl_seconds}
              onblur={() => {
                const value = config.consumers.web.present_ttl_seconds;
                if (Number.isFinite(value))
                  config.consumers.web.present_ttl_seconds = Math.trunc(value);
              }}
            />
            <p class="text-xs text-muted-foreground">
              {t("consumers.web.presentTtlHint")}
            </p>
          </div>
          <div class="space-y-2">
            <Label for="web-present-limit">
              {t("consumers.web.presentLimit")}
            </Label>
            <Input
              id="web-present-limit"
              type="number"
              min="1"
              max="1000"
              step="1"
              bind:value={config.consumers.web.present_limit}
              onblur={() => {
                const value = config.consumers.web.present_limit;
                if (Number.isFinite(value))
                  config.consumers.web.present_limit = Math.trunc(value);
              }}
            />
            <p class="text-xs text-muted-foreground">
              {t("consumers.web.presentLimitHint")}
            </p>
          </div>
        </div>
      </div>
    </div>

    <div class="space-y-3 rounded-lg border p-3">
      <p class="text-sm font-medium">{t("consumers.web.linkTitle")}</p>
      <div class="flex flex-wrap items-center gap-3 sm:flex-nowrap">
        <UrlCodeBlock value={overlayURL} class="min-w-0 flex-1" />
        <Button
          variant="outline"
          size="sm"
          class="shrink-0"
          onclick={() => void copyOverlayLink()}
        >
          {#if linkCopied}<Check class="size-3.5" />{:else}<Copy
              class="size-3.5"
            />{/if}
          {linkCopied
            ? t("consumers.web.linkCopied")
            : t("consumers.web.copyLink")}
        </Button>
      </div>
      <div class="space-y-1.5">
        <div class="flex flex-wrap items-center gap-2">
          <Button
            type="button"
            size="sm"
            variant={linkHideHighlight ? "default" : "outline"}
            class="h-7 rounded-full px-3 text-xs"
            aria-pressed={linkHideHighlight}
            onclick={() => (linkHideHighlight = !linkHideHighlight)}
          >
            {t("consumers.web.linkHideHighlight")}
          </Button>
          <Button
            type="button"
            size="sm"
            variant={linkHidePresent ? "default" : "outline"}
            class="h-7 rounded-full px-3 text-xs"
            aria-pressed={linkHidePresent}
            onclick={() => (linkHidePresent = !linkHidePresent)}
          >
            {t("consumers.web.linkHidePresent")}
          </Button>
          <Button
            type="button"
            size="sm"
            variant={linkShowInfo ? "default" : "outline"}
            class="h-7 rounded-full px-3 text-xs"
            aria-pressed={linkShowInfo}
            onclick={() => (linkShowInfo = !linkShowInfo)}
          >
            {t("consumers.web.linkShowInfo")}
          </Button>
        </div>
        <p class="text-xs text-muted-foreground">
          {t("consumers.web.linkOptionsHint")}
        </p>
      </div>
    </div>

    <div class="rounded-lg border p-4">
      <div class="mb-3">
        <p class="text-sm font-medium">{t("consumers.web.filtersTitle")}</p>
        <p class="mt-1 text-xs text-muted-foreground">
          {t("consumers.web.filtersDescription")}
        </p>
      </div>
      <div class="overflow-x-auto">
        <div class="min-w-[640px]">
          <div
            class="grid grid-cols-[100px_repeat(6,minmax(0,1fr))] items-end gap-2 border-b pb-2"
          >
            <span></span>
            {#each KINDS as item}
              <span class="px-1 text-center text-xs text-muted-foreground">
                {t(`kind.${item}`)}
              </span>
            {/each}
          </div>
          {#each PLATFORMS as platform}
            <div
              class="grid grid-cols-[100px_repeat(6,minmax(0,1fr))] items-center gap-2 border-b py-2 last:border-b-0"
            >
              <span class="text-sm">{t(`platform.${platform}`)}</span>
              {#each KINDS as item}
                <div class="flex justify-center">
                  <Switch
                    checked={config.consumers.web.filters[platform]?.[item] ??
                      false}
                    onCheckedChange={(checked) =>
                      toggleFilter(platform, item, checked)}
                    aria-label={t("consumers.web.filterAria", {
                      platform: t(`platform.${platform}`),
                      kind: t(`kind.${item}`),
                    })}
                  />
                </div>
              {/each}
            </div>
          {/each}
        </div>
      </div>
    </div>

    <div class="rounded-lg border p-4">
      <div class="flex flex-wrap items-start justify-between gap-3">
        <div class="min-w-0">
          <div class="flex flex-wrap items-center gap-4">
            <p class="text-sm font-medium">
              {t("consumers.web.highlightTitle")}
            </p>
            <Switch
              bind:checked={config.consumers.web.highlight.enabled}
              aria-label={t("consumers.web.highlightEnabled")}
            />
          </div>
          <p class="mt-1 max-w-2xl text-xs text-muted-foreground">
            {t("consumers.web.highlightDescription")}
          </p>
        </div>
        <div class="flex flex-wrap items-center gap-2">
          <Badge variant="outline">
            {t("consumers.web.highlightCount", {
              count: highlightRules.length,
            })}
          </Badge>
          <ImportExportDialog
            scope="rule:highlight"
            {config}
            {liveState}
            {dirty}
            {notify}
            {onImported}
          />
          <Button size="sm" variant="outline" onclick={openNewHighlight}>
            <Plus class="size-3.5" />
            {t("consumers.web.highlightAdd")}
          </Button>
        </div>
      </div>

      <div class="mt-4 space-y-2">
        <Label for="web-highlight-history">
          {t("consumers.web.highlightHistory")}
        </Label>
        <Input
          id="web-highlight-history"
          type="number"
          min="1"
          max="50"
          step="1"
          bind:value={config.consumers.web.highlight.history}
          onblur={() => {
            const value = config.consumers.web.highlight.history;
            if (Number.isFinite(value)) {
              config.consumers.web.highlight.history = Math.min(
                50,
                Math.max(1, Math.trunc(value)),
              );
            }
          }}
        />
        <p class="text-xs text-muted-foreground">
          {t("consumers.web.highlightHistoryHint")}
        </p>
      </div>

      <div class="mt-4">
        {#if highlightRules.length === 0}
          <div
            class="rounded-lg border border-dashed px-6 py-8 text-center text-sm text-muted-foreground"
          >
            {t("consumers.web.highlightEmpty")}
          </div>
        {:else}
          <div
            class="space-y-2"
            role="list"
            bind:this={highlightRulesEl}
            ondragover={onRuleListDragOver}
            ondrop={(event) => {
              event.preventDefault();
              dropHighlightRule();
            }}
          >
            {#each highlightRules as rule, index (rule.id)}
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
                      {@render ruleHandle(
                        rule.id,
                        index,
                        highlightRuleName(rule),
                      )}
                      <div class="min-w-0 flex-1">
                        {@render highlightRuleInfo(rule)}
                      </div>
                    </div>
                    <div class="flex shrink-0 items-center gap-1">
                      <Button
                        variant="ghost"
                        size="icon-sm"
                        onclick={() => copyHighlightRule(rule)}
                        aria-label={t("consumers.web.highlightCopyAria", {
                          name: highlightRuleName(rule),
                        })}
                      >
                        <Copy class="size-3.5" />
                      </Button>
                      <Button
                        variant="ghost"
                        size="icon-sm"
                        onclick={() => openEditHighlight(rule)}
                        aria-label={t("consumers.web.highlightEditAria", {
                          name: highlightRuleName(rule),
                        })}
                      >
                        <Pencil class="size-3.5" />
                      </Button>
                      <Button
                        variant="ghost"
                        size="icon-sm"
                        class="text-muted-foreground hover:text-destructive"
                        onclick={() => askDeleteHighlight(rule)}
                        aria-label={t("consumers.web.highlightDeleteAria", {
                          name: highlightRuleName(rule),
                        })}
                      >
                        <Trash2 class="size-3.5" />
                      </Button>
                    </div>
                  </div>
                </div>
              </div>
            {/each}
            {#if dragTargetIndex === highlightRules.length}{@render ruleDropPlaceholder()}{/if}
          </div>
        {/if}
      </div>
      <p class="mt-3 text-xs text-muted-foreground">
        {t("consumers.web.highlightSaveHint")}
        {t("common.ruleOrderHint")}
      </p>
    </div>

    <div class="rounded-lg border p-4">
      <div class="flex flex-wrap items-start justify-between gap-3">
        <div class="min-w-0">
          <Label for="web-css-override" class="text-sm font-medium">
            {t("consumers.web.cssOverrideTitle")}
          </Label>
          <p class="mt-1 max-w-2xl text-xs text-muted-foreground">
            {t("consumers.web.cssOverrideDescription")}
          </p>
        </div>
        <Badge variant={cssOverrideActive ? "secondary" : "outline"}>
          {cssOverrideActive
            ? t("consumers.web.cssOverrideOn")
            : t("consumers.web.cssOverrideOff")}
        </Badge>
      </div>
      <Textarea
        id="web-css-override"
        class="mt-3 min-h-40 font-mono text-xs leading-relaxed"
        spellcheck="false"
        placeholder={t("consumers.web.cssOverridePlaceholder")}
        bind:value={config.consumers.web.css_override}
        aria-label={t("consumers.web.cssOverrideTitle")}
        aria-describedby="web-css-override-hint"
      />
      <p id="web-css-override-hint" class="mt-2 text-xs text-muted-foreground">
        <a
          class="inline-flex items-center gap-0.5 font-medium text-foreground underline decoration-border underline-offset-2 hover:decoration-foreground"
          href={`${projectURL}/blob/main/docs/dev/overlay-css.md`}
          target="_blank"
          rel="noreferrer"
        >
          {t("consumers.web.cssOverrideHint")}<ExternalLink class="size-3" />
        </a>
      </p>
    </div>
  </CardContent>
</Card>

<svelte:window ondragover={onWindowDragOver} ondrop={onWindowDrop} />

<HighlightRuleEditor
  bind:open={highlightOpen}
  rule={highlightDraft}
  {mappings}
  editing={editingHighlight}
  onSave={saveHighlight}
  onCancel={() => (highlightOpen = false)}
  onDelete={() => {
    if (highlightDraft) askDeleteHighlight(highlightDraft);
  }}
/>

<RuleDeleteDialog
  bind:open={highlightDeleteOpen}
  title={t("consumers.web.highlightDeleteTitle")}
  description={t("consumers.web.highlightDeleteDescription")}
  onConfirm={confirmDeleteHighlight}
>
  {#if highlightDeleteTarget}{@render highlightRuleInfo(
      highlightDeleteTarget,
    )}{/if}
</RuleDeleteDialog>
