// SPDX-License-Identifier: Apache-2.0
package server

import (
	"fmt"
	"testing"

	"github.com/sezeryavuz/lite-scholar/internal/library"
)

func TestFindingRequiresOriginalContext(t *testing.T) {
	c := setup(t)
	s := c.app.Store
	initial := s.Revision()
	event := library.Event{Edition: "e2", Stance: "supports", Claim: "Lower in plot A", Reason: "Observed there", Evidence: []string{"ev1"}}
	for i, modify := range []func(*library.Event){
		func(v *library.Event) { v.Run = "" },
		func(v *library.Event) { v.Kind = "decision" },
		func(v *library.Event) { v.Quote = "words" },
		func(v *library.Event) { v.Reviewer = "owner" },
		func(v *library.Event) { v.Confirm = true },
		func(v *library.Event) { v.Edition = ""; v.Stance = "unsupported" },
		func(v *library.Event) { v.Claim = " " },
		func(v *library.Event) { v.Reason = "\n\t" },
		func(v *library.Event) { v.Stance = "abstract only"; v.Evidence = nil },
		func(v *library.Event) { v.Stance = "discussion" },
		func(v *library.Event) { v.Stance = "abstract only"; v.Edition = "eb" },
	} {
		v := event
		v.Run = "s1"
		modify(&v)
		w := c.do("claims", fmt.Sprintf("case-%04d", i), string(library.JSON(v)))
		if w.Code != 422 || s.Revision() != initial {
			t.Fatal("invalid binding", i, w.Code)
		}
	}
	event.Run = "s1"
	body := string(library.JSON(event))
	if c.do("claims", "verified-1", body).Code != 201 || c.do("claims", "verified-1", body).Code != 201 || s.Revision() != initial+1 {
		t.Fatal("valid binding must append once")
	}
	event.Reason = "Different rationale"
	if c.do("claims", "verified-1", string(library.JSON(event))).Code != 409 || s.Revision() != initial+1 {
		t.Fatal("changed payload")
	}
}
