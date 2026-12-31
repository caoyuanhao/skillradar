"""Loading problems from a folder of one's own (analytics.problems.folder).

The problems here are made up. The judge is a fake; what it does with unit
tests is covered by the judge's own tests. The database part needs
TEST_DATABASE_URL with core-api's schema, which the judge's Go tests create.
"""

import os
import re
from pathlib import Path

import psycopg
import pytest

from analytics.problems import folder, seed

ROOT = Path(__file__).resolve().parents[2]
MIGRATION = ROOT / "core-api/src/main/resources/db/migration/V7__problem_bank.sql"
URL = os.environ.get("TEST_DATABASE_URL", "").replace("postgres://", "postgresql://", 1)

FUNCTION = {
    "README.md": """# Running Total (Prefix Sums in One Pass)

| 公司 | 平台/轮次 | 报告时间 | 难度 | 考点 |
|---|---|---|---|---|
| Acme (也见于 Hooli, Pied Piper) | OA (HackerRank) | 2026-09 | Easy/Medium | Prefix Sum, Arrays |

> 中文速览：a summary for the reader of the folder.

## Problem

Return the running totals of `nums`.

## Constraints

- `1 <= len(nums) <= 10^5`

## Function signature

```python
def running_total(nums: list[int]) -> list[int]: ...
```

## Examples

```
[1, 2] -> [1, 3]
```

---
来源：a forum
""",
    "solution.py": "def running_total(nums):\n    raise NotImplementedError\n",
    "reference.py": "from itertools import accumulate\n\n\ndef running_total(nums):\n"
    "    return list(accumulate(nums))\n",
    "test_solution.py": """import unittest

from solution import running_total


def helper():
    pass


class Test(unittest.TestCase):
    def setUp(self):
        self.n = 3

    def test_examples(self):
        self.assertEqual(running_total([1, 2]), [1, 3])

    def test_large(self):
        self.assertEqual(running_total([1] * self.n)[-1], self.n)
""",
}
LEVELS = {
    "README.md": """# Tiny Store

| Company | Topics |
|---|---|
| Hooli | Hash Map |

## Level 1

Set and get.

---

## Level 2

Scan.

## Variants

None.
""",
    "solution.py": "class Store:\n    def get(self, key):\n        raise NotImplementedError\n",
    "reference.py": "class Store:\n    def get(self, key):\n        return None\n",
    "test_solution.py": """import unittest

from solution import Store


class TestLevel1(unittest.TestCase):
    def test_example(self):
        self.assertIsNone(Store().get("a"))

    def test_missing(self):
        self.assertIsNone(Store().get("b"))


class TestLevel2(unittest.TestCase):
    def test_scan(self):
        self.assertIsNone(Store().get("c"))
""",
}


def write(root: Path, name: str, files: dict[str, str]) -> Path:
    d = root / name
    d.mkdir(parents=True, exist_ok=True)
    for f, text in files.items():
        (d / f).write_text(text, encoding="utf-8")
    return d


@pytest.fixture
def bank(tmp_path) -> Path:
    write(tmp_path, "Acme_Corp/01_running_total", FUNCTION)
    write(tmp_path, "Levels/01_tiny_store", LEVELS)
    write(tmp_path, "Repos/01_broken_app", {"README.md": "# Broken App\n"})
    return tmp_path


@pytest.fixture
def judge(monkeypatch):
    """Accepts references and nothing else. Returns the sources it was given."""
    seen = []

    def fake(p, url, language, source, run_all=True):
        assert language == "python"
        seen.append(source)
        ok = "NotImplementedError" not in source
        return {"verdict": "AC" if ok else "RE", "timeMillis": 40, "tests": []}

    monkeypatch.setattr(seed, "_judge", fake)
    return seen


def test_function_problem(bank):
    p = folder.load(bank / "Acme_Corp/01_running_total")
    assert p.slug == "acme-corp-01-running-total"
    assert p.title == "Running Total"  # the approach in brackets is left out
    assert (p.difficulty, p.tags) == ("medium", ["prefix-sum", "arrays-hashing"])
    assert p.companies == ["Acme", "Hooli", "Pied Piper"]
    assert p.statement == (
        "## Problem\n\nReturn the running totals of `nums`.\n\n"
        "## Constraints\n\n- `1 <= len(nums) <= 10^5`\n\n"
        "## Examples\n\n```\n[1, 2] -> [1, 3]\n```\n"
    )
    assert [(t.input, t.expected, t.sample) for t in p.tests] == [
        ("Test.test_examples", "", True),
        ("Test.test_large", "", False),
    ]
    assert p.origin == "imported" and p.published
    assert p.unit == seed.UnitTests(FUNCTION["solution.py"], FUNCTION["test_solution.py"])


def test_problem_in_levels_shows_all_tests(bank):
    p = folder.load(bank / "Levels/01_tiny_store")
    assert (p.difficulty, p.tags) == ("hard", ["design", "arrays-hashing"])
    assert [t.input for t in p.tests if t.sample] == [
        "TestLevel1.test_example",
        "TestLevel1.test_missing",
        "TestLevel2.test_scan",
    ]
    assert p.statement == "## Level 1\n\nSet and get.\n\n---\n\n## Level 2\n\nScan.\n"


