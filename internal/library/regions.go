// SPDX-License-Identifier: Apache-2.0
package library

// Region links point backwards in the review log. The same structural
// check runs against the stored event index and the exported event order.
func regionLinks(v Event, earlier func(string) (Event, bool)) bool {
	if len(v.Regions) == 0 {
		return true
	}
	l := v.Locator
	if v.Kind != "evidence" || l == nil || len(l.Box) != 4 || v.Original == "" || len(v.Regions) > 8 {
		return false
	}
	hidden := v.Quote == "" && !v.Confirm
	if !hidden && l.Table == "" {
		return false
	}
	keys := map[string]bool{}
	for _, id := range v.Regions {
		if id == "" || id == v.ID || keys[id] {
			return false
		}
		keys[id] = true
		prior, ok := earlier(id)
		p := prior.Locator
		if !ok || prior.ID != id || prior.Kind != "evidence" || prior.Edition != v.Edition ||
			prior.Original != v.Original || prior.Hash != v.Hash || p == nil || len(p.Box) != 4 ||
			p.Page == l.Page || p.Table != l.Table || hidden != (prior.Quote == "" && !prior.Confirm) {
			return false
		}
	}
	return true
}

func (s *Store) Event(id string) (Event, error) {
	v, seq, e := s.readEvent(id)
	if e != nil {
		return Event{}, e
	}
	if !s.linkedCells(v, seq) {
		return Event{}, Conflict
	}
	return v, nil
}

// Recheck each unique referenced region, including earlier parts of a
// continued table. Descending sequence numbers reject cycles and forward
// references. A new record has not yet received its sequence number.
func (s *Store) linkedCells(root Event, sequence int) bool {
	if len(root.Regions) == 0 {
		return true
	}
	type entry struct {
		v   Event
		seq int
	}
	stack := []entry{{root, sequence}}
	visited := map[string]entry{}
	for len(stack) > 0 {
		item := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		ok := regionLinks(item.v, func(id string) (Event, bool) {
			child, seen := visited[id]
			if !seen {
				var err error
				child.v, child.seq, err = s.readEvent(id)
				if err != nil {
					return Event{}, false
				}
				visited[id] = child
				stack = append(stack, child)
			}
			return child.v, item.seq == 0 || child.seq < item.seq
		})
		if !ok {
			return false
		}
	}
	return true
}
