"""Problem generation pipeline (DESIGN 6e): a model writes a complete problem,
then automated checks decide whether it is publishable.

    uv run python -m analytics.problems.generate run --auto 10
    uv run python -m analytics.problems.generate run --topic graphs[:medium[:dijkstra]] [...]
    uv run python -m analytics.problems.generate run --offline candidate.json
    uv run python -m analytics.problems.generate report

A request is a tag plus a core technique and a story setting from
data/problems/techniques.yaml; unless named, the technique and setting the
bank has least of are chosen (--auto N picks N techniques across the
thinnest tags). The prompt lists the ideas of bank problems on the same
topic to avoid, and the reviewer gets the same list. Each request goes
through:

  1. draft      one model call returns the whole problem as JSON: statement,
                limits, samples, gen.py (tests/solve/small), brute.py and an
                independent solution.cpp
  2. structure  fields, sections, tags, limits, unique slug and title
  3. similarity word-shingle overlap with every statement in the bank
  4. stress     in a throw-away container: samples reproduce, tests() and
                small() run, and solve() agrees with brute() on 200 small inputs
  5. judge      in the real judge: solution.cpp is accepted within half the
                limit, gen.solve as a Python program within half the Python
                limit, and brute force is rejected (the tests separate them)
  6. review     a second model call looks for ambiguity in the statement

A failure goes back to the model with the errors (same conversation, so it
fixes rather than starts over), at most --attempts times. An accepted problem
is written to data/problems/generated/<slug>/ as a draft (reviewed: false);
`seed` builds its tests in the sandbox and publishes it after a person sets
reviewed: true. Every attempt is logged to generated/runs.jsonl (stage,
errors, tokens, cost) and `report` summarizes pass rates and cost per prompt
version. Model-written code never runs on the host.
"""

from __future__ import annotations

import argparse
import json
import os
import re
import sys
import time
import uuid
from collections import Counter, defaultdict
from collections.abc import Callable
from dataclasses import dataclass, field
from datetime import UTC, datetime
from pathlib import Path
from typing import Any, Protocol

import yaml

from ..skill_discovery.prompt import PRICES
from . import sandbox, seed

# gen-v1: first version. gen-v2: hidden tests capped at 10 MB in total (gen-v1
# problems came out at 17-27 MB because only "a few MB per input" was asked).
# gen-v3: every request names a core technique and a story setting, picked
# from data/problems/techniques.yaml where the bank is thinnest, and lists the
# ideas of bank problems on the same topic to avoid (gen-v2 produced the same
# idea twice per topic: bipartite colouring, fixed-size max window).
PROMPT_VERSION = "gen-v3"
DEFAULT_MODEL = "claude-opus-5-5"
OUT_DIR = seed.DEFAULT_DIR / "generated"
SMALL_CASES = 200
CHECKER_MODES = ["tokens", "lines", "exact", "float"]
SLUG = re.compile(r"^[a-z0-9]+(-[a-z0-9]+){0,5}$")
SECTIONS = ("### Input", "### Output", "### Constraints")
SIMILARITY_LIMIT = 0.30  # max shingle Jaccard against any bank statement

