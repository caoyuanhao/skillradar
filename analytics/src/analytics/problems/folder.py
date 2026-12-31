"""Load problems from a folder of your own into practice.problems.

For problems that don't belong in this repository, such as ones you may
practise with but not publish. The folder stays the original and the database
holds a copy, so run this again after changing something: problems that are
gone from the folder are retired. Everyone who can open the site can read its
problems, so don't load private ones into a public site.

    uv run python -m analytics.problems.folder DIR [--only NAME] [--dry-run]

Each problem is a directory DIR/<group>/<name>/ and is solved in Python by
completing a function or a class:

  README.md         "# Title", a table with its company, difficulty and
                    topics, then the statement in "## " sections
  solution.py       the starter code
  test_solution.py  unittest tests that import solution
  reference.py      a solution that passes them

Tests called test_example... are shown to the user by name, together with
what went wrong; the others stay hidden. When a problem is split into levels
(class TestLevel1, TestLevel2, ...) all of them are shown, like the test
files of a CodeSignal ICF project.

A problem that several companies ask may have a directory for each: of those
with the same title and starter code only the first is loaded, for all of the
companies.

A problem is loaded only if the real judge accepts reference.py within half
the time limit and doesn't accept solution.py as it is. Nothing in the folder
runs outside the judge's sandbox.
"""

from __future__ import annotations

import argparse
import ast
import contextlib
import re
import sys
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path

import psycopg

from . import seed

FILES = ("README.md", "solution.py", "test_solution.py", "reference.py")
TIME_LIMIT_MS = 2000  # as for C++; Python gets PYTHON_FACTOR times as long
MEMORY_LIMIT_MB = 256

# Columns of the table under the title.
COMPANY = ("company", "公司", "报告公司")
DIFFICULTY = ("difficulty", "难度")
TOPICS = ("topics", "考点")

# Sections that are about the problem instead of part of it.
NOT_STATEMENT = re.compile(r"## *(function signature|variants|source|常见变体|扩展|来源)", re.I)
SOURCE_NOTE = re.compile(r"\n---\s+(source|来源)", re.I)

# Written next to a company's name, but not companies themselves.
NOT_COMPANIES = {"codesignal", "codility", "hackerrank", "icf", "leetcode", "oa"}

# What the words for a topic say about our tags, narrow tags first.
TAGS = [
    ("sliding-window", r"sliding window|滑动窗口"),
    ("two-pointers", r"two pointers|双指针"),
    ("prefix-sum", r"prefix (sum|count)|running sum|difference array|前缀和|差分"),
    ("binary-search", r"binary search|二分"),
    ("monotonic-queue", r"monotonic (stack|queue)|deque|单调(栈|队列)"),
    ("stack", r"(?<!monotonic )stack|(?<!单调)栈"),
    ("linked-list", r"linked list|链表"),
    ("tries", r"\btries?\b|字典树|前缀树"),
    ("trees", r"(?<!segment )\btree|二叉树"),
    ("heap", r"heap|priority queue|堆"),
    ("intervals", r"interval|sweep line|区间"),
    ("greedy", r"greedy|贪心"),
    ("backtracking", r"backtracking|回溯"),
    ("bfs", r"\bbfs\b"),
    ("dfs", r"\bdfs\b"),
    ("union-find", r"union.find|disjoint set|并查集"),
    ("topological-sort", r"topological|拓扑"),
    ("shortest-path", r"shortest path|dijkstra|最短路"),
    ("graphs", r"graph|connected component|图论"),
    ("dynamic-programming", r"\bdp\b|dynamic programming|knapsack|动态规划|背包"),
    ("bit-manipulation", r"\bbit|位运算"),
    ("sorting", r"sort|排序"),
    ("strings", r"string|parsing|\bkmp\b|字符串|子串"),
    ("math", r"math|geometry|number theory|divisor|modular|arithmetic|数学|几何"),
    ("arrays-hashing", r"array|hash|counting|matrix|数组|哈希|矩阵"),
]
MAX_TAGS = 4


def slug_for(directory: Path) -> str:
    """group/01_two_words -> group-01-two-words"""
    name = f"{directory.parent.name}-{directory.name}".lower()
    return re.sub(r"[^a-z0-9]+", "-", name).strip("-")


