#!/bin/sh
# Link a separately prepared Tesseract 5.5.5 static build and language data.
set -eu
: "${TESS_SRC:?}" "${TESS_BUILD:?}" "${TESS_DATA:?}" "${LEPT_LIB:?}"
out=${1:-bin}
mkdir -p "$out/tessdata"
tmp=$(mktemp -d "${TMPDIR:-/tmp}/lite-scholar-ocr.XXXXXXXX")
trap 'rm -rf "$tmp"' EXIT
for lang in eng tur; do
  sha=7d4322bd2a7749724879683fc3912cb542f19906c83bcc1a52132556427170b2
  if [ "$lang" = tur ]; then sha=7393381111e1152420fc4092cb44eef4237580d21b92bf30d7d221aad192c6b7; fi
  echo "$sha  $TESS_DATA/$lang.traineddata" | shasum -a 256 -c -s -
  cp "$TESS_DATA/$lang.traineddata" "$out/tessdata/"
done
cc -O2 -Wall -Wextra -Werror -Wno-deprecated-declarations -I"$TESS_SRC/include" -I"$TESS_BUILD/include" -c helpers/ocr/main.c -o "$tmp/reader.o"
c++ "$tmp/reader.o" "$TESS_BUILD/libtesseract.a" "$LEPT_LIB" -lm -lpthread -o "$out/lite-ocr"
for lang in eng tur; do
  probe=$(cat "$out/tessdata/$lang.traineddata" | "$out/lite-ocr" "$lang" check 2>&1)
  test "$probe" = "OCR containment active"
  printf '%s %s\n' "$lang" "$probe"
done
