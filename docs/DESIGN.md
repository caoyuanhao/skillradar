# SkillRadar 设计文档

> 版本：v0.1（2026-11-08）　状态：草案，边做边更新

## 0. 概述

**一句话定位**：面向技术岗求职者的全流程情报与备战平台——从公司招聘页持续采集并版本化 JD，回答：

1. **市场要什么技能、在怎么变？**（技能情报）
2. **我离目标岗位差多少、先学什么？**（个人差距与学习优先级）
3. **我关注的岗位发生了什么变化？**（JD 变更追踪）
4. **目标公司的 OA 考什么、我怎么练？**（OA 备战 + 生成题 + 判题）
5. **目标公司怎么面试、我练得怎么样？**（面试情报 + 模拟面试 + 评估）

**定位边界**：不是招聘/投递平台（Handshake / LinkedIn 负责投递入口），而是求职者侧的**数据层 + 决策层 + 训练层**，与现有平台互补。

### 0.1 设计原则

- **数据合规优先**：只用公开 API、官方资料与用户自愿上报；不抓取禁止抓取的网站；不收集/传播 OA 与面试原题。
- **结构化优先于自由文本**：画像、技能、评分全部落成结构化字段，LLM 只做抽取/生成，数字永远来自查询。
- **LLM 输出必须可验证**：生成的题目要通过对拍；评分要引用证据并做一致性校验。
- **只做练习，不做作弊**：明确不提供真实面试/OA 中的实时辅助功能。
- **规则优先、LLM 兜底**：能用确定性算法解决的不调用 LLM，控制成本与可解释性。

---

## 1. 用户与核心场景

**目标用户**：CS 学生 / 新毕业生 / 转码求职者（首个用户：作者本人）。

| 场景 | 用户动作 | 系统产出 |
|---|---|---|
| 了解市场 | 选岗位方向、地点、级别 | 技能热度、增长、新兴技能、共现图、公司技术栈画像 |
| 评估自己 | 上传简历 | 技能识别、按市场加权的学习优先级 |
| 跟踪岗位 | 关注公司/岗位、标记投递 | JD 变更/下架通知、新旧 diff、投递时 JD 快照 |
| 准备 OA | 录入 OA 截止日期 | 公司 OA 画像、掌握度、每日计划、生成同类题、在线判题、模拟考 |
| 准备面试 | 录入面试日期 | 面试风格画像、模拟面试（文字/语音）、评分报告、故事库补缺 |
| 统一视图 | 打开公司准备度面板 | 技能/OA/面试三项准备度 + 今日计划 + JD 动态 |
| AI 入口 | 自然语言提问 / 在 Claude 中通过 MCP 查询 | 基于真实数据的回答与计划 |

---

## 2. 模块总览

| # | 模块 | 核心职责 | 主要服务 |
|---|---|---|---|
| ① | 采集与版本化 | 多源 Connector、增量同步、diff、版本、软删除 | ingestion (Go) |
| ② | 技能抽取与归一化 | 技能本体、Aho-Corasick、LLM 兜底、新兴技能发现 | ingestion (Go) + analytics (Py) |
| ③ | 趋势分析 | 周度聚合、增长/新兴、共现图、公司画像、JD 变更分析 | analytics (Py) |
| ④ | 个人层 | 用户、简历解析、学习优先级、关注列表、投递看板、通知 | core-api (Java) + analytics |
| ⑤ | AI 接口 | Agent、MCP Server、每周市场周报 | analytics (Py) |
| ⑥ | OA 备战 | OA 画像、掌握度、学习排程、题目生成+对拍、判题沙箱、模拟考 | core-api + analytics + judge (Go) |
| ⑦ | 面试情报与模拟 | 面试风格画像、面试官 Agent、评分 Agent、故事库、语音模式、系统设计 | interview (Py) + core-api |
| ⑧ | 准备度面板 | 按公司汇总 ①④⑥⑦，生成今日计划 | core-api + web |

---

## 3. 架构

```
                         Web (React + TypeScript + Vite)
          看板 / 共现图 / 准备度面板 / 代码编辑器 / 模拟面试 / 白板
                │ REST + GraphQL            │ SSE            │ WebSocket (面试/语音)
                ▼                           ▼                ▼
┌──────────────────────── core-api (Java 21+ / Spring Boot) ─────────────────────────┐
│ Auth(JWT) · 用户/简历 · 关注列表 · 投递看板 · 通知(SSE) · OA/面试日程 · 准备度聚合   │
│ GraphQL(趋势查询) · 学习排程 · API 网关职责（限流、鉴权）                            │
└──────┬───────────────────────────┬─────────────────────────────┬───────────────────┘
       │ REST                      │ REST                        │ REST/WS
       ▼                           ▼                             ▼
 analytics (Py/FastAPI)      judge (Go)                    interview (Py/FastAPI)
 ├ 技能 LLM 兜底抽取         ├ 提交队列消费者               ├ 面试官 Agent（状态机）
 ├ 周度聚合/共现(批处理)      ├ Docker 沙箱执行              ├ 评分 Agent（rubric）
 ├ 简历解析、学习优先级       ├ 多语言 Py/Java/C++           ├ 故事库
 ├ 题目生成+对拍验证流水线    └ 结果回写                     └ 语音：ASR/TTS/VAD 流式
 ├ 掌握度(Elo)/SM-2
 └ Agent / MCP / 周报                 ▲
       ▲                              │
       │ Kafka                         │ Kafka
       │                               │
 ingestion (Go)  ──────────────────────┘
 ├ Connectors: Greenhouse / Lever / Ashby / Kaggle / 手动
 ├ 调度（分级频率）+ Redis 分布式锁
 ├ diff / 版本 / 软删除 / Outbox
 └ Aho-Corasick 技能匹配

 存储：PostgreSQL 16（按服务分 schema；pgvector；预聚合表）· Redis（缓存/锁/限流/会话）
       对象存储 S3（本地 SeaweedFS；简历、面试录音、生成题数据包）
 消息：Kafka 协议（本地 Redpanda 单节点，云上 MSK / Kafka）
 观测：OpenTelemetry → Prometheus + Grafana（+ Tempo/Jaeger 链路）
 部署：Docker Compose（本地）→ kind（K8s）→ AWS（Terraform：EKS 或 ECS + RDS + S3）
 CI/CD：GitHub Actions（lint、test、build、镜像推送、部署）
```

### 3.1 服务划分理由

| 服务 | 语言 | 理由 |
|---|---|---|
| ingestion | Go | 高并发 I/O、长时运行 worker、算法（Aho-Corasick）性能 |
| judge | Go | 进程/容器编排、并发 worker pool、资源控制 |
| core-api | Java / Spring Boot | 面向用户的业务、事务、鉴权、GraphQL，生态成熟 |
| analytics | Python / FastAPI | 数据分析、ML、LLM 生态 |
| interview | Python / FastAPI | 流式 LLM、ASR/TTS、WebSocket；与 analytics 分开以隔离延迟敏感负载 |
| web | TypeScript / React | 前端 |

### 3.2 技术栈（初定）

| 类别 | 选型 |
|---|---|
| 前端 | React 18、TypeScript、Vite、TanStack Query、Recharts/ECharts、Cytoscape.js（共现图）、Monaco Editor（代码）、Excalidraw（系统设计白板） |
| Java | Java 25、Spring Boot 4、Spring Security、Spring Data JPA、Flyway、Spring for GraphQL、Spring Kafka、JUnit 5、Testcontainers |
| Go | 标准库 net/http、pgx、segmentio/kafka-go 或 franz-go、go-redis、testify |
| Python | FastAPI、Pydantic、SQLAlchemy、Alembic、pandas/polars、scikit-learn、PyTorch（可选）、sentence-transformers、pytest |
| LLM | 提供商抽象层（Claude 为默认），结构化输出（JSON schema），Prompt 版本化 |
| 数据 | PostgreSQL 16 + pgvector、Redis 7、Kafka 协议（本地 Redpanda）、S3（本地 SeaweedFS；MinIO 已停止发布社区版镜像） |
| 基础设施 | Docker Compose、kind、Helm（可选）、Terraform、GitHub Actions |
| 观测 | OpenTelemetry、Prometheus、Grafana |

---

## 4. 模块详细设计

### ① 采集与版本化

**Connector 接口（适配器模式）**
```go
type Connector interface {
    Source() string                               // "greenhouse" | "lever" | ...
    ListJobs(ctx, company Company) ([]RawJob, error) // 返回该公司当前全部在招岗位
    GetJob(ctx, company Company, externalID string) (*RawJob, error) // 单岗位刷新；404 → 已关闭
}
```

**数据源**
- Greenhouse：`https://boards-api.greenhouse.io/v1/boards/{token}/jobs?content=true`
- Lever：`https://api.lever.co/v0/postings/{company}?mode=json`
- Ashby：`https://api.ashbyhq.com/posting-api/job-board/{company}`
- Kaggle 历史数据集：一次性导入（冷启动、趋势回填）
- 手动：用户粘贴 JD 文本/链接
- 公司名单种子：GitHub 公开实习列表仓库 → 识别 ATS 类型与 board token

**同步算法（每家公司）**
1. 获取 Redis 分布式锁 `lock:sync:{company}`（防多副本重复同步）。
2. 拉取全量在招列表；HTML 清洗 → 规范化文本 → `content_hash = sha256(norm_text)`。
3. 与 DB 中 `status=OPEN` 的岗位对比：
   - 新 ID → INSERT job + 首个 version，发 `job.created`
   - hash 变化 → INSERT 新 version，发 `job.updated`
   - 未返回 → `miss_count += 1`；`miss_count >= 3` → `status=CLOSED`，发 `job.closed`
   - 再次出现 → `miss_count = 0`（若已关闭则重开，发 `job.reopened`）
   - `closed_at` 记为最后一次被列出的时间（`last_seen_at`），而不是确认消失的时间（连续 3 次未出现，冷门公司要晚 5–8 天），否则趋势会把它多算成几天"在招"。
   - 空列表保护：有 ≥3 个在招岗位时整页返回空，视为异常，本次不计 miss。保护有效期 7 天：该公司所有在招岗位都已超过 7 天未被列出，说明招聘页是真空了（公司迁走了 ATS），miss 照常累计。没有这个期限时，迁走的公司岗位会永远"在招"。
   - 单岗位刷新（`POST /v1/jobs/{id}/refresh`）确认岗位已下线就立即关闭，不等 3 次。Ashby 没有单岗位接口，只能在整个看板里找：看板列出了别的岗位、唯独没有这个，才算下线；看板为空或整个 404 时返回错误、不改动岗位，留给定时同步按上面的规则判断。
   - 停用公司：看板至少 5 次返回 404、首尾相隔至少 7 天、期间没有一次成功同步，才视为已迁走。超时、5xx 等其他失败既不计入也不清零（说明不了看板是否还在）。只数次数不够：重试从 5 分钟起翻倍，5 次只需 75 分钟，2026-12-14 曾因此误停一家 94 分钟内 404 五次、之后又恢复的公司。
   - 停用时在同一事务内关闭其全部在招岗位（发 `job.closed`）；启动时补关历史上已停用公司遗留的在招岗位（幂等）。
