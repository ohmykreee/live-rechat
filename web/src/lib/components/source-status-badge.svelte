<script lang="ts">
  import Circle from '@lucide/svelte/icons/circle';
  import CircleAlert from '@lucide/svelte/icons/circle-alert';
  import LoaderCircle from '@lucide/svelte/icons/loader-circle';
  import { t } from '$lib/i18n';
  import type { SourceStatus } from '$lib/types';
  import { Badge } from '$lib/components/ui/badge';

  let { status, compact = false }: { status: SourceStatus; compact?: boolean } = $props();

  const labels: Record<string, string> = {
    disabled: t('status.disabled'),
    connecting: t('status.connecting'),
    online: t('status.online'),
    retrying: t('status.retrying'),
    error: t('status.error'),
    stopped: t('status.stopped')
  };

  const variants: Record<string, 'secondary' | 'outline' | 'destructive'> = {
    disabled: 'outline',
    connecting: 'secondary',
    online: 'secondary',
    retrying: 'outline',
    error: 'destructive',
    stopped: 'outline'
  };
</script>

<Badge variant={variants[status.state] ?? 'outline'} class={status.state === 'online' ? 'text-[var(--success)]' : ''}>
  {#if status.state === 'connecting' || status.state === 'retrying'}
    <LoaderCircle class="animate-spin" />
  {:else if status.state === 'online'}
    <Circle class="fill-current" />
  {:else if status.state === 'error'}
    <CircleAlert />
  {:else}
    <Circle />
  {/if}
  {labels[status.state] ?? status.state}
  {#if !compact && status.attempts > 0 && status.state === 'retrying'}
    <span class="opacity-60">{status.attempts}</span>
  {/if}
</Badge>
