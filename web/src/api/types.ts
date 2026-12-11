/** What the API answers with. See docs/api.md. Times are Unix seconds, 0 for none. */

export type Notify = { published: boolean; failed: boolean; tokens: boolean };

export type User = {
  id: number;
  username: string;
  /** An address the user proved they read, or "": where mail to them goes. */
  email: string;
  created: number;
  notify: Notify;
};

export type Me = {
  ok: true;
  version: string;
  user: User;
  publicUrl: string;
  /** Whether a relay is set up, so mail can be sent. */
  mail: boolean;
  /** Whether there is an Instagram app to connect accounts through. */
  instagram: boolean;
};

export type SessionInfo = {
  id: string;
  current: boolean;
  ip: string;
  device: string;
  userAgent: string;
  created: number;
  lastSeen: number;
  expires: number;
};

export type LinkInfo = {
  /** An invitation makes a user, and is for nobody yet: its username is "". */
  kind: "invitation" | "reset";
  username: string;
  expires: number;
};

/** A link made to pass on: an invitation, or a reset, which names its user. */
export type MadeLink = {
  user?: User;
  link: string;
  expires: number;
};

export type Relay = {
  configured: boolean;
  host: string;
  port: number;
  security: string;
  username: string;
  passwordSet: boolean;
  fromAddress: string;
  fromName: string;
};

/** The proxio server requests to Meta go through. The token never comes back out. */
export type Proxy = { configured: boolean; url: string; tokenSet: boolean };

/** A proxy as the form saves it: an empty token keeps the saved one. */
export type ProxyInput = { url: string; token: string };

export type RelayInput = {
  host: string;
  port: number;
  security: string;
  username: string;
  password: string;
  fromAddress: string;
  fromName: string;
};

export type Scope = "read" | "write";
export type Lifetime = "1d" | "1w" | "30d" | "90d" | "180d" | "1y" | "never";

export type Token = {
  id: string;
  name: string;
  scope: Scope;
  created: number;
  lastUsed: number;
  expires: number;
  idle: number;
  ends: number;
  expired: boolean;
  temporary: boolean;
};

export type Person = { id: number; username: string } | null;

export type AccountState = "connected" | "expired" | "broken";

export type Account = {
  id: number;
  platform: string;
  username: string;
  name: string;
  picture: string;
  state: AccountState;
  problem: string;
  tokenExpires: number;
  connected: number;
  connectedBy: Person;
};

/**
 * How trying an account or a post the way publishing would, short of publishing, went: each step
 * taken, up to the first that failed.
 */
export type Check = {
  ok: boolean;
  steps: { name: string; ok: boolean; said: string }[];
};

export type Kind = { id: string; name: string; available: boolean };

export type Limits = {
  caption: number;
  hashtags: number;
  mentions: number;
  altText: number;
  mediaMin: number;
  mediaMax: number;
  ratioMin: number;
  ratioMax: number;
  /** The most people tagged on a picture, and collaborators on a post. */
  userTags: number;
  collaborators: number;
  /** Whether it takes a location. */
  location: boolean;
  /** Whether it can be labelled as made with AI. */
  aiLabel: boolean;
  /** Whether it takes pictures, and videos. */
  images: boolean;
  videos: boolean;
  /** A video's shortest and longest, in seconds; 0 when it takes none. */
  durationMin: number;
  durationMax: number;
  videoBytesMax: number;
  /** In pixels, as it plays. */
  videoWidthMax: number;
};

/**
 * Somebody tagged on a picture: a username, at a point from 0 to 1 across and down the picture
 * as it was uploaded. The server moves it into the crop it publishes.
 */
export type UserTag = { username: string; x: number; y: number };

export type Platform = {
  id: string;
  name: string;
  configured: boolean;
  kinds: Kind[];
  limits: Record<string, Limits>;
};

export type Media = {
  id: string;
  kind: "image" | "video";
  url: string;
  width: number;
  height: number;
  /** A video's length; 0 for a picture. */
  durationMs: number;
  bytes: number;
  created: number;
};

export const statuses = [
  "draft",
  "queued",
  "publishing",
  "published",
  "failed",
] as const;

export type Status = (typeof statuses)[number];

export type Post = {
  /** Eight characters of Crockford's base32, to name the post by: 8qw4tz9k. */
  id: string;
  account: {
    id: number;
    platform: string;
    username: string;
    picture: string;
    state: AccountState;
  };
  kind: string;
  caption: string;
  status: Status;
  publishAt: number;
  retryAt: number;
  attempts: number;
  author: Person;
  created: number;
  updated: number;
  published: number;
  permalink: string;
  error: string;
  media: (Media & { alt: string; people: UserTag[] })[];
  /** What ties it to other posts, as its twin on another platform: lowercase, in order. */
  tags: string[];
  /** Usernames invited to share it on their own profiles. */
  collaborators: string[];
  /** A Facebook Page's id, of the place it is from; "" for none. */
  location: string;
  /** Whether Instagram labels it as made with AI. */
  aiGenerated: boolean;
  /** Goes up with every change to it, here or elsewhere: by an agent, another tab, the queue. */
  version: number;
  /** What keeps it from being published now. */
  problems: string[];
};

export type PostInput = {
  account: number;
  kind: string;
  caption: string;
  status: "draft" | "queued";
  /** 0 for at once, when queued. */
  publishAt: number;
  media: { id: string; alt: string; people: UserTag[] }[];
  tags: string[];
  collaborators: string[];
  location: string;
  aiGenerated: boolean;
  /**
   * The post's as it was opened: a write over a change made since is refused as changed. None
   * writes whatever it is.
   */
  version?: number;
};

export type PostList = {
  posts: Post[];
  total: number;
  totals: Record<Status, number>;
};
