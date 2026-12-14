# Screen a snapshot independently

Use a private loopback installation for this experiment. Start with
`bin/lite-scholar serve --lab --example --data "$(mktemp -d)"`. Lab access
is off by default and unavailable in the small hosted profile. A person with
administrator or local disk access can read decisions. This procedure blinds
the two reviewer interfaces to each other. The operator remains responsible
for assigning unique aliases to different people and for safeguarding access.

1. Open the snapshot. In **Settings → Snapshot access** choose a role and an
   alias (2–31 lowercase ASCII letters, digits, dashes or underscores, starting
   with a letter). Select passage access only where needed. A private-only
   edition blocks the entire projection. No export, external queries,
   provider settings or new grants accompany this token.
2. Issue a short-lived token. Copy it privately once. Each person opens the
   local sign-in page in a separate browser profile and chooses **Open a
   shared snapshot**. The 15-minute session lives in memory. On expiry the
   owner can issue a fresh token using the original reviewer alias. Owner
   access changes require a recent sign-in. Restart locally after expiry.
3. Two reviewers independently inspect the title and, with permission,
   the full text. Choose the stage and decision. Supply a reason for
   exclusion and details for “other”. Save independently. The interface
   shows each reviewer only their own choice. A stale write requires a
   reload and another deliberate action.
4. A different adjudicator opens the same snapshot and records reasons
   for resolving disagreements. Changing either decision reopens a conflict
   or restores agreement. Both original choices and each resolution remain
   in the private event history. A fresh edition starts with no decision.
5. End access or revoke the displayed actor in Settings. Restarting invalidates
   every session. Keep codes and tokens out of URLs, logs, screenshots and
   source control. A lost token is a live credential until revoked or expired.

| Role | Read access | Writes |
|---|---|---|
| Owner | Private library and local settings | Imports, manual reviews, access and policy |
| Operator | Capacity only | None |
| Client or reader | One snapshot, optional passages | None |
| Reviewer | Snapshot and own decisions | Append an independent decision |
| Adjudicator | Snapshot and both decision streams | Resolve a current conflict |

The server rechecks sharing across the snapshot when a client reads records
or submits a decision. If a single edition loses permission, the snapshot
closes to restricted readers, including cached reads and vote retries.
The next denied browser action clears the shared view. Previously disclosed
copies cannot be recalled. Title-only access excludes full-text decisions
even after reissuing the same alias. Recheck the publication basis and
attribution fields before granting access. Keep sensitive notes elsewhere.

Readers cannot search hidden records. Restricted sessions get no search
strategy, query routes or personal reviewer fields. Stage, edition, rule
revision and snapshot must match. An adjudicator alias that participated
in a vote cannot adjudicate the pair. Local owner decisions form a separate
stream. Aliases are operator assignments, not proof of human identity.

Run `go test -tags sqlite_fts5,sqlite_omit_load_extension ./internal/server`,
`python3 scripts/client.py` and `npm test` after building. Use
`LITE_LAB=1 go test -tags sqlite_fts5,sqlite_omit_load_extension -timeout 12m -run TestTenMinuteHTTP -v ./internal/server`
for the optional localhost contention test. This is a single process with one
serialized writer. No remote lab networking or shared database mounts are
supported.
