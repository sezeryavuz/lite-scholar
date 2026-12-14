# Source review and extension · version 1

## Inspect a route offline

Open **Settings → Providers** as the owner. Expand a source, its **Origin and terms** and an operation. Inspect the disclosure and limits before trying the separate discovery simulator. Opening settings uses the local installation only. Source links in this view are inert. For the separate manual HTTPS path check [connection eligibility](connections.md). The offline catalog documents parser support. Only the runtime capability view reflects startup configuration, and a preview is required before any provider request.

For a machine-readable register run the following in a [built checkout](../README.md#build-from-source). The command reads embedded public data. It needs no library, connection or account.

```sh
bin/lite-scholar profiles | python3 -c '
import json, sys
v = json.load(sys.stdin)
assert v["network"] == "off" and v["payable_usd"] == 0
assert all(not s["live"] for s in v["sources"])
for source in v["sources"]:
    profile = v["operations"][source["id"]]
    for op in profile["operations"]:
        print(source["id"], source["access"], op["name"], op["state"],
              op.get("limits", {}).get("spacing_ms", "n/a"), op["reason"])
'
```

The [registry](../internal/provider/profiles.tsv) lists 43 profiles, including separate access modes. [Review notes](../internal/provider/evidence.go) supply the public reading list and context. [Descriptions](../internal/provider/contract.go) and [operation limits](../internal/provider/budget.go) feed the CLI, `GET /v1/providers`, settings and tests. A review date records a reference check. The independent reviewer remains pending. The first review window ends at the start of 2027-03-13 UTC. After expiry a fixture route stops until reassessed. A failing regression at that boundary needs an explicit policy update. Never change the clock to clear it.

| Path | What to inspect | Limits of this exercise |
|---|---|---|
| OpenAlex and Crossref | Work or DOI match, field loss, source rank, version, index vs publication clock, correction relations and graph direction | Authored records only. A related work is a candidate. Missing DOI status is unchecked. No Plus, remote ranking, content service or prepaid path. |
| PMC and publisher locations | [ID converter](https://pmc.ncbi.nlm.nih.gov/tools/id-converter-api/) mappings for base, current, explicit version and manuscript, [JATS](https://pmc.ncbi.nlm.nih.gov/tools/oai/) and [Cloud](https://pmc.ncbi.nlm.nih.gov/tools/pmcaws/) evidence | One separately chosen synthetic copy, verified identifier, license, edition and digest. Publisher files, legacy services and unverified manuscript copies stay unavailable. |
| HN | [Algolia](https://hn.algolia.com/api) story and comment searches and [official v0](https://github.com/HackerNews/API) IDs, parent, children and deletion gaps | Separate unconfirmed hits, sampled recent stories and bounded context. A list consumes a request. No historical completeness or rights to repost discussion. |
| NASA, MIT, TRT, TÜBİTAK and W3C | Source link, original language, timestamp and inclusion in the fetched window | Local filtering over synthetic feed pages. No backfill or article download. Journal releases, institutional news and standards coverage differ. |
| arXiv, PubMed, Europe PMC and TR Dizin | Preprint version, PMID, record key, language, field or year precision, national coverage | Contact, license, reuse and quota checks depend on the route. A record in two indexes can still describe one experiment. |
| DataCite, Zenodo, OpenML and OpenAIRE | DOI or local ID, explicit version, data relationship and credit | No dataset downloads or inferred file rights. Guest and attribution checks remain open. |
| OpenCitations, Unpaywall and notices | Incoming and outgoing DOI edges, location hints and status changes | No publication text or redistributable database. The local notice importer needs an exact edition and a dated, credited CSV. |
| GitHub, Stack Exchange and DOAJ | Public repository, issue vs PR, release, site-specific question and journal identifiers | Selected metadata templates only. No repository clone, code execution, asset retrieval, posting or guaranteed recent journal coverage. |
| [Conference and research blogs](#record-a-manual-announcement) | Owner-entered NeurIPS Blog and Google Research Blog permalinks, observation time and local annotations | Optional local module. No post fetch, source text, automatic report lookup or feed. |
| Discourse, OAI institutions, reports and other aggregators | Explicitly unavailable, manual or unverified rows with the missing prerequisite | A named institution or forum, a reviewed feed, evidence of public distribution or an access agreement may be needed. No generic web fetch. |

The simulator uses fixed, authored terms, response bodies and file rights. Some operations have parser and template exercises only. Metadata exposed by the simulator can exceed what an actual provider permits retaining. Never point it at a service or replace the test transport with the default HTTP client. Unavailable operations should keep a reason, a disabled state and a deliberate manual alternative. A proposed fallback needs its own preview and allowance.

## Check rights and quotas

Work from a specified revision, the register and public primary documentation. For an assigned review, keep unpublished findings in a new private directory. Write only the agreed source profile, implementation and tests. Budget 15 minutes for the offline checks. No step authorizes an account, a live request, a rights decision or a new dependency.

1. Identify each host, path, API version, operation and access mode. Distinguish anonymous, approved contact, account, unsupported and manual modes. Record the official terms, rate documentation, date, applicable region, purpose, expiry, reviewer and evidence of a non-billable path. Keep account details out of the record. Unknown totals or reset times remain unknown.
2. Check fields individually for transient processing, caching, display, durable retention, indexing, export, sharing and attribution. Treat file, figure, abstract, discussion and metadata rights separately. Check downstream withdrawals. A locator grants no copy rights. Preserve an authorized pointer or mark the gap where text cannot be kept.
3. Review [included units](https://help.openalex.org/access/example-costs/), [shared IP limits](https://help.openalex.org/api/authentication/), [prepaid behavior](https://help.openalex.org/access/pricing/) and [Crossref tiers](https://www.crossref.org/documentation/retrieve-metadata/rest-api/access-and-authentication/) independently. In this build an OpenAlex search costs ten simulated units, an incoming list one and a singleton zero. The installation caps the simulation at 500 units per day, with zero payable overflow. Unknown balance blocks a metered request. Keys that might draw paid funds stay disabled. The Crossref contact probe uses a synthetic header. Ordinary lookups and public searches are keyless.
4. Check the minimum of authorization, operator policy, preferences, source caps, shared allowances and remaining capacity. Apply the longest spacing and earliest expiry. A response can reduce available units. A missing header supplies no new grant. Observe actual billed-attempt accounting even when a call fails. Never rotate identity to bypass a limit.
5. Compare [review notes](../internal/provider/evidence.go) against official documentation again before changing status. Hand off source and operation, public links, scope, allowed fields, intended purpose, restrictions, clock, test cases, coverage gap, proposed expiry and unresolved decisions. A second reviewer must assess eligibility and scientific coverage independently.

Two simultaneous, equally authorized runs can share one in-flight fixture request. LiteScholar partitions them by owner, project, library, source, version, request, credential generation, manual or automatic mode, rights, freshness and fixture state. Each consumer needs its own confirmation for a file. Waiting releases the coordinator. The follower checks its own deadline, permission, route, pool, byte allowance and the original ledger receipts before it sees any response. Each run records the attempt and references the receipt. Count distinct receipts to measure physical work across runs. A shared view cannot increase the available budget. Provider tests use a separate session-bound operation ID.

The [Crossref pool table](https://www.crossref.org/documentation/retrieve-metadata/rest-api/access-and-authentication/) distinguishes public queries, public lookups, polite access and Plus. This build starts at one simulated request per second. A public preference of three per second still yields one. A synthetic contact in this session plus a separately confirmed preference permits two per second in the polite test. The minimum interval there is 334 ms. All pools still share a single host slot and obey longer operator delays. The contact is confined to the outgoing simulator header. Plus is excluded.

[OpenAlex authentication](https://help.openalex.org/api/authentication/) distinguishes standard keys and a separate key issuance flow for assistants. [Prepaid usage](https://help.openalex.org/access/pricing/) can apply to a standard account. This build cannot verify an arbitrary key's eligibility, does not request or activate keys, and rejects real credentials. A reported balance cannot establish a free-only route. The zero-unit fixture probe tests local behavior and cannot authenticate an account. Recheck these distinctions before any future integration.

A new installation allows 48 metadata attempts and 12 MiB decoded per run. One installation day starts at UTC midnight and permits at most 144 attempts and 36 MiB. Tests and scheduled steps share a sublimit of 96 attempts and 24 MiB, preserving 48 and 12 MiB for manual work. At most two hosts are active, one request per host. Confirmed files have separate ceilings of two per day, one active, 25 MiB each. Retry, fallback and status probes consume capacity. Quota history survives changes to preferences. Provider-side remaining capacity across different installations is unknown.

| Run pool | Starts before other limits |
|---|---:|
| Works | 8 |
| DOI metadata and notices | 8 |
| Discussion search | 4 |
| Official context | 16 structurally, at most 12 in the first minute |
| Feed reads | 3 |
| Other metadata | 9 |

The last response needs five seconds. Starts at zero through 55 seconds give at most twelve official reads. Subtract one for a list or root. A five-second delay leaves ten story reads after a list. At the boundary, inspect the unvisited frontier. Resume only with a fresh confirmation and the remaining shared balance. A feed has a six-hour minimum interval. Local review stays available during a cooldown.

### Documentation check for the simulator

A focused comparison on 2026-12-14 UTC used public documentation only.
The operation register keeps its original review dates and expiry. These
notes explain the local settings. They grant no live permissions.

| Documentation and tier | Local interpretation |
|---|---|
| [OpenAlex paging](https://help.openalex.org/api/paging/) and [shared anonymous allowance](https://help.openalex.org/api/authentication/) | Use numbered pages for anonymous search. Do not follow a returned cursor or add a key to get more results. A zero-cost lookup may establish a smaller balance. The separate 500-unit ceiling cannot establish a positive balance. |
| [Crossref public and polite pools](https://www.crossref.org/documentation/retrieve-metadata/rest-api/access-and-authentication/) | Keep one host slot. Even a 334 ms preference must wait 1,000 ms after a one-per-second response or 500 ms after two per second. A zero count or concurrency pauses requests. An ambiguous rate on an otherwise successful response stops the route. The contact test is simulated. |
| [PMC conversion](https://pmc.ncbi.nlm.nih.gov/tools/id-converter-api/), [OAI](https://pmc.ncbi.nlm.nih.gov/tools/oai/) and [Cloud](https://pmc.ncbi.nlm.nih.gov/tools/pmcaws/) | Resolve one identifier, confirm the article license and version, then confirm one file. Recheck its bytes even under the same version prefix. Reject legacy objects. |
| [HN search](https://hn.algolia.com/api) and [v0](https://github.com/HackerNews/API) | Keep page and hit counts separate from story IDs and children. The official API states no numeric cap. The five-second cadence is local. The [five feed profiles](#check-a-feed-sample) are samples with six-hour spacing and no article retrieval. |
| [arXiv](https://info.arxiv.org/help/api/tou.html), [PubMed](https://www.ncbi.nlm.nih.gov/sites/books/NBK25497/) and [TR Dizin](https://development.trdizin.gov.tr/) | Use serial starts at least three, one and five seconds apart respectively. Check application registration, contact handling, shared IP and regional constraints before any connection. |
| [DataCite unidentified](https://support.datacite.org/docs/rate-limit), [Zenodo guest](https://developers.zenodo.org/) and [OpenAIRE anonymous](https://graph.openaire.eu/docs/apis/terms/) | Respect both guest and search limits. Local intervals are one, four and 120 seconds respectively. Credit OpenAIRE and the originating repository. Metadata cannot authorize a dataset download. |
| [GitHub REST](https://docs.github.com/en/rest/using-the-rest-api/rate-limits-for-the-rest-api), [Stack Exchange](https://api.stackexchange.com/docs/throttle) and [DOAJ OAI](https://doaj.org/docs/oai-pmh/) | Honor the remaining count, backoff and reset for each API. An unauthenticated DOAJ harvest can lag by 30 days. Do not infer a current negative result. |

Europe PMC, OpenML and Unpaywall need another check of current service
conditions and applicable reuse rights. For all other provisional entries
use the individual references in the register. Recheck account eligibility,
contact disclosure, billing exclusions, cache directives, attribution and
field-level retention before proposing live use. An unavailable reference
leaves the route off.

### Reading upstream limits

The [response policy](../internal/provider/quota.go) distinguishes reported
request counts from included monetary units. When both OpenAlex credit and
USD fields are present they must agree. Malformed or conflicting charges
stop the route. A reported positive prepaid balance cannot authorize a call.

[GitHub's reset field](https://docs.github.com/en/rest/using-the-rest-api/rate-limits-for-the-rest-api)
is a UTC epoch timestamp. The simulator applies a lower remaining count across
the whole host, including releases. [Stack Exchange backoff](https://api.stackexchange.com/docs/throttle)
and [quota fields](https://api.stackexchange.com/docs/wrapper) come from the
response body. The simulator extends a method wait to the host and retains
the smaller count for a conservative 24 hours from the observation when an
authoritative reset is unavailable. A later higher value does not replenish
the current window. A lease cannot straddle a known reset.

A throttle survives cancellation and restart. Honor the longest observed wait.
An absent or invalid retry hint adds a minute plus a small delay based on
the observation clock. A later authorized call can use one fresh attempt.
An unsuccessful recovery cannot immediately trigger more retries. Ordinary
metadata transport failures otherwise allow at most two retries with increasing
delays and fresh budget checks. Keys and file transfers never retry automatically.
Check the remaining estimate, reset time and recovery message in Settings.
No quota is shared between separate installations of this software.

To practice a restriction with the service stopped, use a new directory. This only previews an operator restriction. The `routes` object replaces the operator map on confirmation.

```sh
sample=$(mktemp -d)
bin/lite-scholar example --data "$sample" >/dev/null
printf '%s' '{"routes":{"mit":{"disabled":true},"crossref":{"spacing_ms":2000}}}' |
  bin/lite-scholar policy --data "$sample"
```

Review the entire current and proposed object. A deliberate change requires the identical input with `--confirm` and the displayed digest. Resetting UI preferences leaves the operator ceiling and past consumption intact. See [storage consent](storage.md) for separate cache and diagnostics ceilings. The default response path stores no cache.

## Temporary metadata

Select **Simulate discovery → Simulation options → Allow temporary reuse** for a single run. This opt-in applies to complete first-page anonymous OpenAlex and Crossref search or identifier fixtures. A new search may reuse permitted fields after checking the caller, rights partition, request, policy version, digest, clock, limits and expiry. The coverage line shows the disposition and age. Credentials, notices, files, cursor pages, partial results, schedules and other providers stay outside this path.

A manual refresh, recovery or outage exercise always needs a fresh check. A conditional request spends an attempt. Only a matching valid 304 can reuse a previous page. An unavailable source leaves a gap. Stored snapshots remain available under their own rights. Unsupported directives, missing freshness guarantees, no-store, private responses, ambiguous validators and unrecognized fields disallow reuse.

- The authored response allows one hour. Earlier applicable policy or response expiry wins. General ceilings are seven days for open metadata and one day for bibliographic facts locally, six hours for both on a small host. No hit or revalidation moves the original retention deadline.
- At capacity the least recently used page goes first. A zero cache allowance disables retention. Settings shows the oldest page age and accounted bytes by source. **Inspect temporary pages** previews an explicit discard. A changed page invalidates that confirmation.
- Signing out, expiration, source disablement, reset, withdrawal or process exit clears the affected in-memory data. Discard never erases the attempt ledger, receipts or saved evidence. The simulator uses a closed validator format and requires a positive max-age. No generic HTTP cache is available.

```sh
GOFLAGS=-tags=sqlite_fts5,sqlite_omit_load_extension go test -race -count=1 ./internal/provider ./internal/server -run 'Test.*Cache'
node scripts/browser.cjs --cache
```

## Add a source

1. For a feed, add a unique short ID, fixed HTTPS host and path, `feed` operation, allowed fields, date basis, rights class, fallback and review reference. Fill in the review notes. Leave live access off. Use a reserved example domain and an authored RSS or Atom body in a test. The [extension test](../internal/provider/contract_test.go) demonstrates an in-memory registration, a Turkish title, UTC conversion, rejected terms, a shared pool and a stop switch. W3C uses the same engine with a static profile.
2. For a new API, implement a closed mapping in [Translate](../internal/provider/registry.go), bounded response handling in [Parse](../internal/provider/parse.go), identity validation, disclosure, typed pagination, clock precision and explicit query losses. No dynamic code, raw transport, user-supplied destination or unreviewed expansion. Add an authored [fixture](../internal/provider/fixture.go). Bump the mapper, record applicable rights and confirm that a policy change invalidates old grants.
3. Use the [broker](../internal/provider/broker.go) for every attempt. Check caps, short reads, denied routes, schema change, too many results, incomplete pages, repeated cursors, cancellation, expiry, deletion and unavailable responses. Verify a valid empty page separately. A gap leaves the last successful checkpoint intact. Never synthesize a successful result to mask an outage.
4. Measure both languages with the [frozen tests](science.md#reproduce-a-ranking-regression). Report source-specific regressions, missed families, false merges, license impact and exact revision. Keep the reference labels unchanged. Stop on ambiguous provenance, newly payable access, missing rights, unbounded data, an unexpected host, credential disclosure or a mismatch between the preview and receipts.

```sh
export GOFLAGS=-tags=sqlite_fts5,sqlite_omit_load_extension
git rev-parse HEAD
GOPROXY=off go test -count=1 -timeout 10m ./internal/provider ./internal/policy ./internal/server
GOPROXY=off go test -race -count=1 -timeout 10m ./internal/provider -run 'Test(FeedExtension|PerOperationFailureAccounting|MismatchedResponseKeepsGap|OfflineContract|ChangedPolicyNeedsAnotherReview)$' -v
```

## Recover a failed operation

Open a manual simulated run and choose **Simulate discovery → Preview gap
recovery**. Keep the same source order, variants and page scope. Check the
count of retained pages and each first unread request. A consumed token in a
finished chain does not force the source to start again. A missing page
needs an unexpired continuation. When it expires, review the restart of
that particular interval. The earlier snapshot remains available for
comparison. A failed DOI status check on refresh stays in the recovery
request. Calendar occurrences use their separate checkpoint path.

A change between review and confirmation can invalidate the preview.
Retrieve current rights before trying again. A withdrawn edition blocks
continuation of the affected run. The [API regression](../internal/server/recovery_test.go)
uses a synthetic clock to check both refusals.

## Checking a continuation

The initial review can approve one or two pages. The adapter rejects a fifth
page independently. Every page
competes for time, attempts and bytes. Read its exact request, time, count,
warning, next token and expiry alongside the original observation. Never copy a
continuation URL into a new request. The local adapter constructs the next
request from the approved template and a validated index or opaque token.

To exercise the depth limit, open **Simulate discovery**, keep only Crossref,
and under **Simulation options** select **Try 201 Crossref deposits and a
four-page limit**. Leave the second-page choice off. Review and run the
simulation. The first 50 observations leave a coverage gap.

- Choose **Continue this window**. Inspect the exact next cursor or a restart
  from page one after expiry. Each confirmation allows one more page of the
  same translated query. Repeat through 100, 150 and 200 observations. The
  final record remains outside the four-page boundary. Reopening an
  incomplete window does not move its checkpoint.
- Choose **Include older records** to add the 2023 publication sample. It
  applies only to selected Crossref and OpenAlex searches. The extra record
  does not close the missing page in the original interval. The observation
  count can now equal 201 without covering all 201 original deposits.
- Use the snapshot picker to compare earlier counts. A retained page keeps
  its observation IDs and original check time. The attempt and byte counters
  refer to the new work. Each step shares current limits and the manual
  metadata deadline. An unresolved failure must be handled before widening.
  No file transfer, cache lookup or schedule runs as part of this action.

The [browser regression](../scripts/windows.cjs) checks five linked snapshots
and five debits. The [clock tests](../internal/provider/manual_test.go) also
exercise expired tokens, duplicate work, two languages, coalesced study
families, retained files, changed authority and an uncovered fifth page.

| Source | Check on the authored responses |
|---|---|
| [arXiv](https://info.arxiv.org/help/api/user-manual.html) and [PubMed](https://www.ncbi.nlm.nih.gov/sites/books/NBK25499/) | Compare OpenSearch count and offset, or ESearch count and returned offset. Keep a provider translation warning visible. |
| [DataCite](https://support.datacite.org/docs/pagination) and [Zenodo](https://developers.zenodo.org/) | Verify the count against rows and page. Reject a displaced page or inexact end. The guest Zenodo page has at most 25 entries. |
| [TR Dizin](https://development.trdizin.gov.tr/) | Use explicit `relevance-DESC` ordering, limit 50 and one-based page numbers. The authored envelope does not establish live field names or retention rights. |
| [Europe PMC](https://europepmc.org/RestfulWebService) and [DOAJ](https://doaj.org/docs/oai-pmh/) | Keep the Europe PMC source with its ID. Use a cursor or an [OAI resumption token](https://www.openarchives.org/OAI/openarchivesprotocol.html) only in the corresponding template. |
| [GitHub](https://docs.github.com/en/rest/search/search) and [Stack Exchange](https://api.stackexchange.com/docs/wrapper) | Require the completeness flag and count for GitHub searches. An issue must match the selected repository. Reject drafts and pull requests. Scope question IDs by site and respect `has_more`. |
| [OpenML](https://docs.openml.org/reference/datasets/) and [OpenAIRE Graph](https://graph.openaire.eu/docs/apis/graph-api-v4/research-products/) | Reconstruct offsets from the row limit. Graph v4 uses `page_size` in requests and `pageSize` in the response header. Keep numbered and cursor modes separate. A mismatched page or conflicting DOI is invalid. |

### Checking a preprint

In the offline simulator select arXiv, complete a search and save a refresh.
Compare the pinned v2 lookup with the v3 search result. The two records share
one work. A second language or a lookup does not add another study. Check
`published` for the first submission and `updated` for the revision.
A reported journal DOI stays a separate reference. The example opens a
reserved example link. The observation retains the original versioned
identifier and the path used to extract each field.

The [Atom API](https://info.arxiv.org/help/api/user-manual.html) accepts
fielded terms, quoted phrases, Boolean operators and a separate ID list.
The adapter groups terms before mapping title, abstract and author fields.
Keep free-form subject and body restrictions local. Compare the
[identifier formats](https://info.arxiv.org/help/arxiv_identifier.html)
on either side of the archive format changes. The synthetic recheck
overlaps the latest sample sorted by update time. It cannot prove coverage
of every update between two checks. A missing result count leaves a gap.

Use one connection with at least three seconds between legacy calls.
Independent installations would need coordination before live use.
[Metadata terms](https://info.arxiv.org/help/api/tou.html) and
[paper licenses](https://info.arxiv.org/help/license/index.html) are
separate. No paper link is followed or redistributed.

### Checking a biomedical citation

In **Simulate discovery**, clear the suggested sources, choose `pubmed` under
**Additional source fixtures** and enable both languages. Review four initial
operations. ESearch returns ordered identifiers and its translation. ESummary
can read citation fields only for the exact reviewed sequence. A missing,
partial or changed selection leaves a gap. Resume an interrupted summary
without repeating the successful selection. Inspect the original order,
then open **Why here?** to compare publication, electronic publication,
manuscript revision and index entry. The Turkish correction describes a
separate record. A retraction flag on an article also warns readers of its
previously saved edition. Omission on a later check cannot lift the warning.

[PubMed search fields](https://pubmed.ncbi.nlm.nih.gov/help/) distinguish
publication `[dp]`, entry `[edat]` and modification `[lr]`. A manuscript
revision date does not establish the last index modification. Check the
returned translation of each field, phrase and reviewed MeSH term. The
[utility interface](https://www.ncbi.nlm.nih.gov/sites/books/NBK25499/)
limits PubMed ESearch to the first 10,000 IDs. The local example uses up to
50 per page with the stricter installation and route caps. A larger count
stops search. [SplitPubMed](../internal/provider/pubmed.go) can propose two
disjoint inclusive intervals for a previously bounded clock. Each would
need a fresh review. A single overflowing day remains unresolved.

For a future live route, review [tool registration, contact, disclaimer,
rate and off-peak guidance](https://www.ncbi.nlm.nih.gov/sites/books/NBK25497/).
Account for all applications sharing the IP. The stated three requests per
second without a key and ten with one confer no local authority. The
simulator uses neither a key nor a real contact. Exclude abstracts, content
links and unreviewed fields. A PMCID carries no file rights. Bulk downloads
and redistribution require [separate review](https://www.nlm.nih.gov/databases/download/terms_and_conditions.html).
The [fixture cases](../internal/provider/pubmed_test.go) and
[mobile walkthrough](../scripts/biomed.cjs) use invented facts and identifiers.

### Separating a deposit from a publication

Select `europepmc` in the simulator. Run the publication search, then
preview the refresh. Its additional window checks first indexing. In
**Findings → Timeline**, select **indexed** to find the older article
added to the index on 2 December 2026. Select **publication** to see
2023. Select **changed** to check for an actual update. The newly indexed
article carries no update assertion.

The [service description](https://dev.europepmc.org/RestfulWebService)
distinguishes a short metadata result from detailed records. A publication
day can be derived from an incomplete date. The [field reference](https://europepmc.org/doc/EBI_Europe_PMC_Web_Service_Reference.pdf)
and [REST release notes](https://dev.europepmc.org/docs/Europe_PMC_RESTful_Release_Notes.pdf)
inform the fixture grammar. The two windows use `FIRST_PDATE` and
`FIRST_IDATE`. Preserve the full reported values for inspection. Keep
publication precision at a year in the local example. A citation count
of zero is distinct from a missing count. Citation count changes alone
do not create an edition. Inspect the preprint version separately.

Use the source code with the external identifier. Check PMID, PMCID,
DOI, edition and title before grouping. Follow only a cursor for the same
authorized search. Missing hit counts and mismatched dates leave gaps.
The [offline tests](../internal/provider/europepmc_test.go) retain no
abstracts or file links. [Copyright restrictions](https://dev.europepmc.org/Copyright)
apply to individual records. Current production protocol, quotas, access
terms and reuse remain unverified. Live access stays disabled.

### Checking a national journal record

Use `trdizin` alone in **Simulate discovery** and select both languages.
The example matches the same publication twice. Inspect **Original result
lists** for both observations. Each route contributes at most one vote per
family. Repeat discovery to recheck the known DOI. The retraction updates
the warning on the existing edition. The correction has its own publication
code and makes no assertion about the affected paper without a verified link.

The [integration guide](https://development.trdizin.gov.tr/) describes
publication searches, language and type facets, publication years and
a single-DOI query. Keep query and publication languages independent.
The adapter maps inclusive years, up to twelve per template, with 50
results per page. Repeated year parameters include both boundary years.
Check partial dates separately. Treat a mismatch in the DOI, year,
publication language or record type as a gap.

An IP outside Türkiye shares a 60-request minute. The domestic limit is
300. The local simulator uses one start per five seconds and applies
the installation budget. IP blocking and other services using the same
egress remain operator concerns. The available [terms page](https://trdizin.gov.tr/kullanim-sartlari.html)
establishes no permission to republish these records. Keep real access off.
The [authored response contract](../internal/provider/trdizin_test.go)
tests a small synthetic schema only. Approved link and observation time
are the proposed ceiling for a future route until retention is reviewed.

### Inspecting possible copies

Run `unpaywall` alone in **Simulate discovery**. Compare the provider's
preferred publisher copy with the accepted manuscript. One has a reported
PDF, the other only a landing page. Neither grants permission to fetch
text or reuse it. A missing license or an unknown license always needs
separate review. A bronze status alone cannot authorize reuse.

The [REST description](https://unpaywall.org/products/api) requests a
contact in the URL and gives a 100,000-call daily provider ceiling.
This installation has much smaller limits. It never inserts an email,
sends a live query or offers title search. [Location fields](https://unpaywall.org/data-format)
describe individual copies. Inspect the DOI-level update if supplied.
Do not use a deprecated location timestamp, a ranking preference or a
working link as an edition or license check. Review [integration terms](https://unpaywall.org/legal/terms-of-service)
and contact disclosure independently before changing this policy.

The [fixture reader](../internal/provider/unpaywall.go) inspects at most
64 current locations and ignores embargoed locations. A DOI mismatch,
untrusted PDF or landing address, inconsistent preferred location or
unsupported version leaves a gap. Links never reach the browser. The
one-time view uses only constrained labels, flags and an optional timestamp.
No copies, papers, grants or evidence votes are created. A fresh preview
and confirmation are needed for another review. A gap recovery keeps
a successful lookup's cost and status without redisplaying the facts.

### Following a dataset version

In **Simulate discovery** select only DataCite, Zenodo and Crossref. Leave
the extra variant off for this walkthrough. Run the simulation and repeat it
for a refresh. In **Data**, open *Noon sensor readings* version 3 and expand
**Version and related records**. Follow the earlier version. In *Shade canopy
measurements*, compare record 322 with parent 320, then inspect the paper
under **Supplements**. Navigation stays within this snapshot and requires a
matching identifier. A dataset DOI, its parent and the linked publication
have different roles. The two versions share a reviewed example grouping.
Neither the extra version nor the linked dataset adds a trial confirmation.

- [DataCite](https://support.datacite.org/docs/api) accepts a DOI lookup or
  a [fielded search](https://support.datacite.org/docs/queries). Require a
  Findable record. Inspect the 2024 publication year, the more precise
  reported month and the 2026 registration date under **Findings → Timeline**.
  A later update can bring back an older publication. Check resource type,
  creator order, [relationship direction](https://support.datacite.org/docs/connecting-to-works)
  and [metadata rights](https://support.datacite.org/docs/harvesting-datacite-doi-metadata).
  The local ceiling is four starts. Numbered pages of 50 stay below the
  10,000 offset limit. A separately tested cursor query extracts only the
  token after the origin, path and all other parameters match exactly.
- [Zenodo](https://developers.zenodo.org/) uses a numeric record lookup
  and [separate searches](https://help.zenodo.org/guides/search/) for recent
  publications and modified records. Request all versions and check the
  reported publication state, access and license. Reject drafts, closed or
  embargoed examples and conflicting identifiers. With both languages the
  first four requests exhaust this route. Use **Preview gap recovery** to
  check the remaining Turkish update window. Confirm the other four routes
  have no new attempts. Guest eligibility, the non-military use condition
  in the [terms](https://about.zenodo.org/terms/) and
  [metadata exclusions](https://about.zenodo.org/policies/) need review.

The [calendar test](../internal/provider/deposit_run_test.go) starts with
30 closed UTC days, then overlaps the last complete update boundary by two
days. A missed day or a cooldown keeps that boundary. Zenodo also checks
seven recent publication days. No timer runs. No files, file links or contact
information enter either fixture record. The recorded license cannot
authorize a transfer. The [browser check](../scripts/deposits.cjs) uses a
320 px viewport. The [study client](../scripts/study.py) also checks both
DataCite versions alongside a separately confirmed article PDF.

### Separating a dataset upload from publication

Try the OpenML fixture by itself. The [name and tag](https://docs.openml.org/reference/datasets/)
identify one demonstration dataset. A second language adds no request for
the same identifier. Check the active listing for version 2, then repeat
the search. Look for the deactivation notice for dataset 12 and version 3 at
ID 13. **Changes** requires distinct, explicit versions in one reviewed
source family. **Findings → Timeline → uploaded** shows the deposit days.
Missing publication dates stay unknown. A source timestamp without a zone
keeps its stated day and its original assertion.

The [request tests](../internal/provider/openml_test.go) cover a tag by itself,
an exact name, an optional version, an active status filter, an offset and
a single numeric ID. The [published schema](https://github.com/openml/OpenML/blob/develop/openapi/swagger.json)
lists these filters. An ID recheck requires public visibility. A private
record, mismatched selector or conflicting license rejects the result.
A deactivated record can only return from a direct check. Inspect the
reported source, creator, dataset version, tags, license and paper reference.
An absent field or incomplete response cannot establish a distribution right.
The [browser exercise](../scripts/datasets.cjs) treats links as inert text.
No data, models, files or runs are fetched. Public quota, maximum depth,
applicable [terms](https://www.openml.org/terms) and attribution still need
independent review before use.

### Following a public project

Select only **github** under **Additional source fixtures** in the discovery
simulator. Choose the operation in **Public project example**. The fixed
project `example/demo` and all returned values are synthetic. The URLs are
inert pointers. No token, installation grant or external account is needed.

| Operation | Fields to check | What can be missing |
|---|---|---|
| Repository topic | Public visibility, full name, owner, topic, SPDX label, archived status | Other projects, renamed projects and missing licenses |
| Selected issues | Public, scoped `is:issue` query, repository URL, issue number, state and creation and update times | Pull requests, issue text and unconfirmed results |
| Recent updates | `since`, ascending update time, inclusive closed days, local sensor-title filter, omitted count | Nonmatches, pull requests, late changes and pages beyond the local cap |
| Release list | Numeric ID, tag, declared target, publication date and prerelease flag | An absent row cannot establish withdrawal. No release assets or notes |
| Release and tag | Same repository, saved release, tag name, object type and reference SHA | An annotated tag can still have an unresolved commit |

For the last option, open **Public project record** on the news result.
The release target starts as a branch. After the host cooldown, review
**Preview gap recovery**. It should list only the tag read. A direct commit
identifies the tag target at observation time. A later move preserves the
prior target. The [recheck tests](../internal/provider/project_recheck_test.go)
advance a synthetic clock through a changed release, a moved tag and an
unchanged response. The [scope tests](../internal/provider/project_test.go)
reject mixed projects, drafts and unsafe query qualifiers.

The simulator requests [REST version 2026-03-10](https://docs.github.com/en/rest/about-the-rest-api/api-versions).
[Search](https://docs.github.com/en/rest/search/search) has separate anonymous
limits of 10 starts per minute and 1,000 results per search. The installation
spaces these requests by 12 seconds. Other [anonymous public reads](https://docs.github.com/en/rest/using-the-rest-api/rate-limits-for-the-rest-api)
share an IP limit of 60 per hour. The simulator uses 120 seconds between these
reads, 50 records per page and the same daily, host and response limits.
It surfaces incomplete searches, rate exhaustion and unavailable references.

[Issue updates](https://docs.github.com/en/rest/issues/issues) overlap the
last successful day by 48 hours on the optional, manually stepped calendar.
The release and tag pair is manual. The [release API](https://docs.github.com/en/rest/releases/releases)
reports publication independently of the commit. Only a matching
[tag reference](https://docs.github.com/en/rest/git/refs) can identify a
direct commit here. A single, previously complete release list can use a
[conditional GET](https://docs.github.com/en/rest/using-the-rest-api/best-practices-for-using-the-rest-api)
if its modification timestamp agrees with a saved validator. A 304 consumes
a local attempt. A mismatch, failed rights check or lost pointer leaves a
gap. No body cache is enabled for GitHub.

The example recognizes a single declared archive DOI as a lead. It grants
no equivalence between code and a publication. Links, license names and
public visibility confer no general permission to use repository content.
Review [the API terms](https://docs.github.com/en/site-policy/github-terms/github-terms-of-service#h-api-terms),
privacy, user eligibility, pointer retention and each license independently.
Live access, code search, GraphQL Discussions, cloning and all file reads
stay disabled.

### Inspecting a grouped research product

In **Simulate discovery**, select only **openaire**. Check the publication
years in the preview. Open **Outdoor shade measurements**, then **Graph
product and copies**. The graph groups a 2024 preprint and a 2026 journal
copy. The reported year stays 2024. The collection timestamp and the two
copy dates have separate fields. Use an independently permitted copy before
citing any text.

The [v4 selector](https://graph.openaire.eu/docs/apis/graph-api-v4/research-products/select/)
asks for titles, graph IDs, authors, product type, PIDs, language, dates,
origins and instances. Keep the returned [product](https://graph.openaire.eu/docs/data-model/entities/research-product/)
distinct from its individual copies. The parser accepts a small set of
[filters](https://graph.openaire.eu/docs/apis/graph-api-v4/research-products/filter-syntax/)
and rejects conflicting identifiers. It projects only bounded metadata
and inert HTTPS pointers. A reported location confers no rights. The
[service terms](https://graph.openaire.eu/docs/apis/terms/) specify CC BY
credit and up to 60 anonymous requests per hour. The installation simulation
uses a slower 120-second interval, no contact or registration and no network.

The [paging rules](https://graph.openaire.eu/docs/apis/graph-api-v4/research-products/sorting-and-paging/)
allow numbered results through 10,000 or a cursor starting with `*`.
The local checks follow at most four 50-result pages. The walkthrough
previews only the requested initial pages. A repeated or absent cursor
can indicate exhaustion only when counts agree. The calendar overlaps
the preceding two years and the current publication year. It can miss a
late item outside that range and cannot narrow publication to exact days.

Manual refresh checks the original DOI first. A second start cannot fit in
the discovery window. Inspect the gap, wait for the allowance shown in
Providers and resume the missing search. The [controlled replay](../internal/provider/openaire_test.go)
advances the clock, preserves the lookup and finds a Turkish deposit. Source
credit travels with the redacted export. Real eligibility, wire format,
per-item rights and service availability still need review.

### Checking a directory

The [DOAJ article feed](https://doaj.org/docs/oai-pmh/) is distinct from
the journal directory. LiteScholar simulates only the open article route.
The feed can trail current records by 30 days. The preview keeps title
matching local. Its initial request selects a Dublin Core catalogue window
of at most 31 inclusive dates. The publication date remains a separate
field. Do not count the update as a newly published article.

On continuation, send only the verb and the previously accepted token.
Use the earlier of its declared expiry and the local five-minute ceiling.
An expired token requires a newly authorized read of the date window.
The [OAI-PMH protocol](https://www.openarchives.org/OAI/openarchivesprotocol.html)
distinguishes an empty selection from an invalid continuation. Check the
[local cases](../internal/provider/doaj_test.go) for Dublin Core namespaces,
unambiguous directory identifiers, serial checksums, conflicting DOIs and
deleted headers. A catalogue deletion alone carries no retraction judgment.
More than 100 records in a response or an unrecognized key format leaves
a gap. Numeric service quotas and live operation remain unverified.

Run the [paging examples](../internal/provider/paging_test.go) with the other
[contract cases](../internal/provider/contract_test.go).

```sh
GOPROXY=off GOFLAGS=-tags=sqlite_fts5,sqlite_omit_load_extension go test -race -count=1 ./internal/provider -run 'Test(Atom|Preprint|PMID|Europe|National|Location|Deposit|Dataset|Project|GitHub|GraphProduct|Directory|SpecialistPaging|PagingConflicts|OfflineContract|PerOperationFailureAccounting|InterruptedSecondPage)'
```

These exercises check deterministic reconstruction and safe stopping. They
cannot establish upstream completeness, service availability or actual terms
for a particular user. A full response without a trustworthy terminal count
can leave a gap. Sampled coverage has no completeness guarantee.

## Stack Overflow discussion

Choose `stack` in **Additional source fixtures**. The examples use invented
facts. A selected answer is a community signal and carries no scientific
weight. Search covers one English-heavy site.

| Selection | Request | Interpretation |
|---|---|---|
| Recent activity | [Advanced search](https://api.stackexchange.com/docs/advanced-search) with `site=stackoverflow`, `q`, `tagged`, `sort=activity`, `min` and `max` | Activity can surface questions created before this window |
| Title and creation | `title`, one tag, `sort=creation`, `fromdate` and `todate` | Check the decoded title transiently. Keep creation and activity distinct |
| Answers to question 103 | [Answers on one question](https://api.stackexchange.com/docs/answers-on-questions) sorted by activity | Scope IDs by site. Require the exact parent. Manual preview only |

[Date bounds](https://api.stackexchange.com/docs/min-max) are inclusive UTC
seconds. [Page numbers](https://api.stackexchange.com/docs/paging) start at
one. Follow `has_more` with 50 items per page and a local cap of four pages,
within the [anonymous depth](https://api.stackexchange.com/docs) of 25.
A single host start fits per minute. A bilingual query or an unread page
therefore leaves a gap. The synthetic calendar revisits activity with a
two-day overlap. A creation checkpoint cannot advance activity coverage.

The planning ceiling of 300 requests per day comes from an
[anonymous example](https://stackapps.com/questions/2/api-hello-world-code/7169).
The shared installation limit is lower. Actual availability is unknown.
[Method backoff and IP quotas](https://api.stackexchange.com/docs/throttle)
also apply to the fixture. A lower remaining count binds all operations for
a conservative day without an explicit reset. A successful response with
an absent or inconsistent allowance stops the operation.

The reader credits the Stack Exchange Network and identifies the site,
question and answer. It saves no profile, post text, title slug, image or
vote. Fixture links point to an example domain. A reported license belongs
to an observation. Check [revision licensing](https://stackoverflow.com/help/licensing),
author credit, the original permalink and [API attribution](https://stackoverflow.com/legal/api-terms-of-use)
before any live display or reuse. Live eligibility remains open.

```sh
GOFLAGS='-tags=sqlite_fts5,sqlite_omit_load_extension' GOPROXY=off go test -count=1 -race -run '^Test(Stack.*|CalendarLanguage.*)$' ./internal/provider ./internal/library
node scripts/browser.cjs --community
```

## Check a feed sample

Run the discovery simulator with up to three feed profiles. The request
preview shows each fixed destination. In the reader, expand **Feed entry**.
Keep the item date, update, first local capture and current observation
separate. Only the authored records in this exercise have permission to
display synthetic headlines. The links identify a fictional example.

| Directory | Example to check | What stays uncertain |
|---|---|---|
| [NASA](https://www.nasa.gov/rss-feeds/) | A new release matches a category. A nonmatching entry establishes overlap. | News releases represent agency selection. Check [media terms](https://www.nasa.gov/nasa-brand-center/images-and-media/) separately |
| [MIT News](https://news.mit.edu/rss) | The institutional story mentions `10.0000/plot-a`. The paper keeps its own identity. | The relationship does not verify a scientific result |
| [TRT Haber](https://www.trthaber.com/sitene_ekle.html) | The Turkish headline retains its original `+0300` publication time. A later edit changes the update field. | Other languages and national news series are outside this feed |
| [TÜBİTAK](https://journals.tubitak.gov.tr/agriculture/announcements.html) | An English journal entry has item-level language despite the channel’s Turkish default. | One agriculture and forestry journal cannot represent a national index |
| [W3C](https://www.w3.org/news/) | The announcement date differs from the dated draft. Check a [reported stage](https://www.w3.org/policies/process/) against the actual document before relying on it. | No inference of adoption or effective status |

The parser accepts a bounded text subset of [RSS 2.0](https://www.rssboard.org/rss-specification)
and [Atom](https://www.rfc-editor.org/rfc/rfc4287). It never follows an
enclosure, alternate, related link or next page. Missing publication dates
stay unknown. Duplicate identifiers, conflicting fields, unsupported dates,
weak keys, withdrawal signals and unread continuations can prevent a clean
checkpoint. A missing entry by itself proves no withdrawal.

Allow one public feed read per selected URL per refresh, at least six hours
apart, with at most 100 entries and 1 MiB decoded. No credentials or query
are sent. The three-feed pool also counts failed attempts. Feed-scoped
key hashes include nonmatches so an empty local result does not create a
false rollover. A sample with no shared identity leaves a possible gap.
This method cannot resolve everything that happened between snapshots.

A [conditional request](https://www.rfc-editor.org/rfc/rfc9110) still costs
one start. The fixture can reconstruct a strong validator from the previous
body digest. Opaque tags stay hashed. A valid modification time can support
a date check. Compare the returned validators, current rights and the saved
sample before accepting a 304. A missing or mismatched sample leaves
coverage partial. This process never caches an article or raw feed for
later distribution.

```sh
GOFLAGS='-tags=sqlite_fts5,sqlite_omit_load_extension' GOPROXY=off go test -count=1 -race -run '^Test(Feed.*|NoRolloverAdvance)$' ./internal/provider ./internal/library
node scripts/browser.cjs --feeds
```

## Public forum example

The [Discourse feed reference](https://meta.discourse.org/t/finding-discourse-rss-feeds/264134)
describes several public RSS views. Sites can disable individual feeds.
The `discourse` profile stays unavailable until a named instance, its
public pages, attribution, identifier conventions and policies pass review.

To inspect the offline case, open **Simulate discovery**, select just
`discourse_demo` under **Additional source fixtures** and choose a feed.
The fictional `forum.example.org` instance has four paths, covering
latest topics, one category, one tag and the posts in topic 71. Each
preview shows one fixed URL. There is no site search, login, profile
route or redirect. The installation shares one start per six hours across
all four paths, with the usual one MiB and 100 entry limits. A missing
feed leaves a gap. Select project issues or releases separately if useful.

The example filters the fixed terms against titles and categories locally.
It saves a generated label and a public ID link. It discards names,
descriptions, the original slug and title. The first post has instance
ID 980 and position 1. A later sample adds post 997 at position 2 in
Turkish. Both refer to the same thread. Two addresses for one post or
two posts at the same position invalidate the sample. The activity time
on a topic can change without any change to its creation time. No linked
discussion grants quotation rights or adds independent study evidence.

```sh
GOFLAGS='-tags=sqlite_fts5,sqlite_omit_load_extension' GOPROXY=off go test -count=1 -race -run '^TestForum' ./internal/provider
```

## Institutional collection example

The [OAI-PMH 2.0 protocol](https://www.openarchives.org/OAI/openarchivesprotocol.html)
defines repository messages and date selection. It supplies no blanket
permission to harvest, reuse or download material. The `oai` profile stays
unavailable. A real operator needs the institution's base URL, collection,
format, rights, deletion rules, limits, granularity and independent review.

The `oai_demo` profile models one fictional Example Field Institute
collection. In **Simulate discovery**, select only this profile under
**Additional source fixtures**. Choose **Canopy observations**, then
**Follow a second page of results** under **Simulation options**. Review
three initial routes. No topic terms leave the local matcher.

1. `Identify` checks the name, endpoint, version, earliest date, daily
   precision and persistent deletion notices. `ListSets` must then confirm
   the exact `field:canopy` collection. A failed check prevents dependent
   reads. Both checks consume attempts.
2. Choose inclusive `ListRecords` dates or `GetRecord` for the example ID
   ending in 701. The approved sample accepts at most 50 records per page,
   one MiB per response and four starts at five-second intervals. A
   continuation sends only the verb and returned opaque token.
3. Inspect record 701 for an English title match and 702 for a Turkish
   subject match. The unmatched entry still counts toward coverage.
   The interface generates labels from public IDs. Names, titles, subjects,
   abstracts and arbitrary links stay out of the stored projection. A DOI
   reported by this repository needs separate verification.
4. Compare `2024-03`, an unspecified Dublin Core date, with the December
   2026 record datestamps. A refresh removes listing 702. This updates the
   catalog history only. No paper correction or retraction follows from it.
5. To see a gap, interrupt page two. Before expiry, retry just the remaining
   page after the displayed pause. After expiry, inspect the preview for
   a full restart of the date window. The two successful control checks
   stay in the same approved snapshot. The local token lifetime is at most
   five minutes. A changed count, repeated ID or missing page leaves a gap.
   A calendar step checks the previous two days again and stops at the last
   closed UTC day. No calendar runs in the background.

Use [the API](api.md#check-a-repository-collection) to inspect record
headers. All these retention rules apply to authored examples. For a
missing institution, select an approved OpenAIRE search or save a manual
reference separately.

```sh
GOFLAGS='-tags=sqlite_fts5,sqlite_omit_load_extension' GOPROXY=off go test -count=1 -race -run '^TestInstitute' ./internal/provider
```

## Check discussion identity and recovery

The [index and item parser](../internal/provider/hn.go) checks two independent
contracts. Algolia uses zero-based pages, separate story and comment tags,
optional story scope and UTC creation bounds. The [official
API](https://github.com/HackerNews/API) returns integer item pointers and
ranked children. Verify both directions before following an edge. A child's
immediate parent can differ from the root story. Search results alone cannot
authorize a claim about the wording of a post. The [retention
boundary](../internal/provider/hn_pointer.go) excludes bodies, snippets,
profiles and arbitrary titles. Only authored example labels, safe targets
and provenance for the synthetic pointers enter these snapshots.

Run these checks after the [source build](../README.md#build-from-source).

```sh
go test -tags=sqlite_fts5,sqlite_omit_load_extension ./internal/provider -run '^Test(HN|Thread)'
```

The wide example has a root and 40 replies. Twelve starts in a fresh minute
leave 29 pending. A confirmed continuation uses four starts. The remaining 25
appear as a gap. A third continuation is unavailable. On a recent sample the
list also consumes a start. Story 803 is deliberately absent from a comparable
index page. If the index is down, lag stays unknown. A saved pointer and its
age can accompany a failed official refresh. A deleted or absent item cannot
be restored from index text. The [browser exercise](../scripts/hn.cjs) checks
pointer separation, navigation and a fresh sample preview at 320 px. See
[the API example](api.md#inspect-a-hacker-news-story-and-its-replies).

## From a work to an edition

Choose **Simulate discovery** and keep only OpenAlex. Under **Academic
lookup** select the secondary DOI. Check the request preview before
running. In the result, expand **OpenAlex work and locations**. The
requested identifier matches a submitted copy at Orchard archive.
Field Notes lists a different DOI for the published article. Only the
archive copy reports `cc-by`. Neither flag grants file access. Cached
content flags, PDF addresses and an indexed abstract are discovery clues.
The demo keeps bibliographic facts and omits the abstract and paper.

Next choose Crossref alone with **Journal DOI**. Expand **Crossref deposit
and notices**. Compare the publication day, the registration timestamp and
the later print month. A cached lookup keeps the time of the last actual
check. A title match and an identifier lookup serve different purposes.
Only ranked search observations contribute rank votes.

With the same library, start a new question using **Crossref notice DOI**.
The publisher's correction points to the journal deposit. The correction
itself stays unchecked. A new library without that deposit shows a gap.
A successful check can attach a notice only to one accessible registry
record with the same source, native identifier and normalized DOI. Several
versions, unknown update types and conflicting dates require review. A
notice cannot alter another registry, uploaded PDF or an existing citation.
For a retracted work, a later explicit reinstatement needs a full date after
the adverse report. A negative result cannot reverse a retraction.

Check the [work fields](https://help.openalex.org/data/works/attributes/)
and [location fields](https://help.openalex.org/data/locations/) separately.
The [Crossref response format](https://github.com/CrossRef/rest-api-doc/blob/master/api_format.md)
distinguishes `updated-by` on the article from `update-to` on the notice.
Keep the [update source](https://www.crossref.org/documentation/retrieve-metadata/retraction-watch/)
and both identifiers. Treat a missing relation as limited coverage. The
examples, publishers and test identifiers here are fictional. No live
access, coverage or rights assessment follows from this exercise.

```sh
GOPROXY=off go test -tags=sqlite_fts5,sqlite_omit_load_extension -count=1 -run '^Test(Academic|Crossref|DOI|OpenWork|Deposit)' ./internal/provider ./internal/library
node scripts/browser.cjs --academic
```

## Check an archive copy

Start **Simulate discovery** in a fresh question. Select only Crossref
and choose **Journal DOI** in **Academic lookup**. Preview and run the
simulation. Under **Inspect a permitted copy**, choose **Preview PDF copy**.
Compare the title and author, check the warning and identify the version
before confirming. The reader opens a candidate on physical page 4,
printed page 3. Inspect the highlighted sentence, **Archive edition**
and **Source and quotation hashes**. **Inspect related record** returns
to the metadata. **Back to earlier snapshot** opens the original search.

For the text-only alternative, select just OpenAlex and the journal DOI,
then choose **Preview JATS copy**. Its record has a different title and a
matching author, work and DOI in the authored study. Confirm the
comparison explicitly. A similar title or a guessed identifier is
insufficient. Use **Preview JATS alternative** after a Cloud failure
to check the other source independently. Neither path imports an
earlier review or turns one trial into two.

| Check | Local evidence | When to stop |
|---|---|---|
| [ID Converter](https://pmc.ncbi.nlm.nih.gov/tools/id-converter-api/) | One fixed identifier, `versions=yes`, a separate check for current version and manuscript. Inspect the saved `pmc_check` | Ambiguous mappings, requested version mismatch, delayed release or missing permission. A real tool registration, approved contact and current limits require separate review |
| [OAI-PMH](https://pmc.ncbi.nlm.nih.gov/tools/oai/) | One simulated `GetRecord`, `metadataPrefix=pmc` and `pmc-open`. Match the header ID, datestamp, explicit versioned archive ID, DOI, PMID, authorship and license | Conflicting records or licenses, unsupported structures or unverified edition. The [publisher version](https://jats.nlm.nih.gov/archiving/tag-library/1.4/element/article-version.html) can be free text and cannot establish a PMCID |
| [Cloud](https://pmc.ncbi.nlm.nih.gov/tools/pmcaws/) | Check separate version metadata before the object. Match the allowed bucket, key, journal citation, publication and scan flags, license and [reported validator](https://pmc-oa-opendata.s3.amazonaws.com/README.txt) | A redirect, unknown version, conflicting field, unexpected digest or missing contained reader stops intake. An MD5 query value is never the trust anchor |

The deliberately narrow [article reader](../internal/provider/pmc_article.go)
preserves supported inline emphasis in document order and rejects structures
it cannot map. The example XML is 1,365 bytes with SHA-256
`a4cbe2c1da006099dfd10ef561f5b0e9c5176b0430759ad0a035dcc67556fa0d`.
The original 2,498-byte PDF has SHA-256
`c971e6740109ae7a88923d332c6b77d50d4d8904a243c3e0f9fdb5d3a6a6d5e3`.
The [file checks](../internal/provider/pmc_file_test.go) include same-length
substitutions. A caller cannot extend these authorizations to another
paper. Third-party manuscripts and identically named files have no
grant here. No live compatibility or permission is implied.

Run `scripts/cells.sh` after building the helper. For the keyboard path
run `node scripts/browser.cjs --pmc` and `node scripts/browser.cjs --pmc-fallback`
after installing the [browser checks](maintenance.md). [API examples](api.md#inspect-a-versioned-archive-copy)
include the exact routes for both formats.

## Record a manual announcement

Start the optional local module with
`bin/lite-scholar serve --announcements --data "$(mktemp -d)"`.
The default server, hosted mode and snapshot clients cannot add these
entries. Omitting the flag on restart closes intake. It preserves permitted
annotations already in the library.

Open **Import → Add an announcement**. The form accepts only a narrow
set of public post permalinks. These link patterns were checked on
2026-12-13 against the [NeurIPS conference listing](https://neurips.cc/)
and [Google Research Blog](https://research.google/blog/).

| Source key | Required prefix | Remaining path |
|---|---|---|
| `neurips` | `https://blog.neurips.cc/` | `YYYY/MM/DD/post-name/` |
| `research_blog` | `https://research.google/blog/` | `post-name/` |

Use lowercase ASCII words or numbers joined by hyphens, with at least
two parts. No user information, port, parameters, fragments or escaped
characters. A matching format cannot establish ownership, accessibility
or permission. Never put credentials or private identifiers in a link.
This profile grants no automated browsing, HTML extraction or feed access.

Try the [synthetic post](api.md#save-an-announcement) and give it your own
short label. Enter only authorized annotations. Leave unknown dates blank.
Check the three permission choices and review the preview. **Save local
link** indexes the local label. The browser displays the pointer as text.
No post content, abstract, attachment or media enters the library here.

Search for `winter workshop` and expand **Question, languages and screening
rules → Languages, dates and metadata filters**. Choose **Event or activity**,
set December 9–10, 2026 and exclude undated entries. The event spans both
days. Changing the clock to **Publication** excludes the November post
from this interval. Inspect **Findings → Timeline** to compare publication,
event and first-seen dates. The date in the URL never supplies an unknown
publication date.

An announced DOI is a separate lead. Check the proceedings or a permitted
paper and its edition before creating a `reports_on` relationship.
No citation, assignment to a study, external activity count or attention
trend follows from the link. A later manual annotation creates a distinct
edition when material fields differ. Check its contents independently.

In **Settings → Providers**, either profile has its own intake stop.
Operator restrictions and profile expiry also block new intake.
A permission expiry or withdrawal suppresses the affected saved entry.
Eligible private bundles retain the dates, policy digest, attribution
and reported DOI. Lab grants and redacted bundles exclude these private
annotations. See the [browser exercise](../scripts/announcements.cjs) and
[denied inputs](../internal/provider/announcement_test.go).
