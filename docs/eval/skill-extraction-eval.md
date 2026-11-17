# Skill extraction evaluation

Generated 2026-11-16. Taxonomy `70bc9b2df9aa` (364 skills).

Gold set: **49 postings** labeled by a human (1 skipped as non-technical/unreadable), 453 confident skill labels, 0 marked unsure (excluded from scoring). Guidelines: [labeling-guidelines.md](labeling-guidelines.md).

## Results

| System | Precision | Recall | F1 | Lenient F1 ¹ | Requirement level accuracy ² |
|---|---|---|---|---|---|
| Dictionary extractor | 99.8% | 94.0% | **96.8%** | 96.8% | 91.5% |
| Second annotator (Claude) | 94.3% | 90.9% | **92.6%** | 92.6% | 93.9% |

¹ A parent/child skill counts as a match (gold Next.js, predicted React).  
² Among skills both found: same required / preferred / mentioned.

## Dictionary extractor

TP 426 · FP 1 · FN 27.

Requirement level confusion (rows = gold, columns = predicted):

| | required | preferred | mentioned |
|---|---|---|---|
| **required** | 198 | 4 | 12 |
| **preferred** | 14 | 114 | 0 |
| **mentioned** | 4 | 2 | 78 |

By category:

| Category | P | R | F1 | TP/FP/FN |
|---|---|---|---|---|
| Programming languages | 100.0% | 97.5% | 98.7% | 77/0/2 |
| Hardware, embedded & EDA | 100.0% | 95.1% | 97.5% | 58/0/3 |
| Systems & CS fundamentals | 100.0% | 83.3% | 90.9% | 45/0/9 |
| DevOps & CI/CD | 100.0% | 100.0% | 100.0% | 33/0/0 |
| Machine learning | 100.0% | 93.3% | 96.6% | 28/0/2 |
| Generative AI & LLMs | 100.0% | 86.2% | 92.6% | 25/0/4 |
| Cloud platforms | 100.0% | 96.4% | 98.2% | 27/0/1 |
| Databases & storage | 100.0% | 100.0% | 100.0% | 23/0/0 |
| Engineering practices | 100.0% | 90.0% | 94.7% | 18/0/2 |
| Data engineering | 100.0% | 100.0% | 100.0% | 18/0/0 |
| Backend frameworks & APIs | 100.0% | 100.0% | 100.0% | 14/0/0 |
| Containers & orchestration | 100.0% | 100.0% | 100.0% | 13/0/0 |
| Analytics & BI | 100.0% | 80.0% | 88.9% | 8/0/2 |
| Monitoring & observability | 100.0% | 100.0% | 100.0% | 10/0/0 |
| Frontend & web | 100.0% | 100.0% | 100.0% | 8/0/0 |
| Testing & QA | 83.3% | 71.4% | 76.9% | 5/1/2 |
| Security | 100.0% | 100.0% | 100.0% | 6/0/0 |
| Developer & collaboration tools | 100.0% | 100.0% | 100.0% | 4/0/0 |
| Mobile | 100.0% | 100.0% | 100.0% | 4/0/0 |
| Business software | 100.0% | 100.0% | 100.0% | 2/0/0 |

Most frequent misses (FN): System Design (3), A/B Testing (2), Distributed Systems (2), Model Inference & Serving (2), Computer Networking (2), AI Agents (1), AI Coding Tools (1), API Design (1), Bash (1), Cloud Computing (1), Code Review (1), Control Systems (1), C# (1), Embedded Systems (1), LLM Evaluation (1)

Most frequent false positives (FP): Performance Testing (1)

## Second annotator (Claude)

TP 412 · FP 25 · FN 41.

Requirement level confusion (rows = gold, columns = predicted):

| | required | preferred | mentioned |
|---|---|---|---|
| **required** | 198 | 11 | 10 |
| **preferred** | 0 | 127 | 0 |
| **mentioned** | 4 | 0 | 62 |

By category:

