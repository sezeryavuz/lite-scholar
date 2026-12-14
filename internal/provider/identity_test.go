// SPDX-License-Identifier: Apache-2.0
package provider

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/sezeryavuz/lite-scholar/internal/library"
)

const versions = `{"status":"ok","records":[{"pmcid":"PMC100","doi":"10.0000/plot-a","pmid":"31001","versions":[{"pmcid":"PMC100.1","mid":"NIHMS100","current":false},{"pmcid":"PMC100.2","current":true}]}]}`

func TestVersionBinding(t *testing.T) {
	for _, q := range []struct {
		id, want   string
		manuscript bool
	}{
		{"DOI: 10.0000/PLOT-A", "PMC100.2", false},
		{"31001", "PMC100.2", false},
		{"PMC100", "PMC100.2", false},
		{"PMC100.1", "PMC100.1", true},
		{"PMC100.2", "PMC100.2", false},
		{"NIHMS100", "PMC100.1", true},
	} {
		tm, err := Translate(Query{Provider: "pmc_id", Op: "resolve", ID: q.id})
		if err != nil {
			t.Fatal(q.id, err)
		}
		p, err := Parse(tm, []byte(versions))
		if err != nil || p.Status != "ok" || len(p.Items) != 1 || p.Items[0].Version != q.want || p.Items[0].Manuscript != q.manuscript {
			t.Error(q.id, p, err)
		}
	}
	for _, id := range []string{"PMC100.3", "PMC101.2", "PMC999", "31002", "NIHMS200", "10.0000/plot-b"} {
		tm, err := Translate(Query{Provider: "pmc_id", Op: "resolve", ID: id})
		if err != nil {
			t.Fatal(id, err)
		}
		if p, e := Parse(tm, []byte(versions)); e == nil && (p.Status != "partial" || len(p.Items) > 0 && p.Items[0].Version != "") {
			t.Fatal("mismatched request", id)
		}
	}
	for _, x := range [][2]string{
		{`"current":false`, `"current":true`}, {`"current":true`, `"current":false`},
		{`"current":true`, `"current":{}`}, {`"pmcid":"PMC100.1"`, `"pmcid":"PMC100.2"`},
		{`"pmcid":"PMC100.1"`, `"pmcid":"PMC110.1"`}, {`"pmid":"31001"`, `"requested-id":"31001"`},
		{`"current":true`, `"current":true,"doi":"10.0000/another"`},
		{`"current":true`, `"current":true,"mid":"NIHMS101"`},
	} {
		tm := fixtureTemplate(t, "pmc_id", "resolve")
		p, e := Parse(tm, []byte(strings.Replace(versions, x[0], x[1], 1)))
		if e == nil && p.Status == "ok" && !p.Items[0].Manuscript {
			t.Fatalf("unsafe mapping %s", x[1])
		}
	}
}

func TestMismatchedResponseKeepsGap(t *testing.T) {
	for _, tc := range []struct{ provider, op, body string }{
		{"openalex", "locate", `{"id":"W102"}`},
		{"openalex", "related", `{"id":"W100","related_works":["https://example.org/W200"]}`},
		{"openalex", "outgoing", `{"id":"W100","referenced_works":"W102"}`},
		{"openalex", "incoming", `{"meta":{"count":1},"results":[{"id":"W102","referenced_works":["W103"]}]}`},
		{"opencitations", "incoming", `[{"oci":"10-20","citing":"doi:10.0000/plot-a","cited":"doi:10.0000/plot-b"}]`},
		{"opencitations", "outgoing", `[{"oci":"20-10","cited":"doi:10.0000/plot-a","citing":"doi:10.0000/plot-b"}]`},
		{"datacite", "resolve", `{"data":{"id":"10.0000/sensor.2","attributes":{"doi":"10.0000/sensor.1"}}}`},
		{"unpaywall", "locate", `{"doi":"10.0000/plot-b","best_oa_location":{"license":"cc-by"}}`},
		{"pmc_id", "resolve", strings.Replace(versions, "plot-a", "plot-b", 1)},
		{"pmc_cloud", "locate", `{"pmcid":"PMC100","version":1,"is_manuscript":false,"license_code":"CC0"}`},
		{"arxiv", "resolve", `<feed><entry><id>https://arxiv.org/abs/2601.00001v2v3</id><title>T</title></entry></feed>`},
		{"arxiv", "resolve", `<feed><entry><id>https://arxiv.org/abs/x/2601.00001v2</id><title>T</title></entry></feed>`},
		{"arxiv", "resolve", `<feed><entry><id>https://arxiv.org/abs/2601.00001v1</id><title>T</title></entry></feed>`},
	} {
		b, _, g := harness(t)
		tm := fixtureTemplate(t, tc.provider, tc.op)
		if tm.Credits > 0 {
			check := mustTemplate(Query{Provider: "openalex", Op: "resolve", ID: "W100"})
			if b.Call(t.Context(), grant(check, g), check).Coverage.Status != "ok" {
				t.Fatal("balance")
			}
		}
		b.Transport = round(func(r *http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(tc.body))}, nil
		})
		v := b.Call(t.Context(), grant(tm, g), tm)
		if v.Coverage.Attempts != 1 || v.Coverage.Status != "invalid" || v.Coverage.Checkpoint != "unchanged" || len(v.Page.Items) != 0 {
			t.Errorf("%s/%s %s", tc.provider, tc.op, v.Coverage.Status)
		}
	}
}

func TestProviderLinkExceptionIsLocal(t *testing.T) {
	tm := fixtureTemplate(t, "mit", "feed")
	p, e := Parse(tm, []byte(`<rss><channel><item><guid>7</guid><title>Example</title><link>https://news.ycombinator.com/item?id=7&amp;extra=x</link></item></channel></rss>`))
	if e != nil || len(p.Items) != 1 || p.Items[0].Link != "" {
		t.Fatal("external URL exception", e)
	}
	if !matchArxiv("http://arxiv.org/abs/2601.00001v2", "2601.00001") || matchArxiv("https://arxiv.org/abs/2613.00001", "") {
		t.Fatal("preprint key")
	}
}

func TestFeedKeyCannotRetainUnsafeLink(t *testing.T) {
	tm := fixtureTemplate(t, "mit", "feed")
	for _, tag := range []string{"guid", "link"} {
		raw := []byte("<rss><channel><item><title>Canopy reading</title><" + tag + ">https://example.org/trial?field=private</" + tag + "></item></channel></rss>")
		page, e := Parse(tm, raw)
		if e != nil || page.Status != "partial" || len(page.Items) != 1 || page.Items[0].Link != "" || !strings.HasPrefix(page.Items[0].ID, "redacted-") || strings.Contains(string(library.JSON(page)), "private") {
			t.Fatal("unsafe key retained", tag)
		}
	}
}
