package migrations

// Users and their sign-ins, the mail relay, API tokens, the accounts posts go to, the pictures
// uploaded for them, and the posts.
//
// A moment is Unix seconds in an INTEGER column, 0 where there is none. See docs/conventions.md.
var initialSchema = Migration{
	Name: "20261209021619_initial_schema",
	Up: exec(`
-- What the process needs to remember between runs that has no table of its own.
CREATE TABLE meta (
  key   TEXT PRIMARY KEY,
  value TEXT NOT NULL
);

-- A user signs in with a username and a password, a bcrypt hash, and is known by the username.
-- email is an address they have
-- proved they read, by a code sent to it, or NULL: where a forgotten password's link and what they
-- are told goes.
CREATE TABLE users (
  id               INTEGER PRIMARY KEY,
  username         TEXT NOT NULL UNIQUE COLLATE NOCASE,
  password         TEXT NOT NULL,
  email            TEXT UNIQUE COLLATE NOCASE,
  notify_published INTEGER NOT NULL DEFAULT 1,
  notify_failed    INTEGER NOT NULL DEFAULT 1,
  notify_tokens    INTEGER NOT NULL DEFAULT 1,
  created_at       INTEGER NOT NULL
);

-- An address waiting for its code to come back, which it is not a user's until it does. One a
-- user, replaced by the next.
CREATE TABLE email_pending (
  user_id    INTEGER PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
  email      TEXT NOT NULL,
  code_hash  BLOB NOT NULL,
  created_at INTEGER NOT NULL,
  expires_at INTEGER NOT NULL,
  attempts   INTEGER NOT NULL DEFAULT 0
);

-- Keyed by a digest of the cookie, so nothing here can be replayed.
CREATE TABLE sessions (
  id_hash      BLOB PRIMARY KEY,
  user_id      INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
  user_agent   TEXT NOT NULL DEFAULT '',
  ip           TEXT NOT NULL DEFAULT '',
  created_at   INTEGER NOT NULL,
  last_seen_at INTEGER NOT NULL,
  expires_at   INTEGER NOT NULL
);
CREATE INDEX sessions_user ON sessions (user_id);
CREATE INDEX sessions_expiry ON sessions (expires_at);

-- A link: an invitation, which makes a user, or a reset, which sets one's password. Keyed by a
-- digest of its token. created_by is who made it, NULL for the server, which makes an invitation
-- when nobody can sign in.
CREATE TABLE links (
  id_hash    BLOB PRIMARY KEY,
  kind       TEXT NOT NULL,
  user_id    INTEGER REFERENCES users (id) ON DELETE CASCADE,
  created_by INTEGER REFERENCES users (id) ON DELETE SET NULL,
  created_at INTEGER NOT NULL,
  expires_at INTEGER NOT NULL
);
CREATE INDEX links_user ON links (user_id);

-- The mail relay messages are handed to: one, or none. Its password is kept as typed, beside
-- everything else this instance knows.
CREATE TABLE smtp (
  singleton    INTEGER PRIMARY KEY CHECK (singleton = 1),
  host         TEXT NOT NULL,
  port         INTEGER NOT NULL,
  security     TEXT NOT NULL,
  username     TEXT NOT NULL DEFAULT '',
  password     TEXT NOT NULL DEFAULT '',
  from_address TEXT NOT NULL,
  from_name    TEXT NOT NULL DEFAULT ''
);

-- API tokens, as a digest of their secret. expires_at and idle are 0 for never.
CREATE TABLE tokens (
  id           TEXT PRIMARY KEY,
  user_id      INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
  name         TEXT NOT NULL,
  scope        TEXT NOT NULL,
  hash         TEXT NOT NULL,
  created_at   INTEGER NOT NULL,
  last_used_at INTEGER NOT NULL DEFAULT 0,
  expires_at   INTEGER NOT NULL DEFAULT 0,
  idle         INTEGER NOT NULL DEFAULT 0,
  temporary    INTEGER NOT NULL DEFAULT 0
);
CREATE UNIQUE INDEX tokens_name ON tokens (user_id, name COLLATE NOCASE);

-- An account on a platform, by the platform's own id for it. access_token is '' once it is
-- disconnected; problem says why it cannot be posted to, when something said so.
CREATE TABLE accounts (
  id                 INTEGER PRIMARY KEY,
  platform           TEXT NOT NULL,
  external_id        TEXT NOT NULL,
  username           TEXT NOT NULL DEFAULT '',
  name               TEXT NOT NULL DEFAULT '',
  picture_url        TEXT NOT NULL DEFAULT '',
  access_token       TEXT NOT NULL DEFAULT '',
  token_expires_at   INTEGER NOT NULL DEFAULT 0,
  token_refreshed_at INTEGER NOT NULL DEFAULT 0,
  connected_by       INTEGER REFERENCES users (id) ON DELETE SET NULL,
  connected_at       INTEGER NOT NULL,
  problem            TEXT NOT NULL DEFAULT '',
  warned_at          INTEGER NOT NULL DEFAULT 0,
  UNIQUE (platform, external_id)
);

-- A picture uploaded, kept as a JPEG under media/ in the data directory by its id, which is
-- random: the address Instagram fetches it from is public.
CREATE TABLE media (
  id         TEXT PRIMARY KEY,
  user_id    INTEGER REFERENCES users (id) ON DELETE SET NULL,
  width      INTEGER NOT NULL,
  height     INTEGER NOT NULL,
  bytes      INTEGER NOT NULL,
  created_at INTEGER NOT NULL
);

-- A post: draft, queued for publish_at, publishing, published or failed. retry_at holds a
-- queued post back after an attempt that may work later; container_id is the platform's for
-- what is being published, so an attempt cut short is not published twice. id is eight characters
-- of Crockford's base32, for a person or an agent to type.
CREATE TABLE posts (
  id           TEXT PRIMARY KEY,
  account_id   INTEGER NOT NULL REFERENCES accounts (id) ON DELETE CASCADE,
  kind         TEXT NOT NULL,
  caption      TEXT NOT NULL DEFAULT '',
  status       TEXT NOT NULL,
  publish_at   INTEGER NOT NULL DEFAULT 0,
  retry_at     INTEGER NOT NULL DEFAULT 0,
  attempts     INTEGER NOT NULL DEFAULT 0,
  author_id    INTEGER REFERENCES users (id) ON DELETE SET NULL,
  created_at   INTEGER NOT NULL,
  updated_at   INTEGER NOT NULL,
  published_at INTEGER NOT NULL DEFAULT 0,
  container_id TEXT NOT NULL DEFAULT '',
  external_id  TEXT NOT NULL DEFAULT '',
  permalink    TEXT NOT NULL DEFAULT '',
  error        TEXT NOT NULL DEFAULT ''
);
CREATE INDEX posts_due ON posts (status, publish_at);
CREATE INDEX posts_account ON posts (account_id);

CREATE TABLE post_media (
  post_id  TEXT NOT NULL REFERENCES posts (id) ON DELETE CASCADE,
  position INTEGER NOT NULL,
  media_id TEXT NOT NULL REFERENCES media (id),
  alt_text TEXT NOT NULL DEFAULT '',
  PRIMARY KEY (post_id, position)
) WITHOUT ROWID;
CREATE INDEX post_media_media ON post_media (media_id);
`),
}
