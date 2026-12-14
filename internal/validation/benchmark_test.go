package validation

import (
	"encoding/json"
	"fmt"
	"github.com/sezeryavuz/lite-scholar/internal/library"
	"os"
	"slices"
	"strings"
	"testing"
)

type fact struct {
	Family, Title, Abstract, Lang, Date, ID, Edition, Study string
	Origins                                                 []string
	Day                                                     int
}
type prompt struct {
	ID, Original, Split, Rule string
	Variants                  [][][]string
}
type transition struct {
	ID, Kind                     string
	Day, Available, Lag, Overlap int
}
type dataset struct {
	Field, Watch, Roots []fact
	Questions           []prompt
	Comments, Artifacts []json.RawMessage
	States              []struct {
		Cutoff, Etag      string
		Failed, Truncated bool
	}
	Events    []transition
	NonEvents []transition `json:"non_events"`
}
type labels struct{ Research, Discussion []string }

func load(t *testing.T) (data dataset, gold map[string]labels) {
	t.Helper()
	check := func(path, digest string, v any) {
		b, e := os.ReadFile("../../testdata/bench/" + path + ".json")
		if e != nil || library.Hash(b) != digest || json.Unmarshal(b, v) != nil {
			t.Fatal("holdout changed", path)
		}
	}
	check("corpus", "cb526da878c221e07fc1f494d8e70fe3968a42b96291b3fb9f104277e3df1515", &data)
	check("judgments", "faf1cf2c5d5a8ed1d90763fcd6b38fdf7141a1138219979e6462e59cd18d09d2", &gold)
	if len(data.Field) != 152 || len(data.Questions) != 18 || len(data.Watch) != 360 || len(data.Roots) != 120 || len(data.Comments) != 240 || len(data.Artifacts) != 24 || len(data.Events) != 120 || len(data.NonEvents) != 240 || len(data.States) != 14 {
		t.Fatal("fixture dimensions")
	}
	return
}
func db(t *testing.T) *library.Store {
	dir := t.TempDir()
	os.Chmod(dir, 0700)
	s, e := library.Open(dir, false)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(s.Close)
	return s
}

type scores struct {
	Count, P10, R20, Denominator int
	Worst                        float64
}

