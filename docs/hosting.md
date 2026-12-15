# Operating a single private instance

For a personal installation follow the [loopback quickstart](../README.md#start-your-own-library).
The launcher runs in the foreground on a free port with an independent data
directory. For a supervised server use the authenticated entry point below.
Keep the original installation stopped and its backup intact when switching
a restored copy. An upgrade does not enable any source. Rebuild the PDF
helper with the application for embedded metadata. No new database,
container service, browser runtime or permanent worker is required.

**Scope** — This guide covers the full image. A separate [private metadata profile](private-service.md) supports a smaller service with no reader or outbound dialer. No running service, deployment integration,
automatic preview or public endpoint is required. The standard quickstart
uses loopback. A network deployment needs separate decisions about privacy,
operations, cost, build trust, authentication and rights.

## Rehearse on an isolated workstation

Use a native Linux amd64 machine with Go 1.27.5, a C compiler, Python 3,
Docker with BuildKit and cgroup v2. The build fetches verified dependencies.
Application exercises run without a route to the internet.

```sh
go mod download
go mod verify
scripts/container.sh
```

The [root Dockerfile](../Dockerfile) uses the [context allowlist](../.dockerignore).
The smoke test runs the exact image as UID and GID 10001 with a read-only
root, dropped capabilities, no new privileges and temporary application
storage. The only writable application mount is `/data`. The test driver
and its generated PDF are read-only mounts outside the image. An ordinary
rehearsal and a heavy one start from separate, empty synthetic volumes. See
[measurements](measurements.md#isolated-linux-container) for the local
substitute and what each counter means. No runtime compiler or OCR module
is installed. Do not mount a container socket, repository or real library.

The [post-shutdown exercise](../scripts/closed.go) verifies a generated
replica on the same temporary volume. It checks both snapshot digests,
the restored research and allowance state, grant expiry and denial during
reconciliation. Use the [recorded workload and sampling method](measurements.md#recovery-with-a-charged-ledger)
to interpret the output. Keep protected backups on separate media in any
real operational review.

## Gate a future rollout

1. **Establish authority.** Obtain the security, rights, cost and operations
   reviews for this environment. A researcher may have permission to read a
   PDF locally without permission to upload it. Start with synthetic material
   only. A separate review is required before accepting real records.
2. **Freeze the input.** Require an independently verified protected release,
   commit, inventory, SBOM, signatures and provenance. Inspect the actual
   `required` check and every mandatory job for that commit on GitHub.
   Verify the immutable source, build instructions and image digest before
   and after any rollout. If a platform rebuild differs, resolve the
   discrepancy before it can serve traffic. See [automation](maintenance.md).
3. **Leave triggers off.** A future connection may use only this repository
   and an approved frozen release branch. Keep PR environments and
   [GitHub autodeploys](https://docs.railway.com/deployments/github-autodeploys)
   disabled. Verify the trigger branch and its commit before a manual action.
   Use a reviewed image by digest when available. Railway discovers a
   [root Dockerfile](https://docs.railway.com/builds/dockerfiles). Its
   optional Wait for CI considers workflow conclusions, can accept skipped
   or neutral runs and can ignore a cancellation if another workflow
   succeeded. Check the exact mandatory outcomes independently.
4. **Check isolation.** Use one coordinator, a private authenticated TLS
   gateway, no public service port, a fixed external HTTPS origin and a
   default-deny egress boundary. Preserve the configured Host and Origin.
   Reject spoofed forwarding headers. Disable request and response body
   capture, query logging, caching, telemetry and crash dumps at the gateway.
   Prove the host can enforce non-root operation, the memory ceiling, a
   read-only root, the helper sandbox and a runtime-only bootstrap. Otherwise
   hold deployment. For a separately reviewed metadata-only build, remove
   the reader and disallow document uploads. Do not weaken containment.
5. **Account for disk.** Provide at least 3 GiB *usable after overhead*
   before initialization. Use a volume dedicated to this installation at
   `/data` with a private root, mode 0700, writable by UID 10001. Verify the
   non-secret mount marker `.volume-id` against an independently recorded
   value. Exclude all credentials. [Volumes](https://docs.railway.com/volumes)
   appear at runtime and may be root-owned. A separately reviewed ownership
   initializer must exit or drop privileges before the service runs. Reject
   a setup that requires a privileged application. Test locking, atomic
   rename and durability locally on the actual filesystem before admitting
   data. No shared network SQLite store.
6. **Plan interruption.** A [volume-backed service](https://docs.railway.com/volumes/reference)
   has one volume and no replicas. Expect an outage during replacement even
   with readiness checks. Do not rely on shrinking a volume. Budget for
   filesystem metadata, journals, scratch, migration and recovery separately.
   Keep a previous binary and matching backup elsewhere.

## Private Docker service

Build from a clean reviewed checkout on native Linux amd64. The default
image command starts local mode. Override it for a gateway-backed service.
Use a dedicated existing Docker volume named by `VOLUME`, a private Docker
network named by `GATEWAY_NETWORK` shared only with the trusted gateway,
the expected `VOLUME_ID` and the public `OWNER_KEY` from the
[provisioning procedure](#unattended-restarts). Replace the example
`ORIGIN` with the exact HTTPS origin. Leave provider connections off.
Provision the volume root and marker as described above before starting.
Do not expose the backend with a host port mapping.

```bash
set -eu
: "${VOLUME:?}" "${VOLUME_ID:?}" "${GATEWAY_NETWORK:?}" "${OWNER_KEY:?}"
ORIGIN=https://library.example.org
docker volume inspect "$VOLUME" >/dev/null
docker network inspect "$GATEWAY_NETWORK" >/dev/null
docker build --build-arg SOURCE_DATE_EPOCH=0 -t lite-scholar:reviewed .
image=$(docker image inspect --format '{{.Id}}' lite-scholar:reviewed)
runtime=(--read-only --cap-drop=ALL --security-opt=no-new-privileges
         --memory=1g --memory-swap=1g --cpus=4 -e PORT=8762
         --mount "type=volume,src=$VOLUME,dst=/data,volume-nocopy")
site=(--hosted --data /data --volume-id "$VOLUME_ID" --origin "$ORIGIN")
# Only on first use of an explicitly empty, prepared volume
docker run --rm --network none "${runtime[@]}" "$image" check "${site[@]}" --init-hosted
# Use only the following service command for later replacements
docker run --name lite-scholar --restart unless-stopped --detach \
  --network "$GATEWAY_NETWORK" "${runtime[@]}" "$image" serve "${site[@]}" --owner-key "$OWNER_KEY"
```

Forward requests privately to `lite-scholar:8762`. Keep the original Host.
Check readiness and sign in before admitting work. Stop with
`docker stop --time 30 lite-scholar`. Verify quiescence before a backup or
replacement. Retain the volume, recorded marker, prior image and independently
protected backup. To rotate owner access, verify a new key pair on the
workstation and replace the stopped service with the new public key.
The server never needs a copy of the seed. The application checks its
mount each time. An absent, unexpected or uninitialized volume prevents
startup. See [recovery](#backup-recovery-and-shutdown).

### Railway start configuration

Use the same executable and arguments from the unattended example below,
a single replica, one runtime volume at `/data`, the platform-injected
`PORT` and `/readyz`. Set a complete explicit start command including
the executable. Supply literal deployment-specific public values using
the operator's configuration mechanism. No shell interpolation is required.
The owner public key and mount ID are configuration integrity inputs.
Neither replaces private ingress. Prepare and verify the volume in a
separately approved runtime step before regular startup. Confirm support
for the same memory, storage, filesystem, network and helper isolation.
If any check fails, keep the service offline. The generic Docker lifecycle
can be rehearsed locally without a hosting account.

## Start and verify

Mount identity and origin are deployment-specific public configuration.
The examples below use a reserved domain.

### Unattended restarts

Use a dedicated Ed25519 owner key on a trusted workstation. The server
receives only the public verification key. One installation gets its own
pair. An operator who controls the executable or the public key can still
take over the service. Treat changes to the startup command as privileged.

For example, with a configured local password manager supporting the
`pass` CLI, provision a **new unused entry** once on the workstation.
The command on the left writes the private seed only to a pipe and prints
the public key separately. Keep the encrypted credential and its recovery
copy off the server. Never use this key as a provider or client credential.

```sh
bin/lite-scholar owner-new | pass insert --multiline litescholar/owner
```

On a fresh, verified mount run `check --hosted --init-hosted` once with
the same data, volume and origin flags as below. Check the exit status.
Then use the following permanent start command. Substitute the public
key, actual HTTPS origin and recorded marker. Set PORT at runtime.

```sh
/opt/lite/lite-scholar serve --hosted --data /data \
  --origin https://library.example.org --volume-id fixture-volume-1 \
  --owner-key PUBLIC_VERIFICATION_KEY
```

No terminal is required. Open the private site and check the exact origin
against your own configuration. On the trusted workstation, sign the fresh
challenge shown by the login form. Never sign an unsolicited challenge.

```sh
pass show litescholar/owner | bin/lite-scholar owner-code \
  --origin https://library.example.org --challenge CHALLENGE_FROM_LOGIN
```

Paste only the resulting signature into the one-time code field. It is
valid for at most five minutes and one successful sign-in. Signing in
again replaces the previous owner session. A restart discards the
challenge, sessions and provider bindings. To rotate or recover a lost
key, stop the instance, provision a new entry, replace the public key,
restart and verify access. Never send the private seed to the service.
Without the public key flag the original bootstrap remains available.

### Pipe bootstrap

The example below uses a reserved domain. An approved runtime supervisor
must supply the one-time owner code **on standard input** and close the
pipe. Generate a new high-entropy value for each start, 32–128 printable ASCII
characters without spaces. An optional final LF or CRLF is accepted. Deliver it only over an authenticated private
channel. Keep secrets out of flags, environment, build inputs, histories and
platform logs. [Sealed variables](https://docs.railway.com/variables) are
available to builds. They cannot provide this isolation by themselves.
There is no verified Railway bootstrap integration in this version.

```sh
/opt/lite/lite-scholar serve --hosted --data /data \
  --origin https://library.example.org --volume-id fixture-volume-1
```

Use `--init-hosted` **once** on an explicitly authorized empty mount. The
initial profile has a 1 GiB saved quota, 512 MiB disk floor, 16 MiB or
six-hour eligible cache, and 10 MiB or 72-hour application diagnostics.
Read the [storage controls](storage.md). Opening an existing local library
as a hosted one fails. The coordinator takes its writer lock and checks
schema, ledger, retained bytes and interrupted work on startup. Never run
a volume migration in a build or pre-deploy step.

Set the runtime port through the injected `PORT`. Only hosted mode binds
`0.0.0.0`. Keep the container ceiling at 1 GiB without swap and the Go
memory target at 384 MiB. Only one reader can start, with up to 512 MiB
and 64 MiB of additional headroom. The Go memory target alone cannot
limit native code. Disable idle suspension if it invalidates your session
or backup guarantees.

- Use `/healthz` for liveness and `/readyz` for readiness. Readiness checks
  the library ID, migration digest, schema, active storage profile, admission
  state and clock. Only readiness accepts the special Host `healthcheck.railway.app`.
  Railway [rollout checks](https://docs.railway.com/deployments/healthchecks)
  accept 2xx, normally wait up to 300 seconds and stop after activation.
  Continuous checks would need their own authorization.
- A hosted request checks the writable mount, marker, lock, databases and
  storage directories. A detected replacement blocks readiness and further
  data access until a restart, even if the marker is restored. Stop, inspect
  the original volume and verify the backup before restarting. Liveness can
  still succeed. Request checks cannot protect against a privileged operator
  swapping files during a write. Never attach a second writer.
- Verify a wrong Host, a wrong Origin, an unauthenticated read, a reused
  bootstrap and a prior session are denied. Inspect secure cookies, CSRF,
  expiry and operator-only settings. Confirm zero real provider bindings,
  no ambient client egress and no scheduled work. Run the synthetic passage
  and export checks, then verify a restart on the same volume.
- At 80% review the breakdown and reservations. At 95% inspect the cleanup
  preview, preserve research and recheck capacity on every job. At an
  unsafe boundary stop imports, stream an authorized export and consider
  only deliberate withdrawals. Investigate repeated 429s, overdue copies,
  stale sources, a growing backlog, low free disk and integrity failures.

## Backup, recovery and shutdown

Stop admissions, revoke outstanding grants and drain the coordinator before
the offline copy. Provide two independent private locations, one for the
installation and a fresh directory name on separately encrypted media.
Keep the encryption key and digest outside both locations. Only include
bytes authorized for backup. If encryption or data rights are uncertain,
stop. No automatic upload is performed.

```sh
bin/lite-scholar check --data "$library"
digest=$(bin/lite-scholar backup --data "$library" --destination "$snapshot")
bin/lite-scholar restore --data "$restored" --source "$snapshot" --digest "$digest"
bin/lite-scholar check --data "$restored"
```

Use the trusted digest from the backup record for a later restore. Include
`--revoked` with the comma-separated edition IDs of later withdrawals.
Restore only to a new directory. Reconcile later changes explicitly.
Reissue mount identity using the new authorized mount. Do not revive
previous sessions or provider grants. Validate row counts, object hashes,
foreign keys, warnings, applicable limits, 48-hour provider hold, ledger
balances and the export digest. Review [migration and rollback](migrations.md).

Arrange a daily copy when active and a copy before each change. Keep seven
daily and four weekly copies where rights allow. Record missed and expired
copies, protect keys separately and verify a restore. The local age reminder
cannot guarantee a recovery point. Target ≤24 hours of potential loss with
daily backups and ≤30 minutes to recover the reference library.

[Railway volume backups](https://docs.railway.com/volumes/backups) have
separate scheduling and retention rules. Enable and test them explicitly
only after review. They charge incremental storage. Manual snapshots are
limited to half the volume's capacity. Restoration stages another volume
in the same project and environment. Keep the prior volume isolated.
Whole-volume images can capture transient bytes. Keep non-retainable
materials outside their scope and purge expired content before serving.
A volume wipe also removes its backups.

If verification fails, block access and preserve both copies. Roll back
the executable **and** restore its matching data to new storage. A platform
[rollback](https://docs.railway.com/deployments/deployment-actions) can also
restore old variables within the image retention period. Recheck them,
reject obsolete values and rotate anything exposed. Record possible lost
changes. Open traffic only after an authorized verification.

For shutdown close ingress, stop new requests, drain, revoke grants and
bootstrap material, verify the required final copy and stop the process.
Have an authorized operator reconcile storage, backup retention and
remaining charges. Disposal of saved research needs a separate decision.
