package server

import (
	"bytes"
	"encoding/json"
	"github.com/sezeryavuz/lite-scholar/internal/document"
	"github.com/sezeryavuz/lite-scholar/internal/exchange"
	"github.com/sezeryavuz/lite-scholar/internal/library"
	"github.com/sezeryavuz/lite-scholar/internal/provider"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

func parts(path string) (string, string, string) {
	v := strings.Split(strings.TrimPrefix(path, "/v1/"), "/")
	if len(v) > 3 {
		return "", "", ""
	}
	v = append(v, "", "")
	return v[0], v[1], v[2]
}
func (s *Server) get(w http.ResponseWriter, r *http.Request, p *Principal) {
	st := s.Store
	k, id, op := parts(r.URL.Path)
	q := r.URL.Query()
	var v any
	var e error
	if !p.allows("records:read") {
		fail(w, 403, "scope")
		return
	}
	if p.Audience != "" && k != "runs" && k != "editions" && k != "evidence" {
		fail(w, 403, "scope")
		return
	}
	if k == "library" || k == "activity" || k == "editions" && op == "related" {
		if p.Audience != "" || !p.allows("search:local") {
			fail(w, 403, "scope")
			return
		}
		if k == "activity" {
			v, e = s.activity()
		} else {
			v, e = s.shelf(p, id, q)
		}
		if e != nil {
			failure(w, e)
		} else {
			send(w, 200, v)
		}
		return
	}
	switch k {
	case "watches":
		if !p.allows("monitor:read") {
			fail(w, 403, "scope")
			return
		}
		all, err := s.watches()
		if err != nil {
			failure(w, err)
			return
		}
		if p.watch != "" {
			filtered := []Watch{}
			for _, item := range all {
				if item.ID == p.watch {
					filtered = append(filtered, item)
				}
			}
			all = filtered
		}
		v = M{"enabled": s.Watches, "watches": all}
	case "capabilities":
		v = s.capabilities(p)
	case "usage":
		if !p.allows("capacity:read") {
			fail(w, 403, "scope")
			return
		}
		v, e = s.Ledger.Status()
	case "subscriptions":
		if !p.allows("monitor:read") || id != "" {
			fail(w, 403, "owner_only")
			return
		}
		var items []library.Subscription
		items, e = st.Subscriptions("owner")
		for i := range items {
			items[i].Grant = ""
			items[i].Flight = ""
		}
		v = items
	case "collections":
		v = M{"library": p.Library, "profile": st.Profile}
	case "providers":
		v = s.providers()
	case "owner":
		if id == "route-options" {
			if p.Role != "owner" || p.CSRF == "" || !p.allows("search:local") {
				fail(w, 403, "owner_only")
				return
			}
			if r.URL.RawQuery != "" {
				fail(w, 422, "unexpected_fields")
				return
			}
			q, err := st.Question(op)
			if err != nil {
				failure(w, err)
				return
			}
			shape, err := q.SearchShape()
			if err != nil {
				failure(w, err)
				return
			}
			choices, err := provider.CompareSources(shape, s.Ledger, st.Now())
			if err != nil {
				failure(w, err)
				return
			}
			choices.Revision = q.Revision
			send(w, 200, choices)
			return
		}
		if id == "brief" {
			s.brief(w, r, p, op)
			return
		}
		if id == "discovery" {
			v = s.arrivals(p)
			break
		}
		if id != "providers" {
			fail(w, 404, "unknown")
			return
		}
		v = s.settings(p)
	case "searches":
		if !p.allows("search:local") {
			fail(w, 403, "scope")
			return
		}
		if id == "" {
			v, e = st.Questions()
		} else if op == "runs" {
			v, e = st.Runs(id)
		} else {
			v, e = st.Question(id)
		}
	case "jobs":
		if !p.allows("search:local") {
			fail(w, 403, "scope")
			return
		}
		if s.jobError == id {
			fail(w, 503, "job_state_unavailable")
			return
		}
		if a := s.running; a != nil && a.id == id {
			v = M{"job": id, "state": "running", "pages_processed": a.pages}
			break
		}
		var state, run string
		e = st.DB.QueryRow("select state,run from jobs where id=?", id).Scan(&state, &run)
		v = M{"state": state, "run": run}
	case "runs":
		var run library.Run
		run, e = st.Run(id)
		if e != nil {
			break
		}
		if p.Audience != "" && (id != p.Audience || !s.shareable(run)) {
			fail(w, 404, "not_found")
			return
		}
		if p.Audience != "" || !p.allows("search:local") {
			scrubRun(&run)
		} else if !p.allows("passages:read") {
			// Source observations may carry an abstract or quoted source
			// text even when the edition view itself is metadata-only.
			run.Observations = nil
		}
		if q.Get("compact") == "true" {
			run.Observations = nil
			run.DiscoveryPlan = nil
			run.Graph = nil
			run.Context = nil
			run.Windows = nil
			for i, c := range run.Sources {
				run.Sources[i] = library.Coverage{Source: c.Source, Operation: c.Operation, Status: c.Status, Reason: c.Reason, HTTP: c.HTTP, Observed: c.Observed, Skipped: c.Skipped, Attempts: c.Attempts}
			}
		}
		if run.Status == "failed" && op == "hits" {
			send(w, 503, run)
			return
		}
		switch op {
		case "stream", "stream-preview":
			s.streamBundle(w, r, p, id, op == "stream")
			return
		case "coverage":
			v = run.Sources
		case "diff":
			base := q.Get("base")
			if base == "" {
				base = run.Base
			}
			if !p.allows("search:local") {
				fail(w, 403, "scope")
				return
			}
			a, err := st.Run(base)
			e = err
			if e == nil {
				v, e = st.Compare(a, run)
			}
		case "screening":
			if !s.Lab || p.Role != "owner" && !p.allows("screen:write") && !p.allows("adjudicate:write") {
				fail(w, 403, "scope")
				return
			}
			items, err := st.Screening(id, p.Actor, p.Role == "reviewer")
			if !p.allows("passages:read") {
				titles := []library.Screening{}
				for _, item := range items {
					if item.Stage == "title" {
						titles = append(titles, item)
					}
				}
				items = titles
			}
			e = err
			v = M{"revision": st.Revision(), "items": items}
		case "findings":
			if p.Audience != "" || !p.satisfies(reviewPermission) {
				fail(w, 403, "scope")
				return
			}
			rev := st.Revision()
			if q.Has("revision") {
				rev, e = strconv.Atoi(q.Get("revision"))
				if e != nil {
					fail(w, 422, "revision")
					return
				}
			}
			v, e = st.Findings(run, rev)
		case "reviews", "review-state":
			if p.Audience != "" || !p.satisfies(reviewPermission) {
				fail(w, 403, "scope")
				return
			}
			revision := st.Revision()
			if op == "review-state" {
				v, e = st.ReviewView(id, revision)
			} else {
				v, e = st.Events(id, revision)
			}
			if e == nil {
				w.Header().Set("X-Review-Revision", strconv.Itoa(revision))
			}
		case "hits", "":
			limit := 25
			if q.Has("limit") {
				limit, _ = strconv.Atoi(q.Get("limit"))
			}
			if limit < 1 || limit > 100 {
				fail(w, 422, "page_size")
				return
			}
			offset := 0
			var visible []string
			for _, h := range run.Hits {
				visible = append(visible, h.Edition)
			}
			filter := library.Digest([]any{id, q.Get("lane"), visible, p.Actor, p.Audience})
			if lane := q.Get("lane"); lane != "" {
				hits := []library.Hit{}
				for _, h := range run.Hits {
					if h.Lane == lane {
						hits = append(hits, h)
					}
				}
				run.Hits = hits
			}
			if token := q.Get("cursor"); token != "" {
				offset = s.readCursor(filter, token, len(run.Hits))
				if offset < 0 {
					fail(w, 422, "cursor")
					return
				}
			}
			end := min(offset+limit, len(run.Hits))
			next := ""
			if end < len(run.Hits) {
				next = s.cursor(filter, end)
			}
			total := len(run.Hits)
			run.Hits = run.Hits[offset:end]
			// Older libraries may have local snapshots that include
			// demonstration records. Mark the page, never rewrite a run.
			training := false
			for i, h := range run.Hits {
				if m, err := st.Edition(h.Edition); err == nil {
					if p.Audience == "" && p.allows("search:local") {
						run.Hits[i].Kind, run.Hits[i].Version = m.Kind, m.Version
					}
					training = training || m.Training()
				}
			}
			v = struct {
				library.Run
				Next     string `json:"next_cursor,omitempty"`
				Total    int    `json:"total"`
				Training bool   `json:"training,omitempty"`
			}{run, next, total, training}
		default:
			fail(w, 404, "not_found")
			return
		}
	case "editions":
		if !s.visible(p, id) {
			fail(w, 404, "not_found")
			return
		}
		if op == "artifacts" {
			if !p.satisfies(attachmentPermission) || p.Audience != "" {
				fail(w, 403, "scope")
				return
			}
			query, err := url.ParseQuery(r.URL.RawQuery)
			if err != nil || len(query) != 0 && (len(query) != 1 || len(query["cursor"]) != 1 || query.Get("cursor") == "") {
				fail(w, 422, "cursor")
				return
			}
			const highest = 1<<31 - 1
			before := highest
			filter := library.Digest([]string{"attachment", p.Actor, id})
			if token := query.Get("cursor"); token != "" {
				before = s.readCursor(filter, token, highest)
				if before <= 0 {
					fail(w, 422, "cursor")
					return
				}
			}
			files, next, err := st.Attachments(id, before)
			if err != nil {
				failure(w, err)
				return
			}
			if next != 0 {
				files.Next = s.cursor(filter, next)
			}
			send(w, 200, files)
			return
		}
		if op == "integrity" {
			if !p.allows("passages:read") {
				fail(w, 403, "scope")
				return
			}
			m, err := st.Edition(id)
			if err != nil {
				failure(w, err)
				return
			}
			result := M{"sha256": m.Hash, "checked": true}
			if _, err = st.Read(id, false); err != nil {
				failure(w, err)
				return
			}
			if m.Original != "" {
				if _, err = st.Read(id, true); err != nil {
					failure(w, err)
					return
				}
				result["original_sha256"] = m.Original
			}
			v = result
			break
		}
		if op == "reading" {
			if p.Role != "owner" || p.Audience != "" || p.CSRF == "" {
				fail(w, 403, "scope")
				return
			}
			params, err := url.ParseQuery(r.URL.RawQuery)
			number, parseErr := strconv.Atoi(params.Get("number"))
			if err != nil || len(params) != 1 || len(params["number"]) != 1 || parseErr != nil || number < 1 {
				fail(w, 422, "invalid_page")
				return
			}
			v, e = s.readingPage(id, number)
			break
		}
		if op == "page" {
			s.page(w, r, p, id)
			return
		}
		if op == "passages" {
			if !p.allows("passages:read") {
				fail(w, 403, "scope")
				return
			}
			a, z := -1, 0
			if q.Has("start") {
				a, e = strconv.Atoi(q.Get("start"))
				if e != nil || a < 0 {
					fail(w, 422, "offset")
					return
				}
			}
			if q.Has("end") {
				z, e = strconv.Atoi(q.Get("end"))
				if e != nil || z <= a {
					fail(w, 422, "offset")
					return
				}
			}
			v, e = st.Passage(id, q.Get("section"), a, z)
		} else if op == "" {
			m, err := st.Edition(id)
			e = err
			var authors, subjects []string
			var details map[string]string
			if e == nil && p.Audience == "" && p.satisfies("search:local and bibliography:read") && m.Rights.Index && m.Rights.Allows(st.Now()) {
				authors, subjects = m.Bibliography()
				details = m.Details()
			}
			m.CSL = nil
			if !p.allows("passages:read") {
				m.Abstract = ""
				m.Note = ""
			}
			if p.Role != "owner" {
				m = sharedEdition(m, p.allows("passages:read"))
			}
			metadata := M{"edition": m, "warning": m.Warning(st.Now())}
			if len(details) > 0 {
				metadata["bibliography"] = details
			}
			if len(authors) > 0 {
				metadata["authors"] = authors
			}
			if len(subjects) > 0 {
				metadata["subjects"] = subjects
			}
			if m.DOI != "" && library.DOI(m.DOI) == "" {
				metadata["identifier_warning"] = "Ambiguous DOI. Original spelling retained for review. Excluded from DOI lookup and matching."
			}
			v = metadata
		} else {
			fail(w, 404, "unsupported")
			return
		}
	case "evidence":
		if !p.allows("passages:read") {
			fail(w, 403, "scope")
			return
		}
		ev, err := st.Event(id)
		e = err
		if e == nil && (ev.Kind != "evidence" || !s.visible(p, ev.Edition)) {
			e = library.Missing
		}
		if p.Audience != "" {
			if e != nil || ev.Run != p.Audience {
				e = library.Missing
			}
		}
		if p.Audience != "" || !p.satisfies(reviewPermission) {
			ev = sharedEvidence(ev)
		}
		v = ev
	case "exports":
		if !p.satisfies(exportPermission) {
			fail(w, 403, "scope")
			return
		}
		s.exportReply(w, r, p, id)
		return
	case "alerts":
		if p.Audience != "" || !p.allows("review:read") && !p.allows("review:write") {
			fail(w, 403, "scope")
			return
		}
		if id == "stream" {
			filter := library.Digest([]string{"alert-history", p.Actor, p.Library})
			limit, before := 25, 0
			if q.Has("limit") {
				limit, _ = strconv.Atoi(q.Get("limit"))
			}
			if q.Has("cursor") {
				before = s.readCursor(filter, q.Get("cursor"), 1<<31-1)
			}
			if before < 0 || limit < 1 || limit > 100 {
				fail(w, 422, "invalid_page")
				return
			}
			items, next, err := st.AlertPage(before, limit)
			if err != nil {
				failure(w, err)
				return
			}
			page := M{"items": items}
			if next != 0 {
				page["next_cursor"] = s.cursor(filter, next)
			}
			v = page
		} else {
			v, e = st.Alerts()
		}
	default:
		fail(w, 404, "unsupported")
		return
	}
	if e != nil {
		failure(w, e)
		return
	}
	tag := strconv.Quote(library.Digest(v))
	w.Header().Set("ETag", tag)
	if r.Header.Get("If-None-Match") == tag {
		w.WriteHeader(304)
		return
	}
	send(w, 200, v)
}
func (s *Server) visible(p *Principal, id string) bool {
	if p.Audience == "" {
		return true
	}
	r, e := s.Store.Run(p.Audience)
	if e != nil || !s.shareable(r) {
		return false
	}
	for _, h := range r.Hits {
		if h.Edition == id {
			return true
		}
	}
	return false
}
func errResult(e error) (int, M) {
	status, code := 422, "invalid_input"
	switch e {
	case library.Unmapped:
		status, code = 422, "unverifiable_region"
	case library.Denied:
		status, code = 403, "denied"
	case library.Conflict:
		status, code = 409, "edition_mismatch"
	case library.Missing:
		status, code = 404, "not_found"
	case library.Capacity:
		status, code = 507, "capacity"
	}
	return status, M{"error": M{"code": code, "retryable": false}, "request_id": library.ID("req")}
}
func (s *Server) post(r *http.Request, p *Principal, b, file []byte, first *firstReply) (int, M) {
	st := s.Store
	k, id, op := parts(r.URL.Path)
	if k == "watches" {
		return s.watchAction(p, id, op, b)
	}
	if k == "collections" {
		return s.collect(b)
	}
	if k == "notes" {
		var n struct{ Run, Edition, Claim, Reason string }
		if library.Decode(b, &n) != nil {
			return errResult(library.Invalid)
		}
		return s.saveClaim(p, library.JSON(claimRequest{Run: n.Run, Edition: n.Edition, Claim: n.Claim, Reason: n.Reason, Stance: "unresolved", Form: "interpretation"}))
	}
	if k == "editions" && op == "metadata" {
		var d library.Description
		if p.Role != "owner" || library.Decode(b, &d) != nil {
			return errResult(library.Invalid)
		}
		m, e := st.ReDescribe(id, d, p.Actor)
		if e != nil {
			return errResult(e)
		}
		return 201, M{"count": 1, "edition": m.ID}
	}
	if k == "research" {
		return s.research(p, b)
	}
	if k == "discoveries" {
		return s.discover(p, b)
	}
	if k == "jobs" && op == "cancel" {
		return s.cancelJob(p, id, b)
	}
	if k == "expansions" && id == "" {
		return s.expand(r, p, b)
	}
	if k == "subscriptions" {
		return s.subscription(r, p, id, op, b)
	}
	if k == "alerts" && op == "ack" && id != "" && p.allows("review:write") {
		if e := st.Acknowledge(id); e != nil {
			return errResult(e)
		}
		return 200, M{"acknowledged": true}
	}
	if k == "adjudications" || k == "decisions" && p.Audience != "" {
		return s.panel(r, p, b, k == "adjudications")
	}
	if k == "runs" && op == "attachments" {
		if p.Audience != "" || !p.satisfies(attachmentPermission) {
			return errResult(library.Denied)
		}
		var v library.Inspection
		if library.Decode(b, &v) != nil {
			return errResult(library.Invalid)
		}
		out, err := s.Store.InspectAttachment(id, v)
		if err != nil {
			return errResult(err)
		}
		return 201, M{"question": out.Question, "run": out.ID}
	}
	if k == "announcements" && id == "" {
		return s.announcement(p, b, false)
	}
	if k == "notice-imports" && id == "" && p.Role == "owner" {
		status, err := s.Ledger.Status()
		if err != nil || status.Operator.Routes["notice_csv"].Disabled || status.Preferences["notice_csv"].Disabled {
			return errResult(library.Denied)
		}
		var x struct{ CSV, Confirm string }
		if library.Decode(b, &x) != nil {
			return errResult(library.Invalid)
		}
		result, e := st.NoticeCSV(x.CSV, p.Actor, x.Confirm)
		if e != nil {
			return errResult(e)
		}
		return 200, M{"preview": result}
	}
	if k == "context" && id == "" {
		return s.thread(r, p, b)
	}
	if k == "simulations" && id == "" {
		return s.simulate(r, p, b, first)
	}
	scope := map[string]string{"example": "import:write", "imports": "import:write", "editions": "import:write", "searches": "search:local", "exports": "export:create", "decisions": "review:write", "relations": "review:write", "claims": "review:write", "notices": "review:write", "evidence": "review:write", "alerts": "review:write"}[k]
	if scope == "" || !p.allows(scope) {
		return errResult(library.Denied)
	}
	switch k {
	case "example":
		run, e := st.Example()
		if e != nil {
			return errResult(e)
		}
		return 201, M{"run": run.ID, "question": run.Question}
	case "imports":
		return s.importFile(r, p, b, file)
	case "editions":
		if op == "locate" {
			var x struct {
				Literal string `json:"literal"`
				Fold    bool   `json:"fold_layout"`
			}
			if !p.allows("passages:read") || library.Decode(b, &x) != nil || len(x.Literal) == 0 || len(x.Literal) > 2048 {
				return errResult(library.Invalid)
			}
			text, e := st.Read(id, false)
			if e != nil {
				return errResult(e)
			}
			if x.Fold {
				start, end, count := document.LocateReading(text, x.Literal)
				if count == 0 {
					return errResult(library.Missing)
				}
				if count > 1 {
					return errResult(library.Conflict)
				}
				if end-start > 2048 {
					return errResult(library.Invalid)
				}
				return 200, M{"start": start, "end": end}
			}
			start := bytes.Index(text, []byte(x.Literal))
			if start < 0 {
				return errResult(library.Missing)
			}
			if bytes.Index(text[start+1:], []byte(x.Literal)) >= 0 {
				return errResult(library.Conflict)
			}
			return 200, M{"start": start, "end": start + len(x.Literal)}
		}
		if op == "locations" {
			m, e := st.Edition(id)
			if e != nil {
				return errResult(e)
			}
			return 200, M{"edition": id, "available": m.Hash != "", "lookup": "local only"}
		}
		if op == "artifacts" {
			return s.importFile(r, p, b, file)
		}
	case "searches":
		if id == "" {
			var q library.Question
			if library.Decode(b, &q) != nil || q.ID != "" || q.Created != "" {
				return errResult(library.Invalid)
			}
			q, e := st.Save(q)
			if e != nil {
				return errResult(e)
			}
			return 201, M{"question": q.ID, "revision": q.Revision}
		}
		q, e := st.Question(id)
		if e != nil {
			return errResult(e)
		}
		if op == "preview" {
			expr, err := q.Expression()
			if err != nil {
				return errResult(err)
			}
			return 200, M{"plan": library.Digest(q), "mode": "local", "external_attempts": 0, "recipe": q.Ranking(), "expression": expr, "filters": q.Filters, "revision": q.Revision, "from": q.From, "to": q.To}
		}
		if op != "runs" {
			return errResult(library.Invalid)
		}
		var a struct {
			Mode, Base, Plan string
			Revision         int
		}
		if library.Decode(b, &a) != nil || a.Revision != 0 && a.Revision != q.Revision || a.Plan != "" && a.Plan != library.Digest(q) {
			return errResult(library.Invalid)
		}
		if a.Mode != "" && a.Mode != "local" {
			return errResult(library.Denied)
		}
		job := library.ID("job")
		if _, e = st.DB.Exec("insert into jobs values(?,'running','')", job); e != nil {
			return errResult(e)
		}
		run, e := st.Local(id, a.Base)
		if e != nil {
			st.DB.Exec("update jobs set state='failed' where id=?", job)
			return errResult(e)
		}
		if _, e = st.DB.Exec("update jobs set state='complete',run=? where id=?", run.ID, job); e != nil {
			return errResult(e)
		}
		return 202, M{"job": job, "status_url": "/v1/jobs/" + job, "run": run.ID, "state": "complete"}
	case "claims":
		return s.saveClaim(p, b)
	case "decisions", "evidence", "relations", "notices":
		var ev library.Event
		if library.Decode(b, &ev) != nil || ev.ID != "" || ev.At != "" || ev.Blind || len(ev.Resolves) != 0 || ev.Reviewer != "" {
			return errResult(library.Invalid)
		}
		ev.Kind = strings.TrimSuffix(k, "s")
		ev.Reviewer = p.Actor
		ev, e := st.Record(ev)
		if e != nil {
			return errResult(e)
		}
		return 201, M{"id": ev.ID, "revision": st.Revision()}
	case "exports":
		if id == "" {
			var x exportSelection
			var fields map[string]json.RawMessage
			if library.Decode(b, &x) != nil || json.Unmarshal(b, &fields) != nil || fields["run"] == nil ||
				fields["audience"] == nil || fields["revision"] == nil || string(fields["revision"]) == "null" ||
				(len(fields) != 3 && (len(fields) != 4 || fields["format"] == nil || x.Format == "")) {
				return errResult(library.Invalid)
			}
			out, e := prepareExport(st, x)
			if e != nil {
				return errResult(e)
			}
			x.Export = out.bundle.Request
			id = library.ID("export")
			if _, e = st.DB.Exec("insert into exports values(?,?,?,?,?,0)", id, p.Actor, library.JSON(x), out.digest, st.Now().Add(6*time.Hour).Unix()); e != nil {
				return errResult(e)
			}
			return 200, M{"export": id}
		}
		if op == "confirm" {
			var a struct{ Digest string }
			if library.Decode(b, &a) != nil {
				return errResult(library.Invalid)
			}
			// Validate both the current rights and the exact selection before
			// changing state. A stale preview cannot approve a replacement.
			var stored []byte
			var x exportSelection
			if e := st.DB.QueryRow("select params from exports where id=? and owner=? and digest=? and expires>?", id, p.Actor, a.Digest, st.Now().Unix()).Scan(&stored); e != nil || library.Decode(stored, &x) != nil {
				return errResult(library.Conflict)
			}
			if current, e := prepareExport(st, x); e != nil || current.digest != a.Digest {
				return errResult(library.Conflict)
			}
			res, e := st.DB.Exec("update exports set confirmed=1 where id=? and owner=? and digest=? and expires>?", id, p.Actor, a.Digest, st.Now().Unix())
			if e != nil {
				return errResult(e)
			}
			if n, _ := res.RowsAffected(); n != 1 {
				return errResult(library.Conflict)
			}
			return 200, M{"export": id}
		}
	}
	return errResult(library.Invalid)
}
func (s *Server) exportReply(w http.ResponseWriter, r *http.Request, p *Principal, id string) {
	if p.Audience != "" || !p.satisfies(exportPermission) {
		fail(w, 403, "scope")
		return
	}
	st := s.Store
	var data []byte
	var hash string
	var expiry int64
	var confirmed bool
	if st.DB.QueryRow("select params,digest,expires,confirmed from exports where id=? and owner=?", id, p.Actor).Scan(&data, &hash, &expiry, &confirmed) != nil {
		fail(w, 404, "not_found")
		return
	}
	if expiry <= st.Now().Unix() {
		send(w, 410, M{"id": id, "state": "expired_artifact"})
		return
	}
	var x exportSelection
	if library.Decode(data, &x) != nil {
		fail(w, 503, "integrity")
		return
	}
	artifact, e := prepareExport(st, x)
	if e != nil || artifact.digest != hash {
		fail(w, 409, "rights_or_warning_change")
		return
	}
	out := artifact.bundle
	// A repeated creation request must remain a preview even after the
	// owner confirms the separate download operation.
	if !confirmed || r.Method == "POST" && (r.URL.Path == "/v1/exports" || x.Format != "") {
		result := M{"id": id, "digest": hash, "omissions": out.Omissions, "hashes": out.Hashes, "request": out.Request}
		if artifact.bibliography != nil {
			result["bibliography"] = artifact.bibliography
			if r.Method == "POST" && r.URL.Path != "/v1/exports" {
				result["confirmed"] = true
			}
		}
		send(w, 200, result)
		return
	}
	if x.Format != "" {
		w.Header().Set("Content-Disposition", "attachment; filename=\"study.zip\"")
		w.Header().Set("Content-Type", "application/zip")
		w.Header().Set("Content-Length", strconv.Itoa(len(artifact.zip)))
		w.WriteHeader(200)
		_, _ = w.Write(artifact.zip)
		return
	}
	w.Header().Set("Content-Disposition", `attachment; filename="evidence.json"`)
	send(w, 200, out)
}
func (s *Server) importFile(r *http.Request, p *Principal, metadata, body []byte) (int, M) {
	var info struct {
		Title, Format, Version, Language, Identifier, Parent string
		Description                                          library.Description
		Rights                                               library.Rights
	}
	if len(body) == 0 || library.Decode(metadata, &info) != nil {
		return errResult(library.Invalid)
	}
	_, parent, action := parts(r.URL.Path)
	auto := info.Format == "" || info.Format == "auto"
	if auto {
		trimmed := bytes.TrimSpace(body)
		switch {
		case bytes.HasPrefix(body, []byte("%PDF-")):
			info.Format = "pdf"
		case bytes.HasPrefix(trimmed, []byte("[")):
			info.Format = "csl"
		case bytes.HasPrefix(trimmed, []byte("@")) && bytes.Contains(trimmed, []byte("{")):
			info.Format = "bibtex"
		case bytes.HasPrefix(trimmed, []byte("TY  -")):
			info.Format = "ris"
		default:
			info.Format = "text"
		}
	}
	if s.MetadataOnly && (action == "artifacts" || info.Format != "text" && info.Format != "csl") {
		return 403, M{"error": M{"code": "metadata_only"}}
	}
	var kind string
	if action == "artifacts" {
		if p.Audience != "" || !p.allows("records:read") {
			return errResult(library.Denied)
		}
		if parent == "" || info.Parent != parent || info.Format != "text" && info.Format != "pdf" {
			return errResult(library.Conflict)
		}
		base, err := s.Store.Edition(parent)
		if err != nil {
			return errResult(err)
		}
		if info.Title == "" {
			info.Title = "Local file pending comparison"
		}
		// Keep evidence lanes distinct even for a file added to a lead.
		// No title, work key, study identity, date or rights are inherited.
		kind = map[string]string{"news": "news", "discussion": "story", "data": "dataset"}[base.Lane()]
	} else if info.Parent != "" {
		return errResult(library.Invalid)
	}
	info.Rights.Reviewer = p.Actor
	info.Rights.Reviewed = s.Store.Time()
	m := library.Edition{Title: info.Title, Language: info.Language, Version: info.Version, Native: info.Identifier, Source: "local", Rights: info.Rights}
	if info.Parent != "" {
		m.Kind = kind
		m.AttachedTo = info.Parent
		m.Note = "User-provided copy · verify identity and edition separately"
	}
	if m.Native == "" {
		m.Native = library.Hash(body)
	}
	var out []library.Edition
	var e error
	describe := func(text []byte, pdf map[string]string) error {
		if info.Parent != "" || !auto && info.Title != "" && info.Description == (library.Description{}) {
			return nil
		}
		d := info.Description
		if info.Title != "" {
			d.Title = info.Title
		}
		if info.Language != "" {
			d.Language = info.Language
		}
		if info.Version != "" {
			d.Version = info.Version
		}
		if !m.Rights.Index {
			pdf = nil
		}
		return m.Describe(text, pdf, d)
	}
	switch info.Format {
	case "pdf":
		if !document.Available() || !m.Rights.Allows(s.Store.Now()) {
			return errResult(library.Denied)
		}
		doc, err := document.Read(r.Context(), document.Binary(), body, 0)
		if err != nil {
			return errResult(err)
		}
		if err := describe(doc.Text, doc.Metadata); err != nil {
			return errResult(err)
		}
		m.Media = "application/pdf"
		m.Tool = document.PDFTool
		if m.Note != "" {
			m.Note += " · "
		}
		m.Note += doc.Quality + " · visual review required"
		out, e = s.Store.Import([]library.Input{{Meta: m, Text: doc.Text, Original: body}})
	case "text":
		if err := describe(body, nil); err != nil {
			return errResult(err)
		}
		out, e = s.Store.Import([]library.Input{{Meta: m, Text: body}})
	case "bibtex", "ris":
		rows, err := exchange.Decode(info.Format, body, nil)
		if err != nil {
			return errResult(err)
		}
		out, e = s.Store.ImportBibliography(info.Format, library.JSON(rows), m.Rights)
	case "csl":
		out, e = s.Store.CSL(body, m.Rights)
	default:
		return errResult(library.Invalid)
	}
	if e != nil {
		return errResult(e)
	}
	return 201, M{"count": len(out), "edition": out[0].ID}
}
