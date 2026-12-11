"""HTTP API over the trend tables: /v1/trends/*.

Shares are fractions of roles (company + normalized title) in the slice.
Week-over-week growth needs history: until MIN_GROWTH_WEEKS full weeks have
been tracked, /growth says so instead of ranking noise.
"""

from __future__ import annotations

from datetime import UTC, date, datetime, timedelta
from typing import Annotated, Any, Literal

from fastapi import APIRouter, Depends, HTTPException, Query, Request
from pydantic import BaseModel, Field

from .priorities import Adjacency, Candidate, Growth, score
from .repo import TrendRepo

MIN_GROWTH_WEEKS = 4
RECENT_MONTHS = 2  # "recently published" = this month and the previous one

FAMILIES = (
    "tech", "software", "ml_ai", "data", "infra_devops", "security", "qa", "hardware",
    "research", "product", "design", "business_ops", "sales_marketing", "other",
)  # fmt: skip
LEVELS = ("all", "intern", "new_grad", "mid", "senior", "staff_plus", "manager")
# The families the 'tech' slice is made of (used for family-mix adjustment).
TECH_FAMILIES = (
    "software",
    "ml_ai",
    "data",
    "infra_devops",
    "security",
    "qa",
    "hardware",
    "research",
)

Family = Annotated[Literal[FAMILIES], Query()]  # type: ignore[valid-type]
Level = Annotated[Literal[LEVELS], Query()]  # type: ignore[valid-type]

NOTES = [
    "Counts are roles: one company + one job title. A posting repeated across locations "
    "counts once.",
    "Coverage: public Greenhouse, Lever and Ashby boards of the tracked companies, mostly "
    "tech companies that hire interns and new grads. Large employers on other ATSs are "
    "not included.",
    "Weekly snapshots start with the week tracking began; growth needs "
    f"{MIN_GROWTH_WEEKS} full weeks. For all tech roles, growth is family-mix adjusted "
    "by default, so a shift in which families are hiring does not read as a change in "
    "skill demand.",
    "The posting-age profile compares recently published roles with long-open ones. "
    "Roles that closed before tracking began are missing, so it is not a trend over time.",
]

router = APIRouter(prefix="/v1/trends", tags=["trends"])


def get_repo(request: Request) -> TrendRepo:
    repo = getattr(request.app.state, "trend_repo", None)
    if repo is None:
        raise HTTPException(503, "trend data is not configured (DATABASE_URL)")
    return repo


Repo = Annotated[TrendRepo, Depends(get_repo)]


def week_start(d: date) -> date:
    return d - timedelta(days=d.weekday())


def full_weeks(weeks: list[date], today: date) -> list[date]:
    """Weeks that have ended (the current week is still in progress)."""
    return [w for w in weeks if w + timedelta(days=7) <= today]


async def resolve_week(repo: TrendRepo, week: date | None) -> date:
    known = [w["week"] for w in await repo.weeks()]
    if not known:
        raise HTTPException(404, "no trend data yet: run analytics.trends.build")
    if week is None:
        return known[-1]
    w = week_start(week)
    if w not in known:
        raise HTTPException(404, f"no data for the week of {w}")
    return w


def _round(rows: list[dict[str, Any]], *keys: str) -> list[dict[str, Any]]:
    for r in rows:
        for k in keys:
            if r.get(k) is not None:
                r[k] = round(float(r[k]), 4)
    return rows


@router.get("/meta")
async def meta(repo: Repo) -> dict[str, Any]:
    weeks = await repo.weeks()
    today = datetime.now(UTC).date()
    full = full_weeks([w["week"] for w in weeks], today)
    return {
        "weeks": weeks,
        "latest_week": weeks[-1]["week"] if weeks else None,
        "full_weeks": len(full),
        "growth_available": len(full) >= MIN_GROWTH_WEEKS,
        "last_build": await repo.last_run(),
        "families": FAMILIES,
        "levels": LEVELS,
        "notes": NOTES,
    }


@router.get("/skills")
async def top_skills(
    repo: Repo,
    family: Family = "tech",
    level: Level = "all",
    cohort: Literal["open", "new"] = "open",
    week: date | None = None,
    category: str | None = None,
    limit: Annotated[int, Query(ge=1, le=400)] = 50,
) -> dict[str, Any]:
    w = await resolve_week(repo, week)
    total, rows = await repo.top_skills(w, cohort, family, level, category, limit)
    for r in rows:
        prev = r.pop("prev_share")
        r["share_change"] = None if prev is None else float(r["share"]) - float(prev)
    return {
        "week": w,
        "cohort": cohort,
        "family": family,
        "level": level,
        "total_roles": total,
        "skills": _round(rows, "share", "required_share", "share_change"),
    }


