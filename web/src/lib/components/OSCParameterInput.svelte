<script lang="ts">
  import { t } from "$lib/i18n";
  import {
    OSC_PARAMETER_SEARCH_LIMIT,
    searchOSCParameters,
  } from "$lib/osc-parameters";
  import { Input } from "$lib/components/ui/input";

  type Props = {
    id: string;
    value?: string;
    parameters: string[];
    onSelect?: (parameter: string) => void;
    dialogOpen?: boolean;
    placeholder?: string;
    invalid?: boolean;
  };

  let {
    id,
    value = $bindable(""),
    parameters,
    onSelect,
    dialogOpen = true,
    placeholder = "",
    invalid = false,
  }: Props = $props();

  let open = $state(false);
  let root = $state<HTMLDivElement | null>(null);
  let panel = $state<HTMLDivElement | null>(null);

  const hasParameters = $derived(parameters.length > 0);
  const expanded = $derived(open && hasParameters);
  const query = $derived(value.trim());
  const result = $derived(
    query !== "" && hasParameters
      ? searchOSCParameters(parameters, query, OSC_PARAMETER_SEARCH_LIMIT)
      : { items: [], total: 0 },
  );
  const listId = $derived(`${id}-results`);

  $effect(() => {
    if (!dialogOpen) open = false;
  });

  // The rule dialog has its own scroll area. Keep the suggestion panel in
  // view as it opens and changes height instead of letting the footer clip it.
  $effect(() => {
    if (!expanded) return;
    void query;
    void result.items.length;
    const current = panel;
    if (!current) return;
    const frame = requestAnimationFrame(() => {
      current.scrollIntoView({ block: "nearest" });
    });
    return () => cancelAnimationFrame(frame);
  });

  function onWindowPointerDown(event: PointerEvent): void {
    if (!open) return;
    const target = event.target;
    if (root && target instanceof Node && root.contains(target)) return;
    open = false;
  }

  function select(parameter: string): void {
    value = parameter;
    onSelect?.(parameter);
    open = false;
  }
</script>

<svelte:window onpointerdown={onWindowPointerDown} />

<div class="relative" bind:this={root}>
  <Input
    {id}
    bind:value
    class="font-mono"
    {placeholder}
    autocomplete="off"
    aria-invalid={invalid}
    aria-autocomplete="list"
    aria-expanded={expanded}
    aria-controls={expanded ? listId : undefined}
    onfocus={() => (open = true)}
    onclick={() => (open = true)}
    oninput={() => (open = true)}
  />

  {#if expanded}
    <div
      id={listId}
      bind:this={panel}
      class="absolute inset-x-0 top-full z-50 mt-1 overflow-hidden rounded-md border bg-popover shadow-md"
    >
      {#if query === ""}
        <p class="px-2.5 py-2 text-xs text-muted-foreground">
          {t("consumers.osc.paramSearchHint")}
        </p>
      {:else if result.items.length === 0}
        <p class="px-2.5 py-2 text-xs text-muted-foreground">
          {t("consumers.osc.paramSearchEmpty")}
        </p>
      {:else}
        <div
          role="listbox"
          aria-label={t("consumers.osc.paramSearchResults")}
          class="max-h-60 overflow-y-auto p-1"
        >
          {#each result.items as parameter (parameter)}
            <button
              type="button"
              role="option"
              aria-selected={parameter === query}
              class="flex w-full items-center rounded-sm px-2 py-1.5 text-left font-mono text-xs outline-none hover:bg-accent hover:text-accent-foreground focus-visible:bg-accent focus-visible:text-accent-foreground"
              title={parameter}
              onpointerdown={(event) => event.preventDefault()}
              onclick={() => select(parameter)}
            >
              <span class="truncate">{parameter}</span>
            </button>
          {/each}
        </div>
        {#if result.total > result.items.length}
          <p class="border-t px-2.5 py-1.5 text-xs text-muted-foreground">
            {t("consumers.osc.paramSearchLimit", {
              limit: result.items.length,
            })}
          </p>
        {/if}
      {/if}
    </div>
  {/if}
</div>
