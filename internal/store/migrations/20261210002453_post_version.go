package migrations

// A post's version goes up with every change to it, so whoever writes a post they read earlier
// can be told it was changed in between, rather than undo the change without knowing.
var postVersion = Migration{
	Name: "20261210002453_post_version",
	Up:   exec(`ALTER TABLE posts ADD COLUMN version INTEGER NOT NULL DEFAULT 1;`),
}
