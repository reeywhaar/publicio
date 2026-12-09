import { useEffect, useState } from "react";

import { copy } from "@app/clipboard";
import { CheckIcon, CopyIcon } from "@app/components/icons/Icon";

/** Copies text, and says so for a moment: only when it worked. */
export function CopyButton({
  text,
  label,
  className = "",
}: {
  text: string;
  /** What is copied, as a screen reader says it: "Copy {label}". */
  label: string;
  className?: string;
}) {
  const [copied, setCopied] = useState(false);
  useEffect(() => {
    if (!copied) return;
    const t = setTimeout(() => setCopied(false), 1500);
    return () => clearTimeout(t);
  }, [copied]);

  return (
    <button
      type="button"
      aria-label={copied ? `Copied ${label}` : `Copy ${label}`}
      title={copied ? "Copied" : "Copy"}
      onClick={async () => setCopied(await copy(text))}
      className={`flex shrink-0 rounded p-0.5 text-faint hover:bg-control-hover hover:text-fg ${className}`}
    >
      {copied ? <CheckIcon className="text-brand" /> : <CopyIcon />}
    </button>
  );
}
