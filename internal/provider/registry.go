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
	Clock    string `json:"clock,omitempty"`
	Provider string `json:"provider,omitempty"`
	Op       string `json:"operation,omitempty"`
	Terms    string `json:"terms,omitempty"`
	ID       string `json:"id,omitempty"`
	From     string `json:"from,omitempty"`
	To       string `json:"to,omitempty"`
	Page     int    `json:"page,omitempty"`
	Cursor   string `json:"cursor,omitempty"`
	Tag      string `json:"tag,omitempty"`
	Language string `json:"language,omitempty"`
}
type Template struct {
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
var pmcID = regexp.MustCompile(`^PMC[1-9][0-9]{0,11}\.[1-9][0-9]*$`)
var work = regexp.MustCompile(`^W[1-9][0-9]{0,15}$`)
var repo = regexp.MustCompile(`^[a-zA-Z0-9_-]+/[a-zA-Z0-9_-]+$`)

func Translate(q Query) (Template, error) {
	p, ok := Lookup(q.Provider)
	t := Template{Query: q, Host: p.Host, Path: p.Path, Parameters: url.Values{}, Cadence: time.Second, Cap: 4, MaxBytes: library.MiB}
	if !ok || !slices.Contains(p.Ops, q.Op) || p.Retention == "blocked" || p.Host == "manual" || p.Host == "local" {
		return t, library.Denied
	}
	if q.Clock != "" && (q.From == "" || q.To == "" || !(q.Provider == "crossref" && q.Op == "search" && q.Clock == "index" || q.Provider == "openalex" && q.Op == "search" && (q.Clock == "publication" || q.Clock == "older") || q.Provider == "hn_search" && q.Op == "newest" && q.Clock == "creation")) {
		return t, library.Invalid
	}
	if len(q.Terms) > 512 || len(strings.Fields(q.Terms)) > 32 || q.Page < 0 || q.Page >= 4 || len(q.Cursor) > 2048 || len(q.ID) > 256 || strings.ContainsAny(q.ID+q.Terms+q.Cursor, "\r\n\x00") || strings.Contains(q.ID, "..") {
		return t, library.Invalid
	}
	if p.feed() && (q.From != "" || q.To != "" || q.ID != "" || q.Terms != "") {
		return t, library.Denied
	}
	if q.Cursor != "" && !slices.Contains([]string{"crossref", "crossref_polite", "europepmc", "doaj"}, p.ID) {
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
		t.Cap = 8
		switch q.Op {
		case "search":
			put("search", q.Terms)
			put("per_page", "50")
			put("page", page)
			t.Credits = 10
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
			t.Credits = 1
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
		t.Cap = 8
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
		} else if !number.MatchString(id) && !pmcID.MatchString(id) {
			return t, library.Invalid
		}
		put("ids", id)
		put("format", "json")
		put("versions", "yes")
		put("tool", "LiteScholar")
		t.Cadence = 5 * time.Second
	case "pmc", "pmc_cloud":
		if !pmcID.MatchString(id) {
			return t, library.Invalid
		}
		t.Cap = 1
		t.Cadence = 5 * time.Second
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
		if q.Op != "locate" {
			t.File = true
			t.MaxBytes = 25 * library.MiB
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
		t.Cap = 16
		t.Cadence = 5 * time.Second
		if q.Op == "recent" {
			t.Path += "newstories.json"
		} else {
			if !number.MatchString(id) {
				return t, library.Invalid
			}
			t.Path += "item/" + id + ".json"
		}
	case "arxiv":
		t.Cadence = 3 * time.Second
		if q.Op == "resolve" {
			if !regexp.MustCompile("^[0-9]{4}[.][0-9]{4,5}(v[1-9][0-9]*)?$").MatchString(id) {
				return t, library.Invalid
			}
			put("id_list", id)
		} else {
			put("search_query", "all:"+q.Terms)
		}
		put("start", strconv.Itoa(50*q.Page))
		put("max_results", "50")
		put("sortBy", "lastUpdatedDate")
	case "pubmed":
		t.Path += "esearch.fcgi"
		if q.Op == "resolve" {
			if !number.MatchString(id) {
				return t, library.Invalid
			}
			t.Path = p.Path + "esummary.fcgi"
			put("id", id)
		} else {
			put("term", q.Terms)
			put("retstart", strconv.Itoa(q.Page*50))
			put("retmax", "50")
		}
		put("db", "pubmed")
		put("tool", "LiteScholar")
		put("retmode", "json")
	case "trdizin":
		t.Cadence = 5 * time.Second
		put("q", q.Terms)
		put("order", "relevance")
		put("page", page)
		put("limit", "50")
		t.Loss = "year precision · review temperature terms locally"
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
		t.Cadence = 4 * time.Second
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
		put("query", q.Terms)
		put("format", "json")
		put("pageSize", "50")
		if q.Cursor == "" {
			q.Cursor = "*"
		}
		put("cursorMark", q.Cursor)
		t.Cadence = 5 * time.Second
	case "unpaywall":
		if library.DOI(id) == "" {
			return t, library.Invalid
		}
		t.Path += library.DOI(id)
		t.Cadence = 5 * time.Second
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
			t.Cadence = 120 * time.Second
		} else {
			t.Path += q.Op
			t.Cadence = 12 * time.Second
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
		t.Cadence = time.Minute
	case "openml":
		if q.Op == "resolve" {
			if !number.MatchString(id) {
				return t, library.Invalid
			}
			t.Path = strings.TrimSuffix(p.Path, "/list") + "/" + id
		} else {
			t.Path += "/limit/50/offset/" + strconv.Itoa(q.Page*50)
		}
		t.Cadence = 5 * time.Second
	case "openaire":
		put("search", q.Terms)
		put("page", page)
		put("page_size", "50")
		t.Cadence = 120 * time.Second
	case "doaj":
		put("verb", "ListRecords")
		if q.Cursor != "" {
			put("resumptionToken", q.Cursor)
		} else {
			put("metadataPrefix", "oai_dc")
		}
		t.Cadence = 5 * time.Second
	default:
		if q.Op != "feed" || q.Page != 0 || q.Cursor != "" || p.Path == "/" {
			return t, library.Denied
		}
		t.Cap = 1
		t.Cadence = 6 * time.Hour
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
	case "hn_official", "pmc_id", "pmc", "pmc_cloud", "trdizin", "unpaywall", "openml", "doaj":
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
