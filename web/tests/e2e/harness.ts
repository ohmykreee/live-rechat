import { spawn, type ChildProcess } from "node:child_process";
import { access, mkdir, mkdtemp, rm } from "node:fs/promises";
import { createServer } from "node:net";
import { tmpdir } from "node:os";
import path from "node:path";
import process from "node:process";
import { fileURLToPath } from "node:url";
import {
  chromium,
  type Browser,
  type BrowserContext,
  type Locator,
  type Page,
} from "playwright";
import { configPatch } from "../../src/lib/config-patch";
import type { AppConfig } from "../../src/lib/types";

const webRoot = fileURLToPath(new URL("../..", import.meta.url));
const repoRoot = path.resolve(webRoot, "..");
const executable = path.join(
  repoRoot,
  "dist",
  process.platform === "win32" ? "live-rechat.exe" : "live-rechat",
);
const screenshotDir = path.join(repoRoot, ".tmp-e2e", "screenshots");
const headed = process.env.E2E_HEADED === "1";
const keep = process.env.E2E_KEEP === "1";
const saveScreenshots = process.env.E2E_SCREENSHOTS === "1";

export function fail(message: string): never {
  throw new Error(message);
}

function log(message: string): void {
  console.info(`[e2e] ${message}`);
}

function freePort(): Promise<number> {
  return new Promise((resolve, reject) => {
    const server = createServer();
    server.unref();
    server.on("error", reject);
    server.listen(0, "127.0.0.1", () => {
      const address = server.address();
      if (!address || typeof address === "string") {
        server.close(() =>
          reject(new Error("could not determine a free port")),
        );
        return;
      }
      server.close(() => resolve(address.port));
    });
  });
}

async function waitForHealth(
  baseURL: string,
  child: ChildProcess,
  logs: string[],
): Promise<void> {
  const deadline = Date.now() + 15_000;
  while (Date.now() < deadline) {
    if (child.exitCode !== null) {
      fail(`process exited early (${child.exitCode}):\n${logs.join("")}`);
    }
    try {
      const response = await fetch(`${baseURL}/api/health`);
      if (response.ok) return;
    } catch {
      // The server may still be starting.
    }
    await new Promise((resolve) => setTimeout(resolve, 150));
  }
  fail(`timed out waiting for the process to start:\n${logs.join("")}`);
}

async function stopProcess(child: ChildProcess): Promise<void> {
  if (!child || child.exitCode !== null) return;
  child.kill();
  await Promise.race([
    new Promise((resolve) => child.once("exit", resolve)),
    new Promise((resolve) => setTimeout(resolve, 3000)),
  ]);
  if (child.exitCode === null) child.kill("SIGKILL");
}

export async function patchConfig(
  baseURL: string,
  mutate: (config: AppConfig) => void,
): Promise<void> {
  const current = (await (await fetch(`${baseURL}/api/config`)).json()) as {
    config: AppConfig;
  };
  const previous = structuredClone(current.config);
  mutate(current.config);
  const response = await fetch(`${baseURL}/api/config`, {
    method: "PATCH",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({
      config: configPatch(previous, current.config),
    }),
  });
  if (!response.ok)
    fail(
      `failed to save test config: ${response.status} ${await response.text()}`,
    );
}

export async function demoEvent(baseURL: string, index: number): Promise<void> {
  await fetch(`${baseURL}/api/demo/event`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ index }),
  });
}

export async function waitCount(
  locator: Locator,
  expected: number,
  timeout = 6000,
): Promise<void> {
  const deadline = Date.now() + timeout;
  while (Date.now() < deadline) {
    if ((await locator.count()) === expected) return;
    await new Promise((resolve) => setTimeout(resolve, 120));
  }
  fail(
    `timed out waiting for element count ${expected}, current count ${await locator.count()}`,
  );
}

export async function waitUntil(
  predicate: () => boolean | Promise<boolean>,
  message: string,
  timeout = 6000,
): Promise<void> {
  const deadline = Date.now() + timeout;
  while (Date.now() < deadline) {
    if (await predicate()) return;
    await new Promise((resolve) => setTimeout(resolve, 80));
  }
  fail(message);
}

export const sponsorSourceURLs = {
  kre3: "https://sponsor.kre3.net/list/rechat/index.json",
  github:
    "https://raw.githubusercontent.com/ohmykreee/live-rechat/main/docs/sponsor/sponsor.json",
};

export const sponsorFixtures = {
  kre3: {
    links: {
      afdian: "https://afdian.com/a/kre3-e2e",
      kofi: "https://ko-fi.com/kre3-e2e",
      patreon: "https://www.patreon.com/kre3-e2e",
    },
    diamond: [
      {
        name: "Kre3 Sponsor",
        avatar: "",
        description: "",
        url: "https://example.com/kre3",
      },
      {
        name: "E2E Sponsor",
        avatar: "",
        description: "Kre3 fixture",
        url: "https://example.com/sponsor",
      },
    ],
    platinum: [],
    gold: [],
  },
  github: {
    links: {
      afdian: "https://afdian.com/a/github-e2e",
      kofi: "https://ko-fi.com/github-e2e",
      patreon: "https://www.patreon.com/github-e2e",
    },
    diamond: [
      {
        name: "Zed Studio",
        avatar: "",
        description: "",
        url: "https://example.com/zed",
      },
      {
        name: "E2E Sponsor",
        avatar: "",
        description: "Sponsor fixture",
        url: "https://example.com/sponsor",
      },
      { name: "张三工作室", avatar: "", description: "", url: "" },
      { name: "あい", avatar: "", description: "", url: "" },
    ],
    platinum: [],
    gold: [],
  },
};

