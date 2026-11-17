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

## Expansion run: 2,000 postings

Same prompt and model, Batches API, seed `skillradar-llm-v1` (the 100 pilot postings are the first 100 of the 2,000). The sample now excludes the postings of both labeled evaluation sets, tuning and held-out, so taxonomy changes drawn from it cannot bias either set. 1,899 new calls (1 refusal), 5.09M input / 0.84M output tokens, **$18.55**. Full candidate list: [llm-skill-discovery-2000-claude-opus-5-5.md](llm-skill-discovery-2000-claude-opus-5-5.md).

The 3,570 candidate terms seen in ≥ 2 postings were reviewed from the top. Many are not dictionary misses at all, only names the LLM-to-taxonomy mapper does not recognize ("Microsoft PowerPoint"), so every kept term was first run through `cmd/probe` to confirm the dictionary misses it, then checked on random contexts.

Added (19 skills): Claude, SSO / SAML, Azure DevOps, Data Governance, Anomaly Detection, Requirements Engineering, Lean / Six Sigma, FMEA, Statistical Process Control, AS9100 / ISO 9001, Manufacturing Execution Systems, Injection Molding, Additive Manufacturing, Soldering, Signal & Power Integrity, Hardware Bring-up, PCIe, Avionics, Motion Planning.

New aliases: AWS CloudFormation, Amazon ECS / AWS ECS, AWS IAM, Amazon Aurora, container orchestration (Kubernetes), agentic workflows / systems, multi-agent systems, agent orchestration, tool and function calling (AI Agents), coding agents (AI Coding Tools), RS-232/422/485 and CAN (Embedded Protocols; CAN needs a nearby skill and ignores "YOU CAN"), machining (CNC / CAM).

Rejected or removed: GDPR / CCPA (almost all hits are privacy notices at the end of postings), "data quality" and "data validation" (CRM hygiene, Excel data validation), bare TCP / DHCP (already covered), "Anthropic" alone (appears in customer lists), Transformers (also electrical transformers), Oracle alone (company or ERP), generic terms (data analysis, backend development, APIs, debugging, dashboards, automation), and a cluster of Android library terms that came from one employer's reposts.

Corpus-wide after re-extraction (postings): Claude 2,622, Avionics 2,032, Lean / Six Sigma 1,808, Data Governance 1,608, AS9100 / ISO 9001 1,236, MES 1,147, FMEA 1,127, SSO / SAML 1,086, Soldering 950, Hardware Bring-up 930, Additive Manufacturing 799, SPC 718, PCIe 646, Signal & Power Integrity 635, Requirements Engineering 577, Anomaly Detection 547, Motion Planning 507, Injection Molding 395, Azure DevOps 386.

Regression: tuning set unchanged (P 99.5%, R 94.5%). Held-out set, scored with its labeling-time taxonomy so new skills are not counted: P 95.7% → 95.8%, R 78.7% → 79.5%, F1 86.4% → **86.9%**. Since the discovery sample excludes the held-out postings, this gain is unbiased.
