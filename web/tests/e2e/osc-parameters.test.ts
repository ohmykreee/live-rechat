import { afterAll, beforeAll, describe, test } from "vitest";
import type { Page } from "playwright";
import { fail, startTestApp, waitUntil, type TestApp } from "./harness";

let app: TestApp;

const PARAMETERS = [
  "GiftTrigger",
  "gift_small",
  "GiftEffect",
  "GestureLeft",
  "Face",
  "测试开关",
  "帽子高度",
  String.raw`\u6d4b\u8bd5\u5f00\u5173`,
  ...Array.from(
    { length: 70 },
    (_, index) => `BulkParam${String(index).padStart(2, "0")}`,
  ),
];

const PARAMETER_TYPES: Record<string, string> = {
  GiftTrigger: "bool",
  gift_small: "bool",
  GiftEffect: "bool",
  GestureLeft: "int",
  Face: "float",
  测试开关: "bool",
  帽子高度: "float",
  [String.raw`\u6d4b\u8bd5\u5f00\u5173`]: "bool",
  ...Object.fromEntries(
    Array.from({ length: 70 }, (_, index) => [
      `BulkParam${String(index).padStart(2, "0")}`,
      "bool",
    ]),
  ),
};

beforeAll(async () => {
  app = await startTestApp();
});

afterAll(async () => {
  await app?.close();
});

async function openOSCRuleDialog(page: Page): Promise<{
  dialog: ReturnType<Page["getByRole"]>;
  requests: () => number;
}> {
  let requests = 0;
  await page.route("**/api/consumers/osc/parameters", (route) => {
    requests += 1;
    return route.fulfill({
      status: 200,
      contentType: "application/json",
      body: JSON.stringify({
        ok: true,
        parameters: PARAMETERS,
        parameter_types: PARAMETER_TYPES,
      }),
    });
  });
  await page.goto(`${app.baseURL}/?tab=output`, { waitUntil: "networkidle" });
  await page.getByRole("tab", { name: "显示与互动" }).click();
  await page.getByRole("tab", { name: "VRChat 互动" }).click();
  await page.getByRole("button", { name: "添加规则", exact: true }).click();
  const dialog = page.getByRole("dialog");
  await dialog.waitFor();
  return { dialog, requests: () => requests };
}

