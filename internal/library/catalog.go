package library

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

type Rights struct {
	Basis        string `json:"basis,omitempty"`
	Reviewer     string `json:"reviewer,omitempty"`
	Reviewed     string `json:"reviewed,omitempty"`
	Evidence     string `json:"evidence,omitempty"`
	Attribution  string `json:"attribution,omitempty"`
	Limits       string `json:"limits,omitempty"`
	Until        string `json:"until,omitempty"`
	Discover     bool   `json:"discover,omitempty"`
	Retrieve     bool   `json:"retrieve,omitempty"`
	Retain       bool   `json:"retain,omitempty"`
	Index        bool   `json:"index,omitempty"`
	Display      bool   `json:"display,omitempty"`
	Lab          bool   `json:"lab,omitempty"`
	Quote        bool   `json:"quote,omitempty"`
	Redistribute bool   `json:"redistribute,omitempty"`
	Host         bool   `json:"host,omitempty"`
}

func (r Rights) Allows(t time.Time) bool {
	if r.Until != "" {
		expiry, e := time.Parse(time.RFC3339, r.Until)
		if e != nil || !t.Before(expiry) {
			return false
		}
	}
	return r.Basis != "" && r.Reviewer != "" && r.Reviewed != "" && r.Retain && r.Display
}

type Edition struct {
	Announcement *PostDates      `json:"announcement,omitempty"`
	AttachedTo   string          `json:"attached_to,omitempty"`
	ID           string          `json:"id,omitempty"`
	Work         string          `json:"work,omitempty"`
	Study        string          `json:"study,omitempty"`
	Version      string          `json:"version,omitempty"`
	Title        string          `json:"title,omitempty"`
	Abstract     string          `json:"abstract,omitempty"`
	Kind         string          `json:"kind,omitempty"`
	Language     string          `json:"language,omitempty"`
	Date         string          `json:"date,omitempty"`
	Basis        string          `json:"date_basis,omitempty"`
	Link         string          `json:"link,omitempty"`
	DOI          string          `json:"doi,omitempty"`
	Source       string          `json:"source,omitempty"`
	Native       string          `json:"native,omitempty"`
	Status       string          `json:"status,omitempty"`
	Checked      string          `json:"checked,omitempty"`
	Retrieved    string          `json:"retrieved_at,omitempty"`
	Supersedes   string          `json:"supersedes,omitempty"`
	Note         string          `json:"note,omitempty"`
	Rights       Rights          `json:"rights,omitempty"`
	Hash         string          `json:"sha256,omitempty"`
	Original     string          `json:"original,omitempty"`
	Media        string          `json:"media,omitempty"`
	Bytes        int             `json:"bytes,omitempty"`
	Tool         string          `json:"tool,omitempty"`
	CSL          json.RawMessage `json:"csl,omitempty"`
}

func (m Edition) Lane() string {
	switch m.Kind {
	case "story", "comment", "issue", "issues", "question", "answer":
		return "discussion"
	case "news", "release", "releases":
		return "news"
	case "dataset", "repositories", "software":
		return "data"
	}
	return "research"
}
func (m Edition) Warning(at time.Time) string {
	switch m.Status {
	case "corrected", "retracted", "superseded", "concern", "reinstated", "revoked", "changed", "deleted":
		return m.Status
	}
	if t, e := time.Parse(time.RFC3339, m.Checked); e == nil && m.Status == "no notice found" {
		if at.Sub(t) > 30*24*time.Hour {
			return "stale"
		}
		return "no notice found as of " + m.Checked
	}
	return "unchecked"
}

type Input struct {
	Meta           Edition
	Text, Original []byte
}

var doiPattern = regexp.MustCompile(`^10\.[0-9]{4,9}/[!-~]+$`)

