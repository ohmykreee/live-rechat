<script lang="ts">
  import Heart from "@lucide/svelte/icons/heart";
  import { prefersReducedMotion } from "svelte/motion";
  import SupportHeartBurst from "$lib/components/support-heart-burst.svelte";

  type Burst = {
    id: number;
    x: number;
    y: number;
  };

  const MAX_BURSTS = 4;
  let bursts = $state<Burst[]>([]);
  let nextBurstId = 0;

  function spawnBurst(event: MouseEvent): void {
    if (prefersReducedMotion.current) return;
    const rect = (event.currentTarget as HTMLElement).getBoundingClientRect();
    bursts = [
      ...bursts,
      {
        id: nextBurstId++,
        x: rect.left + rect.width / 2,
        y: rect.top + rect.height / 2,
      },
    ].slice(-MAX_BURSTS);
  }

  function removeBurst(id: number): void {
    if (!bursts.some((burst) => burst.id === id)) return;
    bursts = bursts.filter((burst) => burst.id !== id);
  }
</script>

<span
  class="support-heart relative -m-2.5 inline-flex size-10 shrink-0 items-center justify-center"
  data-slot="support-heart"
  aria-hidden="true"
  onmouseenter={spawnBurst}
>
  <span class="heart-icon inline-flex">
    <Heart class="size-5 fill-pink-500 text-pink-500" />
  </span>
  {#each bursts as burst (burst.id)}
    <SupportHeartBurst
      x={burst.x}
      y={burst.y}
      onfinish={() => removeBurst(burst.id)}
    />
  {/each}
</span>

<style>
  .support-heart {
    position: relative;
    z-index: 0;
    overflow: visible;
  }

  .heart-icon {
    position: relative;
    z-index: 1;
  }

  .support-heart:hover .heart-icon {
    animation: heart-pop 620ms cubic-bezier(0.22, 1, 0.36, 1);
  }

  @keyframes heart-pop {
    0%,
    100% {
      transform: scale(1);
    }
    30% {
      transform: scale(1.35) rotate(-6deg);
    }
    55% {
      transform: scale(0.94) rotate(4deg);
    }
    75% {
      transform: scale(1.12);
    }
  }

  @media (prefers-reduced-motion: reduce) {
    .support-heart:hover .heart-icon {
      animation: none;
    }
  }
</style>
