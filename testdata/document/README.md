# Digital layouts 1

Thirty synthetic station logs provide sixty page and region targets in
addition to the ten-page example. All content is fictional. The generated
documents and labels are dedicated under CC0-1.0. The generator is
Apache-2.0. It references Courier, Helvetica Bold and Symbol by name and
embeds no font, scanned page or outside text.

The [generator](../../scripts/layout_fixture.py) takes a destination and
an index from 0 through 29. Six groups of five logs exercise a portrait
two-column page, a nonzero crop origin, landscape columns and three quarter
turn orientations. The two-column versions put an opposing observation
on the same baseline. Each file has a front sheet and four body pages.
Select index 7 to try a cropped document.

```sh
work=$(mktemp -d)
python3 -B scripts/layout_fixture.py "$work/station.pdf" 7
shasum -a 256 -c testdata/document/SHA256SUMS
```

The [labels](layout-labels.json) record original file SHA-256, post-rotation
display size in points, one-based physical page, printed label, heading,
exact words or signed cell, and a box in display points. Coordinates run
right and down from the visible top left. Expected boxes come from the
authored baselines, character widths and display transforms, before
extracting any glyphs. Allow three points at each edge for differences in
font ink, rasterization and rounding. A leading minus is part of the cell.
The opposing column and control row are outside the target.

Keep this version immutable. Add a separately identified set to change
layouts or criteria. Independent evidence review of wording and regions
remains open.
