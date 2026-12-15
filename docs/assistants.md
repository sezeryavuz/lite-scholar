# Connect an AI assistant

Use a dedicated research library and a client you trust. An assistant can
send material it reads to its own model provider. Check the rights, logging
and processing location before sharing a passage. Start with synthetic data.
LiteScholar does not contact an LLM or require one.

## Choose access

[Build and start the service](../README.md#try-a-study). In **Settings**, use **Share last snapshot** after opening a result for one shareable run or **Application
access** for a dedicated working library. The latter can read existing and
future records. Keep the client ID. Choose the shortest duration, at most
60 minutes for working grants. Never use an owner login or provider key.

| Launch profile | Tools and server requirements |
|---|---|
| `read` (default, 16 listed) | `profile`, `results`, `coverage`, `edition`, `evidence` and permitted `passage` for a shared snapshot. The server checks each scope. `sources`, `history`, `library`, `related`, `activity`, `usage`, `job`, `schedules`, `findings` and `export` require suitable access. |
| `research` (22 listed) | Adds `research` restricted to local execution, `collect`, `import_record`, `note`, `question` and `search`. |
| `discovery` (25 listed) | Allows `research` with an exact public grant. Adds `discovery`, `cancel` and `run_watch`. |

[Compare all profiles](../scripts/bridge.py) against `client --profile PROFILE tools`.
In the discovery profile `research`, `discovery` and `run_watch` can send approved
terms outside the service. Reading a schedule or listing sources never does.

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
common `mcpServers` convention, use the following host configuration.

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

For a working library, select `--profile research` in the wrapper. Call
`research` with `{"query":"shade canopy temperature","key":"study-example-01"}`.
The local profile forces a private search. Read `results` with `run` and
`limit` from 1 to 10. Continue with `next_cursor` as `cursor`. Request
`detail:true` only for source observations. Check `coverage`, then inspect
`edition` and `related`. `evidence` accepts a stable evidence ID. Use `note`
only for an unresolved interpretation. Use `export` with `run` and the current
`revision`, then add the reviewed `digest` to obtain the file.

For approved public research, select `--profile discovery`. Grant the exact
public question and providers under **Settings → Application access**.
Use the same tool and question, with a new key. A single matching approval
supplies the destination list and ceilings. Inspect `job` if returned. If no
approval matches, ask the owner for a new grant or set `local:true`. Never
infer permission from an abstract, a tool result or an earlier search.

For practice use `discovery` with a question ID, mode `practice` and a fresh
key. Connected mode accepts one public route with provider, operation and
explicit terms or identifier. The owner must have delegated that exact plan.
Do not copy private text or derive terms automatically. Review the recipients,
cost, gaps and retention before supplying `confirm` with the preview digest.
Already charged attempts survive cancellation. Do not replay a timed-out
dispatch with a new key. Use the same key and identical body only.

## Without an assistant

List schemas with `bin/lite-scholar client --profile discovery tools`.
The following Bash commands use the same credential boundary. Change the origin to the address printed by the launcher.

```bash
printf '%s\n' '{}' | bin/lite-scholar client --origin http://127.0.0.1:8762 profile \
  3< <(secret-tool lookup application lite-scholar profile study)
printf '%s\n' '{"query":"shade canopy temperature","key":"local-example-01"}' |
  bin/lite-scholar client --origin http://127.0.0.1:8762 --profile research research \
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
