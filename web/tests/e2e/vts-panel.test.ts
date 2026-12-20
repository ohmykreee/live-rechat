import { afterAll, beforeAll, describe, test } from "vitest";
import type { StateResponse } from "../../src/lib/types";
import { fail, startTestApp, type TestApp } from "./harness";

let app: TestApp;

beforeAll(async () => {
  app = await startTestApp();
  await app.page.goto(`${app.baseURL}/?tab=output`, {
    waitUntil: "networkidle",
  });
  await app.page.getByRole("tab", { name: "VTS 互动" }).click();
  await app.page.getByText("VTube Studio 实例", { exact: true }).waitFor();
});

afterAll(async () => {
  await app?.close();
});

describe("VTS interaction panel", () => {
  test("shows the connection layout and custom parameter section", async () => {
    const { page } = app;
    if ((await page.getByLabel("实例地址").inputValue()) !== "127.0.0.1") {
      fail("the VTS page should show the default instance address.");
    }
    if ((await page.getByLabel("API 端口").inputValue()) !== "8001") {
      fail("the VTS page should show the default API port.");
    }
    if (await page.getByText("可用热键与参数", { exact: true }).count()) {
      fail("the VTS page should not show the available-assets heading.");
    }
    if (await page.getByText("可用热键", { exact: true }).count()) {
      fail("the VTS page should not list available hotkeys.");
    }
    if (await page.getByText("可用输入参数", { exact: true }).count()) {
      fail("the VTS page should not list available input parameters.");
    }
    if (!(await page.getByText("自定义参数", { exact: true }).isVisible())) {
      fail("the VTS page should keep the custom parameters section.");
    }
    const vtsPanel = page.getByRole("tabpanel", { name: /VTS 互动/ });
    await vtsPanel.getByText("触发规则", { exact: true }).waitFor();
    const vtsTarget = vtsPanel.getByText("127.0.0.1:8001", { exact: true });
    await vtsTarget.waitFor();
    if (
      await vtsTarget.evaluate((element) =>
        element.classList.contains("font-mono"),
      )
    ) {
      fail("the VTS target address should use the regular interface font.");
    }
    for (const status of [
      "已触发 0 次",
      "未连接跳过 0 次",
      "队列已满丢弃 0 次",
      "排队 0 次",
      "发送失败 0 次",
    ]) {
      await vtsPanel.getByText(status, { exact: true }).waitFor();
    }
    const vtsHostBox = await page.getByLabel("实例地址").boundingBox();
    const vtsPortBox = await page.getByLabel("API 端口").boundingBox();
    const vtsConnectBox = await page
      .getByRole("button", { name: "验证并连接", exact: true })
      .boundingBox();
    if (!vtsHostBox || !vtsPortBox || !vtsConnectBox) {
      fail("the VTS connection controls should be visible.");
    }
    if (
      Math.abs(vtsPortBox.width - 170) > 1 ||
      vtsHostBox.width <= vtsPortBox.width * 2
    ) {
      fail(
        "the VTS host and port inputs should use the wider-host connection layout.",
      );
    }
    if (
      vtsConnectBox.y < vtsHostBox.y + vtsHostBox.height ||
      Math.abs(vtsConnectBox.x - vtsHostBox.x) > 1
    ) {
      fail(
        "the VTS connect button should be left-aligned below the instance inputs.",
      );
    }
  });

  test("validates hotkey and parameter rule settings", async () => {
    const { page } = app;
    await page.getByRole("button", { name: "添加规则", exact: true }).click();
    const vtsDialog = page.getByRole("dialog");
    await vtsDialog.waitFor();
    if (
      !(await vtsDialog
        .getByRole("button", { name: "保存", exact: true })
        .isDisabled())
    ) {
      fail("saving a VTS rule without an available hotkey should be disabled.");
    }
    if (
      (await vtsDialog
        .locator("#vts-rule-hotkey")
        .getAttribute("aria-invalid")) !== "true"
    ) {
      fail("a missing VTS rule hotkey should mark the select as invalid.");
    }
    const vtsResetAfter = vtsDialog.getByLabel("自动恢复（毫秒）", {
      exact: true,
    });
    if (
      !(await vtsResetAfter.isVisible()) ||
      (await vtsResetAfter.inputValue()) !== "1000"
    ) {
      fail("a new VTS hotkey rule should default to a 1000 ms reset delay.");
    }
    if (await vtsDialog.getByLabel("恢复值", { exact: true }).count()) {
      fail("a VTS hotkey rule should not show a parameter reset value field.");
    }
    await vtsDialog
      .getByRole("button", { name: "注入参数", exact: true })
      .click();
    if (
      !(await vtsDialog
        .getByRole("button", { name: "保存", exact: true })
        .isDisabled())
    ) {
      fail(
        "saving a VTS parameter rule without an available parameter should be disabled.",
      );
    }
    if (
      (await vtsDialog
        .locator("#vts-rule-parameter")
        .getAttribute("aria-invalid")) !== "true"
    ) {
      fail("a missing VTS rule parameter should mark the select as invalid.");
    }
    const vtsResetValue = vtsDialog.getByLabel("恢复值", { exact: true });
    if (
      (await vtsResetAfter.inputValue()) !== "1000" ||
      (await vtsResetValue.inputValue()) !== "0"
    ) {
      fail(
        "a new VTS parameter rule should default to a 1000 ms reset with reset value 0.",
      );
    }
    await vtsResetAfter.fill("0");
    if (!(await vtsResetValue.isDisabled())) {
      fail("a VTS reset value should be disabled when auto reset is 0.");
    }
    await vtsResetAfter.fill("3600001");
    if ((await vtsResetAfter.getAttribute("aria-invalid")) !== "true") {
      fail(
        "a VTS reset delay above the supported maximum should mark the input as invalid.",
      );
    }
    await vtsResetAfter.fill("1000");
    await vtsResetValue.fill("-1000001");
    if ((await vtsResetValue.getAttribute("aria-invalid")) !== "true") {
      fail(
        "a VTS reset value outside the supported range should mark the input as invalid.",
      );
    }
    await vtsDialog.getByRole("button", { name: "取消", exact: true }).click();
    await vtsDialog.waitFor({ state: "hidden" });
  });

  test("shows every counter and highlights non-zero failure counters", async () => {
    const page = await app.newPage();
    const state = (await (
      await fetch(`${app.baseURL}/api/state`)
    ).json()) as StateResponse;
    state.vts.enabled = true;
    state.vts.sent = 3;
    state.vts.missed = 2;
    state.vts.dropped = 1;
    state.vts.queued = 2;
    state.vts.failed = 4;
    state.vts.vtube_studio_version = "1.35.10";
    state.vts.model_name = "hijiki";
    await page.route("**/api/state", (route) => route.fulfill({ json: state }));
    await page.goto(`${app.baseURL}/?tab=output`, { waitUntil: "networkidle" });
    await page.getByRole("tab", { name: "VTS 互动" }).click();
    await page.getByText("已触发 3 次", { exact: true }).waitFor();
    const highlighted = async (text: string): Promise<boolean> =>
      page
        .getByText(text, { exact: true })
        .evaluate((element) => element.classList.contains("text-destructive"));
    if (await highlighted("已触发 3 次"))
      fail("sent count should not be highlighted.");
    if (!(await highlighted("未连接跳过 2 次")))
      fail("missed count should be highlighted when non-zero.");
    if (!(await highlighted("队列已满丢弃 1 次")))
      fail("dropped count should be highlighted when non-zero.");
    if (await highlighted("排队 2 次"))
      fail("queued count should not be highlighted.");
    if (!(await highlighted("发送失败 4 次")))
      fail("failed count should be highlighted when non-zero.");
    await page.close();
  });

  test("adds, removes, and locally undoes custom parameters", async () => {
    const { page, baseURL } = app;
    await page.getByRole("button", { name: "添加参数", exact: true }).click();
    const parameterDialog = page.getByRole("dialog");
    await parameterDialog.waitFor();
    await parameterDialog.getByLabel("参数名称").fill("a b");
    if (
      !(await parameterDialog
        .getByRole("button", { name: "保存", exact: true })
        .isDisabled())
    ) {
      fail(
        "saving a VTS custom parameter with an invalid name should be disabled.",
      );
    }
    await parameterDialog
      .getByRole("button", { name: "取消", exact: true })
      .click();
    await parameterDialog.waitFor({ state: "hidden" });
    await page.getByRole("button", { name: "添加参数", exact: true }).click();
    await parameterDialog.waitFor();
    await parameterDialog.getByLabel("参数名称").fill("E2eParam");
    await parameterDialog
      .getByRole("button", { name: "保存", exact: true })
      .click();
    await parameterDialog.waitFor({ state: "hidden" });
    const removeParameterButton = page.getByRole("button", {
      name: "移除参数 E2eParam",
      exact: true,
    });
    await removeParameterButton.waitFor();
    await removeParameterButton.click();
    const parameterRemovedToast = page
      .locator('[data-slot="toast"]')
      .filter({ hasText: "参数已从列表移除，保存后生效" })
      .last();
    await parameterRemovedToast.waitFor();
    if (await removeParameterButton.count()) {
      fail(
        "removing a VTS custom parameter should remove it from the local rule draft.",
      );
    }
    await parameterRemovedToast
      .getByRole("button", { name: "撤销", exact: true })
      .click();
    await removeParameterButton.waitFor();
    const savedVTSConfig = (await (await fetch(`${baseURL}/api/config`)).json())
      .config.consumers.vts;
    if (savedVTSConfig.parameters.length !== 0) {
      fail(
        "undoing a VTS parameter removal must stay in the frontend until the configuration is saved.",
      );
    }
    await app.screenshot(page, "config-vts.png", { fullPage: true });
  });

  test("virtualizes large hotkey and parameter option lists", async () => {
    const page = await app.newPage();
    const state = (await (
      await fetch(`${app.baseURL}/api/state`)
    ).json()) as StateResponse;
    state.vts.enabled = true;
    state.vts.verified = true;
    state.vts.connected = true;
    state.vts.connection = "connected";
    state.vts.hotkeys = Array.from({ length: 1000 }, (_, index) => ({
      hotkey_id: `hk-${String(index).padStart(3, "0")}`,
      name: `Hotkey ${index}`,
      type: "TriggerAnimation",
      description: "",
    }));
    state.vts.parameters = Array.from({ length: 1000 }, (_, index) => ({
      name: `Param${String(index).padStart(4, "0")}`,
      added_by: "",
      value: 0,
      min: 0,
      max: 1,
      default_value: 0,
      custom: false,
    }));
    await page.route("**/api/state", (route) => route.fulfill({ json: state }));
    await page.route("**/api/consumers/vts/refresh", (route) =>
      route.fulfill({ json: { ok: true } }),
    );
    await page.goto(`${app.baseURL}/?tab=output`, { waitUntil: "networkidle" });
    await page.getByRole("tab", { name: "VTS 互动" }).click();
    await page.getByRole("button", { name: "添加规则", exact: true }).click();
    const dialog = page.getByRole("dialog");
    await dialog.waitFor();

    await dialog.locator("#vts-rule-hotkey").click();
    await page.getByLabel("搜索热键名称、类型或 ID").waitFor();
    await page.getByRole("option").first().waitFor();
    const hotkeyRows = await page.getByRole("option").count();
    if (
      hotkeyRows >= 100 ||
      (await page.getByRole("option", { name: /Hotkey 999/ }).count()) !== 0
    ) {
      fail(
        `hotkey dropdown mounted ${hotkeyRows} rows instead of virtualizing the list.`,
      );
    }
    await page.getByLabel("搜索热键名称、类型或 ID").fill("hk-999");
    await page
      .getByRole("option", {
        name: "Hotkey 999 · TriggerAnimation",
        exact: true,
      })
      .click();

    await dialog.getByRole("button", { name: "注入参数", exact: true }).click();
    await dialog.locator("#vts-rule-parameter").click();
    await page.getByLabel("搜索参数名称或创建者").waitFor();
    await page.getByRole("option").first().waitFor();
    const parameterRows = await page.getByRole("option").count();
    if (
      parameterRows >= 100 ||
      (await page
        .getByRole("option", { name: "Param0999", exact: true })
        .count()) !== 0
    ) {
      fail(
        `parameter dropdown mounted ${parameterRows} rows instead of virtualizing the list.`,
      );
    }
    await page.getByLabel("搜索参数名称或创建者").fill("Param0999");
    await page.getByRole("option", { name: "Param0999", exact: true }).click();
    await page.close();
  });
});
