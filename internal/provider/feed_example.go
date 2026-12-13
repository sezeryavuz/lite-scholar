// SPDX-License-Identifier: CC0-1.0
package provider

// Invented examples. The host names select a parser exercise. None of the
// headlines, links or standards below describe a real announcement.
func publisherExample(host string, refresh bool) (string, string) {
	const initial = "Thu, 10 Dec 2026 09:00:00 GMT"
	const changed = "Thu, 10 Dec 2026 14:00:00 GMT"
	const start = `<rss version="2.0" xmlns:dc="http://purl.org/dc/elements/1.1/" xmlns:dcterms="http://purl.org/dc/terms/"><channel>`
	const end = `</channel></rss>`
	const english = `<language>en</language>`
	switch host {
	case "www.nasa.gov":
		// One stable ID outside the query can still establish overlap.
		body := start + english + `<item><guid isPermaLink="false">release-12</guid><title>Canopy shade maps from orbit</title><pubDate>Thu, 10 Dec 2026 09:00:00 +0000</pubDate><link>https://example.org/agency/12</link></item>
<item><guid isPermaLink="false">release-11</guid><title>Radio timing update</title><link>https://example.org/agency/11</link></item>`
		if refresh {
			return body + `<item><guid isPermaLink="false">release-13</guid><category>Shade</category><title>Midday sensor record</title><pubDate>Thu, 10 Dec 2026 14:00:00 GMT</pubDate><link>https://example.org/agency/13</link></item>` + end, changed
		}
		return body + end, initial
	case "news.mit.edu":
		return start + english + `<item><guid isPermaLink="false">news-21</guid><title>Canopy shade trial and noon temperatures</title><pubDate>Thu, 10 Dec 2026 04:00:00 EST</pubDate><link>https://example.org/campus/21</link><dc:relation>doi:10.0000/plot-a</dc:relation></item>` + end, initial
	case "www.trthaber.com":
		body := start + `<language>tr</language><item><guid isPermaLink="false">haber-31</guid><title>Gölgeleme ve öğle sıcaklığı</title><pubDate>Thu, 10 Dec 2026 12:00:00 +0300</pubDate><link>https://example.org/haber/31</link>`
		if refresh {
			return body + `<dcterms:modified>2026-12-10T17:00:00+03:00</dcterms:modified></item>` + end, changed
		}
		return body + "</item>" + end, initial
	case "journals.tubitak.gov.tr":
		return start + `<language>tr</language><item><guid isPermaLink="false">journal-41</guid><dc:language>en</dc:language><title>Canopy shade in an experimental orchard</title><pubDate>Thu, 10 Dec 2026 12:00:00 +0300</pubDate><link>https://example.org/journal/41</link></item>` + end, initial
	case "www.w3.org":
		prefix := `<feed xmlns="http://www.w3.org/2005/Atom" xml:lang="en"><id>urn:example:news</id><title>Standards example</title><updated>2026-12-10T09:00:00Z</updated><entry><id>urn:example:spec-news:51</id><title>Shade sensor vocabulary</title><link rel="alternate" href="https://example.org/standards/51"/><published>2026-12-10T09:00:00Z</published>`
		if refresh {
			return prefix + `<link rel="related" href="https://example.org/TR/2026/CRD-shade-sensors-20261209/"/><updated>2026-12-10T14:00:00Z</updated></entry></feed>`, changed
		}
		return prefix + `<link rel="related" href="https://example.org/TR/2026/WD-shade-sensors-20261207/"/><updated>2026-12-10T09:00:00Z</updated></entry></feed>`, initial
	}
	return "", ""
}
