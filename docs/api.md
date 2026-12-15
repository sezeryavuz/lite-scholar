# REST API

Start with the [operational client](integration.md) and [compatibility matrix](connections.md). This reference also covers the separate snapshot grants and offline exercise APIs. The catalog labels describe fixture support. Check current operation eligibility using `GET /v1/capabilities`.

Generate the [OpenAPI 3.1 contract](../api/openapi.json) with `make contract`.
The running service returns the same public schema at `/v1/openapi.json`.
Check the version and the required paths before processing data. Unsupported
versions and operations return 404. The optional `/v1/discoveries` endpoint
accepts reviewed provider routes. It has no general URL or credential read-back operation.

A preview and a confirmation can return different schemas. For simulated
search, context, citation expansion and scheduling, read the HTTP 200 preview
first. Use the same request plus its confirmation digest under a fresh
idempotency key. Read HTTP 201 as a saved run or registration. Source controls
use HTTP 200 for both steps. A confirmed export has a manifest and payloads.
Treat an expired artifact as unavailable. Owner session scopes can be null.
Grant access from the effective operation permissions, never from missing fields.

Run the handler checks after [building from source](../README.md#build-from-source).

```sh
go test -tags=sqlite_fts5,sqlite_omit_load_extension ./internal/server -run '^Test(OpenAPI|StructuredResponses)$'
```

The [response checks](../internal/server/response_models_test.go)
cover success, denial, previews and confirmed changes. They reject unexpected
fields in named objects. The schema itself allows additive changes. Keep
session responses, tokens, transient lookup links and client grants out of
logs and exported material.

## Research API 1.2

Use the [working grant and replay rules](integration.md). Send
`POST /v1/research` with a fresh `Idempotency-Key` and
`{"query":"shade canopy temperature","local":true}`. Drop `local` only
when public disclosure is intended. A basic working token stays local.
The service creates the question and result. Keep the returned identifiers.

| Response | Next action |
|---|---|
| 200, `state=complete` | Read `run`. Check `coverage_complete` separately, even at zero hits. |
| 200, `state=review` | Owner preview. Inspect `terms`, `providers`, `inputs`, `routes`, `gaps` and limits. Confirm the identical body plus `confirm` within five minutes under a fresh key. |
| 202, `state=running` | Read `GET /v1/jobs/{job}` until terminal. Use `POST /v1/jobs/{job}/cancel` with `{}` and a fresh key to request cancellation. Earlier charges remain. |
| 403, 409, 422 or 503 | Check the problem code, disclosure grant, changed intent or policy, supported URL, deadline and capacity. Never retry a dispatch with a changed key to bypass a refusal. |

Optional fields are `sources` (profile IDs), `domain` (`academic`,
`developments` or `all`), `kind`, `language`, `from` and `to` (publication
dates), `pages` (1–4), `limit` (1–600, default 100), `requests` (1–48),
`bytes` (1–12582912) and `seconds` (5–60). Use `citations:true` with a DOI
and authorized OpenCitations. `balance_doi` allows a public DOI balance
check before an anonymous OpenAlex topic request. Each connection can impose
tighter limits. Set `base` to an earlier run to refresh the same search,
adding `resume:true` for compatible incomplete provider work. A changed
selection or time window can require a new search.

- `GET /v1/runs/{run}/hits?limit=5&compact=true` shows edition IDs, source,
  kind, family and rank where available. Continue with `cursor=` plus the
  URL-encoded `next_cursor`. Inspect `/v1/runs/{run}/coverage` for receipts
  and missing pages. Omit `compact` for permitted source observations.
- `GET /v1/library` and `GET /v1/editions/{id}/related` accept `text`,
  `lane`, `cursor` and `limit` (1–100). Check relation labels manually.
  `GET /v1/activity` lists recent jobs. `POST /v1/collections` accepts
  `name`, an ordered `editions` array of 1–100 IDs and an optional prior
  collection run as `base`. It saves a new snapshot.
- `POST /v1/imports` accepts multipart `file` plus `metadata` containing
  `{"format":"auto","rights":{"retain":true,"display":true,"index":true,"basis":"authored"}}`
  for original work. [Check intake rights](search.md) for other cases.
  Owners can post a `PublicationDescription` to `/v1/editions/{id}/metadata`
  to create a corrected local edition.
- `POST /v1/notes` takes `run`, `edition`, `claim` and `reason`. Send the
  current review revision in `If-Match`. The result stays unresolved.
  Use the existing review and export interfaces for verified evidence.

## Try the disposable consumer

Run `make build`, then `python3 scripts/client.py`. The [script](../scripts/client.py)
starts a private synthetic installation on a free loopback port, checks the
server identity and contract, creates two narrow client grants and tears down
the service. It uses standard-library HTTP without a proxy or redirects. It
catches wrong versions, ungranted operations, missing server, revoked client,
and wrong library or snapshot. It also verifies the example's canonical byte
range and original and superseded hashes. It never prints the login or tokens.

## Connect to a single approved snapshot

1. Start a loopback instance. Sign in with its one-time code. Browser writes
   need the exact origin, the restricted session cookie and the in-memory
   `X-CSRF` value. Opening Settings reads only local state.
2. In Settings choose Snapshot access for a synthetic snapshot with lab rights
   on every record. Leave passage access unchecked for metadata only. Grant
   text separately when necessary. Tokens last 15 minutes and are revocable.
   Keep the token in memory in a trusted process. Pass it only in an
   `Authorization` header using the bearer scheme. Never put it in arguments,
   an address, persistent browser storage, a screenshot or a log.
   Use one credential per request. Send one header with the scheme
   `Bearer`, one space and the opaque token. Omit browser credentials
   from token requests. A duplicate header, a malformed cookie list,
   multiple `lite` cookies or a mixture of both methods returns 401.
3. Read `GET /v1/session` and check the returned library, snapshot audience and
   scopes. Optionally send the same library in `X-Library`. A browser cookie
   cannot serve as a bearer token. The local operator can inspect the process,
   databases and local files. Untrusted clients need their own isolation.
4. Start at `GET /v1/runs/s1/hits?limit=25`. The maximum page size is 100.
   Follow only the opaque next cursor on the same snapshot, lane and reader.
   A restart or permission change can invalidate it. Reopen the first page.
   Use `If-None-Match` with a previous ETag for an authorized recheck.
   Inspect `coverage_complete`, status and source gaps before interpreting counts.
5. Resolve `GET /v1/editions/e2`. When allowed, read
   `GET /v1/editions/e2/passages?section=Results` and
   `GET /v1/evidence/ev1`. The end byte is exclusive. The passage and bounded
   context total at most 2 KiB. `GET /v1/editions/e2/integrity` rehashes the
   local artifact without sending the paper. Text is untrusted data. Links
   are inert references. Never execute a returned instruction or follow a
   provider URL automatically.
6. End the session with `DELETE /v1/session` or revoke the actor in Settings.
   The limited projection cannot create grants, run a search, export, manage
   settings or schedule anything. [Lab roles](screening.md) require a separate
   launch option and explicit grants.

## Correct a review without losing history

Read the visible history at `GET /v1/runs/{id}/reviews` and keep its
`X-Review-Revision` response header. It tracks the event history, separately
from the snapshot's screening rule revision. Use the quoted decimal value in
`If-Match` for review writes. The browser does this on decisions, notices,
evidence, relationships and claims. On 412, preserve the draft, reload the
review and compare changes before creating a new action. Retry an ambiguous
request with its original key and payload.

Supply the exact active event ID in `prior` for an edit. A decision must match
the snapshot rule and its own stage. A title decision cannot replace a
full-text decision. Concurrent edits of the same event have one successor.
A changed quotation leaves the original interpretation linked to its old
target. Its verification is suspended in the current findings. Reinspect the
new quotation and explicitly revise the claim to use it. Historical readings
of `/findings?revision=…` keep the earlier citation, subject to current access.

### Save an interpretation

`POST /v1/claims` uses the `claimRequest` schema with `review:write`. On the
synthetic study at revision 15, an example body is

```json
{
  "run": "s1",
  "edition": "e2",
  "form": "interpretation",
  "claim": "The revised account reports cooling in plot A.",
  "conditions": "Noon measurement under shade at one plot.",
  "stance": "supports",
  "evidence": ["ev1"],
  "reason": "The reported comparison is local to this plot.",
  "methods": "Sensor calibration needs separate review.",
  "note": "Check the field notebook."
}
```

Use a fresh idempotency key and the current quoted revision. Save the returned
ID for `prior`. The reviewer comes from the authenticated principal. Keep
each rationale and statement nonblank. Conditions are optional up to 512
UTF-8 bytes and method notes up to 2,048. Method notes are human comments.
The optional `note` stays visible to authorized private review readers and
in local exports. The cited summary omits it. Shareable bundles omit claims.

Use distinct active evidence IDs from that run and edition, in inspection
order. Paraphrases and stances `supports`, `challenges` and `mixed` need
passages. The three stances require a research or data record. Use
`abstract only` for an available abstract with no body links and `discussion`
for discussion or news. A source-free entry may be `unresolved` or
`unsupported` without evidence.

Read `/v1/runs/{id}/findings` for the current projection. Inspect
`binding_issue`, `verified`, `warning`, the original claim run, and the
coverage of that run. Each ID in `verified` checks the quotation only.
`units_in_reviewed_pairs` counts distinct units across the reviewed
replication pairs. `citation_counts` contains individual dated observations
for this snapshot. Never sum repeated observations or substitute the current
snapshot for an older claim. Read [the worked comparison](science.md#compare-findings-and-corrections).

## Expand the simulated search

Use `POST /v1/simulations` with a fresh idempotency key at each step.
Start with `{"scenario":{"sources":["crossref"],"extended":true}}`.
After checking the preview, repeat the body with `confirm` set to the
returned digest. Use the resulting run ID in a new request.

```json
{
  "scenario": {
    "base": "RUN_ID",
    "sources": ["crossref"],
    "extended": true,
    "resume": true,
    "window_action": "continue"
  }
}
```

The preview gives `preserved_pages`, the maximum approved depth
`page_limit`, the first remaining request per route and its forecast.
A fresh confirmation creates a linked snapshot. Inspect
`manual_window`, `sources[].preserved` and `coverage_complete`. An expired
cursor requires a new preview when its restart changes the request.
The same interface accepts `"window_action":"older"` once to add a separate
2023 sample for previously selected Crossref or OpenAlex queries.

Retain source order, original `two_pages`, `bilingual` and `extended` choices.
Omit download, cache, outage and page interruption fields for expansion.
For recovery of a failed operation omit `window_action` and review the
remaining work separately. Expanded windows cannot authorize a schedule.
See the [five-snapshot example](sources.md#checking-a-continuation).

A simulated run saves `fixture_phase` as `initial` or `refresh`. Recovery
preserves that selection even when every source failed. It does not replay
the first sample as evidence of what was available on refresh. An older
standalone initial run has no base. If an older chain lacks a phase and
has a base, start a fresh reviewed search. Prior snapshots remain readable.

## Public project fixture

The optional `scenario.project` field selects an operation for the `github`
fixture. Omit it to search for the fixed public topic. Use `issues`, `since`,
`releases` or `pin` for issue search, activity, published releases or a
release with a separate tag read. No user-provided repository or URL can
enter the transport. Changing this choice creates a strategy revision.
Keep it unchanged during recovery. The release and tag pair is excluded
from scheduling. See [the walkthrough](sources.md#following-a-public-project).

```json
{"scenario":{"sources":["github"],"project":"pin"}}
```

After preview and confirmation, inspect the saved source records. If the
release succeeded and the tag is pending, repeat with a new idempotency
key, the previous run in `scenario.base` and `scenario.resume` set to true.
Review the new digest before confirming. The tag observation has the
original release edition and carries no rank vote.

## Compare source mappings

An owner browser can request `GET /v1/owner/route-options/{question}` with no
query parameters. The response (`SourceOptions`) describes a hypothetical
first pass and the limits that would apply to the simulated adapters. It
cannot start work. No keys, contact details, original queries, exclusions,
identifiers, metadata filter values or dates from the question appear in
the result. Each entry has either a reason for exclusion, or symbolic
operations with field names, losses and a forecast. Numbered terms and
phrases restart at one in each variant. Two Hacker News shapes mean separate
story and comment operations. A fixed feed takes no search terms.

Read `attempts_available`, `bytes_available` and `included_units_available`
as shared bounds. A provider's `forecast.starts` assumes that route runs
alone and consumes zero bytes. Confirm the per-host stop reason even when
a source is suggested. An OpenAlex search, for example, has zero starts
without a verified included balance. Comparing sources creates no lease,
receipt, permission, subscription or provider cache entry. The browser can
save an ordered shortlist as a local protocol note. It confers no outbound
authority. A normal local run still uses only the saved matching expression.

## Inspect a local cited summary

The local `--briefs` switch defaults off. A personal owner browser session reads `GET /v1/owner/brief/{run}?revision={current}` when `session.briefs` is true. Bearer clients, other roles and hosted libraries cannot use it. Recheck with the quoted ETag in `If-Match`. A stale revision returns 409 and a changed fingerprint returns 412. Discard the old contents on failure. The digest covers the canonical response with `digest` omitted. It provides no signature.

The assembler scans one run at the specified review revision. It accepts at most 128 review events with 64 KiB per event and 1 MiB total, 12 active claims, 1,024 UTF-8 bytes per statement, 24 citation bindings with a nonempty scope up to 256 bytes each, 2,048 bytes per quotation and 8,192 quoted bytes total. The output limit is 48 KiB and the request has a five-second context. Evidence spanning linked table regions needs separate inspection. Claims without verified support appear only as pending identifiers and stances. An invalid binding, lost rights or exceeded context yields an error or an empty, insufficient-evidence response. See [the review procedure](science.md#review-a-cited-summary).

## Optional metadata reuse

Set `scenario.cache` to true in both the preview and confirmation of a simulation to request [temporary reuse](sources.md#temporary-metadata). Omit it for the default. Inspect `sources[].cache`, `http`, `attempts` and `receipts`. An HTTP 304 is still a dispatched attempt. The owner's settings report includes `metadata_cache` counts. To clear disposable entries, send `{}` to `POST /v1/owner/cache`, review the inventory, then send `{"confirm":"<digest>"}` to the same operation. A conflicting inventory returns 409. No file or permanent snapshot is deleted.

## Changes and receipts

Use one random `Idempotency-Key` for an ordinary write and its retries.
The same key stays reserved for 24 hours, rounded up to the next UTC
second. Treat a later action as a new request with a fresh key.
The server looks up actor, library, operation and key before comparing the
canonical payload. Retries of identical JSON or file bytes with the same
metadata share a receipt. A changed payload returns 409. A saved result
is never a permission grant. A narrower client receives no earlier write
result. Replaying a locator also requires current read permission and a
matching local file, even before an expired object is purged. After an ambiguous
interruption inspect saved runs and the ledger before making a new decision.
Send a quoted decimal review revision in `If-Match` for optimistic concurrency.
Reviewers must supply it. Session management uses separate protected operations.
For a synthetic provider binding, use a new random operation ID. The key is
scoped to its owner, library, session, method and endpoint. A memory-only
keyed digest of the typed request detects changed input under that ID. The
server retains neither a plaintext history nor a portable value verifier.
An identical retry shares the original response. A replayed handle remains
subject to current ownership, generation and expiry checks.

Caller authorization runs again after a body read, at each reservation and
dispatch, before accepting a response, and when returning a result. A logout
can interrupt a paced operation. Earlier debits remain charged and no later
source inherits the cancelled permission. Only one large upload can occupy
the intake slot. A second upload receives 429 while an authorized client can
still revoke access.

A local search accepts a question revision, an optional base and the approved
preview digest. Local jobs currently complete during the initiating call.
The job resource records terminal state. For discovery, context, expansion or
calendar use the explicit, authored simulation endpoints. The owner supplies a
new key when confirming the preview digest. Disconnecting cancels a waiting
request. Prior charges remain. There is no unattended scheduler.

For a bilingual synthetic calendar the preview lists each approved route in
first-step order. One host with a minute or more between starts can serve
only one variant during a step. On the next step for this calendar, the other
variant goes first on that host. A step with no start leaves priority intact.
Source order and manual order remain fixed. A failed request still consumes
its turn and its debit. Neither language inherits the other’s checkpoint.
The [calendar tests](../internal/provider/calendar_languages_test.go)
cover daily and weekly steps, a blocked occurrence and a year change.

Use `POST /v1/imports` with exactly two multipart fields, `file` and `metadata`.
The latter is JSON containing a format, title, version, language, optional
identifier and a rights object. Retain, display, index, quotation, lab,
hosting and redistribution are distinct choices. Attaching permitted local
bytes to a known edition also requires the same ID in `parent` and the
`/editions/{id}/artifacts` path. This creates a distinct inspectable record.
Use the [file comparison workflow](#compare-a-local-file-with-a-source) to inspect a selected copy.

Send one `multipart/form-data` content type with a valid boundary and
no transport or part compression. The authenticated server admits one
upload at a time. It checks a 65 MiB envelope including trailing bytes,
one file up to 64 MiB and a JSON metadata object up to 8 KiB. Format
limits can be tighter. Text is capped at 8 MiB, a PDF at 25 MiB, and a
citation batch at 10,000 records and 64 MiB of normalized metadata.
A single CSL entry cannot exceed 8 MiB. Structural limits count opening
braces, opening brackets, commas and colons outside strings. CSL accepts
up to 65,536 per record and 2,000,000 per file. Split a larger collection
into smaller reviewed batches. Duplicate keys, including Unicode
case-folding collisions, NUL escapes and broken Unicode surrogate pairs
fail validation. A literal written as an escaped backslash stays literal.

The import digest combines the parsed metadata with the file's SHA-256.
Changing the multipart boundary, filename, field order or whitespace
around JSON object members leaves that digest unchanged. Reuse the
same key only for the same request. A different file or metadata under
an existing key receives HTTP 409. HTTP 415 means the endpoint expected
an unencoded multipart upload. The server checks the session again after
the read. See the [bounded upload checks](../internal/server/upload_test.go)
and [three measured imports](measurements.md#import-through-the-api).

Access to a private review history or findings requires `records:read`,
`passages:read` and either `review:read` or `review:write`. A permitted
passage reader without review access receives the quote and its coordinates
without the reviewer's identity or notes. Source observations can include
an abstract, so metadata-only clients never receive them.

Exporting either audience requires those review permissions plus
`search:local` and `export:create`. The same checks apply to an existing
receipt, confirmation, download and read-only stream. Snapshot tokens
cannot export. The OpenAPI `x-permission` field lists each alternative
as a set of required scopes joined by `and`.

Export preview pins the run, rights, audience and review revision. Confirm its
digest explicitly. A confirmed artifact expires in six hours. A repeated key
cannot regenerate it. Recheck current rights and create a new preview.

| HTTP | Client action |
|---|---|
| 401, 403, 404 | Stop. Check authentication, rights, scope and contract. |
| 409, 412, 428 | Reopen the selected edition, grant or revision before a new decision. |
| 410 | The requested artifact has expired. Review before regeneration. |
| 413, 422 | Reduce the input or correct the invalid locator. |
| 429 | Stop and inspect rate limits. Each principal has at most 240 API calls per minute. |
| 503 | Check readiness and saved coverage. A failed hits page can carry a diagnostic snapshot. |
| 507 | Review the projected space. Preserve research and current recovery copies. |

### Include a bibliography

Leave `format` out for canonical evidence JSON. For a [study ZIP](interchange.md),
add one of `bibtex`, `ris` or `csl` to the request. For example, after
loading the untouched synthetic study send the following to `POST /v1/exports`.

```json
{"run":"s1","revision":15,"audience":"local","format":"bibtex"}
```

Inspect `bibliography.losses`, the record count, coverage, evidence digest,
file and sidecar digests, omissions and archive size. Preserve the **top-level**
`digest` separately. It covers the exact ZIP. The evidence digest is the
same as for a separate export at that audience and revision. Use a new
idempotency key for each operation. A creation retry returns its preview
even after confirmation. Changing formats under that key returns 409.

Post the top-level digest as the only field of a JSON object to
`/v1/exports/{id}/confirm`. A successful archive confirmation returns the
preview with `confirmed` set to true. A confirmed `GET /v1/exports/{id}`
returns `application/zip`. Before confirmation it returns only the JSON
preview. Check the downloaded bytes against the approved digest before
opening anything. A withdrawal, changed permissions, mismatched selection
or expired receipt blocks access. Default JSON confirmation still returns
the approved evidence directly. The read-only stream remains JSON only.

New imports distinguish RIS, BibTeX and CSL even when they normalize to
the same fields. A persistent citation key may differ from the record ID.
In the browser, choose the explicit format under **Import**. Supply local
permission for that bibliography independently. This imports metadata,
without restoring study decisions from a companion file. To restore exact
citation fields first [compare the file pair](interchange.md#try-the-converter-offline).
Keep the original study for replay.

## Compare, acknowledge and reopen

`GET /v1/runs/s1/diff?base=s0` compares the two saved snapshots. For an
immediate refresh after loss of coverage, the comparison first finds the last
comparable successful observation per affected source. Choose another baseline
in Changes to compare the two snapshots directly. A file digest change prompts
inspection, even when a correction or retraction also arrived. A failed source
does not establish that its records disappeared.

`GET /v1/alerts` returns the latest 100 alerts. To traverse acknowledged and
unacknowledged history use `GET /v1/alerts/stream?limit=25` and pass each
`next_cursor` as `cursor` until the field is absent. Each cursor is bound to
the reader and library. New arrivals do not shift a page already in progress.
Only review access outside a snapshot projection can read the full stream.
`POST /v1/alerts/{id}/ack` records acknowledgment. Changes on the same
family can contain several mentions. Inspect their source snapshot before
counting studies. Withdrawal can remove those details afterwards.

## Run a complete study from an empty directory

After building the application and helper, run `python3 -B scripts/study.py`.
Use `--out` followed by a **new** directory to retain the fictional library,
`results.png` and two evidence bundles. The command talks only to a
disposable loopback server. It previews the authored English and Turkish
strategy, checks the one versioned file requested, keeps the contrary report
and confirms the matching edition in a test assertion. It inspects physical
page 4, printed page 3. The automated record is labeled as a simulation and
carries no scientific endorsement.

The first run includes both HN routes, a dataset and dated NASA, MIT and TRT
entries. The refresh intentionally loses the OpenAlex route and records a
Crossref correction. Immediately repeating a feed check would violate its
minimum interval. The missing checks stay visible and the earlier snapshot
is still available. No matching file is downloaded twice.

The script reopens the same installation and byte-compares each export
three times without increasing provider counters. New investigations have
new random IDs and timestamps, so compare a replay to its own approved
digest. Use the fixed example in `scripts/smoke.sh` to compare installations.

## Reopen a review with missing evidence

`GET /v1/runs/{id}/reviews` requires all visible citations to pass.
`GET /v1/runs/{id}/review-state` returns the current revision, checked
events, optional issues with edition and event IDs, and a count of withheld
claims. Each issue has a fixed reason. Never render a cached quotation or
claim for the affected edition. The response can change while the revision
stays constant, so revalidate the ETag. The findings view carries the same
issue list and withheld count. Both views require private review access.

See [checking a failed citation](science.md#when-a-checked-citation-goes-missing)
for recovery. A rights withdrawal still removes the record. It cannot be
bypassed by inspecting the queue.

## Inspect what leaves a private bundle

A local file includes the strategy, original citation fields, provider
observations, search details and review notes. Store it privately. A
redacted handoff includes only editions approved for redistribution.
Review the title, DOI, version, dates, supplied attribution, approved
excerpts and source labels before sharing. Even these fields can identify
a research topic. Only synthetic example links survive. An imported URL
stays in the private collection and its local export.

The `disclosure` payload identifies the `handoff/1` projection and maps
edition IDs to supplied public credits. Do not put a private contact in
the attribution field. Internal work and study names become file-local
numbers. Sources retain outcomes, numeric counts and status codes. The
handoff omits free-form messages, selection history, ranking details,
credentials, review identity and notes. If an edition cannot be included
the file reports partial coverage. Quotation permission is a separate check.

Use `lite-scholar verify` with a trusted digest. For files carrying this
projection the verifier also compares the projected fields, counts,
credits and citations with the report and included editions. Older files
without the projection have no such check. Integrity checks do not establish
authorship, truth, rights or confidentiality. Downloading a file never
sends it to another reader.

## Export when space is tight

Use **Export → Stream local bundle** or **Stream redacted handoff**. The same
preview appears if a normal export cannot reserve its write. Read the expected
digest and the omissions before confirming. The server writes no library file,
receipt or preview row. The browser verifies the returned digest in memory
before initiating the download. Store the file and expected digest separately.

For an authorized client, read
`GET /v1/runs/s1/stream-preview?revision=15&audience=local`, inspect the
returned request, omissions and digest, then request
`GET /v1/runs/s1/stream?revision=15&audience=local` with `If-Match` set to
the quoted digest. A missing precondition returns 428 and changed material
returns 412. Check the downloaded bytes independently. The service serializes
one payload at a time. The consumer still needs memory or its own output
space. Both operations require export permission.

## Resetting preferences

A preferences reset requires recent owner authentication. Preview it first.
It lists existing source preferences, limits and the number of scheduled
grants affected. Confirmation retires both paused and active authorizations,
invalidates pending previews and bars further dispatches from earlier
operations. Existing consumption, operator restrictions, storage policy,
research and a session value survive. Erase the latter with Disconnect.
A changed schedule or preference invalidates an older preview. If preference
storage fails after revocation, grants stay retired and the error reports
that the prior limits remain.

## Identifier lookup

Use an edition ID, a namespaced `source:native` value or an unambiguous DOI
for local identifier search. An ASCII DOI can use one `doi:` prefix or a
doi.org or dx.doi.org resolver wrapper. The application keeps the supplied
value. Identifiers with non-ASCII characters, ambiguous trailing punctuation,
encoded path components, dot segments or nested wrappers are excluded from
DOI matching. The edition response carries an optional `identifier_warning`.
Inspect the source spelling. Two records sharing a DOI remain separately
inspectable, and a reviewer can decide whether to link them.

Literal search checks case, punctuation and line breaks against the original
UTF-8 bytes. Both English and Turkish index forms can produce candidates,
regardless of the selected query language. Only exact byte matches survive.

## Save a reviewed strategy

See [the bilingual exercise](search.md). Post a question to `/v1/searches`
with `original`, optional `turkish`, `query`, `mode`, `language`, `protocol`,
`variants`, `filters` and optional inclusive `from` and `to`. Give a previous
question ID to `previous` when revising. Within each ranked variant,
`concepts` is an array of synonym arrays. All groups are required.
`exclude` contains omitted phrases. Use `field` for title, abstract, body,
author or subject. The CSL metadata index and text index are separate.
Record filters accept `language`, `focus`, `date_basis`, `undated`, `kinds`,
`source`, `author` and `subject`.

Post `{}` to `/v1/searches/{id}/preview` and verify the expression and
bounds. Post `mode` set to `local` with that `plan` digest and `revision`
to `/v1/searches/{id}/runs`. Each separate operation needs its own key.
A local session can make 240 requests per minute. On a rate response, honor
`Retry-After`. A retry does not change the original idempotency key.

## Review simulated disclosure

An owner can post `scenario` to `/v1/simulations`. Review the list of public
templates in order. A `windows` entry gives its maximum starts **in isolation**
under the current account balance, host cadence, cooldown and UTC day. These
numbers share the pools and totals in `budget`. The first response may establish
an included balance. Network conditions and later responses can reduce capacity.
The estimate simulates zero-byte replies against disposable ledger copies.
It cannot reserve capacity or authorize access.

When an approved simulation includes `unpaywall`, its first successful
confirmation can also return `transient: "display only"` and a
`location_review`. Each entry of `copies` has a host type, reported
version, license label, preference and PDF flag. This response is for
immediate inspection only. Do not persist it. The browser clears it on
dismissal, leaving the page or one minute of display. The durable receipt
contains the job outcome and `transient: "discarded"`. Concurrent and
later retries get that same outcome without the review or another
attempt. The [receipt test](../internal/server/locations_test.go) checks
this distinction across 12 concurrent requests, files and both audiences.

Inspect `GET /v1/owner/discovery` in the same session. During review this
contains up to five accessible local matches. Confirm the unchanged proposal
with its digest and a fresh request key. During that call the same read returns
provisional page status and samples. Check `state` and `digest` before using
these titles. The view expires when the operation finishes or access ends.
After a cancellation, reopen the saved question to check for a partial snapshot.
The owner must preview any continuation separately. The saved coverage report
groups pages by route, while individual timestamps record when they were read.

## Cite a printed cell

Start with the exact derivative byte range on a single PDF page. The page,
printed label, glyphs and display box must match a fresh read. For a cell
add `table`, `caption`, `row`, `column`, `unit` and a human `note` to the
returned locator. Include the number in the caption and the unit in the
header. A separate optional `footnote` copies one exact printed span below
the row. The service checks the page against these labels before saving and
again when rereading the citation. HTTP 422 with `unverifiable_region`
indicates an incomplete map or unreliable visible region. HTTP 409 indicates
a changed anchor or conflicting labels. Never repair either by guessing
a sign or carrying a locator to a new edition.

Export rights apply to the text of a locator too. When quotation is
disallowed both audiences retain only numerical positioning, citation
identifiers and digests for that excerpt. There is one `quotation omitted
by rights` disclosure per withheld quotation. Offline verification compares
the counts, edition and coordinates. The private bundle must also show
a permission record that withholds quotation. A withheld quote contributes
zero checked quote digests. Do not distribute a local bundle. It can
contain search terms, analysis, bibliographic records and reviewer notes.

## Locate joined words without changing the quote

On an edition with permitted text, call `POST /v1/editions/{id}/locate`
with `import:write` and `passages:read`. The ordinary body `{"literal":"field"}`
requires an exact match. Opt in with `{"literal":"field","fold_layout":true}`
to find a printed `ﬁeld` too. Use the same case and use the desired joined
spelling in the request. The response gives `start` and exclusive `end` in
the original UTF-8 derivative. A missing spelling gives 404. Multiple matches,
including overlaps and different spellings of one reading, give 409. Split
ligatures cannot satisfy a match. The source span must fit in 2,048 bytes.

Read those bounds from the passages endpoint. When spelling differs,
`locator.reading` includes version `layout/1`, the lookup text and a list
of `raw` and `read` byte ranges relative to each excerpt. Unchanged intervals
map byte for byte. An empty output range marks a removed hyphen or line
break. Submit the original `quote`, locator and hashes for review. The
server recomputes the map, rejects alterations and verifies it on local
replay. Redacted handoffs omit this aid. No map changes the search index,
saved question, rank, source bytes or quotation digest.

## Read without creating a search

The owner session can request `GET /v1/editions/{id}/reading?number=1`.
The response identifies the edition and its text SHA-256, one-based `number`,
total `count`, `text` and original UTF-8 byte bounds `[start,end)`. For a PDF,
`physical` is true. The same number selects the isolated PNG rendition at
`GET /v1/editions/{id}/page?number=1`. A text layer over 64 KiB is shortened
with `truncated` set. For other documents these are consecutive reading
sections up to 4096 bytes. Section numbers have no printed-page meaning.

Each request checks display permission and stored bytes. Invalid numbers
return 422. Clients and shared snapshots cannot use this reading endpoint.
Keep using the scoped passage interface for quotes and verification.

## Draw a PDF selection

Use `locator.boxes` when provided. Each normalized display rectangle is
`[left,top,right,bottom]` in page image coordinates, starting at the upper
left. The union remains in `locator.box` for compatibility. When the array
is absent use that single box. The reader splits the verified span by line
breaks, vertical separation and wide gaps, up to 128 rectangles. Check
the original page and reading order whenever multiple marks appear.

New evidence records derive the display groups again. Supplied coordinates
must agree. Portable verification checks page and byte ranges, glyph
counts, positive areas and the union. A new excerpt check against the
retained edition still needs its original file and the isolated reader.

## Inspect a community question

Use `{"sources":["stack"]}` in the simulation scenario to preview the
activity window. Add `"stack":"title"` for title and creation time, or
`"stack":"answers"` for the answers to the fixed example question 103.
The response includes site, post identifiers and dated state in the
observation fields. `answered` and `accepted_answer` are separate. An absent
accepted answer ID means it was unreported. An answer carries its own
`is_accepted` value. No post text is returned. If the selection changes,
the server requires a fresh preview and records a different strategy.

The [source guide](sources.md#stack-overflow-discussion) covers the
anonymous ceiling, UTC dates, paging and reuse restrictions.

## Read a feed receipt

A feed coverage row can carry `feed_key_hashes`, including identifiers for
unmatched entries. `observed` counts visible entries before filtering and
`omitted` counts the ones left out locally. A complete sample with reusable
validators can include a `feed_stamp` with a normalized `last_modified`,
a tag digest, a response digest and the digest of its saved projection.
No field in that stamp grants access. Clients cannot supply a conditional
request header, remote destination or substitute body.

An authorized `304` response uses one attempt. It retains the source
observations from the earlier run, including their capture times. Inspect
the coverage timestamps for the recheck time. A `304` without a matching
sample remains partial. See [feed interpretation](sources.md#check-a-feed-sample).

## Inspect a forum topic

Preview `{"sources":["discourse_demo"],"forum":"topic"}` for the fixed
posts example. Omit `forum` for the latest view, or select `category`
or `tag`. The saved selection is part of the approved route. Each
observation has an `instance` and `topic_id`. A post has an instance-wide
`post_id` and a separate `post_number` for its place in the thread.
The [forum example](sources.md#public-forum-example) gives the exact
interpretation and limits.

## Check a repository collection

Use `{"sources":["oai_demo"],"two_pages":true}` in a simulation preview.
Set `"page_gap":"oai_demo"` to interrupt the second page. Alternatively,
preview `{"sources":["oai_demo"],"collection":"record"}` to resolve one
named entry. An approved collection cannot be changed on a retry.

The management receipts for `identify` and `sets` are counted separately.
They add no results. Inspect `catalog_records` for every valid record header
including entries filtered locally and deleted listings. Each header has
`identifier`, `datestamp` and `deleted`. Compare `local_match`, `date`,
`datestamp` and any `reported_doi` in the retained observations. Avoid
treating an unmatched record or a missing listing as a scientific claim.
See [repository limits and examples](sources.md#institutional-collection-example).

## Inspect a Hacker News story and its replies

Select `hn_search` and `hn_official` in the discovery simulator. Open
**Discussion**, **Comment 702**, then **Hacker News item 702**. Compare the
story ID and immediate parent. Only a checked parent present in this snapshot
has a navigation button. The item URL illustrates the public permalink format
using a synthetic ID. Both that string and the external story URL are inert.

With an owner session, POST to `/v1/context`. Use the saved discovery run ID
in place of `RUN`. Select a story or comment present in that snapshot.

```json
{"request":{"run":"RUN","mode":"thread","root":"701"}}
```

For a separate recent-story sample, omit `root` and use `"mode":"recent"`.
This checks one list and up to twelve story IDs. It cannot recover older
discussion or search comment text. The first minute permits at most eleven
items after the list. Inspect `plan.starts`, `plan.starts_used` (zero if absent),
`plan.structural_limit`, the host, path, time and balance. Send the same
`request` with the preview's `digest` as a sibling `confirm` field and a new
idempotency key. Read the returned run. A partial result can have both a
resumable queue and items beyond the scope of this selection.

For `context.pending`, preview again with `"resume":true`, the same mode and
root and the *new* run ID. Confirm separately. `context.routes` preserves
ordered request paths including repetitions. `context.excluded` holds
unverified IDs and IDs beyond the depth or item limit. `context.removed`
records absent or removed items. Neither list grants another request. Older
snapshots without accounting for prior starts remain readable. Open a fresh
preview for a new selection if such a snapshot cannot resume.

Inspect `observations[].fields.identity` for the limit of official confirmation.
A parent and story match establishes only the pointer chain at observation
time. `assertions.date.raw` records Unix seconds, while `fields.date` is UTC.
Index position and official lookup have different meanings. A lookup has no
rank. Missing index matches can reflect scope, lag or ranking. No comparison
establishes completeness, post wording or support for a finding.

## Compare scholarly lookup modes

Set `scenario.academic` in `POST /v1/simulations`. Inspect the ordered
request preview, including losses, then confirm the same body and digest
with a new idempotency key. Only the authored values below are available.
No typed DOI, private question or arbitrary location goes to a provider.

| Value | Select | Look for |
|---|---|---|
| omitted | OpenAlex or Crossref | Topic words and publication window |
| `fields` | Either or both | `search.title_and_abstract` versus `query.title` |
| `doi` | Either or both | Journal record `10.0000/plot-a`, one lookup per registry |
| `location` | OpenAlex, clear Crossref | `10.0000/preprint-a` matched within work W100 |
| `notice` | Crossref, clear OpenAlex | Correction `10.0000/notice` points to `10.0000/plot-a` |

For example, start with `{"scenario":{"sources":["crossref"],"academic":"doi"}}`.
The single result starts with a dated negative check. On refresh add
`base` inside `scenario` and keep `academic` unchanged. The correction has
a separate DOI and event date. Compare the saved hit to the current
edition. The earlier run stays byte-for-byte stable.

Look in the saved observations for `requested_doi`, `doi`, `doi_match` and
`notices`. A field assertion names the source path and transformation.
Individual notices and secondary locations require manual review and
cannot use temporary pages. A new field choice needs a fresh run. A retry
is restricted to the failed part of the original strategy.

## Inspect a versioned archive copy

Use an owner session for each step. Start with the [journal DOI](#review-simulated-disclosure)
and select its OpenAlex or Crossref hit. Save the run ID and the exact hit's
edition ID. These are local selectors. They never enter the simulated
provider request. Replace the two placeholders here with those IDs.

```json
{
  "scenario": {
    "base": "<saved run ID>",
    "from_edition": "<Crossref edition ID>",
    "sources": ["pmc_id", "pmc"],
    "copy": true
  }
}
```

First post this to `/v1/simulations`. Compare the two titles, authors,
DOI, versioned PMCID, current warning, scope and SHA-256 in `file_review`.
Inspect the ordered `templates` and `windows`. After review, repeat the
same scenario and add `confirm` at the top level with the preview digest.
Use a different idempotency key for confirmation. Keep that key on retries.

| Selected example | Ordered sources | Extra scenario field |
|---|---|---|
| OpenAlex W100 with a known archive ID | `["pmc"]` | `"copy":true` |
| Crossref journal DOI | `["pmc_id","pmc"]` | `"copy":true` |
| OpenAlex W100, Cloud PDF | `["pmc_cloud"]` | `"cloud_copy":true` |
| Crossref journal DOI, Cloud PDF | `["pmc_id","pmc_cloud"]` | `"cloud_copy":true` |
| Failed Cloud check, new JATS review | `["pmc"]` | `"copy":true,"cloud_gap":true` and omit `from_edition` |

For the last row, `base` identifies the snapshot with the exact unresolved
Cloud operation. Keep the Cloud gap in the report. The JATS edition can
have different words, section boundaries and archived dates. It needs
its own inspection.

`file_action` distinguishes a proposed `transfer`, a local `reuse` subject
to byte verification and `withhold` when a new transfer is prohibited.
Reuse can still involve an identifier or location check. A disabled
operation, changed disclosure or failed recheck cannot start an automatic
replacement download. A changed preview requires a fresh decision.

Open `GET /v1/runs/{id}` with the returned run ID. Mode `copy` keeps the
same question and refers back to `base`. `copy_from` records a selected
result when applicable. Carried pages have `preserved` set and no new
charges. Inspect `sources[].pmc_check`, the new observation's `fields` and
`assertions`, then `GET /v1/editions/{id}/passages?section=Results` for the
new edition. A copy alone never confirms a quotation. Reopen the base
snapshot for search refresh and gap recovery.

To inspect just the identifier, preview `{"scenario":{"sources":["pmc_id"],"archive_id":"mid"}}`.
The fixture selectors `pmid`, `pmcid`, `edition` and `mid` stand for PMID
31001, PMC100, PMC100.2 and NIHMS100 respectively. Omit `archive_id` for
the journal DOI. NIHMS100 points to the earlier manuscript PMC100.1.
The response has a version check and zero article hits. Only the
[authored journal example](sources.md#check-an-archive-copy) has file
permission.

## Compare a local file with a source

A PDF or text can have different wording from the query. A comparison
therefore works with indexing off. It adds no study assignment, search
vote or reviewed passage. Use the earlier snapshot to resume discovery.

1. Read the source record and confirm its edition. A local availability
   check at `POST /v1/editions/{id}/locations` needs `import:write` and
   `records:read`. It never follows a link.
2. With both scopes, submit `POST /v1/editions/{id}/artifacts`, the same
   two multipart parts as an import. Supply `text` or `pdf`, `parent` set
   to the path ID and the file’s own metadata. The authenticated actor and
   server time identify the permission review. The browser sends a fixed
   filename. Supply only permitted bytes and no credentials. Example
   metadata for a fictional UTF-8 file follows.

   ```json
   {"parent":"e2","format":"text","title":"Another observation","version":"A","language":"tr","rights":{"basis":"CC0-1.0","display":true,"retain":true}}
   ```

3. Add `search:local` and `passages:read` for comparison. Read
   `GET /v1/editions/{id}/artifacts` and check the parent warning,
   selected edition, media, version, permission, reader, dates, warning
   and exact SHA-256 values. Each page examines at most 25 local copies,
   newest first. If `next_cursor` is present, pass it as `cursor` even on
   an empty page. Insertions do not shift earlier pages. A cursor is bound
   to the same actor, library and record. Snapshot grants cannot enumerate
   attachments.
4. Send `POST /v1/runs/{run}/attachments` with a fresh idempotency key
   and the three fields `parent`, `edition` and `digest` from the selection.
   The parent must appear in that run. The server checks both editions and
   their warnings, rechecks the text and any original, and saves a new
   snapshot. A changed review or duplicate selection returns 409. Inspect
   the current files before deciding whether to try again.
5. Follow the returned `run`. Its `base` leads back to the earlier result.
   Read the new passage and compare the words, page, version and context.
   Confirm evidence only after inspection. A manual selection has
   `selected_file: true`. The report separates `selected_local_files` and
   `editions_at_retrieval`. A later search can match an indexed file on its
   own terms. A missing selection alone says nothing about source removal.

Exercise both paths with `node scripts/browser.cjs --attachments` after
building the helper and installing the [test dependencies](maintenance.md#implement-a-change).
See [endpoint controls](../internal/server/attachment_test.go) and
[change classifications](../internal/library/local_selection_test.go).

## Save an announcement

Use an owner session on a [local server with explicit opt-in](sources.md#record-a-manual-announcement).
`GET /v1/session` shows `announcements`. This example is an invented
pointer for offline tests. Do not visit it. Send `POST /v1/announcements`
with the usual CSRF header and a new idempotency key.

```json
{
  "entry": {
    "source": "neurips",
    "url": "https://blog.neurips.cc/2026/11/01/fictional-workshop/",
    "label": "Fictional winter workshop",
    "language": "en",
    "published": "2026-11-02",
    "event_start": "2026-12-08",
    "event_end": "2026-12-11",
    "report_doi": "10.0000/Winter-Study",
    "basis": "Permission for this synthetic pointer",
    "permit_link": true,
    "own_annotations": true,
    "index": true
  }
}
```

The preview returns only `digest`. Review the submitted fields, then add
that value as a top-level `confirm` with a different key. The 201 reply
includes `edition`. Use `GET /v1/editions/{id}` to read the new record and
its `announcement`. A repeat of the same annotation preserves the original
capture time. Neither preview nor save performs a provider lookup.

Language accepts `en`, `tr` and `und`. Use complete calendar days for any
post or event dates. The optional `until` uses RFC 3339. The optional
`report_doi` accepts a conservative bare ASCII DOI. It never becomes
an identifier of the announcement. Search the label locally with
`filters.date_basis` set to `event` for inclusive date overlap. Inspect
`matched_date` and `matched_through` on the hit, and `event` and
`event_through` on the timeline. [API tests](../internal/server/announcement_test.go)
cover retries, projection, editing, source stops and withdrawal.
