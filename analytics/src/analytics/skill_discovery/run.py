"""CLI: LLM skill discovery over a sample of tech postings.

    uv run python -m analytics.skill_discovery.run --sample 100 --mode sync
    uv run python -m analytics.skill_discovery.run --sample 2000 --mode batch --budget-usd 15 --yes

Steps: draw a reproducible sample (excluding the human evaluation set),
estimate cost and stop if it exceeds --budget-usd (unless --yes), call
Claude for postings not yet cached, then compare with the dictionary
extractor, upsert unmapped terms into skills.skill_candidates and write a
Markdown report. Job text is never written to the report.
"""

from __future__ import annotations

import argparse
import asyncio
import json
import os
import sys
import time
from collections import Counter, defaultdict
from dataclasses import dataclass
from pathlib import Path

import anthropic
import psycopg
from anthropic.types.message_create_params import MessageCreateParamsNonStreaming
from anthropic.types.messages.batch_create_params import Request
from pydantic import ValidationError

from .prompt import PROMPT_VERSION, SCHEMA, SYSTEM, SkillList, cost_usd, user_message
from .taxonomy import Taxonomy, normalize

REPO = Path(__file__).resolve().parents[4]


@dataclass
class Posting:
    version_id: int
    title: str
    text: str


def load_dotenv(path: Path) -> None:
    """Fill missing env vars from the repo's .env (git-ignored). Values are
    never printed."""
    if not path.exists():
        return
    for line in path.read_text(encoding="utf-8").splitlines():
        line = line.strip()
        if not line or line.startswith("#") or "=" not in line:
            continue
        key, _, value = line.partition("=")
        key, value = key.strip(), value.strip().strip('"').strip("'")
        if value and not os.environ.get(key):
            os.environ[key] = value


def eval_sample_ids() -> list[int]:
    """Postings of every labeled evaluation set (tuning and held-out), which
    discovery must not see: taxonomy changes drawn from them would bias the
    evaluation."""
    ids: list[int] = []
    for p in (REPO / "data" / "eval").glob("**/sample.json"):
        ids += [it["version_id"] for it in json.loads(p.read_text(encoding="utf-8"))["items"]]
    return ids


def select_sample(conn: psycopg.Connection, n: int, seed: str) -> list[Posting]:
    rows = conn.execute(
        """SELECT v.id, v.title, v.description_text
           FROM ingestion.jobs j
           JOIN ingestion.job_versions v ON v.job_id = j.id AND v.version_no = j.current_version
           JOIN skills.job_profiles p ON p.job_version_id = v.id
           WHERE j.status = 'OPEN' AND p.is_tech
             AND length(v.description_text) BETWEEN 300 AND 20000
             AND NOT (v.id = ANY(%s))
           ORDER BY md5(%s || v.id::text) LIMIT %s""",
        (eval_sample_ids(), seed, n),
    ).fetchall()
    return [Posting(*r) for r in rows]


def cached_ids(conn: psycopg.Connection, ids: list[int], model: str) -> set[int]:
    rows = conn.execute(
        """SELECT job_version_id FROM skills.llm_extractions
           WHERE job_version_id = ANY(%s) AND prompt_version = %s AND model = %s""",
        (ids, PROMPT_VERSION, model),
    ).fetchall()
    return {r[0] for r in rows}


def store(conn, version_id, model, result: SkillList, usage, batch_id=None) -> None:
    conn.execute(
        """INSERT INTO skills.llm_extractions
           (job_version_id, prompt_version, model, result, input_tokens, output_tokens, batch_id)
           VALUES (%s, %s, %s, %s, %s, %s, %s)
           ON CONFLICT (job_version_id, prompt_version, model) DO UPDATE
           SET result = EXCLUDED.result, input_tokens = EXCLUDED.input_tokens,
               output_tokens = EXCLUDED.output_tokens, batch_id = EXCLUDED.batch_id, created_at = now()""",
        (
            version_id,
            PROMPT_VERSION,
            model,
            json.dumps(result.model_dump()),
            usage.input_tokens,
            usage.output_tokens,
            batch_id,
        ),
    )
    conn.commit()


def request_params(p: Posting, model: str, effort: str, max_tokens: int) -> dict:
    return {
        "model": model,
        "max_tokens": max_tokens,
        "system": SYSTEM,
        "messages": [{"role": "user", "content": user_message(p.title, p.text)}],
        "output_config": {"effort": effort, "format": {"type": "json_schema", "schema": SCHEMA}},
    }


