#!/bin/sh
# Explicit cardinality means a missing dependency fails closed.
set -eu
test "$#" -eq 2
for job in "$@"; do test "$job" = success; done
