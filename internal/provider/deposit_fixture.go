// SPDX-License-Identifier: CC0-1.0
package provider

import (
	"github.com/sezeryavuz/lite-scholar/internal/library"
	"strings"
)

func withinDeposit(query, field, day string) bool {
	_, window, ok := strings.Cut(query, field+":[")
	if !ok {
		return true
	}
	span, _, ok := strings.Cut(window, "]")
	return ok && len(span) == 24 && span[:10] <= day && day <= span[14:]
}

func sensorRecord(version string) obj {
	id := "10.0000/sensor." + version
	updated := "2026-12-06"
	if version == "3" {
		updated = "2026-12-12"
	}
	return obj{"id": id, "type": "dois", "attributes": obj{
		"doi": id, "state": "findable", "types": obj{"resourceTypeGeneral": "Dataset"}, "language": "en",
		"titles": []obj{{"title": "Noon sensor readings"}}, "version": version, "publicationYear": 2024, "published": "2024-05",
		"created": "2026-12-04T11:30:00Z", "registered": "2026-12-05T10:30:00Z", "updated": updated + "T08:00:00Z",
		"url":        "https://example.org/sensor/" + version,
		"creators":   []obj{{"name": "Synthetic sensor group"}},
		"rightsList": []obj{{"rightsIdentifier": "CC0-1.0"}},
		"relatedIdentifiers": []obj{
			{"relatedIdentifierType": "DOI", "relationType": "IsVersionOf", "relatedIdentifier": "10.0000/sensor"},
			{"relatedIdentifierType": "DOI", "relationType": "IsSupplementTo", "relatedIdentifier": "10.0000/plot-a"},
		},
	}}
}
func dataCiteFixture(path string, refresh bool, query string) string {
	if path == "/dois/10.0000/sensor.2" {
		return string(library.JSON(obj{"data": sensorRecord("2")}))
	}
	if path != "/dois" {
		return "{}"
	}
	version := "2"
	if refresh {
		version = "3"
	}
	rows := []obj{}
	row := sensorRecord(version)
	if withinDeposit(query, "updated", str(dict(row["attributes"])["updated"])[:10]) {
		rows = append(rows, row)
	}
	return string(library.JSON(obj{"meta": obj{"page": 1, "total": len(rows), "totalPages": len(rows)}, "data": rows}))
}

func plotRecord(version string) obj {
	id, day := 321, "2026-12-07"
	if version == "3" {
		id, day = 322, "2026-12-11"
	}
	doi := "10.0000/plot-dataset." + version
	return obj{"id": id, "conceptrecid": "320", "status": "published", "is_published": true, "doi": doi, "conceptdoi": "10.0000/plot-dataset",
		"created": day + "T06:00:00Z", "updated": day + "T07:30:00Z", "metadata": obj{
			"title": "Shade canopy measurements", "version": version, "publication_date": day, "access_right": "open",
			"resource_type": obj{"type": "dataset"}, "license": obj{"id": "CC-BY-4.0"}, "doi": doi,
			"creators":            []obj{{"name": "Synthetic archive team"}},
			"related_identifiers": []obj{{"relation": "isSupplementTo", "scheme": "doi", "identifier": "10.0000/plot-a"}},
		},
	}
}
func zenodoFixture(path string, refresh bool, query string) string {
	if path == "/api/records/321" {
		return string(library.JSON(plotRecord("2")))
	}
	if path != "/api/records" {
		return "{}"
	}
	rows := []obj{}
	versions := []string{"2"}
	if refresh {
		versions = []string{"3", "2"}
	}
	for _, version := range versions {
		row := plotRecord(version)
		if withinDeposit(query, "updated", str(row["updated"])[:10]) && withinDeposit(query, "publication_date", str(dict(row["metadata"])["publication_date"])) {
			rows = append(rows, row)
		}
	}
	return string(library.JSON(obj{"hits": obj{"total": len(rows), "hits": rows}}))
}

// Only metadata is present. Status can change without changing the
// identity, version, upload time or credit for a dataset.
func datasetFixture(path string, refresh bool) string {
	row := obj{"did": 12, "version": 2, "name": "Canopy-demo", "tag": []string{"canopy", "measurements"},
		"visibility": "public", "status": "active", "upload_date": "2025-10-08 15:04:05",
		"creator": []string{"Synthetic canopy team"}, "licence": "CC-BY-4.0",
		"paper_url": "https://example.org/article/a"}
	if path == "/api/v1/json/data/12" {
		delete(row, "did")
		row["id"] = "12"
		if refresh {
			row["status"] = "deactivated"
		}
		return string(library.JSON(obj{"data_set_description": row}))
	}
	if refresh {
		row["did"] = 13
		row["version"] = 3
		row["upload_date"] = "2026-12-11T03:00:00Z"
	}
	return string(library.JSON(obj{"data": obj{"dataset": []obj{row}}}))
}
