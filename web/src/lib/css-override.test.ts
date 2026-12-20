import { describe, expect, test } from "vitest";
import { hasUnsafeCSSOverride } from "./css-override";

describe("hasUnsafeCSSOverride", () => {
  test("allows plain CSS rules", () => {
    expect(hasUnsafeCSSOverride("")).toBe(false);
    expect(
      hasUnsafeCSSOverride(".lr-chat-text { color: red; font-size: 30px; }"),
    ).toBe(false);
    expect(
      hasUnsafeCSSOverride(
        "@media (min-width: 600px) { .lr-chat { opacity: 0.5; } }",
      ),
    ).toBe(false);
    expect(
      hasUnsafeCSSOverride(
        '.avatar { background: url("https://example.com/a.png"); }',
      ),
    ).toBe(false);
  });

  test("rejects HTML, imports, scripts, and legacy behavior properties", () => {
    expect(hasUnsafeCSSOverride("</style><script>alert(1)</script>")).toBe(
      true,
    );
    expect(hasUnsafeCSSOverride("<div>")).toBe(true);
    expect(
      hasUnsafeCSSOverride('@import url("https://example.com/a.css");'),
    ).toBe(true);
    expect(hasUnsafeCSSOverride("width: expression(alert(1));")).toBe(true);
    expect(hasUnsafeCSSOverride("background: javascript:alert(1);")).toBe(true);
    expect(hasUnsafeCSSOverride("background: vbscript:msgbox(1);")).toBe(true);
    expect(hasUnsafeCSSOverride("-moz-binding: url(x);")).toBe(true);
    expect(hasUnsafeCSSOverride("behavior: url(x);")).toBe(true);
  });
});
