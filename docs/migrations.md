# Data compatibility and rollback

This development series uses SQLite schema 1, an installation-specific profile
and a separate admission ledger. The open path checks the schema checksum,
database integrity, foreign keys and all retained object hashes. Unknown
versions and missing admission history block startup. The research schema stays at version 1.
The [provider ledger](#preserve-provider-usage) has its own version.

1. Quiesce the coordinator, deny new writes and verify the candidate, prior
   binary and free disk. Retain the original installation. Write a separate
   verified offline backup and store its inventory digest independently.
2. Restore to a new private directory. Include withdrawals after the backup.
   Check quotas, pending gaps, ownership and the approved replay digest.
   A restore invalidates exports and subscription grants. Provider use is
   fenced for 48 hours or longer if local evidence requires it.
3. Rehearse the upgrade there. Opening an existing library must preserve its
   limits. Do not reinterpret a local profile as a hosted one. Reject an
   incomplete transfer, unexpected mount, unknown schema or hash mismatch.
4. On failure stop the candidate. Restore the previous binary and its matched
   snapshot in a separate verified directory, replay again, and only then
   admit users. Preserve later decisions and revocations for reconciliation.
   Never restore a previously issued client or provider secret.

A future schema change needs a forward migration, a tested rollback from
backup, measured downtime and explicit treatment of later writes. A migration
failure must leave the original available for the prior software.

## Preserve provider usage

Stop the application and retain the entire original directory. Check the
clock and that the right volume is mounted. Never remove, edit or replace
just `admission.sqlite` to clear an error. A missing file on an existing
installation blocks startup. If the service loses track of the file or
cannot verify usage, readiness fails and Settings reports the pause.

On first open, the coordinator checks an original version-zero ledger
against its retained receipts before changing the UTC day, releasing
interrupted leases or expiring old rows. It commits a SHA-256 checksum
and version 1 together with the counters and receipts. An unresolved
attempt retains the full reserved charge. The checksum covers the
snapshot and the ordered 48-hour receipt history. It detects mismatched
records but cannot authenticate an operator or detect wholesale rollback
of a consistent database. The original format lacks the checksum and
cannot reconstruct every settled byte from reservations alone.

If verification fails, keep all copies, including the failed one. Restore
a matched, trusted backup to a new directory using the [offline commands](hosting.md#backup-recovery-and-shutdown).
Keep provider activity paused during the 48-hour reconciliation hold and
until any later usage, rights changes and longer upstream windows are
accounted for. If rolling back, use the earlier executable with its own
pre-upgrade copy. Opening an upgraded database with an older writer can
invalidate the checksum. If no reliable copy exists, preserve the history
for recovery and leave provider work stopped.

After preparing the pinned dependencies, run the focused synthetic checks.

```sh
GOFLAGS=-tags=sqlite_fts5,sqlite_omit_load_extension GOPROXY=off go test -count=1 ./internal/policy -run 'Admission|SpentDay|BackupRejects|Crash'
```

## Fault exercises

Run these from the repository root after fetching the pinned Go module.

```sh
export GOFLAGS=-tags=sqlite_fts5,sqlite_omit_load_extension GOPROXY=off
go test -count=1 -v -run 'TestInterruptedUpgrade|TestUntrustedInventory|TestRecovery|TestNewerSchema' ./internal/validation ./internal/library
LITE_SHELF=1 go test -count=1 -timeout 20m -v -run '^TestShelf$' ./internal/validation
```

The short exercise uses a separate process and disposable schema-1 copies.
A simulated table rebuild writes a rollback journal and exits with the
transaction open. Reopening must recover the original table and remove every
partial change. A connection-level page limit then causes SQLite to return
`SQLITE_FULL`. Checks cover the database, foreign keys, object hashes, canonical
example, storage profile and a previously charged request. An unsupported
committed version and a damaged retained object must each prevent startup.
This uses the current schema reader. An actual new release must also exercise
the previous signed executable with a matched snapshot.

The larger test creates three installations and a separate backup and restore.
Allow 4 GiB of free scratch space. It verifies 10,000 editions, 100 snapshots,
the last snapshot digest and a 100-result search after the restored installation
reopens. Timing includes inventory validation, startup and a useful read. Run
without the race detector for measurements and record CPU, OS, storage type and
background load.

Backups require a trusted offline destination. A backup digest authenticates
bytes only if it came from an independently trusted record. Never open
untrusted SQLite files. Keep each copy in a new directory. The restore
path rejects links, oversized manifests, malformed ledgers and interrupted
snapshots before publishing a directory. Preserve the original on any error.
An inventory that passes these checks says nothing about permission to
distribute a paper. Review rights before retaining a backup.

## Libraries with shared filesystem entries

This reader refuses hard links at startup, including inside an otherwise
private installation, and when reading backup files. A second name can
preserve a withdrawn document or share a writable database. Keep an
unexpected installation stopped. Have the operator confirm ownership,
current rights and independent digests before restoring an authorized,
separately copied snapshot. Do not change the original links. The
[regression cases](security-review.md#linked-files-and-recovery) check
both original bytes and the absence of a partial restoration.

## Rotated PDF pages

The PDFium 8206 glyph map changed from version 1 to 2 for new extractions.
The original reader ordered some text objects by their orientation on the
display. In a 180-degree table it placed a minus after the number. Version 2
loads the text with the page rotation temporarily neutralized inside the
isolated helper, then restores and checks the display geometry before
mapping or rendering. The original file stays untouched.

Keep existing derivative bytes and citations. If a fresh read of a page
disagrees with a saved text layer, the reader withholds verification.
Restore the matching previous binary and backup to inspect prior behavior
offline. Where permitted, attach a new derivative separately, review the
signed values and record new evidence. Do not transfer offsets. No schema
migration or policy change is required.

## Visible PDF regions

Version 3 adds a visibility check. Upgrade the coordinator and the isolated
helper together. The private helper stream now starts with `LSP2`. An older
helper cannot supply the required rotation and paint flags and the new
reader rejects it. Keep matched executables with each backup. Render existing
citations again before reuse. A failed check leaves the original, the
extracted bytes, the history and installation limits unchanged. Investigate
the cited page locally. Where the original is a scan, follow the separate
[transcription procedure](science.md) before using any words.

## Line-end hyphens

Version 4 uses the matched `LSP3` helper. Some text layers yield a control
value at a hyphenated line end. Only a positive PDFium hyphen identification
turns that value into U+00AD in new derivatives. An unidentified control
still prevents a verified region. Existing text is never rewritten. A page
that previously stored a replacement character can fail to match a fresh
extraction. Keep the previous pair and perform a separate, permitted import
and visual comparison. The optional reading map has its own reproducible
version and cannot silently move a citation.

## Archive selection records

The development reader stores an opaque withdrawal marker in the existing
configuration table. No policy or admission balance changes when opening
an older database. An erased identity from before the marker existed
cannot be reconstructed from its tombstone alone. Reconcile withdrawal
records before reuse. When rolling back, keep the matching database and
review [copy checks](security-review.md#copy-checks-and-withdrawal)
before any new intake. Do not use an older reader to interpret newer
copy approvals.

## Earlier local attachments

Before `6a7b61f`, the development API could use the source title when
an attached file had no title and could attribute an API import to the
owner. Existing rows do not distinguish an inherited title from one typed
independently. Review those files and backups privately before import,
sharing or restore. Verify the attribution, title and permission from the
originals. Withdraw material without sufficient rights and create a new
independent record only with fresh permission. Opening a library leaves
historical titles and reviewer names unchanged. Pair old software only
with its corresponding backup. Earlier readers cannot distinguish a manual
file selection from a ranked retrieval in newer snapshots.

## Findings from earlier development builds

An earlier browser could open a different saved passage from the same edition.
The stored citation ID is unchanged. Open **Findings** again and check the
exact range and digest before copying a result. A source link can have more
than one valid quotation.

Some earlier clients could save a finding with no run, no edition for a body
citation, a blank reason, or an incorrect source label. The current reader
keeps that history and marks an invalid binding for review. An incomplete
claim has no verified passage links on its card. Check the original snapshot
and revise the finding under its own reviewer. If no run was recorded, enter
a new, independent finding in the intended snapshot. A missing run cannot be
reconstructed from matching words alone. No upgrade rewrites these events.

## Bibliography files

Earlier imports normalized RIS and BibTeX under the CSL source label.
Versions through `aa4d6ac` could round long numeric IDs during local
export or include differently cased duplicates of DOI and URL keys.
Check the original bibliography, source and exact citation identifiers
before using such a file. Re-export from the verified library. If the
original format is material, import the authorized source separately
and compare both editions. Preserve the earlier record and its history.
A new import under its own format may have a different edition ID.
Never move a citation automatically.

Older `bibliography/1` companions could carry an altered alias or edition
without changing the text bibliography. A failed write could also leave an
unrelated companion. Preserve both files. Require the **old preview digest**
retained separately, or another independent SHA-256 of the complete old
companion. Use it with `--sidecar-sha256` and the old companion with
`--sidecar`. The new reader checks the earlier serialization before
proposing a new pairing. If the hash is unavailable or the safe reader
rejects the data, return to the original authorized metadata. Never
substitute a newly computed value from the suspect file.

The current [format and verification procedure](interchange.md) includes
new field comparisons and bindings. It cannot reconstruct omitted
information from a text bibliography alone. Keep the reviewed binary for
exact replay of a study ZIP. A changed serializer may produce different
bytes from the same evidence. Never overwrite an earlier copy.
