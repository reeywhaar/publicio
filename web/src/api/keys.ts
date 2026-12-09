/** Every query key, in one object, so what one change makes stale is found by prefix. */
export const qk = {
  me: ["me"] as const,
  sessions: ["sessions"] as const,
  users: ["users"] as const,
  tokens: ["tokens"] as const,
  relay: ["relay"] as const,
  proxy: ["proxy"] as const,
  platforms: ["platforms"] as const,
  accounts: ["accounts"] as const,
  /** Every list of posts, for a change to one to make stale by prefix. */
  posts: ["posts"] as const,
  /** How many posts there are in each status, for the tabs, whichever tab is shown. */
  postTotals: (tag: string) => ["posts", "totals", tag] as const,
  postList: (status: string, tag: string, offset: number) =>
    ["posts", "list", status, tag, offset] as const,
  post: (id: string) => ["posts", "one", id] as const,
};