def test_without_example_tests_all_are_shown(bank):
    text = FUNCTION["test_solution.py"].replace("test_examples", "test_small")
    d = write(bank, "Acme_Corp/02_x", FUNCTION | {"test_solution.py": text})
    assert all(t.sample for t in folder.load(d).tests)


@pytest.mark.parametrize(
    ("files", "error"),
    [
        ({"README.md": "Running Total\n"}, "needs a title"),
        ({"README.md": "# Running Total\n\nText.\n"}, "needs a title"),
        ({"test_solution.py": "def test_x():\n    pass\n"}, "no tests"),
    ],
)
def test_unusable_problem(bank, files, error):
    with pytest.raises(seed.ProblemError, match=error):
        folder.load(write(bank, "Acme_Corp/02_x", FUNCTION | files))


@pytest.mark.parametrize(
    ("text", "names"),
    [
        ("Acme (also at Hooli)", ["Acme", "Hooli"]),
        (
            "Initech (2026-09 也见于 Pied Piper / Umbrella CodeSignal)",
            ["Initech", "Pied Piper", "Umbrella"],
        ),
        ("Acme (Part/Two 变体, 2026-06)、Acme (2026-01)", ["Acme"]),
        (
            "Hooli、Acme (2026-09)；Initech “Toy Queue (Sizes + Undo)” 变体 (2026-05)；"
            "另有 Acme/iCorp 报告 “Paint a Fence” + “Paint It Again” (2026-02)",
            ["Hooli", "Acme", "Initech", "iCorp"],
        ),
        ("CodeSignal ICF 自编练习；类似的题：Umbrella “Tiny Disk” (2026-05)", ["Umbrella"]),
        ("没有公司（自己写的模拟题）", []),
        ("", []),
    ],
)
def test_companies(text, names):
    assert folder.companies(text) == names


@pytest.mark.parametrize(
    ("topics", "tags"),
    [
        ("Sliding Window / Two Pointers", ["sliding-window", "two-pointers"]),
        ("Segment Tree (range add), Greedy", ["greedy"]),
        ("Monotonic Stack", ["monotonic-queue"]),
        ("Tree DP, Post-order DFS", ["trees", "dynamic-programming", "dfs"]),
        ("哈希表、多关键字排序；最小堆", ["arrays-hashing", "sorting", "heap"]),
        ("BFS, DFS, Greedy, Stack, Math", ["bfs", "dfs", "greedy", "stack"]),
        ("Simulation", ["arrays-hashing"]),
        ("", ["arrays-hashing"]),
    ],
)
def test_tags(topics, tags):
    assert folder.tags(topics, "def f(): ...") == tags


def test_tags_are_the_banks():
    known = set(re.findall(r"\('([a-z0-9-]+)',\s+'", MIGRATION.read_text(encoding="utf-8")))
    assert {t for t, _ in folder.TAGS} | {"design"} == known


@pytest.mark.parametrize(
    ("text", "levels", "expected"),
    [
        ("Medium-Hard", False, "hard"),
        ("Medium（LC 原题为 Hard）", False, "medium"),
        ("", False, "medium"),
        ("", True, "hard"),
    ],
)
def test_difficulty(text, levels, expected):
    assert folder.difficulty(text, levels) == expected


def test_reference_and_starter_are_judged(bank, judge):
    p = folder.load(bank / "Acme_Corp/01_running_total")
    assert folder.verify(p, "http://judge") == "reference 40 ms / 10000 ms"
    assert judge == [FUNCTION["reference.py"], FUNCTION["solution.py"]]
    p.solution.write_text(FUNCTION["solution.py"], encoding="utf-8")
    with pytest.raises(seed.ProblemError, match=r"reference\.py got RE"):
        folder.verify(p, "http://judge")


def test_starter_that_passes_is_refused(bank, judge, capsys):
    write(bank, "Acme_Corp/01_running_total", {"solution.py": FUNCTION["reference.py"]})
    assert folder.main([str(bank), "--dry-run"]) == 1
    out, err = capsys.readouterr()
    assert "solution.py passes every test as it is" in err
    assert "1 problems checked, 1 failed" in out


def test_dry_run_and_only(bank, judge, capsys):
    assert folder.main([str(bank), "--dry-run"]) == 0
    out = capsys.readouterr().out
    assert "skip  repos-01-broken-app: no solution.py, test_solution.py, reference.py" in out
    assert "2 tests (1 shown), reference 40 ms / 10000 ms, not written" in out
    assert "2 problems checked, 0 failed" in out

    assert folder.main([str(bank), "--dry-run", "--only", "levels"]) == 0
    out = capsys.readouterr().out
    assert "ok    levels-01-tiny-store" in out and "ok    acme" not in out
    for args in ([str(bank), "--only", "acm"], [str(bank / "Levels")]):  # nothing to load
        with pytest.raises(SystemExit):
            folder.main([*args, "--dry-run"])


