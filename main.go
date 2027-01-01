// Link is a small issue tracker for one person and their coding agents.
//
// This one file holds everything: the SQLite database, the rules for how
// issues move, the JSON API, the MCP server for agents, the cost collector for
// Claude Code and the web UI (at the bottom). It listens on this computer only.
//
//	go build -o link . && ./link
package main

import (
	"cmp"
	"context"
	"database/sql"
	"embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	_ "modernc.org/sqlite"
)

//go:embed VERSION
var versionFile string

var version = strings.TrimSpace(versionFile)

func main() {
	dir, err := os.UserConfigDir()
	if err != nil {
		dir = "."
	}
	cfg, err := loadConfig(os.Args[1:], os.Getenv, dir, os.Stderr)
	if errors.Is(err, flag.ErrHelp) {
		return
	}
	if err != nil {
		log.Fatalf("Link could not start: %v", err)
	}
	if cfg.Version {
		fmt.Println(version)
		return
	}
	if cfg.Healthcheck {
		if err := healthcheck(cfg.Host, cfg.Port); err != nil {
			fmt.Fprintln(os.Stderr, "unhealthy:", err)
			os.Exit(1)
		}
		return
	}
	webDir = cfg.Web

	if err := os.MkdirAll(filepath.Dir(cfg.DB), 0o700); err != nil {
		log.Fatal(err)
	}
	app, err := open(cfg.DB)
	if err != nil {
		log.Fatal(err)
	}
	app.allowed = cfg.AllowedHosts
	defer app.db.Close()

	ln, err := net.Listen("tcp", net.JoinHostPort(cfg.Host, fmt.Sprint(cfg.Port)))
	if err != nil {
		log.Fatalf("Link could not start: %v. If it is already running, open http://localhost:%d, or pick another port with -port or LINK_PORT.", err, cfg.Port)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	srv := &http.Server{Handler: app.handler(), ReadHeaderTimeout: 10 * time.Second,
		BaseContext: func(net.Listener) context.Context { return ctx }}
	go func() {
		<-ctx.Done()
		end, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = srv.Shutdown(end)
	}()
	fmt.Printf("Link %s\n  web       http://localhost:%d\n  agents    http://localhost:%d/mcp\n  database  %s\n  listening %s\n", version, cfg.Port, cfg.Port, cfg.DB, ln.Addr())
	if len(cfg.AllowedHosts) > 0 {
		fmt.Printf("  also answers to %s\n", strings.Join(cfg.AllowedHosts, ", "))
	}
	if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
}

// healthcheck asks the Link listening on host:port whether it works. It runs
// inside the same container, so it goes to the loopback address when Link
// listens on all addresses, and sends a Host header that local() accepts.
func healthcheck(host string, port int) error {
	if ip := net.ParseIP(strings.Trim(host, "[]")); host == "" || (ip != nil && ip.IsUnspecified()) {
		host = "127.0.0.1"
	}
	req, err := http.NewRequest("GET", "http://"+net.JoinHostPort(host, fmt.Sprint(port))+"/api/health", nil)
	if err != nil {
		return err
	}
	req.Host = "localhost"
	res, err := (&http.Client{Timeout: 4 * time.Second}).Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("status %d", res.StatusCode)
	}
	return nil
}

// ---------------------------------------------------------------- database

// App owns the database and tells open pages when something changed.
type App struct {
	db      *sql.DB
	mu      sync.Mutex
	allowed []string // host names besides localhost that local() lets in
	subs    map[chan struct{}]bool
}

func open(path string) (*App, error) { return openWith(path, migrations) }

// openWith is open with an explicit migration list, so tests can add steps.
func openWith(path string, list []migration) (*App, error) {
	q := url.Values{"_pragma": {"journal_mode(WAL)", "busy_timeout(5000)", "foreign_keys(1)"}}
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(path)+"?"+q.Encode())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1) // one writer at a time keeps the rules below free of races
	if err := migrate(db, path, list); err != nil {
		db.Close()
		return nil, fmt.Errorf("open %s: %w", path, err)
	}
	a := &App{db: db, subs: map[chan struct{}]bool{}}
	_, err = db.Exec(`INSERT OR IGNORE INTO meta VALUES ('seen', ?)`, now())
	return a, err
}

func now() int64 { return time.Now().UnixMilli() }

func (a *App) subscribe() (chan struct{}, func()) {
	ch := make(chan struct{}, 1)
	a.mu.Lock()
	a.subs[ch] = true
	a.mu.Unlock()
	return ch, func() { a.mu.Lock(); delete(a.subs, ch); a.mu.Unlock() }
}

