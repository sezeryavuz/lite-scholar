// SPDX-License-Identifier: CC0-1.0
// Authored offline responses. No external service is configured.
package provider

import (
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"strings"
)

type Fixture struct {
	Extended   bool
	Failures   map[string]int
	Refresh    bool
	ChangedPDF bool
	TwoPages   bool
	Gap        string
}

func (f Fixture) RoundTrip(r *http.Request) (*http.Response, error) {
	code := 200
	body := ""
	h := http.Header{}
	path := r.URL.Path
	host := r.URL.Hostname()
	if f.Gap != "" && f.Gap == host && (r.URL.Query().Get("page") == "1" || r.URL.Query().Get("cursor") == "continued" || r.URL.Query().Get("cursor") == "result-2" || r.URL.Query().Get("resumptionToken") == "catalogue+2/") {
		code = 429
		h.Set("Retry-After", "120")
	} else if bad := f.Failures[host]; bad > 0 {
		code = bad
		h.Set("Retry-After", "120")
	} else {
		switch host {
		case "api.openalex.org":
			h.Set("X-RateLimit-Remaining-USD", "0.0500")
			body = `{"id":"https://openalex.org/W100","display_name":"Noon canopy temperature and shade","publication_date":"2025-12-09","language":"en","doi":"10.0000/plot-a","related_works":["W101"],"referenced_works":["W102"]}`
			if filter := r.URL.Query().Get("filter"); strings.HasPrefix(filter, "cites:") {
				target := strings.TrimPrefix(filter, "cites:")
				if target == "W100" {
					body = `{"meta":{"count":1},"results":[{"id":"W103","display_name":"Shade trial with no observed temperature change","publication_date":"2026-05-14","language":"en","referenced_works":["W100"]}]}`
				} else if target == "W102" {
					body = `{"meta":{"count":1},"results":[` + body + `]}`
				} else {
					body = `{"meta":{"count":0},"results":[]}`
				}
			} else if filter == "from_publication_date:2023-01-01,to_publication_date:2023-12-31" {
				body = `{"meta":{"count":1},"results":[{"id":"W105","display_name":"Earlier canopy observations in a shaded orchard","publication_date":"2023-06-03","language":"en","doi":"10.0000/orchard"}]}`
			} else if path == "/works/W101" {
				body = `{"id":"W101","display_name":"New sensor shielding methods","publication_date":"2026-11-15","language":"en","related_works":["W100"]}`
			} else if path == "/works/W102" {
				body = `{"id":"W102","display_name":"Canopy temperature instruments","publication_date":"2024-08-01","language":"en","referenced_works":["W104"]}`
			} else if path == "/works/W103" {
				body = `{"id":"W103","display_name":"Shade trial with no observed temperature change","publication_date":"2026-05-14","language":"en","referenced_works":["W100"]}`
			} else if path == "/works/W104" {
				body = `{"id":"W104","display_name":"Measuring temperatures under cloth","publication_date":"2023-05-22","language":"en"}`
			} else if strings.HasPrefix(filter, "from_publication_date:") && len(filter) >= 32 && filter[22:32] > "2025-12-09" {
				body = `{"meta":{"count":0},"results":[]}`
			} else if path == "/works" {
				body = `{"meta":{"count":1},"results":[` + body + `]}`
			}
		case "api.crossref.org":
			notice := ""
			if f.Refresh {
				notice = `,"updated-by":[{"type":"correction","DOI":"10.0000/notice"}]`
			}
			item := `{"DOI":"10.0000/plot-a","title":["Shade and canopy temperature in plot A"],"published":{"date-parts":[[2025,12,9]]},"language":"en","URL":"https://example.org/article/a"` + notice + `}`
			if filter := r.URL.Query().Get("filter"); strings.HasPrefix(filter, "from-index-date:") {
				date := filter[len(filter)-10:]
				stamp := `,"indexed":{"date-time":"` + date + `T06:00:00Z"}`
				a := strings.TrimSuffix(item, "}") + stamp + "}"
				items := []string{a, `{"DOI":"10.0000/plot-b","title":["No noon temperature difference under shade in plot B"],"published":{"date-parts":[[2025]]}` + stamp + "}"}
				if date >= "2026-12-14" {
					items = append(items, `{"DOI":"10.0000/late","title":["Canopy measurements in the older nursery"],"published":{"date-parts":[[2025,4,10]]}`+stamp+"}")
				}
				body = fmt.Sprintf(`{"status":"ok","message":{"total-results":%d,"items":[%s]}}`, len(items), strings.Join(items, ","))
			} else if filter == "from-pub-date:2023-01-01,until-pub-date:2023-12-31" {
				body = `{"status":"ok","message":{"total-results":1,"items":[{"DOI":"10.0000/orchard","title":["Shade and canopy temperature in an orchard"],"published":{"date-parts":[[2023,6,3]]},"language":"en"}]}}`
			} else if path == "/works" && f.Extended {
				body = extendedDeposits(item, r.URL.Query().Get("cursor"))
			} else if path == "/works" {
				body = `{"status":"ok","message":{"total-results":2,"items":[` + item + `,{"DOI":"10.0000/plot-b","title":["No noon temperature difference under shade in plot B"],"language":"en","published":{"date-parts":[[2025]]},"URL":"https://example.org/article/b"}]}}`
				if f.TwoPages {
					if r.URL.Query().Get("cursor") == "continued" {
						body = `{"status":"ok","message":{"total-results":51,"items":[{"DOI":"10.0000/plot-c","title":["Canopy shading at noon, late deposit"],"published":{"date-parts":[[2025,12,1]]}}]}}`
					} else {
						body = strings.Replace(body, `"total-results":2`, `"total-results":51,"next-cursor":"continued"`, 1)
						var additional strings.Builder
						for i := 0; i < 48; i++ {
							fmt.Fprintf(&additional, `,{"DOI":"10.0000/control-%02d","title":["Shade controls for an indoor simulator %02d"],"published":{"date-parts":[[2025]]},"abstract":"%s"}`, i, i, strings.Repeat("Indoor electronics. ", 95))
						}
						body = strings.TrimSuffix(body, "]}}") + additional.String() + "]}}"
					}
				}
			} else {
				body = `{"status":"ok","message":` + item + "}"
			}
		case "pmc.ncbi.nlm.nih.gov":
			if strings.Contains(path, "idconv") {
				body = `{"status":"ok","records":[{"pmcid":"PMC100","doi":"10.0000/plot-a","pmid":"31001","versions":[{"pmcid":"PMC100.1","mid":"NIHMS100","current":false},{"pmcid":"PMC100.2","current":true}]}]}`
			} else {
				body = `<OAI-PMH><GetRecord><record><metadata><article><front><article-meta><article-id pub-id-type="pmc">100</article-id><article-version>2</article-version><title-group><article-title>Shade and canopy temperature in plot A</article-title></title-group><permissions><license href="https://creativecommons.org/publicdomain/zero/1.0/"/></permissions></article-meta></front><body><sec><title>Results</title><p>Shade reduced noon canopy temperature by 2 C in plot A.</p></sec></body></article></metadata></record></GetRecord></OAI-PMH>`
			}
		case "pmc-oa-opendata.s3.amazonaws.com":
			body = `{"pmcid":"PMC100","version":2,"is_manuscript":false,"license_code":"CC0"}`
			if strings.HasSuffix(path, ".pdf") {
				body = string(examplePDF(f.ChangedPDF))
			}
		case "hn.algolia.com":
			item := `{"objectID":"701","title":"Shade canopy field readings","url":"https://example.org/news/1","created_at_i":1796893200}`
			if r.URL.Query().Get("tags") == "comment" {
				item = `{"objectID":"702","story_id":701,"created_at_i":1796894100}`
			}
			body = `{"page":0,"nbPages":1,"hits":[` + item + "]}"
			if f.TwoPages {
				body = strings.Replace(body, `"nbPages":1`, `"nbPages":2`, 1)
				if r.URL.Query().Get("page") == "1" {
					body = strings.ReplaceAll(strings.ReplaceAll(strings.ReplaceAll(body, `"page":0`, `"page":1`), `"701"`, `"801"`), `"702"`, `"802"`)
				}
			}
			if strings.HasSuffix(path, "_by_date") {
				var first int64
				if _, e := fmt.Sscanf(r.URL.Query().Get("numericFilters"), "created_at_i>=%d,", &first); e == nil && first > 1796894100 {
					body = `{"page":0,"nbPages":1,"hits":[]}`
				}
			}
		case "hacker-news.firebaseio.com":
			if strings.Contains(path, "newstories") {
				body = "[701,803,804,805,806,807,808,809,810,811,812,813,814,815,816]"
			} else {
				id := strings.TrimSuffix(strings.TrimPrefix(path, "/v0/item/"), ".json")
				if id == "701" {
					body = `{"id":701,"title":"Shade canopy field readings","time":1796893200,"type":"story","kids":[702,703,704,705,706,707,708,709,710,711,712,713,714,715,716]}`
				} else if strings.HasPrefix(id, "8") {
					body = fmt.Sprintf(`{"id":%s,"title":"Weather and heat","time":1796880000,"type":"story"}`, id)
				} else {
					body = fmt.Sprintf(`{"id":%s,"parent":701,"type":"comment","time":1796894100}`, id)
				}
			}
		case "www.nasa.gov", "news.mit.edu", "www.trthaber.com", "www.w3.org", "journals.tubitak.gov.tr":
			lang, title := "en", "Shade trial and noon canopy temperatures"
			if host == "www.trthaber.com" {
				lang, title = "tr", "Gölgeleme ve öğle sıcaklığı"
			}
			body = fmt.Sprintf(`<rss version="2.0"><channel><language>%s</language><item><guid>n1</guid><title>%s</title><pubDate>Thu, 10 Dec 2026 09:00:00 +0000</pubDate><link>https://example.org/news/%s</link></item></channel></rss>`, lang, title, host)
		case "export.arxiv.org":
			body = `<feed xmlns="http://www.w3.org/2005/Atom" xmlns:opensearch="http://a9.com/-/spec/opensearch/1.1/"><opensearch:totalResults>1</opensearch:totalResults><opensearch:startIndex>0</opensearch:startIndex><entry><id>https://arxiv.org/abs/2601.00001v2</id><title>Shade sensor benchmark</title><author><name>A. Example</name></author><summary>Synthetic field measurements compare a shaded canopy with a control.</summary><category term="cs.LG"/><category term="stat.AP"/><primary_category xmlns="http://arxiv.org/schemas/atom" term="cs.LG"/><journal_ref xmlns="http://arxiv.org/schemas/atom">Synthetic Journal of Measurements 2</journal_ref><doi xmlns="http://arxiv.org/schemas/atom">10.0000/sensor-study</doi><link rel="alternate" href="https://arxiv.org/abs/2601.00001v2"/><published>2026-01-02T00:00:00Z</published><updated>2026-12-09T12:00:00Z</updated></entry></feed>`
			if f.Refresh && r.URL.Query().Get("id_list") == "" {
				body = strings.ReplaceAll(body, "2601.00001v2", "2601.00001v3")
				body = strings.ReplaceAll(body, "2026-12-09T12:00:00Z", "2026-12-12T08:00:00Z")
				body = strings.ReplaceAll(body, "Shade sensor benchmark", "Shade sensor benchmark with recalibration")
			}
		case "eutils.ncbi.nlm.nih.gov":
			body = biomedicalFixture(path, r.URL.Query())
		case "search.trdizin.gov.tr":
			item := `{"id":"61","language":"TUR","title":"Gölge altında yaprak sıcaklığı","otherTitles":["Leaf temperature in shade"],"year":2025,"publicationType":"RESEARCH","doi":"10.0000/kent"}`
			if f.Refresh {
				item = strings.Replace(item, "RESEARCH", "RETRACTED", 1)
			}
			switch path {
			case "/api/public/yayin/doi/":
				body = item
			case "/api/defaultSearch/publication/":
				body = `{"page":1,"total":1,"items":[` + item + `]}`
				if f.Refresh {
					body = `{"page":1,"total":2,"items":[` + item + `,{"id":62,"language":"TUR","year":"2026","title":"Düzeltme · ölçüm saati","publicationType":"CORRECTION","doi":"10.0000/kent-fix"}]}`
				}
			}
		case "zenodo.org":
			body = `{"id":321,"doi":"10.0000/plot-dataset","metadata":{"title":"Shade canopy measurements","publication_date":"2026-12-07","access_right":"open","version":"2"}}`
			if path == "/api/records" {
				body = `{"hits":{"total":1,"hits":[` + body + `]}}`
			}
		case "www.ebi.ac.uk":
			body = literatureFixture(r.URL.Query().Get("query"), f.Refresh)
		case "api.unpaywall.org":
			chosen := `{"host_type":"publisher","is_best":true,"license":"cc-by","url_for_pdf":"https://example.org/plot.pdf","version":"publishedVersion","updated":"deprecated"}`
			copy := `{"host_type":"repository","is_best":false,"license":null,"url_for_landing_page":"https://example.org/archive/200","url_for_pdf":null,"version":"acceptedVersion"}`
			body = `{"doi":"10.0000/plot-a","updated":"2026-02-19T08:20:45Z","is_oa":true,"oa_status":"hybrid","best_oa_location":` + chosen + `,"oa_locations":[` + chosen + "," + copy + `]}`
		case "api.opencitations.net":
			body = `[{"oci":"010-020","citing":"doi:10.0000/plot-b","cited":"doi:10.0000/plot-a","creation":"2025-06-07"}]`
			if strings.Contains(path, "references") {
				if strings.HasSuffix(path, "plot-a") {
					body = `[{"oci":"020-030","citing":"doi:10.0000/plot-a","cited":"doi:10.0000/plot-c","creation":"2025-05-15"}]`
				} else if !strings.HasSuffix(path, "plot-b") {
					body = "[]"
				}
			} else if !strings.HasSuffix(path, "plot-a") {
				body = "[]"
			}
		case "api.github.com":
			body = `{"incomplete_results":false,"total_count":1,"items":[{"id":31,"private":false,"title":"Shade data logger","created_at":"2026-12-05T14:10:00Z","html_url":"https://example.org/logger"}]}`
			if path == "/search/issues" {
				body = `{"incomplete_results":false,"total_count":1,"items":[{"id":33,"repository_url":"https://api.github.com/repos/example/demo","title":"Canopy logging interval","created_at":"2026-12-05T14:10:00Z","html_url":"https://example.org/logger/issues/33"}]}`
			}
			if strings.HasSuffix(path, "releases") {
				body = `[{"id":32,"name":"Logger release","tag_name":"v1","draft":false,"published_at":"2026-12-05T14:11:00Z","html_url":"https://example.org/logger/v1"}]`
			}
		case "api.stackexchange.com":
			body = `{"items":[{"question_id":103,"title":"Shielding a sensor from noon sun","link":"https://example.org/q/103","creation_date":1796893200,"last_activity_date":1796894100}],"quota_remaining":250,"has_more":false}`
		case "www.openml.org":
			body = `{"data":{"dataset":[{"did":12,"name":"Canopy demo","version":2,"status":"active"}]}}`
			if strings.HasSuffix(path, "/12") {
				body = `{"data_set_description":{"id":"12","name":"Canopy demo","version":"2","status":"active"}}`
			}
		case "doaj.org":
			body = directoryFixture(r, f)
		case "api.openaire.eu":
			body = `{"header":{"numFound":1,"page":1,"pageSize":50},"results":[{"id":"ex16","type":"publication","pids":[{"scheme":"doi","value":"10.0000/outdoor-16"}],"mainTitle":"Outdoor shade measurements","publicationDate":"2026-06-01"}]}`
		case "api.datacite.org":
			body = `{"meta":{"total":1,"totalPages":1,"page":1},"data":[{"id":"10.0000/sensor.2","attributes":{"doi":"10.0000/sensor.2","titles":[{"title":"Noon sensor readings"}],"version":"2","publicationYear":2026,"url":"https://example.org/sensor"}}]}`
			if path != "/dois" {
				body = strings.Replace(strings.Replace(body, `"data":[`, `"data":`, 1), `}]}`, `}}`, 1)
			}
		default:
			code = 503
		}
	}
	if code == 200 && (host == "api.crossref.org" || host == "api.openalex.org") && r.Header.Get("Agent") == "" && r.Header.Get("Authorization") == "" {
		tag := fmt.Sprintf("\"ls-%x\"", sha256.Sum256([]byte(body)))
		h.Set("ETag", tag)
		h.Set("Cache-Control", "public, max-age=3600")
		if r.Header.Get("If-None-Match") == tag {
			code = 304
			body = ""
		}
	}
	return &http.Response{StatusCode: code, Header: h, Body: io.NopCloser(strings.NewReader(body)), ContentLength: int64(len(body)), Request: r}, nil
}

