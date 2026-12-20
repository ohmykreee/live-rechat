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

  type Props = {
    config: AppConfig;
    notify: Notify;
  };

  let { config, notify }: Props = $props();

  let restarting = $state(false);

  async function restart(): Promise<void> {
    restarting = true;
    try {
      await api.restartSource("twitch");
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
</script>

<Card>
  <CardHeader>
    <div class="space-y-1">
      <div class="flex items-center gap-4">
        <CardTitle>{t("input.twitch.title")}</CardTitle>
        <Switch
          bind:checked={config.sources.twitch.enabled}
          aria-label={t("input.twitch.title")}
        />
      </div>
      <CardDescription>{t("input.twitch.description")}</CardDescription>
    </div>
    <CardAction>
      <Button
        variant="outline"
        size="sm"
        disabled={!config.sources.twitch.enabled || restarting}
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
      <Label>{t("input.twitch.method")}</Label>
      <div class="grid gap-2 sm:grid-cols-2">
        {#each [{ value: "eventsub", title: t("input.twitch.methodEventSub"), hint: t("input.twitch.methodEventSubHint") }, { value: "irc", title: t("input.twitch.methodIRC"), hint: t("input.twitch.methodIRCHint") }] as method}
          <button
            type="button"
            onclick={() =>
              (config.sources.twitch.method = method.value as
                "eventsub" | "irc")}
            class={cn(
              "rounded-lg border bg-transparent px-3 py-2.5 text-left transition-colors",
              config.sources.twitch.method === method.value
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
      <Label for="tw-channel">{t("input.twitch.channel")}</Label>
      <Input
        id="tw-channel"
        bind:value={config.sources.twitch.channel}
        placeholder={t("input.twitch.channelPlaceholder")}
      />
      <p class="text-xs text-muted-foreground">
        {t("input.twitch.channelHint")}
      </p>
    </div>

    <div class="space-y-2">
      <Label for="tw-token">{t("input.twitch.accessToken")}</Label>
      <Input
        id="tw-token"
        type="password"
        autocomplete="off"
        bind:value={config.sources.twitch.access_token}
      />
      <p class="text-xs text-muted-foreground">
        {config.sources.twitch.method === "eventsub"
          ? t("input.twitch.accessTokenHintEventSub")
          : t("input.twitch.accessTokenHintIRC")}
      </p>
    </div>

    {#if config.sources.twitch.method === "eventsub"}
      <div class="grid gap-4 sm:grid-cols-2">
        <div class="space-y-2">
          <Label for="tw-client">{t("input.twitch.clientId")}</Label>
          <Input id="tw-client" bind:value={config.sources.twitch.client_id} />
          <p class="text-xs text-muted-foreground">
            {t("input.twitch.clientIdHint")}
          </p>
        </div>
        <div class="space-y-2">
          <Label for="tw-secret">{t("input.twitch.clientSecret")}</Label>
          <Input
            id="tw-secret"
            type="password"
            autocomplete="off"
            bind:value={config.sources.twitch.client_secret}
          />
          <p class="text-xs text-muted-foreground">
            {t("input.twitch.clientSecretHint")}
          </p>
        </div>
      </div>
      <div class="space-y-2">
        <Label for="tw-refresh">{t("input.twitch.refreshToken")}</Label>
        <Input
          id="tw-refresh"
          type="password"
          autocomplete="off"
          bind:value={config.sources.twitch.refresh_token}
        />
        <p class="text-xs text-muted-foreground">
          {t("input.twitch.refreshTokenHint")}
        </p>
      </div>
    {:else}
      <div class="space-y-4 border-t pt-4">
        <div class="space-y-1">
          <p class="text-sm font-medium">{t("input.twitch.renewalTitle")}</p>
          <p class="text-xs text-muted-foreground">
            {t("input.twitch.renewalHint")}
          </p>
        </div>
        <div class="grid gap-4 sm:grid-cols-2">
          <div class="space-y-2">
            <Label for="tw-client">{t("input.twitch.clientId")}</Label>
            <Input
              id="tw-client"
              bind:value={config.sources.twitch.client_id}
            />
            <p class="text-xs text-muted-foreground">
              {t("input.twitch.clientIdOptionalHint")}
            </p>
          </div>
          <div class="space-y-2">
            <Label for="tw-secret">{t("input.twitch.clientSecret")}</Label>
            <Input
              id="tw-secret"
              type="password"
              autocomplete="off"
              bind:value={config.sources.twitch.client_secret}
            />
            <p class="text-xs text-muted-foreground">
              {t("input.twitch.clientSecretHint")}
            </p>
          </div>
        </div>
        <div class="space-y-2">
          <Label for="tw-refresh">{t("input.twitch.refreshToken")}</Label>
          <Input
            id="tw-refresh"
            type="password"
            autocomplete="off"
            bind:value={config.sources.twitch.refresh_token}
          />
          <p class="text-xs text-muted-foreground">
            {t("input.twitch.refreshTokenHint")}
          </p>
        </div>
      </div>
    {/if}
    <div
      class="flex items-start gap-2 rounded-lg border bg-muted/40 px-3 py-2.5 text-xs text-muted-foreground"
    >
      <TriangleAlert class="mt-0.5 size-4 shrink-0" />
      <div class="space-y-1">
        <p>{t("input.twitch.noticeEventSub")}</p>
        <p>{t("input.twitch.noticeIRC")}</p>
      </div>
    </div>
  </CardContent>
</Card>
