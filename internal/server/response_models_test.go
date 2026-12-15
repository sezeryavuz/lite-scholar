// SPDX-License-Identifier: Apache-2.0
package server

import (
	"encoding/json"
	"fmt"
	"math"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/sezeryavuz/lite-scholar/internal/library"
)

// Exercise the subset emitted by the reference generator on actual server
// responses. Check for undocumented response fields as well as missing ones.
// Failed checks name the route and field only, never a token or response.
type responseCheck struct{ models M }

func (c responseCheck) validate(value any, model M, path string) error {
	fail := func() error { return fmt.Errorf("response contract mismatch at %s", path) }
	if ref, ok := model["$ref"].(string); ok {
		target, ok := c.models[strings.TrimPrefix(ref, "#/components/schemas/")].(M)
		if !ok {
			return fail()
		}
		return c.validate(value, target, path)
	}
	for _, key := range []string{"anyOf", "oneOf", "allOf"} {
		if cases, ok := model[key].([]any); ok {
			count := 0
			for _, alt := range cases {
				if c.validate(value, alt.(M), path) == nil {
					count++
				}
			}
			if count == 0 || key == "oneOf" && count != 1 || key == "allOf" && count != len(cases) {
				return fail()
			}
			return nil
		}
	}
	switch model["type"] {
	case "null":
		if value != nil {
			return fail()
		}
	case "string":
		if _, ok := value.(string); !ok {
			return fail()
		}
	case "boolean":
		if _, ok := value.(bool); !ok {
			return fail()
		}
	case "integer", "number":
		n, ok := value.(float64)
		if !ok || model["type"] == "integer" && math.Trunc(n) != n {
			return fail()
		}
	case "array":
		list, ok := value.([]any)
		if !ok {
			return fail()
		}
		for _, item := range list {
			if e := c.validate(item, model["items"].(M), path+"[]"); e != nil {
				return e
			}
		}
	case "object":
		fields, ok := value.(M)
		if !ok {
			return fail()
		}
		required, _ := model["required"].([]any)
		for _, k := range required {
			if _, ok := fields[k.(string)]; !ok {
				return fmt.Errorf("missing response key %s.%s", path, k)
			}
		}
		properties, _ := model["properties"].(M)
		mapType, _ := model["additionalProperties"].(M)
		for key, item := range fields {
			schema, _ := properties[key].(M)
			nested := path + "." + key
			if schema == nil {
				if mapType == nil && properties != nil {
					return fmt.Errorf("unexpected response field in %s", path)
				}
				schema = mapType
				nested = path + "[*]"
			}
			if e := c.validate(item, schema, nested); e != nil {
				return e
			}
		}
	case nil: // json.RawMessage can hold arbitrary user-authored CSL fields.
	default:
		return fail()
	}
	return nil
}