SYSTEM = """You write original competitive-programming problems for an interview-practice site. \
Every problem you write is checked by machines before a person sees it: your reference code is \
run, stress-tested against your brute force, and judged for speed, so it must actually work.

## What to write

One self-contained problem for the requested topic and difficulty:

- Original: an everyday or small-business story of your own, not a retelling of a well-known \
contest or LeetCode problem, and none of the problems listed under "Existing problems".
- Difficulty: easy = one standard idea applied directly; medium = one technique the solver must \
recognise, with a twist or a careful edge case; hard = two ideas combined or one non-obvious \
insight. Interview level, not olympiad level.
- The output must be uniquely determined by the input (no "print any valid answer"); if there \
could be ties, say exactly how to break them.
- statement: Markdown. One or two paragraphs of story that state the task precisely (bold the \
key quantities), then exactly these sections in this order: "### Input", "### Output", \
"### Constraints" (a bullet list with every bound, including value ranges and whether the answer \
can exceed 2^31). Do not put samples in the statement; they are shown separately.
- Input is read from stdin and output written to stdout as plain text, whitespace separated.
- Limits: time_limit_ms is for C++ and should be 1000 unless the intended solution needs more \
(max 3000). memory_limit_mb 256. Size the constraints so the intended solution in C++ uses \
under half the time limit AND solve() in pure Python finishes the largest test within half of \
5x the time limit (Python gets 5x). In practice n up to 2*10^5 for O(n log n).
- Test data budget: all hidden tests together (inputs plus expected outputs) must stay under \
8 MB; anything over 10 MB is rejected. A line of 2*10^5 numbers up to 10^9 is about 2 MB, so use \
at most 3 or 4 tests at the maximum size and make the rest smaller. Estimate the size before \
choosing how many large tests to write.
- checker_mode: "tokens" (default: whitespace-separated tokens must match), "lines", "exact", or \
"float" with float_epsilon (absolute or relative error). float_epsilon is ignored for other modes; \
use 0 there.
- samples: 2 or 3 small hand-checkable cases; output exactly as solve() prints it (ending with \
a newline). Include one edge case.

## Code (Python 3.13 standard library only; C++20 with the standard library only)

gen_py defines three functions and nothing that runs at import time:
- tests(rng) -> list[str]: 10 to 25 hidden test inputs, each a complete stdin text ending with \
a newline. Use only rng (a random.Random) for randomness. Include the smallest cases, tricky \
edge cases, and 3 or 4 cases at the maximum constraints (within the data budget above), \
chosen as worst cases for slow or naive solutions and for 32-bit overflow when the answer \
can be large.
- solve(inp: str) -> str: the intended efficient solution; parses inp and returns the exact \
expected output. Iterative, not recursive, for anything deep.
- small(rng) -> list[str]: at least 200 small random inputs (tiny n and values, plus edge \
cases) that brute force can handle in well under a second each.

brute_py defines brute(inp: str) -> str: the most obviously correct solution you can write \
(exhaustive search or direct simulation), sharing no code or clever ideas with solve(). It must \
be too slow for the large hidden tests.

solution_cpp: a complete C++ program implementing the intended solution independently (fast I/O, \
64-bit integers where needed).

intended_solution: two or three sentences: the key idea and its time complexity.

Everything must agree with the statement exactly: input format, output format, bounds.

## Example of the expected style (abridged)

statement:
A loading robot lifts crates two at a time, and a lift is balanced only when the two crate weights \
add up to exactly **K**.

Given the weights of **n** crates, count the unordered pairs of different crates (i < j) whose \
weights sum to K.

### Input
The first line has n and K. The second line has n integers a1 ... an, the weights.

### Output
One integer: the number of pairs.

### Constraints
- 1 <= n <= 200 000
- -10^9 <= ai <= 10^9, -2*10^9 <= K <= 2*10^9
- The answer can exceed 2^31.

gen_py:
def tests(rng):
    out = []
    def case(n, k, a):
        out.append(f"{n} {k}\\n{' '.join(map(str, a))}\\n")
    case(1, 4, [2])
    case(2, 4, [2, 2])
    n = 200_000
    case(n, 14, [7] * n)    # n(n-1)/2 pairs: needs 64-bit
    a = [rng.randint(-10**9, 10**9) for _ in range(n)]
    case(n, a[0] + a[1], a)
    return out

def solve(inp):
    it = iter(inp.split())
    n, k = int(next(it)), int(next(it))
    seen, count = {}, 0
    for _ in range(n):
        x = int(next(it))
        count += seen.get(k - x, 0)
        seen[x] = seen.get(x, 0) + 1
    return f"{count}\\n"

def small(rng):
    out = []
    for _ in range(200):
        n = rng.randint(1, 8)
        a = [rng.randint(-5, 5) for _ in range(n)]
        out.append(f"{n} {rng.randint(-10, 10)}\\n{' '.join(map(str, a))}\\n")
    return out

brute_py:
def brute(inp):
    nums = list(map(int, inp.split()))
    n, k, a = nums[0], nums[1], nums[2:]
    return f"{sum(1 for i in range(n) for j in range(i + 1, n) if a[i] + a[j] == k)}\\n"
"""

REVIEW_SYSTEM = """You review a programming problem before it is published. Its reference \
solutions have already been tested by machine, so do not check the code. Read the statement and \
samples as a careful solver would and report only real defects:

- the output is not uniquely determined for some valid input (ties, several valid answers) and \
the statement does not say how to choose;
- the input or output format is unclear or contradicts the samples;
- a bound or edge case a solver needs (empty input, n = 1, equal values, answer size) is missing \
or contradicts the samples;
- the story and the formal task disagree;
- the problem is a recognisable copy of a well-known published problem (same story or text);
- it is essentially the same task as one of the bank problems listed with it: the same formal \
task and core idea with only the story changed. A different technique on the same topic is fine.

Ignore style, wording you would phrase differently, and difficulty. verdict "ok" unless at least \
one defect would make a correct solver unsure or wrong; then "revise" with each defect as one \
concrete sentence."""


def draft_schema(tags: list[str]) -> dict:
    s = {"type": "string"}
    return {
        "type": "object",
        "additionalProperties": False,
        "required": [
            "slug", "title", "difficulty", "tags", "statement", "time_limit_ms",
            "memory_limit_mb", "checker_mode", "float_epsilon", "samples",
            "intended_solution", "gen_py", "brute_py", "solution_cpp",
        ],
        "properties": {
            "slug": s,
            "title": s,
            "difficulty": {"type": "string", "enum": sorted(seed.DIFFICULTIES)},
            "tags": {"type": "array", "items": {"type": "string", "enum": tags}},
            "statement": s,
            "time_limit_ms": {"type": "integer"},
            "memory_limit_mb": {"type": "integer"},
            "checker_mode": {"type": "string", "enum": CHECKER_MODES},
            "float_epsilon": {"type": "number"},
            "samples": {
                "type": "array",
                "items": {
                    "type": "object",
                    "additionalProperties": False,
                    "required": ["input", "output"],
                    "properties": {"input": s, "output": s},
                },
            },
            "intended_solution": s,
            "gen_py": s,
            "brute_py": s,
            "solution_cpp": s,
        },
    }  # fmt: skip


REVIEW_SCHEMA = {
    "type": "object",
    "additionalProperties": False,
    "required": ["verdict", "issues"],
    "properties": {
        "verdict": {"type": "string", "enum": ["ok", "revise"]},
        "issues": {"type": "array", "items": {"type": "string"}},
    },
}


# --- model clients --------------------------------------------------------


@dataclass
class Usage:
    model: str
    input_tokens: int = 0
    output_tokens: int = 0

    @property
    def cost_usd(self) -> float:
        pin, pout = PRICES.get(self.model, PRICES[DEFAULT_MODEL])
        return (self.input_tokens * pin + self.output_tokens * pout) / 1_000_000


@dataclass
class Reply:
    content: Any  # the full assistant content, passed back unchanged on retry
    data: dict | None  # parsed JSON, or None if the reply is unusable
    problem: str | None  # why it is unusable (refusal, cut off, bad JSON)
    usage: Usage


