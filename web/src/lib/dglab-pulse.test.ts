import { describe, expect, test } from "vitest";
import {
  dglabCustomSlotID,
  dglabCustomSlotIndex,
  dglabCustomWaveformAvailable,
  parseDGLabPulse,
} from "./dglab-pulse";

const FIXED_PULSE =
  "Dungeonlab+pulse:35,1,8=0,20,0,1,1/0-1,20-0,40-0,60-0,80-0,100-1,100-1,100-1";
const NO_HEADER_PULSE = "Dungeonlab+pulse:0,20,0,1,1/0-1,100-1";

describe("DG-LAB custom pulse parsing", () => {
  test("maps custom slots to ids and indexes", () => {
    expect(dglabCustomSlotID(0)).toBe("custom1");
    expect(dglabCustomSlotID(2)).toBe("custom3");
    expect(dglabCustomSlotIndex("custom1")).toBe(0);
    expect(dglabCustomSlotIndex("custom3")).toBe(2);
    expect(dglabCustomSlotIndex("custom4")).toBe(-1);
    expect(dglabCustomSlotIndex("custom0")).toBe(-1);
    expect(dglabCustomSlotIndex("steady")).toBe(-1);
  });

  test("reports whether a custom waveform slot is set", () => {
    const slots = [FIXED_PULSE, "   ", ""];
    expect(dglabCustomWaveformAvailable(slots, "custom1")).toBe(true);
    expect(dglabCustomWaveformAvailable(slots, "custom2")).toBe(false);
    expect(dglabCustomWaveformAvailable(slots, "custom3")).toBe(false);
    expect(dglabCustomWaveformAvailable(slots, "custom4")).toBe(false);
    expect(dglabCustomWaveformAvailable(slots, "steady")).toBe(false);
  });

  test("parses a valid pulse with metadata and rest", () => {
    expect(parseDGLabPulse(FIXED_PULSE)).toEqual({
      ok: true,
      summary: { sections: 1, duration_ms: 4300, rest_ms: 3500, speed: 1 },
    });
  });

  test("parses a legacy pulse without metadata", () => {
    expect(parseDGLabPulse(NO_HEADER_PULSE)).toEqual({
      ok: true,
      summary: { sections: 1, duration_ms: 200, rest_ms: 0, speed: 1 },
    });
  });

  test("rejects empty or malformed pulse content", () => {
    expect(parseDGLabPulse("   ")).toEqual({
      ok: false,
      error: { key: "consumers.dglab.pulseErrEmpty" },
    });
    expect(parseDGLabPulse("not-a-pulse")).toEqual({
      ok: false,
      error: { key: "consumers.dglab.pulseErrPrefix" },
    });
    expect(parseDGLabPulse("Dungeonlab+pulse:")).toEqual({
      ok: false,
      error: { key: "consumers.dglab.pulseErrNoSection" },
    });
    expect(parseDGLabPulse("Dungeonlab+pulse:bad")).toEqual({
      ok: false,
      error: { key: "consumers.dglab.pulseErrSection", params: { section: 1 } },
    });
    expect(
      parseDGLabPulse("Dungeonlab+pulse:1,2=0,20,0,1,1/0-1,100-1"),
    ).toEqual({
      ok: false,
      error: { key: "consumers.dglab.pulseErrMeta" },
    });
    expect(
      parseDGLabPulse("Dungeonlab+pulse:0,3,8=0,20,0,1,1/0-1,100-1"),
    ).toEqual({
      ok: false,
      error: { key: "consumers.dglab.pulseErrSpeed" },
    });
    expect(
      parseDGLabPulse("Dungeonlab+pulse:6001,1,8=0,20,0,1,1/0-1,100-1"),
    ).toEqual({
      ok: false,
      error: { key: "consumers.dglab.pulseErrRest", params: { limit: 600 } },
    });
    expect(parseDGLabPulse("Dungeonlab+pulse:0,1,8=0,20,0,1,1/0-1")).toEqual({
      ok: false,
      error: {
        key: "consumers.dglab.pulseErrPoints",
        params: { section: 1, min: 2, max: 10000 },
      },
    });
    expect(
      parseDGLabPulse("Dungeonlab+pulse:0,1,8=0,20,0,1,0/0-1,100-1"),
    ).toEqual({
      ok: false,
      error: { key: "consumers.dglab.pulseErrNoSection" },
    });
  });

  test("accepts speed multipliers and multiple sections", () => {
    const result = parseDGLabPulse(
      "Dungeonlab+pulse:0,4,8=0,20,0,1,1/0-1,100-1+section+0,20,0,1,1/0-1,100-1",
    );
    expect(result).toEqual({
      ok: true,
      summary: { sections: 2, duration_ms: 200, rest_ms: 0, speed: 4 },
    });
  });
});
