package migrations

// A token from Meta's Unified Login is not renewed: it lasts as its configuration says, for ever
// unless that says otherwise. What was when a token was last renewed is when it was last seen to
// work.
var tokenCheckedAt = Migration{
	Name: "20261209231028_token_checked_at",
	Up:   exec(`ALTER TABLE accounts RENAME COLUMN token_refreshed_at TO token_checked_at;`),
}
