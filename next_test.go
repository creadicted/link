package main

import (
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

const nextSample = `# Next

## Soon

- [ ] Alpha
  - priority: Low
- [ ] Bravo
  - priority: High
  - [ ] one
  - [ ] two
  - [ ] three
- [ ] Charlie
  - priority: Medium

## Later

- [ ] Delta
  - priority: Medium
  - blocked by: Alpha
- [ ] Echo
  - priority: Medium
- [ ] Foxtrot
  - priority: Medium
  - blocked by: Delta
`

// nextEnv has a project NXT: Alpha, Bravo, Charlie, Delta, Echo and Foxtrot are NXT-1 to NXT-6.
// Delta waits for Alpha and Foxtrot waits for Delta. The milestone Soon is due in three days.
func nextEnv(t *testing.T) *env {
	e := setup(t)
	e.api("POST", "/api/import", map[string]any{"key": "nxt", "name": "Next", "text": nextSample}, 200)
	soon := time.Now().AddDate(0, 0, 3).Format("2006-01-02")
	for _, m := range e.api("GET", "/api/state", nil, 200)["milestones"].([]any) {
		if m := m.(map[string]any); m["name"] == "Soon" {
			e.api("PATCH", "/api/milestones/"+number(m["id"]), map[string]string{"due": soon}, 200)
		}
	}
	return e
}

func number(v any) string { return strconv.FormatInt(int64(v.(float64)), 10) }

// next asks GET /api/next and returns the ids in order, with the whole answer.
func (e *env) next(query string) ([]string, map[string]any) {
	e.Helper()
	res := e.api("GET", "/api/next?project=NXT"+query, nil, 200)
	var ids []string
	for _, r := range res["ready"].([]any) {
		ids = append(ids, r.(map[string]any)["id"].(string))
	}
	return ids, res
}

func (e *env) reasons(res map[string]any, id string) []string {
	e.Helper()
	for _, r := range res["ready"].([]any) {
		if r := r.(map[string]any); r["id"] == id {
			var out []string
			for _, s := range r["reasons"].([]any) {
				out = append(out, s.(string))
			}
			return out
		}
	}
	e.Fatalf("%s is not listed", id)
	return nil
}

func has(list []string, part string) bool {
	return slices.ContainsFunc(list, func(s string) bool { return strings.Contains(s, part) })
}

func TestNextDefaultOrder(t *testing.T) {
	e := nextEnv(t)
	ids, res := e.next("")
	// Bravo: High 30 + due in 3 days 30. Alpha: Low 0 + unblocks Delta and Foxtrot 16 + due 30.
	// Charlie: Medium 15 + due 30. Echo: Medium 15.
	if want := []string{"NXT-2", "NXT-1", "NXT-3", "NXT-5"}; !slices.Equal(ids, want) {
		t.Fatalf("order %v, want %v", ids, want)
	}
	if res["total"] != 4.0 {
		t.Fatalf("total %v", res["total"])
	}
	if sk := res["skipped"].(map[string]any); sk["blocked"] != 2.0 || sk["filtered"] != 0.0 {
		t.Fatalf("skipped %v", sk)
	}
	if r := e.reasons(res, "NXT-1"); !has(r, "Unblocks 2 issues") || !has(r, "Soon is due in 3 days") {
		t.Fatalf("reasons %v", r)
	}
	if r := e.reasons(res, "NXT-2"); !has(r, "High priority") {
		t.Fatalf("reasons %v", r)
	}
	for _, blocked := range []string{"NXT-4", "NXT-6"} {
		if slices.Contains(ids, blocked) {
			t.Fatalf("%s is blocked but listed", blocked)
		}
	}
}

func TestNextFilters(t *testing.T) {
	e := nextEnv(t)
	for _, tc := range []struct {
		name, query string
		want        []string
		filtered    float64
	}{
		{"milestone", "&milestone=later", []string{"NXT-5"}, 3},
		{"min priority", "&min_priority=medium", []string{"NXT-2", "NXT-3", "NXT-5"}, 1},
		{"high only", "&min_priority=High", []string{"NXT-2"}, 3},
		{"small", "&max_checks=1", []string{"NXT-1", "NXT-3", "NXT-5"}, 1},
		{"exclude", "&exclude=nxt-2,NXT-5", []string{"NXT-1", "NXT-3"}, 2},
		{"limit", "&limit=2", []string{"NXT-2", "NXT-1"}, 0},
		{"week is nothing yet", "&week=true", nil, 4},
	} {
		ids, res := e.next(tc.query)
		if !slices.Equal(ids, tc.want) || res["skipped"].(map[string]any)["filtered"] != tc.filtered {
			t.Errorf("%s: got %v (filtered %v), want %v (filtered %v)", tc.name, ids, res["skipped"], tc.want, tc.filtered)
		}
	}
	if _, res := e.next("&limit=2"); res["total"] != 4.0 {
		t.Fatalf("total is the number of matches, not of the page: %v", res["total"])
	}
	if ids, _ := e.next("&limit=500"); len(ids) != 4 {
		t.Fatal(ids)
	}
	// Small issues with few checks left get a little extra.
	_, res := e.next("&max_checks=3")
	if r := e.reasons(res, "NXT-1"); !has(r, "Small: 0 checks left") {
		t.Fatalf("reasons %v", r)
	}
}

func TestNextRejectsBadInput(t *testing.T) {
	e := nextEnv(t)
	for _, q := range []string{"&milestone=Nowhere", "&min_priority=Urgent", "&max_checks=-1", "&max_checks=x", "&limit=x", "&week=maybe", "&after=NXT-99", "&project=NOPE"} {
		path := "/api/next?project=NXT" + q
		if strings.HasPrefix(q, "&project=") {
			path = "/api/next?" + q[1:]
		}
		if res := e.api("GET", path, nil, map[bool]int{true: 404, false: 400}[strings.Contains(q, "99") || strings.Contains(q, "NOPE")]); res["error"] == nil {
			t.Errorf("%s: no error text", q)
		}
	}
	if res := e.api("GET", "/api/next?project=NXT&milestone=Nowhere", nil, 400); !strings.Contains(res["error"].(string), "Soon, Later") {
		t.Fatalf("the error should list the milestones: %v", res["error"])
	}
}

func TestNextWeekAndAnswer(t *testing.T) {
	e := nextEnv(t)
	e.api("PATCH", "/api/issues/NXT-3", map[string]string{"week": "true"}, 200)
	ids, res := e.next("")
	if ids[0] != "NXT-3" || !has(e.reasons(res, "NXT-3"), "Planned for this week") {
		t.Fatalf("%v", ids)
	}
	if ids, _ := e.next("&week=true"); !slices.Equal(ids, []string{"NXT-3"}) {
		t.Fatalf("%v", ids)
	}

	// A decision the person just made comes before everything else.
	e.tool("start_issue", map[string]any{"issue": "NXT-5"}, false)
	e.tool("ask_user", map[string]any{"issue": "NXT-5", "question": "Which?", "options": []string{"A", "B"}}, false)
	if ids, _ := e.next(""); slices.Contains(ids, "NXT-5") {
		t.Fatalf("an issue that waits for an answer is not ready: %v", ids)
	}
	e.api("POST", "/api/issues/NXT-5/answer", map[string]string{"text": "A"}, 200)
	ids, res = e.next("")
	if ids[0] != "NXT-5" || !has(e.reasons(res, "NXT-5"), "You answered its question") {
		t.Fatalf("%v", ids)
	}
}

func TestNextAfterAnIssue(t *testing.T) {
	e := nextEnv(t)
	e.api("POST", "/api/links", map[string]string{"kind": "related", "from": "NXT-1", "to": "NXT-5"}, 200)
	e.tool("start_issue", map[string]any{"issue": "NXT-1"}, false)
	e.tool("submit_for_review", map[string]any{"issue": "NXT-1", "summary": "Done."}, false)
	e.api("POST", "/api/issues/NXT-1/done", nil, 200)

	// Without "after", Delta (unblocked now) is Medium 15 + unblocks Foxtrot 8.
	ids, res := e.next("")
	if has(e.reasons(res, "NXT-4"), "waiting") {
		t.Fatal("no reason about NXT-1 without after")
	}

	ids, res = e.next("&after=nxt-1")
	if r := e.reasons(res, "NXT-4"); !has(r, "Was waiting for NXT-1") {
		t.Fatalf("Delta: %v", r)
	}
	if r := e.reasons(res, "NXT-5"); !has(r, "Related to NXT-1") {
		t.Fatalf("Echo: %v", r)
	}
	if r := e.reasons(res, "NXT-3"); !has(r, "Same milestone as NXT-1") {
		t.Fatalf("Charlie: %v", r)
	}
	if slices.Contains(ids, "NXT-1") {
		t.Fatal("the issue that was finished is not ready")
	}
	// Delta: Medium 15 + unblocks 8 + waiting 25 = 48, above Charlie (15+30+10 = 55)? No: Charlie stays higher.
	if slices.Index(ids, "NXT-3") > slices.Index(ids, "NXT-4") {
		t.Fatalf("%v", ids)
	}
}

func TestNextOverdueMilestone(t *testing.T) {
	e := nextEnv(t)
	for _, m := range e.api("GET", "/api/state", nil, 200)["milestones"].([]any) {
		if m := m.(map[string]any); m["name"] == "Soon" {
			e.api("PATCH", "/api/milestones/"+number(m["id"]), map[string]string{"due": time.Now().AddDate(0, 0, -2).Format("2006-01-02")}, 200)
		}
	}
	_, res := e.next("")
	if r := e.reasons(res, "NXT-2"); !has(r, "Soon is overdue by 2 days") {
		t.Fatalf("%v", r)
	}
}

func TestNextTool(t *testing.T) {
	e := nextEnv(t)
	out := e.tool("next_issue", map[string]any{"project": "NXT", "max_checks": 1, "limit": 1}, false)
	for _, part := range []string{`"total":3`, `"id":"NXT-1"`, `"reasons"`, `"skipped":{"blocked":2,"filtered":1}`} {
		if !strings.Contains(out, part) {
			t.Errorf("missing %s in %s", part, out)
		}
	}
	e.tool("next_issue", map[string]any{"milestone": "Nowhere"}, true)
	if out := e.tool("next_issue", nil, false); !strings.Contains(out, `"ready":[{"id":"`) {
		t.Fatal(out)
	}
}

// Age and the due-date bands are checked on a hand-made state, where the clock is ours.
func TestProposeAgeAndDueBands(t *testing.T) {
	now := time.Date(2027, 1, 10, 15, 0, 0, 0, time.Local)
	weeks := func(n int) int64 { return now.AddDate(0, 0, -7*n).UnixMilli() }
	s := &State{byID: map[string]*Issue{}}
	for n, ms := range []struct {
		due  string
		want string
	}{{"2027-01-09", "overdue by 1 day"}, {"2027-01-17", "due in 7 days"}, {"2027-01-24", "due in 14 days"}, {"2027-02-09", "due in 30 days"}, {"2027-03-01", ""}, {"soon", ""}, {"", ""}} {
		s.Milestones = append(s.Milestones, Milestone{ID: int64(n + 1), Project: "X", Name: "M", Due: ms.due})
		i := &Issue{ID: "X-" + string(rune('1'+n)), Project: "X", Num: n + 1, Status: "ready", Priority: "Low", Milestone: int64(n + 1), MilestoneStr: "M", Created: now.UnixMilli()}
		s.Issues = append(s.Issues, i)
		s.byID[i.ID] = i
	}
	s.Projects = []Project{{Key: "X", Name: "X"}}
	list, _, err := s.propose(NextQuery{Now: now})
	if err != nil {
		t.Fatal(err)
	}
	score := map[string]int{}
	for _, p := range list {
		score[p.ID] = p.Score
	}
	if want := map[string]int{"X-1": wOverdue, "X-2": wDue7, "X-3": wDue14, "X-4": wDue30, "X-5": 0, "X-6": 0, "X-7": 0}; !equalMaps(score, want) {
		t.Fatalf("scores %v, want %v", score, want)
	}
	if list[0].ID != "X-1" || list[len(list)-1].ID != "X-7" {
		t.Fatal("order by score, then number")
	}

	// One point per week ready, at most ten.
	a := &Issue{ID: "Y-1", Project: "X", Num: 1, Status: "ready", Priority: "Low", Created: weeks(3)}
	b := &Issue{ID: "Y-2", Project: "X", Num: 2, Status: "ready", Priority: "Low", Created: weeks(40)}
	s = &State{byID: map[string]*Issue{"Y-1": a, "Y-2": b}, Issues: []*Issue{a, b}, Projects: []Project{{Key: "X", Name: "X"}}}
	list, _, _ = s.propose(NextQuery{Now: now})
	if list[0].Score != wAgeMax || list[1].Score != 3 || !has(list[1].Reasons, "Ready for 3 weeks") {
		t.Fatalf("%+v %+v", list[0].Score, list[1])
	}
}

func equalMaps(a, b map[string]int) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if b[k] != v {
			return false
		}
	}
	return true
}
