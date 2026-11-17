# Skill extraction evaluation: held-out set

Generated 2026-11-16. Taxonomy `c876b6dd5602` (375 skills).

Gold set: **27 postings** adjudicated by a human from two blind label sets, extractor hidden (3 skipped as non-technical/unreadable), 371 confident skill labels, 0 marked unsure (excluded from scoring). Guidelines: [labeling-guidelines.md](labeling-guidelines.md).

## Results

| System | Precision | Recall | F1 | Lenient F1 ¹ | Requirement level accuracy ² |
|---|---|---|---|---|---|
| Dictionary extractor | 95.7% | 77.6% | **85.7%** | 85.7% | 70.8% |
| Second annotator (Claude) | 100.0% | 90.6% | **95.0%** | 95.0% | 92.9% |

¹ A parent/child skill counts as a match (gold Next.js, predicted React).  
² Among skills both found: same required / preferred / mentioned.

## Dictionary extractor

TP 288 · FP 13 · FN 83.

Requirement level confusion (rows = gold, columns = predicted):

| | required | preferred | mentioned |
|---|---|---|---|
| **required** | 107 | 11 | 50 |
| **preferred** | 11 | 56 | 8 |
| **mentioned** | 4 | 0 | 41 |

By category:

| Category | P | R | F1 | TP/FP/FN |
|---|---|---|---|---|
| Hardware, embedded & EDA | 90.0% | 71.1% | 79.4% | 27/3/11 |
| Programming languages | 100.0% | 100.0% | 100.0% | 38/0/0 |
| Systems & CS fundamentals | 76.2% | 43.2% | 55.2% | 16/5/21 |
| DevOps & CI/CD | 97.0% | 97.0% | 97.0% | 32/1/1 |
| Security | 90.0% | 64.3% | 75.0% | 18/2/10 |
| Cloud platforms | 100.0% | 96.3% | 98.1% | 26/0/1 |
| Generative AI & LLMs | 90.0% | 72.0% | 80.0% | 18/2/7 |
| Engineering practices | 100.0% | 60.9% | 75.7% | 14/0/9 |
| Machine learning | 100.0% | 85.7% | 92.3% | 18/0/3 |
| Databases & storage | 100.0% | 90.0% | 94.7% | 18/0/2 |
| Containers & orchestration | 100.0% | 66.7% | 80.0% | 12/0/6 |
| Backend frameworks & APIs | 100.0% | 93.8% | 96.8% | 15/0/1 |
| Data engineering | 100.0% | 63.6% | 77.8% | 7/0/4 |
| Analytics & BI | 100.0% | 70.0% | 82.4% | 7/0/3 |
| Monitoring & observability | 100.0% | 75.0% | 85.7% | 6/0/2 |
| Testing & QA | 100.0% | 75.0% | 85.7% | 6/0/2 |
| Developer & collaboration tools | 100.0% | 100.0% | 100.0% | 3/0/0 |
| Mobile | 100.0% | 100.0% | 100.0% | 3/0/0 |
| Business software | 100.0% | 100.0% | 100.0% | 3/0/0 |
| Frontend & web | 100.0% | 100.0% | 100.0% | 1/0/0 |

Most frequent misses (FN): System Design (6), API Design (3), Database Internals (3), Docker (3), Embedded Protocols (3), Computer Networking (3), AI Agents (2), AI Coding Tools (2), Application Security (2), Circuit Simulation (2), Data Pipelines (2), Distributed Systems (2), Incident Response (2), Kubernetes (2), Network Security (2)

Most frequent false positives (FP): Algorithms (3), Cybersecurity (2), Compilers (1), EDA Tools (1), Generative AI (1), Large Language Models (1), Low-Latency Systems (1), Robotics (1), Site Reliability Engineering (1), Verilog (1)

## Second annotator (Claude)

TP 336 · FP 0 · FN 35.

Requirement level confusion (rows = gold, columns = predicted):

| | required | preferred | mentioned |
|---|---|---|---|
| **required** | 169 | 10 | 11 |
| **preferred** | 1 | 82 | 2 |
| **mentioned** | 0 | 0 | 61 |

By category:

| Category | P | R | F1 | TP/FP/FN |
|---|---|---|---|---|
| Programming languages | 100.0% | 100.0% | 100.0% | 38/0/0 |
| Hardware, embedded & EDA | 100.0% | 84.2% | 91.4% | 32/0/6 |
| Systems & CS fundamentals | 100.0% | 73.0% | 84.4% | 27/0/10 |
| DevOps & CI/CD | 100.0% | 100.0% | 100.0% | 33/0/0 |
| Security | 100.0% | 85.7% | 92.3% | 24/0/4 |
| Cloud platforms | 100.0% | 96.3% | 98.1% | 26/0/1 |
| Generative AI & LLMs | 100.0% | 84.0% | 91.3% | 21/0/4 |
| Engineering practices | 100.0% | 87.0% | 93.0% | 20/0/3 |
| Machine learning | 100.0% | 90.5% | 95.0% | 19/0/2 |
| Databases & storage | 100.0% | 100.0% | 100.0% | 20/0/0 |
| Containers & orchestration | 100.0% | 100.0% | 100.0% | 18/0/0 |
| Backend frameworks & APIs | 100.0% | 100.0% | 100.0% | 16/0/0 |
| Data engineering | 100.0% | 81.8% | 90.0% | 9/0/2 |
| Analytics & BI | 100.0% | 80.0% | 88.9% | 8/0/2 |
| Testing & QA | 100.0% | 87.5% | 93.3% | 7/0/1 |
| Monitoring & observability | 100.0% | 100.0% | 100.0% | 8/0/0 |
| Mobile | 100.0% | 100.0% | 100.0% | 3/0/0 |
| Business software | 100.0% | 100.0% | 100.0% | 3/0/0 |
| Developer & collaboration tools | 100.0% | 100.0% | 100.0% | 3/0/0 |
| Frontend & web | 100.0% | 100.0% | 100.0% | 1/0/0 |

Most frequent misses (FN): System Design (6), AI Agents (2), Database Internals (2), Network Security (2), API Design (1), Application Security (1), CAD (1), Circuit Simulation (1), Cloudflare (1), Code Review (1), Computer Architecture (1), Data Pipelines (1), Embedded Protocols (1), Google Analytics (1), Hugging Face (1)

Most frequent false positives (FP): —

## Taxonomy coverage

Of the technical skills the human found, 371 map to the taxonomy and 45 do not (89.2% coverage). Most frequent missing terms: airtable (1), anomaly detection (1), capi (1), content management systems (cms) (1), corl (1), digital product testing (1), dynamical systems (1), fusion compiler (1), hotjar (1), human-computer interaction (hci) (1), iaas (1), icc2 (1), icml (1), icra (1), in t-ro (1), innovus (1), iros (1), kubernates (1), logs (1), mechatronic system (1).

## Annotator agreement

Human vs. Claude agree on skip/keep for 29 of 30 postings. Skill-level agreement is the second annotator's F1 above.
