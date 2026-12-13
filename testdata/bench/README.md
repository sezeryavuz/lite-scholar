# FieldCheck v1 and Watch EN-TR v2

Original synthetic fixtures by the LiteScholar project, dedicated under
[CC0-1.0](https://creativecommons.org/publicdomain/zero/1.0/). No collected posts,
papers or personal data. Scripts use deterministic loops, UTF-8 and UTC.
The first 20 families per topic are the core. Rows 0–39 per topic are held out
from development in Watch, with 40–59 reserved for development. The last 32
observations of FieldCheck are 12 editions and 20 deliberate repeats.
Language variants stay together. The scripted judgments are separate from
the scorer. No independent linguistic or scientific sign-off has occurred.

Reproduce with `python3 scripts/corpus.py "$scratch"` into a fresh directory.
Compare both files with SHA256SUMS. Never overwrite a holdout to fix a miss.
A new holdout and independent review are needed after tuning. The simulations
cannot predict field performance.

## RouteReplay-v1

The original discussion array uses the same topic positions as scholarly
relevance. Keep it as a regression control. The supplement adds 120 authored
roots in a separate ID space, with 10 eligible roots per topic selected by
purpose. Include accounts of measurements, comparisons and limitations.
Exclude advertising, navigation and historical asides even if their titles
repeat the terms. Both translations share the same included set. This is a
scripted test, still without independent human review.

The fixed provider order is broad index, mirror, regional index and specialist
registry. The mirror has the same originating host as the broad index. Each
page is one simulated attempt with up to six entries. The first three broad
results are seeds for one hop in three directions. This exercise uses the
original Watch scholarly families and labels. It adds previously specified
order and traversal inputs for method comparisons. No scored response comes
from a live service.

Recreate the two supplementary files into a new directory with
`python3 -B scripts/replay_cases.py "$scratch/replay"`. Compare the resulting
digests with [the manifest](SHA256SUMS). Do not replace the original files or
edit a judgment to address a failed check. A new scientific evaluation needs a
fresh, independently reviewed holdout.
