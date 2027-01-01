package main

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// Task files are one issue each: a table of fields, then sections.
//
//	| id | E3 |
//	| --- | --- |
//	| title | Scenario runner |
//	| topic | guards |
//	| status | todo |
//	| needs | E1 |
//
//	## Goal
//	...
//
// title, topic, status (todo, done, review), needs (ids of other task files or
// issue ids) and milestone are read from the table. "Done when" bullets become
// checks, and every other section is the issue's markdown description.

var (
	tableRow  = regexp.MustCompile(`^\|\s*([^|]+?)\s*\|\s*(.*?)\s*\|?\s*$`)
	sentence  = regexp.MustCompile(`([.!?])\s+([A-Z])`)
	taskRef   = regexp.MustCompile(`^Task (\S+)`)
	checkLine = regexp.MustCompile(`^\s{0,3}[-*+]\s+(?:\[[ xX]\]\s+)?(.*)$`)
)

// taskFile is a task file read, before anything is written.
type taskFile struct {
	ref, title, topic, status, milestone string
	needs                                []string
	description                          string
	checks                               []string
	warnings                             []string
}

// isTaskFile tells a task file from a tasks.md: its first line is a table row.
func isTaskFile(text string) bool {
	for line := range strings.Lines(text) {
		if line = strings.TrimSpace(line); line != "" {
			m := tableRow.FindStringSubmatch(line)
			return m != nil && strings.HasPrefix(line, "|") && strings.EqualFold(m[1], "id")
		}
	}
	return false
}

func parseTaskFile(text string) taskFile {
	var f taskFile
	fields := map[string]string{}
	type section struct{ name, body string }
	var secs []section
	for line := range strings.Lines(strings.ReplaceAll(text, "\r\n", "\n")) {
		line = strings.TrimRight(line, "\n")
		if m := heading.FindStringSubmatch(line); m != nil && strings.HasPrefix(line, "##") {
			secs = append(secs, section{name: strings.TrimSpace(m[1])})
			continue
		}
		if len(secs) == 0 {
			if m := tableRow.FindStringSubmatch(strings.TrimSpace(line)); m != nil && strings.HasPrefix(strings.TrimSpace(line), "|") && !strings.HasPrefix(m[1], "---") {
				fields[strings.ToLower(m[1])] = m[2]
			} else if h := strings.TrimSpace(line); strings.HasPrefix(h, "# ") && fields["title"] == "" {
				fields["title"] = strings.TrimSpace(h[2:])
			}
			continue
		}
		secs[len(secs)-1].body += line + "\n"
	}
	f.ref, f.title, f.topic, f.milestone = fields["id"], fields["title"], fields["topic"], fields["milestone"]
	f.status = strings.ToLower(fields["status"])
	for _, n := range strings.FieldsFunc(fields["needs"], func(r rune) bool { return r == ',' || r == ' ' || r == ';' }) {
		if n != "-" && !strings.EqualFold(n, "none") {
			f.needs = append(f.needs, n)
		}
	}
	var desc []string
	for _, s := range secs {
		body := strings.TrimSpace(s.body)
		if !strings.EqualFold(s.name, "Done when") {
			desc = append(desc, "## "+s.name+"\n\n"+body)
			continue
		}
		var prose []string
		for line := range strings.Lines(body) {
			line = strings.TrimRight(line, "\r\n")
			if m := checkLine.FindStringSubmatch(line); m != nil {
				f.checks = append(f.checks, strings.TrimSpace(m[1]))
			} else if strings.TrimSpace(line) != "" && len(f.checks) > 0 && len(prose) == 0 && line[0] == ' ' {
				f.checks[len(f.checks)-1] += " " + strings.TrimSpace(line) // a wrapped bullet
			} else if strings.TrimSpace(line) != "" {
				prose = append(prose, strings.TrimSpace(line))
			}
		}
		if len(prose) > 0 { // no bullets: one check per sentence, and the text stays in the description
			p := strings.Join(prose, " ")
			f.checks = append(f.checks, splitSentences(p)...)
			desc = append(desc, "## Done when\n\n"+p)
		}
	}
	f.description = strings.Join(desc, "\n\n")
	return f
}

// splitSentences cuts prose at ". " before a capital letter.
func splitSentences(p string) []string {
	var out []string
	last := 0
	for _, m := range sentence.FindAllStringSubmatchIndex(p, -1) {
		out = append(out, strings.TrimSpace(p[last:m[3]]))
		last = m[4]
	}
	out = append(out, strings.TrimSpace(p[last:]))
	return slices.DeleteFunc(out, func(s string) bool { return s == "" })
}

