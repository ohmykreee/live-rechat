import { afterAll, beforeAll, describe, test } from "vitest";
import type { Page } from "playwright";
import type { StateResponse } from "../../src/lib/types";
import { fail, startTestApp, type TestApp } from "./harness";

let app: TestApp;

beforeAll(async () => {
  app = await startTestApp();
});

afterAll(async () => {
  await app?.close();
});

type Tone = "success" | "warning" | "none";

function classTone(className: string | null): Tone {
  const tokens = (className ?? "").split(/\s+/);
  if (tokens.includes("text-destructive") || tokens.includes("bg-destructive"))
    return "warning";
  if (className?.includes("[var(--success)]")) return "success";
  return "none";
}

async function openWithState(
  page: Page,
  mutate: (state: StateResponse) => void,
): Promise<void> {
  const state = (await (
    await fetch(`${app.baseURL}/api/state`)
  ).json()) as StateResponse;
  mutate(state);
  await page.route("**/api/state", (route) => route.fulfill({ json: state }));
  await page.goto(app.baseURL, { waitUntil: "networkidle" });
  await page.getByRole("heading", { name: "总览", level: 1 }).waitFor();
}

function enableAllConsumers(state: StateResponse): void {
  state.web.enabled = true;
  state.osc.enabled = true;
  state.vts.enabled = true;
  state.vts.connected = false;
  state.vts.connection = "connecting";
  state.vts.missed = 0;
  state.vts.dropped = 0;
  state.vts.failed = 0;
  state.vts.last_error = "";
  state.dglab.enabled = true;
  state.dglab.missed = 0;
  state.dglab.last_error = "";
  state.webhook.enabled = true;
  state.webhook.dropped = 0;
  state.webhook.failed = 0;
  state.webhook.last_error = "";
  state.osc.last_error = "";
}

async function overviewPill(
  page: Page,
  consumer: string,
): Promise<{ tone: Tone; label: string }> {
  await page.getByRole("tab", { name: "总览" }).click();
  const section = page.locator("section").filter({
    has: page.getByRole("heading", { name: "显示与互动", exact: true }),
  });
  const badge = section
    .locator("li")
    .filter({ hasText: consumer })
    .locator('[data-slot="badge"]')
    .first();
  await badge.waitFor();
  return {
    tone: classTone(await badge.getAttribute("class")),
    label: ((await badge.textContent()) ?? "").trim(),
  };
}

async function tabTone(
  page: Page,
  consumer: string,
): Promise<{ tone: Tone; label: string | null }> {
  await page.getByRole("tab", { name: "显示与互动" }).click();
  const tab = page.getByRole("tab", { name: new RegExp(consumer) });
  const dot = tab.locator('[role="img"]').first();
  await dot.waitFor();
  return {
    tone: classTone(await dot.getAttribute("class")),
    label: await dot.getAttribute("aria-label"),
  };
}

describe("consumer warning indicators", () => {
  test("keeps enabled consumers green when there is no problem", async () => {
    const page = await app.newPage();
    await openWithState(page, enableAllConsumers);
    for (const consumer of [
      "网页弹幕",
      "VRChat 互动",
      "VTS 互动",
      "郊狼控制",
      "Webhook 推送",
    ]) {
      const pill = await overviewPill(page, consumer);
      if (pill.tone !== "success" || pill.label !== "已开启") {
        fail(
          `overview ${consumer} pill should be green when enabled and healthy.`,
        );
      }
      const tab = await tabTone(page, consumer);
      if (tab.tone !== "success" || tab.label !== "已开启") {
        fail(`${consumer} tab should be green and enabled.`);
      }
    }
    await page.close();
  });

  test("turns VTS red when it cannot connect", async () => {
    const page = await app.newPage();
    await openWithState(page, (state) => {
      enableAllConsumers(state);
      state.vts.connection = "retrying";
      state.vts.connected = false;
    });
    const pill = await overviewPill(page, "VTS 互动");
    if (pill.tone !== "warning" || pill.label !== "存在异常") {
      fail("overview VTS pill should be red and read the warning label.");
    }
    const tab = await tabTone(page, "VTS 互动");
    if (tab.tone !== "warning" || tab.label !== "存在异常")
      fail("VTS tab dot should be red and labelled.");
    if ((await tabTone(page, "网页弹幕")).tone !== "success")
      fail("healthy tabs should stay green.");
    await page.close();
  });

  test("turns consumers red when they drop events", async () => {
    const cases: {
      consumer: string;
      mutate: (state: StateResponse) => void;
    }[] = [
      {
        consumer: "VTS 互动",
        mutate: (state) => {
          state.vts.dropped = 1;
        },
      },
      {
        consumer: "郊狼控制",
        mutate: (state) => {
          state.dglab.missed = 1;
        },
      },
      {
        consumer: "Webhook 推送",
        mutate: (state) => {
          state.webhook.dropped = 1;
        },
      },
    ];
    for (const item of cases) {
      const page = await app.newPage();
      await openWithState(page, (state) => {
        enableAllConsumers(state);
        item.mutate(state);
      });
      const pill = await overviewPill(page, item.consumer);
      if (pill.tone !== "warning" || pill.label !== "存在异常") {
        fail(
          `overview ${item.consumer} pill should be red after dropped events.`,
        );
      }
      const tab = await tabTone(page, item.consumer);
      if (tab.tone !== "warning" || tab.label !== "存在异常") {
        fail(`${item.consumer} tab dot should be red after dropped events.`);
      }
      await page.close();
    }
  });

  test("keeps disabled consumers gray even with old warning counters", async () => {
    const page = await app.newPage();
    await openWithState(page, (state) => {
      enableAllConsumers(state);
      state.vts.enabled = false;
      state.vts.connection = "disabled";
      state.vts.dropped = 2;
      state.dglab.enabled = false;
      state.dglab.missed = 2;
      state.webhook.enabled = false;
      state.webhook.dropped = 2;
    });
    const vtsPill = await overviewPill(page, "VTS 互动");
    if (vtsPill.tone !== "none" || vtsPill.label !== "未开启")
      fail("disabled overview pill should stay neutral.");
    const tab = await tabTone(page, "VTS 互动");
    if (tab.tone !== "none" || tab.label !== "未开启")
      fail("disabled tab dot should stay gray.");
    if ((await overviewPill(page, "郊狼控制")).tone !== "none")
      fail("disabled DGLab pill should stay neutral.");
    if ((await overviewPill(page, "Webhook 推送")).tone !== "none")
      fail("disabled Webhook pill should stay neutral.");
    await page.close();
  });
});