class Model(Protocol):
    def draft(self, system: str, messages: list[dict], schema: dict) -> Reply: ...
    def review(self, text: str) -> Reply: ...


class ClaudeModel:
    """Claude via the Anthropic SDK. Server-side fallbacks are on: a refused
    request is retried on another model by the API, and the model that
    answered is what gets billed and logged."""

    def __init__(self, model: str = DEFAULT_MODEL, effort: str = "high", review_effort="low"):
        import anthropic

        self.client = anthropic.Anthropic(max_retries=4)
        self.model, self.effort, self.review_effort = model, effort, review_effort

    def _call(self, system, messages, schema, effort, max_tokens) -> Reply:
        with self.client.beta.messages.stream(
            model=self.model,
            max_tokens=max_tokens,
            system=system,
            messages=messages,
            output_config={"effort": effort, "format": {"type": "json_schema", "schema": schema}},
            betas=["server-side-fallback-2026-07-01"],
            fallbacks="default",
        ) as stream:
            msg = stream.get_final_message()
        usage = Usage(msg.model, msg.usage.input_tokens, msg.usage.output_tokens)
        if msg.stop_reason in ("refusal", "max_tokens"):
            return Reply(msg.content, None, f"stop_reason {msg.stop_reason}", usage)
        text = next((b.text for b in msg.content if b.type == "text"), None)
        try:
            data = json.loads(text) if text else None
        except json.JSONDecodeError as e:
            return Reply(msg.content, None, f"reply is not JSON: {e}", usage)
        return Reply(msg.content, data, None if data else "empty reply", usage)

    def draft(self, system, messages, schema) -> Reply:
        return self._call(system, messages, schema, self.effort, 64_000)

    def review(self, text) -> Reply:
        msgs = [{"role": "user", "content": text}]
        return self._call(REVIEW_SYSTEM, msgs, REVIEW_SCHEMA, self.review_effort, 16_000)


class CannedModel:
    """Replays prepared candidates (for --offline and tests); costs nothing."""

    def __init__(self, drafts: list[dict], reviews: list[dict] | None = None):
        self.drafts, self.reviews = list(drafts), list(reviews or [])
        self.calls: list[list[dict]] = []

    def draft(self, system, messages, schema) -> Reply:
        self.calls.append(list(messages))
        d = self.drafts.pop(0)
        return Reply(json.dumps(d), d, None, Usage("canned"))

    def review(self, text) -> Reply:
        r = self.reviews.pop(0) if self.reviews else {"verdict": "ok", "issues": []}
        return Reply(json.dumps(r), r, None, Usage("canned"))


# --- validation stages ----------------------------------------------------


@dataclass
class Existing:
    slug: str
    title: str
    statement: str
    tags: list[str] = field(default_factory=list)
    technique: str | None = None  # "tag/name" from techniques.yaml
    idea: str | None = None  # one or two sentences: the core idea
    setting: str | None = None

    def on_topic(self, tags: list[str]) -> bool:
        mine = set(self.tags) | ({self.technique.split("/")[0]} if self.technique else set())
        return bool(mine & set(tags))


def bank(root: Path = seed.DEFAULT_DIR, generated: Path | None = None) -> list[Existing]:
    """Every problem a new one must differ from: the bank plus generated ones."""
    dirs = seed.problem_dirs(root)
    if generated is not None and generated.is_dir() and generated != root / "generated":
        dirs += sorted(d for d in generated.iterdir() if (d / "problem.yaml").exists())
    out = []
    for d in dirs:
        meta = yaml.safe_load((d / "problem.yaml").read_text(encoding="utf-8"))
        gen = meta.get("generation") or {}
        out.append(
            Existing(
                d.name,
                meta["title"],
                (d / "statement.md").read_text("utf-8"),
                list(meta.get("tags") or []),
                meta.get("technique"),
                meta.get("idea") or gen.get("intended_solution"),
                gen.get("setting"),
            )
        )
    return out


CATALOG = seed.DEFAULT_DIR / "techniques.yaml"


@dataclass
class Catalog:
    """techniques.yaml: tag -> technique -> (default difficulty, description)."""

    techniques: dict[str, dict[str, tuple[str, str]]]
    settings: list[str]

    @classmethod
    def load(cls, path: Path = CATALOG) -> Catalog:
        doc = yaml.safe_load(path.read_text(encoding="utf-8"))
        techniques = {
            tag: {name: (v[0], v[1]) for name, v in names.items()}
            for tag, names in doc["techniques"].items()
        }
        return cls(techniques, list(doc["settings"]))

    def describe(self, tag: str, name: str) -> str:
        return self.techniques[tag][name][1]


def _uses(existing: list[Existing]) -> tuple[Counter, Counter, Counter]:
    techniques = Counter(x.technique for x in existing if x.technique)
    tags = Counter(t for x in existing for t in x.tags)
    settings = Counter(x.setting for x in existing if x.setting)
    return techniques, tags, settings


def resolve(req: Request, catalog: Catalog, existing: list[Existing]) -> Request:
    """Fills in the technique and setting the bank has least of."""
    tech_uses, _, setting_uses = _uses(existing)
    options = catalog.techniques.get(req.tag)
    if not options:
        raise ValueError(f"no techniques listed for tag {req.tag!r} in {CATALOG.name}")
    technique = req.technique
    if technique is None:
        order = list(options)
        technique = min(
            order,
            key=lambda n: (
                tech_uses[f"{req.tag}/{n}"],
                req.difficulty is not None and options[n][0] != req.difficulty,
                order.index(n),
            ),
        )
    elif technique not in options:
        raise ValueError(f"unknown technique {req.tag}/{technique}; see {CATALOG.name}")
    setting = req.setting
    if setting is None:
        setting = min(catalog.settings, key=lambda x: (setting_uses[x], catalog.settings.index(x)))
    return Request(req.tag, req.difficulty or options[technique][0], technique, setting)