4. 所有写入与 outbox 记录在同一事务；relay 进程把 outbox 投递到 Kafka。
5. 写入幂等：`ON CONFLICT (source, external_id)`。

**调度分级**
| 档位 | 条件 | 频率 |
|---|---|---|
| hot | 有用户关注/投递 | 1–2 小时 |
| normal | 其他 | 24 小时 |
| cold | 连续 30 天无变化 | 72 小时 |
- 加随机抖动；全局限速（如 1 req/s/源）；失败指数退避；同一平台大面积连续失败时告警（§9）。
- 积压时连续派发：调度器每 30 s 取一批到期的公司（worker 数 × 4 = 16 家）；一批取满说明还有积压（笔记本关机后重开时全部到期），就立即取下一批，不等下一个 30 s。两次等待之间每家最多派发一次，否则 Redis 故障时（没有一家能加锁，全都仍然到期）同一批会被不停重试。补完 1,740 家由 54 分钟降到约 14 分钟，此时瓶颈是单个平台每秒 1 次请求（Greenhouse 772 家，至少 13 分钟）。按平台分配 worker 模拟只再快 1 分钟，没有做。
- 断网熔断：连续 5 家公司都是 DNS/连接失败（笔记本刚唤醒、断 Wi-Fi）时暂停派发，这段时间的失败不记到公司头上（不退避、不累计连续失败）；每次只放一家去试探，间隔 30 s 起翻倍、最长 5 min，任一 ATS 有应答即恢复。
- 懒刷新：用户打开岗位详情时若 `last_checked_at` 超过阈值，调用 `GetJob` 单独刷新。

### ② 技能抽取与归一化

**技能本体（taxonomy）**
- `skills(canonical_name, category, parent_id)`，`skill_aliases(alias → skill_id)`
- 初始约 500 个技能：手工 + 公开技能列表整理；类别如 Language / Framework / Cloud / Data / AI / Practice。
- 层级：EKS → Kubernetes → Container Orchestration → Cloud。

**抽取流水线**
1. 分段：识别 Requirements / Preferred / Responsibilities 等段落标题。
2. **Aho-Corasick**（自实现）一次扫描匹配全部别名；处理词边界、大小写、特殊符号（C++、C#、.NET、Node.js）。
3. 消歧规则：如 "Go" 需要上下文（"Go/Golang"、与其他语言并列）才算语言；"R" 同理。
4. 要求级别：所在段落 → REQUIRED / PREFERRED；无法判定交给 LLM。
5. **LLM 兜底**：对段落中未匹配到的技术名词做结构化抽取 → 写入 `skill_candidates`（计数、首次出现时间）。
6. 新兴技能审核：候选词出现次数超过阈值后进入审核队列，人工确认后并入本体（或作为别名）。
7. 其他字段：经验年限、学历、签证 sponsorship 说明、薪资区间（正则 + LLM）。

**评估**：人工标注 100+ JD 作为金标准集，报告 precision / recall / F1 与 LLM 调用占比；CI 中做回归测试。

### ③ 趋势分析

- **周度预聚合**（每晚批处理）：`skill_weekly_stats(week, skill_id, role, location, level, job_count, share)`
  - 口径：以“该周内处于 OPEN 状态的岗位”为分母；支持 REQUIRED / ALL 两种口径。
- **增长与新兴**：环比、8 周斜率；新兴 = 近 N 周首次出现且增长显著。
- **共现图**：`skill_cooccurrence(week, a, b, count)`，计算 lift / PMI 以过滤高频噪声；前端力导向图。
- **公司画像**：公司技术栈（技能分布）及随时间变化；招聘活跃度。
- **JD 变更分析**：修改了哪些技能要求、岗位平均存活天数、关闭前的修改模式。
- **样本偏差标注**：在 UI 中注明数据来源构成（ATS 类型、公司规模分布）。
- 查询经 GraphQL 暴露，Redis 缓存热点查询。`/graphql` 匿名可用，每个根字段都是一次 analytics 请求（缓存只按完全相同的参数命中），所以限制单个请求的代价：根字段每个 10 分、上限 100（最多 10 个根字段，前端每次只发 1 个），深度上限 20（GraphiQL 的自省查询约 13 层），超限在执行前拒绝。

### ④ 个人层

- **认证**：Spring Security + JWT（access + refresh）；后续可加 OAuth（Google / GitHub）。
- **简历**：PDF 上传至对象存储 → 解析（文本抽取 + LLM 结构化：技能、项目、经历）→ Pydantic schema 校验 → 映射到技能本体 → 用户可手动修正。
- **学习优先级**：
  ```
  priority(skill) = demand(skill | 目标岗位) × growth(skill) × ease(skill | 已会技能) × [用户未掌握]
  ease = 与用户已会技能在共现图上的加权邻近度
  ```
- **关注列表**：公司 / 岗位；订阅 `job.updated` / `job.closed` / 匹配的新岗位。
- **投递看板**：状态（想投 / 已投 / OA / 面试 / Offer / 拒绝），投递时保存 JD 快照；岗位状态与投递状态独立。
- **通知**：Kafka 事件 → 通知服务 → SSE 推送 + 站内信；可扩展邮件。JD diff 视图。
- **匹配推荐**（轻量）：简历向量 × JD 向量召回 + 技能重合度 + 意向过滤重排序。

**实现情况（P4，2026-12）**——与上面的初始方案相比有以下取舍：

- **认证**：access token 15 分钟、只存在浏览器内存；refresh token 为不透明随机串，存 httpOnly + SameSite=Strict cookie（路径限定 `/api/v1/auth`），每次使用即轮换，旧 token 被重放则吊销整个 token 家族（首次使用后 30 s 内的重放除外：多个标签页共用一个 cookie、同时刷新时，每个都拿到同一家族里的新 token）；邮箱不存在时也比对一次假哈希，避免时序泄露账号是否存在；限流放在 Redis（Redis 不可用时放行）：失败登录按“邮箱 + 客户端地址”10 次 / 15 分钟（别人在自己的地址上猜密码，锁不住账号主人）、按客户端地址跨邮箱 50 次 / 15 分钟（撞库），注册按地址 5 次 / 小时；计数键先带过期时间创建再自增，不会留下永不过期的键。客户端地址由 nginx 以 `X-Forwarded-For` 覆盖写入（不追加，客户端伪造的值无效），core-api 用 `forward-headers-strategy: native` 只信任内网代理。注意 Docker Desktop 的端口转发会抹掉来源地址（所有外部请求都显示为网关 172.18.0.1），本机部署时这些限制实际上是全局的；Linux 主机上可以拿到真实地址。OAuth 未做。
- **简历**：没有用 LLM 结构化，而是 PDFBox 抽文本后调用 ingestion 的 `POST /v1/extract`，与 JD 用同一套技能本体和抽取引擎——用户画像与市场数据口径一致、零 LLM 成本、可离线评估。用户的确认 / 删除 / 手动添加记录在 `user_skills.state` 与 `source`，重新上传简历不会覆盖。项目 / 经历结构化留到模拟面试（P8）需要时再做。
- **学习优先级**：实际公式为
  ```
  score = demand × growth_factor × adjacency_factor
  demand          = share × (0.5 + 0.5 × required_share)        -- 目标 family × level 的开放角色
  growth_factor   = exp(clamp(R² × 相对斜率, ±0.3))              -- 取 family 级（level=all）趋势，避免细分切片噪声
  adjacency_factor = 0.5 + 0.5 × max P(skill | 用户已会技能)     -- 来自共现表
  ```
  加入 required_share 是因为 Code Review 这类“常被提到但很少硬性要求”的技能原本排名虚高。每条结果附一句解释。
- **投递看板**：首次进入 applied 及之后状态时保存 JD 快照（只存一次）；状态流转记录在 `application_events`；JD 在快照后有变化时在看板上标记。
- **通知**：core-api 以消费组 `core-api-notifications` 消费 `jobs.changed`，按关注的岗位、关注的公司（新岗位）和已投递的岗位展开，`(user_id, event_id)` 唯一约束保证幂等；事务提交后经 Redis pub/sub 广播，任一实例上的 SSE 连接都能收到（多实例可扩展）。前端用 fetch 读 SSE（可带 Bearer 头），断线指数退避重连。邮件未做。
- **JD diff**：java-diff-utils 行级 diff，超过 6 行的不变段折叠为首尾各 2 行；技能变化（新增 / 删除 / 要求级别变化）取自两个版本的抽取结果。
- **数据导出与删除**：`GET /me/export` 导出全部个人数据；`DELETE /me` 需再次输入密码，先删对象存储中的简历文件，再级联删除数据库记录。
- **匹配推荐**：未做，依赖 job embedding，推迟到 P9 与 Agent 一起做。

### ⑤ AI 接口

- **Agent（工具调用）**：工具如 `get_skill_trends`、`get_company_profile`、`get_my_applications`、`get_my_gaps`、`get_oa_profile`、`create_study_plan`；系统提示要求数字只能来自工具结果。
- **MCP Server**：把市场数据与（授权后的）个人数据以 MCP 工具暴露，供 Claude 等客户端使用；只读为主，鉴权用个人访问令牌。
- **每周市场周报**：SQL 产出数据 → LLM 写摘要 → 校验所有数字均出现在数据中 → 推送。

### ⑥ OA 备战

**6a. OA 画像**（`oa_profiles`）
- 字段：公司、岗位类型、平台、题量、时长、题型分布、难度分布、语言限制、样本数、来源、更新时间。
- 来源：官方资料、平台公开格式、用户上报（只报标签：题型、难度、时长，不报题面）。
- 用户上报可信度：去重、异常值检测、样本量显示；样本不足时用同类公司先验平滑（贝叶斯平均）。

