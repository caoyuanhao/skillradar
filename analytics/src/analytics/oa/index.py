"""Company OA topic mixes from a public index of reported interview questions.

The source is TrueInterview's index on GitHub (tables under CC BY 4.0):
which company reported a question, in which round, its kind, difficulty and
topics. Only counts per company are kept. Titles, links and statements never
leave the checkout.

    uv run python -m analytics.oa.index build --source CHECKOUT --as-of 2026-12-28
    uv run python -m analytics.oa.index evaluate --source CHECKOUT
    uv run python -m analytics.oa.index load

build writes data/oa/index.json, load puts it into practice.oa_index*, and
evaluate is the cross-validation behind PRIOR_STRENGTH: most companies have a
handful of labelled OA questions, so a company's share of a topic is
(n_topic + K * prior) / (n + K), where the prior is the mix over all OAs.
"""

from __future__ import annotations

import argparse
import csv
import datetime as dt
import json
import math
import os
import random
import re
import sys
from collections import Counter, defaultdict
from collections.abc import Iterable
from dataclasses import dataclass
from pathlib import Path

import psycopg

DEFAULT_FILE = Path(__file__).resolve().parents[4] / "data" / "oa" / "index.json"
SOURCE = "TrueInterview"
SOURCE_URL = "https://github.com/kevin-2023-code/Tech-Interview-Questions"
LICENSE = "CC BY 4.0"

PRIOR_STRENGTH = 40.0  # chosen by evaluate()

# Source topic -> our topic (practice.tags).
TOPICS = {
    "arrays": "arrays-hashing",
    "hashing": "arrays-hashing",
    "matrix": "arrays-hashing",
    "backtracking": "backtracking",
    "binary-search": "binary-search",
    "bit-manipulation": "bit-manipulation",
    "dynamic-programming": "dynamic-programming",
    "graphs": "graphs",
    "greedy": "greedy",
    "heap": "heap",
    "intervals": "intervals",
    "linked-list": "linked-list",
    "math": "math",
    "sliding-window": "sliding-window",
    "sorting": "sorting",
    "stack": "stack",
    "strings": "strings",
    "topological-sort": "topological-sort",
    "trees": "trees",
    "tries": "tries",
    "two-pointers": "two-pointers",
}
BASE = sorted(set(TOPICS.values()))
# Topics the source only has as free-form tags: our topic -> (parent, tags).
CHILDREN = {
    "bfs": ("graphs", {"bfs", "breadth-first-search"}),
    "dfs": ("graphs", {"dfs", "depth-first-search"}),
    "union-find": ("graphs", {"union-find", "disjoint-set"}),
    "shortest-path": ("graphs", {"shortest-path", "dijkstra"}),
    "prefix-sum": ("arrays-hashing", {"prefix-sum"}),
    "monotonic-queue": ("stack", {"monotonic-stack", "monotonic-queue"}),
}
CODING = "algorithm"
DESIGN = "object-oriented-programming"  # our "design" topic


class SourceError(Exception):
    pass


@dataclass(frozen=True)
class Row:
    """One question reported in one company's OA."""

    company: str
    question: str
    kind: str
    difficulty: str | None
    topics: frozenset[str]
    month: str | None

    @property
    def labelled(self) -> bool:
        return self.kind == CODING and bool(self.topics)


def _questions(source: Path) -> dict[str, dict]:
    out = {}
    with (source / "data" / "questions.jsonl").open(encoding="utf-8") as f:
        for line in f:
            if line.strip():
                q = json.loads(line)
                out[q["url"].rsplit("/", 1)[1]] = q
    return out


def _topics(q: dict) -> frozenset[str]:
    unknown = set(q["topics"]) - TOPICS.keys()
    if unknown:
        raise SourceError(f"unknown source topics {sorted(unknown)}: add them to TOPICS")
    return frozenset(TOPICS[t] for t in q["topics"])


def read(source: Path) -> tuple[list[Row], dict[str, dict]]:
    """OA rows. Rounds are per company only in the company files, topics only in the full list."""
    questions = _questions(source)
    rows = []
    unknown = total = 0
    for path in sorted((source / "companies").glob("*/all.csv")):
        readme = (path.parent / "README.md").read_text(encoding="utf-8")
        title = re.search(r"^# (.+) interview questions\s*$", readme, re.M)
        if title is None:
            raise SourceError(f"no company name in {path.parent.name}/README.md")
        with path.open(encoding="utf-8", newline="") as f:
            for r in csv.DictReader(f):
                total += 1
                q = questions.get(r["Link"].rsplit("/", 1)[1])
                if q is None:
                    unknown += 1
                    continue
                if "OA" not in r["Round"].split("; "):
                    continue
                rows.append(
                    Row(
                        company=title[1],
                        question=q["slug"],
                        kind=q["format"],
                        difficulty=q["difficulty"],
                        topics=_topics(q),
                        month=(r["Last Reported"] or "")[:7] or None,
                    )
                )
    if not rows:
        raise SourceError(f"no OA rows in {source}")
    if unknown * 100 > total:  # the files disagree: a bad checkout or a changed format
        raise SourceError(f"{unknown} of {total} company rows are missing from questions.jsonl")
    return rows, questions


