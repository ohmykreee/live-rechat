<script lang="ts">
  import { untrack } from "svelte";
  import FaceSlightlySmilingPlus from "@lucide/svelte/icons/face-slightly-smiling-plus";
  import Gamepad2 from "@lucide/svelte/icons/gamepad-2";
  import MessagesSquare from "@lucide/svelte/icons/messages-square";
  import Webhook from "@lucide/svelte/icons/webhook";
  import Zap from "@lucide/svelte/icons/zap";
  import { api } from "$lib/api";
  import { consumerWarning } from "$lib/consumer-status";
  import { t } from "$lib/i18n";
  import type {
    AppConfig,
    ImportedSettings,
    Mapping,
    Notify,
    StateResponse,
  } from "$lib/types";
  import { cn } from "$lib/utils";
  import {
    Tabs,
    TabsContent,
    TabsList,
    TabsTrigger,
  } from "$lib/components/ui/tabs";
  import TabsScroller from "$lib/components/TabsScroller.svelte";
  import DGLabConsumerPanel from "./DGLabConsumerPanel.svelte";
  import OscConsumerPanel from "./OscConsumerPanel.svelte";
  import VTSConsumerPanel from "./VTSConsumerPanel.svelte";
  import WebConsumerPanel from "./WebConsumerPanel.svelte";
  import WebhookConsumerPanel from "./WebhookConsumerPanel.svelte";

  type Props = {
    config: AppConfig;
    liveState: StateResponse | null;
    notify: Notify;
    dirty: boolean;
    mappingsRevision: number;
    onImported: (outcome: ImportedSettings) => void;
    onRefreshState?: () => Promise<void> | void;
    onConfigSynced: (config: AppConfig) => void;
  };

  let {
    config,
    liveState,
    notify,
    dirty,
    mappingsRevision,
    onImported,
    onRefreshState,
    onConfigSynced,
  }: Props = $props();

  let sectionTab = $state("web");
  let mappings = $state<Mapping[]>([]);

  const webWarning = $derived(consumerWarning(liveState, "web"));
  const oscWarning = $derived(consumerWarning(liveState, "osc"));
  const vtsWarning = $derived(consumerWarning(liveState, "vts"));
  const dglabWarning = $derived(consumerWarning(liveState, "dglab"));
  const webhookWarning = $derived(consumerWarning(liveState, "webhook"));

  // A gift catalog can create thousands of styles, and the picker searches all
  // of them, so read every page instead of the first 300 rows.
  const MAPPING_PAGE_SIZE = 500;

  async function loadMappings(): Promise<void> {
    try {
      const items: Mapping[] = [];
      for (;;) {
        const response = await api.mappings({
          limit: MAPPING_PAGE_SIZE,
          offset: items.length,
        });
        items.push(...response.items);
        if (response.items.length === 0 || items.length >= response.total)
          break;
      }
      mappings = items;
    } catch {
      // Keep the last good list: a failed refresh must not empty the pickers.
    }
  }

  let loadedRevision = -1;
  $effect(() => {
    const revision = mappingsRevision;
    if (revision === loadedRevision) return;
    loadedRevision = revision;
    untrack(() => void loadMappings());
  });

  function onDialogOpen(): void {
    // A style created since the last dialog opened has to be selectable, so
    // every open reloads the list while the picker keeps showing the old one.
    untrack(() => void loadMappings());
  }
</script>

{#snippet consumerDot(enabled: boolean, warning: boolean)}
  {@const label = !enabled
    ? t("status.disabled")
    : warning
      ? t("status.warning")
      : t("common.enabled")}
  <span
    class={cn(
      "size-2 rounded-full",
      !enabled
        ? "bg-muted-foreground/40"
        : warning
          ? "bg-destructive"
          : "bg-[var(--success)]",
    )}
    role="img"
    aria-label={label}
    title={label}
  ></span>
{/snippet}

<div class="space-y-5">
  <Tabs bind:value={sectionTab} class="gap-4">
    <TabsScroller variant="line">
      <TabsList
        variant="line"
        class="w-max min-w-full justify-start border-b pb-[5px]"
      >
        <TabsTrigger value="web" class="flex-none gap-2 px-3">
          <MessagesSquare class="size-3.5" />
          {t("consumers.web.title")}
          {@render consumerDot(liveState?.web.enabled ?? false, webWarning)}
        </TabsTrigger>
        <TabsTrigger value="vrchat" class="flex-none gap-2 px-3">
          <Gamepad2 class="size-3.5" />
          {t("consumers.osc.title")}
          {@render consumerDot(liveState?.osc.enabled ?? false, oscWarning)}
        </TabsTrigger>
        <TabsTrigger value="vts" class="flex-none gap-2 px-3">
          <FaceSlightlySmilingPlus class="size-3.5" />
          {t("consumers.vts.title")}
          {@render consumerDot(liveState?.vts.enabled ?? false, vtsWarning)}
        </TabsTrigger>
        <TabsTrigger value="dglab" class="flex-none gap-2 px-3">
          <Zap class="size-3.5" />
          {t("consumers.dglab.title")}
          {@render consumerDot(liveState?.dglab.enabled ?? false, dglabWarning)}
        </TabsTrigger>
        <TabsTrigger value="webhook" class="flex-none gap-2 px-3">
          <Webhook class="size-3.5" />
          {t("consumers.webhook.title")}
          {@render consumerDot(
            liveState?.webhook.enabled ?? false,
            webhookWarning,
          )}
        </TabsTrigger>
      </TabsList>
    </TabsScroller>

    <TabsContent value="web">
      <WebConsumerPanel
        {config}
        {liveState}
        {notify}
        {dirty}
        {mappings}
        {onImported}
        {onDialogOpen}
      />
    </TabsContent>

    <TabsContent value="vrchat">
      <OscConsumerPanel
        {config}
        {liveState}
        {notify}
        {dirty}
        {mappings}
        {onImported}
        {onDialogOpen}
      />
    </TabsContent>

    <TabsContent value="vts">
      <VTSConsumerPanel
        {config}
        {liveState}
        {notify}
        {dirty}
        {mappingsRevision}
        {onImported}
        {onRefreshState}
        {onConfigSynced}
      />
    </TabsContent>

    <TabsContent value="dglab">
      <DGLabConsumerPanel
        {config}
        {liveState}
        {notify}
        {dirty}
        {mappings}
        {onImported}
        {onRefreshState}
        {onDialogOpen}
        active={sectionTab === "dglab"}
      />
    </TabsContent>

    <TabsContent value="webhook">
      <WebhookConsumerPanel
        {config}
        {liveState}
        {notify}
        {dirty}
        {mappings}
        {onImported}
        {onDialogOpen}
      />
    </TabsContent>
  </Tabs>
</div>