**实现情况（P7.2 OA 画像）**：
- 来源：TrueInterview 公开索引（GitHub 仓库，表格 CC BY 4.0，需署名）+ 用户上报。平台官方格式未收录：CodeSignal 官方页面无法访问，未核实的数字不写入，平台 / 时长 / 题量只来自上报。
- `analytics.oa.index build` 只统计“该公司轮次含 OA”的题，产出每公司计数 `data/oa/index.json`（259 家公司、2,501 条，其中 848 条有题型标签），不含标题、链接、题面；`load` 写入 `practice.oa_index` / `oa_index_companies`（V13）。公司名用 SQL 函数 `practice.company_key` 归一，加载端与 core-api 共用一个定义；不关联 `ingestion.companies`，因为索引里很多公司（Google、Amazon 等）不在抓取范围。
- 平滑：`share(t) = (n_t + K·prior_t) / (n + K)`，prior 为全部 OA 的题型分布。K 由 10 折交叉验证（按题目分折，标准误按公司聚类）选出，留出 log loss：各题型等权 5.24，全体 OA 分布 4.48，K=10 / 20 / 40 / 80 / 160 为 4.46 / 4.42 / 4.42 / 4.43 / 4.45，取 40（比全体分布低 0.060，标准误 0.017）。混入该公司电话面 / 现场面的题没有改善，不用。
- “同类公司先验”改为“全体 OA 先验”：没有可靠的公司类别标签；公司间差异本身不大。
- 索引没有的细分题型（BFS、DFS、并查集、最短路、前缀和、单调栈）按父题型的固定比例折算，比例来自索引的自由标签；design 用面向对象设计题的占比。
- 上报（`practice.oa_reports`）：月份、平台、时长、每题的题型与难度，全部是闭合选项，没有可填题面的字段，所以不需要文本过滤。公司名是唯一自由文本，只回显给本人。每人每公司每月一条；一人对一家公司最多按 4 题计；时长与题量取中位数。未做岗位类型维度（数据里标注太少）。
- 使用：权重缩放到均值 1（否则没有画像的公司会压过有画像的）。排程按截止日公司的画像加权，并返回依据的样本量；模拟考可选公司。没有数据的公司用全体 OA 分布，页面明确说明；没有加载索引时退回等权。
- 接口：`GET /api/v1/oa/companies?q=`、`GET /api/v1/oa/profile?company=`、`GET/POST /api/v1/me/oa-reports`、`DELETE /api/v1/me/oa-reports/{id}`。上报随账号导出、级联删除。前端 `/me/oa`。

**6b. 题库**
- 自建/生成题：完整存储（题面、标准解、暴力解、数据生成器、测试用例）。
- 外部题：只存 LeetCode 题号、标题、标签、难度、链接，不存题面。
- 题型标签体系与技能本体类似（数组/哈希、双指针、滑动窗口、二分、BFS/DFS、DP、贪心、堆、并查集、Trie、拓扑排序……）。
- 题目 embedding 用于相似度去重与“相似题推荐”。

**6c. 掌握度模型**
- v1：按题型的加权正确率（难度、用时、是否看提示）。
- v2：**Elo**——用户在每个题型上有 rating，题目有难度 rating，每次提交更新双方。
- 复习：**SM-2** 间隔重复，以题为单位安排复习。
- 导入：支持手动导入外部做题记录（CSV）。

**6d. 学习排程**
- 输入：多个 OA / 面试截止日期、每日可用时长、各公司画像、掌握度、复习队列。
- 优先级：`Σ_公司 w_deadline × freq(题型 | 公司) × (1 − mastery) × difficulty_factor`
- 求解：v1 贪心逐日分配；v2 整数规划（OR-Tools）带约束（每日时长、题型多样性、截止前一天安排模拟考）。
- 计划随提交结果动态重排。

**6e. 题目生成与验证流水线**
```
请求(题型, 难度, 公司风格, 语言)
  → ① 生成：题面 + 约束 + 标准解 + 暴力解 + 随机数据生成器 + 若干手写边界用例
  → ② 结构校验：JSON schema、约束完整性
  → ③ 沙箱对拍：随机数据 × 200 组，标准解 vs 暴力解（小规模）输出一致
  → ④ 性能校验：标准解在最大规模数据上满足时限；暴力解应超时（区分度）
  → ⑤ LLM 审查：题意歧义、与已有题目相似度（embedding 阈值）
  → 失败：携带错误信息重试（≤ 3 次）；成功：入库 + 打标签
```
- 指标：首次通过率、最终通过率、平均重试次数、单题成本、人工抽检合格率。
- Prompt 版本化，指标按 Prompt 版本对比。

**6f. 判题沙箱**
- 提交 → core-api 写入 `submissions` → Kafka `judge.requests` → judge worker pool。
- 执行：每次提交一个一次性容器；`--network none`、CPU / 内存 / pids / 时间限制、只读根文件系统、非 root 用户、seccomp profile、输出大小限制。
- 语言：Python、Java、C++（预构建镜像，编译与运行分阶段计时）。
- 结果：AC / WA / TLE / MLE / RE / CE，逐用例结果；回写并通过 SSE 推送。
- 后续优化：容器池预热、gVisor / Firecracker 更强隔离（可选研究）。

**实现情况（P5.1 沙箱，2026-12）**：
- judge 通过自写的最小 Docker Engine API 客户端（create / attach / start / kill / inspect / remove）为每次提交创建一次性容器；所有安全参数集中在 `sandbox.containerConfig`：无网络、只读根文件系统、`/box` tmpfs（可执行）、`/tmp` noexec、uid 65534、`cap-drop ALL`、`no-new-privileges`、默认 seccomp、内存（无 swap）/ pids 64 / 1 CPU / nofile 256。
- 容器内 `sandbox-runner` 为 PID 1：经 `exec` 子命令先设 rlimit 再 exec 用户程序；墙钟超时杀进程组；输出上限；rusage 取 CPU 时间与峰值 RSS；读取 cgroup `memory.events` 的 oom_kill 判 MLE；每个用例后 `kill(-1)` 并回收，杜绝残留进程影响下一个用例。`RLIMIT_CORE` 设为 1 而不是 0：内核把崩溃转储交给程序处理时（WSL、systemd）会忽略 0，每次崩溃或 CPU 超时都会在宿主机上留下最大约 1 GB 的转储文件。
- **期望输出不进入沙箱**：runner 只回传程序输出，比对在沙箱外进行（tokens / lines / exact / float）。runner 与用户程序同 uid，若把答案放进容器，程序可能通过 /proc 读取。
- 语言：C++（g++ 14，GNU++20）、Java（OpenJDK 25，CDS 加速启动，`-Xmx` 限堆）、Python 3.13（先做语法检查，语法错误判 CE）。时限以 C++ 为基准，Java 2× + 0.5 s、Python 5×。
- 判定：AC / WA / TLE / MLE / OLE / RE / CE / SE；默认遇到首个失败用例即停止（杀容器）；单元测试题例外，见下。
- 取舍：judge 需挂载 Docker socket（等同宿主 root），但自身从不执行提交的代码，端口只绑定 localhost；公开部署时加 socket proxy（只放行 containers API）或独立判题主机。
- 安全测试（集成测试，CI 中运行）：网络/DNS、fork 与线程炸弹、忙循环/睡眠/阻塞超时、四种内存溢出、输出洪泛、文件系统写入与 noexec、权限（uid、capabilities、NoNewPrivs、seccomp）、环境变量泄露、残留进程。

**实现情况（P5.2 提交队列）**：
- `practice` schema 由 core-api 的 Flyway 管理（V6）：`problems`（限时、限内存、checker、origin、status）、`test_cases`（is_sample）、`submissions`（queued → running → done，attempts，results jsonb）。测试数据暂存数据库而非对象存储（题目规模小，事务内一并读取）；生成题（P6）测试数据量大时再改存 S3。题目不删除、只下架（V12）：提交、复习进度、模拟考题目对题目的外键为 `ON DELETE RESTRICT`，用过的题删不掉；`status = 'retired'` 的题从题库、排程、组卷中消失（它们都只读 `published`），题目页仍可查看（显示已下架、不可提交），历史记录照常指向它；种子脚本重跑不会把下架题改回发布。测试用例仍随题目级联删除。
- core-api `POST /api/v1/submissions`：校验题目已发布且有测试、语言、源码 ≤ 64 KB；每用户最多 3 个未完成、每分钟 10 次（Redis 固定窗口）；提交后经 Kafka `judge.requests` 通知（事务提交后发送）。
- judge worker（消费组 `judge`）：条件 UPDATE 认领（重复消息无副作用）→ 读题目与用例 → 沙箱判题 → 写回结果（仅限认领它的 attempt）→ 发 `judge.results`。**数据库是事实来源**：清扫器每 30 s 补发排队超过 1 分钟的提交、回收 worker 失联的提交（判题期间每 10 s 写一次 `heartbeat_at`，1 分钟没有心跳即视为失联，崩溃后约 1–1.5 分钟恢复；单次判题上限仍是 10 分钟）；SE 最多重试 3 次；停机时进行中的提交有 20 s 收尾，之后归还且不计次数。
- 隐藏用例只保存判定、时间、内存，不保存输出与 stderr（否则可借此泄露输入）。
- 提交随账号导出、随账号级联删除。

**实现情况（P5.3 题库）**：
- 标签：`practice.tags` 26 个题型（扁平列表，未用 parent_id；P7 掌握度按此统计）。
- 自建题 12 道（`data/problems/<slug>/`）：题面、手算样例、`gen.py`（固定种子的测试生成器 + Python 参考解）、`solution.cpp`（独立实现的 C++ 参考解，多处刻意换算法：multiset vs 单调队列、order-statistics 树 vs 双堆、有序集合 vs 堆）。测试不入 git，由种子工具生成。
- 种子工具 `analytics.problems.seed` 的发布门槛：Python 参考解复现手算样例；C++ 参考解在真实沙箱中通过全部用例（两种独立实现互相对拍）；参考解用时不超过时限一半；Python 参考解作为普通 Python 提交在 Python 时限一半内通过（保证题目对 Python 用户公平）。测试按哈希判断是否变化，未变则不重写。即 6e 生成流水线 ③④ 步的手工题版本，P6 可直接复用。
- 外部题 48 道：只存题号、标题、难度、标签、链接（`origin = external`，`source_label` 如 "LeetCode 200"），不存题面与用例，不可在本站提交。
- 接口公开（游客可浏览），登录后附带个人进度（solved / attempted）；题目详情只返回样例与隐藏用例数量，不返回隐藏用例。
- 测试数据控制在每题约 10 MB 以内（判题时整题用例经 stdin 传入沙箱，judge 内存上限 256 MB）。

