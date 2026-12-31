"""Load the problem bank from data/problems into practice.problems.

Each original problem is a directory with:

  problem.yaml   title, difficulty, tags, limits, checker, hand-checked samples
  statement.md   the statement (Markdown)
  gen.py         tests(rng) -> hidden inputs; solve(input) -> expected output
  solution.cpp   an independent reference solution

Tests are generated, not stored in git: samples first, then tests() with a
fixed seed per problem, and expected outputs come from gen.solve. Before a
problem is published, three checks must agree:

  1. solve() reproduces every hand-written sample output;
  2. solution.cpp, judged by the real sandbox (judge POST /v1/run), is
     accepted on every test: two independent implementations agree;
  3. the reference uses at most half the time limit, so the limit leaves
     room for other correct solutions;
  4. gen.solve itself, submitted as a Python program, is accepted within half
     the Python limit, so the problem is fair to Python users too.

Tests are rewritten only when their hash changes. external.yaml lists
problems on other sites: number, title, tags and link only.

Problems written by the generation pipeline (analytics.problems.generate)
live in generated/<slug>/ with origin: generated in problem.yaml. Their
gen.py was written by a model, so it never runs on the host: tests are
built in a throw-away container (analytics.problems.sandbox), and the
problem stays a draft until a person sets reviewed: true.

    uv run python -m analytics.problems.seed [--only SLUG] [--skip-verify]
"""

from __future__ import annotations

import argparse
import hashlib
import importlib.util
import json
import os
import random
import sys
import time
import urllib.error
import urllib.request
from dataclasses import dataclass, field
from pathlib import Path
from types import ModuleType

import psycopg
import yaml

from . import sandbox

DEFAULT_DIR = Path(__file__).resolve().parents[4] / "data" / "problems"
DEFAULT_DB = os.environ.get(
    "DATABASE_URL", "postgresql://skillradar:skillradar@localhost:5432/skillradar"
)
DEFAULT_JUDGE = os.environ.get("JUDGE_URL", "http://localhost:8082")
LANGUAGE_BY_SUFFIX = {".cpp": "cpp", ".java": "java", ".py": "python"}
DIFFICULTIES = {"easy", "medium", "hard"}
ORIGINS = {"manual", "generated"}
# All tests of a problem go to the sandbox in one stdin stream and are held in
# the judge's memory (256 MB) while it runs, so keep each problem small.
MAX_TEST_BYTES = 10_000_000


class ProblemError(Exception):
    pass


@dataclass
class Test:
    input: str
    expected: str
    sample: bool


@dataclass
class UnitTests:
    """For a problem solved by completing a function or a class instead of writing a program."""

    starter: str  # what the user begins with
    tests: str  # a unittest file; each Test's input names one test of it


@dataclass
class Problem:
    slug: str
    title: str
    difficulty: str
    tags: list[str]
    statement: str
    time_limit_ms: int
    memory_limit_mb: int
    checker: dict
    tests: list[Test] = field(default_factory=list)
    solution: Path | None = None
    origin: str = "manual"
    published: bool = True
    unit: UnitTests | None = None
    companies: list[str] = field(default_factory=list)

    @property
    def tests_hash(self) -> str:
        h = hashlib.sha256(self.unit.tests.encode() if self.unit else b"")
        for t in self.tests:
            for part in (t.input, t.expected, "1" if t.sample else "0"):
                h.update(len(part).to_bytes(8, "big"))
                h.update(part.encode())
        return h.hexdigest()


def _load_module(path: Path) -> ModuleType:
    name = "problem_gen_" + path.parent.name.replace("-", "_")
    spec = importlib.util.spec_from_file_location(name, path)
    if spec is None or spec.loader is None:
        raise ProblemError(f"cannot load {path}")
    mod = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(mod)
    for fn in ("tests", "solve"):
        if not callable(getattr(mod, fn, None)):
            raise ProblemError(f"{path} must define {fn}()")
    return mod


def seed_for(slug: str) -> str:
    return f"skillradar:{slug}:v1"


