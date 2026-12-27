import type {
  ApiErrorBody,
  AppConfig,
  ConfigResponse,
  DGLabPairing,
  DGLabRule,
  DGLabWaveformPreview,
  Diagnostics,
  Mapping,
  MappingBatchDeleteResponse,
  MappingBatchUpdateResponse,
  MappingDeleteResponse,
  MappingImportResponse,
  MappingListResponse,
  MappingStatsResponse,
  MappingUpdateResponse,
  OSCRule,
  OSCRuleValueType,
  QueueClearResponse,
  StateResponse,
  UndoResult,
  UpdateStatus,
  VTSRule,
  WebhookRule,
} from "./types";
import type { ConfigPatch } from "./config-patch";
import { t } from "./i18n";

export class ApiError extends Error {
  code: string;
  status: number;

  constructor(message: string, code = "request_failed", status = 0) {
    super(message);
    this.name = "ApiError";
    this.code = code;
    this.status = status;
  }
}

async function request<T>(path: string, init?: RequestInit): Promise<T> {
  const response = await fetch(path, {
    ...init,
    headers: {
      Accept: "application/json",
      ...(init?.body ? { "Content-Type": "application/json" } : {}),
      ...(init?.headers ?? {}),
    },
    cache: "no-store",
  });
  const text = await response.text();
  let payload: unknown = null;
  if (text) {
    try {
      payload = JSON.parse(text);
    } catch {
      payload = null;
    }
  }
  if (!response.ok) {
    const body = payload as ApiErrorBody | null;
    throw new ApiError(
      body?.error?.message ||
        t("api.requestFailed", { status: response.status }),
      body?.error?.code || "request_failed",
      response.status,
    );
  }
  return payload as T;
}

export const api = {
  state: () => request<StateResponse>("/api/state"),
  config: () => request<ConfigResponse>("/api/config"),
  patchConfig: (patch: ConfigPatch) =>
    request<{ ok: boolean; restart_required: string[]; config: AppConfig }>(
      "/api/config",
      {
        method: "PATCH",
        body: JSON.stringify({ config: patch }),
      },
    ),
  diagnostics: () => request<Diagnostics>("/api/diagnostics"),
  checkUpdate: () =>
    request<UpdateStatus>("/api/update/check", { method: "POST" }),
  mappings: (params: {
    platform?: string;
    kind?: string;
    q?: string;
    limit?: number;
    offset?: number;
  }) => {
    const query = new URLSearchParams();
    for (const [key, value] of Object.entries(params)) {
      if (value !== undefined && value !== "") query.set(key, String(value));
    }
    return request<MappingListResponse>(`/api/mappings?${query.toString()}`);
  },
  mappingStats: () => request<MappingStatsResponse>("/api/mappings/stats"),
  clearQueue: () =>
    request<QueueClearResponse>("/api/queue/clear", { method: "POST" }),
  updateMapping: (mapping: Mapping) =>
    request<MappingUpdateResponse>(
      `/api/mappings/${encodeURIComponent(mapping.id)}`,
      {
        method: "PATCH",
        body: JSON.stringify({
          name: mapping.name,
          color: mapping.color,
          text_template: mapping.text_template,
        }),
      },
    ),
  deleteMapping: (id: string) =>
    request<MappingDeleteResponse>(`/api/mappings/${encodeURIComponent(id)}`, {
      method: "DELETE",
    }),
  updateMappings: (ids: string[], patch: { name?: string; color?: string }) =>
    request<MappingBatchUpdateResponse>("/api/mappings", {
      method: "PATCH",
      body: JSON.stringify({ ids, ...patch }),
    }),
  deleteMappings: (ids: string[]) =>
    request<MappingBatchDeleteResponse>("/api/mappings", {
      method: "DELETE",
      body: JSON.stringify({ ids }),
    }),
  importMappings: (mappings: Mapping[]) =>
    request<MappingImportResponse>("/api/mappings/import", {
      method: "POST",
      body: JSON.stringify({ mappings }),
    }),
  undo: (token: string) =>
    request<UndoResult>("/api/undo", {
      method: "POST",
      body: JSON.stringify({ token }),
    }),
  restartSource: (id: string) =>
    request<unknown>(`/api/sources/${encodeURIComponent(id)}/restart`, {
      method: "POST",
    }),
  openKuaishouCompanion: () =>
    request<{ ok: boolean; executable: string; started: boolean }>(
      "/api/sources/kuaishou/companion/open",
      {
        method: "POST",
      },
    ),
  testOSC: (rule: OSCRule) =>
    request<{ ok: boolean }>("/api/consumers/osc/test", {
      method: "POST",
      body: JSON.stringify({ rule_id: rule.id }),
    }),
  oscParameters: () =>
    request<{
      ok: boolean;
      parameters: string[];
      parameter_types: Record<string, OSCRuleValueType>;
    }>("/api/consumers/osc/parameters", {
      method: "POST",
      body: JSON.stringify({}),
    }),
  connectVTS: () =>
    request<{ ok: boolean; verified: boolean; config: AppConfig }>(
      "/api/consumers/vts/connect",
      {
        method: "POST",
        body: JSON.stringify({}),
      },
    ),
  forgetVTS: () =>
    request<{ ok: boolean; config: AppConfig }>("/api/consumers/vts/forget", {
      method: "POST",
      body: JSON.stringify({}),
    }),
  refreshVTS: () =>
    request<{ ok: boolean }>("/api/consumers/vts/refresh", {
      method: "POST",
      body: JSON.stringify({}),
    }),
  testVTS: (rule: VTSRule) =>
    request<{ ok: boolean; sent: number }>("/api/consumers/vts/test", {
      method: "POST",
      body: JSON.stringify({ rule_id: rule.id }),
    }),
  dglabPairing: () => request<DGLabPairing>("/api/consumers/dglab/pairing"),
  refreshDGLab: () =>
    request<{ ok: boolean; clients: number }>("/api/consumers/dglab/refresh", {
      method: "POST",
    }),
  testDGLab: (rule: DGLabRule) =>
    request<{ ok: boolean }>("/api/consumers/dglab/test", {
      method: "POST",
      body: JSON.stringify({ rule_id: rule.id }),
    }),
  dglabWaveformPreview: (text: string) =>
    request<DGLabWaveformPreview>("/api/consumers/dglab/waveform/preview", {
      method: "POST",
      body: JSON.stringify({ text }),
    }),
  dglabBuiltinWaveformPreview: (waveform: string) =>
    request<DGLabWaveformPreview>("/api/consumers/dglab/waveform/preview", {
      method: "POST",
      body: JSON.stringify({ waveform }),
    }),
  testWebhook: (rule: WebhookRule) =>
    request<{ ok: boolean }>("/api/consumers/webhook/test", {
      method: "POST",
      body: JSON.stringify({ rule_id: rule.id }),
    }),
  refreshGiftCatalog: () =>
    request<{
      ok: boolean;
      platforms: string[];
      failures: { platform: string; message: string }[];
    }>("/api/gifts/refresh", {
      method: "POST",
    }),
  fixFirewall: () =>
    request<{ ok: boolean; port: number }>("/api/server/firewall/fix", {
      method: "POST",
    }),
  login: (platform: "bilibili" | "kuaishou" | "acfun") =>
    request<{ ok: boolean }>("/api/browser/login", {
      method: "POST",
      body: JSON.stringify({ platform }),
    }),
};
