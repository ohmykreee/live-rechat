import { describe, expect, test } from "vitest";
import { avatarImage, avatarSource } from "./avatar";

describe("overlay avatar sources", () => {
  test("keeps data and same-origin paths unchanged", () => {
    expect(avatarSource()).toBe("");
    expect(avatarSource("   ")).toBe("");
    expect(avatarSource("data:image/png;base64,abc")).toBe(
      "data:image/png;base64,abc",
    );
    expect(avatarSource("/avatar/1.png")).toBe("/avatar/1.png");
    expect(avatarSource("http://example.com/a.png")).toBe(
      "http://example.com/a.png",
    );
  });

  test("proxies external HTTPS avatars through the overlay origin", () => {
    expect(avatarSource("https://cdn.example.com/a.png")).toBe(
      "/overlay/avatar?url=https%3A%2F%2Fcdn.example.com%2Fa.png",
    );
    expect(avatarSource("//cdn.example.com/a.png")).toBe(
      "/overlay/avatar?url=https%3A%2F%2Fcdn.example.com%2Fa.png",
    );
  });

  test("builds a quoted background image declaration", () => {
    expect(avatarImage("")).toBe("");
    expect(avatarImage("https://cdn.example.com/a.png")).toBe(
      'background-image: url("/overlay/avatar?url=https%3A%2F%2Fcdn.example.com%2Fa.png")',
    );
  });
});