def test_names(source: str) -> list[str]:
    """Class.method of every test, in order, without running the file."""
    return [
        f"{c.name}.{f.name}"
        for c in ast.parse(source).body
        if isinstance(c, ast.ClassDef)
        for f in c.body
        if isinstance(f, ast.FunctionDef) and f.name.startswith("test")
    ]


def facts(readme: str) -> dict[str, str]:
    """The table under the title: lower-cased column name -> text."""
    rows = [
        [cell.strip() for cell in line.strip().strip("|").split("|")]
        for line in readme.partition("\n## ")[0].splitlines()
        if line.startswith("|")
    ]
    return dict(zip(map(str.lower, rows[0]), rows[2], strict=False)) if len(rows) > 2 else {}


def statement(readme: str) -> str:
    """The sections that state the problem. Quotes (>) are remarks to the reader of the folder."""
    body = SOURCE_NOTE.split("## " + readme.partition("\n## ")[2])[0]
    kept, keep = [], True
    for line in body.splitlines():
        if line.startswith("## "):
            keep = not NOT_STATEMENT.match(line)
        if keep and not line.startswith(">"):
            kept.append(line)
    return "\n".join(kept).strip() + "\n"


def companies(text: str) -> list[str]:
    """Names in "Acme (also at Hooli)" or "Acme (2026-09)、Initech “Toy Queue” (2026-01)"."""
    text = re.sub(r"“[^”]*”|\"[^\"]*\"", " ", text)  # titles
    text = re.sub(
        r"[(（]([^()（）]*)[)）]",
        lambda m: ",".join(["", *re.split(r"也见于|\balso at\b", m[1])[1:], ""]),
        text,
    )
    names = []
    for part in re.split(r"[,/;:，、；：]", text):
        words = re.sub(r"[\u3000-\u9fff\uff00-\uffef]+", " ", part).split()
        name = " ".join(w for w in words if w.lower() not in NOT_COMPANIES).strip("+ ")
        if re.search(r"[A-Za-z]", name) and name not in names:
            names.append(name)
    return names


def tags(topics: str, starter: str) -> list[str]:
    found = ["design"] if re.search(r"^class ", starter, re.M) else []
    for topic in re.split(r"[,;，、；]", topics.lower()):
        found += [t for t, words in TAGS if re.search(words, topic) and t not in found]
    return found[:MAX_TAGS] or ["arrays-hashing"]


def difficulty(text: str, levels: bool) -> str:
    """The harder one of "Medium/Hard"; remarks in brackets don't count."""
    text = re.sub(r"[(（].*?[)）]", "", text).lower()
    named = [d for d in ("hard", "medium", "easy") if d in text]
    return named[0] if named else "hard" if levels else "medium"


def load(directory: Path) -> seed.Problem:
    slug = slug_for(directory)
    readme, starter, tests, _ = ((directory / f).read_text(encoding="utf-8") for f in FILES)
    # What follows the title in brackets is left out: it can give the approach away.
    title = re.match(r"# +(.+?)\s*([(（][^()（）]*[)）])?\s*\n", readme)
    if not title or "\n## " not in readme:
        raise seed.ProblemError(f"{slug}: README.md needs a title and ## sections")
    names = test_names(tests)
    if not names:
        raise seed.ProblemError(f"{slug}: no tests in test_solution.py")
    levels = any(n.startswith("TestLevel") for n in names)
    shown = [n for n in names if levels or ".test_example" in n] or names
    row = facts(readme)

    def fact(columns: tuple[str, ...]) -> str:
        return next((row[c] for c in columns if c in row), "")

    return seed.Problem(
        slug=slug,
        title=title[1],
        difficulty=difficulty(fact(DIFFICULTY), levels),
        tags=tags(fact(TOPICS), starter),
        statement=statement(readme),
        time_limit_ms=TIME_LIMIT_MS,
        memory_limit_mb=MEMORY_LIMIT_MB,
        checker={},
        tests=[seed.Test(n, "", n in shown) for n in names],
        solution=directory / "reference.py",
        origin="imported",
        unit=seed.UnitTests(starter, tests),
        companies=companies(fact(COMPANY)),
    )


def verify(p: seed.Problem, judge_url: str) -> str:
    """Judges reference.py and the starter code."""
    assert p.solution is not None and p.unit is not None
    limit = p.time_limit_ms * seed.PYTHON_FACTOR
    res = seed._judge(p, judge_url, "python", p.solution.read_text(encoding="utf-8"))
    seed._require_ac(p, res, "reference.py", limit)
    if seed._judge(p, judge_url, "python", p.unit.starter, run_all=False)["verdict"] == "AC":
        raise seed.ProblemError(f"{p.slug}: solution.py passes every test as it is")
    return f"reference {res['timeMillis']} ms / {limit} ms"


