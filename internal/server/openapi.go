package server

import (
	"encoding/json"
	"reflect"
	"strings"
	"time"

	"github.com/sezeryavuz/lite-scholar/internal/library"
	"github.com/sezeryavuz/lite-scholar/internal/policy"
	"github.com/sezeryavuz/lite-scholar/internal/provider"
)

func schema(name string) M {
	if target, ok := strings.CutSuffix(name, "?"); ok {
		return M{"anyOf": []M{schema(target), {"type": "null"}}}
	}
	if value, ok := strings.CutPrefix(name, "map:"); ok {
		return M{"type": "object", "additionalProperties": schema(value)}
	}
	if strings.HasSuffix(name, "[]") {
		return M{"type": "array", "items": schema(strings.TrimSuffix(name, "[]"))}
	}
	switch name {
	case "string", "integer", "number", "boolean", "object":
		return M{"type": name}
	case "any":
		return M{}
	}
	return M{"$ref": "#/components/schemas/" + name}
}

func fields(names string) M {
	props := M{}
	var required []string
	for _, field := range strings.Fields(names) {
		key, model, _ := strings.Cut(field, "=")
		if !strings.HasSuffix(key, "?") {
			required = append(required, key)
		}
		key = strings.TrimSuffix(key, "?")
		props[key] = schema(model)
	}
	m := M{"type": "object", "properties": props}
	if len(required) > 0 {
		m["required"] = required
	}
	return m
}

