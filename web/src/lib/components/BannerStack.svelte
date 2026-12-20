<script lang="ts" module>
  import type { Component } from "svelte";

  export type BannerTone = "error" | "warning";

  export type BannerLink = {
    label: string;
    href: string;
  };

  export type BannerItem = {
    id: string;
    tone: BannerTone;
    icon: Component<{ class?: string }>;
    title?: string;
    message: string;
    link?: BannerLink;
  };
</script>

<script lang="ts">
  import ExternalLink from "@lucide/svelte/icons/external-link";
  import { cn } from "$lib/utils";

  type Props = {
    items: BannerItem[];
    class?: string;
  };

  let { items, class: className }: Props = $props();

  // Errors always come before warnings; banners of the same tone keep the order
  // the caller passed in.
  const severity: Record<BannerTone, number> = { error: 0, warning: 1 };
  const ordered = $derived(
    [...items].sort(
      (left, right) => severity[left.tone] - severity[right.tone],
    ),
  );
</script>

{#if ordered.length > 0}
  <div class={cn("mb-5 space-y-2", className)}>
    {#each ordered as banner (banner.id)}
      {@const Icon = banner.icon}
      <div
        class="flex items-start gap-2 rounded-lg border px-3 py-2.5 {banner.tone ===
        'error'
          ? 'border-destructive/30 bg-destructive/5 text-destructive'
          : 'border-warning/30 bg-warning/10'}"
      >
        <Icon
          class="mt-0.5 size-4 shrink-0 {banner.tone === 'warning'
            ? 'text-warning'
            : ''}"
        />
        <div class="min-w-0">
          {#if banner.title}
            <p class="text-sm font-medium">{banner.title}</p>
          {/if}
          <p class={banner.title ? "mt-0.5 text-xs" : "text-sm"}>
            {banner.message}{#if banner.link}{" "}<a
                class="inline-flex items-center gap-0.5 font-medium text-foreground underline underline-offset-2 transition-colors {banner.tone ===
                'error'
                  ? 'decoration-destructive/50 hover:decoration-destructive'
                  : 'decoration-warning/60 hover:decoration-warning'}"
                href={banner.link.href}
                target="_blank"
                rel="noreferrer"
              >
                {banner.link.label}<ExternalLink class="size-3" />
              </a>{/if}
          </p>
        </div>
      </div>
    {/each}
  </div>
{/if}
