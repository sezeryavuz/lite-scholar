package server

import (
	"encoding/json"
	"net/url"
	"testing"
	"time"

	"github.com/sezeryavuz/lite-scholar/internal/library"
)

func TestInboxCursor(t *testing.T) {
	c := setup(t)
	var page struct {
		Items []library.Alert
		Next  string `json:"next_cursor"`
	}
	fetch := func(query string) {
		w := c.do("alerts/stream?"+query, "", "")
		page.Next = ""
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &page) != nil {
			t.Fatal(w.Code)
		}
	}
	fetch("limit=2")
	if len(page.Items) != 2 || page.Next == "" {
		t.Fatal("page")
	}
	token := url.QueryEscape(page.Next)
	older := page.Items[1]
	expected, _, e := c.app.Store.AlertPage(0, 4)
	if e != nil || len(expected) != 4 {
		t.Fatal(e)
	}
	if w := c.do("alerts/"+older.ID+"/ack", "ack-100000", "{}"); w.Code != 200 {
		t.Fatal(w.Code)
	}
	if _, e = c.app.Store.Local("q1", "s1"); e != nil {
		t.Fatal(e)
	}
	fetch("limit=2&cursor=" + token)
	if len(page.Items) != 2 || page.Items[0].ID != expected[2].ID || page.Items[1].ID != expected[3].ID {
		t.Fatal("row drift on concurrent arrival")
	}
	for _, path := range []string{"cursor=" + token + ".", "limit=0", "limit=101", "cursor="} {
		if c.do("alerts/stream?"+path, "", "").Code != 422 {
			t.Fatal(path)
		}
	}
	other := client{c.app, c.app.issue(Principal{Actor: "other", Library: c.app.Store.Library, Scopes: []string{"records:read", "review:read"}, Expiry: time.Now().Add(time.Hour)})}
	if other.do("alerts/stream?cursor="+token, "", "").Code != 422 {
		t.Fatal("cross-principal cursor")
	}
	other.token = c.app.issue(Principal{Actor: "limited", Library: c.app.Store.Library, Audience: "s1", Scopes: []string{"records:read", "review:read"}, Expiry: time.Now().Add(time.Hour)})
	if other.do("alerts/stream", "", "").Code != 403 {
		t.Fatal("grant escaped snapshot")
	}
	fetch("limit=100")
	for _, x := range page.Items {
		if x.ID == older.ID && x.Acknowledged {
			return
		}
	}
	t.Fatal("ack lost")
}
