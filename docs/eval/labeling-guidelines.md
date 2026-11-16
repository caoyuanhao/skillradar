# Skill labeling guidelines

Used for the skill-extraction evaluation set (`data/eval/`). The same rules apply to every annotator, human or model.

## What to label

Label every **concrete technical skill** that the posting asks for or mentions **as part of the job**, using the taxonomy in `data/skills/taxonomy.yaml` (label by skill `id`).

- Programming languages, frameworks, libraries, databases, cloud services, developer tools.
- Infrastructure, data, ML/AI, security, hardware/EDA, CAD/CAE and lab tools, protocols and standards.
- Named technical methods or domains, e.g. "distributed systems", "finite element analysis", "A/B testing".

## How to decide

1. **Label what is stated, not what is implied.** "Build scalable backend services" names no technology: label nothing. "Experience with Kubernetes" → `kubernetes`.
2. A phrase counts as a skill if it is the skill's name or one of its aliases in the taxonomy (e.g. "cloud infrastructure" is an alias of `cloud-computing`; "scalable systems" of `system-design`). Close paraphrases of a name count too ("object-oriented design" → `oop`).
3. Use the **most specific** skill: "Next.js" → `nextjs` (not `react`); "EKS" → `eks` (not `kubernetes`). Label a parent too only if the parent is also named on its own.
4. **Requirement level** (one per skill, the strongest that applies):
   - `required` — in a requirements / qualifications / "you have" / "what you bring" section.
   - `preferred` — nice-to-have, bonus, "a plus", "ideally", preferred qualifications.
   - `mentioned` — responsibilities, team or role description, anywhere else about the job.
5. **Do not label** skills that appear only in the company's generic "About us" text, benefits, or legal/EEO text.
6. Ignore soft skills, degrees, years of experience, spoken languages, and generic words ("software", "data", "AI" alone, "cloud-based products").
7. **Lists count.** "Proficiency in a language such as Python, Java or C++" → label each named item, at that section's level. The list is how the posting states the skills.
8. **Broad concepts** (observability, code review, cloud computing, open source, performance optimization, …) count when the job asks for or involves them ("instrument services for observability", "participate in code reviews"). They do not count when they only describe the company, product or team ("our open-source platform").
9. A real technical skill that is **not in the taxonomy** goes in `missing` (free text, canonical name).
10. **Unsure** whether something is a skill, or which skill it is → label your best guess and mark it `unsure`. Unsure labels are excluded from both false positives and false negatives in the metrics and reported separately.
11. A posting that is not really technical, or is unreadable, is `skipped`.

## Adjudication

The gold set (`gold.jsonl`) is built from two independent annotations (human and Claude, made blind to each other and to the extractor). Labels both annotators agree on are accepted; every other candidate, including skills only the extractor found, is decided by hand in `cmd/labeler -human … -prelabels …`. The pre-adjudication agreement is reported as inter-annotator agreement; the extractor is scored against the adjudicated gold set. Rules 7 and 8 were added after the first blind round, where most disagreements came from them.

## Label format (`labels.jsonl`, one JSON object per posting)

```json
{"version_id": 123, "status": "done", "skills": [{"id": "python", "req": "required", "unsure": false}],
 "missing": ["Gurobi"], "notes": "", "annotator": "claude+human"}
```
