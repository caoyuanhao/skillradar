"""Learning priorities: which skills to learn next for a target role.

    score = demand × growth_factor × adjacency_factor

demand            share of roles in the target slice that name the skill,
                  weighted by how often it is required:
                  share × (0.5 + 0.5 × required_share), so hard
                  requirements count more than duties learned on the job
growth_factor     exp(clamp(R² × relative change over the growth window, ±0.3)):
                  0.74–1.35; noisy moves (low R²) count less; 1.0 when there
                  is not enough history. Growth is taken from the whole job
                  family (all levels), which is far less noisy than a small
                  level slice.
adjacency_factor  0.5 + 0.5 × adjacency, where adjacency is the largest
                  P(skill | k) over the skills k the user knows: the share of
                  roles that ask for one of your skills and also ask for this
                  one. Skills that sit next to your stack rank higher.

Every factor is returned with the inputs it came from, so the client can
explain each recommendation in one sentence.
"""

from __future__ import annotations

import math
from dataclasses import dataclass
from typing import Any

GROWTH_CAP = 0.3


@dataclass(frozen=True)
class Candidate:
    id: str
    name: str
    category: str
    share: float  # demand: share of roles in the slice
    roles: int
    required_share: float


@dataclass(frozen=True)
class Growth:
    change: float  # fitted change in share over the window
    first_share: float
    r2: float | None


@dataclass(frozen=True)
class Adjacency:
    p: float  # max over known skills of P(skill | known)
    via: str  # the known skill that gives it (display name)


def growth_factor(g: Growth | None) -> tuple[float, float | None]:
    """(factor, relative change) — relative change is None without history."""
    if g is None or g.first_share <= 0:
        return 1.0, None
    rel = g.change / g.first_share
    fit = max(0.0, min(1.0, g.r2 or 0.0))
    return math.exp(max(-GROWTH_CAP, min(GROWTH_CAP, rel * fit))), rel


def score(
    candidates: list[Candidate],
    known: set[str],
    growth: dict[str, Growth],
    adjacency: dict[str, Adjacency],
    limit: int,
) -> list[dict[str, Any]]:
    out = []
    for c in candidates:
        if c.id in known:
            continue
        gf, rel = growth_factor(growth.get(c.id))
        adj = adjacency.get(c.id)
        a = min(1.0, adj.p) if adj else 0.0
        af = 0.5 + 0.5 * a
        demand = c.share * (0.5 + 0.5 * c.required_share)
        out.append(
            {
                "id": c.id,
                "name": c.name,
                "category": c.category,
                "score": demand * gf * af,
                "demand": {
                    "value": demand,
                    "share": c.share,
                    "roles": c.roles,
                    "required_share": c.required_share,
                },
                "growth": {"factor": gf, "relative_change": rel},
                "adjacency": {"factor": af, "p": a, "via": adj.via if adj else None},
            }
        )
    out.sort(key=lambda r: (-r["score"], r["id"]))
    return out[:limit]
