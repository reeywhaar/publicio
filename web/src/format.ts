/**
 * Times and counts as a person reads them. Times arrive as Unix seconds and are shown in the
 * browser's own zone, which is where whoever schedules a post means its time.
 */

const units: [number, string][] = [
  [7 * 86400, "w"],
  [86400, "d"],
  [3600, "h"],
  [60, "m"],
  [1, "s"],
];

/** A span of seconds, in its two largest units: "1d 4h", "12m", "45s". */
export function span(seconds: number): string {
  if (seconds <= 0) return "0s";
  const parts: string[] = [];
  let left = Math.round(seconds);
  for (const [length, unit] of units) {
    if (left >= length) {
      parts.push(`${Math.floor(left / length)}${unit}`);
      left %= length;
    }
    if (parts.length === 2) break;
  }
  return parts.join(" ");
}

/** How long ago, roughly: "just now", "5m ago", "3h ago", "2d ago". */
export function ago(at: number, now = Date.now() / 1000): string {
  const d = now - at;
  if (d < 45) return "just now";
  return `${span(d).split(" ")[0]} ago`;
}

/** How long until, roughly: "in 3h". */
export function until(at: number, now = Date.now() / 1000): string {
  const d = at - now;
  if (d <= 0) return "now";
  return `in ${span(d).split(" ")[0]}`;
}

const dateTimeFormat = new Intl.DateTimeFormat(undefined, {
  year: "numeric",
  month: "short",
  day: "numeric",
  hour: "2-digit",
  minute: "2-digit",
});

const timeFormat = new Intl.DateTimeFormat(undefined, {
  hour: "2-digit",
  minute: "2-digit",
});

const dayFormat = new Intl.DateTimeFormat(undefined, {
  weekday: "short",
  month: "short",
  day: "numeric",
});

/** A moment in full: "Dec 9, 2026, 10:42". */
export function dateTime(at: number): string {
  return dateTimeFormat.format(new Date(at * 1000));
}

/** A time of day: "10:42". */
export function clock(at: number): string {
  return timeFormat.format(new Date(at * 1000));
}

/**
 * When, as somebody planning a week says it: "today, 10:42", "tomorrow, 09:00", "Fri, Dec 11,
 * 18:30", and the year only when it is not this one.
 */
export function when(at: number, now = new Date()): string {
  const d = new Date(at * 1000);
  const days = Math.round(
    (startOfDay(d).getTime() - startOfDay(now).getTime()) / 86_400_000,
  );
  const time = timeFormat.format(d);
  if (days === 0) return `today, ${time}`;
  if (days === 1) return `tomorrow, ${time}`;
  if (days === -1) return `yesterday, ${time}`;
  if (d.getFullYear() !== now.getFullYear()) return dateTimeFormat.format(d);
  return `${dayFormat.format(d)}, ${time}`;
}

function startOfDay(d: Date): Date {
  return new Date(d.getFullYear(), d.getMonth(), d.getDate());
}

export const two = (n: number) => String(n).padStart(2, "0");

/** A moment as a datetime-local field holds it, in the browser's zone: "2026-12-09T10:42". */
export function toLocalInput(at: number): string {
  const d = new Date(at * 1000);
  return `${d.getFullYear()}-${two(d.getMonth() + 1)}-${two(d.getDate())}T${two(d.getHours())}:${two(d.getMinutes())}`;
}

/** What a datetime-local field holds, as a moment; null for nothing, or nothing it can read. */
export function fromLocalInput(value: string): number | null {
  if (!value) return null;
  const at = new Date(value).getTime();
  return Number.isNaN(at) ? null : Math.floor(at / 1000);
}

const counts = new Intl.NumberFormat();

export function count(n: number): string {
  return counts.format(n);
}

/** A count and what it counts, one or many: 1 picture, 2 pictures. */
export function counted(n: number, one: string, many: string): string {
  return `${count(n)} ${n === 1 ? one : many}`;
}

/** Bytes, for a picture's size. */
export function size(bytes: number): string {
  if (bytes < 1024) return `${bytes} B`;
  const scale = ["KB", "MB", "GB"];
  let n = bytes / 1024;
  let i = 0;
  while (n >= 1024 && i < scale.length - 1) {
    n /= 1024;
    i++;
  }
  return `${n.toFixed(n < 10 ? 1 : 0)} ${scale[i]}`;
}