@router.get("/skills/{skill_id}")
async def skill_detail(
    skill_id: str, repo: Repo, family: Family = "tech", level: Level = "all"
) -> dict[str, Any]:
    skill = await repo.skill(skill_id)
    if skill is None:
        raise HTTPException(404, f"unknown skill {skill_id!r}")
    w = await resolve_week(repo, None)
    series = _round(await repo.skill_series(skill_id, family, level), "share")
    by_family = _round(await repo.skill_breakdown(skill_id, w, "family"), "share")
    by_level = _round(await repo.skill_breakdown(skill_id, w, "level"), "share")
    distinctive = _round(
        await repo.related(skill_id, w, "lift", min_roles=20, limit=12), "lift", "p_other", "p_back"
    )
    together = _round(
        await repo.related(skill_id, w, "conditional", min_roles=20, limit=12),
        "lift",
        "p_other",
        "p_back",
    )
    companies = _round(await repo.top_companies(skill_id, w, limit=15), "share")

    today = datetime.now(UTC).date()
    m = date(today.year, today.month, 1)
    for _ in range(RECENT_MONTHS - 1):
        m = (m - timedelta(days=1)).replace(day=1)
    age = await repo.posting_age(skill_id, "tech" if family == "tech" else family, m)
    posting_age = None
    if age and age["recent_total"] and age["older_total"]:
        recent = age["recent_roles"] / age["recent_total"]
        older = age["older_roles"] / age["older_total"]
        posting_age = {
            "recent_since": m,
            "recent_share": round(recent, 4),
            "long_open_share": round(older, 4),
            "ratio": round(recent / older, 3) if older else None,
            "recent_roles": age["recent_roles"],
            "long_open_roles": age["older_roles"],
        }
    return {
        "skill": skill,
        "week": w,
        "family": family,
        "level": level,
        "series": series,
        "by_family": by_family,
        "by_level": by_level,
        "related": {"distinctive": distinctive, "most_common": together},
        "top_companies": companies,
        "posting_age": posting_age,
    }


@router.get("/growth")
async def growth(
    repo: Repo,
    family: Family = "tech",
    level: Level = "all",
    weeks: Annotated[int, Query(ge=MIN_GROWTH_WEEKS, le=26)] = 8,
    min_roles: Annotated[int, Query(ge=1)] = 30,
    limit: Annotated[int, Query(ge=1, le=200)] = 30,
    direction: Literal["up", "down"] = "up",
    adjust: bool = True,
) -> dict[str, Any]:
    """Skills ranked by the slope of their weekly share. For family=tech the
    share is family-mix standardized by default (adjust=true), so a change in
    which families are hiring is not read as a change in skill demand."""
    known = [w["week"] for w in await repo.weeks()]
    full = full_weeks(known, datetime.now(UTC).date())
    window = full[-weeks:]
    if len(window) < MIN_GROWTH_WEEKS:
        return {
            "status": "insufficient_history",
            "full_weeks": len(full),
            "needed": MIN_GROWTH_WEEKS,
            "skills": [],
        }
    mix = list(TECH_FAMILIES) if family == "tech" and adjust else None
    rows = await repo.growth(
        window, family, level, min_roles, limit, direction=direction, mix_families=mix
    )
    for r in rows:
        # fitted change over the whole window, in share units
        r["change"] = float(r["slope"]) * (len(window) - 1)
        r["points"] = [round(float(p), 4) for p in r.get("points") or []]
    return {
        "status": "ok",
        "weeks": window,
        "family": family,
        "level": level,
        "direction": direction,
        "method": "family_mix_adjusted" if mix else "raw",
        "skills": _round(rows, "slope", "r2", "first_share", "last_share", "change"),
    }


@router.get("/companies")
async def companies(
    repo: Repo,
    q: Annotated[str, Query(min_length=1, max_length=80)],
    limit: Annotated[int, Query(ge=1, le=50)] = 20,
) -> dict[str, Any]:
    w = await resolve_week(repo, None)
    return {"week": w, "companies": await repo.companies(q, w, limit)}


