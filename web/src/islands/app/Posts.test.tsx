import { screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";

import type { Post, PostList } from "@app/api/types";
import { Posts } from "@app/islands/app/Posts";
import { mount } from "@app/test/harness";

const totals = { draft: 0, queued: 0, publishing: 0, published: 2, failed: 0 };
const empty: PostList = { posts: [], total: 0, totals };

const getPosts = vi.fn();

vi.mock("@app/api/actions", () => ({
  getPosts: (ask: { status?: string; tag?: string }) => getPosts(ask),
  getAccounts: () =>
    Promise.resolve({ accounts: [{ id: 1, username: "studio" }] }),
  getPlatforms: () => Promise.resolve({ platforms: [] }),
  getPostsById: () => new Promise(() => {}),
}));

afterEach(() => vi.clearAllMocks());

describe("posts", () => {
  it("shows a tab loading as loading, with every tab's count, and not as empty", async () => {
    // The counts answer; the failed tab's list does not, yet.
    getPosts.mockImplementation((ask: { status?: string }) =>
      ask.status ? new Promise(() => {}) : Promise.resolve(empty),
    );
    mount(<Posts tab="failed" open={null} tag={null} />);
    expect(await screen.findByText("2")).toBeTruthy();
    expect(screen.queryByText("Nothing has failed.")).toBeNull();
  });

  it("says a tab is empty once its answer says so", async () => {
    getPosts.mockResolvedValue(empty);
    mount(<Posts tab="failed" open={null} tag={null} />);
    expect(await screen.findByText("Nothing has failed.")).toBeTruthy();
    await waitFor(() =>
      expect(getPosts).toHaveBeenCalledWith(
        expect.objectContaining({ status: "failed" }),
      ),
    );
  });

  it("lists the posts a tag ties together, and leads back to every post", async () => {
    const post: Post = {
      id: "8qw4tz9k",
      account: {
        id: 1,
        platform: "instagram",
        username: "studio",
        picture: "",
        state: "connected",
      },
      kind: "post",
      caption: "Spring",
      status: "published",
      publishAt: 0,
      retryAt: 0,
      attempts: 0,
      author: null,
      created: 0,
      updated: 0,
      published: 0,
      permalink: "https://instagram.com/p/x",
      error: "",
      media: [],
      tags: ["spring sale", "launch"],
      collaborators: [],
      location: "",
      aiGenerated: false,
      version: 1,
      problems: [],
    };
    getPosts.mockResolvedValue({ posts: [post], total: 1, totals });
    mount(<Posts tab="published" open={null} tag="spring sale" />);
    const other = await screen.findByRole("link", { name: "launch" });
    expect(other.getAttribute("href")).toBe("/published?tag=launch");
    expect(
      screen.getByRole("link", { name: "Spring" }).getAttribute("href"),
    ).toBe("/published?tag=spring%20sale&post=8qw4tz9k");
    expect(
      screen.getByRole("link", { name: "Every post" }).getAttribute("href"),
    ).toBe("/published");
    expect(getPosts).toHaveBeenCalledWith(
      expect.objectContaining({ status: "published", tag: "spring sale" }),
    );
  });
});
