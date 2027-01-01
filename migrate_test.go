package main

import (
	"fmt"
	"database/sql"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"

	_ "embed"
)

//go:embed testdata/v1.sql
var v1SQL string

// tables are every table a migration must keep safe.
var tables = []string{"projects", "milestones", "issues", "checks", "steps", "tests", "log", "links", "sessions", "costs", "meta"}

// v1DB writes a database exactly as schema version 1 left it, with data.
func v1DB(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "link.db")
	raw, err := sql.Open("sqlite", "file:"+filepath.ToSlash(path))
	if err != nil {
		t.Fatal(err)
	}
	defer raw.Close()
	if _, err := raw.Exec(v1SQL); err != nil {
		t.Fatal(err)
	}
	return path
}

func schemaVersion(t *testing.T, db *sql.DB) int {
	t.Helper()
	var v int
	if err := db.QueryRow(`PRAGMA user_version`).Scan(&v); err != nil {
		t.Fatal(err)
	}
	return v
}

func counts(t *testing.T, db *sql.DB) map[string]int {
	t.Helper()
	out := map[string]int{}
	for _, name := range tables {
		var n int
		if err := db.QueryRow(`SELECT count(*) FROM ` + name).Scan(&n); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		out[name] = n
	}
	return out
}

var space = regexp.MustCompile(`\s+`)

