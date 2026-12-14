#!/bin/sh
# SPDX-License-Identifier: Apache-2.0
# Exercise the exact candidate on native Linux. The measurement driver and
# generated PDF are read-only test inputs. Neither is an image layer.
set -eu
umask 077
test "$(uname -s)" = Linux
image=$(docker image inspect --format '{{.Id}}' lite-scholar-dev:candidate)
if [ "$#" -gt 0 ]; then test "$image" = "$1"; fi
work=$(mktemp -d "${TMPDIR:-/tmp}/lite-scholar-dev-check.XXXXXXXX")
trap 'rm -rf "$work"' EXIT
export GOFLAGS=-tags=sqlite_fts5,sqlite_omit_load_extension
export GOTOOLCHAIN=local GOTELEMETRY=off CGO_ENABLED=1
go mod verify
GOPROXY=off go build -trimpath -buildvcs=false -o "$work/probe" scripts/rehearsal.go scripts/closed.go
python3 -B scripts/pdf_fixture.py "$work/table.pdf"
chmod 0555 "$work/probe"
chmod 0444 "$work/table.pdf"
for mode in ordinary busy; do
  docker run --rm --name "lite-scholar-dev-$mode-$$" --read-only --network none \
    --security-opt=no-new-privileges --cap-drop=ALL --cpus=4 --memory=1g --memory-swap=1g \
    --tmpfs /data:uid=10001,gid=10001,mode=0700,size=4g -e PORT=8762 \
    --mount "type=bind,src=$work/probe,dst=/opt/lite/probe,readonly" \
    --mount "type=bind,src=$work/table.pdf,dst=/opt/lite/table.pdf,readonly" \
    --entrypoint /bin/sh "$image" -eu -c '
      printf "%s" fixture-volume-1 > /data/.volume-id
      exec /opt/lite/probe "$1"
    ' rehearsal "$mode"
done
