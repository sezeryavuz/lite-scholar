// Package library owns the durable, single-writer research store.
package library

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	_ "github.com/mattn/go-sqlite3"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"sync"
	"syscall"
	"time"
	"unicode/utf8"
)

const MiB = 1 << 20

var (
	Invalid  = errors.New("invalid_input")
	Unmapped = errors.New("unverifiable_region")
	Denied   = errors.New("rights_denied")
	Missing  = errors.New("not_found")
	Conflict = errors.New("edition_mismatch")
	Damaged  = errors.New("integrity_failure")
	Capacity = errors.New("insufficient_capacity")
)

func Hash(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }
func ID(prefix string) string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		panic("entropy unavailable")
	}
	b[6] = b[6]&15 | 64
	b[8] = b[8]&63 | 128
	return fmt.Sprintf("%s_%x-%x-%x-%x-%x", prefix, b[:4], b[4:6], b[6:8], b[8:10], b[10:])
}

// Canonical v1 orders object keys recursively and preserves array order.
func JSON(v any) []byte {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return b
}
func Canonical(v any) []byte {
	var x any
	d := json.NewDecoder(bytes.NewReader(JSON(v)))
	d.UseNumber()
	if err := d.Decode(&x); err != nil {
		panic(err)
	}
	return append(JSON(x), '\n')
}
func Digest(v any) string { return Hash(Canonical(v)) }
func Decode(b []byte, v any) error {
	if !utf8.Valid(b) || bytes.IndexByte(b, 0) >= 0 {
		return Invalid
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	var visit func(int) error
	visit = func(depth int) error {
		if depth > 16 {
			return Invalid
		}
		tok, e := dec.Token()
		if e != nil {
			return Invalid
		}
		switch tok {
		case json.Delim('{'), json.Delim('['):
			keys := map[string]bool{}
			for dec.More() {
				if tok == json.Delim('{') {
					k, e := dec.Token()
					s, ok := k.(string)
					name := jsonField(s)
					if e != nil || !ok || keys[name] {
						return Invalid
					}
					keys[name] = true
				}
				if visit(depth+1) != nil {
					return Invalid
				}
			}
			if _, e = dec.Token(); e != nil {
				return Invalid
			}
		}
		return nil
	}
	if visit(0) != nil {
		return Invalid
	}
	if _, err := dec.Token(); err != io.EOF {
		return Invalid
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	d.DisallowUnknownFields()
	if d.Decode(v) != nil {
		return Invalid
	}
	return nil
}

type Profile struct {
	Version    string `json:"version"`
	Saved      int64  `json:"saved"`
	Cache      int64  `json:"cache"`
	CacheHours int    `json:"cache_hours"`
	LogBytes   int64  `json:"log_bytes"`
	LogHours   int    `json:"log_hours"`
}

func Defaults(host bool) Profile {
	if host {
		return Profile{"hosted-small/1", 1024 * MiB, 16 * MiB, 6, 10 * MiB, 72}
	}
	return Profile{"local/1", 0, 64 * MiB, 168, 10 * MiB, 72}
}

type Store struct {
	OnWithdrawal  func()
	intake        sync.Mutex
	space         space
	DB            *sql.DB
	Root, Library string
	Profile       Profile
	Now           func() time.Time
	lock          *os.File
	files         *os.Root
}

func (s *Store) Time() string { return s.Now().UTC().Format(time.RFC3339) }

const schema = `
create table config(k text primary key,v blob not null);
create table edition(id text primary key,family text not null,source text,native text,fingerprint text unique,meta blob not null);
create index source_idx on edition(source,native);
create index work_idx on edition(family);
create virtual table papers using fts5(title,abstract,body,tokenize='unicode61 remove_diacritics 0');
create table question(id text primary key,content blob not null);
create table run(id text primary key,q text references question(id),content blob not null);
create table event(seq integer primary key,id text unique,kind text,edition text,content blob not null);
create index event_idx on event(edition,kind);
create table revoked(id text primary key,at text);
create table receipt(actor text,library text,action text,key text,digest text,expires integer,status integer,result blob,primary key(actor,library,action,key));
create table exports(id text primary key,owner text,params blob,digest text,expires integer,confirmed integer);
create table jobs(id text primary key,state text,run text);
create table checkpoint(k text primary key,content blob);
create table alert(id text primary key,content blob,ack integer default 0);
pragma user_version=1;`

func Open(root string, host bool) (s *Store, err error) {
	root, err = filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	if err = os.MkdirAll(root, 0700); err != nil {
		return nil, err
	}
	info, e := os.Lstat(root)
	if e != nil || !info.IsDir() || info.Mode().Perm()&0077 != 0 {
		return nil, errors.New("private directory required (0700)")
	}
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		return nil, Damaged
	}
	// Reject symbolic and hard links before opening SQLite or creating child directories.
	// The private root may be reached through a system alias such as /tmp.
	if err = filepath.WalkDir(root, func(_ string, d os.DirEntry, err error) error {
		if err != nil || d.Type()&os.ModeSymlink != 0 {
			return Damaged
		}
		if !d.IsDir() {
			info, err := d.Info()
			if err != nil || !SingleFile(info) {
				return Damaged
			}
		}
		return nil
	}); err != nil {
		return nil, err
	}
	f, e := os.OpenFile(filepath.Join(root, "writer.lock"), os.O_CREATE|os.O_RDWR|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0600)
	if e != nil {
		return nil, e
	}
	if fi, err := f.Stat(); err != nil || !SingleFile(fi) {
		f.Close()
		return nil, Damaged
	}
	if syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) != nil {
		f.Close()
		return nil, errors.New("library in use")
	}
	st := &Store{Root: root, lock: f, Now: time.Now}
	defer func() {
		if err != nil {
			st.Close()
		}
	}()
	name := filepath.Join(root, "library.sqlite")
	_, stat := os.Lstat(name)
	fresh := os.IsNotExist(stat)
	if fresh {
		entries, _ := os.ReadDir(root)
		for _, v := range entries {
			if v.Name() != "writer.lock" && v.Name() != ".volume-id" {
				return nil, errors.New("unrecognized or incomplete installation")
			}
		}
	}
	if !fresh {
		if i, e := os.Lstat(name); e != nil || !SingleFile(i) {
			return nil, Damaged
		}
	}
	if host && fresh && Free(root) < 3072*MiB {
		return nil, Capacity
	}
	u := url.URL{Scheme: "file", Path: name}
	db, e := sql.Open("sqlite3", u.String()+"?_foreign_keys=on&_busy_timeout=3000&_txlock=immediate&_synchronous=FULL")
	if e != nil {
		return nil, e
	}
	st.DB = db
	db.SetMaxOpenConns(1)
	var ver int
	if e = db.QueryRow("pragma user_version").Scan(&ver); e != nil {
		return nil, Damaged
	}
	if !fresh && ver != 1 {
		return nil, errors.New("unknown database version: preserve original and review migration")
	}
	if fresh {
		st.Library = ID("lib")
		st.Profile = Defaults(host)
		tx, e := db.Begin()
		if e != nil {
			return nil, e
		}
		defer tx.Rollback()
		if _, e = tx.Exec(schema); e != nil {
			return nil, e
		}
		if _, e = tx.Exec("insert into config values('library',?),('profile',?),('migration',?)", st.Library, JSON(st.Profile), Hash([]byte(schema))); e != nil {
			return nil, e
		}
		if e = tx.Commit(); e != nil {
			return nil, e
		}
	} else {
		var profile []byte
		var check string
		if db.QueryRow("select v from config where k='library'").Scan(&st.Library) != nil || db.QueryRow("select v from config where k='profile'").Scan(&profile) != nil || db.QueryRow("select v from config where k='migration'").Scan(&check) != nil || check != Hash([]byte(schema)) {
			return nil, Damaged
		}
		st.Profile, e = priorProfile(profile)
		if e != nil {
			return nil, e
		}
	}
	for _, d := range []string{"objects/sha256", "staging", "cache", "diagnostics"} {
		if err = os.MkdirAll(filepath.Join(root, d), 0700); err != nil {
			return nil, err
		}
	}
	st.files, e = os.OpenRoot(root)
	if e != nil {
		return nil, Damaged
	}
	if e = st.recoverIntake(); e != nil {
		return nil, e
	}
	if e = st.prepareRecovery(); e != nil {
		return nil, e
	}
	if e = st.retryPurge(); e != nil {
		return nil, e
	}
	if e = st.Check(); e != nil {
		return nil, e
	}
	if e = st.interruptSchedules(false); e != nil {
		return nil, e
	}
	if _, e = db.Exec("update jobs set state='interrupted' where state in ('queued','running')"); e != nil {
		return nil, e
	}
	return st, nil
}
func (s *Store) Close() {
	if s.DB != nil {
		s.DB.Close()
	}
	if s.files != nil {
		s.files.Close()
	}
	if s.lock != nil {
		s.lock.Close()
	}
}
func (s *Store) Check() error {
	var ok string
	if s.DB.QueryRow("pragma integrity_check").Scan(&ok) != nil || ok != "ok" {
		return Damaged
	}
	if s.DB.QueryRow("pragma foreign_key_check").Scan() != sql.ErrNoRows {
		return Damaged
	}
	rows, e := s.DB.Query(`select meta from edition where (instr(meta,'"sha256"') or instr(meta,'"original"')) and id not in (select id from revoked)`)
	buf := make([]byte, 128*1024)
	checked := map[string]bool{}
	if e != nil {
		return e
	}
	defer rows.Close()
	for rows.Next() {
		var b []byte
		var m Edition
		if rows.Scan(&b) != nil || json.Unmarshal(b, &m) != nil {
			return Damaged
		}
		for _, h := range []string{m.Hash, m.Original} {
			if h == "" || checked[h] {
				continue
			}
			if !inventoryName("objects/sha256/" + h[:min(2, len(h))] + "/" + h) {
				return Damaged
			}
			f, e := s.openObject(h)
			if e != nil {
				return Damaged
			}
			hasher := sha256.New()
			n, e := io.CopyBuffer(hasher, io.LimitReader(f, 25*MiB+1), buf)
			f.Close()
			if e != nil || n > 25*MiB || hex.EncodeToString(hasher.Sum(nil)) != h {
				return Damaged
			}
			checked[h] = true
		}
	}
	return rows.Err()
}
func (s *Store) object(h string) ([]byte, error) {
	if len(h) != 64 {
		return nil, Damaged
	}
	if _, err := hex.DecodeString(h); err != nil {
		return nil, Damaged
	}
	f, err := s.openObject(h)
	if err != nil {
		return nil, Damaged
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, 25*MiB+1))
	if err != nil || len(b) > 25*MiB || Hash(b) != h {
		return nil, Damaged
	}
	return b, nil
}
func (s *Store) put(b []byte, pending *[]string) (string, error) {
	h := Hash(b)
	dest, err := s.objectPath(h, true)
	if err != nil || !s.plainDir("staging") {
		return "", Damaged
	}
	if _, err = s.files.Lstat(dest); err == nil {
		_, err = s.object(h)
		return h, err
	} else if !os.IsNotExist(err) {
		return "", Damaged
	}
	stage := "staging/intake-" + ID("file")
	f, err := s.files.OpenFile(stage, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0600)
	if err != nil {
		return "", err
	}
	defer s.files.Remove(stage)
	if err = writeBounded(f, s.Root, b); err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return "", err
	}
	if err = s.markIntake(h); err != nil {
		return "", err
	}
	*pending = append(*pending, h)
	if err = s.files.Rename(stage, dest); err != nil {
		return "", err
	}
	return h, s.syncDir(filepath.Dir(dest))
}
func Free(path string) int64 {
	var fs syscall.Statfs_t
	if syscall.Statfs(path, &fs) != nil {
		return 0
	}
	return int64(fs.Bavail) * int64(fs.Bsize)
}

// Ready checks configuration identity without creating or migrating data.
func (s *Store) Ready(ctx context.Context) bool {
	var id, migration string
	var raw []byte
	var version int
	if s.DB.QueryRowContext(ctx, "select (select v from config where k='library'),(select v from config where k='migration'),(select v from config where k='profile'),user_version from pragma_user_version").Scan(&id, &migration, &raw, &version) != nil {
		return false
	}
	if version != 1 || id == "" || id != s.Library || migration != Hash([]byte(schema)) {
		return false
	}
	profile, e := priorProfile(raw)
	s.space.mu.Lock()
	defer s.space.mu.Unlock()
	return e == nil && profile == s.Profile
}
