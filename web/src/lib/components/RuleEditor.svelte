<script lang="ts">
  import type { Mapping, OSCRule, OSCRuleValueType } from "$lib/types";
  import { t } from "$lib/i18n";
  import { Input } from "$lib/components/ui/input";
  import { wholeNumberText } from "$lib/utils";
  import {
    RULE_RESET_AFTER_MAX_MS,
    validateMatchFields,
    validOSCParamName,
    validOSCValue,
  } from "$lib/match-rule";
  import { Label } from "$lib/components/ui/label";
  import {
    Select,
    SelectContent,
    SelectItem,
    SelectTrigger,
    SelectValue,
  } from "$lib/components/ui/select";
  import MatchRuleFields from "$lib/components/MatchRuleFields.svelte";
  import OSCParameterInput from "$lib/components/OSCParameterInput.svelte";
  import RuleDialog from "$lib/components/RuleDialog.svelte";

  type Props = {
    open?: boolean;
    rule: OSCRule;
    mappings: Mapping[];
    parameters: string[];
    parameterTypes: Record<string, OSCRuleValueType>;
    editing: boolean;
    onSave: () => void;
    onCancel: () => void;
    onDelete?: () => void;
  };

  let {
    open = $bindable(false),
    rule,
    mappings,
    parameters,
    parameterTypes,
    editing,
    onSave,
    onCancel,
    onDelete,
  }: Props = $props();

  // Without auto reset there is no moment to send the reset value.
  const resetEnabled = $derived(rule.reset_after_ms > 0);
  const paramError = $derived.by(() => {
    const param = rule.param.trim();
    if (!param) return t("validation.param");
    if (!validOSCParamName(param)) return t("validation.paramName");
    return "";
  });
  const valueError = $derived(
    validOSCValue(rule.value_type, rule.value)
      ? ""
      : t("consumers.osc.invalidValue"),
  );
  const resetValueError = $derived(
    rule.reset_value.trim() && !validOSCValue(rule.value_type, rule.reset_value)
      ? t("consumers.osc.invalidValue")
      : "",
  );
  const resetAfterError = $derived(
    !Number.isFinite(rule.reset_after_ms) ||
      !Number.isInteger(rule.reset_after_ms) ||
      rule.reset_after_ms < 0 ||
      rule.reset_after_ms > RULE_RESET_AFTER_MAX_MS
      ? t("rule.resetAfterInvalid", { max: RULE_RESET_AFTER_MAX_MS })
      : "",
  );

  function typeLabel(): string {
    if (rule.value_type === "bool") return t("consumers.osc.valueTypeBool");
    if (rule.value_type === "int") return t("consumers.osc.valueTypeInt");
    return t("consumers.osc.valueTypeFloat");
  }

  // Integer values are strings in the config, so only their fraction is dropped.
  function dropIntFraction(field: "value" | "reset_value"): void {
    if (rule.value_type !== "int") return;
    rule[field] = wholeNumberText(rule[field]);
  }

  function changeType(type: "bool" | "int" | "float"): void {
    rule.value_type = type;
    rule.value = type === "bool" ? "true" : type === "int" ? "1" : "1.0";
    rule.reset_value = type === "bool" ? "false" : "0";
  }

  function selectParameter(parameter: string): void {
    const valueType = parameterTypes[parameter];
    if (valueType && valueType !== rule.value_type) {
      changeType(valueType);
    }
  }
</script>

<RuleDialog
  bind:open
  bind:enabled={rule.enabled}
  bind:name={rule.name}
  title={editing
    ? t("consumers.osc.dialogTitleEdit")
    : t("consumers.osc.dialogTitleNew")}
  description={t("consumers.osc.dialogDescription")}
  enabledLabel={t("rule.enabled")}
  enabledHint={t("rule.saveHint")}
  nameId="rule-name"
  nameLabel={t("rule.name")}
  namePlaceholder={t("rule.namePlaceholder")}
  {editing}
  saveDisabled={validateMatchFields(rule) !== null ||
    paramError !== "" ||
    valueError !== "" ||
    resetValueError !== "" ||
    resetAfterError !== ""}
  {onSave}
  {onCancel}
  {onDelete}
