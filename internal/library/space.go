package library

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"
)

type Footprint struct {
	Floor, Recovery, WritableHeadroom, QuotaHeadroom, ReservedSaved                              int64
	Reservations                                                                                 Growth
	Saved, Objects, Database, Ledger, Cache, Diagnostics, Scratch, Journal, Free, Pending, Quota int64
	Pressure                                                                                     string
}
type Growth struct{ Saved, Journal, Staging, Scratch, Migration, Backup int64 }

func (g Growth) total() (int64, error) {
	total := int64(0)
	for _, n := range []int64{g.Saved, g.Journal, g.Staging, g.Scratch, g.Migration, g.Backup} {
		if n < 0 || n > 1<<50 {
			return 0, Capacity
		}
		total += n
	}
	return total, nil
}
func (v Footprint) class() string {
	if v.Free-v.Pending < 512*MiB {
		return "disk floor"
	}
	if v.Quota > 0 {
		if v.Saved >= v.Quota {
			return "quota"
		}
		if 100*v.Saved >= 95*v.Quota {
			return "critical"
		}
		if 100*v.Saved >= 80*v.Quota {
			return "warning"
		}
	}
	return "normal"
}
func (v Footprint) Admit(g Growth) error {
	n, e := g.total()
	if e != nil || v.Free-v.Pending-n < 512*MiB || v.Quota > 0 && g.Saved > v.Quota-v.Saved {
		return Capacity
	}
	return nil
}

type space struct {
	mu             sync.Mutex
	pending, saved int64
	allocations    Growth
}

func allocated(info os.FileInfo) int64 {
	if stat, ok := info.Sys().(*syscall.Stat_t); ok {
		return stat.Blocks * 512
	}
	return info.Size()
}
func (s *Store) measure() (Footprint, error) {
	v := Footprint{Floor: 512 * MiB, ReservedSaved: s.space.saved, Reservations: s.space.allocations, Quota: s.Profile.Saved, Free: Free(s.Root), Pending: s.space.pending}
	e := filepath.Walk(s.Root, func(path string, i os.FileInfo, e error) error {
		if e != nil {
			return e
		}
		if i.Mode()&os.ModeSymlink != 0 {
			return Damaged
		}
		if i.IsDir() {
			return nil
		}
		rel, _ := filepath.Rel(s.Root, path)
		size := allocated(i)
		switch {
		case strings.HasPrefix(rel, "cache/"):
			v.Cache += size
		case strings.HasPrefix(rel, "diagnostics/"):
			v.Diagnostics += size
		case strings.HasPrefix(rel, "staging/"):
			v.Scratch += size
		case strings.HasSuffix(rel, "-journal"):
			v.Journal += size
		case strings.HasPrefix(rel, "objects/"):
			v.Objects += size
		case rel == recoveryName:
			v.Recovery += size
		case rel == "admission.sqlite":
			v.Ledger += size
		default:
			v.Database += size
		}
		return nil
	})
	v.Saved = v.Objects + v.Ledger + v.Database + v.Recovery + s.space.saved
	v.WritableHeadroom = max(0, v.Free-v.Pending-v.Floor)
	v.QuotaHeadroom = v.WritableHeadroom
	if v.Quota > 0 {
		v.QuotaHeadroom = max(0, v.Quota-v.Saved)
	}
	v.Pressure = v.class()
	return v, e
}
func (s *Store) Space() (Footprint, error) {
	s.space.mu.Lock()
	defer s.space.mu.Unlock()
	return s.measure()
}
func (s *Store) Reserve(g Growth) (func(), error) {
	if s.Profile.Saved > 0 {
		v, e := s.Space()
		if e != nil {
			return nil, e
		}
		if v.Pending == 0 && one(v.Pressure, "critical", "quota", "disk floor") {
			plan, e := s.Clean("")
			if e != nil {
				return nil, e
			}
			if len(plan.Items) > 0 {
				if _, e = s.Clean(plan.Digest); e != nil {
					return nil, e
				}
			}
		}
	}
	s.space.mu.Lock()
	defer s.space.mu.Unlock()
	v, e := s.measure()
	if e != nil {
		return nil, e
	}
	if e = v.Admit(g); e != nil {
		return nil, e
	}
	n, _ := g.total()
	return s.reserveLocked(g, n), nil
}

func (s *Store) reserveLocked(g Growth, n int64) func() {
	s.space.allocations.adjust(g, 1)
	s.space.saved += g.Saved
	s.space.pending += n
	return sync.OnceFunc(func() {
		s.space.mu.Lock()
		defer s.space.mu.Unlock()
		s.space.allocations.adjust(g, -1)
		s.space.saved -= g.Saved
		s.space.pending -= n
	})
}

func (g *Growth) adjust(add Growth, factor int64) {
	g.Saved += add.Saved * factor
	g.Journal += add.Journal * factor
	g.Staging += add.Staging * factor
	g.Scratch += add.Scratch * factor
	g.Migration += add.Migration * factor
	g.Backup += add.Backup * factor
}

