package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"os"
	"strings"
)

// ---------------------------------------------------------------- migrations

// A migration upgrades the database from version n-1 to n, where n is its
// position in the list, counting from 1. The schema version lives in
// PRAGMA user_version and is set in the same transaction as the change.
//
// Rules:
//   - Only ever append. A migration that has shipped is never edited or
//     reordered, because real databases have already run it.
//   - Change data as well as shape: backfill new columns, convert values.
//   - Foreign keys are off while a migration runs (SQLite cannot rebuild a
//     table otherwise), and checked before it commits. Use rebuild() for
//     changes ALTER TABLE cannot do, such as a new CHECK or a dropped column.
type migration struct {
	name string
	up   func(tx *sql.Tx) error
}

func sqlStep(name, script string) migration {
	return migration{name, func(tx *sql.Tx) error { _, err := tx.Exec(script); return err }}
}

var migrations = []migration{
	sqlStep("baseline", `
CREATE TABLE IF NOT EXISTS projects (
  key TEXT PRIMARY KEY, name TEXT NOT NULL, descr TEXT NOT NULL DEFAULT '',
  repo TEXT NOT NULL DEFAULT '', version TEXT NOT NULL DEFAULT '', goal TEXT NOT NULL DEFAULT '',
  created INTEGER NOT NULL);
CREATE TABLE IF NOT EXISTS milestones (
  id INTEGER PRIMARY KEY, project TEXT NOT NULL REFERENCES projects(key) ON DELETE CASCADE,
  name TEXT NOT NULL, due TEXT NOT NULL DEFAULT '', goal TEXT NOT NULL DEFAULT '',
  UNIQUE (project, name));
CREATE TABLE IF NOT EXISTS issues (
  id TEXT PRIMARY KEY, project TEXT NOT NULL REFERENCES projects(key) ON DELETE CASCADE,
  num INTEGER NOT NULL, title TEXT NOT NULL, why TEXT NOT NULL DEFAULT '',
  status TEXT NOT NULL CHECK (status IN ('inbox','ready','running','needs','done','dropped')),
  milestone INTEGER REFERENCES milestones(id) ON DELETE SET NULL,
  priority TEXT NOT NULL DEFAULT 'Medium' CHECK (priority IN ('High','Medium','Low')),
  agent TEXT NOT NULL DEFAULT '', week INTEGER NOT NULL DEFAULT 0, source TEXT NOT NULL DEFAULT '',
  ask_kind TEXT NOT NULL DEFAULT '', ask TEXT NOT NULL DEFAULT '',
  ask_context TEXT NOT NULL DEFAULT '', ask_options TEXT NOT NULL DEFAULT '[]',
  changed TEXT NOT NULL DEFAULT '', changed_at INTEGER NOT NULL DEFAULT 0,
  created INTEGER NOT NULL, UNIQUE (project, num));
CREATE TABLE IF NOT EXISTS checks (
  id INTEGER PRIMARY KEY, issue TEXT NOT NULL REFERENCES issues(id) ON DELETE CASCADE,
  text TEXT NOT NULL, done INTEGER NOT NULL DEFAULT 0);
CREATE TABLE IF NOT EXISTS steps (
  id INTEGER PRIMARY KEY, issue TEXT NOT NULL REFERENCES issues(id) ON DELETE CASCADE,
  text TEXT NOT NULL, done INTEGER NOT NULL DEFAULT 0);
CREATE TABLE IF NOT EXISTS tests (
  id INTEGER PRIMARY KEY, issue TEXT NOT NULL REFERENCES issues(id) ON DELETE CASCADE,
  name TEXT NOT NULL, command TEXT NOT NULL DEFAULT '', result TEXT NOT NULL DEFAULT '',
  passed INTEGER NOT NULL, at INTEGER NOT NULL, UNIQUE (issue, name));
CREATE TABLE IF NOT EXISTS log (
  id INTEGER PRIMARY KEY, issue TEXT NOT NULL REFERENCES issues(id) ON DELETE CASCADE,
  at INTEGER NOT NULL, who TEXT NOT NULL, text TEXT NOT NULL);
CREATE INDEX IF NOT EXISTS log_issue ON log(issue);
CREATE TABLE IF NOT EXISTS links (
  kind TEXT NOT NULL CHECK (kind IN ('blocks','related')),
  a TEXT NOT NULL REFERENCES issues(id) ON DELETE CASCADE,
  b TEXT NOT NULL REFERENCES issues(id) ON DELETE CASCADE,
  PRIMARY KEY (kind, a, b));
CREATE TABLE IF NOT EXISTS sessions (
  session TEXT NOT NULL, issue TEXT NOT NULL REFERENCES issues(id) ON DELETE CASCADE, at INTEGER NOT NULL);
CREATE INDEX IF NOT EXISTS sessions_id ON sessions(session);
CREATE TABLE IF NOT EXISTS costs (
  request TEXT PRIMARY KEY, session TEXT NOT NULL, issue TEXT REFERENCES issues(id) ON DELETE SET NULL,
  at INTEGER NOT NULL, model TEXT NOT NULL, usd REAL NOT NULL, tokens INTEGER NOT NULL);
CREATE INDEX IF NOT EXISTS costs_issue ON costs(issue);
CREATE TABLE IF NOT EXISTS meta (key TEXT PRIMARY KEY, value INTEGER NOT NULL);
`),
	sqlStep("issue description and topic", `
ALTER TABLE issues ADD COLUMN description TEXT NOT NULL DEFAULT '';
ALTER TABLE issues ADD COLUMN topic TEXT NOT NULL DEFAULT '';
`),
	sqlStep("milestone number per project", `
ALTER TABLE milestones ADD COLUMN num INTEGER NOT NULL DEFAULT 0;
UPDATE milestones SET num = (SELECT count(*) FROM milestones o WHERE o.project = milestones.project AND o.id <= milestones.id);
CREATE UNIQUE INDEX milestones_num ON milestones(project, num);
`),
}

