import { messages as zhHans, type MessageKey } from "./messages.zh-Hans";
import { messages as zhHant } from "./messages.zh-Hant";
import { messages as ja } from "./messages.ja";
import { messages as en } from "./messages.en";
import { locale, type Language } from "./locale.svelte";

export type { Language, MessageKey };
export { locale, normalizeLanguage, setLanguage } from "./locale.svelte";

const dictionaries: Record<Language, Record<MessageKey, string>> = {
  "zh-Hans": zhHans,
  "zh-Hant": zhHant,
  ja,
  en,
};

export function t(
  key: string,
  params?: Record<string, string | number>,
): string {
  let text: string =
    dictionaries[locale.value][key as MessageKey] ??
    dictionaries.en[key as MessageKey] ??
    key;
  if (params) {
    for (const [name, value] of Object.entries(params)) {
      text = text.replaceAll(`{${name}}`, String(value));
    }
  }
  return text;
}

export function formatDuration(totalSeconds: number): string {
  const seconds = Math.max(0, Math.floor(totalSeconds));
  const days = Math.floor(seconds / 86400);
  const hours = Math.floor((seconds % 86400) / 3600);
  const minutes = Math.floor((seconds % 3600) / 60);
  const secs = seconds % 60;
  if (days > 0) return t("duration.days", { days, hours });
  if (hours > 0) return t("duration.hours", { hours, minutes });
  if (minutes > 0) return t("duration.minutes", { minutes, seconds: secs });
  return t("duration.seconds", { seconds: secs });
}
