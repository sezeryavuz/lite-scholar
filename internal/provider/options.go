// SPDX-License-Identifier: Apache-2.0
package provider

import (
	"regexp"
	"slices"
	"time"

	"github.com/sezeryavuz/lite-scholar/internal/library"
	"github.com/sezeryavuz/lite-scholar/internal/policy"
)

// SourceOptions has no dispatch handle. The boundary accepts only a structural
// description from the library. It never constructs a URL from saved values.
type SourceOptions struct {
	Version   string         `json:"version,omitempty"`
	Revision  int            `json:"revision,omitempty"`
	External  int            `json:"external_requests"`
	Payable   int            `json:"payable_usd"`
	Cache     bool           `json:"cache"`
	Deadline  int            `json:"deadline_seconds,omitempty"`
	Available int            `json:"attempts_available"`
	Bytes     int            `json:"bytes_available"`
	Units     int            `json:"included_units_available"`
	Reset     string         `json:"reset,omitempty"`
	Local     []string       `json:"local_filters,omitempty"`
	Sources   []SourceOption `json:"sources,omitempty"`
}
type SourceOption struct {
	Source    string           `json:"source,omitempty"`
	Host      string           `json:"host,omitempty"`
	Access    string           `json:"access,omitempty"`
	Operation string           `json:"operation,omitempty"`
	Mapper    string           `json:"mapper,omitempty"`
	Purpose   string           `json:"purpose,omitempty"`
	Lane      string           `json:"lane,omitempty"`
	Clock     string           `json:"clock,omitempty"`
	Paging    string           `json:"paging,omitempty"`
	Condition string           `json:"condition,omitempty"`
	Excluded  string           `json:"excluded,omitempty"`
	Default   bool             `json:"suggested"`
	Costs     *policy.Forecast `json:"forecast,omitempty"`
	Units     int              `json:"units_per_request"`
	Shapes    []RequestShape   `json:"shapes,omitempty"`
}
type RequestShape struct {
	Variant  int      `json:"variant,omitempty"`
	Language string   `json:"language,omitempty"`
	Query    string   `json:"structure,omitempty"`
	Fields   []string `json:"field_names,omitempty"`
	Date     string   `json:"date_basis,omitempty"`
	Loss     []string `json:"loss,omitempty"`
}

func sourceRole(p Profile) (lane, purpose, paging string) {
	switch p.ID {
	case "openalex":
		return "research", "Works across fields and DOI resolution", "numbered pages"
	case "crossref":
		return "research", "DOI deposits and publisher metadata", "cursor"
	case "trdizin":
		return "research", "Turkish national journal index", "numbered pages"
	case "arxiv":
		return "research", "Computing and quantitative preprints", "offset"
	case "pubmed":
		return "research", "Biomedical article identifiers, summaries need a separate operation", "offset"
	case "europepmc":
		return "research", "Life sciences and preprints", "cursor"
	case "datacite":
		return "research", "Findable datasets and other research outputs", "numbered pages or bounded cursor"
	case "zenodo":
		return "research", "Deposited datasets and software", "numbered pages"
	case "openaire":
		return "research", "Repository research outputs", "numbered pages or bounded cursor"
	case "hn_search":
		return "discussion", "Topic leads in public discussion", "two pages per story or comment query"
	case "discourse_demo":
		return "discussion", "Fictional public forum · IDs and links only", "current feed"
	case "stack":
		return "discussion", "Stack Overflow questions · technical community leads", "numbered pages · 50 each, four-page cap"
	case "pmc_id":
		return "research", "Map a DOI to a versioned identifier", "single lookup"
	case "unpaywall":
		return "research", "Find public locations for a DOI without fetching copies", "single lookup"
	case "tubitak":
		return "research", "Recent Turkish journal entries", "current feed"
	case "mit", "trt", "nasa", "w3c":
		return "news", "Recent dated announcements", "current feed"
	}
	return "", "", ""
}

// VariantShape.Abstract constructs fixed ordinal labels only. Tagging those
// symbols cannot insert a user term, a provider field or a credential.
var comparisonTerm = regexp.MustCompile(`term[0-9]+|"phrase[0-9]+"`)

