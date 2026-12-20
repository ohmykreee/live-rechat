import { describe, expect, test } from "vitest";
import {
  contentRegexApplies,
  defaultRuleKind,
  filterMappings,
  fitRuleName,
  ruleNameTooLong,
  selectableMappings,
  validOSCParamName,
  validOSCValue,
  validRuleKind,
  validWebhookURL,
  validateMatchFields,
  type MatchRuleFields,
} from "./match-rule";
import type { Mapping } from "./types";

function mapping(overrides: Partial<Mapping> = {}): Mapping {
  return {
    id: "mapping-1",
    platform: "bilibili",
    kind: "gift",
    source_key: "",
    name: "Gift",
    color: "#112233",
    text_template: "",
    builtin: false,
    auto_generated: false,
    created_at: "",
    updated_at: "",
    ...overrides,
  };
}

function fields(overrides: Partial<MatchRuleFields> = {}): MatchRuleFields {
  return {
    platforms: ["bilibili"],
    kind: "gift",
    mapping_id: "",
    content_regex: "",
    min_amount: 0,
    max_amount: 0,
    ...overrides,
  };
}

describe("match rule helpers", () => {
  test("recognizes rule kinds and falls back to gift", () => {
    expect(validRuleKind("gift")).toBe(true);
    expect(validRuleKind("enter")).toBe(true);
    expect(validRuleKind("unknown")).toBe(false);
    expect(validRuleKind(undefined)).toBe(false);
    expect(defaultRuleKind("message")).toBe("message");
    expect(defaultRuleKind("unknown")).toBe("gift");
    expect(defaultRuleKind(undefined)).toBe("gift");
  });

  test("limits rule names by characters after trimming", () => {
    expect(ruleNameTooLong("  short  ")).toBe(false);
    expect(ruleNameTooLong("规".repeat(100))).toBe(false);
    expect(ruleNameTooLong("规".repeat(101))).toBe(true);
    expect(fitRuleName("  礼物触发  ")).toBe("礼物触发");
    expect(fitRuleName("规".repeat(120))).toBe("规".repeat(100));
  });

  test("only applies content regex to chat messages and paid pins", () => {
    expect(contentRegexApplies("message")).toBe(true);
    expect(contentRegexApplies("paid_top")).toBe(true);
    expect(contentRegexApplies("gift")).toBe(false);
    expect(contentRegexApplies("enter")).toBe(false);
  });

  test("validates shared match fields", () => {
    expect(validateMatchFields(fields())).toBeNull();
    expect(validateMatchFields(fields({ platforms: [] }))).toBe("platform");
    expect(validateMatchFields(fields({ kind: "bogus" }))).toBe("kind");
    expect(validateMatchFields(fields({ kind: "message" }))).toBe(
      "regexRequired",
    );
    expect(
      validateMatchFields(fields({ kind: "message", content_regex: "   " })),
    ).toBe("regexRequired");
    expect(
      validateMatchFields(fields({ kind: "message", content_regex: "[" })),
    ).toBe("regexInvalid");
    expect(validateMatchFields(fields({ content_regex: "[" }))).toBe(
      "regexInvalid",
    );
    expect(validateMatchFields(fields({ min_amount: -1 }))).toBe(
      "amountNegative",
    );
    expect(validateMatchFields(fields({ max_amount: Number.NaN }))).toBe(
      "amountNegative",
    );
    expect(validateMatchFields(fields({ min_amount: 10, max_amount: 5 }))).toBe(
      "amountFlow",
    );
    expect(
      validateMatchFields(fields({ min_amount: 10, max_amount: 0 })),
    ).toBeNull();
    expect(
      validateMatchFields(fields({ kind: "paid_top", content_regex: "^hi" })),
    ).toBeNull();
  });

  test("filters selectable styles by platform and kind", () => {
    const list = [
      mapping({ id: "a", platform: "bilibili", kind: "gift", name: "Gift" }),
      mapping({ id: "b", platform: "kuaishou", kind: "gift", name: "Gift K" }),
      mapping({ id: "c", platform: "bilibili", kind: "message", name: "Chat" }),
    ];
    expect(
      selectableMappings(list, ["bilibili"], "gift").map((item) => item.id),
    ).toEqual(["a"]);
    expect(selectableMappings(list, [], "gift").map((item) => item.id)).toEqual(
      ["a", "b"],
    );
    expect(
      selectableMappings(list, ["bilibili"], "").map((item) => item.id),
    ).toEqual(["a", "c"]);
    expect(filterMappings(list, "  ")).toBe(list);
    expect(filterMappings(list, "chat").map((item) => item.id)).toEqual(["c"]);
  });

  test("validates OSC parameter names", () => {
    expect(validOSCParamName("LiveGift")).toBe(true);
    expect(validOSCParamName("live_gift.value")).toBe(true);
    expect(validOSCParamName("a b")).toBe(false);
    expect(validOSCParamName("bad-name")).toBe(false);
    expect(validOSCParamName("bad\nname")).toBe(false);
    expect(validOSCParamName("参数")).toBe(true);
    expect(validOSCParamName("a".repeat(64))).toBe(true);
    expect(validOSCParamName("a".repeat(65))).toBe(false);
  });

  test("validates OSC values by type", () => {
    expect(validOSCValue("bool", "true")).toBe(true);
    expect(validOSCValue("bool", "false")).toBe(true);
    expect(validOSCValue("bool", "1")).toBe(false);
    expect(validOSCValue("int", "42")).toBe(true);
    expect(validOSCValue("int", "-2147483648")).toBe(true);
    expect(validOSCValue("int", "2147483647")).toBe(true);
    expect(validOSCValue("int", "2147483648")).toBe(false);
    expect(validOSCValue("int", "1.5")).toBe(false);
    expect(validOSCValue("float", "1.5")).toBe(true);
    expect(validOSCValue("float", "not-a-number")).toBe(false);
  });

  test("validates Webhook URLs", () => {
    expect(validWebhookURL("https://example.com/hook")).toBe(true);
    expect(validWebhookURL("http://127.0.0.1:9000")).toBe(true);
    expect(validWebhookURL("  https://example.com/hook  ")).toBe(true);
    expect(validWebhookURL("ws://example.com")).toBe(false);
    expect(validWebhookURL("not a url")).toBe(false);
  });
});
