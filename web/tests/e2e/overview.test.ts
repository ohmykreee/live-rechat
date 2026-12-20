import { afterAll, beforeAll, describe, test } from "vitest";
import { fail, startTestApp, type TestApp } from "./harness";

let app: TestApp;

beforeAll(async () => {
  app = await startTestApp();
});

afterAll(async () => {
  await app?.close();
});

describe("console overview and primary pages", () => {
  test("shows the overview, sponsors, and top-level tabs", async () => {
    const { page, baseURL } = app;
    await page.goto(baseURL, { waitUntil: "networkidle" });
    if ((await page.title()) !== "ReChat")
      fail(`page title should be ReChat, got ${await page.title()}`);
    await page.getByRole("heading", { name: "总览", level: 1 }).waitFor();

    const tabLabels = ["总览", "直播平台", "消息样式", "显示与互动", "设置"];
    const tabTexts = await page.getByRole("tab").allInnerTexts();
    for (const label of tabLabels) {
      if (!tabTexts.some((text) => text.includes(label)))
        fail(`missing top-level tab: ${label}`);
    }
    await page.getByText("系统总览", { exact: true }).waitFor();
    await page.getByText("赞助与推广", { exact: true }).waitFor();
    await page.getByText("E2E Sponsor", { exact: true }).waitFor();
    const sponsorLink = page.getByRole("link", { name: /E2E Sponsor/ });
    if (
      (await sponsorLink.getAttribute("href")) !== "https://example.com/sponsor"
    ) {
      fail("sponsor link has the wrong href.");
    }
    if ((await sponsorLink.getAttribute("target")) !== "_blank") {
      fail("sponsor link should open in a new tab.");
    }
    const diamondTier = page.locator("section").filter({ hasText: "钻石赞助" });
    const sponsorNames = await diamondTier
      .locator("a")
      .evaluateAll((links) =>
        links.map((link) => link.querySelector("p")?.textContent?.trim() ?? ""),
      );
    const expectedSponsorNames = [
      "あい",
      "E2E Sponsor",
      "Kre3 Sponsor",
      "Zed Studio",
      "张三工作室",
    ];
    if (sponsorNames.join("|") !== expectedSponsorNames.join("|")) {
      fail("sponsor entries should be sorted by name initial.");
    }
    const styleCounts = await page.getByText(/^\d+ 条$/).count();
    if (styleCounts !== 6)
      fail(`overview should show six message style counts, got ${styleCounts}`);
    if ((await page.getByText("铂金赞助", { exact: true }).count()) > 0) {
      fail("an empty sponsor tier should be hidden.");
    }
    const bodyText = await page.locator("body").innerText();
    for (const forbidden of [
      "输入层",
      "中间层",
      "消费层",
      "演示输入",
      "发送一条演示消息",
      "osc-mock",
    ]) {
      if (bodyText.includes(forbidden))
        fail(`config page should not show: ${forbidden}`);
    }
    await app.screenshot(page, "config-overview.png", { fullPage: true });
  });

  test("shows platform and message style pages", async () => {
    const { page } = app;
    await page.getByRole("tab", { name: "直播平台" }).click();
    await page.getByRole("heading", { name: "直播平台", level: 1 }).waitFor();
    await app.screenshot(page, "config-platforms.png");

    await page.getByRole("tab", { name: "消息样式" }).click();
    await page.getByRole("heading", { name: "消息样式", level: 1 }).waitFor();
    await page.locator('[data-slot="select-trigger"]').first().waitFor();
    const selectTexts = await page
      .locator('[data-slot="select-value"]')
      .allInnerTexts();
    if (!selectTexts.some((text) => text.includes("全部平台"))) {
      fail("the platform filter on the style page shows no readable name.");
    }
    await app.screenshot(page, "config-styles.png", { fullPage: true });
  });
});
