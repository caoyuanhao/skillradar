# What the tech job market asks for: November 2026

A snapshot of skill demand across **39,821 open technical roles at 1,667 companies**, from the job boards SkillRadar tracks. The data is from the week of 2026-11-16, and the report was written on 2026-11-20. Numbers come from the trend tables the live dashboard and GraphQL API serve; the commands to reproduce them are at the end.

## Key findings

- **Python is the baseline.** 40% of tech roles name it, and 73% of those require it. The next most-named language, C++, appears in 13%.
- **Generative AI is already mainstream.** 18% of *all* roles mention an LLM-related skill: 64% of ML/AI roles, 29% of product roles, 26% of security roles and 24% of software roles. AI Agents (13% of tech roles) are named nearly as often as LLMs themselves (13%).
- **Entry-level postings ask for fundamentals and breadth; senior postings ask for operations.**
  - Data Structures, Statistics, Excel and Computer Vision appear 2 to 3 times more often in intern and new-grad roles than in senior ones.
  - Observability, Infrastructure as Code, Terraform, Kafka and Incident Response appear 3 to 5 times more often in senior roles.
- **"Mentioned" is not "required".** Languages are required in about 75% of the roles that name them. Practices are mostly listed as duties: Code Review is required in 19% of the roles that name it, Quality Assurance in 24%, Open Source in 26%.
- **AWS leads the cloud platforms** (16.5% of tech roles), ahead of Google Cloud (9.4%) and Azure (8.7%). Kubernetes (12.8%) is named more often than either of the two smaller clouds.

## Data and method

| | |
|---|---|
| Sources | Public Greenhouse (784), Ashby (687) and Lever (298) boards of 1,769 companies. Most are tech companies that hire interns and new grads; the list was seeded from public internship listings. |
| Snapshot | Roles open at any time during the week of 2026-11-16 |
| Counting unit | A **role** = one company + one job title. A posting repeated across 30 locations counts once. Its skills are the union over the postings, at the strongest requirement level. |
| Tech roles | Families software, ML/AI, data, infra/DevOps, security, QA, hardware and research, classified from the job title |
| Skills | 394-skill taxonomy, dictionary extraction with paraphrase patterns, section-aware requirement levels |
| Extraction accuracy | On a held-out, blind-adjudicated set of 27 postings: precision 95.8%, recall 79.5% (F1 86.9%), requirement-level accuracy 70.8% ([evaluation](../eval/skill-extraction-eval.md)) |

Read the shares as **lower bounds**. The extractor misses about one skill in five, mostly broad concepts written as paraphrases (for example "design systems end to end" for System Design). It rarely reports a skill that is not there.

**Coverage bias.** Large employers that use Workday, Taleo or in-house career sites are not included. The sample over-represents startups and mid-size tech companies, and companies that hire interns. All shares describe this sample, not the whole US market.

## 1. The most-demanded skills in tech roles

Share = fraction of the 39,821 tech roles that name the skill. Required = of those roles, the share that list it as a requirement.

| # | Skill | Share | Required | Companies |
|---|---|---|---|---|
| 1 | Python | 40.2% | 73% | 1,375 |
| 2 | Machine Learning | 18.3% | 52% | 1,039 |
| 3 | AWS | 16.5% | 62% | 1,066 |
| 4 | CI/CD | 16.2% | 55% | 1,016 |
| 5 | Cloud Computing | 14.0% | 51% | 960 |
| 6 | C++ | 13.3% | 76% | 628 |
| 7 | Large Language Models | 13.0% | 52% | 955 |
| 8 | Kubernetes | 12.8% | 59% | 815 |
| 9 | SQL | 12.8% | 68% | 970 |
| 10 | AI Agents | 12.6% | 44% | 876 |
| 11 | Distributed Systems | 12.0% | 67% | 797 |
| 12 | Observability | 11.8% | 38% | 927 |

C++ is concentrated: it is named in 13% of roles but at only 628 companies, against Python's 1,375. That fits its use in robotics, trading, embedded and graphics, rather than at every software company.

## 2. By job family

The six most-named skills in each family. Shares are within the family.

