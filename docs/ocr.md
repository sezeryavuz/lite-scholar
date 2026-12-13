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

Compare each word box with the image, especially columns, decimal separators,
signs, superscripts and units. Correct the wording in a separate UTF-8 text
file. Rerun the command with `--reviewer <alias> --compared <source_sha256>
--transcript <file>` and save a new sidecar. It retains the engine words,
settings and human correction. The comparison is an explicit reviewer
attestation. Confidence is an engine score. Neither output can confer
quotation verification. A corrected scan and an exact source span are
different kinds of evidence.

One invocation handles one page, up to 4096 × 4096 pixels. Time limit 30 s,
one worker, no batching, network or automatic data installation. The
raw input path assumes the operator has inspected orientation and DPI.
It has no automatic scan layout recognition or PDF attachment linking.

For the authored synthetic raster regression use Python with Pillow (tested
with 11.3.0) and a local font covering Turkish, for example
`python3 scripts/ocr_suite.py --font "$TEST_FONT"`. One font and four short
sentences per language exercise the plumbing. These results cannot predict
error rates on photographed pages, handwriting or printed journals.
