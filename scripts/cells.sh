#!/bin/sh
set -eu
export GOFLAGS=-tags=sqlite_fts5,sqlite_omit_load_extension
test -x bin/lite-pdf
exe=$(mktemp "$PWD/bin/cellcheck.XXXXXXXX")
trap 'rm -f "$exe"' EXIT
go test -c -o "$exe" ./internal/library
(cd internal/library && LITE_CELLS=1 "$exe" -test.run '^Test(PageLinkedCells|CellGeometry|ContinuedTable)$' -test.v)
go test -c -o "$exe" ./internal/provider
(cd internal/provider && LITE_CELLS=1 "$exe" -test.run '^Test(VersionedCloudArtifact|PMCRecoveryRechecksOnlyPendingFile|PMCReuseAcrossQuestions|PMCWithdrawDuringPacing)$' -test.v)
