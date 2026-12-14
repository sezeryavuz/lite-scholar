#!/bin/sh
# SPDX-License-Identifier: Apache-2.0
set -eu
umask 077
root=$(mktemp -d "${TMPDIR:-/tmp}/lite-scholar-example.XXXXXXXX")
trap 'rm -rf "$root"' EXIT
bin=${LITE_BIN:-bin/lite-scholar}
digest=aca75fb754c624d598a29141df093358bd68e079c3cd462552a49b1d855daa14
"$bin" example --data "$root/one" > "$root/first.json"
"$bin" verify --digest "$digest" < "$root/first.json"
"$bin" example --data "$root/one" > "$root/reopened.json"
"$bin" example --data "$root/two" > "$root/independent.json"
cmp "$root/first.json" "$root/reopened.json"
cmp "$root/first.json" "$root/independent.json"
printf '\n' >> "$root/independent.json"
if "$bin" verify --digest "$digest" < "$root/independent.json" >/dev/null 2>&1; then
    echo "Modified evidence was accepted" >&2
    exit 1
fi
echo "Offline success · 2 clean installations, 1 reopen, 1 rejected alteration"
