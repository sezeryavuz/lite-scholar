# A private metadata service

This optional Linux profile is for operators who need a remote library without
a public HTTP site. The [full workstation](../README.md#try-a-study) retains
PDF and optional OCR. The reduced service accepts UTF-8 and CSL-JSON,
local search, text and record reading, evidence, screening, practice and export. It has no PDF helper,
provider connections, scheduled workers or remote MCP. An OS filter disables
new outbound connections and execution of helpers.

## Build from a verified revision

Check the exact commit and its required jobs first. Use a clean native or
cross-build host and verify [Zig 0.17.1](https://ziglang.org/download/index.json)
against the vendor checksum. This optional build links musl statically and
includes the applicable notices. Install Go 1.27.5. Keep the build output
outside the checkout. The destination must be new.

```sh
go mod download && go mod verify
python3 -B scripts/private_image.py "$OUT" --zig "$ZIG"
docker build --platform linux/amd64 -t lite-scholar-private:reviewed "$OUT"
docker image inspect lite-scholar-private:reviewed --format '{{.Id}}'
```

Review `inventory.json`, native inputs, license notices, the printed revision
and executable SHA-256. Independently retain the hashes and image identity.
The context includes only a static executable, notices, inventory and a
scratch Dockerfile. There are no registry pushes, build credentials or
automatic deployment steps. Use a previous verified image and its matching
backup for recovery. A cross-build is not a signed release.

## Configure once

1. Provision one dedicated private volume at `/data`. Check at least 3 GiB
   usable. Keep 512 MiB free, separate backup space and a 1 GiB library
   quota. Enforce a cgroup v2 memory limit between 128 MiB and 1 GiB.
   Start with 256 MiB and one replica. Keep egress and upgrades controlled.
2. Generate **two distinct** Ed25519 pairs with `lite-scholar owner-new`.
   Pipe each seed directly into a separate protected credential manager
   entry on the operator's workstation. It prints the public key on stderr.
   Never put either seed on the host. The entry key authenticates the
   tunnel and the owner key signs individual login challenges.
3. Set the non-secret runtime values below using the hosting platform.
   Do not use a repository integration, PR environment, public HTTP domain
   or automatic image update. For a manual upload, use the reviewed context
   as the complete build root. Require a new review for each upgrade.

| Name | Meaning |
|---|---|
| `LITE_REVISION` | Exact 40-character approved Git revision |
| `LITE_BINARY_SHA256` | Reviewed executable digest from the independent inventory |
| `LITE_VOLUME_ID` | Unique public mount marker, 16–96 letters, digits, underscores or hyphens |
| `LITE_OWNER_PUBLIC` | Owner signing public key only |
| `LITE_CLIENT_PUBLIC` | Separate tunnel public key only |
| `PORT` | Internal readiness port above 1023, distinct from 9876 |
| `LITE_INIT_UNTIL` | First start only. UTC RFC 3339 deadline within the next hour. Remove after setup. |
| `LITE_COPY` | Optional unique short alphanumeric name for a stopped-writer copy on next startup |

The initializer checks its executable digest, memory ceiling, real mount,
marker and emptiness. A root bootstrap can adjust the brand-new mount's
owner. It drops groups, GID and UID and re-executes before initialization.
The service runs as 10001:10001 with no new privileges and a seccomp filter.
The private study directory is `/data/study`. A missing ledger, replaced
mount, mismatched identity or invalid database stops operation. A failed
initialization requires inspection. Never remove a marker to force a retry.

## Connect and verify

Set the platform's internal HTTP readiness probe to `/readyz` on `PORT`.
Only the separate TCP port 9876 accepts a client, requiring TLS 1.3 and the
pinned client key before HTTP. A [TCP proxy](https://docs.railway.com/networking/tcp-proxy)
may be internet routable. It exposes the mutual TLS handshake. Keep the
readiness port private. Do not configure public HTTP ingress. A platform's
[private DNS](https://docs.railway.com/networking/private-networking)
does not route a laptop to the service.

Check the active deployment against the reviewed inventory. From
authenticated service logs obtain the current **public** certificate from
the `Public tunnel certificate` line. It changes at every restart. Do not
trust a certificate obtained from the network peer. On a trusted single-user
workstation, with `read_entry_seed` standing for a local credential manager
that writes only to the private pipe, run:

```sh
read_entry_seed | bin/lite-scholar tunnel --address "$TCP_ENTRY" --trust "$PUBLIC_CERT"
```

The launcher binds `http://127.0.0.1:18762`. Keep this terminal open.
Check `/readyz`, `/v1/info` and `metadata_only`. Use the separate signing
key with [owner-code](hosting.md#unattended-restarts) for this exact
loopback origin and the fresh challenge. Never expose the local port to
a LAN. Complete a synthetic import, search, permission denial, export and
revocation before using permitted data. Use the same local address for
[stdio clients](assistants.md) and Python. Stop the tunnel with Ctrl-C.
Rotating the entry key requires replacing the configured public key and
restarting. Old application grants expire on restart.

## Move a reviewed citation

There is no automatic sync. Use separate sessions and confirm the library
identity on both sides. A DOI, public landing page or local export gives no
permission to host the item. A provider record marked personal-only stays
on its workstation. Before real use, document permitted fields, attribution,
retention period, hosting and deletion obligations. Keep a separately
encrypted backup on independent media and verify a restore first.

1. On the workstation run a local search. Review each edition, its status
   and rights. Keep the [verified local export](integration.md) private.
   In its `payloads`, match `run.hits`, `provenance[edition]` and the
   selected `csl-json` row. A citation ID can differ from an edition ID.
   Never send the whole bundle to another library.
2. Choose the exact records and permitted fields. Review even nested author
   and date values. For an allowed citation, save a UTF-8 CSL-JSON array
   containing just those fields. Keep the original source ID, edition,
   retrieval time, license, notice history and export digest separately.
   Record the destination library, file digest and new rights decision.
   Confirm this selection before writing anything.
3. Use the private tunnel and sign in separately. Import **CSL-JSON**
   or post multipart `metadata` (`format: "csl"` and explicit `rights`)
   and `file` to `/v1/imports`. A hosted import must have hosting permission.
   Use short-lived grants and revoke both after comparing a new local
   search, edition and export against the selected fields.

The [disposable transfer test](../scripts/private_smoke.py) uses a synthetic
bilingual citation. The DOI, title, author, journal, language, March 2024
date precision, native citation ID and version v2 survive. The destination
creates its own CSL edition, retrieval time, reviewer and permissions.
Redistribution is disabled there. Its status is unchecked. No provider
receipt, source rank, watch, note, abstract, original strategy, evidence
or verification decision is transferred. Preserve an explicit mapping
between edition IDs if needed. A repeated identical import by the same
client resolves to the same destination edition. A changed confirmation
or missing host permission fails. To repeat with a locally built Linux
image, use `python3 -B scripts/private_smoke.py --image IMAGE --binary PATH`
with the full client built in `bin` and a matching Linux service binary.
This uses a temporary Docker mount and a new local workstation only.

## Recovery and shutdown

Set `LITE_COPY` once for a planned replacement of an existing healthy
installation. A new copy at `/data/copy-NAME` is made before the listener
starts, under the writer lock with the ledger closed. Compare the inventory
digest in authenticated logs and on separate media. Remove the copy setting.
This same-disk staging area is not disaster recovery. Download the copy
privately to independent media and rehearse [restore](migrations.md) in a
new directory. Keep the reconciliation hold and revocation history. Protect
the marker separately. Monitor disk headroom, review retained copies and
never delete research automatically. Test shutdown by stopping ingress and
then the single replica. Preserve the volume. A rollback must pair verified
software with a matching separately restored study and reconcile later
revocations and usage before resuming. No public registry or background
process is needed.
