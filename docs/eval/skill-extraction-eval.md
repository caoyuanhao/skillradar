# Skill extraction evaluation

Generated 2026-11-15. Taxonomy `f59c34b8e07f` (348 skills).

Gold set: **49 postings** labeled by a human (1 skipped as non-technical/unreadable), 453 confident skill labels, 0 marked unsure (excluded from scoring). Guidelines: [labeling-guidelines.md](labeling-guidelines.md).

## Results

| System | Precision | Recall | F1 | Lenient F1 ¹ | Requirement level accuracy ² |
|---|---|---|---|---|---|
| Dictionary extractor | 98.8% | 93.6% | **96.1%** | 96.1% | 83.7% |
| Second annotator (Claude) | 94.3% | 90.9% | **92.6%** | 92.6% | 93.9% |

¹ A parent/child skill counts as a match (gold Next.js, predicted React).  
² Among skills both found: same required / preferred / mentioned.

## Dictionary extractor

TP 424 · FP 5 · FN 29.

Requirement level confusion (rows = gold, columns = predicted):

| | required | preferred | mentioned |
|---|---|---|---|
| **required** | 165 | 8 | 38 |
| **preferred** | 19 | 109 | 0 |
| **mentioned** | 2 | 2 | 81 |

By category:

| Category | P | R | F1 | TP/FP/FN |
|---|---|---|---|---|
| Programming languages | 96.1% | 93.7% | 94.9% | 74/3/5 |
| Hardware, embedded & EDA | 100.0% | 93.4% | 96.6% | 57/0/4 |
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
| Analytics & BI | 90.9% | 100.0% | 95.2% | 10/1/0 |
| Monitoring & observability | 100.0% | 100.0% | 100.0% | 10/0/0 |
| Frontend & web | 100.0% | 100.0% | 100.0% | 8/0/0 |
| Testing & QA | 83.3% | 71.4% | 76.9% | 5/1/2 |
| Security | 100.0% | 100.0% | 100.0% | 6/0/0 |
| Developer & collaboration tools | 100.0% | 100.0% | 100.0% | 4/0/0 |
| Mobile | 100.0% | 100.0% | 100.0% | 4/0/0 |
| Business software | 100.0% | 100.0% | 100.0% | 2/0/0 |

Most frequent misses (FN): C (3), Control Systems (3), System Design (3), Distributed Systems (2), Model Inference & Serving (2), Computer Networking (2), AI Agents (1), AI Coding Tools (1), API Design (1), Bash (1), Cloud Computing (1), Code Review (1), C# (1), Embedded Systems (1), LLM Evaluation (1)

Most frequent false positives (FP): TypeScript (3), A/B Testing (1), Performance Testing (1)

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

Of the technical skills the human found, 453 map to the taxonomy and 125 do not (78.4% coverage). Most frequent missing terms: full-stack (3), ic (2), ts/sci (2), windows (2), a2b (1), active directory (1), advanced cmos (1), advanced networking (1), amplifiers (1), analog-to-digital (adc) (1), and in-circuit debuggers (1), apis (1), applied math (1), autosar (1), backup power (1), bandgap reference (1), bastion hosts (1), bazel and nix (1), bt audio (1), buildkite (1).

## Annotator agreement

Human vs. Claude agree on skip/keep for 48 of 50 postings. Skill-level agreement is the second annotator's F1 above.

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

The extractor's output was visible during adjudication, which can anchor decisions toward it. In particular, 28 gold labels came from candidates neither annotator chose. Its precision here (98.8%) should be read as an upper bound. A held-out set adjudicated *without* the extractor column is the planned unbiased check.
