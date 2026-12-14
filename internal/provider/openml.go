// SPDX-License-Identifier: Apache-2.0
package provider

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/sezeryavuz/lite-scholar/internal/library"
)

// OpenML listing filters are path components. Never interpret a free-form
// topic or a URL as an exact dataset name. Only allow a single segment.
var datasetLabel = regexp.MustCompile(`^[\p{L}\p{N}][\p{L}\p{N} _.+-]{0,119}$`)

func mlName(name string) bool {
	return datasetLabel.MatchString(name) && strings.TrimSpace(name) == name && !strings.Contains(name, "..") && !strings.HasSuffix(name, ".")
}

func mlRequest(t *Template) error {
	q := t.Query
	if q.From != "" || q.Language != "" || q.DataVersion != "" && !number.MatchString(q.DataVersion) {
		return library.Invalid
	}
	t.Loss = "dataset identity and status only · no file or run downloads"
	if q.Op == "resolve" {
		if !number.MatchString(q.ID) || q.Terms != "" || q.Tag != "" || q.DataVersion != "" {
			return library.Invalid
		}
		t.Path = strings.TrimSuffix(t.Path, "/list") + "/" + q.ID
		return nil
	}
	if q.ID != "" || q.Terms == "" && q.Tag == "" || q.Terms != "" && !mlName(q.Terms) || q.Tag != "" && (!mlName(q.Tag) || strings.ContainsAny(q.Tag, " +")) {
		return library.Invalid
	}
	t.Path += "/status/active"
	if q.Terms != "" {
		t.Path += "/data_name/" + q.Terms
	}
	if q.Tag != "" {
		t.Path += "/tag/" + q.Tag
	}
	if q.DataVersion != "" {
		t.Path += "/data_version/" + q.DataVersion
	}
	t.Path += "/limit/50/offset/" + strconv.Itoa(q.Page*50)
	t.Loss = "exact selector · active datasets · no topic search, files or run downloads"
	return nil
}

type Dataset struct {
	RawDate, Credit, Visibility, LicenseKey, Paper string
	Tags                                           []string
}

func mlUpload(v any) (string, error) {
	if v == nil {
		return "", nil
	}
	src := str(v)
	for _, format := range []string{time.RFC3339Nano, time.DateOnly, "2006-01-02 15:04:05", "2006-01-02T15:04:05"} {
		if d, e := time.Parse(format, src); e == nil && d.Year() > 0 {
			if format == time.RFC3339Nano {
				return d.UTC().Format(time.RFC3339Nano), nil
			}
			// The zone is unknown. Keep only a day, preserving the raw assertion.
			return d.Format(time.DateOnly), nil
		}
	}
	return "", library.Invalid
}

func mlStringList(value any) ([]string, error) {
	if value == nil {
		return nil, nil
	}
	entries := arr(value)
	if s, ok := value.(string); ok {
		entries = []any{s}
	}
	if entries == nil || len(entries) > 64 {
		return nil, library.Invalid
	}
	var out []string
	for _, item := range entries {
		name, ok := item.(string)
		if !ok || !factText(name, 192) {
			return nil, library.Invalid
		}
		out = append(out, name)
	}
	return out, nil
}

