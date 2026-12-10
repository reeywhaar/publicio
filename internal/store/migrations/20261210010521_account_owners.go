package migrations

// An account is its user's: each user connects their own, and sees only theirs and the posts to
// them. Two users may connect the same Instagram account, each with a connection of their own, so
// an account is one user's connection to it, unique to them rather than to the platform's id.
//
// Who connected an account becomes who it is: one whose user was deleted goes to the first user.
// A user's accounts go with them, and their posts with those.
var accountOwners = Migration{
	Name:    "20261210010521_account_owners",
	Rebuild: true,
	Up: exec(`
CREATE TABLE accounts_new (
  id               INTEGER PRIMARY KEY,
  user_id          INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
  platform         TEXT NOT NULL,
  external_id      TEXT NOT NULL,
  username         TEXT NOT NULL DEFAULT '',
  name             TEXT NOT NULL DEFAULT '',
  picture_url      TEXT NOT NULL DEFAULT '',
  access_token     TEXT NOT NULL DEFAULT '',
  token_expires_at INTEGER NOT NULL DEFAULT 0,
  token_checked_at INTEGER NOT NULL DEFAULT 0,
  connected_at     INTEGER NOT NULL,
  problem          TEXT NOT NULL DEFAULT '',
  warned_at        INTEGER NOT NULL DEFAULT 0,
  UNIQUE (user_id, platform, external_id)
);
INSERT INTO accounts_new (id, user_id, platform, external_id, username, name, picture_url, access_token,
  token_expires_at, token_checked_at, connected_at, problem, warned_at)
SELECT id, coalesce(connected_by, (SELECT min(id) FROM users)), platform, external_id, username, name,
  picture_url, access_token, token_expires_at, token_checked_at, connected_at, problem, warned_at
  FROM accounts
 WHERE coalesce(connected_by, (SELECT min(id) FROM users)) IS NOT NULL;
-- With foreign keys off nothing cascades: what referred to an account kept no longer goes by hand.
DELETE FROM post_media WHERE post_id IN (SELECT id FROM posts WHERE account_id NOT IN (SELECT id FROM accounts_new));
DELETE FROM post_tags WHERE post_id IN (SELECT id FROM posts WHERE account_id NOT IN (SELECT id FROM accounts_new));
DELETE FROM posts WHERE account_id NOT IN (SELECT id FROM accounts_new);
DROP TABLE accounts;
ALTER TABLE accounts_new RENAME TO accounts;
CREATE INDEX accounts_user ON accounts (user_id);
`),
}
