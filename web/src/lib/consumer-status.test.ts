import { describe, expect, test } from "vitest";
import { consumerWarning } from "./consumer-status";
import type { StateResponse } from "./types";

function state(
  overrides: {
    osc?: Partial<StateResponse["osc"]>;
    vts?: Partial<StateResponse["vts"]>;
    dglab?: Partial<StateResponse["dglab"]>;
    webhook?: Partial<StateResponse["webhook"]>;
    web?: Partial<StateResponse["web"]>;
  } = {},
): StateResponse {
  return {
    web: {
      enabled: true,
      clients: 0,
      messages: 0,
      accepted: 0,
      present: 0,
      ...overrides.web,
    },
    osc: {
      enabled: true,
      target: "127.0.0.1:9000",
      rules: 0,
      parameters: [],
      parameter_types: {},
      sent: 0,
      ...overrides.osc,
    },
    vts: {
      enabled: true,
      verified: true,
      connected: true,
      connection: "connected",
      target: "127.0.0.1:8001",
      rules: 0,
      hotkeys: [],
      parameters: [],
      model_loaded: false,
      model_name: "",
      model_id: "",
      vtube_studio_version: "",
      sent: 0,
      missed: 0,
      dropped: 0,
      failed: 0,
      queued: 0,
      ...overrides.vts,
    },
    dglab: {
      enabled: true,
      rules: 0,
      paired: 0,
      devices: [],
      sent: 0,
      missed: 0,
      ...overrides.dglab,
    },
    webhook: {
      enabled: true,
      rules: 0,
      queued: 0,
      delivered: 0,
      failed: 0,
      dropped: 0,
      ...overrides.webhook,
    },
  } as StateResponse;
}

describe("consumerWarning", () => {
  test("returns false without a live state", () => {
    expect(consumerWarning(null, "vts")).toBe(false);
  });

  test("ignores disabled consumers with old error counters", () => {
    expect(
      consumerWarning(
        state({
          vts: {
            enabled: false,
            connection: "disabled",
            dropped: 3,
            missed: 2,
            failed: 1,
            last_error: "old",
          },
          dglab: { enabled: false, missed: 4, last_error: "old" },
          webhook: { enabled: false, dropped: 5, failed: 2, last_error: "old" },
          osc: { enabled: false, last_error: "old" },
        }),
        "vts",
      ),
    ).toBe(false);
  });

  test("marks VTS warnings for connection problems and event counters", () => {
    expect(
      consumerWarning(
        state({ vts: { connected: false, connection: "retrying" } }),
        "vts",
      ),
    ).toBe(true);
    expect(
      consumerWarning(
        state({ vts: { connected: false, connection: "unverified" } }),
        "vts",
      ),
    ).toBe(true);
    expect(
      consumerWarning(
        state({ vts: { connection: "connecting", connected: false } }),
        "vts",
      ),
    ).toBe(false);
    expect(consumerWarning(state({ vts: { dropped: 1 } }), "vts")).toBe(true);
    expect(consumerWarning(state({ vts: { missed: 1 } }), "vts")).toBe(true);
    expect(consumerWarning(state({ vts: { failed: 1 } }), "vts")).toBe(true);
    expect(
      consumerWarning(state({ vts: { last_error: "failed" } }), "vts"),
    ).toBe(true);
    expect(consumerWarning(state(), "vts")).toBe(false);
  });

  test("marks DGLab warnings for missed or failed events", () => {
    expect(consumerWarning(state({ dglab: { missed: 1 } }), "dglab")).toBe(
      true,
    );
    expect(
      consumerWarning(state({ dglab: { last_error: "no device" } }), "dglab"),
    ).toBe(true);
    expect(consumerWarning(state(), "dglab")).toBe(false);
  });

  test("marks Webhook warnings for dropped or failed deliveries", () => {
    expect(consumerWarning(state({ webhook: { dropped: 1 } }), "webhook")).toBe(
      true,
    );
    expect(consumerWarning(state({ webhook: { failed: 1 } }), "webhook")).toBe(
      true,
    );
    expect(
      consumerWarning(state({ webhook: { last_error: "failed" } }), "webhook"),
    ).toBe(true);
    expect(consumerWarning(state(), "webhook")).toBe(false);
  });

  test("marks OSC warnings from its latest send error", () => {
    expect(
      consumerWarning(state({ osc: { last_error: "send failed" } }), "osc"),
    ).toBe(true);
    expect(consumerWarning(state(), "osc")).toBe(false);
  });

  test("never marks the web overlay as a connection warning", () => {
    expect(
      consumerWarning(state({ web: { accepted: 0, clients: 0 } }), "web"),
    ).toBe(false);
  });
});
