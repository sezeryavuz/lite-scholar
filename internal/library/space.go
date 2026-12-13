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
}

func allocated(info os.FileInfo) int64 {
	if stat, ok := info.Sys().(*syscall.Stat_t); ok {
		return stat.Blocks * 512
	}
	return info.Size()
}
func (s *Store) measure() (Footprint, error) {
	v := Footprint{Quota: s.Profile.Saved, Free: Free(s.Root), Pending: s.space.pending}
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
		case rel == "admission.sqlite":
			v.Ledger += size
		default:
			v.Database += size
		}
		return nil
	})
	v.Saved = v.Objects + v.Ledger + v.Database + s.space.saved
	v.Pressure = v.class()
	return v, e
}
func (s *Store) Space() (Footprint, error) {
	s.space.mu.Lock()
	defer s.space.mu.Unlock()
	return s.measure()
}
func (s *Store) Reserve(g Growth) (func(), error) {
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
	s.space.saved += g.Saved
	s.space.pending += n
	return sync.OnceFunc(func() { s.space.mu.Lock(); defer s.space.mu.Unlock(); s.space.saved -= g.Saved; s.space.pending -= n }), nil
}

type Disposable struct {
	Class, Name, Reason string
	Bytes, Modified     int64
}
type Cleanup struct {
	Items       []Disposable
	Recoverable int64
	Saved       int64
	Digest      string
}

func (s *Store) preview() (Cleanup, error) {
	usage, e := s.measure()
	var p Cleanup
	if e != nil {
		return p, e
	}
	p.Saved = usage.Saved
	for _, rule := range []struct {
		dir   string
		hours int
		cap   int64
	}{{"cache", s.Profile.CacheHours, s.Profile.Cache}, {"diagnostics", s.Profile.LogHours, s.Profile.LogBytes}, {"staging", 6, 1 << 60}} {
		entries, e := os.ReadDir(filepath.Join(s.Root, rule.dir))
		if e != nil {
			return p, e
		}
		files := []Disposable{}
		var total int64
		for _, entry := range entries {
			if !entry.Type().IsRegular() {
				continue
			}
			name := entry.Name()
			if !strings.HasPrefix(name, "cache-") && !strings.HasPrefix(name, "event-") && !strings.HasPrefix(name, "draft-") && !strings.HasPrefix(name, "transfer-") && !strings.HasPrefix(name, "intake-") && !strings.HasPrefix(name, "download-") {
				continue
			}
			fi, e := entry.Info()
			if e != nil {
				return p, e
			}
			n := allocated(fi)
			total += n
			files = append(files, Disposable{rule.dir, name, "", n, fi.ModTime().UnixNano()})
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
				continue
			}
			total -= f.Bytes
			p.Recoverable += f.Bytes
			p.Items = append(p.Items, f)
		}
	}
	p.Digest = Digest(p)
	return p, nil
}
func (s *Store) Clean(confirm string) (Cleanup, error) {
	s.space.mu.Lock()
	defer s.space.mu.Unlock()
	p, e := s.preview()
	if e != nil || confirm == "" {
		return p, e
	}
	if confirm != p.Digest || s.space.pending > 0 {
		return p, Conflict
	}
	var actual int64
	for _, item := range p.Items {
		path := filepath.Join(s.Root, item.Class, item.Name)
		fi, e := os.Lstat(path)
		if e != nil || !fi.Mode().IsRegular() || fi.ModTime().UnixNano() != item.Modified || allocated(fi) != item.Bytes {
			return p, Conflict
		}
		if e = os.Remove(path); e != nil {
			return p, e
		}
		actual += item.Bytes
	}
	p.Recoverable = actual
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