// Type-backed responses keep nested coverage, event and locator fields aligned
// with their actual JSON representation.
func describe(t reflect.Type, models M) M {
	if t == reflect.TypeFor[time.Time]() {
		return M{"type": "string", "format": "date-time"}
	}
	if t == reflect.TypeFor[json.RawMessage]() {
		return M{}
	}
	switch t.Kind() {
	case reflect.Pointer:
		return describe(t.Elem(), models)
	case reflect.String:
		return schema("string")
	case reflect.Bool:
		return schema("boolean")
	case reflect.Float32, reflect.Float64:
		return schema("number")
	case reflect.Int, reflect.Int64, reflect.Uint, reflect.Uint64:
		return schema("integer")
	case reflect.Interface:
		return M{}
	case reflect.Slice, reflect.Array:
		a := M{"type": "array", "items": describe(t.Elem(), models)}
		if t.Kind() == reflect.Array {
			a["minItems"] = t.Len()
			a["maxItems"] = t.Len()
		}
		return a
	case reflect.Map:
		return M{"type": "object", "additionalProperties": describe(t.Elem(), models)}
	case reflect.Struct:
		name := t.Name()
		if t == reflect.TypeFor[library.Description]() {
			name = "PublicationDescription"
		}
		if t == reflect.TypeFor[provider.Profile]() {
			name = "SourceProfile"
		}
		if models[name] != nil {
			return schema(name)
		}
		props := M{}
		models[name] = M{"type": "object", "properties": props}
		for i := 0; i < t.NumField(); i++ {
			f := t.Field(i)
			if !f.IsExported() {
				continue
			}
			key, options, _ := strings.Cut(f.Tag.Get("json"), ",")
			if f.Anonymous && key == "" && f.Type.Kind() == reflect.Struct {
				// encoding/json promotes fields of untagged embedded structs.
				describe(f.Type, models)
				for k, v := range models[f.Type.Name()].(M)["properties"].(M) {
					props[k] = v
				}
				continue
			}
			if key == "-" {
				continue
			}
			if key == "" {
				key = f.Name
			}
			field := describe(f.Type, models)
			switch f.Type.Kind() {
			case reflect.Map, reflect.Slice, reflect.Pointer:
				if !strings.Contains(options, "omitempty") && len(field) > 0 {
					field = M{"anyOf": []M{field, {"type": "null"}}}
				}
			}
			props[key] = field
		}
		return schema(name)
	default:
		return M{}
	}
}
func models() M {
	definitions := M{}
	for _, model := range []any{Shelf{}, Collection{}, library.Description{}, provider.Research{}, Watch{}, WatchRequest{}, claimRequest{}, linkRequest{}, library.AttachmentPage{}, library.Inspection{}, library.Brief{}, library.Findings{}, library.ReviewState{}, library.Run{}, provider.Plan{}, provider.Capability{}, library.Question{}, library.Event{}, library.Passage{}, library.Change{}, library.Edition{}, library.Bundle{}, library.Alert{}, library.Subscription{}, policy.Limits{}, provider.SourceOptions{}, provider.Scenario{}, provider.ThreadRequest{}, provider.Expansion{}, provider.ScheduleRequest{}} {
		describe(reflect.TypeOf(model), definitions)
	}
	for name, params := range map[string]string{
		"note":        "run=string edition?=string claim=string reason=string",
		"identity":    "service=string version=string metadata_only?=boolean contract=string health=string ready=string authentication=string credentials=string payable_usd=integer challenge?=string expires?=string origin?=string",
		"problem":     "type=string title=string status=integer instance=string request_id?=string error=errorDetail",
		"session":     "library=string csrf?=string announcements?=boolean briefs?=boolean role?=string revision?=integer audience?=string scopes?=string[]?",
		"client":      "run=string role?=string passages?=boolean alias?=string",
		"clientGrant": "token=string actor=string expires=string scopes=string[] role=string run=string",
		"binding":     "provider=string operation=string value?=string handle?=string confirm?=string",
		"revocation":  "actor=string", "sourceLimits": "provider=string disabled?=boolean rate?=number confirm?=string",
		"limits": "limits=Limits reset?=boolean confirm?=string", "confirmation": "confirm?=string", "withdrawal": "edition=string confirm?=string",
		"local":             "mode?=string revision?=integer plan?=string base?=string",
		"job":               "job?=string question?=string state=string run?=string status_url?=string pages_processed?=integer",
		"sessionInput":      "operation=string provider=string value?=string remove?=boolean load?=boolean",
		"researchResult":    "state=string job?=string status_url?=string run?=string question?=string total?=integer coverage_complete?=boolean sources?=Coverage[] confirm?=string expires?=string terms?=string providers?=string[] inputs?=string[] requests?=integer bytes?=integer seconds?=integer gaps?=Coverage[]? routes?=Query[] payable_usd?=integer",
		"capabilities":      "metadata_only=boolean approved_searches=integer runtime_inputs=boolean sources=Capability[] inputs_until=map:string operational_scopes=string[] payable_usd=integer discovery=boolean network=boolean",
		"watchList":         "enabled=boolean watches=Watch[]",
		"watchApproval":     "request=WatchRequest confirm?=string",
		"watchControl":      "action=string",
		"watchState":        "id=string state=string",
		"watchPreview":      "digest=string expires=string request=WatchRequest policy=string destinations=string[] retention=string[] forecast=Forecast[] remaining=Limits payable_usd=integer notice=string",
		"delegation":        "operation=string library=string minutes=integer scopes=string[] watch?=string plan?=Plan confirm?=string research?=Research[]",
		"operationalClient": "token=string actor=string expires=string scopes=string[] role=string library=string",
		"discovery":         "plan=Plan confirm?=string",
		"disclosure":        "digest=string expires=string plan=Plan destinations=string[] session_inputs=string[] forecast=Forecast[] remaining=Limits deadline_seconds=integer payable_usd=integer notice=string",
		"empty":             "", "literal": "literal=string fold_layout?=boolean", "bounds": "start=integer end=integer",
		"expiredArtifact": "id=string state=string",
		"alertPage":       "items=Alert[] next_cursor?=string",
		"notices":         "csv=string confirm?=string", "simulation": "scenario=Scenario confirm?=string",
		"context": "request=ThreadRequest confirm?=string", "expansion": "request=Expansion confirm?=string",
		"subscription": "request=ScheduleRequest confirm?=string", "step": "at?=string outages?=string[]",
		"revision": "id=string revision=integer", "saved": "question=string run=string status?=string", "questionID": "question=string revision=integer",
		"metadata": "edition=Edition warning=string identifier_warning?=string authors?=string[] subjects?=string[] bibliography?=map:string", "imported": "edition=string count=integer",
		"readingPage": "edition=string sha256=string number=integer count=integer physical=boolean start=integer end=integer text=string truncated=boolean",
		"integrity":   "sha256=string original_sha256?=string checked=boolean", "digest": "digest=string",
		"streamPreview": "digest=string hashes=map:string omissions=string[]? request=Export saved=boolean",
		"exportChoice":  "run=string audience=string revision=integer format?=string",
		"bibliography":  "format=string count=integer losses=string[] coverage_complete=boolean export_sha256=string file_sha256=string sidecar_sha256=string archive_bytes=integer",
		"exportPreview": "id=string digest=string hashes=map:string omissions=string[]? request=Export bibliography?=bibliography confirmed?=boolean",
		"errorDetail":   "code=string retryable?=boolean",
		"failure":       "request_id?=string error=errorDetail",
		"upload":        "file=string metadata=string",
	} {
		definitions[name] = fields(params)
	}
	format := M{"type": "string", "enum": []string{"bibtex", "csl", "ris"}, "description": "Optional companion format. Omit to select the original evidence file."}
	for _, name := range []string{"exportChoice", "bibliography"} {
		m := definitions[name].(M)
		m["additionalProperties"] = false
		m["properties"].(M)["format"] = format
	}
	definitions["exportChoice"].(M)["properties"].(M)["audience"] = M{"type": "string", "enum": []string{"local", "share"}}
	responseModels(definitions)
	describeClaim(definitions["claimRequest"].(M))
	definitions["sessionInput"].(M)["properties"].(M)["value"] = M{"type": "string", "writeOnly": true}
	definitions["Collection"].(M)["required"] = []string{"name", "editions"}
	research := definitions["Research"].(M)
	research["required"] = []string{"query"}
	research["additionalProperties"] = false
	plan := definitions["Plan"].(M)
	plan["required"] = []string{"mode", "pages", "question"}
	plan["properties"].(M)["mode"] = M{"type": "string", "enum": []string{"practice", "connected"}}
	plan["properties"].(M)["pages"] = M{"type": "integer", "minimum": 1, "maximum": 4}
	definitions["binding"].(M)["properties"].(M)["value"] = M{"type": "string", "writeOnly": true, "description": "Session-only synthetic input beginning with fixture-. Real credentials prohibited."}
	definitions["upload"].(M)["properties"] = M{
		"file":     M{"type": "string", "format": "binary", "description": "Local bytes, never a path or URL."},
		"metadata": M{"type": "string", "description": "UTF-8 JSON with format (auto, text, csl, pdf, bibtex or ris), optional title, description (PublicationDescription), version, language, identifier and rights. An attachment also needs parent and its own explicit rights."},
	}
	// JSON Schema oneOf requires exactly one matching shape. A preview
	// has no payload and a confirmed bundle always has a manifest.
	definitions["Bundle"].(M)["required"] = []string{"schema", "request", "payloads", "hashes", "manifest"}
	definitions["artifact"] = M{"oneOf": []M{schema("exportPreview"), schema("Bundle")}}
	page := fields("total=integer next_cursor?=string training?=boolean")
	for key, prop := range definitions["Run"].(M)["properties"].(M) {
		page["properties"].(M)[key] = prop
	}
	page["required"] = []string{"total", "coverage_complete", "hits"}
	definitions["page"] = page
	return definitions
}
func parameter(name, where, kind string, required bool) M {
	return M{"name": name, "in": where, "schema": schema(kind), "required": required}
}

