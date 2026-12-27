import { afterAll, beforeAll, describe, test } from "vitest";
import type { Page, Route } from "playwright";
import { CONFIG_SECRET_MARKER } from "../../src/lib/config-secrets";
import type { AppConfig, StateResponse } from "../../src/lib/types";
import { fail, startTestApp, waitUntil, type TestApp } from "./harness";

let app: TestApp;

beforeAll(async () => {
  app = await startTestApp();
});

afterAll(async () => {
  await app?.close();
});

async function openMockedVTSPage(): Promise<{
  page: Page;
  calls: () => number;
}> {
  const page = await app.newPage();
  let vtsRefreshCalls = 0;
  await page.route("**/api/state", async (route) => {
    const response = await route.fetch();
    const state = (await response.json()) as StateResponse;
    state.vts.connected = true;
    state.vts.connection = "connected";
    state.vts.verified = true;
    state.vts.enabled = true;
    await route.fulfill({ response, json: state });
  });
  await page.route("**/api/consumers/vts/refresh", async (route) => {
    vtsRefreshCalls += 1;
    await route.fulfill({
      status: 200,
      contentType: "application/json",
      body: '{"ok":true}',
    });
  });
  await page.goto(`${app.baseURL}/?tab=output`);
  await page.getByRole("tab", { name: "VTS 互动" }).click();
  await page.getByText("VTube Studio 实例", { exact: true }).waitFor();
  await waitUntil(
    () => vtsRefreshCalls >= 1,
    "the connected VTS panel did not load assets on first view.",
  );
  return { page, calls: () => vtsRefreshCalls };
}

describe("VTS refresh and approval flows", () => {
  test("refreshes hotkeys and parameters on every editor opening", async () => {
    const { page, calls } = await openMockedVTSPage();
    const vtsRefreshButton = page.getByRole("button", {
      name: "刷新热键与参数",
      exact: true,
    });
    await waitUntil(
      () => vtsRefreshButton.isEnabled(),
      "the initial VTS asset refresh did not finish.",
    );
    const refreshCountBeforeOpen = calls();
    await page.getByRole("button", { name: "添加规则", exact: true }).click();
    const ruleDialog = page.getByRole("dialog");
    await ruleDialog.waitFor();
    await waitUntil(
      () => calls() > refreshCountBeforeOpen,
      "opening the VTS rule editor did not refresh hotkeys and parameters.",
    );
    await ruleDialog.getByRole("button", { name: "取消", exact: true }).click();
    await ruleDialog.waitFor({ state: "hidden" });
    const refreshCountBeforeReopen = calls();
    await page.getByRole("button", { name: "添加规则", exact: true }).click();
    await ruleDialog.waitFor();
    await waitUntil(
      () => calls() > refreshCountBeforeReopen,
      "reopening the VTS rule editor did not refresh hotkeys and parameters again.",
    );
    await ruleDialog.getByRole("button", { name: "取消", exact: true }).click();
    await ruleDialog.waitFor({ state: "hidden" });
    await page.close();
  });

  test("keeps the editor refresh while a manual refresh is pending", async () => {
    const { page, calls } = await openMockedVTSPage();
    const vtsRefreshButton = page.getByRole("button", {
      name: "刷新热键与参数",
      exact: true,
    });
    await waitUntil(
      () => vtsRefreshButton.isEnabled(),
      "the initial VTS asset refresh did not finish.",
    );
    const previousRefreshes = calls();
    let manualRefresh: Route | undefined;
    await page.route(
      "**/api/consumers/vts/refresh",
      (route) => {
        manualRefresh = route;
      },
      { times: 1 },
    );
    await vtsRefreshButton.click();
    await waitUntil(
      () => manualRefresh !== undefined,
      "the manual VTS refresh did not start.",
    );
    await page.getByRole("button", { name: "添加规则", exact: true }).click();
    const ruleDialog = page.getByRole("dialog");
    await ruleDialog.waitFor({ timeout: 2000 });
    if (!manualRefresh) fail("the manual VTS refresh did not start.");
    await manualRefresh.fulfill({ json: { ok: true } });
    await waitUntil(
      () => calls() > previousRefreshes,
      "Opening the VTS editor during a manual refresh lost the editor refresh.",
      2000,
    );
    await page.close();
  });

  test("keeps unsaved parameter edits while VTS approval is pending", async () => {
    await app.patchConfig((config) => {
      config.consumers.vts.enabled = true;
      config.consumers.vts.rules = [
        {
          id: "approval-rule",
          name: "ApprovalRule",
          enabled: true,
          platforms: ["bilibili"],
          kind: "gift",
          content_regex: "",
          mapping_id: "",
          mapping_name: "",
          min_amount: 0,
          max_amount: 0,
          action: "hotkey",
          hotkey_id: "wave",
          parameter_name: "",
          value: 0,
          reset_after_ms: 0,
          reset_value: 0,
        },
      ];
    });
    const page = await app.newPage();
    const { config: approvedConfig } = (await (
      await fetch(`${app.baseURL}/api/config`)
    ).json()) as { config: AppConfig };
    approvedConfig.consumers.vts.authentication_token = CONFIG_SECRET_MARKER;
    const draftState = (await (
      await fetch(`${app.baseURL}/api/state`)
    ).json()) as StateResponse;
    await page.route("**/api/state", (route) =>
      route.fulfill({ json: draftState }),
    );
    let approvalRequest: Route | undefined;
    await page.route("**/api/consumers/vts/connect", (route) => {
      approvalRequest = route;
    });
    await page.goto(`${app.baseURL}/?tab=output`);
    await page.getByRole("tab", { name: "VTS 互动" }).click();
    await page.getByRole("button", { name: "验证并连接", exact: true }).click();
    await waitUntil(
      () => approvalRequest !== undefined,
      "the VTS approval request did not start.",
    );
    await page.getByRole("button", { name: "添加参数", exact: true }).click();
    const draftDialog = page.getByRole("dialog");
    await draftDialog.getByLabel("参数名称").fill("PendingMood");
    await draftDialog
      .getByRole("button", { name: "保存", exact: true })
      .click();
    const draftParameter = page.getByText("PendingMood", { exact: true });
    const unsaved = page.locator("header").getByText("未保存", { exact: true });
    await draftParameter.waitFor();
    await unsaved.waitFor();
    draftState.vts.verified = true;
    draftState.vts.connection = "connecting";
    if (!approvalRequest) fail("the VTS approval request did not start.");
    await approvalRequest.fulfill({
      json: { ok: true, verified: true, config: approvedConfig },
    });
    await page
      .getByText("验证成功，正在连接 VTube Studio", { exact: true })
      .waitFor();
    if (!(await draftParameter.isVisible()) || !(await unsaved.isVisible())) {
      fail("VTS approval discarded the unsaved parameter draft.");
    }
    await page.close();
  });
});
