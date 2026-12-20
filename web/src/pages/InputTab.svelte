<script lang="ts">
  import { t } from "$lib/i18n";
  import type { AppConfig, Notify, StateResponse } from "$lib/types";
  import { cn } from "$lib/utils";
  import {
    Tabs,
    TabsContent,
    TabsList,
    TabsTrigger,
  } from "$lib/components/ui/tabs";
  import TabsScroller from "$lib/components/TabsScroller.svelte";
  import PlatformIcon from "$lib/components/platform-icon.svelte";
  import AcFunPanel from "./AcFunPanel.svelte";
  import BilibiliPanel from "./BilibiliPanel.svelte";
  import KuaishouPanel from "./KuaishouPanel.svelte";
  import TwitchPanel from "./TwitchPanel.svelte";
  import YoutubePanel from "./YoutubePanel.svelte";

  type Props = {
    config: AppConfig;
    liveState: StateResponse | null;
    loginPending: "" | "bilibili" | "kuaishou" | "acfun";
    companionPending: boolean;
    dirty: boolean;
    onLogin: (platform: "bilibili" | "kuaishou" | "acfun") => Promise<void>;
    onOpenCompanion: () => Promise<void>;
    notify: Notify;
  };

  let {
    config,
    liveState,
    loginPending,
    companionPending,
    dirty,
    onLogin,
    onOpenCompanion,
    notify,
  }: Props = $props();
  let platformTab = $state("bilibili");

  const bilibiliStatus = $derived(platformStatus("bilibili"));
  const kuaishouStatus = $derived(platformStatus("kuaishou"));
  const acfunStatus = $derived(platformStatus("acfun"));
  const youtubeStatus = $derived(platformStatus("youtube"));
  const twitchStatus = $derived(platformStatus("twitch"));

  function platformStatus(id: string): { dot: string; label: string } {
    const source = liveState?.sources.find((item) => item.id === id);
    if (!source) {
      return { dot: "bg-muted-foreground/40", label: t("common.unknown") };
    }
    if (source.state === "disabled") {
      return { dot: "bg-muted-foreground/40", label: t("status.disabled") };
    }
    if (source.state === "online") {
      return { dot: "bg-[var(--success)]", label: t("status.online") };
    }
    const key = `status.${source.state}`;
    const label = t(key);
    return {
      dot: "bg-destructive",
      label: label === key ? t("status.error") : label,
    };
  }
</script>

<div class="space-y-5">
  <Tabs bind:value={platformTab} class="gap-4">
    <TabsScroller variant="line">
      <TabsList
        variant="line"
        class="w-max min-w-full justify-start border-b pb-[5px]"
      >
        <TabsTrigger value="bilibili" class="flex-none gap-2 px-3">
          <PlatformIcon platform="bilibili" />
          {t("platform.bilibili")}
          <span
            class={cn("size-2 rounded-full", bilibiliStatus.dot)}
            role="img"
            aria-label={bilibiliStatus.label}
            title={bilibiliStatus.label}
          ></span>
        </TabsTrigger>
        <TabsTrigger value="kuaishou" class="flex-none gap-2 px-3">
          <PlatformIcon platform="kuaishou" />
          {t("platform.kuaishou")}
          <span
            class={cn("size-2 rounded-full", kuaishouStatus.dot)}
            role="img"
            aria-label={kuaishouStatus.label}
            title={kuaishouStatus.label}
          ></span>
        </TabsTrigger>
        <TabsTrigger value="acfun" class="flex-none gap-2 px-3">
          <PlatformIcon platform="acfun" />
          {t("platform.acfun")}
          <span
            class={cn("size-2 rounded-full", acfunStatus.dot)}
            role="img"
            aria-label={acfunStatus.label}
            title={acfunStatus.label}
          ></span>
        </TabsTrigger>
        <TabsTrigger value="youtube" class="flex-none gap-2 px-3">
          <PlatformIcon platform="youtube" />
          {t("platform.youtube")}
          <span
            class={cn("size-2 rounded-full", youtubeStatus.dot)}
            role="img"
            aria-label={youtubeStatus.label}
            title={youtubeStatus.label}
          ></span>
        </TabsTrigger>
        <TabsTrigger value="twitch" class="flex-none gap-2 px-3">
          <PlatformIcon platform="twitch" />
          {t("platform.twitch")}
          <span
            class={cn("size-2 rounded-full", twitchStatus.dot)}
            role="img"
            aria-label={twitchStatus.label}
            title={twitchStatus.label}
          ></span>
        </TabsTrigger>
      </TabsList>
    </TabsScroller>

    <TabsContent value="bilibili">
      <BilibiliPanel {config} {loginPending} {onLogin} {notify} />
    </TabsContent>

    <TabsContent value="kuaishou">
      <KuaishouPanel
        {config}
        status={kuaishouStatus}
        {loginPending}
        {companionPending}
        {dirty}
        {onLogin}
        {onOpenCompanion}
        {notify}
      />
    </TabsContent>

    <TabsContent value="acfun">
      <AcFunPanel {config} {loginPending} {onLogin} {notify} />
    </TabsContent>

    <TabsContent value="youtube">
      <YoutubePanel {config} {notify} />
    </TabsContent>

    <TabsContent value="twitch">
      <TwitchPanel {config} {notify} />
    </TabsContent>
  </Tabs>
</div>
