<script lang="ts">
  import type { Mapping, OSCRule } from '$lib/types';
  import { KINDS, PLATFORMS } from '$lib/types';
  import { t } from '$lib/i18n';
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
  import {
    Select,
    SelectContent,
    SelectItem,
    SelectTrigger,
    SelectValue
  } from '$lib/components/ui/select';
  import { Switch } from '$lib/components/ui/switch';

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

  const availableMappings = $derived(
    mappings.filter((mapping) => {
      if (rule.platform !== '*' && mapping.platform !== rule.platform) return false;
      if (rule.kind !== '*' && mapping.kind !== rule.kind) return false;
      return true;
    })
  );

  function clearUnavailableMapping(): void {
    if (!rule.mapping_id) return;
    if (!availableMappings.some((mapping) => mapping.id === rule.mapping_id)) {
      rule.mapping_id = '';
    }
  }

  function mappingLabel(): string {
    const mapping = mappings.find((item) => item.id === rule.mapping_id);
    return mapping?.name || t('consumers.osc.mappingAny');
  }

  function typeLabel(): string {
    if (rule.value_type === 'bool') return t('consumers.osc.valueTypeBool');
    if (rule.value_type === 'int') return t('consumers.osc.valueTypeInt');
    return t('consumers.osc.valueTypeFloat');
  }

  function changeType(type: 'bool' | 'int' | 'float'): void {
    rule.value_type = type;
    rule.value = type === 'bool' ? 'true' : type === 'int' ? '1' : '1.0';
    rule.reset_value = type === 'bool' ? 'false' : '0';
  }
</script>

<Dialog bind:open>
  <DialogContent class="sm:max-w-xl">
    <DialogHeader>
      <DialogTitle>{editing ? t('consumers.osc.dialogTitleEdit') : t('consumers.osc.dialogTitleNew')}</DialogTitle>
      <DialogDescription>{t('consumers.osc.dialogDescription')}</DialogDescription>
    </DialogHeader>

    <div class="max-h-[60vh] space-y-5 overflow-y-auto pr-1">
      <div class="flex items-center justify-between gap-4 rounded-lg border p-3">
        <div>
          <p class="text-sm font-medium">{t('consumers.osc.ruleEnabled')}</p>
          <p class="mt-0.5 text-xs text-muted-foreground">{t('consumers.osc.saveHint')}</p>
        </div>
        <Switch bind:checked={rule.enabled} aria-label={t('consumers.osc.ruleEnabled')} />
      </div>

      <div class="grid gap-4 sm:grid-cols-2">
        <div class="space-y-2 sm:col-span-2">
          <Label for="rule-name">{t('consumers.osc.ruleName')}</Label>
          <Input id="rule-name" bind:value={rule.name} placeholder={t('consumers.osc.ruleNamePlaceholder')} />
        </div>

        <div class="space-y-2">
          <Label for="rule-platform">{t('consumers.osc.rulePlatform')}</Label>
          <Select
            type="single"
            bind:value={rule.platform}
            onValueChange={() => clearUnavailableMapping()}
          >
            <SelectTrigger id="rule-platform">
              <SelectValue placeholder={t('consumers.osc.platformAny')}>{rule.platform === '*' ? t('consumers.osc.platformAny') : t(`platform.${rule.platform}`)}</SelectValue>
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="*" label={t('consumers.osc.platformAny')}>{t('consumers.osc.platformAny')}</SelectItem>
              {#each PLATFORMS as platform}
                <SelectItem value={platform} label={t(`platform.${platform}`)}>{t(`platform.${platform}`)}</SelectItem>
              {/each}
            </SelectContent>
          </Select>
        </div>

        <div class="space-y-2">
          <Label for="rule-kind">{t('consumers.osc.ruleKind')}</Label>
          <Select type="single" bind:value={rule.kind} onValueChange={() => clearUnavailableMapping()}>
            <SelectTrigger id="rule-kind">
              <SelectValue placeholder={t('consumers.osc.kindAny')}>{rule.kind === '*' ? t('consumers.osc.kindAny') : t(`kind.${rule.kind}`)}</SelectValue>
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="*" label={t('consumers.osc.kindAny')}>{t('consumers.osc.kindAny')}</SelectItem>
              {#each KINDS as kind}
                <SelectItem value={kind} label={t(`kind.${kind}`)}>{t(`kind.${kind}`)}</SelectItem>
              {/each}
            </SelectContent>
          </Select>
        </div>

        <div class="space-y-2 sm:col-span-2">
          <Label for="rule-mapping">{t('consumers.osc.ruleMapping')}</Label>
          <Select
            type="single"
            value={rule.mapping_id || '__any__'}
            onValueChange={(value: string) => (rule.mapping_id = value === '__any__' ? '' : value)}
          >
            <SelectTrigger id="rule-mapping" class="w-full">
              <SelectValue placeholder={t('consumers.osc.mappingAny')}>{mappingLabel()}</SelectValue>
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="__any__" label={t('consumers.osc.mappingAny')}>{t('consumers.osc.mappingAny')}</SelectItem>
              {#each availableMappings as mapping (mapping.id)}
                <SelectItem value={mapping.id} label={mapping.name}>{mapping.name}</SelectItem>
              {/each}
            </SelectContent>
          </Select>
          <p class="text-xs text-muted-foreground">
            {availableMappings.length === 0 ? t('consumers.osc.noMappings') : t('consumers.osc.ruleMappingHint')}
          </p>
        </div>
      </div>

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
              placeholder={rule.value_type === 'int' ? t('consumers.osc.valueHintInt') : t('consumers.osc.valueHintFloat')}
            />
          {/if}
        </div>

        <div class="space-y-2">
          <Label for="rule-reset-after">{t('consumers.osc.resetAfter')}</Label>
          <Input id="rule-reset-after" type="number" min="0" bind:value={rule.reset_after_ms} />
          <p class="text-xs text-muted-foreground">{t('consumers.osc.resetAfterHint')}</p>
        </div>

        <div class="space-y-2">
          <Label for="rule-reset-value">{t('consumers.osc.resetValue')}</Label>
          <Input id="rule-reset-value" bind:value={rule.reset_value} placeholder={t('consumers.osc.resetValueHint')} />
        </div>

        <div class="space-y-2 sm:col-span-2">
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
      <Button size="sm" onclick={onSave}>{t('common.save')}</Button>
    </DialogFooter>
  </DialogContent>
</Dialog>