def parse_message(msg) -> SkillList | None:
    """Validate a response; None for refusals, truncation or bad JSON."""
    if msg.stop_reason in ("refusal", "max_tokens"):
        return None
    text = next((b.text for b in msg.content if b.type == "text"), None)
    if text is None:
        return None
    try:
        return SkillList.model_validate_json(text)
    except ValidationError:
        return None


# ------------------------------------------------------------------ run modes


async def run_sync(conn, postings, model, effort, max_tokens, concurrency) -> dict:
    client = anthropic.AsyncAnthropic(max_retries=4)
    sem = asyncio.Semaphore(concurrency)
    stats = Counter()

    async def one(p: Posting):
        async with sem:
            try:
                msg = await client.messages.create(**request_params(p, model, effort, max_tokens))
            except anthropic.AuthenticationError:
                raise
            except (anthropic.APIStatusError, anthropic.APIConnectionError) as e:
                return p, None, f"{type(e).__name__}"
            return p, msg, None

    done = 0
    for fut in asyncio.as_completed([one(p) for p in postings]):
        p, msg, err = await fut
        done += 1
        if err:
            stats["api_error"] += 1
            continue
        stats["input_tokens"] += msg.usage.input_tokens
        stats["output_tokens"] += msg.usage.output_tokens
        result = parse_message(msg)
        if result is None:
            stats[f"unusable_{msg.stop_reason}"] += 1
            continue
        store(conn, p.version_id, model, result, msg.usage)
        stats["ok"] += 1
        if done % 25 == 0 or done == len(postings):
            print(f"  {done}/{len(postings)} done", flush=True)
    return dict(stats)


def run_batch(conn, postings, model, effort, max_tokens, poll_s: int = 30) -> dict:
    client = anthropic.Anthropic(max_retries=4)
    reqs = [
        Request(
            custom_id=str(p.version_id),
            params=MessageCreateParamsNonStreaming(**request_params(p, model, effort, max_tokens)),
        )
        for p in postings
    ]
    batch = client.messages.batches.create(requests=reqs)
    print(f"  batch {batch.id} submitted ({len(reqs)} requests)", flush=True)
    while True:
        batch = client.messages.batches.retrieve(batch.id)
        if batch.processing_status == "ended":
            break
        c = batch.request_counts
        print(
            f"  {batch.processing_status}: processing={c.processing} succeeded={c.succeeded}",
            flush=True,
        )
        time.sleep(poll_s)

    stats = Counter()
    for r in client.messages.batches.results(batch.id):
        if r.result.type != "succeeded":
            stats[f"batch_{r.result.type}"] += 1
            continue
        msg = r.result.message
        stats["input_tokens"] += msg.usage.input_tokens
        stats["output_tokens"] += msg.usage.output_tokens
        result = parse_message(msg)
        if result is None:
            stats[f"unusable_{msg.stop_reason}"] += 1
            continue
        store(conn, int(r.custom_id), model, result, msg.usage, batch.id)
        stats["ok"] += 1
    return dict(stats)


# ------------------------------------------------------------------ analysis


