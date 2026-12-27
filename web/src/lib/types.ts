export type Kind =
  "message" | "paid_top" | "gift" | "interaction" | "membership" | "enter";
export type ThemePreference = "auto" | "light" | "dark";
export type Language = "zh-Hans" | "zh-Hant" | "ja" | "en";
export type Platform =
  "bilibili" | "kuaishou" | "acfun" | "youtube" | "twitch" | "demo";
export type OSCRuleValueType = "bool" | "int" | "float";
export type LogLevel = "debug" | "info" | "warn" | "error";

export interface AppConfig {
  // The configuration API returns stored credentials only as the presence
  // marker "configured" (or ""), never as their real values.
  schema_version: number;
  app: {
    theme: ThemePreference;
    language: Language;
    loglevel: LogLevel;
    log_output: "stdout" | "file";
    log_dir: string;
    log_max_mb: number;
  };
  server: {
    host: string;
    port: number;
    https: boolean;
    tls_cert_pem: string;
    tls_key_pem: string;
    tls_cert_file: string;
    tls_key_file: string;
    trusted_proxies: string;
    // Avatar concurrency and the overlay WebSocket client limit are edited in
    // config.toml only and need a restart; the console just round-trips them.
    avatar_concurrency: number;
  };
  storage: { data_dir: string; database_path: string };
  sources: {
    bilibili: {
      enabled: boolean;
      method: "web" | "official";
      room_id: string;
      cookie: string;
      identity_code: string;
      app_id: string;
      sign_url: string;
      user_agent?: string;
    };
    kuaishou: {
      enabled: boolean;
      method: "web" | "companion" | "relay";
      executable: string;
      inject: boolean;
      room: string;
      cookie: string;
      relay_url: string;
      relay_token: string;
    };
    acfun: {
      enabled: boolean;
      method: "anonymous" | "login";
      room: string;
      cookie: string;
    };
    youtube: {
      enabled: boolean;
      method: "official" | "web";
      target: string;
      api_key: string;
      poll_interval_ms: number;
    };
    twitch: {
      enabled: boolean;
      method: "eventsub" | "irc";
      channel: string;
      client_id: string;
      client_secret: string;
      access_token: string;
      refresh_token: string;
    };
    demo: { enabled: boolean; interval_seconds: number };
  };
  middleware: {
    reorder_window_ms: number;
    history_size: number;
    // Disk queue settings are edited in config.toml or with startup options; the
    // console only reads and saves them back so a save never turns the feature off.
    persist_queue: boolean;
    persist_queue_fsync_ms: number;
  };
  consumers: {
    web: {
      enabled: boolean;
      theme: ThemePreference;
      max_messages: number;
      ws_client_limit: number;
      show_present: boolean;
      present_ttl_seconds: number;
      present_limit: number;
      font_size: number;
      animation: boolean;
      compact: boolean;
      filters: Record<string, Record<Kind, boolean>>;
      highlight: WebHighlightConfig;
      css_override: string;
    };
    osc: {
      enabled: boolean;
      host: string;
      port: number;
      address_prefix: string;
      rules: OSCRule[];
    };
    vts: VTSConfig;
    dglab: DGLabConfig;
    webhook: WebhookConfig;
  };
  browser: {
    executable: string;
    login_timeout_ms: number;
    debug_port: number;
  };
}

export interface WebHighlightConfig {
  enabled: boolean;
  history: number;
  rules: WebHighlightRule[];
}

export interface WebHighlightRule {
  id: string;
  name: string;
  enabled: boolean;
  platforms: string[];
  kind: string;
  mapping_id: string;
  mapping_name: string;
  content_regex: string;
  min_amount: number;
  max_amount: number;
}

export interface OSCRule {
  id: string;
  name: string;
  enabled: boolean;
  platforms: string[];
  kind: string;
  content_regex: string;
  mapping_id: string;
  mapping_name: string;
  param: string;
  value_type: OSCRuleValueType;
  value: string;
  min_amount: number;
  max_amount: number;
  reset_after_ms: number;
  reset_value: string;
}

export type VTSRuleAction = "hotkey" | "parameter";

export interface VTSParameter {
  name: string;
  explanation: string;
  min: number;
  max: number;
  default_value: number;
}

export interface VTSConfig {
  enabled: boolean;
  host: string;
  port: number;
  authentication_token: string;
  parameters: VTSParameter[];
  rules: VTSRule[];
}

export interface VTSRule {
  id: string;
  name: string;
  enabled: boolean;
  platforms: string[];
  kind: string;
  content_regex: string;
  mapping_id: string;
  mapping_name: string;
  min_amount: number;
  max_amount: number;
  action: VTSRuleAction;
  hotkey_id: string;
  parameter_name: string;
  value: number;
  reset_after_ms: number;
  reset_value: number;
}

export interface VTSHotkey {
  hotkey_id: string;
  name: string;
  type: string;
  description: string;
  file?: string;
}

export interface VTSParameterInfo {
  name: string;
  added_by: string;
  value: number;
  min: number;
  max: number;
  default_value: number;
  custom: boolean;
}

