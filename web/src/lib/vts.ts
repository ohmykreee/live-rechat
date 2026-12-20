export const VTS_MAX_PARAMETERS = 100;
export const VTS_EXPLANATION_MAX = 255;
export const VTS_VALUE_LIMIT = 1_000_000;
export const VTS_HOTKEY_ID_MAX_BYTES = 256;

export type VTSSelectOption = { value: string; label: string };

export function runeLength(value: string): number {
  return [...value].length;
}

export function validVTSParameterName(value: string): boolean {
  return /^[A-Za-z0-9]{4,32}$/.test(value);
}

export function validVTSValue(value: number): boolean {
  return Number.isFinite(value) && Math.abs(value) <= VTS_VALUE_LIMIT;
}

export function validVTSHotkeyID(value: string): boolean {
  if (!value || /[\u0000-\u001f\u007f]/.test(value)) return false;
  return new TextEncoder().encode(value).length <= VTS_HOTKEY_ID_MAX_BYTES;
}
