package server

import (
	"strings"
)

// A path is accepted only with a listed verb and every required component.
// The same catalog generates the reference consumed by disposable clients.
type operation struct {
	Method, Path, Name, Permission, Input, Output, Status, Summary string
}

const (
	attachmentPermission = "import:write and search:local and records:read and passages:read"
	reviewPermission     = "records:read and passages:read and review:read or records:read and passages:read and review:write"
	exportFields         = "export:create and search:local and records:read and passages:read and "
	exportPermission     = exportFields + "review:read or " + exportFields + "review:write"
)

var operations = []operation{
	{"GET", "/library", "shelf", "records:read and search:local", "", "Shelf", "200", "Browse the current library by title, source or DOI."},
	{"GET", "/editions/{id}/related", "related", "records:read and search:local", "", "Shelf", "200", "Compare matching files, versions and possible duplicates. No automatic identity decision."},
	{"POST", "/editions/{id}/metadata", "describeEdition", "owner", "PublicationDescription", "imported", "201", "Make a new local edition with manually corrected metadata and the existing permission."},
	{"GET", "/activity", "activity", "records:read and search:local", "", "job[]", "200", "Read the latest 50 operations in this working library."},
	{"POST", "/collections", "collect", "records:read and search:local", "Collection", "saved", "201", "Save an ordered selection of visible editions as a new collection revision."},
	{"POST", "/notes", "researchNote", "notes:write and records:read and search:local", "note", "revision", "201", "Record an unresolved interpretation. Grants no review, quotation or approval power."},
	{"POST", "/research", "research", "search:local and records:read", "Research", "researchResult", "200 202", "Search this library and eligible sources or resolve a supported identifier. Only an exact public grant or confirmed owner preview may send terms."},
	{"GET", "/info", "identity", "public", "", "identity", "200", "Discover API version, health links and the current owner login method without credentials."},
	{"GET", "/openapi.json", "contract", "public", "", "object", "200", "Read this interface without accessing a library."},
	{"POST", "/session", "login", "bootstrap", "code", "session", "200", "Exchange one local code with the exact Origin header."},
	{"GET", "/session", "session", "session", "", "session", "200", "Inspect the current identity, scopes and review revision."},
	{"DELETE", "/session", "logout", "session", "", "endedSession", "200", "Revoke the current session or bearer token."},
	{"GET", "/collections", "collection", "records:read", "", "libraryProfile", "200", "Inspect the active library and profile."},
	{"GET", "/capacity", "capacity", "capacity:read", "", "Footprint", "200", "Read storage pressure and reservations."},
	{"GET", "/capabilities", "capabilities", "records:read", "", "capabilities", "200", "Inspect available connection operations, restrictions and operational scopes without making any provider request."},
	{"GET", "/usage", "usage", "capacity:read", "", "Status", "200", "Read the shared installation budget, preferences and reset windows."},
	{"POST", "/owner/operational-clients", "delegate", "owner", "delegation", "operationalClient", "201", "Grant a short-lived researcher access to a dedicated library. Public execution requires an exact preview or bounded public research grants. No provider secret is inherited."},
	{"POST", "/owner/connection-input", "configureInput", "owner", "sessionInput", "capabilities", "200", "Set, replace or remove a provider input in memory for this session. Supply a new operation ID."},
	{"POST", "/discoveries", "discover", "discovery:run", "discovery", "disclosure", "200 202", "Preview exact outbound fields then confirm one bounded job. Practice never uses the network. Connected clients also require search:public and an exact owner grant."},
	{"POST", "/jobs/{id}/cancel", "cancelJob", "discovery:run", "empty", "job", "200", "Cancel an active discovery as its initiator or the owner. Charges already incurred remain."},
	{"GET", "/providers", "catalog", "records:read", "", "sourceCatalog", "200", "List operation profiles without any provider request."},
	{"GET", "/owner/brief/{id}", "brief", "owner", "", "Brief", "200", "Check the current revision and assemble a local evidence summary with inspected passage bindings."},
	{"GET", "/owner/route-options/{id}", "routeOptions", "owner", "", "SourceOptions", "200", "Compare source operations, field losses and estimated limits for one private question without disclosing its values."},
	{"GET", "/owner/discovery", "arrivals", "owner", "", "discoveryProgress", "200", "Inspect provisional local and page arrivals for the current session."},
	{"GET", "/owner/providers", "settings", "owner", "", "providerSettings", "200", "Read masked session and installation limits offline."},
	{"POST", "/owner/provider-bindings", "bind", "owner", "binding", "bindingChange", "200", "Add or replace a session-only synthetic value. A new operation ID is required for rotation."},
	{"DELETE", "/owner/provider-bindings", "disconnect", "owner", "binding", "bindingChange", "200", "Erase the current binding and invalidate its handle."},
	{"POST", "/owner/provider-test", "testBinding", "owner", "binding", "bindingTest", "200", "Preview or confirm a one-request synthetic probe."},
	{"POST", "/owner/source-limits", "sourceLimits", "owner", "sourceLimits", "sourceLimitResult", "200", "Preview or confirm a source stop or a bounded request rate."},
	{"POST", "/owner/limits", "limits", "owner", "limits", "limitResult", "200", "Preview or confirm ceilings without resetting usage."},
	{"POST", "/owner/cache", "clearCache", "owner", "confirmation", "cacheResult", "200", "Preview or discard this owner's temporary metadata pages."},
	{"POST", "/owner/cleanup", "cleanup", "owner", "confirmation", "Cleanup", "200", "Preview and confirm eligible disposable files only."},
	{"POST", "/owner/withdraw", "withdraw", "owner", "withdrawal", "withdrawalResult", "200", "Preview and apply a rights withdrawal."},
	{"POST", "/owner/clients", "grantClient", "owner", "client", "clientGrant", "201", "Create a short-lived grant on one approved snapshot."},
	{"POST", "/owner/revoke-client", "revokeClient", "owner", "revocation", "revokedClient", "200", "Revoke a local client by actor."},
	{"POST", "/example", "example", "import:write", "empty", "saved", "201", "Load the authored study in an empty library or reopen it."},
	{"POST", "/imports", "import", "import:write", "upload", "imported", "201", "Import a permitted local file and a rights declaration."},
	{"GET", "/searches", "questions", "search:local", "", "Question[]", "200", "List saved question revisions."},
	{"POST", "/searches", "saveQuestion", "search:local", "Question", "questionID", "201", "Save a new immutable question. Supply previous for a revision."},
	{"GET", "/searches/{id}", "question", "search:local", "", "Question", "200", "Read a question and reviewed variants."},
	{"POST", "/searches/{id}/preview", "localPreview", "search:local", "empty", "strategyPreview", "200", "Preview the exact local strategy."},
	{"GET", "/searches/{id}/runs", "listRuns", "search:local", "", "string[]", "200", "List saved snapshot IDs, newest first."},
	{"POST", "/searches/{id}/runs", "run", "search:local", "local", "job", "202", "Run local search and optionally compare to a base snapshot."},
	{"GET", "/jobs/{id}", "job", "search:local", "", "job", "200", "Read job state including interruption."},
	{"GET", "/runs/{id}", "snapshot", "records:read", "", "page", "200", "Read a scoped snapshot and a page of ranked editions."},
	{"GET", "/runs/{id}/hits", "hits", "records:read", "", "page", "200", "Page hits with a signed, snapshot-specific cursor. An all-failed result returns 503."},
	{"GET", "/runs/{id}/coverage", "coverage", "records:read", "", "Coverage[]", "200", "Inspect gaps, attempted routes and source limits without fan-out."},
	{"GET", "/runs/{id}/diff", "compare", "search:local", "", "Change[]", "200", "Compare two snapshots or the previous base with recovery context."},
	{"GET", "/runs/{id}/stream-preview", "streamPreview", exportPermission, "", "streamPreview", "200", "Review a local or redacted bundle without a persistent write."},
	{"GET", "/runs/{id}/stream", "streamBundle", exportPermission, "", "Bundle", "200", "Download the reviewed bytes using the quoted preview digest in If-Match. No disk requirement."},
	{"GET", "/runs/{id}/screening", "panel", "screen:read", "", "screeningQueue", "200", "Read a blinded panel or adjudication queue when lab mode is enabled."},
	{"GET", "/runs/{id}/findings", "findings", reviewPermission, "", "Findings", "200", "Inspect reviewed study groupings, claim links, date precision and topic counts."},
	{"GET", "/runs/{id}/review-state", "reviewState", reviewPermission, "", "ReviewState", "200", "Read checked events, citation issues and withheld claim counts for the current revision."},
	{"GET", "/runs/{id}/reviews", "events", reviewPermission, "", "Event[]", "200", "Inspect the library review history for visible editions."},
	{"GET", "/editions/{id}/artifacts", "attachments", attachmentPermission, "", "AttachmentPage", "200", "List separately retained local files and current comparison digests, newest first."},
	{"POST", "/runs/{id}/attachments", "inspectAttachment", attachmentPermission, "Inspection", "saved", "201", "Inspect a selected local copy in a new snapshot. Never transfer an earlier claim."},
	{"GET", "/editions/{id}", "edition", "records:read", "", "metadata", "200", "Read scoped metadata and the current status warning."},
	{"GET", "/editions/{id}/passages", "passage", "passages:read", "", "Passage", "200", "Read a bounded UTF-8 span and locator. Offsets are half-open."},
	{"GET", "/editions/{id}/integrity", "integrity", "passages:read", "", "integrity", "200", "Rehash permitted local bytes without returning the document."},
	{"GET", "/editions/{id}/reading", "readingPage", "owner", "", "readingPage", "200", "Read a saved text section or the text layer of one physical PDF page."},
	{"GET", "/editions/{id}/page", "pageImage", "owner", "", "png", "200", "Render one physical page with the isolated helper."},
	{"POST", "/editions/{id}/locations", "locations", "import:write and records:read", "empty", "availableEdition", "200", "Check an existing local location without network access."},
	{"POST", "/editions/{id}/locate", "locate", "import:write and passages:read", "literal", "bounds", "200", "Locate a unique literal or an opt-in layout reading. Return source UTF-8 byte positions."},
	{"POST", "/editions/{id}/artifacts", "attach", "import:write and records:read", "upload", "imported", "201", "Attach local bytes as a distinct inspectable copy, preserving the original."},
	{"GET", "/evidence/{id}", "evidence", "passages:read", "", "Event", "200", "Revalidate the full local evidence link before returning the passage."},
	{"POST", "/evidence", "saveEvidence", "review:write", "Event", "revision", "201", "Append an edition-bound, explicitly reviewed quotation."},
	{"POST", "/relations", "saveRelation", "review:write", "Event", "revision", "201", "Append a typed relationship with rationale."},
	{"POST", "/decisions", "decide", "review:write or screen:write", "Event", "revision", "201", "Append a reasoned decision. A lab reviewer must send If-Match."},
	{"POST", "/adjudications", "adjudicate", "adjudicate:write", "Event", "revision", "201", "Resolve two blinded decisions using their IDs and If-Match."},
	{"POST", "/claims", "saveClaim", "review:write", "claimRequest", "revision", "201", "Append a statement and rationale for one run. Match each cited passage to the same run and edition. Keep unresolved and unsupported entries visible."},
	{"POST", "/notices", "saveNotice", "review:write", "Event", "revision", "201", "Record a dated edition warning."},
	{"POST", "/announcements", "saveAnnouncement", "owner", "linkRequest", "digest", "200 201", "Preview or save an owner-authored local announcement and permitted permalink. Requires local opt-in."},
	{"POST", "/notice-imports", "importNotices", "owner", "notices", "noticeResult", "200", "Preview and confirm a local notice CSV."},
	{"POST", "/simulations", "simulate", "owner", "simulation", "simulationPreview", "200 201", "Preview or confirm synthetic discovery. Each file requires confirmation. A display-only location_review is discarded before receipt storage."},
	{"POST", "/context", "context", "owner", "context", "contextPreview", "200 201", "Preview or confirm a paced official thread or recent sample."},
	{"POST", "/expansions", "expand", "owner", "expansion", "graphPreview", "200 201", "Preview or confirm a bounded citation graph using approved fixture seeds."},
	{"GET", "/watches", "watches", "monitor:read", "", "watchList", "200", "Read the enabled switch and reviewed recurring grants with activity history."},
	{"POST", "/watches", "watch", "owner", "watchApproval", "watchPreview", "200 201", "Review or confirm a limited recurring plan. Confirmation returns the watch ID and state."},
	{"POST", "/watches/{id}/control", "controlWatch", "owner", "watchControl", "watchState", "200", "Pause, resume or permanently revoke a reviewed watch."},
	{"POST", "/watches/{id}/run", "runWatch", "monitor:run and monitor:read and discovery:run", "empty", "job", "202", "Claim one due occurrence of the exact authorized watch."},
	{"GET", "/subscriptions", "subscriptions", "monitor:read", "", "Subscription[]", "200", "Inspect stepped schedules, including revoked grants."},
	{"POST", "/subscriptions", "subscribe", "owner", "subscription", "schedulePreview", "200 201", "Preview or confirm an expiring synthetic calendar."},
	{"POST", "/subscriptions/{id}/pause", "pause", "owner", "empty", "scheduleChange", "200", "Pause and block the next scheduled read."},
	{"POST", "/subscriptions/{id}/resume", "resume", "owner", "empty", "scheduleChange", "200", "Resume a paused grant before it expires."},
	{"POST", "/subscriptions/{id}/step", "step", "owner", "step", "saved", "201", "Simulate one occurrence against the real installation ledger."},
	{"DELETE", "/subscriptions/{id}", "unsubscribe", "owner", "empty", "scheduleChange", "200", "Revoke a calendar grant."},
	{"GET", "/alerts", "alerts", "review:read", "", "Alert[]", "200", "Read the latest 100 alerts with acknowledgment history."},
	{"GET", "/alerts/stream", "alertHistory", "review:read", "", "alertPage", "200", "Page the complete inbox, including acknowledged history, newest first."},
	{"POST", "/alerts/{id}/ack", "acknowledge", "review:write", "empty", "acknowledgment", "200", "Acknowledge an in-app change."},
	{"POST", "/exports", "export", exportPermission, "exportChoice", "exportPreview", "200", "Preview a pinned local or redacted bundle with an optional bibliography. A replay checks current rights."},
	{"POST", "/exports/{id}/confirm", "confirmExport", exportPermission, "digest", "artifact", "200", "Confirm this digest. The default returns evidence. A bibliography returns confirmation details for a separate ZIP download."},
	{"GET", "/exports/{id}", "download", exportPermission, "", "artifact", "200", "Read a preview or download the confirmed JSON or ZIP before expiry."},
}

func route(method, path string) bool { return routeName(method, path) != "" }
func routeName(method, path string) string {
	path = strings.TrimPrefix(path, "/v1")
	for _, op := range operations {
		if op.Method != method {
			continue
		}
		prefix, suffix, dynamic := strings.Cut(op.Path, "{id}")
		if !dynamic {
			if path == op.Path {
				return op.Name
			}
			continue
		}
		if !strings.HasPrefix(path, prefix) || !strings.HasSuffix(path, suffix) || len(path) <= len(prefix)+len(suffix) {
			continue
		}
		id := path[len(prefix) : len(path)-len(suffix)]
		if len(id) > 128 {
			continue
		}
		valid := true
		for _, r := range id {
			if !(r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r == '_' || r == '-') {
				valid = false
				break
			}
		}
		if valid {
			return op.Name
		}
	}
	return ""
}
