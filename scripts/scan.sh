#!/bin/sh
# SPDX-License-Identifier: Apache-2.0
# Prepare the locked tool module with "go -C tools/checks mod download".
set -eu
umask 077
tmp=$(mktemp -d "${TMPDIR:-/tmp}/lite-scholar-scan.XXXXXXXX")
trap 'rm -rf "$tmp"' EXIT
export GOTOOLCHAIN=local GOTELEMETRY=off GOPROXY=off
GOFLAGS= go -C tools/checks mod verify
GOFLAGS= go -C tools/checks build -mod=readonly -trimpath -o "$tmp/" tool
"$tmp/actionlint" -shellcheck='' -pyflakes='' .github/workflows/*.yml
# Only the public vulnerability database is consulted. An offline copy is supported.
export GOFLAGS='-tags=sqlite_fts5,sqlite_omit_load_extension'
db=${VULN_DB:-https://vuln.go.dev}
for tool in actionlint govulncheck; do
    "$tmp/govulncheck" -db "$db" -mode=binary "$tmp/$tool"
done
"$tmp/govulncheck" -db "$db" -show verbose ./...
git diff --exit-code -- go.mod go.sum tools/checks/go.mod tools/checks/go.sum
