import { describe, expect, test } from "vitest";
import { sortByInitial } from "./name-sort";

describe("sortByInitial", () => {
  test("sorts Latin, kana, and Han names by their reading", () => {
    const names = [
      "张三工作室",
      "Zed Studio",
      "あい",
      "E2E Sponsor",
      "Kre3 Sponsor",
    ];
    const original = [...names];
    expect(sortByInitial(names, (name) => name)).toEqual([
      "あい",
      "E2E Sponsor",
      "Kre3 Sponsor",
      "Zed Studio",
      "张三工作室",
    ]);
    expect(names).toEqual(original);
  });

  test("places names without a reading after Z", () => {
    expect(sortByInitial(["123", "Alpha", "zoo"], (name) => name)).toEqual([
      "Alpha",
      "zoo",
      "123",
    ]);
  });

  test("sorts objects by the provided name accessor", () => {
    const items = [{ name: "Zed" }, { name: "Alpha" }, { name: "あい" }];
    expect(
      sortByInitial(items, (item) => item.name).map((item) => item.name),
    ).toEqual(["あい", "Alpha", "Zed"]);
  });
});
