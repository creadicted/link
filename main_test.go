package main

import (
	"reflect"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	pathpkg "path"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const sample = `# Pantry

## Offline sync

- [ ] Queue changes while offline
  - [ ] Saving works in airplane mode
  - note about the queue
- [x] Store recipes on the device

## Public beta

- [ ] Build the invite screen
`

type env struct {
	*testing.T
	app *App
	srv *httptest.Server
	mcp *mcp.ClientSession
}

func setup(t *testing.T) *env {
	app, err := open(filepath.Join(t.TempDir(), "my link #1.db"))
	if err != nil {
		t.Fatal(err)
	}
	e := newEnv(t, app)
	e.api("POST", "/api/import", map[string]any{"key": "pan", "name": "Pantry", "text": sample}, 200)
	return e
}

// newEnv serves app over HTTP and MCP for the test.
func newEnv(t *testing.T, app *App) *env {
	srv := httptest.NewServer(app.handler())
	c := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil)
	cs, err := c.Connect(context.Background(), &mcp.StreamableClientTransport{Endpoint: srv.URL + "/mcp"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cs.Close(); srv.Close(); app.db.Close() })
	e := &env{t, app, srv, cs}
	return e
}

func (e *env) api(method, path string, body any, want int) map[string]any {
	e.Helper()
	js, _ := json.Marshal(body)
	r, _ := http.NewRequest(method, e.srv.URL+path, strings.NewReader(string(js)))
	r.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(r)
	if err != nil {
		e.Fatal(err)
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	if res.StatusCode != want {
		e.Fatalf("%s %s: got %d, want %d: %s", method, path, res.StatusCode, want, raw)
	}
	out := map[string]any{}
	_ = json.Unmarshal(raw, &out)
	return out
}

// tool calls an MCP tool and checks whether it works or fails.
func (e *env) tool(name string, args map[string]any, fails bool) string {
	e.Helper()
	r, err := e.mcp.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		e.Fatal(err)
	}
	text := r.Content[0].(*mcp.TextContent).Text
	if r.IsError != fails {
		e.Fatalf("%s: error is %v, want %v: %s", name, r.IsError, fails, text)
	}
	return text
}

func (e *env) issue(id string) *Issue {
	e.Helper()
	i, err := e.app.withLog(id)
	if err != nil {
		e.Fatal(err)
	}
	return i
}

func TestImport(t *testing.T) {
	e := setup(t)
	i := e.issue("PAN-1")
	if i.MilestoneStr != "Offline sync" || len(i.Checks) != 1 || i.Why != "note about the queue" || e.issue("PAN-2").Status != "done" || e.issue("PAN-3").MilestoneStr != "Public beta" {
		t.Fatalf("%+v", i)
	}
	st, _ := e.app.state()
	md := st.tasksMD("PAN")
	res, err := e.app.importMD(Project{Key: "PAN"}, md) // reading our own file back adds nothing
	if err != nil || res.Issues != 0 || res.Skipped != 3 || res.Milestones != 0 {
		t.Fatalf("%+v %v\n%s", res, err, md)
	}
}

func TestAgentLoop(t *testing.T) {
	e := setup(t)
	issue := map[string]any{"issue": "pan-1"}
	e.tool("submit_for_review", map[string]any{"issue": "PAN-1", "summary": "x"}, true)
	e.tool("start_issue", issue, false)
	e.tool("start_issue", issue, true)
	e.tool("submit_for_review", map[string]any{"issue": "PAN-1", "summary": "x"}, true) // a check is open

	e.tool("ask_user", map[string]any{"issue": "PAN-1", "question": "Which edit wins?", "options": []string{"Both", "Newest"}}, false)
	e.tool("start_issue", issue, true)
	got := make(chan string)
	go func() { got <- e.tool("wait_for_answer", issue, false) }()
	e.api("POST", "/api/issues/PAN-1/answer", map[string]string{"text": "Both"}, 200)
	if a := <-got; !strings.Contains(a, "Answered: Both") {
		t.Fatal(a)
	}
	e.api("POST", "/api/issues/PAN-1/answer", map[string]string{"text": "Both"}, 409)
	if n := e.tool("next_issue", nil, false); !strings.Contains(n, `{"ready":[{"id":"PAN-1"`) {
		t.Fatal(n)
	}

	e.tool("start_issue", issue, false)
	e.tool("set_checks", map[string]any{"issue": "PAN-1", "done": []int64{999}}, true)
	e.tool("set_checks", map[string]any{"issue": "PAN-1", "done": []int64{e.issue("PAN-1").Checks[0].ID}}, false)
	e.tool("submit_for_review", map[string]any{"issue": "PAN-1", "summary": "Works offline."}, false)
	if i := e.issue("PAN-1"); i.Status != "needs" || i.AskKind != "review" {
		t.Fatalf("%+v", i)
	}
	e.api("POST", "/api/issues/PAN-1/done", nil, 200)
	if i := e.issue("PAN-1"); i.Status != "done" || i.Ask != "" {
		t.Fatalf("%+v", i)
	}
}

