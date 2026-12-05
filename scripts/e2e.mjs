#!/usr/bin/env node
// Browser smoke test for a built live-rechat. Development only.
import { spawn } from 'node:child_process';
import { createServer } from 'node:net';
import { mkdtemp, mkdir, rm, access } from 'node:fs/promises';
import { createRequire } from 'node:module';
import { fileURLToPath } from 'node:url';
import { tmpdir } from 'node:os';
import path from 'node:path';
import process from 'node:process';

const requireFromWeb = createRequire(new URL('../web/package.json', import.meta.url));
const { chromium } = requireFromWeb('playwright');

const root = path.resolve(fileURLToPath(new URL('..', import.meta.url)));
const args = new Set(process.argv.slice(2));
const keep = args.has('--keep');
const headed = args.has('--headed');
const screenshots = args.has('--screenshots');
const executable = process.platform === 'win32'
  ? path.join(root, 'dist', 'live-rechat.exe')
  : path.join(root, 'dist', 'live-rechat');

function log(message) {
  console.log(`[e2e] ${message}`);
}

function fail(message) {
  throw new Error(message);
}

function freePort() {
  return new Promise((resolve, reject) => {
    const server = createServer();
    server.unref();
    server.on('error', reject);
    server.listen(0, '127.0.0.1', () => {
      const address = server.address();
      server.close(() => resolve(address.port));
    });
  });
}

async function waitForHealth(baseURL, child, logs) {
  const deadline = Date.now() + 15000;
  while (Date.now() < deadline) {
    if (child.exitCode !== null) {
      fail(`程序提前退出（${child.exitCode}）：\n${logs.join('')}`);
    }
    try {
      const response = await fetch(`${baseURL}/api/health`);
      if (response.ok) return;
    } catch {
      // The server may still be starting.
    }
    await new Promise((resolve) => setTimeout(resolve, 150));
  }
  fail(`等待程序启动超时：\n${logs.join('')}`);
}

async function stopProcess(child) {
  if (!child || child.exitCode !== null) return;
  child.kill();
  await Promise.race([
    new Promise((resolve) => child.once('exit', resolve)),
    new Promise((resolve) => setTimeout(resolve, 3000))
  ]);
  if (child.exitCode === null) child.kill('SIGKILL');
}

async function putConfig(baseURL, mutate) {
  const current = await (await fetch(`${baseURL}/api/config`)).json();
  mutate(current.config);
  const response = await fetch(`${baseURL}/api/config`, {
    method: 'PUT',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ config: current.config })
  });
  if (!response.ok) fail(`保存测试配置失败：${response.status} ${await response.text()}`);
}

async function demoEvent(baseURL, index) {
  await fetch(`${baseURL}/api/demo/event`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ index })
  });
}

async function waitCount(locator, expected, timeout = 6000) {
  const deadline = Date.now() + timeout;
  while (Date.now() < deadline) {
    if ((await locator.count()) === expected) return;
    await new Promise((resolve) => setTimeout(resolve, 120));
  }
  fail(`等待元素数量 ${expected} 超时，当前为 ${await locator.count()}`);
}

