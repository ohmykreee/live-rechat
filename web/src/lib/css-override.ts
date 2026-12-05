// Mirrors the server-side CSS override checks so the settings page can stop a
// save before the backend rejects it. The backend remains authoritative.
const UNSAFE_CSS_OVERRIDE =
  /<\s*\/?\s*(?:[a-z][a-z0-9-]*|!)|@import\b|expression\s*\(|(?:javascript|vbscript)\s*:|-moz-binding\s*:|behavior\s*:/i;

export function hasUnsafeCSSOverride(css: string): boolean {
  return UNSAFE_CSS_OVERRIDE.test(css);
}
