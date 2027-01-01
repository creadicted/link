package main

import (
	"cmp"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
)

// ---------------------------------------------------------------- next issue

// NextQuery narrows which ready issues are considered and what the ranking
// prefers. Every field is optional. The zero value ranks everything that is
// ready and not blocked.
type NextQuery struct {
	Project     string   // project key or name
	Milestone   string   // only issues of the milestone with this name or code
	Week        bool     // only issues planned for this week
	MinPriority string   // High, Medium or Low: nothing below this
	MaxChecks   int      // only issues with at most this many open checks (0: no limit)
	Refined     *bool    // true: only issues with a description and "done when" checks; false: only those missing one
	After       string   // issue just finished: prefer what follows from it
	Exclude     []string // issue ids to leave out
	Limit       int      // how many to return (default 5, at most 50)
	Now         time.Time
}

// Proposal is a ready issue with the reasons it was picked.
type Proposal struct {
	*Issue
	Score      int      `json:"score"`
	Reasons    []string `json:"reasons"`
	Unblocks   []string `json:"unblocks,omitempty"` // open issues that wait for this one
	Due        string   `json:"due,omitempty"`      // due date of its milestone
	OpenChecks int      `json:"openChecks"`
	Missing    []string `json:"missing,omitempty"` // "description" and/or "checks" when the issue is not refined yet
}

// Skipped says how many ready issues were left out, and why.
type Skipped struct {
	Blocked  int `json:"blocked"`  // waiting for another issue
	Filtered int `json:"filtered"` // ruled out by the query
}

var priorityRank = map[string]int{"High": 0, "Medium": 1, "Low": 2}

// Weights. One person's answer beats everything else, so that an agent picks
// up where a decision just unblocked it. The rest add up to less than that.
const (
	wAnswered   = 1000
	wWeek       = 50
	wHigh       = 30
	wMedium     = 15
	wUnblock    = 8 // per issue that waits, at most wUnblockMax
	wUnblockMax = 32
	wOverdue    = 40
	wDue7       = 30
	wDue14      = 15
	wDue30      = 5
	wAfterBlock = 25 // the finished issue was what this one waited for
	wAfterRel   = 15 // related to the finished issue
	wAfterMile  = 10 // same milestone as the finished issue
	wAgeMax     = 10 // one point per week ready
	wSizeMax    = 10
)

