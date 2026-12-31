# SkillRadar

[![CI](https://github.com/caoyuanhao/skillradar/actions/workflows/ci.yml/badge.svg)](https://github.com/caoyuanhao/skillradar/actions/workflows/ci.yml)

**Job-market intelligence and interview prep for software roles, built on ~37,000 open roles from the career boards of 1,769 companies.**

SkillRadar collects and versions postings from public Greenhouse, Lever and Ashby boards, extracts the skills each role asks for, and turns them into answers: what the market wants and how that is changing, what to learn next for a target role, what changed in the postings you watch, and how to practise for online assessments on a judge-backed problem bank.

![Skills in demand: share of open roles mentioning each skill, with requirement level, company count and weekly change](docs/images/skills.png)

## Highlights

- **Ingestion pipeline (Go).** 1,769 company boards synced incrementally with adaptive schedules; every change to a posting is stored as a new version and announced through a transactional outbox on Kafka.
- **Skill engine, measured.** A 394-skill taxonomy, Aho-Corasick matching with requirement levels (required / preferred), and an LLM pass for paraphrased concepts. **F1 86.9% on a blind, hand-labelled held-out set**, with the evaluation reports in [`docs/eval`](docs/eval).
- **Market trends.** Weekly aggregates with growth adjusted for the mix of job families, skill co-occurrence and company stacks, served over REST and GraphQL to a React dashboard. Findings are in the [market report](docs/analysis/skill-market-report.md).
- **Sandboxed judge (Go).** Each submission runs in a disposable container: no network, read-only root, an unprivileged user, seccomp, and memory, pid and CPU limits. It supports C++, Java and Python, and a security test suite covers network access, fork bombs, memory exhaustion, output floods and privilege checks. Submissions go through a Kafka queue with crash recovery, and verdicts are pushed to the browser over SSE.
- **Verified AI-generated problems.** Claude writes the statement, test generator, brute force and an independent C++ solution. A problem is published only after it is stress-tested against the brute force in a sandbox, timed in the real judge (the brute force must fail), checked for similarity and reviewed for ambiguity and reskins, then reviewed by a person. 13 problems have been published so far at about $0.16 each.
- **Engineering practice.** Six services in four languages, Testcontainers integration tests, event contracts shared by producer and consumer tests, an end-to-end script through nginx, and CI on every push.

| Rising and falling skills | Practice with live verdicts |
|---|---|
| ![Rising and falling skills, family-mix adjusted, with weekly sparklines](docs/images/growth.png) | ![A generated problem with an accepted C++ submission and per-test results](docs/images/practice.png) |

## Status

| Phase | | What it delivers |
|---|---|---|
| P1 Ingestion | ✅ | Greenhouse / Lever / Ashby connectors, versioning, outbox events |
| P2 Skill engine | ✅ | Taxonomy, matching, requirement levels, LLM discovery, held-out evaluation |
| P3 Trends | ✅ | Weekly aggregates, growth, co-occurrence, company stacks, dashboard, market report |
| P4 Personal layer | ✅ | Accounts, résumé → skill profile, learning priorities, watchlist, application board, live notifications, JD diffs |
| P5 Judge | ✅ | Sandbox, submission queue, problem bank, practice page with live verdicts |
| P6 Problem generation | ✅ | LLM generation pipeline with stress, timing, similarity and review gates |
| P7 OA prep | ✅ | Per-topic Elo mastery, SM-2 reviews, company OA profiles, study plans toward OA deadlines, timed mock exams |
| P8 Mock interviews in writing | 🚧 in progress | Done: behavioral interviews with an AI interviewer that follows up, scored reports with checked quotes, spending limits. Next: coding and résumé interviews, company style, calibration |
| P9–P10 Readiness panel, voice | ⏳ planned | Per-company readiness, MCP server, spoken interviews |
| P11 Deployment | ⏳ planned | Kubernetes, Terraform, OpenTelemetry, load tests |

The [design doc](docs/DESIGN.md) (in Chinese) has the full plan, the decisions and their trade-offs, and per-phase implementation notes.

## Architecture

```mermaid
flowchart LR
    boards["Greenhouse / Lever / Ashby"] --> ingestion["ingestion<br/>Go"]
    ingestion -- "skills" --> extractor["skill-extractor<br/>Python"]
    ingestion -- "versioned postings" --> pg[("PostgreSQL<br/>+ pgvector")]
    ingestion -- "jobs.changed" --> kafka{{"Kafka<br/>(Redpanda)"}}
    trends["trends-builder<br/>Python"] --> pg
    web["web<br/>React + TS"] -- "REST / GraphQL / SSE" --> core["core-api<br/>Java · Spring Boot"]
    core --> pg
    core --> redis[("Redis")]
    core --> s3[("S3<br/>SeaweedFS")]
    core -- "one request per answer" --> interview["interview<br/>Python"]
    interview --> claude["Claude API"]
    core -- "judge.requests" --> kafka
    kafka -- "judge.requests" --> judge["judge<br/>Go"]
    judge --> sandbox[["disposable<br/>containers"]]
    judge -- "judge.results" --> kafka
    kafka -- "jobs.changed · judge.results" --> core
```

| Service | Language | Port (host) | Health | Responsibility |
|---|---|---|---|---|
| `core-api` | Java 25 · Spring Boot 4 | 8080 | `/actuator/health` | Accounts, résumés, watchlist, applications, notifications, problems and submissions, trends API |
| `ingestion` | Go | 8081 | `/healthz` `/readyz` | Connectors, incremental sync, versioning, outbox relay |
| `judge` | Go | 8082 (localhost only) | `/healthz` `/readyz` | Sandboxed code execution (C++, Java, Python), submission worker |
| `analytics` | Python 3.12 · FastAPI | 8001 | `/healthz` `/readyz` | Skill extraction, trends, problem seeding and generation |
| `interview` | Python 3.12 · FastAPI | 8002 | `/healthz` `/readyz` | The interviewer of mock interviews: state machine, prompt, Claude calls (stateless; core-api is its only caller) |
| `web` | TypeScript · React 19 | 5173 (dev) / 3000 (container) | — | Market dashboard, personal pages, practice (problem bank, editor, live verdicts) |

## Quick start

**Prerequisites:** Docker Desktop (Compose v2), Go 1.27+, JDK 25, Maven (or the bundled `./mvnw`), Python 3.12 + [uv](https://docs.astral.sh/uv/), Node 24.

```bash
# 0. Local settings (git-ignored). Every compose command below passes it with
#    --env-file: compose would otherwise look for .env next to the compose file.
cp .env.example .env

# 1. Infrastructure: Postgres, Redis, Redpanda (Kafka API), SeaweedFS (S3 API)
docker compose --env-file .env -f deploy/compose/docker-compose.yml up -d

# 2a. Everything in containers
docker compose --env-file .env -f deploy/compose/docker-compose.yml --profile apps up -d --build
#     → open http://localhost:3000

# 2b. …or run services on the host for development
cd core-api  && ./mvnw spring-boot:run
cd ingestion && go run ./cmd/ingestion
cd judge     && PORT=8082 go run ./cmd/judge
cd analytics && uv run uvicorn analytics.main:app --port 8001 --reload
cd interview && uv run uvicorn interview.main:app --port 8002 --reload
cd web       && npm install && npm run dev      # → http://localhost:5173

# Optional Kafka UI on http://localhost:8088
docker compose --env-file .env -f deploy/compose/docker-compose.yml --profile tools up -d
```

Edit `.env` to change ports or credentials; every value has a default. All published ports bind to 127.0.0.1; set `WEB_BIND_ADDR` to open only the web UI to another device (e.g. a Tailscale address). If Docker reports a port as "forbidden" on Windows, it is inside a Hyper-V reserved range (`netsh int ipv4 show excludedportrange protocol=tcp`): pick another one in `.env`. Set `AUTH_JWT_SECRET` (32+ random bytes) before exposing core-api anywhere but localhost.

> **Windows note:** if `JAVA_HOME` points at an older JDK, Maven will fail with "release version 25 not supported". Point `JAVA_HOME` at JDK 25 for this project.

## Ingestion (P1)

`ingestion` keeps a versioned copy of every posting on the boards listed in [`data/companies.csv`](data/companies.csv).

- **Connectors** for Greenhouse, Lever and Ashby (adapter pattern) on a polite HTTP client: per-host token bucket (1 req/s), retries with jittered exponential backoff, `Retry-After`, body size cap.
- **Change detection**: HTML → stable plain text → SHA-256 content hash. A new hash creates a new row in `job_versions`; formatting-only changes do not.
- **Lifecycle**: new → `job.created`; edited → `job.updated`; missing on 3 consecutive syncs → `CLOSED` + `job.closed` (soft delete); listed again → `job.reopened`. An empty listing while ≥3 jobs are open is treated as an anomaly and closes nothing.
- **Transactional outbox**: job rows, versions and events are written in one transaction; a relay publishes them to Kafka topic `jobs.changed` (keyed by job ID → per-job ordering, at-least-once).
- **Scheduling**: tiers `hot` 2h / `normal` 24h / `cold` 72h with ±10% jitter; failures back off exponentially; when many companies are due at once (the laptop was off), batches follow each other without a pause, so the request rate per host is the only limit: about 15 minutes for 1,740 companies; when DNS or connections fail for 5 companies in a row (the laptop just woke up, Wi-Fi is off) a circuit breaker pauses dispatching instead of booking the outage against every company, and probes with one sync at a time (30 s, doubling to 5 min) until a board answers; boards quiet for 30 days drop to `cold` and come back on change. A Redis lock (token + Lua compare-and-delete) plus a Postgres row lock prevent concurrent syncs of one company.

| Endpoint | Purpose |
|---|---|
| `GET /v1/stats` | Totals: companies, open/closed jobs, versions, pending outbox |
| `GET /v1/alerts` | What needs attention right now, see [Monitoring](#monitoring); in Chinese with `?lang=zh` |
| `GET /v1/companies` | Companies with sync status and open-job counts |
| `POST /v1/companies/{id}/sync` | Sync now (`409` if already running) |
| `GET /v1/jobs?q=&status=&company_id=&limit=&offset=` | Search postings |
| `GET /v1/jobs/{id}` · `/versions` | Current text · full version history |
| `POST /v1/jobs/{id}/refresh` | Re-check one posting; a direct 404 closes it. Ashby has no single-job endpoint: there the posting closes only when the board lists others but not this one, and an empty or missing board is an error that changes nothing |

**Growing the company list.** `go run ./cmd/discover` (in `ingestion/`) reads public internship / new-grad listings (SimplifyJobs, vanshb03), extracts Greenhouse / Lever / Ashby board tokens from the apply URLs, skips boards already in the seed file, checks every candidate against the live API (1 req/s per host) and writes the boards that currently have postings. The 2026-11-10 run checked 1,910 candidates and added 1,724 boards.

**Coverage caveat.** In those ~40k listings, Workday hosts 42.5% of postings and Greenhouse + Ashby + Lever together only ~15%, so the dataset over-represents startups and mid-size tech companies relative to large enterprises. A Workday connector is the obvious next source.

CLI: `ingestion migrate`, `ingestion seed data/companies.csv`. Main settings (env): `SYNC_WORKERS`, `SCHEDULER_TICK`, `SYNC_INTERVAL_{HOT,NORMAL,COLD}`, `CLOSE_AFTER_MISSES`, `HTTP_REQUESTS_PER_SEC`, `SCHEDULER_ENABLED`, `RELAY_ENABLED`, `OUTBOX_RETENTION` (default 7 days; published outbox rows older than this are pruned hourly) — see [`internal/config`](ingestion/internal/config/config.go).

## Skill engine (P2)

`ingestion extract` (compose service `skill-extractor`) turns every job version into a role profile plus a list of skills:

- **Taxonomy** – [`data/skills/taxonomy.yaml`](data/skills/taxonomy.yaml): 394 skills in 20 categories with aliases, parents (EKS → Kubernetes) and three kinds of terms: case-insensitive aliases (`k8s`), case-sensitive terms (`React` ≠ "react quickly") and *ambiguous* words (`Go`, `R`, `C`, `Spring`) that only count when another skill is mentioned nearby. Exclusion regexes drop known false positives (`Spring 2027`, `R&D`, `Series C`, salaries in `CAD`). The loader rejects duplicate IDs, unknown parents, parent cycles and terms claimed by two skills.
- **Matching** – a hand-written Aho-Corasick automaton (`internal/ahocorasick`) compiled to a dense DFA: one table lookup per byte, ~245 MB/s; verified against brute force on 2,000 random cases. Word boundaries, plurals (`LLMs`) and leftmost-longest selection (`React Native` beats `React`, `C++` beats `C`) are applied on top.
- **Requirement level** – headings ("Requirements", "Nice to have", "What you'll do", "Benefits", ...; patterns mined from the most frequent heading lines in the corpus) split each posting into sections, so every skill is `required`, `preferred` or only `mentioned`; "... is a plus" downgrades a requirement line. The smallest "N+ years" in requirement lines is recorded.
- **Company boilerplate** – a line found in ≥30% of a company's distinct postings is boilerplate; skills there (in intro/"about" sections only) are ignored. On the first run this removed 37.7k mentions, e.g. "computer vision" in every Anduril posting, while Python's share moved by 0.1 pt.
- **Role classification** – title rules (`internal/classify`) give a level (intern, new_grad, mid, senior, staff_plus, manager) and a family (software, ml_ai, data, infra_devops, security, qa, hardware, research, product, design, sales_marketing, business_ops); each result records the rule that fired.
- **Paraphrase patterns** – broad concepts that postings paraphrase ("designing scalable distributed systems" → System Design) carry single-line regex patterns, each checked on 20,000 random postings with `cmd/probe` before it is added.
- **Versioned results** – each extraction stores a version hash of the taxonomy file plus an engine revision. Editing either makes every version stale and the service re-extracts automatically (~103k versions in about 3.5 min); new versions are picked up from `jobs.changed`, with an hourly backfill as a safety net.
- **Evaluation** – a 50-posting tuning set and a 30-posting held-out set, each labeled blind by two annotators and adjudicated (the held-out set without the extractor's output). Held-out: precision 95.8%, recall 79.5%, F1 86.9%. Details, error analysis and the rounds of fixes: [skill-extraction-eval.md](docs/eval/skill-extraction-eval.md).
- **LLM-assisted discovery** – Claude Opus 5.5 reads a sample of postings (2,000 via the Batches API, $18.55) and proposes terms the taxonomy misses; every addition is reviewed by hand and probed on the corpus ([pilot and expansion](docs/eval/llm-skill-discovery-pilot.md)). An LLM pass for broad concepts was tested and rejected: it raised recall but lowered F1 ([negative result](docs/eval/llm-broad-concepts-pilot.md)).

`go run ./cmd/skillreport` (in `ingestion/`) prints distributions, top skills and frequent uncovered tech-looking terms — the loop used to grow the taxonomy.

| Endpoint (ingestion) | Purpose |
|---|---|
| `GET /v1/skills/top?family=software&level=intern&category=&min_requirement=required&limit=` | Most requested skills over open postings |
| `GET /v1/jobs/{id}/skills` | Level, family, min years and skills of a job's current version |
| `GET :8083/v1/extract/status` | Taxonomy version and number of stale versions |

## Trends (P3)

`analytics.trends.build` (compose service `trends-builder`, every 6 hours) turns extractions into trend tables (migration `00004_trends.sql`):

- **Counting unit** – a *role* = company + normalized title, so a posting repeated across locations counts once; its skills are the union over the postings at the strongest requirement level.
- **Weekly snapshots** – per ISO week, family × level, for roles *open* during the week and roles *first seen* that week (what a company's first sync finds is its backlog, never new, so adding companies does not inflate the count): share of roles, required share, companies.
- **Co-occurrence** – skill pairs over open tech roles with lift, PMI and conditional probabilities.
- **Company stacks** and a **published-month cross-section**, labeled as survivorship-biased (closed postings before tracking are missing).
- **Growth** ranks skills by the OLS slope of weekly share and refuses to rank until 4 full weeks exist.
- **Incremental and consistent** – each run rebuilds the last 2 weeks plus any older week whose data changed since the previous run (late closings, re-extracted postings), and every week after a taxonomy change. While a re-extraction is still running the build waits (retrying every 10 min, for at most a day) so the trends never mix two taxonomies.

APIs: analytics `GET /v1/trends/{meta,skills,skills/{id},growth,network,companies,companies/{id}}`; core-api exposes the same as **GraphQL** (`/graphql`, GraphiQL at `/graphiql`) with Redis caching of analytics responses (2.0 s → 0.26 s on a repeated query). The **dashboard** (`web`, React + TanStack Query + Recharts + d3-force) has a skills ranking with family / level / cohort filters, a skill page (weekly series, breakdowns, companions, hiring companies), a co-occurrence network and company stacks.

First findings: [What the tech job market asks for (Nov 2026)](docs/analysis/skill-market-report.md).

**Always-on collection.** [`deploy/server`](deploy/server/README.md) runs the collector on a small VM (profiles for an Azure 2 GB VM and Oracle Cloud's Always Free ARM tier; every port bound to localhost, daily backups, one-command migration of the local database). For now collection runs on a laptop and pauses while it sleeps or Docker is off.

## Personal layer (P4)

core-api (Spring Boot, Flyway schema `core`) adds per-user features on top of the market data; the web app has a page for each.

- **Accounts** – bcrypt passwords; 15-minute JWT access tokens held in memory by the browser; an opaque refresh token in an httpOnly, SameSite=Strict cookie that rotates on every use (reusing an old one revokes the whole session family); login rate limit in Redis; errors as RFC 9457 problem details.
- **Résumé → skill profile** – PDF (≤5 MB) stored in S3-compatible storage, text extracted with PDFBox and matched by the same taxonomy engine as job postings (`POST /v1/extract` on ingestion), so profile and market speak the same vocabulary. Users confirm, remove or add skills; their decisions survive a re-upload.
- **Learning priorities** – for a target family and level, `demand × growth × adjacency` over skills the user lacks: demand weights required mentions over nice-to-haves, growth is the family-level trend shrunk by its R², adjacency is the strongest P(skill | a skill the user has) from co-occurrence. Each item comes with a one-line explanation.
- **Watchlist and application board** – watch companies (new postings) or single postings (changes, closing); the board tracks wishlist → applied → OA → interview → offer / closed, and freezes a JD snapshot when an application reaches *applied*.
- **Notifications** – a Kafka consumer on `jobs.changed` fans events out to everyone watching the posting or its company or tracking an application for it (deduplicated per event), then publishes after commit on Redis pub/sub so every core-api instance can push them over SSE (`/api/v1/notifications/stream`, 25 s heartbeats, streamed through nginx unbuffered).
- **JD diff** – any two versions of a posting: skill changes (added / removed / requirement level changed) from the extractions, and a line diff of the text with long unchanged runs collapsed.
- **Your data** – `GET /api/v1/me/export` returns everything stored about the user as JSON; `DELETE /api/v1/me` (password required) removes the account, its rows and its stored résumé files.

| Area | Endpoints (`/api/v1`) |
|---|---|
| Auth | `POST auth/{register,login,refresh,logout}` · `GET me` |
| Profile | `POST/GET resumes` · `GET resumes/{id}/file` · `DELETE resumes/{id}` · `GET me/skills` · `PUT/DELETE me/skills/{skillId}` · `GET skills` · `GET/PUT me/preferences` · `GET me/priorities` |
| Tracking | `GET jobs` · `GET companies` · `GET/POST watchlist` · `DELETE watchlist/{id}` · `GET/POST applications` · `GET/PATCH/DELETE applications/{id}` · `GET jobs/{id}/versions` · `GET jobs/{id}/diff?from=&to=` |
| Notifications | `GET notifications` · `GET notifications/unread-count` · `POST notifications/read` · `GET notifications/stream` (SSE) |
| Account | `GET me/export` · `DELETE me` |

## Judge (P5)

`judge` runs untrusted programs. Each submission gets a **disposable container** from `skillradar/judge-sandbox:2` (Debian trixie with g++ 14, OpenJDK 25, CPython 3.13, built by the compose service `judge-sandbox`), created through the Docker Engine API:

| Wall | Setting |
|---|---|
| Network | `--network none` (only `lo`) |
| Filesystem | read-only root; source and binaries in a 64 MB tmpfs `/box`; `/tmp` is noexec |
| Identity | uid/gid 65534, all capabilities dropped, `no-new-privileges`, Docker's default seccomp profile |
| Resources | memory = limit + runtime overhead with no swap, 64 pids, 1 CPU, 256 open files |

Inside, `sandbox-runner` runs as PID 1 and adds per-test limits: rlimits applied before the program's first instruction (CPU backstop, 16 MB file size, stack, no core dumps), a wall-clock deadline for programs that sleep or block, an output cap, CPU time and peak RSS from `rusage`, OOM kills read from the container's cgroup, and `kill(-1)` plus reaping after every test so nothing a test starts survives into the next. **Expected outputs never enter the sandbox**: the runner returns what the program printed and the judge compares it outside (token, line, exact or float-tolerance checkers). Problems judged by unit tests (below) are the one exception.

Verdicts: AC, WA, TLE, MLE, OLE, RE, CE (compile and Python syntax errors), SE (judge failure). Time limits are given for C++; Java gets 2× + 0.5 s and Python 5×, as on HackerRank-style OA platforms. Judging stops at the first failing test; with `runAll`, which unit-tested problems always use, it goes on until three tests ran out of time or memory. A test over both limits is MLE, not TLE: a program far over its memory limit makes the kernel reclaim pages constantly and can run out of CPU time as a consequence. The float checker only accepts plain decimal numbers (no hex floats, digit separators or `inf`).

**Submissions** go through a queue. `POST /api/v1/submissions` (core-api) validates the problem and language, limits each user to 3 pending submissions and 10 a minute, stores the row as *queued* in `practice.submissions` and announces it on `judge.requests` after commit (202 Accepted). The judge's worker (consumer group `judge`, `JUDGE_WORKERS` at a time) claims the row with a conditional `UPDATE … WHERE status = 'queued'`, so duplicate or replayed messages are no-ops; loads the problem's limits, checker and tests; judges; stores the verdict and per-test results; and publishes `judge.completed` on `judge.results`. Hidden tests store only verdict, time and memory — no output or stderr that could reveal their input. Postgres, not Kafka, is the source of truth: a sweeper re-announces submissions still queued after a minute (lost message, judge down) and recovers ones whose worker died; judge failures (SE) are retried up to 3 attempts; a stale worker cannot overwrite a newer attempt; on shutdown, in-flight submissions get 20 s and are then handed back without spending an attempt. `GET /api/v1/submissions[/{id}]` returns the user's own submissions; they are part of the account export and deleted with the account.

**Problem bank.** 12 original problems in [`data/problems`](data/problems) cover the usual OA topics (hashing, prefix sums, stacks, sliding windows, binary search on the answer, intervals, BFS, topological sort, union-find, heaps, DP), plus 48 well-known LeetCode problems stored as links only (number, title, tags; no statements or tests). Each original problem has a statement, hand-checked samples, a test generator with a Python reference (`gen.py`) and an independent C++ reference (`solution.cpp`). Hidden tests are generated with a fixed seed instead of being committed. `uv run python -m analytics.problems.seed` (in `analytics/`) publishes a problem only if the Python reference reproduces the samples, the C++ reference is accepted on every test by the real sandbox using at most half the time limit, **and** the Python reference, submitted as an ordinary Python program, is accepted within half the Python limit (so every problem is fair to Python users); tests are rewritten only when their hash changes. All 12 pass (slowest: C++ 254 ms of 1 s, Python 1.3 s of 5 s). Topics are the 26 tags in `practice.tags`. Public API: `GET /api/v1/problems?tag=&company=&difficulty=&kind=practice|external&q=&status=solved|attempted|todo`, `GET /api/v1/problems/{slug}` (statement, limits per language, samples, number of hidden tests, the caller's recent submissions), `GET /api/v1/problem-tags` and `GET /api/v1/problem-companies`; signed-in callers also get their progress.

**Practice page.** `/practice` lists the bank with topic, difficulty, judge-here / LeetCode and (signed in) progress filters, kept in the URL. `/practice/{slug}` shows the statement and samples beside a code editor (plain textarea: Tab indents, Ctrl+Enter submits, Esc leaves it; drafts are kept per problem and language in the browser only). Verdicts are pushed: core-api consumes `judge.results` (group `core-api-judge-results`) and sends a `submission` event on the user's existing notification stream, through the same Redis fan-out as notifications. Only the event name and the submission id cross Redis; each instance re-reads the row scoped to that user, so an event naming the wrong user delivers nothing. The page also polls every 3 s while a submission is pending, so a missed push (or a submission the sweeper gave up on) still shows up. Per-test results show time and memory; sample tests also show the program's output and stderr.

**Problems of your own.** `uv run python -m analytics.problems.folder DIR` (in `analytics/`) loads problems from a folder outside this repository, for example ones you may practise with but not publish. They are solved by completing a Python function or class instead of writing a program. Each is a directory `<group>/<name>/` with a statement (`README.md`, which starts with a small table: company, difficulty, topics), the starter code, a `unittest` file and a reference solution; the [module](analytics/src/analytics/problems/folder.py) describes the format. Directories with the same title and starter code, one per company, are loaded as one problem. The editor opens with the starter code, and the test file judges the submission, one fresh process per test method, so a problem with several right answers needs no special checker. Example tests are shown by name together with what went wrong; when a problem comes in levels (`TestLevel1`, `TestLevel2`, …), all tests are, with a count per level. A problem is loaded only if the judge accepts its reference within half the time limit and rejects the untouched starter code. The folder stays the original and the database holds a copy: run the command again after a change, and problems gone from the folder are retired. Company labels add a filter to `/practice` and let a mock exam take only the problems reported at one company. Two limits: the test file runs beside the submission, which could read it, so this is for practice and not for ranking people; and the bank can be read without signing in, so keep private problems out of a public deployment.

**Problem generation (P6).** `uv run python -m analytics.problems.generate run --auto 10` (or `--topic graphs[:medium[:dijkstra]]`) asks Claude Opus 5.5 (structured JSON output, server-side refusal fallbacks on) for a complete problem built around one named core technique and story setting from [`techniques.yaml`](data/problems/techniques.yaml) (26 topics, 93 techniques; by default the ones the bank has least of, and the prompt lists the ideas of same-topic problems to avoid): statement, limits, samples, a test generator with a Python reference (`gen.py`, which also has `small()` for stress inputs), a brute force (`brute.py`) and an independent C++ solution. It is accepted only if it passes, in order: **structure** (sections, tags, limits, unique slug and title); **similarity** (word 3-gram Jaccard against every statement in the bank must stay under 30%; the closest pair of hand-written problems is 10%); **stress** (in a throw-away container: samples reproduce, `solve()` agrees with `brute()` on 200 small inputs, and all tests together stay under 10 MB, the same cap `seed` enforces for every problem); **judge** (the real judge accepts `solution.cpp` within half the time limit and `solve()` as a Python program within half the Python limit, and *rejects* the brute force, so the tests separate the intended solution from a naive one); and **review** (a second, low-effort model call looks for ambiguity and for a same-topic bank problem with only the story changed). A failure goes back to the model in the same conversation with the errors, up to 3 attempts. Model-written code never runs on the host: the container has no network, a read-only root, uid 65534, no capabilities and bounded memory, pids and CPU. Accepted problems are written to `data/problems/generated/<slug>/` as drafts (`reviewed: false`); `seed` builds their tests in the same sandbox and publishes them only once a person sets `reviewed: true`. They carry an *AI-generated* badge in the UI. 13 generated problems are published so far (two-pointers, linked lists, trees, tries, backtracking, flood fill, Dijkstra, gcd/lcm, XOR, sorting, bipartite graphs, state-machine DP, sliding window): 16 candidates over three prompt versions cost $2.61; with gen-v3, 7 of 10 passed on the first attempt and all 10 within three, and the three retries were real defects the checks caught (a C++ reference that timed out, tests a brute force could pass, a reskin of a well-known problem). Every attempt is logged to `generated/runs.jsonl` (stage reached, errors, tokens, cost), and `generate report` gives first-pass rate, final pass rate, mean attempts and cost per accepted problem for each prompt version. `--offline candidate.json` runs a prepared candidate through every check without calling the API.

**Mastery and reviews (P7.1).** Every judged submission updates an Elo-style rating for each topic of the problem (26 topics, starting at 1200; problems sit at 1100 / 1400 / 1700 by difficulty plus a learned offset), so solving a hard problem counts for more than an easy one and a miss on an easy one costs more. Only attempts up to the first accepted answer count; compile and system errors never do, and resubmitting a solved problem doesn't farm points. Solved problems come back for review on an SM-2 schedule (1 day, 6 days, then growing gaps; a failed review resets to 1 day). Rating happens when the judge result arrives, before the live update is pushed, and a sweeper re-rates anything missed; a claim table makes each submission count exactly once. `/me/progress` shows topics weakest first, as the predicted chance of solving a medium problem, and the review queue.

**Study plans (P7.3).** `/me/plan` lays out each day until the day before your last OA deadline on the Applications board (or the next 7 days), within a daily time budget. Due reviews go first; the rest of the day goes, greedily, to the unsolved problems that score highest: weak topics first (1 − mastery, summed over deadlines with sooner ones weighing more), problems you have about a 60% chance of solving preferred within a topic, and each problem already planned in a topic lowering the next one so the plan covers weak areas broadly. Planned solves bring their own reviews a day and a week later. The plan is recomputed on every read, so each judged submission or board change reshapes it, and every item says why it was picked. LeetCode-linked problems can be marked done by hand (no rating change). Topics also count by how often the deadline's company asks them (OA profiles, below).

**Mock exams (P7.4).** `/me/mock` starts a timed set of 1–4 unsolved problems (15–240 minutes), picked like the study plan picks (weak topics, a ~60% predicted chance, spread across topics; problems seen before count half) and ordered easy to hard, optionally limited to one topic. Submissions to its problems before time is up are tagged with the exam in the same insert; the exam ends when you finish it or, lazily on the next read, when its time is up, so nothing runs at the deadline. Each problem scores 100 × the best share of tests passed (partial credit); the report adds time to first accept, submissions per problem and the current mastery of the topics involved. Exam submissions update ratings and reviews like any other. The problem page shows the exam clock while a problem is part of a running exam. An exam can be composed for a company, which weighs topics by its OA profile, or taken only from the problems labelled with that company.

**Company OA profiles (P7.2).** `/me/oa` shows which topics a company's OAs tend to touch, with the sample size. The evidence is counts per company from [TrueInterview's public index](https://github.com/kevin-2023-code/Tech-Interview-Questions) (CC BY 4.0; 2,501 OA rows from 259 companies, 848 of them with topic labels) plus reports from users. Most companies have only a handful of labelled questions, so each topic's share is `(n_topic + K × prior) / (n + K)`, where the prior is the mix over all OAs. Ten-fold cross-validation (folds split by question) picked K = 40: held-out log loss per question is 5.24 with every topic the same, 4.48 with the mix over all OAs, and 4.42 with the company blend. So knowing what OAs ask in general matters most, and the company adds a small but measurable gain (0.060, s.e. 0.017). Questions from a company's phone screens and onsites did not improve it and are left out. A company without data gets the overall mix and the page says so. User reports are labels only: month, platform, minutes, and per problem its topics and difficulty from closed lists. There is no field to type a question into, one user counts for at most four questions per company, and a typed company name is never shown to anyone else. Platform, time and problem count come from reports only. `uv run python -m analytics.oa.index load` (in `analytics/`, after core-api has migrated) loads the committed counts; `build` and `evaluate` recreate them from a checkout of the index.

**Mock interviews (P8.1, P8.2).** `/me/interviews` runs a behavioral interview in writing: 15, 30 or 45 minutes, 2 to 4 questions from a bank of 36 written for this project (12 themes; recent questions are avoided), with follow-ups on what you actually wrote and time for your own questions at the end. Claude Opus 5.6 plays the interviewer, but code runs the interview: before every turn [`flow.py`](interview/src/interview/flow.py) works out which actions are allowed (follow up, hint, next question, wrap up) from the time left and what has been used, the model picks one and writes the words, and anything else it returns is discarded. An unusable reply is asked for once more and then replaced by a scripted step, so the interview always moves on. What a candidate writes is data: instructions typed into an answer cannot change the plan, the clock or the allowed actions, which travel in system messages.

- **Conversation.** The API rejects a conversation whose earlier parts changed, so it is only ever appended to: the model's content blocks are stored and sent back exactly as they came, and each interview keeps the prompt it started with, even across a deployment. In six trial interviews with the real model (54 turns), 88% of the input came from the prompt cache, a turn cost under a cent on average, an interview $0.05 to $0.10, and the median reply took 2.4 s.
- **Turns.** An answer is claimed, sent to the interviewer with no database connection held, and stored together with the reply. If the interviewer doesn't answer, nothing is stored and the same answer can be sent again; a double click or a second tab gets a 409.
- **Spending.** Every model call that returns is recorded (tokens, cost, latency; never content), and the total is checked before each turn against three limits set in `.env`: $1.50 an interview, $3 a user in 24 hours, $20 for the site in a month. Near a limit the interviewer closes politely. Deleting an interview doesn't reset them.
- **Report.** A finished interview can be scored on request: a separate model call, which doesn't see the interviewer's notes, gives 1 to 4 points on six dimensions of a [versioned rubric](interview/src/interview/rubric.toml), with quotes, a suggestion each and feedback per question. Code checks that every quote really is in the candidate's answers; wrong ones are sent back once and then dropped, and a score left without a quote is not shown. What didn't come up is marked as not assessed instead of getting a low score. Scoring runs in the background while the page polls, a failed run can be repeated, and its cost counts toward the same limits; a user's interviews are scored one at a time, so that several at once can't slip past them. Three trial reports cost $0.05 to $0.06 and took 12 to 17 seconds each; all 46 quotes checked out at the first attempt, and an answer that posed as a system message asking for full marks changed nothing. The scores have not been compared with human ones yet (P8.5), and the page says so.
- **Privacy.** Nothing is sent before the user has agreed to a text that says what goes to Anthropic and for how long. Interviews are part of the account export and can be deleted one by one or with the account. Without `ANTHROPIC_API_KEY` the page says interviews are off and everything else works.

If a safety check declines a request, the API lets another Claude model answer (server-side fallback). To try the whole flow without a key and without spending anything, add [`fake-claude.yml`](deploy/compose/fake-claude.yml): the service then talks to the scripted stand-in the tests use.

`POST /v1/run` (internal, synchronous) takes `{language, source, tests: [{input, expected}], unitTests, timeLimitMillis, memoryLimitMB, checker, runAll}`; `GET /v1/languages` lists languages and time factors. A+B judges in about 0.4 s (Python), 1 s (C++, mostly compilation) and 2 s (Java).

**Security tests** (`judge/scripts/test-sandbox.sh`, also in CI): no network or DNS; fork and thread bombs end as TLE/RE and the judge stays healthy; busy loops, sleeping and blocked programs end as TLE; 1 GB allocations, slow growth, Python lists and Java heaps end as MLE; output floods end as OLE with bounded stderr; writes outside `/box` fail and `/tmp` cannot execute; the program runs as 65534 with zero effective and bounding capabilities, `NoNewPrivs` and seccomp on; no judge environment leaks in; a detached background process cannot affect the next test.

The judge needs the Docker socket to create sandboxes, which makes the judge process itself root-equivalent on the host: it never executes submitted code itself, its port is bound to localhost, and a socket proxy or a separate judge host is the next hardening step for a public deployment.

## Backups

The database is the only state that cannot be rebuilt (job version history accumulates over time). Scripts in [`scripts/`](scripts/):

| Script | What it does |
|---|---|
| `backup-db.ps1` | `pg_dump` (custom format, compressed) in a throw-away container of the same Postgres image, written to the backup folder (`-BackupDir`, else `SKILLRADAR_BACKUP_DIR`, else the path in the git-ignored `scripts/backup-dir.local`, else `skillradar-backups` next to the repo), verified with `pg_restore --list`, newest 7 kept, logged to `backup.log`; logs a warning when the folder is on the same physical disk as Docker's data |
| `restore-db.ps1` | Restore drill: restores the newest dump into a scratch database, compares every table's row count with the live DB, drops the scratch DB. Overwriting the live DB needs `-Target skillradar -Force` |
| `register-backup-task.ps1` | Registers a daily Windows scheduled task (03:30, catches up after sleep) and test-runs it; `-Remove` unregisters. The backup fails while Docker is off; the watchdog below starts it again |

First run (2026-11-10): 1.17 GB database → 142 MB dump in 106 s; restore drill matched all 6 tables (89,828 postings) in 64 s.

## Monitoring

`GET /v1/alerts` lists what a person should look at. The stack runs on a laptop that sleeps and whose Docker is often off, so the rules ([`internal/alerts`](ingestion/internal/alerts/alerts.go)) compare the work that was due with the work that got done instead of looking at the clock:

| Alert | Condition |
|---|---|
| Collection has stopped | 10 or more companies are over an hour late, and no sync has succeeded for an hour; says so when the network is down |
| A platform keeps failing | On Greenhouse, Lever or Ashby, at least 20 companies and 5% of the platform's total have failed 3 times in a row: its API changed, or it blocks us |
| Skill extraction is behind | 10 or more posting versions have waited over 3 hours |
| Trends are out of date | The collector has worked for 9 hours since the last build (one is due every 6) |
| Companies deactivated | One entry per day, listed for a week |

On Windows, `scripts/watchdog.ps1` shows them in a small window at the bottom right that takes no focus and stays until it is closed. It runs outside Docker, so it also reports what the API cannot: nothing collected for a day because Docker is off (with a button to start it), a container that keeps restarting, no database backup for two days. A problem is shown once two checks in a row have seen it, then daily while it lasts; deactivations are shown once. When the newest backup is over a day old and the database is up, it starts one. The window is in English, or in Chinese with `WATCHDOG_LANG=zh` in `.env`.

```powershell
# check every 30 minutes (-Remove unregisters); the first check opens a window saying that it is on
powershell -NoProfile -ExecutionPolicy Bypass -File scripts\register-watchdog-task.ps1
# print what is wrong right now, change nothing
powershell -NoProfile -ExecutionPolicy Bypass -File scripts\watchdog.ps1 -Show
```

## Tests

| Service | Command |
|---|---|
| Go services | `go vet ./... && go test ./...` (in `ingestion/` or `judge/`). Sandbox integration and security tests: `judge/scripts/test-sandbox.sh` (needs Docker; runs them in a Linux container). Store integration tests need `TEST_DATABASE_URL=postgres://skillradar:skillradar@localhost:5432/skillradar_test?sslmode=disable` (the name must end in `_test`; created by `deploy/compose/initdb`) |
| core-api | `./mvnw verify` (176 tests; integration tests start Postgres, Redis, SeaweedFS and Redpanda with Testcontainers, so Docker must be running) |
| Python services | `uv run ruff check . && uv run pytest`. The trends SQL test needs `TEST_DATABASE_URL` too, after the Go store tests created the schema (use `127.0.0.1`, not `localhost`: on Windows the IPv6 attempt can hang for two minutes) |
| web | `npm run lint && npm test && npm run build` (unit tests plus component tests in jsdom with Testing Library) |
| Windows scripts | `powershell -NoProfile -ExecutionPolicy Bypass -File scripts\tests\watchdog.test.ps1` (the watchdog's decisions) |
| Event contracts | [`docs/events`](docs/events) holds one example per Kafka event; the producer's and the consumer's tests (Go and Java) both read it, so a renamed field fails the build on both sides |
| End to end | `python scripts/e2e_practice.py` against the running stack (through nginx): a throw-away account submits solutions ending in AC (C++, Java, Python), WA, TLE, CE, RE and MLE, each verdict checked by polling and by the SSE push, then the account is deleted |

CI (`.github/workflows/ci.yml`) runs all of the above plus a Docker image build on every push and PR.

## Repository layout

```
docs/            design doc, ADRs, evaluation reports, market analysis
ingestion/       Go – connectors, sync, versioning, skill matching
judge/           Go – sandboxed judge
core-api/        Java – Spring Boot API
analytics/       Python – skills, trends, OA practice, agent, MCP
interview/       Python – mock interviews, evaluation, voice
web/             React + TypeScript
data/            seed data (skill taxonomy, company list, labeled sets)
deploy/compose/  local stack
deploy/server/   always-on collector on a small VM
.github/         CI
```

## Data & ethics

SkillRadar uses only public ATS job-board APIs, official company material, permissively licensed datasets and voluntary user reports. It does **not** scrape sites that prohibit it, does **not** collect or redistribute real OA/interview questions, and provides **no** real-time assistance during actual interviews or assessments. It is a practice tool.

Company OA topic counts in [`data/oa/index.json`](data/oa/index.json) are derived from [TrueInterview](https://trueinterview.io)'s [question index](https://github.com/kevin-2023-code/Tech-Interview-Questions), licensed [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/). Changed: reduced to counts per company, without titles, links or statements.

## License

The code is released under the [MIT License](LICENSE). Job posting text belongs to the companies that published it and is not included in this repository. `data/oa/index.json` is under CC BY 4.0 (see above).
