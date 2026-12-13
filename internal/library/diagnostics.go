// SPDX-License-Identifier: Apache-2.0
package library

import (
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

// An entry cannot carry a URL, exception string, user identifier or any
// caller-provided text. The ID is freshly generated here before dispatch.
type Activity struct {
	id, operation string
	at            time.Time
}

func NewActivity(operation string) Activity {
	if !one(operation, "bind", "disconnect", "testBinding", "clearCache", "sourceLimits", "limits", "withdraw", "grantClient", "revokeClient", "example", "import", "saveQuestion", "localPreview", "run", "locate", "attach", "saveEvidence", "saveRelation", "decide", "adjudicate", "saveClaim", "saveNotice", "importNotices", "simulate", "context", "expand", "subscribe", "pause", "resume", "step", "unsubscribe", "acknowledge", "export", "confirmExport") {
		operation = "write"
	}
	return Activity{ID("req"), operation, time.Now()}
}
func (a Activity) ID() string { return a.id }

func classOf(code int) string {
	switch code {
	case 401, 403:
		return "access"
	case 409, 412:
		return "conflict"
	case 429:
		return "rate"
	case 507:
		return "capacity"
	}
	if code >= 500 {
		return "service"
	}
	if code >= 400 {
		return "input"
	}
	return "none"
}

// Rotate only closed diagnostic files while holding the storage lock.
// Pending user work may still own temporary files in other classes.
func (s *Store) Diagnostic(a Activity, status int) error {
	if status < 100 || status > 599 || a.id == "" || a.operation == "" || a.at.IsZero() {
		return Invalid
	}
	s.space.mu.Lock()
	defer s.space.mu.Unlock()
	profile := s.Profile
	if profile.LogHours <= 0 || profile.LogBytes <= 0 {
		return nil
	}
	dir := filepath.Join(s.Root, "diagnostics")
	var fs syscall.Statfs_t
	if syscall.Statfs(dir, &fs) != nil || fs.Bsize <= 0 {
		return Capacity
	}
	block := int64(fs.Bsize)
	if block > profile.LogBytes {
		return Capacity
	}
	profile.LogBytes -= block
	plan, e := s.previewWith(profile)
	if e != nil {
		return e
	}
	if _, e = s.removeEligible(plan, "diagnostics"); e != nil {
		return e
	}
	usage, e := s.measure()
	if e != nil {
		return e
	}
	if usage.Diagnostics > profile.LogBytes || usage.Admit(Growth{Scratch: block}) != nil || usage.Pressure == "quota" {
		return Capacity
	}
	ms := time.Since(a.at).Milliseconds() / 10 * 10
	body := fmt.Sprintf("%s id=%s operation=%s status=%d class=%s duration_ms=%d storage=%q\n", s.Time(), a.id, a.operation, status, classOf(status), ms, usage.Pressure)
	path := filepath.Join(dir, "event-"+a.id)
	f, e := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL|syscall.O_NOFOLLOW, 0600)
	if e != nil {
		return e
	}
	_, e = f.WriteString(body)
	fi, stat := f.Stat()
	closeErr := f.Close()
	if e != nil || stat != nil || closeErr != nil || allocated(fi) > block || Free(s.Root)-s.space.pending < 512*MiB {
		_ = os.Remove(path)
		return Capacity
	}
	return nil
}
