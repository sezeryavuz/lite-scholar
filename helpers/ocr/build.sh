#!/bin/sh
# SPDX-License-Identifier: Apache-2.0
# Native optional module. Supply all inputs locally before building.
set -eu
: "${TESS_ARCHIVE:?}" "${TESS_DATA:?}" "${LEPT_PREFIX:?}"
[ "$(uname -sm)" = "Darwin arm64" ] || { echo "Untested OCR platform" >&2; exit 1; }
echo "39c4bf5a786227d60177b5d347621ca8ba9939adcfa748346bbcc87239fbb22a  $TESS_ARCHIVE" | shasum -a 256 -c -s -
grep -qx 'Version: 1.85.0' "$LEPT_PREFIX/lib/pkgconfig/lept.pc"
work=$(mktemp -d "${TMPDIR:-/tmp}/lite-scholar-ocr-build.XXXXXXXX")
trap 'rm -rf "$work"' EXIT
mkdir "$work/src" "$work/config"
tar -xzf "$TESS_ARCHIVE" -C "$work/src" --strip-components 1
export LEPT_LIB=$LEPT_PREFIX/lib/libleptonica.dylib TESS_SRC=$work/src TESS_BUILD=$work/build
cat > "$work/config/LeptonicaConfig.cmake" <<EOF
set(Leptonica_VERSION 1.85.0)
set(Leptonica_INCLUDE_DIRS "$TESS_BUILD/include" "$LEPT_PREFIX/include/leptonica")
set(Leptonica_LIBRARIES "$LEPT_LIB")
EOF
cat > "$work/config/LeptonicaConfigVersion.cmake" <<EOF
set(PACKAGE_VERSION 1.85.0)
if(NOT PACKAGE_FIND_VERSION VERSION_GREATER PACKAGE_VERSION)
  set(PACKAGE_VERSION_COMPATIBLE TRUE)
endif()
EOF
cmake -S "$TESS_SRC" -B "$TESS_BUILD" -DCMAKE_BUILD_TYPE=Release \
 -DLeptonica_DIR="$work/config" -DBUILD_TRAINING_TOOLS=OFF -DBUILD_TESTS=OFF \
 -DGRAPHICS_DISABLED=ON -DDISABLE_ARCHIVE=ON -DDISABLE_CURL=ON -DOPENMP_BUILD=OFF -DBUILD_SHARED_LIBS=OFF
cmake --build "$TESS_BUILD" -j 3 --target libtesseract
helpers/ocr/link.sh "${1:-bin}"
