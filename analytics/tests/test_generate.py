"""The generation pipeline with a canned model, a fake sandbox and a fake
judge: no API calls, no Docker (except the one test marked for it)."""

import copy
import json
import random
import re
import shutil
import subprocess
from pathlib import Path

import pytest
import yaml

from analytics.problems import generate as g
from analytics.problems import sandbox, seed

ROOT = Path(__file__).resolve().parents[2]
MIGRATION = ROOT / "core-api/src/main/resources/db/migration/V7__problem_bank.sql"
TAGS = re.findall(r"\('([a-z0-9-]+)',\s+'", MIGRATION.read_text(encoding="utf-8"))


def manual_bank() -> list[g.Existing]:
    """The hand-written problems only: a fixed input, so these tests don't
    change meaning each time generated problems are published."""
    hand = {d.name for d in seed.DEFAULT_DIR.iterdir() if (d / "problem.yaml").exists()}
    return [x for x in g.bank() if x.slug in hand]


FIXTURE = Path(__file__).parent / "fixtures" / "candidate_ribbon.json"


def candidate(**changes):
    c = json.loads(FIXTURE.read_text(encoding="utf-8"))
    c.update(changes)
    return c


def fake_run(files, *, seed, samples=(), tests=True, small_count=0, **_):
    """Does what the sandbox driver does, in-process. Only for trusted fixture code."""
    gen, brute = {}, {}
    exec(files["gen.py"], gen)
    if "brute.py" in files:
        exec(files["brute.py"], brute)
    res = {"errors": [], "tests": [], "small": [], "samples": []}
    for s in samples:
        res["samples"].append({"output": gen["solve"](s), "error": None})
    if tests:
        for inp in gen["tests"](random.Random(seed)):
            res["tests"].append({"input": inp, "expected": gen["solve"](inp), "error": None})
    for inp in gen["small"](random.Random(seed + ":small"))[:small_count]:
        res["small"].append(
            {"input": inp, "solve": gen["solve"](inp), "solve_error": None,
             "brute": brute["brute"](inp), "brute_error": None}
        )  # fmt: skip
    return res


class FakeJudge:
    """Answers per language; records what it was asked."""

    def __init__(self, cpp=("AC", 40), python=("AC", 100), brute="TLE"):
        self.answers = {"cpp": cpp, "python": python}
        self.brute = brute
        self.calls = []

    def __call__(self, problem, url, language, source, run_all=True):
        self.calls.append((language, run_all, len(problem.tests)))
        if language == "python" and "def brute" in source and "def solve" not in source:
            return {"verdict": self.brute, "timeMillis": 5000, "tests": []}
        verdict, ms = self.answers[language]
        tests = [] if verdict == "AC" else [{"id": 3, "verdict": verdict, "stderr": "boom"}]
        return {"verdict": verdict, "timeMillis": ms, "tests": tests}


@pytest.fixture
def pipe(tmp_path):
    def make(drafts, reviews=None, judge=None, run=fake_run, **kw):
        model = g.CannedModel(drafts, reviews)
        p = g.Pipeline(
            model, TAGS, manual_bank(), "http://judge", "canned", run=run,
            judge=judge or FakeJudge(), out_dir=tmp_path / "generated", **kw,
        )  # fmt: skip
        return p, model

    return make


def log(tmp_path):
    lines = (tmp_path / "generated" / "runs.jsonl").read_text(encoding="utf-8").splitlines()
    return [json.loads(x) for x in lines]


def test_accepted_problem_is_written_as_a_draft(pipe, tmp_path):
    p, _ = pipe([candidate()])
    out = p.generate(g.Request("arrays-hashing", "easy"))
    assert out.accepted and out.attempts == 1
    d = tmp_path / "generated" / "ribbon-gap-pairs"
    assert sorted(f.name for f in d.iterdir()) == [
        "brute.py", "gen.py", "problem.yaml", "solution.cpp", "statement.md",
    ]  # fmt: skip
    meta = yaml.safe_load((d / "problem.yaml").read_text(encoding="utf-8"))
    assert meta["origin"] == "generated" and meta["reviewed"] is False
    assert meta["generation"]["prompt_version"] == g.PROMPT_VERSION
    assert meta["samples"][0] == candidate()["samples"][0]
    # seed reads it without importing the model-written gen.py
    problem, samples, gen = seed.load_meta(d, set(TAGS))
    assert gen is None and problem.origin == "generated" and not problem.published
    [entry] = log(tmp_path)
    assert entry["stage"] == "accepted" and entry["timing"]["brute"] == "TLE"
    assert entry["tests"] == 2 + 10  # samples + hidden


