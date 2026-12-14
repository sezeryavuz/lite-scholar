# Save and check a local search

After [building the app](../README.md#build-from-source), sign in and choose
**New question**. Enter the words you want to match. Open **Question,
languages and screening rules** to preserve the original research question
and, if applicable, its Turkish wording. The query and the question can
differ. Use **Screening rules and uncertainty** to describe the population,
comparison, outcome, setting, eligible evidence and unresolved issues.
These notes guide a reader's decisions.

## A two-language exercise

Use a disposable library. Save the following synthetic CSL-JSON array as
`coast.json`. These three records are dedicated to the public domain under
[CC0](../LICENSES/CC0-1.0.txt). Choose **Import**, select the file and the
CSL option, enter `CC0-1.0` and confirm the permitted operations.

```json
[
  {"id":"coast-en","type":"article-journal","title":"Observatory report on a heat island","language":"en","issued":{"date-parts":[[2025,3,1]]},"author":[{"given":"River","family":"Test"}],"keyword":"heat island; urban parks"},
  {"id":"coast-tr","type":"article-journal","title":"KIYI ISI ADASI","language":"tr","author":[{"literal":"İpek Işık"}],"subject":["ısı adası"]},
  {"id":"omit","type":"article-journal","title":"Heat island model","language":"en","issued":{"date-parts":[[2025]]}}
]
```

1. Search locally for `Observatory` using BM25. Open the selected record's
   **Indexed CSL fields**. Under the question bar, add a full question and
   a Turkish version. Choose the `title` field.
2. Choose **Review selected keywords** and start the concept groups with
   `heat island`. Omit `model`. Terms in each group are alternatives,
   separated by `|`. Line breaks require another group. Once populated,
   these groups take the place of the primary search terms.
3. Open **Review glossary** and find the **Urban climate** entry for
   `heat island`. Check the intended meaning and add the Turkish variant.
   Its terms should be `"ısı adası"` in the title field. Variants are
   alternatives. The first variant's omission is local to that variant.
4. Under **Languages, dates and metadata filters**, choose publication as
   the date, `2025-02` through `2025`, English or Turkish, and `csl` as the
   source. Keep missing dates for review. Choose **Save and preview**.
   Check the saved expression, filters and recipe, then **Search this revision**.
5. Expect two matches. The Turkish title is in **Date review** because
   publication time is missing. The model record is excluded from the first
   variant. Reopen the question from **Library** to inspect the same saved
   expression. **Refresh locally** uses the saved revision. Editing the
   question and searching saves a new one.

## What gets matched

- In ranked text searches a word can match the title, abstract or body.
  The default weights are 5, 2 and 1. Unquoted words are alternatives.
  Use straight double quotes for a token phrase. A concept or an omitted
  line is already a phrase. Raw SQL and FTS syntax are never interpreted.
- For a name or subject search, select **author** or **subject** for all
  variants. These use a temporary in-memory index of permitted, indexed CSL
  fields with a 16 MiB input budget. A quoted name cannot span authors.
  To combine a title with an author, keep the title search and use the
  CSL author phrase filter. A missing field fails that filter.
- Search language controls normalization. A separate language filter
  limits records. The Turkish profile keeps the dotted and dotless letters
  distinct. Glossary and ASCII suggestions are optional and can be wrong.
  Inspect and accept only the terms you intend to keep. Check abbreviations
  in context. A keyword copied into a protocol becomes part of that private
  question. Avoid confidential or restricted terms.
- Use up to four ranked variants with a combined 32 terms, including
  omissions and metadata phrase filters. **Literal** matches the original
  text, including case. **Identifier** accepts a precise edition ID,
  `source:record` or a validated DOI. Neither expands the submitted text.
- Dates keep source precision. Timestamp bounds compare UTC instants.
  Partial dates at a boundary need review. A record with no date for the
  requested clock stays in the review queue unless explicitly excluded.
  First seen reflects this library's observation time.
- The browser posts saved revisions and previews only to the local
  [API](api.md). The [simulation](sources.md) uses its own fixed synthetic
  queries. No private protocol is included in those requests.

Run `npm test` after preparing the [browser test dependencies](maintenance.md).
The [catalog exercise](../scripts/strategy.cjs) checks the example, including
a language switch, a 320 px layout and the exact expression on reopen.

## Compare sources without contacting them

From the saved expression, choose **Compare sources**. The list starts
with broad indexes and reflects the question's lanes and languages.
English and Turkish term variants can produce multiple requests per
source. A single fixed feed has one request with local filtering.
An exact DOI proposes individual identifier lookups. Literal text, local
edition IDs and ambiguous identifiers stay in the library.

1. Expand **Mapping and limits for OpenAlex**. Compare the numbered terms
   with your local expression. Numbering starts over for each variant.
   Only the names of private fields appear. A value such as
   `(term1 OR "phrase2") AND (term3)` shows the logical grouping.
2. Compare Crossref's bibliographic field. The same three labels lose
   their operators. Keep title constraints, omissions and the precise
   date range for local screening. A year or month alone never becomes an
   exact day in this preview. Check the source clock and missing dates.
3. Check the stop reasons. A local unit ceiling cannot establish an
   upstream allowance. Each maximum assumes a single route. The request,
   byte and unit totals cover the hypothetical first pages, before retries.
4. Move sources up or down, remove them or add individual mappings. Use
   **Add Health**, **Add Computing** or **Add Research data** when those
   groups suit the question. The picker respects the selected evidence
   lanes. Review any sources listed under **Excluded sources**.
5. **Save order as new revision** stores that order in the private protocol.
   It leaves the original intact. **Search this revision** still uses the
   local index. Reopen the saved expression to see the order again. After
   editing terms, compare the new revision afresh. The source list confers
   no permission and has no link to a dispatch operation.

The [browser exercise](../scripts/options.cjs) covers keyboard focus after
reordering, narrow screens, a failed comparison, prior revisions and the
unchanged ledger. The [owner response](api.md#compare-source-mappings)
includes the symbolic operations and their current estimates.

## Understand a simulated result

Open **Original result lists** below the coverage report. Selecting a row
opens the particular edition, even if another member of its family ranked
higher. Expand **Why here?** for that edition's matched and absent fields,
the family's rank contributions, and the source fields and transformations
of its observations. A missing abstract gives no information about results
in the full text.

For discovery, the local index contains only distinct permitted candidates
in that snapshot. Its text input is bounded at 32 MiB. Exceeding this budget
leaves provider ranks visible with a gap. Each independent route contributes
`1 / (60 + best rank)` once per work family and lane. Alternative translations
cannot give the same source a second vote. Lookups and file copies have no
provider rank. A matching document can contribute to the local family rank.
Raw scores and field matches belong to the particular edition. Ties in a lane
use family ID and then edition ID. The [scientific checks](science.md)
measure retrieval. Evidence still needs a reader's judgment.
