// SPDX-License-Identifier: CC0-1.0
package provider

import (
	"html"
	"net/url"
	"slices"
	"strings"
)

// Every URL and record below belongs to a fictional public collection.
func instituteEnvelope(query url.Values, inner string) string {
	var keys []string
	for k := range query {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	var request strings.Builder
	for _, k := range keys {
		request.WriteString(" " + html.EscapeString(k) + `="` + html.EscapeString(query.Get(k)) + `"`)
	}
	day := max("2026-12-10", query.Get("until"))
	return `<OAI-PMH xmlns="http://www.openarchives.org/OAI/2.0/" xmlns:oai_dc="http://www.openarchives.org/OAI/2.0/oai_dc/" xmlns:dc="http://purl.org/dc/elements/1.1/"><responseDate>` + html.EscapeString(day) + `T10:00:00Z</responseDate><request` + request.String() + `>https://archive.example.org/oai</request>` + inner + `</OAI-PMH>`
}
func instituteExample(q url.Values, f Fixture) string {
	field := func(id, date, lang, title, subject string, deleted bool) string {
		status, body := "", ""
		if deleted {
			status = ` status="deleted"`
		} else {
			body = `<metadata><oai_dc:dc><dc:title>` + title + `</dc:title><dc:subject>` + subject + `</dc:subject><dc:creator>CANARY-AUTHOR</dc:creator><dc:description>CANARY-ABSTRACT</dc:description><dc:date>2024-03</dc:date><dc:language>` + lang + `</dc:language><dc:identifier>https://archive.example.org/handle/0000/` + id + `</dc:identifier><dc:identifier>10.0000/field-` + id + `</dc:identifier><dc:identifier>https://example.org/ignored.pdf</dc:identifier></oai_dc:dc></metadata>`
		}
		return `<record><header` + status + `><identifier>oai:archive.example.org:` + id + `</identifier><datestamp>` + date + `</datestamp><setSpec>field:canopy</setSpec></header>` + body + `</record>`
	}
	first := field("701", "2026-12-01", "en", "Shade over orchards", "Sensors", false)
	last := field("702", "2026-12-10", "tr", "Öğle ölçümleri", "Gölge", f.Refresh)
	result := `<error code="noRecordsMatch"/>`
	switch q.Get("verb") {
	case "Identify":
		result = `<Identify><repositoryName>Example Field Institute</repositoryName><baseURL>https://archive.example.org/oai</baseURL><protocolVersion>2.0</protocolVersion><adminEmail>fixture@example.invalid</adminEmail><earliestDatestamp>2025-01-01</earliestDatestamp><deletedRecord>persistent</deletedRecord><granularity>YYYY-MM-DD</granularity></Identify>`
	case "ListSets":
		result = `<ListSets><set><setSpec>field:canopy</setSpec><setName>Canopy observations</setName></set><set><setSpec>other</setSpec><setName>Excluded collection</setName></set></ListSets>`
	case "GetRecord":
		result = "<GetRecord>" + first + "</GetRecord>"
	case "ListRecords":
		from, to := q.Get("from"), q.Get("until")
		if q.Get("resumptionToken") == instituteCursor {
			result = `<ListRecords>` + last + `<resumptionToken cursor="2" completeListSize="3"/></ListRecords>`
			break
		}
		var items []string
		for _, row := range [][2]string{{"2026-12-01", first}, {"2026-12-05", field("703", "2026-12-05", "en", "Silt transport", "Estuary", false)}, {"2026-12-10", last}} {
			if row[0] >= from && row[0] <= to {
				items = append(items, row[1])
			}
		}
		if f.TwoPages && len(items) == 3 && from == "2026-12-01" && to == "2026-12-10" {
			items[2] = `<resumptionToken cursor="0" completeListSize="3" expirationDate="2027-02-01T00:00:00Z">field+2/</resumptionToken>`
		}
		if len(items) > 0 {
			result = "<ListRecords>" + strings.Join(items, "") + "</ListRecords>"
		}
	}
	return instituteEnvelope(q, result)
}
