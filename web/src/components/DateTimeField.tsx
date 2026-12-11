import {
  useEffect,
  useLayoutEffect,
  useRef,
  useState,
  type KeyboardEvent,
} from "react";

import { CalendarIcon } from "@app/components/icons/Icon";
import { TextField } from "@app/components/TextField";
import { dateTime, fromLocalInput, isoDay } from "@app/format";

const weekdays = ["Mo", "Tu", "We", "Th", "Fr", "Sa", "Su"];

/** Where each part is in YYYY-MM-DD HH:MM, from and to. */
const parts = [
  { part: "year", from: 0, to: 4 },
  { part: "month", from: 5, to: 7 },
  { part: "day", from: 8, to: 10 },
  { part: "hour", from: 11, to: 13 },
  { part: "minute", from: 14, to: 16 },
] as const;

/**
 * A moment moved by one part of it, as up and down move it: a day past the month's last is the
 * next month's first, and a month or a year moved keeps the day within the month it lands in.
 */
export function stepped(
  at: number,
  part: (typeof parts)[number]["part"],
  by: number,
): number {
  const d = new Date(at * 1000);
  switch (part) {
    case "year":
    case "month": {
      const target = new Date(
        d.getFullYear() + (part === "year" ? by : 0),
        d.getMonth() + (part === "month" ? by : 0),
        1,
      );
      const last = new Date(
        target.getFullYear(),
        target.getMonth() + 1,
        0,
      ).getDate();
      target.setDate(Math.min(d.getDate(), last));
      target.setHours(d.getHours(), d.getMinutes());
      return Math.floor(target.getTime() / 1000);
    }
    case "day":
      d.setDate(d.getDate() + by);
      break;
    case "hour":
      d.setHours(d.getHours() + by);
      break;
    case "minute":
      d.setMinutes(d.getMinutes() + by);
      break;
  }
  return Math.floor(d.getTime() / 1000);
}

const monthName = new Intl.DateTimeFormat("en-GB", {
  month: "long",
  year: "numeric",
});

/**
 * A moment typed as YYYY-MM-DD HH:MM, 24-hour, in this browser's time zone, with a calendar to
 * pick its day from. Not the browser's own date-time field, which writes what it holds in the
 * system's locale, as 12/11/2026, 03:00 PM.
 */
export function DateTimeField({
  label,
  value,
  onChange,
}: {
  label: string;
  /** As YYYY-MM-DD HH:MM, or whatever has been typed so far. */
  value: string;
  onChange: (value: string) => void;
}) {
  const [picking, setPicking] = useState(false);
  const field = useRef<HTMLDivElement>(null);
  const panel = useRef<HTMLDivElement>(null);
  // Where the calendar is, over the page: fixed, as the editor's body scrolls and would clip one
  // hung from the field. Below the field, or above it where there is more room there.
  const [spot, setSpot] = useState<{ top: number; left: number } | null>(null);
  useLayoutEffect(() => {
    if (!picking) {
      setSpot(null);
      return;
    }
    const place = () => {
      const r = field.current?.getBoundingClientRect();
      const p = panel.current;
      if (!r || !p) return;
      const gap = 4;
      const margin = 8;
      const below = window.innerHeight - r.bottom;
      const top =
        below >= p.offsetHeight + gap + margin || below >= r.top
          ? r.bottom + gap
          : r.top - p.offsetHeight - gap;
      const left = Math.max(
        margin,
        Math.min(r.left, window.innerWidth - p.offsetWidth - margin),
      );
      setSpot({ top, left });
    };
    place();
    window.addEventListener("resize", place);
    // Capturing: the editor's body scrolls, not the window.
    document.addEventListener("scroll", place, true);
    return () => {
      window.removeEventListener("resize", place);
      document.removeEventListener("scroll", place, true);
    };
  }, [picking]);
  useEffect(() => {
    if (!picking) return;
    const away = (e: PointerEvent) => {
      const t = e.target as Node;
      if (!field.current?.contains(t) && !panel.current?.contains(t)) {
        setPicking(false);
      }
    };
    // Escape shuts the calendar, and only that: not the editor it is in as well.
    const escape = (e: globalThis.KeyboardEvent) => {
      if (e.key !== "Escape") return;
      e.preventDefault();
      e.stopPropagation();
      setPicking(false);
    };
    document.addEventListener("pointerdown", away);
    document.addEventListener("keydown", escape, true);
    return () => {
      document.removeEventListener("pointerdown", away);
      document.removeEventListener("keydown", escape, true);
    };
  }, [picking]);
  const valid = fromLocalInput(value) !== null;
  const time = /\d{1,2}:\d{2}\s*$/.exec(value)?.[0].trim() ?? "09:00";
  // Up and down step the part the cursor is in, and leave it selected; with Shift, by ten.
  const step = (e: KeyboardEvent<HTMLInputElement>) => {
    if (e.key !== "ArrowUp" && e.key !== "ArrowDown") return;
    const at = fromLocalInput(value);
    if (at === null) return;
    e.preventDefault();
    const input = e.currentTarget;
    const caret = input.selectionStart ?? 16;
    const where = parts.find((p) => caret <= p.to) ?? parts[4];
    const by = (e.key === "ArrowUp" ? 1 : -1) * (e.shiftKey ? 10 : 1);
    onChange(dateTime(stepped(at, where.part, by)));
    requestAnimationFrame(() => input.setSelectionRange(where.from, where.to));
  };
  return (
    <div className="flex flex-col gap-2">
      <div ref={field} className="flex items-center gap-1">
        <TextField
          aria-label={label}
          aria-invalid={!valid}
          placeholder="YYYY-MM-DD HH:MM"
          autoComplete="off"
          spellCheck={false}
          className={`w-44 font-mono tabular-nums ${valid ? "" : "ring-1 ring-accent"}`}
          value={value}
          onChange={(e) => onChange(e.target.value)}
          onKeyDown={step}
        />
        <button
          type="button"
          aria-label="Pick a day"
          title="Pick a day"
          aria-expanded={picking}
          onClick={() => setPicking(!picking)}
          className="rounded-md p-1.5 text-faint hover:bg-fill hover:text-fg aria-expanded:bg-fill aria-expanded:text-fg"
        >
          <CalendarIcon />
        </button>
      </div>
      {valid ? null : (
        <p className="text-xs text-accent">Use YYYY-MM-DD HH:MM, 24-hour.</p>
      )}
      {picking ? (
        <div
          ref={panel}
          className="fixed z-50"
          // Measured before it is shown: unplaced, it is laid out where it would be, unseen.
          style={
            spot
              ? { top: spot.top, left: spot.left }
              : { top: 0, left: 0, visibility: "hidden" }
          }
        >
          <Calendar
            day={value.slice(0, 10)}
            onPick={(day) => {
              onChange(`${day} ${time.padStart(5, "0")}`);
              setPicking(false);
            }}
          />
        </div>
      ) : null}
    </div>
  );
}

