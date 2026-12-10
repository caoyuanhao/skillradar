from datetime import UTC, date, datetime, timedelta

from fastapi.testclient import TestClient

from analytics.main import Settings, create_app
from analytics.trends.api import full_weeks, week_start


def monday(d: date) -> date:
    return d - timedelta(days=d.weekday())


class FakeRepo:
    def __init__(self, n_weeks: int):
        cur = monday(datetime.now(UTC).date())
        self._weeks = [cur - timedelta(days=7 * i) for i in range(n_weeks)][::-1]
        self.growth_calls = []

    async def weeks(self):
        return [{"week": w, "open_roles": 100, "new_roles": 5} for w in self._weeks]

    async def last_run(self):
        return None

    async def top_skills(self, week, cohort, family, level, category, limit):
        rows = [
            {"id": "python", "name": "Python", "category": "language", "roles": 40,
             "share": 0.4, "companies": 30, "required_share": 0.7, "prev_share": 0.38},
            {"id": "rust", "name": "Rust", "category": "language", "roles": 5,
             "share": 0.05, "companies": 4, "required_share": 0.6, "prev_share": None},
        ]  # fmt: skip
        return 100, rows[:limit]

    async def skill(self, skill_id):
        if skill_id != "python":
            return None
        return {"id": "python", "name": "Python", "category": "language",
                "category_name": "Programming languages", "parent_id": None}  # fmt: skip

    async def skill_series(self, skill_id, family, level):
        return [{"week": w, "cohort": "open", "total_roles": 100, "roles": 40, "share": 0.4}
                for w in self._weeks]  # fmt: skip

    async def skill_breakdown(self, skill_id, week, by):
        return []

    async def related(self, skill_id, week, order, min_roles, limit):
        return []

    async def top_companies(self, skill_id, week, limit):
        return []

    async def posting_age(self, skill_id, family, recent_from):
        return {"recent_roles": 30, "recent_total": 60, "older_roles": 10, "older_total": 40}

    async def growth(
        self, weeks, family, level, min_roles, limit, direction="up", mix_families=None
    ):
        self.growth_calls.append(weeks)
        self.growth_args = {"direction": direction, "mix": mix_families, "family": family}
        return [{"id": "rust", "name": "Rust", "category": "language", "slope": 0.0123456,
                 "r2": 0.9, "first_share": 0.04, "last_share": 0.08, "last_roles": 8,
                 "points": [0.04, 0.05, 0.07, 0.08], "weeks": len(weeks)}]  # fmt: skip

    async def companies(self, q, week, limit):
        return []

    async def company_stack(self, company_id, week, limit):
        return None


def client(repo) -> TestClient:
    app = create_app(Settings())
    app.state.trend_repo = repo
    return TestClient(app)


def test_week_helpers():
    assert week_start(date(2026, 11, 19)) == date(2026, 11, 16)
    weeks = [date(2026, 11, 2), date(2026, 11, 9), date(2026, 11, 16)]
    assert full_weeks(weeks, date(2026, 11, 17)) == weeks[:2]
    assert full_weeks(weeks, date(2026, 11, 23)) == weeks


def test_trends_unconfigured_is_503():
    resp = TestClient(create_app(Settings())).get("/v1/trends/meta")
    assert resp.status_code == 503


def test_top_skills_share_change():
    body = client(FakeRepo(2)).get("/v1/trends/skills?limit=2").json()
    assert body["total_roles"] == 100
    py, rust = body["skills"]
    assert py["share_change"] == 0.02
    assert rust["share_change"] is None
    assert "prev_share" not in py


def test_rejects_unknown_family():
    assert client(FakeRepo(2)).get("/v1/trends/skills?family=nope").status_code == 422


def test_unknown_week_is_404():
    assert client(FakeRepo(2)).get("/v1/trends/skills?week=2001-01-01").status_code == 404


def test_growth_needs_history():
    repo = FakeRepo(3)  # 2 full weeks + the current one
    body = client(repo).get("/v1/trends/growth").json()
    assert body["status"] == "insufficient_history"
    assert body["full_weeks"] == 2
    assert repo.growth_calls == []


def test_growth_uses_full_weeks_only():
    repo = FakeRepo(10)  # 9 full weeks + the current one
    body = client(repo).get("/v1/trends/growth?weeks=8").json()
    assert body["status"] == "ok"
    (window,) = repo.growth_calls
    assert len(window) == 8
    assert window[-1] + timedelta(days=7) <= datetime.now(UTC).date()
    assert body["skills"][0]["slope"] == 0.0123


def test_skill_detail_and_posting_age():
    body = client(FakeRepo(2)).get("/v1/trends/skills/python").json()
    assert body["skill"]["name"] == "Python"
    age = body["posting_age"]
    assert age["recent_share"] == 0.5 and age["long_open_share"] == 0.25 and age["ratio"] == 2.0
    assert client(FakeRepo(2)).get("/v1/trends/skills/cobol").status_code == 404


def test_sparsify_keeps_each_nodes_strongest_edges():
    from analytics.trends.api import sparsify

    edges = [
        {"source": "a", "target": "b", "lift": 9.0},
        {"source": "a", "target": "c", "lift": 5.0},
        {"source": "a", "target": "d", "lift": 2.0},
        {"source": "c", "target": "d", "lift": 1.5},
    ]
    kept = {(e["source"], e["target"]) for e in sparsify(edges, per_node=1)}
    # a keeps a-b; b keeps a-b; c keeps a-c; d keeps a-d (its strongest).
    assert kept == {("a", "b"), ("a", "c"), ("a", "d")}


def test_network_endpoint():
    class NetRepo(FakeRepo):
        async def network(self, week, nodes, min_lift, min_roles):
            top = [{"id": "python", "name": "Python", "category": "language", "roles": 9,
                    "share": 0.123456}]  # fmt: skip
            return top, [{"source": "aws", "target": "python", "roles": 50, "lift": 1.23456}]

    body = client(NetRepo(2)).get("/v1/trends/network?nodes=10").json()
    assert body["nodes"][0]["share"] == 0.1235
    assert body["edges"][0]["lift"] == 1.2346


def test_growth_tech_is_mix_adjusted_by_default():
    repo = FakeRepo(10)
    body = client(repo).get("/v1/trends/growth?weeks=8").json()
    assert body["method"] == "family_mix_adjusted"
    assert "software" in repo.growth_args["mix"] and "tech" not in repo.growth_args["mix"]
    # fitted change over the window = slope * (weeks - 1)
    assert body["skills"][0]["change"] == round(0.0123456 * 7, 4)


def test_growth_raw_and_single_family_are_not_adjusted():
    repo = FakeRepo(10)
    assert client(repo).get("/v1/trends/growth?adjust=false").json()["method"] == "raw"
    assert repo.growth_args["mix"] is None
    body = client(repo).get("/v1/trends/growth?family=software&direction=down").json()
    assert body["method"] == "raw" and body["direction"] == "down"
    assert repo.growth_args["direction"] == "down"
