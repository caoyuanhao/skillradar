# SkillRadar

Job-market intelligence and interview prep for tech job seekers. SkillRadar continuously collects and **versions** job postings from public company career boards, then uses them to answer:

1. **What skills does the market want, and how is that changing?**
2. **How far am I from my target role, and what should I learn first?**
3. **What changed in the postings I'm watching?**
4. **What does a company's OA cover, and how should I practice?** (verified AI-generated problems + sandboxed judge)
5. **How does a company interview, and how am I doing?** (company-style mock interviews + calibrated evaluation)

> Status: **P0 – skeleton** (all services boot, report health, and are tested in CI). See the [design doc](docs/DESIGN.md) for the full plan and milestones.

## Architecture

```
web (React/TS) ──► core-api (Java/Spring Boot) ──► analytics (Python/FastAPI)
                         │                         interview (Python/FastAPI)
                         ▼
   ingestion (Go) ──► Kafka (Redpanda locally) ──► judge (Go)
                         │
   PostgreSQL + pgvector · Redis · S3-compatible storage (SeaweedFS locally)
```

| Service | Language | Port (host) | Health | Responsibility |
|---|---|---|---|---|
| `core-api` | Java 25 · Spring Boot 4 | 8080 | `/actuator/health` | Users, watchlist, applications, notifications, readiness |
| `ingestion` | Go | 8081 | `/healthz` `/readyz` | Connectors, incremental sync, versioning, skill matching |
| `judge` | Go | 8082 | `/healthz` `/readyz` | Sandboxed code execution |
| `analytics` | Python 3.12 · FastAPI | 8001 | `/healthz` `/readyz` | Skills, trends, resume, OA practice, agent, MCP |
| `interview` | Python 3.12 · FastAPI | 8002 | `/healthz` `/readyz` | Mock interviews, evaluation, voice |
| `web` | TypeScript · React 19 | 5173 (dev) / 3000 (container) | — | UI (currently a system-status page) |

## Quick start

**Prerequisites:** Docker Desktop (Compose v2), Go 1.27+, JDK 25, Maven (or the bundled `./mvnw`), Python 3.12 + [uv](https://docs.astral.sh/uv/), Node 24.

```bash
# 1. Infrastructure: Postgres, Redis, Redpanda (Kafka API), SeaweedFS (S3 API)
docker compose -f deploy/compose/docker-compose.yml up -d

# 2a. Everything in containers
docker compose -f deploy/compose/docker-compose.yml --profile apps up -d --build
#     → open http://localhost:3000

# 2b. …or run services on the host for development
cd core-api  && ./mvnw spring-boot:run
cd ingestion && go run ./cmd/ingestion
cd judge     && PORT=8082 go run ./cmd/judge
cd analytics && uv run uvicorn analytics.main:app --port 8001 --reload
cd interview && uv run uvicorn interview.main:app --port 8002 --reload
cd web       && npm install && npm run dev      # → http://localhost:5173

# Optional Kafka UI on http://localhost:8088
docker compose -f deploy/compose/docker-compose.yml --profile tools up -d
```

Copy `.env.example` to `.env` to change ports or credentials; every value has a default.

> **Windows note:** if `JAVA_HOME` points at an older JDK, Maven will fail with "release version 25 not supported". Point `JAVA_HOME` at JDK 25 for this project.

## Tests

| Service | Command |
|---|---|
| Go services | `go vet ./... && go test ./...` (in `ingestion/` or `judge/`) |
| core-api | `./mvnw verify` |
| Python services | `uv run ruff check . && uv run pytest` |
| web | `npm run lint && npm test && npm run build` |

CI (`.github/workflows/ci.yml`) runs all of the above plus a Docker image build on every push and PR.

## Repository layout

```
docs/            design doc, ADRs, evaluation reports
ingestion/       Go – connectors, sync, versioning, skill matching
judge/           Go – sandboxed judge
core-api/        Java – Spring Boot API
analytics/       Python – skills, trends, OA practice, agent, MCP
interview/       Python – mock interviews, evaluation, voice
web/             React + TypeScript
data/            seed data (skill taxonomy, company list, labeled sets)
deploy/compose/  local stack
.github/         CI
```

## Data & ethics

SkillRadar uses only public ATS job-board APIs, official company material, permissively licensed datasets and voluntary user reports. It does **not** scrape sites that prohibit it, does **not** collect or redistribute real OA/interview questions, and provides **no** real-time assistance during actual interviews or assessments. It is a practice tool.