def test_one_problem_in_several_directories(bank, judge, capsys):
    copy = {
        **FUNCTION,
        "README.md": FUNCTION["README.md"]
        .replace("Acme (也见于 Hooli, Pied Piper)", "Hooli (也见于 Initech)")
        .replace("Return the running totals", "Add up"),
    }
    write(bank, "Hooli/03_totals", copy)
    write(bank, "Hooli/04_running_total", {**copy, "solution.py": LEVELS["solution.py"]})
    assert folder.main([str(bank), "--dry-run"]) == 0
    out = capsys.readouterr().out
    assert "skip  hooli-03-totals: the same problem as acme-corp-01-running-total" in out
    assert re.search(r"ok    acme-corp-01.*; Acme, Hooli, Pied Piper, Initech; ", out)
    assert "ok    hooli-04-running-total" in out  # another function: another problem
    assert "3 problems checked, 0 failed" in out

    # Asking for the copy brings the one that stands for it.
    assert folder.main([str(bank), "--dry-run", "--only", "hooli-03"]) == 0
    out = capsys.readouterr().out
    assert "ok    acme-corp-01-running-total" in out and "1 problems checked" in out


def test_broken_problem_is_reported_and_not_retired(bank, judge, capsys):
    write(bank, "Acme_Corp/01_running_total", {"README.md": "no title\n"})
    assert folder.main([str(bank), "--dry-run"]) == 1
    out, err = capsys.readouterr()
    assert "acme-corp-01-running-total: README.md needs a title and ## sections" in err
    assert "1 problems checked, 1 failed" in out
    assert folder.main([str(bank), "--dry-run", "--only", "levels"]) == 0  # not asked for


@pytest.mark.skipif(
    not URL.split("?")[0].endswith("_test"), reason="needs TEST_DATABASE_URL (a *_test database)"
)
def test_database_follows_the_folder(bank, judge, capsys):
    def load(*args: str) -> str:
        assert folder.main([str(bank), "--db", URL, *args]) == 0
        return capsys.readouterr().out

    def rows(sql: str) -> list[tuple]:
        return conn.execute(sql).fetchall()

    status = "SELECT slug, status FROM practice.problems WHERE origin = 'imported' ORDER BY slug"
    acme, levels = "acme-corp-01-running-total", "levels-01-tiny-store"
    with psycopg.connect(URL, autocommit=True) as conn:
        conn.execute("DELETE FROM practice.problems WHERE origin = 'imported'")
        try:
            assert load().count(", created") == 2
            assert rows(status) == [(acme, "published"), (levels, "published")]
            assert rows(
                f"""SELECT t.input, t.expected, t.is_sample, u.starter
                    FROM practice.problems p JOIN practice.unit_tests u ON u.problem_id = p.id
                    JOIN practice.test_cases t ON t.problem_id = p.id
                    WHERE p.slug = '{acme}' ORDER BY t.ordinal"""
            ) == [
                ("Test.test_examples", "", True, FUNCTION["solution.py"]),
                ("Test.test_large", "", False, FUNCTION["solution.py"]),
            ]
            names = """SELECT c.company FROM practice.problem_companies c
                       JOIN practice.problems p ON p.id = c.problem_id
                       WHERE p.origin = 'imported' ORDER BY p.slug, c.company"""
            assert rows(names) == [("Acme",), ("Hooli",), ("Pied Piper",), ("Hooli",)]

            # Again after a few changes: the copy follows.
            write(
                bank,
                "Acme_Corp/01_running_total",
                {
                    "README.md": FUNCTION["README.md"].replace(", Pied Piper", ""),
                    "test_solution.py": FUNCTION["test_solution.py"].replace("[-1]", "[2]"),
                },
            )
            out = load()
            assert "tests replaced" in out and "unchanged tests" in out
            assert rows(names) == [("Acme",), ("Hooli",), ("Hooli",)]
            assert rows("SELECT count(*) FROM practice.unit_tests WHERE tests LIKE '%[2]%'") == [
                (1,)
            ]

            # Gone from the folder: retired. Back again: published. --only leaves others alone.
            (bank / "Levels/01_tiny_store").rename(bank / "away")
            assert "retired" not in load("--only", "acme-corp")
            assert f"retired  {levels}" in load()
            assert rows(status) == [(acme, "published"), (levels, "retired")]
            (bank / "away").rename(bank / "Levels/01_tiny_store")
            load()
            assert rows(status) == [(acme, "published"), (levels, "published")]

            # A name the bank already uses for something else is not taken over.
            conn.execute("UPDATE practice.problems SET origin = 'manual' WHERE slug = %s", (acme,))
            assert folder.main([str(bank), "--db", URL]) == 1
            assert "already has a problem of this name (manual)" in capsys.readouterr().err
        finally:
            conn.execute(
                "DELETE FROM practice.problems WHERE origin = 'imported' OR slug = %s", (acme,)
            )