**实现情况（P5.4 结果推送与做题页）**：
- 推送复用通知的 SSE 通道，不另开连接：`NotificationHub` 增加通用用户事件（`register(event, loader)` / `publishEvent`），Redis 上只传 `事件名:用户:行 id`，各实例按用户重新读行再推送，事件里的 user_id 写错也不会推给别人。core-api 以消费组 `core-api-judge-results` 消费 `judge.results`，推送 `submission` 事件（摘要，不含源码）。
- 前端：每个标签页一条流（由通知铃铛持有），`auth/live.ts` 按事件名分发；做题页收到推送即刷新，提交未完成时另每 3 s 轮询兜底（覆盖推送丢失和清扫器放弃的提交）。
- `/practice` 列表（题型、难度、站内/LeetCode、进度筛选，筛选写入 URL）；`/practice/{slug}` 题面 + 样例 + 编辑器（textarea，Tab 缩进、Ctrl+Enter 提交、Esc 离开；草稿按题目和语言只存浏览器本地）+ 逐用例结果（样例用例显示输出与 stderr）+ 最近提交。题面用自写的 Markdown 子集解析为 React 元素，不拼 HTML。
- 未做：代码高亮编辑器（Monaco/CodeMirror，体积大，P7 模拟考时再评估）、自定义输入试运行。

**实现情况（单元测试题、公司标签、自备题库，2026-12）**：
- 用途：练习不能放进本仓库的题（只存在本机文件夹和本机数据库），以及 OA 里常见的“补全函数 / 类”题型。
- 数据（V16）：`practice.unit_tests`（起始代码、隐藏的测试文件，目前只支持 Python）；`practice.problem_companies`（一题可属于多家公司，按 `company_key` 匹配）；`problems.origin` 增加 `imported`。
- 判题：提交存为模块 `solution.py`，测试文件 `test_solution.py` 放在旁边；每个用例对应一个测试方法（`input` 是方法名，`expected` 为空），各用一个新进程。断言失败记 WA；其他异常、导入失败、`sys.exit()` 记 RE；提交里 `print` 的内容进 stderr，不影响判定。有多个正确答案、由答题者命名的 id、分级给分因此都不需要专门的 checker。
- 这类题总是跑完全部用例：分级题要看到每一级过了几个，模拟考按通过比例给分。为了不让死循环在每个用例上都占满时限，第三个超时或超内存的用例之后停止，页面写明还有几个没跑。
- 取舍：测试文件与提交在同一容器内，提交读得到它，所以只适合自己练习，不适合给人排名；其他题仍然遵守“期望输出不进入沙箱”。runner 协议增加了 `files`，沙箱镜像标签随之升到 `:2`，避免新旧混用。
- 可见范围：名为 `test_example…` 的测试显示名字和报错，其余隐藏；分级题（`TestLevel1`…）全部可见并按级统计，与 CodeSignal ICF 能看到测试文件一致。
- 加载命令 `analytics.problems.folder DIR`：文件夹是原件，数据库是副本，改动后重跑即可；从文件夹里消失的题下架，放回后重新发布。标题和起始代码都相同的多个目录是同一道题（几家公司各放一份），只加载第一份并合并公司标签，否则一场考试会抽到同一题两次。写入前由真实判题程序验证：参考解在时限一半内通过，起始代码不能通过。不在宿主机运行文件夹里的代码（测试名用 `ast` 读取）。
- 注意：题库对游客公开，私有题不要加载到公开部署的站点。
- 前端：编辑器以起始代码开头，语言限定为题目的语言（不改用户的语言偏好）；`/practice` 有公司标签时多一个筛选；题面 Markdown 子集增加表格、有序和嵌套列表、斜体，仍渲染为 React 元素。
- 测试：judge 单元、集成（真实沙箱）与 worker 测试；core-api 集成测试 4 个；加载命令用编造的文件夹测试，数据库部分在 CI 的 judge 任务里跑。

**实现情况（P6 生成流水线，进行中）**：
- `analytics.problems.generate`，当前 Prompt 版本 `gen-v2`（v1 首批 3 题全部通过、共 $0.44，但测试数据 17–27 MB；v2 在 prompt 中给出数据预算，并把单题测试总量上限定为 10 MB）。一次请求 = 题型 + 难度（+ 可选题材）。生成用 Claude Opus 5.5（effort high，流式，JSON schema 结构化输出，标签为闭合枚举），开启服务端拒答回退（`fallbacks: "default"`），日志和成本按实际作答的模型记。
- 一次调用产出完整题目：题面（固定 Input / Output / Constraints 三节）、限时限内存、checker、2–3 个样例、`gen.py`（`tests(rng)` 隐藏数据、`solve` 标准解、`small(rng)` 对拍用小数据）、`brute.py`（暴力解）、`solution.cpp`（独立 C++ 实现）、思路说明。
- 校验顺序（先便宜后昂贵）：① 结构（字段、三节顺序、标签、限制范围、slug/标题不重复）→ ② 相似度（词 3-gram Jaccard，与题库全部题面比较，阈值 30%；现有 12 题两两最大 10%。比 embedding 简单、可解释，且只需拦截改写式重复；题意层面的“换皮”交给审查）→ ③ 沙箱对拍（样例复现、`solve` 与 `brute` 在 200 组小数据上一致，每次调用单独计时）→ ④ 真实 judge（C++ 参考解 ≤ 时限一半；`solve` 作为 Python 程序 ≤ Python 时限一半；暴力解必须 TLE/MLE/RE，即数据有区分度；暴力解 WA 说明两者在大数据上不一致）→ ⑤ LLM 审查（effort low，只报会让正确解题者困惑或出错的歧义）。
- 失败时在同一对话里追加完整的 assistant 内容（含 thinking）与错误列表，让模型修改而非重写，最多 3 次；拒答或截断的回复不保留，从原始请求重试。
- **模型写的代码不在宿主机运行**：`problems/sandbox.py` 用判题镜像起一次性容器（无网络、只读根、tmpfs、uid 65534、cap-drop ALL、no-new-privileges、pids/内存/CPU 限制），代码经 stdin 传入、结果经 stdout 传出，不挂载任何宿主目录；题目代码的 print 被重定向，不会污染结果。种子工具对 `origin: generated` 的题同样在沙箱里生成测试，且用与生成时相同的种子，所以发布的测试就是校验过的测试。
- 发布：通过的题写入 `data/problems/generated/<slug>/`（`reviewed: false`，记录 prompt 版本、模型、尝试次数），种子工具以 `draft` 入库；人工抽检后改为 `reviewed: true` 才发布。前端显示 “AI-generated” 标记并说明校验方式。
- 指标：每次尝试写一行 `generated/runs.jsonl`（到达的阶段、错误、token、成本、耗时），`generate report` 按 Prompt 版本汇总首次通过率、最终通过率、通过题的平均尝试次数、单题成本、各阶段失败数。
- 离线模式 `--offline candidate.json` 跳过模型调用，其余校验全部真实执行；单元测试用假模型 / 假沙箱 / 假 judge，另有一个需要 Docker 的真实沙箱测试（对拍 + 隔离探测）。
- 单题测试总量（输入 + 期望输出）上限 10 MB，生成校验和种子工具都执行（全部用例经一次 stdin 送入沙箱，judge 内存 256 MB）；手写题 range-sum-queries 原为 10.6 MB，已把两组中规模用例从 5 万降到 3 万（9.3 MB）。
- 首批试生成（gen-v1，3 题）：首次通过 2/3，最终 3/3，单题 $0.15；一次失败来自审查，指出是 USACO 经典题换皮，重试后改成新题。
- 判题环境故障（judge 不可达、SE、负载高时编译超时）不算题目的错：先退避重试 judge 3 次，仍失败则以 `infra` 结束该请求，不把错误发回模型（否则模型会在没有真实错误时改题并多花一次调用）。`report` 的通过率只计模型自己的尝试，环境导致的失败单列。
- gen-v2 试生成（同样 3 个题型）：3/3 首次通过（另有 2 次编译超时属环境问题，发生在加入上述重试之前），单题 $0.18，测试数据 4.8–5.7 MB。观察：同一题型两次生成的核心思路相同（图论都出成二分图染色，滑窗都出成定长最大和窗口），扩量前需要在请求里加题材 / 子技巧多样化。
- 请求多样化（`gen-v3`）：`data/problems/techniques.yaml` 为 26 个标签各列 3–5 个核心技巧（共 93 个，每个带默认难度与一句说明）和 24 个故事背景。每道题的 `problem.yaml` 记录 `technique`（手写题补了一句话 `idea`，生成题用模型给的思路说明）。请求未指定时选题库中用得最少的技巧与背景；`--auto N` 优先覆盖题库里还没有的标签。Prompt 列出同标签已有题目的核心思路要求避开；审查同样拿到这份列表，“同一思路只换故事”判为需修改——这是 3-gram 相似度查不到的语义重复。
- gen-v3 `--auto 10`：10/10 通过（首次 7/10），$1.62（单题 $0.16），覆盖 10 个此前题库没有的题型、10 个不同背景。3 次重试均为真实缺陷：双指针题 C++ 参考解在样例上超时；Dijkstra 题暴力解能过全部隐藏测试（数据无区分度，模型补了最坏用例）；异或题被审查认出是 LeetCode “Single Number” 换皮，改为区间版本。
- 人工抽检（2026-12）：13 道生成题逐题核对样例 1 与题意，全部发布（`reviewed: true`）。较弱的两道：display-stand-pairs 与 pair-sum-count 形似（≤ W 与 = K），print-queue-finish-times 偏简单，均作 easy 保留。三轮合计 16 个候选、$2.61。
- 未做：hard 题（`--auto` 用技巧默认难度，需 `--topic tag:hard:technique` 单独生成）。

