<script lang="ts">
  import { onDestroy, untrack } from 'svelte';
  import { flip } from 'svelte/animate';
  import { fade } from 'svelte/transition';
  import QRCode from 'qrcode';
  import Check from '@lucide/svelte/icons/check';
  import Copy from '@lucide/svelte/icons/copy';
  import ExternalLink from '@lucide/svelte/icons/external-link';
  import Eye from '@lucide/svelte/icons/eye';
  import Gamepad2 from '@lucide/svelte/icons/gamepad-2';
  import GripVertical from '@lucide/svelte/icons/grip-vertical';
  import LoaderCircle from '@lucide/svelte/icons/loader-circle';
  import MessagesSquare from '@lucide/svelte/icons/messages-square';
  import Pencil from '@lucide/svelte/icons/pencil';
  import Plus from '@lucide/svelte/icons/plus';
  import RefreshCw from '@lucide/svelte/icons/refresh-cw';
  import Send from '@lucide/svelte/icons/send';
  import Trash2 from '@lucide/svelte/icons/trash-2';
  import TriangleAlert from '@lucide/svelte/icons/triangle-alert';
  import Upload from '@lucide/svelte/icons/upload';
  import Webhook from '@lucide/svelte/icons/webhook';
  import Zap from '@lucide/svelte/icons/zap';
  import { api } from '$lib/api';
  import { t } from '$lib/i18n';
  import {
    DGLAB_PULSE_MAX_BYTES,
    dglabCustomSlotID,
    dglabCustomWaveformAvailable,
    parseDGLabPulse
  } from '$lib/dglab-pulse';
  import { DGLAB_BUILTIN_WAVEFORMS, type DGLabBuiltinWaveform } from '$lib/dglab-waveforms';
  import { projectURL } from '$lib/project';
  import type { MatchRuleFields } from '$lib/match-rule';
  import { contentRegexApplies, validateMatchFields } from '$lib/match-rule';
  import type { AppConfig, DGLabDevice, DGLabPairing, DGLabRule, ImportedSettings, Kind, Mapping, Notify, OSCRule, Platform, RuleScope, StateResponse, WebHighlightRule, WebhookRule } from '$lib/types';
  import { KINDS, PLATFORMS } from '$lib/types';
  import { takeRuleForUndo } from '$lib/rule-undo';
  import { cn, moveItemToIndex, moveItemToPosition } from '$lib/utils';
  import DGLabRuleEditor from '$lib/components/DGLabRuleEditor.svelte';
  import DGLabWaveformPreview from '$lib/components/DGLabWaveformPreview.svelte';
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
  import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '$lib/components/ui/select';
  import { Switch } from '$lib/components/ui/switch';
  import { Tabs, TabsContent, TabsList, TabsTrigger } from '$lib/components/ui/tabs';
  import TabsScroller from '$lib/components/TabsScroller.svelte';
  import { Textarea } from '$lib/components/ui/textarea';

  type Props = {
    config: AppConfig;
    liveState: StateResponse | null;
    notify: Notify;
    dirty: boolean;
    mappingsRevision: number;
    onImported: (outcome: ImportedSettings) => void;
    onRefreshState?: () => Promise<void> | void;
  };


  let { config, liveState, notify, dirty, mappingsRevision, onImported, onRefreshState }: Props = $props();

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
  let dglabOpen = $state(false);
  let dglabPreviewOpen = $state(false);
  let dglabPreviewText = $state('');
  let dglabPreviewTitle = $state('');
  let dglabPreviewPicker = $state(false);
  let dglabPreviewWaveform = $state<DGLabBuiltinWaveform>('tide');
  let editingDGLab = $state(false);
  let dglabDraft = $state<DGLabRule>(blankDGLabRule());
  let dglabDeleteOpen = $state(false);
  let dglabDeleteTarget = $state<DGLabRule | null>(null);
  let testingDGLab = $state('');
  let dglabRefreshing = $state(false);
  let dglabPairing = $state<DGLabPairing | null>(null);
  let dglabPairIndex = $state(0);
  let dglabQR = $state('');
  let dglabPairingLoading = $state(false);
  let dglabLinkCopied = $state(false);
  let dglabCopyTimer: number | undefined;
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
  let dglabRulesEl = $state<HTMLDivElement | undefined>(undefined);
  let webhookRulesEl = $state<HTMLDivElement | undefined>(undefined);
  let dragGhost: HTMLImageElement | undefined;

  const rules = $derived(config.consumers.osc.rules);
  const highlightRules = $derived(config.consumers.web.highlight.rules);
  const dglabRules = $derived(config.consumers.dglab.rules);
  const webhookRules = $derived(config.consumers.webhook.rules);
  const oscStatus = $derived(liveState?.osc);
  const dglabStatus = $derived(liveState?.dglab);
  const dglabDevices = $derived(dglabStatus?.devices ?? []);
  const dglabUnsupportedSlots = $derived(
    new Set(dglabDevices.filter((device) => !device.supported).map((device) => device.slot_id))
  );
  const dglabCustomWaveforms = $derived(config.consumers.dglab.custom_waveforms);
  const dglabCustomSummaries = $derived(
    dglabCustomWaveforms.map((text) => {
      const trimmed = text.trim();
      if (!trimmed) return null;
      const result = parseDGLabPulse(trimmed);
      return result.ok ? result.summary : null;
    })
  );
  const dglabPairURL = $derived(dglabPairing?.urls[dglabPairIndex] ?? '');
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

  function validParamName(param: string): boolean {
    if ([...param].length > 64) return false;
    for (const ch of param) {
      if (ch.codePointAt(0)! < 0x80) {
        if (!/[A-Za-z0-9_.]/.test(ch)) return false;
      } else if (/\s|\p{Cc}|\p{Cf}/u.test(ch)) {
        return false;
      }
    }
    return true;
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
    if (!validParamName(param)) return t('validation.paramName');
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
    } else if (scope === 'dglab') {
      config.consumers.dglab.rules = moveItemToPosition(config.consumers.dglab.rules, id, target);
    } else if (scope === 'webhook') {
      config.consumers.webhook.rules = moveItemToPosition(config.consumers.webhook.rules, id, target);
    } else {
      config.consumers.web.highlight.rules = moveItemToPosition(config.consumers.web.highlight.rules, id, target);
    }
  }

  function activeDragRulesEl(): HTMLDivElement | undefined {
    if (dragScope === 'osc') return oscRulesEl;
    if (dragScope === 'dglab') return dglabRulesEl;
    if (dragScope === 'webhook') return webhookRulesEl;
    return highlightRulesEl;
  }

  function activeDragRuleCount(): number {
    if (dragScope === 'osc') return config.consumers.osc.rules.length;
    if (dragScope === 'dglab') return config.consumers.dglab.rules.length;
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
    else if (dragScope === 'dglab') dropDGLabRule();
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

  function dropDGLabRule(): void {
    if (!draggingRuleId || dragTargetIndex < 0) return;
    config.consumers.dglab.rules = moveItemToIndex(
      config.consumers.dglab.rules,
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

  function nextDGLabID(): string {
    const suffix = typeof crypto !== 'undefined' && 'randomUUID' in crypto ? crypto.randomUUID().slice(0, 8) : String(Date.now());
    return `dglab-${suffix}`;
  }

  function blankDGLabRule(): DGLabRule {
    return {
      id: nextDGLabID(),
      name: t('consumers.dglab.defaultRuleName'),
      enabled: true,
      platforms: [...PLATFORMS],
      kind: 'gift',
      mapping_id: '',
      mapping_name: '',
      content_regex: '',
      min_amount: 0,
      max_amount: 0,
      device_slots: [],
      channel: 'A',
      intensity: 20,
      duration_ms: 3000,
      waveform: 'breathe'
    };
  }

  function openNewDGLab(): void {
    dglabDraft = blankDGLabRule();
    editingDGLab = false;
    dglabOpen = true;
  }

  function openEditDGLab(rule: DGLabRule): void {
    dglabDraft = {
      ...rule,
      platforms: rule.platforms.length > 0 ? [...rule.platforms] : [...PLATFORMS],
      kind: rule.kind || 'gift',
      content_regex: rule.content_regex ?? '',
      device_slots: dglabEditableDeviceSlots(rule.device_slots ?? []),
      channel: rule.channel === 'B' ? 'B' : 'A',
      waveform: rule.waveform ?? ''
    };
    editingDGLab = true;
    dglabOpen = true;
  }

  function validateDGLabRule(rule: DGLabRule): string | null {
    const matchError = validateMatchFields(rule);
    if (matchError) return matchErrorText(matchError);
    if (!Number.isFinite(rule.intensity) || rule.intensity < 0 || rule.intensity > 200) {
      return t('consumers.dglab.intensityInvalid');
    }
    if (!Number.isFinite(rule.duration_ms) || rule.duration_ms < 100 || rule.duration_ms > 60000) {
      return t('consumers.dglab.durationInvalid');
    }
    if (rule.intensity === 0 && !rule.waveform) {
      return t('consumers.dglab.actionRequired');
    }
    if (rule.waveform.startsWith('custom') && !dglabCustomWaveformAvailable(config.consumers.dglab.custom_waveforms, rule.waveform)) {
      return t('consumers.dglab.customWaveformMissing');
    }
    return null;
  }

  function saveDGLab(): void {
    const error = validateDGLabRule(dglabDraft);
    if (error) {
      notify('error', error);
      return;
    }
    const fallbackName = dglabDraft.kind ? t(`kind.${dglabDraft.kind}`) : t('consumers.dglab.defaultRuleName');
    const normalized: DGLabRule = {
      ...dglabDraft,
      name: dglabDraft.name.trim() || fallbackName,
      platforms: [...dglabDraft.platforms],
      content_regex: contentRegexApplies(dglabDraft.kind) ? dglabDraft.content_regex : '',
      device_slots: dglabEditableDeviceSlots(dglabDraft.device_slots),
      intensity: Math.trunc(dglabDraft.intensity),
      duration_ms: Math.trunc(dglabDraft.duration_ms)
    };
    const existing = config.consumers.dglab.rules.some((rule) => rule.id === normalized.id);
    if (existing) {
      config.consumers.dglab.rules = config.consumers.dglab.rules.map((rule) =>
        rule.id === normalized.id ? normalized : rule
      );
      notify('info', t('consumers.dglab.ruleUpdated'));
    } else {
      config.consumers.dglab.rules = [...config.consumers.dglab.rules, normalized];
      notify('info', t('consumers.dglab.ruleAdded'));
    }
    dglabOpen = false;
  }

  function copyDGLabRule(rule: DGLabRule): void {
    const copy: DGLabRule = {
      ...rule,
      id: nextDGLabID(),
      name: t('consumers.dglab.ruleCopyName', { name: dglabRuleName(rule) }),
      platforms: [...rule.platforms],
      device_slots: dglabEditableDeviceSlots(rule.device_slots),
      content_regex: rule.content_regex ?? ''
    };
    config.consumers.dglab.rules = [...config.consumers.dglab.rules, copy];
    dglabDraft = copy;
    editingDGLab = true;
    dglabOpen = true;
    notify('info', t('consumers.dglab.ruleCopied'));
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
    deleteRule('dglab', id, t('consumers.dglab.ruleDeleted'));
  }

  function dglabRuleName(rule: DGLabRule): string {
    return rule.name.trim() || (rule.kind ? t(`kind.${rule.kind}`) : t('consumers.dglab.unnamedRule'));
  }

  function dglabWaveformLabel(value: string): string {
    if (!value) return t('consumers.dglab.waveformNone');
    const key = value.charAt(0).toUpperCase() + value.slice(1);
    return t(`consumers.dglab.waveform${key}`);
  }

  function dglabCustomSlotName(index: number): string {
    return t(`consumers.dglab.waveformCustom${index + 1}`);
  }

  async function uploadDGLabWaveform(index: number, event: Event): Promise<void> {
    const input = event.currentTarget as HTMLInputElement;
    const file = input.files?.[0];
    input.value = '';
    if (!file) return;
    if (file.size > DGLAB_PULSE_MAX_BYTES) {
      notify('error', t('consumers.dglab.customWaveformTooLarge', { limit: DGLAB_PULSE_MAX_BYTES / 1024 }));
      return;
    }
    let text = '';
    try {
      text = await file.text();
    } catch {
      notify('error', t('consumers.dglab.customWaveformReadFailed'));
      return;
    }
    const result = parseDGLabPulse(text);
    if (!result.ok) {
      notify('error', t('consumers.dglab.customWaveformInvalid', { message: t(result.error.key, result.error.params) }));
      return;
    }
    try {
      await api.dglabWaveformPreview(text.trim());
    } catch (error) {
      notify(
        'error',
        t('consumers.dglab.customWaveformInvalid', {
          message: error instanceof Error ? error.message : String(error)
        })
      );
      return;
    }
    config.consumers.dglab.custom_waveforms[index] = text.trim();
    notify(
      'success',
      t('consumers.dglab.customWaveformSaved', {
        index: index + 1,
        sections: result.summary.sections,
        seconds: (result.summary.duration_ms / 1000).toFixed(1)
      })
    );
  }

  function clearDGLabWaveform(index: number): void {
    config.consumers.dglab.custom_waveforms[index] = '';
    const id = dglabCustomSlotID(index);
    let affected = 0;
    config.consumers.dglab.rules = config.consumers.dglab.rules.map((rule) => {
      if (rule.waveform !== id) return rule;
      affected += 1;
      return { ...rule, waveform: '' };
    });
    notify(
      'info',
      affected > 0
        ? t('consumers.dglab.customWaveformClearRules', { index: index + 1, count: affected })
        : t('consumers.dglab.customWaveformCleared', { index: index + 1 })
    );
  }

  function dglabDeviceLabel(device: DGLabDevice): string {
    return `${device.name.trim() || device.slot_id} ${device.device_index}`;
  }

  function dglabClientLabel(clientSeq: number): string {
    return t('consumers.dglab.appNumber', { index: clientSeq });
  }

  function dglabMultipleClients(): boolean {
    return new Set(dglabDevices.map((device) => device.client_seq)).size > 1;
  }

  function dglabEditableDeviceSlots(slots: string[]): string[] {
    return slots.filter((slot) => !dglabUnsupportedSlots.has(slot));
  }

  function openDGLabPreview(index: number): void {
    dglabPreviewPicker = false;
    dglabPreviewText = config.consumers.dglab.custom_waveforms[index] ?? '';
    dglabPreviewTitle = `${dglabCustomSlotName(index)} · ${t('consumers.dglab.previewTitle')}`;
    dglabPreviewOpen = true;
  }

  function openBuiltinDGLabPreview(): void {
    dglabPreviewPicker = true;
    dglabPreviewText = '';
    dglabPreviewTitle = t('consumers.dglab.builtinWaveformDialogTitle');
    dglabPreviewOpen = true;
  }

  function dglabRuleSummary(rule: DGLabRule): string {
    const multipleClients = dglabMultipleClients();
    const slots = dglabEditableDeviceSlots(rule.device_slots);
    const devices = slots.length > 0
      ? slots.map((slot) => {
          const device = dglabDevices.find((item) => item.slot_id === slot);
          if (!device) return slot;
          const label = dglabDeviceLabel(device);
          return multipleClients ? `${label} · ${dglabClientLabel(device.client_seq)}` : label;
        })
      : [t('consumers.dglab.deviceAutomatic')];
    const parts = [devices.join(' · '), t('consumers.dglab.summaryChannel', { channel: rule.channel })];
    if (rule.intensity > 0) parts.push(t('consumers.dglab.summaryIntensity', { intensity: rule.intensity }));
    parts.push(t('consumers.dglab.summaryDuration', { seconds: String(rule.duration_ms / 1000) }));
    if (rule.waveform) parts.push(dglabWaveformLabel(rule.waveform));
    return parts.join(' · ');
  }

  async function testDGLabRule(rule: DGLabRule): Promise<void> {
    if (dirty) {
      notify('error', t('consumers.dglab.testNeedsSave'));
      return;
    }
    testingDGLab = rule.id;
    try {
      await api.testDGLab(rule);
      notify('success', t('consumers.dglab.testSent'));
    } catch (error) {
      notify('error', t('consumers.dglab.testFailedDetail', { message: error instanceof Error ? error.message : String(error) }));
    } finally {
      testingDGLab = '';
    }
  }

  async function renderDGLabQR(url: string): Promise<void> {
    if (!url) {
      dglabQR = '';
      return;
    }
    // The app scanner expects the official socket page rather than the raw
    // WebSocket address, matching the documented pairing flow.
    const content = `https://dungeon-lab.cn/s/?v=1&action=socket&url=${encodeURIComponent(url)}`;
    try {
      dglabQR = await QRCode.toDataURL(content, { margin: 1, width: 220, errorCorrectionLevel: 'M' });
    } catch {
      dglabQR = '';
    }
  }

  async function refreshDGLabState(): Promise<void> {
    if (dglabRefreshing) return;
    dglabRefreshing = true;
    try {
      await api.refreshDGLab();
      await onRefreshState?.();
    } catch (error) {
      notify('error', t('consumers.dglab.refreshFailed', { message: error instanceof Error ? error.message : String(error) }));
    } finally {
      dglabRefreshing = false;
    }
  }

  async function refreshDGLabPairing(): Promise<void> {
    dglabPairingLoading = true;
    try {
      const pairing = await api.dglabPairing();
      dglabPairing = pairing;
      if (dglabPairIndex >= pairing.urls.length) dglabPairIndex = 0;
      await renderDGLabQR(pairing.urls[dglabPairIndex] ?? '');
    } catch (error) {
      notify('error', error instanceof Error ? error.message : String(error));
    } finally {
      dglabPairingLoading = false;
    }
  }

  function selectDGLabPairURL(index: number): void {
    dglabPairIndex = index;
    void renderDGLabQR(dglabPairing?.urls[index] ?? '');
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
      notify('error', t('consumers.dglab.pairingMissing'));
      return;
    }
    try {
      await navigator.clipboard.writeText(url);
      dglabLinkCopied = true;
      if (dglabCopyTimer !== undefined) window.clearTimeout(dglabCopyTimer);
      dglabCopyTimer = window.setTimeout(() => (dglabLinkCopied = false), 1600);
      notify('success', t('consumers.dglab.linkCopySuccess'));
    } catch {
      notify('error', t('consumers.dglab.linkCopyFailed'));
    }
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

  // A gift catalog can create thousands of styles, and the picker searches all
  // of them, so read every page instead of the first 300 rows.
  const MAPPING_PAGE_SIZE = 500;

  async function loadMappings(): Promise<void> {
    try {
      const items: Mapping[] = [];
      for (;;) {
        const response = await api.mappings({ limit: MAPPING_PAGE_SIZE, offset: items.length });
        items.push(...response.items);
        if (response.items.length === 0 || items.length >= response.total) break;
      }
      mappings = items;
    } catch {
      // Keep the last good list: a failed refresh must not empty the pickers.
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
    if (!ruleOpen && !highlightOpen && !dglabOpen && !webhookOpen) return;
    // A style created since the last dialog opened has to be selectable, so
    // every open reloads the list while the picker keeps showing the old one.
    untrack(() => void loadMappings());
  });

  $effect(() => {
    if (sectionTab !== 'dglab') return;
    // Refresh on every visit so a server restart with a new pairing id cannot
    // leave an outdated QR code on screen.
    untrack(() => void refreshDGLabPairing());
  });

  onDestroy(() => {
    window.clearTimeout(linkCopyTimer);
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

{#snippet dglabRefreshButton()}
  <Button size="sm" variant="outline" class="shrink-0" disabled={dglabPairingLoading} onclick={() => void refreshDGLabPairing()}>
    {#if dglabPairingLoading}
      <LoaderCircle class="size-3.5 animate-spin" />
    {:else}
      <RefreshCw class="size-3.5" />
    {/if}
    {t('consumers.dglab.refresh')}
  </Button>
{/snippet}

<div class="space-y-5">
  <Tabs bind:value={sectionTab} class="gap-4">
    <TabsScroller variant="line">
      <TabsList variant="line" class="w-max min-w-full justify-start border-b pb-[5px]">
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
        <TabsTrigger value="dglab" class="flex-none gap-2 px-3">
          <Zap class="size-3.5" />
          {t('consumers.dglab.title')}
          <span class={cn('size-2 rounded-full', liveState?.dglab.enabled ? 'bg-[var(--success)]' : 'bg-muted-foreground/40')} role="img" aria-label={liveState?.dglab.enabled ? t('common.enabled') : t('status.disabled')} title={liveState?.dglab.enabled ? t('common.enabled') : t('status.disabled')}></span>
        </TabsTrigger>
        <TabsTrigger value="webhook" class="flex-none gap-2 px-3">
          <Webhook class="size-3.5" />
          {t('consumers.webhook.title')}
          <span class={cn('size-2 rounded-full', liveState?.webhook.enabled ? 'bg-[var(--success)]' : 'bg-muted-foreground/40')} role="img" aria-label={liveState?.webhook.enabled ? t('common.enabled') : t('status.disabled')} title={liveState?.webhook.enabled ? t('common.enabled') : t('status.disabled')}></span>
        </TabsTrigger>
      </TabsList>
    </TabsScroller>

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

    <TabsContent value="dglab">
      <Card>
        <CardHeader>
          <div class="space-y-1">
            <div class="flex flex-wrap items-center gap-3">
              <CardTitle>{t('consumers.dglab.title')}</CardTitle>
              <Switch bind:checked={config.consumers.dglab.enabled} aria-label={t('consumers.dglab.enabled')} />
              <Button
                size="sm"
                variant="outline"
                class="ml-auto"
                disabled={dglabRefreshing}
                onclick={() => void refreshDGLabState()}
              >
                {#if dglabRefreshing}
                  <LoaderCircle class="size-3.5 animate-spin" />
                {:else}
                  <RefreshCw class="size-3.5" />
                {/if}
                {t('consumers.dglab.refreshDevices')}
              </Button>
            </div>
            <CardDescription>{t('consumers.dglab.description')}</CardDescription>
          </div>
        </CardHeader>
        <CardContent class="space-y-5">
          <div class="flex flex-wrap items-center gap-x-2 gap-y-1 rounded-lg border bg-muted/40 px-3 py-2 text-xs text-muted-foreground">
            <Badge variant={liveState?.dglab.enabled ? 'secondary' : 'outline'}>
              {liveState?.dglab.enabled ? t('common.enabled') : t('status.disabled')}
            </Badge>
            <span>·</span>
            <span>{t('consumers.dglab.pairedStatus', { count: dglabStatus?.paired ?? 0 })}</span>
            <span>·</span>
            <span>{t('consumers.dglab.sentStatus', { count: dglabStatus?.sent ?? 0 })}</span>
            {#if (dglabStatus?.missed ?? 0) > 0}
              <span>·</span>
              <span class="text-destructive">{t('consumers.dglab.missedStatus', { count: dglabStatus?.missed ?? 0 })}</span>
            {/if}
          </div>

          <div class="rounded-lg border p-4">
            <div class="min-w-0">
              <p class="text-sm font-medium">{t('consumers.dglab.pairingTitle')}</p>
              <p class="mt-1 max-w-2xl text-xs text-muted-foreground">{t('consumers.dglab.pairingDescription')}</p>
            </div>

            <div class="mt-4 flex flex-col gap-4 sm:flex-row sm:items-center">
              <div class="flex size-[220px] shrink-0 items-center justify-center rounded-lg border bg-white p-2">
                {#if dglabQR}
                  <img src={dglabQR} alt={t('consumers.dglab.pairingQR')} class="size-full" />
                {:else if dglabPairingLoading}
                  <LoaderCircle class="size-5 animate-spin text-muted-foreground" />
                {:else}
                  <span class="px-3 text-center text-xs text-muted-foreground">{t('consumers.dglab.pairingMissing')}</span>
                {/if}
              </div>
              <div class="min-w-0 flex-1 space-y-3">
                {#if dglabPairURL}
                  <div class="flex flex-wrap items-center gap-2">
                    {#if (dglabPairing?.urls.length ?? 0) > 1}
                      <Select
                        type="single"
                        value={String(dglabPairIndex)}
                        onValueChange={(next) => selectDGLabPairURL(Number(next))}
                      >
                        <SelectTrigger class="w-full sm:w-72">
                          <SelectValue>{pairingHost(dglabPairURL)}</SelectValue>
                        </SelectTrigger>
                        <SelectContent>
                          {#each dglabPairing?.urls ?? [] as url, index (url)}
                            <SelectItem value={String(index)} label={pairingHost(url)}>{pairingHost(url)}</SelectItem>
                          {/each}
                        </SelectContent>
                      </Select>
                    {:else}
                      <p class="min-w-0 break-all font-mono text-xs text-muted-foreground">{dglabPairURL}</p>
                    {/if}
                    {@render dglabRefreshButton()}
                    {#if (dglabPairing?.urls.length ?? 0) > 1}
                      <p class="w-full break-all font-mono text-xs text-muted-foreground">{dglabPairURL}</p>
                    {/if}
                  </div>
                  <div class="flex flex-wrap items-center gap-2">
                    <Button size="sm" variant="outline" onclick={() => void copyDGLabLink()}>
                      {#if dglabLinkCopied}
                        <Check class="size-3.5" />
                      {:else}
                        <Copy class="size-3.5" />
                      {/if}
                      {dglabLinkCopied ? t('consumers.dglab.linkCopied') : t('consumers.dglab.copyLink')}
                    </Button>
                    <Badge variant={(dglabStatus?.paired ?? 0) > 0 ? 'secondary' : 'outline'}>
                      {(dglabStatus?.paired ?? 0) > 0
                        ? t('consumers.dglab.pairedStatus', { count: dglabStatus?.paired ?? 0 })
                        : t('consumers.dglab.pairingWaiting')}
                    </Badge>
                  </div>
                {:else if !dglabPairingLoading}
                  <div class="flex flex-wrap items-center gap-2">
                    <p class="min-w-0 text-xs text-muted-foreground">{t('consumers.dglab.pairingMissing')}</p>
                    {@render dglabRefreshButton()}
                  </div>
                {/if}
                {#if dglabPairing?.loopback}
                  <div class="flex items-start gap-2 rounded-lg border border-warning/30 bg-warning/10 px-3 py-2 text-xs">
                    <TriangleAlert class="mt-0.5 size-4 shrink-0 text-warning" />
                    <div>
                      <p class="font-medium">{t('consumers.dglab.pairingLoopbackTitle')}</p>
                      <p class="mt-1 text-muted-foreground">{t('consumers.dglab.pairingLoopbackHint')}</p>
                    </div>
                  </div>
                {/if}
                <p class="text-xs text-muted-foreground">{t('consumers.dglab.pairingHint')}</p>
              </div>
            </div>

            {#if dglabPairing?.https}
              <div class="mt-4 flex items-start gap-2 rounded-lg border border-warning/30 bg-warning/10 px-3 py-2 text-xs">
                <TriangleAlert class="mt-0.5 size-4 shrink-0 text-warning" />
                <p class="text-muted-foreground">{t('consumers.dglab.pairingHTTPSHint')}</p>
              </div>
            {/if}
          </div>

          <div class="grid gap-4">
            <div class="rounded-lg border p-3">
              <div class="space-y-2">
                <Label for="dglab-max-intensity" class="text-sm font-medium">{t('consumers.dglab.maxIntensity')}</Label>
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
                      config.consumers.dglab.max_intensity = Math.min(200, Math.max(1, Math.trunc(value)));
                    }
                  }}
                />
                <p class="text-xs text-muted-foreground">{t('consumers.dglab.maxIntensityHint')}</p>
              </div>
            </div>
            <div class="rounded-lg border p-3">
              <p class="text-sm font-medium">{t('consumers.dglab.customWaveformTitle')}</p>
              <p class="mt-1 text-xs text-muted-foreground">{t('consumers.dglab.customWaveformHint')}</p>
              <ul class="mt-2 space-y-2">
                {#each dglabCustomWaveforms as text, index (index)}
                  <li class="rounded-md border bg-muted/20 p-2">
                    <div class="flex flex-wrap items-center gap-2">
                      <span class="min-w-0 flex-1">
                        <span class="block text-xs font-medium">{dglabCustomSlotName(index)}</span>
                        <span class="block text-[11px] text-muted-foreground">
                          {#if dglabCustomSummaries[index]}
                            {t('consumers.dglab.customWaveformSet', {
                              sections: dglabCustomSummaries[index]?.sections,
                              seconds: ((dglabCustomSummaries[index]?.duration_ms ?? 0) / 1000).toFixed(1)
                            })}
                          {:else if text.trim()}
                            {t('consumers.dglab.customWaveformBroken')}
                          {:else}
                            {t('consumers.dglab.customWaveformEmpty')}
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
                        onclick={() => document.getElementById(`dglab-custom-file-${index}`)?.click()}
                      >
                        <Upload class="size-3" />
                        {text.trim() ? t('consumers.dglab.customWaveformReplace') : t('consumers.dglab.customWaveformUpload')}
                      </Button>
                      {#if text.trim()}
                        <Button
                          size="sm"
                          variant="outline"
                          class="h-7 gap-1 px-2 text-xs"
                          onclick={() => openDGLabPreview(index)}
                        >
                          <Eye class="size-3" />
                          {t('consumers.dglab.customWaveformPreview')}
                        </Button>
                        <Button
                          size="icon"
                          variant="ghost"
                          class="size-7"
                          aria-label={t('consumers.dglab.customWaveformClear')}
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
                      <span class="block text-xs font-medium">{t('consumers.dglab.builtinWaveformTitle')}</span>
                      <span class="block text-[11px] text-muted-foreground">
                        {t('consumers.dglab.builtinWaveformHint', {
                          count: DGLAB_BUILTIN_WAVEFORMS.length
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
                      {t('consumers.dglab.customWaveformPreview')}
                    </Button>
                  </div>
                </li>
              </ul>
              <p class="mt-2 text-[11px] text-muted-foreground">{t('consumers.dglab.customWaveformHardwareHint')}</p>
            </div>
          </div>

          <div class="rounded-lg border p-3">
            <div class="flex flex-wrap items-center justify-between gap-2">
              <p class="text-sm font-medium">{t('consumers.dglab.connectedDevices')}</p>
              <Badge variant="outline">{dglabDevices.length}</Badge>
            </div>
            {#if dglabDevices.length > 0}
              <ul class="mt-2 grid gap-x-6 gap-y-2 text-xs text-muted-foreground sm:grid-cols-2">
                {#each dglabDevices as device (device.slot_id)}
                  <li class="flex items-start gap-2">
                    <span
                      class={cn(
                        'mt-0.5 flex size-6 shrink-0 items-center justify-center rounded-md',
                        device.connected ? 'bg-success/10 text-success' : 'bg-muted text-muted-foreground'
                      )}
                    >
                      <Zap class="size-3.5" />
                    </span>
                    <span class="min-w-0 flex-1 space-y-0.5">
                      <span class="flex flex-wrap items-center gap-x-2 gap-y-0.5">
                        <span class={cn('font-medium text-foreground', !device.connected && 'text-muted-foreground')}>
                          {dglabDeviceLabel(device)}
                        </span>
                        {#if !device.supported}
                          <span class="text-[11px] text-muted-foreground">{t('consumers.dglab.deviceUnsupported')}</span>
                        {/if}
                        <Badge variant="outline" class="h-4 px-1.5 text-[11px] font-normal">
                          {dglabClientLabel(device.client_seq)}
                        </Badge>
                      </span>
                      <span class="block">{device.type} · {t('consumers.dglab.deviceIntensity', { a: device.intensity_a, b: device.intensity_b })} · {t('consumers.dglab.deviceBattery', { battery: device.battery })}{#if !device.connected} · {t('consumers.dglab.deviceDisconnected')}{/if}</span>
                    </span>
                  </li>
                {/each}
              </ul>
            {:else}
              <p class="mt-2 text-xs text-muted-foreground">{t('consumers.dglab.noDevices')}</p>
            {/if}
            {#if dglabDevices.some((device) => !device.supported)}
              <p class="mt-2 text-[11px] text-muted-foreground">{t('consumers.dglab.deviceUnsupportedHint')}</p>
            {/if}
          </div>

          {#if dglabStatus?.last_error}
            <p class="rounded-lg border border-destructive/30 px-3 py-2 text-xs text-destructive">
              {t('consumers.dglab.lastError', { message: dglabStatus.last_error })}
            </p>
          {/if}

          <div class="space-y-3">
            <div class="flex flex-wrap items-start justify-between gap-3">
              <div>
                <p class="text-sm font-medium">{t('consumers.dglab.rulesTitle')}</p>
                <p class="mt-1 text-xs text-muted-foreground">{t('consumers.dglab.rulesDescription')}</p>
              </div>
              <div class="flex flex-wrap items-center gap-2">
                <Badge variant="outline">{t('consumers.dglab.totalRules', { count: dglabRules.length })}</Badge>
                <ImportExportDialog scope="rule:dglab" {config} {liveState} {dirty} {notify} onImported={onImported} />
                <Button size="sm" variant="outline" onclick={openNewDGLab}>
                  <Plus class="size-3.5" />
                  {t('consumers.dglab.addRule')}
                </Button>
              </div>
            </div>

            {#if dglabRules.length === 0}
              <div class="rounded-lg border border-dashed px-6 py-10 text-center text-sm text-muted-foreground">
                {t('consumers.dglab.empty')}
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
                        {@render ruleHandle('dglab', rule.id, index, dglabRuleName(rule))}
                        <div class="min-w-0 flex-1">
                        <div class="flex flex-wrap items-center gap-2">
                          <span class="text-sm font-medium">{dglabRuleName(rule)}</span>
                          <Badge
                            variant={rule.enabled ? 'secondary' : 'outline'}
                            class={rule.enabled ? 'border-success/30 bg-success/10 text-success' : ''}
                          >
                            {rule.enabled ? t('common.enabled') : t('consumers.dglab.ruleDisabled')}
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
                        <p class="mt-1.5 text-xs text-muted-foreground">{dglabRuleSummary(rule)}</p>
                        </div>
                      </div>
                      <div class="flex shrink-0 items-center gap-1">
                        <Button
                          variant="ghost"
                          size="sm"
                          disabled={dirty || testingDGLab === rule.id || !rule.enabled}
                          title={dirty ? t('consumers.dglab.testNeedsSave') : t('consumers.dglab.ruleTest')}
                          onclick={() => void testDGLabRule(rule)}
                        >
                          {#if testingDGLab === rule.id}
                            <LoaderCircle class="size-3.5 animate-spin" />
                          {:else}
                            <Send class="size-3.5" />
                          {/if}
                          {t('consumers.dglab.ruleTest')}
                        </Button>
                        <Button
                          variant="ghost"
                          size="icon-sm"
                          onclick={() => copyDGLabRule(rule)}
                          aria-label={t('consumers.dglab.copyRuleAria', { name: dglabRuleName(rule) })}
                        >
                          <Copy class="size-3.5" />
                        </Button>
                        <Button
                          variant="ghost"
                          size="icon-sm"
                          onclick={() => openEditDGLab(rule)}
                          aria-label={t('consumers.dglab.editRuleAria', { name: dglabRuleName(rule) })}
                        >
                          <Pencil class="size-3.5" />
                        </Button>
                        <Button
                          variant="ghost"
                          size="icon-sm"
                          class="text-muted-foreground hover:text-destructive"
                          onclick={() => askDeleteDGLab(rule)}
                          aria-label={t('consumers.dglab.deleteRuleAria', { name: dglabRuleName(rule) })}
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
            <p class="text-xs text-muted-foreground">{t('consumers.dglab.saveHint')} {t('common.ruleOrderHint')}</p>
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
  title={t('consumers.dglab.ruleDeleteTitle')}
  description={t('consumers.dglab.ruleDeleteDescription')}
  name={dglabDeleteTarget ? dglabRuleName(dglabDeleteTarget) : ''}
  meta={dglabDeleteTarget ? dglabRuleSummary(dglabDeleteTarget) : ''}
  onConfirm={confirmDeleteDGLab}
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