export interface VTSStatus {
  enabled: boolean;
  verified: boolean;
  connected: boolean;
  connection:
    "disabled" | "unverified" | "connecting" | "connected" | "retrying";
  target: string;
  rules: number;
  hotkeys: VTSHotkey[];
  parameters: VTSParameterInfo[];
  model_loaded: boolean;
  model_name: string;
  model_id: string;
  vtube_studio_version: string;
  sent: number;
  missed: number;
  dropped: number;
  failed: number;
  queued: number;
  last_sent_at?: string;
  hotkeys_updated_at?: string;
  parameters_updated_at?: string;
  last_error?: string;
}

export type DGLabChannel = "A" | "B";
export type DGLabWaveform =
  | ""
  | "steady"
  | "breathe"
  | "tide"
  | "pulse"
  | "tap"
  | "heartbeat"
  | "bubble"
  | "rhythm"
  | "wave"
  | "climb"
  | "custom1"
  | "custom2"
  | "custom3";

export interface DGLabConfig {
  enabled: boolean;
  max_intensity: number;
  custom_waveforms: string[];
  rules: DGLabRule[];
}

export interface DGLabRule {
  id: string;
  name: string;
  enabled: boolean;
  platforms: string[];
  kind: string;
  content_regex: string;
  mapping_id: string;
  mapping_name: string;
  min_amount: number;
  max_amount: number;
  device_slots: string[];
  channel: DGLabChannel;
  intensity: number;
  duration_ms: number;
  waveform: DGLabWaveform;
}

export interface DGLabDevice {
  slot_id: string;
  name: string;
  type: string;
  client_seq: number;
  device_index: number;
  battery: number;
  intensity_a: number;
  intensity_b: number;
  connected: boolean;
  supported: boolean;
}

export interface DGLabWaveformSample {
  time_ms: number;
  amplitude: number;
  period_ms: number;
  section: number;
}

export interface DGLabWaveformPreview {
  speed: number;
  sections: number;
  rest_ms: number;
  duration_ms: number;
  rendered_ms: number;
  frames: number;
  truncated: boolean;
  samples: DGLabWaveformSample[];
}

export interface DGLabStatus {
  enabled: boolean;
  rules: number;
  paired: number;
  devices: DGLabDevice[];
  sent: number;
  missed: number;
  last_sent_at?: string;
  last_error?: string;
}

export interface DGLabPairing {
  target_id: string;
  urls: string[];
  loopback: boolean;
  https: boolean;
}

export interface WebhookConfig {
  enabled: boolean;
  timeout_ms: number;
  rules: WebhookRule[];
}

export interface WebhookRule {
  id: string;
  name: string;
  enabled: boolean;
  platforms: string[];
  kind: string;
  content_regex: string;
  mapping_id: string;
  mapping_name: string;
  min_amount: number;
  max_amount: number;
  url: string;
}

export type RuleScope = "osc" | "vts" | "highlight" | "dglab" | "webhook";
export type WebRule = OSCRule | VTSRule | WebHighlightRule | WebhookRule;
export type LocalUndo =
  | {
      kind: "restore-rule";
      scope: RuleScope;
      index: number;
      previousId: string;
      nextId: string;
      rule: WebRule;
    }
  | { kind: "remove-rules"; scope: RuleScope; ids: string[] }
  | {
      kind: "restore-vts-parameter";
      index: number;
      previousName: string;
      nextName: string;
      parameter: VTSParameter;
    };

export interface RuntimeInfo {
  config_path: string;
  config_dir: string;
  data_dir: string;
  database_path: string;
  executable_path: string;
  created_config: boolean;
  exe_dir: string;
  overrides: string[];
}

export interface SourceStatus {
  id: string;
  platform: Platform;
  method: string;
  state:
    "connecting" | "online" | "retrying" | "error" | "stopped" | "disabled";
  detail?: string;
  last_error?: string;
  warnings?: string[];
  risk_control?: boolean;
  since: string;
  last_event_at?: string;
  attempts: number;
}

export interface OverlayConfig {
  enabled: boolean;
  language: Language;
  theme: ThemePreference;
  show_present: boolean;
  font_size: number;
  animation: boolean;
  compact: boolean;
  max_messages: number;
  highlight_enabled: boolean;
  highlight_history: number;
  css_override: string;
}

export interface User {
  id: string;
  name: string;
  avatar?: string;
  level?: number;
  role?: string;
  role_label?: string;
}

export interface Mapping {
  id: string;
  platform: Platform;
  kind: Kind;
  source_key: string;
  name: string;
  color: string;
  text_template: string;
  builtin: boolean;
  auto_generated: boolean;
  created_at: string;
  updated_at: string;
}

export interface ChatMessage {
  id: string;
  seq: number;
  time: string;
  platform: Platform;
  source: string;
  kind: Kind;
  user: User;
  content?: string;
  text: string;
  mapping?: Mapping;
  color: string;
  amount?: number;
  currency?: string;
  count?: number;
  metadata?: Record<string, unknown>;
  raw_source_id?: string;
}

export interface Present {
  platform: Platform;
  user: User;
  mapping_id?: string;
  label?: string;
  color?: string;
  last_seen: string;
}

