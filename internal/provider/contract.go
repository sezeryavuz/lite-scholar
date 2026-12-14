package provider

import (
	"net/http"
	"slices"
	"time"

	"github.com/sezeryavuz/lite-scholar/internal/library"
)

// Description is public, read-only and transport-free. The simulator is a
// separate capability from a reviewed live operation.
type Description struct {
	Review      ReviewNotes `json:"review_notes"`
	Schema      string      `json:"schema,omitempty"`
	Mapper      string      `json:"mapper,omitempty"`
	Policy      string      `json:"policy,omitempty"`
	Owner       string      `json:"owner,omitempty"`
	Retention   string      `json:"retention_rule,omitempty"`
	Revocation  string      `json:"revocation,omitempty"`
	Scope       string      `json:"scope,omitempty"`
	Operations  []Operation `json:"operations,omitempty"`
	Fingerprint string      `json:"fingerprint,omitempty"`
}
type Operation struct {
	Name    string           `json:"name,omitempty"`
	State   string           `json:"state,omitempty"`
	Reason  string           `json:"reason,omitempty"`
	Fixture bool             `json:"fixture"`
	Limits  *OperationLimits `json:"limits,omitempty"`
}

func Describe(id string, now time.Time) (Description, error) {
	p, ok := Lookup(id)
	if !ok {
		return Description{}, library.Missing
	}
	d := Description{Review: review(p), Schema: Version, Mapper: mapper(id), Policy: id + "/" + p.Review, Owner: "LiteScholar maintainers", Scope: "shared egress · provider balance unknown", Retention: map[string]string{
		"open":      "attributed metadata within the earlier rights and installation deadline",
		"facts":     "authorized bibliographic facts only · disposable cache up to 24 hours",
		"link":      "approved link and observation time only · no persistent snippet",
		"transient": "memory only for the authorized operation",
		"blocked":   "no provider data",
	}[p.Retention], Revocation: "block access, remove affected material and apply tombstones before restore"}
	if d.Retention == "" {
		d.Retention = "no retention without review"
	}
	if p.Access == "key" || p.Access == "contact" {
		d.Scope = "owner only · independent account and egress limits"
	}
	if ManualAnnouncement(p.ID) {
		d.Scope = "owner · local annotation only"
		d.Retention = "permitted link and capture time plus owner-written label and dates · no source text or media"
	}
	expiry, e := time.Parse(time.DateOnly, p.Expires)
	for _, op := range p.Ops {
		x := Operation{Name: op, State: "conditional", Reason: p.Condition}
		switch {
		case p.ID == "notice_csv":
			x.State = "local"
			x.Fixture = true
		case op == "link" && (e != nil || !now.Before(expiry) || now.UTC().Format(time.DateOnly) < p.Review):
			x.State = "expired"
			x.Reason = "manual profile outside its review window"
		case op == "link":
			x.State = "manual"
		case p.ID == "pmc_legacy":
			x.State = "deprecated"
		case p.Retention == "blocked" || p.Host == "manual" || p.Access == "key":
			x.State = "unsupported"
		case e != nil || !now.Before(expiry):
			x.State = "expired"
			x.Reason = "policy review expired"
		default:
			x.Fixture = true
			limits := limitsFor(p, op)
			x.Limits = &limits
		}
		d.Operations = append(d.Operations, x)
	}
	d.Fingerprint = library.Digest([]any{d, p})
	return d, nil
}

func (p Profile) feed() bool { return slices.Contains(p.Ops, "feed") }

// Follow consumes only the named adapter's paging token. A token can never
// introduce a destination, operation or new search term.
func Follow(t Template, next string) (Template, error) {
	q := t.Query
	if !safeToken(next) || next == q.Cursor || q.Page >= 3 {
		return Template{}, library.Invalid
	}
	q.Page++
	switch q.Provider {
	case "crossref", "crossref_polite", "europepmc", "doaj", "oai_demo":
		q.Cursor = next
	case "datacite", "openaire":
		if q.Cursor != "" {
			q.Cursor = next
		} else if next != string(library.JSON(q.Page)) {
			return Template{}, library.Invalid
		}
	case "hn_search", "openalex", "arxiv", "pubmed", "zenodo", "trdizin", "github", "stack", "openml":
		if next != string(library.JSON(q.Page)) {
			return Template{}, library.Invalid
		}
	default:
		return Template{}, library.Denied
	}
	return Translate(q)
}

func nextDelay(h http.Header, now time.Time) time.Time {
	if raw := h.Get("Retry-After"); raw != "" {
		return retryAfter(now, raw)
	}
	return time.Time{}
}

// ScopeDigest binds saved consent to a specific ordered set of operation
// profiles. An editorial, rights, mapper, cost or availability change calls
// for a new preview. The installation still rechecks every dispatch.
func ScopeDigest(sources []string, at time.Time) string {
	parts := []string{Version}
	for _, id := range sources {
		d, e := Describe(id, at)
		if e != nil {
			return ""
		}
		parts = append(parts, id, d.Fingerprint)
	}
	return library.Digest(parts)
}
