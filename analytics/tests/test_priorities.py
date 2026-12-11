import math

from fastapi.testclient import TestClient
from test_trends_api import FakeRepo

from analytics.main import Settings, create_app
from analytics.trends.priorities import (
    Adjacency,
    Candidate,
    Growth,
    growth_factor,
    score,
)


def cand(id_, share):
    return Candidate(id_, id_.title(), "language", share, int(share * 1000), 0.6)


def test_known_skills_are_excluded_and_demand_ranks():
    out = score([cand("python", 0.4), cand("go", 0.1), cand("rust", 0.05)], {"python"}, {}, {}, 10)
    assert [r["id"] for r in out] == ["go", "rust"]
    # no growth history and no adjacency: factor 1.0 and 0.5
    assert out[0]["growth"]["factor"] == 1.0 and out[0]["growth"]["relative_change"] is None
    # demand = 0.1 * (0.5 + 0.5 * 0.6 required) = 0.08; adjacency factor 0.5
    assert math.isclose(out[0]["score"], 0.08 * 0.5)


def test_growth_factor_is_capped():
    assert growth_factor(None) == (1.0, None)
    f, rel = growth_factor(Growth(change=0.02, first_share=0.04, r2=1.0))  # +50%
    assert rel == 0.5 and math.isclose(f, math.exp(0.3))
    f, _ = growth_factor(Growth(change=0.004, first_share=0.04, r2=0.5))  # +10% but noisy
    assert math.isclose(f, math.exp(0.05))
    f, _ = growth_factor(Growth(change=-0.04, first_share=0.04, r2=0.9))  # -100%
    assert math.isclose(f, math.exp(-0.3))


def test_adjacency_lifts_skills_next_to_your_stack():
    cands = [cand("terraform", 0.08), cand("react", 0.09)]
    adj = {"terraform": Adjacency(0.6, "AWS")}
    out = score(cands, {"aws"}, {}, adj, 10)
    # same required share: terraform 0.08 x 0.8 beats react 0.09 x 0.5
    assert [r["id"] for r in out] == ["terraform", "react"]
    assert out[0]["adjacency"] == {"factor": 0.8, "p": 0.6, "via": "AWS"}


def test_limit():
    out = score([cand(f"s{i}", 0.01 * i) for i in range(1, 9)], set(), {}, {}, 3)
    assert [r["id"] for r in out] == ["s8", "s7", "s6"]


class PrioRepo(FakeRepo):
    async def adjacency(self, week, known):
        assert known == ["python"]
        return [{"skill_id": "rust", "p": 0.3, "via": "Python"}]


def client(repo):
    app = create_app(Settings())
    app.state.trend_repo = repo
    return TestClient(app)


def test_priorities_endpoint():
    body = (
        client(PrioRepo(10))
        .post("/v1/trends/priorities", json={"known": ["python"], "min_roles": 1})
        .json()
    )
    assert body["known"] == 1 and body["growth_weeks"] == 8
    (rust,) = body["items"]
    assert rust["id"] == "rust"
    assert rust["adjacency"] == {"factor": 0.65, "p": 0.3, "via": "Python"}
    # FakeRepo growth: change 0.0123456*7 over first share 0.04 -> capped at +30%
    assert rust["growth"]["factor"] == round(math.exp(0.3), 3)


def test_priorities_rejects_unknown_slice():
    resp = client(PrioRepo(10)).post("/v1/trends/priorities", json={"family": "nope"})
    assert resp.status_code == 422


def test_required_skills_outrank_duties():
    hard = Candidate("cpp", "C++", "language", 0.10, 100, 0.8)  # 0.10 * 0.9 = 0.09
    duty = Candidate("code-review", "Code Review", "practice", 0.12, 120, 0.2)  # 0.12 * 0.6 = 0.072
    assert [r["id"] for r in score([duty, hard], set(), {}, {}, 5)] == ["cpp", "code-review"]
