import { newKind, opening, parse, paths } from "@app/islands/app/route";

describe("route", () => {
  it("reads each tab, with a post open or not", () => {
    expect(parse("/")).toEqual({
      page: "posts",
      tab: "queue",
      open: null,
      tag: null,
    });
    expect(parse("/drafts?post=new")).toEqual({
      page: "posts",
      tab: "drafts",
      open: "new",
      tag: null,
    });
    expect(parse("/failed?post=8qw4tz9k")).toEqual({
      page: "posts",
      tab: "failed",
      open: "8qw4tz9k",
      tag: null,
    });
  });

  it("reads the tag the posts listed have", () => {
    expect(parse("/published?tag=spring%20sale&post=8qw4tz9k")).toEqual({
      page: "posts",
      tab: "published",
      open: "8qw4tz9k",
      tag: "spring sale",
    });
    expect(parse("/?tag=+")).toMatchObject({ tag: null });
  });

  it("opens the post a letter links to over the queue", () => {
    expect(parse("/posts/8QW4TZ9K")).toEqual({
      page: "posts",
      tab: "queue",
      open: "8qw4tz9k",
      tag: null,
    });
  });

  it("reads a new post's kind", () => {
    expect(parse("/?post=new-reel")).toMatchObject({ open: "new-reel" });
    expect(newKind("new")).toBe("post");
    expect(newKind("new-story")).toBe("story");
    expect(newKind("8qw4tz9k")).toBeNull();
    expect(opening("reel")).toBe("new-reel");
    expect(parse("/?post=new-carousel")).toMatchObject({ open: null });
  });

  it("writes back what it reads", () => {
    for (const address of [
      "/",
      "/drafts?post=new",
      "/?post=new-story",
      "/published?post=8qw4tz9k",
      "/drafts?tag=spring%20sale%2Bmore&post=new",
    ]) {
      const route = parse(address);
      if (route.page !== "posts") throw new Error(address);
      expect(paths.posts(route.tab, route.open, route.tag)).toBe(address);
    }
  });

  it("knows no other address", () => {
    expect(parse("/nope")).toEqual({ page: "missing" });
    expect(parse("/drafts?post=12")).toEqual({
      page: "posts",
      tab: "drafts",
      open: null,
      tag: null,
    });
  });
});