const directoryStart = `<OAI-PMH xmlns="http://www.openarchives.org/OAI/2.0/" xmlns:oai_dc="http://www.openarchives.org/OAI/2.0/oai_dc/" xmlns:dc="http://purl.org/dc/elements/1.1/"><ListRecords>`
const directoryEnd = `</ListRecords></OAI-PMH>`

func directoryItem(id int, stamp, title string) string {
	return fmt.Sprintf(`<record><header><identifier>oai:doaj.org/article:%032x</identifier><datestamp>%s</datestamp></header><metadata><oai_dc:dc><dc:title>%s</dc:title><dc:source>Fictional Journal of Field Sensors</dc:source><dc:source>1234-5679</dc:source><dc:language>en</dc:language><dc:date>2023-07</dc:date><dc:identifier>10.0000/sample%d</dc:identifier><dc:identifier>https://example.org/item/%d</dc:identifier></oai_dc:dc></metadata></record>`, id, stamp, title, id, id)
}

func directoryFixture(r *http.Request, f Fixture) string {
	if r.URL.Query().Get("resumptionToken") == "catalogue+2/" {
		offset := 2
		if f.Refresh {
			offset++
		}
		return directoryStart + directoryItem(19, "2026-11-09", "Field measurements of afternoon shade") + fmt.Sprintf(`<resumptionToken cursor="%d" completeListSize="%d"/>`, offset, offset+1) + directoryEnd
	}
	entry := directoryItem(15, "2026-11-10T07:30:00Z", "Canopy shade and sensor calibration")
	if f.Refresh {
		entry += directoryItem(20, "2026-11-11T00:00:00Z", "Shade during transient cloud cover")
	}
	entry += directoryItem(16, "2026-11-10", "Office noise")
	if f.TwoPages {
		count := 3
		if f.Refresh {
			count++
		}
		entry += fmt.Sprintf(`<resumptionToken cursor="0" completeListSize="%d">catalogue+2/</resumptionToken>`, count)
	}
	return directoryStart + entry + directoryEnd
}