def auto_plan(n: int, catalog: Catalog, existing: list[Existing], tags: list[str]) -> list[Request]:
    """n requests for the techniques the bank lacks, spread over the thinnest tags."""
    tech_uses, tag_uses, _ = _uses(existing)
    tech_uses, tag_uses = Counter(tech_uses), Counter(tag_uses)
    out: list[Request] = []
    for _ in range(n):
        candidates = [
            (
                tech_uses[f"{tag}/{name}"],
                any(q.tag == tag for q in out),
                tag_uses[tag],
                i,
                j,
                tag,
                name,
            )  # fmt: skip
            for i, tag in enumerate(tags)
            for j, name in enumerate(catalog.techniques.get(tag, {}))
            if all((q.tag, q.technique) != (tag, name) for q in out)
        ]
        if not candidates:
            break
        *_, tag, name = min(candidates)
        out.append(Request(tag, catalog.techniques[tag][name][0], name))
        tech_uses[f"{tag}/{name}"] += 1
        tag_uses[tag] += 1
    return out


class Failed(Exception):
    def __init__(self, stage: str, errors: list[str]):
        super().__init__(f"{stage}: {errors[0] if errors else ''}")
        self.stage, self.errors = stage, errors


def check_structure(c: dict, tags: set[str], existing: list[Existing]) -> None:
    e = []
    if not SLUG.match(c["slug"]) or c["slug"].startswith("lc-"):
        e.append("slug must be 1-6 lowercase words joined by '-' (and not start with 'lc-')")
    taken = {x.slug for x in existing}
    titles = {x.title.casefold() for x in existing}
    if c["slug"] in taken:
        e.append(f"slug {c['slug']!r} is already used; pick another")
    if not c["title"].strip() or c["title"].casefold() in titles:
        e.append(f"title {c['title']!r} is empty or already used")
    pos = [c["statement"].find(s) for s in SECTIONS]
    if min(pos) < 0 or pos != sorted(pos):
        e.append("statement must contain ### Input, ### Output and ### Constraints in that order")
    if not c["tags"] or len(c["tags"]) > 3 or set(c["tags"]) - tags:
        e.append("tags: 1 to 3 from the allowed list")
    if not 500 <= c["time_limit_ms"] <= 3000:
        e.append("time_limit_ms must be between 500 and 3000")
    if not 64 <= c["memory_limit_mb"] <= 512:
        e.append("memory_limit_mb must be between 64 and 512")
    if c["checker_mode"] == "float" and not 0 < c["float_epsilon"] <= 1e-3:
        e.append("float checker needs 0 < float_epsilon <= 1e-3")
    if not 1 <= len(c["samples"]) <= 5:
        e.append("give 1 to 5 samples")
    for i, s in enumerate(c["samples"], 1):
        if not s["input"].endswith("\n") or not s["output"].endswith("\n"):
            e.append(f"sample {i}: input and output must end with a newline")
        if len(s["input"]) > 2000:
            e.append(f"sample {i} is too long to check by hand")
    for name in ("gen_py", "brute_py", "solution_cpp"):
        if len(c[name]) > 60_000:
            e.append(f"{name} is too long")
    if not re.search(r"^def brute\(", c["brute_py"], re.M):
        e.append("brute_py must define brute(inp)")
    if e:
        raise Failed("structure", e)


def shingles(text: str, k: int = 3) -> set[tuple[str, ...]]:
    words = re.findall(r"[a-z0-9]+", text.lower())
    return {tuple(words[i : i + k]) for i in range(len(words) - k + 1)}


def similarity(a: str, b: str) -> float:
    sa, sb = shingles(a), shingles(b)
    return len(sa & sb) / len(sa | sb) if sa and sb else 0.0


def check_similarity(c: dict, existing: list[Existing]) -> float:
    """Returns the highest overlap with the bank; fails above the limit."""
    best, who = 0.0, None
    for x in existing:
        s = similarity(c["statement"], x.statement)
        if s > best:
            best, who = s, x
    if best > SIMILARITY_LIMIT:
        raise Failed(
            "similarity",
            [f"statement overlaps {best:.0%} with existing problem {who.title!r}; write a "
             "different problem, not a rewording"],
        )  # fmt: skip
    return best


def checker(c: dict) -> dict:
    if c["checker_mode"] == "float":
        return {"mode": "float", "epsilon": c["float_epsilon"]}
    return {"mode": c["checker_mode"]}


def same(a: str, b: str, chk: dict) -> bool:
    """Close enough to judge/internal/checker for comparing solve and brute."""
    mode = chk.get("mode", "tokens")
    if mode == "exact":
        return a == b
    if mode == "lines":
        la, lb = a.rstrip("\n").split("\n"), b.rstrip("\n").split("\n")
        return [x.rstrip() for x in la] == [x.rstrip() for x in lb]
    ta, tb = a.split(), b.split()
    if mode != "float" or len(ta) != len(tb):
        return ta == tb
    eps = chk.get("epsilon", 1e-6)
    for x, y in zip(ta, tb, strict=True):
        if x == y:
            continue
        try:
            fx, fy = float(x), float(y)
        except ValueError:
            return False
        if abs(fx - fy) > eps * max(1.0, abs(fy)):
            return False
    return True