def load_meta(
    directory: Path, known_tags: set[str]
) -> tuple[Problem, list[dict], ModuleType | None]:
    """Reads a problem directory without generating its hidden tests.

    gen.py is imported only for hand-written problems; for generated ones
    the module is None and tests come from the sandbox.
    """
    meta = yaml.safe_load((directory / "problem.yaml").read_text(encoding="utf-8"))
    slug = directory.name
    tags = list(meta.get("tags") or [])
    unknown = sorted(set(tags) - known_tags)
    if unknown:
        raise ProblemError(f"{slug}: unknown tags {unknown}")
    if meta.get("difficulty") not in DIFFICULTIES:
        raise ProblemError(f"{slug}: difficulty must be one of {sorted(DIFFICULTIES)}")
    solutions = [p for p in directory.glob("solution.*") if p.suffix in LANGUAGE_BY_SUFFIX]
    if len(solutions) != 1:
        raise ProblemError(f"{slug}: expected exactly one solution.(cpp|java|py)")
    samples = meta.get("samples") or []
    if not samples:
        raise ProblemError(f"{slug}: at least one sample is required")
    origin = meta.get("origin", "manual")
    if origin not in ORIGINS:
        raise ProblemError(f"{slug}: origin must be one of {sorted(ORIGINS)}")
    problem = Problem(
        slug=slug,
        title=meta["title"],
        difficulty=meta["difficulty"],
        tags=tags,
        statement=(directory / "statement.md").read_text(encoding="utf-8").strip() + "\n",
        time_limit_ms=int(meta.get("time_limit_ms", 1000)),
        memory_limit_mb=int(meta.get("memory_limit_mb", 256)),
        checker=meta.get("checker") or {},
        solution=solutions[0],
        origin=origin,
        published=origin == "manual" or meta.get("reviewed") is True,
    )
    if origin == "generated":
        return problem, samples, None
    return problem, samples, _load_module(directory / "gen.py")


def build(directory: Path, known_tags: set[str]) -> Problem:
    """Loads a problem and generates all of its tests."""
    problem, samples, gen = load_meta(directory, known_tags)
    if gen is None:
        return build_in_sandbox(directory, problem, samples)
    for i, s in enumerate(samples, 1):
        got = gen.solve(s["input"])
        if got != s["output"]:
            raise ProblemError(
                f"{problem.slug}: solve() gives {got!r} for sample {i}, expected {s['output']!r}"
            )
        problem.tests.append(Test(s["input"], s["output"], True))
    rng = random.Random(seed_for(problem.slug))
    for inp in gen.tests(rng):
        problem.tests.append(Test(inp, gen.solve(inp), False))
    return _check_size(problem)


def _check_size(problem: Problem) -> Problem:
    size = sum(len(t.input) + len(t.expected) for t in problem.tests)
    if size > MAX_TEST_BYTES:
        raise ProblemError(
            f"{problem.slug}: tests total {size / 1e6:.1f} MB, over the "
            f"{MAX_TEST_BYTES / 1e6:.0f} MB limit"
        )
    return problem


def build_in_sandbox(directory: Path, problem: Problem, samples: list[dict]) -> Problem:
    """Same as build(), but gen.py runs in a container (untrusted code)."""
    files = {"gen.py": (directory / "gen.py").read_text(encoding="utf-8")}
    try:
        res = sandbox.run(files, seed=seed_for(problem.slug), samples=[s["input"] for s in samples])
    except sandbox.SandboxError as e:
        raise ProblemError(f"{problem.slug}: {e}") from e
    if res["errors"]:
        raise ProblemError(f"{problem.slug}: {res['errors'][0]}")
    for i, (s, got) in enumerate(zip(samples, res["samples"], strict=True), 1):
        if got["output"] != s["output"]:
            raise ProblemError(
                f"{problem.slug}: solve() gives {got['output']!r} for sample {i}"
                f" ({got['error'] or 'no error'}), expected {s['output']!r}"
            )
        problem.tests.append(Test(s["input"], s["output"], True))
    for i, t in enumerate(res["tests"], 1):
        if t["error"]:
            raise ProblemError(f"{problem.slug}: solve() on test {i}: {t['error']}")
        problem.tests.append(Test(t["input"], t["expected"], False))
    return _check_size(problem)


# Mirrors judge/internal/sandbox/languages.go: Python gets 5x the C++ limit.
PYTHON_FACTOR = 5


MAIN = "\n\nimport sys\nsys.stdout.write(solve(sys.stdin.read()))\n"


def python_reference(directory: Path) -> str:
    """gen.py as a stdin/stdout program: what a Python user would submit."""
    return (directory / "gen.py").read_text(encoding="utf-8") + MAIN


