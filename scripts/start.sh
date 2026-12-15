#!/bin/sh
# SPDX-License-Identifier: Apache-2.0
# Start a private foreground service beside any older installation.
set -eu
umask 077
root=$(CDPATH='' cd -P "$(dirname "$0")/.." && pwd)
app="$root/bin/lite-scholar"
if [ ! -x "$app" ]; then
    echo "Build LiteScholar with make build before starting." >&2
    exit 1
fi
exec "$app" serve --data "${HOME:?Set a private home}/.lite-scholar-engine" --port 0 "$@"
