<script lang="ts">
  import { untrack } from "svelte";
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
    typeLabel,
  } from "$lib/rule-summary";
  import type {
    AppConfig,
    ImportedSettings,
    Mapping,
    Notify,
    OSCRule,
    OSCRuleValueType,
    StateResponse,
  } from "$lib/types";
  import { PLATFORMS } from "$lib/types";
  import { takeRuleForUndo } from "$lib/rule-undo";
  import { cn, moveItemToIndex, moveItemToPosition } from "$lib/utils";
  import ImportExportDialog from "$lib/components/ImportExportDialog.svelte";
  import RuleDeleteDialog from "$lib/components/RuleDeleteDialog.svelte";
  import RuleEditor from "$lib/components/RuleEditor.svelte";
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

  let testingRule = $state("");
  let ruleOpen = $state(false);
  let editingRule = $state(false);
  let draft = $state<OSCRule>(blankRule());
  let deleteOpen = $state(false);
  let deleteTarget = $state<OSCRule | null>(null);
  let draggingRuleId = $state("");
  let dragTargetIndex = $state(-1);
  let orderEditKey = $state("");
  let orderDraft = $state("");
  let oscRulesEl = $state<HTMLDivElement | undefined>(undefined);
  let dragGhost: HTMLImageElement | undefined;
  let oscParameters = $state<string[]>([]);
  let oscParameterTypes = $state<Record<string, OSCRuleValueType>>({});
  let oscParameterRequest = 0;

  const rules = $derived(config.consumers.osc.rules);
  const oscStatus = $derived(liveState?.osc);

  function nextRuleID(): string {
    return nextID("rule");
  }

  function blankRule(): OSCRule {
    return {
      id: nextRuleID(),
      name: t("consumers.osc.defaultRuleName"),
      enabled: true,
      platforms: [...PLATFORMS],
      kind: "gift",
      content_regex: "",
      mapping_id: "",
      mapping_name: "",
      param: "LiveGift",
      value_type: "bool",
      value: "true",
      min_amount: 0,
      max_amount: 0,
      reset_after_ms: 1000,
      reset_value: "false",
    };
  }

  function openNewRule(): void {
    draft = blankRule();
    editingRule = false;
    ruleOpen = true;
    onDialogOpen();
  }

  function openEditRule(rule: OSCRule): void {
    draft = {
      ...rule,
      platforms:
        rule.platforms.length > 0 ? [...rule.platforms] : [...PLATFORMS],
      kind: defaultRuleKind(rule.kind),
      content_regex: rule.content_regex ?? "",
      reset_value:
        rule.reset_value || (rule.value_type === "bool" ? "false" : "0"),
    };
    editingRule = true;
    ruleOpen = true;
    onDialogOpen();
  }

  function copyRule(rule: OSCRule): void {
    const copy: OSCRule = {
      ...rule,
      id: nextRuleID(),
      name: fitRuleName(
        t("consumers.osc.ruleCopyName", { name: rule.name || rule.param }),
      ),
      platforms: [...rule.platforms],
      kind: defaultRuleKind(rule.kind),
      content_regex: rule.content_regex ?? "",
    };
    config.consumers.osc.rules = [...config.consumers.osc.rules, copy];
    draft = copy;
    editingRule = true;
    ruleOpen = true;
    notify("info", t("consumers.osc.ruleCopied"));
    onDialogOpen();
  }

  function saveRule(): void {
    const normalized: OSCRule = {
      ...draft,
      name: draft.name.trim() || draft.param.trim(),
      param: draft.param.trim(),
    };
    const existing = config.consumers.osc.rules.some(
      (rule) => rule.id === normalized.id,
    );
    if (existing) {
      config.consumers.osc.rules = config.consumers.osc.rules.map((rule) =>
        rule.id === normalized.id ? normalized : rule,
      );
      notify("info", t("consumers.osc.ruleUpdated"));
    } else {
      config.consumers.osc.rules = [...config.consumers.osc.rules, normalized];
      notify("info", t("consumers.osc.ruleAdded"));
    }
    ruleOpen = false;
  }

  function askDeleteRule(rule: OSCRule): void {
    deleteTarget = { ...rule };
    deleteOpen = true;
    ruleOpen = false;
  }

  function confirmDeleteRule(): void {
    if (!deleteTarget) return;
    const id = deleteTarget.id;
    deleteOpen = false;
    deleteTarget = null;
    const action = takeRuleForUndo(config, "osc", id);
    if (action)
      notify("info", t("consumers.osc.ruleDeleted"), { localUndo: action });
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
    config.consumers.osc.rules = moveItemToPosition(
      config.consumers.osc.rules,
      id,
      target,
    );
  }

  function updateDragTarget(clientX: number, clientY: number): void {
    const list = oscRulesEl;
    const count = rules.length;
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
      oscRulesEl &&
      event.target instanceof Node &&
      oscRulesEl.contains(event.target)
    )
      return;
    event.preventDefault();
    if (event.dataTransfer) event.dataTransfer.dropEffect = "move";
    updateDragTarget(event.clientX, event.clientY);
  }

  function dropOSCRule(): void {
    if (!draggingRuleId || dragTargetIndex < 0) return;
    config.consumers.osc.rules = moveItemToIndex(
      config.consumers.osc.rules,
      draggingRuleId,
      dragTargetIndex,
    );
    endRuleDrag();
  }

  function onWindowDrop(event: DragEvent): void {
    if (!draggingRuleId) return;
    if (
      oscRulesEl &&
      event.target instanceof Node &&
      oscRulesEl.contains(event.target)
    )
      return;
    event.preventDefault();
    updateDragTarget(event.clientX, event.clientY);
    dropOSCRule();
  }

  function oscAddress(rule: OSCRule): string {
    const prefix = config.consumers.osc.address_prefix.endsWith("/")
      ? config.consumers.osc.address_prefix
      : `${config.consumers.osc.address_prefix}/`;
    return `${prefix}${rule.param.replace(/^\/+/, "")}`;
  }

  async function testRule(rule: OSCRule): Promise<void> {
    if (dirty) {
      notify("error", t("consumers.osc.testNeedsSave"));
      return;
    }
    testingRule = rule.id;
    try {
      await api.testOSC(rule);
      notify("success", t("consumers.osc.testSent"));
    } catch (error) {
      notify(
        "error",
        `${t("consumers.osc.testFailed")}：${error instanceof Error ? error.message : String(error)}`,
      );
    } finally {
      testingRule = "";
    }
  }

  async function loadOSCParameters(): Promise<void> {
    const request = ++oscParameterRequest;
    try {
      const response = await api.oscParameters();
      if (request !== oscParameterRequest) return;
      oscParameters = response.parameters ?? [];
      oscParameterTypes = response.parameter_types ?? {};
    } catch {
      if (request === oscParameterRequest) {
        oscParameters = [];
        oscParameterTypes = {};
      }
    }
  }

  $effect(() => {
    if (!ruleOpen) return;
    untrack(() => {
      oscParameters = [];
      oscParameterTypes = {};
      void loadOSCParameters();
    });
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

{#snippet oscRuleInfo(rule: OSCRule)}
  <div class="flex flex-wrap items-center gap-2">
    <span class="text-sm font-medium">{rule.name || rule.param}</span>
    <Badge
      variant={rule.enabled ? "secondary" : "outline"}
      class={rule.enabled ? "border-success/30 bg-success/10 text-success" : ""}
    >
      {rule.enabled ? t("common.enabled") : t("consumers.osc.ruleDisabled")}
    </Badge>
    <Badge variant="secondary">{typeLabel(rule.value_type)}</Badge>
  </div>
  <div
    class="mt-1.5 flex flex-wrap items-center gap-x-2 gap-y-1 text-xs text-muted-foreground"
  >
    {@render matchRuleSummary(rule, rule.reset_after_ms)}
  </div>
  <p class="mt-1.5 font-mono text-xs text-muted-foreground">
    {oscAddress(rule)} → {rule.value}
  </p>
{/snippet}

<Card>
  <CardHeader>
    <div class="space-y-1">
      <div class="flex items-center gap-4">
        <CardTitle>{t("consumers.osc.title")}</CardTitle>
        <Switch
          bind:checked={config.consumers.osc.enabled}
          aria-label={t("consumers.osc.enabled")}
        />
      </div>
      <CardDescription>{t("consumers.osc.description")}</CardDescription>
    </div>
  </CardHeader>
  <CardContent class="space-y-5">
    <div
      class="flex flex-wrap items-center gap-x-2 gap-y-1 rounded-lg border bg-muted/40 px-3 py-2 text-xs text-muted-foreground"
    >
      <Badge variant={liveState?.osc.enabled ? "secondary" : "outline"}>
        {liveState?.osc.enabled ? t("common.enabled") : t("status.disabled")}
      </Badge>
      <span>
        {oscStatus?.target ||
          `${config.consumers.osc.host}:${config.consumers.osc.port}`}
      </span>
      <span>·</span>
      <span>
        {t("consumers.osc.sentStatus", { count: oscStatus?.sent ?? 0 })}
      </span>
    </div>

    <div class="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
      <div class="space-y-2">
        <Label for="osc-host">{t("consumers.osc.host")}</Label>
        <Input id="osc-host" bind:value={config.consumers.osc.host} />
        <p class="text-xs text-muted-foreground">
          {t("consumers.osc.hostHint")}
        </p>
      </div>
      <div class="space-y-2">
        <Label for="osc-port">{t("consumers.osc.port")}</Label>
        <Input
          id="osc-port"
          type="number"
          min="1"
          max="65535"
          step="1"
          bind:value={config.consumers.osc.port}
          onblur={() => {
            const value = config.consumers.osc.port;
            if (Number.isFinite(value))
              config.consumers.osc.port = Math.trunc(value);
          }}
        />
        <p class="text-xs text-muted-foreground">
          {t("consumers.osc.portHint")}
        </p>
      </div>
      <div class="space-y-2 sm:col-span-2">
        <Label for="osc-prefix">{t("consumers.osc.prefix")}</Label>
        <Input
          id="osc-prefix"
          bind:value={config.consumers.osc.address_prefix}
          class="font-mono"
        />
        <p class="text-xs text-muted-foreground">
          {t("consumers.osc.prefixHint")}
        </p>
      </div>
    </div>

    {#if oscStatus?.last_error}
      <p
        class="rounded-lg border border-destructive/30 px-3 py-2 text-xs text-destructive"
      >
        {t("consumers.osc.lastError", { message: oscStatus.last_error })}
      </p>
    {/if}

    <div class="space-y-3">
      <div class="flex flex-wrap items-start justify-between gap-3">
        <div>
          <p class="text-sm font-medium">{t("consumers.osc.rulesTitle")}</p>
          <p class="mt-1 text-xs text-muted-foreground">
            {t("consumers.osc.rulesDescription")}
          </p>
        </div>
        <div class="flex flex-wrap items-center gap-2">
          <Badge variant="outline">
            {t("consumers.osc.totalRules", { count: rules.length })}
          </Badge>
          <ImportExportDialog
            scope="rule:osc"
            {config}
            {liveState}
            {dirty}
            {notify}
            {onImported}
          />
          <Button size="sm" variant="outline" onclick={openNewRule}>
            <Plus class="size-3.5" />
            {t("consumers.osc.addRule")}
          </Button>
        </div>
      </div>

      {#if rules.length === 0}
        <div
          class="rounded-lg border border-dashed px-6 py-10 text-center text-sm text-muted-foreground"
        >
          {t("consumers.osc.empty")}
        </div>
      {:else}
        <div
          class="space-y-2"
          role="list"
          bind:this={oscRulesEl}
          ondragover={onRuleListDragOver}
          ondrop={(event) => {
            event.preventDefault();
            dropOSCRule();
          }}
        >
          {#each rules as rule, index (rule.id)}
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
                      rule.name || rule.param,
                    )}
                    <div class="min-w-0 flex-1">
                      {@render oscRuleInfo(rule)}
                    </div>
                  </div>
                  <div class="flex shrink-0 items-center gap-1">
                    <Button
                      variant="ghost"
                      size="sm"
                      disabled={dirty ||
                        testingRule === rule.id ||
                        !rule.enabled}
                      title={dirty
                        ? t("consumers.osc.testNeedsSave")
                        : t("consumers.osc.ruleTest")}
                      onclick={() => void testRule(rule)}
                    >
                      {#if testingRule === rule.id}
                        <LoaderCircle class="size-3.5 animate-spin" />
                      {:else}
                        <Send class="size-3.5" />
                      {/if}
                      {t("consumers.osc.ruleTest")}
                    </Button>
                    <Button
                      variant="ghost"
                      size="icon-sm"
                      onclick={() => copyRule(rule)}
                      aria-label={t("consumers.osc.copyRuleAria", {
                        name: rule.name,
                      })}
                    >
                      <Copy class="size-3.5" />
                    </Button>
                    <Button
                      variant="ghost"
                      size="icon-sm"
                      onclick={() => openEditRule(rule)}
                      aria-label={t("consumers.osc.editRuleAria", {
                        name: rule.name,
                      })}
                    >
                      <Pencil class="size-3.5" />
                    </Button>
                    <Button
                      variant="ghost"
                      size="icon-sm"
                      class="text-muted-foreground hover:text-destructive"
                      onclick={() => askDeleteRule(rule)}
                      aria-label={t("consumers.osc.deleteRuleAria", {
                        name: rule.name,
                      })}
                    >
                      <Trash2 class="size-3.5" />
                    </Button>
                  </div>
                </div>
              </div>
            </div>
          {/each}
          {#if dragTargetIndex === rules.length}{@render ruleDropPlaceholder()}{/if}
        </div>
      {/if}
      <p class="text-xs text-muted-foreground">
        {t("rule.saveHint")}
        {t("common.ruleOrderHint")}
      </p>
    </div>
  </CardContent>
</Card>

<svelte:window ondragover={onWindowDragOver} ondrop={onWindowDrop} />

<RuleEditor
  bind:open={ruleOpen}
  rule={draft}
  {mappings}
  parameters={oscParameters}
  parameterTypes={oscParameterTypes}
  editing={editingRule}
  onSave={saveRule}
  onCancel={() => (ruleOpen = false)}
  onDelete={() => {
    if (draft) askDeleteRule(draft);
  }}
/>

<RuleDeleteDialog
  bind:open={deleteOpen}
  title={t("consumers.osc.ruleDeleteTitle")}
  description={t("consumers.osc.ruleDeleteDescription")}
  onConfirm={confirmDeleteRule}
>
  {#if deleteTarget}{@render oscRuleInfo(deleteTarget)}{/if}
</RuleDeleteDialog>
