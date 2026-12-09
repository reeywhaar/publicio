// Package migrations is the schema, as an append-only list tracked by PRAGMA user_version.
//
// Go rather than .sql so a migration can move data with code when one needs to.
package migrations

import (
	"context"
	"database/sql"
	"fmt"
	"sort"
)

// Migration is one change. Name begins with the UTC moment the file was written,
// `date -u +%Y%m%d%H%M%S`, which is what orders it — see docs/conventions.md.
type Migration struct {
	Name string
	Up   func(context.Context, *sql.Tx) error
	// Rebuild runs it with foreign keys off, as SQLite's way of changing a table's constraints
	// needs: the table is made again under another name, filled, the old one dropped, and the new
	// one renamed. With them on, dropping the old one would delete every row that refers to it.
	// Every reference is checked before it commits.
	Rebuild bool
}

// all is the declared order, which is documentation; the sort below is what decides.
var all = []Migration{
	initialSchema,
	postTags,
	tokenCheckedAt,
	postExtras,
	postVersion,
	accountOwners,
	proxy,
	mediaVideo,
	accountPictures,
}

// exec runs a statement block as one migration.
func exec(sqlText string) func(context.Context, *sql.Tx) error {
	return func(ctx context.Context, tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, sqlText)
		return err
	}
}

// Run applies everything not yet applied.
//
// Each migration runs in its own transaction that also stamps the version, so a failure
// leaves the database at the last version that fully applied.
func Run(ctx context.Context, db *sql.DB) error {
	list := append([]Migration(nil), all...)
	sort.Slice(list, func(i, j int) bool { return list[i].Name < list[j].Name })

	var version int
	if err := db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		return fmt.Errorf("read schema version: %w", err)
	}
	// A version ahead of the build cannot be reasoned about: this binary does not know which
	// of its statements are still correct.
	if version > len(list) {
		return fmt.Errorf("database is at schema version %d and this build knows %d; it was written by a newer publicio", version, len(list))
	}

	for i := version; i < len(list); i++ {
		if err := apply(ctx, db, list[i], i+1); err != nil {
			return fmt.Errorf("migrate %s: %w", list[i].Name, err)
		}
	}
	return nil
}

// apply runs one migration in a transaction that also stamps the version, on one connection: a
// pragma is the connection's, and foreign keys turned off for a rebuild are turned on again on
// the same one before it goes back to the pool.
func apply(ctx context.Context, db *sql.DB, m Migration, version int) error {
	conn, err := db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	if m.Rebuild {
		// Outside the transaction: inside one, SQLite ignores it.
		if _, err := conn.ExecContext(ctx, "PRAGMA foreign_keys = OFF"); err != nil {
			return err
		}
		defer conn.ExecContext(context.Background(), "PRAGMA foreign_keys = ON")
	}
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := m.Up(ctx, tx); err != nil {
		return err
	}
	if m.Rebuild {
		rows, err := tx.QueryContext(ctx, "PRAGMA foreign_key_check")
		if err != nil {
			return err
		}
		broken := rows.Next()
		rows.Close()
		if broken {
			return fmt.Errorf("it leaves rows referring to rows that are not there")
		}
	}
	if _, err := tx.ExecContext(ctx, fmt.Sprintf("PRAGMA user_version = %d", version)); err != nil {
		return err
	}
	return tx.Commit()
}

// Count is how many migrations this build carries.
func Count() int { return len(all) }