func TestBlocked(t *testing.T) {
	e := setup(t)
	e.tool("link_issues", map[string]any{"kind": "blocks", "from": "PAN-1", "to": "PAN-3"}, false)
	e.api("POST", "/api/issues", map[string]any{"project": "PAN", "title": "Third"}, 200)
	e.api("POST", "/api/links", map[string]string{"kind": "blocks", "from": "PAN-3", "to": "PAN-4"}, 200)
	e.api("POST", "/api/links", map[string]string{"kind": "blocks", "from": "PAN-4", "to": "PAN-1"}, 409) // a circle of three
	e.tool("start_issue", map[string]any{"issue": "PAN-3"}, true)
	if r := e.api("POST", "/api/issues/PAN-1/done", nil, 200); len(r["freed"].([]any)) != 1 {
		t.Fatal(r)
	}
	e.tool("start_issue", map[string]any{"issue": "PAN-3"}, false)
}

func TestInbox(t *testing.T) {
	e := setup(t)
	p := map[string]any{"project": "Pantry", "title": "Stop endless retries", "why": "Drains the battery.", "found_in": "PAN-1"}
	e.tool("propose_issue", p, false)
	e.tool("propose_issue", p, true)
	e.tool("start_issue", map[string]any{"issue": "PAN-4"}, true)
	e.api("POST", "/api/issues/PAN-4/drop", nil, 200)
	if s := e.tool("propose_issue", p, true); !strings.Contains(s, "dropped") {
		t.Fatal(s)
	}
	p["title"], p["project"] = "Other", "nope"
	if s := e.tool("propose_issue", p, true); !strings.Contains(s, "PAN (Pantry)") {
		t.Fatal(s)
	}
}

func TestCost(t *testing.T) {
	e := setup(t)
	usage := func(req, session, at string, usd string) map[string]any {
		kv := func(k string, v map[string]any) map[string]any { return map[string]any{"key": k, "value": v} }
		str := func(s string) map[string]any { return map[string]any{"stringValue": s} }
		return map[string]any{"resourceLogs": []any{map[string]any{"scopeLogs": []any{map[string]any{"logRecords": []any{map[string]any{"timeUnixNano": at,
			"attributes": []any{kv("event.name", str("api_request")), kv("session.id", str(session)), kv("request_id", str(req)), kv("model", str("claude")),
				kv("cost_usd", str(usd)), kv("input_tokens", map[string]any{"intValue": "10"}), kv("output_tokens", map[string]any{"intValue": 5})}}}}}}}}
	}
	hook := func(session, issue string) {
		e.api("POST", "/hook", map[string]any{"session_id": session, "tool_name": "mcp__link__start_issue", "tool_input": map[string]any{"issue": issue}}, 200)
	}
	e.api("POST", "/v1/logs", usage("r1", "s1", "1000000000", "0.25"), 200) // before the session has an issue
	hook("s1", "PAN-1")
	e.api("POST", "/v1/logs", usage("r1", "s1", "1000000000", "0.25"), 200) // sent twice, counted once
	e.api("POST", "/v1/logs", usage("r2", "s1", "9000000000000000000", "0.5"), 200)
	hook("s1", "PAN-3")
	e.api("POST", "/v1/logs", usage("r3", "s1", "9000000000000000000", "1"), 200)
	e.api("POST", "/v1/logs", usage("r4", "s2", "9000000000000000000", "2"), 200)
	st, _ := e.app.state()
	if a, b := st.byID["PAN-1"].Cost, st.byID["PAN-3"].Cost; a != 0.75 || b != 1 || st.Month[0] != (Cost{"", 2}) {
		t.Fatal(a, b, st.Month)
	}
}

