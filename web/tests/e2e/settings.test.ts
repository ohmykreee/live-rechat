import { afterAll, beforeAll, describe, test } from "vitest";
import { startTestApp, type TestApp } from "./harness";

let app: TestApp;

beforeAll(async () => {
  app = await startTestApp();
  await app.page.goto(app.baseURL, { waitUntil: "networkidle" });
});

afterAll(async () => {
  await app?.close();
});

describe("settings", () => {
  test("shows runtime, connection, and diagnostics sections", async () => {
    const { page } = app;
    await page.getByRole("tab", { name: "设置" }).click();
    await page.getByRole("heading", { name: "设置", level: 1 }).waitFor();
    await page.getByText("礼物列表", { exact: true }).first().waitFor();
    await page.getByText("日志级别", { exact: true }).waitFor();
    await page.getByRole("tab", { name: "连接设置" }).click();
    await page.getByText("证书（公钥）", { exact: true }).waitFor();
    await page.getByText("可信反向代理", { exact: true }).first().waitFor();
    await page.getByRole("tab", { name: "系统诊断" }).click();
    await page.getByText("系统诊断").last().waitFor();
  });

  test("switches the interface language without saving", async () => {
    const { page } = app;
    // The language pills show each language in its own name and switch the
    // console immediately without saving.
    await page.getByRole("tab", { name: "运行设置" }).click();
    await page
      .getByRole("tablist", { name: "界面语言" })
      .getByRole("tab", { name: "English" })
      .click();
    await page.getByRole("heading", { name: "Settings", level: 1 }).waitFor();
    await page
      .getByRole("tablist", { name: "Interface language" })
      .getByRole("tab", { name: "简体中文" })
      .click();
    await page.getByRole("heading", { name: "设置", level: 1 }).waitFor();
    await app.screenshot(page, "config-settings.png", { fullPage: true });
  });
});
