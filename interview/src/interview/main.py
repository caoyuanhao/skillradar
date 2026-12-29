"""FastAPI entrypoint for the interview service: the interviewer of mock
interviews (docs/DESIGN.md §4 ⑦). Internal and stateless; core-api signs users
in and keeps their interviews.
"""

from __future__ import annotations

import logging
from functools import lru_cache

from fastapi import FastAPI, Response, status
from pydantic import SecretStr
from pydantic_settings import BaseSettings, SettingsConfigDict

from .api import router
from .claude import Claude, Model
from .health import build_checks, run_checks

SERVICE = "interview"


class Settings(BaseSettings):
    model_config = SettingsConfigDict(env_file=".env", extra="ignore")

    app_version: str = "dev"
    log_level: str = "info"
    database_url: str = ""
    redis_url: str = ""
    kafka_brokers: str = ""
    # Empty: mock interviews are off, everything else works.
    anthropic_api_key: SecretStr = SecretStr("")
    interview_model: str = "claude-opus-5-6"
    # low: a turn is one short decision, and the candidate is waiting.
    interview_effort: str = "low"


@lru_cache
def get_settings() -> Settings:
    return Settings()


def create_app(settings: Settings | None = None, model: Model | None = None) -> FastAPI:
    """model: a stand-in for Claude in tests."""
    settings = settings or get_settings()
    logging.basicConfig(level=settings.log_level.upper())
    checks = build_checks(settings.database_url, settings.redis_url, settings.kafka_brokers)
    key = settings.anthropic_api_key.get_secret_value().strip()
    if model is None and key:
        model = Claude(key, settings.interview_model, settings.interview_effort)

    app = FastAPI(title=f"SkillRadar {SERVICE}", version=settings.app_version)
    app.include_router(router(model, settings.interview_model))

    @app.get("/healthz")
    async def healthz() -> dict[str, str]:
        return {"service": SERVICE, "version": settings.app_version, "status": "UP"}

    @app.get("/readyz")
    async def readyz(response: Response) -> dict[str, object]:
        results = await run_checks(checks)
        ok = all(r["status"] == "UP" for r in results.values())
        if not ok:
            response.status_code = status.HTTP_503_SERVICE_UNAVAILABLE
        return {
            "service": SERVICE,
            "version": settings.app_version,
            "status": "UP" if ok else "DOWN",
            "checks": results,
        }

    return app


app = create_app()
