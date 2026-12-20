<script lang="ts">
  import type { Mapping } from "$lib/types";
  import type { MatchRuleForm } from "$lib/match-rule";
  import { KINDS, PLATFORMS } from "$lib/types";
  import { t } from "$lib/i18n";
  import {
    contentRegexApplies,
    selectableMappings,
    validRuleKind,
  } from "$lib/match-rule";
  import { Button } from "$lib/components/ui/button";
  import { Input } from "$lib/components/ui/input";
  import { Label } from "$lib/components/ui/label";
  import MappingSelect from "$lib/components/MappingSelect.svelte";

  type Props = {
    rule: MatchRuleForm;
    mappings: Mapping[];
    idPrefix: string;
  };

  let { rule, mappings, idPrefix }: Props = $props();

  const availableMappings = $derived(
    selectableMappings(mappings, rule.platforms, rule.kind),
  );
  const mappingHint = $derived(
    availableMappings.length === 0
      ? t("rule.mappingEmpty")
      : t("rule.mappingHint"),
  );
  const platformInvalid = $derived(rule.platforms.length === 0);
  const kindInvalid = $derived(!validRuleKind(rule.kind));
  const regexError = $derived.by(() => {
    if (!contentRegexApplies(rule.kind)) return "";
    if (rule.kind === "message" && !rule.content_regex.trim())
      return t("rule.regexRequired");
    if (rule.content_regex.trim()) {
      try {
        new RegExp(rule.content_regex);
      } catch {
        return t("rule.regexInvalid");
      }
    }
    return "";
  });
  const amountError = $derived.by(() => {
    if (!Number.isFinite(rule.min_amount) || !Number.isFinite(rule.max_amount))
      return t("validation.amount");
    if (rule.min_amount < 0 || rule.max_amount < 0)
      return t("validation.amount");
    if (rule.max_amount > 0 && rule.min_amount > rule.max_amount)
      return t("validation.amountFlow");
    return "";
  });

  function clearUnavailableMapping(): void {
    if (!rule.mapping_name) return;
    if (
      !availableMappings.some((mapping) => mapping.name === rule.mapping_name)
    ) {
      rule.mapping_name = "";
      rule.mapping_id = "";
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
      rule.content_regex = "";
    }
    clearUnavailableMapping();
  }
</script>

<div class="grid gap-4 sm:grid-cols-2">
  <div class="space-y-2 sm:col-span-2">
    <div class="flex flex-wrap items-center justify-between gap-1">
      <Label>{t("rule.platform")}</Label>
      <span class="text-[11px] text-muted-foreground">
        {t("rule.platformHint")}
      </span>
    </div>
    <div
      class="flex flex-wrap gap-1.5"
      role="group"
      aria-label={t("rule.platform")}
    >
      {#each PLATFORMS as platform}
        <Button
          type="button"
          size="sm"
          variant={rule.platforms.includes(platform) ? "default" : "outline"}
          class="h-7 rounded-full px-3 text-xs"
          aria-pressed={rule.platforms.includes(platform)}
          onclick={() => togglePlatform(platform)}
        >
          {t(`platform.${platform}`)}
        </Button>
      {/each}
    </div>
    {#if platformInvalid}
      <p class="text-xs text-destructive">{t("rule.platformRequired")}</p>
    {/if}
  </div>

  <div class="space-y-2 sm:col-span-2">
    <div class="flex flex-wrap items-center justify-between gap-1">
      <Label>{t("rule.kind")}</Label>
      <span class="text-[11px] text-muted-foreground">
        {t("rule.kindHint")}
      </span>
    </div>
    <div
      class="flex flex-wrap gap-1.5"
      role="group"
      aria-label={t("rule.kind")}
    >
      {#each KINDS as kind}
        <Button
          type="button"
          size="sm"
          variant={rule.kind === kind ? "default" : "outline"}
          class="h-7 rounded-full px-3 text-xs"
          aria-pressed={rule.kind === kind}
          onclick={() => selectKind(kind)}
        >
          {t(`kind.${kind}`)}
        </Button>
      {/each}
    </div>
    {#if kindInvalid}
      <p class="text-xs text-destructive">{t("rule.kindRequired")}</p>
    {/if}
  </div>

  <div class="space-y-2 sm:col-span-2">
    <Label for="{idPrefix}-mapping">{t("rule.mapping")}</Label>
    <MappingSelect
      id="{idPrefix}-mapping"
      bind:value={rule.mapping_name}
      onchange={() => (rule.mapping_id = "")}
      {mappings}
      platforms={rule.platforms}
      kind={rule.kind}
      legacyId={rule.mapping_id}
      anyLabel={t("rule.mappingAny")}
    />
    <p class="text-xs text-muted-foreground">{mappingHint}</p>
  </div>

  {#if contentRegexApplies(rule.kind)}
    <div class="space-y-2 sm:col-span-2">
      <Label for="{idPrefix}-regex">{t("rule.contentRegex")}</Label>
      <Input
        id="{idPrefix}-regex"
        bind:value={rule.content_regex}
        class="font-mono"
        placeholder={t("rule.contentRegexPlaceholder")}
        aria-invalid={regexError !== ""}
      />
      {#if regexError}
        <p class="text-xs text-destructive">{regexError}</p>
      {:else}
        <p class="text-xs text-muted-foreground">
          {rule.kind === "message"
            ? t("rule.messageRegexHint")
            : t("rule.paidTopRegexHint")}
        </p>
      {/if}
    </div>
  {/if}

  <div class="space-y-2 sm:col-span-2">
    <Label>{t("rule.amount")}</Label>
    <div class="grid grid-cols-2 gap-3">
      <div class="space-y-1.5">
        <span class="text-xs text-muted-foreground">{t("rule.minAmount")}</span>
        <Input
          type="number"
          min="0"
          step="0.01"
          bind:value={rule.min_amount}
          aria-invalid={amountError !== ""}
        />
      </div>
      <div class="space-y-1.5">
        <span class="text-xs text-muted-foreground">{t("rule.maxAmount")}</span>
        <Input
          type="number"
          min="0"
          step="0.01"
          bind:value={rule.max_amount}
          aria-invalid={amountError !== ""}
        />
      </div>
    </div>
    {#if amountError}
      <p class="text-xs text-destructive">{amountError}</p>
    {/if}
  </div>
</div>
