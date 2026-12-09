import type { ReactNode } from "react";

/**
 * A choice of a few, side by side, the one chosen raised. Each is a button pressed or not, in a group named for
 * what it chooses.
 */
export function Segmented<T extends string>({
  label,
  value,
  options,
  onChange,
  className = "",
}: {
  label: string;
  value: T;
  /** One not to be had yet is drawn, and says why in its title. */
  options: { value: T; label: ReactNode; disabled?: boolean; title?: string }[];
  onChange: (value: T) => void;
  className?: string;
}) {
  return (
    <div
      className={`flex rounded-md bg-control p-0.5 ${className}`}
      role="group"
      aria-label={label}
    >
      {options.map((o) => (
        <button
          key={o.value}
          type="button"
          aria-pressed={o.value === value}
          disabled={o.disabled}
          title={o.title}
          onClick={() => onChange(o.value)}
          className="inline-flex min-h-7 flex-1 items-center justify-center rounded px-2.5 text-sm text-muted hover:text-fg disabled:cursor-not-allowed disabled:opacity-50 disabled:hover:text-muted aria-pressed:bg-bg aria-pressed:text-fg aria-pressed:shadow-sm"
        >
          {o.label}
        </button>
      ))}
    </div>
  );
}
