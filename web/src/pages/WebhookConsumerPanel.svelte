<script lang="ts">
  import { flip } from "svelte/animate";
  import { fade } from "svelte/transition";
  import Copy from "@lucide/svelte/icons/copy";
  import GripVertical from "@lucide/svelte/icons/grip-vertical";
  import LoaderCircle from "@lucide/svelte/icons/loader-circle";
  import Pencil from "@lucide/svelte/icons/pencil";
  import Plus from "@lucide/svelte/icons/plus";
  import Send from "@lucide/svelte/icons/send";
  import Trash2 from "@lucide/svelte/icons/trash-2";
  import { api } from "$lib/api";
  import { t } from "$lib/i18n";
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
    ImportedSettings,
    Mapping,
    Notify,
    StateResponse,
    WebhookRule,
  } from "$lib/types";
  import { PLATFORMS } from "$lib/types";
  import { takeRuleForUndo } from "$lib/rule-undo";
  import { cn, moveItemToIndex, moveItemToPosition } from "$lib/utils";
  import ImportExportDialog from "$lib/components/ImportExportDialog.svelte";
  import RuleDeleteDialog from "$lib/components/RuleDeleteDialog.svelte";
  import WebhookRuleEditor from "$lib/components/WebhookRuleEditor.svelte";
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

  let testingWebhook = $state("");
  let webhookOpen = $state(false);
  let editingWebhook = $state(false);
  let webhookDraft = $state<WebhookRule>(blankWebhookRule());
  let webhookDeleteOpen = $state(false);
  let webhookDeleteTarget = $state<WebhookRule | null>(null);
  let draggingRuleId = $state("");
  let dragTargetIndex = $state(-1);
  let orderEditKey = $state("");
  let orderDraft = $state("");
  let webhookRulesEl = $state<HTMLDivElement | undefined>(undefined);
  let dragGhost: HTMLImageElement | undefined;

  const webhookRules = $derived(config.consumers.webhook.rules);
  const webhookStatus = $derived(liveState?.webhook);

  function nextWebhookID(): string {
    return nextID("webhook");
  }

  function blankWebhookRule(): WebhookRule {
    return {
      id: nextWebhookID(),
      name: t("consumers.webhook.defaultRuleName"),
      enabled: true,
      platforms: [...PLATFORMS],
      kind: "gift",
      mapping_id: "",
      mapping_name: "",
      content_regex: "",
      min_amount: 0,
      max_amount: 0,
      url: "",
    };
  }

  function openNewWebhook(): void {
    webhookDraft = blankWebhookRule();
    editingWebhook = false;
    webhookOpen = true;
    onDialogOpen();
  }

  function openEditWebhook(rule: WebhookRule): void {
    webhookDraft = {
      ...rule,
      platforms:
        rule.platforms.length > 0 ? [...rule.platforms] : [...PLATFORMS],
      kind: defaultRuleKind(rule.kind),
      content_regex: rule.content_regex ?? "",
      url: rule.url ?? "",
    };
    editingWebhook = true;
    webhookOpen = true;
    onDialogOpen();
  }

  function saveWebhook(): void {
    const fallbackName = webhookDraft.kind
      ? t(`kind.${webhookDraft.kind}`)
      : t("consumers.webhook.defaultRuleName");
    const normalized: WebhookRule = {
      ...webhookDraft,
      name: webhookDraft.name.trim() || fallbackName,
      platforms: [...webhookDraft.platforms],
      content_regex: contentRegexApplies(webhookDraft.kind)
        ? webhookDraft.content_regex
        : "",
      url: webhookDraft.url.trim(),
    };
    const existing = config.consumers.webhook.rules.some(
      (rule) => rule.id === normalized.id,
    );
    if (existing) {
      config.consumers.webhook.rules = config.consumers.webhook.rules.map(
        (rule) => (rule.id === normalized.id ? normalized : rule),
      );
      notify("info", t("consumers.webhook.ruleUpdated"));
    } else {
      config.consumers.webhook.rules = [
        ...config.consumers.webhook.rules,
        normalized,
      ];
      notify("info", t("consumers.webhook.ruleAdded"));
    }
    webhookOpen = false;
  }

  function copyWebhookRule(rule: WebhookRule): void {
    const copy: WebhookRule = {
      ...rule,
      id: nextWebhookID(),
      name: fitRuleName(
        t("consumers.webhook.ruleCopyName", { name: webhookRuleName(rule) }),
      ),
      platforms: [...rule.platforms],
      kind: defaultRuleKind(rule.kind),
      content_regex: rule.content_regex ?? "",
    };
    config.consumers.webhook.rules = [...config.consumers.webhook.rules, copy];
    webhookDraft = copy;
    editingWebhook = true;
    webhookOpen = true;
    notify("info", t("consumers.webhook.ruleCopied"));
    onDialogOpen();
  }

  function askDeleteWebhook(rule: WebhookRule): void {
    webhookDeleteTarget = { ...rule };
    webhookDeleteOpen = true;
    webhookOpen = false;
  }

  function confirmDeleteWebhook(): void {
    if (!webhookDeleteTarget) return;
    const id = webhookDeleteTarget.id;
    webhookDeleteOpen = false;
    webhookDeleteTarget = null;
    const action = takeRuleForUndo(config, "webhook", id);
    if (action)
      notify("info", t("consumers.webhook.ruleDeleted"), { localUndo: action });
  }

  function webhookRuleName(rule: WebhookRule): string {
    return (
      rule.name.trim() ||
      (rule.kind ? t(`kind.${rule.kind}`) : t("consumers.webhook.unnamedRule"))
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
    config.consumers.webhook.rules = moveItemToPosition(
      config.consumers.webhook.rules,
      id,
      target,
    );
  }

  function updateDragTarget(clientX: number, clientY: number): void {
    const list = webhookRulesEl;
    const count = webhookRules.length;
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
      webhookRulesEl &&
      event.target instanceof Node &&
      webhookRulesEl.contains(event.target)
    )
      return;
    event.preventDefault();
    if (event.dataTransfer) event.dataTransfer.dropEffect = "move";
    updateDragTarget(event.clientX, event.clientY);
  }

  function dropWebhookRule(): void {
    if (!draggingRuleId || dragTargetIndex < 0) return;
    config.consumers.webhook.rules = moveItemToIndex(
      config.consumers.webhook.rules,
      draggingRuleId,
      dragTargetIndex,
    );
    endRuleDrag();
  }

  function onWindowDrop(event: DragEvent): void {
    if (!draggingRuleId) return;
    if (
      webhookRulesEl &&
      event.target instanceof Node &&
      webhookRulesEl.contains(event.target)
    )
      return;
    event.preventDefault();
    updateDragTarget(event.clientX, event.clientY);
    dropWebhookRule();
  }

  async function testWebhookRule(rule: WebhookRule): Promise<void> {
    if (dirty) {
      notify("error", t("consumers.webhook.testNeedsSave"));
      return;
    }
    testingWebhook = rule.id;
    try {
      await api.testWebhook(rule);
      notify("success", t("consumers.webhook.testSent"));
    } catch (error) {
      notify(
        "error",
        t("consumers.webhook.testFailedDetail", {
          message: error instanceof Error ? error.message : String(error),
        }),
      );
    } finally {
      testingWebhook = "";
    }
  }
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

