# LLM skill discovery pilot: Opus 5.5 vs. Haiku 5.5

The same 100 postings (seed `skillradar-llm-v1`, eval set excluded) were sent to both models with prompt v1, effort `low`, structured JSON output. Per-model reports: [Opus 5.5](llm-skill-discovery-claude-opus-5-5.md), [Haiku 5.5](llm-skill-discovery-claude-haiku-5-5.md).

## Cost

| Model | Input tokens | Output tokens | Cost (sync) | Cost per 1,000 postings (batch, est.) |
|---|---|---|---|---|
| Opus 5.5 | 259,485 | 39,122 | $1.82 | ≈ $9 |
| Haiku 5.5 | 259,485 | 32,043 | $0.04 | ≈ $0.20 |

All 200 calls returned schema-valid output (no refusals, truncations or parse failures).

## Agreement

Taxonomy skills only, Opus as the reference:

| | Value |
|---|---|
| Found by both | 577 |
| Opus only | 120 |
| Haiku only | 27 |
| Haiku recall vs. Opus | 82.8% |
| Haiku precision vs. Opus | 95.5% |
| Same requirement level | 90.5% |

Haiku's misses are mostly broad concepts (data pipelines, machine learning, code review, API design, concurrency). Opus also proposes more candidate terms outside the taxonomy (1,071 vs. 830 mentions), and its candidates are more specific.

Against the dictionary extractor (current taxonomy), 89.8% of Opus's taxonomy skills were also found by the dictionary, and 80.1% of the dictionary's skills were also found by Opus. Neither is ground truth: the dictionary over-reports broad concepts the guidelines count (open source, cloud computing, observability), and the LLM paraphrases or merges terms.

## What it changed

Reviewing the Opus candidates (≥ 2 postings) added 11 skills and a few aliases:

- Analytics: causal inference, design of experiments; "hypothesis testing" and "regression analysis" as statistics.
- ML / GenAI: vision-language models, data annotation.
- DevOps: disaster recovery.
- Practice: root cause analysis (8D, 5 Whys, failure analysis).
- Hardware / manufacturing: CNC/CAM, metrology, APQP/PPAP, data acquisition, environmental and end-of-line testing.
- Aliases: Amazon Kinesis, UDP, software/acceptance testing.

Rejected as too generic or ambiguous: debugging, backend development, APIs, databases, dashboards, benchmarking, HLS (high-level synthesis vs. HTTP Live Streaming), EVM (earned value vs. Ethereum VM), DOE as a bare acronym (usually the US Department of Energy), CAM as a bare acronym. Three aliases tried in this round were removed again after the regression check or spot checks: Ethernet as networking (in embedded postings it is an embedded protocol), "test plans" / "test procedures" as QA (they describe the work, not a skill), and "business continuity" as disaster recovery (matched non-IT site plans).

Corpus-wide after re-extraction: root cause analysis 4,776 postings, data acquisition 1,443, disaster recovery 948, environmental testing 886, CNC/CAM 847, metrology 810, APQP/PPAP 771, design of experiments 544, data annotation 486, vision-language models 427, causal inference 370. Random context samples for each were checked by hand. The gold-set regression stayed at P 99.8% / R 94.0%.

## Decision

Use Opus 5.5 for discovery: the taxonomy gaps it finds are worth the cost, and a 2,000-posting batch run is about $18. Haiku 5.5 is cheap enough to run on every new posting as a second opinion, but at 83% recall vs. Opus it should not replace the dictionary as the source of truth.
