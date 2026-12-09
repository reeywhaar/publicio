package migrations

// An account's picture, kept here rather than the address Instagram gave for it, which it signs to
// stop working within days. Served to anybody at /pictures/<key>: the key is random, and new when
// the picture is, so it is cached for good.
var accountPictures = Migration{
	Name: "20261217033512_account_pictures",
	Up: exec(`
CREATE TABLE account_pictures (
  account_id INTEGER PRIMARY KEY REFERENCES accounts(id) ON DELETE CASCADE,
  key        TEXT NOT NULL UNIQUE,
  type       TEXT NOT NULL,
  data       BLOB NOT NULL,
  kept_at    INTEGER NOT NULL
);
`),
}