func (a *App) notify() {
	a.mu.Lock()
	defer a.mu.Unlock()
	for ch := range a.subs {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
}

// Problem is an error whose text is meant for the reader, person or agent.
type Problem struct {
	Code int
	Text string
}

func (p Problem) Error() string { return p.Text }
func bad(f string, v ...any) error {
	return Problem{http.StatusBadRequest, fmt.Sprintf(f, v...)}
}
func conflict(f string, v ...any) error {
	return Problem{http.StatusConflict, fmt.Sprintf(f, v...)}
}

// write runs fn in one transaction, with everything that fn needs already loaded.
func (a *App) write(fn func(*Tx) error) error {
	tx, err := a.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	st, err := load(tx)
	if err != nil {
		return err
	}
	t := &Tx{Tx: tx, st: st, at: now()}
	if err := fn(t); err != nil {
		return err
	}
	if t.err != nil {
		return t.err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	a.notify()
	return nil
}

func (a *App) state() (*State, error) {
	tx, err := a.db.Begin()
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	return load(tx)
}

// Tx is a transaction plus the state from before it. The first failed exec sticks.
type Tx struct {
	*sql.Tx
	st  *State
	at  int64
	err error
}

func (t *Tx) exec(q string, args ...any) int64 {
	if t.err != nil {
		return 0
	}
	r, err := t.Exec(q, args...)
	if err != nil {
		t.err = err
		return 0
	}
	id, _ := r.LastInsertId()
	return id
}

// addMilestone inserts a milestone with the next number of its project and returns its row id.
func (t *Tx) addMilestone(project, name, due, goal string) int64 {
	return t.exec(`INSERT INTO milestones (project, num, name, due, goal) VALUES (?, (SELECT coalesce(max(num), 0) + 1 FROM milestones WHERE project = ?), ?,?,?)`, project, project, name, due, goal)
}

func (t *Tx) log(issue, who, text string) {
	t.exec(`INSERT INTO log (issue, at, who, text) VALUES (?,?,?,?)`, issue, t.at, who, text)
}

// changed sets the tag that Catch up and the board show until you mark it as seen.
func (t *Tx) changed(issue, text string) {
	t.exec(`UPDATE issues SET changed = ?, changed_at = ? WHERE id = ?`, text, t.at, issue)
}

// ------------------------------------------------------------------- state

type Project struct {
	Key     string `json:"key"`
	Name    string `json:"name"`
	Desc    string `json:"desc"`
	Repo    string `json:"repo"`
	Version string `json:"version"`
	Goal    string `json:"goal"`
}

type Milestone struct {
	ID      int64  `json:"id"`
	Project string `json:"project"`
	Name    string `json:"name"`
	Num     int    `json:"num"`  // per project, never reused
	Code    string `json:"code"` // KEY-M<num>, like LNK-M1
	Due     string `json:"due"`
	Goal    string `json:"goal"`
}

type Check struct {
	ID   int64  `json:"id"`
	Text string `json:"text"`
	Done bool   `json:"done"`
}

// Step is something only the person can do before approving, such as trying the feature.
type Step struct {
	ID   int64  `json:"id"`
	Text string `json:"text"`
	Done bool   `json:"done"`
}

// TestRun is one test the agent ran: what it was, the command, and how it went.
type TestRun struct {
	ID      int64  `json:"id"`
	Name    string `json:"name"`
	Command string `json:"command,omitempty"`
	Result  string `json:"result,omitempty"`
	Passed  bool   `json:"passed"`
	At      int64  `json:"at"`
}

type Entry struct {
	Issue string `json:"issue,omitempty"`
	At    int64  `json:"at"`
	Who   string `json:"who"`
	Text  string `json:"text"`
}

type Issue struct {
	ID           string    `json:"id"`
	Project      string    `json:"project"`
	Num          int       `json:"num"`
	Title        string    `json:"title"`
	Why          string    `json:"why,omitempty"`
	Description  string    `json:"description,omitempty"` // markdown body: goal, read first, out of scope
	Topic        string    `json:"topic,omitempty"`
	Status      string    `json:"status"`
	Milestone    int64     `json:"milestoneId,omitempty"`
	MilestoneStr string    `json:"milestone,omitempty"`
	Priority     string    `json:"priority"`
	Agent        string    `json:"agent,omitempty"`
	Week         bool      `json:"week"`
	Source       string    `json:"source,omitempty"`
	AskKind      string    `json:"askKind,omitempty"`
	Ask          string    `json:"ask,omitempty"`
	AskContext   string    `json:"askContext,omitempty"`
	AskOptions   []string  `json:"askOptions,omitempty"`
	Changed      string    `json:"changed,omitempty"`
	ChangedAt    int64     `json:"changedAt,omitempty"`
	Checks       []Check   `json:"checks,omitempty"`
	Steps        []Step    `json:"steps,omitempty"`
	Tests        []TestRun `json:"tests,omitempty"`
	BlockedBy    []string  `json:"blockedBy,omitempty"`
	OpenBlockers []string  `json:"openBlockers,omitempty"`
	Blocks       []string  `json:"blocks,omitempty"`
	Related      []string  `json:"related,omitempty"`
	Cost         float64   `json:"costUsd,omitempty"`
	Created      int64     `json:"createdAt,omitempty"`
	StartedAt    int64     `json:"startedAt,omitempty"`  // first "Started work." in the log
	FinishedAt   int64     `json:"finishedAt,omitempty"` // last time it was finished, approved or marked done
	Log          []Entry   `json:"log,omitempty"`
}

func (i *Issue) blocked() bool { return i.Status == "ready" && len(i.OpenBlockers) > 0 }

type Cost struct {
	Name string  `json:"name"`
	Usd  float64 `json:"usd"`
}

type State struct {
	Projects   []Project        `json:"projects"`
	Milestones []Milestone      `json:"milestones"`
	Issues     []*Issue         `json:"issues"`
	Recent     []Entry          `json:"recent"`
	Month      []Cost           `json:"month"`
	Meta       map[string]int64 `json:"meta"`
	byID       map[string]*Issue
}

func rows[T any](tx *sql.Tx, scan func(*sql.Rows) (T, error), q string, args ...any) ([]T, error) {
	r, err := tx.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	out := []T{}
	for r.Next() {
		v, err := scan(r)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, r.Err()
}

// load reads everything. One person's issues fit in memory many times over.
func load(tx *sql.Tx) (*State, error) {
	s := &State{byID: map[string]*Issue{}, Meta: map[string]int64{}}
	var err error
	fail := func(e error) bool { err = cmp.Or(err, e); return err != nil }
	var e error
	s.Projects, e = rows(tx, func(r *sql.Rows) (p Project, err error) {
		return p, r.Scan(&p.Key, &p.Name, &p.Desc, &p.Repo, &p.Version, &p.Goal)
	}, `SELECT key, name, descr, repo, version, goal FROM projects ORDER BY created, key`)
	if fail(e) {
		return nil, err
	}
	s.Milestones, e = rows(tx, func(r *sql.Rows) (m Milestone, err error) {
		err = r.Scan(&m.ID, &m.Project, &m.Num, &m.Name, &m.Due, &m.Goal)
		m.Code = fmt.Sprintf("%s-M%d", m.Project, m.Num)
		return m, err
	}, `SELECT id, project, num, name, due, goal FROM milestones ORDER BY id`)
	if fail(e) {
		return nil, err
	}
	s.Issues, e = rows(tx, func(r *sql.Rows) (*Issue, error) {
		i, opts := &Issue{}, ""
		err := r.Scan(&i.ID, &i.Project, &i.Num, &i.Title, &i.Why, &i.Description, &i.Topic, &i.Status, &i.Milestone, &i.MilestoneStr, &i.Priority, &i.Agent,
			&i.Week, &i.Source, &i.AskKind, &i.Ask, &i.AskContext, &opts, &i.Changed, &i.ChangedAt, &i.Cost, &i.StartedAt, &i.FinishedAt, &i.Created)
		if err == nil {
			err = json.Unmarshal([]byte(opts), &i.AskOptions)
		}
		s.byID[i.ID] = i
		return i, err
	}, `SELECT i.id, i.project, i.num, i.title, i.why, i.description, i.topic, i.status, coalesce(i.milestone, 0), coalesce(m.name, ''), i.priority, i.agent,
		i.week, i.source, i.ask_kind, i.ask, i.ask_context, i.ask_options, i.changed, i.changed_at,
		coalesce((SELECT sum(usd) FROM costs c WHERE c.issue = i.id), 0),
		coalesce((SELECT min(at) FROM log l WHERE l.issue = i.id AND l.text = 'Started work.'), 0),
		coalesce((SELECT max(at) FROM log l WHERE l.issue = i.id AND (l.text IN ('Finished work.', 'Marked this as done.', 'Approved.') OR l.text LIKE 'Finished: %')), 0),
		i.created
		FROM issues i LEFT JOIN milestones m ON m.id = i.milestone ORDER BY i.project, i.num`)
	if fail(e) {
		return nil, err
	}
	_, e = rows(tx, func(r *sql.Rows) (c Check, err error) {
		var id string
		err = r.Scan(&c.ID, &id, &c.Text, &c.Done)
		if i := s.byID[id]; i != nil {
			i.Checks = append(i.Checks, c)
		}
		return c, err
	}, `SELECT id, issue, text, done FROM checks ORDER BY id`)
	if fail(e) {
		return nil, err
	}
	_, e = rows(tx, func(r *sql.Rows) (c Step, err error) {
		var id string
		err = r.Scan(&c.ID, &id, &c.Text, &c.Done)
		if i := s.byID[id]; i != nil {
			i.Steps = append(i.Steps, c)
		}
		return c, err
	}, `SELECT id, issue, text, done FROM steps ORDER BY id`)
	if fail(e) {
		return nil, err
	}
	_, e = rows(tx, func(r *sql.Rows) (c TestRun, err error) {
		var id string
		err = r.Scan(&c.ID, &id, &c.Name, &c.Command, &c.Result, &c.Passed, &c.At)
		if i := s.byID[id]; i != nil {
			i.Tests = append(i.Tests, c)
		}
		return c, err
	}, `SELECT id, issue, name, command, result, passed, at FROM tests ORDER BY id`)
	if fail(e) {
		return nil, err
	}
	_, e = rows(tx, func(r *sql.Rows) (_ bool, err error) {
		var kind, x, y string
		err = r.Scan(&kind, &x, &y)
		a, b := s.byID[x], s.byID[y]
		if err != nil || a == nil || b == nil {
			return false, err
		}
		if kind == "related" {
			a.Related, b.Related = append(a.Related, y), append(b.Related, x)
			return
		}
		a.Blocks, b.BlockedBy = append(a.Blocks, y), append(b.BlockedBy, x)
		if a.Status != "done" && a.Status != "dropped" {
			b.OpenBlockers = append(b.OpenBlockers, x)
		}
		return
	}, `SELECT kind, a, b FROM links ORDER BY rowid`)
	if fail(e) {
		return nil, err
	}
	_, e = rows(tx, func(r *sql.Rows) (_ bool, err error) {
		var k string
		var v int64
		err = r.Scan(&k, &v)
		s.Meta[k] = v
		return
	}, `SELECT key, value FROM meta`)
	if fail(e) {
		return nil, err
	}
	s.Recent, e = rows(tx, func(r *sql.Rows) (l Entry, err error) {
		return l, r.Scan(&l.Issue, &l.At, &l.Who, &l.Text)
	}, `SELECT issue, at, who, text FROM log WHERE at > ? AND who <> 'You' ORDER BY id DESC LIMIT 60`, s.Meta["seen"])
	if fail(e) {
		return nil, err
	}
	t := time.Now()
	month := time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, t.Location()).UnixMilli()
	s.Month, e = rows(tx, func(r *sql.Rows) (c Cost, err error) { return c, r.Scan(&c.Name, &c.Usd) },
		`SELECT CASE WHEN c.issue IS NULL THEN '' ELSE coalesce(nullif(i.agent, ''), 'Claude') END AS n, sum(c.usd)
		 FROM costs c LEFT JOIN issues i ON i.id = c.issue WHERE c.at >= ? GROUP BY n ORDER BY 2 DESC`, month)
	fail(e)
	return s, err
}

func (s *State) issue(id string) (*Issue, error) {
	if i := s.byID[strings.ToUpper(strings.TrimSpace(id))]; i != nil {
		return i, nil
	}
	return nil, Problem{http.StatusNotFound, fmt.Sprintf("There is no issue %q.", id)}
}

func (s *State) project(key string) (*Project, error) {
	for i := range s.Projects {
		if p := &s.Projects[i]; strings.EqualFold(p.Key, key) || strings.EqualFold(p.Name, key) {
			return p, nil
		}
	}
	keys := []string{}
	for _, p := range s.Projects {
		keys = append(keys, p.Key+" ("+p.Name+")")
	}
	return nil, Problem{http.StatusNotFound, fmt.Sprintf("There is no project %q. Projects: %s.", key, cmp.Or(strings.Join(keys, ", "), "none yet"))}
}

// is reports whether ref is this milestone's name or its code, ignoring case.
func (m Milestone) is(ref string) bool {
	return strings.EqualFold(m.Name, ref) || strings.EqualFold(m.Code, ref)
}

// milestone finds a milestone of the project by name or code (PAN-M1).
func (s *State) milestone(project, name string) (id int64, err error) {
	if name == "" {
		return 0, nil
	}
	names := []string{}
	for _, m := range s.Milestones {
		if m.Project == project {
			if m.is(name) {
				return m.ID, nil
			}
			names = append(names, m.Code+" "+m.Name)
		}
	}
	return 0, bad("%s has no milestone %q. Milestones: %s.", project, name, cmp.Or(strings.Join(names, ", "), "none yet"))
}

// ------------------------------------------------------------------- rules
//
// Agents may start, ask, tick checks and send work for review. Only you can
// accept new work, answer, approve and mark an issue as done.

const you = "You"

func clean(s string, max int) string {
	s = strings.TrimSpace(s)
	if r := []rune(s); len(r) > max {
		s = string(r[:max])
	}
	return s
}

func null(id int64) any {
	if id == 0 {
		return nil
	}
	return id
}

var keyRule = regexp.MustCompile(`^[A-Z][A-Z0-9]{1,7}$`)

func (a *App) addProject(p Project) error {
	return a.write(func(t *Tx) error { return t.addProject(p) })
}

func (t *Tx) addProject(p Project) error {
	p.Key, p.Name = strings.ToUpper(strings.TrimSpace(p.Key)), clean(p.Name, 80)
	if p.Name == "" {
		return bad("Give the project a name.")
	}
	if !keyRule.MatchString(p.Key) {
		return bad("The short key needs 2 to 8 letters or digits and starts with a letter, such as PAN.")
	}
	if _, err := t.st.project(p.Key); err == nil {
		return conflict("%s is already used by another project.", p.Key)
	}
	t.exec(`INSERT INTO projects (key, name, descr, repo, version, goal, created) VALUES (?,?,?,?,?,?,?)`,
		p.Key, p.Name, clean(p.Desc, 300), clean(p.Repo, 300), clean(p.Version, 60), clean(p.Goal, 200), t.at)
	return nil
}

// descMax caps an issue's markdown description, in characters.
const descMax = 20000

type NewIssue struct {
	Project   string   `json:"project"`
	Title     string   `json:"title"`
	Why       string   `json:"why"`
	Desc      string   `json:"description"`
	Topic     string   `json:"topic"`
	Milestone string   `json:"milestone"`
	Priority  string   `json:"priority"`
	Checks    []string `json:"checks"`
	Inbox     bool     `json:"inbox"`
	Source    string   `json:"source"`
}

func (a *App) addIssue(n NewIssue, who string) (id string, err error) {
	err = a.write(func(t *Tx) error {
		p, err := t.st.project(n.Project)
		if err != nil {
			return err
		}
		ms, err := t.st.milestone(p.Key, n.Milestone)
		if err != nil {
			return err
		}
		n.Project = p.Key
		num := 1
		for _, i := range t.st.Issues {
			if i.Project == p.Key {
				num = max(num, i.Num+1)
				if who != you && strings.EqualFold(i.Title, strings.TrimSpace(n.Title)) {
					if i.Status == "dropped" {
						return conflict("%s was already proposed as %s, and the person dropped it. Do not propose it again.", i.Title, i.ID)
					}
					return conflict("This already exists as %s (%s).", i.ID, i.Status)
				}
			}
		}
		id, err = t.addIssue(n, num, ms, who)
		return err
	})
	return id, err
}

func (t *Tx) addIssue(n NewIssue, num int, ms int64, who string) (string, error) {
	title := clean(n.Title, 200)
	if title == "" {
		return "", bad("Give the issue a title.")
	}
	n.Priority = cmp.Or(n.Priority, "Medium")
	if !slices.Contains([]string{"High", "Medium", "Low"}, n.Priority) {
		return "", bad("Priority is High, Medium or Low.")
	}
	status, text := "ready", "Wrote this issue."
	if n.Inbox {
		status, text = "inbox", "Proposed this issue."
	}
	id := fmt.Sprintf("%s-%d", n.Project, num)
	t.exec(`INSERT INTO issues (id, project, num, title, why, description, topic, status, milestone, priority, source, created) VALUES (?,?,?,?,?,?,?,?,?,?,?,?)`,
		id, n.Project, num, title, clean(n.Why, 4000), clean(n.Desc, descMax), clean(n.Topic, 60), status, null(ms), n.Priority, clean(n.Source, 200), t.at)
	for _, c := range n.Checks {
		if c = clean(c, 300); c != "" {
			t.exec(`INSERT INTO checks (issue, text) VALUES (?,?)`, id, c)
		}
	}
	t.log(id, who, text)
	return id, nil
}

func (t *Tx) status(i *Issue, status, changed string) {
	t.exec(`UPDATE issues SET status = ?, ask_kind = '', ask = '', ask_context = '', ask_options = '[]' WHERE id = ?`, status, i.ID)
	t.changed(i.ID, changed)
}

// act runs one step on one issue.
func (a *App) act(id string, fn func(*Tx, *Issue) error) error {
	return a.write(func(t *Tx) error {
		i, err := t.st.issue(id)
		if err != nil {
			return err
		}
		return fn(t, i)
	})
}

func (a *App) start(id, agent string, takeover bool) error {
	return a.act(id, func(t *Tx, i *Issue) error {
		switch {
		case i.Status == "running" && !takeover:
			return conflict("%s is already running with %s. If that session has ended, call start_issue again with takeover set to true.", i.ID, i.Agent)
		case i.Status == "inbox":
			return conflict("%s is still in the Inbox. The person has to accept it first.", i.ID)
		case i.Status == "needs":
			return conflict("%s is waiting for the person: %s", i.ID, i.Ask)
		case i.Status == "done" || i.Status == "dropped":
			return conflict("%s is %s.", i.ID, i.Status)
		case i.blocked():
			return conflict("%s is blocked by %s.", i.ID, strings.Join(i.OpenBlockers, ", "))
		}
		t.exec(`UPDATE issues SET agent = ? WHERE id = ?`, agent, i.ID)
		t.status(i, "running", "Started")
		t.log(i.ID, agent, "Started work.")
		return nil
	})
}

func (a *App) note(id, who, text string) error {
	return a.act(id, func(t *Tx, i *Issue) error {
		if text = clean(text, 2000); text == "" {
			return bad("The note is empty.")
		}
		t.log(i.ID, who, text)
		return nil
	})
}

func (a *App) ask(id, agent, question, context string, options []string) error {
	return a.act(id, func(t *Tx, i *Issue) error {
		if i.Status != "running" {
			return conflict("%s is %s. Start it before asking about it.", i.ID, i.Status)
		}
		if question = clean(question, 500); question == "" {
			return bad("Write the question.")
		}
		opts := []string{}
		for _, o := range options {
			if o = clean(o, 80); o != "" && len(opts) < 4 {
				opts = append(opts, o)
			}
		}
		js, _ := json.Marshal(opts)
		t.status(i, "needs", "Asked a question")
		t.exec(`UPDATE issues SET ask_kind = 'decision', ask = ?, ask_context = ?, ask_options = ? WHERE id = ?`,
			question, clean(context, 1500), string(js), i.ID)
		t.log(i.ID, agent, "Asked: "+question)
		return nil
	})
}

// maxTests keeps the test list an overview. Agents summarise, they do not paste logs.
const maxTests = 12

// recordTest notes one test the agent ran. Running the same test again replaces its last result.
func (a *App) recordTest(id, agent string, in TestRun) error {
	return a.act(id, func(t *Tx, i *Issue) error {
		if i.Status != "running" {
			return conflict("%s is %s. Start it before recording tests.", i.ID, i.Status)
		}
		in.Name, in.Command, in.Result = clean(in.Name, 120), clean(in.Command, 200), clean(in.Result, 160)
		if in.Name == "" {
			return bad("Say what the test covers.")
		}
		if !slices.ContainsFunc(i.Tests, func(x TestRun) bool { return x.Name == in.Name }) && len(i.Tests) >= maxTests {
			return bad("%s already lists %d tests. Record a summary per suite, not every test.", i.ID, maxTests)
		}
		t.exec(`DELETE FROM tests WHERE issue = ? AND name = ?`, i.ID, in.Name)
		t.exec(`INSERT INTO tests (issue, name, command, result, passed, at) VALUES (?,?,?,?,?,?)`, i.ID, in.Name, in.Command, in.Result, in.Passed, t.at)
		verb := "Test passes: "
		if !in.Passed {
			verb = "Test fails: "
		}
		t.log(i.ID, agent, verb+in.Name)
		return nil
	})
}

// setSteps lets the person add, tick and untick review steps. Agents cannot.
func (a *App) setSteps(id string, done, open []int64, add []string) error {
	return a.act(id, func(t *Tx, i *Issue) error {
		if i.Status == "dropped" {
			return conflict("%s is %s.", i.ID, i.Status)
		}
		for _, set := range []struct {
			ids []int64
			on  bool
		}{{done, true}, {open, false}} {
			for _, c := range set.ids {
				if !slices.ContainsFunc(i.Steps, func(x Step) bool { return x.ID == c }) {
					return bad("%s has no review step with id %d.", i.ID, c)
				}
				t.exec(`UPDATE steps SET done = ? WHERE id = ?`, set.on, c)
			}
		}
		for _, c := range add {
			if c = clean(c, 300); c != "" {
				t.exec(`INSERT INTO steps (issue, text) VALUES (?,?)`, i.ID, c)
			}
		}
		return nil
	})
}

func (a *App) review(id, agent, summary string, steps []string) error {
	return a.act(id, func(t *Tx, i *Issue) error {
		if i.Status != "running" {
			return conflict("%s is %s, so it cannot go to review.", i.ID, i.Status)
		}
		if summary = clean(summary, 1500); summary == "" {
			return bad("Write a short summary of what changed and what to look at.")
		}
		open := []string{}
		for _, c := range i.Checks {
			if !c.Done {
				open = append(open, fmt.Sprintf("%d (%s)", c.ID, c.Text))
			}
		}
		if len(open) > 0 {
			return conflict("These checks do not pass yet: %s. Finish them and call set_checks, or ask the person with ask_user.", strings.Join(open, "; "))
		}
		t.status(i, "needs", "Ready for review")
		if len(steps) > 0 { // each round of review starts with the steps for that round
			t.exec(`DELETE FROM steps WHERE issue = ?`, i.ID)
			for _, c := range steps {
				if c = clean(c, 300); c != "" {
					t.exec(`INSERT INTO steps (issue, text) VALUES (?,?)`, i.ID, c)
				}
			}
		}
		t.exec(`UPDATE issues SET ask_kind = 'review', ask = ?, ask_context = ? WHERE id = ?`, i.Title+" is finished. Is it good?", summary, i.ID)
		t.log(i.ID, agent, "Finished: "+summary)
		return nil
	})
}

func (a *App) answer(id, text string) error {
	return a.act(id, func(t *Tx, i *Issue) error {
		if i.Status != "needs" {
			return conflict("%s is not waiting for you any more.", i.ID)
		}
		if text = clean(text, 2000); text == "" {
			return bad("Write an answer first.")
		}
		verb, tag := "Answered: ", "Answered"
		if i.AskKind == "review" {
			verb, tag = "Asked for changes: ", "Changes asked"
		}
		t.status(i, "ready", tag)
		t.log(i.ID, you, verb+text)
		return nil
	})
}

// finish marks an issue as done and returns the issues that this unblocks.
func (a *App) finish(id string) (freed []string, err error) {
	err = a.act(id, func(t *Tx, i *Issue) error {
		if !slices.Contains([]string{"ready", "running", "needs"}, i.Status) {
			return conflict("%s is %s.", i.ID, i.Status)
		}
		text := "Marked this as done."
		if i.AskKind == "review" {
			text = "Approved."
		}
		t.status(i, "done", "Finished")
		t.exec(`UPDATE checks SET done = 1 WHERE issue = ? AND ? = 'review'`, i.ID, i.AskKind)
		t.log(i.ID, you, text)
		for _, b := range i.Blocks {
			if o := t.st.byID[b]; o.Status == "ready" && len(o.OpenBlockers) == 1 {
				freed = append(freed, b)
				t.changed(b, "Unblocked")
			}
		}
		return nil
	})
	return freed, err
}

func (a *App) sort(id string, accept bool) error {
	return a.act(id, func(t *Tx, i *Issue) error {
		if accept && i.Status != "inbox" {
			return conflict("%s has already been sorted.", i.ID)
		}
		// The person can drop an issue from the Inbox, ready or needs you. Not one an agent is
		// working on (it would lose its issue), and not one that is done or already dropped.
		if !accept && !slices.Contains([]string{"inbox", "ready", "needs"}, i.Status) {
			return conflict("%s is %s. Only an inbox, ready or waiting issue can be dropped.", i.ID, i.Status)
		}
		status, tag, text := "dropped", "Dropped", "Dropped this."
		if accept {
			status, tag, text = "ready", "New", "Accepted this from the Inbox."
		}
		t.status(i, status, tag)
		t.log(i.ID, you, text)
		return nil
	})
}

// remove deletes a dropped issue for good. Foreign keys cascade to its checks,
// steps, tests, log, links and sessions; cost rows stay, unattached.
func (a *App) remove(id string) error {
	return a.act(id, func(t *Tx, i *Issue) error {
		if i.Status != "dropped" {
			return conflict("%s is %s. Only dropped issues can be deleted.", i.ID, i.Status)
		}
		t.exec(`DELETE FROM issues WHERE id = ?`, i.ID)
		return nil
	})
}

func (a *App) setChecks(id, who string, done, open []int64, add []string) error {
	return a.act(id, func(t *Tx, i *Issue) error {
		if i.Status == "done" || i.Status == "dropped" {
			return conflict("%s is %s.", i.ID, i.Status)
		}
		for _, set := range []struct {
			ids []int64
			on  bool
		}{{done, true}, {open, false}} {
			for _, c := range set.ids {
				k := slices.IndexFunc(i.Checks, func(x Check) bool { return x.ID == c })
				if k < 0 {
					return bad("%s has no check with id %d.", i.ID, c)
				}
				t.exec(`UPDATE checks SET done = ? WHERE id = ?`, set.on, c)
				if set.on && !i.Checks[k].Done {
					t.log(i.ID, who, "Check passes: "+i.Checks[k].Text)
				}
			}
		}
		for _, c := range add {
			if c = clean(c, 300); c != "" {
				t.exec(`INSERT INTO checks (issue, text) VALUES (?,?)`, i.ID, c)
			}
		}
		return nil
	})
}

// IssueText is the text of an issue an agent may change. A nil field stays as
// it is. Status, priority, milestone and the week are the person's.
type IssueText struct {
	Title, Why, Description, Topic *string
}

// updateIssue lets an agent fix the words of an issue that is still open.
func (a *App) updateIssue(id, who string, in IssueText) error {
	return a.act(id, func(t *Tx, i *Issue) error {
		if i.Status == "done" || i.Status == "dropped" {
			return conflict("%s is %s.", i.ID, i.Status)
		}
		var changed []string
		for _, f := range []struct {
			name, col string
			val       *string
			max       int
		}{{"title", "title", in.Title, 200}, {"why", "why", in.Why, 4000}, {"description", "description", in.Description, descMax}, {"topic", "topic", in.Topic, 60}} {
			if f.val == nil {
				continue
			}
			v := clean(*f.val, f.max)
			if v == "" && f.name == "title" {
				return bad("The title cannot be empty.")
			}
			t.exec(`UPDATE issues SET `+f.col+` = ? WHERE id = ?`, v, i.ID)
			changed = append(changed, f.name)
		}
		if len(changed) == 0 {
			return bad("Give at least one of title, why, description or topic.")
		}
		t.log(i.ID, who, "Edited "+strings.Join(changed, ", ")+".")
		return nil
	})
}

// editCheck changes the text of a check, or removes it when remove is set and
// it has not passed yet.
func (a *App) editCheck(id, who string, check int64, text string, remove bool) error {
	return a.act(id, func(t *Tx, i *Issue) error {
		if i.Status == "done" || i.Status == "dropped" {
			return conflict("%s is %s.", i.ID, i.Status)
		}
		k := slices.IndexFunc(i.Checks, func(x Check) bool { return x.ID == check })
		if k < 0 {
			return bad("%s has no check with id %d.", i.ID, check)
		}
		c := i.Checks[k]
		if remove {
			if c.Done {
				return conflict("That check already passes. Untick it first.")
			}
			t.exec(`DELETE FROM checks WHERE id = ?`, c.ID)
			t.log(i.ID, who, "Removed check: "+c.Text)
			return nil
		}
		if text = clean(text, 300); text == "" {
			return bad("The check cannot be empty.")
		}
		t.exec(`UPDATE checks SET text = ? WHERE id = ?`, text, c.ID)
		t.log(i.ID, who, "Changed check: "+c.Text+" to: "+text)
		return nil
	})
}

func (a *App) link(kind, x, y string, on bool) error {
	return a.write(func(t *Tx) error {
		p, err := t.st.issue(x)
		if err != nil {
			return err
		}
		q, err := t.st.issue(y)
		if err != nil {
			return err
		}
		if p == q {
			return bad("An issue cannot be linked to itself.")
		}
		if kind != "blocks" && kind != "related" {
			return bad("A link is either blocks or related.")
		}
		if !on {
			t.exec(`DELETE FROM links WHERE kind = ? AND ((a = ? AND b = ?) OR (kind = 'related' AND a = ? AND b = ?))`, kind, p.ID, q.ID, q.ID, p.ID)
			return nil
		}
		if kind == "related" && slices.Contains(p.Related, q.ID) {
			return nil
		}
		if kind == "blocks" && t.st.reaches(q.ID, p.ID, map[string]bool{}) {
			return conflict("Not linked. %s and %s would block each other.", p.ID, q.ID)
		}
		t.exec(`INSERT OR IGNORE INTO links (kind, a, b) VALUES (?,?,?)`, kind, p.ID, q.ID)
		return nil
	})
}

func (s *State) reaches(from, to string, seen map[string]bool) bool {
	if from == to {
		return true
	}
	if seen[from] {
		return false
	}
	seen[from] = true
	return slices.ContainsFunc(s.byID[from].Blocks, func(n string) bool { return s.reaches(n, to, seen) })
}

func (a *App) withLog(id string) (*Issue, error) {
	tx, err := a.db.Begin()
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	s, err := load(tx)
	if err != nil {
		return nil, err
	}
	i, err := s.issue(id)
	if err != nil {
		return nil, err
	}
	i.Log, err = rows(tx, func(r *sql.Rows) (l Entry, err error) { return l, r.Scan(&l.At, &l.Who, &l.Text) },
		`SELECT at, who, text FROM log WHERE issue = ? ORDER BY id DESC LIMIT 100`, i.ID)
	return i, err
}

// ---------------------------------------------------------------- tasks.md

// writeDescription puts a description under its issue as an indented fenced
// block that importMD reads back. The fence is longer than any run of
// backticks inside, so code fences in the text do not end it early.
func writeDescription(b *strings.Builder, desc string) {
	if desc = strings.TrimSpace(desc); desc == "" {
		return
	}
	run, fence := 0, 3
	for _, r := range desc {
		if r == '`' {
			run++
			fence = max(fence, run+1)
		} else {
			run = 0
		}
	}
	ticks := strings.Repeat("`", fence)
	fmt.Fprintf(b, "  - description:\n    %smd\n", ticks)
	for line := range strings.Lines(strings.ReplaceAll(desc, "\r\n", "\n")) {
		fmt.Fprintf(b, "    %s\n", strings.TrimRight(line, "\n"))
	}
	fmt.Fprintf(b, "    %s\n", ticks)
}

func (s *State) tasksMD(key string) string {
	p, err := s.project(key)
	if err != nil {
		return ""
	}
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n", p.Name)
	group := func(name string, id int64) {
		first := true
		for _, i := range s.Issues {
			if i.Project != p.Key || i.Milestone != id || i.Status == "inbox" || i.Status == "dropped" {
				continue
			}
			if first {
				fmt.Fprintf(&b, "\n## %s\n\n", name)
				first = false
			}
			mark := map[string]string{"ready": " ", "running": "~", "needs": "?", "done": "x"}[i.Status]
			fmt.Fprintf(&b, "- [%s] %s %s\n", mark, i.ID, i.Title)
			writeDescription(&b, i.Description)
			if i.Status == "done" {
				continue
			}
			for _, c := range i.Checks {
				mark = " "
				if c.Done {
					mark = "x"
				}
				fmt.Fprintf(&b, "  - [%s] %s\n", mark, c.Text)
			}
			if i.blocked() {
				fmt.Fprintf(&b, "  - blocked by: %s\n", strings.Join(i.OpenBlockers, ", "))
			}
			if i.Ask != "" {
				fmt.Fprintf(&b, "  - waiting for you: %s\n", i.Ask)
			}
			for _, st := range i.Steps {
				if i.AskKind == "review" {
					fmt.Fprintf(&b, "  - review step%s: %s\n", map[bool]string{true: " done"}[st.Done], st.Text)
				}
			}
		}
	}
	for _, m := range s.Milestones {
		if m.Project == p.Key {
			group(m.Name, m.ID)
		}
	}
	group("No milestone", 0)
	return b.String()
}

var (
	heading  = regexp.MustCompile(`^#{1,6}\s+(.+?)\s*#*$`)
	box      = regexp.MustCompile(`^(\s*)(?:[-*+]|\d+[.)])\s+\[(.)\]\s+(.+)$`)
	bullet   = regexp.MustCompile(`^\s+(?:[-*+]|\d+[.)])\s+(.+)$`)
	stepLine = regexp.MustCompile(`(?i)^review step( done)?:\s*(.+)$`)
	ownID    = regexp.MustCompile(`^([A-Z][A-Z0-9]{1,7}-\d+)\s+(.+)$`)
)

type Imported struct {
	Issues     int      `json:"issues"`
	Milestones int      `json:"milestones"`
	Skipped    int      `json:"skipped"`            // already there, nothing to add
	Reviews    int      `json:"reviews"`            // issues put into "ready for review" by a [?] line
	Updated    int      `json:"updated"`            // existing issues that got checks, dates or a priority
	Links      int      `json:"links"`              // blocked-by links added
	Warnings   []string `json:"warnings,omitempty"` // lines that could not be used
}

// toReview puts an issue into "ready for review" with the steps for the person. The
// issue has to be there already. Used when importing a [?] line.
func (t *Tx) toReview(i *Issue, context string, steps []string, done []bool) {
	i.Status = "needs"
	t.status(i, "needs", "Ready for review")
	t.exec(`UPDATE issues SET ask_kind = 'review', ask = ?, ask_context = ? WHERE id = ?`, i.Title+" is finished. Is it good?", clean(context, 1500), i.ID)
	t.exec(`DELETE FROM steps WHERE issue = ?`, i.ID)
	for n, c := range steps {
		if c = clean(c, 300); c != "" {
			t.exec(`INSERT INTO steps (issue, text, done) VALUES (?,?,?)`, i.ID, c, done[n])
		}
	}
	t.log(i.ID, you, "Imported as ready for review.")
}

// parseWhen reads 2026-12-27 (taken as noon) or 2026-12-27 14:30, in local time.
func parseWhen(s string) (int64, bool) {
	s = strings.TrimSpace(s)
	for _, layout := range []string{"2006-01-02 15:04", "2006-01-02T15:04", "2006-01-02"} {
		if d, err := time.ParseInLocation(layout, s, time.Local); err == nil {
			if layout == "2006-01-02" {
				d = d.Add(12 * time.Hour)
			}
			return d.UnixMilli(), true
		}
	}
	return 0, false
}

// importItem is one issue as written in the file.
type importItem struct {
	NewIssue
	mark                     string
	done                     []bool
	ms                       string
	steps                    []string
	sdone                    []bool
	blocked                  []string
	started, finished, level string
	issue                    *Issue
}

var (
	descMark = regexp.MustCompile(`(?i)^\s+[-*+]\s+description:\s*$`)
	descOpen = regexp.MustCompile("^\\s+(`{3,})md\\s*$")
	metaLine = regexp.MustCompile(`(?i)^(blocked by|started|finished|priority):\s*(.+)$`)
	issueID  = regexp.MustCompile(`^[A-Z][A-Z0-9]{1,7}-\d+$`)
)

// importMD reads headings as milestones, checkboxes as issues and nested
// checkboxes as checks. [x] is done and [?] is "ready for review". Plain lines
// under an issue are its "why", except these, which say more about it:
//
//	review step: ...       something only the person can do (also: review step done:)
//	blocked by: A, B       issue ids or titles that have to be done first
//	started: 2026-12-27    when work began (a date, or date and time)
//	finished: 2026-12-28   when it was finished
//	priority: High         High, Medium or Low
//
// Importing again is safe. Issues that are there are matched by title and only
// get what they miss: checks, dates, links, a priority, and, for a [?] line on a
// Ready or Done issue, the move to review.
func (a *App) importMD(p Project, text string) (res Imported, err error) {
	err = a.write(func(t *Tx) error {
		if old, err := t.st.project(p.Key); err == nil {
			p = *old
		} else if err := t.addProject(p); err != nil {
			return err
		}
		p.Key = strings.ToUpper(strings.TrimSpace(p.Key))
		num, have, ms := 0, map[string]*Issue{}, map[string]int64{}
		for _, i := range t.st.Issues {
			if i.Project == p.Key {
				num = max(num, i.Num)
				have[strings.ToLower(i.Title)] = i
			}
		}
		for _, m := range t.st.Milestones {
			if m.Project == p.Key {
				ms[strings.ToLower(m.Name)] = m.ID
			}
		}
		fresh := map[string]*Issue{} // issues made by this import
		warn := func(f string, args ...any) { res.Warnings = append(res.Warnings, fmt.Sprintf(f, args...)) }
		var items []*importItem
		var cur *importItem
		section, fence, wait := "", "", false // fence: inside a description block; wait: "- description:" seen
		for line := range strings.Lines(strings.ReplaceAll(text, "\t", "    ")) {
			raw := strings.TrimRight(line, "\r\n")
			line = strings.TrimRight(line, "\r\n ")
			if fence != "" {
				if strings.TrimSpace(line) == fence {
					fence = ""
				} else {
					cur.Desc += strings.TrimPrefix(raw, "    ") + "\n"
				}
				continue
			}
			if wait {
				wait = false
				if m := descOpen.FindStringSubmatch(line); m != nil && cur != nil {
					fence = m[1]
					continue
				}
			}
			if cur != nil && descMark.MatchString(line) {
				wait = true
				continue
			}
			if m := heading.FindStringSubmatch(line); m != nil {
				cur, section = nil, clean(m[1], 80)
				if strings.HasPrefix(line, "# ") || strings.EqualFold(section, "No milestone") {
					section = ""
				}
			} else if m := box.FindStringSubmatch(line); m != nil {
				if len(m[1]) > 1 && cur != nil {
					cur.Checks = append(cur.Checks, m[3])
					cur.done = append(cur.done, strings.EqualFold(m[2], "x"))
					continue
				}
				title := m[3]
				if own := ownID.FindStringSubmatch(title); own != nil && strings.HasPrefix(own[1], p.Key+"-") {
					title = own[2]
				}
				cur = &importItem{NewIssue: NewIssue{Project: p.Key, Title: title}, mark: strings.ToLower(m[2]), ms: section}
				items = append(items, cur)
			} else if m := bullet.FindStringSubmatch(line); m != nil && cur != nil {
				if st := stepLine.FindStringSubmatch(m[1]); st != nil {
					cur.steps, cur.sdone = append(cur.steps, st[2]), append(cur.sdone, st[1] != "")
				} else if k := metaLine.FindStringSubmatch(m[1]); k != nil {
					switch strings.ToLower(k[1]) {
					case "blocked by":
						for _, b := range strings.Split(k[2], ",") {
							if b = strings.TrimSpace(b); b != "" {
								cur.blocked = append(cur.blocked, b)
							}
						}
					case "started":
						cur.started = k[2]
					case "finished":
						cur.finished = k[2]
					case "priority":
						cur.level = strings.ToUpper(k[2][:1]) + strings.ToLower(k[2][1:])
					}
				} else {
					cur.Why = strings.TrimSpace(cur.Why + "\n" + m[1])
				}
			}
		}

		for _, it := range items {
			k := strings.ToLower(clean(it.Title, 200))
			old := have[k]
			if old == nil {
				var mid int64
				if it.ms != "" {
					if mid = ms[strings.ToLower(it.ms)]; mid == 0 {
						mid = t.addMilestone(p.Key, it.ms, "", "")
						ms[strings.ToLower(it.ms)] = mid
						res.Milestones++
					}
				}
				num++
				checks := it.Checks
				it.Checks = nil
				if slices.Contains([]string{"High", "Medium", "Low"}, it.level) {
					it.Priority = it.level
				} else if it.level != "" {
					warn("%s: priority is High, Medium or Low, not %q.", it.Title, it.level)
				}
				id, err := t.addIssue(it.NewIssue, num, mid, you)
				if err != nil {
					return err
				}
				for n, c := range checks {
					t.exec(`INSERT INTO checks (issue, text, done) VALUES (?,?,?)`, id, clean(c, 300), it.done[n])
				}
				old = &Issue{ID: id, Title: clean(it.Title, 200), Status: "ready"}
				have[k], fresh[id] = old, old
				switch it.mark {
				case "x":
					t.exec(`UPDATE issues SET status = 'done' WHERE id = ?`, id)
					old.Status = "done"
				case "?":
					t.toReview(old, it.Why, it.steps, it.sdone)
					res.Reviews++
				}
				res.Issues++
				it.issue = old
				it.dates(t, old, warn)
				continue
			}

			// An issue that is already there only gets what it misses.
			it.issue = old
			changed := false
			if d := strings.TrimSpace(it.Desc); d != "" && old.Description == "" {
				t.exec(`UPDATE issues SET description = ? WHERE id = ?`, clean(d, descMax), old.ID)
				changed = true
			}
			if it.mark == "?" && (old.Status == "ready" || old.Status == "done") {
				t.toReview(old, cmp.Or(it.Why, old.Why), it.steps, it.sdone)
				res.Reviews++
				it.dates(t, old, warn)
				continue
			}
			for n, c := range it.Checks {
				if c = clean(c, 300); c != "" && !slices.ContainsFunc(old.Checks, func(x Check) bool { return strings.EqualFold(x.Text, c) }) {
					t.exec(`INSERT INTO checks (issue, text, done) VALUES (?,?,?)`, old.ID, c, it.done[n])
					changed = true
				}
			}
			if it.level != "" && it.level != old.Priority {
				if !slices.Contains([]string{"High", "Medium", "Low"}, it.level) {
					warn("%s: priority is High, Medium or Low, not %q.", old.ID, it.level)
				} else {
					t.exec(`UPDATE issues SET priority = ? WHERE id = ?`, it.level, old.ID)
					changed = true
				}
			}
			changed = it.dates(t, old, warn) || changed
			if changed {
				res.Updated++
			} else {
				res.Skipped++
			}
		}

		// Links last, so that an issue can name one that comes later in the file.
		blocks := map[string][]string{}
		for _, i := range t.st.Issues {
			blocks[i.ID] = slices.Clone(i.Blocks)
		}
		reaches := func(from, to string) bool {
			seen := map[string]bool{}
			var walk func(string) bool
			walk = func(n string) bool {
				if n == to {
					return true
				}
				if seen[n] {
					return false
				}
				seen[n] = true
				return slices.ContainsFunc(blocks[n], walk)
			}
			return walk(from)
		}
		for _, it := range items {
			for _, ref := range it.blocked {
				var by *Issue
				if issueID.MatchString(strings.ToUpper(ref)) {
					by = cmp.Or(fresh[strings.ToUpper(ref)], t.st.byID[strings.ToUpper(ref)])
				}
				if by == nil {
					by = have[strings.ToLower(ref)]
				}
				switch {
				case by == nil:
					warn("%s: no issue %q to be blocked by.", it.issue.ID, ref)
				case by.ID == it.issue.ID:
					warn("%s cannot block itself.", by.ID)
				case slices.Contains(blocks[by.ID], it.issue.ID):
					// already linked
				case reaches(it.issue.ID, by.ID):
					warn("%s is not blocked by %s, because %s already waits for %s.", it.issue.ID, by.ID, by.ID, it.issue.ID)
				default:
					t.exec(`INSERT OR IGNORE INTO links (kind, a, b) VALUES ('blocks',?,?)`, by.ID, it.issue.ID)
					blocks[by.ID] = append(blocks[by.ID], it.issue.ID)
					res.Links++
				}
			}
		}
		return nil
	})
	return res, err
}

// dates writes the start and finish of an issue into its log, with the dates the
// file gives, if the issue has none yet. It reports whether it wrote anything.
func (it *importItem) dates(t *Tx, i *Issue, warn func(string, ...any)) (wrote bool) {
	add := func(raw, text string) {
		if raw == "" {
			return
		}
		at, ok := parseWhen(raw)
		if !ok {
			warn("%s: %q is not a date. Use 2026-12-27 or 2026-12-27 14:30.", i.ID, raw)
			return
		}
		t.exec(`INSERT INTO log (issue, at, who, text) VALUES (?,?,?,?)`, i.ID, at, you, text)
		wrote = true
	}
	if i.StartedAt == 0 {
		add(it.started, "Started work.")
	}
	if i.FinishedAt == 0 && i.Status != "ready" {
		add(it.finished, "Finished work.")
	}
	return wrote
}

// ------------------------------------------------------------------- costs
//
// Azure bills Claude per Foundry resource, so it cannot say what one issue
// cost. Claude Code can: it reports an estimated price for every request with
// its session id. A Claude Code hook tells Link which session started which
// issue, and the two are joined here.

func (a *App) attach(session, issue string) error {
	return a.act(issue, func(t *Tx, i *Issue) error {
		t.exec(`INSERT INTO sessions (session, issue, at) VALUES (?,?,?)`, session, i.ID, t.at)
		t.exec(`UPDATE costs SET issue = ? WHERE session = ? AND issue IS NULL`, i.ID, session)
		t.exec(`INSERT OR REPLACE INTO meta VALUES ('hook', ?)`, t.at)
		return nil
	})
}

type Request struct {
	ID, Session, Model string
	At, Tokens         int64
	Usd                float64
}

func (a *App) addCosts(rs []Request) error {
	if len(rs) == 0 {
		return nil
	}
	return a.write(func(t *Tx) error {
		for _, r := range rs {
			// The issue this session was on at that moment, or else its first one.
			t.exec(`INSERT OR IGNORE INTO costs (request, session, issue, at, model, usd, tokens) VALUES (?1, ?2,
				(SELECT issue FROM sessions WHERE session = ?2
				 ORDER BY at <= ?3 DESC, CASE WHEN at <= ?3 THEN -at ELSE at END, rowid DESC LIMIT 1), ?3, ?4, ?5, ?6)`,
				r.ID, r.Session, r.At, r.Model, r.Usd, r.Tokens)
		}
		t.exec(`INSERT OR REPLACE INTO meta VALUES ('cost', ?)`, t.at)
		return nil
	})
}

// otlpValue is one OpenTelemetry attribute value. Numbers may arrive as strings.
type otlpValue struct {
	String *string         `json:"stringValue"`
	Int    json.RawMessage `json:"intValue"`
	Double json.RawMessage `json:"doubleValue"`
}

func (v otlpValue) text() string {
	if v.String != nil {
		return *v.String
	}
	return strings.Trim(cmp.Or(string(v.Int), string(v.Double)), `"`)
}

func otlpLogs(body io.Reader) ([]Request, error) {
	var in struct {
		ResourceLogs []struct {
			ScopeLogs []struct {
				LogRecords []struct {
					Time       json.RawMessage `json:"timeUnixNano"`
					Attributes []struct {
						Key   string    `json:"key"`
						Value otlpValue `json:"value"`
					} `json:"attributes"`
				} `json:"logRecords"`
			} `json:"scopeLogs"`
		} `json:"resourceLogs"`
	}
	if err := json.NewDecoder(body).Decode(&in); err != nil {
		return nil, bad("This is not OpenTelemetry JSON: %v", err)
	}
	var out []Request
	for _, rl := range in.ResourceLogs {
		for _, sl := range rl.ScopeLogs {
			for _, rec := range sl.LogRecords {
				at := map[string]string{}
				for _, kv := range rec.Attributes {
					at[kv.Key] = kv.Value.text()
				}
				if strings.TrimPrefix(at["event.name"], "claude_code.") != "api_request" || at["session.id"] == "" {
					continue
				}
				num := func(k string) int64 { n, _ := strconv.ParseInt(at[k], 10, 64); return n }
				r := Request{Session: at["session.id"], Model: at["model"], At: now(),
					Tokens: num("input_tokens") + num("output_tokens") + num("cache_read_tokens") + num("cache_creation_tokens")}
				r.Usd, _ = strconv.ParseFloat(at["cost_usd"], 64)
				if ns, err := strconv.ParseInt(strings.Trim(string(rec.Time), `"`), 10, 64); err == nil && ns > 0 {
					r.At = ns / 1e6
				}
				r.ID = cmp.Or(at["request_id"], at["client_request_id"], r.Session+"/"+at["event.sequence"]+"/"+strconv.FormatInt(r.At, 10))
				out = append(out, r)
			}
		}
	}
	return out, nil
}

// --------------------------------------------------------------------- MCP

const instructions = `Link holds the person's issues. Work like this:
1. Call next_issue to see what is ready, best first, with the reasons. Pass after=<the issue you just finished> to continue related work, or max_checks for a quick task. When the person names a milestone, by name or by code such as PAN-M1, pass it as milestone (list_milestones shows them). Or use the issue the person named. Then call start_issue before you change anything.
2. Work until every "done when" check passes. Tick checks with set_checks as they pass, only after you verified them. If the description or a check is wrong or thin, fix it with update_issue or edit_check.
3. When a choice is the person's to make, call ask_user, then wait_for_answer. If no answer has come after a few waits, stop. The issue comes back through next_issue once they answered.
4. When you find other work, do not start it. Call propose_issue. It waits in the person's Inbox.
5. As you verify things, call record_test for each suite or check you ran: its name, the command and a one-line result. Keep it an overview, never paste logs.
6. When all checks pass, call submit_for_review. Put what only the person can do into review_steps, such as trying the feature in the app. Only the person can mark an issue as done.
Do not edit tasks.md to track work. Link writes that file.`

type agentArg struct {
	Agent string `json:"agent,omitempty" jsonschema:"your name, such as Claude. Defaults to Claude"`
}

func (a agentArg) name() string {
	if n := clean(a.Agent, 40); n != "" && !strings.EqualFold(n, you) {
		return n
	}
	return "Claude"
}

type issueArg struct {
	Issue string `json:"issue" jsonschema:"issue id, such as PAN-14"`
}

func (a *App) mcpServer() *mcp.Server {
	s := mcp.NewServer(&mcp.Implementation{Name: "link", Title: "Link", Version: version}, &mcp.ServerOptions{Instructions: instructions})

	type nextIn struct {
		Project     string   `json:"project,omitempty" jsonschema:"project key or name. Leave out for all projects"`
		Milestone   string   `json:"milestone,omitempty" jsonschema:"only issues of the milestone with this name or code, such as PAN-M1"`
		Week        bool     `json:"week,omitempty" jsonschema:"true to only list issues the person planned for this week"`
		Refined     *bool    `json:"refined,omitempty" jsonschema:"false to only list issues that are not refined yet (no description or no done-when checks), true for only refined ones. Leave out for both"`
		MinPriority string   `json:"min_priority,omitempty" jsonschema:"High, Medium or Low. Nothing below this priority is listed"`
		MaxChecks   int      `json:"max_checks,omitempty" jsonschema:"only issues with at most this many open checks, for a quick task"`
		After       string   `json:"after,omitempty" jsonschema:"id of the issue you just finished. Issues that followed from it rank higher"`
		Exclude     []string `json:"exclude,omitempty" jsonschema:"issue ids to leave out, such as ones you already passed on"`
		Limit       int      `json:"limit,omitempty" jsonschema:"how many to list. Defaults to 5, at most 50"`
	}
	tool(a, s, "next_issue", "List the issues that are ready to start, best first, each with a score and the reasons it ranks there (a decision was answered, planned this week, priority, what it unblocks, milestone due date, closeness to the issue you finished, age), and what is missing on issues that are not refined yet. Blocked issues are left out and counted in skipped. All parameters are optional.", true, func(_ context.Context, in nextIn) (any, error) {
		return a.nextIssues(NextQuery{Project: in.Project, Milestone: in.Milestone, Week: in.Week, MinPriority: in.MinPriority,
			MaxChecks: in.MaxChecks, Refined: in.Refined, After: in.After, Exclude: in.Exclude, Limit: in.Limit})
	})

	type milestoneOut struct {
		Code    string `json:"code"`
		Project string `json:"project"`
		Name    string `json:"name"`
		Due     string `json:"due,omitempty"`
		Goal    string `json:"goal,omitempty"`
		Ready   int    `json:"ready"`
		Running int    `json:"running"`
		Needs   int    `json:"needs"`
		Done    int    `json:"done"`
	}
	type milestonesIn struct {
		Project string `json:"project,omitempty" jsonschema:"project key or name. Leave out for all projects"`
	}
	tool(a, s, "list_milestones", "List milestones with their code (such as PAN-M1), name, due date, goal and how many of their issues are ready, running, waiting for the person, or done. Pass the code or the name as milestone to next_issue to work through one.", true, func(_ context.Context, in milestonesIn) (any, error) {
		st, err := a.state()
		if err != nil {
			return nil, err
		}
		key := ""
		if in.Project != "" {
			p, err := st.project(in.Project)
			if err != nil {
				return nil, err
			}
			key = p.Key
		}
		out := []milestoneOut{}
		for _, m := range st.Milestones {
			if key != "" && m.Project != key {
				continue
			}
			o := milestoneOut{Code: m.Code, Project: m.Project, Name: m.Name, Due: m.Due, Goal: m.Goal}
			for _, i := range st.Issues {
				if i.Milestone != m.ID {
					continue
				}
				switch i.Status {
				case "ready":
					o.Ready++
				case "running":
					o.Running++
				case "needs":
					o.Needs++
				case "done":
					o.Done++
				}
			}
			out = append(out, o)
		}
		return map[string]any{"milestones": out}, nil
	})

	tool(a, s, "get_issue", "Read one issue with its checks, links and history, including the person's answers.", true, func(_ context.Context, in issueArg) (any, error) {
		return a.withLog(in.Issue)
	})

	type startIn struct {
		issueArg
		agentArg
		Takeover bool `json:"takeover,omitempty" jsonschema:"set to true only when the session that had this issue has ended"`
	}
	tool(a, s, "start_issue", "Claim an issue before working on it.", false, func(_ context.Context, in startIn) (any, error) {
		if err := a.start(in.Issue, in.name(), in.Takeover); err != nil {
			return nil, err
		}
		return a.withLog(in.Issue)
	})

	type checksIn struct {
		issueArg
		agentArg
		Done []int64  `json:"done,omitempty" jsonschema:"ids of checks that pass now"`
		Open []int64  `json:"open,omitempty" jsonschema:"ids of checks that no longer pass"`
		Add  []string `json:"add,omitempty" jsonschema:"new checks to add, each a short testable sentence"`
	}
	tool(a, s, "set_checks", "Tick, untick or add the checks that say when an issue is finished.", false, func(_ context.Context, in checksIn) (any, error) {
		if err := a.setChecks(in.Issue, in.name(), in.Done, in.Open, in.Add); err != nil {
			return nil, err
		}
		return a.withLog(in.Issue)
	})

	type updateIn struct {
		issueArg
		agentArg
		Title       *string `json:"title,omitempty" jsonschema:"new title"`
		Why         *string `json:"why,omitempty" jsonschema:"new short summary, one or two sentences"`
		Description *string `json:"description,omitempty" jsonschema:"new full body in markdown (goal, read first, out of scope). Replaces the old one"`
		Topic       *string `json:"topic,omitempty" jsonschema:"new topic label, such as guards"`
	}
	tool(a, s, "update_issue", "Fix the words of an open issue: title, why, description or topic. Only fields you pass change. Status, priority and milestone are the person's.", false, func(_ context.Context, in updateIn) (any, error) {
		if err := a.updateIssue(in.Issue, in.name(), IssueText{in.Title, in.Why, in.Description, in.Topic}); err != nil {
			return nil, err
		}
		return a.withLog(in.Issue)
	})

	type editCheckIn struct {
		issueArg
		agentArg
		Check  int64  `json:"check" jsonschema:"id of the check"`
		Text   string `json:"text,omitempty" jsonschema:"the new wording"`
		Remove bool   `json:"remove,omitempty" jsonschema:"true to delete the check. Only a check that does not pass yet"`
	}
	tool(a, s, "edit_check", "Reword or remove one check of an open issue.", false, func(_ context.Context, in editCheckIn) (any, error) {
		if err := a.editCheck(in.Issue, in.name(), in.Check, in.Text, in.Remove); err != nil {
			return nil, err
		}
		return a.withLog(in.Issue)
	})

	type noteIn struct {
		issueArg
		agentArg
		Text string `json:"text" jsonschema:"one or two sentences"`
	}
	tool(a, s, "add_note", "Write a short progress note on an issue. Use it for real progress, not for every step.", false, func(_ context.Context, in noteIn) (any, error) {
		return ok(a.note(in.Issue, in.name(), in.Text))
	})

	type askIn struct {
		issueArg
		agentArg
		Question string   `json:"question" jsonschema:"one plain question"`
		Context  string   `json:"context,omitempty" jsonschema:"what you recommend and why, in one to three sentences"`
		Options  []string `json:"options,omitempty" jsonschema:"two to four short answers, the recommended one first"`
	}
	tool(a, s, "ask_user", "Ask the person to decide something. The issue pauses until they answer.", false, func(_ context.Context, in askIn) (any, error) {
		return ok(a.ask(in.Issue, in.name(), in.Question, in.Context, in.Options))
	})

	tool(a, s, "wait_for_answer", "Wait up to 45 seconds for the person's answer. After an answer, call start_issue to go on.", true, func(ctx context.Context, in issueArg) (any, error) {
		ch, cancel := a.subscribe()
		defer cancel()
		end := time.After(45 * time.Second)
		for {
			i, err := a.withLog(in.Issue)
			if err != nil {
				return nil, err
			}
			if i.Status != "needs" {
				for _, l := range i.Log {
					if l.Who == you {
						return map[string]any{"answered": true, "status": i.Status, "answer": l.Text}, nil
					}
				}
				return map[string]any{"answered": false, "status": i.Status}, nil
			}
			select {
			case <-ch:
			case <-end:
				return map[string]any{"answered": false, "status": i.Status}, nil
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}
	})

	type reviewIn struct {
		issueArg
		agentArg
		Summary string   `json:"summary" jsonschema:"what changed and what to look at, in one to four sentences"`
		Steps   []string `json:"review_steps,omitempty" jsonschema:"things only the person can do before approving, such as opening the app and trying the feature. Short, in order. Not for tests you ran"`
	}
	tool(a, s, "submit_for_review", "Hand finished work to the person. Every check has to pass first.", false, func(_ context.Context, in reviewIn) (any, error) {
		return ok(a.review(in.Issue, in.name(), in.Summary, in.Steps))
	})

	type testIn struct {
		issueArg
		agentArg
		Name    string `json:"name" jsonschema:"what the test covers, such as Unit tests or Offline save in the browser"`
		Command string `json:"command,omitempty" jsonschema:"the command you ran, such as go test ./..."`
		Result  string `json:"result,omitempty" jsonschema:"one short line, such as 42 passed, 0 failed"`
		Passed  bool   `json:"passed" jsonschema:"true if it succeeded"`
	}
	tool(a, s, "record_test", "Note a test you ran and how it went, one entry per suite or check, not per test case. Running it again replaces the earlier result. The person sees the list at review.", false, func(_ context.Context, in testIn) (any, error) {
		return ok(a.recordTest(in.Issue, in.name(), TestRun{Name: in.Name, Command: in.Command, Result: in.Result, Passed: in.Passed}))
	})

	type proposeIn struct {
		agentArg
		Project   string   `json:"project" jsonschema:"project key or name"`
		Title     string   `json:"title" jsonschema:"short, starts with a verb"`
		Why       string   `json:"why" jsonschema:"why it matters, in one or two sentences"`
		Desc      string   `json:"description,omitempty" jsonschema:"the full task body in markdown: goal, files to read first, what is out of scope"`
		Milestone string   `json:"milestone,omitempty" jsonschema:"name or code (such as PAN-M1) of an existing milestone, if one fits"`
		Priority  string   `json:"priority,omitempty" jsonschema:"High, Medium or Low"`
		Checks    []string `json:"checks,omitempty" jsonschema:"how to tell that it is finished"`
		FoundIn   string   `json:"found_in,omitempty" jsonschema:"id of the issue you were working on"`
	}
	tool(a, s, "propose_issue", "Suggest new work that you came across. It waits in the person's Inbox until they accept it.", false, func(_ context.Context, in proposeIn) (any, error) {
		src := "Found by " + in.name()
		if in.FoundIn != "" {
			src += " while working on " + clean(in.FoundIn, 20)
		}
		id, err := a.addIssue(NewIssue{Project: in.Project, Title: in.Title, Why: in.Why, Desc: in.Desc, Milestone: in.Milestone,
			Priority: in.Priority, Checks: in.Checks, Inbox: true, Source: src}, in.name())
		return map[string]any{"id": id, "status": "inbox"}, err
	})

	type linkIn struct {
		Kind string `json:"kind" jsonschema:"blocks or related"`
		From string `json:"from" jsonschema:"issue id. With blocks, the one that has to be done first"`
		To   string `json:"to" jsonschema:"issue id. With blocks, the one that has to wait"`
	}
	tool(a, s, "link_issues", "Link two issues as blocks or related.", false, func(_ context.Context, in linkIn) (any, error) {
		return ok(a.link(in.Kind, in.From, in.To, true))
	})
	return s
}

func ok(err error) (any, error) { return map[string]bool{"ok": err == nil}, err }

func tool[In any](a *App, s *mcp.Server, name, desc string, readOnly bool, fn func(context.Context, In) (any, error)) {
	no := false
	mcp.AddTool(s, &mcp.Tool{Name: name, Description: desc, Annotations: &mcp.ToolAnnotations{ReadOnlyHint: readOnly, DestructiveHint: &no, OpenWorldHint: &no}},
		func(ctx context.Context, _ *mcp.CallToolRequest, in In) (*mcp.CallToolResult, any, error) {
			_, _ = a.db.Exec(`INSERT OR REPLACE INTO meta VALUES ('mcp', ?)`, now())
			out, err := fn(ctx, in)
			if err != nil {
				return nil, nil, err // the SDK turns this into a tool error that the agent can read
			}
			js, err := json.Marshal(out)
			if err != nil {
				return nil, nil, err
			}
			return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: string(js)}}}, nil, nil
		})
}