def merge_copies(bank: dict[str, seed.Problem | seed.ProblemError]) -> dict[str, str]:
    """Removes repeated problems from bank; returns which one stands for each of them."""
    first: dict[tuple[str, str], seed.Problem] = {}
    copies = {}
    for slug, p in list(bank.items()):
        if isinstance(p, seed.ProblemError):
            continue
        assert p.unit is not None
        kept = first.setdefault((p.title.casefold(), p.unit.starter), p)
        if kept is not p:
            kept.companies += [c for c in p.companies if c not in kept.companies]
            copies[slug] = kept.slug
            del bank[slug]
    return copies


def retire_others(conn: psycopg.Connection, slugs: list[str]) -> list[str]:
    """Withdraws imported problems that are not among slugs; past submissions stay."""
    rows = conn.execute(
        """UPDATE practice.problems SET status = 'retired', updated_at = now()
           WHERE origin = 'imported' AND status <> 'retired' AND slug <> ALL (%s)
           RETURNING slug""",
        (slugs,),
    )
    return sorted(r[0] for r in rows)


def main(argv: list[str] | None = None) -> int:
    ap = argparse.ArgumentParser(
        description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter
    )
    ap.add_argument("dir", type=Path)
    ap.add_argument("--db", default=seed.DEFAULT_DB)
    ap.add_argument("--judge", default=seed.DEFAULT_JUDGE)
    ap.add_argument(
        "--only", action="append", metavar="NAME",
        help="load only this problem (group-01-two-sum) or group (repeatable)",
    )  # fmt: skip
    ap.add_argument("--dry-run", action="store_true", help="check the problems, write nothing")
    args = ap.parse_args(argv)

    bank: dict[str, seed.Problem | seed.ProblemError] = {}
    for d in sorted(p.parent for p in args.dir.glob("*/*/README.md")):
        slug = slug_for(d)
        missing = [f for f in FILES if not (d / f).is_file()]
        if missing:
            print(f"skip  {slug}: no {', '.join(missing)}")
            continue
        try:
            bank[slug] = load(d)
        except seed.ProblemError as e:
            bank[slug] = e
    copies = merge_copies(bank)
    for slug, kept in copies.items():
        print(f"skip  {slug}: the same problem as {kept}")

    def wanted(slug: str) -> bool:
        names = [slug, *(copy for copy, kept in copies.items() if kept == slug)]
        return any(f"{n}-".startswith(f"{only}-") for n in names for only in args.only)

    chosen = [p for slug, p in bank.items() if not args.only or wanted(slug)]
    if not chosen:
        ap.error(f"no problems to load in {args.dir}")

    def check(
        p: seed.Problem | seed.ProblemError,
    ) -> tuple[seed.Problem, str] | seed.ProblemError:
        if isinstance(p, seed.ProblemError):
            return p
        try:
            return p, verify(p, args.judge)
        except seed.ProblemError as e:
            return e

    failures = 0
    with (
        contextlib.nullcontext() if args.dry_run else psycopg.connect(args.db) as conn,
        ThreadPoolExecutor(2) as pool,  # the judge runs two at a time
    ):
        for result in pool.map(check, chosen):
            try:
                if isinstance(result, seed.ProblemError):
                    raise result
                p, note = result
                action = "not written"
                if conn:
                    action = seed.upsert(conn, p)
                    conn.commit()
            except seed.ProblemError as e:
                if conn:
                    conn.rollback()
                failures += 1
                print(f"FAIL  {e}", file=sys.stderr)
                continue
            print(
                f"ok    {p.slug}: {p.difficulty}; {', '.join(p.tags)};"
                f" {', '.join(p.companies) or 'no company'}; {len(p.tests)} tests"
                f" ({sum(t.sample for t in p.tests)} shown), {note}, {action}",
                flush=True,
            )
        if conn and not args.only:
            for slug in retire_others(conn, list(bank)):
                print(f"retired  {slug}: no longer loaded from the folder")
    done = "checked" if args.dry_run else "loaded"
    print(f"{len(chosen) - failures} problems {done}, {failures} failed")
    return 1 if failures else 0


if __name__ == "__main__":
    sys.exit(main())