async function main() {
  await access(executable).catch(() => {
    fail(`未找到 ${executable}。请先运行 scripts/build.ps1 或 scripts/build.sh。`);
  });

  const workDir = await mkdtemp(path.join(tmpdir(), 'live-rechat-e2e-'));
  const screenshotDir = path.join(root, '.tmp-e2e', 'screenshots');
  const port = await freePort();
  const baseURL = `http://127.0.0.1:${port}`;
  const logs = [];
  const env = { ...process.env };
  for (const key of Object.keys(env)) {
    if (key.startsWith('LIVE_RECHAT_')) delete env[key];
  }
  const child = spawn(executable, [
    '--config', path.join(workDir, 'config.toml'),
    '--data-dir', path.join(workDir, 'data'),
    '--port', String(port),
    '--log', 'stdout'
  ], { cwd: root, env, windowsHide: true, stdio: ['ignore', 'pipe', 'pipe'] });
  child.stdout.on('data', (chunk) => logs.push(chunk.toString()));
  child.stderr.on('data', (chunk) => logs.push(chunk.toString()));

  let browser;
  let context;
  try {
    await waitForHealth(baseURL, child, logs);
    log(`程序已启动：${baseURL}`);

    browser = await chromium.launch({ headless: !headed });
    context = await browser.newContext({ viewport: { width: 1440, height: 1000 } });
    const page = await context.newPage();
    const browserErrors = [];
    page.on('pageerror', (error) => browserErrors.push(error.message));
    page.on('console', (message) => {
      if (message.type() === 'error') browserErrors.push(message.text());
    });

    await page.goto(baseURL, { waitUntil: 'networkidle' });
    if ((await page.title()) !== 'ReChat') fail(`页面标题应为 ReChat，实际为 ${await page.title()}`);
    await page.getByRole('heading', { name: '直播平台', level: 1 }).waitFor();

    const tabLabels = ['直播平台', '消息样式', '显示与互动', '设置'];
    const tabTexts = await page.getByRole('tab').allInnerTexts();
    for (const label of tabLabels) {
      if (!tabTexts.some((text) => text.includes(label))) fail(`缺少一级标签：${label}`);
    }
    const bodyText = await page.locator('body').innerText();
    for (const forbidden of ['输入层', '中间层', '消费层', '演示输入', '发送一条演示消息', 'osc-mock']) {
      if (bodyText.includes(forbidden)) fail(`配置页不应出现：${forbidden}`);
    }
    if (screenshots) {
      await mkdir(screenshotDir, { recursive: true });
      await page.screenshot({ path: path.join(screenshotDir, 'config-platforms.png') });
    }

    await page.getByRole('tab', { name: '消息样式' }).click();
    await page.getByRole('heading', { name: '消息样式', level: 1 }).waitFor();
    await page.locator('[data-slot="select-trigger"]').first().waitFor();
    const selectTexts = await page.locator('[data-slot="select-value"]').allInnerTexts();
    if (!selectTexts.some((text) => text.includes('全部平台'))) fail('消息样式页的平台筛选没有显示可读名称。');
    if (screenshots) await page.screenshot({ path: path.join(screenshotDir, 'config-styles.png'), fullPage: true });

    await page.getByRole('tab', { name: '显示与互动' }).click();
    await page.getByRole('tab', { name: 'VRChat 互动' }).click();
    await page.getByText('触发规则', { exact: true }).waitFor();
    await page.getByRole('button', { name: '添加规则' }).click();
    const ruleDialog = page.getByRole('dialog');
    await ruleDialog.waitFor();
    await ruleDialog.getByRole('group', { name: '消息类型' }).getByRole('button', { name: '弹幕', exact: true }).click();
    await ruleDialog.getByLabel('内容正则').waitFor();
    await ruleDialog.getByRole('group', { name: '平台' }).getByRole('button', { name: '哔哩哔哩' }).click();
    await ruleDialog.getByRole('group', { name: '平台' }).getByRole('button', { name: '快手' }).click();
    await ruleDialog.getByText('请至少选择一个平台。').waitFor();
    if (!(await ruleDialog.getByRole('button', { name: '保存', exact: true }).isDisabled())) {
      fail('未选择平台时不应允许保存 OSC 规则。');
    }
    await ruleDialog.locator('[data-slot="select-trigger"]').first().click();
    const styleSearch = page.getByLabel('搜索样式');
    await styleSearch.waitFor({ timeout: 5000 });
    await styleSearch.fill('没有这个样式');
    await page.getByText('没有匹配的样式').waitFor({ timeout: 5000 });
    await ruleDialog.locator('[data-slot="select-trigger"]').first().click();
    await page.keyboard.press('Escape');
    await ruleDialog.waitFor({ state: 'hidden' });
    const outputText = await page.locator('body').innerText();
    if (outputText.includes('模拟接收器') || outputText.includes('osc-mock')) {
      fail('VRChat 互动页不应出现模拟接收器提示。');
    }
    if (screenshots) await page.screenshot({ path: path.join(screenshotDir, 'config-output.png'), fullPage: true });

    await page.getByRole('tab', { name: 'Webhook 推送' }).click();
    await page.getByText('推送规则', { exact: true }).waitFor();
    await page.getByRole('button', { name: '添加规则' }).click();
    const webhookDialog = page.getByRole('dialog');
    await webhookDialog.waitFor();
    await webhookDialog.getByLabel('推送地址').waitFor();
    if (!(await webhookDialog.getByRole('button', { name: '保存', exact: true }).isDisabled())) {
      fail('未填写推送地址时不应允许保存 Webhook 规则。');
    }
    await webhookDialog.getByLabel('推送地址').fill('https://example.com/live-rechat');
    if (await webhookDialog.getByRole('button', { name: '保存', exact: true }).isDisabled()) {
      fail('填写推送地址后应允许保存 Webhook 规则。');
    }
    await webhookDialog.getByRole('button', { name: '取消' }).click();
    await webhookDialog.waitFor({ state: 'hidden' });
    if (screenshots) await page.screenshot({ path: path.join(screenshotDir, 'config-webhook.png'), fullPage: true });

    await fetch(`${baseURL}/api/demo/event`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ index: 0 })
    });

    const overlay = await context.newPage();
    overlay.on('pageerror', (error) => browserErrors.push(error.message));
    await overlay.goto(`${baseURL}/overlay`, { waitUntil: 'networkidle' });
    await overlay.getByText('这个界面很适合放在副屏').waitFor({ timeout: 5000 });
    const backgrounds = await overlay.evaluate(() => ({
      html: getComputedStyle(document.documentElement).backgroundColor,
      body: getComputedStyle(document.body).backgroundColor
    }));
    if (backgrounds.html !== 'rgba(0, 0, 0, 0)' || backgrounds.body !== 'rgba(0, 0, 0, 0)') {
      fail(`弹幕层背景不是透明的：${JSON.stringify(backgrounds)}`);
    }
    if (screenshots) await overlay.screenshot({ path: path.join(screenshotDir, 'overlay.png'), omitBackground: true });

    await putConfig(baseURL, (config) => {
      config.consumers.web.css_override = '.lr-chat-text { font-size: 30px; }';
    });
    await overlay.locator('#lr-css-override').waitFor({ state: 'attached', timeout: 5000 });
    const overriddenFont = await overlay.evaluate(() => {
      const element = document.querySelector('.lr-chat-text');
      return element ? getComputedStyle(element).fontSize : '';
    });
    if (overriddenFont !== '30px') fail(`CSS 覆写没有生效：${overriddenFont}`);

    const unsafeConfig = (await (await fetch(`${baseURL}/api/config`)).json()).config;
    unsafeConfig.consumers.web.css_override = '</style><script>alert(1)</script>';
    const unsafeResponse = await fetch(`${baseURL}/api/config`, {
      method: 'PUT',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ config: unsafeConfig })
    });
    if (unsafeResponse.status !== 400) {
      fail(`不安全的 CSS 覆写没有被拒绝：${unsafeResponse.status}`);
    }

    await putConfig(baseURL, (config) => {
      config.consumers.web.css_override = '';
    });
    await overlay.locator('#lr-css-override').waitFor({ state: 'detached', timeout: 5000 });

    await putConfig(baseURL, (config) => {
      config.consumers.web.highlight = {
        enabled: true,
        history: 20,
        rules: [{
          id: 'highlight-e2e', name: 'E2E 礼物', enabled: true,
          platforms: ['demo'], kind: 'gift', mapping_id: '',
          content_regex: '', min_amount: 0, max_amount: 0
        }]
      };
    });
    await overlay.locator('.lr-highlight-panel').waitFor({ timeout: 5000 });
    await demoEvent(baseURL, 1);
    await overlay.locator('.lr-highlight-card').first().waitFor({ timeout: 5000 });
    for (let i = 0; i < 5; i += 1) await demoEvent(baseURL, 1);
    await waitCount(overlay.locator('.lr-highlight-card'), 6);
    await overlay.reload({ waitUntil: 'networkidle' });
    await overlay.locator('.lr-highlight-panel').waitFor({ timeout: 5000 });
    await waitCount(overlay.locator('.lr-highlight-card'), 6);
    for (let i = 0; i < 20; i += 1) await demoEvent(baseURL, 1);
    await waitCount(overlay.locator('.lr-highlight-card'), 20);
    const stackOverflow = await overlay.evaluate(() => {
      const read = (selector) => {
        const element = document.querySelector(selector);
        return element ? {
          overflowY: getComputedStyle(element).overflowY,
          scrollHeight: element.scrollHeight,
          clientHeight: element.clientHeight
        } : null;
      };
      return { left: read('.lr-message-stack'), right: read('.lr-highlight-stack') };
    });
    for (const [side, stack] of Object.entries(stackOverflow)) {
      if (!stack || stack.overflowY !== 'auto' || stack.scrollHeight <= stack.clientHeight) {
        fail(`${side} 弹幕流没有出现可滚动的溢出区域：${JSON.stringify(stack)}`);
      }
    }
    if (screenshots) await overlay.screenshot({ path: path.join(screenshotDir, 'overlay-highlight.png'), omitBackground: true });

    await putConfig(baseURL, (config) => {
      config.consumers.web.highlight.enabled = false;
    });
    await overlay.locator('.lr-highlight-panel').waitFor({ state: 'detached', timeout: 5000 });
    if ((await overlay.locator('.lr-message-stack article').count()) === 0) {
      fail('关闭醒目消息区后左侧弹幕流不应消失。');
    }

    await page.getByRole('tab', { name: '显示与互动' }).click();
    await page.getByRole('tab', { name: '网页弹幕' }).click();
    await page.getByText('醒目消息', { exact: true }).first().waitFor();
    const cssOverrideBox = page.getByLabel('CSS 样式覆写');
    await cssOverrideBox.waitFor();
    if (screenshots) await page.screenshot({ path: path.join(screenshotDir, 'config-web-css.png'), fullPage: true });
    await cssOverrideBox.fill('.lr-chat-text { color: red }</style><script>alert(1)</script>');
    await page.getByRole('button', { name: '保存', exact: true }).click();
    await page.getByText('CSS 覆写包含不安全或不受支持的内容', { exact: false }).waitFor({ timeout: 5000 });
    await cssOverrideBox.fill('');
    await page.getByRole('tab', { name: '设置' }).click();
    await page.getByRole('heading', { name: '设置', level: 1 }).waitFor();
    await page.getByText('礼物列表', { exact: true }).first().waitFor();
    await page.getByText('日志级别', { exact: true }).waitFor();
    await page.getByRole('tab', { name: '连接设置' }).click();
    await page.getByText('证书（公钥）', { exact: true }).waitFor();
    await page.getByText('可信反向代理', { exact: true }).first().waitFor();
    await page.getByRole('tab', { name: '系统诊断' }).click();
    await page.getByText('系统诊断').last().waitFor();
    if (screenshots) await page.screenshot({ path: path.join(screenshotDir, 'config-settings.png'), fullPage: true });

    if (browserErrors.length > 0) {
      fail(`浏览器运行时报错：\n${browserErrors.join('\n')}`);
    }
    log('通过：配置页、标签结构、调试接口和透明弹幕层。');
    if (screenshots) log(`截图：${screenshotDir}`);
  } finally {
    await context?.close().catch(() => {});
    await browser?.close().catch(() => {});
    await stopProcess(child);
    if (!keep) {
      await rm(workDir, { recursive: true, force: true }).catch(() => {});
    } else {
      log(`保留临时目录：${workDir}`);
    }
  }
}

main().catch((error) => {
  console.error(`[e2e] 失败：${error.message}`);
  process.exit(1);
});