def test_judge_gets_samples_and_hidden_tests_and_stops_brute_early(pipe):
    judge = FakeJudge()
    p, _ = pipe([candidate()], judge=judge)
    p.generate(g.Request("arrays-hashing", "easy"))
    assert [(lang, run_all) for lang, run_all, _ in judge.calls] == [
        ("cpp", True), ("python", True), ("python", False),
    ]  # fmt: skip
    assert {n for _, _, n in judge.calls} == {12}


def test_failure_is_fed_back_and_the_retry_is_accepted(pipe, tmp_path):
    wrong = candidate(samples=[{"input": "5 2\n1 3 5 3 7\n", "output": "4\n"}])
    p, model = pipe([wrong, candidate()])
    out = p.generate(g.Request("arrays-hashing", "easy"))
    assert out.accepted and out.attempts == 2
    retry = model.calls[1]
    assert [m["role"] for m in retry] == ["user", "assistant", "user"]
    assert "stress check" in retry[2]["content"] and "prints '5\\n'" in retry[2]["content"]
    stages = [e["stage"] for e in log(tmp_path)]
    assert stages == ["stress", "accepted"]
    assert len({e["request_id"] for e in log(tmp_path)}) == 1


def test_gives_up_after_the_attempt_limit(pipe, tmp_path):
    bad = candidate(statement="no sections here")
    p, _ = pipe([bad, bad, bad], attempts=3)
    out = p.generate(g.Request("arrays-hashing", "easy"))
    assert out.accepted is None and out.attempts == 3
    assert not (tmp_path / "generated" / "ribbon-gap-pairs").exists()
    assert [e["stage"] for e in log(tmp_path)] == ["structure"] * 3


def test_unusable_reply_is_not_kept_in_the_conversation(pipe):
    p, model = pipe([candidate()])
    refusal = g.Reply([], None, "stop_reason refusal", g.Usage("claude-opus-5-5", 100, 10))
    real = model.draft
    replies = iter([refusal])

    def draft(system, messages, schema):
        try:
            model.calls.append(copy.deepcopy(messages))
            return next(replies)
        except StopIteration:
            model.calls.pop()
            return real(system, messages, schema)

    model.draft = draft
    out = p.generate(g.Request("arrays-hashing", "easy"))
    assert out.accepted and out.attempts == 2
    assert len(model.calls[1]) == 1  # retried from the request alone
    assert out.log[0]["stage"] == "draft" and out.log[0]["cost_usd"] > 0


@pytest.mark.parametrize(
    ("changes", "message"),
    [
        ({"slug": "pair-sum-count"}, "already used"),
        ({"slug": "Bad Slug"}, "slug must be"),
        ({"slug": "lc-two-sum"}, "slug must be"),
        ({"title": "Matching Crate Pairs"}, "already used"),
        ({"tags": ["dp"]}, "tags"),
        ({"tags": []}, "tags"),
        ({"time_limit_ms": 50}, "time_limit_ms"),
        ({"memory_limit_mb": 4096}, "memory_limit_mb"),
        ({"checker_mode": "float", "float_epsilon": 0}, "float_epsilon"),
        ({"samples": []}, "samples"),
        ({"samples": [{"input": "1 0\n5", "output": "0\n"}]}, "newline"),
        ({"brute_py": "def slow(inp):\n    return ''\n"}, "brute"),
    ],
)
def test_structure_errors(changes, message):
    with pytest.raises(g.Failed) as e:
        g.check_structure(candidate(**changes), set(TAGS), manual_bank())
    assert e.value.stage == "structure"
    assert any(message in x for x in e.value.errors), e.value.errors