func TestOnlyThisComputer(t *testing.T) {
	e := setup(t)
	for _, h := range []map[string]string{{"Host": "evil.example"}, {"Origin": "https://evil.example"}, {"Origin": "null"}, {"Sec-Fetch-Site": "cross-site"}} {
		for _, path := range []string{"/api/state", "/mcp", "/v1/logs", "/"} {
			r, _ := http.NewRequest("POST", e.srv.URL+path, strings.NewReader("{}"))
			for k, v := range h {
				r.Header.Set(k, v)
				if k == "Host" {
					r.Host = v
				}
			}
			if res, err := http.DefaultClient.Do(r); err != nil || res.StatusCode != 403 {
				t.Fatal(h, path, res.StatusCode, err)
			}
		}
	}
	e.api("PATCH", "/api/issues/PAN-1", map[string]string{"status = 'done' --": "x"}, 400)
	r, _ := http.Post(e.srv.URL+"/api/issues/PAN-1/done", "text/plain", strings.NewReader("{}"))
	if r.StatusCode != 415 {
		t.Fatal(r.StatusCode)
	}
}

func TestTwoAgentsOneIssue(t *testing.T) {
	e := setup(t)
	var wg sync.WaitGroup
	won := make(chan bool, 8)
	for range 8 {
		wg.Go(func() { won <- e.app.start("PAN-1", "Claude", false) == nil })
	}
	wg.Wait()
	close(won)
	n := 0
	for w := range won {
		if w {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("%d agents got the same issue", n)
	}
}

func TestWebFiles(t *testing.T) {
	e := setup(t)
	get := func(path string) (*http.Response, string) {
		res, err := http.Get(e.srv.URL + path)
		if err != nil {
			t.Fatal(path, err)
		}
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		return res, string(b)
	}
	res, index := get("/")
	if c := res.Header.Get("Content-Security-Policy"); strings.Contains(c, "unsafe-inline") || !strings.Contains(c, "script-src 'self'") || !strings.Contains(c, "font-src 'self'") {
		t.Fatal(c)
	}
	scripts := regexp.MustCompile(`<script(\s[^>]*)?>`).FindAllString(index, -1)
	if strings.Contains(index, "<style") || len(scripts) != 2 || scripts[0] != `<script src="/js/theme-boot.js">` || scripts[1] != `<script type="module" src="/js/app.js">` {
		t.Fatal("index.html must not hold inline script or style")
	}
	// Every file the page loads must exist: stylesheets, the script, and each module it imports.
	want := map[string]string{"/css/tokens.css": "text/css", "/js/app.js": "text/javascript", "/fonts/inter-latin-opsz-normal.woff2": "font/woff2"}
	for _, m := range regexp.MustCompile(`(?:href|src)="(/(?:css|js)/[^"]+)"`).FindAllStringSubmatch(index, -1) {
		want[m[1]] = ""
	}
	seen := map[string]bool{}
	for len(want) > 0 {
		for path, typ := range want {
			delete(want, path)
			if seen[path] {
				continue
			}
			seen[path] = true
			res, body := get(path)
			if res.StatusCode != 200 || !strings.HasPrefix(res.Header.Get("Content-Type"), typ) {
				t.Fatal(path, res.StatusCode, res.Header.Get("Content-Type"))
			}
			if strings.HasSuffix(path, ".css") {
				for _, m := range regexp.MustCompile(`url\((/[^)]+)\)`).FindAllStringSubmatch(body, -1) {
					want[m[1]] = "font/woff2"
				}
			}
			if strings.HasSuffix(path, ".js") {
				for _, m := range regexp.MustCompile(`from '(\.[^']+)'`).FindAllStringSubmatch(body, -1) {
					want[pathpkg.Join(pathpkg.Dir(path), m[1])] = "text/javascript"
				}
			}
		}
	}
	if len(seen) < 20 {
		t.Fatal("expected the whole UI, got", seen)
	}
	for _, path := range []string{"/main.go", "/js/../main.go", "/css/nothing.css", "/js/lib/nothing.js"} {
		if res, _ := get(path); res.StatusCode != 404 {
			t.Fatal(path, res.StatusCode)
		}
	}
}

func TestReviewStepsAndTests(t *testing.T) {
	e := setup(t)
	issue := map[string]any{"issue": "PAN-1"}
	test := func(name string, passed bool, fails bool) {
		e.tool("record_test", map[string]any{"issue": "PAN-1", "name": name, "command": "go test ./...", "result": "ok", "passed": passed}, fails)
	}
	test("Unit tests", true, true) // not started yet
	e.tool("start_issue", issue, false)
	test("Unit tests", false, false)
	test("Unit tests", true, false) // a rerun replaces the result
	test("", true, true)
	for n := 1; n < maxTests; n++ {
		test(fmt.Sprint("Suite ", n), true, false)
	}
	test("One too many", true, true)
	i := e.issue("PAN-1")
	if len(i.Tests) != maxTests || !i.Tests[0].Passed || i.Tests[0].Command != "go test ./..." {
		t.Fatalf("%+v", i.Tests)
	}

	e.tool("set_checks", map[string]any{"issue": "PAN-1", "done": []int64{i.Checks[0].ID}}, false)
	e.tool("submit_for_review", map[string]any{"issue": "PAN-1", "summary": "Works.", "review_steps": []string{"Open the app", " ", "Turn on airplane mode"}}, false)
	i = e.issue("PAN-1")
	if len(i.Steps) != 2 || i.Steps[1].Text != "Turn on airplane mode" || i.Steps[0].Done {
		t.Fatalf("%+v", i.Steps)
	}

	// Only the person ticks steps. There is no agent tool for it, and the API refuses unknown ids.
	e.api("POST", "/api/issues/PAN-1/steps", map[string]any{"done": []int64{i.Steps[0].ID}, "add": []string{"Check the log"}}, 200)
	e.api("POST", "/api/issues/PAN-1/steps", map[string]any{"done": []int64{9999}}, 400)
	if i = e.issue("PAN-1"); !i.Steps[0].Done || len(i.Steps) != 3 {
		t.Fatalf("%+v", i.Steps)
	}

	// Asking for changes starts a new round: the agent sends new steps, and the old ones go.
	e.api("POST", "/api/issues/PAN-1/answer", map[string]string{"text": "Fix the log"}, 200)
	e.tool("start_issue", issue, false)
	e.tool("submit_for_review", map[string]any{"issue": "PAN-1", "summary": "Fixed.", "review_steps": []string{"Read the log"}}, false)
	if i = e.issue("PAN-1"); len(i.Steps) != 1 || len(i.Tests) != maxTests {
		t.Fatalf("%+v %d", i.Steps, len(i.Tests))
	}
}

func TestImportReview(t *testing.T) {
	e := setup(t) // PAN-2 "Store recipes on the device" is done, PAN-3 is ready
	md := `## Offline sync

- [?] Build the invite screen
  - Works on a phone.
  - review step: Open the invite link on your phone
  - review step done: Read the copy
- [?] Store recipes on the device
  - review step: Check the database file
- [ ] Brand new open task
- [?] Brand new review task
  - review step: Look at it
`
	res, err := e.app.importMD(Project{Key: "PAN"}, md)
	if err != nil || res.Issues != 2 || res.Reviews != 3 || res.Skipped != 0 {
		t.Fatalf("%+v %v", res, err)
	}
	for id, steps := range map[string]int{"PAN-3": 2, "PAN-2": 1} {
		i := e.issue(id)
		if i.Status != "needs" || i.AskKind != "review" || len(i.Steps) != steps || !strings.Contains(i.Ask, "is finished") {
			t.Fatalf("%s %+v", id, i)
		}
	}
	if i := e.issue("PAN-3"); !i.Steps[1].Done || i.Steps[0].Done || i.AskContext != "Works on a phone." || i.FinishedAt != 0 {
		t.Fatalf("%+v", i)
	}
	if e.issue("PAN-4").Status != "ready" || e.issue("PAN-5").Status != "needs" {
		t.Fatal("new issues")
	}
	// The same file again changes nothing, and our own export reads back as already there.
	if res, err = e.app.importMD(Project{Key: "PAN"}, md); err != nil || res.Reviews != 0 || res.Skipped != 4 {
		t.Fatalf("%+v %v", res, err)
	}
	st, _ := e.app.state()
	if !strings.Contains(st.tasksMD("PAN"), "- [?] PAN-3 Build the invite screen\n") || !strings.Contains(st.tasksMD("PAN"), "  - review step done: Read the copy\n") {
		t.Fatal(st.tasksMD("PAN"))
	}
}

func TestImportHistory(t *testing.T) {
	e := setup(t) // PAN-1 Queue changes while offline, PAN-2 Store recipes (done), PAN-3 Build the invite screen
	md := `## Offline sync

- [ ] Queue changes while offline
  - [ ] Saving works in airplane mode
  - [ ] Queue survives a restart
  - priority: High
  - blocked by: Store recipes on the device
- [x] Store recipes on the device
  - started: 2026-12-27
  - finished: 2026-12-28 16:30
- [ ] Build the invite screen
  - blocked by: PAN-1, Queue changes while offline, Nothing like this, PAN-4
- [x] Fresh and done
  - started: 2026-12-26
  - finished: not a date
  - blocked by: Build the invite screen
  - priority: Urgent
- [ ] Waits for the fresh one
  - blocked by: Fresh and done
`
	res, err := e.app.importMD(Project{Key: "PAN"}, md)
	if err != nil || res.Issues != 2 || res.Links != 4 || res.Updated != 2 || len(res.Warnings) != 4 {
		t.Fatalf("%+v %v", res, err)
	}
	t.Log(res.Warnings)
	one, two := e.issue("PAN-1"), e.issue("PAN-2")
	if one.Priority != "High" || len(one.Checks) != 2 || len(one.BlockedBy) != 1 || one.BlockedBy[0] != "PAN-2" {
		t.Fatalf("%+v", one)
	}
	if two.StartedAt == 0 || two.FinishedAt <= two.StartedAt || time.UnixMilli(two.FinishedAt).Format("2006-01-02 15:04") != "2026-12-28 16:30" {
		t.Fatalf("%d %d", two.StartedAt, two.FinishedAt)
	}
	if three := e.issue("PAN-3"); len(three.BlockedBy) != 2 || three.BlockedBy[0] != "PAN-1" || three.BlockedBy[1] != "PAN-4" { // an id can name an issue made by the same file
		t.Fatalf("%+v", three)
	}
	// PAN-4 may not wait for PAN-3, because PAN-3 waits for it. The refused link is a warning, not an error.
	if f := e.issue("PAN-4"); f.Status != "done" || f.Priority != "Medium" || f.StartedAt == 0 || f.FinishedAt != 0 || len(f.BlockedBy) != 0 {
		t.Fatalf("%+v", f)
	}
	// Reading the same file again adds nothing.
	res, err = e.app.importMD(Project{Key: "PAN"}, md)
	if err != nil || res.Issues != 0 || res.Links != 0 || res.Updated != 0 || res.Skipped != 5 {
		t.Fatalf("%+v %v", res, err)
	}
}

func TestImportReviewDates(t *testing.T) {
	e := setup(t)
	if _, err := e.app.importMD(Project{Key: "PAN"}, "- [?] Reviewed with dates\n  - started: 2026-12-20\n  - finished: 2026-12-21\n  - review step: Look\n"); err != nil {
		t.Fatal(err)
	}
	i := e.issue("PAN-4")
	if i.Status != "needs" || i.StartedAt == 0 || i.FinishedAt-i.StartedAt != 24*3600*1000 {
		t.Fatalf("%+v", i)
	}
}

func TestFavicon(t *testing.T) {
	e := setup(t)
	res, err := http.Get(e.srv.URL + "/favicon.svg")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(res.Body)
	if res.StatusCode != 200 || res.Header.Get("Content-Type") != "image/svg+xml" || !strings.Contains(string(body), "<svg") {
		t.Fatalf("%d %q", res.StatusCode, res.Header.Get("Content-Type"))
	}
	if !strings.Contains(res.Header.Get("Content-Security-Policy"), "img-src 'self'") {
		t.Fatal("CSP does not let the page load its own icon")
	}
	idx, err := http.Get(e.srv.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	defer idx.Body.Close()
	page, _ := io.ReadAll(idx.Body)
	if !strings.Contains(string(page), `rel="icon" href="/favicon.svg"`) {
		t.Fatal("index.html does not link the icon")
	}
}

func TestDeleteDropped(t *testing.T) {
	e := setup(t)
	e.api("DELETE", "/api/issues/PAN-1", nil, 409) // not dropped
	e.tool("propose_issue", map[string]any{"project": "pan", "title": "Throwaway", "why": "test"}, false)
	var id string
	st, _ := e.app.state()
	for _, i := range st.Issues {
		if i.Title == "Throwaway" {
			id = i.ID
		}
	}
	e.api("POST", "/api/issues/"+id+"/drop", nil, 200)
	e.api("DELETE", "/api/issues/"+id, nil, 200)
	e.api("DELETE", "/api/issues/"+id, nil, 404)
	if _, err := e.app.withLog(id); err == nil {
		t.Fatalf("%s still exists", id)
	}
}

func TestDropReady(t *testing.T) {
	e := setup(t)
	id := e.api("POST", "/api/issues", map[string]any{"project": "PAN", "title": "Drop me"}, 200)["id"].(string)
	e.api("POST", "/api/issues/"+id+"/drop", nil, 200) // a ready issue
	if got := e.issue(id).Status; got != "dropped" {
		t.Fatalf("status = %s", got)
	}
	e.api("POST", "/api/issues/"+id+"/drop", nil, 409) // already dropped
	e.api("DELETE", "/api/issues/"+id, nil, 200)

	e.tool("start_issue", map[string]any{"issue": "pan-1"}, false)
	e.api("POST", "/api/issues/PAN-1/drop", nil, 409) // running: not the person's to pull away
	e.api("POST", "/api/issues/PAN-1/accept", nil, 409)  // accept stays Inbox only
}

func TestDescription(t *testing.T) {
	e := setup(t)
	long := strings.Repeat("x", 6000)
	e.api("PATCH", "/api/issues/PAN-1", map[string]string{"description": long, "topic": "sync"}, 200)
	i := e.issue("PAN-1")
	if len([]rune(i.Description)) != 6000 || i.Topic != "sync" || i.Why != "note about the queue" {
		t.Fatalf("description %d topic %q why %q", len(i.Description), i.Topic, i.Why)
	}
	e.api("PATCH", "/api/issues/PAN-1", map[string]string{"description": strings.Repeat("y", descMax+50)}, 200)
	if n := len([]rune(e.issue("PAN-1").Description)); n != descMax {
		t.Fatalf("description cut to %d, want %d", n, descMax)
	}
	res := e.api("POST", "/api/issues", map[string]any{"project": "PAN", "title": "Body only", "description": "## Goal\nDo it", "topic": "x"}, 200)
	if n := e.issue(res["id"].(string)); n.Description != "## Goal\nDo it" || n.Topic != "x" {
		t.Fatalf("%+v", n)
	}
	e.tool("propose_issue", map[string]any{"project": "pan", "title": "Agent body", "why": "w", "description": "## Goal\nA"}, false)
	st, _ := e.app.state()
	md := st.tasksMD("PAN")
	if !strings.Contains(md, "- description:") || !strings.Contains(md, "    Do it") {
		t.Fatalf("tasks.md carries descriptions:\n%s", md)
	}
}

func TestAgentEditsIssue(t *testing.T) {
	e := setup(t)
	e.tool("update_issue", map[string]any{"issue": "PAN-1", "description": "## Goal\nNew", "topic": "sync"}, false)
	i := e.issue("PAN-1")
	if i.Description != "## Goal\nNew" || i.Topic != "sync" || i.Why != "note about the queue" || i.Title == "" {
		t.Fatalf("%+v", i)
	}
	e.tool("update_issue", map[string]any{"issue": "PAN-1"}, true)                   // nothing to change
	e.tool("update_issue", map[string]any{"issue": "PAN-1", "title": "  "}, true)    // empty title
	e.tool("update_issue", map[string]any{"issue": "PAN-2", "why": "late"}, true)    // done
	e.tool("update_issue", map[string]any{"issue": "PAN-1", "status": "done"}, true) // not a field
	ck := i.Checks[0]
	e.tool("edit_check", map[string]any{"issue": "PAN-1", "check": ck.ID, "text": "Reworded"}, false)
	if c := e.issue("PAN-1").Checks[0]; c.Text != "Reworded" {
		t.Fatalf("%+v", c)
	}
	e.tool("set_checks", map[string]any{"issue": "PAN-1", "done": []int64{ck.ID}}, false)
	e.tool("edit_check", map[string]any{"issue": "PAN-1", "check": ck.ID, "remove": true}, true) // passes already
	e.tool("edit_check", map[string]any{"issue": "PAN-1", "check": ck.ID, "text": " "}, true)
	e.tool("set_checks", map[string]any{"issue": "PAN-1", "open": []int64{ck.ID}}, false)
	e.tool("edit_check", map[string]any{"issue": "PAN-1", "check": ck.ID, "remove": true}, false)
	if n := len(e.issue("PAN-1").Checks); n != 0 {
		t.Fatalf("%d checks left", n)
	}
	e.api("PATCH", "/api/issues/PAN-1/checks/999", map[string]any{"text": "x"}, 400)
}

const e3 = `| id | E3 |
| --- | --- |
| title | Scenario runner and automatic gates |
| topic | guards |
| status | todo |
| needs | E1 |

## Goal

Headless scenarios for guard behaviour.

## Read first

- ` + "`docs/proposals/enemy-behaviour-system.md`" + ` section 8.2
- ` + "`test/fixtures/guard_room.tscn`" + `

## Done when

Three scenarios, each with its calm counter-scenario: body in view alarms (body in shadow does not). The gates fail on a deliberately flickering fake brain.

## Out of scope

Bird's view camera.
`

func TestImportTaskFile(t *testing.T) {
	e := setup(t)
	post := func(text string) map[string]any {
		return e.api("POST", "/api/import", map[string]any{"key": "pan", "name": "Pantry", "text": text, "source": "tasks/items/e3.md"}, 200)
	}
	res := post(e3)
	if res["issues"] != 1.0 || res["links"] != nil && res["links"] != 0.0 {
		t.Fatalf("%v", res)
	}
	if w, _ := res["warnings"].([]any); len(w) != 1 || !strings.Contains(w[0].(string), "needs E1") {
		t.Fatalf("E1 is not imported yet: %v", res["warnings"])
	}
	st, _ := e.app.state()
	var got *Issue
	for _, i := range st.Issues {
		if i.Title == "Scenario runner and automatic gates" {
			got = i
		}
	}
	if got == nil || got.Topic != "guards" || got.Status != "ready" || len(got.Checks) != 2 || got.Source != "Task E3 tasks/items/e3.md" {
		t.Fatalf("%+v", got)
	}
	for _, want := range []string{"## Goal", "## Read first", "`test/fixtures/guard_room.tscn`", "## Out of scope", "## Done when"} {
		if !strings.Contains(got.Description, want) {
			t.Fatalf("description lacks %q:\n%s", want, got.Description)
		}
	}
	// E1 arrives, then E3 again: it gets the link and keeps an edited description.
	e.api("PATCH", "/api/issues/"+got.ID, map[string]string{"description": "mine"}, 200)
	e1 := "| id | E1 |\n| --- | --- |\n| title | Guard brain |\n\n## Goal\n\nBrain.\n\n## Done when\n\n- It thinks\n- It acts\n"
	if res := post(e1); res["issues"] != 1.0 {
		t.Fatalf("%v", res)
	}
	res = post(e3)
	if res["links"] != 1.0 || res["issues"] != 0.0 {
		t.Fatalf("%v", res)
	}
	if i := e.issue(got.ID); i.Description != "mine" || len(i.BlockedBy) != 1 {
		t.Fatalf("%+v", i)
	}
	if res := post(e1); res["skipped"] != 1.0 || res["issues"] != 0.0 {
		t.Fatalf("a repeat adds nothing: %v", res)
	}
	st, _ = e.app.state()
	for _, i := range st.Issues {
		if i.Title == "Guard brain" && len(i.Checks) != 2 {
			t.Fatalf("bullets become checks: %+v", i.Checks)
		}
	}
}

func TestDescriptionInTasksMD(t *testing.T) {
	e := setup(t)
	desc := "## Goal\n\n- [ ] not a check\n# not a milestone\n  - blocked by: PAN-3\n\n```go\nx := 1\n```\n\nEnd."
	e.api("PATCH", "/api/issues/PAN-1", map[string]string{"description": desc}, 200)
	e.api("PATCH", "/api/issues/PAN-2", map[string]string{"description": "done one"}, 200)
	st, _ := e.app.state()
	md := st.tasksMD("PAN")
	if !strings.Contains(md, "````md") {
		t.Fatalf("fence must be longer than the code fence inside:\n%s", md)
	}
	// The same file again adds nothing.
	res, err := e.app.importMD(Project{Key: "PAN"}, md)
	if err != nil || res.Issues != 0 || res.Updated != 0 || res.Links != 0 || e.issue("PAN-1").Description != desc {
		t.Fatalf("%+v %v", res, err)
	}
	// A fresh database gets the descriptions, with no extra issues, checks or links.
	fresh := newEnv(t, func() *App {
		a, err := open(filepath.Join(t.TempDir(), "fresh.db"))
		if err != nil {
			t.Fatal(err)
		}
		return a
	}())
	if res, err := fresh.app.importMD(Project{Key: "PAN", Name: "Pantry"}, md); err != nil || res.Issues != 3 {
		t.Fatalf("%+v %v\n%s", res, err, md)
	}
	if i := fresh.issue("PAN-1"); i.Description != desc || len(i.Checks) != len(e.issue("PAN-1").Checks) || len(i.BlockedBy) != len(e.issue("PAN-1").BlockedBy) {
		t.Fatalf("%+v", i)
	}
	if fresh.issue("PAN-2").Description != "done one" {
		t.Fatal("a done issue keeps its description too")
	}
	// An issue with a description of its own keeps it; an empty one is filled.
	e.api("PATCH", "/api/issues/PAN-1", map[string]string{"description": ""}, 200)
	e.api("PATCH", "/api/issues/PAN-2", map[string]string{"description": "edited"}, 200)
	if _, err := e.app.importMD(Project{Key: "PAN"}, md); err != nil {
		t.Fatal(err)
	}
	if e.issue("PAN-1").Description != desc || e.issue("PAN-2").Description != "edited" {
		t.Fatalf("%q / %q", e.issue("PAN-1").Description, e.issue("PAN-2").Description)
	}
}

func TestMilestoneCodes(t *testing.T) {
	e := setup(t)
	codes := func() []string {
		var out []string
		for _, m := range e.api("GET", "/api/state", nil, 200)["milestones"].([]any) {
			out = append(out, m.(map[string]any)["code"].(string))
		}
		return out
	}
	// The import made Offline sync and Public beta.
	if got := codes(); !reflect.DeepEqual(got, []string{"PAN-M1", "PAN-M2"}) {
		t.Fatalf("codes %v", got)
	}
	e.api("POST", "/api/projects/PAN/milestones", map[string]string{"name": "Launch"}, 200)
	if got := codes(); !reflect.DeepEqual(got, []string{"PAN-M1", "PAN-M2", "PAN-M3"}) {
		t.Fatalf("codes %v", got)
	}
	// A deleted number in the middle is not handed out again.
	e.api("DELETE", "/api/milestones/1", nil, 200)
	e.api("POST", "/api/projects/PAN/milestones", map[string]string{"name": "Later"}, 200)
	if got := codes(); !reflect.DeepEqual(got, []string{"PAN-M2", "PAN-M3", "PAN-M4"}) {
		t.Fatalf("codes %v", got)
	}
}

func TestMilestonesForAgents(t *testing.T) {
	e := setup(t)
	var out struct {
		Milestones []struct {
			Code, Name    string
			Ready, Done int
		}
	}
	if err := json.Unmarshal([]byte(e.tool("list_milestones", map[string]any{"project": "pan"}, false)), &out); err != nil {
		t.Fatal(err)
	}
	if len(out.Milestones) != 2 || out.Milestones[0].Code != "PAN-M1" || out.Milestones[0].Name != "Offline sync" {
		t.Fatalf("milestones %+v", out.Milestones)
	}
	e.tool("list_milestones", map[string]any{"project": "nope"}, true)
	// next_issue and propose_issue take the code as well as the name.
	byName := e.tool("next_issue", map[string]any{"milestone": "Offline sync"}, false)
	if byCode := e.tool("next_issue", map[string]any{"milestone": "pan-m1"}, false); byCode != byName {
		t.Fatalf("code and name differ:\n%s\n%s", byCode, byName)
	}
	e.tool("next_issue", map[string]any{"milestone": "PAN-M9"}, true)
	e.tool("propose_issue", map[string]any{"project": "PAN", "title": "Proposed into a milestone by code", "why": "test", "milestone": "PAN-M2"}, false)
	st, err := e.app.state()
	if err != nil {
		t.Fatal(err)
	}
	for _, i := range st.Issues {
		if i.Title == "Proposed into a milestone by code" && i.MilestoneStr != "Public beta" {
			t.Fatalf("milestone %q", i.MilestoneStr)
		}
	}
}
