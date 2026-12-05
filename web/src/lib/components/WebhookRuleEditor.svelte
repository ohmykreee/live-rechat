<script lang="ts">
  import type { Mapping, WebhookRule } from '$lib/types';
  import { KINDS, PLATFORMS } from '$lib/types';
  import { t } from '$lib/i18n';
  import { contentRegexApplies, selectableMappings } from '$lib/match-rule';
  import {
    Dialog,
    DialogContent,
    DialogDescription,
    DialogFooter,
    DialogHeader,
    DialogTitle
  } from '$lib/components/ui/dialog';
  import { Button } from '$lib/components/ui/button';
  import { Input } from '$lib/components/ui/input';
  import { Label } from '$lib/components/ui/label';
  import { Switch } from '$lib/components/ui/switch';
  import MappingSelect from '$lib/components/MappingSelect.svelte';

  type Props = {
    open?: boolean;
    rule: WebhookRule;
    mappings: Mapping[];
    editing: boolean;
    onSave: () => void;
    onCancel: () => void;
    onDelete?: () => void;
  };

  let { open = $bindable(false), rule, mappings, editing, onSave, onCancel, onDelete }: Props = $props();

  const availableMappings = $derived(selectableMappings(mappings, rule.platforms, rule.kind));

  function clearUnavailableMapping(): void {
    if (!rule.mapping_name) return;
    if (!availableMappings.some((mapping) => mapping.name === rule.mapping_name)) {
      rule.mapping_name = '';
      rule.mapping_id = '';
    }
  }

  function togglePlatform(value: string): void {
    rule.platforms = rule.platforms.includes(value)
      ? rule.platforms.filter((item) => item !== value)
      : [...rule.platforms, value];
    clearUnavailableMapping();
  }

  function selectKind(value: string): void {
    rule.kind = value;
    if (!contentRegexApplies(value)) {
      rule.content_regex = '';
    }
    clearUnavailableMapping();
  }
</script>

