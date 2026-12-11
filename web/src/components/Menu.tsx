import {
  useEffect,
  useLayoutEffect,
  useRef,
  useState,
  type ReactNode,
} from "react";

/**
 * A button that opens a panel under it, at its right edge: a short list, and what can be done
 * with it. It closes on Escape, on a press anywhere else, and from inside, by what is in it.
 */
export function Menu({
  trigger,
  label,
  children,
  width = "w-[min(24rem,calc(100vw-1rem))]",
  look = "inline-flex min-h-8 items-center gap-1.5 rounded-md px-2 text-sm whitespace-nowrap text-muted hover:bg-fill hover:text-fg aria-expanded:bg-fill aria-expanded:text-fg",
  disabled,
}: {
  /** The button's look and contents, given whether the panel is open. */
  trigger: (open: boolean) => ReactNode;
  /** What the button does, as a screen reader says it. */
  label: string;
  /** What is in it, given a way to close it. */
  children: (close: () => void) => ReactNode;
  /** The panel's width: wide for content, narrow for a list of actions. */
  width?: string;
  /** The button's classes: a quiet one by default, or a button's look. */
  look?: string;
  disabled?: boolean;
}) {
  const [open, setOpen] = useState(false);
  const box = useRef<HTMLDivElement>(null);
  const panel = useRef<HTMLDivElement>(null);
  // How far right the panel is moved to stay on screen: hung from its button's right edge, it
  // ran off the left of a phone's.
  const [shift, setShift] = useState(0);
  useLayoutEffect(() => {
    if (!open || !panel.current) return;
    const margin = 8;
    const left = panel.current.getBoundingClientRect().left - shift;
    setShift(left < margin ? margin - left : 0);
    // Measured once per opening; shift is what it is measured against, not why to measure again.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open]);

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
        disabled={disabled}
        onClick={() => setOpen((was) => !was)}
        className={look}
      >
        {trigger(open)}
      </button>
      {open ? (
        <div
          ref={panel}
          role="dialog"
          aria-label={label}
          style={shift ? { transform: `translateX(${shift}px)` } : undefined}
          className={`raised absolute top-full right-0 z-40 mt-1.5 ${width} rounded-lg border border-line bg-bg`}
        >
          {children(() => setOpen(false))}
        </div>
      ) : null}
    </div>
  );
}
