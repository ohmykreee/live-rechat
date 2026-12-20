import { t } from "./i18n";
import type { MatchRuleFields } from "./match-rule";
import type { Mapping } from "./types";
import { PLATFORMS } from "./types";

export function nextID(prefix: string): string {
  const suffix =
    typeof crypto !== "undefined" && "randomUUID" in crypto
      ? crypto.randomUUID().slice(0, 8)
      : String(Date.now());
  return `${prefix}-${suffix}`;
}

export function mappingByID(
  mappings: Mapping[],
  id: string,
): Mapping | undefined {
  return mappings.find((mapping) => mapping.id === id);
}

export function typeLabel(type: string): string {
  if (type === "int") return t("consumers.osc.valueTypeShortInt");
  if (type === "float") return t("consumers.osc.valueTypeShortFloat");
  return t("consumers.osc.valueTypeShortBool");
}

export function scopeLabel(
  values: string[],
  allValues: readonly string[],
  allLabel: string,
): string {
  if (values.length === 0 || allValues.every((value) => values.includes(value)))
    return allLabel;
  return values.map((value) => t(`platform.${value}`)).join("、");
}

export function ruleFilter(rule: MatchRuleFields): string {
  const platform = scopeLabel(rule.platforms, PLATFORMS, t("rule.platformAny"));
  const kind = rule.kind ? t(`kind.${rule.kind}`) : t("rule.kindAny");
  return `${platform} · ${kind}`;
}

export function amountLabel(rule: MatchRuleFields): string {
  if (rule.min_amount <= 0 && rule.max_amount <= 0) return t("rule.amountAny");
  if (rule.max_amount <= 0)
    return t("rule.amountMinOnly", { min: rule.min_amount });
  if (rule.min_amount <= 0)
    return t("rule.amountMaxOnly", { max: rule.max_amount });
  return t("rule.amountRange", { min: rule.min_amount, max: rule.max_amount });
}