// A fifth page really exists in this series. The application must leave
// the 201st result uncovered even when all four permitted pages succeeded.
func extendedDeposits(first, cursor string) string {
	page := map[string]int{"*": 1, "result-2": 2, "result-3": 3, "result-4": 4, "result-5": 5}[cursor]
	if page == 0 {
		return `{"status":"error"}`
	}
	var entries []string
	for n := (page-1)*50 + 1; n <= min(page*50, 201); n++ {
		switch n {
		case 1:
			entries = append(entries, first)
		case 2:
			entries = append(entries, `{"DOI":"10.0000/plot-b","title":["No noon temperature difference under shade in plot B"],"language":"en","published":{"date-parts":[[2025]]},"URL":"https://example.org/article/b"}`)
		case 51:
			entries = append(entries, `{"DOI":"10.0000/plot-c","title":["Canopy shading at noon, late deposit"],"published":{"date-parts":[[2025,12,1]]}}`)
		case 101:
			entries = append(entries, `{"DOI":"10.0000/plot-d","title":["Gölge ve yaprak sıcaklığı ölçümleri"],"language":"tr","published":{"date-parts":[[2024,3]]}}`)
		case 151:
			entries = append(entries, `{"DOI":"10.0000/plot-e","title":["Shade and canopy temperature under competing water stress"],"language":"en","published":{"date-parts":[[2025,8]]}}`)
		case 201:
			entries = append(entries, `{"DOI":"10.0000/beyond","title":["No temperature reduction in the excluded plot"],"language":"en","published":{"date-parts":[[2025,6,24]]}}`)
		default:
			entries = append(entries, fmt.Sprintf(`{"DOI":"10.0000/indoor-%03d","title":["Indoor simulator control %03d"],"language":"en","published":{"date-parts":[[2025]]}}`, n, n))
		}
	}
	token := ""
	if page < 5 {
		token = fmt.Sprintf(`,"next-cursor":"result-%d"`, page+1)
	}
	return fmt.Sprintf(`{"status":"ok","message":{"total-results":201%s,"items":[%s]}}`, token, strings.Join(entries, ","))
}

