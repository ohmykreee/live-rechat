<script lang="ts">
  import type { Mapping, WebhookRule } from "$lib/types";
  import { t } from "$lib/i18n";
  import { Input } from "$lib/components/ui/input";
  import { Label } from "$lib/components/ui/label";
  import { validateMatchFields, validWebhookURL } from "$lib/match-rule";
  import MatchRuleFields from "$lib/components/MatchRuleFields.svelte";
  import RuleDialog from "$lib/components/RuleDialog.svelte";

  type Props = {
    open?: boolean;
    rule: WebhookRule;
    mappings: Mapping[];
    editing: boolean;
    onSave: () => void;
    onCancel: () => void;
    onDelete?: () => void;
  };

  let {
    open = $bindable(false),
    rule,
    mappings,
    editing,
    onSave,
    onCancel,
    onDelete,
  }: Props = $props();

  const urlError = $derived.by(() => {
    const url = rule.url.trim();
    if (!url) return t("consumers.webhook.urlRequired");
    if (!validWebhookURL(url)) return t("consumers.webhook.urlInvalid");
    return "";
  });
</script>

<RuleDialog
  bind:open
  bind:enabled={rule.enabled}
  bind:name={rule.name}
  title={editing
    ? t("consumers.webhook.dialogTitleEdit")
    : t("consumers.webhook.dialogTitleNew")}
  description={t("consumers.webhook.dialogDescription")}
  enabledLabel={t("rule.enabled")}
  enabledHint={t("rule.saveHint")}
  nameId="webhook-rule-name"
  nameLabel={t("rule.name")}
  namePlaceholder={t("consumers.webhook.ruleNamePlaceholder")}
  {editing}
  saveDisabled={validateMatchFields(rule) !== null || urlError !== ""}
  {onSave}
  {onCancel}
  {onDelete}
>
  <MatchRuleFields {rule} {mappings} idPrefix="webhook-rule" />

  <div class="h-px bg-border"></div>

  <div class="grid gap-4 sm:grid-cols-2">
    <div class="space-y-2 sm:col-span-2">
      <Label for="webhook-rule-url">{t("consumers.webhook.url")}</Label>
      <Input
        id="webhook-rule-url"
        type="url"
        bind:value={rule.url}
        class="font-mono"
        placeholder={t("consumers.webhook.urlPlaceholder")}
        autocomplete="off"
        spellcheck="false"
        aria-invalid={urlError !== ""}
      />
      {#if urlError}
        <p class="text-xs text-destructive">{urlError}</p>
      {:else}
        <p class="text-xs text-muted-foreground">
          {t("consumers.webhook.urlHint")}
        </p>
      {/if}
    </div>
  </div>

  <p class="text-xs text-muted-foreground">
    {t("consumers.webhook.payloadNote")}
  </p>
</RuleDialog>