type Disposable struct {
	Name                 string `json:"-"`
	Class, Reason, Token string
	Bytes, Modified      int64
}

func eligibleName(dir, name string) bool {
	prefixes := map[string][]string{"cache": {"cache-"}, "diagnostics": {"event-"}, "staging": {"draft-", "download-", "intake-", "transfer-"}}
	for _, prefix := range prefixes[dir] {
		if strings.HasPrefix(name, prefix) && len(name) > len(prefix) {
			return true
		}
	}
	return false
}
func disposableFile(dir, name string, info os.FileInfo) (Disposable, bool) {
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || !info.Mode().IsRegular() || stat.Nlink != 1 || int(stat.Uid) != os.Geteuid() || !eligibleName(dir, name) {
		return Disposable{}, false
	}
	fingerprint := Digest([]any{dir, name, stat.Dev, stat.Ino, info.Size(), info.Mode()})
	return Disposable{Name: name, Class: dir, Token: fingerprint, Bytes: allocated(info), Modified: info.ModTime().UnixNano()}, true
}

type Cleanup struct {
	Items       []Disposable
	ByClass     map[string]int64
	Excluded    int
	Protected   []string
	Reclaimed   int64
	Removed     int
	Failures    int
	Recoverable int64
	Saved       int64
	Digest      string
}

func (s *Store) previewWith(profile Profile) (Cleanup, error) {
	usage, e := s.measure()
	var p Cleanup
	if e != nil {
		return p, e
	}
	p.Saved = usage.Saved
	p.ByClass = map[string]int64{}
	p.Protected = []string{"saved research and decisions", "permission and deletion records", "quota ledger and active reservations", "backups and recovery journal", "unrecognized entries"}
	for _, rule := range []struct {
		dir   string
		hours int
		cap   int64
	}{{"cache", profile.CacheHours, profile.Cache}, {"diagnostics", profile.LogHours, profile.LogBytes}, {"staging", 6, 1 << 60}} {
		entries, e := os.ReadDir(filepath.Join(s.Root, rule.dir))
		if e != nil {
			return p, e
		}
		files := []Disposable{}
		var total int64
		for _, entry := range entries {
			fi, e := entry.Info()
			if e != nil {
				return p, e
			}
			file, ok := disposableFile(rule.dir, entry.Name(), fi)
			if !ok {
				p.Excluded++
				continue
			}
			total += file.Bytes
			files = append(files, file)
		}
		sort.Slice(files, func(i, j int) bool {
			if files[i].Modified == files[j].Modified {
				return files[i].Name < files[j].Name
			}
			return files[i].Modified < files[j].Modified
		})
		for _, f := range files {
			switch {
			case s.Now().Sub(time.Unix(0, f.Modified)) >= time.Duration(rule.hours)*time.Hour:
				f.Reason = "expiry"
			case total > rule.cap:
				f.Reason = "size"
			case rule.dir == "staging" && (strings.HasPrefix(f.Name, "intake-") || strings.HasPrefix(f.Name, "transfer-")) && s.space.pending == 0:
				f.Reason = "abandoned"
			default:
				p.Excluded++
				continue
			}
			total -= f.Bytes
			p.Recoverable += f.Bytes
			p.ByClass[f.Class] += f.Bytes
			p.Items = append(p.Items, f)
		}
	}
	p.Digest = Digest([]any{s.Library, profile, p})
	return p, nil
}
func (s *Store) Clean(confirm string) (Cleanup, error) {
	s.space.mu.Lock()
	defer s.space.mu.Unlock()
	p, e := s.previewWith(s.Profile)
	if e != nil || confirm == "" {
		return p, e
	}
	if confirm != p.Digest || s.space.pending > 0 {
		return p, Conflict
	}
	for _, item := range p.Items {
		path := filepath.Join(s.Root, item.Class, item.Name)
		fi, e := os.Lstat(path)
		if e != nil {
			p.Failures++
			return p, Conflict
		}
		current, ok := disposableFile(item.Class, item.Name, fi)
		if !ok || current.Token != item.Token || current.Modified != item.Modified || current.Bytes != item.Bytes {
			p.Failures++
			return p, Conflict
		}
		if e = os.Remove(path); e != nil {
			p.Failures++
			return p, e
		}
		p.Reclaimed += item.Bytes
		p.Removed++
	}
	return p, nil
}
func (s *Store) Diagnostic(status int, duration time.Duration) error {
	if status < 100 || status > 599 {
		return Invalid
	}
	body := fmt.Sprintf("%s %d %dms\n", s.Time(), status, duration.Milliseconds()/10*10)
	path := filepath.Join(s.Root, "diagnostics", ID("event")+"-status")
	path = filepath.Join(s.Root, "diagnostics", "event-"+filepath.Base(path))
	if e := os.WriteFile(path, []byte(body), 0600); e != nil {
		return e
	}
	p, e := s.Clean("")
	if e == nil && len(p.Items) > 0 {
		_, e = s.Clean(p.Digest)
	}
	return e
}
