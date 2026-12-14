package library

import (
	"slices"
	"strings"
	"time"
)

type TimeRow struct {
	Through     string `json:"event_through,omitempty"`
	Edition     string `json:"edition,omitempty"`
	Publication string `json:"publication,omitempty"`
	Indexed     string `json:"indexed,omitempty"`
	Registered  string `json:"registered,omitempty"`
	Uploaded    string `json:"uploaded,omitempty"`
	Event       string `json:"event,omitempty"`
	Observed    string `json:"observed,omitempty"`
	Changed     string `json:"changed,omitempty"`
	Basis       string `json:"basis,omitempty"`
}

func timeline(r Run, editions map[string]Edition, events []Event) []TimeRow {
	when := map[string]TimeRow{}
	for _, h := range r.Hits {
		m := editions[h.Edition]
		row := TimeRow{Edition: m.ID, Observed: m.Retrieved, Basis: m.Basis}
		switch m.Basis {
		case "upload":
			row.Uploaded = m.Date
		case "creation", "activity", "event":
			row.Event = m.Date
		case "observed", "observation", "first seen":
			if row.Observed == "" {
				row.Observed = m.Date
			}
		default:
			row.Publication = m.Date
		}
		if m.Announcement != nil {
			row.Event, row.Through = m.Announcement.Start, m.Announcement.End
		}
		when[m.ID] = row
	}
	for _, obs := range r.Observations {
		row := when[obs.Edition]
		if date := obs.Fields["first_index"]; obs.Provider == "europepmc" && len(date) == 10 && Date(date) && (row.Indexed == "" || date < row.Indexed) {
			row.Indexed = date
		}
		if stamp := obs.Fields["registered"]; obs.Provider == "datacite" && len(stamp) > 10 && Date(stamp) && (row.Registered == "" || stamp < row.Registered) {
			row.Registered = stamp
		}
		if obs.Updated > row.Changed {
			row.Changed = obs.Updated
		}
		if obs.Captured != "" && (row.Observed == "" || obs.Captured < row.Observed) {
			row.Observed = obs.Captured
		}
		when[obs.Edition] = row
	}
	for _, ev := range events {
		if ev.Kind != "notice" {
			continue
		}
		row := when[ev.Edition]
		if editions[ev.Edition].Announcement == nil && ev.Occurred > row.Event {
			row.Event = ev.Occurred
		}
		if ev.At > row.Changed {
			row.Changed = ev.At
		}
		when[ev.Edition] = row
	}
	var out []TimeRow
	for _, h := range r.Hits {
		out = append(out, when[h.Edition])
	}
	return out
}

type TopicOrigin struct {
	Run     string `json:"run"`
	Hash    string `json:"sha256,omitempty"`
	Edition string `json:"edition"`
	Source  string `json:"source"`
	Lane    string `json:"lane"`
	Date    string `json:"date"`
}

type Phrase struct {
	Name      string        `json:"phrase,omitempty"`
	Previous  int           `json:"previous"`
	Current   int           `json:"current"`
	State     string        `json:"state,omitempty"`
	Candidate bool          `json:"candidate,omitempty"`
	Earlier   []TopicOrigin `json:"previous_examples,omitempty"`
	Examples  []TopicOrigin `json:"current_examples,omitempty"`
}
type AttentionReport struct {
	Version  string   `json:"version,omitempty"`
	Previous int      `json:"previous_eligible"`
	Current  int      `json:"current_eligible"`
	Samples  int      `json:"current_snapshots"`
	Prior    int      `json:"previous_snapshots"`
	Unknown  int      `json:"undated"`
	Boundary int      `json:"boundary_dates"`
	From     string   `json:"from,omitempty"`
	Through  string   `json:"through,omitempty"`
	Reason   string   `json:"reason,omitempty"`
	More     int      `json:"more_phrases"`
	Phrases  []Phrase `json:"phrases,omitempty"`
}

func observedAt(r Run) time.Time {
	if r.Tick != nil {
		return r.Tick.At
	}
	at, _ := time.Parse(time.RFC3339, r.Created)
	return at
}

