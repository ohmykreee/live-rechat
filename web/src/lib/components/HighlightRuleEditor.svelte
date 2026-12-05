<script lang="ts">
  import type { Mapping, WebHighlightRule } from '$lib/types';
  import { t } from '$lib/i18n';
  import MatchRuleFields from '$lib/components/MatchRuleFields.svelte';
  import RuleDialog from '$lib/components/RuleDialog.svelte';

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
</script>

<RuleDialog
  bind:open
  bind:enabled={rule.enabled}
  bind:name={rule.name}
  title={editing ? t('consumers.web.highlightDialogEdit') : t('consumers.web.highlightDialogNew')}
  description={t('consumers.web.highlightDialogDescription')}
  enabledLabel={t('rule.enabled')}
  enabledHint={t('rule.saveHint')}
  nameId="highlight-name"
  nameLabel={t('rule.name')}
  namePlaceholder={t('consumers.osc.ruleNamePlaceholder')}
  {editing}
  saveDisabled={rule.platforms.length === 0 || !rule.kind || (rule.kind === 'message' && !rule.content_regex.trim())}
  {onSave}
  {onCancel}
  {onDelete}
>
  <MatchRuleFields rule={rule} {mappings} idPrefix="highlight" />
</RuleDialog>
