import type { Mapping } from './types';

// Subset of a rule shared by VRChat OSC and the web highlight panel.
export type MatchRuleFields = {
  platforms: string[];
  kind: string;
  mapping_id: string;
  content_regex: string;
  min_amount: number;
  max_amount: number;
};

// Match fields plus the display name used by the three rule dialogs.
export type MatchRuleForm = MatchRuleFields & { mapping_name: string };

export type MatchRuleError = 'platform' | 'kind' | 'regexRequired' | 'regexInvalid' | 'amountNegative' | 'amountFlow';

export function contentRegexApplies(kind: string): boolean {
  return kind === 'message' || kind === 'paid_top';
}

export function validateMatchFields(rule: MatchRuleFields): MatchRuleError | null {
  if (rule.platforms.length === 0) return 'platform';
  if (!rule.kind) return 'kind';
  if (rule.kind === 'message' && !rule.content_regex.trim()) return 'regexRequired';
  if (rule.content_regex.trim()) {
    try {
      new RegExp(rule.content_regex);
    } catch {
      return 'regexInvalid';
    }
  }
  if (!Number.isFinite(rule.min_amount) || !Number.isFinite(rule.max_amount)) return 'amountNegative';
  if (rule.min_amount < 0 || rule.max_amount < 0) return 'amountNegative';
  if (rule.max_amount > 0 && rule.min_amount > rule.max_amount) return 'amountFlow';
  return null;
}

export function selectableMappings(mappings: Mapping[], platforms: string[], kind: string): Mapping[] {
  return mappings.filter((mapping) => {
    if (platforms.length > 0 && !platforms.includes(mapping.platform)) return false;
    if (kind && mapping.kind !== kind) return false;
    return true;
  });
}

export function filterMappings(mappings: Mapping[], query: string): Mapping[] {
  const needle = query.trim().toLocaleLowerCase();
  if (!needle) return mappings;
  return mappings.filter((mapping) => mapping.name.toLocaleLowerCase().includes(needle));
}
