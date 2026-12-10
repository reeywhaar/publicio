package migrations

import (
	"context"
	"database/sql"
	"path/filepath"
	"sort"
	"testing"

	_ "modernc.org/sqlite"
)

// TestAccountsBecomeTheirUsersWithEveryPostKept runs the accounts' rebuild over a database as it
// was before it: what was there is still there, each account is a user's, and foreign keys are on
// again afterwards.
func TestAccountsBecomeTheirUsersWithEveryPostKept(t *testing.T) {
	ctx := context.Background()
	db, err := sql.Open("sqlite", "file:"+filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if _, err := db.Exec("PRAGMA foreign_keys = ON"); err != nil {
		t.Fatal(err)
	}
	list := append([]Migration(nil), all...)
	sort.Slice(list, func(i, j int) bool { return list[i].Name < list[j].Name })
	at := -1
	for i, m := range list {
		if m.Name == accountOwners.Name {
			at = i
			break
		}
		if err := apply(ctx, db, m, i+1); err != nil {
			t.Fatalf("%s: %v", m.Name, err)
		}
	}
	if at < 0 {
		t.Fatal("the rebuild is not among the migrations")
	}
	for _, q := range []string{
		`INSERT INTO users (id, username, password, created_at) VALUES (1, 'ada', 'x', 0), (2, 'bob', 'x', 0)`,
		`INSERT INTO accounts (id, platform, external_id, connected_by, connected_at) VALUES
		   (1, 'instagram', '17841', 2, 0), (2, 'instagram', '17842', NULL, 0)`,
		`INSERT INTO media (id, width, height, bytes, created_at) VALUES ('pic', 1, 1, 1, 0)`,
		`INSERT INTO posts (id, account_id, kind, status, created_at, updated_at) VALUES
		   ('aaaaaaaa', 1, 'post', 'draft', 0, 0), ('bbbbbbbb', 2, 'post', 'queued', 0, 0)`,
		`INSERT INTO post_media (post_id, position, media_id) VALUES ('aaaaaaaa', 0, 'pic'), ('bbbbbbbb', 0, 'pic')`,
		`INSERT INTO post_tags (post_id, tag, position) VALUES ('aaaaaaaa', 'launch', 0)`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	if err := apply(ctx, db, list[at], at+1); err != nil {
		t.Fatal(err)
	}

	owners := map[int64]int64{}
	rows, err := db.Query(`SELECT id, user_id FROM accounts`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var id, user int64
		rows.Scan(&id, &user)
		owners[id] = user
	}
	rows.Close()
	// Bob's is his; the one whose user was gone goes to the first user.
	if len(owners) != 2 || owners[1] != 2 || owners[2] != 1 {
		t.Fatalf("owners: %v", owners)
	}
	var posts, pictures, tags, fk int
	db.QueryRow(`SELECT count(*) FROM posts`).Scan(&posts)
	db.QueryRow(`SELECT count(*) FROM post_media`).Scan(&pictures)
	db.QueryRow(`SELECT count(*) FROM post_tags`).Scan(&tags)
	db.QueryRow(`PRAGMA foreign_keys`).Scan(&fk)
	if posts != 2 || pictures != 2 || tags != 1 || fk != 1 {
		t.Fatalf("posts %d, pictures %d, tags %d, foreign keys %d", posts, pictures, tags, fk)
	}
	// One Instagram account, a connection for each user who connects it.
	if _, err := db.Exec(`INSERT INTO accounts (user_id, platform, external_id, connected_at) VALUES (1, 'instagram', '17841', 0)`); err != nil {
		t.Fatalf("a second user's connection to the same account: %v", err)
	}
	// And a user's accounts go with them, and their posts with those.
	if _, err := db.Exec(`DELETE FROM users WHERE id = 2`); err != nil {
		t.Fatal(err)
	}
	db.QueryRow(`SELECT count(*) FROM posts`).Scan(&posts)
	if posts != 1 {
		t.Fatalf("posts after Bob went: %d", posts)
	}
}
