# LLM skill discovery — `claude-opus-5-5` (prompt v1)

Postings analysed: **1999** (seed `skillradar-llm-v1`, human eval set excluded). Effort `low`. Tokens: 5,347,757 in / 875,373 out (≈ $38.90 at standard rates; batch runs cost half).

## Dictionary extractor vs. LLM (silver comparison, not ground truth)

Only skills that exist in the taxonomy are compared.

| Metric | Value |
|---|---|
| LLM skills (mapped to taxonomy) | 15,366 |
| Dictionary skills | 17,362 |
| Found by both | 13,956 |
| Share of LLM skills the dictionary also found | 90.8% |
| Share of dictionary skills the LLM also found | 80.4% |
| Same requirement level, when both found it | 89.0% |

### Most frequent LLM-only skills (likely dictionary misses: alias or phrasing gaps)

| Skill | Postings |
|---|---|
| LLM Evaluation | 72 |
| Quality Assurance | 60 |
| Computer Networking | 51 |
| Unit Testing | 46 |
| Root Cause Analysis | 44 |
| Test Automation | 43 |
| API Design | 40 |
| Database Design | 39 |
| Prompt Engineering | 33 |
| Agile | 33 |
| Distributed Systems | 30 |
| System Design | 29 |
| Data Annotation | 29 |
| AI Agents | 26 |
| Integration Testing | 25 |
| Performance Optimization | 24 |
| Data Visualization | 23 |
| Environmental & EOL Testing | 23 |
| Stream Processing | 22 |
| AI Coding Tools | 22 |
| Data Pipelines | 21 |
| Large Language Models | 19 |
| Design for Manufacturing | 19 |
| Design of Experiments | 18 |
| Embedded Systems | 18 |

### Most frequent dictionary-only skills (dictionary false positives or LLM omissions)

| Skill | Postings |
|---|---|
| Cloud Computing | 229 |
| Open Source | 184 |
| Machine Learning | 151 |
| Quality Assurance | 139 |
| System Design | 136 |
| Algorithms | 122 |
| AI Agents | 109 |
| Robotics | 91 |
| Large Language Models | 85 |
| Cybersecurity | 76 |
| Firmware | 74 |
| Technical Writing | 72 |
| RF Engineering | 66 |
| Control Systems | 64 |
| GPUs | 61 |
| Code Review | 55 |
| Operating Systems | 52 |
| Low-Latency Systems | 51 |
| DevOps | 48 |
| Statistics | 44 |
| Security Certifications | 42 |
| Time Series Analysis | 40 |
| Computer Networking | 40 |
| Performance Optimization | 39 |
| EDA Tools | 37 |

## Candidate skills not in the taxonomy

Review before adding anything to `data/skills/taxonomy.yaml`.

| Term | Postings | Required | Preferred |
|---|---|---|---|
| Data analysis | 83 | 43 | 14 |
| Backend development | 73 | 60 | 5 |
| APIs | 72 | 38 | 11 |
| Configuration management | 70 | 31 | 13 |
| Monitoring | 70 | 20 | 12 |
| Debugging | 69 | 43 | 4 |
| Full-stack development | 62 | 38 | 8 |
| Systems engineering | 58 | 42 | 9 |
| Dashboards | 56 | 9 | 8 |
| Claude | 53 | 29 | 8 |
| Prototyping | 53 | 13 | 5 |
| Containers | 50 | 32 | 12 |
| Ethernet | 50 | 28 | 17 |
| Simulation | 49 | 8 | 11 |
| CAN | 42 | 22 | 18 |
| Data governance | 41 | 16 | 11 |
| Scripting | 40 | 20 | 18 |
| Real-time systems | 39 | 11 | 14 |
| Relational databases | 39 | 35 | 2 |
| Commissioning | 37 | 9 | 8 |
| Capacity planning | 36 | 2 | 7 |
| Frontend development | 35 | 23 | 7 |
| Regression testing | 35 | 6 | 4 |
| Telemetry | 35 | 8 | 9 |
| Automation | 34 | 12 | 6 |
| System integration | 34 | 14 | 5 |
| Data engineering | 33 | 17 | 7 |
| Verification and validation | 32 | 15 | 5 |
| Logging | 31 | 13 | 7 |
| Microsoft PowerPoint | 31 | 18 | 8 |
| Benchmarking | 30 | 6 | 3 |
| Avionics | 29 | 8 | 11 |
| Databases | 29 | 19 | 3 |
| Electrical schematics | 29 | 16 | 10 |
| High availability | 29 | 23 | 1 |
| Access control | 28 | 15 | 2 |
| Alerting | 28 | 8 | 2 |
| Lean Manufacturing | 28 | 10 | 16 |
| SaaS | 28 | 15 | 10 |
| Six Sigma | 28 | 8 | 19 |
| Web development | 28 | 4 | 23 |
| MES | 27 | 6 | 16 |
| Secrets management | 27 | 11 | 4 |
| Engineering drawings | 26 | 15 | 7 |
| Machining | 26 | 15 | 10 |
| Mechanical design | 26 | 21 | 3 |
| PCB layout | 26 | 19 | 2 |
| Requirements management | 26 | 15 | 5 |
| Requirements traceability | 26 | 6 | 4 |
| FMEA | 25 | 9 | 5 |
| Risk assessment | 25 | 6 | 1 |
| Routing | 25 | 16 | 4 |
| Thermal analysis | 25 | 9 | 6 |
| Trade studies | 25 | 2 | 6 |
| Caching | 24 | 12 | 3 |
| Clean Architecture | 24 | 23 | 1 |
| Container orchestration | 24 | 15 | 6 |
| Data quality | 24 | 9 | 2 |
| Kotlin Coroutines | 24 | 24 | 0 |
| PCIe | 24 | 13 | 7 |
