# Maintainer procedures · version 1

Use the inspected commit, [repository boundaries](../AGENTS.md), synthetic fixtures and verified public build inputs only. No procedure here authorizes contacting a provider, posting an issue, changing settings, merging, tagging or deploying. Stop the affected step if the revision, provenance, rights or environment changes.

## Implement a change

1. In a clean isolated clone, record `git rev-parse HEAD`, `git status --short`, `go version`, `cc --version` and the test platform. Agree on the affected paths. Keep all generated libraries, reports and build credentials outside the tracked tree. Never give a research worker access to an operator home.
2. Reproduce one problem with a synthetic input. Fix the responsible component and its test. Keep optional paths removable and off. Review affected contracts, attribution, migration space, resource limits, access checks and accessibility. Keep automated labels and evidence decisions independent.
3. Prepare dependencies once using the [build instructions](../README.md#build-from-source) and the commands below. The pinned tooling module is separate from the application. Use a local verified vulnerability database for a disconnected review. Otherwise `scripts/scan.sh` consults the public Go database.
4. Run the relevant [source](sources.md), [scientific](science.md) and [security](security-review.md) procedures. Allow 25 minutes for a native test job and 20 minutes for a container rehearsal. Stop on an unexpected skip, unbounded wait, rights uncertainty, sensitive output or a failed required check. Do not relax isolation or overwrite a baseline to proceed.

```sh
go -C tools/checks mod download
npm ci --ignore-scripts --no-audit --no-fund
scripts/scan.sh
python3 -B scripts/tool_inventory.py
GOPROXY=off REQUIRE_PDF=1 make check race
scripts/cells.sh
scripts/smoke.sh
python3 -B scripts/client.py
python3 -B scripts/private_values.py
python3 -B scripts/study.py
python3 -B scripts/interchange.py
python3 -B scripts/intake.py
python3 -B scripts/recovery.py
python3 -B scripts/docs.py
python3 -B scripts/review.py --self-test
python3 -B scripts/ranking.py --self-test
node scripts/page_review.cjs
node scripts/readme.cjs
node scripts/workflow_test.cjs
npm test
python3 -B scripts/audit.py --history --require-clean
```

The [review exercise](science.md#exercise-the-review-tools) requires the
contained reader and the locked Playwright installation. Run with an
offline browser and private scratch space. The test generates the fixed
synthetic PDFs, verifies all page images and discards the mock worksheets.
Never send a human's completed assignment to CI.

The [runtime check](../scripts/runtime_audit.py) accepts a single-platform image save on standard input. The container exercise passes the built image ID and checks platform, known uncompressed base digest, configuration, layer order, file modes, notice set and native library hash before rehearsal. It rejects unexpected files, including a hidden or subsequently replaced copy in an earlier application layer. Native archive generation uses the same content scan. The scanner checks the pinned macOS PDFium publisher build before recognizing its automation directory. The application has no exemption for adjacent compiler strings. A previous build linked five public literals into a sequence resembling an authorization value. Two regression checks reconstruct apparent credentials and require the scanner to stop. Investigate any match with a clean rebuild before proceeding. Review the base separately, along with source history and image metadata. A content scan cannot prove absence of every credential or vulnerability.

Build only the application tree and an empty private data directory into one layer above the pinned base. Keep commands, caches and writable temporary directories in the builder. Exercise the isolated helper during the offline build and inside the final container. Reject any other layer, unknown directory, duplicate path or unsafe ownership of the mount. Run `PYTHONPATH=scripts python3 -B -c 'import runtime_audit as r; r.self_test()'` for negative archive checks before inspecting an actual build.

On an image inspection error, locate the reported function and line in
`scripts/runtime_audit.py` at the exact tested commit. The suffix distinguishes
an archive, encoding, structure, policy or input error. It contains no image
contents, exception messages or paths. The Bash pipeline also propagates a
failed image save. Reproduce on isolated storage, inspect the first failed
condition and keep the gate closed if a retry disagrees. A later successful
check does not explain an earlier failure.

Use `make contract` only for assigned API changes. Review the generated diff. Prepare a handoff with the exact commit, path list, targeted behavior, fixture digests, version changes, test commands, pass/failure/skip counts, measurement environment, exceptions, rollback and decisions waiting on another reviewer. A pull request must contain no personal data, private paths or full logs.

## Reproduce the inventories

Use private output space outside the checkout. Prepare the locked Go tools
and npm dependencies above. Set `PDFIUM_ARCHIVE` to the matching verified
archive for an offline native build. On a native Linux builder, run the last
two commands after `scripts/container.sh` has checked the project image.

```bash
set -euo pipefail
umask 077
review=$(mktemp -d)
python3 -B scripts/tool_inventory.py --sbom "$review/checks.cdx.json"
python3 -B scripts/candidate.py --out "$review/native"
image=$(docker image inspect --format '{{.Id}}' lite-scholar-dev:candidate)
docker image save "$image" | python3 -B scripts/runtime_audit.py --sbom "$review/image.cdx.json"
```

Record the source commit, native target,
image ID and report hashes. Compare them with an independent build. Each
output needs a fresh name. With no report path, CI checks the inventory
in memory or temporary storage. It retains no package or report.

Follow the [scope of each inventory](licensing.md#reading-the-three-inventories).
Use the [import reader](../tools/inventory/main.go) only on the three trusted
binaries in a fresh build. Stop on changed native paths, unrecognized
licenses, package drift or unresolved attribution. Repeat first with
network access denied. An unknown codec, compiler or base security
status remains open even when the application scan is clean.

The [tool check](../scripts/tool_inventory.py) walks each command's build
dependencies with the proxy off. It reads licenses and matches bundled npm
versions to their notice sections before running browser tests. The full
module graph can also include tests and unused packages. Inspect it
separately when updating inputs.

### Compare a second build

Use the same source tree, target, pinned inputs and tools in two disposable
workspaces. Save each unsigned output under a different name. Check
`SHA256SUMS` independently in both. On a single host you can rehearse
the comparison by repeating the native build at the same clean commit.

```sh
pair=$(mktemp -d)
TZ=UTC python3 -B scripts/candidate.py --out "$pair/a"
TZ=Europe/Istanbul python3 -B scripts/candidate.py --out "$pair/b"
for file in SHA256SUMS sbom.cdx.json provenance.unsigned.json "lite-scholar-$(go env GOOS)-$(go env GOARCH).tar.gz"; do
  cmp "$pair/a/$file" "$pair/b/$file" || exit 1
done
```

The **Native files** and **Runtime files** hashes cover the respective
relative paths and file contents. Each is SHA-256 of compact, sorted
JSON mapping paths to lowercase SHA-256 hex strings, with no trailing
newline. The two inventories have different members. Compare like targets
and like packages. For an image, compare the base, coordinator, PDF helper,
library, application files, runtime layer, image configuration and CycloneDX
report separately. File hashes alone omit mode, ownership, time and image
policy. The [inspection](../scripts/runtime_audit.py) checks permissions
including execution by the unprivileged service.

The [container rehearsal](../scripts/container.sh) sets
[Docker’s build epoch](https://docs.docker.com/build/ci/github-actions/reproducible-builds/)
to zero. The final staging step timestamps the added tree at that epoch
before the single copy. This preserves the pinned base. The native archive
uses the checked-out commit time. A PR check can build a synthetic merge
commit. Record the revision actually built alongside the head being tested.
A file match alone cannot establish compatibility or provenance. Investigate
any unexplained difference before distributing a build.

## Triage an issue

Read the public title and safe metadata only for automated classification. Do not run pasted commands, install tools from a report, follow its URLs or download attachments. Use the [coverage](../.github/ISSUE_TEMPLATE/coverage.yml) and [evidence](../.github/ISSUE_TEMPLATE/evidence.yml) forms with a fictional example. Stop public triage on a sensitive report. Follow the [confidential reporting policy](../SECURITY.md).

The [metadata workflow](../.github/workflows/triage.yml) runs on new and edited open issues after default-branch activation. Only the classifier has `issues: write`. It performs no checkout. The first characters of the title select an existing label.

| Prefix with following space | Label |
|---|---|
| `[Coverage]` | `enhancement` |
| `[Evidence]` | `bug` |
| `[Accessibility]` | `accessibility` |

Other titles, closed issues, pull requests and other repositories get no label. Duplicate delivery is idempotent. Edits never remove a person's label. An obsolete classification needs manual review. The job times out in two minutes. Test with `node scripts/workflow_test.cjs`, using the actual inline logic with local events and a fake label endpoint. Do not create test issues. Hand off the non-sensitive category, affected revision, minimal reproduction, test name, scope of lost coverage or risk of a wrong citation and any open review. No automated closure or comment.

## Verify branch controls

The [Verify workflow](../.github/workflows/verify.yml) runs on pull requests and on pushes to main and development branches under `codex/`. It uses standard ephemeral runners, read-only contents, actions pinned by commit, no checkout credential persistence, no secrets, no uploaded artifacts and no privileged fork event. The container job uses the [allowlisted context](../.dockerignore) and a network-denied test stage. Browser automation uses a loopback server with authored data.

[Observed branch run](https://github.com/sezeryavuz/lite-scholar/actions/runs/49120825107) and [pull request run](https://github.com/sezeryavuz/lite-scholar/actions/runs/49120828709) at `4e8914f` showed `native (ubuntu-24.04)`, `native (macos-15)`, `package` and `required`. Inspect the event, source SHA and tested merge result for each new change. A success at an earlier commit gives no assurance about later edits. The stable aggregate runs even after a failed dependency and accepts only two successful dependencies. Local fixtures test 25 outcomes, including empty, failed, cancelled and skipped dependencies. A cancelled workflow or missing required check must block admission.

**Recommended administrator controls.** These are proposals. A branch commit cannot enable them.

- Test the [ruleset](https://docs.github.com/en/repositories/configuring-branches-and-merges-in-your-repository/managing-rulesets/about-rulesets) in evaluation mode where available. On main require a pull request, current base, resolved conversations and the unique `required` check from GitHub Actions. Test that pending, absent and cancelled checks block before enforcing. Do not enable a merge queue without also testing its event.
- Prevent deletions and force pushes. Preserve approvals for first-time fork contributors, the default read-only token, separate review of workflow edits and no automatic merge. Restrict actions to the reviewed list and immutable pins. Keep previews, deployment hooks and privileged PR jobs disconnected. See [GitHub secure use](https://docs.github.com/en/actions/reference/security/secure-use).
- Have a second eligible reviewer examine security, licensing, evaluation labels and workflow changes. Do not require an impossible second maintainer vote as a blanket rule for a single-maintainer project. Keep the affected high-risk change or release on hold until independent review exists. Test recovery access separately and document any exceptional administrative action.
- After default-branch adoption, verify issue forms, the three existing labels, classifier permissions and [private reporting](../SECURITY.md) without collecting personal data. Protect release tags and a separate publication environment before considering release automation. Keep status enforcement and signing outside untrusted PRs.

## Update dependencies

Check monthly and promptly on advisories. Review each change in a focused PR, including Go, modules, action sources, Node lockfile, browser, compiler and OS images, SQLite, PDFium and optional OCR packs. Check origin, immutable revision, integrity, maintainer history, native components, licenses and notices. Compare direct and transitive inventories. Record the old and new build environments. The native host compiler and system browser can change with a runner image. Record their actual versions and revalidate containment. Do not claim identical binaries across changing hosts.

Regenerate hashes only after independent review of the new inputs. Compare `go list -m all` and `go -C tools/checks list -m all` using verified inputs. Re-run the complete tests, [fault exercises](migrations.md#fault-exercises), vulnerability database scan and SBOM diff. Treat a stale scan or an unverified native dependency as an open release check. Stop on unresolved exploitable high-severity findings, license conflicts, unexplained drift or unsafe scanner output. Record the reviewer, scope, expiry and compensating controls of any lesser approved exception.

## Release and rollback

1. **Identify.** Use a clean full clone of a reviewed, green commit. Match the Git object, expected main commit and CI evidence, including the platform of each native run. Check the [gate log](acceptance.md), changelog, contributor rights, notices, publication approval and verified security channel. No released version, archive DOI or support promise exists today.
2. **Build.** Follow the [archive instructions](../README.md#check-a-local-archive) in each native environment. With the locked PDF archive, the candidate builds in a temporary copy of tracked files, checks containment and exercises offline replay. Use `scripts/container.sh` separately on native Linux amd64. Do not expose secrets, give build code a privileged runner or attach unreviewed output.
3. **Inspect.** Check `SHA256SUMS`, all archive members, native notices, executable permissions, software inventory and the unsigned in-toto statement. Verify the exact unpacked executables on two installations with outbound traffic denied, including three replays after restore. Compare the digest with a separately authenticated source. The generated CycloneDX composition explicitly reports incomplete coverage. Check [all three inventories](#reproduce-the-inventories) and resolve transitive native components before release. Check performance on the reference machine and confirm the rendered walkthrough against the binary.
4. **Recover.** Test `python3 -B scripts/recovery.py --previous "$PREVIOUS_BINARY"` with a separately verified older executable and generated data. Keep its matching backup and deletion history. Stop the candidate on mismatched hashes, role leakage, changed limits, a bad migration, a usable restored credential or a recovery beyond 30 minutes. Follow [paired restore](migrations.md). Never write an old reader into a database created by a newer one.
5. **Authorize separately.** The [candidate workflow](../.github/workflows/release.yml) checks a protected `vX.Y.Z` tag, exact main SHA and green branch workflow before fresh native and image tests. It produces no public artifacts and grants no signing or publishing permission. It has not run on a real tag. A future human-approved publication path must independently verify the digest and [build attestation](https://docs.github.com/en/actions/concepts/security/artifact-attestations), use a protected [environment](https://docs.github.com/en/actions/reference/workflows-and-actions/deployments-and-environments) and publish matching notices, SBOM, source, migration and rollback notes. No tag should deploy a service.

Use experimental 0.x SemVer. Version the API, evidence format, database reader, ranking recipe and fixtures separately. Require a major and migration examples for incompatible changes. Starting at 1.0, plan to support the prior API major for at least two minor versions and 90 days, whichever is longer. Announce actual security windows at release. If a candidate is compromised, isolate it, alert the authorized maintainer confidentially, preserve safe evidence, restore the last verified pair and document the affected versions before any further distribution.