| Category | P | R | F1 | TP/FP/FN |
|---|---|---|---|---|
| Programming languages | 100.0% | 96.2% | 98.1% | 76/0/3 |
| Hardware, embedded & EDA | 96.4% | 86.9% | 91.4% | 53/2/8 |
| Systems & CS fundamentals | 84.6% | 81.5% | 83.0% | 44/8/10 |
| DevOps & CI/CD | 100.0% | 100.0% | 100.0% | 33/0/0 |
| Machine learning | 96.3% | 86.7% | 91.2% | 26/1/4 |
| Generative AI & LLMs | 91.7% | 75.9% | 83.0% | 22/2/7 |
| Cloud platforms | 90.3% | 100.0% | 94.9% | 28/3/0 |
| Databases & storage | 95.8% | 100.0% | 97.9% | 23/1/0 |
| Engineering practices | 94.7% | 90.0% | 92.3% | 18/1/2 |
| Data engineering | 94.1% | 88.9% | 91.4% | 16/1/2 |
| Backend frameworks & APIs | 100.0% | 100.0% | 100.0% | 14/0/0 |
| Containers & orchestration | 100.0% | 100.0% | 100.0% | 13/0/0 |
| Analytics & BI | 87.5% | 70.0% | 77.8% | 7/1/3 |
| Monitoring & observability | 90.9% | 100.0% | 95.2% | 10/1/0 |
| Frontend & web | 100.0% | 100.0% | 100.0% | 8/0/0 |
| Testing & QA | 100.0% | 71.4% | 83.3% | 5/0/2 |
| Security | 60.0% | 100.0% | 75.0% | 6/4/0 |
| Mobile | 100.0% | 100.0% | 100.0% | 4/0/0 |
| Developer & collaboration tools | 100.0% | 100.0% | 100.0% | 4/0/0 |
| Business software | 100.0% | 100.0% | 100.0% | 2/0/0 |

Most frequent misses (FN): System Design (6), Control Systems (4), Machine Learning (4), AI Agents (2), C (2), Open Source (2), Statistics (2), A/B Testing (1), AI Coding Tools (1), Algorithms (1), ASIC (1), C# (1), Databricks (1), EDA Tools (1), IoT (1)

Most frequent false positives (FP): Computer Networking (4), Cybersecurity (2), IAM (2), Performance Optimization (2), AI Agents (1), Cloud Computing (1), Cloud Security (1), Control Systems (1), Data Visualization (1), Distributed Systems (1), Finite Element Analysis (1), Linux Kernel (1), LLM Evaluation (1), Model Inference & Serving (1), Observability (1)

## Taxonomy coverage

Of the technical skills the human found, 453 map to the taxonomy and 125 do not (78.4% coverage). Most frequent missing terms: full-stack (3), ic (2), ts/sci (2), Windows (2), a2b (1), active directory (1), advanced cmos (1), advanced networking (1), amplifiers (1), analog-to-digital (adc) (1), and in-circuit debuggers (1), apis (1), applied math (1), AUTOSAR (1), backup power (1), bandgap reference (1), bastion hosts (1), bazel and nix (1), bt audio (1), Buildkite (1).

## Annotator agreement

Human vs. Claude agree on skip/keep for 48 of 50 postings. Skill-level agreement is the second annotator's F1 above.

## Skills added after labeling

16 skills were added to the taxonomy after the gold set was labeled (`f59c34b8e07f`), so their 25 hits are not scored above. 17 of the hits match a term the annotators wrote under "not in taxonomy" for that posting.

| Skill | Hits | Matching an annotator note |
|---|---|---|
| macOS | 3 | 1 |
| Windows | 3 | 2 |
| Active Directory | 2 | 1 |
| Circuit Simulation | 2 | 1 |
| ADC/DAC Design | 2 | 1 |
| JTAG | 2 | 2 |
| Lab Test Equipment | 2 | 2 |
| PLL Design | 2 | 1 |
| AUTOSAR | 1 | 1 |
| Buildkite | 1 | 1 |
| MQTT | 1 | 1 |
| Nix | 1 | 1 |
| Okta | 1 | 1 |
| QNX | 1 | 0 |
| SCADA | 1 | 1 |

## How the gold set was built

1. **Blind round.** A human and Claude labeled the same 50 postings independently, without seeing each other's labels or the extractor's output.
2. **Adjudication.** Labels both annotators agreed on were accepted (235). The human decided the other 353 candidates in the labeler, with all three sources shown side by side.

