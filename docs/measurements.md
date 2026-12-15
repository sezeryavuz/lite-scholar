# Local measurement notes

These numbers describe generated data and the tested revision. They say
nothing about live recall, service availability or costs incurred.

## Standalone agent exercise

macOS arm64 on 2026-12-15, `a5456f0`, Go 1.27.5 without race instrumentation.
Run `python3 -B examples/engine.py` after `make build`. The foreground
launcher used a new home and a free loopback port. The client imported
three small text reports twice, searched, read one passage, exported,
revoked access, stopped the process and repeated the export after restart.

| Measurement | Observed |
|---|---|
| Service binary, separate from PDF support | 21,277,122 bytes |
| Maximum resident set of a child across the two starts | 37,715,968 bytes |
| Child user plus system CPU, cumulative after first and second stops | 0.060 s and 0.094 s |
| Library file lengths while open, including transient files | 147,743 bytes |
| Provider requests | 0 |

The [bulk intake check](../scripts/intake.py) measured 1.596 s for 10,000
records, 2.067 s of CPU across the exercise, high water 271,400,960 bytes
and 101,130,240 bytes allocated. The two workloads differ. Neither includes
a browser, network transfer or hosted memory measurement. A [restore
rehearsal](../scripts/recovery.py) with a separately built `1862b71`
predecessor took 0.107 s for verified rollback. Keep [monthly scenarios](#resource-cost-sensitivity)
separate from native process observations.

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

### Recheck after file isolation changes

At `39f8193` on 2026-12-14 UTC the same macOS arm64 host repeated the
full exercise with four scheduler threads. The library checked link counts
and opened objects relative to the original directory descriptor. The
measurement binary SHA-256 was
`ea91b8df5c6674aa030759d2e9c428b60dea2d8d3146c5924990ee90dd210931`.
Source paths and build flags can affect a test executable digest.

| Operation | Count | p50 | p95 | Max |
|---|---:|---:|---:|---:|
| Clean import | 3 | 27.52 s | 30.22 s | 30.22 s |
| Warm first 25 hits | 500 | 40.50 ms | 47.12 ms | 132.46 ms |
| Linked passage | 500 | 1.055 ms | 5.937 ms | 34.719 ms |
| Fresh process through first search | 20 | 781.47 ms | 856.62 ms | 1,449.06 ms |

Imports took 24.75, 30.22 and 27.52 seconds. The 81 one-second samples
observed up to 364,855,296 bytes during import, including up to 835,584
transient bytes. The largest completed library used 366,678,016 bytes.
Cold p95 was within one second. The maximum exceeded one second.
Passage p95 increased from the earlier run and stayed under 150 ms.
These two runs do not isolate the cause of that change.

A stopped backup took 11.052 seconds. Restore through a verified read
took 9.861 seconds with 10,000 editions and 100 saved snapshots. The full
process took 158.55 seconds, including 45.14 user and 25.18 system CPU
seconds. Peak RSS was 26,558,464 bytes in the parent and 19,365,888 bytes
in a fresh child. No browser or document helper ran here. Target hardware
and an independently witnessed run remain open.

## Interpretation

The 100 warm variants run five times in order. Some individual searches
exceeded the p95 threshold. Report both the tail and the maximum when
comparing builds. The tests keep source bytes, counterexamples and deletion
records intact. A timing improvement that removes integrity checks or
changes the returned results does not count.

## Digital document reader

Revision `1c44c22`, same native Mac. Run
`REQUIRE_PDF=1 GOFLAGS=-tags=sqlite_fts5,sqlite_omit_load_extension go test -count=1 -v ./internal/document`
after building the helper. Thirty ten-page documents vary the physical
position of one results passage and a table entry. Both page and region
checks matched 60/60. These fixtures share a layout. This is a regression
test with known positions, without independent visual adjudication.

| Operation | Count | p50 | p95 | Max | Target |
|---|---:|---:|---:|---:|---|
| Document parse | 30 | 13.39 ms | 15.13 ms | 19.75 ms | Each ≤30 s |
| Fresh reader and page render | 60 | 20.96 ms | 24.40 ms | 27.86 ms | p95 ≤5 s |

## Isolated Linux container

Revision `4e8914f`, 2026-12-13. Local Linux arm64 Docker VM on the same Mac,
four vCPUs, 1 GiB cgroup memory including the driver, swap unavailable,
one coordinator, a read-only application directory, a private bind mount,
network disabled and no capabilities. These measurements used the pinned
Debian base with cross-built arm64 executables mounted read-only. There
was insufficient Docker overlay storage for a local full image rebuild.
The [Linux CI recipe](../scripts/container.sh) builds the image on a native
amd64 runner. The local numbers below do not represent that runner or any
cloud platform. Local amd64 emulation rejected helper containment and is
unsupported.

The [driver](../scripts/rehearsal.go) samples every 10 ms, weights by actual
sample intervals and reports allocated blocks. Service RSS sums the child
and any running reader. The kernel cgroup peak also includes the harness,
filesystem cache and startup. CPU is the change in cgroup usage over the
phase. The busy admission phase starts from an empty volume and runs before
the server. It uses a synthetic clock, then closes the installation so the
coordinator can open the same ledger. Active web intervals include a final
one-second pause and shutdown. Idle service RSS after one second was
19,456,000 bytes for ordinary and 19,464,192 bytes for busy. All figures
below are bytes except elapsed time, CPU and counts.

| Phase | Seconds | Samples | CPU seconds | Mean vCPU | Mean service RSS | Peak sampled RSS | Kernel group peak |
|---|---:|---:|---:|---:|---:|---:|---:|
| Ordinary web | 1.1040 | 110 | 0.21132 | 0.19142 | 19,304,701 | 19,800,064 | 51,527,680 |
| Busy admission | 1.1279 | 113 | 0.62628 | 0.55528 | 20,121,019 | 26,816,512 | 46,112,768 |
| Busy web | 1.6147 | 161 | 0.65549 | 0.40596 | 33,425,427 | 50,176,000 | 82,870,272 |

| Phase | Mean allocated | End saved | Peak temporary | Peak diagnostics |
|---|---:|---:|---:|---:|
| Ordinary web | 8,576,409 | 8,568,832 | 0 | 8,192 |
| Busy admission | 8,408,973 | 8,630,272 | 6,029,312 | 0 |
| Busy web | 8,650,678 | 8,642,560 | 40,960 | 12,288 |

The file sampler can miss short journals and reads files in sequence. A
zero means no observed allocation during a sample. The reader alone peaked
at 12,398,592 sampled bytes during the busy web phase.

- **Ordinary.** Ten repetitions each of hits, the Results passage and its
  evidence, then a confirmed export. The client counted 36 requests including
  authentication and a denied read, 167 request-body bytes and 151,353
  response-body bytes.
- **Busy.** The ledger recorded 144 metadata starts and 37,748,736 decoded
  bytes, including 96 automated starts and 25,165,824 automated bytes.
  Two approved synthetic files totaled 3,022 bytes. The next metadata unit
  and third file were denied. Three locator or identity calls and 141
  padded JSON responses exercised real parsing. The padded route's host
  and request-target lengths totaled 5,217 bytes. The web workload also
  downloaded the approved export 30 more times, uploaded a test PDF and
  rendered five pages. Its 72 calls used 6,675 request-body bytes and
  1,298,986 response-body bytes.
- **Network interpretation.** No provider sockets were opened. These body
  counts exclude HTTP headers, TLS, readiness polling and replacement
  verification. Inbound file and metadata bytes are separate from candidate
  client egress. No billing units can be inferred directly from this trace.
- **Replacement.** Startup to authentication took 47.31 ms ordinary and
  37.22 ms busy. Shutdown request through a newly authenticated, digest-
  verified read took 55.83/51.39 ms on graceful replacement and 46.33/46.08
  ms after forced interruption, ordinary/busy. The prior session failed.
  The single-writer lock, absent or wrong mount, insecure origin, undersized
  filesystem, invalid port and healthcheck Host restrictions were exercised.
- **Offline recovery.** A stopped busy-volume copy took 63.11 ms. Restore to
  a fresh directory, integrity check and verified example took 157.05 ms.
  The original counters, 48-hour hold and zero active leases were verified.
  Each of two local snapshots occupied 253,952 bytes. A check and the
  coordinator's own bookkeeping changed six of 62 matched 4 KiB blocks,
  an estimated 24,576 bytes of exclusive prior content. This comparison
  excludes filesystem metadata and platform snapshot behavior.
- **Prior executable.** The earlier development binary `9238203` created a
  matching snapshot. The candidate opened a new restore and then rejected
  deliberate object damage. Recovery through the earlier executable and
  its intact backup reproduced the canonical example in 60.84 ms on Linux
  arm64 and about 60 ms on native macOS. Both builds read schema 1. There
  is no previously released binary. Repeat with
  `python3 -B scripts/recovery.py --previous "$verified_binary"` and a
  separately verified binary. Omitting that flag exercises one build twice.

## Resource cost sensitivity

Railway's [container rates](https://docs.railway.com/pricing/plans), checked
2026-12-13, give this 30-day approximation in USD. Use the platform's GB
units for billing. GiB and MiB above are admission limits.

```text
10 × average RAM GB + 20 × average vCPU
+ 0.15 × (average live GB + average incremental backup GB)
+ 0.05 × total outbound GB
```

[Volumes](https://docs.railway.com/volumes/reference) include filesystem
overhead. [Backups](https://docs.railway.com/volumes/backups) charge for
exclusive incremental storage. Use actual retained bytes over time when
available. The following are **assumptions** for an always-on service.
The short, accelerated tests above cannot establish month-long averages.

| Scenario | RAM GB | vCPU | Live GB | Backup GB | Egress GB | USD |
|---|---:|---:|---:|---:|---:|---:|
| 30 ordinary days | 0.25 | 0.02 | 1.00 | 1.00 | 3.00 | 3.35 |
| One busy day | 0.75 | 0.12 | 1.25 | 1.75 | 0.70 | 0.38 |
| 29 ordinary days plus one busy day | 0.2667 | 0.0233 | 1.0083 | 1.0250 | 3.60 | 3.62 |
| 30 busy days | 0.75 | 0.12 | 1.25 | 1.75 | 21.00 | 11.40 |

Run `python3 -B scripts/cost.py` or select a number of busy days with
`--busy-days 7`. The calculator uses unrounded daily weights. The Pro
subscription and its included resource usage are shared at workspace
level. No credit is deducted here. A resource estimate does not determine
an invoice or authorize a purchase. Check service meters, retention,
other workspace usage and current rates separately before any rollout.

## GitHub native image cross-check

The [PR image job](https://github.com/sezeryavuz/lite-scholar/actions/runs/49120828709)
at `4e8914f` independently exercised the Dockerfile on Linux amd64. Its
1.2751 s busy web interval reported 128 samples, 18,870,272 idle bytes,
50,380,800 peak sampled service bytes and 51,052,544 kernel cgroup peak
bytes. The graceful and forced replacements restored the digest in 19.87
and 16.51 ms respectively. This test uses ephemeral memory-backed storage
and cannot establish persistent volume durability.

## Mount loss and request lifetime

Revision `315e45b` repeated the network-isolated Linux arm64 container exercise with an updated coordinator. The executable was cross-compiled and ran on a native arm64 VM. The local exercise used a verified minimal base, read-only binaries and a fresh bind mount. The operating system and other work on the host can affect timings. This is a short synthetic trace.

| Measurement | Ordinary | Busy |
|---|---:|---:|
| Idle service RSS, bytes | 19,243,008 | 20,037,632 |
| Interval, seconds | 1.1919 | 1.7434 |
| Kernel cgroup peak, bytes | 54,784,000 | 85,495,808 |
| CPU time, seconds | 0.26045 | 0.75071 |
| Saved peak, allocated bytes | 8,568,832 | 8,724,480 |
| Transient peak in the web interval, bytes | 12,288 | 16,384 |
| Calls and response body bytes | 36 / 187,152 | 72 / 1,334,786 |
| Replacement to verified digest, ms | 54.14 | 52.44 |
| Forced interruption to verified digest, ms | 74.12 | 51.43 |

The preceding busy-day simulation took 4.8288 s and 1.79178 CPU seconds. Transient storage peaked at 5,439,488 bytes. The shared ledger reached 144 metadata attempts and 36 MiB, including 96 automated starts and 24 MiB, and two confirmed files totaling 3,022 bytes. The figures do not include any real provider, proxy or billing traffic.

Both running processes stopped serving data and failed readiness after an intentional marker change. Only liveness remained available. A verified restart recovered the digest. A stopped busy backup occupied 319,488 bytes and took 98.73 ms. Restore, integrity and hash verification took 665.12 ms. Three replays under UTC, America/Chicago and Europe/Istanbul agreed. A corrupted disposable copy failed integrity. Restoring the earlier executable's matching backup and verifying the result took 98.80 ms. These timings exclude incident detection and operator actions.

## Credential and image checks

The local Linux arm64 VM repeated both isolated volume traces at `1c6663f` with a session-only synthetic binding. Two previews needed no provider attempt. The old handle was unusable after replacement. The file scan looked for the test canary, including in saved application state. Logs, memory dumps, proxies and storage outside this controlled exercise still need operator review.

| Measurement | Ordinary | Busy |
|---|---:|---:|
| Idle service RSS, bytes | 19,382,272 | 19,537,920 |
| Web interval, seconds | 1.1020 | 1.6352 |
| Samples | 110 | 163 |
| Kernel cgroup peak, bytes | 54,345,728 | 102,477,824 |
| Peak helper RSS, bytes | 0 | 12,394,496 |
| Cgroup CPU time, seconds | 0.18887 | 0.66360 |
| Saved peak, allocated bytes | 8,568,832 | 8,761,344 |
| Sampled transient peak, bytes | 0 | 8,192 |
| Calls and response body bytes | 36 / 187,152 | 72 / 1,334,786 |
| Replacement to verified digest, ms | 78.81 | 50.63 |
| Forced interruption to verified digest, ms | 48.69 | 50.12 |

The separate busy-day intake used 1.4264 s wall time, 1.01734 CPU seconds and up to 1,048,576 transient bytes. It reached 144 metadata starts and 36 MiB, including 96 automated starts and 24 MiB. Two confirmed file transfers totaled 3,022 bytes. Synthetic traffic stayed in the test harness. A zero transient sample may miss short-lived files.

Stopped backup occupied 319,488 bytes and took 59.79 ms. Restore through digest verification took 139.95 ms. Three time zones agreed. One deliberately damaged copy failed verification. The previous binary and its matching backup recovered the same example file in 57.49 ms.

At `a985772` the [PR package job](https://github.com/sezeryavuz/lite-scholar/actions/runs/49135892541) also scanned the actual Linux amd64 image layers. Its ephemeral busy run recorded 19,304,448 idle service bytes, 57,782,272 kernel peak bytes, 0.42452 CPU seconds and 72 web calls in 1.2875 s. The two recoveries took 19.84 and 17.65 ms. Memory-backed storage and different hardware make these separate observations.

## Cited reading aid

On the macOS arm64 host at `b5c219d`, a compiled test executable took 1.92 s wall time and 0.34 CPU seconds including fixture creation. Maximum resident memory was 18,366,464 bytes. Across 60 cases, median compilation of the inspected statements took 0.276 ms, p95 0.520 ms and maximum 0.718 ms. These short fixtures exercise deterministic links and abstention. They do not measure understanding or clinical or scientific accuracy.

```sh
work=$(mktemp -d)
go test -tags sqlite_fts5,sqlite_omit_load_extension -c -o "$work/citations" ./internal/library
/usr/bin/time -l "$work/citations" -test.v -test.run '^TestSixtyBriefs$'
```

## Restricted sessions and packaged replay

On macOS arm64 at `61b9703` five reader clients and one writer ran for 600.11 seconds on loopback. The compiled test, including setup, used 600.51 s wall time, 4.41 CPU seconds and 25,083,904 bytes maximum RSS. Times include the clients.

| HTTP operation | Count | Median ms | p95 ms | Maximum ms |
|---|---:|---:|---:|---:|
| Read snapshot | 3,000 | 2.31 | 7.01 | 40.08 |
| Write blinded decision | 300 | 6.95 | 17.57 | 40.88 |

```sh
work=$(mktemp -d)
go test -tags sqlite_fts5,sqlite_omit_load_extension -c -o "$work/lab" ./internal/server
LITE_LAB=1 /usr/bin/time -l "$work/lab" -test.v -test.run '^TestTenMinuteHTTP$' -test.timeout 12m
```

The [Linux amd64 package check at 9bff115](https://github.com/sezeryavuz/lite-scholar/actions/runs/49141142270) exercised a disposable memory-backed mount without external networking. Ordinary web activity consumed 0.11708 CPU seconds in 1.0381 s, with 20,025,344 bytes idle RSS and 26,238,976 bytes kernel cgroup peak. The busy web interval took 0.46637 CPU seconds in 1.3131 s. Idle RSS was 19,369,984 bytes. The cgroup reached 58,576,896 bytes including a helper peaking separately at 14,184,448 RSS bytes. The saved allocation reached 8,708,096 bytes. The separate synthetic intake used 0.76548 CPU seconds and reached the full metadata and file attempt budgets. The two busy replacements recovered the digest in 21.78 and 18.16 ms. These short checks cannot measure a hosted month.

## Matched reader and coordinator at 82962d3

Both [branch](https://github.com/sezeryavuz/lite-scholar/actions/runs/49147393511)
and [pull request](https://github.com/sezeryavuz/lite-scholar/actions/runs/49147398698)
package jobs used native Linux amd64. The local Linux arm64 VM used the
matching reader and a persistent disposable directory. Mount and cache
differences preclude a direct hardware comparison. The web intervals exclude
the separate accelerated synthetic intake. CPU is the cgroup time during
the interval. Peak includes helpers and pages charged to the cgroup.

| Exercise | Idle RSS bytes | Mean cgroup bytes | Kernel peak bytes | CPU s | Graceful / abrupt replacement to digest, ms |
|---|---:|---:|---:|---:|---:|
| Linux amd64 branch · ordinary | 19,566,592 | 24,406,010 | 25,526,272 | 0.10266 | 18.65 / 17.17 |
| Linux amd64 branch · busy | 19,738,624 | 40,949,323 | 52,846,592 | 0.47943 | 19.34 / 17.51 |
| Linux amd64 PR · ordinary | 19,578,880 | 24,843,196 | 26,226,688 | 0.10349 | 18.44 / 17.55 |
| Linux amd64 PR · busy | 19,505,152 | 46,027,480 | 58,302,464 | 0.48605 | 20.08 / 17.32 |
| Linux arm64 VM · ordinary | 18,268,160 | 47,908,451 | 48,480,256 | 0.21154 | 49.98 / 46.69 |
| Linux arm64 VM · busy | 19,017,728 | 72,447,972 | 86,048,768 | 0.65017 | 54.82 / 47.19 |

In the VM the two runs returned 187,306 and 1,334,940 response-body bytes
in 36 and 72 calls. The busy run reached 8,761,344 saved bytes, 45,056
temporary bytes and 12,288 diagnostic bytes. The stopped backup took
79.03 ms. Recovery to the verified example took 179.65 ms. Rollback to
the earlier matched pair took 61.87 ms. These are isolated short traces.
They do not measure live network use, a production restore or monthly cost.

## Repeated volume exercise at f40a710

On 2026-12-14 UTC, three fresh installations per workload used the [isolated
Linux arm64 VM method](#isolated-linux-container), four vCPUs, a 1 GiB
memory ceiling, no external network and the pinned Debian base. The
cross-compiled coordinator and test driver used Go 1.27.5, external
linking and stripped debug data. The mounted helper passed 11 reader
and isolation tests. Keep these figures separate from native Linux amd64
image builds.

The [driver](../scripts/rehearsal.go) samples every 10 ms. Each row
gives the range across the three traces. Means weight the intervals
between samples, in bytes. Service memory includes running readers.
Cgroup totals also include the driver and filesystem cache.

| Phase | Seconds | Samples | CPU seconds | Mean vCPU |
|---|---:|---:|---:|---:|
| Ordinary web | 1.1500–1.2850 | 114–122 | 0.21446–0.33156 | 0.18649–0.25803 |
| Busy intake | 1.6958–2.7946 | 168–257 | 1.10575–1.67769 | 0.60034–0.67291 |
| Busy web | 1.8096–2.5781 | 180–245 | 0.81717–1.22527 | 0.45157–0.48607 |

| Phase | Mean service RSS | Mean cgroup | Kernel group peak | Mean allocated files |
|---|---:|---:|---:|---:|
| Ordinary web | 34,204,525–35,111,381 | 75,307,290–79,476,433 | 83,021,824–85,692,416 | 8,575,328–8,576,344 |
| Busy intake | 32,853,085–34,399,476 | 60,485,200–63,918,839 | 73,093,120–78,254,080 | 8,303,190–8,405,203 |
| Busy web | 44,863,350–48,198,288 | 96,488,066–102,815,915 | 118,157,312–120,209,408 | 8,737,287–8,764,593 |

After a one-second idle interval, coordinator RSS ranged from 33,796,096
to 35,991,552 bytes. Peak sampled service RSS was 69,218,304 bytes, with
a separate reader maximum of 12,410,880. Saved files reached 8,757,248,
transient files 8,257,536 during intake and diagnostics 12,288 bytes.

Each simulated busy intake spent 144 starts and 36 MiB, including 96
automated starts and 24 MiB. The two permitted files totaled 3,863 bytes.
The ordinary and busy simulated browser workloads received 198,425 and 1,346,061
response-body bytes in 36 and 72 requests. Their requests contained
167 and 6,675 body bytes. These are loopback counts. Remote egress was
disabled. They exclude headers, TLS and platform overhead.

Graceful replacement through authenticated digest verification took
66.79–133.69 ms. Abrupt replacement took 50.15–114.08 ms. A wrong or absent
mount, insecure origin, insufficient capacity and invalid port all prevented
startup. Replacing the marker during a run denied readiness and study access.
The first busy trace used two stopped backups of 327,680 bytes each.
The first took 143.96 ms. After a local check, six of 80 corresponding
4 KiB blocks differed. This estimates 24,576 bytes of exclusive old
content using [file and offset comparison](../scripts/recovery.py).
Restore through a verified export took 329.70 ms
and three time zones agreed. Deliberate corruption failed integrity checks.
The earlier development build `92c8e5e` and its own backup reproduced the
example digest in 98.67 ms.

The [price sensitivity](#resource-cost-sensitivity) still uses monthly
assumptions. Rechecking the published container rates on 2026-12-14 UTC
left the illustrative totals unchanged. These short traces do not measure
billing, retained incremental backups or total workspace usage.

## From archive to highlighted text

The unsigned macOS arm64 candidate at `8069bc7` was built with Go 1.27.5,
four scheduler threads, Apple Clang 17.0.0 and the pinned reader. The
archive SHA-256 was
`631cf431fbbcd97471c59a79ce330f0e3810a9eae52f151b993d13e6bde4a605`.
Its 15,091,614 compressed bytes unpacked to 27,798,093 member bytes,
including a 19,478,002-byte coordinator. Both size limits passed
(250 MiB for the package and 60 MiB for the core).

Twenty runs on the same shared M1 Pro as the Shelf tests used fresh
directories, processes and browser profiles. Node 22.23.1 drove Chrome
158.0.8127.108 via Playwright 1.66.0. The timed interval starts after the
archive digest check, with the bytes in memory. It includes unpacking,
creating a library, opening the synthetic study, one-time login and
checking the highlighted text, locator, partial coverage and both hashes
in the keyboard-opened disclosure. OS and executable caches stayed enabled.
The harness blocked off-origin page requests and required zero attempts.
This measures the application session. It cannot account for independent
network activity by a browser installation or its updater.

| Metric | p50 | p95 | Maximum |
|---|---:|---:|---:|
| Unpack, ms | 76.96 | 137.79 | 156.41 |
| To local code, ms | 535.71 | 737.84 | 753.40 |
| To checked passage, ms | 1,722.37 | 2,017.39 | 2,722.60 |
| Coordinator CPU, ms | 66.64 | 71.77 | 73.09 |
| Coordinator OS high water, bytes | 35,323,904 | 38,191,104 | 38,420,480 |
| Idle coordinator tree, bytes | 23,625,728 | 37,634,048 | 38,191,104 |
| Browser tree, bytes | 714,063,872 | 720,355,328 | 725,155,840 |
| Saved files, allocated bytes | 176,128 | 176,128 | 176,128 |

All 20 launches met the 90-second passage target and the 100 MiB idle
and 512 MiB peak application limits. The OS reported process high water
at exit. No reader child was needed. The one-second sampler took 73
measurements across the 20 runs, including three after each highlight.
The table reports the distribution of per-launch maxima. Summing browser
process RSS can count shared pages repeatedly. Sampling can miss short
peaks. Browser figures exclude the Node driver. CPU includes shutdown.

With the [development tools](maintenance.md#implement-a-change) installed,
use a trusted clean checkout and a new private output directory. The
digest check detects changed bytes after the local build. It cannot
authenticate the builder. Never run these commands on an unreviewed archive.

```sh
scratch=$(mktemp -d)
python3 -B scripts/candidate.py --observe --out "$scratch/native"
read -r digest archive < "$scratch/native/SHA256SUMS"
python3 -B scripts/observe.py "$scratch/native/$archive" "$digest" --trials 20
```

The first command with `--observe` includes a single launch. The longer
exercise starts separately. The harness also rejects seven malformed
member sets. A changed archive digest was rejected before extraction.
The native workflow asks for one launch per target. Record the job and
commit separately when checking different machines.

## Paced discovery on loopback

At `3a521ea` the compiled arm64 provider test on the shared M1 Pro used
Go 1.27.5, four scheduler threads and no race instrumentation. Its SHA-256 was
`79ca977ba4d692e8486248f828a5fe10ba792ceaad946b4985a6c3000be00dda`.
Each trial opened a separate installation. A local HTTP peer waited
200 ms per response. Only single-use handles went to the peer. The client
pinned its loopback listener, used no proxy and followed no redirects.
The authoring fixture, peer and tested code ran in one process. The policy
date started at 2026-12-10 UTC and advanced with real elapsed time.

| Healthy trials, n = 30 | p50 | p95 | Max | Target |
|---|---:|---:|---:|---|
| First successful page | 207.61 ms | 219.95 ms | 232.72 ms | p95 ≤3 s |
| Frozen snapshot | 19.640 s | 19.762 s | 19.777 s | p95 ≤30 s |
| Local work after final page | 26.21 ms | 81.58 ms | 123.93 ms | Each ≤2 s |

Page time ends at the broker receipt after parsing. Snapshot time includes
finalization. Each healthy run returned 111 hits with 20 metadata starts,
215,308 decoded metadata bytes and one separately confirmed 1,365-byte
JATS file. The synthetic Crossref page includes 48 long abstract controls.
The 30 healthy runs accounted for 600 metadata starts and 6,459,240
metadata bytes. The same healthy exercise on a virtual clock returned
200 ms to the first page and 19.4 seconds to the snapshot.

| Fault injected once | 429s | Metadata starts | Metadata bytes | Retained hits | Snapshot |
|---|---:|---:|---:|---:|---:|
| Crossref second page | 1 | 19 | 214,966 | 110 | 18.718 s |
| Both community routes | 2 | 16 | 206,725 | 57 | 12.413 s |
| OpenAlex, TRT and archive location | 3 | 18 | 208,869 | 109 | 16.582 s |

All three reported partial coverage and retained the separate JATS transfer.
Across the 33 installations, 686 responses matched 653 metadata debits
(7,089,800 bytes) and 33 file debits (45,045 bytes). The test checked the
60-second deadline in each case. The complete test process took 638.40 s
wall and 6.638 CPU seconds. At one-second intervals the 638 RSS samples
had p50 34,930,688 bytes, p95 46,727,168 and maximum 48,398,336. The OS
high-water reading agreed, below the 640 MiB metadata ceiling. No
browser or PDF helper ran. These are local transport costs. Live
availability, DNS, TLS, upstream latency and actual page sizes remain
unmeasured.

```sh
work=$(mktemp -d)
export GOFLAGS=-tags=sqlite_fts5,sqlite_omit_load_extension GOPROXY=off GOMAXPROCS=4
go test -c -o "$work/peer" ./internal/provider
LITE_LOOPBACK=1 LITE_TRACE_CLOCK=1 "$work/peer" -test.v -test.timeout 16m -test.run '^TestTimedLoopback$'
LITE_TIMING=1 "$work/peer" -test.v -test.run '^TestThirtyTimedTrials$'
```

Keep traces in a private test directory. The optional clock trace records
route type, ordinal page, entry and completion offsets, status, starts
and bytes, without provider query parameters.

## Five readers and a writer

Revision `8069bc7` on the shared macOS arm64 host, Go 1.27.5 and
four scheduler threads. Two ten-minute exercises ran in separate temporary
libraries while the transport exercise was active. They used the small
synthetic example. The HTTP test issued requests at fixed intervals. The
library test paused one second after each search and two after each
decision. Time spent in calls reduced its total search count.

| Operation | Count | p50 ms | p95 ms | Max ms | p95 limit ms |
|---|---:|---:|---:|---:|---:|
| Local ranked search | 2,995 | 0.482 | 3.138 | 41.631 | 500 |
| Local review commit | 300 | 1.306 | 9.191 | 52.594 | 1,000 |
| HTTP snapshot read | 3,000 | 3.127 | 13.117 | 124.111 | 500 |
| HTTP blinded review | 300 | 9.507 | 33.069 | 121.202 | 1,000 |

The ranked search process took 601.64 wall and 1.48 CPU seconds.
Its OS high water was 15,319,040 bytes. Across 601 one-second readings,
RSS p50/p95/max were 10,108,928 / 12,992,512 / 15,171,584 bytes.
The HTTP process, including six clients, took 600.50 wall and 5.10 CPU
seconds. Its OS high water was 39,108,608 bytes. Across 600 readings,
RSS p50/p95/max were 32,030,720 / 34,373,632 / 39,108,608 bytes.
No browser or helper ran. Both are below the 1 GiB metadata limit.
The lab clients could read only their granted snapshot or record
assigned judgments. The library test queried the local index directly.

```sh
export GOFLAGS=-tags=sqlite_fts5,sqlite_omit_load_extension GOPROXY=off GOMAXPROCS=4
LITE_MIXED=1 go test -count=1 -timeout 12m -v -run '^TestMixed$' ./internal/validation
LITE_LAB=1 go test -count=1 -timeout 12m -v -run '^TestTenMinuteHTTP$' ./internal/server
```

The measured binaries were built with `go test -c`. SHA-256 for the library
test was `3394e314dff165989c200df1ea5a6e423aeb67f762dd167d07186efb8f3475d3`.
For HTTP it was
`4fa7dc41b73381cfc6e3aa98825e6c5fad76b85c3dc91a6d9e62f0c93a72826a`.

## Import through the API

At `536df77` three new local processes on the shared M1 Pro imported
10,000 synthetic CSL records each. The coordinator used four scheduler
threads and a 384 MiB Go memory target. The executable SHA-256 was
`231860353f4a88b6ca4bbd7ed7e04266cc124437feb10cf2c65e7754331cb14e`.
Each abstract was 2,048 bytes. Each file contained 21,357,796 bytes
with SHA-256
`4256a168a9499ba144f4c829f12e0f5d73a0781f3c017993d1a88d4a0cffd593`.

| Trial | Import s | Chunked retry ms | Process CPU s | OS high water, bytes | Saved bytes |
|---|---:|---:|---:|---:|---:|
| 1 | 1.437 | 55 | 2.008 | 270,254,080 | 101,728,256 |
| 2 | 1.540 | 46 | 1.994 | 280,166,400 | 101,023,744 |
| 3 | 1.402 | 48 | 1.938 | 278,085,632 | 100,716,544 |

Median import was 1.437 s. With three trials the nearest-rank p95
equals the 1.540 s maximum. Each process rejected a batch over the row
limit and a dense nested record after a valid first record. It accepted
the full batch once, replayed reordered form parts and rejected a changed
file under the same key. Ranked queries found both end markers and none
of the rejected ones. CPU and final allocated bytes include the extra
operations. Four one-second samples across all trials missed some peaks.
Peak memory uses the OS exit reading, below 512 MiB in all three runs.
No browser, external connection or file helper was needed.

After `make build`, run `python3 -B scripts/intake.py --trials 3`. This
measures HTTP ingestion. The [Shelf](#shelf-10k-v1) workload also builds
a collection of linked texts and saved searches.

## Recovery with a charged ledger

At `16615ba` on 2026-12-14 UTC, six new `hosted-small/1` installations
used the [Linux arm64 VM setup](#isolated-linux-container) with a
cross-compiled Go 1.27.5 coordinator and test driver, four vCPUs, 1 GiB
total memory and external networking denied. The pinned Debian base ran
stripped, separately mounted executables. This was a shared measurement
host. Reader tests and startup rejection cases overlapped the first traces.
The native amd64 CI job builds and exercises the Dockerfile separately.

### Inputs and sampling

| Input | SHA-256 |
|---|---|
| Coordinator | `d107beac597893cd3e66ce7b46e89677e5ae0c6ebe0dd7aaa86466ad89732361` |
| Reader | `fd99207e61746e5825cf7ac9412c33d7ab82bcc293c239058fb96edb71333b95` |
| Driver | `1aa2f8fc85e276eddcf2bd492c17385870d77e7107260d40eb6ff573d110fecc` |
| Synthetic PDF | `297bd410956022eb058a090a7e79df688e5d7f128cd75c118f00ad45e66a706d` |

Each range spans three complete trials. The [driver](../scripts/rehearsal.go)
weights samples by elapsed time, with a 10 ms target interval. Cgroup CPU
includes the test process. RSS covers the running service and observed
children, or the operator process and its CLI children in the last two
rows. The file measurement sums allocated blocks in the whole test volume.
An instantaneous peak may fall between samples.

| Phase | Seconds | Samples | CPU seconds | Mean vCPU |
|---|---:|---:|---:|---:|
| Ordinary web | 1.1273–1.2510 | 111–125 | 0.21322–0.26174 | 0.18915–0.20922 |
| Busy intake | 1.6223–2.4696 | 161–241 | 1.06972–1.45254 | 0.58816–0.65936 |
| Busy web | 1.7266–1.8587 | 172–185 | 0.66071–0.81157 | 0.38112–0.43663 |
| Recovery after ordinary web | 0.4933–0.5482 | 49–54 | 0.39401–0.41983 | 0.76590–0.79868 |
| Recovery after busy web | 0.6737–0.8214 | 55–62 | 0.48095–0.56353 | 0.68604–0.71389 |

| Phase | Mean RSS bytes | Mean cgroup bytes | Mean allocated bytes |
|---|---:|---:|---:|
| Ordinary web | 38,224,421–41,028,343 | 68,235,579–82,556,726 | 8,575,729–8,576,317 |
| Busy intake | 33,127,594–35,286,895 | 60,083,791–65,682,928 | 8,447,598–8,550,607 |
| Busy web | 53,283,778–56,527,176 | 107,716,644–111,467,834 | 8,739,780–8,768,328 |
| Recovery after ordinary web | 56,403,291–60,117,566 | 84,574,972–85,917,117 | 20,906,878–21,167,763 |
| Recovery after busy web | 58,679,076–60,576,093 | 88,772,912–91,423,111 | 20,978,505–21,281,574 |

Idle coordinator RSS after one second was 30,052,352–44,769,280 bytes.
The largest sampled combined service RSS was 82,145,280 bytes with a
reader peak of 14,491,648. The largest kernel cgroup high water, including
the driver and filesystem cache, was 140,095,488 bytes. The maximum saved
allocation during web traffic was 8,761,344 bytes, with 12,288 bytes
of diagnostics. Temporary files reached 7,733,248 bytes during intake.
The staged recovery copies raised the saved allocation peak to 26,845,184
bytes and temporary bytes to 8,060,928.

Ordinary and busy loopback clients sent 167 and 6,675 request-body bytes
and received 198,425 and 1,346,061 response-body bytes in 36 and 72 calls.
The exercise excludes transport overhead. Each simulated busy intake charged
144 metadata requests and 37,748,736 bytes. Of these, 96 and 25,165,824 bytes
were automatic. Two confirmed fixtures contributed 3,863 file bytes. The
141 padded metadata calls accounted for 5,217 bytes of host and request
target strings. No traffic reached a provider.

### Stopped copies and downtime

After stopping the coordinator the [offline check](../scripts/closed.go)
made a byte-checked working copy of the generated databases and objects
in private test scratch on the same mount. It performed two stopped
backups around an integrity check. Applying the first inventory digest
to the second snapshot failed without a partial destination. A correct
restore reproduced the example hash and preserved the profile, operator
limits and same-window provider and total counters. The previous export
grants had expired. A provider reservation during the 48-hour hold failed
without a debit. This exercise cannot verify separate media or encryption.

| Workload | First backup | Restore to verified hash | Older blocks changed | Weighted prior-only bytes |
|---|---:|---:|---:|---:|
| Ordinary | 46.4–73.0 ms | 167.9–194.1 ms | 6 of 44 | 16,135–16,679 |
| Busy | 70.1–77.5 ms | 219.8–277.6 ms | 6 of 80 | 15,667–16,246 |

The block comparison treats each changed 4 KiB range in an older file as
exclusive after completion of the second copy. The same path and offset
must match. The estimated 24,576 prior-only bytes existed for 0.3007–0.3306 s
in the ordinary trials and 0.3830–0.4594 s in the busy trials. The weighting
window ran from the first backup request through the last privacy check,
0.4430–0.4995 s and 0.6007–0.6950 s respectively. This approximates just the
incremental part in that short window. The test holds full physical copies.
Use the [monthly scenarios](#resource-cost-sensitivity) for planning and
measure actual platform retention separately.

Graceful replacement through authenticated verification took 51.63–81.44 ms,
abrupt replacement 60.76–62.32 ms. All five invalid startup configurations
were refused. Eleven top-level reader and containment cases passed.
A separate rollback exercise on the first busy copy checked three time
zones, a corrupted object and the earlier `92c8e5e` binary with its own
snapshot. It reached the expected digest in 117.63 ms after the rollback
request. This was a development build pair. Release recovery remains open.

## Usage continuity after recovery

On 2026-12-14 UTC at `d366b0a`, the [offline driver](../scripts/rehearsal.go)
and [stopped-copy checks](../scripts/closed.go) ran once per mode in the
Linux arm64 Docker VM. Go 1.27.5 and Zig 0.17.1 cross-built the service,
driver and native helper on macOS arm64. Read-only executables ran on
the pinned Debian base with UID 10001, network disabled, four vCPUs,
1 GiB group memory, no swap and a 4 GiB temporary data mount. The
[measurement method](#inputs-and-sampling) includes the driver and cache
in the cgroup. This is a short local simulation with synthetic data.
The native amd64 Dockerfile has a separate CI check.

| Phase | Duration | Mean vCPU | Peak sampled service or driver RSS | Group high water | Max saved bytes |
|---|---:|---:|---:|---:|---:|
| Ordinary web | 1.0471 s | 0.18002 | 41,140,224 | 92,381,184 | 8,568,832 |
| Busy intake | 0.8945 s | 1.12204 | 40,804,352 | 76,120,064 | 8,712,192 |
| Busy web | 1.4912 s | 0.46873 | 90,038,272 | 139,546,624 | 8,724,480 |
| Stopped recovery after busy web | 0.2711 s | 1.06616 | 71,311,360 | 139,546,624 | 26,841,088 |

Idle service RSS was 38,354,944–40,419,328 bytes. The helper reached
12,394,496 bytes. Busy intake sampled up to 3,018,752 temporary bytes.
Web responses totaled 198,414 and 1,346,050 bytes across 36 and 72 loopback
calls. Startup through authenticated access took 43.2 and 47.2 ms.
Replacement through the expected digest took 42.3–49.7 ms across both
restart modes. Restore through verified replay took 92.5 and 88.8 ms.
A wrong inventory digest was rejected. The busy copy retained all 144
attempts, 37,748,736 metadata bytes and two file charges, including the
96 automatic attempts and 25,165,824 automatic bytes within the metadata
total. A new reservation during the hold was refused without a debit.
The volume change blocked readiness and reads. The temporary volume
cannot demonstrate external backup durability.

| Cross-built input | SHA-256 |
|---|---|
| Coordinator | `1438117ba258b1e97fd97478ae83a5d5ba77f44279e77847ae52a188691e6c4a` |
| Reader | `29f699cbe3d76efcefbe73a248f03fe37312a6f50928427cbb1f019084a3308d` |
| Driver | `d28716240a6a6a61667328d7132711b842e6d756e232c906535948294f30169f` |

The [Railway rates](https://docs.railway.com/pricing/plans) checked again
on 2026-12-14 UTC match the [monthly scenarios](#resource-cost-sensitivity).
A sustained busy month would exceed a provisional USD 6 share by USD 5.40.
Measure combined workspace use and backup retention before making a budget
decision. No service or included credits were used for this estimate.

## Unattended replacement and macOS comparison

At `bfa4c5d4bb286f55bbcd63c510fb7b08e43b1c54`, 2026-12-14 UTC, an
isolated Linux arm64 container on a local macOS arm64 VM used a cross-built
coordinator and test driver with the previously checked arm64 helper,
pinned Debian runtime, no external network, 4 CPU limit, 1 GiB combined
memory limit and 4 GiB temporary data mount. This substitutes for a local
image rebuild that ran out of VM disk. The [Linux amd64 package job](https://github.com/sezeryavuz/lite-scholar/actions/runs/49222946134/job/151428559748)
built and exercised the Dockerfile independently. Neither is a deployment.

| Synthetic trace | Idle RSS B | Peak service RSS B | Peak cgroup B | CPU seconds / elapsed seconds | Mean vCPU |
|---|---:|---:|---:|---:|---:|
| Ordinary | 42,762,240 | 43,130,880 | 93,470,720 | 0.19547 / 1.0456 | 0.187 |
| Busy | 39,006,208 | 81,018,880 | 137,560,064 | 0.56287 / 1.3956 | 0.403 |

Peak helper RSS was 12,431,360 B. The busy saved footprint was 8,724,480 B,
the largest recovery footprint 26,841,088 B and sampled temporary space
24,576 B. Normal and interrupted replacements took 43.95–51.08 ms.
Owner signature login, denial of reuse, wrong-volume refusal and restoration
of the study and exhausted budgets passed. No live egress was measured.
Use the [monthly assumptions](#resource-cost-sensitivity) separately from
these accelerated CPU samples.

For the same revision, compare the [branch](https://github.com/sezeryavuz/lite-scholar/actions/runs/49222946134/job/151428559225)
and [pull request](https://github.com/sezeryavuz/lite-scholar/actions/runs/49222950358/job/151428571890)
native macOS logs. Both CI jobs produced the same file set. Local builds
used the same Go 1.27.5 and reported Apple Clang 17.0.0. Run
`python3 -B scripts/candidate.py --out "$out/build"` in a clean standalone
checkout with a new private output directory. For the controlled local
comparison at this revision set `MACOSX_DEPLOYMENT_TARGET=15.0` on the second
build and use another empty output directory.

| Build | Minimum / SDK | SHA-256 of native file set | Main executable text SHA-256 prefix |
|---|---|---|---|
| macOS CI, twice | 15.0 / 15.5 | `76cec20294170d34e2c0edc7aebdac1b70ca13b623f7c0c587344144c638d302` | `c3985949a55146e5` |
| Local default | 26.0 / 26.0 | `6728be6cdae40257986ecfc9a9e406e70264f707c7910e08c2f81b1153aa5403` | `baff18723189ffa9` |
| Local explicit target | 15.0 / 26.0 | `7f8c00a6475089a55a160b9d0e11a16dfba3848ca90a87c78aad17c616a98fcc` | `9016e549d8e2371d` |

The PDFium library, helper text section and remaining non-executable inputs
matched across all three. The helper file differed, including its Mach-O
build metadata. The coordinator code section also differed. The SDK and
native link environment remain uncontrolled variables. Matching just the
minimum target did not recover identical bytes. Candidate builds now
enforce a 15.0 minimum for both locally compiled executables. Retain full
digests and compare independent builds on matched SDKs and toolchains
before claiming cross-host reproducibility. Do not normalize away a
difference or sign either file set on this evidence alone.

### Isolating the macOS build cache

At `e37f8e3` both macOS CI jobs used Xcode 26.0.1 (17A400), SDK 26.0
and a minimum target of 15.0. The PDFium library, helper and notice files
matched the workstation. The coordinator still differed. On the same
workstation a cache populated by a regular build produced linker warnings
about objects compiled for 26.0. Changing only the final link target can
leave incompatible object code in a candidate.

| Build at this revision | SHA-256 of native file set |
|---|---|
| CI, both jobs | `ea102cbdb8ef6f9621407dcdceccf695a78fbb555294edb018edb281e8f0d2e9` |
| Workstation with prior cache | `55ebb402ccb47db2a3ebf74d9ec7a9cbefcec55334a16847c5718ea4a8a683c8` |
| Workstation with two independent empty caches | `fe38080a3a85f8a61acb92ab68a1523e39fc0dbe74ccbd810dc0263b7a8d4eda` |

Both clean-cache archives matched byte for byte. Candidate builds now use
a fresh macOS Go build cache for every invocation and let the selected Xcode
resolve its SDK. Run the candidate command twice with distinct output
directories and compare the two archives with `cmp`. Compare file sets and
code sections with CI as a separate check. Retain independent rebuild and
signing review before distribution.
