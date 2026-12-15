// Package server serves the same /v1 contract to first-party and scoped clients.
package server

import (
	"context"
	"crypto/ed25519"
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"embed"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"github.com/sezeryavuz/lite-scholar/internal/library"
	"github.com/sezeryavuz/lite-scholar/internal/policy"
	"github.com/sezeryavuz/lite-scholar/internal/provider"
	"io"
	"maps"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

//go:embed web/*
var assets embed.FS

type M = map[string]any
type Principal struct {
	approved                             map[string]approvedResearch
	watchPreview                         disclosure
	watch                                string
	abort                                context.CancelFunc
	disclosure                           disclosure
	inputs                               map[string]sessionInput
	issued                               map[string]bool
	allowedPlan, boundPolicy             string
	discovery                            *discoveryView
	reviewed                             time.Time
	thread                               provider.ThreadPreview
	binding                              *binding
	actions                              map[string]bindingReceipt
	preview, plan                        string
	planTTL                              time.Time
	Actor, Library, Role, CSRF, Audience string
	Scopes                               []string
	Expiry, Auth, Window                 time.Time
	Used                                 int
}

func (p *Principal) allows(scope string) bool {
	if p.Role == "owner" {
		return true
	}
	for _, v := range p.Scopes {
		if v == scope {
			return true
		}
	}
	return false
}

type Server struct {
	PracticeUI     bool
	MetadataOnly   bool
	RuntimeInput   func(string, string) ([]byte, error)
	Watches        bool
	Connections    *provider.Connections
	running        *runningJob
	stopping       bool
	jobError       string
	ownerKey       ed25519.PublicKey
	challenge      string
	challengeUntil time.Time
	cache          provider.MetadataCache
	flights        provider.Flights
	VolumeOK       func() bool
	generation     uint64
	pending        map[string]chan struct{}
	Lab            bool
	Announcements  bool
	Briefs         bool
	Store          *library.Store
	Ledger         *policy.Ledger
	Origin         string
	Bootstrap      string
	signing        []byte
	sessions       map[string]*Principal
	mu             sync.Mutex
	clients        chan struct{}
	uploads        chan struct{}
}

func New(st *library.Store, l *policy.Ledger, origin string) *Server {
	s := &Server{Store: st, Ledger: l, Origin: origin, Bootstrap: library.ID("login"), signing: []byte(library.ID("key")), sessions: map[string]*Principal{}, clients: make(chan struct{}, 32), uploads: make(chan struct{}, 1)}
	st.OnWithdrawal = s.cache.Clear
	return s
}
func (s *Server) issue(p Principal) string {
	tok := library.ID("access")
	s.sessions[library.Hash([]byte(tok))] = &p
	return tok
}
func (s *Server) cookie(raw string) *http.Cookie {
	return &http.Cookie{Name: "lite", Value: raw, Path: "/", SameSite: http.SameSiteStrictMode, HttpOnly: true, Secure: strings.HasPrefix(s.Origin, "https://")}
}
func (s *Server) auth(r *http.Request) (*Principal, string) {
	credentials := r.Header.Values("Authorization")
	var session *http.Cookie
	if fields := r.Header.Values("Cookie"); len(fields) > 0 {
		// Parse the entire list. A partial parse can hide a conflicting session.
		cookies, err := http.ParseCookie(strings.Join(fields, "; "))
		if err != nil {
			return nil, ""
		}
		for _, c := range cookies {
			if c.Name == "lite" {
				if session != nil {
					return nil, ""
				}
				session = c
			}
		}
	}
	bearer := len(credentials) != 0
	var raw string
	if bearer {
		if len(credentials) != 1 || session != nil {
			return nil, ""
		}
		scheme, value, ok := strings.Cut(credentials[0], " ")
		if !ok || scheme != "Bearer" || value == "" || strings.ContainsAny(value, " \t\r\n,") {
			return nil, ""
		}
		raw = value
	} else {
		if session == nil {
			return nil, ""
		}
		raw = session.Value
	}
	key := library.Hash([]byte(raw))
	for k, v := range s.sessions {
		if !v.Expiry.After(s.Store.Now()) {
			v.erase()
			if v.Role == "owner" {
				s.cache.RemoveOwner(v.Actor)
			}
			delete(s.sessions, k)
		} else {
			v.expireInputs(s.Store.Now())
			v.bound(s.Store.Now())
		}
	}
	p := s.sessions[key]
	if p == nil || p.Library != s.Store.Library || !p.Expiry.After(s.Store.Now()) || bearer != (p.CSRF == "") {
		return nil, ""
	}
	return p, key
}

type problemWriter struct{ http.ResponseWriter }

func send(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	if body, ok := v.(M); ok && status >= 400 && body["error"] != nil {
		target := w
		if observed, ok := w.(*responseStatus); ok {
			target = observed.ResponseWriter
		}
		if _, ok := target.(problemWriter); ok {
			out := maps.Clone(body)
			out["type"] = "about:blank"
			out["title"] = http.StatusText(status)
			out["status"] = status
			out["instance"] = "urn:litescholar:" + requestID(w)
			w.Header().Set("Content-Type", "application/problem+json")
			v = out
		}
	}
	w.WriteHeader(status)
	w.Write(library.Canonical(v))
}
func requestID(w http.ResponseWriter) string {
	if id := w.Header().Get("X-Request-ID"); id != "" {
		return id
	}
	return library.ID("req")
}
func fail(w http.ResponseWriter, status int, code string) {
	send(w, status, M{"error": M{"code": code, "retryable": status == 429}, "request_id": requestID(w)})
}
func failure(w http.ResponseWriter, e error) {
	switch e {
	case library.Missing, sql.ErrNoRows:
		fail(w, 404, "not_found")
	case library.Denied:
		fail(w, 403, "rights_denied")
	case library.Conflict:
		fail(w, 409, "edition_mismatch")
	case library.Unmapped:
		fail(w, 422, "unverifiable_region")
	case library.Damaged:
		fail(w, 503, "integrity_failure")
	case library.Capacity:
		fail(w, 507, "capacity")
	default:
		fail(w, 422, "invalid_input")
	}
}
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	for _, accept := range r.Header.Values("Accept") {
		for item := range strings.SplitSeq(accept, ",") {
			kind, params, err := mime.ParseMediaType(strings.TrimSpace(item))
			if err != nil || kind != "application/problem+json" {
				continue
			}
			if q, ok := params["q"]; ok {
				n, err := strconv.ParseFloat(q, 64)
				if err != nil || !(n > 0 && n <= 1) {
					continue
				}
			}
			w = problemWriter{w}
			break
		}
		if _, ok := w.(problemWriter); ok {
			break
		}
	}
	h := w.Header()
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Cache-Control", "no-store")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("X-DNS-Prefetch-Control", "off")
	h.Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self' blob:; connect-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
	host := strings.SplitN(s.Origin, "://", 2)[1]
	path := r.URL.Path
	if r.Host != host && !(r.Host == "healthcheck.railway.app" && path == "/readyz" && strings.HasPrefix(s.Origin, "https://")) {
		fail(w, 403, "host")
		return
	}
	if origin := r.Header.Get("Origin"); origin != "" && origin != s.Origin {
		fail(w, 403, "origin")
		return
	}
	if (path != "/healthz" || r.Method != "GET") && !s.mounted() {
		fail(w, 503, "unready")
		return
	}
	if r.Method == "GET" {
		switch path {
		case "/healthz", "/readyz":
			if path == "/readyz" {
				ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
				defer cancel()
				if !s.Store.Ready(ctx) || !s.Ledger.Ready(ctx) || !s.mounted() {
					fail(w, 503, "unready")
					return
				}
			}
			send(w, 200, M{"ok": true})
			return
		case "/", "/reader.js", "/desk.js", "/desk.css", "/app.js", "/connect.js", "/strategy.js", "/compare.js", "/options.js", "/discovery.js", "/attachments.js", "/announcements.js", "/findings.js", "/bibliography.js", "/page.js", "/app.css":
			typ := "text/javascript"
			switch path {
			case "/":
				path, typ = "/index.html", "text/html"
				if s.PracticeUI {
					path = "/exercise.html"
				}
			case "/app.css", "/desk.css":
				typ = "text/css"
			}
			b, e := assets.ReadFile("web" + path)
			if e != nil {
				fail(w, 404, "missing")
				return
			}
			h.Set("Content-Type", typ+"; charset=utf-8")
			w.Write(b)
			return
		}
	}
	if !strings.HasPrefix(path, "/v1/") || strings.Contains(path, "..") || strings.Contains(path, "//") || r.URL.RawPath != "" {
		fail(w, 404, "unsupported_version_or_route")
		return
	}
	if !route(r.Method, path) {
		fail(w, 404, "unsupported_version_or_route")
		return
	}
	if path == "/v1/info" {
		send(w, 200, s.identity())
		return
	}
	if path == "/v1/openapi.json" {
		send(w, 200, OpenAPI())
		return
	}
	write := r.Method != "GET"
	if write && r.URL.RawQuery != "" {
		fail(w, 422, "no_write_query")
		return
	}
	if write && r.Method != "POST" && r.Method != "DELETE" {
		fail(w, 405, "method")
		return
	}
	select {
	case s.clients <- struct{}{}:
		defer func() { <-s.clients }()
	default:
		fail(w, 429, "busy")
		return
	}
	if path == "/v1/session" && r.Method == "POST" {
		if r.Header.Get("Origin") != s.Origin {
			fail(w, 403, "origin")
			return
		}
		b, e := io.ReadAll(http.MaxBytesReader(w, r.Body, 256))
		defer clear(b)
		s.mu.Lock()
		defer s.mu.Unlock()
		if !s.mounted() || r.Context().Err() != nil || e != nil || !s.login(b) {
			fail(w, 401, "login")
			return
		}
		s.Bootstrap = ""
		now := s.Store.Now()
		p := Principal{Actor: "owner", Role: "owner", Library: s.Store.Library, CSRF: library.ID("csrf"), Auth: now, Expiry: now.Add(8 * time.Hour)}
		http.SetCookie(w, s.cookie(s.issue(p)))
		send(w, 200, M{"csrf": p.CSRF, "library": p.Library})
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.mounted() {
		fail(w, 503, "unready")
		return
	}
	p, key := s.auth(r)
	if p == nil {
		fail(w, 401, "authentication_required")
		return
	}
	now := s.Store.Now()
	if now.Sub(p.Window) >= time.Minute {
		p.Window = now
		p.Used = 0
	}
	p.Used++
	if p.Used > 240 {
		left := p.Window.Add(time.Minute).Sub(now)
		w.Header().Set("Retry-After", strconv.Itoa(max(1, int((left+time.Second-1)/time.Second))))
		fail(w, 429, "rate")
		return
	}
	if lib := r.Header.Get("X-Library"); lib != "" && lib != p.Library {
		fail(w, 403, "scope")
		return
	}
	if write && p.CSRF != "" && (r.Header.Get("Origin") != s.Origin || r.Header.Get("X-CSRF") != p.CSRF) {
		fail(w, 403, "csrf")
		return
	}
	if path == "/v1/session" {
		if !write {
			send(w, 200, M{"csrf": p.CSRF, "role": p.Role, "announcements": s.canAnnotate(p), "briefs": s.canBrief(p), "audience": p.Audience, "scopes": p.Scopes, "library": p.Library, "revision": s.Store.Revision()})
			return
		}
		if r.Method == "DELETE" {
			p.erase()
			if p.Role == "owner" {
				s.cache.RemoveOwner(p.Actor)
			}
			delete(s.sessions, key)
			c := s.cookie("")
			c.MaxAge = -1
			http.SetCookie(w, c)
			send(w, 200, M{"ended": true})
			return
		}
	}
	if strings.HasPrefix(path, "/v1/owner/") && (p.Role != "owner" || p.CSRF == "") {
		fail(w, 403, "owner_only")
		return
	}
	if !write {
		if path == "/v1/capacity" && p.allows("capacity:read") {
			space, e := s.Store.Space()
			if e != nil {
				failure(w, e)
				return
			}
			send(w, 200, space)
			return
		}
		s.get(w, r, p)
		return
	}
	if r.Method == "DELETE" && path != "/v1/owner/provider-bindings" && !(strings.HasPrefix(path, "/v1/subscriptions/") && strings.Count(path, "/") == 3) {
		fail(w, 405, "method")
		return
	}
	if !permittedWrite(p, r.Method, path) {
		fail(w, 403, "scope")
		return
	}
	if s.Store.Profile.Version == "hosted-small/1" && path != "/v1/owner/cleanup" {
		event := library.NewActivity(routeName(r.Method, path))
		observed := &responseStatus{ResponseWriter: w}
		observed.Header().Set("X-Request-ID", event.ID())
		w = observed
		defer func() {
			if s.mounted() {
				_ = s.Store.Diagnostic(event, observed.status)
			}
		}()
	}
	limit := int64(128 << 10)
	boundary := ""
	var file []byte
	if op := routeName(r.Method, path); op == "import" || op == "attach" {
		boundary = uploadBoundary(r)
		if boundary == "" {
			fail(w, 415, "multipart_required")
			return
		}
		limit = uploadLimit
		if r.ContentLength > limit {
			fail(w, 413, "body_limit")
			return
		}
		select {
		case s.uploads <- struct{}{}:
			defer func() { <-s.uploads }()
		default:
			fail(w, 429, "upload_busy")
			return
		}
	}
	// A slow upload must not prevent another session from revoking access.
	// Recheck the same grant under the coordinator lock after reading.
	actor, role, lib, csrf := p.Actor, p.Role, p.Library, p.CSRF
	b, e := func() ([]byte, error) {
		s.mu.Unlock()
		defer s.mu.Lock()
		reader := http.MaxBytesReader(w, r.Body, limit)
		if boundary != "" {
			var data []byte
			var err error
			data, file, err = readUpload(reader, boundary, r.ContentLength)
			return data, err
		}
		return io.ReadAll(reader)
	}()
	defer clear(b)
	defer clear(file)
	valid := func() bool {
		current, _ := s.auth(r)
		return s.mounted() && current == p && p.Actor == actor && p.Role == role && p.Library == lib && p.CSRF == csrf && permittedWrite(p, r.Method, path)
	}
	if !valid() || r.Context().Err() != nil {
		fail(w, 401, "authentication_required")
		return
	}
	now = s.Store.Now()
	if p.Role == "owner" && p.CSRF != "" {
		generation := s.generation
		ctx := provider.WithCallerCheck(r.Context(), func() bool { return generation == s.generation && valid() })
		r = r.WithContext(s.flights.Attach(ctx, actor, &s.mu))
	}
	if errors.Is(e, library.Invalid) {
		failure(w, e)
		return
	}
	if e != nil {
		fail(w, 413, "body_limit")
		return
	}
	if len(b) == 0 {
		b = []byte("{}")
	}
	// For multipart input b contains only the metadata declaration.
	if !library.ValidJSONEscapes(b) {
		fail(w, 422, "invalid_json")
		return
	}
	if strings.HasPrefix(path, "/v1/owner/") {
		s.owner(w, r, p, key, b)
		return
	}
	idem := r.Header.Get("Idempotency-Key")
	if len(idem) < 8 || len(idem) > 128 {
		fail(w, 422, "idempotency_key_required")
		return
	}
	var digest string
	if boundary != "" {
		digest, e = formDigest(b, file)
		if e != nil {
			failure(w, e)
			return
		}
	} else {
		var body any
		if library.Decode(b, &body) != nil {
			fail(w, 422, "invalid_json")
			return
		}
		digest = library.Digest(body)
	}
	if p.Audience != "" {
		// A newly issued grant may reuse a lab alias on another snapshot.
		// Recheck the current audience before consulting a durable receipt.
		var x struct{ Run, Edition, Stage string }
		if json.Unmarshal(b, &x) != nil || x.Run != p.Audience || x.Stage == "full text" && !p.allows("passages:read") || !s.visible(p, x.Edition) {
			fail(w, 403, "scope")
			return
		}
	}
	op := r.Method + " " + path
	args := []any{p.Actor, p.Library, op, library.Hash([]byte(idem))}
	pendingKey := library.Digest(args)
	var old string
	var status int
	var result []byte
	var expiry int64
	db := s.Store.DB
	e = db.QueryRow("select digest,status,result,expires from receipt where actor=? and library=? and action=? and key=?", args...).Scan(&old, &status, &result, &expiry)
	if e == nil && expiry > now.Unix() {
		if digest != old {
			fail(w, 409, "key_reused")
			return
		}
		if status == 0 && s.pending[pendingKey] != nil {
			done := s.pending[pendingKey]
			s.mu.Unlock()
			select {
			case <-done:
			case <-r.Context().Done():
			}
			s.mu.Lock()
			if !valid() {
				fail(w, 401, "authentication_required")
				return
			}
			if r.Context().Err() != nil {
				return
			}
			if e = db.QueryRow("select status,result from receipt where actor=? and library=? and action=? and key=?", args...).Scan(&status, &result); e != nil {
				fail(w, 503, "receipt")
				return
			}
		}
		if status == 0 {
			fail(w, 409, "outcome_uncertain")
			return
		}
		var v M
		if json.Unmarshal(result, &v) != nil {
			fail(w, 503, "receipt")
			return
		}
		// An old binding cannot authorize a new read. Check the edition
		// after a concurrent request has finished and before returning
		// cached locations or coordinates. No write is dispatched twice.
		if k, id, action := parts(path); k == "editions" && status >= 200 && status < 300 {
			if action == "metadata" {
				if saved, ok := v["edition"].(string); ok {
					if _, err := s.Store.Edition(saved); err != nil {
						failure(w, err)
						return
					}
				}
			}
			if action == "locate" {
				if _, err := s.Store.Read(id, false); err != nil {
					failure(w, err)
					return
				}
			} else if _, err := s.Store.Edition(id); err != nil {
				failure(w, err)
				return
			}
		}
		if proof, ok := v["file_review"]; ok && path == "/v1/simulations" && status == 200 {
			current, err := s.replayCopy(p, b, proof)
			if err != nil {
				failure(w, err)
				return
			}
			v["file_review"] = current
		}
		if path == "/v1/announcements" && (status == 200 || status == 201) {
			code, check := s.announcement(p, b, true)
			if code != 200 {
				send(w, code, check)
				return
			}
			if status == 200 && v["digest"] != check["digest"] {
				fail(w, 409, "stale_review")
				return
			}
		}
		if boundary != "" || path == "/v1/announcements" {
			if id, ok := v["edition"].(string); ok {
				if _, err := s.Store.Edition(id); err != nil {
					failure(w, err)
					return
				}
			}
		}
		if id, ok := v["export"].(string); ok {
			s.exportReply(w, r, p, id)
			return
		}
		send(w, status, v)
		return
	} else if e != nil && !errors.Is(e, sql.ErrNoRows) {
		fail(w, 503, "receipt")
		return
	}
	if match := r.Header.Get("If-Match"); match != "" && match != strconv.Quote(strconv.Itoa(s.Store.Revision())) {
		fail(w, 412, "stale_revision")
		return
	}
	if s.Store.Profile.Saved > 0 {
		growth := int64((len(b)+len(file))*3 + 65536)
		if path == "/v1/research" || path == "/v1/discoveries" || path == "/v1/simulations" || path == "/v1/context" || path == "/v1/expansions" || strings.HasSuffix(path, "/step") {
			growth += 32 * library.MiB
		}
		if strings.HasSuffix(path, "/runs") || strings.HasSuffix(path, "/attachments") {
			growth += 8 * library.MiB
		}
		if path == "/v1/imports" {
			growth = library.MiB
		}
		release, err := s.Store.Reserve(library.Growth{Saved: growth, Journal: min(128*library.MiB, growth+library.MiB)})
		if err != nil {
			failure(w, err)
			return
		}
		defer release()
	}
	// The persisted field uses whole UTC seconds. Round up so a subsecond
	// start never permits a duplicate write just before the 24-hour mark.
	end := now.Add(24*time.Hour + time.Second - 1).Unix()
	if _, e = db.Exec("insert or replace into receipt values(?,?,?,?,?,?,0,null)", append(args, digest, end)...); e != nil {
		fail(w, 503, "receipt")
		return
	}
	if s.pending == nil {
		s.pending = map[string]chan struct{}{}
	}
	s.pending[pendingKey] = make(chan struct{})
	defer func() { close(s.pending[pendingKey]); delete(s.pending, pendingKey) }()
	var first firstReply
	status, res := s.post(r, p, b, file, &first)
	if !s.mounted() {
		fail(w, 503, "unready")
		return
	}
	stored := res
	if review, ok := res["file_review"]; ok && path == "/v1/simulations" && status == 200 {
		stored = maps.Clone(res)
		stored["file_review"] = library.Digest(review)
	}
	if _, e = db.Exec("update receipt set status=?,result=? where actor=? and library=? and action=? and key=?", append([]any{status, library.JSON(stored)}, args...)...); e != nil {
		fail(w, 503, "receipt")
		return
	}
	if !valid() {
		fail(w, 401, "authentication_required")
		return
	}
	if id, ok := res["export"].(string); ok {
		s.exportReply(w, r, p, id)
		return
	}
	// Attach a display-only assessment after the durable receipt has been
	// written. A retry returns the prior outcome without another lookup.
	if first.locations != nil && status == 201 && p.Role == "owner" && path == "/v1/simulations" {
		res["location_review"] = first.locations
		res["transient"] = "display only"
	}
	send(w, status, res)
}
func (s *Server) cursor(id string, offset int) string {
	v := strconv.Itoa(offset)
	mac := hmac.New(sha256.New, s.signing)
	mac.Write([]byte(s.Store.Library + "|" + id + "|" + v))
	data := binary.BigEndian.AppendUint32(nil, uint32(offset))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(data))
}
func (s *Server) readCursor(filter, token string, limit int) int {
	v, e := base64.RawURLEncoding.DecodeString(token)
	if e != nil || len(v) != 36 {
		return -1
	}
	n := int(binary.BigEndian.Uint32(v))
	if n <= 0 || n >= limit || !hmac.Equal([]byte(s.cursor(filter, n)), []byte(token)) {
		return -1
	}
	return n
}

func (s *Server) mounted() bool { return s.VolumeOK == nil || s.VolumeOK() }

// Maintain only expires local state. It has no provider or scheduling authority.
func (s *Server) Maintain() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for k, p := range s.sessions {
		if !p.Expiry.After(s.Store.Now()) {
			p.erase()
			if p.Role == "owner" {
				s.cache.RemoveOwner(p.Actor)
			}
			delete(s.sessions, k)
		} else {
			p.bound(s.Store.Now())
		}
	}
	if !s.mounted() {
		return
	}
	if p, e := s.Store.Clean(""); e == nil && len(p.Items) > 0 {
		_, _ = s.Store.Clean(p.Digest)
	}
	_ = s.Store.Expire()
	s.dueWatches()
	s.constrainCache()
	_, _ = s.Store.DB.Exec("delete from receipt where expires<=?", s.Store.Now().Unix())
}
