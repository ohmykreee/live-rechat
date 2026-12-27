import { describe, expect, test } from "vitest";
import { configPatch } from "./config-patch";
import { CONFIG_SECRET_MARKER } from "./config-secrets";
import type { AppConfig } from "./types";

function sampleConfig(): AppConfig {
  return {
    middleware: {
      history_size: 100,
      persist_queue: false,
      reorder_window_ms: 0,
      persist_queue_fsync_ms: 1000,
    },
    sources: {
      bilibili: {
        cookie: CONFIG_SECRET_MARKER,
        identity_code: CONFIG_SECRET_MARKER,
      },
      kuaishou: { relay_token: CONFIG_SECRET_MARKER },
      youtube: { target: "old-video", api_key: CONFIG_SECRET_MARKER },
      twitch: {
        client_secret: CONFIG_SECRET_MARKER,
        access_token: CONFIG_SECRET_MARKER,
        refresh_token: CONFIG_SECRET_MARKER,
      },
    },
    consumers: {
      web: {
        filters: {
          bilibili: { message: true, gift: true },
          kuaishou: { message: true, gift: false },
        },
      },
      vts: { authentication_token: CONFIG_SECRET_MARKER },
      webhook: {
        rules: [
          { id: "one", name: "One" },
          { id: "two", name: "Two" },
        ],
      },
    },
  } as unknown as AppConfig;
}

describe("configPatch", () => {
  test("omits unchanged credential markers", () => {
    const before = sampleConfig();
    const after = structuredClone(before);
    after.middleware.history_size = 200;

    const patch = configPatch(before, after);
    expect(patch).toEqual({ middleware: { history_size: 200 } });
    expect(JSON.stringify(patch)).not.toContain(CONFIG_SECRET_MARKER);
  });

  test("sends only replacements, removals, and editable credentials", () => {
    const before = sampleConfig();
    const after = structuredClone(before);
    after.sources.youtube.api_key = "replacement-key";
    after.sources.twitch.access_token = "";
    after.sources.bilibili.identity_code = "new-identity-code";

    expect(configPatch(before, after)).toEqual({
      sources: {
        bilibili: { identity_code: "new-identity-code" },
        youtube: { api_key: "replacement-key" },
        twitch: { access_token: "" },
      },
    });
  });

  test("replaces a changed array as a whole", () => {
    const before = sampleConfig();
    const after = structuredClone(before);
    after.consumers.webhook.rules[0].name = "Changed";

    expect(configPatch(before, after)).toEqual({
      consumers: {
        webhook: {
          rules: [
            { id: "one", name: "Changed" },
            { id: "two", name: "Two" },
          ],
        },
      },
    });
  });

  test("omits a rule list when only object key order changed", () => {
    const before = sampleConfig();
    const after = structuredClone(before);
    const { name, ...rest } = after.consumers.webhook.rules[0];
    after.consumers.webhook.rules[0] = { name, ...rest };
    after.middleware.history_size = 200;

    expect(configPatch(before, after)).toEqual({
      middleware: { history_size: 200 },
    });
  });

  test("removes deleted object members with null", () => {
    const before = sampleConfig();
    const after = structuredClone(before);
    delete after.consumers.web.filters.bilibili;

    expect(configPatch(before, after)).toEqual({
      consumers: { web: { filters: { bilibili: null } } },
    });
  });

  test("returns an empty patch when nothing changed", () => {
    const before = sampleConfig();
    expect(configPatch(before, structuredClone(before))).toEqual({});
  });
});