def _clip(s: str | None, n: int = 300) -> str:
    s = "" if s is None else s
    return s if len(s) <= n else s[:n] + f"... ({len(s)} chars)"


def check_stress(c: dict, run: Callable[..., dict]) -> list[seed.Test]:
    """Runs gen.py and brute.py in the sandbox; returns the tests to judge."""
    files = {"gen.py": c["gen_py"], "brute.py": c["brute_py"]}
    try:
        res = run(
            files,
            seed=seed.seed_for(c["slug"]),
            samples=[s["input"] for s in c["samples"]],
            small_count=SMALL_CASES,
        )
    except sandbox.SandboxError as e:
        raise Failed("stress", [str(e)]) from e
    e = list(res["errors"])
    chk = checker(c)
    for i, (s, got) in enumerate(zip(c["samples"], res["samples"], strict=True), 1):
        if got["error"]:
            e.append(f"solve() fails on sample {i}: {got['error']}")
        elif not same(got["output"], s["output"], chk):
            e.append(f"sample {i}: solve() prints {_clip(got['output'])!r}, sample says "
                     f"{_clip(s['output'])!r}")  # fmt: skip
    tests = [seed.Test(s["input"], s["output"], True) for s in c["samples"]]
    for i, t in enumerate(res["tests"], 1):
        if t["error"]:
            e.append(f"solve() fails on hidden test {i}: {t['error']}")
        tests.append(seed.Test(t["input"], t["expected"] or "", False))
    hidden = len(res["tests"])
    if not res["errors"] and not 5 <= hidden <= 40:
        e.append(f"tests() returned {hidden} inputs; want 10 to 25")
    size = sum(len(t.input) + len(t.expected) for t in tests)
    if size > seed.MAX_TEST_BYTES:
        e.append(
            f"tests total {size / 1e6:.1f} MB (inputs plus expected outputs); the limit is "
            f"{seed.MAX_TEST_BYTES / 1e6:.0f} MB: use fewer or smaller maximum-size tests"
        )
    if not res["errors"] and len(res["small"]) < SMALL_CASES // 2:
        e.append(f"small() returned {len(res['small'])} inputs; want at least {SMALL_CASES}")
    bad = []
    for x in res["small"]:
        if x["solve_error"] or x["brute_error"] or not same(x["solve"], x["brute"], chk):
            bad.append(x)
    for x in bad[:3]:
        e.append(
            f"small input {_clip(x['input'], 200)!r}: solve() -> "
            f"{_clip(x['solve_error'] or x['solve'], 150)!r}, brute() -> "
            f"{_clip(x['brute_error'] or x['brute'], 150)!r}"
        )
    if len(bad) > 3:
        e.append(f"... {len(bad)} of {len(res['small'])} small inputs disagree in total")
    if e:
        raise Failed("stress", e[:10])
    return tests


def as_problem(c: dict, tests: list[seed.Test]) -> seed.Problem:
    return seed.Problem(
        slug=c["slug"],
        title=c["title"],
        difficulty=c["difficulty"],
        tags=c["tags"],
        statement=c["statement"].strip() + "\n",
        time_limit_ms=c["time_limit_ms"],
        memory_limit_mb=c["memory_limit_mb"],
        checker=checker(c),
        tests=tests,
        origin="generated",
        published=False,
    )


def brute_program(brute_py: str) -> str:
    return brute_py + "\n\nimport sys\nsys.stdout.write(brute(sys.stdin.read()))\n"


class Infra(Failed):
    """The judge, not the candidate, failed: not sent back to the model."""

    def __init__(self, errors: list[str]):
        super().__init__("infra", errors)


JUDGE_TRIES = 3
JUDGE_BACKOFF_SECONDS = 15.0


def _infra_problem(res: dict) -> str | None:
    """A verdict caused by the judge environment rather than by the code."""
    detail = res.get("compileOutput") or res.get("message") or ""
    if res["verdict"] == "SE":
        return f"SE: {_clip(detail, 300)}"
    if res["verdict"] == "CE" and "compilation timed out" in detail:
        return "compilation timed out"
    return None


def _judge_reliably(judge, p, url, language, source, run_all=True) -> dict:
    """Retries judge-side failures (unreachable, SE, a compile timeout under
    load) so they are not blamed on the candidate; raises Infra if they persist."""
    last = ""
    for i in range(JUDGE_TRIES):
        try:
            res = judge(p, url, language, source, run_all=run_all)
            last = _infra_problem(res) or ""
            if not last:
                return res
        except seed.ProblemError as e:
            last = str(e)
        if i + 1 < JUDGE_TRIES:
            time.sleep(JUDGE_BACKOFF_SECONDS * (i + 1))
    raise Infra([f"judge failed {JUDGE_TRIES} times running {language}: {last}"])