def _judge(
    problem: Problem, judge_url: str, language: str, source: str, run_all: bool = True
) -> dict:
    body = {
        "language": language,
        "source": source,
        "tests": [{"input": t.input, "expected": t.expected} for t in problem.tests],
        "timeLimitMillis": problem.time_limit_ms,
        "memoryLimitMB": problem.memory_limit_mb,
        "checker": problem.checker,
        "runAll": run_all,
    }
    if problem.unit:
        body["unitTests"] = problem.unit.tests
    req = urllib.request.Request(
        judge_url.rstrip("/") + "/v1/run",
        data=json.dumps(body).encode(),
        headers={"Content-Type": "application/json"},
        method="POST",
    )
    try:
        with urllib.request.urlopen(req, timeout=900) as resp:
            return json.load(resp)
    except urllib.error.HTTPError as e:
        detail = e.read().decode(errors="replace")
        raise ProblemError(f"{problem.slug}: judge said {e.code}: {detail}") from e
    except urllib.error.URLError as e:
        raise ProblemError(f"{problem.slug}: judge unreachable at {judge_url}: {e.reason}") from e


def _require_ac(problem: Problem, res: dict, who: str, limit_ms: int) -> None:
    if res["verdict"] != "AC":
        failed = [t for t in res.get("tests") or [] if t["verdict"] != "AC"]
        detail = res.get("compileOutput") or res.get("message") or failed[:3]
        raise ProblemError(f"{problem.slug}: {who} got {res['verdict']}: {detail}")
    if res["timeMillis"] * 2 > limit_ms:
        raise ProblemError(
            f"{problem.slug}: {who} needs {res['timeMillis']} ms, over half the "
            f"{limit_ms} ms limit; raise the limit or speed it up"
        )


def verify(problem: Problem, judge_url: str) -> dict:
    """Judges both reference solutions on every test in the real sandbox.

    Returns the C++ result with the Python one under "python".
    """
    assert problem.solution is not None
    res = _judge(
        problem,
        judge_url,
        LANGUAGE_BY_SUFFIX[problem.solution.suffix],
        problem.solution.read_text(encoding="utf-8"),
    )
    _require_ac(problem, res, "reference solution", problem.time_limit_ms)
    py = _judge(problem, judge_url, "python", python_reference(problem.solution.parent))
    _require_ac(problem, py, "Python reference (gen.solve)", problem.time_limit_ms * PYTHON_FACTOR)
    res["python"] = py
    return res


def upsert(conn: psycopg.Connection, p: Problem) -> str:
    row = conn.execute(
        "SELECT id, tests_hash, origin FROM practice.problems WHERE slug = %s", (p.slug,)
    ).fetchone()
    if row and row[2] != p.origin:
        raise ProblemError(f"{p.slug}: the bank already has a problem of this name ({row[2]})")
    params = {
        "slug": p.slug,
        "title": p.title,
        "statement": p.statement,
        "difficulty": p.difficulty,
        "tags": p.tags,
        "tl": p.time_limit_ms,
        "ml": p.memory_limit_mb,
        "checker": json.dumps(p.checker),
        "hash": p.tests_hash,
        "origin": p.origin,
        "status": "published" if p.published else "draft",
    }
    if row is None:
        pid = conn.execute(
            """INSERT INTO practice.problems (slug, title, statement, difficulty, tags, origin,
                   time_limit_ms, memory_limit_mb, checker, status, tests_hash)
               VALUES (%(slug)s, %(title)s, %(statement)s, %(difficulty)s, %(tags)s, %(origin)s,
                   %(tl)s, %(ml)s, %(checker)s::jsonb, %(status)s, %(hash)s)
               RETURNING id""",
            params,
        ).fetchone()[0]
        action = "created"
    else:
        pid = row[0]
        action = "unchanged tests" if row[1] == p.tests_hash else "tests replaced"
        # Problems withdrawn by hand stay withdrawn; imported ones follow their folder.
        conn.execute(
            """UPDATE practice.problems SET title = %(title)s, statement = %(statement)s,
                   difficulty = %(difficulty)s, tags = %(tags)s, time_limit_ms = %(tl)s,
                   memory_limit_mb = %(ml)s, checker = %(checker)s::jsonb,
                   status = CASE WHEN status = 'retired' AND origin <> 'imported' THEN status
                       ELSE %(status)s END,
                   tests_hash = %(hash)s, updated_at = now()
               WHERE id = %(id)s""",
            params | {"id": pid},
        )
    if p.unit:
        conn.execute(
            """INSERT INTO practice.unit_tests (problem_id, language, starter, tests)
               VALUES (%s, 'python', %s, %s)
               ON CONFLICT (problem_id) DO UPDATE SET starter = EXCLUDED.starter,
                   tests = EXCLUDED.tests""",
            (pid, p.unit.starter, p.unit.tests),
        )
    conn.execute("DELETE FROM practice.problem_companies WHERE problem_id = %s", (pid,))
    for company in p.companies:
        conn.execute(
            """INSERT INTO practice.problem_companies (problem_id, company) VALUES (%s, %s)
               ON CONFLICT DO NOTHING""",
            (pid, company),
        )
    if action == "unchanged tests":
        return action
    conn.execute("DELETE FROM practice.test_cases WHERE problem_id = %s", (pid,))
    with conn.cursor().copy(
        "COPY practice.test_cases (problem_id, ordinal, input, expected, is_sample) FROM STDIN"
    ) as copy:
        for i, t in enumerate(p.tests, 1):
            copy.write_row((pid, i, t.input, t.expected, t.sample))
    return action


