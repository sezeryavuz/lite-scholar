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
