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

export const two = (n: number) => String(n).padStart(2, "0");

/** A day as written everywhere here: "2026-12-11". */
export function isoDay(d: Date): string {
  return `${d.getFullYear()}-${two(d.getMonth() + 1)}-${two(d.getDate())}`;
}

/** A time of day, 24-hour: "15:00". */
function hhmm(d: Date): string {
  return `${two(d.getHours())}:${two(d.getMinutes())}`;
}

/** A moment in full, in this browser's time zone: "2026-12-11 15:00". */
export function dateTime(at: number): string {
  const d = new Date(at * 1000);
  return `${isoDay(d)} ${hhmm(d)}`;
}

/** A time of day: "15:00". */
export function clock(at: number): string {
  return hhmm(new Date(at * 1000));
}

/**
 * When, near enough to say by the day's name: "today, 15:00", "tomorrow, 09:00",
 * "yesterday, 18:30", and otherwise in full: "2026-12-14 09:00".
 */
export function when(at: number, now = new Date()): string {
  const d = new Date(at * 1000);
  const days = Math.round(
    (startOfDay(d).getTime() - startOfDay(now).getTime()) / 86_400_000,
  );
  if (days === 0) return `today, ${hhmm(d)}`;
  if (days === 1) return `tomorrow, ${hhmm(d)}`;
  if (days === -1) return `yesterday, ${hhmm(d)}`;
  return dateTime(at);
}

function startOfDay(d: Date): Date {
  return new Date(d.getFullYear(), d.getMonth(), d.getDate());
}

/** A moment as the date-time field holds it, in this browser's zone: "2026-12-09 10:42". */
export function toLocalInput(at: number): string {
  return dateTime(at);
}

const typed = /^\s*(\d{4})-(\d{2})-(\d{2})[ T](\d{1,2}):(\d{2})\s*$/;

/**
 * What the date-time field holds, as a moment: YYYY-MM-DD HH:MM, 24-hour, in this browser's
 * zone; null for anything else. Read by hand rather than by Date, which browsers parse
 * differently.
 */
export function fromLocalInput(value: string): number | null {
  const m = typed.exec(value);
  if (!m) return null;
  const [y, mo, d, h, mi] = m.slice(1).map(Number) as [
    number,
    number,
    number,
    number,
    number,
  ];
  if (mo < 1 || mo > 12 || d < 1 || h > 23 || mi > 59) return null;
  const at = new Date(y, mo - 1, d, h, mi);
  // 2026-02-31 is no day, and Date would roll it over into March.
  if (at.getMonth() !== mo - 1 || at.getDate() !== d) return null;
  return Math.floor(at.getTime() / 1000);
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

/** A video's length as a player shows it: 0:12, 4:05, 1:02:03. */
export function playTime(ms: number): string {
  const s = Math.round(ms / 1000);
  const h = Math.floor(s / 3600);
  const m = Math.floor((s % 3600) / 60);
  return h ? `${h}:${two(m)}:${two(s % 60)}` : `${m}:${two(s % 60)}`;
}