def check_judge(c: dict, tests: list[seed.Test], judge_url: str, judge=None) -> dict:
    """Times both references in the real judge and makes sure brute force fails."""
    judge = judge or seed._judge
    p = as_problem(c, tests)
    tl = p.time_limit_ms
    timing = {}
    for who, lang, src, limit in (
        ("solution.cpp", "cpp", c["solution_cpp"], tl),
        ("solve() as a Python program", "python", c["gen_py"] + seed.MAIN, tl * seed.PYTHON_FACTOR),
    ):
        res = _judge_reliably(judge, p, judge_url, lang, src)
        if res["verdict"] != "AC":
            failed = [t for t in res.get("tests") or [] if t["verdict"] != "AC"]
            where = f"{len(failed)} failing tests"
            if failed:
                t = failed[0]
                where = (f"first failure: test id {t.get('id')} ({len(c['samples'])} samples come "
                         f"first) {t['verdict']} {_clip(t.get('stderr'), 300)}")  # fmt: skip
            detail = res.get("compileOutput") or res.get("message") or where
            raise Failed("judge", [f"{who} got {res['verdict']} ({_clip(detail, 800)})"])
        if res["timeMillis"] * 2 > limit:
            raise Failed(
                "judge",
                [f"{who} needs {res['timeMillis']} ms, over half its {limit} ms limit; make the "
                 "solution faster or the constraints smaller"],
            )  # fmt: skip
        timing[lang] = res["timeMillis"]
    res = _judge_reliably(judge, p, judge_url, "python", brute_program(c["brute_py"]), False)
    if res["verdict"] == "AC":
        raise Failed(
            "judge",
            ["brute force passes every hidden test, so the tests do not separate it from the "
             "intended solution; add worst-case tests at the maximum constraints"],
        )  # fmt: skip
    if res["verdict"] not in ("TLE", "MLE", "RE"):
        raise Failed(
            "judge",
            [
                f"brute force got {res['verdict']} on the hidden tests: it "
                "disagrees with solve() on large inputs; one of them is wrong"
            ],
        )
    timing["brute"] = res["verdict"]
    return timing


def _ideas(related: list[Existing]) -> str:
    return "\n".join(f"- {x.title}: {x.idea or '(no summary)'}" for x in related) or "- (none)"


def review_text(c: dict, related: list[Existing] = ()) -> str:
    samples = "\n\n".join(
        f"Sample {i} input:\n{s['input']}\nSample {i} output:\n{s['output']}"
        for i, s in enumerate(c["samples"], 1)
    )
    return (
        f"<problem>\n# {c['title']}\n\n{c['statement']}\n\n{samples}\n</problem>\n\n"
        f"<intended_solution>{c['intended_solution']}</intended_solution>\n\n"
        f"<bank_problems_on_the_same_topics>\n{_ideas(list(related))}\n"
        "</bank_problems_on_the_same_topics>"
    )


# --- pipeline -------------------------------------------------------------


@dataclass
class Request:
    tag: str
    difficulty: str | None = None  # None: the technique's default
    technique: str | None = None  # None: the least-used one for the tag
    setting: str | None = None  # None: the least-used story setting

    @classmethod
    def parse(cls, s: str) -> Request:
        """tag[:difficulty[:technique]]"""
        tag, _, rest = s.partition(":")
        difficulty, _, technique = rest.partition(":")
        return cls(tag, difficulty or None, technique or None)

    @property
    def label(self) -> str:
        return f"{self.tag}/{self.technique or '?'}:{self.difficulty or '?'}"


def request_text(
    req: Request, existing: list[Existing], tags: list[str], catalog: Catalog | None = None
) -> str:
    catalog = catalog or Catalog.load()
    listing = "\n".join(f"- {x.title} ({x.slug})" for x in existing) or "- (none)"
    related = [x for x in existing if x.on_topic([req.tag])]
    return (
        f"Write one {req.difficulty} problem whose main topic is {req.tag}.\n"
        f"Core technique the solver must need: {req.technique}: "
        f"{catalog.describe(req.tag, req.technique)}. A solution that skips this technique "
        "should be too slow or wrong.\n"
        f"Story setting: {req.setting}.\n\n"
        f"Problems already in the bank on this topic. Do not reuse their formal task or core "
        f"idea:\n{_ideas(related)}\n\n"
        f"Allowed tags (include {req.tag}): {', '.join(tags)}\n\n"
        f"All existing problems (do not duplicate):\n{listing}"
    )


def feedback(err: Failed) -> str:
    items = "\n".join(f"- {e}" for e in err.errors)
    return (
        f"The problem failed the {err.stage} check:\n{items}\n\n"
        "Fix it and return the complete corrected problem (every field). Keep what already "
        "works; change the slug only if the slug was the problem."
    )


@dataclass
class Outcome:
    request: Request
    accepted: dict | None
    attempts: int
    cost_usd: float
    log: list[dict] = field(default_factory=list)