// A scheduler may change the order of reads. Compare the same multiset of
// source, variant, page, connector and clock, never just the same result count.
func sameSample(older, newer Run) bool {
	if !older.Complete || !newer.Complete || older.Lineage != newer.Lineage || older.Question != newer.Question || older.Mode != newer.Mode || older.Recipe != newer.Recipe ||
		len(older.Sources) == 0 || len(older.Sources) != len(newer.Sources) ||
		(older.Tick == nil) != (newer.Tick == nil) || older.Tick != nil && (older.Tick.ID == "" || older.Tick.ID != newer.Tick.ID) ||
		older.Manual != nil || newer.Manual != nil || older.Context != nil || newer.Context != nil || older.Graph != nil || newer.Graph != nil {
		return false
	}
	type key struct {
		source, operation, route, connector, clock, loss string
		page                                             int
	}
	balance := map[key]int{}
	for i, list := range [][]Coverage{older.Sources, newer.Sources} {
		for _, c := range list {
			if !one(c.Status, "ok", "empty") || c.Preserved || c.Skipped != 0 || len(c.Frontier) > 0 {
				return false
			}
			k := key{c.Source, c.Operation, c.Route, c.Connector, c.Clock, c.Loss, c.Page}
			balance[k] += 1 - 2*i
		}
	}
	for _, n := range balance {
		if n != 0 {
			return false
		}
	}
	return true
}

var topics = map[string][]string{
	"shade":              {"shade", "shading", "gölge", "gölgeleme"},
	"canopy temperature": {"canopy temperature", "yaprak sıcaklığı", "bitki örtüsü sıcaklığı"},
	"measurement":        {"sensor", "measurement", "shielding", "sensör", "ölçüm"},
}

type phraseCounts struct {
	start, end                             time.Time
	groups                                 map[string]bool
	phrases                                map[string]map[string]int
	examples                               []TopicOrigin
	seen                                   map[[2]string]bool
	undated, boundary, samples, titleBytes int
	limited                                bool
}

func topicWindow(end time.Time) phraseCounts {
	end = end.UTC()
	return phraseCounts{
		start: end.AddDate(0, 0, -7), end: end, groups: map[string]bool{},
		phrases: map[string]map[string]int{}, seen: map[[2]string]bool{},
	}
}

func countTopics(r Run) phraseCounts {
	count := topicWindow(observedAt(r))
	count.read(r, nil)
	return count
}

// Newest observations come first. Count each title once, and never let ten
// replies, successive edits or a repeatedly returned news item add ten roots.
func (count *phraseCounts) read(r Run, removed map[[2]string]bool) {
	count.samples++
	for _, h := range r.Hits {
		if !one(h.Lane, "discussion", "news") || one(h.Source, "local", "neurips", "research_blog") || h.SelectedFile {
			continue
		}
		key := [2]string{h.Source, h.Native}
		if h.Native == "" {
			key[1] = h.Edition
		}
		if count.seen[key] || removed[key] {
			continue
		}
		count.titleBytes += len(h.Title)
		if len(count.seen) >= 4096 || count.titleBytes > 256*1024 {
			count.limited = true
			return
		}
		count.seen[key] = true
		if one(h.Status, "deleted", "revoked", "absent") {
			if removed != nil {
				removed[key] = true
			}
			continue
		}
		if at, err := time.Parse(time.RFC3339, h.Date); err == nil {
			if at.Before(count.start) || !at.Before(count.end) {
				continue
			}
		} else if day, err := time.Parse(time.DateOnly, h.Date); err == nil {
			// A whole UTC date is usable only when all of it lies in the
			// window. Never assign a publication time to a date-only item.
			next := day.AddDate(0, 0, 1)
			if !next.After(count.start) || !day.Before(count.end) {
				continue
			}
			if day.Before(count.start) || next.After(count.end) {
				count.boundary++
				continue
			}
		} else {
			count.undated++
			continue
		}
		group := h.Lane + "/" + h.Family
		if h.Lane == "news" {
			group = h.Lane + "/" + h.Source
		}
		count.groups[group] = true
		pos := len(count.examples)
		count.examples = append(count.examples, TopicOrigin{Run: r.ID, Edition: h.Edition, Source: h.Source, Lane: h.Lane, Date: h.Date, Hash: h.Hash})
		add := func(name string) {
			if count.phrases[name] == nil {
				count.phrases[name] = map[string]int{}
			}
			if _, ok := count.phrases[name][group]; !ok {
				count.phrases[name][group] = pos
			}
		}
		title := " " + titleKey(h.Title, h.Language) + " "
		for key, variants := range topics {
			for _, term := range variants {
				if strings.Contains(title, " "+term+" ") {
					add(key)
					break
				}
			}
		}
		words := strings.Fields(title)
		for i := 1; i < len(words); i++ {
			a, b := words[i-1], words[i]
			if len(a) < 4 || len(b) < 4 || len(a)+len(b) > 80 || one(a, "with", "from", "under", "this", "that", "için", "üzerine") || one(b, "with", "from", "under", "this", "that", "için", "üzerine") {
				continue
			}
			if _, exists := topics[a+" "+b]; !exists {
				add(a + " " + b)
			}
		}
	}
}