def test_sections_must_be_in_order():
    st = candidate()["statement"].replace("### Input", "### Tmp").replace("### Output", "### Input")
    st = st.replace("### Tmp", "### Output")
    with pytest.raises(g.Failed, match="in that order"):
        g.check_structure(candidate(statement=st), set(TAGS), manual_bank())


def test_rewording_of_a_bank_problem_is_rejected():
    text = (seed.DEFAULT_DIR / "pair-sum-count" / "statement.md").read_text(encoding="utf-8")
    c = candidate(statement=text.replace("loading robot", "forklift"))
    with pytest.raises(g.Failed) as e:
        g.check_similarity(c, manual_bank())
    assert e.value.stage == "similarity" and "Matching Crate Pairs" in e.value.errors[0]


def test_bank_statements_are_far_apart():
    """The similarity limit sits well above any pair of hand-written problems."""
    ex = manual_bank()
    worst = max(g.similarity(a.statement, b.statement) for a in ex for b in ex if a is not b)
    assert worst < g.SIMILARITY_LIMIT / 2
    assert g.check_similarity(candidate(), ex) < g.SIMILARITY_LIMIT


def test_stress_finds_disagreement_with_brute():
    c = candidate(brute_py=candidate()["brute_py"].replace("== k", "== k + 1"))
    with pytest.raises(g.Failed) as e:
        g.check_stress(c, fake_run)
    assert e.value.stage == "stress"
    assert "brute() ->" in e.value.errors[0]
    assert any("small inputs disagree" in x for x in e.value.errors)


def test_stress_rejects_oversized_tests():
    def big(files, **kw):
        res = fake_run(files, **kw)
        res["tests"].append({"input": "1 0\n" + "7 " * 6_000_000, "expected": "0\n", "error": None})
        return res

    with pytest.raises(g.Failed) as e:
        g.check_stress(candidate(), big)
    assert "limit is 10 MB" in e.value.errors[0]


def test_seed_rejects_oversized_generated_problem(tmp_path, monkeypatch):
    d = _generated_copy(tmp_path, True)

    def big(files, **kw):
        res = fake_run(files, **kw)
        res["tests"][0]["input"] = "x" * (seed.MAX_TEST_BYTES + 1)
        return res

    monkeypatch.setattr(sandbox, "run", big)
    with pytest.raises(seed.ProblemError, match="over the 10 MB limit"):
        seed.build(d, set(TAGS))


def test_prompt_states_the_data_budget():
    assert g.PROMPT_VERSION == "gen-v3"
    assert "under 8 MB" in g.SYSTEM and "over 10 MB is rejected" in g.SYSTEM


def test_stress_reports_sandbox_errors():
    def broken(files, **kw):
        raise sandbox.SandboxError("generation took over 600 s")

    with pytest.raises(g.Failed, match="600 s"):
        g.check_stress(candidate(), broken)

    def gen_error(files, **kw):
        return {"errors": ["gen.py does not load: SyntaxError"], "tests": [], "small": [],
                "samples": [{"output": None, "error": "x"} for _ in kw["samples"]]}  # fmt: skip

    with pytest.raises(g.Failed) as e:
        g.check_stress(candidate(), gen_error)
    assert e.value.errors[0].startswith("gen.py does not load")


@pytest.mark.parametrize(
    ("judge", "message"),
    [
        (FakeJudge(brute="AC"), "do not separate"),
        (FakeJudge(brute="WA"), "disagrees with solve"),
        (FakeJudge(cpp=("AC", 600)), "over half its 1000 ms"),
        (FakeJudge(python=("AC", 2600)), "over half its 5000 ms"),
        (FakeJudge(cpp=("WA", 10)), "test id 3"),
    ],
)
def test_judge_stage(judge, message):
    tests = g.check_stress(candidate(), fake_run)
    with pytest.raises(g.Failed) as e:
        g.check_judge(candidate(), tests, "http://judge", judge)
    assert e.value.stage == "judge" and message in e.value.errors[0], e.value.errors


