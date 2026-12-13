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

type Phrase struct {
	Name      string `json:"phrase,omitempty"`
	Previous  int    `json:"previous"`
	Current   int    `json:"current"`
	State     string `json:"state,omitempty"`
	Candidate bool   `json:"candidate,omitempty"`
}
type AttentionReport struct {
	Version  string   `json:"version,omitempty"`
	Previous int      `json:"previous_eligible"`
	Current  int      `json:"current_eligible"`
	Unknown  int      `json:"undated"`
	From     string   `json:"from,omitempty"`
	Through  string   `json:"through,omitempty"`
	Reason   string   `json:"reason,omitempty"`
	Phrases  []Phrase `json:"phrases,omitempty"`
}

func observedAt(r Run) time.Time {
	if r.Tick != nil {
		return r.Tick.At
	}
	at, _ := time.Parse(time.RFC3339, r.Created)
	return at
}
func comparable(a, b Run) bool {
	if !a.Complete || !b.Complete || a.Lineage != b.Lineage || a.Mode != b.Mode || len(a.Sources) != len(b.Sources) {
		return false
	}
	if observedAt(b).Sub(observedAt(a)) != 7*24*time.Hour {
		return false
	}
	for i, old := range a.Sources {
		n := b.Sources[i]
		if n.Source != old.Source || n.Operation != old.Operation || n.Route != old.Route || n.Connector != old.Connector || n.Page != old.Page || n.Clock != old.Clock {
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
	groups  map[string]bool
	phrases map[string]map[string]bool
	undated int
}

// Count a story and its replies once. A dated news origin can likewise
// contribute at most one observation per phrase and window.
func countTopics(r Run) phraseCounts {
	count := phraseCounts{groups: map[string]bool{}, phrases: map[string]map[string]bool{}}
	end := observedAt(r)
	start := end.AddDate(0, 0, -7)
	for _, h := range r.Hits {
		if !one(h.Lane, "discussion", "news") || h.Status == "deleted" || one(h.Source, "local", "neurips", "research_blog") || h.SelectedFile {
			continue
		}
		eligible := false
		if at, err := time.Parse(time.RFC3339, h.Date); err == nil {
			eligible = !at.Before(start) && at.Before(end)
		} else if _, err := time.Parse(time.DateOnly, h.Date); err == nil {
			// Use only complete days. Keep the publication precision unchanged.
			eligible = h.Date > start.Format(time.DateOnly) && h.Date < end.Format(time.DateOnly)
		} else {
			count.undated++
			continue
		}
		if !eligible {
			continue
		}
		group := h.Lane + "/" + h.Family
		if h.Lane == "news" {
			group = h.Lane + "/" + h.Source
		}
		count.groups[group] = true
		add := func(key string) {
			if count.phrases[key] == nil {
				count.phrases[key] = map[string]bool{}
			}
			count.phrases[key][group] = true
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
	return count
}

func (s *Store) attention(r Run) AttentionReport {
	end := observedAt(r)
	report := AttentionReport{Version: "topics/1", From: end.AddDate(0, 0, -7).UTC().Format(time.RFC3339), Through: end.UTC().Format(time.RFC3339)}
	base, e := s.Run(r.Base)
	ok := e == nil && comparable(base, r)
	if !ok {
		report.Reason = "Different or incomplete coverage, language, sampling or observation windows. Comparison suppressed."
	}
	prev, current := countTopics(base), countTopics(r)
	report.Previous = len(prev.groups)
	report.Current = len(current.groups)
	report.Unknown = current.undated
	var names []string
	for name, groups := range current.phrases {
		_, known := topics[name]
		if known || len(groups) >= 2 {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	for _, name := range names {
		if len(report.Phrases) == 24 {
			break
		}
		var a, b []string
		for id := range prev.phrases[name] {
			a = append(a, id)
		}
		for id := range current.phrases[name] {
			b = append(b, id)
		}
		metric := Attention(a, b, report.Current, ok)
		_, known := topics[name]
		report.Phrases = append(report.Phrases, Phrase{name, metric.Previous, metric.Current, metric.State, !known})
	}
	return report
}
