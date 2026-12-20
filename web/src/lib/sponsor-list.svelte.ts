import { sortByInitial } from "./name-sort";
import { sponsorSources } from "./project";

export type Sponsor = {
  name: string;
  avatar: string;
  description: string;
  url: string;
};
export type SponsorTiers = {
  diamond: Sponsor[];
  platinum: Sponsor[];
  gold: Sponsor[];
};

export const sponsorState = $state({
  sponsors: null as SponsorTiers | null,
  loading: false,
  failed: false,
  attempted: false,
});

function normalizeSponsors(value: unknown): Sponsor[] {
  if (!Array.isArray(value)) return [];
  const out: Sponsor[] = [];
  for (const item of value) {
    if (!item || typeof item !== "object") continue;
    const record = item as Record<string, unknown>;
    const name = typeof record.name === "string" ? record.name.trim() : "";
    if (!name) continue;
    out.push({
      name,
      avatar: typeof record.avatar === "string" ? record.avatar.trim() : "",
      description:
        typeof record.description === "string" ? record.description.trim() : "",
      url: normalizeSponsorURL(record.url),
    });
  }
  return out;
}

function normalizeSponsorURL(value: unknown): string {
  if (typeof value !== "string") return "";
  const trimmed = value.trim();
  return /^https?:\/\//i.test(trimmed) ? trimmed : "";
}

async function fetchSponsorTiers(url: string): Promise<SponsorTiers | null> {
  const controller = new AbortController();
  const timer = window.setTimeout(() => controller.abort(), 8000);
  try {
    const response = await fetch(url, {
      cache: "no-store",
      referrerPolicy: "no-referrer",
      signal: controller.signal,
    });
    if (!response.ok) return null;
    const payload: unknown = await response.json();
    if (!payload || typeof payload !== "object" || Array.isArray(payload))
      return null;
    const record = payload as Record<string, unknown>;
    return {
      diamond: normalizeSponsors(record.diamond),
      platinum: normalizeSponsors(record.platinum),
      gold: normalizeSponsors(record.gold),
    };
  } catch {
    return null;
  } finally {
    window.clearTimeout(timer);
  }
}

function mergeSponsorTiers(
  primary: SponsorTiers | null,
  fallback: SponsorTiers | null,
): SponsorTiers {
  const sortByName = (list: Sponsor[]) =>
    sortByInitial(list, (sponsor) => sponsor.name);
  const mergeTier = (first: Sponsor[], second: Sponsor[]): Sponsor[] => {
    const seen = new Set<string>();
    const merged: Sponsor[] = [];
    for (const sponsor of [...(first ?? []), ...(second ?? [])]) {
      if (seen.has(sponsor.name)) continue;
      seen.add(sponsor.name);
      merged.push(sponsor);
    }
    return sortByName(merged);
  };
  return {
    diamond: mergeTier(primary?.diamond ?? [], fallback?.diamond ?? []),
    platinum: mergeTier(primary?.platinum ?? [], fallback?.platinum ?? []),
    gold: mergeTier(primary?.gold ?? [], fallback?.gold ?? []),
  };
}

let pending: Promise<void> | null = null;

export function ensureSponsors(): void {
  if (sponsorState.attempted || pending) return;
  void loadSponsors();
}

export function loadSponsors(): Promise<void> {
  if (pending) return pending;
  sponsorState.attempted = true;
  sponsorState.loading = true;
  sponsorState.failed = false;
  pending = (async () => {
    let primary: SponsorTiers | null = null;
    let fallback: SponsorTiers | null = null;
    let primarySettled = false;
    let fallbackSettled = false;

    const apply = (): void => {
      if (!primary && !fallback) {
        if (primarySettled && fallbackSettled) {
          sponsorState.sponsors = null;
          sponsorState.failed = true;
          sponsorState.loading = false;
        }
        return;
      }
      sponsorState.sponsors = mergeSponsorTiers(primary, fallback);
      sponsorState.failed = false;
      sponsorState.loading = false;
    };

    try {
      const primaryRequest = fetchSponsorTiers(sponsorSources[0]).then(
        (result) => {
          primary = result;
          primarySettled = true;
          if (result || fallbackSettled) apply();
        },
      );
      const fallbackRequest = fetchSponsorTiers(sponsorSources[1]).then(
        (result) => {
          fallback = result;
          fallbackSettled = true;
          if (primarySettled) apply();
        },
      );
      await Promise.all([primaryRequest, fallbackRequest]);
      apply();
    } catch {
      if (!sponsorState.sponsors) {
        sponsorState.failed = true;
      }
    } finally {
      sponsorState.loading = false;
      pending = null;
    }
  })();
  return pending;
}
