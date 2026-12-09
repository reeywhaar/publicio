import { useState } from "react";
import { useQuery } from "@tanstack/react-query";

import { getAccounts, getPosts } from "@app/api/actions";
import { qk } from "@app/api/keys";
import type { Post, Status } from "@app/api/types";
import { Button, buttonLook } from "@app/components/Button";
import { CopyButton } from "@app/components/CopyButton";
import { Dummy } from "@app/components/Dummy";
import { Thumb } from "@app/components/Thumb";
import { Frame } from "@app/components/Frame";
import {
  ChevronDownIcon,
  CrossIcon,
  ExternalIcon,
  ImageIcon,
} from "@app/components/icons/Icon";
import { Menu } from "@app/components/Menu";
import { counted, playTime, until, when } from "@app/format";
import { Link } from "@app/islands/app/Link";
import { PostEditor } from "@app/islands/app/PostEditor";
import { TagLink } from "@app/islands/app/TagLink";
import {
  go,
  opening,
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
          <Menu
            label="New"
            width="w-40"
            look={buttonLook("solid")}
            disabled={none}
            trigger={() => (
              <>
                New <ChevronDownIcon />
              </>
            )}
          >
            {(close) => (
              <div className="flex flex-col p-1 text-sm">
                {newKinds.map(([kind, name]) => (
                  <button
                    key={kind}
                    type="button"
                    onClick={() => {
                      close();
                      go(paths.posts(tab, opening(kind), tag));
                    }}
                    className="rounded-md px-3 py-2 text-left hover:bg-fill"
                  >
                    {name}
                  </button>
                ))}
              </div>
            )}
          </Menu>
        </div>
      </div>

      {none ? (
        <div className="flex flex-col items-start gap-3 rounded-lg border border-line bg-bg p-4 text-sm">
          <p>Connect an Instagram account to start posting.</p>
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
        <div className="grid grid-cols-2 gap-3 sm:grid-cols-3 lg:grid-cols-4">
          {Array.from({ length: 4 }, (_, i) => (
            <Dummy key={i} className="aspect-2/3 w-full rounded-lg" />
          ))}
        </div>
      ) : list.length === 0 ? (
        <p className="text-sm text-muted">
          {tag ? `No posts tagged ${tag}.` : emptyWords[tab]}
        </p>
      ) : (
        <ul className="grid grid-cols-2 gap-3 sm:grid-cols-3 lg:grid-cols-4">
          {list.map((p) => (
            <PostCard key={p.id} post={p} tab={tab} tag={tag} />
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

/** What a new post can be, as the New menu lists them. */
const newKinds = [
  ["post", "Post"],
  ["story", "Story"],
  ["reel", "Reel"],
] as const;

const emptyWords: Record<Tab, string> = {
  queue: "Nothing scheduled.",
  drafts: "No drafts.",
  published: "Nothing published yet.",
  failed: "No failed posts.",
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
 * A post in the grid. Its caption is the link to it, stretched over the whole card, so the card
 * opens it wherever it is pressed but on its tags and its permalink, which lie above: a link
 * inside a link is neither.
 */
function PostCard({ post: p, tab, tag }: { post: Post; tab: Tab; tag: Tag }) {
  const first = p.media[0];
  const badge =
    "absolute rounded bg-black/60 px-1.5 py-0.5 text-[11px] text-white tabular-nums";
  return (
    <li className="relative flex flex-col overflow-hidden rounded-lg border border-line bg-bg hover:border-faint">
      {/* In Instagram's grid shape; a story or a reel's tall frame is cut about its middle. */}
      <span className="relative flex aspect-4/5 items-center justify-center bg-fill">
        {first ? (
          <Thumb
            url={first.url}
            video={first.kind === "video"}
            alt={first.alt}
            lazy
            className="size-full object-cover"
          />
        ) : (
          <ImageIcon className="size-8 text-faint" />
        )}
        {/* A story without a caption is called one where its caption would be. */}
        {p.kind === "reel" || (p.kind === "story" && p.caption) ? (
          <span className={`${badge} top-2 left-2`}>
            {p.kind === "story" ? "Story" : "Reel"}
          </span>
        ) : null}
        {p.media.length > 1 ? (
          <span className={`${badge} right-2 bottom-2`}>{p.media.length}</span>
        ) : first?.kind === "video" ? (
          <span className={`${badge} right-2 bottom-2`}>
            {playTime(first.durationMs)}
          </span>
        ) : null}
      </span>
      <span className="flex min-w-0 flex-1 flex-col gap-1.5 p-3">
        <Link
          href={paths.posts(tab, p.id, tag)}
          className="line-clamp-2 text-sm break-words after:absolute after:inset-0"
        >
          {p.caption || (
            <span className="text-faint">
              {p.kind === "story" ? "Story" : "No caption"}
            </span>
          )}
        </Link>
        <span className="flex flex-col text-xs text-muted">
          <span className="truncate font-medium text-fg">
            @{p.account.username}
          </span>
          <Moment post={p} />
        </span>
        {p.status === "failed" && p.error ? (
          <span className="line-clamp-3 text-xs text-accent">{p.error}</span>
        ) : p.status === "queued" && p.retryAt > p.publishAt ? (
          <span className="line-clamp-3 text-xs text-warn">
            Failed {counted(p.attempts, "time", "times")}, retrying{" "}
            {until(p.retryAt)}: {p.error}
          </span>
        ) : p.problems.length ? (
          <span className="line-clamp-3 text-xs text-warn">
            {p.status === "draft" ? "Can't be scheduled: " : ""}
            {p.problems[0]}
            {p.problems.length > 1
              ? ` (and ${p.problems.length - 1} more)`
              : ""}
          </span>
        ) : null}
        {p.tags.length ? (
          <span className="flex flex-wrap gap-1">
            {p.tags.map((t) => (
              <TagLink key={t} tag={t} href={paths.posts(tab, null, t)} />
            ))}
          </span>
        ) : null}
        {/* At the foot, whatever is above it. */}
        <span className="mt-auto flex items-center justify-between gap-2 pt-1 text-xs">
          {/* Raised over the link, as the tags are: the id is selected or copied here, to hand
              to somebody or an agent, without the post opening. */}
          <span className="relative inline-flex items-center gap-1 font-mono text-faint">
            {p.id}
            <CopyButton text={p.id} label={`the id of ${p.id}`} />
          </span>
          {p.permalink ? (
            <a
              href={p.permalink}
              target="_blank"
              rel="noreferrer"
              className="relative inline-flex items-center gap-1 text-muted underline-offset-2 hover:text-fg hover:underline"
            >
              Instagram <ExternalIcon />
            </a>
          ) : null}
        </span>
      </span>
    </li>
  );
}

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
          {p.publishAt ? `, scheduled for ${when(p.publishAt)}` : ""}
        </span>
      );
  }
}
