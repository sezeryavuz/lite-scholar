# Optional page transcription

The core works without OCR. Only the separately tested arm64 macOS CLI path is
offered for experiments. The small container omits the helper and data.
Prepare these inputs independently in private directories outside the checkout.

* [Tesseract 5.5.5](https://github.com/tesseract-ocr/tesseract/releases/tag/5.5.5), [source archive by commit](https://codeload.github.com/tesseract-ocr/tesseract/tar.gz/4292f6890aa86ef64eba32090358f40f69dd6d28). Verify the SHA-256 in [build.sh](../helpers/ocr/build.sh).
* A reviewed local Leptonica 1.85.0 development installation and CMake (tested with 4.5.1).
* [Fast language data](https://github.com/tesseract-ocr/tessdata_fast/tree/87416418657359cb625c412a48b6e1d6d41c29bd), only `eng.traineddata` and `tur.traineddata`. The link step and application verify both model pins.

Set `TESS_ARCHIVE`, `LEPT_PREFIX` and `TESS_DATA` to the absolute archive,
Leptonica prefix and data directory. Build with `make build && helpers/ocr/build.sh`.
The build runs a deny-by-default containment probe. A failure blocks use.
Do not enable network, extra file access or other decoders to work around it.
Delete only the optional helper and its dedicated `bin/tessdata` directory to uninstall.

Feed one authorized, upright, 300 dpi, one-byte grayscale plane in row-major
order. Give the physical page and exact dimensions. Supply no image header.
Keep the original page privately with the result while rights allow.

```sh
umask 077
bin/lite-scholar ocr --language tur --page 3 --width 2480 --height 3508 <page.gray >words.json
```

The command reads exactly one raw plane and writes an `ocr/2` JSON file.
Keep the original bytes and the machine reading unchanged. The reader loads
the checked [model bytes in memory](https://github.com/tesseract-ocr/tesseract/blob/5.5.5/include/tesseract/baseapi.h)
inside containment. The JSON retains the model digest, physical page,
engine output, boxes and integer confidence scores. Check signs, units,
columns and superscripts even when a score is high.

## Record a comparison at the command line

Review the original scan and put the wording you inspected in
`correction.txt` (UTF-8, at most 65,536 bytes). Use a private alias of
2–31 lowercase ASCII letters, digits, underscores or dashes, starting
with a letter. Keep each comparison under a new name.

```sh
pixels=$(python3 -c 'import json; print(json.load(open("words.json"))["source_sha256"])')
reading=$(python3 -c 'import json; print(json.load(open("words.json"))["reading_sha256"])')
bin/lite-scholar ocr --language tur --page 3 --width 2480 --height 3508 \
  --reviewer reader_a --compared "$pixels" --reading "$reading" \
  --transcript correction.txt <page.gray >comparison.json
```

Run this only after your visual check. The two digests identify the
pixels and the specific engine reading. Reusing a comparison on another
page number, shape, language or changed recognition output fails.
A separate digest covers the alias, UTC time, correction and original
reading. The original machine words remain in the review.

## Replay a comparison

```sh
bin/lite-scholar ocr --language tur --page 3 --width 2480 --height 3508 \
  --check comparison.json <page.gray
```

This compares the complete saved record against a fresh reading. Use
`--check words.json` for the initial record. The summary withholds the
word list, reviewer alias and corrected wording. A match can establish
file consistency only. A person with write access can change a file and
recompute digests. The alias records a statement by the reviewer. It
cannot authenticate that person or turn a scan into a verified quotation.

Older unversioned sidecars matched only a pixel hash. Preserve them as
unbound historical notes and repeat the reading and visual review using
the current helper and coordinator together. Formatting changes or
additional fields invalidate a canonical file. If a check fails, stop
using that transcription and inspect the unchanged originals.

One invocation handles one page, up to 4096 × 4096 pixels. Time limit 30 s,
one worker, no batching, network or automatic data installation. The
raw input path assumes the operator has inspected orientation and DPI.
It has no automatic scan layout recognition or PDF attachment linking.

For the authored synthetic raster regression use Python with Pillow (tested
with 11.3.0) and a local font covering Turkish, for example
`python3 scripts/ocr_suite.py --font "$TEST_FONT"`. One font and four short
sentences per language exercise the plumbing. These results cannot predict
error rates on photographed pages, handwriting or printed journals.
