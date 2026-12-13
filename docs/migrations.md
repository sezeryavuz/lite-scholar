# Data compatibility and rollback

This development series uses SQLite schema 1, an installation-specific profile
and a separate admission ledger. The open path checks the schema checksum,
database integrity, foreign keys and all retained object hashes. Unknown
versions and missing admission history block startup. There is no in-place
conversion from an older application or reverse schema migration in this series.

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