def analyze(conn, tax: Taxonomy, model: str, ids: list[int]) -> dict:
    llm_rows = conn.execute(
        """SELECT job_version_id, result, input_tokens, output_tokens FROM skills.llm_extractions
           WHERE job_version_id = ANY(%s) AND prompt_version = %s AND model = %s""",
        (ids, PROMPT_VERSION, model),
    ).fetchall()
    dict_rows = conn.execute(
        "SELECT job_version_id, skill_id, requirement FROM skills.job_skills WHERE job_version_id = ANY(%s)",
        (ids,),
    ).fetchall()
    dict_by_v: dict[int, dict[str, str]] = defaultdict(dict)
    for v, sid, req in dict_rows:
        dict_by_v[v][sid] = req

    agree = llm_total = dict_total = req_same = 0
    llm_only, dict_only = Counter(), Counter()
    cand_docs: dict[str, set[int]] = defaultdict(set)
    cand_req: dict[str, Counter] = defaultdict(Counter)
    cand_spell: dict[str, Counter] = defaultdict(Counter)
    tokens_in = tokens_out = 0

    for v, result, tin, tout in llm_rows:
        tokens_in += tin
        tokens_out += tout
        llm_ids: dict[str, str] = {}
        for item in result["skills"]:
            sid = tax.match(item["name"])
            if sid:
                prev = llm_ids.get(sid)
                rank = {"required": 3, "preferred": 2, "mentioned": 1}
                if prev is None or rank[item["requirement"]] > rank[prev]:
                    llm_ids[sid] = item["requirement"]
            else:
                key = normalize(item["name"])
                if len(key) < 2:
                    continue
                cand_docs[key].add(v)
                cand_req[key][item["requirement"]] += 1
                cand_spell[key][item["name"].strip()] += 1
        d = dict_by_v.get(v, {})
        both = set(llm_ids) & set(d)
        agree += len(both)
        llm_total += len(llm_ids)
        dict_total += len(d)
        req_same += sum(1 for s in both if llm_ids[s] == d[s])
        llm_only.update(set(llm_ids) - set(d))
        dict_only.update(set(d) - set(llm_ids))

    candidates = sorted(
        (
            {
                "term": k,
                "display": cand_spell[k].most_common(1)[0][0],
                "postings": len(docs),
                "required": cand_req[k]["required"],
                "preferred": cand_req[k]["preferred"],
                "examples": sorted(docs)[:5],
            }
            for k, docs in cand_docs.items()
        ),
        key=lambda c: (-c["postings"], c["term"]),
    )
    return {
        "postings": len(llm_rows),
        "tokens_in": tokens_in,
        "tokens_out": tokens_out,
        "llm_total": llm_total,
        "dict_total": dict_total,
        "agree": agree,
        "req_same": req_same,
        "llm_only": llm_only,
        "dict_only": dict_only,
        "candidates": candidates,
    }


def upsert_candidates(conn, candidates: list[dict], min_postings: int) -> int:
    n = 0
    for c in candidates:
        if c["postings"] < min_postings:
            continue
        conn.execute(
            """INSERT INTO skills.skill_candidates (term, display, postings, required, preferred, examples)
               VALUES (%(term)s, %(display)s, %(postings)s, %(required)s, %(preferred)s, %(examples)s)
               ON CONFLICT (term) DO UPDATE SET display = EXCLUDED.display, postings = EXCLUDED.postings,
                 required = EXCLUDED.required, preferred = EXCLUDED.preferred,
                 examples = EXCLUDED.examples, updated_at = now()""",
            c,
        )
        n += 1
    conn.commit()
    return n


def render_report(a: dict, tax: Taxonomy, model: str, effort: str, mode: str, seed: str) -> str:
    def pct(x, y):
        return f"{100 * x / y:.1f}%" if y else "n/a"

    cost = cost_usd(model, a["tokens_in"], a["tokens_out"], batch=False)
    lines = [
        f"# LLM skill discovery — `{model}` (prompt {PROMPT_VERSION})",
        "",
        f"Postings analysed: **{a['postings']}** (seed `{seed}`, human eval set excluded). "
        f"Effort `{effort}`. Tokens: {a['tokens_in']:,} in / {a['tokens_out']:,} out "
        f"(≈ ${cost:.2f} at standard rates; batch runs cost half).",
        "",
        "## Dictionary extractor vs. LLM (silver comparison, not ground truth)",
        "",
        "Only skills that exist in the taxonomy are compared.",
        "",
        "| Metric | Value |",
        "|---|---|",
        f"| LLM skills (mapped to taxonomy) | {a['llm_total']:,} |",
        f"| Dictionary skills | {a['dict_total']:,} |",
        f"| Found by both | {a['agree']:,} |",
        f"| Share of LLM skills the dictionary also found | {pct(a['agree'], a['llm_total'])} |",
        f"| Share of dictionary skills the LLM also found | {pct(a['agree'], a['dict_total'])} |",
        f"| Same requirement level, when both found it | {pct(a['req_same'], a['agree'])} |",
        "",
        "### Most frequent LLM-only skills (likely dictionary misses: alias or phrasing gaps)",
        "",
        "| Skill | Postings |",
        "|---|---|",
        *[f"| {tax.names.get(s, s)} | {n} |" for s, n in a["llm_only"].most_common(25)],
        "",
        "### Most frequent dictionary-only skills (dictionary false positives or LLM omissions)",
        "",
        "| Skill | Postings |",
        "|---|---|",
        *[f"| {tax.names.get(s, s)} | {n} |" for s, n in a["dict_only"].most_common(25)],
        "",
        "## Candidate skills not in the taxonomy",
        "",
        "Review before adding anything to `data/skills/taxonomy.yaml`.",
        "",
        "| Term | Postings | Required | Preferred |",
        "|---|---|---|---|",
        *[
            f"| {c['display']} | {c['postings']} | {c['required']} | {c['preferred']} |"
            for c in a["candidates"][:60]
        ],
        "",
    ]
    return "\n".join(lines)