// ---------------------------------------------------------------- HTTP API

func (a *App) handler() http.Handler {
	m := http.NewServeMux()

	m.HandleFunc("GET /{$}", serveWeb)
	m.HandleFunc("GET /css/{name}", serveWeb)
	m.HandleFunc("GET /js/{name...}", serveWeb)
	m.HandleFunc("GET /fonts/{name}", serveWeb)
	m.HandleFunc("GET /favicon.svg", serveWeb)
	srv := a.mcpServer()
	m.Handle("/mcp", mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return srv }, &mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true}))

	m.HandleFunc("GET /api/state", func(w http.ResponseWriter, r *http.Request) {
		st, err := a.state()
		reply(w, st, err)
	})
	m.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
		defer cancel()
		if err := a.db.PingContext(ctx); err != nil {
			reply(w, nil, Problem{http.StatusServiceUnavailable, "Database does not answer."})
			return
		}
		reply(w, map[string]any{"ok": true, "version": version}, nil)
	})
	m.HandleFunc("GET /api/events", a.events)
	m.HandleFunc("GET /api/next", nextHandler(a))
	m.HandleFunc("GET /api/issues/{id}", func(w http.ResponseWriter, r *http.Request) {
		i, err := a.withLog(r.PathValue("id"))
		reply(w, i, err)
	})
	m.HandleFunc("GET /api/projects/{key}/tasks.md", func(w http.ResponseWriter, r *http.Request) {
		st, err := a.state()
		if err == nil {
			_, err = st.project(r.PathValue("key"))
		}
		if err != nil {
			reply(w, nil, err)
			return
		}
		w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
		_, _ = io.WriteString(w, st.tasksMD(r.PathValue("key")))
	})

	post(m, "POST /api/seen", func(_ *http.Request, _ struct{}) (any, error) {
		return ok(a.write(func(t *Tx) error { t.exec(`INSERT OR REPLACE INTO meta VALUES ('seen', ?)`, t.at); return nil }))
	})
	post(m, "POST /api/projects", func(_ *http.Request, in Project) (any, error) { return ok(a.addProject(in)) })
	post(m, "POST /api/import", func(_ *http.Request, in struct {
		Project
		Text   string `json:"text"`
		Source string `json:"source"` // path of a task file, kept as a back-reference
	}) (any, error) {
		if isTaskFile(in.Text) {
			return a.importTask(in.Project, in.Text, clean(in.Source, 150))
		}
		return a.importMD(in.Project, in.Text)
	})
	post(m, "PATCH /api/projects/{key}", func(r *http.Request, in map[string]string) (any, error) {
		return ok(a.write(func(t *Tx) error {
			p, err := t.st.project(r.PathValue("key"))
			if err != nil {
				return err
			}
			return t.patch("projects", "key", p.Key, in, map[string]string{"name": "name", "desc": "descr", "repo": "repo", "version": "version", "goal": "goal"})
		}))
	})
	post(m, "POST /api/projects/{key}/milestones", func(r *http.Request, in Milestone) (any, error) {
		return ok(a.write(func(t *Tx) error {
			p, err := t.st.project(r.PathValue("key"))
			if err != nil {
				return err
			}
			if in.Name = clean(in.Name, 80); in.Name == "" {
				return bad("Give the milestone a name.")
			}
			if _, err := t.st.milestone(p.Key, in.Name); err == nil {
				return conflict("%s already has a milestone called %s.", p.Name, in.Name)
			}
			t.addMilestone(p.Key, in.Name, clean(in.Due, 40), clean(in.Goal, 300))
			return nil
		}))
	})
	post(m, "PATCH /api/milestones/{id}", func(r *http.Request, in map[string]string) (any, error) {
		return ok(a.write(func(t *Tx) error {
			id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
			k := slices.IndexFunc(t.st.Milestones, func(x Milestone) bool { return x.ID == id })
			if k < 0 {
				return Problem{http.StatusNotFound, "That milestone is gone."}
			}
			if n, had := in["name"]; had {
				if other, err := t.st.milestone(t.st.Milestones[k].Project, clean(n, 80)); err == nil && other != 0 && other != id {
					return conflict("There is already a milestone called %s.", n)
				}
			}
			return t.patch("milestones", "id", id, in, map[string]string{"name": "name", "due": "due", "goal": "goal"})
		}))
	})
	post(m, "DELETE /api/milestones/{id}", func(r *http.Request, _ struct{}) (any, error) {
		return ok(a.write(func(t *Tx) error { t.exec(`DELETE FROM milestones WHERE id = ?`, r.PathValue("id")); return nil }))
	})
	post(m, "POST /api/issues", func(_ *http.Request, in NewIssue) (any, error) {
		id, err := a.addIssue(in, you)
		return map[string]string{"id": id}, err
	})
	post(m, "PATCH /api/issues/{id}", func(r *http.Request, in map[string]string) (any, error) {
		return ok(a.act(r.PathValue("id"), func(t *Tx, i *Issue) error {
			if name, had := in["milestone"]; had {
				ms, err := t.st.milestone(i.Project, name)
				if err != nil {
					return err
				}
				t.exec(`UPDATE issues SET milestone = ? WHERE id = ?`, null(ms), i.ID)
				delete(in, "milestone")
			}
			if w, had := in["week"]; had {
				t.exec(`UPDATE issues SET week = ? WHERE id = ?`, w == "true", i.ID)
				delete(in, "week")
			}
			if s, had := in["status"]; had {
				if s != "ready" || i.Status == "inbox" || i.Status == "ready" {
					return bad("You can move an issue back to ready. Use the buttons for the other steps.")
				}
				t.status(i, "ready", "Reopened")
				t.log(i.ID, you, "Moved this back to ready.")
				delete(in, "status")
			}
			if p, had := in["priority"]; had && !slices.Contains([]string{"High", "Medium", "Low"}, p) {
				return bad("Priority is High, Medium or Low.")
			}
			if len(in) == 0 {
				return nil
			}
			return t.patch("issues", "id", i.ID, in, map[string]string{"title": "title", "why": "why", "description": "description", "topic": "topic", "priority": "priority"})
		}))
	})
	type textIn struct {
		Text string `json:"text"`
	}
	post(m, "POST /api/issues/{id}/answer", func(r *http.Request, in textIn) (any, error) {
		return ok(a.answer(r.PathValue("id"), in.Text))
	})
	post(m, "POST /api/issues/{id}/note", func(r *http.Request, in textIn) (any, error) {
		return ok(a.note(r.PathValue("id"), you, in.Text))
	})
	post(m, "POST /api/issues/{id}/done", func(r *http.Request, _ struct{}) (any, error) {
		freed, err := a.finish(r.PathValue("id"))
		return map[string]any{"freed": freed}, err
	})
	post(m, "POST /api/issues/{id}/accept", func(r *http.Request, _ struct{}) (any, error) {
		return ok(a.sort(r.PathValue("id"), true))
	})
	post(m, "POST /api/issues/{id}/drop", func(r *http.Request, _ struct{}) (any, error) {
		return ok(a.sort(r.PathValue("id"), false))
	})
	post(m, "DELETE /api/issues/{id}", func(r *http.Request, _ struct{}) (any, error) {
		return ok(a.remove(r.PathValue("id")))
	})
	post(m, "POST /api/issues/{id}/checks", func(r *http.Request, in struct {
		Done, Open []int64
		Add        []string
	}) (any, error) {
		return ok(a.setChecks(r.PathValue("id"), you, in.Done, in.Open, in.Add))
	})
	post(m, "PATCH /api/issues/{id}/checks/{check}", func(r *http.Request, in struct {
		Text   string `json:"text"`
		Remove bool   `json:"remove"`
	}) (any, error) {
		c, _ := strconv.ParseInt(r.PathValue("check"), 10, 64)
		return ok(a.editCheck(r.PathValue("id"), you, c, in.Text, in.Remove))
	})
	post(m, "POST /api/issues/{id}/steps", func(r *http.Request, in struct {
		Done, Open []int64
		Add        []string
	}) (any, error) {
		return ok(a.setSteps(r.PathValue("id"), in.Done, in.Open, in.Add))
	})
	type linkIn struct{ Kind, From, To string }
	post(m, "POST /api/links", func(_ *http.Request, in linkIn) (any, error) { return ok(a.link(in.Kind, in.From, in.To, true)) })
	post(m, "DELETE /api/links", func(_ *http.Request, in linkIn) (any, error) { return ok(a.link(in.Kind, in.From, in.To, false)) })

	// Claude Code reports here: a hook after start_issue, and usage events.
	m.HandleFunc("POST /hook", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Session string `json:"session_id"`
			Tool    string `json:"tool_name"`
			Input   struct {
				Issue string `json:"issue"`
			} `json:"tool_input"`
		}
		err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<20)).Decode(&in)
		if err == nil && in.Session != "" && strings.HasSuffix(in.Tool, "start_issue") {
			// PostToolUse only fires after the call went through, so this session has the issue.
			if err := a.attach(in.Session, in.Input.Issue); err != nil {
				log.Printf("hook: %v", err)
			}
		}
		w.WriteHeader(http.StatusOK) // an empty answer lets Claude Code carry on
	})
	m.HandleFunc("POST /v1/logs", func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
			reply(w, nil, Problem{http.StatusUnsupportedMediaType, "Set OTEL_EXPORTER_OTLP_PROTOCOL to http/json."})
			return
		}
		rs, err := otlpLogs(http.MaxBytesReader(w, r.Body, 16<<20))
		if err == nil {
			err = a.addCosts(rs)
		}
		reply(w, struct{}{}, err)
	})

	return local(m, a.allowed)
}

