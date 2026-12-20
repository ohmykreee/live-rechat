import { afterAll, beforeAll, describe, test } from "vitest";
import {
  demoEvent,
  fail,
  startTestApp,
  waitCount,
  type TestApp,
} from "./harness";

let app: TestApp;

beforeAll(async () => {
  app = await startTestApp();
});

afterAll(async () => {
  await app?.close();
});

describe("overlay", () => {
  test("renders messages, CSS overrides, highlights, and link-only flags", async () => {
    const { baseURL, page } = app;
    await page.goto(baseURL, { waitUntil: "networkidle" });
    await demoEvent(baseURL, 0);

    const overlay = await app.newPage();
    const overlayPaths = new Set<string>();
    const overlaySockets: string[] = [];
    overlay.on("request", (request) => {
      const url = new URL(request.url());
      if (url.origin === new URL(baseURL).origin)
        overlayPaths.add(url.pathname);
    });
    overlay.on("websocket", (socket) =>
      overlaySockets.push(new URL(socket.url()).pathname),
    );
    await overlay.goto(`${baseURL}/overlay`, { waitUntil: "networkidle" });
    await overlay
      .getByText("这个界面很适合放在副屏")
      .waitFor({ timeout: 5000 });
    const overlayClock = (
      (await overlay.locator(".lr-chat-time").first().textContent()) ?? ""
    ).trim();
    if (!/^([01]\d|2[0-3]):[0-5]\d$/.test(overlayClock)) {
      fail(`overlay message time is not 24-hour HH:mm: ${overlayClock}`);
    }
    const strayOverlayPaths = [...overlayPaths].filter(
      (requested) =>
        requested !== "/overlay" && !requested.startsWith("/overlay/"),
    );
    if (strayOverlayPaths.length > 0) {
      fail(
        `overlay requested resources outside /overlay: ${strayOverlayPaths.join(", ")}`,
      );
    }
    if (!overlaySockets.includes("/overlay/ws")) {
      fail(
        `overlay did not connect to /overlay/ws: ${overlaySockets.join(", ")}`,
      );
    }
    const backgrounds = await overlay.evaluate(() => ({
      html: getComputedStyle(document.documentElement).backgroundColor,
      body: getComputedStyle(document.body).backgroundColor,
    }));
    if (
      backgrounds.html !== "rgba(0, 0, 0, 0)" ||
      backgrounds.body !== "rgba(0, 0, 0, 0)"
    ) {
      fail(
        `overlay background is not transparent: ${JSON.stringify(backgrounds)}`,
      );
    }
    await app.screenshot(overlay, "overlay.png", { omitBackground: true });

    await app.putConfig((config) => {
      config.consumers.web.css_override = ".lr-chat-text { font-size: 30px; }";
    });
    await overlay
      .locator("#lr-css-override")
      .waitFor({ state: "attached", timeout: 5000 });
    const overriddenFont = await overlay.evaluate(() => {
      const element = document.querySelector(".lr-chat-text");
      return element ? getComputedStyle(element).fontSize : "";
    });
    if (overriddenFont !== "30px")
      fail(`CSS override had no effect: ${overriddenFont}`);

    const unsafeConfig = (await (await fetch(`${baseURL}/api/config`)).json())
      .config;
    unsafeConfig.consumers.web.css_override =
      "</style><script>alert(1)</script>";
    const unsafeResponse = await fetch(`${baseURL}/api/config`, {
      method: "PUT",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ config: unsafeConfig }),
    });
    if (unsafeResponse.status !== 400) {
      fail(`unsafe CSS override was not rejected: ${unsafeResponse.status}`);
    }

    await app.putConfig((config) => {
      config.consumers.web.css_override = "";
    });
    await overlay
      .locator("#lr-css-override")
      .waitFor({ state: "detached", timeout: 5000 });

    await app.putConfig((config) => {
      config.consumers.web.highlight = {
        enabled: true,
        history: 20,
        rules: [
          {
            id: "highlight-e2e",
            name: "E2E Gift",
            enabled: true,
            platforms: ["demo"],
            kind: "gift",
            mapping_id: "",
            mapping_name: "",
            content_regex: "",
            min_amount: 0,
            max_amount: 0,
          },
        ],
      };
    });
    await overlay.locator(".lr-highlight-panel").waitFor({ timeout: 5000 });
    await demoEvent(baseURL, 1);
    await overlay
      .locator(".lr-highlight-card")
      .first()
      .waitFor({ timeout: 5000 });
    for (let index = 0; index < 5; index += 1) await demoEvent(baseURL, 1);
    await waitCount(overlay.locator(".lr-highlight-card"), 6);
    await overlay.reload({ waitUntil: "networkidle" });
    await overlay.locator(".lr-highlight-panel").waitFor({ timeout: 5000 });
    await waitCount(overlay.locator(".lr-highlight-card"), 6);
    for (let index = 0; index < 20; index += 1) await demoEvent(baseURL, 1);
    await waitCount(overlay.locator(".lr-highlight-card"), 20);
    const stackOverflow = await overlay.evaluate(() => {
      const read = (selector: string) => {
        const element = document.querySelector<HTMLElement>(selector);
        return element
          ? {
              overflowY: getComputedStyle(element).overflowY,
              scrollHeight: element.scrollHeight,
              clientHeight: element.clientHeight,
            }
          : null;
      };
      return {
        left: read(".lr-message-stack"),
        right: read(".lr-highlight-stack"),
      };
    });
    for (const [side, stack] of Object.entries(stackOverflow)) {
      if (
        !stack ||
        stack.overflowY !== "auto" ||
        stack.scrollHeight <= stack.clientHeight
      ) {
        fail(
          `${side} message stream has no scrollable overflow: ${JSON.stringify(stack)}`,
        );
      }
    }
    await app.screenshot(overlay, "overlay-highlight.png", {
      omitBackground: true,
    });

    // Link query parameters are read once and never saved: hide_highlight
    // hides the panel even while the highlight area is enabled, hide_present
    // hides the presence bar and show_info adds the software info bar.
    await overlay.goto(
      `${baseURL}/overlay?hide_highlight=1&hide_present=1&show_info=1`,
      { waitUntil: "networkidle" },
    );
    await overlay.locator(".lr-info-bar").waitFor({ timeout: 5000 });
    if ((await overlay.locator(".lr-highlight-panel").count()) !== 0) {
      fail("hide_highlight should hide the highlight panel.");
    }
    if ((await overlay.locator(".lr-present-bar").count()) !== 0) {
      fail("hide_present should hide the present bar.");
    }
    if ((await overlay.locator(".lr-message-stack article").count()) === 0) {
      fail("hide_highlight should keep the left message stream.");
    }
    const infoText = (
      (await overlay.locator(".lr-info-bar").textContent()) ?? ""
    )
      .replace(/\s+/g, " ")
      .trim();
    if (
      !infoText.includes("powered by ReChat") ||
      !infoText.includes("github.com/ohmykreee/live-rechat")
    ) {
      fail(`software info bar is missing text: ${infoText}`);
    }
    if (
      (await overlay.locator(".lr-info-link").getAttribute("href")) !==
      "https://github.com/ohmykreee/live-rechat"
    ) {
      fail("software info bar should link to the project repository.");
    }
    await app.screenshot(overlay, "overlay-info.png", { omitBackground: true });
    await overlay.goto(`${baseURL}/overlay`, { waitUntil: "networkidle" });
    await overlay.locator(".lr-highlight-panel").waitFor({ timeout: 5000 });
    if ((await overlay.locator(".lr-info-bar").count()) !== 0) {
      fail("the software info bar should only show with show_info.");
    }

    await app.putConfig((config) => {
      config.consumers.web.highlight.enabled = false;
    });
    await overlay
      .locator(".lr-highlight-panel")
      .waitFor({ state: "detached", timeout: 5000 });
    if ((await overlay.locator(".lr-message-stack article").count()) === 0) {
      fail(
        "the left message stream should not disappear when the highlight panel is off.",
      );
    }

    await page.getByRole("tab", { name: "消息样式" }).click();
    await page.getByRole("button", { name: "清空", exact: true }).click();
    await page
      .getByText("已清空", { exact: false })
      .first()
      .waitFor({ timeout: 5000 });
    await waitCount(overlay.locator(".lr-message-stack article"), 0);
    await overlay.close();
  });
});
