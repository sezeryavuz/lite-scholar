#!/bin/sh
set -eu
image=lite-scholar-dev:candidate
docker build --pull=false --tag "$image" .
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
