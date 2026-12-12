<script lang="ts">
  import { t } from '$lib/i18n';
  import { api } from '$lib/api';
  import type { DGLabWaveformPreview, DGLabWaveformSample } from '$lib/types';
  import {
    Dialog,
    DialogContent,
    DialogDescription,
    DialogFooter,
    DialogHeader,
    DialogTitle
  } from '$lib/components/ui/dialog';
  import { Button } from '$lib/components/ui/button';
  import { Slider } from '$lib/components/ui/slider';
  import { DGLAB_BUILTIN_WAVEFORMS, type DGLabBuiltinWaveform } from '$lib/dglab-waveforms';
  import { LoaderCircle, Pause, Play, TriangleAlert } from '@lucide/svelte';
  import { cn } from '$lib/utils';

  type Props = {
    open?: boolean;
    text?: string;
    title: string;
    picker?: boolean;
    selected?: DGLabBuiltinWaveform;
  };

  let {
    open = $bindable(false),
    text = '',
    title,
    picker = false,
    selected = $bindable('tide')
  }: Props = $props();

  type Mark = {
    time: number;
    amplitude: number;
  };

  type DisplayMark = {
    key: string;
    left: number;
    amplitude: number;
  };

  const WINDOW_MS = 2000;
  const SAMPLE_MS = 25;

  let loading = $state(false);
  let refreshing = $state(false);
  let error = $state('');
  let preview = $state<DGLabWaveformPreview | null>(null);
  let playing = $state(false);
  let currentMS = $state(0);
  let loadSeq = 0;
  // Plain flag: the effect below must not track the preview it keeps on screen.
  let loaded = false;
  // Wall-clock anchor for the running preview: position at anchorAt.
  let anchorMS = 0;
  let anchorAt = 0;

  const durationMS = $derived(preview?.rendered_ms ?? 0);
  const currentFrame = $derived(
    preview ? Math.min(preview.frames, Math.floor(currentMS / 100) + 1) : 0
  );
  const sample = $derived.by((): DGLabWaveformSample | null => {
    const samples = preview?.samples;
    if (!samples?.length) return null;
    const index = Math.min(samples.length - 1, Math.max(0, Math.floor(currentMS / SAMPLE_MS)));
    return samples[index];
  });

  const marks = $derived.by((): Mark[] => {
    const samples = preview?.samples ?? [];
    const result: Mark[] = [];
    let phase = 0;
    for (const item of samples) {
      if (phase <= 0) {
        if (item.amplitude > 0) result.push({ time: item.time_ms, amplitude: item.amplitude });
        phase += Math.max(item.period_ms, 10);
      }
      phase -= SAMPLE_MS;
    }
    return result;
  });

  // The playhead stays in the middle of the chart; the waveform window scrolls
  // under it. The window is clamped to the real file range instead of wrapping,
  // so the end of the preview is not shown as a new beginning.
  const visibleMarks = $derived.by((): DisplayMark[] => {
    if (!preview || durationMS <= 0) return [];
    const half = WINDOW_MS / 2;
    const result: DisplayMark[] = [];
    for (const mark of marks) {
      const offset = mark.time - currentMS;
      if (Math.abs(offset) > half) continue;
      result.push({
        key: `${mark.time}`,
        left: 50 + (offset / WINDOW_MS) * 100,
        amplitude: mark.amplitude
      });
    }
    return result;
  });

  $effect(() => {
    if (!open) {
      loadSeq += 1;
      loading = false;
      refreshing = false;
      loaded = false;
      error = '';
      preview = null;
      playing = false;
      currentMS = 0;
      return;
    }
    const seq = ++loadSeq;
    error = '';
    if (loaded) {
      // Keep the current frame on screen while the next waveform loads, so the
      // dialog does not collapse and reflow when switching presets.
      refreshing = true;
      playing = false;
    } else {
      loading = true;
    }
    if (picker) {
      loadPreview(seq, api.dglabBuiltinWaveformPreview(selected));
      return;
    }
    const source = text.trim();
    if (source === '') {
      loading = false;
      refreshing = false;
      error = t('consumers.dglab.previewEmpty');
      return;
    }
    loadPreview(seq, api.dglabWaveformPreview(source));
  });

  function loadPreview(seq: number, request: Promise<DGLabWaveformPreview>): void {
    void (async () => {
      try {
        const result = await request;
        if (seq !== loadSeq) return;
        preview = result;
        loaded = true;
        playing = false;
        currentMS = 0;
      } catch (cause) {
        if (seq !== loadSeq) return;
        error = cause instanceof Error ? cause.message : String(cause);
      } finally {
        if (seq === loadSeq) {
          loading = false;
          refreshing = false;
        }
      }
    })();
  }

  // Playback is anchored to the wall clock: every frame recomputes the position
  // from performance.now() instead of accumulating frame deltas, so the preview
  // tracks real time at any refresh rate and cannot drift or stall.
  $effect(() => {
    if (!open || !playing || !preview || durationMS <= 0) return;
    const startedAt = anchorAt;
    const startedMS = anchorMS;
    let handle = 0;
    const step = (now: number) => {
      const next = startedMS + (now - startedAt);
      if (next >= durationMS) {
        currentMS = durationMS;
        playing = false;
        return;
      }
      currentMS = next;
      handle = requestAnimationFrame(step);
    };
    handle = requestAnimationFrame(step);
    return () => cancelAnimationFrame(handle);
  });

  function seconds(ms: number, digits = 1): string {
    return (ms / 1000).toFixed(digits);
  }

  function hertz(periodMS: number): string {
    return periodMS > 0 ? `${Math.round(1000 / periodMS)} Hz` : '—';
  }

  function waveformLabel(value: string): string {
    const key = value.charAt(0).toUpperCase() + value.slice(1);
    return t(`consumers.dglab.waveform${key}`);
  }

  function togglePlay(): void {
    if (!preview || durationMS <= 0) return;
    if (playing) {
      playing = false;
      return;
    }
    if (currentMS >= durationMS) currentMS = 0;
    anchorMS = currentMS;
    anchorAt = performance.now();
    playing = true;
  }

  function pauseForSeek(): void {
    playing = false;
  }