class FlakyJudge(FakeJudge):
    """Fails the first `bad` calls the way an overloaded judge does."""

    def __init__(self, bad, how="timeout", **kw):
        super().__init__(**kw)
        self.bad, self.how = bad, how

    def __call__(self, problem, url, language, source, run_all=True):
        if self.bad > 0:
            self.bad -= 1
            self.calls.append(("flaky", run_all, 0))
            if self.how == "down":
                raise seed.ProblemError("judge unreachable at http://judge: refused")
            if self.how == "se":
                return {"verdict": "SE", "message": "docker: context deadline exceeded",
                        "timeMillis": 0, "tests": None}  # fmt: skip
            return {"verdict": "CE", "compileOutput": "compilation timed out", "timeMillis": 0,
                    "tests": None}  # fmt: skip
        return super().__call__(problem, url, language, source, run_all)


@pytest.fixture
def no_backoff(monkeypatch):
    monkeypatch.setattr(g, "JUDGE_BACKOFF_SECONDS", 0)


@pytest.mark.parametrize("how", ["timeout", "se", "down"])
def test_judge_side_failures_are_retried(no_backoff, how):
    tests = g.check_stress(candidate(), fake_run)
    judge = FlakyJudge(2, how)
    timing = g.check_judge(candidate(), tests, "http://judge", judge)
    assert timing["brute"] == "TLE"
    assert [c[0] for c in judge.calls] == ["flaky", "flaky", "cpp", "python", "python"]


def test_real_compile_errors_are_not_retried(no_backoff):
    tests = g.check_stress(candidate(), fake_run)

    class Broken(FakeJudge):
        def __call__(self, problem, url, language, source, run_all=True):
            self.calls.append((language, run_all, 0))
            return {"verdict": "CE", "compileOutput": "error: 'x' was not declared",
                    "timeMillis": 0, "tests": None}  # fmt: skip

    judge = Broken()
    with pytest.raises(g.Failed) as e:
        g.check_judge(candidate(), tests, "http://judge", judge)
    assert e.value.stage == "judge" and "not declared" in e.value.errors[0]
    assert len(judge.calls) == 1


def test_persistent_judge_failure_stops_without_blaming_the_model(pipe, tmp_path, no_backoff):
    p, model = pipe([candidate(), candidate()], judge=FlakyJudge(99))
    out = p.generate(g.Request("arrays-hashing", "easy"))
    assert out.accepted is None and out.attempts == 1
    assert len(model.calls) == 1  # no second, paid draft
    [entry] = log(tmp_path)
    assert entry["stage"] == "infra" and "3 times" in entry["errors"][0]


def test_brute_memory_or_crash_counts_as_rejected():
    tests = g.check_stress(candidate(), fake_run)
    for verdict in ("MLE", "RE"):
        timing = g.check_judge(candidate(), tests, "http://judge", FakeJudge(brute=verdict))
        assert timing["brute"] == verdict


def test_review_can_send_the_problem_back(pipe, tmp_path):
    issues = ["Ties are possible but the statement does not say which answer to print."]
    p, model = pipe([candidate(), candidate()], [{"verdict": "revise", "issues": issues}])
    out = p.generate(g.Request("arrays-hashing", "easy"))
    assert out.attempts == 2 and out.accepted
    assert issues[0] in model.calls[1][2]["content"]
    assert [e["stage"] for e in log(tmp_path)] == ["review", "accepted"]


def test_accepted_problem_joins_the_bank_for_the_next_request(pipe):
    p, _ = pipe([candidate(), candidate()], attempts=1)
    assert p.generate(g.Request("arrays-hashing", "easy")).accepted
    out = p.generate(g.Request("arrays-hashing", "easy"))
    assert out.accepted is None and out.log[0]["stage"] == "structure"


CATALOG = g.Catalog.load()


def test_catalog_covers_every_tag_and_the_bank():
    assert set(CATALOG.techniques) == set(TAGS)
    for tag, names in CATALOG.techniques.items():
        assert len(names) >= 3, tag
        for name, (difficulty, description) in names.items():
            assert difficulty in seed.DIFFICULTIES and description, (tag, name)
            assert g.SLUG.match(name), name
    assert len(CATALOG.settings) == len(set(CATALOG.settings)) >= 20
    for x in g.bank():
        tag, _, name = x.technique.partition("/")
        assert name in CATALOG.techniques[tag], x.slug
        assert x.idea and x.on_topic([tag]), x.slug


