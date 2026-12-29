"""The interview's state machine: code decides what may happen next.

    questions            follow_up and hint stay on the question,
        |                next_question moves to the next one
        | wrap_up
    candidate_questions  answer
        |
        | end            (also straight from questions, when time is up)
    ended

The model picks one of the allowed actions and writes the words. Time,
follow-ups, hints, questions and money are counted here, never by the model.
"""

from __future__ import annotations

from enum import StrEnum
from typing import Literal

from pydantic import BaseModel, ConfigDict

from .bank import Question

MAX_FOLLOW_UPS = 3  # per question
MAX_HINTS = 2  # per question
MAX_CANDIDATE_QUESTIONS = 3
MIN_QUESTION_SECONDS = 180  # a new question needs at least this, besides the closing part
# Below LOW_BUDGET the interview heads for its end; below MIN_BUDGET the last
# words are scripted instead of generated. A turn costs about a cent, and at
# most about ten (claude.MAX_TOKENS).
LOW_BUDGET_USD = 0.20
MIN_BUDGET_USD = 0.10


class Action(StrEnum):
    FOLLOW_UP = "follow_up"
    HINT = "hint"
    NEXT_QUESTION = "next_question"
    WRAP_UP = "wrap_up"
    ANSWER = "answer"
    END = "end"


class Plan(BaseModel):
    """Fixed when the interview starts. The prompt is part of it, so that an
    update of this service doesn't change the prompt under a running interview:
    the API rejects a conversation whose earlier parts were edited."""

    model_config = ConfigDict(extra="forbid")

    kind: Literal["behavioral"]
    prompt_version: str
    system: list[str]
    minutes: int
    level: str | None = None
    questions: list[Question]

    @property
    def closing_seconds(self) -> int:
        """Kept free for the candidate's own questions: a tenth of the time."""
        return self.minutes * 6


class State(BaseModel):
    model_config = ConfigDict(extra="forbid")

    phase: Literal["questions", "candidate_questions", "ended"] = "questions"
    question: int = 0  # index into the plan
    follow_ups: int = 0  # on this question
    hints: int = 0  # on this question
    candidate_questions: int = 0


def allowed(plan: Plan, state: State, seconds_left: float, budget_usd: float) -> list[Action]:
    """The actions open to the interviewer after the candidate's message, in
    the order they are offered; never empty."""
    if state.phase == "ended":
        raise ValueError("the interview has ended")
    if seconds_left <= 0:
        return [Action.END]
    if state.phase == "candidate_questions":
        if budget_usd < LOW_BUDGET_USD or state.candidate_questions >= MAX_CANDIDATE_QUESTIONS:
            return [Action.END]
        return [Action.ANSWER, Action.END]
    if budget_usd < LOW_BUDGET_USD or seconds_left <= plan.closing_seconds:
        return [Action.WRAP_UP]
    out = []
    if state.follow_ups < MAX_FOLLOW_UPS:
        out.append(Action.FOLLOW_UP)
    if state.hints < MAX_HINTS:
        out.append(Action.HINT)
    another = state.question + 1 < len(plan.questions)
    time_for_it = seconds_left >= plan.closing_seconds + MIN_QUESTION_SECONDS
    out.append(Action.NEXT_QUESTION if another and time_for_it else Action.WRAP_UP)
    return out


def default(options: list[Action]) -> Action:
    """The action taken when the model gives no usable one: move on. A
    follow-up needs someone who has understood the answer."""
    return options[-1]


def advance(state: State, action: Action) -> State:
    match action:
        case Action.FOLLOW_UP:
            return state.model_copy(update={"follow_ups": state.follow_ups + 1})
        case Action.HINT:
            return state.model_copy(update={"hints": state.hints + 1})
        case Action.NEXT_QUESTION:
            return State(question=state.question + 1)
        case Action.WRAP_UP:
            return state.model_copy(update={"phase": "candidate_questions"})
        case Action.ANSWER:
            return state.model_copy(update={"candidate_questions": state.candidate_questions + 1})
        case Action.END:
            return state.model_copy(update={"phase": "ended"})
