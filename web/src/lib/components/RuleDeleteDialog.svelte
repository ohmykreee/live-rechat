<script lang="ts">
  import type { Snippet } from "svelte";
  import { t } from "$lib/i18n";
  import { Button } from "$lib/components/ui/button";
  import {
    Dialog,
    DialogContent,
    DialogDescription,
    DialogFooter,
    DialogHeader,
    DialogTitle,
  } from "$lib/components/ui/dialog";

  type Props = {
    open?: boolean;
    title: string;
    description: string;
    children?: Snippet;
    onConfirm: () => void;
  };

  let {
    open = $bindable(false),
    title,
    description,
    children,
    onConfirm,
  }: Props = $props();
</script>

<Dialog bind:open>
  <DialogContent>
    <DialogHeader>
      <DialogTitle>{title}</DialogTitle>
      <DialogDescription>{description}</DialogDescription>
    </DialogHeader>
    <div class="rounded-lg border bg-muted/40 px-3 py-2.5">
      {@render children?.()}
    </div>
    <DialogFooter>
      <Button variant="outline" size="sm" onclick={() => (open = false)}>
        {t("common.cancel")}
      </Button>
      <Button variant="destructive" size="sm" onclick={onConfirm}>
        {t("common.delete")}
      </Button>
    </DialogFooter>
  </DialogContent>
</Dialog>
