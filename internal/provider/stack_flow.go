// SPDX-License-Identifier: Apache-2.0
package provider

import "github.com/sezeryavuz/lite-scholar/internal/library"

func stackTemplates(sc Scenario) ([]Template, error) {
	q := Query{Provider: "stack", Op: "search", Terms: "shade canopy temperature", Language: "en", Tag: "python", Clock: "updated", From: "2026-12-01", To: "2026-12-10"}
	switch sc.Stack {
	case "":
	case "title":
		q.Op, q.Clock = "title", "creation"
	case "answers":
		if sc.Scheduled {
			return nil, library.Denied
		}
		return []Template{mustTemplate(Query{Provider: "stack", Op: "answers", ID: "103"})}, nil
	default:
		return nil, library.Invalid
	}
	out := []Template{mustTemplate(q)}
	if sc.Bilingual {
		q.Terms, q.Language = "gölge sensörü", "tr"
		out = append(out, mustTemplate(q))
	}
	return out, nil
}
