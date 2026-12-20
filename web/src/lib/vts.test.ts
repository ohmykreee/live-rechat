import { describe, expect, test } from "vitest";
import {
  VTS_HOTKEY_ID_MAX_BYTES,
  VTS_VALUE_LIMIT,
  runeLength,
  validVTSHotkeyID,
  validVTSParameterName,
  validVTSValue,
} from "./vts";

describe("VTS validation", () => {
  test("counts runes instead of UTF-16 code units", () => {
    expect(runeLength("abc")).toBe(3);
    expect(runeLength("你好")).toBe(2);
    expect(runeLength("😀😀")).toBe(2);
  });

  test("accepts 4 to 32 ASCII letters or digits as parameter names", () => {
    expect(validVTSParameterName("Mood")).toBe(true);
    expect(validVTSParameterName("Mood123")).toBe(true);
    expect(validVTSParameterName("abc")).toBe(false);
    expect(validVTSParameterName("a".repeat(32))).toBe(true);
    expect(validVTSParameterName("a".repeat(33))).toBe(false);
    expect(validVTSParameterName("Mood_1")).toBe(false);
    expect(validVTSParameterName("気分1234")).toBe(false);
  });

  test("keeps values finite and within the supported range", () => {
    expect(validVTSValue(0)).toBe(true);
    expect(validVTSValue(VTS_VALUE_LIMIT)).toBe(true);
    expect(validVTSValue(-VTS_VALUE_LIMIT)).toBe(true);
    expect(validVTSValue(VTS_VALUE_LIMIT + 1)).toBe(false);
    expect(validVTSValue(-VTS_VALUE_LIMIT - 1)).toBe(false);
    expect(validVTSValue(Number.NaN)).toBe(false);
    expect(validVTSValue(Number.POSITIVE_INFINITY)).toBe(false);
  });

  test("validates hotkey ids by control characters and UTF-8 byte length", () => {
    expect(validVTSHotkeyID("wave")).toBe(true);
    expect(validVTSHotkeyID("")).toBe(false);
    expect(validVTSHotkeyID("bad\nkey")).toBe(false);
    expect(validVTSHotkeyID("bad\u007fkey")).toBe(false);
    expect(validVTSHotkeyID("a".repeat(VTS_HOTKEY_ID_MAX_BYTES))).toBe(true);
    expect(validVTSHotkeyID("a".repeat(VTS_HOTKEY_ID_MAX_BYTES + 1))).toBe(
      false,
    );
    expect(validVTSHotkeyID("é".repeat(VTS_HOTKEY_ID_MAX_BYTES / 2))).toBe(
      true,
    );
    expect(validVTSHotkeyID("é".repeat(VTS_HOTKEY_ID_MAX_BYTES / 2 + 1))).toBe(
      false,
    );
  });
});
