import { KINDS, type Kind, type Mapping } from "./types";

// Subset of a rule shared by the consumer rules and the web highlight panel.
export type MatchRuleFields = {
  platforms: string[];
  kind: string;
  mapping_id: string;
  content_regex: string;
  min_amount: number;
  max_amount: number;
};

// Match fields plus the display name used by the rule dialogs.
export type MatchRuleForm = MatchRuleFields & { mapping_name: string };

export type MatchRuleError =
  | "platform"
  | "kind"
  | "regexRequired"
  | "regexInvalid"
  | "amountNegative"
  | "amountFlow";

export const RULE_RESET_AFTER_MAX_MS = 3_600_000;
export const RULE_NAME_MAX_LENGTH = 100;

export function validRuleKind(kind: string | undefined): kind is Kind {
  return KINDS.includes(kind as Kind);
}

export function defaultRuleKind(kind: string | undefined): Kind {
  return validRuleKind(kind) ? kind : "gift";
}

export function ruleNameTooLong(name: string): boolean {
  return [...name.trim()].length > RULE_NAME_MAX_LENGTH;
}

export function fitRuleName(name: string): string {
  return [...name.trim()].slice(0, RULE_NAME_MAX_LENGTH).join("");
}

export function contentRegexApplies(kind: string): boolean {
  return kind === "message" || kind === "paid_top";
}

export function validateMatchFields(
  rule: MatchRuleFields,
): MatchRuleError | null {
  if (rule.platforms.length === 0) return "platform";
  if (!validRuleKind(rule.kind)) return "kind";
  if (rule.kind === "message" && !rule.content_regex.trim())
    return "regexRequired";
  if (rule.content_regex.trim()) {
    try {
      new RegExp(rule.content_regex);
    } catch {
      return "regexInvalid";
    }
  }
  if (!Number.isFinite(rule.min_amount) || !Number.isFinite(rule.max_amount))
    return "amountNegative";
  if (rule.min_amount < 0 || rule.max_amount < 0) return "amountNegative";
  if (rule.max_amount > 0 && rule.min_amount > rule.max_amount)
    return "amountFlow";
  return null;
}

export function selectableMappings(
  mappings: Mapping[],
  platforms: string[],
  kind: string,
): Mapping[] {
  return mappings.filter((mapping) => {
    if (platforms.length > 0 && !platforms.includes(mapping.platform))
      return false;
    if (kind && mapping.kind !== kind) return false;
    return true;
  });
}

export function filterMappings(mappings: Mapping[], query: string): Mapping[] {
  const needle = query.trim().toLocaleLowerCase();
  if (!needle) return mappings;
  return mappings.filter((mapping) =>
    mapping.name.toLocaleLowerCase().includes(needle),
  );
}

export function validOSCParamName(param: string): boolean {
  if ([...param].length > 64) return false;
  for (const ch of param) {
    if (ch.codePointAt(0)! < 0x80) {
      if (!/[A-Za-z0-9_.]/.test(ch)) return false;
    } else if (/\s|\p{Cc}|\p{Cf}/u.test(ch)) {
      return false;
    }
  }
  return true;
}

export function validOSCValue(type: string, value: string): boolean {
  if (type === "bool") return value === "true" || value === "false";
  if (type === "int") {
    if (!/^-?\d+$/.test(value.trim())) return false;
    const parsed = Number(value);
    return (
      Number.isInteger(parsed) && parsed >= -2147483648 && parsed <= 2147483647
    );
  }
  return Number.isFinite(Number(value));
}

export function validWebhookURL(value: string): boolean {
  try {
    const parsed = new URL(value.trim());
    return parsed.protocol === "http:" || parsed.protocol === "https:";
  } catch {
    return false;
  }
}
