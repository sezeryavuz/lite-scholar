package library

import (
	"database/sql"
	"encoding/json"
	"time"
	_ "time/tzdata"
)

// A subscription is a durable, simulated grant. A caller must still advance
// the synthetic clock by hand. No timer consumes a grant.
type Subscription struct {
	ID         string    `json:"id,omitempty"`
	Owner      string    `json:"owner,omitempty"`
	Library    string    `json:"library,omitempty"`
	Lineage    string    `json:"lineage,omitempty"`
	Policy     string    `json:"source_policy,omitempty"`
	SourceRun  string    `json:"source_run,omitempty"`
	Last       string    `json:"last,omitempty"`
	Period     string    `json:"period,omitempty"`
	Zone       string    `json:"zone,omitempty"`
	Attempts   int       `json:"attempts,omitempty"`
	Allowed    []string  `json:"allowed,omitempty"`
	Excluded   []string  `json:"excluded,omitempty"`
	Next       time.Time `json:"next,omitempty"`
	Expires    time.Time `json:"expires,omitempty"`
	ValidUntil time.Time `json:"valid_until,omitempty"`
	State      string    `json:"state,omitempty"`
	Grant      string    `json:"grant,omitempty"`
	Flight     string    `json:"flight,omitempty"`
	Detail     string    `json:"detail,omitempty"`
}

type Tick struct {
	ID     string    `json:"subscription,omitempty"`
	Flight string    `json:"step,omitempty"`
	At     time.Time `json:"simulated_at,omitempty"`
}

func (s *Store) Subscriptions(owner string) ([]Subscription, error) {
	rows, err := s.DB.Query("select content from checkpoint where substr(k,1,4)='sub_' order by rowid desc")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Subscription{}
	for rows.Next() {
		var sub Subscription
		var data []byte
		if rows.Scan(&data) != nil || json.Unmarshal(data, &sub) != nil || sub.Library != s.Library {
			return nil, Damaged
		}
		if owner == "" || owner == sub.Owner {
			out = append(out, sub)
		}
	}
	return out, rows.Err()
}
func (s *Store) readSubscription(id string) (Subscription, error) {
	var v Subscription
	var data []byte
	if s.DB.QueryRow("select content from checkpoint where k=? and substr(k,1,4)='sub_'", id).Scan(&data) != nil {
		return v, Missing
	}
	if json.Unmarshal(data, &v) != nil || v.Library != s.Library || v.ID != id {
		return v, Damaged
	}
	return v, nil
}

func (s *Store) Subscription(id, actor string) (Subscription, error) {
	v, err := s.readSubscription(id)
	if err != nil {
		return Subscription{}, err
	}
	if actor != v.Owner {
		return Subscription{}, Missing
	}
	return v, nil
}
func (s *Store) Register(v Subscription) (Subscription, error) {
	active, err := s.Subscriptions(v.Owner)
	if err != nil {
		return v, err
	}
	current := 0
	for _, x := range active {
		if x.State != "revoked" && s.Now().Before(x.ValidUntil) && x.Next.Before(x.Expires) {
			current++
			if x.Lineage == v.Lineage {
				return v, Conflict
			}
		}
	}
	if current >= 8 {
		return v, Capacity
	}
	if v.Library != s.Library || v.Owner == "" || v.ID != "" || v.Grant != "" || v.Attempts < 1 || v.Attempts > 48 || len(v.Allowed) == 0 || !v.Next.Before(v.Expires) || !s.Now().Before(v.ValidUntil) {
		return v, Invalid
	}
	v.ID = ID("sub")
	v.Grant = ID("grant")
	v.State = "active"
	_, err = s.DB.Exec("insert into checkpoint(k,content)values(?,?)", v.ID, JSON(v))
	return v, err
}
func (s *Store) updateSubscription(old, new Subscription) error {
	result, e := s.DB.Exec("update checkpoint set content=? where k=? and content=?", JSON(new), old.ID, JSON(old))
	if e != nil {
		return e
	}
	if n, _ := result.RowsAffected(); n != 1 {
		return Conflict
	}
	return nil
}
func (s *Store) ControlSubscription(id, actor, action string) (Subscription, error) {
	v, e := s.Subscription(id, actor)
	if e != nil {
		return v, e
	}
	old := v
	if v.State == "revoked" && action != "revoke" {
		return v, Denied
	}
	switch action {
	case "pause":
		v.State = "paused"
	case "resume":
		if v.State != "paused" || v.Grant == "" || !s.Now().Before(v.ValidUntil) || !v.Next.Before(v.Expires) || v.Flight != "" {
			return v, Denied
		}
		v.State = "active"
	case "revoke":
		v.State = "revoked"
		v.Grant = ""
	default:
		return v, Invalid
	}
	return v, s.updateSubscription(old, v)
}