// shape lists every table, index and column the database has, ignoring how
// the SQL was spelled.
func shape(t *testing.T, db *sql.DB) []string {
	t.Helper()
	rows, err := db.Query(`SELECT type, name, coalesce(sql,'') FROM sqlite_master WHERE name NOT LIKE 'sqlite_%' ORDER BY type, name`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var typ, name, def string
		if err := rows.Scan(&typ, &name, &def); err != nil {
			t.Fatal(err)
		}
		out = append(out, typ+" "+name+": "+space.ReplaceAllString(def, " "))
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func checkHealthy(t *testing.T, db *sql.DB) {
	t.Helper()
	var res string
	if err := db.QueryRow(`PRAGMA integrity_check`).Scan(&res); err != nil || res != "ok" {
		t.Fatalf("integrity_check: %q, %v", res, err)
	}
	rows, err := db.Query(`PRAGMA foreign_key_check`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	found := rows.Next()
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if found {
		t.Fatal("foreign_key_check found broken references")
	}
}

// later are migrations used only by tests. They run after the real ones.
var later = []migration{
	// Add a column and fill it from existing data.
	sqlStep("add estimate", `
ALTER TABLE issues ADD COLUMN estimate INTEGER NOT NULL DEFAULT 0;
UPDATE issues SET estimate = week * 2 WHERE week > 0;`),
	// Rebuild a table other tables point at, as a CHECK change would.
	{"rebuild issues", func(tx *sql.Tx) error {
		err := rebuild(tx, "issues", `
CREATE TABLE issues_new (
  id TEXT PRIMARY KEY, project TEXT NOT NULL REFERENCES projects(key) ON DELETE CASCADE,
  num INTEGER NOT NULL, title TEXT NOT NULL, why TEXT NOT NULL DEFAULT '',
  status TEXT NOT NULL CHECK (status IN ('inbox','ready','running','needs','done','dropped','archived')),
  milestone INTEGER REFERENCES milestones(id) ON DELETE SET NULL,
  priority TEXT NOT NULL DEFAULT 'Medium' CHECK (priority IN ('High','Medium','Low')),
  agent TEXT NOT NULL DEFAULT '', week INTEGER NOT NULL DEFAULT 0, source TEXT NOT NULL DEFAULT '',
  ask_kind TEXT NOT NULL DEFAULT '', ask TEXT NOT NULL DEFAULT '',
  ask_context TEXT NOT NULL DEFAULT '', ask_options TEXT NOT NULL DEFAULT '[]',
  changed TEXT NOT NULL DEFAULT '', changed_at INTEGER NOT NULL DEFAULT 0,
  created INTEGER NOT NULL, estimate INTEGER NOT NULL DEFAULT 0, description TEXT NOT NULL DEFAULT '', topic TEXT NOT NULL DEFAULT '', UNIQUE (project, num))`,
			"id, project, num, title, why, description, topic, status, milestone, priority, agent, week, source, ask_kind, ask, ask_context, ask_options, changed, changed_at, created, estimate")
		return err
	}},
}

func withLater(n int) []migration {
	return append(append([]migration{}, migrations...), later[:n]...)
}

func TestFreshDatabase(t *testing.T) {
	path := filepath.Join(t.TempDir(), "link.db")
	a, err := open(path)
	if err != nil {
		t.Fatal(err)
	}
	if v := schemaVersion(t, a.db); v != len(migrations) {
		t.Fatalf("version %d, want %d", v, len(migrations))
	}
	checkHealthy(t, a.db)
	counts(t, a.db) // every table exists
	if _, err := os.Stat(path + ".bak-v0"); err == nil {
		t.Fatal("fresh database must not be backed up")
	}
	a.db.Close()
}

func TestReopenKeepsData(t *testing.T) {
	path := filepath.Join(t.TempDir(), "link.db")
	for range 3 {
		a, err := openWith(path, withLater(2))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := a.db.Exec(`INSERT OR IGNORE INTO projects (key, name, created) VALUES ('k', 'K', 1)`); err != nil {
			t.Fatal(err)
		}
		if n := counts(t, a.db)["projects"]; n != 1 {
			t.Fatalf("projects %d, want 1", n)
		}
		a.db.Close()
	}
	if m, _ := filepath.Glob(path + ".bak-*"); len(m) != 0 {
		t.Fatalf("nothing was pending, but backups exist: %v", m)
	}
}

func TestVersionOneUpgrades(t *testing.T) {
	path := v1DB(t)
	a, err := open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer a.db.Close()
	if v := schemaVersion(t, a.db); v != len(migrations) {
		t.Fatalf("version %d, want %d", v, len(migrations))
	}
	want := map[string]int{"projects": 2, "milestones": 2, "issues": 7, "checks": 2, "steps": 1, "tests": 2, "log": 2, "links": 2, "sessions": 1, "costs": 2, "meta": 1}
	if got := counts(t, a.db); !reflect.DeepEqual(got, want) {
		t.Fatalf("rows %v, want %v", got, want)
	}
	checkHealthy(t, a.db)
}

// The migrated database must look like a fresh one, or new installs and
// upgraded installs would behave differently.
func TestUpgradedShapeEqualsFresh(t *testing.T) {
	for n := range len(later) + 1 {
		list := withLater(n)
		fresh, err := openWith(filepath.Join(t.TempDir(), "fresh.db"), list)
		if err != nil {
			t.Fatal(err)
		}
		up, err := openWith(v1DB(t), list)
		if err != nil {
			t.Fatal(err)
		}
		// Rebuilds lose indexes unless the migration recreates them, which is
		// exactly what this comparison is for.
		if a, b := shape(t, fresh.db), shape(t, up.db); !reflect.DeepEqual(a, b) {
			t.Errorf("with %d extra steps, fresh and upgraded differ:\nfresh:    %v\nupgraded: %v", n, a, b)
		}
		fresh.db.Close()
		up.db.Close()
	}
}

func TestDataMigrationsKeepRows(t *testing.T) {
	path := v1DB(t)
	a, err := openWith(path, withLater(len(later)))
	if err != nil {
		t.Fatal(err)
	}
	defer a.db.Close()
	if v := schemaVersion(t, a.db); v != len(migrations)+len(later) {
		t.Fatalf("version %d", v)
	}
	checkHealthy(t, a.db)

	var est int
	if err := a.db.QueryRow(`SELECT estimate FROM issues WHERE id = 'PAN-3'`).Scan(&est); err != nil || est != 2 {
		t.Fatalf("estimate %d, %v: backfill from week=1 should give 2", est, err)
	}
	if err := a.db.QueryRow(`SELECT estimate FROM issues WHERE id = 'PAN-1'`).Scan(&est); err != nil || est != 0 {
		t.Fatalf("estimate %d, %v", est, err)
	}
	var title, status, ctxt, options string
	if err := a.db.QueryRow(`SELECT title, status, ask_context, ask_options FROM issues WHERE id = 'PAN-4'`).Scan(&title, &status, &ctxt, &options); err != nil {
		t.Fatal(err)
	}
	if title != "Needs answer" || status != "needs" || ctxt != "A is simpler" || options != `["A","B"]` {
		t.Fatalf("row changed: %q %q %q %q", title, status, ctxt, options)
	}
	// Children still point at the rebuilt table.
	if n := counts(t, a.db); n["checks"] != 2 || n["log"] != 2 || n["links"] != 2 || n["issues"] != 7 {
		t.Fatalf("rows lost: %v", n)
	}
	// The new CHECK allows the new status, and the old one still rejects junk.
	if _, err := a.db.Exec(`UPDATE issues SET status = 'archived' WHERE id = 'PAN-6'`); err != nil {
		t.Fatal(err)
	}
	if _, err := a.db.Exec(`UPDATE issues SET status = 'nonsense' WHERE id = 'PAN-6'`); err == nil {
		t.Fatal("CHECK constraint lost in rebuild")
	}
	// Foreign keys are back on and cascades still work after the rebuild.
	var fk int
	if err := a.db.QueryRow(`PRAGMA foreign_keys`).Scan(&fk); err != nil || fk != 1 {
		t.Fatalf("foreign_keys = %d, %v", fk, err)
	}
	if _, err := a.db.Exec(`DELETE FROM issues WHERE id = 'PAN-3'`); err != nil {
		t.Fatal(err)
	}
	n := counts(t, a.db)
	if n["checks"] != 0 || n["tests"] != 0 || n["sessions"] != 0 || n["links"] != 1 {
		t.Fatalf("cascade after rebuild: %v", n)
	}
	var cost sql.NullString
	if err := a.db.QueryRow(`SELECT issue FROM costs WHERE request = 'req-1'`).Scan(&cost); err != nil || cost.Valid {
		t.Fatalf("SET NULL after rebuild: %v, %v", cost, err)
	}
}

func TestFailedMigrationRollsBack(t *testing.T) {
	boom := migration{"boom", func(tx *sql.Tx) error {
		if _, err := tx.Exec(`CREATE TABLE half_done (x)`); err != nil {
			return err
		}
		if _, err := tx.Exec(`UPDATE projects SET name = 'changed'`); err != nil {
			return err
		}
		_, err := tx.Exec(`INSERT INTO missing_table VALUES (1)`)
		return err
	}}
	path := v1DB(t)
	list := append(withLater(1), boom)
	if _, err := openWith(path, list); err == nil || !strings.Contains(err.Error(), fmt.Sprintf("migration %d (boom)", len(migrations)+2)) {
		t.Fatalf("got %v, want an error naming migration %d", err, len(migrations)+2)
	}
	raw, err := sql.Open("sqlite", "file:"+filepath.ToSlash(path))
	if err != nil {
		t.Fatal(err)
	}
	defer raw.Close()
	if v := schemaVersion(t, raw); v != len(migrations)+1 {
		t.Fatalf("version %d, want %d: the good step stays, the bad one is undone", v, len(migrations)+1)
	}
	var name string
	if err := raw.QueryRow(`SELECT name FROM projects WHERE key = 'PAN'`).Scan(&name); err != nil || name != "Pantry" {
		t.Fatalf("data changed by a failed migration: %q, %v", name, err)
	}
	if _, err := raw.Exec(`SELECT 1 FROM half_done`); err == nil {
		t.Fatal("table from failed migration is still there")
	}
	// Fixing the migration and starting again finishes the job.
	if a, err := openWith(path, withLater(2)); err != nil {
		t.Fatal(err)
	} else {
		a.db.Close()
	}
}

func TestBrokenForeignKeysBlockMigration(t *testing.T) {
	orphan := sqlStep("orphan", `DELETE FROM projects WHERE key = 'OLD'`) // OLD-1 still points at it
	path := v1DB(t)
	_, err := openWith(path, append(withLater(0), orphan))
	if err == nil || !strings.Contains(err.Error(), "foreign keys broken") {
		t.Fatalf("got %v", err)
	}
	raw, _ := sql.Open("sqlite", "file:"+filepath.ToSlash(path))
	defer raw.Close()
	if n := counts(t, raw)["projects"]; n != 2 || schemaVersion(t, raw) != len(migrations) {
		t.Fatalf("projects %d, version %d", n, schemaVersion(t, raw))
	}
}

func TestNewerDatabaseIsRefused(t *testing.T) {
	path := v1DB(t)
	raw, _ := sql.Open("sqlite", "file:"+filepath.ToSlash(path))
	if _, err := raw.Exec(`PRAGMA user_version = 99`); err != nil {
		t.Fatal(err)
	}
	raw.Close()
	_, err := open(path)
	if err == nil || !strings.Contains(err.Error(), "version 99") {
		t.Fatalf("got %v", err)
	}
	raw, _ = sql.Open("sqlite", "file:"+filepath.ToSlash(path))
	defer raw.Close()
	if v := schemaVersion(t, raw); v != 99 {
		t.Fatalf("version %d, want 99 untouched", v)
	}
	if n := counts(t, raw)["issues"]; n != 7 {
		t.Fatalf("issues %d", n)
	}
	if m, _ := filepath.Glob(path + ".bak-*"); len(m) != 0 {
		t.Fatalf("backups %v", m)
	}
}

func TestBackupBeforeUpgrade(t *testing.T) {
	path := v1DB(t)
	a, err := openWith(path, withLater(1))
	if err != nil {
		t.Fatal(err)
	}
	defer a.db.Close()
	bak, err := sql.Open("sqlite", "file:"+filepath.ToSlash(path+".bak-v1")+"?mode=ro")
	if err != nil {
		t.Fatal(err)
	}
	defer bak.Close()
	if v := schemaVersion(t, bak); v != 1 {
		t.Fatalf("backup is version %d, want 1", v)
	}
	if n := counts(t, bak)["issues"]; n != 7 {
		t.Fatalf("backup has %d issues", n)
	}
	var estimate sql.NullInt64
	if err := bak.QueryRow(`SELECT estimate FROM issues LIMIT 1`).Scan(&estimate); err == nil {
		t.Fatal("backup already has the new column")
	}
	// A later upgrade writes its own backup and keeps the first.
	a.db.Close()
	b, err := openWith(path, withLater(2))
	if err != nil {
		t.Fatal(err)
	}
	b.db.Close()
	if _, err := os.Stat(path + fmt.Sprintf(".bak-v%d", len(migrations)+1)); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path + ".bak-v1"); err != nil {
		t.Fatal(err)
	}
}

func TestNoBackupWhenUpToDate(t *testing.T) {
	path := v1DB(t)
	a, err := open(path)
	if err != nil {
		t.Fatal(err)
	}
	a.db.Close()
	old, _ := filepath.Glob(path + ".bak-*")
	for _, f := range old {
		_ = os.Remove(f) // the upgrade from v1 wrote one
	}
	a, err = open(path)
	if err != nil {
		t.Fatal(err)
	}
	a.db.Close()
	if m, _ := filepath.Glob(path + ".bak-*"); len(m) != 0 {
		t.Fatalf("backups %v", m)
	}
}

func TestMigrationListIsSound(t *testing.T) {
	for i, m := range migrations {
		if m.name == "" || m.up == nil {
			t.Errorf("migration %d has no name or no step", i+1)
		}
	}
	seen := map[string]bool{}
	for _, m := range migrations {
		if seen[m.name] {
			t.Errorf("two migrations are named %q", m.name)
		}
		seen[m.name] = true
	}
	if len(migrations) == 0 || migrations[0].name != "baseline" {
		t.Error("migration 1 must stay the baseline")
	}
}

// Real use on an upgraded database: agents and the person still work.
func TestUpgradedDatabaseWorks(t *testing.T) {
	a, err := openWith(v1DB(t), withLater(len(later)))
	if err != nil {
		t.Fatal(err)
	}
	e := newEnv(t, a)
	e.tool("start_issue", map[string]any{"issue": "PAN-2"}, false)
	e.tool("start_issue", map[string]any{"issue": "PAN-1"}, true) // inbox: not ready
	e.tool("start_issue", map[string]any{"issue": "OLD-1"}, false)
	if i := e.issue("PAN-2"); i.Status != "running" {
		t.Fatalf("%+v", i)
	}
	if i := e.issue("PAN-5"); i.Status != "done" || i.Changed != "Did a thing" {
		t.Fatalf("%+v", i)
	}
	e.api("POST", "/api/issues/PAN-4/answer", map[string]string{"text": "A"}, 200)
	e.api("POST", "/api/import", map[string]any{"key": "pan", "name": "Pantry", "text": sample}, 200)
}

// Milestones of a version-1 database get numbers per project, in id order.
func TestMilestoneNumbersBackfilled(t *testing.T) {
	a, err := open(v1DB(t))
	if err != nil {
		t.Fatal(err)
	}
	defer a.db.Close()
	s, err := a.state()
	if err != nil {
		t.Fatal(err)
	}
	var codes []string
	for _, m := range s.Milestones {
		codes = append(codes, m.Code)
	}
	if want := []string{"PAN-M1", "PAN-M2"}; !reflect.DeepEqual(codes, want) {
		t.Fatalf("codes %v, want %v", codes, want)
	}
}
