<script lang="ts">
  import type {
    Mapping,
    VTSHotkey,
    VTSParameterInfo,
    VTSRule,
  } from "$lib/types";
  import { t } from "$lib/i18n";
  import {
    RULE_RESET_AFTER_MAX_MS,
    validateMatchFields,
  } from "$lib/match-rule";
  import {
    type VTSSelectOption,
    validVTSHotkeyID,
    validVTSParameterName,
    validVTSValue,
    VTS_VALUE_LIMIT,
  } from "$lib/vts";
  import { Button } from "$lib/components/ui/button";
  import { Input } from "$lib/components/ui/input";
  import { Label } from "$lib/components/ui/label";
  import MatchRuleFields from "$lib/components/MatchRuleFields.svelte";
  import RuleDialog from "$lib/components/RuleDialog.svelte";
  import VTSAssetSelect from "$lib/components/VTSAssetSelect.svelte";

  type Props = {
    open?: boolean;
    rule: VTSRule;
    mappings: Mapping[];
    hotkeys: VTSHotkey[];
    parameters: VTSParameterInfo[];
    editing: boolean;
    onSave: () => void;
    onCancel: () => void;
    onDelete?: () => void;
  };

  let {
    open = $bindable(false),
    rule,
    mappings,
    hotkeys,
    parameters,
    editing,
    onSave,
    onCancel,
    onDelete,
  }: Props = $props();

  const hotkeyOptions = $derived.by<VTSSelectOption[]>(() => {
    const options = hotkeys.map((hotkey) => ({
      value: hotkey.hotkey_id,
      label: hotkey.name
        ? `${hotkey.name} · ${hotkey.type || t("consumers.vts.hotkey")}`
        : hotkey.hotkey_id,
    }));
    if (
      rule.hotkey_id &&
      !options.some((option) => option.value === rule.hotkey_id)
    ) {
      options.unshift({
        value: rule.hotkey_id,
        label: t("consumers.vts.hotkeyStale", { id: rule.hotkey_id }),
      });
    }
    return options;
  });

  const parameterOptions = $derived.by<VTSSelectOption[]>(() => {
    const options = parameters.map((parameter) => ({
      value: parameter.name,
      label:
        parameter.custom && parameter.added_by
          ? `${parameter.name} · ${parameter.added_by}`
          : parameter.name,
    }));
    if (
      rule.parameter_name &&
      !options.some((option) => option.value === rule.parameter_name)
    ) {
      options.unshift({
        value: rule.parameter_name,
        label: t("consumers.vts.parameterStale", { name: rule.parameter_name }),
      });
    }
    return options;
  });

  const hotkeyError = $derived.by(() => {
    if (rule.action !== "hotkey") return "";
    if (!rule.hotkey_id) return t("consumers.vts.hotkeyRequired");
    if (!validVTSHotkeyID(rule.hotkey_id))
      return t("consumers.vts.hotkeyInvalid");
    return "";
  });
  const parameterError = $derived.by(() => {
    if (rule.action !== "parameter") return "";
    if (!rule.parameter_name) return t("consumers.vts.parameterRequired");
    if (!validVTSParameterName(rule.parameter_name))
      return t("consumers.vts.parameterInvalid");
    return "";
  });
  const valueError = $derived.by(() => {
    if (rule.action !== "parameter") return "";
    return validVTSValue(rule.value)
      ? ""
      : t("consumers.vts.valueInvalid", { limit: VTS_VALUE_LIMIT });
  });
  const resetEnabled = $derived(rule.reset_after_ms > 0);
  const resetAfterError = $derived.by(() => {
    if (
      !Number.isFinite(rule.reset_after_ms) ||
      !Number.isInteger(rule.reset_after_ms) ||
      rule.reset_after_ms < 0 ||
      rule.reset_after_ms > RULE_RESET_AFTER_MAX_MS
    ) {
      return t("rule.resetAfterInvalid", { max: RULE_RESET_AFTER_MAX_MS });
    }
    return "";
  });
  const resetValueError = $derived.by(() => {
    if (rule.action !== "parameter") return "";
    return validVTSValue(rule.reset_value)
      ? ""
      : t("consumers.vts.resetValueInvalid", { limit: VTS_VALUE_LIMIT });
  });
</script>

