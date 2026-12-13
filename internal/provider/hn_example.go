// SPDX-License-Identifier: CC0-1.0
// The identifiers simulate an API and have no relationship to real posts.
package provider

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

func hnExampleIndex(query url.Values, two bool) string {
	tag := query.Get("tags")
	page, _ := strconv.Atoi(query.Get("page"))
	comment := strings.HasPrefix(tag, "comment")
	var lower, upper int64
	if _, err := fmt.Sscanf(query.Get("numericFilters"), "created_at_i>=%d,created_at_i<%d", &lower, &upper); err != nil {
		upper = 253402300800
	}
	var hits []string
	for i := 0; i < 26; i++ {
		if i > 0 && !two {
			break
		}
		story, stamp, title := 701, 1796893200, "Shade canopy field readings"
		if i > 0 {
			story = 9000 + 2*i
			stamp -= 30 * i
			title = fmt.Sprintf("Canopy instrument discussion %02d", i)
		}
		if i == 25 {
			story, stamp, title = 801, 1796880000, "Shade and weather"
		}
		if comment {
			stamp += 900
		}
		if int64(stamp) < lower || int64(stamp) >= upper || strings.Contains(tag, ",") && tag != "comment,story_"+strconv.Itoa(story) {
			continue
		}
		target := fmt.Sprintf("https://example.org/news/%d", story)
		if story == 701 {
			target = "https://example.org/news/1"
		}
		if comment {
			hits = append(hits, fmt.Sprintf(`{"objectID":"%d","story_id":%d,"parent_id":%d,"created_at_i":%d,"story_url":%q,"_tags":["comment","story_%d"]}`, story+1, story, story, stamp, target, story))
		} else {
			hits = append(hits, fmt.Sprintf(`{"objectID":"%d","title":%q,"url":%q,"created_at_i":%d,"_tags":["story","story_%d"]}`, story, title, target, stamp, story))
		}
	}
	n := len(hits)
	first := min(n, 25*page)
	return fmt.Sprintf(`{"page":%d,"hitsPerPage":25,"nbPages":%d,"nbHits":%d,"hits":[%s]}`, page, (n+24)/25, n, strings.Join(hits[first:min(n, first+25)], ","))
}

func hnExampleItem(path string) string {
	if strings.Contains(path, "newstories") {
		return "[701,803,804,805,806,807,808,809,810,811,812,813,814,815,816]"
	}
	id, _ := strconv.Atoi(strings.TrimSuffix(strings.TrimPrefix(path, "/v0/item/"), ".json"))
	switch id {
	case 701:
		return `{"id":701,"title":"Shade canopy field readings","time":1796893200,"type":"story","url":"https://example.org/news/1","kids":[702,703,704,705,706,707,708,709,710,711,712,713,714,715,716]}`
	case 801:
		return `{"id":801,"title":"Shade and weather","time":1796880000,"type":"story","url":"https://example.org/news/801","kids":[802]}`
	case 803:
		return `{"id":803,"title":"Shade canopy at night","type":"story","time":1796880900,"url":"https://example.org/news/803"}`
	case 802:
		return `{"id":802,"parent":801,"time":1796880900,"type":"comment"}`
	}
	if id >= 803 && id <= 816 {
		return fmt.Sprintf(`{"id":%d,"title":"Weather and heat","time":1796880000,"type":"story"}`, id)
	}
	if id >= 9002 && id <= 9049 {
		story := id - id%2
		i := (story - 9000) / 2
		if id == story {
			return fmt.Sprintf(`{"id":%d,"title":"Canopy instrument discussion %02d","time":%d,"type":"story","url":"https://example.org/news/%d","kids":[%d]}`, story, i, 1796893200-30*i, story, story+1)
		}
		return fmt.Sprintf(`{"id":%d,"parent":%d,"type":"comment","time":%d}`, id, story, 1796894100-30*i)
	}
	return fmt.Sprintf(`{"id":%d,"parent":701,"type":"comment","time":1796894100}`, id)
}