def load_external(path: Path, known_tags: set[str]) -> list[dict]:
    doc = yaml.safe_load(path.read_text(encoding="utf-8"))
    out, seen = [], set()
    for e in doc["problems"]:
        unknown = sorted(set(e["tags"]) - known_tags)
        if unknown:
            raise ProblemError(f"external {e['slug']}: unknown tags {unknown}")
        if e["difficulty"] not in DIFFICULTIES:
            raise ProblemError(f"external {e['slug']}: bad difficulty")
        slug = "lc-" + e["slug"]
        if slug in seen:
            raise ProblemError(f"external {e['slug']}: listed twice")
        seen.add(slug)
        out.append(
            {
                "slug": slug,
                "title": e["title"],
                "difficulty": e["difficulty"],
                "tags": e["tags"],
                "url": doc["url"].format(slug=e["slug"]),
                "label": f"{doc['source']} {e['number']}",
            }
        )
    return out


def upsert_external(conn: psycopg.Connection, e: dict) -> None:
    conn.execute(
        """INSERT INTO practice.problems
               (slug, title, difficulty, tags, origin, external_url, source_label, status)
           VALUES (%(slug)s, %(title)s, %(difficulty)s, %(tags)s, 'external', %(url)s, %(label)s,
               'published')
           ON CONFLICT (slug) DO UPDATE SET title = EXCLUDED.title,
               difficulty = EXCLUDED.difficulty,
               tags = EXCLUDED.tags, external_url = EXCLUDED.external_url,
               source_label = EXCLUDED.source_label, updated_at = now()""",
        e,
    )


def problem_dirs(root: Path) -> list[Path]:
    """Hand-written problems, then generated/<slug>/ ones."""
    dirs = sorted(d for d in root.iterdir() if (d / "problem.yaml").exists())
    gen = root / "generated"
    if gen.is_dir():
        dirs += sorted(d for d in gen.iterdir() if (d / "problem.yaml").exists())
    return dirs


def main(argv: list[str] | None = None) -> int:
    ap = argparse.ArgumentParser(
        description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter
    )
    ap.add_argument("--dir", type=Path, default=DEFAULT_DIR)
    ap.add_argument("--db", default=DEFAULT_DB)
    ap.add_argument("--judge", default=DEFAULT_JUDGE)
    ap.add_argument("--only", action="append", help="seed only this problem slug (repeatable)")
    ap.add_argument("--skip-verify", action="store_true", help="do not judge reference solutions")
    args = ap.parse_args(argv)

    failures = 0
    with psycopg.connect(args.db) as conn:
        known_tags = {r[0] for r in conn.execute("SELECT slug FROM practice.tags")}
        dirs = problem_dirs(args.dir)
        if args.only:
            dirs = [d for d in dirs if d.name in set(args.only)]
        for d in dirs:
            start = time.monotonic()
            try:
                p = build(d, known_tags)
                note = ""
                if not args.skip_verify:
                    res = verify(p, args.judge)
                    note = (
                        f", reference {res['timeMillis']} ms / {p.time_limit_ms} ms,"
                        f" Python {res['python']['timeMillis']} ms /"
                        f" {p.time_limit_ms * PYTHON_FACTOR} ms"
                    )
                action = upsert(conn, p)
                conn.commit()
                size = sum(len(t.input) + len(t.expected) for t in p.tests) / 1e6
                draft = "" if p.published else " [draft: set reviewed: true to publish]"
                print(
                    f"ok    {p.slug}: {len(p.tests)} tests ({size:.1f} MB), {action}{note}{draft}"
                    f" [{time.monotonic() - start:.1f}s]"
                )
            except ProblemError as e:
                conn.rollback()
                failures += 1
                print(f"FAIL  {e}", file=sys.stderr)
        external = args.dir / "external.yaml"
        if external.exists() and not args.only:
            entries = load_external(external, known_tags)
            for e in entries:
                upsert_external(conn, e)
            conn.commit()
            print(f"ok    {len(entries)} external problems")
    return 1 if failures else 0


if __name__ == "__main__":
    sys.exit(main())
