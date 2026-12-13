# Local measurement notes

These numbers describe generated data and the tested revision. They say
nothing about live recall, service availability or costs incurred.

## Shelf-10k-v1

Revision `dd4161b`, 2026-12-13. The measurement host used macOS 26.0.1
arm64 on Apple M1 Pro with 16 GiB system RAM and local storage. Go 1.27.5,
cgo and FTS5, four Go scheduler threads, no race instrumentation. The host
was shared and OS file caches stayed enabled. The Ubuntu 24.04 reference
laptop with 8 GiB and four assigned CPUs remains untested.

The test creates 10,000 citations with 2 KiB abstracts, 1,000 linked
128 KiB texts and 100 saved runs of 100 results. A query returns 25 hits.
All durations below are wall time. The nearest-rank percentiles include
outliers. Cold time includes a new process, digest checks, a ledger open,
the first query and process exit. The import interval ends before creating
the saved runs. Backup and restore each use a fresh directory.

| Operation | Count | p50 | p95 | Max | Target |
|---|---:|---:|---:|---:|---|
| Clean import | 3 | 28.88 s | 31.10 s | 31.10 s | Each ≤120 s |
| Warm search | 500 | 38.96 ms | 48.05 ms | 281.46 ms | p95 ≤200 ms |
| Linked passage | 500 | 0.742 ms | 1.021 ms | 5.092 ms | p95 ≤150 ms |
| Fresh launch | 20 | 724.16 ms | 860.70 ms | 1,428.59 ms | p95 ≤1 s |
| Offline backup | 1 | 16.90 s | — | 16.90 s | Measure separately |
| Restore to verified read | 1 | 15.58 s | — | 15.58 s | ≤30 min |

Import times in execution order were 28.38, 28.88 and 31.10 seconds.
The largest completed library occupied 366,727,168 allocated bytes, below
750 MiB. The one-second disk sampler obtained 28, 28 and 31 samples. The
largest observed footprint during import was 367,128,576 bytes, below
1.25 GiB. The largest sampled transient allocation was 909,312 bytes.
These samples can miss short journal peaks. Parent process high-water RSS
was 25,804,800 bytes and the largest child high-water reading was
19,496,960 bytes. The parent was also resident during launches. These are
separate process measurements. No PDF helper or browser ran in this test.
The entire benchmark used 44.73 user and 23.93 system CPU seconds over
173.23 elapsed seconds.

Run the commands in [recovery exercises](migrations.md#fault-exercises).
The longer command below also records process resource use on macOS. Use
a new private scratch directory with at least 4 GiB free.

```sh
out=$(mktemp -d)
export GOFLAGS=-tags=sqlite_fts5,sqlite_omit_load_extension GOPROXY=off GOMAXPROCS=4
go test -c -o "$out/measure" ./internal/validation
TMPDIR="$out" LITE_SHELF=1 /usr/bin/time -l "$out/measure" -test.run '^TestShelf$' -test.v
```

## Interpretation

The 100 warm variants run five times in order. Some individual searches
exceeded the p95 threshold. Report both the tail and the maximum when
comparing builds. The tests keep source bytes, counterexamples and deletion
records intact. A timing improvement that removes integrity checks or
changes the returned results does not count.
