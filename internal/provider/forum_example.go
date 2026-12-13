// SPDX-License-Identifier: CC0-1.0
package provider

// One fictional instance. Only the public ID convention is modeled.
func forumExample(path string, refresh bool) (string, string) {
	const start = `<rss version="2.0" xmlns:dcterms="http://purl.org/dc/terms/"><channel><language>en</language>`
	const end = `</channel></rss>`
	const first = `<item><guid isPermaLink="false">https://forum.example.org/posts/980</guid><title>Shade probe thread</title><link>https://forum.example.org/t/field-sensors/71/1</link><pubDate>Wed, 09 Dec 2026 07:42:00 +0000</pubDate><description>CANARY-POST</description></item>`
	const later = `<item xml:lang="tr"><guid isPermaLink="false">https://forum.example.org/posts/997</guid><title>Gölge ölçümü</title><link>https://forum.example.org/t/field-sensors/71/2</link><pubDate>Thu, 10 Dec 2026 14:00:00 +0000</pubDate></item>`
	const topic = `<item><guid isPermaLink="false">https://forum.example.org/t/field-sensors/71</guid><title>Shade thermometers</title><link>https://forum.example.org/t/field-sensors/71</link><pubDate>Wed, 09 Dec 2026 07:42:00 +0000</pubDate>`
	at := "Wed, 09 Dec 2026 07:42:00 GMT"
	if refresh {
		at = "Thu, 10 Dec 2026 14:00:00 GMT"
	}
	switch path {
	case forumPath("topic"):
		if refresh {
			return start + later + first + end, at
		}
		return start + first + end, at
	case forumPath(""), forumPath("tag"), forumPath("category"):
		modification := ""
		if refresh {
			modification = "<dcterms:modified>2026-12-10T14:00:00Z</dcterms:modified>"
		}
		return start + topic + modification + "</item>" + end, at
	}
	return "", ""
}