# ------------------------------------------------------------------ main


def main(argv: list[str] | None = None) -> int:
    ap = argparse.ArgumentParser(
        description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter
    )
    ap.add_argument("--sample", type=int, default=100)
    ap.add_argument("--seed", default="skillradar-llm-v1")
    ap.add_argument("--model", default="claude-opus-5-5")
    ap.add_argument("--effort", default="low", choices=["low", "medium", "high", "xhigh", "max"])
    ap.add_argument("--max-tokens", type=int, default=6000)
    ap.add_argument("--mode", choices=["sync", "batch"], default="sync")
    ap.add_argument("--concurrency", type=int, default=6)
    ap.add_argument(
        "--budget-usd", type=float, default=5.0, help="abort if the estimate exceeds this"
    )
    ap.add_argument(
        "--yes", action="store_true", help="proceed even if the estimate exceeds the budget"
    )
    ap.add_argument(
        "--report-only", action="store_true", help="no API calls; analyse cached results"
    )
    ap.add_argument("--min-candidate-postings", type=int, default=2)
    ap.add_argument("--taxonomy", default=str(REPO / "data" / "skills" / "taxonomy.yaml"))
    ap.add_argument("--report", default=None, help="Markdown report path (default docs/eval/...)")
    args = ap.parse_args(argv)

    load_dotenv(REPO / ".env")
    db = os.environ.get(
        "DATABASE_URL", "postgresql://skillradar:skillradar@localhost:5432/skillradar"
    )
    db = db.replace("postgres://", "postgresql://", 1)
    tax = Taxonomy.load(args.taxonomy)

    with psycopg.connect(db) as conn:
        sample = select_sample(conn, args.sample, args.seed)
        ids = [p.version_id for p in sample]
        have = cached_ids(conn, ids, args.model)
        pending = [p for p in sample if p.version_id not in have]
        # ~4 chars/token for input; output estimate covers JSON plus low-effort thinking.
        est_in = sum(len(p.text) // 4 + 450 for p in pending)
        est_out = 900 * len(pending)
        est = cost_usd(args.model, est_in, est_out, batch=args.mode == "batch")
        print(
            f"sample {len(sample)} postings: {len(have)} cached, {len(pending)} to call "
            f"with {args.model} (effort {args.effort}, {args.mode}); estimated cost ≈ ${est:.2f}"
        )

        if pending and not args.report_only:
            if est > args.budget_usd and not args.yes:
                print(
                    f"estimate exceeds --budget-usd {args.budget_usd}; re-run with --yes to proceed"
                )
                return 2
            if not (os.environ.get("ANTHROPIC_API_KEY") or os.environ.get("ANTHROPIC_AUTH_TOKEN")):
                print("ANTHROPIC_API_KEY is not set (environment or repo .env)")
                return 2
            try:
                if args.mode == "sync":
                    stats = asyncio.run(
                        run_sync(
                            conn,
                            pending,
                            args.model,
                            args.effort,
                            args.max_tokens,
                            args.concurrency,
                        )
                    )
                else:
                    stats = run_batch(conn, pending, args.model, args.effort, args.max_tokens)
            except anthropic.AuthenticationError:
                print("authentication failed: check ANTHROPIC_API_KEY")
                return 2
            spent = cost_usd(
                args.model,
                stats.get("input_tokens", 0),
                stats.get("output_tokens", 0),
                args.mode == "batch",
            )
            print(f"run finished: {json.dumps(stats)}; actual cost ≈ ${spent:.2f}")

        a = analyze(conn, tax, args.model, ids)
        n = upsert_candidates(conn, a["candidates"], args.min_candidate_postings)
        report = render_report(a, tax, args.model, args.effort, args.mode, args.seed)
        out = Path(args.report or REPO / "docs" / "eval" / f"llm-skill-discovery-{args.model}.md")
        out.parent.mkdir(parents=True, exist_ok=True)
        out.write_text(report, encoding="utf-8")
        print(
            f"analysed {a['postings']} postings; {len(a['candidates'])} candidate terms "
            f"({n} with >= {args.min_candidate_postings} postings upserted); report -> {out}"
        )
    return 0


if __name__ == "__main__":
    sys.exit(main())
