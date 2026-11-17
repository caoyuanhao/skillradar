# LLM skill discovery — `claude-haiku-5-5` (prompt v1)

Postings analysed: **100** (seed `skillradar-llm-v1`, human eval set excluded). Effort `low`. Tokens: 259,485 in / 32,043 out (≈ $0.04 at standard rates; batch runs cost half).

## Dictionary extractor vs. LLM (silver comparison, not ground truth)

Only skills that exist in the taxonomy are compared.

| Metric | Value |
|---|---|
| LLM skills (mapped to taxonomy) | 604 |
| Dictionary skills | 782 |
| Found by both | 555 |
| Share of LLM skills the dictionary also found | 91.9% |
| Share of dictionary skills the LLM also found | 71.0% |
| Same requirement level, when both found it | 82.3% |

### Most frequent LLM-only skills (likely dictionary misses: alias or phrasing gaps)

| Skill | Postings |
|---|---|
| Environmental & EOL Testing | 3 |
| Cloud Computing | 3 |
| Computer Vision | 3 |
| Network Security | 2 |
| API Design | 2 |
| Database Design | 2 |
| AI Coding Tools | 2 |
| LLM Evaluation | 2 |
| Computer Networking | 2 |
| Statistics | 1 |
| Model Inference & Serving | 1 |
| System Design | 1 |
| Infrastructure as Code | 1 |
| Distributed Systems | 1 |
| AWS Lambda | 1 |
| Elasticsearch | 1 |
| ELK Stack | 1 |
| Prompt Engineering | 1 |
| Design of Experiments | 1 |
| Quality Assurance | 1 |
| Oracle Database | 1 |
| Microservices | 1 |
| Data Visualization | 1 |
| Assembly | 1 |
| Virtualization | 1 |

### Most frequent dictionary-only skills (dictionary false positives or LLM omissions)

| Skill | Postings |
|---|---|
| Machine Learning | 13 |
| Open Source | 10 |
| Cloud Computing | 9 |
| Quality Assurance | 8 |
| Large Language Models | 8 |
| AI Agents | 8 |
| Robotics | 6 |
| RF Engineering | 6 |
| Performance Optimization | 6 |
| Algorithms | 5 |
| System Design | 5 |
| Root Cause Analysis | 5 |
| Observability | 5 |
| Data Acquisition | 4 |
| Low-Latency Systems | 4 |
| Data Pipelines | 4 |
| Cybersecurity | 4 |
| Code Review | 4 |
| Data Annotation | 3 |
| Concurrency | 3 |
| Incident Response | 3 |
| Technical Writing | 3 |
| Design Patterns | 3 |
| DevOps | 3 |
| Operating Systems | 3 |

## Candidate skills not in the taxonomy

Review before adding anything to `data/skills/taxonomy.yaml`.

| Term | Postings | Required | Preferred |
|---|---|---|---|
| Microsoft PowerPoint | 5 | 4 | 1 |
| APIs | 3 | 2 | 0 |
| Data analysis | 3 | 0 | 0 |
| Real-time systems | 3 | 0 | 2 |
| 3D CAD | 2 | 1 | 1 |
| Admission control | 2 | 1 | 0 |
| Agentic workflows | 2 | 0 | 0 |
| Bill of materials | 2 | 1 | 0 |
| Calibration | 2 | 0 | 0 |
| Canvas | 2 | 0 | 1 |
| Cloud architecture | 2 | 0 | 0 |
| cloud-native architecture | 2 | 2 | 0 |
| Continuous monitoring | 2 | 0 | 1 |
| Data acquisition systems | 2 | 1 | 0 |
| Ethernet | 2 | 1 | 1 |
| EVM | 2 | 1 | 1 |
| HLS | 2 | 0 | 2 |
| HTTPS | 2 | 1 | 1 |
| Idempotency | 2 | 2 | 0 |
| Modeling and Simulation | 2 | 1 | 1 |
| Numerical optimization | 2 | 0 | 2 |
| Open-weight models | 2 | 0 | 1 |
| Performance analysis | 2 | 1 | 0 |
| Pressure transducers | 2 | 0 | 1 |
| Prototyping | 2 | 0 | 0 |
| quasi-experimental design | 2 | 2 | 0 |
| Replay systems | 2 | 0 | 1 |
| Role-based access control | 2 | 1 | 0 |
| SFTP | 2 | 1 | 1 |
| Slack | 2 | 0 | 0 |
| Smart contracts | 2 | 1 | 0 |
| Software development | 2 | 1 | 1 |
| SSH | 2 | 2 | 0 |
| Star tracker | 2 | 0 | 1 |
| Test procedure development | 2 | 2 | 0 |
| WebRTC | 2 | 1 | 1 |
| Wi-Fi | 2 | 2 | 0 |
| 3D rigid-body transforms | 1 | 1 | 0 |
| 3D scanning | 1 | 0 | 1 |
| 3D spatial analysis | 1 | 0 | 0 |
| 5-axis machining | 1 | 1 | 0 |
| 8D methodology | 1 | 1 | 0 |
| 8D problem solving | 1 | 0 | 1 |
| ABB | 1 | 0 | 1 |
| Accelerometers | 1 | 0 | 1 |
| Acceptance test procedures | 1 | 1 | 0 |
| Access point placement | 1 | 0 | 0 |
| Actuators | 1 | 1 | 0 |
| Adapter tuning | 1 | 0 | 0 |
| Additive manufacturing | 1 | 0 | 1 |
| Aerial fiber construction | 1 | 1 | 0 |
| agent engineering | 1 | 0 | 0 |
| agent harnesses | 1 | 0 | 1 |
| Agentic AI Systems | 1 | 1 | 0 |
| Agentic systems | 1 | 1 | 0 |
| Agent orchestration frameworks | 1 | 0 | 1 |
| AI agent design | 1 | 1 | 0 |
| AI agent frameworks | 1 | 0 | 1 |
| AI-assisted workflows | 1 | 0 | 1 |
| AI-augmented workflows | 1 | 0 | 0 |
