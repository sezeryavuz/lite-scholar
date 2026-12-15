// SPDX-License-Identifier: Apache-2.0
package server

import (
	"reflect"

	"github.com/sezeryavuz/lite-scholar/internal/library"
	"github.com/sezeryavuz/lite-scholar/internal/policy"
	"github.com/sezeryavuz/lite-scholar/internal/provider"
)

// A confirmation has a different response shape from a disclosure preview.
// An owner never receives secret input in either response.
func outputFor(op operation, code string) string {
	if code == "202" && (op.Name == "discover" || op.Name == "research") {
		return "job"
	}
	if code == "201" {
		switch op.Name {
		case "context", "expand":
			return "saved"
		case "saveAnnouncement":
			return "imported"
		case "simulate":
			return "simulationResult"
		case "watch":
			return "watchState"
		case "subscribe":
			return "registeredSchedule"
		}
	}
	return op.Output
}

func responseModels(definitions M) {
	for _, model := range []any{
		library.Profile{}, library.Footprint{}, library.Operations{}, library.Cleanup{}, library.NoticePreview{}, library.Screening{},
		policy.Status{}, provider.Profile{}, provider.Description{}, provider.CacheInfo{}, provider.Template{},
		provider.CopyReview{}, provider.ThreadPreview{}, provider.ExpansionPreview{}, provider.SchedulePreview{}, provider.LocationReview{},
	} {
		describe(reflect.TypeOf(model), definitions)
	}
	for name, shape := range map[string]string{
		"endedSession":       "ended=boolean",
		"libraryProfile":     "library=string profile=Profile",
		"sourceCatalog":      "network=string operations=map:Description sources=SourceProfile[] payable_usd=integer",
		"bindingState":       "configured=boolean provider?=string handle?=string expires?=string",
		"providerSettings":   "profiles=sourceCatalog metadata_cache=map:CacheInfo effective_spacing_ms=map:integer operations=Operations operations_available=boolean pending_requests=integer storage=Footprint lab=boolean binding=bindingState profile=Profile ledger=Status history_available=boolean persistence=string backup=string",
		"bindingChange":      "action=string mode=string configured=boolean handle?=string expires?=string",
		"bindingForecast":    "action=string mode=string expires=string automatic_attempts_left=integer automatic_bytes_left=integer reset=string limits=Limits forecast=Forecast external_requests=integer confirm=string destination=string operation=string probe=string private_field=string attempts=integer bytes=integer payable_usd=integer units=integer",
		"bindingOutcome":     "action=string mode=string status=string attempts=integer authentication=string",
		"sourceLimitPreview": "digest=string requested_per_second?=number effective_per_second?=number minimum_spacing_ms?=integer disabled=boolean live=boolean reason=string local?=boolean",
		"limitPreview":       "digest=string requested=Limits effective=Limits reset_preferences=boolean revoke_schedules=integer current=Limits existing_preferences=map:Rule? network=string reason=string",
		"cachePreview":       "digest=string bytes=integer entries=integer",
		"clearedCache":       "cleared=integer",
		"withdrawalPreview":  "digest=string edition=string",
		"withdrawnEdition":   "withdrawn=boolean",
		"revokedClient":      "revoked=boolean",
		"strategyPreview":    "plan=string mode=string external_attempts=integer recipe=string expression=string filters=Filters? revision=integer from=string to=string",
		"screeningQueue":     "revision=integer items=Screening[]?",
		"availableEdition":   "edition=string available=boolean lookup=string",
		"noticeResult":       "preview=NoticePreview",
		"contextPreview":     "digest=string plan=ThreadPreview payable_usd=integer external_requests=integer",
		"graphPreview":       "digest=string plan=ExpansionPreview payable_usd=integer external_requests=integer",
		"schedulePreview":    "digest=string plan=SchedulePreview synthetic_only=boolean external_requests=integer file_slots=integer",
		"registeredSchedule": "subscription=string",
		"scheduleChange":     "state=string",
		"acknowledgment":     "acknowledged=boolean",
		"sampleRecord":       "edition=string title=string language=string lane=string date=string",
		"arrivalPage":        "source=string operation=string page=integer attempts=integer state=string reason=string observed=integer items=sampleRecord[]",
		"discoveryProgress":  "state=string digest?=string local?=sampleRecord[] pages?=arrivalPage[]",
		"simulationBudget":   "initial_metadata=integer initial_units=integer confirmed_files=integer run_attempts=integer run_bytes=integer file_limit=integer file_slots=integer daily_attempts=integer daily_bytes=integer included_units=integer reset=string metadata_seconds=integer confirmation_seconds=integer",
		"simulationPreview":  "digest=string file_review?=CopyReview templates=Template[]? page_limit=integer older=boolean preserved_pages=integer windows=Forecast[]? budget=simulationBudget external_requests=integer simulation=boolean payable_usd=integer",
		"simulationResult":   "run=string question=string status=string transient?=string location_review?=LocationReview",
	} {
		definitions[name] = fields(shape)
	}
	for name, pair := range map[string][2]string{
		"bindingTest":       {"bindingForecast", "bindingOutcome"},
		"limitResult":       {"limitPreview", "providerSettings"},
		"sourceLimitResult": {"sourceLimitPreview", "providerSettings"},
		"cacheResult":       {"cachePreview", "clearedCache"},
		"withdrawalResult":  {"withdrawalPreview", "withdrawnEdition"},
	} {
		definitions[name] = M{"oneOf": []M{schema(pair[0]), schema(pair[1])}}
	}
}
