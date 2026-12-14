<script lang="ts">
  import { avatarImage, avatarSource } from './avatar';

  type Props = {
    src?: string;
    class?: string;
  };

  let { src, class: className = '' }: Props = $props();
  // Sources may omit the avatar entirely; an empty source hides the whole
  // element instead of rendering a placeholder.
  const source = $derived(avatarSource(src));
</script>

{#if source}
  <span class="lr-avatar {className}" aria-hidden="true">
    <span class="lr-avatar-image" style={avatarImage(source)}></span>
  </span>
{/if}