// patch updates the listed text columns and refuses anything else.
func (t *Tx) patch(table, key string, id any, in, cols map[string]string) error {
	for k, v := range in {
		col, known := cols[k]
		if !known {
			return bad("%q cannot be changed.", k)
		}
		limit := 4000
		if k == "description" {
			limit = descMax
		} else if k == "topic" {
			limit = 60
		}
		if v = clean(v, limit); v == "" && (k == "name" || k == "title") {
			return bad("The %s cannot be empty.", k)
		}
		t.exec(`UPDATE `+table+` SET `+col+` = ? WHERE `+key+` = ?`, v, id)
	}
	return nil
}

// local keeps other websites out. The port is only open on this computer, but a
// page in your browser could still try to reach it.
func local(next http.Handler, allowed []string) http.Handler {
	good := func(host string) bool {
		if h, _, err := net.SplitHostPort(host); err == nil {
			host = h
		}
		host = normHost(host)
		return host == "localhost" || host == "127.0.0.1" || host == "::1" || slices.Contains(allowed, host)
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		o := r.Header.Get("Origin")
		if !good(r.Host) || (o != "" && o != "http://"+r.Host) || r.Header.Get("Sec-Fetch-Site") == "cross-site" {
			http.Error(w, "Link only answers to this computer.", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func post[In any](m *http.ServeMux, pattern string, fn func(*http.Request, In) (any, error)) {
	m.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
		var in In
		if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
			reply(w, nil, Problem{http.StatusUnsupportedMediaType, "Send JSON."})
			return
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<20)).Decode(&in); err != nil && err != io.EOF {
			reply(w, nil, bad("This request is not valid JSON: %v", err))
			return
		}
		out, err := fn(r, in)
		reply(w, out, err)
	})
}

