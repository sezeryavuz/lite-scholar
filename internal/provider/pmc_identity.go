// SPDX-License-Identifier: Apache-2.0
package provider

import (
	"regexp"
	"strings"

	"github.com/sezeryavuz/lite-scholar/internal/library"
)

// PMC metadata is independent of the approved bytes. No field here
// authorizes content access. Addresses and contact echoes are discarded.
type PMCRecord struct {
	PMID, MID, Stamp, Citation, Author   string
	Current, Open, Historical, Retracted bool
	PDFValidator                         string
}

// A missing optional key differs from a value of the wrong type. Treat
// empty or structured strings as ambiguous even on a non-selected version.
func pmcString(m obj, name string) (string, error) {
	raw, ok := m[name]
	if !ok {
		return "", nil
	}
	s, ok := raw.(string)
	if !ok || s == "" || len(s) > 512 || strings.TrimSpace(s) != s {
		return "", library.Invalid
	}
	return s, nil
}

func pmcNumber(m obj, name string) (string, error) {
	raw, ok := m[name]
	if !ok {
		return "", nil
	}
	s := str(raw)
	if !number.MatchString(s) {
		return "", library.Invalid
	}
	return s, nil
}

func pmcFlags(m obj) error {
	if m == nil {
		return library.Invalid
	}
	for _, k := range []string{"errmsg", "error", "release-date", "release_date"} {
		if _, ok := m[k]; ok {
			return library.Denied
		}
	}
	if s, ok := m["status"]; ok && s != "ok" {
		return library.Invalid
	}
	if v, ok := m["live"]; ok && v != true && v != "true" {
		return library.Denied
	}
	return nil
}

// The ID service returns a list of versions. Order is not proof that any
// particular entry was requested or is current. Do not infer file rights here.
func pmcVersion(q Query, a obj) (Record, error) {
	var r Record
	if err := pmcFlags(a); err != nil {
		return r, err
	}
	root := str(a["pmcid"])
	if !pmcBase.MatchString(root) {
		return r, library.Invalid
	}
	info := &PMCRecord{}
	r.ID, r.Archive = root, info
	var err error
	if r.DOI, err = pmcString(a, "doi"); err != nil || r.DOI != "" && library.DOI(r.DOI) == "" {
		return r, library.Invalid
	}
	if info.PMID, err = pmcNumber(a, "pmid"); err != nil {
		return r, err
	}
	rootMID, err := pmcString(a, "mid")
	if err != nil || rootMID != "" && !manuscriptID.MatchString(rootMID) {
		return r, library.Invalid
	}
	requested := q.ID
	if doi := library.DOI(q.ID); doi != "" {
		requested = doi
	}
	if echo, e := pmcString(a, "requested-id"); e != nil || echo != "" && echo != requested && library.DOI(echo) != requested {
		return r, library.Conflict
	}
	specific := pmcID.MatchString(requested)
	byMID := manuscriptID.MatchString(requested)
	switch {
	case specific:
		if !strings.HasPrefix(requested, root+".") {
			return r, library.Conflict
		}
	case byMID:
		// A manuscript identifier is specific to a version.
	case pmcBase.MatchString(requested):
		if requested != root {
			return r, library.Conflict
		}
	case number.MatchString(requested):
		if requested != info.PMID {
			return r, library.Conflict
		}
	case library.DOI(requested) != "":
		if requested != library.DOI(r.DOI) {
			return r, library.Conflict
		}
	default:
		return r, library.Invalid
	}
	if raw, ok := a["versions"]; ok && (arr(raw) == nil || len(arr(raw)) > 200) {
		return r, library.Invalid
	}
	seen := map[string]bool{}
	current := 0
	for _, raw := range arr(a["versions"]) {
		item := dict(raw)
		if err := pmcFlags(item); err != nil {
			return r, err
		}
		version := str(item["pmcid"])
		if seen[version] || !pmcID.MatchString(version) || !strings.HasPrefix(version, root+".") {
			return r, library.Conflict
		}
		seen[version] = true
		mid, e := pmcString(item, "mid")
		if e != nil || mid != "" && (!manuscriptID.MatchString(mid) || seen[mid]) {
			return r, library.Invalid
		}
		if mid != "" {
			seen[mid] = true
		}
		if flag, ok := item["is_manuscript"]; ok && flag != (mid != "") {
			return r, library.Conflict
		}
		doi, e := pmcString(item, "doi")
		if e != nil || doi != "" && library.DOI(doi) == "" {
			return r, library.Invalid
		}
		active := false
		if v, ok := item["current"]; ok {
			switch v {
			case true, "true":
				current++
				active = true
			case false, "false":
			default:
				return r, library.Invalid
			}
		}
		if specific && version != requested || byMID && mid != requested || !specific && !byMID && !active {
			continue
		}
		if r.Version != "" || rootMID != "" && rootMID != mid {
			return r, library.Conflict
		}
		if flag, ok := a["is_manuscript"]; ok && flag != (mid != "") {
			return r, library.Conflict
		}
		if doi != "" {
			if library.DOI(requested) != "" && library.DOI(doi) != requested {
				return r, library.Conflict
			}
			r.DOI = doi
		}
		r.Version, r.Manuscript = version, mid != ""
		info.Current, info.MID = active, mid
	}
	if current > 1 {
		return r, library.Conflict
	}
	return r, nil
}