async function mockSponsorSources(context: BrowserContext): Promise<void> {
  await context.route(sponsorSourceURLs.kre3, (route) =>
    route.fulfill({
      status: 200,
      contentType: "application/json",
      body: JSON.stringify(sponsorFixtures.kre3),
    }),
  );
  await context.route(sponsorSourceURLs.github, (route) =>
    route.fulfill({
      status: 200,
      contentType: "application/json",
      body: JSON.stringify(sponsorFixtures.github),
    }),
  );
}

export type TestApp = {
  baseURL: string;
  browser: Browser;
  context: BrowserContext;
  page: Page;
  errors: string[];
  newPage(): Promise<Page>;
  patchConfig(mutate: (config: AppConfig) => void): Promise<void>;
  demoEvent(index: number): Promise<void>;
  screenshot(
    page: Page,
    name: string,
    options?: { fullPage?: boolean; omitBackground?: boolean },
  ): Promise<void>;
  screenshotLocator(
    locator: Locator,
    name: string,
    options?: { omitBackground?: boolean },
  ): Promise<void>;
  close(): Promise<void>;
};

export async function startTestApp(): Promise<TestApp> {
  await access(executable).catch(() => {
    fail(
      `${executable} not found. Run scripts/build.ps1 or scripts/build.sh first.`,
    );
  });

  const workDir = await mkdtemp(path.join(tmpdir(), "live-rechat-e2e-"));
  const port = await freePort();
  const baseURL = `http://127.0.0.1:${port}`;
  const logs: string[] = [];
  const env: NodeJS.ProcessEnv = { ...process.env };
  for (const key of Object.keys(env)) {
    if (key.startsWith("LIVE_RECHAT_")) delete env[key];
  }
  const child = spawn(
    executable,
    [
      "--config",
      path.join(workDir, "config.toml"),
      "--data-dir",
      path.join(workDir, "data"),
      "--port",
      String(port),
      "--log",
      "stdout",
    ],
    {
      cwd: repoRoot,
      env,
      windowsHide: true,
      stdio: ["ignore", "pipe", "pipe"],
    },
  );
  child.stdout?.on("data", (chunk) => logs.push(String(chunk)));
  child.stderr?.on("data", (chunk) => logs.push(String(chunk)));

  let browser: Browser | undefined;
  let context: BrowserContext | undefined;
  const errors: string[] = [];
  try {
    await waitForHealth(baseURL, child, logs);
    log(`process started: ${baseURL}`);

    // The console follows the saved language; pin it so selectors stay stable
    // regardless of the system locale of the test machine.
    await patchConfig(baseURL, (current) => {
      current.app.language = "zh-Hans";
    });

    browser = await chromium.launch({ headless: !headed });
    const ctx = await browser.newContext({
      viewport: { width: 1440, height: 1000 },
    });
    context = ctx;
    ctx.on("page", (page) => {
      page.on("pageerror", (error) => errors.push(error.message));
      page.on("console", (message) => {
        if (message.type() === "error") errors.push(message.text());
      });
    });
    await mockSponsorSources(ctx);
    const page = await ctx.newPage();

    return {
      baseURL,
      browser,
      context: ctx,
      page,
      errors,
      newPage: () => ctx.newPage(),
      patchConfig: (mutate) => patchConfig(baseURL, mutate),
      demoEvent: (index) => demoEvent(baseURL, index),
      async screenshot(target, name, options = {}) {
        if (!saveScreenshots) return;
        await mkdir(screenshotDir, { recursive: true });
        await target.screenshot({
          path: path.join(screenshotDir, name),
          fullPage: options.fullPage,
          omitBackground: options.omitBackground,
        });
      },
      async screenshotLocator(locator, name, options = {}) {
        if (!saveScreenshots) return;
        await mkdir(screenshotDir, { recursive: true });
        await locator.screenshot({
          path: path.join(screenshotDir, name),
          omitBackground: options.omitBackground,
        });
      },
      async close() {
        const browserErrors = [...errors];
        await ctx.close().catch(() => {});
        await browser?.close().catch(() => {});
        await stopProcess(child);
        if (!keep) {
          await rm(workDir, { recursive: true, force: true }).catch(() => {});
        } else {
          log(`kept temporary directory: ${workDir}`);
        }
        if (browserErrors.length > 0) {
          fail(`browser runtime error:\n${browserErrors.join("\n")}`);
        }
        log("passed.");
      },
    };
  } catch (error) {
    await context?.close().catch(() => {});
    await browser?.close().catch(() => {});
    await stopProcess(child);
    if (!keep) {
      await rm(workDir, { recursive: true, force: true }).catch(() => {});
    }
    throw error;
  }
}