func describeBiomedical(q *Query, shape *RequestShape, v library.VariantShape, publication bool) {
	tag := map[string]string{"title": "ti", "author": "au"}[v.Field]
	if tag == "" {
		tag = "tiab"
		if v.Field != "" {
			shape.Loss = append(shape.Loss, "recheck "+v.Field+" locally · title and abstract only")
		}
	}
	q.Terms = comparisonTerm.ReplaceAllString(q.Terms, "$0["+tag+"]")
	shape.Query = q.Terms
	if publication {
		q.Clock = "publication"
		shape.Date = "publication · inclusive days [dp]"
	}
	shape.Loss = append(shape.Loss, "review translation and MeSH separately · each selected page needs another approved request for up to 50 summaries")
}

func optionsFor(p Profile, s library.SearchShape, at time.Time) (o SourceOption, request policy.Request) {
	o = SourceOption{Source: p.ID, Host: p.Host, Access: p.Access, Clock: p.Clock, Condition: p.Condition}
	o.Lane, o.Purpose, o.Paging = sourceRole(p)
	d, _ := Describe(p.ID, at)
	o.Mapper = d.Mapper
	if o.Lane == "" {
		o.Excluded = "separate operation or unsupported source"
		if len(d.Operations) > 0 && !d.Operations[0].Fixture {
			o.Excluded = d.Operations[0].State + " · " + d.Operations[0].Reason
		}
		return
	}
	if s.Focus == "research" && o.Lane != "research" || s.Focus == "developments" && o.Lane == "research" {
		o.Excluded = "outside the selected evidence lanes"
		return
	}
	candidates := s.Variants
	switch {
	case s.Mode == "literal":
		o.Excluded = "literal UTF-8 matching stays local"
		return
	case s.Mode == "identifier":
		if s.Identifier != "DOI" {
			o.Excluded = "local or source-specific identifier · no text substitution"
			return
		}
		switch p.ID {
		case "openalex", "crossref", "datacite", "pmc_id", "trdizin", "openaire":
			o.Operation = "resolve"
		case "unpaywall":
			o.Operation = "locate"
		default:
			o.Excluded = "direct DOI lookup unavailable"
			return
		}
		candidates = []library.VariantShape{{}}
		o.Paging = "single lookup"
		o.Default = p.ID == "openalex" || p.ID == "crossref"
	case p.feed():
		o.Operation = "feed"
		candidates = []library.VariantShape{{}}
		o.Default = p.ID == "trt" && s.Turkish || p.ID == "nasa" || p.ID == "mit"
	case !slices.Contains(p.Ops, "search"):
		o.Excluded = "requires an exact reviewed identifier"
		return
	default:
		o.Operation = "search"
		o.Default = p.ID == "openalex" || p.ID == "crossref" || p.ID == "trdizin" && s.Turkish || p.ID == "hn_search"
	}
	for _, operation := range d.Operations {
		if operation.Name == o.Operation && !operation.Fixture {
			o.Excluded = operation.Reason
			return
		}
	}
	for _, v := range candidates {
		q := Query{Provider: p.ID, Op: o.Operation}
		shape := RequestShape{Variant: v.Number, Language: v.Language}
		switch o.Operation {
		case "resolve", "locate":
			q.ID = "10.0000/record"
			shape.Query = "DOI only"
			shape.Fields = []string{"DOI"}
		case "feed":
			shape.Query = "fixed feed · no terms"
		case "search":
			if v.TooLong {
				o.Excluded = "simplify this variant before translating"
				return
			}
			q.Language = v.Language
			boolean := p.ID == "openalex" || p.ID == "arxiv" || p.ID == "pubmed" || p.ID == "europepmc" || p.ID == "datacite" || p.ID == "zenodo"
			q.Terms = v.Abstract(boolean)
			if p.ID == "crossref" && v.Field == "title" {
				q.Tag = "title"
			}
			if p.ID == "openalex" && (v.Field == "abstract" || v.Field == "title") {
				q.Tag = "title_abstract"
				shape.Loss = append(shape.Loss, "recheck "+v.Field+" locally · title and abstract searched together")
			}
			if p.ID == "arxiv" {
				q.Tag = map[string]string{"title": "ti", "abstract": "abs", "author": "au"}[v.Field]
			}
			shape.Query = q.Terms
			if p.ID == "pubmed" {
				describeBiomedical(&q, &shape, v, s.PublicationDays)
			} else if p.ID == "europepmc" {
				q.Terms = literatureShape(v)
				shape.Query = q.Terms
				if v.Field != "" && v.Field != "title" && v.Field != "abstract" {
					shape.Loss = append(shape.Loss, "recheck "+v.Field+" locally · title and abstract only")
				}
				if s.PublicationDays {
					q.Clock = "publication"
					shape.Date = "first publication · reported days"
				}
			} else if p.ID == "datacite" || p.ID == "zenodo" {
				if v.Field == "title" {
					field := "titles.title"
					if p.ID == "zenodo" {
						field = "title"
					}
					q.Terms = field + ":(" + q.Terms + ")"
					shape.Query = q.Terms
				} else if v.Field != "" {
					shape.Loss = append(shape.Loss, "recheck "+v.Field+" locally · broader metadata fields")
				}
				if s.PublicationDays {
					q.Clock = "publication"
					shape.Date = "publication · inclusive days"
					if p.ID == "datacite" {
						shape.Date = "publication · inclusive years"
					}
				}
			} else if v.Field != "" && q.Tag == "" {
				shape.Loss = append(shape.Loss, "recheck "+v.Field+" locally · broader provider field")
			}
			if v.Exclude > 0 {
				shape.Loss = append(shape.Loss, "omissions stay local")
			}
			if !boolean {
				shape.Loss = append(shape.Loss, "approximate terms · phrase and Boolean behavior can change")
			}
			if p.ID == "hn_search" {
				q.Tag = "story"
			}
			if s.PublicationDays && (p.ID == "openalex" || p.ID == "crossref") {
				shape.Date = "publication · inclusive days"
			}
			if s.PublicationDays && (p.ID == "trdizin" || p.ID == "openaire") {
				shape.Date = "publication · inclusive years"
			}
			if s.EventDays && p.ID == "stack" {
				q.Clock = "creation"
				shape.Date = "creation · UTC days"
			}
			if s.EventDays && p.ID == "hn_search" {
				shape.Date = "creation · UTC days"
			}
			// Fixed witness values let the same adapter validate the field names.
			if shape.Date != "" {
				q.From, q.To = "2000-01-01", "2000-01-02"
			}
		}
		if s.HasDate && shape.Date == "" {
			shape.Loss = append(shape.Loss, "date range stays local · source clock or precision can differ")
		}
		t, err := Translate(q)
		if err != nil {
			o.Excluded = "mapping or request size needs review"
			return
		}
		if p.ID == "arxiv" {
			shape.Query = t.Parameters.Get("search_query")
		}
		if t.Loss != "" {
			shape.Loss = append(shape.Loss, t.Loss)
		}
		for k := range t.Parameters {
			shape.Fields = append(shape.Fields, k)
		}
		if p.Access == "contact" {
			shape.Fields = append(shape.Fields, "contact (identification)")
		}
		slices.Sort(shape.Fields)
		o.Units = t.Credits
		request = t.Admission(Grant{Manual: true, Limits: policy.Default()})
		if p.ID == "hn_search" {
			tag := shape.Query
			shape.Query = tag + " · stories"
			o.Shapes = append(o.Shapes, shape)
			q.Tag = "comment"
			if _, err = Translate(q); err != nil {
				o.Excluded = "comment mapping unavailable"
				return
			}
			shape.Query = tag + " · comments"
		}
		o.Shapes = append(o.Shapes, shape)
	}
	if len(o.Shapes) == 0 {
		o.Excluded = "no eligible operation"
	}
	return
}

func CompareSources(s library.SearchShape, ledger *policy.Ledger, at time.Time) (SourceOptions, error) {
	out := SourceOptions{Version: "source-review/1", Local: s.Local, Deadline: 60}
	requests := []policy.Request{}
	var order []int
	for _, p := range Profiles() {
		o, r := optionsFor(p, s, at)
		if o.Excluded == "" {
			order = append(order, len(out.Sources))
			requests = append(requests, r)
		} else {
			o.Shapes = nil
			o.Default = false
		}
		out.Sources = append(out.Sources, o)
	}
	status, windows, e := ledger.Quote(requests)
	if e != nil {
		return SourceOptions{}, e
	}
	out.Available = min(status.Limits.Attempts, status.Remaining.Daily)
	out.Bytes = min(status.Limits.Bytes, status.Remaining.DailyBytes)
	out.Units = status.Remaining.Credits
	out.Reset = status.Reset
	for i, index := range order {
		o := &out.Sources[index]
		o.Costs = &windows[i]
		if windows[i].Starts == 0 && windows[i].Stop == "source disabled" {
			o.Default = false
		}
	}
	return out, nil
}
