// Package provider contains closed, static request templates. No adapter dials a host.
package provider

import (
	_ "embed"
	"fmt"
	"github.com/sezeryavuz/lite-scholar/internal/library"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

//go:embed profiles.tsv
var registry string

const Version = "connector/1.0"

func mapper(id string) string {
	switch id {
	case "arxiv":
		return id + "/4"
	case "datacite", "doaj", "pubmed", "trdizin", "europepmc", "unpaywall":
		return id + "/3"
	case "openalex", "pmc", "pmc_id", "opencitations", "github", "stack", "openml", "openaire", "zenodo":
		return id + "/2"
	}
	return id + "/1"
}

type Profile struct {
	ID          string   `json:"id,omitempty"`
	Host        string   `json:"host,omitempty"`
	Path        string   `json:"path,omitempty"`
	Ops         []string `json:"operations,omitempty"`
	Access      string   `json:"access,omitempty"`
	Retention   string   `json:"retention,omitempty"`
	Fields      string   `json:"fields,omitempty"`
	Clock       string   `json:"clock,omitempty"`
	Ceiling     string   `json:"ceiling,omitempty"`
	Fallback    string   `json:"fallback,omitempty"`
	Evidence    string   `json:"evidence,omitempty"`
	Condition   string   `json:"condition,omitempty"`
	Review      string   `json:"review,omitempty"`
	Expires     string   `json:"expires,omitempty"`
	Reviewer    string   `json:"reviewer,omitempty"`
	Attribution string   `json:"attribution,omitempty"`
	Effective   string   `json:"effective,omitempty"`
	Live        bool     `json:"live"`
}

func Profiles() []Profile {
	var out []Profile
	for _, row := range strings.Split(strings.TrimSpace(registry), "\n")[1:] {
		v := strings.Split(row, "\t")
		if len(v) != 12 {
			panic("invalid profile")
		}
		out = append(out, Profile{v[0], v[1], v[2], strings.Fields(v[3]), v[4], v[5], v[6], v[7], v[8], v[9], v[10], v[11], "2026-12-13", "2027-03-13", "independent review pending", v[0] + " · preserve origin and applicable item credit", "off · simulator only", false})
	}
	return out
}
func Lookup(id string) (Profile, bool) {
	for _, p := range Profiles() {
		if p.ID == id {
			return p, true
		}
	}
	return Profile{}, false
}

type Query struct {
	RecordLanguage string `json:"record_language,omitempty"`
	Clock          string `json:"clock,omitempty"`
	Provider       string `json:"provider,omitempty"`
	Op             string `json:"operation,omitempty"`
	Terms          string `json:"terms,omitempty"`
	ID             string `json:"id,omitempty"`
	From           string `json:"from,omitempty"`
	To             string `json:"to,omitempty"`
	Page           int    `json:"page,omitempty"`
	Cursor         string `json:"cursor,omitempty"`
	Tag            string `json:"tag,omitempty"`
	Language       string `json:"language,omitempty"`
}
type Template struct {
	Mapper     string        `json:"mapper,omitempty"`
	Query      Query         `json:"query,omitempty"`
	Host       string        `json:"host,omitempty"`
	Path       string        `json:"path,omitempty"`
	Parameters url.Values    `json:"parameters,omitempty"`
	Loss       string        `json:"loss,omitempty"`
	Cadence    time.Duration `json:"interval_ns,omitempty"`
	Cap        int           `json:"cap,omitempty"`
	MaxBytes   int           `json:"maximum_bytes,omitempty"`
	Credits    int           `json:"credits"`
	File       bool          `json:"file,omitempty"`
}

func (t Template) URL() string {
	u := url.URL{Scheme: "https", Host: t.Host, Path: t.Path, RawQuery: t.Parameters.Encode()}
	return u.String()
}

var number = regexp.MustCompile(`^[1-9][0-9]{0,15}$`)
var pmcID = regexp.MustCompile(`^PMC[1-9][0-9]{0,11}\.[1-9][0-9]{0,8}$`)
var work = regexp.MustCompile(`^W[1-9][0-9]{0,15}$`)
var repo = regexp.MustCompile(`^[a-zA-Z0-9_-]+/[a-zA-Z0-9_-]+$`)

func supportsClock(q Query) bool {
	switch q.Provider {
	case "crossref":
		return q.Op == "search" && (q.Clock == "index" || q.Clock == "older")
	case "openalex":
		return q.Op == "search" && (q.Clock == "publication" || q.Clock == "older")
	case "hn_search":
		return q.Op == "newest" && q.Clock == "creation"
	case "europepmc":
		return q.Op == "search" && (q.Clock == "first_index" || q.Clock == "publication")
	case "pubmed":
		return q.Op == "search" && (q.Clock == "entry" || q.Clock == "publication" || q.Clock == "modification")
	case "doaj":
		return q.Op == "pages" && q.Clock == "datestamp"
	}
	return false
}

func Translate(q Query) (Template, error) {
	p, ok := Lookup(q.Provider)
	t := Template{Mapper: mapper(p.ID), Query: q, Host: p.Host, Path: p.Path, Parameters: url.Values{}}
	if !ok || !slices.Contains(p.Ops, q.Op) || p.Retention == "blocked" || p.Host == "manual" || p.Host == "local" {
		return t, library.Denied
	}
	limits := limitsFor(p, q.Op)
	t.Cadence = time.Duration(limits.Cadence) * time.Millisecond
	t.Cap, t.Credits, t.File, t.MaxBytes = limits.Cap, limits.Credits, limits.File, limits.Decoded
	if q.RecordLanguage != "" && q.Provider != "trdizin" {
		return t, library.Invalid
	}
	if q.Clock != "" && (q.From == "" || q.To == "" || !supportsClock(q)) {
		return t, library.Invalid
	}
	maxID := 256
	if p.ID == "pubmed" && q.Op == "resolve" {
		maxID = 50*17 - 1
	}
	if len(q.Terms) > 512 || len(strings.Fields(q.Terms)) > 32 || q.Page < 0 || q.Page >= 4 || len(q.Cursor) > 2048 || len(q.ID) > maxID || strings.ContainsAny(q.ID+q.Terms+q.Cursor, "\r\n\x00") || strings.Contains(q.ID, "..") {
		return t, library.Invalid
	}
	if p.feed() && (q.From != "" || q.To != "" || q.ID != "" || q.Terms != "") {
		return t, library.Denied
	}
	cursorRoute := q.Op == "search" && (p.ID == "crossref" || p.ID == "crossref_polite" || p.ID == "europepmc") || p.ID == "doaj" && q.Op == "pages"
	if q.Cursor != "" && (!cursorRoute || !safeToken(q.Cursor)) || q.Page > 0 && cursorRoute && q.Cursor == "" {
		return t, library.Invalid
	}
	if q.Page > 0 && (q.Op == "resolve" || q.Op == "locate" || q.Op == "jats" || q.Op == "pdf" || q.Op == "item" || q.Op == "recent") {
		return t, library.Invalid
	}
	if (q.Op == "search" || q.Op == "newest") && strings.TrimSpace(q.Terms) == "" {
		return t, library.Invalid
	}
	v := t.Parameters
	put := v.Set
	page := strconv.Itoa(q.Page + 1)
	id := q.ID
	if q.From != "" || q.To != "" {
		if _, e := time.Parse(time.DateOnly, q.From); e != nil {
			return t, library.Invalid
		}
		if _, e := time.Parse(time.DateOnly, q.To); e != nil || q.To < q.From {
			return t, library.Invalid
		}
		t.Loss = "apply exact date interval locally"
	}
	switch p.ID {
	case "openalex":
		switch q.Op {
		case "search":
			put("search", q.Terms)
			put("per_page", "50")
			put("page", page)
			if q.From != "" {
				put("filter", "from_publication_date:"+q.From+",to_publication_date:"+q.To)
				t.Loss = ""
			}
		case "incoming":
			if !work.MatchString(id) {
				return t, library.Invalid
			}
			put("filter", "cites:"+id)
			put("per_page", "10")
			put("page", page)
		default:
			if work.MatchString(id) {
				t.Path += "/" + id
			} else if doi := library.DOI(id); doi != "" {
				t.Path += "/https://doi.org/" + doi
			} else {
				return t, library.Invalid
			}
		}
	case "crossref", "crossref_polite":
		if q.Op == "search" {
			put("query.bibliographic", q.Terms)
			put("rows", "50")
			t.Loss = "bibliographic approximation · review Boolean and field loss"
			if q.From != "" {
				if q.Clock == "index" {
					put("filter", "from-index-date:"+q.From+",until-index-date:"+q.To)
				} else {
					put("filter", "from-pub-date:"+q.From+",until-pub-date:"+q.To)
				}
			}
			if q.Cursor != "" {
				put("cursor", q.Cursor)
			} else {
				put("cursor", "*")
			}
		} else {
			doi := library.DOI(id)
			if doi == "" {
				return t, library.Invalid
			}
			t.Path += "/" + doi
		}
	case "pmc_id":
		if doi := library.DOI(id); doi != "" {
			id = doi
		} else if !number.MatchString(id) && !pmcID.MatchString(id) && !pmcBase.MatchString(id) && !manuscriptID.MatchString(id) {
			return t, library.Invalid
		}
		put("ids", id)
		put("format", "json")
		put("versions", "yes")
		put("tool", "LiteScholar")
	case "pmc", "pmc_cloud":
		if !pmcID.MatchString(id) {
			return t, library.Invalid
		}
		if q.Op == "jats" {
			put("verb", "GetRecord")
			put("metadataPrefix", "pmc")
			put("identifier", "oai:pubmedcentral.nih.gov:"+strings.Split(id[3:], ".")[0])
			t.Loss = "recheck version in response"
		} else {
			suffix := ".json"
			if q.Op == "pdf" {
				suffix = ".pdf"
			}
			t.Path = "/" + id + "/" + id + suffix
		}
	case "hn_search":
		if q.Page >= 2 || q.Tag != "story" && q.Tag != "comment" {
			return t, library.Invalid
		}
		if q.Op == "newest" {
			t.Path += "_by_date"
		}
		put("query", q.Terms)
		put("tags", q.Tag)
		put("hitsPerPage", "25")
		put("page", strconv.Itoa(q.Page))
		if q.From != "" {
			a, _ := time.Parse(time.DateOnly, q.From)
			b, _ := time.Parse(time.DateOnly, q.To)
			put("numericFilters", fmt.Sprintf("created_at_i>=%d,created_at_i<%d", a.Unix(), b.AddDate(0, 0, 1).Unix()))
		}
	case "hn_official":
		if q.Op == "recent" {
			t.Path += "newstories.json"
		} else {
			if !number.MatchString(id) {
				return t, library.Invalid
			}
			t.Path += "item/" + id + ".json"
		}
	case "arxiv":
		if q.Op == "resolve" {
			if _, _, ok := preprintID(id); !ok {
				return t, library.Invalid
			}
			put("id_list", id)
		} else {
			expr, e := arxivExpression(q.Terms, q.Tag)
			if e != nil {
				return t, e
			}
			put("search_query", expr)
		}
		put("start", strconv.Itoa(50*q.Page))
		put("max_results", "50")
		put("sortBy", "lastUpdatedDate")
		put("sortOrder", "descending")
	case "pubmed":
		if err := pubmedRequest(&t); err != nil {
			return t, err
		}
	case "trdizin":
		if e := nationalRequest(&t); e != nil {
			return t, e
		}
	case "datacite":
		if q.Op == "resolve" {
			if library.DOI(id) == "" {
				return t, library.Invalid
			}
			t.Path += "/" + library.DOI(id)
		} else {
			put("query", q.Terms)
			put("sort", "-updated")
			put("page[size]", "50")
			put("page[number]", page)
		}
	case "zenodo":
		if q.Op == "resolve" {
			if !number.MatchString(id) {
				return t, library.Invalid
			}
			t.Path += "/" + id
		} else {
			put("q", q.Terms)
			put("all_versions", "true")
			put("size", "25")
			put("page", page)
		}
	case "europepmc":
		if e := literatureRequest(&t); e != nil {
			return t, e
		}
	case "unpaywall":
		t.Loss = "transient location review · contact omitted · no file permission"
		if library.DOI(id) == "" || q.Terms != "" || q.From != "" || q.Tag != "" || q.Language != "" {
			return t, library.Invalid
		}
		t.Path += library.DOI(id)
	case "opencitations":
		if library.DOI(id) == "" {
			return t, library.Invalid
		}
		dir := "references"
		if q.Op == "incoming" {
			dir = "citations"
		}
		t.Path += dir + "/doi:" + library.DOI(id)
	case "github":
		if q.Op == "releases" {
			if !repo.MatchString(id) {
				return t, library.Invalid
			}
			t.Path = "/repos/" + id + "/releases"
		} else {
			t.Path += q.Op
			if q.Op == "issues" {
				if !repo.MatchString(id) {
					return t, library.Invalid
				}
				put("q", q.Terms+" repo:"+id+" is:issue is:public")
			} else {
				put("q", "topic:"+q.Terms+" is:public")
			}
		}
		put("page", page)
		put("per_page", "50")
	case "stack":
		put("site", "stackoverflow")
		put("q", q.Terms)
		put("page", page)
		put("pagesize", "50")
	case "openml":
		if q.Op == "resolve" {
			if !number.MatchString(id) {
				return t, library.Invalid
			}
			t.Path = strings.TrimSuffix(p.Path, "/list") + "/" + id
		} else {
			t.Path += "/limit/50/offset/" + strconv.Itoa(q.Page*50)
		}
	case "openaire":
		put("search", q.Terms)
		put("page", page)
		put("page_size", "50")
	case "doaj":
		if q.Clock != "datestamp" || q.ID != "" || q.Tag != "" || q.Page == 0 && q.Cursor != "" {
			return t, library.Invalid
		}
		start, _ := time.Parse(time.DateOnly, q.From)
		end, _ := time.Parse(time.DateOnly, q.To)
		if end.Sub(start) > 30*24*time.Hour {
			return t, library.Invalid
		}
		t.Loss = "match titles locally · directory activity only · open metadata may lag by 30 days"
		put("verb", "ListRecords")
		if q.Cursor != "" {
			put("resumptionToken", q.Cursor)
		} else {
			put("metadataPrefix", "oai_dc")
			put("from", q.From)
			put("until", q.To)
		}
	default:
		if q.Op != "feed" || q.Page != 0 || q.Cursor != "" || p.Path == "/" {
			return t, library.Denied
		}
		t.Loss = "local filtering · latest feed only · no backfill"
	}
	return t, nil
}

// IntervalMS is the minimum spacing across a profile's operations. An individual
// operation may require a longer interval, such as GitHub release listing.
func IntervalMS(id string) int {
	p, _ := Lookup(id)
	if slices.Contains(p.Ops, "feed") {
		return 21600000
	}
	switch id {
	case "hn_official", "pmc_id", "pmc", "pmc_cloud", "trdizin", "unpaywall", "openml", "doaj", "europepmc":
		return 5000
	case "arxiv":
		return 3000
	case "zenodo":
		return 4000
	case "github":
		return 12000
	case "stack":
		return 60000
	case "openaire":
		return 120000
	}
	return 1000
}
