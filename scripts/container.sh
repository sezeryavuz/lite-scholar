#!/usr/bin/env bash
set -euo pipefail
image=lite-scholar-dev:candidate
# Normalize image metadata as well as the file times in the Dockerfile.
docker build --pull=false --build-arg SOURCE_DATE_EPOCH=0 --tag "$image" .
image=$(docker image inspect --format '{{.Id}}' "$image")
# Inspect all layer contents before starting the disposable service.
docker image save "$image" | python3 -B scripts/runtime_audit.py
test "$(docker image inspect --format '{{.Config.User}}' "$image")" = 10001:10001
# The volume exists only in this disposable container. No host paths or network.
docker run --name "lite-scholar-dev-smoke-$$" --rm --network none --read-only \
 --security-opt=no-new-privileges --cap-drop=ALL --memory=1g --cpus=2 \
 --tmpfs /data:uid=10001,gid=10001,mode=0700,size=3221225472 \
 --entrypoint /bin/sh "$image" -eu -c '
 test "$(id -u)" = 10001
 /opt/lite/lite-pdf check
 /opt/lite/lite-scholar example --data /data/primary > /data/gold
 id=$(/opt/lite/lite-scholar backup --data /data/primary --destination /data/backup)
 /opt/lite/lite-scholar restore --data /data/restored --source /data/backup --digest "$id"
 for n in 1 2 3; do
   /opt/lite/lite-scholar example --data /data/restored > /data/replay
   test "$(sha256sum /data/gold | cut -d " " -f1)" = "$(sha256sum /data/replay | cut -d " " -f1)"
 done
 /opt/lite/lite-scholar verify --digest aca75fb754c624d598a29141df093358bd68e079c3cd462552a49b1d855daa14 < /data/replay
 test ! -w /opt/lite
 test ! -e /opt/lite/lite-ocr
 test -s /opt/lite/licenses/pdfium.txt && test -s /opt/lite/Go-BSD-3-Clause.txt
 if command -v cc || command -v go; then exit 1; fi
 sha256sum /data/replay
 if /opt/lite/lite-scholar serve --hosted --data /data --origin https://library.example.org --volume-id invalid; then exit 1; fi
'
# Initialization must also fail with the wrong identity, an untrusted host,
# an undersized writable mount, a malformed injected port or no mount at all.
for mode in absent wrong origin small port; do
  set --
  if [ "$mode" != absent ]; then
    size=4g
    if [ "$mode" = small ]; then size=2g; fi
    set -- --tmpfs "/data:uid=10001,gid=10001,mode=0700,size=$size"
  fi
  docker run --rm --name "lite-scholar-dev-reject-$mode-$$" --network none --read-only \
    --security-opt=no-new-privileges --cap-drop=ALL --memory=1g --memory-swap=1g \
    "$@" --entrypoint /bin/sh "$image" -eu -c '
    export PORT=8762
    site=https://library.example.org
    case "$1" in
      absent) ;;
      wrong) printf "%s" different > /data/.volume-id ;;
      *) printf "%s" fixture-volume-1 > /data/.volume-id ;;
    esac
    if [ "$1" = origin ]; then site=http://library.example.org; fi
    if [ "$1" = port ]; then PORT="8762:inline"; fi
    if /opt/lite/lite-scholar example --hosted --init-hosted --data /data \
         --origin "$site" --volume-id fixture-volume-1 >/dev/null; then exit 1; fi
    test ! -e /data/library.sqlite
  ' rejection "$mode"
done
scripts/hosted.sh "$image"
