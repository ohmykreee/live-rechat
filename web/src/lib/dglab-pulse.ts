// Validation for the .pulse files exported by the DG-LAB app. The backend
// parses the file again and renders the frames; this module only mirrors the
// accepted subset so uploads fail before the configuration is saved.

export const DGLAB_PULSE_PREFIX = 'Dungeonlab+pulse:';
export const DGLAB_CUSTOM_SLOT_COUNT = 3;
export const DGLAB_PULSE_MAX_BYTES = 64 * 1024;
export const DGLAB_PULSE_MAX_SECTIONS = 10;
export const DGLAB_PULSE_MAX_POINTS = 500;
export const DGLAB_PULSE_MAX_MS = 10000;

const FRAME_MS = 100;

export type DGLabPulseError = {
  key: string;
  params?: Record<string, string | number>;
};

export type DGLabPulseSummary = {
  sections: number;
  duration_ms: number;
  speed: number;
};

export type DGLabPulseResult = { ok: true; summary: DGLabPulseSummary } | { ok: false; error: DGLabPulseError };

export function dglabCustomSlotID(index: number): string {
  return `custom${index + 1}`;
}

export function dglabCustomSlotIndex(id: string): number {
  const match = /^custom([1-9])$/.exec(id);
  if (!match) return -1;
  const index = Number(match[1]) - 1;
  return index < DGLAB_CUSTOM_SLOT_COUNT ? index : -1;
}

export function dglabCustomWaveformAvailable(slots: string[], id: string): boolean {
  const index = dglabCustomSlotIndex(id);
  return index >= 0 && (slots[index] ?? '').trim() !== '';
}

function intValue(raw: string): number | null {
  const text = raw.trim();
  if (!/^[+-]?\d+$/.test(text)) return null;
  const value = Number(text);
  return Number.isSafeInteger(value) ? value : null;
}

function fail(key: string, params?: Record<string, string | number>): DGLabPulseResult {
  return { ok: false, error: { key, params } };
}

export function parseDGLabPulse(text: string): DGLabPulseResult {
  const trimmed = text.trim();
  if (trimmed === '') {
    return fail('consumers.dglab.pulseErrEmpty');
  }
  if (new TextEncoder().encode(trimmed).length > DGLAB_PULSE_MAX_BYTES) {
    return fail('consumers.dglab.pulseErrSize', { limit: DGLAB_PULSE_MAX_BYTES / 1024 });
  }
  if (!trimmed.startsWith(DGLAB_PULSE_PREFIX)) {
    return fail('consumers.dglab.pulseErrPrefix');
  }

  const body = trimmed.slice(DGLAB_PULSE_PREFIX.length).trim();
  const parts = body.split('+section+');
  if (parts.length > DGLAB_PULSE_MAX_SECTIONS) {
    return fail('consumers.dglab.pulseErrSections', { limit: DGLAB_PULSE_MAX_SECTIONS });
  }
  if (parts.length === 0 || parts[0].trim() === '') {
    return fail('consumers.dglab.pulseErrNoSection');
  }

  const first = parts[0];
  const equal = first.indexOf('=');
  if (equal < 0) {
    return fail('consumers.dglab.pulseErrMeta');
  }
  const metaRaw = first
    .slice(0, equal)
    .split(',')
    .map((value) => value.trim());
  if (metaRaw.length !== 3) {
    return fail('consumers.dglab.pulseErrMeta');
  }
  const meta = metaRaw.map(intValue);
  if (meta.some((value) => value === null)) {
    return fail('consumers.dglab.pulseErrMeta');
  }
  const [rest, speed] = meta as number[];
  if (rest < 0) {
    return fail('consumers.dglab.pulseErrMeta');
  }
  if (speed !== 1 && speed !== 2 && speed !== 4) {
    return fail('consumers.dglab.pulseErrSpeed');
  }

  const sectionTexts = [first.slice(equal + 1), ...parts.slice(1)];
  let sections = 0;
  let totalMS = 0;
  for (let index = 0; index < sectionTexts.length; index += 1) {
    const sectionText = sectionTexts[index].trim();
    const sectionLabel = index + 1;
    const slash = sectionText.indexOf('/');
    if (slash < 0) {
      return fail('consumers.dglab.pulseErrSection', { section: sectionLabel });
    }
    const headerRaw = sectionText
      .slice(0, slash)
      .split(',')
      .map((value) => value.trim());
    if (headerRaw.length !== 5) {
      return fail('consumers.dglab.pulseErrSection', { section: sectionLabel });
    }
    const header = headerRaw.map(intValue);
    if (header.some((value) => value === null)) {
      return fail('consumers.dglab.pulseErrSection', { section: sectionLabel });
    }
    const [startPeriod, endPeriod, durationIndex, mode, enabled] = header as number[];
    if (startPeriod < 0 || startPeriod > 83 || endPeriod < 0 || endPeriod > 83 || durationIndex < 0 || durationIndex > 100) {
      return fail('consumers.dglab.pulseErrSection', { section: sectionLabel });
    }
    if (mode < 1 || mode > 4) {
      return fail('consumers.dglab.pulseErrSection', { section: sectionLabel });
    }
    if (mode === 3 || mode === 4) {
      return fail('consumers.dglab.pulseErrMode', { section: sectionLabel, mode });
    }
    if (enabled !== 0 && enabled !== 1) {
      return fail('consumers.dglab.pulseErrSection', { section: sectionLabel });
    }

    const points = sectionText.slice(slash + 1).split(',');
    if (points.length < 2 || points.length > DGLAB_PULSE_MAX_POINTS) {
      return fail('consumers.dglab.pulseErrPoints', {
        section: sectionLabel,
        min: 2,
        max: DGLAB_PULSE_MAX_POINTS
      });
    }
    for (const point of points) {
      const item = point.trim();
      const dash = item.lastIndexOf('-');
      if (dash <= 0 || dash === item.length - 1) {
        return fail('consumers.dglab.pulseErrSection', { section: sectionLabel });
      }
      const strengthText = item.slice(0, dash).trim();
      if (strengthText === '') {
        return fail('consumers.dglab.pulseErrSection', { section: sectionLabel });
      }
      const strength = Number(strengthText);
      const kind = intValue(item.slice(dash + 1));
      if (!Number.isFinite(strength) || strength < 0 || strength > 100 || (kind !== 0 && kind !== 1)) {
        return fail('consumers.dglab.pulseErrSection', { section: sectionLabel });
      }
    }
    if (enabled === 0) {
      continue;
    }

    const durationMS = Math.min((durationIndex + 1) * FRAME_MS, DGLAB_PULSE_MAX_MS);
    const pointMS = FRAME_MS / speed;
    let effectiveMS = points.length * pointMS;
    if (effectiveMS < durationMS) {
      effectiveMS *= Math.ceil(durationMS / effectiveMS);
    }
    if (effectiveMS > DGLAB_PULSE_MAX_MS) {
      return fail('consumers.dglab.pulseErrDuration', {
        seconds: (effectiveMS / 1000).toFixed(1),
        limit: DGLAB_PULSE_MAX_MS / 1000
      });
    }
    totalMS += effectiveMS;
    if (totalMS > DGLAB_PULSE_MAX_MS) {
      return fail('consumers.dglab.pulseErrDuration', {
        seconds: (totalMS / 1000).toFixed(1),
        limit: DGLAB_PULSE_MAX_MS / 1000
      });
    }
    sections += 1;
  }

  if (sections === 0) {
    return fail('consumers.dglab.pulseErrNoSection');
  }
  return { ok: true, summary: { sections, duration_ms: totalMS, speed } };
}