func literatureFixture(query string, refresh bool) string {
	article := `{"source":"MED","id":"32001","pmid":"32001","pmcid":"PMC3311","doi":"10.0000/field-health","title":"Noon heat exposure under shade","pubYear":2025,"firstPublicationDate":"2025-11-12","firstIndexDate":"2025-11-19","citedByCount":0}`
	preprint := `{"source":"PPR","id":"PPR4503","versionNumber":1,"title":"Shade and heat · Gölge ve sıcaklık","firstPublicationDate":"2025-06-11","firstIndexDate":"2025-06-13"}`
	if refresh {
		article = strings.Replace(article, `"citedByCount":0`, `"citedByCount":2`, 1)
		preprint = strings.Replace(preprint, `"versionNumber":1`, `"versionNumber":2`, 1)
	}
	if strings.Contains(query, "FIRST_IDATE:") {
		if strings.Contains(query, "gölge") {
			return `{"hitCount":0,"resultList":{"result":[]}}`
		}
		return `{"hitCount":1,"resultList":{"result":[{"source":"MED","id":"33001","title":"Morning shade and heat stress in the field","firstPublicationDate":"2023-11-02","firstIndexDate":"2026-12-02","citedByCount":1}]}}`
	}
	if strings.Contains(query, "gölge") {
		return `{"hitCount":1,"resultList":{"result":[` + preprint + `]}}`
	}
	return `{"hitCount":2,"resultList":{"result":[` + article + "," + preprint + `]}}`
}
