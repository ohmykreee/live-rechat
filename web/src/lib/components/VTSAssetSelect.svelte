<script lang="ts">
  import type { VTSSelectOption } from '$lib/vts';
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
    options: VTSSelectOption[];
    placeholder: string;
    searchPlaceholder: string;
    emptyLabel: string;
    noMatchLabel: string;
    disabled?: boolean;
    invalid?: boolean;
  };

  let {
    id,
    value = $bindable(''),
    options,
    placeholder,
    searchPlaceholder,
    emptyLabel,
    noMatchLabel,
    disabled = false,
    invalid = false
  }: Props = $props();

  let open = $state(false);
  let query = $state('');

  const filtered = $derived.by(() => {
    const needle = query.trim().toLocaleLowerCase();
    if (!needle) return options;
    return options.filter(
      (option) =>
        option.label.toLocaleLowerCase().includes(needle) ||
        option.value.toLocaleLowerCase().includes(needle)
    );
  });
  const selectedLabel = $derived(options.find((option) => option.value === value)?.label ?? '');

  $effect(() => {
    if (!open) query = '';
  });
</script>

<Select type="single" bind:open value={value || undefined} onValueChange={(next: string) => (value = next)} {disabled}>
  <SelectTrigger {id} class="w-full" aria-invalid={invalid}>
    <SelectValue placeholder={placeholder}>{selectedLabel}</SelectValue>
  </SelectTrigger>
  <SelectContent>
    <div class="sticky top-0 z-10 border-b bg-popover px-1 pb-1.5 pt-1">
      <Input
        class="h-8"
        bind:value={query}
        placeholder={searchPlaceholder}
        aria-label={searchPlaceholder}
        onkeydown={(event) => event.stopPropagation()}
      />
    </div>
    {#if options.length === 0}
      <div class="px-2 py-1.5 text-xs text-muted-foreground">{emptyLabel}</div>
    {:else if filtered.length === 0}
      <div class="px-2 py-1.5 text-xs text-muted-foreground">{noMatchLabel}</div>
    {:else}
      {#each filtered as option (option.value)}
        <SelectItem value={option.value} label={option.label}>{option.label}</SelectItem>
      {/each}
    {/if}
  </SelectContent>
</Select>
