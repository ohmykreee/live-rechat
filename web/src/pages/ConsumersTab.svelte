<script lang="ts">
  import { onDestroy, untrack } from 'svelte';
  import { flip } from 'svelte/animate';
  import { fade } from 'svelte/transition';
  import Check from '@lucide/svelte/icons/check';
  import Copy from '@lucide/svelte/icons/copy';
  import ExternalLink from '@lucide/svelte/icons/external-link';
  import Gamepad2 from '@lucide/svelte/icons/gamepad-2';
  import GripVertical from '@lucide/svelte/icons/grip-vertical';
  import LoaderCircle from '@lucide/svelte/icons/loader-circle';
  import MessagesSquare from '@lucide/svelte/icons/messages-square';
  import Pencil from '@lucide/svelte/icons/pencil';
  import Plus from '@lucide/svelte/icons/plus';
  import Send from '@lucide/svelte/icons/send';
  import Trash2 from '@lucide/svelte/icons/trash-2';
  import Webhook from '@lucide/svelte/icons/webhook';
  import { api } from '$lib/api';
  import { t } from '$lib/i18n';
  import { projectURL } from '$lib/project';
  import type { MatchRuleFields } from '$lib/match-rule';
  import { contentRegexApplies, validateMatchFields } from '$lib/match-rule';
  import type { AppConfig, ImportedSettings, Kind, Mapping, Notify, OSCRule, Platform, RuleScope, StateResponse, WebHighlightRule, WebhookRule } from '$lib/types';
  import { KINDS, PLATFORMS } from '$lib/types';
  import { takeRuleForUndo } from '$lib/rule-undo';
  import { cn, moveItemToIndex, moveItemToPosition } from '$lib/utils';
  import HighlightRuleEditor from '$lib/components/HighlightRuleEditor.svelte';
  import ImportExportDialog from '$lib/components/ImportExportDialog.svelte';
  import RuleDeleteDialog from '$lib/components/RuleDeleteDialog.svelte';
  import ThemeSelect from '$lib/components/ThemeSelect.svelte';
  import RuleEditor from '$lib/components/RuleEditor.svelte';
  import WebhookRuleEditor from '$lib/components/WebhookRuleEditor.svelte';
  import { Badge } from '$lib/components/ui/badge';
  import { Button } from '$lib/components/ui/button';
  import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '$lib/components/ui/card';
  import { Input } from '$lib/components/ui/input';
  import { Label } from '$lib/components/ui/label';
  import { Switch } from '$lib/components/ui/switch';
  import { Tabs, TabsContent, TabsList, TabsTrigger } from '$lib/components/ui/tabs';
  import { Textarea } from '$lib/components/ui/textarea';

  type Props = {
    config: AppConfig;
    liveState: StateResponse | null;
    notify: Notify;
    dirty: boolean;
    mappingsRevision: number;
    onImported: (outcome: ImportedSettings) => void;
  };


  let { config, liveState, notify, dirty, mappingsRevision, onImported }: Props = $props();

  let sectionTab = $state('web');
  let mappings = $state<Mapping[]>([]);
  let testingRule = $state('');
  let linkCopied = $state(false);
  // Link-only flags: they change the generated address and are never saved.
  let linkHideHighlight = $state(false);
  let linkHidePresent = $state(false);
  let linkShowInfo = $state(false);
  let linkCopyTimer: number | undefined;
  let ruleOpen = $state(false);
  let editingRule = $state(false);
  let draft = $state<OSCRule>(blankRule());
  let deleteOpen = $state(false);
  let deleteTarget = $state<OSCRule | null>(null);
  let highlightOpen = $state(false);
  let editingHighlight = $state(false);
  let highlightDraft = $state<WebHighlightRule>(blankHighlightRule());
  let highlightDeleteOpen = $state(false);
  let highlightDeleteTarget = $state<WebHighlightRule | null>(null);
  let webhookOpen = $state(false);
  let editingWebhook = $state(false);
  let webhookDraft = $state<WebhookRule>(blankWebhookRule());
  let webhookDeleteOpen = $state(false);
  let webhookDeleteTarget = $state<WebhookRule | null>(null);
  let testingWebhook = $state('');
  let draggingRuleId = $state('');
  let dragTargetIndex = $state(-1);
  let dragScope = $state<RuleScope>('osc');
  let orderEditKey = $state('');
  let orderDraft = $state('');
  let oscRulesEl = $state<HTMLDivElement | undefined>(undefined);
  let highlightRulesEl = $state<HTMLDivElement | undefined>(undefined);
  let webhookRulesEl = $state<HTMLDivElement | undefined>(undefined);
  let dragGhost: HTMLImageElement | undefined;

  const rules = $derived(config.consumers.osc.rules);
  const highlightRules = $derived(config.consumers.web.highlight.rules);
  const webhookRules = $derived(config.consumers.webhook.rules);
  const oscStatus = $derived(liveState?.osc);
  const webhookStatus = $derived(liveState?.webhook);
  const cssOverrideActive = $derived((config.consumers.web.css_override ?? '').trim().length > 0);

  function nextRuleID(): string {
    const suffix = typeof crypto !== 'undefined' && 'randomUUID' in crypto ? crypto.randomUUID().slice(0, 8) : String(Date.now());
    return `rule-${suffix}`;
  }

  function blankRule(): OSCRule {
    return {
      id: nextRuleID(),
      name: t('consumers.osc.defaultRuleName'),
      enabled: true,
      platforms: [...PLATFORMS],
      kind: 'gift',
      content_regex: '',
      mapping_id: '',
      mapping_name: '',
      param: 'LiveGift',
      value_type: 'bool',
      value: 'true',
      min_amount: 0,
      max_amount: 0,
      reset_after_ms: 1000,
      reset_value: 'false'
    };
  }

  function openNewRule(): void {
    draft = blankRule();
    editingRule = false;
    ruleOpen = true;
  }

  function openEditRule(rule: OSCRule): void {
    draft = {
      ...rule,
      platforms: rule.platforms.length > 0 ? [...rule.platforms] : [...PLATFORMS],
      kind: rule.kind || 'gift',
      content_regex: rule.content_regex ?? '',
      reset_value: rule.reset_value || (rule.value_type === 'bool' ? 'false' : '0')
    };
    editingRule = true;
    ruleOpen = true;
  }

  function copyRule(rule: OSCRule): void {
    const copy: OSCRule = {
      ...rule,
      id: nextRuleID(),
      name: t('consumers.osc.ruleCopyName', { name: rule.name || rule.param }),
      platforms: [...rule.platforms],
      content_regex: rule.content_regex ?? ''
    };
    config.consumers.osc.rules = [...config.consumers.osc.rules, copy];
    draft = copy;
    editingRule = true;
    ruleOpen = true;
    notify('info', t('consumers.osc.ruleCopied'));
  }

  function validValue(type: string, value: string): boolean {
    if (type === 'bool') return value === 'true' || value === 'false';
    if (type === 'int') {
      if (!/^-?\d+$/.test(value.trim())) return false;
      const parsed = Number(value);
      return Number.isInteger(parsed) && parsed >= -2147483648 && parsed <= 2147483647;
    }
    return Number.isFinite(Number(value));
  }

  function matchErrorText(error: Exclude<ReturnType<typeof validateMatchFields>, null>): string {
    const keys = {
      platform: 'rule.platformRequired',
      kind: 'rule.kindRequired',
      regexRequired: 'rule.regexRequired',
      regexInvalid: 'rule.regexInvalid',
      amountNegative: 'validation.amount',
      amountFlow: 'validation.amountFlow'
    };
    return t(keys[error]);
  }

  function validateRule(rule: OSCRule): string | null {
    const param = rule.param.trim();
    if (!param) return t('validation.param');
    const matchError = validateMatchFields(rule);
    if (matchError) return matchErrorText(matchError);
    if (!/^[A-Za-z0-9_.]+$/.test(param) || param.length > 64) return t('validation.paramName');
    if (!validValue(rule.value_type, rule.value)) return t('consumers.osc.invalidValue');
    if (rule.reset_value.trim() && !validValue(rule.value_type, rule.reset_value)) return t('consumers.osc.invalidValue');
    if (rule.reset_after_ms < 0) return t('validation.number', { field: t('consumers.osc.resetAfter') });
    return null;
  }

  function saveRule(): void {
    const error = validateRule(draft);
    if (error) {
      notify('error', error);
      return;
    }
    const normalized: OSCRule = {
      ...draft,
      name: draft.name.trim() || draft.param.trim(),
      param: draft.param.trim()
    };
    const existing = config.consumers.osc.rules.some((rule) => rule.id === normalized.id);
    if (existing) {
      config.consumers.osc.rules = config.consumers.osc.rules.map((rule) => (rule.id === normalized.id ? normalized : rule));
      notify('info', t('consumers.osc.ruleUpdated'));
    } else {
      config.consumers.osc.rules = [...config.consumers.osc.rules, normalized];
      notify('info', t('consumers.osc.ruleAdded'));
    }
    ruleOpen = false;
  }

  function askDeleteRule(rule: OSCRule): void {
    deleteTarget = { ...rule };
    deleteOpen = true;
    ruleOpen = false;
  }

  function deleteRule(scope: RuleScope, id: string, message: string): void {
    const action = takeRuleForUndo(config, scope, id);
    if (action) notify('info', message, { localUndo: action });
  }

  function confirmDeleteRule(): void {
    if (!deleteTarget) return;
    const id = deleteTarget.id;
    deleteOpen = false;
    deleteTarget = null;
    deleteRule('osc', id, t('consumers.osc.ruleDeleted'));
  }

  function startRuleDrag(event: DragEvent, id: string, scope: RuleScope): void {
    draggingRuleId = id;
    dragScope = scope;
    dragTargetIndex = -1;
    if (event.dataTransfer) {
      dragGhost ??= new Image();
      dragGhost.src = 'data:image/gif;base64,R0lGODlhAQABAIAAAAAAAP///ywAAAAAAQABAAACAUwAOw==';
      event.dataTransfer.setDragImage(dragGhost, 0, 0);
      event.dataTransfer.effectAllowed = 'move';
      event.dataTransfer.setData('text/plain', id);
    }
  }

  function endRuleDrag(): void {
    draggingRuleId = '';
    dragTargetIndex = -1;
  }

  function ruleOrderKey(scope: RuleScope, id: string): string {
    return `${scope}:${id}`;
  }

  function startOrderEdit(scope: RuleScope, id: string, index: number): void {
    orderEditKey = ruleOrderKey(scope, id);
    orderDraft = String(index + 1);
  }

  function cancelOrderEdit(): void {
    orderEditKey = '';
    orderDraft = '';
  }

  function focusOrderInput(node: HTMLInputElement): void {
    node.focus();
    node.select();
  }

  function commitOrderEdit(scope: RuleScope, id: string): void {
    if (orderEditKey !== ruleOrderKey(scope, id)) return;
    const text = orderDraft.trim();
    cancelOrderEdit();
    const value = text === '' ? Number.NaN : Number(text);
    if (!Number.isFinite(value)) return;
    // The UI numbers rules from 1 while the array is zero-based. Values below 1
    // clamp to the first slot and values past the list clamp to the last one;
    // a fractional input is truncated before the 1-based shift.
    const target = Math.trunc(value) - 1;
    if (scope === 'osc') {
      config.consumers.osc.rules = moveItemToPosition(config.consumers.osc.rules, id, target);
    } else if (scope === 'webhook') {
      config.consumers.webhook.rules = moveItemToPosition(config.consumers.webhook.rules, id, target);
    } else {
      config.consumers.web.highlight.rules = moveItemToPosition(config.consumers.web.highlight.rules, id, target);
    }
  }

  function activeDragRulesEl(): HTMLDivElement | undefined {
    if (dragScope === 'osc') return oscRulesEl;
    if (dragScope === 'webhook') return webhookRulesEl;
    return highlightRulesEl;
  }

  function activeDragRuleCount(): number {
    if (dragScope === 'osc') return config.consumers.osc.rules.length;
    if (dragScope === 'webhook') return config.consumers.webhook.rules.length;
    return config.consumers.web.highlight.rules.length;
  }

  function updateDragTarget(clientX: number, clientY: number): void {
    const list = activeDragRulesEl();
    const count = activeDragRuleCount();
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
    const cards = Array.from(list.querySelectorAll<HTMLElement>('[role="listitem"]'));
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
    if (event.dataTransfer) event.dataTransfer.dropEffect = 'move';
    updateDragTarget(event.clientX, event.clientY);
  }

  function onWindowDragOver(event: DragEvent): void {
    if (!draggingRuleId) return;
    const list = activeDragRulesEl();
    if (list && event.target instanceof Node && list.contains(event.target)) return;
    event.preventDefault();
    if (event.dataTransfer) event.dataTransfer.dropEffect = 'move';
    updateDragTarget(event.clientX, event.clientY);
  }

  function dropActiveRule(): void {
    if (dragScope === 'osc') dropOSCRule();
    else if (dragScope === 'webhook') dropWebhookRule();
    else dropHighlightRule();
  }

  function onWindowDrop(event: DragEvent): void {
    if (!draggingRuleId) return;
    const list = activeDragRulesEl();
    if (list && event.target instanceof Node && list.contains(event.target)) return;
    event.preventDefault();
    updateDragTarget(event.clientX, event.clientY);
    dropActiveRule();
  }

  function dropOSCRule(): void {
    if (!draggingRuleId || dragTargetIndex < 0) return;
    config.consumers.osc.rules = moveItemToIndex(config.consumers.osc.rules, draggingRuleId, dragTargetIndex);
    endRuleDrag();
  }

  function dropHighlightRule(): void {
    if (!draggingRuleId || dragTargetIndex < 0) return;
    config.consumers.web.highlight.rules = moveItemToIndex(
      config.consumers.web.highlight.rules,
      draggingRuleId,
      dragTargetIndex
    );
    endRuleDrag();
  }

  function dropWebhookRule(): void {
    if (!draggingRuleId || dragTargetIndex < 0) return;
    config.consumers.webhook.rules = moveItemToIndex(
      config.consumers.webhook.rules,
      draggingRuleId,
      dragTargetIndex
    );
    endRuleDrag();
  }

  function nextHighlightID(): string {
    const suffix = typeof crypto !== 'undefined' && 'randomUUID' in crypto ? crypto.randomUUID().slice(0, 8) : String(Date.now());
    return `highlight-${suffix}`;
  }

  function blankHighlightRule(): WebHighlightRule {
    return {
      id: nextHighlightID(),
      name: t('consumers.web.highlightTitle'),
      enabled: true,
      platforms: [...PLATFORMS],
      kind: 'gift',
      mapping_id: '',
      mapping_name: '',
      content_regex: '',
      min_amount: 0,
      max_amount: 0
    };
  }

  function openNewHighlight(): void {
    highlightDraft = blankHighlightRule();
    editingHighlight = false;
    highlightOpen = true;
  }

  function openEditHighlight(rule: WebHighlightRule): void {
    highlightDraft = {
      ...rule,
      platforms: rule.platforms.length > 0 ? [...rule.platforms] : [...PLATFORMS],
      content_regex: rule.content_regex ?? ''
    };
    editingHighlight = true;
    highlightOpen = true;
  }

  function validateHighlightRule(rule: WebHighlightRule): string | null {
    const matchError = validateMatchFields(rule);
    return matchError ? matchErrorText(matchError) : null;
  }

  function saveHighlight(): void {
    const error = validateHighlightRule(highlightDraft);
    if (error) {
      notify('error', error);
      return;
    }
    const fallbackName = highlightDraft.kind ? t(`kind.${highlightDraft.kind}`) : t('consumers.web.highlightTitle');
    const normalized: WebHighlightRule = {
      ...highlightDraft,
      name: highlightDraft.name.trim() || fallbackName,
      platforms: [...highlightDraft.platforms],
      content_regex: contentRegexApplies(highlightDraft.kind) ? highlightDraft.content_regex : ''
    };
    const existing = config.consumers.web.highlight.rules.some((rule) => rule.id === normalized.id);
    if (existing) {
      config.consumers.web.highlight.rules = config.consumers.web.highlight.rules.map((rule) =>
        rule.id === normalized.id ? normalized : rule
      );
      notify('info', t('consumers.web.highlightUpdated'));
    } else {
      config.consumers.web.highlight.rules = [...config.consumers.web.highlight.rules, normalized];
      notify('info', t('consumers.web.highlightAdded'));
    }
    highlightOpen = false;
  }

  function copyHighlightRule(rule: WebHighlightRule): void {
    const copy: WebHighlightRule = {
      ...rule,
      id: nextHighlightID(),
      name: t('consumers.web.highlightRuleCopyName', { name: highlightRuleName(rule) }),
      platforms: [...rule.platforms],
      content_regex: rule.content_regex ?? ''
    };
    config.consumers.web.highlight.rules = [...config.consumers.web.highlight.rules, copy];
    highlightDraft = copy;
    editingHighlight = true;
    highlightOpen = true;
    notify('info', t('consumers.web.highlightRuleCopied'));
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
    deleteRule('highlight', id, t('consumers.web.highlightDeleted'));
  }

  function highlightRuleName(rule: WebHighlightRule): string {
    return rule.name.trim() || (rule.kind ? t(`kind.${rule.kind}`) : t('consumers.web.highlightTitle'));
  }

  function nextWebhookID(): string {
    const suffix = typeof crypto !== 'undefined' && 'randomUUID' in crypto ? crypto.randomUUID().slice(0, 8) : String(Date.now());
    return `webhook-${suffix}`;
  }

  function blankWebhookRule(): WebhookRule {
    return {
      id: nextWebhookID(),
      name: t('consumers.webhook.defaultRuleName'),
      enabled: true,
      platforms: [...PLATFORMS],
      kind: 'gift',
      mapping_id: '',
      mapping_name: '',
      content_regex: '',
      min_amount: 0,
      max_amount: 0,
      url: ''
    };
  }

  function openNewWebhook(): void {
    webhookDraft = blankWebhookRule();
    editingWebhook = false;
    webhookOpen = true;
  }

  function openEditWebhook(rule: WebhookRule): void {
    webhookDraft = {
      ...rule,
      platforms: rule.platforms.length > 0 ? [...rule.platforms] : [...PLATFORMS],
      kind: rule.kind || 'gift',
      content_regex: rule.content_regex ?? '',
      url: rule.url ?? ''
    };
    editingWebhook = true;
    webhookOpen = true;
  }

  function validWebhookURL(value: string): boolean {
    try {
      const parsed = new URL(value.trim());
      return parsed.protocol === 'http:' || parsed.protocol === 'https:';
    } catch {
      return false;
    }
  }

  function validateWebhookRule(rule: WebhookRule): string | null {
    const matchError = validateMatchFields(rule);
    if (matchError) return matchErrorText(matchError);
    if (!rule.url.trim()) return t('consumers.webhook.urlRequired');
    if (!validWebhookURL(rule.url)) return t('consumers.webhook.urlInvalid');
    return null;
  }

  function saveWebhook(): void {
    const error = validateWebhookRule(webhookDraft);
    if (error) {
      notify('error', error);
      return;
    }
    const fallbackName = webhookDraft.kind ? t(`kind.${webhookDraft.kind}`) : t('consumers.webhook.defaultRuleName');
    const normalized: WebhookRule = {
      ...webhookDraft,
      name: webhookDraft.name.trim() || fallbackName,
      platforms: [...webhookDraft.platforms],
      content_regex: contentRegexApplies(webhookDraft.kind) ? webhookDraft.content_regex : '',
      url: webhookDraft.url.trim()
    };
    const existing = config.consumers.webhook.rules.some((rule) => rule.id === normalized.id);
    if (existing) {
      config.consumers.webhook.rules = config.consumers.webhook.rules.map((rule) =>
        rule.id === normalized.id ? normalized : rule
      );
      notify('info', t('consumers.webhook.ruleUpdated'));
    } else {
      config.consumers.webhook.rules = [...config.consumers.webhook.rules, normalized];
      notify('info', t('consumers.webhook.ruleAdded'));
    }
    webhookOpen = false;
  }

  function copyWebhookRule(rule: WebhookRule): void {
    const copy: WebhookRule = {
      ...rule,
      id: nextWebhookID(),
      name: t('consumers.webhook.ruleCopyName', { name: webhookRuleName(rule) }),
      platforms: [...rule.platforms],
      content_regex: rule.content_regex ?? ''
    };
    config.consumers.webhook.rules = [...config.consumers.webhook.rules, copy];
    webhookDraft = copy;
    editingWebhook = true;
    webhookOpen = true;
    notify('info', t('consumers.webhook.ruleCopied'));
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
    deleteRule('webhook', id, t('consumers.webhook.ruleDeleted'));
  }

  function webhookRuleName(rule: WebhookRule): string {
    return rule.name.trim() || (rule.kind ? t(`kind.${rule.kind}`) : t('consumers.webhook.unnamedRule'));
  }

  async function testWebhookRule(rule: WebhookRule): Promise<void> {
    if (dirty) {
      notify('error', t('consumers.webhook.testNeedsSave'));
      return;
    }
    testingWebhook = rule.id;
    try {
      await api.testWebhook(rule);
      notify('success', t('consumers.webhook.testSent'));
    } catch (error) {
      notify('error', t('consumers.webhook.testFailedDetail', { message: error instanceof Error ? error.message : String(error) }));
    } finally {
      testingWebhook = '';
    }
  }

  const overlayURL = $derived.by(() => {
    const url = new URL('/overlay', window.location.origin);
    if (linkHideHighlight) url.searchParams.set('hide_highlight', '1');
    if (linkHidePresent) url.searchParams.set('hide_present', '1');
    if (linkShowInfo) url.searchParams.set('show_info', '1');
    return url.toString();
  });

  async function copyOverlayLink(): Promise<void> {
    try {
      await navigator.clipboard.writeText(overlayURL);
      linkCopied = true;
      notify('success', t('consumers.web.linkCopySuccess'));
      window.clearTimeout(linkCopyTimer);
      linkCopyTimer = window.setTimeout(() => (linkCopied = false), 2000);
    } catch {
      notify('error', t('consumers.web.linkCopyFailed'));
    }
  }

  async function testRule(rule: OSCRule): Promise<void> {
    if (dirty) {
      notify('error', t('consumers.osc.testNeedsSave'));
      return;
    }
    testingRule = rule.id;
    try {
      await api.testOSC(rule);
      notify('success', t('consumers.osc.testSent'));
    } catch (error) {
      notify('error', `${t('consumers.osc.testFailed')}：${error instanceof Error ? error.message : String(error)}`);
    } finally {
      testingRule = '';
    }
  }

  function toggleFilter(platform: Platform, kind: Kind, checked: boolean): void {
    const current = config.consumers.web.filters[platform];
    config.consumers.web.filters[platform] = { ...current, [kind]: checked };
  }

  function typeLabel(type: string): string {
    if (type === 'int') return t('consumers.osc.valueTypeShortInt');
    if (type === 'float') return t('consumers.osc.valueTypeShortFloat');
    return t('consumers.osc.valueTypeShortBool');
  }

  function mappingByID(id: string): Mapping | undefined {
    return mappings.find((mapping) => mapping.id === id);
  }

  function scopeLabel(values: string[], allValues: readonly string[], allLabel: string): string {
    if (values.length === 0 || allValues.every((value) => values.includes(value))) return allLabel;
    return values.map((value) => t(`platform.${value}`)).join('、');
  }

  function ruleFilter(rule: MatchRuleFields): string {
    const platform = scopeLabel(rule.platforms, PLATFORMS, t('rule.platformAny'));
    const kind = rule.kind ? t(`kind.${rule.kind}`) : t('rule.kindAny');
    return `${platform} · ${kind}`;
  }

  function amountLabel(rule: MatchRuleFields): string {
    if (rule.min_amount <= 0 && rule.max_amount <= 0) return t('rule.amountAny');
    if (rule.max_amount <= 0) return t('rule.amountMinOnly', { min: rule.min_amount });
    if (rule.min_amount <= 0) return t('rule.amountMaxOnly', { max: rule.max_amount });
    return t('rule.amountRange', { min: rule.min_amount, max: rule.max_amount });
  }

  function oscAddress(rule: OSCRule): string {
    const prefix = config.consumers.osc.address_prefix.endsWith('/')
      ? config.consumers.osc.address_prefix
      : `${config.consumers.osc.address_prefix}/`;
    return `${prefix}${rule.param.replace(/^\/+/, '')}`;
  }

  async function loadMappings(): Promise<void> {
    try {
      const response = await api.mappings({ limit: 300 });
      mappings = response.items;
    } catch {
      mappings = [];
    }
  }

  let loadedRevision = -1;
  $effect(() => {
    const revision = mappingsRevision;
    if (revision === loadedRevision) return;
    loadedRevision = revision;
    untrack(() => void loadMappings());
  });

  onDestroy(() => window.clearTimeout(linkCopyTimer));
