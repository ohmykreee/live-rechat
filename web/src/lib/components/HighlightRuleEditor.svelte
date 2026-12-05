<script lang="ts">
  import type { Mapping, WebHighlightRule } from '$lib/types';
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
  import MappingSelect from '$lib/components/MappingSelect.svelte';
  import { Switch } from '$lib/components/ui/switch';

  type Props = {
    open?: boolean;
    rule: WebHighlightRule;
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
      <DialogTitle>{editing ? t('consumers.web.highlightDialogEdit') : t('consumers.web.highlightDialogNew')}</DialogTitle>
      <DialogDescription>{t('consumers.web.highlightDialogDescription')}</DialogDescription>
    </DialogHeader>

    <div class="max-h-[60vh] space-y-5 overflow-y-auto pr-1">
      <div class="flex items-center gap-4 rounded-lg border p-3">
        <div>
          <p class="text-sm font-medium">{t('consumers.web.highlightRuleEnabled')}</p>
          <p class="mt-0.5 text-xs text-muted-foreground">{t('consumers.web.highlightSaveHint')}</p>
        </div>
        <Switch bind:checked={rule.enabled} aria-label={t('consumers.web.highlightRuleEnabled')} />
      </div>

      <div class="grid gap-4 sm:grid-cols-2">
        <div class="space-y-2 sm:col-span-2">
          <Label for="highlight-name">{t('consumers.web.highlightRuleName')}</Label>
          <Input id="highlight-name" bind:value={rule.name} placeholder={t('consumers.web.highlightRuleNamePlaceholder')} />
        </div>

        <div class="space-y-2 sm:col-span-2">
          <Label>{t('consumers.web.highlightPlatform')}</Label>
          <div class="flex flex-wrap gap-1.5" role="group" aria-label={t('consumers.web.highlightPlatform')}>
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
            <p class="text-xs text-destructive">{t('consumers.web.highlightPlatformRequired')}</p>
          {/if}
        </div>

        <div class="space-y-2 sm:col-span-2">
          <Label>{t('consumers.web.highlightKind')}</Label>
          <div class="flex flex-wrap gap-1.5" role="group" aria-label={t('consumers.web.highlightKind')}>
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
            <p class="text-xs text-destructive">{t('consumers.web.highlightKindRequired')}</p>
          {/if}
        </div>

        <div class="space-y-2 sm:col-span-2">
          <Label for="highlight-mapping">{t('consumers.web.highlightMapping')}</Label>
          <MappingSelect
            id="highlight-mapping"
            bind:value={rule.mapping_name}
            onchange={() => (rule.mapping_id = '')}
            {mappings}
            platforms={rule.platforms}
            kind={rule.kind}
            legacyId={rule.mapping_id}
            anyLabel={t('consumers.web.highlightMappingAny')}
          />
          <p class="text-xs text-muted-foreground">
            {availableMappings.length === 0 ? t('consumers.web.highlightNoMappings') : t('consumers.web.highlightMappingHint')}
          </p>
        </div>

        {#if rule.kind === 'message' || rule.kind === 'paid_top'}
          <div class="space-y-2 sm:col-span-2">
            <Label for="highlight-regex">{t('consumers.web.highlightRegex')}</Label>
            <Input
              id="highlight-regex"
              bind:value={rule.content_regex}
              class="font-mono"
              placeholder={t('consumers.web.highlightRegexPlaceholder')}
            />
            <p class="text-xs text-muted-foreground">
              {rule.kind === 'message' ? t('consumers.web.highlightMessageRegexHint') : t('consumers.web.highlightPaidTopRegexHint')}
            </p>
          </div>
        {/if}

        <div class="space-y-2 sm:col-span-2">
          <Label>{t('consumers.web.highlightAmount')}</Label>
          <div class="grid grid-cols-2 gap-3">
            <div class="space-y-1.5">
              <span class="text-xs text-muted-foreground">{t('consumers.web.highlightMinAmount')}</span>
              <Input type="number" min="0" step="0.01" bind:value={rule.min_amount} />
            </div>
            <div class="space-y-1.5">
              <span class="text-xs text-muted-foreground">{t('consumers.web.highlightMaxAmount')}</span>
              <Input type="number" min="0" step="0.01" bind:value={rule.max_amount} />
            </div>
          </div>
          <p class="text-xs text-muted-foreground">{t('consumers.web.highlightAmountHint')}</p>
        </div>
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
        disabled={rule.platforms.length === 0 || !rule.kind || (rule.kind === 'message' && !rule.content_regex.trim())}
        onclick={onSave}
      >{t('common.save')}</Button>
    </DialogFooter>
  </DialogContent>
</Dialog>