def test_resolve_picks_the_least_used_technique_and_setting():
    ex = manual_bank()
    q = g.resolve(g.Request("arrays-hashing"), CATALOG, ex)
    assert q.technique != "pair-counting"  # already in the bank (pair-sum-count)
    assert q.difficulty == CATALOG.techniques["arrays-hashing"][q.technique][0]
    assert q.setting == CATALOG.settings[0]
    # a requested difficulty prefers a technique of that difficulty
    assert g.resolve(g.Request("arrays-hashing", "medium"), CATALOG, ex).technique == (
        "frequency-signature"
    )
    named = g.resolve(g.Request("graphs", "hard", "bipartite-check"), CATALOG, ex)
    assert (named.technique, named.difficulty) == ("bipartite-check", "hard")
    with pytest.raises(ValueError, match="unknown technique"):
        g.resolve(g.Request("graphs", None, "no-such-thing"), CATALOG, ex)


def test_settings_rotate():
    ex = [g.Existing("a", "A", "", ["heap"], "heap/k-smallest", "x", CATALOG.settings[0])]
    assert g.resolve(g.Request("heap"), CATALOG, ex).setting == CATALOG.settings[1]


def test_auto_plan_fills_gaps_first():
    ex = manual_bank()
    plan = g.auto_plan(10, CATALOG, ex, TAGS)
    assert len(plan) == 10 and len({(q.tag, q.technique) for q in plan}) == 10
    used = {x.technique for x in ex}
    assert all(f"{q.tag}/{q.technique}" not in used for q in plan)
    bank_tags = {t for x in ex for t in x.tags}
    assert all(q.tag not in bank_tags for q in plan[:5])  # untouched topics come first
    assert len({q.tag for q in plan}) == 10


def test_request_text_names_technique_setting_and_ideas_to_avoid():
    q = g.resolve(g.Request("arrays-hashing", None, "frequency-signature"), CATALOG, manual_bank())
    text = g.request_text(q, manual_bank(), TAGS, CATALOG)
    assert "medium problem whose main topic is arrays-hashing" in text
    assert "frequency-signature: group or match items by a canonical key" in text
    assert f"Story setting: {CATALOG.settings[0]}." in text
    assert "Matching Crate Pairs: Count pairs summing to K" in text  # same topic: avoid
    assert "Ledger Range Totals: Prefix sums" in text  # tagged arrays-hashing too
    assert "Warehouse Escape Route: BFS" not in text  # other topic: titles only
    assert "Warehouse Escape Route (grid-escape)" in text
    assert g.Request.parse("heap") == g.Request("heap", None, None)
    assert g.Request.parse("heap:hard:k-smallest") == g.Request("heap", "hard", "k-smallest")


def test_review_sees_bank_problems_on_the_same_topics(pipe):
    p, model = pipe([candidate()])
    seen = []
    real = model.review
    model.review = lambda text: (seen.append(text), real(text))[1]
    assert p.generate(g.Request("arrays-hashing", "easy")).accepted
    [text] = seen
    assert "<bank_problems_on_the_same_topics>" in text
    assert "Matching Crate Pairs: Count pairs" in text
    assert "Warehouse Escape Route" not in text


def test_requested_topic_must_be_tagged(pipe, tmp_path):
    p, _ = pipe([candidate()], attempts=1)
    out = p.generate(g.Request("heap", "easy", "k-smallest"))
    assert out.accepted is None
    assert "requested topic heap" in log(tmp_path)[0]["errors"][0]


def test_written_problem_records_technique_and_setting(pipe, tmp_path):
    p, _ = pipe([candidate()])
    out = p.generate(g.Request("arrays-hashing", None, "longest-consecutive"))
    meta = yaml.safe_load(
        (tmp_path / "generated" / "ribbon-gap-pairs" / "problem.yaml").read_text("utf-8")
    )
    assert meta["technique"] == "arrays-hashing/longest-consecutive"
    assert meta["generation"]["setting"] == out.request.setting == CATALOG.settings[0]
    assert log(tmp_path)[0]["request"]["technique"] == "longest-consecutive"
    back = g.bank(seed.DEFAULT_DIR, tmp_path / "generated")[-1]
    assert (back.technique, back.setting) == (meta["technique"], meta["generation"]["setting"])
    assert back.idea == candidate()["intended_solution"]
    # the next request on the topic sees it and picks another setting
    nxt = g.resolve(g.Request("arrays-hashing"), CATALOG, p.existing)
    assert nxt.setting == CATALOG.settings[1]
    assert nxt.technique not in ("pair-counting", "longest-consecutive")


