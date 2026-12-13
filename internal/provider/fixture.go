// SPDX-License-Identifier: CC0-1.0
// Authored offline responses. No external service is configured.
package provider

import (
	"fmt"
	"io"
	"net/http"
	"strings"
)

type Fixture struct {
	Failures map[string]int
	Refresh  bool
}

func (f Fixture) RoundTrip(r *http.Request) (*http.Response, error) {
	code := 200
	body := ""
	h := http.Header{}
	path := r.URL.Path
	host := r.URL.Hostname()
	if bad := f.Failures[host]; bad > 0 {
		code = bad
		h.Set("Retry-After", "120")
	} else {
		switch host {
		case "api.openalex.org":
			h.Set("X-RateLimit-Remaining-USD", "0.0500")
			body = `{"id":"https://openalex.org/W100","display_name":"Noon canopy temperature and shade","publication_date":"2025-12-09","language":"en","doi":"10.0000/plot-a","related_works":["W101"],"referenced_works":["W102"]}`
			if path == "/works" {
				body = `{"meta":{"count":1},"results":[` + body + `]}`
			}
		case "api.crossref.org":
			notice := ""
			if f.Refresh {
				notice = `,"updated-by":[{"type":"correction","DOI":"10.0000/notice"}]`
			}
			item := `{"DOI":"10.0000/plot-a","title":["Shade and canopy temperature in plot A"],"published":{"date-parts":[[2025,12,9]]},"language":"en","URL":"https://example.org/article/a"` + notice + `}`
			if path == "/works" {
				body = `{"status":"ok","message":{"total-results":2,"items":[` + item + `,{"DOI":"10.0000/plot-b","title":["No noon temperature difference under shade in plot B"],"language":"en","published":{"date-parts":[[2025]]},"URL":"https://example.org/article/b"}]}}`
			} else {
				body = `{"status":"ok","message":` + item + "}"
			}
		case "pmc.ncbi.nlm.nih.gov":
			if strings.Contains(path, "idconv") {
				body = `{"status":"ok","records":[{"pmcid":"PMC100","versions":[{"pmcid":"PMC100.2"}]}]}`
			} else {
				body = `<OAI-PMH><GetRecord><record><metadata><article><front><article-meta><article-id pub-id-type="pmc">100</article-id><article-version>2</article-version><title-group><article-title>Shade and canopy temperature in plot A</article-title></title-group><permissions><license href="https://creativecommons.org/publicdomain/zero/1.0/"/></permissions></article-meta></front><body><sec><title>Results</title><p>Shade reduced noon canopy temperature by 2 C in plot A.</p></sec></body></article></metadata></record></GetRecord></OAI-PMH>`
			}
		case "pmc-oa-opendata.s3.amazonaws.com":
			body = `{"pmcid":"PMC100","version":2,"is_manuscript":false,"license_code":"CC0"}`
		case "hn.algolia.com":
			item := `{"objectID":"701","title":"Shade canopy field readings","url":"https://example.org/news/1","created_at_i":1796893200}`
			if r.URL.Query().Get("tags") == "comment" {
				item = `{"objectID":"702","story_id":701,"created_at_i":1796894100}`
			}
			body = `{"page":0,"nbPages":1,"hits":[` + item + "]}"
		case "hacker-news.firebaseio.com":
			if strings.Contains(path, "newstories") {
				body = "[701,703,704,705,706,707,708,709,710,711,712,713,714,715,716]"
			} else {
				id := strings.TrimSuffix(strings.TrimPrefix(path, "/v0/item/"), ".json")
				if id == "701" {
					body = `{"id":701,"title":"Shade canopy field readings","time":1796893200,"type":"story","kids":[702,703,704,705,706,707,708,709,710,711,712,713,714,715,716]}`
				} else {
					body = fmt.Sprintf(`{"id":%s,"parent":701,"type":"comment","time":1796894100}`, id)
				}
			}
		case "www.nasa.gov", "news.mit.edu", "www.trthaber.com", "www.w3.org":
			lang, title := "en", "Shade trial and noon canopy temperatures"
			if host == "www.trthaber.com" {
				lang, title = "tr", "Gölgeleme ve öğle sıcaklığı"
			}
			body = fmt.Sprintf(`<rss version="2.0"><channel><language>%s</language><item><guid>n1</guid><title>%s</title><pubDate>Thu, 10 Dec 2026 09:00:00 +0000</pubDate><link>https://example.org/news/%s</link></item></channel></rss>`, lang, title, host)
		case "api.datacite.org":
			body = `{"data":[{"id":"10.0000/sensor.2","attributes":{"doi":"10.0000/sensor.2","titles":[{"title":"Noon sensor readings"}],"version":"2","publicationYear":2026,"url":"https://example.org/sensor"}}]}`
		default:
			code = 503
		}
	}
	return &http.Response{StatusCode: code, Header: h, Body: io.NopCloser(strings.NewReader(body)), ContentLength: int64(len(body)), Request: r}, nil
}
