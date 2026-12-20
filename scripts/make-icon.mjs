#!/usr/bin/env node
// Regenerates the PNG/ICO app icon assets, the VTube Studio plugin icon and the
// README icon from assets/icon.svg.
// Requires the Playwright Chromium installed for the web workspace.
import { readFile, writeFile } from 'node:fs/promises';
import { createRequire } from 'node:module';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const requireFromWeb = createRequire(new URL('../web/package.json', import.meta.url));
const { chromium } = requireFromWeb('playwright');
const root = path.resolve(fileURLToPath(new URL('..', import.meta.url)));
const svg = await readFile(path.join(root, 'assets', 'icon.svg'), 'utf8');
const sizes = [16, 24, 32, 48, 64, 128, 256];

const browser = await chromium.launch({ headless: true });
const page = await browser.newPage({ viewport: { width: 512, height: 512 }, deviceScaleFactor: 1 });
await page.setContent(
  `<!doctype html><style>html,body{margin:0;width:100%;height:100%;background:transparent;overflow:hidden}svg{display:block;width:100%;height:100%}</style>${svg}`
);

const pngs = new Map();
for (const size of sizes) {
  await page.setViewportSize({ width: size, height: size });
  const shot = await page.screenshot({ type: 'png', omitBackground: true });
  pngs.set(size, shot);
  if (size === 256) await writeFile(path.join(root, 'assets', 'icon.png'), shot);
}
await writeFile(path.join(root, 'assets', 'vts-plugin-icon.png'), pngs.get(128));

// README icon: rounded white tile with the artwork inset so it keeps a margin.
// Playwright screenshots only cover PNG/JPEG, so the WebP is encoded through the
// DevTools protocol.
const readme = await browser.newPage({ viewport: { width: 512, height: 512 }, deviceScaleFactor: 1 });
await readme.setContent(
  `<!doctype html><style>html,body{margin:0;width:100%;height:100%;background:transparent;overflow:hidden}#tile{display:flex;align-items:center;justify-content:center;width:100%;height:100%;background:#fff;border-radius:20%}svg{display:block;width:83%;height:83%}</style><div id="tile">${svg}</div>`
);
const cdp = await readme.context().newCDPSession(readme);
await cdp.send('Emulation.setDefaultBackgroundColorOverride', { color: { r: 0, g: 0, b: 0, a: 0 } });
const { data: webp } = await cdp.send('Page.captureScreenshot', { format: 'webp', quality: 100 });
await writeFile(path.join(root, 'assets', 'icon-readme.webp'), Buffer.from(webp, 'base64'));
await browser.close();

const header = Buffer.alloc(6);
header.writeUInt16LE(0, 0);
header.writeUInt16LE(1, 2);
header.writeUInt16LE(sizes.length, 4);
const entries = [];
let offset = 6 + 16 * sizes.length;
for (const size of sizes) {
  const data = pngs.get(size);
  const entry = Buffer.alloc(16);
  entry.writeUInt8(size >= 256 ? 0 : size, 0);
  entry.writeUInt8(size >= 256 ? 0 : size, 1);
  entry.writeUInt8(0, 2);
  entry.writeUInt8(0, 3);
  entry.writeUInt16LE(1, 4);
  entry.writeUInt16LE(32, 6);
  entry.writeUInt32LE(data.length, 8);
  entry.writeUInt32LE(offset, 12);
  entries.push(entry);
  offset += data.length;
}
await writeFile(
  path.join(root, 'assets', 'app.ico'),
  Buffer.concat([header, ...entries, ...sizes.map((size) => pngs.get(size))])
);
console.log(
  `Generated assets/icon.png, assets/app.ico (${sizes.join(', ')} px), assets/vts-plugin-icon.png (128 px) and assets/icon-readme.webp`
);
