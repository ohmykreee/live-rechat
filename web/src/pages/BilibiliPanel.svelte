<script lang="ts">
  import Circle from "@lucide/svelte/icons/circle";
  import ExternalLink from "@lucide/svelte/icons/external-link";
  import LoaderCircle from "@lucide/svelte/icons/loader-circle";
  import LogIn from "@lucide/svelte/icons/log-in";
  import RefreshCw from "@lucide/svelte/icons/refresh-cw";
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
    loginPending: "" | "bilibili" | "kuaishou" | "acfun";
    onLogin: (platform: "bilibili" | "kuaishou" | "acfun") => Promise<void>;
    notify: Notify;
  };

  let { config, loginPending, onLogin, notify }: Props = $props();

  const bilibiliLoggedIn = $derived(
    config.sources.bilibili.cookie.trim() !== "",
  );
  let restarting = $state(false);

  async function restart(): Promise<void> {
    restarting = true;
    try {
      await api.restartSource("bilibili");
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
        <CardTitle>{t("input.bilibili.title")}</CardTitle>
        <Switch
          bind:checked={config.sources.bilibili.enabled}
          aria-label={t("input.bilibili.title")}
        />
      </div>
      <CardDescription>{t("input.bilibili.description")}</CardDescription>
    </div>
    <CardAction>
      <Button
        variant="outline"
        size="sm"
        disabled={!config.sources.bilibili.enabled || restarting}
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
      <Label>{t("input.bilibili.method")}</Label>
      <div class="grid gap-2 sm:grid-cols-2">
        {#each [{ value: "official", title: t("input.bilibili.methodOfficial"), hint: t("input.bilibili.methodOfficialHint") }, { value: "web", title: t("input.bilibili.methodWeb"), hint: t("input.bilibili.methodWebHint") }] as method}
          <button
            type="button"
            onclick={() =>
              (config.sources.bilibili.method = method.value as
                "web" | "official")}
            class={cn(
              "rounded-lg border bg-transparent px-3 py-2.5 text-left transition-colors",
              config.sources.bilibili.method === method.value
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
      {#if config.sources.bilibili.method === "web"}
        <div
          class="flex flex-wrap items-center justify-between gap-2 rounded-lg border bg-muted/40 px-3 py-2"
        >
          <Badge
            variant={bilibiliLoggedIn ? "secondary" : "outline"}
            class={bilibiliLoggedIn ? "text-[var(--success)]" : ""}
          >
            {#if bilibiliLoggedIn}<Circle class="fill-current" />{:else}<Circle
              />{/if}
            {bilibiliLoggedIn ? t("common.loggedIn") : t("common.loggedOut")}
          </Badge>
          <Button
            variant="outline"
            size="sm"
            disabled={loginPending !== ""}
            onclick={() => void onLogin("bilibili")}
          >
            {#if loginPending === "bilibili"}<LoaderCircle
                class="size-3.5 animate-spin"
              />{:else}<LogIn class="size-3.5" />{/if}
            {bilibiliLoggedIn ? t("common.relogin") : t("common.login")}
          </Button>
        </div>
      {/if}
    </div>

    {#if config.sources.bilibili.method === "web"}
      <div class="space-y-2">
        <Label for="bili-room">{t("input.bilibili.roomId")}</Label>
        <Input
          id="bili-room"
          bind:value={config.sources.bilibili.room_id}
          placeholder={t("input.bilibili.roomPlaceholder")}
        />
        <p class="text-xs text-muted-foreground">
          {t("input.bilibili.roomIdHint")}
        </p>
      </div>
    {:else}
      <div class="grid gap-4 sm:grid-cols-2">
        <div class="space-y-2 sm:col-span-2">
          <Label for="bili-identity">{t("input.bilibili.identityCode")}</Label>
          <SecretInput
            id="bili-identity"
            bind:value={config.sources.bilibili.identity_code}
            placeholder={t("input.bilibili.identityPlaceholder")}
          />
          <p class="text-xs text-muted-foreground">
            {t("input.bilibili.identityCodeHint")}
          </p>
        </div>
        <div class="space-y-2">
          <Label for="bili-appid">{t("input.bilibili.appId")}</Label>
          <Input id="bili-appid" bind:value={config.sources.bilibili.app_id} />
        </div>
        <div class="space-y-2">
          <Label for="bili-sign">{t("input.bilibili.signUrl")}</Label>
          <Input id="bili-sign" bind:value={config.sources.bilibili.sign_url} />
          <p class="text-xs text-muted-foreground">
            {t("input.bilibili.signUrlHint")}
          </p>
        </div>
      </div>
    {/if}
    <div
      class="flex items-start gap-2 rounded-lg border bg-muted/40 px-3 py-2.5 text-xs text-muted-foreground"
    >
      <TriangleAlert class="mt-0.5 size-4 shrink-0" />
      <div class="space-y-1">
        <p>{t("input.bilibili.noticeOfficial")}</p>
        <p>{t("input.bilibili.noticeWeb")}</p>
        <p>
          {t("input.bilibili.appIdCreditPrefix")}<a
            class="inline-flex items-center gap-0.5 font-medium text-foreground underline decoration-border underline-offset-2 hover:decoration-foreground"
            href="https://github.com/copyliu/bililive_dm"
            target="_blank"
            rel="noreferrer"
          >
            {t("input.bilibili.appIdCreditProject")}<ExternalLink
              class="size-3"
            />
          </a>{t("input.bilibili.appIdCreditSuffix")}
        </p>
      </div>
    </div>
  </CardContent>
</Card>
