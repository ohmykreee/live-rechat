import { afterAll, beforeAll, describe, test } from "vitest";
import type { Page } from "playwright";
import {
  fail,
  sponsorFixtures,
  sponsorSourceURLs,
  startTestApp,
  type TestApp,
} from "./harness";

let app: TestApp;

type SponsorLinks = { afdian: string; kofi: string; patreon: string };

async function mockSponsorLinks(
  page: Page,
  kre3: SponsorLinks,
  github: SponsorLinks,
): Promise<void> {
  for (const [url, fixture, links] of [
    [sponsorSourceURLs.kre3, sponsorFixtures.kre3, kre3],
    [sponsorSourceURLs.github, sponsorFixtures.github, github],
  ] as const) {
    await page.route(url, (route) =>
      route.fulfill({
        status: 200,
        contentType: "application/json",
        body: JSON.stringify({ ...fixture, links }),
      }),
    );
  }
}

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
    await page
      .getByText("支持开发者，一起走得更远。", { exact: true })
      .waitFor();
    const supportButtons = [
      {
        name: "爱发电",
        href: sponsorFixtures.kre3.links.afdian,
        color: "rgb(148, 108, 230)",
      },
      {
        name: "Ko-fi",
        href: sponsorFixtures.kre3.links.kofi,
        color: "rgb(255, 100, 51)",
      },
      {
        name: "Patreon",
        href: sponsorFixtures.kre3.links.patreon,
        color: "rgb(0, 0, 0)",
      },
    ];
    for (const expected of supportButtons) {
      const button = page.getByRole("link", { name: expected.name });
      if ((await button.getAttribute("href")) !== expected.href) {
        fail(`${expected.name} button should use the kre3.net link.`);
      }
      if ((await button.getAttribute("target")) !== "_blank") {
        fail(`${expected.name} button should open in a new tab.`);
      }
      if ((await button.locator("svg path").count()) !== 1) {
        fail(`${expected.name} button should show the platform icon.`);
      }
      const color = await button.evaluate(
        (element) => getComputedStyle(element).backgroundColor,
      );
      if (color !== expected.color) {
        fail(`${expected.name} button should use its platform theme color.`);
      }
    }
    const supportCard = page.locator('[data-slot="card"]').filter({
      hasText: "支持开发者，一起走得更远。",
    });
    const supportButtonNames = await supportCard
      .getByRole("link")
      .allInnerTexts();
    if (supportButtonNames.join("|") !== "爱发电|Ko-fi|Patreon") {
      fail("support buttons should follow Afdian, Ko-fi, Patreon order.");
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

  test("merges support links per platform and hides empty buttons", async () => {
    const page = await app.newPage();
    await mockSponsorLinks(
      page,
      {
        afdian: "https://afdian.com/a/kre3-only",
        kofi: "https://ko-fi.com/kre3-only",
        patreon: "",
      },
      {
        afdian: "https://afdian.com/a/github-only",
        kofi: "https://ko-fi.com/github-only",
        patreon: "https://www.patreon.com/github-only",
      },
    );
    await page.goto(app.baseURL, { waitUntil: "networkidle" });
    await page.getByText("E2E Sponsor", { exact: true }).waitFor();
    const afdian = page.getByRole("link", { name: "爱发电" });
    if (
      (await afdian.getAttribute("href")) !== "https://afdian.com/a/kre3-only"
    ) {
      fail("kre3.net should win when both sources set the afdian link.");
    }
    const kofi = page.getByRole("link", { name: "Ko-fi" });
    if ((await kofi.getAttribute("href")) !== "https://ko-fi.com/kre3-only") {
      fail("kre3.net should win when both sources set the Ko-fi link.");
    }
    const patreon = page.getByRole("link", { name: "Patreon" });
    if (
      (await patreon.getAttribute("href")) !==
      "https://www.patreon.com/github-only"
    ) {
      fail("the GitHub link should fill a platform kre3.net left empty.");
    }
    await page.close();
  });

  test("hides only the platform whose link is empty", async () => {
    const page = await app.newPage();
    await mockSponsorLinks(
      page,
      { afdian: "https://afdian.com/a/kre3-only", kofi: "", patreon: "" },
      { afdian: "", kofi: "", patreon: "" },
    );
    await page.goto(app.baseURL, { waitUntil: "networkidle" });
    await page.getByText("E2E Sponsor", { exact: true }).waitFor();
    await page.getByRole("link", { name: "爱发电" }).waitFor();
    if ((await page.getByRole("link", { name: "Ko-fi" }).count()) !== 0) {
      fail("a platform with an empty link should be hidden.");
    }
    if ((await page.getByRole("link", { name: "Patreon" }).count()) !== 0) {
      fail("a platform with an empty link should be hidden.");
    }
    await page.close();
  });

  test("hides the support card when all platform links are empty", async () => {
    const page = await app.newPage();
    await mockSponsorLinks(
      page,
      { afdian: "", kofi: "", patreon: "" },
      { afdian: "", kofi: "", patreon: "" },
    );
    await page.goto(app.baseURL, { waitUntil: "networkidle" });
    await page.getByText("E2E Sponsor", { exact: true }).waitFor();
    if (
      (await page
        .getByText("支持开发者，一起走得更远。", { exact: true })
        .count()) !== 0
    ) {
      fail("the support card should be hidden when all links are empty.");
    }
    await page.close();
  });

  test("bursts light confetti without changing the page layout", async () => {
    const page = await app.newPage();
    await page.goto(app.baseURL, { waitUntil: "networkidle" });
    await page
      .getByText("支持开发者，一起走得更远。", { exact: true })
      .waitFor();
    const heart = page.locator('[data-slot="support-heart"]');
    const pieces = heart.locator(".confetti-piece");
    if ((await pieces.count()) !== 0) {
      fail("confetti should stay hidden before hovering the heart.");
    }
    const layout = () =>
      page.evaluate(() => ({
        width: document.documentElement.scrollWidth,
        height: document.documentElement.scrollHeight,
      }));
    const layoutBefore = await layout();
    await heart.hover();
    await pieces.first().waitFor();
    if ((await pieces.count()) < 24) {
      fail("hovering the heart should burst confetti.");
    }
    if (
      (await heart
        .locator(".heart-icon")
        .evaluate((element) => getComputedStyle(element).animationName)) ===
      "none"
    ) {
      fail("hovering the heart should animate the heart icon.");
    }
    await page.mouse.move(0, 0);
    await page.waitForTimeout(120);
    if ((await pieces.count()) < 24) {
      fail("confetti should keep running after the pointer leaves the heart.");
    }
    const layoutDuring = await layout();
    if (
      layoutDuring.width !== layoutBefore.width ||
      layoutDuring.height !== layoutBefore.height
    ) {
      fail("confetti should not change the page layout.");
    }
    await page.waitForTimeout(160);
    await app.screenshot(page, "config-overview-heart-hover.png", {
      fullPage: true,
    });
    const meanY = () =>
      pieces.evaluateAll(
        (nodes) =>
          nodes.reduce(
            (total, node) => total + node.getBoundingClientRect().y,
            0,
          ) / nodes.length,
      );
    const earlyY = await meanY();
    await page.waitForTimeout(500);
    if ((await pieces.count()) < 24) {
      fail("confetti should finish its flight after hover ends.");
    }
    const middleY = await meanY();
    const layoutLater = await layout();
    if (
      layoutLater.width !== layoutBefore.width ||
      layoutLater.height !== layoutBefore.height
    ) {
      fail("falling confetti should not change the page layout.");
    }
    await page.waitForTimeout(400);
    const lateY = await meanY();
    if (!(lateY > middleY) || !(middleY > earlyY)) {
      fail("confetti should fall under gravity.");
    }
    await pieces.first().waitFor({ state: "detached", timeout: 3000 });
    await page.close();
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