/** A month, Monday first, to pick a day from: none before today. */
function Calendar({
  day,
  onPick,
}: {
  day: string;
  onPick: (day: string) => void;
}) {
  const now = new Date();
  const today = isoDay(now);
  const picked = /^\d{4}-\d{2}-\d{2}$/.test(day) ? day : today;
  const [month, setMonth] = useState(() => {
    const [y, m] = picked.split("-").map(Number) as [number, number];
    return new Date(y, m - 1, 1);
  });
  const lead = (month.getDay() + 6) % 7;
  const length = new Date(
    month.getFullYear(),
    month.getMonth() + 1,
    0,
  ).getDate();
  const days = Array.from(
    { length },
    (_, i) => new Date(month.getFullYear(), month.getMonth(), i + 1),
  );
  const step = (n: number) =>
    setMonth(new Date(month.getFullYear(), month.getMonth() + n, 1));

  return (
    <div className="raised w-64 rounded-lg border border-line bg-bg p-2 text-sm">
      <div className="mb-1 flex items-center justify-between">
        <button
          type="button"
          aria-label="Previous month"
          onClick={() => step(-1)}
          className="rounded-md px-2 py-0.5 text-muted hover:bg-fill hover:text-fg"
        >
          ‹
        </button>
        <span className="font-medium">{monthName.format(month)}</span>
        <button
          type="button"
          aria-label="Next month"
          onClick={() => step(1)}
          className="rounded-md px-2 py-0.5 text-muted hover:bg-fill hover:text-fg"
        >
          ›
        </button>
      </div>
      <div className="grid grid-cols-7 gap-0.5 text-center">
        {weekdays.map((w) => (
          <span key={w} className="py-1 text-xs text-faint">
            {w}
          </span>
        ))}
        {Array.from({ length: lead }, (_, i) => (
          <span key={`lead-${i}`} />
        ))}
        {days.map((d) => {
          const iso = isoDay(d);
          const past = iso < today;
          const chosen = iso === picked;
          return (
            <button
              key={iso}
              type="button"
              aria-label={iso}
              aria-pressed={chosen}
              disabled={past}
              onClick={() => onPick(iso)}
              className={`rounded-md py-1 tabular-nums disabled:text-faint disabled:opacity-40 ${
                chosen
                  ? "bg-brand text-white"
                  : iso === today
                    ? "font-semibold text-brand hover:bg-fill"
                    : "hover:bg-fill"
              }`}
            >
              {d.getDate()}
            </button>
          );
        })}
      </div>
    </div>
  );
}
