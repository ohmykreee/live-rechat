import { afterAll, beforeAll, describe, test } from "vitest";
import { fail, startTestApp, waitUntil, type TestApp } from "./harness";

let app: TestApp;

beforeAll(async () => {
  app = await startTestApp();
  await app.page.goto(app.baseURL, { waitUntil: "networkidle" });
});

afterAll(async () => {
  await app?.close();
});

async function openBilibili(): Promise<void> {
  const { page } = app;
  await page.getByRole("tab", { name: "直播平台" }).click();
  await page.getByRole("tab", { name: /哔哩哔哩/ }).click();
}

async function fieldsVisible(label: string): Promise<boolean> {
  await waitUntil(
    async () => (await app.page.getByLabel(label).count()) === 1,
    `${label} was not shown`,
  );
  return true;
}

async function fieldsHidden(label: string): Promise<boolean> {
  await waitUntil(
    async () => (await app.page.getByLabel(label).count()) === 0,
    `${label} was still shown`,
  );
  return true;
}

describe("Bilibili signing overrides", () => {
  test("shows the override inputs only when the config provides them", async () => {
    const { page } = app;
    await openBilibili();
    await fieldsHidden("开放平台应用编号");
    await fieldsHidden("身份码签名服务");

    await app.patchConfig((config) => {
      config.sources.bilibili.sign_url = "https://signer.example/sign";
    });
    await page.reload({ waitUntil: "networkidle" });
    await openBilibili();
    await fieldsVisible("开放平台应用编号");
    await fieldsVisible("身份码签名服务");
    if (
      (await page.getByLabel("身份码签名服务").inputValue()) !==
      "https://signer.example/sign"
    ) {
      fail("the configured signing service URL was not shown");
    }
    if ((await page.getByText("bililive_dm").count()) !== 0) {
      fail("the built-in value credit was restored");
    }

    await app.patchConfig((config) => {
      config.sources.bilibili.app_id = "";
      config.sources.bilibili.sign_url = "";
    });
    await page.reload({ waitUntil: "networkidle" });
    await openBilibili();
    await fieldsHidden("开放平台应用编号");
    await fieldsHidden("身份码签名服务");
  });
});