// importTask writes one task file into a project. Importing it again matches
// the issue by its id (or title) and only fills what is missing: a description
// the person has written or edited is never replaced.
func (a *App) importTask(p Project, text, source string) (res Imported, err error) {
	f := parseTaskFile(text)
	err = a.write(func(t *Tx) error {
		if f.title == "" {
			return bad("The task file needs a title: a `| title | ... |` row or a first # heading.")
		}
		if old, err := t.st.project(p.Key); err == nil {
			p = *old
		} else if err := t.addProject(p); err != nil {
			return err
		}
		p.Key = strings.ToUpper(strings.TrimSpace(p.Key))
		warn := func(s string, args ...any) { res.Warnings = append(res.Warnings, fmt.Sprintf(s, args...)) }
		src := strings.TrimSpace("Task " + f.ref + " " + source)
		if f.ref == "" {
			src = "Task file " + source
		}
		var old *Issue
		num := 0
		for _, i := range t.st.Issues {
			if i.Project != p.Key {
				continue
			}
			num = max(num, i.Num)
			if m := taskRef.FindStringSubmatch(i.Source); f.ref != "" && m != nil && strings.EqualFold(m[1], f.ref) {
				old = i
			} else if old == nil && strings.EqualFold(i.Title, f.title) {
				old = i
			}
		}
		switch f.status {
		case "", "todo", "ready", "done", "review":
		default:
			warn("Status %q is not todo, done or review. Treated as todo.", f.status)
			f.status = "todo"
		}
		if old == nil {
			var mid int64
			if f.milestone != "" {
				if mid, _ = t.st.milestone(p.Key, f.milestone); mid == 0 {
					mid = t.exec(`INSERT INTO milestones (project, name) VALUES (?,?)`, p.Key, clean(f.milestone, 80))
					res.Milestones++
				}
			}
			id, err := t.addIssue(NewIssue{Project: p.Key, Title: f.title, Desc: f.description, Topic: f.topic, Checks: f.checks, Source: src}, num+1, mid, you)
			if err != nil {
				return err
			}
			old = &Issue{ID: id, Title: clean(f.title, 200), Status: "ready"}
			switch f.status {
			case "done":
				t.exec(`UPDATE issues SET status = 'done' WHERE id = ?`, id)
			case "review":
				t.toReview(old, "", nil, nil)
				res.Reviews++
			}
			res.Issues++
		} else {
			changed := false
			switch {
			case f.description == "" || old.Description == f.description:
			case old.Description == "":
				t.exec(`UPDATE issues SET description = ? WHERE id = ?`, clean(f.description, descMax), old.ID)
				changed = true
			default:
				warn("%s already has a description. Kept it.", old.ID)
			}
			if f.topic != "" && old.Topic == "" {
				t.exec(`UPDATE issues SET topic = ? WHERE id = ?`, clean(f.topic, 60), old.ID)
				changed = true
			}
			if !taskRef.MatchString(old.Source) && f.ref != "" {
				t.exec(`UPDATE issues SET source = ? WHERE id = ?`, clean(src, 200), old.ID)
				changed = true
			}
			for _, c := range f.checks {
				if c = clean(c, 300); !slices.ContainsFunc(old.Checks, func(x Check) bool { return strings.EqualFold(x.Text, c) }) {
					t.exec(`INSERT INTO checks (issue, text) VALUES (?,?)`, old.ID, c)
					changed = true
				}
			}
			if changed {
				res.Updated++
			} else {
				res.Skipped++
			}
		}
		for _, ref := range f.needs {
			var by *Issue
			for _, i := range t.st.Issues {
				if i.Project != p.Key && !issueID.MatchString(strings.ToUpper(ref)) {
					continue
				}
				if m := taskRef.FindStringSubmatch(i.Source); (m != nil && strings.EqualFold(m[1], ref)) || strings.EqualFold(i.ID, ref) || strings.EqualFold(i.Title, ref) {
					by = i
				}
			}
			switch {
			case by == nil:
				warn("needs %s: no issue imported from that id yet. Import it, then import this file again.", ref)
			case by.ID == old.ID:
				warn("%s cannot block itself.", by.ID)
			case slices.Contains(by.Blocks, old.ID):
			case reachable(t.st, old.ID, by.ID):
				warn("%s is not blocked by %s, because %s already waits for %s.", old.ID, by.ID, by.ID, old.ID)
			default:
				t.exec(`INSERT OR IGNORE INTO links (kind, a, b) VALUES ('blocks',?,?)`, by.ID, old.ID)
				res.Links++
			}
		}
		return nil
	})
	return res, err
}

// reachable says whether blocking links lead from one issue to another.
func reachable(s *State, from, to string) bool {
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
		if i := s.byID[n]; i != nil {
			return slices.ContainsFunc(i.Blocks, walk)
		}
		return false
	}
	return walk(from)
}
