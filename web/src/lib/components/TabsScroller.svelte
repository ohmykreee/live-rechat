<script lang="ts">
  import type { Snippet } from "svelte";
  import { cn } from "$lib/utils";

  let {
    variant = "line",
    class: className,
    children,
  }: {
    variant?: "pill" | "line";
    class?: string;
    children: Snippet;
  } = $props();

  // The strip is two layers: a fixed frame that owns the look (capsule or divider)
  // and the scroll container inside it, so scrolling never moves the frame itself.
  // The thumb is drawn over the frame: a native scrollbar would take layout space and
  // shift the page or squeeze the tabs.
  const inset = 8;
  const minThumb = 32;

  let track = $state<HTMLDivElement | null>(null);
  let scrollable = $state(false);
  let thumbLeft = $state(0);
  let thumbWidth = $state(0);
  let dragging = $state(false);

  // Pill: inside the capsule's bottom padding. Divider: just above the border.
  const thumbBottom = $derived(variant === "pill" ? 0 : 3);

  function measure() {
    const el = track;
    if (!el) return;
    const max = el.scrollWidth - el.clientWidth;
    if (max <= 0) {
      scrollable = false;
      return;
    }
    scrollable = true;
    const usable = Math.max(0, el.clientWidth - inset * 2);
    const width = Math.min(
      usable,
      Math.max(minThumb, (usable * el.clientWidth) / el.scrollWidth),
    );
    thumbWidth = width;
    thumbLeft = inset + ((usable - width) * el.scrollLeft) / max;
  }

  $effect(() => {
    const el = track;
    if (!el) return;
    measure();
    const observer = new ResizeObserver(() => measure());
    observer.observe(el);
    for (const child of Array.from(el.children)) observer.observe(child);
    return () => observer.disconnect();
  });

  // Kept always mounted: the handler bails out before preventDefault while the strip
  // fits, and tying it to the measured state could leave the wheel dead if a resize
  // goes unobserved.
  function handleWheel(event: WheelEvent) {
    const el = track;
    if (!el || event.ctrlKey || event.metaKey) return;
    if (Math.abs(event.deltaY) <= Math.abs(event.deltaX)) return;
    const max = el.scrollWidth - el.clientWidth;
    if (max <= 0) return;
    const step =
      event.deltaMode === 1 ? 16 : event.deltaMode === 2 ? el.clientWidth : 1;
    const next = Math.max(
      0,
      Math.min(max, el.scrollLeft + event.deltaY * step),
    );
    if (next === el.scrollLeft) return;
    el.scrollLeft = next;
    event.preventDefault();
  }

  let dragStartX = 0;
  let dragStartLeft = 0;

  function handlePointerDown(event: PointerEvent) {
    const el = track;
    if (!el || event.button !== 0) return;
    event.preventDefault();
    dragging = true;
    dragStartX = event.clientX;
    dragStartLeft = el.scrollLeft;
    (event.currentTarget as HTMLElement).setPointerCapture(event.pointerId);
  }

  function handlePointerMove(event: PointerEvent) {
    const el = track;
    if (!dragging || !el) return;
    const max = el.scrollWidth - el.clientWidth;
    const travel = Math.max(1, el.clientWidth - inset * 2 - thumbWidth);
    const next = dragStartLeft + ((event.clientX - dragStartX) * max) / travel;
    el.scrollLeft = Math.max(0, Math.min(max, next));
  }

  function handlePointerUp(event: PointerEvent) {
    if (!dragging) return;
    dragging = false;
    const target = event.currentTarget as HTMLElement;
    if (target.hasPointerCapture(event.pointerId))
      target.releasePointerCapture(event.pointerId);
  }
</script>

<div
  onwheel={handleWheel}
  class={cn("relative min-w-0 overflow-hidden", className)}
>
  <div
    bind:this={track}
    onscroll={measure}
    class="overflow-x-auto overflow-y-hidden overscroll-x-contain [scrollbar-width:none] [&::-webkit-scrollbar]:hidden"
  >
    {@render children()}
  </div>

  {#if scrollable}
    <div
      aria-hidden="true"
      class={cn(
        "absolute h-[3px] rounded-full transition-colors",
        dragging
          ? "bg-muted-foreground/50"
          : "bg-muted-foreground/30 hover:bg-muted-foreground/45",
      )}
      style:left="{thumbLeft}px"
      style:width="{thumbWidth}px"
      style:bottom="{thumbBottom}px"
      onpointerdown={handlePointerDown}
      onpointermove={handlePointerMove}
      onpointerup={handlePointerUp}
      onpointercancel={handlePointerUp}
    ></div>
  {/if}
</div>
