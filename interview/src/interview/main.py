"""FastAPI entrypoint for the interview service.

P0: health and readiness only. Later phases add the interviewer agent (state
machine), the evaluator agent, the story bank and the voice pipeline
(docs/DESIGN.md §4 ⑦).
"""

from __future__ import annotations

import logging
from functools import lru_cache

from fastapi import FastAPI, Response, status
from pydantic_settings import BaseSettings, SettingsConfigDict

from .health import build_checks, run_checks

SERVICE = "interview"


class Settings(BaseSettings):
    model_config = SettingsConfigDict(env_file=".env", extra="ignore")

    app_version: str = "dev"
    log_level: str = "info"
    database_url: str = ""
    redis_url: str = ""
    kafka_brokers: str = ""


@lru_cache
def get_settings() -> Settings:
    return Settings()


def create_app(settings: Settings | None = None) -> FastAPI:
    settings = settings or get_settings()
    logging.basicConfig(level=settings.log_level.upper())
    checks = build_checks(settings.database_url, settings.redis_url, settings.kafka_brokers)

    app = FastAPI(title=f"SkillRadar {SERVICE}", version=settings.app_version)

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
