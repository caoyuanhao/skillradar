"""One interviewer turn: ask the model, check its answer, fall back to a script.

Nothing is kept here between turns. The caller sends the plan, the state and
the conversation so far, and stores what comes back: the next state and the
messages to append. The conversation is only ever appended to - the API checks
that the earlier parts of a conversation come back unchanged.
"""

from __future__ import annotations

import asyncio
import json
import logging
import random
from collections.abc import Collection
from typing import Any

from pydantic import BaseModel

from . import bank, flow, prompt
from .claude import Model, ModelRejected, ModelUnavailable, Reply, Usage
from .flow import Action, Plan, State

log = logging.getLogger(__name__)

ATTEMPTS = 2  # model calls per turn, when the first answer is unusable
DEADLINE_SECONDS = 45.0  # for the whole turn; callers wait a little longer
WITHHELD = "(This answer was withheld by an automated safety check.)"


class Call(Usage):
    """One model call for the spending record: numbers only, no content."""

    # ok | refusal | max_tokens | schema_enforcement_failed | unreadable |
    # bad_action (interviewer) | misquoted (scoring)
    outcome: str


class Turn(BaseModel):
    state: State
    action: Action
    reason: str  # internal: never shown to the candidate during the interview
    say: str
    messages: list[dict[str, Any]]  # append these to the conversation, unchanged
    scripted: bool  # the model gave nothing usable
    calls: list[Call]


def start(
    minutes: int,
    level: str | None,
    wanted: Collection[str],
    recent: Collection[str],
    rng: random.Random,
) -> tuple[Plan, Turn]:
    """A new interview with its opening, which needs no model."""
    if level is not None and level not in prompt.LEVELS:
        raise ValueError(f"unknown level: {level}")
    questions = bank.pick(minutes, wanted, recent, rng)
    plan = Plan(
        kind="behavioral",
        prompt_version=prompt.VERSION,
        system=prompt.system(minutes, level, questions),
        minutes=minutes,
        level=level,
        questions=questions,
    )
    say, reason = prompt.opening(plan), "Opening."
    return plan, Turn(
        state=State(),
        action=Action.NEXT_QUESTION,
        reason=reason,
        say=say,
        messages=[
            {"role": "user", "content": "(The candidate has joined the interview.)"},
            _spoken(Action.NEXT_QUESTION, reason, say),
        ],
        scripted=True,
        calls=[],
    )


def _spoken(action: Action, reason: str, say: str) -> dict[str, Any]:
    text = prompt.spoken(action, reason, say)
    return {"role": "assistant", "content": [{"type": "text", "text": text}]}


def _check(reply: Reply, options: list[Action]) -> tuple[str, tuple[Action, str, str] | None]:
    """(outcome, what the model decided if it can be used)."""
    if reply.stop_reason != "end_turn":  # refusal, max_tokens, schema_enforcement_failed, ...
        return reply.stop_reason or "unreadable", None
    try:
        data = json.loads(reply.text)
        action, reason, say = data["action"], data["reason"].strip(), data["say"].strip()
    except (ValueError, KeyError, TypeError, AttributeError):
        return "unreadable", None
    if not say:
        return "unreadable", None
    if action not in options:
        return "bad_action", None
    return "ok", (Action(action), reason, say)


async def turn(
    model: Model,
    plan: Plan,
    state: State,
    history: list[dict[str, Any]],
    answer: str,
    seconds_left: float,
    budget_usd: float,
) -> Turn:
    """The interviewer's reaction to the candidate's answer. Raises
    ModelUnavailable or ModelRejected when the first call fails; then nothing
    has been spent and the same turn can be sent again."""
    options = flow.allowed(plan, state, seconds_left, budget_usd)
    said = {"role": "user", "content": answer}
    note = {"role": "system", "content": prompt.note(plan, state, options, seconds_left)}
    calls: list[Call] = []
    if budget_usd >= flow.MIN_BUDGET_USD:
        try:
            async with asyncio.timeout(DEADLINE_SECONDS):
                while len(calls) < ATTEMPTS:
                    reply = await model.reply(plan.system, [*history, said, note], prompt.SCHEMA)
                    outcome, decided = _check(reply, options)
                    calls.append(Call(**reply.usage.model_dump(), outcome=outcome))
                    log_call(calls[-1])
                    if decided:
                        action, reason, say = decided
                        return Turn(
                            state=flow.advance(state, action),
                            action=action,
                            reason=reason,
                            say=say,
                            messages=[said, note, {"role": "assistant", "content": reply.content}],
                            scripted=False,
                            calls=calls,
                        )
                    if outcome == "refusal":
                        # The same words would be declined again, now and in every
                        # later turn, so the conversation goes on without them.
                        said = {"role": "user", "content": WITHHELD}
                        break
        except TimeoutError as e:
            log.warning("no answer from the model within %.0f s", DEADLINE_SECONDS)
            if not calls:
                raise ModelUnavailable("timeout") from e
        except (ModelUnavailable, ModelRejected):
            if not calls:
                raise
    action = flow.default(options)
    reason = f"Scripted: {calls[-1].outcome if calls else 'out of budget'}."
    say = prompt.scripted(plan, state, action)
    return Turn(
        state=flow.advance(state, action),
        action=action,
        reason=reason,
        say=say,
        messages=[said, note, _spoken(action, reason, say)],
        scripted=True,
        calls=calls,
    )


def log_call(c: Call) -> None:
    log.info(
        "model call: %s %s, %d in + %d cached + %d written, %d out, $%.4f, %d ms",
        c.model,
        c.outcome,
        c.input_tokens,
        c.cache_read_tokens,
        c.cache_write_tokens,
        c.output_tokens,
        c.cost_usd,
        c.latency_ms,
    )
