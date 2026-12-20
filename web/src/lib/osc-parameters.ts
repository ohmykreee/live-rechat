export const OSC_PARAMETER_SEARCH_LIMIT = 50;

export type OSCParameterSearchResult = {
  items: string[];
  total: number;
};

// VRChat addresses non-ASCII parameters with literal \uXXXX escapes. The
// backend decodes them when reading OSCQuery, but the editor searches both
// forms so typed escapes and pasted UTF-8 names still match each other.
export function decodeOSCParameterEscapes(value: string): string {
  if (!value.includes("\\u")) return value;
  return value.replace(/\\u([0-9a-fA-F]{4})/g, (_, hex: string) =>
    String.fromCharCode(parseInt(hex, 16)),
  );
}

export function escapeOSCParameterName(value: string): string {
  let escaped = "";
  for (let index = 0; index < value.length; index += 1) {
    const unit = value.charCodeAt(index);
    if (unit < 0x80) {
      escaped += value[index];
    } else {
      escaped += `\\u${unit.toString(16).padStart(4, "0")}`;
    }
  }
  return escaped;
}

function variants(value: string, trim: boolean): string[] {
  const base = (trim ? value.trim() : value).toLowerCase();
  if (!base) return [];
  const decoded = decodeOSCParameterEscapes(base);
  return [...new Set([base, decoded, escapeOSCParameterName(decoded)])];
}

function fuzzyScore(query: string, candidate: string): number {
  if (candidate === query) return 100_000;
  if (candidate.startsWith(query)) {
    return 50_000 - (candidate.length - query.length);
  }
  const substring = candidate.indexOf(query);
  if (substring >= 0) {
    return 30_000 - substring * 100 - (candidate.length - query.length);
  }

  const queryChars = Array.from(query);
  const candidateChars = Array.from(candidate);
  let queryIndex = 0;
  let first = -1;
  let last = -1;
  let previous = -2;
  let streak = 0;
  let bestStreak = 0;
  for (
    let candidateIndex = 0;
    candidateIndex < candidateChars.length && queryIndex < queryChars.length;
    candidateIndex += 1
  ) {
    if (candidateChars[candidateIndex] !== queryChars[queryIndex]) continue;
    if (first < 0) first = candidateIndex;
    streak = previous === candidateIndex - 1 ? streak + 1 : 1;
    if (streak > bestStreak) bestStreak = streak;
    previous = candidateIndex;
    last = candidateIndex;
    queryIndex += 1;
  }
  if (queryIndex < queryChars.length) return -1;

  const gaps = last - first + 1 - queryChars.length;
  return (
    10_000 +
    bestStreak * 100 -
    gaps * 40 -
    first * 15 -
    (candidateChars.length - queryChars.length) * 5
  );
}

function compareNames(left: string, right: string): number {
  const lowerLeft = left.toLowerCase();
  const lowerRight = right.toLowerCase();
  if (lowerLeft !== lowerRight) return lowerLeft < lowerRight ? -1 : 1;
  if (left === right) return 0;
  return left < right ? -1 : 1;
}

export function searchOSCParameters(
  parameters: readonly string[],
  rawQuery: string,
  limit: number = OSC_PARAMETER_SEARCH_LIMIT,
): OSCParameterSearchResult {
  const queryVariants = variants(rawQuery, true);
  if (queryVariants.length === 0) return { items: [], total: 0 };

  const scored: { name: string; score: number; order: number }[] = [];
  const seen = new Set<string>();
  for (let order = 0; order < parameters.length; order += 1) {
    const name = decodeOSCParameterEscapes(parameters[order].trim());
    const canonical = name.toLowerCase();
    if (!canonical || seen.has(canonical)) continue;
    seen.add(canonical);
    const candidateVariants = variants(name, false);
    let score = -1;
    for (const query of queryVariants) {
      for (const candidate of candidateVariants) {
        const current = fuzzyScore(query, candidate);
        if (current > score) score = current;
      }
    }
    if (score >= 0) scored.push({ name, score, order });
  }

  scored.sort(
    (left, right) =>
      right.score - left.score ||
      left.name.length - right.name.length ||
      compareNames(left.name, right.name) ||
      left.order - right.order,
  );
  const cappedLimit = Number.isFinite(limit)
    ? Math.max(0, Math.trunc(limit))
    : OSC_PARAMETER_SEARCH_LIMIT;
  return {
    items: scored.slice(0, cappedLimit).map((entry) => entry.name),
    total: scored.length,
  };
}
