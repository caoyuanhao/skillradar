# Broad-concept LLM pass: pilot (negative result)

Goal: recover broad concepts the dictionary misses when postings paraphrase them (System Design, API Design, Observability, …). Code: `analytics/src/analytics/skill_discovery/broad.py` (prompt `broad-v1`).

Setup: Claude Haiku 5.5, effort `low`, a closed list of 58 broad taxonomy skills. For each concept found, the model returns the requirement level and a verbatim quote. A finding is kept only if its quote occurs in the posting, and it is added only where the dictionary did not find the skill. Run on both gold sets (76 postings, $0.055).

| Set | System | Precision | Recall | F1 |
|---|---|---|---|---|
| Tuning (49) | Dictionary | 99.5% | 94.5% | 96.9% |
| Tuning (49) | Dictionary + LLM | 66.9% | 97.4% | 79.3% |
| Held-out (27) | Dictionary | 95.7% | 78.7% | 86.4% |
| Held-out (27) | Dictionary + LLM | 76.7% | 86.0% | 81.1% |

The grounding check worked (2 of 567 findings had a quote not in the text) but does not address the real problem: the quotes are real, the interpretation is too liberal. Of the findings added on the held-out set, 28 were correct and 84 were not. The most frequent false additions were Technical Writing ("document your work"), SDLC, Performance Optimization, Observability ("monitor"), Cloud Security and System Design read into ordinary responsibility lines. Restricting additions to "required" lines does not rescue it (8 correct vs. 9 wrong on the held-out set, 9 vs. 42 on the tuning set).

The tuning-set precision is pessimistic, because that gold set was adjudicated with the dictionary's output visible. The held-out set has no such bias, and it still shows a net loss.

Decision: not deployed, no corpus run. The dictionary with paraphrase patterns (Round 4 in [skill-extraction-eval.md](skill-extraction-eval.md)) stays the source of truth. A stricter prompt or a larger model could be tried later, but it should be tuned on a fresh set: iterating prompts against these two gold sets would turn the held-out set into a tuning set.
