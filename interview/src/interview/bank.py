"""Behavioral questions (behavioral.toml) and how an interview's are picked."""

from __future__ import annotations

import random
import tomllib
from collections.abc import Collection
from functools import lru_cache
from importlib.resources import files

from pydantic import BaseModel

# Interview length in minutes -> number of questions. Typed answers are slow:
# about ten minutes a question, follow-ups included.
QUESTIONS = {15: 2, 30: 3, 45: 4}


class Question(BaseModel):
    id: str
    theme: str
    text: str
    look_for: str


class Theme(BaseModel):
    id: str
    name: str
    questions: list[Question]


@lru_cache
def themes() -> tuple[Theme, ...]:
    raw = tomllib.loads(files(__package__).joinpath("behavioral.toml").read_text(encoding="utf-8"))
    return tuple(
        Theme(
            id=t["id"],
            name=t["name"],
            questions=[Question(theme=t["name"], **q) for q in t["questions"]],
        )
        for t in raw["themes"]
    )


def pick(
    minutes: int, wanted: Collection[str], recent: Collection[str], rng: random.Random
) -> list[Question]:
    """Questions for one interview: a different theme each while there are
    enough themes, and none of the recent ones while a theme has others.

    wanted: theme ids, empty for any. recent: ids of questions asked lately.
    Raises ValueError for an unknown length or theme.
    """
    if minutes not in QUESTIONS:
        raise ValueError(f"minutes must be one of {sorted(QUESTIONS)}")
    known = {t.id: t for t in themes()}
    if unknown := sorted(set(wanted) - known.keys()):
        raise ValueError(f"unknown themes: {', '.join(unknown)}")
    pool = [t for t in themes() if not wanted or t.id in wanted]
    rng.shuffle(pool)
    picked: list[Question] = []
    for _ in range(max(len(t.questions) for t in pool)):
        for theme in pool:
            left = [q for q in theme.questions if q not in picked]
            fresh = [q for q in left if q.id not in recent] or left
            if fresh and len(picked) < QUESTIONS[minutes]:
                picked.append(rng.choice(fresh))
    return picked
