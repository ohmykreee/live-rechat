<script lang="ts">
  import type { Mapping } from '$lib/types';
  import { t } from '$lib/i18n';
  import { filterMappings, selectableMappings } from '$lib/match-rule';
  import { Input } from '$lib/components/ui/input';
  import {
    Select,
    SelectContent,
    SelectItem,
    SelectTrigger,
    SelectValue
  } from '$lib/components/ui/select';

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

  let { id, value = $bindable(''), mappings, platforms, kind, anyLabel, legacyId = '', onchange }: Props = $props();
  let open = $state(false);
  let query = $state('');

  const options = $derived(uniqueByName(selectableMappings(mappings, platforms, kind)));
  const filtered = $derived(uniqueByName(filterMappings(options, query)));
  const selectedLabel = $derived(
    mappings.find((mapping) => mapping.name === value)?.name ||
      mappings.find((mapping) => mapping.id === legacyId)?.name ||
      anyLabel
  );

  function uniqueByName(items: Mapping[]): Mapping[] {
    const seen = new Set<string>();
    return items.filter((mapping) => {
      if (seen.has(mapping.name)) return false;
      seen.add(mapping.name);
      return true;
    });
  }

  $effect(() => {
    if (!open) query = '';
  });

  function change(next: string): void {
    value = next === '__any__' ? '' : next;
    onchange?.(value);
  }
</script>

<Select type="single" bind:open value={value || '__any__'} onValueChange={change}>
  <SelectTrigger {id} class="w-full">
    <SelectValue placeholder={anyLabel}>{selectedLabel}</SelectValue>
  </SelectTrigger>
  <SelectContent>
    <div class="sticky top-0 z-10 border-b bg-popover px-1 pb-1.5 pt-1">
      <Input
        class="h-8"
        bind:value={query}
        placeholder={t('common.searchStyles')}
        aria-label={t('common.searchStyles')}
        onkeydown={(event) => event.stopPropagation()}
      />
    </div>
    <SelectItem value="__any__" label={anyLabel}>{anyLabel}</SelectItem>
    {#each filtered as mapping (mapping.name)}
      <SelectItem value={mapping.name} label={mapping.name}>{mapping.name}</SelectItem>
    {:else}
      <div class="px-2 py-1.5 text-xs text-muted-foreground">{t('common.noMatchingStyles')}</div>
    {/each}
  </SelectContent>
</Select>