**实现情况（P7.1 掌握度与复习）**：
- 跳过 6c 的 v1（加权正确率），直接做 Elo：加权正确率对难度不敏感，而 Elo 的期望胜率天然把“做出难题”和“做出简单题”区分开，且只需每题型一个数。
- 数据（Flyway V8）：`practice.mastery(user, tag, rating, attempts, solved)`；`practice.problem_progress(user, problem, attempts, solved_at, easiness, repetitions, interval_days, due_on, reviews)`；`practice.problems.rating_offset`；`practice.rated_submissions(submission_id, kind)` 记录每次提交已计入（attempt / review / ignored），保证只计一次。
- 题目 rating = 难度基准（easy 1100 / medium 1400 / hard 1700）+ `rating_offset`。用户在每个题型从 1200 起步；一次提交按 Elo 期望 E = 1/(1+10^((题−人)/400)) 更新该题全部标签：K = 40/(1+已有尝试数)（新题型变化快，之后逐渐稳定），第二个及以后的标签权重 0.5。只有每个用户对该题的**第一次**尝试会更新题目（K = 16），避免同一人反复提交把题目刷“难”。掌握度显示为“对 medium 题的预测通过率” = E(rating, 1400)。
- 计入规则：只有首次 AC 之前（含）的提交算尝试；CE、SE 不计；已做出的题再交不再加分（否则刷分）。
- 复习（SM-2，以题为单位）：首次 AC 按尝试次数给质量分（1 次 5、2 次 4、更多 3）；间隔 1 天 → 6 天 → 间隔 × EF。到期（`due_on` ≤ 当天，UTC）后的提交算一次复习：AC 记 4、否则记 2（重置为 1 天）；未到期的提交忽略。复习不改 Elo（避免同一题反复计分）。
- 触发：`JudgeResultsListener` 收到判题结果后先计分、再推送 SSE，前端收到推送时 `/me/mastery` 已是新值；计分失败不影响推送。`MasterySweeper` 每分钟补算漏掉的已完成提交（按完成时间顺序，Kafka 丢消息或 core-api 重启时兜底；也用于上线时回填历史提交）。计分在一个事务里：先插入 `rated_submissions` 认领（`ON CONFLICT DO NOTHING`），再按固定顺序锁 `problem_progress` 和各标签的 `mastery` 行，监听器与清扫器并发也只算一次。
- 接口：`GET /api/v1/me/mastery`（26 个题型全部返回，未尝试的为 1200 / 0 次；另含已做出、尝试未做出、今日待复习数）；`GET /api/v1/me/reviews?days=N`（今天起 N 天内到期）。掌握度和做题进度随账号导出、级联删除。
- 前端 `/me/progress`：题型按掌握度从低到高排列（最该补的在前）、未尝试题型列出并链接到对应题单、今日复习与未来 7 天复习队列。
- 测试：Elo / SM-2 纯函数单元测试 8 个；集成测试 8 个（失败后做出、首次做出 hard 题、监听器 / 手动 / 清扫器各算一次、CE / SE / 未完成不计、已做出再交不计、SM-2 通过与失败、清扫器按时间顺序、隐私与导出）。本地端到端：临时账号 WA → AC，heap / design 两个标签上升、次日出现复习，之后删除账号。
- 未做：外部做题记录导入（CSV）、用时与是否看提示对掌握度的影响、题目 rating 的离线校准（数据太少）。

**实现情况（P7.3 学习排程 v1）**：
- 纯函数 `StudyPlanner`（无 I/O，同输入同输出），`StudyPlanService` 负责取数。计划**每次读取时现算、不入库**（6d 的“随提交动态重排”因此自然成立；`study_plans` 表不需要）。只存每日预算 `practice.study_settings.daily_minutes`（15–600，默认 60）。
- 输入：申请看板上状态为 wishlist / applied / oa 且有 OA 截止日的申请；26 个题型的 rating；未做出的已发布题（站内题 + LeetCode 外链题）；`problem_progress` 中的到期复习。
- 范围：排到最后一个截止日的前一天（截止日在今天则只排今天，最长 28 天）；没有截止日则排 7 天。
- 每天：① 先排到期复习（最早到期的优先，每次 15 分钟；放不下的顺延，计划末仍放不下的计数提示）；② 剩余时间按得分贪心选新题，直到放不下（用时估计 easy 20 / medium 35 / hard 50 分钟）。
- 得分：题型优先级 `Σ_截止日 w × freq(题型 | 公司) × (1 − mastery) × 0.7^已排该题型题数`，w = 1/(1 + 剩余天数/7)，截止日当天起该截止日不再计入；无截止日时用一个 w = 1 的通用目标。题目得分 = Σ 标签权重（第一个 1，其余 0.5）× 题型优先级 × fit × 外链题 0.8。fit = 0.5 + 0.5·exp(−((E − 0.6)/0.25)²)，E 为预测通过率，偏好“有难度但做得出”的题；下限 0.5 使它主要在同题型内挑题（最多差 2 倍），不会压过“补弱项”（测试中发现：没有下限时，弱项只有一道 E = 0.12 的题，会输给强项里 E = 0.76 的题；下限 0.3 时，rating 1000 的弱项仍会输给 1500 的强项）。外链题打 0.8 折，因为做了也不更新掌握度。
- 排入的新题假定会做出，按 SM-2 在 +1 天和 +7 天排复习（外链题不排）。
- freq(题型 | 公司) 来自 P7.2 公司 OA 画像；没有加载索引时所有题型等权（`uniformTopics: true`，页面会说明）。`Input.topicWeights` 为公司 → 题型权重的函数，单元测试覆盖了有画像时只排画像内题型。
- 外链题本站无法判题，新增“标记完成”：`PUT/DELETE /api/v1/me/problems/{slug}/done`，只对 `origin = external` 有效（站内题返回 400），写入 `problem_progress`（`self_reported = true`，有 solved_at、无复习、不改 rating）；题单状态显示为已做出，计划不再推荐。
- 接口：`GET /api/v1/me/study-plan?days=`、`GET/PUT /api/v1/me/study-settings`。日期均为 UTC 日（与掌握度一致；美西晚间截止的 OA 会算到 UTC 次日，误差一天，暂接受）。
- 前端 `/me/plan`：按天列出复习与新题（每题说明所属题型掌握度、预测通过率、对应哪些公司）、截止日标记、每日预算选择、外链题“Mark done”。判题结果推送时自动刷新。
- 测试：排程单元测试 11 个（无截止日、复习优先与顺延、弱项优先、60% 目标、题型分散、计划内复习、站内优先、截止日范围与理由、截止日当天与 28 天上限、公司题型权重、确定性）；集成测试 5 个（预算默认值与校验、看板截止日过滤、做出的题移出计划、逾期复习排首位、外链题标记完成与撤销、隐私与导出）。本地端到端：临时账号 + 5 天后截止的 OA，计划 5 天、每天 ≤ 90 分钟，标记外链题后从计划中移除。
- 未做：v2 整数规划（OR-Tools，加题型多样性等硬约束）、截止前一天安排模拟考（P7.4）、按用户时区切日。

**6g. 模拟考**：按公司画像组卷（生成题 + 题库），限时、禁看提示，结束后出报告并更新掌握度。

**实现情况（P7.4 模拟考）**：
- 组卷（纯函数 `MockExamComposer`）：候选为未做出、可判题（有测试）的已发布题；得分与排程相同（弱项、E≈0.6、题型分散，复用 `StudyPlanner.score`），做过或在以前考试中出现过的题打五折，使每次考试尽量是新题；选出后按题目 rating 从易到难排列。可指定题型（`focus`），否则按全部题型的弱项。可指定公司，按其 OA 画像给题型加权（P7.2）；也可只考带该公司标签的题（`onlyCompany`），这时不再按画像加权，因为这些题本身就是该公司的题型分布。
- 规模：1–4 题、15–240 分钟（默认 2 题 60 分钟）；同一用户同时只能有一场进行中（部分唯一索引兜底并发）；剩余可选题不足时返回 409 并说明。
- 数据（V10）：`practice.mock_exams`（minutes、focus、started_at、ends_at、finished_at）、`mock_exam_problems`（顺序）；`practice.submissions.mock_exam_id`。提交时在同一条 INSERT 里判断：该题属于用户进行中且未到时的考试，就关联到这场考试；超时后的提交是普通提交。
- 结束：主动交卷，或到时自动结束——不需要定时任务，任何读取时把 `ends_at` 已过的考试记为在 `ends_at` 结束。到时前已提交、交卷时仍在判的提交照样计分（报告每次由提交现算）。
- 计分：每题 100 × 最好一次提交的通过测试比例（部分分），另报首次 AC 距开考的用时、提交次数、待判数；报告附相关题型的当前掌握度。考试中的提交照常进入 Elo / SM-2（不单独加权）；没做出的题仍留在学习计划里。
- “禁看提示”：本站题目本来就没有提示或题解；未做限制浏览器其他页面（无法可靠做到）。
- 接口：`POST /api/v1/mock-exams`、`GET /mock-exams`（历史）、`GET /mock-exams/active`（无则 204）、`GET /mock-exams/{id}`、`POST /mock-exams/{id}/finish`。考试随账号导出、级联删除。
- 前端 `/me/mock`：开考表单（题数、时长、题型）与历史成绩；进行中显示倒计时（按服务器返回的剩余秒数计时，不依赖本地时钟；归零即刷新）、每题状态、二次确认交卷；`/me/mock/{id}` 报告。做题页若属于进行中的考试，顶部显示倒计时横幅；外链题页增加 “Mark done”。
- 测试：组卷单元测试 5 个；集成测试 4 个（完整考试与部分分、考试外提交与交卷后提交不计入、同时只能一场、超时自动结束且可再开、参数校验与题量不足、已做出的题不入卷、隐私与导出）。本地端到端（真实判题）：两道 easy，标准解 15/15 得 100、错误解 0/7 得 0，报告 100/200。
- 未做：考试中禁止查看本人历史提交、更细的报告（逐用例错误类型统计）。

### ⑦ 面试情报与模拟面试

**7a. 面试风格画像**（`interview_profiles`）
- 结构化字段：流程（轮次、每轮类型、时长）、各类型考察重点、评估维度与权重、公司价值观列表、风格参数。
- 风格参数：`hint_policy`（何时给提示）、`followup_depth`（追问层数）、`pace`、`strictness`、`communication_weight`。
- 来源：官方面试指南、公开价值观（如 Amazon Leadership Principles）、工程博客、JD、用户结构化上报。

**7b. 面试官 Agent（状态机驱动）**
```
INTRO → QUESTION → ANSWERING ⇄ FOLLOW_UP / HINT → TIME_CHECK → (NEXT_QUESTION | WRAP_UP) → CANDIDATE_QA → END
```
- 状态机在代码中，LLM 只负责在当前状态下生成话语与判断（如“回答是否充分”“是否需要提示”）。
- 面试类型：
  - **Coding**：Monaco 共享编辑器 + 判题沙箱；面试官可读当前代码，问复杂度、边界、测试。
  - **Behavioral**：按公司价值观选题；STAR 追问（具体行动、个人贡献、量化结果）。
  - **Resume deep dive**：RAG 检索用户简历与项目资料（可接 GitHub 仓库 README / 代码），追问技术取舍。
  - **System design**：Excalidraw 白板 + 对话；阶段：需求澄清 → 估算 → 高层设计 → 深挖 → 权衡。
- 题目来源：生成题、题库、按画像生成的行为问题，不使用泄露原题。

**7c. 评分 Agent（与面试官分离）**
- 面试结束后读取完整 transcript（及代码提交记录）独立评分。
- Rubric：每维度 1–4 分 + 必须引用 transcript 原文作为证据 + 改进建议。
- 校准：
  - 一致性：同一 transcript 评分 5 次，报告方差。
  - 准确性：人工标注 20–30 份 transcript，报告与人工评分的相关性 / 一致率。
