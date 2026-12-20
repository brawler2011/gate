# Problem bank and search

The catalog serves authors assembling contests. Edits through the workshop and
MCP use the same draft revision and permissions. Search reflects saved drafts
immediately. A pinned contest package stays immutable. No enrichment worker,
annotation overlay or inference provider runs in Gate.

## Plan and acceptance criteria

1. Keep a reproducible local corpus outside Git. Start with the pinned ICPC,
   Nordic, Polygon and NEERC archives in ../import-corpus. Check the original
   [ICPC archive](https://github.com/icpc/archive) and
   [regional archive index](https://icpc-contest-archive.github.io/contests/source/index.html)
   for new sources. Check redistribution terms per source. A statement, tests
   and accepted solution are useful selection criteria. Require a successful
   Gate build before treating a package as ready. Timus keeps tests private.
2. Round-trip optional tags, difficulty (100..3500 by 100) and origin
   (name, optional id and url) through gfmt, imports, draft editing and export.
   Reject unknown native IDs. Map known external aliases. Keep a single Go
   vocabulary. Record essential ideas including alternative solutions, omit
   incidental operations. External agents can fill gaps with normal edits.
3. Run the pinned PG18 ParadeDB image in development, tests and production.
   Derive searchable text on draft saves. Rank exact references first.
   Protect near-complete title matches against incidental tag words, then
   rank algorithm matches including RU/EN aliases and descendants, titles
   and statements.
   Never index solutions or tutorials. Restrict private signals before
   pagination, counts and ranking. Preserve public title lookup.
4. Share list filters across REST, MCP and the contest picker. Verify with
   task check and SQL integration tests in disposable databases.
5. Curate 100–200 reviewed tasks and bilingual queries with graded judgments.
   Measure nDCG@10, recall@10, p95 and permission leaks on the same snapshot.
   Compare lexical retrieval with and without tags. Embeddings can retrieve
   paraphrases outside the dictionary, but require a compatible encoder for
   each new query. Keep this experiment outside the default request path.

No runtime taxonomy editor, automatic deduplication or learning history.

## Local operation

**Use an isolated development stack with empty volumes and buckets.** The
repository migration runner resets the public schema and empties S3 buckets
when the schema hash changes. Never test this migration against retained data.
Both Compose configurations and DB tests use paradedb/paradedb:0.28.2-pg18.
The stock image preloads pg_search, pg_cron and pg_stat_statements.

From the repo root, with the local source archives restored, use Go, Python 3
and curl. The JSONL inventory and archives stay outside the repository.

```sh
go run ./tools/problem-bank ../import-corpus/raw/github > ../import-corpus/search-bank.jsonl
go run ./tools/problem-bank ../import-corpus/unpacked > ../import-corpus/search-neerc.jsonl
head -10 ../import-corpus/search-neerc.jsonl | python3 tools/problem-bank/seed.py ../import-corpus/unpacked ../import-corpus/sample-zips
```

The scanner requires a title, text statement, tests and a main solution.
It does not execute submitted code. Inspect the JSONL before importing.
For local API import, run the last command with a **new output directory** and
append `--organization ORG_UUID --port 8080`. It prompts for the local API key,
submits each zip to POST /api/problem-imports and reports each job as JSONL.
Repeated imports create new drafts. Review then build a selection before
testing the contest picker. No task packages or credentials belong in Git.

## Interfaces

- `gate problem tags` prints the dictionary. Use `gate problem validate DIR`,
  then the usual push. Invalid native tags and off-step ratings are errors.
- GET /api/problems accepts search, tags, exclude_tags, any_tag, difficulty_min,
  difficulty_max, missing_tags, missing_difficulty, ready_only and
  exclude_contest_ids. Repeat array keys. Request include_taxonomy for aliases
  and parents. Contest exclusions require management access to each contest.
- MCP list_problems shares the filters. get_workshop_capabilities provides
  algorithm_tags. Use get_problem_draft followed by update_problem_meta
  with expected_revision. An empty tags array clears tags, zero clears the
  rating, and an empty origin name clears the origin in PATCH-style MCP edits.
- The organization page searches all pages on submit. The contest picker
  limits candidates to ready packages and excludes the active contest.
- Public-only viewers get title matches. Members with problem read access
  can also match draft metadata and statement text. Stored search_tags includes
  ancestors. Re-save drafts if the static parent relationships change.
  Language-specific titles, origin name/ID and statement sections are copied
  on write. For PDF-only tasks use titles and tags. No OCR is performed.

## Local smoke test (2026-12-20)

The two scans returned 500 GitHub and 299 NEERC candidates, 195 with recognized
tags. For the API test we selected 84 small English or Russian packages with
at least five tests and a main solution on disk. Of those, 64 imported into
the disposable integration stack, 38 with tags. The remaining 20 needed
unavailable languages or missing package assets. For a wider language set,
use `task infra:up VARIANT=full` on an isolated stack.

The local manifest `../import-corpus/search-verified.jsonl` contains the
successful subset. Paths in it are relative to `../import-corpus`. To load
the subset into an empty local organization, replace the UUID and run once.

```sh
python3 tools/problem-bank/seed.py ../import-corpus ../import-corpus/local-import --organization ORG_UUID < ../import-corpus/search-verified.jsonl
```

We repeated 20 queries on the same packages. Requiring all terms in the
statement while keeping partial title and algorithm matches reduced results
for “ДП по деревьям” from 37 to 9, with Funfair first in both runs. “дп”,
“dp” and “динамика” each returned seven results. The sample is deliberately
biased toward tagged problems. This checks behavior, not relevance on an
independent test set. No full judge build or human review of these 64 is implied.

## Search evaluation on CREST

The [CREST snapshot](https://huggingface.co/datasets/ZaniteA/crest-codeforces-annotated-problems/tree/275d3d043be5b505789d53f20f588986c5340c4a)
yielded 8,822 unique Codeforces IDs with tags and a supported rating. We
loaded English titles, statements, references and mapped tags into a disposable
database and called ListProblems as the owner. These are search fixtures.
They have no verified judge packages. The local harness, 135 queries and
interactive results are under `../import-corpus/crest/bench` outside Git.

Short queries require all terms for BM25 hits. Three or more meaningful words
also allow partial statement matches. Among equal numbers of matching tags,
prefer explicit tags over ancestors. Exact title and source references win. A title
with trigram similarity of at least 0.6 gets priority over incidental tag
matches unless the entire query names a known tag or alias. For example,
“Graphs and Bridges in Winetr” should retrieve “Graphs and Bridges in Winter”
before tasks tagged with graphs. A query for “graphs” still prioritizes
the tag over a title such as “Graphs 2”. Weaker fuzzy title matches break
ties on short queries.

The tuning set included 28 English paraphrases and their Russian equivalents,
14 title, typo or ID lookups and 41 algorithm queries. English hits in the
first ten rose from 5 to 21. All 14 lookups succeeded. All top-ten slots for
the algorithm queries carried the requested source tags. We tuned aliases on
this set, so this measures dictionary coverage. On 12 additional problems
sampled across four rating bands, Gate found 7 by English paraphrase and 1
by Russian paraphrase. Median and p95 for a page of 50 were 192 and 291 ms
during concurrent local workloads, excluding HTTP.

Across all 40 pairs, multilingual MiniLM (first 128 tokens of title and
statement, exact cosine similarity) retrieved 20 Russian and 22 English
targets in the top ten. Gate retrieved 1 and 28 respectively. Combining both
rankings via reciprocal rank fusion (k=60, depth 50) retrieved 20 and 28
but reduced precision on multi-tag queries to 60%. Using vectors only on
empty results also retrieved 20 and 28 and preserved the tag results.
This experiment ran offline without access filtering on the vector side.
Keep inference outside Gate. Any future fallback must enforce the same
visibility and metadata filters before returning candidates.

## Title typo evaluation

On 120 English titles with one synthetic edit each, the number of target
IDs in the top ten rose from 104 to 119. On another 120 previously unused
IDs with unique titles, it rose from 106 to 118, including 115 first-place
hits. Both runs used the full 8,822-task snapshot. The 41 algorithm queries
retained their previous precision and all 14 known lookups still succeeded.
These tests cover substitutions, adjacent transpositions, duplicate letters
and deletions. They do not measure Russian typos or keyboard layout errors.

## Local encoder comparison

We ran Gate and five encoders on the same 1,000 English statements, including
the 40 targets and 960 random distractors. Each encoder used up to 128 tokens
including the title and any model-specific prompt. Cosine retrieval used no
tags. Russian and English top-ten hits out of 40 were 1/35 for Gate, 25/26
for MiniLM, 26/29 for Potion, 28/29 for multilingual E5-small, 35/39 for
EmbeddingGemma and 28/33 for Qwen3-Embedding-0.6B. The smaller candidate
pool makes these results incomparable with the full-bank measurements.

EmbeddingGemma retrieved 34/38 when fused with Gate using RRF and 33/35
when used only for empty results. Evaluate it on the full bank and real
queries before choosing a model. The offline comparison leaves inference
and model weights outside Gate.