{#snippet resetAfterField(hint: string)}
  <div class="space-y-2">
    <Label for="vts-rule-reset-after">{t("rule.resetAfter")}</Label>
    <Input
      id="vts-rule-reset-after"
      type="number"
      min="0"
      max={RULE_RESET_AFTER_MAX_MS}
      step="1"
      bind:value={rule.reset_after_ms}
      onblur={() => {
        if (Number.isFinite(rule.reset_after_ms)) {
          rule.reset_after_ms = Math.trunc(rule.reset_after_ms);
        }
      }}
      aria-invalid={resetAfterError !== ""}
    />
    {#if resetAfterError}
      <p class="text-xs text-destructive">{resetAfterError}</p>
    {:else}
      <p class="text-xs text-muted-foreground">{hint}</p>
    {/if}
  </div>
{/snippet}

<RuleDialog
  bind:open
  bind:enabled={rule.enabled}
  bind:name={rule.name}
  title={editing
    ? t("consumers.vts.dialogTitleEdit")
    : t("consumers.vts.dialogTitleNew")}
  description={t("consumers.vts.dialogDescription")}
  enabledLabel={t("rule.enabled")}
  enabledHint={t("rule.saveHint")}
  nameId="vts-rule-name"
  nameLabel={t("rule.name")}
  namePlaceholder={t("consumers.vts.ruleNamePlaceholder")}
  {editing}
  saveDisabled={validateMatchFields(rule) !== null ||
    hotkeyError !== "" ||
    parameterError !== "" ||
    valueError !== "" ||
    resetAfterError !== "" ||
    resetValueError !== ""}
  {onSave}
  {onCancel}
  {onDelete}
>
  <MatchRuleFields {rule} {mappings} idPrefix="vts-rule" />

  <div class="h-px bg-border"></div>

  <div class="space-y-4">
    <div class="space-y-2">
      <Label>{t("consumers.vts.action")}</Label>
      <div
        class="flex flex-wrap gap-1.5"
        role="group"
        aria-label={t("consumers.vts.action")}
      >
        <Button
          type="button"
          size="sm"
          variant={rule.action === "hotkey" ? "default" : "outline"}
          class="h-7 rounded-full px-3 text-xs"
          aria-pressed={rule.action === "hotkey"}
          onclick={() => (rule.action = "hotkey")}
        >
          {t("consumers.vts.actionHotkey")}
        </Button>
        <Button
          type="button"
          size="sm"
          variant={rule.action === "parameter" ? "default" : "outline"}
          class="h-7 rounded-full px-3 text-xs"
          aria-pressed={rule.action === "parameter"}
          onclick={() => (rule.action = "parameter")}
        >
          {t("consumers.vts.actionParameter")}
        </Button>
      </div>
    </div>

    {#if rule.action === "hotkey"}
      <div class="grid gap-4 sm:grid-cols-2">
        <div class="space-y-2">
          <Label for="vts-rule-hotkey">{t("consumers.vts.hotkey")}</Label>
          <VTSAssetSelect
            id="vts-rule-hotkey"
            bind:value={rule.hotkey_id}
            options={hotkeyOptions}
            placeholder={t("consumers.vts.hotkeyPlaceholder")}
            searchPlaceholder={t("consumers.vts.searchHotkeys")}
            emptyLabel={t("consumers.vts.hotkeyEmpty")}
            noMatchLabel={t("consumers.vts.noMatchingOptions")}
            disabled={hotkeyOptions.length === 0}
            invalid={hotkeyError !== ""}
          />
          {#if hotkeyError}
            <p class="text-xs text-destructive">{hotkeyError}</p>
          {:else}
            <p class="text-xs text-muted-foreground">
              {t("consumers.vts.hotkeyHint")}
            </p>
          {/if}
        </div>
        {@render resetAfterField(t("consumers.vts.hotkeyResetHint"))}
      </div>
    {:else}
      <div class="grid gap-4 sm:grid-cols-2">
        <div class="space-y-2">
          <Label for="vts-rule-parameter">{t("consumers.vts.parameter")}</Label>
          <VTSAssetSelect
            id="vts-rule-parameter"
            bind:value={rule.parameter_name}
            options={parameterOptions}
            placeholder={t("consumers.vts.parameterPlaceholder")}
            searchPlaceholder={t("consumers.vts.searchParameters")}
            emptyLabel={t("consumers.vts.parameterEmpty")}
            noMatchLabel={t("consumers.vts.noMatchingOptions")}
            disabled={parameterOptions.length === 0}
            invalid={parameterError !== ""}
          />
          {#if parameterError}
            <p class="text-xs text-destructive">{parameterError}</p>
          {/if}
        </div>
        <div class="space-y-2">
          <Label for="vts-rule-value">{t("consumers.vts.value")}</Label>
          <Input
            id="vts-rule-value"
            type="number"
            step="0.01"
            min={-VTS_VALUE_LIMIT}
            max={VTS_VALUE_LIMIT}
            bind:value={rule.value}
            aria-invalid={valueError !== ""}
          />
          {#if valueError}
            <p class="text-xs text-destructive">{valueError}</p>
          {:else}
            <p class="text-xs text-muted-foreground">
              {t("consumers.vts.valueHint", { limit: VTS_VALUE_LIMIT })}
            </p>
          {/if}
        </div>
        {@render resetAfterField(t("rule.resetAfterHint"))}
        <div class="space-y-2">
          <Label for="vts-rule-reset-value">{t("rule.resetValue")}</Label>
          <Input
            id="vts-rule-reset-value"
            type="number"
            step="0.01"
            min={-VTS_VALUE_LIMIT}
            max={VTS_VALUE_LIMIT}
            bind:value={rule.reset_value}
            disabled={!resetEnabled}
            aria-invalid={resetValueError !== ""}
          />
          {#if resetValueError}
            <p class="text-xs text-destructive">{resetValueError}</p>
          {:else if !resetEnabled}
            <p class="text-xs text-muted-foreground">
              {t("rule.resetValueDisabledHint")}
            </p>
          {/if}
        </div>
      </div>
      <p class="text-xs text-muted-foreground">
        {t("consumers.vts.parameterHint")}
      </p>
    {/if}
  </div>
</RuleDialog>
