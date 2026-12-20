<script lang="ts">
  import type {
    DGLabChannel,
    DGLabDevice,
    DGLabRule,
    DGLabWaveform,
    Mapping,
  } from "$lib/types";
  import { t } from "$lib/i18n";
  import { dglabCustomWaveformAvailable } from "$lib/dglab-pulse";
  import { validateMatchFields } from "$lib/match-rule";
  import { DGLAB_BUILTIN_WAVEFORMS } from "$lib/dglab-waveforms";
  import { cn } from "$lib/utils";
  import { Button } from "$lib/components/ui/button";
  import { Input } from "$lib/components/ui/input";
  import { Label } from "$lib/components/ui/label";
  import MatchRuleFields from "$lib/components/MatchRuleFields.svelte";
  import RuleDialog from "$lib/components/RuleDialog.svelte";

  type Props = {
    open?: boolean;
    rule: DGLabRule;
    mappings: Mapping[];
    devices: DGLabDevice[];
    customWaveforms: string[];
    editing: boolean;
    onSave: () => void;
    onCancel: () => void;
    onDelete?: () => void;
  };

  let {
    open = $bindable(false),
    rule,
    mappings,
    devices,
    customWaveforms,
    editing,
    onSave,
    onCancel,
    onDelete,
  }: Props = $props();

  const channels: DGLabChannel[] = ["A", "B"];
  const waveforms = DGLAB_BUILTIN_WAVEFORMS;

  function waveformLabel(value: string): string {
    if (!value) return t("consumers.dglab.waveformNone");
    const key = value.charAt(0).toUpperCase() + value.slice(1);
    return t(`consumers.dglab.waveform${key}`);
  }

  const customSlots = $derived(
    customWaveforms
      .map((text, index) => ({ index, text: text.trim() }))
      .filter((slot) => slot.text !== ""),
  );

  function waveformAvailable(value: string): boolean {
    if (!value) return true;
    if (!value.startsWith("custom")) return true;
    return dglabCustomWaveformAvailable(customWaveforms, value);
  }

  const selectableDevices = $derived(
    devices.filter((device) => device.supported),
  );
  const hasUnsupportedDevices = $derived(
    devices.some((device) => !device.supported),
  );
  const staleSlots = $derived(
    rule.device_slots.filter(
      (slot) => !devices.some((device) => device.slot_id === slot),
    ),
  );

  function toggleDevice(slot: string): void {
    rule.device_slots = rule.device_slots.includes(slot)
      ? rule.device_slots.filter((item) => item !== slot)
      : [...rule.device_slots, slot];
  }

  const multipleClients = $derived(
    new Set(devices.map((device) => device.client_seq)).size > 1,
  );
  const intensityInvalid = $derived(
    !Number.isFinite(rule.intensity) ||
      rule.intensity < 0 ||
      rule.intensity > 200,
  );
  const durationInvalid = $derived(
    !Number.isFinite(rule.duration_ms) ||
      rule.duration_ms < 100 ||
      rule.duration_ms > 60000,
  );
  const waveformInvalid = $derived(!waveformAvailable(rule.waveform));
  const actionError = $derived(
    rule.intensity === 0 && !rule.waveform
      ? t("consumers.dglab.actionRequired")
      : "",
  );

  function deviceName(device: DGLabDevice): string {
    const label = `${device.name.trim() || device.slot_id} ${device.device_index}`;
    return multipleClients
      ? `${label} · ${t("consumers.dglab.appNumber", { index: device.client_seq })}`
      : label;
  }
</script>

<RuleDialog
  bind:open
  bind:enabled={rule.enabled}
  bind:name={rule.name}
  title={editing
    ? t("consumers.dglab.dialogTitleEdit")
    : t("consumers.dglab.dialogTitleNew")}
  description={t("consumers.dglab.dialogDescription")}
  enabledLabel={t("rule.enabled")}
  enabledHint={t("consumers.dglab.saveHint")}
  nameId="dglab-rule-name"
  nameLabel={t("rule.name")}
  namePlaceholder={t("consumers.dglab.ruleNamePlaceholder")}
  {editing}
  saveDisabled={validateMatchFields(rule) !== null ||
    intensityInvalid ||
    durationInvalid ||
    actionError !== "" ||
    waveformInvalid}
  {onSave}
  {onCancel}
  {onDelete}