>
  <MatchRuleFields {rule} {mappings} idPrefix="rule" />

  <div class="h-px bg-border"></div>

  <div class="grid gap-4 sm:grid-cols-2">
    <div class="space-y-2">
      <Label for="rule-param">{t("consumers.osc.param")}</Label>
      <OSCParameterInput
        id="rule-param"
        bind:value={rule.param}
        {parameters}
        dialogOpen={open}
        onSelect={selectParameter}
        placeholder={t("consumers.osc.paramPlaceholder")}
        invalid={paramError !== ""}
      />
      {#if paramError}
        <p class="text-xs text-destructive">{paramError}</p>
      {:else}
        <p class="text-xs text-muted-foreground">
          {t("consumers.osc.paramHint")}
        </p>
      {/if}
    </div>

    <div class="space-y-2">
      <Label for="rule-type">{t("consumers.osc.valueType")}</Label>
      <Select
        type="single"
        value={rule.value_type}
        onValueChange={(value: string) =>
          changeType(value as "bool" | "int" | "float")}
      >
        <SelectTrigger id="rule-type" class="w-full">
          <SelectValue>{typeLabel()}</SelectValue>
        </SelectTrigger>
        <SelectContent>
          <SelectItem value="bool" label={t("consumers.osc.valueTypeBool")}>
            {t("consumers.osc.valueTypeBool")}
          </SelectItem>
          <SelectItem value="int" label={t("consumers.osc.valueTypeInt")}>
            {t("consumers.osc.valueTypeInt")}
          </SelectItem>
          <SelectItem value="float" label={t("consumers.osc.valueTypeFloat")}>
            {t("consumers.osc.valueTypeFloat")}
          </SelectItem>
        </SelectContent>
      </Select>
    </div>

    <div class="space-y-2">
      <Label for="rule-value">{t("consumers.osc.value")}</Label>
      {#if rule.value_type === "bool"}
        <Select type="single" bind:value={rule.value}>
          <SelectTrigger id="rule-value" class="w-full">
            <SelectValue>
              {rule.value === "true" ? "true" : "false"}
            </SelectValue>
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
          inputmode={rule.value_type === "int" ? "numeric" : "decimal"}
          onblur={() => dropIntFraction("value")}
          placeholder={rule.value_type === "int"
            ? t("consumers.osc.valueHintInt")
            : t("consumers.osc.valueHintFloat")}
          aria-invalid={valueError !== ""}
        />
      {/if}
      {#if valueError}
        <p class="text-xs text-destructive">{valueError}</p>
      {/if}
    </div>

    <div class="space-y-2">
      <Label for="rule-reset-after">{t("rule.resetAfter")}</Label>
      <Input
        id="rule-reset-after"
        type="number"
        min="0"
        max={RULE_RESET_AFTER_MAX_MS}
        step="1"
        bind:value={rule.reset_after_ms}
        onblur={() => {
          if (Number.isFinite(rule.reset_after_ms))
            rule.reset_after_ms = Math.trunc(rule.reset_after_ms);
        }}
        aria-invalid={resetAfterError !== ""}
      />
      {#if resetAfterError}
        <p class="text-xs text-destructive">{resetAfterError}</p>
      {:else}
        <p class="text-xs text-muted-foreground">{t("rule.resetAfterHint")}</p>
      {/if}
    </div>

    <div class="space-y-2">
      <Label for="rule-reset-value">{t("rule.resetValue")}</Label>
      {#if rule.value_type === "bool"}
        <Select
          type="single"
          bind:value={rule.reset_value}
          disabled={!resetEnabled}
        >
          <SelectTrigger
            id="rule-reset-value"
            class="w-full"
            aria-invalid={resetValueError !== ""}
          >
            <SelectValue>
              {rule.reset_value === "true" ? "true" : "false"}
            </SelectValue>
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
          inputmode={rule.value_type === "int" ? "numeric" : "decimal"}
          onblur={() => dropIntFraction("reset_value")}
          placeholder={rule.value_type === "int"
            ? t("consumers.osc.valueHintInt")
            : t("consumers.osc.valueHintFloat")}
          aria-invalid={resetValueError !== ""}
        />
      {/if}
      {#if resetValueError}
        <p class="text-xs text-destructive">{resetValueError}</p>
      {:else if !resetEnabled}
        <p class="text-xs text-muted-foreground">
          {t("rule.resetValueDisabledHint")}
        </p>
      {/if}
    </div>
  </div>
</RuleDialog>
