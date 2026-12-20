import { afterAll, beforeAll, describe, test } from "vitest";
import { fail, startTestApp, type TestApp } from "./harness";

let app: TestApp;

beforeAll(async () => {
  app = await startTestApp();
  await app.page.goto(app.baseURL, { waitUntil: "networkidle" });
  await app.page.getByRole("tab", { name: "显示与互动" }).click();
  await app.page.getByRole("tab", { name: "网页弹幕" }).click();
  await app.page.getByText("醒目消息", { exact: true }).first().waitFor();
});

afterAll(async () => {
  await app?.close();
});

describe("web consumer settings", () => {
  test("builds overlay link flags in the console without saving them", async () => {
    const { page } = app;
    const hideHighlightPill = page.getByRole("button", {
      name: "隐藏醒目消息区",
    });
    const hidePresentPill = page.getByRole("button", { name: "隐藏在场名单" });
    const showInfoPill = page.getByRole("button", { name: "显示软件信息" });
    await hideHighlightPill.click();
    await page
      .getByText("hide_highlight=1", { exact: false })
      .waitFor({ timeout: 5000 });
    if ((await hideHighlightPill.getAttribute("aria-pressed")) !== "true") {
      fail("the hide highlighted pill should report its pressed state.");
    }
    await hidePresentPill.click();
    await page
      .getByText("hide_highlight=1&hide_present=1", { exact: false })
      .waitFor({ timeout: 5000 });
    await showInfoPill.click();
    await page
      .getByText("hide_highlight=1&hide_present=1&show_info=1", {
        exact: false,
      })
      .waitFor({ timeout: 5000 });
    await app.screenshot(page, "config-web-link.png", { fullPage: true });
    await app.screenshot(page, "config-web-css.png", { fullPage: true });
  });

  test("rejects unsafe custom CSS before saving", async () => {
    const { page } = app;
    const cssOverrideBox = page.getByLabel("自定义 CSS");
    await cssOverrideBox.waitFor();
    await cssOverrideBox.fill(
      ".lr-chat-text { color: red }</style><script>alert(1)</script>",
    );
    await page.getByRole("button", { name: "保存", exact: true }).click();
    await page
      .getByText("CSS 含不安全或不支持的内容", { exact: false })
      .waitFor({ timeout: 5000 });
    await cssOverrideBox.fill("");
  });
});