>
  <MatchRuleFields {rule} {mappings} idPrefix="dglab-rule" />

  <div class="h-px bg-border"></div>

  <div class="space-y-4">
    <div class="space-y-2">
      <Label>{t("consumers.dglab.deviceTitle")}</Label>
      <div
        class="flex flex-wrap gap-1.5"
        role="group"
        aria-label={t("consumers.dglab.deviceTitle")}
      >
        <Button
          type="button"
          size="sm"
          variant={rule.device_slots.length === 0 ? "default" : "outline"}
          class="h-7 rounded-full px-3 text-xs"
          aria-pressed={rule.device_slots.length === 0}
          onclick={() => (rule.device_slots = [])}
        >
          {t("consumers.dglab.deviceAutomatic")}
        </Button>
        {#each selectableDevices as device (device.slot_id)}
          <Button
            type="button"
            size="sm"
            variant={rule.device_slots.includes(device.slot_id)
              ? "default"
              : "outline"}
            class="h-7 max-w-full rounded-full px-3 text-xs"
            aria-pressed={rule.device_slots.includes(device.slot_id)}
            title={deviceName(device)}
            onclick={() => toggleDevice(device.slot_id)}
          >
            <span class="flex min-w-0 max-w-full items-center gap-1.5">
              <span
                class={cn(
                  "size-2 shrink-0 rounded-full",
                  device.connected ? "bg-success" : "bg-muted-foreground/40",
                )}
                aria-hidden="true"
              ></span>
              <span class="truncate">{deviceName(device)}</span>
              <span class="sr-only">
                {device.connected
                  ? t("consumers.dglab.deviceConnected")
                  : t("consumers.dglab.deviceDisconnected")}
              </span>
            </span>
          </Button>
        {/each}
        {#each staleSlots as slot (slot)}
          <Button
            type="button"
            size="sm"
            variant="default"
            class="h-7 max-w-full rounded-full px-3 text-xs"
            aria-pressed={true}
            title={slot}
            onclick={() => toggleDevice(slot)}
          >
            <span class="flex min-w-0 max-w-full items-center gap-1.5">
              <span
                class="size-2 shrink-0 rounded-full bg-muted-foreground/40"
                aria-hidden="true"
              ></span>
              <span class="truncate">{slot}</span>
              <span class="sr-only">
                {t("consumers.dglab.deviceDisconnected")}
              </span>
            </span>
          </Button>
        {/each}
      </div>
      <p class="text-xs text-muted-foreground">
        {t("consumers.dglab.deviceHint")}
      </p>
      {#if hasUnsupportedDevices}
        <p class="text-xs text-muted-foreground">
          {t("consumers.dglab.deviceUnsupportedHint")}
        </p>
      {/if}
    </div>

    <div class="space-y-2">
      <Label>{t("consumers.dglab.channel")}</Label>
      <div
        class="flex flex-wrap gap-1.5"
        role="group"
        aria-label={t("consumers.dglab.channel")}
      >
        {#each channels as channel}
          <Button
            type="button"
            size="sm"
            variant={rule.channel === channel ? "default" : "outline"}
            class="h-7 rounded-full px-3 text-xs"
            aria-pressed={rule.channel === channel}
            onclick={() => (rule.channel = channel)}
          >
            {t(`consumers.dglab.channel${channel}`)}
          </Button>
        {/each}
      </div>
    </div>

    <div class="space-y-2">
      <Label>{t("consumers.dglab.waveform")}</Label>
      <div
        class="flex flex-wrap gap-1.5"
        role="group"
        aria-label={t("consumers.dglab.waveform")}
      >
        <Button
          type="button"
          size="sm"
          variant={rule.waveform === "" ? "default" : "outline"}
          class="h-7 rounded-full px-3 text-xs"
          aria-pressed={rule.waveform === ""}
          onclick={() => (rule.waveform = "")}
        >
          {t("consumers.dglab.waveformNone")}
        </Button>
        {#each waveforms as waveform}
          <Button
            type="button"
            size="sm"
            variant={rule.waveform === waveform ? "default" : "outline"}
            class="h-7 rounded-full px-3 text-xs"
            aria-pressed={rule.waveform === waveform}
            onclick={() => (rule.waveform = waveform)}
          >
            {waveformLabel(waveform)}
          </Button>
        {/each}
        {#each customSlots as slot (slot.index)}
          {@const waveform = `custom${slot.index + 1}` as DGLabWaveform}
          <Button
            type="button"
            size="sm"
            variant={rule.waveform === waveform ? "default" : "outline"}
            class="h-7 max-w-full rounded-full px-3 text-xs"
            aria-pressed={rule.waveform === waveform}
            title={waveformLabel(waveform)}
            onclick={() => (rule.waveform = waveform)}
          >
            <span class="truncate">{waveformLabel(waveform)}</span>
          </Button>
        {/each}
      </div>
      {#if waveformInvalid}
        <p class="text-xs text-destructive">
          {t("consumers.dglab.customWaveformMissing")}
        </p>
      {:else if actionError}
        <p class="text-xs text-destructive">{actionError}</p>
      {/if}
      <p class="text-xs text-muted-foreground">
        {t("consumers.dglab.waveformHint")}
      </p>
    </div>

    <div class="grid gap-4 sm:grid-cols-2">
      <div class="space-y-2">
        <Label for="dglab-rule-intensity">
          {t("consumers.dglab.intensity")}
        </Label>
        <Input
          id="dglab-rule-intensity"
          type="number"
          min="0"
          max="200"
          step="1"
          bind:value={rule.intensity}
          aria-invalid={intensityInvalid}
        />
        {#if intensityInvalid}
          <p class="text-xs text-destructive">
            {t("consumers.dglab.intensityInvalid")}
          </p>
        {:else}
          <p class="text-xs text-muted-foreground">
            {t("consumers.dglab.intensityHint")}
          </p>
        {/if}
      </div>
      <div class="space-y-2">
        <Label for="dglab-rule-duration">{t("consumers.dglab.duration")}</Label>
        <Input
          id="dglab-rule-duration"
          type="number"
          min="100"
          max="60000"
          step="100"
          bind:value={rule.duration_ms}
          aria-invalid={durationInvalid}
        />
        {#if durationInvalid}
          <p class="text-xs text-destructive">
            {t("consumers.dglab.durationInvalid")}
          </p>
        {:else}
          <p class="text-xs text-muted-foreground">
            {t("consumers.dglab.durationHint")}
          </p>
        {/if}
      </div>
    </div>
  </div>
</RuleDialog>
