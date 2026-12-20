<script lang="ts">
  import type { Language } from "$lib/types";
  import { Tabs, TabsList, TabsTrigger } from "$lib/components/ui/tabs";

  type Props = {
    value?: Language;
    label?: string;
  };

  let { value = $bindable("zh-Hans"), label }: Props = $props();
</script>

<Tabs bind:value class="w-full">
  <TabsList
    class="grid w-full grid-cols-3 group-data-horizontal/tabs:h-auto sm:grid-cols-4"
    aria-label={label}
  >
    <TabsTrigger value="zh-Hans" class="flex-1">简体中文</TabsTrigger>
    <TabsTrigger value="zh-Hant" class="flex-1">繁體中文</TabsTrigger>
    <TabsTrigger value="ja" class="flex-1">日本語</TabsTrigger>
    <TabsTrigger value="en" class="flex-1">English</TabsTrigger>
  </TabsList>
</Tabs>
