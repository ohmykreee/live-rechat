import { describe, expect, test } from "vitest";
import {
  applyLocalUndo,
  takeRuleForUndo,
  takeVTSParameterForUndo,
} from "./rule-undo";
import type { AppConfig, OSCRule, VTSParameter } from "./types";
import { VTS_MAX_PARAMETERS } from "./vts";

function rule(id: string): OSCRule {
  return {
    id,
    name: id,
    enabled: true,
    platforms: ["bilibili"],
    kind: "gift",
    content_regex: "",
    mapping_id: "",
    mapping_name: "",
    param: "LiveGift",
    value_type: "bool",
    value: "true",
    min_amount: 0,
    max_amount: 0,
    reset_after_ms: 1000,
    reset_value: "false",
  };
}

function parameter(name: string): VTSParameter {
  return { name, explanation: "", min: 0, max: 1, default_value: 0 };
}

function config(): AppConfig {
  return {
    consumers: {
      osc: { rules: [rule("a"), rule("b"), rule("c")] },
      vts: {
        parameters: [parameter("Alpha"), parameter("Beta"), parameter("Gamma")],
        rules: [],
      },
      web: { highlight: { rules: [] } },
      dglab: { rules: [] },
      webhook: { rules: [] },
    },
  } as unknown as AppConfig;
}

describe("rule undo helpers", () => {
  test("restores a removed rule to its original neighbour position", () => {
    const current = config();
    const action = takeRuleForUndo(current, "osc", "b");
    if (!action || action.kind !== "restore-rule")
      throw new Error("expected a restore action");
    expect(action.index).toBe(1);
    expect(action.previousId).toBe("a");
    expect(action.nextId).toBe("c");
    expect(current.consumers.osc.rules.map((item) => item.id)).toEqual([
      "a",
      "c",
    ]);

    current.consumers.osc.rules = [rule("c"), rule("a")];
    expect(applyLocalUndo(current, action)).toBe(true);
    expect(current.consumers.osc.rules.map((item) => item.id)).toEqual([
      "c",
      "a",
      "b",
    ]);
    expect(applyLocalUndo(current, action)).toBe(true);
    expect(current.consumers.osc.rules.map((item) => item.id)).toEqual([
      "c",
      "a",
      "b",
    ]);
  });

  test("removes rules by id", () => {
    const current = config();
    expect(
      applyLocalUndo(current, {
        kind: "remove-rules",
        scope: "osc",
        ids: ["a", "c"],
      }),
    ).toBe(true);
    expect(current.consumers.osc.rules.map((item) => item.id)).toEqual(["b"]);
  });

  test("restores custom parameters around their original neighbours", () => {
    const current = config();
    const action = takeVTSParameterForUndo(current, 1);
    if (!action || action.kind !== "restore-vts-parameter")
      throw new Error("expected a restore action");
    expect(current.consumers.vts.parameters.map((item) => item.name)).toEqual([
      "Alpha",
      "Gamma",
    ]);
    expect(applyLocalUndo(current, action)).toBe(true);
    expect(current.consumers.vts.parameters.map((item) => item.name)).toEqual([
      "Alpha",
      "Beta",
      "Gamma",
    ]);
    expect(applyLocalUndo(current, action)).toBe(true);
    expect(current.consumers.vts.parameters.map((item) => item.name)).toEqual([
      "Alpha",
      "Beta",
      "Gamma",
    ]);
  });

  test("refuses to restore a parameter past the per-plugin limit", () => {
    const current = config();
    const action = takeVTSParameterForUndo(current, 0);
    if (!action || action.kind !== "restore-vts-parameter")
      throw new Error("expected a restore action");
    current.consumers.vts.parameters = Array.from(
      { length: VTS_MAX_PARAMETERS },
      (_, index) => parameter(`Param${String(index).padStart(3, "0")}`),
    );
    expect(applyLocalUndo(current, action)).toBe(false);
    expect(current.consumers.vts.parameters).toHaveLength(VTS_MAX_PARAMETERS);
  });
});