@dataclass
class Pipeline:
    model: Model
    tags: list[str]
    existing: list[Existing]
    judge_url: str
    model_name: str = DEFAULT_MODEL
    attempts: int = 3
    review: bool = True
    run: Callable[..., dict] = sandbox.run
    judge: Callable[..., dict] | None = None
    out_dir: Path = OUT_DIR
    catalog: Catalog = field(default_factory=Catalog.load)

    def generate(self, req: Request) -> Outcome:
        req = resolve(req, self.catalog, self.existing)
        rid = uuid.uuid4().hex[:12]
        messages: list[dict] = [
            {"role": "user", "content": request_text(req, self.existing, self.tags, self.catalog)}
        ]
        schema = draft_schema(self.tags)
        out = Outcome(req, None, 0, 0.0)
        for attempt in range(1, self.attempts + 1):
            start = time.monotonic()
            out.attempts = attempt
            entry = {
                "time": datetime.now(UTC).isoformat(timespec="seconds"),
                "request_id": rid,
                "prompt_version": PROMPT_VERSION,
                "model": self.model_name,
                "request": {
                    "tag": req.tag,
                    "difficulty": req.difficulty,
                    "technique": req.technique,
                    "setting": req.setting,
                },  # fmt: skip
                "attempt": attempt,
            }
            usages = []
            reply = self.model.draft(SYSTEM, messages, schema)
            usages.append(reply.usage)
            try:
                if reply.data is None:
                    raise Failed("draft", [reply.problem or "no reply"])
                c = reply.data
                entry["slug"] = c.get("slug")
                notes = self._validate(c, usages, req)
                entry |= {"stage": "accepted", "errors": [], **notes}
                out.accepted = c
            except Failed as f:
                entry |= {"stage": f.stage, "errors": [_clip(x, 400) for x in f.errors[:5]]}
                if isinstance(f, Infra):
                    pass  # the candidate is not at fault; stop below without asking for a fix
                elif reply.data is not None:
                    messages += [
                        {"role": "assistant", "content": reply.content},
                        {"role": "user", "content": feedback(f)},
                    ]
                # an unusable reply (refusal, cut off) is not kept: retry from the request
            entry["served_by"] = sorted({u.model for u in usages})
            entry["input_tokens"] = sum(u.input_tokens for u in usages)
            entry["output_tokens"] = sum(u.output_tokens for u in usages)
            entry["cost_usd"] = round(sum(u.cost_usd for u in usages), 4)
            entry["seconds"] = round(time.monotonic() - start, 1)
            out.cost_usd += entry["cost_usd"]
            out.log.append(entry)
            self._append_log(entry)
            if out.accepted:
                a = out.accepted
                self.write(a, rid, attempt, req)
                self.existing.append(
                    Existing(a["slug"], a["title"], a["statement"], a["tags"],
                             f"{req.tag}/{req.technique}", a["intended_solution"], req.setting)
                )  # fmt: skip
                break
            if entry["stage"] == "infra":
                break  # retrying the model cannot fix the judge
        return out

    def _validate(self, c: dict, usages: list[Usage], req: Request) -> dict:
        check_structure(c, set(self.tags), self.existing)
        if req.tag not in c["tags"]:
            raise Failed("structure", [f"tags must include the requested topic {req.tag}"])
        sim = check_similarity(c, self.existing)
        tests = check_stress(c, self.run)
        timing = check_judge(c, tests, self.judge_url, self.judge)
        if self.review:
            related = [x for x in self.existing if x.on_topic(c["tags"])]
            r = self.model.review(review_text(c, related))
            usages.append(r.usage)
            if r.data is None:
                raise Failed("review", [f"review unusable: {r.problem}"])
            if r.data["verdict"] != "ok":
                raise Failed("review", r.data["issues"] or ["reviewer asked for a revision"])
        return {"similarity": round(sim, 3), "timing": timing, "tests": len(tests)}

    def _append_log(self, entry: dict) -> None:
        self.out_dir.mkdir(parents=True, exist_ok=True)
        with open(self.out_dir / "runs.jsonl", "a", encoding="utf-8") as f:
            f.write(json.dumps(entry, ensure_ascii=False) + "\n")

    def write(self, c: dict, rid: str, attempt: int, req: Request) -> Path:
        d = self.out_dir / c["slug"]
        d.mkdir(parents=True, exist_ok=False)
        meta = {
            "title": c["title"],
            "difficulty": c["difficulty"],
            "tags": c["tags"],
            "time_limit_ms": c["time_limit_ms"],
            "memory_limit_mb": c["memory_limit_mb"],
            "checker": checker(c),
            "samples": c["samples"],
            "technique": f"{req.tag}/{req.technique}",
            "origin": "generated",
            "reviewed": False,
            "generation": {
                "prompt_version": PROMPT_VERSION,
                "model": self.model_name,
                "request_id": rid,
                "attempts": attempt,
                "setting": req.setting,
                "intended_solution": c["intended_solution"],
                "created": datetime.now(UTC).date().isoformat(),
            },
        }
        (d / "problem.yaml").write_text(
            yaml.dump(meta, Dumper=_Dumper, sort_keys=False, allow_unicode=True, width=100),
            encoding="utf-8",
            newline="\n",
        )
        (d / "statement.md").write_text(
            c["statement"].strip() + "\n", encoding="utf-8", newline="\n"
        )
        (d / "gen.py").write_text(c["gen_py"].rstrip() + "\n", encoding="utf-8", newline="\n")
        (d / "brute.py").write_text(c["brute_py"].rstrip() + "\n", encoding="utf-8", newline="\n")
        (d / "solution.cpp").write_text(
            c["solution_cpp"].rstrip() + "\n", encoding="utf-8", newline="\n"
        )
        return d


class _Dumper(yaml.SafeDumper):
    """Multi-line strings as "a\\nb\\n", like the hand-written problem.yaml files."""


_Dumper.add_representer(
    str,
    lambda d, v: d.represent_scalar("tag:yaml.org,2002:str", v, style='"' if "\n" in v else None),
)


# --- report ---------------------------------------------------------------


def _is_infra(e: dict) -> bool:
    """Judge-side failures. Before infra retries existed (early gen-v2 runs) a
    compile timeout was logged as a judge failure; count it as infra too."""
    if e["stage"] == "infra":
        return True
    return e["stage"] == "judge" and any("compilation timed out" in x for x in e.get("errors", []))


