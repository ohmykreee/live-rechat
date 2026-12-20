<script lang="ts">
  import type { Snippet } from "svelte";
  import { t } from "$lib/i18n";
  import { ruleNameTooLong } from "$lib/match-rule";
  import {
    Dialog,
    DialogContent,
    DialogDescription,
    DialogFooter,
    DialogHeader,
    DialogTitle,
  } from "$lib/components/ui/dialog";
  import { Button } from "$lib/components/ui/button";
  import { Input } from "$lib/components/ui/input";
  import { Label } from "$lib/components/ui/label";
  import { Switch } from "$lib/components/ui/switch";

  type Props = {
    open?: boolean;
    title: string;
    description: string;
    enabled?: boolean;
    enabledLabel: string;
    enabledHint: string;
    name?: string;
    nameId: string;
    nameLabel: string;
    namePlaceholder: string;
    editing: boolean;
    saveDisabled: boolean;
    onSave: () => void;
    onCancel: () => void;
    onDelete?: () => void;
    children?: Snippet;
  };

  let {
    open = $bindable(false),
    title,
    description,
    enabled = $bindable(false),
    enabledLabel,
    enabledHint,
    name = $bindable(""),
    nameId,
    nameLabel,
    namePlaceholder,
    editing,
    saveDisabled,
    onSave,
    onCancel,
    onDelete,
    children,
  }: Props = $props();

  const nameError = $derived(
    ruleNameTooLong(name) ? t("validation.nameLong") : "",
  );
</script>

<Dialog bind:open>
  <DialogContent class="sm:max-w-xl">
    <DialogHeader>
      <DialogTitle>{title}</DialogTitle>
      <DialogDescription>{description}</DialogDescription>
    </DialogHeader>

    <div class="-m-2 max-h-[60vh] space-y-5 overflow-y-auto p-2">
      <div class="flex items-center gap-4 rounded-lg border p-3">
        <div>
          <p class="text-sm font-medium">{enabledLabel}</p>
          <p class="mt-0.5 text-xs text-muted-foreground">{enabledHint}</p>
        </div>
        <Switch bind:checked={enabled} aria-label={enabledLabel} />
      </div>

      <div class="grid gap-4 sm:grid-cols-2">
        <div class="space-y-2 sm:col-span-2">
          <Label for={nameId}>{nameLabel}</Label>
          <Input
            id={nameId}
            bind:value={name}
            placeholder={namePlaceholder}
            aria-invalid={nameError !== ""}
          />
          {#if nameError}
            <p class="text-xs text-destructive">{nameError}</p>
          {/if}
        </div>
      </div>

      {@render children?.()}
    </div>

    <DialogFooter>
      {#if editing && onDelete}
        <Button
          variant="ghost"
          size="sm"
          class="mr-auto text-muted-foreground hover:text-destructive"
          onclick={() => onDelete?.()}
        >
          {t("common.delete")}
        </Button>
      {/if}
      <Button variant="outline" size="sm" onclick={onCancel}>
        {t("common.cancel")}
      </Button>
      <Button
        size="sm"
        disabled={saveDisabled || nameError !== ""}
        onclick={onSave}
      >
        {t("common.save")}
      </Button>
    </DialogFooter>
  </DialogContent>
</Dialog>
