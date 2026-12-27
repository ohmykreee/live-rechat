import type { AppConfig } from "./types";

export type ConfigPatch = Record<string, unknown>;

const noChange = Symbol("noChange");

function isObject(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null && !Array.isArray(value);
}

function equalValue(before: unknown, after: unknown): boolean {
  if (before === after) return true;
  if (Array.isArray(before) && Array.isArray(after)) {
    return (
      before.length === after.length &&
      before.every((value, index) => equalValue(value, after[index]))
    );
  }
  if (isObject(before) && isObject(after)) {
    const beforeKeys = Object.keys(before);
    return (
      beforeKeys.length === Object.keys(after).length &&
      beforeKeys.every(
        (key) =>
          Object.prototype.hasOwnProperty.call(after, key) &&
          equalValue(before[key], after[key]),
      )
    );
  }
  return false;
}

function diffValue(before: unknown, after: unknown): unknown {
  if (equalValue(before, after)) return noChange;
  if (isObject(before) && isObject(after)) {
    const patch: Record<string, unknown> = {};
    const keys = new Set([...Object.keys(before), ...Object.keys(after)]);
    for (const key of keys) {
      if (!(key in after)) {
        patch[key] = null;
        continue;
      }
      if (!(key in before)) {
        patch[key] = after[key];
        continue;
      }
      const value = diffValue(before[key], after[key]);
      if (value !== noChange) patch[key] = value;
    }
    return Object.keys(patch).length === 0 ? noChange : patch;
  }
  return after;
}

function mergeObject(
  base: Record<string, unknown>,
  patch: Record<string, unknown>,
): Record<string, unknown> {
  const merged: Record<string, unknown> = { ...base };
  for (const [key, value] of Object.entries(patch)) {
    if (value === null) {
      delete merged[key];
      continue;
    }
    if (isObject(value)) {
      const child = isObject(merged[key]) ? merged[key] : {};
      merged[key] = mergeObject(child, value);
      continue;
    }
    merged[key] = value;
  }
  return merged;
}

// configPatch returns only the fields that differ. Objects merge recursively;
// arrays and scalar values are sent whole. Removed object members become null.
export function configPatch(
  previous: AppConfig,
  current: AppConfig,
): ConfigPatch {
  const patch = diffValue(previous, current);
  return isObject(patch) ? patch : {};
}

// applyConfigPatch applies a previously created patch to a server snapshot.
export function applyConfigPatch(
  base: AppConfig,
  patch: ConfigPatch,
): AppConfig {
  return mergeObject(
    base as unknown as Record<string, unknown>,
    patch,
  ) as unknown as AppConfig;
}