func DOI(s string) string {
	// Conservative lookup key only. Preserve the supplied spelling on Edition.
	// Unicode lowercasing could turn a non-ASCII lookalike into a real DOI.
	s = strings.TrimSpace(s)
	for _, r := range s {
		if r > 127 {
			return ""
		}
	}
	s = strings.ToLower(s)
	for _, p := range []string{"https://doi.org/", "http://doi.org/", "https://dx.doi.org/", "http://dx.doi.org/", "doi:"} {
		if strings.HasPrefix(s, p) {
			s = strings.TrimPrefix(s, p)
			if p == "doi:" {
				s = strings.TrimSpace(s)
			}
			break
		}
	}
	if !doiPattern.MatchString(s) || strings.ContainsAny(s, "?#\\\"<>") || strings.HasSuffix(s, ".") {
		return ""
	}
	for _, part := range strings.Split(s, "/") {
		if part == "" || part == "." || part == ".." || strings.Contains(part, "%") {
			return ""
		}
	}
	return s
}
func Date(s string) bool {
	for _, layout := range []string{"2006", "2006-01", "2006-01-02", time.RFC3339} {
		if _, e := time.Parse(layout, s); e == nil {
			return true
		}
	}
	return false
}
func ValidText(b []byte) bool {
	if !utf8.Valid(b) || len(b) > 8*MiB || bytes.HasPrefix(b, []byte("%PDF-")) || bytes.HasPrefix(b, []byte("MZ")) {
		return false
	}
	for _, c := range b {
		if c < 32 && c != '\t' && c != '\n' && c != '\r' && c != '\f' {
			return false
		}
	}
	return true
}
func normal(s, lang string) string {
	if lang == "tr" {
		return strings.ToLowerSpecial(unicode.TurkishCase, s)
	}
	return strings.ToLower(s)
}
func (s *Store) Import(inputs []Input) (result []Edition, err error) {
	s.intake.Lock()
	defer s.intake.Unlock()
	var pending []string
	committed := false
	defer func() {
		for _, h := range pending {
			var e error
			if committed {
				e = os.Remove(filepath.Join(s.Root, "staging", "pending-"+h))
			} else {
				e = s.resolveIntake(h)
			}
			if e != nil {
				result = nil
				err = Damaged
			}
		}
		if len(pending) > 0 && flushDir(filepath.Join(s.Root, "staging")) != nil {
			result = nil
			err = Damaged
		}
	}()

	if len(inputs) == 0 || len(inputs) > 10000 {
		return nil, Invalid
	}
	size := int64(0)
	for _, in := range inputs {
		size += int64(len(in.Text)*3 + len(in.Original) + len(JSON(in.Meta))*3 + 8192)
	}
	growth := Growth{Saved: size, Journal: min(size, 128*MiB), Staging: min(size, 25*MiB)}
	release, e := s.Reserve(growth)
	if e != nil {
		return nil, e
	}
	defer release()
	tx, e := s.DB.Begin()
	if e != nil {
		return nil, e
	}
	defer tx.Rollback()
	total := 0
	out := make([]Edition, 0, len(inputs))
	for _, in := range inputs {
		m := in.Meta
		if !m.Rights.Allows(s.Now()) || s.Profile.Version == "hosted-small/1" && !m.Rights.Host {
			return nil, Denied
		}
		if m.Title == "" || len(m.Title) > 4096 || len(m.Abstract) > MiB || m.Source == "" || m.Native == "" || !ValidText(in.Text) || len(in.Original) > 25*MiB || m.Date != "" && !Date(m.Date) || !validEditionLink(m) {
			return nil, Invalid
		}
		if m.Hash != "" || m.Original != "" {
			return nil, Invalid
		}
		total += len(JSON(m)) + len(in.Text)
		if total > 64*MiB {
			return nil, Invalid
		}
		if len(in.Text) > 0 {
			m.Hash = Hash(in.Text)
			m.Bytes = len(in.Text)
			if m.Media == "" {
				m.Media = "text/plain"
				m.Tool = "utf8/1"
			}
		}
		if len(in.Original) > 0 {
			m.Original = Hash(in.Original)
		}
		if m.Kind == "" {
			m.Kind = "article"
		}
		if m.Version == "" {
			m.Version = "unspecified"
		}
		if m.Status == "" {
			m.Status = "unchecked"
		}
		// An exact import includes the source identity, rights and every material field.
		identity := m
		// Capture time and renewal of the same permission are observations.
		// Source, version, rights scope and hashes remain part of the identity.
		identity.Retrieved = ""
		if identity.Source == "local" || identity.Source == "csl" || identity.Announcement != nil {
			identity.Rights.Reviewed = ""
		}
		fingerprint := Digest(identity)
		var existing []byte
		e = tx.QueryRow("select meta from edition where fingerprint=? and id not in (select id from revoked)", fingerprint).Scan(&existing)
		if e == nil {
			if json.Unmarshal(existing, &m) != nil {
				return nil, Damaged
			}
			out = append(out, m)
			continue
		}
		if e != sql.ErrNoRows {
			return nil, e
		}
		if m.ID == "" {
			m.ID = ID("ed")
		}
		if m.Work == "" {
			m.Work = ID("work")
		}
		if m.Retrieved == "" {
			m.Retrieved = s.Time()
		}
		if m.Hash != "" {
			if _, e = s.put(in.Text, &pending); e != nil {
				return nil, e
			}
		}
		if m.Original != "" {
			if _, e = s.put(in.Original, &pending); e != nil {
				return nil, e
			}
		}
		res, e := tx.Exec("insert into edition values(?,?,?,?,?,?)", m.ID, m.Work, m.Source, m.Native, fingerprint, JSON(m))
		if e != nil {
			return nil, Conflict
		}
		if m.Rights.Index {
			n, _ := res.LastInsertId()
			if _, e = tx.Exec("insert into papers(rowid,title,abstract,body)values(?,?,?,?)", n, normal(m.Title, m.Language), normal(m.Abstract, m.Language), normal(string(in.Text), m.Language)); e != nil {
				return nil, e
			}
		}
		out = append(out, m)
	}
	if e = s.capacityBeforeCommit(growth); e != nil {
		return nil, e
	}
	if e = tx.Commit(); e != nil {
		return nil, e
	}
	committed = true
	return out, nil
}
func (s *Store) Edition(id string) (Edition, error) {
	var m Edition
	var b []byte
	var revoked bool
	if e := s.DB.QueryRow("select meta,id in (select id from revoked) from edition where id=?", id).Scan(&b, &revoked); e != nil {
		return m, Missing
	}
	if json.Unmarshal(b, &m) != nil {
		return m, Damaged
	}
	if revoked || !m.Rights.Allows(s.Now()) {
		return Edition{}, Denied
	}
	if m.AttachedTo != "" {
		var raw []byte
		var parent Edition
		if s.DB.QueryRow("select meta from edition where id=? and id not in (select id from revoked)", m.AttachedTo).Scan(&raw) != nil || json.Unmarshal(raw, &parent) != nil || !parent.Rights.Allows(s.Now()) {
			m.AttachedTo = ""
		}
	}
	return m, nil
}
func (s *Store) Read(id string, original bool) ([]byte, error) {
	m, e := s.Edition(id)
	if e != nil {
		return nil, e
	}
	h := m.Hash
	if original && m.Original != "" {
		h = m.Original
	}
	if h == "" {
		return nil, Missing
	}
	return s.object(h)
}
func (s *Store) Expire() error {
	rows, e := s.DB.Query("select meta from edition where id not in (select id from revoked) and instr(meta,'\"until\"') and json_extract(cast(meta as text),'$.rights.until') is not null")
	if e != nil {
		return e
	}
	var ids []string
	for rows.Next() {
		var b []byte
		var m Edition
		if rows.Scan(&b) != nil || json.Unmarshal(b, &m) != nil {
			rows.Close()
			return Damaged
		}
		if !m.Rights.Allows(s.Now()) {
			ids = append(ids, m.ID)
		}
	}
	rows.Close()
	if rows.Err() != nil {
		return rows.Err()
	}
	for _, id := range ids {
		if e = s.Revoke(id); e != nil {
			return e
		}
	}
	return nil
}
func (s *Store) CSL(b []byte, r Rights) ([]Edition, error) {
	if len(b) > 64*MiB {
		return nil, Invalid
	}
	var entries []json.RawMessage
	if Decode(b, &entries) != nil || len(entries) > 10000 {
		return nil, Invalid
	}
	items := make([]Input, 0, len(entries))
	for _, raw := range entries {
		var c struct {
			ID                                                 json.Number
			Title, Abstract, Type, DOI, URL, Language, Version string
			Issued                                             struct {
				Parts [][]int `json:"date-parts"`
			}
		}
		var fields map[string]json.RawMessage
		if json.Unmarshal(raw, &fields) != nil {
			return nil, Invalid
		}
		var id string
		if json.Unmarshal(fields["id"], &id) != nil {
			var n json.Number
			if json.Unmarshal(fields["id"], &n) == nil {
				id = n.String()
			}
		}
		delete(fields, "id")
		if json.Unmarshal(JSON(fields), &c) != nil || c.Title == "" {
			return nil, Invalid
		}
		if id == "" {
			id = Digest(raw)
		}
		date := ""
		if len(c.Issued.Parts) > 0 {
			for i, n := range c.Issued.Parts[0] {
				if i > 0 {
					date += "-"
					if n < 10 {
						date += "0"
					}
				}
				date += string(JSON(n))
			}
		}
		if c.URL != "" && !SafeLink(c.URL) {
			return nil, errors.New("unsafe_link")
		}
		items = append(items, Input{Meta: Edition{Title: c.Title, Abstract: c.Abstract, Version: c.Version, Language: c.Language, Kind: c.Type, Date: date, DOI: c.DOI, Link: c.URL, Native: id, Source: "csl", Rights: r, CSL: raw}})
	}
	return s.Import(items)
}
