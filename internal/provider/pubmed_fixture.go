// SPDX-License-Identifier: CC0-1.0
// Authored examples only. No remote lookup is required or permitted.
package provider

import (
	"net/url"
	"strings"

	"github.com/sezeryavuz/lite-scholar/internal/library"
)

func biomedicalFixture(path string, params url.Values) string {
	if strings.HasSuffix(path, "esearch.fcgi") {
		if strings.Contains(params.Get("term"), "gölge") {
			return `{"esearchresult":{"count":"1","retstart":"0","retmax":"1","idlist":["32003"],"querytranslation":"gölge[Title/Abstract] AND sıcaklık[Title/Abstract]"}}`
		}
		return `{"esearchresult":{"count":"2","retstart":"0","retmax":"2","idlist":["32001","32002"],"querytranslation":"shade[Title/Abstract] AND (heat[Title/Abstract] OR heat stress[MeSH Terms])"}}`
	}
	rows := obj{}
	ids, _ := pubmedIDs(params.Get("id"))
	rows["uids"] = ids
	for _, id := range ids {
		r := obj{"uid": id, "source": "Field Example", "fulljournalname": "Synthetic Field Medicine",
			"authors": []obj{{"name": "A. Example", "authtype": "Author"}},
			"lang":    []string{"eng"}, "pubtype": []string{"Journal Article"}}
		switch id {
		case "32001":
			r["title"] = "Noon heat exposure under shade"
			r["pubdate"] = "2025 Nov 12"
			r["epubdate"] = "2025 Oct 1"
			r["volume"], r["issue"], r["pages"] = "12", "2", "22-28"
			r["articleids"] = []obj{{"idtype": "pubmed", "value": id}, {"idtype": "pmc", "value": "PMC3311"}, {"idtype": "doi", "value": "10.0000/field-health"}}
			r["history"] = []obj{{"pubstatus": "revised", "date": "2025/09/12 13:49"}, {"pubstatus": "pubmed", "date": "2025/11/18 06:00"}}
		case "32002":
			r["title"] = "Shade and worker heat exposure in a separate survey"
			r["pubdate"] = "2026 Apr"
			r["pubtype"] = []string{"Journal Article", "Retracted Publication"}
		case "32003":
			r["title"] = "Gölge ve sıcaklık ölçümlerinde düzeltme"
			r["pubdate"] = "2026"
			r["lang"] = []string{"tur"}
			r["pubtype"] = []string{"Published Erratum"}
		default:
			continue
		}
		rows[id] = r
	}
	return string(library.JSON(obj{"result": rows}))
}
