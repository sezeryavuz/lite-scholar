# Provider compatibility and configuration

**Reviewed 2026-12-14 UTC.** The 43 rows below identify public documentation
and decisions for this build. The review window ends at 2027-03-13 UTC.
Check earlier if terms or schemas change. A documentation check is not a
live acceptance result. See the limited [observations](#one-request-samples) below. No whole profile is certified.
A [manual isolation failure](acceptance.md#verification-by-revision) exposed
a Crossref response validation gap. Keep the route off pending review.
Where an individual deposit cannot be read, a connected search can keep
other validated records at their original positions and report a partial
page. Invalid envelopes, inconsistent totals and lookup failures remain
errors. The synthetic check cannot explain the earlier response.

## One-request samples

2026-12-14 UTC, macOS arm64. The controlled build corresponds to
`5f0c60f` before a clarification of one conflict message. The earlier
incident remains unexplained. Before this pass, the OS denied non-loopback
connections in the [offline suite](../scripts/provider_offline.sh). The
connected fixture constructs an in-memory transport without a dialer or a
build overlay. Standard CI never runs a live check.

| One anonymous metadata request each | HTTP | Bytes charged | Result |
|---|---|---:|---|
| Crossref title search | 200 | 224468 | Rejected. A consistency check failed. The specific field is unknown. |
| OpenAlex DOI resolution | 200 | 32038 | Schema or rights validation failed. No accepted record. |
| DataCite DOI resolution | 200 | 6753 | Passed for one dataset. Canonical DOI, attribution and receipt checked. |
| arXiv version resolution | No response | 1048576 | Transport failure. Full byte reservation retained. |
| HN Algolia story search | 200 | 25972 | 25 validated discussion pointers. Partial page coverage of an approximate 1642 matches. |

Serial attempts, no credentials, files, extra pages, automatic retries or
redirects. An exclusive pre-dispatch marker per source prevented repetition
across restarts. Five attempts and 1,337,807 charged bytes survived restart.
Offline checks matched source, rank, identifier, edition, observation time,
digest, request receipt and coverage. The 26 distinct editions produced
identical respective exports across two offline openings. Language was
unspecified for all 26. The dataset is not independent evidence for its
citations, and community pointers are not publications. This sample gives
no bilingual precision or recall estimate. No raw response or third-party
record is distributed. All other operations in the [matrix](#source-matrix)
are unverified live. Hold failed routes for a new compatibility review.
A profile-level `live_verified` flag remains false even for sampled operations.

## Choose a mode

The default is local-only. **Search sources → Preview offline exercise**
uses two fictional results and a simulated gap, with zero destinations.
**Simulate discovery** has the larger set of fixed scenarios. Both use
the real installation allowance. Practice and connected runs have separate
mode values and cannot resume each other.

For an independently authorized installation, the following startup allows
one anonymous profile. Opening the application or its settings makes no
provider request. Restart without `--connect` to remove all network authority.

```sh
bin/lite-scholar serve --data "$(mktemp -d)" --connect crossref
```

Use a comma-separated list of exact IDs to admit more sources. Unknown,
held and expired names fail at startup. Inspect `GET /v1/capabilities` at
runtime. Only `configured` operations can proceed to preview. Check
`inputs_until`, current source preferences and remaining installation
allowance too. `GET /v1/providers` and `lite-scholar profiles` describe
the larger **offline** parser inventory, including its original review
conditions, estimates and fallback suggestions. A suggested fallback
requires its own authorization. Nothing silently changes provider.

1. Save a question with **Search locally**, even in an empty library.
   In **Search sources**, enter only the public terms or identifier. Nothing
   is copied automatically from the private question. A nonempty route
   list replaces the form. Represent bilingual variants as separate
   English and Turkish routes with reviewed public terms.
2. Review exact destinations, permitted retention, credentials by name,
   spacing and limits. A test uses one external request and stores no
   results. It consumes both test and installation allowances. Test the
   locator separately from a file. A graph test can check the count.
3. Either confirm as owner or delegate this exact credential-free metadata
   search **once**. Inspect every source and gap on the resulting snapshot.
   Recheck permission before refresh. File requests cannot be delegated.
   A missing archive, changed hash, unconfirmed edge, capped page or paused
   source leaves an explicit gap.

## Configuration and limits

- **Settings → Providers** allows lower installation ceilings and per-source
  pauses and spacing. Operator limits, provider rules, the installed
  profile and remaining capacity still bind every dispatch. No purchase,
  paid overflow or automatic credential fallback is supported.
- **Connections and inputs** accepts only the contact or token specified
  below, in a logged-in owner session. Save a replacement to rotate, or remove
  the input to disconnect. Operations use `POST /v1/owner/connection-input`
  with a new `operation` UUID, `provider` and either `value` or `remove:true`.
  A change cancels affected work and invalidates the preview. Provider inputs
  expire after 15 minutes or sign-out and are never returned. Remove a local
  token and revoke it with its issuer if exposed. A provider can retain sent
  requests. A public registration address is visible to the named provider.
- Keep provider secrets in a separate user-controlled credential manager.
  Supply a value only for a reviewed session. Never use the owner signing key,
  application bearer or other service's token. Persistent secrets are never stored in the library. See the [optional runtime input](#protected-runtime-input).
  The self-hosted operator controls process memory, TLS termination and
  logging. Use trusted infrastructure and disable request recording.
- New installations allow 48 metadata starts and 12 MiB decoded per run,
  144 and 36 MiB per UTC day. Automatic work and tests share 96 and 24 MiB
  within that total. Two confirmed files per day, 25 MiB each. At most two
  active hosts and one outstanding request per host. Use up to 12 explicit
  routes and one to four new pages each per confirmation. A saved page
  boundary can be continued under a fresh approval within the cursor
  lifetime, up to four pages in total or a smaller source cap.
  Metadata is limited to 1 MiB wire and decoded per response, tests to
  64 KiB. A 60 s discovery window reserves the final response interval.
  Actual starts and remaining allowance are recalculated on dispatch.
- The [ledger and response rules](sources.md#reading-upstream-limits)
  handle provider backoff and stricter live headers. No speculative retries.
  For eligible anonymous OpenAlex and Crossref first pages only, reuse
  requires admissible metadata and a strong validator. Respect stricter
  cache directives. The small profile caps temporary metadata at 16 MiB
  and six hours. Personal saved records have a separate rights check.
  Feeds are single-page, at most 100 entries, at least six hours apart.
- Read [the register](../internal/provider/profiles.tsv) for hosts, paths,
  clocks, field lists, fallback and original review conditions. **Anonymous**,
  **Contact** and **Optional token** identify 21 implemented connections,
  45 operations. **Fixture** exercises only local parsing. **Local** and
  **Manual** need owner-supplied data. **Hold** and **Retired** have no
  dispatch. Links identify the review sources or the unresolved source to
  revisit. Numbers labeled local are product limits. Individual accounts
  and other users on the same IP may reduce usable capacity.

## Protected runtime input

Session entry, replacement and removal remain the default. On Linux an
operator with a protected [systemd credential service](https://systemd.io/CREDENTIALS/)
can opt into `serve --system-credentials`. Use a dedicated non-root unit and
`LoadCredentialEncrypted=` with an encrypted credential named
`LIBRARY_ID.opencitations`, substituting the exact library ID and approved
provider. Create it through a private pipe into
[systemd-creds](https://www.freedesktop.org/software/systemd/man/latest/systemd-creds.html)
using authenticated TPM-backed encryption. Keep encrypted source and
keys outside the volume and backups. Verify with `systemd-creds list`
that the credential is secure. Keep unverified installations session-only.

Only a service-owned mode 0400 single file on the dedicated read-only
ramfs mount with noexec, nosuid and nodev is accepted. No secret is taken
from an environment variable. The owner must deliberately choose **Load
protected input** or send `load:true` instead of a value. This creates a
15-minute session, never a recurring grant. Replace the protected source
under the same name, restart the unit and load again to rotate. To delete,
remove the session, withdraw the encrypted source and unit mapping, restart,
and revoke at the issuer. Neither the browser nor an application client can
delete the operator's external credential. Synthetic checks cover the mount
policy and session. A real TPM deployment needs separate verification.

## Source matrix

| Profile and primary reference | Operation and retention class | Access | Qualification |
|---|---|---|---|
| [openalex](https://help.openalex.org/api/authentication/) | search resolve locate incoming outgoing related · open | Anonymous | One free identifier lookup first. Search costs 10 units and incoming edges 1. Public network shares $0.10/day. Local ceiling 500 units/day. Numbered pages and one-second spacing. |
| [openalex_key](https://help.openalex.org/access/pricing/) | search resolve · blocked | Hold | Account key, included amount and prepaid overflow need an independent spending boundary. |
| [openalex_content](https://help.openalex.org/access/fulltext/) | file · blocked | Hold | Separate content costs and per-copy rights. No hosted model downloads. |
| [crossref](https://www.crossref.org/documentation/retrieve-metadata/rest-api/access-and-authentication/) | search resolve notices · facts | Anonymous | Public pool, 1 query/s and 5 lookups/s upstream. Serial 1/s here. Cursor search and single DOI checks. Keep factual citation fields only. |
| [crossref_polite](https://www.crossref.org/documentation/retrieve-metadata/rest-api/access-and-authentication/) | search resolve notices · facts | Contact | Polite pool up to 3 queries/s, 10 lookups/s. Serial here. Use an approved public address in the Agent header. Same rights as public. |
| [pmc_id](https://pmc.ncbi.nlm.nih.gov/tools/id-converter-api/) | resolve · facts | Contact | One identifier and versions per request. Public registered contact is visible in the upstream query string. Local 5 s. |
| [pmc](https://pmc.ncbi.nlm.nih.gov/tools/oai/) | jats · facts | Anonymous | OAI GetRecord, 3/s serial upstream, 5 s here. Recheck version, identifiers, CC0 and SHA-256 of complete JATS response. A changing envelope fails closed. |
| [pmc_cloud](https://pmc.ncbi.nlm.nih.gov/tools/pmcaws/) | locate pdf · facts | Anonymous | Versioned JSON locator first, then a single eligible PDF with object validator and independent SHA-256. Local 5 s. Current CC0 only. |
| [pmc_legacy](https://pmc.ncbi.nlm.nih.gov/tools/cloud/) | file · blocked | Retired | Removed legacy datasets. Never fall back to an obsolete transfer method. |
| [publisher](https://www.crossref.org/documentation/retrieve-metadata/text-and-data-mining/) | locate · link | Hold | Review individual host, access terms and copy rights. Import a permitted file manually. |
| [hn_search](https://hn.algolia.com/api) | search newest · link | Anonymous | Separate stories and comments, relevance or newest. 25 per page, two pages per route. 1/s locally. Historic coverage, shape and shared quota unverified. |
| [hn_official](https://github.com/HackerNews/API) | item recent · link | Anonymous | Firebase v0 pointers only. No stated rate. 5 s here, depth 4. Recent stories are a bounded local filter with no historical comment coverage. |
| [nasa](https://www.nasa.gov/rss-feeds/) | feed · link | Anonymous | Official releases feed, link and time. Preserve institutional attribution. |
| [mit](https://news.mit.edu/rss) | feed · link | Anonymous | Research selection, link and time. Institutional news can describe an already counted paper. |
| [trt](https://www.trthaber.com/sitene_ekle.html) | feed · link | Anonymous | Turkish science and technology news links. Keep publication language and outlet. |
| [arxiv](https://info.arxiv.org/help/api/tou.html) | search resolve · open | Anonymous | Serial Atom, at least 3 s, bounded start offsets. Resolve a specific version. Cite arXiv and the author. No PDF redistribution. |
| [pubmed](https://www.ncbi.nlm.nih.gov/home/about/policies/) | search resolve · facts | Contact | ESearch then ESummary by selected PMIDs, HTTPS form POST with registered tool and contact. 3/s unauthenticated per IP, 1/s here. No abstracts or bulk access. |
| [trdizin](https://development.trdizin.gov.tr/) | search resolve · link | Anonymous | National publication search and resolution, 5 s here. Public links only. Metadata reuse needs further review. |
| [tubitak](https://journals.tubitak.gov.tr/agriculture/announcements.html) | feed · link | Fixture | Journal-specific feed permission and exact selection remain open. |
| [w3c](https://www.w3.org/news/) | feed · link | Anonymous | Dated news links only. Check a referenced specification’s status independently. |
| [datacite](https://support.datacite.org/docs/rate-limit) | search resolve · open | Anonymous | Unidentified IP 500/5 min. 1/s here. Bounded pages for DOI metadata. A dataset license is separate. |
| [zenodo](https://developers.zenodo.org/) | search resolve · open | Fixture | Guest search and record access, use restrictions and effective account tier still need reconciliation. No files. |
| [europepmc](https://europepmc.org/RestfulWebService) | search · facts | Fixture | REST search parser available. Could not verify a service-specific current allowance and applicable reuse terms. General EMBL-EBI terms alone are insufficient. |
| [unpaywall](https://unpaywall.org/legal/terms-of-service) | locate · transient | Fixture | OA locator requires a public email in the URL. Disclosure, retention and current allowance unresolved. |
| [opencitations](https://api.opencitations.net/index/v2) | incoming outgoing · open | Optional token | Anonymous or bare access token in Authorization. 180/min/IP upstream. Count first, up to 50 DOI edges, no inferred citation intent. |
| [notice_csv](https://www.crossref.org/documentation/retrieve-metadata/retraction-watch/) | notices · facts | Local | Import a dated, digest-verified notice list with permission. Verify each notice against the original source. |
| [github](https://docs.github.com/en/rest/search/search) | repositories issues since releases tag · link | Anonymous | Public projects only. 10 searches/min and 60 REST requests/hour upstream. Local 12 s search, 120 s updates. Pages and since window. Exclude pull requests, code and assets. |
| [github_code](https://docs.github.com/en/rest/search/search) | code · blocked | Hold | Requires reviewed repository selection, code rights and separate authentication. |
| [github_discussions](https://docs.github.com/en/graphql/overview/rate-limits-and-query-limits-for-the-graphql-api) | discussions · blocked | Hold | Needs a public-read grant, GraphQL budget and per-field review. |
| [stack](https://api.stackexchange.com/docs/throttle) | search title answers · link | Anonymous | Public post links only. 60 s between requests. Respect backoff, quota and has_more. Keep site attribution. No text reuse without revision-specific license. |
| [discourse_demo](https://meta.discourse.org/t/finding-discourse-rss-feeds/264134) | feed · link | Fixture | Fictional instance used to test RSS selection and cadence. |
| [discourse](https://meta.discourse.org/t/finding-discourse-rss-feeds/264134) | feed · link | Hold | Needs a named public forum, feed permission and attribution review. |
| [openml](https://www.openml.org/terms) | search resolve · facts | Fixture | Current account limits, attribution and dataset licensing unresolved. No files or runs. |
| [doaj](https://doaj.org/docs/oai-pmh/) | pages · open | Anonymous | Article OAI datestamp windows and opaque tokens, 5 s here. Public feed may lag up to 30 days. Credit DOAJ. |
| [openaire](https://graph.openaire.eu/docs/apis/terms/) | search resolve · open | Anonymous | Graph v4, anonymous up to 60/hour, local 120 s. Preserve CC BY source credit. Bounded pages, separate copy rights. |
| [oai_demo](https://www.openarchives.org/OAI/openarchivesprotocol.html) | identify sets pages resolve · link | Fixture | Fictional repository and set. Exercise granularity and token expiry. |
| [oai](https://www.openarchives.org/OAI/openarchivesprotocol.html) | pages resolve · link | Hold | Require institutional permission and named set, policy, license, datestamp and deletion semantics. |
| [ntrs](https://ntrs.nasa.gov/api/openapi/) | search · blocked | Hold | Check approved parameters, distribution class and capacity for each proposed operation. |
| [neurips](https://blog.neurips.cc/) | link · link | Manual | Only a permitted announcement link, capture time and owner notes. No crawl. |
| [research_blog](https://research.google/blog/) | link · link | Manual | Save a reviewed public permalink and personal notes only. Feed and redistribution terms unverified. |
| [gdelt](https://blog.gdeltproject.org/gdelt-doc-2-0-api-debuts/) | search · blocked | Hold | Response contract, news rights, latency and service constraints unresolved. |
| [semantic_scholar](https://api.semanticscholar.org/license/) | search · blocked | Hold | API license, capacity, sharing and cost approval needed. |
| [core](https://core.ac.uk/services/api) | search · blocked | Hold | No verified current free access or retention permission for this use. |

**Retention.** Link means a pointer, time, language and minimal identifying
context. Facts means selected bibliographic metadata. Open indicates the
reviewed metadata class only. Connected results are restricted to personal
library use, with source attribution. No blanket quoting, team sharing,
public redistribution, index of comments or automatic right to reuse a
linked file. A source appearing in several lanes does not establish several
independent studies. See [source review](sources.md) for the operation-level
parser limits and attribution procedure.

Additional primary references include [OpenAlex prices](https://help.openalex.org/access/pricing/),
[NCBI registration](https://www.ncbi.nlm.nih.gov/sites/books/NBK25497/),
[arXiv request syntax](https://info.arxiv.org/help/api/user-manual.html),
[OpenCitations tokens](https://opencitations.net/accesstoken),
[GitHub REST limits](https://docs.github.com/en/rest/using-the-rest-api/rate-limits-for-the-rest-api),
[Zenodo conditions](https://about.zenodo.org/terms/) and
[EMBL-EBI terms](https://www.ebi.ac.uk/about/terms-of-use/).

## Route examples

Use only separately approved public values. Each row below is one route
object in `plan.routes`. Never supply a URL, key, page number or cursor.
The server builds fixed templates, validates continuations and refuses
redirects. See [API workflow](integration.md#request-and-replay-rules).

```json
[
  {"provider":"crossref","operation":"search","terms":"shade canopy temperature","language":"en"},
  {"provider":"crossref","operation":"search","terms":"gölge sıcaklık","language":"tr"},
  {"provider":"hn_search","operation":"newest","tag":"story","terms":"canopy temperature"},
  {"provider":"nasa","operation":"feed"}
]
```

Use `id` for a public DOI, PMID or other identifier. For OpenAlex search
include a preceding `resolve` for a public work ID or DOI in the same plan.
A missing included balance blocks metered work. For HN use `item` and a
numeric ID, or `recent` without an ID and a positive `context_items` on the
plan. The limit counts items **after** the root or list. Up to 12 starts
fit the first minute including that root or list. A confirmed continuation
may reach 16 total for a thread or 13 for a recent sample. For PMC first
resolve an identifier, inspect the locator and rights, then use a separate
single-copy plan with a versioned PMCID, `pages:1` and a trusted
`file_sha256`. A PDF also requires the contained helper. A JATS request
needs both `pmc` and `pmc_cloud` enabled.

## One optional live acceptance check

Do this only after the operator verifies current public access, budget,
retention and approval for this query. This procedure is excluded from CI.

1. Use the fresh loopback service above. Save a question. Preview exactly
   Crossref `search` with `tag` set to `topic`, terms `exoplanet atmospheres`,
   one page and no language field, other route, file, contact or context.
   Copy the displayed question ID. Check the public terms, journal article
   filter, ten-row cap, selected fields, host and IP disclosure.
2. Choose **Delegate this search once**, no optional scopes, five minutes.
   Record the client ID and transfer the one-time application token privately.
3. Invoke [the constrained example](../examples/public_check.py) from a
   private terminal. Substitute the full question ID. Confirm only the
   reviewed one-page request. The program checks its fixed parameters,
   refuses redirects and does not print the request URL.

```sh
python3 -B examples/public_check.py --allow-one-crossref-page --question QUESTION_ID
```

4. Record commit, date, provider, status, actual attempts, bytes, coverage
   and any gap. Check a DOI against the displayed metadata and inspect its
   attribution. One successful page establishes only that route on that date.
   A page cap is incomplete coverage. Stop on any unexpected charge, field,
   throttle or rights issue. Do not retry automatically. Revoke the client,
   close the service and reconcile usage. Preserve counters across restarts.
