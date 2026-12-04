<script lang="ts">
  import { onDestroy, onMount } from 'svelte';
  import Check from '@lucide/svelte/icons/check';
  import Copy from '@lucide/svelte/icons/copy';
  import Gamepad2 from '@lucide/svelte/icons/gamepad-2';
  import LoaderCircle from '@lucide/svelte/icons/loader-circle';
  import MessagesSquare from '@lucide/svelte/icons/messages-square';
  import Pencil from '@lucide/svelte/icons/pencil';
  import Plus from '@lucide/svelte/icons/plus';
  import Send from '@lucide/svelte/icons/send';
  import Trash2 from '@lucide/svelte/icons/trash-2';
  import { api } from '$lib/api';
  import { t } from '$lib/i18n';
  import type { AppConfig, Kind, Mapping, OSCRule, Platform, StateResponse } from '$lib/types';
  import { KINDS, PLATFORMS } from '$lib/types';
  import { cn } from '$lib/utils';
  import RuleEditor from '$lib/components/RuleEditor.svelte';
  import { Badge } from '$lib/components/ui/badge';
  import { Button } from '$lib/components/ui/button';
  import { Card, CardAction, CardContent, CardDescription, CardHeader, CardTitle } from '$lib/components/ui/card';
  import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '$lib/components/ui/dialog';
  import { Input } from '$lib/components/ui/input';
  import { Label } from '$lib/components/ui/label';
  import { Switch } from '$lib/components/ui/switch';
  import { Tabs, TabsContent, TabsList, TabsTrigger } from '$lib/components/ui/tabs';

  type Props = {
    config: AppConfig;
    liveState: StateResponse | null;
    notify: (kind: 'success' | 'error' | 'info', text: string) => void;
    dirty: boolean;
  };

  let { config, liveState, notify, dirty }: Props = $props();

  let sectionTab = $state('web');
  let mappings = $state<Mapping[]>([]);
  let testingRule = $state('');
  let linkCopied = $state(false);
  let linkCopyTimer: number | undefined;
  let ruleOpen = $state(false);
  let editingRule = $state(false);
  let draft = $state<OSCRule>(blankRule());
  let deleteOpen = $state(false);
  let deleteTarget = $state<OSCRule | null>(null);

  const rules = $derived(config.consumers.osc.rules);
  const oscStatus = $derived(liveState?.osc);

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

  function validateRule(rule: OSCRule): string | null {
    const param = rule.param.trim();
    if (!param) return t('validation.param');
    if (rule.platforms.length === 0) return t('consumers.osc.platformRequired');
    if (!rule.kind) return t('consumers.osc.kindRequired');
    if (rule.kind === 'message' && !rule.content_regex.trim()) return t('consumers.osc.regexRequired');
    if (rule.content_regex.trim()) {
      try {
        new RegExp(rule.content_regex);
      } catch {
        return t('consumers.osc.regexInvalid');
      }
    }
    if (!/^[A-Za-z0-9_.]+$/.test(param) || param.length > 64) return t('validation.paramName');
    if (!validValue(rule.value_type, rule.value)) return t('consumers.osc.invalidValue');
    if (rule.reset_value.trim() && !validValue(rule.value_type, rule.reset_value)) return t('consumers.osc.invalidValue');
    if (rule.min_amount < 0 || rule.max_amount < 0) return t('validation.amount');
    if (rule.max_amount > 0 && rule.min_amount > rule.max_amount) return t('validation.amountFlow');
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

  function confirmDeleteRule(): void {
    if (!deleteTarget) return;
    config.consumers.osc.rules = config.consumers.osc.rules.filter((rule) => rule.id !== deleteTarget?.id);
    deleteOpen = false;
    deleteTarget = null;
    notify('info', t('consumers.osc.ruleDeleted'));
  }

  const overlayURL = $derived(`${window.location.origin}/overlay`);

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

  function ruleFilter(rule: OSCRule): string {
    const platform = scopeLabel(rule.platforms, PLATFORMS, t('consumers.osc.platformAny'));
    const kind = rule.kind ? t(`kind.${rule.kind}`) : t('consumers.osc.kindAny');
    return `${platform} · ${kind}`;
  }

  function amountLabel(rule: OSCRule): string {
    if (rule.min_amount <= 0 && rule.max_amount <= 0) return t('consumers.osc.amountAny');
    if (rule.max_amount <= 0) return t('consumers.osc.amountMinOnly', { min: rule.min_amount });
    if (rule.min_amount <= 0) return t('consumers.osc.amountMaxOnly', { max: rule.max_amount });
    return t('consumers.osc.amountRange', { min: rule.min_amount, max: rule.max_amount });
  }

  function oscAddress(rule: OSCRule): string {
    const prefix = config.consumers.osc.address_prefix.endsWith('/')
      ? config.consumers.osc.address_prefix
      : `${config.consumers.osc.address_prefix}/`;
    return `${prefix}${rule.param.replace(/^\/+/, '')}`;
  }

  onMount(async () => {
    try {
      const response = await api.mappings({ limit: 300 });
      mappings = response.items;
    } catch {
      mappings = [];
    }
  });

  onDestroy(() => window.clearTimeout(linkCopyTimer));
</script>

<div class="space-y-5">
  <Tabs bind:value={sectionTab} class="gap-4">
    <TabsList variant="line" class="w-full justify-start overflow-x-auto overflow-y-hidden border-b pb-[5px] [scrollbar-width:none] [&::-webkit-scrollbar]:hidden">
      <TabsTrigger value="web" class="flex-none gap-2 px-3">
        <MessagesSquare class="size-3.5" />
        {t('consumers.web.title')}
      </TabsTrigger>
      <TabsTrigger value="vrchat" class="flex-none gap-2 px-3">
        <Gamepad2 class="size-3.5" />
        {t('consumers.osc.title')}
      </TabsTrigger>
    </TabsList>

    <TabsContent value="web">
      <Card>
        <CardHeader>
          <div class="space-y-1">
            <CardTitle>{t('consumers.web.title')}</CardTitle>
            <CardDescription>{t('consumers.web.description')}</CardDescription>
          </div>
          <CardAction>
            <Switch bind:checked={config.consumers.web.enabled} aria-label={t('consumers.web.enabled')} />
          </CardAction>
        </CardHeader>
        <CardContent class="space-y-5">
          <div class="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
            <div class="space-y-2">
              <Label for="web-max">{t('consumers.web.maxMessages')}</Label>
              <Input id="web-max" type="number" min="5" max="500" bind:value={config.consumers.web.max_messages} />
              <p class="text-xs text-muted-foreground">{t('consumers.web.maxMessagesHint')}</p>
            </div>
            <div class="space-y-2">
              <Label for="web-font">{t('consumers.web.fontSize')}</Label>
              <Input id="web-font" type="number" min="10" max="48" bind:value={config.consumers.web.font_size} />
              <p class="text-xs text-muted-foreground">{t('consumers.web.fontSizeHint')}</p>
            </div>
            <div class="space-y-3 rounded-lg border p-3">
              <div class="flex items-center justify-between gap-3">
                <span class="text-sm">{t('consumers.web.showPresent')}</span>
                <Switch bind:checked={config.consumers.web.show_present} aria-label={t('consumers.web.showPresent')} />
              </div>
              <div class="flex items-center justify-between gap-3">
                <span class="text-sm">{t('consumers.web.animation')}</span>
                <Switch bind:checked={config.consumers.web.animation} aria-label={t('consumers.web.animation')} />
              </div>
              <div class="flex items-center justify-between gap-3">
                <span class="text-sm">{t('consumers.web.compact')}</span>
                <Switch bind:checked={config.consumers.web.compact} aria-label={t('consumers.web.compact')} />
              </div>
            </div>
            <div class="flex flex-col justify-between gap-3 rounded-lg border p-3">
              <div class="min-w-0 space-y-1.5">
                <p class="text-sm font-medium">{t('consumers.web.linkTitle')}</p>
                <p class="text-xs text-muted-foreground">{t('consumers.web.linkHint')}</p>
                <code class="block break-all font-mono text-[11px] text-muted-foreground">{overlayURL}</code>
              </div>
              <Button variant="outline" size="sm" onclick={() => void copyOverlayLink()}>
                {#if linkCopied}<Check class="size-3.5" />{:else}<Copy class="size-3.5" />{/if}
                {linkCopied ? t('consumers.web.linkCopied') : t('consumers.web.copyLink')}
              </Button>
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
        </CardContent>
      </Card>
    </TabsContent>

    <TabsContent value="vrchat">
      <Card>
        <CardHeader>
          <div class="space-y-1">
            <CardTitle>{t('consumers.osc.title')}</CardTitle>
            <CardDescription>{t('consumers.osc.description')}</CardDescription>
          </div>
          <CardAction>
            <Switch bind:checked={config.consumers.osc.enabled} aria-label={t('consumers.osc.enabled')} />
          </CardAction>
        </CardHeader>
        <CardContent class="space-y-5">
          <div class="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
            <div class="space-y-2">
              <Label for="osc-host">{t('consumers.osc.host')}</Label>
              <Input id="osc-host" bind:value={config.consumers.osc.host} />
              <p class="text-xs text-muted-foreground">{t('consumers.osc.hostHint')}</p>
            </div>
            <div class="space-y-2">
              <Label for="osc-port">{t('consumers.osc.port')}</Label>
              <Input id="osc-port" type="number" min="1" max="65535" bind:value={config.consumers.osc.port} />
              <p class="text-xs text-muted-foreground">{t('consumers.osc.portHint')}</p>
            </div>
            <div class="space-y-2 sm:col-span-2">
              <Label for="osc-prefix">{t('consumers.osc.prefix')}</Label>
              <Input id="osc-prefix" bind:value={config.consumers.osc.address_prefix} class="font-mono" />
              <p class="text-xs text-muted-foreground">{t('consumers.osc.prefixHint')}</p>
            </div>
          </div>

          <div class="flex flex-wrap items-center justify-between gap-2 rounded-lg border bg-muted/40 px-3 py-2 text-sm">
            <div class="flex flex-wrap items-center gap-2">
              <Badge variant={config.consumers.osc.enabled ? 'secondary' : 'outline'}>
                {config.consumers.osc.enabled ? t('common.enabled') : t('status.disabled')}
              </Badge>
              <span class="font-mono text-xs text-muted-foreground">{oscStatus?.target || `${config.consumers.osc.host}:${config.consumers.osc.port}`}</span>
              <span class="text-xs text-muted-foreground">·</span>
              <span class="text-xs text-muted-foreground">{t('consumers.osc.sentStatus', { count: oscStatus?.sent ?? 0 })}</span>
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
              <div class="flex items-center gap-2">
                <Badge variant="outline">{t('consumers.osc.totalRules', { count: rules.length })}</Badge>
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
              <div class="space-y-2">
                {#each rules as rule (rule.id)}
                  <div class={cn('rounded-lg border p-3', !rule.enabled && 'opacity-60')}>
                    <div class="flex flex-wrap items-start justify-between gap-3">
                      <div class="min-w-0 flex-1">
                        <div class="flex flex-wrap items-center gap-2">
                          <span class="text-sm font-medium">{rule.name || rule.param}</span>
                          <Badge variant="outline">{rule.enabled ? t('common.enabled') : t('consumers.osc.ruleDisabled')}</Badge>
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
                          {#if rule.mapping_id}
                            <span>·</span>
                            <span class="truncate">{t('consumers.osc.ruleMappingCount', { name: mappingByID(rule.mapping_id)?.name || rule.mapping_id })}</span>
                          {/if}
                        </div>
                        <p class="mt-1.5 font-mono text-xs text-muted-foreground">{oscAddress(rule)} → {rule.value}</p>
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
                {/each}
              </div>
            {/if}
            <p class="text-xs text-muted-foreground">{t('consumers.osc.saveHint')}</p>
          </div>
        </CardContent>
      </Card>
    </TabsContent>
  </Tabs>
</div>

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

<Dialog bind:open={deleteOpen}>
  <DialogContent>
    <DialogHeader>
      <DialogTitle>{t('consumers.osc.ruleDeleteTitle')}</DialogTitle>
      <DialogDescription>{t('consumers.osc.ruleDeleteDescription')}</DialogDescription>
    </DialogHeader>
    <div class="rounded-lg border bg-muted/40 px-3 py-2.5">
      <p class="text-sm font-medium">{deleteTarget?.name}</p>
      <p class="mt-1 font-mono text-xs text-muted-foreground">{deleteTarget ? oscAddress(deleteTarget) : ''}</p>
    </div>
    <DialogFooter>
      <Button variant="outline" size="sm" onclick={() => (deleteOpen = false)}>{t('common.cancel')}</Button>
      <Button variant="destructive" size="sm" onclick={confirmDeleteRule}>{t('common.delete')}</Button>
    </DialogFooter>
  </DialogContent>
</Dialog>
