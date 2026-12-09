import { useEffect, useRef, useState, type ReactNode } from "react";

/**
 * A button that opens a panel under it, at its right edge: a short list, and what can be done
 * with it. It closes on Escape, on a press anywhere else, and from inside, by what is in it.
 */
export function Menu({
  trigger,
  label,
  children,
}: {
  /** The button's look and contents, given whether the panel is open. */
  trigger: (open: boolean) => ReactNode;
  /** What the button does, as a screen reader says it. */
  label: string;
  /** What is in it, given a way to close it. */
  children: (close: () => void) => ReactNode;
}) {
  const [open, setOpen] = useState(false);
  const box = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (!open) return;
    const away = (e: PointerEvent) => {
      if (!box.current?.contains(e.target as Node)) setOpen(false);
    };
    const escape = (e: KeyboardEvent) => {
      if (e.key === "Escape") setOpen(false);
    };
    document.addEventListener("pointerdown", away);
    document.addEventListener("keydown", escape);
    return () => {
      document.removeEventListener("pointerdown", away);
      document.removeEventListener("keydown", escape);
    };
  }, [open]);

  return (
    <div ref={box} className="relative">
      <button
        type="button"
        aria-label={label}
        aria-haspopup="dialog"
        aria-expanded={open}
        onClick={() => setOpen((was) => !was)}
        className="inline-flex min-h-8 items-center gap-1.5 rounded-md px-2 text-sm whitespace-nowrap text-muted hover:bg-fill hover:text-fg aria-expanded:bg-fill aria-expanded:text-fg"
      >
        {trigger(open)}
      </button>
      {open ? (
        <div
          role="dialog"
          aria-label={label}
          className="raised absolute top-full right-0 z-40 mt-1.5 w-[min(24rem,calc(100vw-1rem))] rounded-lg border border-line bg-bg"
        >
          {children(() => setOpen(false))}
        </div>
      ) : null}
    </div>
  );
}
