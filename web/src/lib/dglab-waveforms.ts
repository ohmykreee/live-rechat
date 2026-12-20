// Built-in Coyote waveforms in display order. The backend generates the
// frames; this list only drives the rule editor and the preview picker.
export const DGLAB_BUILTIN_WAVEFORMS = [
  "steady",
  "breathe",
  "tide",
  "pulse",
  "tap",
  "heartbeat",
  "bubble",
  "rhythm",
  "wave",
  "climb",
] as const;

export type DGLabBuiltinWaveform = (typeof DGLAB_BUILTIN_WAVEFORMS)[number];
