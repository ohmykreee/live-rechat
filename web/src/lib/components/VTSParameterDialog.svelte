<script lang="ts">
  import type { VTSParameter } from "$lib/types";
  import { t } from "$lib/i18n";
  import {
    runeLength,
    validVTSParameterName,
    validVTSValue,
    VTS_EXPLANATION_MAX,
    VTS_VALUE_LIMIT,
  } from "$lib/vts";
  import { Button } from "$lib/components/ui/button";
  import {
    Dialog,
    DialogContent,
    DialogDescription,
    DialogFooter,
    DialogHeader,
    DialogTitle,
  } from "$lib/components/ui/dialog";
  import { Input } from "$lib/components/ui/input";
  import { Label } from "$lib/components/ui/label";
  import { Textarea } from "$lib/components/ui/textarea";

  type Props = {
    open?: boolean;
    parameter: VTSParameter;
    takenNames: string[];
    editing: boolean;
    onSave: () => void;
    onCancel: () => void;
  };

  let {
    open = $bindable(false),
    parameter,
    takenNames,
    editing,
    onSave,
    onCancel,
  }: Props = $props();

  const nameError = $derived.by(() => {
    const name = parameter.name.trim();
    if (!name) return t("consumers.vts.parameterNameRequired");
    if (!validVTSParameterName(name))
      return t("consumers.vts.parameterNameInvalid");
    if (
      takenNames.some((taken) => taken.toLowerCase() === name.toLowerCase())
    ) {
      return t("consumers.vts.parameterNameDuplicate");
    }
    return "";
  });
  const explanationError = $derived(
    runeLength(parameter.explanation.trim()) > VTS_EXPLANATION_MAX
      ? t("consumers.vts.parameterExplanationTooLong", {
          limit: VTS_EXPLANATION_MAX,
        })
      : "",
  );
  const valuesError = $derived.by(() => {
    if (
      ![parameter.min, parameter.max, parameter.default_value].every(
        Number.isFinite,
      )
    ) {
      return t("consumers.vts.parameterValuesFinite");
    }
    if (
      !validVTSValue(parameter.min) ||
      !validVTSValue(parameter.max) ||
      !validVTSValue(parameter.default_value)
    ) {
      return t("consumers.vts.parameterValueLimit", { limit: VTS_VALUE_LIMIT });
    }
    if (parameter.min > parameter.max)
      return t("consumers.vts.parameterRangeInvalid");
    if (
      parameter.default_value < parameter.min ||
      parameter.default_value > parameter.max
    ) {
      return t("consumers.vts.parameterDefaultRange");
    }
    return "";
  });
</script>

<Dialog bind:open>
  <DialogContent class="sm:max-w-lg">
    <DialogHeader>
      <DialogTitle>
        {editing
          ? t("consumers.vts.parameterDialogEdit")
          : t("consumers.vts.parameterDialogNew")}
      </DialogTitle>
      <DialogDescription>
        {t("consumers.vts.parameterDialogDescription")}
      </DialogDescription>
    </DialogHeader>

    <div class="-m-2 max-h-[60vh] space-y-4 overflow-y-auto p-2">
      <div class="space-y-2">
        <Label for="vts-param-name">{t("consumers.vts.parameterName")}</Label>
        <Input
          id="vts-param-name"
          bind:value={parameter.name}
          class="font-mono"
          placeholder={t("consumers.vts.parameterNamePlaceholder")}
          autocomplete="off"
          spellcheck="false"
          aria-invalid={nameError !== ""}
        />
        {#if nameError}
          <p class="text-xs text-destructive">{nameError}</p>
        {:else}
          <p class="text-xs text-muted-foreground">
            {t("consumers.vts.parameterNameHint")}
          </p>
        {/if}
      </div>

      <div class="space-y-2">
        <Label for="vts-param-explanation">
          {t("consumers.vts.parameterExplanation")}
        </Label>
        <Textarea
          id="vts-param-explanation"
          bind:value={parameter.explanation}
          rows={2}
          placeholder={t("consumers.vts.parameterExplanationPlaceholder")}
          aria-invalid={explanationError !== ""}
        />
        {#if explanationError}
          <p class="text-xs text-destructive">{explanationError}</p>
        {:else}
          <p class="text-xs text-muted-foreground">
            {t("consumers.vts.parameterExplanationHint", {
              limit: VTS_EXPLANATION_MAX,
            })}
          </p>
        {/if}
      </div>

      <div class="grid gap-4 sm:grid-cols-3">
        <div class="space-y-2">
          <Label for="vts-param-min">{t("consumers.vts.parameterMin")}</Label>
          <Input
            id="vts-param-min"
            type="number"
            step="0.01"
            bind:value={parameter.min}
            aria-invalid={valuesError !== ""}
          />
        </div>
        <div class="space-y-2">
          <Label for="vts-param-max">{t("consumers.vts.parameterMax")}</Label>
          <Input
            id="vts-param-max"
            type="number"
            step="0.01"
            bind:value={parameter.max}
            aria-invalid={valuesError !== ""}
          />
        </div>
        <div class="space-y-2">
          <Label for="vts-param-default">
            {t("consumers.vts.parameterDefault")}
          </Label>
          <Input
            id="vts-param-default"
            type="number"
            step="0.01"
            bind:value={parameter.default_value}
            aria-invalid={valuesError !== ""}
          />
        </div>
      </div>
      {#if valuesError}
        <p class="text-xs text-destructive">{valuesError}</p>
      {:else}
        <p class="text-xs text-muted-foreground">
          {t("consumers.vts.parameterValuesHint", { limit: VTS_VALUE_LIMIT })}
        </p>
      {/if}
    </div>

    <DialogFooter>
      <Button variant="outline" size="sm" onclick={onCancel}>
        {t("common.cancel")}
      </Button>
      <Button
        size="sm"
        disabled={nameError !== "" ||
          explanationError !== "" ||
          valuesError !== ""}
        onclick={onSave}
      >
        {t("common.save")}
      </Button>
    </DialogFooter>
  </DialogContent>
</Dialog>
