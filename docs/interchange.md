# Take references out of a study

A bibliography answers “which records?” The evidence file also shows the
search, coverage and decisions that the chosen audience may inspect. Keep
both, with the JSON sidecar that connects a citation key to an edition.
The entire export stays on your machine.

## Check the example in a browser

1. [Build LiteScholar](../README.md#build-from-source). Open the original
   example at revision 15. Choose **Export → Include a bibliography**.
2. Choose **BibTeX** and **Private local study**. Press **Preview ZIP**.
   Check all ten editions. Two discussion links remain in the sidecar
   because the standalone importer excludes query strings. Records 8–10
   also need the original type to distinguish a story, a comment and news.
   A partial run stays partial.
3. Open **Inspect SHA-256 digests**. Keep the complete ZIP digest in
   a separate trusted location. Check the omissions, select the review
   box and choose **Confirm and save ZIP**. The browser verifies the
   complete download. Closing the dialog stops a pending save.
4. From the checkout, check the **unmodified example only** with the
   following command. Supply the path to your saved copy on standard input.

```sh
bin/lite-scholar verify \
  --digest 377b2d658a8aa2779e9b4ac8207589dc2d37d8573c01f0704be7d531daaeb6ca \
  < study.zip
```

Expect four members, ten editions, one quotation digest, a match with
the external digest and incomplete coverage. For another archive use its
own approved digest. Without that value, verification can check internal
consistency only. A file's own checksums cannot authenticate its source.

| Member | What to inspect |
|---|---|
| `evidence.json` | The same bytes as the corresponding JSON download. In the local example see claim `c1`, quotation `ev1`, edition `e2` and work `wA`. |
| `references.bib` | Import these references into a bibliography tool. Other options produce `references.ris` or `references.csl.json`. |
| Bibliography name plus `.json` | Original metadata, record order, field differences, source keys, edition and review links, coverage and omissions. |
| `SHA256SUMS` | SHA-256 values for the preceding three members. |

Verification reads only the bounded, uncompressed evidence member into
memory, reproduces the other files and compares the entire ZIP. It never
extracts supplied paths. A renamed member, extra file or re-packed ZIP
will fail if any byte changes. Preserve the original.

**Private local study** can include questions, unpublished descriptions,
personal names and private notes. **Redacted handoff** carries only the
fields kept by the [handoff rules](api.md#changes-and-receipts). Check
rights, credit and the contents of every member separately. Neither
choice contacts a publisher, transfers permission or distributes files.

## Try the converter offline

The following two blocks run in the same shell. The first prints a preview
without writing a bibliography.

```sh
umask 077
work=$(mktemp -d)
bin/lite-scholar example --data "$work/library" > "$work/evidence.json"
digest=aca75fb754c624d598a29141df093358bd68e079c3cd462552a49b1d855daa14
bin/lite-scholar convert --from evidence --source-sha256 "$digest" --to ris \
  < "$work/evidence.json" > "$work/preview.json"
python3 -m json.tool "$work/preview.json"
```

Check the preview against the specimen above. Expect 10 records, 15 review
and relationship entries, and `coverage_complete` set to false. The next
block pins that exact RIS conversion. It then checks the companion and
shows a new preview for a possible BibTeX conversion.

```sh
approval=ff9d477ea54796431791702fe4575a9084d56370a48d20783e91d91c9113a548
bin/lite-scholar convert --from evidence --source-sha256 "$digest" --to ris \
  --out "$work/study.ris" --confirm "$approval" < "$work/evidence.json"
side=d969789520c5c5f81e50ff794f96866894b3ec88725d759ac7820e4548731032
bin/lite-scholar convert --from ris --to bibtex \
  --sidecar "$work/study.ris.json" --sidecar-sha256 "$side" < "$work/study.ris"
```

For a separate bibliography use `--from csl`, `--from ris` or
`--from bibtex` with one selected file on standard input. Select a target
with `--to`. Review the displayed losses before supplying `--out` and the
returned digest in `--confirm`. Changing the input bytes, target or
companion changes the approval. Keep `file_sha256` and `sidecar_sha256`
independently of both outputs. Use them as `--source-sha256` and
`--sidecar-sha256` on reimport. Evidence conversion always requires an
independent whole-file digest. [Older sidecars](migrations.md#bibliography-files)
require a separate check.

The CLI prepares two complete private files before creating the requested
names with exclusive hard links. Use a private directory on a local
filesystem that supports hard links. Neither name can already exist.
Two filenames cannot be committed in one filesystem operation. After
interruption keep the originals, inspect both names and verify both
hashes before use. If either is missing or differs, run a fresh preview
and choose unused names. There is no automatic replacement.

## Read field differences

The loss list compares what this reader gets back from the emitted format
with the original records. Positions start at one. Unrecognized property
names are identified by position in the sorted union of property names,
so a terminal preview cannot echo an untrusted label. Whitespace,
line wrapping, numeric spelling, author grouping and nonstandard fields can
change in third-party tools. Keep the source input to recover exact syntax.

| Field | Convention |
|---|---|
| Identity | Prefer `citation-key` over `id` for text exports. Retain both in the sidecar. A missing key can be derived from the canonical record. Duplicate IDs or citation keys in a batch are rejected. |
| Article, preprint, dataset | BibTeX uses `article`, `unpublished` or `misc` with `entrysubtype`. RIS uses `JOUR`, `UNPB` or `DATA`. An explicit local `C1` marker distinguishes a preprint from another unpublished manuscript. These labels describe the record, with no inference about peer review. |
| CSL | The versioned evidence payload can contain local types. The standalone [CSL input](https://resource.citationstyles.org/schema/v1.0/input/json/csl-data.json) uses `manuscript` for a preprint, `post` for a story or comment, and `webpage` for news. The original type is in `custom.lite-scholar-item-type`. |
| Names | Preserve order. Use family and optional given name separated by a comma, or an organization enclosed in braces. The [BibTeX name convention](https://tug.ctan.org/biblio/bibtex/base/btxdoc.pdf) keeps “and” inside a corporate group. Inspect names without commas, particles and suffixes. |
| Dates | Use the first calendar date at year, month or day precision. RIS uses slashes. BibTeX writes year and date. Exact timestamps, ranges and original date structures stay in the sidecar. |
| Other metadata | Keep valid DOI, display-safe HTTPS URL, version, language, venue, volume, issue, pages and publisher where available. The sidecar preserves extensions and extra metadata such as aliases. RIS dialects differ, including [field choices in Zotero](https://github.com/zotero/translators/blob/master/RIS.js). |
| Limits | Up to 10,000 records and 64 MiB per input or companion, 8 MiB per record, depth 16. Additional complexity and field limits apply. The optional browser ZIP accepts a 4 MiB evidence file and at most 16 MiB for the full ZIP. For larger files use JSON export and the local converter. |

Only UTF-8 data is accepted. The BibTeX reader supports braced and quoted
values and numeric fields. It rejects macro definitions, executable TeX
commands and concatenation. It never invokes TeX. RIS accepts indented
continuation lines. Ambiguous duplicate fields, inconsistent dates,
unsafe links and incomplete records are rejected. Treat even accepted
data as untrusted. Keep arbitrary files away from execution tools.

## Reproduce the checks

```sh
GOPROXY=off make build
python3 -B scripts/interchange.py
GOFLAGS='-tags=sqlite_fts5,sqlite_omit_load_extension' go test -count=1 ./internal/exchange ./cmd/lite-scholar
node scripts/browser.cjs --bibliography
```

The last command needs the [browser test setup](maintenance.md#implement-a-change).
An optional independent check uses a local copy of the linked CSL schema
with SHA-256 `257f86d4c3f19e15c7208657512ad4c9559a3b0d83b03360ed006c5f02d2977c`
and Python jsonschema 4.26.0. Run
`python3 -B scripts/interchange.py --schema "$CSL_SCHEMA"` after reviewing
those inputs. The script performs no downloads. The synthetic cases cover
the listed conventions. They provide no compatibility guarantee for a
third-party application or historical file.

## Check outside the application

Two optional third-party readers can inspect the standalone BibTeX and RIS
files created from the ten synthetic editions. Use a separate, trusted
Python environment, verify the upstream distributions before installation
and keep them outside the runtime. No plugin is loaded by the service.
On Python 3.12 use [bibtexparser 1.4.4](https://pypi.org/project/bibtexparser/1.4.4/),
[pyparsing 3.3.3](https://pypi.org/project/pyparsing/3.3.3/) and
[rispy 0.10.0](https://pypi.org/project/rispy/0.10.0/).
The test used the following SHA-256 values in that order.

```text
093b6c824f7a71d3a748867c4057b71f77c55b8dbc07efc993b781771520d8fb  bibtexparser-1.4.4.tar.gz
ece8c00a69cf01b45d0b1dedabb469c90d8caf996d4fda40f147627a122849a4  pyparsing-3.3.3-py3-none-any.whl
acc8b941ab5e7b65b5365e468af2e00f0cb031a9e5c5a6b06538d856151e61be  rispy-0.10.0-py3-none-any.whl
```

Run `python3 -B scripts/interchange.py --readers` after the build. Each
reader must recover the ten keys, titles, DOI and first URL fields including
intentional absences. The check reads no sidecars in those readers.
It cannot establish how a reference manager will map custom types or
round-trip a user's collection. Keep the original sidecar and evidence.
