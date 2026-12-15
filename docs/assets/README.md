# Figure sources

Original artwork and UI captures by LiteScholar contributors, [CC BY 4.0](../../LICENSES/CC-BY-4.0.txt). Credit the [project](https://github.com/sezeryavuz/lite-scholar), link to the license and indicate modifications. The fictional content is dedicated under [CC0](../../LICENSES/CC0-1.0.txt). No outside graphics, fonts, photographs, identities or research documents are bundled.

| Files | Dimensions | Source and purpose |
|---|---|---|
| [Light](litescholar-light.svg), [dark](litescholar-dark.svg), [fallback](litescholar-neutral.svg) | 1440 × 420 | Original vector linework, query, two papers and bracketed quotation |
| [Narrow light](litescholar-narrow-light.svg), [narrow dark](litescholar-narrow-dark.svg) | 440 × 768 | Same reading sequence below 701 CSS pixels |
| [Flow](flow.svg) | 1040 × 268 | Application data flow |
| [Search](search.png), [preview](preview.png) | 1390 × 1050 | Empty installation and local approval before any public dispatch |
| [Library](library.png), [reader](reader.png) | 1390 × 1050 | Authored text with front matter and three CSL records, then a checked quotation |
| [PDF](pdf.png), [record](record.png) | 1390 × 1050 | Physical page four from the [authored file](../../scripts/pdf_fixture.py) and an abstract-only CSL entry |
| [Screening](table.png), [narrow reader](narrow.png) | 1390 × 1050, 320 × 760 | Dark review queue and collapsed search tools |
| [Activity](activity.png), [settings](settings.png) | 1390 × 1050 | Empty search followed by a search after import, plus closed settings sections |

The [vector source](../../scripts/artwork.cjs) uses the separate [two-line example](../../internal/library/example.go). The [production browser check](../../scripts/engine.cjs) captures unmodified viewport PNGs with Chrome and Playwright 1.66.0 on macOS arm64. Its own inputs include metadata before Results. The macOS preview runs with outbound connections denied and selects local search only. Captures exclude credentials and the address bar.

After [building](../../README.md#build-from-source) both binaries, use a private disposable directory.

```sh
npm ci --ignore-scripts --no-audit --no-fund
captures=$(mktemp -d)
CAPTURE="$captures" node scripts/engine.cjs
node scripts/readme.cjs
python3 -B scripts/docs.py
```

Open every intended capture, including dark mode. Compare the visible data and warnings against the fixture and inspect image metadata, dimensions, alt text, keyboard focus and clipping. Keep additional test captures private. Never include credentials, browser chrome, paths, real studies or unreviewed files. Re-capture after UI changes, repeat the checks from the repository renderer and obtain human comparison against any later release build. Rendering can vary by platform and system font.
