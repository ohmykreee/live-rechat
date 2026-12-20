const avatarProxy = "/overlay/avatar";

// External avatars go through the local proxy. Strict hosts such as OBS's
// browser source enforce their own img-src list and reject platform CDNs.
export function avatarSource(src?: string): string {
  const value = src?.trim() ?? "";
  if (!value) return "";
  if (value.startsWith("//")) return avatarProxyURL(`https:${value}`);
  if (value.startsWith("data:") || value.startsWith("/")) return value;
  if (/^https:\/\//i.test(value)) return avatarProxyURL(value);
  return value;
}

export function avatarImage(src?: string): string {
  const source = avatarSource(src);
  if (!source) return "";
  return `background-image: url("${source.replaceAll('"', "%22")}")`;
}

function avatarProxyURL(value: string): string {
  return `${avatarProxy}?url=${encodeURIComponent(value)}`;
}