func mlRecord(q Query, a obj) (Record, error) {
	meta := &Dataset{RawDate: str(a["upload_date"]), Visibility: str(a["visibility"])}
	name, ok := a["name"].(string)
	id := str(a["did"])
	if q.Op == "resolve" {
		id = str(a["id"])
	}
	r := Record{ID: id, Title: name, Type: "dataset", Status: str(a["status"]), Version: str(a["version"]), Dataset: meta}
	if !ok || !factText(name, 320) || !number.MatchString(id) || !number.MatchString(r.Version) {
		return Record{}, library.Invalid
	}
	if a["id"] != nil && str(a["id"]) != id || a["did"] != nil && str(a["did"]) != id {
		return Record{}, library.Conflict
	}
	if (q.Op == "resolve" || a["visibility"] != nil) && meta.Visibility != "public" || a["private"] != nil && a["private"] != false {
		return Record{}, library.Denied
	}
	if r.Status != "active" && (q.Op != "resolve" || r.Status != "deactivated") {
		return Record{}, library.Denied
	}
	if q.Terms != "" && !strings.EqualFold(q.Terms, r.Title) || q.DataVersion != "" && r.Version != q.DataVersion {
		return Record{}, library.Conflict
	}
	var e error
	if meta.Tags, e = mlStringList(a["tag"]); e != nil {
		return Record{}, e
	}
	if q.Tag != "" && !slices.Contains(meta.Tags, q.Tag) {
		return Record{}, library.Conflict
	}
	if r.Date, e = mlUpload(a["upload_date"]); e != nil {
		return Record{}, e
	}
	for _, field := range []string{"licence", "license"} {
		if a[field] == nil {
			continue
		}
		value, ok := a[field].(string)
		if !ok || !factText(value, 512) {
			return Record{}, library.Invalid
		}
		if r.License != "" && r.License != value {
			return Record{}, library.Conflict
		}
		r.License = value
		meta.LicenseKey = field
	}
	creators, e := mlStringList(a["creator"])
	if e != nil {
		return Record{}, e
	}
	meta.Credit = strings.Join(creators, " · ")
	if a["paper_url"] != nil {
		ref := str(a["paper_url"])
		if !library.SafeLink(ref) || strings.Contains(ref, "@") {
			return Record{}, library.Invalid
		}
		meta.Paper = ref
	}
	return r, nil
}

func keepDataset(m *library.Edition, r Record) {
	x := r.Dataset
	m.Basis = "upload"
	m.Work = "openml:" + r.ID
	if (r.ID == "12" && r.Version == "2" || r.ID == "13" && r.Version == "3") && r.Title == "Canopy-demo" {
		m.Work = "sim-openml-canopy"
	}
	m.Link = "https://example.org/openml/" + r.ID
	m.Note = "OpenML dataset " + r.ID + " · version " + r.Version + " · metadata only"
	m.Rights.Retrieve, m.Rights.Quote = false, false
	m.Rights.Attribution = strings.Join([]string{"OpenML", x.Credit, "dataset " + r.ID, "version " + r.Version, r.License}, " · ")
	m.Rights.Limits = "Synthetic dataset facts only · no distribution or run files"
	// Upload time never fills the bibliographic issue date.
	m.CSL = library.JSON(obj{"type": "dataset", "id": "openml:" + r.ID, "title": m.Title, "version": r.Version, "URL": m.Link})
}

func mlObservation(o *library.Observation, q Query, r Record) {
	x := r.Dataset
	o.Basis = "upload"
	o.Fields["dataset_id"] = r.ID
	o.Fields["upload"] = r.Date
	o.Fields["dataset_name"] = r.Title
	o.Fields["visibility"] = x.Visibility
	o.Fields["creators"] = x.Credit
	o.Fields["paper_link"] = x.Paper
	o.Fields["tags"] = strings.Join(x.Tags, " · ")
	if q.Op == "resolve" {
		o.Reason = "status of pinned dataset"
	}
}

func mlAssertion(a *library.Assertion, k string, q Query, r Record) {
	x := r.Dataset
	root, id := "/data/dataset/", "did"
	if q.Op == "resolve" {
		root, id = "/data_set_description/", "id"
	}
	path := map[string]string{"dataset_id": id, "title": "name", "dataset_name": "name", "version": "version", "creators": "creator", "status": "status", "date": "upload_date", "visibility": "visibility", "upload": "upload_date", "tags": "tag", "paper_link": "paper_url", "link": id, "license": x.LicenseKey}[k]
	if path != "" {
		a.Path = root + path
	}
	switch k {
	case "date", "upload":
		a.Raw = x.RawDate
	case "link":
		a.Raw = r.ID
		a.Transform += " · synthetic link"
	}
}
