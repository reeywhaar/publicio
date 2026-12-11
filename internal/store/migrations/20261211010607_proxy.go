package migrations

// The proxio server the instance's requests to Meta go through: one, or none. Its token is kept
// as typed, like the mail relay's password, and never shown again.
var proxy = Migration{
	Name: "20261211010607_proxy",
	Up: exec(`
CREATE TABLE proxy (
  singleton INTEGER PRIMARY KEY CHECK (singleton = 1),
  url       TEXT NOT NULL,
  token     TEXT NOT NULL
);
`),
}