</script>

{#snippet ruleDropPlaceholder()}
  <div
    class="h-14 rounded-lg border-2 border-dashed border-primary/40 bg-primary/5"
    data-rule-drop-placeholder
    transition:fade={{ duration: 120 }}
    aria-hidden="true"
  ></div>
{/snippet}

{#snippet ruleHandle(scope: RuleScope, id: string, index: number, name: string)}
  <div class="flex shrink-0 flex-col items-center justify-between gap-1 self-stretch">
    <button
      type="button"
      class="mt-0.5 flex size-8 shrink-0 cursor-grab items-center justify-center rounded-md text-muted-foreground hover:bg-accent hover:text-foreground active:cursor-grabbing"
      draggable="true"
      ondragstart={(event) => startRuleDrag(event, id, scope)}
      ondragend={endRuleDrag}
      aria-label={t('common.dragRuleAria', { name })}
      title={t('common.dragRule')}
    >
      <GripVertical class="size-4" />
    </button>
    {#if orderEditKey === ruleOrderKey(scope, id)}
      <input
        class="h-6 w-10 shrink-0 rounded-md border border-input bg-background px-1 text-center text-xs tabular-nums outline-none focus-visible:border-ring focus-visible:ring-[3px] focus-visible:ring-ring/50"
        type="text"
        inputmode="numeric"
        autocomplete="off"
        bind:value={orderDraft}
        use:focusOrderInput
        aria-label={t('common.ruleOrderInputAria', { name })}
        onblur={() => commitOrderEdit(scope, id)}
        onkeydown={(event) => {
          if (event.key === 'Enter') {
            event.preventDefault();
            (event.currentTarget as HTMLInputElement).blur();
          } else if (event.key === 'Escape') {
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
        title={t('common.ruleOrderEdit')}
        aria-label={t('common.ruleOrderEditAria', { name })}
        onclick={() => startOrderEdit(scope, id, index)}
      >
        {index + 1}
      </button>
    {/if}
  </div>
{/snippet}

<div class="space-y-5">
  <Tabs bind:value={sectionTab} class="gap-4">
    <TabsList variant="line" class="w-full justify-start overflow-x-auto overflow-y-hidden border-b pb-[5px] [scrollbar-width:none] [&::-webkit-scrollbar]:hidden">
      <TabsTrigger value="web" class="flex-none gap-2 px-3">
        <MessagesSquare class="size-3.5" />
        {t('consumers.web.title')}
        <span class={cn('size-2 rounded-full', liveState?.web.enabled ? 'bg-[var(--success)]' : 'bg-muted-foreground/40')} role="img" aria-label={liveState?.web.enabled ? t('common.enabled') : t('status.disabled')} title={liveState?.web.enabled ? t('common.enabled') : t('status.disabled')}></span>
      </TabsTrigger>
      <TabsTrigger value="vrchat" class="flex-none gap-2 px-3">
        <Gamepad2 class="size-3.5" />
        {t('consumers.osc.title')}
        <span class={cn('size-2 rounded-full', liveState?.osc.enabled ? 'bg-[var(--success)]' : 'bg-muted-foreground/40')} role="img" aria-label={liveState?.osc.enabled ? t('common.enabled') : t('status.disabled')} title={liveState?.osc.enabled ? t('common.enabled') : t('status.disabled')}></span>
      </TabsTrigger>
      <TabsTrigger value="webhook" class="flex-none gap-2 px-3">
        <Webhook class="size-3.5" />
        {t('consumers.webhook.title')}
        <span class={cn('size-2 rounded-full', liveState?.webhook.enabled ? 'bg-[var(--success)]' : 'bg-muted-foreground/40')} role="img" aria-label={liveState?.webhook.enabled ? t('common.enabled') : t('status.disabled')} title={liveState?.webhook.enabled ? t('common.enabled') : t('status.disabled')}></span>
      </TabsTrigger>
    </TabsList>

    <TabsContent value="web">
      <Card>
        <CardHeader>
          <div class="space-y-1">
            <div class="flex items-center gap-4">
              <CardTitle>{t('consumers.web.title')}</CardTitle>
              <Switch bind:checked={config.consumers.web.enabled} aria-label={t('consumers.web.enabled')} />
            </div>
            <CardDescription>{t('consumers.web.description')}</CardDescription>
          </div>
        </CardHeader>
        <CardContent class="space-y-5">
          <div class="space-y-4 rounded-lg border p-4">
            <div class="grid gap-3 sm:grid-cols-[1fr_320px] sm:items-center">
              <div>
                <p class="text-sm font-medium">{t('consumers.web.themeTitle')}</p>
                <p class="mt-0.5 text-xs text-muted-foreground">{t('consumers.web.themeHint')}</p>
              </div>
              <ThemeSelect bind:value={config.consumers.web.theme} label={t('consumers.web.themeTitle')} />
            </div>

            <div class="grid gap-4 sm:grid-cols-2">
              <div class="space-y-3">
                <div class="space-y-2">
                  <Label for="web-max">{t('consumers.web.maxMessages')}</Label>
                  <Input
                    id="web-max"
                    type="number"
                    min="1"
                    max="1000"
                    step="1"
                    bind:value={config.consumers.web.max_messages}
                    onblur={() => {
                      const value = config.consumers.web.max_messages;
                      if (Number.isFinite(value)) config.consumers.web.max_messages = Math.trunc(value);
                    }}
                  />
                  <p class="text-xs text-muted-foreground">{t('consumers.web.maxMessagesHint')}</p>
                </div>
                <div class="space-y-2">
                  <Label for="web-font">{t('consumers.web.fontSize')}</Label>
                  <Input
                    id="web-font"
                    type="number"
                    min="1"
                    max="64"
                    step="1"
                    bind:value={config.consumers.web.font_size}
                    onblur={() => {
                      const value = config.consumers.web.font_size;
                      if (Number.isFinite(value)) config.consumers.web.font_size = Math.trunc(value);
                    }}
                  />
                  <p class="text-xs text-muted-foreground">{t('consumers.web.fontSizeHint')}</p>
                </div>
                <div class="flex items-center gap-4">
                  <span class="text-sm">{t('consumers.web.animation')}</span>
                  <Switch bind:checked={config.consumers.web.animation} aria-label={t('consumers.web.animation')} />
                </div>
                <div class="flex items-center gap-4">
                  <span class="text-sm">{t('consumers.web.compact')}</span>
                  <Switch bind:checked={config.consumers.web.compact} aria-label={t('consumers.web.compact')} />
                </div>
              </div>
              <div class="space-y-3">
                <div class="flex items-center gap-4">
                  <span class="text-sm">{t('consumers.web.showPresent')}</span>
                  <Switch bind:checked={config.consumers.web.show_present} aria-label={t('consumers.web.showPresent')} />
                </div>
                <div class="space-y-2">
                  <Label for="web-present-ttl">{t('consumers.web.presentTtl')}</Label>
                  <Input
                    id="web-present-ttl"
                    type="number"
                    min="1"
                    max="86400"
                    step="1"
                    bind:value={config.consumers.web.present_ttl_seconds}
                    onblur={() => {
                      const value = config.consumers.web.present_ttl_seconds;
                      if (Number.isFinite(value)) config.consumers.web.present_ttl_seconds = Math.trunc(value);
                    }}
                  />
                  <p class="text-xs text-muted-foreground">{t('consumers.web.presentTtlHint')}</p>
                </div>
                <div class="space-y-2">
                  <Label for="web-present-limit">{t('consumers.web.presentLimit')}</Label>
                  <Input
                    id="web-present-limit"
                    type="number"
                    min="1"
                    max="1000"
                    step="1"
                    bind:value={config.consumers.web.present_limit}
                    onblur={() => {
                      const value = config.consumers.web.present_limit;
                      if (Number.isFinite(value)) config.consumers.web.present_limit = Math.trunc(value);
                    }}
                  />
                  <p class="text-xs text-muted-foreground">{t('consumers.web.presentLimitHint')}</p>
                </div>
              </div>
            </div>
          </div>

          <div class="space-y-3 rounded-lg border p-3">
            <div class="flex flex-wrap items-center justify-between gap-3">
              <div class="min-w-0 flex-1 space-y-1.5">
                <p class="text-sm font-medium">{t('consumers.web.linkTitle')}</p>
                <code class="block break-all font-mono text-[11px] text-muted-foreground">{overlayURL}</code>
              </div>
              <Button variant="outline" size="sm" class="shrink-0" onclick={() => void copyOverlayLink()}>
                {#if linkCopied}<Check class="size-3.5" />{:else}<Copy class="size-3.5" />{/if}
                {linkCopied ? t('consumers.web.linkCopied') : t('consumers.web.copyLink')}
              </Button>
            </div>
            <div class="space-y-1.5">
              <div class="flex flex-wrap items-center gap-2">
                <Button
                  type="button"
                  size="sm"
                  variant={linkHideHighlight ? 'default' : 'outline'}
                  class="h-7 rounded-full px-3 text-xs"
                  aria-pressed={linkHideHighlight}
                  onclick={() => (linkHideHighlight = !linkHideHighlight)}
                >
                  {t('consumers.web.linkHideHighlight')}
                </Button>
                <Button
                  type="button"
                  size="sm"
                  variant={linkHidePresent ? 'default' : 'outline'}
                  class="h-7 rounded-full px-3 text-xs"
                  aria-pressed={linkHidePresent}
                  onclick={() => (linkHidePresent = !linkHidePresent)}
                >
                  {t('consumers.web.linkHidePresent')}
                </Button>
                <Button
                  type="button"
                  size="sm"
                  variant={linkShowInfo ? 'default' : 'outline'}
                  class="h-7 rounded-full px-3 text-xs"
                  aria-pressed={linkShowInfo}
                  onclick={() => (linkShowInfo = !linkShowInfo)}
                >
                  {t('consumers.web.linkShowInfo')}
                </Button>
              </div>
              <p class="text-xs text-muted-foreground">{t('consumers.web.linkOptionsHint')}</p>
            </div>
          </div>

          <div class="rounded-lg border p-4">
            <div class="mb-3">
              <p class="text-sm font-medium">{t('consumers.web.filtersTitle')}</p>
              <p class="mt-1 text-xs text-muted-foreground">{t('consumers.web.filtersDescription')}</p>
            </div>
            <div class="overflow-x-auto">
              <div class="min-w-[640px]">
                <div class="grid grid-cols-[100px_repeat(6,minmax(0,1fr))] items-end gap-2 border-b pb-2">
                  <span></span>
                  {#each KINDS as item}
                    <span class="px-1 text-center text-xs text-muted-foreground">{t(`kind.${item}`)}</span>
                  {/each}
                </div>
                {#each PLATFORMS as platform}
                  <div class="grid grid-cols-[100px_repeat(6,minmax(0,1fr))] items-center gap-2 border-b py-2 last:border-b-0">
                    <span class="text-sm">{t(`platform.${platform}`)}</span>
                    {#each KINDS as item}
                      <div class="flex justify-center">
                        <Switch
                          checked={config.consumers.web.filters[platform]?.[item] ?? false}
                          onCheckedChange={(checked) => toggleFilter(platform, item, checked)}
                          aria-label={t('consumers.web.filterAria', { platform: t(`platform.${platform}`), kind: t(`kind.${item}`) })}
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
                <p class="text-sm font-medium">{t('consumers.web.highlightTitle')}</p>
                <p class="mt-1 max-w-2xl text-xs text-muted-foreground">{t('consumers.web.highlightDescription')}</p>
              </div>
              <div class="flex flex-wrap items-center gap-2">
                <Badge variant="outline">{t('consumers.web.highlightCount', { count: highlightRules.length })}</Badge>
                <ImportExportDialog scope="rule:highlight" {config} {liveState} {dirty} {notify} onImported={onImported} />
                <Button size="sm" variant="outline" onclick={openNewHighlight}>
                  <Plus class="size-3.5" />
                  {t('consumers.web.highlightAdd')}
                </Button>
              </div>
            </div>

            <div class="mt-4 grid gap-3 sm:grid-cols-2">
              <div class="rounded-lg border p-3">
                <div class="flex items-center justify-between gap-4">
                  <div>
                    <p class="text-sm font-medium">{t('consumers.web.highlightEnabled')}</p>
                    <p class="mt-0.5 text-xs text-muted-foreground">{t('consumers.web.highlightEnabledHint')}</p>
                  </div>
                  <Switch bind:checked={config.consumers.web.highlight.enabled} aria-label={t('consumers.web.highlightEnabled')} />
                </div>
              </div>
              <div class="rounded-lg border p-3">
                <div class="flex items-center justify-between gap-4">
                  <div>
                    <Label for="web-highlight-history">{t('consumers.web.highlightHistory')}</Label>
                    <p class="mt-1.5 text-xs text-muted-foreground">{t('consumers.web.highlightHistoryHint')}</p>
                  </div>
                  <Input
                    id="web-highlight-history"
                    class="h-8 w-20 shrink-0"
                    type="number"
                    min="1"
                    max="50"
                    step="1"
                    bind:value={config.consumers.web.highlight.history}
                    onblur={() => {
                      const value = config.consumers.web.highlight.history;
                      if (Number.isFinite(value)) {
                        config.consumers.web.highlight.history = Math.min(50, Math.max(1, Math.trunc(value)));
                      }
                    }}
                  />
                </div>
              </div>
            </div>

            <div class="mt-4">
              {#if highlightRules.length === 0}
                <div class="rounded-lg border border-dashed px-6 py-8 text-center text-sm text-muted-foreground">
                  {t('consumers.web.highlightEmpty')}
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
                      class={cn('space-y-2', draggingRuleId === rule.id && 'h-0 overflow-hidden')}
                      animate:flip={{ duration: 160 }}
                    >
                      {#if dragTargetIndex === index}{@render ruleDropPlaceholder()}{/if}
                      <div
                        role="listitem"
                        class={cn(
                          'rounded-lg border p-3',
                          !rule.enabled && 'opacity-60'
                        )}
                      >
                      <div class="flex flex-wrap items-start justify-between gap-3">
                        <div class="flex min-w-0 flex-1 items-start gap-2">
                          {@render ruleHandle('highlight', rule.id, index, highlightRuleName(rule))}
                          <div class="min-w-0 flex-1">
                          <div class="flex flex-wrap items-center gap-2">
                            <span class="text-sm font-medium">{highlightRuleName(rule)}</span>
                            <Badge
                              variant={rule.enabled ? 'secondary' : 'outline'}
                              class={rule.enabled ? 'border-success/30 bg-success/10 text-success' : ''}
                            >
                              {rule.enabled ? t('common.enabled') : t('consumers.web.highlightRuleDisabled')}
                            </Badge>
                          </div>
                          <div class="mt-1.5 flex flex-wrap items-center gap-x-2 gap-y-1 text-xs text-muted-foreground">
                            <span>{ruleFilter(rule)}</span>
                            <span>·</span>
                            <span>{amountLabel(rule)}</span>
                            {#if rule.content_regex}
                              <span>·</span>
                              <span class="max-w-48 truncate font-mono" title={rule.content_regex}>/{rule.content_regex}/</span>
                            {/if}
                            {#if rule.mapping_name || rule.mapping_id}
                              <span>·</span>
                              <span class="truncate">{t('rule.mappingSummary', { name: rule.mapping_name || mappingByID(rule.mapping_id)?.name || rule.mapping_id })}</span>
                            {/if}
                          </div>
                          </div>
                        </div>
                        <div class="flex shrink-0 items-center gap-1">
                          <Button
                            variant="ghost"
                            size="icon-sm"
                            onclick={() => copyHighlightRule(rule)}
                            aria-label={t('consumers.web.highlightCopyAria', { name: highlightRuleName(rule) })}
                          >
                            <Copy class="size-3.5" />
                          </Button>
                          <Button
                            variant="ghost"
                            size="icon-sm"
                            onclick={() => openEditHighlight(rule)}
                            aria-label={t('consumers.web.highlightEditAria', { name: highlightRuleName(rule) })}
                          >
                            <Pencil class="size-3.5" />
                          </Button>
                          <Button
                            variant="ghost"
                            size="icon-sm"
                            class="text-muted-foreground hover:text-destructive"
                            onclick={() => askDeleteHighlight(rule)}
                            aria-label={t('consumers.web.highlightDeleteAria', { name: highlightRuleName(rule) })}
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
            <p class="mt-3 text-xs text-muted-foreground">{t('consumers.web.highlightSaveHint')} {t('common.ruleOrderHint')}</p>
          </div>

          <div class="rounded-lg border p-4">
            <div class="flex flex-wrap items-start justify-between gap-3">
              <div class="min-w-0">
                <Label for="web-css-override" class="text-sm font-medium">{t('consumers.web.cssOverrideTitle')}</Label>
                <p class="mt-1 max-w-2xl text-xs text-muted-foreground">{t('consumers.web.cssOverrideDescription')}</p>
              </div>
              <Badge variant={cssOverrideActive ? 'secondary' : 'outline'}>
                {cssOverrideActive ? t('consumers.web.cssOverrideOn') : t('consumers.web.cssOverrideOff')}
              </Badge>
            </div>
            <Textarea
              id="web-css-override"
              class="mt-3 min-h-40 font-mono text-xs leading-relaxed"
              spellcheck="false"
              placeholder={t('consumers.web.cssOverridePlaceholder')}
              bind:value={config.consumers.web.css_override}
              aria-label={t('consumers.web.cssOverrideTitle')}
              aria-describedby="web-css-override-hint"
            />
            <p id="web-css-override-hint" class="mt-2 text-xs text-muted-foreground">
              <a
                class="inline-flex items-center gap-0.5 font-medium text-foreground underline decoration-border underline-offset-2 hover:decoration-foreground"
                href={`${projectURL}/blob/main/docs/dev/overlay-css.md`}
                target="_blank"
                rel="noreferrer"
              >{t('consumers.web.cssOverrideHint')}<ExternalLink class="size-3" /></a>
            </p>
          </div>
        </CardContent>
      </Card>
    </TabsContent>

    <TabsContent value="vrchat">
      <Card>
        <CardHeader>
          <div class="space-y-1">
            <div class="flex items-center gap-4">
              <CardTitle>{t('consumers.osc.title')}</CardTitle>
              <Switch bind:checked={config.consumers.osc.enabled} aria-label={t('consumers.osc.enabled')} />
            </div>
            <CardDescription>{t('consumers.osc.description')}</CardDescription>
          </div>
        </CardHeader>
        <CardContent class="space-y-5">
          <div class="flex flex-wrap items-center gap-x-2 gap-y-1 rounded-lg border bg-muted/40 px-3 py-2 text-xs text-muted-foreground">
            <Badge variant={liveState?.osc.enabled ? 'secondary' : 'outline'}>
              {liveState?.osc.enabled ? t('common.enabled') : t('status.disabled')}
            </Badge>
            <span class="font-mono">{oscStatus?.target || `${config.consumers.osc.host}:${config.consumers.osc.port}`}</span>
            <span>·</span>
            <span>{t('consumers.osc.sentStatus', { count: oscStatus?.sent ?? 0 })}</span>
          </div>

          <div class="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
            <div class="space-y-2">
              <Label for="osc-host">{t('consumers.osc.host')}</Label>
              <Input id="osc-host" bind:value={config.consumers.osc.host} />
              <p class="text-xs text-muted-foreground">{t('consumers.osc.hostHint')}</p>
            </div>
            <div class="space-y-2">
              <Label for="osc-port">{t('consumers.osc.port')}</Label>
              <Input
                id="osc-port"
                type="number"
                min="1"
                max="65535"
                step="1"
                bind:value={config.consumers.osc.port}
                onblur={() => {
                  const value = config.consumers.osc.port;
                  if (Number.isFinite(value)) config.consumers.osc.port = Math.trunc(value);
                }}
              />
              <p class="text-xs text-muted-foreground">{t('consumers.osc.portHint')}</p>
            </div>
            <div class="space-y-2 sm:col-span-2">
              <Label for="osc-prefix">{t('consumers.osc.prefix')}</Label>
              <Input id="osc-prefix" bind:value={config.consumers.osc.address_prefix} class="font-mono" />
              <p class="text-xs text-muted-foreground">{t('consumers.osc.prefixHint')}</p>
            </div>
          </div>

          {#if oscStatus?.last_error}
            <p class="rounded-lg border border-destructive/30 px-3 py-2 text-xs text-destructive">
              {t('consumers.osc.lastError', { message: oscStatus.last_error })}
            </p>
          {/if}

          <div class="space-y-3">
            <div class="flex flex-wrap items-start justify-between gap-3">
              <div>
                <p class="text-sm font-medium">{t('consumers.osc.rulesTitle')}</p>
                <p class="mt-1 text-xs text-muted-foreground">{t('consumers.osc.rulesDescription')}</p>
              </div>
              <div class="flex flex-wrap items-center gap-2">
                <Badge variant="outline">{t('consumers.osc.totalRules', { count: rules.length })}</Badge>
                <ImportExportDialog scope="rule:osc" {config} {liveState} {dirty} {notify} onImported={onImported} />
                <Button size="sm" variant="outline" onclick={openNewRule}>
                  <Plus class="size-3.5" />
                  {t('consumers.osc.addRule')}
                </Button>
              </div>
            </div>

            {#if rules.length === 0}
              <div class="rounded-lg border border-dashed px-6 py-10 text-center text-sm text-muted-foreground">
                {t('consumers.osc.empty')}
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
                    class={cn('space-y-2', draggingRuleId === rule.id && 'h-0 overflow-hidden')}
                    animate:flip={{ duration: 160 }}
                  >
                    {#if dragTargetIndex === index}{@render ruleDropPlaceholder()}{/if}
                    <div
                      role="listitem"
                      class={cn(
                        'rounded-lg border p-3',
                        !rule.enabled && 'opacity-60'
                      )}
                    >
                    <div class="flex flex-wrap items-start justify-between gap-3">
                      <div class="flex min-w-0 flex-1 items-start gap-2">
                        {@render ruleHandle('osc', rule.id, index, rule.name || rule.param)}
                        <div class="min-w-0 flex-1">
                        <div class="flex flex-wrap items-center gap-2">
                          <span class="text-sm font-medium">{rule.name || rule.param}</span>
                          <Badge
                            variant={rule.enabled ? 'secondary' : 'outline'}
                            class={rule.enabled ? 'border-success/30 bg-success/10 text-success' : ''}
                          >
                            {rule.enabled ? t('common.enabled') : t('consumers.osc.ruleDisabled')}
                          </Badge>
                          <Badge variant="secondary">{typeLabel(rule.value_type)}</Badge>
                        </div>
                        <div class="mt-1.5 flex flex-wrap items-center gap-x-2 gap-y-1 text-xs text-muted-foreground">
                          <span>{ruleFilter(rule)}</span>
                          <span>·</span>
                          <span>{amountLabel(rule)}</span>
                          {#if rule.content_regex}
                            <span>·</span>
                            <span class="max-w-48 truncate font-mono" title={rule.content_regex}>/{rule.content_regex}/</span>
                          {/if}
                          {#if rule.reset_after_ms > 0}
                            <span>·</span>
                            <span>{t('consumers.osc.resetValueShort', { ms: rule.reset_after_ms })}</span>
                          {/if}
                          {#if rule.mapping_name || rule.mapping_id}
                            <span>·</span>
                            <span class="truncate">{t('rule.mappingSummary', { name: rule.mapping_name || mappingByID(rule.mapping_id)?.name || rule.mapping_id })}</span>
                          {/if}
                        </div>
                        <p class="mt-1.5 font-mono text-xs text-muted-foreground">{oscAddress(rule)} → {rule.value}</p>
                        </div>
                      </div>
                      <div class="flex shrink-0 items-center gap-1">
                        <Button
                          variant="ghost"
                          size="sm"
                          disabled={dirty || testingRule === rule.id || !rule.enabled}
                          title={dirty ? t('consumers.osc.testNeedsSave') : t('consumers.osc.ruleTest')}
                          onclick={() => void testRule(rule)}
                        >
                          {#if testingRule === rule.id}
                            <LoaderCircle class="size-3.5 animate-spin" />
                          {:else}
                            <Send class="size-3.5" />
                          {/if}
                          {t('consumers.osc.ruleTest')}
                        </Button>
                        <Button
                          variant="ghost"
                          size="icon-sm"
                          onclick={() => copyRule(rule)}
                          aria-label={t('consumers.osc.copyRuleAria', { name: rule.name })}
                        >
                          <Copy class="size-3.5" />
                        </Button>
                        <Button
                          variant="ghost"
                          size="icon-sm"
                          onclick={() => openEditRule(rule)}
                          aria-label={t('consumers.osc.editRuleAria', { name: rule.name })}
                        >
                          <Pencil class="size-3.5" />
                        </Button>
                        <Button
                          variant="ghost"
                          size="icon-sm"
                          class="text-muted-foreground hover:text-destructive"
                          onclick={() => askDeleteRule(rule)}
                          aria-label={t('consumers.osc.deleteRuleAria', { name: rule.name })}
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
            <p class="text-xs text-muted-foreground">{t('rule.saveHint')} {t('common.ruleOrderHint')}</p>
          </div>
        </CardContent>
      </Card>
    </TabsContent>

    <TabsContent value="webhook">
      <Card>
        <CardHeader>
          <div class="space-y-1">
            <div class="flex items-center gap-4">
              <CardTitle>{t('consumers.webhook.title')}</CardTitle>
              <Switch bind:checked={config.consumers.webhook.enabled} aria-label={t('consumers.webhook.enabled')} />
            </div>
            <CardDescription>{t('consumers.webhook.description')}</CardDescription>
          </div>
        </CardHeader>
        <CardContent class="space-y-5">
          <div class="flex flex-wrap items-center gap-x-2 gap-y-1 rounded-lg border bg-muted/40 px-3 py-2 text-xs text-muted-foreground">
            <Badge variant={liveState?.webhook.enabled ? 'secondary' : 'outline'}>
              {liveState?.webhook.enabled ? t('common.enabled') : t('status.disabled')}
            </Badge>
            <span>{t('consumers.webhook.deliveredStatus', { count: webhookStatus?.delivered ?? 0 })}</span>
            <span>·</span>
            <span>{t('consumers.webhook.failedStatus', { count: webhookStatus?.failed ?? 0 })}</span>
            <span>·</span>
            <span>{t('consumers.webhook.queuedStatus', { count: webhookStatus?.queued ?? 0 })}</span>
            {#if (webhookStatus?.dropped ?? 0) > 0}
              <span>·</span>
              <span class="text-destructive">{t('consumers.webhook.droppedStatus', { count: webhookStatus?.dropped ?? 0 })}</span>
            {/if}
          </div>

          <div class="space-y-2 sm:max-w-xs">
            <Label for="webhook-timeout">{t('consumers.webhook.timeout')}</Label>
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
                  config.consumers.webhook.timeout_ms = Math.min(60000, Math.max(100, Math.trunc(value)));
                }
              }}
            />
          </div>
          {#if webhookStatus?.last_error}
            <p class="rounded-lg border border-destructive/30 px-3 py-2 text-xs text-destructive">
              {t('consumers.webhook.lastError', { message: webhookStatus.last_error })}
            </p>
          {/if}

          <div class="space-y-3">
            <div class="flex flex-wrap items-start justify-between gap-3">
              <div>
                <p class="text-sm font-medium">{t('consumers.webhook.rulesTitle')}</p>
                <p class="mt-1 text-xs text-muted-foreground">{t('consumers.webhook.rulesDescription')}</p>
              </div>
              <div class="flex flex-wrap items-center gap-2">
                <Badge variant="outline">{t('consumers.webhook.totalRules', { count: webhookRules.length })}</Badge>
                <ImportExportDialog scope="rule:webhook" {config} {liveState} {dirty} {notify} onImported={onImported} />
                <Button size="sm" variant="outline" onclick={openNewWebhook}>
                  <Plus class="size-3.5" />
                  {t('consumers.webhook.addRule')}
                </Button>
              </div>
            </div>

            {#if webhookRules.length === 0}
              <div class="rounded-lg border border-dashed px-6 py-10 text-center text-sm text-muted-foreground">
                {t('consumers.webhook.empty')}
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
                    class={cn('space-y-2', draggingRuleId === rule.id && 'h-0 overflow-hidden')}
                    animate:flip={{ duration: 160 }}
                  >
                    {#if dragTargetIndex === index}{@render ruleDropPlaceholder()}{/if}
                    <div
                      role="listitem"
                      class={cn(
                        'rounded-lg border p-3',
                        !rule.enabled && 'opacity-60'
                      )}
                    >
                    <div class="flex flex-wrap items-start justify-between gap-3">
                      <div class="flex min-w-0 flex-1 items-start gap-2">
                        {@render ruleHandle('webhook', rule.id, index, webhookRuleName(rule))}
                        <div class="min-w-0 flex-1">
                        <div class="flex flex-wrap items-center gap-2">
                          <span class="text-sm font-medium">{webhookRuleName(rule)}</span>
                          <Badge
                            variant={rule.enabled ? 'secondary' : 'outline'}
                            class={rule.enabled ? 'border-success/30 bg-success/10 text-success' : ''}
                          >
                            {rule.enabled ? t('common.enabled') : t('consumers.webhook.ruleDisabled')}
                          </Badge>
                        </div>
                        <div class="mt-1.5 flex flex-wrap items-center gap-x-2 gap-y-1 text-xs text-muted-foreground">
                          <span>{ruleFilter(rule)}</span>
                          <span>·</span>
                          <span>{amountLabel(rule)}</span>
                          {#if rule.content_regex}
                            <span>·</span>
                            <span class="max-w-48 truncate font-mono" title={rule.content_regex}>/{rule.content_regex}/</span>
                          {/if}
                          {#if rule.mapping_name || rule.mapping_id}
                            <span>·</span>
                            <span class="truncate">{t('rule.mappingSummary', { name: rule.mapping_name || mappingByID(rule.mapping_id)?.name || rule.mapping_id })}</span>
                          {/if}
                        </div>
                        <p class="mt-1.5 truncate font-mono text-xs text-muted-foreground" title={rule.url}>{rule.url}</p>
                        </div>
                      </div>
                      <div class="flex shrink-0 items-center gap-1">
                        <Button
                          variant="ghost"
                          size="sm"
                          disabled={dirty || testingWebhook === rule.id || !rule.enabled}
                          title={dirty ? t('consumers.webhook.testNeedsSave') : t('consumers.webhook.ruleTest')}
                          onclick={() => void testWebhookRule(rule)}
                        >
                          {#if testingWebhook === rule.id}
                            <LoaderCircle class="size-3.5 animate-spin" />
                          {:else}
                            <Send class="size-3.5" />
                          {/if}
                          {t('consumers.webhook.ruleTest')}
                        </Button>
                        <Button
                          variant="ghost"
                          size="icon-sm"
                          onclick={() => copyWebhookRule(rule)}
                          aria-label={t('consumers.webhook.copyRuleAria', { name: webhookRuleName(rule) })}
                        >
                          <Copy class="size-3.5" />
                        </Button>
                        <Button
                          variant="ghost"
                          size="icon-sm"
                          onclick={() => openEditWebhook(rule)}
                          aria-label={t('consumers.webhook.editRuleAria', { name: webhookRuleName(rule) })}
                        >
                          <Pencil class="size-3.5" />
                        </Button>
                        <Button
                          variant="ghost"
                          size="icon-sm"
                          class="text-muted-foreground hover:text-destructive"
                          onclick={() => askDeleteWebhook(rule)}
                          aria-label={t('consumers.webhook.deleteRuleAria', { name: webhookRuleName(rule) })}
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
            <p class="text-xs text-muted-foreground">{t('consumers.webhook.saveHint')} {t('common.ruleOrderHint')}</p>
          </div>
        </CardContent>
      </Card>
    </TabsContent>
  </Tabs>
</div>

<svelte:window ondragover={onWindowDragOver} ondrop={onWindowDrop} />

<RuleEditor
  bind:open={ruleOpen}
  rule={draft}
  {mappings}
  editing={editingRule}
  onSave={saveRule}
  onCancel={() => (ruleOpen = false)}
  onDelete={() => {
    if (draft) askDeleteRule(draft);
  }}
/>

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
  title={t('consumers.webhook.ruleDeleteTitle')}
  description={t('consumers.webhook.ruleDeleteDescription')}
  name={webhookDeleteTarget ? webhookRuleName(webhookDeleteTarget) : ''}
  meta={webhookDeleteTarget?.url ?? ''}
  onConfirm={confirmDeleteWebhook}
/>

<RuleDeleteDialog
  bind:open={highlightDeleteOpen}
  title={t('consumers.web.highlightDeleteTitle')}
  description={t('consumers.web.highlightDeleteDescription')}
  name={highlightDeleteTarget ? highlightRuleName(highlightDeleteTarget) : ''}
  meta={highlightDeleteTarget ? ruleFilter(highlightDeleteTarget) : ''}
  onConfirm={confirmDeleteHighlight}
/>

<RuleDeleteDialog
  bind:open={deleteOpen}
  title={t('consumers.osc.ruleDeleteTitle')}
  description={t('consumers.osc.ruleDeleteDescription')}
  name={deleteTarget?.name ?? ''}
  meta={deleteTarget ? oscAddress(deleteTarget) : ''}
  onConfirm={confirmDeleteRule}
/>
