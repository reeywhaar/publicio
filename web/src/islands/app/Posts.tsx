import { useState } from "react";
import { useQuery } from "@tanstack/react-query";

import { getAccounts, getPosts } from "@app/api/actions";
import { qk } from "@app/api/keys";
import type { Post, Status } from "@app/api/types";
import { Button, buttonLook } from "@app/components/Button";
import { DummyRows } from "@app/components/Dummy";
import { Frame } from "@app/components/Frame";
import { CrossIcon, ExternalIcon, ImageIcon } from "@app/components/icons/Icon";
import { counted, until, when } from "@app/format";
import { Link } from "@app/islands/app/Link";
import { PostEditor } from "@app/islands/app/PostEditor";
import { TagLink } from "@app/islands/app/TagLink";
import {
  go,
  paths,
  tabs,
  type Open,
  type Tab,
  type Tag,
} from "@app/islands/app/route";

const statusesOf: Record<Tab, Status[]> = {
  queue: ["queued", "publishing"],
  drafts: ["draft"],
  published: ["published"],
  failed: ["failed"],
};

const tabNames: Record<Tab, string> = {
  queue: "Queue",
  drafts: "Drafts",
  published: "Published",
  failed: "Failed",
};

const page = 50;

/**
 * The posts: what is queued, soonest first, and drafts, what went out and what did not, each
 * opening in the editor; those with a tag, or all. The queue is read again while it is looked
 * at, so a post going out says so.
 */
export function Posts({ tab, open, tag }: { tab: Tab; open: Open; tag: Tag }) {
  // A page of another tab's list, or another tag's, starts from its first.
  const where = `${tab} ${tag ?? ""}`;
  const [paged, setPaged] = useState({ where, offset: 0 });
  const offset = paged.where === where ? paged.offset : 0;
  const setOffset = (n: number) => setPaged({ where, offset: n });
  const status = statusesOf[tab].join(",");
  const posts = useQuery({
    queryKey: qk.postList(status, tag ?? "", offset),
    queryFn: ({ signal }) =>
      getPosts({ status, tag: tag ?? undefined, limit: page, offset }, signal),
    refetchInterval: tab === "queue" ? 10_000 : false,
  });
  // The tabs' counts, asked for on their own: they are every tab's, and a tab whose list is still
  // on its way has them all the same. Another tag's stay until its own come, so the tabs do not
  // lose their counts and shift for the moment between.
  const tally = useQuery({
    queryKey: qk.postTotals(tag ?? ""),
    queryFn: ({ signal }) =>
      getPosts({ tag: tag ?? undefined, limit: 1 }, signal),
    select: (d) => d.totals,
    placeholderData: (previous) => previous,
    refetchInterval: 10_000,
  });
  const accounts = useQuery({ queryKey: qk.accounts, queryFn: getAccounts });
  const none = accounts.data?.accounts.length === 0;
  const list = posts.data?.posts ?? [];
  const totals = tally.data;
  const total = posts.data?.total ?? 0;

  return (
    <Frame>
      <div className="flex flex-wrap items-center gap-3">
        <nav className="flex flex-1 gap-0.5" aria-label="Posts by status">
          {tabs.map((t) => {
            const n = totals
              ? statusesOf[t].reduce((sum, st) => sum + totals[st], 0)
              : null;
            return (
              <Link
                key={t}
                href={paths.posts(t, null, tag)}
                aria-current={t === tab ? "page" : undefined}
                className="inline-flex min-h-8 items-center gap-1.5 rounded-md px-2 text-sm text-muted hover:bg-fill hover:text-fg aria-[current=page]:bg-fill aria-[current=page]:text-fg"
              >
                {tabNames[t]}
                {n ? (
                  <span
                    className={`text-xs tabular-nums ${t === "failed" ? "text-accent" : "text-faint"}`}
                  >
                    {n}
                  </span>
                ) : null}
              </Link>
            );
          })}
        </nav>
        {/* Together, and at the right edge, on the tabs' line or under it. */}
        <div className="ml-auto flex items-center gap-3">
          {tag ? (
            <span className="inline-flex min-h-8 items-center rounded-md bg-fill pl-2 text-sm">
              {tag}
              <Link
                href={paths.posts(tab)}
                aria-label="Every post"
                title="Every post"
                className="rounded-md p-1.5 text-faint hover:text-fg"
              >
                <CrossIcon />
              </Link>
            </span>
          ) : null}
          <Button
            variant="solid"
            disabled={none}
            onClick={() => go(paths.posts(tab, "new", tag))}
          >
            New post
          </Button>
        </div>
      </div>

      {none ? (
        <div className="flex flex-col items-start gap-3 rounded-lg border border-line bg-bg p-4 text-sm">
          <p>
            Posts go to an account. Connect an Instagram account first, and
            write the first post here.
          </p>
          <Link href={paths.accounts} className={buttonLook("quiet")}>
            Go to Accounts
          </Link>
        </div>
      ) : posts.isError ? (
        <div className="flex flex-wrap items-center gap-3">
          <p className="text-sm text-accent">The posts could not be read.</p>
          <Button onClick={() => posts.refetch()}>Try again</Button>
        </div>
      ) : posts.isPending ? (
        <DummyRows count={4} className="[&>*]:h-20" />
      ) : list.length === 0 ? (
        <p className="text-sm text-muted">
          {tag ? `Nothing here is tagged ${tag}.` : emptyWords[tab]}
        </p>
      ) : (
        <ul className="flex flex-col divide-y divide-line rounded-lg border border-line bg-bg">
          {list.map((p) => (
            <PostRow key={p.id} post={p} tab={tab} tag={tag} />
          ))}
        </ul>
      )}

      {total > page ? (
        <div className="flex items-center gap-3 text-sm text-muted">
          <Button
            disabled={offset === 0}
            onClick={() => setOffset(Math.max(0, offset - page))}
          >
            Previous
          </Button>
          <span className="tabular-nums">
            {offset + 1}–{Math.min(offset + page, total)} of {total}
          </span>
          <Button
            disabled={offset + page >= total}
            onClick={() => setOffset(offset + page)}
          >
            Next
          </Button>
        </div>
      ) : null}

      <PostEditor
        open={open}
        tab={tab}
        tag={tag}
        onClose={() => go(paths.posts(tab, null, tag))}
        onSaved={(p) => go(paths.posts(tabOf(p.status), null, tag), true)}
      />
    </Frame>
  );
}

