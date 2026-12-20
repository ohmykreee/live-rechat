import type { AppConfig, StateResponse } from "./types";

export type ConsumerKey = keyof AppConfig["consumers"];

// A consumer needs attention when it is enabled but cannot reach its target,
// or when it has skipped, dropped, or failed events. Disabled consumers keep
// their neutral state so old counters do not look like a live problem.
export function consumerWarning(
  state: StateResponse | null,
  id: ConsumerKey,
): boolean {
  if (!state) return false;
  switch (id) {
    case "web":
      return false;
    case "osc": {
      const status = state.osc;
      return status.enabled && Boolean(status.last_error);
    }
    case "vts": {
      const status = state.vts;
      return (
        status.enabled &&
        (status.connection === "retrying" ||
          status.connection === "unverified" ||
          status.missed > 0 ||
          status.dropped > 0 ||
          status.failed > 0 ||
          Boolean(status.last_error))
      );
    }
    case "dglab": {
      const status = state.dglab;
      return (
        status.enabled && (status.missed > 0 || Boolean(status.last_error))
      );
    }
    case "webhook": {
      const status = state.webhook;
      return (
        status.enabled &&
        (status.dropped > 0 || status.failed > 0 || Boolean(status.last_error))
      );
    }
  }
}
