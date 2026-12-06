package kuaishou

import (
	"encoding/json"
)

// companionPageHook installs a listener on the feed dispatcher inside the
// companion's own renderer. The native live core does not expose the feed as a
// Chromium WebSocket, so the CDP Network domain cannot see it. The companion
// renderer is already consuming the decoded SCFeedPush objects; subscribing to
// the same dispatcher keeps the injection path independent of the native log.
const companionPageHook = `(async () => {
  const existing = globalThis.__liveRechatFeedQueue;
  if (globalThis.__liveRechatFeedHooked && existing) {
    return { ok: true, feeds: existing.splice(0, existing.length) };
  }
  const mainScript = Array.from(document.scripts).find((script) => script.src.includes("/assets/main-")) || document.scripts[0];
  if (!mainScript || !mainScript.src) return { ok: false, error: "companion main module not found" };
  let mainText = "";
  try {
    mainText = await (await fetch(mainScript.src)).text();
  } catch (error) {
    return { ok: false, error: "cannot read companion main module: " + String(error) };
  }
  const match = mainText.match(/define-entry-[A-Za-z0-9_-]+\.js/);
  if (!match) return { ok: false, error: "companion feed module is not referenced" };
  const entryUrl = new URL(match[0], mainScript.src).href;
  let mod;
  try {
    mod = await import(entryUrl);
  } catch (error) {
    return { ok: false, error: "cannot load companion feed module: " + String(error) };
  }
  let liveClass = null;
  for (const value of Object.values(mod)) {
    if (typeof value !== "function") continue;
    let text = "";
    try {
      text = Function.prototype.toString.call(value);
    } catch (error) {
      continue;
    }
    if (text.includes('metaClassName="LiveModule"') && text.includes("SC_FEED_PUSH")) {
      liveClass = value;
      break;
    }
  }
  if (!liveClass) return { ok: false, error: "companion live module not found" };
  if (typeof mod.g !== "function") return { ok: false, error: "companion module resolver not found" };
  let live;
  try {
    live = mod.g(liveClass);
  } catch (error) {
    return { ok: false, error: "cannot resolve companion live module: " + String(error) };
  }
  const target = live && live.dispatcher && live.dispatcher[310];
  if (!target || typeof target.on !== "function") {
    return { ok: false, error: "companion feed dispatcher not found" };
  }
  const normalize = (value) => {
    if (value == null) return value;
    if (typeof value === "bigint") return value.toString();
    if (typeof value !== "object") return value;
    if (Array.isArray(value)) return value.map(normalize);
    if (typeof value.low === "number" && typeof value.high === "number") return String(value);
    if (ArrayBuffer.isView(value)) return Array.from(value);
    const out = {};
    for (const field of Object.keys(value)) {
      try {
        out[field] = normalize(value[field]);
      } catch (error) {
        out[field] = null;
      }
    }
    return out;
  };
  const queue = [];
  target.on((feed) => {
    try {
      queue.push(normalize(feed));
      if (queue.length > 200) queue.splice(0, queue.length - 200);
    } catch (error) {
      queue.push({ error: String((error && error.stack) || error) });
    }
  });
  globalThis.__liveRechatFeedQueue = queue;
  globalThis.__liveRechatFeedHooked = true;
  return { ok: true, feeds: queue.splice(0, queue.length) };
})()`

// companionInjectionExpression runs the renderer hook through the main
// process. The hook source is uploaded in small chunks first; Node's inspector
// rejects a single WebSocket message above roughly 4 KiB.
var companionInjectionExpression = `(async () => {
  const { webContents } = require("electron");
  const windows = webContents.getAllWebContents().filter((item) => !item.isDestroyed() && item.getType() === "window");
  const wc = windows.find((item) => (item.getURL() || "").includes("/main-window/")) ||
    windows.find((item) => (item.getTitle() || "").includes("快手直播伴侣")) || windows[0];
  if (!wc) return { ok: false, error: "companion window not found" };
  const pageHook = globalThis.__liveRechatPageHook;
  if (!pageHook) return { ok: false, error: "companion feed hook is not prepared" };
  try {
    if (!wc.debugger.isAttached()) wc.debugger.attach("1.3");
  } catch (error) {
    return { ok: false, error: "cannot attach to the companion window: " + String(error) };
  }
  let evaluated;
  try {
    evaluated = await wc.debugger.sendCommand("Runtime.evaluate", {
      expression: pageHook,
      awaitPromise: true,
      returnByValue: true,
      includeCommandLineAPI: true
    });
  } catch (error) {
    return { ok: false, error: "cannot run the companion feed hook: " + String(error) };
  }
  if (evaluated && evaluated.exceptionDetails) {
    return { ok: false, error: "companion feed hook failed: " + (evaluated.exceptionDetails.text || "unknown error") };
  }
  const value = evaluated && evaluated.result ? evaluated.result.value : null;
  if (!value || typeof value !== "object") {
    return { ok: false, error: "companion feed hook returned no data" };
  }
  return value;
})()`

const companionHookChunkSize = 1500

func companionHookSetupExpressions() []string {
	expressions := []string{`globalThis.__liveRechatPageHook = ""; true`}
	for start := 0; start < len(companionPageHook); start += companionHookChunkSize {
		end := start + companionHookChunkSize
		if end > len(companionPageHook) {
			end = len(companionPageHook)
		}
		chunk, err := json.Marshal(companionPageHook[start:end])
		if err != nil {
			continue
		}
		expressions = append(expressions, "globalThis.__liveRechatPageHook += "+string(chunk)+"; true")
	}
	return expressions
}
