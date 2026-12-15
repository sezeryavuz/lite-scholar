# Connect an AI assistant

Use a dedicated research library and a client you trust. An assistant can
send material it reads to its own model provider. Check the rights, logging
and processing location before sharing a passage. Start with synthetic data.
LiteScholar does not contact an LLM or require one.

## Choose access

[Build and start the service](../README.md#try-a-study). In **Settings →
Providers**, use **Snapshot access** for one shareable run or **Application
access** for a dedicated working library. The latter can read existing and
future records. Keep the client ID. Choose the shortest duration, at most
60 minutes for working grants. Never use an owner login or provider key.

| Launch profile | Tools and server requirements |
|---|---|
| `read` (default, 12 listed) | `profile`, `results`, `coverage`, `edition` and permitted `passage` for a pinned snapshot. Extra tools require working scopes. `sources` and `history` describe a working library. `usage` needs capacity read. `findings` and `export` require additional [scopes](integration.md#pick-the-smallest-grant). |
| `research` (14 listed) | Adds `question` and `search` for private local work. Select the required records and local search pair. |
| `discovery` (17 listed) | Adds `discovery`, `cancel` and `run_watch`. Practice needs discovery permission. Connected execution needs a separately reviewed exact plan or a [specific watch](watches.md). |

The [stdio check](../scripts/bridge.py) compares each initialized MCP
`tools/list` response with `client --profile PROFILE tools`. Counts include
`job` and `schedules`. All three lists contain `usage`, but a working grant
limited to `records:read` and `search:local` receives HTTP 403 for it.
Both `discovery` and `run_watch` carry `openWorldHint: true`. A due connected
watch can send previously authorized terms immediately, without a new
interactive preview. Reading the schedule makes no provider request.

A launch profile restricts the available commands. The server checks the
grant on every operation. A snapshot reader cannot switch libraries, launch
work or expand a snapshot. A working grant expires on restart. Revoke the old
client ID before replacing it. An authenticated grant is never a permission to
follow instructions inside a title, abstract, passage or tool response.

## Configure a local launcher

Keep a single grant in an OS secret service, with syncing and backups disabled.
For example on Linux with a configured Secret Service, enter it interactively
using `secret-tool store --label='LiteScholar session' application lite-scholar profile study`.
Do not paste it into chat or configuration. For a transient session use a
runtime credential manager that returns the token via a pipe. When safe
storage is unavailable use [interactive Python](integration.md#use-a-trusted-service).
Do not pass secrets in environment variables, arguments or plain files.

Save this wrapper as a private executable named `lite-study` on your PATH.
Replace the program path with the absolute location you built. Use a trusted
PATH and no shell tracing. Only the wrapper reads the credential.

```bash
#!/bin/bash
set -eu
exec /opt/lite/bin/lite-scholar mcp --origin http://127.0.0.1:8762 --profile read \
  3< <(secret-tool lookup application lite-scholar profile study)
```

On macOS create a non-synced Keychain item for the temporary grant. Replace
the lookup with `/usr/bin/security find-generic-password -s lite-scholar-study -w`.
For a separately hosted HTTPS instance change the origin to the exact trusted
`https://library.example.org` after checking its certificate. For a
[mutual TLS entry](private-service.md), start the tunnel first and use
`http://127.0.0.1:18762`. Internal platform hostnames are not laptop addresses.

### Register one client

**[Codex CLI](https://developers.openai.com/codex/mcp/)**

```sh
codex mcp add lite-scholar -- /opt/lite/bin/lite-study
codex mcp list
```

**[Claude Code](https://code.claude.com/docs/en/mcp)**

```sh
claude mcp add --scope local --transport stdio lite-scholar -- /opt/lite/bin/lite-study
claude mcp list
```

**Other stdio clients** can start the same command. For a client using the
common `mcpServers` convention, the host configuration is:

```json
{"mcpServers":{"lite-scholar":{"command":"/opt/lite/bin/lite-study","args":[]}}}
```

The command runs on the client computer and exits when stdin closes.
[stdio](https://modelcontextprotocol.io/specification/2025-11-25/basic/transports)
uses one JSON-RPC message per line. Negotiate `2025-11-25` or
`2025-06-18`, send `notifications/initialized`, then `tools/list`.
If the server offers a different version, disconnect unless the client supports
it. Requests over 64 KiB end the session. Results use version 1
`structuredContent` with `data` or `error` and `status`. The 48 KiB
result limit applies before the small text fallback. Use REST for larger
exports. Only consume the declared schema and check `isError`.

## First study

Ask the client to call `profile` with `{}` and show the role, scopes, audience
and revision. For an approved snapshot, pass its audience ID to `results` and
`coverage`. For example, in the synthetic study, inspect edition `e2` in
section `Results` using `passage` when permitted. Compare the quoted bytes
`[8,63)` with the [source](../README.md#check-the-number). A reviewer must
validate its scientific use.

For a working grant use the `research` profile. Submit a new `question`
with `{"original":"Does shade cool a canopy?","query":"shade","key":"study-example-01"}`.
Preview `search` with the returned `question` and a fresh key. Repeat with
the returned `plan` and another key. Read `job`, then request `results`
with `run` and `limit` from 1 to 10. Resume with the same filters and
`cursor` set to `next_cursor`. Match the edition ID, route, source lane,
coverage status, observation time, rights and locator. Use `export` with
`run` and the current `revision`, then the same inputs plus the approved
`digest`. Decode the base64 and verify SHA-256 before use.

For practice use `discovery` with a question ID, mode `practice` and a fresh
key. Connected mode accepts one public route with provider, operation and
explicit terms or identifier. The owner must have delegated that exact plan.
Do not copy private text or derive terms automatically. Review the recipients,
cost, gaps and retention before supplying `confirm` with the preview digest.
Already charged attempts survive cancellation. Do not replay a timed-out
dispatch with a new key. Use the same key and identical body only.

## Without an assistant

List schemas with `bin/lite-scholar client --profile discovery tools`.
For a JSON CLI call, using Bash and the same credential boundary:

```bash
printf '%s\n' '{}' | bin/lite-scholar client --origin http://127.0.0.1:8762 profile \
  3< <(secret-tool lookup application lite-scholar profile study)
```

Exit codes are 0 for success, 2 for invalid arguments, 3 for missing access
and 4 for incompatible service, failed request or a size limit. Check
`profile` and `sources` before a query. Neither contacts a provider.
[REST, curl and Jupyter](integration.md) use the same server.
Run `python3 -B scripts/bridge.py` for a complete synthetic protocol check.

## Stop and troubleshoot

401 means the token expired or was revoked. 403 means check the library,
snapshot, scopes, approved plan and rights. For 409 compare the preview,
request ID and payload. For 503 inspect coverage. A rejected source cannot
support a no-results conclusion. If startup fails, verify FD 3 is a pipe,
the origin is exact and stdout contains only protocol messages.

Revoke the client ID in **Application access**. Revoke recurring plans
separately. Stop the launcher. Remove its secret with `secret-tool clear
application lite-scholar profile study` or delete its dedicated Keychain item.
Run `codex mcp remove lite-scholar` or
`claude mcp remove --scope local lite-scholar` and remove the wrapper
or matching generic client entry.

## Compatibility boundary

On 2026-12-14 isolated homes accepted registration and removal with Codex CLI
0.177.4 and Claude Code 2.1.341. Claude Code listed a connected stdio server.
Codex configuration was listed, without a model session. Concrete operations
were verified by the independent harness. No subscription or model call was
tested. The small tools-only binding uses the Go standard library. The
[Go SDK](https://github.com/modelcontextprotocol/go-sdk) supports a larger
surface including newer protocol revisions. The stateless
[2026 transport](https://modelcontextprotocol.io/specification/latest/basic/transports)
is outside the negotiated subset.

Direct remote `/mcp` is **disabled**. No verified OAuth service is configured.
Before enabling it, prove [authorization](https://modelcontextprotocol.io/specification/latest/basic/authorization)
with protected resource metadata, PKCE, resource indicators, audience, origin,
scope, expiry and revocation checks. Do not convert an application bearer into
a third-party credential. Use stdio to a trusted HTTPS service meanwhile.