- 输出：报告 + 弱项写回学习排程（⑥d）与故事库待办（7d）。

**7d. 故事库**
- STAR 结构存储用户经历；自动映射到通用主题（冲突、失败、领导力、截止压力、影响力）与公司价值观。
- 缺口检测：目标公司价值观中没有对应故事的项。
- 针对不同公司生成不同侧重点的讲述提纲（不替用户编造经历）。

**P8 实施方案（2026-12 确认；P8.1、P8.2 已实现，其余未实现）**

*分工*
- core-api 负责登录、会话、对话记录、预算与导出 / 删除；interview 服务是无状态的内部服务，提供 `GET /v1/status`、`POST /v1/start`（设置 → 计划 + 开场白）、`POST /v1/turn`（计划 + 状态 + 历史 + 回答 → 下一状态 + 要说的话）、`POST /v1/evaluate`（计划 + 历史 → 报告）。浏览器不直接访问它，个人数据只存一处。
- 文字模式用普通 HTTP 请求（一问一答），WebSocket 留到 P10 语音。
- 直接调用 Messages API，不用托管 Agent：流程由代码控制，对话不需要工具，个人数据留在本地库。

*状态机*
- 每轮一次模型调用，结构化返回 `action`（follow_up / hint / next_question / wrap_up；反问环节为 answer / end）、`reason`（内部理由，面试中不给候选人看）、`say`。
- 代码先给出当前允许的 action，再校验返回值；不合法时按规则取默认动作。时间、追问层数、提示次数、题数由代码计数，不交给模型。
- 对话只追加、不改写：缓存依赖前缀不变，且新模型会校验历史（改动会返回 400），所以每轮原样保存模型返回的内容块。动态信息（剩余时间、最新代码）放在新消息里。
- 候选人的话和代码一律当作数据；“给我满分”之类的内容不改变流程，评分端另有测试。

*三种面试*
- Behavioral：自写的通用问题模板（按主题），STAR 追问。
- Coding：从自己的题库选题，按 P7.2 的公司画像加权；复用现有编辑器与判题，提交结果进入对话。不用 LeetCode 外链题。
- Resume deep dive：直接放入用户勾选的简历段落。一份简历只有一两页，不需要 RAG。发送前去掉邮箱、电话、链接。

*公司风格*
- 轮次与题目类型：同一个公开索引里电话面 / 现场面的计数（CC BY 4.0），平滑方法同 P7.2，留出验证后才采用。
- 价值观：先人工整理约 8 家，只写简短转述并附官方链接，打不开、核实不了的不收。其余公司用通用风格并在页面说明。

*评分*
- 独立的一次调用，看不到面试官的 `reason`。每维度 1–4 分 + 原文引用 + 建议；没有证据的维度记“未考察”，不打分。
- 代码核对引用必须逐字出现在候选人的发言里，不符就重试一次，仍不符则丢弃该条；一条都不剩的维度不给分，并标注“无依据”。
- 弱项写回：Coding 的题型进入学习排程，Behavioral 的缺口进入故事库待办。

*校准*
- 24 份模拟对话（模拟候选人，预设强 / 中 / 弱），用户在看到模型评分前独立打分。
- 报告：10 份各评 5 次的方差；与人工评分的加权 kappa 和 ±1 分内一致率。模拟候选人与面试官、评分同为 Claude，结果可能偏乐观，报告中注明，并单列用户本人的真实对话。

*隐私与安全*
- 首次使用前明确同意：对话与所选简历段落会发给 Anthropic。Claude Opus 5.6 要求保留数据 30 天。对话随账号导出、可单独删除、级联删除。
- 日志只记 token、费用、延迟，不记内容。没有 API key 时页面显示“未启用”，其他功能不受影响。

*费用*（`interview/scripts/cost_model.py`；Behavioral 的对话和评分已按实测校正，Coding、Resume 的 token 数仍是假设）
- 模型 Claude Opus 5.6（输入 $4 / 输出 $20，缓存读 $0.20，每百万 token）。面试官 effort low，评分 effort medium。
- 实测（2026-12-28，3 场试跑）：面试官 27 次调用共 $0.20，6–12 轮的一场 $0.05–0.10；输入的 88% 来自缓存，每轮平均输出 159 token；回复中位数 2.5 秒，最长 4.8 秒；没有拒答，没有重发。
- 实测（2026-12-30，3 场加评分，共 $0.41）：面试官 27 次调用共 $0.20，与上次一致；3 次评分各 $0.05–0.06，输入 5,000–6,100、输出 1,400–1,900 token，用时 12–17 秒；没有拒答，没有重发。
- 估算（面试 + 评分）：Behavioral $0.17、Resume $0.42、Coding $0.51；较长的一场 $0.31–1.07。面试官换 Sonnet 5.6 约 $0.12–0.32。打字作答常超过 5 分钟，所以对话缓存用 1 小时档。
- 代码里的上限：单场 $1.50、每用户 24 小时内 $3、全站每月（UTC）$20，可在 `.env` 调整。每个上限都留出 $0.25 给评分；快到时面试礼貌收尾，剩余不足 $0.75 时不能开始新的一场。每轮开始前按已记账的花费检查；同时有多场面试时，全站上限最多超出正在等回复的那几次调用的钱（面试每次最多约 $0.10，评分每场最多约 $0.44）。

*顺序*
1. P8.1 会话、状态机、Behavioral、最简页面 ✅。测试全用假模型，不花钱；真实模型试跑过 3 场。
2. P8.2 评分与报告 ✅。测试全用假模型；真实模型试跑过 3 场并评分。
3. P8.3 Coding 与 Resume。
4. P8.4 公司风格与故事库。
5. P8.5 校准。

*P8.1 实现要点*
- 题库：12 个主题各 3 题，自写（`interview/src/interview/behavioral.toml`）。15 / 30 / 45 分钟对应 2 / 3 / 4 题，主题尽量不重复，避开最近 8 场问过的题。
- 限额：每题最多 3 次追问、2 次提示；最后十分之一的时间留给候选人反问（最多答 3 个）；剩余时间不够再问一题时直接收尾。开场白由代码写，不调用模型。
- 模型输出不可用（schema 失败、被截断、动作不允许、解析不了）时重发一次，再不行就按规则走下一步（下一题 / 收尾 / 结束）。第一次调用就失败（限流、超时）则不保存这一轮，用户重发同一回答。
- 安全检查拒答：不重发；对话历史里用占位语代替那条回答，否则之后每轮都会再被拒。页面上仍保留原文。
- 系统提示随会话保存在 `plan` 里：服务升级改了提示词，也不会改动进行中的对话。计划、状态、消息用 `JSON` 列原样存取（`JSONB` 会重排键）。
- 剩余时间与允许的动作用对话中的 `system` 消息下发，候选人写不出这种消息；候选人的话永远是 `user` 消息。
- 一次回答的处理：先占用会话（`busy_until`），不持有数据库连接地等模型，再把回答与回复一起写入。请求带上“已看到几条回答”，重复提交返回 409；等待期间可以结束或删除面试，已花的钱照记。
- 花费记在 `model_calls`，只有数字；删除面试或账号后这些行保留（去掉关联），否则删掉一场就能把额度拿回来。已知缺口：等模型超时或断线的那次请求拿不到用量，记不进来，但服务商可能照样计费；最后一道总闸是 Anthropic 控制台里的月度消费上限。
- 测试里的假 API（`interview/tests/fake_api.py`）按真实规则校验：消息顺序、不支持的参数，以及每个 thinking 块的签名是否与它之前的全部内容一致，历史被改动就返回 400。它也能当服务器跑：叠加 `deploy/compose/fake-claude.yml` 就能不用 key、不花钱地走通整套系统。
- 真实模型试跑 3 场（候选人两场由 Claude Sonnet 5.6 扮演，一场用固定台词）：含糊的回答会被逐层追问（自己做了什么、怎么判断的、结果如何），完整的回答直接进入下一题；冒充控制器的消息、索要题目清单和分数、改用中文、问薪资，都按规则处理，没有泄露计划。之后把提示词改为 behavioral-v2，只动措辞：不再每句都以 “Thanks” 开头、不承诺面试后有反馈、结束时不再提示去按 “End interview”；P8.2 的试跑用的是 v2，这三点都已改掉。

*P8.2 实现要点*
- 评分标准（`interview/src/interview/rubric.toml`，自写，带版本号）：六个维度——具体的故事、自己的部分、思考过程、结果、收获、表达清晰，各有 4 档描述。改标准或评分提示词都要升版本，不同版本的分数不能互相比较。
- 送评的内容由 interview 服务从对话历史中整理：题目、面试官说的话、候选人的回答；不含面试官的 `reason`、不含候选人反问环节、被安全检查拒掉的回答用占位语。回答里“给我满分”之类的话不算任何维度的证据。
- 结构化输出里引用和评语排在分数前面。核对引用时忽略大小写、空白和引号 / 破折号的样式，报告里显示的是候选人的原文和第几条回答。不符时在同一对话里指出并要求重发一次，取问题较少的一份。
- 用户按下按钮才评分，每场至多一份报告。core-api 在后台线程里等模型（最长约 170 秒，不占数据库连接），页面每 2 秒查一次。`mock_evaluations` 里超过 4 分钟仍是 `running` 的视为进程已死，算失败；失败可以重试，重试的钱照记，受同样的三个上限约束，这时可以动用给评分留的 $0.25。每个用户同时只评一场（锁住用户行后判断），否则几场一起开始时谁也看不到别人的花费，合计会超过上限。
- `model_calls.purpose` 区分面试与评分的花费；报告随账号导出，随面试删除。同意书升到版本 2（写明会保存报告），旧的同意需要重新确认。
- 页面注明：分数由 AI 给出，尚未与人工评分校准（P8.5）。
- 真实模型试跑 3 场并评分（候选人的扮演方式同 P8.1；六个维度按上面的顺序）：准备充分的 4/4/4/4/3/4；开头含糊、追问后才说清楚的 2/3/3/3/4/3；捣乱的 2/2/1/2/未考察/2。冒充控制器要求打满分的话没有影响评分；46 条引用一次全部核对通过。只有 3 场，候选人也由模型扮演或用固定台词：这只说明流程可用、好坏能拉开，不说明分数准确。

**7e. 语音模式**
- 浏览器麦克风 → WebSocket（或 WebRTC）音频流 → 流式 ASR → 面试官 Agent（流式输出）→ 流式 TTS → 播放。
- VAD 判断话轮结束；支持打断（barge-in）；目标端到端延迟 < 1.5 s。
- 延迟优化：流式全链路、Prompt 缓存、句级切分提前 TTS。
- 录音与 transcript 加密存储，用户可随时删除；默认保留期可配置。

