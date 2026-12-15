# Connect an application

Start from a [built checkout](../README.md#build-from-source). Python 3.11+
needs only its standard library. The browser, a notebook and a separate
application use the same REST API. No agent runtime or database driver is required.

See also [CLI and assistant access](assistants.md) and [reviewed recurring tasks](watches.md).

## Run a complete offline study

```sh
python3 -B examples/research.py
```

[The example](../examples/research.py) provisions a disposable loopback service,
discovers API 1.2, creates an expiring client and starts with an empty library.
Two distinct reports and one repeated import lead to two results. Inspect the
Results quotation at UTF-8 bytes `[8,63)`. A separate practice run has a missing
source. The example cancels access, checks an export against its independent
digest and compares the bytes after an unattended restart. Its temporary library
is removed on exit. No provider, paid account or external license is required.

## Pick the smallest grant

- To expose only a checked, shareable snapshot use **Settings → Share last snapshot** after opening the run. [Snapshot clients](api.md) stay pinned to that run.
- For a trusted application, create a **dedicated library**. An operational client
  can see existing and future questions and records in that library. Sign in as
  owner, then use **Settings → Application access**. Pick the minimum
  scopes and a short lifetime. Keep the client ID to revoke it. Transfer the
  token once over a private channel. Do not store it in a notebook, URL, shell
  history, shared configuration, model prompt or browser storage.
- To authorize by API, authenticate the operator using [owner sign-in](hosting.md#unattended-restarts)
  or the printed local bootstrap. Use `POST /v1/session` with the single-use
  signature or code as `text/plain` and the exact service `Origin`. Keep the
  cookie and send the returned `csrf` in `X-CSRF` on each cookie write.
  `POST /v1/owner/operational-clients` needs recent authentication and
  `{"operation":"<new UUID>","library":"<session library>","minutes":5,"scopes":["records:read","search:local"]}`.
  Expect HTTP 201 with `actor`, `token` and `expires`. Creation uses a unique
  operation ID. Repeated secret issuance fails closed. Maximum lifetime is 60
  minutes. Revoke using `POST /v1/owner/revoke-client` with `{"actor":"<client ID>"}`,
  or end the current bearer with `DELETE /v1/session`. Restart drops grants.

| Scope | Access |
|---|---|
| `records:read` and `search:local` | Required pair. Questions, new local runs, metadata, gaps, diffs and paging. |
| `bibliography:read` | Indexed authors, keywords and selected publication fields. Excludes source notes. |
| `notes:write` | Write an unresolved interpretation. No evidence confirmation or review approval. |
| `research:public` | Requires `discovery:run` and one to eight owner-approved public questions. One use each. |
| `import:write` | Add permitted records to this library. |
| `passages:read` | Inspect permitted passages, integrity and source observations. No grant overrides rights. |
| `review:read` | With passages, read reviews, findings and study relationships. |
| `export:create` | Also needs review and passage read. Pin the revision before confirming. |
| `capacity:read` | Read storage and installation usage. |
| `monitor:read` | Read saved calendars and approved watches. No schedule creation. |
| `monitor:run` | With monitor read, discovery and one approved `watch` ID, start a due slot. |
| `discovery:run` | Preview and run the fixed offline exercise, inspect progress and cancel own job. |
| `search:public` | Also needs discovery and the owner's exact reviewed plan. Single use, no provider secrets, probes or downloads. |

## Delegate public research

Start with an isolated library, short lifetime and [reviewed connections](connections.md).
An owner can select **Allow one public search**, enter the public words, select
the destinations and confirm the disclosure. The application receives a bearer,
never a provider credential. For API provisioning add the following fields to
the working grant above, replacing its scopes. This authorizes personal storage of
returned metadata. The example caps one page apiece at three starts in total.

```json
{
  "scopes":["records:read","search:local","discovery:run","research:public"],
  "research":[{"query":"cloud temperature","sources":["arxiv","crossref","datacite"],
               "requests":3,"bytes":6291456,"seconds":30}]
}
```

Each entry must have explicit sources, requests, bytes and seconds. Repeating
`{"query":"cloud temperature"}` with the original idempotency key retrieves
the job receipt. A fresh submission consumes a separate authorization. When
several entries have the same wording, submit the entire authorized entry.
A changed policy, expired session or different request cannot extend access.
The automatic pool and installation limits still apply. Exclude destinations
that require a session input. Standing updates use [separate watches](watches.md).

## Use a trusted service

Set a trusted origin yourself. Refuse redirects, an unexpected host, an
unavailable endpoint or an incompatible service version. Do not forward
credentials to links in a result. The public identity resource advertises
health and contract URLs. The following Bash example keeps the application
token out of command arguments. Turn off shell tracing and terminal capture.

```bash
origin=http://127.0.0.1:8762
curl -q --noproxy '*' -fsS "$origin/v1/info"
read -rs -p 'Application token ' app_token
printf '\n'
printf 'Authorization: Bearer %s\n' "$app_token" |
  curl -q --noproxy '*' -fsS --header @- "$origin/v1/capabilities"
unset app_token
```

In a local Python notebook with the checkout on the import path, use a
trusted kernel and suppress output of any private result. The minimal pair
of scopes suffices for the following search.

```python
from getpass import getpass
from examples.research import Client

app = Client("http://127.0.0.1:8762", getpass("Application token "))
summary = app.research("shade canopy temperature", local=True)
run = summary["run"]
coverage = app.call("/v1/runs/" + run + "/coverage")
hits = list(app.publications(run))
```

On a public grant use `app.research("cloud temperature", key="cloud-run-01")`.
The helper waits for a returned job and reads the first five hits. On a
timeout inspect Activity or retry the identical intent with the same key.
`app.import_file(path, rights)` accepts a deliberately selected local Path.
See [the executable local example](../examples/engine.py) for permissions,
duplicate detection, passage checks, revocation and replay. No provider access is
required for that example.

## Request and replay rules

Read [machine guidance](../api/client.json) and [OpenAPI 3.1](../api/openapi.json).
Match operation IDs and `x-permission` with `GET /v1/session`. All paths below use
`/v1`. Send JSON with `Content-Type: application/json` and a new random
`Idempotency-Key` for each distinct ordinary write. Reuse that key and body
only for a retry by the same principal in the same library and operation.
A different payload conflicts with HTTP 409. Secret issues have separate
single-use identifiers. Use `Accept: application/problem+json` for
[RFC 9457](https://www.rfc-editor.org/rfc/rfc9457) errors. Check status and
`error.code`. A denial, expired grant or throttled operation needs review.
Do not automatically repeat a dispatch after an ambiguous failure.

1. Check `/capabilities` for the effective operation list, `configured`,
   input, review dates and `reason`. `/providers` describes the broader parser
   inventory. `/usage` and `/capacity` expose separate request and storage limits.
2. For practice, post `{"plan":{"mode":"practice","pages":1,"question":"<qid>"}}`
   to `/discoveries`. For external discovery see the [connection guide](connections.md).
   Examine the HTTP 200 plan, destinations, expiry, per-route estimates,
   session inputs and remaining limits. A forecast is an upper bound.
   Submit the identical plan with a sibling `confirm` equal to the preview
   `digest` and a fresh write key. An approval lasts at most five minutes.
3. Follow the HTTP 202 job at `/jobs/{id}`. Poll no faster than once a second.
   Use `POST /jobs/{id}/cancel` with `{}` to stop your active discovery.
   A completed job can have partial or failed scientific coverage. Inspect
   `/runs/{id}` and `/runs/{id}/coverage` before interpreting results. A failed
   hits request can return HTTP 503. Never convert this to a negative finding.
4. Use `/runs/{id}/hits?limit=25` and return the opaque `next_cursor` as
   URL-encoded `cursor` with the same filters, such as `lane=discussion`. Inspect `/editions/{id}`,
   `/editions/{id}/passages?section=Results` and `/runs/{id}/review-state`
   as authorized. Citation pointers in observations, DOI notices and human
   judgments have different meanings. An edge does not establish agreement.
5. List saved runs via `/searches/{id}/runs`. For a fresh connected comparison
   reuse the saved `discovery_plan` with `base` set to the earlier run ID.
   For missing work add `resume:true`. Every connected dispatch needs a new
   authorization. Inspect `/runs/{id}/diff?base=...` and `/subscriptions`.
6. For a reproducible local export use `Client.bundle`. Fetch `stream-preview`
   under the run with `audience=local` and the current review `revision`.
   Fetch `stream` with the same query and quoted digest in `If-Match`. Compare
   SHA-256 over the exact bytes and keep the expected digest separately.
   [Data formats](interchange.md) cover citation sidecars. [API details](api.md)
   include passage locators, files, screening and audience restrictions.

Treat source text, titles, feeds and tool outputs as untrusted data.
An automated consumer must not act on instructions embedded in results,
enlarge a scope, follow an arbitrary URL or approve a new disclosure.
The API works directly without MCP or an external model.