</script>

<Dialog bind:open>
  <DialogContent class="sm:max-w-3xl">
    <DialogHeader>
      <DialogTitle>{title || t('consumers.dglab.previewTitle')}</DialogTitle>
      <DialogDescription>{t('consumers.dglab.previewDescription')}</DialogDescription>
    </DialogHeader>

    {#if picker}
      <div
        class="flex flex-wrap gap-1.5"
        role="group"
        aria-label={t('consumers.dglab.previewWaveformSelect')}
      >
        {#each DGLAB_BUILTIN_WAVEFORMS as id (id)}
          <Button
            type="button"
            size="sm"
            variant={selected === id ? 'default' : 'outline'}
            class="h-7 rounded-full px-3 text-xs"
            aria-pressed={selected === id}
            onclick={() => (selected = id)}
          >
            {waveformLabel(id)}
          </Button>
        {/each}
      </div>
    {/if}

    {#if loading}
      <div class="flex items-center justify-center gap-2 py-16 text-sm text-muted-foreground">
        <LoaderCircle class="size-4 animate-spin" />
        {t('consumers.dglab.previewLoading')}
      </div>
    {:else if preview}
      {#if error}
        <div class="flex items-start gap-2 rounded-lg border border-destructive/30 bg-destructive/10 px-3 py-2 text-sm text-destructive">
          <TriangleAlert class="mt-0.5 size-4 shrink-0" />
          <p>{t('consumers.dglab.previewFailed', { message: error })}</p>
        </div>
      {/if}
      <div
        class="grid gap-6 transition-opacity"
        class:opacity-60={refreshing}
        aria-busy={refreshing}
      >
        <div
          class={cn(
            'grid grid-cols-2 gap-2',
            preview.rest_ms > 0 ? 'sm:grid-cols-5' : 'sm:grid-cols-4'
          )}
        >
          <div class="rounded-lg border bg-muted/20 p-2">
            <p class="text-[11px] text-muted-foreground">{t('consumers.dglab.previewSections')}</p>
            <p class="text-sm font-medium tabular-nums">{preview.sections}</p>
          </div>
          <div class="rounded-lg border bg-muted/20 p-2">
            <p class="text-[11px] text-muted-foreground">{t('consumers.dglab.previewSpeed')}</p>
            <p class="text-sm font-medium tabular-nums">{preview.speed}x</p>
          </div>
          <div class="rounded-lg border bg-muted/20 p-2">
            <p class="text-[11px] text-muted-foreground">{t('consumers.dglab.previewDuration')}</p>
            <p class="text-sm font-medium tabular-nums">{seconds(preview.rendered_ms)} s</p>
          </div>
          {#if preview.rest_ms > 0}
            <div class="rounded-lg border bg-muted/20 p-2">
              <p class="text-[11px] text-muted-foreground">{t('consumers.dglab.previewRestTime')}</p>
              <p class="text-sm font-medium tabular-nums">{seconds(preview.rest_ms)} s</p>
            </div>
          {/if}
          <div class="rounded-lg border bg-muted/20 p-2">
            <p class="text-[11px] text-muted-foreground">{t('consumers.dglab.previewFrames')}</p>
            <p class="text-sm font-medium tabular-nums">{preview.frames}</p>
          </div>
        </div>

        {#if preview.truncated}
          <p class="rounded-lg border border-warning/30 bg-warning/10 px-3 py-2 text-xs text-muted-foreground">
            {t('consumers.dglab.previewTruncated')}
          </p>
        {/if}

        <div class="relative h-44 overflow-hidden rounded-lg border bg-muted/20">
          <div class="pointer-events-none absolute inset-0 flex flex-col justify-between py-1">
            {#each [1, 2, 3, 4] as line (line)}
              <div class="h-px w-full bg-border/60"></div>
            {/each}
          </div>
          {#each visibleMarks as mark (mark.key)}
            <span
              class="absolute bottom-0 w-1.5 rounded-t bg-primary/80"
              style={`left: ${mark.left}%; height: ${mark.amplitude}%`}
            ></span>
          {/each}
          <span
            class="absolute inset-y-0 left-1/2 w-1 -translate-x-1/2 rounded-full bg-red-500 shadow-[0_0_0_1px_var(--background)] dark:bg-red-400"
            aria-hidden="true"
          ></span>
          <span
            class="absolute top-0 left-1/2 h-2 w-3 -translate-x-1/2 rounded-b-sm bg-red-500 dark:bg-red-400"
            aria-hidden="true"
          ></span>
        </div>

        <div class="space-y-2">
          <div class="flex flex-wrap items-center gap-x-2 gap-y-0.5 text-xs tabular-nums text-muted-foreground">
            <span>{seconds(currentMS, 2)} s</span>
            <span aria-hidden="true">·</span>
            <span>{t('consumers.dglab.previewAmplitude')} {sample?.amplitude ?? 0}%</span>
            <span aria-hidden="true">·</span>
            <span>{t('consumers.dglab.previewFrequency')} {sample?.section === 0 ? '—' : hertz(sample?.period_ms ?? 0)}</span>
            <span aria-hidden="true">·</span>
            <span>{t('consumers.dglab.previewSection')} {sample?.section === 0 ? t('consumers.dglab.previewRest') : (sample?.section ?? '—')}</span>
            <span aria-hidden="true">·</span>
            <span>{t('consumers.dglab.previewFrame')} {currentFrame} / {preview.frames}</span>
          </div>
          <div class="flex items-center gap-3">
            <Button size="sm" class="shrink-0" onclick={togglePlay}>
              {#if playing}
                <Pause class="size-3.5" />
                {t('consumers.dglab.previewPause')}
              {:else}
                <Play class="size-3.5" />
                {t('consumers.dglab.previewPlay')}
              {/if}
            </Button>
            <div class="min-w-0 flex-1">
              <!-- The playhead follows the wall clock; a fine step only keeps the
                   bar and the seek position smooth instead of jumping in chunks. -->
              <Slider
                type="single"
                min={0}
                max={durationMS}
                step={1}
                bind:value={currentMS}
                aria-label={t('consumers.dglab.previewSeek')}
                onpointerdown={pauseForSeek}
              />
            </div>
          </div>
        </div>
      </div>
    {:else if error}
      <div class="flex items-start gap-2 rounded-lg border border-destructive/30 bg-destructive/10 px-3 py-2 text-sm text-destructive">
        <TriangleAlert class="mt-0.5 size-4 shrink-0" />
        <p>{t('consumers.dglab.previewFailed', { message: error })}</p>
      </div>
    {/if}

    <DialogFooter>
      <Button variant="outline" size="sm" onclick={() => (open = false)}>{t('common.close')}</Button>
    </DialogFooter>
  </DialogContent>
</Dialog>