export interface RoomStats {
  platform: Platform;
  online?: number;
  text?: string;
  metric?: string;
  updated_at?: string;
}

export interface WebStatus {
  enabled: boolean;
  clients: number;
  messages: number;
  accepted: number;
  present: number;
}

export interface OSCStatus {
  enabled: boolean;
  target: string;
  rules: number;
  parameters: string[];
  parameter_types: Record<string, OSCRuleValueType>;
  parameters_updated_at?: string;
  sent: number;
  last_sent_at?: string;
  last_error?: string;
}

export interface WebhookStatus {
  enabled: boolean;
  rules: number;
  queued: number;
  delivered: number;
  failed: number;
  dropped: number;
  last_sent_at?: string;
  last_error?: string;
}

export interface EngineStats {
  total_in: number;
  total_out: number;
  dropped: number;
  kinds: Record<string, number>;
  platforms: Record<string, number>;
  history: number;
  last_event_at?: string;
}

export interface UpdateStatus {
  state: "up_to_date" | "available" | "failed";
  current: string;
  latest: string;
  release_url: string;
  checked_at: string;
  error?: string;
}

export interface StateResponse {
  time: string;
  version: string;
  version_display: string;
  channel: string;
  commit: string;
  uptime_seconds: number;
  sources: SourceStatus[];
  engine: EngineStats;
  web: WebStatus;
  osc: OSCStatus;
  vts: VTSStatus;
  dglab: DGLabStatus;
  webhook: WebhookStatus;
  update?: UpdateStatus | null;
  server: {
    host: string;
    port: number;
    https: boolean;
    loglevel: LogLevel;
    config_path: string;
    database_path: string;
    data_dir: string;
    overrides: string[];
    started_config: number;
    firewall_fix: boolean;
  };
}

export interface ConfigResponse {
  config: AppConfig;
  runtime: RuntimeInfo;
}

export interface MappingListResponse {
  items: Mapping[];
  total: number;
  limit: number;
  offset: number;
}

export interface UndoToken {
  token: string;
  expires_in_ms: number;
}

export type ToastKind = "success" | "error" | "info";

export type NotifyOptions = {
  undo?: UndoToken | null;
  localUndo?: LocalUndo | null;
};
export type Notify = (
  kind: ToastKind,
  text: string,
  options?: NotifyOptions,
) => void;

export interface UndoResult {
  ok: boolean;
  operation: string;
  restored: number;
  deleted: number;
}

export interface QueueClearResponse {
  ok: boolean;
  cleared: number;
}

export interface MappingUpdateResponse {
  ok: boolean;
  mapping: Mapping;
  undo: UndoToken | null;
}

export interface MappingDeleteResponse {
  ok: boolean;
  undo: UndoToken | null;
}

export interface MappingBatchUpdateResponse {
  ok: boolean;
  updated: number;
  undo: UndoToken | null;
}

export interface MappingBatchDeleteResponse {
  ok: boolean;
  deleted: number;
  undo: UndoToken | null;
}

export interface MappingImportResponse {
  ok: boolean;
  created: number;
  updated: number;
  undo: UndoToken | null;
}

export type TransferScope =
  | "styles"
  | "rule:highlight"
  | "rule:osc"
  | "rule:vts"
  | "rule:dglab"
  | "rule:webhook";

export interface TransferData {
  format: string;
  format_version: number;
  scope: TransferScope;
  version: string;
  version_display: string;
  channel?: string;
  commit: string;
  exported_at: string;
  items: unknown[];
}

export interface ImportedSettings {
  scope: TransferScope;
  config: AppConfig | null;
  restartRequired: string[];
  saved?: boolean;
}

export interface MappingStatsResponse {
  kinds: Record<string, number>;
  total: number;
}

export interface Diagnostics {
  version: string;
  version_display: string;
  channel: string;
  commit: string;
  build_time: string;
  go_version: string;
  os: string;
  arch: string;
  uptime_seconds: number;
  started_at: string;
  config_path: string;
  data_dir: string;
  database_path: string;
  executable: string;
  overrides: string[];
  host: string;
  port: number;
  loglevel: LogLevel;
  config: AppConfig;
  sources: SourceStatus[];
  engine: EngineStats;
  web_consumer: WebStatus;
  osc_consumer: OSCStatus;
  vts_consumer: VTSStatus;
  dglab_consumer: DGLabStatus;
  webhook_consumer: WebhookStatus;
  mapping_counts: Record<string, number>;
  mapping_total: number;
  database_bytes: number;
  goroutines: number;
  memory_alloc: number;
  source_count: number;
  avatar_cache: {
    entries: number;
    bytes: number;
    max_entries: number;
    max_bytes: number;
  };
}

export interface ApiErrorBody {
  error?: { code?: string; message?: string };
}

export const KINDS: Kind[] = [
  "message",
  "paid_top",
  "gift",
  "interaction",
  "membership",
  "enter",
];
export const PLATFORMS = [
  "bilibili",
  "kuaishou",
  "acfun",
  "youtube",
  "twitch",
] as const;