describe("VRChat parameter search", () => {
  test("shows backend parameters, searches UTF-8 and ASCII, and saves custom input", async () => {
    const page = await app.newPage();
    const { dialog, requests } = await openOSCRuleDialog(page);
    await waitUntil(
      () => requests() > 0,
      "opening the VRChat rule editor did not request the parameter list.",
    );

    const input = dialog.getByLabel("参数名称");
    await input.fill("");
    await dialog.getByText("键入开始搜索", { exact: true }).waitFor();

    await input.fill("gift");
    await dialog.getByRole("option", { name: "gift_small" }).waitFor();
    await app.screenshotLocator(dialog, "osc-parameter-search-results.png");
    await dialog.getByRole("option", { name: "GiftTrigger" }).click();
    if ((await input.inputValue()) !== "GiftTrigger") {
      fail("selecting a parameter should replace the current input.");
    }

    await input.fill("测试");
    await dialog.getByRole("option", { name: "测试开关" }).waitFor();
    await app.screenshotLocator(dialog, "osc-parameter-search-utf8.png");
    await dialog.getByRole("option", { name: "测试开关" }).click();
    if ((await input.inputValue()) !== "测试开关") {
      fail("UTF-8 parameter search should match and select the raw name.");
    }

    await input.fill("GestureLeft");
    await dialog.getByRole("option", { name: "GestureLeft" }).click();
    if (
      !(await dialog.locator("#rule-type").innerText()).includes("整数（int）")
    ) {
      fail("selecting an int parameter should update the rule value type.");
    }
    if ((await dialog.locator("#rule-value").inputValue()) !== "1") {
      fail(
        "switching to int should reset the trigger value to an int default.",
      );
    }

    await input.fill("Face");
    await dialog.getByRole("option", { name: "Face" }).click();
    if (
      !(await dialog.locator("#rule-type").innerText()).includes(
        "小数（float）",
      )
    ) {
      fail("selecting a float parameter should update the rule value type.");
    }
    if ((await dialog.locator("#rule-value").inputValue()) !== "1.0") {
      fail(
        "switching to float should reset the trigger value to a float default.",
      );
    }

    await input.fill("测试");
    await dialog.getByRole("option", { name: "测试开关" }).click();
    if (
      !(await dialog.locator("#rule-type").innerText()).includes("开关（bool）")
    ) {
      fail("selecting a bool parameter should update the rule value type.");
    }

    await input.fill("CustomParam");
    await dialog
      .getByText("没有匹配的参数，仍可保存当前输入。", { exact: true })
      .waitFor();
    if (
      await dialog
        .getByRole("button", { name: "保存", exact: true })
        .isDisabled()
    ) {
      fail("a custom parameter name should remain saveable without a match.");
    }
    await app.screenshotLocator(dialog, "osc-parameter-search.png");
    await dialog.getByRole("button", { name: "保存", exact: true }).click();
    await dialog.waitFor({ state: "hidden" });
    await page
      .getByText("/avatar/parameters/CustomParam", { exact: false })
      .waitFor();
    await page.close();
  });

  test("caps rendered matches and reports the truncated count", async () => {
    const page = await app.newPage();
    const { dialog, requests } = await openOSCRuleDialog(page);
    await waitUntil(
      () => requests() > 0,
      "opening the VRChat rule editor did not request the parameter list.",
    );
    const input = dialog.getByLabel("参数名称");
    await input.fill("BulkParam");
    await waitUntil(
      async () => (await dialog.getByRole("option").count()) === 50,
      "the parameter search should render exactly the configured maximum.",
    );
    await dialog.getByText("仅显示前 50 个结果。", { exact: true }).waitFor();
    await page.close();
  });

  test("shows no search UI or toast when the backend returns no parameters", async () => {
    const page = await app.newPage();
    let requests = 0;
    await page.route("**/api/consumers/osc/parameters", (route) => {
      requests += 1;
      return route.fulfill({ json: { ok: true, parameters: [] } });
    });
    await page.goto(`${app.baseURL}/?tab=output`, { waitUntil: "networkidle" });
    await page.getByRole("tab", { name: "显示与互动" }).click();
    await page.getByRole("tab", { name: "VRChat 互动" }).click();
    await page.getByRole("button", { name: "添加规则", exact: true }).click();
    const dialog = page.getByRole("dialog");
    await dialog.waitFor();
    await waitUntil(
      () => requests > 0,
      "opening the VRChat rule editor did not request the parameter list.",
    );
    const input = dialog.getByLabel("参数名称");
    await input.fill("");
    await input.click();
    await page.waitForTimeout(150);
    if (await dialog.getByText("键入开始搜索", { exact: true }).count()) {
      fail("an empty backend list should not show the search hint.");
    }
    if (await dialog.getByRole("listbox").count()) {
      fail("an empty backend list should not show search results.");
    }
    await page.close();
  });

  test("does not notify the user when fetching the backend list fails", async () => {
    const page = await app.newPage();
    let requests = 0;
    await page.route("**/api/consumers/osc/parameters", (route) => {
      requests += 1;
      return route.fulfill({
        status: 200,
        contentType: "application/json",
        body: "not json",
      });
    });
    await page.goto(`${app.baseURL}/?tab=output`, { waitUntil: "networkidle" });
    await page.getByRole("tab", { name: "显示与互动" }).click();
    await page.getByRole("tab", { name: "VRChat 互动" }).click();
    await page.getByRole("button", { name: "添加规则", exact: true }).click();
    const dialog = page.getByRole("dialog");
    await dialog.waitFor();
    await waitUntil(
      () => requests > 0,
      "opening the VRChat rule editor did not request the parameter list.",
    );
    const input = dialog.getByLabel("参数名称");
    await input.fill("");
    await input.click();
    await page.waitForTimeout(150);
    if (await dialog.getByText("键入开始搜索", { exact: true }).count()) {
      fail("a failed backend fetch should not show the search hint.");
    }
    if (await page.locator('[data-slot="toast"]').count()) {
      fail("a failed parameter fetch should not show a toast.");
    }
    await page.close();
  });
});
