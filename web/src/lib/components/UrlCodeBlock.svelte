<script lang="ts">
  import { cn } from "$lib/utils";

  type Props = {
    value: string;
    class?: string;
  };

  let { value, class: className = "" }: Props = $props();

  function selectAll(event: MouseEvent): void {
    const target = event.currentTarget as HTMLElement;
    const selection = window.getSelection();
    if (!selection) return;
    const range = document.createRange();
    range.selectNodeContents(target);
    selection.removeAllRanges();
    selection.addRange(range);
  }
</script>

<code
  class={cn(
    "block break-all rounded-lg border bg-muted/50 px-3 py-2.5 font-mono text-[11px] leading-relaxed text-muted-foreground",
    className,
  )}
  onmouseenter={selectAll}
>
  {value}
</code>
