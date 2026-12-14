package library

import (
	"encoding/json"
	"time"
)

// A missing version can be read only when the old values are present. In
// particular, absent cache and diagnostic settings are not invitations to
// apply today's retention defaults.
func priorProfile(data []byte) (Profile, error) {
	var p Profile
	if Decode(data, &p) != nil {
		return p, Damaged
	}
	if p.Version == "" {
		var fields map[string]json.RawMessage
		if json.Unmarshal(data, &fields) != nil {
			return p, Damaged
		}
		for _, name := range []string{"saved", "cache", "cache_hours", "log_bytes", "log_hours"} {
			if raw, ok := fields[name]; !ok || string(raw) == "null" {
				return p, Damaged
			}
		}
		p.Version = "legacy/1"
	}
	if !p.valid() {
		return p, Damaged
	}
	return p, nil
}

func (p Profile) valid() bool {
	if p.Saved < 0 || p.Saved > 1<<50 || p.Cache < 0 || p.Cache > 1<<50 || p.CacheHours < 0 || p.CacheHours > 24*3650 ||
		p.LogBytes < 0 || p.LogBytes > 1<<50 || p.LogHours < 0 || p.LogHours > 24*3650 {
		return false
	}
	return one(p.Version, "local/1", "hosted-small/1", "legacy/1") &&
		(p.Cache == 0 || p.CacheHours > 0) && (p.LogBytes == 0 || p.LogHours > 0)
}
func (p Profile) permits(next Profile) bool {
	if !next.valid() || p.Version != next.Version {
		return false
	}
	limit := Defaults(p.Version == "hosted-small/1")
	if next.LogHours > limit.LogHours || next.LogBytes > limit.LogBytes || next.Cache > limit.Cache || next.CacheHours > limit.CacheHours {
		return false
	}
	if limit.Saved > 0 && (next.Saved == 0 || next.Saved > limit.Saved) {
		return false
	}
	if p.Version == "legacy/1" && (p.Saved != 0 && (next.Saved > p.Saved || next.Saved == 0) ||
		next.Cache > p.Cache || next.CacheHours > p.CacheHours || next.LogBytes > p.LogBytes || next.LogHours > p.LogHours) {
		return false
	}
	return true
}

type ProfileChange struct {
	Current     Profile
	Proposed    Profile
	Before      Footprint
	After       Footprint
	Eligible    Cleanup
	PendingJobs int
	Decision    string
	Digest      string
	Applied     bool
}

func (s *Store) StoragePolicy(next Profile, confirm string) (ProfileChange, error) {
	s.intake.Lock()
	defer s.intake.Unlock()
	s.space.mu.Lock()
	defer s.space.mu.Unlock()
	var p ProfileChange
	if !s.Profile.permits(next) {
		return p, Denied
	}
	current, err := s.measure()
	if err != nil {
		return p, err
	}
	p.Current, p.Proposed = s.Profile, next
	p.Before, p.After = current, current
	p.After.Quota = next.Saved
	p.After.QuotaHeadroom = p.After.WritableHeadroom
	if next.Saved > 0 {
		p.After.QuotaHeadroom = max(0, next.Saved-current.Saved)
	}
	p.After.Pressure = p.After.class()
	p.Eligible, err = s.previewWith(next)
	if err != nil {
		return p, err
	}
	if err = s.DB.QueryRow("select count(*) from jobs where state in ('running','queued')").Scan(&p.PendingJobs); err != nil {
		return p, err
	}
	p.Decision = "Existing research is protected. The new limits apply to future admission and eligible temporary files only."
	if p.After.Pressure == "quota" || p.After.Pressure == "disk floor" {
		p.Decision = "Hold space-consuming jobs. Read, stream an export or review a deliberate withdrawal."
	}
	// Do not bind a signed decision to unrelated fluctuations on a shared
	// filesystem. Bind the pressure class and remeasure before writing.
	p.Digest = Digest([]any{s.Library, p.Current, p.Proposed, p.Before.Saved, p.Before.Pending, p.After.Pressure, p.PendingJobs, p.Eligible.Digest})
	if confirm == "" {
		return p, nil
	}
	if confirm != p.Digest || s.space.pending != 0 || p.PendingJobs != 0 {
		return p, Conflict
	}
	if current.Free < 512*MiB+2*MiB {
		return p, Capacity
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return p, err
	}
	defer tx.Rollback()
	var raw []byte
	if tx.QueryRow("select v from config where k='profile'").Scan(&raw) != nil {
		return p, Damaged
	}
	old, err := priorProfile(raw)
	if err != nil || old != p.Current {
		return p, Conflict
	}
	if old != next {
		record := map[string]any{"previous": old, "next": next, "digest": confirm, "accepted": s.Now().UTC().Format(time.RFC3339Nano), "role": "offline operator"}
		if _, err = tx.Exec("insert into config values(?,?)", "storage/"+ID("change"), JSON(record)); err != nil {
			return p, err
		}
		if _, err = tx.Exec("update config set v=? where k='profile'", JSON(next)); err != nil {
			return p, err
		}
	}
	if err = tx.Commit(); err != nil {
		return p, err
	}
	s.Profile = next
	p.Applied = true
	return p, nil
}