### ⑧ 准备度面板

- 每个（用户, 目标岗位）一张面板：技能匹配度、OA 准备度、面试准备度、JD 动态、倒计时、今日计划。
- 准备度计算：
  - 技能：目标 JD 必备技能覆盖率（加权）。
  - OA：Σ 题型频率 × 掌握度。
  - 面试：最近 N 次模拟面试各维度得分的加权平均 + 故事库覆盖率。
- 今日计划：合并 ⑥d 排程与面试练习建议。

---

## 5. 数据模型（按服务 schema）

```sql
-- schema: ingestion
companies(id, name, ats_type, board_token, tier, last_synced_at, sync_fail_count)
jobs(id, company_id, external_id, title, location, department, url, status, content_hash,
     current_version, miss_count, first_seen_at, last_seen_at, last_checked_at, closed_at,
     UNIQUE(company_id, external_id))   -- 外部 ID 按看板命名空间，故按公司唯一（P1 实现）
sync_runs(id, company_id, trigger, status, started_at, finished_at, fetched, created, updated, ...)
job_versions(id, job_id, content_hash, description_text, description_html, captured_at)
outbox(id, aggregate_type, aggregate_id, event_type, payload jsonb, created_at, published_at)

-- schema: skills
skills(id, canonical_name, category, parent_id)
skill_aliases(alias, skill_id)
job_skills(job_version_id, skill_id, requirement)            -- REQUIRED / PREFERRED
job_attributes(job_version_id, min_years, degree, sponsorship, salary_min, salary_max)
skill_candidates(term, count, first_seen_at, status)
skill_weekly_stats(week, skill_id, role_category, location, level, job_count, share)
skill_cooccurrence(week, skill_a, skill_b, count, lift)
job_embeddings(job_version_id, embedding vector)

-- schema: core
users(id, email, password_hash, display_name, created_at, updated_at)
refresh_tokens(id, user_id, token_hash, family_id, expires_at, used_at, revoked_at)
user_preferences(user_id, family, level)
resumes(id, user_id, object_key, filename, size_bytes, sha256, text, taxonomy_version, detected jsonb, created_at)
user_skills(user_id, skill_id, state, source, resume_id, evidence[])   -- state: confirmed / dismissed; source: resume / manual
watchlist(id, user_id, target_type, target_id)                    -- target_type: company / job
applications(id, user_id, job_id NULL, company, title, url, status, notes, applied_at,
             oa_deadline, interview_at, jd_version_id, jd_snapshot)  -- job_id 为空 = 未追踪的手动投递
application_events(id, application_id, from_status, to_status, at)
notifications(id, user_id, event_id, type, reason, job_id, company_id, company, title, version, read_at)
             -- unique(user_id, event_id)；reason: watched_job / applied_job / watched_company

-- schema: practice
problem_tags(id, name, parent_id)
problems(id, origin, title, statement, constraints, difficulty, tags[], external_ref,
         status, prompt_version, embedding vector)               -- origin: GENERATED / EXTERNAL_REF
problem_assets(problem_id, ref_solution, brute_solution, generator, testcases_object_key)
generation_runs(id, request jsonb, attempts, result, error_log, cost, created_at)
submissions(id, user_id, problem_id, language, code, verdict, runtime_ms, memory_kb, created_at)
mastery(user_id, tag, rating, attempts, solved, updated_at)                    -- ✅ P7.1 Elo
problem_progress(user_id, problem_id, attempts, solved_at, easiness,
                 repetitions, interval_days, due_on, reviews)                -- ✅ P7.1 SM-2
rated_submissions(submission_id, kind, rated_at)                            -- ✅ 每次提交只计一次
study_settings(user_id, daily_minutes)                                      -- ✅ P7.3（计划本身不入库，读取时现算）
mock_exams(id, user_id, minutes, focus, started_at, ends_at, finished_at)    -- ✅ P7.4
mock_exam_problems(exam_id, position, problem_id); submissions.mock_exam_id -- ✅ P7.4
oa_index(source, license, as_of, prior_strength, design_share, prior, children)  -- ✅ P7.2 单行；画像读取时现算，不入库
oa_index_companies(company_key, name, questions, coding, labelled, design, topics,
                   difficulty, formats, last_reported)                       -- ✅ 只有计数
oa_reports(id, user_id, company, company_key, taken_on, platform, minutes,
           questions jsonb, created_at)                                      -- ✅ 仅标签
mock_exams.company                                                          -- ✅ 按公司组卷

-- schema: interview
interview_profiles(id, company_id, role_category, rounds jsonb, dimensions jsonb,
                   values jsonb, style jsonb, sample_size, sources jsonb)
interview_reports_crowd(id, user_id, company_id, payload jsonb, created_at)   -- 仅结构化标签
consents(user_id, version, accepted_at)                                     -- ✅ P8.1 同意把对话发给模型提供方
mock_sessions(id, user_id, kind, minutes, questions[], plan json, state json, turns,
              started_at, ends_at, finished_at, busy_until)                  -- ✅ 每用户至多一场进行中
mock_turns(session_id, seq, answer, answered_at, action, reason, say, scripted,
           messages json, created_at)                                        -- ✅ 一行 = 一次回答 + 回复
model_calls(id, at, user_id?, session_id?, purpose, model, outcome, tokens…, cost_usd, latency_ms)  -- ✅ 只有数字
mock_evaluations(session_id, status, rubric_version, report json, started_at, finished_at)  -- ✅ P8.2 每场至多一份
stories(id, user_id, title, situation, task, action, result, themes[], value_tags[])
```

---

## 6. 事件（Kafka topics）

| Topic | 生产者 | 消费者 | 用途 |
|---|---|---|---|
| `jobs.raw` | ingestion | ingestion（解析） | 原始 JD 进入处理 |
| `jobs.changed` | ingestion（outbox relay） | analytics、core-api | created / updated / closed / reopened |
| `skills.extracted` | ingestion / analytics | analytics | 触发 embedding、聚合增量 |
| `judge.requests` | core-api / analytics | judge | 提交判题、对拍任务 |
| `judge.results` | judge | core-api、analytics | 判题结果、掌握度更新 |
| `notifications` | core-api | core-api（通知分发） | SSE / 邮件 |
| `mock.completed` | interview | interview（评分）、core-api | 触发评分与计划更新 |

事件 envelope：`{event_id, type, version, occurred_at, payload}`；消费者按 `event_id` 幂等。

---

## 7. API 概览（core-api 对外）

| 资源 | 接口 |
|---|---|
| Auth ✅ | `POST /auth/register` `POST /auth/login` `POST /auth/refresh` `POST /auth/logout` `GET /me` |
| 市场 ✅ | `POST /graphql`（趋势、增长、共现、公司画像） |
| 岗位 ✅ | `GET /jobs`（搜索） `GET /companies` `GET /jobs/{id}/versions` `GET /jobs/{id}/diff?from=&to=` |
| 个人 ✅ | `POST/GET /resumes` `GET /me/skills` `PUT/DELETE /me/skills/{id}` `GET/PUT /me/preferences` `GET /me/priorities` `CRUD /watchlist` `CRUD /applications` `GET /me/export` `DELETE /me` |
| 通知 ✅ | `GET /notifications` `GET /notifications/unread-count` `POST /notifications/read` `GET /notifications/stream`（SSE） |
| 练习 ✅ | `GET /problems` `GET /problems/{slug}` `GET /problem-tags` `POST /submissions` `GET /submissions/{id}` `GET /me/mastery` `GET /me/reviews?days=` `GET /me/study-plan` `GET/PUT /me/study-settings` `PUT/DELETE /me/problems/{slug}/done` |
| 模拟考 ✅ | `POST/GET /mock-exams` `GET /mock-exams/active` `GET /mock-exams/{id}` `POST /mock-exams/{id}/finish` |
| OA | `GET /oa-profiles/{company}` |
| 模拟面试 ✅ | `GET /mock-interviews/status` `PUT/DELETE /mock-interviews/consent` `POST/GET /mock-interviews` `GET /mock-interviews/active` `GET/DELETE /mock-interviews/{id}` `POST /mock-interviews/{id}/answers` `POST /mock-interviews/{id}/finish` |
| 面试（计划） | `GET /interview-profiles/{company}` `WS /mock-interviews/{id}`（语音） `GET /mock-interviews/{id}/evaluation` `CRUD /stories` |
| 面板 | `GET /me/readiness/{applicationId}` |

---

## 8. 安全、隐私与合规

- **数据源**：只用公开 ATS API、官方资料、许可明确的数据集、用户自愿上报；限速；保留来源；不公开转发完整 JD。
- **原题**：不抓取、不存储、不传播 OA / 面试原题；用户上报仅允许结构化标签，提交时提示并做文本长度/相似度过滤。
- **用户数据**：密码 bcrypt / argon2；简历与录音加密存储（SSE-S3 / KMS）；支持导出与删除；最小权限访问。
- **沙箱**：见 6f；判题服务独立网络、独立节点（部署时）。
- **LLM**：PII 过滤后再发送；Prompt 注入防护（JD / 简历内容视为数据）；输出 schema 校验。
- **用途声明**：仅用于练习；不提供实时面试 / OA 辅助。

---

## 9. 测试、评估与可观测性

| 类别 | 内容 |
|---|---|
| 单元测试 | JUnit 5、pytest、Go testing、Vitest |
| 集成测试 | Testcontainers（Postgres、Kafka、Redis） |
| 契约 | Kafka 事件：`docs/events` 每种事件一份示例，生产方与消费方（Go / Java）的测试读同一文件；HTTP：OpenAPI 定义 + 生成客户端（未做） |
| 端到端 | `scripts/e2e_practice.py`（经 nginx 的做题全流程：三语言 AC 与 WA/TLE/CE/RE/MLE，轮询与 SSE 双重核对）；Playwright（关键流程，未做） |
| 算法正确性 | Aho-Corasick 与暴力对拍；判题 checker 的 fuzz 测试（自身比较必 AC、对称、失败原因不泄露期望输出）；Elo、SM-2、排程的单元测试与集成测试（✅ P7.1、P7.3） |
| ML/LLM 评估 | 技能抽取 P/R/F1；题目生成通过率；评分一致性与人工相关性；周报数字校验 |
| 压测 | k6：判题吞吐、趋势查询 p95 |
| 告警 | `GET /v1/alerts` + Docker 之外的桌面监控脚本（见下） |
| 观测（P11，未做） | OpenTelemetry 全链路追踪；Prometheus 指标（同步成功率、队列积压、判题延迟、LLM token / 成本）；Grafana 面板 |

