<script lang="ts">
  import Circle from "@lucide/svelte/icons/circle";
  import LoaderCircle from "@lucide/svelte/icons/loader-circle";
  import LogIn from "@lucide/svelte/icons/log-in";
  import RefreshCw from "@lucide/svelte/icons/refresh-cw";
  import SquareArrowOutUpRight from "@lucide/svelte/icons/square-arrow-out-up-right";
  import TriangleAlert from "@lucide/svelte/icons/triangle-alert";
  import { api } from "$lib/api";
  import { t } from "$lib/i18n";
  import type { AppConfig, Notify } from "$lib/types";
  import { cn } from "$lib/utils";
  import { Badge } from "$lib/components/ui/badge";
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
    status: { dot: string; label: string };
    loginPending: "" | "bilibili" | "kuaishou" | "acfun";
    companionPending: boolean;
    dirty: boolean;
    onLogin: (platform: "bilibili" | "kuaishou" | "acfun") => Promise<void>;
    onOpenCompanion: () => Promise<void>;
    notify: Notify;
  };

  let {
    config,
    status: kuaishouStatus,
    loginPending,
    companionPending,
    dirty,
    onLogin,
    onOpenCompanion,
    notify,
  }: Props = $props();

  const kuaishouLoggedIn = $derived(
    config.sources.kuaishou.cookie.trim() !== "",
  );
  let restarting = $state(false);

  async function restart(): Promise<void> {
    restarting = true;
    try {
      await api.restartSource("kuaishou");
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
        <CardTitle>{t("input.kuaishou.title")}</CardTitle>
        <Switch
          bind:checked={config.sources.kuaishou.enabled}
          aria-label={t("input.kuaishou.title")}
        />
      </div>
      <CardDescription>{t("input.kuaishou.description")}</CardDescription>
    </div>
    <CardAction>
      <Button
        variant="outline"
        size="sm"
        disabled={!config.sources.kuaishou.enabled || restarting}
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
      <Label>{t("input.kuaishou.method")}</Label>
      <div class="grid gap-2 sm:grid-cols-3">
        {#each [{ value: "companion", title: t("input.kuaishou.methodCompanion"), hint: t("input.kuaishou.methodCompanionHint") }, { value: "relay", title: t("input.kuaishou.methodRelay"), hint: t("input.kuaishou.methodRelayHint") }, { value: "web", title: t("input.kuaishou.methodWeb"), hint: t("input.kuaishou.methodWebHint") }] as method}
          <button
            type="button"
            onclick={() =>
              (config.sources.kuaishou.method = method.value as
                "web" | "companion" | "relay")}
            class={cn(
              "rounded-lg border bg-transparent px-3 py-2.5 text-left transition-colors",
              config.sources.kuaishou.method === method.value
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
      {#if config.sources.kuaishou.method === "web"}
        <div
          class="flex flex-wrap items-center justify-between gap-2 rounded-lg border bg-muted/40 px-3 py-2"
        >
          <Badge
            variant={kuaishouLoggedIn ? "secondary" : "outline"}
            class={kuaishouLoggedIn ? "text-[var(--success)]" : ""}
          >
            {#if kuaishouLoggedIn}<Circle class="fill-current" />{:else}<Circle
              />{/if}
            {kuaishouLoggedIn ? t("common.loggedIn") : t("common.loggedOut")}
          </Badge>
          <Button
            variant="outline"
            size="sm"
            disabled={loginPending !== ""}
            onclick={() => void onLogin("kuaishou")}
          >
            {#if loginPending === "kuaishou"}<LoaderCircle
                class="size-3.5 animate-spin"
              />{:else}<LogIn class="size-3.5" />{/if}
            {kuaishouLoggedIn ? t("common.relogin") : t("common.login")}
          </Button>
        </div>
      {:else if config.sources.kuaishou.method === "companion"}
        <div
          class="flex flex-wrap items-center justify-between gap-2 rounded-lg border bg-muted/40 px-3 py-2"
        >
          <div class="flex items-center gap-2">
            <span class="text-xs text-muted-foreground">
              {t("input.kuaishou.connectionStatus")}
            </span>
            <Badge variant="outline" class="gap-1.5">
              <span
                class={cn("size-2 rounded-full", kuaishouStatus.dot)}
                role="img"
                aria-label={kuaishouStatus.label}
              ></span>
              {kuaishouStatus.label}
            </Badge>
          </div>
          <Button
            variant="outline"
            size="sm"
            disabled={companionPending || dirty}
            onclick={() => void onOpenCompanion()}
          >
            {#if !dirty}
              {#if companionPending}<LoaderCircle
                  class="size-3.5 animate-spin"
                />{:else}<SquareArrowOutUpRight class="size-3.5" />{/if}
            {/if}
            {dirty
              ? t("input.kuaishou.saveBeforeOpen")
              : t("input.kuaishou.openCompanion")}
          </Button>
        </div>
      {/if}
    </div>

    {#if config.sources.kuaishou.method === "web"}
      <div class="space-y-2">
        <Label for="ks-room">{t("input.kuaishou.room")}</Label>
        <Input
          id="ks-room"
          bind:value={config.sources.kuaishou.room}
          placeholder={t("input.kuaishou.roomPlaceholder")}
        />
        <p class="text-xs text-muted-foreground">
          {t("input.kuaishou.roomHint")}
        </p>
      </div>
    {:else if config.sources.kuaishou.method === "companion"}
      <div class="space-y-1">
        <div class="flex items-center gap-4">
          <p class="text-sm font-medium">{t("input.kuaishou.inject")}</p>
          <Switch
            bind:checked={config.sources.kuaishou.inject}
            aria-label={t("input.kuaishou.inject")}
          />
        </div>
        <p class="text-xs text-muted-foreground">
          {t("input.kuaishou.injectHint")}
        </p>
      </div>
      <div class="space-y-2">
        <Label for="ks-companion-exe">
          {t("input.kuaishou.companionExecutable")}
        </Label>
        <Input
          id="ks-companion-exe"
          bind:value={config.sources.kuaishou.executable}
          placeholder={t("input.kuaishou.companionExecutablePlaceholder")}
          class="font-mono text-xs"
        />
        <p class="text-xs text-muted-foreground">
          {t("input.kuaishou.companionExecutableHint")}
        </p>
      </div>
    {:else}
      <div class="grid gap-4 sm:grid-cols-2">
        <div class="space-y-2">
          <Label for="ks-relay">{t("input.kuaishou.relayUrl")}</Label>
          <Input
            id="ks-relay"
            bind:value={config.sources.kuaishou.relay_url}
            placeholder={t("input.kuaishou.relayPlaceholder")}
          />
        </div>
        <div class="space-y-2">
          <Label for="ks-token">{t("input.kuaishou.relayToken")}</Label>
          <SecretInput
            id="ks-token"
            bind:value={config.sources.kuaishou.relay_token}
          />
        </div>
      </div>
      <p class="text-xs text-muted-foreground">
        {t("input.kuaishou.relayUrlHint")}
        {t("input.kuaishou.relayTokenHint")}
      </p>
    {/if}
    <div
      class="flex items-start gap-2 rounded-lg border bg-muted/40 px-3 py-2.5 text-xs text-muted-foreground"
    >
      <TriangleAlert class="mt-0.5 size-4 shrink-0" />
      <div class="space-y-1">
        <p>{t("input.kuaishou.noticeCompanion")}</p>
        <p>{t("input.kuaishou.noticeWeb")}</p>
        <p>{t("input.kuaishou.noticeRelay")}</p>
      </div>
    </div>
  </CardContent>
</Card>
