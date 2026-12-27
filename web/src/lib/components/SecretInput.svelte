<script lang="ts">
  import X from "@lucide/svelte/icons/x";
  import { CONFIG_SECRET_MARKER } from "$lib/config-secrets";
  import { t } from "$lib/i18n";
  import { Button } from "$lib/components/ui/button";
  import { Input } from "$lib/components/ui/input";

  type Props = {
    id: string;
    value: string;
    placeholder?: string;
  };

  let { id, value = $bindable(""), placeholder }: Props = $props();

  let editing = $state(false);
  let lastInput = $state<string | null>(null);

  const configured = $derived(value === CONFIG_SECRET_MARKER && !editing);

  $effect(() => {
    if (editing && value !== lastInput) {
      editing = false;
      lastInput = null;
    }
  });

  function replaceValue(event: Event & { currentTarget: HTMLInputElement }) {
    editing = true;
    lastInput = event.currentTarget.value;
    value = lastInput;
  }
</script>

<div class="flex gap-2">
  <Input
    {id}
    type="password"
    autocomplete="off"
    value={configured ? "" : value}
    placeholder={configured ? t("common.secretConfigured") : placeholder}
    oninput={replaceValue}
  />
  {#if configured}
    <Button
      variant="outline"
      size="icon"
      aria-label={t("common.clearSecret")}
      title={t("common.clearSecret")}
      onclick={() => {
        editing = false;
        lastInput = null;
        value = "";
      }}
    >
      <X class="size-4" />
    </Button>
  {/if}
</div>
