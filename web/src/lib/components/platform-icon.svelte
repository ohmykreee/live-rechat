<script lang="ts">
  import { siBilibili, siKuaishou, siTwitch, siYoutube } from 'simple-icons';
  import type { Platform } from '$lib/types';

  type Props = {
    platform: Extract<Platform, 'bilibili' | 'kuaishou' | 'youtube' | 'twitch'>;
    class?: string;
  };

  let { platform, class: className = 'size-3.5' }: Props = $props();
  const icons = { bilibili: siBilibili, kuaishou: siKuaishou, youtube: siYoutube, twitch: siTwitch };
  const icon = $derived(icons[platform]);
</script>

<svg class={className} viewBox="0 0 24 24" fill="currentColor" aria-hidden="true">
  <path d={icon.path} />
</svg>