| Gold skill came from | Count |
|---|---|
| Both annotators | 235 |
| Claude only | 177 |
| Human only | 13 |
| Neither (extractor candidate or added during review) | 28 |
| **Total** | **453** |

Blind agreement before adjudication (human as reference, Claude as second annotator): P 53.7% · R 84.8% · **F1 65.7%**. Most disagreements came from two questions the first guidelines left open: whether skills listed after "such as" count, and when broad concepts (observability, code review, open source) count. Rules 7 and 8 in the guidelines now settle both.

Against the gold set: human blind labels F1 67.8% (P 88.9%, R 54.7%), Claude F1 92.6%. Both were labeled before rules 7–8 existed.

### Caveat: the extractor score is optimistic

The extractor's output was visible during adjudication, which can anchor decisions toward it. In particular, 28 gold labels came from candidates neither annotator chose. Its precision here (98.8%) should be read as an upper bound. The held-out set below, adjudicated *without* the extractor column, is the unbiased check.

## Round 2: fixes driven by this set

| | Precision | Recall | F1 | Requirement level accuracy |
|---|---|---|---|---|
| Round 1 extractor | 98.8% | 93.6% | 96.1% | 83.7% |
| Round 2 extractor | 99.8% | 94.0% | 96.8% | 91.5% |

Changes:

- **Sections.** "Your Story" and similar headings are requirement sections. Short lines such as "Experience with SwiftUI" are list content, not headings. Requirement-style lines ("5+ years in…", "Proficiency with…") under a responsibilities heading count as required. A "preferred" inside parentheses, or a mid-sentence "ideally", no longer downgrades a whole line. A heading glued to the end of a line ("… shell). Preferred Skills:") now switches the section.
- **Taxonomy.** "C/C++" now yields both C and C++. "TS/SCI" (a US security clearance) no longer counts as TypeScript; across the corpus this removed about 1,600 false TypeScript hits. "Experimentation" alone no longer maps to A/B Testing. 16 skills were added from the annotators' notes (see above).

These fixes were tuned on the same 50 postings they are scored on, so Round 2 numbers are optimistic. See the held-out validation below.

## Held-out validation (unbiased)

A second set of 30 postings was drawn with seed `skillradar-eval-holdout-v1`, excluding every posting and company in the 50-posting set above and in the LLM discovery pilot. Both annotators labeled it blind under the current guidelines (rules 1–11), and adjudication showed only the two annotators' labels: the extractor's output was hidden. None of the fixes above were tuned on these postings. Full report: [skill-extraction-holdout.md](skill-extraction-holdout.md). Data: `data/eval/holdout/`.

3 postings were skipped as non-technical (security analyst, document release analyst, wet-lab genomics scientist), leaving **27 postings and 371 gold labels**.

| Extractor (taxonomy `c876b6dd5602`) | Precision | Recall | F1 | Requirement level accuracy |
|---|---|---|---|---|
| Tuning set (Round 2, above) | 99.8% | 94.0% | 96.8% | 91.5% |
| **Held-out set** | **95.7%** | **77.6%** | **85.7%** | **70.8%** |

The held-out numbers are the ones to quote. The gap shows how much the tuning set was inflated by tuning and by anchoring on the extractor during adjudication.

- **Precision holds up.** 13 false positives, mostly broad concepts (Algorithms 3, Cybersecurity 2).
- **Recall drops on broad concepts.** Systems & CS fundamentals recall is 43% (System Design missed 6 times, Database Internals, Computer Networking, Distributed Systems), engineering practices 61%, data engineering 64%. Concrete technologies (languages 100%, cloud 96%, DevOps 97%, backend frameworks 94%) are still found reliably. Broad concepts are often paraphrased ("design systems end to end"), which a dictionary cannot match.
- **Requirement levels are the weakest part.** Of 84 level errors, 50 are required skills reported as mentioned, and two postings account for 38 of the 84: a single-paragraph legal job ad whose requirements sit in the intro (26), and a posting whose requirements and tech stack are listed under "What you'll do" (12). The remaining errors include a "It's Great if you have:" heading read as required.

Blind agreement between the annotators was F1 63.7% (174 shared, 162 Claude only, 36 human only; level agreement 85.6%), close to the first set's 65.7%. Every label from both annotators was accepted at adjudication, so the gold set is their union. The second annotator's 100% precision in the full report reflects that, not superior accuracy. A union gold set is generous, which works against the extractor's recall, not in its favor.