func (count *phraseCounts) contributors(name string) ([]string, []TopicOrigin) {
	var groups []string
	for group := range count.phrases[name] {
		groups = append(groups, group)
	}
	slices.Sort(groups)
	var examples []TopicOrigin
	for _, group := range groups[:min(6, len(groups))] {
		examples = append(examples, count.examples[count.phrases[name][group]])
	}
	return groups, examples
}

const trendGap = "Comparison suppressed. Coverage, routes, clocks or observation times differ, or the history has a gap."

// Read at most 14 snapshots through the rights-aware store. A missed daily
// step cannot substitute for a week. Compare only complete periods under the
// same calendar. Manual and weekly pairs must be exactly seven days apart.
func (s *Store) topicSamples(r Run) (phraseCounts, phraseCounts, string) {
	end := observedAt(r)
	current := topicWindow(end)
	previous := topicWindow(current.start)
	span := 1
	if r.Tick != nil {
		sub, e := s.readSubscription(r.Tick.ID)
		if e != nil || sub.Lineage != r.Lineage || !one(sub.Period, "daily", "weekly") {
			return countTopics(r), phraseCounts{}, trendGap
		}
		if sub.Period == "daily" {
			span = 7
		}
	}
	removed := map[[2]string]bool{}
	step := 7 * 24 * time.Hour / time.Duration(span)
	next := r
	for i := range 2 * span {
		if i > 0 {
			older, e := s.Run(next.Base)
			if e != nil || !sameSample(older, r) || observedAt(next).Sub(observedAt(older)) != step {
				if current.samples < span {
					current = countTopics(r)
				}
				reason := trendGap
				if span == 7 {
					reason = "Comparison suppressed. This calendar needs fourteen consecutive daily snapshots with complete, matching coverage."
				}
				return current, phraseCounts{}, reason
			}
			next = older
		}
		dest := &current
		if i >= span {
			dest = &previous
		}
		dest.read(next, removed)
		if dest.limited {
			return countTopics(r), phraseCounts{}, "Comparison suppressed. The window exceeds the title or item limit."
		}
	}
	return current, previous, ""
}

func (s *Store) attention(r Run) AttentionReport {
	current, prev, reason := s.topicSamples(r)
	report := AttentionReport{Version: "topics/2", From: current.start.Format(time.RFC3339), Through: current.end.Format(time.RFC3339),
		Reason: reason, Current: len(current.groups), Previous: len(prev.groups), Samples: current.samples, Prior: prev.samples, Unknown: current.undated, Boundary: current.boundary}
	if current.limited {
		report.Reason = "Comparison suppressed. This snapshot exceeds 4,096 items or 256 KiB of titles. Counts are partial."
	}
	var names []string
	for name, groups := range current.phrases {
		if _, known := topics[name]; known || len(groups) >= 2 {
			names = append(names, name)
		}
	}
	slices.SortFunc(names, func(a, b string) int {
		_, ka := topics[a]
		_, kb := topics[b]
		if ka != kb {
			if ka {
				return -1
			}
			return 1
		}
		if n := len(current.phrases[b]) - len(current.phrases[a]); n != 0 {
			return n
		}
		return strings.Compare(a, b)
	})
	report.More = max(0, len(names)-24)
	for _, name := range names[:min(len(names), 24)] {
		a, earlier := prev.contributors(name)
		b, examples := current.contributors(name)
		metric := Attention(a, b, report.Current, reason == "" && !current.limited)
		_, known := topics[name]
		report.Phrases = append(report.Phrases, Phrase{Name: name, Previous: metric.Previous, Current: metric.Current,
			State: metric.State, Candidate: !known, Earlier: earlier, Examples: examples})
	}
	return report
}