func describeOperation(op operation) M {
	spec := M{"summary": op.Summary, "operationId": op.Name, "x-permission": op.Permission}
	var params []M
	if strings.Contains(op.Path, "{id}") {
		params = append(params, parameter("id", "path", "string", true))
	}
	if op.Permission == "public" || op.Permission == "bootstrap" {
		spec["security"] = []M{}
	} else {
		params = append(params, parameter("X-Library", "header", "string", false))
		if op.Permission == "owner" {
			spec["security"] = []M{{"browser": []string{}}}
		}
	}
	if op.Method != "GET" {
		browserOnly := op.Permission == "owner"
		params = append(params, parameter("Origin", "header", "string", browserOnly || op.Permission == "bootstrap"))
		if op.Permission != "bootstrap" {
			params = append(params, parameter("X-CSRF", "header", "string", browserOnly))
		}
		if !strings.HasPrefix(op.Path, "/owner/") && op.Path != "/session" {
			params = append(params, parameter("Idempotency-Key", "header", "string", true), parameter("If-Match", "header", "string", op.Name == "adjudicate"))
		}
	}
	if op.Input != "" {
		media := "application/json"
		input := schema(op.Input)
		if op.Input == "code" {
			media = "text/plain"
			input = schema("string")
		}
		if op.Input == "upload" {
			media = "multipart/form-data"
		}
		spec["requestBody"] = M{"required": op.Input != "empty", "content": M{media: M{"schema": input}}}
	}
	stream := op.Name == "streamBundle" || op.Name == "streamPreview"
	if op.Name == "streamBundle" {
		params = append(params, parameter("If-Match", "header", "string", true))
	}
	if op.Name == "brief" {
		params = append(params, parameter("If-Match", "header", "string", false))
	}
	query := map[string]string{"shelf": "text cursor lane limit", "related": "text cursor lane limit", "brief": "revision", "streamBundle": "revision audience", "streamPreview": "revision audience", "attachments": "cursor", "coverage": "compact", "snapshot": "cursor lane limit compact", "hits": "cursor lane limit compact", "compare": "base", "alertHistory": "cursor limit", "passage": "section start end", "findings": "revision", "readingPage": "number", "pageImage": "number"}[op.Name]
	for _, key := range strings.Fields(query) {
		kind := "string"
		if key == "compact" {
			kind = "boolean"
		}
		if key == "revision" || key == "limit" || key == "start" || key == "end" || key == "number" {
			kind = "integer"
		}
		p := parameter(key, "query", kind, key == "number" || stream || op.Name == "brief")
		if key == "limit" {
			p["schema"] = M{"type": "integer", "minimum": 1, "maximum": 100, "default": 25}
		}
		params = append(params, p)
	}
	if len(params) > 0 {
		spec["parameters"] = params
	}
	responses := M{"default": M{"description": "Denied, invalid or unavailable. Inspect the HTTP status and error code.", "content": M{"application/json": M{"schema": schema("failure")}}}}
	responses["default"].(M)["content"].(M)["application/problem+json"] = M{"schema": schema("problem")}
	for _, code := range strings.Fields(op.Status) {
		media := "application/json"
		result := schema(outputFor(op, code))
		if op.Output == "png" {
			media = "image/png"
			result = M{"type": "string", "format": "binary"}
		}
		responses[code] = M{"description": op.Summary, "content": M{media: M{"schema": result}}}
	}
	if op.Name == "download" {
		responses["200"].(M)["content"].(M)["application/zip"] = M{"schema": M{"type": "string", "format": "binary"}}
	}
	if op.Name == "confirmExport" || op.Name == "download" || op.Name == "export" {
		responses["410"] = M{"description": "An earlier export has expired.", "content": M{"application/json": M{"schema": M{"oneOf": []M{schema("expiredArtifact"), schema("failure")}}}}}
	}
	if op.Name == "events" {
		responses["200"].(M)["headers"] = M{"X-Review-Revision": M{"description": "Current event revision for optimistic review writes.", "schema": M{"type": "integer", "minimum": 0}}}
	}
	if op.Name == "hits" {
		responses["503"] = M{"description": "No origin succeeded or the request could not be served.", "content": M{"application/json": M{"schema": M{"anyOf": []M{schema("Run"), schema("failure")}}}}}
	}
	if op.Method == "GET" && op.Permission != "public" && op.Name != "pageImage" && op.Name != "download" && op.Name != "capacity" && op.Name != "session" {
		params = append(params, parameter("If-None-Match", "header", "string", false))
		spec["parameters"] = params
		responses["304"] = M{"description": "The authorized representation is unchanged."}
	}
	spec["responses"] = responses
	return spec
}

func OpenAPI() M {
	paths := M{}
	for _, op := range operations {
		if paths[op.Path] == nil {
			paths[op.Path] = M{}
		}
		paths[op.Path].(M)[strings.ToLower(op.Method)] = describeOperation(op)
	}
	return M{
		"openapi":    "3.1.0",
		"info":       M{"title": "LiteScholar local research API", "version": apiVersion, "description": "Local snapshots, synthetic exercises and separately enabled public discovery. Browser writes need the exact Origin and X-CSRF. Owner controls require a browser. Bearer clients have one library, expiry and limited scopes. Snapshot readers are pinned to a single run. Operational grants cover the dedicated library. Ordinary writes require an 8–128 byte Idempotency-Key for 24 hours. Use a fresh operation ID for each secret-management action."},
		"servers":    []M{{"url": "/v1"}},
		"security":   []M{{"browser": []string{}}, {"client": []string{}}},
		"components": M{"securitySchemes": M{"browser": M{"type": "apiKey", "in": "cookie", "name": "lite"}, "client": M{"type": "http", "scheme": "bearer"}}, "schemas": models()},
		"paths":      paths,
	}
}
