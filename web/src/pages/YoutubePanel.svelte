<script lang="ts">
  import LoaderCircle from "@lucide/svelte/icons/loader-circle";
  import RefreshCw from "@lucide/svelte/icons/refresh-cw";
  import TriangleAlert from "@lucide/svelte/icons/triangle-alert";
  import { api } from "$lib/api";
  import { t } from "$lib/i18n";
  import type { AppConfig, Notify } from "$lib/types";
  import { cn } from "$lib/utils";
  import { Button } from "$lib/components/ui/button";
  import {
    Card,
    CardAction,
    CardContent,
    CardDescription,
    CardHeader,
    CardTitle,
  } from "$lib/components/ui/card";
  import { Input } from "$lib/components/ui/input";
  import { Label } from "$lib/components/ui/label";
  import { Switch } from "$lib/components/ui/switch";
  import SecretInput from "$lib/components/SecretInput.svelte";

  type Props = {
    config: AppConfig;
    notify: Notify;
  };

  let { config, notify }: Props = $props();

  let restarting = $state(false);

  async function restart(): Promise<void> {
    restarting = true;
    try {
      await api.restartSource("youtube");
      notify("success", t("toast.sourceRestarted"));
    } catch (error) {
      notify(
        "error",
        t("toast.actionFailed", {
          message: error instanceof Error ? error.message : String(error),
        }),
      );
    } finally {
      restarting = false;
    }
  }

  function commitYouTubePollInterval(): void {
    const value = config.sources.youtube.poll_interval_ms;
    if (Number.isFinite(value)) {
      config.sources.youtube.poll_interval_ms = Math.min(
        60000,
        Math.max(1000, Math.trunc(value)),
      );
    }
  }
</script>

<Card>
  <CardHeader>
    <div class="space-y-1">
      <div class="flex items-center gap-4">
        <CardTitle>{t("input.youtube.title")}</CardTitle>
        <Switch
          bind:checked={config.sources.youtube.enabled}
          aria-label={t("input.youtube.title")}
        />
      </div>
      <CardDescription>{t("input.youtube.description")}</CardDescription>
    </div>
    <CardAction>
      <Button
        variant="outline"
        size="sm"
        disabled={!config.sources.youtube.enabled || restarting}
        onclick={() => void restart()}
      >
        {#if restarting}<LoaderCircle
            class="size-3.5 animate-spin"
          />{:else}<RefreshCw class="size-3.5" />{/if}
        {t("common.restartSource")}
      </Button>
    </CardAction>
  </CardHeader>
  <CardContent class="space-y-5">
    <div class="space-y-2">
      <Label>{t("input.youtube.method")}</Label>
      <div class="grid gap-2 sm:grid-cols-2">
        {#each [{ value: "official", title: t("input.youtube.methodOfficial"), hint: t("input.youtube.methodOfficialHint") }, { value: "web", title: t("input.youtube.methodWeb"), hint: t("input.youtube.methodWebHint") }] as method}
          <button
            type="button"
            onclick={() =>
              (config.sources.youtube.method = method.value as
                "official" | "web")}
            class={cn(
              "rounded-lg border bg-transparent px-3 py-2.5 text-left transition-colors",
              config.sources.youtube.method === method.value
                ? "border-ring bg-accent"
                : "hover:bg-muted/50",
            )}
          >
            <span class="block text-sm font-medium">{method.title}</span>
            <span class="mt-0.5 block text-xs text-muted-foreground">
              {method.hint}
            </span>
          </button>
        {/each}
      </div>
    </div>

    <div class="space-y-2">
      <Label for="yt-target">{t("input.youtube.target")}</Label>
      <Input
        id="yt-target"
        bind:value={config.sources.youtube.target}
        placeholder={t("input.youtube.targetPlaceholder")}
      />
      <p class="text-xs text-muted-foreground">
        {t("input.youtube.targetHint")}
      </p>
    </div>

    {#if config.sources.youtube.method === "official"}
      <div class="grid gap-4 sm:grid-cols-2">
        <div class="space-y-2">
          <Label for="yt-key">{t("input.youtube.apiKey")}</Label>
          <SecretInput
            id="yt-key"
            bind:value={config.sources.youtube.api_key}
          />
          <p class="text-xs text-muted-foreground">
            {t("input.youtube.apiKeyHint")}
          </p>
        </div>
        <div class="space-y-2">
          <Label for="yt-interval">{t("input.youtube.pollInterval")}</Label>
          <Input
            id="yt-interval"
            type="number"
            step="500"
            min="1000"
            max="60000"
            bind:value={config.sources.youtube.poll_interval_ms}
            onblur={commitYouTubePollInterval}
          />
          <p class="text-xs text-muted-foreground">
            {t("input.youtube.pollIntervalHint")}
          </p>
        </div>
      </div>
    {:else}
      <div class="max-w-sm space-y-2">
        <Label for="yt-interval">{t("input.youtube.pollInterval")}</Label>
        <Input
          id="yt-interval"
          type="number"
          step="500"
          min="1000"
          max="60000"
          bind:value={config.sources.youtube.poll_interval_ms}
          onblur={commitYouTubePollInterval}
        />
        <p class="text-xs text-muted-foreground">
          {t("input.youtube.pollIntervalHint")}
        </p>
      </div>
    {/if}
    <div
      class="flex items-start gap-2 rounded-lg border bg-muted/40 px-3 py-2.5 text-xs text-muted-foreground"
    >
      <TriangleAlert class="mt-0.5 size-4 shrink-0" />
      <div class="space-y-1">
        <p>{t("input.youtube.noticeOfficial")}</p>
        <p>{t("input.youtube.noticeWeb")}</p>
      </div>
    </div>
  </CardContent>
</Card>
