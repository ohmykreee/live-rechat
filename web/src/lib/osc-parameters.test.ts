import { describe, expect, test } from "vitest";
import {
  decodeOSCParameterEscapes,
  escapeOSCParameterName,
  OSC_PARAMETER_SEARCH_LIMIT,
  searchOSCParameters,
} from "./osc-parameters";

describe("OSC parameter escaping", () => {
  test("decodes literal unicode escapes including surrogate pairs", () => {
    expect(
      decodeOSCParameterEscapes(String.raw`\u6d4b\u8bd5\u5f00\u5173`),
    ).toBe("测试开关");
    expect(decodeOSCParameterEscapes(String.raw`Gift\ud83d\ude00`)).toBe(
      "Gift😀",
    );
    expect(decodeOSCParameterEscapes(String.raw`\u6D4B-\u0041`)).toBe("测-A");
    expect(decodeOSCParameterEscapes("GiftTrigger")).toBe("GiftTrigger");
    expect(decodeOSCParameterEscapes(String.raw`bad \u12`)).toBe(
      String.raw`bad \u12`,
    );
  });

  test("escapes non-ASCII parameter names the way VRChat addresses use", () => {
    expect(escapeOSCParameterName("GiftTrigger")).toBe("GiftTrigger");
    expect(escapeOSCParameterName("测试开关")).toBe(
      String.raw`\u6d4b\u8bd5\u5f00\u5173`,
    );
    expect(escapeOSCParameterName("Gift😀")).toBe(String.raw`Gift\ud83d\ude00`);
  });
});

describe("OSC parameter search", () => {
  const parameters = [
    "GiftTrigger",
    "gift_small",
    "Face",
    "GestureLeft",
    "测试开关",
    "帽子高度",
  ];

  test("returns nothing for an empty query", () => {
    expect(searchOSCParameters(parameters, "")).toEqual({
      items: [],
      total: 0,
    });
    expect(searchOSCParameters(parameters, "   ")).toEqual({
      items: [],
      total: 0,
    });
  });

  test("matches ASCII names case-insensitively with fuzziness", () => {
    const prefix = searchOSCParameters(parameters, "gift");
    expect(prefix.items.slice(0, 2)).toEqual(["gift_small", "GiftTrigger"]);
    expect(searchOSCParameters(parameters, "GIFT").items[0]).toBe("gift_small");

    const fuzzy = searchOSCParameters(["GiftTrigger", "Face"], "gt");
    expect(fuzzy.items).toEqual(["GiftTrigger"]);

    const exact = searchOSCParameters(["Gift", "GiftTrigger"], "Gift");
    expect(exact.items[0]).toBe("Gift");
  });

  test("matches UTF-8 names and literal unicode escapes", () => {
    expect(searchOSCParameters(parameters, "测试").items).toEqual(["测试开关"]);
    expect(searchOSCParameters(parameters, "开关").items).toEqual(["测试开关"]);
    expect(searchOSCParameters(parameters, "帽高").items).toEqual(["帽子高度"]);

    const escapedList = [String.raw`\u6d4b\u8bd5\u5f00\u5173`, "Face"];
    expect(searchOSCParameters(escapedList, "测试").items).toEqual([
      "测试开关",
    ]);
    expect(
      searchOSCParameters(["测试开关"], String.raw`\u6d4b\u8bd5`).items,
    ).toEqual(["测试开关"]);
    expect(searchOSCParameters(parameters, "gift测").items).toEqual([]);
  });

  test("caps rendered results at the limit while reporting the total", () => {
    const many = Array.from(
      { length: OSC_PARAMETER_SEARCH_LIMIT + 25 },
      (_, index) => `Param${String(index).padStart(3, "0")}`,
    );
    const result = searchOSCParameters(many, "Param");
    expect(result.items).toHaveLength(OSC_PARAMETER_SEARCH_LIMIT);
    expect(result.total).toBe(many.length);
    expect(result.items[0]).toBe("Param000");
    expect(searchOSCParameters(many, "Param", 3).items).toEqual([
      "Param000",
      "Param001",
      "Param002",
    ]);
  });

  test("allows a custom name when nothing matches", () => {
    const result = searchOSCParameters(parameters, "MyCustomParam");
    expect(result).toEqual({ items: [], total: 0 });
  });
});