Next steps, to be checked on a third fresh set rather than this one: requirement detection inside unstructured paragraphs, "great if you have"-style preferred headings, and better coverage of broad concepts (possibly an LLM pass for those categories only).

## Round 3: requirement levels

Fixes for the level errors the held-out set exposed. Each pattern was checked against a corpus sample of 3,000 random postings (old vs. new section per line, random changed lines read by hand) before it was kept.

- **Headings.** New preferred headings: "It's great if you have", "What sets you apart", "Even better", "Not essential". New required headings: "What we look for", "What you can bring", "You will also have". New other headings: "Why <company>?", "Pay", "What's in it for you", "The impact you will have". Short questions ("Why Acme?") can now be headings.
- **Lead-in sentences.** A long sentence ending in a colon switches the section by its last clause: "…we would also be very interested if you have any of the following:" starts a preferred list, "…candidates who have:" a required one. "We're looking for people who are:" (a culture list) and "Responsibilities may include:" change nothing.
- **Unstructured ads.** A line starting with "Must possess" under the intro or responsibilities counts as required (single-paragraph legal job ads).
- **Engine revision.** The extraction version now hashes the section-detection revision together with the taxonomy file, so a change to the engine re-extracts the corpus like a taxonomy change does.

| Extractor requirement level accuracy | Before | After |
|---|---|---|
| Tuning set (50 postings) | 91.5% | 92.3% |
| Held-out set (27 postings) | 70.8% | 87.8% |

Skill precision and recall are unchanged on both sets. The held-out set is no longer unseen for requirement levels: the 87.8% is a tuned number, and the 70.8% in the section above stays the unbiased figure until a third set is labeled.

## Round 4: paraphrase patterns for broad concepts

Taxonomy skills can now carry `patterns`: case-insensitive, single-line regexes for paraphrases a fixed alias cannot cover ("designing scalable distributed systems" → System Design, "review pull requests" → Code Review). Pattern matches never displace dictionary matches. Each candidate was run with `cmd/probe` on 20,000 random postings: hits, new hits (postings where the dictionary had not found the skill), and random contexts read by hand. Rejected after probing: "design reviews" (mostly hardware milestone reviews), "solution/technical architecture" (sales and HR usage), "peer review" (governance and hardware), "parallelism" (hardware and CI), "ML pipelines", bare HTTP/TCP. "Systems architecture" and a comma-tolerant API pattern were dropped after they produced false positives on the tuning set.

Patterns were added for 8 skills: System Design, API Design, Code Review, Distributed Systems, Data Pipelines, Concurrency, Computer Networking, Database Internals.

| Extractor | Precision | Recall | F1 |
|---|---|---|---|
| Tuning set, before → after | 99.8% → 99.5% | 94.0% → 94.5% | 96.8% → 96.9% |
| Held-out set, before → after | 95.7% → 95.7% | 77.6% → 78.7% | 85.7% → 86.4% |

Corpus-wide (postings with the skill, before → after): API Design 1,092 → 2,019, Computer Networking 2,699 → 4,034, Code Review 4,550 → 5,522, System Design 5,419 → 6,292, Distributed Systems 5,798 → 6,666, Data Pipelines 4,149 → 4,737, Database Internals 503 → 802, Concurrency 2,307 → 2,438. Full re-extraction time rose from 1m36s to 3m59s.

The held-out gain is small: most remaining broad-concept misses are phrased too freely for a regex. Patterns were designed from the corpus, not from held-out contexts, so the held-out recall is still an unbiased figure.

## Round 5: taxonomy expansion from 2,000 LLM-read postings

19 skills and a set of aliases from the Opus 5.5 discovery run (details in [llm-skill-discovery-pilot.md](llm-skill-discovery-pilot.md#expansion-run-2000-postings)); the taxonomy now has 394 skills. The discovery sample excludes both evaluation sets. The held-out set is scored with the taxonomy it was labeled with (`data/eval/holdout/taxonomy-labeling.yaml`, so skills added later do not count): P 95.8%, R 79.5%, **F1 86.9%**, unbiased. Tuning set unchanged at F1 96.9%.
