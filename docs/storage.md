# Storage, retention and consent

Local installations use the saved `local/1` policy. A zero saved-data limit
in that profile means no additional application cap. Free-space admission
still applies. A zero cache or log limit disables retention of that class.
The small hosted profile can be selected only on an explicitly new volume.
Opening a library does not replace its policy. A fully specified unversioned
policy is read as legacy. Missing prior values, unknown schemas and
incompatible hosting restrictions require offline review.

## Inspect and change an installation

Stop the service. Point `store` at a **disposable synthetic library** for the
exercise. The command reads a small JSON object from standard input. All
sizes are bytes, all durations are hours. Omitted values stay unchanged.

```sh
store="$(mktemp -d)"
bin/lite-scholar example --data "$store" >/dev/null
printf '%s' '{}' | bin/lite-scholar storage --data "$store"
printf '%s' '{"cache":0}' | bin/lite-scholar storage --data "$store"
```

Inspect Current, Proposed, Before, After and Eligible. Check pending jobs,
pressure, reservations by class, changed expiry and the Decision message.
After deciding to accept that exact preview, supply its Digest in a second
invocation. For example, set `approved` to the reviewed digest before running

```sh
printf '%s' '{"cache":0}' | bin/lite-scholar storage --data "$store" --confirm "$approved"
```

The preview does not grant permission. Confirmation rechecks the installation,
present limits, pending jobs, usage and disposable inventory. Inconsistent
plans stop. A successful policy change appends a local record and leaves the
admission ledger intact. Limits can be restored within the same profile with
a new preview and separate consent. Reducing a quota below usage preserves
saved records. A posture change cannot convert a local library for hosting.

## What counts

- Allocated blocks for the database, indexes, object store, admission history
  and recovery capacity count toward the saved allowance. Pending saved growth
  is included in the admission figure. Separate columns show the transaction
  journal, diagnostics, eligible cache, temporary work and reservations.
- The small profile allows 1 GiB saved. It needs at least 3 GiB usable when
  created. Admission protects 512 MiB after incoming work, journal, migration,
  staging, backup and scratch reservations. At 80% investigate growth. At
  95% inspect disposable files and recheck each operation. Disk or quota
  pressure can block work earlier. [Read-only export](api.md#export-when-space-is-tight)
  remains available. Deleting rows need not shrink a database file.
- Settings → Storage shows the current breakdown. Preview lists
  eligible classes and age or size reasons. It excludes saved evidence,
  permissions, quotas, recovery and unrecognized entries. A changed file,
  unexpected owner, link or pending reservation invalidates cleanup.
  Reopen the preview after an interruption. Confirming removes only reviewed
  disposable files. Expiry and mandatory rights removal also apply on restart.
- The hosted ceiling for eligible disposable metadata is 16 MiB or six hours.
  Diagnostics use at most 10 MiB or 72 hours. Whichever bound arrives first
  applies. A source-specific restriction can disallow a cache altogether.
  The optional in-memory [metadata cache](sources.md#temporary-metadata)
  subtracts any existing cache files from its ceiling. It counts serialized
  fields plus 1,024 bytes per entry for overhead. This is an accounting
  allowance. Test actual memory separately. A warning or worse stops
  retention. The application keeps no raw provider response bodies in this
  cache. Saved observations use their own rights and storage rules.
- Keep independent encrypted backups on a separately controlled destination.
  Never count those copies as reclaimable disk. Review [recovery](migrations.md)
  before changes to state, rights or software.

## Reproduce the boundary tests

`LITE_STORAGE=1 go test -tags sqlite_fts5,sqlite_omit_load_extension -count=1 -v -run '^TestAllocatedQuota$' ./internal/library`
requires at least 4 GiB free on the private test filesystem. It writes about
1 GiB of authored filler in a temporary installation. Allocated blocks are
measured after closing each file to account for filesystem preallocation.
The smaller default tests exercise exact byte boundaries and overlapping
growth on a simulated 3 GiB volume.

A new small installation reserves 8 MiB of actual saved capacity in
`recovery.pad`. A rights withdrawal can release that allocation to make room
for SQLite's journal. Normal work cannot spend the pad. Opening the library
recreates it where the quota and disk floor permit. If the full transaction
cannot fit safely, stop and increase available capacity. Never edit SQLite
journal files by hand.

An intake records its intent before installing an immutable object. If the
process stops, startup reconciles those markers with committed references.
An unknown, linked or damaged entry halts recovery. Preserve it for inspection.
A confirmed object is never deleted to satisfy a quota.

## Redacted diagnostics

On the small hosted profile, authenticated mutations can leave short
diagnostics under `diagnostics/`. A locally generated `X-Request-ID` links
an event with its response. The remaining fields are an allowlisted action,
UTC time, HTTP status, coarse error category, duration in 10 ms increments
and storage pressure. A path, query, actor, provider value, filename,
submitted data and exception message have no place in the record.

The coordinator reserves a filesystem block for the next event and rotates
only eligible closed diagnostics. It skips recording if the block cannot fit
or diagnostics are disabled. Quiet-period maintenance also expires entries.
Cleanup previews, streamed downloads and read requests leave no diagnostic
file. Ordinary local mode does not record request diagnostics. Platform
logs, if any, require a separate operator review. Operational diagnostics
cannot substitute for receipts, budget history or backup records.

```sh
GOFLAGS=-tags=sqlite_fts5,sqlite_omit_load_extension go test -count=1 -run 'TestDiagnosticRedaction|TestRotatingDiagnostics' ./internal/server ./internal/library
```

## Reading operator status

In the offline maintainer interface, expand **Settings → Providers → Operator status**. Production owners can also inspect `GET /v1/owner/providers`. The owner sees
pending work, interrupted jobs, steps and outstanding gaps, the age of the
last completed offline copy, and summary counts for each source. The newest
100 snapshots are the reporting window. A notice identifies a truncated
history. An older gap may fall outside the window. Open the relevant saved
run to inspect a precise route and any omission. A completed check measures
elapsed time since the local snapshot, without asserting a publication date
or complete upstream coverage. Replayed pages add no new attempt.

Warnings cover failed checks, repeated throttling, a missing or overdue
backup, interrupted operations, disk pressure and threatened reserve.
`backup` records the UTC completion time after the new inventory is installed.
It stores no backup location. If a quota prevents the local reminder update,
the command warns separately while returning the completed inventory digest.
A successful copy and an independent encrypted backup are distinct checks.
