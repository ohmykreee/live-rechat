<script lang="ts">
  import type { Mapping, OSCRule } from '$lib/types';
  import { t } from '$lib/i18n';
  import { Input } from '$lib/components/ui/input';
  import { wholeNumberText } from '$lib/utils';
  import { Label } from '$lib/components/ui/label';
  import {
    Select,
    SelectContent,
    SelectItem,
    SelectTrigger,
    SelectValue
  } from '$lib/components/ui/select';
  import MatchRuleFields from '$lib/components/MatchRuleFields.svelte';
  import RuleDialog from '$lib/components/RuleDialog.svelte';

  type Props = {
    open?: boolean;
    rule: OSCRule;
    mappings: Mapping[];
    editing: boolean;
    onSave: () => void;
    onCancel: () => void;
    onDelete?: () => void;
  };

  let { open = $bindable(false), rule, mappings, editing, onSave, onCancel, onDelete }: Props = $props();

  // Without auto reset there is no moment to send the reset value.
  const resetEnabled = $derived(rule.reset_after_ms > 0);

  function typeLabel(): string {
    if (rule.value_type === 'bool') return t('consumers.osc.valueTypeBool');
    if (rule.value_type === 'int') return t('consumers.osc.valueTypeInt');
    return t('consumers.osc.valueTypeFloat');
  }

  // Integer values are strings in the config, so only their fraction is dropped.
  function dropIntFraction(field: 'value' | 'reset_value'): void {
    if (rule.value_type !== 'int') return;
    rule[field] = wholeNumberText(rule[field]);
  }

  function changeType(type: 'bool' | 'int' | 'float'): void {
    rule.value_type = type;
    rule.value = type === 'bool' ? 'true' : type === 'int' ? '1' : '1.0';
    rule.reset_value = type === 'bool' ? 'false' : '0';
  }
</script>

<RuleDialog
  bind:open
  bind:enabled={rule.enabled}
  bind:name={rule.name}
  title={editing ? t('consumers.osc.dialogTitleEdit') : t('consumers.osc.dialogTitleNew')}
  description={t('consumers.osc.dialogDescription')}
  enabledLabel={t('rule.enabled')}
  enabledHint={t('rule.saveHint')}
  nameId="rule-name"
  nameLabel={t('rule.name')}
  namePlaceholder={t('rule.namePlaceholder')}
  {editing}
  saveDisabled={rule.platforms.length === 0 || !rule.kind || (rule.kind === 'message' && !rule.content_regex.trim())}
  {onSave}
  {onCancel}
  {onDelete}
>
  <MatchRuleFields rule={rule} {mappings} idPrefix="rule" />

  <div class="h-px bg-border"></div>

  <div class="grid gap-4 sm:grid-cols-2">
    <div class="space-y-2">
      <Label for="rule-param">{t('consumers.osc.param')}</Label>
      <Input id="rule-param" bind:value={rule.param} placeholder={t('consumers.osc.paramPlaceholder')} class="font-mono" />
      <p class="text-xs text-muted-foreground">{t('consumers.osc.paramHint')}</p>
    </div>

    <div class="space-y-2">
      <Label for="rule-type">{t('consumers.osc.valueType')}</Label>
      <Select
        type="single"
        value={rule.value_type}
        onValueChange={(value: string) => changeType(value as 'bool' | 'int' | 'float')}
      >
        <SelectTrigger id="rule-type" class="w-full">
          <SelectValue>{typeLabel()}</SelectValue>
        </SelectTrigger>
        <SelectContent>
          <SelectItem value="bool" label={t('consumers.osc.valueTypeBool')}>{t('consumers.osc.valueTypeBool')}</SelectItem>
          <SelectItem value="int" label={t('consumers.osc.valueTypeInt')}>{t('consumers.osc.valueTypeInt')}</SelectItem>
          <SelectItem value="float" label={t('consumers.osc.valueTypeFloat')}>{t('consumers.osc.valueTypeFloat')}</SelectItem>
        </SelectContent>
      </Select>
    </div>

    <div class="space-y-2">
      <Label for="rule-value">{t('consumers.osc.value')}</Label>
      {#if rule.value_type === 'bool'}
        <Select type="single" bind:value={rule.value}>
          <SelectTrigger id="rule-value" class="w-full">
            <SelectValue>{rule.value === 'true' ? 'true' : 'false'}</SelectValue>
          </SelectTrigger>
          <SelectContent>
            <SelectItem value="true" label="true">true</SelectItem>
            <SelectItem value="false" label="false">false</SelectItem>
          </SelectContent>
        </Select>
      {:else}
        <Input
          id="rule-value"
          bind:value={rule.value}
          inputmode={rule.value_type === 'int' ? 'numeric' : 'decimal'}
          onblur={() => dropIntFraction('value')}
          placeholder={rule.value_type === 'int' ? t('consumers.osc.valueHintInt') : t('consumers.osc.valueHintFloat')}
        />
      {/if}
    </div>

    <div class="space-y-2">
      <Label for="rule-reset-after">{t('consumers.osc.resetAfter')}</Label>
      <Input
        id="rule-reset-after"
        type="number"
        min="0"
        max="3600000"
        step="1"
        bind:value={rule.reset_after_ms}
        onblur={() => {
          if (Number.isFinite(rule.reset_after_ms)) rule.reset_after_ms = Math.trunc(rule.reset_after_ms);
        }}
      />
      <p class="text-xs text-muted-foreground">{t('consumers.osc.resetAfterHint')}</p>
    </div>

    <div class="space-y-2">
      <Label for="rule-reset-value">{t('consumers.osc.resetValue')}</Label>
      {#if rule.value_type === 'bool'}
        <Select type="single" bind:value={rule.reset_value} disabled={!resetEnabled}>
          <SelectTrigger id="rule-reset-value" class="w-full">
            <SelectValue>{rule.reset_value === 'true' ? 'true' : 'false'}</SelectValue>
          </SelectTrigger>
          <SelectContent>
            <SelectItem value="true" label="true">true</SelectItem>
            <SelectItem value="false" label="false">false</SelectItem>
          </SelectContent>
        </Select>
      {:else}
        <Input
          id="rule-reset-value"
          bind:value={rule.reset_value}
          disabled={!resetEnabled}
          inputmode={rule.value_type === 'int' ? 'numeric' : 'decimal'}
          onblur={() => dropIntFraction('reset_value')}
          placeholder={rule.value_type === 'int' ? t('consumers.osc.valueHintInt') : t('consumers.osc.valueHintFloat')}
        />
      {/if}
      {#if !resetEnabled}
        <p class="text-xs text-muted-foreground">{t('consumers.osc.resetValueDisabledHint')}</p>
      {/if}
    </div>
  </div>
</RuleDialog>
