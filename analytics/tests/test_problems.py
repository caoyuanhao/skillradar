"""Checks the problem bank in data/problems without a database or judge."""

import random
import re
from pathlib import Path

import pytest

from analytics.problems import seed

ROOT = Path(__file__).resolve().parents[2]
MIGRATION = ROOT / "core-api/src/main/resources/db/migration/V7__problem_bank.sql"
TAGS = set(re.findall(r"\('([a-z0-9-]+)',\s+'", MIGRATION.read_text(encoding="utf-8")))
PROBLEMS = sorted(d for d in seed.DEFAULT_DIR.iterdir() if (d / "problem.yaml").exists())


def test_tags_parsed():
    assert len(TAGS) == 26 and "dynamic-programming" in TAGS


@pytest.mark.parametrize("directory", PROBLEMS, ids=lambda d: d.name)
def test_problem_is_complete(directory):
    problem, samples, gen = seed.load_meta(directory, TAGS)
    assert problem.title and problem.tags
    assert "### Input" in problem.statement and "### Output" in problem.statement
    assert "### Constraints" in problem.statement
    assert 100 <= problem.time_limit_ms <= 10_000
    # The reference reproduces the hand-written samples.
    for s in samples:
        assert gen.solve(s["input"]) == s["output"]


@pytest.mark.parametrize("name", ["bracket-depth", "build-order"])
def test_hidden_tests_are_deterministic(name):
    _, _, gen = seed.load_meta(seed.DEFAULT_DIR / name, TAGS)
    a = gen.tests(random.Random(f"skillradar:{name}:v1"))
    b = gen.tests(random.Random(f"skillradar:{name}:v1"))
    assert a == b and len(a) >= 5


def test_unknown_tag_is_rejected(tmp_path):
    src = seed.DEFAULT_DIR / "coin-ways"
    dst = tmp_path / "coin-ways"
    dst.mkdir()
    for f in src.iterdir():
        if f.is_file():
            (dst / f.name).write_bytes(f.read_bytes())
    meta = (dst / "problem.yaml").read_text(encoding="utf-8")
    meta = meta.replace("[dynamic-programming]", "[dp]")
    (dst / "problem.yaml").write_text(meta, encoding="utf-8")
    with pytest.raises(seed.ProblemError, match="unknown tags"):
        seed.load_meta(dst, TAGS)


def test_wrong_sample_is_rejected(tmp_path):
    src = seed.DEFAULT_DIR / "edit-budget"
    dst = tmp_path / "edit-budget"
    dst.mkdir()
    for f in src.iterdir():
        if f.is_file():
            (dst / f.name).write_bytes(f.read_bytes())
    meta = (dst / "problem.yaml").read_text(encoding="utf-8")
    meta = meta.replace('output: "3\\n"', 'output: "4\\n"', 1)
    (dst / "problem.yaml").write_text(meta, encoding="utf-8")
    with pytest.raises(seed.ProblemError, match="sample 1"):
        seed.build(dst, TAGS)


def test_tests_hash_changes_with_content():
    p = seed.Problem("s", "t", "easy", [], "x", 1000, 256, {})
    p.tests = [seed.Test("1", "2", True)]
    h = p.tests_hash
    p.tests[0] = seed.Test("1", "2", False)
    assert p.tests_hash != h


def test_external_list():
    entries = seed.load_external(seed.DEFAULT_DIR / "external.yaml", TAGS)
    assert len(entries) >= 40
    assert {e["slug"] for e in entries} >= {"lc-two-sum", "lc-number-of-islands"}
    assert all(e["url"].startswith("https://leetcode.com/problems/") for e in entries)
    assert all(e["label"].startswith("LeetCode ") for e in entries)