func reply(w http.ResponseWriter, v any, err error) {
	code := http.StatusOK
	if err != nil {
		var p Problem
		if errors.As(err, &p) {
			code = p.Code
		} else {
			code = http.StatusInternalServerError
			log.Print(err)
		}
		v = map[string]string{"error": err.Error()}
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func (a *App) events(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	ch, cancel := a.subscribe()
	defer cancel()
	tick := time.NewTicker(25 * time.Second)
	defer tick.Stop()
	rc := http.NewResponseController(w)
	msg := "event: hello\ndata: 1\n\n"
	for {
		if _, err := io.WriteString(w, msg); err != nil || rc.Flush() != nil {
			return
		}
		select {
		case <-ch:
			msg = "data: 1\n\n"
		case <-tick.C:
			msg = ": still here\n\n"
		case <-r.Context().Done():
			return
		}
	}
}

// ------------------------------------------------------------------ web UI

// The UI is plain files in web/: no build step, no framework. They are embedded,
// so Link stays one binary. Run with -web web to serve them from disk instead and
// see edits on reload.
//
//go:embed web
var webFiles embed.FS

var webDir string // set by -web

func assets() fs.FS {
	if webDir != "" {
		return os.DirFS(webDir)
	}
	sub, err := fs.Sub(webFiles, "web")
	if err != nil {
		panic(err)
	}
	return sub
}

// The page and everything it loads come from this server. No inline script or style.
const csp = "default-src 'none'; connect-src 'self'; style-src 'self'; script-src 'self'; font-src 'self'; img-src 'self' data:; base-uri 'none'; form-action 'none'; frame-ancestors 'none'"

var types = map[string]string{
	".html":  "text/html; charset=utf-8",
	".css":   "text/css; charset=utf-8",
	".js":    "text/javascript; charset=utf-8",
	".woff2": "font/woff2",
	".svg":   "image/svg+xml",
	".txt":   "text/plain; charset=utf-8",
}

// serveWeb answers GET / and the files under /css, /js and /fonts.
func serveWeb(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimPrefix(r.URL.Path, "/")
	if name == "" {
		name = "index.html"
	}
	ext := filepath.Ext(name)
	top, _, _ := strings.Cut(name, "/")
	if types[ext] == "" || (top != "index.html" && top != "favicon.svg" && top != "css" && top != "js" && top != "fonts") || strings.Contains(name, "..") {
		http.NotFound(w, r)
		return
	}
	b, err := fs.ReadFile(assets(), name)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	h := w.Header()
	h.Set("Content-Type", types[ext])
	h.Set("X-Content-Type-Options", "nosniff")
	if ext == ".woff2" {
		h.Set("Cache-Control", "public, max-age=31536000, immutable")
	} else {
		h.Set("Cache-Control", "no-cache")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Content-Security-Policy", csp)
	}
	_, _ = w.Write(b)
}
