import { fireEvent, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { ApiError } from "@app/api/transport";
import type { Account, Platform, Post } from "@app/api/types";
import { PostEditor } from "@app/islands/app/PostEditor";
import { mount } from "@app/test/harness";

const account: Account = {
  id: 1,
  platform: "instagram",
  username: "studio",
  name: "Studio",
  picture: "",
  state: "connected",
  problem: "",
  tokenExpires: 0,
  connected: 0,
  connectedBy: null,
};

const instagram: Platform = {
  id: "instagram",
  name: "Instagram",
  configured: true,
  kinds: [
    { id: "post", name: "Post", available: true },
    { id: "story", name: "Story", available: false },
  ],
  limits: {
    post: {
      caption: 2200,
      hashtags: 30,
      mentions: 20,
      altText: 1000,
      mediaMin: 1,
      mediaMax: 20,
      ratioMin: 0.8,
      ratioMax: 1.91,
      userTags: 20,
      collaborators: 3,
    },
  },
};

const picture = {
  id: "pic",
  url: "/media/pic.jpg",
  width: 1080,
  height: 1080,
  bytes: 1000,
  created: 0,
};

const postPosts = vi.fn();
const postPostsCheck = vi.fn();
const putPostsById = vi.fn();
const putPostsByIdTags = vi.fn();
const getPostsById = vi.fn();
const postMedia = vi.fn();

vi.mock("@app/api/actions", () => ({
  getAccounts: () => Promise.resolve({ accounts: [account] }),
  getPlatforms: () => Promise.resolve({ platforms: [instagram] }),
  getPostsById: (id: number) => getPostsById(id),
  postPosts: (b: unknown) => postPosts(b),
  postPostsCheck: (b: unknown) => postPostsCheck(b),
  putPostsById: (id: number, b: unknown) => putPostsById(id, b),
  putPostsByIdTags: (id: string, t: string[]) => putPostsByIdTags(id, t),
  deletePostsById: () => Promise.resolve(),
  postMedia: (f: File) => postMedia(f),
}));

let onSaved = vi.fn();
let onClose = vi.fn();
beforeEach(() => {
  onSaved = vi.fn();
  onClose = vi.fn();
});
afterEach(() => vi.clearAllMocks());

const saved = (status: Post["status"]): Post => ({
  id: "8qw4tz9k",
  account: {
    id: 1,
    platform: "instagram",
    username: "studio",
    picture: "",
    state: "connected",
  },
  kind: "post",
  caption: "Hello",
  status,
  publishAt: 0,
  retryAt: 0,
  attempts: 0,
  author: null,
  created: 0,
  updated: 0,
  published: 0,
  permalink: "",
  error: "",
  media: [{ ...picture, alt: "", people: [] }],
  tags: [],
  collaborators: [],
  location: "",
  aiGenerated: false,
  version: 1,
  problems: [],
});

async function addPicture() {
  postMedia.mockResolvedValue({ media: picture });
  const input = screen.getByLabelText("Pictures to add");
  fireEvent.change(input, {
    target: { files: [new File(["x"], "a.jpg", { type: "image/jpeg" })] },
  });
  await screen.findByText(/1080 × 1080, 1:1/);
}

/** Adds two pictures, a and b, described as such. */
async function addTwo() {
  postMedia
    .mockResolvedValueOnce({ media: { ...picture, id: "a" } })
    .mockResolvedValueOnce({ media: { ...picture, id: "b" } });
  fireEvent.change(screen.getByLabelText("Pictures to add"), {
    target: {
      files: [
        new File(["a"], "a.jpg", { type: "image/jpeg" }),
        new File(["b"], "b.jpg", { type: "image/jpeg" }),
      ],
    },
  });
  await waitFor(() =>
    expect(screen.getAllByText(/1080 × 1080, 1:1/)).toHaveLength(2),
  );
  fireEvent.change(screen.getByLabelText("Description of picture 1"), {
    target: { value: "a" },
  });
  fireEvent.change(screen.getByLabelText("Description of picture 2"), {
    target: { value: "b" },
  });
}

const order = () =>
  [1, 2].map(
    (n) =>
      (screen.getByLabelText(`Description of picture ${n}`) as HTMLInputElement)
        .value,
  );

describe("the post editor", () => {
  it("saves a new draft with its pictures and caption", async () => {
    postPosts.mockResolvedValue({ post: saved("draft") });
    mount(
      <PostEditor
        tab="queue"
        tag={null}
        open="new"
        onClose={onClose}
        onSaved={onSaved}
      />,
    );
    await screen.findByText("@studio");
    await addPicture();
    fireEvent.change(screen.getByLabelText("Description of picture 1"), {
      target: { value: "A cup" },
    });
    fireEvent.change(screen.getByLabelText("Caption"), {
      target: { value: "Hello #coffee" },
    });
    expect(screen.getByText("13 / 2200 characters")).toBeTruthy();
    expect(screen.getByText("1 / 30 hashtags")).toBeTruthy();
    fireEvent.change(screen.getByLabelText("Tags"), {
      target: { value: "Spring  Sale, launch," },
    });
    fireEvent.click(screen.getByRole("button", { name: "Draft" }));
    fireEvent.click(screen.getByRole("button", { name: "Save draft" }));
    await waitFor(() => expect(onSaved).toHaveBeenCalled());
    expect(postPosts).toHaveBeenCalledWith({
      account: 1,
      kind: "post",
      caption: "Hello #coffee",
      status: "draft",
      publishAt: 0,
      media: [{ id: "pic", alt: "A cup", people: [] }],
      tags: ["spring sale", "launch"],
      collaborators: [],
      location: "",
      aiGenerated: false,
    });
  });

  it("tags somebody where the picture is pressed, and saves who with the rest", async () => {
    postPosts.mockResolvedValue({ post: saved("draft") });
    mount(
      <PostEditor
        tab="queue"
        tag={null}
        open="new"
        onClose={onClose}
        onSaved={onSaved}
      />,
    );
    await screen.findByText("@studio");
    await addPicture();
    fireEvent.click(screen.getByRole("button", { name: "Tag people" }));
    const at = await screen.findByRole("button", { name: "Tag somebody here" });
    at.getBoundingClientRect = () =>
      ({ left: 0, top: 0, width: 200, height: 200 }) as DOMRect;
    fireEvent.click(at, { clientX: 50, clientY: 150 });
    fireEvent.change(screen.getByLabelText("Username of person 1"), {
      target: { value: "@ada" },
    });
    fireEvent.click(screen.getByRole("button", { name: "Done" }));
    expect(
      await screen.findByRole("button", { name: "1 tagged" }),
    ).toBeTruthy();

    fireEvent.change(screen.getByLabelText("Collaborators"), {
      target: { value: "@Bob, carol" },
    });
    fireEvent.change(screen.getByLabelText("Location"), {
      target: { value: "123456789" },
    });
    fireEvent.click(screen.getByLabelText(/Made with AI/));
    fireEvent.click(screen.getByRole("button", { name: "Draft" }));
    fireEvent.click(screen.getByRole("button", { name: "Save draft" }));
    await waitFor(() => expect(onSaved).toHaveBeenCalled());
    expect(postPosts.mock.calls[0]![0]).toMatchObject({
      media: [{ id: "pic", people: [{ username: "ada", x: 0.25, y: 0.75 }] }],
      collaborators: ["bob", "carol"],
      location: "123456789",
      aiGenerated: true,
    });
  });

  it("checks the post as it is here, unsaved, and says how it went", async () => {
    postPostsCheck.mockResolvedValue({
      ok: true,
      steps: [
        {
          name: "Rules",
          ok: true,
          said: "No problems found.",
        },
        {
          name: "Instagram",
          ok: true,
          said: "Instagram accepted the post: 1 picture. Nothing was published.",
        },
      ],
    });
    mount(
      <PostEditor
        tab="queue"
        tag={null}
        open="new"
        onClose={onClose}
        onSaved={onSaved}
      />,
    );
    await screen.findByText("@studio");
    await addPicture();
    fireEvent.change(screen.getByLabelText("Caption"), {
      target: { value: "Not saved yet" },
    });
    fireEvent.click(screen.getByRole("button", { name: "Check" }));
    expect(
      await screen.findByText(
        "Instagram accepted the post: 1 picture. Nothing was published.",
      ),
    ).toBeTruthy();
    expect(postPostsCheck).toHaveBeenCalledWith(
      expect.objectContaining({
        caption: "Not saved yet",
        media: [expect.objectContaining({ id: "pic" })],
      }),
    );
    expect(postPosts).not.toHaveBeenCalled();
  });

  it("starts a post written from a tag's list with that tag", async () => {
    mount(
      <PostEditor
        tab="queue"
        tag="launch"
        open="new"
        onClose={onClose}
        onSaved={onSaved}
      />,
    );
    await screen.findByText("@studio");
    expect((screen.getByLabelText("Tags") as HTMLInputElement).value).toBe(
      "launch",
    );
  });

  it("changes a published post's tags, and nothing else of it", async () => {
    const out = {
      ...saved("published"),
      tags: ["launch"],
      permalink: "https://instagram.com/p/x",
    };
    getPostsById.mockResolvedValue({ post: out });
    putPostsByIdTags.mockResolvedValue({
      post: { ...out, tags: ["launch", "x twin"] },
    });
    mount(
      <PostEditor
        tab="published"
        tag={null}
        open="8qw4tz9k"
        onClose={onClose}
        onSaved={onSaved}
      />,
    );
    const tag = await screen.findByRole("link", { name: "launch" });
    expect(tag.getAttribute("href")).toBe("/published?tag=launch");
    fireEvent.click(screen.getByRole("button", { name: "Change tags…" }));
    const field = await screen.findByLabelText("Tags");
    expect((field as HTMLInputElement).value).toBe("launch");
    fireEvent.change(field, { target: { value: "launch, X Twin" } });
    fireEvent.click(screen.getByRole("button", { name: "Save" }));
    await waitFor(() =>
      expect(putPostsByIdTags).toHaveBeenCalledWith("8qw4tz9k", [
        "launch",
        "x twin",
      ]),
    );
    await waitFor(() => expect(screen.queryByLabelText("Tags")).toBeNull());
  });

  it("queues one at once when Now is chosen", async () => {
    postPosts.mockResolvedValue({ post: saved("queued") });
    mount(
      <PostEditor
        tab="queue"
        tag={null}
        open="new"
        onClose={onClose}
        onSaved={onSaved}
      />,
    );
    await screen.findByText("@studio");
    await addPicture();
    fireEvent.click(screen.getByRole("button", { name: "Now" }));
    fireEvent.click(screen.getByRole("button", { name: "Publish now" }));
    await waitFor(() => expect(onSaved).toHaveBeenCalled());
    expect(postPosts.mock.calls[0]![0]).toMatchObject({
      status: "queued",
      publishAt: 0,
    });
  });

  it("lists each reason Instagram would refuse a post", async () => {
    postPosts.mockRejectedValue(
      new ApiError(422, "not_publishable", "Two things.", [
        "An Instagram post has a picture.",
        "The caption is too long.",
      ]),
    );
    mount(
      <PostEditor
        tab="queue"
        tag={null}
        open="new"
        onClose={onClose}
        onSaved={onSaved}
      />,
    );
    await screen.findByText("@studio");
    fireEvent.click(screen.getByRole("button", { name: "Now" }));
    fireEvent.click(screen.getByRole("button", { name: "Publish now" }));
    expect(
      await screen.findByText("An Instagram post has a picture."),
    ).toBeTruthy();
    expect(screen.getByText("The caption is too long.")).toBeTruthy();
    expect(onSaved).not.toHaveBeenCalled();
  });

  it("offers a story without letting it be chosen yet", async () => {
    mount(
      <PostEditor
        tab="queue"
        tag={null}
        open="new"
        onClose={onClose}
        onSaved={onSaved}
      />,
    );
    const story = await screen.findByRole("button", { name: "Story" });
    expect((story as HTMLButtonElement).disabled).toBe(true);
  });

  it("shows a published post without letting it be changed", async () => {
    getPostsById.mockResolvedValue({
      post: { ...saved("published"), permalink: "https://instagram.com/p/x" },
    });
    mount(
      <PostEditor
        tab="queue"
        tag={null}
        open="8qw4tz9k"
        onClose={onClose}
        onSaved={onSaved}
      />,
    );
    expect(await screen.findByText("See it on Instagram")).toBeTruthy();
    expect(screen.getByText("8qw4tz9k")).toBeTruthy();
    expect(screen.queryByLabelText("Caption")).toBeNull();
  });

  it("takes pictures dropped on it", async () => {
    postMedia.mockResolvedValue({ media: picture });
    mount(
      <PostEditor
        tab="queue"
        tag={null}
        open="new"
        onClose={onClose}
        onSaved={onSaved}
      />,
    );
    await screen.findByText("@studio");
    const form = document.getElementById("post")!;
    const file = new File(["x"], "a.png", { type: "image/png" });
    const note = new File(["x"], "notes.txt", { type: "text/plain" });
    fireEvent.drop(form, {
      dataTransfer: { types: ["Files"], files: [file, note] },
    });
    await screen.findByText(/1080 × 1080, 1:1/);
    expect(postMedia).toHaveBeenCalledTimes(1);
    expect(postMedia).toHaveBeenCalledWith(file);
  });

  it("takes a picture pasted, and leaves text pasted into the caption alone", async () => {
    postMedia.mockResolvedValue({ media: picture });
    mount(
      <PostEditor
        tab="queue"
        tag={null}
        open="new"
        onClose={onClose}
        onSaved={onSaved}
      />,
    );
    await screen.findByText("@studio");
    const file = new File(["x"], "image.png", { type: "image/png" });
    const caption = screen.getByLabelText("Caption");
    fireEvent.paste(caption, {
      clipboardData: { files: [file], getData: () => "Some words copied" },
    });
    expect(postMedia).not.toHaveBeenCalled();
    fireEvent.paste(caption, {
      clipboardData: { files: [file], getData: () => "image.png" },
    });
    await screen.findByText(/1080 × 1080, 1:1/);
    expect(postMedia).toHaveBeenCalledWith(file);
  });

  it("moves a picture with the arrow keys on its handle", async () => {
    mount(
      <PostEditor
        tab="queue"
        tag={null}
        open="new"
        onClose={onClose}
        onSaved={onSaved}
      />,
    );
    await screen.findByText("@studio");
    await addTwo();
    fireEvent.keyDown(screen.getByLabelText("Move picture 1"), {
      key: "ArrowDown",
    });
    expect(order()).toEqual(["b", "a"]);
  });

  it("moves a picture dragged by its handle below another", async () => {
    mount(
      <PostEditor
        tab="queue"
        tag={null}
        open="new"
        onClose={onClose}
        onSaved={onSaved}
      />,
    );
    await screen.findByText("@studio");
    await addTwo();
    // jsdom lays nothing out: each row is given a place, a hundred pixels high.
    [1, 2].forEach((n, i) => {
      const row = screen.getByLabelText(`Move picture ${n}`).parentElement!;
      row.getBoundingClientRect = () =>
        ({ top: i * 100, height: 100, bottom: i * 100 + 100 }) as DOMRect;
    });
    fireEvent(
      screen.getByLabelText("Move picture 1"),
      new MouseEvent("pointerdown", { bubbles: true, button: 0 }),
    );
    window.dispatchEvent(new MouseEvent("pointermove", { clientY: 180 }));
    window.dispatchEvent(new MouseEvent("pointerup"));
    await waitFor(() => expect(order()).toEqual(["b", "a"]));
  });

  it("says a picture Instagram would not take the shape of is cropped", async () => {
    postMedia.mockResolvedValue({
      media: { ...picture, width: 1440, height: 2793 },
    });
    mount(
      <PostEditor
        tab="queue"
        tag={null}
        open="new"
        onClose={onClose}
        onSaved={onSaved}
      />,
    );
    await screen.findByText("@studio");
    fireEvent.change(screen.getByLabelText("Pictures to add"), {
      target: { files: [new File(["x"], "tall.jpg", { type: "image/jpeg" })] },
    });
    expect(
      await screen.findByText(
        /1440 × 2793, 1:1.94 · cropped to 4:5 when published/,
      ),
    ).toBeTruthy();
  });

  it("says in its header the post was changed elsewhere, and reloads it as it is now", async () => {
    getPostsById.mockResolvedValue({ post: saved("draft") });
    const { client } = mount(
      <PostEditor
        tab="drafts"
        tag={null}
        open="8qw4tz9k"
        onClose={onClose}
        onSaved={onSaved}
      />,
    );
    const caption = (await screen.findByLabelText(
      "Caption",
    )) as HTMLTextAreaElement;
    expect(caption.value).toBe("Hello");
    expect(screen.queryByRole("status")).toBeNull();

    // An agent changes it.
    getPostsById.mockResolvedValue({
      post: { ...saved("draft"), caption: "The agent's", version: 2 },
    });
    await client.refetchQueries();
    expect((await screen.findByRole("status")).textContent).toContain(
      "Content changed.",
    );
    expect(caption.value).toBe("Hello");
    fireEvent.click(screen.getByRole("button", { name: "Reload" }));
    await waitFor(() =>
      expect(
        (screen.getByLabelText("Caption") as HTMLTextAreaElement).value,
      ).toBe("The agent's"),
    );
    expect(screen.queryByRole("status")).toBeNull();
  });

  it("offers to overwrite a change made elsewhere that a save was refused over", async () => {
    getPostsById.mockResolvedValue({ post: saved("draft") });
    putPostsById
      .mockRejectedValueOnce(
        new ApiError(409, "changed", "Not saved: the post was changed."),
      )
      .mockResolvedValueOnce({ post: saved("draft") });
    mount(
      <PostEditor
        tab="drafts"
        tag={null}
        open="8qw4tz9k"
        onClose={onClose}
        onSaved={onSaved}
      />,
    );
    fireEvent.change(await screen.findByLabelText("Caption"), {
      target: { value: "Mine" },
    });
    fireEvent.click(screen.getByRole("button", { name: "Save draft" }));
    fireEvent.click(
      await screen.findByRole("button", { name: "Overwrite anyway" }),
    );
    await waitFor(() => expect(onSaved).toHaveBeenCalled());
    expect(putPostsById.mock.calls[0]![1]).toMatchObject({
      caption: "Mine",
      version: 1,
    });
    expect(putPostsById.mock.calls[1]![1]).toMatchObject({ caption: "Mine" });
    expect(putPostsById.mock.calls[1]![1].version).toBeUndefined();
  });
});