@router.get("/companies/{company_id}")
async def company_stack(
    company_id: int, repo: Repo, limit: Annotated[int, Query(ge=1, le=200)] = 40
) -> dict[str, Any]:
    w = await resolve_week(repo, None)
    stack = await repo.company_stack(company_id, w, limit)
    if stack is None:
        raise HTTPException(404, f"unknown company {company_id}")
    _round(stack["skills"], "share")
    return {"week": w, **stack}


def sparsify(edges: list[dict[str, Any]], per_node: int) -> list[dict[str, Any]]:
    """Keep an edge if it is among the per_node highest-lift edges of either
    endpoint, so every node keeps its strongest ties without a hairball."""
    ranked: dict[str, list[dict[str, Any]]] = {}
    for e in sorted(edges, key=lambda e: -float(e["lift"])):
        ranked.setdefault(e["source"], []).append(e)
        ranked.setdefault(e["target"], []).append(e)
    keep = {id(e) for lst in ranked.values() for e in lst[:per_node]}
    return [e for e in edges if id(e) in keep]


@router.get("/network")
async def network(
    repo: Repo,
    nodes: Annotated[int, Query(ge=5, le=150)] = 60,
    min_lift: Annotated[float, Query(ge=1.0, le=50.0)] = 1.5,
    min_roles: Annotated[int, Query(ge=1)] = 30,
    per_node: Annotated[int, Query(ge=1, le=20)] = 4,
) -> dict[str, Any]:
    """Co-occurrence network of the most-demanded tech skills (latest week)."""
    w = await resolve_week(repo, None)
    top, edges = await repo.network(w, nodes, min_lift, min_roles)
    return {
        "week": w,
        "nodes": _round(top, "share"),
        "edges": _round(sparsify(edges, per_node), "lift"),
    }


class PriorityRequest(BaseModel):
    known: list[str] = Field(default_factory=list, max_length=500)
    family: str = "tech"
    level: str = "all"
    limit: int = Field(default=30, ge=1, le=200)
    min_roles: int = Field(default=30, ge=1)


@router.post("/priorities")
async def priorities(req: PriorityRequest, repo: Repo) -> dict[str, Any]:
    """Skills to learn next for a target slice, given the skills the user
    knows (see analytics.trends.priorities for the scoring)."""
    if req.family not in FAMILIES or req.level not in LEVELS:
        raise HTTPException(422, "unknown family or level")
    w = await resolve_week(repo, None)
    _, rows = await repo.top_skills(w, "open", req.family, req.level, None, 400)
    candidates = [
        Candidate(
            r["id"],
            r["name"],
            r["category"],
            float(r["share"]),
            int(r["roles"]),
            float(r["required_share"]),
        )
        for r in rows
        if int(r["roles"]) >= req.min_roles
    ]
    known = set(req.known)

    growth: dict[str, Growth] = {}
    full = full_weeks([x["week"] for x in await repo.weeks()], datetime.now(UTC).date())
    window = full[-8:]
    if len(window) >= MIN_GROWTH_WEEKS:
        mix = list(TECH_FAMILIES) if req.family == "tech" else None
        # Growth from the whole family (all levels): a level slice is too small
        # for a weekly trend to be more than noise.
        for g in await repo.growth(
            window, req.family, "all", req.min_roles, 1000, mix_families=mix
        ):
            change = float(g["slope"]) * (len(window) - 1)
            growth[g["id"]] = Growth(change, float(g["first_share"]), g["r2"])

    adjacency = {
        a["skill_id"]: Adjacency(float(a["p"]), a["via"])
        for a in await repo.adjacency(w, sorted(known))
    }
    items = score(candidates, known, growth, adjacency, req.limit)
    for it in items:
        it["score"] = round(it["score"], 5)
        it["demand"]["value"] = round(it["demand"]["value"], 5)
        it["demand"]["share"] = round(it["demand"]["share"], 4)
        it["demand"]["required_share"] = round(it["demand"]["required_share"], 3)
        it["growth"]["factor"] = round(it["growth"]["factor"], 3)
        if it["growth"]["relative_change"] is not None:
            it["growth"]["relative_change"] = round(it["growth"]["relative_change"], 4)
        it["adjacency"]["factor"] = round(it["adjacency"]["factor"], 3)
        it["adjacency"]["p"] = round(it["adjacency"]["p"], 3)
    return {
        "week": w,
        "family": req.family,
        "level": req.level,
        "growth_weeks": len(window) if growth else 0,
        "known": len(known),
        "items": items,
    }