def test_schema_closes_tags_and_requires_every_field():
    s = g.draft_schema(TAGS)
    assert s["properties"]["tags"]["items"]["enum"] == TAGS
    assert set(s["required"]) == set(s["properties"])
    assert set(candidate()) == set(s["properties"])


@pytest.mark.parametrize(
    ("a", "b", "chk", "ok"),
    [
        ("1 2\n", "1  2", {"mode": "tokens"}, True),
        ("1 2\n", "1\n2\n", {"mode": "lines"}, False),
        ("a  \nb\n\n", "a\nb\n", {"mode": "lines"}, True),
        ("x\n", "x", {"mode": "exact"}, False),
        ("0.3333333\n", "0.3333334\n", {"mode": "float", "epsilon": 1e-6}, True),
        ("0.33\n", "0.34\n", {"mode": "float", "epsilon": 1e-6}, False),
        ("abc\n", "abd\n", {"mode": "float", "epsilon": 1e-6}, False),
    ],
)
def test_same(a, b, chk, ok):
    assert g.same(a, b, chk) is ok


def test_usage_cost_uses_the_model_that_answered():
    assert g.Usage("claude-opus-5-5", 1_000_000, 100_000).cost_usd == pytest.approx(6.0)
    assert g.Usage("claude-sonnet-5-5", 1_000_000, 0).cost_usd == pytest.approx(2.0)


def test_report(tmp_path):
    rows = [
        ("a", 1, "gen-v1", "accepted", 0.4),
        ("b", 1, "gen-v1", "stress", 0.4),
        ("b", 2, "gen-v1", "accepted", 0.5),
        ("c", 1, "gen-v1", "judge", 0.3),
        ("c", 2, "gen-v1", "judge", 0.3),
        ("d", 1, "gen-v2", "accepted", 0.2),
    ]
    path = tmp_path / "runs.jsonl"
    path.write_text(
        "".join(
            json.dumps({"request_id": r, "attempt": a, "prompt_version": v, "stage": s,
                        "cost_usd": c}) + "\n"
            for r, a, v, s, c in rows
        ),
        encoding="utf-8",
    )  # fmt: skip
    rep = g.report(path)
    v1 = rep["gen-v1"]
    assert v1["requests"] == 3
    assert v1["first_pass_rate"] == pytest.approx(1 / 3)
    assert v1["final_pass_rate"] == pytest.approx(2 / 3)
    assert v1["mean_attempts_when_accepted"] == 1.5
    assert v1["cost_usd"] == 1.9 and v1["cost_per_accepted_usd"] == 0.95
    assert v1["failures_by_stage"] == {"judge": 2, "stress": 1}
    assert rep["gen-v2"]["final_pass_rate"] == 1.0
    assert g.report(tmp_path / "missing.jsonl") == {}


def test_report_does_not_blame_the_model_for_the_judge(tmp_path):
    def row(r, a, stage, errors=()):
        return {"request_id": r, "attempt": a, "prompt_version": "v", "stage": stage,
                "errors": list(errors), "cost_usd": 0.1}  # fmt: skip

    rows = [
        row("a", 1, "judge", ["solution.cpp got CE (compilation timed out)"]),  # old-style log
        row("a", 2, "accepted"),
        row("b", 1, "infra", ["judge failed 3 times"]),  # stopped before any verdict
        row("c", 1, "judge", ["solution.cpp got WA"]),
        row("c", 2, "accepted"),
    ]
    path = tmp_path / "runs.jsonl"
    path.write_text("".join(json.dumps(r) + "\n" for r in rows), encoding="utf-8")
    v = g.report(path)["v"]
    assert v["requests"] == 2 and v["stopped_by_infra"] == 1
    assert v["first_pass_rate"] == 0.5  # a passed on its first real attempt
    assert v["mean_attempts_when_accepted"] == 1.5
    assert v["failures_by_stage"] == {"infra": 2, "judge": 1}
    assert v["cost_usd"] == 0.5