{#snippet webhookRuleInfo(rule: WebhookRule)}
  <div class="flex flex-wrap items-center gap-2">
    <span class="text-sm font-medium">{webhookRuleName(rule)}</span>
    <Badge
      variant={rule.enabled ? "secondary" : "outline"}
      class={rule.enabled ? "border-success/30 bg-success/10 text-success" : ""}
    >
      {rule.enabled ? t("common.enabled") : t("consumers.webhook.ruleDisabled")}
    </Badge>
  </div>
  <div
    class="mt-1.5 flex flex-wrap items-center gap-x-2 gap-y-1 text-xs text-muted-foreground"
  >
    {@render matchRuleSummary(rule, 0)}
  </div>
  <p
    class="mt-1.5 truncate font-mono text-xs text-muted-foreground"
    title={rule.url}
  >
    {rule.url}
  </p>
{/snippet}

<Card>
  <CardHeader>
    <div class="space-y-1">
      <div class="flex items-center gap-4">
        <CardTitle>{t("consumers.webhook.title")}</CardTitle>
        <Switch
          bind:checked={config.consumers.webhook.enabled}
          aria-label={t("consumers.webhook.enabled")}
        />
      </div>
      <CardDescription>{t("consumers.webhook.description")}</CardDescription>
    </div>
  </CardHeader>
  <CardContent class="space-y-5">
    <div
      class="flex flex-wrap items-center gap-x-2 gap-y-1 rounded-lg border bg-muted/40 px-3 py-2 text-xs text-muted-foreground"
    >
      <Badge variant={liveState?.webhook.enabled ? "secondary" : "outline"}>
        {liveState?.webhook.enabled
          ? t("common.enabled")
          : t("status.disabled")}
      </Badge>
      <span>
        {t("consumers.webhook.deliveredStatus", {
          count: webhookStatus?.delivered ?? 0,
        })}
      </span>
      <span>·</span>
      <span>
        {t("consumers.webhook.failedStatus", {
          count: webhookStatus?.failed ?? 0,
        })}
      </span>
      <span>·</span>
      <span>
        {t("consumers.webhook.queuedStatus", {
          count: webhookStatus?.queued ?? 0,
        })}
      </span>
      {#if (webhookStatus?.dropped ?? 0) > 0}
        <span>·</span>
        <span class="text-destructive">
          {t("consumers.webhook.droppedStatus", {
            count: webhookStatus?.dropped ?? 0,
          })}
        </span>
      {/if}
    </div>

    <div class="space-y-2">
      <Label for="webhook-timeout">{t("consumers.webhook.timeout")}</Label>
      <Input
        id="webhook-timeout"
        type="number"
        min="100"
        max="60000"
        step="1"
        bind:value={config.consumers.webhook.timeout_ms}
        onblur={() => {
          const value = config.consumers.webhook.timeout_ms;
          if (Number.isFinite(value)) {
            config.consumers.webhook.timeout_ms = Math.min(
              60000,
              Math.max(100, Math.trunc(value)),
            );
          }
        }}
      />
    </div>
    {#if webhookStatus?.last_error}
      <p
        class="rounded-lg border border-destructive/30 px-3 py-2 text-xs text-destructive"
      >
        {t("consumers.webhook.lastError", {
          message: webhookStatus.last_error,
        })}
      </p>
    {/if}

    <div class="space-y-3">
      <div class="flex flex-wrap items-start justify-between gap-3">
        <div>
          <p class="text-sm font-medium">{t("consumers.webhook.rulesTitle")}</p>
          <p class="mt-1 text-xs text-muted-foreground">
            {t("consumers.webhook.rulesDescription")}
          </p>
        </div>
        <div class="flex flex-wrap items-center gap-2">
          <Badge variant="outline">
            {t("consumers.webhook.totalRules", { count: webhookRules.length })}
          </Badge>
          <ImportExportDialog
            scope="rule:webhook"
            {config}
            {liveState}
            {dirty}
            {notify}
            {onImported}
          />
          <Button size="sm" variant="outline" onclick={openNewWebhook}>
            <Plus class="size-3.5" />
            {t("consumers.webhook.addRule")}
          </Button>
        </div>
      </div>

      {#if webhookRules.length === 0}
        <div
          class="rounded-lg border border-dashed px-6 py-10 text-center text-sm text-muted-foreground"
        >
          {t("consumers.webhook.empty")}
        </div>
      {:else}
        <div
          class="space-y-2"
          role="list"
          bind:this={webhookRulesEl}
          ondragover={onRuleListDragOver}
          ondrop={(event) => {
            event.preventDefault();
            dropWebhookRule();
          }}
        >
          {#each webhookRules as rule, index (rule.id)}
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
                    {@render ruleHandle(rule.id, index, webhookRuleName(rule))}
                    <div class="min-w-0 flex-1">
                      {@render webhookRuleInfo(rule)}
                    </div>
                  </div>
                  <div class="flex shrink-0 items-center gap-1">
                    <Button
                      variant="ghost"
                      size="sm"
                      disabled={dirty ||
                        testingWebhook === rule.id ||
                        !rule.enabled}
                      title={dirty
                        ? t("consumers.webhook.testNeedsSave")
                        : t("consumers.webhook.ruleTest")}
                      onclick={() => void testWebhookRule(rule)}
                    >
                      {#if testingWebhook === rule.id}
                        <LoaderCircle class="size-3.5 animate-spin" />
                      {:else}
                        <Send class="size-3.5" />
                      {/if}
                      {t("consumers.webhook.ruleTest")}
                    </Button>
                    <Button
                      variant="ghost"
                      size="icon-sm"
                      onclick={() => copyWebhookRule(rule)}
                      aria-label={t("consumers.webhook.copyRuleAria", {
                        name: webhookRuleName(rule),
                      })}
                    >
                      <Copy class="size-3.5" />
                    </Button>
                    <Button
                      variant="ghost"
                      size="icon-sm"
                      onclick={() => openEditWebhook(rule)}
                      aria-label={t("consumers.webhook.editRuleAria", {
                        name: webhookRuleName(rule),
                      })}
                    >
                      <Pencil class="size-3.5" />
                    </Button>
                    <Button
                      variant="ghost"
                      size="icon-sm"
                      class="text-muted-foreground hover:text-destructive"
                      onclick={() => askDeleteWebhook(rule)}
                      aria-label={t("consumers.webhook.deleteRuleAria", {
                        name: webhookRuleName(rule),
                      })}
                    >
                      <Trash2 class="size-3.5" />
                    </Button>
                  </div>
                </div>
              </div>
            </div>
          {/each}
          {#if dragTargetIndex === webhookRules.length}{@render ruleDropPlaceholder()}{/if}
        </div>
      {/if}
      <p class="text-xs text-muted-foreground">
        {t("consumers.webhook.saveHint")}
        {t("common.ruleOrderHint")}
      </p>
    </div>
  </CardContent>
</Card>

<svelte:window ondragover={onWindowDragOver} ondrop={onWindowDrop} />

<WebhookRuleEditor
  bind:open={webhookOpen}
  rule={webhookDraft}
  {mappings}
  editing={editingWebhook}
  onSave={saveWebhook}
  onCancel={() => (webhookOpen = false)}
  onDelete={() => {
    if (webhookDraft) askDeleteWebhook(webhookDraft);
  }}
/>

<RuleDeleteDialog
  bind:open={webhookDeleteOpen}
  title={t("consumers.webhook.ruleDeleteTitle")}
  description={t("consumers.webhook.ruleDeleteDescription")}
  onConfirm={confirmDeleteWebhook}
>
  {#if webhookDeleteTarget}{@render webhookRuleInfo(webhookDeleteTarget)}{/if}
</RuleDeleteDialog>
