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
      fail(`process exited early (${child.exitCode}):\n${logs.join('')}`);
    }
    try {
      const response = await fetch(`${baseURL}/api/health`);
      if (response.ok) return;
    } catch {
      // The server may still be starting.
    }
    await new Promise((resolve) => setTimeout(resolve, 150));
  }
  fail(`timed out waiting for the process to start:\n${logs.join('')}`);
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
  if (!response.ok) fail(`failed to save test config: ${response.status} ${await response.text()}`);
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
  fail(`timed out waiting for element count ${expected}, current count ${await locator.count()}`);
}

async function main() {
  await access(executable).catch(() => {
    fail(`${executable} not found. Run scripts/build.ps1 or scripts/build.sh first.`);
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
    log(`process started: ${baseURL}`);

    // The console follows the saved language; pin it so selectors stay stable
    // regardless of the system locale of the test machine.
    await putConfig(baseURL, (current) => {
      current.app.language = 'zh-Hans';
    });

    browser = await chromium.launch({ headless: !headed });
    context = await browser.newContext({ viewport: { width: 1440, height: 1000 } });
    const page = await context.newPage();
    const browserErrors = [];
    page.on('pageerror', (error) => browserErrors.push(error.message));
    page.on('console', (message) => {
      if (message.type() === 'error') browserErrors.push(message.text());
    });

    await page.route('https://sponsor.kre3.net/list/rechat/index.json', (route) =>
      route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: JSON.stringify({
          diamond: [
            { name: 'Kre3 Sponsor', avatar: '', description: '', url: 'https://example.com/kre3' },
            { name: 'E2E Sponsor', avatar: '', description: 'Kre3 fixture', url: 'https://example.com/sponsor' }
          ],
          platinum: [],
          gold: []
        })
      })
    );
    await page.route('https://raw.githubusercontent.com/ohmykreee/live-rechat/main/docs/sponsor/sponsor.json', (route) =>
      route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: JSON.stringify({
          diamond: [
            { name: 'Zed Studio', avatar: '', description: '', url: 'https://example.com/zed' },
            { name: 'E2E Sponsor', avatar: '', description: 'Sponsor fixture', url: 'https://example.com/sponsor' },
            { name: '张三工作室', avatar: '', description: '', url: '' },
            { name: 'あい', avatar: '', description: '', url: '' }
          ],
          platinum: [],
          gold: []
        })
      })
    );

    await page.goto(baseURL, { waitUntil: 'networkidle' });
    if ((await page.title()) !== 'ReChat') fail(`page title should be ReChat, got ${await page.title()}`);
    await page.getByRole('heading', { name: '总览', level: 1 }).waitFor();

    const tabLabels = ['总览', '直播平台', '消息样式', '显示与互动', '设置'];
    const tabTexts = await page.getByRole('tab').allInnerTexts();
    for (const label of tabLabels) {
      if (!tabTexts.some((text) => text.includes(label))) fail(`missing top-level tab: ${label}`);
    }
    await page.getByText('系统总览', { exact: true }).waitFor();
    await page.getByText('赞助与推广', { exact: true }).waitFor();
    await page.getByText('E2E Sponsor', { exact: true }).waitFor();
    const sponsorLink = page.getByRole('link', { name: /E2E Sponsor/ });
    if ((await sponsorLink.getAttribute('href')) !== 'https://example.com/sponsor') {
      fail('sponsor link has the wrong href.');
    }
    if ((await sponsorLink.getAttribute('target')) !== '_blank') {
      fail('sponsor link should open in a new tab.');
    }
    const diamondTier = page.locator('section').filter({ hasText: '钻石赞助' });
    const sponsorNames = await diamondTier
      .locator('a')
      .evaluateAll((links) => links.map((link) => link.querySelector('p')?.textContent?.trim() ?? ''));
    const expectedSponsorNames = ['あい', 'E2E Sponsor', 'Kre3 Sponsor', 'Zed Studio', '张三工作室'];
    if (sponsorNames.join('|') !== expectedSponsorNames.join('|')) {
      fail('sponsor entries should be sorted by name initial.');
    }
    const styleCounts = await page.getByText(/^\d+ 条$/).count();
    if (styleCounts !== 6) fail(`overview should show six message style counts, got ${styleCounts}`);
    if ((await page.getByText('铂金赞助', { exact: true }).count()) > 0) {
      fail('an empty sponsor tier should be hidden.');
    }
    const bodyText = await page.locator('body').innerText();
    for (const forbidden of ['输入层', '中间层', '消费层', '演示输入', '发送一条演示消息', 'osc-mock']) {
      if (bodyText.includes(forbidden)) fail(`config page should not show: ${forbidden}`);
    }
    if (screenshots) {
      await mkdir(screenshotDir, { recursive: true });
      await page.screenshot({ path: path.join(screenshotDir, 'config-overview.png'), fullPage: true });
    }

    await page.getByRole('tab', { name: '直播平台' }).click();
    await page.getByRole('heading', { name: '直播平台', level: 1 }).waitFor();
    if (screenshots) {
      await page.screenshot({ path: path.join(screenshotDir, 'config-platforms.png') });
    }

    await page.getByRole('tab', { name: '消息样式' }).click();
    await page.getByRole('heading', { name: '消息样式', level: 1 }).waitFor();
    await page.locator('[data-slot="select-trigger"]').first().waitFor();
    const selectTexts = await page.locator('[data-slot="select-value"]').allInnerTexts();
    if (!selectTexts.some((text) => text.includes('全部平台'))) fail('the platform filter on the style page shows no readable name.');
    if (screenshots) await page.screenshot({ path: path.join(screenshotDir, 'config-styles.png'), fullPage: true });

    await page.getByRole('tab', { name: '显示与互动' }).click();
    await page.getByRole('tab', { name: 'VRChat 互动' }).click();
    await page.getByText('触发规则', { exact: true }).waitFor();
    await page.getByRole('button', { name: '添加规则' }).click();
    const ruleDialog = page.getByRole('dialog');
    await ruleDialog.waitFor();
    await ruleDialog.getByRole('group', { name: '消息类型' }).getByRole('button', { name: '弹幕', exact: true }).click();
    await ruleDialog.getByLabel('内容正则').waitFor();
    for (const platform of ['哔哩哔哩', '快手', 'AcFun', 'YouTube', 'Twitch']) {
      await ruleDialog.getByRole('group', { name: '平台' }).getByRole('button', { name: platform, exact: true }).click();
    }
    await ruleDialog.getByText('至少选择一个平台。').waitFor();
    if (!(await ruleDialog.getByRole('button', { name: '保存', exact: true }).isDisabled())) {
      fail('saving an OSC rule without a platform should be disabled.');
    }
    await ruleDialog.locator('[data-slot="select-trigger"]').first().click();
    const styleSearch = page.getByLabel('搜索样式');
    await styleSearch.waitFor({ timeout: 5000 });
    await styleSearch.fill('没有这个样式');
    await page.getByText('没有匹配的样式').waitFor({ timeout: 5000 });
    await ruleDialog.locator('[data-slot="select-trigger"]').first().click();

    // Toasts are raised while the dialog stays open, so they must paint above
    // the dialog overlay instead of being dimmed and blurred behind it.
    await ruleDialog.getByRole('group', { name: '平台' }).getByRole('button', { name: '哔哩哔哩', exact: true }).click();
    await ruleDialog.getByRole('group', { name: '消息类型' }).getByRole('button', { name: '礼物打赏', exact: true }).click();
    await ruleDialog.getByLabel('参数名称').fill('a b');
    await ruleDialog.getByRole('button', { name: '保存', exact: true }).click();
    const validationToast = page.locator('[data-slot="toast"]').first();
    await validationToast.waitFor();
    const toastLayering = await page.evaluate(() => {
      const toast = document.querySelector('[data-slot="toast"]');
      const overlay = document.querySelector('[data-slot="dialog-overlay"]');
      const rect = toast.getBoundingClientRect();
      const hit = document.elementFromPoint(rect.x + rect.width / 2, rect.y + rect.height / 2);
      return {
        toastZ: Number(getComputedStyle(toast.parentElement).zIndex),
        overlayZ: Number(getComputedStyle(overlay).zIndex),
        onTop: Boolean(hit && toast.contains(hit))
      };
    });
    if (!(toastLayering.toastZ > toastLayering.overlayZ) || !toastLayering.onTop) {
      fail('a toast raised inside a dialog should stay above the dialog overlay.');
    }

    await page.keyboard.press('Escape');
    await ruleDialog.waitFor({ state: 'hidden' });
    const outputText = await page.locator('body').innerText();
    if (outputText.includes('模拟接收器') || outputText.includes('osc-mock')) {
      fail('the VRChat interaction page should not show the mock receiver hint.');
    }
    if (screenshots) await page.screenshot({ path: path.join(screenshotDir, 'config-output.png'), fullPage: true });

    await page.getByRole('tab', { name: 'Webhook 推送' }).click();
    await page.getByText('推送规则', { exact: true }).waitFor();
    await page.getByRole('button', { name: '添加规则' }).click();
    const webhookDialog = page.getByRole('dialog');
    await webhookDialog.waitFor();
    await webhookDialog.getByLabel('推送地址').waitFor();
    if (!(await webhookDialog.getByRole('button', { name: '保存', exact: true }).isDisabled())) {
      fail('saving a Webhook rule without a push URL should be disabled.');
    }
    await webhookDialog.getByLabel('推送地址').fill('https://example.com/live-rechat');
    if (await webhookDialog.getByRole('button', { name: '保存', exact: true }).isDisabled()) {
      fail('saving a Webhook rule should be enabled after filling in the push URL.');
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
    const overlayPaths = new Set();
    const overlaySockets = [];
    overlay.on('request', (request) => {
      const url = new URL(request.url());
      if (url.origin === new URL(baseURL).origin) overlayPaths.add(url.pathname);
    });
    overlay.on('websocket', (socket) => overlaySockets.push(new URL(socket.url()).pathname));
    await overlay.goto(`${baseURL}/overlay`, { waitUntil: 'networkidle' });
    await overlay.getByText('这个界面很适合放在副屏').waitFor({ timeout: 5000 });
    const overlayClock = ((await overlay.locator('.lr-chat-time').first().textContent()) ?? '').trim();
    if (!/^([01]\d|2[0-3]):[0-5]\d$/.test(overlayClock)) {
      fail(`overlay message time is not 24-hour HH:mm: ${overlayClock}`);
    }
    const strayOverlayPaths = [...overlayPaths].filter((path) => path !== '/overlay' && !path.startsWith('/overlay/'));
    if (strayOverlayPaths.length > 0) {
      fail(`overlay requested resources outside /overlay: ${strayOverlayPaths.join(', ')}`);
    }
    if (!overlaySockets.includes('/overlay/ws')) {
      fail(`overlay did not connect to /overlay/ws: ${overlaySockets.join(', ')}`);
    }
    const backgrounds = await overlay.evaluate(() => ({
      html: getComputedStyle(document.documentElement).backgroundColor,
      body: getComputedStyle(document.body).backgroundColor
    }));
    if (backgrounds.html !== 'rgba(0, 0, 0, 0)' || backgrounds.body !== 'rgba(0, 0, 0, 0)') {
      fail(`overlay background is not transparent: ${JSON.stringify(backgrounds)}`);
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
    if (overriddenFont !== '30px') fail(`CSS override had no effect: ${overriddenFont}`);

    const unsafeConfig = (await (await fetch(`${baseURL}/api/config`)).json()).config;
    unsafeConfig.consumers.web.css_override = '</style><script>alert(1)</script>';
    const unsafeResponse = await fetch(`${baseURL}/api/config`, {
      method: 'PUT',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ config: unsafeConfig })
    });
    if (unsafeResponse.status !== 400) {
      fail(`unsafe CSS override was not rejected: ${unsafeResponse.status}`);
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
          id: 'highlight-e2e', name: 'E2E Gift', enabled: true,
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
        fail(`${side} message stream has no scrollable overflow: ${JSON.stringify(stack)}`);
      }
    }
    if (screenshots) await overlay.screenshot({ path: path.join(screenshotDir, 'overlay-highlight.png'), omitBackground: true });

    // Link query parameters are read once and never saved: hide_highlight
    // hides the panel even while the highlight area is enabled, hide_present
    // hides the presence bar and show_info adds the software info bar.
    await overlay.goto(`${baseURL}/overlay?hide_highlight=1&hide_present=1&show_info=1`, { waitUntil: 'networkidle' });
    await overlay.locator('.lr-info-bar').waitFor({ timeout: 5000 });
    if ((await overlay.locator('.lr-highlight-panel').count()) !== 0) {
      fail('hide_highlight should hide the highlight panel.');
    }
    if ((await overlay.locator('.lr-present-bar').count()) !== 0) {
      fail('hide_present should hide the present bar.');
    }
    if ((await overlay.locator('.lr-message-stack article').count()) === 0) {
      fail('hide_highlight should keep the left message stream.');
    }
    const infoText = ((await overlay.locator('.lr-info-bar').textContent()) ?? '').replace(/\s+/g, ' ').trim();
    if (!infoText.includes('powered by ReChat') || !infoText.includes('github.com/ohmykreee/live-rechat')) {
      fail(`software info bar is missing text: ${infoText}`);
    }
    if ((await overlay.locator('.lr-info-link').getAttribute('href')) !== 'https://github.com/ohmykreee/live-rechat') {
      fail('software info bar should link to the project repository.');
    }
    if (screenshots) await overlay.screenshot({ path: path.join(screenshotDir, 'overlay-info.png'), omitBackground: true });
    await overlay.goto(`${baseURL}/overlay`, { waitUntil: 'networkidle' });
    await overlay.locator('.lr-highlight-panel').waitFor({ timeout: 5000 });
    if ((await overlay.locator('.lr-info-bar').count()) !== 0) {
      fail('the software info bar should only show with show_info.');
    }

    await putConfig(baseURL, (config) => {
      config.consumers.web.highlight.enabled = false;
    });
    await overlay.locator('.lr-highlight-panel').waitFor({ state: 'detached', timeout: 5000 });
    if ((await overlay.locator('.lr-message-stack article').count()) === 0) {
      fail('the left message stream should not disappear when the highlight panel is off.');
    }

    await page.getByRole('tab', { name: '消息样式' }).click();
    await page.getByRole('button', { name: '清空', exact: true }).click();
    await page.getByText('已清空', { exact: false }).first().waitFor({ timeout: 5000 });
    await waitCount(overlay.locator('.lr-message-stack article'), 0);

    await page.getByRole('tab', { name: '显示与互动' }).click();
    await page.getByRole('tab', { name: '网页弹幕' }).click();
    await page.getByText('醒目消息', { exact: true }).first().waitFor();
    const cssOverrideBox = page.getByLabel('自定义 CSS');
    await cssOverrideBox.waitFor();
    // Link options only rebuild the address; they are never stored.
    const hideHighlightPill = page.getByRole('button', { name: '隐藏醒目消息区' });
    const hidePresentPill = page.getByRole('button', { name: '隐藏在场名单' });
    const showInfoPill = page.getByRole('button', { name: '显示软件信息' });
    await hideHighlightPill.click();
    await page.getByText('hide_highlight=1', { exact: false }).waitFor({ timeout: 5000 });
    if ((await hideHighlightPill.getAttribute('aria-pressed')) !== 'true') {
      fail('the hide highlighted pill should report its pressed state.');
    }
    await hidePresentPill.click();
    await page.getByText('hide_highlight=1&hide_present=1', { exact: false }).waitFor({ timeout: 5000 });
    await showInfoPill.click();
    await page.getByText('hide_highlight=1&hide_present=1&show_info=1', { exact: false }).waitFor({ timeout: 5000 });
    if (screenshots) await page.screenshot({ path: path.join(screenshotDir, 'config-web-link.png'), fullPage: true });
    if (screenshots) await page.screenshot({ path: path.join(screenshotDir, 'config-web-css.png'), fullPage: true });
    await cssOverrideBox.fill('.lr-chat-text { color: red }</style><script>alert(1)</script>');
    await page.getByRole('button', { name: '保存', exact: true }).click();
    await page.getByText('CSS 含不安全或不支持的内容', { exact: false }).waitFor({ timeout: 5000 });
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

    // The language pills show each language in its own name and switch the
    // console immediately without saving.
    await page.getByRole('tab', { name: '运行设置' }).click();
    await page.getByRole('tablist', { name: '界面语言' }).getByRole('tab', { name: 'English' }).click();
    await page.getByRole('heading', { name: 'Settings', level: 1 }).waitFor();
    await page.getByRole('tablist', { name: 'Interface language' }).getByRole('tab', { name: '简体中文' }).click();
    await page.getByRole('heading', { name: '设置', level: 1 }).waitFor();

    if (screenshots) await page.screenshot({ path: path.join(screenshotDir, 'config-settings.png'), fullPage: true });

    if (browserErrors.length > 0) {
      fail(`browser runtime error:\n${browserErrors.join('\n')}`);
    }
    log('passed: config page, tab structure, debug endpoints, and transparent overlay.');
    if (screenshots) log(`screenshots: ${screenshotDir}`);
  } finally {
    await context?.close().catch(() => {});
    await browser?.close().catch(() => {});
    await stopProcess(child);
    if (!keep) {
      await rm(workDir, { recursive: true, force: true }).catch(() => {});
    } else {
      log(`kept temporary directory: ${workDir}`);
    }
  }
}

main().catch((error) => {
  console.error(`[e2e] failed: ${error.message}`);
  process.exit(1);
});