| Family (roles) | Top skills |
|---|---|
| Software (15,284) | Python 37%, Code Review 20%, CI/CD 19%, AWS 18%, Distributed Systems 18%, C++ 17%, TypeScript 17% |
| ML / AI (5,735) | Machine Learning 58%, Python 56%, LLMs 41%, AI Agents 29%, PyTorch 20%, Cloud Computing 18% |
| Data (5,552) | Python 38%, SQL 36%, Excel 19%, Data Pipelines 18%, Machine Learning 14%, Statistics 13% |
| Infra / DevOps (2,504) | Python 49%, Kubernetes 48%, AWS 47%, CI/CD 41%, Cloud Computing 40%, Terraform 40% |
| Security (2,189) | Cybersecurity 46%, Python 37%, Incident Response 35%, SOC 2 35%, AWS 34%, Threat Modeling 31% |
| Hardware (5,705) | Python 31%, CAD 31%, Robotics 20%, PCB Design 19%, C++ 18%, Firmware 17% |
| QA / Test (2,197) | Python 48%, Quality Assurance 31%, Test Automation 31%, Root Cause Analysis 26%, CI/CD 19% |

Infra/DevOps is the most tool-specific family: eight skills each appear in at least 38% of its roles (Python, Kubernetes, AWS, CI/CD, Cloud Computing, Terraform, Observability, Infrastructure as Code). No other family has more than three.

## 3. Entry level vs. senior

| Intern (1,886 roles) | New grad (1,053) | Senior (10,996) | Staff+ (4,945) |
|---|---|---|---|
| Python 56% | Python 47% | Python 43% | Python 45% |
| Machine Learning 24% | C++ 21% | CI/CD 21% | Machine Learning 28% |
| C++ 23% | Machine Learning 15% | AWS 20% | Distributed Systems 25% |
| Robotics 16% | AWS 14% | Code Review 19% | AWS 24% |
| Algorithms 15% | SQL 14% | Kubernetes 16% | Observability 22% |
| CAD 15% | Java 13% | Cloud Computing 16% | CI/CD 21% |

Skills most over-represented at each end, as the ratio of a skill's share in intern + new-grad roles to its share in senior + staff roles (skills with at least 40 roles on each side):

| More common in entry-level roles | Ratio | More common in senior roles | Ratio |
|---|---|---|---|
| Additive Manufacturing | 2.9× | Incident Response | 5.0× |
| Data Structures | 2.7× | Observability | 4.4× |
| JAX | 2.7× | Infrastructure as Code | 4.2× |
| Microcontrollers | 2.5× | Terraform | 4.0× |
| Excel | 2.5× | Apache Kafka | 3.7× |
| Computer Vision | 2.4× | SOC 2 | 3.6× |
| NumPy | 2.1× | Microservices | 3.3× |
| NLP | 2.1× | Kubernetes | 3.0× |
| Statistics | 2.0× | Distributed Systems | 2.8× |

The pattern is consistent. Entry-level postings test foundations (data structures, statistics), research-adjacent ML topics (JAX, computer vision, NLP) and hands-on hardware skills from engineering internships (additive manufacturing, microcontrollers). Senior postings test running systems in production: monitoring, infrastructure code, streaming, incident handling and compliance. For a student targeting backend or platform roles, the senior column is the list to learn ahead of time.

Minimum years of experience, where a posting states one (median): mid 3, senior 5, manager 5, staff+ 8. New-grad roles state a number rarely (278 of 1,155; median 1). Intern figures are not meaningful: only 58 of 1,939 state a number, and most of those refer to coursework.

## 4. Required vs. merely mentioned

Among skills named in at least 1,500 tech roles:

| Most often required | Required | Least often required | Required |
|---|---|---|---|
| Java | 77% | Code Review | 19% |
| Bash | 76% | Quality Assurance | 24% |
| PyTorch | 76% | Open Source | 26% |
| C++ | 76% | Root Cause Analysis | 31% |
| Go | 74% | Incident Response | 34% |
| Python | 73% | Firmware | 34% |
| Linux | 71% | Observability | 38% |

Concrete tools and languages sit in the qualifications section. Practices (reviewing code, on-call, root-causing) sit in the responsibilities: postings expect hires to learn them on the job. Requirement levels have the extractor's lowest accuracy (70.8% on the held-out set), so read these as directions, not exact rates.

## 5. Languages and cloud

| Language | Share of tech roles | Required |
|---|---|---|
| Python | 40.2% | 73% |
| C++ | 13.3% | 76% |
| Go | 10.2% | 74% |
| TypeScript | 9.3% | 68% |
| Java | 8.4% | 77% |
| C | 6.2% | 69% |
| JavaScript | 6.2% | 67% |
| Rust | 4.9% | 66% |
| Kotlin | 3.0% | 85% |
| C# | 2.9% | 67% |

