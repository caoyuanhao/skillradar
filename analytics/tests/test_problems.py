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


# ---------------------------------------------------------------- verify (fake judge)


class FakeJudge:
    """A local HTTP server standing in for judge POST /v1/run."""

    def __init__(self, answer):
        import http.server
        import json
        import threading

        self.requests = []
        outer = self

        class Handler(http.server.BaseHTTPRequestHandler):
            def do_POST(self):
                body = json.loads(self.rfile.read(int(self.headers["Content-Length"])))
                outer.requests.append(body)
                status, payload = answer(body)
                data = json.dumps(payload).encode()
                self.send_response(status)
                self.send_header("Content-Type", "application/json")
                self.send_header("Content-Length", str(len(data)))
                self.end_headers()
                self.wfile.write(data)

            def log_message(self, *args):
                pass

        self.server = http.server.ThreadingHTTPServer(("127.0.0.1", 0), Handler)
        threading.Thread(target=self.server.serve_forever, daemon=True).start()
        self.url = f"http://127.0.0.1:{self.server.server_port}"

    def close(self):
        self.server.shutdown()


def _problem():
    return seed.build(seed.DEFAULT_DIR / "pair-sum-count", TAGS)


def _ac(ms):
    return 200, {"verdict": "AC", "timeMillis": ms, "tests": []}


@pytest.fixture
def judge():
    servers = []

    def make(answer):
        servers.append(FakeJudge(answer))
        return servers[-1]

    yield make
    for s in servers:
        s.close()


def test_verify_judges_cpp_then_python_reference(judge):
    j = judge(lambda b: _ac(100 if b["language"] == "cpp" else 900))
    p = _problem()
    res = seed.verify(p, j.url)
    assert [r["language"] for r in j.requests] == ["cpp", "python"]
    assert res["python"]["timeMillis"] == 900
    cpp, py = j.requests
    # every test, all of them run, with the problem's limits and checker
    assert len(cpp["tests"]) == len(p.tests) and cpp["runAll"] is True
    assert cpp["timeLimitMillis"] == p.time_limit_ms and cpp["checker"] == p.checker
    # the Python submission is gen.py plus a stdin/stdout wrapper
    assert "def solve(" in py["source"]
    assert "sys.stdout.write(solve(sys.stdin.read()))" in py["source"]


def test_python_reference_runs_as_a_program():
    """The wrapped gen.py, run as a real process, answers a sample correctly."""
    import subprocess
    import sys

    src = seed.python_reference(seed.DEFAULT_DIR / "pair-sum-count")
    out = subprocess.run(
        [sys.executable, "-I", "-c", src],
        input="5 6\n1 5 3 3 2\n",
        capture_output=True,
        text=True,
        timeout=30,
        check=True,
    )
    assert out.stdout == "2\n"


def test_verify_rejects_wrong_reference(judge):
    j = judge(
        lambda b: (
            200,
            {
                "verdict": "WA",
                "timeMillis": 5,
                "tests": [{"id": 3, "verdict": "WA", "reason": "token 1 differs"}],
            },
        )
    )
    with pytest.raises(seed.ProblemError, match="reference solution got WA.*token 1 differs"):
        seed.verify(_problem(), j.url)
    assert len(j.requests) == 1  # no point judging Python after C++ failed


def test_verify_rejects_compile_error_with_output(judge):
    j = judge(
        lambda b: (
            200,
            {
                "verdict": "CE",
                "timeMillis": 0,
                "tests": [],
                "compileOutput": "main.cpp:1: error: expected ';'",
            },
        )
    )
    with pytest.raises(seed.ProblemError, match="expected ';'"):
        seed.verify(_problem(), j.url)


def test_verify_rejects_slow_reference(judge):
    p = _problem()
    j = judge(lambda b: _ac(p.time_limit_ms // 2 + 1))
    with pytest.raises(seed.ProblemError, match="over half"):
        seed.verify(p, j.url)


def test_verify_rejects_slow_python_reference(judge):
    p = _problem()
    py_limit = p.time_limit_ms * seed.PYTHON_FACTOR
    j = judge(lambda b: _ac(10 if b["language"] == "cpp" else py_limit // 2 + 1))
    with pytest.raises(seed.ProblemError, match=r"Python reference \(gen.solve\) needs"):
        seed.verify(p, j.url)


def test_verify_python_tle(judge):
    j = judge(
        lambda b: (
            _ac(10)
            if b["language"] == "cpp"
            else (
                200,
                {"verdict": "TLE", "timeMillis": 5000, "tests": [{"id": 9, "verdict": "TLE"}]},
            )
        )
    )
    with pytest.raises(seed.ProblemError, match="Python reference.*TLE"):
        seed.verify(_problem(), j.url)


def test_verify_reports_judge_http_errors(judge):
    j = judge(lambda b: (400, {"error": "unknown checker mode"}))
    with pytest.raises(seed.ProblemError, match="judge said 400.*unknown checker mode"):
        seed.verify(_problem(), j.url)


def test_verify_reports_unreachable_judge():
    with pytest.raises(seed.ProblemError, match="judge unreachable"):
        seed.verify(_problem(), "http://127.0.0.1:9")


def test_main_skip_verify_needs_no_judge(monkeypatch):
    """--skip-verify never contacts the judge (fails fast if it tried)."""
    monkeypatch.setattr(seed, "verify", lambda *a: pytest.fail("verify called"))
    monkeypatch.setattr(seed, "upsert", lambda conn, p: "unchanged tests")

    class Conn:
        def execute(self, sql):
            return [(t,) for t in TAGS]

        def commit(self):
            pass

        def rollback(self):
            pass

        def __enter__(self):
            return self

        def __exit__(self, *a):
            return False

    monkeypatch.setattr(seed.psycopg, "connect", lambda db: Conn())
    assert seed.main(["--skip-verify", "--only", "coin-ways"]) == 0


def test_verify_handles_compile_error_without_test_list(judge):
    url = judge(lambda b: (200, {"verdict": "CE", "timeMillis": 0, "tests": None,
                                 "compileOutput": "timed out"}))  # fmt: skip
    with pytest.raises(seed.ProblemError, match="CE: timed out"):
        seed.verify(_problem(), url.url)
