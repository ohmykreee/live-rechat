import { afterAll, beforeAll, describe, test } from "vitest";
import type { StateResponse } from "../../src/lib/types";
import { fail, startTestApp, type TestApp } from "./harness";

let app: TestApp;

beforeAll(async () => {
  app = await startTestApp();
});

afterAll(async () => {
  await app?.close();
});

describe("Coyote control status bar", () => {
  test("shows sent and skipped counters", async () => {
    const { page, baseURL } = app;
    await app.patchConfig((config) => {
      config.consumers.dglab.enabled = true;
    });
    const state = (await (
      await fetch(`${baseURL}/api/state`)
    ).json()) as StateResponse;
    state.dglab.enabled = true;
    state.dglab.paired = 1;
    state.dglab.sent = 4;
    state.dglab.missed = 2;
    await page.route("**/api/state", (route) => route.fulfill({ json: state }));
    await page.goto(`${baseURL}/?tab=output`, { waitUntil: "networkidle" });
    await page.getByRole("tab", { name: "郊狼控制" }).click();
    const dglabPanel = page.getByRole("tabpanel", { name: /郊狼控制/ });
    await dglabPanel.getByText("触发规则", { exact: true }).waitFor();
    await page.getByText("已连接 1 个应用", { exact: true }).first().waitFor();
    await page.getByText("已触发 4 次", { exact: true }).waitFor();
    const missedStatus = page.getByText("已跳过 2 次", { exact: true });
    await missedStatus.waitFor();
    if (
      !(await missedStatus.evaluate((element) =>
        element.classList.contains("text-destructive"),
      ))
    ) {
      fail("the skipped counter should be highlighted when non-zero.");
    }
    const statusChildren = await missedStatus
      .locator("..")
      .evaluate((row) =>
        Array.from(row.children).map(
          (child) => child.textContent?.trim() ?? "",
        ),
      );
    if (statusChildren[1] !== "已连接 1 个应用") {
      fail(
        "the status bar should not put a separator between the badge and the paired counter.",
      );
    }
    await app.screenshot(page, "dglab-status.png");
    await app.screenshotLocator(
      missedStatus.locator(".."),
      "dglab-status-bar.png",
    );
  });

  test("shows the skipped counter at zero", async () => {
    const { page, baseURL } = app;
    const state = (await (
      await fetch(`${baseURL}/api/state`)
    ).json()) as StateResponse;
    state.dglab.enabled = true;
    state.dglab.sent = 0;
    state.dglab.missed = 0;
    await page.route("**/api/state", (route) => route.fulfill({ json: state }));
    await page.goto(`${baseURL}/?tab=output`, { waitUntil: "networkidle" });
    await page.getByRole("tab", { name: "郊狼控制" }).click();
    const missedStatus = page.getByText("已跳过 0 次", { exact: true });
    await missedStatus.waitFor();
    if (
      await missedStatus.evaluate((element) =>
        element.classList.contains("text-destructive"),
      )
    ) {
      fail("the skipped counter should not be highlighted at zero.");
    }
  });
});
