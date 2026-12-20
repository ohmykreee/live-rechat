import { afterAll, beforeAll, describe, test } from "vitest";
import { fail, startTestApp, type TestApp } from "./harness";

let app: TestApp;

beforeAll(async () => {
  app = await startTestApp();
  await app.page.goto(app.baseURL, { waitUntil: "networkidle" });
});

afterAll(async () => {
  await app?.close();
});

describe("rule dialogs", () => {
  test("validates VRChat interaction rules and keeps toasts above dialogs", async () => {
    const { page } = app;
    await page.getByRole("tab", { name: "显示与互动" }).click();
    await page.getByRole("tab", { name: "VRChat 互动" }).click();
    await page
      .getByRole("tabpanel", { name: /VRChat 互动/ })
      .getByText("触发规则", { exact: true })
      .waitFor();
    await page.getByRole("button", { name: "添加规则" }).click();
    const ruleDialog = page.getByRole("dialog");
    await ruleDialog.waitFor();
    await ruleDialog
      .getByRole("group", { name: "消息类型" })
      .getByRole("button", { name: "弹幕", exact: true })
      .click();
    await ruleDialog.getByLabel("内容正则").waitFor();
    for (const platform of ["哔哩哔哩", "快手", "AcFun", "YouTube", "Twitch"]) {
      await ruleDialog
        .getByRole("group", { name: "平台" })
        .getByRole("button", { name: platform, exact: true })
        .click();
    }
    await ruleDialog.getByText("至少选择一个平台。").waitFor();
    if (
      !(await ruleDialog
        .getByRole("button", { name: "保存", exact: true })
        .isDisabled())
    ) {
      fail("saving an OSC rule without a platform should be disabled.");
    }
    await ruleDialog.locator('[data-slot="select-trigger"]').first().click();
    const styleSearch = page.getByLabel("搜索样式");
    await styleSearch.waitFor({ timeout: 5000 });
    await styleSearch.fill("没有这个样式");
    await page.getByText("没有匹配的样式").waitFor({ timeout: 5000 });
    await ruleDialog.locator('[data-slot="select-trigger"]').first().click();

    await ruleDialog
      .getByRole("group", { name: "平台" })
      .getByRole("button", { name: "哔哩哔哩", exact: true })
      .click();
    await ruleDialog
      .getByRole("group", { name: "消息类型" })
      .getByRole("button", { name: "礼物打赏", exact: true })
      .click();
    await ruleDialog.getByLabel("参数名称").fill("a b");
    if (
      !(await ruleDialog
        .getByRole("button", { name: "保存", exact: true })
        .isDisabled())
    ) {
      fail(
        "saving an OSC rule with an invalid parameter name should be disabled.",
      );
    }
    await ruleDialog.getByLabel("参数名称").fill("GiftTrigger");
    const ruleNameInput = ruleDialog.getByLabel("规则名称");
    await ruleNameInput.fill("规".repeat(101));
    await ruleDialog
      .getByText("名称最多 100 个字符", { exact: true })
      .waitFor();
    if (
      (await ruleNameInput.getAttribute("aria-invalid")) !== "true" ||
      !(await ruleDialog
        .getByRole("button", { name: "保存", exact: true })
        .isDisabled())
    ) {
      fail(
        "an overlong rule name should be marked invalid and prevent saving.",
      );
    }
    await ruleNameInput.fill("规".repeat(100));
    if (
      await ruleDialog
        .getByRole("button", { name: "保存", exact: true })
        .isDisabled()
    ) {
      fail("a 100-character rule name should be accepted.");
    }
    await ruleNameInput.fill("礼物触发");
    await ruleDialog.getByRole("button", { name: "保存", exact: true }).click();
    await ruleDialog.waitFor({ state: "hidden" });

    // Copying a rule raises a toast while its dialog is open, so the toast must
    // paint above the dialog overlay instead of being dimmed or blurred behind it.
    await page
      .getByRole("button", { name: /^复制规则/ })
      .first()
      .click();
    await ruleDialog.waitFor();
    await page.getByText("规则已复制，保存后生效").waitFor();
    const validationToast = page
      .locator('[data-slot="toast"]')
      .filter({ hasText: "规则已复制，保存后生效" })
      .first();
    await validationToast.waitFor();
    const toastLayering = await page.evaluate(() => {
      const toast = document.querySelector<HTMLElement>('[data-slot="toast"]');
      const overlay = document.querySelector<HTMLElement>(
        '[data-slot="dialog-overlay"]',
      );
      if (!toast || !overlay) return { toastZ: 0, overlayZ: 0, onTop: false };
      const rect = toast.getBoundingClientRect();
      const hit = document.elementFromPoint(
        rect.x + rect.width / 2,
        rect.y + rect.height / 2,
      );
      return {
        toastZ: Number(
          toast.parentElement
            ? getComputedStyle(toast.parentElement).zIndex
            : 0,
        ),
        overlayZ: Number(getComputedStyle(overlay).zIndex),
        onTop: Boolean(hit && toast.contains(hit)),
      };
    });
    if (
      !(toastLayering.toastZ > toastLayering.overlayZ) ||
      !toastLayering.onTop
    ) {
      fail(
        "a toast raised inside a dialog should stay above the dialog overlay.",
      );
    }

    await page.keyboard.press("Escape");
    await ruleDialog.waitFor({ state: "hidden" });
    const outputText = await page.locator("body").innerText();
    if (outputText.includes("模拟接收器") || outputText.includes("osc-mock")) {
      fail(
        "the VRChat interaction page should not show the mock receiver hint.",
      );
    }
    await app.screenshot(page, "config-output.png", { fullPage: true });
  });

  test("validates Webhook rules", async () => {
    const { page } = app;
    await page.getByRole("tab", { name: "Webhook 推送" }).click();
    await page
      .getByRole("tabpanel", { name: /Webhook 推送/ })
      .getByText("触发规则", { exact: true })
      .waitFor();
    await page.getByRole("button", { name: "添加规则" }).click();
    const webhookDialog = page.getByRole("dialog");
    await webhookDialog.waitFor();
    await webhookDialog.getByLabel("推送地址").waitFor();
    if (
      !(await webhookDialog
        .getByRole("button", { name: "保存", exact: true })
        .isDisabled())
    ) {
      fail("saving a Webhook rule without a push URL should be disabled.");
    }
    await webhookDialog
      .getByLabel("推送地址")
      .fill("https://example.com/live-rechat");
    if (
      await webhookDialog
        .getByRole("button", { name: "保存", exact: true })
        .isDisabled()
    ) {
      fail(
        "saving a Webhook rule should be enabled after filling in the push URL.",
      );
    }
    await webhookDialog.getByRole("button", { name: "取消" }).click();
    await webhookDialog.waitFor({ state: "hidden" });
    await app.screenshot(page, "config-webhook.png", { fullPage: true });
  });
});
