export type Language = "zh-Hans" | "zh-Hant" | "ja" | "en";

// The locale lives in a rune module so every t() call inside a component
// re-renders when the language changes. It starts from the browser language and
// is replaced by the saved configuration once the console loads.
export const locale = $state<{ value: Language }>({ value: browserLanguage() });

export function normalizeLanguage(value: string | null | undefined): Language {
  const tag = (value ?? "").trim().replaceAll("_", "-").toLowerCase();
  if (
    tag === "zh" ||
    tag === "zh-hans" ||
    tag.startsWith("zh-cn") ||
    tag.startsWith("zh-sg") ||
    tag.startsWith("zh-my")
  ) {
    return "zh-Hans";
  }
  if (
    tag === "zh-hant" ||
    tag.startsWith("zh-tw") ||
    tag.startsWith("zh-hk") ||
    tag.startsWith("zh-mo")
  ) {
    return "zh-Hant";
  }
  if (tag === "ja" || tag === "jp" || tag.startsWith("ja-")) return "ja";
  if (tag === "en" || tag.startsWith("en-")) return "en";
  return "en";
}

export function setLanguage(value: string | null | undefined): void {
  const next = normalizeLanguage(value);
  if (locale.value !== next) locale.value = next;
  if (
    typeof document !== "undefined" &&
    document.documentElement.lang !== next
  ) {
    document.documentElement.lang = next;
  }
}

function browserLanguage(): Language {
  if (typeof navigator === "undefined") return "en";
  const tag = navigator.language.toLowerCase();
  if (
    tag === "zh" ||
    tag.startsWith("zh-cn") ||
    tag.startsWith("zh-sg") ||
    tag.startsWith("zh-my")
  )
    return "zh-Hans";
  if (tag.startsWith("zh")) return "zh-Hant";
  if (tag === "ja" || tag.startsWith("ja-")) return "ja";
  return "en";
}

if (typeof document !== "undefined") {
  document.documentElement.lang = locale.value;
}
