# Contributing to LiteScholar

The repository is a development candidate. Confidential reporting setup is
still pending. Read [SECURITY.md](SECURITY.md) first. Use public discussions
only for non-sensitive information that you are entitled to share.

## Make a focused change

1. Work in an isolated clone. Choose one behavior and add a small, authored
   reproduction before changing it. Use fictional records and neutral labels.
2. Prepare Go, a C toolchain and the locked dependencies as described in the
   [README](README.md). Run `make check race`, `scripts/smoke.sh`,
   `python3 scripts/client.py` and `npm test`. Run `scripts/cells.sh` with the
   contained PDF reader. Regenerate the interface with `make contract` after
   changing an endpoint. Include skipped checks and the reason.
3. Check keyboard and screen-reader labels, text alternatives, error states
   and dark mode at 320 pixels and desktop widths. Preserve the original
   language, exact offsets, partial coverage, adverse results and undo history.
4. Identify schema, provider, data-retention, native library and supply-chain
   impacts. Never enable remote work in a fixture test. Keep the old reading
   path available until a replacement has passed its gates.
5. Submit a small diff with the tested commit, commands, fixture version,
   limitations, migration and rollback evidence. Label assumptions and
   distinguish simulated measurements from independent validation.

## Rights and review

Confirm in your change description that you created the contribution or can
license it under the [applicable terms](docs/licensing.md). Preserve upstream
credit and notices. Do not post email addresses or signature keys in an issue.
Do not include papers, provider responses, secrets, paths, profile dumps or
research questions. A license on this project grants no rights in imported work.

Gold-label and benchmark changes need a separate proposal, new version,
checksum, explanation of provenance and affected split, and a reviewer outside
the change. Preserve held-out data. Someone independent must verify a scientific
claim, new source's permissions, sandbox, workflow change or release. Automation
only supplies evidence. A missing second reviewer leaves that decision open.