// rebuild replaces a table with a new definition and keeps its rows. ddl must
// create a table named <table>_new; cols are the column names (same in old
// and new) to copy. For new or converted values, follow up with an UPDATE.
// Indexes of the old table go with it, so recreate them afterwards.
func rebuild(tx *sql.Tx, table, ddl, cols string) error {
	steps := []string{
		ddl,
		fmt.Sprintf(`INSERT INTO %[1]s_new (%[2]s) SELECT %[2]s FROM %[1]s`, table, cols),
		fmt.Sprintf(`DROP TABLE %s`, table),
		fmt.Sprintf(`ALTER TABLE %[1]s_new RENAME TO %[1]s`, table),
	}
	for _, s := range steps {
		if _, err := tx.Exec(s); err != nil {
			return fmt.Errorf("rebuild %s: %w", table, err)
		}
	}
	return nil
}

// migrate brings the database at path up to the last version in list. A
// database that is newer than list is refused without being touched. Before
// the first pending step on a database that holds data, it writes a copy
// next to the file (<path>.bak-v<version>) to go back to if the new version
// turns out wrong. Each step commits on its own, so a failure leaves the
// database at the last good version.
func migrate(db *sql.DB, path string, list []migration) error {
	ctx := context.Background()
	conn, err := db.Conn(ctx) // PRAGMA foreign_keys is per connection
	if err != nil {
		return err
	}
	defer conn.Close()

	var have int
	if err := conn.QueryRowContext(ctx, `PRAGMA user_version`).Scan(&have); err != nil {
		return err
	}
	want := len(list)
	if have > want {
		return fmt.Errorf("database is at version %d, this Link only knows up to %d: run a newer Link, or restore %s.bak-v%d", have, want, path, want)
	}
	if have == want {
		return nil
	}
	if have > 0 {
		if err := backup(ctx, conn, path, have); err != nil {
			return err
		}
	}
	if _, err := conn.ExecContext(ctx, `PRAGMA foreign_keys = OFF`); err != nil {
		return err
	}
	defer func() { _, _ = conn.ExecContext(ctx, `PRAGMA foreign_keys = ON`) }()

	for v := have + 1; v <= want; v++ {
		if err := apply(ctx, conn, v, list[v-1]); err != nil {
			return fmt.Errorf("migration %d (%s): %w", v, list[v-1].name, err)
		}
	}
	if have > 0 {
		log.Printf("database upgraded from version %d to %d", have, want)
	}
	return nil
}

func apply(ctx context.Context, conn *sql.Conn, v int, m migration) (err error) {
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback()
		}
	}()
	if err = m.up(tx); err != nil {
		return err
	}
	broken, err := brokenForeignKeys(tx)
	if err != nil {
		return err
	}
	if len(broken) > 0 {
		return fmt.Errorf("foreign keys broken: %s", strings.Join(broken, ", "))
	}
	if _, err = tx.Exec(fmt.Sprintf(`PRAGMA user_version = %d`, v)); err != nil {
		return err
	}
	return tx.Commit()
}

func backup(ctx context.Context, conn *sql.Conn, path string, version int) error {
	to := fmt.Sprintf("%s.bak-v%d", path, version)
	if err := os.Remove(to); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if _, err := conn.ExecContext(ctx, `VACUUM INTO ?`, to); err != nil {
		return fmt.Errorf("back up before upgrade: %w", err)
	}
	return nil
}

// brokenForeignKeys lists "table->parent" for each row that points at nothing.
func brokenForeignKeys(tx *sql.Tx) ([]string, error) {
	rows, err := tx.Query(`PRAGMA foreign_key_check`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var broken []string
	for rows.Next() {
		var table, parent string
		var rowid sql.NullInt64
		var fk int
		if err := rows.Scan(&table, &rowid, &parent, &fk); err != nil {
			return nil, err
		}
		broken = append(broken, table+"->"+parent)
	}
	return broken, rows.Err()
}
