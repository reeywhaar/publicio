package migrations

// What a post carries beside its caption and pictures: the accounts invited to be its
// collaborators, the place it is from, and whether it says it was made with AI; and on each
// picture, the people tagged on it.
//
// collaborators and people are JSON arrays: read and written whole with their post, and never
// looked up by. location is the platform's own id for a place, ” for none. A person's x and y
// are from 0 to 1 across and down the picture as it was uploaded, before any crop.
var postExtras = Migration{
	Name: "20261209235801_post_extras",
	Up: exec(`
ALTER TABLE posts ADD COLUMN collaborators TEXT NOT NULL DEFAULT '[]';
ALTER TABLE posts ADD COLUMN location TEXT NOT NULL DEFAULT '';
ALTER TABLE posts ADD COLUMN ai_generated INTEGER NOT NULL DEFAULT 0;
ALTER TABLE post_media ADD COLUMN people TEXT NOT NULL DEFAULT '[]';
`),
}