def report(log: Path) -> dict[str, dict]:
    """Pass rates and cost per prompt version from runs.jsonl.

    Rates count only the model's own attempts: attempts lost to the judge
    environment are reported as infra and do not count, and a request that
    was stopped by the environment before an answer is left out of the rates.
    Their cost is still included.
    """
    by_req: dict[str, list[dict]] = defaultdict(list)
    if log.exists():
        for line in log.read_text(encoding="utf-8").splitlines():
            if line.strip():
                e = json.loads(line)
                by_req[e["request_id"]].append(e)
    versions: dict[str, dict] = {}
    for entries in by_req.values():
        v = versions.setdefault(
            entries[0]["prompt_version"],
            {"requests": 0, "stopped_by_infra": 0, "accepted": 0, "first_pass": 0,
             "attempts_accepted": 0, "cost_usd": 0.0, "failures": Counter()},
        )  # fmt: skip
        v["cost_usd"] += sum(e["cost_usd"] for e in entries)
        entries = sorted(entries, key=lambda e: e["attempt"])
        for e in entries:
            if e["stage"] != "accepted":
                v["failures"]["infra" if _is_infra(e) else e["stage"]] += 1
        ok = [e for e in entries if e["stage"] == "accepted"]
        if not ok and _is_infra(entries[-1]):
            v["stopped_by_infra"] += 1
            continue
        v["requests"] += 1
        if ok:
            tries = sum(1 for e in entries if e["attempt"] < ok[0]["attempt"] and not _is_infra(e))
            v["accepted"] += 1
            v["attempts_accepted"] += tries + 1
            v["first_pass"] += tries == 0
    out = {}
    for name, v in sorted(versions.items()):
        n, a = v["requests"], v["accepted"]
        out[name] = {
            "requests": n,
            "stopped_by_infra": v["stopped_by_infra"],
            "first_pass_rate": v["first_pass"] / n if n else None,
            "final_pass_rate": a / n if n else None,
            "mean_attempts_when_accepted": v["attempts_accepted"] / a if a else None,
            "cost_usd": round(v["cost_usd"], 2),
            "cost_per_accepted_usd": round(v["cost_usd"] / a, 2) if a else None,
            "failures_by_stage": dict(v["failures"].most_common()),
        }
    return out


# --- CLI ------------------------------------------------------------------


def known_tags(db: str) -> list[str]:
    import psycopg

    with psycopg.connect(db) as conn:
        return [r[0] for r in conn.execute("SELECT slug FROM practice.tags ORDER BY sort")]


def main(argv: list[str] | None = None) -> int:
    ap = argparse.ArgumentParser(
        description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter
    )
    sub = ap.add_subparsers(dest="cmd", required=True)
    r = sub.add_parser("run", help="generate problems")
    r.add_argument(
        "--topic", action="append", default=[], help="tag[:difficulty[:technique]], repeatable"
    )
    r.add_argument("--auto", type=int, help="pick N techniques the bank lacks most")
    r.add_argument("--offline", type=Path, help="JSON file with candidate(s); no API calls")
    r.add_argument("--model", default=DEFAULT_MODEL)
    r.add_argument("--effort", default="high")
    r.add_argument("--attempts", type=int, default=3)
    r.add_argument("--no-review", action="store_true")
    r.add_argument("--out", type=Path, default=OUT_DIR)
    r.add_argument(
        "--db",
        default=os.environ.get(
            "DATABASE_URL", "postgresql://skillradar:skillradar@localhost:5432/skillradar"
        ),
    )
    r.add_argument("--judge", default=os.environ.get("JUDGE_URL", "http://localhost:8082"))
    rep = sub.add_parser("report", help="pass rates and cost per prompt version")
    rep.add_argument("--out", type=Path, default=OUT_DIR)
    args = ap.parse_args(argv)

    if args.cmd == "report":
        print(json.dumps(report(args.out / "runs.jsonl"), indent=2))
        return 0

    tags = known_tags(args.db)
    if args.offline:
        doc = json.loads(args.offline.read_text(encoding="utf-8"))
        drafts = doc if isinstance(doc, list) else [doc]
        model: Model = CannedModel(drafts)
        name = "canned"
        reqs = [Request(d["tags"][0], d["difficulty"]) for d in drafts]
        attempts = 1
    else:
        if not args.topic and not args.auto:
            ap.error("give --topic tag[:difficulty[:technique]] or --auto N")
        from ..skill_discovery.run import REPO, load_dotenv

        load_dotenv(REPO / ".env")
        if not os.environ.get("ANTHROPIC_API_KEY"):
            print("ANTHROPIC_API_KEY is not set (looked in the environment and .env)",
                  file=sys.stderr)  # fmt: skip
            return 2
        model, name = ClaudeModel(args.model, args.effort), args.model
        reqs = [Request.parse(t) for t in args.topic]
        attempts = args.attempts
    existing = bank(seed.DEFAULT_DIR, args.out)
    catalog = Catalog.load()
    if args.auto and not args.offline:
        reqs += auto_plan(args.auto, catalog, existing, tags)
    bad = [q.tag for q in reqs if q.tag not in tags]
    if bad:
        ap.error(f"unknown tags {bad}")
    try:
        for q in reqs:
            resolve(q, catalog, existing)  # fail on unknown techniques before spending anything
    except ValueError as e:
        ap.error(str(e))
    print("plan: " + ", ".join(resolve(q, catalog, existing).label for q in reqs))
    pipe = Pipeline(
        model, tags, existing, args.judge, name, attempts,
        review=not args.no_review and not args.offline, out_dir=args.out, catalog=catalog,
    )  # fmt: skip
    accepted, total = 0, 0.0
    for q in reqs:
        o = pipe.generate(q)
        total += o.cost_usd
        for e in o.log:
            msg = e["errors"][0] if e["errors"] else ""
            print(f"  {o.request.label} attempt {e['attempt']}: {e['stage']}"
                  f" ${e['cost_usd']:.3f} {e['seconds']}s {msg}")  # fmt: skip
        if o.accepted:
            accepted += 1
            print(f"ok    {o.accepted['slug']} -> {args.out / o.accepted['slug']}")
        else:
            print(f"FAIL  {o.request.label} after {o.attempts} attempts", file=sys.stderr)
    print(f"{accepted}/{len(reqs)} accepted, ${total:.2f}")
    return 0 if accepted == len(reqs) else 1


if __name__ == "__main__":
    sys.exit(main())