// Object addresses are cross-checked then discarded. Construct every
// request from the approved, versioned PMCID and pinned profile.
var pmcValidator = regexp.MustCompile(`^[0-9a-f]{32}$`)

func pmcPDFValidator(key, location string) string {
	for _, base := range []string{"https://pmc-oa-opendata.s3.amazonaws.com/", "s3://pmc-oa-opendata/"} {
		v, found := strings.CutPrefix(location, base+key+"/"+key+".pdf?md5=")
		if found && pmcValidator.MatchString(v) {
			return v
		}
	}
	return ""
}

func pmcLocation(q Query, a obj) (Page, error) {
	var p Page
	if err := pmcFlags(a); err != nil {
		return p, err
	}
	var x PMCRecord
	r := Record{ID: str(a["pmcid"]), Version: str(a["version"]), Archive: &x, Type: "article"}
	if !pmcBase.MatchString(r.ID) || r.ID+"."+r.Version != q.ID || !pmcID.MatchString(q.ID) {
		return p, library.Conflict
	}
	for key, dst := range map[string]*bool{"is_manuscript": &r.Manuscript, "is_pmc_openaccess": &x.Open, "is_historical_ocr": &x.Historical, "is_retracted": &x.Retracted} {
		v, ok := a[key].(bool)
		if !ok {
			return p, library.Invalid
		}
		*dst = v
	}
	var err error
	if r.License, err = pmcString(a, "license_code"); err != nil || r.License == "" || len(r.License) > 64 {
		return p, library.Invalid
	}
	if r.DOI, err = pmcString(a, "doi"); err != nil || r.DOI != "" && library.DOI(r.DOI) == "" {
		return p, library.Invalid
	}
	if x.PMID, err = pmcNumber(a, "pmid"); err != nil {
		return p, err
	}
	if r.Title, err = bibText(a["title"], 4096); err != nil || r.Title == "" {
		return p, library.Invalid
	}
	if x.Citation, err = bibText(a["citation"], 4096); err != nil {
		return p, err
	}
	if u := a["pdf_url"]; u != nil {
		x.PDFValidator = pmcPDFValidator(q.ID, str(u))
		if x.PDFValidator == "" {
			return p, library.Denied
		}
	}
	switch {
	case x.Retracted:
		r.Status = "retracted"
		p.Warning = "retracted version · no file"
	case r.Manuscript:
		p.Warning = "manuscript · separate permission needed"
	case x.Historical:
		p.Warning = "historical scan · text unverified"
	case !x.Open || r.License != "CC0":
		p.Warning = "outside the permitted example license"
	case x.PDFValidator == "":
		p.Warning = "no PDF for this version"
	}
	if p.Warning != "" {
		p.Status = "partial"
	}
	p.Items = []Record{r}
	return p, nil
}