const emptyWords: Record<Tab, string> = {
  queue:
    "Nothing is queued. A post queued for later waits here until its time.",
  drafts: "No drafts.",
  published: "Nothing has been published from here yet.",
  failed: "Nothing has failed.",
};

/** The tab a post is listed under. */
export function tabOf(status: Status): Tab {
  switch (status) {
    case "draft":
      return "drafts";
    case "published":
      return "published";
    case "failed":
      return "failed";
    default:
      return "queue";
  }
}

/**
 * A post in the list. Its caption is the link to it, stretched over the whole row, so the row
 * opens it wherever it is pressed but on its tags and its permalink, which lie above: a link
 * inside a link is neither.
 */
function PostRow({ post: p, tab, tag }: { post: Post; tab: Tab; tag: Tag }) {
  const first = p.media[0];
  return (
    <li className="relative flex items-center hover:bg-fill/50">
      <div className="flex min-w-0 flex-1 items-start gap-3 py-3 pl-(--h-padding)">
        <span className="relative size-16 shrink-0 overflow-hidden rounded-md bg-fill">
          {first ? (
            <img
              src={first.url}
              alt={first.alt}
              loading="lazy"
              className="size-full object-cover"
            />
          ) : (
            <ImageIcon className="m-auto mt-5 size-6 text-faint" />
          )}
          {p.media.length > 1 ? (
            <span className="absolute right-1 bottom-1 rounded bg-black/60 px-1 text-[10px] text-white tabular-nums">
              {p.media.length}
            </span>
          ) : null}
        </span>
        <span className="flex min-w-0 flex-1 flex-col gap-1">
          <Link
            href={paths.posts(tab, p.id, tag)}
            className="line-clamp-2 text-sm break-words after:absolute after:inset-0"
          >
            {p.caption || <span className="text-faint">No caption</span>}
          </Link>
          <span className="flex flex-wrap items-center gap-x-2 gap-y-0.5 text-xs text-muted">
            <span className="font-mono text-faint">{p.id}</span>
            <span className="font-medium text-fg">@{p.account.username}</span>
            <Moment post={p} />
            {p.author ? <span>by {p.author.username}</span> : null}
            {p.tags.map((t) => (
              <TagLink key={t} tag={t} href={paths.posts(tab, null, t)} />
            ))}
          </span>
          {p.status === "failed" && p.error ? (
            <span className="text-xs text-accent">{p.error}</span>
          ) : p.status === "queued" && p.retryAt > p.publishAt ? (
            <span className="text-xs text-warn">
              Tried {counted(p.attempts, "time", "times")}, and tried again{" "}
              {until(p.retryAt)}: {p.error}
            </span>
          ) : p.problems.length ? (
            <span className="text-xs text-warn">
              {p.status === "draft" ? "Before it can be queued: " : ""}
              {p.problems[0]}
              {p.problems.length > 1
                ? ` (and ${p.problems.length - 1} more)`
                : ""}
            </span>
          ) : null}
        </span>
      </div>
      {p.permalink ? (
        <a
          href={p.permalink}
          target="_blank"
          rel="noreferrer"
          className="relative inline-flex shrink-0 items-center gap-1 px-(--h-padding) py-3 text-xs text-muted underline-offset-2 hover:text-fg hover:underline"
        >
          Instagram <ExternalIcon />
        </a>
      ) : (
        <span className="w-(--h-padding) shrink-0" />
      )}
    </li>
  );
}

/** When a post goes, went, or was last touched, as its status says. */
function Moment({ post: p }: { post: Post }) {
  switch (p.status) {
    case "publishing":
      return <span className="text-brand">publishing now…</span>;
    case "queued":
      return <span>{when(p.publishAt)}</span>;
    case "published":
      return <span>published {when(p.published)}</span>;
    case "failed":
      return <span>due {when(p.publishAt)}</span>;
    case "draft":
      return (
        <span>
          edited {when(p.updated)}
          {p.publishAt ? `, meant for ${when(p.publishAt)}` : ""}
        </span>
      );
  }
}
