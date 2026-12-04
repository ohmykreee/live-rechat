<script lang="ts">
  import { siBilibili, siKuaishou } from 'simple-icons';
  import type { Platform } from '$lib/types';

  type Props = {
    platform: Extract<Platform, 'bilibili' | 'kuaishou'>;
    class?: string;
  };

  let { platform, class: className = 'size-3.5' }: Props = $props();
  const icon = $derived(platform === 'bilibili' ? siBilibili : siKuaishou);
</script>

<svg class={className} viewBox="0 0 24 24" fill="currentColor" aria-hidden="true">
  <path d={icon.path} />
</svg>