func (s *Store) StartTick(v Subscription, at time.Time, headroom int) (Tick, int, error) {
	if v.State != "active" || v.Flight != "" || !s.Now().Before(v.ValidUntil) || at.Before(v.Next) || at.After(v.Expires) {
		return Tick{}, 0, Denied
	}
	sched := Schedule{ID: v.ID, Owner: v.Owner, Library: v.Library, Lineage: v.Lineage, Zone: v.Zone, Period: v.Period, Grant: v.Grant, Attempts: v.Attempts, Next: v.Next, Expires: v.Expires}
	count, e := sched.Due(at, v.Owner, s.Library, v.Grant, headroom)
	if e != nil || count == 0 {
		return Tick{}, 0, Denied
	}
	old := v
	v.Flight = ID("step")
	v.Next = sched.Next.UTC()
	v.Detail = "in progress"
	return Tick{v.ID, v.Flight, at.UTC()}, count, s.updateSubscription(old, v)
}
func (s *Store) Authorized(v Subscription, tick Tick) bool {
	current, err := s.Subscription(v.ID, v.Owner)
	return err == nil && current.State == "active" && v.Grant != "" && current.Grant == v.Grant && current.Lineage == v.Lineage && current.Flight == tick.Flight && s.Now().Before(current.ValidUntil)
}
func (s *Store) interruptSchedules(restore bool) error {
	if restore {
		// Keep the audit trail, but restored watch IDs can never dispatch.
		if _, err := s.DB.Exec("update checkpoint set k='restored_'||k where substr(k,1,6)='watch_'"); err != nil {
			return err
		}
	}
	schedules, e := s.Subscriptions("")
	if e != nil {
		return e
	}
	for _, v := range schedules {
		if v.Flight == "" && !restore {
			continue
		}
		before := v
		v.Flight = ""
		if restore {
			v.State = "revoked"
			v.Grant = ""
			v.Detail = "restore requires a new preview"
		} else if v.State != "revoked" {
			v.State = "paused"
			v.Detail = "interrupted step · check the gap before resuming"
		}
		if e = s.updateSubscription(before, v); e != nil {
			return e
		}
	}
	return nil
}

// Finish in the same transaction as the run, alerts and source checkpoints.
// A concurrent pause or revocation always wins.
func finishTick(tx *sql.Tx, run Run) error {
	if run.Tick == nil {
		return nil
	}
	var data []byte
	var v Subscription
	if tx.QueryRow("select content from checkpoint where k=?", run.Tick.ID).Scan(&data) != nil || json.Unmarshal(data, &v) != nil || v.Flight != run.Tick.Flight || v.Lineage != run.Lineage {
		return Conflict
	}
	v.Last = run.ID
	v.Flight = ""
	v.Detail = run.Status
	if !v.Next.Before(v.Expires) && v.State == "active" {
		v.State = "expired"
	}
	_, e := tx.Exec("update checkpoint set content=? where k=?", JSON(v), v.ID)
	return e
}
func (s *Store) Acknowledge(id string) error {
	result, e := s.DB.Exec("update alert set ack=1 where id=?", id)
	if e != nil {
		return e
	}
	if n, _ := result.RowsAffected(); n != 1 {
		return Missing
	}
	return nil
}

// RetireSubscriptions invalidates every outstanding authorization selected by
// the preview. Keep an in-flight step's identity until it records its gap.
func (s *Store) RetireSubscriptions(owner, expected string) error {
	list, err := s.Subscriptions(owner)
	if err != nil {
		return err
	}
	if owner == "" || Digest(list) != expected {
		return Conflict
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, before := range list {
		if before.Grant == "" || before.State == "revoked" {
			continue
		}
		next := before
		next.State = "revoked"
		next.Grant = ""
		next.Detail = "authorization retired on preference reset"
		res, err := tx.Exec("update checkpoint set content=? where k=? and content=?", JSON(next), before.ID, JSON(before))
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n != 1 {
			return Conflict
		}
	}
	return tx.Commit()
}
