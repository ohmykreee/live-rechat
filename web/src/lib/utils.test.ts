import { describe, expect, test } from "vitest";
import {
  clockTime,
  colorStyle,
  formatTime,
  initials,
  moveItemToIndex,
  moveItemToPosition,
  shortTime,
  wholeNumberText,
} from "./utils";

describe("formatting helpers", () => {
  test("formats clock times as 24-hour HH:mm", () => {
    expect(clockTime(new Date(2026, 0, 2, 3, 4, 5))).toBe("03:04");
    expect(clockTime(new Date(2026, 0, 2, 15, 59, 0))).toBe("15:59");
    expect(clockTime(null)).toBe("");
    expect(clockTime("not a date")).toBe("");
  });

  test("returns a placeholder for missing or invalid times", () => {
    expect(formatTime(null)).toBe("—");
    expect(formatTime("not a date")).toBe("—");
    expect(shortTime(undefined)).toBe("—");
    expect(shortTime("not a date")).toBe("—");
  });

  test("keeps valid hex colors and falls back otherwise", () => {
    expect(colorStyle("#aBc123")).toBe("#aBc123");
    expect(colorStyle("#abc")).toBe("#E5E7EB");
    expect(colorStyle("red")).toBe("#E5E7EB");
    expect(colorStyle(null)).toBe("#E5E7EB");
  });

  test("builds initials from up to two runes", () => {
    expect(initials(" 张三丰 ")).toBe("张三");
    expect(initials("A")).toBe("A");
    expect(initials("   ")).toBe("?");
    expect(initials("😀😁😂")).toBe("😀😁");
  });

  test("keeps only the whole part of numeric text", () => {
    expect(wholeNumberText("12.9")).toBe("12");
    expect(wholeNumberText(" -3.7 ")).toBe("-3");
    expect(wholeNumberText("not numeric")).toBe("not numeric");
    expect(wholeNumberText("")).toBe("");
  });
});

describe("rule ordering helpers", () => {
  const items = [{ id: "a" }, { id: "b" }, { id: "c" }, { id: "d" }];

  test("moves an item to a final position and clamps the bounds", () => {
    expect(moveItemToPosition(items, "a", 2).map((item) => item.id)).toEqual([
      "b",
      "c",
      "a",
      "d",
    ]);
    expect(moveItemToPosition(items, "d", 0).map((item) => item.id)).toEqual([
      "d",
      "a",
      "b",
      "c",
    ]);
    expect(moveItemToPosition(items, "b", -5).map((item) => item.id)).toEqual([
      "b",
      "a",
      "c",
      "d",
    ]);
    expect(moveItemToPosition(items, "b", 99).map((item) => item.id)).toEqual([
      "a",
      "c",
      "d",
      "b",
    ]);
    expect(moveItemToPosition(items, "b", 1)).toBe(items);
    expect(moveItemToPosition(items, "missing", 0)).toBe(items);
  });

  test("moves an item to an insertion index", () => {
    expect(moveItemToIndex(items, "a", 2).map((item) => item.id)).toEqual([
      "b",
      "a",
      "c",
      "d",
    ]);
    expect(moveItemToIndex(items, "d", 0).map((item) => item.id)).toEqual([
      "d",
      "a",
      "b",
      "c",
    ]);
    expect(moveItemToIndex(items, "b", -1)).toBe(items);
    expect(moveItemToIndex(items, "missing", 0)).toBe(items);
    expect(moveItemToIndex(items, "a", 99).map((item) => item.id)).toEqual([
      "b",
      "c",
      "d",
      "a",
    ]);
  });
});