# ------------------------------------------------------------ seed integration


def _generated_copy(tmp_path, reviewed):
    p, _ = g.Pipeline(
        g.CannedModel([candidate()]), TAGS, manual_bank(), "http://judge", "canned",
        run=fake_run, judge=FakeJudge(), out_dir=tmp_path / "generated",
    ), None  # fmt: skip
    p.generate(g.Request("arrays-hashing", "easy"))
    d = tmp_path / "generated" / "ribbon-gap-pairs"
    if reviewed:
        meta = (d / "problem.yaml").read_text(encoding="utf-8")
        (d / "problem.yaml").write_text(meta.replace("reviewed: false", "reviewed: true"), "utf-8")
    return d


@pytest.mark.parametrize("reviewed", [False, True])
def test_seed_builds_generated_problems_in_the_sandbox(tmp_path, monkeypatch, reviewed):
    d = _generated_copy(tmp_path, reviewed)
    calls = []

    def run(files, **kw):
        calls.append(sorted(files))
        return fake_run(files, **kw)

    monkeypatch.setattr(sandbox, "run", run)
    p = seed.build(d, set(TAGS))
    assert calls == [["gen.py"]]  # brute.py is not needed to seed
    assert p.published is reviewed and p.origin == "generated"
    assert [t.sample for t in p.tests] == [True, True] + [False] * 10
    # same seed as at generation time, so the published tests are the judged ones
    gen = {}
    exec((d / "gen.py").read_text(encoding="utf-8"), gen)
    assert p.tests[2].input == gen["tests"](random.Random(seed.seed_for(p.slug)))[0]


def test_seed_reports_sandbox_errors_for_generated(tmp_path, monkeypatch):
    d = _generated_copy(tmp_path, False)
    monkeypatch.setattr(
        sandbox, "run", lambda files, **kw: (_ for _ in ()).throw(sandbox.SandboxError("no docker"))
    )
    with pytest.raises(seed.ProblemError, match="no docker"):
        seed.build(d, set(TAGS))


def test_problem_dirs_include_generated(tmp_path):
    for name in ("b-manual", "generated/a-gen"):
        (tmp_path / name).mkdir(parents=True)
        (tmp_path / name / "problem.yaml").write_text("{}", encoding="utf-8")
    assert [d.name for d in seed.problem_dirs(tmp_path)] == ["b-manual", "a-gen"]


def test_unknown_origin_is_rejected(tmp_path):
    src = seed.DEFAULT_DIR / "coin-ways"
    dst = tmp_path / "coin-ways"
    shutil.copytree(src, dst)
    meta = (dst / "problem.yaml").read_text(encoding="utf-8") + "origin: scraped\n"
    (dst / "problem.yaml").write_text(meta, encoding="utf-8")
    with pytest.raises(seed.ProblemError, match="origin"):
        seed.load_meta(dst, set(TAGS))


# ------------------------------------------------------------ real sandbox


def _have_sandbox() -> bool:
    try:
        r = subprocess.run(
            ["docker", "image", "inspect", sandbox.IMAGE], capture_output=True, timeout=20
        )
    except (OSError, subprocess.TimeoutExpired):
        return False
    return r.returncode == 0


@pytest.mark.skipif(not _have_sandbox(), reason="needs Docker and the judge sandbox image")
def test_real_sandbox_stress_and_isolation():
    tests = g.check_stress(candidate(), sandbox.run)
    assert len(tests) == 12 and tests[0].expected == "5\n"
    probe = """
import os, socket
def tests(rng):
    try:
        socket.create_connection(("1.1.1.1", 53), timeout=2)
        net = "net"
    except OSError:
        net = "no net"
    try:
        open("/etc/x", "w")
        fs = "rw"
    except OSError:
        fs = "ro"
    return [f"{net} {fs} uid={os.getuid()}"]
def solve(inp):
    print("noise on stdout must not break the result")
    return inp
"""
    res = sandbox.run({"gen.py": probe}, seed="s")
    assert res["errors"] == []
    assert res["tests"][0]["expected"] == "no net ro uid=65534"
