<script lang="ts">
  import {
    siAlby,
    siBilibili,
    siKuaishou,
    siTwitch,
    siYoutube,
  } from "simple-icons";
  import type { Platform } from "$lib/types";

  type Props = {
    platform: Extract<
      Platform,
      "bilibili" | "kuaishou" | "acfun" | "youtube" | "twitch"
    >;
    class?: string;
  };

  let { platform, class: className = "size-3.5" }: Props = $props();
  // simple-icons has no AcFun mark yet, so the AcFun tab borrows a temporary one.
  const icons = {
    bilibili: siBilibili,
    kuaishou: siKuaishou,
    acfun: siAlby,
    youtube: siYoutube,
    twitch: siTwitch,
  };
  const icon = $derived(icons[platform]);
</script>

<svg
  class={className}
  viewBox="0 0 24 24"
  fill="currentColor"
  aria-hidden="true"
>
  <path d={icon.path} />
</svg>
