#!/bin/sh
# SPDX-License-Identifier: Apache-2.0
set -eu
case "$(uname -sm)" in
 'Linux x86_64') target=linux-x64; sha=d9a0530e58ba813240eb699ad47c1c699e4dd6f967941b4a76ca1e9e61f38d89 ;;
 'Linux aarch64') target=linux-arm64; sha=f45c3e58b3d1a478533ac19fd8a508e19c6bb847a98de6b320c0e51b14628971 ;;
 'Darwin arm64') target=mac-arm64; sha=ff8b91a67548f723170700a4b6ca68d4facf40c12996b503f33b7a8b440fbc45 ;;
 *) echo "Unsupported containment target" >&2; exit 1 ;;
esac
out=${1:-bin}
mkdir -p "$out"
tmp=$(mktemp -d "${TMPDIR:-/tmp}/lite-scholar-build.XXXXXXXX")
trap 'rm -rf "$tmp"' EXIT
if [ -n "${PDFIUM_ARCHIVE:-}" ]; then
 cp "$PDFIUM_ARCHIVE" "$tmp/source.tgz"
else
 curl --proto '=https' --proto-redir '=https' -fsSL --retry 2 "https://github.com/bblanchon/pdfium-binaries/releases/download/chromium%2F8206/pdfium-$target.tgz" -o "$tmp/source.tgz"
fi
if command -v sha256sum >/dev/null; then
 echo "$sha  $tmp/source.tgz" | sha256sum -c -
else
 echo "$sha  $tmp/source.tgz" | shasum -a 256 -c -
fi
tar -xzf "$tmp/source.tgz" -C "$tmp"
grep -qx 'pdf_enable_v8 = false' "$tmp/args.gn"
grep -qx 'pdf_enable_xfa = false' "$tmp/args.gn"
cp -R "$tmp/licenses" "$out/"
cp "$tmp/LICENSE" "$out/PDFIUM-LICENSE"
cp "$tmp"/lib/libpdfium.* "$out/"
rpath='$ORIGIN'
if [ "$(uname)" = Darwin ]; then rpath=@loader_path; fi
cc -O2 -Wall -Wextra -Werror -Wno-deprecated-declarations -fstack-protector-strong -I"$tmp/include" helpers/pdf/main.c -L"$out" -lpdfium -Wl,-rpath,"$rpath" -lm -o "$out/lite-pdf"
probe=$("$out/lite-pdf" check </dev/null 2>&1)
printf '%s\n' "$probe"