def prior_of(rows: Iterable[Row]) -> dict[str, float]:
    """Share of labelled OA questions that touch each topic; each question once."""
    seen = {r.question: r.topics for r in rows if r.labelled}
    n = Counter(t for ts in seen.values() for t in ts)
    return {t: (n[t] + 0.5) / (len(seen) + 1) for t in BASE}


def child_shares(questions: Iterable[dict]) -> dict[str, dict]:
    """How often a parent topic's tagged questions carry the narrower tag (all rounds)."""
    parents: Counter = Counter()
    hits: Counter = Counter()
    for q in questions:
        if q["format"] != CODING or not q["tags"]:
            continue
        topics = _topics(q)
        tags = {re.sub(r"[\s_]+", "-", t.strip().lower()) for t in q["tags"]}
        parents.update(topics)
        for child, (parent, names) in CHILDREN.items():
            if parent in topics and tags & names:
                hits[child] += 1
    return {
        c: {"parent": p, "share": round((hits[c] + 0.5) / (parents[p] + 1), 4)}
        for c, (p, _) in CHILDREN.items()
    }


def build(source: Path, as_of: dt.date) -> dict:
    rows, questions = read(source)
    kinds = {r.question: r.kind for r in rows}
    design = sum(k == DESIGN for k in kinds.values())
    coding = sum(k == CODING for k in kinds.values())
    by_company: dict[str, list[Row]] = defaultdict(list)
    for r in rows:
        by_company[r.company].append(r)
    companies = []
    for name, rs in sorted(by_company.items()):
        algo = [r for r in rs if r.kind == CODING]
        labelled = [r for r in algo if r.labelled]
        companies.append(
            {
                "name": name,
                "questions": len(rs),
                "coding": len(algo),
                "labelled": len(labelled),
                "design": sum(r.kind == DESIGN for r in rs),
                "topics": dict(sorted(Counter(t for r in labelled for t in r.topics).items())),
                "difficulty": dict(
                    sorted(Counter(r.difficulty for r in algo if r.difficulty).items())
                ),
                "formats": dict(sorted(Counter(r.kind for r in rs).items())),
                "last_reported": max((r.month for r in rs if r.month), default=None),
            }
        )
    return {
        "source": SOURCE,
        "source_url": SOURCE_URL,
        "license": LICENSE,
        "changes": "Aggregated to counts per company; no titles, links or statements.",
        "as_of": as_of.isoformat(),
        "prior_strength": PRIOR_STRENGTH,
        "design_share": round(design / (design + coding), 4),
        "prior": {t: round(p, 4) for t, p in prior_of(rows).items()},
        "children": child_shares(questions.values()),
        "companies": companies,
    }


def dump(index: dict) -> str:
    """One company per line, so a refresh gives a readable diff."""
    head = json.dumps({k: v for k, v in index.items() if k != "companies"}, indent=2)
    lines = ",\n".join("    " + json.dumps(c, ensure_ascii=False) for c in index["companies"])
    return head[:-2] + ',\n  "companies": [\n' + lines + "\n  ]\n}\n"


# ------------------------------------------------------------------ evaluation


def log_loss(rows: list[Row], strengths: list[float], folds: int = 10, seeds: int = 3) -> dict:
    """Held-out log loss (summed over topics, mean per question) of each model.

    Folds split questions, not rows, so a question two companies share is
    never both trained on and tested.
    """
    rows = [r for r in rows if r.labelled]
    slugs = sorted({r.question for r in rows})
    losses: dict[str, list[tuple[str, float]]] = defaultdict(list)
    for seed in range(seeds):
        rng = random.Random(seed)
        fold = {s: rng.randrange(folds) for s in slugs}
        for k in range(folds):
            train = [r for r in rows if fold[r.question] != k]
            if not train:
                continue
            prior = prior_of(train)
            flat = sum(prior.values()) / len(BASE)
            n = Counter(r.company for r in train)
            hits = Counter((r.company, t) for r in train for t in r.topics)
            for r in rows:
                if fold[r.question] != k:
                    continue
                models = {
                    "every topic the same": dict.fromkeys(BASE, flat),
                    "all OAs together": prior,
                }
                for s in strengths:
                    models[f"company, K={s:g}"] = {
                        t: (hits[r.company, t] + s * prior[t]) / (n[r.company] + s) for t in BASE
                    }
                for name, share in models.items():
                    loss = -sum(math.log(share[t] if t in r.topics else 1 - share[t]) for t in BASE)
                    losses[name].append((r.company, loss))
    return losses