func (s *scores) add(hits []library.Hit, labels []string) (int, int) {
	seen := map[string]bool{}
	a, b := 0, 0
	for _, h := range hits {
		if seen[h.Family] {
			continue
		}
		seen[h.Family] = true
		if len(seen) > 20 {
			break
		}
		if slices.Contains(labels, h.Family) {
			b++
			if len(seen) <= 10 {
				a++
			}
		}
	}
	if s.Count == 0 {
		s.Worst = 1
	}
	s.Count++
	s.P10 += a
	s.R20 += b
	s.Denominator += len(labels)
	s.Worst = min(s.Worst, float64(b)/float64(len(labels)))
	return a, b
}
func TestRetrieval(t *testing.T) {
	d, gold := load(t)
	for _, name := range []string{"FieldCheck", "Watch", "discussion"} {
		t.Run(name, func(t *testing.T) {
			st := db(t)
			var docs []fact
			docs = d.Field
			if name == "Watch" {
				docs = nil
				for i, v := range d.Watch {
					if i%60 < 40 {
						docs = append(docs, v)
					}
				}
			} else if name == "discussion" {
				docs = d.Roots
			}
			index := map[string]fact{}
			var records []library.Input
			for _, r := range docs {
				index[r.ID] = r
				kind := "article"
				if name == "discussion" {
					kind = "story"
				}
				records = append(records, library.Input{Meta: library.Edition{ID: r.ID, Work: r.Family, Study: r.Study, Title: r.Title, Native: r.ID, Kind: kind, Date: r.Date, Source: "fixture", Abstract: r.Abstract, Version: r.Edition, Language: r.Lang, Rights: library.ExampleRights()}})
			}
			rows, e := st.Import(records)
			if e != nil {
				t.Fatal(e)
			}
			var count int
			st.DB.QueryRow("select count(*) from edition").Scan(&count)
			if name == "FieldCheck" {
				if count != 132 {
					t.Fatal("false merge or missed duplicate")
				}
				for i := 0; i < 20; i++ {
					if rows[i*5].ID != rows[132+i].ID {
						t.Fatal("missed pair")
					}
				}
				t.Log("raw duplicates 20/152 · missed 0/20 · false merges 0")
			}
			metrics := map[string]*scores{}
			for _, q := range d.Questions {
				if q.Split != "evaluation" {
					continue
				}
				lang := strings.Split(q.ID, "-")[1]
				judged := gold[q.ID].Research
				if name == "discussion" {
					judged = gold[q.ID].Discussion
				}
				if len(judged) != 10 {
					t.Fatal(q.ID)
				}
				plan := library.Question{Original: q.Original, Mode: "ranked", Language: lang}
				for i, l := range []string{"en", "tr"} {
					plan.Variants = append(plan.Variants, library.Variant{Concepts: q.Variants[i], Language: l})
				}
				hits, e := st.Search(plan, 600)
				if e != nil {
					t.Fatal(e)
				}
				lists := map[string][]library.Hit{}
				origins := map[string]bool{}
				langs := map[string]bool{}
				units := map[string]bool{}
				for _, h := range hits {
					if !slices.Contains(judged, h.Family) {
						continue
					}
					for _, source := range index[h.Edition].Origins {
						origins[source] = true
					}
					langs[h.Language] = true
					units[h.Study] = true
				}
				if len(langs) != 2 || len(origins) < 2 {
					t.Error("diversity", q.ID, len(langs), len(origins))
				}
				for _, h := range hits {
					for _, source := range index[h.Edition].Origins {
						lists[source] = append(lists[source], h)
					}
				}
				if name == "Watch" {
					seen := map[string]bool{}
					for _, source := range []string{"broad", "mirror", "regional", "specialist"} {
						fresh, absolute, unique := 0, 0, 0
						for _, h := range lists[source] {
							if !slices.Contains(judged, h.Family) {
								continue
							}
							absolute++
							if len(index[h.Edition].Origins) == 1 {
								unique++
							}
							if !seen[h.Family] {
								fresh++
								seen[h.Family] = true
							}
						}
						if source == "mirror" && fresh != 0 || source == "broad" && absolute != 8 {
							t.Error(source, fresh, absolute)
						}
						if q.ID == "1-en" {
							t.Logf("%s · relevant %d · unique %d · added %d · added per ten single-page attempts %d", source, absolute, unique, fresh, 10*fresh)
						}
					}
					if len(seen) != 10 {
						t.Error("regional misses", q.ID)
					}
				}
				independent := map[string][]library.Hit{}
				for source, results := range lists {
					if source != "mirror" {
						independent[source] = results
					}
				}
				single := plan
				idx := 0
				if lang == "tr" {
					idx = 1
				}
				single.Variants = plan.Variants[idx : idx+1]
				native, err := st.Search(single, 600)
				if err != nil {
					t.Fatal(err)
				}
				modes := map[string][]library.Hit{"BM25": hits, "fusion": library.Fuse(independent), "monolingual": native}
				if name == "Watch" {
					modes["outage"] = lists["broad"]
					for k, v := range lists {
						modes[k] = v
					}
				}
				for mode, list := range modes {
					key := mode + "-" + lang
					if metrics[key] == nil {
						metrics[key] = &scores{}
					}
					a, b := metrics[key].add(list, judged)
					traceRanking(t, q.ID, mode, list, a, b)
					if mode == "fusion" {
						t.Logf("%s P@10 %d/10 R@20 %d/10 · study units %d", q.ID, a, b, len(units))
					}
				}
			}
			keys := []string{}
			for k := range metrics {
				keys = append(keys, k)
			}
			slices.Sort(keys)
			for _, key := range keys {
				s := metrics[key]
				p, r := float64(s.P10)/float64(10*s.Count), float64(s.R20)/float64(s.Denominator)
				t.Logf("%s P@10 %.3f (%d/%d) R@20 %.3f (%d/%d) worst %.3f", key, p, s.P10, 10*s.Count, r, s.R20, s.Denominator, s.Worst)
				floorP, floorR := .70, .90
				if name == "discussion" {
					floorP, floorR = .60, .80
				}
				if (strings.HasPrefix(key, "fusion") || strings.HasPrefix(key, "BM25")) && (p < floorP || r < floorR || s.Worst < .70) {
					t.Error(fmt.Sprintf("threshold miss %s", key))
				}
			}
		})
	}
}
