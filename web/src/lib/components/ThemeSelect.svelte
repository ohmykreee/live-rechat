<script lang="ts">
  import { t } from '$lib/i18n';
  import { Tabs, TabsList, TabsTrigger } from '$lib/components/ui/tabs';

  type Props = {
    value?: 'auto' | 'light' | 'dark';
    label?: string;
  };

  let { value = $bindable('auto'), label }: Props = $props();
</script>

<Tabs bind:value class="w-full">
  <TabsList class="w-full" aria-label={label}>
    <TabsTrigger value="auto" class="flex-1">{t('theme.auto')}</TabsTrigger>
    <TabsTrigger value="light" class="flex-1">{t('theme.light')}</TabsTrigger>
    <TabsTrigger value="dark" class="flex-1">{t('theme.dark')}</TabsTrigger>
  </TabsList>
</Tabs>
