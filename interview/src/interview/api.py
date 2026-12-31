"""The internal HTTP API; core-api is its only caller.

GET  /v1/status    is an interviewer configured, and which themes there are
POST /v1/start     settings -> plan, first state and opening
POST /v1/turn      plan, state, conversation and answer -> what happens next
POST /v1/evaluate  plan and conversation of a finished interview -> report
"""

from __future__ import annotations

import random
from typing import Any

from fastapi import APIRouter, HTTPException, status
from pydantic import BaseModel, Field

from . import bank, interviewer, scoring
from .claude import Model, ModelRejected, ModelUnavailable
from .flow import Plan, State
from .interviewer import Turn

MAX_ANSWER = 8000  # characters; core-api has the limit users see


class StartRequest(BaseModel):
    minutes: int
    level: str | None = None
    themes: list[str] = []  # empty: any
    recent: list[str] = []  # ids of questions asked lately
    seed: int | None = None


class Started(BaseModel):
    plan: Plan
    turn: Turn


class TurnRequest(BaseModel):
    plan: Plan
    state: State
    history: list[dict[str, Any]] = Field(min_length=2)
    answer: str = Field(min_length=1, max_length=MAX_ANSWER)
    seconds_left: float
    budget_usd: float


class EvaluateRequest(BaseModel):
    plan: Plan
    history: list[dict[str, Any]] = Field(min_length=3)  # at least one answer
    budget_usd: float


def router(model: Model | None, model_name: str) -> APIRouter:
    """model: None when no API key is configured."""
    api = APIRouter(prefix="/v1")

    @api.get("/status")
    async def get_status() -> dict[str, Any]:
        return {
            "enabled": model is not None,
            "model": model_name if model else None,
            "minutes": sorted(bank.QUESTIONS),
            "themes": [{"id": t.id, "name": t.name} for t in bank.themes()],
        }

    def configured() -> Model:
        if model is None:
            raise HTTPException(status.HTTP_503_SERVICE_UNAVAILABLE, "no API key configured")
        return model

    @api.post("/start")
    async def start(req: StartRequest) -> Started:
        configured()
        rng = random.Random(req.seed)
        try:
            plan, turn = interviewer.start(req.minutes, req.level, req.themes, req.recent, rng)
        except ValueError as e:
            raise HTTPException(status.HTTP_422_UNPROCESSABLE_CONTENT, str(e)) from e
        return Started(plan=plan, turn=turn)

    @api.post("/turn")
    async def take_turn(req: TurnRequest) -> Turn:
        if req.state.phase == "ended" or req.state.question >= len(req.plan.questions):
            raise HTTPException(status.HTTP_409_CONFLICT, "the interview has ended")
        try:
            return await interviewer.turn(
                configured(),
                req.plan,
                req.state,
                req.history,
                req.answer,
                req.seconds_left,
                req.budget_usd,
            )
        except ModelUnavailable as e:
            raise HTTPException(status.HTTP_503_SERVICE_UNAVAILABLE, "no answer") from e
        except ModelRejected as e:
            raise HTTPException(status.HTTP_502_BAD_GATEWAY, "request rejected") from e

    @api.post("/evaluate")
    async def evaluate(req: EvaluateRequest) -> scoring.Evaluation:
        try:
            return await scoring.evaluate(configured(), req.plan, req.history, req.budget_usd)
        except ModelUnavailable as e:
            raise HTTPException(status.HTTP_503_SERVICE_UNAVAILABLE, "no answer") from e
        except ModelRejected as e:
            raise HTTPException(status.HTTP_502_BAD_GATEWAY, "request rejected") from e

    return api
