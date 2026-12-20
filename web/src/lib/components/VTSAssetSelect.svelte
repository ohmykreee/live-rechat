<script lang="ts">
  import { untrack } from "svelte";
  import { createVirtualizer } from "@tanstack/svelte-virtual";
  import type { VTSSelectOption } from "$lib/vts";
  import { Input } from "$lib/components/ui/input";
  import {
    Select,
    SelectContent,
    SelectItem,
    SelectTrigger,
    SelectValue,
  } from "$lib/components/ui/select";

  type Props = {
    id: string;
    value?: string;
    options: VTSSelectOption[];
    placeholder: string;
    searchPlaceholder: string;
    emptyLabel: string;
    noMatchLabel: string;
    disabled?: boolean;
    invalid?: boolean;
  };

  let {
    id,
    value = $bindable(""),
    options,
    placeholder,
    searchPlaceholder,
    emptyLabel,
    noMatchLabel,
    disabled = false,
    invalid = false,
  }: Props = $props();

  const ROW_HEIGHT = 32;
  const OVERSCAN = 10;
  let open = $state(false);
  let query = $state("");
  let contentEl = $state<HTMLElement | null>(null);
  let scrollEl = $state<HTMLElement | null>(null);

  const filtered = $derived.by(() => {
    const needle = query.trim().toLocaleLowerCase();
    if (!needle) return options;
    return options.filter(
      (option) =>
        option.label.toLocaleLowerCase().includes(needle) ||
        option.value.toLocaleLowerCase().includes(needle),
    );
  });
  const selectedLabel = $derived(
    options.find((option) => option.value === value)?.label ?? "",
  );

  const virtualizer = createVirtualizer<HTMLElement, HTMLElement>({
    count: 0,
    getScrollElement: () => scrollEl,
    estimateSize: () => ROW_HEIGHT,
    overscan: OVERSCAN,
  });

  $effect(() => {
    const content = contentEl;
    if (!content) {
      scrollEl = null;
      return;
    }
    let frame = 0;
    let attempts = 0;
    let cancelled = false;
    const bind = (): void => {
      if (cancelled) return;
      const viewport = content.querySelector<HTMLElement>(
        "[data-select-viewport]",
      );
      if (!viewport) {
        frame = requestAnimationFrame(bind);
        return;
      }
      // bits-ui mounts the popup before floating-ui constrains its height; in
      // that frame the viewport reports the whole list height, which would make
      // the virtualizer mount every row. Wait for the constrained layout, but
      // bind anyway if the popup never reports one.
      attempts += 1;
      if (
        (viewport.clientHeight > 0 &&
          viewport.clientHeight <= content.clientHeight &&
          viewport.clientHeight <= window.innerHeight) ||
        attempts > 30
      ) {
        scrollEl = viewport;
        return;
      }
      frame = requestAnimationFrame(bind);
    };
    frame = requestAnimationFrame(bind);
    return () => {
      cancelled = true;
      cancelAnimationFrame(frame);
    };
  });

  $effect(() => {
    const count = filtered.length;
    if (!scrollEl) return;
    untrack(() => $virtualizer.setOptions({ count }));
  });

  $effect(() => {
    if (!open) query = "";
  });

  $effect(() => {
    const element = scrollEl;
    const currentQuery = query;
    if (!open || !element) return;
    // A new search or a fresh open has to start at the first row.
    untrack(() => {
      element.scrollTop = 0;
      $virtualizer.scrollToOffset(0);
    });
  });
</script>

<Select
  type="single"
  bind:open
  value={value || undefined}
  onValueChange={(next: string) => (value = next)}
  {disabled}
>
  <SelectTrigger {id} class="w-full" aria-invalid={invalid}>
    <SelectValue {placeholder}>{selectedLabel}</SelectValue>
  </SelectTrigger>
  <SelectContent bind:ref={contentEl}>
    <div class="sticky top-0 z-10 border-b bg-popover px-1 pb-1.5 pt-1">
      <Input
        class="h-8"
        bind:value={query}
        placeholder={searchPlaceholder}
        aria-label={searchPlaceholder}
        onkeydown={(event) => event.stopPropagation()}
      />
    </div>
    <div class="relative" style="height: {$virtualizer.getTotalSize()}px">
      {#each $virtualizer.getVirtualItems() as row (row.key)}
        {@const option = filtered[row.index]}
        {#if option}
          <div
            class="absolute inset-x-0 top-0"
            style="height: {ROW_HEIGHT}px; transform: translateY({row.start}px)"
          >
            <SelectItem
              value={option.value}
              label={option.label}
              class="h-full"
            >
              {option.label}
            </SelectItem>
          </div>
        {/if}
      {/each}
    </div>
    {#if options.length === 0}
      <div class="px-2 py-1.5 text-xs text-muted-foreground">{emptyLabel}</div>
    {:else if filtered.length === 0}
      <div class="px-2 py-1.5 text-xs text-muted-foreground">
        {noMatchLabel}
      </div>
    {/if}
  </SelectContent>
</Select>
