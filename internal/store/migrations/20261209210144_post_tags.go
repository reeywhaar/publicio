package migrations

// A post's tags, which tie it to others: the same tag on a post to Instagram and on its twin
// elsewhere. A tag is lowercase, kept in the order it was written.
var postTags = Migration{
	Name: "20261209210144_post_tags",
	Up: exec(`
CREATE TABLE post_tags (
  post_id  TEXT NOT NULL REFERENCES posts (id) ON DELETE CASCADE,
  tag      TEXT NOT NULL,
  position INTEGER NOT NULL,
  PRIMARY KEY (post_id, tag)
) WITHOUT ROWID;
CREATE INDEX post_tags_tag ON post_tags (tag);
`),
}
