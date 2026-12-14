# Figure sources

Original artwork and UI captures by LiteScholar contributors, [CC BY 4.0](../../LICENSES/CC-BY-4.0.txt). Credit the [project](https://github.com/sezeryavuz/lite-scholar), link to the license and indicate modifications. The fictional content is dedicated under [CC0](../../LICENSES/CC0-1.0.txt). No outside graphics, fonts, photographs, identities or research documents are bundled.

| Files | Dimensions | Source and purpose |
|---|---|---|
| [Light](litescholar-light.svg), [dark](litescholar-dark.svg), [fallback](litescholar-neutral.svg) | 1440 × 420 | Original vector linework, query, two papers and bracketed quotation |
| [Narrow light](litescholar-narrow-light.svg), [narrow dark](litescholar-narrow-dark.svg) | 440 × 768 | Same reading sequence below 701 CSS pixels |
| [Flow](flow.svg) | 1040 × 268 | Application data flow |
| [Search](library.png), [earlier edition](superseded.png) | 1390 × 1050 | Native browser, fictional snapshots s1 and s0 |
| [Screening](table.png), [narrow reader](narrow.png) | 1390 × 1050, 320 × 760 | Screening at page width and the enlarged signed cell after a scripted review |
| [Discussion](discussion.png), [changes](changes.png) | 1390 × 1050 | Authored reply pointer and a simulated missing interval |
| [Version comparison](comparison.png) | 1390 × 1050 | Independent reads of the synthetic Results sections in e1 and e2 |

[Vector source](../../scripts/artwork.cjs) writes the SVGs with `node scripts/artwork.cjs --write`. Shapes and system-font text remain editable. The fixtures are [the study](../../internal/library/example.go) and [the table](../../scripts/pdf_fixture.py). [Browser source](../../scripts/browser.cjs) captured unmodified viewport PNGs at `f2083de` for the [initial walkthrough](../../scripts/browser.cjs) and the [refresh comparison](../../scripts/compare.cjs) on macOS arm64 using Chrome and Playwright 1.66.0. The fresh test library enables the optional lab for the role checks. Only the owner view is pictured. Input and authentication screens are excluded.

After [building](../../README.md#build-from-source) both binaries, use a private disposable directory.

```sh
npm ci --ignore-scripts --no-audit --no-fund
captures=$(mktemp -d)
CAPTURE="$captures" npm test
node scripts/readme.cjs
python3 -B scripts/docs.py
```

Open every intended capture, including dark mode. Compare the visible data and warnings against the fixture and inspect image metadata, dimensions, alt text, keyboard focus and clipping. Keep additional test captures private. Never include credentials, browser chrome, paths, real studies or unreviewed files. Re-capture after UI changes, repeat the checks from the repository renderer and obtain human comparison against any later release build. Rendering can vary by platform and system font.