func TestStructuredResponses(t *testing.T) {
	var spec M
	if json.Unmarshal(library.JSON(OpenAPI()), &spec) != nil {
		t.Fatal("invalid reference")
	}
	c := responseCheck{spec["components"].(M)["schemas"].(M)}
	schemaAt := func(name, status string) M {
		t.Helper()
		for _, op := range operations {
			if name == op.Name {
				v := spec["paths"].(M)[op.Path].(M)[strings.ToLower(op.Method)].(M)
				return v["responses"].(M)[status].(M)["content"].(M)["application/json"].(M)["schema"].(M)
			}
		}
		t.Fatal("missing operation", name)
		return nil
	}
	for _, op := range operations {
		if op.Name != "contract" && op.Output == "object" {
			t.Error("untyped response", op.Name)
		}
	}
	s := setup(t).app
	s.Lab = true
	a := manage(t, s)
	checked := 0
	read := func(name, code string, w *httptest.ResponseRecorder) any {
		t.Helper()
		var data any
		if fmt.Sprint(w.Code) != code || json.Unmarshal(w.Body.Bytes(), &data) != nil {
			t.Fatalf("%s returned %d", name, w.Code)
		}
		if e := c.validate(data, schemaAt(name, code), name); e != nil {
			t.Fatal(e)
		}
		checked++
		return data
	}

	for _, v := range [][2]string{
		{"capabilities", "capabilities"}, {"usage", "usage"}, {"questions", "searches"}, {"question", "searches/q1"}, {"listRuns", "searches/q1/runs"},
		{"subscriptions", "subscriptions"}, {"alerts", "alerts"}, {"alertHistory", "alerts/stream"},
		{"snapshot", "runs/s1"}, {"hits", "runs/s1/hits?limit=1"}, {"compare", "runs/s1/diff?base=s0"}, {"events", "runs/s1/reviews"},
		{"readingPage", "editions/e2/reading?number=1"}, {"integrity", "editions/e2/integrity"}, {"passage", "editions/e2/passages?section=Results"},
		{"streamPreview", fmt.Sprintf("runs/s1/stream-preview?revision=%d&audience=local", s.Store.Revision())},
		{"session", "session"}, {"collection", "collections"}, {"capacity", "capacity"}, {"catalog", "providers"},
		{"arrivals", "owner/discovery"}, {"settings", "owner/providers"}, {"panel", "runs/s1/screening"},
		{"edition", "editions/e2"}, {"evidence", "evidence/ev1"}, {"coverage", "runs/s1/coverage"},
		{"routeOptions", "owner/route-options/q1"}, {"findings", "runs/s1/findings"}, {"reviewState", "runs/s1/review-state"},
	} {
		read(v[0], "200", a.request("GET", v[1], "", nil))
	}
	request := func(method, name, path, code string, v M) M {
		t.Helper()
		w := a.request(method, path, library.ID("key"), strings.NewReader(string(library.JSON(v))))
		return read(name, code, w).(M)
	}
	post := func(name, path string, v M) M { t.Helper(); return request("POST", name, path, "200", v) }
	request("POST", "saveClaim", "claims", "201", M{"run": "s1", "edition": "e2", "claim": "Only the measured plot", "reason": "One observation", "stance": "mixed", "conditions": "Noon, plot A", "methods": "Calibration uncertain", "note": "Local note", "evidence": []string{"ev1"}})
	read("findings", "200", a.request("GET", "runs/s1/findings", "", nil))
	s.Briefs = true
	read("brief", "200", a.request("GET", fmt.Sprintf("owner/brief/s1?revision=%d", s.Store.Revision()), "", nil))
	s.Briefs = false
	newRun := request("POST", "run", "searches/q1/runs", "202", M{})
	read("job", "200", a.request("GET", "jobs/"+newRun["job"].(string), "", nil))
	export := post("export", "exports", M{"audience": "local", "run": "s1", "revision": s.Store.Revision()})
	url := "exports/" + export["id"].(string)
	read("download", "200", a.request("GET", url, "", nil))
	post("confirmExport", url+"/confirm", M{"digest": export["digest"]})
	read("download", "200", a.request("GET", url, "", nil))
	for _, format := range []string{"ris", "bibtex", "csl"} {
		archive := post("export", "exports", M{"audience": "share", "run": "s1", "revision": s.Store.Revision(), "format": format})
		path := "exports/" + archive["id"].(string)
		read("download", "200", a.request("GET", path, "", nil))
		post("confirmExport", path+"/confirm", M{"digest": archive["digest"]})
	}
	post("importNotices", "notice-imports", M{"csv": "edition,action,date,reporter,link\ne2,concern,2025-01-01,Example registry,\n"})
	post("locations", "editions/e2/locations", M{})
	checkManualPostSchemas(t, read)
	added, err := s.Store.Import([]library.Input{{Meta: library.Edition{Source: "local", Native: "checked-file", Title: "Different account", Version: "2", Rights: library.ExampleRights(), AttachedTo: "e2"}, Text: []byte("Fictional note.")}})
	if err != nil {
		t.Fatal(err)
	}
	index := read("attachments", "200", a.request("GET", "editions/e2/artifacts", "", nil)).(M)
	proposalFile := index["items"].([]any)[0].(M)
	compared := request("POST", "inspectAttachment", "runs/s1/attachments", "201", M{"edition": added[0].ID, "parent": "e2", "digest": proposalFile["digest"]})
	page := read("snapshot", "200", a.request("GET", "runs/"+compared["run"].(string), "", nil)).(M)
	if page["attachment"] != added[0].ID || page["mode"] != "attachment" {
		t.Fatal("wrong local comparison")
	}
	post("localPreview", "searches/q1/preview", M{})
	post("cleanup", "owner/cleanup", M{})
	apply := func(name, path string, body M) {
		t.Helper()
		body["confirm"] = post(name, path, body)["digest"]
		post(name, path, body)
	}
	apply("clearCache", "owner/cache", M{})
	post("withdraw", "owner/withdraw", M{"edition": "e2"})
	apply("sourceLimits", "owner/source-limits", M{"provider": "trt", "disabled": true})
	status, e := s.Ledger.Status()
	if e != nil {
		t.Fatal(e)
	}
	apply("limits", "owner/limits", M{"limits": status.Limits})
	bound := post("bind", "owner/provider-bindings", M{"provider": "openalex", "operation": library.ID("op"), "value": "fixture-contract-only"})
	read("settings", "200", a.request("GET", "owner/providers", "", nil))
	probe := M{"provider": "openalex", "operation": library.ID("op"), "handle": bound["handle"]}
	preview := post("testBinding", "owner/provider-test", probe)
	probe["operation"] = library.ID("op")
	probe["confirm"] = preview["confirm"]
	post("testBinding", "owner/provider-test", probe)
	request("DELETE", "disconnect", "owner/provider-bindings", "200", M{"provider": "openalex", "operation": library.ID("op"), "handle": bound["handle"]})
	post("revokeClient", "owner/revoke-client", M{"actor": "test-only"})
	input := M{"scenario": M{"sources": []string{"crossref", "datacite", "unpaywall", "hn_search", "nasa"}}}
	review := post("simulate", "simulations", input)
	read("arrivals", "200", a.request("GET", "owner/discovery", "", nil))
	input["confirm"] = review["digest"]
	result := request("POST", "simulate", "simulations", "201", input)
	if result["location_review"] == nil {
		t.Fatal("missing first-response example")
	}
	if c.validate(result, schemaAt("simulate", "200"), "preview") == nil || c.validate(review, schemaAt("simulate", "201"), "confirmation") == nil {
		t.Fatal("interchanged previews and receipts")
	}
	run := result["run"].(string)
	snap := read("snapshot", "200", a.request("GET", "runs/"+run, "", nil)).(M)
	seed := ""
	for _, item := range snap["hits"].([]any) {
		hit := item.(M)
		if hit["source"] == "crossref" && hit["native"] == "10.0000/plot-a" {
			seed = hit["edition"].(string)
			break
		}
	}
	selected := M{"scenario": M{"base": run, "from_edition": seed, "sources": []string{"pmc_id", "pmc"}, "copy": true}}
	filePlan := post("simulate", "simulations", selected)
	proof, ok := filePlan["file_review"].(M)
	if !ok || proof["from_edition"] != seed || proof["pmcid"] != "PMC100.2" || proof["format"] != "JATS" || proof["file_action"] != "transfer" {
		t.Fatal("unbound review")
	}
	selected["confirm"] = filePlan["digest"]
	copied := request("POST", "simulate", "simulations", "201", selected)
	copyID := copied["run"].(string)
	linked := read("snapshot", "200", a.request("GET", "runs/"+copyID, "", nil)).(M)
	if linked["copy_from"] != seed || linked["mode"] != "copy" || linked["base"] != run {
		t.Fatal("detached copy")
	}
	read("coverage", "200", a.request("GET", "runs/"+copyID+"/coverage", "", nil))
	delete(selected, "confirm")
	local := post("simulate", "simulations", selected)
	if local["file_review"].(M)["file_action"] != "reuse" || local["budget"].(M)["confirmed_files"] != float64(0) || local["digest"] == filePlan["digest"] {
		t.Error("unreviewed repeat transfer")
	}
	selected["confirm"] = local["digest"]
	request("POST", "simulate", "simulations", "201", selected)
	post("context", "context", M{"request": M{"run": run, "mode": "recent"}})
	post("expand", "expansions", M{"request": M{"run": run, "provider": "opencitations", "seeds": []string{seed}, "hops": 1}})
	proposal := M{"request": M{"run": run, "hour": 8, "attempts": 4, "period": "daily", "zone": "UTC"}}
	proposal["confirm"] = post("subscribe", "subscriptions", proposal)["digest"]
	subscription := request("POST", "subscribe", "subscriptions", "201", proposal)
	path := "subscriptions/" + subscription["subscription"].(string)
	read("subscriptions", "200", a.request("GET", "subscriptions", "", nil))
	post("pause", path+"/pause", M{})
	post("resume", path+"/resume", M{})
	request("DELETE", "unsubscribe", path, "200", M{})
	request("POST", "delegate", "owner/operational-clients", "201", M{"library": s.Store.Library, "scopes": []string{"records:read", "search:local"}, "operation": library.ID("grant"), "minutes": 5})
	plan := M{"plan": M{"mode": "practice", "question": "q1", "pages": 1}}
	plan["confirm"] = post("discover", "discoveries", plan)["digest"]
	request("POST", "discover", "discoveries", "202", plan)
	s.mu.Lock()
	active := s.running
	s.mu.Unlock()
	if active != nil {
		<-active.done
	}
	incorrect := M{"library": "example", "profile": false}
	if c.validate(incorrect, schemaAt("collection", "200"), "collection") == nil {
		t.Fatal("wrong type accepted")
	}
	incorrect = M{"action": "test", "mode": "simulated", "configured": true, "value": "unexpected"}
	if c.validate(incorrect, schemaAt("bind", "200"), "bind") == nil {
		t.Fatal("undocumented response value")
	}
	apply("withdraw", "owner/withdraw", M{"edition": "e2"})
	request("DELETE", "logout", "session", "200", M{})
	var expired any
	denied := a.request("GET", "owner/providers", "", nil)
	if denied.Code != 401 || json.Unmarshal(denied.Body.Bytes(), &expired) != nil || c.validate(expired, schemaAt("settings", "default"), "settings") != nil {
		t.Fatal("expired principal")
	}
	checked++
	t.Logf("%d response checks and four negative controls", checked)
}