Go (10.2%) ranks above Java (8.4%). This reflects the sample of startups and infrastructure companies; large enterprises on other applicant-tracking systems would push Java and C# up.

Cloud and infrastructure: AWS 16.5%, Kubernetes 12.8%, Google Cloud 9.4%, Azure 8.7%, Docker 8.1%, Terraform 7.5%. Docker likely looks lower than it is, because postings often say "containers" or "containerization" in ways the extractor does not match.

## 6. Generative AI across the market

Share of roles naming at least one GenAI skill: LLMs, generative AI, AI agents, RAG, prompt engineering, fine-tuning, LLM evaluation, LLM APIs, embeddings, vector databases, or frameworks such as LangChain and MCP.

| Family | Roles | GenAI skill | AI coding tools |
|---|---|---|---|
| ML / AI | 5,565 | 63.7% | 11.5% |
| Product | 3,050 | 28.8% | 4.9% |
| Security | 2,111 | 26.4% | 6.7% |
| Design | 1,209 | 23.8% | 10.3% |
| Software | 14,720 | 23.7% | 9.2% |
| Infra / DevOps | 2,403 | 16.6% | 6.7% |
| Data | 5,327 | 16.2% | 4.7% |
| Sales / Marketing | 14,532 | 15.1% | 2.4% |
| Hardware | 5,518 | 4.1% | 1.0% |
| **All roles** | 79,607 | **18.2%** | **4.5%** |

(Counted over all currently open roles, so totals differ slightly from the weekly snapshot.)

Almost one software role in four names a GenAI skill, and almost one in ten names AI coding tools (Copilot, Cursor, Claude Code and similar) as part of how the team works. GenAI also reaches sales and marketing roles (15%): many tracked companies sell AI products, and their go-to-market roles describe them.

## 7. Skills that travel together

Lift measures how much more often two skills appear in the same role than chance would predict. The strongest pairs (at least 100 shared roles) form recognizable toolchains:

- **Hardware design:** Verilog + VHDL (126×), SystemVerilog + UVM (124×), RTL Design + SystemVerilog (67×)
- **Inference serving:** ONNX + TensorRT (118×), TensorRT + vLLM (62×), CUDA + GPU Programming (58×)
- **Scientific Python:** NumPy + SciPy (100×), NumPy + pandas (64×)
- **Browser testing:** Cypress + Playwright (80×), Playwright + Selenium (78×)
- **LLM application frameworks:** LangChain + LlamaIndex (72×)

High lift between Jetpack Compose and MVVM (62×) comes mostly from one employer's repeated Android postings, so it is not a market-wide pattern.

The dashboard's co-occurrence view shows the same structure for the top 60 skills. There are three clusters: frontend (JavaScript, TypeScript, React), systems and hardware (C, C++, Robotics, CAD), and cloud operations (AWS, Kubernetes, Terraform, Observability).

For a single skill, the most useful companions are usually the conditional ones. Of the roles that name Rust, 69% also name Python, 65% C++ and 49% Go. Rust is rarely a team's only language.

## 8. What this report cannot say yet

- **Change over time.** Weekly snapshots started on 2026-11-10. Ranking skills by growth needs at least four full weeks, and the API refuses to rank before that. Collection currently runs on a laptop, so it pauses when the machine sleeps. The open-role snapshots are robust to these gaps; first-seen dates and the "new this week" view are not.
- **History before tracking.** Postings that closed before 2026-11-10 were never seen. Comparing recently published roles with long-open ones mixes demand with time-to-fill. For example, Prompt Engineering, TensorFlow and Low-Latency Systems are over-represented in roles open for months, and Excel and ERP skills in new ones. That reflects which roles stay open, not a trend. The dashboard labels this view as a cross-section.
- **The whole market.** See coverage bias above.

## Reproduce

```bash
# rebuild the trend tables from the current extraction (about a minute)
cd analytics && uv run python -m analytics.trends.build

# the same numbers through the API
curl 'localhost:8001/v1/trends/skills?family=tech&level=all&limit=12'
curl 'localhost:8001/v1/trends/skills/rust'
# or GraphQL at localhost:8080/graphiql, e.g.
#   { topSkills(family: ML_AI, level: NEW_GRAD) { totalRoles skills { name share requiredShare } } }
```

Family and level shares, required shares and co-occurrence come from `skills.skill_weekly_stats` and `skills.skill_cooccurrence` for the week of 2026-11-16. The GenAI table and the experience medians were computed directly over open roles in `ingestion.jobs` and `skills.job_profiles`.
