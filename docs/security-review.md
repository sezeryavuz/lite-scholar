# Security and rights review · version 1

## Boundary

Use a clean inspected revision, the [public dependency inventory](licensing.md), local generated records and one new private directory per exercise. Never import an unknown database, production backup, real credential or third-party document into a development build. The only permitted outputs of this review are disposable test data and a private report. With a separate implementation assignment, change the narrow failing component and regression test. This procedure grants no publishing, account or network access.

| Asset | Boundary and checks | Residual risk |
|---|---|---|
| Local research | Loopback by default, expected host and origin, one-time sign-in, SameSite HttpOnly session, CSRF header and scoped projections | The operating account and machine administrator can inspect process memory, terminal output, files and backups. Local SQLite and exports have no built-in at-rest encryption. Use protected storage, encrypted backups and a private browser profile. |
| Reader access | Check the actor, library, scope, selected run, role and expiry again on use. Test field projection separately from the status code. End sessions, revoke actors and retire obsolete schedules. | Another person with browser, operating system or backup access may still read a copy. Review previous exports after withdrawals. |
| Provider settings | Owner-only with recent authentication. Empty by default. Session-only inputs for [explicit HTTPS routes](connections.md). Separate disposable simulator bindings are disabled when connections are configured. No independent persistence key. | A server operator could inspect request bodies and memory. No assurance of complete memory erasure, control over browser extensions, swap or operating system crash collection. Never submit real keys or contact details. |
| Untrusted documents | Inspect the pinned [reader](../helpers/pdf/main.c), its [containment](../helpers/pdf/isolation.h) and the [coordinator](../internal/document/pdf.go). Restrict file size, pages, output, time, memory and active helpers. Use pipes and a minimal environment. | A successful canary bounds the exercised path on that host. Native code and linked components still require review, updates and independent tests. Reject a platform if containment fails. |
| Untrusted metadata | Closed [templates](../internal/provider/registry.go), mock transport or [fixed HTTPS destinations](../internal/provider/connection.go) with public address checks, bounded parsing, no executable markup, inert links, no third-party browser assets. | Only [bounded public samples](connections.md#scholarly-topic-checks) were checked. Verify actual DNS and TLS routing, egress controls, shared upstream capacity, permissions and gateway logging before approving a source. |
| Replay and recovery | Compare trusted digests, rights, withdrawals, operator ceilings, reservation history and reader versions. Only restore a separately authenticated backup into a new directory. | A matching hash alone cannot establish authorship, permission, truth or confidentiality. Never trust a checksum that arrived only with an untrusted file. |

Read the [client boundary](api.md), [source guide](sources.md), [storage rules](storage.md), [recovery procedure](migrations.md) and [private hosting prerequisites](hosting.md). Disable telemetry, crash uploads and request capture in the test environment. Keep credentials out of command arguments, environment reports, URLs, clipboard logs, images, browser storage, Git and CI. Do not paste raw traces into public issues.

## Provider test isolation

An ad hoc build overlay can silently miss a file when logical and physical
checkout paths differ. A binary name is insufficient evidence of a substituted
transport. Use the [in-memory application fixture](../internal/provider/connected_test.go)
and the [operation matrix](../internal/provider/connected_matrix_test.go).
The fixture constructs only the synthetic transport. Deny external egress
independently of application flags. The Linux image's offline check uses
a network-disabled build step. For a macOS provider-only test with prepared
dependencies and a working local sandbox, use the following equivalent.

```sh
GOPROXY=off GOFLAGS=-tags=sqlite_fts5,sqlite_omit_load_extension \
  sandbox-exec -p '(version 1) (allow default) (deny network*)' \
  go test -count=1 ./internal/provider -run 'Connected|ConnectionBoundary'
```

If isolation is unavailable, use a verified disconnected test environment.
Do not launch a configured service for a synthetic test. The optional
public acceptance procedure requires independent permission.

## Exercise in isolation

Prepare the locked [development dependencies](maintenance.md#implement-a-change) first. Require the native helper. Allow 15 minutes for the following exercise. Run longer storage, workload and restore drills separately. A trusted operator can repeat the [denied-egress container exercise](hosting.md#rehearse-on-an-isolated-workstation) in a clean Linux environment.

```sh
export GOFLAGS=-tags=sqlite_fts5,sqlite_omit_load_extension GOPROXY=off REQUIRE_PDF=1
probe=$(bin/lite-pdf check </dev/null)
test "$probe" = "PDFium containment active"
go test -race -count=1 -timeout 10m ./internal/document ./internal/policy ./internal/server
go test -count=1 -timeout 10m ./internal/library ./internal/provider -run 'Test(Handoff|Resealed|Withdraw|Emergency|Untrusted|Adverse|Faults|Coalesce|EachProfile|RecheckConsent|ExpiredPolicy|PerOperation|MismatchedResponse|VersionBinding|RateHint|CreditHeader|PriceDrift|NoForwarded)'
go test -race -count=1 ./internal/provider -run 'Test(NoProbeEcho|FinalDestinationGate)'
python3 -B scripts/client.py
python3 -B scripts/private_values.py
npm test
python3 -B scripts/recovery.py
python3 -B scripts/audit.py --history
```

1. **Admission.** Run the [session tests](../internal/server/auth_scheme_test.go).
   A malformed or repeated authorization field must never select a browser
   session. Repeat with a conflicting or truncated cookie list and a valid
   token. Verify an unrelated valid cookie leaves each method usable. Try an omitted origin on a cookie write, a different host, expired or wrong-library access, a stale review, a concurrent identical write and the same key with a different body. Check 401, 403, 409 and denied projections. A client with an immutable snapshot must receive no private adjacent records, unrelated questions, open-ended network operation or credentials. Test termination during upload and pacing.
2. **Provider lifecycle.** Open settings and measure zero provider calls. The [browser cases](../scripts/credentials.cjs) generate disposable synthetic values, preview a single test, rotate, disconnect and inspect browser state and outgoing requests. Values have a 15-minute session limit. A confirmed probe can use one attempt, at most 64 KiB, no retry and no payable units. An old handle cannot authorize a new test. Revoking an upstream account would be a separate action. A disconnect cannot recall a dispatched request.
   Check a public rate preference above its ceiling and a separately approved polite contact. Substitute owner, project, library, session and handle. A preview is valid for at most five minutes, subject to earlier binding expiry. Change the operator byte limit between preview and test. Verify rejection before dispatch and a new preview with the smaller size. During a rate wait try disconnect, rotation, sign-out and reset. Each must cancel the wait with no new dispatch. Reset preserves the value. The other three invalidate it. See the [probe cases](../internal/server/probe_test.go).
3. **Files and feeds.** The native [boundary test](../internal/document/safety_test.go) places a readable synthetic sibling beside the probe. It requires the helper to receive a permission error. Confirm no temporary write, network access, oversized page, attachment, invalid selector or truncated file succeeds. Compare the 200 and 201 page cases. Check that failed parsing produces no verified evidence. In [adapter tests](../internal/provider/boundary_test.go), check wrong schemas, redirects, denial, timeout, compression, changed IDs and missing pages. A response cannot expand the destination list.
4. **Rights.** For each fictional source record the allowed actions by field and by edition, license evidence, expiry, attribution, storage partition and fallback. Inspect a denied passage, a retained edition and a later withdrawal. Test shared blobs, saved warnings and a restored older backup. Document which fields are absent from each export. A correction, changed file or different edition needs a new evidence check.
5. **Leak review.** Review every revision and removed file in the proposed range, metadata, archives, images, generated schemas, dependency locks, diagnostics and workflow outputs. The offline scanner includes synthetic negative controls. It cannot recognize every secret or confidential fact. Check human-readable material and screenshots separately. Do not print suspected matches.

Stop the affected path immediately on unexpected access, external traffic, unredacted data, an admission bypass, a reusable expired handle, an unbounded wait or unclear rights. Do not weaken a sandbox or retry a charge to improve a score. Preserve only permitted evidence privately and use the [incident policy](../SECURITY.md). Record the code revision, tested native platform, component versions, case identifiers, scope and duration, expected versus observed status, residual risk, containment and independent recheck. Never claim a review that has not occurred.

### What the canaries cover

The [process check](../scripts/private_values.py) starts the program with a minimal environment and three loopback sessions. It tests origin and CSRF rejection, unsupported persistence, rotation, one explicitly confirmed test, an identical retry, disconnect, sign-out, termination and restore. It checks response headers and bodies, approved export, program output and file contents including backups for generated markers and common encodings. It verifies that old sessions and handles cannot be reused and that restore preserves the usage record. It does not inspect browser extensions, proxy access logs, crash dumps or swapped memory.

The [final request tests](../internal/provider/probe_security_test.go) change destinations, methods, headers and bodies after authorization. The synthetic broker checks them again before dispatch. Echoes from an upstream title, redirect, validator or transport error must never appear in the result. The application has no production upstream transport.

A [test-only key exercise](../internal/server/operator_boundary_test.go) uses synthetic in-process authority and ephemeral AES-256-GCM keys. It authenticates owner, workspace, project, provider, opaque handle, destination, operation, generation and key version. It tests 4,096 fresh random nonces, tampering, key loss and retirement after verified rotation. See [Go's random-nonce API](https://pkg.go.dev/crypto/cipher#NewGCMWithRandomNonce) for limits. This exercise has no key service, hardware boundary, crash-safe rotation protocol or runtime persistence path. The build cannot use it to store credentials. Consult OWASP on [secret lifecycle](https://cheatsheetseries.owasp.org/cheatsheets/Secrets_Management_Cheat_Sheet.html), [key separation](https://cheatsheetseries.owasp.org/cheatsheets/Cryptographic_Storage_Cheat_Sheet.html) and [log exclusions](https://cheatsheetseries.owasp.org/cheatsheets/Logging_Cheat_Sheet.html) before designing any persistent service.

## Before any live implementation

Require separate authorization and direct review of provider eligibility, costs, licenses and tenant isolation. A production design must verify the allowed origin and connected address, reject local and metadata destinations, forbid automatic redirects and ambient proxy settings, bind credentials only to the approved final hop and suppress sensitive request material before logging. It must demonstrate a separate key boundary before permitting persistence. Prevent reuse after reset, restore, revocation and replacement. Keep the entire path disabled while any condition is unresolved.

Compare the design with the OWASP guidance on [outbound request restrictions](https://cheatsheetseries.owasp.org/cheatsheets/Server_Side_Request_Forgery_Prevention_Cheat_Sheet.html) and [file handling](https://cheatsheetseries.owasp.org/cheatsheets/File_Upload_Cheat_Sheet.html), [SQLite security guidance](https://www.sqlite.org/security.html) and [GitHub Actions secure use](https://docs.github.com/en/actions/reference/security/secure-use). Recheck these references for the actual environment and review date.

## Historical fixture finding

The scanner matched a five-letter dummy in one negative URL test at
`3c49fce` and `370e904`. The test constructs its value at run time now.
The [history check](../scripts/audit.py) reports both original findings.
Each requires the exact commit, test path, full file SHA-256 and sole
expected match. The remaining bytes still pass through the scanner.
Copies, changed bytes and later revisions do not qualify. Current files
use the full check, even for the original test. This review applies only
to authored test bytes. A suspected credential stops publication.

Run `python3 -B scripts/audit.py` on staged paths before committing and
repeat with `--history --require-clean` before distribution.

## Copy checks and withdrawal

A versioned copy remains private to its library. The [selection test](../internal/provider/pmc_selection_test.go)
covers a status change after review, an interrupted location check and a
withdrawal while waiting to start a transfer. Reuse across questions
requires one allowed match, a fresh check of both original and extracted
bytes and the same reader. A digest mismatch stops intake. The application
never silently refetches damaged content.

The [retry test](../internal/server/file_review_test.go) checks that the
durable receipt stores a digest in place of the edition comparison.
An unchanged retry can reconstruct the comparison. A narrower grant or
withdrawal prevents replay. The [withdrawal check](../internal/library/progress_test.go)
retains the fact, time and cost of each check on an affected snapshot
while removing selectors and route-specific facts that could identify
withdrawn material. Check new fields against both the stored row and
the returned projection.

A withdrawal records a one-way digest of the original source, native key,
version and file checksum to block a later automatic acquisition under
that identity. Keep these markers with the matched database. The
[restore check](../internal/library/original_test.go) applies a deletion
list before reopening a backup and leaves independently authorized local
bytes readable. Markers cannot be reconstructed from older tombstones
whose identifying fields were already erased. Reconcile historical
deletions and inspect old backups and exports separately before reuse.

## Local file permissions

Test the [selection endpoints](../internal/server/attachment_test.go)
with and without record access. A write-only grant must never confirm
that a parent exists. Review the source and file independently. A file can
stay readable after its parent is withdrawn only under its own rights.
Confirm removal of the parent link in storage and in the response. Check
that an earlier comparison never opens a withdrawn source, a lab grant
cannot enumerate adjacent files and a share export omits restricted
material. See [earlier local attachments](migrations.md#earlier-local-attachments)
before bringing an old development library forward.

In the [keyboard exercise](../scripts/attachments.cjs), inspect the
synthetic upload and the change list. A file requires affirmative local
permission. Other grants start unchecked. The UI sends a generic name.
The browser, local account and operator can still see user-selected data.
A manual choice in any lane must never announce new external activity.

## Linked files and recovery

Run the following tests in this checkout. They use temporary synthetic
libraries only. Never change links inside a real installation to test
the reader.

```sh
GOPROXY=off go test -race -count=1 ./cmd/lite-scholar ./internal/library ./internal/policy \
  -run 'Test(Shared|OpenedFileIdentity|DirectoryChangesDuringUse|LocalAliasAndOrphan|VolumeGuard|UntrustedDirectories)'
```

The [installation checks](../internal/library/files.go) require regular
files with one name. The application refuses a second hard link during
startup and checks the file it actually opened against the identity it
inspected. A private directory descriptor confines document and intake
operations. Symlinked object paths and intake directories are refused
even if the target bytes match. Removal of a staged orphan requires
matching content. A withdrawal may still need to remove a damaged object
when no permitted edition refers to it.

Check both files after every refusal. No backup or restored directory
should appear on failure. Losing the hosted mount identity or detecting
a second name for a pinned file stops readiness and data access for that
process. Restart only after independent verification. The checks cannot
detect all concurrent changes by a privileged operator or prevent an
operator with disk access from copying the data.

For an installation or backup using hard links, stop the service and
preserve the original. Follow the [recovery procedure](migrations.md)
with a separately verified private copy. Confirm the source digest,
ownership, single-file identities, revocations and quota history. Resolve
unexpected links before any use. Never remove another copy to bypass
this check.

## Clear open views after withdrawal

A successful withdrawal removes the edition from future reads. A browser tab
can still hold a response it received earlier. Close other views and finish
unrelated drafts first. In the current browser profile, tabs that receive
the same-origin notification hide the open report, reader, list and unsaved
drafts. The notification contains only the constant `rights`. Reopening
the snapshot requires a new user action and checks the server again.

Other devices, private browsing contexts and browsers without a working
tab channel may retain the old display until closed. An API withdrawal
has no browser broadcast. **Findings** compares the current visible editions
before reusing the reader, even if the review revision is unchanged. Never
use the event counter alone to authorize a cached response. Previously
downloaded bundles and screenshots require separate handling.

Use `node scripts/browser.cjs --rights-tabs` with a disposable synthetic
library. Check the original response, two withdrawals at the same revision,
the rights omissions, an empty open view and cross-tab sign-out. The test
uses no persistence or polling for the notification.

### Check repeated PDF reads

In a browser, a second image with the same URL can appear without another
request. In three loopback trials at `505a57a`, selecting the same passage
again painted the previously decoded page without a second PNG request.
The separate passage read still reached the library. This test covered
image reuse in an authorized session.

A fresh page selection, explicit retry or separate comparison
[requests the pixels again](../internal/server/web/page.js) with the
current session. A 403, 404 or 410 clears the active view and unsaved
drafts. A temporary error on the selected page keeps confirmation disabled. A response
for an abandoned selection cannot restore it or authorize a different
passage. Zoom, panning and highlight controls only change the display
of a page already delivered to this tab.

With the PDF helper built, run `node scripts/browser.cjs` and
`node scripts/browser.cjs --attachments`. Check the
[page cases](../scripts/page_view.cjs) for an inverted region,
an interrupted load, explicit retry, the printed sign and a repeated
comparison that loses access. Reopening the snapshot is a separate
request. Previously delivered data still requires the precautions above.
