<script lang="ts">
  import Circle from "@lucide/svelte/icons/circle";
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

  type Props = {
    config: AppConfig;
    loginPending: "" | "bilibili" | "kuaishou" | "acfun";
    onLogin: (platform: "bilibili" | "kuaishou" | "acfun") => Promise<void>;
    notify: Notify;
  };

  let { config, loginPending, onLogin, notify }: Props = $props();

  const acfunLoggedIn = $derived(config.sources.acfun.cookie.trim() !== "");
  let restarting = $state(false);

  async function restart(): Promise<void> {
    restarting = true;
    try {
      await api.restartSource("acfun");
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
        <CardTitle>{t("input.acfun.title")}</CardTitle>
        <Switch
          bind:checked={config.sources.acfun.enabled}
          aria-label={t("input.acfun.title")}
        />
      </div>
      <CardDescription>{t("input.acfun.description")}</CardDescription>
    </div>
    <CardAction>
      <Button
        variant="outline"
        size="sm"
        disabled={!config.sources.acfun.enabled || restarting}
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
      <Label>{t("input.acfun.method")}</Label>
      <div class="grid gap-2 sm:grid-cols-2">
        {#each [{ value: "anonymous", title: t("input.acfun.methodAnonymous"), hint: t("input.acfun.methodAnonymousHint") }, { value: "login", title: t("input.acfun.methodLogin"), hint: t("input.acfun.methodLoginHint") }] as method}
          <button
            type="button"
            onclick={() =>
              (config.sources.acfun.method = method.value as
                "anonymous" | "login")}
            class={cn(
              "rounded-lg border bg-transparent px-3 py-2.5 text-left transition-colors",
              config.sources.acfun.method === method.value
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
      {#if config.sources.acfun.method === "login"}
        <div
          class="flex flex-wrap items-center justify-between gap-2 rounded-lg border bg-muted/40 px-3 py-2"
        >
          <Badge
            variant={acfunLoggedIn ? "secondary" : "outline"}
            class={acfunLoggedIn ? "text-[var(--success)]" : ""}
          >
            {#if acfunLoggedIn}<Circle class="fill-current" />{:else}<Circle
              />{/if}
            {acfunLoggedIn ? t("common.loggedIn") : t("common.loggedOut")}
          </Badge>
          <Button
            variant="outline"
            size="sm"
            disabled={loginPending !== ""}
            onclick={() => void onLogin("acfun")}
          >
            {#if loginPending === "acfun"}<LoaderCircle
                class="size-3.5 animate-spin"
              />{:else}<LogIn class="size-3.5" />{/if}
            {acfunLoggedIn ? t("common.relogin") : t("common.login")}
          </Button>
        </div>
      {/if}
    </div>

    <div class="space-y-2">
      <Label for="ac-room">{t("input.acfun.room")}</Label>
      <Input
        id="ac-room"
        bind:value={config.sources.acfun.room}
        placeholder={t("input.acfun.roomPlaceholder")}
      />
      <p class="text-xs text-muted-foreground">{t("input.acfun.roomHint")}</p>
    </div>

    <div
      class="flex items-start gap-2 rounded-lg border bg-muted/40 px-3 py-2.5 text-xs text-muted-foreground"
    >
      <TriangleAlert class="mt-0.5 size-4 shrink-0" />
      <div class="space-y-1">
        <p>{t("input.acfun.noticeAnonymous")}</p>
        <p>{t("input.acfun.noticeLogin")}</p>
      </div>
    </div>
  </CardContent>
</Card>