<Dialog bind:open>
  <DialogContent class="sm:max-w-xl">
    <DialogHeader>
      <DialogTitle>{editing ? t('consumers.webhook.dialogTitleEdit') : t('consumers.webhook.dialogTitleNew')}</DialogTitle>
      <DialogDescription>{t('consumers.webhook.dialogDescription')}</DialogDescription>
    </DialogHeader>

    <div class="max-h-[60vh] space-y-5 overflow-y-auto pr-1">
      <div class="flex items-center gap-4 rounded-lg border p-3">
        <div>
          <p class="text-sm font-medium">{t('consumers.webhook.ruleEnabled')}</p>
          <p class="mt-0.5 text-xs text-muted-foreground">{t('consumers.webhook.saveHint')}</p>
        </div>
        <Switch bind:checked={rule.enabled} aria-label={t('consumers.webhook.ruleEnabled')} />
      </div>

      <div class="grid gap-4 sm:grid-cols-2">
        <div class="space-y-2 sm:col-span-2">
          <Label for="webhook-rule-name">{t('consumers.webhook.ruleName')}</Label>
          <Input
            id="webhook-rule-name"
            bind:value={rule.name}
            placeholder={t('consumers.webhook.ruleNamePlaceholder')}
          />
        </div>

        <div class="space-y-2 sm:col-span-2">
          <Label for="webhook-rule-url">{t('consumers.webhook.url')}</Label>
          <Input
            id="webhook-rule-url"
            type="url"
            bind:value={rule.url}
            class="font-mono"
            placeholder={t('consumers.webhook.urlPlaceholder')}
            autocomplete="off"
            spellcheck="false"
          />
          <p class="text-xs text-muted-foreground">{t('consumers.webhook.urlHint')}</p>
        </div>

        <div class="space-y-2 sm:col-span-2">
          <div class="flex flex-wrap items-center justify-between gap-1">
            <Label>{t('consumers.osc.rulePlatform')}</Label>
            <span class="text-[11px] text-muted-foreground">{t('consumers.osc.scopeMultiHint')}</span>
          </div>
          <div class="flex flex-wrap gap-1.5" role="group" aria-label={t('consumers.osc.rulePlatform')}>
            {#each PLATFORMS as platform}
              <Button
                type="button"
                size="sm"
                variant={rule.platforms.includes(platform) ? 'default' : 'outline'}
                class="h-7 rounded-full px-3 text-xs"
                aria-pressed={rule.platforms.includes(platform)}
                onclick={() => togglePlatform(platform)}
              >
                {t(`platform.${platform}`)}
              </Button>
            {/each}
          </div>
          {#if rule.platforms.length === 0}
            <p class="text-xs text-destructive">{t('consumers.webhook.platformRequired')}</p>
          {/if}
        </div>

        <div class="space-y-2 sm:col-span-2">
          <div class="flex flex-wrap items-center justify-between gap-1">
            <Label>{t('consumers.osc.ruleKind')}</Label>
            <span class="text-[11px] text-muted-foreground">{t('consumers.osc.kindSingleHint')}</span>
          </div>
          <div class="flex flex-wrap gap-1.5" role="group" aria-label={t('consumers.osc.ruleKind')}>
            {#each KINDS as kind}
              <Button
                type="button"
                size="sm"
                variant={rule.kind === kind ? 'default' : 'outline'}
                class="h-7 rounded-full px-3 text-xs"
                aria-pressed={rule.kind === kind}
                onclick={() => selectKind(kind)}
              >
                {t(`kind.${kind}`)}
              </Button>
            {/each}
          </div>
          {#if !rule.kind}
            <p class="text-xs text-destructive">{t('consumers.webhook.kindRequired')}</p>
          {/if}
        </div>

        <div class="space-y-2 sm:col-span-2">
          <Label for="webhook-rule-mapping">{t('consumers.osc.ruleMapping')}</Label>
          <MappingSelect
            id="webhook-rule-mapping"
            bind:value={rule.mapping_name}
            onchange={() => (rule.mapping_id = '')}
            {mappings}
            platforms={rule.platforms}
            kind={rule.kind}
            legacyId={rule.mapping_id}
            anyLabel={t('consumers.osc.mappingAny')}
          />
          <p class="text-xs text-muted-foreground">
            {availableMappings.length === 0 ? t('consumers.osc.noMappings') : t('consumers.osc.ruleMappingHint')}
          </p>
        </div>

        {#if rule.kind === 'message' || rule.kind === 'paid_top'}
          <div class="space-y-2 sm:col-span-2">
            <Label for="webhook-rule-regex">{t('consumers.osc.contentRegex')}</Label>
            <Input
              id="webhook-rule-regex"
              bind:value={rule.content_regex}
              class="font-mono"
              placeholder={t('consumers.osc.contentRegexPlaceholder')}
            />
            <p class="text-xs text-muted-foreground">
              {rule.kind === 'message' ? t('consumers.osc.messageRegexHint') : t('consumers.osc.paidTopRegexHint')}
            </p>
          </div>
        {/if}
      </div>

      <div class="h-px bg-border"></div>

      <div class="space-y-2">
        <Label>{t('consumers.osc.amountHint')}</Label>
        <div class="grid grid-cols-2 gap-3">
          <div class="space-y-1.5">
            <span class="text-xs text-muted-foreground">{t('consumers.osc.minAmount')}</span>
            <Input type="number" min="0" step="0.01" bind:value={rule.min_amount} />
          </div>
          <div class="space-y-1.5">
            <span class="text-xs text-muted-foreground">{t('consumers.osc.maxAmount')}</span>
            <Input type="number" min="0" step="0.01" bind:value={rule.max_amount} />
          </div>
        </div>
        <p class="text-xs text-muted-foreground">{t('consumers.webhook.payloadNote')}</p>
      </div>
    </div>

    <DialogFooter>
      {#if editing && onDelete}
        <Button variant="ghost" size="sm" class="mr-auto text-destructive hover:text-destructive" onclick={() => onDelete?.()}>
          {t('common.delete')}
        </Button>
      {/if}
      <Button variant="outline" size="sm" onclick={onCancel}>{t('common.cancel')}</Button>
      <Button
        size="sm"
        disabled={rule.platforms.length === 0 || !rule.kind || !rule.url.trim() || (rule.kind === 'message' && !rule.content_regex.trim())}
        onclick={onSave}
      >{t('common.save')}</Button>
    </DialogFooter>
  </DialogContent>
</Dialog>
