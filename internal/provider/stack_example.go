// SPDX-License-Identifier: Apache-2.0
package provider

import (
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/sezeryavuz/lite-scholar/internal/library"
)

func stackExample(path string, params url.Values, refresh bool) string {
	created := time.Date(2026, 12, 4, 13, 30, 0, 0, time.UTC).Unix()
	activity := time.Date(2026, 12, 7, 10, 35, 0, 0, time.UTC).Unix()
	q := obj{"question_id": 103, "title": "Shade canopy temperature in Python", "tags": []string{"python", "sensors"}, "link": "https://stackoverflow.com/questions/103/fixture", "creation_date": created, "last_activity_date": activity, "is_answered": false, "answer_count": 1, "content_license": "CC BY-SA 4.0"}
	if refresh {
		activity = time.Date(2026, 12, 13, 11, 10, 0, 0, time.UTC).Unix()
		q["last_edit_date"] = activity - 60
		q["last_activity_date"] = activity
		q["is_answered"], q["accepted_answer_id"], q["answer_count"] = true, 512, 2
	}
	rows := []obj{q}
	if strings.HasSuffix(path, "/answers") {
		if path != "/2.3/questions/103/answers" {
			rows = []obj{}
		} else {
			one := obj{"answer_id": 511, "question_id": 103, "is_accepted": false, "creation_date": created + 120, "last_activity_date": created + 1496, "content_license": "CC BY-SA 4.0"}
			rows = []obj{one}
			if refresh {
				rows = []obj{{"answer_id": 512, "question_id": 103, "is_accepted": true, "creation_date": activity - 30, "last_activity_date": activity, "content_license": "CC BY-SA 4.0"}, one}
			}
		}
	} else {
		match := activity
		lo, hi := params.Get("min"), params.Get("max")
		if params.Get("sort") == "creation" {
			match = created
			lo, hi = params.Get("fromdate"), params.Get("todate")
		}
		low, _ := strconv.ParseInt(lo, 10, 64)
		high, _ := strconv.ParseInt(hi, 10, 64)
		term := params.Get("title")
		if lo != "" && (match < low || match > high) || params.Get("tagged") != "" && params.Get("tagged") != "python" || strings.Contains(params.Get("q"), "gölge") || !strings.Contains(strings.ToLower(str(q["title"])), strings.ToLower(term)) {
			rows = []obj{}
		}
	}
	if params.Get("page") != "1" {
		rows = []obj{}
	}
	return string(library.JSON(obj{"items": rows, "quota_remaining": 250, "quota_max": 300, "has_more": false}))
}
