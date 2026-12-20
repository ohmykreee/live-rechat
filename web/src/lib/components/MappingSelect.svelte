<script lang="ts">
  import { untrack } from "svelte";
  import { createVirtualizer } from "@tanstack/svelte-virtual";
  import type { Mapping } from "$lib/types";
  import { t } from "$lib/i18n";
  import { filterMappings, selectableMappings } from "$lib/match-rule";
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
    mappings: Mapping[];
    platforms: string[];
    kind: string;
    anyLabel: string;
    legacyId?: string;
    onchange?: (value: string) => void;
  };

  let {
    id,
    value = $bindable(""),
    mappings,
    platforms,
    kind,
    anyLabel,
    legacyId = "",
    onchange,
  }: Props = $props();
  let open = $state(false);
  let query = $state("");

  // A gift catalog can hold thousands of styles, so the popup keeps only the
  // rows around the visible area mounted and scrolls over the full list height.
  const ROW_HEIGHT = 32;
  const OVERSCAN = 10;
  let contentEl = $state<HTMLElement | null>(null);
  // bits-ui gives the item list its own scrolling viewport inside the popup;
  // that viewport, not the popup shell, owns the scroll offset.
  let scrollEl = $state<HTMLElement | null>(null);

  const options = $derived(
    uniqueByName(selectableMappings(mappings, platforms, kind)),
  );
  const filtered = $derived(filterMappings(options, query));
  const rows = $derived([
    { value: "__any__", label: anyLabel },
    ...filtered.map((mapping) => ({
      value: mapping.name,
      label: mapping.name,
    })),
  ]);
  const selectedLabel = $derived(
    mappings.find((mapping) => mapping.name === value)?.name ||
      mappings.find((mapping) => mapping.id === legacyId)?.name ||
      anyLabel,
  );

  const virtualizer = createVirtualizer<HTMLElement, HTMLElement>({
    count: 1,
    getScrollElement: () => scrollEl,
    estimateSize: () => ROW_HEIGHT,
    overscan: OVERSCAN,
  });

  function uniqueByName(items: Mapping[]): Mapping[] {
    const seen = new Set<string>();
    return items.filter((mapping) => {
      if (seen.has(mapping.name)) return false;
      seen.add(mapping.name);
      return true;
    });
  }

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
    const count = rows.length;
    // The popup is portalled only while open, so rebind the virtualizer
    // whenever it appears and keep it in step with the filtered row count.
    if (!scrollEl) return;
    untrack(() => $virtualizer.setOptions({ count }));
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

  $effect(() => {
    if (!open) query = "";
  });

  function change(next: string): void {
    value = next === "__any__" ? "" : next;
    onchange?.(value);
  }
</script>

<Select
  type="single"
  bind:open
  value={value || "__any__"}
  onValueChange={change}
>
  <SelectTrigger {id} class="w-full">
    <SelectValue placeholder={anyLabel}>{selectedLabel}</SelectValue>
  </SelectTrigger>
  <SelectContent bind:ref={contentEl}>
    <div class="sticky top-0 z-10 border-b bg-popover px-1 pb-1.5 pt-1">
      <Input
        class="h-8"
        bind:value={query}
        placeholder={t("common.searchStyles")}
        aria-label={t("common.searchStyles")}
        onkeydown={(event) => event.stopPropagation()}
      />
    </div>
    <div class="relative" style="height: {$virtualizer.getTotalSize()}px">
      {#each $virtualizer.getVirtualItems() as row (row.key)}
        {@const item = rows[row.index]}
        {#if item}
          <div
            class="absolute inset-x-0 top-0"
            style="height: {ROW_HEIGHT}px; transform: translateY({row.start}px)"
          >
            <SelectItem value={item.value} label={item.label} class="h-full">
              {item.label}
            </SelectItem>
          </div>
        {/if}
      {/each}
    </div>
    {#if filtered.length === 0}
      <div class="px-2 py-1.5 text-xs text-muted-foreground">
        {t("common.noMatchingStyles")}
      </div>
    {/if}
  </SelectContent>
</Select>
