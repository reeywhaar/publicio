import { Link } from "@app/islands/app/Link";

/** A tag, to the posts that have it. Raised, so it lies above a row's link stretched under it. */
export function TagLink({ tag, href }: { tag: string; href: string }) {
  return (
    <Link
      href={href}
      title={`Posts tagged ${tag}`}
      className="relative rounded bg-fill px-1.5 text-xs text-muted hover:text-fg"
    >
      {tag}
    </Link>
  );
}
