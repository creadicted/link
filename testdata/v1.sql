-- Frozen copy of the database as Link shipped it at schema version 1. Never edit:
-- migration tests upgrade this file's contents.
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
PRAGMA user_version = 1;
PRAGMA user_version = 1;

INSERT INTO projects VALUES ('PAN', 'Pantry', 'Recipe app', 'https://example.com/pan', '1.0', 'Ship it', 1000);
INSERT INTO projects VALUES ('OLD', 'Old', '', '', '', '', 1001);
INSERT INTO milestones VALUES (1, 'PAN', 'Offline sync', '2026-09-01', 'Works offline');
INSERT INTO milestones VALUES (2, 'PAN', 'Public beta', '', '');
INSERT INTO issues (id, project, num, title, why, status, milestone, priority, agent, week, source, ask_kind, ask, ask_context, ask_options, changed, changed_at, created) VALUES
 ('PAN-1', 'PAN', 1, 'Inbox item',    'why 1', 'inbox',   NULL, 'Low',    '',       0, 'Claude', '', '', '', '[]', '', 0, 2000),
 ('PAN-2', 'PAN', 2, 'Ready item',    '',      'ready',   1,    'High',   '',       1, '',       '', '', '', '[]', '', 0, 2001),
 ('PAN-3', 'PAN', 3, 'Running item',  '',      'running', 1,    'Medium', 'Claude', 1, '',       '', '', '', '[]', '', 0, 2002),
 ('PAN-4', 'PAN', 4, 'Needs answer',  '',      'needs',   2,    'Medium', 'Claude', 0, '',       'choice', 'Which one?', 'A is simpler', '["A","B"]', '', 0, 2003),
 ('PAN-5', 'PAN', 5, 'Done item',     '',      'done',    2,    'Medium', '',       0, '',       '', '', '', '[]', 'Did a thing', 4000, 2004),
 ('PAN-6', 'PAN', 6, 'Dropped item',  '',      'dropped', NULL, 'Low',    '',       0, '',       '', '', '', '[]', '', 0, 2005),
 ('OLD-1', 'OLD', 1, 'Other project', '',      'ready',   NULL, 'Medium', '',       0, '',       '', '', '', '[]', '', 0, 2006);
INSERT INTO checks VALUES (1, 'PAN-3', 'Saving works offline', 1), (2, 'PAN-3', 'Sync on reconnect', 0);
INSERT INTO steps VALUES (1, 'PAN-5', 'Open the app and try it', 1);
INSERT INTO tests VALUES (1, 'PAN-3', 'Unit tests', 'go test ./...', '42 passed', 1, 3000), (2, 'PAN-3', 'E2E', '', '1 failed', 0, 3001);
INSERT INTO log VALUES (1, 'PAN-3', 2500, 'Claude', 'Started work.'), (2, 'PAN-5', 3900, 'You', 'Finished work.');
INSERT INTO links VALUES ('blocks', 'PAN-2', 'PAN-3'), ('related', 'PAN-1', 'PAN-6');
INSERT INTO sessions VALUES ('sess-1', 'PAN-3', 2500);
INSERT INTO costs VALUES ('req-1', 'sess-1', 'PAN-3', 2600, 'claude-sonnet', 0.25, 1200), ('req-2', 'sess-x', NULL, 2700, 'claude-haiku', 0.01, 50);
INSERT INTO meta VALUES ('seen', 1000);
