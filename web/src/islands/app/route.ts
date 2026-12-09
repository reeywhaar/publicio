import { useMemo, useSyncExternalStore } from "react";

/**
 * Where the app is, read from the address bar and nowhere else, so a reload or a copied link
 * lands on the same thing: a list of posts, those with a tag or all, with one open in the editor
 * or not.
 */
export type Tab = "queue" | "drafts" | "published" | "failed";

/** In the order a post goes through them: written, queued, then out or not. */
export const tabs: Tab[] = ["drafts", "queue", "published", "failed"];

/**
 * The post open in the editor: one by id, a new one of a kind, or none. A new post is "new", a
 * new story "new-story", a new reel "new-reel".
 */
export type Open = string | null;

/** What "new" an address says, and what it is a new one of. */
const fresh: Record<string, string> = {
  new: "post",
  "new-story": "story",
  "new-reel": "reel",
};

/** The kind of post an open new one is, or null when it is one by id, or none. */
export function newKind(open: Open): string | null {
  return open !== null ? (fresh[open] ?? null) : null;
}

/** Where a new post of a kind is opened. */
export function opening(kind: string): Open {
  return kind === "post" ? "new" : `new-${kind}`;
}

/** A post's id, as an address may hold it typed: eight characters of Crockford's base32. */
const postID = /^[0-9a-hjkmnp-tv-z]{8}$/;

/** The tag the posts listed have, or null for every post. */
export type Tag = string | null;

export type Route =
  | { page: "posts"; tab: Tab; open: Open; tag: Tag }
  | { page: "accounts" }
  | { page: "settings" }
  | { page: "missing" };

const tabPaths: Record<Tab, string> = {
  queue: "/",
  drafts: "/drafts",
  published: "/published",
  failed: "/failed",
};

export const paths = {
  posts: (tab: Tab = "queue", open: Open = null, tag: Tag = null) => {
    const params = new URLSearchParams();
    if (tag) params.set("tag", tag);
    if (open !== null) params.set("post", open);
    const search = params.toString().replaceAll("+", "%20");
    return tabPaths[tab] + (search ? `?${search}` : "");
  },
  accounts: "/accounts",
  settings: "/settings",
};

function openOf(value: string | null): Open {
  if (value && value in fresh) return value;
  const id = value?.toLowerCase();
  return id && postID.test(id) ? id : null;
}

/** A route from an address: its path, and its query for the post open. */
export function parse(address: string): Route {
  const at = address.indexOf("?");
  const path = at < 0 ? address : address.slice(0, at);
  const params = new URLSearchParams(at < 0 ? "" : address.slice(at + 1));
  const open = openOf(params.get("post"));
  const tag = params.get("tag")?.trim() || null;
  for (const tab of tabs) {
    if (path === tabPaths[tab]) return { page: "posts", tab, open, tag };
  }
  // What a letter links to: one post, over the queue.
  const post = /^\/posts\/([^/]+)$/.exec(path);
  const opened = post ? openOf(post[1]!) : null;
  if (opened && !newKind(opened)) {
    return { page: "posts", tab: "queue", open: opened, tag: null };
  }
  if (path === paths.accounts) return { page: "accounts" };
  if (path === paths.settings) return { page: "settings" };
  return { page: "missing" };
}

const listeners = new Set<() => void>();

function subscribe(listener: () => void) {
  listeners.add(listener);
  window.addEventListener("popstate", listener);
  return () => {
    listeners.delete(listener);
    window.removeEventListener("popstate", listener);
  };
}

const here = () => window.location.pathname + window.location.search;

/** Moves within the island, as a link does, without loading another document. */
export function go(address: string, replace = false) {
  if (address === here()) return;
  if (replace) window.history.replaceState(null, "", address);
  else window.history.pushState(null, "", address);
  for (const listener of listeners) listener();
}

export function useRoute(): Route {
  const address = useSyncExternalStore(subscribe, here);
  return useMemo(() => parse(address), [address]);
}