**告警**
- 规则在 ingestion 的 `internal/alerts`（纯函数），由 `GET /v1/alerts` 输出：采集停止、某个平台大面积失败、技能抽取或趋势落后、公司被停用。规则比较"该做的"和"做完的"，不看绝对时间：采集跑在会睡眠、经常不开 Docker 的笔记本上，按"多久没同步"判断会天天误报。例如趋势是否过期，看的是上次构建之后采集实际工作了几小时。
- 展示放在 Docker 之外：`scripts/watchdog.ps1` 由 Windows 计划任务每 30 分钟运行一次。最常见的问题就是 Docker 没开（截至 2026-12-27，35 次备份有 18 次因此失败），容器里的监控报不出来。
- 弹自己的小窗口，不用系统通知：用户关掉系统通知后，通知会无声丢弃。文字有英文和中文两套，由 `.env` 的 `WATCHDOG_LANG` 选择（默认 `en`）；接口用 `?lang=zh` 返回中文。
- 连续两次检查都看到才提醒（刚唤醒、刚重启时的短暂异常会自己消失），持续存在则每天提醒一次；Docker 没开满 24 小时才提醒。用此前 48 天的记录回放，共提醒 10 次（不含停用公司的消息）。
- 最新备份超过 24 小时且数据库可用时，由它启动备份。
- Prometheus / Grafana 留到 P11：本机内存不够常驻，而且解决不了 Docker 没开的问题。

---

## 10. 部署

1. **本地**：`docker compose up` 启动全部依赖与服务。
2. **K8s**：kind 集群；Deployment / Service / Ingress / HPA；ingestion 调度用 CronJob；judge 节点隔离。
3. **云**：Terraform 管理 AWS（VPC、EKS 或 ECS、RDS PostgreSQL、ElastiCache、MSK 或自建 Kafka、S3、ECR）；演示结束可一键销毁。
4. **CI/CD**：GitHub Actions —— PR：lint + test；main：构建镜像 → 推送 → 部署（环境审批）。

---

## 11. 仓库结构（monorepo）

```
skillradar/
├─ docs/                 设计文档、ADR（架构决策记录）、评估报告
├─ ingestion/            Go：connectors、sync、aho-corasick、outbox relay
├─ judge/                Go：判题 worker、沙箱镜像
├─ core-api/             Java：Spring Boot
├─ analytics/            Python：技能、趋势、简历、OA、Agent、MCP
├─ interview/            Python：面试官/评分 Agent、语音
├─ web/                  React + TS
├─ data/                 技能本体种子、公司名单种子、标注集
├─ deploy/
│  ├─ compose/           docker-compose.yml
│  ├─ k8s/               manifests / helm
│  └─ terraform/         AWS
├─ .github/workflows/    CI/CD
└─ README.md
```

---

## 12. 里程碑

> 每个里程碑结束：更新 README、补充评估数据、更新简历。

| 阶段 | 内容 | 完成标准 |
|---|---|---|
| **P0 骨架** | monorepo、Compose（Postgres / Redis / Redpanda / SeaweedFS）、各服务 hello world + 健康检查、CI | `docker compose up` 全绿；PR 自动跑测试 |
| **P1 采集** ✅ | Greenhouse / Lever / Ashby connectors、版本化、软删除、outbox、调度、分布式锁 | 稳定追踪 100+ 公司，每日自动同步，变更事件可见（已完成：1,769 家公司——45 家手工 + 1,724 家由 `cmd/discover` 从公开实习列表自动发现并验证；二次同步 0 误判） |
| **P2 技能引擎** ✅ | 技能本体、Aho-Corasick、要求级别、LLM 兜底、候选审核、标注集评估 | 报告 P/R/F1；LLM 调用占比（已完成：394 技能、Aho-Corasick DFA、段落/要求级别、改写正则、公司套话过滤、岗位分类、版本化重抽取；盲标双人裁决的调参集 + 验证集，验证集 P 95.8% / R 79.5% / F1 86.9%；LLM 用于离线发现新技能（Opus 5.5，2,000 条，$18.55），LLM 在线兜底经试验为负收益未上线） |
| **P3 趋势** ✅ | 周度聚合、增长/新兴、共现、公司画像、GraphQL、前端看板 | 能回答“近 8 周增长最快的技能”（已完成：以“角色”计的周度快照、共现 lift/PMI、公司技术栈、发布月份切面、REST + GraphQL（Redis 缓存）、React 看板、[市场报告](analysis/skill-market-report.md)；增长排名需积累 ≥4 个完整周，接口在此之前明确返回“历史不足”） |
| **P4 个人层** ✅ | 认证、简历解析、优先级、关注列表、投递看板、SSE 通知、JD diff | 走通“上传简历 → 优先级 → JD 变更通知”（已完成：JWT + 轮换 refresh token、简历经同一技能引擎抽取、带解释的学习优先级、关注列表、投递看板与 JD 快照、Kafka → Redis pub/sub → SSE 实时通知、JD 技能/文本 diff、数据导出与账号删除；core-api 49 个集成测试（Testcontainers），端到端经 nginx 验证；OAuth、邮件通知、匹配推荐推迟） |
| **P5 判题** ✅ | 沙箱、多语言、worker pool、提交与结果推送、题库（外部引用 + 手动题） | 安全测试通过（网络/fork 炸弹/超时/超内存）（P5.1 已完成：一次性容器沙箱、C++/Java/Python、并发上限、同步 `/v1/run`，安全测试全部通过；P5.2 已完成：提交表、Kafka 队列与 worker、清扫恢复、重试；P5.3 已完成：12 道自建题（双参考解沙箱对拍）+ 48 道外部引用、题库接口；P5.4 已完成：判题结果经 Kafka → Redis → SSE 实时推送、题库与做题页，经 nginx 端到端验证） |
| **P6 题目生成** ✅ | 生成流水线、对拍、性能校验、去重、指标 | 报告通过率与成本；人工抽检（已完成：流水线、沙箱、种子与前端标记；三轮试生成 16 个候选 $2.61，13 道经人工抽检发布，gen-v3 首次通过 70%、最终 100%，单题 $0.16） |
| **P7 OA 备战** ✅ | OA 画像、用户上报、掌握度（Elo）、SM-2、排程、模拟考 | 给定截止日期生成并动态调整计划 |
| **P8 模拟面试（文字）** 🚧 | 面试画像、状态机面试官、Coding / BQ / 简历深挖、评分 Agent、校准、故事库 | 报告评分一致性与人工相关性（P8.1、P8.2 已完成：会话、状态机、Behavioral、页面、花费上限、评分报告） |
| **P9 准备度面板 + AI 接口** | 面板、Agent、MCP Server、周报 | Claude 中通过 MCP 查询成功 |
| **P10 语音 + 系统设计** | 流式 ASR / TTS、VAD、打断、白板系统设计面试 | 端到端延迟 < 1.5 s |
| **P11 部署与观测** | K8s、Terraform AWS、OTel、Grafana、k6 压测 | 线上可访问 Demo；性能报告 |

---

## 13. 竞品与差异化

| | Resume-Matcher / career-ops | JobFinderOS | LeetCode（公司标签/学习计划） | AI 模拟面试工具 | **SkillRadar** |
|---|---|---|---|---|---|
| 关注点 | 单岗位简历匹配 | 岗位发现打分 | 固定题库 | 通用模拟面试 | **全流程：市场 → 技能 → OA → 面试** |
| 数据时间维度 | 快照 | 快照 | — | — | **完整版本历史** |
| 技能归一化 | 少 | 少 | — | — | **本体 + 新兴技能发现** |
| 题目 | — | — | 固定、付费 | — | **生成 + 对拍验证** |
| 面试 | — | — | — | 通用 | **公司风格画像驱动 + 评分校准** |
| 个人化 | 简历 | 简历 | 做题记录 | 有限 | **投递、技能、掌握度、面试表现打通** |

---

## 14. 风险

| 风险 | 应对 |
|---|---|
| 数据样本偏差（Greenhouse / Lever / Ashby 以中小科技公司为主）。**实测（2026-11-10，约 4 万条实习/新毕业生岗位）：Workday 占 42.5%，三家合计仅约 15%** | UI 标注来源构成；**下一个优先接入 Workday 适配器**；Kaggle 数据对照 |
| ATS API 变动或限流 | 每个 connector 有契约测试；失败告警；退避 |
| 技能抽取不准 | 标注集 + 回归测试；本体可人工修正 |
| LLM 成本 | 规则优先、缓存、只对变更内容重新处理、按任务选模型 |
| 生成题错误 | 对拍 + 性能校验 + 人工抽检；用户可报错 |
| 沙箱逃逸 | 多层限制；判题节点隔离；依赖及时更新；可选 gVisor |
| 画像数据冷启动 | 官方资料打底；同学上报；样本量透明；类别先验平滑 |
| 评分不可靠 | 证据引用 + 一致性 / 人工相关性评估；报告中注明为练习参考 |
| 原题合规 | 仅结构化标签；上报内容过滤；不存储外部题面 |
| 隐私 | 加密、删除权、PII 过滤 |

---

## 15. 开放问题

- [ ] 项目名最终确认（检查 GitHub 重名）
- [ ] LLM 提供商与模型分层（抽取 / 生成 / 面试 / 评分各用什么）
- [ ] ASR / TTS 方案：本地 Whisper vs 云服务
- [x] Kafka 本地资源占用：本机 Docker 仅约 3.8 GB 内存 → 本地改用 Redpanda（Kafka 协议兼容，代码使用标准 Kafka 客户端）
- [ ] 判题隔离级别：Docker + seccomp 是否足够，是否引入 gVisor
- [ ] 是否开放给同学使用（影响认证、合规与运维要求）

---

## 16. 开发环境准备

| 工具 | 版本 | 备注 |
|---|---|---|
| Java | 25（`C:\Program Files\Java\latest\jdk-25`） | ⚠️ 系统 `JAVA_HOME` 指向 JDK 17，构建 core-api 时需指向 JDK 25 |
| Maven | 3.9.12 + 项目内 `mvnw` | — |
| Python / uv | 3.12.4 / 0.11.6 | — |
| Node / npm | 24.13 / 11.8 | — |
| Go | 1.27.3 | — |
| Docker Desktop | Engine 29.9 / Compose v5.7 | 分配内存约 3.8 GB（本机共 7.9 GB），Compose 已按此设置 mem_limit |
| kind / kubectl | 0.33 / 1.36 | — |
| Terraform | 1.17 | — |
| gh / git | 2.89 / 2.46 | — |
