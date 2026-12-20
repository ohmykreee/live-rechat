import { clsx, type ClassValue } from "clsx";
import { twMerge } from "tailwind-merge";

export function cn(...inputs: ClassValue[]): string {
  return twMerge(clsx(inputs));
}

export type WithElementRef<T, E extends HTMLElement = HTMLElement> = T & {
  ref?: E | null;
};
export type WithoutChild<T> = T extends { child?: unknown }
  ? Omit<T, "child">
  : T;
export type WithoutChildren<T> = T extends { children?: unknown }
  ? Omit<T, "children">
  : T;
export type WithoutChildrenOrChild<T> = WithoutChildren<WithoutChild<T>>;

export function formatTime(value: string | Date | null | undefined): string {
  if (!value) return "—";
  const date = typeof value === "string" ? new Date(value) : value;
  if (Number.isNaN(date.getTime())) return "—";
  return date.toLocaleString("zh-CN", { hour12: false });
}

export function shortTime(value: string | Date | null | undefined): string {
  if (!value) return "—";
  const date = typeof value === "string" ? new Date(value) : value;
  if (Number.isNaN(date.getTime())) return "—";
  return date.toLocaleTimeString("zh-CN", { hour12: false });
}

// clockTime formats a timestamp as 24-hour HH:mm in the viewer's local time, so
// the overlay never shows a date or a locale-dependent separator.
export function clockTime(value: string | Date | null | undefined): string {
  if (!value) return "";
  const date = typeof value === "string" ? new Date(value) : value;
  if (Number.isNaN(date.getTime())) return "";
  return `${String(date.getHours()).padStart(2, "0")}:${String(date.getMinutes()).padStart(2, "0")}`;
}

export function colorStyle(color: string | null | undefined): string {
  const safe = /^#[0-9a-fA-F]{6}$/.test(color ?? "") ? color! : "#E5E7EB";
  return safe;
}

export function initials(name: string): string {
  const trimmed = name.trim();
  if (!trimmed) return "?";
  return [...trimmed].slice(0, 2).join("");
}

export function moveItemToIndex<T extends { id: string }>(
  items: T[],
  id: string,
  index: number,
): T[] {
  const from = items.findIndex((item) => item.id === id);
  if (from < 0 || index < 0) return items;
  const next = [...items];
  const [item] = next.splice(from, 1);
  let to = Math.min(index, items.length);
  if (from < to) to -= 1;
  to = Math.max(0, Math.min(to, next.length));
  next.splice(to, 0, item);
  return next;
}

// Moves an item to a final 0-based position. Positions outside the list are
// clamped to the first or last slot, so callers can pass an unchecked order
// number.
export function moveItemToPosition<T extends { id: string }>(
  items: T[],
  id: string,
  position: number,
): T[] {
  const from = items.findIndex((item) => item.id === id);
  if (from < 0) return items;
  const to = Math.max(0, Math.min(position, items.length - 1));
  if (from === to) return items;
  const next = [...items];
  const [item] = next.splice(from, 1);
  next.splice(to, 0, item);
  return next;
}

// Integer fields keep the whole part only; text that is not a number is left
// alone so the field's own validation can report it.
export function wholeNumberText(value: string): string {
  const trimmed = value.trim();
  if (trimmed === "" || !Number.isFinite(Number(trimmed))) return value;
  return String(Math.trunc(Number(trimmed)));
}
