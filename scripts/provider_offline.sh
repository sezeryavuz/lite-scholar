#!/bin/sh
# SPDX-License-Identifier: Apache-2.0
# Compile first. Run the real fixture suite with a second, OS-level boundary.
set -eu
test "$(uname -s)" = Darwin || { echo 'Requires macOS sandbox-exec' >&2; exit 1; }
dir=$(mktemp -d)
trap 'rm -f "$dir/provider.test"; rmdir "$dir"' EXIT
GOPROXY=off go test -tags sqlite_fts5,sqlite_omit_load_extension -c -o "$dir/provider.test" ./internal/provider
profile='(version 1)(allow default)(deny network-outbound)(allow network-outbound (remote ip "localhost:*"))'
# Only the loopback fixture listener is allowed. A second loopback address
# checks the kernel denial without ever attempting an external connection.
sandbox-exec -p "$profile" python3 -B -c '
import errno, socket
if socket.socket().connect_ex(("127.0.0.2", 1)) != errno.EPERM:
    raise SystemExit("expected network denial")
'
(cd internal/provider && sandbox-exec -p "$profile" "$dir/provider.test" -test.count=1 -test.timeout=5m "$@")
