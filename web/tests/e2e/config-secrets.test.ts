import { afterAll, beforeAll, describe, test } from "vitest";
import type { Request } from "playwright";
import type { AppConfig } from "../../src/lib/types";
import { fail, startTestApp, waitUntil, type TestApp } from "./harness";

let app: TestApp;

const youtubeTarget = "https://www.youtube.com/watch?v=secret-patch";
const configuredPlaceholder = "已配置，输入新值可替换";

beforeAll(async () => {
  app = await startTestApp();
  await app.patchConfig((config) => {
    config.sources.bilibili.method = "official";
    config.sources.bilibili.identity_code = "seed-identity-code";
    config.sources.youtube.method = "official";
    config.sources.youtube.api_key = "seed-youtube-key";
  });
  await app.page.goto(app.baseURL, { waitUntil: "networkidle" });
});

afterAll(async () => {
  await app?.close();
});

function isConfigPatch(request: Request): boolean {
  return (
    request.url() === `${app.baseURL}/api/config` &&
    request.method() === "PATCH"
  );
}

async function saveAndReadPatch(
  page = app.page,
): Promise<Record<string, unknown>> {
  const requestPromise = page.waitForRequest(isConfigPatch);
  const responsePromise = page.waitForResponse(
    (response) => isConfigPatch(response.request()) && response.ok(),
  );
  await page.getByRole("button", { name: "保存", exact: true }).click();
  const request = await requestPromise;
  await responsePromise;
  return request.postDataJSON() as Record<string, unknown>;
}

function assertDeepEqual(
  actual: unknown,
  expected: unknown,
  message: string,
): void {
  if (JSON.stringify(actual) !== JSON.stringify(expected)) {
    fail(`${message}: ${JSON.stringify(actual)}`);
  }
}

describe("config credential updates", () => {
  test("hides configured credentials and sends only changed fields", async () => {
    const { page } = app;
    await page.getByRole("tab", { name: "直播平台" }).click();
    await page.getByRole("tab", { name: /哔哩哔哩/ }).click();
    const identity = page.getByLabel("主播身份码");
    await waitUntil(
      async () =>
        (await identity.getAttribute("placeholder")) === configuredPlaceholder,
      "configured identity code was not replaced by its presence marker.",
    );
    if ((await identity.inputValue()) !== "") {
      fail("configured identity code was rendered as an input value.");
    }
    if (
      (await page.locator("body").innerText()).includes("seed-identity-code")
    ) {
      fail("configured identity code appeared in the page text.");
    }

    await page.getByRole("tab", { name: /YouTube/ }).click();
    const apiKey = page.getByLabel("API 密钥");
    await waitUntil(
      async () =>
        (await apiKey.getAttribute("placeholder")) === configuredPlaceholder,
      "configured API key was not replaced by its presence marker.",
    );
    if ((await apiKey.inputValue()) !== "") {
      fail("configured API key was rendered as an input value.");
    }

    const target = page.getByLabel("直播间或视频地址");
    await target.fill(youtubeTarget);
    const targetPatch = await saveAndReadPatch();
    assertDeepEqual(
      targetPatch,
      { config: { sources: { youtube: { target: youtubeTarget } } } },
      "saving an unrelated field included configured credentials",
    );

    await waitUntil(
      async () =>
        (await apiKey.getAttribute("placeholder")) === configuredPlaceholder,
      "the API key input did not stay configured after saving another field.",
    );

    const fetched = (await (
      await fetch(`${app.baseURL}/api/config`)
    ).json()) as { config: AppConfig };
    if (fetched.config.sources.youtube.api_key !== "configured") {
      fail(
        `config API returned the API key instead of its marker: ${fetched.config.sources.youtube.api_key}`,
      );
    }
    if (fetched.config.sources.bilibili.identity_code !== "configured") {
      fail(
        "config API returned the identity code instead of its presence marker.",
      );
    }
  });

  test("clears and replaces configured credentials through PATCH", async () => {
    const { page } = app;
    const apiKey = page.getByLabel("API 密钥");

    await page.getByRole("button", { name: "清除已配置的值" }).click();
    const clearPatch = await saveAndReadPatch();
    assertDeepEqual(
      clearPatch,
      { config: { sources: { youtube: { api_key: "" } } } },
      "clearing a credential sent unrelated fields",
    );
    await waitUntil(
      async () => (await apiKey.getAttribute("placeholder")) === null,
      "cleared API key still looked configured.",
    );

    await apiKey.fill("replacement-youtube-key");
    const replacePatch = await saveAndReadPatch();
    assertDeepEqual(
      replacePatch,
      {
        config: {
          sources: { youtube: { api_key: "replacement-youtube-key" } },
        },
      },
      "replacing a credential sent unrelated fields",
    );
    await waitUntil(
      async () =>
        (await apiKey.inputValue()) === "" &&
        (await apiKey.getAttribute("placeholder")) === configuredPlaceholder,
      "replacement credential was echoed after saving.",
    );
  });

  test("sends the full token when typing past the presence marker", async ({
    onTestFinished,
  }) => {
    const page = await app.newPage();
    onTestFinished(() => page.close());
    await page.goto(`${app.baseURL}/?tab=platforms`);
    await page.getByRole("tab", { name: /Twitch/ }).click();

    const token = "configured-test-token";
    await page.getByLabel("访问令牌", { exact: true }).pressSequentially(token);
    assertDeepEqual(
      await saveAndReadPatch(page),
      { config: { sources: { twitch: { access_token: token } } } },
      "typing a token starting with the marker changed its value",
    );
  });

  test("keeps a credential edited while another PATCH is pending", async ({
    onTestFinished,
  }) => {
    const page = await app.newPage();
    onTestFinished(() => page.close());
    await page.goto(`${app.baseURL}/?tab=platforms`);
    await page.getByRole("tab", { name: /YouTube/ }).click();
    const apiKey = page.getByLabel("API 密钥");
    const draft = "pending-youtube-key";
    await page.getByLabel("直播间或视频地址").fill("pending-video");

    // Edit after the request body is fixed but before the masked response arrives.
    await page.route(
      "**/api/config",
      async (route) => {
        await apiKey.fill(draft);
        await route.continue();
      },
      { times: 1 },
    );
    assertDeepEqual(
      await saveAndReadPatch(page),
      { config: { sources: { youtube: { target: "pending-video" } } } },
      "the first save should only change the target",
    );
    await page.getByText("配置已保存", { exact: true }).waitFor();
    const unsaved = page.locator("header").getByText("未保存", { exact: true });
    if ((await apiKey.inputValue()) !== draft || !(await unsaved.isVisible())) {
      fail("the PATCH response discarded a credential edited during the save.");
    }
  });
});
