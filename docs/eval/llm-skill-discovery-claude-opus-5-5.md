# LLM skill discovery — `claude-opus-5-5` (prompt v1)

Postings analysed: **100** (seed `skillradar-llm-v1`, human eval set excluded). Effort `low`. Tokens: 259,485 in / 39,122 out (≈ $1.82 at standard rates; batch runs cost half).

## Dictionary extractor vs. LLM (silver comparison, not ground truth)

Only skills that exist in the taxonomy are compared.

| Metric | Value |
|---|---|
| LLM skills (mapped to taxonomy) | 697 |
| Dictionary skills | 782 |
| Found by both | 626 |
| Share of LLM skills the dictionary also found | 89.8% |
| Share of dictionary skills the LLM also found | 80.1% |
| Same requirement level, when both found it | 89.1% |

### Most frequent LLM-only skills (likely dictionary misses: alias or phrasing gaps)

| Skill | Postings |
|---|---|
| Data Pipelines | 5 |
| Database Design | 4 |
| Computer Networking | 4 |
| Environmental & EOL Testing | 4 |
| API Design | 4 |
| LLM Evaluation | 3 |
| Statistics | 2 |
| Network Security | 2 |
| System Design | 2 |
| Quality Assurance | 2 |
| Control Systems | 2 |
| AI Coding Tools | 2 |
| Design of Experiments | 2 |
| Data Warehousing | 1 |
| AWS Lambda | 1 |
| Deep Learning | 1 |
| IAM | 1 |
| Time Series Analysis | 1 |
| Prompt Engineering | 1 |
| Code Review | 1 |
| Unit Testing | 1 |
| Sensor Fusion | 1 |
| Git | 1 |
| Microservices | 1 |
| Oracle Database | 1 |

### Most frequent dictionary-only skills (dictionary false positives or LLM omissions)

| Skill | Postings |
|---|---|
| Open Source | 10 |
| Cloud Computing | 10 |
| Machine Learning | 8 |
| AI Agents | 8 |
| Large Language Models | 7 |
| Robotics | 6 |
| Quality Assurance | 5 |
| RF Engineering | 5 |
| System Design | 5 |
| Observability | 4 |
| Algorithms | 4 |
| Technical Writing | 3 |
| CAD | 3 |
| Low-Latency Systems | 3 |
| Operating Systems | 3 |
| Cybersecurity | 3 |
| Data Pipelines | 3 |
| Time Series Analysis | 3 |
| Performance Optimization | 3 |
| Data Acquisition | 2 |
| TypeScript | 2 |
| Design Patterns | 2 |
| Statistics | 2 |
| Security Certifications | 2 |
| Linux | 2 |

## Candidate skills not in the taxonomy

Review before adding anything to `data/skills/taxonomy.yaml`.

| Term | Postings | Required | Preferred |
|---|---|---|---|
| Backend development | 5 | 4 | 1 |
| Data analysis | 5 | 2 | 1 |
| Microsoft PowerPoint | 5 | 4 | 1 |
| APIs | 4 | 3 | 0 |
| Debugging | 4 | 4 | 0 |
| agentic systems | 3 | 2 | 1 |
| Configuration management | 3 | 1 | 0 |
| human data evaluation | 3 | 3 | 0 |
| large-scale data processing | 3 | 3 | 0 |
| Quasi-experimental methods | 3 | 3 | 0 |
| real-time systems | 3 | 0 | 2 |
| Test procedures | 3 | 2 | 1 |
| 3D CAD | 2 | 1 | 1 |
| Admission control | 2 | 1 | 0 |
| AI agent frameworks | 2 | 1 | 1 |
| API integration | 2 | 2 | 0 |
| benchmarking | 2 | 1 | 1 |
| Blueprint reading | 2 | 1 | 1 |
| CAM | 2 | 2 | 0 |
| Capacity planning | 2 | 0 | 1 |
| change management | 2 | 0 | 1 |
| Claude | 2 | 1 | 1 |
| cloud-native architecture | 2 | 2 | 0 |
| correlation analysis | 2 | 2 | 0 |
| Dashboards | 2 | 0 | 0 |
| databases | 2 | 2 | 0 |
| Data governance | 2 | 1 | 0 |
| DFARS | 2 | 0 | 2 |
| Electrical engineering | 2 | 2 | 0 |
| Embedded electronics | 2 | 0 | 1 |
| Ethernet | 2 | 1 | 1 |
| EVM | 2 | 2 | 0 |
| Experimentation | 2 | 2 | 0 |
| Full-stack development | 2 | 1 | 0 |
| HLS | 2 | 0 | 2 |
| HTTPS | 2 | 1 | 1 |
| Idempotency | 2 | 2 | 0 |
| linguistic quality assurance | 2 | 0 | 0 |
| Localization | 2 | 1 | 0 |
| Mechanical engineering | 2 | 2 | 0 |
| Modeling and simulation | 2 | 1 | 1 |
| Monitoring | 2 | 0 | 0 |
| Motion planning | 2 | 1 | 1 |
| Numerical optimization | 2 | 0 | 2 |
| on-call | 2 | 0 | 0 |
| open-weight models | 2 | 0 | 1 |
| OSHA | 2 | 1 | 0 |
| perception | 2 | 1 | 0 |
| performance analysis | 2 | 1 | 0 |
| Permitting | 2 | 0 | 1 |
| platform engineering | 2 | 1 | 1 |
| Pressure Transducers | 2 | 1 | 1 |
| Product analytics | 2 | 2 | 0 |
| Rate limiting | 2 | 2 | 0 |
| Regression testing | 2 | 0 | 0 |
| Requirements traceability | 2 | 0 | 0 |
| SDK development | 2 | 1 | 0 |
| Secrets management | 2 | 1 | 1 |
| security | 2 | 1 | 1 |
| Security Architecture | 2 | 1 | 1 |
