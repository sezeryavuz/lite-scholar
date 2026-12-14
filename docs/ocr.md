# Optional page transcription

The core works without OCR. The optional engine runs on arm64 macOS in
local experiments. An offline browser viewer assists visual comparison. The small container omits the helper and data.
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

## Review a scan offline

Open [review.html](../helpers/ocr/review.html) from your local checkout in
a private Chrome window. Use the actual file on disk with its two adjacent
assets. It works independently of the server. Disable extensions and
sync when handling private material. The page refuses an embedded frame
or an HTTP address.

1. Choose `page.gray` and the unmodified `words.json`. Select **Compare files**.
   If a check fails, confirm the physical page, dimensions, language and
   file pair. Keep the originals unchanged.
2. Inspect the entire page. Select a word in the scan or tab to the word
   number and use the arrow keys. Zoom the image and toggle **Outline**
   to check nearby punctuation. The enlarged detail includes printed
   context. The box coordinates refer to the original plane from the top left.
3. Correct the text and enter an alias. The editor begins with machine
   words separated by spaces. Reconstruct any line breaks and column
   relationships you can confirm. Leave uncertain material unchecked.
4. Only after comparing the full wording, check the visual comparison
   statement and choose **Save checked transcription**. Changing the
   wording or alias clears the statement. The download has a new name
   derived from the page and review digest. Keep it in private storage.
5. Open the saved review with the same scan to read it without editing.
   Confirm it with the [replay command](#replay-a-comparison). Start a new
   comparison from the original JSON when another correction is needed.

The viewer checks file consistency locally. It cannot determine whether a
person made a correct judgment or an untrusted file represents a real scan.
**Clear files** discards the working copy and unsaved edits. It cannot
remove previous downloads or browser and system records.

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

Run `node scripts/ocr_review.cjs` after preparing the browser test dependencies
for an offline generated-glyph exercise. With the optional engine installed,
set `TEST_FONT` to a local Arial TrueType font covering Turkish and append
`--engine`. This second case checks a particular degree-symbol error
observed with that font, then replays the browser download through
Tesseract and the CLI. A different font or renderer can change the
recognition. Inspect differences before revising the fixture.