def report(losses: dict[str, list[tuple[str, float]]]) -> str:
    base = losses["all OAs together"]
    out = [f"{'model':<24}{'log loss':>9}{'vs all OAs':>12}{'s.e.':>8}  (clustered by company)"]
    for name, values in losses.items():
        diff = [v[1] - b[1] for v, b in zip(values, base, strict=True)]
        mean = sum(diff) / len(diff)
        clusters: dict[str, float] = defaultdict(float)
        for (company, _), d in zip(values, diff, strict=True):
            clusters[company] += d - mean
        se = math.sqrt(sum(c * c for c in clusters.values())) / len(diff)
        out.append(
            f"{name:<24}{sum(v for _, v in values) / len(values):>9.3f}{mean:>+12.3f}{se:>8.3f}"
        )
    return "\n".join(out)


# ------------------------------------------------------------------ database


def load(conn: psycopg.Connection, index: dict) -> int:
    """Replaces the index in one transaction."""
    known = {r[0] for r in conn.execute("SELECT slug FROM practice.tags")}
    used = {*index["prior"], *index["children"], "design"}
    if used != known:
        raise SourceError(f"topics differ from practice.tags: {sorted(used ^ known)}")
    with conn.transaction():
        conn.execute("DELETE FROM practice.oa_index_companies")
        conn.execute("DELETE FROM practice.oa_index")
        conn.execute(
            """INSERT INTO practice.oa_index (source, source_url, license, as_of, prior_strength,
                   design_share, prior, children)
               VALUES (%s, %s, %s, %s, %s, %s, %s::jsonb, %s::jsonb)""",
            (
                index["source"],
                index["source_url"],
                index["license"],
                index["as_of"],
                index["prior_strength"],
                index["design_share"],
                json.dumps(index["prior"]),
                json.dumps(index["children"]),
            ),
        )
        with conn.cursor() as cur:
            cur.executemany(
                """INSERT INTO practice.oa_index_companies (company_key, name, questions, coding,
                       labelled, design, topics, difficulty, formats, last_reported)
                   VALUES (practice.company_key(%s), %s, %s, %s, %s, %s, %s::jsonb, %s::jsonb,
                       %s::jsonb, %s)""",
                [
                    (
                        c["name"],
                        c["name"],
                        c["questions"],
                        c["coding"],
                        c["labelled"],
                        c["design"],
                        json.dumps(c["topics"]),
                        json.dumps(c["difficulty"]),
                        json.dumps(c["formats"]),
                        c["last_reported"],
                    )
                    for c in index["companies"]
                ],
            )
    return len(index["companies"])


def main(argv: list[str] | None = None) -> int:
    ap = argparse.ArgumentParser(
        description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter
    )
    sub = ap.add_subparsers(dest="command", required=True)
    b = sub.add_parser("build", help="count the source into data/oa/index.json")
    b.add_argument("--source", type=Path, required=True, help="a checkout of the source repository")
    b.add_argument(
        "--as-of", type=dt.date.fromisoformat, required=True, help="date of the checkout"
    )
    b.add_argument("--file", type=Path, default=DEFAULT_FILE)
    e = sub.add_parser("evaluate", help="cross-validate the prior strength")
    e.add_argument("--source", type=Path, required=True)
    ld = sub.add_parser("load", help="load data/oa/index.json into the database")
    ld.add_argument("--file", type=Path, default=DEFAULT_FILE)
    ld.add_argument(
        "--db",
        default=os.environ.get(
            "DATABASE_URL", "postgresql://skillradar:skillradar@localhost:5432/skillradar"
        ),
    )
    args = ap.parse_args(argv)
    try:
        if args.command == "build":
            index = build(args.source, args.as_of)
            args.file.parent.mkdir(parents=True, exist_ok=True)
            args.file.write_text(dump(index), encoding="utf-8", newline="\n")
            cs = index["companies"]
            print(
                f"ok    {len(cs)} companies, {sum(c['questions'] for c in cs)} OA rows,"
                f" {sum(c['labelled'] for c in cs)} with topics -> {args.file}"
            )
        elif args.command == "evaluate":
            rows, _ = read(args.source)
            print(report(log_loss(rows, [5, 10, 20, 40, 80, 160])))
        else:
            index = json.loads(args.file.read_text(encoding="utf-8"))
            with psycopg.connect(args.db) as conn:
                print(f"ok    {load(conn, index)} companies loaded")
    except SourceError as err:
        print(f"FAIL  {err}", file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())