func plural2(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

// openDependents counts the open issues that wait for id, directly or not.
func (s *State) openDependents(id string, seen map[string]bool) int {
	n := 0
	for _, b := range s.byID[id].Blocks {
		if seen[b] {
			continue
		}
		seen[b] = true
		if st := s.byID[b].Status; st != "done" && st != "dropped" {
			n += 1 + s.openDependents(b, seen)
		}
	}
	return n
}

// dueDays is how many days until a milestone is due, and whether it has a date.
// Only YYYY-MM-DD counts; free text in the due field is ignored.
func dueDays(due string, now time.Time) (int, bool) {
	d, err := time.Parse("2006-01-02", strings.TrimSpace(due))
	if err != nil {
		return 0, false
	}
	y, m, day := now.Date()
	today := time.Date(y, m, day, 0, 0, 0, 0, time.UTC)
	return int(d.Sub(today).Hours() / 24), true
}

func openChecks(i *Issue) int {
	n := 0
	for _, c := range i.Checks {
		if !c.Done {
			n++
		}
	}
	return n
}

// propose ranks the issues that are ready to start, best first. Blocked issues
// never appear. It returns every match in order; the caller cuts the list.
func (s *State) propose(q NextQuery) ([]Proposal, Skipped, error) {
	var skipped Skipped
	if q.Now.IsZero() {
		q.Now = time.Now()
	}
	if q.Project != "" {
		p, err := s.project(q.Project)
		if err != nil {
			return nil, skipped, err
		}
		q.Project = p.Key
	}
	var wantMs []int64 // ids of the milestones q.Milestone names
	if q.Milestone != "" {
		known := []string{}
		for _, m := range s.Milestones {
			if q.Project != "" && m.Project != q.Project {
				continue
			}
			known = append(known, m.Code+" "+m.Name)
			if m.is(q.Milestone) {
				wantMs = append(wantMs, m.ID)
			}
		}
		if len(wantMs) == 0 {
			return nil, skipped, bad("There is no milestone %q. Milestones: %s.", q.Milestone, cmp.Or(strings.Join(slices.Compact(known), ", "), "none yet"))
		}
	}
	if q.MinPriority != "" {
		k := strings.ToUpper(q.MinPriority[:1]) + strings.ToLower(q.MinPriority[1:])
		if _, ok := priorityRank[k]; !ok {
			return nil, skipped, bad("min_priority is High, Medium or Low.")
		}
		q.MinPriority = k
	}
	if q.MaxChecks < 0 {
		return nil, skipped, bad("max_checks cannot be negative.")
	}
	var after *Issue
	if q.After != "" {
		var err error
		if after, err = s.issue(q.After); err != nil {
			return nil, skipped, err
		}
	}
	skip := map[string]bool{}
	for _, id := range q.Exclude {
		skip[strings.ToUpper(strings.TrimSpace(id))] = true
	}
	due := map[int64]string{}
	for _, m := range s.Milestones {
		due[m.ID] = m.Due
	}

	var out []Proposal
	for _, i := range s.Issues {
		if i.Status != "ready" || (q.Project != "" && i.Project != q.Project) {
			continue
		}
		if i.blocked() {
			skipped.Blocked++
			continue
		}
		open := openChecks(i)
		var missing []string
		if strings.TrimSpace(i.Why) == "" && strings.TrimSpace(i.Description) == "" {
			missing = append(missing, "description")
		}
		if len(i.Checks) == 0 {
			missing = append(missing, "checks")
		}
		if skip[i.ID] || (q.Milestone != "" && !slices.Contains(wantMs, i.Milestone)) || (q.Week && !i.Week) ||
			(q.MinPriority != "" && priorityRank[i.Priority] > priorityRank[q.MinPriority]) || (q.MaxChecks > 0 && open > q.MaxChecks) ||
			(q.Refined != nil && *q.Refined != (len(missing) == 0)) {
			skipped.Filtered++
			continue
		}

		p := Proposal{Issue: i, OpenChecks: open, Due: due[i.Milestone], Missing: missing}
		add := func(points int, why string) {
			if points > 0 {
				p.Score += points
				p.Reasons = append(p.Reasons, why)
			}
		}
		if i.Changed == "Answered" || i.Changed == "Changes asked" {
			add(wAnswered, map[string]string{"Answered": "You answered its question", "Changes asked": "You asked for changes"}[i.Changed])
		}
		if i.Week {
			add(wWeek, "Planned for this week")
		}
		switch i.Priority {
		case "High":
			add(wHigh, "High priority")
		case "Medium":
			add(wMedium, "Medium priority")
		}
		for _, b := range i.Blocks {
			if st := s.byID[b].Status; st != "done" && st != "dropped" {
				p.Unblocks = append(p.Unblocks, b)
			}
		}
		if n := s.openDependents(i.ID, map[string]bool{}); n > 0 {
			add(min(n*wUnblock, wUnblockMax), "Unblocks "+plural2(n, "issue", "issues"))
		}
		if days, ok := dueDays(p.Due, q.Now); ok {
			switch {
			case days < 0:
				add(wOverdue, fmt.Sprintf("%s is overdue by %s", i.MilestoneStr, plural2(-days, "day", "days")))
			case days <= 7:
				add(wDue7, fmt.Sprintf("%s is due in %s", i.MilestoneStr, plural2(days, "day", "days")))
			case days <= 14:
				add(wDue14, fmt.Sprintf("%s is due in %d days", i.MilestoneStr, days))
			case days <= 30:
				add(wDue30, fmt.Sprintf("%s is due in %d days", i.MilestoneStr, days))
			}
		}
		if after != nil && after != i {
			switch {
			case slices.Contains(i.BlockedBy, after.ID):
				add(wAfterBlock, "Was waiting for "+after.ID)
			case slices.Contains(i.Related, after.ID):
				add(wAfterRel, "Related to "+after.ID)
			case i.Milestone != 0 && i.Milestone == after.Milestone:
				add(wAfterMile, "Same milestone as "+after.ID)
			}
		}
		if i.Created > 0 {
			weeks := int(q.Now.Sub(time.UnixMilli(i.Created)).Hours() / (24 * 7))
			add(min(max(weeks, 0), wAgeMax), "Ready for "+plural2(weeks, "week", "weeks"))
		}
		if q.MaxChecks > 0 {
			add(min(q.MaxChecks-open, wSizeMax), "Small: "+plural2(open, "check", "checks")+" left")
		}
		out = append(out, p)
	}
	slices.SortStableFunc(out, func(a, b Proposal) int {
		return cmp.Or(b.Score-a.Score, strings.Compare(a.Project, b.Project), a.Num-b.Num)
	})
	return out, skipped, nil
}

// nextIssues is what the API and the MCP tool return.
func (a *App) nextIssues(q NextQuery) (map[string]any, error) {
	st, err := a.state()
	if err != nil {
		return nil, err
	}
	list, skipped, err := st.propose(q)
	if err != nil {
		return nil, err
	}
	limit := q.Limit
	if limit <= 0 {
		limit = 5
	}
	limit = min(limit, 50)
	page := append([]Proposal{}, list[:min(limit, len(list))]...) // an empty list is [] not null
	return map[string]any{"total": len(list), "ready": page, "skipped": skipped}, nil
}

// nextFromURL reads the query string of GET /api/next.
func nextFromURL(v url.Values) (NextQuery, error) {
	q := NextQuery{Project: v.Get("project"), Milestone: v.Get("milestone"), MinPriority: v.Get("min_priority"), After: v.Get("after")}
	var err error
	if r := v.Get("refined"); r != "" {
		b, err := strconv.ParseBool(r)
		if err != nil {
			return q, bad("refined is true or false.")
		}
		q.Refined = &b
	}
	if w := v.Get("week"); w != "" {
		if q.Week, err = strconv.ParseBool(w); err != nil {
			return q, bad("week is true or false.")
		}
	}
	for key, dst := range map[string]*int{"max_checks": &q.MaxChecks, "limit": &q.Limit} {
		if s := v.Get(key); s != "" {
			if *dst, err = strconv.Atoi(s); err != nil {
				return q, bad("%s is a number.", key)
			}
		}
	}
	for _, id := range strings.Split(v.Get("exclude"), ",") {
		if id = strings.TrimSpace(id); id != "" {
			q.Exclude = append(q.Exclude, id)
		}
	}
	return q, nil
}

func nextHandler(a *App) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q, err := nextFromURL(r.URL.Query())
		if err != nil {
			reply(w, nil, err)
			return
		}
		out, err := a.nextIssues(q)
		reply(w, out, err)
	}
}
